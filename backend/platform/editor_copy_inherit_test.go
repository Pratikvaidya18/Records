// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

// Register Editor 1-C (copy from any scope, lineage), D2 (overlay, rebase,
// detach), D3 (client-only templates need maker, checker and publisher),
// 1-E (explicit return mapping) and 1-F (archive, publication diff).

import (
	"fmt"
	"net/http"
	"strings"
	"testing"

	"interim-registers/library"
	"interim-registers/workforce"
)

type editorLayoutView struct {
	ID           string                  `json:"id"`
	FormatID     string                  `json:"format_id"`
	Revision     int                     `json:"revision"`
	Draft        GovLayoutDraft          `json:"draft"`
	Origin       GovLayoutOrigin         `json:"origin"`
	Publications []GovLibraryPublication `json:"publications"`
	Inheritance  map[string]any          `json:"inheritance"`
}

func editorGet(t *testing.T, c *client, id string) editorLayoutView {
	t.Helper()
	var v editorLayoutView
	decodeInto(t, c.do("GET", "/gov/layouts/"+id, nil), &v)
	return v
}

func editorSave(t *testing.T, c *client, id string, edit func(d *GovLayoutDraft)) editorLayoutView {
	t.Helper()
	v := editorGet(t, c, id)
	d := v.Draft
	edit(&d)
	r := c.do("PUT", "/gov/layouts/"+id, map[string]any{"expected_revision": v.Revision, "draft": d})
	if r.Status != 200 {
		t.Fatalf("save %s: %d %s", id, r.Status, r.Body)
	}
	decodeInto(t, r, &v)
	return v
}

func editorCopy(t *testing.T, c *client, body map[string]any, want int) editorLayoutView {
	t.Helper()
	body["start"] = "copy"
	r := c.do("POST", "/gov/layouts", body)
	if r.Status != want {
		t.Fatalf("copy %v: %d %s", body, r.Status, r.Body)
	}
	var v editorLayoutView
	if want == http.StatusCreated {
		decodeInto(t, r, &v)
	}
	return v
}

// D3: a client-only (org-scoped) template goes through maker, checker and
// publisher; none of them can do another's step.
func TestEditorClientOnlyTemplateNeedsFullApproval(t *testing.T) {
	e := newGovEnv(t)
	author := e.persona("author.demo@records.example")
	checker := e.persona("checker.demo@records.example")
	publisher := e.persona("publisher.demo@records.example")
	tenant := e.client().mustRegister("d3-client@example.com")
	l := buildDemoLayout(t, author)
	if r := author.do("PUT", "/gov/layouts/"+l.ID, map[string]any{"expected_revision": l.Revision, "draft": l.Draft, "scope": "org", "target_org_id": tenant.org}); r.Status != 200 {
		t.Fatalf("scope: %d %s", r.Status, r.Body)
	}
	r := author.do("POST", "/gov/releases", map[string]any{"title": "client only", "layout_ids": []string{l.ID}})
	if r.Status != 201 {
		t.Fatalf("release: %d %s", r.Status, r.Body)
	}
	id := r.json(t)["id"].(string)
	if r := publisher.do("POST", "/gov/releases/"+id+"/publish", map[string]any{"effective_from": "2026-01-01"}); r.Status == 200 {
		t.Fatal("published without review")
	}
	author.do("POST", "/gov/sandbox/runs", map[string]any{"release_id": id})
	if r := author.do("POST", "/gov/releases/"+id+"/submit", map[string]any{}); r.Status != 200 {
		t.Fatalf("submit: %d %s", r.Status, r.Body)
	}
	if r := author.do("POST", "/gov/releases/"+id+"/review", map[string]any{"decision": "approve"}); r.Status != http.StatusForbidden {
		t.Fatalf("maker reviewed own release: %d %s", r.Status, r.Body)
	}
	if r := checker.do("POST", "/gov/releases/"+id+"/review", map[string]any{"decision": "approve"}); r.Status != 200 {
		t.Fatalf("review: %d %s", r.Status, r.Body)
	}
	for _, c := range []*client{author, checker} {
		if r := c.do("POST", "/gov/releases/"+id+"/publish", map[string]any{"effective_from": "2026-01-01"}); r.Status != http.StatusForbidden {
			t.Fatalf("maker or checker published: %d %s", r.Status, r.Body)
		}
	}
	if r := tenant.do("POST", "/gov/releases/"+id+"/publish", map[string]any{"effective_from": "2026-01-01"}); r.Status == 200 {
		t.Fatal("client published its own template")
	}
	if r := publisher.do("POST", "/gov/releases/"+id+"/publish", map[string]any{"effective_from": "2026-01-01"}); r.Status != 200 {
		t.Fatalf("publish: %d %s", r.Status, r.Body)
	}
}

// 1-C: copy a client's published format to another client, from a layout
// and from a client library, with lineage; clients cannot copy (D1).
func TestEditorCopyFromAnyScopeRecordsLineage(t *testing.T) {
	e := newGovEnv(t)
	author := e.persona("author.demo@records.example")
	checker := e.persona("checker.demo@records.example")
	publisher := e.persona("publisher.demo@records.example")
	a := e.client().mustRegister("copy-a@example.com")
	b := e.client().mustRegister("copy-b@example.com")
	l := buildDemoLayout(t, author)
	if r := author.do("PUT", "/gov/layouts/"+l.ID, map[string]any{"expected_revision": l.Revision, "draft": l.Draft, "scope": "org", "target_org_id": a.org}); r.Status != 200 {
		t.Fatalf("scope: %d %s", r.Status, r.Body)
	}
	editorPublish(t, author, checker, publisher, l.ID, "client A", "2026-01-01", "")
	src := editorGet(t, author, l.ID)
	if len(src.Publications) != 1 {
		t.Fatalf("publications: %+v", src.Publications)
	}
	pub := src.Publications[0]

	// client to client from the published version
	c := editorCopy(t, author, map[string]any{"source_publication_id": pub.ID, "scope": "org", "target_org_id": b.org}, http.StatusCreated)
	o := c.Origin
	if o.Kind != "copy" || o.ParentPublicationID != pub.ID || o.ParentLayoutID != l.ID || o.ParentFormatID != l.FormatID || o.ParentScope != "org" ||
		o.ParentOrgID != a.org || o.ParentVersion != 1 || o.InheritMode != "fork" {
		t.Fatalf("lineage: %+v", o)
	}
	if c.FormatID == l.FormatID || c.Draft.Entry.FormCode != "Client form 1" || len(c.Draft.Entry.Columns) != len(l.Draft.Entry.Columns) {
		t.Fatalf("copy content: %s %q %d", c.FormatID, c.Draft.Entry.FormCode, len(c.Draft.Entry.Columns))
	}
	// from client A's library, and from the layout itself
	c2 := editorCopy(t, author, map[string]any{"source_org_id": a.org, "format_id": l.FormatID, "scope": "global"}, http.StatusCreated)
	if c2.Origin.ParentScope != "org" || c2.Origin.ParentOrgID != a.org || c2.Origin.ParentPublicationID != pub.ID {
		t.Fatalf("library lineage: %+v", c2.Origin)
	}
	c3 := editorCopy(t, author, map[string]any{"source_layout_id": l.ID, "scope": "org", "target_org_id": b.org, "mode": "overlay"}, http.StatusCreated)
	if c3.Origin.ParentLayoutID != l.ID || c3.Origin.InheritMode != "overlay" {
		t.Fatalf("layout lineage: %+v", c3.Origin)
	}
	// the source lists its children
	if ch := editorGet(t, author, l.ID).Inheritance["children"].([]any); len(ch) != 3 {
		t.Fatalf("children: %v", ch)
	}
	// client B cannot see client A's format in its own library
	editorCopy(t, author, map[string]any{"source_org_id": b.org, "format_id": l.FormatID}, http.StatusUnprocessableEntity)
	editorCopy(t, author, map[string]any{"source_publication_id": "pub_missing"}, http.StatusUnprocessableEntity)
	editorCopy(t, author, map[string]any{"source_layout_id": l.ID, "mode": "sideways"}, http.StatusBadRequest)
	// D1: a client cannot copy, even its own format
	if r := a.do("POST", "/gov/layouts", map[string]any{"start": "copy", "source_publication_id": pub.ID, "scope": "org", "target_org_id": a.org}); r.Status != http.StatusForbidden && r.Status != http.StatusNotFound {
		t.Fatalf("client copied a template: %d %s", r.Status, r.Body)
	}
}

// D2: a client copy of a global format follows later global fixes as an
// overlay; the author sees what changed, rebases into a draft (never a
// publication) and can detach.
func TestEditorOverlayFollowsGlobalFixesAndDetaches(t *testing.T) {
	e := newGovEnv(t)
	author := e.persona("author.demo@records.example")
	checker := e.persona("checker.demo@records.example")
	publisher := e.persona("publisher.demo@records.example")
	tenant := e.client().mustRegister("overlay@example.com")
	g := buildDemoLayout(t, author)
	editorPublish(t, author, checker, publisher, g.ID, "global v1", "2026-01-01", "")

	child := editorCopy(t, author, map[string]any{"format_id": g.FormatID, "scope": "org", "target_org_id": tenant.org}, http.StatusCreated)
	if child.Origin.InheritMode != "overlay" || child.Origin.ParentVersion != 1 {
		t.Fatalf("D2 default is overlay: %+v", child.Origin)
	}
	cols := child.Draft.Entry.Columns
	k0, k1, k2 := cols[0].Key, cols[1].Key, cols[2].Key
	// the copy renames column 0 and column 2 and adds a column of its own
	editorSave(t, author, child.ID, func(d *GovLayoutDraft) {
		d.Entry.Columns[0].Label = "Client serial"
		d.Entry.Columns[2].Label = "Client name heading"
		d.Entry.Columns = append(d.Entry.Columns, workforce.Column{Key: "zz1", Label: "Client remarks", Binding: library.BlankByDesign, Confidence: 1})
	})
	if v := editorGet(t, author, child.ID); v.Inheritance["upstream_changed"] != false {
		t.Fatalf("no upstream change yet: %v", v.Inheritance)
	}
	// a global fix: column 1 and column 2 relabelled, a form code change
	editorSave(t, author, g.ID, func(d *GovLayoutDraft) {
		d.Entry.Columns[1].Label = "Global fixed heading"
		d.Entry.Columns[2].Label = "Global name heading"
		d.Entry.FormCode = "Client form 1A"
	})
	editorPublish(t, author, checker, publisher, g.ID, "global v2", "2026-09-01", "")

	var up struct {
		Available     bool              `json:"available"`
		ParentVersion int               `json:"parent_version"`
		ParentChanges []govLayoutChange `json:"parent_changes"`
		Preview       govRebaseResult   `json:"rebase_preview"`
		Inheritance   map[string]any    `json:"inheritance"`
	}
	decodeInto(t, author.do("GET", "/gov/layouts/"+child.ID+"/upstream", nil), &up)
	if !up.Available || up.ParentVersion != 2 || up.Inheritance["upstream_changed"] != true || len(up.ParentChanges) == 0 || len(up.Preview.Conflicts) != 1 {
		t.Fatalf("upstream: %+v", up)
	}
	before := editorGet(t, author, child.ID)
	var rb struct {
		Layout    editorLayoutView  `json:"layout"`
		Applied   []govLayoutChange `json:"applied"`
		Conflicts []govLayoutChange `json:"conflicts"`
	}
	r := author.do("POST", "/gov/layouts/"+child.ID+"/rebase", map[string]any{"expected_revision": before.Revision})
	if r.Status != 200 {
		t.Fatalf("rebase: %d %s", r.Status, r.Body)
	}
	decodeInto(t, r, &rb)
	got := map[string]string{}
	for _, c := range rb.Layout.Draft.Entry.Columns {
		got[c.Key] = c.Label
	}
	if got[k0] != "Client serial" || got[k1] != "Global fixed heading" || got[k2] != "Client name heading" || got["zz1"] != "Client remarks" {
		t.Fatalf("merge: %v", got)
	}
	if rb.Layout.Draft.Entry.FormCode != "Client form 1A" || rb.Layout.Draft.Entry.ID != child.FormatID || rb.Layout.Revision != before.Revision+1 {
		t.Fatalf("rebased draft: %+v", rb.Layout.Draft.Entry.FormCode)
	}
	if len(rb.Conflicts) != 1 || rb.Conflicts[0].Key != k2 {
		t.Fatalf("conflicts: %+v", rb.Conflicts)
	}
	if len(rb.Layout.Publications) != 0 || rb.Layout.Origin.ParentVersion != 2 {
		t.Fatalf("a rebase must never publish: %+v %+v", rb.Layout.Publications, rb.Layout.Origin)
	}
	if v := editorGet(t, author, child.ID); v.Inheritance["upstream_changed"] != false {
		t.Fatalf("after rebase: %v", v.Inheritance)
	}
	// stale revision and client callers are refused
	if r := author.do("POST", "/gov/layouts/"+child.ID+"/rebase", map[string]any{"expected_revision": before.Revision}); r.Status != http.StatusConflict {
		t.Fatalf("stale rebase: %d", r.Status)
	}
	if r := tenant.do("POST", "/gov/layouts/"+child.ID+"/rebase", map[string]any{"expected_revision": rb.Layout.Revision}); r.Status != http.StatusForbidden && r.Status != http.StatusNotFound {
		t.Fatalf("client rebased: %d", r.Status)
	}
	// detach: the copy becomes independent
	r = author.do("POST", "/gov/layouts/"+child.ID+"/detach", map[string]any{})
	if r.Status != 200 {
		t.Fatalf("detach: %d %s", r.Status, r.Body)
	}
	v := editorGet(t, author, child.ID)
	if v.Origin.InheritMode != "fork" || v.Origin.DetachedAt == nil {
		t.Fatalf("detached: %+v", v.Origin)
	}
	if r := author.do("POST", "/gov/layouts/"+child.ID+"/rebase", map[string]any{"expected_revision": v.Revision}); r.Status != http.StatusConflict {
		t.Fatalf("rebase after detach: %d", r.Status)
	}
	if r := author.do("POST", "/gov/layouts/"+child.ID+"/detach", map[string]any{}); r.Status != http.StatusConflict {
		t.Fatalf("second detach: %d", r.Status)
	}
	// a fork is the default for a copy kept global
	if f := editorCopy(t, author, map[string]any{"format_id": g.FormatID}, http.StatusCreated); f.Origin.InheritMode != "fork" {
		t.Fatalf("global copy: %+v", f.Origin)
	}
}

func TestEditorRebaseMergeRules(t *testing.T) {
	col := func(k, l string) workforce.Column { return workforce.Column{Key: k, Label: l, Binding: "emp.name"} }
	base := workforce.FormatEntry{ID: "p", Title: "T", FormCode: "F1", Columns: []workforce.Column{col("a", "A"), col("b", "B"), col("c", "C"), col("x", "X")}}
	parent := workforce.FormatEntry{ID: "p", Title: "T2", FormCode: "F1", Columns: []workforce.Column{col("a", "A"), col("b", "B2"), col("d", "D"), col("x", "X2")}}
	child := workforce.FormatEntry{ID: "c", Title: "T", FormCode: "F9", Columns: []workforce.Column{col("a", "A1"), col("b", "B"), col("c", "C"), col("e", "E")}}
	m, res := govRebaseEntry(base, parent, child)
	keys := ""
	for _, c := range m.Columns {
		keys += c.Key + "=" + c.Label + " "
	}
	// a kept (child), b from parent, c removed by parent, d added after b, e the copy's own;
	// x changed by the parent but removed in the copy: conflict, stays removed
	if keys != "a=A1 b=B2 d=D e=E " || m.Title != "T2" || m.FormCode != "F9" || m.ID != "c" {
		t.Fatalf("merged: %s title=%s code=%s id=%s", keys, m.Title, m.FormCode, m.ID)
	}
	if len(res.Conflicts) != 1 || res.Conflicts[0].Key != "x" {
		t.Fatalf("conflicts: %+v", res.Conflicts)
	}
	// both sides changed the title: conflict, the copy's value kept
	child.Title = "Mine"
	m, res = govRebaseEntry(base, parent, child)
	if m.Title != "Mine" || len(res.Conflicts) != 2 {
		t.Fatalf("title conflict: %s %+v", m.Title, res.Conflicts)
	}
	// nothing changed upstream: the copy is untouched
	m, res = govRebaseEntry(base, base, child)
	if len(res.Applied) != 0 || len(res.Conflicts) != 0 || govHashJSON(m) != govHashJSON(child) {
		t.Fatalf("no-op rebase changed the copy: %+v", res)
	}
}

// 1-F: revisions past the cap are archived, never dropped.
func TestEditorHistoryArchivedNotDropped(t *testing.T) {
	l := GovLayout{}
	for i := 1; i <= govMaxLayoutHistory+15; i++ {
		l.History = append(l.History, GovLayoutRevision{Revision: i, Note: fmt.Sprint(i)})
		govArchiveOverflow(&l)
	}
	if len(l.History) != govMaxLayoutHistory || len(l.Archived) != 15 || l.History[0].Revision != 1 || l.History[len(l.History)-1].Revision != govMaxLayoutHistory+15 {
		t.Fatalf("history %d archived %d", len(l.History), len(l.Archived))
	}
	for i := 1; i <= govMaxLayoutHistory+15; i++ {
		if r := govFindRevision(&l, i); r == nil || r.Revision != i {
			t.Fatalf("revision %d lost", i)
		}
	}
	if govFindRevision(&l, 999) != nil {
		t.Fatal("unknown revision found")
	}
}

// 1-F over HTTP: archived revisions stay readable, publication history and
// publication-to-publication diff.
func TestEditorPublicationHistoryAndDiff(t *testing.T) {
	e := newGovEnv(t)
	author := e.persona("author.demo@records.example")
	checker := e.persona("checker.demo@records.example")
	publisher := e.persona("publisher.demo@records.example")
	tenant := e.client().mustRegister("pubdiff@example.com")
	l := buildDemoLayout(t, author)
	editorPublish(t, author, checker, publisher, l.ID, "v1", "2026-01-01", "")
	govSetFormCode(t, author, &l, "Form D-TWO")
	editorPublish(t, author, checker, publisher, l.ID, "v2", "2026-09-01", "")
	var h struct {
		Publications []GovLibraryPublication `json:"publications"`
	}
	decodeInto(t, author.do("GET", "/gov/publications/history?format_id="+l.FormatID, nil), &h)
	if len(h.Publications) != 2 || h.Publications[0].Version != 1 || h.Publications[1].Version != 2 || h.Publications[0].Status != "active" {
		t.Fatalf("history: %+v", h.Publications)
	}
	var d struct {
		SameFormat bool              `json:"same_format"`
		Changes    []govLayoutChange `json:"changes"`
	}
	decodeInto(t, author.do("GET", "/gov/publications/diff?from="+h.Publications[0].ID+"&to="+h.Publications[1].ID, nil), &d)
	found := false
	for _, c := range d.Changes {
		if c.Label == "Form number" && c.Before == "Client form 1" && c.After == "Form D-TWO" {
			found = true
		}
	}
	if !d.SameFormat || !found {
		t.Fatalf("diff: %+v", d)
	}
	if r := author.do("GET", "/gov/publications/diff?from=x&to=y", nil); r.Status != 404 {
		t.Fatalf("missing: %d", r.Status)
	}
	if r := tenant.do("GET", "/gov/publications/history?format_id="+l.FormatID, nil); r.Status == 200 {
		t.Fatal("client read the governance publication archive")
	}
	// an archived revision is still served and can be restored
	if err := e.srv.repo.GovMutate(func(g *govState) error {
		x := g.Layouts[l.ID]
		x.Archived = append(x.Archived, GovLayoutRevision{Revision: 900, Hash: x.Hash, Draft: x.Draft, Note: "archived"})
		g.Layouts[l.ID] = x
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if r := author.do("GET", "/gov/layouts/"+l.ID+"/revisions/900", nil); r.Status != 200 {
		t.Fatalf("archived revision: %d %s", r.Status, r.Body)
	}
	var arc struct {
		Archived []map[string]any `json:"archived"`
	}
	decodeInto(t, author.do("GET", "/gov/layouts/"+l.ID+"/archive", nil), &arc)
	if len(arc.Archived) != 1 {
		t.Fatalf("archive: %v", arc)
	}
	v := editorGet(t, author, l.ID)
	if r := author.do("POST", "/gov/layouts/"+l.ID+"/restore", map[string]any{"revision": 900, "expected_revision": v.Revision}); r.Status != 200 {
		t.Fatalf("restore archived: %d %s", r.Status, r.Body)
	}
}

// 1-E: a published mapping decides which editor format a return prints
// with; without one the title heuristic is unchanged.
func TestEditorExplicitReturnMapping(t *testing.T) {
	e := newGovEnv(t)
	author := e.persona("author.demo@records.example")
	checker := e.persona("checker.demo@records.example")
	publisher := e.persona("publisher.demo@records.example")
	tenant := e.client().mustRegister("retmap@example.com")
	mk := func(title, code string) layoutResp {
		l := buildDemoLayout(t, author)
		editorSave(t, author, l.ID, func(d *GovLayoutDraft) { d.Entry.Kind, d.Entry.Title, d.Entry.FormCode = "return", title, code })
		editorPublish(t, author, checker, publisher, l.ID, title, "2026-01-01", "")
		return l
	}
	heur := mk("Synthetic mapped half-yearly return", "Form H-ONE")
	mapped := mk("Synthetic unrelated statement", "Form M-ONE")
	reg := buildDemoLayout(t, author) // a register, never a return layout
	editorPublish(t, author, checker, publisher, reg.ID, "register", "2026-01-01", "")
	due := workforce.ReturnDue{State: "Karnataka", Obligation: "Synthetic mapped half-yearly return", Period: "2026-10"}
	if got, _ := e.srv.returnLayoutForPeriod(tenant.org, due); got == nil || got.FormCode != "Form H-ONE" {
		t.Fatalf("heuristic before mapping: %v", got)
	}
	bad := func(payload map[string]any, code string) {
		t.Helper()
		r := author.do("POST", "/gov/rr/changes", map[string]any{"kind": "return_map", "payload": payload})
		if r.Status == 201 {
			t.Fatalf("invalid mapping accepted: %d %s", r.Status, r.Body)
		}
		if !strings.Contains(string(r.Body), code) {
			t.Fatalf("want %s: %s", code, r.Body)
		}
	}
	bad(map[string]any{"state": "Karnataka", "obligation": due.Obligation, "format_id": reg.FormatID}, "not_a_return")
	bad(map[string]any{"state": "Karnataka", "obligation": due.Obligation, "format_id": "rb-missing"}, "unknown_format")
	bad(map[string]any{"state": "", "obligation": "", "format_id": mapped.FormatID}, "required")
	if r := tenant.do("POST", "/gov/rr/changes", map[string]any{"kind": "return_map", "payload": map[string]any{"state": "Karnataka", "obligation": due.Obligation, "format_id": mapped.FormatID}}); r.Status == 201 {
		t.Fatal("a client created a mapping")
	}
	r := author.do("POST", "/gov/rr/changes", map[string]any{"kind": "return_map", "payload": map[string]any{"state": "karnataka", "obligation": due.Obligation, "format_id": mapped.FormatID}})
	if r.Status != 201 {
		t.Fatalf("mapping: %d %s", r.Status, r.Body)
	}
	chg := r.json(t)["id"].(string)
	// a draft mapping changes nothing
	if got, _ := e.srv.returnLayoutForPeriod(tenant.org, due); got == nil || got.FormCode != "Form H-ONE" {
		t.Fatalf("draft mapping applied: %v", got)
	}
	rel := govPublishItems(t, e, author, checker, publisher, map[string]any{"title": "Return mapping", "change_ids": []string{chg}})
	if got, note := e.srv.returnLayoutForPeriod(tenant.org, due); got == nil || got.FormCode != "Form M-ONE" || note != "" {
		t.Fatalf("mapping not used: %v %q", got, note)
	}
	// the mapped format still renders the version in force for the period
	if got, note := e.srv.returnLayoutForPeriod(tenant.org, workforce.ReturnDue{State: "Karnataka", Obligation: due.Obligation, Period: "2025-12"}); got != nil || note == "" {
		t.Fatalf("period before every version: %v %q", got, note)
	}
	// rollback withdraws the mapping
	if r := publisher.do("POST", "/gov/releases/"+rel+"/rollback", map[string]any{"note": "test rollback"}); r.Status != 200 {
		t.Fatalf("rollback: %d %s", r.Status, r.Body)
	}
	if got, _ := e.srv.returnLayoutForPeriod(tenant.org, due); got == nil || got.FormCode != "Form H-ONE" {
		t.Fatalf("after rollback: %v", got)
	}
	_ = heur
}
