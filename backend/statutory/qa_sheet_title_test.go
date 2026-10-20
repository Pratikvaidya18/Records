// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package statutory

import (
	"context"
	"os/exec"
	"strings"
	"testing"

	"interim-registers/library"
	"interim-registers/render"
	"interim-registers/workforce"
)

// A generated workbook whose layout title has a character Excel forbids in a
// sheet name ("/" in "EoC Form A/B ...") is still written (golden journey
// GJ-06: the Tamil Nadu CLRA employee-of-contractor registers failed with
// XLSX_HELPER_FAILED "Invalid character / found in sheet title").
func TestQAGeneratedSheetTitleIsSanitised(t *testing.T) {
	if _, err := exec.LookPath("python3"); err != nil {
		t.Skip("python3 not available")
	}
	lib, err := library.Load()
	if err != nil {
		t.Fatal(err)
	}
	ids := []string{"otpl-tamil-nadu-clra-eoc-a-register-of-persons-employed", "otpl-tamil-nadu-clra-eoc-b-wage-register", "otpl-tamil-nadu-clra-form-xii-register-of-contractors"}
	r := New(Config{FormatsDir: "../../formats/source", Print: func(context.Context, []byte, render.PrintPlan) ([]byte, render.PrintInfo, error) {
		return []byte("%PDF-1.4 fake"), render.PrintInfo{}, nil
	}})
	tried := 0
	for _, id := range ids {
		e, ok := lib.Get(id)
		if !ok {
			continue
		}
		tried++
		req := workforce.RenderRequest{Entry: e, Period: "2025-10",
			Location:  workforce.Location{ID: "loc_1", Name: "Synthetic Chennai site", State: "Tamil Nadu", Contractor: "Synthetic Alpha LLP, Synthetic address"},
			Employees: []workforce.Employee{{Code: "E1", Name: "Asha Rao", Gender: "F", LocationID: "loc_1", Contractor: "Synthetic Alpha LLP"}},
			Months: []workforce.MonthRecord{{EmployeeCode: "E1", LocationID: "loc_1", Period: "2025-10", Gross: "100.00", NetPaid: "100.00",
				Earnings: map[string]string{"basic": "100.00"}, Deductions: map[string]string{}}}}
		res, err := r.Render(context.Background(), req)
		if err != nil {
			if strings.Contains(err.Error(), "XLSX_ENGINE_UNAVAILABLE") {
				t.Skip("openpyxl not available")
			}
			t.Fatalf("%s: %v", id, err)
		}
		if len(res.XLSX) < 2 || string(res.XLSX[:2]) != "PK" {
			t.Fatalf("%s: no workbook", id)
		}
	}
	if tried == 0 {
		t.Skip("none of the layouts is in this library")
	}
}
