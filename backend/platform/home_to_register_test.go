package platform

import (
	"testing"
)

// Walks the signed-in journey the home page leads to: the public catalogue,
// a demo sign-in, the client's places and dataset, one month of registers,
// and the first issued PDF.
func TestHomePageToIssuedRegister(t *testing.T) {
	e := seeded(t)
	anon := e.client()
	if r := anon.do("GET", "/plans", nil); r.Status != 200 {
		t.Fatalf("home plans: %d %s", r.Status, r.Body)
	}
	lib := anon.do("GET", "/library", nil)
	if lib.Status != 200 {
		t.Fatalf("home library: %d %s", lib.Status, lib.Body)
	}
	if n := len(lib.json(t)["formats"].([]any)); n < 1 {
		t.Fatalf("library formats %d", n)
	}
	if r := anon.do("GET", "/locations", nil); r.Status != 401 {
		t.Fatalf("places before sign-in: %d", r.Status)
	}

	admin := e.login(personaEmail("company_admin"), DemoPassword)
	admin.openDownloads() // item 3: this test is not about the approval gate (default on since 11 Dec 2026)
	if r := admin.do("GET", "/me", nil); r.Status != 200 {
		t.Fatalf("me: %d %s", r.Status, r.Body)
	}
	locs := admin.do("GET", "/locations", nil).json(t)["locations"].([]any)
	if len(locs) == 0 {
		t.Fatal("demo client has no place")
	}
	ds := admin.sample()
	body := map[string]any{"dataset_id": ds, "period_from": "2026-09", "period_to": "2026-09"}
	if r := admin.do("POST", "/applicability", body); r.Status != 200 {
		t.Fatalf("applicability: %d %s", r.Status, r.Body)
	}
	created := admin.do("POST", "/bundles", body)
	if created.Status != 202 {
		t.Fatalf("start registers: %d %s", created.Status, created.Body)
	}
	id := created.json(t)["id"].(string)
	done := admin.waitBundle(id)
	if done["status"] != "done" && done["status"] != "partial" {
		t.Fatalf("register run %s: %v", id, done["status"])
	}
	items, _ := done["items"].([]any)
	if len(items) == 0 {
		t.Fatal("no register was produced")
	}
	first := items[0].(map[string]any)
	if first["status"] != "done" {
		t.Fatalf("first register %v", first["status"])
	}
	if r := admin.do("GET", "/bundles/"+id+"/items/1.pdf", nil); r.Status != 200 || len(r.Body) == 0 {
		t.Fatalf("pdf: %d %d bytes", r.Status, len(r.Body))
	}
	t.Logf("place %s, dataset %s, run %s, registers %d, first %s", locs[0].(map[string]any)["name"], ds, id, len(items), first["format_id"])
}
