package platform

import (
	"testing"

	"interim-registers/workforce"
)

// Staging 9 Dec 2026 ~17:37 IST: a location profile save dropped mw_zone
// from the stored profile while records.location kept it. A save that omits
// or blanks mw_zone keeps the zone; only clear_mw_zone removes it; the
// profile and the location never hold different zones.
func TestLocationProfileSaveKeepsMWZone(t *testing.T) {
	e := newEnv(t)
	a := e.client().mustRegister("zone-keep@example.com")
	r := a.do("POST", "/locations", map[string]any{"name": "Synthetic Works", "state": "Telangana", "city": "Hyderabad", "pin": "500001",
		"establishment_types": []string{"factory"}})
	if r.Status != 201 {
		t.Fatalf("POST /locations: %d %s", r.Status, r.Body)
	}
	id, orgID := r.json(t)["id"].(string), r.json(t)["org_id"].(string)
	put := func(zone any, clear bool) {
		t.Helper()
		body := map[string]any{"code": "HYD01", "name": "Synthetic Works", "address": "1 Synthetic Road", "pin": "500001", "state": "Telangana", "city": "Hyderabad",
			"establishment_types": []string{"factory"}}
		if zone != nil {
			body["mw_zone"] = zone
		}
		if clear {
			body["clear_mw_zone"] = true
		}
		if r := a.do("PUT", "/locations/"+id+"/profile", body); r.Status != 200 {
			t.Fatalf("profile PUT: %d %s", r.Status, r.Body)
		}
	}
	both := func(step, want string) {
		t.Helper()
		l, err := e.srv.repo.Location(orgID, id)
		if err != nil {
			t.Fatal(err)
		}
		profs, _ := e.srv.repo.LocationProfiles(orgID)
		if l.MWZone != want || profs[id].MWZone != want {
			t.Fatalf("%s: location zone %q, profile zone %q, want %q", step, l.MWZone, profs[id].MWZone, want)
		}
		got := a.do("GET", "/locations/"+id+"/profile", nil).json(t)["location"].(map[string]any)["profile"].(map[string]any)["mw_zone"]
		if (want == "" && got != nil && got != "") || (want != "" && got != want) {
			t.Fatalf("%s: GET profile mw_zone %v want %q", step, got, want)
		}
	}
	put("Zone II", false)
	both("set on the profile", "Zone II")
	put(nil, false)
	both("profile save without mw_zone", "Zone II")
	put("", false)
	both("profile save with a blank mw_zone", "Zone II")
	// PUT /locations/{id} without mw_zone keeps it too
	l, _ := e.srv.repo.Location(orgID, id)
	body := map[string]any{"name": l.Name, "state": l.State, "city": l.City, "pin": l.PIN, "establishment_types": l.EstablishmentTypes}
	if r := a.do("PUT", "/locations/"+id, body); r.Status != 200 {
		t.Fatalf("PUT /locations: %d %s", r.Status, r.Body)
	}
	both("location save without mw_zone", "Zone II")
	// a zone changed on the location (form or upload) reaches the profile
	body["mw_zone"] = "Zone I"
	if r := a.do("PUT", "/locations/"+id, body); r.Status != 200 {
		t.Fatalf("PUT /locations: %d %s", r.Status, r.Body)
	}
	both("location save with a new zone", "Zone I")
	pu := &parsedUpload{locUpdates: map[string]locUpdate{id: {MWZone: "Zone III"}}}
	if ae := e.srv.applyLocationUpdates(&authCtx{Org: workforce.Org{ID: orgID}}, pu); ae != nil {
		t.Fatalf("upload update: %+v", ae)
	}
	both("upload sets the zone", "Zone III")
	// clearing is explicit
	put(nil, true)
	both("clear_mw_zone", "")
	put("Zone II", false)
	if r := a.do("PUT", "/locations/"+id+"?clear_mw_zone=1", body); r.Status != 200 {
		t.Fatalf("PUT /locations clear: %d %s", r.Status, r.Body)
	}
	delete(body, "mw_zone")
	both("PUT /locations?clear_mw_zone=1", "")
}

// keptMWZone: the rule in one place.
func TestKeptMWZone(t *testing.T) {
	for _, c := range []struct {
		prof, loc, sent string
		clear           bool
		want            string
	}{
		{"Zone I", "Zone I", "", false, "Zone I"},
		{"", "Zone I", "", false, "Zone I"},         // the staging case: profile lost it, location kept it
		{"Zone I", "", "", false, "Zone I"},         // older data with the zone only on the profile
		{"Zone I", "Zone II", "", false, "Zone II"}, // diverged: the location's zone (the one registers read) wins
		{"Zone I", "Zone I", "Zone A", false, "Zone A"},
		{"Zone I", "Zone I", "", true, ""},
	} {
		p, l := keptMWZone(c.prof, c.loc, c.sent, c.clear)
		if p != c.want || l != c.want {
			t.Errorf("%+v: got %q/%q", c, p, l)
		}
	}
}
