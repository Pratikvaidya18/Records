// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package reconciliation

import (
	"context"
	_ "embed"
	"encoding/base64"
	"fmt"
	"math/big"
	"net/http"
	"sort"
	"strings"

	"interim-registers/compliance"
	"interim-registers/render"
	"interim-registers/statfiles"
	"interim-registers/svc"
	"interim-registers/workforce"
)

// Name of the service.
const Name = "reconciliation"

//go:embed openapi.json
var spec []byte

// Spec returns the committed OpenAPI document.
func Spec() []byte { return spec }

// ruleFamilies are the validation engine's cross-domain families reported
// with a reconciliation.
var ruleFamilies = map[string]bool{"returns_reconciliation": true, "attendance_time": true, "professional_tax": true, "lwf": true}

// New returns the service over eng.
func New(eng *compliance.Engine) *svc.Service {
	handle := func(ctx context.Context, c *svc.Call) (any, *svc.Error) {
		var req Request
		if e := c.Decode(&req); e != nil {
			return nil, e
		}
		return Run(ctx, eng, c.Tier(), req)
	}
	return &svc.Service{Name: Name, Version: "v1", Spec: spec, Ops: []svc.Op{
		{Name: "reconcile", Async: true, MaxBody: 32 << 20, Handle: handle},
	}}
}

type run struct {
	eng         *compliance.Engine
	req         Request
	tol         int64
	first, last string
	dim         int
	emps        map[string]workforce.Employee
	recs        map[string]workforce.MonthRecord
	locs        map[string]workforce.Location
	out         *Response
}

// Run reconciles req at tier (already verified by the host).
func Run(ctx context.Context, eng *compliance.Engine, tier string, req Request) (*Response, *svc.Error) {
	first, last, dim, ok := compliance.PeriodBounds(req.Period)
	if !ok {
		return nil, svc.Errorf(http.StatusBadRequest, "invalid_input", "period must be YYYY-MM")
	}
	if len(req.WageRegister.Months) > 20000 {
		return nil, svc.Errorf(http.StatusRequestEntityTooLarge, "too_large", "at most 20000 month records per call")
	}
	r := &run{eng: eng, req: req, tol: 100, first: first, last: last, dim: dim, emps: map[string]workforce.Employee{},
		recs: map[string]workforce.MonthRecord{}, locs: map[string]workforce.Location{},
		out: &Response{Period: req.Period, LocationID: req.LocationID, Tier: tier, Comparisons: []Comparison{}, RuleFindings: []RuleFinding{}, Problems: []string{}}}
	if req.TolerancePaise != nil {
		if *req.TolerancePaise < 0 {
			return nil, svc.Errorf(http.StatusBadRequest, "invalid_input", "tolerance_paise must not be negative")
		}
		r.tol = *req.TolerancePaise
	}
	for _, l := range req.Locations {
		r.locs[l.ID] = l
	}
	for _, e := range req.WageRegister.Employees {
		r.emps[e.Code] = e
	}
	for _, m := range req.WageRegister.Months {
		if m.Period == req.Period && (req.LocationID == "" || m.LocationID == req.LocationID) {
			if _, dup := r.recs[m.EmployeeCode]; dup {
				return nil, svc.Errorf(http.StatusBadRequest, "invalid_input", "employee %s has two month records for %s", m.EmployeeCode, req.Period)
			}
			r.recs[m.EmployeeCode] = m
		}
	}
	if len(r.recs) == 0 {
		return nil, svc.Errorf(http.StatusUnprocessableEntity, "no_records", "the wage register has no record for %s", req.Period)
	}
	r.attendance()
	if req.ECR != nil {
		r.statutory(req.ECR, statfiles.FormatECR)
	}
	if req.ESIC != nil {
		r.statutory(req.ESIC, statfiles.FormatESIC)
	}
	if req.PT != nil {
		r.statement(req.PT, "pt")
	}
	if req.LWF != nil {
		r.statement(req.LWF, "lwf")
	}
	r.headcount()
	if req.IncludeRuleFindings {
		if err := ctx.Err(); err != nil {
			return nil, svc.Errorf(http.StatusGatewayTimeout, "timeout", "the request was cancelled")
		}
		r.ruleFindings(tier)
	}
	for _, c := range r.out.Comparisons {
		for _, d := range c.Differences {
			switch d.Kind {
			case "left_out":
				r.out.Totals.LeftOut++
			case "extra":
				r.out.Totals.Extra++
			default:
				r.out.Totals.Mismatches++
			}
		}
	}
	r.out.Remarks = r.remarks()
	return r.out, nil
}

func i64(v int64) *int64 { return &v }
func iptr(v int) *int    { return &v }

func (r *run) codes() []string {
	out := make([]string, 0, len(r.recs))
	for c := range r.recs {
		out = append(out, c)
	}
	sort.Strings(out)
	return out
}

func dec(s string) (*big.Rat, bool) {
	v, ok, err := compliance.ParseDec(strings.TrimSpace(s))
	return v, ok && err == nil
}

func paise(s string) (int64, bool) {
	v, ok := dec(s)
	if !ok {
		return 0, false
	}
	p := compliance.RoundHalfUp(new(big.Rat).Mul(v, big.NewRat(100, 1)), 0)
	return p.Num().Int64(), true
}

func days100(f float64) int64 { return int64(f*100 + 0.5) }

// ---------- attendance ↔ wage register ----------

func (r *run) attendance() {
	c := Comparison{Pair: "attendance~wage_register", Left: "attendance", Right: "wage_register", RightCount: len(r.recs), Differences: []Difference{}}
	type att struct {
		present, paid float64
		hasPaid       bool
		category      string
	}
	rows := map[string]att{}
	if r.req.Attendance != nil {
		for _, a := range r.req.Attendance.Rows {
			rows[a.EmployeeCode] = att{present: a.DaysPresent, paid: a.DaysPaid, hasPaid: a.DaysPaid > 0, category: a.Category}
		}
	} else {
		for code, m := range r.recs {
			if len(m.Attendance) == 0 {
				continue
			}
			var a att
			for _, x := range m.Attendance {
				switch strings.ToUpper(strings.TrimSpace(x)) {
				case "P":
					a.present++
					a.paid++
				case "HD":
					a.present += 0.5
					a.paid += 0.5
				case "L", "WO", "H":
					a.paid++
				}
			}
			a.hasPaid = true
			rows[code] = a
		}
		if len(rows) == 0 {
			return // no muster supplied and none in the records
		}
		c.Left = "attendance codes of the wage register"
	}
	c.LeftCount = len(rows)
	acodes := make([]string, 0, len(rows))
	for k := range rows {
		acodes = append(acodes, k)
	}
	sort.Strings(acodes)
	for _, code := range acodes {
		if _, ok := r.recs[code]; !ok {
			c.Differences = append(c.Differences, Difference{Kind: "left_out", Employee: code,
				Message: fmt.Sprintf("%s is on the attendance for %s but has no wage record (left out of the wage register)", code, r.req.Period)})
		}
	}
	for _, code := range r.codes() {
		a, ok := rows[code]
		if !ok {
			c.Differences = append(c.Differences, Difference{Kind: "extra", Employee: code,
				Message: fmt.Sprintf("%s is paid in the wage register but not on the attendance (possible ghost worker)", code)})
			continue
		}
		c.Matched++
		m := r.recs[code]
		if v, ok := dec(m.DaysWorked); ok {
			w, _ := v.Float64()
			if d := w - a.present; d > 0.25 || d < -0.25 {
				c.Differences = append(c.Differences, Difference{Kind: "mismatch", Employee: code, Field: "days_present", Left: i64(days100(a.present)), Right: i64(days100(w)), Unit: "days_x100",
					Message: fmt.Sprintf("%s: %g day(s) present on the attendance, %s worked in the wage register", code, a.present, m.DaysWorked)})
			}
		}
		if v, ok := dec(m.DaysPayable); ok && a.hasPaid {
			p, _ := v.Float64()
			if d := p - a.paid; d > 0.25 || d < -0.25 {
				c.Differences = append(c.Differences, Difference{Kind: "mismatch", Employee: code, Field: "days_paid", Left: i64(days100(a.paid)), Right: i64(days100(p)), Unit: "days_x100",
					Message: fmt.Sprintf("%s: %g day(s) payable from the attendance, %s paid in the wage register", code, a.paid, m.DaysPayable)})
			}
		}
		if e, ok := r.emps[code]; ok && a.category != "" && e.SkillCategory != "" && !strings.EqualFold(strings.ReplaceAll(a.category, " ", "_"), e.SkillCategory) {
			c.Differences = append(c.Differences, Difference{Kind: "mismatch", Employee: code, Field: "category",
				Message: fmt.Sprintf("%s: category %q on the attendance, %q in the wage register's employee master", code, a.category, e.SkillCategory)})
		}
	}
	r.out.Comparisons = append(r.out.Comparisons, c)
}

// ---------- wage register ↔ ECR / ESIC ----------

func (r *run) statutory(f *File, format string) {
	label, pair := "ECR", "wage_register~ecr"
	if format == statfiles.FormatESIC {
		label, pair = "ESIC", "wage_register~esic"
	}
	b, err := base64.StdEncoding.DecodeString(f.ContentBase64)
	if err != nil {
		r.out.Problems = append(r.out.Problems, label+": content_base64 is not base64")
		return
	}
	var sf *statfiles.File
	var probs []string
	if format == statfiles.FormatECR {
		sf, probs = statfiles.ParseECR(f.FileName, b)
	} else {
		var ee, er *big.Rat
		if p, ok := r.eng.Registry().Lookup("esi.employee_rate", "Central", "", r.first); ok {
			ee, _ = dec(p.Value)
		}
		if p, ok := r.eng.Registry().Lookup("esi.employer_rate", "Central", "", r.first); ok {
			er, _ = dec(p.Value)
		}
		sf, probs = statfiles.ParseESIC(f.FileName, b, ee, er, r.first, render.FirstSheetRows)
	}
	if sf == nil {
		for _, p := range probs {
			r.out.Problems = append(r.out.Problems, label+": "+p)
		}
		return
	}
	key := "pf"
	if format == statfiles.FormatESIC {
		key = "esi"
	}
	c := Comparison{Pair: pair, Left: "wage_register", Right: label, RightCount: len(sf.Members), Differences: []Difference{}}
	for _, m := range r.recs {
		if p, _ := paise(m.Deductions[key]); p > 0 {
			c.LeftCount++
		}
	}
	for _, d := range statfiles.ReconcileDetail(sf, label, r.emps, r.recs, r.tol) {
		x := Difference{Employee: d.Employee, ID: d.ID, Field: d.Field, Message: d.Message}
		switch d.Kind {
		case "extra_in_file", "no_wage_record":
			x.Kind = "extra"
		case "left_out_of_file":
			x.Kind, x.Left, x.Unit = "left_out", i64(d.Records), "paise"
		default:
			x.Kind, x.Left, x.Right, x.Unit = "mismatch", i64(d.Records), i64(d.File), "paise"
			if d.Field == "days" {
				x.Left, x.Right, x.Unit = i64(d.Records*100), i64(d.File*100), "days_x100"
			}
		}
		c.Differences = append(c.Differences, x)
	}
	// Per-member checks the contractor rules do not make: ECR EPF wages and NCP days.
	byID := map[string]string{}
	for code, e := range r.emps {
		id := e.UAN
		if format == statfiles.FormatESIC {
			id = e.ESINo
		}
		if id = strings.TrimSpace(id); id != "" {
			byID[id] = code
		}
	}
	ceilings := r.eng.Registry().Within("epf.wage_ceiling", "Central", "", r.first, r.last)
	for _, m := range sf.Members {
		code, ok := byID[m.ID]
		rec, has := r.recs[code]
		if !ok || !has {
			continue
		}
		c.Matched++
		if format != statfiles.FormatECR {
			continue
		}
		if dp, ok := dec(rec.DaysPayable); ok {
			p, _ := dp.Float64()
			if want := r.dim - int(p+0.5); want >= 0 && want != m.NCPDays {
				c.Differences = append(c.Differences, Difference{Kind: "mismatch", Employee: code, ID: statfiles.MaskID(m.ID), Field: "ncp_days",
					Left: i64(int64(want) * 100), Right: i64(int64(m.NCPDays) * 100), Unit: "days_x100",
					Message: fmt.Sprintf("ECR: %s (%s) %d NCP day(s) in the ECR, %d by the wage register (%d days less %s payable)", code, statfiles.MaskID(m.ID), m.NCPDays, want, r.dim, rec.DaysPayable)})
			}
		}
		basic, okB := dec(rec.Earnings["basic"])
		if !okB || len(ceilings) == 0 {
			continue
		}
		wages := new(big.Rat).Set(basic)
		if da, ok := dec(rec.Earnings["da"]); ok {
			wages.Add(wages, da)
		}
		match := false
		var want int64
		for _, cp := range ceilings {
			w := compliance.EPFWages(wages, compliance.MustDec(cp.Value))
			want = w.Num().Int64() * 100 / w.Denom().Int64()
			if d := want - m.Wages; d <= r.tol && d >= -r.tol {
				match = true
			}
		}
		if !match {
			c.Differences = append(c.Differences, Difference{Kind: "mismatch", Employee: code, ID: statfiles.MaskID(m.ID), Field: "epf_wages",
				Left: i64(want), Right: i64(m.Wages), Unit: "paise",
				Message: fmt.Sprintf("ECR: %s (%s) EPF wages ₹%s in the ECR, ₹%s from basic + DA in the wage register", code, statfiles.MaskID(m.ID), statfiles.FmtMoney(m.Wages), statfiles.FmtMoney(want))})
		}
	}
	r.out.Comparisons = append(r.out.Comparisons, c)
	if format == statfiles.FormatECR {
		r.out.Headcount.ECR = iptr(len(sf.Members))
	} else {
		r.out.Headcount.ESIC = iptr(len(sf.Members))
	}
}

// ---------- wage register ↔ PT / LWF ----------

func (r *run) statement(st *Statement, key string) {
	label := map[string]string{"pt": "PT statement", "lwf": "LWF statement"}[key]
	c := Comparison{Pair: "wage_register~" + key, Left: "wage_register", Right: label, RightCount: len(st.Rows), Differences: []Difference{}}
	rows := map[string]int64{}
	for _, x := range st.Rows {
		p, ok := paise(x.Amount)
		if !ok {
			r.out.Problems = append(r.out.Problems, fmt.Sprintf("%s: amount %q of %s is not a decimal", label, x.Amount, x.EmployeeCode))
			continue
		}
		rows[x.EmployeeCode] = p
	}
	for _, code := range r.codes() {
		have, _ := paise(r.recs[code].Deductions[key])
		if have > 0 {
			c.LeftCount++
		}
		got, ok := rows[code]
		switch {
		case !ok && have > 0:
			c.Differences = append(c.Differences, Difference{Kind: "left_out", Employee: code, Field: key, Left: i64(have), Unit: "paise",
				Message: fmt.Sprintf("%s: %s had ₹%s %s deducted in the wage register but is not on the statement", label, code, statfiles.FmtMoney(have), strings.ToUpper(key))})
		case ok:
			c.Matched++
			if d := got - have; d > r.tol || d < -r.tol {
				c.Differences = append(c.Differences, Difference{Kind: "mismatch", Employee: code, Field: key, Left: i64(have), Right: i64(got), Unit: "paise",
					Message: fmt.Sprintf("%s: %s ₹%s on the statement, ₹%s deducted in the wage register", label, code, statfiles.FmtMoney(got), statfiles.FmtMoney(have))})
			}
		}
		if key == "pt" {
			r.ptSlab(&c, code, have)
		}
	}
	codes := make([]string, 0, len(rows))
	for k := range rows {
		codes = append(codes, k)
	}
	sort.Strings(codes)
	for _, code := range codes {
		if _, ok := r.recs[code]; !ok {
			c.Differences = append(c.Differences, Difference{Kind: "extra", Employee: code, Field: key, Right: i64(rows[code]), Unit: "paise",
				Message: fmt.Sprintf("%s: %s is on the statement but has no wage record for %s", label, code, r.req.Period)})
		}
	}
	r.out.Comparisons = append(r.out.Comparisons, c)
	if key == "pt" {
		r.out.Headcount.PT = iptr(len(rows))
	} else {
		r.out.Headcount.LWF = iptr(len(rows))
	}
}

// ptSlab compares a PT deduction with the state's sourced slab (validation engine's parameters).
func (r *run) ptSlab(c *Comparison, code string, have int64) {
	m := r.recs[code]
	loc, ok := r.locs[m.LocationID]
	if !ok {
		return
	}
	reg := r.eng.Registry()
	if !reg.HasKey("pt.slabs", loc.State) {
		return
	}
	p, ok := reg.Lookup("pt.slabs", loc.State, "", r.first)
	g, okG := dec(m.Gross)
	if !ok || !okG {
		return
	}
	exp, ok := compliance.SlabAmount(p, g, r.emps[code].Gender, r.req.Period[5:7])
	if !ok {
		return
	}
	want := compliance.RoundHalfUp(new(big.Rat).Mul(exp, big.NewRat(100, 1)), 0).Num().Int64()
	if d := want - have; d > r.tol || d < -r.tol {
		c.Differences = append(c.Differences, Difference{Kind: "mismatch", Employee: code, Field: "pt_slab", Left: i64(have), Right: i64(want), Unit: "paise",
			Message: fmt.Sprintf("PT: %s ₹%s deducted, the %s slab gives ₹%s for gross ₹%s", code, statfiles.FmtMoney(have), loc.State, statfiles.FmtMoney(want), compliance.Money(g))})
	}
}

// ---------- headcount and rules ----------

func (r *run) headcount() {
	h := &r.out.Headcount
	h.WageRegister = len(r.recs)
	for _, e := range r.req.WageRegister.Employees {
		if r.req.LocationID != "" && e.LocationID != r.req.LocationID {
			continue
		}
		if (e.DOJ == "" || e.DOJ <= r.last) && (e.DOL == "" || e.DOL >= r.first) {
			h.EmployeeMaster++
		}
	}
	for _, c := range r.out.Comparisons {
		if c.Pair == "attendance~wage_register" {
			h.Attendance = iptr(c.LeftCount)
		}
	}
	h.Notes = []string{}
	h.Consistent = true
	note := func(label string, n *int) {
		if n != nil && *n != h.WageRegister {
			h.Consistent = false
			h.Notes = append(h.Notes, fmt.Sprintf("%s lists %d worker(s), the wage register %d", label, *n, h.WageRegister))
		}
	}
	note("the employee master (active in the month)", &h.EmployeeMaster)
	note("the attendance", h.Attendance)
	note("the ECR", h.ECR)
	note("the ESIC file", h.ESIC)
	note("the PT statement", h.PT)
	note("the LWF statement", h.LWF)
	if h.ECR != nil || h.ESIC != nil {
		h.Notes = append(h.Notes, "ECR and ESIC counts may legitimately be lower: excluded employees and employees above the ESI ceiling are not in those files.")
	}
}

func (r *run) ruleFindings(tier string) {
	ds := workforce.Dataset{Employees: r.req.WageRegister.Employees}
	for _, m := range r.recs {
		ds.Months = append(ds.Months, m)
	}
	rep := r.eng.Validate(ds, r.req.Locations, []string{r.req.Period}, tier)
	for _, f := range rep.Findings {
		if !ruleFamilies[f.Family] {
			continue
		}
		r.out.RuleFindings = append(r.out.RuleFindings, RuleFinding{RuleID: f.RuleID, Code: f.Check, Family: f.Family, Severity: f.Severity,
			Employee: f.Employee, Message: f.Message, LegalRef: f.LegalRef})
	}
}

func (r *run) remarks() string {
	var b strings.Builder
	where := ""
	if r.req.LocationID != "" {
		where = " at " + r.req.LocationID
	}
	fmt.Fprintf(&b, "Records reconciliation %s%s: wage register %d worker(s)", r.req.Period, where, len(r.recs))
	for _, c := range r.out.Comparisons {
		var lo, ex, mm []string
		for _, d := range c.Differences {
			switch d.Kind {
			case "left_out":
				lo = append(lo, d.Employee)
			case "extra":
				ex = append(ex, d.Employee+d.ID)
			default:
				mm = append(mm, d.Employee)
			}
		}
		fmt.Fprintf(&b, "; %s: %d matched", c.Right, c.Matched)
		if len(lo) > 0 {
			fmt.Fprintf(&b, ", %d left out (%s)", len(lo), strings.Join(first(lo, 5), ", "))
		}
		if len(ex) > 0 {
			fmt.Fprintf(&b, ", %d extra (%s)", len(ex), strings.Join(first(ex, 5), ", "))
		}
		if len(mm) > 0 {
			fmt.Fprintf(&b, ", %d mismatch(es) beyond ₹%s", len(mm), statfiles.FmtMoney(r.tol))
		}
	}
	if !r.out.Headcount.Consistent {
		b.WriteString("; headcounts differ across documents")
	}
	if len(r.out.Problems) > 0 {
		fmt.Fprintf(&b, "; %d file problem(s)", len(r.out.Problems))
	}
	if len(r.out.RuleFindings) > 0 {
		fmt.Fprintf(&b, "; %d cross-domain rule finding(s)", len(r.out.RuleFindings))
	}
	b.WriteString(".")
	return b.String()
}

func first(s []string, n int) []string {
	if len(s) > n {
		return append(s[:n:n], "…")
	}
	return s
}
