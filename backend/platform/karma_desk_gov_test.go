package platform

import "testing"

// The register and layout builder (GOV01) and the obligation library are in
// the Karma desk's sidebar for its system administrator and vertical head.
// The API must open for exactly those two seats and stay shut for every
// other desk seat and for a client company.
func TestKarmaDeskGovernanceAccess(t *testing.T) {
	e := seeded(t)
	if err := e.srv.ResetKarmaPasswords(); err != nil {
		t.Fatal(err)
	}
	paths := []string{"/gov/fields", "/gov/layouts", "/gov/rr/obligations"}
	for _, tc := range []struct {
		email, password string
		want            int
	}{
		{"pratik@karmamgmt.com", ShowcasePassword, 200},
		{"divya@karmamgmt.com", ShowcasePassword, 200},
		{"abhishek@karmamgmt.com", ShowcasePassword, 403},
		{"tejaswi@karmamgmt.com", ShowcasePassword, 403},
		{"admin.demo@records.example", DemoPassword, 403},
	} {
		c := e.login(tc.email, tc.password)
		for _, p := range paths {
			r := c.do("GET", p, nil)
			if r.Status != tc.want {
				t.Errorf("%s GET %s = %d, want %d: %.160s", tc.email, p, r.Status, tc.want, r.Body)
			}
		}
	}
}

// Divya, the Karma vertical head, opens every screen a client's month needs
// through the API itself, not only through People and access. A 403 with
// "forbidden" is the failure this guards against; a 400 or 404 for a
// missing query parameter or subject is fine here.
func TestVerticalHeadOpensTheWholeMonth(t *testing.T) {
	e := seeded(t)
	if err := e.srv.ResetKarmaPasswords(); err != nil {
		t.Fatal(err)
	}
	paths := []string{"/advisory", "/delivery/links", "/delivery/receipts", "/approvals", "/alerts/templates", "/alerts/outbox",
		"/alerts/runs", "/alerts/calendar", "/portfolio/status", "/ops/summary", "/service/requests", "/service/staff",
		"/chases/scheduler", "/tasks", "/gov/rules", "/gov/sandbox/runs"}
	c := e.login("divya@karmamgmt.com", ShowcasePassword)
	for _, p := range paths {
		if r := c.do("GET", p, nil); r.Status == 403 {
			t.Errorf("divya GET %s = 403: %.200s", p, r.Body)
		}
	}
	// The preparer still cannot read the outbox or edit letters.
	tj := e.login("tejaswi@karmamgmt.com", ShowcasePassword)
	for _, p := range []string{"/alerts/outbox", "/alerts/templates"} {
		if r := tj.do("GET", p, nil); r.Status != 403 {
			t.Errorf("tejaswi GET %s = %d, want 403", p, r.Status)
		}
	}
}
