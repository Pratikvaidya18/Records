// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package compliance

// Review cycles for statutory parameters (workstream V).
//
// Minimum wages: mw_calendar.v1.json gives each state/UT and the Central
// sphere a revision cycle (with the basis for the expectation), the last
// notification seen and the effective date held. MWCycleStatus turns that,
// the platform settings and the close-outs recorded by the platform team
// into upcoming | due | overdue | current. A cycle is closed either by a
// published rule release carrying the revised rates (the new as_of moves
// past the expected date) or by a recorded "no revision notified this
// cycle" with its source.
//
// Every other family: QuarterlyReviewItems creates one review item per
// family and jurisdiction on the first working day of each quarter. Item ids
// are deterministic, so creating them twice yields the same items.

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"sort"
	"time"
)

//go:embed mw_calendar.v1.json
var mwCalendarJSON []byte

// MWNotification is the last minimum-wage notification seen for a jurisdiction.
type MWNotification struct {
	Date          string `json:"date"`
	Number        string `json:"number"`
	EffectiveFrom string `json:"effective_from"`
	SourceID      string `json:"source_id"`
	SourceURL     string `json:"source_url"`
	SHA256        string `json:"sha256"`
	SourceKind    string `json:"source_kind"`
}

// MWCalendarEntry is one jurisdiction's minimum-wage revision calendar.
type MWCalendarEntry struct {
	Jurisdiction       string          `json:"jurisdiction"`
	Cycle              string          `json:"cycle"`
	CycleLabel         string          `json:"cycle_label"`
	CycleBasis         string          `json:"cycle_basis"`
	EffectiveDatesHeld []string        `json:"effective_dates_held"`
	AsOf               string          `json:"as_of"`
	CoveredThrough     string          `json:"covered_through"`
	LastNotification   *MWNotification `json:"last_notification"`
	NextExpected       string          `json:"next_expected_revision"`
	FollowingExpected  string          `json:"following_expected_revision"`
	Sources            []string        `json:"sources"`
	Note               string          `json:"note"`
}

var mwCalendar = func() []MWCalendarEntry {
	var d struct {
		Entries []MWCalendarEntry `json:"entries"`
	}
	if err := json.Unmarshal(mwCalendarJSON, &d); err != nil {
		panic(fmt.Errorf("compliance: mw_calendar.v1.json: %w", err))
	}
	return d.Entries
}()

// MWCalendar returns every jurisdiction's revision calendar.
func MWCalendar() []MWCalendarEntry { return append([]MWCalendarEntry(nil), mwCalendar...) }

// ReviewSettings are the platform settings of the review cycles (defaults
// below until the settings registry carries them).
type ReviewSettings struct {
	UpcomingDays       int               `json:"upcoming_days"`        // N: "upcoming" this many days before the expected date
	OverdueDays        int               `json:"overdue_days"`         // M: "overdue" this many days after it with no update
	QuarterStartMonths []int             `json:"quarter_start_months"` // months that open a quarterly review
	Cycles             map[string]string `json:"cycles,omitempty"`     // jurisdiction → cycle override
}

// DefaultReviewSettings: 30 days' notice, overdue 45 days after the expected
// date, calendar quarters.
func DefaultReviewSettings() ReviewSettings {
	return ReviewSettings{UpcomingDays: 30, OverdueDays: 45, QuarterStartMonths: []int{1, 4, 7, 10}}
}

// Normalize fills missing settings with the defaults.
func (s ReviewSettings) Normalize() ReviewSettings {
	d := DefaultReviewSettings()
	if s.UpcomingDays <= 0 {
		s.UpcomingDays = d.UpcomingDays
	}
	if s.OverdueDays <= 0 {
		s.OverdueDays = d.OverdueDays
	}
	if len(s.QuarterStartMonths) == 0 {
		s.QuarterStartMonths = d.QuarterStartMonths
	}
	return s
}

// ReviewClosure records how a review item was closed.
type ReviewClosure struct {
	ItemID       string    `json:"item_id"`
	Kind         string    `json:"kind"` // mw_cycle | quarterly
	Family       string    `json:"family"`
	Jurisdiction string    `json:"jurisdiction"`
	Cycle        string    `json:"cycle"`   // expected revision date (mw_cycle) or quarter start (quarterly)
	Outcome      string    `json:"outcome"` // published | no_revision | updated | confirmed_unchanged
	NewAsOf      string    `json:"new_as_of,omitempty"`
	SourceURL    string    `json:"source_url"`
	FileName     string    `json:"file_name,omitempty"`
	FileSHA256   string    `json:"file_sha256,omitempty"`
	ReleaseID    string    `json:"release_id,omitempty"`
	Note         string    `json:"note,omitempty"`
	ClosedBy     string    `json:"closed_by"`
	ClosedAt     time.Time `json:"closed_at"`
}

// NextRevision is the first expected revision after date under cycle ("" when
// there is no cycle). The same rule as next_revision in build_freshness.py.
func NextRevision(cycle, date string) string {
	t, ok := freshDate(date)
	if !ok || cycle == "" {
		return ""
	}
	months := map[string][]int{"apr_oct": {4, 10}, "jan_jul": {1, 7}, "annual_apr": {4}, "calendar_year": {1}, "fy_apr": {4}}[cycle]
	if months != nil {
		for y := t.Year(); y <= t.Year()+2; y++ {
			for _, m := range months {
				c := time.Date(y, time.Month(m), 1, 0, 0, 0, 0, time.UTC)
				if c.After(t) {
					return c.Format("2006-01-02")
				}
			}
		}
	}
	first := time.Date(t.Year(), t.Month(), 1, 0, 0, 0, 0, time.UTC)
	switch cycle {
	case "irregular_6m":
		return first.AddDate(0, 6, 0).Format("2006-01-02")
	case "irregular_12m", "sector_wise":
		return first.AddDate(0, 12, 0).Format("2006-01-02")
	}
	return ""
}

// MWCycleState is a jurisdiction's minimum-wage review state on a day.
type MWCycleState struct {
	MWCalendarEntry
	Status        string          `json:"status"` // upcoming | due | overdue | current
	ItemID        string          `json:"item_id"`
	Expected      string          `json:"expected"`
	EffectiveAsOf string          `json:"effective_as_of"`
	DaysToGo      int             `json:"days_to_expected"`
	ClosedCycles  []ReviewClosure `json:"closed_cycles,omitempty"`
}

// MWCycleStatus computes the review state of one jurisdiction. Published
// close-outs move as_of forward; "no revision" close-outs skip their cycle.
func MWCycleStatus(e MWCalendarEntry, today time.Time, set ReviewSettings, closures []ReviewClosure) MWCycleState {
	set = set.Normalize()
	cycle := e.Cycle
	if c, ok := set.Cycles[e.Jurisdiction]; ok && c != "" {
		cycle = c
	}
	asOf := e.AsOf
	noRev := map[string]bool{}
	var mine []ReviewClosure
	for _, c := range closures {
		if c.Kind != "mw_cycle" || ruleStateKey(c.Jurisdiction) != ruleStateKey(e.Jurisdiction) {
			continue
		}
		mine = append(mine, c)
		switch c.Outcome {
		case "published", "updated":
			if c.NewAsOf > asOf {
				asOf = c.NewAsOf
			}
		case "no_revision", "confirmed_unchanged":
			noRev[c.Cycle] = true
		}
	}
	st := MWCycleState{MWCalendarEntry: e, EffectiveAsOf: asOf, ClosedCycles: mine}
	st.Cycle = cycle
	if asOf == "" {
		st.Status = "due"
		st.ItemID = "mw:" + e.Jurisdiction + ":no-rates"
		return st
	}
	exp := NextRevision(cycle, asOf)
	for i := 0; i < 8 && exp != "" && noRev[exp]; i++ {
		exp = NextRevision(cycle, exp)
	}
	st.Expected, st.ItemID = exp, "mw:"+e.Jurisdiction+":"+exp
	x, ok := freshDate(exp)
	if !ok {
		st.Status = "current"
		return st
	}
	t := time.Date(today.Year(), today.Month(), today.Day(), 0, 0, 0, 0, time.UTC)
	st.DaysToGo = int(x.Sub(t).Hours() / 24)
	switch {
	case st.DaysToGo > set.UpcomingDays:
		st.Status = "current"
	case st.DaysToGo > 0:
		st.Status = "upcoming"
	case -st.DaysToGo <= set.OverdueDays:
		st.Status = "due"
	default:
		st.Status = "overdue"
	}
	return st
}

// MWCycleStates computes every jurisdiction's state.
func MWCycleStates(today time.Time, set ReviewSettings, closures []ReviewClosure) []MWCycleState {
	out := make([]MWCycleState, 0, len(mwCalendar))
	for _, e := range mwCalendar {
		out = append(out, MWCycleStatus(e, today, set, closures))
	}
	return out
}

// QuarterStart is the first day of the review quarter containing today.
func QuarterStart(today time.Time, set ReviewSettings) time.Time {
	set = set.Normalize()
	ms := append([]int(nil), set.QuarterStartMonths...)
	sort.Ints(ms)
	y, m := today.Year(), int(today.Month())
	start := time.Date(y-1, time.Month(ms[len(ms)-1]), 1, 0, 0, 0, 0, time.UTC)
	for _, q := range ms {
		if q <= m {
			start = time.Date(y, time.Month(q), 1, 0, 0, 0, 0, time.UTC)
		}
	}
	return start
}

// FirstWorkingDay is the first Monday-to-Friday day on or after d. Public
// holidays are not modelled (they differ by state).
func FirstWorkingDay(d time.Time) time.Time {
	for d.Weekday() == time.Saturday || d.Weekday() == time.Sunday {
		d = d.AddDate(0, 0, 1)
	}
	return d
}

// QuarterlyItem is one quarterly review of a family in a jurisdiction.
type QuarterlyItem struct {
	ID           string `json:"id"`
	Quarter      string `json:"quarter"` // quarter start YYYY-MM-DD
	Family       string `json:"family"`
	FamilyLabel  string `json:"family_label"`
	Jurisdiction string `json:"jurisdiction"`
	DueDate      string `json:"due_date"` // first working day of the quarter
	AsOf         string `json:"as_of"`
	LastVerified string `json:"last_verified"`
}

// QuarterlyReviewItems lists the review items of the quarter containing
// today, one per non-minimum-wage family and jurisdiction, once the quarter's
// first working day has come (none before it).
func QuarterlyReviewItems(today time.Time, set ReviewSettings) []QuarterlyItem {
	qs := QuarterStart(today, set)
	due := FirstWorkingDay(qs)
	t := time.Date(today.Year(), today.Month(), today.Day(), 0, 0, 0, 0, time.UTC)
	if t.Before(due) {
		return nil
	}
	q := qs.Format("2006-01-02")
	var out []QuarterlyItem
	for _, e := range freshnessDoc.Entries {
		if e.Family == "min_wage" {
			continue
		}
		out = append(out, QuarterlyItem{ID: "q:" + q + ":" + e.ID, Quarter: q, Family: e.Family, FamilyLabel: e.FamilyLabel,
			Jurisdiction: e.Jurisdiction, DueDate: due.Format("2006-01-02"), AsOf: e.AsOf, LastVerified: e.LastVerified})
	}
	return out
}
