// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package compliance

import (
	"testing"

	"interim-registers/workforce"
)

func pf054Failing() *rfx {
	f := rcRBase()
	delete(f.m(0).Earnings, "basic")
	delete(f.m(0).Earnings, "da")
	f.m(0).Earnings["special"] = "32000.00"
	rcRFix(f.m(0))
	return f
}

func blockFor(rep workforce.ValidationReport, id string) (workforce.RuleBlock, bool) {
	for _, b := range rep.RegisterBlocks {
		if b.RuleID == id {
			return b, true
		}
	}
	return workforce.RuleBlock{}, false
}

func withholdingHits(rep workforce.ValidationReport, entry workforce.FormatEntry, loc, period string) []string {
	var out []string
	for _, b := range RegisterBlockedBy(append(append([]workforce.RuleBlock(nil), rep.StopRunBy...), rep.RegisterBlocks...), entry, loc, period) {
		if b.Withholds {
			out = append(out, b.RuleID)
		}
	}
	return out
}

// The withholding decision comes from the catalogue flag: exactly INTE-002
// (a missing employee name) withholds; everything else register-blocking in
// the owner's sheet is advisory; CHILD-001 stays advisory.
func TestWithholdingIsCatalogueDriven(t *testing.T) {
	var got []string
	for _, r := range Rules().Rules {
		if WithholdsRegister(r.ID) {
			got = append(got, r.ID)
		}
	}
	if len(got) != 1 || got[0] != "INTE-002" {
		t.Fatalf("withholding rules %v, want [INTE-002]", got)
	}
	for _, id := range []string{"PF-055", "PF-056", "DQ-011", "DQ-015", "PAYM-046", "INTE-016", "ID-008"} {
		if !RuleAdvisoryOnly(id) {
			t.Fatalf("%s should be advisory_only in the catalogue", id)
		}
	}
	if RuleAdvisoryOnly("INTE-002") {
		t.Fatal("INTE-002 withholds, so it is not advisory_only")
	}
	if WithholdsRegister("CHILD-001") {
		t.Fatal("CHILD-001 must stay advisory")
	}
	f := rcRBase()
	f.e(0).Name = ""
	rep := validateOverlay(t, f, nil)
	b, ok := blockFor(rep, "INTE-002")
	if !ok || !b.Withholds {
		t.Fatalf("INTE-002 block %+v ok %v, want withholds", b, ok)
	}
	if o := rcRuleOutcome(rep, "INTE-002"); !o.WithholdsRegister || !o.RegisterBlocking || o.Overlaid {
		t.Fatalf("INTE-002 outcome flags %+v", o)
	}
}

// A register block cannot be switched off by an overlay without the
// explicit flag; with it, the block goes, the finding stays and the outcome
// says overlaid.
func TestUnblockNeedsExplicitFlag(t *testing.T) {
	off := false
	mk := func() *rfx { f := rcRBase(); f.e(0).Name = ""; return f }
	for name, ov := range map[string]RuleOverlay{
		"register_blocking":  {ID: "INTE-002", RegisterBlocking: &off},
		"withholds_register": {ID: "INTE-002", WithholdsRegister: &off},
		"active":             {ID: "INTE-002", Active: &off},
	} {
		if err := ValidateRuleOverlay(ov); err == nil {
			t.Fatalf("%s: ValidateRuleOverlay accepted an unconfirmed unblock", name)
		}
		if name == "active" {
			continue
		}
		rep := validateOverlay(t, mk(), map[string]RuleOverlay{"INTE-002": ov})
		if b, ok := blockFor(rep, "INTE-002"); !ok || !b.Withholds {
			t.Fatalf("%s: unconfirmed unblock was applied: %+v %v", name, b, ok)
		}
		ov.ConfirmStatutoryUnblock = true
		if err := ValidateRuleOverlay(ov); err != nil {
			t.Fatalf("%s: confirmed unblock refused: %v", name, err)
		}
		rep = validateOverlay(t, mk(), map[string]RuleOverlay{"INTE-002": ov})
		if _, ok := blockFor(rep, "INTE-002"); ok {
			t.Fatalf("%s: confirmed unblock still listed a register block", name)
		}
		if len(ruleFindings(rep, "INTE-002")) == 0 {
			t.Fatalf("%s: unblocking removed the finding; it must stay on the advisory", name)
		}
		if o := rcRuleOutcome(rep, "INTE-002"); o.WithholdsRegister || !o.Overlaid {
			t.Fatalf("%s: outcome after confirmed unblock %+v", name, o)
		}
	}
}

// An overlay can make an advisory register-blocking rule withhold its
// named registers. Labels must be ones the engine can match.
func TestOverlayTurnsWithholdingOn(t *testing.T) {
	on := true
	if err := ValidateRuleOverlay(RuleOverlay{ID: "PF-054", WithholdsRegister: &on, RegistersBlocked: []string{"Moon register"}}); err == nil {
		t.Fatal("an unknown register label was accepted")
	}
	n := normalizeRuleOverlays(map[string]RuleOverlay{"PF-054": {RegistersBlocked: []string{"PF Register", "nonsense"}}})
	if n["PF-054"].RegistersBlocked != nil {
		t.Fatal("engine kept a registers_blocked list with an unknown label")
	}
	if err := ValidateRuleOverlay(RuleOverlay{ID: "PF-054", WithholdsRegister: &on}); err != nil {
		t.Fatalf("turning withholding on refused: %v", err)
	}
	// Without the overlay a PF-054 failure is advisory.
	pff := pf054Failing()
	rep := validateOverlay(t, pff, nil)
	pf := workforce.FormatEntry{Kind: "register", ActCode: "pf", Title: "Register of PF contributions"}
	loc, per := pff.m(0).LocationID, pff.m(0).Period
	if len(ruleFindings(rep, "PF-054")) == 0 {
		t.Fatal("PF-054 produced no finding")
	}
	if hits := withholdingHits(rep, pf, loc, per); len(hits) != 0 {
		t.Fatalf("PF-054 withheld without an overlay: %v", hits)
	}
	// With it the PF register is withheld, and the finding is still listed.
	rep = validateOverlay(t, pf054Failing(), map[string]RuleOverlay{"PF-054": {WithholdsRegister: &on}})
	if hits := withholdingHits(rep, pf, loc, per); len(hits) != 1 || hits[0] != "PF-054" {
		t.Fatalf("overlay did not withhold the PF register: %v", hits)
	}
	if o := rcRuleOutcome(rep, "PF-054"); !o.WithholdsRegister || !o.Overlaid {
		t.Fatalf("PF-054 outcome %+v", o)
	}
	// A rule that names no register cannot be made to withhold.
	if err := ValidateRuleOverlay(RuleOverlay{ID: "PAYM-046", WithholdsRegister: &on}); err == nil {
		t.Fatal("withholds_register on a rule that is not register-blocking was accepted")
	}
	if err := ValidateRuleOverlay(RuleOverlay{ID: "INTE-015", Title: "Renamed"}); err != nil {
		t.Fatalf("title-only overlay refused: %v", err)
	}
}

// Registers still print (no withholding block) when only non-withholding
// checks fail: a free-tier blank net pay, a UAN with a letter
// (advisory-only), a PF base gap and an under-age worker (CHILD-001 stays
// advisory). The findings remain for the anomalies advisory.
func TestRegistersPrintWhenOnlyNonStatutoryChecksFail(t *testing.T) {
	f := rcRBase()
	f.m(0).NetPaid = ""
	f.e(0).UAN = "10000000000A"
	f.e(0).DOB = "2006-01-02"
	f.m(1).Earnings["special"] = "32000.00"
	delete(f.m(1).Earnings, "basic")
	delete(f.m(1).Earnings, "da")
	rcRFix(f.m(1))
	rep := validateOverlay(t, f, nil)
	loc, per := f.m(0).LocationID, f.m(0).Period
	for _, entry := range []workforce.FormatEntry{
		{Kind: "register", ActCode: "pf", Title: "Register of PF contributions"},
		{Kind: "register", ActCode: "mw", Title: "Register of wages"},
		{Kind: "register", ActCode: "clra", Title: "Muster roll"},
	} {
		if hits := withholdingHits(rep, entry, loc, per); len(hits) != 0 {
			t.Fatalf("%s withheld by %v on non-withholding failures", entry.Title, hits)
		}
	}
	for _, id := range []string{"REGI-098", "PF-056", "CHILD-001", "PF-054"} {
		if len(ruleFindings(rep, id)) == 0 {
			t.Fatalf("%s finding missing from the advisory list", id)
		}
	}
}

// E2E e683c0d item 8: blocking (the review gate) is not withholding. A
// critical advisory-only CHILD-001 finding says withholds_register=false;
// an INTE-002 missing-name finding says true and is in register_blocks.
func TestFindingWithholdsRegisterMatchesRegisterBlocks(t *testing.T) {
	f := rcRBase()
	f.e(0).DOB = "2016-01-02"
	f.e(1).Name = ""
	rep := validateOverlay(t, f, nil)
	child := ruleFindings(rep, "CHILD-001")
	if len(child) == 0 {
		t.Fatal("no CHILD-001 finding")
	}
	for _, x := range child {
		if x.WithholdsRegister {
			t.Fatalf("CHILD-001 says it withholds a register: %+v", x)
		}
	}
	name := ruleFindings(rep, "INTE-002")
	if len(name) == 0 {
		t.Fatal("no INTE-002 finding")
	}
	ids := map[string]bool{}
	for _, b := range rep.RegisterBlocks {
		ids[b.FindingID] = true
	}
	for _, x := range name {
		if !x.WithholdsRegister || !ids[x.ID] {
			t.Fatalf("INTE-002 finding %s: withholds_register=%v, in register_blocks=%v", x.ID, x.WithholdsRegister, ids[x.ID])
		}
	}
	for _, x := range rep.Findings {
		if x.WithholdsRegister != ids[x.ID] {
			t.Fatalf("%s withholds_register=%v but register_blocks=%v", x.ID, x.WithholdsRegister, ids[x.ID])
		}
	}
}
