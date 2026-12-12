package platform

import "testing"

// A public sign-up can never make its author a system administrator or give
// any platform or Karma role, whatever the request body says.
func TestSignupCannotCreatePlatformAdmin(t *testing.T) {
	e := newEnv(t)
	for i, body := range []map[string]any{
		{"org_kind": "platform"},
		{"org_kind": "platform", "role": "platform_admin"},
		{"org_kind": "karma"},
		{"org_kind": "karma", "role": "karma_vertical_head"},
	} {
		c := e.client()
		req := map[string]any{"consent": true, "notice_version": PrivacyNoticeVersion, "name": "Synthetic Signup", "email": "signup-" + string(rune('a'+i)) + "@example.test", "password": "correct horse battery", "org_name": "Synthetic Signup Org"}
		for k, v := range body {
			req[k] = v
		}
		r := c.do("POST", "/auth/register", req)
		if r.Status != 400 {
			t.Fatalf("%v: sign-up answered %d %s", body, r.Status, r.Body)
		}
		if _, err := e.srv.repo.UserByEmail(req["email"].(string)); err == nil {
			t.Fatalf("%v: an account was created", body)
		}
	}
	// A role in the body of an allowed kind is ignored: the person is the
	// administrator of their own new org, nothing more.
	for _, kind := range []string{"company", "consultant", "contractor", "managed_service"} {
		c := e.client()
		r := c.do("POST", "/auth/register", map[string]any{"consent": true, "notice_version": PrivacyNoticeVersion, "name": "Synthetic Signup", "email": "own-" + kind + "@example.test", "password": "correct horse battery",
			"org_name": "Synthetic " + kind, "org_kind": kind, "role": "platform_admin"})
		if r.Status != 201 {
			t.Fatalf("%s sign-up %d %s", kind, r.Status, r.Body)
		}
		m := r.json(t)
		c.csrf = m["csrf"].(string)
		me := c.do("GET", "/me", nil).json(t)
		if me["role"] == "platform_admin" || !selfServiceRole(me["role"].(string)) {
			t.Fatalf("%s sign-up got role %v", kind, me["role"])
		}
		if me["org_kind"] == "platform" {
			t.Fatalf("%s sign-up landed in a platform org", kind)
		}
		caps := meCaps(t, c)
		for _, x := range []string{"audit.platform", "billing.manage_platform", "admin.dashboard"} {
			if caps[x] {
				t.Fatalf("%s sign-up holds %s", kind, x)
			}
		}
		if r := c.do("GET", "/admin/audit", nil); r.Status == 200 {
			t.Fatalf("%s sign-up reads the platform audit log", kind)
		}
	}
}
