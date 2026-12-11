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
	idx        *workforce.EmployeeIndex // pay row -> employee by code within the row's client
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
	rs     map[string]*ruleRun
	hidden []workforce.Finding // findings of locked tiers (counted, used only for owner run flags)
	ds     workforce.Dataset
	recsBy map[string][]*prepared // ruleRecsBy cache
	mwMemo map[string]ruleMWMemo  // ruleMWLookup cache per run
	// ruleOverlay is e.ruleOverlay for this run (nil = catalogue as embedded).
	ruleOverlay map[string]RuleOverlay
	// incomplete names the rules (or legacy tiers) that stopped on an
	// internal error in this run (guardRule, guardTier).
	incomplete []string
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
	c := &vctx{e: e, emps: map[string]*workforce.Employee{}, locs: map[string]*workforce.Location{},
		locked: map[string]int{}, seenUnchk: map[string]bool{}, seenParams: map[string]bool{}, rs: map[string]*ruleRun{}, ds: ds,
		ruleOverlay: e.ruleOverlay}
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
	c.idx = workforce.NewEmployeeIndex(ds.Employees, locs)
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
	c.guardTier(workforce.TierFree, c.freeChecks)
	c.cur = workforce.TierBasic
	c.guardTier(workforce.TierBasic, c.basicChecks)
	c.cur = workforce.TierPremium
	c.guardTier(workforce.TierPremium, c.premiumChecks)
	c.cur = workforce.TierPlatinum
	c.guardTier(workforce.TierPlatinum, c.platinumChecks)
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

	c.guardTier("identity", c.sameNameFindings)

	sort.SliceStable(c.findings, func(a, b int) bool {
		fa, fb := c.findings[a], c.findings[b]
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
	})
	ids := map[string]int{}
	for i := range c.findings {
		f := &c.findings[i]
		base := strings.Join([]string{f.Check, f.Period, f.LocationID, f.Employee, f.Field}, ":")
		ids[base]++
		f.ID = base
		if n := ids[base]; n > 1 {
			f.ID = fmt.Sprintf("%s#%d", base, n)
		}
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
	if c.unchecked == nil {
		c.unchecked = []string{}
	}
	if c.params == nil {
		c.params = []workforce.ParamUse{}
	}
	rep.Unchecked, rep.Parameters = c.unchecked, c.params
	rep.Incomplete = c.incomplete
	return rep
}

func (e *Engine) prepare(m *workforce.MonthRecord, c *vctx) *prepared {
	emp := c.emps[m.EmployeeCode]
	if c.idx != nil {
		emp = c.idx.Find(m.EmployeeCode, m.LocationID)
	}
	p := &prepared{r: m, emp: emp, loc: c.locs[m.LocationID],
		earn: map[string]*big.Rat{}, ded: map[string]*big.Rat{}, scal: map[string]*big.Rat{}, leave: map[string]*big.Rat{}}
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
			if strings.TrimSpace(fv[1]) == "" {
				fs = append(fs, newFinding("FREE_MISSING", p, "error", fv[0], "(blank)", "a value (0 if truly zero)", fv[0]+" not supplied; blank is treated as not supplied, never as zero."))
			}
		}
		c.done("FREE_MISSING", fs)

		// FREE_GROSS_SUM
		if g := p.v("gross"); g != nil && !p.earnBad && len(p.earn) > 0 {
			s := sumMap(p.earn)
			fs = nil
			if s.Cmp(g) != 0 {
				fs = append(fs, newFinding("FREE_GROSS_SUM", p, "error", "gross", money(g), money(s),
					fmt.Sprintf("Gross %s does not equal the sum of earnings %s (difference %s).", money(g), money(s), money(sub(g, s)))))
			}
			c.done("FREE_GROSS_SUM", fs)
		}
		// FREE_DEDUCT_SUM
		if t := p.v("total_deductions"); t != nil && !p.dedBad && len(p.ded) > 0 {
			s := sumMap(p.ded)
			fs = nil
			if s.Cmp(t) != 0 {
				fs = append(fs, newFinding("FREE_DEDUCT_SUM", p, "error", "total_deductions", money(t), money(s),
					fmt.Sprintf("Total deductions %s does not equal the sum of deductions %s.", money(t), money(s))))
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
				fs = append(fs, newFinding("FREE_NET", p, sev, "net_paid", money(n), money(exp),
					fmt.Sprintf("Net paid %s ≠ gross %s − deductions %s.", money(n), money(g), money(t))))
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
			// A payroll may count a half day whose other half is paid leave
			// (HD with a Leave sheet type, not LOP/LWP) as a whole day worked;
			// both readings are accepted.
			alt := add(cnt, quo(mustDec(fmt.Sprint(hdPaidHalves(r))), mustDec("2")))
			fs = nil
			if cnt.Cmp(dw) != 0 && alt.Cmp(dw) != 0 {
				exp := num(cnt)
				if alt.Cmp(cnt) != 0 {
					exp += " or " + num(alt)
				}
				fs = append(fs, newFinding("FREE_ATTENDANCE_COUNT", p, "error", "days_worked", num(dw), exp,
					fmt.Sprintf("Days worked %s ≠ attendance count %s (P=1, HD=0.5; a half day taken as paid leave may count as 1).", num(dw), exp)))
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

// rateDate is the date a statutory rate, ceiling, divisor or threshold is read
// at for record p: the LAST day of its wage period (owner decision, PR #26,
// 2026-12-11). A version that takes effect mid-month therefore applies to
// that whole wage month: the EPF wage ceiling 15000 -> 25000 effective
// 2026-09-17 gives 25000 for September 2026. Records whose period cannot be
// parsed keep the previous behaviour (the latest version).
func rateDate(p *prepared) string {
	if p != nil && p.okPer && p.last != "" {
		return p.last
	}
	return latestParam
}

// latestParam reads the latest version of a parameter. The rule pack's
// statutory limits (night hours, weekly and half-day hours, child and
// adolescent ages, PT annual cap, VDA cycle) and internal thresholds (risk,
// anomaly, completeness, rounding tolerance, plausible age) are read this way
// by owner decision (PR #26, 2026-12-11). Their values are data, not code:
// rules/params.rules.v1.json, overridable by a published Governance rule
// version (Engine.rp reads the published registry first).
const latestParam = "9999-12-31"

func (c *vctx) basicChecks() {
	reg := c.e.reg
	for _, p := range c.recs {
		if !p.okPer {
			continue
		}
		// Rates are read as in force on the last day of the wage period
		// (see rateDate), not the latest version.
		empRate, _ := reg.Lookup("epf.employee_rate", "Central", "", rateDate(p))
		wages, haveW := c.pfWages(p)
		// EPF wage ceiling in force on the period's last day (rateDate): one
		// ceiling per wage month. A month containing a ceiling change is not
		// flagged; the later ceiling applies (owner decision, PR #26).
		var ceilings []Param
		if cp, ok := reg.Lookup("epf.wage_ceiling", "Central", "", rateDate(p)); ok {
			ceilings = []Param{cp}
		}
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
					exp := applyRounding(percentOf(minRat(wages, mustDec(cp.Value)), rate), empRate.Rounding)
					exps = append(exps, exp)
					if exp.Cmp(pf) == 0 {
						matched = true
					}
				}
				maxCeil := mustDec(ceilings[len(ceilings)-1].Value)
				uncapped := applyRounding(percentOf(wages, rate), empRate.Rounding)
				expStr := joinMoney(exps)
				switch {
				case matched:
				case wages.Cmp(maxCeil) > 0 && pf.Cmp(uncapped) == 0:
					fs = append(fs, newFinding("BASIC_PF_AMOUNT", p, "info", "deduct.pf", money(pf), expStr,
						"PF deducted on uncapped wages (12% of "+money(wages)+"). Permissible as a voluntary higher contribution; confirm the employer's policy."))
				case pf.Sign() == 0 && wages.Cmp(maxCeil) > 0:
					fs = append(fs, newFinding("BASIC_PF_AMOUNT", p, "info", "deduct.pf", "0.00", expStr,
						"No PF deducted and wages exceed the ceiling: valid only for an 'excluded employee' (joined with wages above the ceiling and never a member). Verify."))
				case pf.Cmp(exps[0]) < 0:
					fs = append(fs, newFinding("BASIC_PF_AMOUNT", p, "error", "deduct.pf", money(pf), expStr,
						fmt.Sprintf("Employee PF %s is below 12%% of the PF base (expected %s, rounded to nearest rupee).", money(pf), expStr)))
				default:
					fs = append(fs, newFinding("BASIC_PF_AMOUNT", p, "warning", "deduct.pf", money(pf), expStr,
						fmt.Sprintf("Employee PF %s differs from 12%% of the PF base (expected %s).", money(pf), expStr)))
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
			for _, k := range []string{"ot_wages", "bonus", "arrears", "leave_encashment"} {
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
					fs = append(fs, newFinding("BASIC_ESI_AMOUNT", p, sev, "deduct.esi", money(esi), money(exp),
						fmt.Sprintf("Employee ESI %s ≠ 0.75%% of gross %s = %s (rounded up to the rupee).", money(esi), money(g), money(exp))))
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

// codeOTExpected is the OT minimum on the Code-era basis of the OSH&WC
// (Central) Rules 2026 r.69(3): monthly basic+DA rate ÷ ot.code_daily_divisor
// (26) ÷ ot.hours_per_day × hours × multiplier. Only for monthly-rated
// records with basic (and DA) rates, in periods where the parameter is in
// force.
func (c *vctx) codeOTExpected(p *prepared, h *big.Rat, mult Param) (*big.Rat, Param, bool) {
	cp, ok := c.e.reg.Lookup("ot.code_daily_divisor", "Central", "", p.first)
	if !ok || p.r.RateBasis != "monthly" || p.regime == RegimePreCode {
		return nil, Param{}, false
	}
	hpd, ok := c.e.reg.Lookup("ot.hours_per_day", "Central", "", rateDate(p))
	if !ok {
		return nil, Param{}, false
	}
	basic, ok := ruleDec(p.r.Rates["basic"])
	if !ok {
		return nil, Param{}, false
	}
	if da, ok := ruleDec(p.r.Rates["da"]); ok {
		basic = add(basic, da)
	}
	hourly := quo(quo(basic, mustDec(cp.Value)), mustDec(hpd.Value))
	return roundHalfUp(mul(mul(h, hourly), mustDec(mult.Value)), 2), cp, true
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
	states := map[string]bool{}
	for _, p := range c.recs {
		if !p.okPer {
			continue
		}
		mult, _ := reg.Lookup("ot.multiplier", "Central", "", rateDate(p))
		hpd, _ := reg.Lookup("ot.hours_per_day", "Central", "", rateDate(p))
		divisor, _ := reg.Lookup("min_wage.daily_divisor", "Central", "", rateDate(p))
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
							fmt.Sprintf("%s%s rate %s is below the %s minimum %s for %s (%s).", prefix, p.r.RateBasis, money(rate), state, money(floor), fl.label, fl.note))
						f.Rule = fl.prov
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
					fs = append(fs, f)
				} else if code, cp, ok := c.codeOTExpected(p, otH, mult); ok && sub(otW, code).Cmp(mustDec("-1")) < 0 {
					// OSH&WC (Central) Rules 2026 r.69(3): a monthly-paid worker's
					// daily wages are 1/26 of the monthly wages. Central rules, used
					// as interim practice for state-sphere establishments: warning.
					c.use(cp)
					fs = append(fs, newFinding("PREM_OT", p, "warning", "earn.ot_wages", money(otW), money(code),
						fmt.Sprintf("OT wages %s below %s h × hourly %s × %s = %s on the 1/26 daily-wage basis of the OSH&WC (Central) Rules 2026 r.69(3) (monthly basic+DA rate ÷ 26 ÷ %s h).",
							money(otW), num(otH), money(quo(code, mul(otH, mustDec(mult.Value)))), mult.Value, money(code), hpd.Value)))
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
		// Leave on the day marks in half days: L and the client's own leave
		// marks (CL, SL, EL, LOP…) count a day each, and a half day (HD)
		// taken as leave on the Leave sheet counts half a day.
		lHalves := workforce.LeaveHalvesMarked(p.r, false)
		lDays := big.NewRat(int64(lHalves), 2)
		if hasAttendance(p.r.Attendance) && !p.leaveBad && (lHalves > 0 || len(p.leave) > 0) {
			var fs []workforce.Finding
			if len(p.leave) == 0 {
				fs = append(fs, newFinding("PREM_LEAVE", p, "warning", "leave_days", "(blank)", num(lDays), "Attendance shows leave but leave days are not supplied."))
			} else if s := sumMap(p.leave); s.Cmp(lDays) != 0 {
				fs = append(fs, newFinding("PREM_LEAVE", p, "error", "leave_days", num(s), num(lDays), fmt.Sprintf("Leave days %s ≠ %s leave days on the attendance marks (half days taken as leave count ½).", num(s), num(lDays))))
			}
			c.done("PREM_LEAVE", fs)
		}
	}
	// PREM_LWF (owner LABO-076): rules_impl_statutory.go lwfChecks
	c.lwfChecks()

	// PREM_EQUAL_PAY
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
		// Groups are per wage period (the key starts with the period).
		gap, _ := reg.Lookup("equal_pay.gap_threshold", "Central", "", rateDate(g.any))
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

// sameNameFindings flags two different employee codes that share a name.
// A shared name is an anomaly. It does not stop a register.
func (c *vctx) sameNameFindings() {
	by := map[string][]string{}
	for code, e := range c.emps {
		name := strings.ToLower(strings.Join(strings.Fields(e.Name), " "))
		if name == "" || code == "" {
			continue
		}
		by[name] = append(by[name], code)
	}
	for name, codes := range by {
		if len(codes) < 2 {
			continue
		}
		sort.Strings(codes)
		for _, code := range codes {
			c.findings = append(c.findings, workforce.Finding{
				Tier: workforce.TierBasic, Check: "ID-NAME", Severity: "warning",
				Employee: code, Field: "name", Observed: c.emps[code].Name,
				Expected: "one employee code per name",
				Message:  "Name " + c.emps[code].Name + " is also used by " + strings.Join(without(codes, code), ", "),
				Remedy:   "Confirm these are different people, or correct the duplicate.",
			})
		}
		_ = name
	}
}

func without(ss []string, drop string) []string {
	var out []string
	for _, s := range ss {
		if s != drop {
			out = append(out, s)
		}
	}
	return out
}

// hdPaidHalves counts the half days (HD) whose other half the Leave sheet
// names as a paid leave type.
func hdPaidHalves(r *workforce.MonthRecord) int {
	return workforce.LeaveHalvesMarked(&workforce.MonthRecord{Attendance: hdOnly(r.Attendance), LeaveHalfDay: r.LeaveHalfDay}, true)
}

func hdOnly(att []string) []string {
	out := make([]string, len(att))
	for i, a := range att {
		if strings.EqualFold(strings.TrimSpace(a), "HD") {
			out[i] = "HD"
		}
	}
	return out
}
