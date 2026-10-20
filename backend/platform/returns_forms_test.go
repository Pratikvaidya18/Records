// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

import (
	"net/url"
	"strings"
	"testing"
)

func rftUniverse(t *testing.T, c *client, q string) []map[string]any {
	t.Helper()
	var out []map[string]any
	for cur := ""; ; {
		page := svcStatus(t, c.do("GET", "/returns/universe?limit=200"+q+cur, nil), 200, "universe")
		for _, it := range page["items"].([]any) {
			out = append(out, it.(map[string]any))
		}
		next, _ := page["next_cursor"].(string)
		if next == "" {
			return out
		}
		cur = "&cursor=" + next
	}
}

func rftFind(items []map[string]any, id string) map[string]any {
	for _, x := range items {
		if x["id"] == id {
			return x
		}
	}
	return nil
}

func TestReturnsUniverseIncludesTheFullUniverseWithoutDuplicates(t *testing.T) {
	e := returnsEnv(t)
	admin := e.login(personaEmail("company_admin"), DemoPassword)
	all := rftUniverse(t, admin, "")
	if len(all) < 372 {
		t.Fatalf("universe %d returns, want at least the 372 of the returns universe", len(all))
	}
	seen := map[string]string{}
	ru, merged := 0, 0
	for _, x := range all {
		id := x["id"].(string)
		if strings.HasPrefix(id, "ru:") {
			ru++
			if x["generic_form"] != true || x["mode"] == "" {
				t.Fatalf("universe return without generic flag or mode: %v", x)
			}
		} else if x["due_formula"] != "" {
			merged++
		}
		if !strings.HasPrefix(id, "ru:") {
			st, _ := x["state"].(string)
			for _, k := range rdDedupKeys(st, x["act_code"].(string), x["form"].(string), x["name"].(string), x["frequency"].(string)) {
				seen[k] = id
			}
		}
	}
	// no universe return repeats one the desk already held
	for _, x := range all {
		if id := x["id"].(string); strings.HasPrefix(id, "ru:") {
			st, _ := x["state"].(string)
			for _, k := range rdDedupKeys(st, x["act_code"].(string), x["form"].(string), x["name"].(string), x["frequency"].(string)) {
				if prev, dup := seen[k]; dup {
					t.Fatalf("universe return %s repeats %s (%s)", id, prev, k)
				}
			}
		}
	}
	if ru == 0 || merged == 0 {
		t.Fatalf("universe returns added %d, existing returns given a due formula %d", ru, merged)
	}
}

func TestReturnFormEditorReviewedVersions(t *testing.T) {
	e := returnsEnv(t)
	admin := e.login(personaEmail("company_admin"), DemoPassword)
	reviewer := e.login(personaEmail("reviewer"), DemoPassword)
	var rid string
	for _, x := range rftUniverse(t, admin, "&path=direct") {
		if strings.HasPrefix(x["id"].(string), "ru:") && x["generic_form"] == true {
			rid = x["id"].(string)
			break
		}
	}
	path := "/returns/forms/" + url.PathEscape(rid)
	cur := svcStatus(t, admin.do("GET", path, nil), 200, "form")
	if cur["applied_version"].(float64) != 0 || len(cur["current"].(map[string]any)["fields"].([]any)) == 0 {
		t.Fatalf("form %v", cur)
	}
	spec := map[string]any{"name": "Annual return (test)", "form": "Form T", "authority": "Inspector (test)", "mode": "offline",
		"steps": []string{"Sign", "Submit"}, "documents": []string{"Return"}, "copies": "Two", "signatures": "Employer", "due": "31 January",
		"due_formula": "annual:12:+1M:31",
		"fields": []map[string]any{{"id": "F1", "label": "Name of establishment", "kind": "text", "required": true},
			{"id": "F2", "label": "Wages paid", "kind": "money", "required": true, "binding": "month.gross"},
			{"id": "F3", "label": "Basic and DA", "kind": "money", "calc": "op.sum:earn.basic,earn.da"}},
		"tables": []map[string]any{{"id": "T1", "title": "Employees", "capacity": 50, "columns": []map[string]any{
			{"label": "Name", "kind": "text", "required": true, "binding": "emp.name"}, {"label": "Days worked", "kind": "number", "binding": "month.days_worked"}}}},
		"layout":   map[string]any{"orientation": "landscape", "title": "FORM T — Annual return", "header_lines": []string{"[See rule 9]"}, "footer_lines": []string{"Seal"}, "font_pt": 9},
		"verified": true, "verified_source": "Test Rules 1960, Form T (Gazette)", "verified_on": "2026-10-01"}
	bad := func(field string, mut func(m map[string]any)) {
		t.Helper()
		m := map[string]any{}
		for k, v := range spec {
			m[k] = v
		}
		mut(m)
		r := admin.do("PUT", path, map[string]any{"spec": m, "base_version": 0})
		if r.Status != 422 || !strings.Contains(string(r.Body), field) {
			t.Fatalf("%s accepted: %d %s", field, r.Status, r.Body)
		}
	}
	bad("fields.0.binding", func(m map[string]any) {
		m["fields"] = []map[string]any{{"id": "F1", "label": "x", "kind": "text", "binding": "emp.nonsense"}}
	})
	bad("fields.0.calc", func(m map[string]any) {
		m["fields"] = []map[string]any{{"id": "F1", "label": "x", "kind": "money", "calc": "op.sum:emp.name"}}
	})
	bad("due_formula", func(m map[string]any) { m["due_formula"] = "every:now" })
	bad("verified_source", func(m map[string]any) { m["verified_source"] = "" })
	bad("portal.url", func(m map[string]any) { m["mode"] = "online" })

	v1 := svcStatus(t, admin.do("PUT", path, map[string]any{"spec": spec, "base_version": 0, "note": "from the gazette"}), 200, "save v1")
	if v1["latest_version"].(float64) != 1 {
		t.Fatalf("v1 %v", v1["latest_version"])
	}
	svcStatus(t, admin.do("PUT", path, map[string]any{"spec": spec, "base_version": 0}), 409, "stale save")
	if u := rftFind(rftUniverse(t, admin, ""), rid); u["generic_form"] != true || u["verified"] == true {
		t.Fatalf("an unreviewed version is in use: %v", u)
	}
	svcStatus(t, admin.do("POST", path+"/apply", nil), 409, "apply unreviewed")
	ap := svcStatus(t, admin.do("POST", path+"/submit", map[string]any{"note": "please check"}), 201, "submit")
	apID := ap["approval_id"].(string)
	if r := admin.do("POST", "/approvals/"+apID+"/decision", map[string]any{"decision": "approve", "note": "self"}); r.Status < 400 {
		t.Fatalf("maker approved own form: %d", r.Status)
	}
	svcStatus(t, reviewer.do("POST", "/approvals/"+apID+"/decision", map[string]any{"decision": "approve", "note": "matches the gazette form"}), 200, "approve")
	got := svcStatus(t, admin.do("POST", path+"/apply", nil), 200, "apply")
	if got["applied_version"].(float64) != 1 {
		t.Fatalf("applied %v", got["applied_version"])
	}
	u := rftFind(rftUniverse(t, admin, ""), rid)
	if u["generic_form"] != false || u["verified"] != true || u["form_version"].(float64) != 1 || u["name"] != "Annual return (test)" || u["due_formula"] != "annual:12:+1M:31" {
		t.Fatalf("applied form not in use: %v", u)
	}
	// the workbench uses the reviewed fields for direct entry
	locs := svcStatus(t, admin.do("GET", "/locations", nil), 200, "locations")["locations"].([]any)
	d := svcStatus(t, admin.do("POST", "/workbench/drafts", map[string]any{"form_id": rid, "location_id": locs[0].(map[string]any)["id"], "period": "2025-12"}), 201, "draft")
	svcStatus(t, admin.do("PUT", "/workbench/drafts/"+d["id"].(string), map[string]any{"values": map[string]string{"F1": "Test", "F2": "100.00"}, "base_version": 0}), 200, "save draft")
	// another organisation keeps the built-in form
	other := e.client().mustRegister("rf.other@example.com")
	if x := rftFind(rftUniverse(t, other, ""), rid); x["generic_form"] != true {
		t.Fatalf("another org sees the edit: %v", x)
	}
	svcStatus(t, other.do("POST", "/approvals", map[string]any{"subject_type": "return_form", "subject_id": got["id"]}), 404, "cross-org subject")
	// a new version needs its own review
	spec["copies"] = "Three"
	svcStatus(t, admin.do("PUT", path, map[string]any{"spec": spec, "base_version": 1}), 200, "save v2")
	svcStatus(t, admin.do("POST", path+"/apply", nil), 409, "apply v2 unreviewed")
	if x := rftFind(rftUniverse(t, admin, ""), rid); x["form_version"].(float64) != 1 {
		t.Fatalf("v2 in use before review: %v", x)
	}
}

func TestReturnFormEditorKeepsTemplateCells(t *testing.T) {
	e := returnsEnv(t)
	admin := e.login(personaEmail("company_admin"), DemoPassword)
	path := "/returns/forms/" + url.PathEscape("tpl:C-L-CLRA-XXIV")
	cur := svcStatus(t, admin.do("GET", path, nil), 200, "template form")
	if cur["template_locked"] != true {
		t.Fatal("template not locked")
	}
	spec := cur["current"].(map[string]any)
	fields := spec["fields"].([]any)
	spec["fields"] = append(fields, map[string]any{"id": "ZZ9", "label": "Extra", "kind": "text"})
	r := admin.do("PUT", path, map[string]any{"spec": spec, "base_version": 0})
	if r.Status != 422 || !strings.Contains(string(r.Body), "owner's template") {
		t.Fatalf("template field added: %d %s", r.Status, r.Body)
	}
	spec["fields"] = fields
	fields[0].(map[string]any)["hint"] = "As on the licence"
	svcStatus(t, admin.do("PUT", path, map[string]any{"spec": spec, "base_version": 0}), 200, "relabel")
}
