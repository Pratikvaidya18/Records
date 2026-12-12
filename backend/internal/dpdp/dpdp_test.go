// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package dpdp

import (
	"strings"
	"testing"

	"interim-registers/workforce"
)

func TestPolicyBounds(t *testing.T) {
	p := DefaultPolicy("org1")
	if p.OrgID != "org1" || p.PayrollRetentionDays != DefaultRetentionDays || p.RegisterRetentionDays != DefaultRetentionDays || p.ErasureMode != ErasureAnonymize {
		t.Fatalf("default policy %+v", p)
	}
	for _, d := range []int{MinRetentionDays, DefaultRetentionDays, MaxRetentionDays} {
		if RetentionDaysProblem(d) != "" {
			t.Fatalf("%d should be allowed", d)
		}
	}
	for _, d := range []int{0, MinRetentionDays - 1, MaxRetentionDays + 1} {
		if RetentionDaysProblem(d) == "" {
			t.Fatalf("%d should be refused", d)
		}
	}
	if !ValidErasureMode(" Anonymize ") || ValidErasureMode("delete") {
		t.Fatal("erasure mode check")
	}
}

func TestSubjectRefAndPseudonym(t *testing.T) {
	a := SubjectRef("org1", "E001")
	if a != SubjectRef("org1", "E001") || a == SubjectRef("org2", "E001") || !strings.HasPrefix(a, "dsr_") || len(a) != 16 {
		t.Fatalf("SubjectRef %q", a)
	}
	if p := Pseudonym(a); p != "ERASED-"+a[4:] {
		t.Fatalf("Pseudonym %q", p)
	}
	if ErasureConfirmation("E001") != "ERASE E001" {
		t.Fatal("confirmation phrase")
	}
}

func TestCleanEmployeeCode(t *testing.T) {
	if v, ok := CleanEmployeeCode("  E001 "); !ok || v != "E001" {
		t.Fatalf("got %q %v", v, ok)
	}
	for _, bad := range []string{"", "   ", "a\tb", strings.Repeat("x", 65)} {
		if _, ok := CleanEmployeeCode(bad); ok {
			t.Fatalf("%q accepted", bad)
		}
	}
}

func TestAnonymizeAndHolds(t *testing.T) {
	e := workforce.Employee{Code: "E1", Name: "Asha", Gender: "F", Designation: "Clerk"}
	got := AnonymizeEmployee(e, "ERASED-1")
	if got.Code != "ERASED-1" || got.Name != "Erased employee ERASED-1" || got.Gender != "F" || got.Designation != "Clerk" {
		t.Fatalf("anonymized %+v", got)
	}
	d := workforce.Dataset{Employees: []workforce.Employee{e}}
	if !DatasetHolds(d, "E1") || DatasetHolds(d, "E2") {
		t.Fatal("DatasetHolds")
	}
}
