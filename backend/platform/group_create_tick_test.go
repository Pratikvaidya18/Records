package platform

import (
	"sort"
	"testing"
)

// Team gaps item 1 (9 Dec 2026): the right to create a group is tenant.create.
// The built-in holders are company, group, consultant and contractor
// administrators and the Karma vertical head (D1: keep). A custom role gets
// it only through the "Create a new group" tick, grp.create (D6).
func TestGroupCreateHoldersAndTick(t *testing.T) {
	var holders []string
	for id, d := range roleTable {
		if contains(d.Caps, "tenant.create") {
			holders = append(holders, id)
		}
	}
	sort.Strings(holders)
	want := []string{"company_admin", "consultant_admin", "contractor_admin", "group_admin", "karma_vertical_head"}
	for _, id := range want {
		if !contains(holders, id) {
			t.Fatalf("%s must hold tenant.create; holders %v", id, holders)
		}
	}
	for _, id := range []string{"company_user", "preparer", "consultant_preparer", "contractor_preparer"} {
		if contains(holders, id) {
			t.Fatalf("%s must not hold tenant.create", id)
		}
	}
	var row uamRow
	for _, r := range uamRows {
		if r.ID == "grp.create" {
			row = r
		}
	}
	if row.Label != "Create a new group" || row.Group != "Organisation" || len(row.Caps) != 1 || row.Caps[0] != "tenant.create" {
		t.Fatalf("grp.create row %+v", row)
	}
	if !ticksFromRole("consultant_admin")["grp.create"]["add"] {
		t.Fatal("consultant administrator template should start with grp.create ticked")
	}
	if ticksFromRole("preparer")["grp.create"] != nil {
		t.Fatal("preparer template must not tick grp.create")
	}
}

// A grant saved before grp.create existed and with every other tick on still
// counts as "every tick on".
func TestGrantSavedBeforeGroupTickKeepsAllOn(t *testing.T) {
	all := map[string]bool{}
	for _, a := range uamActions {
		all[a.ID] = true
	}
	g := uamGrant{Ticks: map[string]map[string]bool{}}
	for _, r := range uamRows {
		if r.ID != "grp.create" {
			g.Ticks[r.ID] = all
		}
	}
	a := &authCtx{caps: map[string]bool{}}
	(&Server{}).overlayTicks(a, g)
	if !a.can("tenant.create") || !a.can("policy.write") {
		t.Fatalf("all-on grant lost the whole product: tenant.create=%v", a.can("tenant.create"))
	}
}

// Through the API: a custom role with grp.create creates a group; without it
// POST /tenants is 403 forbidden naming tenant.create and GET /tenants says
// can_create:false.
func TestCustomRoleGroupCreateTick(t *testing.T) {
	e, _, _ := consultantClients(t)
	adm := e.login(ConsultantDemoPersonas[0].Email, DemoPassword)
	all := map[string]bool{"view": true, "add": true, "edit": true, "delete": true, "approve": true, "download": true, "export": true, "configure": true}
	mk := func(label, email string, ids ...string) *client {
		ticks := map[string]any{}
		for _, id := range ids {
			ticks[id] = all
		}
		cr := adm.do("PUT", "/uam/roles", map[string]any{"label": label, "ticks": ticks})
		if cr.Status != 200 {
			t.Fatalf("save role %s: %d %s", label, cr.Status, cr.Body)
		}
		rid := cr.json(t)["id"].(string)
		m := adm.do("POST", "/members", map[string]any{"name": label + " Person", "email": email, "initial_password": "Synthetic-Pass-0912!x", "role": rid})
		if m.Status != 201 {
			t.Fatalf("member %s: %d %s", label, m.Status, m.Body)
		}
		return e.login(email, "Synthetic-Pass-0912!x")
	}
	with := mk("Group founder", "grp-founder@example.invalid", "HOME01", "grp.create")
	without := mk("No groups", "no-groups@example.invalid", "HOME01", "ORG03")

	if l := with.do("GET", "/tenants", nil); l.Status != 200 || l.json(t)["can_create"] != true {
		t.Fatalf("with tick GET /tenants: %d %s", l.Status, l.Body)
	}
	if r := with.do("POST", "/tenants", map[string]any{"name": "Tick Created Group", "billing_mode": "tenant"}); r.Status != 201 {
		t.Fatalf("with tick POST /tenants: %d %s", r.Status, r.Body)
	}
	if l := without.do("GET", "/tenants", nil); l.Status != 200 || l.json(t)["can_create"] != false {
		t.Fatalf("without tick GET /tenants: %d %s", l.Status, l.Body)
	}
	r := without.do("POST", "/tenants", map[string]any{"name": "Should Not Exist", "billing_mode": "tenant"})
	if r.Status != 403 || r.json(t)["code"] != "forbidden" || r.json(t)["capability"] != "tenant.create" {
		t.Fatalf("without tick POST /tenants: %d %s", r.Status, r.Body)
	}
}
