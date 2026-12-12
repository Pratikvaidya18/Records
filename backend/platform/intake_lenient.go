// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

import (
	"encoding/json"
	"math/big"

	"interim-registers/workforce"
	"regexp"
	"strings"
)

// Lenient intake. A value that real client files carry (a date followed by
// "Half Day", paise written to three places, a rupee sign, a grouping comma)
// is read when its meaning is clear. The adjustment is kept as an intake
// note: it is listed on the advisory (rule DQ-016) and does not reject the
// file. A value that cannot be read at all is still an error for a
// structural column and a note for every other column (see readSheet).

// dateLead matches a date at the start of a cell: ISO YYYY-MM-DD, or a
// day-first DD-MM-YYYY / DD/MM/YYYY / DD.MM.YYYY. The rest is the suffix.
var (
	dateLeadISO = regexp.MustCompile(`^((?:19|20)[0-9]{2})-([0-9]{1,2})-([0-9]{1,2})(.*)$`)
	dateLeadDMY = regexp.MustCompile(`^([0-9]{1,2})[-/.]([0-9]{1,2})[-/.]((?:19|20)[0-9]{2})(.*)$`)
	timeSuffix  = regexp.MustCompile(`^(?:t|at\s*)?[0-9]{1,2}[:.][0-9]{2}(?:[:.][0-9]{2})?(?:\.[0-9]+)?\s*(?:am|pm|hrs?|z|[+-][0-9]{2}:?[0-9]{2})?$`)
)

// halfDayWords are suffixes that mean the day was a half day.
var halfDayWords = map[string]string{
	"half day": "half day", "halfday": "half day", "half-day": "half day", "half": "half day", "hd": "half day", "h/d": "half day", "h.d": "half day",
	"0.5": "half day", ".5": "half day", "½": "half day", "0.5 day": "half day",
	"1st half": "first half", "first half": "first half", "fh": "first half", "fn": "first half (forenoon)", "forenoon": "first half (forenoon)", "am": "first half (forenoon)",
	"2nd half": "second half", "second half": "second half", "sh": "second half", "an": "second half (afternoon)", "afternoon": "second half (afternoon)", "pm": "second half (afternoon)",
}

// dateSuffix describes what followed a valid date in a cell.
type dateSuffix struct {
	Raw     string // the suffix as written, trimmed
	HalfDay string // "" or the half-day reading ("half day", "first half (forenoon)", ...)
	Time    bool   // a clock time followed the date
}

// splitDateSuffix reads a date at the start of v. It returns the ISO date
// and what followed it. The ISO form is never reordered. A day-first date
// (14-11-2026) is read as day, month, year, the way Indian payroll writes it.
// ok is false when v does not start with a real date.
func splitDateSuffix(v string) (iso string, suf dateSuffix, dayFirst bool, ok bool) {
	v = strings.TrimSpace(v)
	var y, m, d, rest string
	if p := dateLeadISO.FindStringSubmatch(v); p != nil {
		y, m, d, rest = p[1], p[2], p[3], p[4]
	} else if p := dateLeadDMY.FindStringSubmatch(v); p != nil {
		d, m, y, rest = p[1], p[2], p[3], p[4]
		dayFirst = true
	} else {
		return "", dateSuffix{}, false, false
	}
	// The date must end at a boundary: "2026-11-145" is not a date.
	if rest != "" {
		c := rest[0]
		if c >= '0' && c <= '9' {
			return "", dateSuffix{}, false, false
		}
	}
	iso = y + "-" + pad2(m) + "-" + pad2(d)
	if !validDate(iso) {
		return "", dateSuffix{}, false, false
	}
	suf = classifyDateSuffix(rest)
	return iso, suf, dayFirst, true
}

func pad2(s string) string {
	if len(s) == 1 {
		return "0" + s
	}
	return s
}

// classifyDateSuffix names a suffix: a half-day marker, a clock time, or
// other trailing text (for example "to 2026-11-16" or a remark).
func classifyDateSuffix(rest string) dateSuffix {
	raw := strings.TrimSpace(rest)
	s := strings.ToLower(raw)
	s = strings.Trim(s, " \t-–,;:|/")
	s = strings.TrimSpace(strings.Trim(s, "()[]{}"))
	out := dateSuffix{Raw: raw}
	if s == "" {
		out.Raw = ""
		return out
	}
	if hd, ok := halfDayWords[s]; ok {
		out.HalfDay = hd
		return out
	}
	// "09:30 AM", "T09:30:00", "10.45 hrs"
	if timeSuffix.MatchString(strings.ReplaceAll(s, " ", "")) || timeSuffix.MatchString(s) {
		out.Time = true
		return out
	}
	// "(HD) CL", "half day leave": a half-day word among other words.
	for _, w := range strings.FieldsFunc(s, func(r rune) bool { return r == ' ' || r == '(' || r == ')' || r == '[' || r == ']' || r == ',' }) {
		if hd, ok := halfDayWords[w]; ok && w != "am" && w != "pm" && w != "half" {
			out.HalfDay = hd
			return out
		}
	}
	if strings.Contains(s, "half day") || strings.Contains(s, "1st half") || strings.Contains(s, "2nd half") {
		out.HalfDay = "half day"
	}
	return out
}

// lenientDate reads a date cell. It returns the ISO date and a note when
// something was set aside, or an error message when no date can be read.
func lenientDate(v string) (string, string, string) {
	v = strings.TrimSpace(v)
	if validDate(v) {
		return v, "", ""
	}
	iso, suf, dayFirst, ok := splitDateSuffix(v)
	if !ok {
		return "", "", "date must be YYYY-MM-DD"
	}
	if dayFirst {
		// The day-month-year order must be unambiguous (the day is above 12,
		// or day and month are equal), as for the plain date cell: a wrong
		// month would print silently on a register.
		if d, m := iso[8:10], iso[5:7]; d <= "12" && d != m {
			return "", "", "date " + v + " can be read day-first or month-first; write it as YYYY-MM-DD"
		}
	}
	var parts []string
	if dayFirst {
		parts = append(parts, "read as day-month-year")
	}
	switch {
	case suf.HalfDay != "":
		parts = append(parts, "the date is kept and "+strconvQuote(suf.Raw)+" is recorded as a "+suf.HalfDay)
	case suf.Time:
		parts = append(parts, "the time "+strconvQuote(suf.Raw)+" is not part of the date and was set aside")
	case suf.Raw != "":
		parts = append(parts, "the text after the date ("+strconvQuote(suf.Raw)+") was set aside")
	}
	note := ""
	if len(parts) > 0 {
		note = "date " + strconvQuote(v) + " read as " + iso + ": " + strings.Join(parts, "; ")
	}
	return iso, note, ""
}

// isHalfDaySuffix reports whether a raw date cell carries a half-day marker.
func isHalfDaySuffix(v string) bool {
	if validDate(strings.TrimSpace(v)) {
		return false
	}
	_, suf, _, ok := splitDateSuffix(v)
	return ok && suf.HalfDay != ""
}

var (
	lenientNumRe   = regexp.MustCompile(`^-?[0-9]+(\.[0-9]+)?$`)
	lenientGroupRe = regexp.MustCompile(`^-?[0-9]{1,3}(,[0-9]{2,3})+(\.[0-9]+)?$`)
)

// lenientAmount reads a money or day count that parseMoney refused: a
// rupee sign or "Rs.", grouping commas (1,25,000.50 or 125,000.50) and more
// than two decimal places (rounded half up to paise). It returns the value
// in hundredths and a note, or ok=false when it is not a number.
func lenientAmount(v string) (int64, string, bool) {
	s := strings.TrimSpace(v)
	low := strings.ToLower(s)
	for _, p := range []string{"₹", "rs.", "rs", "inr"} {
		if strings.HasPrefix(low, p) {
			s = strings.TrimSpace(s[len(p):])
			low = strings.ToLower(s)
		}
	}
	s = strings.TrimSuffix(strings.TrimSuffix(s, "/-"), "-/")
	s = strings.TrimSpace(s)
	var changes []string
	if s != strings.TrimSpace(v) {
		changes = append(changes, "currency sign removed")
	}
	if strings.Contains(s, ",") {
		if !lenientGroupRe.MatchString(s) {
			return 0, "", false
		}
		s = strings.ReplaceAll(s, ",", "")
		changes = append(changes, "grouping commas removed")
	}
	if !lenientNumRe.MatchString(s) {
		return 0, "", false
	}
	r, ok := new(big.Rat).SetString(s)
	if !ok {
		return 0, "", false
	}
	if _, frac, _ := strings.Cut(s, "."); len(frac) > 2 {
		changes = append(changes, "rounded to 2 decimal places")
	}
	// round half away from zero to hundredths
	h := new(big.Rat).Mul(r, big.NewRat(100, 1))
	neg := h.Sign() < 0
	if neg {
		h.Neg(h)
	}
	h.Add(h, big.NewRat(1, 2))
	n := new(big.Int).Quo(h.Num(), h.Denom())
	if !n.IsInt64() || n.Int64() > 999999999999999 {
		return 0, "", false
	}
	out := n.Int64()
	if neg {
		out = -out
	}
	note := ""
	if len(changes) > 0 {
		note = "value " + strconvQuote(v) + " read as " + fmtMoney(out) + " (" + strings.Join(changes, "; ") + ")"
	}
	return out, note, true
}

// remoteLocation reports a location cell that names no establishment: a
// remote or work-from-home person. Such a person stays on the registers of
// the establishment that keeps their records.
func remoteLocation(v string) bool {
	s := strings.ToLower(strings.TrimSpace(v))
	s = strings.NewReplacer("-", " ", "_", " ", ".", " ", "/", " ").Replace(s)
	s = strings.Join(strings.Fields(s), " ")
	switch s {
	case "wfh", "remote", "work from home", "home", "work from anywhere", "wfa", "home office", "remote worker", "field", "na", "n a", "not applicable":
		return true
	}
	return false
}

// intakeNotes converts parse notes for the dataset. It is never nil, so a
// response always carries a list.
func intakeNotes(in []uploadError) []workforce.IntakeNote {
	out := make([]workforce.IntakeNote, 0, len(in))
	for _, n := range in {
		out = append(out, workforce.IntakeNote{Sheet: n.Sheet, Row: n.Row, Column: n.Column, Message: n.Message})
	}
	return out
}

// withIntakeNotes adds the intake notes to a dataset summary response.
func withIntakeNotes(sum any, notes []workforce.IntakeNote) any {
	m, ok := sum.(map[string]any)
	if !ok {
		b, err := json.Marshal(sum)
		if err != nil || json.Unmarshal(b, &m) != nil || m == nil {
			return sum
		}
	}
	if notes == nil {
		notes = []workforce.IntakeNote{}
	}
	m["intake_notes"] = notes
	return m
}
