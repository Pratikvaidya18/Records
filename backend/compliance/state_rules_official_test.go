package compliance

import (
	"strings"
	"testing"

	"interim-registers/workforce"
)

// State final rules read in the Gazette (docs/project/catalogue/STATE_RULES_STATUS.md):
// Gujarat all four Codes from 21-11-2025, Maharashtra Wages 05-11-2026 and
// IR/SS 01-12-2026, Delhi Wages 03-12-2026. Before the in-force date a state
// sheet checked against the rules prints "as per state rules not yet in force"
// in place of the Central sheet of the same register (owner instruction,
// 14 Dec 2026); the Delhi sheets wait for the final Gazette (03-12-2026)
// because the 2021 draft text was not read.
func TestOfficialStateRulesFinal(t *testing.T) {
	const (
		cXXII  = "karma-lc-central-code-ss-xxii-register-of-women-employees"
		cWages = "karma-lc-central-code-wages-iv-register-of-wages-overtime-advances-fine"
		cEmp   = "karma-lc-central-code-wages-i-employee-register"
		cSlip  = "karma-lc-central-code-wages-v-wage-slip"
		cOSH   = "karma-lc-central-code-oshwc-xiii-employee-register"
		gjXXX  = "karma-lc-gujarat-code-ss-xxxii-register-of-women-employees"
		gjIV   = "karma-lc-gujarat-code-wages-iv-employee-register"
		gjI    = "karma-lc-gujarat-code-wages-i-register-of-wages-overtime-fine"
		gjV    = "karma-lc-gujarat-code-wages-v-wage-slip"
		gjIX   = "karma-lc-gujarat-code-wages-ix-attendance-register-cum-muster-roll"
		cIX    = "karma-lc-central-code-wages-ix-attendance-register-cum-muster-roll"
		mhXX   = "karma-lc-maharashtra-code-ss-x-register-of-women-employees"
		mhDraf = "karma-lc-maharashtra-code-wages-vii-register-of-attendance-wages-etc"
	)
	applicable := func(m map[string]workforce.Applicability, id string) bool { return m[id].State == "applicable" }
	gj := workforce.Location{ID: "L-GJ", Name: "Vadodara plant (synthetic)", State: "Gujarat", EstablishmentTypes: []string{"factory"}}
	m, _ := resolveOne(t, gj, "2026-11")
	if !applicable(m, gjXXX) || !strings.Contains(m[gjXXX].Reason, "State final") {
		t.Errorf("GJ Form XXXII: %+v", m[gjXXX])
	}
	if _, ok := m[cXXII]; ok {
		t.Errorf("Central XXII listed beside the Gujarat final form: %+v", m[cXXII])
	}
	// Gujarat wages: Forms I, IV and V (rules 42 and 43) replace the Central
	// wages set. The rules prescribe no attendance-cum-muster; Pratik decided
	// on 11 Dec 2026 (O-09) to include Form IX, so the Gujarat Form IX (Central
	// Form IX layout) prints and Central IX is not kept beside it. OSH still
	// has no state sheet.
	for _, id := range []string{gjI, gjIV, gjV, gjIX} {
		if !applicable(m, id) || !strings.HasPrefix(m[id].Reason, "State final: Gujarat code_wages") {
			t.Errorf("GJ %s: %+v", id, m[id])
		}
	}
	for _, id := range []string{cWages, cEmp, cSlip, cIX} {
		if a, ok := m[id]; ok && a.State == "applicable" {
			t.Errorf("Central %s beside the Gujarat wages set: %+v", id, a)
		}
	}
	if !applicable(m, cOSH) || !strings.HasPrefix(m[cOSH].Reason, FallbackReason) || !strings.Contains(m[cOSH].Reason, "no state format in the library") {
		t.Errorf("GJ OSH: %+v", m[cOSH])
	}

	mh := workforce.Location{ID: "L-MH", Name: "Pune plant (synthetic)", State: "Maharashtra", EstablishmentTypes: []string{"factory"}}
	m, _ = resolveOne(t, mh, "2026-11")
	if applicable(m, cXXII) || !applicable(m, mhXX) || !strings.HasPrefix(m[mhXX].Reason, StatePendingBasis+": ") {
		t.Errorf("MH Nov 2026 is before the SS rules (01-12-2026): XXII %+v XX %+v", m[cXXII], m[mhXX])
	}
	m, _ = resolveOne(t, mh, "2026-12")
	if !applicable(m, mhXX) || applicable(m, cXXII) {
		t.Errorf("MH Dec 2026 women register: XX %+v XXII %+v", m[mhXX], m[cXXII])
	}
	// Maharashtra wages: Forms I, IV, IX and V (rules 40-41) replace the Central
	// set; the draft Form VII sheet stays unused.
	if m[mhDraf].State == "applicable" {
		t.Errorf("MH draft Form VII used: %+v", m[mhDraf])
	}
	for _, f := range []string{"i-employee-register", "iv-register-of-wages-overtime-advances-fine", "ix-attendance-register-cum-muster-roll", "v-wage-slip"} {
		id := "karma-lc-maharashtra-code-wages-" + f
		if !applicable(m, id) || !strings.HasPrefix(m[id].Reason, "State final: Maharashtra code_wages") {
			t.Errorf("MH %s: %+v", id, m[id])
		}
		if a, ok := m["karma-lc-central-code-wages-"+f]; ok && a.State == "applicable" {
			t.Errorf("Central %s beside the Maharashtra set: %+v", f, a)
		}
	}

	dl := workforce.Location{ID: "L-DL", Name: "Delhi office (synthetic)", State: "Delhi", EstablishmentTypes: []string{"shop", "commercial"}}
	m, _ = resolveOne(t, dl, "2026-12")
	if !applicable(m, cWages) || !strings.Contains(m[cWages].Reason, "only from 2026-12-03") {
		t.Errorf("DL Dec 2026 straddles the rules' start: %+v", m[cWages])
	}
	if a := m["karma-lc-delhi-code-wages-x-bonus-register"]; a.State == "applicable" {
		t.Errorf("DL Form X before the month the rules cover in full: %+v", a)
	}
	// Jan 2027: Delhi Forms I, IV, IX, X and V (rules 50-51) replace the Central set.
	m, _ = resolveOne(t, dl, "2027-01")
	for _, f := range []string{"i-employee-register", "iv-register-of-wages-overtime-advances-fine", "ix-attendance-register-cum-muster-roll", "v-wage-slip", "x-bonus-register"} {
		id := "karma-lc-delhi-code-wages-" + f
		if !applicable(m, id) || !strings.HasPrefix(m[id].Reason, "State final: Delhi code_wages") {
			t.Errorf("DL %s: %+v", id, m[id])
		}
	}
	if a, ok := m[cWages]; ok && a.State == "applicable" {
		t.Errorf("Central Form IV beside the Delhi set: %+v", a)
	}
}
