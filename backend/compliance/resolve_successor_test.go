package compliance

import (
	"sort"
	"strings"
	"testing"

	"interim-registers/workforce"
)

// oldActs are the repealed Acts the Flexability user ticked (RB-71): CLRA, ER, MB, Bonus.
var oldActs = []string{"clra", "er", "mb", "bonus"}

func contractorSiteEveryState(t *testing.T) (workforce.Library, []workforce.Location) {
	t.Helper()
	lib := realLib(t)
	seen := map[string]bool{}
	var states []string
	for _, f := range lib.All() {
		if f.State != "Central" && !seen[f.State] {
			seen[f.State] = true
			states = append(states, f.State)
		}
	}
	var locs []workforce.Location
	for i, s := range states {
		locs = append(locs, workforce.Location{ID: "L" + string(rune('A'+i/26)) + string(rune('A'+i%26)), OrgID: "o", Name: s + " site", State: s,
			EstablishmentTypes: []string{"contractor_site"}, PrincipalEmployer: "Principal Ltd", Contractor: "Contractor Pvt Ltd"})
	}
	if len(locs) < 25 {
		t.Fatalf("expected the library to cover every state, got %d", len(locs))
	}
	return lib, locs
}

// A repealed Act ticked for a Labour Code month selects the Code that replaced
// it: every contractor_site state gets applicable formats, none of them an
// old-law format, and the reason says the Code replaced the ticked Act.
func TestRepealedActTickedInCodeMonthServesSuccessorCode(t *testing.T) {
	lib, locs := contractorSiteEveryState(t)
	items := eng_(t).Resolve(lib, locs, workforce.BundleRequest{PeriodFrom: "2026-10", PeriodTo: "2026-10", ActCodes: oldActs})
	app := map[string]map[string]int{} // location -> Code act -> applicable count
	for _, a := range items {
		if strings.HasPrefix(a.FormatID, "format_not_supplied:") {
			// Only a state's missing register form (format_not_supplied:<code>:<state>:<kind>, D-015) may be reported; a Code reported
			// "not in library" would be the old bug.
			if strings.Count(a.FormatID, ":") != 3 || strings.Contains(a.Reason, "not in library") {
				t.Errorf("%s: unexpected format_not_supplied %s: %s", a.LocationID, a.FormatID, a.Reason)
			}
			continue
		}
		if a.State != "applicable" {
			continue
		}
		f, ok := lib.Get(a.FormatID)
		if !ok {
			t.Fatalf("unknown format %s", a.FormatID)
		}
		if f.Regime != RegimeLabourCode {
			t.Errorf("%s: old-law format %s (%s) applicable for 2026-10", a.LocationID, f.ID, f.ActCode)
		}
		if app[a.LocationID] == nil {
			app[a.LocationID] = map[string]int{}
		}
		app[a.LocationID][f.ActCode]++
		if !strings.Contains(a.Reason, "repealed and replaced by the") || !strings.Contains(a.Reason, "the whole") {
			t.Errorf("%s: reason does not say the Code replaced the ticked Act: %s", a.FormatID, a.Reason)
		}
	}
	for _, l := range locs {
		m := app[l.ID]
		if len(m) == 0 {
			t.Errorf("%s (%s): no applicable format for old Acts in Oct 2026", l.ID, l.State)
			continue
		}
		for _, c := range []string{"code_oshwc", "code_wages", "code_ss"} { // CLRA, ER+Bonus, MB
			if m[c] == 0 {
				t.Errorf("%s: no applicable %s format", l.State, c)
			}
		}
		if m["code_ir"] != 0 {
			t.Errorf("%s: code_ir was not selected by any ticked Act but %d format(s) applied", l.State, m["code_ir"])
		}
	}
	// the north-east and hill states that had no state pre-code formats
	for _, st := range []string{"Nagaland", "Sikkim", "Uttarakhand", "Mizoram", "Manipur", "Arunachal Pradesh", "Meghalaya", "Tripura"} {
		found := false
		for _, l := range locs {
			if l.State == st {
				found = true
				if len(app[l.ID]) == 0 {
					t.Errorf("%s: nothing applicable", st)
				}
			}
		}
		if !found {
			t.Errorf("%s is not in the library's states", st)
		}
	}
}

// Naming the Code directly gives the same formats as ticking the repealed Acts,
// and carries no "replaced" note.
func TestRepealedActSelectionEqualsSuccessorSelection(t *testing.T) {
	lib, locs := contractorSiteEveryState(t)
	e := eng_(t)
	old := e.Resolve(lib, locs, workforce.BundleRequest{PeriodFrom: "2026-10", PeriodTo: "2026-10", ActCodes: oldActs})
	code := e.Resolve(lib, locs, workforce.BundleRequest{PeriodFrom: "2026-10", PeriodTo: "2026-10", ActCodes: []string{"code_oshwc", "code_wages", "code_ss"}})
	key := func(items []workforce.Applicability) map[string]bool {
		m := map[string]bool{}
		for _, a := range items {
			if a.State == "applicable" {
				m[a.LocationID+"|"+a.FormatID] = true
			}
		}
		return m
	}
	ko, kc := key(old), key(code)
	if len(ko) == 0 || len(ko) != len(kc) {
		t.Fatalf("old-act selection %d applicable vs successor-code selection %d", len(ko), len(kc))
	}
	for k := range ko {
		if !kc[k] {
			t.Errorf("%s applicable only via old Acts", k)
		}
	}
	for _, a := range code {
		if a.State == "applicable" && strings.Contains(a.Reason, "repealed and replaced by the") {
			t.Errorf("Code ticked directly must not carry the successor note: %s", a.Reason)
		}
	}
}

// A month before the Labour Codes still serves the old-law formats for the
// ticked Acts, and the successor Codes stay out of it.
func TestRepealedActsInOldLawMonthStayOldLaw(t *testing.T) {
	lib, locs := contractorSiteEveryState(t)
	items := eng_(t).Resolve(lib, locs, workforce.BundleRequest{PeriodFrom: "2025-10", PeriodTo: "2025-10", ActCodes: oldActs})
	n := 0
	for _, a := range items {
		if a.State != "applicable" {
			continue
		}
		f, _ := lib.Get(a.FormatID)
		if f.Regime == RegimeLabourCode {
			t.Errorf("%s: Labour Code format %s applicable for 2025-10", a.LocationID, f.ID)
		}
		if !contains(oldActs, f.ActCode) {
			t.Errorf("%s: act %s was not ticked", a.LocationID, f.ActCode)
		}
		if strings.Contains(a.Reason, "repealed and replaced by the") {
			t.Errorf("old-law month carries the successor note: %s", a.Reason)
		}
		n++
	}
	if n == 0 {
		t.Fatal("no old-law format applicable for 2025-10")
	}
}

// A successor Code that is filtered out by the request is not reported as
// "not in library" when the library does hold it.
func TestSuccessorGapReasonDoesNotClaimMissingLibrary(t *testing.T) {
	lib := realLib(t)
	loc := workforce.Location{ID: "L1", OrgID: "o", Name: "Mumbai", State: "Maharashtra", EstablishmentTypes: []string{"contractor_site"}}
	// the PF inspection preset keeps clra's old formats out and leaves the Code out too
	items := eng_(t).Resolve(lib, []workforce.Location{loc}, workforce.BundleRequest{PeriodFrom: "2026-10", PeriodTo: "2026-10", ActCodes: []string{"clra"}, Inspection: "pf"})
	for _, a := range items {
		if strings.HasPrefix(a.FormatID, "format_not_supplied:code_") && strings.Contains(a.Reason, "not in library") {
			t.Errorf("claims the Code is not in the library although it is: %s", a.Reason)
		}
	}
}

// RB-71 guard: every Act code that has old-law (pre_code) formats in the library
// is either an Act the Labour Codes do not repeal or is mapped to the Code(s)
// that replaced it. A new Act added to the library without either fails here
// instead of silently vanishing for a month after 21-11-2025.
func TestEveryOldLawActIsContinuingOrHasSuccessor(t *testing.T) {
	lib := realLib(t)
	seen := map[string]int{}
	for _, f := range lib.All() {
		if f.Regime == RegimePreCode {
			seen[f.ActCode]++
		}
	}
	if len(seen) < 10 {
		t.Fatalf("library has only %d old-law act codes", len(seen))
	}
	acts := make([]string, 0, len(seen))
	for act := range seen {
		acts = append(acts, act)
	}
	sort.Strings(acts)
	for _, act := range acts { // the classification of every old-law act code, printed with go test -v
		switch {
		case continuingActs[act]:
			t.Logf("GUARD %-12s %3d old-law formats  STILL IN FORCE (not repealed by the Codes)", act, seen[act])
		case len(successorsOf(act)) > 0:
			t.Logf("GUARD %-12s %3d old-law formats  REPEALED/SUPERSEDED -> %s", act, seen[act], strings.Join(successorsOf(act), " + "))
		default:
			t.Logf("GUARD %-12s %3d old-law formats  UNCLASSIFIED", act, seen[act])
		}
	}
	for act, n := range seen {
		cont, succ := continuingActs[act], len(successorsOf(act)) > 0
		if !cont && !succ {
			t.Errorf("act %q (%d old-law formats) is neither in continuingActs nor mapped by successorOf", act, n)
		}
		if cont && succ {
			t.Errorf("act %q is both continuing and mapped to a successor Code", act)
		}
	}
	for act, cs := range successorOf {
		for _, c := range cs {
			if !codeActs[c] {
				t.Errorf("successor %q of %q is not a Labour Code act", c, act)
			}
		}
	}
	for _, a := range []string{"apprentices", "clpra", "se", "pt", "lwf"} {
		if !continuingActs[a] {
			t.Errorf("%s is not repealed by the Codes and must be continuing", a)
		}
	}
	if got := successorOf["eecnv"]; len(got) != 1 || got[0] != "code_ss" {
		t.Errorf("eecnv (SS Code s.164) -> %v", got)
	}
}

// Ticking eoc (Ease of Compliance registers) or eecnv for a Code month brings in
// the Code(s) that replaced them, with the reason; apprentices and clpra stay in
// use after the Codes.
func TestEocEecnvApprenticesClpraInCodeMonth(t *testing.T) {
	lib, locs := contractorSiteEveryState(t)
	e := eng_(t)
	app := func(acts ...string) map[string][]workforce.Applicability {
		out := map[string][]workforce.Applicability{}
		for _, a := range e.Resolve(lib, locs, workforce.BundleRequest{PeriodFrom: "2026-10", PeriodTo: "2026-10", ActCodes: acts}) {
			if a.State == "applicable" {
				f, _ := lib.Get(a.FormatID)
				out[f.ActCode] = append(out[f.ActCode], a)
			}
		}
		return out
	}
	got := app("eoc")
	for _, c := range []string{"code_wages", "code_oshwc"} {
		if len(got[c]) == 0 {
			t.Errorf("eoc ticked: no %s format", c)
		}
	}
	if len(got["code_ss"]) != 0 {
		t.Errorf("eoc must not bring in code_ss, got %d", len(got["code_ss"]))
	}
	for _, a := range got["code_wages"] {
		if !strings.Contains(a.Reason, "Ease of Compliance") || !strings.Contains(a.Reason, "the whole") {
			t.Errorf("eoc reason: %s", a.Reason)
			break
		}
	}
	if len(app("eecnv")["code_ss"]) == 0 {
		t.Error("eecnv ticked: no code_ss format")
	}
	for _, act := range []string{"apprentices", "clpra"} {
		g := app(act)[act]
		if len(g) != len(locs) {
			t.Errorf("%s: applicable at %d of %d locations in Oct 2026", act, len(g), len(locs))
			continue
		}
		if !strings.HasPrefix(g[0].Reason, "Continuing Central Act") {
			t.Errorf("%s reason: %s", act, g[0].Reason)
		}
	}
}

// A request that loses every format silently (here: a central-sphere site with
// the Act filter set to an Act none of whose formats can apply) gets a reason row
// instead of an empty list (CLRA-03).
func TestNothingAppliesGivesReason(t *testing.T) {
	lib := realLib(t)
	loc := workforce.Location{ID: "L1", OrgID: "o", Name: "Mumbai central", State: "Maharashtra", EstablishmentTypes: []string{"contractor_site"}, AppropriateGovernment: "central"}
	items := eng_(t).Resolve(lib, []workforce.Location{loc}, workforce.BundleRequest{PeriodFrom: "2026-10", PeriodTo: "2026-10", ActCodes: []string{"pf"}, Inspection: "labour"})
	for _, a := range items {
		if a.State == "applicable" {
			t.Skip("something applies; the nothing-applies row is not needed")
		}
	}
	if len(items) == 0 {
		t.Fatal("no applicable format and no reason row")
	}
	for _, a := range items {
		if strings.TrimSpace(a.Reason) == "" {
			t.Errorf("empty reason: %+v", a)
		}
	}
}

// A central-sphere contractor site ticking CLRA for Oct 2026 gets the Central OSH formats (CLRA-03).
func TestCentralSphereContractorSiteClraOctober2026(t *testing.T) {
	lib := realLib(t)
	loc := workforce.Location{ID: "L1", OrgID: "o", Name: "Mumbai bank site", State: "Maharashtra", EstablishmentTypes: []string{"contractor_site"}, AppropriateGovernment: "central"}
	items := eng_(t).Resolve(lib, []workforce.Location{loc}, workforce.BundleRequest{PeriodFrom: "2026-10", PeriodTo: "2026-10", ActCodes: []string{"clra"}})
	n := 0
	for _, a := range items {
		if a.State == "applicable" {
			f, _ := lib.Get(a.FormatID)
			if f.ActCode != "code_oshwc" || f.State != "Central" {
				t.Errorf("unexpected %s %s", f.State, f.ActCode)
			}
			n++
		}
	}
	if n == 0 {
		t.Fatalf("central-sphere site got nothing: %+v", items)
	}
}

// ISMW formats name the missing establishment type (CLRA-05).
func TestIsmwReasonNamesTheTypeNeeded(t *testing.T) {
	lib := realLib(t)
	loc := workforce.Location{ID: "L1", OrgID: "o", Name: "Pune site", State: "Maharashtra", EstablishmentTypes: []string{"contractor_site"}, AppropriateGovernment: "central"}
	var ids []string
	for _, f := range lib.All() {
		if f.ActCode == "ismw" {
			ids = append(ids, f.ID)
		}
	}
	items := eng_(t).Resolve(lib, []workforce.Location{loc}, workforce.BundleRequest{PeriodFrom: "2025-10", PeriodTo: "2025-10", FormatIDs: ids})
	seen := false
	for _, a := range items {
		if a.State == "not_applicable" && strings.Contains(a.Reason, "ismw") {
			seen = true
			if strings.Contains(a.Reason, "Format applies to contractor_site") {
				t.Errorf("misleading ISMW reason: %s", a.Reason)
			}
		}
	}
	if !seen {
		t.Errorf("no ISMW reason naming the ismw type: %+v", items)
	}
}

// A state whose final Code sheets lack a register kind is told so, and no
// Central form takes its place (D-015); Rajasthan covers every kind itself.
func TestStateFinalMissingRegisterKindIsReported(t *testing.T) {
	lib := realLib(t)
	e := eng_(t)
	run := func(state string) (central, gaps int) {
		loc := workforce.Location{ID: "L1", OrgID: "o", Name: state + " site", State: state, EstablishmentTypes: []string{"contractor_site"}}
		for _, a := range e.Resolve(lib, []workforce.Location{loc}, workforce.BundleRequest{PeriodFrom: "2026-10", PeriodTo: "2026-10", ActCodes: []string{"code_oshwc"}}) {
			if strings.HasPrefix(a.FormatID, "format_not_supplied:code_oshwc:") {
				gaps++
				if !strings.Contains(a.Reason, "must be added to the library") {
					t.Errorf("%s: %s", state, a.Reason)
				}
			}
			if a.State == "applicable" {
				if f, _ := lib.Get(a.FormatID); f.State == "Central" {
					central++
				}
			}
		}
		return
	}
	if c, g := run("Uttar Pradesh"); c != 0 || g < 4 {
		t.Errorf("Uttar Pradesh: central %d gaps %d", c, g)
	}
	if c, g := run("Rajasthan"); c != 0 || g != 0 {
		t.Errorf("Rajasthan: central %d gaps %d", c, g)
	}
}

// CLRA-07: ticking Shops & Establishments for a site typed only contractor_site
// used to return no row at all. Matching is unchanged; the user now gets one
// not_applicable row per location, period and Act that names the types needed.
func TestSEOnContractorSiteExplainsTheEstablishmentType(t *testing.T) {
	lib, locs := contractorSiteEveryState(t)
	e := eng_(t)
	for _, per := range []string{"2025-10", "2026-10"} {
		items := e.Resolve(lib, locs, workforce.BundleRequest{PeriodFrom: per, PeriodTo: per, ActCodes: []string{"se"}})
		rows := map[string][]workforce.Applicability{}
		for _, a := range items {
			if a.State == "applicable" {
				t.Fatalf("%s: matching changed: contractor_site-only location %s got an applicable S&E format", per, a.LocationID)
			}
			rows[a.LocationID] = append(rows[a.LocationID], a)
		}
		seStates := map[string]bool{}
		for _, f := range lib.All() {
			if f.ActCode == "se" {
				seStates[f.State] = true
			}
		}
		for _, l := range locs {
			rs := rows[l.ID]
			if !seStates[l.State] {
				continue
			}
			if len(rs) != 1 {
				t.Fatalf("%s %s: want exactly one row, got %+v", per, l.State, rs)
			}
			r := rs[0]
			if r.State != "not_applicable" || !strings.Contains(r.Reason, "Shops & Establishments formats apply to") ||
				!strings.Contains(r.Reason, "shop/commercial") || !strings.Contains(r.Reason, "contractor_site") || !strings.Contains(r.Reason, "add 'commercial'") {
				t.Errorf("%s %s: reason %q", per, l.State, r.Reason)
			}
		}
	}
	// Adding 'commercial' brings the S&E formats back and the explanation goes away.
	for i := range locs {
		locs[i].EstablishmentTypes = []string{"contractor_site", "commercial"}
	}
	items := e.Resolve(lib, locs, workforce.BundleRequest{PeriodFrom: "2026-10", PeriodTo: "2026-10", ActCodes: []string{"se"}})
	app := 0
	for _, a := range items {
		if strings.HasPrefix(a.FormatID, "not_applicable_type:") {
			t.Errorf("explanation row still present for %s: %+v", a.LocationID, a)
		}
		if a.State == "applicable" {
			app++
		}
	}
	if app == 0 {
		t.Fatalf("no S&E formats applicable once the site is also commercial")
	}
	// An Act that is not ticked never produces the row.
	items = e.Resolve(lib, locs[:1], workforce.BundleRequest{PeriodFrom: "2026-10", PeriodTo: "2026-10"})
	for _, a := range items {
		if strings.HasPrefix(a.FormatID, "not_applicable_type:") {
			t.Errorf("row for an Act that was not ticked: %+v", a)
		}
	}
}

// CLRA-05: the ISMW reason names the one type that admits the formats, never
// "apply to contractor_site" for a location typed contractor_site.
func TestIsmwNotApplicableReasonNamesTypeIsmw(t *testing.T) {
	lib := realLib(t)
	e := eng_(t)
	for _, per := range []string{"2025-10", "2026-10"} {
		for _, ag := range []string{"central", "state"} {
			loc := workforce.Location{ID: "L1", OrgID: "o", Name: "Mumbai site", State: "Maharashtra", EstablishmentTypes: []string{"contractor_site"}, AppropriateGovernment: ag}
			items := e.Resolve(lib, []workforce.Location{loc}, workforce.BundleRequest{PeriodFrom: per, PeriodTo: per, ActCodes: []string{"ismw"}})
			if len(items) == 0 {
				t.Fatalf("%s %s: no row at all", per, ag)
			}
			for _, a := range items {
				if a.State == "applicable" && per == "2025-10" {
					t.Fatalf("%s %s: matching changed, ISMW applicable without the ismw type", per, ag)
				}
				// In a Labour Code month the ticked Act is served by the OSH Code (RB-71), which is not gated on the ismw type.
				if a.State != "not_applicable" || per != "2025-10" {
					continue
				}
				if !strings.Contains(a.Reason, "need the establishment type ismw") || !strings.Contains(a.Reason, "typed contractor_site") ||
					strings.Contains(a.Reason, "apply to contractor_site") {
					t.Errorf("%s %s: reason %q", per, ag, a.Reason)
				}
			}
		}
	}
	// With the ismw type the formats apply, and no explanation row remains.
	loc := workforce.Location{ID: "L1", OrgID: "o", Name: "Mumbai site", State: "Maharashtra", EstablishmentTypes: []string{"contractor_site", "ismw"}, AppropriateGovernment: "central"}
	items := e.Resolve(lib, []workforce.Location{loc}, workforce.BundleRequest{PeriodFrom: "2025-10", PeriodTo: "2025-10", ActCodes: []string{"ismw"}})
	n := 0
	for _, a := range items {
		if a.State == "applicable" {
			n++
		}
		if strings.HasPrefix(a.FormatID, "not_applicable_type:") {
			t.Errorf("explanation row with the ismw type present: %+v", a)
		}
	}
	if n == 0 {
		t.Fatal("ISMW formats did not apply to an ismw-typed location")
	}
}

// S&E has no successor Code: a state with no S&E format in the library must not
// be told to "tick the Code that replaced the Act"; a repealed Act still is.
func TestNoSuccessorHintForActsWithoutSuccessor(t *testing.T) {
	lib := realLib(t)
	e := eng_(t)
	have := map[string]bool{}
	for _, f := range lib.All() {
		if f.ActCode == "se" {
			have[f.State] = true
		}
	}
	state := ""
	for _, f := range lib.All() {
		if f.State != "Central" && !have[f.State] {
			state = f.State
			break
		}
	}
	if state == "" {
		t.Skip("every state has S&E formats")
	}
	loc := workforce.Location{ID: "L1", OrgID: "o", Name: state + " site", State: state, EstablishmentTypes: []string{"contractor_site", "commercial"}}
	items := e.Resolve(lib, []workforce.Location{loc}, workforce.BundleRequest{PeriodFrom: "2026-10", PeriodTo: "2026-10", ActCodes: []string{"se"}})
	if len(items) != 1 || items[0].State != "format_not_supplied" {
		t.Fatalf("want one format_not_supplied row, got %+v", items)
	}
	r := items[0].Reason
	if strings.Contains(r, "tick the Code that replaced") || strings.Contains(r, "leave the Acts empty") {
		t.Errorf("successor hint for an Act without a successor: %q", r)
	}
	for _, want := range []string{"library holds no format of these Acts for " + state, "Not repealed by the Labour Codes", "Shops & Establishments"} {
		if !strings.Contains(r, want) {
			t.Errorf("reason missing %q: %q", want, r)
		}
	}
	// A repealed Act with nothing applying keeps its hint, naming that Act only.
	cl := workforce.Location{ID: "L2", OrgID: "o", Name: "Mumbai central", State: "Maharashtra", EstablishmentTypes: []string{"contractor_site"}, AppropriateGovernment: "central"}
	for _, a := range e.Resolve(lib, []workforce.Location{cl}, workforce.BundleRequest{PeriodFrom: "2026-10", PeriodTo: "2026-10", ActCodes: []string{"pf"}, Inspection: "labour"}) {
		if a.State == "format_not_supplied" && strings.Contains(a.FormatID, "none") && !strings.Contains(a.Reason, "tick the Code that replaced EPF & MP Act") {
			t.Errorf("repealed Act lost its hint: %q", a.Reason)
		}
	}
}
