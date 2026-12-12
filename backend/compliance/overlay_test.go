// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package compliance

import (
	"testing"

	"interim-registers/workforce"
)

func TestOverlaySupersedesByEffectiveDate(t *testing.T) {
	e := MustNew()
	src := workforce.Provenance{Source: "synthetic test notification", Status: "corroborated_secondary"}
	before, _ := e.Registry().Lookup("esi.wage_ceiling", "Central", "", "2026-01-01")
	p := Param{Key: "esi.wage_ceiling", Jurisdiction: "Central", Value: "25000.00", Unit: before.Unit, EffectiveFrom: "2026-07-01", EffectiveTo: "2026-12-31", Provenance: src}
	e2, err := e.WithOverlay([]Param{p})
	if err != nil {
		t.Fatal(err)
	}
	for date, want := range map[string]string{"2026-06-30": before.Value, "2026-07-01": "25000.00", "2026-12-31": "25000.00", "2027-01-01": before.Value} {
		got, ok := e2.Registry().Lookup("esi.wage_ceiling", "Central", "", date)
		if !ok || got.Value != want {
			t.Fatalf("%s: got %q want %q", date, got.Value, want)
		}
	}
	// the embedded registry is untouched
	if got, _ := e.Registry().Lookup("esi.wage_ceiling", "Central", "", "2026-08-01"); got.Value != before.Value {
		t.Fatalf("base mutated: %v", got.Value)
	}
	// a later overlay supersedes an earlier one for its own dates only
	q := p
	q.Value, q.EffectiveFrom, q.EffectiveTo = "26000.00", "2026-10-01", ""
	e3, err := e.WithOverlay([]Param{p, q})
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := e3.Registry().Lookup("esi.wage_ceiling", "Central", "", "2026-09-30"); got.Value != "25000.00" {
		t.Fatalf("earlier overlay lost: %v", got.Value)
	}
	if got, _ := e3.Registry().Lookup("esi.wage_ceiling", "Central", "", "2030-01-01"); got.Value != "26000.00" {
		t.Fatalf("later overlay: %v", got.Value)
	}
	// invalid overlays are refused
	for _, bad := range []Param{
		{Key: "esi.wage_ceiling", Jurisdiction: "Central", Value: "25,000", EffectiveFrom: "2026-01-01", Provenance: src},
		{Key: "esi.wage_ceiling", Jurisdiction: "Central", Value: "1", EffectiveFrom: "2026-02-01", EffectiveTo: "2026-01-01", Provenance: src},
		{Key: "esi.wage_ceiling", Jurisdiction: "Central", Value: "1", EffectiveFrom: "2026-02-01", Provenance: workforce.Provenance{Status: "official_verified"}},
	} {
		if _, err := e.WithOverlay([]Param{bad}); err == nil {
			t.Fatalf("accepted %+v", bad)
		}
	}
}
