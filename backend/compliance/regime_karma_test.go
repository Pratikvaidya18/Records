package compliance

import (
	"encoding/json"
	"os"
	"strings"
	"testing"

	"interim-registers/library"
	"interim-registers/workforce"
)

// Decision D-015: format regime per the owner's Karma Registers Pack guide,
// exercised against the real merged library and parameter registry.

func realLib(t *testing.T) *library.Catalogue {
	t.Helper()
	c, err := library.Load()
	if err != nil {
		t.Fatal(err)
	}
	return c
}

var (
	locKAShop  = workforce.Location{ID: "L-KA", Name: "Bengaluru HQ (synthetic)", State: "Karnataka", EstablishmentTypes: []string{"shop", "commercial"}}
	locBRPlant = workforce.Location{ID: "L-BR", Name: "Patna plant (synthetic)", State: "Bihar", EstablishmentTypes: []string{"factory"}}
	locMZShop  = workforce.Location{ID: "L-MZ", Name: "Aizawl shop (synthetic)", State: "Mizoram", EstablishmentTypes: []string{"shop"}}
)

func resolveOne(t *testing.T, loc workforce.Location, period string) (map[string]workforce.Applicability, *library.Catalogue) {
	t.Helper()
	lib := realLib(t)
	items := eng_(t).Resolve(lib, []workforce.Location{loc}, workforce.BundleRequest{PeriodFrom: period, PeriodTo: period})
	m := map[string]workforce.Applicability{}
	for _, a := range items {
		if a.Period != period {
			t.Fatalf("period %s in %s resolve", a.Period, period)
		}
		m[a.FormatID] = a
	}
	return m, lib
}

func entry(t *testing.T, lib *library.Catalogue, id string) workforce.FormatEntry {
	e, ok := lib.Get(id)
	if !ok {
		t.Fatalf("no entry %s", id)
	}
	return e
}

// Karnataka has draft Code rules only (owner instruction, 14 Dec 2026): in
// Sep 2026 the three Karnataka sheets checked against the draft rules (OSH
// Form XIV accidents, Form XXX-A, SS Form XXVI women) print "as per draft
// rules" and replace the Central sheet of the same register; every other
// Labour Code register is the Central format with the fallback reason; the
// Karnataka sheet whose number differs from the draft is not used; no old-law
// register applies.
func TestResolveKarnatakaSep2026DraftAndCentralFallback(t *testing.T) {
	m, lib := resolveOne(t, locKAShop, "2026-09")
	central, drafts, skipped, continuing := 0, 0, 0, 0
	for id, a := range m {
		if strings.HasPrefix(id, "format_not_supplied:") {
			continue
		}
		e := entry(t, lib, id)
		switch {
		case a.State == "applicable" && e.Regime == "pre_code" && continuingActs[e.ActCode]:
			// State Shops & Establishments formats continue after the Codes.
			if !strings.HasPrefix(a.Reason, "Continuing state Act") && !strings.HasPrefix(a.Reason, "Continuing Central Act") {
				t.Errorf("%s: %s", id, a.Reason)
			}
			continuing++
		case a.State == "applicable" && e.Regime == "pre_code":
			t.Errorf("old-law format %s applicable after the Codes: %s", id, a.Reason)
		case a.State == "applicable" && e.Regime == "labour_code" && e.State == "Karnataka":
			if e.StateDraft == nil || !strings.HasPrefix(a.Reason, StateDraftBasis+": ") || !strings.Contains(a.Reason, e.StateDraft.Notification) {
				t.Errorf("draft %s: %s", id, a.Reason)
			}
			drafts++
		case a.State == "applicable" && e.Regime == "labour_code":
			if e.State != "Central" || !strings.HasPrefix(a.Reason, FallbackReason+": ") {
				t.Errorf("%s: %s", id, a.Reason)
			}
			central++
		case e.State == "Karnataka" && e.Regime == "labour_code":
			if a.State != "not_applicable" || !strings.HasPrefix(a.Reason, "State sheet not used: Karnataka") || !strings.Contains(a.Reason, "numbering differs") {
				t.Errorf("unused state sheet %s: %s %s", id, a.State, a.Reason)
			}
			skipped++
		}
	}
	if central < 5 || drafts != 3 || skipped != 1 {
		t.Errorf("central fallback rows %d, state draft rows %d (want 3), unused state sheets %d (want 1)", central, drafts, skipped)
	}
	// The Central sheets of the registers the drafts serve step aside.
	for _, id := range []string{"karma-lc-central-code-ss-xxii-register-of-women-employees", "karma-lc-central-code-oshwc-xix-register-of-accidents-and-dangerous-occu"} {
		if a, ok := m[id]; ok && (a.State == "applicable" || !strings.HasPrefix(a.Reason, "Central format not used: Karnataka")) {
			t.Errorf("Central %s beside the Karnataka draft sheet: %+v", id, a)
		}
	}
	// The Central Code on Wages wage register is among them.
	if a := m["karma-lc-central-code-wages-iv-register-of-wages-overtime-advances-fine"]; a.State != "applicable" {
		t.Errorf("central CoW Form IV: %+v", a)
	}
}

// Bihar's OSH rules are final and in force from 2025-12-19; its CoW rules from
// 2026-07-01. After those dates the Bihar Code formats apply, not the Central.
func TestResolveD015BiharStateFinal(t *testing.T) {
	// Jan 2026: OSH = Bihar (state final); CoW = Central fallback (Bihar final only from 2026-07-01).
	m, lib := resolveOne(t, locBRPlant, "2026-01")
	osh := m["karma-lc-bihar-code-oshwc-x-register-of-accidents-and-dangerous-occu"]
	if osh.State != "applicable" || !strings.HasPrefix(osh.Reason, "State final: Bihar code_oshwc final rules in force from 2025-12-19 (owner_supplied_unverified)") {
		t.Errorf("Bihar OSH Jan 2026: %+v", osh)
	}
	if a, ok := m["karma-lc-central-code-oshwc-xiii-employee-register"]; ok {
		t.Errorf("Central OSH listed while Bihar final rules are in force: %+v", a)
	}
	cw := m["karma-lc-central-code-wages-iv-register-of-wages-overtime-advances-fine"]
	if cw.State != "applicable" || !strings.Contains(cw.Reason, "in force only from 2026-07-01") {
		t.Errorf("Central CoW Jan 2026: %+v", cw)
	}
	if a := m["karma-lc-bihar-code-wages-iv-employee-register"]; a.State != "not_applicable" || !strings.HasPrefix(a.Reason, "State format not used") {
		t.Errorf("Bihar CoW before its date: %+v", a)
	}
	// Dec 2025: Bihar OSH final rules start mid-period (19th) → Central fallback.
	m, _ = resolveOne(t, locBRPlant, "2025-12")
	if a := m["karma-lc-central-code-oshwc-xiii-employee-register"]; a.State != "applicable" || !strings.Contains(a.Reason, "in force only from 2025-12-19") {
		t.Errorf("Dec 2025 Central OSH: %+v", a)
	}
	// Aug 2026: CoW is Bihar's too.
	m, _ = resolveOne(t, locBRPlant, "2026-08")
	if a := m["karma-lc-bihar-code-wages-iv-employee-register"]; a.State != "applicable" || !strings.HasPrefix(a.Reason, "State final: Bihar code_wages") {
		t.Errorf("Bihar CoW Aug 2026: %+v", a)
	}
	if a, ok := m["karma-lc-central-code-wages-iv-register-of-wages-overtime-advances-fine"]; ok {
		t.Errorf("Central CoW listed after Bihar final: %+v", a)
	}
	for id, a := range m {
		if a.State == "applicable" && entry(t, lib, id).Regime == "pre_code" && !continuingActs[entry(t, lib, id).ActCode] {
			t.Errorf("old-law %s applicable in 2026-08", id)
		}
	}
}

// Mizoram SS rules are "final-not-yet-in-force": the Mizoram Form XXI women
// register (checked against the rules) prints "as per state rules not yet in
// force" in place of Central Form XXII, and the other SS registers stay
// Central; Mizoram OSH final from 2026-08-13 is used from Sep 2026.
func TestResolveD015MizoramFinalNotInForce(t *testing.T) {
	m, lib := resolveOne(t, locMZShop, "2026-09")
	ss, ssState, oshState := 0, 0, 0
	for id, a := range m {
		if strings.HasPrefix(id, "format_not_supplied:") {
			continue
		}
		e := entry(t, lib, id)
		if e.ActCode == "code_ss" && a.State == "applicable" {
			switch {
			case e.State == "Mizoram":
				if !strings.HasPrefix(a.Reason, StatePendingBasis+": ") || e.FormCode != "Form XXI" {
					t.Errorf("SS %s: %s", id, a.Reason)
				}
				ssState++
			case !strings.HasPrefix(a.Reason, FallbackReason+": ") || !strings.Contains(a.Reason, "final rules not yet in force"):
				t.Errorf("SS %s: %s", id, a.Reason)
			}
			ss++
		}
		if e.ActCode == "code_oshwc" && a.State == "applicable" {
			if e.State != "Mizoram" || !strings.HasPrefix(a.Reason, "State final: Mizoram code_oshwc final rules in force from 2026-08-13") {
				t.Errorf("OSH %s: %s", id, a.Reason)
			}
			oshState++
		}
	}
	if ss < 1 || ssState != 1 || oshState == 0 {
		t.Errorf("Mizoram SS rows %d (state %d, want 1), OSH state %d", ss, ssState, oshState)
	}
	if a, ok := m["karma-lc-central-code-ss-xxii-register-of-women-employees"]; ok && a.State == "applicable" {
		t.Errorf("Central SS XXII beside Mizoram Form XXI: %+v", a)
	}
}

// Oct 2025 ends before the Codes: old-law formats only; Central old-law
// formats only where their rules apply in every state (Bonus).
func TestResolveD015Oct2025OldLaw(t *testing.T) {
	m, lib := resolveOne(t, locKAShop, "2025-10")
	n := 0
	for id, a := range m {
		if a.State != "applicable" {
			continue
		}
		e := entry(t, lib, id)
		if e.Regime == "labour_code" {
			t.Errorf("Labour Code format %s in Oct 2025", id)
		}
		if e.State == "Central" && !allStateActs[e.ActCode] && e.Regime == "pre_code" {
			t.Errorf("Central-sphere old-law format %s applied to a Karnataka shop", id)
		}
		if e.State == "Karnataka" {
			n++
		}
	}
	if n == 0 || m["karma-ol-central-bonus-c-form-c-register-of-details-of-bonus"].State != "applicable" {
		t.Errorf("Karnataka old-law %d; bonus %+v", n, m["karma-ol-central-bonus-c-form-c-register-of-details-of-bonus"])
	}
}

// 2025-11 contains the commencement: both sets, flagged, as before D-015; the
// Labour Code side uses the central fallback.
func TestResolveD015Nov2025Transition(t *testing.T) {
	m, lib := resolveOne(t, locKAShop, "2025-11")
	old, code := 0, 0
	for id, a := range m {
		if a.State != "applicable" {
			continue
		}
		if !strings.Contains(a.Reason, "transition month") {
			t.Errorf("%s: %s", id, a.Reason)
		}
		switch e := entry(t, lib, id); e.Regime {
		case "pre_code":
			old++
		case "labour_code":
			code++
			if !strings.HasPrefix(a.Reason, FallbackReason) {
				t.Errorf("%s: %s", id, a.Reason)
			}
		}
	}
	if old == 0 || code == 0 {
		t.Errorf("transition old %d code %d", old, code)
	}
}

// The code_rules.final parameters are exactly the in-force final dates the
// pack states (catalogue.karma.v1.json state_rules), with honest provenance.
func TestCodeRulesParamsMatchKarmaPack(t *testing.T) {
	raw, err := os.ReadFile("../library/catalogue.karma.v1.json")
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		StateRules []struct {
			State       string `json:"state"`
			ActCode     string `json:"act_code"`
			Class       string `json:"class"`
			InForceFrom string `json:"in_force_from"`
			RulesStatus string `json:"rules_status"`
		} `json:"state_rules"`
	}
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	reg := eng_(t).Registry()
	want := 0
	for _, r := range doc.StateRules {
		p, ok := reg.Lookup("code_rules.final", r.State, r.ActCode, "9999-12-31")
		if ok && p.Provenance.Status == "official_verified" {
			continue // read in the state's Gazette; overrides the pack (TestOfficialStateRulesFinal)
		}
		inForce := r.Class == "final" && r.InForceFrom != ""
		if inForce {
			want++
			if !ok || p.Value != r.InForceFrom || p.EffectiveFrom != r.InForceFrom || p.Provenance.Status != "owner_supplied_unverified" {
				t.Errorf("%s %s: param %+v, pack date %s", r.State, r.ActCode, p, r.InForceFrom)
			}
		} else if ok {
			t.Errorf("%s %s (%s): param recorded for rules not in force", r.State, r.ActCode, r.RulesStatus)
		}
	}
	got := 0
	for _, p := range reg.Params {
		if p.Key == "code_rules.final" && p.Jurisdiction != "Central" && p.Provenance.Status != "official_verified" {
			got++
		}
	}
	if got != want || want < 10 {
		t.Errorf("state code_rules.final params %d, pack in-force finals %d", got, want)
	}
}

// State Shops & Establishments Acts are not repealed by the Labour Codes, so
// a Karnataka shop still gets its S&E registers after 20-11-2025.
func TestResolveContinuingStateActsAfterCodes(t *testing.T) {
	m, lib := resolveOne(t, locKAShop, "2026-09")
	n := 0
	for id, a := range m {
		if strings.HasPrefix(id, "format_not_supplied:") || a.State != "applicable" {
			continue
		}
		if e := entry(t, lib, id); e.ActCode == "se" && e.Regime == "pre_code" {
			n++
		}
	}
	if n == 0 {
		t.Fatal("no Karnataka S&E register applies in Sep 2026")
	}
}
