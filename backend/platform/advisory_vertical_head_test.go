package platform

import (
	"strings"
	"testing"
)

func TestVerticalHeadHoldsAdvisoryRead(t *testing.T) {
	d, ok := effectiveRole(User{Role: "karma_vertical_head"}, "consultant")
	if !ok {
		t.Fatal("role missing")
	}
	for _, c := range []string{"advisory.read", "advisory.request", "delivery.read"} {
		if !contains(d.Caps, c) {
			t.Errorf("karma_vertical_head lacks %s", c)
		}
	}
}

// Divya's role reads the advisory report of a client. The paid-plan gate
// still applies: 402 before Premium, 200 after, never 403 forbidden.
func TestVerticalHeadReadsAdvisoryReport(t *testing.T) {
	e := seeded(t)
	adm := e.login(ConsultantDemoPersonas[0].Email, DemoPassword)
	const pw = "synthetic-vertical-head-pw"
	ph, err := hashPassword(pw)
	if err != nil {
		t.Fatal(err)
	}
	if err := e.srv.repo.PutUser(User{ID: newID("usr_"), OrgID: adm.org, Name: "Vertical Head (synthetic)", Email: "vh.synthetic@example.test", PasswordHash: ph, CreatedAt: e.srv.now(), Role: "karma_vertical_head"}); err != nil {
		t.Fatal(err)
	}
	vh := e.login("vh.synthetic@example.test", pw)
	var textiles string
	for _, x := range orgTestItems(t, vh.do("GET", "/clients", nil)) {
		if c := x["client"].(map[string]any); c["name"] == "Synthetic Textiles Pvt Ltd" {
			textiles = c["id"].(string)
		}
	}
	if textiles == "" {
		t.Fatal("vertical head sees no Synthetic Textiles client")
	}
	orgMustStatus(t, vh.do("PUT", "/me/context", map[string]any{"entity_id": textiles}), 200, "choose client")
	ds, per := onlyDataset(t, vh.do("GET", "/datasets", nil))
	q := "/advisory?dataset_id=" + ds + "&period=" + per

	gated := vh.do("GET", q, nil)
	if gated.Status == 403 {
		t.Fatalf("advisory forbidden for the vertical head: %s", gated.Body)
	}
	if gated.Status != 402 {
		t.Fatalf("advisory before Premium: %d %s (want the 402 plan gate)", gated.Status, gated.Body)
	}
	h := map[string]string{"X-CSRF-Token": adm.csrf, "Idempotency-Key": "adv-vh-1"}
	if r := adm.raw("POST", "/checkout", strings.NewReader(`{"plan_id":"premium","tier":"premium","months":1,"headcount":30}`), "application/json", h); r.Status != 201 {
		t.Fatalf("checkout %d %s", r.Status, r.Body)
	}
	r := vh.do("GET", q, nil)
	if r.Status != 200 {
		t.Fatalf("advisory on Premium: %d %s", r.Status, r.Body)
	}
	if m := r.json(t); m["label"] != "Advisory, not legal advice" {
		t.Fatalf("advisory body %v", m["label"])
	}
	p := vh.do("GET", "/advisory/report.pdf?dataset_id="+ds+"&period="+per, nil)
	if p.Status == 403 || p.Status == 402 {
		t.Fatalf("advisory PDF for the vertical head: %d %s", p.Status, p.Body)
	}
	t.Logf("advisory JSON 200; PDF %d (503 means no PDF engine in the test env)", p.Status)
}

// On the Karma desk itself Divya passes the capability check (the request
// then fails only for lack of a dataset, not with 403).
func TestKarmaDeskDivyaAdvisoryNotForbidden(t *testing.T) {
	e := karmaDeskEnv(t)
	d := e.login("divya@karmamgmt.com", testDeskPassword)
	r := d.do("GET", "/advisory?period=2026-09", nil)
	if r.Status == 403 {
		t.Fatalf("Divya advisory: 403 %s", r.Body)
	}
	t.Logf("Divya advisory without a dataset: %d %s", r.Status, r.Body)
}
