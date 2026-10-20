// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package compliance

import (
	"fmt"
	"strconv"
	"strings"

	"interim-registers/workforce"
)

// Wage-coverage rules added for the owner's wage validation list:
// MW-004 (minimum-wage / VDA revision on file) and NFH-001 (national and
// festival holidays paid).

func init() {
	reg := ruleRegister

	// MW-004: the minimum-wage floor is only as current as the table behind
	// it. ruleMWLookup uses the latest notification on or before the period,
	// however old, so a missing VDA revision would silently keep an outdated
	// floor. One evaluation per location and period.
	reg("ruleMW004", func(c *vctx, r *Rule) {
		cycle, ok := c.ruleParamDec(r, "min_wage.vda_cycle_months", "Central", "", "9999-12-31")
		if !ok {
			return
		}
		months := ruleRatInt(cycle)
		seen := map[[2]string]bool{}
		c.ruleEachRec(r, func(p *prepared) ([]workforce.Finding, bool) {
			if p.loc == nil {
				return nil, false
			}
			k := [2]string{p.r.LocationID, p.r.Period}
			if seen[k] {
				return nil, false
			}
			seen[k] = true
			latest, src := c.mwLatestRevision(p.loc.State, p.first)
			if latest == "" {
				c.unchk(r, "minimum wage: no rate on file for "+p.loc.State)
				return nil, false
			}
			stale := ruleAddMonths(p.first, -months)
			if latest >= stale {
				return nil, true
			}
			f := c.nf(r, p, "", "min_wage.effective_from", latest+" ("+src+")", "a revision effective on or after "+stale,
				fmt.Sprintf("The latest %s minimum-wage revision on file is effective %s, more than %d months before %s. Variable dearness allowance is revised every %d months in most states: load the current notification (MW_Rate_Master) before relying on the minimum-wage check.",
					p.loc.State, latest, months, p.r.Period, months))
			f.Employee = ""
			return []workforce.Finding{f}, true
		})
	})

	// NFH-001: a notified national or festival holiday inside the wage
	// period is a paid holiday. Marking it absent (A) means the holiday wage
	// was deducted; work on it is ATT-014's concern.
	reg("ruleNFH001", func(c *vctx, r *Rule) {
		c.ruleEachRec(r, func(p *prepared) ([]workforce.Finding, bool) {
			if p.loc == nil || !hasAttendance(p.r.Attendance) {
				return nil, false
			}
			n := ruleNFHFor(p.loc.State)
			if n == nil || len(n.FixedDates) == 0 {
				c.unchk(r, "no national/festival holiday list in the owner's NFH matrix for "+p.loc.State)
				return nil, false
			}
			var fs []workforce.Finding
			hit := false
			for _, md := range n.FixedDates {
				day, ok := nfhDay(md, p.r.Period)
				if !ok || day > len(p.r.Attendance) || !c.nfhEmployed(p, day) {
					continue
				}
				hit = true
				if strings.ToUpper(strings.TrimSpace(p.r.Attendance[day-1])) == "A" {
					f := c.nf(r, p, "", fmt.Sprintf("att.day:%d", day), "A", "H (paid holiday)",
						"National/festival holiday "+p.r.Period+"-"+md[3:]+" marked absent: it is a paid holiday under "+n.Act+", so the day's wages must not be deducted.")
					f.Rule = n.Provenance
					fs = append(fs, f)
				}
			}
			return fs, hit
		})
	})
}

// nfhDay returns the day of month of a fixed holiday "MM-DD" when it falls
// in period (YYYY-MM). ATT-014 and NFH-001 both read the NFH matrix through
// it, so they agree on which days are holidays.
func nfhDay(md, period string) (int, bool) {
	if len(md) != 5 || md[2] != '-' || len(period) < 7 || md[:2] != period[5:7] {
		return 0, false
	}
	d, err := strconv.Atoi(md[3:])
	if err != nil || d < 1 || d > 31 {
		return 0, false
	}
	return d, true
}

// nfhEmployed reports whether the employee was in service on day d of the period.
func (c *vctx) nfhEmployed(p *prepared, d int) bool {
	date := fmt.Sprintf("%s-%02d", p.r.Period, d)
	if p.emp == nil {
		return true
	}
	if isDate(p.emp.DOJ) && date < p.emp.DOJ {
		return false
	}
	return !isDate(p.emp.DOL) || date <= p.emp.DOL
}

// mwLatestRevision returns the effective date of the latest minimum-wage
// revision on file for a state on or before date: the organisation's
// MW_Rate_Master first, then the owner's tables.
func (c *vctx) mwLatestRevision(state, date string) (string, string) {
	latest, src := "", ""
	if m := c.e.masters; m != nil {
		for _, r := range m.MWRates {
			if ruleStateKey(r.State) == ruleStateKey(state) && r.EffectiveFrom != "" && r.EffectiveFrom <= date && r.EffectiveFrom > latest {
				latest, src = r.EffectiveFrom, "organisation MW_Rate_Master"
			}
		}
	}
	for _, e := range ruleMWByST[ruleStateKey(state)] {
		if e.EffectiveFrom != "" && e.EffectiveFrom <= date && e.EffectiveFrom > latest {
			latest, src = e.EffectiveFrom, "owner table "+e.ID
		}
	}
	return latest, src
}
