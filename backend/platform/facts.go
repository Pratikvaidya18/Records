package platform

// RUN07 Facts and component classification.
//
// GET /facts shows, per dataset and period, the canonical facts of every
// employee-month exactly as stored: the values the registers bind (emp.*,
// month.*, earn.*, deduct.*, leave.*). A blank is "not supplied" (null),
// never zero. Each field lists the library formats that bind it.
//
// The classification table records the organisation's decision for each
// earning component under the Code on Wages 2019 s.2(y): wages, excluded
// under a clause (a)–(k), or not wages. Nothing is inferred from a
// component's name: without a decision a component is "not classified" and
// the engine's documented default applies, shown next to it. The Platinum
// 50% rule reads the decisions (compFor).

import (
	"math/big"
	"net/http"
	"sort"
	"strings"
	"sync"

	"interim-registers/compliance"
	"interim-registers/workforce"
)

func (s *Server) registerFactsRoutes() {
	rt := s.router
	rt.addCap("GET", "/facts", "fact.read", s.handleFacts)
	rt.addCap("GET", "/facts/classification", "fact.read", s.handleGetClassification)
	rt.addCap("PUT", "/facts/classification/{key}", "fact.write", s.handlePutClassification)
	rt.addCap("DELETE", "/facts/classification/{key}", "fact.write", s.handleDeleteClassification)
}

var earningLabels = map[string]string{
	"basic": "Basic pay", "da": "Dearness allowance", "hra": "House rent allowance", "conveyance": "Conveyance allowance",
	"special": "Special allowance", "other_allowance": "Other allowance", "ot_wages": "Overtime wages", "bonus": "Bonus",
	"arrears": "Arrears", "incentive": "Incentive", "leave_encashment": "Leave encashment", "washing_allowance": "Washing allowance",
	"medical_allowance": "Medical allowance", "maternity_benefit": "Maternity benefit", "subsistence_allowance": "Subsistence allowance",
	"service_weightage": "Service weightage", "concessional_supply": "Concessional supply", "leave_wages": "Leave wages",
}

var deductionLabels = map[string]string{
	"pf": "Provident fund", "esi": "ESI", "pt": "Professional tax", "lwf": "Labour welfare fund", "tds": "Income tax (TDS)",
	"advance": "Advance recovery", "fines": "Fines", "damage": "Damage or loss", "canteen": "Canteen", "other": "Other deduction",
	"society": "Co-operative society", "insurance": "Insurance",
}

// factField is one canonical field shown on the facts screen.
type factField struct {
	Key   string `json:"key"`   // binding key, e.g. emp.uan, earn.hra
	Label string `json:"label"` // input template column
	Group string `json:"group"` // employee | month | earnings | deductions | leave
}

var (
	factFieldsOnce sync.Once
	factFieldList  []factField
)

// factFields lists the scalar employee and month fields of the input
// template plus every earning, deduction and leave key.
func factFields() []factField {
	factFieldsOnce.Do(func() {
		emp, _ := sheetByName("Employees")
		for _, c := range emp.Cols {
			if c.Name == "location_name" {
				continue
			}
			k := c.Name
			if k == "employee_code" {
				k = "code"
			}
			factFieldList = append(factFieldList, factField{Key: "emp." + k, Label: c.Name, Group: "employee"})
		}
		mon, _ := sheetByName("Monthly")
		for _, c := range mon.Cols {
			switch {
			case c.Name == "employee_code" || c.Name == "location_name" || c.Name == "period":
			case strings.HasPrefix(c.Name, "earn_"), strings.HasPrefix(c.Name, "deduct_"), strings.HasPrefix(c.Name, "leave_"), strings.HasPrefix(c.Name, "rate_") && c.Name != "rate_of_wages" && c.Name != "rate_basis":
			default:
				factFieldList = append(factFieldList, factField{Key: "month." + c.Name, Label: c.Name, Group: "month"})
			}
		}
		for _, k := range workforce.EarningKeys {
			factFieldList = append(factFieldList, factField{Key: "earn." + k, Label: earningLabels[k], Group: "earnings"})
		}
		for _, k := range workforce.DeductionKeys {
			factFieldList = append(factFieldList, factField{Key: "deduct." + k, Label: deductionLabels[k], Group: "deductions"})
		}
		for _, l := range leaveColumns {
			factFieldList = append(factFieldList, factField{Key: "leave." + l.key, Label: l.col, Group: "leave"})
		}
	})
	return factFieldList
}

// monthJSONName maps an input template Monthly column to the MonthRecord
// json field (they are the same except gross/total/net naming).
func monthFieldValue(m workforce.MonthRecord, mv map[string]string, col string) string {
	switch col {
	case "gross":
		return m.Gross
	case "total_deductions":
		return m.TotalDeduct
	case "net_paid":
		return m.NetPaid
	}
	return mv[col]
}

// factValues returns the canonical values of one employee-month.
func factValues(e *workforce.Employee, m workforce.MonthRecord) map[string]string {
	out := map[string]string{}
	if e != nil {
		for k, v := range structValues(*e) {
			out["emp."+k] = v
		}
	}
	mv := structValues(m)
	for _, f := range factFields() {
		switch f.Group {
		case "month":
			if v := monthFieldValue(m, mv, strings.TrimPrefix(f.Key, "month.")); v != "" {
				out[f.Key] = v
			}
		case "earnings":
			if v, ok := m.Earnings[strings.TrimPrefix(f.Key, "earn.")]; ok && v != "" {
				out[f.Key] = v
			}
		case "deductions":
			if v, ok := m.Deductions[strings.TrimPrefix(f.Key, "deduct.")]; ok && v != "" {
				out[f.Key] = v
			}
		case "leave":
			if v, ok := m.LeaveDays[strings.TrimPrefix(f.Key, "leave.")]; ok && v != "" {
				out[f.Key] = v
			}
		}
	}
	return out
}

// bindingUse counts library formats binding each key.
func (s *Server) bindingUse() map[string][]string {
	use := map[string][]string{}
	for _, e := range s.lib.All() {
		seen := map[string]bool{}
		for _, c := range e.Columns {
			if c.Binding != "" && !seen[c.Binding] {
				seen[c.Binding] = true
				use[c.Binding] = append(use[c.Binding], e.ID)
			}
		}
		for _, h := range e.HeaderFields {
			if h.Binding != "" && !seen[h.Binding] {
				seen[h.Binding] = true
				use[h.Binding] = append(use[h.Binding], e.ID)
			}
		}
	}
	return use
}

const maxFactRows = 500

func (s *Server) handleFacts(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	q := r.URL.Query()
	period := q.Get("period")
	if period != "" && !validPeriod(period) {
		return errf(http.StatusBadRequest, "invalid_period", "period must be YYYY-MM")
	}
	var locIDs []string
	if l := q.Get("location_id"); l != "" {
		locIDs = []string{l}
	}
	ds, locs, e := s.scopeFor(a, q.Get("dataset_id"), locIDs, nil)
	if e != nil {
		return e
	}
	var periods []string
	if period != "" {
		periods = []string{period}
	}
	sub := filterDataset(ds, locs, periods)
	emps := map[string]*workforce.Employee{}
	for i := range sub.Employees {
		emps[sub.Employees[i].Code] = &sub.Employees[i]
	}
	locName := map[string]string{}
	for _, l := range locs {
		locName[l.ID] = l.Name
	}
	search := strings.ToLower(strings.TrimSpace(q.Get("employee")))
	use := s.bindingUse()
	fields := factFields()
	present := map[string]int{}
	rows := []map[string]any{}
	total := 0
	for _, m := range sub.Months {
		emp := emps[m.EmployeeCode]
		if search != "" {
			name := ""
			if emp != nil {
				name = strings.ToLower(emp.Name)
			}
			if !strings.Contains(strings.ToLower(m.EmployeeCode), search) && !strings.Contains(name, search) {
				continue
			}
		}
		total++
		vals := factValues(emp, m)
		for k := range vals {
			present[k]++
		}
		if len(rows) >= maxFactRows {
			continue
		}
		name := ""
		if emp != nil {
			name = emp.Name
		}
		rows = append(rows, map[string]any{"employee_code": m.EmployeeCode, "employee_name": name, "location_id": m.LocationID,
			"location_name": locName[m.LocationID], "period": m.Period, "values": vals, "source": m.Source})
	}
	sort.SliceStable(rows, func(i, j int) bool {
		a, b := rows[i], rows[j]
		if a["period"] != b["period"] {
			return a["period"].(string) < b["period"].(string)
		}
		return a["employee_code"].(string) < b["employee_code"].(string)
	})
	fout := make([]map[string]any, 0, len(fields))
	for _, f := range fields {
		fout = append(fout, map[string]any{"key": f.Key, "label": f.Label, "group": f.Group, "used_by": len(use[f.Key]),
			"used_by_formats": firstN(use[f.Key], 5), "supplied": present[f.Key]})
	}
	writeJSON(w, http.StatusOK, map[string]any{"dataset": map[string]any{"id": ds.ID, "name": ds.Name, "origin": ds.Origin, "source_hash": ds.SourceHash},
		"period": period, "fields": fout, "rows": rows, "total_rows": total, "truncated": total > len(rows),
		"note": "Values exactly as stored. A missing value is not supplied (never zero). Each field lists the library formats that print it."})
	return nil
}

func firstN(list []string, n int) []string {
	if len(list) > n {
		return list[:n]
	}
	if list == nil {
		return []string{}
	}
	return list
}

func (s *Server) handleGetClassification(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	decisions, err := s.repo.ListComponentClasses(a.Org.ID)
	if err != nil {
		return repoErr(err)
	}
	byKey := map[string]ComponentClass{}
	for _, d := range decisions {
		byKey[d.Key] = d
	}
	// Optional amounts from a dataset, to show which components are paid.
	totals, counts := map[string]*big.Rat{}, map[string]int{}
	if id := r.URL.Query().Get("dataset_id"); id != "" {
		ds, locs, e := s.scopeFor(a, id, nil, nil)
		if e != nil {
			return e
		}
		var periods []string
		if p := r.URL.Query().Get("period"); validPeriod(p) {
			periods = []string{p}
		}
		for _, m := range filterDataset(ds, locs, periods).Months {
			for k, v := range m.Earnings {
				x, ok := new(big.Rat).SetString(v)
				if !ok || v == "" {
					continue
				}
				if totals[k] == nil {
					totals[k] = new(big.Rat)
				}
				totals[k].Add(totals[k], x)
				counts[k]++
			}
		}
	}
	names := s.memberNames(a.Org.ID)
	rows := []map[string]any{}
	for _, k := range workforce.EarningKeys {
		row := map[string]any{"key": k, "label": earningLabels[k], "status": "not_classified", "default_treatment": compliance.DefaultWageTreatment(k),
			"fixed": k == "basic" || k == "da", "records": counts[k]}
		if t := totals[k]; t != nil {
			row["total"] = t.FloatString(2)
		}
		if d, ok := byKey[k]; ok {
			row["status"] = "decided"
			row["decision"] = map[string]any{"class": d.Class, "clause": d.Clause, "note": d.Note, "decided_by": d.DecidedBy,
				"decided_by_name": names[d.DecidedBy], "decided_at": d.DecidedAt, "previous": d.Previous}
		}
		rows = append(rows, row)
	}
	ded := []map[string]any{}
	for _, k := range workforce.DeductionKeys {
		ded = append(ded, map[string]any{"key": k, "label": deductionLabels[k]})
	}
	clauses := []map[string]any{}
	for _, c := range sortedKeys(compliance.S2yClauses) {
		clauses = append(clauses, map[string]any{"clause": c, "text": compliance.S2yClauses[c], "counts_towards_50pct": c <= "i"})
	}
	writeJSON(w, http.StatusOK, map[string]any{"components": rows, "deductions": ded, "clauses": clauses,
		"classes": []map[string]string{{"id": compliance.ClassWages, "label": "Wages"}, {"id": compliance.ClassExcluded, "label": "Excluded allowance under s.2(y)"}, {"id": compliance.ClassNotWages, "label": "Not wages"}},
		"note":    "Decisions are the organisation's own; a component's name never decides them. Without a decision the engine's default applies, as shown. Deductions do not change wages under s.2(y). This is not legal advice."})
	return nil
}

func (s *Server) handlePutClassification(w http.ResponseWriter, r *http.Request, p params, a *authCtx) *apiError {
	var req struct {
		Class  string `json:"class"`
		Clause string `json:"clause"`
		Note   string `json:"note"`
	}
	if e := decodeJSON(r, &req); e != nil {
		return e
	}
	key := p["key"]
	if _, ok := earningLabels[key]; !ok {
		return errf(http.StatusBadRequest, "unknown_component", "unknown earning component %q", key)
	}
	d := workforce.WageComponentClass{Class: req.Class, Clause: strings.ToLower(strings.TrimSpace(req.Clause))}
	if !compliance.ValidWageClass(key, d) {
		if key == "basic" || key == "da" {
			return errf(http.StatusBadRequest, "fixed_component", "basic pay and DA are wages by the s.2(y) definition and cannot be reclassified")
		}
		return errf(http.StatusBadRequest, "invalid_class", "class must be wages, not_wages, or excluded with a clause a to k")
	}
	note, ok := cleanNote(req.Note, 1000)
	if !ok || note == "" {
		return errf(http.StatusBadRequest, "note_required", "record why (policy or evidence) in the note, at most 1000 characters")
	}
	c := ComponentClass{OrgID: a.Org.ID, Key: key, Class: d.Class, Clause: d.Clause, Note: note, DecidedBy: a.User.ID, DecidedAt: s.now()}
	if list, err := s.repo.ListComponentClasses(a.Org.ID); err == nil {
		for _, x := range list {
			if x.Key == key {
				c.Previous = &struct {
					Class  string `json:"class"`
					Clause string `json:"clause,omitempty"`
				}{x.Class, x.Clause}
			}
		}
	}
	if err := s.repo.PutComponentClass(c); err != nil {
		return repoErr(err)
	}
	writeJSON(w, http.StatusOK, c)
	return nil
}

func (s *Server) handleDeleteClassification(w http.ResponseWriter, r *http.Request, p params, a *authCtx) *apiError {
	if err := s.repo.DeleteComponentClass(a.Org.ID, p["key"]); err != nil {
		return repoErr(err)
	}
	writeJSON(w, http.StatusOK, map[string]any{"key": p["key"], "status": "not_classified"})
	return nil
}
