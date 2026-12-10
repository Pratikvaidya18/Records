package workforce

import "testing"

func TestHalfDaysCountHalf(t *testing.T) {
	// 2026-09: Sundays 6, 13, 20, 27 off on a 6-day week.
	m := &MonthRecord{Period: "2026-09", Attendance: make([]string, 30), LeaveHalfDay: map[string]string{"12": "CL"}}
	m.Attendance[11] = "HD" // half day CL on the 12th
	m.Attendance[2] = "EL"
	m.Attendance[20] = "HD" // 21st: half day with no leave type, half unpaid
	if _, why := CompleteFromLeave(m, "6-day", "", "", "", ""); why != "" {
		t.Fatal(why)
	}
	// 30 days - 4 WO = 26 days; EL 1, two HD: worked 23 + 0.5 + 0.5 = 24
	if m.DaysWorked != "24" || m.DaysPayable != "25.5" {
		t.Fatalf("worked %s payable %s", m.DaysWorked, m.DaysPayable)
	}
}

func TestHalfDayWageRowFits(t *testing.T) {
	m := &MonthRecord{Period: "2026-09", Attendance: make([]string, 30), DaysWorked: "24.5"}
	if note, why := CompleteFromLeave(m, "6-day", "", "", "", ""); why != "" || note != "" {
		t.Fatalf("%q %q", note, why)
	}
	if got := countMark(m.Attendance, "HD"); got != 1 {
		t.Fatalf("want one HD for the half day, got %d (%v)", got, m.Attendance)
	}
	if w, _ := dayHalves(m); w != 49 {
		t.Fatalf("worked halves %d", w)
	}
}

func TestHalfDaysParse(t *testing.T) {
	for in, want := range map[string]int{"26": 52, "26.5": 53, "26.50": 53, " 0 ": 0} {
		if got, ok := halfDays(in); !ok || got != want {
			t.Errorf("%q -> %d %v", in, got, ok)
		}
	}
	for _, bad := range []string{"26.25", "x", "40", ""} {
		if _, ok := halfDays(bad); ok {
			t.Errorf("%q accepted", bad)
		}
	}
	if FormatHalves(49) != "24.5" || FormatHalves(50) != "25" {
		t.Error("FormatHalves")
	}
}
