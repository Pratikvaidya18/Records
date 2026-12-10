package platform

import "testing"

// Staging signs the system administrator and the vertical head into the Karma
// desk (org kind consultant). The admin dashboard, processing operations and
// the change log must answer them. A preparer on the same desk must not.
func TestKarmaDeskAdminScreens(t *testing.T) {
	e := newEnv(t)
	if err := e.srv.EnsureKarmaDesk(); err != nil {
		t.Fatal(err)
	}
	pratik := e.login("pratik@karmamgmt.com", testDeskPassword)
	divya := e.login("divya@karmamgmt.com", testDeskPassword)
	for _, path := range []string{"/admin/dashboard", "/admin/operations", "/admin/changes"} {
		if r := pratik.do("GET", path, nil); r.Status != 200 {
			t.Fatalf("system administrator %s: %d %s", path, r.Status, r.Body)
		}
		if r := divya.do("GET", path, nil); r.Status != 200 {
			t.Fatalf("vertical head %s: %d %s", path, r.Status, r.Body)
		}
	}
	tejaswi := e.login("tejaswi@karmamgmt.com", testDeskPassword)
	if r := tejaswi.do("GET", "/admin/dashboard", nil); r.Status != 403 {
		t.Fatalf("preparer dashboard %d", r.Status)
	}
}
