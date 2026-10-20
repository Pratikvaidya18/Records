// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package compliance

import (
	"testing"

	"interim-registers/workforce"
)

// The ECR carries EPF wages in whole rupees and computes the EE share on
// them. For basic 10004.40 the ECR share is 12% of 10004 = 1200.48 → 1200;
// 12% of the unrounded wage would give 1200.528 → 1201. The validator must
// accept the deduction the ECR file states, and the advisory PF base must be
// the ECR's EPF wage.
func TestPFAmountUsesRupeeEPFWages(t *testing.T) {
	e := eng_(t)
	E := []workforce.Employee{emp("E1")}
	m := month("E1", "L-KA", "2026-08", map[string]string{"basic": "10004.40"}, map[string]string{"pf": "1200.00"})
	rep := e.Validate(ds(E, m), []workforce.Location{locKA}, []string{"2026-08"}, workforce.TierBasic)
	if fs := findings(rep, "BASIC_PF_AMOUNT"); len(fs) != 0 {
		t.Errorf("1200 (ECR share) flagged: %+v", fs)
	}
	m.Deductions["pf"] = "1201.00"
	rep = e.Validate(ds(E, m), []workforce.Location{locKA}, []string{"2026-08"}, workforce.TierBasic)
	if fs := findings(rep, "BASIC_PF_AMOUNT"); len(fs) != 1 || fs[0].Expected != "1200.00" {
		t.Errorf("1201 must differ from the ECR share 1200: %+v", fs)
	}
	if got := EPFWages(MustDec("10004.40"), MustDec("15000")); got.Cmp(MustDec("10004")) != 0 {
		t.Errorf("EPFWages = %s", Money(got))
	}
	if got := EPFWages(MustDec("15000.40"), MustDec("15000")); got.Cmp(MustDec("15000")) != 0 {
		t.Errorf("EPFWages over the ceiling = %s", Money(got))
	}
}
