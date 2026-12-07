package platform

import (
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
}
