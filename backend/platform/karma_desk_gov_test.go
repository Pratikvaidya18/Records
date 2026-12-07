package platform

import "testing"

// The register and layout builder (GOV01) and the obligation library are in
// the Karma desk's sidebar for its system administrator and vertical head.
// The API must open for exactly those two seats and stay shut for every
// other desk seat and for a client company.
func TestKarmaDeskGovernanceAccess(t *testing.T) {
	e := seeded(t)
	if err := e.srv.EnsureKarmaDesk(false); err != nil {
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
