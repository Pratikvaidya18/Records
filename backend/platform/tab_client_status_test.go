package platform

import "testing"

// Staging spot-check t39 (item 3): a tab that names an unknown client in
// X-Records-Client got 200 with empty lists on /me/context, /locations,
// /datasets and /bundles. An unknown (or malformed) client id is 404
// not_found; a client the caller is not assigned to is 403
// not_assigned; anyone who may see the client still gets 200.
var tabClientPaths = []string{"/me/context", "/locations", "/datasets", "/bundles"}

func expectTabStatus(t *testing.T, who string, c *client, tab string, status int, code string) {
	t.Helper()
	for _, p := range tabClientPaths {
		r := c.doTab(tab, "GET", p, nil)
		if r.Status != status {
			t.Errorf("%s %s with client %q: %d %s, want %d", who, p, tab, r.Status, r.Body, status)
			continue
		}
		if code != "" && r.json(t)["code"] != code {
			t.Errorf("%s %s with client %q: code %v, want %s", who, p, tab, r.json(t)["code"], code)
		}
	}
}

func TestTabClientUnknownIs404UnassignedIs403(t *testing.T) {
	e, textiles, retail := consultantClients(t)
	adm := e.login(ConsultantDemoPersonas[0].Email, DemoPassword)
	prep := e.login(ConsultantDemoPersonas[1].Email, DemoPassword)

	for _, bogus := range []string{"ent_doesnotexist000", "../etc"} {
		expectTabStatus(t, "admin", adm, bogus, 404, "not_found")
		expectTabStatus(t, "preparer", prep, bogus, 404, "not_found")
	}
	// The preparer is named on Textiles only.
	expectTabStatus(t, "preparer", prep, retail, 403, "not_assigned")
	expectTabStatus(t, "preparer", prep, textiles, 200, "")
	// The administrator sees every client.
	expectTabStatus(t, "admin", adm, textiles, 200, "")
	expectTabStatus(t, "admin", adm, retail, 200, "")
	// No header, or an empty one, keeps the session's own context.
	for _, p := range tabClientPaths {
		if r := prep.do("GET", p, nil); r.Status != 200 {
			t.Errorf("preparer %s without a tab client: %d %s", p, r.Status, r.Body)
		}
		if r := prep.doTab("", "GET", p, nil); r.Status != 200 {
			t.Errorf("preparer %s with an empty tab client: %d %s", p, r.Status, r.Body)
		}
	}
	// A tab on an unknown client may still switch the session's client.
	if r := adm.doTab("ent_doesnotexist000", "PUT", "/me/context", map[string]any{"entity_id": textiles}); r.Status != 200 {
		t.Errorf("switch from a stale tab: %d %s", r.Status, r.Body)
	}
}

// Karma vertical head (Divya on staging): unknown client 404, her own
// desk's client 200.
func TestTabClientKarmaDeskVerticalHead(t *testing.T) {
	e := karmaDeskEnv(t)
	divya := e.login("divya@karmamgmt.com", testDeskPassword)
	r := divya.do("POST", "/clients", map[string]any{"name": "Synthetic Tab Check Pvt Ltd", "code": "TABCHK01", "legal_form": "private_limited", "state": "Maharashtra"})
	if r.Status != 201 {
		t.Fatalf("create client %d %s", r.Status, r.Body)
	}
	id, _ := r.json(t)["client"].(map[string]any)["id"].(string)
	if id == "" {
		t.Fatalf("no client id in %s", r.Body)
	}
	expectTabStatus(t, "vertical head", divya, "ent_doesnotexist000", 404, "not_found")
	expectTabStatus(t, "vertical head", divya, id, 200, "")
}
