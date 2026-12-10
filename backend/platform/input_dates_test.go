package platform

import (
	"strconv"
	"strings"
	"testing"
)

func TestParseDateCell(t *testing.T) {
	cases := []struct {
		in      string
		numeric bool
		want    string
		errHas  string
	}{
		{"2026-09-03", false, "2026-09-03", ""},
		{" 2026-09-03 ", false, "2026-09-03", ""},
		{"2026/09/03", false, "2026-09-03", ""},
		{"2026/9/3", false, "2026-09-03", ""},
		{"2026-09-03 00:00:00", false, "2026-09-03", ""},
		{"2026-09-03T14:30", false, "2026-09-03", ""},
		{"46268", true, "2026-09-03", ""},           // Excel date cell
		{"46268.5", true, "2026-09-03", ""},         // Excel date-time cell (noon)
		{"46268.999988426", true, "2026-09-03", ""}, // 23:59:59
		{"25-09-2026", false, "2026-09-25", ""},     // day above 12: only one reading
		{"25/09/2026", false, "2026-09-25", ""},
		{"25.09.2026", false, "2026-09-25", ""},
		{"5/5/2026", false, "2026-05-05", ""}, // day = month
		{"03-09-2026", false, "", "can be read as 2026-09-03 or 2026-03-09"},
		{"09/25/2026", false, "", "not a valid day-month-year date"}, // US order
		{"31-02-2026", false, "", "not a valid date"},
		{"2026-02-30", false, "", "date must be YYYY-MM-DD"},
		{"2026-09-03 Half Day", false, "", "date must be YYYY-MM-DD"}, // markers only where allowed (HalfDay columns)
		{"tomorrow", false, "", "date must be YYYY-MM-DD"},
		{"0", true, "", "not a valid date"},
		// the month written out: nothing to guess
		{"10-Oct-2024", false, "2024-10-10", ""},
		{"04-Mar-1979", false, "1979-03-04", ""},
		{"18 April 2023", false, "2023-04-18", ""},
		{"1 Sep 2026", false, "2026-09-01", ""},
		{"1st September 2026", false, "2026-09-01", ""},
		{"10/Oct/2024", false, "2024-10-10", ""},
		{"10.Oct.2024", false, "2024-10-10", ""},
		{"Oct 10, 2024", false, "2024-10-10", ""},
		{"October 10 2024", false, "2024-10-10", ""},
		{"2024-Oct-10", false, "2024-10-10", ""},
		{"29-Feb-2024", false, "2024-02-29", ""},
		{"31-Feb-2024", false, "", "not a valid date"},
		{"29-Feb-2023", false, "", "not a valid date"},
		{"10-Octo-2024", false, "", "date must be YYYY-MM-DD"},
		{"10 Oct 24", false, "", "date must be YYYY-MM-DD"}, // two-digit years are not guessed
	}
	for _, c := range cases {
		got, msg := normCell(colSpec{Name: "d", Kind: kDate}, xcell{V: c.in, Numeric: c.numeric})
		if got != c.want || (c.errHas == "") != (msg == "") || (c.errHas != "" && !strings.Contains(msg, c.errHas)) {
			t.Errorf("%q numeric=%v: got %q %q, want %q %q", c.in, c.numeric, got, msg, c.want, c.errHas)
		}
	}
}

func TestSplitHalfDay(t *testing.T) {
	cases := []struct {
		in   string
		rest string
		half bool
	}{
		{"2026-09-03 Half Day", "2026-09-03", true},
		{"2026-09-03 half-day", "2026-09-03", true},
		{"2026-09-03 HALFDAY", "2026-09-03", true},
		{"2026-09-03 Half", "2026-09-03", true},
		{"2026-09-03 HD", "2026-09-03", true},
		{"2026-09-03HD", "2026-09-03", true},
		{"2026-09-03 (Half Day)", "2026-09-03", true},
		{"2026-09-03 - half day", "2026-09-03", true},
		{"2026-09-03, half day", "2026-09-03", true},
		{"2026-09-03 1/2", "2026-09-03", true},
		{"2026-09-03 ½", "2026-09-03", true},
		{"2026-09-03 AM half", "2026-09-03", true},
		{"2026-09-03 PM Half Day", "2026-09-03", true},
		{"2026-09-03 first half", "2026-09-03", true},
		{"2026-09-03 2nd half", "2026-09-03", true},
		{"2026-09-03 Half Day (AM)", "2026-09-03", true},
		{"03-09-2026 Half Day", "03-09-2026", true},
		{"CL Half Day", "CL", true},
		{"CL HD", "CL", true},
		{"CL (Half Day)", "CL", true},
		{"2026-09-03", "2026-09-03", false},
		{"Half Day", "Half Day", false}, // nothing before the marker
		{"SHD", "SHD", false},           // a leave code, not S + half day
		{"CHALF", "CHALF", false},
		{"CL", "CL", false},
	}
	for _, c := range cases {
		rest, half := splitHalfDay(c.in)
		if rest != c.rest || half != c.half {
			t.Errorf("%q: got %q %v, want %q %v", c.in, rest, half, c.rest, c.half)
		}
	}
}

func leaveRaw(rows ...[]string) map[string]rawSheet {
	raw := karmaUploadBase()
	raw["Locations"] = rawOf("Locations", []string{"location_name", "state", "city", "establishment_types", "weekly_off"},
		[]string{"Synthetic site", "Tamil Nadu", "Chennai", "shop", "6-day"})
	all := append([][]string{{"employee_code", "location_name", "from_date", "to_date", "abbreviation", "days"}}, rows...)
	raw["Leave"] = rawOf("Leave", all...)
	return raw
}

func TestLeaveHalfDays(t *testing.T) {
	cases := []struct {
		name   string
		row    []string
		cl     string // LeaveDays["CL"]
		att    map[int]string
		errCol string
	}{
		{"single half day by date suffix", []string{"S1", "Synthetic site", "2026-09-03 Half Day", "2026-09-03", "CL", "0.5"}, "0.5", map[int]string{3: "HD"}, ""},
		{"half day on to_date only", []string{"S1", "Synthetic site", "2026-09-03", "2026-09-03 HD", "CL", ""}, "0.5", map[int]string{3: "HD"}, ""},
		{"spell ending in a half day", []string{"S1", "Synthetic site", "2026-09-03", "2026-09-04 (Half Day)", "CL", "1.5"}, "1.5", map[int]string{3: "CL", 4: "HD"}, ""},
		{"spell starting with a half day", []string{"S1", "Synthetic site", "2026-09-03 PM half", "2026-09-05", "CL", "2.5"}, "2.5", map[int]string{3: "HD", 4: "CL", 5: "CL"}, ""},
		{"both ends half", []string{"S1", "Synthetic site", "2026-09-03 half", "2026-09-04 half", "CL", "1"}, "1", map[int]string{3: "HD", 4: "HD"}, ""},
		{"half-day abbreviation", []string{"S1", "Synthetic site", "2026-09-03", "2026-09-04", "CL Half Day", "1"}, "1", map[int]string{3: "HD", 4: "HD"}, ""},
		{"day-first text with half-day", []string{"S1", "Synthetic site", "15-09-2026 Half Day", "15-09-2026", "CL", "0.5"}, "0.5", map[int]string{15: "HD"}, ""},
		{"whole days unchanged", []string{"S1", "Synthetic site", "2026-09-03", "2026-09-04", "CL", "2"}, "2", map[int]string{3: "CL", 4: "CL"}, ""},
		{"half day but days says 1", []string{"S1", "Synthetic site", "2026-09-03 Half Day", "2026-09-03", "CL", "1"}, "", nil, "days"},
		// 03-09-2026 reads as 3 Sep or 9 Mar; the muster has September only, so
		// it is 3 Sep, and the half day is kept
		{"ambiguous day-first settled by the muster", []string{"S1", "Synthetic site", "03-09-2026 Half Day", "03-09-2026", "CL", ""}, "0.5", map[int]string{3: "HD"}, ""},
		{"ambiguous with a slash and half-day wording", []string{"S1", "Synthetic site", "04/09/2026 Half Day", "04/09/2026 Half Day", "CL", "0.5"}, "0.5", map[int]string{4: "HD"}, ""},
		{"month name with half day", []string{"S1", "Synthetic site", "10-Sep-2026 Half Day", "10-Sep-2026", "CL", "0.5"}, "0.5", map[int]string{10: "HD"}, ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			pu, errs := parseUpload(leaveRaw(c.row), nil, "test", false)
			if c.errCol != "" {
				// advisory-only: the file is saved and the problem is an intake note
				if len(errs) > 0 {
					t.Fatalf("refused (should be an intake note): %+v", errs)
				}
				got := ""
				for _, n := range pu.notes {
					if n.Sheet == "Leave" && strings.Contains(c.errCol, n.Column) {
						got += n.Column + " "
					}
				}
				for _, col := range strings.Fields(c.errCol) {
					if !strings.Contains(got, col) {
						t.Fatalf("want a note on %s, got %q (%+v)", col, got, pu.notes)
					}
				}
				return
			}
			if len(errs) > 0 {
				t.Fatalf("errors %+v", errs)
			}
			m := pu.months[0]
			// how the muster was completed is a data note, never the printed Remarks
			if m.Remarks != "" {
				t.Fatalf("Remarks %q: the muster-completion note must not print as a remark", m.Remarks)
			}
			if m.LeaveDays["CL"] != c.cl {
				t.Fatalf("CL days %q want %q (%+v)", m.LeaveDays["CL"], c.cl, m.LeaveDays)
			}
			for d, want := range c.att {
				if m.Attendance[d-1] != want {
					t.Fatalf("day %d = %q want %q (%v)", d, m.Attendance[d-1], want, m.Attendance[:8])
				}
				// a half day keeps its leave type for the leave register
				if want == "HD" && m.LeaveHalfDay[strconv.Itoa(d)] != "CL" {
					t.Fatalf("day %d half-day leave type %q (%v)", d, m.LeaveHalfDay[strconv.Itoa(d)], m.LeaveHalfDay)
				}
			}
		})
	}
}

// An Excel date-time cell on the Leave sheet is read as its date.
func TestLeaveExcelDateTimeCell(t *testing.T) {
	raw := leaveRaw()
	sh := raw["Leave"]
	sh.rows = append(sh.rows, []xcell{{V: "S1"}, {V: "Synthetic site"}, {V: "46268.375", Numeric: true}, {V: "46269.75", Numeric: true}, {V: "SL"}})
	raw["Leave"] = sh
	pu, errs := parseUpload(raw, nil, "test", false)
	if len(errs) > 0 {
		t.Fatalf("errors %+v", errs)
	}
	m := pu.months[0]
	if m.Attendance[2] != "SL" || m.Attendance[3] != "SL" || m.LeaveDays["SL"] != "2" {
		t.Fatalf("attendance %v leave %v", m.Attendance[:6], m.LeaveDays)
	}
}

// A malformed value in a required column is reported once (its format), not
// also as "required value is missing". On the Leave sheet it is an intake
// note (advisory), not a refusal.
func TestRequiredDateErrorReportedOnce(t *testing.T) {
	raw := leaveRaw([]string{"S1", "Synthetic site", "next week", "2026-09-04", "CL", ""})
	_, errs := parseUpload(raw, nil, "test", false)
	if len(errs) != 0 {
		t.Fatalf("a bad leave date is an intake note, not a refusal: %+v", errs)
	}
	pu, _ := parseUpload(raw, nil, "test", false)
	n := 0
	for _, e := range pu.notes {
		if e.Sheet == "Leave" && e.Column == "from_date" {
			n++
			if strings.Contains(e.Message, "is missing") {
				t.Fatalf("format problem also reported as missing: %+v", pu.notes)
			}
		}
	}
	if n != 1 {
		t.Fatalf("want one from_date note, got %d: %+v", n, pu.notes)
	}
}

// An ambiguous leave date that fits no month of the muster, or fits two, is
// not guessed: the upload is refused with both readings (or, where non-
// structural problems are intake notes, the spell is simply not painted).
func TestLeaveAmbiguousDateNotGuessed(t *testing.T) {
	notGuessed := func(name string, raw map[string]rawSheet, readings string) {
		t.Helper()
		pu, errs := parseUpload(raw, nil, "test", false)
		if len(errs) > 0 {
			if !strings.Contains(errs[0].Message, "can be read as"+readings) {
				t.Errorf("%s: errors %+v", name, errs)
			}
			return
		}
		for _, m := range pu.months {
			for d, mark := range m.Attendance {
				if mark == "CL" || mark == "HD" {
					t.Errorf("%s: day %d painted %s from an ambiguous date", name, d+1, mark)
				}
			}
		}
	}
	// 04-05-2026 is 4 May or 5 April; the muster has September only
	notGuessed("neither fits", leaveRaw([]string{"S1", "Synthetic site", "04-05-2026 Half Day", "04-05-2026", "CL", ""}), "")
	// both readings in the muster
	raw := leaveRaw([]string{"S1", "Synthetic site", "03-09-2026 Half Day", "03-09-2026", "CL", ""})
	raw["Monthly"] = rawOf("Monthly", []string{"employee_code", "location_name", "period", "gross", "total_deductions", "net_paid"},
		[]string{"S1", "Synthetic site", "2026-09", "20000.00", "0.00", "20000.00"},
		[]string{"S1", "Synthetic site", "2026-03", "20000.00", "0.00", "20000.00"})
	notGuessed("both fit", raw, " 2026-09-03 or 2026-03-09")
}
