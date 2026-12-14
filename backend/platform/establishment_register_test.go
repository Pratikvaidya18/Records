package platform

import (
	"fmt"
	"strings"
	"testing"
)

// The all-India run (7 Dec 2026) had 34 bundles fail on IR Code Form III
// (certified standing orders) with NO_DATA_BINDINGS, and 31 print OSH Code
// Form XX (leave with wages) without names. Through a real bundle, Form III
// now prints the establishment row and Form XX each worker's own page.
func TestBundlePrintsFormIIIAndFormXXWithData(t *testing.T) {
	e := newGovEnv(t)
	const formIII = "karma-lc-central-code-ir-iii-register-for-certifide-standing-orders"
	const formXX = "karma-lc-central-code-oshwc-xx-register-for-leave-with-wages"
	for _, id := range []string{formIII, formXX} {
		f, ok := e.srv.lib.Get(id)
		if !ok {
			t.Fatalf("%s missing", id)
		}
		if govNoDataBindings(f) {
			t.Fatalf("%s is still treated as a layout without data bindings", id)
		}
	}
	tenant := e.client().mustRegister("formiii@example.com")
	tenant.openDownloads() // item 3: this test is not about the approval gate (default on since 11 Dec 2026)
	ds := tenant.sample()
	r := tenant.do("POST", "/bundles", map[string]any{"dataset_id": ds, "period_from": "2026-09", "period_to": "2026-09", "format_ids": []string{formIII, formXX}})
	if r.Status/100 != 2 {
		t.Fatalf("bundle: %d %s", r.Status, r.Body)
	}
	b := tenant.waitBundle(r.json(t)["id"].(string))
	if b["failed"].(float64) != 0 {
		t.Fatalf("bundle failed items: %s", govJSON(b))
	}
	items := b["items"].([]any)
	seen := 0
	for _, raw := range items {
		it := raw.(map[string]any)
		pdf := tenant.do("GET", fmt.Sprintf("/bundles/%s/items/%d.pdf", b["id"], int(it["n"].(float64))), nil)
		if pdf.Status != 200 {
			t.Fatalf("item %v pdf: %d", it["n"], pdf.Status)
		}
		h := strings.Join(strings.Fields(string(pdf.Body)), " ")
		switch it["format_id"] {
		case formIII:
			seen++
			if !strings.Contains(h, `data-row="1"`) || strings.Contains(h, `data-row="2"`) {
				t.Errorf("Form III: want one establishment row")
			}
		case formXX:
			seen++
			n := strings.Count(h, `<div class="pg" data-page="`)
			if n < 2 || strings.Count(h, "Name of worker") != n {
				t.Errorf("Form XX: %d pages, %d worker headers", n, strings.Count(h, "Name of worker"))
			}
			if mb, _ := it["missing_by_binding"].(map[string]any); mb["emp.name"] != nil {
				t.Errorf("Form XX reports worker names missing: %v", mb)
			}
		}
	}
	if seen < 2 || seen != len(items) {
		t.Fatalf("checked %d registers: %s", seen, govJSON(b))
	}
}

// The 39 all-India failures by format: the establishment-level registers now
// print; the Bihar wage register, whose pack sheet lost its data columns, was
// blocked rather than printed as an empty wage register until FLX-01 rebuilt
// it from the Gazette form (33 items), so it is no longer blocked.
func TestAllIndiaNoBindingFailuresResolved(t *testing.T) {
	e := newGovEnv(t)
	for id, blocked := range map[string]bool{
		"karma-lc-central-code-ir-iii-register-for-certifide-standing-orders":     false, // 34 locations
		"karma-lc-bihar-code-ir-vii-register-of-trade-unions":                     false,
		"karma-lc-bihar-code-oshwc-iii-register-of-establishment":                 false,
		"karma-lc-bihar-code-ss-iii-register-of-proceedings":                      false,
		"karma-lc-uttarakhand-code-ir-h-form-of-register-of-certification-of-sta": false,
		"karma-lc-bihar-code-wages-iv-register-of-wages-overtime-advances-fine":   false, // FLX-01: rebuilt from the Gazette form
	} {
		f, ok := e.srv.lib.Get(id)
		if !ok {
			t.Fatalf("%s missing", id)
		}
		if got := govNoDataBindings(f); got != blocked {
			t.Errorf("%s: blocked %v, want %v", id, got, blocked)
		}
	}
}
