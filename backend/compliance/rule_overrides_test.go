// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package compliance

import (
	"reflect"
	"testing"

	"interim-registers/workforce"
)

// Without overrides the counts are the catalogue's own; an override moves a
// rule between plans and a switched-off rule is not counted.
func TestRuleCountsWithOverrides(t *testing.T) {
	_, base := RuleCountsByTier()
	_, same := RuleCountsByTierWith(nil)
	if !reflect.DeepEqual(base, same) {
		t.Fatalf("empty overrides changed counts: %v %v", base, same)
	}
	off := false
	_, moved := RuleCountsByTierWith(map[string]RuleOverride{"INTE-001": {Tier: "basic"}, "INTE-002": {Active: &off}})
	if moved["free"] != base["free"]-2 || moved["basic"] != base["basic"]-1 {
		t.Fatalf("moved counts: %v vs %v", moved, base)
	}
	if errs := ValidateRuleOverrides(map[string]RuleOverride{"INTE-001": {}}); errs["INTE-001"] == "" {
		t.Fatalf("an empty override was accepted")
	}
	e := MustNew()
	if _, ok := e.WithRuleOverrides(nil).(*Engine); !ok {
		t.Fatalf("WithRuleOverrides must return an engine")
	}
}

// D-017 is a governed parameter: a published version with value 0 stops a
// continuing Act's old-law formats from its date; earlier periods keep them.
func TestContinuingActFollowsGovernedParameter(t *testing.T) {
	e := MustNew()
	if !e.continuing("se", "2026-02-01") || !e.continuing("lwf", "2026-02-01") || e.continuing("pf", "2026-02-01") {
		t.Fatalf("defaults differ from D-017")
	}
	p := Param{Key: "labour_codes.continuing_act", Jurisdiction: "Central", Category: "se", Value: "0", Unit: "flag", EffectiveFrom: "2026-01-01",
		Provenance: workforce.Provenance{Source: "synthetic test decision", Status: "engineering_default"}}
	e2, err := e.WithOverlay([]Param{p})
	if err != nil {
		t.Fatal(err)
	}
	if e2.continuing("se", "2026-02-01") || !e2.continuing("se", "2025-12-01") || !e2.continuing("pt", "2026-02-01") {
		t.Fatalf("overlay not followed")
	}
	if e.oldLawLastDay() != "20-11-2025" {
		t.Fatalf("old-law last day: %s", e.oldLawLastDay())
	}
}
