// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"mime/multipart"
	"net/url"
	"strings"
	"testing"
)

func govPublishItems(t *testing.T, e *testEnv, author, checker, publisher *client, body map[string]any) string {
	t.Helper()
	r := author.do("POST", "/gov/releases", body)
	if r.Status != 201 {
		t.Fatalf("release: %d %s", r.Status, r.Body)
	}
	id := r.json(t)["id"].(string)
	if r := author.do("POST", "/gov/sandbox/runs", map[string]any{"release_id": id}); r.Status != 201 || r.json(t)["status"] != "passed" {
		t.Fatalf("sandbox: %d %s", r.Status, r.Body)
	}
	if r := author.do("POST", "/gov/releases/"+id+"/submit", map[string]any{}); r.Status != 200 {
		t.Fatalf("submit: %d %s", r.Status, r.Body)
	}
	checker.do("POST", "/gov/releases/"+id+"/review", map[string]any{"decision": "approve"})
	if r := publisher.do("POST", "/gov/releases/"+id+"/publish", map[string]any{}); r.Status != 200 {
		t.Fatalf("publish: %d %s", r.Status, r.Body)
	}
	return id
}

func TestGovObligationLibraryTemplatesAndResolver(t *testing.T) {
	e := newGovEnv(t)
	author := e.persona("author.demo@records.example")
	checker := e.persona("checker.demo@records.example")
	publisher := e.persona("publisher.demo@records.example")
	var sum map[string]any
	decodeInto(t, author.do("GET", "/gov/rr/summary", nil), &sum)
	counts := sum["counts"].(map[string]any)["register"].(map[string]any)
	if counts["total"].(float64) != 1519 || sum["source"].(map[string]any)["status"] != "owner_supplied_unverified" {
		t.Fatalf("summary: %v", sum)
	}
	var list struct {
		Items []govObligationRow `json:"items"`
		Total int                `json:"total"`
	}
	// State registers link to Act-aware library formats; the unresolved
	// registers left are mostly the central ("Common") ones every company sees.
	decodeInto(t, author.do("GET", "/gov/rr/obligations?kind=register&status=NOT_FOUND", nil), &list)
	if list.Total == 0 {
		t.Fatalf("no NOT_FOUND registers")
	}
	key := list.Items[0].Key
	var det map[string]any
	if r := author.do("GET", "/gov/rr/obligation?key="+url.QueryEscape(key), nil); r.Status != 200 {
		t.Fatalf("detail: %d", r.Status)
	} else {
		decodeInto(t, r, &det)
	}
	// invalid changes are refused; the checker cannot draft
	for _, bad := range []map[string]any{
		{"kind": "obligation_edit", "payload": map[string]any{"register_key": "nope", "fields": map[string]string{"remarks": "x"}}},
		{"kind": "obligation_edit", "payload": map[string]any{"register_key": key, "fields": map[string]string{"password": "x"}}},
		{"kind": "obligation_edit", "payload": map[string]any{"register_key": key, "fields": map[string]string{"remarks": "=cmd()"}}},
		{"kind": "match_config", "payload": map[string]any{"weight_form_id": 1, "high": 0.5, "review": 0.6, "low": 0.1}},
		{"kind": "variant", "payload": map[string]any{"register_key": key, "state": "Karnataka", "effective_from": "2026-13-01", "overrides": map[string]string{"frequency": "Monthly"}}},
		{"kind": "shell", "payload": map[string]any{}},
	} {
		if r := author.do("POST", "/gov/rr/changes", bad); r.Status != 422 && r.Status != 400 {
			t.Fatalf("bad change accepted: %v %d %s", bad, r.Status, r.Body)
		}
	}
	if r := checker.do("POST", "/gov/rr/changes", map[string]any{"kind": "obligation_edit", "payload": map[string]any{"register_key": key, "fields": map[string]string{"remarks": "x"}}}); r.Status != 403 {
		t.Fatalf("checker drafted: %d", r.Status)
	}
	// the tenant resolver lists it for a Karnataka company
	tenant := e.client().mustRegister("rr-tenant@example.com")
	tenant.sample()
	var res struct {
		Items []map[string]any `json:"items"`
	}
	decodeInto(t, tenant.do("GET", "/rr/template-resolver?status=NOT_FOUND", nil), &res)
	found := false
	for _, it := range res.Items {
		if it["register_key"] == key {
			found = true
		}
	}
	if !found {
		t.Fatalf("tenant resolver missing %s", key)
	}
	var st map[string]map[string]map[string]string
	decodeInto(t, tenant.do("GET", "/rr/template-status?key="+url.QueryEscape(key), nil), &st)
	if st["items"][key]["blocks_generation"] != "true" {
		t.Fatalf("NOT_FOUND does not block: %v", st)
	}
	// assign a template through a release: status becomes MAPPED
	formatID := ""
	for _, f := range e.srv.lib.All() {
		if f.ValidTo == "" {
			formatID = f.ID
			break
		}
	}
	r := author.do("POST", "/gov/rr/changes", map[string]any{"kind": "obligation_edit", "payload": map[string]any{"register_key": key, "template_format_id": formatID, "fields": map[string]string{"remarks": "Template assigned after review"}}})
	if r.Status != 201 {
		t.Fatalf("change: %d %s", r.Status, r.Body)
	}
	chg := r.json(t)["id"].(string)
	rel := govPublishItems(t, e, author, checker, publisher, map[string]any{"title": "Library: template assignment", "change_ids": []string{chg}})
	var relv map[string]any
	decodeInto(t, author.do("GET", "/gov/releases/"+rel, nil), &relv)
	if relv["impact"].(map[string]any)["templates"].(float64) != 1 {
		t.Fatalf("impact: %v", relv["impact"])
	}
	decodeInto(t, tenant.do("GET", "/rr/template-status?key="+url.QueryEscape(key), nil), &st)
	if st["items"][key]["status"] != "MAPPED" || st["items"][key]["format_id"] != formatID {
		t.Fatalf("assignment not live: %v", st)
	}
	// tenant confirmation of another unresolved register
	decodeInto(t, tenant.do("GET", "/rr/template-resolver", nil), &res)
	key2 := ""
	for _, it := range res.Items {
		if k, _ := it["register_key"].(string); k != key && key2 == "" {
			key2 = k
		}
	}
	if key2 == "" {
		t.Fatalf("tenant resolver has no second register: %v", res.Items)
	}
	if r := tenant.do("POST", "/rr/template-resolver", map[string]any{"register_key": key2, "format_id": formatID, "approved": true}); r.Status != 200 {
		t.Fatalf("tenant confirm: %d %s", r.Status, r.Body)
	}
	decodeInto(t, tenant.do("GET", "/rr/template-status?key="+url.QueryEscape(key2), nil), &st)
	if st["items"][key2]["status"] != "RESOLVED" {
		t.Fatalf("tenant resolution: %v", st)
	}
	var q map[string]any
	decodeInto(t, author.do("GET", "/gov/rr/queue?state=Karnataka", nil), &q)
	if len(q["items"].([]any)) == 0 {
		t.Fatalf("queue empty")
	}
	// retirement stamps ValidTo from the retirement date
	r = author.do("POST", "/gov/rr/changes", map[string]any{"kind": "template_retire", "payload": map[string]any{"format_id": formatID, "retire_from": "2027-04-01", "reason": "Superseded by the state's Labour Code form"}})
	if r.Status != 201 {
		t.Fatalf("retire: %d %s", r.Status, r.Body)
	}
	govPublishItems(t, e, author, checker, publisher, map[string]any{"title": "Retire", "change_ids": []string{r.json(t)["id"].(string)}})
	if f, _ := e.srv.lib.Get(formatID); f.ValidTo != "2027-03-31" {
		t.Fatalf("retirement not applied: %q", f.ValidTo)
	}
	// matching preview and scope test
	if r := author.do("POST", "/gov/rr/matching/preview", map[string]any{"weight_form_id": 0.5, "weight_name": 0.1, "weight_state": 0.3, "weight_act": 0.1, "high": 0.8, "review": 0.6, "low": 0.3}); r.Status != 200 {
		t.Fatalf("match preview: %d %s", r.Status, r.Body)
	}
	var sc map[string]any
	decodeInto(t, author.do("POST", "/gov/rr/scope-test", map[string]any{"state": "Karnataka", "establishment_types": []string{"shop"}, "headcount": 25}), &sc)
	if sc["total"].(float64) == 0 {
		t.Fatalf("scope test: %v", sc)
	}
}

func TestGovTemplateZipIngest(t *testing.T) {
	e := newGovEnv(t)
	author := e.persona("author.demo@records.example")
	var zbuf bytes.Buffer
	zw := zip.NewWriter(&zbuf)
	xlsx, _ := writeXLSX([]xlsxSheet{{Name: "Form XIII", Rows: [][]string{{"Register of workmen"}, {}, {"Sl. No.", "Name of workman", "Father's name", "Date of entry"}}}})
	for name, body := range map[string][]byte{"Karnataka/CLRA/Form_XIII_Register.xlsx": xlsx, "../evil.xlsx": xlsx, "Karnataka/CLRA/readme.exe": []byte("MZ"), "Central/EPF/Form_12A.docx": []byte("PK")} {
		w, _ := zw.Create(name)
		w.Write(body)
	}
	zw.Close()
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	fw, _ := mw.CreateFormFile("file", "templates.zip")
	fw.Write(zbuf.Bytes())
	mw.Close()
	r := author.raw("POST", "/gov/rr/assets/zip", &buf, mw.FormDataContentType(), map[string]string{"X-CSRF-Token": author.csrf})
	if r.Status != 201 {
		t.Fatalf("zip: %d %s", r.Status, r.Body)
	}
	var out struct {
		Ingested int      `json:"ingested"`
		Skipped  []string `json:"skipped"`
		Assets   []struct {
			ID     string `json:"asset_id"`
			State  string `json:"inferred_state"`
			FormID string `json:"inferred_form_id"`
			Type   string `json:"file_type"`
		} `json:"assets"`
	}
	json.Unmarshal(r.Body, &out)
	if out.Ingested != 2 || len(out.Skipped) != 2 {
		t.Fatalf("ingest: %+v", out)
	}
	var x string
	for _, a := range out.Assets {
		if a.Type == "xlsx" {
			x = a.ID
			if a.State != "Karnataka" || a.FormID != "Form XIII" {
				t.Fatalf("inferred: %+v", a)
			}
		}
	}
	var pv map[string]any
	decodeInto(t, author.do("GET", "/gov/rr/assets/"+x+"/preview", nil), &pv)
	if pv["available"] != true || !strings.Contains(string(govJSON(pv)), "Name of workman") {
		t.Fatalf("preview: %v", pv)
	}
	r = author.do("POST", "/gov/rr/assets/"+x+"/layout", map[string]string{})
	if r.Status != 201 || !strings.Contains(string(r.Body), "emp.father_or_spouse") {
		t.Fatalf("mapping studio: %d %s", r.Status, r.Body)
	}
}
