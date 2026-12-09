package platform

import (
	"strings"
	"testing"
)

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
	pu, errs := parseUpload(raw, nil, "test", false)
	// A leave row on a day already marked P is an advisory on that row, not a
	// rejection of the upload: the mark stays, nothing is painted over it.
	if len(errs) != 0 {
		t.Fatalf("a leave row on a marked day must not reject the upload: %+v", errs)
	}
	m := pu.months[0]
	if m.Attendance[2] != "P" || m.LeaveDays["CL"] != "" {
		t.Fatalf("day 3 = %q, CL %q: the leave was written over the muster", m.Attendance[2], m.LeaveDays["CL"])
	}
	if !strings.Contains(m.MusterNote, "Leave row 2") || !strings.Contains(m.MusterNote, "2026-09-03 is already marked P") {
		t.Fatalf("no row-level advisory: %q", m.MusterNote)
	}
}

// The same on a spell: only the clashing day is skipped, the rest is written,
// and a day already marked L (the same leave) is no clash at all.
func TestLeaveRowOverMarkedDayIsAdvisoryPerDay(t *testing.T) {
	raw := karmaUploadBase()
	raw["Locations"] = rawOf("Locations", []string{"location_name", "state", "city", "establishment_types", "weekly_off"},
		[]string{"Synthetic site", "Tamil Nadu", "Chennai", "shop", "6-day"})
	raw["Attendance"] = rawOf("Attendance", []string{"employee_code", "location_name", "period", "d2", "d3"},
		[]string{"S1", "Synthetic site", "2026-09", "P", "CL"})
	raw["Leave"] = rawOf("Leave",
		[]string{"employee_code", "location_name", "from_date", "to_date", "abbreviation"},
		[]string{"S1", "Synthetic site", "2026-09-02", "2026-09-04", "CL"})
	pu, errs := parseUpload(raw, nil, "test", false)
	if len(errs) != 0 {
		t.Fatalf("errors %+v", errs)
	}
	m := pu.months[0]
	if m.Attendance[1] != "P" || m.Attendance[2] != "CL" || m.Attendance[3] != "CL" {
		t.Fatalf("attendance %v", m.Attendance[:5])
	}
	if strings.Count(m.MusterNote, "already marked") != 1 || !strings.Contains(m.MusterNote, "2026-09-02") {
		t.Fatalf("note %q", m.MusterNote)
	}
}
