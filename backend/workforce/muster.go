package workforce

import (
	"strconv"
	"strings"
	"time"
)

// A leave register does not say who was present. Once the leave days are
// marked, the other days are filled from the location's week:
// a 5-day week is off on Saturday and Sunday, a 6-day week on Sunday,
// and a staggered week on the day named for that place or that person.
// Every remaining day is present. If the wage row gives a number of days,
// present days are reduced from the end of the month so the muster shows
// the same number, and the difference is absent.

var unpaidLeave = map[string]bool{"LOP": true, "LWP": true, "A": true}

func WeekdayName(s string) (time.Weekday, bool) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "sunday", "sun":
		return time.Sunday, true
	case "monday", "mon":
		return time.Monday, true
	case "tuesday", "tue", "tues":
		return time.Tuesday, true
	case "wednesday", "wed":
		return time.Wednesday, true
	case "thursday", "thu", "thur", "thurs":
		return time.Thursday, true
	case "friday", "fri":
		return time.Friday, true
	case "saturday", "sat":
		return time.Saturday, true
	default:
		return 0, false
	}
}

func CanonicalWeekday(s string) string {
	d, ok := WeekdayName(s)
	if !ok {
		return ""
	}
	return d.String()
}

// WeeklyOff reports whether this calendar day is the off day.
// An empty pattern is an error: the day is not guessed.
func WeeklyOff(pattern, placeDay, personDay string, d time.Time) (bool, string) {
	switch strings.ToLower(strings.TrimSpace(pattern)) {
	case "5-day", "5day", "sat_sun", "saturday and sunday":
		return d.Weekday() == time.Saturday || d.Weekday() == time.Sunday, ""
	case "6-day", "6day", "sunday":
		return d.Weekday() == time.Sunday, ""
	case "staggered":
		name := personDay
		if strings.TrimSpace(name) == "" {
			name = placeDay
		}
		off, ok := WeekdayName(name)
		if !ok {
			return false, "say which day is the weekly off for this staggered week"
		}
		return d.Weekday() == off, ""
	default:
		return false, "choose a 5-day week, a 6-day week, or a staggered weekly off for this location"
	}
}

// CompleteFromLeave fills a month that came from a leave register.
// Days already marked are kept. It returns a note when the wage-row
// day count cannot be reached, and an error when the weekly off is unknown.
func CompleteFromLeave(m *MonthRecord, pattern, placeDay, personDay, doj, dol string) (string, string) {
	t, err := time.Parse("2006-01", m.Period)
	if err != nil {
		return "", "the wage month is not a month"
	}
	dim := t.AddDate(0, 1, -1).Day()
	if len(m.Attendance) < dim {
		att := make([]string, dim)
		copy(att, m.Attendance)
		m.Attendance = att
	}
	var joined, left time.Time
	if doj != "" {
		joined, _ = time.Parse("2006-01-02", doj)
	}
	if dol != "" {
		left, _ = time.Parse("2006-01-02", dol)
	}
	for day := 1; day <= dim; day++ {
		d := time.Date(t.Year(), t.Month(), day, 0, 0, 0, 0, time.UTC)
		if !joined.IsZero() && d.Before(joined) {
			continue
		}
		if !left.IsZero() && d.After(left) {
			continue
		}
		if m.Attendance[day-1] != "" {
			continue
		}
		off, why := WeeklyOff(pattern, placeDay, personDay, d)
		if why != "" {
			return "", why
		}
		if off {
			m.Attendance[day-1] = "WO"
		} else {
			m.Attendance[day-1] = "P"
		}
	}
	note := fitDays(m)
	if m.WeeklyOffs == "" {
		m.WeeklyOffs = strconv.Itoa(countMark(m.Attendance, "WO"))
	}
	if m.DaysWorked == "" {
		m.DaysWorked = strconv.Itoa(countMark(m.Attendance, "P"))
	}
	if m.DaysPayable == "" {
		m.DaysPayable = strconv.Itoa(countMark(m.Attendance, "P") + paidLeave(m.Attendance))
	}
	return note, ""
}

func fitDays(m *MonthRecord) string {
	var notes []string
	if n, ok := wholeDays(m.DaysWorked); ok {
		notes = append(notes, trimPresent(m, n, "worked")...)
	}
	if n, ok := wholeDays(m.DaysPayable); ok {
		for countMark(m.Attendance, "P")+paidLeave(m.Attendance) > n {
			if !markLastPresent(m, "A") {
				notes = append(notes, "the wage row says "+m.DaysPayable+" days payable, and the muster still has more paid days after leave and weekly offs")
				break
			}
		}
		if got := countMark(m.Attendance, "P") + paidLeave(m.Attendance); got < n {
			notes = append(notes, "the wage row says "+m.DaysPayable+" days payable; the muster shows "+strconv.Itoa(got)+" after leave and weekly offs")
		}
	}
	return strings.Join(notes, " ")
}

func trimPresent(m *MonthRecord, target int, word string) []string {
	for countMark(m.Attendance, "P") > target {
		if !markLastPresent(m, "A") {
			break
		}
	}
	if got := countMark(m.Attendance, "P"); got < target {
		return []string{"the wage row says " + strconv.Itoa(target) + " days " + word + "; the muster shows " + strconv.Itoa(got) + " present after leave and weekly offs"}
	}
	return nil
}

func markLastPresent(m *MonthRecord, as string) bool {
	for i := len(m.Attendance) - 1; i >= 0; i-- {
		if m.Attendance[i] == "P" {
			m.Attendance[i] = as
			return true
		}
	}
	return false
}

func countMark(att []string, code string) int {
	n := 0
	for _, c := range att {
		if c == code {
			n++
		}
	}
	return n
}

func paidLeave(att []string) int {
	n := 0
	for _, c := range att {
		if c == "" || c == "P" || c == "WO" || c == "H" || c == "HD" || unpaidLeave[c] {
			continue
		}
		n++
	}
	return n
}

func wholeDays(s string) (int, bool) {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0, false
	}
	if i := strings.IndexByte(s, '.'); i >= 0 {
		s = s[:i]
	}
	n, err := strconv.Atoi(s)
	if err != nil || n < 0 || n > 31 {
		return 0, false
	}
	return n, true
}
