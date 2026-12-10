// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

import (
	"math"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// Date cells in the input workbook.
//
// The stored form is always YYYY-MM-DD. What arrives can be:
//   - text YYYY-MM-DD (the documented form), or YYYY/MM/DD;
//   - an Excel date cell (a serial number), including a date-time cell,
//     whose fraction is the time of day and is dropped;
//   - text "YYYY-MM-DD HH:MM[:SS]" (a date-time typed or exported as text);
//   - text DD-MM-YYYY, DD/MM/YYYY or DD.MM.YYYY, accepted only when the
//     order cannot be misread (the day is above 12, or day and month are
//     equal); otherwise the row is refused with a message naming both
//     readings, because 03-04-2026 is 3 April in India and 4 March in a US
//     locale and a wrong month would print silently on a register;
//   - text with the month written out: 10-Oct-2024, 10 Oct 2024, 18 April 2023,
//     Oct 10, 2024, 2024-Oct-10 (no ambiguity, so they are read as written);
//   - on the Leave sheet only, any of the above followed by a half-day
//     marker ("Half Day", "HD", "Half", "1/2", "½", "(Half Day)", "AM half",
//     "first half", ...). Excel turns a typed date into a date cell, and
//     adding "Half Day" makes the cell text, which used to be refused.

var (
	dmyRe      = regexp.MustCompile(`^(\d{1,2})[-/.](\d{1,2})[-/.](\d{4})$`)
	ymdSlashRe = regexp.MustCompile(`^(\d{4})/(\d{1,2})/(\d{1,2})$`)
	ymdTimeRe  = regexp.MustCompile(`^(\d{4}-\d{2}-\d{2})[ T]\d{1,2}:\d{2}(:\d{2}(\.\d+)?)?$`)
	// half-day marker at the end of a cell, after a space, comma, dash or
	// opening bracket; matched case-insensitively on the trimmed text.
	// a month written out leaves nothing to guess: 10-Oct-2024, 18 April 2023
	dMonYRe   = regexp.MustCompile(`^(\d{1,2})(?:st|nd|rd|th)?[-/. ,]+([A-Za-z]{3,9})\.?[-/. ,]+(\d{4})$`)
	monDYRe   = regexp.MustCompile(`^([A-Za-z]{3,9})\.?[-/. ]+(\d{1,2})(?:st|nd|rd|th)?,?[-/. ]+(\d{4})$`)
	yMonDRe   = regexp.MustCompile(`^(\d{4})[-/. ]([A-Za-z]{3,9})\.?[-/. ](\d{1,2})$`)
	halfDayRe = regexp.MustCompile(`(?i)[\s,;\-–(\[]*\(?\s*(?:` +
		`(?:first|second|1st|2nd|am|pm|morning|afternoon|fn|an)\s*[-\s]?\s*half(?:\s*day)?` +
		`|half[\s\-]*day(?:\s*[\-(]?\s*(?:am|pm|first|second|1st|2nd|fn|an)\s*\)?)?` +
		`|halfday|half|hd|h/d|1/2|½|0\.5(?:\s*day)?` +
		`)\s*[)\]]?\s*$`)
)

// splitHalfDay removes a trailing half-day marker. It reports whether one
// was found; the rest is returned trimmed.
func splitHalfDay(s string) (string, bool) {
	t := strings.TrimSpace(s)
	loc := halfDayRe.FindStringIndex(t)
	if loc == nil || loc[0] == 0 {
		return t, false
	}
	// The marker must be set off by a separator, or follow a digit
	// ("2026-09-03HD"); "SHD" is a leave code, not "S" + half day.
	first, prev := t[loc[0]], t[loc[0]-1]
	if !strings.ContainsRune(" \t,;-([", rune(first)) && !strings.HasPrefix(t[loc[0]:], "–") && !(prev >= '0' && prev <= '9') {
		return t, false
	}
	return strings.TrimSpace(t[:loc[0]]), true
}

// parseDateCell turns one date cell into YYYY-MM-DD, or a message.
func parseDateCell(x xcell) (string, string) {
	v := strings.TrimSpace(x.V)
	if x.Numeric {
		f, err := strconv.ParseFloat(v, 64)
		if err != nil || math.IsNaN(f) || math.IsInf(f, 0) {
			return "", "not a valid date"
		}
		// a date-time cell: the whole part is the day
		d, ok := excelSerialDate(strconv.FormatFloat(math.Floor(f), 'f', 0, 64))
		if !ok {
			return "", "not a valid date"
		}
		return d, ""
	}
	return parseDateText(v)
}

func parseDateText(v string) (string, string) {
	if validDate(v) {
		return v, ""
	}
	if m := ymdTimeRe.FindStringSubmatch(v); m != nil && validDate(m[1]) {
		return m[1], ""
	}
	if m := ymdSlashRe.FindStringSubmatch(v); m != nil {
		if d, ok := ymd(m[1], m[2], m[3]); ok {
			return d, ""
		}
		return "", "not a valid date"
	}
	if d, ok, bad := monthNameDate(v); ok {
		return d, ""
	} else if bad {
		return "", "not a valid date"
	}
	if m := dmyRe.FindStringSubmatch(v); m != nil {
		a, _ := strconv.Atoi(m[1])
		b, _ := strconv.Atoi(m[2])
		dayFirst, okDF := ymd(m[3], m[2], m[1])
		monthFirst, okMF := ymd(m[3], m[1], m[2])
		switch {
		case okDF && (a > 12 || a == b):
			return dayFirst, ""
		case !okDF && !okMF:
			return "", "not a valid date"
		case okDF && okMF:
			return "", "date " + v + " can be read as " + dayFirst + " or " + monthFirst + "; write it as YYYY-MM-DD"
		case okMF:
			return "", "date " + v + " is not a valid day-month-year date; write it as YYYY-MM-DD"
		}
	}
	return "", "date must be YYYY-MM-DD"
}

var monthNames = map[string]string{
	"jan": "1", "january": "1", "feb": "2", "february": "2", "mar": "3", "march": "3", "apr": "4", "april": "4",
	"may": "5", "jun": "6", "june": "6", "jul": "7", "july": "7", "aug": "8", "august": "8",
	"sep": "9", "sept": "9", "september": "9", "oct": "10", "october": "10", "nov": "11", "november": "11",
	"dec": "12", "december": "12",
}

// monthNameDate reads a date whose month is a name. ok: read; bad: it has
// that shape but the day does not exist (31-Feb-2024).
func monthNameDate(v string) (date string, ok, bad bool) {
	var y, mon, d string
	switch {
	case dMonYRe.MatchString(v):
		m := dMonYRe.FindStringSubmatch(v)
		d, mon, y = m[1], m[2], m[3]
	case monDYRe.MatchString(v):
		m := monDYRe.FindStringSubmatch(v)
		mon, d, y = m[1], m[2], m[3]
	case yMonDRe.MatchString(v):
		m := yMonDRe.FindStringSubmatch(v)
		y, mon, d = m[1], m[2], m[3]
	default:
		return "", false, false
	}
	n, known := monthNames[strings.ToLower(mon)]
	if !known {
		return "", false, false
	}
	if r, good := ymd(y, n, d); good {
		return r, true, false
	}
	return "", false, true
}

func ymd(y, m, d string) (string, bool) {
	yi, _ := strconv.Atoi(y)
	mi, _ := strconv.Atoi(m)
	di, _ := strconv.Atoi(d)
	if mi < 1 || mi > 12 || di < 1 || di > 31 {
		return "", false
	}
	t := time.Date(yi, time.Month(mi), di, 0, 0, 0, 0, time.UTC)
	if t.Day() != di || int(t.Month()) != mi {
		return "", false
	}
	return t.Format("2006-01-02"), true
}

// halfDaySuffix marks, in a parsed row, a date cell that carried a half-day
// marker (vals["from_date"+halfDaySuffix] == "1").
const halfDaySuffix = "#half"

// halfDays reads a day count that is a whole or half number ("2", "2.5",
// "2.50") as a count of half days.
func halfDays(s string) (int, bool) {
	f, err := strconv.ParseFloat(strings.TrimSpace(s), 64)
	if err != nil || f < 0 || math.IsInf(f, 0) {
		return 0, false
	}
	h := f * 2
	if h != math.Trunc(h) {
		return 0, false
	}
	return int(h), true
}

// fmtHalfDays prints a count of half days as days: 5 → "2.5", 4 → "2".
func fmtHalfDays(n int) string {
	if n%2 == 0 {
		return strconv.Itoa(n / 2)
	}
	return strconv.Itoa(n/2) + ".5"
}

// optionalEventSheet: sheets whose rows record something that happens to
// some employees only (an accident). A row there with no real value is not
// a record, and "N/A" is no value.
var optionalEventSheet = map[string]bool{"Accidents": true}

var naValues = map[string]bool{"n/a": true, "na": true, "n.a.": true, "n.a": true, "nil": true, "none": true, "-": true, "--": true, "—": true,
	"not applicable": true, "no accident": true, "no": true}

// isNAValue reports a blank or a "not applicable" mark.
func isNAValue(v string) bool {
	t := strings.ToLower(strings.TrimSpace(v))
	return t == "" || naValues[t]
}

// hasEventValue reports whether a parsed row has any value besides its key.
func hasEventValue(v map[string]string) bool {
	for k, x := range v {
		if !keyTargets[k] && !strings.Contains(k, "#") && strings.TrimSpace(x) != "" {
			return true
		}
	}
	return false
}
