package platform

import (
	"bytes"
	"encoding/json"
	"io"
	"net/url"
	"strings"
	"testing"
)

// doTab sends JSON as c.do does, from a browser tab pinned to client
// (X-Records-Client).
func (c *client) doTab(client, method, path string, body any) resp {
	c.e.t.Helper()
	var rd io.Reader
	ct := ""
	if body != nil {
		b, _ := json.Marshal(body)
		rd, ct = bytes.NewReader(b), "application/json"
	}
	h := map[string]string{clientHeader: client}
	if c.csrf != "" {
		h["X-CSRF-Token"] = c.csrf
	}
	return c.raw(method, path, rd, ct, h)
}

// consultantClients signs in to the consultant demo and returns the ids of
// its two active clients.
func consultantClients(t *testing.T) (*testEnv, string, string) {
	t.Helper()
	e := seeded(t)
	adm := e.login(ConsultantDemoPersonas[0].Email, DemoPassword)
	ids := map[string]string{}
	for _, x := range orgTestItems(t, adm.do("GET", "/clients", nil)) {
		c := x["client"].(map[string]any)
		ids[c["name"].(string)] = c["id"].(string)
	}
	textiles, retail := ids["Synthetic Textiles Pvt Ltd"], ids["Synthetic Retail Ltd"]
	if textiles == "" || retail == "" {
		t.Fatalf("demo clients %v", ids)
	}
	return e, textiles, retail
}

func ctxEntity(t *testing.T, r resp) string {
	t.Helper()
	if r.Status != 200 {
		t.Fatalf("context %d %s", r.Status, r.Body)
	}
	return r.json(t)["context"].(map[string]any)["entity_id"].(string)
}

// locIDs lists the location ids in the caller's scope.
func locIDs(t *testing.T, r resp) []string {
	t.Helper()
	var out []string
	for _, x := range r.json(t)["locations"].([]any) {
		out = append(out, x.(map[string]any)["id"].(string))
	}
	if len(out) == 0 {
		t.Fatal("no location in scope")
	}
	return out
}

// onlyDataset is the one dataset in the caller's client and one of its periods.
func onlyDataset(t *testing.T, r resp) (string, string) {
	t.Helper()
	ds := r.json(t)["datasets"].([]any)
	if len(ds) != 1 {
		t.Fatalf("datasets in scope: %d", len(ds))
	}
	d := ds[0].(map[string]any)
	ps, _ := d["periods"].([]any)
	if len(ps) == 0 {
		t.Fatalf("dataset without periods %v", d)
	}
	return d["id"].(string), ps[len(ps)-1].(string)
}

// Two sign-ins of the same user choose different clients. Each keeps its own
// client, and registers for the chosen client are not refused out_of_scope.
func TestWorkContextIsPerSession(t *testing.T) {
	e, textiles, retail := consultantClients(t)
	a := e.login(ConsultantDemoPersonas[0].Email, DemoPassword)
	b := e.login(ConsultantDemoPersonas[0].Email, DemoPassword)
	orgMustStatus(t, a.do("PUT", "/me/context", map[string]any{"entity_id": textiles}), 200, "A chooses textiles")
	dsA, perA := onlyDataset(t, a.do("GET", "/datasets", nil))
	locA := locIDs(t, a.do("GET", "/locations", nil))
	orgMustStatus(t, b.do("PUT", "/me/context", map[string]any{"entity_id": retail}), 200, "B chooses retail")

	if got := ctxEntity(t, a.do("GET", "/me/context", nil)); got != textiles {
		t.Fatalf("session A moved to %s after session B chose retail", got)
	}
	if got := ctxEntity(t, b.do("GET", "/me/context", nil)); got != retail {
		t.Fatalf("session B on %s", got)
	}
	// The screen sends the client's locations, as it did for the Packfora run.
	body := map[string]any{"dataset_id": dsA, "period_from": perA, "period_to": perA, "location_ids": locA}
	if r := a.do("POST", "/applicability", body); r.Status != 200 {
		t.Fatalf("applicability for A's client after B switched: %d %s", r.Status, r.Body)
	}
	if r := a.do("POST", "/billing/credits/estimate", body); r.Status == 403 {
		t.Fatalf("credits estimate for A's client refused: %s", r.Body)
	}
	// B, on retail, really is scoped to retail: A's textiles dataset is not visible.
	dsB, _ := onlyDataset(t, b.do("GET", "/datasets", nil))
	if dsB == dsA {
		t.Fatal("B sees A's dataset")
	}
	// A new sign-in starts on the last client chosen (retail), and has its own copy.
	c := e.login(ConsultantDemoPersonas[0].Email, DemoPassword)
	if got := ctxEntity(t, c.do("GET", "/me/context", nil)); got != retail {
		t.Fatalf("new sign-in starts on %s, want the last choice", got)
	}
	orgMustStatus(t, a.do("PUT", "/me/context", map[string]any{"entity_id": textiles}), 200, "A again")
	if got := ctxEntity(t, c.do("GET", "/me/context", nil)); got != retail {
		t.Fatalf("session C moved to %s", got)
	}
	// Signing out removes the session's own context.
	hashA := a.sessionHash(t)
	if hashA == "" {
		t.Fatal("no session cookie")
	}
	if r := a.do("POST", "/auth/logout", nil); r.Status != 200 && r.Status != 204 {
		t.Fatalf("logout %d", r.Status)
	}
	fs := e.srv.repo.(*FileStore)
	fs.mu.RLock()
	for _, x := range fs.st.Org2.Contexts {
		if x.Session == hashA {
			t.Error("context of the ended session is still stored")
		}
	}
	fs.mu.RUnlock()
}

// Two tabs of one session work on different clients through X-Records-Client.
func TestWorkContextPerTabHeader(t *testing.T) {
	e, textiles, retail := consultantClients(t)
	s := e.login(ConsultantDemoPersonas[0].Email, DemoPassword)
	orgMustStatus(t, s.do("PUT", "/me/context", map[string]any{"entity_id": textiles}), 200, "session on textiles")
	dsT, perT := onlyDataset(t, s.doTab(textiles, "GET", "/datasets", nil))
	dsR, perR := onlyDataset(t, s.doTab(retail, "GET", "/datasets", nil))
	if dsT == dsR {
		t.Fatal("both tabs see the same dataset")
	}
	if got := ctxEntity(t, s.doTab(retail, "GET", "/me/context", nil)); got != retail {
		t.Fatalf("retail tab context %s", got)
	}
	if got := ctxEntity(t, s.doTab(textiles, "GET", "/me/context", nil)); got != textiles {
		t.Fatalf("textiles tab context %s", got)
	}
	locT, locR := locIDs(t, s.doTab(textiles, "GET", "/locations", nil)), locIDs(t, s.doTab(retail, "GET", "/locations", nil))
	for _, c := range []struct {
		tab, ds, per string
		locs         []string
	}{{retail, dsR, perR, locR}, {textiles, dsT, perT, locT}} {
		if r := s.doTab(c.tab, "POST", "/applicability", map[string]any{"dataset_id": c.ds, "period_from": c.per, "period_to": c.per, "location_ids": c.locs}); r.Status != 200 {
			t.Fatalf("applicability in tab %s: %d %s", c.tab, r.Status, r.Body)
		}
	}
	// The other tab's locations are still out of scope in this tab.
	if r := s.doTab(textiles, "POST", "/applicability", map[string]any{"dataset_id": dsR, "period_from": perR, "period_to": perR, "location_ids": locR}); r.Status != 403 {
		t.Fatalf("textiles tab ran retail's locations: %d", r.Status)
	}
	// A location added in the retail tab is saved under retail, not textiles.
	loc := s.doTab(retail, "POST", "/locations", map[string]any{"name": "Retail tab store (synthetic)", "state": "Karnataka", "city": "Mysuru", "establishment_types": []string{"shop"}})
	if loc.Status != 201 && loc.Status != 200 {
		t.Fatalf("add location %d %s", loc.Status, loc.Body)
	}
	m := loc.json(t)
	if l, ok := m["location"].(map[string]any); ok {
		m = l
	}
	if m["entity_id"] != retail {
		t.Fatalf("location saved under %v, want the tab's client %s", m["entity_id"], retail)
	}
	// The session's own client did not move.
	if got := ctxEntity(t, s.do("GET", "/me/context", nil)); got != textiles {
		t.Fatalf("session context moved to %s", got)
	}
	// A tab naming a client that does not exist is not found (staging
	// spot-check t39 item 3; it used to fall back to "choose a client").
	r := s.doTab("ent_not_mine", "POST", "/validations", map[string]any{"dataset_id": dsT, "periods": []string{perT}})
	if r.Status != 404 || !strings.Contains(string(r.Body), "not_found") {
		t.Fatalf("unknown tab client: %d %s", r.Status, r.Body)
	}
}

// sessionHash is the stored key of the client's session cookie.
func (c *client) sessionHash(t *testing.T) string {
	t.Helper()
	u, _ := url.Parse(c.e.http.URL + "/api/v2/")
	for _, k := range c.c.Jar.Cookies(u) {
		if k.Name == sessionCookie {
			return hashSessionID(k.Value)
		}
	}
	return ""
}
