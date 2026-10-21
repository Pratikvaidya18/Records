// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

import (
	"encoding/json"
	"strings"
	"testing"
)

// settingsItem returns one key's entry of GET /settings.
func settingsItem(t *testing.T, c *client, key, query string) map[string]any {
	t.Helper()
	r := c.do("GET", "/settings"+query, nil)
	if r.Status != 200 {
		t.Fatalf("settings: %d %s", r.Status, r.Body)
	}
	for _, x := range r.json(t)["items"].([]any) {
		it := x.(map[string]any)
		if it["key"] == key {
			return it
		}
	}
	t.Fatalf("settings: %s not listed", key)
	return nil
}

func settingsEffective(t *testing.T, c *client, key, query string) (any, string) {
	t.Helper()
	eff := settingsItem(t, c, key, query)["effective"].(map[string]any)
	return eff["value"], eff["source"].(string)
}

func settingsPut(c *client, key string, body map[string]any) resp {
	return c.do("PUT", "/settings/"+key, body)
}

// Resolution: default, then platform, then this environment, then the
// organisation; the API names the layer that applied.
func TestSettingsResolutionOrder(t *testing.T) {
	t.Setenv("RECORDS_ENV", "uat")
	e := platformEnv(t)
	adm := e.persona(adminEmail("platform_admin"))
	tenant := e.client().mustRegister("settings-res@example.com")
	me := tenant.do("GET", "/me", nil).json(t)
	orgID := me["org"].(map[string]any)["id"].(string)
	q := "?org_id=" + orgID

	if v, src := settingsEffective(t, adm, "tasks.due_soon_days", q); src != "default" || v.(float64) != 1 {
		t.Fatalf("default: %v %s", v, src)
	}
	if r := settingsPut(adm, "tasks.due_soon_days", map[string]any{"scope": "platform", "value": 2, "reason": "platform default"}); r.Status != 200 {
		t.Fatalf("platform: %d %s", r.Status, r.Body)
	}
	if v, src := settingsEffective(t, adm, "tasks.due_soon_days", q); src != "platform" || v.(float64) != 2 {
		t.Fatalf("platform layer: %v %s", v, src)
	}
	// the prod layer does not apply in UAT; the uat layer does
	if r := settingsPut(adm, "tasks.due_soon_days", map[string]any{"scope": "environment", "scope_id": "prod", "value": 4, "reason": "prod value"}); r.Status != 200 {
		t.Fatalf("prod: %d %s", r.Status, r.Body)
	}
	if v, src := settingsEffective(t, adm, "tasks.due_soon_days", q); src != "platform" || v.(float64) != 2 {
		t.Fatalf("prod layer leaked into uat: %v %s", v, src)
	}
	if r := settingsPut(adm, "tasks.due_soon_days", map[string]any{"scope": "environment", "scope_id": "uat", "value": 3, "reason": "uat trial"}); r.Status != 200 {
		t.Fatalf("uat: %d %s", r.Status, r.Body)
	}
	if v, src := settingsEffective(t, adm, "tasks.due_soon_days", q); src != "environment" || v.(float64) != 3 {
		t.Fatalf("environment layer: %v %s", v, src)
	}
	// the organisation's own value wins
	if r := settingsPut(tenant, "tasks.due_soon_days", map[string]any{"scope": "org", "value": 5, "reason": "we want more notice"}); r.Status != 200 {
		t.Fatalf("org: %d %s", r.Status, r.Body)
	}
	if v, src := settingsEffective(t, tenant, "tasks.due_soon_days", ""); src != "org" || v.(float64) != 5 {
		t.Fatalf("org layer: %v %s", v, src)
	}
	if got := e.srv.kTaskSLA(orgID).DueSoonDays; got != 5 {
		t.Fatalf("server reads %d", got)
	}
	// reset removes the org override: the environment value applies again
	if r := settingsPut(tenant, "tasks.due_soon_days", map[string]any{"scope": "org", "reset": true, "reason": "back to default"}); r.Status != 200 {
		t.Fatalf("reset: %d %s", r.Status, r.Body)
	}
	if v, src := settingsEffective(t, tenant, "tasks.due_soon_days", ""); src != "environment" || v.(float64) != 3 {
		t.Fatalf("after reset: %v %s", v, src)
	}
	// the UAT banner lists the setting that differs from production
	env := tenant.do("GET", "/settings/environment", nil).json(t)
	if env["environment"] != "uat" || !strings.Contains(string(mustJSON(env["banner"])), "tasks.due_soon_days") {
		t.Fatalf("banner: %v", env)
	}
	// a scheduled change is listed but not yet in force
	if r := settingsPut(adm, "tasks.escalate_after_days", map[string]any{"scope": "platform", "value": 5, "reason": "from November", "effective_from": "2026-11-01"}); r.Status != 200 {
		t.Fatalf("scheduled: %d %s", r.Status, r.Body)
	}
	it := settingsItem(t, adm, "tasks.escalate_after_days", "")
	if it["effective"].(map[string]any)["value"].(float64) != 3 || len(it["scheduled"].([]any)) != 1 {
		t.Fatalf("scheduled shown as effective: %v", it)
	}
	e.clock.Advance(15 * 24 * 3600 * 1e9)
	adm = e.persona(adminEmail("platform_admin")) // the earlier session has timed out
	if v, _ := settingsEffective(t, adm, "tasks.escalate_after_days", ""); v.(float64) != 5 {
		t.Fatalf("scheduled value not in force on its date: %v", v)
	}
}

func mustJSON(v any) []byte { b, _ := json.Marshal(v); return b }

// Values outside the schema are refused with the reason; nothing is stored.
func TestSettingsRangeValidation(t *testing.T) {
	e := platformEnv(t)
	adm := e.persona(adminEmail("platform_admin"))
	bad := []struct {
		key string
		val any
	}{
		{"tasks.due_soon_days", 15},
		{"tasks.due_soon_days", "2"},
		{"tasks.sla_days", map[string]any{"critical": 2, "high": 5, "medium": 10}},
		{"tasks.sla_days", map[string]any{"critical": 0, "high": 5, "medium": 10, "low": 20}},
		{"uploads.max_bytes", 300 << 20},
		{"reminders.default_lead_days", []int{7, 7}},
		{"reminders.default_quiet_start", "25:00"},
		{"integrations.wages_url", "http://wages.example"},
		{"integrations.wages_url", "https://user:pw@wages.example"},
		{"validation.rule_overrides", map[string]any{"NOPE-1": map[string]any{"tier": "free"}}},
		{"validation.rule_overrides", map[string]any{"INTE-001": map[string]any{"tier": "gold"}}},
	}
	for _, b := range bad {
		r := settingsPut(adm, b.key, map[string]any{"scope": "platform", "value": b.val, "reason": "range test"})
		if r.Status != 422 {
			t.Errorf("%s=%v accepted: %d %s", b.key, b.val, r.Status, r.Body)
		}
	}
	// a reason is required; governed legal data is not edited here
	if r := settingsPut(adm, "tasks.due_soon_days", map[string]any{"scope": "platform", "value": 2}); r.Status != 422 {
		t.Fatalf("no reason: %d", r.Status)
	}
	if r := settingsPut(adm, "regime.labour_codes_commencement", map[string]any{"scope": "platform", "value": "2026-01-01", "reason": "x y z"}); r.Status != 409 || !strings.Contains(string(r.Body), "not_editable_here") {
		t.Fatalf("legal data edited as a setting: %d %s", r.Status, r.Body)
	}
	// scope the key does not allow; backdating
	if r := settingsPut(adm, "bundles.max_items", map[string]any{"scope": "org", "scope_id": "org_x", "value": 500, "reason": "x y z"}); r.Status != 422 {
		t.Fatalf("org scope on a platform key: %d", r.Status)
	}
	if r := settingsPut(adm, "tasks.due_soon_days", map[string]any{"scope": "platform", "value": 2, "reason": "x y z", "effective_from": "2026-01-01"}); r.Status != 422 {
		t.Fatalf("backdated: %d", r.Status)
	}
	// preview validates without saving
	p := adm.do("POST", "/settings/tasks.due_soon_days/preview", map[string]any{"value": 99}).json(t)
	if p["valid"] != false || !strings.Contains(p["error"].(string), "0 days to 14 days") {
		t.Fatalf("preview: %v", p)
	}
	if v, src := settingsEffective(t, adm, "tasks.due_soon_days", ""); src != "default" || v.(float64) != 1 {
		t.Fatalf("an invalid value was stored: %v %s", v, src)
	}
}

// A sensitive key waits for a second person; the maker cannot approve;
// approval of a request made against an older value is refused as stale.
func TestSettingsMakerCheckerOnSensitiveKeys(t *testing.T) {
	e := newGovEnv(t)
	author := e.persona("author.demo@records.example")
	checker := e.persona("checker.demo@records.example")
	adm := e.persona(adminEmail("platform_admin"))
	r := settingsPut(author, "uploads.max_bytes", map[string]any{"scope": "platform", "value": 20 << 20, "reason": "larger payroll files", "decision_note": "pilot clients send 15 MB workbooks"})
	if r.Status != 202 || r.json(t)["status"] != "pending" {
		t.Fatalf("sensitive change applied at once: %d %s", r.Status, r.Body)
	}
	id := r.json(t)["id"].(string)
	if got := e.srv.kUploadMax(""); got != 50<<20 {
		t.Fatalf("pending change in force: %d", got)
	}
	if r := settingsPut(adm, "uploads.max_bytes", map[string]any{"scope": "platform", "value": 30 << 20, "reason": "second request"}); r.Status != 409 {
		t.Fatalf("second pending accepted: %d", r.Status)
	}
	// the author holds no approval capability; a platform admin who is also a
	// maker cannot approve their own request
	if r := author.do("POST", "/settings/changes/"+id+"/decision", map[string]any{"decision": "approve"}); r.Status != 403 {
		t.Fatalf("author approved: %d", r.Status)
	}
	r = settingsPut(adm, "privacy.retention_max_months", map[string]any{"scope": "platform", "value": 84, "reason": "seven years"})
	own := r.json(t)["id"].(string)
	if r := adm.do("POST", "/settings/changes/"+own+"/decision", map[string]any{"decision": "approve"}); r.Status != 403 || !strings.Contains(string(r.Body), "maker_checker") {
		t.Fatalf("self-approval: %d %s", r.Status, r.Body)
	}
	if r := checker.do("POST", "/settings/changes/"+own+"/decision", map[string]any{"decision": "reject", "note": "needs legal view"}); r.Status != 200 {
		t.Fatalf("reject: %d %s", r.Status, r.Body)
	}
	if r := checker.do("POST", "/settings/changes/"+id+"/decision", map[string]any{"decision": "approve", "note": "checked"}); r.Status != 200 {
		t.Fatalf("approve: %d %s", r.Status, r.Body)
	}
	if got := e.srv.kUploadMax(""); got != 20<<20 {
		t.Fatalf("approved value not in force: %d", got)
	}
	// stale: a request made against 20 MB, then the value moves before approval
	r = settingsPut(author, "uploads.max_bytes", map[string]any{"scope": "platform", "value": 12 << 20, "reason": "smaller"})
	stale := r.json(t)["id"].(string)
	e.srv.settingsStore().mutate(func(d *settingsDoc) error {
		d.Slots[settingSlotID("platform", "", "uploads.max_bytes")] = append(d.Slots[settingSlotID("platform", "", "uploads.max_bytes")],
			SettingVersion{ChangeID: "manual", Value: json.RawMessage("15728640")})
		return nil
	})
	if r := checker.do("POST", "/settings/changes/"+stale+"/decision", map[string]any{"decision": "approve"}); r.Status != 409 || !strings.Contains(string(r.Body), "stale") {
		t.Fatalf("stale approval: %d %s", r.Status, r.Body)
	}
	// history keeps the note, actors and statuses
	h := author.do("GET", "/settings/uploads.max_bytes/history", nil)
	if !strings.Contains(string(h.Body), "pilot clients send 15 MB workbooks") || !strings.Contains(string(h.Body), `"status":"stale"`) || !strings.Contains(string(h.Body), "checker.demo@records.example") {
		t.Fatalf("history: %s", h.Body)
	}
	// every applied change is in the audit log with its diff
	a := auditItems(t, adm.do("GET", "/audit?q=uploads.max_bytes", nil))
	found := false
	for _, x := range a {
		if x["action"] == "settings.applied" && strings.Contains(x["detail"].(string), "20971520") {
			found = true
		}
	}
	if !found {
		t.Fatalf("no audit entry with the diff: %v", a)
	}
}

// Rollback restores the replaced value as a new change.
func TestSettingsRollback(t *testing.T) {
	e := platformEnv(t)
	adm := e.persona(adminEmail("platform_admin"))
	settingsPut(adm, "bundles.max_items", map[string]any{"scope": "platform", "value": 1500, "reason": "first"})
	r := settingsPut(adm, "bundles.max_items", map[string]any{"scope": "platform", "value": 800, "reason": "too many large bundles"})
	id := r.json(t)["id"].(string)
	if v, _ := settingsEffective(t, adm, "bundles.max_items", ""); v.(float64) != 800 {
		t.Fatalf("set: %v", v)
	}
	if r := adm.do("POST", "/settings/changes/"+id+"/rollback", map[string]any{"reason": "clients complained"}); r.Status != 200 || r.json(t)["rollback_of"] != id {
		t.Fatalf("rollback: %d %s", r.Status, r.Body)
	}
	if v, _ := settingsEffective(t, adm, "bundles.max_items", ""); v.(float64) != 1500 {
		t.Fatalf("rollback value: %v", v)
	}
	// rolling back the first change returns to the built-in default
	h := adm.do("GET", "/settings/bundles.max_items/history", nil).json(t)["items"].([]any)
	first := h[len(h)-1].(map[string]any)["id"].(string)
	if r := adm.do("POST", "/settings/changes/"+first+"/rollback", map[string]any{"reason": "back to built-in"}); r.Status != 200 {
		t.Fatalf("rollback to default: %d %s", r.Status, r.Body)
	}
	if v, src := settingsEffective(t, adm, "bundles.max_items", ""); src != "default" || v.(float64) != maxBundleItems {
		t.Fatalf("default not restored: %v %s", v, src)
	}
	if len(adm.do("GET", "/settings/bundles.max_items/history", nil).json(t)["items"].([]any)) != 4 {
		t.Fatalf("history is not append-only")
	}
}

// Moving a rule to the Free tier shows its outcome on Free; switching a rule
// off removes its findings (D-020 packaging changes without code).
func TestSettingsTierChangeReflectedInValidation(t *testing.T) {
	e := newGovEnv(t)
	author := e.persona("author.demo@records.example")
	checker := e.persona("checker.demo@records.example")
	tenant := e.client().mustRegister("settings-tier@example.com")
	ds := tenant.sample()
	run := func() map[string]map[string]any {
		r := tenant.do("POST", "/validations", map[string]any{"dataset_id": ds, "tier": "free"})
		if r.Status != 200 {
			t.Fatalf("validate: %d %s", r.Status, r.Body)
		}
		out := map[string]map[string]any{}
		for _, x := range r.json(t)["rules"].([]any) {
			o := x.(map[string]any)
			out[o["id"].(string)] = o
		}
		return out
	}
	before := run()
	var locked, failing string
	for id, o := range before {
		if o["status"] == "locked" && o["tier"] == "premium" && (locked == "" || id < locked) {
			locked = id
		}
		if o["status"] == "failed" && o["tier"] == "free" && (failing == "" || id < failing) {
			failing = id
		}
	}
	if locked == "" || failing == "" {
		t.Fatalf("sample has no locked premium rule or failing free rule")
	}
	off := false
	value := map[string]any{locked: map[string]any{"tier": "free"}, failing: map[string]any{"active": off}}
	pv := author.do("POST", "/settings/validation.rule_overrides/preview", map[string]any{"value": value}).json(t)
	imp := pv["impact"].(map[string]any)
	if imp["rules_per_plan_after"].(map[string]any)["free"].(float64) != imp["rules_per_plan_before"].(map[string]any)["free"].(float64) {
		// one rule joins Free and one leaves it: the count is unchanged, both are listed
		t.Fatalf("preview counts: %v", imp)
	}
	if len(imp["changed_rules"].([]any)) != 2 {
		t.Fatalf("preview changed rules: %v", imp["changed_rules"])
	}
	r := settingsPut(author, "validation.rule_overrides", map[string]any{"scope": "platform", "value": value, "reason": "UAT: show this rule on Free", "decision_note": "D-020 trial"})
	if r.Status != 202 {
		t.Fatalf("overrides: %d %s", r.Status, r.Body)
	}
	if run()[locked]["status"] != "locked" {
		t.Fatalf("pending override already applied")
	}
	if r := checker.do("POST", "/settings/changes/"+r.json(t)["id"].(string)+"/decision", map[string]any{"decision": "approve"}); r.Status != 200 {
		t.Fatalf("approve: %d %s", r.Status, r.Body)
	}
	after := run()
	if after[locked]["status"] == "locked" || after[locked]["tier"] != "free" {
		t.Fatalf("tier change not reflected: %v", after[locked])
	}
	if after[failing]["status"] != "inactive" || after[failing]["findings"].(float64) != 0 {
		t.Fatalf("switched-off rule still ran: %v", after[failing])
	}
	// the public catalogue is unchanged (the catalogue is the legal record of what each rule checks)
	if it := settingsItem(t, author, "validation.rule_overrides", ""); it["decision"].(map[string]any)["id"] != "D-020" {
		t.Fatalf("decision link: %v", it["decision"])
	}
}

// A tenant's SLA days set the due date of new tasks.
func TestSettingsSLAChangeReflectedInTaskDueDates(t *testing.T) {
	e := platformEnv(t)
	tenant := e.client().mustRegister("settings-sla@example.com")
	due := func() string {
		r := tenant.do("POST", "/tasks", map[string]any{"title": "Fix PF wages", "severity": "critical"})
		if r.Status != 201 {
			t.Fatalf("task: %d %s", r.Status, r.Body)
		}
		return string(r.Body)
	}
	if b := due(); !strings.Contains(b, `"due_date":"2026-10-20"`) {
		t.Fatalf("default 2 days: %s", b)
	}
	r := settingsPut(tenant, "tasks.sla_days", map[string]any{"scope": "org", "value": map[string]int{"critical": 7, "high": 10, "medium": 15, "low": 30}, "reason": "our team works weekly"})
	if r.Status != 200 {
		t.Fatalf("sla: %d %s", r.Status, r.Body)
	}
	if b := due(); !strings.Contains(b, `"due_date":"2026-10-25"`) {
		t.Fatalf("org SLA not applied: %s", b)
	}
	sla := tenant.do("GET", "/tasks/sla", nil).json(t)["policy"].(map[string]any)
	if sla["days_by_severity"].(map[string]any)["critical"].(float64) != 7 {
		t.Fatalf("policy view: %v", sla)
	}
}

// A regime date published through the governed rule release changes Resolve
// and the settings view; it is never edited as a setting.
func TestSettingsRegimeDateChangeReflectedInResolve(t *testing.T) {
	e := newGovEnv(t)
	author := e.persona("author.demo@records.example")
	checker := e.persona("checker.demo@records.example")
	publisher := e.persona("publisher.demo@records.example")
	tenant := e.client().mustRegister("settings-regime@example.com")
	ds := tenant.sample()
	apply := func() string {
		r := tenant.do("POST", "/applicability", map[string]any{"dataset_id": ds, "period_from": "2025-12", "period_to": "2025-12"})
		if r.Status != 200 {
			t.Fatalf("applicability: %d %s", r.Status, r.Body)
		}
		return string(r.Body)
	}
	if b := apply(); strings.Contains(b, "31-12-2025") || !strings.Contains(b, "regime labour_code") {
		t.Fatalf("before: %.400s", b)
	}
	rule := map[string]any{"key": "labour_codes.commencement", "jurisdiction": "Central", "value": "2026-01-01", "effective_from": "2025-11-21", "supersedes": true,
		"provenance": map[string]any{"source": "S.O. 9999(E) dated 01 Oct 2026 (synthetic test notification)", "status": "corroborated_secondary"}, "reason": "UAT what-if"}
	r := author.do("POST", "/gov/rules", rule)
	if r.Status != 201 {
		t.Fatalf("rule: %d %s", r.Status, r.Body)
	}
	var rel map[string]any
	decodeInto(t, author.do("POST", "/gov/releases", map[string]any{"title": "Commencement what-if", "rule_ids": []string{r.json(t)["id"].(string)}}), &rel)
	id := rel["id"].(string)
	checker.do("POST", "/gov/sandbox/runs", map[string]any{"release_id": id})
	author.do("POST", "/gov/releases/"+id+"/submit", map[string]any{})
	checker.do("POST", "/gov/releases/"+id+"/review", map[string]any{"decision": "approve"})
	if r := publisher.do("POST", "/gov/releases/"+id+"/publish", map[string]any{}); r.Status != 200 {
		t.Fatalf("publish: %d %s", r.Status, r.Body)
	}
	b := apply()
	if !strings.Contains(b, "old law: wage period ends on/before 31-12-2025") || !strings.Contains(b, "regime pre_code") {
		t.Fatalf("Resolve did not follow the governed date: %.600s", b)
	}
	gv := settingsItem(t, author, "regime.labour_codes_commencement", "")["governed"].(map[string]any)
	if !strings.Contains(string(mustJSON(gv["versions"])), `"value":"2026-01-01"`) {
		t.Fatalf("settings view: %v", gv)
	}
}

// Export a UAT layer and import it into production: preview first, then
// apply; a second export of production equals the UAT export.
func TestSettingsExportImportRoundTrip(t *testing.T) {
	e := newGovEnv(t)
	adm := e.persona(adminEmail("platform_admin"))
	checker := e.persona("checker.demo@records.example")
	settingsPut(adm, "tasks.due_soon_days", map[string]any{"scope": "environment", "scope_id": "uat", "value": 2, "reason": "uat"})
	settingsPut(adm, "integrations.wages_url", map[string]any{"scope": "environment", "scope_id": "uat", "value": "https://wages-uat.complymgmt.ai", "reason": "uat site"})
	settingsPut(adm, "display.uat_banner_text", map[string]any{"scope": "environment", "scope_id": "uat", "value": "UAT: try anything", "reason": "uat"})
	r := settingsPut(adm, "uploads.max_bytes", map[string]any{"scope": "environment", "scope_id": "uat", "value": 12 << 20, "reason": "uat"})
	checker.do("POST", "/settings/changes/"+r.json(t)["id"].(string)+"/decision", map[string]any{"decision": "approve"})
	ex := adm.do("GET", "/settings/export?scope=environment&scope_id=uat", nil)
	if ex.Status != 200 {
		t.Fatalf("export: %d %s", ex.Status, ex.Body)
	}
	doc := ex.json(t)
	if len(doc["values"].(map[string]any)) != 4 {
		t.Fatalf("export values: %v", doc["values"])
	}
	// dry run: four changes, nothing applied
	pr := adm.do("POST", "/settings/import", map[string]any{"document": doc, "scope": "environment", "scope_id": "prod"}).json(t)
	if pr["applied"] != false || strings.Count(string(mustJSON(pr["items"])), `"status":"change"`) != 4 {
		t.Fatalf("dry run: %v", pr)
	}
	if v, _ := json.Marshal(adm.do("GET", "/settings/export?scope=environment&scope_id=prod", nil).json(t)["values"]); string(v) != "{}" {
		t.Fatalf("dry run applied: %s", v)
	}
	// an invalid entry blocks the whole import
	bad := map[string]any{"format": "records.settings.v1", "values": map[string]any{"tasks.due_soon_days": 99}}
	if r := adm.do("POST", "/settings/import", map[string]any{"document": bad, "scope": "environment", "scope_id": "prod", "apply": true, "reason": "promote"}); r.Status != 422 {
		t.Fatalf("invalid import applied: %d", r.Status)
	}
	ap := adm.do("POST", "/settings/import", map[string]any{"document": doc, "scope": "environment", "scope_id": "prod", "apply": true, "reason": "promote UAT decisions", "decision_note": "signed off in UAT"})
	if ap.Status != 200 {
		t.Fatalf("import: %d %s", ap.Status, ap.Body)
	}
	// the sensitive upload limit waits for approval in production too
	var pending string
	for _, x := range ap.json(t)["items"].([]any) {
		it := x.(map[string]any)
		if it["key"] == "uploads.max_bytes" {
			if it["status"] != "pending" {
				t.Fatalf("sensitive import applied without approval: %v", it)
			}
			pending = it["change_id"].(string)
		}
	}
	checker.do("POST", "/settings/changes/"+pending+"/decision", map[string]any{"decision": "approve"})
	prod := adm.do("GET", "/settings/export?scope=environment&scope_id=prod", nil).json(t)
	if string(mustJSON(prod["values"])) != string(mustJSON(doc["values"])) {
		t.Fatalf("round trip differs:\n%s\n%s", mustJSON(prod["values"]), mustJSON(doc["values"]))
	}
	// importing the same document again changes nothing
	again := adm.do("POST", "/settings/import", map[string]any{"document": doc, "scope": "environment", "scope_id": "prod"}).json(t)
	if strings.Count(string(mustJSON(again["items"])), `"status":"unchanged"`) != 4 {
		t.Fatalf("re-import: %v", again["items"])
	}
}

// Roles without the capability are refused; a tenant sees and changes only
// its own organisation's values.
func TestSettingsCapabilityAndTenantIsolation(t *testing.T) {
	e := platformEnv(t)
	pub := e.persona(adminEmail("pricing_editor"))
	a := e.client().mustRegister("settings-a@example.com")
	b := e.client().mustRegister("settings-b@example.com")
	aOrg := a.do("GET", "/me", nil).json(t)["org"].(map[string]any)["id"].(string)

	if r := settingsPut(pub, "tasks.due_soon_days", map[string]any{"scope": "platform", "value": 2, "reason": "x y z"}); r.Status != 403 {
		t.Fatalf("read-only platform role changed a setting: %d", r.Status)
	}
	if r := settingsPut(a, "tasks.due_soon_days", map[string]any{"scope": "platform", "value": 2, "reason": "x y z"}); r.Status != 403 {
		t.Fatalf("tenant changed the platform value: %d", r.Status)
	}
	if r := settingsPut(a, "bundles.max_active_per_org", map[string]any{"scope": "org", "value": 10, "reason": "x y z"}); r.Status != 403 {
		t.Fatalf("tenant raised its own job cap: %d", r.Status)
	}
	if r := a.do("GET", "/settings/export?scope=platform", nil); r.Status != 403 {
		t.Fatalf("tenant export: %d", r.Status)
	}
	if r := a.do("POST", "/settings/import", map[string]any{}); r.Status != 403 {
		t.Fatalf("tenant import: %d", r.Status)
	}
	// a non-administrator has no settings screen at all
	inv := a.do("POST", "/members", map[string]any{"name": "U", "email": "settings-user@example.com", "role": "company_user", "initial_password": "a-long-password-1"})
	if inv.Status != 201 {
		t.Fatalf("member: %d %s", inv.Status, inv.Body)
	}
	u := e.client()
	if r := u.do("POST", "/auth/login", map[string]any{"email": "settings-user@example.com", "password": "a-long-password-1"}); r.Status != 200 {
		t.Fatalf("login: %d", r.Status)
	} else {
		u.csrf = r.json(t)["csrf"].(string)
	}
	if r := u.do("GET", "/settings", nil); r.Status != 403 {
		t.Fatalf("company user read settings: %d", r.Status)
	}
	if r := settingsPut(u, "tasks.due_soon_days", map[string]any{"scope": "org", "value": 2, "reason": "x y z"}); r.Status != 403 {
		t.Fatalf("company user changed a setting: %d", r.Status)
	}
	// tenant A's value never reaches tenant B; B cannot address A's slot or change
	r := settingsPut(a, "tasks.due_soon_days", map[string]any{"scope": "org", "value": 6, "reason": "A only"})
	if r.Status != 200 {
		t.Fatalf("A: %d %s", r.Status, r.Body)
	}
	change := r.json(t)["id"].(string)
	if v, src := settingsEffective(t, b, "tasks.due_soon_days", ""); src != "default" || v.(float64) != 1 {
		t.Fatalf("A's value leaked to B: %v %s", v, src)
	}
	if r := settingsPut(b, "tasks.due_soon_days", map[string]any{"scope": "org", "scope_id": aOrg, "value": 9, "reason": "x y z"}); r.Status != 404 {
		t.Fatalf("B addressed A: %d", r.Status)
	}
	if r := b.do("POST", "/settings/changes/"+change+"/rollback", map[string]any{"reason": "x y z"}); r.Status != 404 {
		t.Fatalf("B rolled back A's change: %d", r.Status)
	}
	if h := b.do("GET", "/settings/tasks.due_soon_days/history", nil); strings.Contains(string(h.Body), change) {
		t.Fatalf("B sees A's history")
	}
	if r := b.do("GET", "/settings?org_id="+aOrg, nil); strings.Contains(string(r.Body), `"value":6`) {
		t.Fatalf("org_id query let B read A")
	}
	// tenants see only per-organisation keys
	if r := a.do("GET", "/settings", nil); strings.Contains(string(r.Body), "validation.rule_overrides") || strings.Contains(string(r.Body), "bundles.max_items") { // uploads.max_bytes is shown read-only (D-028)
		t.Fatalf("tenant sees platform keys")
	}
}

// Settings other workstreams handed over (Q pack thresholds, S learning
// thresholds, F wages address): a stored value replaces the deployment
// variable; until then the variable or the built-in default applies.
func TestSettingsHandedOverKeys(t *testing.T) {
	t.Setenv("RECORDS_PACK_SYNC_MAX_ITEMS", "90")
	e := newGovEnv(t)
	adm := e.persona(adminEmail("platform_admin"))
	checker := e.persona("checker.demo@records.example")
	if got := e.srv.packSettings(); got.SyncMaxItems != 90 || got.SyncMaxMonths != 3 {
		t.Fatalf("fallback: %+v", got)
	}
	if r := settingsPut(adm, "packs.sync_max_items", map[string]any{"scope": "platform", "value": 200, "reason": "larger quick packs"}); r.Status != 200 {
		t.Fatalf("packs: %d %s", r.Status, r.Body)
	}
	if got := e.srv.packSettings(); got.SyncMaxItems != 200 || !strings.Contains(got.Source, "settings registry") {
		t.Fatalf("registry value not used: %+v", got)
	}
	r := settingsPut(adm, "mapping.promotion_min_orgs", map[string]any{"scope": "platform", "value": 5, "reason": "stricter promotion"})
	if r.Status != 202 {
		t.Fatalf("promotion threshold is sensitive: %d %s", r.Status, r.Body)
	}
	if e.srv.learningSettings().PromotionMinOrgs != learnDefaultMinOrgs {
		t.Fatalf("pending threshold applied")
	}
	checker.do("POST", "/settings/changes/"+r.json(t)["id"].(string)+"/decision", map[string]any{"decision": "approve"})
	if e.srv.learningSettings().PromotionMinOrgs != 5 {
		t.Fatalf("approved threshold not applied")
	}
	if e.srv.wagesSiteURL() != "https://wages.complymgmt.ai" {
		t.Fatalf("wages default: %s", e.srv.wagesSiteURL())
	}
	settingsPut(adm, "integrations.wages_url", map[string]any{"scope": "platform", "value": "https://wages-uat.complymgmt.ai/", "reason": "test site"})
	if e.srv.wagesSiteURL() != "https://wages-uat.complymgmt.ai" {
		t.Fatalf("wages url: %s", e.srv.wagesSiteURL())
	}
	// externally versioned settings point at their schema
	if it := settingsItem(t, adm, "reminders.org_settings", ""); it["schema_endpoint"] != "/alerts/settings/schema" {
		t.Fatalf("schema link: %v", it)
	}
}
