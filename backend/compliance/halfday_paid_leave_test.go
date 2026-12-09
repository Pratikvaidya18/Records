package compliance

import (
	"testing"

	"interim-registers/workforce"
)

// Team gap 14: a half day whose other half is paid CL (attendance HD, Leave
// sheet CL for that day, leave_days CL 0.5) and full-day CL marks must not
// raise the days and leave reconciliation findings; real mismatches still do.
func TestHalfDayPaidCLNoFalsePositives(t *testing.T) {
	e := eng_(t)
	E := []workforce.Employee{emp("E1")}
	build := func() workforce.MonthRecord {
		m := month("E1", "L-KA", "2026-11", map[string]string{"basic": "15000"}, nil)
		att := make([]string, 30)
		for i := range att {
			att[i] = "P"
		}
		for _, d := range []int{1, 8, 15, 22, 29} {
			att[d-1] = "WO"
		}
		att[11] = "HD"  // day 12: half worked, other half CL
		att[19] = "CL"  // day 20: full CL
		att[20] = "LOP" // day 21: unpaid
		m.Attendance = att
		m.LeaveHalfDay = map[string]string{"12": "CL"}
		m.LeaveDays = map[string]string{"CL": "1.5", "LOP": "1"}
		m.DaysWorked = "22.5"
		m.DaysPayable = "29"
		m.WeeklyOffs = "5"
		m.Holidays = "0"
		return m
	}
	checks := []string{"XDOM-133", "PREM_LEAVE", "ATTE-049", "DQ-008", "FREE_ATTENDANCE_COUNT"}
	m := build()
	r := e.Validate(ds(E, m), []workforce.Location{locKA}, nil, workforce.TierPremium)
	for _, c := range checks {
		if fs := findings(r, c); len(fs) != 0 {
			t.Errorf("%s on a consistent half-day + paid CL month: %+v", c, fs)
		}
	}
	// A payroll that counts the HD + paid CL day as a whole day worked.
	m = build()
	m.DaysWorked = "23"
	r = e.Validate(ds(E, m), []workforce.Location{locKA}, nil, workforce.TierPremium)
	if fs := findings(r, "FREE_ATTENDANCE_COUNT"); len(fs) != 0 {
		t.Errorf("days worked 23 (half day + paid CL half as 1): %+v", fs)
	}
	m.DaysWorked = "24"
	r = e.Validate(ds(E, m), []workforce.Location{locKA}, nil, workforce.TierPremium)
	if fs := findings(r, "FREE_ATTENDANCE_COUNT"); len(fs) != 1 {
		t.Errorf("days worked 24 is still a mismatch: %+v", fs)
	}
	// Real mismatches are still reported.
	m = build()
	m.DaysPayable = "30"
	m.LeaveDays = map[string]string{"CL": "2.5", "LOP": "1"}
	r = e.Validate(ds(E, m), []workforce.Location{locKA}, nil, workforce.TierPremium)
	if fs := findings(r, "XDOM-133"); len(fs) != 1 || fs[0].Observed != "30" {
		t.Errorf("days payable 30 vs 29 on the marks must be reported: %+v", fs)
	}
	if fs := findings(r, "PREM_LEAVE"); len(fs) != 1 || fs[0].Expected != "2.5" {
		t.Errorf("leave days 3.5 vs 2.5 on the marks must be reported: %+v", fs)
	}
	m = build()
	m.DaysPayable = "31"
	r = e.Validate(ds(E, m), []workforce.Location{locKA}, nil, workforce.TierPremium)
	if fs := findings(r, "ATTE-049"); len(fs) != 1 || fs[0].Expected != "29" {
		t.Errorf("days payable 31 vs 22.5 + 1.5 + 5 must be reported (±1): %+v", fs)
	}
	m = build()
	m.Attendance[2] = "ZZ"
	r = e.Validate(ds(E, m), []workforce.Location{locKA}, nil, workforce.TierPremium)
	if fs := findings(r, "DQ-008"); len(fs) != 1 {
		t.Errorf("an unknown mark is still reported: %+v", fs)
	}
}
