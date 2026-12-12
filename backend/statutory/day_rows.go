package statutory

import (
	"strconv"
	"strings"

	"interim-registers/workforce"
)

// Day rows: an attendance card or attendance-cum-wage slip (e.g. the
// Maharashtra Minimum Wages Rules 1963, rule 27(2) attendance-cum-wage slip)
// prints one row per day of the month for one worker. Its columns use
//
//	day.date, day.in, day.out, day.mark     the row's day (left half)
//	day2.date, day2.in, day2.out, day2.mark the right half of a two-up card
//
// A two-up card (days 1-15 on the left, 16-31 on the right, as the source
// prints them) has day2.* columns; otherwise the rows run 1..days.

const dayRowSplit = 15

func dayRowBinding(b string) bool {
	half, f, ok := strings.Cut(b, ".")
	if !ok || (half != "day" && half != "day2") {
		return false
	}
	switch f {
	case "date", "in", "out", "mark":
		return true
	}
	return false
}

// dayRowCounts returns how many rows a worker gets (0 = not a day-row
// format) and the split day of a two-up card (0 = one column of days).
func dayRowCounts(e workforce.FormatEntry, days int) (rows, split int) {
	left, right := false, false
	for _, c := range e.Columns {
		if dayRowBinding(c.Binding) {
			left = left || strings.HasPrefix(c.Binding, "day.")
			right = right || strings.HasPrefix(c.Binding, "day2.")
		}
	}
	switch {
	case left && right:
		rows = dayRowSplit
		if days-dayRowSplit > rows {
			rows = days - dayRowSplit
		}
		return rows, dayRowSplit
	case left || right:
		return days, 0
	}
	return 0, 0
}

// dayCell resolves a day-row binding through the per-day attendance facts
// (att.day:<n>, att.in:<n>, att.out:<n>), so the rules for a day before
// joining or a day of absence are the same as in the muster roll.
func (r *resolver) dayCell(b string, rc rowCtx) (string, int) {
	half, f, _ := strings.Cut(b, ".")
	n := rc.day
	if half == "day2" {
		n = rc.day2
	}
	if n < 1 || n > r.days {
		return "", resBlank // no such day on this row
	}
	switch f {
	case "date":
		return strconv.Itoa(n), resOK
	case "mark":
		return r.cell("att.day:"+strconv.Itoa(n), rc)
	}
	return r.cell("att."+f+":"+strconv.Itoa(n), rc)
}
