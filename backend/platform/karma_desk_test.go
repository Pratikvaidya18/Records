package platform

import "testing"

func TestKarmaDeskPassword(t *testing.T) {
	e := newEnv(t)
	if err := e.srv.ResetKarmaPasswords(); err != nil {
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
