package compliance

import (
	"reflect"
	"testing"

	"interim-registers/workforce"
)

// TestStateBoundRulesScopeFromCatalogue locks the state bindings that used
// to be Go literals (STAT-103..107) to the catalogue values, so the move to
// data changed nothing.
func TestStateBoundRulesScopeFromCatalogue(t *testing.T) {
	want := map[string][]string{
		"STAT-103": {"Maharashtra"}, "STAT-104": {"Karnataka"}, "STAT-105": {"Maharashtra"},
		"STAT-106": {"Karnataka"}, "STAT-107": {"Maharashtra"},
	}
	for id, w := range want {
		r := ruleByID[id]
		if r == nil {
			t.Fatalf("%s missing from catalogue", id)
		}
		if got := ruleStateScope(r); !reflect.DeepEqual(got, w) {
			t.Errorf("%s state scope %v, want %v", id, got, w)
		}
	}
	r := &Rule{AppliesWhen: map[string]any{"state_scope": " Maharashtra | Goa,Kerala "}}
	if got := ruleStateScope(r); !reflect.DeepEqual(got, []string{"Maharashtra", "Goa", "Kerala"}) {
		t.Errorf("multi-state scope parsed as %v", got)
	}
	if ruleInStateScope(&Rule{}, "Maharashtra") || ruleInStateScope(nil, "Maharashtra") {
		t.Error("an empty scope must bind no state")
	}
}

// TestZoneRuleReadsStateFromCatalogue proves STAT-104 follows its catalogue
// state_scope: rebinding it in the data moves the check to another state
// with no code change.
func TestZoneRuleReadsStateFromCatalogue(t *testing.T) {
	r := ruleByID["STAT-104"]
	saved := r.AppliesWhen
	defer func() { r.AppliesWhen = saved }()

	blankZone := func(state string) workforce.RuleOutcome {
		f := rcRBase()
		f.l().State = state
		f.l().MWZone = ""
		return rcRuleOutcome(f.run(t), "STAT-104")
	}
	if o := blankZone("Karnataka"); o.Status != workforce.RuleFailed {
		t.Fatalf("baseline: KA blank zone status %s, want failed", o.Status)
	}
	aw := map[string]any{}
	for k, v := range saved {
		aw[k] = v
	}
	aw["state_scope"] = "Gujarat"
	r.AppliesWhen = aw
	if o := blankZone("Karnataka"); o.Status == workforce.RuleFailed {
		t.Errorf("KA still checked after the catalogue rebound STAT-104 to Gujarat")
	}
	if o := blankZone("Gujarat"); o.Status != workforce.RuleFailed {
		t.Errorf("Gujarat blank zone status %s after rebinding, want failed", o.Status)
	}
}
