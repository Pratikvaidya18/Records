package platform

import (
	"testing"
	"time"
)

func TestKarmaDeskPassword(t *testing.T) {
	e := newEnv(t)
	if err := e.srv.EnsureKarmaDesk(false); err != nil {
		t.Fatal(err)
	}
	ok := e.client().do("POST", "/auth/login", map[string]any{"email": "pratik@karmamgmt.com", "password": ShowcasePassword})
	if ok.Status != 200 {
		t.Fatalf("sign in %d %s", ok.Status, ok.Body)
	}
	old := e.client().do("POST", "/auth/login", map[string]any{"email": "divya@karmamgmt.com", "password": "records@ComplyMgmt@2026"})
	if old.Status == 200 {
		t.Fatal("the old mixed-case password still signs in")
	}
}

func deskHash(t *testing.T, e *testEnv, email string) string {
	t.Helper()
	u, err := e.srv.repo.UserByEmail(email)
	if err != nil {
		t.Fatal(err)
	}
	return u.PasswordHash
}

// A restart keeps a desk password the person changed; only the explicit
// reset flag puts it back to the shared one.
func TestKarmaDeskRestartKeepsChangedPassword(t *testing.T) {
	dir := t.TempDir()
	clock := &testClock{t: time.Date(2026, 12, 7, 9, 0, 0, 0, time.UTC)}
	e := newEnvAt(t, dir, clock)
	if err := e.srv.EnsureKarmaDesk(false); err != nil {
		t.Fatal(err)
	}
	d := e.login("divya@karmamgmt.com", ShowcasePassword)
	const mine = "divya-own-synthetic-pw-1"
	if r := d.do("POST", "/auth/change-password", map[string]any{"current_password": ShowcasePassword, "password": mine}); r.Status != 200 && r.Status != 204 {
		t.Fatalf("change password %d %s", r.Status, r.Body)
	}
	changed := deskHash(t, e, "divya@karmamgmt.com")
	untouched := deskHash(t, e, "tejaswi@karmamgmt.com")

	// Same start-up step again on this server, then a fresh server on the
	// same data directory (a restart or rebuild).
	if err := e.srv.EnsureKarmaDesk(false); err != nil {
		t.Fatal(err)
	}
	clock.Advance(time.Minute)
	e2 := newEnvAt(t, dir, clock)
	if err := e2.srv.EnsureKarmaDesk(false); err != nil {
		t.Fatal(err)
	}
	if deskHash(t, e2, "divya@karmamgmt.com") != changed {
		t.Fatal("restart changed Divya's stored password")
	}
	if deskHash(t, e2, "tejaswi@karmamgmt.com") != untouched {
		t.Fatal("restart re-hashed an unchanged desk password")
	}
	if r := e2.client().do("POST", "/auth/login", map[string]any{"email": "divya@karmamgmt.com", "password": ShowcasePassword}); r.Status == 200 {
		t.Fatal("the shared password signs in again after a restart")
	}
	e2.login("divya@karmamgmt.com", mine)

	// A seat that is missing is still created with the shared password.
	u, _ := e2.srv.repo.UserByEmail("sales@karmamgmt.com")
	fs := e2.srv.repo.(*FileStore)
	fs.mu.Lock()
	delete(fs.st.Users, u.ID)
	fs.mu.Unlock()
	if err := e2.srv.EnsureKarmaDesk(false); err != nil {
		t.Fatal(err)
	}
	e2.login("sales@karmamgmt.com", ShowcasePassword)

	// The explicit opt-in resets every seat.
	if err := e2.srv.EnsureKarmaDesk(true); err != nil {
		t.Fatal(err)
	}
	e2.login("divya@karmamgmt.com", ShowcasePassword)
}
