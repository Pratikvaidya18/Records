package compliance

import (
	"strings"
	"testing"

	"interim-registers/workforce"
)

// TestEstTypeSplit: an empty establishment-type list is not "apply to every
// location". Type-specific acts follow the location type; shared acts stay
// applicable to both a factory and a shop.
func TestEstTypeSplit(t *testing.T) {
	e := eng_(t)
	lib := fakeLib{
		{ID: "ka-factories", ActCode: "factories", State: "Karnataka", FormCode: "Form 1", Title: "Factory register", Regime: "pre_code", Kind: "register", ValidTo: "2025-11-20"},
		{ID: "ka-se", ActCode: "se", State: "Karnataka", FormCode: "Form T", Title: "Shop register", Regime: "pre_code", Kind: "register", ValidTo: "2025-11-20"},
		{ID: "ka-pf", ActCode: "pf", State: "Karnataka", FormCode: "Form 5", Title: "PF register", Regime: "pre_code", Kind: "register", ValidTo: "2025-11-20"},
	}
	factory := workforce.Location{ID: "F", Name: "Plant (synthetic)", State: "Karnataka", EstablishmentTypes: []string{"factory"}}
	shop := workforce.Location{ID: "S", Name: "Shop (synthetic)", State: "Karnataka", EstablishmentTypes: []string{"shop"}}
	req := workforce.BundleRequest{PeriodFrom: "2024-09", PeriodTo: "2024-09"}

	fac := e.Resolve(lib, []workforce.Location{factory}, req)
	shp := e.Resolve(lib, []workforce.Location{shop}, req)
	if got := applicableIDs(fac); !sameIDs(got, "ka-factories", "ka-pf") {
		t.Fatalf("factory applicable = %v, want factories and pf (not se); all %+v", got, fac)
	}
	if got := applicableIDs(shp); !sameIDs(got, "ka-se", "ka-pf") {
		t.Fatalf("shop applicable = %v, want se and pf (not factories); all %+v", got, shp)
	}
	assertReason := func(items []workforce.Applicability, id, phrase string) {
		t.Helper()
		for _, a := range items {
			if a.FormatID == id {
				if a.State != "applicable" || !strings.Contains(a.Reason, phrase) {
					t.Errorf("%s: state %q reason %q, want applicable containing %q", id, a.State, a.Reason, phrase)
				}
				return
			}
		}
		t.Errorf("%s missing", id)
	}
	assertReason(fac, "ka-factories", "did not declare establishment types and was applied because the Act matches the location type")
	assertReason(fac, "ka-pf", "Establishment types were not declared on the format, so it is treated as shared")
	assertReason(shp, "ka-se", "did not declare establishment types and was applied because the Act matches the location type")
	assertReason(shp, "ka-pf", "treated as shared")
	for _, a := range append(fac, shp...) {
		if a.State == "insufficient_evidence" {
			t.Errorf("empty EstTypes must not be insufficient_evidence: %+v", a)
		}
	}
	// The factories format is not in the shop's set at all (not skipped into
	// insufficient_evidence). An explicit request says not_applicable.
	for _, a := range shp {
		if a.FormatID == "ka-factories" {
			t.Errorf("shop must not list the factories format: %+v", a)
		}
	}
	explicit := e.Resolve(lib, []workforce.Location{shop}, workforce.BundleRequest{PeriodFrom: "2024-09", PeriodTo: "2024-09", FormatIDs: []string{"ka-factories"}})
	if len(explicit) != 1 || explicit[0].State != "not_applicable" || explicit[0].Reason == "" {
		t.Fatalf("explicit factories format on a shop: %+v", explicit)
	}

	// Mizoram factory, pre-code, only a Central bonus format (types undeclared).
	// Do not invent a Mizoram factories register: the factories act is a gap.
	bonus := fakeLib{{ID: "bonus-central", ActCode: "bonus", State: "Central", FormCode: "Form C", Title: "Register of bonus", Regime: "pre_code", Kind: "register"}}
	mz := workforce.Location{ID: "MZ", Name: "Aizawl plant (synthetic)", State: "Mizoram", EstablishmentTypes: []string{"factory"}}
	items := e.Resolve(bonus, []workforce.Location{mz}, req)
	gotBonus, gotGap := false, false
	for _, a := range items {
		switch a.FormatID {
		case "bonus-central":
			gotBonus = a.State == "applicable" && strings.Contains(a.Reason, "treated as shared")
		case "format_not_supplied:factories:Mizoram":
			gotGap = a.State == "format_not_supplied"
		}
		if a.State == "applicable" && a.FormatID != "bonus-central" {
			t.Errorf("Mizoram factory must not be given an applicable register %s (%s)", a.FormatID, a.Reason)
		}
		if a.State == "applicable" && strings.Contains(strings.ToLower(a.Reason+a.FormatID), "factories") {
			t.Errorf("claimed a factories register: %+v", a)
		}
	}
	if !gotBonus || !gotGap {
		t.Fatalf("bonus applicable %v, factories gap %v; all %+v", gotBonus, gotGap, items)
	}

	// Labour Code period: a Central code_wages format with no types is shared.
	code := fakeLib{{ID: "cw-central", ActCode: "code_wages", State: "Central", FormCode: "Form I", Title: "Register of wages", Regime: "labour_code", Kind: "register"}}
	codeReq := workforce.BundleRequest{PeriodFrom: "2026-09", PeriodTo: "2026-09"}
	for _, loc := range []workforce.Location{factory, shop} {
		rows := e.Resolve(code, []workforce.Location{loc}, codeReq)
		ok := false
		for _, a := range rows {
			if a.FormatID == "cw-central" && a.State == "applicable" && strings.Contains(a.Reason, "treated as shared") {
				ok = true
			}
			if a.FormatID == "cw-central" && a.State == "insufficient_evidence" {
				t.Errorf("%s: code_wages left as insufficient_evidence: %s", loc.ID, a.Reason)
			}
		}
		if !ok {
			t.Errorf("%s: code_wages not applicable to both: %+v", loc.ID, rows)
		}
	}
}

// A north-east shop and a Jammu and Kashmir factory are not given a form the
// library does not hold. The gap is named. Nothing is invented.
func TestNorthEastAndJKGaps(t *testing.T) {
	e := eng_(t)
	lib := fakeLib{{ID: "bonus-central", ActCode: "bonus", State: "Central", FormCode: "Form C", Title: "Register of bonus", Regime: "pre_code", Kind: "register"}}
	req := workforce.BundleRequest{PeriodFrom: "2024-09", PeriodTo: "2024-09"}
	cases := []workforce.Location{
		{ID: "MZ", Name: "Aizawl shop (synthetic)", State: "Mizoram", EstablishmentTypes: []string{"shop"}},
		{ID: "JK", Name: "Srinagar plant (synthetic)", State: "Jammu and Kashmir", EstablishmentTypes: []string{"factory"}, AppropriateGovernment: "state"},
	}
	wantGap := map[string]string{"MZ": "format_not_supplied:se:Mizoram", "JK": "format_not_supplied:factories:Jammu and Kashmir"}
	for _, loc := range cases {
		items := e.Resolve(lib, []workforce.Location{loc}, req)
		gotGap := false
		for _, a := range items {
			if a.FormatID == "bonus-central" && a.State != "applicable" {
				t.Errorf("%s: shared bonus not applicable: %+v", loc.ID, a)
			}
			if a.FormatID == wantGap[loc.ID] && a.State == "format_not_supplied" {
				gotGap = true
			}
			if a.State == "applicable" && a.FormatID != "bonus-central" {
				t.Errorf("%s: invented an applicable format %+v", loc.ID, a)
			}
		}
		if !gotGap {
			t.Fatalf("%s: missing %s in %+v", loc.ID, wantGap[loc.ID], items)
		}
	}
}

func applicableIDs(items []workforce.Applicability) []string {
	var ids []string
	for _, a := range items {
		if a.State == "applicable" {
			ids = append(ids, a.FormatID)
		}
	}
	return ids
}

func sameIDs(got []string, want ...string) bool {
	if len(got) != len(want) {
		return false
	}
	seen := map[string]bool{}
	for _, id := range got {
		seen[id] = true
	}
	for _, id := range want {
		if !seen[id] {
			return false
		}
	}
	return true
}
