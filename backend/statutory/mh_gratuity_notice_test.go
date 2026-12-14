// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package statutory

import (
	"bytes"
	"context"
	"os"
	"strings"
	"testing"

	"interim-registers/library"
	"interim-registers/render"
	"interim-registers/workforce"
)

const mhGratuityXIII = "karma-lc-maharashtra-code-ss-xiii-notice-for-payment-of-gratuity"

func TestServicePeriod(t *testing.T) {
	for _, c := range []struct{ doj, dol, want string }{
		{"2015-04-01", "2026-12-31", "11 years 9 months"},
		{"2015-04-01", "2026-12-15", "11 years 8 months"},
		{"2021-12-10", "2026-12-09", "5 years 0 months"},
		{"2021-12-10", "2026-12-08", "4 years 11 months"},
		{"2026-12-01", "2026-11-30", ""},
		{"", "2026-12-31", ""},
		{"2015-04-01", "", ""},
	} {
		if got := servicePeriod(c.doj, c.dol); got != c.want {
			t.Errorf("servicePeriod(%q, %q) = %q, want %q", c.doj, c.dol, got, c.want)
		}
	}
}

// mhGratuityRequest: a Pune location for December 2026 with one employee who
// left in the month, one paid gratuity in the month (left in November) and
// one who is still in service.
func mhGratuityRequest(t *testing.T) workforce.RenderRequest {
	t.Helper()
	lib, err := library.Load()
	if err != nil {
		t.Fatal(err)
	}
	e, ok := lib.Get(mhGratuityXIII)
	if !ok {
		t.Fatalf("%s not in the library", mhGratuityXIII)
	}
	loc := workforce.Location{ID: "loc-pune", OrgID: "org-demo", Name: "Pune Plant (SYNTHETIC)", Address: "Plot 7, MIDC Chakan, Pune 410501", State: "Maharashtra", City: "Pune"}
	emps := []workforce.Employee{
		{Code: "MH-001", Name: "Anil Synthetic", Address: "12 Test Lane, Pune", DOJ: "2015-04-01", DOL: "2026-12-15", Nominee: "Sunita Synthetic (wife)", Designation: "Fitter", LocationID: loc.ID},
		{Code: "MH-002", Name: "Bhavna Synthetic", Address: "4 Sample Road, Pune", DOJ: "2019-06-10", DOL: "2026-11-20", Nominee: "Ravi Synthetic (son)", Designation: "Clerk", LocationID: loc.ID},
		{Code: "MH-003", Name: "Chetan Synthetic", Address: "9 Demo Street, Pune", DOJ: "2022-01-03", Designation: "Helper", LocationID: loc.ID},
	}
	months := []workforce.MonthRecord{
		{EmployeeCode: "MH-001", LocationID: loc.ID, Period: "2026-12", Earnings: map[string]string{"basic": "21000.00", "da": "4000.00", "gratuity": "165865.38"}, PaymentMode: "Bank transfer", PaymentDate: "2026-12-31"},
		{EmployeeCode: "MH-002", LocationID: loc.ID, Period: "2026-12", Earnings: map[string]string{"basic": "18000.00", "da": "3000.00", "gratuity": "88846.15"}, PaymentMode: "Demand draft"},
		{EmployeeCode: "MH-003", LocationID: loc.ID, Period: "2026-12", Earnings: map[string]string{"basic": "15000.00", "da": "2500.00"}},
	}
	return workforce.RenderRequest{Entry: e, Org: workforce.Org{Name: "Karma Demo Manufacturing Pvt Ltd (SYNTHETIC)"}, Location: loc, Period: "2026-12", Employees: emps, Months: months}
}

// Form XIII prints one notice per employee who left service or was paid
// gratuity in the period, with the Gazette items filled from the data.
func TestMHGratuityNoticeRowsAndFields(t *testing.T) {
	req := mhGratuityRequest(t)
	m, err := buildModel(req)
	if err != nil {
		t.Fatal(err)
	}
	if m.EmptyNote != "" {
		t.Fatalf("empty note %q", m.EmptyNote)
	}
	r := New(Config{FormatsDir: formatsSourceDir(t), SkipXLSX: true,
		Print: func(ctx context.Context, h []byte, p render.PrintPlan) ([]byte, render.PrintInfo, error) {
			return h, render.PrintInfo{Engine: "html"}, nil
		}})
	res, err := r.Render(context.Background(), req)
	if err != nil {
		t.Fatal(err)
	}
	html := strings.Join(strings.Fields(string(res.PDF)), " ")
	for _, w := range []string{"FORM XIII", "Rule 72(2)", "Notice for Payment/Rejecting claim of Gratuity", "Social Security (Maharashtra) Rules, 2026",
		"Anil Synthetic", "Bhavna Synthetic", "11 years 8 months", "7 years 5 months", "Sunita Synthetic (wife)", "165865.38", "25000.00", "Copy to: The Competent Authority"} {
		if !strings.Contains(html, w) {
			t.Errorf("notice lacks %q", w)
		}
	}
	if strings.Contains(html, "Chetan Synthetic") {
		t.Error("an employee still in service got a gratuity notice")
	}

	// Nobody left or was paid: an explicit note, never a blank grid.
	req.Employees = req.Employees[2:]
	req.Months = req.Months[2:]
	m, err = buildModel(req)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(m.EmptyNote, "No employee left service") {
		t.Errorf("empty note %q", m.EmptyNote)
	}
}

// With Chromium (RECORDS_STATUTORY_TEST_CHROMIUM) the notice renders to a
// real, non-blank PDF: one page per notice, text extractable.
func TestMHGratuityNoticeChromiumPDF(t *testing.T) {
	chrome := os.Getenv("RECORDS_STATUTORY_TEST_CHROMIUM")
	if chrome == "" {
		t.Skip("set RECORDS_STATUTORY_TEST_CHROMIUM to the Chromium executable path")
	}
	t.Setenv("RECORDS_PDF_ENGINE", "chromium")
	t.Setenv("RECORDS_CHROMIUM_PATH", chrome)
	raw, err := os.ReadFile(chrome)
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("RECORDS_CHROMIUM_SHA256", sha(raw))
	res, err := New(Config{FormatsDir: formatsSourceDir(t)}).Render(context.Background(), mhGratuityRequest(t))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.HasPrefix(res.PDF, []byte("%PDF-")) || res.Pages < 2 {
		t.Fatalf("pdf %d bytes, %d pages", len(res.PDF), res.Pages)
	}
	if out := os.Getenv("RECORDS_MH_GRATUITY_PDF_OUT"); out != "" {
		os.WriteFile(out, res.PDF, 0600)
	}
	txt := pdfPageText(t, res.PDF, 0)
	for _, w := range []string{"FORM XIII", "Anil Synthetic", "Bhavna Synthetic", "11 years 8 months", "165865.38"} {
		if !strings.Contains(txt, w) {
			t.Errorf("pdf text lacks %q", w)
		}
	}
}
