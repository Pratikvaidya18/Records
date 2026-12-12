// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

import (
	"net/http"
	"strings"
	"testing"
	"time"
)

// auditEvents returns the named audit events of an org, in order.
func auditEvents(t *testing.T, e *testEnv, orgID string) []AuditEntry {
	t.Helper()
	var out []AuditEntry
	l := e.srv.auditLog()
	for _, m := range l.months(orgID) {
		list, err := l.read(orgID, m)
		if err != nil {
			t.Fatal(err)
		}
		for _, x := range list {
			if x.Action != "" {
				out = append(out, x)
			}
		}
	}
	return out
}

func hasAudit(list []AuditEntry, action string) *AuditEntry {
	for i := range list {
		if list[i].Action == action {
			return &list[i]
		}
	}
	return nil
}

func loginAs(t *testing.T, e *testEnv, email, pw, ua string) *client {
	t.Helper()
	c := e.client()
	r := c.raw("POST", "/auth/login", strings.NewReader(`{"email":"`+email+`","password":"`+pw+`"}`), "application/json", map[string]string{"User-Agent": ua})
	if r.Status != 200 {
		t.Fatalf("login %s: %d %s", email, r.Status, r.Body)
	}
	c.csrf = r.json(t)["csrf"].(string)
	return c
}

func TestSessionsListAndRevokeOthers(t *testing.T) {
	e := newEnv(t)
	a := e.client().mustRegister("sess-owner@example.com")
	b := loginAs(t, e, "sess-owner@example.com", "correct horse battery", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 Chrome/120.0 Safari/537.36")
	r := a.do("GET", "/auth/sessions", nil)
	if r.Status != 200 {
		t.Fatalf("list %d %s", r.Status, r.Body)
	}
	body := string(r.Body)
	for _, bad := range []string{"hash", "csrf", a.csrf, b.csrf} {
		if strings.Contains(body, bad) {
			t.Fatalf("session list leaks %q: %s", bad, body)
		}
	}
	list := r.json(t)["sessions"].([]any)
	if len(list) != 2 {
		t.Fatalf("want 2 sessions, got %d: %s", len(list), body)
	}
	current, other := 0, map[string]any{}
	for _, x := range list {
		m := x.(map[string]any)
		if !strings.HasPrefix(m["id"].(string), "ses_") {
			t.Fatalf("id %v", m["id"])
		}
		if m["current"] == true {
			current++
		} else {
			other = m
		}
	}
	if current != 1 || other["device"] != "Chrome on Windows" || other["ip_prefix"] != "127.0.0.x" {
		t.Fatalf("current=%d other=%v", current, other)
	}

	// revoke the other session: b is signed out, a stays signed in
	r = a.do("POST", "/auth/sessions/revoke-all", map[string]any{})
	if r.Status != 200 || r.json(t)["revoked"] != float64(1) {
		t.Fatalf("revoke-all %d %s", r.Status, r.Body)
	}
	if r := b.do("GET", "/me", nil); r.Status != http.StatusUnauthorized {
		t.Fatalf("revoked session still works: %d", r.Status)
	}
	if r := a.do("GET", "/me", nil); r.Status != 200 {
		t.Fatalf("current session lost: %d", r.Status)
	}
	orgID := a.org
	if ev := hasAudit(auditEvents(t, e, orgID), "auth.sessions_revoked"); ev == nil || !strings.Contains(ev.Detail, "1 other") {
		t.Fatalf("no audit event: %+v", auditEvents(t, e, orgID))
	}
	// include_current signs this one out too and clears the cookie
	r = a.do("POST", "/auth/sessions/revoke-all", map[string]any{"include_current": true})
	if r.Status != 200 || r.json(t)["signed_out"] != true || !strings.Contains(r.Header.Get("Set-Cookie"), "Max-Age=0") {
		t.Fatalf("revoke incl. current %d %s %q", r.Status, r.Body, r.Header.Get("Set-Cookie"))
	}
	if r := a.do("GET", "/me", nil); r.Status != http.StatusUnauthorized {
		t.Fatalf("current session survived: %d", r.Status)
	}
	// unauthenticated
	if r := e.client().do("GET", "/auth/sessions", nil); r.Status != http.StatusUnauthorized {
		t.Fatalf("anonymous list %d", r.Status)
	}
}

func TestAdminRevokeUserSessions(t *testing.T) {
	e := platformEnv(t)
	tenant := e.client()
	rr := tenant.register("revoke-me@example.com")
	uid := rr.json(t)["user"].(map[string]any)["id"].(string)
	second := loginAs(t, e, "revoke-me@example.com", "correct horse battery", "curl/8.0")

	// neither the tenant nor a platform role without security.manage may do it
	if r := tenant.do("POST", "/admin/users/"+uid+"/revoke-sessions", nil); r.Status != http.StatusForbidden {
		t.Fatalf("tenant %d", r.Status)
	}
	pv := e.login(adminEmail("privacy_admin"), DemoPassword)
	if r := pv.do("POST", "/admin/users/"+uid+"/revoke-sessions", nil); r.Status != http.StatusForbidden {
		t.Fatalf("privacy_admin %d", r.Status)
	}
	pa := e.login(adminEmail("platform_admin"), DemoPassword)
	if r := pa.do("POST", "/admin/users/usr_nope/revoke-sessions", nil); r.Status != http.StatusNotFound {
		t.Fatalf("unknown user %d", r.Status)
	}
	r := pa.do("POST", "/admin/users/"+uid+"/revoke-sessions", nil)
	if r.Status != 200 || r.json(t)["revoked"] != float64(2) {
		t.Fatalf("admin revoke %d %s", r.Status, r.Body)
	}
	for _, c := range []*client{tenant, second} {
		if r := c.do("GET", "/me", nil); r.Status != http.StatusUnauthorized {
			t.Fatalf("tenant session survived: %d", r.Status)
		}
	}
	if ev := hasAudit(auditEvents(t, e, tenant.org), "auth.sessions_revoked_by_admin"); ev == nil || ev.ActorEmail != adminEmail("platform_admin") {
		t.Fatalf("audit %+v", auditEvents(t, e, tenant.org))
	}
	// an administrator revoking their own sessions keeps the current one
	if r := pa.do("POST", "/admin/users/"+pa.userID(t)+"/revoke-sessions", nil); r.Status != 200 {
		t.Fatalf("self revoke %d", r.Status)
	}
	if r := pa.do("GET", "/me", nil); r.Status != 200 {
		t.Fatalf("admin lost own session: %d", r.Status)
	}
}

func (c *client) userID(t *testing.T) string {
	t.Helper()
	return c.do("GET", "/me", nil).json(t)["user"].(map[string]any)["id"].(string)
}

func TestLoginSlidingWindowRateLimit(t *testing.T) {
	e := newEnv(t)
	e.srv.cfg.LoginRateMax, e.srv.cfg.LoginRateWindow = 3, time.Minute
	e.client().mustRegister("rate@example.com")
	bad := func() resp {
		return e.client().do("POST", "/auth/login", map[string]any{"email": "rate@example.com", "password": "wrong password!"})
	}
	// mustRegister signs in through /auth/register, which is not counted
	for i := 0; i < 3; i++ {
		if r := bad(); r.Status != http.StatusUnauthorized {
			t.Fatalf("attempt %d: %d", i+1, r.Status)
		}
	}
	r := bad()
	if r.Status != http.StatusTooManyRequests || r.Header.Get("Retry-After") == "" || !strings.Contains(string(r.Body), "rate_limited") {
		t.Fatalf("4th attempt %d %q %s", r.Status, r.Header.Get("Retry-After"), r.Body)
	}
	// even the right password is refused while the window is full
	if r := e.client().do("POST", "/auth/login", map[string]any{"email": "rate@example.com", "password": "correct horse battery"}); r.Status != http.StatusTooManyRequests {
		t.Fatalf("good password inside full window %d", r.Status)
	}
	e.clock.Advance(61 * time.Second)
	if r := e.client().do("POST", "/auth/login", map[string]any{"email": "rate@example.com", "password": "correct horse battery"}); r.Status != 200 {
		t.Fatalf("after the window %d %s", r.Status, r.Body)
	}
}

func TestLoginRateConfig(t *testing.T) {
	env := func(v string) func(string) string { return func(string) string { return v } }
	for _, tc := range []struct {
		cfg Config
		env string
		max int
		win time.Duration
	}{
		{Config{}, "", defaultLoginRateMax, defaultLoginRateWindow},
		{Config{}, "off", 0, defaultLoginRateWindow},
		{Config{}, "20/1m", 20, time.Minute},
		{Config{}, "7", 7, defaultLoginRateWindow},
		{Config{}, "junk", defaultLoginRateMax, defaultLoginRateWindow},
		{Config{LoginRateMax: 5}, "20/1m", 5, defaultLoginRateWindow},
		{Config{LoginRateMax: -1, LoginRateWindow: time.Hour}, "", -1, time.Hour},
	} {
		max, win := loginRateConfig(tc.cfg, env(tc.env))
		if max != tc.max || win != tc.win {
			t.Errorf("%+v %q: got %d/%v want %d/%v", tc.cfg, tc.env, max, win, tc.max, tc.win)
		}
	}
	w := newRateWindow(0, time.Minute, time.Now)
	for i := 0; i < 1000; i++ {
		if ok, _ := w.allow("k"); !ok {
			t.Fatal("disabled window refused")
		}
	}
}

func TestSessionMetaSummaries(t *testing.T) {
	for ua, want := range map[string]string{
		"Mozilla/5.0 (Macintosh; Intel Mac OS X 14_0) AppleWebKit/605.1.15 Version/17.0 Safari/605.1.15": "Safari on macOS",
		"Mozilla/5.0 (Windows NT 10.0) AppleWebKit/537.36 Chrome/120 Safari/537.36 Edg/120":              "Edge on Windows",
		"Mozilla/5.0 (Linux; Android 14) AppleWebKit/537.36 Chrome/120 Mobile Safari/537.36":             "Chrome on Android",
		"Mozilla/5.0 (X11; Linux x86_64; rv:121.0) Gecko/20100101 Firefox/121.0":                         "Firefox on Linux",
		"": "Unknown device",
	} {
		if got := deviceSummary(ua); got != want {
			t.Errorf("%q: %q want %q", ua, got, want)
		}
	}
	for ip, want := range map[string]string{"203.0.113.77": "203.0.113.x", "2001:db8:abcd:12::1": "2001:db8:abcd::/48", "bogus": ""} {
		if got := maskIP(ip); got != want {
			t.Errorf("%s: %q want %q", ip, got, want)
		}
	}
	if sessionRef("abc") == sessionRef("abd") || !strings.HasPrefix(sessionRef("abc"), "ses_") {
		t.Error("session ref")
	}
}
