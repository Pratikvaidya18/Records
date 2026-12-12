// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

// DPDP payroll PII controls (Layer 1, security and DPDP; Digital Personal
// Data Protection Act 2023).
//
//   - GET/PUT /admin/dpdp-policy (security.manage): the organisation's
//     declared retention for payroll data and statutory registers (days),
//     the erasure mode (anonymize) and the Data Protection Officer contact.
//     Statutory registers must be kept at least three years, so neither
//     period may be shorter than 1095 days.
//   - GET  /admin/dpdp/export?employee_code=...[&dataset_id=...]: every
//     stored record of one employee (master particulars and wage rows) as
//     JSON, for an access request.
//   - POST /admin/dpdp/erase {employee_code, dataset_id?, confirm}: erasure
//     request. Personal identifiers are removed from the employee master in
//     every dataset (name, family, birth, contact, address, identity, bank
//     and social-security numbers, nominee); the employee code becomes a
//     pseudonym in the master and in its wage rows, so every wage, deduction
//     and attendance figure and every register total stays as it was. The
//     confirmation phrase is "ERASE <employee_code>". Refused while the
//     organisation is on legal hold.
//
// The subject-rights routes are open to holders of security.manage or of
// privacy.manage (an organisation administrator for its own organisation),
// never under a support grant and never to a location-scoped role. Export
// and erasure write the named audit events dpdp.data_export and
// dpdp.data_erase to the hash-chained audit log; the audit detail carries
// a one-way subject reference, never the person's name or identifiers.

import (
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"reflect"
	"strconv"
	"strings"
	"time"

	"interim-registers/workforce"
)

const (
	dpdpMinRetentionDays     = 1095 // three years: the statutory register floor
	dpdpMaxRetentionDays     = 3650
	dpdpDefaultRetentionDays = 1825
	dpdpErasureAnonymize     = "anonymize"
)

// DPDPPolicy is one organisation's declared DPDP policy.
type DPDPPolicy struct {
	OrgID                 string     `json:"org_id"`
	PayrollRetentionDays  int        `json:"payroll_retention_days"`
	RegisterRetentionDays int        `json:"register_retention_days"`
	ErasureMode           string     `json:"erasure_mode"`
	DPOEmail              string     `json:"dpo_email"`
	UpdatedBy             string     `json:"updated_by,omitempty"`
	UpdatedAt             *time.Time `json:"updated_at,omitempty"`
}

func defaultDPDPPolicy(orgID string) DPDPPolicy {
	return DPDPPolicy{OrgID: orgID, PayrollRetentionDays: dpdpDefaultRetentionDays, RegisterRetentionDays: dpdpDefaultRetentionDays, ErasureMode: dpdpErasureAnonymize}
}

func (s *Server) dpdpPolicy(orgID string) (DPDPPolicy, bool) {
	p, set := defaultDPDPPolicy(orgID), false
	_ = s.repo.AdminRead(func(st *adminState) {
		if x, ok := st.DPDP[orgID]; ok {
			p, set = x, true
		}
	})
	return p, set
}

func (s *Server) dpdpPolicyView(orgID string) map[string]any {
	p, set := s.dpdpPolicy(orgID)
	src := "default"
	if set {
		src = "setting"
	}
	ret := s.retentionFor(orgID)
	return map[string]any{"policy": p, "source": src, "erasure_modes": []string{dpdpErasureAnonymize},
		"min_retention_days": dpdpMinRetentionDays, "max_retention_days": dpdpMaxRetentionDays, "legal_hold": ret.LegalHold,
		"note": "Statutory registers and wage records must be kept at least three years. Erasure anonymises an employee's personal identifiers and keeps wage figures and register totals."}
}

// GET /admin/dpdp-policy
func (s *Server) handleGetDPDPPolicy(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	if e := securityManageOnly(a); e != nil {
		return e
	}
	writeJSON(w, http.StatusOK, s.dpdpPolicyView(a.Org.ID))
	return nil
}

// PUT /admin/dpdp-policy {payroll_retention_days?, register_retention_days?, erasure_mode?, dpo_email?}
func (s *Server) handlePutDPDPPolicy(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	if e := securityManageOnly(a); e != nil {
		return e
	}
	var req struct {
		Payroll  *int    `json:"payroll_retention_days"`
		Register *int    `json:"register_retention_days"`
		Mode     *string `json:"erasure_mode"`
		DPO      *string `json:"dpo_email"`
	}
	if e := decodeJSON(r, &req); e != nil {
		return e
	}
	fields := map[string]string{}
	days := func(field string, v *int) {
		if v != nil && (*v < dpdpMinRetentionDays || *v > dpdpMaxRetentionDays) {
			fields[field] = "Must be between " + strconv.Itoa(dpdpMinRetentionDays) + " and " + strconv.Itoa(dpdpMaxRetentionDays) + " days (statutory registers are kept at least three years)."
		}
	}
	days("payroll_retention_days", req.Payroll)
	days("register_retention_days", req.Register)
	if req.Mode != nil && strings.ToLower(strings.TrimSpace(*req.Mode)) != dpdpErasureAnonymize {
		fields["erasure_mode"] = "Only anonymize is supported."
	}
	dpo := ""
	if req.DPO != nil {
		if v := strings.TrimSpace(*req.DPO); v != "" {
			e, ok := normaliseEmail(v)
			if !ok {
				fields["dpo_email"] = "Enter a valid email address."
			}
			dpo = e
		}
	}
	if req.Payroll == nil && req.Register == nil && req.Mode == nil && req.DPO == nil {
		fields["payroll_retention_days"] = "Send at least one setting."
	}
	if len(fields) > 0 {
		return &apiError{Status: http.StatusUnprocessableEntity, Code: "validation_failed", Msg: "check the highlighted DPDP settings", Extra: map[string]any{"fields": fields}}
	}
	now := s.now()
	var next DPDPPolicy
	err := s.repo.AdminMutate(func(st *adminState) error {
		if st.DPDP == nil {
			st.DPDP = map[string]DPDPPolicy{}
		}
		cur, ok := st.DPDP[a.Org.ID]
		if !ok {
			cur = defaultDPDPPolicy(a.Org.ID)
		}
		if req.Payroll != nil {
			cur.PayrollRetentionDays = *req.Payroll
		}
		if req.Register != nil {
			cur.RegisterRetentionDays = *req.Register
		}
		cur.ErasureMode = dpdpErasureAnonymize
		if req.DPO != nil {
			cur.DPOEmail = dpo
		}
		cur.OrgID, cur.UpdatedBy, cur.UpdatedAt = a.Org.ID, a.User.Email, &now
		st.DPDP[a.Org.ID] = cur
		next = cur
		return nil
	})
	if err != nil {
		return repoErr(err)
	}
	s.auditBy(a, a.Org.ID, "dpdp.policy_changed", a.Org.ID, "payroll "+strconv.Itoa(next.PayrollRetentionDays)+"d, registers "+strconv.Itoa(next.RegisterRetentionDays)+"d, erasure "+next.ErasureMode+", by "+a.User.Email, r)
	writeJSON(w, http.StatusOK, s.dpdpPolicyView(a.Org.ID))
	return nil
}

// ---------- data subject rights ----------

var dpdpForbidden = &apiError{Status: http.StatusForbidden, Code: "forbidden", Msg: "data subject requests need security.manage or privacy.manage, outside a support grant and without a location scope"}

func dpdpRightsOnly(a *authCtx) *apiError {
	if a == nil || a.Grant != nil || a.roleScopedOnly() || !(a.can("security.manage") || a.can("privacy.manage")) {
		return dpdpForbidden
	}
	if a.notAssigned != "" {
		return errNotAssigned(a.notAssigned)
	}
	if a.unknownClient {
		return errNotFoundAPI
	}
	return nil
}

// dpdpSubjectRef is a one-way reference to a person for the audit log.
func dpdpSubjectRef(orgID, code string) string {
	h := sha256.Sum256([]byte("records-dpdp-subject:" + orgID + "|" + code))
	return "dsr_" + hex.EncodeToString(h[:6])
}

func cleanEmployeeCode(v string) (string, *apiError) {
	v = strings.TrimSpace(v)
	if v == "" || len(v) > 64 || strings.ContainsAny(v, "\r\n\t") {
		return "", &apiError{Status: http.StatusUnprocessableEntity, Code: "validation_failed", Msg: "employee_code is required",
			Extra: map[string]any{"fields": map[string]string{"employee_code": "Enter the employee code (max 64 characters)."}}}
	}
	return v, nil
}

// dpdpDatasets returns the org's datasets that hold the employee, read in
// full (Dataset prefers the stored document when the relational copy lost rows).
func (s *Server) dpdpDatasets(orgID, code, onlyID string) ([]workforce.Dataset, error) {
	list, err := s.repo.ListDatasets(orgID)
	if err != nil {
		return nil, err
	}
	var out []workforce.Dataset
	for _, d := range list {
		if onlyID != "" && d.ID != onlyID {
			continue
		}
		full, err := s.repo.Dataset(orgID, d.ID)
		if err != nil {
			continue
		}
		if datasetHolds(full, code) {
			out = append(out, full)
		}
	}
	return out, nil
}

func datasetHolds(d workforce.Dataset, code string) bool {
	for _, e := range d.Employees {
		if e.Code == code {
			return true
		}
	}
	for _, m := range d.Months {
		if m.EmployeeCode == code {
			return true
		}
	}
	return false
}

// GET /admin/dpdp/export?employee_code=...&dataset_id=...
func (s *Server) handleDPDPExport(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	if e := dpdpRightsOnly(a); e != nil {
		return e
	}
	q := r.URL.Query()
	code, e := cleanEmployeeCode(q.Get("employee_code"))
	if e != nil {
		return e
	}
	dsID := strings.TrimSpace(q.Get("dataset_id"))
	if dsID != "" && !validID(dsID) {
		return errNotFoundAPI
	}
	sets, err := s.dpdpDatasets(a.Org.ID, code, dsID)
	if err != nil {
		return repoErr(err)
	}
	if len(sets) == 0 {
		return errf(http.StatusNotFound, "employee_not_found", "no stored record has this employee code")
	}
	type dsOut struct {
		DatasetID string                  `json:"dataset_id"`
		Name      string                  `json:"name"`
		CreatedAt time.Time               `json:"created_at"`
		Employee  []workforce.Employee    `json:"employee"`
		Months    []workforce.MonthRecord `json:"wage_rows"`
	}
	out := []dsOut{}
	rows := 0
	for _, d := range sets {
		x := dsOut{DatasetID: d.ID, Name: d.Name, CreatedAt: d.CreatedAt, Employee: []workforce.Employee{}, Months: []workforce.MonthRecord{}}
		for _, emp := range d.Employees {
			if emp.Code == code {
				x.Employee = append(x.Employee, emp)
			}
		}
		for _, m := range d.Months {
			if m.EmployeeCode == code {
				x.Months = append(x.Months, m)
			}
		}
		rows += len(x.Months)
		out = append(out, x)
	}
	ref := dpdpSubjectRef(a.Org.ID, code)
	pol, _ := s.dpdpPolicy(a.Org.ID)
	s.auditBy(a, a.Org.ID, "dpdp.data_export", ref, "exported "+strconv.Itoa(len(out))+" dataset(s), "+strconv.Itoa(rows)+" wage row(s) for subject "+ref, r)
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Disposition", `attachment; filename="dpdp-export-`+ref+`.json"`)
	writeJSON(w, http.StatusOK, map[string]any{"format": "records.dpdp.export.v1", "org_id": a.Org.ID, "employee_code": code, "subject_ref": ref,
		"generated_at": s.now(), "generated_by": a.User.Email, "dpo_email": pol.DPOEmail, "datasets": out,
		"counts": map[string]int{"datasets": len(out), "wage_rows": rows}})
	return nil
}

// employeeKeep are the master fields erasure keeps: none identifies the
// person; the registers need them to classify the wage rows.
var employeeKeep = map[string]bool{"Gender": true, "DOJ": true, "DOL": true, "Designation": true, "Department": true,
	"SkillCategory": true, "Nature": true, "EngagedVia": true, "Contractor": true, "LocationID": true, "WeeklyOffDay": true,
	"NatureOfWork": true, "PayScale": true, "PensionScheme": true, "FnFStatus": true, "GratuityFormsFiled": true,
	"GratuityFormsFiledDate": true, "Nationality": true, "EducationLevel": true}

// anonymizeEmployee blanks every personal field of the master (every string
// field not in employeeKeep, so a field added later is erased by default).
func anonymizeEmployee(e workforce.Employee, pseudo string) workforce.Employee {
	v := reflect.ValueOf(&e).Elem()
	t := v.Type()
	for i := 0; i < t.NumField(); i++ {
		f := v.Field(i)
		if f.Kind() == reflect.String && f.CanSet() && !employeeKeep[t.Field(i).Name] {
			f.SetString("")
		}
	}
	e.Code, e.Name = pseudo, "Erased employee "+pseudo
	return e
}

// POST /admin/dpdp/erase {employee_code, dataset_id?, confirm}
func (s *Server) handleDPDPErase(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	if e := dpdpRightsOnly(a); e != nil {
		return e
	}
	var req struct {
		Code      string `json:"employee_code"`
		DatasetID string `json:"dataset_id"`
		Confirm   string `json:"confirm"`
	}
	if e := decodeJSON(r, &req); e != nil {
		return e
	}
	code, e := cleanEmployeeCode(req.Code)
	if e != nil {
		return e
	}
	if strings.TrimSpace(req.Confirm) != "ERASE "+code {
		return &apiError{Status: http.StatusUnprocessableEntity, Code: "confirmation_required", Msg: "type ERASE " + code + " to confirm",
			Extra: map[string]any{"fields": map[string]string{"confirm": "Type ERASE " + code + " to confirm."}}}
	}
	dsID := strings.TrimSpace(req.DatasetID)
	if dsID != "" && !validID(dsID) {
		return errNotFoundAPI
	}
	if s.retentionFor(a.Org.ID).LegalHold {
		return errf(http.StatusConflict, "legal_hold", "this organisation is on legal hold; erasure is suspended until the hold is lifted")
	}
	sets, err := s.dpdpDatasets(a.Org.ID, code, dsID)
	if err != nil {
		return repoErr(err)
	}
	if len(sets) == 0 {
		return errf(http.StatusNotFound, "employee_not_found", "no stored record has this employee code")
	}
	ref := dpdpSubjectRef(a.Org.ID, code)
	pseudo := "ERASED-" + strings.TrimPrefix(ref, "dsr_")
	masters, rows := 0, 0
	ids := []string{}
	for _, d := range sets {
		for i, emp := range d.Employees {
			if emp.Code == code {
				d.Employees[i] = anonymizeEmployee(emp, pseudo)
				masters++
			}
		}
		for i, m := range d.Months {
			if m.EmployeeCode == code {
				d.Months[i].EmployeeCode = pseudo
				d.Months[i].Remarks = "" // free text may name the person
				rows++
			}
		}
		if err := s.repo.PutDataset(d); err != nil {
			return repoErr(err)
		}
		ids = append(ids, d.ID)
	}
	s.auditBy(a, a.Org.ID, "dpdp.data_erase", ref, "anonymised subject "+ref+" in "+strconv.Itoa(len(ids))+" dataset(s): "+strconv.Itoa(masters)+" master record(s), "+strconv.Itoa(rows)+" wage row(s) re-keyed; wage figures kept", r)
	writeJSON(w, http.StatusOK, map[string]any{"subject_ref": ref, "pseudonym": pseudo, "mode": dpdpErasureAnonymize, "dataset_ids": ids,
		"counts": map[string]int{"datasets": len(ids), "employee_records": masters, "wage_rows": rows},
		"note":   "Personal identifiers were removed and the employee code replaced by a pseudonym; wage figures and register totals are unchanged. Register packs generated earlier are not rewritten; they expire under the retention settings."})
	return nil
}

func (s *Server) registerDPDPRoutes(rt *router) {
	rt.addCap("GET", "/admin/dpdp-policy", "security.manage", s.handleGetDPDPPolicy)
	rt.addCap("PUT", "/admin/dpdp-policy", "security.manage", s.handlePutDPDPPolicy)
	// security.manage or privacy.manage: checked in dpdpRightsOnly
	rt.addCap("GET", "/admin/dpdp/export", "workspace.read", s.handleDPDPExport)
	rt.addCap("POST", "/admin/dpdp/erase", "workspace.read", s.handleDPDPErase)
}
