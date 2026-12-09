package platform

import (
	"interim-registers/compliance"
	"strings"
	"testing"

	"interim-registers/workforce"
)

func TestStarterAnomalyDoesNotStopTheRegister(t *testing.T) {
	warn, err := registerBlockDecision([]workforce.RuleBlock{
		{RuleID: "INTE-001", Message: "Employee code duplicated", Tier: "free"},
	}, false)
	if err != nil || warn != "" {
		t.Fatalf("starter anomaly should print, and the footer is not this decision: warn %q err %v", warn, err)
	}
	_, err = registerBlockDecision([]workforce.RuleBlock{
		{RuleID: "PF-001", Message: "UAN missing", Statutory: true, Tier: "basic"},
	}, false)
	if err == nil || !strings.Contains(err.Error(), "statutory") {
		t.Fatalf("statutory failure should refuse the register: %v", err)
	}
	warn, err = registerBlockDecision([]workforce.RuleBlock{
		{RuleID: "PF-001", Message: "UAN missing", Statutory: true, Tier: "basic"},
	}, true)
	if err != nil || warn != "" {
		t.Fatalf("a ticked bypass should print without a rule id in the footer: warn %q err %v", warn, err)
	}
	warn, err = registerBlockDecision([]workforce.RuleBlock{
		{RuleID: "PF-055", Message: "UAN missing", Statutory: true, Tier: "basic"},
		{RuleID: "INTE-016", Message: "Duplicate UAN", Statutory: true, Tier: "free"},
		{RuleID: "ID-008", Message: "Same person under two codes", Tier: "free"},
	}, false)
	if err != nil || warn != "" {
		t.Fatalf("identity anomalies should print without the tick: warn %q err %v", warn, err)
	}
	// INTE-002 (employee name missing) withholds the register, as the
	// advisory says, unless print anyway is ticked.
	_, err = registerBlockDecision([]workforce.RuleBlock{
		{RuleID: "INTE-002", Message: "Employee name missing", Tier: "free", Employee: "FFG001"},
	}, false)
	if err == nil || !strings.Contains(err.Error(), "INTE-002") {
		t.Fatalf("a missing name must withhold the register: %v", err)
	}
	if _, err = registerBlockDecision([]workforce.RuleBlock{
		{RuleID: "INTE-002", Message: "Employee name missing", Tier: "free"},
	}, true); err != nil {
		t.Fatalf("print anyway prints: %v", err)
	}
}

// Team gap 6 / Pratik t38u: PAN and bank account are advisory. A duplicate
// PAN (INTE-015) or bank account (INTE-018) keeps its flag in the owner's
// sheet but never withholds a register; nor does a free-tier non-statutory
// check such as daily attendance missing (ATTE-048).
func TestAdvisoryIdentityChecksDoNotWithhold(t *testing.T) {
	for _, id := range []string{"INTE-015", "INTE-018", "ATTE-048", "REGI-099"} {
		warn, err := registerBlockDecision([]workforce.RuleBlock{{RuleID: id, Message: id, Tier: "free", Registers: []string{"Wage Register"}}}, false)
		if err != nil || warn != "" {
			t.Fatalf("%s withheld the register: warn %q err %v", id, warn, err)
		}
	}
}

// Team gap 6 audit: go through EVERY active rule of the owner's sheet that
// can stop a run or block a register and say which may withhold one. Only
// a missing employee name (INTE-002) and two computed wage/leave findings
// (MINI-079 below minimum wage, LEAV-083 negative leave balance) may; any
// rule on a field only some establishments or employees have (accident date,
// PAN, bank account, UAN/ESIC numbers, PF/ESIC base, contractor id, PE site
// code, MW category) is advisory. A new blocking rule fails here until it is
// classified.
func TestOnlyNamedRulesWithholdARegister(t *testing.T) {
	mayWithhold := map[string]bool{"INTE-002": true, "MINI-079": true, "LEAV-083": true}
	checked := 0
	for _, r := range compliance.Rules().Rules {
		if !r.Flags.Active || !(r.Flags.StopRun || r.Flags.RegisterBlocking) {
			continue
		}
		checked++
		statutory := r.Tier != "" && r.Tier != workforce.TierFree && r.Tier != "starter"
		_, err := registerBlockDecision([]workforce.RuleBlock{{RuleID: r.ID, Message: r.Title, Tier: r.Tier, Statutory: statutory,
			StopRun: r.Flags.StopRun, Registers: r.Flags.RegistersBlocked, Employee: "E1"}}, false)
		if got := err != nil; got != mayWithhold[r.ID] {
			t.Errorf("%s (%s, tier %s): withholds=%v, expected %v", r.ID, r.Title, r.Tier, got, mayWithhold[r.ID])
		}
		// ticking print anyway always prints
		if _, err := registerBlockDecision([]workforce.RuleBlock{{RuleID: r.ID, Tier: r.Tier, Statutory: statutory}}, true); err != nil {
			t.Errorf("%s withholds even with print anyway", r.ID)
		}
	}
	if checked < 20 {
		t.Fatalf("only %d blocking rules found", checked)
	}
	for _, id := range []string{"REG-009", "DATE-011", "RETN-148"} { // accident rules
		for _, r := range compliance.Rules().Rules {
			if r.ID == id && (r.Flags.StopRun || r.Flags.RegisterBlocking) {
				t.Errorf("accident rule %s is flagged blocking", id)
			}
		}
	}
}
