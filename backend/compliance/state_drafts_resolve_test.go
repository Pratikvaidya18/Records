package compliance

import (
	"strings"
	"testing"

	"interim-registers/library"
	"interim-registers/workforce"
)

// Owner instruction, 14 Dec 2026: registers follow each state's Labour Code
// rules even while those rules are drafts (or final but not yet in force).
// The checked state sheets are listed in library/state_drafts.v1.json.

func allTypes(state string) workforce.Location {
	return workforce.Location{ID: "L-" + state, Name: state + " site (synthetic)", State: state, EstablishmentTypes: []string{"shop", "commercial", "factory"}}
}

// Maharashtra Code on Wages: final rules in force only from 2026-11-05; the
// draft was published on 2026-04-28. Sep 2026 prints the Maharashtra Forms
// I, IV, IX and V "as per state rules not yet in force" in place of the
// Central forms; Apr 2026 (before the draft) stays Central.
func TestStateDraftMaharashtraWagesBeforeFinal(t *testing.T) {
	mh := workforce.Location{ID: "L-MH", Name: "Pune plant (synthetic)", State: "Maharashtra", EstablishmentTypes: []string{"factory"}}
	forms := []string{"i-employee-register", "iv-register-of-wages-overtime-advances-fine", "ix-attendance-register-cum-muster-roll", "v-wage-slip"}
	m, _ := resolveOne(t, mh, "2026-09")
	for _, f := range forms {
		id := "karma-lc-maharashtra-code-wages-" + f
		if a := m[id]; a.State != "applicable" || !strings.HasPrefix(a.Reason, StatePendingBasis+": Maharashtra Wage Rules") || !strings.Contains(a.Reason, "COW-0126") {
			t.Errorf("MH %s Sep 2026: %+v", f, a)
		}
		if a, ok := m["karma-lc-central-code-wages-"+f]; ok && (a.State == "applicable" || !strings.HasPrefix(a.Reason, "Central format not used: Maharashtra code_wages")) {
			t.Errorf("Central %s beside the Maharashtra sheet: %+v", f, a)
		}
	}
	if a := m["karma-lc-maharashtra-code-wages-vii-register-of-attendance-wages-etc"]; a.State == "applicable" {
		t.Errorf("MH Form VII (not the draft's register) used: %+v", a)
	}
	m, _ = resolveOne(t, mh, "2026-04")
	for _, f := range forms {
		if a := m["karma-lc-central-code-wages-"+f]; a.State != "applicable" || !strings.HasPrefix(a.Reason, FallbackReason) || !strings.Contains(a.Reason, "published only on 2026-04-28") {
			t.Errorf("Central %s Apr 2026: %+v", f, a)
		}
		if a := m["karma-lc-maharashtra-code-wages-"+f]; a.State == "applicable" {
			t.Errorf("MH %s before its draft: %+v", f, a)
		}
	}
}

// Ladakh OSH: the Gazette Form-19 leave register replaces the Central leave
// register; the old Ladakh "Form 19" sheet (accident columns) is not used; the
// Central OSH registers with no Ladakh counterpart stay as the fallback.
func TestStateDraftLadakhLeaveRegister(t *testing.T) {
	m, lib := resolveOne(t, allTypes("Ladakh"), "2026-10")
	const (
		la19  = "karma-lc-ladakh-code-oshwc-19-leave-with-wages-register-gazette"
		old19 = "karma-lc-ladakh-code-oshwc-19-leave-with-wages-register"
		cXX   = "karma-lc-central-code-oshwc-xx-register-for-leave-with-wages"
		cXIII = "karma-lc-central-code-oshwc-xiii-employee-register"
	)
	if a := m[la19]; a.State != "applicable" || !strings.HasPrefix(a.Reason, StatePendingBasis+": ") {
		t.Errorf("Ladakh Form-19: %+v", a)
	}
	if a := m[old19]; a.State == "applicable" {
		t.Errorf("old Ladakh Form 19 used: %+v", a)
	}
	if a, ok := m[cXX]; ok && a.State == "applicable" {
		t.Errorf("Central leave register beside Ladakh Form-19: %+v", a)
	}
	if a := m[cXIII]; a.State != "applicable" || !strings.HasPrefix(a.Reason, FallbackReason+": Ladakh code_oshwc has no sheet for a employee register") && !strings.HasPrefix(a.Reason, FallbackReason+": Ladakh code_oshwc has no sheet for") {
		t.Errorf("Central OSH XIII: %+v", a)
	}
	e := entry(t, lib, la19)
	if e.StateDraft == nil || e.StateDraft.Notification == "" || e.StateDraft.SourceURL == "" || len(e.Columns) < 13 {
		t.Errorf("Ladakh Form-19 entry: draft %+v, %d columns", e.StateDraft, len(e.Columns))
	}
}

// Every sheet listed for use prints as per the state's rules for a site in
// that state once its rules are published (Jan 2027: draft, not-yet-in-force
// or, where they came into force, final), and each is printable from data.
func TestStateDraftEverySheetUsed(t *testing.T) {
	lib := realLib(t)
	n, waiting := 0, 0
	sets, err := library.StateDraftSets()
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range sets {
		for _, u := range s.Use {
			e := entry(t, lib, u.ID)
			if e.StateDraft == nil || e.StateDraft.Published == "" || (e.Preferred != nil && !*e.Preferred) {
				t.Errorf("%s: not a usable draft sheet (%+v)", u.ID, e.StateDraft)
				continue
			}
			if !printableFromData(e) {
				// No data binding yet (AI-R-01): the Central sheet stays until the
				// sheet's bindings land, then it switches over by itself.
				waiting++
				continue
			}
			var a workforce.Applicability
			for _, x := range eng_(t).Resolve(lib, []workforce.Location{allTypes(e.State)}, workforce.BundleRequest{PeriodFrom: "2027-01", PeriodTo: "2027-01"}) {
				if x.FormatID == u.ID {
					a = x
				}
			}
			ok := a.State == "applicable" && (strings.HasPrefix(a.Reason, StateDraftBasis+": ") || strings.HasPrefix(a.Reason, StatePendingBasis+": ") || strings.HasPrefix(a.Reason, "State final: "))
			if !ok {
				t.Errorf("%s %s %s: %+v", e.State, e.ActCode, u.ID, a)
			}
			n++
		}
	}
	if n < 45 || waiting > 10 {
		t.Errorf("%d sheets used, %d waiting for data bindings", n, waiting)
	}
	t.Logf("%d sheets used as per the state's rules, %d waiting for data bindings", n, waiting)
}

// A sheet with no data binding never replaces a Central sheet.
func TestStateDraftUnprintableSheetStaysCentral(t *testing.T) {
	yes := true
	f := workforce.FormatEntry{ID: "x", State: "Karnataka", ActCode: "code_ss", Preferred: &yes,
		StateDraft: &workforce.StateDraftRef{Status: "draft", Published: "2026-01-29", Notification: "n", SourceURL: "u"},
		Columns:    []workforce.Column{{Label: "Sl", Binding: "calc.serial"}, {Label: "Remarks", Binding: "blank_by_design"}, {Label: "Signature", Binding: "sign.employer"}}}
	if printableFromData(f) || draftCandidate(f) {
		t.Fatal("unbound sheet treated as printable")
	}
	f.Columns = append(f.Columns, workforce.Column{Label: "Name", Binding: "emp.name"})
	if !draftSheet(f, "2026-02-01") || draftSheet(f, "2026-01-01") {
		t.Fatal("bound sheet gating by publication date")
	}
}

// Central sphere: where the Central Government is the appropriate government,
// the Central Code formats apply, not the state's draft sheets.
func TestStateDraftCentralSphereStaysCentral(t *testing.T) {
	lib := realLib(t)
	sets, err := library.StateDraftSets()
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range sets {
		if s.ActCode != scopeSphereCode || len(s.Use) == 0 {
			continue
		}
		loc := allTypes(s.State)
		loc.AppropriateGovernment = "central"
		for _, a := range eng_(t).Resolve(lib, []workforce.Location{loc}, workforce.BundleRequest{PeriodFrom: "2026-10", PeriodTo: "2026-10"}) {
			for _, u := range s.Use {
				if a.FormatID == u.ID && a.State == "applicable" {
					t.Errorf("%s used at a central-sphere site: %s", u.ID, a.Reason)
				}
			}
		}
		return
	}
	t.Skip("no draft set for the sphere Code")
}
