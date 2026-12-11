// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package compliance

import (
	"fmt"
	"math/big"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"interim-registers/workforce"
)

// Leave, bonus, gratuity, maternity, overtime, women's night work and
// Code on Wages component rules.

func init() {
	reg := ruleRegister

	// ---------- leave ----------
	reg("ruleLEAV082", func(c *vctx, r *Rule) {
		c.ruleEachRec(r, func(p *prepared) ([]workforce.Finding, bool) {
			if p.loc == nil || (p.r.LeaveClosing == "" && len(p.r.LeaveClosingBy) == 0 && len(p.leave) == 0) {
				return nil, false
			}
			if ruleLeaveFor(p.loc.State) == nil {
				return []workforce.Finding{c.nf(r, p, "", "leave_policy", "(none for "+p.loc.State+")", "a state leave policy", "Leave policy unmapped.")}, true
			}
			return nil, true
		})
	})
	reg("ruleLEAV083", func(c *vctx, r *Rule) {
		c.ruleEachRec(r, func(p *prepared) ([]workforce.Finding, bool) {
			var fs []workforce.Finding
			any := false
			chk := func(field, s string) {
				if v, ok := ruleDec(s); ok {
					any = true
					if v.Sign() < 0 {
						fs = append(fs, c.nf(r, p, "", field, num(v), "≥ 0", "Negative leave balance."))
					}
				}
			}
			chk("leave_opening", p.r.LeaveOpening)
			chk("leave_closing", p.r.LeaveClosing)
			for _, k := range sortedKeys(p.r.LeaveClosingBy) {
				chk("leave."+k+".closing", p.r.LeaveClosingBy[k])
			}
			return fs, any
		})
	})
	// LEAV-084: earned-leave accrual for shop/commercial locations, by the
	// state's basis (rules/leave_acts.v1.json over the owner matrix): per days
	// worked → floor(days_worked / N); per year → annual ÷ 12. A record with
	// days worked but no leave earned is flagged when at least one day is due.
	// Karnataka and Maharashtra are checked by STAT-106 / STAT-107 instead.
	// The Act's annual qualifying days (e.g. 240) cannot be tested on a
	// monthly record and are not applied.
	reg("ruleLEAV084", func(c *vctx, r *Rule) {
		c.ruleEachRec(r, func(p *prepared) ([]workforce.Finding, bool) {
			earned, have := ruleDec(p.r.LeaveEarned)
			dw := p.v("days_worked")
			if (!have && dw == nil) || p.loc == nil || !ruleHasType(p.loc, "shop", "commercial") {
				return nil, false
			}
			lp := ruleLeaveFor(p.loc.State)
			if lp != nil && lp.DedicatedRule != "" {
				return nil, false
			}
			var exp *big.Rat
			var basis string
			switch {
			case lp != nil && lp.Basis == "per_days_worked":
				if dw == nil {
					return nil, false
				}
				n, _ := ruleDec(lp.DaysPerLeaveDay)
				q := quo(dw, n)
				exp = new(big.Rat).SetInt(new(big.Int).Quo(new(big.Int).Set(q.Num()), q.Denom()))
				basis = "1 day per " + lp.DaysPerLeaveDay + " days worked"
			case lp != nil && lp.EarnedLeave != nil && lp.Annual:
				yr := new(big.Rat).SetFloat64(*lp.EarnedLeave)
				exp = roundHalfUp(quo(yr, mustDec("12")), 2)
				basis = num(yr) + " days a year"
			default:
				c.unchk(r, "no earned-leave rate configured for "+p.loc.State)
				return nil, false
			}
			var f workforce.Finding
			switch {
			case !have && dw == nil:
				return nil, false
			case !have:
				if exp.Cmp(mustDec("1")) < 0 {
					return nil, true
				}
				f = c.nf(r, p, "", "leave_earned", "(not supplied)", "≥ "+num(exp)+" ("+basis+")",
					"Earned leave not supplied; expected ≥ "+num(exp)+" for "+num(dw)+" days worked.")
			case earned.Cmp(exp) < 0:
				f = c.nf(r, p, "", "leave_earned", num(earned), "≥ "+num(exp)+" ("+basis+")", "Leave accrual mismatch with the state leave policy.")
			default:
				return nil, true
			}
			f.Rule = lp.Provenance
			return []workforce.Finding{f}, true
		})
	})
	reg("ruleLEAV085", func(c *vctx, r *Rule) {
		c.ruleEachRec(r, func(p *prepared) ([]workforce.Finding, bool) {
			v, ok := p.earn["leave_encashment"]
			if !ok || v.Sign() == 0 {
				return nil, false
			}
			if p.emp != nil && isDate(p.emp.DOL) && p.emp.DOL <= p.last && p.emp.DOL >= ruleAddMonths(p.first, -1) {
				return nil, true
			}
			if pol := c.rulePolicy(p.r.LocationID); pol != nil && strings.EqualFold(pol.LeaveEncashmentMode, "AnnualWindow") &&
				strings.Contains(strings.ToLower(pol.AnnualEncashmentMonth), strings.ToLower(ruleMonthName(p.r.Period))) {
				return nil, true
			}
			return []workforce.Finding{c.nf(r, p, "", "earn.leave_encashment", money(v), "exit date or an annual encashment window", "Leave encashment paid without separation/annual basis. Classification risk.")}, true
		})
	})
	reg("ruleLEAV086", func(c *vctx, r *Rule) {
		for _, code := range ruleSortedKeys(c.ruleRecsBy()) {
			ps := c.ruleRecsBy()[code]
			for i := 1; i < len(ps); i++ {
				a, b := ps[i-1], ps[i]
				va, ok1 := a.earn["leave_encashment"]
				vb, ok2 := b.earn["leave_encashment"]
				if !ok1 || va.Sign() == 0 || nextPeriod(a.r.Period) != b.r.Period {
					continue
				}
				var fs []workforce.Finding
				if ok2 && vb.Sign() > 0 {
					fs = append(fs, c.nf(r, b, "", "earn.leave_encashment", money(vb), "not in consecutive months", "Repeated monthly leave encashment detected; may be treated as regular allowance."))
				}
				c.eval(r, fs)
			}
		}
	})
	// accrual checks earned leave against 1 day per N days worked (N is the
	// parameter). flagMissing: when days worked is present but leave earned is
	// blank, raise an advisory instead of skipping the record (both states,
	// per the Act research of 10 Dec 2026).
	// The state each accrual rule binds to is its catalogue
	// applies_when.state_scope; the value is the param key.
	accrual := func(id, key string, flagMissing bool) {
		reg(id, func(c *vctx, r *Rule) {
			c.ruleEachRec(r, func(p *prepared) ([]workforce.Finding, bool) {
				earned, haveEarned := ruleDec(p.r.LeaveEarned)
				if (!haveEarned && !flagMissing) || p.loc == nil || !ruleInStateScope(r, p.loc.State) || !ruleHasType(p.loc, "shop", "commercial") {
					return nil, false
				}
				v, ok := c.ruleParamDec(r, key, p.loc.State, "", p.first)
				if !ok {
					return nil, false
				}
				dw := p.v("days_worked")
				if dw == nil {
					return nil, false
				}
				exp := new(big.Rat).SetInt(new(big.Int).Quo(new(big.Int).Set(quo(dw, v).Num()), quo(dw, v).Denom()))
				if !haveEarned {
					if exp.Sign() > 0 {
						return []workforce.Finding{c.nf(r, p, "", "leave_earned", "(not supplied)", "≥ "+num(exp),
							"Earned leave not supplied; expected ≥ "+num(exp)+" for "+num(dw)+" days worked.")}, true
					}
					return nil, true // fewer days worked than one leave day needs: nothing owed
				}
				if earned.Cmp(exp) < 0 {
					return []workforce.Finding{c.nf(r, p, "", "leave_earned", num(earned), "≥ "+num(exp), r.Title+".")}, true
				}
				return nil, true
			})
		})
	}
	accrual("ruleSTAT106", "leave.ka_el_days_per_day", true)
	// STAT-107: owner instruction 10 Dec 2026 — MH S&E earned leave 1 day per 20 days worked
	// (was 21 days a year); a blank leave_earned with days worked present is flagged.
	accrual("ruleSTAT107", "leave.mh_el_days_per_day", true)
	reg("ruleLEAVE002", func(c *vctx, r *Rule) {
		c.ruleEachRec(r, func(p *prepared) ([]workforce.Finding, bool) {
			earned, ok := ruleDec(p.r.LeaveEarned)
			dw := p.v("days_worked")
			if !ok || dw == nil || !ruleHasType(p.loc, "factory") {
				return nil, false
			}
			per, ok := c.ruleParamDec(r, "leave.el_days_per_day_earned", "Central", "", p.first)
			if !ok {
				return nil, false
			}
			q := quo(dw, per)
			exp := new(big.Rat).SetInt(new(big.Int).Quo(q.Num(), q.Denom()))
			if earned.Cmp(exp) < 0 {
				return []workforce.Finding{c.nf(r, p, "", "leave_earned", num(earned), "≥ "+num(exp)+" ("+num(dw)+" days ÷ "+num(per)+")", "Earned leave credited below one day per 20 days worked.")}, true
			}
			return nil, true
		})
	})
	reg("ruleLEAVE003", func(c *vctx, r *Rule) {
		c.ruleEachRec(r, func(p *prepared) ([]workforce.Finding, bool) {
			cl, ok := ruleDec(p.r.LeaveClosing)
			if !ok || !ruleHasType(p.loc, "factory") {
				return nil, false
			}
			mx, ok := c.ruleParamDec(r, "leave.el_carry_forward_max", "Central", "", p.first)
			if !ok {
				return nil, false
			}
			if cl.Cmp(mx) > 0 {
				return []workforce.Finding{c.nf(r, p, "", "leave_closing", num(cl), "≤ "+num(mx), "Earned-leave balance above the 30-day carry-forward cap.")}, true
			}
			return nil, true
		})
	})
	reg("ruleLEAVE004", func(c *vctx, r *Rule) {
		c.ruleEachRec(r, func(p *prepared) ([]workforce.Finding, bool) {
			o, ok1 := ruleDec(p.r.LeaveOpening)
			el, ok2 := p.leave["EL"]
			if !ok1 || !ok2 {
				return nil, false
			}
			e, ok := ruleDec(p.r.LeaveEarned)
			if !ok {
				e = zero()
			}
			if av := add(o, e); el.Cmp(av) > 0 {
				return []workforce.Finding{c.nf(r, p, "", "leave.EL", num(el), "≤ "+num(av), "Earned leave availed exceeds the balance available.")}, true
			}
			return nil, true
		})
	})
	reg("ruleLEAVE005", func(c *vctx, r *Rule) {
		for _, code := range ruleSortedKeys(c.ruleRecsBy()) {
			ps := c.ruleRecsBy()[code]
			for i := 1; i < len(ps); i++ {
				a, b := ps[i-1], ps[i]
				cl, ok1 := ruleDec(a.r.LeaveClosing)
				op, ok2 := ruleDec(b.r.LeaveOpening)
				if !ok1 || !ok2 || nextPeriod(a.r.Period) != b.r.Period {
					continue
				}
				var fs []workforce.Finding
				if cl.Cmp(op) != 0 {
					fs = append(fs, c.nf(r, b, "", "leave_opening", num(op), num(cl)+" (closing of "+a.r.Period+")", "Earned-leave opening balance ≠ previous month's closing."))
				}
				c.eval(r, fs)
			}
		}
	})

	// ---------- bonus ----------
	salary := func(p *prepared) (*big.Rat, bool) {
		b, ok := ruleDec(p.r.Rates["basic"])
		if !ok {
			if w, ok := p.earn["basic"]; ok {
				b = w
				if da, ok := p.earn["da"]; ok {
					b = add(b, da)
				}
				return b, true
			}
			return nil, false
		}
		if da, ok := ruleDec(p.r.Rates["da"]); ok {
			b = add(b, da)
		}
		return b, true
	}
	bonusRule := func(id string, fn func(c *vctx, r *Rule, p *prepared, b *workforce.BonusCase, ayEnd string) ([]workforce.Finding, bool)) {
		reg(id, func(c *vctx, r *Rule) {
			c.ruleEachRec(r, func(p *prepared) ([]workforce.Finding, bool) {
				b := p.r.Bonus
				if b == nil {
					return nil, false
				}
				end, ok := ruleAYEnd(b.AccountingYear)
				if !ok {
					c.unchk(r, "bonus accounting year not given as YYYY-YY")
					return nil, false
				}
				return fn(c, r, p, b, end)
			})
		})
	}
	need := func(c *vctx, r *Rule, key, date string) (*big.Rat, bool) {
		v, ok := c.ruleParamDec(r, key, "Central", "", date)
		if !ok {
			c.unchk(r, "accounting years ending after 20 Nov 2025 fall under the Code on Wages; its bonus thresholds are not loaded")
		}
		return v, ok
	}
	bonusRule("ruleBON001", func(c *vctx, r *Rule, p *prepared, b *workforce.BonusCase, end string) ([]workforce.Finding, bool) {
		if !strings.EqualFold(b.Eligible, "Y") {
			return nil, false
		}
		lim, ok := need(c, r, "bonus.eligibility_salary_max", end)
		s, ok2 := salary(p)
		if !ok || !ok2 {
			return nil, false
		}
		if s.Cmp(lim) > 0 {
			return []workforce.Finding{c.nf(r, p, "", "bonus.eligible", "Y (salary "+money(s)+")", "salary ≤ "+money(lim), "Marked eligible but salary exceeds the statutory limit: the payment is ex gratia.")}, true
		}
		return nil, true
	})
	bonusRule("ruleBONU089", func(c *vctx, r *Rule, p *prepared, b *workforce.BonusCase, end string) ([]workforce.Finding, bool) {
		lim, ok := need(c, r, "bonus.eligibility_salary_max", end)
		s, ok2 := salary(p)
		if !ok || !ok2 {
			return nil, false
		}
		amt, hasAmt := ruleDec(b.Amount)
		eligibleBySalary := s.Cmp(lim) <= 0
		switch {
		case strings.EqualFold(b.Eligible, "N") && eligibleBySalary:
			minDays, ok := need(c, r, "bonus.min_days_worked", end)
			if !ok {
				return nil, false
			}
			worked, full := c.bonusDaysWorked(p.r.EmployeeCode, end)
			switch {
			case worked.Cmp(minDays) >= 0:
				return []workforce.Finding{c.nf(r, p, "", "bonus.eligible", "N (salary "+money(s)+", "+num(worked)+" days worked)",
					"eligible (salary ≤ "+money(lim)+", ≥ "+num(minDays)+" days)", "Bonus not paid to eligible: salary within the limit and at least "+num(minDays)+" working days in the accounting year, but marked not eligible.")}, true
			case !full:
				c.unchk(r, "days worked in the bonus accounting year are not supplied for every month, so the "+num(minDays)+"-day condition cannot be decided")
				return nil, false
			}
			return nil, true
		case strings.EqualFold(b.Eligible, "Y") && (!hasAmt || amt.Sign() == 0):
			return []workforce.Finding{c.nf(r, p, "", "bonus.amount", "(blank or 0)", "statutory bonus", "Bonus not paid to eligible.")}, true
		}
		return nil, true
	})
	pctRule := func(id, key string, below bool, msg string) {
		bonusRule(id, func(c *vctx, r *Rule, p *prepared, b *workforce.BonusCase, end string) ([]workforce.Finding, bool) {
			pc, ok := ruleDec(b.Percentage)
			if !ok {
				return nil, false
			}
			lim, ok := need(c, r, key, end)
			if !ok {
				return nil, false
			}
			if (below && pc.Cmp(lim) < 0) || (!below && pc.Cmp(lim) > 0) {
				return []workforce.Finding{c.nf(r, p, "", "bonus.percentage", num(pc)+"%", map[bool]string{true: "≥ ", false: "≤ "}[below]+num(lim)+"%", msg)}, true
			}
			return nil, true
		})
	}
	pctRule("ruleBON003", "bonus.min_pct", true, "Bonus below the statutory minimum of 8.33%.")
	pctRule("ruleBON004", "bonus.max_pct", false, "Bonus above the statutory maximum of 20%.")
	bonusRule("ruleBON005", func(c *vctx, r *Rule, p *prepared, b *workforce.BonusCase, end string) ([]workforce.Finding, bool) {
		if !strings.EqualFold(b.Eligible, "Y") {
			return nil, false
		}
		pc, ok1 := ruleDec(b.Percentage)
		amt, ok2 := ruleDec(b.Amount)
		ceil, ok3 := need(c, r, "bonus.calc_ceiling", end)
		if !ok1 || !ok2 || !ok3 {
			return nil, false
		}
		start := ruleAddDays(ruleAddDays(end, 1), -365)[:7]
		var months []*prepared
		for _, q := range c.ruleRecsBy()[p.r.EmployeeCode] {
			if q.r.Period >= start && q.r.Period <= end[:7] {
				months = append(months, q)
			}
		}
		// Joiners and leavers: bonus is on the wages earned in the year
		// (s.26(1); Payment of Bonus Act s.10), so only the months employed
		// are needed.
		if need := bonusMonthsEmployed(p.emp, start, end[:7]); len(months) < need {
			c.unchk(r, fmt.Sprintf("the accounting year's %d wage months of employment are not all in the selected periods", need))
			return nil, false
		}
		base := zero()
		for _, q := range months {
			w, ok := c.pfWages(q)
			if !ok {
				return nil, false
			}
			base = add(base, minRat(w, ceil))
		}
		exp := roundHalfUp(percentOf(base, pc), 2)
		if absRat(sub(exp, amt)).Cmp(mustDec("1")) > 0 {
			return []workforce.Finding{c.nf(r, p, "", "bonus.amount", money(amt), money(exp), fmt.Sprintf("Bonus ≠ %s%% of capped salary %s over the accounting year.", num(pc), money(base)))}, true
		}
		return nil, true
	})
	bonusRule("ruleBON006", func(c *vctx, r *Rule, p *prepared, b *workforce.BonusCase, end string) ([]workforce.Finding, bool) {
		if !isDate(b.PaymentDate) {
			return nil, false
		}
		m, ok := need(c, r, "bonus.payment_months", end)
		if !ok {
			return nil, false
		}
		// last day of the month m months after the year end: 31 Mar + 8 months = 30 Nov
		due := ruleAddDays(ruleAddMonths(ruleAddDays(end, 1), ruleRatInt(m)), -1)
		if b.PaymentDate > due {
			return []workforce.Finding{c.nf(r, p, "", "bonus.payment_date", b.PaymentDate, "≤ "+due, "Bonus paid more than eight months after the accounting year.")}, true
		}
		return nil, true
	})
	bonusRule("ruleBON007", func(c *vctx, r *Rule, p *prepared, b *workforce.BonusCase, end string) ([]workforce.Finding, bool) {
		if !strings.EqualFold(b.Eligible, "Y") || p.loc == nil {
			return nil, false
		}
		pc, ok1 := ruleDec(b.Percentage)
		amt, ok2 := ruleDec(b.Amount)
		ceil, ok3 := need(c, r, "bonus.calc_ceiling", end)
		if !ok1 || !ok2 || !ok3 {
			return nil, false
		}
		base := ceil
		if fl, ok := c.mwLookup(p.loc.State, p.loc.MWZone, c.mwSkill(p), "", "", end); ok && fl.monthly.Cmp(base) > 0 {
			base = fl.monthly
		}
		start := ruleAddDays(ruleAddDays(end, 1), -365)[:7]
		n := bonusMonthsEmployed(p.emp, start, end[:7])
		max := roundHalfUp(percentOf(mul(base, big.NewRat(int64(n), 1)), pc), 2)
		if amt.Cmp(max) > 0 {
			return []workforce.Finding{c.nf(r, p, "", "bonus.amount", money(amt), "≤ "+money(max), fmt.Sprintf("Bonus exceeds %s%% × %d months employed × the calculation ceiling %s: computed on uncapped salary.", num(pc), n, money(base)))}, true
		}
		return nil, true
	})
	bonusRule("ruleBON008", func(c *vctx, r *Rule, p *prepared, b *workforce.BonusCase, end string) ([]workforce.Finding, bool) {
		amt, ok := ruleDec(b.Amount)
		if !strings.EqualFold(b.Eligible, "Y") || !ok {
			return nil, false
		}
		mn, ok := need(c, r, "bonus.min_amount", end)
		if !ok {
			return nil, false
		}
		if amt.Cmp(mn) < 0 {
			return []workforce.Finding{c.nf(r, p, "", "bonus.amount", money(amt), "≥ "+money(mn), "Bonus below the ₹100 minimum.")}, true
		}
		return nil, true
	})
	reg("ruleBONU088", func(c *vctx, r *Rule) {
		share, ok := c.ruleParamDec(r, "risk.monthly_bonus_share", "Central", "", "9999-12-31")
		if !ok {
			return
		}
		for _, lp := range c.ruleLocPeriods() {
			n, b := 0, 0
			for _, p := range c.recs {
				if p.r.LocationID == lp[0] && p.r.Period == lp[1] {
					n++
					if v, ok := p.earn["bonus"]; ok && v.Sign() > 0 && p.r.Bonus == nil {
						b++
					}
				}
			}
			if n == 0 {
				continue
			}
			var fs []workforce.Finding
			if b > 1 && rulePct(big.NewRat(int64(b), 1), big.NewRat(int64(n), 1)).Cmp(share) > 0 {
				fs = append(fs, c.ruleLocFinding(r, lp[0], lp[1], "", "earn.bonus", fmt.Sprintf("%d of %d employees", b, n), "annual statutory bonus", "Suspicious monthly bonus: paid as a monthly fixed component to most employees."))
			}
			c.eval(r, fs)
		}
	})

	// ---------- gratuity ----------
	leaver := func(c *vctx, r *Rule, fn func(p *prepared, y, d int) ([]workforce.Finding, bool)) {
		c.ruleEachRec(r, func(p *prepared) ([]workforce.Finding, bool) {
			if p.emp == nil || !isDate(p.emp.DOL) || p.emp.DOL < p.first || p.emp.DOL > p.last || !isDate(p.emp.DOJ) {
				return nil, false
			}
			y, d, ok := ruleServiceYears(p.emp.DOJ, p.emp.DOL)
			if !ok {
				return nil, false
			}
			return fn(p, y, d)
		})
	}
	reg("ruleGRAT001", func(c *vctx, r *Rule) {
		leaver(c, r, func(p *prepared, y, d int) ([]workforce.Finding, bool) {
			mn, ok := c.ruleParamDec(r, "gratuity.min_service_years", "Central", "", p.emp.DOL)
			if !ok {
				return nil, false
			}
			if big.NewRat(int64(y), 1).Cmp(mn) < 0 {
				return nil, true
			}
			if v, ok := p.earn["gratuity"]; ok && v.Sign() > 0 {
				return nil, true
			}
			return []workforce.Finding{c.nf(r, p, "", "earn.gratuity", "(not recorded)", fmt.Sprintf("gratuity for %d years' service", y), "Gratuity due on leaving after five years; no payment recorded.")}, true
		})
	})
	reg("ruleGRAT002", func(c *vctx, r *Rule) {
		leaver(c, r, func(p *prepared, y, d int) ([]workforce.Finding, bool) {
			days, ok := c.ruleParamDec(r, "gratuity.interpretation_days", "Central", "", p.emp.DOL)
			if !ok || y != 4 {
				return nil, false
			}
			if big.NewRat(int64(d), 1).Cmp(days) >= 0 {
				return []workforce.Finding{c.nf(r, p, "info", "emp.dol", fmt.Sprintf("4 years %d days", d), "review eligibility", "Four years and 240+ days: several High Courts treat this as five years (interpretation); review.")}, true
			}
			return nil, true
		})
	})
	reg("ruleGRAT003", func(c *vctx, r *Rule) {
		leaver(c, r, func(p *prepared, y, d int) ([]workforce.Finding, bool) {
			if p.emp.Nature != "fixed_term" {
				return nil, false
			}
			mn, ok := c.ruleParamDec(r, "gratuity.fixed_term_min_years", "Central", "", p.emp.DOL)
			if !ok {
				return nil, false
			}
			if big.NewRat(int64(y), 1).Cmp(mn) < 0 {
				return nil, true
			}
			if v, ok := p.earn["gratuity"]; ok && v.Sign() > 0 {
				return nil, true
			}
			return []workforce.Finding{c.nf(r, p, "", "earn.gratuity", "(not recorded)", "pro-rata gratuity", "Fixed-term employee leaving after one year: gratuity not recorded.")}, true
		})
	})
	reg("ruleGRAT004", func(c *vctx, r *Rule) {
		leaver(c, r, func(p *prepared, y, d int) ([]workforce.Finding, bool) {
			g, ok := p.earn["gratuity"]
			if !ok || g.Sign() == 0 {
				return nil, false
			}
			dpy, ok1 := c.ruleParamDec(r, "gratuity.days_per_year", "Central", "", p.emp.DOL)
			md, ok2 := c.ruleParamDec(r, "gratuity.month_days", "Central", "", p.emp.DOL)
			last, ok3 := ruleDec(p.r.Rates["basic"])
			if !ok1 || !ok2 {
				return nil, false
			}
			if !ok3 {
				c.unchk(r, "last drawn wage (rate.basic + rate.da) not supplied")
				return nil, false
			}
			if da, ok := ruleDec(p.r.Rates["da"]); ok {
				last = add(last, da)
			}
			yrs := y
			if d > 182 {
				yrs++
			}
			exp := roundHalfUp(quo(mul(mul(last, dpy), big.NewRat(int64(yrs), 1)), md), 2)
			if g.Cmp(exp) < 0 {
				return []workforce.Finding{c.nf(r, p, "", "earn.gratuity", money(g), "≥ "+money(exp), fmt.Sprintf("Gratuity below 15/26 × last wage %s × %d years.", money(last), yrs))}, true
			}
			return nil, true
		})
	})
	reg("ruleGRAT005", func(c *vctx, r *Rule) {
		c.ruleEachRec(r, func(p *prepared) ([]workforce.Finding, bool) {
			g, ok := p.earn["gratuity"]
			if !ok || g.Sign() == 0 {
				return nil, false
			}
			on := p.last
			if p.emp != nil && isDate(p.emp.DOL) {
				on = p.emp.DOL
			}
			cl, ok := c.ruleParamDec(r, "gratuity.ceiling", "Central", "", on)
			if !ok {
				c.unchk(r, "gratuity ceiling under the Code on Social Security is not loaded (to be notified)")
				return nil, false
			}
			if g.Cmp(cl) > 0 {
				return []workforce.Finding{c.nf(r, p, "", "earn.gratuity", money(g), "≤ "+money(cl), "Gratuity above the statutory ceiling: the excess is not statutory gratuity.")}, true
			}
			return nil, true
		})
	})
	reg("ruleGRAT006", func(c *vctx, r *Rule) {
		for _, p := range c.recsFor(r) {
			g, ok := p.earn["gratuity"]
			if !ok || g.Sign() == 0 || p.emp == nil || !isDate(p.emp.DOL) || !isDate(p.r.PaymentDate) {
				continue
			}
			days, ok := c.ruleParamDec(r, "gratuity.payment_days", "Central", "", p.emp.DOL)
			if !ok {
				continue
			}
			var fs []workforce.Finding
			if n, _ := ruleDays(p.emp.DOL, p.r.PaymentDate); big.NewRat(int64(n), 1).Cmp(days) > 0 {
				fs = append(fs, c.nf(r, p, "", "payment_date", p.r.PaymentDate, "≤ "+ruleAddDays(p.emp.DOL, ruleRatInt(days)), "Gratuity paid more than 30 days after it became payable."))
			}
			c.eval(r, fs)
		}
	})

	// ---------- maternity ----------
	mat := func(id string, fn func(c *vctx, r *Rule, p *prepared, m *workforce.MaternityCase) ([]workforce.Finding, bool)) {
		reg(id, func(c *vctx, r *Rule) {
			c.ruleEachRec(r, func(p *prepared) ([]workforce.Finding, bool) {
				if p.r.Maternity == nil {
					return nil, false
				}
				return fn(c, r, p, p.r.Maternity)
			})
		})
	}
	reg("ruleMAT001", func(c *vctx, r *Rule) {
		c.ruleEachRec(r, func(p *prepared) ([]workforce.Finding, bool) {
			_, ml := p.leave["ML"]
			mb, hasMB := p.earn["maternity_benefit"]
			if p.r.Maternity == nil && !ml && !(hasMB && mb.Sign() > 0) {
				return nil, false
			}
			if p.emp == nil || p.emp.Gender == "" {
				c.unchk(r, "gender not supplied for an employee with maternity entries")
				return nil, false
			}
			if p.emp.Gender != "F" {
				return []workforce.Finding{c.nf(r, p, "", "emp.gender", p.emp.Gender, "F", "Maternity entries recorded for an employee who is not recorded as a woman.")}, true
			}
			return nil, true
		})
	})
	mat("ruleMAT002", func(c *vctx, r *Rule, p *prepared, m *workforce.MaternityCase) ([]workforce.Finding, bool) {
		d, ok := ruleDec(m.DaysEmployed)
		if !ok {
			return nil, false
		}
		mn, ok := c.ruleParamDec(r, "maternity.min_days", "Central", "", p.first)
		if !ok {
			return nil, false
		}
		if d.Cmp(mn) < 0 {
			return []workforce.Finding{c.nf(r, p, "", "mat.days_employed", num(d), "≥ "+num(mn), "Fewer than 80 days' work in the 12 months before delivery: eligibility not met — confirm.")}, true
		}
		return nil, true
	})
	mat("ruleMAT003", func(c *vctx, r *Rule, p *prepared, m *workforce.MaternityCase) ([]workforce.Finding, bool) {
		b, ok := ruleDec(m.BonusAmount)
		if !ok {
			return nil, false
		}
		on := p.first
		if isDate(m.BonusDate) {
			on = m.BonusDate
		}
		mn, ok := c.ruleParamDec(r, "maternity.medical_bonus", "Central", "", on)
		if !ok {
			return nil, false
		}
		if b.Cmp(mn) < 0 {
			return []workforce.Finding{c.nf(r, p, "", "mat.bonus_amount", money(b), "≥ "+money(mn), "Medical bonus below ₹3,500.")}, true
		}
		return nil, true
	})
	mat("ruleMAT004", func(c *vctx, r *Rule, p *prepared, m *workforce.MaternityCase) ([]workforce.Finding, bool) {
		if !isDate(m.ChildBirthDate) {
			return nil, false
		}
		pre, ok1 := c.ruleParamDec(r, "maternity.prenatal_weeks", "Central", "", p.first)
		mx, ok2 := c.ruleParamDec(r, "maternity.max_weeks", "Central", "", p.first)
		if !ok1 || !ok2 {
			return nil, false
		}
		from := ruleAddDays(m.ChildBirthDate, -7*ruleRatInt(pre))
		to := ruleAddDays(from, 7*ruleRatInt(mx))
		var fs []workforce.Finding
		for _, x := range []struct{ f, d string }{{"mat.discharge_date", m.DischargeDate}, {"emp.dol", p.emp.DOL}} {
			if isDate(x.d) && x.d >= from && x.d <= to {
				fs = append(fs, c.nf(r, p, "", x.f, x.d, "not between "+from+" and "+to, "Discharge or exit during maternity absence."))
			}
		}
		return fs, true
	})
	mat("ruleMAT005", func(c *vctx, r *Rule, p *prepared, m *workforce.MaternityCase) ([]workforce.Finding, bool) {
		if !isDate(m.ProofDeliveryDate) || !isDate(m.SubsequentDate) {
			return nil, false
		}
		d, ok := c.ruleParamDec(r, "maternity.post_delivery_payment_days", "Central", "", p.first)
		if !ok {
			return nil, false
		}
		if n, _ := ruleDays(m.ProofDeliveryDate, m.SubsequentDate); big.NewRat(int64(n), 1).Cmp(d) > 0 {
			return []workforce.Finding{c.nf(r, p, "", "mat.subsequent_date", m.SubsequentDate, "≤ "+ruleAddDays(m.ProofDeliveryDate, ruleRatInt(d)), "Post-delivery benefit paid later than 48 hours after proof of delivery.")}, true
		}
		return nil, true
	})
	mat("ruleMAT006", func(c *vctx, r *Rule, p *prepared, m *workforce.MaternityCase) ([]workforce.Finding, bool) {
		if !isDate(m.AdvanceDate) || !isDate(m.ChildBirthDate) {
			return nil, false
		}
		if m.AdvanceDate > m.ChildBirthDate {
			return []workforce.Finding{c.nf(r, p, "", "mat.advance_date", m.AdvanceDate, "≤ "+m.ChildBirthDate, "Pre-delivery benefit paid after the birth (not in advance).")}, true
		}
		return nil, true
	})
	births := func(c *vctx) map[string]string {
		out := map[string]string{}
		for _, p := range c.recs {
			if m := p.r.Maternity; m != nil && isDate(m.ChildBirthDate) {
				out[p.r.EmployeeCode] = m.ChildBirthDate
			}
		}
		return out
	}
	reg("ruleMAT007", func(c *vctx, r *Rule) {
		b := births(c)
		c.ruleEachRec(r, func(p *prepared) ([]workforce.Finding, bool) {
			ml, ok := p.leave["ML"]
			birth := b[p.r.EmployeeCode]
			if !ok || ml.Sign() == 0 || birth == "" {
				return nil, false
			}
			pre, ok := c.ruleParamDec(r, "maternity.prenatal_weeks", "Central", "", p.first)
			if !ok {
				return nil, false
			}
			earliest := ruleAddDays(birth, -7*ruleRatInt(pre))
			if p.last < earliest {
				return []workforce.Finding{c.nf(r, p, "", "leave.ML", num(ml), "ML from "+earliest, "Maternity leave more than eight weeks before delivery.")}, true
			}
			return nil, true
		})
	})
	reg("ruleMAT008", func(c *vctx, r *Rule) {
		for _, code := range ruleSortedKeys(c.ruleRecsBy()) {
			tot := zero()
			var last *prepared
			for _, p := range c.ruleRecsBy()[code] {
				if v, ok := p.leave["ML"]; ok {
					tot, last = add(tot, v), p
				}
			}
			if last == nil {
				continue
			}
			wk, ok := c.ruleParamDec(r, "maternity.max_weeks", "Central", "", last.first)
			if !ok {
				continue
			}
			var fs []workforce.Finding
			if mx := mul(wk, mustDec("7")); tot.Cmp(mx) > 0 {
				fs = append(fs, c.nf(r, last, "", "leave.ML", num(tot)+" days in scope", "≤ "+num(mx), "Maternity leave recorded beyond 26 weeks."))
			}
			c.eval(r, fs)
		}
	})
	reg("ruleMAT009", func(c *vctx, r *Rule) {
		hc := c.ruleHeadcount()
		for _, lp := range c.ruleLocPeriods() {
			loc := c.locs[lp[0]]
			_, first, _, _ := periodBounds(lp[1])
			th, ok := c.ruleParamDec(r, "maternity.creche_headcount", "Central", "", first)
			if !ok || loc == nil {
				continue
			}
			n := hc[lp]
			if loc.Headcount > n {
				n = loc.Headcount
			}
			if big.NewRat(int64(n), 1).Cmp(th) < 0 {
				continue
			}
			c.eval(r, []workforce.Finding{c.ruleLocFinding(r, lp[0], lp[1], "info", "loc.headcount", strconv.Itoa(n), "crèche facility", "50 or more employees: a crèche is required (facility evidence is not captured).")})
		}
	})
	reg("ruleMAT010", func(c *vctx, r *Rule) {
		has := map[string]bool{}
		for _, p := range c.recs {
			if _, ok := p.leave["ML"]; ok || p.r.Maternity != nil {
				has[p.r.EmployeeCode] = true
			}
		}
		c.ruleEachRec(r, func(p *prepared) ([]workforce.Finding, bool) {
			v, ok := p.earn["maternity_benefit"]
			if !ok || v.Sign() == 0 {
				return nil, false
			}
			if !has[p.r.EmployeeCode] {
				return []workforce.Finding{c.nf(r, p, "", "earn.maternity_benefit", money(v), "ML leave or a maternity register entry", "Maternity benefit paid without a maternity record in scope.")}, true
			}
			return nil, true
		})
	})

	// ---------- overtime ----------
	reg("ruleSTAT109", func(c *vctx, r *Rule) {
		type k struct{ emp, q string }
		sum := map[k]*big.Rat{}
		last := map[k]*prepared{}
		for _, p := range c.recs {
			h := p.v("ot_hours")
			if h == nil || !ruleHasType(p.loc, "factory") || !p.okPer {
				continue
			}
			kk := k{p.r.EmployeeCode, ruleQuarter(p.r.Period)}
			if sum[kk] == nil {
				sum[kk] = zero()
			}
			sum[kk] = add(sum[kk], h)
			if last[kk] == nil || p.r.Period > last[kk].r.Period {
				last[kk] = p
			}
		}
		var ks []k
		for x := range sum {
			ks = append(ks, x)
		}
		sort.Slice(ks, func(a, b int) bool { return ks[a].emp+ks[a].q < ks[b].emp+ks[b].q })
		for _, x := range ks {
			p := last[x]
			own, ok := c.ruleParamDec(r, "ot.owner_quarterly_max", "Central", "", p.first)
			if !ok {
				continue
			}
			var fs []workforce.Finding
			act, okAct := c.e.rp("ot.quarterly_max", "Central", "", p.first)
			// Code era: the OSH&WC (Central) Rules 2026 r.69(4) allow 144 h a
			// quarter, more than the owner's 75 h (a Factories Act figure).
			if okAct && strings.HasPrefix(act.Provenance.Source, "OSH&WC") && mustDec(act.Value).Cmp(own) >= 0 {
				c.useP(r, act)
				switch {
				case sum[x].Cmp(mustDec(act.Value)) > 0:
					fs = append(fs, c.nf(r, p, "", "ot_hours", num(sum[x])+" h in "+x.q, "≤ "+act.Value+" h (OSH&WC (Central) Rules 2026 r.69(4))", "Quarterly OT limit exceeded."))
				case sum[x].Cmp(own) > 0:
					fs = append(fs, c.nf(r, p, "warning", "ot_hours", num(sum[x])+" h in "+x.q, "≤ "+num(own)+" h (owner rule) / "+act.Value+" h (OSH&WC (Central) Rules 2026 r.69(4))", "Quarterly OT above the owner's 75 hours but within the 144 hours of the Central OSH&WC rules; review the state figure."))
				}
				c.eval(r, fs)
				continue
			}
			switch {
			case sum[x].Cmp(own) > 0:
				fs = append(fs, c.nf(r, p, "", "ot_hours", num(sum[x])+" h in "+x.q, "≤ "+num(own)+" h", "Quarterly OT limit exceeded."))
			case okAct && sum[x].Cmp(mustDec(act.Value)) > 0:
				c.useP(r, act)
				fs = append(fs, c.nf(r, p, "warning", "ot_hours", num(sum[x])+" h in "+x.q, "≤ "+act.Value+" h (Factories Act s.64(4)(iv)) / "+num(own)+" h (owner rule)", "Quarterly OT above the 50-hour limit of s.64(4)(iv) though within the owner's 75 hours: the sources differ; review the state limit."))
			}
			c.eval(r, fs)
		}
	})
	reg("ruleOT004", func(c *vctx, r *Rule) {
		c.ruleEachRec(r, func(p *prepared) ([]workforce.Finding, bool) {
			h := p.v("ot_hours")
			if h == nil || h.Sign() == 0 || p.regime == RegimePreCode {
				return nil, false
			}
			return []workforce.Finding{c.nf(r, p, "info", "ot_hours", num(h), "worker's consent recorded", "Overtime under the OSH Code needs the worker's consent (not captured).")}, true
		})
	})
	otDays := func(p *prepared) []int {
		var out []int
		for _, part := range strings.FieldsFunc(p.r.OTDates, func(r rune) bool { return r == ',' || r == ';' || r == ' ' }) {
			if n, err := strconv.Atoi(strings.TrimSpace(part)); err == nil && n >= 1 && n <= 31 {
				out = append(out, n)
			}
		}
		return out
	}
	reg("ruleOT005", func(c *vctx, r *Rule) {
		c.ruleEachRec(r, func(p *prepared) ([]workforce.Finding, bool) {
			ds := otDays(p)
			if len(ds) == 0 || !hasAttendance(p.r.Attendance) {
				return nil, false
			}
			var fs []workforce.Finding
			for _, d := range ds {
				code := ""
				if d <= len(p.r.Attendance) {
					code = strings.ToUpper(strings.TrimSpace(p.r.Attendance[d-1]))
				}
				if code != "P" && code != "HD" {
					fs = append(fs, c.nf(r, p, "", fmt.Sprintf("att.day:%d", d), ruleOrBlank(code), "P or HD", fmt.Sprintf("OT recorded on day %d, which is not a day at work.", d)))
				}
			}
			return fs, true
		})
	})
	reg("ruleOT006", func(c *vctx, r *Rule) {
		c.ruleEachRec(r, func(p *prepared) ([]workforce.Finding, bool) {
			ext := strings.TrimSpace(p.r.OTExtent)
			h := p.v("ot_hours")
			if ext == "" || h == nil {
				return nil, false
			}
			total := zero()
			l := strings.ToLower(ext)
			if m := ruleOtAllRe.FindStringSubmatch(l); m != nil {
				total = mustDec(m[1])
			} else if m := ruleOtEachRe.FindStringSubmatch(l); m != nil {
				total = mul(mustDec(m[1]), big.NewRat(int64(len(otDays(p))), 1))
			} else {
				for _, part := range strings.FieldsFunc(strings.TrimSuffix(strings.TrimSpace(strings.TrimSuffix(l, "h")), " "), func(r rune) bool { return r == ',' || r == ';' }) {
					v, ok := ruleDec(strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(part), "h")))
					if !ok {
						c.unchk(r, "OT extent is free text that cannot be added up")
						return nil, false
					}
					total = add(total, v)
				}
			}
			if total.Cmp(h) != 0 {
				return []workforce.Finding{c.nf(r, p, "", "ot_extent", ext, num(h)+" h", fmt.Sprintf("OT extent adds up to %s h, not the %s OT hours.", num(total), num(h)))}, true
			}
			return nil, true
		})
	})

	// ---------- women's night work ----------
	reg("ruleSTAT110", func(c *vctx, r *Rule) {
		ns, ok1 := c.ruleParamDec(r, "women.night_start", "Central", "", "9999-12-31")
		ne, ok2 := c.ruleParamDec(r, "women.night_end", "Central", "", "9999-12-31")
		if !ok1 || !ok2 {
			return
		}
		c.ruleEachRec(r, func(p *prepared) ([]workforce.Finding, bool) {
			if p.emp == nil || p.emp.Gender != "F" {
				return nil, false
			}
			night := strings.Contains(strings.ToLower(p.r.Shift), "night")
			for _, s := range p.r.InOut {
				if segs, ok := ruleParseInOut(s); ok && ruleOverlapsNight(segs, ruleRatInt(ns), ruleRatInt(ne)) {
					night = true
					break
				}
			}
			if len(p.r.InOut) == 0 && p.r.Shift == "" {
				return nil, false
			}
			if !night {
				return nil, true
			}
			if p.regime == RegimePreCode && ruleHasType(p.loc, "factory") {
				return []workforce.Finding{c.nf(r, p, "error", "month.shift", ruleOrBlank(p.r.Shift), fmt.Sprintf("no work %s:00–%s:00 without a state exemption", num(ns), num(ne)), "Night shift compliance for women: Factories Act s.66 prohibits night work in a factory unless the state has exempted it.")}, true
			}
			return []workforce.Finding{c.nf(r, p, "", "month.shift", ruleOrBlank(p.r.Shift), "written consent and safeguards", "Night shift compliance for women: consent, transport and safety safeguards must be recorded (not captured).")}, true
		})
	})

	// ---------- Code on Wages components ----------
	reg("ruleCOMP", func(c *vctx, r *Rule) {
		head := map[string]string{"COMP-036": "basic", "COMP-037": "da", "COMP-038": "hra", "COMP-039": "special", "COMP-040": "conveyance", "COMP-041": "medical_allowance", "COMP-042": "other_allowance"}[r.ID]
		seen := false
		for _, p := range c.recs {
			if v, ok := p.earn[head]; ok && v.Sign() != 0 {
				seen = true
				break
			}
		}
		if !seen {
			return
		}
		var fs []workforce.Finding
		_, byCls := c.e.cls[head]
		mapped := c.ruleComponent(head) != nil || (byCls && head != "basic" && head != "da")
		if !mapped {
			fs = append(fs, c.nf(r, nil, "", "earn."+head, "not in Component_Mapping_Master", "PF/ESI/MW inclusion flags", r.Title))
		}
		c.eval(r, fs)
	})
	reg("ruleCOW002", func(c *vctx, r *Rule) {
		for _, p := range c.recsFor(r) {
			if p.regime == RegimePreCode {
				continue
			}
			pf, ok := p.ded["pf"]
			if !ok || pf.Sign() == 0 {
				continue
			}
			_, calc, ok := c.e.restructureLine(p)
			if !ok || calc.excess.Sign() <= 0 {
				continue
			}
			cp, ok := c.e.reg.Lookup("epf.wage_ceiling", "Central", "", p.last)
			if !ok {
				continue
			}
			w, _ := c.pfWages(p)
			if w == nil {
				c.unchk(r, "basic + DA not determinable for some records")
				continue
			}
			deemed := add(w, calc.excess)
			exp := applyRounding(percentOf(minRat(deemed, mustDec(cp.Value)), mustDec("12")), "nearest_rupee_half_up")
			var fs []workforce.Finding
			if pf.Cmp(exp) < 0 {
				fs = append(fs, c.nf(r, p, "", "deduct.pf", money(pf), money(exp), fmt.Sprintf("PF computed without the s.2(y) excess %s added back to wages.", money(calc.excess))))
			}
			c.eval(r, fs)
		}
	})
	reg("ruleCOW003", func(c *vctx, r *Rule) {
		known := map[string]bool{}
		for _, k := range workforce.EarningKeys {
			known[k] = true
		}
		c.ruleEachRec(r, func(p *prepared) ([]workforce.Finding, bool) {
			var fs []workforce.Finding
			any := false
			for _, k := range sortedRatKeys(p.earn) {
				if known[k] {
					continue
				}
				any = true
				if _, ok := c.e.cls[k]; !ok && c.ruleComponent(k) == nil {
					fs = append(fs, c.nf(r, p, "info", "earn."+k, money(p.earn[k]), "a classification decision", "Unclassified pay component treated as wages by default."))
				}
			}
			return fs, any
		})
	})
}

// bonusMonthsEmployed counts the wage months of the accounting year
// [start, end] (YYYY-MM) in which the employee was on the rolls, from the
// joining and leaving dates. A part month counts as a month.
func bonusMonthsEmployed(e *workforce.Employee, start, end string) int {
	from, to := start, end
	if e != nil && isDate(e.DOJ) && e.DOJ[:7] > from {
		from = e.DOJ[:7]
	}
	if e != nil && isDate(e.DOL) && e.DOL[:7] < to {
		to = e.DOL[:7]
	}
	n := 0
	for m := from; m <= to; m = nextPeriod(m) {
		n++
	}
	return n
}

var (
	ruleOtAllRe  = ruleRegexpMust(`\((\d+(?:\.\d+)?)\s*h in all\)`)
	ruleOtEachRe = ruleRegexpMust(`^(\d+(?:\.\d+)?)\s*h on each date`)
)

func ruleRegexpMust(s string) *regexp.Regexp { return regexp.MustCompile(s) }

func ruleMonthName(period string) string {
	names := []string{"January", "February", "March", "April", "May", "June", "July", "August", "September", "October", "November", "December"}
	m, _ := strconv.Atoi(period[5:7])
	if m < 1 || m > 12 {
		return ""
	}
	return names[m-1]
}

// bonusDaysWorked sums the days worked in the accounting year ending on ayEnd
// from the employee's month records; full is false when any of the twelve
// months is missing or has no days worked, so a low total is not mistaken
// for ineligibility.
func (c *vctx) bonusDaysWorked(code, ayEnd string) (*big.Rat, bool) {
	start := ruleAddMonths(ayEnd[:8]+"01", -11)[:7]
	end := ayEnd[:7]
	total, months := zero(), 0
	for _, p := range c.ruleRecsBy()[code] {
		if p.r.Period < start || p.r.Period > end {
			continue
		}
		if v := p.v("days_worked"); v != nil {
			total = add(total, v)
			months++
		}
	}
	return total, months >= 12
}
