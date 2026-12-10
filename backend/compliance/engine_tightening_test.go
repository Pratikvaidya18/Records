// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package compliance

import (
	"strings"
	"testing"

	"interim-registers/workforce"
)

// A published severity applies to a legacy-coded check (REGI-098 runs in
// freeChecks and calls eval directly), not only to rule* implementations.
func TestOverlaySeverityReachesLegacyCodedCheck(t *testing.T) {
	f := rcRBase()
	f.m(0).NetPaid = ""
	base := ruleFindings(validateOverlay(t, f, nil), "REGI-098")
	if len(base) == 0 || base[0].Severity != "error" {
		t.Fatalf("baseline REGI-098 findings %+v, want an error", base)
	}
	f = rcRBase()
	f.m(0).NetPaid = ""
	got := ruleFindings(validateOverlay(t, f, map[string]RuleOverlay{"REGI-098": {Severity: "warning"}}), "REGI-098")
	if len(got) == 0 {
		t.Fatal("overlay removed the finding")
	}
	for _, x := range got {
		if x.Severity != "warning" || x.Blocking {
			t.Fatalf("legacy-coded finding kept severity %s blocking %v, want the published warning", x.Severity, x.Blocking)
		}
	}
}

// A published severity applies to a rule* implementation, and lifts a
// warning to critical (Blocking follows severity).
func TestOverlaySeverityReachesRuleImpl(t *testing.T) {
	mk := func() *rfx {
		f := rcRBase()
		delete(f.m(0).Earnings, "basic")
		delete(f.m(0).Earnings, "da")
		f.m(0).Earnings["special"] = "32000.00"
		rcRFix(f.m(0))
		return f
	}
	got := ruleFindings(validateOverlay(t, mk(), map[string]RuleOverlay{"PF-054": {Severity: "error"}}), "PF-054")
	if len(got) == 0 {
		t.Fatal("PF-054 produced no finding")
	}
	for _, x := range got {
		if x.Severity != "error" || x.Blocking {
			t.Fatalf("PF-054 finding severity %s blocking %v, want error/false", x.Severity, x.Blocking)
		}
	}
}

// A published inactive flag silences a legacy-coded check as well: no
// finding, outcome inactive.
func TestOverlayInactiveSilencesLegacyCodedCheck(t *testing.T) {
	f := rcRBase()
	f.m(0).NetPaid = ""
	off := false
	rep := validateOverlay(t, f, map[string]RuleOverlay{"REGI-098": {Active: &off}})
	if fs := ruleFindings(rep, "REGI-098"); len(fs) != 0 {
		t.Fatalf("inactive legacy-coded rule still produced findings: %+v", fs)
	}
	if o := rcRuleOutcome(rep, "REGI-098"); o.Status != workforce.RuleInactive {
		t.Fatalf("REGI-098 status %s, want inactive", o.Status)
	}
	for _, b := range rep.RegisterBlocks {
		if b.RuleID == "REGI-098" {
			t.Fatal("an inactive rule still listed a register block")
		}
	}
}

// One faulty rule implementation does not stop the run: the report is
// produced, the rule is not checked with a stated reason, and Incomplete
// names it.
func TestPanickingRuleLeavesTheReportComplete(t *testing.T) {
	r, _ := RuleByID("PF-054")
	orig := ruleImpls[r.Impl]
	ruleImpls[r.Impl] = func(*vctx, *Rule) { panic("boom") }
	defer func() { ruleImpls[r.Impl] = orig }()
	f := rcRBase()
	f.m(0).NetPaid = ""
	rep := validateOverlay(t, f, nil)
	if len(ruleFindings(rep, "REGI-098")) == 0 {
		t.Fatal("other rules' findings were lost")
	}
	if len(rep.Incomplete) != 1 || rep.Incomplete[0] != "PF-054" {
		t.Fatalf("Incomplete = %v, want [PF-054]", rep.Incomplete)
	}
	o := rcRuleOutcome(rep, "PF-054")
	if o.Status == workforce.RulePassed || len(o.Unchecked) == 0 || !strings.Contains(o.Unchecked[0], "internal error") {
		t.Fatalf("PF-054 outcome %+v, want not checked with the internal-error reason", o)
	}
	for _, u := range rep.Unchecked {
		if strings.Contains(u, "boom") {
			t.Fatal("the panic value leaked into the report")
		}
	}
}
