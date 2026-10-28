package workforce

import (
	"regexp"
	"strings"
)

// A day on the attendance register is a short mark. The usual marks are
// P, A, L, WO, H and HD. A client may also use their own leave abbreviation
// (CL, SL, EL, PL, and the like). That mark is printed as they wrote it.

var attendanceMark = regexp.MustCompile(`^[A-Z][A-Z0-9./+-]{0,7}$`)

var leaveMarks = map[string]bool{
	"L": true, "CL": true, "SL": true, "EL": true, "PL": true, "ML": true,
	"CO": true, "COMP": true, "C-OFF": true, "LWP": true, "LOP": true,
	"OD": true, "HL": true, "SHL": true, "VL": true, "OL": true,
}

// NormaliseAttendance accepts a day mark. Known words become the short mark.
// A client's own abbreviation is kept. Anything longer than a mark is refused.
func NormaliseAttendance(v string) (string, string) {
	v = strings.TrimSpace(v)
	if v == "" {
		return "", ""
	}
	if strings.ContainsAny(v, "\n\r\t") || len(v) > 12 {
		return "", "a day mark must be a short code such as P, WO, CL or SL"
	}
	u := strings.ToUpper(v)
	switch u {
	case "P", "PR", "PRESENT":
		return "P", ""
	case "A", "AB", "ABS", "ABSENT":
		return "A", ""
	case "L", "LEAVE":
		return "L", ""
	case "WO", "W/O", "OFF", "WEEKLY OFF", "WEEKLYOFF":
		return "WO", ""
	case "H", "HO", "HOLIDAY":
		return "H", ""
	case "HD", "HALF", "HALF DAY", "HALFDAY":
		return "HD", ""
	}
	if attendanceMark.MatchString(u) {
		return u, ""
	}
	return "", "a day mark must be a short code such as P, WO, CL or SL"
}

// AttendanceMatches reports whether a stored day mark is the code a column
// counts. Leave abbreviations count as L, and are still printed as themselves.
func AttendanceMatches(cell, code string) bool {
	if cell == code {
		return true
	}
	return code == "L" && leaveMarks[cell]
}
