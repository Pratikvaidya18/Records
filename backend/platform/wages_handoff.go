// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

// Code on Wages s.2(y) restructuring hand-off to wages.complymgmt.ai in three
// steps the user performs: (1) download the restructuring workbook, (2) open
// the wages site and upload it there, (3) bring the restructured component
// structure back and re-validate. Records never sends data to the other site.
//
//   GET  /restructure/handoff                         public: site address and steps
//   GET  /restructure/workbook.xlsx?dataset_id&period  Platinum: the workbook
//   POST /restructure/import                          the returned structure (xlsx/csv)

import (
	"encoding/csv"
	"encoding/json"
	"fmt"
	"io"
	"math/big"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"interim-registers/compliance"
	"interim-registers/workforce"
)

const (
	wagesDefaultURL     = "https://wages.complymgmt.ai"
	wagesStructureSheet = "Component structure"
	wagesImportMaxBytes = 2 << 20
	wagesCMSKey         = "wages.url"
)

// wagesSiteURL is the restructuring site: the CMS value (ADM01, block
// wages.url) when published, else RECORDS_WAGES_URL, else the default.
// Only absolute http(s) addresses without credentials are accepted.
func (s *Server) wagesSiteURL() string {
	if v := strings.TrimSpace(s.cmsBlock(wagesCMSKey)); v != "" && cmsSafeLink(v) {
		return strings.TrimRight(v, "/")
	}
	var reg string
	if s.settingIfSet("", "integrations.wages_url", &reg) && cmsSafeLink(reg) { // workstream K (settings.go)
		return strings.TrimRight(reg, "/")
	}
	if v := strings.TrimSpace(os.Getenv("RECORDS_WAGES_URL")); v != "" && cmsSafeLink(v) {
		return strings.TrimRight(v, "/")
	}
	return wagesDefaultURL
}

// cmsBlock returns one published CMS copy block ("" when unset).
func (s *Server) cmsBlock(key string) string {
	v, ok := s.publishedConfig("content")
	if !ok {
		return ""
	}
	var d struct {
		Blocks map[string]string `json:"blocks"`
	}
	if json.Unmarshal(v.Data, &d) != nil {
		return ""
	}
	return d.Blocks[key]
}

func wagesHost(u string) string {
	if p, err := url.Parse(u); err == nil && p.Host != "" {
		return p.Host
	}
	return u
}

func (s *Server) registerWagesHandoffRoutes(rt *router) {
	rt.add("GET", "/restructure/handoff", false, s.handleWagesHandoff)
	rt.addCap("GET", "/restructure/workbook.xlsx", "validation.run", s.handleWagesWorkbook)
	rt.addCap("POST", "/restructure/import", "fact.write", s.handleWagesImport)
}

func (s *Server) handleWagesHandoff(w http.ResponseWriter, _ *http.Request, _ params, _ *authCtx) *apiError {
	u := s.wagesSiteURL()
	host := wagesHost(u)
	writeJSON(w, http.StatusOK, map[string]any{
		"url": u, "host": host, "tier_required": workforce.TierPlatinum, "finding_codes": []string{"PLAT_WAGE_DEFINITION", "COW-001"},
		"title": "Restructure on " + host + " — 3 steps",
		"steps": []map[string]string{
			{"title": "Download the restructuring workbook", "detail": "Per employee code (no names, bank, PAN, Aadhaar or UAN): each pay component with its s.2(y) classification, current wages against the excluded total, and the shortfall to 50%."},
			{"title": "Open " + host + " and upload it", "detail": "Restructure the components there. Records sends nothing to " + host + " on its own: you download and upload."},
			{"title": "Bring the restructured structure back", "detail": "Upload the returned component structure here; it updates your component classification (wage structure / component master). Then re-validate."},
		},
		"privacy": "Nothing is sent to " + host + " automatically. The workbook holds employee codes and pay figures only.",
	})
	return nil
}

// ---------- workbook ----------

func (s *Server) handleWagesWorkbook(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	q := r.URL.Query()
	period := q.Get("period")
	if !validPeriod(period) {
		return errf(http.StatusBadRequest, "invalid_period", "period must be YYYY-MM")
	}
	ds, _, e := s.scopeFor(a, q.Get("dataset_id"), nil, nil)
	if e != nil {
		return e
	}
	if e := s.requireTier(a.Org.ID, workforce.TierPlatinum); e != nil {
		return e
	}
	comp := s.compForCtx(a)
	exp, ok := comp.(workforce.RestructureExporter)
	if !ok {
		return errf(http.StatusNotImplemented, "not_supported", "this engine cannot export the restructure components")
	}
	rep, err := safeCall(func() workforce.RestructureReport { return comp.Restructure(ds, period) })
	if err != nil {
		return errf(http.StatusInternalServerError, "compliance_failed", "restructure analysis could not be completed")
	}
	comps, err := safeCall(func() []workforce.RestructureComponent { return exp.RestructureComponents(ds, period) })
	if err != nil {
		return errf(http.StatusInternalServerError, "compliance_failed", "restructure components could not be listed")
	}
	b, err := writeXLSX(wagesWorkbookSheets(rep, comps, s.wagesSiteURL()))
	if err != nil {
		return errf(http.StatusInternalServerError, "workbook_failed", "workbook could not be built")
	}
	w.Header().Set("Content-Type", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="records-restructuring-%s.xlsx"`, period))
	_, _ = w.Write(b)
	return nil
}

// wagesEmployeeHeader is the Employees sheet; figures are RestructureLine's.
var wagesEmployeeHeader = []string{"employee_code", "period", "total_remuneration", "wages_as_paid_basic_da", "other_wages", "excluded_in_50pct_test",
	"limit_50pct", "shortfall_to_50pct_wages", "wages_per_code", "pf_base_now", "pf_base_per_code", "employer_pf_delta_per_month"}

var wagesStructureHeader = []string{"component_key", "component", "current_s2y_class", "current_clause", "decided_by", "new_s2y_class", "new_clause", "note"}

func wagesWorkbookSheets(rep workforce.RestructureReport, comps []workforce.RestructureComponent, site string) []xlsxSheet {
	readme := [][]string{
		{"Code on Wages s.2(y) restructuring workbook — period " + rep.Period},
		{"Contains employee codes and pay figures only: no names, bank details, PAN, Aadhaar or UAN."},
		{"Step 1: this workbook. Step 2: open " + site + " and upload it. Step 3: bring the returned '" + wagesStructureSheet + "' sheet back to Records (Restructure → Bring the structure back) and re-validate."},
		{"In '" + wagesStructureSheet + "' fill new_s2y_class (wages, excluded or not_wages) and new_clause (a–k, for excluded) only where the treatment changes; leave blank to keep. Basic pay and DA are wages by definition and cannot change."},
		{"shortfall_to_50pct_wages is the amount by which excluded components exceed 50% of total remuneration: moving it into wages (or treating it as wages) meets the 50% rule."},
	}
	for _, c := range rep.Caveats {
		readme = append(readme, []string{c})
	}
	cap := ratOrZero(rep.Summary["exclusion_cap_pct"])
	emps := [][]string{wagesEmployeeHeader}
	for _, l := range rep.Employees {
		total, paid, excl, excess, code := ratOrZero(l.TotalRemuneration), ratOrZero(l.WagesAsPaid), ratOrZero(l.Exclusions), ratOrZero(l.ExcessOver50), ratOrZero(l.WagesPerCode)
		other := new(big.Rat).Sub(new(big.Rat).Sub(code, paid), excess)
		limit := new(big.Rat).Quo(new(big.Rat).Mul(total, cap), big.NewRat(100, 1))
		emps = append(emps, []string{l.Employee, rep.Period, l.TotalRemuneration, l.WagesAsPaid, other.FloatString(2), excl.FloatString(2), limit.FloatString(2),
			l.ExcessOver50, l.WagesPerCode, l.PFBaseNow, l.PFBasePerCode, l.EmployerPFDelta})
	}
	rows := [][]string{{"employee_code", "period", "component_key", "component", "amount", "s2y_treatment", "clause", "source"}}
	type cur struct{ class, clause, source string }
	keys := map[string]cur{}
	for _, c := range comps {
		rows = append(rows, []string{c.Employee, c.Period, c.Key, earningLabels[c.Key], c.Amount, c.Treatment, c.Clause, c.Source})
		keys[c.Key] = cur{wagesClassOf(c.Treatment), c.Clause, c.Source}
	}
	structure := [][]string{wagesStructureHeader}
	names := make([]string, 0, len(keys))
	for k := range keys {
		names = append(names, k)
	}
	sort.Strings(names)
	for _, k := range names {
		structure = append(structure, []string{k, earningLabels[k], keys[k].class, keys[k].clause, keys[k].source, "", "", ""})
	}
	return []xlsxSheet{{Name: "Read me", Rows: readme, Bold: 1}, {Name: "Employees", Rows: emps, Bold: 1},
		{Name: "Components", Rows: rows, Bold: 1}, {Name: wagesStructureSheet, Rows: structure, Bold: 1}}
}

func wagesClassOf(treatment string) string {
	switch treatment {
	case compliance.S2YCore:
		return "wages (definition)"
	case compliance.S2YExcluded, compliance.S2YExcludedOutside:
		return compliance.ClassExcluded
	case compliance.S2YOutsideMonth:
		return "outside the monthly test"
	}
	return treatment
}

func ratOrZero(s string) *big.Rat {
	if r, ok := new(big.Rat).SetString(strings.TrimSpace(s)); ok {
		return r
	}
	return new(big.Rat)
}

// ---------- import ----------

type wagesImportRow struct {
	Key, Class, Clause, Note string
}

func (s *Server) handleWagesImport(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	r.Body = http.MaxBytesReader(w, r.Body, wagesImportMaxBytes)
	if err := r.ParseMultipartForm(wagesImportMaxBytes); err != nil {
		return errf(http.StatusBadRequest, "bad_upload", "multipart upload with a \"file\" field expected (max 2 MB)")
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
	table, e := wagesReadTable(fh.Filename, data, s.uploadLimits(a.Org.ID)) // workstream U: the organisation's caps (D-028)
	if e != nil {
		return e
	}
	rows, errs := wagesParseStructure(table)
	if len(errs) > 0 {
		return validationErr(errs)
	}
	applied, e := s.wagesApply(a, rows, wagesHost(s.wagesSiteURL()))
	if e != nil {
		return e
	}
	writeJSON(w, http.StatusOK, map[string]any{"applied": applied, "rows": len(rows), "next": "Re-validate to see the effect on the s.2(y) finding."})
	return nil
}

func wagesReadTable(name string, data []byte, lim ...xlsxLimitSet) ([][]string, *apiError) {
	switch strings.ToLower(filepath.Ext(name)) {
	case ".xlsx":
		book, err := readXLSX(data, lim...)
		if err != nil {
			return nil, errf(http.StatusBadRequest, "bad_upload", "%v", err)
		}
		sheet, ok := book.Sheets[wagesStructureSheet]
		if !ok {
			return nil, errf(http.StatusBadRequest, "sheet_missing", "the workbook has no sheet %q", wagesStructureSheet)
		}
		var out [][]string
		for _, row := range sheet {
			var line []string
			for _, c := range row {
				if c.Formula || c.Error {
					return nil, errf(http.StatusBadRequest, "formula_cell", "formula or error cells are not accepted; paste values")
				}
				line = append(line, c.V)
			}
			out = append(out, line)
		}
		return out, nil
	case ".csv":
		rows, err := csv.NewReader(strings.NewReader(string(data))).ReadAll()
		if err != nil {
			return nil, errf(http.StatusBadRequest, "bad_upload", "the CSV file could not be read")
		}
		return rows, nil
	}
	return nil, errf(http.StatusBadRequest, "bad_upload", "upload the returned .xlsx workbook or a .csv of the %q sheet", wagesStructureSheet)
}

// wagesParseStructure reads the rows whose new_s2y_class is filled.
func wagesParseStructure(table [][]string) ([]wagesImportRow, []string) {
	if len(table) == 0 {
		return nil, []string{"the sheet is empty"}
	}
	col := map[string]int{}
	for i, h := range table[0] {
		col[strings.ToLower(strings.TrimSpace(h))] = i
	}
	for _, need := range []string{"component_key", "new_s2y_class"} {
		if _, ok := col[need]; !ok {
			return nil, []string{"column " + need + " is missing"}
		}
	}
	get := func(row []string, name string) string {
		if i, ok := col[name]; ok && i < len(row) {
			return strings.TrimSpace(row[i])
		}
		return ""
	}
	var out []wagesImportRow
	var errs []string
	if len(table) > 201 {
		return nil, []string{"at most 200 component rows"}
	}
	for n, row := range table[1:] {
		key, class := get(row, "component_key"), strings.ToLower(get(row, "new_s2y_class"))
		if key == "" || class == "" {
			continue
		}
		d := workforce.WageComponentClass{Class: class, Clause: strings.ToLower(get(row, "new_clause"))}
		switch {
		case earningLabels[key] == "":
			errs = append(errs, fmt.Sprintf("row %d: unknown earning component %q", n+2, key))
		case !compliance.ValidWageClass(key, d):
			errs = append(errs, fmt.Sprintf("row %d: %s cannot be %s%s (basic and DA are wages; excluded needs a clause a–k)", n+2, key, class, map[bool]string{true: " " + d.Clause, false: ""}[d.Clause != ""]))
		default:
			out = append(out, wagesImportRow{Key: key, Class: d.Class, Clause: d.Clause, Note: get(row, "note")})
		}
	}
	if len(out) == 0 && len(errs) == 0 {
		errs = append(errs, "no row has new_s2y_class filled: nothing to bring back")
	}
	return out, errs
}

// wagesApply records each row as the organisation's component decision,
// the same record RUN07 writes, keeping the component master fields.
func (s *Server) wagesApply(a *authCtx, rows []wagesImportRow, host string) ([]map[string]string, *apiError) {
	existing := s.scopedClasses(a.Org.ID, s.clientScope(a)) // R06.08: the client's own decisions
	var applied []map[string]string
	for _, row := range rows {
		note := "Restructured component structure brought back from " + host
		if n, ok := cleanNote(row.Note, 800); ok && n != "" {
			note += ": " + n
		}
		c := ComponentClass{OrgID: a.Org.ID, EntityID: s.clientScope(a), Key: row.Key, Class: row.Class, Clause: row.Clause, Note: note, DecidedBy: a.User.ID, DecidedAt: s.now()}
		prev := ""
		if x, ok := existing[row.Key]; ok {
			c.Master = x.Master
			c.Previous = &struct {
				Class  string `json:"class"`
				Clause string `json:"clause,omitempty"`
			}{x.Class, x.Clause}
			prev = strings.TrimSpace(x.Class + " " + x.Clause)
		}
		if c.Master.SalaryHead == "" {
			c.Master.SalaryHead = earningLabels[row.Key]
		}
		if err := s.repo.PutComponentClass(c); err != nil {
			return applied, repoErr(err)
		}
		applied = append(applied, map[string]string{"key": row.Key, "class": row.Class, "clause": row.Clause, "previous": prev})
	}
	return applied, nil
}

// govEngineView is s.comp whenever the real engine runs (gov.go). compFor
// applies the organisation's s.2(y) decisions and validation masters by type
// assertion, so the view must pass both through to the published engine;
// without these, RUN07 decisions and the masters were silently ignored.
var (
	_ workforce.WageClassifier      = govEngineView{}
	_ workforce.MasterValidator     = govEngineView{}
	_ workforce.RestructureExporter = govEngineView{}
)

func (v govEngineView) WithWageClassification(cls map[string]workforce.WageComponentClass) workforce.Compliance {
	return v.current().WithWageClassification(cls)
}

func (v govEngineView) WithMasters(m workforce.OrgMasters) workforce.Compliance {
	return v.current().WithMasters(m)
}

func (v govEngineView) RestructureComponents(ds workforce.Dataset, period string) []workforce.RestructureComponent {
	return v.current().RestructureComponents(ds, period)
}
