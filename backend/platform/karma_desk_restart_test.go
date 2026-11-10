package platform

import "testing"

// A desk password a person changed must survive a restart: the shared
// starting password is set only when the desk account is first created.
func TestKarmaDeskChangedPasswordSurvivesRestart(t *testing.T) {
	e := newEnv(t)
	if err := e.srv.EnsureKarmaDesk(); err != nil {
		t.Fatal(err)
	}
	u, err := e.srv.repo.UserByEmail("divya@karmamgmt.com")
	if err != nil {
		t.Fatal(err)
	}
	const changed = "divya changed this herself 42"
	ph, err := hashPassword(changed)
	if err != nil {
		t.Fatal(err)
	}
	u.PasswordHash = ph
	if err := e.srv.repo.PutUser(u); err != nil {
		t.Fatal(err)
	}
	// Restart (reopen the same data) and reseed the desk, as on every start.
	e.srv.Close()
	e2 := newEnvAt(t, e.dir, e.clock)
	if err := e2.srv.EnsureKarmaDesk(); err != nil {
		t.Fatal(err)
	}
	if err := e2.srv.EnsureKarmaDesk(); err != nil {
		t.Fatal(err)
	}
	if r := e2.client().do("POST", "/auth/login", map[string]any{"email": "divya@karmamgmt.com", "password": changed}); r.Status != 200 {
		t.Fatalf("changed password no longer signs in after restart: %d %s", r.Status, r.Body)
	}
	if r := e2.client().do("POST", "/auth/login", map[string]any{"email": "divya@karmamgmt.com", "password": ShowcasePassword}); r.Status == 200 {
		t.Fatal("restart put the shared desk password back over a changed one")
	}
	// The role is still re-asserted on restart.
	u2, err := e2.srv.repo.UserByEmail("divya@karmamgmt.com")
	if err != nil {
		t.Fatal(err)
	}
	if u2.Role != "karma_vertical_head" || u2.OrgID != karmaDeskOrgID {
		t.Fatalf("desk seat not kept: role %q org %q", u2.Role, u2.OrgID)
	}
	// An untouched desk account still has its starting password.
	if r := e2.client().do("POST", "/auth/login", map[string]any{"email": "tejaswi@karmamgmt.com", "password": ShowcasePassword}); r.Status != 200 {
		t.Fatalf("untouched desk account lost its starting password: %d", r.Status)
	}
}
