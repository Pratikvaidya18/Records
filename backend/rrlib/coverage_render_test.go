// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package rrlib_test

import (
	"context"
	"testing"

	"interim-registers/library"
	"interim-registers/rrlib"
	"interim-registers/statutory"
	"interim-registers/workforce"
)

// covDemo is a small synthetic demo establishment (invented people and
// numbers) in the shape of the demo company's contractor site.
func covDemo(e workforce.FormatEntry) workforce.RenderRequest {
	loc := workforce.Location{ID: "loc-demo", Name: "Demo contractor site (synthetic)", Address: "Synthetic address: 3 Demo Park", State: e.State,
		EstablishmentTypes: []string{"contractor_site"}, PrincipalEmployer: "Demo Principal Employer (synthetic)", Contractor: "Demo Contractor (synthetic)",
		NatureOfWork: "Housekeeping", Headcount: 2}
	emps := []workforce.Employee{
		{Code: "D001", Name: "Asha Demo", FatherOrSpouse: "Ravi Demo", Gender: "F", DOB: "1994-03-02", DOJ: "2023-04-01", Designation: "Supervisor", LocationID: loc.ID, UAN: "100000000001", PermanentAddress: "Synthetic village, Demo district"},
		{Code: "D002", Name: "Kiran Demo", FatherOrSpouse: "Mohan Demo", Gender: "M", DOB: "1990-07-15", DOJ: "2024-01-10", Designation: "Helper", LocationID: loc.ID, UAN: "100000000002"},
	}
	att := make([]string, 31)
	for i := range att {
		att[i] = "P"
	}
	att[6], att[13] = "WO", "WO"
	var months []workforce.MonthRecord
	for _, em := range emps {
		months = append(months, workforce.MonthRecord{EmployeeCode: em.Code, LocationID: loc.ID, Period: "2025-10", RateOfWages: "18000.00", RateBasis: "monthly",
			DaysPayable: "31", DaysWorked: "29", WeeklyOffs: "2", OTHours: "4", Attendance: att,
			Earnings:   map[string]string{"basic": "12000.00", "da": "4000.00", "hra": "2000.00", "ot_wages": "600.00"},
			Deductions: map[string]string{"pf": "1440.00", "esi": "140.00", "pt": "200.00"}, Gross: "18600.00", TotalDeduct: "1780.00", NetPaid: "16820.00",
			PaymentDate: "2025-11-07", PaymentMode: "bank"})
	}
	return workforce.RenderRequest{Entry: e, Org: workforce.Org{ID: "org-demo", Name: "Demo Company (synthetic)"}, Location: loc, Period: "2025-10",
		Employees: emps, Months: months, Watermark: true, Status: "Synthetic demo data · not for filing"}
}

// Every layout that state coverage newly links (official layouts transcribed
// for coverage, the owner's generic templates, Central forms used under a
// jurisdiction rule) plans and fills on synthetic demo data: no blockers and at
// least one value filled from the data.
func TestCoverageLinkedLayoutsRenderOnDemoData(t *testing.T) {
	l, err := rrlib.Load()
	if err != nil {
		t.Fatal(err)
	}
	cat, err := library.Load()
	if err != nil {
		t.Fatal(err)
	}
	j, err := rrlib.LoadJurisdictions()
	if err != nil {
		t.Fatal(err)
	}
	cov := rrlib.Resolve(l, cat.All(), j)
	ids := map[string]bool{}
	for _, it := range cov.Items {
		if it.FormatID != "" && (it.Status == rrlib.CovFallback || it.FormatOrigin == library.OwnerTemplateOrigin || it.FormatOrigin == library.ResearchedOrigin) {
			ids[it.FormatID] = true
		}
	}
	for _, e := range cat.All() {
		if e.Source.Origin == library.ResearchedOrigin {
			ids[e.ID] = true
		}
	}
	if len(ids) < 500 {
		t.Fatalf("only %d newly linked layouts", len(ids))
	}
	r := statutory.New(statutory.Config{SkipXLSX: true})
	for id := range ids {
		e, _ := cat.Get(id)
		in, err := r.Inspect(context.Background(), covDemo(e))
		if err != nil {
			t.Errorf("%s: %v", id, err)
			continue
		}
		if len(in.Blockers) > 0 {
			t.Errorf("%s: blocked: %+v", id, in.Blockers)
			continue
		}
		filled := false
		for _, row := range in.Rows {
			for i, v := range row {
				if v != "" && i < len(in.Columns) && in.Columns[i].Binding != "" && in.Columns[i].Binding != "calc.serial" {
					filled = true
				}
			}
		}
		for _, h := range in.Header {
			if h.Value != "" {
				filled = true
			}
		}
		if !filled {
			t.Errorf("%s: no value filled from demo data", id)
		}
	}
	t.Logf("%d layouts inspected", len(ids))
}
