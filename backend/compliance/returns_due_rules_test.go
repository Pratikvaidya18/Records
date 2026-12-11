package compliance

import (
	"reflect"
	"strings"
	"testing"

	"interim-registers/workforce"
)

// TestDueRulesMatchLegacy proves the data-driven due rules give the same
// key, obligation, authority, act, states, provenance and due date as the
// hard-coded rules they replaced, for every wage month 2020-01..2032-12.
func TestDueRulesMatchLegacy(t *testing.T) {
	if len(dueRules) != len(legacyDueRules) {
		t.Fatalf("%d rules, legacy %d", len(dueRules), len(legacyDueRules))
	}
	periods := periodsBetween("2020-01", "2032-12")
	n := 0
	for i, r := range dueRules {
		l := legacyDueRules[i]
		if r.key != l.key || r.obligation != l.obligation || r.authority != l.authority || r.act != l.act ||
			!reflect.DeepEqual(r.states, l.states) || !reflect.DeepEqual(r.prov, l.prov) {
			t.Errorf("rule %d: got %+v want %+v", i, r, l)
		}
		for _, p := range periods {
			gd, gok := r.due(p)
			ld, lok := l.due(p)
			if gd != ld || gok != lok {
				t.Errorf("%s %s: got (%q,%v) want (%q,%v)", r.key, p, gd, gok, ld, lok)
			}
			n++
		}
	}
	var lu []unsupportedRule
	for _, u := range legacyUnsupportedRules {
		lu = append(lu, unsupportedRule{states: u.states, obligation: u.obligation, reason: u.reason})
	}
	if !reflect.DeepEqual(dueData.unsupported, lu) {
		t.Errorf("unsupported rules changed")
	}
	if !reflect.DeepEqual(dueData.researched, legacyResearchedStates) {
		t.Errorf("researched states changed: %v", dueData.researched)
	}
	t.Logf("%d rule×period dates identical", n)
}

// TestReturnsCalendarUnchangedSample: the calendar for a sample of states is
// identical to one built from the legacy rules.
func TestReturnsCalendarUnchangedSample(t *testing.T) {
	e := MustNew()
	locs := []workforce.Location{{ID: "L1", Name: "KA", State: "Karnataka"}, {ID: "L2", Name: "MH", State: "Maharashtra"},
		{ID: "L3", Name: "TN", State: "Tamil Nadu"}, {ID: "L4", Name: "GJ", State: "Gujarat"}, {ID: "L5", Name: "HR", State: "Haryana"}, {ID: "L6", Name: "DL", State: "Delhi"}}
	gotI, gotU := e.ReturnsCalendar(locs, "2024-01", "2027-12", "2026-12-11")
	saved := dueData
	defer func() { dueData, dueRules = saved, saved.rules }()
	legacy := &dueRulesData{rules: legacyDueRules, researched: legacyResearchedStates}
	for _, u := range legacyUnsupportedRules {
		legacy.unsupported = append(legacy.unsupported, unsupportedRule{states: u.states, obligation: u.obligation, reason: u.reason})
	}
	legacy.notResearched.Obligations = []string{"Professional tax", "Labour welfare fund"}
	legacy.notResearched.Reason = "Not yet researched for {state} from public sources; any rule from the owner's pack is listed as an owner_pack_rule item."
	dueData, dueRules = legacy, legacy.rules
	wantI, wantU := e.ReturnsCalendar(locs, "2024-01", "2027-12", "2026-12-11")
	if !reflect.DeepEqual(gotI, wantI) || !reflect.DeepEqual(gotU, wantU) {
		t.Fatalf("calendar differs: %d/%d items, %d/%d unsupported", len(gotI), len(wantI), len(gotU), len(wantU))
	}
	if len(gotI) == 0 {
		t.Fatal("empty sample")
	}
}

// TestDueRulesReadFromData proves a due date comes from the data file: a
// changed day or cut-over in the JSON changes the computed date.
func TestDueRulesReadFromData(t *testing.T) {
	b := strings.Replace(string(dueRulesJSON), `"period_from": "2026-02"`, `"period_from": "2026-05"`, 1)
	d, err := parseDueRules([]byte(b))
	if err != nil {
		t.Fatal(err)
	}
	var pt dueRule
	for _, r := range d.rules {
		if r.key == "pt_maharashtra" {
			pt = r
		}
	}
	if got, _ := pt.due("2026-03"); got != "2026-04-30" {
		t.Errorf("MH PT March 2026 with cut-over moved to May = %s, want end of next month", got)
	}
	if got, _ := pt.due("2026-05"); got != "2026-06-15" {
		t.Errorf("MH PT May 2026 = %s", got)
	}
	for _, bad := range []string{`{"version":1,"rules":[]}`,
		`{"version":1,"rules":[{"key":"x","schedule":[{}]}]}`,
		`{"version":1,"rules":[{"key":"x","schedule":[{"due_fixed":{"month_day":"13-40"}}]}]}`,
		`{"version":1,"rules":[{"key":"x","schedule":[{"cycle_start_before":"2025-11-21","due":[{"days":1}]}]}]}`} {
		if _, err := parseDueRules([]byte(bad)); err == nil {
			t.Errorf("accepted %s", bad)
		}
	}
}
