package platform

import "testing"

// With the header narrowed to one site, a site added for the same client
// (here in another state) stays in scope instead of "not found" /
// "outside your access".
func TestNewLocationStaysInNarrowedContext(t *testing.T) {
	e, textiles, _ := consultantClients(t)
	adm := e.login(ConsultantDemoPersonas[0].Email, DemoPassword)
	locs := locIDs(t, adm.doTab(textiles, "GET", "/locations", nil))
	if len(locs) == 0 {
		t.Fatal("textiles has no locations")
	}
	orgMustStatus(t, adm.do("PUT", "/me/context", map[string]any{"entity_id": textiles, "location_ids": []string{locs[0]}}), 200, "narrow")
	l := orgMustStatus(t, adm.do("POST", "/locations", map[string]any{"name": "New Delhi Branch", "state": "Delhi", "city": "New Delhi",
		"establishment_types": []string{"commercial"}}), 201, "add site")
	id := l["id"].(string)
	if r := adm.do("GET", "/locations/"+id, nil); r.Status != 200 {
		t.Fatalf("new site outside the narrowed context: %d %s", r.Status, r.Body)
	}
	found := false
	for _, x := range locIDs(t, adm.do("GET", "/locations", nil)) {
		found = found || x == id
	}
	if !found {
		t.Fatal("new site missing from the list")
	}
}
