package platform

import (
	"testing"
)

// A consultant with many clients: the portfolio carries per-client return
// counts that add up to the totals, missing data stays unknown (null) until a
// bundle exists, and a second consultancy sees none of it.
func TestConsultantPortfolioStatsAndCrossFirmIsolation(t *testing.T) {
	e := newEnv(t)
	if err := e.srv.SeedDemo(); err != nil {
		t.Fatal(err)
	}
	adm := e.login(ConsultantDemoPersonas[0].Email, DemoPassword)
	pf := adm.do("GET", "/clients", nil).json(t)
	items := pf["items"].([]any)
	totals := pf["totals"].(map[string]any)
	var open, late float64
	ids := map[string]string{}
	for _, x := range items {
		row := x.(map[string]any)
		c := row["client"].(map[string]any)
		ids[c["name"].(string)] = c["id"].(string)
		st := row["stats"].(map[string]any)
		o, ok1 := st["open_returns"].(float64)
		l, ok2 := st["overdue_returns"].(float64)
		if pf["returns_available"] == true && (!ok1 || !ok2 || l > o) {
			t.Fatalf("per-client return counts %v", st)
		}
		if pf["returns_available"] != true && (st["open_returns"] != nil || st["overdue_returns"] != nil) {
			t.Fatalf("return counts without a returns calendar must be null, not 0: %v", st)
		}
		if v, ok := st["missing_facts"]; !ok || v != nil {
			t.Fatalf("missing_facts must be present and null before a bundle: %v", st)
		}
		open, late = open+o, late+l
	}
	if pf["returns_available"] == true && (totals["open_returns"] != open || totals["overdue_returns"] != late) {
		t.Fatalf("totals %v do not add up to the clients (%v open, %v overdue)", totals, open, late)
	}
	textiles := ids["Synthetic Textiles Pvt Ltd"]

	// a second consultancy
	other := e.client()
	r := other.do("POST", "/auth/register", map[string]any{"name": "Second Consultant", "email": "second.consultant@example.com", "password": "correct horse battery",
		"org_name": "Synthetic Second Consultancy LLP", "org_kind": "consultant"})
	m := orgMustStatus(t, r, 201, "register second consultancy")
	other.csrf = m["csrf"].(string)
	nc := orgMustStatus(t, other.do("POST", "/clients", map[string]any{"name": "Synthetic Second Client Pvt Ltd", "code": "SEC01", "legal_form": "private_limited",
		"engagement": map[string]any{"start_date": "2026-10-01", "services": []string{"registers"}}}), 201, "second client")
	sec := nc["client"].(map[string]any)["id"].(string)
	mine := other.do("GET", "/clients", nil).json(t)["items"].([]any)
	if len(mine) != 1 || mine[0].(map[string]any)["client"].(map[string]any)["id"] != sec {
		t.Fatalf("second consultancy portfolio %v", mine)
	}
	if r := other.do("GET", "/clients/"+textiles, nil); r.Status != 404 {
		t.Fatalf("second consultancy opens the first's client: %d", r.Status)
	}
	if r := other.do("PUT", "/me/context", map[string]any{"entity_id": textiles}); r.Status != 404 {
		t.Fatalf("second consultancy chooses the first's client: %d", r.Status)
	}
	if r := adm.do("GET", "/clients/"+sec, nil); r.Status != 404 {
		t.Fatalf("first consultancy opens the second's client: %d", r.Status)
	}
	if r := adm.do("PUT", "/me/context", map[string]any{"entity_id": sec}); r.Status != 404 {
		t.Fatalf("first consultancy chooses the second's client: %d", r.Status)
	}
	if n := len(adm.do("GET", "/clients", nil).json(t)["items"].([]any)); n != len(items) {
		t.Fatalf("first portfolio changed after another firm added a client: %d", n)
	}
}
