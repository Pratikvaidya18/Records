// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package compliance

import (
	"fmt"
	"math/big"
	"strconv"
	"strings"

	"interim-registers/workforce"
)

// Provident fund (EPF) and ESI social-security rules.
// Split out of rules_impl_statutory.go (Layer 2 Phase 1); registration
// order is irrelevant because ruleImpls is a map keyed by rule name.
func init() {
	reg := ruleRegister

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
			rate, _ := c.e.reg.Lookup("epf.employer_rate", "Central", "", rateDate(p))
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
			rate, _ := c.e.reg.Lookup("epf.eps_rate", "Central", "", rateDate(p))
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
		mn, ok := c.ruleParamDec(r, "risk.basic_gross_min_pct", "Central", "", latestParam)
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
}
