// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"interim-registers/compliance"
	"interim-registers/library"
	"interim-registers/render"
	"interim-registers/statutory"
	"interim-registers/workforce"
)

// newGovEnv runs the server with the real catalogue, the real compliance
// engine and the real statutory renderer (PDF printing faked, no XLSX), and
// seeds the platform org and its governance personas.
func newGovEnv(t *testing.T) *testEnv {
	t.Helper()
	return newGovEnvWorkbook(t, true, "")
}

// newGovEnvWorkbook is newGovEnv with the workbook (XLSX) step switched on
// (skipXLSX false) and, optionally, another python interpreter. A preview or
// release runs that step, so tests of what a layout can render need it on.
func newGovEnvWorkbook(t *testing.T, skipXLSX bool, python string) *testEnv {
	t.Helper()
	lib, err := library.Load()
	if err != nil {
		t.Fatal(err)
	}
	eng, err := compliance.New()
	if err != nil {
		t.Fatal(err)
	}
	formats, _ := filepath.Abs("../../formats/source")
	fake := func(ctx context.Context, html []byte, p render.PrintPlan) ([]byte, render.PrintInfo, error) {
		return append([]byte("%PDF-1.4 fake "), html...), render.PrintInfo{Engine: "fake", Planned: len(p.Pages)}, nil
	}
	rend := statutory.New(statutory.Config{FormatsDir: formats, Print: fake, SkipXLSX: skipXLSX, Python: python})
	dir := t.TempDir()
	clock := &testClock{t: time.Date(2026, 10, 18, 9, 0, 0, 0, time.UTC)}
	srv, err := NewServer(Config{DataDir: dir, Clock: clock.Now, TestModePayments: true}, lib, rend, eng)
	if err != nil {
		t.Fatal(err)
	}
	if err := srv.SeedPlatform(); err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	mux.Handle("/api/v2/", srv.Handler())
	hs := httptest.NewServer(mux)
	e := &testEnv{t: t, srv: srv, http: hs, clock: clock, dir: dir}
	t.Cleanup(func() { hs.Close(); srv.Close() })
	return e
}

func (e *testEnv) persona(email string) *client {
	e.t.Helper()
	c := e.client()
	r := c.do("POST", "/auth/login", map[string]any{"email": email, "password": DemoPassword})
	if r.Status != 200 {
		e.t.Fatalf("login %s: %d %s", email, r.Status, r.Body)
	}
	c.csrf = r.json(e.t)["csrf"].(string)
	return c
}

func decodeInto(t *testing.T, r resp, v any) {
	t.Helper()
	if err := json.Unmarshal(r.Body, v); err != nil {
		t.Fatalf("decode %d: %v %s", r.Status, err, r.Body)
	}
}

type layoutResp struct {
	ID       string         `json:"id"`
	FormatID string         `json:"format_id"`
	Revision int            `json:"revision"`
	Draft    GovLayoutDraft `json:"draft"`
}

// buildDemoLayout creates a blank layout from blocks with a scope and a
// test case expecting exact values for the first Bengaluru employee.
func buildDemoLayout(t *testing.T, author *client) layoutResp {
	t.Helper()
	r := author.do("POST", "/gov/layouts", map[string]any{"start": "blank", "title": "Synthetic client wage sheet"})
	if r.Status != 201 {
		t.Fatalf("create: %d %s", r.Status, r.Body)
	}
	var l layoutResp
	decodeInto(t, r, &l)
	d := l.Draft
	d.Entry.ActCode, d.Entry.State, d.Entry.FormCode, d.Entry.EstTypes = "se", "Karnataka", "Client form 1", []string{"shop", "commercial"}
	for _, b := range govBlocks {
		if b.ID == "employee_identity" || b.ID == "wage_components" {
			for _, c := range b.Columns {
				c.Key = "c" + strings.ReplaceAll(strings.ToLower(c.Binding), ".", "_")
				c.Key = c.Key[:min(16, len(c.Key))]
				d.Entry.Columns = append(d.Entry.Columns, c)
			}
		}
	}
	// keys must be unique and match ^[a-z0-9_]{1,16}$
	for i := range d.Entry.Columns {
		d.Entry.Columns[i].Key = "k" + string(rune('a'+i/26)) + string(rune('a'+i%26))
	}
	d.LocalLanguage = "kn"
	d.LocalLabels = map[string]string{"kac": "ಹೆಸರು"}
	d.Page.Orientation = "landscape"
	d.Tests = []GovLayoutTest{{ID: "t1", Name: "Bengaluru September", Kind: "positive", Dataset: "demo_one", Location: "Bengaluru HQ office", Period: "2026-09"}}
	r = author.do("PUT", "/gov/layouts/"+l.ID, map[string]any{"expected_revision": l.Revision, "draft": d})
	if r.Status != 200 {
		t.Fatalf("save: %d %s", r.Status, r.Body)
	}
	decodeInto(t, r, &l)
	return l
}

func TestGovRolesAndPlatformOnly(t *testing.T) {
	e := newGovEnv(t)
	author := e.persona("author.demo@records.example")
	me := author.do("GET", "/me", nil).json(t)
	if me["workspace"] != "governance" || me["role"] != "compliance_author" {
		t.Fatalf("me: %v", me)
	}
	if r := author.do("GET", "/gov/fields", nil); r.Status != 200 {
		t.Fatalf("fields: %d", r.Status)
	}
	// a tenant admin has no governance capability
	tenant := e.client().mustRegister("tenant-gov@example.com")
	if r := tenant.do("GET", "/gov/layouts", nil); r.Status != 403 {
		t.Fatalf("tenant reached governance: %d", r.Status)
	}
	// the checker cannot write layouts; the publisher cannot review
	checker := e.persona("checker.demo@records.example")
	if r := checker.do("POST", "/gov/layouts", map[string]any{"start": "blank"}); r.Status != 403 {
		t.Fatalf("checker created a layout: %d", r.Status)
	}
	// labels are public and empty by default
	var lab map[string]any
	decodeInto(t, e.client().do("GET", "/config/labels", nil), &lab)
	if len(lab["labels"].(map[string]any)) != 0 {
		t.Fatalf("labels: %v", lab)
	}
}

func TestGovBuilderRejectsCodeAndInvalidBindings(t *testing.T) {
	e := newGovEnv(t)
	author := e.persona("author.demo@records.example")
	l := buildDemoLayout(t, author)
	for _, bad := range []string{"op.sum:earn.basic+1", "op.eval:1", "javascript:alert(1)", "{{constructor.constructor('x')()}}", "op.sum:earn.basic", "op.product:emp.name,earn.basic", "op.count:att=X", "op.sum:op.sum:earn.basic,earn.da,earn.hra"} {
		d := l.Draft
		d.Entry.Columns = append([]workforce.Column(nil), d.Entry.Columns...)
		d.Entry.Columns[0].Binding = bad
		r := author.do("PUT", "/gov/layouts/"+l.ID, map[string]any{"expected_revision": l.Revision, "draft": d})
		if r.Status != 422 || !strings.Contains(string(r.Body), "unsafe_draft") {
			t.Fatalf("binding %q accepted: %d %s", bad, r.Status, r.Body)
		}
	}
	// formula text in a heading fails validation
	d := l.Draft
	d.Entry.Columns = append([]workforce.Column(nil), d.Entry.Columns...)
	d.Entry.Columns[1].Label = "=HYPERLINK(\"http://x\")"
	r := author.do("PUT", "/gov/layouts/"+l.ID, map[string]any{"expected_revision": l.Revision, "draft": d})
	if r.Status != 200 {
		t.Fatalf("save: %d %s", r.Status, r.Body)
	}
	decodeInto(t, r, &l)
	var v govLayoutValidation
	decodeInto(t, author.do("POST", "/gov/layouts/"+l.ID+"/validate", map[string]any{}), &v)
	if v.OK || !hasIssue(v.Issues, "unsafe_text") {
		t.Fatalf("formula heading passed: %+v", v.Issues)
	}
	// stale revision
	r = author.do("PUT", "/gov/layouts/"+l.ID, map[string]any{"expected_revision": l.Revision - 1, "draft": l.Draft})
	if r.Status != 409 {
		t.Fatalf("stale save: %d", r.Status)
	}
}

func hasIssue(is []govIssue, code string) bool {
	for _, i := range is {
		if i.Code == code {
			return true
		}
	}
	return false
}

func TestGovValidationRunsTestsThroughRenderer(t *testing.T) {
	e := newGovEnv(t)
	author := e.persona("author.demo@records.example")
	l := buildDemoLayout(t, author)
	var v govLayoutValidation
	decodeInto(t, author.do("POST", "/gov/layouts/"+l.ID+"/validate", map[string]any{}), &v)
	if !v.Inspectable || len(v.Tests) != 1 || v.Tests[0].Rows != 1 || v.PageSize == "" {
		t.Fatalf("validation: %+v", v)
	}
	if !v.OK {
		t.Fatalf("expected a valid layout: %+v", v.Issues)
	}
	// expected cell values: the Basic + DA calculation equals basic + da of the row
	demo := govDemoSet()
	req, _ := demo.request(workforce.FormatEntry{}, l.Draft.Tests[0])
	m := req.Months[0]
	sum, _, _ := compliance.ParseDec(m.Earnings["basic"])
	da, _, _ := compliance.ParseDec(m.Earnings["da"])
	want := compliance.Money(sum.Add(sum, da))
	key := ""
	for _, c := range l.Draft.Entry.Columns {
		if c.Binding == "op.sum:earn.basic,earn.da" {
			key = c.Key
		}
	}
	d := l.Draft
	d.Tests[0].Expect = []GovLayoutTestValue{{Row: 1, Column: key, Value: want}, {Row: 1, Column: l.Draft.Entry.Columns[2].Key, Value: req.Employees[0].Name}}
	r := author.do("PUT", "/gov/layouts/"+l.ID, map[string]any{"expected_revision": l.Revision, "draft": d})
	decodeInto(t, r, &l)
	decodeInto(t, author.do("POST", "/gov/layouts/"+l.ID+"/validate", map[string]any{}), &v)
	if !v.OK || !v.Tests[0].Passed {
		t.Fatalf("expected values failed: %+v %+v", v.Tests, v.Issues)
	}
	d = l.Draft
	d.Tests[0].Expect[0].Value = "1.00"
	decodeInto(t, author.do("PUT", "/gov/layouts/"+l.ID, map[string]any{"expected_revision": l.Revision, "draft": d}), &l)
	decodeInto(t, author.do("POST", "/gov/layouts/"+l.ID+"/validate", map[string]any{}), &v)
	if v.OK || v.Tests[0].Passed || !hasIssue(v.Issues, "test_failed") {
		t.Fatalf("wrong expected value passed: %+v", v.Tests)
	}
	// preview goes through the renderer and returns a PDF
	r = author.do("POST", "/gov/layouts/"+l.ID+"/preview", map[string]any{"test_id": "t1"})
	if r.Status != 200 || !strings.HasPrefix(string(r.Body), "%PDF") || r.Header.Get("X-Preview-Pages") == "" {
		t.Fatalf("preview: %d %s", r.Status, r.Body)
	}
	// unbound column is reported before approval
	d = l.Draft
	d.Entry.Columns = append(d.Entry.Columns, workforce.Column{Key: "zz", Label: "Unbound"})
	decodeInto(t, author.do("PUT", "/gov/layouts/"+l.ID, map[string]any{"expected_revision": l.Revision, "draft": d}), &l)
	decodeInto(t, author.do("POST", "/gov/layouts/"+l.ID+"/validate", map[string]any{}), &v)
	if !hasIssue(v.Issues, "missing_binding") || len(v.Missing) == 0 {
		t.Fatalf("missing binding not shown: %+v %+v", v.Issues, v.Missing)
	}
	// history and restore
	var full map[string]any
	decodeInto(t, author.do("GET", "/gov/layouts/"+l.ID, nil), &full)
	if len(full["history"].([]any)) < 4 {
		t.Fatalf("history: %v", full["history"])
	}
	r = author.do("POST", "/gov/layouts/"+l.ID+"/restore", map[string]any{"revision": 2, "expected_revision": l.Revision})
	decodeInto(t, r, &l)
	if r.Status != 200 || len(l.Draft.Entry.Columns) == len(d.Entry.Columns) {
		t.Fatalf("restore: %d", r.Status)
	}
	var diff map[string]any
	decodeInto(t, author.do("GET", "/gov/layouts/"+l.ID+"/diff?from=1&to=current", nil), &diff)
	if len(diff["changes"].([]any)) == 0 {
		t.Fatalf("diff empty")
	}
}

func TestGovOverflowShownBeforeApproval(t *testing.T) {
	e := newGovEnv(t)
	author := e.persona("author.demo@records.example")
	l := buildDemoLayout(t, author)
	d := l.Draft
	for i := 0; i < 70; i++ {
		d.Entry.Columns = append(d.Entry.Columns, workforce.Column{Key: "w" + string(rune('a'+i/26)) + string(rune('a'+i%26)), Label: "Permanent address of the employee as recorded", Binding: "emp.permanent_address", Confidence: 1})
	}
	decodeInto(t, author.do("PUT", "/gov/layouts/"+l.ID, map[string]any{"expected_revision": l.Revision, "draft": d}), &l)
	var v govLayoutValidation
	decodeInto(t, author.do("POST", "/gov/layouts/"+l.ID+"/validate", map[string]any{}), &v)
	if v.OK || len(v.Overflow) == 0 || !hasIssue(v.Issues, "overflow") {
		t.Fatalf("overflow not reported: %+v", v.Issues)
	}
}

// TestGovReleaseSeparationPublishRollback is the full maker-checker-publisher
// path: evidence is required, self-review and maker/checker publication are
// refused, publication adds a library version usable by a tenant bundle, and
// rollback restores the previous version.
func TestGovReleaseSeparationPublishRollback(t *testing.T) {
	e := newGovEnv(t)
	author := e.persona("author.demo@records.example")
	checker := e.persona("checker.demo@records.example")
	publisher := e.persona("publisher.demo@records.example")
	l := buildDemoLayout(t, author)

	var rel map[string]any
	r := author.do("POST", "/gov/releases", map[string]any{"title": "Client wage sheet v1", "layout_ids": []string{l.ID}})
	if r.Status != 201 {
		t.Fatalf("release: %d %s", r.Status, r.Body)
	}
	decodeInto(t, r, &rel)
	id := rel["id"].(string)
	if r := author.do("POST", "/gov/releases/"+id+"/submit", map[string]any{}); r.Status != 409 || !strings.Contains(string(r.Body), "evidence_required") {
		t.Fatalf("submit without evidence: %d %s", r.Status, r.Body)
	}
	if r := checker.do("POST", "/gov/releases/"+id+"/submit", map[string]any{}); r.Status != 403 {
		t.Fatalf("checker submitted: %d", r.Status)
	}
	var run map[string]any
	r = author.do("POST", "/gov/sandbox/runs", map[string]any{"release_id": id})
	decodeInto(t, r, &run)
	if r.Status != 201 || run["status"] != "passed" || run["result_hash"] == "" {
		t.Fatalf("sandbox: %d %s", r.Status, r.Body)
	}
	// a later edit makes the evidence stale
	d := l.Draft
	d.Entry.FormCode = "Client form 1A"
	decodeInto(t, author.do("PUT", "/gov/layouts/"+l.ID, map[string]any{"expected_revision": l.Revision, "draft": d}), &l)
	if r := author.do("POST", "/gov/releases/"+id+"/submit", map[string]any{}); r.Status != 409 || !strings.Contains(string(r.Body), "evidence_stale") {
		t.Fatalf("stale evidence accepted: %d %s", r.Status, r.Body)
	}
	if r := checker.do("POST", "/gov/sandbox/runs", map[string]any{"release_id": id}); r.Status != 201 {
		t.Fatalf("checker sandbox: %d", r.Status)
	}
	if r := author.do("POST", "/gov/releases/"+id+"/submit", map[string]any{"note": "ready"}); r.Status != 200 {
		t.Fatalf("submit: %d %s", r.Status, r.Body)
	}
	// author is a maker: no review capability at all; with it, still no self-review
	if r := author.do("POST", "/gov/releases/"+id+"/review", map[string]any{"decision": "approve"}); r.Status != 403 {
		t.Fatalf("author reviewed: %d", r.Status)
	}
	if r := publisher.do("POST", "/gov/releases/"+id+"/publish", map[string]any{}); r.Status != 409 {
		t.Fatalf("published before approval: %d", r.Status)
	}
	if r := checker.do("POST", "/gov/releases/"+id+"/review", map[string]any{"decision": "approve", "note": "evidence checked"}); r.Status != 200 {
		t.Fatalf("review: %d %s", r.Status, r.Body)
	}
	if r := checker.do("POST", "/gov/releases/"+id+"/publish", map[string]any{}); r.Status != 403 {
		t.Fatalf("checker published: %d", r.Status)
	}
	if r := publisher.do("POST", "/gov/releases/"+id+"/publish", map[string]any{"note": "go", "effective_from": "2026-01-01"}); r.Status != 200 {
		t.Fatalf("publish: %d %s", r.Status, r.Body)
	}
	// the format is in the public library and in a tenant bundle
	if r := e.client().do("GET", "/library/"+l.FormatID, nil); r.Status != 200 || !strings.Contains(string(r.Body), "Client form 1A") {
		t.Fatalf("library: %d %s", r.Status, r.Body)
	}
	tenant := e.client().mustRegister("tenant-bundle@example.com")
	ds := tenant.sample()
	r = tenant.do("POST", "/bundles", map[string]any{"dataset_id": ds, "period_from": "2026-09", "period_to": "2026-09", "format_ids": []string{l.FormatID}})
	if r.Status != 202 {
		t.Fatalf("bundle: %d %s", r.Status, r.Body)
	}
	b := tenant.waitBundle(r.json(t)["id"].(string))
	if b["done"].(float64) < 1 {
		t.Fatalf("bundle did not render the published format: %v", b)
	}
	// a second version, then rollback restores version 1
	decodeInto(t, author.do("GET", "/gov/layouts/"+l.ID, nil), &l)
	d = l.Draft
	d.Entry.FormCode = "Client form 1B"
	decodeInto(t, author.do("PUT", "/gov/layouts/"+l.ID, map[string]any{"expected_revision": l.Revision, "draft": d}), &l)
	decodeInto(t, author.do("POST", "/gov/releases", map[string]any{"title": "v2", "layout_ids": []string{l.ID}}), &rel)
	id2 := rel["id"].(string)
	author.do("POST", "/gov/sandbox/runs", map[string]any{"release_id": id2})
	author.do("POST", "/gov/releases/"+id2+"/submit", map[string]any{})
	checker.do("POST", "/gov/releases/"+id2+"/review", map[string]any{"decision": "approve"})
	if r := publisher.do("POST", "/gov/releases/"+id2+"/publish", map[string]any{"effective_from": "2026-10-01"}); r.Status != 200 {
		t.Fatalf("publish v2: %d %s", r.Status, r.Body)
	}
	if r := e.client().do("GET", "/library/"+l.FormatID, nil); !strings.Contains(string(r.Body), "Client form 1B") {
		t.Fatalf("v2 not live")
	}
	if r := publisher.do("POST", "/gov/releases/"+id+"/rollback", map[string]any{"note": "x"}); r.Status != 409 {
		t.Fatalf("rolled back a superseded release: %d", r.Status)
	}
	if r := author.do("POST", "/gov/releases/"+id2+"/rollback", map[string]any{"note": "x"}); r.Status != 403 {
		t.Fatalf("author rolled back: %d", r.Status)
	}
	if r := publisher.do("POST", "/gov/releases/"+id2+"/rollback", map[string]any{"note": "wrong heading"}); r.Status != 200 {
		t.Fatalf("rollback: %d %s", r.Status, r.Body)
	}
	if r := e.client().do("GET", "/library/"+l.FormatID, nil); !strings.Contains(string(r.Body), "Client form 1A") {
		t.Fatalf("rollback did not restore v1: %s", r.Body)
	}
	var pubs map[string]any
	decodeInto(t, publisher.do("GET", "/gov/publications", nil), &pubs)
	if len(pubs["items"].([]any)) != 2 {
		t.Fatalf("publications: %v", pubs)
	}
	// persisted: a restart reloads the published library
	e.srv.Close()
	srv2, err := NewServer(Config{DataDir: e.dir, Clock: e.clock.Now}, e.srv.gov.baseLib, e.srv.rend, e.srv.gov.engine)
	if err != nil {
		t.Fatal(err)
	}
	defer srv2.Close()
	if _, ok := srv2.lib.Get(l.FormatID); !ok {
		t.Fatalf("publication not reloaded")
	}
}

func TestGovOrgScopedLayoutVisibleToThatOrgOnly(t *testing.T) {
	e := newGovEnv(t)
	tenant := e.client().mustRegister("scoped@example.com")
	other := e.client().mustRegister("other@example.com")
	author := e.persona("author.demo@records.example")
	checker := e.persona("checker.demo@records.example")
	publisher := e.persona("publisher.demo@records.example")
	l := buildDemoLayout(t, author)
	r := author.do("PUT", "/gov/layouts/"+l.ID, map[string]any{"expected_revision": l.Revision, "draft": l.Draft, "scope": "org", "target_org_id": tenant.org})
	if r.Status != 200 {
		t.Fatalf("scope: %d %s", r.Status, r.Body)
	}
	var rel map[string]any
	decodeInto(t, author.do("POST", "/gov/releases", map[string]any{"title": "scoped", "layout_ids": []string{l.ID}}), &rel)
	id := rel["id"].(string)
	author.do("POST", "/gov/sandbox/runs", map[string]any{"release_id": id})
	author.do("POST", "/gov/releases/"+id+"/submit", map[string]any{})
	checker.do("POST", "/gov/releases/"+id+"/review", map[string]any{"decision": "approve"})
	if r := publisher.do("POST", "/gov/releases/"+id+"/publish", map[string]any{"effective_from": "2026-01-01"}); r.Status != 200 {
		t.Fatalf("publish: %d %s", r.Status, r.Body)
	}
	if r := tenant.do("GET", "/library/"+l.FormatID, nil); r.Status != 200 {
		t.Fatalf("target org cannot see it: %d", r.Status)
	}
	if r := other.do("GET", "/library/"+l.FormatID, nil); r.Status != 404 {
		t.Fatalf("other org sees it: %d", r.Status)
	}
	if r := e.client().do("GET", "/library/"+l.FormatID, nil); r.Status != 404 {
		t.Fatalf("public sees it: %d", r.Status)
	}
}

func TestGovRulesLayeredOverrideAndSandboxDiff(t *testing.T) {
	e := newGovEnv(t)
	author := e.persona("author.demo@records.example")
	checker := e.persona("checker.demo@records.example")
	publisher := e.persona("publisher.demo@records.example")
	src := map[string]any{"source": "S.O. 9999(E) dated 01 Oct 2026 (synthetic test notification)", "status": "corroborated_secondary"}
	base := map[string]any{"key": "esi.wage_ceiling", "jurisdiction": "Central", "value": "25000.00", "effective_from": "2026-09-01",
		"provenance": src, "reason": "test"}
	// no source → refused
	bad := map[string]any{}
	for k, v := range base {
		bad[k] = v
	}
	bad["provenance"] = map[string]any{"source": "", "status": "corroborated_secondary"}
	if r := author.do("POST", "/gov/rules", bad); r.Status != 422 {
		t.Fatalf("unsourced rule accepted: %d", r.Status)
	}
	bad["provenance"] = src
	bad["value"] = "25,000"
	if r := author.do("POST", "/gov/rules", bad); r.Status != 422 {
		t.Fatalf("bad decimal accepted: %d", r.Status)
	}
	bad["value"], bad["effective_to"] = "25000.00", "2026-01-01"
	if r := author.do("POST", "/gov/rules", bad); r.Status != 422 {
		t.Fatalf("date order accepted: %d", r.Status)
	}
	// overlapping without supersedes → refused; with supersedes → draft
	if r := author.do("POST", "/gov/rules", base); r.Status != 422 || !strings.Contains(string(r.Body), "overlapping_interval") {
		t.Fatalf("overlap accepted: %d %s", r.Status, r.Body)
	}
	base["supersedes"] = true
	r := author.do("POST", "/gov/rules", base)
	if r.Status != 201 {
		t.Fatalf("rule: %d %s", r.Status, r.Body)
	}
	ruleID := r.json(t)["id"].(string)
	var rel map[string]any
	decodeInto(t, author.do("POST", "/gov/releases", map[string]any{"title": "ESI ceiling", "rule_ids": []string{ruleID}}), &rel)
	id := rel["id"].(string)
	var run struct {
		Status string           `json:"status"`
		Rules  *govSandboxRules `json:"rules"`
	}
	decodeInto(t, checker.do("POST", "/gov/sandbox/runs", map[string]any{"release_id": id}), &run)
	if run.Status != "passed" || run.Rules == nil || len(run.Rules.Params) == 0 {
		t.Fatalf("sandbox rules: %+v", run.Rules)
	}
	author.do("POST", "/gov/releases/"+id+"/submit", map[string]any{})
	checker.do("POST", "/gov/releases/"+id+"/review", map[string]any{"decision": "approve"})
	if r := publisher.do("POST", "/gov/releases/"+id+"/publish", map[string]any{}); r.Status != 200 {
		t.Fatalf("publish: %d %s", r.Status, r.Body)
	}
	// the runtime engine now uses the published value for October, not September
	eng := e.srv.comp.(govEngineView).Engine()
	if p, ok := eng.Registry().Lookup("esi.wage_ceiling", "Central", "", "2026-10-15"); !ok || p.Value != "25000.00" {
		t.Fatalf("override not active: %+v", p)
	}
	if p, ok := eng.Registry().Lookup("esi.wage_ceiling", "Central", "", "2026-08-15"); !ok || p.Value == "25000.00" {
		t.Fatalf("override leaked before its date: %+v", p)
	}
	var params map[string]any
	decodeInto(t, author.do("GET", "/gov/params?date=2026-10-15", nil), &params)
	if !strings.Contains(string(govJSON(params)), `"origin":"published"`) {
		t.Fatalf("params do not show the published version")
	}
	// rollback restores the embedded value
	if r := publisher.do("POST", "/gov/releases/"+id+"/rollback", map[string]any{"note": "withdrawn"}); r.Status != 200 {
		t.Fatalf("rollback: %d", r.Status)
	}
	eng = e.srv.comp.(govEngineView).Engine()
	if p, _ := eng.Registry().Lookup("esi.wage_ceiling", "Central", "", "2026-10-15"); p.Value == "25000.00" {
		t.Fatalf("rollback kept the override")
	}
}

func TestGovConfigLabelsSchemaAndPublication(t *testing.T) {
	e := newGovEnv(t)
	author := e.persona("author.demo@records.example")
	checker := e.persona("checker.demo@records.example")
	publisher := e.persona("publisher.demo@records.example")
	for _, bad := range []map[string]any{
		{"labels": map[string]string{"NOPE01": "x"}},
		{"labels": map[string]string{"GOV01": ""}},
		{"labels": map[string]string{"GOV01": "<b>x</b>"}},
		{"labels": map[string]string{"RUN08": "Optional checks"}},
		{"labels": map[string]string{"GOV01": strings.Repeat("x", 61)}},
		{"workflow": map[string]bool{"run_scripts": true}},
	} {
		if r := author.do("POST", "/gov/config", bad); r.Status != 422 {
			t.Fatalf("bad config accepted: %v %d", bad, r.Status)
		}
	}
	r := author.do("POST", "/gov/config", map[string]any{"labels": map[string]string{"GOV01": "Register builder"}, "workflow": map[string]bool{"require_approval_before_download": true}})
	if r.Status != 201 {
		t.Fatalf("config: %d %s", r.Status, r.Body)
	}
	cfg := r.json(t)["id"].(string)
	var rel map[string]any
	decodeInto(t, author.do("POST", "/gov/releases", map[string]any{"title": "labels", "config_ids": []string{cfg}}), &rel)
	id := rel["id"].(string)
	author.do("POST", "/gov/sandbox/runs", map[string]any{"release_id": id})
	author.do("POST", "/gov/releases/"+id+"/submit", map[string]any{})
	checker.do("POST", "/gov/releases/"+id+"/review", map[string]any{"decision": "approve"})
	if r := publisher.do("POST", "/gov/releases/"+id+"/publish", map[string]any{}); r.Status != 200 {
		t.Fatalf("publish: %d %s", r.Status, r.Body)
	}
	var lab struct {
		Labels   map[string]any
		Workflow map[string]any
	}
	decodeInto(t, e.client().do("GET", "/config/labels", nil), &lab)
	if lab.Labels["GOV01"] != "Register builder" || lab.Workflow["require_approval_before_download"] != true || !e.srv.GovWorkflowToggle("require_approval_before_download") {
		t.Fatalf("labels not published: %v", lab)
	}
}

func TestGovScreensMatchMenuConfig(t *testing.T) {
	b, err := readRepoFile("../../docs/design/Records_UI_UX/MENU_CONFIG.json")
	if err != nil {
		t.Skip(err)
	}
	var mc struct {
		Screens []struct{ ID, Title string } `json:"screens"`
	}
	if err := json.Unmarshal(b, &mc); err != nil {
		t.Fatal(err)
	}
	if len(mc.Screens) != len(govScreens) {
		t.Fatalf("MENU_CONFIG has %d screens, govScreens %d", len(mc.Screens), len(govScreens))
	}
	for _, s := range mc.Screens {
		if govScreens[s.ID] != s.Title {
			t.Fatalf("screen %s: %q vs %q", s.ID, govScreens[s.ID], s.Title)
		}
	}
}

func TestGovFieldsAreValidBindings(t *testing.T) {
	for _, f := range library.Fields() {
		if !library.ValidBinding(f.Binding) {
			t.Fatalf("picker offers invalid %s", f.Binding)
		}
	}
	for _, b := range govBlocks {
		for _, c := range b.Columns {
			if !library.ValidBinding(c.Binding) {
				t.Fatalf("block %s has invalid %s", b.ID, c.Binding)
			}
		}
	}
}

func readRepoFile(p string) ([]byte, error) { return os.ReadFile(p) }
func govJSON(v any) []byte                  { b, _ := json.Marshal(v); return b }

// Owner decision (PR #26): the rule pack's statutory limits and internal
// thresholds keep their latest value but are configuration, not code. They
// are listed on the Governance parameters screen with the file default, can
// be versioned through the maker-checker flow like a statutory rate, and the
// published version is what the engine reads. Values are SYNTHETIC TEST
// FIXTURES, not statutory values.
func TestGovRuleParamsAreConfigurable(t *testing.T) {
	e := newGovEnv(t)
	author := e.persona("author.demo@records.example")
	checker := e.persona("checker.demo@records.example")
	publisher := e.persona("publisher.demo@records.example")
	var params struct {
		Groups []govParamGroup `json:"groups"`
	}
	decodeInto(t, author.do("GET", "/gov/params?date=2026-10-15", nil), &params)
	listed := map[string]govParamGroup{}
	for _, g := range params.Groups {
		listed[g.Key] = g
	}
	for k, want := range map[string]string{"hours.weekly_max": "48", "dob.max_plausible_age": "80", "risk.pattern_share": ""} {
		g, ok := listed[k]
		if !ok || g.Current == nil {
			t.Fatalf("%s not listed on the parameters screen", k)
		}
		if want != "" && g.Current.Value != want {
			t.Errorf("%s default %q, want %s", k, g.Current.Value, want)
		}
		if g.Current.Origin != "embedded" || g.Current.Trimmed {
			t.Errorf("%s shown as %s/trimmed=%v, want embedded", k, g.Current.Origin, g.Current.Trimmed)
		}
	}
	src := map[string]any{"source": "S.O. 9999(E) dated 01 Oct 2026 (synthetic test notification)", "status": "corroborated_secondary"}
	rule := map[string]any{"key": "hours.weekly_max", "jurisdiction": "Central", "value": "40", "effective_from": "2026-10-01",
		"provenance": src, "reason": "config test", "supersedes": true}
	r := author.do("POST", "/gov/rules", rule)
	if r.Status != 201 {
		t.Fatalf("rule param version refused: %d %s", r.Status, r.Body)
	}
	ruleID := r.json(t)["id"].(string)
	var rel map[string]any
	decodeInto(t, author.do("POST", "/gov/releases", map[string]any{"title": "weekly max", "rule_ids": []string{ruleID}}), &rel)
	id := rel["id"].(string)
	checker.do("POST", "/gov/sandbox/runs", map[string]any{"release_id": id})
	author.do("POST", "/gov/releases/"+id+"/submit", map[string]any{})
	checker.do("POST", "/gov/releases/"+id+"/review", map[string]any{"decision": "approve"})
	if r := publisher.do("POST", "/gov/releases/"+id+"/publish", map[string]any{}); r.Status != 200 {
		t.Fatalf("publish: %d %s", r.Status, r.Body)
	}
	eng := e.srv.comp.(govEngineView).Engine()
	if p, ok := eng.Registry().Lookup("hours.weekly_max", "Central", "", "9999-12-31"); !ok || p.Value != "40" {
		t.Fatalf("published weekly max not read by the engine: %+v", p)
	}
	if _, ok := eng.Registry().Lookup("hours.weekly_max", "Central", "", "2026-09-30"); ok {
		t.Fatalf("published version leaked before its date; the file default should apply")
	}
	if r := publisher.do("POST", "/gov/releases/"+id+"/rollback", map[string]any{"note": "withdrawn"}); r.Status != 200 {
		t.Fatalf("rollback: %d", r.Status)
	}
	eng = e.srv.comp.(govEngineView).Engine()
	if p, ok := eng.Registry().Lookup("hours.weekly_max", "Central", "", "9999-12-31"); ok {
		t.Fatalf("rollback kept the override: %+v", p)
	}
}
