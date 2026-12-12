// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

import (
	"bytes"
	"mime/multipart"
	"strings"
	"testing"
)

func (c *client) rwUpload(retID, kind, filename string, data []byte) resp {
	c.e.t.Helper()
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	_ = mw.WriteField("kind", kind)
	fw, _ := mw.CreateFormFile("file", filename)
	fw.Write(data)
	mw.Close()
	return c.raw("POST", "/returns/"+retID+"/evidence", &buf, mw.FormDataContentType(), map[string]string{"X-CSRF-Token": c.csrf})
}

func TestReturnWorkspaceEvidenceVaultSummary(t *testing.T) {
	e := returnsEnv(t)
	admin := e.login(personaEmail("company_admin"), DemoPassword)
	reviewer := e.login(personaEmail("reviewer"), DemoPassword)
	auditor := e.login(personaEmail("auditor"), DemoPassword)
	id := returnItem(t, admin, "2026-08", "2026-10", "Bengaluru HQ office", "EPF", "2026-08")

	ws := svcStatus(t, admin.do("GET", "/returns/"+id+"/workspace", nil), 200, "workspace")
	if ws["status"] == "" || ws["evidence_required"] != true || len(ws["inputs"].([]any)) == 0 {
		t.Fatalf("workspace %v", ws)
	}
	r := admin.do("PUT", "/returns/"+id+"/filing", map[string]any{"action": "mark_filed"})
	if r.Status != 422 || !strings.Contains(string(r.Body), "Filing date is required.") {
		t.Fatalf("no date: %d %s", r.Status, r.Body)
	}
	r = admin.do("PUT", "/returns/"+id+"/filing", map[string]any{"action": "mark_filed", "filing_date": "2026-09-14", "reference": "SYN-ECR-1"})
	if r.Status != 422 || !strings.Contains(string(r.Body), "Acknowledgment PDF is required before marking as filed.") {
		t.Fatalf("no ack: %d %s", r.Status, r.Body)
	}
	if r := admin.rwUpload(id, "acknowledgement", "ack.txt", []byte("not a pdf")); r.Status != 415 {
		t.Fatalf("text accepted: %d", r.Status)
	}
	if r := auditor.rwUpload(id, "acknowledgement", "ack.pdf", []byte("%PDF-1.4 synthetic")); r.Status != 403 {
		t.Fatalf("auditor upload: %d", r.Status)
	}
	svcStatus(t, admin.rwUpload(id, "acknowledgement", "ECR ack.pdf", []byte("%PDF-1.4 synthetic acknowledgement")), 201, "upload ack")
	ws = svcStatus(t, admin.do("PUT", "/returns/"+id+"/filing", map[string]any{"action": "mark_filed", "filing_date": "2026-09-14", "reference": "SYN-ECR-1"}), 200, "mark filed")
	if ws["status"] != "Filed" {
		t.Fatalf("status %v", ws["status"])
	}
	svcStatus(t, admin.do("PUT", "/returns/"+id+"/filing", map[string]any{"action": "save", "notes": "x"}), 409, "edit filed")
	// the calendar shows it filed with the reference
	cal := svcStatus(t, admin.do("GET", "/returns?from=2026-08&to=2026-10", nil), 200, "calendar")
	for _, it := range cal["items"].([]any) {
		x := it.(map[string]any)
		if x["id"] == id && (x["status"] != "filed" || x["reference"] != "SYN-ECR-1") {
			t.Fatalf("calendar item %v", x)
		}
	}
	// vault and summary
	v := svcStatus(t, auditor.do("GET", "/returns/evidence?q=ecr", nil), 200, "vault")
	items := v["items"].([]any)
	if len(items) != 1 || items[0].(map[string]any)["reference"] != "SYN-ECR-1" {
		t.Fatalf("vault %v", v)
	}
	dl := auditor.do("GET", strings.TrimPrefix(items[0].(map[string]any)["download_url"].(string), "/api/v2"), nil)
	if dl.Status != 200 || !bytes.HasPrefix(dl.Body, []byte("%PDF")) {
		t.Fatalf("evidence download %d", dl.Status)
	}
	sum := svcStatus(t, admin.do("GET", "/returns/summary?from=2026-08&to=2026-10", nil), 200, "summary")
	if sum["counts"].(map[string]any)["Filed"].(float64) < 1 || sum["total"].(float64) < 2 {
		t.Fatalf("summary %v", sum["counts"])
	}
	// verification by a second person
	svcStatus(t, admin.do("POST", "/returns/"+id+"/verify", map[string]any{}), 409, "maker verifies")
	ws = svcStatus(t, reviewer.do("POST", "/returns/"+id+"/verify", map[string]any{}), 200, "verify")
	if ws["status"] != "Evidence verified" {
		t.Fatalf("verified %v", ws["status"])
	}
	other := e.client().mustRegister("rw.other@example.com")
	svcStatus(t, other.do("GET", "/returns/"+id+"/workspace", nil), 404, "cross-org workspace")
	svcStatus(t, other.do("GET", strings.TrimPrefix(items[0].(map[string]any)["download_url"].(string), "/api/v2"), nil), 404, "cross-org evidence")
}

func TestOpsQueuesUnderGrants(t *testing.T) {
	e := seeded(t)
	admin := e.login(personaEmail("company_admin"), DemoPassword)
	mgr := e.login(svcKarmaEmail("karma_manager"), DemoPassword)
	op := e.login(svcKarmaEmail("karma_operator"), DemoPassword)
	karma := svcKarmaOrgID(t, e)

	// no grant yet: no client
	s := svcStatus(t, mgr.do("GET", "/ops/summary", nil), 200, "summary")
	if len(s["clients"].([]any)) != 0 {
		t.Fatalf("clients without engagement %v", s["clients"])
	}
	// a new client with no location grants read access
	fresh := e.client().mustRegister("ops.fresh@example.com")
	svcStatus(t, fresh.do("POST", "/support/grants", map[string]any{"grantee_org_id": karma, "scope": "read", "hours": 4, "reason": "Karma onboarding help"}), 201, "grant")
	q := svcStatus(t, mgr.do("GET", "/ops/queues/onboarding", nil), 200, "onboarding")
	items := q["items"].([]any)
	if len(items) != 1 || items[0].(map[string]any)["key"] != "no_locations" {
		t.Fatalf("onboarding %v", q)
	}
	svcStatus(t, op.do("GET", "/ops/queues/onboarding", nil), 200, "op queue")
	if q := svcStatus(t, op.do("GET", "/ops/queues/onboarding", nil), 200, "op"); len(q["items"].([]any)) != 0 {
		t.Fatal("operator sees a client without an assigned case")
	}
	// chase: a Karma case the client sees, waiting for the client
	r := svcStatus(t, mgr.do("POST", "/ops/items", map[string]any{"queue": "onboarding", "client_org_id": fresh.org, "key": "no_locations", "action": "chase",
		"text": "Please add your first location so we can set up your registers."}), 200, "chase")
	caseID := r["case_id"].(string)
	l := svcStatus(t, fresh.do("GET", "/service/requests/"+caseID, nil), 200, "client sees chase")
	if l["status"] != "waiting_client" || !strings.Contains(string(svcJSON(l["timeline"])), "first location") {
		t.Fatalf("chase case %v", l)
	}
	svcStatus(t, mgr.do("POST", "/ops/items", map[string]any{"queue": "onboarding", "client_org_id": fresh.org, "key": "no_locations", "action": "note", "text": "Called on Monday"}), 200, "note")
	cl := svcStatus(t, mgr.do("GET", "/ops/clients/"+fresh.org, nil), 200, "client timeline")
	if !strings.Contains(string(svcJSON(cl["timeline"])), "Called on Monday") {
		t.Fatalf("timeline %v", cl["timeline"])
	}
	if l := svcStatus(t, fresh.do("GET", "/service/requests/"+caseID, nil), 200, "client"); strings.Contains(string(svcJSON(l)), "Called on Monday") {
		t.Fatal("internal ops note shown to the client")
	}
	// QA rerun needs a prepare grant
	svcStatus(t, mgr.do("POST", "/ops/qa", map[string]any{"client_org_id": fresh.org}), 403, "qa with read grant")
	svcStatus(t, admin.do("POST", "/support/grants", map[string]any{"grantee_org_id": karma, "scope": "prepare", "hours": 4, "reason": "Karma QA rerun"}), 201, "grant demo")
	run := svcStatus(t, mgr.do("POST", "/ops/qa", map[string]any{"client_org_id": admin.org}), 200, "qa")
	if run["checks_run"].(float64) == 0 && run["findings"] == nil {
		t.Fatalf("qa run %v", run)
	}
	// stop-run and risk queues compute from live validation of the demo dataset
	svcStatus(t, mgr.do("GET", "/ops/queues/stop_run", nil), 200, "stop run")
	svcStatus(t, mgr.do("GET", "/ops/queues/returns", nil), 200, "returns overdue")
	// clients cannot use ops
	svcStatus(t, admin.do("GET", "/ops/summary", nil), 403, "client ops")
}
