// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

import (
	"fmt"
	"strings"
	"testing"
)

// P-01 (staging 886d337): four rebuilt state sheets - Karnataka OSH&WC Form
// XXX-A, Tamil Nadu IR Form II and OSH&WC Forms XVIII-E and XVIII-F - came
// back "failed" from a live bundle with NO_DATA_BINDINGS, because the catalogue
// gives them no column that reads employee or wage data. TestStateKarmaSheets
// RenderFilled (statutory) renders them directly and so never met that gate.
// This test sends the same four through a real bundle (the same request the
// staging retest sends) and requires each to finish as a non-empty PDF.
func TestRebuiltStateSheetsPassTheNoDataBindingsGate(t *testing.T) {
	e := newGovEnv(t)
	tenant := e.client().mustRegister("p01@example.com")
	tenant.openDownloads()
	ds := tenant.sample()
	// the sample dataset's own Bengaluru and Chennai establishments (they have wage rows)
	locs := tenant.do("GET", "/locations", nil).json(t)["locations"].([]any)
	loc := func(state string) string {
		for _, raw := range locs {
			if l := raw.(map[string]any); l["state"] == state {
				return l["id"].(string)
			}
		}
		t.Fatalf("sample has no %s establishment", state)
		return ""
	}
	cases := []struct {
		state, loc string
		ids        []string
		want       []string // text the printed page must carry
	}{
		{"Karnataka", loc("Karnataka"), []string{"karma-lc-karnataka-code-oshwc-xxx-a-register-of-work-permitted-to-be-carried"},
			[]string{"Work Permitted to be Carried on Outside"}},
		{"Tamil Nadu", loc("Tamil Nadu"), []string{
			"karma-lc-tamil-nadu-code-ir-ii-register-of-membership-and-subscription",
			"karma-lc-tamil-nadu-code-oshwc-xviii-e-home-worker-s-employment-register",
			"karma-lc-tamil-nadu-code-oshwc-xviii-f-register-of-overtime-work"},
			[]string{"REGISTER OF MEMBERSHIP AND SUBSCRIPTION", "Employment Register", "Register of Overtime Work"}},
	}
	for _, c := range cases {
		for _, id := range c.ids {
			f, ok := e.srv.lib.Get(id)
			if !ok {
				t.Fatalf("%s missing from the catalogue", id)
			}
			if govNoDataBindings(f) {
				t.Errorf("%s is still treated as a layout without data bindings", id)
			}
		}
		r := tenant.do("POST", "/bundles", map[string]any{"dataset_id": ds, "period_from": "2026-09", "period_to": "2026-09",
			"location_ids": []string{c.loc}, "format_ids": c.ids, "include_state_drafts": true, "print_anyway": true})
		if r.Status/100 != 2 {
			t.Fatalf("%s bundle: %d %s", c.state, r.Status, r.Body)
		}
		b := tenant.waitBundle(r.json(t)["id"].(string))
		if strings.Contains(string(govJSON(b)), "NO_DATA_BINDINGS") || strings.Contains(string(govJSON(b)), "no data bindings") {
			t.Fatalf("%s: bundle still blocked: %s", c.state, govJSON(b))
		}
		items := b["items"].([]any)
		if len(items) != len(c.ids) || b["failed"].(float64) != 0 {
			t.Fatalf("%s: %d items for %d formats, %v failed: %s", c.state, len(items), len(c.ids), b["failed"], govJSON(b))
		}
		for i, raw := range items {
			it := raw.(map[string]any)
			if it["status"] != "done" || it["blocked"] != nil && it["blocked"] != "" {
				t.Fatalf("%s item %d: status %v blocked %v: %s", c.state, i, it["status"], it["blocked"], govJSON(it))
			}
			pdf := tenant.do("GET", fmt.Sprintf("/bundles/%s/items/%d.pdf", b["id"], int(it["n"].(float64))), nil)
			if pdf.Status != 200 {
				t.Fatalf("%s item %v pdf: %d %s", c.state, it["n"], pdf.Status, pdf.Body)
			}
			h := strings.Join(strings.Fields(string(pdf.Body)), " ")
			if !strings.Contains(h, "Bengaluru HQ office") && !strings.Contains(h, "Chennai contractor site") && !strings.Contains(h, "Karma Demo Manufacturing") {
				t.Errorf("%s item %v: establishment particulars not printed", c.state, it["n"])
			}
			if strings.Contains(h, "{{") || strings.Contains(h, "NO_DATA_BINDINGS") {
				t.Errorf("%s item %v: unfilled token or blocker text in the page", c.state, it["n"])
			}
			ok := false
			for _, w := range c.want {
				ok = ok || strings.Contains(strings.ToLower(h), strings.ToLower(w))
			}
			if !ok {
				t.Errorf("%s item %v: form title not printed (%v)", c.state, it["n"], c.want)
			}
		}
	}
}
