// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.
package compliance

import (
	"strings"
	"testing"

	"interim-registers/workforce"
)

// Organisation decisions set the s.2(y) treatment of a key in the 50% rule;
// a key s.2(y) does not name and nobody decided is unknown and its records
// are not computed (R08.06); basic/DA cannot be reclassified; the receiver
// engine is unchanged.
func TestWageClassificationDecisions(t *testing.T) {
	base := eng_(t)
	E := []workforce.Employee{emp("E1")}
	earn := map[string]string{"basic": "8000", "hra": "10000", "special": "2000"}
	line := func(c workforce.Compliance) (workforce.RestructureLine, workforce.RestructureReport) {
		rep := c.Restructure(ds(E, month("E1", "L-KA", "2025-12", earn, nil)), "2025-12")
		if len(rep.Employees) != 1 {
			t.Fatalf("lines: %+v", rep)
		}
		return rep.Employees[0], rep
	}
	// No decision: special is unknown, so the record is not computed.
	if rep := base.Restructure(ds(E, month("E1", "L-KA", "2025-12", earn, nil)), "2025-12"); len(rep.Employees) != 0 ||
		rep.Summary["records_not_computed_unknown_class"] != "1" || rep.Summary["unknown_components"] != "special" || !strings.Contains(rep.Caveats[0], "special is unknown") {
		t.Fatalf("unknown: %+v", rep.Summary)
	}
	// Special decided as wages: HRA excluded (f). T 20000, excl 10000 = cap → no excess.
	if l, _ := line(base.WithWageClassification(map[string]workforce.WageComponentClass{"special": {Class: ClassWages}})); l.ExcessOver50 != "0.00" || l.WagesPerCode != "10000.00" {
		t.Fatalf("special wages: %+v", l)
	}
	// Org decision: special allowance is excluded under (e) → excl 12000, excess 2000.
	cls := map[string]workforce.WageComponentClass{"special": {Class: ClassExcluded, Clause: "e"}, "basic": {Class: ClassNotWages}}
	c := base.WithWageClassification(cls)
	l, rep := line(c)
	if l.Exclusions != "12000.00" || l.ExcessOver50 != "2000.00" || l.WagesPerCode != "10000.00" {
		t.Errorf("org excluded (e): %+v", l)
	}
	if !strings.Contains(rep.Caveats[0], "special excluded (e)") || rep.Summary["org_classification_decisions"] != "1" {
		t.Errorf("caveat/summary: %v %v", rep.Caveats[0], rep.Summary)
	}
	// Not wages: special leaves the test entirely → T 18000, excl 10000, cap 9000, excess 1000.
	l, _ = line(base.WithWageClassification(map[string]workforce.WageComponentClass{"special": {Class: ClassNotWages}}))
	if l.TotalRemuneration != "18000.00" || l.ExcessOver50 != "1000.00" {
		t.Errorf("not wages: %+v", l)
	}
	// HRA decided as wages: no exclusions at all.
	l, _ = line(base.WithWageClassification(map[string]workforce.WageComponentClass{"hra": {Class: ClassWages}, "special": {Class: ClassWages}}))
	if l.Exclusions != "0.00" || l.WagesPerCode != "20000.00" {
		t.Errorf("hra wages: %+v", l)
	}
	// (j)/(k) exclusions are outside the proviso.
	l, _ = line(base.WithWageClassification(map[string]workforce.WageComponentClass{"special": {Class: ClassExcluded, Clause: "k"}}))
	if l.TotalRemuneration != "18000.00" {
		t.Errorf("clause k: %+v", l)
	}
	// The base engine is unchanged; validation reads the decisions too.
	if rep := base.Restructure(ds(E, month("E1", "L-KA", "2025-12", earn, nil)), "2025-12"); len(rep.Employees) != 0 {
		t.Errorf("base mutated: %+v", rep.Employees)
	}
	m := month("E1", "L-KA", "2025-12", earn, nil)
	r := c.Validate(ds(E, m), []workforce.Location{locKA}, nil, workforce.TierPlatinum)
	if fs := findings(r, "PLAT_WAGE_DEFINITION"); len(fs) != 1 || !strings.Contains(fs[0].Message, "2000.00") {
		t.Errorf("platinum with decisions: %+v", fs)
	}
	if fs := findings(base.Validate(ds(E, m), []workforce.Location{locKA}, nil, workforce.TierPlatinum), "PLAT_WAGE_DEFINITION"); len(fs) != 0 {
		t.Errorf("platinum default: %+v", fs)
	}
	for _, bad := range []workforce.WageComponentClass{{Class: "excluded", Clause: "z"}, {Class: "wages", Clause: "a"}, {Class: "maybe"}} {
		if ValidWageClass("hra", bad) {
			t.Errorf("accepted %+v", bad)
		}
	}
	if ValidWageClass("basic", workforce.WageComponentClass{Class: ClassExcluded, Clause: "a"}) || !ValidWageClass("basic", workforce.WageComponentClass{Class: ClassWages}) {
		t.Error("basic reclassification rule")
	}
}
