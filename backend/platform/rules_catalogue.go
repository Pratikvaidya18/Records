// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

// Validation rule catalogue (public) and organisation validation masters
// (workstream F).
//
//	GET  /validation/rules               public catalogue: every rule with its id, origin, family,
//	                                     bucket, title, tier, severity, flags, legal reference,
//	                                     provenance and effective dates, plus counts per tier
//	GET  /masters                        the organisation's five masters (owner column definitions)
//	GET  /masters/template.xlsx          upload template: one sheet per master, exact owner columns
//	GET  /masters/{name}                 one master; mw_rates?seed=1&state=… also lists the owner's
//	                                     minimum-wage rows the engine uses as the seed
//	PUT  /masters/{name}                 replace one master ({"rows": [...]})
//	POST /masters/{name}/upload          replace one master from an .xlsx sheet or .csv (multipart "file")
//
// Masters are stored per organisation in DataDir/masters/<org>.json. The
// validation engine reads them through compFor (store_review.go) and the
// bundle worker refuses register items blocked by owner register-blocking
// or stop-run rules (bundleRegisterBlock).

import (
	"bytes"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"sync"
	"time"

	"interim-registers/compliance"
	"interim-registers/workforce"
)

func (s *Server) registerRuleRoutes(rt *router) {
	rt.add("GET", "/validation/rules", false, s.handleRuleCatalogue)
	rt.addCap("GET", "/masters", "workspace.read", s.handleGetMasters)
	rt.addCap("GET", "/masters/template.xlsx", "workspace.read", s.handleMastersTemplate)
	rt.addCap("GET", "/masters/{name}", "workspace.read", s.handleGetMaster)
	rt.addCap("PUT", "/masters/{name}", "organization.manage", s.handlePutMaster)
	rt.addCap("POST", "/masters/{name}/upload", "organization.manage", s.handleUploadMaster)
}

// ---------- catalogue ----------

type ruleView struct {
	ID                   string               `json:"id"`
	Origin               string               `json:"origin"`
	Family               string               `json:"family"`
	Bucket               string               `json:"exception_bucket"`
	RuleGroup            string               `json:"rule_group,omitempty"`
	Title                string               `json:"title"`
	Description          string               `json:"description"`
	Tier                 string               `json:"tier"`
	Severity             string               `json:"severity"`
	OwnerSeverity        string               `json:"owner_severity,omitempty"`
	Flags                compliance.RuleFlags `json:"flags"`
	FixHint              string               `json:"fix_hint,omitempty"`
	LegalRef             string               `json:"legal_ref"`
	Provenance           workforce.Provenance `json:"provenance"`
	EffectiveFrom        string               `json:"effective_from,omitempty"`
	EffectiveTo          string               `json:"effective_to,omitempty"`
	LegacyCode           string               `json:"legacy_code,omitempty"`
	ImplementationStatus string               `json:"implementation_status"`
	StatusReason         string               `json:"status_reason,omitempty"`
	Interpretation       string               `json:"interpretation,omitempty"`
}

var rulesCatalogueOnce struct {
	sync.Once
	body []byte
}

func (s *Server) handleRuleCatalogue(w http.ResponseWriter, r *http.Request, _ params, _ *authCtx) *apiError {
	rulesCatalogueOnce.Do(func() {
		cat := compliance.Rules()
		own, cum := compliance.RuleCountsByTier()
		byFam, byOrigin, byStatus, byProv, byBucket := map[string]int{}, map[string]int{}, map[string]int{}, map[string]int{}, map[string]int{}
		views := make([]ruleView, 0, len(cat.Rules))
		for _, x := range cat.Rules {
			byFam[x.Family]++
			byOrigin[x.Origin]++
			byStatus[x.ImplementationStatus]++
			byProv[x.Provenance.Status]++
			byBucket[x.ExceptionBucket]++
			views = append(views, ruleView{ID: x.ID, Origin: x.Origin, Family: x.Family, Bucket: x.ExceptionBucket, RuleGroup: x.RuleGroup, Title: x.Title,
				Description: x.Description, Tier: x.Tier, Severity: x.Severity, OwnerSeverity: x.OwnerSeverity, Flags: x.Flags, FixHint: x.FixHint,
				LegalRef: x.LegalRef, Provenance: x.Provenance, EffectiveFrom: x.EffectiveFrom, EffectiveTo: x.EffectiveTo, LegacyCode: x.LegacyCode,
				ImplementationStatus: x.ImplementationStatus, StatusReason: x.StatusReason, Interpretation: x.Interpretation})
		}
		fams := []map[string]any{}
		for _, f := range compliance.RuleFamilyLabels {
			fams = append(fams, map[string]any{"id": f.ID, "label": f.Label, "rules": byFam[f.ID]})
		}
		body, _ := json.Marshal(map[string]any{
			"version": cat.Version, "note": cat.Note, "total": len(views),
			"counts": map[string]any{"by_tier": own, "plan_cumulative": cum, "by_family": byFam, "by_origin": byOrigin,
				"by_implementation_status": byStatus, "by_provenance_status": byProv, "by_bucket": byBucket},
			"families": fams, "rules": views,
		})
		rulesCatalogueOnce.body = body
	})
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(rulesCatalogueOnce.body)
	return nil
}

// ---------- masters ----------

// rulesMasterDefs maps API names to the owner's sheet names, in template order.
var rulesMasterDefs = []struct{ api, sheet string }{
	{"component_mapping", "Component_Mapping_Master"},
	{"statutory_rates", "Statutory_Rates_Master"},
	{"company_policy", "Company_Policy_Master"},
	{"mw_rates", "MW_Rate_Master"},
	{"designation_mw", "Designation_to_MW_Map"},
}

// rulesMastersRepo stores the organisation masters. Handlers depend on this
// interface only, so the PostgreSQL store can replace the file store.
type rulesMastersRepo interface {
	get(orgID string) (workforce.OrgMasters, error)
	update(orgID string, fn func(*workforce.OrgMasters)) (workforce.OrgMasters, error)
}

// mastersStore is the file implementation: one JSON document per organisation.
type mastersStore struct {
	mu  sync.Mutex
	dir string
}

var rulesMasterStores sync.Map // DataDir → *mastersStore

func (s *Server) masters() rulesMastersRepo {
	v, _ := rulesMasterStores.LoadOrStore(s.cfg.DataDir, &mastersStore{dir: filepath.Join(s.cfg.DataDir, "masters")})
	return v.(*mastersStore)
}

func (m *mastersStore) path(orgID string) string {
	return filepath.Join(m.dir, strings.Map(func(r rune) rune {
		if r == '/' || r == '\\' || r == '.' {
			return '_'
		}
		return r
	}, orgID)+".json")
}

func (m *mastersStore) get(orgID string) (workforce.OrgMasters, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.load(orgID)
}

func (m *mastersStore) load(orgID string) (workforce.OrgMasters, error) {
	var out workforce.OrgMasters
	b, err := os.ReadFile(m.path(orgID))
	if errors.Is(err, os.ErrNotExist) {
		return out, nil
	}
	if err != nil {
		return out, fmt.Errorf("read masters of %s: %w", orgID, err)
	}
	if err := json.Unmarshal(b, &out); err != nil {
		return out, fmt.Errorf("decode masters of %s: %w", orgID, err)
	}
	return out, nil
}

func (m *mastersStore) update(orgID string, fn func(*workforce.OrgMasters)) (workforce.OrgMasters, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	cur, err := m.load(orgID)
	if err != nil {
		return cur, err
	}
	fn(&cur)
	if err := os.MkdirAll(m.dir, 0o700); err != nil {
		return cur, fmt.Errorf("create masters directory: %w", err)
	}
	b, err := json.MarshalIndent(cur, "", " ")
	if err != nil {
		return cur, fmt.Errorf("encode masters of %s: %w", orgID, err)
	}
	if err := writeFileAtomic(m.path(orgID), b); err != nil {
		return cur, fmt.Errorf("write masters of %s: %w", orgID, err)
	}
	return cur, nil
}

// orgMasters returns the organisation's masters (empty when none recorded).
func (s *Server) orgMasters(orgID string) (workforce.OrgMasters, bool) {
	m, err := s.masters().get(orgID)
	if err != nil {
		return m, false
	}
	m.ComponentMapping = rulesMergeClassification(m.ComponentMapping, s.componentMaster(orgID))
	n := len(m.ComponentMapping) + len(m.StatutoryRates) + len(m.CompanyPolicy) + len(m.MWRates) + len(m.DesignationMW)
	return m, n > 0
}

// rulesMergeClassification overlays the RUN07 classification (workstream B,
// keyed by earning/deduction key) on the uploaded Component_Mapping_Master so
// the rules and the classification step never disagree: the classification
// step is where the user confirms a head, so its fields win.
func rulesMergeClassification(rows []workforce.ComponentMapping, cls map[string]ComponentMaster) []workforce.ComponentMapping {
	if len(cls) == 0 {
		return rows
	}
	at := map[string]int{}
	for i, r := range rows {
		at[r.SalaryHead] = i
	}
	keys := make([]string, 0, len(cls))
	for k := range cls {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		c := cls[k]
		row := workforce.ComponentMapping{SalaryHead: k}
		i, ok := at[k]
		if ok {
			row = rows[i]
		}
		for _, f := range []struct {
			dst *string
			v   string
		}{{&row.HeadType, c.HeadType}, {&row.IsRegular, c.IsRegular},
			{&row.PFIncludible, c.PFIncludible}, {&row.ESIIncludible, c.ESIIncludible}, {&row.MWIncludible, c.MWIncludible},
			{&row.BonusRelated, c.BonusRelated}, {&row.LeaveEncashment, c.LeaveEncashment}, {&row.OTRelated, c.OTRelated}} {
			if f.v != "" {
				*f.dst = f.v
			}
		}
		if ok {
			rows[i] = row
		} else {
			rows = append(rows, row)
		}
	}
	return rows
}

// withMasters applies the organisation's validation masters to an engine
// that supports them (called from compFor).
func (s *Server) withMasters(orgID string, c workforce.Compliance) workforce.Compliance {
	if mv, ok := c.(workforce.MasterValidator); ok {
		if m, ok := s.orgMasters(orgID); ok {
			return mv.WithMasters(m)
		}
	}
	return c
}

// masterSlot returns a pointer to the rows of one master and its row type.
func masterSlot(m *workforce.OrgMasters, name string) (any, reflect.Type, bool) {
	switch name {
	case "component_mapping":
		return &m.ComponentMapping, reflect.TypeOf(workforce.ComponentMapping{}), true
	case "statutory_rates":
		return &m.StatutoryRates, reflect.TypeOf(workforce.StatutoryRate{}), true
	case "company_policy":
		return &m.CompanyPolicy, reflect.TypeOf(workforce.CompanyPolicy{}), true
	case "mw_rates":
		return &m.MWRates, reflect.TypeOf(workforce.MWRate{}), true
	case "designation_mw":
		return &m.DesignationMW, reflect.TypeOf(workforce.DesignationMW{}), true
	}
	return nil, nil, false
}

// masterColumns lists the JSON column names of a row type (owner column order).
func masterColumns(t reflect.Type) []string {
	var out []string
	for i := 0; i < t.NumField(); i++ {
		out = append(out, strings.Split(t.Field(i).Tag.Get("json"), ",")[0])
	}
	return out
}

// rulesMasterRequired returns the owner's required columns (marked * in the workbook).
var rulesMasterRequired = map[string][]string{
	"component_mapping": {"salary_head", "head_type", "is_regular", "pf_includible", "esi_includible", "mw_includible"},
	"statutory_rates":   {"effective_from", "esi_wage_ceiling", "esi_emp_rate", "esi_er_rate", "pf_emp_rate", "pf_er_rate"},
	"company_policy":    {"company_code", "wage_payment_due_day"},
	"mw_rates":          {"state", "skill_category", "effective_from"},
	"designation_mw":    {"company_code", "state", "company_designation", "mw_skill_category"},
}

var rulesMasterEnums = map[string][]string{
	"head_type": {"Earning", "Deduction", "Statutory"}, "is_regular": {"Y", "N"},
	"pf_includible": {"Include", "Exclude", "Conditional", "Review"}, "esi_includible": {"Include", "Exclude", "Conditional", "Review"},
	"mw_includible": {"Include", "Exclude", "Conditional", "Review"}, "bonus_related": {"Y", "N"}, "leave_encashment": {"Y", "N"},
	"ot_related": {"Y", "N"}, "leave_encashment_mode": {"SeparationOnly", "AnnualWindow", "NotAllowed"}, "confidence": {"High", "Medium", "Low"},
}

var rulesMasterDates = map[string]bool{"effective_from": true, "effective_to": true, "approved_on": true}
var rulesMasterNumbers = map[string]bool{"esi_wage_ceiling": true, "esi_emp_rate": true, "esi_er_rate": true, "pf_emp_rate": true, "pf_er_rate": true,
	"pf_eps_rate": true, "pf_ceiling": true, "bonus_min_percent": true, "bonus_max_percent": true, "wage_payment_due_day": true, "ot_rate_multiplier": true, "rest_day_pay_multiplier": true, "holiday_pay_multiplier": true,
	"mw_rate_daily": true, "mw_rate_monthly": true}

// validateMasterRows checks required columns, enumerations, dates and numbers.
func validateMasterRows(name string, rows []map[string]string) []string {
	var errs []string
	for i, row := range rows {
		for _, c := range rulesMasterRequired[name] {
			if strings.TrimSpace(row[c]) == "" {
				errs = append(errs, fmt.Sprintf("row %d: %s is required", i+1, c))
			}
		}
		for c, v := range row {
			v = strings.TrimSpace(v)
			if v == "" {
				continue
			}
			if allowed := rulesMasterEnums[c]; len(allowed) > 0 && !containsFold(allowed, v) {
				errs = append(errs, fmt.Sprintf("row %d: %s must be one of %s", i+1, c, strings.Join(allowed, ", ")))
			}
			if rulesMasterDates[c] && !isISODate(v) {
				errs = append(errs, fmt.Sprintf("row %d: %s must be a date YYYY-MM-DD", i+1, c))
			}
			if rulesMasterNumbers[c] {
				if _, ok, err := compliance.ParseDec(v); err != nil || !ok {
					errs = append(errs, fmt.Sprintf("row %d: %s must be a plain decimal", i+1, c))
				}
			}
		}
		if len(errs) > 50 {
			errs = append(errs, "too many errors")
			break
		}
	}
	return errs
}

func containsFold(xs []string, v string) bool {
	for _, x := range xs {
		if strings.EqualFold(x, v) {
			return true
		}
	}
	return false
}

func isISODate(s string) bool {
	_, err := time.Parse("2006-01-02", s)
	return err == nil
}

func rowsToTyped(name string, rows []map[string]string, m *workforce.OrgMasters) error {
	slot, t, ok := masterSlot(m, name)
	if !ok {
		return fmt.Errorf("unknown master")
	}
	cols := masterColumns(t)
	sl := reflect.MakeSlice(reflect.SliceOf(t), 0, len(rows))
	for _, row := range rows {
		v := reflect.New(t).Elem()
		for i, c := range cols {
			v.Field(i).SetString(strings.TrimSpace(row[c]))
		}
		sl = reflect.Append(sl, v)
	}
	reflect.ValueOf(slot).Elem().Set(sl)
	return nil
}

func typedToRows(name string, m *workforce.OrgMasters) []map[string]string {
	slot, t, ok := masterSlot(m, name)
	if !ok {
		return nil
	}
	cols := masterColumns(t)
	sv := reflect.ValueOf(slot).Elem()
	out := make([]map[string]string, 0, sv.Len())
	for i := 0; i < sv.Len(); i++ {
		row := map[string]string{}
		for j, c := range cols {
			row[c] = sv.Index(i).Field(j).String()
		}
		out = append(out, row)
	}
	return out
}

func masterSheet(name string) string {
	for _, d := range rulesMasterDefs {
		if d.api == name {
			return d.sheet
		}
	}
	return ""
}

func (s *Server) handleGetMasters(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	m, err := s.masters().get(a.Org.ID)
	if err != nil {
		return repoErr(err)
	}
	out := []map[string]any{}
	for _, d := range rulesMasterDefs {
		_, t, _ := masterSlot(&m, d.api)
		out = append(out, map[string]any{"name": d.api, "sheet": d.sheet, "columns": masterColumns(t), "required": rulesMasterRequired[d.api],
			"rows": typedToRows(d.api, &m)})
	}
	writeJSON(w, http.StatusOK, map[string]any{"masters": out,
		"mw_seed": map[string]any{"rows": len(compliance.RuleMWEntries("")), "states": compliance.RuleMWStates(),
			"note": "The owner's minimum-wage matrices are the built-in seed of MW_Rate_Master (owner_supplied_unverified). Organisation rows take precedence over the seed."},
		"note": "Statutory_Rates_Master is recorded for reference: the engine's sourced parameters remain authoritative, so an organisation cannot lower a statutory rate."})
	return nil
}

func (s *Server) handleGetMaster(w http.ResponseWriter, r *http.Request, p params, a *authCtx) *apiError {
	name := p["name"]
	m, err := s.masters().get(a.Org.ID)
	if err != nil {
		return repoErr(err)
	}
	_, t, ok := masterSlot(&m, name)
	if !ok {
		return errf(http.StatusNotFound, "not_found", "unknown master %q", name)
	}
	out := map[string]any{"name": name, "sheet": masterSheet(name), "columns": masterColumns(t), "required": rulesMasterRequired[name], "rows": typedToRows(name, &m)}
	if name == "mw_rates" { // team gaps item 10: derived rates, zones, change log
		out["rows"] = mwRateRowsView(m.MWRates)
		out["zones"] = compliance.MWZonedStates(m.MWRates)
		out["days_per_month"] = compliance.MWDaysPerMonth
		log := make([]workforce.MasterChange, 0, len(m.MWRatesLog))
		for i := len(m.MWRatesLog) - 1; i >= 0; i-- { // newest first, without the removed tables
			c := m.MWRatesLog[i]
			c.Previous = nil
			log = append(log, c)
		}
		out["log"] = log
		out["can_edit"] = a.can("organization.manage")
		// locations whose notices print entered wage rows instead of these rates
		out["entered_wage_rate_locations"] = s.enteredWageRateLocations(a)
		out["entered_rule"] = noticeListRule
	}
	if name == "mw_rates" && r.URL.Query().Get("seed") == "1" {
		state := r.URL.Query().Get("state")
		if state == "" {
			return errf(http.StatusBadRequest, "state_required", "seed rows are listed per state: add ?state=")
		}
		var seed []map[string]string
		for _, e := range compliance.RuleMWEntries(state) {
			seed = append(seed, map[string]string{"state": e.State, "zone": e.Zone, "scheduled_employment": e.ScheduledEmployment, "skill_category": e.SkillCategory,
				"category": e.Category, "effective_from": e.EffectiveFrom, "effective_to": e.EffectiveTo, "mw_rate_monthly": fmtFloat(e.Monthly),
				"mw_rate_daily": fmtFloat(e.Daily), "source_ref": e.SourceFile() + " / " + e.Source.Sheet + " row " + fmt.Sprint(e.Source.Row), "conflict": e.Conflict, "id": e.ID})
		}
		out["seed"] = seed
	}
	writeJSON(w, http.StatusOK, out)
	return nil
}

func fmtFloat(f float64) string {
	if f == 0 {
		return ""
	}
	return strings.TrimRight(strings.TrimRight(fmt.Sprintf("%.2f", f), "0"), ".")
}

func (s *Server) handlePutMaster(w http.ResponseWriter, r *http.Request, p params, a *authCtx) *apiError {
	name := p["name"]
	if _, _, ok := masterSlot(&workforce.OrgMasters{}, name); !ok {
		return errf(http.StatusNotFound, "not_found", "unknown master %q", name)
	}
	var req struct {
		Rows []map[string]string `json:"rows"`
		Mode string              `json:"mode"` // mw_rates: add (default) | replace
	}
	if e := decodeJSON(r, &req); e != nil {
		return e
	}
	if name == "mw_rates" {
		return s.saveMWRates(w, a, req.Rows, req.Mode, "")
	}
	return s.saveMaster(w, a, name, req.Rows)
}

func (s *Server) saveMaster(w http.ResponseWriter, a *authCtx, name string, rows []map[string]string) *apiError {
	if len(rows) > 20000 {
		return errf(http.StatusRequestEntityTooLarge, "too_many_rows", "at most 20000 rows")
	}
	if errs := validateMasterRows(name, rows); len(errs) > 0 {
		return validationErr(errs)
	}
	var convErr error
	m, err := s.masters().update(a.Org.ID, func(m *workforce.OrgMasters) { convErr = rowsToTyped(name, rows, m) })
	if convErr != nil {
		return errf(http.StatusBadRequest, "invalid_master", "%v", convErr)
	}
	if err != nil {
		return repoErr(err)
	}
	writeJSON(w, http.StatusOK, map[string]any{"name": name, "rows": typedToRows(name, &m)})
	return nil
}

func (s *Server) handleMastersTemplate(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	m, _ := s.masters().get(a.Org.ID)
	sheets := []xlsxSheet{{Name: "README", Bold: 1, Rows: [][]string{
		{"Records validation masters (owner column definitions)"},
		{"One sheet per master. Row 1 holds the exact column names; columns marked * in the owner's definitions are required."},
		{"Upload a sheet to POST /api/v2/masters/{name}/upload (component_mapping, statutory_rates, company_policy, mw_rates, designation_mw); the upload replaces that master."},
		{"Dates YYYY-MM-DD; numbers as plain decimals; Y/N flags; enumerations as listed in the owner's workbook."},
	}}}
	for _, d := range rulesMasterDefs {
		_, t, _ := masterSlot(&m, d.api)
		cols := masterColumns(t)
		rows := [][]string{cols}
		for _, row := range typedToRows(d.api, &m) {
			var line []string
			for _, c := range cols {
				line = append(line, row[c])
			}
			rows = append(rows, line)
		}
		sheets = append(sheets, xlsxSheet{Name: d.sheet, Rows: rows, Bold: 1})
	}
	b, err := writeXLSX(sheets)
	if err != nil {
		return errf(http.StatusInternalServerError, "template_failed", "template could not be built")
	}
	w.Header().Set("Content-Type", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet")
	w.Header().Set("Content-Disposition", `attachment; filename="records-validation-masters.xlsx"`)
	_, _ = w.Write(b)
	return nil
}

func (s *Server) handleUploadMaster(w http.ResponseWriter, r *http.Request, p params, a *authCtx) *apiError {
	name := p["name"]
	_, t, ok := masterSlot(&workforce.OrgMasters{}, name)
	if !ok {
		return errf(http.StatusNotFound, "not_found", "unknown master %q", name)
	}
	r.Body = http.MaxBytesReader(w, r.Body, 5<<20)
	if err := r.ParseMultipartForm(5 << 20); err != nil {
		return errf(http.StatusBadRequest, "bad_upload", "multipart upload with a \"file\" field expected (max 5 MB)")
	}
	f, fh, err := r.FormFile("file")
	if err != nil {
		return errf(http.StatusBadRequest, "bad_upload", "file missing")
	}
	defer f.Close()
	data, err := io.ReadAll(f)
	if err != nil {
		return errf(http.StatusBadRequest, "bad_upload", "file could not be read")
	}
	var table [][]string
	switch strings.ToLower(filepath.Ext(fh.Filename)) {
	case ".xlsx":
		book, err := readXLSX(data)
		if err != nil {
			return errf(http.StatusBadRequest, "bad_upload", "%v", err)
		}
		sheet := masterSheet(name)
		rows, ok := book.Sheets[sheet]
		if !ok {
			return errf(http.StatusBadRequest, "sheet_missing", "the workbook has no sheet %q", sheet)
		}
		for _, row := range rows {
			var line []string
			for _, c := range row {
				if c.Formula || c.Error {
					return errf(http.StatusBadRequest, "formula_cell", "formula or error cells are not accepted; paste values")
				}
				line = append(line, c.V)
			}
			table = append(table, line)
		}
	case ".csv":
		rd := csv.NewReader(bytes.NewReader(data))
		rd.FieldsPerRecord = -1
		table, err = rd.ReadAll()
		if err != nil {
			return errf(http.StatusBadRequest, "bad_upload", "CSV could not be read: %v", err)
		}
	default:
		return errf(http.StatusBadRequest, "bad_upload", "upload an .xlsx (sheet %s) or a .csv", masterSheet(name))
	}
	if len(table) == 0 {
		return errf(http.StatusBadRequest, "empty", "no header row")
	}
	cols := masterColumns(t)
	idx := map[string]int{}
	for i, h := range table[0] {
		idx[strings.TrimSuffix(strings.TrimSpace(h), "*")] = i
	}
	for _, c := range rulesMasterRequired[name] {
		if _, ok := idx[c]; !ok {
			return errf(http.StatusBadRequest, "column_missing", "required column %q missing from the header row", c)
		}
	}
	var rows []map[string]string
	for _, line := range table[1:] {
		row := map[string]string{}
		empty := true
		for _, c := range cols {
			if i, ok := idx[c]; ok && i < len(line) {
				row[c] = strings.TrimSpace(line[i])
				if row[c] != "" {
					empty = false
				}
			}
		}
		if !empty {
			rows = append(rows, row)
		}
	}
	if name == "mw_rates" {
		return s.saveMWRates(w, a, rows, r.URL.Query().Get("mode"), filepath.Base(fh.Filename))
	}
	return s.saveMaster(w, a, name, rows)
}

// ---------- register blocks in bundle generation ----------

// bundleCheckSnapshot is the validation used while a bundle is produced.
// blocks come from the free tier and still decide whether a statutory rule
// refuses a register. free is that same report's findings: validation-summary.json
// and the bundle advisory PDF. premium is a second run at the org's
// effective tier when that tier is premium or higher. premiumAvailable is
// false when that run was not attempted or did not complete; the footer
// then uses free.
type bundleCheckSnapshot struct {
	blocks           []workforce.RuleBlock
	free             []workforce.Finding
	premium          []workforce.Finding
	premiumEntitled  bool
	premiumAvailable bool
	// incomplete: the free-tier checks did not complete (the run failed or
	// a rule stopped on an internal error). Registers still print, and
	// their footer says the checks did not complete.
	incomplete bool
}

var rulesBundleBlockCache sync.Map // bundle id → bundleCheckSnapshot

// bundleChecks validates the bundle once at the free tier. That is the
// mandatory summary. A later call for the same bundle reuses it.
func (s *Server) bundleChecks(b Bundle) bundleCheckSnapshot {
	if v, ok := rulesBundleBlockCache.Load(b.ID); ok {
		return v.(bundleCheckSnapshot)
	}
	snap := bundleCheckSnapshot{}
	ds, locs, e := s.scope(b.OrgID, b.Request.DatasetID, b.Request.LocationIDs, b.Request.Zones)
	if e == nil {
		var periods []string
		for _, p := range periodsBetween(b.Request.PeriodFrom, b.Request.PeriodTo) {
			if contains(ds.Periods, p) {
				periods = append(periods, p)
			}
		}
		sub := filterDataset(ds, locs, periods)
		rep, err := safeCall(func() workforce.ValidationReport {
			return s.compFor(b.OrgID).Validate(sub, locs, periods, workforce.TierFree)
		})
		if err == nil {
			snap.blocks = append(append([]workforce.RuleBlock{}, rep.StopRunBy...), rep.RegisterBlocks...)
			snap.free = rep.Findings
			snap.incomplete = len(rep.Incomplete) > 0
		} else {
			snap.incomplete = true
		}
		// Premium (or higher) entitlement: count the same tier the Premium
		// Advisory Report uses. A failed or unavailable run leaves
		// premiumAvailable false and the footer keeps the free count.
		tier, _, terr := s.effectiveTier(b.OrgID)
		if terr == nil && tierRank[tier] >= tierRank[workforce.TierPremium] {
			snap.premiumEntitled = true
			pre, perr := safeCall(func() workforce.ValidationReport {
				return s.compFor(b.OrgID).Validate(sub, locs, periods, tier)
			})
			if perr == nil {
				snap.premium = pre.Findings
				snap.premiumAvailable = true
			}
		}
	}
	v, _ := rulesBundleBlockCache.LoadOrStore(b.ID, snap)
	return v.(bundleCheckSnapshot)
}

// footerFindings chooses the list N is counted from. An entitlement of
// premium or higher uses that validation when it completed, including a
// completed run with no findings. Otherwise, including when the org is
// premium but the run did not complete, N is the free-tier count.
func footerFindings(entitledAtLeastPremium, premiumAvailable bool, free, premium []workforce.Finding) ([]workforce.Finding, bool) {
	if entitledAtLeastPremium && premiumAvailable {
		return premium, true
	}
	return free, false
}

func (snap bundleCheckSnapshot) footerFindings() ([]workforce.Finding, bool) {
	return footerFindings(snap.premiumEntitled, snap.premiumAvailable, snap.free, snap.premium)
}

// bundleRegisterBlock refuses a register only for a statutory failure.
// A starter-pack failure does not stop the register. The advisory footer
// is not decided here: every produced register uses observationCount.
func (s *Server) bundleRegisterBlock(b Bundle, it BundleItem, entry workforce.FormatEntry) (string, error) {
	hits := compliance.RegisterBlockedBy(s.bundleChecks(b).blocks, entry, it.LocationID, it.Period)
	return registerBlockDecision(hits, b.Request.PrintAnyway)
}

// observationCount is N on a register footer. It counts the chosen
// findings for this establishment and wage period. The chosen list is the
// premium (or higher) report when footerFindings says so, and the free
// report otherwise. The bundle advisory PDF always stays the free report.
//
// A finding with no location applies to every establishment in the bundle.
// A finding with no period applies to every wage period. A finding for
// another establishment or another month does not.
func observationCount(findings []workforce.Finding, locationID, period string) int {
	n := 0
	for _, f := range findings {
		if f.LocationID != "" && f.LocationID != locationID {
			continue
		}
		if f.Period != "" && f.Period != period {
			continue
		}
		n++
	}
	return n
}

// advisoryFooterLine is the formal register footer. It carries the count
// and no check code. Zero observations produce no line. premium names the
// Premium Advisory Report, which is the report a premium (or higher) org
// opens; the free count names the bundle advisory.
func advisoryFooterLine(n int, premium bool) string {
	if n <= 0 {
		return ""
	}
	word := "observations"
	if n == 1 {
		word = "observation"
	}
	report := "the Advisory Report"
	if premium {
		report = "the Premium Advisory Report"
	}
	return fmt.Sprintf("Prepared from data with %d open validation %s. Refer to %s.", n, word, report)
}

// withAdvisoryFooter puts the observation line first. Other data warnings
// (a renamed place, omitted trainees, pay rows without an employee) follow
// it. The line does not depend on which register template is being printed.
func withAdvisoryFooter(warn string, findings []workforce.Finding, locationID, period string, premium bool) string {
	line := advisoryFooterLine(observationCount(findings, locationID, period), premium)
	if line == "" {
		return warn
	}
	if strings.TrimSpace(warn) == "" {
		return line
	}
	return line + " " + warn
}

// advisoryIncompleteLine is the formal footer sentence when the checks did
// not complete. It carries no check code.
const advisoryIncompleteLine = "The validation checks for this data did not complete. Refer to the Advisory Report."

// withIncompleteFooter appends advisoryIncompleteLine when incomplete.
func withIncompleteFooter(warn string, incomplete bool) string {
	if !incomplete {
		return warn
	}
	if strings.TrimSpace(warn) == "" {
		return advisoryIncompleteLine
	}
	if strings.Contains(warn, "Refer to the") {
		// The observation line already names the report.
		return warn + " " + strings.TrimSuffix(advisoryIncompleteLine, " Refer to the Advisory Report.")
	}
	return warn + " " + advisoryIncompleteLine
}

// isDataAnomaly is an identity or duplicate check: employee code, name,
// UAN length, UAN or bank duplication. It is an anomaly on the advisory.
// It does not stop a register.
func isDataAnomaly(code string) bool {
	code = strings.TrimSpace(code)
	if code == "" {
		return false
	}
	if strings.HasPrefix(code, "INTE-") || strings.HasPrefix(code, "ID-") {
		return true
	}
	for _, r := range compliance.Rules().Rules {
		if r.ID != code && r.Code() != code && r.LegacyCode != code {
			continue
		}
		if r.Family == "identity_master" {
			return true
		}
		if r.Flags.AdvisoryOnly {
			return true
		}
	}
	return false
}

// blockWithholds is the register-withholding decision for one block. The
// engine sets Withholds from the catalogue (flags.withholds_register) and
// any published overlay; a block built elsewhere is decided by the same
// catalogue flag. Every other register-blocking flag is advisory.
func blockWithholds(h workforce.RuleBlock) bool {
	return h.Withholds || compliance.WithholdsRegister(h.RuleID)
}

func registerBlockDecision(hits []workforce.RuleBlock, printAnyway bool) (string, error) {
	if len(hits) == 0 {
		return "", nil
	}
	seen := map[string]bool{}
	var statutory []string
	for _, h := range hits {
		if seen[h.RuleID+h.Employee] {
			continue
		}
		seen[h.RuleID+h.Employee] = true
		// A missing employee name (INTE-002) withholds the register unless
		// the produce step was set to print anyway: a register must not print
		// a worker without a name. The engine decides from the catalogue.
		if !blockWithholds(h) {
			continue
		}
		msg := h.RuleID + ": " + h.Message
		if h.Employee != "" {
			msg += " [" + h.Employee + "]"
		}
		if h.FixHint != "" {
			msg += " — " + h.FixHint
		}
		statutory = append(statutory, msg)
	}
	if len(statutory) > 0 && !printAnyway {
		return "", fmt.Errorf("blocked by statutory validation %s", strings.Join(statutory, "; "))
	}
	// Printing continues. The advisory footer is applied to every template
	// from the free or premium finding count, not from this rule's label.
	return "", nil
}

// seedDemoMasters records synthetic validation masters for the demo company
// when the organisation has none, so the component-mapping and payment-policy
// rules evaluate the demo data instead of reporting every head unmapped.
func (s *Server) seedDemoMasters(orgID string) error {
	if _, ok := s.orgMasters(orgID); ok {
		return nil
	}
	cm := func(head, typ, reg, pf, esi, mw string) workforce.ComponentMapping {
		return workforce.ComponentMapping{SalaryHead: head, HeadType: typ, IsRegular: reg, PFIncludible: pf, ESIIncludible: esi, MWIncludible: mw,
			OTRelated: map[bool]string{true: "Y", false: "N"}[head == "ot_wages"], Notes: "Synthetic demo classification"}
	}
	_, err := s.masters().update(orgID, func(m *workforce.OrgMasters) {
		m.ComponentMapping = []workforce.ComponentMapping{
			cm("basic", "Earning", "Y", "Include", "Include", "Include"), cm("da", "Earning", "Y", "Include", "Include", "Include"),
			cm("hra", "Earning", "Y", "Exclude", "Include", "Exclude"), cm("conveyance", "Earning", "Y", "Exclude", "Include", "Exclude"),
			cm("special", "Earning", "Y", "Review", "Include", "Review"), cm("ot_wages", "Earning", "N", "Exclude", "Include", "Exclude"),
		}
		m.CompanyPolicy = []workforce.CompanyPolicy{{CompanyCode: "DEMO", WagePaymentDueDay: "7", WeeklyOffPattern: "Sunday", OTRateMultiplier: "2",
			LeaveEncashmentMode: "SeparationOnly", RoundingPolicy: "Nearest rupee", Notes: "Synthetic demo policy"}}
	})
	if err != nil {
		return fmt.Errorf("seed demo masters: %w", err)
	}
	return nil
}
