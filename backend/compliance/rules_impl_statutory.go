// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package compliance

import (
	"fmt"
	"math/big"
	"regexp"
	"strconv"
	"strings"

	"interim-registers/workforce"
)

// Payment of wages, deductions, PF, ESI, PT, LWF and minimum-wage rules.

var rulePeriodRefRe = regexp.MustCompile(`(19|20)\d\d-(0[1-9]|1[0-2])|jan|feb|mar|apr|may|jun|jul|aug|sep|oct|nov|dec`)

// ruleAYEnd returns the last day of an accounting year "YYYY-YY" (1 Apr – 31 Mar).
func ruleAYEnd(ay string) (string, bool) {
	ay = strings.TrimSpace(ay)
	if len(ay) < 4 {
		return "", false
	}
	y, err := strconv.Atoi(ay[:4])
	if err != nil {
		return "", false
	}
	return fmt.Sprintf("%04d-03-31", y+1), true
}

func ruleAddMonths(d string, n int) string {
	t, ok := ruleDate(d)
	if !ok {
		return ""
	}
	return t.AddDate(0, n, 0).Format("2006-01-02")
}

// ruleHeadcount is the number of distinct employees with a record at a location in a period.
func (c *vctx) ruleHeadcount() map[[2]string]int {
	seen := map[[3]string]bool{}
	out := map[[2]string]int{}
	for _, p := range c.recs {
		k := [3]string{p.r.LocationID, p.r.Period, p.r.EmployeeCode}
		if !seen[k] {
			seen[k] = true
			out[[2]string{p.r.LocationID, p.r.Period}]++
		}
	}
	return out
}

// ruleLocPeriods iterates location-period groups in sorted order.
func (c *vctx) ruleLocPeriods() [][2]string {
	hc := c.ruleHeadcount()
	var ks []string
	idx := map[string][2]string{}
	for k := range hc {
		s := k[0] + "|" + k[1]
		ks = append(ks, s)
		idx[s] = k
	}
	ruleSortStrings(ks)
	var out [][2]string
	for _, s := range ks {
		out = append(out, idx[s])
	}
	return out
}

func ruleSortStrings(s []string) {
	for i := 1; i < len(s); i++ {
		for j := i; j > 0 && s[j] < s[j-1]; j-- {
			s[j], s[j-1] = s[j-1], s[j]
		}
	}
}

func (c *vctx) ruleLocFinding(r *Rule, loc, period, sev, field, obs, exp, msg string) workforce.Finding {
	f := c.nf(r, nil, sev, field, obs, exp, msg)
	f.LocationID, f.Period = loc, period
	return f
}

func (c *vctx) rulePolicy(locID string) *workforce.CompanyPolicy {
	m := c.e.masters
	if m == nil {
		return nil
	}
	var org *workforce.CompanyPolicy
	for i := range m.CompanyPolicy {
		cp := &m.CompanyPolicy[i]
		if cp.EstablishmentCode != "" && cp.EstablishmentCode == locID {
			return cp
		}
		if cp.EstablishmentCode == "" && org == nil {
			org = cp
		}
	}
	return org
}

func (c *vctx) ruleComponent(head string) *workforce.ComponentMapping {
	m := c.e.masters
	if m == nil {
		return nil
	}
	for i := range m.ComponentMapping {
		if strings.EqualFold(strings.TrimSpace(m.ComponentMapping[i].SalaryHead), head) {
			return &m.ComponentMapping[i]
		}
	}
	return nil
}

func init() {
	reg := ruleRegister

	// ---------- payment of wages ----------
	reg("rulePAY001", func(c *vctx, r *Rule) {
		c.ruleEachRec(r, func(p *prepared) ([]workforce.Finding, bool) {
			pd := strings.TrimSpace(p.r.PaymentDate)
			if !isDate(pd) {
				return nil, false
			}
			if k := p.r.WagePeriodKind; k != "" && k != "monthly" {
				c.unchk(r, "deadline for "+k+" wage periods is not modelled")
				return nil, false
			}
			cat := "monthly"
			if p.last < c.e.commencement {
				cat = "lt1000"
				if large, ok := c.ruleParamDec(r, "wage_payment.large_headcount", "Central", "", p.last); ok && p.loc != nil && p.loc.Headcount > 0 && big.NewRat(int64(p.loc.Headcount), 1).Cmp(large) >= 0 {
					cat = "ge1000"
				}
			}
			days, ok := c.ruleParamDec(r, "wage_payment.deadline_days", "Central", cat, p.last)
			if !ok {
				c.unchk(r, "no wage-payment deadline loaded for "+p.r.Period)
				return nil, false
			}
			due := ruleAddDays(p.last, ruleRatInt(days))
			if pd > due {
				late, _ := ruleDays(due, pd)
				return []workforce.Finding{c.nf(r, p, "", "payment_date", pd, "≤ "+due, fmt.Sprintf("Wages paid %d day(s) late: due by %s (%s days after the wage period).", late, due, num(days)))}, true
			}
			return nil, true
		})
	})
	reg("rulePAY002", func(c *vctx, r *Rule) {
		c.ruleEachRec(r, func(p *prepared) ([]workforce.Finding, bool) {
			if p.emp == nil || !isDate(p.emp.DOL) || p.emp.DOL < p.first || p.emp.DOL > p.last || !isDate(p.r.PaymentDate) {
				return nil, false
			}
			days, ok := c.ruleParamDec(r, "wage_payment.final_settlement_days", "Central", "", p.emp.DOL)
			if !ok {
				return nil, false
			}
			due := ruleAddDays(p.emp.DOL, ruleRatInt(days))
			if p.r.PaymentDate > due {
				return []workforce.Finding{c.nf(r, p, "", "payment_date", p.r.PaymentDate, "≤ "+due, fmt.Sprintf("Final wages paid after %s: due within %s days of leaving on %s.", due, num(days), p.emp.DOL))}, true
			}
			return nil, true
		})
	})
	reg("rulePAY004", func(c *vctx, r *Rule) {
		c.ruleEachRec(r, func(p *prepared) ([]workforce.Finding, bool) {
			mode := strings.TrimSpace(p.r.PaymentMode)
			if mode == "" {
				return nil, false
			}
			if (mode == "bank_transfer" || mode == "electronic" || mode == "upi") && strings.TrimSpace(p.r.PaymentRef) == "" {
				return []workforce.Finding{c.nf(r, p, "", "payment_ref", "(blank)", "bank transaction reference", "Bank/electronic payment without a transaction reference.")}, true
			}
			return nil, true
		})
	})
	reg("rulePAY005", func(c *vctx, r *Rule) {
		c.ruleEachRec(r, func(p *prepared) ([]workforce.Finding, bool) {
			k := strings.TrimSpace(p.r.WagePeriodKind)
			if k == "" {
				return nil, false
			}
			if !ruleContains([]string{"monthly", "fortnightly", "weekly", "daily", "piece_rated"}, k) {
				return []workforce.Finding{c.nf(r, p, "", "wage_period_kind", k, "monthly | fortnightly | weekly | daily | piece_rated", "Wage period longer than a month or not recognised.")}, true
			}
			return nil, true
		})
	})
	reg("rulePAY006", func(c *vctx, r *Rule) {
		c.ruleEachRec(r, func(p *prepared) ([]workforce.Finding, bool) {
			od := strings.TrimSpace(p.r.OTPaymentDate)
			if !isDate(od) {
				return nil, false
			}
			cat := "monthly"
			if p.last < c.e.commencement {
				cat = "lt1000"
			}
			days, ok := c.ruleParamDec(r, "wage_payment.deadline_days", "Central", cat, p.last)
			if !ok {
				return nil, false
			}
			due := ruleAddDays(p.last, ruleRatInt(days))
			if od > due {
				return []workforce.Finding{c.nf(r, p, "", "ot_payment_date", od, "≤ "+due, "Overtime wages paid after the wage-payment time limit.")}, true
			}
			return nil, true
		})
	})
	reg("rulePAYM043", func(c *vctx, r *Rule) {
		c.ruleEachRec(r, func(p *prepared) ([]workforce.Finding, bool) {
			if strings.TrimSpace(p.r.PaymentDate) == "" {
				return []workforce.Finding{c.nf(r, p, "", "payment_date", "(blank)", "date of payment", "Payment date missing.")}, true
			}
			return nil, true
		})
	})
	reg("rulePAYM044", func(c *vctx, r *Rule) {
		c.ruleEachRec(r, func(p *prepared) ([]workforce.Finding, bool) {
			if !isDate(p.r.PaymentDate) {
				return nil, false
			}
			pol := c.rulePolicy(p.r.LocationID)
			if pol == nil || strings.TrimSpace(pol.WagePaymentDueDay) == "" {
				c.unchk(r, "no Company_Policy_Master wage_payment_due_day recorded")
				return nil, false
			}
			day, err := strconv.Atoi(strings.TrimSpace(pol.WagePaymentDueDay))
			if err != nil || day < 1 || day > 31 {
				c.unchk(r, "Company_Policy_Master wage_payment_due_day is not a day of the month")
				return nil, false
			}
			next := nextPeriod(p.r.Period)
			_, nlast, ndim, _ := periodBounds(next)
			_ = nlast
			if day > ndim {
				day = ndim
			}
			due := fmt.Sprintf("%s-%02d", next, day)
			if p.r.PaymentDate > due {
				return []workforce.Finding{c.nf(r, p, "", "payment_date", p.r.PaymentDate, "≤ "+due+" (policy due day "+pol.WagePaymentDueDay+")", "Wages appear paid after due date (configurable).")}, true
			}
			return nil, true
		})
	})
	reg("rulePAYM045", func(c *vctx, r *Rule) {
		c.ruleEachRec(r, func(p *prepared) ([]workforce.Finding, bool) {
			if strings.TrimSpace(p.r.PaymentMode) == "" && isPaid(p) {
				return []workforce.Finding{c.nf(r, p, "", "payment_mode", "(blank)", "Bank/Cash/Cheque", "Payment mode missing.")}, true
			}
			return nil, isPaid(p)
		})
	})
	reg("rulePAYM046", func(c *vctx, r *Rule) {
		c.ruleEachRec(r, func(p *prepared) ([]workforce.Finding, bool) {
			if p.r.PaymentMode != "bank_transfer" || p.emp == nil {
				return nil, false
			}
			if strings.TrimSpace(p.emp.BankAccountMasked) == "" {
				return []workforce.Finding{c.nf(r, p, "", "emp.bank_account_masked", "(blank)", "bank account", "Bank payment indicated but bank account missing.")}, true
			}
			return nil, true
		})
	})
	reg("rulePAYM047", func(c *vctx, r *Rule) {
		mn, ok := c.ruleParamDec(r, "risk.cash_headcount_min", "Central", "", "9999-12-31")
		if !ok {
			return
		}
		cash := map[[2]string]int{}
		for _, p := range c.recs {
			if p.r.PaymentMode == "cash" {
				cash[[2]string{p.r.LocationID, p.r.Period}]++
			}
		}
		for _, lp := range c.ruleLocPeriods() {
			var fs []workforce.Finding
			if n := cash[lp]; big.NewRat(int64(n), 1).Cmp(mn) >= 0 {
				fs = append(fs, c.ruleLocFinding(r, lp[0], lp[1], "", "payment_mode", fmt.Sprintf("%d paid in cash", n), "< "+num(mn), "Cash wage payment observed for large headcount. Higher documentation risk."))
			}
			c.eval(r, fs)
		}
	})

	// ---------- deductions and fines ----------
	reg("ruleDED001", func(c *vctx, r *Rule) {
		c.ruleEachRec(r, func(p *prepared) ([]workforce.Finding, bool) {
			g, t := p.v("gross"), p.v("total_deductions")
			if g == nil || t == nil || g.Sign() <= 0 {
				return nil, false
			}
			lim, ok := c.ruleParamDec(r, "deductions.max_pct", "Central", "", p.last)
			if !ok {
				return nil, false
			}
			// Base: under the Code, "wages" is s.2(y) (basic + DA + other
			// allowances + the add-back of exclusions above 50%), not gross;
			// before it, Payment of Wages Act wages (gross as supplied).
			base, baseLbl := g, "gross wages"
			if p.regime != RegimePreCode {
				if _, calc, ok := c.e.restructureLine(p); ok && calc.wagesCode.Sign() > 0 {
					base, baseLbl = calc.wagesCode, "wages under Code on Wages s.2(y)"
				} else {
					c.unchk(r, "s.2(y) wages not determinable (basic missing) for some records: gross used as the base")
				}
			}
			// The 75% co-operative society limit is Payment of Wages Act
			// s.7(3) only; the Code keeps 50%.
			if v, has := p.ded["society"]; has && v.Sign() > 0 && p.regime == RegimePreCode {
				if co, ok := c.ruleParamDec(r, "deductions.max_pct_cooperative", "Central", "", p.last); ok {
					lim = co
				}
			}
			max := percentOf(base, lim)
			if t.Cmp(max) > 0 {
				msg := fmt.Sprintf("Total deductions are %s%% of %s, above the %s%% limit.", num(roundHalfUp(rulePct(t, base), 2)), baseLbl, num(lim))
				if p.regime != RegimePreCode {
					msg += fmt.Sprintf(" The excess %s is to be carried forward and recovered from later wage periods, at most %s%% of each month's wages (Code on Wages s.18(4); e.g. Maharashtra Wage Rules 2026 r.11, Code on Wages (Delhi) Rules 2026 r.12).", money(sub(t, max)), num(lim))
				}
				return []workforce.Finding{c.nf(r, p, "", "total_deductions", money(t), "≤ "+money(max)+" ("+num(lim)+"% of "+money(base)+", "+baseLbl+")", msg)}, true
			}
			return nil, true
		})
	})
	reg("ruleDED002", func(c *vctx, r *Rule) {
		c.ruleEachRec(r, func(p *prepared) ([]workforce.Finding, bool) {
			fines, ok := p.ded["fines"]
			ev := zero()
			for _, e := range p.r.Fines {
				if v, ok := ruleDec(e.Amount); ok {
					ev = add(ev, v)
				}
			}
			if !ok || fines.Cmp(ev) < 0 {
				fines = ev
			}
			g := p.v("gross")
			if fines.Sign() == 0 || g == nil || g.Sign() <= 0 {
				return nil, false
			}
			lim, ok := c.ruleParamDec(r, "fines.max_pct", "Central", "", p.last)
			if !ok {
				return nil, false
			}
			max := roundHalfUp(percentOf(g, lim), 2)
			if fines.Cmp(max) > 0 {
				return []workforce.Finding{c.nf(r, p, "", "deduct.fines", money(fines), "≤ "+money(max), fmt.Sprintf("Fines %s are %s%% of wages %s, above the %s%% limit.", money(fines), num(roundHalfUp(rulePct(fines, g), 2)), money(g), num(lim)))}, true
			}
			return nil, true
		})
	})
	showCause := func(id, kind string) {
		reg(id, func(c *vctx, r *Rule) {
			c.ruleEachRec(r, func(p *prepared) ([]workforce.Finding, bool) {
				evs := p.r.Fines
				if kind == "damages" {
					evs = p.r.Damages
				}
				if len(evs) == 0 {
					return nil, false
				}
				var fs []workforce.Finding
				for _, e := range evs {
					sc := strings.TrimSpace(e.ShowedCause)
					l := strings.ToLower(sc)
					if sc == "" || strings.HasPrefix(l, "no") {
						fs = append(fs, c.nf(r, p, "", "event."+kind+".showed_cause", ruleOrBlank(sc), "show-cause recorded", "Deduction/fine without a recorded opportunity to show cause."))
						continue
					}
					if m := ruleDateInText.FindString(sc); m != "" && isDate(e.Date) && m > e.Date {
						fs = append(fs, c.nf(r, p, "", "event."+kind+".showed_cause", sc, "on or before "+e.Date, "Show-cause dated after the fine/deduction."))
					}
				}
				return fs, true
			})
		})
	}
	showCause("ruleDED003", "fines")
	showCause("ruleDED007", "damages")
	reg("ruleDED004", func(c *vctx, r *Rule) {
		c.ruleEachRec(r, func(p *prepared) ([]workforce.Finding, bool) {
			if len(p.r.Fines) == 0 || p.emp == nil || !isDate(p.emp.DOB) {
				return nil, false
			}
			min, ok := c.ruleParamDec(r, "fines.min_age", "Central", "", p.last)
			if !ok {
				return nil, false
			}
			var fs []workforce.Finding
			for _, e := range p.r.Fines {
				if age, ok := ruleAge(p.emp.DOB, e.Date); ok && big.NewRat(int64(age), 1).Cmp(min) < 0 {
					fs = append(fs, c.nf(r, p, "", "event.fines.date", e.Date, "age ≥ "+num(min), fmt.Sprintf("Fine imposed on a person aged %d.", age)))
				}
			}
			return fs, true
		})
	})
	reg("ruleDED005", func(c *vctx, r *Rule) {
		c.ruleEachRec(r, func(p *prepared) ([]workforce.Finding, bool) {
			var fs []workforce.Finding
			ran := false
			for _, e := range p.r.Fines {
				if !isDate(e.Date) || !isDate(e.RealisedOn) {
					continue
				}
				lim, ok := c.ruleParamDec(r, "fines.recovery_days", "Central", "", e.Date)
				if !ok {
					c.unchk(r, "fine recovery limit under the Code on Wages not loaded (fines from 21 Nov 2025)")
					continue
				}
				ran = true
				if d, _ := ruleDays(e.Date, e.RealisedOn); big.NewRat(int64(d), 1).Cmp(lim) > 0 {
					fs = append(fs, c.nf(r, p, "", "event.fines.realised_on", e.RealisedOn, fmt.Sprintf("≤ %s days after %s", num(lim), e.Date), "Fine recovered after ninety days."))
				}
			}
			return fs, ran
		})
	})
	reg("ruleDED006", func(c *vctx, r *Rule) {
		c.ruleEachRec(r, func(p *prepared) ([]workforce.Finding, bool) {
			if len(p.r.Fines) == 0 {
				return nil, false
			}
			var fs []workforce.Finding
			for _, e := range p.r.Fines {
				in := strings.TrimSpace(e.Installment)
				if in != "" && in != "1" && !strings.EqualFold(in, "one") {
					fs = append(fs, c.nf(r, p, "", "event.fines.installment", in, "recovered in one sum", "Fine recovered by instalments."))
				}
			}
			return fs, true
		})
	})
	reg("ruleDED008", func(c *vctx, r *Rule) {
		c.ruleEachRec(r, func(p *prepared) ([]workforce.Finding, bool) {
			d, ok := p.ded["damage"]
			if !ok || d.Sign() == 0 || len(p.r.Damages) == 0 {
				return nil, false
			}
			ev := zero()
			for _, e := range p.r.Damages {
				if v, ok := ruleDec(e.Amount); ok {
					ev = add(ev, v)
				}
			}
			if d.Cmp(ev) > 0 {
				return []workforce.Finding{c.nf(r, p, "", "deduct.damage", money(d), "≤ "+money(ev), "Damage deduction exceeds the damage/loss recorded.")}, true
			}
			return nil, true
		})
	})
	backed := func(id, key, kind string) {
		reg(id, func(c *vctx, r *Rule) {
			have := map[string]bool{}
			for _, p := range c.recs {
				evs := p.r.Fines
				if kind == "damages" {
					evs = p.r.Damages
				} else if kind == "advances" {
					evs = p.r.Advances
				}
				if len(evs) > 0 {
					have[p.r.EmployeeCode] = true
				}
			}
			c.ruleEachRec(r, func(p *prepared) ([]workforce.Finding, bool) {
				v, ok := p.ded[key]
				if !ok || v.Sign() == 0 {
					return nil, false
				}
				if !have[p.r.EmployeeCode] {
					if kind == "advances" {
						c.unchk(r, "advance recoveries whose advance may predate the selected periods")
						return []workforce.Finding{c.nf(r, p, "", "deduct."+key, money(v), "entry in the register of advances", "Advance recovery without reference.")}, true
					}
					return []workforce.Finding{c.nf(r, p, "", "deduct."+key, money(v), "entry in the register", "Deduction without an entry in the register for the employee in the selected periods.")}, true
				}
				return nil, true
			})
		})
	}
	backed("ruleDED009", "fines", "fines")
	backed("ruleDED010", "damage", "damages")
	backed("rulePAYR034", "advance", "advances")
	reg("ruleDED012", func(c *vctx, r *Rule) {
		c.ruleEachRec(r, func(p *prepared) ([]workforce.Finding, bool) {
			var fs []workforce.Finding
			ran := false
			for _, e := range p.r.Advances {
				if !isDate(e.Date) || !isDate(e.FirstRecovery) {
					continue
				}
				ran = true
				if e.FirstRecovery < e.Date {
					fs = append(fs, c.nf(r, p, "", "event.advances.first_recovery", e.FirstRecovery, "≥ "+e.Date, "Advance recovery starts before the advance."))
				}
			}
			return fs, ran
		})
	})

	// ---------- PF ----------
	reg("rulePF054", func(c *vctx, r *Rule) {
		c.ruleEachRec(r, func(p *prepared) ([]workforce.Finding, bool) {
			pf, ok := p.ded["pf"]
			if !ok || pf.Sign() == 0 {
				return nil, false
			}
			if _, ok := p.earn["basic"]; !ok {
				return []workforce.Finding{c.nf(r, p, "", "earn.basic", "(blank)", "PF wage base (basic + DA)", "PF base missing.")}, true
			}
			return nil, true
		})
	})
	reg("rulePF056", func(c *vctx, r *Rule) {
		c.ruleEachEmp(r, func(e *workforce.Employee) ([]workforce.Finding, bool) {
			u := strings.TrimSpace(e.UAN)
			if u == "" {
				return nil, false
			}
			if !ruleUANRe.MatchString(u) {
				return []workforce.Finding{c.nfEmp(r, e, "", "emp.uan", u, "12 digits", "UAN format invalid.")}, true
			}
			return nil, true
		})
	})
	reg("rulePF058", func(c *vctx, r *Rule) {
		c.pfEmployer(r, func(p *prepared, base *big.Rat) ([]workforce.Finding, bool) {
			total, ok := ruleDec(p.r.Employer["pf"])
			if !ok {
				a, ok1 := ruleDec(p.r.Employer["pf_epf"])
				b, ok2 := ruleDec(p.r.Employer["eps"])
				if !ok1 || !ok2 {
					return nil, false
				}
				total = add(a, b)
			}
			rate, _ := c.e.reg.Lookup("epf.employer_rate", "Central", "", "9999-12-31")
			c.useP(r, rate)
			exp := applyRounding(percentOf(base, mustDec(rate.Value)), rate.Rounding)
			if absRat(sub(exp, total)).Cmp(mustDec("1")) > 0 {
				return []workforce.Finding{c.nf(r, p, "", "employer.pf", money(total), money(exp), "Employer PF mismatch: not 12% of the PF base (±₹1).")}, true
			}
			return nil, true
		})
	})
	reg("rulePF009", func(c *vctx, r *Rule) {
		c.pfEmployer(r, func(p *prepared, base *big.Rat) ([]workforce.Finding, bool) {
			eps, ok := ruleDec(p.r.Employer["eps"])
			if !ok {
				return nil, false
			}
			rate, _ := c.e.reg.Lookup("epf.eps_rate", "Central", "", "9999-12-31")
			c.useP(r, rate)
			exp := applyRounding(percentOf(base, mustDec(rate.Value)), rate.Rounding)
			if lim, ok := c.ruleParamDec(r, "epf.eps_age_limit", "Central", "", p.first); ok && p.emp != nil && isDate(p.emp.DOB) {
				if age, _ := ruleAge(p.emp.DOB, p.first); big.NewRat(int64(age), 1).Cmp(lim) >= 0 {
					exp = zero()
				}
			}
			if p.emp != nil && strings.EqualFold(p.emp.PensionScheme, "none") {
				exp = zero()
			}
			if exp.Cmp(eps) != 0 {
				return []workforce.Finding{c.nf(r, p, "", "employer.eps", money(eps), money(exp), "EPS share ≠ 8.33% of PF wages capped at the ceiling (nil from age 58).")}, true
			}
			return nil, true
		})
	})
	reg("rulePF011", func(c *vctx, r *Rule) {
		c.pfEmployer(r, func(p *prepared, base *big.Rat) ([]workforce.Finding, bool) {
			edli, ok := ruleDec(p.r.Employer["edli"])
			if !ok {
				return nil, false
			}
			rate, ok := c.ruleParamDec(r, "epf.edli_rate", "Central", "", p.first)
			if !ok {
				return nil, false
			}
			exp := applyRounding(percentOf(base, rate), "nearest_rupee_half_up")
			if absRat(sub(exp, edli)).Cmp(mustDec("1")) > 0 {
				return []workforce.Finding{c.nf(r, p, "", "employer.edli", money(edli), money(exp), "EDLI ≠ 0.5% of PF wages capped at the ceiling.")}, true
			}
			return nil, true
		})
	})
	reg("rulePF059", func(c *vctx, r *Rule) {
		mn, ok := c.ruleParamDec(r, "risk.basic_gross_min_pct", "Central", "", "9999-12-31")
		if !ok {
			return
		}
		c.ruleEachRec(r, func(p *prepared) ([]workforce.Finding, bool) {
			b, okB := p.earn["basic"]
			g := p.v("gross")
			if !okB || g == nil || g.Sign() <= 0 {
				return nil, false
			}
			reg := false
			for k := range p.earn {
				if cm := c.ruleComponent(k); cm != nil && strings.EqualFold(cm.IsRegular, "Y") && strings.EqualFold(cm.HeadType, "Earning") && k != "basic" && k != "da" {
					reg = true
				}
			}
			if c.e.masters == nil {
				c.unchk(r, "no Component_Mapping_Master: regular allowances cannot be identified")
				return nil, false
			}
			wages := b
			if da, ok := p.earn["da"]; ok {
				wages = add(b, da)
			}
			if reg && rulePct(wages, g).Cmp(mn) < 0 {
				return []workforce.Finding{c.nf(r, p, "", "earn.basic", money(wages), fmt.Sprintf("≥ %s%% of gross %s", num(mn), money(g)), "Basic appears unusually low vs gross with regular allowances. PF wage-base assessment risk.")}, true
			}
			return nil, true
		})
	})
	reg("rulePF060", func(c *vctx, r *Rule) {
		c.ruleEachRec(r, func(p *prepared) ([]workforce.Finding, bool) {
			pf, ok := p.ded["pf"]
			b, okB := p.earn["basic"]
			if !ok || !okB || pf.Sign() == 0 {
				return nil, false
			}
			if c.e.masters == nil {
				c.unchk(r, "no Component_Mapping_Master: PF includibility of allowances unknown")
				return nil, false
			}
			incl := zero()
			for k, v := range p.earn {
				if k == "basic" || k == "da" {
					continue
				}
				if cm := c.ruleComponent(k); cm != nil && strings.EqualFold(cm.IsRegular, "Y") && (strings.EqualFold(cm.PFIncludible, "Include") || strings.EqualFold(cm.PFIncludible, "Review")) {
					incl = add(incl, v)
				}
			}
			onBasic := applyRounding(percentOf(b, mustDec("12")), "nearest_rupee_half_up")
			if incl.Sign() > 0 && pf.Cmp(onBasic) == 0 {
				return []workforce.Finding{c.nf(r, p, "", "deduct.pf", money(pf), "PF on basic + includible regular allowances", "PF base restricted to Basic despite regular allowances.")}, true
			}
			return nil, true
		})
	})
	reg("rulePF061", func(c *vctx, r *Rule) {
		ceil := c.e.reg
		for _, code := range ruleSortedKeys(c.ruleRecsBy()) {
			ps := c.ruleRecsBy()[code]
			for i := 1; i < len(ps); i++ {
				a, b := ps[i-1], ps[i]
				pa, ok1 := a.ded["pf"]
				pb, ok2 := b.ded["pf"]
				da, db := a.v("days_payable"), b.v("days_payable")
				if !ok1 || !ok2 || da == nil || db == nil || pa.Sign() == 0 {
					continue
				}
				// a capped base legitimately stays fixed
				if cp, ok := ceil.Lookup("epf.wage_ceiling", "Central", "", b.last); ok {
					if w, ok := c.pfWages(b); ok && w.Cmp(mustDec(cp.Value)) >= 0 {
						continue
					}
				}
				var fs []workforce.Finding
				if da.Cmp(db) != 0 && pa.Cmp(pb) == 0 {
					fs = append(fs, c.nf(r, b, "", "deduct.pf", money(pb), "varies with paid days", fmt.Sprintf("PF unchanged (%s) although paid days changed from %s to %s.", money(pb), num(da), num(db))))
				}
				c.eval(r, fs)
			}
		}
	})
	reg("rulePF062", func(c *vctx, r *Rule) {
		c.ruleEachRec(r, func(p *prepared) ([]workforce.Finding, bool) {
			if p.emp == nil || strings.TrimSpace(p.emp.UAN) == "" || p.loc == nil || p.loc.Registrations["pf_code"] == "" {
				return nil, false
			}
			b, ok := p.earn["basic"]
			if !ok || b.Sign() == 0 {
				return nil, false
			}
			pf, has := p.ded["pf"]
			if !has || pf.Sign() == 0 {
				return []workforce.Finding{c.nf(r, p, "", "deduct.pf", ruleOrBlank(ruleMoneyOrBlank(pf, has)), "12% of PF base", "PF applicable but PF deduction missing for covered employees.")}, true
			}
			return nil, true
		})
	})
	reg("rulePF063", func(c *vctx, r *Rule) {
		c.ruleEachRec(r, func(p *prepared) ([]workforce.Finding, bool) {
			v, ok := p.ded["pf"]
			if !ok {
				return nil, false
			}
			if v.Sign() < 0 {
				return []workforce.Finding{c.nf(r, p, "", "deduct.pf", money(v), "≥ 0", "Negative PF deduction.")}, true
			}
			return nil, true
		})
	})
	coverage := func(id, key, reg_ string) {
		reg(id, func(c *vctx, r *Rule) {
			hc := c.ruleHeadcount()
			for _, lp := range c.ruleLocPeriods() {
				loc := c.locs[lp[0]]
				if loc == nil {
					continue
				}
				_, first, _, _ := periodBounds(lp[1])
				th, ok := c.ruleParamDec(r, key, "Central", "", first)
				if !ok {
					continue
				}
				var fs []workforce.Finding
				n := hc[lp]
				if loc.Headcount > n {
					n = loc.Headcount
				}
				if big.NewRat(int64(n), 1).Cmp(th) >= 0 && strings.TrimSpace(loc.Registrations[reg_]) == "" {
					fs = append(fs, c.ruleLocFinding(r, lp[0], lp[1], "", "loc.registrations."+reg_, "(blank)", fmt.Sprintf("%s code (%d employees ≥ %s)", strings.ToUpper(strings.Split(reg_, "_")[0]), n, num(th)), r.Title+": no establishment code recorded."))
				}
				c.eval(r, fs)
			}
		})
	}
	coverage("rulePF004", "epf.coverage_headcount", "pf_code")
	coverage("ruleESI003", "esi.coverage_headcount", "esi_code")
	noCode := func(id, key, reg_ string) {
		reg(id, func(c *vctx, r *Rule) {
			c.ruleEachRec(r, func(p *prepared) ([]workforce.Finding, bool) {
				v, ok := p.ded[key]
				if !ok || v.Sign() == 0 || p.loc == nil {
					return nil, false
				}
				if strings.TrimSpace(p.loc.Registrations[reg_]) == "" {
					return []workforce.Finding{c.nf(r, p, "", "loc.registrations."+reg_, "(blank)", "establishment code", r.Title+".")}, true
				}
				return nil, true
			})
		})
	}
	noCode("rulePF005", "pf", "pf_code")
	noCode("ruleESI004", "esi", "esi_code")
	reg("rulePF007", func(c *vctx, r *Rule) {
		c.ruleEachEmp(r, func(e *workforce.Employee) ([]workforce.Finding, bool) {
			n := strings.TrimSpace(e.Nationality)
			if n == "" {
				return nil, false
			}
			if !strings.EqualFold(n, "indian") && !strings.EqualFold(n, "india") {
				return []workforce.Finding{c.nfEmp(r, e, "info", "emp.nationality", n, "review international-worker provisions", "International worker: PF on full salary without ceiling unless a social security agreement applies (review).")}, true
			}
			return nil, true
		})
	})
	reg("rulePF008", func(c *vctx, r *Rule) {
		c.ruleEachRec(r, func(p *prepared) ([]workforce.Finding, bool) {
			if p.emp == nil || !isDate(p.emp.DOB) || !strings.EqualFold(p.emp.PensionScheme, "EPS") {
				return nil, false
			}
			lim, ok := c.ruleParamDec(r, "epf.eps_age_limit", "Central", "", p.first)
			if !ok {
				return nil, false
			}
			if age, _ := ruleAge(p.emp.DOB, p.first); big.NewRat(int64(age), 1).Cmp(lim) >= 0 {
				return []workforce.Finding{c.nf(r, p, "", "emp.pension_scheme", "EPS (age "+strconv.Itoa(age)+")", "EPS stops at "+num(lim), "EPS membership after age 58: move the employer share to EPF.")}, true
			}
			return nil, true
		})
	})
	reg("rulePF012", func(c *vctx, r *Rule) {
		c.ruleEachRec(r, func(p *prepared) ([]workforce.Finding, bool) {
			b, ok := p.earn["basic"]
			g := p.v("gross")
			if !ok || g == nil {
				return nil, false
			}
			w := b
			if da, ok := p.earn["da"]; ok {
				w = add(b, da)
			}
			if w.Cmp(g) > 0 {
				return []workforce.Finding{c.nf(r, p, "", "earn.basic+da", money(w), "≤ "+money(g), "PF wages exceed gross wages.")}, true
			}
			return nil, true
		})
	})

	// ---------- ESI ----------
	reg("ruleESI064", func(c *vctx, r *Rule) {
		c.ruleEachRec(r, func(p *prepared) ([]workforce.Finding, bool) {
			v, ok := p.ded["esi"]
			if !ok || v.Sign() == 0 {
				return nil, false
			}
			if p.v("gross") == nil {
				return []workforce.Finding{c.nf(r, p, "", "gross", "(blank)", "ESI wage base", "ESI base missing.")}, true
			}
			return nil, true
		})
	})
	reg("ruleESI067", func(c *vctx, r *Rule) {
		c.ruleEachRec(r, func(p *prepared) ([]workforce.Finding, bool) {
			er, ok := ruleDec(p.r.Employer["esi"])
			g := p.v("gross")
			if !ok || g == nil {
				return nil, false
			}
			rate, ok := c.e.reg.Lookup("esi.employer_rate", "Central", "", p.first)
			if !ok {
				return nil, false
			}
			c.useP(r, rate)
			exp := applyRounding(percentOf(g, mustDec(rate.Value)), rate.Rounding)
			if absRat(sub(exp, er)).Cmp(mustDec("1")) > 0 {
				return []workforce.Finding{c.nf(r, p, "", "employer.esi", money(er), money(exp), "Employer ESI mismatch: not 3.25% of gross.")}, true
			}
			return nil, true
		})
	})
	esiPeriod := func(c *vctx, period string) string { // contribution-period id
		m, _ := strconv.Atoi(period[5:7])
		y, _ := strconv.Atoi(period[:4])
		switch {
		case m >= 4 && m <= 9:
			return fmt.Sprintf("%d-A", y)
		case m >= 10:
			return fmt.Sprintf("%d-B", y)
		}
		return fmt.Sprintf("%d-B", y-1)
	}
	esiWages := func(p *prepared) *big.Rat {
		g := p.v("gross")
		if g == nil {
			return nil
		}
		w := new(big.Rat).Set(g)
		for _, k := range ESIExcludedEarnings {
			if v, ok := p.earn[k]; ok {
				w = sub(w, v)
			}
		}
		return w
	}
	reg("ruleESI005", func(c *vctx, r *Rule) {
		for _, code := range ruleSortedKeys(c.ruleRecsBy()) {
			covered := map[string]bool{}
			for _, p := range c.ruleRecsBy()[code] {
				cp := esiPeriod(c, p.r.Period)
				v, has := p.ded["esi"]
				ceil, ok := c.e.reg.Lookup("esi.wage_ceiling", "Central", "", p.first)
				w := esiWages(p)
				if covered[cp] && ok && w != nil && w.Cmp(mustDec(ceil.Value)) > 0 {
					var fs []workforce.Finding
					if !has || v.Sign() == 0 {
						fs = append(fs, c.nf(r, p, "", "deduct.esi", ruleMoneyOrBlank(v, has), "0.75% of gross until the contribution period ends", "ESI stopped mid contribution period: coverage continues to the end of the period."))
					}
					c.eval(r, fs)
				}
				if has && v.Sign() > 0 {
					covered[cp] = true
				}
			}
		}
	})
	reg("ruleESI069", func(c *vctx, r *Rule) {
		for _, code := range ruleSortedKeys(c.ruleRecsBy()) {
			covered := map[string]bool{}
			for _, p := range c.ruleRecsBy()[code] {
				cp := esiPeriod(c, p.r.Period)
				v, has := p.ded["esi"]
				ceil, ok := c.e.reg.Lookup("esi.wage_ceiling", "Central", "", p.first)
				w := esiWages(p)
				if ok && has && v.Sign() > 0 && w != nil && w.Cmp(mustDec(ceil.Value)) > 0 {
					var fs []workforce.Finding
					if !covered[cp] {
						fs = append(fs, c.nf(r, p, "", "deduct.esi", money(v), "covered earlier in the contribution period", "ESI deducted above ceiling; review continuation rules for the contribution period (no earlier covered month in scope)."))
					}
					c.eval(r, fs)
				}
				if has && v.Sign() > 0 && w != nil && ok && w.Cmp(mustDec(ceil.Value)) <= 0 {
					covered[cp] = true
				}
			}
		}
	})
	reg("ruleESI006", func(c *vctx, r *Rule) {
		c.ruleEachRec(r, func(p *prepared) ([]workforce.Finding, bool) {
			v, ok := p.ded["esi"]
			g, dp := p.v("gross"), p.v("days_payable")
			if !ok || v.Sign() == 0 || g == nil || dp == nil || dp.Sign() == 0 {
				return nil, false
			}
			ex, ok := c.e.reg.Lookup("esi.employee_exempt_avg_daily_wage", "Central", "", p.first)
			if !ok {
				return nil, false
			}
			c.useP(r, ex)
			if avg := quo(g, dp); avg.Cmp(mustDec(ex.Value)) <= 0 {
				return []workforce.Finding{c.nf(r, p, "", "deduct.esi", money(v), "0.00 (average daily wage "+money(avg)+" ≤ "+ex.Value+")", "Low-wage employee: no employee ESI share is payable.")}, true
			}
			return nil, true
		})
	})
	reg("ruleESI070", func(c *vctx, r *Rule) {
		c.ruleEachRec(r, func(p *prepared) ([]workforce.Finding, bool) {
			v, ok := p.ded["esi"]
			if !ok || v.Sign() == 0 {
				return nil, false
			}
			if c.e.masters == nil || len(c.e.masters.ComponentMapping) == 0 {
				c.unchk(r, "no Component_Mapping_Master: ESI includibility of heads unknown")
				return nil, false
			}
			base := zero()
			for k, x := range p.earn {
				cm := c.ruleComponent(k)
				if cm == nil {
					c.unchk(r, "some salary heads are not in the Component_Mapping_Master")
					return nil, false
				}
				if strings.EqualFold(cm.ESIIncludible, "Include") {
					base = add(base, x)
				}
			}
			rate, _ := c.e.reg.Lookup("esi.employee_rate", "Central", "", p.first)
			exp := applyRounding(percentOf(base, mustDec(rate.Value)), rate.Rounding)
			if absRat(sub(exp, v)).Cmp(mustDec("1")) > 0 {
				return []workforce.Finding{c.nf(r, p, "", "deduct.esi", money(v), money(exp)+" (0.75% of includible heads "+money(base)+")", "ESI base appears inconsistent with component mapping.")}, true
			}
			return nil, true
		})
	})

	// ---------- PT ----------
	reg("rulePROF071", func(c *vctx, r *Rule) {
		c.ruleEachRec(r, func(p *prepared) ([]workforce.Finding, bool) {
			v, ok := p.ded["pt"]
			if !ok || v.Sign() == 0 {
				return nil, false
			}
			if p.loc == nil || strings.TrimSpace(p.loc.State) == "" {
				return []workforce.Finding{c.nf(r, p, "", "loc.state", "(blank)", "work state", "PT state missing.")}, true
			}
			return nil, true
		})
	})
	reg("rulePROF073", func(c *vctx, r *Rule) {
		c.ruleEachRec(r, func(p *prepared) ([]workforce.Finding, bool) {
			v, ok := p.ded["pt"]
			if !ok {
				return nil, false
			}
			if v.Sign() < 0 {
				return []workforce.Finding{c.nf(r, p, "", "deduct.pt", money(v), "≥ 0", "Negative PT deduction.")}, true
			}
			return nil, true
		})
	})
	reg("rulePT002", func(c *vctx, r *Rule) {
		c.ruleEachRec(r, func(p *prepared) ([]workforce.Finding, bool) {
			v, ok := p.ded["pt"]
			if !ok || v.Sign() == 0 || p.loc == nil {
				return nil, false
			}
			lev, ok := c.ruleParamDec(r, "pt.levied", p.loc.State, "", p.first)
			if !ok {
				c.unchk(r, "PT levy status not loaded for "+p.loc.State)
				return nil, false
			}
			if lev.Sign() == 0 {
				return []workforce.Finding{c.nf(r, p, "", "deduct.pt", money(v), "0.00", p.loc.State+" does not levy professional tax.")}, true
			}
			return nil, true
		})
	})
	reg("rulePT003", func(c *vctx, r *Rule) {
		mx, ok := c.ruleParamDec(r, "pt.annual_max", "Central", "", "9999-12-31")
		if !ok {
			return
		}
		type key struct{ emp, fy string }
		sum := map[key]*big.Rat{}
		last := map[key]*prepared{}
		for _, p := range c.recs {
			v, ok := p.ded["pt"]
			if !ok || !p.okPer {
				continue
			}
			y, _ := strconv.Atoi(p.r.Period[:4])
			if p.r.Period[5:7] < "04" {
				y--
			}
			k := key{p.r.EmployeeCode, fmt.Sprintf("%d-%02d", y, (y+1)%100)}
			if sum[k] == nil {
				sum[k] = zero()
			}
			sum[k] = add(sum[k], v)
			if last[k] == nil || p.r.Period > last[k].r.Period {
				last[k] = p
			}
		}
		var ks []key
		for k := range sum {
			ks = append(ks, k)
		}
		for i := 1; i < len(ks); i++ {
			for j := i; j > 0 && (ks[j].emp+ks[j].fy) < (ks[j-1].emp+ks[j-1].fy); j-- {
				ks[j], ks[j-1] = ks[j-1], ks[j]
			}
		}
		for _, k := range ks {
			var fs []workforce.Finding
			if sum[k].Cmp(mx) > 0 {
				fs = append(fs, c.nf(r, last[k], "", "deduct.pt", money(sum[k])+" in FY "+k.fy, "≤ "+money(mx), "Professional tax above ₹2,500 in a financial year."))
			}
			c.eval(r, fs)
		}
	})

	// ---------- LWF ----------
	reg("ruleLABO074", func(c *vctx, r *Rule) {
		c.ruleEachRec(r, func(p *prepared) ([]workforce.Finding, bool) {
			v, ok := p.ded["lwf"]
			if !ok || v.Sign() == 0 || p.loc == nil {
				return nil, false
			}
			cur, _ := ruleLWFFor(p.loc.State)
			if cur == nil || !cur.Applicable {
				return []workforce.Finding{c.nf(r, p, "", "deduct.lwf", money(v), "LWF configured for "+p.loc.State, "LWF config missing: LWF deducted but the state has no LWF in the owner's LWF master.")}, true
			}
			return nil, true
		})
	})
	reg("ruleLABO075", func(c *vctx, r *Rule) {
		c.ruleEachRec(r, func(p *prepared) ([]workforce.Finding, bool) {
			v, ok := p.ded["lwf"]
			if !ok || v.Sign() == 0 || p.loc == nil {
				return nil, false
			}
			cur, _ := ruleLWFFor(p.loc.State)
			if cur == nil || !cur.Applicable || len(cur.DeductionMonths) == 0 {
				return nil, false
			}
			m, _ := strconv.Atoi(p.r.Period[5:7])
			for _, x := range cur.DeductionMonths {
				if x == m {
					return nil, true
				}
			}
			f := c.nf(r, p, "", "deduct.lwf", money(v), "deducted in "+cur.WhenToDeduct, "LWF timing appears inconsistent with periodicity.")
			f.Rule = cur.Provenance
			return []workforce.Finding{f}, true
		})
	})
	reg("ruleLWF003", func(c *vctx, r *Rule) {
		c.ruleEachRec(r, func(p *prepared) ([]workforce.Finding, bool) {
			er, ok := ruleDec(p.r.Employer["lwf"])
			if !ok || p.loc == nil {
				return nil, false
			}
			cur, old := ruleLWFFor(p.loc.State)
			if cur == nil || !cur.Applicable || cur.Employer == nil {
				c.unchk(r, "no owner LWF rate for "+p.loc.State)
				return nil, false
			}
			exp := new(big.Rat).SetFloat64(*cur.Employer)
			if er.Cmp(exp) == 0 || er.Sign() == 0 {
				return nil, true
			}
			msg := "Employer LWF differs from the owner's LWF master."
			if old != nil && old.Employer != nil && new(big.Rat).SetFloat64(*old.Employer).Cmp(er) == 0 {
				msg += fmt.Sprintf(" It matches the earlier matrix (%v): sources conflict.", *old.Employer)
			}
			f := c.nf(r, p, "", "employer.lwf", money(er), money(exp), msg)
			f.Rule = cur.Provenance
			return []workforce.Finding{f}, true
		})
	})

	// ---------- minimum wages ----------
	reg("ruleMINI077", func(c *vctx, r *Rule) {
		c.ruleEachEmp(r, func(e *workforce.Employee) ([]workforce.Finding, bool) {
			if e.SkillCategory != "" {
				return nil, true
			}
			for _, p := range c.recs {
				if p.emp == e && p.loc != nil && c.mwSkill(p) != "" {
					return nil, true
				}
			}
			return []workforce.Finding{c.nfEmp(r, e, "", "emp.skill_category", "(blank)", "MW skill category or a Designation_to_MW_Map entry for "+ruleOrBlank(e.Designation), "MW category unmapped.")}, true
		})
	})
	reg("ruleMINI078", func(c *vctx, r *Rule) {
		for _, id := range ruleSortedKeys(c.locs) {
			l := c.locs[id]
			zoned := false
			for _, e := range ruleMWByST[ruleStateKey(l.State)] {
				if e.Zone != "" {
					zoned = true
					break
				}
			}
			if !zoned {
				continue
			}
			var fs []workforce.Finding
			if strings.TrimSpace(l.MWZone) == "" {
				f := c.nf(r, nil, "", "loc.mw_zone", "(blank)", "the "+l.State+" minimum-wage zone", "MW zone missing.")
				f.LocationID = id
				fs = append(fs, f)
			}
			c.eval(r, fs)
		}
	})
	// The state each zone rule binds to is its catalogue applies_when.state_scope.
	zoneRule := func(id string) {
		reg(id, func(c *vctx, r *Rule) {
			for _, lid := range ruleSortedKeys(c.locs) {
				l := c.locs[lid]
				if !ruleInStateScope(r, l.State) {
					continue
				}
				var fs []workforce.Finding
				if strings.TrimSpace(l.MWZone) == "" {
					f := c.nf(r, nil, "", "loc.mw_zone", "(blank)", "Zone I/II/III", r.Title+".")
					f.LocationID = lid
					fs = append(fs, f)
				}
				c.eval(r, fs)
			}
		})
	}
	zoneRule("ruleSTAT103")
	zoneRule("ruleSTAT104")
	reg("ruleMINI080", func(c *vctx, r *Rule) {
		mx, ok := c.ruleParamDec(r, "risk.mw_unmapped_share_max", "Central", "", "9999-12-31")
		if !ok {
			return
		}
		emps := c.ruleScopeEmps()
		if len(emps) == 0 {
			return
		}
		un := 0
		for _, e := range emps {
			if e.SkillCategory == "" {
				mapped := false
				for _, p := range c.recs {
					if p.emp == e && p.loc != nil && c.mwSkill(p) != "" {
						mapped = true
						break
					}
				}
				if !mapped {
					un++
				}
			}
		}
		var fs []workforce.Finding
		if share := rulePct(big.NewRat(int64(un), 1), big.NewRat(int64(len(emps)), 1)); share.Cmp(mx) > 0 {
			fs = append(fs, c.nf(r, nil, "", "emp.skill_category", fmt.Sprintf("%d of %d unmapped", un, len(emps)), "≤ "+num(mx)+"%", "High count of unmapped designations; MW validation coverage weak."))
		}
		c.eval(r, fs)
	})
	reg("ruleMINI081", func(c *vctx, r *Rule) {
		type k struct{ st, per string }
		done := map[k]bool{}
		for _, p := range c.recs {
			if p.loc == nil || !p.okPer || done[k{p.loc.State, p.r.Period}] {
				continue
			}
			done[k{p.loc.State, p.r.Period}] = true
			_, okOwner := c.mwLookup(p.loc.State, "", "", "", "", p.first)
			okParam := c.e.reg.HasKey("min_wage.monthly", p.loc.State)
			okOrg := false
			if m := c.e.masters; m != nil {
				for _, x := range m.MWRates {
					if ruleStateKey(x.State) == ruleStateKey(p.loc.State) && x.EffectiveFrom <= p.first && (x.EffectiveTo == "" || x.EffectiveTo >= p.first) {
						okOrg = true
					}
				}
			}
			var fs []workforce.Finding
			if !okOwner && !okParam && !okOrg {
				f := c.nf(r, nil, "", "min_wage", "(none)", "an MW rate in force on "+p.first, "No minimum-wage rate on file for "+p.loc.State+" in force on "+p.first+": MW rate master missing effective rate for this month.")
				f.LocationID, f.Period = p.r.LocationID, p.r.Period
				fs = append(fs, f)
			}
			c.eval(r, fs)
		}
	})
	reg("ruleMW002", func(c *vctx, r *Rule) {
		div, _ := c.e.reg.Lookup("min_wage.daily_divisor", "Central", "", "9999-12-31")
		c.ruleEachRec(r, func(p *prepared) ([]workforce.Finding, bool) {
			if p.r.RateBasis != "piece" || p.loc == nil {
				return nil, false
			}
			g, dw := p.v("gross"), p.v("days_worked")
			if g == nil || dw == nil || dw.Sign() == 0 {
				return nil, false
			}
			fl, ok := c.mwFloor(p)
			if !ok {
				c.unchk(r, fl.reason)
				return nil, false
			}
			c.useP(r, div)
			daily := quo(fl.monthly, mustDec(div.Value))
			if per := quo(g, dw); per.Cmp(roundHalfUp(daily, 2)) < 0 {
				f := c.nf(r, p, "", "gross/days_worked", money(per), "≥ "+money(daily), "Piece-rated earnings per day below the daily minimum.")
				f.Rule = fl.prov
				return []workforce.Finding{f}, true
			}
			return nil, true
		})
	})
	reg("ruleMW003", func(c *vctx, r *Rule) {
		c.ruleEachRec(r, func(p *prepared) ([]workforce.Finding, bool) {
			if p.loc == nil || len(ruleMWByST[ruleStateKey(p.loc.State)]) == 0 {
				return nil, false
			}
			skill := c.mwSkill(p)
			var dates []string
			seen := map[string]bool{}
			for _, e := range ruleMWByST[ruleStateKey(p.loc.State)] {
				if e.EffectiveFrom > p.first && e.EffectiveFrom <= p.last && (skill == "" || e.SkillCategory == "" || e.SkillCategory == skill) && !seen[e.EffectiveFrom] {
					seen[e.EffectiveFrom] = true
					dates = append(dates, e.EffectiveFrom)
				}
			}
			if len(dates) > 0 {
				ruleSortStrings(dates)
				return []workforce.Finding{c.nf(r, p, "", "min_wage", "revision effective "+strings.Join(dates, ", "), "new rate from the revision date", "Minimum wage revised during the wage month ("+p.loc.State+"): apply the new rate from its effective date.")}, true
			}
			return nil, true
		})
	})
}

// pfEmployer evaluates employer-side PF rules on records with a PF base.
func (c *vctx) pfEmployer(r *Rule, fn func(p *prepared, base *big.Rat) ([]workforce.Finding, bool)) {
	c.ruleEachRec(r, func(p *prepared) ([]workforce.Finding, bool) {
		if len(p.r.Employer) == 0 {
			return nil, false
		}
		w, ok := c.pfWages(p)
		if !ok {
			return nil, false
		}
		cp, ok := c.e.reg.Lookup("epf.wage_ceiling", "Central", "", p.last)
		if !ok {
			return nil, false
		}
		c.useP(r, cp)
		return fn(p, minRat(w, mustDec(cp.Value)))
	})
}

// lwfChecks is the legacy PREM_LWF check (owner LABO-076): employee LWF in a
// contribution month equals the owner LWF master amount for the state.
func (c *vctx) lwfChecks() {
	r := ruleByID["LABO-076"]
	for _, p := range c.recs {
		if !p.okPer || p.loc == nil {
			continue
		}
		cur, old := ruleLWFFor(p.loc.State)
		if cur == nil {
			c.skipC("PREM_LWF", "labour welfare fund: no LWF entry for state "+p.loc.State+" in the owner's LWF master")
			continue
		}
		if !cur.Applicable {
			v, ok := p.ded["lwf"]
			if ok && v.Sign() > 0 {
				continue // LABO-074 reports it
			}
			c.done("PREM_LWF", nil)
			continue
		}
		if cur.Employee == nil || len(cur.DeductionMonths) == 0 {
			c.skipC("PREM_LWF", "labour welfare fund: amount or deduction months not given for "+p.loc.State)
			continue
		}
		m, _ := strconv.Atoi(p.r.Period[5:7])
		due := false
		for _, x := range cur.DeductionMonths {
			if x == m {
				due = true
			}
		}
		if !due {
			continue
		}
		exp := new(big.Rat).SetFloat64(*cur.Employee)
		have, ok := p.ded["lwf"]
		var fs []workforce.Finding
		switch {
		case !ok || have.Sign() == 0:
			f := newFinding("PREM_LWF", p, "warning", "deduct.lwf", ruleMoneyOrBlank(have, ok), money(exp), fmt.Sprintf("LWF contribution month for %s but no employee LWF deducted (coverage depends on headcount and wage limits: %s).", p.loc.State, cur.Applicability))
			f.Rule = cur.Provenance
			fs = append(fs, f)
		case have.Cmp(exp) != 0:
			msg := fmt.Sprintf("LWF amount mismatch with slab: %s deducted, the owner's LWF master gives %s for %s.", money(have), money(exp), p.loc.State)
			if old != nil && old.Employee != nil && new(big.Rat).SetFloat64(*old.Employee).Cmp(have) == 0 {
				msg += fmt.Sprintf(" The earlier owner matrix gives %v: the sources conflict (both kept).", *old.Employee)
			}
			f := newFinding("PREM_LWF", p, "warning", "deduct.lwf", money(have), money(exp), msg)
			f.Rule = cur.Provenance
			fs = append(fs, f)
		}
		_ = r
		c.done("PREM_LWF", fs)
	}
}

var ruleDateInText = regexp.MustCompile(`\d{4}-\d{2}-\d{2}`)

func ruleOrBlank(s string) string {
	if strings.TrimSpace(s) == "" {
		return "(blank)"
	}
	return s
}

func ruleMoneyOrBlank(v *big.Rat, ok bool) string {
	if !ok || v == nil {
		return "(blank)"
	}
	return money(v)
}
