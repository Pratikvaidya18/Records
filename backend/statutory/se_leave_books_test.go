package statutory

import (
	"testing"

	"interim-registers/workforce"
)

// S&E leave books (state law, not subsumed by the Labour Codes): the columns
// rebound by tools/catalogue/se_leave_bindings.py fill from the month's
// leave account and day marks.
func TestSELeaveBooksFilled(t *testing.T) {
	att := make([]string, 30)
	for i := range att {
		att[i] = "P"
	}
	att[2], att[3], att[4] = "EL", "EL", "EL" // 03-05 Sep
	emps := []workforce.Employee{{Code: "E1", Name: "Asha Synthetic", DOJ: "2024-04-01"}}
	month := workforce.MonthRecord{EmployeeCode: "E1", Period: "2026-09", Attendance: att, DaysWorked: "27", Gross: "18000.00",
		LeaveOpening: "10", LeaveEarned: "1.5", LeaveClosing: "8.5", Earnings: map[string]string{}, Deductions: map[string]string{}}
	for id, want := range map[string]map[string]string{
		"se-andhra-pradesh-andhra-pradesh-leave-format":          {"c05": "11.5"},
		"se-telangana-telangana-leave-format":                    {"c05": "11.5"},
		"se-chhattisgarh-form-i-register-of-leave":               {"c04": "03-09-2026", "c05": "05-09-2026"},
		"se-madhya-pradesh-form-i-leave-register-madhya-pradesh": {"c04": "03-09-2026", "c05": "05-09-2026"},
		"se-gujarat-gujarat-leave-format":                        {"c02": "03-09-2026 to 05-09-2026"},
		"se-haryana-form-15-leave-book":                          {"c13": "18000.00", "c19": "03-09-2026", "c20": "05-09-2026"},
		"se-new-delhi-form-i-leave-register":                     {"c05": "8.5", "c11": "8.5"},
		"se-rajasthan-form-8-leave-format":                       {"c13": "8.5"},
		"se-uttar-pradesh-form-h-leave-noida":                    {"c02": "10", "c03": "1.5", "c05": "03-09-2026", "c06": "05-09-2026", "c07": "8.5"},
	} {
		e := libEntry(t, id)
		m, err := buildModel(workforce.RenderRequest{Entry: e, Period: "2026-09", Employees: emps, Months: []workforce.MonthRecord{month}})
		if err != nil {
			t.Fatalf("%s: %v", id, err)
		}
		if len(m.Rows) == 0 {
			t.Fatalf("%s: no rows", id)
		}
		for j, c := range e.Columns {
			if w, ok := want[c.Key]; ok && m.Rows[0][j] != w {
				t.Errorf("%s %s (%s): %q, want %q", id, c.Key, c.Label, m.Rows[0][j], w)
			}
		}
	}
}
