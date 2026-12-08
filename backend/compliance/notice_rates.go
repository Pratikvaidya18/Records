// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package compliance

import (
	"fmt"
	"strconv"
	"strings"
)

// NoticeWageRates gives the minimum-wage rate table for a location's notices
// (Code on Wages s.50(2) display) from the owner minimum-wage table, one row
// per skill category, when the table settles one rate per category for the
// state, zone and (for shops) the shops-and-commercial schedule on date. When
// it does not (zone not mapped, several scheduled employments with different
// rates), it returns no rows and the reason, so the table is never filled
// with a guessed rate.
func NoticeWageRates(state, zone string, shops bool, date string) (rows []map[string]string, ref, reason string) {
	sched := ""
	if shops {
		sched = ruleSchedShops
	}
	byID := map[string]*RuleMWEntry{}
	for _, e := range ruleMWByST[ruleStateKey(state)] {
		byID[e.ID] = e
	}
	var ids []string
	for _, skill := range []string{"unskilled", "semi_skilled", "skilled", "highly_skilled"} {
		fl, ok := ruleMWLookup(state, zone, skill, "", sched, date)
		if !ok {
			continue
		}
		e := byID[firstOr(fl.entries, "")]
		if e == nil || e.SkillCategory != skill {
			continue // no row for this category: the lookup fell back to all categories
		}
		if !fl.exact {
			return nil, "", fmt.Sprintf("the owner minimum-wage table has %d candidate %s rates for %s on %s: map the location's minimum-wage zone (and scheduled employment) or enter the rates", fl.n, skill, state, date)
		}
		r := map[string]string{"category": e.Category, "total_month": rateStr(e.Monthly)}
		if e.Daily > 0 {
			r["total_day"] = rateStr(e.Daily)
		}
		if e.BasicMonthly > 0 {
			r["basic"] = rateStr(e.BasicMonthly)
		}
		if e.VDAMonthly > 0 {
			r["vda"] = rateStr(e.VDAMonthly)
		}
		rows = append(rows, r)
		ids = append(ids, e.ID)
	}
	if len(rows) == 0 {
		return nil, "", "no owner minimum-wage row with a skill category (unskilled to highly skilled) for " + state + " in force on " + date
	}
	z := zone
	if z == "" {
		z = "all zones"
	}
	return rows, fmt.Sprintf("owner minimum-wage table (%s, %s, in force on %s; rows %s) — owner_supplied_unverified: check against the state notification", state, z, date, strings.Join(ids, ", ")), ""
}

func firstOr(s []string, d string) string {
	if len(s) > 0 {
		return s[0]
	}
	return d
}

func rateStr(f float64) string { return strconv.FormatFloat(f, 'f', 2, 64) }
