package notices

import (
	"strings"
	"testing"
)

// The Central display set's rest-day and shift tables are filled from the
// hours fields when no rows were entered; entered rows win; with neither,
// the Central rest-day notices report a gap.
func TestRestDaysAndShiftsFromHours(t *testing.T) {
	p := loadPack(t)
	f := map[string]string{"weekly_holiday": "Sunday", "hours_of_work": "09:30 to 18:30", "rest_interval": "13:30 to 14:00"}
	e := Resolve(src("Delhi", "Central", 350, f, nil), p.Calendar)
	rd, sh := e.Lists["rest_days"], e.Lists["shifts"]
	if len(rd) != 1 || rd[0]["rest_day"] != "Sunday" || !strings.HasPrefix(e.ListSources["rest_days"], "computed") {
		t.Fatalf("rest days %v %v", rd, e.ListSources)
	}
	if len(sh) != 1 || sh[0]["from"] != "09:30" || sh[0]["to"] != "18:30" || sh[0]["rest_interval"] != "13:30 to 14:00" || sh[0]["weekly_holiday"] != "Sunday" {
		t.Fatalf("shifts %v", sh)
	}
	for _, g := range p.Decide(e, Options{}).Gaps {
		if strings.Contains(g, "rest-day table") || strings.Contains(g, "shift table") {
			t.Errorf("gap with tables filled: %s", g)
		}
	}
	// entered rows win
	e2 := Resolve(src("Delhi", "Central", 350, f, map[string][]map[string]string{"rest_days": {{"employee_group": "Relay A", "rest_day": "Monday"}}}), p.Calendar)
	if e2.Lists["rest_days"][0]["rest_day"] != "Monday" || e2.ListSources["rest_days"] != "notice_data" {
		t.Errorf("entered rest days overridden: %v", e2.Lists["rest_days"])
	}
	// neither: gaps for the Central rest-day notices and the standing-order shifts
	n := 0
	for _, g := range p.Decide(Resolve(src("Delhi", "Central", 350, nil, nil), p.Calendar), Options{}).Gaps {
		if strings.Contains(g, "rest-day table") || strings.Contains(g, "shift table") {
			n++
		}
	}
	if n != 3 {
		t.Errorf("want 3 table gaps (COW-03, OSH-03, IR-01), got %d", n)
	}
	if a, b := splitHours("09:00-17:00"); a != "09:00" || b != "17:00" {
		t.Errorf("splitHours %q %q", a, b)
	}
}
