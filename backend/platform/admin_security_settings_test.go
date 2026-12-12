// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

import (
	"net/http"
	"strings"
	"testing"
)

func loginCookie(t *testing.T, c *client, email string) string {
	t.Helper()
	r := c.do("POST", "/auth/login", map[string]any{"email": email, "password": DemoPassword})
	if r.Status != 200 {
		t.Fatalf("login %s: %d %s", email, r.Status, r.Body)
	}
	return r.Header.Get("Set-Cookie")
}

// The session-cookie flags are a system-administrator setting. The
// environment (Config.SecureCookies) is the default until one is saved.
func TestAdminSecuritySettingsSecureCookies(t *testing.T) {
	e := platformEnv(t) // Config.SecureCookies = false
	tenant := e.client().mustRegister("sec-tenant@example.com")
	if r := tenant.do("GET", "/admin/security-settings", nil); r.Status != http.StatusForbidden {
		t.Fatalf("tenant GET %d", r.Status)
	}
	if r := tenant.do("PUT", "/admin/security-settings", map[string]any{"secure_cookies": true}); r.Status != http.StatusForbidden {
		t.Fatalf("tenant PUT %d", r.Status)
	}
	for _, role := range []string{"privacy_admin", "support_operator", "billing_admin", "cms_editor", "pricing_editor"} {
		c := e.login(adminEmail(role), DemoPassword)
		if r := c.do("PUT", "/admin/security-settings", map[string]any{"secure_cookies": false}); r.Status != http.StatusForbidden {
			t.Fatalf("%s PUT %d", role, r.Status)
		}
	}

	pa := e.login(adminEmail("platform_admin"), DemoPassword)
	g := pa.do("GET", "/admin/security-settings", nil).json(t)
	if g["secure_cookies"] != false || g["secure_cookies_source"] != "environment" || g["secure_cookies_env"] != false || g["same_site"] != "strict" || g["request_is_https"] != false {
		t.Fatalf("defaults %v", g)
	}
	if !strings.Contains(g["note"].(string), "HTTPS") {
		t.Fatalf("note lacks the HTTPS warning: %v", g["note"])
	}
	if sc := loginCookie(t, e.client(), adminEmail("platform_admin")); strings.Contains(sc, "Secure") || !strings.Contains(sc, "SameSite=Strict") {
		t.Fatalf("default cookie %q", sc)
	}

	// validation
	if r := pa.do("PUT", "/admin/security-settings", map[string]any{}); r.Status != http.StatusUnprocessableEntity {
		t.Fatalf("empty PUT %d %s", r.Status, r.Body)
	}
	if r := pa.do("PUT", "/admin/security-settings", map[string]any{"same_site": "none"}); r.Status != http.StatusUnprocessableEntity {
		t.Fatalf("same_site none %d %s", r.Status, r.Body)
	}
	// turning Secure on over plain HTTP would lock everyone out: refused
	r := pa.do("PUT", "/admin/security-settings", map[string]any{"secure_cookies": true})
	if r.Status != http.StatusUnprocessableEntity || !strings.Contains(string(r.Body), "secure_cookies_needs_https") {
		t.Fatalf("secure over http %d %s", r.Status, r.Body)
	}
	if sc := loginCookie(t, e.client(), adminEmail("platform_admin")); strings.Contains(sc, "Secure") {
		t.Fatalf("refused change still applied: %q", sc)
	}

	// over HTTPS (through the proxy) it is accepted and applies to the next sign-in
	h := map[string]string{"X-CSRF-Token": pa.csrf, "X-Forwarded-Proto": "https", "Content-Type": "application/json"}
	put := func(body string) resp {
		return pa.raw("PUT", "/admin/security-settings", strings.NewReader(body), "application/json", h)
	}
	r = put(`{"secure_cookies": true}`)
	if r.Status != 200 {
		t.Fatalf("secure over https %d %s", r.Status, r.Body)
	}
	if m := r.json(t); m["secure_cookies"] != true || m["secure_cookies_source"] != "setting" || m["updated_by"] != adminEmail("platform_admin") {
		t.Fatalf("after set %v", m)
	}
	if !e.srv.secureCookies() {
		t.Fatal("effective flag not on")
	}
	if sc := loginCookie(t, e.client(), adminEmail("platform_admin")); !strings.Contains(sc, "Secure") {
		t.Fatalf("cookie lacks Secure: %q", sc)
	}

	// same_site lax
	if r = put(`{"same_site": "Lax"}`); r.Status != 200 || r.json(t)["same_site"] != "lax" {
		t.Fatalf("lax %d %s", r.Status, r.Body)
	}
	if sc := loginCookie(t, e.client(), adminEmail("platform_admin")); !strings.Contains(sc, "SameSite=Lax") || !strings.Contains(sc, "Secure") {
		t.Fatalf("cookie %q", sc)
	}

	// the setting is stored and survives a reload of the cache
	e.srv.security = securityHolder{}
	if !e.srv.secureCookies() || e.srv.effectiveSameSite() != "lax" {
		t.Fatal("setting not read back from the store")
	}

	// reset: back to the environment default and strict
	r = put(`{"reset": true}`)
	if m := r.json(t); r.Status != 200 || m["secure_cookies"] != false || m["secure_cookies_source"] != "environment" || m["same_site"] != "strict" {
		t.Fatalf("reset %d %s", r.Status, r.Body)
	}
	if sc := loginCookie(t, e.client(), adminEmail("platform_admin")); strings.Contains(sc, "Secure") || !strings.Contains(sc, "SameSite=Strict") {
		t.Fatalf("cookie after reset %q", sc)
	}
	// turning it off needs no HTTPS (a way out when HTTPS is broken)
	put(`{"secure_cookies": true}`)
	if r := pa.do("PUT", "/admin/security-settings", map[string]any{"secure_cookies": false}); r.Status != 200 || r.json(t)["secure_cookies"] != false {
		t.Fatalf("turn off over http %d %s", r.Status, r.Body)
	}
}

// With RECORDS_SECURE_COOKIES=true the environment default is on and shown.
func TestAdminSecuritySettingsEnvDefault(t *testing.T) {
	e := platformEnv(t)
	e.srv.cfg.SecureCookies = true
	pa := e.login(adminEmail("platform_admin"), DemoPassword)
	g := pa.do("GET", "/admin/security-settings", nil).json(t)
	if g["secure_cookies"] != true || g["secure_cookies_source"] != "environment" || g["secure_cookies_env"] != true {
		t.Fatalf("env default %v", g)
	}
}

func TestSecurityManageCapOnlyPlatformAdmin(t *testing.T) {
	for id, d := range roleTable {
		has := contains(d.Caps, "security.manage")
		if has != (id == "platform_admin" || id == "karma_vertical_head") {
			t.Errorf("role %s security.manage=%v", id, has)
		}
	}
	if !contains(grantNeverCaps, "security.manage") {
		t.Error("a support grant could convey security.manage")
	}
}

// G-02: the Karma desk's system administrator (Pratik) and vertical head
// (Divya) sign in under org_karma_desk, not the platform organisation. They
// hold security.manage and must reach the settings; every other desk seat, a
// client user and a support operator must not.
func TestAdminSecuritySettingsKarmaDeskSeats(t *testing.T) {
	e := seeded(t)
	if err := e.srv.EnsureKarmaDesk(); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		email string
		want  int
	}{
		{"pratik@karmamgmt.com", 200},
		{"divya@karmamgmt.com", 200},
		{"abhishek@karmamgmt.com", 403},
		{"tejaswi@karmamgmt.com", 403},
		{"sales@karmamgmt.com", 403},
		{"admin.demo@records.example", 403},
	} {
		pw := testDeskPassword
		if tc.email == "admin.demo@records.example" {
			pw = DemoPassword
		}
		c := e.login(tc.email, pw)
		if r := c.do("GET", "/admin/security-settings", nil); r.Status != tc.want {
			t.Errorf("%s GET = %d, want %d: %.160s", tc.email, r.Status, tc.want, r.Body)
		}
		if tc.want == 403 {
			if r := c.do("PUT", "/admin/security-settings", map[string]any{"secure_cookies": false}); r.Status != http.StatusForbidden {
				t.Errorf("%s PUT = %d, want 403", tc.email, r.Status)
			}
		}
	}
	// a desk administrator can change the setting (SameSite lax needs no HTTPS)
	c := e.login("pratik@karmamgmt.com", testDeskPassword)
	if r := c.do("PUT", "/admin/security-settings", map[string]any{"same_site": "lax"}); r.Status != 200 || r.json(t)["updated_by"] != "pratik@karmamgmt.com" {
		t.Fatalf("desk admin PUT %d %s", r.Status, r.Body)
	}
	// the lock also refuses a support grant on its own, whatever the route table says
	if securityManageOnly(&authCtx{Grant: &SupportGrant{}, caps: map[string]bool{"security.manage": true}}) == nil {
		t.Error("a support grant passed the security.manage lock")
	}
	if securityManageOnly(&authCtx{caps: map[string]bool{}}) == nil {
		t.Error("a caller without security.manage passed the lock")
	}
}
