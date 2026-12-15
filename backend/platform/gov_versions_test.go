// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

import (
	"strings"
	"testing"
	"time"

	"interim-registers/library"
	"interim-registers/workforce"
)

// govRelease drafts a release for one layout, runs the sandbox, submits and
// approves it, and returns its id (unpublished).
func govApprovedRelease(t *testing.T, author, checker *client, layoutID, title string) string {
	t.Helper()
	r := author.do("POST", "/gov/releases", map[string]any{"title": title, "layout_ids": []string{layoutID}})
	if r.Status != 201 {
		t.Fatalf("release: %d %s", r.Status, r.Body)
	}
	id := r.json(t)["id"].(string)
	if r := author.do("POST", "/gov/sandbox/runs", map[string]any{"release_id": id}); r.json(t)["status"] != "passed" {
		t.Fatalf("sandbox: %s", r.Body)
	}
	if r := author.do("POST", "/gov/releases/"+id+"/submit", map[string]any{}); r.Status != 200 {
		t.Fatalf("submit: %d %s", r.Status, r.Body)
	}
	if r := checker.do("POST", "/gov/releases/"+id+"/review", map[string]any{"decision": "approve"}); r.Status != 200 {
		t.Fatalf("review: %d %s", r.Status, r.Body)
	}
	return id
}

func govSetFormCode(t *testing.T, author *client, l *layoutResp, code string) {
	t.Helper()
	decodeInto(t, author.do("GET", "/gov/layouts/"+l.ID, nil), l)
	d := l.Draft
	d.Entry.FormCode = code
	if r := author.do("PUT", "/gov/layouts/"+l.ID, map[string]any{"expected_revision": l.Revision, "draft": d}); r.Status != 200 {
		t.Fatalf("save: %d %s", r.Status, r.Body)
	} else {
		decodeInto(t, r, l)
	}
}

func TestGovDateWiseVersionsStraddleADate(t *testing.T) {
	e := newGovEnv(t)
	author := e.persona("author.demo@records.example")
	checker := e.persona("checker.demo@records.example")
	publisher := e.persona("publisher.demo@records.example")
	tenant := e.client().mustRegister("dated@example.com")
	l := buildDemoLayout(t, author)
	govSetFormCode(t, author, &l, "Form V-ONE")
	r1 := govApprovedRelease(t, author, checker, l.ID, "v1")
	if r := publisher.do("POST", "/gov/releases/"+r1+"/publish", map[string]any{"effective_from": "2026-01-01"}); r.Status != 200 {
		t.Fatalf("publish v1: %d %s", r.Status, r.Body)
	}
	govSetFormCode(t, author, &l, "Form V-TWO")
	r2 := govApprovedRelease(t, author, checker, l.ID, "v2")
	var pv map[string]any
	decodeInto(t, publisher.do("GET", "/gov/releases/"+r2+"/publish-preview", nil), &pv)
	if pv["default_effective_from"] != "2026-11-01" {
		t.Fatalf("default effective date: %v", pv["default_effective_from"])
	}
	if r := publisher.do("POST", "/gov/releases/"+r2+"/publish", map[string]any{"effective_from": "2026-09-01"}); r.Status != 200 {
		t.Fatalf("publish v2: %d %s", r.Status, r.Body)
	}
	check := func(period, want, not string) {
		t.Helper()
		en, _, ok := e.srv.govEntryFor(tenant.org, l.FormatID, period)
		if !ok || en.FormCode != want {
			t.Fatalf("%s: got %q want %q", period, en.FormCode, want)
		}
		r := tenant.do("GET", "/library/"+l.FormatID+"/preview.pdf?period="+period, nil)
		if r.Status != 200 || !strings.Contains(string(r.Body), want) || strings.Contains(string(r.Body), not) {
			t.Fatalf("preview %s: %d, wanted %s", period, r.Status, want)
		}
	}
	check("2026-08", "Form V-ONE", "Form V-TWO")
	check("2026-09", "Form V-TWO", "Form V-ONE")
	if _, _, ok := e.srv.govEntryFor(tenant.org, l.FormatID, "2025-12"); ok {
		t.Fatal("a period before the first version found a version")
	}
	// the timeline shows v1 clipped to 31 Aug and v2 from 1 Sep
	var pubs struct {
		Items []map[string]any `json:"items"`
	}
	decodeInto(t, publisher.do("GET", "/gov/publications", nil), &pubs)
	if pubs.Items[0]["effective_from"] != "2026-09-01" || pubs.Items[1]["effective_to"] != "2026-08-31" {
		t.Fatalf("timeline: %v", pubs.Items)
	}
	// a bundle over both months renders each with its version
	ds := tenant.sample()
	r := tenant.do("POST", "/bundles", map[string]any{"dataset_id": ds, "period_from": "2026-08", "period_to": "2026-09", "format_ids": []string{l.FormatID}})
	if r.Status != 202 {
		t.Fatalf("bundle: %d %s", r.Status, r.Body)
	}
	if b := tenant.waitBundle(r.json(t)["id"].(string)); b["status"] != "done" {
		t.Fatalf("bundle: %v", b)
	}
	// rolling back v2 gives September back to v1
	if r := publisher.do("POST", "/gov/releases/"+r2+"/rollback", map[string]any{"note": "wrong date"}); r.Status != 200 {
		t.Fatalf("rollback: %d %s", r.Status, r.Body)
	}
	check("2026-09", "Form V-ONE", "Form V-TWO")
}

func TestGovBackdatedPublishWarnsOverLockedPacks(t *testing.T) {
	e := newGovEnv(t)
	author := e.persona("author.demo@records.example")
	checker := e.persona("checker.demo@records.example")
	publisher := e.persona("publisher.demo@records.example")
	tenant := e.client().mustRegister("locked@example.com")
	l := buildDemoLayout(t, author)
	r1 := govApprovedRelease(t, author, checker, l.ID, "v1")
	publisher.do("POST", "/gov/releases/"+r1+"/publish", map[string]any{"effective_from": "2026-01-01"})
	ds := tenant.sample()
	r := tenant.do("POST", "/bundles", map[string]any{"dataset_id": ds, "period_from": "2026-09", "period_to": "2026-09", "format_ids": []string{l.FormatID}})
	bid := r.json(t)["id"].(string)
	tenant.waitBundle(bid)
	if err := e.srv.repo.LockFinalPack(FinalPackLock{BundleID: bid, OrgID: tenant.org, LockedAt: time.Now()}); err != nil {
		t.Fatal(err)
	}
	govSetFormCode(t, author, &l, "Form back-dated")
	r2 := govApprovedRelease(t, author, checker, l.ID, "v2")
	r = publisher.do("POST", "/gov/releases/"+r2+"/publish", map[string]any{"effective_from": "2026-09-01"})
	if r.Status != 409 || !strings.Contains(string(r.Body), "backdated_over_locked_packs") {
		t.Fatalf("back-dated publish over a locked pack: %d %s", r.Status, r.Body)
	}
	if r := publisher.do("POST", "/gov/releases/"+r2+"/publish", map[string]any{"effective_from": "2026-09-01", "acknowledge_locked_packs": true}); r.Status != 200 {
		t.Fatalf("acknowledged publish: %d %s", r.Status, r.Body)
	}
}

func TestGovNoDataBindingsBlocksAndReplacementFixesIt(t *testing.T) {
	e := newGovEnv(t)
	author := e.persona("author.demo@records.example")
	checker := e.persona("checker.demo@records.example")
	publisher := e.persona("publisher.demo@records.example")
	if !govNoDataBindings(workforce.FormatEntry{Columns: []workforce.Column{{Binding: "calc.serial"}, {Binding: "sign.employee"}, {Binding: ""}}}) ||
		govNoDataBindings(workforce.FormatEntry{Columns: []workforce.Column{{Binding: "emp.name"}}}) {
		t.Fatal("govNoDataBindings")
	}
	var nb struct {
		Items []struct {
			ID string `json:"id"`
		} `json:"items"`
		Total int `json:"total"`
	}
	decodeInto(t, author.do("GET", "/gov/library/needs-bindings", nil), &nb)
	// Establishment-level registers print their establishment particulars,
	// the All-India sweep fix (AI-R-01) left no Labour Code register
	// listed, and since the retest fix (CS-03(b)) the ISMW Form XII register of
	// contractors binds its principal employer and establishment and keeps
	// the contractor table for hand entry, so no library format needs bindings.
	for _, it := range nb.Items {
		t.Errorf("library format still needs bindings: %s", it.ID)
	}
	// fix one catalogue format under its own id. No shipped format needs
	// bindings any more, so merge a synthetic one into the base library.
	cat, ok := e.srv.gov.baseLib.(*library.Catalogue)
	if !ok {
		t.Fatalf("base library is %T", e.srv.gov.baseLib)
	}
	synth, ok := cat.Get("karma-ol-central-ismw-xii-register-of-contractors")
	if !ok {
		t.Fatal("ISMW Form XII missing")
	}
	synth.ID = "karma-test-needs-bindings"
	synth.HandEntry = false
	synth.HeaderFields = nil
	synth.Columns = []workforce.Column{{Key: "k1", Label: "Sl. No.", Binding: "calc.serial", Confidence: 1}, {Key: "k2", Label: "Signature", Binding: "sign.employee", Confidence: 1}}
	if err := cat.Merge([]workforce.FormatEntry{synth}); err != nil {
		t.Fatal(err)
	}
	decodeInto(t, author.do("GET", "/gov/library/needs-bindings", nil), &nb)
	if nb.Total != 1 || len(nb.Items) != 1 || nb.Items[0].ID != synth.ID {
		t.Fatalf("needs-bindings after the synthetic format: %+v", nb)
	}
	target := nb.Items[0].ID
	// a builder format with only a serial number and a signature is blocked in a bundle
	l := buildDemoLayout(t, author)
	d := l.Draft
	d.Entry.Columns = d.Entry.Columns[:1] // Sl. No. only
	decodeInto(t, author.do("PUT", "/gov/layouts/"+l.ID, map[string]any{"expected_revision": l.Revision, "draft": d}), &l)
	rel := govApprovedRelease(t, author, checker, l.ID, "serial only")
	publisher.do("POST", "/gov/releases/"+rel+"/publish", map[string]any{"effective_from": "2026-01-01"})
	tenant := e.client().mustRegister("nobind@example.com")
	ds := tenant.sample()
	r := tenant.do("POST", "/bundles", map[string]any{"dataset_id": ds, "period_from": "2026-09", "period_to": "2026-09", "format_ids": []string{l.FormatID}})
	b := tenant.waitBundle(r.json(t)["id"].(string))
	if b["failed"].(float64) != 1 || !strings.Contains(string(govJSON(b)), "NO_DATA_BINDINGS") {
		t.Fatalf("no-binding format not blocked: %v", b)
	}
	r = author.do("POST", "/gov/layouts", map[string]any{"start": "copy", "format_id": target, "replace": true})
	if r.Status != 201 {
		t.Fatalf("replace draft: %d %s", r.Status, r.Body)
	}
	var fix layoutResp
	decodeInto(t, r, &fix)
	if fix.FormatID != target {
		t.Fatalf("replacement id %s", fix.FormatID)
	}
	if r := author.do("POST", "/gov/layouts", map[string]any{"start": "copy", "format_id": target, "replace": true}); r.Status != 409 {
		t.Fatalf("second fixing draft: %d", r.Status)
	}
	fd := fix.Draft
	fd.Entry.EstTypes = []string{"shop", "commercial"}
	fd.Entry.Columns = []workforce.Column{{Key: "k1", Label: "Sl. No.", Binding: "calc.serial", Confidence: 1}, {Key: "k2", Label: "Name of employee", Binding: "emp.name", Confidence: 1}}
	fd.Entry.HeaderFields = nil
	decodeInto(t, author.do("PUT", "/gov/layouts/"+fix.ID, map[string]any{"expected_revision": fix.Revision, "draft": fd}), &fix)
	rel2 := govApprovedRelease(t, author, checker, fix.ID, "fix "+target)
	if r := publisher.do("POST", "/gov/releases/"+rel2+"/publish", map[string]any{"effective_from": "2026-01-01"}); r.Status != 200 {
		t.Fatalf("publish fix: %d %s", r.Status, r.Body)
	}
	if got, ok := e.srv.lib.Get(target); !ok || govNoDataBindings(got) {
		t.Fatalf("replacement not live for %s", target)
	}
	decodeInto(t, author.do("GET", "/gov/library/needs-bindings", nil), &nb)
	for _, x := range nb.Items {
		if x.ID == target {
			t.Fatal("fixed format still listed as needing bindings")
		}
	}
	// editing the published version starts a new draft from it
	decodeInto(t, author.do("GET", "/gov/layouts/"+fix.ID, nil), &fix)
	d2 := fix.Draft
	d2.Entry.Title = "Changed after publication"
	decodeInto(t, author.do("PUT", "/gov/layouts/"+fix.ID, map[string]any{"expected_revision": fix.Revision, "draft": d2}), &fix)
	var pubs struct {
		Items []map[string]any `json:"items"`
	}
	decodeInto(t, publisher.do("GET", "/gov/publications", nil), &pubs)
	pid := ""
	for _, p := range pubs.Items {
		if p["format_id"] == target {
			pid = p["id"].(string)
		}
	}
	r = author.do("POST", "/gov/layouts/"+fix.ID+"/edit-published", map[string]any{"publication_id": pid, "expected_revision": fix.Revision})
	decodeInto(t, r, &fix)
	if r.Status != 200 || fix.Draft.Entry.Title == "Changed after publication" {
		t.Fatalf("edit published: %d %s", r.Status, fix.Draft.Entry.Title)
	}
}
