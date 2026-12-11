// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

import (
	"bytes"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"
)

func svcKarmaEmail(role string) string {
	for _, p := range KarmaDemoPersonas {
		if p.Role == role {
			return p.Email
		}
	}
	panic(role)
}

// acting sends a request as a Karma user inside the client org (E's header).
func (c *client) inClient(org, method, path string, body any) resp {
	c.e.t.Helper()
	var rd *bytes.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		rd = bytes.NewReader(b)
	} else {
		rd = bytes.NewReader(nil)
	}
	h := map[string]string{"X-Records-Acting-Org": org}
	if c.csrf != "" {
		h["X-CSRF-Token"] = c.csrf
	}
	ct := ""
	if body != nil {
		ct = "application/json"
	}
	return c.raw(method, path, rd, ct, h)
}

func svcStatus(t *testing.T, r resp, want int, what string) map[string]any {
	t.Helper()
	if r.Status != want {
		t.Fatalf("%s: %d %s", what, r.Status, r.Body)
	}
	if len(r.Body) == 0 || r.Body[0] != '{' {
		return nil
	}
	return r.json(t)
}

func svcKarmaOrgID(t *testing.T, e *testEnv) string {
	u, err := e.srv.repo.UserByEmail(svcKarmaEmail("karma_manager"))
	if err != nil {
		t.Fatal(err)
	}
	return u.OrgID
}

func TestServiceRequestCaseLifecycleUnderGrant(t *testing.T) {
	e := seeded(t)
	admin := e.login(personaEmail("company_admin"), DemoPassword)
	auditor := e.login(personaEmail("auditor"), DemoPassword)
	mgr := e.login(svcKarmaEmail("karma_manager"), DemoPassword)
	op := e.login(svcKarmaEmail("karma_operator"), DemoPassword)
	client := admin.org
	karma := svcKarmaOrgID(t, e)

	// /me: the Karma workspace and capabilities
	me := svcStatus(t, op.do("GET", "/me", nil), 200, "me")
	if me["workspace"] != "karma" || me["org_kind"] != "karma" {
		t.Fatalf("operator me %v", me)
	}

	// validation, auditor denied, then a request
	svcStatus(t, admin.do("POST", "/service/requests", map[string]any{"type": "nope", "notes": "x"}), 422, "bad request")
	svcStatus(t, auditor.do("POST", "/service/requests", map[string]any{"type": "prepare_returns", "notes": "please help"}), 403, "auditor request")
	svcStatus(t, mgr.do("POST", "/service/requests", map[string]any{"type": "advisory", "notes": "karma asking itself"}), 403, "karma request")
	req := svcStatus(t, admin.do("POST", "/service/requests", map[string]any{"type": "prepare_returns", "title": "Half-yearly CLRA return",
		"notes": "Please prepare the CLRA half-yearly return for Chennai.", "subject": map[string]any{"period": "2026-06"}}), 201, "create request")
	id := req["id"].(string)
	if req["status"] != "new" || req["reference"] != "SR-0001" {
		t.Fatalf("request %v", req)
	}

	// queue: manager sees it with counts; operator sees nothing yet
	q := svcStatus(t, mgr.do("GET", "/service/cases", nil), 200, "queue")
	counts := q["counts"].(map[string]any)
	if len(q["items"].([]any)) != 1 || counts["unassigned"].(float64) != 1 || counts["open"].(float64) != 1 {
		t.Fatalf("manager queue %v", q)
	}
	if q := svcStatus(t, op.do("GET", "/service/cases", nil), 200, "op queue"); len(q["items"].([]any)) != 0 {
		t.Fatalf("operator sees unassigned cases: %v", q["items"])
	}
	svcStatus(t, op.do("GET", "/service/cases/"+id, nil), 404, "operator opens unassigned case")
	svcStatus(t, op.do("POST", "/service/cases/bulk", map[string]any{"ids": []string{id}, "action": "triage"}), 403, "operator bulk")

	// bulk triage, then assign
	b := svcStatus(t, mgr.do("POST", "/service/cases/bulk", map[string]any{"ids": []string{id}, "action": "triage"}), 200, "bulk triage")
	if b["done"].(float64) != 1 {
		t.Fatalf("bulk %v", b)
	}
	staff := svcStatus(t, mgr.do("GET", "/service/staff", nil), 200, "staff")["items"].([]any)
	var opID string
	for _, s := range staff {
		if s.(map[string]any)["role"] == "karma_operator" {
			opID = s.(map[string]any)["id"].(string)
		}
	}
	c := svcStatus(t, mgr.do("POST", "/service/cases/"+id+"/assign", map[string]any{"assignee_id": opID, "note": "Chennai returns"}), 200, "assign")
	if c["assignee_id"] != opID || len(c["handoffs"].([]any)) != 1 {
		t.Fatalf("assign %v", c)
	}

	// no grant: the operator cannot act in the client workspace or attach
	c = svcStatus(t, op.do("GET", "/service/cases/"+id, nil), 200, "op case")
	if c["grant"] != nil || c["can"].(map[string]any)["enter_workspace"] != false {
		t.Fatalf("case shows grant without one: %v", c["grant"])
	}
	if r := op.inClient(client, "GET", "/datasets", nil); r.Status != 403 || !strings.Contains(string(r.Body), "no_active_grant") {
		t.Fatalf("acting without grant: %d %s", r.Status, r.Body)
	}
	svcStatus(t, op.do("POST", "/service/cases/"+id+"/attachments", map[string]any{"kind": "bundle", "ref_id": "bdl_000000000000000000000000"}), 403, "attach without grant")

	// work: in progress, ask the client, client replies
	svcStatus(t, op.do("POST", "/service/cases/"+id+"/status", map[string]any{"status": "in_progress"}), 200, "start")
	svcStatus(t, op.do("POST", "/service/cases/"+id+"/notes", map[string]any{"text": "Internal: check contractor licence", "internal": true}), 200, "internal note")
	svcStatus(t, op.do("POST", "/service/cases/"+id+"/request-info", map[string]any{"text": "Please grant Karma prepare access for two hours."}), 200, "request info")
	cv := svcStatus(t, admin.do("GET", "/service/requests/"+id, nil), 200, "client view")
	if cv["status"] != "waiting_client" || strings.Contains(string(svcJSON(cv["timeline"])), "Internal: check") {
		t.Fatalf("client view leaks internal note or wrong status: %v", cv["status"])
	}
	cv = svcStatus(t, admin.do("POST", "/service/requests/"+id+"/reply", map[string]any{"text": "Access granted for two hours."}), 200, "reply")
	if cv["status"] != "in_progress" {
		t.Fatalf("reply did not resume: %v", cv["status"])
	}

	// the client admin grants prepare access for 2 hours (E's API)
	g := svcStatus(t, admin.do("POST", "/support/grants", map[string]any{"grantee_org_id": karma, "scope": "prepare", "hours": 2, "reason": "Karma prepares the CLRA return"}), 201, "grant")
	_ = g
	c = svcStatus(t, op.do("GET", "/service/cases/"+id, nil), 200, "op case with grant")
	if c["grant"] == nil || c["can"].(map[string]any)["enter_workspace"] != true || c["client_context"].(map[string]any)["datasets"] == nil {
		t.Fatalf("grant not reflected: %v %v", c["grant"], c["client_context"])
	}
	ds := svcStatus(t, op.inClient(client, "GET", "/datasets", nil), 200, "acting datasets")["datasets"].([]any)
	dsID := ds[0].(map[string]any)["id"].(string)
	br := svcStatus(t, op.inClient(client, "POST", "/bundles", map[string]any{"dataset_id": dsID, "period_from": "2026-08", "period_to": "2026-08"}), 202, "acting bundle")
	bid := br["id"].(string)
	admin.waitBundle(bid)
	// the operator's own org has no such bundle: the work is in the client org
	svcStatus(t, op.do("GET", "/bundles/"+bid, nil), 404, "bundle outside grant") // the operator reads in their own org (seeded ACT.view) and finds nothing there

	c = svcStatus(t, op.do("POST", "/service/cases/"+id+"/attachments", map[string]any{"kind": "bundle", "ref_id": bid}), 200, "attach")
	if len(c["attachments_list"].([]any)) != 1 {
		t.Fatalf("attachments %v", c["attachments_list"])
	}
	svcStatus(t, op.do("POST", "/service/cases/"+id+"/attachments", map[string]any{"kind": "bundle", "ref_id": bid}), 409, "attach twice")

	// attribution visible to the client
	cv = svcStatus(t, admin.do("GET", "/service/requests/"+id, nil), 200, "client view")
	act := string(svcJSON(cv["support_activity"]))
	want := "Karma operator Omkar Operator (Karma, synthetic) on behalf of " + demoOrgName + ": generated a register bundle"
	if !strings.Contains(act, want) {
		t.Fatalf("attribution missing %q in %s", want, act)
	}

	// escalation blocks delivery; maker cannot be checker
	svcStatus(t, op.do("POST", "/service/cases/"+id+"/escalate", map[string]any{"level": "policy_legal", "reason": "Unclear whether night allowance is wages"}), 200, "escalate")
	svcStatus(t, op.do("POST", "/service/cases/"+id+"/status", map[string]any{"status": "ready_for_review"}), 200, "ready")
	if r := mgr.do("POST", "/service/cases/"+id+"/status", map[string]any{"status": "delivered"}); r.Status != 409 || !strings.Contains(string(r.Body), "escalation_open") {
		t.Fatalf("delivered with open escalation: %d %s", r.Status, r.Body)
	}
	svcStatus(t, op.do("POST", "/service/cases/"+id+"/escalation/resolve", map[string]any{"resolution": "x"}), 403, "operator resolves")
	svcStatus(t, mgr.do("POST", "/service/cases/"+id+"/escalation/resolve", map[string]any{"resolution": "Client confirmed in writing: allowance is wages"}), 200, "resolve")
	svcStatus(t, op.do("POST", "/service/cases/"+id+"/status", map[string]any{"status": "delivered"}), 403, "operator delivers")
	c = svcStatus(t, mgr.do("POST", "/service/cases/"+id+"/status", map[string]any{"status": "delivered", "note": "Checked"}), 200, "deliver")
	if c["status"] != "delivered" {
		t.Fatalf("status %v", c["status"])
	}
	svcStatus(t, mgr.do("POST", "/service/cases/"+id+"/status", map[string]any{"status": "triaged"}), 409, "invalid transition")
	cv = svcStatus(t, admin.do("GET", "/service/requests/"+id, nil), 200, "client view delivered")
	if cv["status"] != "delivered" || len(cv["attachments_list"].([]any)) != 1 {
		t.Fatalf("client delivered view %v", cv)
	}

	// expiry: after 2 hours the operator is out
	e.clock.Advance(2*time.Hour + time.Minute)
	if r := op.inClient(client, "GET", "/datasets", nil); r.Status != 403 {
		t.Fatalf("acting after expiry: %d", r.Status)
	}
	svcStatus(t, op.do("POST", "/service/cases/"+id+"/attachments", map[string]any{"kind": "bundle", "ref_id": bid}), 403, "attach after expiry")
	c = svcStatus(t, op.do("GET", "/service/cases/"+id, nil), 200, "case after expiry")
	if c["grant"] != nil {
		t.Fatal("expired grant still shown")
	}
	svcStatus(t, op.do("POST", "/service/cases/"+id+"/status", map[string]any{"status": "closed"}), 200, "close")

	// cross-org: another client cannot read the request
	other := e.client().mustRegister("other.client@example.com")
	svcStatus(t, other.do("GET", "/service/requests/"+id, nil), 404, "other org request")
	if l := svcStatus(t, other.do("GET", "/service/requests", nil), 200, "other list"); len(l["items"].([]any)) != 0 {
		t.Fatal("other org sees requests")
	}
	svcStatus(t, admin.do("GET", "/service/cases", nil), 403, "client reads queue")
}

func TestServiceReadGrantIsReadOnly(t *testing.T) {
	e := seeded(t)
	admin := e.login(personaEmail("company_admin"), DemoPassword)
	op := e.login(svcKarmaEmail("karma_operator"), DemoPassword)
	svcStatus(t, admin.do("POST", "/support/grants", map[string]any{"grantee_org_id": svcKarmaOrgID(t, e), "scope": "read", "hours": 1, "reason": "Karma reviews the data"}), 201, "grant")
	ds := svcStatus(t, op.inClient(admin.org, "GET", "/datasets", nil), 200, "read")["datasets"].([]any)
	r := op.inClient(admin.org, "POST", "/bundles", map[string]any{"dataset_id": ds[0].(map[string]any)["id"], "period_from": "2026-08", "period_to": "2026-08"})
	if r.Status != http.StatusForbidden {
		t.Fatalf("read grant allowed a bundle: %d %s", r.Status, r.Body)
	}
	// the manager has no support.access: never in the client workspace
	mgr := e.login(svcKarmaEmail("karma_manager"), DemoPassword)
	if r := mgr.inClient(admin.org, "GET", "/datasets", nil); r.Status != 403 {
		t.Fatalf("manager acting: %d", r.Status)
	}
}

func svcJSON(v any) []byte { b, _ := json.Marshal(v); return b }
