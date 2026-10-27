// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package docreview

// Steps 4 and 5: cross-document reconciliation and figures.
//
// Reconciliation sits behind the Reconciler interface so the platform's
// shared Reconciliation service (workstream Z) can replace the built-in
// checks without changing the review pipeline. The built-in checks are
// deterministic: employees are matched by code, then UAN or ESI number,
// then name; amounts are exact paise.

import (
	"fmt"
	"math"
	"strconv"
	"strings"
)

// RowRecord is one employee line of a document, in Records fields.
type RowRecord struct {
	Doc      string  `json:"doc"` // checklist item key
	Row      int     `json:"row,omitempty"`
	ID       string  `json:"id,omitempty"` // UAN / IP number of a contribution file member
	Code     string  `json:"code,omitempty"`
	Name     string  `json:"name,omitempty"`
	UAN      string  `json:"uan,omitempty"`
	ESINo    string  `json:"esi_no,omitempty"`
	Category string  `json:"category,omitempty"`
	Days     float64 `json:"days,omitempty"`
	HasDays  bool    `json:"has_days,omitempty"`
	Gross    int64   `json:"gross,omitempty"`
	PF       int64   `json:"pf,omitempty"`
	ESI      int64   `json:"esi,omitempty"`
	HasPF    bool    `json:"has_pf,omitempty"`
	HasESI   bool    `json:"has_esi,omitempty"`
	Wages    int64   `json:"wages,omitempty"`
	EE       int64   `json:"ee,omitempty"`
	ER       int64   `json:"er,omitempty"`
	// Raw keeps every bound field's text for validation.
	Raw map[string]string `json:"-"`
}

// ParseAmount reads an amount in rupees ("1,234.50", "₹ 1234") as paise.
func ParseAmount(s string) (int64, bool) {
	s = strings.TrimSpace(strings.NewReplacer(",", "", "₹", "", "Rs.", "", "Rs", "", " ", "").Replace(s))
	if s == "" || s == "-" {
		return 0, false
	}
	f, err := strconv.ParseFloat(s, 64)
	if err != nil || math.IsNaN(f) || math.IsInf(f, 0) || math.Abs(f) > 1e12 {
		return 0, false
	}
	return int64(math.Round(f * 100)), true
}

// FormatPaise prints paise as rupees with two decimals.
func FormatPaise(p int64) string {
	neg := p < 0
	if neg {
		p = -p
	}
	s := fmt.Sprintf("%d.%02d", p/100, p%100)
	if neg {
		return "-" + s
	}
	return s
}

func (mt *matchedTable) records(doc string) []RowRecord {
	var out []RowRecord
	for n, r := range mt.t.Rows {
		rec := RowRecord{Doc: doc, Row: n + 1, Raw: map[string]string{}}
		for i, b := range mt.binding {
			v := cell(r, i)
			if v == "" {
				continue
			}
			rec.Raw[b] = v
			switch b {
			case "emp.code":
				rec.Code = v
			case "emp.name":
				rec.Name = v
			case "emp.uan":
				rec.UAN = v
			case "emp.esi_no":
				rec.ESINo = v
			case "emp.skill_category", "emp.designation":
				if rec.Category == "" || b == "emp.skill_category" {
					rec.Category = v
				}
			case "month.days_worked":
				if f, err := strconv.ParseFloat(strings.TrimSpace(v), 64); err == nil {
					rec.Days, rec.HasDays = f, true
				}
			case "month.gross":
				rec.Gross, _ = ParseAmount(v)
			case "deduct.pf", "deduct.epf":
				rec.PF, rec.HasPF = ParseAmount(v)
			case "deduct.esi":
				rec.ESI, rec.HasESI = ParseAmount(v)
			}
		}
		if len(mt.days) > 0 && !rec.HasDays { // count the days marked present in a muster roll
			present := 0.0
			for _, i := range mt.days {
				switch strings.ToUpper(cell(r, i)) {
				case "P", "1", "PR", "W":
					present++
				case "HD", "H/D", "0.5":
					present += 0.5
				}
			}
			rec.Days, rec.HasDays = present, true
		}
		if rec.Code == "" && rec.Name == "" && rec.UAN == "" && rec.ESINo == "" {
			continue // a totals or blank line
		}
		if strings.HasPrefix(strings.ToLower(rec.Code+rec.Name), "total") {
			continue
		}
		out = append(out, rec)
	}
	return out
}

// ReconInput is what a Reconciler receives.
type ReconInput struct {
	Rows    map[string][]RowRecord // role → records
	Roster  []Employee
	Present map[string]bool // roles with a conforming document
}

// Reconciler cross-checks the documents of one submission.
type Reconciler interface {
	Reconcile(in ReconInput) Reconciliation
}

// Issue is one finding of a reconciliation check.
type Issue struct {
	Kind     string `json:"kind"` // ghost_employee | left_out | days_mismatch | category_mismatch | missing_in_ecr | missing_in_esic | not_in_wage_register
	Employee string `json:"employee"`
	Detail   string `json:"detail"`
}

// Check is one pairwise or overall reconciliation check.
type Check struct {
	ID     string  `json:"id"` // attendance_wage | wage_ecr | wage_esic | headcount | ghost_left_out
	Label  string  `json:"label"`
	Status string  `json:"status"` // ok | mismatch | not_run
	Detail string  `json:"detail"`
	Issues []Issue `json:"issues"`
}

// Reconciliation is step 4's outcome.
type Reconciliation struct {
	Service   string         `json:"service"` // which reconciler ran
	Checks    []Check        `json:"checks"`
	Headcount map[string]int `json:"headcount"` // role → distinct employees
	Ghosts    []string       `json:"ghost_employees"`
	LeftOut   []string       `json:"left_out_employees"`
	Status    string         `json:"status"` // ok | mismatch | not_run
}

// Builtin is the reconciler used until the shared Reconciliation service
// is available.
type Builtin struct{}

type person struct {
	key, code, name, uan, esi, cat string
	days                           float64
	hasDays                        bool
}

func label(p person) string {
	switch {
	case p.code != "" && p.name != "":
		return p.code + " " + p.name
	case p.code != "":
		return p.code
	case p.name != "":
		return p.name
	case p.uan != "":
		return "UAN " + p.uan
	}
	return "IP " + p.esi
}

// index groups the records of one role by employee.
type index struct {
	list   []person
	byKey  map[string]int
	byUAN  map[string]int
	byESI  map[string]int
	byName map[string]int
}

func lower(s string) string { return strings.ToLower(strings.TrimSpace(s)) }

func newIndex(recs []RowRecord) *index {
	ix := &index{byKey: map[string]int{}, byUAN: map[string]int{}, byESI: map[string]int{}, byName: map[string]int{}}
	for _, r := range recs {
		k := lower(firstNonEmpty(r.Code, r.UAN, r.ESINo, r.ID, r.Name))
		if k == "" {
			continue
		}
		if i, ok := ix.byKey[k]; ok {
			ix.list[i].days += r.Days
			continue
		}
		p := person{key: k, code: r.Code, name: r.Name, uan: firstNonEmpty(r.UAN, idIf(r.ID, 12)), esi: firstNonEmpty(r.ESINo, idIf(r.ID, 10)), cat: r.Category, days: r.Days, hasDays: r.HasDays}
		ix.list = append(ix.list, p)
		i := len(ix.list) - 1
		ix.byKey[k] = i
		if p.uan != "" {
			ix.byUAN[lower(p.uan)] = i
		}
		if p.esi != "" {
			ix.byESI[lower(p.esi)] = i
		}
		if p.name != "" {
			ix.byName[lower(p.name)] = i
		}
	}
	return ix
}

func idIf(id string, n int) string {
	if len(id) == n {
		return id
	}
	return ""
}

// find looks up p in ix by code, UAN, ESI number, then name.
func (ix *index) find(p person) *person {
	try := func(m map[string]int, k string) *person {
		if k == "" {
			return nil
		}
		if i, ok := m[lower(k)]; ok {
			return &ix.list[i]
		}
		return nil
	}
	for _, q := range []*person{try(ix.byKey, p.code), try(ix.byUAN, p.uan), try(ix.byESI, p.esi), try(ix.byName, p.name)} {
		if q != nil {
			return q
		}
	}
	return nil
}

// Reconcile runs the built-in checks.
func (Builtin) Reconcile(in ReconInput) Reconciliation {
	out := Reconciliation{Service: "docreview.builtin/1", Headcount: map[string]int{}, Ghosts: []string{}, LeftOut: []string{}, Checks: []Check{}}
	ix := map[string]*index{}
	for _, role := range []string{RoleWage, RoleAttendance, RoleMaster, RoleECR, RoleESIC} {
		if in.Present[role] {
			ix[role] = newIndex(in.Rows[role])
			out.Headcount[role] = len(ix[role].list)
		}
	}
	if len(in.Roster) > 0 {
		var recs []RowRecord
		for _, e := range in.Roster {
			recs = append(recs, RowRecord{Code: e.Code, Name: e.Name, UAN: e.UAN, ESINo: e.ESINo, Category: e.Category})
		}
		ix["roster"] = newIndex(recs)
		out.Headcount["roster"] = len(ix["roster"].list)
	}
	ghost, left := map[string]bool{}, map[string]bool{}
	wage := ix[RoleWage]

	// attendance ↔ wage register
	c := Check{ID: "attendance_wage", Label: "Attendance register and wage register", Issues: []Issue{}}
	if att := ix[RoleAttendance]; att != nil && wage != nil {
		for _, a := range att.list {
			w := wage.find(a)
			if w == nil {
				c.Issues = append(c.Issues, Issue{Kind: "left_out", Employee: label(a), Detail: "marked in attendance but not in the wage register"})
				left[label(a)] = true
				continue
			}
			if a.hasDays && w.hasDays && math.Abs(a.days-w.days) > 0.01 {
				c.Issues = append(c.Issues, Issue{Kind: "days_mismatch", Employee: label(*w), Detail: fmt.Sprintf("%s days in attendance, %s days paid in the wage register", trimF(a.days), trimF(w.days))})
			}
			if a.cat != "" && w.cat != "" && lower(a.cat) != lower(w.cat) {
				c.Issues = append(c.Issues, Issue{Kind: "category_mismatch", Employee: label(*w), Detail: fmt.Sprintf("category “%s” in attendance, “%s” in the wage register", a.cat, w.cat)})
			}
		}
		for _, w := range wage.list {
			if att.find(w) == nil {
				c.Issues = append(c.Issues, Issue{Kind: "ghost_employee", Employee: label(w), Detail: "paid in the wage register but not in the attendance register"})
				ghost[label(w)] = true
			}
		}
		c.finish(fmt.Sprintf("%d in attendance, %d in the wage register", len(att.list), len(wage.list)))
	} else {
		c.notRun("needs both a conforming attendance register and wage register")
	}
	out.Checks = append(out.Checks, c)

	// wage register ↔ ECR / ESIC
	for _, x := range []struct {
		role, id, label, file string
		covered               func(p person) bool
	}{
		{RoleECR, "wage_ecr", "Wage register and ECR (PF)", "ECR", func(p person) bool { return p.uan != "" }},
		{RoleESIC, "wage_esic", "Wage register and ESIC contribution file", "ESIC file", func(p person) bool { return p.esi != "" }},
	} {
		c := Check{ID: x.id, Label: x.label, Issues: []Issue{}}
		f := ix[x.role]
		if f == nil || wage == nil {
			c.notRun("needs both a conforming wage register and the " + x.file)
			out.Checks = append(out.Checks, c)
			continue
		}
		wageRecs := map[string]RowRecord{}
		for _, r := range in.Rows[RoleWage] {
			wageRecs[lower(firstNonEmpty(r.Code, r.UAN, r.ESINo, r.ID, r.Name))] = r
		}
		for _, w := range wage.list {
			r := wageRecs[w.key]
			contributes := x.covered(w) || (x.role == RoleECR && r.PF > 0) || (x.role == RoleESIC && r.ESI > 0)
			if contributes && f.find(w) == nil {
				kind := map[string]string{RoleECR: "missing_in_ecr", RoleESIC: "missing_in_esic"}[x.role]
				c.Issues = append(c.Issues, Issue{Kind: kind, Employee: label(w), Detail: "covered in the wage register but not in the " + x.file})
			}
		}
		for _, m := range f.list {
			if wage.find(m) == nil {
				c.Issues = append(c.Issues, Issue{Kind: "not_in_wage_register", Employee: label(m), Detail: "in the " + x.file + " but not in the wage register"})
				ghost[label(m)] = true
			}
		}
		c.finish(fmt.Sprintf("%d in the wage register, %d in the %s", len(wage.list), len(f.list), x.file))
		out.Checks = append(out.Checks, c)
	}

	// employee register / roster: ghosts and left-out employees
	c = Check{ID: "ghost_left_out", Label: "Employees against the employee register", Issues: []Issue{}}
	ref := ix[RoleMaster]
	refName := "employee register"
	if ref == nil {
		ref, refName = ix["roster"], "roster"
	}
	if ref != nil && wage != nil {
		for _, w := range wage.list {
			if ref.find(w) == nil {
				c.Issues = append(c.Issues, Issue{Kind: "ghost_employee", Employee: label(w), Detail: "paid in the wage register but not in the " + refName})
				ghost[label(w)] = true
			}
		}
		for _, m := range ref.list {
			if wage.find(m) == nil {
				c.Issues = append(c.Issues, Issue{Kind: "left_out", Employee: label(m), Detail: "in the " + refName + " but not in the wage register"})
				left[label(m)] = true
			}
		}
		c.finish(fmt.Sprintf("%d in the %s, %d in the wage register", len(ref.list), refName, len(wage.list)))
	} else {
		c.notRun("needs a conforming wage register and an employee register or roster")
	}
	out.Checks = append(out.Checks, c)

	// headcount across documents
	c = Check{ID: "headcount", Label: "Headcount across documents", Issues: []Issue{}}
	var parts []string
	counts := map[int]bool{}
	for _, role := range []string{RoleMaster, RoleAttendance, RoleWage, RoleECR, RoleESIC} {
		if n, ok := out.Headcount[role]; ok {
			parts = append(parts, fmt.Sprintf("%s %d", TypeLabel(role), n))
			if role != RoleECR && role != RoleESIC { // contribution files cover only members
				counts[n] = true
			}
		}
	}
	switch {
	case len(parts) < 2:
		c.notRun("needs at least two conforming per-employee documents")
	default:
		c.Status, c.Detail = "ok", strings.Join(parts, ", ")
		if len(counts) > 1 {
			c.Status = "mismatch"
			c.Issues = append(c.Issues, Issue{Kind: "headcount_mismatch", Detail: "the documents do not list the same number of employees: " + c.Detail})
		}
	}
	out.Checks = append(out.Checks, c)

	for g := range ghost {
		out.Ghosts = append(out.Ghosts, g)
	}
	for l := range left {
		out.LeftOut = append(out.LeftOut, l)
	}
	sortStrings(out.Ghosts)
	sortStrings(out.LeftOut)
	out.Status = "not_run"
	for _, c := range out.Checks {
		switch {
		case c.Status == "mismatch":
			out.Status = "mismatch"
		case c.Status == "ok" && out.Status == "not_run":
			out.Status = "ok"
		}
	}
	return out
}

func (c *Check) finish(detail string) {
	c.Detail = detail
	c.Status = "ok"
	if len(c.Issues) > 0 {
		c.Status = "mismatch"
	}
}

func (c *Check) notRun(why string) { c.Status, c.Detail = "not_run", "not run: "+why }

func trimF(f float64) string { return strconv.FormatFloat(f, 'f', -1, 64) }

func sortStrings(xs []string) {
	for i := 1; i < len(xs); i++ {
		for j := i; j > 0 && xs[j] < xs[j-1]; j-- {
			xs[j], xs[j-1] = xs[j-1], xs[j]
		}
	}
}

// ---------- step 5: figures ----------

// FigureCheck compares one total and its per-employee parts.
type FigureCheck struct {
	ID         string   `json:"id"` // pf_ecr | esi_esic
	Label      string   `json:"label"`
	Status     string   `json:"status"` // ok | mismatch | not_run
	Register   string   `json:"register_total,omitempty"`
	File       string   `json:"file_total,omitempty"`
	Difference string   `json:"difference,omitempty"`
	Tolerance  string   `json:"tolerance"`
	Detail     string   `json:"detail"`
	Employees  []string `json:"employees,omitempty"` // per-employee differences beyond tolerance
}

// Figures is step 5's outcome.
type Figures struct {
	Checks []FigureCheck `json:"checks"`
	Status string        `json:"status"` // ok | mismatch | not_run
}

// CheckFigures compares PF and ESI deductions in the wage register with the
// employee shares in the ECR and the ESIC file.
func CheckFigures(rows map[string][]RowRecord, tol int64, present map[string]bool) Figures {
	out := Figures{Checks: []FigureCheck{}, Status: "not_run"}
	for _, x := range []struct {
		role, id, label, file string
		amt                   func(RowRecord) (int64, bool)
	}{
		{RoleECR, "pf_ecr", "PF deductions: wage register against the ECR", "ECR", func(r RowRecord) (int64, bool) { return r.PF, r.HasPF }},
		{RoleESIC, "esi_esic", "ESI deductions: wage register against the ESIC file", "ESIC file", func(r RowRecord) (int64, bool) { return r.ESI, r.HasESI }},
	} {
		fc := FigureCheck{ID: x.id, Label: x.label, Tolerance: FormatPaise(tol)}
		if !present[RoleWage] || !present[x.role] {
			fc.Status, fc.Detail = "not_run", "not run: needs a conforming wage register and the "+x.file
			out.Checks = append(out.Checks, fc)
			continue
		}
		var reg, file int64
		any := false
		wage := newIndex(rows[RoleWage])
		regBy := map[string]int64{}
		for _, r := range rows[RoleWage] {
			if v, ok := x.amt(r); ok {
				reg += v
				any = true
				regBy[lower(firstNonEmpty(r.Code, r.UAN, r.ESINo, r.ID, r.Name))] += v
			}
		}
		if !any {
			fc.Status, fc.Detail = "not_run", "not run: the wage register has no "+map[string]string{RoleECR: "PF", RoleESIC: "ESI"}[x.role]+" deduction column"
			out.Checks = append(out.Checks, fc)
			continue
		}
		for _, m := range rows[x.role] {
			file += m.EE
			p := person{uan: idIf(m.ID, 12), esi: idIf(m.ID, 10), name: m.Name}
			if w := wage.find(p); w != nil {
				if d := regBy[w.key] - m.EE; d > tol || -d > tol {
					fc.Employees = append(fc.Employees, fmt.Sprintf("%s: register %s, %s %s", label(*w), FormatPaise(regBy[w.key]), x.file, FormatPaise(m.EE)))
				}
			}
		}
		fc.Register, fc.File, fc.Difference = FormatPaise(reg), FormatPaise(file), FormatPaise(reg-file)
		fc.Status = "ok"
		fc.Detail = fmt.Sprintf("wage register %s, %s %s", FormatPaise(reg), x.file, FormatPaise(file))
		if d := reg - file; d > tol || -d > tol || len(fc.Employees) > 0 {
			fc.Status = "mismatch"
			fc.Detail += fmt.Sprintf(": difference %s exceeds the tolerance of %s", FormatPaise(reg-file), FormatPaise(tol))
			if len(fc.Employees) > 0 && (d <= tol && -d <= tol) {
				fc.Detail = fmt.Sprintf("totals agree within %s but %d employee(s) differ", FormatPaise(tol), len(fc.Employees))
			}
		}
		out.Checks = append(out.Checks, fc)
	}
	for _, c := range out.Checks {
		switch {
		case c.Status == "mismatch":
			out.Status = "mismatch"
		case c.Status == "ok" && out.Status == "not_run":
			out.Status = "ok"
		}
	}
	return out
}
