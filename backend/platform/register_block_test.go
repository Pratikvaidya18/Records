package platform

import (
	"strings"
	"testing"

	"interim-registers/workforce"
)

func TestStarterAnomalyDoesNotStopTheRegister(t *testing.T) {
	warn, err := registerBlockDecision([]workforce.RuleBlock{
		{RuleID: "INTE-001", Message: "Employee code duplicated", Tier: "free"},
	})
	if err != nil || warn == "" {
		t.Fatalf("starter anomaly should print: warn %q err %v", warn, err)
	}
	_, err = registerBlockDecision([]workforce.RuleBlock{
		{RuleID: "PF-001", Message: "UAN missing", Statutory: true, Tier: "basic"},
	})
	if err == nil || !strings.Contains(err.Error(), "statutory") {
		t.Fatalf("statutory failure should refuse the register: %v", err)
	}
}
