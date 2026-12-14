package compliance

import (
	"strings"
	"testing"

	"interim-registers/workforce"
)

// stateFormIDs are every Karma pack sheet of Maharashtra (10), Karnataka (4)
// and Tamil Nadu (4): the forms that were only ever listed as not rendered.
var stateFormIDs = map[string][]string{
	"Maharashtra": {
		"karma-lc-maharashtra-code-oshwc-iii-register-of-establishment",
		"karma-lc-maharashtra-code-oshwc-viii-register-of-workers-employed",
		"karma-lc-maharashtra-code-oshwc-x-register-of-accidents-and-dangerous-occu",
		"karma-lc-maharashtra-code-oshwc-xi-register-of-leave-with-wages",
		"karma-lc-maharashtra-code-ss-x-register-of-women-employees",
		"karma-lc-maharashtra-code-wages-vii-register-of-attendance-wages-etc",
		"karma-lc-maharashtra-code-wages-i-employee-register",
		"karma-lc-maharashtra-code-wages-iv-register-of-wages-overtime-advances-fine",
		"karma-lc-maharashtra-code-wages-ix-attendance-register-cum-muster-roll",
		"karma-lc-maharashtra-code-wages-v-wage-slip",
	},
	"Karnataka": {
		"karma-lc-karnataka-code-oshwc-xiv-register-of-accidents-and-dangerous-occu",
		"karma-lc-karnataka-code-oshwc-xiv-register-of-wages-ovetime-fine-deduction",
		"karma-lc-karnataka-code-oshwc-xxx-a-register-of-work-permitted-to-be-carried",
		"karma-lc-karnataka-code-ss-xxvi-register-of-women-employees",
	},
	"Tamil Nadu": {
		"karma-lc-tamil-nadu-code-ir-ii-register-of-membership-and-subscription",
		"karma-lc-tamil-nadu-code-ir-vi-register-of-tradeunions",
		"karma-lc-tamil-nadu-code-oshwc-xviii-e-home-worker-s-employment-register",
		"karma-lc-tamil-nadu-code-oshwc-xviii-f-register-of-overtime-work",
	},
}

// supersededDraft is the Maharashtra CoW draft Form VII: the state final
// Wage Rules (Form I/IV/V/IX) are in force from 2026-11-05, so the draft is
// never printed for Dec 2026, even on request.
const supersededDraft = "karma-lc-maharashtra-code-wages-vii-register-of-attendance-wages-etc"

// TestStateDraftSheetsOnRequest: in Dec 2026 the five Maharashtra sheets from
// final rules in force apply by default. Of the 13 state DRAFT sheets, the
// five checked against the state's draft rules (library/state_drafts.v1.json:
// Karnataka OSH XIV accidents, XXX-A, SS XXVI; Tamil Nadu IR II, VI) print
// "as per draft rules" by default (owner instruction, 14 Dec 2026); the rest
// stay not_applicable unless the request names them and sets
// include_state_drafts, when they are printed as reference copies that say
// they are not in force.
func TestStateDraftSheetsOnRequest(t *testing.T) {
	lib := realLib(t)
	total, finals, drafts, used := 0, 0, 0, 0
	for state, ids := range stateFormIDs {
		loc := workforce.Location{ID: "L-" + state, Name: state + " site (synthetic)", State: state, EstablishmentTypes: []string{"shop", "commercial", "factory"}}
		for _, opt := range []bool{false, true} {
			req := workforce.BundleRequest{PeriodFrom: "2026-12", PeriodTo: "2026-12", FormatIDs: ids, IncludeStateDrafts: opt}
			got := map[string]workforce.Applicability{}
			for _, a := range eng_(t).Resolve(lib, []workforce.Location{loc}, req) {
				got[a.FormatID] = a
			}
			for _, id := range ids {
				e := entry(t, lib, id)
				a, ok := got[id]
				if !ok {
					t.Fatalf("%s: no applicability row (opt %v)", id, opt)
				}
				final := strings.HasPrefix(e.RulesStatus, "final")
				if id == supersededDraft { // Maharashtra final Wage Rules in force from 2026-11-05 replace this draft sheet
					if a.State != "not_applicable" || !strings.Contains(a.Reason, "final rules in force") {
						t.Errorf("%s superseded draft: %s %s", id, a.State, a.Reason)
					}
					if opt {
						total++
						drafts++
					}
					continue
				}
				checked := !final && draftCandidate(e)
				switch {
				case final && a.State != "applicable":
					t.Errorf("%s final sheet: %s %s", id, a.State, a.Reason)
				case checked:
					if a.State != "applicable" || !strings.HasPrefix(a.Reason, StateDraftBasis+": ") {
						t.Errorf("%s checked draft sheet (opt %v): %s %s", id, opt, a.State, a.Reason)
					}
					if opt {
						used++
					}
				case !final && !opt && a.State != "not_applicable":
					t.Errorf("%s draft without opt-in: %s %s", id, a.State, a.Reason)
				case !final && opt && (a.State != "applicable" || !strings.HasPrefix(a.Reason, StateDraftReference) || !strings.Contains(a.Reason, "not in force")):
					t.Errorf("%s draft with opt-in: %s %s", id, a.State, a.Reason)
				}
				if opt {
					total++
					if final {
						finals++
					} else {
						drafts++
					}
				}
			}
		}
	}
	if total != 18 || finals != 5 || drafts != 13 || used != 5 {
		t.Fatalf("forms %d (final %d, draft %d, used as per draft rules %d), want 18 (5, 13, 5)", total, finals, drafts, used)
	}
	// Default (no format list): Central wage register still applies in Karnataka.
	m, _ := resolveOne(t, locKAShop, "2026-12")
	if a := m["karma-lc-central-code-wages-iv-register-of-wages-overtime-advances-fine"]; a.State != "applicable" {
		t.Errorf("central CoW Form IV: %+v", a)
	}
}

// allStatesUTs are India's 28 states and 8 Union Territories as the library
// names them.
var allStatesUTs = []string{
	"Andhra Pradesh", "Arunachal Pradesh", "Assam", "Bihar", "Chhattisgarh", "Goa", "Gujarat", "Haryana", "Himachal Pradesh", "Jharkhand",
	"Karnataka", "Kerala", "Madhya Pradesh", "Maharashtra", "Manipur", "Meghalaya", "Mizoram", "Nagaland", "Odisha", "Punjab",
	"Rajasthan", "Sikkim", "Tamil Nadu", "Telangana", "Tripura", "Uttar Pradesh", "Uttarakhand", "West Bengal",
	"Andaman and Nicobar Islands", "Chandigarh", "Dadra and Nagar Haveli and Daman and Diu", "Delhi", "Jammu and Kashmir", "Ladakh", "Lakshadweep", "Puducherry",
}

// TestPanIndiaLabourCodeCoverage: a shop and a factory in every one of the 36
// states and UTs get the Code on Wages wage register and muster roll, the
// Code on Social Security and OSH Code registers for Dec 2026 (state final
// sheets where in force, else the Central Code format), and the library has
// a Karma pack sheet for every state/UT.
func TestPanIndiaLabourCodeCoverage(t *testing.T) {
	if len(allStatesUTs) != 36 {
		t.Fatalf("%d states/UTs", len(allStatesUTs))
	}
	lib := realLib(t)
	inLib := map[string]bool{}
	for _, f := range lib.All() {
		inLib[f.State] = true
	}
	for _, st := range allStatesUTs {
		if !inLib[st] && !(st == "Delhi" && inLib["New Delhi"]) {
			t.Errorf("%s: no format in the library", st)
		}
		loc := workforce.Location{ID: "L", Name: st + " (synthetic)", State: st, EstablishmentTypes: []string{"shop", "factory"}}
		acts := map[string]int{}
		for _, a := range eng_(t).Resolve(lib, []workforce.Location{loc}, workforce.BundleRequest{PeriodFrom: "2026-12", PeriodTo: "2026-12"}) {
			if a.State != "applicable" {
				continue
			}
			e, ok := lib.Get(a.FormatID)
			if !ok {
				t.Fatalf("%s: unknown format %s", st, a.FormatID)
			}
			if e.Regime == "labour_code" {
				acts[e.ActCode]++
			}
		}
		for _, act := range []string{"code_wages", "code_ss", "code_oshwc"} {
			if acts[act] == 0 {
				t.Errorf("%s: no applicable %s register in Dec 2026 (%v)", st, act, acts)
			}
		}
	}
}
