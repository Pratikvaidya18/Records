package platform

import "testing"

func TestLeaveRegisterPaintsAttendanceDays(t *testing.T) {
	raw := karmaUploadBase()
	raw["Locations"] = rawOf("Locations", []string{"location_name", "state", "city", "establishment_types", "weekly_off"},
		[]string{"Synthetic site", "Tamil Nadu", "Chennai", "shop", "6-day"})
	raw["Leave"] = rawOf("Leave",
		[]string{"employee_code", "location_name", "from_date", "to_date", "abbreviation", "days"},
		[]string{"S1", "Synthetic site", "2026-09-03", "2026-09-04", "cl", "2"})
	pu, errs := parseUpload(raw, nil, "test", false)
	if len(errs) > 0 {
		t.Fatalf("errors %+v", errs)
	}
	m := pu.months[0]
	if m.Attendance[0] != "P" || m.Attendance[2] != "CL" || m.Attendance[3] != "CL" || m.Attendance[5] != "WO" {
		t.Fatalf("attendance %+v", m.Attendance[:7])
	}
	if m.LeaveDays["CL"] != "2" || m.DaysWorked != "24" {
		t.Fatalf("days %+v worked %s", m.LeaveDays, m.DaysWorked)
	}
}

func TestLeaveRegisterMatchesWageDays(t *testing.T) {
	raw := karmaUploadBase()
	raw["Locations"] = rawOf("Locations", []string{"location_name", "state", "city", "establishment_types", "weekly_off"},
		[]string{"Synthetic site", "Tamil Nadu", "Chennai", "shop", "6-day"})
	raw["Monthly"] = rawOf("Monthly",
		[]string{"employee_code", "location_name", "period", "gross", "total_deductions", "net_paid", "days_worked"},
		[]string{"S1", "Synthetic site", "2026-09", "20000.00", "0.00", "20000.00", "22"})
	raw["Leave"] = rawOf("Leave",
		[]string{"employee_code", "location_name", "from_date", "to_date", "abbreviation"},
		[]string{"S1", "Synthetic site", "2026-09-03", "2026-09-04", "CL"})
	pu, errs := parseUpload(raw, nil, "test", false)
	if len(errs) > 0 {
		t.Fatalf("errors %+v", errs)
	}
	p, a := 0, 0
	for _, c := range pu.months[0].Attendance {
		if c == "P" {
			p++
		}
		if c == "A" {
			a++
		}
	}
	if p != 22 || a != 2 {
		t.Fatalf("present %d absent %d", p, a)
	}
}

func TestLeaveRegisterDoesNotInventPresentOrOverwrite(t *testing.T) {
	raw := karmaUploadBase()
	raw["Attendance"] = rawOf("Attendance", []string{"employee_code", "location_name", "period", "d3"},
		[]string{"S1", "Synthetic site", "2026-09", "P"})
	raw["Leave"] = rawOf("Leave",
		[]string{"employee_code", "location_name", "from_date", "to_date", "abbreviation"},
		[]string{"S1", "Synthetic site", "2026-09-03", "2026-09-03", "CL"})
	_, errs := parseUpload(raw, nil, "test", false)
	if len(errs) != 1 || errs[0].Column != "from_date" {
		t.Fatalf("errors %+v", errs)
	}
}
