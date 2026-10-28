// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

import "testing"

func TestPayrollHandoffsAreNotConnected(t *testing.T) {
	need := map[string]bool{"keka": false, "greythr": false, "opportune": false, "osource": false}
	seen := map[string]bool{}
	for _, s := range PayrollHandoffs() {
		if s.ID == "" || s.Name == "" {
			t.Fatalf("blank source: %+v", s)
		}
		if seen[s.ID] {
			t.Fatalf("duplicate source %s", s.ID)
		}
		seen[s.ID] = true
		if s.Status != payrollNotConnected {
			t.Fatalf("%s status = %s, want %s", s.ID, s.Status, payrollNotConnected)
		}
		if _, ok := need[s.ID]; ok {
			need[s.ID] = true
		}
	}
	for id, ok := range need {
		if !ok {
			t.Fatalf("missing payroll source %s", id)
		}
	}
	if len(payrollHandoffFields) < 6 {
		t.Fatalf("handoff fields = %d", len(payrollHandoffFields))
	}
}
