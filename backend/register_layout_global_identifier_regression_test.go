package main

import "testing"

// Cross-layer contract regression: headings and columns share the frontend's
// identifier namespace, so the API must reject a collision rather than persist
// a draft that cannot be reopened for normal preview/save/review in the editor.
func TestRegisterLayoutIndependentRejectsCrossGroupIdentifierAliases(t *testing.T) {
	registerLayoutTestSetup(t)
	d := registerLayoutTestDraft()
	d.Headings[0].ID = "shared-id"
	d.Columns[0].ID = "shared-id"
	w := registerLayoutTestRequest("POST", registerLayoutRoot+"?client_id=alpha", registerLayoutTestJSON(t, map[string]any{"expected_version": 0, "draft": d}))
	if w.Code != 400 {
		t.Fatalf("cross-group duplicate ID accepted: HTTP %d; expected 400 to match frontend distinct-ID contract", w.Code)
	}
	if len(store.RegisterLayouts) != 0 {
		t.Fatal("rejected identifier alias mutated the store")
	}
}
