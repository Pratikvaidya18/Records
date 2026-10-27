package platform

import (
	"testing"
	"time"
)

func TestBootstrapAdminCreatesOnceAndSignsIn(t *testing.T) {
	clock := &testClock{t: time.Date(2026, 10, 27, 9, 0, 0, 0, time.UTC)}
	s, err := NewServer(Config{DataDir: t.TempDir(), Clock: clock.Now}, newFakeLib(), &fakeRenderer{}, fakeCompliance{})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	created, err2 := s.BootstrapAdmin(" Owner@Example.com ", "Owner", "owner-pass-2026")
	if err2 != nil || !created {
		t.Fatalf("first bootstrap: created=%v err=%v", created, err2)
	}
	u, err := s.repo.UserByEmail("owner@example.com")
	if err != nil || u.Role != "platform_admin" || u.OrgID != PlatformOrgID {
		t.Fatalf("user = %+v, err %v", u, err)
	}
	if !verifyPassword(u.PasswordHash, "owner-pass-2026") {
		t.Fatal("password does not verify")
	}
	created, err = s.BootstrapAdmin("owner@example.com", "Owner", "another-pass-2026")
	if err != nil || created {
		t.Fatalf("second bootstrap must leave the account alone: created=%v err=%v", created, err)
	}
	if u2, _ := s.repo.UserByEmail("owner@example.com"); !verifyPassword(u2.PasswordHash, "owner-pass-2026") {
		t.Fatal("restart reset the password")
	}
	if _, err := s.BootstrapAdmin("x@example.com", "", "short"); err == nil {
		t.Fatal("short password accepted")
	}
}
