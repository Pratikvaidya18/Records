// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package compliance

import (
	"testing"

	"interim-registers/workforce"
)

func ruleFindings(rep workforce.ValidationReport, id string) []workforce.Finding {
	var out []workforce.Finding
	for _, f := range rep.Findings {
		if f.RuleID == id || f.Check == id {
			out = append(out, f)
		}
	}
	return out
}

func validateOverlay(t *testing.T, f *rfx, ov map[string]RuleOverlay) workforce.ValidationReport {
	t.Helper()
	e := eng_(t)
	if ov != nil {
		e = e.WithRuleOverlays(ov)
	}
	var c workforce.Compliance = e
	if f.masters != nil {
		c = e.WithMasters(*f.masters)
	}
	d := ds(f.emps, f.months...)
	d.Origin = "upload"
	d.Periods = f.periods
	return c.Validate(d, f.locs, f.scope, workforce.TierPlatinum)
}

// TestRuleOverlayInactive: an active=false overlay lists the rule and does
// not run it, same as Flags.Active false, and does not mutate the catalogue.
func TestRuleOverlayInactive(t *testing.T) {
	f := rcRBase()
	f.e(0).Name = ""
	base := validateOverlay(t, f, nil)
	if o := rcRuleOutcome(base, "INTE-002"); o.Status != workforce.RuleFailed {
		t.Fatalf("baseline INTE-002 status %s, want failed", o.Status)
	}
	if len(ruleFindings(base, "INTE-002")) == 0 {
		t.Fatal("baseline produced no INTE-002 finding")
	}

	cat, _ := RuleByID("INTE-002")
	off := false
	e := eng_(t)
	e2 := e.WithRuleOverlays(map[string]RuleOverlay{
		"INTE-002": {Active: &off, Title: "Name check suspended", EffectiveFrom: "2024-01-01", EffectiveTo: "2024-12-31"},
		"NO-SUCH":  {Title: "not a rule", Active: &off},
	})
	if e.ruleOverlay != nil {
		t.Fatal("WithRuleOverlays mutated the receiver")
	}
	if _, ok := e2.ruleOverlay["NO-SUCH"]; ok {
		t.Fatal("unknown rule id was kept")
	}
	off = true // caller's bool must not be aliased
	if e2.ruleOverlay["INTE-002"].Active == nil || *e2.ruleOverlay["INTE-002"].Active {
		t.Fatal("overlay active flag was aliased or not stored")
	}

	var c workforce.Compliance = e2
	if f.masters != nil {
		c = e2.WithMasters(*f.masters)
	}
	d := ds(f.emps, f.months...)
	d.Origin = "upload"
	rep := c.Validate(d, f.locs, nil, workforce.TierPlatinum)

	o := rcRuleOutcome(rep, "INTE-002")
	if o.Status != workforce.RuleInactive {
		t.Fatalf("INTE-002 status %s reason %q, want inactive", o.Status, o.Reason)
	}
	if o.Reason != "owner active_flag = N: listed, not run" {
		t.Fatalf("inactive reason %q", o.Reason)
	}
	if o.Title != "Name check suspended" || o.EffectiveFrom != "2024-01-01" || o.EffectiveTo != "2024-12-31" {
		t.Fatalf("outcome metadata %+v", o)
	}
	if o.Findings != 0 || o.Evaluations != 0 {
		t.Fatalf("inactive rule ran: %+v", o)
	}
	if fs := ruleFindings(rep, "INTE-002"); len(fs) != 0 {
		t.Fatalf("inactive rule produced findings: %+v", fs)
	}
	if len(rep.Rules) != len(ruleCat.Rules) {
		t.Fatalf("rule count %d, catalogue %d", len(rep.Rules), len(ruleCat.Rules))
	}
	for _, got := range rep.Rules {
		if got.ID == "NO-SUCH" {
			t.Fatal("unknown rule id appeared in the report")
		}
	}
	after, _ := RuleByID("INTE-002")
	if after.Title != cat.Title || after.Flags.Active != cat.Flags.Active || after.EffectiveTo != cat.EffectiveTo {
		t.Fatalf("catalogue mutated: %+v", after)
	}
	// the original engine still fails the rule
	again := validateOverlay(t, f, nil)
	if rcRuleOutcome(again, "INTE-002").Status != workforce.RuleFailed {
		t.Fatal("unscoped engine did not fail INTE-002")
	}
}

// TestRuleOverlayEffectiveTo: a month after EffectiveTo is outside the
// interval (recsFor) and that month does not fail the rule. A month inside
// the interval still fails. Outcomes show the overlay title and dates.
func TestRuleOverlayEffectiveTo(t *testing.T) {
	f := rcRBase()
	rcAtt(0, 3, "X")(f) // August 2026, outside a 2020 window
	base := validateOverlay(t, f, nil)
	if o := rcRuleOutcome(base, "DQ-008"); o.Status != workforce.RuleFailed {
		t.Fatalf("baseline DQ-008 status %s, want failed", o.Status)
	}
	var aug []workforce.Finding
	for _, finding := range ruleFindings(base, "DQ-008") {
		if finding.Period == "2026-08" {
			aug = append(aug, finding)
		}
	}
	if len(aug) == 0 {
		t.Fatal("baseline did not fail DQ-008 for 2026-08")
	}

	past := validateOverlay(t, f, map[string]RuleOverlay{
		"DQ-008": {EffectiveTo: "2020-12-31", Title: "Attendance codes (closed window)", FixHint: "Codes apply only through 2020."},
	})
	o := rcRuleOutcome(past, "DQ-008")
	if o.Status == workforce.RuleFailed {
		t.Fatalf("2026-08 still failed DQ-008: %+v findings %+v", o, ruleFindings(past, "DQ-008"))
	}
	if o.Title != "Attendance codes (closed window)" || o.EffectiveTo != "2020-12-31" {
		t.Fatalf("outcome metadata %+v", o)
	}
	for _, finding := range ruleFindings(past, "DQ-008") {
		if finding.Period == "2026-08" {
			t.Fatalf("overlay still failed 2026-08: %+v", finding)
		}
	}

	// June 2020 is inside the window; August 2026 is not.
	both := rcRBase()
	rcAtt(0, 3, "X")(both)
	june := both.addMonth("E1", "2020-06")
	june.Attendance[2] = "X"
	mixed := validateOverlay(t, both, map[string]RuleOverlay{
		"DQ-008": {EffectiveTo: "2020-12-31", Title: "Attendance codes (closed window)", FixHint: "Codes apply only through 2020.", Severity: "warning"},
	})
	o = rcRuleOutcome(mixed, "DQ-008")
	if o.EffectiveTo != "2020-12-31" || o.Title != "Attendance codes (closed window)" {
		t.Fatalf("mixed outcome metadata %+v", o)
	}
	var sawJune bool
	for _, finding := range ruleFindings(mixed, "DQ-008") {
		switch finding.Period {
		case "2026-08":
			t.Fatalf("in-window overlay still failed 2026-08: %+v", finding)
		case "2020-06":
			sawJune = true
			if finding.Severity != "warning" {
				t.Fatalf("severity overlay: got %s", finding.Severity)
			}
			if finding.EffectiveTo != "2020-12-31" {
				t.Fatalf("finding effective_to %q", finding.EffectiveTo)
			}
			if finding.Remedy != "Codes apply only through 2020." {
				t.Fatalf("fix hint %q", finding.Remedy)
			}
		}
	}
	if !sawJune {
		t.Fatal("month inside the interval did not fail DQ-008")
	}
	if o.Status != workforce.RuleFailed {
		t.Fatalf("in-window month should fail the rule, status %s", o.Status)
	}

	cat, _ := RuleByID("DQ-008")
	if cat.EffectiveTo != "" || cat.Title != "Attendance codes recognised" || cat.Severity != "error" {
		t.Fatalf("catalogue mutated: %+v", cat)
	}
}

// TestRuleOverlaySeverity ignores an empty or unknown severity and applies
// a recognised one. Unknown ids never add a rule.
func TestRuleOverlaySeverity(t *testing.T) {
	f := rcRBase()
	rcAtt(0, 3, "X")(f)

	bad := validateOverlay(t, f, map[string]RuleOverlay{
		"DQ-008": {Severity: "fatal", Title: "Attendance codes recognised"},
	})
	fs := ruleFindings(bad, "DQ-008")
	if len(fs) == 0 || fs[0].Severity != "error" {
		t.Fatalf("bad severity changed the finding: %+v", fs)
	}
	empty := validateOverlay(t, f, map[string]RuleOverlay{
		"DQ-008": {Severity: "", Title: "Attendance still checked"},
	})
	o := rcRuleOutcome(empty, "DQ-008")
	fs = ruleFindings(empty, "DQ-008")
	if o.Title != "Attendance still checked" || len(fs) == 0 || fs[0].Severity != "error" {
		t.Fatalf("empty severity: outcome %+v findings %+v", o, fs)
	}
	ok := validateOverlay(t, f, map[string]RuleOverlay{
		"DQ-008": {Severity: "info"},
	})
	fs = ruleFindings(ok, "DQ-008")
	if len(fs) == 0 || fs[0].Severity != "info" {
		t.Fatalf("info severity not applied: %+v", fs)
	}
	// info does not fail the rule
	if rcRuleOutcome(ok, "DQ-008").Status == workforce.RuleFailed {
		t.Fatal("info severity still failed the rule")
	}
}
