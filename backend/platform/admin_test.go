// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/csv"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"interim-registers/render"
	"interim-registers/workforce"
)

// ---------- harness ----------

// ctlRenderer is a renderer the test controls: it can hold every render
// until released, and refuse the failFormat with a render.BlockedError.
type ctlRenderer struct {
	mu      sync.Mutex
	gate    chan struct{}
	blocked bool
}

func (c *ctlRenderer) hold() {
	c.mu.Lock()
	c.gate = make(chan struct{})
	c.mu.Unlock()
}

func (c *ctlRenderer) release() {
	c.mu.Lock()
	if c.gate != nil {
		close(c.gate)
		c.gate = nil
	}
	c.mu.Unlock()
}

func (c *ctlRenderer) setBlocked(b bool) { c.mu.Lock(); c.blocked = b; c.mu.Unlock() }

func (c *ctlRenderer) Render(ctx context.Context, r workforce.RenderRequest) (*workforce.RenderResult, error) {
	c.mu.Lock()
	g, blocked := c.gate, c.blocked
	c.mu.Unlock()
	if g != nil {
		select {
		case <-g:
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
	if r.Entry.ID == failFormat && blocked {
		return nil, &render.BlockedError{Blockers: []render.Blocker{
			{Code: "VALUE_TOO_WIDE", Field: "c02", Message: "This exact value cannot be rendered legibly in the current draft cell"},
			{Code: "MISSING_SCOPE", Field: "establishment_name_address", Message: "Establishment name and address are required"}}}
	}
	pdf := []byte("%PDF-1.4\n% ctl " + r.Entry.ID + " " + r.Period + "\n")
	return &workforce.RenderResult{PDF: pdf, PDFSHA256: sha256Hex(pdf), Pages: 1}, nil
}

func newEnvRend(t *testing.T, rend workforce.Renderer) *testEnv {
	t.Helper()
	dir := t.TempDir()
	clock := &testClock{t: time.Date(2026, 10, 18, 9, 0, 0, 0, time.UTC)}
	srv, err := NewServer(Config{DataDir: dir, Clock: clock.Now, TestModePayments: true}, newFakeLib(), rend, fakeCompliance{})
	if err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	mux.Handle("/api/v2/", srv.Handler())
	hs := httptest.NewServer(mux)
	e := &testEnv{t: t, srv: srv, http: hs, clock: clock, dir: dir}
	t.Cleanup(func() { hs.Close(); srv.Close() })
	return e
}

// platformEnv is an env with the platform org and its personas seeded.
func platformEnv(t *testing.T) *testEnv {
	t.Helper()
	e := newEnv(t)
	if err := e.srv.SeedPlatform(); err != nil {
		t.Fatal(err)
	}
	return e
}

func adminEmail(role string) string {
	for _, p := range AdminPersonas {
		if p.Role == role {
			return p.Email
		}
	}
	panic(role)
}

func (c *client) acting(method, path, org string, body any) resp {
	c.e.t.Helper()
	var rd *bytes.Reader
	ct := ""
	if body != nil {
		b, _ := json.Marshal(body)
		rd, ct = bytes.NewReader(b), "application/json"
	} else {
		rd = bytes.NewReader(nil)
	}
	return c.raw(method, path, rd, ct, map[string]string{"X-CSRF-Token": c.csrf, grantActingHeader: org})
}

func auditItems(t *testing.T, r resp) []map[string]any {
	t.Helper()
	if r.Status != 200 {
		t.Fatalf("audit %d %s", r.Status, r.Body)
	}
	var out []map[string]any
	for _, x := range r.json(t)["items"].([]any) {
		out = append(out, x.(map[string]any))
	}
	return out
}

func platformOrgID(t *testing.T, e *testEnv) string {
	t.Helper()
	u, err := e.srv.repo.UserByEmail(adminEmail("platform_admin"))
	if err != nil {
		t.Fatal(err)
	}
	return u.OrgID
}

// ---------- roles ----------

// Every administration persona: a route whose capability the role holds is
// never forbidden, any other is 403 forbidden (as TestRoleRouteMatrix does
// for the phase-1 personas).
func TestAdminRoleRouteMatrix(t *testing.T) {
	e := platformEnv(t)
	// Pratik, 10 Dec 2026: the vertical head holds the system administrator's
	// full capability set (vertical_head_full_admin_test.go).
	assertVerticalHeadFullAdmin(t)
	for _, p := range AdminPersonas {
		c := e.login(p.Email, DemoPassword)
		me := c.do("GET", "/me", nil).json(t)
		if me["role"] != p.Role || me["workspace"] != "administration" || me["org_kind"] != "platform" {
			t.Fatalf("%s me %v", p.Role, me)
		}
		has := map[string]bool{}
		for _, x := range roleTable[p.Role].Caps {
			has[x] = true
		}
		for _, rt := range e.srv.router.routes {
			if rt.cap == "" {
				continue
			}
			segs := make([]string, len(rt.segs))
			for i, s := range rt.segs {
				if strings.HasPrefix(s, "{") {
					s = "doesnotexist"
				}
				segs[i] = s
			}
			path := "/" + strings.Join(segs, "/")
			r := c.do(rt.method, path, map[string]any{})
			forbidden := r.Status == http.StatusForbidden && strings.Contains(string(r.Body), `"code":"forbidden"`)
			allowed := routeAllowed(p.Role, has, rt) // roles_test.go: access-matrix routes follow mayManageAccess
			if allowed && forbidden {
				t.Errorf("%s: %s %s forbidden although role has %s", p.Role, rt.method, path, rt.cap)
			}
			if !allowed && !forbidden {
				t.Errorf("%s: %s %s returned %d, want 403 forbidden (%s)", p.Role, rt.method, path, r.Status, rt.cap)
			}
		}
	}
	// tenant administrators read their own audit log, run privacy actions and
	// grant support access; their other roles do not
	for id, d := range roleTable {
		if contains(d.OrgKinds, "platform") {
			continue
		}
		want := d.Admin
		for _, c := range tenantAdminCaps {
			if contains(d.Caps, c) != want {
				t.Errorf("role %s has %s = %v", id, c, !want)
			}
		}
	}
	// a pricing or CMS role can never publish rules or reach tenant data.
	// platform_admin is not in this list: since b739322 the system
	// administrator holds every capability any role holds (zz_admin_caps.go).
	for _, id := range []string{"cms_editor", "pricing_editor", "billing_admin", "privacy_admin", "support_operator"} {
		for _, c := range []string{"source.read", "output.read", "location.read", "release.publish", "rule.publish"} {
			if contains(roleTable[id].Caps, c) {
				t.Errorf("%s holds %s", id, c)
			}
		}
	}
}

// ---------- audit ----------

func TestAuditChainTamperDetectionAndNoBodies(t *testing.T) {
	e := newEnv(t)
	c := e.client().mustRegister("audit@example.com")
	c.sample()
	if r := c.do("POST", "/locations", map[string]any{"name": "Audit test site", "state": "Karnataka", "type": "shop"}); r.Status >= 500 {
		t.Fatalf("location %d", r.Status)
	}
	c.do("POST", "/support/grants/=HYPERLINK(1)/revoke", map[string]any{}) // 404, subject from the path
	items := auditItems(t, c.do("GET", "/audit", nil))
	if len(items) < 4 {
		t.Fatalf("audit has %d entries", len(items))
	}
	var sawRegister, sawSample, saw404 bool
	for _, it := range items {
		switch it["route"] {
		case "/auth/register":
			sawRegister = it["actor_email"] == "audit@example.com" && it["status"].(float64) == 201
		case "/datasets/sample":
			sawSample = it["subject_id"] != "" && it["status"].(float64) == 201 && it["request_id"] != ""
		case "/support/grants/{id}/revoke":
			saw404 = it["status"].(float64) == 404 && it["error_code"] == "not_found"
		}
		if it["org_id"] != c.org || it["prev"] == "" {
			t.Fatalf("entry %v", it)
		}
	}
	if !sawRegister || !sawSample || !saw404 {
		t.Fatalf("missing entries register=%v sample=%v 404=%v: %v", sawRegister, sawSample, saw404, items)
	}
	month := e.clock.Now().Format("2006-01")
	logPath := filepath.Join(e.dir, "audit", c.org, month+".jsonl")
	raw, err := os.ReadFile(logPath)
	if err != nil {
		t.Fatal(err)
	}
	for _, secret := range []string{"correct horse battery", c.csrf, "csrf", "password", "Audit test site"} {
		if bytes.Contains(raw, []byte(secret)) {
			t.Fatalf("audit log contains request/response body data %q", secret)
		}
	}
	v := c.do("GET", "/audit/verify", nil).json(t)
	if v["ok"] != true {
		t.Fatalf("verify before tamper %v", v)
	}
	lines := bytes.Split(bytes.TrimSuffix(raw, []byte("\n")), []byte("\n"))
	check := func(name string, content []byte, wantSeq float64, wantProblem string) {
		t.Helper()
		if err := os.WriteFile(logPath, content, 0o600); err != nil {
			t.Fatal(err)
		}
		v := c.do("GET", "/audit/verify?month="+month, nil).json(t)
		f := v["files"].([]any)[0].(map[string]any)
		if v["ok"] != false || f["ok"] != false || f["bad_seq"].(float64) != wantSeq || !strings.Contains(f["problem"].(string), wantProblem) {
			t.Fatalf("%s: verify %v", name, v)
		}
	}
	join := func(ls [][]byte) []byte { return append(bytes.Join(ls, []byte("\n")), '\n') }
	// an edited line breaks the next line's prev
	edited := append([][]byte(nil), lines...)
	edited[1] = bytes.Replace(edited[1], []byte(`"status":201`), []byte(`"status":200`), 1)
	if bytes.Equal(edited[1], lines[1]) {
		edited[1] = bytes.Replace(edited[1], []byte(`"method":"POST"`), []byte(`"method":"PUT"`), 1)
	}
	check("edit", join(edited), 3, "hash chain broken")
	// a removed line breaks the sequence
	removed := append(append([][]byte(nil), lines[:1]...), lines[2:]...)
	check("remove", join(removed), 2, "sequence")
	// truncation is caught by the head
	check("truncate", join(lines[:len(lines)-1]), float64(len(lines)-1), "truncated or edited")
	// restored: valid again
	check2 := func() {
		_ = os.WriteFile(logPath, raw, 0o600)
	}
	check2()
	if v := c.do("GET", "/audit/verify", nil).json(t); v["ok"] != true {
		t.Fatalf("verify after restore %v", v)
	}

	// CSV export neutralises formulas
	r := c.do("GET", "/audit/export.csv", nil)
	if r.Status != 200 || !strings.HasPrefix(r.Header.Get("Content-Type"), "text/csv") {
		t.Fatalf("csv %d", r.Status)
	}
	rows, err := csv.NewReader(bytes.NewReader(r.Body)).ReadAll()
	if err != nil || len(rows) < 2 {
		t.Fatalf("csv rows %v %v", err, len(rows))
	}
	found := false
	for _, row := range rows[1:] {
		for _, cell := range row {
			if strings.HasPrefix(cell, "=") || strings.HasPrefix(cell, "+") || strings.HasPrefix(cell, "@") {
				t.Fatalf("formula not neutralised: %q", cell)
			}
			if cell == "'=HYPERLINK(1)" {
				found = true
			}
		}
	}
	if !found {
		t.Fatalf("subject not exported: %s", r.Body)
	}

	// another org's admin sees only its own log; it cannot ask for this org
	o := e.client().mustRegister("other@example.com")
	for _, it := range auditItems(t, o.do("GET", "/audit", nil)) {
		if it["org_id"] != o.org {
			t.Fatalf("cross-org entry %v", it)
		}
	}
	if r := o.do("GET", "/audit?org_id="+c.org, nil); r.Status != 404 {
		t.Fatalf("cross-org audit %d", r.Status)
	}
	// a preparer has no audit.read
	c.do("POST", "/members", map[string]any{"email": "prep.audit@example.com", "name": "P", "role": "preparer", "initial_password": "initial password 1"})
	if r := e.login("prep.audit@example.com", "initial password 1").do("GET", "/audit", nil); r.Status != 403 {
		t.Fatalf("preparer audit %d", r.Status)
	}
}

func TestAuditPlatformCrossOrg(t *testing.T) {
	e := platformEnv(t)
	c := e.client().mustRegister("tenant@example.com")
	c.sample()
	pa := e.login(adminEmail("platform_admin"), DemoPassword)
	all := auditItems(t, pa.do("GET", "/audit?limit=500", nil))
	seen := false
	for _, it := range all {
		if it["org_id"] == c.org {
			seen = true
		}
	}
	if !seen {
		t.Fatal("platform audit.read does not see tenant entries")
	}
	only := auditItems(t, pa.do("GET", "/audit?org_id="+c.org, nil))
	for _, it := range only {
		if it["org_id"] != c.org {
			t.Fatalf("filter by org %v", it)
		}
	}
	if r := pa.do("GET", "/audit?route=/datasets/sample&status=2xx", nil); len(auditItems(t, r)) != 1 {
		t.Fatalf("route+status filter: %s", r.Body)
	}
}

// ---------- support access grants ----------

func TestSupportGrantScopeExpiryAttribution(t *testing.T) {
	e := platformEnv(t)
	client := e.client().mustRegister("client@example.com")
	client.sample()
	plat := platformOrgID(t, e)
	g := client.do("GET", "/support/grants", nil).json(t)
	if !strings.Contains(string(adminMustJSON(g["grantees"])), plat) {
		t.Fatalf("platform org not offered: %v", g["grantees"])
	}
	// validation
	if r := client.do("POST", "/support/grants", map[string]any{"grantee_org_id": client.org, "scope": "admin", "hours": 0, "reason": "x"}); r.Status != 422 {
		t.Fatalf("invalid grant %d %s", r.Status, r.Body)
	}
	other := e.client().mustRegister("notsupport@example.com")
	if r := client.do("POST", "/support/grants", map[string]any{"grantee_org_id": other.org, "scope": "read", "hours": 2, "reason": "Help with upload"}); r.Status != 422 {
		t.Fatalf("grant to a company org %d", r.Status)
	}
	sup := e.login(adminEmail("support_operator"), DemoPassword)
	// no grant yet
	if r := sup.acting("GET", "/locations", client.org, nil); r.Status != 403 || !strings.Contains(string(r.Body), "no_active_grant") {
		t.Fatalf("without grant %d %s", r.Status, r.Body)
	}
	r := client.do("POST", "/support/grants", map[string]any{"grantee_org_id": plat, "scope": "read", "hours": 2, "reason": "Help with the September upload"})
	if r.Status != 201 {
		t.Fatalf("grant %d %s", r.Status, r.Body)
	}
	grantID := r.json(t)["id"].(string)
	acc := sup.do("GET", "/support/access", nil).json(t)["items"].([]any)
	if len(acc) != 1 || acc[0].(map[string]any)["client_org_name"] == "" {
		t.Fatalf("support access list %v", acc)
	}
	me := sup.acting("GET", "/me", client.org, nil).json(t)
	if me["org"].(map[string]any)["id"] != client.org || me["acting"].(map[string]any)["grant_id"] != grantID || me["workspace"] != "company" {
		t.Fatalf("acting me %v", me)
	}
	if r := sup.acting("GET", "/locations", client.org, nil); r.Status != 200 {
		t.Fatalf("read under grant %d %s", r.Status, r.Body)
	}
	if r := sup.acting("GET", "/datasets", client.org, nil); r.Status != 200 {
		t.Fatalf("datasets under grant %d", r.Status)
	}
	// read-only: every mutation refused
	for _, m := range []struct{ method, path string }{{"POST", "/datasets/sample"}, {"POST", "/myspace/messages"}, {"POST", "/locations"}} {
		if r := sup.acting(m.method, m.path, client.org, map[string]any{"template": "demo", "text": "hi"}); r.Status != 403 {
			t.Fatalf("%s %s under read grant %d %s", m.method, m.path, r.Status, r.Body)
		}
	}
	// not the grantee: another platform persona without support.access
	cms := e.login(adminEmail("cms_editor"), DemoPassword)
	if r := cms.acting("GET", "/locations", client.org, nil); r.Status != 403 {
		t.Fatalf("cms editor acting %d", r.Status)
	}
	// attribution in the client's log and in the support org's own log
	var under []map[string]any
	for _, it := range auditItems(t, client.do("GET", "/audit?grant=1", nil)) {
		under = append(under, it)
		if it["grant_id"] != grantID || it["actor_email"] != adminEmail("support_operator") || it["on_behalf_of"] != client.org || it["actor_org_id"] != plat {
			t.Fatalf("attribution %v", it)
		}
	}
	if len(under) < 4 {
		t.Fatalf("grant entries %d", len(under))
	}
	pa := e.login(adminEmail("platform_admin"), DemoPassword)
	if n := len(auditItems(t, pa.do("GET", "/audit?grant=1&org_id="+plat, nil))); n != len(under) {
		t.Fatalf("support org log has %d of %d grant entries", n, len(under))
	}
	// expiry
	e.clock.Advance(2*time.Hour + time.Second)
	if r := sup.acting("GET", "/locations", client.org, nil); r.Status != 403 || !strings.Contains(string(r.Body), "no_active_grant") {
		t.Fatalf("after expiry %d", r.Status)
	}
	// prepare scope allows preparation; revoke ends it
	r = client.do("POST", "/support/grants", map[string]any{"grantee_org_id": plat, "scope": "prepare", "hours": 4, "reason": "Prepare the October registers"})
	gid := r.json(t)["id"].(string)
	if r := sup.acting("POST", "/datasets/sample", client.org, map[string]any{"template": "demo"}); r.Status != 201 {
		t.Fatalf("prepare under grant %d %s", r.Status, r.Body)
	}
	if r := sup.acting("POST", "/locations", client.org, map[string]any{"name": "X"}); r.Status != 403 {
		t.Fatalf("location.manage under prepare grant %d", r.Status)
	}
	if r := other.do("POST", "/support/grants/"+gid+"/revoke", nil); r.Status != 404 {
		t.Fatalf("revoke by another org %d", r.Status)
	}
	if r := client.do("POST", "/support/grants/"+gid+"/revoke", nil); r.Status != 200 || r.json(t)["status"] != "revoked" {
		t.Fatalf("revoke %d %s", r.Status, r.Body)
	}
	if r := sup.acting("GET", "/locations", client.org, nil); r.Status != 403 {
		t.Fatalf("after revoke %d", r.Status)
	}
	// the helper other workstreams use
	u, _ := e.srv.repo.UserByEmail(adminEmail("support_operator"))
	if _, ok := e.srv.activeGrant(u, client.org); ok {
		t.Fatal("activeGrant after revoke")
	}
}

func adminMustJSON(v any) []byte { b, _ := json.Marshal(v); return b }

// ---------- privacy ----------

func TestPrivacyExportZipContents(t *testing.T) {
	e := newEnv(t)
	c := e.client().mustRegister("export@example.com")
	ds := c.sample()
	id := c.do("POST", "/bundles", map[string]any{"dataset_id": ds, "period_from": "2026-09", "period_to": "2026-09"}).json(t)["id"].(string)
	c.waitBundle(id)
	r := c.do("POST", "/privacy/export", nil)
	if r.Status != 200 || r.Header.Get("Content-Type") != "application/zip" {
		t.Fatalf("export %d %s", r.Status, r.Body)
	}
	zr, err := zip.NewReader(bytes.NewReader(r.Body), int64(len(r.Body)))
	if err != nil {
		t.Fatal(err)
	}
	files := map[string][]byte{}
	for _, f := range zr.File {
		rc, _ := f.Open()
		var b bytes.Buffer
		_, _ = b.ReadFrom(rc)
		rc.Close()
		files[f.Name] = b.Bytes()
	}
	month := e.clock.Now().Format("2006-01")
	for _, want := range []string{"README.txt", "manifest.json", "organisation.json", "members.json", "locations.json", "retention.json",
		"support-grants.json", "datasets/" + ds + ".json", "bundles/" + id + ".json", "audit/" + month + ".jsonl"} {
		if _, ok := files[want]; !ok {
			t.Fatalf("export lacks %s (has %v)", want, adminKeysOf(files))
		}
	}
	if bytes.Contains(files["members.json"], []byte("argon2")) || bytes.Contains(files["members.json"], []byte("password_hash")) {
		t.Fatal("export contains password hashes")
	}
	var man struct {
		Files []struct {
			Path, SHA256 string
		}
	}
	_ = json.Unmarshal(files["manifest.json"], &man)
	if len(man.Files) != len(files)-1 {
		t.Fatalf("manifest lists %d of %d files", len(man.Files), len(files)-1)
	}
	for _, f := range man.Files {
		if sha256Hex(files[f.Path]) != f.SHA256 {
			t.Fatalf("manifest hash of %s", f.Path)
		}
	}
	if !bytes.Contains(files["README.txt"], []byte("SYNTHETIC")) {
		t.Fatal("README does not state synthetic data")
	}
}

func adminKeysOf(m map[string][]byte) []string {
	var out []string
	for k := range m {
		out = append(out, k)
	}
	return out
}

func TestPrivacyDeleteHoldAndLegalHold(t *testing.T) {
	e := platformEnv(t)
	c := e.client().mustRegister("delete@example.com")
	c.sample()
	if r := c.do("POST", "/privacy/delete-requests", map[string]any{"confirm_phrase": "delete"}); r.Status != 422 || !strings.Contains(string(r.Body), "confirmation_mismatch") {
		t.Fatalf("wrong phrase %d %s", r.Status, r.Body)
	}
	phrase := c.do("GET", "/privacy", nil).json(t)["confirm_phrase"].(string)
	r := c.do("POST", "/privacy/delete-requests", map[string]any{"confirm_phrase": phrase})
	if r.Status != 201 {
		t.Fatalf("delete request %d %s", r.Status, r.Body)
	}
	req := r.json(t)
	if r := c.do("POST", "/privacy/delete-requests", map[string]any{"confirm_phrase": phrase}); r.Status != 409 {
		t.Fatalf("second request %d", r.Status)
	}
	exec, _ := time.Parse(time.RFC3339, req["execute_after"].(string))
	if d := exec.Sub(e.clock.Now()); d != 7*24*time.Hour {
		t.Fatalf("hold %v", d)
	}
	datasets := func() int { l, _ := e.srv.repo.ListDatasets(c.org); return len(l) }
	if datasets() != 1 {
		t.Fatalf("datasets %d", datasets())
	}
	// not before the hold ends
	e.clock.Advance(6 * 24 * time.Hour)
	c = e.login("delete@example.com", "correct horse battery")
	if _, err := e.srv.runSweep("manual", "test", ""); err != nil {
		t.Fatal(err)
	}
	if datasets() != 1 {
		t.Fatal("deleted during the hold")
	}
	// a legal hold blocks it after the hold too
	pv := e.login(adminEmail("privacy_admin"), DemoPassword)
	if r := pv.do("POST", "/admin/privacy/orgs/"+c.org+"/hold", map[string]any{"hold": true, "reason": "Synthetic inspection dispute"}); r.Status != 200 {
		t.Fatalf("hold %d %s", r.Status, r.Body)
	}
	if r := c.do("POST", "/admin/privacy/orgs/"+c.org+"/hold", map[string]any{"hold": false}); r.Status != 403 {
		t.Fatalf("tenant releasing a hold %d", r.Status)
	}
	e.clock.Advance(2 * 24 * time.Hour)
	c, pv = e.login("delete@example.com", "correct horse battery"), e.login(adminEmail("privacy_admin"), DemoPassword)
	run, err := e.srv.runSweep("manual", "test", "")
	if err != nil {
		t.Fatal(err)
	}
	if datasets() != 1 || len(run.Held) != 1 || len(run.Completed) != 0 {
		t.Fatalf("legal hold not respected: %+v", run)
	}
	pv.do("POST", "/admin/privacy/orgs/"+c.org+"/hold", map[string]any{"hold": false})
	// cancellation is possible while pending; a new request starts a new hold
	if r := c.do("POST", "/privacy/delete-requests/"+req["id"].(string)+"/cancel", nil); r.Status != 200 {
		t.Fatalf("cancel %d", r.Status)
	}
	r = c.do("POST", "/privacy/delete-requests", map[string]any{"confirm_phrase": phrase})
	if r.Status != 201 {
		t.Fatalf("re-request %d", r.Status)
	}
	e.clock.Advance(7*24*time.Hour + time.Minute)
	c, pv = e.login("delete@example.com", "correct horse battery"), e.login(adminEmail("privacy_admin"), DemoPassword)
	sweep := pv.do("POST", "/admin/privacy/sweep", map[string]any{"dry_run": true}).json(t)
	if due := sweep["dry_run"].(map[string]any)["due"].([]any); len(due) != 1 {
		t.Fatalf("dry run due %v", sweep)
	}
	if datasets() != 1 {
		t.Fatal("dry run deleted")
	}
	res := pv.do("POST", "/admin/privacy/sweep", map[string]any{}).json(t)["run"].(map[string]any)
	if len(res["delete_requests_completed"].([]any)) != 1 || datasets() != 0 {
		t.Fatalf("executed %v, datasets %d", res, datasets())
	}
	var last map[string]any
	for _, x := range c.do("GET", "/privacy", nil).json(t)["delete_requests"].([]any) {
		if m := x.(map[string]any); m["id"] == r.json(t)["id"] {
			last = m
		}
	}
	if last["status"] != "completed" || last["deleted"].(map[string]any)["datasets"].(float64) != 1 {
		t.Fatalf("request %v", last)
	}
	// the deletion is in the audit log (system entry); the log itself is kept
	found := false
	for _, it := range auditItems(t, c.do("GET", "/audit", nil)) {
		if it["action"] == "privacy.delete_executed" && it["actor_id"] == "system" {
			found = true
		}
	}
	if !found {
		t.Fatal("no system audit entry for the deletion")
	}
}

func TestRetentionDryRunHoldAndSweep(t *testing.T) {
	e := platformEnv(t)
	c := e.client().mustRegister("retain@example.com")
	ds := c.sample()
	id := c.do("POST", "/bundles", map[string]any{"dataset_id": ds, "period_from": "2026-09", "period_to": "2026-09"}).json(t)["id"].(string)
	c.waitBundle(id)
	if r := c.do("PUT", "/privacy/retention", map[string]any{"bundles_months": 121, "datasets_months": -1}); r.Status != 422 {
		t.Fatalf("invalid retention %d", r.Status)
	}
	r := c.do("PUT", "/privacy/retention", map[string]any{"bundles_months": 1, "datasets_months": 2})
	if r.Status != 200 {
		t.Fatalf("retention %d %s", r.Status, r.Body)
	}
	plan := func() map[string]any { return c.do("GET", "/privacy/retention/dry-run", nil).json(t) }
	if n := len(plan()["delete"].([]any)); n != 0 {
		t.Fatalf("nothing is old yet, dry run lists %d", n)
	}
	e.clock.Advance(40 * 24 * time.Hour) // bundle older than 1 month, dataset not older than 2
	c = e.login("retain@example.com", "correct horse battery")
	p := plan()
	del := p["delete"].([]any)
	if len(del) != 1 || del[0].(map[string]any)["kind"] != "bundle" || del[0].(map[string]any)["id"] != id {
		t.Fatalf("dry run %v", p)
	}
	if c.do("GET", "/bundles/"+id, nil).Status != 200 {
		t.Fatal("dry run deleted")
	}
	// legal hold: listed as excluded, never deleted
	pv := e.login(adminEmail("privacy_admin"), DemoPassword)
	pv.do("POST", "/admin/privacy/orgs/"+c.org+"/hold", map[string]any{"hold": true, "reason": "Synthetic legal hold"})
	p = plan()
	if len(p["delete"].([]any)) != 0 || len(p["held"].([]any)) != 1 {
		t.Fatalf("held plan %v", p)
	}
	if _, err := e.srv.runSweep("manual", "test", ""); err != nil {
		t.Fatal(err)
	}
	if c.do("GET", "/bundles/"+id, nil).Status != 200 {
		t.Fatal("held bundle deleted")
	}
	pv.do("POST", "/admin/privacy/orgs/"+c.org+"/hold", map[string]any{"hold": false})
	e.clock.Advance(30 * 24 * time.Hour)
	c, pv = e.login("retain@example.com", "correct horse battery"), e.login(adminEmail("privacy_admin"), DemoPassword)
	if n := len(plan()["delete"].([]any)); n != 2 {
		t.Fatalf("bundle and dataset due, plan lists %d", n)
	}
	run, err := e.srv.runSweep("schedule", "system", "")
	if err != nil || run.Deleted["bundles"] != 1 || run.Deleted["datasets"] != 1 {
		t.Fatalf("sweep %+v %v", run, err)
	}
	if c.do("GET", "/bundles/"+id, nil).Status != 404 {
		t.Fatal("bundle not deleted")
	}
	if _, err := os.Stat(filepath.Join(e.dir, "bundles", id+".zip")); !os.IsNotExist(err) {
		t.Fatal("bundle ZIP left on disk")
	}
	// the platform overview lists the org without payroll data
	ov := pv.do("GET", "/admin/privacy", nil)
	if ov.Status != 200 || bytes.Contains(ov.Body, []byte("employees")) {
		t.Fatalf("overview %d", ov.Status)
	}
	if r := c.do("GET", "/admin/privacy", nil); r.Status != 403 {
		t.Fatalf("tenant platform overview %d", r.Status)
	}
}

// ---------- CMS ----------

func TestContentSanitisationVersioningRollback(t *testing.T) {
	e := platformEnv(t)
	cms := e.login(adminEmail("cms_editor"), DemoPassword)
	bad := map[string]string{
		"script":       "<script>alert(1)</script>",
		"img":          `Hello <img src=x onerror=alert(1)>`,
		"js link":      "[click](javascript:alert(1))",
		"data link":    "[x](data:text/html;base64,PHNjcmlwdD4=)",
		"entity":       "&#60;script&#62;",
		"named entity": "&lt;b&gt;",
		"bidi":         "safe‮txt",
		"protocol rel": "[x](//evil.example)",
		"svg":          "<svg/onload=alert(1)>",
		"broken link":  "[x](https://ok.example) and ](javascript:1)",
	}
	for name, v := range bad {
		r := cms.do("PUT", "/admin/content/draft", map[string]any{"data": map[string]any{"blocks": map[string]string{"landing.hero.sub": v}}})
		if r.Status != 422 {
			t.Errorf("%s accepted (%d): %q", name, r.Status, v)
		}
	}
	for name, blocks := range map[string]map[string]string{
		"unknown key":       {"landing.nope": "x"},
		"link in title":     {"landing.hero.eyebrow": "[x](https://example.com)"},
		"newline in plain":  {"landing.faq.1.q": "a\nb"},
		"too long":          {"landing.hero.eyebrow": strings.Repeat("x", 81)},
		"empty required":    {"help.intro": "  "},
		"five title lines":  {"landing.hero.title": "a\nb\nc\nd\ne"},
		"control character": {"landing.hero.sub": "a\x07b"},
	} {
		if r := cms.do("PUT", "/admin/content/draft", map[string]any{"data": map[string]any{"blocks": blocks}}); r.Status != 422 {
			t.Errorf("%s accepted: %d", name, r.Status)
		}
	}
	good := "Prepared **from your data**, *reviewed by you*. See [the library](https://records.example/coverage). 5 < 6."
	r := cms.do("PUT", "/admin/content/draft", map[string]any{"data": map[string]any{"blocks": map[string]string{
		"landing.hero.sub": good, "landing.hero.title": "Your data.\nThe right records.\nOne reviewed workflow."}}, "note": "PR test"})
	if r.Status != 200 {
		t.Fatalf("draft %d %s", r.Status, r.Body)
	}
	d := r.json(t)
	if d["revision"].(float64) != 1 || d["version"].(float64) != 1 {
		t.Fatalf("draft %v", d)
	}
	// stale revision
	if r := cms.do("PUT", "/admin/content/draft", map[string]any{"data": map[string]any{"blocks": map[string]string{}}, "expected_revision": 0}); r.Status != 409 {
		t.Fatalf("stale save %d", r.Status)
	}
	// nothing public until published
	pub := func() map[string]any { return e.client().do("GET", "/content", nil).json(t) }
	if len(pub()["blocks"].(map[string]any)) != 0 {
		t.Fatal("draft visible publicly")
	}
	// a pricing editor cannot publish copy
	if r := e.login(adminEmail("pricing_editor"), DemoPassword).do("POST", "/admin/content/publish", nil); r.Status != 403 {
		t.Fatalf("pricing editor publish %d", r.Status)
	}
	if r := cms.do("POST", "/admin/content/publish", map[string]any{"expected_revision": 1}); r.Status != 200 {
		t.Fatalf("publish %d %s", r.Status, r.Body)
	}
	p := pub()
	if p["version"].(float64) != 1 || p["blocks"].(map[string]any)["landing.hero.sub"] != good {
		t.Fatalf("public %v", p)
	}
	// second version, then roll back to 1 and to the built-in text
	cms.do("PUT", "/admin/content/draft", map[string]any{"data": map[string]any{"blocks": map[string]string{"help.notice": "Maintenance on **Sunday**."}}})
	cms.do("POST", "/admin/content/publish", nil)
	if p := pub(); p["version"].(float64) != 2 || p["blocks"].(map[string]any)["landing.hero.sub"] != nil {
		t.Fatalf("v2 %v", p)
	}
	if r := cms.do("POST", "/admin/content/versions/1/rollback", nil); r.Status != 201 {
		t.Fatalf("rollback %d %s", r.Status, r.Body)
	}
	if p := pub(); p["version"].(float64) != 3 || p["blocks"].(map[string]any)["landing.hero.sub"] != good {
		t.Fatalf("after rollback %v", p)
	}
	st := cms.do("GET", "/admin/content", nil).json(t)
	vs := st["versions"].([]any)
	if len(vs) != 3 || vs[0].(map[string]any)["status"] != "published" || vs[1].(map[string]any)["status"] != "superseded" {
		t.Fatalf("versions %v", vs)
	}
	cms.do("POST", "/admin/content/versions/0/rollback", nil)
	if p := pub(); len(p["blocks"].(map[string]any)) != 0 {
		t.Fatalf("built-in rollback %v", p)
	}
	if r := cms.do("POST", "/admin/content/versions/99/rollback", nil); r.Status != 404 {
		t.Fatalf("unknown version %d", r.Status)
	}
}

// The CMS schema keys, kinds and limits are the same as the site's built-in
// copy (frontend/src/v2/content/copy-defaults.json), and every default is
// itself valid copy.
func TestContentSchemaMatchesFrontend(t *testing.T) {
	b, err := os.ReadFile(filepath.Join("..", "..", "frontend", "src", "v2", "content", "copy-defaults.json"))
	if err != nil {
		t.Skip("frontend copy defaults not available:", err)
	}
	var doc struct {
		Blocks []struct {
			Key, Kind, Default string
			Max                int
			Optional           bool
		}
	}
	if err := json.Unmarshal(b, &doc); err != nil {
		t.Fatal(err)
	}
	if len(doc.Blocks) != len(cmsSchema) {
		t.Fatalf("frontend %d blocks, backend %d", len(doc.Blocks), len(cmsSchema))
	}
	for i, fb := range doc.Blocks {
		gb := cmsSchema[i]
		if fb.Key != gb.Key || fb.Kind != gb.Kind || fb.Max != gb.Max || fb.Optional != gb.Optional {
			t.Errorf("block %d: frontend %+v backend %+v", i, fb, gb)
		}
		if msg := cmsCheckCopy(gb, fb.Default); msg != "" {
			t.Errorf("default of %s is not valid copy: %s", fb.Key, msg)
		}
	}
}

// ---------- pricing ----------

func TestPricingValidationVersioningAndNewCheckoutsOnly(t *testing.T) {
	e := platformEnv(t)
	buyer := e.client().mustRegister("buyer@example.com")
	buyer.sample()
	r := buyer.do("POST", "/checkout", map[string]any{"plan_id": "basic", "months": 1})
	if r.Status != 201 {
		t.Fatalf("checkout %d %s", r.Status, r.Body)
	}
	oldOrder := r.json(t)["order"].(map[string]any)
	pe := e.login(adminEmail("pricing_editor"), DemoPassword)
	base := pe.do("GET", "/admin/pricing", nil).json(t)
	builtin := base["builtin"].(map[string]any)
	cfg := func(mut func(c map[string]any)) map[string]any {
		var c map[string]any
		_ = json.Unmarshal(adminMustJSON(builtin), &c)
		mut(c)
		return c
	}
	plan := func(c map[string]any, id string) map[string]any {
		for _, p := range c["plans"].([]any) {
			if p.(map[string]any)["id"] == id {
				return p.(map[string]any)
			}
		}
		panic(id)
	}
	for name, c := range map[string]map[string]any{
		"bad price":        cfg(func(c map[string]any) { plan(c, "basic")["price_inr_month"] = "20.005" }),
		"free tier priced": cfg(func(c map[string]any) { plan(c, "starter")["price_inr_month"] = "5.00" }),
		"paid at zero":     cfg(func(c map[string]any) { plan(c, "premium")["price_inr_month"] = "0" }),
		"higher cheaper":   cfg(func(c map[string]any) { plan(c, "platinum")["price_inr_month"] = "10.00" }),
		"duplicate tier":   cfg(func(c map[string]any) { plan(c, "premium")["tier"] = "basic" }),
		"trial too big":    cfg(func(c map[string]any) { c["trial_downloads"] = 51 }),
		"no includes":      cfg(func(c map[string]any) { plan(c, "basic")["includes"] = []string{} }),
		"html line":        cfg(func(c map[string]any) { plan(c, "basic")["includes"] = []string{"<b>x</b>"} }),
		"unknown field":    cfg(func(c map[string]any) { c["coverage"] = "all acts" }),
		"too expensive":    cfg(func(c map[string]any) { plan(c, "platinum")["price_inr_month"] = "10000.01" }),
	} {
		if r := pe.do("PUT", "/admin/pricing/draft", map[string]any{"data": c}); r.Status != 422 {
			t.Errorf("%s accepted: %d %s", name, r.Status, r.Body)
		}
	}
	next := cfg(func(c map[string]any) {
		plan(c, "basic")["price_inr_month"] = "22"
		plan(c, "basic")["name"] = "Basic plus"
		c["trial_downloads"] = 5
	})
	if r := pe.do("PUT", "/admin/pricing/draft", map[string]any{"data": next}); r.Status != 200 {
		t.Fatalf("draft %d %s", r.Status, r.Body)
	}
	// the draft changes nothing yet
	if p := plan(e.client().do("GET", "/plans", nil).json(t), "basic"); p["price_inr_month"] != "20.00" {
		t.Fatalf("draft leaked %v", p)
	}
	if r := e.login(adminEmail("cms_editor"), DemoPassword).do("POST", "/admin/pricing/publish", nil); r.Status != 403 {
		t.Fatalf("cms editor publishing prices %d", r.Status)
	}
	if r := pe.do("POST", "/admin/pricing/publish", nil); r.Status != 200 {
		t.Fatalf("publish %d %s", r.Status, r.Body)
	}
	pl := e.client().do("GET", "/plans", nil).json(t)
	if p := plan(pl, "basic"); p["price_inr_month"] != "22.00" || p["name"] != "Basic plus" || pl["pricing_version"].(float64) != 1 {
		t.Fatalf("published plans %v", pl)
	}
	// new checkout at the new price; the old order and its entitlement unchanged
	r = buyer.do("POST", "/checkout", map[string]any{"plan_id": "basic", "months": 1})
	if r.Status != 201 || r.json(t)["order"].(map[string]any)["unit_price_inr_employee_month"] != "22.00" {
		t.Fatalf("new checkout %d %s", r.Status, r.Body)
	}
	orders := buyer.do("GET", "/orders", nil).json(t)["orders"].([]any)
	for _, o := range orders {
		if m := o.(map[string]any); m["id"] == oldOrder["id"] && m["unit_price_inr_employee_month"] != "20.00" {
			t.Fatalf("existing order changed %v", m)
		}
	}
	// new registrations get the new trial allowance; existing ones keep theirs
	if sub := buyer.do("GET", "/me", nil).json(t)["subscription"].(map[string]any)["trial"].(map[string]any); sub["bundle_limit"].(float64) != 3 {
		t.Fatalf("existing trial changed %v", sub)
	}
	fresh := e.client().mustRegister("fresh@example.com")
	if sub := fresh.do("GET", "/me", nil).json(t)["subscription"].(map[string]any)["trial"].(map[string]any); sub["bundle_limit"].(float64) != 5 {
		t.Fatalf("new trial %v", sub)
	}
	imp := pe.do("GET", "/admin/pricing/impact", nil).json(t)
	if imp["active_entitlements"].(float64) != 2 || !strings.Contains(imp["policy"].(string), "new checkouts") {
		t.Fatalf("impact %v", imp)
	}
	// rollback to the built-in plans
	if r := pe.do("POST", "/admin/pricing/versions/0/rollback", nil); r.Status != 201 {
		t.Fatalf("rollback %d", r.Status)
	}
	if p := plan(e.client().do("GET", "/plans", nil).json(t), "basic"); p["price_inr_month"] != "20.00" {
		t.Fatalf("after rollback %v", p)
	}
}

// ---------- operations ----------

func TestOpsCancelRetryPermissionsAndBlockers(t *testing.T) {
	rend := &ctlRenderer{}
	e := newEnvRend(t, rend)
	t.Cleanup(rend.release) // runs before the server closes
	if err := e.srv.SeedPlatform(); err != nil {
		t.Fatal(err)
	}
	c := e.client().mustRegister("ops@example.com")
	ds := c.sample()
	pa := e.login(adminEmail("platform_admin"), DemoPassword)
	sup := e.login(adminEmail("support_operator"), DemoPassword)

	// blocker details survive on the item
	rend.setBlocked(true)
	id := c.do("POST", "/bundles", map[string]any{"dataset_id": ds, "period_from": "2026-09", "period_to": "2026-09"}).json(t)["id"].(string)
	fin := c.waitBundle(id)
	if fin["status"] != "partial" {
		t.Fatalf("status %v", fin["status"])
	}
	var failedNs []float64
	for _, it := range fin["items"].([]any) {
		m := it.(map[string]any)
		if m["format_id"] != failFormat {
			continue
		}
		bl, _ := m["blockers"].([]any)
		if m["status"] != "failed" || len(bl) != 2 || bl[0].(map[string]any)["code"] != "VALUE_TOO_WIDE" || bl[0].(map[string]any)["field"] != "c02" ||
			!strings.Contains(bl[1].(map[string]any)["message"].(string), "Establishment name") {
			t.Fatalf("blockers on item %v", m)
		}
		failedNs = append(failedNs, m["n"].(float64))
	}
	ov := sup.do("GET", "/admin/operations", nil)
	if ov.Status != 200 {
		t.Fatalf("support operations view %d", ov.Status)
	}
	var fails []any
	for _, f := range ov.json(t)["failures"].([]any) {
		if m := f.(map[string]any); m["job_id"] == id {
			fails = append(fails, m)
			if m["error_code"] != "VALUE_TOO_WIDE" || len(m["blockers"].([]any)) != 2 {
				t.Fatalf("failure row %v", m)
			}
		}
	}
	if len(fails) != len(failedNs) {
		t.Fatalf("failures %d of %d", len(fails), len(failedNs))
	}
	// permissions: read-only operations, tenant admin and cms editor cannot act
	for who, cl := range map[string]*client{"support": sup, "tenant": c, "cms": e.login(adminEmail("cms_editor"), DemoPassword)} {
		if r := cl.do("POST", "/admin/operations/bundles/"+id+"/retry", map[string]any{}); r.Status != 403 {
			t.Fatalf("%s retry %d", who, r.Status)
		}
	}
	if r := c.do("GET", "/admin/operations", nil); r.Status != 403 {
		t.Fatalf("tenant operations view %d", r.Status)
	}
	// retry after the cause is fixed: same bundle, same item numbers
	rend.setBlocked(false)
	r := pa.do("POST", "/admin/operations/bundles/"+id+"/retry", map[string]any{})
	if r.Status != 202 || len(r.json(t)["retried_items"].([]any)) != len(failedNs) {
		t.Fatalf("retry %d %s", r.Status, r.Body)
	}
	fin = c.waitBundle(id)
	if fin["status"] != "done" || fin["failed"].(float64) != 0 || fin["zip_sha256"] == "" {
		t.Fatalf("after retry %v", fin["status"])
	}
	if r := pa.do("POST", "/admin/operations/bundles/"+id+"/retry", map[string]any{}); r.Status != 409 {
		t.Fatalf("retry with nothing failed %d", r.Status)
	}

	// cancel queued items while the renderer is held
	rend.hold()
	id2 := c.do("POST", "/bundles", map[string]any{"dataset_id": ds, "period_from": "2026-08", "period_to": "2026-09"}).json(t)["id"].(string)
	time.Sleep(50 * time.Millisecond)
	if r := sup.do("POST", "/admin/operations/bundles/"+id2+"/cancel", nil); r.Status != 403 {
		t.Fatalf("support cancel %d", r.Status)
	}
	r = pa.do("POST", "/admin/operations/bundles/"+id2+"/cancel", nil)
	if r.Status != 200 || r.json(t)["cancelled_items"].(float64) < 1 {
		t.Fatalf("cancel %d %s", r.Status, r.Body)
	}
	rend.release()
	fin = c.waitBundle2(id2)
	if fin["status"] != "partial" && fin["status"] != "cancelled" {
		t.Fatalf("cancelled bundle status %v", fin["status"])
	}
	// cancelled items can be retried
	r = pa.do("POST", "/admin/operations/bundles/"+id2+"/retry", map[string]any{})
	if r.Status != 202 {
		t.Fatalf("retry cancelled %d %s", r.Status, r.Body)
	}
	if fin = c.waitBundle(id2); fin["status"] != "done" {
		t.Fatalf("after retrying cancelled items %v", fin["status"])
	}
	// every action is in the platform org's audit log with the operator
	acts := 0
	for _, it := range auditItems(t, pa.do("GET", "/audit?route=/admin/operations&org_id="+platformOrgID(t, e), nil)) {
		if it["actor_email"] == adminEmail("platform_admin") && it["method"] == "POST" {
			acts++
		}
	}
	if acts < 4 {
		t.Fatalf("operations actions audited: %d", acts)
	}

	// intake pause
	if r := pa.do("POST", "/admin/operations/intake", map[string]any{"paused": true}); r.Status != 422 {
		t.Fatalf("pause without reason %d", r.Status)
	}
	pa.do("POST", "/admin/operations/intake", map[string]any{"paused": true, "reason": "Renderer maintenance"})
	if r := c.do("POST", "/bundles", map[string]any{"dataset_id": ds, "period_from": "2026-09", "period_to": "2026-09"}); r.Status != 503 || !strings.Contains(string(r.Body), "intake_paused") {
		t.Fatalf("paused intake %d %s", r.Status, r.Body)
	}
	pa.do("POST", "/admin/operations/intake", map[string]any{"paused": false})
	if r := c.do("POST", "/bundles", map[string]any{"dataset_id": ds, "period_from": "2026-09", "period_to": "2026-09"}); r.Status != 202 {
		t.Fatalf("resumed intake %d", r.Status)
	}
}

// waitBundle2 also accepts the cancelled terminal state.
func (c *client) waitBundle2(id string) map[string]any {
	c.e.t.Helper()
	deadline := time.Now().Add(15 * time.Second)
	for time.Now().Before(deadline) {
		m := c.do("GET", "/bundles/"+id, nil).json(c.e.t)
		if contains(opsTerminalBundle, m["status"].(string)) {
			return m
		}
		time.Sleep(10 * time.Millisecond)
	}
	c.e.t.Fatalf("bundle %s did not finish", id)
	return nil
}
