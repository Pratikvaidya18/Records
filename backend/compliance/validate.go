// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package compliance

import (
	"fmt"
	"math/big"
	"regexp"
	"sort"
	"strings"

	"interim-registers/workforce"
)

// prepared holds one month record with its parsed numeric facts. Values that
// are blank or unparseable are absent from the maps (blank ≠ zero).
type prepared struct {
	r      *workforce.MonthRecord
	emp    *workforce.Employee
	loc    *workforce.Location
	first  string
	last   string
	dim    int
	okPer  bool
	regime string
	earn   map[string]*big.Rat
	ded    map[string]*big.Rat
	scal   map[string]*big.Rat // gross,total_deductions,net_paid,rate_of_wages,days_*,weekly_offs,holidays,ot_hours
	leave  map[string]*big.Rat
	bad    []badField
	// earnBad/dedBad: some component could not be parsed (sums cannot be checked)
	earnBad, dedBad, leaveBad bool
}

type badField struct{ field, value, err string }

func (p *prepared) v(k string) *big.Rat { return p.scal[k] }

type vctx struct {
	e          *Engine
	tierMax    int
	emps       map[string]*workforce.Employee
	locs       map[string]*workforce.Location
	recs       []*prepared
	periods    []string
	findings   []workforce.Finding
	runs       int
	passes     int
	locked     map[string]int
	unchecked  []string
	seenUnchk  map[string]bool
	params     []workforce.ParamUse
	seenParams map[string]bool
	cur        string // tier currently running
	daState    int    // 0 unknown, 1 some record carries DA, 2 none does
	// rule catalogue bookkeeping (rules_engine.go)
	rs         map[string]*ruleRun
	unverified map[string][]string // value states: "state|field" → records
	hidden     []workforce.Finding // locked-tier findings reduced to what the owner run flags read (keepHidden)
	hiddenSeen map[string]bool
	// streaming groups (findings_stream.go)
	grp          *streamGrouper
	seq          int
	ruleFindings map[string]int // visible findings per rule (before grouping)
	idCount      map[string]int
	cands        []blockCand // flagged findings for the owner run flags (grouped mode)
	scopeEmps    []*workforce.Employee
	headcount    map[[2]string]int
	recsForMemo  map[string][]*prepared
	ds           workforce.Dataset
	recsBy       map[string][]*prepared // ruleRecsBy cache
	mwMemo       map[string]ruleMWMemo  // ruleMWLookup cache per run
	fresh        map[string]bool        // parameter families used (freshness.go)
}

func (c *vctx) visible(tier string) bool { return tierRank[tier] <= c.tierMax }

// skip records a reason a check could not run. Reasons from locked tiers are
// not shown (they are counted only).
func (c *vctx) skip(reason string) {
	if c.cur != "" && !c.visible(c.cur) {
		return
	}
	if !c.seenUnchk[reason] {
		c.seenUnchk[reason] = true
		c.unchecked = append(c.unchecked, reason)
	}
}

func (c *vctx) use(p Param) {
	if c.cur != "" && !c.visible(c.cur) {
		return
	}
	c.noteFresh(paramFamily(p.Key), p.Jurisdiction)
	u := p.Use()
	k := u.Key + "@" + u.EffectiveFrom
	if !c.seenParams[k] {
		c.seenParams[k] = true
		c.params = append(c.params, u)
	}
}

// done records one evaluation of a legacy-coded check (one check on one
// record/employee/group). It passes when it produced no finding above "info".
func (c *vctx) done(code string, fs []workforce.Finding) {
	r := ruleByCode[code]
	if r == nil {
		panic("compliance: check code not in the rule catalogue: " + code)
	}
	c.eval(r, fs)
}

// skipC records a not-checked reason for a legacy-coded check.
func (c *vctx) skipC(code, reason string) {
	if r := ruleByCode[code]; r != nil {
		c.unchk(r, reason)
		return
	}
	c.skip(reason)
}

func newFinding(code string, p *prepared, sev, field, observed, expected, msg string) workforce.Finding {
	info := catalogueByCode[code]
	f := workforce.Finding{
		Tier: info.Tier, Check: code, Severity: sev, Blocking: sev == "critical",
		Field: field, Observed: observed, Expected: expected, Message: msg,
		Remedy: info.Remedy, Rule: info.Rule,
	}
	if p != nil {
		f.Employee = p.r.EmployeeCode
		f.LocationID = p.r.LocationID
		f.Period = p.r.Period
		f.Source = p.r.Source
	}
	return f
}

// Validate runs every check. Checks of tiers above `tier` are run but only
// counted in LockedByTier. Free checks are always shown.
func (e *Engine) Validate(ds workforce.Dataset, locs []workforce.Location, periods []string, tier string) workforce.ValidationReport {
	return e.validate(ds, locs, periods, tier, nil)
}

// validate runs the checks; with grp the visible findings are grouped as
// they are emitted (findings_stream.go) instead of being held.
func (e *Engine) validate(ds workforce.Dataset, locs []workforce.Location, periods []string, tier string, grp *streamGrouper) workforce.ValidationReport {
	c := &vctx{e: e, emps: map[string]*workforce.Employee{}, locs: map[string]*workforce.Location{},
		locked: map[string]int{}, seenUnchk: map[string]bool{}, seenParams: map[string]bool{}, rs: map[string]*ruleRun{}, ds: ds,
		grp: grp, ruleFindings: map[string]int{}, idCount: map[string]int{}}
	rank, ok := tierRank[tier]
	if !ok {
		c.skip(fmt.Sprintf("tier %q not recognised: only free checks shown", tier))
		tier = workforce.TierFree
	}
	c.tierMax = rank
	for i := range ds.Employees {
		emp := &ds.Employees[i]
		if _, dup := c.emps[emp.Code]; !dup && emp.Code != "" {
			c.emps[emp.Code] = emp
		}
	}
	for i := range locs {
		c.locs[locs[i].ID] = &locs[i]
	}
	// scope
	periodSet := map[string]bool{}
	for _, p := range periods {
		periodSet[p] = true
	}
	if len(periodSet) == 0 {
		for _, p := range ds.Periods {
			periodSet[p] = true
		}
	}
	if len(periodSet) == 0 {
		for _, m := range ds.Months {
			periodSet[m.Period] = true
		}
	}
	for p := range periodSet {
		c.periods = append(c.periods, p)
	}
	sort.Strings(c.periods)
	for i := range ds.Months {
		m := &ds.Months[i]
		if !periodSet[m.Period] {
			continue
		}
		if len(locs) > 0 && c.locs[m.LocationID] == nil {
			continue
		}
		c.recs = append(c.recs, e.prepare(m, c))
	}
	if len(locs) == 0 {
		c.skip("state-specific checks (minimum wage, PT, LWF): no locations supplied")
	}

	c.cur = workforce.TierFree
	c.freeChecks()
	c.cur = workforce.TierBasic
	c.basicChecks()
	c.cur = workforce.TierPremium
	c.premiumChecks()
	c.cur = workforce.TierPlatinum
	c.platinumChecks()
	c.cur = ""
	c.runCatalogueRules()

	// regime summary
	regimes := map[string]bool{}
	for _, p := range c.periods {
		regimes[e.Regime(p)] = true
	}
	regime := ""
	for r := range regimes {
		if regime == "" {
			regime = r
		} else {
			regime = "mixed"
		}
	}

	if c.grp == nil {
		sort.SliceStable(c.findings, func(a, b int) bool { return findingLess(&c.findings[a], &c.findings[b]) })
		for i := range c.findings {
			c.findings[i].ID = c.findingID(&c.findings[i])
		}
	} else {
		c.assembleGrouped()
	}
	for _, t := range tierOrder {
		if tierRank[t] > c.tierMax {
			if _, ok := c.locked[t]; !ok {
				c.locked[t] = 0
			}
		}
	}
	if c.findings == nil {
		c.findings = []workforce.Finding{}
	}
	if c.unchecked == nil {
		c.unchecked = []string{}
	}
	rep := workforce.ValidationReport{
		Tier: tier, Regime: regime, ChecksRun: c.runs, ChecksPassed: c.passes,
		Findings: c.findings, LockedByTier: c.locked,
	}
	c.finishRules(&rep)
	if c.grp != nil {
		rep.FindingsBeforeGrouping = c.grp.total
	}
	if c.unchecked == nil {
		c.unchecked = []string{}
	}
	if c.params == nil {
		c.params = []workforce.ParamUse{}
	}
	rep.Unchecked, rep.Parameters = c.unchecked, c.params
	rep.Freshness = c.freshnessReport()
	return rep
}

func (e *Engine) prepare(m *workforce.MonthRecord, c *vctx) *prepared {
	// Maps are sized to their inputs and left nil when empty: at 100,000
	// employees the empty deduction and leave maps alone cost hundreds of MB,
	// and reads from a nil map are safe.
	p := &prepared{r: m, emp: c.emps[m.EmployeeCode], loc: c.locs[m.LocationID],
		earn: ratMap(len(m.Earnings)), ded: ratMap(len(m.Deductions)), scal: map[string]*big.Rat{}, leave: ratMap(len(m.LeaveDays))}
	p.first, p.last, p.dim, p.okPer = periodBounds(m.Period)
	p.regime = e.Regime(m.Period)
	parse := func(field, s string) (*big.Rat, bool) {
		v, ok, err := parseDec(s)
		if err != nil {
			p.bad = append(p.bad, badField{field, s, err.Error()})
			return nil, false
		}
		return v, ok
	}
	for _, k := range sortedKeys(m.Earnings) {
		if v, ok := parse("earn."+k, m.Earnings[k]); ok {
			p.earn[k] = v
		} else if strings.TrimSpace(m.Earnings[k]) != "" {
			p.earnBad = true
		}
	}
	for _, k := range sortedKeys(m.Deductions) {
		if v, ok := parse("deduct."+k, m.Deductions[k]); ok {
			p.ded[k] = v
		} else if strings.TrimSpace(m.Deductions[k]) != "" {
			p.dedBad = true
		}
	}
	for _, k := range sortedKeys(m.LeaveDays) {
		if v, ok := parse("leave."+k, m.LeaveDays[k]); ok {
			p.leave[k] = v
		} else if strings.TrimSpace(m.LeaveDays[k]) != "" {
			p.leaveBad = true
		}
	}
	for k, s := range map[string]string{
		"gross": m.Gross, "total_deductions": m.TotalDeduct, "net_paid": m.NetPaid,
		"rate_of_wages": m.RateOfWages, "days_payable": m.DaysPayable, "days_worked": m.DaysWorked,
		"weekly_offs": m.WeeklyOffs, "holidays": m.Holidays, "ot_hours": m.OTHours,
	} {
		if v, ok := parse(k, s); ok {
			p.scal[k] = v
		}
	}
	sort.Slice(p.bad, func(a, b int) bool { return p.bad[a].field < p.bad[b].field })
	return p
}

// ratMap allocates a parsed-value map only when there are values to hold.
func ratMap(n int) map[string]*big.Rat {
	if n == 0 {
		return nil
	}
	return make(map[string]*big.Rat, n)
}

func sortedKeys(m map[string]string) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

func sumMap(m map[string]*big.Rat) *big.Rat {
	s := zero()
	for _, v := range m {
		s = add(s, v)
	}
	return s
}

// ---------- Free ----------

func (c *vctx) freeChecks() {
	const F = "FREE_PERIOD_REGIME"
	for _, per := range c.periods {
		var fs []workforce.Finding
		switch c.e.Regime(per) {
		case RegimeTransition:
			f := newFinding(F, nil, "warning", "period", per, "split at "+c.e.commencement,
				fmt.Sprintf("Wage period %s contains the Labour Codes commencement (%s). Split the period (1–20 Nov pre-code, 21–30 Nov Labour Code) or document the regime applied; both format sets are offered.", per, c.e.commencement))
			f.Period = per
			fs = append(fs, f)
		case RegimeUnknown:
			f := newFinding(F, nil, "critical", "period", per, "YYYY-MM", "Wage period is not a valid YYYY-MM month.")
			f.Period = per
			fs = append(fs, f)
		}
		c.done(F, fs)
	}

	seen := map[string]int{}
	for _, p := range c.recs {
		r := p.r
		// FREE_IDENTITY
		var fs []workforce.Finding
		if strings.TrimSpace(r.EmployeeCode) == "" {
			fs = append(fs, newFinding("FREE_IDENTITY", p, "critical", "employee_code", "", "employee code", "Month record has no employee code."))
		} else if !ruleCleanID(r.EmployeeCode) {
			fs = append(fs, newFinding("FREE_IDENTITY", p, "critical", "employee_code", fmt.Sprintf("%q", r.EmployeeCode), "code without control characters or leading/trailing spaces", "Employee identifier has an invalid format (control characters or stray spaces)."))
		} else if p.emp == nil {
			fs = append(fs, newFinding("FREE_IDENTITY", p, "critical", "employee_code", r.EmployeeCode, "code present in Employees", "Employee code is not in the Employees list."))
		}
		if !p.okPer {
			fs = append(fs, newFinding("FREE_IDENTITY", p, "critical", "period", r.Period, "YYYY-MM", "Wage period is not a valid YYYY-MM month."))
		}
		c.done("FREE_IDENTITY", fs)

		// FREE_DUPLICATE
		key := r.EmployeeCode + "|" + r.LocationID + "|" + r.Period
		seen[key]++
		fs = nil
		if seen[key] > 1 {
			fs = append(fs, newFinding("FREE_DUPLICATE", p, "critical", "", fmt.Sprintf("occurrence %d", seen[key]), "1 row per employee/location/period", "Duplicate month row for the same employee, location and period."))
		}
		c.done("FREE_DUPLICATE", fs)

		// FREE_NUMBER_FORMAT
		fs = nil
		for _, b := range p.bad {
			fs = append(fs, newFinding("FREE_NUMBER_FORMAT", p, "critical", b.field, b.value, "plain decimal", b.err))
		}
		c.done("FREE_NUMBER_FORMAT", fs)

		// FREE_MISSING (blank is not zero)
		fs = nil
		for _, fv := range [][2]string{{"days_payable", r.DaysPayable}, {"gross", r.Gross}, {"total_deductions", r.TotalDeduct}, {"net_paid", r.NetPaid}} {
			if strings.TrimSpace(fv[1]) != "" {
				continue
			}
			// Value states (R07): not applicable is not missing; withheld and
			// unavailable are not checked, with the reason; blank is missing.
			switch st := r.StateOf(fv[0], fv[1]); st {
			case workforce.ValueNotApplicable:
			case workforce.ValueWithheld, workforce.ValueUnavailable:
				c.skipC("FREE_MISSING", fv[0]+" "+map[string]string{workforce.ValueWithheld: "withheld by the source", workforce.ValueUnavailable: "unavailable from the source"}[st]+" for some records: not checked")
			default:
				fs = append(fs, newFinding("FREE_MISSING", p, "error", fv[0], "(blank)", "a value (0 if truly zero)", fv[0]+" not supplied; blank is treated as not supplied, never as zero."))
			}
		}
		c.done("FREE_MISSING", fs)

		// FREE_GROSS_SUM
		if g := p.v("gross"); g != nil && !p.earnBad && len(p.earn) > 0 {
			s := sumMap(p.earn)
			fs = nil
			if s.Cmp(g) != 0 {
				f := newFinding("FREE_GROSS_SUM", p, "error", "gross", money(g), money(s),
					fmt.Sprintf("Gross %s does not equal the sum of earnings %s (difference %s).", money(g), money(s), money(sub(g, s))))
				f.Trace = &workforce.CalcTrace{Formula: "gross = Σ earnings", Operands: append([]workforce.TraceOperand{traceOp(p, "gross", "gross", g)}, traceMapOps(p, "earn.", p.earn)...),
					Steps:    []workforce.TraceStep{traceStep("Σ earnings", "sum of the earning components", s), traceStep("difference", "gross − Σ earnings", sub(g, s))},
					Rounding: &workforce.TraceRounding{Stage: "none: exact comparison of supplied amounts", Mode: "exact", Precision: 2}, Result: money(s)}
				fs = append(fs, f)
			}
			c.done("FREE_GROSS_SUM", fs)
		}
		// FREE_DEDUCT_SUM
		if t := p.v("total_deductions"); t != nil && !p.dedBad && len(p.ded) > 0 {
			s := sumMap(p.ded)
			fs = nil
			if s.Cmp(t) != 0 {
				f := newFinding("FREE_DEDUCT_SUM", p, "error", "total_deductions", money(t), money(s),
					fmt.Sprintf("Total deductions %s does not equal the sum of deductions %s.", money(t), money(s)))
				f.Trace = &workforce.CalcTrace{Formula: "total deductions = Σ deductions", Operands: append([]workforce.TraceOperand{traceOp(p, "total deductions", "total_deductions", t)}, traceMapOps(p, "deduct.", p.ded)...),
					Steps:    []workforce.TraceStep{traceStep("Σ deductions", "sum of the deduction components", s)},
					Rounding: &workforce.TraceRounding{Stage: "none: exact comparison of supplied amounts", Mode: "exact", Precision: 2}, Result: money(s)}
				fs = append(fs, f)
			}
			c.done("FREE_DEDUCT_SUM", fs)
		}
		// FREE_NET
		if g, t, n := p.v("gross"), p.v("total_deductions"), p.v("net_paid"); g != nil && t != nil && n != nil {
			exp := sub(g, t)
			fs = nil
			if exp.Cmp(n) != 0 {
				// owner PAYR-027: ±₹1 tolerance; a smaller non-zero difference is still reported (exactness)
				sev := "error"
				if absRat(sub(exp, n)).Cmp(mustDec("1")) <= 0 {
					sev = "warning"
				}
				f := newFinding("FREE_NET", p, sev, "net_paid", money(n), money(exp),
					fmt.Sprintf("Net paid %s ≠ gross %s − deductions %s.", money(n), money(g), money(t)))
				f.Trace = &workforce.CalcTrace{Formula: "net paid = gross − total deductions",
					Operands: []workforce.TraceOperand{traceOp(p, "gross", "gross", g), traceOp(p, "total deductions", "total_deductions", t), traceOp(p, "net paid", "net_paid", n)},
					Steps:    []workforce.TraceStep{traceStep("expected net", "gross − total deductions", exp), traceStep("difference", "net paid − expected", sub(n, exp))},
					Rounding: &workforce.TraceRounding{Stage: "comparison: a difference within ₹1 is a warning (owner PAYR-027), above ₹1 an error", Mode: "exact", Precision: 2}, Result: money(exp)}
				fs = append(fs, f)
			}
			c.done("FREE_NET", fs)
		}
		// FREE_DAYS_RANGE
		if p.okPer {
			dim := big.NewRat(int64(p.dim), 1)
			fs = nil
			for _, k := range []string{"days_payable", "days_worked", "weekly_offs", "holidays"} {
				if v := p.v(k); v != nil && v.Cmp(dim) > 0 {
					fs = append(fs, newFinding("FREE_DAYS_RANGE", p, "error", k, num(v), fmt.Sprintf("≤ %d", p.dim),
						fmt.Sprintf("%s %s exceeds the %d days in %s.", k, num(v), p.dim, r.Period)))
				}
			}
			if !p.leaveBad && len(p.leave) > 0 {
				if s := sumMap(p.leave); s.Cmp(dim) > 0 {
					fs = append(fs, newFinding("FREE_DAYS_RANGE", p, "error", "leave_days", num(s), fmt.Sprintf("≤ %d", p.dim), "Total leave days exceed the days in the month."))
				}
			}
			if len(r.Attendance) > p.dim {
				for d := p.dim; d < len(r.Attendance); d++ {
					if strings.TrimSpace(r.Attendance[d]) != "" {
						fs = append(fs, newFinding("FREE_DAYS_RANGE", p, "error", fmt.Sprintf("att.day:%d", d+1), r.Attendance[d], fmt.Sprintf("no day %d in %s", d+1, r.Period),
							fmt.Sprintf("Attendance entered for day %d, which does not exist in %s.", d+1, r.Period)))
					}
				}
			}
			c.done("FREE_DAYS_RANGE", fs)
		}
		// FREE_ATTENDANCE_COUNT
		if dw := p.v("days_worked"); dw != nil && hasAttendance(r.Attendance) {
			cnt := zero()
			for _, a := range r.Attendance {
				switch strings.ToUpper(strings.TrimSpace(a)) {
				case "P":
					cnt = add(cnt, mustDec("1"))
				case "HD":
					cnt = add(cnt, mustDec("0.5"))
				}
			}
			fs = nil
			if cnt.Cmp(dw) != 0 {
				fs = append(fs, newFinding("FREE_ATTENDANCE_COUNT", p, "error", "days_worked", num(dw), num(cnt),
					fmt.Sprintf("Days worked %s ≠ attendance count %s (P=1, HD=0.5).", num(dw), num(cnt))))
			}
			c.done("FREE_ATTENDANCE_COUNT", fs)
		}
		// FREE_DATES
		if p.emp != nil && p.okPer {
			fs = nil
			if d := p.emp.DOJ; d != "" {
				if !isDate(d) {
					fs = append(fs, newFinding("FREE_DATES", p, "error", "emp.doj", d, "YYYY-MM-DD", "Date of joining is not a valid date."))
				} else if d > p.last {
					fs = append(fs, newFinding("FREE_DATES", p, "error", "emp.doj", d, "≤ "+p.last, "Employee joined after the end of this wage period but has a month record."))
				}
			}
			if d := p.emp.DOL; d != "" {
				if !isDate(d) {
					fs = append(fs, newFinding("FREE_DATES", p, "error", "emp.dol", d, "YYYY-MM-DD", "Date of leaving is not a valid date."))
				} else if d < p.first && isPaid(p) {
					fs = append(fs, newFinding("FREE_DATES", p, "error", "emp.dol", d, "≥ "+p.first, "Employee left before this wage period started but is shown as paid/working."))
				}
			}
			c.done("FREE_DATES", fs)
		}
		// FREE_NEGATIVE
		fs = nil
		neg := func(field string, v *big.Rat) {
			if v != nil && v.Sign() < 0 {
				fs = append(fs, newFinding("FREE_NEGATIVE", p, "error", field, money(v), "≥ 0", field+" is negative."))
			}
		}
		for _, k := range sortedRatKeys(p.earn) {
			neg("earn."+k, p.earn[k])
		}
		for _, k := range sortedRatKeys(p.ded) {
			neg("deduct."+k, p.ded[k])
		}
		for _, k := range sortedRatKeys(p.leave) {
			neg("leave."+k, p.leave[k])
		}
		for _, k := range sortedRatKeys(p.scal) {
			neg(k, p.scal[k])
		}
		c.done("FREE_NEGATIVE", fs)
	}
}

func sortedRatKeys(m map[string]*big.Rat) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

func hasAttendance(a []string) bool {
	for _, s := range a {
		if strings.TrimSpace(s) != "" {
			return true
		}
	}
	return false
}

func isPaid(p *prepared) bool {
	if g := p.v("gross"); g != nil && g.Sign() > 0 {
		return true
	}
	if d := p.v("days_worked"); d != nil && d.Sign() > 0 {
		return true
	}
	return false
}

// ---------- Basic ----------

var uanRe = regexp.MustCompile(`^[0-9]{12}$`)

// pfWages returns basic + DA; ok=false when basic is not supplied. A blank
// DA is not read as zero: when other records in the dataset carry DA the
// record is skipped; when none does, the dataset is treated as having no DA
// component and that assumption is listed among the unchecked reasons.
func (c *vctx) pfWages(p *prepared) (*big.Rat, bool) {
	b, ok := p.earn["basic"]
	if !ok {
		return nil, false
	}
	w := new(big.Rat).Set(b)
	if da, ok := p.earn["da"]; ok {
		return add(w, da), true
	}
	if c.daState == 0 {
		c.daState = 2
		for _, r := range c.recs {
			if _, ok := r.earn["da"]; ok {
				c.daState = 1
				break
			}
		}
	}
	if c.daState == 1 {
		c.skip("Basic + DA: DA not supplied for some records while others carry it; those records were not checked")
		return nil, false
	}
	c.skip("Basic + DA: no record in this dataset carries DA, so wage checks assume there is no DA component")
	return w, true
}

// appliesTo reports whether a rate limited to some establishment types
// covers loc. A location with any listed type is covered.
func appliesTo(p Param, loc *workforce.Location) bool {
	if len(p.AppliesTo) == 0 {
		return true
	}
	for _, t := range loc.EstablishmentTypes {
		for _, a := range p.AppliesTo {
			if t == a {
				return true
			}
		}
	}
	return false
}

func (c *vctx) basicChecks() {
	reg := c.e.reg
	empRate, _ := reg.Lookup("epf.employee_rate", "Central", "", "9999-12-31")
	for _, p := range c.recs {
		if !p.okPer {
			continue
		}
		wages, haveW := c.pfWages(p)
		ceilings := reg.Within("epf.wage_ceiling", "Central", "", p.first, p.last)
		if !haveW {
			c.skipC("BASIC_PF_BASE", "PF base: basic (or DA where the dataset uses DA) not supplied for some records")
		} else if len(ceilings) == 0 {
			c.skipC("BASIC_PF_BASE", "PF base: no EPF wage ceiling in force for "+p.r.Period)
		} else {
			for _, cp := range ceilings {
				c.use(cp)
			}
			c.use(empRate)
			pf, havePF := p.ded["pf"]
			// BASIC_PF_BASE
			var fs []workforce.Finding
			straddle := len(ceilings) > 1
			if straddle && wages.Cmp(mustDec(ceilings[0].Value)) > 0 {
				var parts []string
				for _, cp := range ceilings {
					parts = append(parts, fmt.Sprintf("%s (ceiling %s from %s)", money(minRat(wages, mustDec(cp.Value))), cp.Value, cp.EffectiveFrom))
				}
				f := newFinding("BASIC_PF_BASE", p, "warning", "pf_base", money(wages), strings.Join(parts, " or "),
					fmt.Sprintf("Wage month %s straddles an EPF wage-ceiling change; PF base is %s. Split the period or document the policy (EPFO guidance pending).", p.r.Period, strings.Join(parts, " / ")))
				f.Rule = ceilings[len(ceilings)-1].Provenance
				fs = append(fs, f)
			}
			if !havePF && wages.Sign() > 0 {
				fs = append(fs, newFinding("BASIC_PF_BASE", p, "info", "deduct.pf", "(blank)", "PF deduction or exclusion reason",
					"PF deduction not supplied; PF applicability cannot be determined."))
			}
			c.done("BASIC_PF_BASE", fs)

			// BASIC_PF_AMOUNT
			if havePF {
				fs = nil
				rate := mustDec(empRate.Value)
				var exps []*big.Rat
				matched := false
				for _, cp := range ceilings {
					exp := applyRounding(percentOf(EPFWages(wages, mustDec(cp.Value)), rate), empRate.Rounding)
					exps = append(exps, exp)
					if exp.Cmp(pf) == 0 {
						matched = true
					}
				}
				maxCeil := mustDec(ceilings[len(ceilings)-1].Value)
				uncapped := applyRounding(percentOf(roundHalfUp(wages, 0), rate), empRate.Rounding)
				expStr := joinMoney(exps)
				switch {
				case matched:
				case roundHalfUp(wages, 0).Cmp(maxCeil) > 0 && pf.Cmp(uncapped) == 0:
					fs = append(fs, newFinding("BASIC_PF_AMOUNT", p, "info", "deduct.pf", money(pf), expStr,
						"PF deducted on uncapped wages (12% of "+money(wages)+"). Permissible as a voluntary higher contribution; confirm the employer's policy."))
				case pf.Sign() == 0 && roundHalfUp(wages, 0).Cmp(maxCeil) > 0:
					fs = append(fs, newFinding("BASIC_PF_AMOUNT", p, "info", "deduct.pf", "0.00", expStr,
						"No PF deducted and wages exceed the ceiling: valid only for an 'excluded employee' (joined with wages above the ceiling and never a member). Verify."))
				case pf.Cmp(exps[0]) < 0:
					f := newFinding("BASIC_PF_AMOUNT", p, "error", "deduct.pf", money(pf), expStr,
						fmt.Sprintf("Employee PF %s is below 12%% of the PF base (expected %s, rounded to nearest rupee).", money(pf), expStr))
					f.Trace = c.pfTrace(p, wages, pf, empRate, ceilings, exps)
					fs = append(fs, f)
				default:
					f := newFinding("BASIC_PF_AMOUNT", p, "warning", "deduct.pf", money(pf), expStr,
						fmt.Sprintf("Employee PF %s differs from 12%% of the PF base (expected %s).", money(pf), expStr))
					f.Trace = c.pfTrace(p, wages, pf, empRate, ceilings, exps)
					fs = append(fs, f)
				}
				c.done("BASIC_PF_AMOUNT", fs)
			}
		}

		// ESI
		g := p.v("gross")
		if g == nil {
			c.skipC("BASIC_ESI_ELIGIBILITY", "ESI: gross not supplied for some records")
		} else if ceil, ok := reg.Lookup("esi.wage_ceiling", "Central", "", p.first); !ok {
			c.skipC("BASIC_ESI_ELIGIBILITY", "ESI: no wage ceiling in force for "+p.r.Period)
		} else {
			eeRate, _ := reg.Lookup("esi.employee_rate", "Central", "", p.first)
			exempt, _ := reg.Lookup("esi.employee_exempt_avg_daily_wage", "Central", "", p.first)
			c.use(ceil)
			c.use(eeRate)
			elig := new(big.Rat).Set(g)
			for _, k := range ESIExcludedEarnings {
				if v, ok := p.earn[k]; ok {
					elig = sub(elig, v)
				}
			}
			eligible := elig.Cmp(mustDec(ceil.Value)) <= 0
			esi, haveESI := p.ded["esi"]
			var fs []workforce.Finding
			lowWage := false
			if dp := p.v("days_payable"); dp != nil && dp.Sign() > 0 && exempt.Value != "" {
				lowWage = quo(g, dp).Cmp(mustDec(exempt.Value)) <= 0
				c.use(exempt)
			}
			switch {
			case eligible && !haveESI:
				fs = append(fs, newFinding("BASIC_ESI_ELIGIBILITY", p, "warning", "deduct.esi", "(blank)", "ESI deduction",
					fmt.Sprintf("ESI wages %s ≤ ceiling %s but no ESI deduction supplied.", money(elig), ceil.Value)))
			case eligible && esi.Sign() == 0 && !lowWage:
				sev := "error"
				msg := fmt.Sprintf("ESI wages %s ≤ ceiling %s but ESI deducted is 0.", money(elig), ceil.Value)
				if p.loc == nil || p.loc.Registrations["esi_code"] == "" {
					sev = "warning"
					msg += " (No ESI code recorded for the location; confirm whether the establishment is covered.)"
				}
				fs = append(fs, newFinding("BASIC_ESI_ELIGIBILITY", p, sev, "deduct.esi", "0.00", "0.75% of gross", msg))
			case !eligible && haveESI && esi.Sign() > 0:
				fs = append(fs, newFinding("BASIC_ESI_ELIGIBILITY", p, "info", "deduct.esi", money(esi), "0.00 unless coverage continues",
					fmt.Sprintf("ESI wages %s exceed the ceiling %s; deduction is valid only if the employee was covered at the start of the contribution period.", money(elig), ceil.Value)))
			}
			c.done("BASIC_ESI_ELIGIBILITY", fs)
			if eligible && haveESI && esi.Sign() > 0 {
				exp := applyRounding(percentOf(g, mustDec(eeRate.Value)), eeRate.Rounding)
				diff := absRat(sub(esi, exp))
				fs = nil
				if diff.Sign() != 0 {
					sev := "error"
					if diff.Cmp(mustDec("1")) <= 0 {
						sev = "warning"
					}
					f := newFinding("BASIC_ESI_AMOUNT", p, sev, "deduct.esi", money(esi), money(exp),
						fmt.Sprintf("Employee ESI %s ≠ 0.75%% of gross %s = %s (rounded up to the rupee).", money(esi), money(g), money(exp)))
					raw := percentOf(g, mustDec(eeRate.Value))
					f.Trace = &workforce.CalcTrace{Formula: "employee ESI = round(employee rate × gross), gross within the ESI ceiling",
						Operands: []workforce.TraceOperand{traceOp(p, "gross", "gross", g), traceOp(p, "ESI deducted", "deduct.esi", esi)},
						Params:   []workforce.TraceParam{traceParam(eeRate, ruleIDFor("BASIC_ESI_AMOUNT")), traceParam(ceil, ruleIDFor("BASIC_ESI_ELIGIBILITY"))},
						Steps:    []workforce.TraceStep{traceStep("rate × gross (unrounded)", eeRate.Value+"% × "+money(g), raw), traceStep("expected ESI", "rounded", exp)},
						Rounding: traceRounding("final amount", eeRate.Rounding), Result: money(exp)}
					fs = append(fs, f)
				}
				c.done("BASIC_ESI_AMOUNT", fs)
			}
		}

		// BASIC_STATUTORY_IDS
		if p.emp != nil {
			var fs []workforce.Finding
			if pf, ok := p.ded["pf"]; ok && pf.Sign() > 0 {
				if strings.TrimSpace(p.emp.UAN) == "" {
					fs = append(fs, newFinding("BASIC_STATUTORY_IDS", p, "error", "emp.uan", "(blank)", "12-digit UAN", "PF is deducted but the employee has no UAN."))
				} else if !uanRe.MatchString(strings.TrimSpace(p.emp.UAN)) {
					fs = append(fs, newFinding("BASIC_STATUTORY_IDS", p, "warning", "emp.uan", p.emp.UAN, "12-digit UAN", "UAN is not 12 digits."))
				}
			}
			c.done("BASIC_STATUTORY_IDS", fs)
			if esi, ok := p.ded["esi"]; ok && esi.Sign() > 0 {
				r065 := ruleByID["ESI-065"]
				var fe []workforce.Finding
				if strings.TrimSpace(p.emp.ESINo) == "" {
					fe = append(fe, c.nf(r065, p, "", "emp.esi_no", "(blank)", "ESI IP number", "ESI is deducted but the employee has no ESI number."))
				}
				c.eval(r065, fe)
			}
		}
	}

}

func joinMoney(rs []*big.Rat) string {
	var s []string
	seen := map[string]bool{}
	for _, r := range rs {
		m := money(r)
		if !seen[m] {
			seen[m] = true
			s = append(s, m)
		}
	}
	return strings.Join(s, " or ")
}

// ---------- Premium ----------

func (c *vctx) premiumChecks() {
	reg := c.e.reg
	mult, _ := reg.Lookup("ot.multiplier", "Central", "", "9999-12-31")
	hpd, _ := reg.Lookup("ot.hours_per_day", "Central", "", "9999-12-31")
	divisor, _ := reg.Lookup("min_wage.daily_divisor", "Central", "", "9999-12-31")
	states := map[string]bool{}
	for _, p := range c.recs {
		if !p.okPer {
			continue
		}
		state := ""
		if p.loc != nil {
			state = p.loc.State
			states[state] = true
		}
		// PREM_MIN_WAGE (owner MINI-079): org MW_Rate_Master, then the owner
		// minimum-wage tables, then the research/SAMPLE table in params.v1.json.
		if p.loc == nil {
			c.skipC("PREM_MIN_WAGE", "minimum wage: location not supplied for some records")
		} else if fl, ok := c.mwFloor(p); !ok {
			c.skipC("PREM_MIN_WAGE", fl.reason)
		} else {
			if fl.param != nil {
				c.use(*fl.param)
			}
			min := fl.monthly
			prefix := fl.prefix
			var fs []workforce.Finding
			ran := false
			if rate := p.v("rate_of_wages"); rate != nil {
				var floor *big.Rat
				switch p.r.RateBasis {
				case "monthly":
					floor = min
				case "daily":
					c.use(divisor)
					floor = quo(min, mustDec(divisor.Value))
				}
				if floor != nil {
					ran = true
					if rate.Cmp(roundHalfUp(floor, 2)) < 0 {
						f := newFinding("PREM_MIN_WAGE", p, "warning", "rate_of_wages", money(rate), "≥ "+money(floor),
							fmt.Sprintf("%s%s rate %s is below the %s minimum %s for %s (%s).", prefix, p.r.RateBasis, money(rate), mwGovLabel(fl, state), money(floor), fl.label, fl.note))
						f.Rule = fl.prov
						f.Trace = mwTrace(p, fl, "rate of wages ("+p.r.RateBasis+") ≥ minimum ("+p.r.RateBasis+")", []workforce.TraceOperand{traceOp(p, "rate of wages", "rate_of_wages", rate)},
							[]workforce.TraceStep{traceStep("minimum ("+p.r.RateBasis+")", map[bool]string{true: "monthly minimum ÷ daily divisor", false: "monthly minimum"}[p.r.RateBasis == "daily"], floor)}, floor)
						fs = append(fs, f)
					}
				}
			}
			if w, ok := c.pfWages(p); ok {
				if dp := p.v("days_payable"); dp != nil {
					ran = true
					exp := quo(mul(min, dp), big.NewRat(int64(p.dim), 1))
					if w.Cmp(roundHalfUp(exp, 2)) < 0 {
						f := newFinding("PREM_MIN_WAGE", p, "warning", "earn.basic+da", money(w), "≥ "+money(exp),
							fmt.Sprintf("%searned basic+DA %s is below the pro-rata minimum %s (%s × %s/%d days; %s).", prefix, money(w), money(roundHalfUp(exp, 2)), money(min), num(dp), p.dim, fl.note))
						f.Rule = fl.prov
						f.Trace = mwTrace(p, fl, "earned basic + DA ≥ monthly minimum × days payable ÷ days in month",
							[]workforce.TraceOperand{traceOp(p, "basic", "earn.basic", p.earn["basic"]), traceOp(p, "DA", "earn.da", p.earn["da"]), traceOp(p, "days payable", "days_payable", dp)},
							[]workforce.TraceStep{traceStep("earned basic + DA", "basic + DA", w), traceStep("pro-rata minimum", money(min)+" × "+num(dp)+" ÷ "+ruleItoa(p.dim), exp)}, exp)
						fs = append(fs, f)
					}
				}
			}
			if ran {
				c.done("PREM_MIN_WAGE", fs)
			} else {
				c.skipC("PREM_MIN_WAGE", "minimum wage: neither a monthly/daily rate nor basic + days payable supplied for some records")
			}
		}

		// PREM_OT
		otH := p.v("ot_hours")
		otW, haveOTW := p.earn["ot_wages"]
		if (otH != nil && otH.Sign() > 0) || (haveOTW && otW.Sign() > 0) {
			var fs []workforce.Finding
			skipOT := false
			w, haveW := c.pfWages(p)
			dp := p.v("days_payable")
			switch {
			case otH == nil || otH.Sign() == 0:
				r090 := ruleByID["OVER-090"]
				c.eval(r090, []workforce.Finding{c.nf(r090, p, "", "ot_hours", "(blank)", "OT hours", "OT wages paid but OT hours not recorded (OT register needs hours).")})
				skipOT = true
			case !haveOTW:
				r090 := ruleByID["OVER-090"]
				c.eval(r090, []workforce.Finding{c.nf(r090, p, "", "earn.ot_wages", "(blank)", "OT wages", "OT hours recorded but OT wages not supplied.")})
				skipOT = true
			case !haveW || dp == nil || dp.Sign() == 0:
				c.skipC("PREM_OT", "OT: basic or days payable not supplied for some records (hourly rate cannot be derived)")
				fs = nil
				skipOT = true
			default:
				c.use(mult)
				c.use(hpd)
				hourly := quo(quo(w, dp), mustDec(hpd.Value))
				exp := roundHalfUp(mul(mul(otH, hourly), mustDec(mult.Value)), 2)
				diff := sub(otW, exp)
				if diff.Cmp(mustDec("-1")) < 0 {
					f := newFinding("PREM_OT", p, "error", "earn.ot_wages", money(otW), money(exp),
						fmt.Sprintf("OT wages %s below %s h × hourly %s × %s = %s.", money(otW), num(otH), money(hourly), mult.Value, money(exp)))
					f.Trace = &workforce.CalcTrace{Formula: "OT wages ≥ OT hours × ordinary hourly rate × multiplier; hourly rate = (basic + DA) ÷ days payable ÷ hours per day",
						Operands: []workforce.TraceOperand{traceOp(p, "OT hours", "ot_hours", otH), traceOp(p, "basic", "earn.basic", p.earn["basic"]), traceOp(p, "DA", "earn.da", p.earn["da"]),
							traceOp(p, "days payable", "days_payable", dp), traceOp(p, "OT wages", "earn.ot_wages", otW)},
						Params: []workforce.TraceParam{traceParam(mult, ruleIDFor("PREM_OT")), traceParam(hpd, ruleIDFor("PREM_OT"))},
						Steps: []workforce.TraceStep{traceStep("basic + DA", "wages for the ordinary rate", w), traceStep("hourly rate (unrounded)", "(basic + DA) ÷ "+num(dp)+" ÷ "+hpd.Value, hourly),
							traceStep("expected OT wages", num(otH)+" × hourly × "+mult.Value, exp)},
						Rounding: &workforce.TraceRounding{Stage: "final amount only (the hourly rate is not rounded); ₹1 tolerance", Mode: "half up to the paisa", Precision: 2}, Result: money(exp)}
					fs = append(fs, f)
				} else if diff.Cmp(mustDec("1")) > 0 {
					fs = append(fs, newFinding("PREM_OT", p, "info", "earn.ot_wages", money(otW), money(exp),
						"OT wages exceed the minimum computed on basic+DA; the employer may use a wider ordinary-rate basis."))
				}
			}
			if !skipOT {
				c.eval(ruleByID["OVER-090"], nil)
				c.done("PREM_OT", fs)
			}
		}

		// PREM_PT
		if p.loc != nil {
			if !reg.HasKey("pt.slabs", state) {
				c.skipC("PREM_PT", "professional tax: no sourced slab for state "+state)
			} else if pt, ok := reg.Lookup("pt.slabs", state, "", p.first); !ok {
				c.skipC("PREM_PT", fmt.Sprintf("professional tax: no sourced slab for %s in force on %s", state, p.first))
			} else if g := p.v("gross"); g == nil {
				c.skipC("PREM_PT", "professional tax: gross not supplied for some records")
			} else {
				gender := ""
				if p.emp != nil {
					gender = p.emp.Gender
				}
				exp, ok := slabAmount(pt, g, gender, p.r.Period[5:7])
				if !ok {
					c.skipC("PREM_PT", "professional tax: gender not supplied (or not M/F) for some "+state+" employees")
				} else {
					c.use(pt)
					var fs []workforce.Finding
					have, okD := p.ded["pt"]
					switch {
					case !okD && exp.Sign() > 0:
						fs = append(fs, newFinding("PREM_PT", p, "warning", "deduct.pt", "(blank)", money(exp), "PT deduction not supplied; the "+state+" slab requires "+money(exp)+"."))
					case okD && have.Cmp(exp) != 0:
						f := newFinding("PREM_PT", p, "warning", "deduct.pt", money(have), money(exp), fmt.Sprintf("PT %s differs from the %s slab amount %s for gross %s.", money(have), state, money(exp), money(g)))
						f.Rule = pt.Provenance
						fs = append(fs, f)
					}
					c.done("PREM_PT", fs)
				}
			}
		}

		// PREM_LEAVE
		lCount := 0
		for _, a := range p.r.Attendance {
			if strings.ToUpper(strings.TrimSpace(a)) == "L" {
				lCount++
			}
		}
		if hasAttendance(p.r.Attendance) && !p.leaveBad && (lCount > 0 || len(p.leave) > 0) {
			var fs []workforce.Finding
			if len(p.leave) == 0 {
				fs = append(fs, newFinding("PREM_LEAVE", p, "warning", "leave_days", "(blank)", fmt.Sprint(lCount), "Attendance shows leave (L) but leave days are not supplied."))
			} else if s := sumMap(p.leave); s.Cmp(big.NewRat(int64(lCount), 1)) != 0 {
				fs = append(fs, newFinding("PREM_LEAVE", p, "error", "leave_days", num(s), fmt.Sprint(lCount), fmt.Sprintf("Leave days %s ≠ %d L codes in attendance.", num(s), lCount)))
			}
			c.done("PREM_LEAVE", fs)
		}
	}
	// PREM_LWF (owner LABO-076): rules_impl_statutory.go lwfChecks
	c.lwfChecks()

	// PREM_EQUAL_PAY
	gap, _ := reg.Lookup("equal_pay.gap_threshold", "Central", "", "9999-12-31")
	type grp struct {
		sum map[string]*big.Rat
		n   map[string]int
		emp map[string][]string
		any *prepared
	}
	groups := map[string]*grp{}
	var keys []string
	for _, p := range c.recs {
		rate := p.v("rate_of_wages")
		if p.emp == nil || rate == nil || p.emp.Gender == "" || p.emp.Designation == "" || p.r.RateBasis == "" {
			continue
		}
		k := strings.Join([]string{p.r.Period, p.r.LocationID, strings.ToLower(strings.TrimSpace(p.emp.Designation)), p.r.RateBasis}, "|")
		g := groups[k]
		if g == nil {
			g = &grp{sum: map[string]*big.Rat{}, n: map[string]int{}, emp: map[string][]string{}, any: p}
			groups[k] = g
			keys = append(keys, k)
		}
		if g.sum[p.emp.Gender] == nil {
			g.sum[p.emp.Gender] = zero()
		}
		g.sum[p.emp.Gender] = add(g.sum[p.emp.Gender], rate)
		g.n[p.emp.Gender]++
		g.emp[p.emp.Gender] = append(g.emp[p.emp.Gender], p.emp.Code)
	}
	sort.Strings(keys)
	for _, k := range keys {
		g := groups[k]
		if len(g.n) < 2 {
			continue
		}
		c.use(gap)
		var hi, lo *big.Rat
		var hiG, loG string
		for _, gd := range sortedIntKeys(g.n) {
			avg := quo(g.sum[gd], big.NewRat(int64(g.n[gd]), 1))
			if hi == nil || avg.Cmp(hi) > 0 {
				hi, hiG = avg, gd
			}
			if lo == nil || avg.Cmp(lo) < 0 {
				lo, loG = avg, gd
			}
		}
		var fs []workforce.Finding
		if hi.Sign() > 0 {
			pct := quo(mul(sub(hi, lo), mustDec("100")), hi)
			if pct.Cmp(mustDec(gap.Value)) > 0 {
				f := newFinding("PREM_EQUAL_PAY", g.any, "warning", "rate_of_wages",
					fmt.Sprintf("avg %s (%s: %s) vs %s (%s: %s); gap %s%%", money(hi), hiG, strings.Join(g.emp[hiG], ","), money(lo), loG, strings.Join(g.emp[loG], ","), num(roundHalfUp(pct, 2))),
					"gap ≤ "+gap.Value+"% or documented reason",
					fmt.Sprintf("Same designation %q at this location: average rate differs by gender by more than %s%%.", g.any.emp.Designation, gap.Value))
				f.Employee = ""
				f.Source = ""
				fs = append(fs, f)
			}
		}
		c.done("PREM_EQUAL_PAY", fs)
	}
}

func sortedSet(m map[string]bool) []string {
	var out []string
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

func sortedIntKeys(m map[string]int) []string {
	var out []string
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// ---------- Platinum ----------

func (c *vctx) platinumChecks() {
	var pre []string
	seenPre := map[string]bool{}
	for _, p := range c.recs {
		if !p.okPer {
			continue
		}
		if p.regime == RegimePreCode {
			if !seenPre[p.r.Period] {
				seenPre[p.r.Period] = true
				pre = append(pre, p.r.Period)
			}
			continue
		}
		line, calc, ok := c.e.restructureLine(p)
		if !ok {
			if len(calc.unknown) > 0 {
				c.skipC("PLAT_WAGE_DEFINITION", "50% wage rule: s.2(y) treatment unknown for "+strings.Join(calc.unknown, ", ")+" (classify it in Facts and classification)")
				continue
			}
			c.skipC("PLAT_WAGE_DEFINITION", "50% wage rule: earnings.basic not supplied for some records")
			continue
		}
		capP, _ := c.e.reg.Lookup("code_wages.exclusion_cap", "Central", "", c.e.commencement)
		c.use(capP)
		var fs []workforce.Finding
		if calc.excess.Sign() > 0 {
			pct := quo(mul(calc.excl, mustDec("100")), calc.total)
			msg := fmt.Sprintf("Excluded components %s are %s%% of total remuneration %s; %s above the %s%% cap is deemed wages (wages per Code %s; employer PF delta %s/month).",
				line.Exclusions, num(roundHalfUp(pct, 2)), line.TotalRemuneration, line.ExcessOver50, capP.Value, line.WagesPerCode, line.EmployerPFDelta)
			if p.regime == RegimeTransition {
				msg += " Transition month: rule applies only to wages for 21–30 Nov 2025."
			}
			fs = append(fs, newFinding("PLAT_WAGE_DEFINITION", p, "warning", "earnings", line.Exclusions+" excluded", "≤ "+money(percentOf(calc.total, mustDec(capP.Value))), msg))
		}
		c.done("PLAT_WAGE_DEFINITION", fs)
	}
	if len(pre) > 0 {
		sort.Strings(pre)
		c.skipC("PLAT_WAGE_DEFINITION", "50% wage rule: not applicable to pre-code wage periods "+strings.Join(pre, ", "))
	}
}

// findingLess is the report order: tier, period, location, employee, check.
func findingLess(fa, fb *workforce.Finding) bool {
	if tierRank[fa.Tier] != tierRank[fb.Tier] {
		return tierRank[fa.Tier] < tierRank[fb.Tier]
	}
	if fa.Period != fb.Period {
		return fa.Period < fb.Period
	}
	if fa.LocationID != fb.LocationID {
		return fa.LocationID < fb.LocationID
	}
	if fa.Employee != fb.Employee {
		return fa.Employee < fb.Employee
	}
	return fa.Check < fb.Check
}

// findingID numbers repeats of one check, period, location, employee and
// field in report order (the order of emission for identical keys).
func (c *vctx) findingID(f *workforce.Finding) string {
	base := strings.Join([]string{f.Check, f.Period, f.LocationID, f.Employee, f.Field}, ":")
	c.idCount[base]++
	if n := c.idCount[base]; n > 1 {
		return fmt.Sprintf("%s#%d", base, n)
	}
	return base
}

// emit keeps visible findings: held in full, or passed to the grouper.
func (c *vctx) emit(fs []workforce.Finding) {
	for i := range fs {
		c.ruleFindings[fs[i].RuleID]++
	}
	if c.grp == nil {
		c.findings = append(c.findings, fs...)
		return
	}
	for _, f := range fs {
		c.seq++
		f.ID = c.findingID(&f)
		if r := ruleByID[f.RuleID]; r != nil && f.Severity != "info" {
			if r = c.ov(r); r.Flags.StopRun || r.Flags.RegisterBlocking {
				c.cands = append(c.cands, blockCand{RuleID: f.RuleID, Severity: f.Severity, LocationID: f.LocationID, Period: f.Period,
					Employee: f.Employee, ID: f.ID, Tier: f.Tier, Check: f.Check, seq: c.seq})
			}
		}
		c.grp.add(f, c.seq)
	}
}

// assembleGrouped puts the individual and grouped findings in report order
// and writes the individual findings to the spill.
func (c *vctx) assembleGrouped() {
	singles, grouped := c.grp.finish(newFieldPresence(c.ds))
	all := append(singles, grouped...)
	key := func(x *seqFinding) workforce.Finding {
		return workforce.Finding{Tier: x.f.Tier, Period: x.f.Period, LocationID: x.f.LocationID, Employee: x.emp, Check: x.f.Check}
	}
	sort.SliceStable(all, func(a, b int) bool {
		ka, kb := key(&all[a]), key(&all[b])
		if findingLess(&ka, &kb) {
			return true
		}
		if findingLess(&kb, &ka) {
			return false
		}
		return all[a].seq < all[b].seq
	})
	c.findings = make([]workforce.Finding, len(all))
	var fs []workforce.Finding
	var seqs []int
	for i, x := range all {
		c.findings[i] = x.f
		if x.f.Count == 0 {
			fs, seqs = append(fs, x.f), append(seqs, x.seq)
		}
	}
	_ = c.grp.flushSingles(fs, seqs)
}
