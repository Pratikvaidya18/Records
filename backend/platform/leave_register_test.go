package platform

import "testing"

func TestLeaveRegisterPaintsAttendanceDays(t *testing.T) {
	raw := karmaUploadBase()
	raw["Leave"] = rawOf("Leave",
		[]string{"employee_code", "location_name", "from_date", "to_date", "abbreviation", "days"},
		[]string{"S1", "Synthetic site", "2026-09-03", "2026-09-04", "cl", "2"})
	pu, errs := parseUpload(raw, nil, "test", false)
	if len(errs) > 0 {
		t.Fatalf("errors %+v", errs)
	}
	m := pu.months[0]
	if m.Attendance[0] != "" || m.Attendance[2] != "CL" || m.Attendance[3] != "CL" {
		t.Fatalf("attendance %+v", m.Attendance[:5])
	}
	if m.LeaveDays["CL"] != "2" {
		t.Fatalf("leave days %+v", m.LeaveDays)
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
