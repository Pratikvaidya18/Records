// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

import (
	"net/http"
	"testing"
)

// The K watermark is on by default; only a system administrator
// (platform_admin) can turn it off for one client, and that client's new
// register packs then render without it while other clients keep it.
func TestWatermarkToggleSystemAdminOnly(t *testing.T) {
	e := platformEnv(t)
	tenant := e.client().mustRegister("tenant@example.com") // the client's own administrator
	other := e.client().mustRegister("other@example.com")
	path := "/admin/orgs/" + tenant.org + "/branding"

	// Tenant administrators (company_admin, organization.manage) and other
	// platform roles cannot read or change it.
	if r := tenant.do("PUT", path, map[string]any{"watermark_enabled": false}); r.Status != http.StatusForbidden {
		t.Fatalf("tenant admin PUT: %d %s", r.Status, r.Body)
	}
	if r := tenant.do("GET", "/admin/branding", nil); r.Status != http.StatusForbidden {
		t.Fatalf("tenant admin GET: %d %s", r.Status, r.Body)
	}
	for _, role := range []string{"privacy_admin", "support_operator", "billing_admin", "cms_editor", "pricing_editor"} {
		c := e.login(adminEmail(role), DemoPassword)
		if r := c.do("PUT", path, map[string]any{"watermark_enabled": false}); r.Status != http.StatusForbidden {
			t.Fatalf("%s PUT: %d %s", role, r.Status, r.Body)
		}
	}

	pa := e.login(adminEmail("platform_admin"), DemoPassword)
	if g := pa.do("GET", path, nil).json(t); g["watermark_enabled"] != true {
		t.Fatalf("default should be on: %v", g)
	}
	if r := pa.do("PUT", path, map[string]any{}); r.Status != http.StatusUnprocessableEntity {
		t.Fatalf("missing field: %d %s", r.Status, r.Body)
	}
	if r := pa.do("PUT", "/admin/orgs/"+platformOrgID(t, e)+"/branding", map[string]any{"watermark_enabled": false}); r.Status != http.StatusUnprocessableEntity {
		t.Fatalf("platform org: %d %s", r.Status, r.Body)
	}
	r := pa.do("PUT", path, map[string]any{"watermark_enabled": false})
	if r.Status != 200 {
		t.Fatalf("platform_admin PUT: %d %s", r.Status, r.Body)
	}
	if m := r.json(t); m["watermark_enabled"] != false || m["updated_by"] != adminEmail("platform_admin") {
		t.Fatalf("PUT result %v", m)
	}
	list := pa.do("GET", "/admin/branding", nil).json(t)
	seen := map[string]any{}
	for _, it := range list["orgs"].([]any) {
		m := it.(map[string]any)
		seen[m["org_id"].(string)] = m["watermark_enabled"]
	}
	if seen[tenant.org] != false || seen[other.org] != true {
		t.Fatalf("list %v", seen)
	}

	// Render: the tenant's packs have no watermark, the other client's do.
	for _, c := range []*client{tenant, other} {
		ds := c.sample()
		b := c.do("POST", "/bundles", map[string]any{"dataset_id": ds, "period_from": "2026-09", "period_to": "2026-09"})
		if b.Status != 202 {
			t.Fatalf("bundle %d %s", b.Status, b.Body)
		}
		c.waitBundle(b.json(t)["id"].(string))
	}
	on, off := 0, 0
	for _, rq := range e.rend.requests() {
		switch rq.Location.OrgID {
		case tenant.org:
			if rq.Watermark {
				t.Fatalf("tenant register rendered with watermark: %s", rq.Entry.ID)
			}
			off++
		case other.org:
			if !rq.Watermark {
				t.Fatalf("other client lost its watermark: %s", rq.Entry.ID)
			}
			on++
		}
	}
	if on == 0 || off == 0 {
		t.Fatalf("expected renders for both clients: on=%d off=%d", on, off)
	}

	// Turning it back on restores the default.
	if r := pa.do("PUT", path, map[string]any{"watermark_enabled": true}); r.Status != 200 || r.json(t)["watermark_enabled"] != true {
		t.Fatalf("re-enable: %d %s", r.Status, r.Body)
	}
	if !e.srv.watermarkFor(tenant.org) {
		t.Fatal("watermark not back on")
	}
}

// branding.manage belongs to the system administrator and, since Pratik's
// decision of 10 Dec 2026 (full administrator rights), to the Karma vertical
// head, whose capability set is the system administrator's. No other role
// holds it, and it is never conveyed by a support grant.
func TestBrandingCapOnlyPlatformAdmin(t *testing.T) {
	if len(roleTable) == 0 {
		t.Fatal("no roles")
	}
	for id, d := range roleTable {
		has := false
		for _, c := range d.Caps {
			has = has || c == "branding.manage"
		}
		if has != (id == "platform_admin" || id == "karma_vertical_head") {
			t.Errorf("role %s branding.manage=%v", id, has)
		}
	}
	for _, c := range grantNeverCaps {
		if c == "branding.manage" {
			return
		}
	}
	t.Error("a support grant could convey branding.manage")
}
