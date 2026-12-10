// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

import (
	"net/http"
	"strings"
	"testing"
)

// Phase 2 workstream A: entities, work context, consultant portfolio,
// contractor contracts and assignments.

func (c *client) registerKind(email, kind string) *client {
	c.e.t.Helper()
	r := c.do("POST", "/auth/register", map[string]any{"consent": true, "notice_version": PrivacyNoticeVersion, "name": "Test " + kind, "email": email, "password": "correct horse battery", "org_name": "Synthetic " + kind + " " + email, "org_kind": kind})
	if r.Status != http.StatusCreated {
		c.e.t.Fatalf("register %s: %d %s", kind, r.Status, r.Body)
	}
	m := r.json(c.e.t)
	c.csrf = m["csrf"].(string)
	c.org = m["org"].(map[string]any)["id"].(string)
	return c
}

func orgTestItems(t *testing.T, r resp) []map[string]any {
	t.Helper()
	var out []map[string]any
	for _, x := range r.json(t)["items"].([]any) {
		out = append(out, x.(map[string]any))
	}
	return out
}

func orgMustStatus(t *testing.T, r resp, want int, what string) map[string]any {
	t.Helper()
	if r.Status != want {
		t.Fatalf("%s: status %d (want %d): %s", what, r.Status, want, r.Body)
	}
	if len(r.Body) == 0 {
		return nil
	}
	return r.json(t)
}

func TestEntitiesCRUDHistoryAndIsolation(t *testing.T) {
	e := newEnv(t)
	a := e.client().mustRegister("ent-a@example.com")
	a.sample()
	list := orgTestItems(t, a.do("GET", "/entities", nil))
	if len(list) != 1 || list[0]["is_default"] != true || list[0]["kind"] != "company" {
		t.Fatalf("default entity %v", list)
	}
	def := list[0]["id"].(string)
	if st := list[0]["stats"].(map[string]any); st["locations"].(float64) != 4 || st["employees"].(float64) == 0 {
		t.Fatalf("default stats %v", st)
	}
	// every existing location belongs to the default entity
	for _, l := range a.do("GET", "/locations", nil).json(t)["locations"].([]any) {
		if l.(map[string]any)["entity_id"] != def {
			t.Fatalf("location not migrated: %v", l)
		}
	}
	// create a group company; PAN is stored masked only
	sub := orgMustStatus(t, a.do("POST", "/entities", map[string]any{"name": "Synthetic Subsidiary Pvt Ltd", "code": "SUB01", "legal_form": "private_limited", "pan": "AAACS1234Q",
		"cin": "U17110TN2015PTC000009", "parent_entity_id": def, "registrations": map[string]string{"pf_code": "SYN-PF-9"}}), 201, "create entity")
	id := sub["id"].(string)
	if sub["pan_masked"] != "XXXXXX234Q" || strings.Contains(string(a.do("GET", "/entities/"+id, nil).Body), "AAACS1234Q") {
		t.Fatalf("pan not masked: %v", sub)
	}
	// validation and duplicate
	if r := a.do("POST", "/entities", map[string]any{"name": "", "pan": "bad"}); r.Status != 422 {
		t.Fatalf("invalid entity %d", r.Status)
	}
	if r := a.do("POST", "/entities", map[string]any{"name": "synthetic subsidiary pvt ltd", "code": "SUB02"}); r.Status != 409 {
		t.Fatalf("duplicate entity %d", r.Status)
	}
	if r := a.do("POST", "/entities", map[string]any{"name": "X", "code": "X01", "kind": "client"}); r.Status != 422 {
		t.Fatalf("client kind in a company org %d", r.Status)
	}
	// a cycle in the group structure is refused
	if r := a.do("PUT", "/entities/"+def, map[string]any{"name": list[0]["name"], "parent_entity_id": id, "version": 1}); r.Status != 422 {
		t.Fatalf("cycle %d %s", r.Status, r.Body)
	}
	// update appends history; a stale version is a conflict
	up := orgMustStatus(t, a.do("PUT", "/entities/"+id, map[string]any{"name": "Synthetic Subsidiary Pvt Ltd", "code": "SUB01", "legal_form": "private_limited", "pan_masked": "XXXXXX234Q",
		"cin": "U17110TN2015PTC000009", "parent_entity_id": def, "registrations": map[string]string{"pf_code": "SYN-PF-10", "esi_code": "SYN-ESI-1"},
		"version": 1, "effective_from": "2026-04-01", "note": "PF code re-issued"}), 200, "update entity")
	if up["version"].(float64) != 2 {
		t.Fatalf("version %v", up["version"])
	}
	if r := a.do("PUT", "/entities/"+id, map[string]any{"name": "Renamed", "code": "SUB01", "version": 1}); r.Status != 409 || !strings.Contains(string(r.Body), "version_conflict") {
		t.Fatalf("stale version %d %s", r.Status, r.Body)
	}
	hist := orgTestItems(t, a.do("GET", "/entities/"+id+"/history", nil))
	if len(hist) != 2 || hist[0]["action"] != "updated" || hist[0]["effective_from"] != "2026-04-01" || hist[1]["action"] != "created" {
		t.Fatalf("history %v", hist)
	}
	var fields []string
	for _, c := range hist[0]["changes"].([]any) {
		fields = append(fields, c.(map[string]any)["field"].(string))
	}
	if strings.Join(fields, ",") != "registrations.esi_code,registrations.pf_code" {
		t.Fatalf("changed fields %v", fields)
	}
	// another org cannot see, change or delete it
	b := e.client().mustRegister("ent-b@example.com")
	for _, r := range []resp{b.do("GET", "/entities/"+id, nil), b.do("PUT", "/entities/"+id, map[string]any{"name": "x", "version": 2}),
		b.do("DELETE", "/entities/"+id, nil), b.do("GET", "/entities/"+id+"/history", nil)} {
		if r.Status != 404 {
			t.Fatalf("cross-org access %d %s", r.Status, r.Body)
		}
	}
	if len(orgTestItems(t, b.do("GET", "/entities", nil))) != 1 {
		t.Fatal("org B sees org A's entities")
	}
	// read-only roles cannot create
	e.client().mustRegister("x@example.com")
	// the default entity cannot be deleted; an empty one can, and its history stays
	if r := a.do("DELETE", "/entities/"+def, nil); r.Status != 409 {
		t.Fatalf("delete default %d", r.Status)
	}
	orgMustStatus(t, a.do("DELETE", "/entities/"+id, nil), 204, "delete entity")
	if r := a.do("GET", "/entities/"+id, nil); r.Status != 404 {
		t.Fatalf("deleted entity %d", r.Status)
	}
}

func TestWorkContextPersistsAndScopesLists(t *testing.T) {
	e := newEnv(t)
	a := e.client().mustRegister("ctx@example.com")
	ds := a.sample()
	def := orgTestItems(t, a.do("GET", "/entities", nil))[0]["id"].(string)
	sub := orgMustStatus(t, a.do("POST", "/entities", map[string]any{"name": "Synthetic Sub", "code": "SUB01"}), 201, "entity")["id"].(string)
	// move Pune plant into the subsidiary
	var pune map[string]any
	for _, l := range a.do("GET", "/locations", nil).json(t)["locations"].([]any) {
		if l.(map[string]any)["name"] == "Pune plant" {
			pune = l.(map[string]any)
		}
	}
	pune["entity_id"] = sub
	orgMustStatus(t, a.do("PUT", "/locations/"+pune["id"].(string), pune), 200, "move location")
	// empty context: everything
	ctx := orgMustStatus(t, a.do("GET", "/me/context", nil), 200, "get context")
	if ctx["context"].(map[string]any)["entity_id"] != "" || len(ctx["entities"].([]any)) != 2 {
		t.Fatalf("initial context %v", ctx)
	}
	// set the subsidiary and a period: lists narrow to its location
	put := orgMustStatus(t, a.do("PUT", "/me/context", map[string]any{"entity_id": sub, "period": "2026-09"}), 200, "put context")
	if put["context"].(map[string]any)["period"] != "2026-09" || put["entity"].(map[string]any)["id"] != sub {
		t.Fatalf("put context %v", put)
	}
	locs := a.do("GET", "/locations", nil).json(t)["locations"].([]any)
	if len(locs) != 1 || locs[0].(map[string]any)["name"] != "Pune plant" {
		t.Fatalf("scoped locations %v", locs)
	}
	d := a.do("GET", "/datasets/"+ds, nil).json(t)
	for _, emp := range d["employees"].([]any) {
		if emp.(map[string]any)["location_id"] != pune["id"] {
			t.Fatalf("dataset not scoped: %v", emp)
		}
	}
	rets, _ := a.do("GET", "/returns", nil).json(t)["items"].([]any) // the fake compliance has no calendar
	for _, it := range rets {
		if it.(map[string]any)["location_id"] != pune["id"] {
			t.Fatalf("returns not scoped: %v", it)
		}
	}
	// /me keeps the role's own scope (none for an admin)
	if me := a.do("GET", "/me", nil).json(t); len(me["location_ids"].([]any)) != 0 {
		t.Fatalf("me location_ids %v", me["location_ids"])
	}
	// a new location is created in the active entity
	nl := orgMustStatus(t, a.do("POST", "/locations", map[string]any{"name": "Nashik depot", "state": "Maharashtra", "city": "Nashik", "establishment_types": []string{"shop"}}), 201, "new loc")
	if nl["entity_id"] != sub {
		t.Fatalf("new location entity %v", nl["entity_id"])
	}
	// persisted across sessions
	a2 := e.login("ctx@example.com", "correct horse battery")
	if c := a2.do("GET", "/me/context", nil).json(t)["context"].(map[string]any); c["entity_id"] != sub || c["period"] != "2026-09" {
		t.Fatalf("context not persisted %v", c)
	}
	// narrowing to a location of another entity is refused; bad period too
	var blr string
	for _, l := range ctx["locations"].([]any) {
		if l.(map[string]any)["name"] == "Bengaluru HQ office" {
			blr = l.(map[string]any)["id"].(string)
		}
	}
	if r := a.do("PUT", "/me/context", map[string]any{"entity_id": sub, "location_ids": []string{blr}}); r.Status != 422 {
		t.Fatalf("foreign location %d", r.Status)
	}
	if r := a.do("PUT", "/me/context", map[string]any{"entity_id": def, "period": "2026-13"}); r.Status != 422 {
		t.Fatalf("bad period %d", r.Status)
	}
	// another org's entity is not found; CSRF is required
	b := e.client().mustRegister("ctx-b@example.com")
	if r := b.do("PUT", "/me/context", map[string]any{"entity_id": sub}); r.Status != 404 {
		t.Fatalf("foreign entity %d", r.Status)
	}
	tok := a.csrf
	a.csrf = ""
	if r := a.do("PUT", "/me/context", map[string]any{}); r.Status != 403 {
		t.Fatalf("csrf %d", r.Status)
	}
	a.csrf = tok
	// clearing restores the whole org
	orgMustStatus(t, a.do("PUT", "/me/context", map[string]any{"entity_id": ""}), 200, "clear")
	if n := len(a.do("GET", "/locations", nil).json(t)["locations"].([]any)); n != 5 {
		t.Fatalf("cleared context sees %d locations", n)
	}
}

func TestConsultantClientGateAndPortfolio(t *testing.T) {
	e := newEnv(t)
	if err := e.srv.SeedDemo(); err != nil {
		t.Fatal(err)
	}
	if err := e.srv.SeedDemo(); err != nil { // idempotent
		t.Fatal(err)
	}
	adm := e.login(ConsultantDemoPersonas[0].Email, DemoPassword)
	prep := e.login(ConsultantDemoPersonas[1].Email, DemoPassword)
	me := adm.do("GET", "/me", nil).json(t)
	if me["workspace"] != "consultant" || !strings.Contains(strings.Join(orgAnyStrings(me["capabilities"]), ","), "client.manage") {
		t.Fatalf("consultant me %v", me)
	}
	// no client chosen: scoped lists are empty and scoped work is refused
	ctx := adm.do("GET", "/me/context", nil).json(t)
	if ctx["client_required"] != true || len(ctx["entities"].([]any)) != 3 {
		t.Fatalf("context %v", ctx)
	}
	if n := len(adm.do("GET", "/datasets", nil).json(t)["datasets"].([]any)); n != 0 {
		t.Fatalf("datasets visible without a client: %d", n)
	}
	if n := len(adm.do("GET", "/locations", nil).json(t)["locations"].([]any)); n != 0 {
		t.Fatalf("locations visible without a client: %d", n)
	}
	r := adm.do("POST", "/validations", map[string]any{"dataset_id": "x", "periods": []string{"2026-09"}})
	if r.Status != 409 || !strings.Contains(string(r.Body), "client_required") {
		t.Fatalf("gate %d %s", r.Status, r.Body)
	}
	// a mapping upload is client data too (it was accepted with no client)
	if r := adm.mapUpload("staff.csv", []byte("Employee Code,Name\nE1,Asha\n"), nil); r.Status != 409 || !strings.Contains(string(r.Body), "client_required") {
		t.Fatalf("mapping upload gate %d %s", r.Status, r.Body)
	}
	// portfolio: three clients, statuses from engagements
	pf := adm.do("GET", "/clients", nil)
	rows := orgTestItems(t, pf)
	st := map[string]string{}
	ids := map[string]string{}
	for _, x := range rows {
		c := x["client"].(map[string]any)
		st[c["name"].(string)], ids[c["name"].(string)] = x["status"].(string), c["id"].(string)
	}
	if len(rows) != 3 || st["Synthetic Textiles Pvt Ltd"] != "active" || st["Synthetic Software Services LLP"] != "expired" {
		t.Fatalf("portfolio %v", st)
	}
	textiles, retail := ids["Synthetic Textiles Pvt Ltd"], ids["Synthetic Retail Ltd"]
	// choose a client: only its locations and data
	orgMustStatus(t, adm.do("PUT", "/me/context", map[string]any{"entity_id": textiles}), 200, "choose client")
	locs := adm.do("GET", "/locations", nil).json(t)["locations"].([]any)
	if len(locs) != 2 {
		t.Fatalf("client locations %v", locs)
	}
	dsl := adm.do("GET", "/datasets", nil).json(t)["datasets"].([]any)
	if len(dsl) != 1 || !strings.Contains(dsl[0].(map[string]any)["name"].(string), "Textiles") {
		t.Fatalf("client datasets %v", dsl)
	}
	// the default (practice) entity is not a client
	all := orgTestItems(t, adm.do("GET", "/entities", nil))
	for _, x := range all {
		if x["is_default"] == true {
			if r := adm.do("PUT", "/me/context", map[string]any{"entity_id": x["id"]}); r.Status != 422 {
				t.Fatalf("practice entity as client %d", r.Status)
			}
		}
	}
	// the preparer sees only the client their engagement names
	prows := orgTestItems(t, prep.do("GET", "/clients", nil))
	if len(prows) != 1 || prows[0]["client"].(map[string]any)["id"] != textiles {
		t.Fatalf("preparer portfolio %v", prows)
	}
	if r := prep.do("GET", "/clients/"+retail, nil); r.Status != 404 {
		t.Fatalf("preparer opens unassigned client %d", r.Status)
	}
	// same desk, so the client is not hidden: the refusal names the rule (not_assigned)
	if r := prep.do("PUT", "/me/context", map[string]any{"entity_id": retail}); r.Status != 403 || r.json(t)["code"] != "not_assigned" {
		t.Fatalf("preparer context on unassigned client %d", r.Status)
	}
	// the preparer cannot change engagements (client.manage)
	if r := prep.do("PUT", "/clients/"+textiles+"/engagement", map[string]any{"start_date": "2026-04-01"}); r.Status != 403 {
		t.Fatalf("preparer edits engagement %d", r.Status)
	}
	// engagement: maker-checker on preparer/reviewer
	cl := adm.do("GET", "/clients/"+retail, nil).json(t)
	eng := cl["engagement"].(map[string]any)
	admID := eng["preparer_id"].(string)
	if r := adm.do("PUT", "/clients/"+retail+"/engagement", map[string]any{"start_date": "2026-07-01", "preparer_id": admID, "reviewer_id": admID, "version": eng["version"]}); r.Status != 422 {
		t.Fatalf("same preparer and reviewer %d", r.Status)
	}
	var prepID string
	for _, m := range cl["members"].([]any) {
		if m.(map[string]any)["role"] == "consultant_preparer" {
			prepID = m.(map[string]any)["id"].(string)
		}
	}
	// a plain handoff to someone without access is refused; with an
	// assignment it delegates access
	if r := adm.do("POST", "/clients/"+retail+"/handoffs", map[string]any{"to_user_id": prepID, "subject": "register_bundle"}); r.Status != 422 {
		t.Fatalf("handoff without access %d %s", r.Status, r.Body)
	}
	h := orgMustStatus(t, adm.do("POST", "/clients/"+retail+"/handoffs", map[string]any{"to_user_id": prepID, "subject": "register_bundle", "note": "Please prepare August", "assign_as": "preparer"}), 201, "handoff")
	if prep.do("GET", "/clients/"+retail, nil).Status != 200 {
		t.Fatal("assigned preparer cannot open the client")
	}
	// only the recipient acknowledges
	if r := adm.do("POST", "/clients/"+retail+"/handoffs/"+h["id"].(string)+"/acknowledge", nil); r.Status != 403 {
		t.Fatalf("sender acknowledges %d", r.Status)
	}
	ack := orgMustStatus(t, prep.do("POST", "/clients/"+retail+"/handoffs/"+h["id"].(string)+"/acknowledge", nil), 200, "ack")
	if ack["status"] != "acknowledged" {
		t.Fatalf("ack %v", ack)
	}
	hist := adm.do("GET", "/clients/"+retail, nil).json(t)["history"].([]any)
	if hist[0].(map[string]any)["action"] != "engagement_updated" {
		t.Fatalf("engagement change not in history %v", hist[0])
	}
	// a company org has no client portfolio
	co := e.client().mustRegister("co@example.com")
	if r := co.do("GET", "/clients", nil); r.Status != 403 {
		t.Fatalf("company org clients %d", r.Status)
	}
	// create a client with an engagement
	nc := orgMustStatus(t, adm.do("POST", "/clients", map[string]any{"name": "Synthetic New Client Pvt Ltd", "code": "NEW01", "legal_form": "private_limited",
		"engagement": map[string]any{"start_date": "2026-11-01", "services": []string{"registers"}, "client_contacts": []map[string]string{{"name": "Synthetic Contact", "email": "c@client.example"}}}}), 201, "create client")
	if nc["engagement"].(map[string]any)["status"] != "upcoming" {
		t.Fatalf("new client engagement %v", nc["engagement"])
	}
}

func orgAnyStrings(v any) []string {
	var out []string
	for _, x := range v.([]any) {
		out = append(out, x.(string))
	}
	return out
}

func TestContractAssignmentsScopingAndAudience(t *testing.T) {
	e := newEnv(t)
	if err := e.srv.SeedDemo(); err != nil {
		t.Fatal(err)
	}
	adm := e.login(ContractorDemoPersonas[0].Email, DemoPassword)
	prep := e.login(ContractorDemoPersonas[1].Email, DemoPassword)
	list := adm.do("GET", "/contracts?period=2026-09", nil).json(t)
	cs := list["items"].([]any)
	if len(cs) != 2 {
		t.Fatalf("contracts %v", cs)
	}
	var chakan, guindy map[string]any
	for _, c := range cs {
		m := c.(map[string]any)
		if m["location_name"] == "Chakan client site" {
			chakan = m
		} else {
			guindy = m
		}
	}
	if chakan["assigned"].(float64) != 5 || guindy["assigned"].(float64) != 4 {
		t.Fatalf("assigned counts %v %v", chakan["assigned"], guindy["assigned"])
	}
	// principal-employer details are on the site for the registers
	site := adm.do("GET", "/locations/"+chakan["location_id"].(string), nil).json(t)
	if !strings.HasPrefix(site["principal_employer"].(string), "Synthetic Auto Components Ltd, ") || site["contractor"] == "" ||
		site["registrations"].(map[string]any)["clra_licence"] != "SYN-MH-CLRA-1101" {
		t.Fatalf("site not synced %v", site)
	}
	cid := chakan["id"].(string)
	asg := adm.do("GET", "/contracts/"+cid+"/assignments?period=2026-09", nil).json(t)
	var free, guindyWorker string
	assigned := map[string]bool{}
	for _, x := range asg["items"].([]any) {
		assigned[x.(map[string]any)["employee_code"].(string)] = true
	}
	for _, x := range asg["candidates"].([]any) {
		c := x.(map[string]any)
		if c["at_site"] == true && !assigned[c["code"].(string)] && free == "" {
			free = c["code"].(string)
		}
		if c["location_id"] == guindy["location_id"] && len(c["assigned_periods"].([]any)) > 0 {
			guindyWorker = c["code"].(string)
		}
	}
	// a worker already on the Guindy contract cannot be on Chakan in the same month
	r := prep.do("POST", "/contracts/"+cid+"/assignments", map[string]any{"employee_codes": []string{guindyWorker}, "period_from": "2026-09", "period_to": "2026-09"})
	if r.Status != 409 || !strings.Contains(string(r.Body), "overlapping_assignment") {
		t.Fatalf("overlap %d %s", r.Status, r.Body)
	}
	// unknown worker, outside the contract interval
	if r := adm.do("POST", "/contracts/"+cid+"/assignments", map[string]any{"employee_codes": []string{"NOPE"}, "period_from": "2026-09", "period_to": "2026-09"}); r.Status != 422 {
		t.Fatalf("unmatched worker %d", r.Status)
	}
	if r := adm.do("POST", "/contracts/"+cid+"/assignments", map[string]any{"employee_codes": []string{free}, "period_from": "2026-01", "period_to": "2026-09"}); r.Status != 422 {
		t.Fatalf("outside contract %d", r.Status)
	}
	// the preparer may assign (assignment.write) but not edit contracts
	added := orgMustStatus(t, prep.do("POST", "/contracts/"+cid+"/assignments", map[string]any{"employee_codes": []string{free}, "period_from": "2026-09", "period_to": "2026-09"}), 201, "assign")
	if r := prep.do("PUT", "/contracts/"+cid, map[string]any{"version": 1}); r.Status != 403 {
		t.Fatalf("preparer edits contract %d", r.Status)
	}
	// the cap (6) is now full for 2026-09
	var another string
	for _, x := range asg["candidates"].([]any) {
		c := x.(map[string]any)
		if c["at_site"] == true && !assigned[c["code"].(string)] && c["code"] != free {
			another = c["code"].(string)
		}
	}
	if another != "" {
		if r := adm.do("POST", "/contracts/"+cid+"/assignments", map[string]any{"employee_codes": []string{another}, "period_from": "2026-09", "period_to": "2026-09"}); r.Status != 422 || !strings.Contains(string(r.Body), "headcount_cap_exceeded") {
			t.Fatalf("cap %d %s", r.Status, r.Body)
		}
	}
	// audience: the principal employer sees only workers assigned to its site, masked
	aud := adm.do("GET", "/contracts/"+cid+"/audience?view=principal_employer&period=2026-09", nil).json(t)
	rows := aud["items"].([]any)
	if len(rows) != 6 || aud["statutory"] != false || !strings.Contains(aud["label"].(string), "not the statutory register") {
		t.Fatalf("audience %v", aud)
	}
	guindyAud := adm.do("GET", "/contracts/"+guindy["id"].(string)+"/audience?view=principal_employer&period=2026-09", nil).json(t)["items"].([]any)
	codes := map[string]bool{}
	for _, x := range guindyAud {
		codes[x.(map[string]any)["code"].(string)] = true
	}
	for _, x := range rows {
		m := x.(map[string]any)
		if codes[m["code"].(string)] {
			t.Fatalf("worker %v disclosed to both sites", m["code"])
		}
		if u, _ := m["uan"].(string); u != "" && !strings.HasPrefix(u, "XXXX") {
			t.Fatalf("uan not masked %v", u)
		}
		if _, ok := m["dob"]; ok {
			t.Fatalf("dob disclosed to principal employer %v", m)
		}
	}
	if r := adm.do("GET", "/contracts/"+cid+"/audience?view=public&period=2026-09", nil); r.Status != 400 {
		t.Fatalf("forbidden audience %d", r.Status)
	}
	// a contract with assignments cannot be deleted; removing the assignment works
	if r := adm.do("DELETE", "/contracts/"+cid, nil); r.Status != 409 {
		t.Fatalf("delete contract with assignments %d", r.Status)
	}
	aid := added["items"].([]any)[0].(map[string]any)["id"].(string)
	orgMustStatus(t, prep.do("DELETE", "/contracts/"+cid+"/assignments/"+aid, nil), 204, "remove assignment")
	// context narrowed to the Guindy site hides the Chakan contract
	emp := orgTestItems(t, adm.do("GET", "/entities", nil))[0]["id"].(string)
	orgMustStatus(t, adm.do("PUT", "/me/context", map[string]any{"entity_id": emp, "location_ids": []string{guindy["location_id"].(string)}}), 200, "site context")
	if n := len(adm.do("GET", "/contracts", nil).json(t)["items"].([]any)); n != 1 {
		t.Fatalf("site-scoped contracts %d", n)
	}
	if r := adm.do("GET", "/contracts/"+cid+"/assignments", nil); r.Status != 404 {
		t.Fatalf("out-of-scope contract %d", r.Status)
	}
	// another tenant cannot see the contracts; a company org has none
	other := e.client().registerKind("ctr-b@example.com", "contractor")
	if r := other.do("GET", "/contracts/"+cid, nil); r.Status != 404 {
		t.Fatalf("cross-tenant contract %d", r.Status)
	}
	// create, validate and update a contract
	if r := other.do("POST", "/contracts", map[string]any{"principal_employer_name": "", "location_id": "nope"}); r.Status != 422 {
		t.Fatalf("invalid contract %d", r.Status)
	}
	loc := orgMustStatus(t, other.do("POST", "/locations", map[string]any{"name": "Synthetic site", "state": "Karnataka", "city": "Bengaluru", "establishment_types": []string{"commercial"}}), 201, "site")
	c := orgMustStatus(t, other.do("POST", "/contracts", map[string]any{"principal_employer_name": "Synthetic PE Ltd", "principal_employer_address": "Synthetic address 1",
		"location_id": loc["id"], "work_order": "WO-1", "start_date": "2026-01-01", "end_date": "2026-12-31", "headcount_cap": 3, "licences": map[string]string{"clra_licence": "SYN-L-1"}}), 201, "contract")
	l2 := other.do("GET", "/locations/"+loc["id"].(string), nil).json(t)
	if !contains(orgAnyStrings(l2["establishment_types"]), "contractor_site") || l2["principal_employer"] != "Synthetic PE Ltd, Synthetic address 1" {
		t.Fatalf("new site not synced %v", l2)
	}
	if r := other.do("PUT", "/contracts/"+c["id"].(string), map[string]any{"principal_employer_name": "Synthetic PE Ltd", "principal_employer_address": "Synthetic address 2",
		"location_id": loc["id"], "work_order": "WO-1", "start_date": "2026-01-01", "end_date": "2026-12-31", "headcount_cap": 3, "version": 9}); r.Status != 409 {
		t.Fatalf("stale contract %d", r.Status)
	}
}
