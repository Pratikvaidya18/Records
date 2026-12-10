package platform

import (
	"os"
	"testing"
)

// testDeskPassword is a test-only value for RECORDS_DESK_INITIAL_PASSWORD.
// It is not used outside the tests and is not a real account password.
const testDeskPassword = "test-only-desk-seat-pw-01"

func init() { _ = os.Setenv(deskInitialPasswordEnv, testDeskPassword) }

// Without RECORDS_DESK_INITIAL_PASSWORD a new desk seat gets an unusable
// random password: no known value signs in, and the seats differ.
func TestKarmaDeskSeatsWithoutInitialPasswordAreUnusable(t *testing.T) {
	t.Setenv(deskInitialPasswordEnv, "")
	e := newEnv(t)
	if err := e.srv.EnsureKarmaDesk(); err != nil {
		t.Fatal(err)
	}
	for _, seat := range karmaSeats {
		if r := e.client().do("POST", "/auth/login", map[string]any{"email": seat.email, "password": testDeskPassword}); r.Status == 200 {
			t.Fatalf("%s signs in with a known password", seat.email)
		}
	}
	if deskHash(t, e, karmaSeats[0].email) == deskHash(t, e, karmaSeats[1].email) {
		t.Fatal("two desk seats share one password hash")
	}
}

// A too-short initial password is refused rather than stored.
func TestKarmaDeskInitialPasswordTooShort(t *testing.T) {
	t.Setenv(deskInitialPasswordEnv, "short")
	if _, err := deskSeatPasswordHash(); err == nil {
		t.Fatal("a short initial desk password was accepted")
	}
}
