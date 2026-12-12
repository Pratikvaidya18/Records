// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package compliance

import (
	"fmt"
	"math/big"
	"strings"

	"interim-registers/workforce"
)

// Minimum wages rules (Minimum Wages Act / Code on Wages).
// Split out of rules_impl_statutory.go (Layer 2 Phase 1); registration
// order is irrelevant because ruleImpls is a map keyed by rule name.
func init() {
	reg := ruleRegister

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
		mx, ok := c.ruleParamDec(r, "risk.mw_unmapped_share_max", "Central", "", latestParam)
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
		c.ruleEachRec(r, func(p *prepared) ([]workforce.Finding, bool) {
			if p.r.RateBasis != "piece" || p.loc == nil {
				return nil, false
			}
			div, _ := c.e.reg.Lookup("min_wage.daily_divisor", "Central", "", rateDate(p))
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
