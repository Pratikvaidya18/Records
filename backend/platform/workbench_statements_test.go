package platform

import (
	"strings"
	"testing"
)

// The return workbench's picker lists the PT statement; choosing it for a
// Karnataka location and wage month opens the PT item, which generates.
func TestWorkbenchPTStatementKarnataka(t *testing.T) {
	e, admin, wbLoc := ptStateEnv(t, nil)
	forms := bExpect(t, admin.do("GET", "/workbench/forms", nil), 200, "")
	var pt map[string]any
	for _, x := range forms["items"].([]any) {
		if m := x.(map[string]any); m["id"] == ptStatementFormID {
			pt = m
		}
	}
	if pt == nil || pt["supported"] != true || pt["kind"] != "statement" {
		t.Fatalf("PT statement not in the picker: %v", pt)
	}
	blr := ""
	locs, _ := e.srv.repo.ListLocations(admin.org)
	for _, l := range locs {
		if l.State == "Karnataka" && blr == "" {
			blr = l.ID
		}
	}
	if blr == "" {
		t.Fatal("no Karnataka location in the demo")
	}
	// direct path: picker → PT item → generate
	r := bExpect(t, admin.do("POST", "/workbench/statements", map[string]any{"form_id": ptStatementFormID, "location_id": blr, "period": "2026-08"}), 200, "")
	if r["generator"] != "pt_karnataka" || !strings.HasPrefix(r["return_id"].(string), "ret_") {
		t.Fatalf("statement item %v", r)
	}
	g := admin.do("POST", "/returns/"+r["return_id"].(string)+"/generate", map[string]any{})
	if g.Status != 200 {
		t.Fatalf("generate KA PT: %d %s", g.Status, g.Body)
	}
	if files, _ := g.json(t)["files"].([]any); len(files) == 0 {
		t.Fatalf("no KA PT files: %s", g.Body)
	}
	// register-data path: the same item is on the returns overview with its generator
	found := false
	for _, it := range ptStateItems(t, admin, r["period"].(string)) {
		if it["id"] == r["return_id"] {
			found = true
		}
	}
	if !found {
		t.Fatalf("PT item %v not on the returns overview", r["return_id"])
	}
	// any other state goes to the PT deduction statement
	w := bExpect(t, admin.do("POST", "/workbench/statements", map[string]any{"form_id": ptStatementFormID, "location_id": wbLoc, "period": "2026-08"}), 200, "")
	if w["generator"] != "pt_state" {
		t.Fatalf("West Bengal %v", w)
	}
	// validation
	bExpect(t, admin.do("POST", "/workbench/statements", map[string]any{"form_id": ptStatementFormID, "location_id": blr, "period": "08-2026"}), 400, "invalid_request")
	bExpect(t, admin.do("POST", "/workbench/statements", map[string]any{"form_id": "nope", "location_id": blr, "period": "2026-08"}), 400, "invalid_request")
	if x := admin.do("POST", "/workbench/statements", map[string]any{"form_id": ptStatementFormID, "location_id": "loc_nope", "period": "2026-08"}); x.Status != 404 {
		t.Fatalf("unknown location %d %s", x.Status, x.Body)
	}
}
