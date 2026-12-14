// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

import (
	"testing"

	"interim-registers/library"
)

// AI-R-01 (All-India sweep, staging 2bcae11): no published Labour Code
// register may be a layout without data bindings. Every one either binds
// employee or wage data, or is an establishment-level / hand-entry register
// that prints the establishment particulars (statutory/establishment.go).
// A register refused with NO_DATA_BINDINGS could never print for any client.
func TestNoPublishedLabourCodeRegisterLacksBindings(t *testing.T) {
	lib, err := library.Load()
	if err != nil {
		t.Fatal(err)
	}
	n := 0
	for _, e := range lib.All() {
		if e.Regime != "labour_code" || (e.Kind != "" && e.Kind != "register") {
			continue
		}
		n++
		if govNoDataBindings(e) {
			t.Errorf("%s (%s %s %s) has no data bindings", e.ID, e.State, e.ActCode, e.FormCode)
		}
	}
	if n < 150 {
		t.Fatalf("only %d Labour Code registers checked", n)
	}
}

// AI-R-03 (All-India sweep): a 422 no_applicable_formats always names a
// reason for each requested format; before, the five Delhi Code on Wages
// formats came back with an empty not_rendered list.
func TestNoApplicableFormatsAlwaysHasReasons(t *testing.T) {
	e := newGovEnv(t)
	tenant := e.client().mustRegister("air03" + "@" + "example.com")
	ds := tenant.sample()
	loc := orgMustStatus(t, tenant.do("POST", "/locations", map[string]any{"name": "Delhi shop", "state": "Delhi", "city": "New Delhi",
		"establishment_types": []string{"shop", "commercial"}}), 201, "site")["id"].(string)
	cases := []struct {
		name string
		ids  []string
	}{
		{"Delhi CoW before the Delhi rules", []string{"karma-lc-delhi-code-wages-i-employee-register", "karma-lc-delhi-code-wages-iv-register-of-wages-overtime-advances-fine",
			"karma-lc-delhi-code-wages-ix-attendance-register-cum-muster-roll", "karma-lc-delhi-code-wages-v-wage-slip", "karma-lc-delhi-code-wages-x-bonus-register"}},
		{"another state's format", []string{"karma-lc-odisha-code-wages-ix-attendance-register-cum-muster-roll"}},
	}
	for _, c := range cases {
		r := tenant.do("POST", "/bundles", map[string]any{"dataset_id": ds, "period_from": "2026-09", "period_to": "2026-09",
			"location_ids": []string{loc}, "format_ids": c.ids, "include_state_drafts": true, "print_anyway": true})
		if r.Status/100 == 2 {
			continue // created: nothing to explain
		}
		if r.Status != 422 {
			t.Fatalf("%s: %d %s", c.name, r.Status, r.Body)
		}
		if code, _ := r.json(t)["code"].(string); code != "no_applicable_formats" {
			t.Fatalf("%s: %s", c.name, r.Body)
		}
		nr, _ := r.json(t)["not_rendered"].([]any)
		got := map[string]string{}
		for _, raw := range nr {
			x := raw.(map[string]any)
			id, _ := x["format_id"].(string)
			why, _ := x["reason"].(string)
			got[id] = why
		}
		for _, id := range c.ids {
			if got[id] == "" {
				t.Errorf("%s: 422 without a reason for %s: %s", c.name, id, r.Body)
			}
		}
	}
	// An unknown format id is refused before resolution, with its own reason.
	r := tenant.do("POST", "/bundles", map[string]any{"dataset_id": ds, "period_from": "2026-09", "period_to": "2026-09",
		"location_ids": []string{loc}, "format_ids": []string{"no-such-format"}})
	if j := r.json(t); r.Status != 422 || j["code"] != "unknown_format" || j["error"] == "" {
		t.Errorf("unknown format: %d %s", r.Status, r.Body)
	}
}
