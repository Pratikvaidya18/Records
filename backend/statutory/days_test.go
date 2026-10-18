package statutory

import (
	"testing"
)

func TestDayThirtyOneIsNotDropped(t *testing.T) {
	entry := musterEntry("")
	req := syntheticRequest(entry)
	req.Period = "2026-10"
	for i := range req.Months {
		req.Months[i].Period = "2026-10"
		req.Months[i].Attendance = append(req.Months[i].Attendance, "P")
	}
	doc, err := prepare(req)
	if err != nil {
		t.Fatal(err)
	}
	cols := doc.Model.Columns
	i30, i31 := -1, -1
	for i, c := range cols {
		switch c.Binding {
		case "att.day:30":
			i30 = i
		case "att.day:31":
			i31 = i
		}
	}
	if i31 != i30+1 {
		t.Fatalf("day 31 column at %d, day 30 at %d", i31, i30)
	}
	if v := doc.Model.Rows[0][i31]; v != "P" {
		t.Fatalf("day 31 printed %q", v)
	}
	if len(entry.Columns) != len(cols)-1 {
		t.Fatal("catalogue entry mutated or wrong column count")
	}
	// A 30-day month and a 28-day month leave the grid as drawn.
	for _, p := range []string{"2026-09", "2026-02"} {
		e := completeDayColumns(entry, p)
		if len(e.Columns) != len(entry.Columns) {
			t.Fatalf("%s: columns changed", p)
		}
	}
	if e := completeDayColumns(cardEntry(""), "2026-10"); len(e.Columns) != len(cardEntry("").Columns) {
		t.Fatal("non-attendance format changed")
	}
}
