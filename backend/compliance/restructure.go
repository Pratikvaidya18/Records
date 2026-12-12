package compliance

import (
	"fmt"
	"math/big"
	"sort"

	"interim-registers/workforce"
)

// Classification of earning keys for Code on Wages 2019 s.2(y).
//
//   - wageCore: named inclusions — (i) basic pay, (ii) dearness allowance
//     ((iii) retaining allowance has no input key).
//   - excludedKeys: payments listed in clauses (a)–(i) that count towards the
//     50% proviso: bonus (a), conveyance (d), house rent allowance (f),
//     overtime allowance (h).
//   - outsideMonth: arrears and leave encashment relate to other periods or to
//     leave; they are left out of the monthly test entirely (caveated).
//   - every other key (special, other_allowance, incentive, unknown keys) is
//     "remuneration not in the exclusion list" and is therefore wages under the
//     plain reading of s.2(y) (engineering policy, caveated).
var (
	wageCore     = []string{"basic", "da"}
	excludedKeys = map[string]string{
		"bonus":      "s.2(y)(a) statutory bonus not part of terms of employment",
		"conveyance": "s.2(y)(d) conveyance allowance",
		"hra":        "s.2(y)(f) house rent allowance",
		"ot_wages":   "s.2(y)(h) overtime allowance",
		// Work on a rest day or holiday is paid "at the overtime rate" (MH/DL
		// Wage Rules r.6(4)); treated like ot_wages (engineering reading).
		"rest_day_wages": "s.2(y)(h) overtime allowance (rest day worked, paid at the overtime rate)",
		"holiday_wages":  "s.2(y)(h) overtime allowance (holiday worked, paid at the overtime rate)",
	}
	outsideMonth = map[string]bool{"arrears": true, "leave_encashment": true, "gratuity": true} // gratuity: s.2(y)(g), paid on termination for the whole service
)

type restructCalc struct {
	core, other, excl, total, excess, wagesCode *big.Rat
	ceiling                                     Param
}

// restructureLine computes the s.2(y) analysis for one month record.
func (e *Engine) restructureLine(p *prepared) (workforce.RestructureLine, restructCalc, bool) {
	var c restructCalc
	if _, ok := p.earn["basic"]; !ok || !p.okPer {
		return workforce.RestructureLine{}, c, false
	}
	capP, _ := e.reg.Lookup("code_wages.exclusion_cap", "Central", "", e.commencement)
	c.core, c.other, c.excl = zero(), zero(), zero()
	for _, k := range sortedRatKeys(p.earn) {
		v := p.earn[k]
		if d, ok := e.cls[k]; ok && k != "basic" && k != "da" {
			// The organisation's recorded decision replaces the default.
			switch d.Class {
			case ClassWages:
				c.other = add(c.other, v)
			case ClassExcluded:
				if proviso50[d.Clause] {
					c.excl = add(c.excl, v)
				} // (j), (k): excluded and outside the 50% proviso
			}
			// ClassNotWages: not remuneration; left out of the test.
			continue
		}
		switch {
		case k == "basic" || k == "da":
			c.core = add(c.core, v)
		case excludedKeys[k] != "":
			c.excl = add(c.excl, v)
		case outsideMonth[k]:
		default:
			c.other = add(c.other, v)
		}
	}
	c.total = add(add(c.core, c.other), c.excl)
	limit := percentOf(c.total, mustDec(capP.Value))
	c.excess = maxRat(zero(), sub(c.excl, limit))
	c.wagesCode = add(add(c.core, c.other), c.excess)

	ceil, ok := e.reg.Lookup("epf.wage_ceiling", "Central", "", p.last) // last day, as rateDate
	if !ok {
		return workforce.RestructureLine{}, c, false
	}
	c.ceiling = ceil
	rate, _ := e.reg.Lookup("epf.employer_rate", "Central", "", p.last)
	ce := mustDec(ceil.Value)
	baseNow := minRat(c.core, ce)
	baseCode := minRat(c.wagesCode, ce)
	delta := sub(applyRounding(percentOf(baseCode, mustDec(rate.Value)), rate.Rounding),
		applyRounding(percentOf(baseNow, mustDec(rate.Value)), rate.Rounding))

	proposal := "No change needed: excluded components are within 50% of total remuneration."
	if c.excess.Sign() > 0 {
		proposal = fmt.Sprintf("Excluded components exceed 50%% by %s. Either (A) move %s from excluded allowances into basic/DA so that exclusions are at most 50%% (gross unchanged), or (B) keep the structure and treat %s as wages for PF, ESI and gratuity. Employer PF impact %s/month at the %s ceiling; gratuity wage base rises by %s/month.",
			money(c.excess), money(c.excess), money(c.excess), money(delta), ceil.Value, money(c.excess))
	}
	if c.other.Sign() > 0 {
		proposal += fmt.Sprintf(" Other allowances %s (special/other/incentive) are counted as wages under the plain reading of s.2(y); review.", money(c.other))
	}
	line := workforce.RestructureLine{
		Employee:          p.r.EmployeeCode,
		TotalRemuneration: money(c.total),
		WagesAsPaid:       money(c.core),
		Exclusions:        money(c.excl),
		ExcessOver50:      money(c.excess),
		WagesPerCode:      money(c.wagesCode),
		PFBaseNow:         money(baseNow),
		PFBasePerCode:     money(baseCode),
		EmployerPFDelta:   money(delta),
		Proposal:          proposal,
	}
	return line, c, true
}

// Restructure produces the Platinum Code-on-Wages analysis for one wage
// month across all locations of the dataset. Proposals only.
func (e *Engine) Restructure(ds workforce.Dataset, period string) workforce.RestructureReport {
	capP, _ := e.reg.Lookup("code_wages.exclusion_cap", "Central", "", e.commencement)
	rep := workforce.RestructureReport{Period: period, Rule: capP.Provenance, Employees: []workforce.RestructureLine{}, Summary: map[string]string{}}
	c := &vctx{e: e, emps: map[string]*workforce.Employee{}, locs: map[string]*workforce.Location{}}
	for i := range ds.Employees {
		if _, ok := c.emps[ds.Employees[i].Code]; !ok {
			c.emps[ds.Employees[i].Code] = &ds.Employees[i]
		}
	}
	c.idx = workforce.NewEmployeeIndex(ds.Employees, nil)
	totalExcess, totalDelta := zero(), zero()
	withExcess, skipped := 0, 0
	ceilingUsed := ""
	for i := range ds.Months {
		m := &ds.Months[i]
		if m.Period != period {
			continue
		}
		p := e.prepare(m, c)
		line, calc, ok := e.restructureLine(p)
		if !ok {
			skipped++
			continue
		}
		if calc.excess.Sign() > 0 {
			withExcess++
		}
		totalExcess = add(totalExcess, calc.excess)
		totalDelta = add(totalDelta, mustDec(line.EmployerPFDelta))
		ceilingUsed = calc.ceiling.Value
		rep.Employees = append(rep.Employees, line)
	}
	sort.SliceStable(rep.Employees, func(a, b int) bool { return rep.Employees[a].Employee < rep.Employees[b].Employee })
	regime := e.Regime(period)
	rep.Summary["regime"] = regime
	rep.Summary["employees"] = fmt.Sprint(len(rep.Employees))
	rep.Summary["employees_with_excess"] = fmt.Sprint(withExcess)
	rep.Summary["records_skipped_no_basic"] = fmt.Sprint(skipped)
	rep.Summary["total_excess_over_50pct"] = money(totalExcess)
	rep.Summary["total_employer_pf_delta_per_month"] = money(totalDelta)
	rep.Summary["exclusion_cap_pct"] = capP.Value
	rep.Summary["pf_wage_ceiling_used"] = ceilingUsed

	rep.Caveats = []string{
		"Proposals only. This is not legal advice; confirm with the client's counsel before changing pay structures.",
		"Wages = basic + DA (retaining allowance has no input key). Counted as exclusions under the first proviso: HRA (f), conveyance (d), overtime (h), bonus (a). Other allowances (special, other_allowance, incentive and unknown keys) are not in the s.2(y) exclusion list and are treated as wages; some advisers treat incentive as commission (i) — review.",
		"Arrears and leave encashment are left out of the monthly test because they relate to other periods or leave; they may need separate treatment.",
		"Variable items (OT, bonus) are counted in the month paid, which can trigger an add-back in that month only; some advisers test on fixed pay. Confirm the policy.",
		"Employer PF delta = 12% × (min(wages per Code, ceiling) − min(basic + DA, ceiling)), each rounded to the nearest rupee; many employers contribute only on the capped wage. Uncapped contributions would raise the impact.",
		"PF ceiling and employer rate are those in force on the last day of the wage month; for 2026-09 that is the 25000.00 ceiling effective 17 Sep 2026.",
		"Remuneration in kind (up to 15% under the s.2(y) explanation) and employer PF/pension contributions are not in the input and are not modelled.",
		"The same definition applies under the Code on Social Security 2020 s.2(88), so the ESI and gratuity wage bases rise by the same excess.",
		"Statutory text cited from secondary commentary; the bare act was not reachable from the build environment.",
	}
	if len(e.cls) > 0 {
		rep.Caveats = append([]string{"Organisation component decisions applied: " + e.classificationSummary() + ". Components without a decision use the default treatment below."}, rep.Caveats...)
		rep.Summary["org_classification_decisions"] = fmt.Sprint(len(e.cls))
	}
	if regime == RegimePreCode {
		rep.Caveats = append([]string{"Period " + period + " is before the Labour Codes commencement (" + e.commencement + "): s.2(y) did not apply. Figures are shown for planning only."}, rep.Caveats...)
	} else if regime == RegimeTransition {
		rep.Caveats = append([]string{"Period " + period + " straddles the Labour Codes commencement: s.2(y) applies only to wages from " + e.commencement + "."}, rep.Caveats...)
	}
	return rep
}

// CodeWagesExcess returns, per employee code, the Code on Wages s.2(y)
// add-back (exclusions above the 50% cap) of the period's month records, as
// the validator's COW-002 computes it. Records before the Codes commenced
// are left out; ok is false when the period is wholly pre-Code.
func (e *Engine) CodeWagesExcess(ds workforce.Dataset, period string) (map[string]*big.Rat, bool) {
	if e.Regime(period) == RegimePreCode {
		return nil, false
	}
	out := map[string]*big.Rat{}
	c := &vctx{e: e, emps: map[string]*workforce.Employee{}, locs: map[string]*workforce.Location{}}
	for i := range ds.Employees {
		if _, ok := c.emps[ds.Employees[i].Code]; !ok {
			c.emps[ds.Employees[i].Code] = &ds.Employees[i]
		}
	}
	c.idx = workforce.NewEmployeeIndex(ds.Employees, nil)
	for i := range ds.Months {
		m := &ds.Months[i]
		if m.Period != period {
			continue
		}
		if _, calc, ok := e.restructureLine(e.prepare(m, c)); ok && calc.excess.Sign() > 0 {
			out[m.EmployeeCode] = add(zeroIfNil(out[m.EmployeeCode]), calc.excess)
		}
	}
	return out, true
}

func zeroIfNil(r *big.Rat) *big.Rat {
	if r == nil {
		return zero()
	}
	return r
}
