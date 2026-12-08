package platform

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"interim-registers/workforce"
)

func wbtSchemaForm(t *testing.T, id string) wbForm {
	t.Helper()
	b, err := os.ReadFile("../returnsout/workbench_schema.v1.json")
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Forms []wbForm `json:"forms"`
	}
	if err := json.Unmarshal(b, &doc); err != nil {
		t.Fatal(err)
	}
	for _, f := range doc.Forms {
		if f.ID == id {
			return f
		}
	}
	t.Fatalf("no form %s", id)
	return wbForm{}
}

// Labour Code annual return (OSH Form XVII / SS Form XXIII): Part A is bound
// by label (the two templates sit one row apart), and Part C's employment
// matrix splits by engagement, skill category and M / F / T.
func TestWorkbenchAnnualReturnEmployment(t *testing.T) {
	att := func(days ...int) []string {
		a := make([]string, 31)
		for i := range a {
			a[i] = "A"
		}
		for _, d := range days {
			a[d-1] = "P"
		}
		return a
	}
	emps := []workforce.Employee{
		{Code: "D1", Gender: "M", DOB: "1990-01-01", SkillCategory: "skilled", EngagedVia: "direct"},
		{Code: "D2", Gender: "F", DOB: "1991-01-01", SkillCategory: "skilled", EngagedVia: "direct", Nature: "fixed_term"},
		{Code: "D3", Gender: "M", DOB: "1992-01-01", SkillCategory: "unskilled", EngagedVia: "direct", HomeState: "Bihar"},
		{Code: "K1", Gender: "M", DOB: "1993-01-01", SkillCategory: "semi_skilled", EngagedVia: "contractor", HomeState: "Odisha"},
	}
	rec := func(code string, a []string) workforce.MonthRecord {
		return workforce.MonthRecord{EmployeeCode: code, LocationID: "L1", Period: "2026-05", Attendance: a}
	}
	recs := []workforce.MonthRecord{rec("D1", att(1, 2, 3)), rec("D2", att(2, 3)), rec("D3", att(3)), rec("K1", att(3, 4))}
	ds := &workforce.Dataset{Name: "synthetic", Employees: emps, Months: recs}
	loc := workforce.Location{ID: "L1", Name: "Pune plant (synthetic)", City: "Pune", State: "Maharashtra", PIN: "411001", Address: "1 Test Road",
		PrincipalEmployer: "Principal Ltd (synthetic)", Registrations: map[string]string{"lin": "1234567890", "pf_code": "MHPUN0012345", "esi_code": "33000123450000999"}}
	for _, tc := range []struct {
		id  string
		row int // Part C first row
		lin string
	}{{"C-OSH-XVII", 34, "O16"}, {"C-SS-XXIII", 35, "O17"}} {
		f := wbtSchemaForm(t, tc.id)
		d := &wbData{org: workforce.Org{Name: "Org (synthetic)"}, loc: loc, ds: ds, months: []string{"2026-05"},
			end: time.Date(2026, 12, 31, 0, 0, 0, 0, time.UTC), emps: map[string]workforce.Employee{}, records: recs}
		for _, e := range emps {
			d.emps[e.Code] = e
		}
		pre, why, _ := wbComputePrefill(f, d)
		r := func(row int) string { return itoa(tc.row + row) }
		want := map[string]string{
			tc.lin:     "1234567890",
			"E" + r(0): "1", "F" + r(0): "1", "G" + r(0): "2", // (i) direct skilled M/F/T: max present on one day (day 2/3)
			"K" + r(0): "1", "M" + r(0): "1", // direct unskilled
			"T" + r(0): "1", "V" + r(0): "1", // contractor semi-skilled
			"Z" + r(0): "3", "AA" + r(0): "1", "AB" + r(0): "4", // grand total on day 3
			"K" + r(2): "1", "T" + r(2): "1", "AB" + r(2): "2", // (iii) migrants
			"F" + r(3): "1", "G" + r(3): "1", "E" + r(3): "0", "AB" + r(3): "1", // (iv) fixed term
		}
		for cell, w := range want {
			if got := pre[cell].Value; got != w {
				t.Errorf("%s %s: %q (why %q), want %q", tc.id, cell, got, why[cell], w)
			}
		}
		// Part A by label: the period is never written into the LIN cell.
		for _, fl := range f.Fields {
			if strings.HasPrefix(fl.Label, "2. Period of the Return") && !strings.Contains(pre[fl.ID].Value, " to ") {
				t.Errorf("%s period %s: %+v", tc.id, fl.ID, pre[fl.ID])
			}
			if strings.HasPrefix(fl.Label, "EPF Code No.") && pre[fl.ID].Value != "MHPUN0012345" {
				t.Errorf("%s EPF code %s: %+v", tc.id, fl.ID, pre[fl.ID])
			}
		}
	}
	// A record without a skill category: the split columns say why, the
	// grand totals still fill.
	emps[0].SkillCategory = ""
	f := wbtSchemaForm(t, "C-OSH-XVII")
	d := &wbData{loc: loc, ds: ds, months: []string{"2026-05"}, end: time.Date(2026, 12, 31, 0, 0, 0, 0, time.UTC), emps: map[string]workforce.Employee{}, records: recs}
	for _, e := range emps {
		d.emps[e.Code] = e
	}
	pre, why, _ := wbComputePrefill(f, d)
	if _, ok := pre["E34"]; ok || !strings.Contains(why["E34"], "skill category missing") {
		t.Errorf("E34 without skill: %+v %q", pre["E34"], why["E34"])
	}
	if pre["AB34"].Value != "4" {
		t.Errorf("AB34: %+v", pre["AB34"])
	}
}

// Sections F-I of the Labour Code annual return: exits by recorded reason,
// maternity, bonus paid in the year and accidents, all from the dataset.
func TestWorkbenchAnnualReturnSectionsFI(t *testing.T) {
	emps := []workforce.Employee{
		{Code: "E1", Gender: "M", DOB: "1990-01-01", DOL: "2026-03-10", TerminationReason: "Dismissed for misconduct"},
		{Code: "E2", Gender: "M", DOB: "1990-01-01", DOL: "2026-04-30", TerminationReason: "Retrenchment"},
		{Code: "E3", Gender: "F", DOB: "1990-01-01", DOL: "2026-06-15", TerminationReason: "Resigned"},
		{Code: "E4", Gender: "F", DOB: "1990-01-01", DOL: "2026-07-31", TerminationReason: "Services terminated"},
		{Code: "E5", Gender: "F", DOB: "1990-01-01"},
		{Code: "E6", Gender: "F", DOB: "1990-01-01", DOL: "2025-12-31", TerminationReason: "Dismissed"}, // left before the year
	}
	rec := func(code, period string) workforce.MonthRecord {
		return workforce.MonthRecord{EmployeeCode: code, LocationID: "L1", Period: period}
	}
	r5 := rec("E5", "2026-05")
	r5.Attendance = []string{"ML", "ML"}
	r5.Maternity = &workforce.MaternityCase{BonusDate: "2026-05-20", BonusAmount: "3500.00"}
	r4 := rec("E4", "2026-02")
	r4.LeaveDays = map[string]string{"ML": "0"}
	r1 := rec("E1", "2026-02")
	r1.Accidents = []workforce.Accident{{Date: "2026-02-03", DaysAbsent: "1"}, {Date: "2026-02-20", ReturnDate: "2026-02-25"}}
	b := rec("E2", "2026-01")
	b.Bonus = &workforce.BonusCase{AccountingYear: "2024-25", Eligible: "Y", PujaInterimPaid: "1000.00", NetPayable: "5997.20", PaymentDate: "2025-10-15"} // paid before the year
	recs := []workforce.MonthRecord{r1, rec("E2", "2026-02"), rec("E3", "2026-02"), r4, r5, rec("E6", "2026-01")}
	bonusRecs := []workforce.MonthRecord{b,
		{EmployeeCode: "E5", LocationID: "L1", Period: "2026-10", Bonus: &workforce.BonusCase{AccountingYear: "2025-26", Eligible: "Y", NetPayable: "7000.00", PaymentDate: "2026-10-20"}},
		{EmployeeCode: "E3", LocationID: "L1", Period: "2026-10", Bonus: &workforce.BonusCase{AccountingYear: "2025-26", Eligible: "Y", PujaInterimPaid: "500.00", NetPayable: "4500.50", PaymentDate: "2026-11-02"}},
		{EmployeeCode: "E4", LocationID: "L1", Period: "2026-10", Bonus: &workforce.BonusCase{AccountingYear: "2025-26", Eligible: "N"}},
	}
	ds := &workforce.Dataset{Name: "synthetic", Employees: emps, Months: append(append([]workforce.MonthRecord{}, recs...), bonusRecs...)}
	var months []string
	for m := 1; m <= 12; m++ {
		months = append(months, fmt.Sprintf("2026-%02d", m))
	}
	for _, id := range []string{"C-OSH-XVII", "C-SS-XXIII"} {
		f := wbtSchemaForm(t, id)
		d := &wbData{loc: workforce.Location{ID: "L1", Name: "Site"}, ds: ds, months: months, end: time.Date(2026, 12, 31, 0, 0, 0, 0, time.UTC),
			emps: map[string]workforce.Employee{}, records: recs}
		for _, e := range emps {
			d.emps[e.Code] = e
		}
		pre, why, _ := wbComputePrefill(f, d)
		want := map[string]string{
			"F. The Industrial Relations: — Dismissed":                                                      "1",
			"F. The Industrial Relations: — Retrenched":                                                     "1",
			"F. The Industrial Relations: — Discharged /Terminated or Removed":                              "1",
			"F. The Industrial Relations: — Grand Total":                                                    "3",
			"G. Details pertaining to maternity benefit: — No. of female employees":                         "4",
			"G. Details pertaining to maternity benefit: — No. of female employees availed maternity leave": "1",
			"G. Details pertaining to maternity benefit: — No. of female employees paid medical bonus":      "1",
			"H. Details of payment of bonus: — No. of employees covered under the Bonus provision":          "2",
			"H. Details of payment of bonus: — Total amount of bonus actually paid":                         "12000.50",
			"H. Details of payment of bonus: — Date on which the Bonus paid":                                "02-11-2026, 20-10-2026",
			"I. Details of accidents, dangerous occurrence and notifiable diseases: — Total number of accidents by which a person injured is prevented from working for a period of 48 hours or more as per section 10 of the OSH&WC Code, 2020.": "1",
		}
		found := 0
		for _, fl := range f.Fields {
			w, ok := want[fl.Label]
			if !ok {
				continue
			}
			found++
			if pre[fl.ID].Value != w {
				t.Errorf("%s %s %q: %q (why %q), want %q", id, fl.ID, fl.Label, pre[fl.ID].Value, why[fl.ID], w)
			}
		}
		if found != len(want) {
			t.Errorf("%s: %d of %d labels found", id, found, len(want))
		}
	}
	// A leaver without a recorded reason: the exit counts are left to the
	// user, with the reason.
	emps[3].TerminationReason = ""
	f := wbtSchemaForm(t, "C-OSH-XVII")
	d := &wbData{loc: workforce.Location{ID: "L1"}, ds: ds, months: months, end: time.Date(2026, 12, 31, 0, 0, 0, 0, time.UTC), emps: map[string]workforce.Employee{}, records: recs}
	for _, e := range emps {
		d.emps[e.Code] = e
	}
	pre, why, _ := wbComputePrefill(f, d)
	if _, ok := pre["W65"]; ok || !strings.Contains(why["W65"], "reason for leaving not recorded for 1") {
		t.Errorf("W65 with a leaver without reason: %+v %q", pre["W65"], why["W65"])
	}
}
