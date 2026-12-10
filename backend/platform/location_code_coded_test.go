package platform

import (
	"strings"
	"testing"
)

// Re-test of staging 0413a6d (item 4): a profile PUT with an invalid code on a
// location that already has a code answered 200 and kept the old code. The
// code stays fixed once set, but a value sent with the edit is checked.
func TestProfilePutChecksCodeOnCodedLocation(t *testing.T) {
	e := newEnv(t)
	a := e.client().mustRegister("coded-put@example.com")
	r := a.do("POST", "/locations", map[string]any{"name": "Synthetic Works", "state": "Maharashtra", "city": "Pune", "pin": "411001",
		"establishment_types": []string{"factory"}})
	if r.Status != 201 {
		t.Fatalf("POST /locations: %d %s", r.Status, r.Body)
	}
	id := r.json(t)["id"].(string)
	put := func(code string) resp {
		body := map[string]any{"name": "Synthetic Works", "address": "1 Synthetic Road", "pin": "411001", "state": "Maharashtra", "city": "Pune",
			"district": "Pune", "establishment_types": []string{"factory"}, "headcount_band": "1-9"}
		if code != "-omit-" {
			body["code"] = code
		}
		return a.do("PUT", "/locations/"+id+"/profile", body)
	}
	if r := put("PNQ01"); r.Status != 200 {
		t.Fatalf("first code: %d %s", r.Status, r.Body)
	}
	for _, bad := range []string{"BAD CODE", "Z", "RT9#KA!", strings.Repeat("A", 24)} {
		r := put(bad)
		if r.Status != 422 || !strings.Contains(string(r.Body), "is not valid") {
			t.Errorf("bad code %q on a coded location: %d %s", bad, r.Status, r.Body)
		}
	}
	if r := put("PNQ02"); r.Status != 422 || !strings.Contains(string(r.Body), "fixed once set (PNQ01)") {
		t.Errorf("a different valid code: %d %s", r.Status, r.Body)
	}
	for _, ok := range []string{"pnq01", " PNQ01 ", "", "-omit-"} {
		if r := put(ok); r.Status != 200 {
			t.Errorf("code %q: %d %s", ok, r.Status, r.Body)
		}
	}
	got := a.do("GET", "/locations/"+id+"/profile", nil).json(t)["location"].(map[string]any)
	if code := got["profile"].(map[string]any)["code"]; code != "PNQ01" {
		t.Errorf("code now %v", code)
	}
}
