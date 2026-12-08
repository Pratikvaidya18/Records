package statutory

import (
	"fmt"
	"strconv"
	"strings"

	"interim-registers/workforce"
)

// notLeave are day marks that are not leave with wages.
var notLeave = map[string]bool{"": true, "P": true, "A": true, "WO": true, "H": true, "HD": true, "LOP": true, "LWP": true}

var namedLeave = map[string]bool{"EL": true, "CL": true, "SL": true, "ML": true}

// leaveDayType returns the leave type taken on day n (1-based) and whether
// it was a half day, from the month's day marks. "" = no leave that day.
func leaveDayType(m *workforce.MonthRecord, n int) (string, bool) {
	if n < 1 || n > len(m.Attendance) {
		return "", false
	}
	mark := strings.ToUpper(strings.TrimSpace(m.Attendance[n-1]))
	if mark == "HD" {
		if t := m.LeaveHalfDay[strconv.Itoa(n)]; t != "" {
			return t, true
		}
		return "", false
	}
	if notLeave[mark] {
		return "", false
	}
	return mark, false
}

func leaveTypeMatches(typ, mark string) bool {
	switch typ {
	case "all":
		return mark != ""
	case "authorised": // any leave other than sickness (OSH Code Form XX "Authorised leave")
		return mark != "" && mark != "SL"
	case "other":
		return mark != "" && !namedLeave[mark]
	}
	return mark == typ
}

type leaveSpell struct {
	from, to int
	halfs    []int
}

// leaveSpells groups the month's leave days of a type into runs of
// consecutive days.
func leaveSpells(m *workforce.MonthRecord, typ string) []leaveSpell {
	var out []leaveSpell
	for n := 1; n <= len(m.Attendance); n++ {
		mark, half := leaveDayType(m, n)
		if !leaveTypeMatches(typ, mark) {
			continue
		}
		if k := len(out); k > 0 && out[k-1].to == n-1 {
			out[k-1].to = n
		} else {
			out = append(out, leaveSpell{from: n, to: n})
		}
		if half {
			out[len(out)-1].halfs = append(out[len(out)-1].halfs, n)
		}
	}
	return out
}

// leaveTaken prints the leave availed in the month, read from the day marks
// (the Leave sheet paints its spells onto them): availed = days (half days
// count 0.5), dates = the spells as ranges, from / to = each spell's first
// / last date, joined with "; " in the same order. ok is false for the
// opening / earned / closing balances (leaveAccount).
func leaveTaken(m *workforce.MonthRecord, typ, field string) (string, bool) {
	if field != "availed" && field != "dates" && field != "from" && field != "to" {
		return "", false
	}
	if len(m.Period) != 7 {
		return "", true
	}
	spells := leaveSpells(m, typ)
	if field == "availed" {
		if len(spells) == 0 {
			if v := m.LeaveDays[typ]; v != "" { // counts without day marks
				return v, true
			}
			return "", true
		}
		halves := 0
		for _, s := range spells {
			halves += 2*(s.to-s.from+1) - len(s.halfs)
		}
		if halves%2 == 0 {
			return strconv.Itoa(halves / 2), true
		}
		return fmt.Sprintf("%d.5", halves/2), true
	}
	date := func(n int) string { return fmt.Sprintf("%02d-%s-%s", n, m.Period[5:7], m.Period[:4]) }
	var parts []string
	for _, s := range spells {
		switch field {
		case "from":
			parts = append(parts, date(s.from))
		case "to":
			parts = append(parts, date(s.to))
		case "dates":
			p := date(s.from)
			if s.to != s.from {
				p += " to " + date(s.to)
			}
			if len(s.halfs) > 0 {
				var hs []string
				for _, h := range s.halfs {
					hs = append(hs, fmt.Sprintf("%02d", h))
				}
				p += " (half day " + strings.Join(hs, ", ") + ")"
			}
			parts = append(parts, p)
		}
	}
	return strings.Join(parts, "; "), true
}
