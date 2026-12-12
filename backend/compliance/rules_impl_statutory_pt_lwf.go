// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package compliance

import (
	"fmt"
	"math/big"
	"strconv"
	"strings"

	"interim-registers/workforce"
)

// Professional tax and labour welfare fund rules.
// Split out of rules_impl_statutory.go (Layer 2 Phase 1); registration
// order is irrelevant because ruleImpls is a map keyed by rule name.
func init() {
	reg := ruleRegister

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
		mx, ok := c.ruleParamDec(r, "pt.annual_max", "Central", "", latestParam)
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
}
