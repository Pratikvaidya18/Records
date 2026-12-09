// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

import (
	"strconv"
	"strings"
)

// resolveLeaveDates settles a day-month-year date on the Leave sheet that
// reads two ways (12/11/2026 is 12 Nov or 11 Dec) by the muster: when only
// one reading falls in a month the employee has a wage row for in this
// upload, that is the date. The cell is rewritten to YYYY-MM-DD, keeping a
// half-day marker, so the row is read as if it had been typed that way. When
// both or neither reading fits the muster the cell is left as it is and is
// refused with the usual message naming both readings. Nothing is guessed.
func resolveLeaveDates(sh sheetSpec, raw rawSheet, months func(employeeCode string) map[string]bool) rawSheet {
	if len(raw.rows) < 2 {
		return raw
	}
	col := map[string]int{}
	for i, h := range raw.rows[0] {
		if n := strings.ToLower(strings.TrimSpace(h.V)); n != "" && sh.col(n) >= 0 {
			if _, dup := col[n]; !dup {
				col[n] = i
			}
		}
	}
	ec, ok := col["employee_code"]
	if !ok {
		return raw
	}
	out := rawSheet{name: raw.name, rows: make([][]xcell, len(raw.rows))}
	copy(out.rows, raw.rows)
	for r := 1; r < len(out.rows); r++ {
		row := out.rows[r]
		if ec >= len(row) {
			continue
		}
		have := months(strings.TrimSpace(row[ec].V))
		if len(have) == 0 {
			continue
		}
		var cp []xcell
		for _, name := range []string{"from_date", "to_date"} {
			i, ok := col[name]
			if !ok || i >= len(row) || row[i].Numeric || row[i].Formula {
				continue
			}
			rest, half := splitHalfDay(row[i].V)
			m := dmyRe.FindStringSubmatch(strings.TrimSpace(rest))
			if m == nil {
				continue
			}
			a, _ := strconv.Atoi(m[1])
			b, _ := strconv.Atoi(m[2])
			dayFirst, okDF := ymd(m[3], m[2], m[1])
			monthFirst, okMF := ymd(m[3], m[1], m[2])
			if !okDF || !okMF || a == b || a > 12 {
				continue // not ambiguous
			}
			var pick string
			switch {
			case have[dayFirst[:7]] && !have[monthFirst[:7]]:
				pick = dayFirst
			case have[monthFirst[:7]] && !have[dayFirst[:7]]:
				pick = monthFirst
			default:
				continue
			}
			if half {
				pick += " Half Day"
			}
			if cp == nil {
				cp = append([]xcell(nil), row...)
			}
			cp[i] = xcell{V: pick}
		}
		if cp != nil {
			out.rows[r] = cp
		}
	}
	return out
}

// employeeMonths lists, for an employee code, the periods (YYYY-MM) of the
// wage rows read from this upload.
func (pu *parsedUpload) employeeMonths(code string) map[string]bool {
	out := map[string]bool{}
	for _, m := range pu.months {
		if m.EmployeeCode == code {
			out[m.Period] = true
		}
	}
	return out
}

func appendNote(cur, add string) string {
	if cur == "" {
		return add
	}
	return cur + " " + add
}
