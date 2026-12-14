// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

import (
	"testing"

	"interim-registers/library"
)

// EDG-03: importing an owner's gratuity register gave no suggestion for Date of
// leaving, Gratuity paid and Nominee, and mapped "Basic + DA" to the basic wage
// field instead of the basic-plus-DA field.
func TestEDG03ImportSuggestionsGratuityHeadings(t *testing.T) {
	cases := []struct{ label, want string }{
		{"Date of Leaving / Cessation", "emp.dol"},
		{"Date of Leaving", "emp.dol"},
		{"Date of cessation of employment", "emp.dol"},
		{"Date of Retirement / Death / Resignation", "emp.dol"},
		{"Amount of Gratuity Paid (Rs.)", "earn.gratuity"},
		{"Gratuity payable", "earn.gratuity"},
		{"Name of Nominee", "emp.nominee"},
		{"Name of the nominee (if any)", "emp.nominee"},
		{"Wages Last Drawn (Basic + DA) (Rs.)", "calc.basic_da"},
		{"Basic + DA", "calc.basic_da"},
		{"Basic plus D.A.", "calc.basic_da"},
		{"Basic Pay and Dearness Allowance", "calc.basic_da"},
		{"Last drawn wages (Basic & DA)", "calc.basic_da"},
		// unchanged mappings
		{"Basic Wages", "earn.basic"},
		{"Dearness Allowance", "earn.da"},
		{"D.A.", "earn.da"},
		{"Date of Joining", "emp.doj"},
		{"Date of Payment", "month.payment_date"},
		{"Mode of Payment", "month.payment_mode"},
		{"Employee Code", "emp.code"},
		{"Name of the Employee", "emp.name"},
		{"Father's / Husband's Name", "emp.father_or_spouse"},
		{"Designation", "emp.designation"},
		{"Remarks", "month.remarks"},
		{"Signature / Thumb Impression of Employee", "sign.employee"},
	}
	for _, c := range cases {
		got, conf := govSuggestBinding(c.label)
		if got != c.want {
			t.Errorf("%q suggested %q, want %q", c.label, got, c.want)
		}
		if got != "" && (conf <= 0 || conf >= 1) {
			t.Errorf("%q confidence %v must be between 0 and 1 (a suggestion is never final)", c.label, conf)
		}
		if got != "" && !library.ValidBinding(got) {
			t.Errorf("%q suggests the invalid binding %q", c.label, got)
		}
	}
}

// The owner's Form XIII gratuity register, imported through the endpoint: the
// four headings of EDG-03 get the right suggestions (still unconfirmed).
func TestEDG03ImportGratuityRegisterEndpoint(t *testing.T) {
	e := newGovEnv(t)
	author := e.persona("author.demo@records.example")
	heads := []string{"Sl. No.", "Employee Code", "Name of the Employee", "Father's / Husband's Name", "Designation", "Date of Joining", "Date of Leaving / Cessation",
		"Wages Last Drawn (Basic + DA) (Rs.)", "Amount of Gratuity Paid (Rs.)", "Date of Payment", "Mode of Payment", "Name of Nominee", "Signature / Thumb Impression of Employee"}
	book, err := writeXLSX([]xlsxSheet{{Name: "Form XIII", Rows: [][]string{{"FORM XIII"}, {"[See Rule 73(2)]"}, heads, {"1", "AV-001", "A", "B", "Engineer", "2008-05-02", "2026-09-30", "95000", "1096154", "2026-10-15", "Bank transfer", "C", ""}}}})
	if err != nil {
		t.Fatal(err)
	}
	r := govImportUpload(author, "owner.xlsx", book, map[string]string{"sheet": "Form XIII", "heading_row": "3"})
	var l layoutResp
	decodeInto(t, r, &l)
	if r.Status != 201 || len(l.Draft.Entry.Columns) != len(heads) {
		t.Fatalf("create: %d %s", r.Status, r.Body)
	}
	got := map[string]string{}
	for _, c := range l.Draft.Entry.Columns {
		got[c.Label] = c.Binding
	}
	want := map[string]string{"Date of Leaving / Cessation": "emp.dol", "Amount of Gratuity Paid (Rs.)": "earn.gratuity", "Name of Nominee": "emp.nominee",
		"Wages Last Drawn (Basic + DA) (Rs.)": "calc.basic_da", "Date of Joining": "emp.doj", "Mode of Payment": "month.payment_mode"}
	for label, b := range want {
		if got[label] != b {
			t.Errorf("%q bound to %q, want %q", label, got[label], b)
		}
	}
	var v govLayoutValidation
	decodeInto(t, author.do("POST", "/gov/layouts/"+l.ID+"/validate", map[string]any{}), &v)
	if !hasIssue(v.Issues, "unconfirmed_binding") {
		t.Fatal("suggestions must stay unconfirmed until the author confirms them")
	}
}
