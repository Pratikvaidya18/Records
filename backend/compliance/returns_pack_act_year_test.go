package compliance

import (
	"regexp"
	"strings"
	"testing"

	"interim-registers/workforce"
)

// C-01 regression: the owner's Calendar_2026 sheet drag-filled the Act cell, so
// the Telangana PT obligation carried a different Act year in every month
// (1987 … 1998). One Act family in one state must name exactly one Act text.
func TestPackCalendarOneActPerActivity(t *testing.T) {
	acts := map[string]map[string]bool{}
	for _, c := range pack.Calendar {
		k := c.State + " | " + c.Family + " | " + packActYear.ReplaceAllString(c.Act, "#")
		if acts[k] == nil {
			acts[k] = map[string]bool{}
		}
		acts[k][c.Act] = true
	}
	for k, v := range acts {
		if len(v) != 1 {
			t.Errorf("%s: %d different Act texts: %v", k, len(v), v)
		}
	}
	want := map[string]string{
		"Telangana":      "Telangana Tax On Professions, Trades, Callings And Employments Act, 1987",
		"Kerala":         "The Kerala Labour Welfare Fund Act, 1975 and Rules 1977",
		"Haryana":        "The Punjab Labour Welfare Fund Act,1965 and Rules 1966",
		"Punjab":         "The Punjab Labour Welfare Fund Act,1965 and Rules 1966",
		"Andhra Pradesh": "Andhra Pradesh Tax On Professions, Trades, Callings And Employments Act, 1987",
	}
	for _, c := range pack.Calendar {
		w, ok := want[c.State]
		if !ok || (c.Family != "PT" && c.Family != "LWF") || !strings.Contains(w, map[string]string{"PT": "Professions", "LWF": "Welfare"}[c.Family]) {
			continue
		}
		if c.Act != w {
			t.Errorf("%s %s %s row %d: act %q, want %q", c.State, c.Activity, c.DueDate, c.Row, c.Act, w)
		}
	}
}

func TestReturnsCalendarTelanganaPTSingleActYear(t *testing.T) {
	locs := []workforce.Location{{ID: "L-TS", Name: "Hyderabad", State: "Telangana", EstablishmentTypes: []string{"shop"}}}
	years := map[string]bool{}
	n := 0
	re := regexp.MustCompile(`Act, (\d{4})`)
	for _, rng := range [][2]string{{"2026-01", "2026-12"}, {"2027-01", "2027-06"}} {
		items, _ := eng_(t).ReturnsCalendar(locs, rng[0], rng[1], "2026-12-11")
		for _, it := range items {
			if !strings.Contains(it.Obligation, "Tax On Professions") {
				continue
			}
			n++
			m := re.FindStringSubmatch(it.Obligation)
			if m == nil {
				t.Fatalf("no Act year in %q", it.Obligation)
			}
			years[m[1]] = true
		}
	}
	if n == 0 {
		t.Fatal("no Telangana PT obligations computed")
	}
	if len(years) != 1 || !years["1987"] {
		t.Fatalf("Telangana PT Act years = %v over %d items, want only 1987", years, n)
	}
}

func TestCanonicalCalendarActsKeepsDistinctActs(t *testing.T) {
	cal := []packCalendar{
		{Row: 2, DueDate: "2026-02-10", State: "X", Family: "PT", Activity: "A", Act: "Foo Act, 1988"},
		{Row: 1, DueDate: "2026-01-10", State: "X", Family: "PT", Activity: "A", Act: "Foo Act, 1987"},
		{Row: 3, DueDate: "2026-03-10", State: "X", Family: "PT", Activity: "A", Act: "Bar Code, 2020"},
		{Row: 4, DueDate: "2026-03-10", State: "Y", Family: "PT", Activity: "A", Act: "Foo Act, 1990"},
		{Row: 5, DueDate: "2026-06-30", State: "X", Family: "PT", Activity: "B", Act: "Foo Act, 1992"},
	}
	canonicalCalendarActs(cal)
	got := []string{cal[0].Act, cal[1].Act, cal[2].Act, cal[3].Act, cal[4].Act}
	want := []string{"Foo Act, 1987", "Foo Act, 1987", "Bar Code, 2020", "Foo Act, 1990", "Foo Act, 1987"}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("row %d: %q, want %q", i, got[i], want[i])
		}
	}
}
