// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package statutory

import (
	"testing"

	"interim-registers/workforce"
)

// Leave-with-wages payment columns (OSH&WC Central Form XX cols 12 and 14,
// Factories Form 20, KA S&E Forms F/H): the leave-wage payment date, its
// "date / amount", and the in-lieu payment to a worker discharged in the
// period. Not paid / not discharged is blank by design (never reported).
func TestLeavePaymentColumns(t *testing.T) {
	e := cfEntry("x-lww", "emp.name", "calc.leave_wages_paid_in", "calc.leave_wages_paid", "calc.leave_in_lieu")
	emps := []workforce.Employee{{Code: "E1", Name: "Asha"}, {Code: "E2", Name: "Ravi", DOL: "2026-09-20"}, {Code: "E3", Name: "Mala", DOL: "2026-09-25"}}
	months := []workforce.MonthRecord{
		{EmployeeCode: "E1", Period: "2026-09", PaymentDate: "2026-10-05", Earnings: map[string]string{"leave_wages": "2400.00"}},
		{EmployeeCode: "E2", Period: "2026-09", PaymentDate: "2026-09-22", Earnings: map[string]string{"leave_encashment": "5100.00"}},
		{EmployeeCode: "E3", Period: "2026-09", Earnings: map[string]string{"leave_encashment": "900.00", "leave_wages": "0.00"}},
	}
	for _, b := range []string{"calc.leave_wages_paid_in", "calc.leave_wages_paid", "calc.leave_in_lieu"} {
		res, _ := newResolver(workforce.RenderRequest{Period: "2026-09"})
		if !res.knownColumnBinding(b) {
			t.Errorf("%s not known", b)
		}
	}
	m, err := buildModel(workforce.RenderRequest{Entry: e, Period: "2026-09", Employees: emps, Months: months})
	if err != nil {
		t.Fatal(err)
	}
	want := [][]string{
		{"Asha", "05-10-2026", "05-10-2026 / 2400.00", ""}, // D5: DD-MM-YYYY on registers
		{"Ravi", "", "", "22-09-2026 / 5100.00"},
		{"Mala", "", "", ""},
	}
	for i, w := range want {
		for j := range w {
			if m.Rows[i][j] != w[j] {
				t.Errorf("row %d col %d: %q, want %q", i, j, m.Rows[i][j], w[j])
			}
		}
	}
	// E3 was paid in lieu without a payment date: a missing fact.
	if len(missingFor(m.Missing, "E3", "calc.leave_in_lieu")) != 1 {
		t.Error("in-lieu payment without a date must be reported missing")
	}
	if len(missingFor(m.Missing, "E1", "calc.leave_in_lieu")) != 0 || len(missingFor(m.Missing, "E2", "calc.leave_wages_paid")) != 0 {
		t.Error("blank-by-design cells must not be reported")
	}
}
