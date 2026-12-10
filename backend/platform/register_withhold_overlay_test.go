// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

import (
	"testing"

	"interim-registers/workforce"
)

// The engine's Withholds decision is honoured; the catalogue flag decides a
// block built elsewhere; nothing else withholds.
func TestRegisterBlockDecisionUsesEngineWithholds(t *testing.T) {
	if _, err := registerBlockDecision([]workforce.RuleBlock{{RuleID: "PF-054", Message: "PF wages", Withholds: true, Tier: "basic"}}, false); err == nil {
		t.Fatal("an engine-withheld block printed without print_anyway")
	}
	if _, err := registerBlockDecision([]workforce.RuleBlock{{RuleID: "PF-054", Message: "PF wages", Withholds: true, Tier: "basic"}}, true); err != nil {
		t.Fatalf("print_anyway should print: %v", err)
	}
	if _, err := registerBlockDecision([]workforce.RuleBlock{{RuleID: "PF-054", Message: "PF wages", Statutory: true, Tier: "basic"}}, false); err != nil {
		t.Fatalf("an advisory statutory block withheld the register: %v", err)
	}
	if _, err := registerBlockDecision([]workforce.RuleBlock{{RuleID: "INTE-002", Message: "Name missing", Tier: "free"}}, false); err == nil {
		t.Fatal("a missing name did not withhold by the catalogue flag")
	}
	for _, id := range []string{"PF-055", "PF-056", "PAYM-046", "DQ-016"} {
		if !isDataAnomaly(id) {
			t.Fatalf("%s should be a data anomaly from the catalogue flag", id)
		}
	}
}

// The governance API refuses an unconfirmed unblock and accepts a confirmed
// one; a withholds_register publication needs known register labels.
func TestGovCatalogueOverrideUnblock(t *testing.T) {
	e := newGovEnv(t)
	author := e.persona("author.demo@records.example")
	body := map[string]any{"withholds_register": false, "source": "Governance review note 2026-12", "reason": "test"}
	if r := author.do("PUT", "/gov/catalogue-overrides/INTE-002", body); r.Status != 422 {
		t.Fatalf("unconfirmed unblock: %d %s", r.Status, r.Body)
	}
	body["confirm_statutory_unblock"] = true
	if r := author.do("PUT", "/gov/catalogue-overrides/INTE-002", body); r.Status != 200 {
		t.Fatalf("confirmed unblock: %d %s", r.Status, r.Body)
	}
	if r := author.do("PUT", "/gov/catalogue-overrides/PF-054", map[string]any{"withholds_register": true, "registers_blocked": []string{"Moon register"}, "source": "Governance review note 2026-12", "reason": "test"}); r.Status != 422 {
		t.Fatalf("unknown register label: %d %s", r.Status, r.Body)
	}
	if r := author.do("PUT", "/gov/catalogue-overrides/PF-054", map[string]any{"withholds_register": true, "source": "Governance review note 2026-12", "reason": "test"}); r.Status != 200 {
		t.Fatalf("withholds_register on PF-054: %d %s", r.Status, r.Body)
	}
	ov := e.srv.govCatalogueRuleOverlays()
	if o, ok := ov["INTE-002"]; !ok || o.WithholdsRegister == nil || *o.WithholdsRegister || !o.ConfirmStatutoryUnblock {
		t.Fatalf("stored overlay %+v", o)
	}
}
