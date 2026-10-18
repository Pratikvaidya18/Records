package statutory

import (
	"strconv"
	"time"

	"interim-registers/workforce"
)

// completeDayColumns extends a daily attendance grid to every day of the
// period month. Many owner sheets were drawn for a 30-day month (for example
// a sheet named "nov"), so a 31-day month would otherwise lose day 31 with no
// missing fact. The added columns follow the last day column and have no
// template cell, so the XLSX falls back to a generated workbook with that
// reason recorded instead of overwriting the template's next column. The
// catalogue entry is copied, never mutated.
func completeDayColumns(e workforce.FormatEntry, period string) workforce.FormatEntry {
	t, err := time.Parse("2006-01", period)
	if err != nil {
		return e
	}
	days := t.AddDate(0, 1, -1).Day()
	last, maxDay := -1, 0
	for i, c := range e.Columns {
		if m := attDayRe.FindStringSubmatch(c.Binding); m != nil {
			if d, _ := strconv.Atoi(m[1]); d > maxDay {
				last, maxDay = i, d
			}
		}
	}
	if last < 0 || maxDay >= days {
		return e
	}
	src := e.Columns[last]
	cols := append([]workforce.Column{}, e.Columns[:last+1]...)
	for d := maxDay + 1; d <= days; d++ {
		cols = append(cols, workforce.Column{Key: "day" + strconv.Itoa(d), Label: strconv.Itoa(d), Group: src.Group, Binding: "att.day:" + strconv.Itoa(d), Repeat: "days"})
	}
	e.Columns = append(cols, e.Columns[last+1:]...)
	return e
}
