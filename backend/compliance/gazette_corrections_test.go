package compliance

import (
	"sort"
	"strings"
	"testing"

	"interim-registers/workforce"
)

// Gazette corrections (14 Dec 2026, library/gazette_corrections.go): the
// Ladakh Code on Wages wages sheet numbered Form I is not a Ladakh form (rule
// 42(1): Form I employee register, Form IV wages register, Form IX muster),
// and Mizoram OSH Form II is the registering officer's register (rule
// 4(7)-(8)). Neither is offered as an employer's register.
func TestGazetteCorrectionsNotOffered(t *testing.T) {
	cases := []struct {
		state, bad string
		kept       []string
	}{
		{"Ladakh", "karma-lc-ladakh-code-wages-i-register-of-wages-overtie-fine-deduction",
			[]string{"karma-lc-ladakh-code-wages-i-employee-register", "karma-lc-ladakh-code-wages-iv-register-of-wages-overtime-advances-fine"}},
		{"Mizoram", "karma-lc-mizoram-code-oshwc-ii-register-of-establishment",
			[]string{"karma-lc-mizoram-code-oshwc-xiii-register-of-accidents-and-dangerous-occu"}},
	}
	for _, c := range cases {
		loc := workforce.Location{ID: "L-" + c.state, Name: c.state + " site (synthetic)", State: c.state, EstablishmentTypes: []string{"shop", "commercial", "factory", "contractor_site"}}
		m, _ := resolveOne(t, loc, "2026-10")
		if a, ok := m[c.bad]; ok {
			t.Errorf("%s: %s still listed: %s %s", c.state, c.bad, a.State, a.Reason)
		}
		for _, id := range c.kept {
			if a := m[id]; a.State != "applicable" || !strings.HasPrefix(a.Reason, "State final: ") {
				t.Errorf("%s: %s should stay applicable as the state final form: %+v", c.state, id, a)
			}
		}
		var app []string
		for id, a := range m {
			if a.State == "applicable" {
				app = append(app, id)
			}
		}
		sort.Strings(app)
		t.Logf("%s applicable: %s", c.state, strings.Join(app, ", "))
	}
}
