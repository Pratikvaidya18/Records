// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package compliance

import (
	"fmt"
	"math/big"
	"strings"

	"interim-registers/workforce"
)

type mwFloorResult struct {
	monthly *big.Rat
	label   string
	prefix  string
	note    string
	prov    workforce.Provenance
	param   *Param
	reason  string // when not found
	source  string // org_master | owner_table | params_v1
}

// mwSkill returns the employee's minimum-wage skill category: the employee
// master value, else the organisation's Designation_to_MW_Map.
func (c *vctx) mwSkill(p *prepared) string {
	if p.emp == nil {
		return ""
	}
	if p.emp.SkillCategory != "" {
		return p.emp.SkillCategory
	}
	if m := c.e.masters; m != nil && p.loc != nil {
		for _, d := range m.DesignationMW {
			if strings.EqualFold(strings.TrimSpace(d.CompanyDesignation), strings.TrimSpace(p.emp.Designation)) && ruleStateKey(d.State) == ruleStateKey(p.loc.State) &&
				(d.Zone == "" || ruleZoneKey(d.Zone) == ruleZoneKey(p.loc.MWZone)) {
				return normSkill(d.MWSkillCategory)
			}
		}
	}
	return ""
}

func normSkill(s string) string {
	l := strings.ToLower(s)
	switch {
	case strings.Contains(l, "highly"):
		return "highly_skilled"
	case strings.Contains(l, "semi"):
		return "semi_skilled"
	case strings.Contains(l, "unskilled") || strings.Contains(l, "un-skilled"):
		return "unskilled"
	case strings.Contains(l, "skilled"):
		return "skilled"
	}
	return strings.ToLower(strings.TrimSpace(s))
}

// mwFloor finds the monthly minimum wage for a record. Precedence: the
// organisation's MW_Rate_Master, the owner's minimum-wage tables, the
// research/SAMPLE table in params.v1.json. When the research table also has
// a rate that differs, the message says so (both are shown, none is hidden).
func (c *vctx) mwFloor(p *prepared) (mwFloorResult, bool) {
	// 0. appropriate government (workstream P): central-sphere employees use
	// the Central Government rates only.
	if p.emp != nil {
		if em := ResolveEmployeeMW(*p.emp, *p.loc, p.first, nil); em.Government == "central" {
			return c.centralFloor(p, em)
		}
	}
	state := p.loc.State
	skill := c.mwSkill(p)
	desig := ""
	if p.emp != nil {
		desig = p.emp.Designation
	}
	// 1. organisation master
	if m := c.e.masters; m != nil {
		var best *workforce.MWRate
		for i := range m.MWRates {
			r := &m.MWRates[i]
			if ruleStateKey(r.State) != ruleStateKey(state) || normSkill(r.SkillCategory) != skill || skill == "" {
				continue
			}
			if r.Zone != "" && p.loc.MWZone != "" && ruleZoneKey(r.Zone) != ruleZoneKey(p.loc.MWZone) {
				continue
			}
			if r.EffectiveFrom == "" || r.EffectiveFrom > p.first || (r.EffectiveTo != "" && r.EffectiveTo < p.first) {
				continue
			}
			if best == nil || r.EffectiveFrom > best.EffectiveFrom {
				best = r
			}
		}
		if best != nil {
			if v, ok, err := parseDec(best.MWRateMonthly); err == nil && ok {
				return mwFloorResult{monthly: v, label: skill, source: "org_master", note: "organisation MW_Rate_Master " + best.SourceRef,
					prov: workforce.Provenance{Source: "Organisation MW_Rate_Master: " + best.SourceRef, Status: "owner_supplied_unverified"}}, true
			}
		}
	}
	// 2. owner tables
	sched := ""
	if ruleHasType(p.loc, "shop", "commercial") {
		sched = ruleSchedShops
	}
	// 2a. notified rates that prevail over owner rows for the same cycle (owner ruling D-022, freshness.go)
	if r, ok := c.researchMWPrevailing(state, p.loc.MWZone, skill, sched, p.first); ok {
		return r, true
	}
	if fl, ok := c.mwLookup(state, p.loc.MWZone, skill, desig, sched, p.first); ok {
		note := "owner table " + strings.Join(fl.entries, ",")
		if fl.note != "" {
			note += "; " + fl.note
		}
		if pv, ok := c.e.reg.Lookup("min_wage.monthly", state, skill, p.first); ok && skill != "" && mustDec(pv.Value).Cmp(fl.monthly) != 0 {
			note += fmt.Sprintf("; the research table in params.v1.json gives %s (%s) — both kept, the owner rate is applied", pv.Value, pv.Provenance.Status)
		}
		lbl := skill
		if lbl == "" {
			lbl = "the employee's category"
		}
		return mwFloorResult{monthly: fl.monthly, label: lbl, source: "owner_table", note: note, prov: fl.source}, true
	}
	// 2b. researched rows, only for dates no owner row covers (freshness.go)
	if r, ok := c.researchMW(state, p.loc.MWZone, skill, sched, p.first); ok {
		return r, true
	}
	// 3. research / SAMPLE table
	reg := c.e.reg
	switch {
	case !reg.HasKey("min_wage.monthly", state):
		return mwFloorResult{reason: "minimum wage: no rate on file for " + state + " (no organisation MW_Rate_Master row, owner table or sourced table)"}, false
	case skill == "":
		return mwFloorResult{reason: "minimum wage: skill category not supplied for some employees"}, false
	}
	mw, ok := reg.Lookup("min_wage.monthly", state, skill, p.first)
	if !ok {
		return mwFloorResult{reason: fmt.Sprintf("minimum wage: no table entry for %s/%s in force on %s", state, skill, p.first)}, false
	}
	if !appliesTo(mw, p.loc) {
		return mwFloorResult{reason: fmt.Sprintf("minimum wage: the sourced %s rate covers %s establishments only; no rate for the other establishment types at %s", state, strings.Join(mw.AppliesTo, "/"), p.loc.Name)}, false
	}
	r := mwFloorResult{monthly: mustDec(mw.Value), label: skill, source: "params_v1", note: mw.Provenance.Note, prov: mw.Provenance, param: &mw}
	if strings.Contains(mw.Provenance.Note, "SAMPLE") {
		r.prefix = "[SAMPLE TABLE – not a notified rate] "
	}
	return r, true
}

type ruleMWMemo struct {
	fl ruleMWFloor
	ok bool
}

// mwLookup memoises ruleMWLookup within one run: many employees share a
// state, zone, category and period, and the owner tables hold thousands of rows.
func (c *vctx) mwLookup(state, zone, skill, desig, sched, date string) (ruleMWFloor, bool) {
	k := strings.Join([]string{state, zone, skill, strings.ToLower(desig), sched, date}, "|")
	if c.mwMemo == nil {
		c.mwMemo = map[string]ruleMWMemo{}
	}
	if m, ok := c.mwMemo[k]; ok {
		return m.fl, m.ok
	}
	fl, ok := ruleMWLookup(state, zone, skill, desig, sched, date)
	c.mwMemo[k] = ruleMWMemo{fl, ok}
	return fl, ok
}
