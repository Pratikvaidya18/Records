// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package compliance

import (
	"fmt"
	"math/big"
	"strconv"
	"strings"

	"interim-registers/workforce"
)

// Payment of wages and deductions/fines rules (Payment of Wages Act / Code on Wages).
// Split out of rules_impl_statutory.go (Layer 2 Phase 1); registration
// order is irrelevant because ruleImpls is a map keyed by rule name.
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
		mn, ok := c.ruleParamDec(r, "risk.cash_headcount_min", "Central", "", latestParam)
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
}
