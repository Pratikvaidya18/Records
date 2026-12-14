package platform

import (
	"net/http"
	"strings"
	"testing"
	"time"
)

func resetTokenFromOutbox(t *testing.T, e *testEnv, orgID string) string {
	t.Helper()
	st, err := e.srv.alertsStore(orgID)
	if err != nil {
		t.Fatal(err)
	}
	var body string
	st.read(func(a *alertsState) {
		for _, m := range a.Outbox {
			if m.OrgID == orgID && m.Template == "email_password_reset_v1" {
				body = m.Body
			}
		}
	})
	i := strings.Index(body, "token=")
	if i < 0 {
		t.Fatalf("reset link missing from outbox: %q", body)
	}
	token := body[i+len("token="):]
	if j := strings.IndexAny(token, " \n\r"); j >= 0 {
		token = token[:j]
	}
	return token
}

func TestPasswordReset(t *testing.T) {
	t.Setenv("RECORDS_PUBLIC_BASE_URL", "https://staging.karmamgmt.in")
	t.Setenv("RECORDS_SMTP_HOST", "")
	t.Setenv("RECORDS_NOTIFY_LIVE", "")
	e := newEnv(t)
	c := e.client().mustRegister("reset-me@example.com")
	unknown := e.client().do("POST", "/auth/forgot-password", map[string]any{"email": "nobody@example.com"})
	known := e.client().do("POST", "/auth/forgot-password", map[string]any{"email": "Reset-Me@example.com"})
	if unknown.Status != 200 || known.Status != 200 || string(unknown.Body) != string(known.Body) {
		t.Fatalf("answers differ: unknown %d %s known %d %s", unknown.Status, unknown.Body, known.Status, known.Body)
	}
	if !strings.Contains(string(known.Body), `"mail":"not_configured"`) {
		t.Fatalf("mail mode %s", known.Body)
	}
	token := resetTokenFromOutbox(t, e, c.org)
	bad := e.client().do("POST", "/auth/reset-password", map[string]any{"token": token, "password": "short"})
	if bad.Status != 400 {
		t.Fatalf("short password %d %s", bad.Status, bad.Body)
	}
	// The short password did not consume the link.
	ok := e.client().do("POST", "/auth/reset-password", map[string]any{"token": token, "password": "a-new-password"})
	if ok.Status != 200 {
		t.Fatalf("reset %d %s", ok.Status, ok.Body)
	}
	again := e.client().do("POST", "/auth/reset-password", map[string]any{"token": token, "password": "another-password"})
	if again.Status != 400 {
		t.Fatalf("reused token %d %s", again.Status, again.Body)
	}
	if r := e.client().do("POST", "/auth/login", map[string]any{"email": "reset-me@example.com", "password": "correct horse battery"}); r.Status != 401 {
		t.Fatalf("old password still worked: %d", r.Status)
	}
	if r := c.do("GET", "/me", nil); r.Status != http.StatusUnauthorized {
		t.Fatalf("old session still open: %d", r.Status)
	}
	in := e.client().do("POST", "/auth/login", map[string]any{"email": "reset-me@example.com", "password": "a-new-password"})
	if in.Status != 200 {
		t.Fatalf("new password %d %s", in.Status, in.Body)
	}
}

func TestPasswordResetExpired(t *testing.T) {
	t.Setenv("RECORDS_PUBLIC_BASE_URL", "https://staging.karmamgmt.in")
	e := newEnv(t)
	c := e.client().mustRegister("expired-reset@example.com")
	if r := e.client().do("POST", "/auth/forgot-password", map[string]any{"email": "expired-reset@example.com"}); r.Status != 200 {
		t.Fatal(r.Status)
	}
	token := resetTokenFromOutbox(t, e, c.org)
	u, err := e.srv.repo.UserByEmail("expired-reset@example.com")
	if err != nil {
		t.Fatal(err)
	}
	u.ResetExpires = time.Date(2000, 1, 1, 0, 0, 0, 0, time.UTC)
	if err := e.srv.repo.PutUser(u); err != nil {
		t.Fatal(err)
	}
	r := e.client().do("POST", "/auth/reset-password", map[string]any{"token": token, "password": "a-new-password"})
	if r.Status != 400 {
		t.Fatalf("expired token %d %s", r.Status, r.Body)
	}
}
