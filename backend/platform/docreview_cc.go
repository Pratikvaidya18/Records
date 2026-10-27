// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

// Contractor compliance (workstream Y) uses the Document Review service
// through its API, as any other module would (dogfooding):
//
//	POST /api/v2/cc/contracts/{id}/document-review {period}   cc.portal  open (or reuse) the month's review, copy the
//	                                                                     uploaded documents into it and run a pass
//	GET  /api/v2/cc/contracts/{id}/document-review?period=    cc.read    the review's status and remarks
//
// The calls go through /svc/docreview/v1 with svc.Client and Records' own
// service account, the organisation as tenant and an entitlement signed for
// its plan, exactly as the validation and reconciliation services are
// called (services_client.go). The event target is "internal:contractor_compliance",
// delivered in process; it records the outcome in the organisation's audit
// log. Records never accepts or rejects a contractor's document here: the
// principal employer's own review (cc.review) is unchanged.

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"interim-registers/docreview"
	drsvc "interim-registers/svc/docreview"
	"interim-registers/workforce"
)

const (
	drCCModule      = "contractor_compliance"
	drRecordsModule = "records" // Records' own service account (svc_wiring.go)
)

func (s *Server) registerCCDocReview() {
	s.router.addCap("POST", "/cc/contracts/{id}/document-review", "cc.portal", s.handleCCDocReviewStart)
	s.router.addCap("GET", "/cc/contracts/{id}/document-review", "cc.read", s.handleCCDocReviewGet)
	s.RegisterDocReviewModule(drCCModule, func(orgID string, payload []byte) {
		var p struct {
			SubmissionID string           `json:"submission_id"`
			ExternalRef  string           `json:"external_ref"`
			Event        string           `json:"event"`
			Status       docreview.Status `json:"status"`
		}
		if json.Unmarshal(payload, &p) == nil {
			s.auditSystem(orgID, "cc.document_review."+strings.TrimPrefix(p.Event, "docreview."), p.SubmissionID,
				fmt.Sprintf("%s: %s / %s, %d of %d submitted", p.ExternalRef, p.Status.State, p.Status.Compliance, p.Status.Submitted, p.Status.Required))
		}
	})
}

// drCCItems maps the contract's checklist to Document Review items. The PF
// and ESI challans are each two items: the statutory file (ECR / ESIC),
// whose figures are checked against the wage register, and the receipt.
func (s *Server) drCCItems(set CCSettings, c Contract, state string) ([]drItemInput, map[string]string) {
	var out []drItemInput
	from := map[string]string{} // DR item key → CC item key whose uploaded document fills it
	for _, it := range set.Checklist {
		if !it.Enabled || !ccApplies(it, c) {
			continue
		}
		switch it.Key {
		case "registers":
			if id := s.drWageFormat(state); id != "" {
				out = append(out, drItemInput{Key: "wage_register", Label: "Wage register for the month", DocType: "wage_register", FormatID: id})
			} else {
				out = append(out, drItemInput{Key: "wage_register", Label: it.Label, DocType: "wage_register", Kind: "proof"})
			}
			from["wage_register"] = it.Key
		case "pf_challan":
			out = append(out, drItemInput{Key: "pf_ecr", Label: "PF ECR 2.0 file", DocType: "ecr"},
				drItemInput{Key: "pf_challan", Label: "PF challan and payment acknowledgement", DocType: "pf_challan", RequiredFields: []string{"reference", "paid_on"}})
			from["pf_challan"] = it.Key
		case "esi_challan":
			out = append(out, drItemInput{Key: "esi_file", Label: "ESIC monthly contribution file", DocType: "esic_contribution"},
				drItemInput{Key: "esi_challan", Label: "ESI challan and acknowledgement", DocType: "esi_challan", RequiredFields: []string{"reference", "paid_on"}})
			from["esi_challan"] = it.Key
		default:
			typ := map[string]string{"clra_licence": "licence", "bocw_registration": "registration", "ismw_licence": "licence", "insurance_policy": "insurance_policy"}[it.Key]
			fields := map[string][]string{"amount_paid": {"amount", "paid_on"}, "validity": {"valid_to"}, "headcount": {"headcount"}}[it.Fields]
			if typ == "" {
				typ = "other"
			}
			req := it.Severity != "minor"
			out = append(out, drItemInput{Key: it.Key, Label: it.Label, DocType: typ, RequiredFields: fields, Required: &req})
			from[it.Key] = it.Key
		}
	}
	return out, from
}

// drWageFormat picks the library's wage register for the state, else the
// Central one.
func (s *Server) drWageFormat(state string) string {
	pick := ""
	for _, e := range s.lib.All() {
		t := strings.ToLower(e.Title)
		if e.Kind != "" && e.Kind != "register" {
			continue
		}
		if !(strings.Contains(t, "register of wages") || strings.Contains(t, "wage register") || strings.Contains(t, "muster roll cum")) {
			continue
		}
		if e.State == state {
			return e.ID
		}
		if e.State == "Central" && pick == "" {
			pick = e.ID
		}
	}
	return pick
}

// drCCClient calls the docreview service with Records' client.
func (s *Server) drCCClient(a *authCtx, op string, in, out any) *apiError {
	o, e := s.svcCall(a)
	if e != nil {
		return e
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	if err := s.svc.c.Call(ctx, drsvc.Name, op, o, in, out); err != nil {
		return svcAPIError(err)
	}
	return nil
}

func (s *Server) handleCCDocReviewStart(w http.ResponseWriter, r *http.Request, p params, a *authCtx) *apiError {
	c, e := s.ccContract(a, p["id"])
	if e != nil {
		return e
	}
	var in struct {
		Period string `json:"period"`
	}
	if e := decodeJSON(r, &in); e != nil {
		return e
	}
	if !validPeriod(in.Period) || !ccActive(c, in.Period) {
		return errf(http.StatusBadRequest, "invalid_period", "period must be YYYY-MM within the contract")
	}
	if s.svc == nil {
		return errf(http.StatusServiceUnavailable, "services_unavailable", "the reusable services are not configured")
	}
	ref := "cc:" + c.ID + ":" + in.Period
	var sub map[string]any
	created := false
	if id := s.drFindByRef(a.Org.ID, drRecordsModule, ref); id != "" {
		if e := s.drCCClient(a, "status", map[string]any{"submission_id": id}, &sub); e != nil {
			return e
		}
	} else {
		d, err := s.ccLoad(a.Org.ID)
		if err != nil {
			return repoErr(err)
		}
		loc := d.locs[c.LocationID]
		items, _ := s.drCCItems(d.set, c, loc.State)
		var roster []docreview.Employee
		emps := map[string]workforce.Employee{}
		if ds := d.dataset(in.Period); ds != nil {
			for _, x := range ds.Employees {
				emps[x.Code] = x
			}
		}
		for _, x := range d.assigns {
			if x.ContractID == c.ID && x.PeriodFrom <= in.Period && in.Period <= x.PeriodTo {
				e := emps[x.EmployeeCode]
				roster = append(roster, docreview.Employee{Code: x.EmployeeCode, Name: x.EmployeeName, UAN: e.UAN, ESINo: e.ESINo, Category: e.SkillCategory})
			}
		}
		parts := []drParticipantInput{{UserID: a.User.ID}}
		for _, u := range s.drCCInvited(a.Org.ID, c.ID) {
			if u != a.User.ID {
				parts = append(parts, drParticipantInput{UserID: u})
			}
		}
		req := drCreateReq{ExternalRef: ref, Title: fmt.Sprintf("%s · %s · %s", c.WorkOrder, loc.Name, in.Period), Period: in.Period, State: loc.State,
			Checklist: items, Roster: roster, Participants: parts, AuditorUserID: s.drCCAuditor(a.Org.ID, a.User.ID)}
		if e := s.drCCClient(a, "open", req, &sub); e != nil {
			return e
		}
		created = true
		// the events go to Records' own module, delivered in process
		id, _ := sub["id"].(string)
		if st, err := s.drStore(); err == nil {
			_ = st.mutate(func(x *drState) error {
				cur := x.Submissions[id]
				cur.CallbackURL = "internal:" + drCCModule
				x.Submissions[id] = cur
				return nil
			})
		}
	}
	id, _ := sub["id"].(string)
	// copy this month's (and standing) uploads that the review does not hold yet
	have := map[string]bool{}
	if docs, ok := sub["documents"].([]any); ok {
		for _, d := range docs {
			if m, ok := d.(map[string]any); ok {
				if h, ok := m["sha256"].(string); ok {
					have[h] = true
				}
			}
		}
	}
	docs, err := s.ccDocuments(a.Org.ID, c.ID)
	if err != nil {
		return repoErr(err)
	}
	set := s.ccSettingsFor(a.Org.ID)
	copied := 0
	for _, it := range set.Checklist {
		d := ccLatestDoc(docs, it.Key, in.Period, it.DueDay > 0)
		if d == nil || d.StatementOnly {
			continue
		}
		if !have[d.SHA256] {
			if data, err := s.hEvidenceBytes(ccDocBytesRef(*d)); err == nil {
				label := it.Key
				if it.Key == "registers" {
					label = "wage_register"
				}
				fields := map[string]string{}
				for k, v := range map[string]string{"reference": d.Reference, "amount": d.Amount, "paid_on": d.PaidOn, "valid_from": d.ValidFrom, "valid_to": d.ValidTo} {
					if v != "" {
						fields[k] = v
					}
				}
				if d.Headcount > 0 {
					fields["headcount"] = fmt.Sprint(d.Headcount)
				}
				up := map[string]any{"submission_id": id, "file_name": d.FileName, "content_base64": base64.StdEncoding.EncodeToString(data), "label": label, "fields": fields}
				if e := s.drCCClient(a, "upload", up, nil); e == nil {
					copied++
				}
			}
		}
		// the original ECR or ESIC file kept with a PF or ESI challan: no second upload
		statLabel := map[string]string{"pf_challan": "pf_ecr", "esi_challan": "esi_file"}[it.Key]
		if raw, ok := s.ccStatFileBytes(*d); ok && statLabel != "" && !have[d.Statutory.SHA256] {
			up := map[string]any{"submission_id": id, "file_name": d.Statutory.FileName, "content_base64": base64.StdEncoding.EncodeToString(raw), "label": statLabel}
			if e := s.drCCClient(a, "upload", up, nil); e == nil {
				copied++
			}
		}
	}
	if e := s.drCCClient(a, "review", map[string]any{"submission_id": id}, &sub); e != nil {
		return e
	}
	writeJSON(w, http.StatusOK, map[string]any{"submission_id": id, "created": created, "documents_copied": copied, "submission": sub,
		"myspace": "The review card is in MySpace for you and the contract's invited users."})
	return nil
}

func (s *Server) handleCCDocReviewGet(w http.ResponseWriter, r *http.Request, p params, a *authCtx) *apiError {
	c, e := s.ccContract(a, p["id"])
	if e != nil {
		return e
	}
	period := r.URL.Query().Get("period")
	if !validPeriod(period) {
		return errf(http.StatusBadRequest, "invalid_period", "period must be YYYY-MM")
	}
	if s.svc == nil {
		return errf(http.StatusServiceUnavailable, "services_unavailable", "the reusable services are not configured")
	}
	id := s.drFindByRef(a.Org.ID, drRecordsModule, "cc:"+c.ID+":"+period)
	if id == "" {
		return errf(http.StatusNotFound, "no_review", "no document review was started for this contract and month")
	}
	var sub map[string]any
	if e := s.drCCClient(a, "status", map[string]any{"submission_id": id}, &sub); e != nil {
		return e
	}
	writeJSON(w, http.StatusOK, sub)
	return nil
}

func (s *Server) drCCInvited(orgID, contractID string) []string {
	st, err := s.ccStore()
	if err != nil {
		return nil
	}
	var out []string
	st.read(func(x *ccState) {
		for _, acc := range x.Access {
			if acc.OrgID == orgID && contains(acc.ContractIDs, contractID) {
				out = append(out, acc.UserID)
			}
		}
	})
	return out
}

// drCCAuditor prefers the principal employer's user in the tenant, so the
// contractor does not decide on its own documents.
func (s *Server) drCCAuditor(orgID, self string) string {
	users, err := s.repo.ListUsers(orgID)
	if err != nil {
		return ""
	}
	for _, u := range users {
		if u.Role == "principal_employer" && u.ID != self {
			return u.ID
		}
	}
	return ""
}
