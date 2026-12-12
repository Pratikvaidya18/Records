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
