// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package compliance

import (
	"strings"
	"testing"

	"interim-registers/workforce"
)

// CS-01 (central-sphere test on staging 2bcae11, 14 Dec 2026): a location whose
// appropriate government is the Centre keeps the Central Labour Code formats
// for every Code, even where the state's own final Code rules are in force
// (Gujarat code_wages and code_ss, in force from 2025-11-21). A state-sphere
// location in the same state keeps the state formats.
var centralSphereLib = fakeLib{
	{ID: "cw-central-i", ActCode: "code_wages", State: "Central", FormCode: "Form I", Title: "Employee register", Regime: RegimeLabourCode, Kind: "register", Inspections: []string{"labour"}},
	{ID: "cw-gj-i", ActCode: "code_wages", State: "Gujarat", FormCode: "Form I", Title: "Employee register", Regime: RegimeLabourCode, Kind: "register", Inspections: []string{"labour"}, RulesStatus: "final"},
	{ID: "css-central-xxii", ActCode: "code_ss", State: "Central", FormCode: "Form XXII", Title: "Register of women employees", Regime: RegimeLabourCode, Kind: "register", Inspections: []string{"labour"}},
	{ID: "css-gj-xxii", ActCode: "code_ss", State: "Gujarat", FormCode: "Form XXII", Title: "Register of women employees", Regime: RegimeLabourCode, Kind: "register", Inspections: []string{"labour"}, RulesStatus: "final"},
}

func centralSphereRows(t *testing.T, gov string) map[string]workforce.Applicability {
	t.Helper()
	loc := workforce.Location{ID: "L-GJ", Name: "Synthetic Gujarat site", State: "Gujarat", EstablishmentTypes: []string{"shop", "commercial", "factory", "contractor_site", "bocw_site"}, AppropriateGovernment: gov}
	ids := []string{"cw-central-i", "cw-gj-i", "css-central-xxii", "css-gj-xxii"}
	out := map[string]workforce.Applicability{}
	for _, a := range eng_(t).Resolve(centralSphereLib, []workforce.Location{loc}, workforce.BundleRequest{PeriodFrom: "2026-09", PeriodTo: "2026-09", FormatIDs: ids}) {
		out[a.FormatID] = a
	}
	return out
}

func TestCentralSphereKeepsCentralCodeFormatsWhereStateRulesAreFinal(t *testing.T) {
	st := centralSphereRows(t, "state")
	for id, want := range map[string]string{"cw-gj-i": "applicable", "css-gj-xxii": "applicable", "cw-central-i": "not_applicable", "css-central-xxii": "not_applicable"} {
		if st[id].State != want {
			t.Errorf("state sphere %s: %q (%s), want %q", id, st[id].State, st[id].Reason, want)
		}
	}
	if !strings.Contains(st["cw-central-i"].Reason, "Central format not used: State final") {
		t.Errorf("state sphere central reason: %q", st["cw-central-i"].Reason)
	}
	ce := centralSphereRows(t, "central")
	for id, want := range map[string]string{"cw-central-i": "applicable", "css-central-xxii": "applicable", "cw-gj-i": "not_applicable", "css-gj-xxii": "not_applicable"} {
		if ce[id].State != want {
			t.Errorf("central sphere %s: %q (%s), want %q", id, ce[id].State, ce[id].Reason, want)
		}
	}
	if r := ce["cw-central-i"].Reason; !strings.Contains(r, "Appropriate government is central") || strings.Contains(r, "State final") {
		t.Errorf("central sphere central reason: %q", r)
	}
	if r := ce["cw-gj-i"].Reason; !strings.Contains(r, "Appropriate government is central for this location: the Central CODE_WAGES rules apply") {
		t.Errorf("central sphere state reason: %q", r)
	}
}

// CS-03: an ISMW format refused for want of the ismw type says so, instead of
// "Format applies to contractor_site; location is contractor_site".
func TestISMWRefusalNamesTheMissingType(t *testing.T) {
	loc := workforce.Location{ID: "L1", Name: "Synthetic site", State: "Tamil Nadu", EstablishmentTypes: []string{"contractor_site"}, AppropriateGovernment: "central"}
	items := eng_(t).Resolve(scopeLib, []workforce.Location{loc}, workforce.BundleRequest{PeriodFrom: "2025-10", PeriodTo: "2025-10", FormatIDs: []string{"ismw-central-xiii"}})
	if len(items) != 1 || items[0].State != "not_applicable" || !strings.Contains(items[0].Reason, "need the establishment type ismw") || strings.Contains(items[0].Reason, "Format applies to contractor_site") {
		t.Fatalf("ismw refusal: %+v", items)
	}
	loc.EstablishmentTypes = append(loc.EstablishmentTypes, "ismw")
	items = eng_(t).Resolve(scopeLib, []workforce.Location{loc}, workforce.BundleRequest{PeriodFrom: "2025-10", PeriodTo: "2025-10", FormatIDs: []string{"ismw-central-xiii"}})
	if len(items) != 1 || items[0].State != "applicable" {
		t.Fatalf("ismw at an ismw central-sphere site: %+v", items)
	}
}
