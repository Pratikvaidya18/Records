// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package compliance

import (
	"fmt"
	"sort"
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
//
// Pratik, 11 Dec 2026 (decision 6): a non-shop Maharashtra establishment
// (factory, contractor site, ...) whose scheduled employment is not mapped
// uses the existing Maharashtra notice rate set, the Shops and Commercial
// Establishments schedule of the same notification, instead of a blank table
// over every scheduled employment. The ref says so.
func NoticeWageRates(state, zone string, shops bool, date string) (rows []map[string]string, ref, reason string) {
	if shops {
		return noticeWageRates(state, zone, ruleSchedShops, date)
	}
	rows, ref, reason = noticeWageRates(state, zone, "", date)
	if len(rows) == 0 && noticeNonShopUsesShopsSet[ruleStateKey(state)] && (ruleZoneKey(zone) != "" || len(mwZonesInForce(state, date)) <= 1) {
		if r2, ref2, _ := noticeWageRates(state, zone, ruleSchedShops, date); len(r2) > 0 {
			return r2, ref2 + "; non-shop establishment: the existing " + state + " notice rate set (Shops and Commercial Establishments schedule) is used because no scheduled employment is mapped (Pratik, 11 Dec 2026)", ""
		}
	}
	return rows, ref, reason
}

// noticeNonShopUsesShopsSet: states whose non-shop establishments print the
// existing shops-and-commercial notice rate set when no scheduled employment
// is mapped (decision 6, 11 Dec 2026: Maharashtra).
var noticeNonShopUsesShopsSet = map[string]bool{ruleStateKey("Maharashtra"): true}

// mwZonesInForce counts the distinct zones with skill-category rows in force.
func mwZonesInForce(state, date string) map[string]bool {
	z := map[string]bool{}
	for _, e := range ruleMWByST[ruleStateKey(state)] {
		if e.Zone != "" && e.SkillCategory != "" && e.EffectiveFrom <= date && (e.EffectiveTo == "" || e.EffectiveTo >= date) {
			z[ruleZoneKey(e.Zone)] = true
		}
	}
	return z
}

func noticeWageRates(state, zone, sched, date string) (rows []map[string]string, ref, reason string) {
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
			if ruleZoneKey(zone) == "" {
				return nil, "", fmt.Sprintf("the location has no minimum-wage zone and the owner minimum-wage table has %d candidate %s rates for %s on %s: set the location's minimum-wage zone (%s) in its profile, or enter the rates", fl.n, skill, state, date, mwZoneList(state, date))
			}
			return nil, "", fmt.Sprintf("the owner minimum-wage table has %d candidate %s rates for %s on %s in zone %q: map the location's scheduled employment or enter the rates", fl.n, skill, state, date, zone)
		}
		r := map[string]string{"category": e.Category, "total_month": rateStr(e.Monthly)}
		if e.Daily > 0 {
			r["total_day"] = rateStr(e.Daily)
		} else if e.Monthly > 0 {
			// The row stores only the monthly rate: the daily rate is the monthly
			// rate ÷ 26, the divisor the wage rules use for a monthly-rated worker.
			r["total_day"] = rateStr(e.Monthly / 26)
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
		return nil, "", noRateReason(state, date)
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

// mwZoneList names the zones the owner table has in force for a state on date,
// as the notification writes them.
func mwZoneList(state, date string) string {
	seen := map[string]bool{}
	var zs []string
	for _, e := range ruleMWByST[ruleStateKey(state)] {
		if e.Zone != "" && e.SkillCategory != "" && e.EffectiveFrom <= date && (e.EffectiveTo == "" || e.EffectiveTo >= date) && !seen[e.Zone] {
			seen[e.Zone] = true
			zs = append(zs, e.Zone)
		}
	}
	sort.Strings(zs)
	if len(zs) == 0 {
		return "as the state notification names it"
	}
	return strings.Join(zs, ", ")
}

// noRateReason says why a state has no skill-category rate rows on date: no
// rows at all, none in force (with the last period on file), or rows in force
// that carry no skill category.
func noRateReason(state, date string) string {
	es := ruleMWByST[ruleStateKey(state)]
	if len(es) == 0 {
		return "the owner minimum-wage table has no rows for " + state + ": enter the rates"
	}
	last, inForce := "", 0
	for _, e := range es {
		if e.EffectiveFrom <= date && (e.EffectiveTo == "" || e.EffectiveTo >= date) {
			inForce++
		}
		if e.EffectiveTo > last {
			last = e.EffectiveTo
		}
	}
	if inForce == 0 {
		return fmt.Sprintf("the owner minimum-wage table has no row for %s in force on %s (its latest period ends %s): add the current notification's rates to the owner table or enter the rates", state, date, last)
	}
	return fmt.Sprintf("no owner minimum-wage row with a skill category (unskilled to highly skilled) for %s in force on %s: add the notification's rates by skill category or enter the rates", state, date)
}
