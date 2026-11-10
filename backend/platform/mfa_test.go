package platform

import (
	"net/http"
	"testing"
)

// The account page turns the authenticator on: setup, then confirm with a
// code. Sign-in then asks for the code, and only a right code opens a
// session. Turning it off needs a right code too.
func TestMFAEnrolSignInAndDisable(t *testing.T) {
	e := newEnv(t)
	c := e.client().mustRegister("mfa.synthetic@example.test")
	setup := c.do("POST", "/me/mfa/setup", nil)
	if setup.Status != http.StatusOK {
		t.Fatalf("setup %d %s", setup.Status, setup.Body)
	}
	secret, _ := setup.json(t)["secret"].(string)
	if secret == "" {
		t.Fatal("no secret")
	}
	if r := c.do("POST", "/me/mfa/confirm", map[string]any{"code": "000000"}); r.Status != http.StatusBadRequest {
		t.Fatalf("wrong confirm code = %d", r.Status)
	}
	code, _ := totpCode(secret, e.clock.Now())
	if r := c.do("POST", "/me/mfa/confirm", map[string]any{"code": code}); r.Status != http.StatusOK {
		t.Fatalf("confirm %d %s", r.Status, r.Body)
	}
	if me := c.do("GET", "/me", nil).json(t); me["mfa_enabled"] != true {
		t.Errorf("/me mfa_enabled = %v", me["mfa_enabled"])
	}
	// a fresh sign-in now stops at the code step
	s := e.client()
	lr := s.do("POST", "/auth/login", map[string]any{"email": "mfa.synthetic@example.test", "password": "correct horse battery"})
	m := lr.json(t)
	if m["mfa_required"] != true {
		t.Fatalf("login without the code step: %s", lr.Body)
	}
	tok, _ := m["token"].(string)
	if r := s.do("POST", "/auth/mfa", map[string]any{"token": tok, "code": "000000"}); r.Status != http.StatusUnauthorized {
		t.Fatalf("wrong sign-in code = %d", r.Status)
	}
	if r := s.do("POST", "/auth/mfa", map[string]any{"token": tok, "code": code}); r.Status != http.StatusOK {
		t.Fatalf("sign-in code %d %s", r.Status, r.Body)
	}
	if r := c.do("POST", "/me/mfa/disable", map[string]any{"code": "000000"}); r.Status != http.StatusBadRequest {
		t.Fatalf("disable with a wrong code = %d", r.Status)
	}
	if r := c.do("POST", "/me/mfa/disable", map[string]any{"code": code}); r.Status != http.StatusOK {
		t.Fatalf("disable %d %s", r.Status, r.Body)
	}
}
