package platform

import (
	"strings"
	"testing"
)

// A consultant preparer who opens a client they are not named on gets one
// clear answer (not_assigned, with the rule) instead of "choose a client"
// or "not found"; an administrator assigns them in one call, after which
// they upload, validate and produce registers for every assigned client.
func TestConsultantPreparerAssignedToSeveralClients(t *testing.T) {
	e, textiles, retail := consultantClients(t)
	adm := e.login(ConsultantDemoPersonas[0].Email, DemoPassword)
	prep := e.login(ConsultantDemoPersonas[1].Email, DemoPassword)
	pid := prep.do("GET", "/me", nil).json(t)["user"].(map[string]any)["id"].(string)

	// Not yet named on Retail.
	if r := prep.do("PUT", "/me/context", map[string]any{"entity_id": retail}); r.Status != 403 || r.json(t)["code"] != "not_assigned" ||
		!strings.Contains(string(r.Body), "names them as preparer or reviewer") {
		t.Fatalf("switch to an unassigned client: %d %s", r.Status, r.Body)
	}
	if r := prep.doTab(retail, "POST", "/bundles", map[string]any{"period_from": "2026-09", "period_to": "2026-09"}); r.Status != 403 || r.json(t)["code"] != "not_assigned" {
		t.Fatalf("produce in an unassigned tab: %d %s", r.Status, r.Body)
	}
	// One action assigns them; nothing else on the engagement changes.
	before := adm.do("GET", "/clients/"+retail, nil).json(t)["engagement"].(map[string]any)
	r := adm.do("PUT", "/clients/"+retail+"/preparer", map[string]any{"preparer_id": pid})
	if r.Status != 200 {
		t.Fatalf("assign preparer: %d %s", r.Status, r.Body)
	}
	after := r.json(t)
	if after["preparer_id"] != pid || after["scope"] != before["scope"] || after["start_date"] != before["start_date"] {
		t.Fatalf("assign changed more than the preparer: before %v after %v", before, after)
	}
	if r := prep.do("PUT", "/clients/"+retail+"/preparer", map[string]any{"preparer_id": pid}); r.Status != 403 {
		t.Fatalf("a preparer cannot assign: %d", r.Status)
	}
	if r := adm.do("PUT", "/clients/"+retail+"/preparer", map[string]any{"preparer_id": "usr_nobody"}); r.Status != 422 {
		t.Fatalf("unknown preparer: %d %s", r.Status, r.Body)
	}
	prep = e.login(ConsultantDemoPersonas[1].Email, DemoPassword)
	for _, c := range []string{textiles, retail} {
		ds := prep.doTab(c, "GET", "/datasets", nil).json(t)["datasets"].([]any)
		if len(ds) == 0 {
			t.Fatalf("[%s] no dataset visible", c)
		}
		id := ds[0].(map[string]any)["id"].(string)
		if r := prep.doTab(c, "POST", "/validations", map[string]any{"dataset_id": id}); r.Status != 200 {
			t.Errorf("[%s] validate %d %s", c, r.Status, r.Body)
		}
		if r := prep.doTab(c, "POST", "/bundles", map[string]any{"dataset_id": id, "period_from": "2026-09", "period_to": "2026-09"}); r.Status != 202 {
			t.Errorf("[%s] produce %d %s", c, r.Status, r.Body)
		}
	}
	// The rule is visible in the context the UI reads.
	if ctx := prep.do("GET", "/me/context", nil).json(t); ctx["not_assigned"] == nil {
		t.Error("context should carry not_assigned")
	}
}

// Re-test of staging 0413a6d (item 13): GET /locations under a client the
// preparer is not assigned to answered 200 with no rows; it is the same 403
// not_assigned as the other client-scoped calls. Assigned clients still list.
func TestListLocationsUnassignedClientIs403(t *testing.T) {
	e, textiles, retail := consultantClients(t)
	prep := e.login(ConsultantDemoPersonas[1].Email, DemoPassword)
	for _, path := range []string{"/locations", "/locations?page=1&page_size=10"} {
		r := prep.doTab(retail, "GET", path, nil)
		if r.Status != 403 || r.json(t)["code"] != "not_assigned" {
			t.Errorf("%s under an unassigned client: %d %s", path, r.Status, r.Body)
		}
	}
	if r := prep.doTab(textiles, "GET", "/locations", nil); r.Status != 200 {
		t.Errorf("assigned client: %d %s", r.Status, r.Body)
	}
}

// Team gaps item 6: GET /datasets under an unassigned client is the same
// 403 not_assigned with the rule text; an unknown client id is 404; the
// preparer's own client still lists.
func TestListDatasetsUnassignedClientIs403UnknownIs404(t *testing.T) {
	e, textiles, retail := consultantClients(t)
	prep := e.login(ConsultantDemoPersonas[1].Email, DemoPassword)
	r := prep.doTab(retail, "GET", "/datasets", nil)
	if r.Status != 403 || r.json(t)["code"] != "not_assigned" || r.json(t)["error"] != namedPreparerRule {
		t.Errorf("unassigned client: %d %s", r.Status, r.Body)
	}
	if r := prep.doTab("ent_does_not_exist", "GET", "/datasets", nil); r.Status != 404 || r.json(t)["code"] != "not_found" {
		t.Errorf("unknown client: %d %s", r.Status, r.Body)
	}
	if r := prep.doTab(textiles, "GET", "/datasets", nil); r.Status != 200 {
		t.Errorf("own client: %d %s", r.Status, r.Body)
	}
	adm := e.login(ConsultantDemoPersonas[0].Email, DemoPassword)
	if r := adm.doTab(retail, "GET", "/datasets", nil); r.Status != 200 {
		t.Errorf("administrator on any client: %d %s", r.Status, r.Body)
	}
}
