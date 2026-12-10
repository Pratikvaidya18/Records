package platform

import (
	"strings"
	"testing"
)

// rawOf builds a raw sheet from string rows (header first).
func rawOf(name string, rows ...[]string) rawSheet {
	rs := rawSheet{name: name}
	for _, r := range rows {
		var cells []xcell
		for _, v := range r {
			cells = append(cells, xcell{V: v})
		}
		rs.rows = append(rs.rows, cells)
	}
	return rs
}

func karmaUploadBase() map[string]rawSheet {
	return map[string]rawSheet{
		"Locations": rawOf("Locations", []string{"location_name", "state", "city", "establishment_types"},
			[]string{"Synthetic site", "Tamil Nadu", "Chennai", "shop"}),
		"Employees": rawOf("Employees",
			[]string{"employee_code", "name", "location_name", "surname", "home_state", "displacement_allowance", "journey_paid_date"},
			[]string{"S1", "Synthetic One", "Synthetic site", "One", "Odisha", "5250", "2023-06-12"}),
		"Monthly": rawOf("Monthly",
			[]string{"employee_code", "location_name", "period", "gross", "total_deductions", "net_paid", "rate_basic", "rate_da",
				"wage_period_kind", "payment_ref", "leave_cl_closing", "leave_sl_earned", "deduct_society", "earn_leave_wages"},
			[]string{"S1", "Synthetic site", "2026-09", "20000.00", "0.00", "20000.00", "15000", "3000.5",
				"Monthly", "SYN-UTR-1", "3", "0.5", "250", "1200"}),
	}
}

// The Labour Code fields upload from the template columns; older workbooks
// without them still upload (every new column and the Bonus sheet are optional).
func TestUploadKarmaFields(t *testing.T) {
	raw := karmaUploadBase()
	raw["Attendance"] = rawOf("Attendance", []string{"employee_code", "location_name", "period", "d1", "t1", "t2"},
		[]string{"S1", "Synthetic site", "2026-09", "P", "08:00 - 16:30", ""})
	raw["Bonus"] = rawOf("Bonus", []string{"employee_code", "location_name", "period", "accounting_year", "eligible", "amount", "payment_date"},
		[]string{"S1", "Synthetic site", "2026-09", "2025-26", "y", "6997.2", "2026-09-30"})
	pu, errs := parseUpload(raw, nil, "test", false)
	if len(errs) > 0 {
		t.Fatalf("errors %+v", errs)
	}
	e, m := pu.employees[0], pu.months[0]
	if e.Surname != "One" || e.HomeState != "Odisha" || e.DisplacementAllowance != "5250.00" || e.JourneyPaidDate != "2023-06-12" {
		t.Fatalf("employee %+v", e)
	}
	if m.Rates["basic"] != "15000.00" || m.Rates["da"] != "3000.50" || m.WagePeriodKind != "monthly" || m.PaymentRef != "SYN-UTR-1" ||
		m.LeaveClosingBy["CL"] != "3" || m.LeaveEarnedBy["SL"] != "0.5" || m.Deductions["society"] != "250.00" || m.Earnings["leave_wages"] != "1200.00" {
		t.Fatalf("month %+v", m)
	}
	if len(m.InOut) != 30 || m.InOut[0] != "08:00-16:30" || m.InOut[1] != "" {
		t.Fatalf("in-out %q", m.InOut)
	}
	if m.Bonus == nil || m.Bonus.AccountingYear != "2025-26" || m.Bonus.Eligible != "Y" || m.Bonus.Amount != "6997.20" {
		t.Fatalf("bonus %+v", m.Bonus)
	}
	if _, ok := m.Rates["allowances"]; ok {
		t.Error("blank rate became a value")
	}

	// Without the new columns and sheets the upload is unchanged.
	pu, errs = parseUpload(map[string]rawSheet{
		"Locations": karmaUploadBase()["Locations"],
		"Employees": rawOf("Employees", []string{"employee_code", "name", "location_name"}, []string{"S1", "Synthetic One", "Synthetic site"}),
		"Monthly": rawOf("Monthly", []string{"employee_code", "location_name", "period", "gross", "total_deductions", "net_paid"},
			[]string{"S1", "Synthetic site", "2026-09", "1.00", "0.00", "1.00"}),
	}, nil, "test", false)
	if len(errs) > 0 || pu.months[0].Rates != nil || pu.months[0].InOut != nil || pu.months[0].Bonus != nil {
		t.Fatalf("old workbook: %+v %+v", errs, pu)
	}
}

// A bad time in-out or accounting year is an intake note: the value is not
// read and the file is saved. A day that does not exist is still an error.
func TestUploadKarmaFieldsRejectsBadValues(t *testing.T) {
	raw := karmaUploadBase()
	raw["Attendance"] = rawOf("Attendance", []string{"employee_code", "location_name", "period", "t1", "t31"},
		[]string{"S1", "Synthetic site", "2026-09", "8:00-16:30", "08:00-16:30"})
	raw["Bonus"] = rawOf("Bonus", []string{"employee_code", "location_name", "period", "accounting_year"},
		[]string{"S1", "Synthetic site", "2026-09", "2025-27"})
	_, errs := parseUpload(raw, nil, "test", false)
	var got []string
	for _, e := range errs {
		got = append(got, e.Sheet+"/"+e.Column+": "+e.Message)
	}
	all := strings.Join(got, "\n")
	if !strings.Contains(all, "Attendance/t31: day 31 does not exist") || strings.Contains(all, "HH:MM") || strings.Contains(all, "YYYY-YY") {
		t.Errorf("errors\n%s", all)
	}
	delete(raw, "Attendance")
	raw["Attendance"] = rawOf("Attendance", []string{"employee_code", "location_name", "period", "t1"},
		[]string{"S1", "Synthetic site", "2026-09", "8:00-16:30"})
	pu, errs := parseUpload(raw, nil, "test", false)
	if len(errs) > 0 {
		t.Fatalf("rejected: %v", errs)
	}
	var notes []string
	for _, n := range pu.notes {
		notes = append(notes, n.Sheet+"/"+n.Column+": "+n.Message)
	}
	all = strings.Join(notes, "\n")
	for _, want := range []string{"Attendance/t1: value \"8:00-16:30\" not read: time in-out must be HH:MM-HH:MM", "Bonus/accounting_year: accounting year \"2025-27\" is not YYYY-YY"} {
		if !strings.Contains(all, want) {
			t.Errorf("missing note %q in\n%s", want, all)
		}
	}
}
