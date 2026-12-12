package platform

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"interim-registers/compliance"
)

// login signs a fresh client in.
func (e *testEnv) login(email, password string) *client {
	e.t.Helper()
	c := e.client()
	r := c.do("POST", "/auth/login", map[string]any{"email": email, "password": password})
	if r.Status != 200 {
		e.t.Fatalf("login %s: %d %s", email, r.Status, r.Body)
	}
	m := r.json(e.t)
	c.csrf = m["csrf"].(string)
	c.org = m["org"].(map[string]any)["id"].(string)
	return c
}

func seeded(t *testing.T) *testEnv {
	t.Helper()
	e := newEnv(t)
	if err := e.srv.SeedDemo(); err != nil {
		t.Fatal(err)
	}
	if err := e.srv.SeedDemo(); err != nil { // idempotent
		t.Fatal(err)
	}
	return e
}

func personaEmail(role string) string {
	for _, p := range DemoPersonas {
		if p.Role == role {
			return p.Email
		}
	}
	panic(role)
}

// Every signed-in route except /me and logout names a capability, and every
// mutating one names a capability that read-only roles lack.
func TestEveryRouteDeclaresCapability(t *testing.T) {
	e := newEnv(t)
	read := map[string]bool{}
	for _, c := range readCaps {
		read[c] = true
	}
	known := map[string]bool{}
	for _, d := range roleTable {
		for _, c := range d.Caps {
			known[c] = true
		}
	}
	for _, rt := range e.srv.router.routes {
		path := "/" + strings.Join(rt.segs, "/")
		if !rt.auth || path == "/me" {
			continue
		}
		if rt.cap == "" || !known[rt.cap] {
			t.Errorf("%s %s: capability %q missing or unknown", rt.method, path, rt.cap)
		}
		// These return a calculation, a preview, or a workbook. They do not
		// write the organisation's registers, datasets, or settings.
		if isMutating(rt.method) && read[rt.cap] && !computationRoute(path) && !ownAccountRoute(path) && !accessMatrixRoute(path) && !dpdpRightsRoute(path) {
			t.Errorf("%s %s mutates but needs only read capability %q", rt.method, path, rt.cap)
		}
	}
}

// computationRoute is a POST that calculates or downloads a file and does
// not store anything. Applicability, a bundle preview, a tailored template,
// and a template check are in this set. MySpace is the caller's own history.
func computationRoute(path string) bool {
	switch path {
	case "/applicability", "/quick-bundles/preview", "/bundle-presets/{id}/preview",
		"/templates/requirements", "/templates/input.xlsx", "/templates/check",
		"/output-feedback":
		// output-feedback stores a note about a finished register. It does not
		// change the register, the dataset, or a setting.
		return true
	}
	return strings.HasPrefix(path, "/myspace/")
}

// ownAccountRoute changes only the caller's own sign-in: an authenticator
// code (160e749) or their own password (ecf6a52). Any signed-in user may.
func ownAccountRoute(path string) bool {
	switch path {
	case "/me/mfa/setup", "/me/mfa/confirm", "/me/mfa/disable", "/auth/change-password", "/auth/sessions/revoke-all":
		return true
	}
	return false
}

// accessMatrixRoute is an access-matrix route. The router lets any signed-in
// user in (workspace.read) and the handler decides with mayManageAccess:
// access.manage, or the platform_admin or karma_vertical_head role, so the
// vertical head can open the matrix without access.manage (957c6f9, ebae03c).
func accessMatrixRoute(path string) bool {
	switch path {
	case "/uam/catalogue", "/members/{id}/grants", "/uam/roles":
		return true
	}
	return false
}

// dpdpRightsRoute is a DPDP data subject request route (dpdp.go). The router
// lets any signed-in user in (workspace.read) and dpdpRightsOnly decides:
// security.manage or privacy.manage, never under a grant or a location scope.
func dpdpRightsRoute(path string) bool {
	return path == "/admin/dpdp/export" || path == "/admin/dpdp/erase"
}

// routeAllowed is whether a role may call rt: its capability, or for an
// access-matrix route the mayManageAccess rule.
func routeAllowed(role string, has map[string]bool, rt route) bool {
	if dpdpRightsRoute("/" + strings.Join(rt.segs, "/")) {
		return has["security.manage"] || has["privacy.manage"]
	}
	if accessMatrixRoute("/" + strings.Join(rt.segs, "/")) {
		return has["access.manage"] || role == "platform_admin" || role == "karma_vertical_head"
	}
	return has[rt.cap]
}

// TestRoleRouteMatrix calls every capability route as every seeded persona:
// a role without the capability gets 403 forbidden, a role with it never does.
func TestRoleRouteMatrix(t *testing.T) {
	e := seeded(t)
	for _, p := range DemoPersonas {
		c := e.login(p.Email, DemoPassword)
		role := roleTable[p.Role]
		has := map[string]bool{}
		for _, x := range role.Caps {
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
			allowed := routeAllowed(p.Role, has, rt)
			if allowed && forbidden {
				t.Errorf("%s: %s %s forbidden although role has %s", p.Role, rt.method, path, rt.cap)
			}
			if !allowed && !forbidden {
				t.Errorf("%s: %s %s returned %d %s, want 403 forbidden (%s)", p.Role, rt.method, path, r.Status, r.Body, rt.cap)
			}
		}
	}
}

func TestMeRoleFieldsAndMigrationDefault(t *testing.T) {
	e := seeded(t)
	m := e.login(personaEmail("reviewer"), DemoPassword).do("GET", "/me", nil).json(t)
	if m["role"] != "reviewer" || m["workspace"] != "review" || m["org_kind"] != "company" || m["role_label"] != "Independent reviewer" {
		t.Fatalf("me %v", m)
	}
	caps := m["capabilities"].([]any)
	if len(caps) == 0 || caps[0].(string) > caps[len(caps)-1].(string) {
		t.Fatalf("capabilities not a sorted list: %v", caps)
	}
	for _, c := range caps {
		if c == "output.create" || c == "access.manage" {
			t.Fatalf("reviewer has %s", c)
		}
	}
	// A user stored before roles existed is the org's administrator.
	c := e.client().mustRegister("legacy@example.com")
	u, _ := e.srv.repo.UserByEmail("legacy@example.com")
	u.Role = ""
	if err := e.srv.repo.PutUser(u); err != nil {
		t.Fatal(err)
	}
	if m := c.do("GET", "/me", nil).json(t); m["role"] != "company_admin" || m["workspace"] != "company" {
		t.Fatalf("legacy user %v", m)
	}
	// An unknown stored role gets nothing.
	u.Role = "not_a_role"
	_ = e.srv.repo.PutUser(u)
	if r := c.do("GET", "/locations", nil); r.Status != 403 {
		t.Fatalf("unknown role read: %d", r.Status)
	}
	// Consultant registration → consultant administrator.
	k := e.client()
	r := k.do("POST", "/auth/register", map[string]any{"consent": true, "notice_version": PrivacyNoticeVersion, "name": "K", "email": "k@example.com", "password": "correct horse battery", "org_name": "Consult Co", "org_kind": "consultant"})
	if r.Status != 201 {
		t.Fatalf("register consultant %d %s", r.Status, r.Body)
	}
	k.csrf = r.json(t)["csrf"].(string)
	if m := k.do("GET", "/me", nil).json(t); m["role"] != "consultant_admin" || m["workspace"] != "consultant" {
		t.Fatalf("consultant me %v", m)
	}
	roles := k.do("GET", "/roles", nil).json(t)["roles"].([]any)
	var ids []string
	for _, x := range roles {
		ids = append(ids, x.(map[string]any)["id"].(string))
	}
	if strings.Join(ids, ",") != "consultant_admin,consultant_preparer,reviewer,client_approver,auditor" {
		t.Fatalf("consultant roles %v", ids)
	}
}

func TestMembersCRUDAndLastAdmin(t *testing.T) {
	e := newEnv(t)
	a := e.client().mustRegister("owner@example.com")
	if items := a.do("GET", "/members", nil).json(t)["items"].([]any); len(items) != 1 || items[0].(map[string]any)["role"] != "company_admin" {
		t.Fatalf("members %v", items)
	}
	me := a.do("GET", "/me", nil).json(t)["user"].(map[string]any)["id"].(string)
	add := func(email, role string, locs []string) resp {
		return a.do("POST", "/members", map[string]any{"email": email, "name": "Member " + role, "role": role, "location_ids": locs, "initial_password": "initial password 1"})
	}
	r := add("prep@example.com", "preparer", nil)
	if r.Status != 201 || strings.Contains(string(r.Body), "password") {
		t.Fatalf("add preparer %d %s", r.Status, r.Body)
	}
	prepID := r.json(t)["id"].(string)
	for name, bad := range map[string]resp{
		"duplicate email":    add("prep@example.com", "preparer", nil),
		"unknown role":       add("x1@example.com", "platform_admin", nil),
		"consultant role":    add("x2@example.com", "consultant_preparer", nil),
		"location w/o locs":  add("x3@example.com", "location_user", nil),
		"locs for non-local": add("x4@example.com", "preparer", []string{"loc_x"}),
		"foreign location":   add("x5@example.com", "location_user", []string{"loc_doesnotexist"}),
	} {
		if bad.Status != 400 && bad.Status != 409 {
			t.Errorf("%s: %d %s", name, bad.Status, bad.Body)
		}
	}
	// The only administrator cannot demote or remove themself.
	if r := a.do("PATCH", "/members/"+me, map[string]any{"role": "preparer"}); r.Status != 409 || !strings.Contains(string(r.Body), "last_admin") {
		t.Fatalf("demote last admin %d %s", r.Status, r.Body)
	}
	if r := a.do("DELETE", "/members/"+me, nil); r.Status != 409 {
		t.Fatalf("delete self %d", r.Status)
	}
	// Promote the preparer; now the owner may step down.
	if r := a.do("PATCH", "/members/"+prepID, map[string]any{"role": "company_admin"}); r.Status != 200 {
		t.Fatalf("promote %d %s", r.Status, r.Body)
	}
	if r := a.do("PATCH", "/members/"+me, map[string]any{"role": "preparer"}); r.Status != 200 {
		t.Fatalf("step down %d %s", r.Status, r.Body)
	}
	// The change applies to the current session at once.
	if r := a.do("POST", "/members", map[string]any{}); r.Status != 403 {
		t.Fatalf("demoted admin still manages access: %d", r.Status)
	}
	p := e.login("prep@example.com", "initial password 1")
	if r := p.do("DELETE", "/members/"+prepID, nil); r.Status != 409 {
		t.Fatalf("new admin removes self: %d", r.Status)
	}
	if r := p.do("DELETE", "/members/"+me, nil); r.Status != 204 {
		t.Fatalf("remove member %d %s", r.Status, r.Body)
	}
	if r := a.do("GET", "/me", nil); r.Status != 401 {
		t.Fatalf("removed member's session still valid: %d", r.Status)
	}
	// Another org cannot see or change these members.
	o := e.client().mustRegister("other@example.com")
	if r := o.do("PATCH", "/members/"+prepID, map[string]any{"role": "auditor"}); r.Status != 404 {
		t.Fatalf("cross-org patch %d", r.Status)
	}
	if r := o.do("DELETE", "/members/"+prepID, nil); r.Status != 404 {
		t.Fatalf("cross-org delete %d", r.Status)
	}
	if items := o.do("GET", "/members", nil).json(t)["items"].([]any); len(items) != 1 {
		t.Fatalf("cross-org member list %v", items)
	}
}

func TestLocationUserIsolation(t *testing.T) {
	e := seeded(t)
	admin := e.login(personaEmail("company_admin"), DemoPassword)
	lu := e.login(personaEmail("location_user"), DemoPassword)
	all := admin.do("GET", "/locations", nil).json(t)["locations"].([]any)
	var blr, pune string
	for _, l := range all {
		m := l.(map[string]any)
		switch m["name"] {
		case "Bengaluru HQ office":
			blr = m["id"].(string)
		case "Pune plant":
			pune = m["id"].(string)
		}
	}
	mine := lu.do("GET", "/locations", nil).json(t)["locations"].([]any)
	if len(mine) != 1 || mine[0].(map[string]any)["id"] != blr {
		t.Fatalf("location user sees %v", mine)
	}
	if r := lu.do("GET", "/locations/"+pune, nil); r.Status != 404 {
		t.Fatalf("other location %d", r.Status)
	}
	dss := lu.do("GET", "/datasets", nil).json(t)["datasets"].([]any)
	if len(dss) != 1 {
		t.Fatalf("datasets %v", dss)
	}
	ds := dss[0].(map[string]any)
	if ids := ds["location_ids"].([]any); len(ids) != 1 || ids[0] != blr {
		t.Fatalf("dataset summary not scoped: %v", ids)
	}
	full := lu.do("GET", "/datasets/"+ds["id"].(string), nil).json(t)
	for _, m := range full["months"].([]any) {
		if m.(map[string]any)["location_id"] != blr {
			t.Fatalf("month outside scope: %v", m)
		}
	}
	dsID := ds["id"].(string)
	if r := lu.do("POST", "/validations", map[string]any{"dataset_id": dsID, "location_ids": []string{pune}}); r.Status != 403 || !strings.Contains(string(r.Body), "out_of_scope") {
		t.Fatalf("validate other location %d %s", r.Status, r.Body)
	}
	if r := lu.do("POST", "/validations", map[string]any{"dataset_id": dsID}); r.Status != 200 {
		t.Fatalf("validate own scope %d %s", r.Status, r.Body)
	}
	if r := lu.do("POST", "/datasets/sample", map[string]any{"template": "demo"}); r.Status != 403 {
		t.Fatalf("location user seeded org-wide demo: %d", r.Status)
	}
	if r := lu.do("POST", "/bundles", map[string]any{"dataset_id": dsID, "period_from": "2026-08", "period_to": "2026-08", "location_ids": []string{pune}}); r.Status != 403 {
		t.Fatalf("bundle for other location %d", r.Status)
	}
	r := lu.do("POST", "/bundles", map[string]any{"dataset_id": dsID, "period_from": "2026-08", "period_to": "2026-08"})
	if r.Status != 202 {
		t.Fatalf("own bundle %d %s", r.Status, r.Body)
	}
	done := lu.waitBundle(r.json(t)["id"].(string))
	if req := done["request"].(map[string]any)["location_ids"].([]any); len(req) != 1 || req[0] != blr {
		t.Fatalf("bundle request not pinned to scope: %v", req)
	}
	for _, it := range done["items"].([]any) {
		if it.(map[string]any)["location_id"] != blr {
			t.Fatalf("item outside scope %v", it)
		}
	}
	// An org-wide bundle by the administrator is invisible to the location user.
	r = admin.do("POST", "/bundles", map[string]any{"dataset_id": dsID, "period_from": "2026-08", "period_to": "2026-08"})
	if r.Status != 202 {
		t.Fatalf("admin bundle %d %s", r.Status, r.Body)
	}
	wide := r.json(t)["id"].(string)
	admin.waitBundle(wide)
	for _, path := range []string{"/bundles/" + wide, "/bundles/" + wide + "/download.zip", "/bundles/" + wide + "/advisory.pdf", "/bundles/" + wide + "/items/1.pdf"} {
		if r := lu.do("GET", path, nil); r.Status != 404 {
			t.Fatalf("%s: %d", path, r.Status)
		}
	}
	for _, b := range lu.do("GET", "/bundles", nil).json(t)["bundles"].([]any) {
		if b.(map[string]any)["id"] == wide {
			t.Fatal("org-wide bundle listed for the location user")
		}
	}
	if n := len(admin.do("GET", "/bundles", nil).json(t)["bundles"].([]any)); n != 2 {
		t.Fatalf("admin sees %d bundles", n)
	}
}

func TestAuditorReadOnly(t *testing.T) {
	e := seeded(t)
	admin := e.login(personaEmail("company_admin"), DemoPassword)
	admin.openDownloads() // item 3: this test is not about the approval gate (default on since 11 Dec 2026)
	aud := e.login(personaEmail("auditor"), DemoPassword)
	dsID := admin.do("GET", "/datasets", nil).json(t)["datasets"].([]any)[0].(map[string]any)["id"].(string)
	for _, call := range []struct {
		method, path string
		body         any
	}{
		{"POST", "/bundles", map[string]any{"dataset_id": dsID, "period_from": "2026-08", "period_to": "2026-08"}},
		{"POST", "/validations", map[string]any{"dataset_id": dsID}},
		{"POST", "/datasets/sample", map[string]any{"template": "demo"}},
		{"POST", "/locations", map[string]any{"name": "X", "state": "Karnataka", "city": "Mysuru", "establishment_types": []string{"shop"}}},
		{"POST", "/checkout", map[string]any{"plan_id": "basic", "months": 1}},
		{"POST", "/members", map[string]any{"email": "z@example.com"}},
		{"POST", "/returns/ret_x/status", map[string]any{"status": "filed"}},
	} {
		if r := aud.do(call.method, call.path, call.body); r.Status != 403 {
			t.Errorf("auditor %s %s: %d %s", call.method, call.path, r.Status, r.Body)
		}
	}
	r := admin.do("POST", "/bundles", map[string]any{"dataset_id": dsID, "period_from": "2026-08", "period_to": "2026-08"})
	if r.Status != 202 {
		t.Fatalf("bundle %d %s", r.Status, r.Body)
	}
	id := r.json(t)["id"].(string)
	admin.waitBundle(id)
	if r := aud.do("GET", "/bundles/"+id, nil); r.Status != 200 {
		t.Fatalf("auditor read bundle %d", r.Status)
	}
	// Spending the trial allowance is a billing change: not for an auditor.
	if r := aud.do("GET", "/bundles/"+id+"/download.zip", nil); r.Status != 403 {
		t.Fatalf("auditor charged a download: %d %s", r.Status, r.Body)
	}
	sub, _ := e.srv.repo.Subscription(admin.org)
	if sub.BundlesUsed != 0 {
		t.Fatalf("trial used by auditor: %d", sub.BundlesUsed)
	}
	if r := admin.do("GET", "/bundles/"+id+"/download.zip", nil); r.Status != 200 {
		t.Fatalf("admin download %d", r.Status)
	}
	if r := aud.do("GET", "/bundles/"+id+"/download.zip", nil); r.Status != 200 {
		t.Fatalf("auditor download of charged bundle %d", r.Status)
	}
}

func TestLocationUserReturnsScoped(t *testing.T) {
	clock := &testClock{t: time.Date(2026, 3, 16, 9, 0, 0, 0, time.UTC)}
	srv, err := NewServer(Config{DataDir: t.TempDir(), Clock: clock.Now, TestModePayments: true}, newFakeLib(), &fakeRenderer{}, compliance.MustNew())
	if err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	mux.Handle("/api/v2/", srv.Handler())
	hs := httptest.NewServer(mux)
	defer func() { hs.Close(); srv.Close() }()
	e := &testEnv{t: t, srv: srv, http: hs, clock: clock}
	if err := srv.SeedDemo(); err != nil {
		t.Fatal(err)
	}
	admin := e.login(personaEmail("company_admin"), DemoPassword)
	lu := e.login(personaEmail("location_user"), DemoPassword)
	locs := map[string]bool{}
	for _, it := range admin.do("GET", "/returns?from=2026-02&to=2026-02", nil).json(t)["items"].([]any) {
		locs[it.(map[string]any)["location_id"].(string)] = true
	}
	if len(locs) < 2 {
		t.Fatalf("admin calendar covers %d locations", len(locs))
	}
	m := lu.do("GET", "/returns?from=2026-02&to=2026-02", nil).json(t)
	var other string
	for _, it := range admin.do("GET", "/returns?from=2026-02&to=2026-02", nil).json(t)["items"].([]any) {
		x := it.(map[string]any)
		if x["location_name"] != "Bengaluru HQ office" {
			other = x["id"].(string)
		}
	}
	for _, it := range m["items"].([]any) {
		if it.(map[string]any)["location_name"] != "Bengaluru HQ office" {
			t.Fatalf("location user sees %v", it)
		}
	}
	for _, it := range m["unsupported"].([]any) {
		if it.(map[string]any)["location_name"] != "Bengaluru HQ office" {
			t.Fatalf("location user sees unsupported %v", it)
		}
	}
	if r := lu.do("POST", "/returns/"+other+"/status", map[string]any{"status": "filed"}); r.Status != 404 {
		t.Fatalf("status on another location's return: %d", r.Status)
	}
}
