package library

import (
	"strings"
	"testing"
)

// The Ladakh Form I employee register as numbered in the Code on Wages
// (Ladakh) Rules, 2026, Form I (See rule 42), Gazette pp. of the forms part.
var ladakhFormIEmployee = []string{
	"Employee Code", "Name", "Surname", "Gender", "Father’s/Mother’s/Spouse Name", "Date of Birth",
	"Place of Birth", "Nationality", "Education Level", "Date of Joining", "Designation", "Category (HS/S/SS/US)*",
	"Type of Employment (P/T/FT/T/B)**", "Details of Posting", "Pay", "Promotion", "Mobile Number",
	"Universal Account Number (UAN)", "PAN", "Nominee", "Details of Family", "EPS/NPS", "ESIC IP No.", "AADHAAR",
	"Bank A/c Number", "Bank", "Branch (IFSC)", "Present Address", "Permanent Address", "Service Book No.",
	"Date of Exit", "Reason for Exit", "Mark of Identification", "Photo", "Specimen Signature/Thumb Impression", "Remarks",
}

// The Mizoram OSH Form-II register of establishment, (See rule-4(6)) in the
// form heading, columns (1) to (8).
var mizoramFormII = []string{
	"Sl. No.", "Nature of work", "Registration No. and Date", "Name and Address, location of the establishment registered",
	"Name, Address and Contact Details and email of Employer", "Total number of Workers and Total Horse power (if any)",
	"Total number of contract Workers", "Remarks",
}

func norm(s string) string { return strings.Join(strings.Fields(s), " ") }

func TestGazetteCorrectionLadakhWagesFormI(t *testing.T) {
	c, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	bad, ok := c.Get("karma-lc-ladakh-code-wages-i-register-of-wages-overtie-fine-deduction")
	if !ok {
		t.Fatal("Ladakh wages Form I sheet missing")
	}
	if bad.Preferred == nil || *bad.Preferred {
		t.Errorf("Ladakh wages sheet numbered Form I is still preferred: %v", bad.Preferred)
	}
	if !strings.Contains(strings.Join(bad.Notes, " "), "rule 42(1)") {
		t.Errorf("Ladakh wages sheet has no Gazette correction note: %v", bad.Notes)
	}
	emp, ok := c.Get("karma-lc-ladakh-code-wages-i-employee-register")
	if !ok || emp.Preferred == nil || !*emp.Preferred {
		t.Fatalf("Ladakh Form I employee register missing or not preferred")
	}
	if len(emp.Columns) != len(ladakhFormIEmployee) {
		t.Fatalf("Ladakh Form I employee register has %d columns, Gazette Form I has %d", len(emp.Columns), len(ladakhFormIEmployee))
	}
	for i, want := range ladakhFormIEmployee {
		if norm(emp.Columns[i].Label) != norm(want) {
			t.Errorf("Ladakh Form I item %d: %q, Gazette %q", i+1, emp.Columns[i].Label, want)
		}
	}
	iv, ok := c.Get("karma-lc-ladakh-code-wages-iv-register-of-wages-overtime-advances-fine")
	if !ok || iv.Preferred == nil || !*iv.Preferred || !strings.Contains(strings.ToUpper(iv.Title), "REGISTER OF WAGES") {
		t.Errorf("Ladakh Form IV wages register missing or not preferred: %+v", iv.FormCode)
	}
}

func TestGazetteCorrectionMizoramOSHFormII(t *testing.T) {
	c, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	f, ok := c.Get("karma-lc-mizoram-code-oshwc-ii-register-of-establishment")
	if !ok {
		t.Fatal("Mizoram OSH Form II sheet missing")
	}
	if f.Preferred == nil || *f.Preferred {
		t.Errorf("Mizoram OSH Form II (registering officer's register) is still preferred: %v", f.Preferred)
	}
	if !strings.Contains(strings.Join(f.Notes, " "), "registering officer") {
		t.Errorf("Mizoram Form II has no Gazette correction note: %v", f.Notes)
	}
	// The reference copy keeps the Gazette columns unchanged.
	if len(f.Columns) != len(mizoramFormII) {
		t.Fatalf("Mizoram Form II has %d columns, Gazette Form-II has %d", len(f.Columns), len(mizoramFormII))
	}
	for i, want := range mizoramFormII {
		if norm(f.Columns[i].Label) != norm(want) {
			t.Errorf("Mizoram Form II column %d: %q, Gazette %q", i+1, f.Columns[i].Label, want)
		}
	}
}
