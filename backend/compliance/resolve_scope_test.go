// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package compliance

import (
	"testing"

	"interim-registers/workforce"
)

var scopeLib = fakeLib{
	{ID: "fac-tn-25", ActCode: "factories", State: "Tamil Nadu", FormCode: "Form 25", Title: "Muster roll", Regime: "pre_code", Kind: "register", EstTypes: []string{"factory"}, Inspections: []string{"labour", "factory"}},
	{ID: "se-tn-q", ActCode: "se", State: "Tamil Nadu", FormCode: "Form Q", Title: "Register of employment", Regime: "pre_code", Kind: "register", EstTypes: []string{"shop", "commercial"}, Inspections: []string{"labour"}},
	{ID: "se-ka-t", ActCode: "se", State: "Karnataka", FormCode: "Form T", Title: "Combined register", Regime: "pre_code", Kind: "register", EstTypes: []string{"shop", "commercial"}, Inspections: []string{"labour"}},
	{ID: "clra-tn-xiii", ActCode: "clra", State: "Tamil Nadu", FormCode: "Form XIII", Title: "Register of workmen", Regime: "pre_code", Kind: "register", EstTypes: []string{"contractor_site"}, Inspections: []string{"labour"}},
	{ID: "clra-central-xiii", ActCode: "clra", State: "Central", FormCode: "Form XIII", Title: "Register of workmen", Regime: "pre_code", Kind: "register", EstTypes: []string{"contractor_site"}, Inspections: []string{"labour"}},
	{ID: "bocw-tn-xv", ActCode: "bocw", State: "Tamil Nadu", FormCode: "Form XV", Title: "Register of building workers", Regime: "pre_code", Kind: "register", EstTypes: []string{"bocw_site"}, Inspections: []string{"labour"}},
	{ID: "bocw-central-xv", ActCode: "bocw", State: "Central", FormCode: "Form XV", Title: "Register of building workers", Regime: "pre_code", Kind: "register", EstTypes: []string{"bocw_site"}, Inspections: []string{"labour"}},
	{ID: "ismw-central-xiii", ActCode: "ismw", State: "Central", FormCode: "Form XIII", Title: "Register of migrant workmen", Regime: "pre_code", Kind: "register", EstTypes: []string{"contractor_site"}, Inspections: []string{"labour"}},
}

func scopeStates(t *testing.T, loc workforce.Location) map[string]string {
	t.Helper()
	e := eng_(t)
	out := map[string]string{}
	for _, a := range e.Resolve(scopeLib, []workforce.Location{loc}, workforce.BundleRequest{PeriodFrom: "2025-10", PeriodTo: "2025-10"}) {
		out[a.FormatID] = a.State
	}
	return out
}

func scopeLoc(types ...string) workforce.Location {
	return workforce.Location{ID: "L1", Name: "Synthetic site", State: "Tamil Nadu", EstablishmentTypes: types}
}

func expectStates(t *testing.T, got map[string]string, want map[string]string) {
	t.Helper()
	for id, st := range want {
		if got[id] != st {
			t.Errorf("%s: got %q, want %q (all: %v)", id, got[id], st, got)
		}
	}
}

func TestScopeFactoryBOCWSAndShop(t *testing.T) {
	expectStates(t, scopeStates(t, scopeLoc("factory")), map[string]string{"fac-tn-25": "applicable", "se-tn-q": "", "clra-tn-xiii": ""})
	expectStates(t, scopeStates(t, scopeLoc("bocw_site")), map[string]string{"bocw-tn-xv": "applicable", "bocw-central-xv": ""})
	expectStates(t, scopeStates(t, scopeLoc("shop")), map[string]string{"se-tn-q": "applicable", "se-ka-t": "", "fac-tn-25": ""})
	ka := scopeLoc("commercial")
	ka.State = "Karnataka"
	expectStates(t, scopeStates(t, ka), map[string]string{"se-ka-t": "applicable", "se-tn-q": ""})
}

func TestScopeISMWNeedsTheTypeAndFollowsAppropriateGovernment(t *testing.T) {
	// contract labour alone does not bring ISMW
	expectStates(t, scopeStates(t, scopeLoc("contractor_site")), map[string]string{"clra-tn-xiii": "applicable", "ismw-central-xiii": "", "clra-central-xiii": ""})
	// a state-sphere ISMW location: no state ISMW format in the library is reported, not hidden
	expectStates(t, scopeStates(t, scopeLoc("ismw")), map[string]string{"ismw-central-xiii": "", "format_not_supplied:ismw:Tamil Nadu": "format_not_supplied"})
	c := scopeLoc("ismw")
	c.AppropriateGovernment = "central"
	expectStates(t, scopeStates(t, c), map[string]string{"ismw-central-xiii": "applicable"})
}

func TestScopeAppropriateGovernmentSwitchesCLRAAndBOCW(t *testing.T) {
	state := scopeLoc("contractor_site", "bocw_site")
	expectStates(t, scopeStates(t, state), map[string]string{"clra-tn-xiii": "applicable", "bocw-tn-xv": "applicable", "clra-central-xiii": "", "bocw-central-xv": ""})
	central := state
	central.AppropriateGovernment = "central"
	expectStates(t, scopeStates(t, central), map[string]string{"clra-tn-xiii": "", "bocw-tn-xv": "", "clra-central-xiii": "applicable", "bocw-central-xv": "applicable"})
	// Acts outside the appropriate-government choice keep the state format
	f := scopeLoc("factory")
	f.AppropriateGovernment = "central"
	expectStates(t, scopeStates(t, f), map[string]string{"fac-tn-25": "applicable"})
	// an explicit request explains why the state format is out
	e := eng_(t)
	for _, a := range e.Resolve(scopeLib, []workforce.Location{central}, workforce.BundleRequest{PeriodFrom: "2025-10", PeriodTo: "2025-10", FormatIDs: []string{"clra-tn-xiii"}}) {
		if a.FormatID == "clra-tn-xiii" && (a.State != "not_applicable" || a.Reason == "") {
			t.Fatalf("explicit state format for a central-sphere site: %+v", a)
		}
	}
}

func TestScopeSeveralTypesGetTheUnion(t *testing.T) {
	got := scopeStates(t, scopeLoc("factory", "contractor_site", "ismw", "shop"))
	expectStates(t, got, map[string]string{"fac-tn-25": "applicable", "clra-tn-xiii": "applicable", "se-tn-q": "applicable", "format_not_supplied:ismw:Tamil Nadu": "format_not_supplied"})
	// types without formats in the library are reported, once each
	got = scopeStates(t, scopeLoc("plantation", "mine", "beedi_cigar", "motor_transport"))
	for _, id := range []string{"format_not_supplied:plantation:Tamil Nadu", "format_not_supplied:mines:Tamil Nadu", "format_not_supplied:bcw:Tamil Nadu", "format_not_supplied:mtw:Tamil Nadu"} {
		if got[id] != "format_not_supplied" {
			t.Errorf("%s missing: %v", id, got)
		}
	}
}
