// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

// Register Editor Phase 1a: date-wise version selection, client view-only
// (D1), locked portal-exact formats (D4) and read-only version numbers (D8).

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"interim-registers/workforce"
)

// editorPublish runs a layout through maker, checker and publisher and
// publishes it with the given effective dates.
func editorPublish(t *testing.T, author, checker, publisher *client, layoutID, title, from, to string) string {
	t.Helper()
	rel := govApprovedRelease(t, author, checker, layoutID, title)
	body := map[string]any{"effective_from": from}
	if to != "" {
		body["effective_to"] = to
	}
	if r := publisher.do("POST", "/gov/releases/"+rel+"/publish", body); r.Status != 200 {
		t.Fatalf("publish %s: %d %s", title, r.Status, r.Body)
	}
	return rel
}

// editorPlatformUser adds a platform-org account with the given role.
func editorPlatformUser(t *testing.T, e *testEnv, email, role string) *client {
	t.Helper()
	ph, err := hashPassword(DemoPassword)
	if err != nil {
		t.Fatal(err)
	}
	if err := e.srv.repo.PutUser(User{ID: newID("usr_"), OrgID: PlatformOrgID, Name: "Synthetic " + role, Email: email, PasswordHash: ph, CreatedAt: e.srv.now(), Role: role}); err != nil {
		t.Fatal(err)
	}
	return e.persona(email)
}

func TestEditorVersionForPeriodBoundariesAndBackdatedReprint(t *testing.T) {
	e := newGovEnv(t)
	author := e.persona("author.demo@records.example")
	checker := e.persona("checker.demo@records.example")
	publisher := e.persona("publisher.demo@records.example")
	tenant := e.client().mustRegister("period-version@example.com")
	ds := tenant.sample()
	l := buildDemoLayout(t, author)

	govSetFormCode(t, author, &l, "Form V-ONE")
	editorPublish(t, author, checker, publisher, l.ID, "v1", "2026-01-01", "")

	// a register for August is issued while version 1 is the only version
	r := tenant.do("POST", "/bundles", map[string]any{"dataset_id": ds, "period_from": "2026-08", "period_to": "2026-08", "format_ids": []string{l.FormatID}})
	if r.Status != 202 {
		t.Fatalf("first bundle: %d %s", r.Status, r.Body)
	}
	if b := tenant.waitBundle(r.json(t)["id"].(string)); b["status"] != "done" {
		t.Fatalf("first bundle: %v", b)
	}

	govSetFormCode(t, author, &l, "Form V-TWO")
	editorPublish(t, author, checker, publisher, l.ID, "v2", "2026-09-01", "")
	govSetFormCode(t, author, &l, "Form V-THREE")
	editorPublish(t, author, checker, publisher, l.ID, "v3", "2026-10-15", "") // starts mid-month

	for _, tc := range []struct{ period, want string }{
		{"2026-01", "Form V-ONE"},   // first day of version 1
		{"2026-08", "Form V-ONE"},   // 31 Aug is version 1's last day
		{"2026-09", "Form V-TWO"},   // 1 Sep is version 2's first day
		{"2026-10", "Form V-TWO"},   // in force on 1 Oct; version 3 starts on the 15th
		{"2026-11", "Form V-THREE"}, // after the change
		{"2027-03", "Form V-THREE"}, // open-ended latest version
	} {
		rv := e.srv.govResolve(tenant.org, l.FormatID, tc.period)
		if !rv.OK || rv.Entry.FormCode != tc.want {
			t.Errorf("%s: got %q (ok=%v %s), want %q", tc.period, rv.Entry.FormCode, rv.OK, rv.Reason, tc.want)
		}
	}

	// backdated reprint: August again, after versions 2 and 3 were published
	r = tenant.do("POST", "/bundles", map[string]any{"dataset_id": ds, "period_from": "2026-08", "period_to": "2026-08", "format_ids": []string{l.FormatID}})
	if r.Status != 202 {
		t.Fatalf("reprint bundle: %d %s", r.Status, r.Body)
	}
	bid := r.json(t)["id"].(string)
	b := tenant.waitBundle(bid)
	if b["status"] != "done" {
		t.Fatalf("reprint bundle: %v", b)
	}
	items := b["items"].([]any)
	if len(items) != 1 || items[0].(map[string]any)["form_code"] != "Form V-ONE" {
		t.Fatalf("reprint item metadata: %v", items)
	}
	// Download gate (require_approval_before_download, default ON since
	// 11 Dec 2026): the reprint is refused until its exact version is approved
	// by a different person.
	if pdf := tenant.do("GET", "/bundles/"+bid+"/items/1.pdf", nil); pdf.Status != 409 || !strings.Contains(string(pdf.Body), "approval_required") {
		t.Fatalf("unapproved reprint download: %d %s", pdf.Status, pdf.Body)
	}
	const reviewerPassword = "Synthetic-Reviewer-2026"
	if r := tenant.do("POST", "/members", map[string]any{"name": "Synthetic Reviewer", "email": "period-version-reviewer@example.com", "role": "reviewer", "initial_password": reviewerPassword}); r.Status != 201 {
		t.Fatalf("create reviewer: %d %s", r.Status, r.Body)
	}
	reviewer := e.login("period-version-reviewer@example.com", reviewerPassword)
	ap := tenant.do("POST", "/approvals", map[string]any{"subject_type": "bundle", "subject_id": bid})
	if ap.Status != 201 {
		t.Fatalf("request approval: %d %s", ap.Status, ap.Body)
	}
	if r := reviewer.do("POST", "/approvals/"+ap.json(t)["id"].(string)+"/decision", map[string]any{"decision": "approve", "note": "Checked backdated reprint"}); r.Status != 200 {
		t.Fatalf("approve reprint: %d %s", r.Status, r.Body)
	}
	pdf := tenant.do("GET", "/bundles/"+bid+"/items/1.pdf", nil)
	if pdf.Status != 200 || !strings.Contains(string(pdf.Body), "Form V-ONE") || strings.Contains(string(pdf.Body), "Form V-TWO") || strings.Contains(string(pdf.Body), "Form V-THREE") {
		t.Fatalf("reprint PDF did not use version 1: %d", pdf.Status)
	}

	// D8: the client sees the version numbers, read-only
	var vv struct {
		ReadOnly bool             `json:"read_only"`
		Versions []govVersionView `json:"versions"`
		InForce  *govVersionView  `json:"in_force"`
		Source   string           `json:"source"`
	}
	for _, tc := range []struct {
		period string
		want   int
	}{{"2026-08", 1}, {"2026-09", 2}, {"2026-10", 2}, {"2026-11", 3}} {
		decodeInto(t, tenant.do("GET", "/library/"+l.FormatID+"/versions?period="+tc.period, nil), &vv)
		if !vv.ReadOnly || len(vv.Versions) != 3 || vv.InForce == nil || vv.InForce.Version != tc.want || vv.Source != "editor" {
			t.Fatalf("versions %s: %+v", tc.period, vv)
		}
	}
	for _, m := range []string{"POST", "PUT", "DELETE"} {
		if r := tenant.do(m, "/library/"+l.FormatID+"/versions", map[string]any{"version": 9}); r.Status < 400 {
			t.Fatalf("%s versions accepted: %d", m, r.Status)
		}
	}
	if r := tenant.do("GET", "/library/"+l.FormatID+"/versions?period=2026-13", nil); r.Status != 400 {
		t.Fatalf("bad period: %d", r.Status)
	}
}

func TestEditorNoCoveringVersionFailsClearly(t *testing.T) {
	e := newGovEnv(t)
	author := e.persona("author.demo@records.example")
	checker := e.persona("checker.demo@records.example")
	publisher := e.persona("publisher.demo@records.example")
	tenant := e.client().mustRegister("no-version@example.com")
	l := buildDemoLayout(t, author)
	govSetFormCode(t, author, &l, "Form BOUNDED")
	editorPublish(t, author, checker, publisher, l.ID, "bounded", "2026-03-01", "2026-06-30")

	for _, tc := range []struct {
		period string
		ok     bool
	}{{"2026-02", false}, {"2026-03", true}, {"2026-06", true}, {"2026-07", false}} {
		rv := e.srv.govResolve(tenant.org, l.FormatID, tc.period)
		if rv.OK != tc.ok {
			t.Fatalf("%s: ok=%v want %v", tc.period, rv.OK, tc.ok)
		}
		if !tc.ok && (rv.Reason != "no_version_for_period" || len(rv.Covers) != 1 || !strings.Contains(rv.Covers[0], "2026-03-01 to 2026-06-30")) {
			t.Fatalf("%s: reason %q covers %v", tc.period, rv.Reason, rv.Covers)
		}
	}
	// the register path refuses instead of using the latest version
	_, err := e.srv.renderItem(Bundle{OrgID: tenant.org}, BundleItem{N: 1, FormatID: l.FormatID, Period: "2026-07"})
	if err == nil || !strings.Contains(err.Error(), "NO_VERSION_FOR_PERIOD") || !strings.Contains(err.Error(), "2026-07") {
		t.Fatalf("render outside every version: %v", err)
	}
	// the versions endpoint says so
	var vv map[string]any
	decodeInto(t, tenant.do("GET", "/library/"+l.FormatID+"/versions?period=2026-07", nil), &vv)
	if vv["source"] != "none" || vv["reason"] != "no_version_for_period" {
		t.Fatalf("versions outside every version: %v", vv)
	}
	// an unknown format is not found, not "no version"
	if rv := e.srv.govResolve(tenant.org, "no-such-format", "2026-07"); rv.OK || rv.Reason != "not_found" {
		t.Fatalf("unknown format: %+v", rv)
	}
}

func TestEditorReturnLayoutUsesVersionOfItsPeriod(t *testing.T) {
	e := newGovEnv(t)
	author := e.persona("author.demo@records.example")
	checker := e.persona("checker.demo@records.example")
	publisher := e.persona("publisher.demo@records.example")
	tenant := e.client().mustRegister("return-version@example.com")
	l := buildDemoLayout(t, author)
	decodeInto(t, author.do("GET", "/gov/layouts/"+l.ID, nil), &l)
	d := l.Draft
	d.Entry.Kind, d.Entry.Title, d.Entry.FormCode = "return", "Synthetic half-yearly return", "Form R-ONE"
	if r := author.do("PUT", "/gov/layouts/"+l.ID, map[string]any{"expected_revision": l.Revision, "draft": d}); r.Status != 200 {
		t.Fatalf("save: %d %s", r.Status, r.Body)
	} else {
		decodeInto(t, r, &l)
	}
	editorPublish(t, author, checker, publisher, l.ID, "r1", "2026-01-01", "2026-12-31")
	govSetFormCode(t, author, &l, "Form R-TWO")
	editorPublish(t, author, checker, publisher, l.ID, "r2", "2026-07-01", "2026-12-31")

	due := func(period string) workforce.ReturnDue {
		return workforce.ReturnDue{State: "Karnataka", Obligation: "Synthetic half-yearly return", Period: period}
	}
	for _, tc := range []struct{ period, want string }{{"2026-06", "Form R-ONE"}, {"2026-07", "Form R-TWO"}, {"2026-12", "Form R-TWO"}} {
		got, note := e.srv.returnLayoutForPeriod(tenant.org, due(tc.period))
		if got == nil || got.FormCode != tc.want || note != "" {
			t.Fatalf("%s: %v %q, want %s", tc.period, got, note, tc.want)
		}
	}
	got, note := e.srv.returnLayoutForPeriod(tenant.org, due("2027-01"))
	if got != nil || !strings.Contains(note, "NO_VERSION_FOR_PERIOD") {
		t.Fatalf("return outside every version: %v %q", got, note)
	}
}

func TestEditorClientsCannotWriteTemplates(t *testing.T) {
	e := newGovEnv(t)
	author := e.persona("author.demo@records.example")
	l := buildDemoLayout(t, author)
	tenant := e.client().mustRegister("view-only@example.com")
	writes := []struct{ method, path string }{
		{"POST", "/gov/layouts"},
		{"POST", "/gov/layouts/import"},
		{"PUT", "/gov/layouts/" + l.ID},
		{"DELETE", "/gov/layouts/" + l.ID},
		{"POST", "/gov/layouts/" + l.ID + "/restore"},
		{"POST", "/gov/layouts/" + l.ID + "/edit-published"},
		{"POST", "/gov/releases"},
		{"PUT", "/gov/releases/x"},
		{"POST", "/gov/releases/x/submit"},
		{"POST", "/gov/releases/x/review"},
		{"POST", "/gov/releases/x/publish"},
		{"POST", "/gov/releases/x/rollback"},
		{"POST", "/gov/sandbox/runs"},
		{"POST", "/gov/config"},
		{"PUT", "/gov/config/x"},
		{"DELETE", "/gov/config/x"},
	}
	for _, w := range writes {
		if r := tenant.do(w.method, w.path, map[string]any{"start": "blank", "title": "client attempt"}); r.Status != http.StatusForbidden {
			t.Errorf("client %s %s = %d, want 403: %.160s", w.method, w.path, r.Status, r.Body)
		}
	}
	// the layout is unchanged
	var after layoutResp
	decodeInto(t, author.do("GET", "/gov/layouts/"+l.ID, nil), &after)
	if after.Revision != l.Revision {
		t.Fatalf("client changed the layout: revision %d -> %d", l.Revision, after.Revision)
	}
	// clients can still view: library entries and their versions
	if r := tenant.do("GET", "/library/"+l.FormatID+"/versions", nil); r.Status != 404 && r.Status != 200 {
		t.Fatalf("client versions view: %d", r.Status)
	}

	// legacy register-layout builder: reads pass, writes refused for clients
	reached := 0
	gate := e.srv.LegacyGate(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { reached++; w.WriteHeader(200) }))
	hs := httptest.NewServer(gate)
	defer hs.Close()
	call := func(c *client, method, path string) int {
		req, _ := http.NewRequest(method, hs.URL+path, strings.NewReader("{}"))
		req.Header.Set("Content-Type", "application/json")
		res, err := c.c.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
		return res.StatusCode
	}
	for _, tc := range []struct {
		method, path string
		want         int
	}{
		{"GET", "/api/register-layouts", 200},
		{"POST", "/api/register-layouts", 403},
		{"PUT", "/api/register-layouts/x", 403},
		{"DELETE", "/api/register-layouts/x", 403},
		{"POST", "/api/register-layouts/x/revisions", 403},
	} {
		if got := call(tenant, tc.method, tc.path); got != tc.want {
			t.Errorf("client %s %s via legacy gate = %d, want %d", tc.method, tc.path, got, tc.want)
		}
	}
	if reached != 1 {
		t.Fatalf("legacy handler reached %d times, want 1 (the read)", reached)
	}
	// the gate leaves other legacy writes alone
	if err := legacyTemplateWriteGate(httptest.NewRequest("POST", "/api/mapping-templates", nil), nil); err != nil {
		t.Fatalf("non-template path gated: %v", err)
	}
}

func TestEditorLockedFormatsOnlySystemAdminOrVerticalHead(t *testing.T) {
	e := newGovEnv(t)
	author := e.persona("author.demo@records.example")
	checker := e.persona("checker.demo@records.example")
	publisher := e.persona("publisher.demo@records.example")
	admin := editorPlatformUser(t, e, "sysadmin.lock@records.example", "platform_admin")

	// an author cannot lock their own layout
	l := buildDemoLayout(t, author)
	d := l.Draft
	d.Entry.Lock = govLockStatutory
	if r := author.do("PUT", "/gov/layouts/"+l.ID, map[string]any{"expected_revision": l.Revision, "draft": d}); r.Status != 403 || !strings.Contains(string(r.Body), "locked_format") {
		t.Fatalf("author locking: %d %s", r.Status, r.Body)
	}
	// an unknown lock value is refused
	d.Entry.Lock = "sort_of_locked"
	if r := admin.do("PUT", "/gov/layouts/"+l.ID, map[string]any{"expected_revision": l.Revision, "draft": d}); r.Status != 422 {
		t.Fatalf("invalid lock: %d %s", r.Status, r.Body)
	}
	// the system administrator locks it
	d.Entry.Lock = govLockStatutory
	r := admin.do("PUT", "/gov/layouts/"+l.ID, map[string]any{"expected_revision": l.Revision, "draft": d})
	if r.Status != 200 {
		t.Fatalf("admin locking: %d %s", r.Status, r.Body)
	}
	decodeInto(t, r, &l)
	lockedRev := l.Revision

	// the author can no longer change, unlock, restore or archive it
	d = l.Draft
	d.Entry.Title = "Changed by author"
	if r := author.do("PUT", "/gov/layouts/"+l.ID, map[string]any{"expected_revision": l.Revision, "draft": d}); r.Status != 403 {
		t.Fatalf("author edit of locked: %d %s", r.Status, r.Body)
	}
	d = l.Draft
	d.Entry.Lock = ""
	if r := author.do("PUT", "/gov/layouts/"+l.ID, map[string]any{"expected_revision": l.Revision, "draft": d}); r.Status != 403 {
		t.Fatalf("author unlock: %d %s", r.Status, r.Body)
	}
	if r := author.do("POST", "/gov/layouts/"+l.ID+"/restore", map[string]any{"revision": 1, "expected_revision": l.Revision}); r.Status != 403 {
		t.Fatalf("author restore of locked: %d %s", r.Status, r.Body)
	}
	if r := author.do("DELETE", "/gov/layouts/"+l.ID, nil); r.Status != 403 {
		t.Fatalf("author archive of locked: %d %s", r.Status, r.Body)
	}

	// it still goes through maker, checker and publisher
	editorPublish(t, author, checker, publisher, l.ID, "locked v1", "2026-01-01", "")
	if got, ok := e.srv.lib.Get(l.FormatID); !ok || got.Lock != govLockStatutory {
		t.Fatalf("published entry lost its lock: %v %q", ok, got.Lock)
	}
	// a copy of the locked format starts locked: the author cannot make one
	if r := author.do("POST", "/gov/layouts", map[string]any{"start": "copy", "format_id": l.FormatID}); r.Status != 403 {
		t.Fatalf("author copy of locked: %d %s", r.Status, r.Body)
	}
	var pubs struct {
		Items []map[string]any `json:"items"`
	}
	decodeInto(t, publisher.do("GET", "/gov/publications", nil), &pubs)
	pid := ""
	for _, p := range pubs.Items {
		if p["format_id"] == l.FormatID {
			pid = p["id"].(string)
		}
	}
	decodeInto(t, admin.do("GET", "/gov/layouts/"+l.ID, nil), &l)
	if r := author.do("POST", "/gov/layouts/"+l.ID+"/edit-published", map[string]any{"publication_id": pid, "expected_revision": l.Revision}); r.Status != 403 {
		t.Fatalf("author edit-published of locked: %d %s", r.Status, r.Body)
	}

	// the system administrator can change it, and unlock it
	d = l.Draft
	d.Entry.Title = "Changed by system administrator"
	if r := admin.do("PUT", "/gov/layouts/"+l.ID, map[string]any{"expected_revision": l.Revision, "draft": d}); r.Status != 200 {
		t.Fatalf("admin edit of locked: %d %s", r.Status, r.Body)
	} else {
		decodeInto(t, r, &l)
	}
	if l.Revision <= lockedRev {
		t.Fatalf("admin edit not saved: %d", l.Revision)
	}
	if r := admin.do("POST", "/gov/layouts", map[string]any{"start": "copy", "format_id": l.FormatID}); r.Status != 201 {
		t.Fatalf("admin copy of locked: %d %s", r.Status, r.Body)
	}
	d = l.Draft
	d.Entry.Lock = ""
	if r := admin.do("PUT", "/gov/layouts/"+l.ID, map[string]any{"expected_revision": l.Revision, "draft": d}); r.Status != 200 {
		t.Fatalf("admin unlock: %d %s", r.Status, r.Body)
	} else {
		l = layoutResp{} // "lock" is omitted when empty: decode into a fresh value
		decodeInto(t, r, &l)
	}
	if l.Draft.Entry.Lock != "" {
		t.Fatalf("still locked after unlock: %q", l.Draft.Entry.Lock)
	}
	// once unlocked the author may edit again
	d = l.Draft
	d.Entry.Title = "Author edit after unlock"
	if r := author.do("PUT", "/gov/layouts/"+l.ID, map[string]any{"expected_revision": l.Revision, "draft": d}); r.Status != 200 {
		t.Fatalf("author edit after unlock: %d %s", r.Status, r.Body)
	}
}

func TestEditorLockGateRoles(t *testing.T) {
	locked := workforce.FormatEntry{Lock: govLockStatutory}
	free := workforce.FormatEntry{}
	for _, tc := range []struct {
		role  string
		grant bool
		want  int // 0 = allowed
	}{
		{"platform_admin", false, 0},
		{"karma_vertical_head", false, 0},
		{"platform_admin", true, 403}, // acting under a support grant
		{"karma_vertical_head", true, 403},
		{"compliance_author", false, 403},
		{"compliance_checker", false, 403},
		{"release_publisher", false, 403},
		{"karma_manager", false, 403},
		{"karma_operator", false, 403},
		{"admin", false, 403},
	} {
		a := &authCtx{}
		a.Role.ID = tc.role
		if tc.grant {
			a.Grant = &SupportGrant{}
		}
		got := 0
		if e := govLockGate(a, free, locked); e != nil {
			got = e.Status
		}
		if got != tc.want {
			t.Errorf("%s grant=%v: %d want %d", tc.role, tc.grant, got, tc.want)
		}
		if e := govLockGate(a, free); e != nil {
			t.Errorf("%s: unlocked format gated: %v", tc.role, e)
		}
	}
	if e := govLockGate(nil, locked); e == nil {
		t.Error("nil caller allowed on a locked format")
	}
}
