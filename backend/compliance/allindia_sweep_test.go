// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package compliance

import (
	"strings"
	"testing"

	"interim-registers/workforce"
)

var locNDShop = workforce.Location{ID: "L-ND", Name: "Delhi shop (synthetic)", State: "New Delhi", EstablishmentTypes: []string{"shop", "commercial"}}

var delhiCoW = []string{
	"karma-lc-delhi-code-wages-i-employee-register",
	"karma-lc-delhi-code-wages-iv-register-of-wages-overtime-advances-fine",
	"karma-lc-delhi-code-wages-ix-attendance-register-cum-muster-roll",
	"karma-lc-delhi-code-wages-v-wage-slip",
	"karma-lc-delhi-code-wages-x-bonus-register",
}

// AI-R-03 (All-India sweep, staging 2bcae11): the five Delhi Code on Wages
// sheets were catalogued as "Delhi" while Delhi locations are stored as
// "New Delhi", and the final-rules date is recorded under "Delhi". They
// never matched a location, so an explicit request came back 422 with no
// reason. Now they follow the Code on Wages (Delhi) Rules 2026 (in force
// 03-12-2026): not used before, used from the first full month after.
func TestDelhiCoWFormatsFollowDelhiFinalRules(t *testing.T) {
	lib := realLib(t)
	for _, id := range delhiCoW {
		if e := entry(t, lib, id); e.State != "New Delhi" {
			t.Errorf("%s state %q, want New Delhi", id, e.State)
		}
	}
	explicit := func(period string) map[string]workforce.Applicability {
		items := eng_(t).Resolve(lib, []workforce.Location{locNDShop}, workforce.BundleRequest{PeriodFrom: period, PeriodTo: period, FormatIDs: delhiCoW, IncludeStateDrafts: true})
		m := map[string]workforce.Applicability{}
		for _, a := range items {
			m[a.FormatID] = a
		}
		return m
	}
	m := explicit("2026-09")
	for _, id := range delhiCoW {
		a, ok := m[id]
		if !ok || a.State != "not_applicable" || !strings.Contains(a.Reason, "2026-12-03") {
			t.Errorf("Sep 2026 %s: %+v (want not used before the Delhi rules, with the date)", id, a)
		}
	}
	m = explicit("2027-01")
	for _, id := range delhiCoW {
		if a := m[id]; a.State != "applicable" || !strings.HasPrefix(a.Reason, "State final: New Delhi code_wages final rules in force from 2026-12-03") {
			t.Errorf("Jan 2027 %s: %+v", id, a)
		}
	}
	all, _ := resolveOne(t, locNDShop, "2027-01")
	if a, ok := all["karma-lc-central-code-wages-iv-register-of-wages-overtime-advances-fine"]; ok && a.State == "applicable" {
		t.Errorf("Central CoW Form IV still applicable after the Delhi final rules: %+v", a)
	}
}

// AI-T-03 (All-India sweep): the generic "Not yet researched for <state>"
// professional tax / LWF lines were listed even where the researched sheet
// has that state's rows, and Delhi's researched and pack rows ("Delhi")
// never reached a Delhi location ("New Delhi").
func TestReturnsPlaceholdersAndDelhiSpelling(t *testing.T) {
	e := eng_(t)
	locs := []workforce.Location{
		{ID: "L-WB", Name: "Kolkata office", State: "West Bengal", EstablishmentTypes: []string{"shop"}},
		{ID: "L-UP", Name: "Noida office", State: "Uttar Pradesh", EstablishmentTypes: []string{"shop"}},
		locNDShop,
	}
	items, un := e.ReturnsCalendar(locs, "2026-01", "2026-12", "2026-12-14")
	placeholder := map[string]bool{}
	for _, u := range un {
		if strings.HasPrefix(u.Reason, "Not yet researched for") {
			placeholder[u.LocationID+"|"+u.Obligation] = true
		}
	}
	if placeholder["L-WB|Professional tax"] || placeholder["L-WB|Labour welfare fund"] {
		t.Error("West Bengal has researched PT and LWF rows but still gets the not-yet-researched line")
	}
	if placeholder["L-ND|Labour welfare fund"] {
		t.Error("Delhi has researched LWF rows but still gets the not-yet-researched line")
	}
	if !placeholder["L-UP|Labour welfare fund"] {
		t.Error("Uttar Pradesh has no researched LWF row: the not-yet-researched line must stay")
	}
	delhiLWF := false
	for _, it := range items {
		delhiLWF = delhiLWF || it.LocationID == "L-ND" && strings.Contains(it.ID, "") && it.Origin == "researched_rule" && it.ActCode == "lwf"
	}
	if !delhiLWF {
		t.Error("Delhi's researched LWF rows (jurisdiction Delhi) are not scheduled for a New Delhi location")
	}
	if !SameState("Delhi", "New Delhi") || SameState("Delhi", "Haryana") {
		t.Error("SameState")
	}
}
