package platform

import (
	"net/http"
	"strings"
	"testing"
)

func TestVerticalHeadCanRunManyClients(t *testing.T) {
	d, ok := effectiveRole(User{Role: "karma_vertical_head"}, "karma")
	if !ok {
		t.Fatal("role missing")
	}
	if d.Workspace != "consultant" || !contains(d.OrgKinds, "consultant") || !contains(d.OrgKinds, "karma") || !d.Admin {
		t.Fatalf("desk %s kinds %v", d.Workspace, d.OrgKinds)
	}
	for _, c := range []string{"workspace.read", "run.read", "output.create", "validation.run", "location.manage", "client.read", "client.manage", "layout.write", "advisory.read"} {
		if !contains(d.Caps, c) {
			t.Errorf("missing %s", c)
		}
	}
	op, ok := effectiveRole(User{Role: "karma_operator"}, "karma")
	if !ok || contains(op.Caps, "client.manage") || contains(op.Caps, "output.create") || contains(op.Caps, "advisory.read") {
		t.Fatal("operator must not gain the client desk or advisory.read")
	}
	mgr, ok := effectiveRole(User{Role: "karma_manager"}, "karma")
	if !ok || contains(mgr.Caps, "advisory.read") {
		t.Fatal("karma manager must not gain advisory.read")
	}
	admin, ok := effectiveRole(User{Role: "company_admin"}, "company")
	if !ok || !contains(admin.Caps, "advisory.read") {
		t.Fatal("company administrator still reads the advisory")
	}
	var run10 uamRow
	for _, row := range uamRows {
		if row.ID == "RUN10" {
			run10 = row
		}
	}
	if len(run10.Caps) != 1 || run10.Caps[0] != "advisory.read" {
		t.Fatalf("advisory catalogue caps %v", run10.Caps)
	}
	if !ticksFromRole("karma_vertical_head")["RUN10"]["view"] {
		t.Fatal("vertical head template does not tick the advisory report")
	}
	if ticksFromRole("karma_operator")["RUN10"]["view"] {
		t.Fatal("operator template ticks the advisory report")
	}
}

func TestVerticalHeadAdvisoryRouteKeepsPremiumGate(t *testing.T) {
	e := seeded(t)
	if err := e.srv.EnsureKarmaDesk(false); err != nil {
		t.Fatal(err)
	}
	for _, rt := range e.srv.router.routes {
		path := "/" + strings.Join(rt.segs, "/")
		if rt.method == http.MethodGet && (path == "/advisory" || path == "/advisory/report.pdf") && rt.cap != "advisory.read" {
			t.Fatalf("%s capability %q", path, rt.cap)
		}
	}
	divya := e.login("divya@karmamgmt.com", ShowcasePassword)
	// The capability is granted, so the handler runs. A dataset the desk
	// cannot see stays not found or out of scope. The premium-tier gate in
	// buildAdvisory is unchanged.
	for _, path := range []string{"/advisory?period=2026-09&dataset_id=ds_other", "/advisory/report.pdf?period=2026-09&dataset_id=ds_other"} {
		r := divya.do("GET", path, nil)
		body := string(r.Body)
		if r.Status == http.StatusForbidden && strings.Contains(body, `"code":"forbidden"`) {
			t.Fatalf("%s denied the capability: %s", path, body)
		}
		if r.Status != http.StatusNotFound && !strings.Contains(body, `"code":"out_of_scope"`) {
			t.Fatalf("%s = %d, want not-found or the existing scope check: %s", path, r.Status, body)
		}
	}
}
