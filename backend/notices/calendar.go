package notices

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"
)

// Calendar is the pack's 2026 state holiday calendar (MASTER_TEMPLATE.xlsx
// sheet Holiday_Calendar_2026, encoded by tools/notices_pack/convert_pack.py).
// It is Karma's compliance calendar, not a Government notification: every
// use is labelled owner_supplied_unverified.
type Calendar struct {
	Source            string                       `json:"source"`
	SourceSHA256      string                       `json:"source_sha256"`
	SourceNote        string                       `json:"source_note"`
	ProvenanceStatus  string                       `json:"provenance_status"`
	Label             string                       `json:"label"`
	Year              int                          `json:"year"`
	States            map[string][]CalendarHoliday `json:"states"`
	verifiedSHA256Hex string
}

// CalendarHoliday is one holiday of the calendar for a state (ISO date).
type CalendarHoliday struct {
	Date    string `json:"date"`
	Day     string `json:"day"`
	Holiday string `json:"holiday"`
}

// HolidaySourceCalendar is the notice-data value that selects the calendar.
const HolidaySourceCalendar = "karma_calendar_2026"

// HolidaySourceOwn selects the location's own holiday list.
const HolidaySourceOwn = "own_list"

func loadCalendar(path, wantSHA string) (*Calendar, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("notices: holiday calendar: %w", err)
	}
	if wantSHA == "" || sha256Hex(b) != wantSHA {
		return nil, fmt.Errorf("notices: holiday_calendar_2026.json does not match SOURCE_MANIFEST.json")
	}
	var c Calendar
	if err := json.Unmarshal(b, &c); err != nil {
		return nil, fmt.Errorf("notices: holiday calendar: %w", err)
	}
	if c.ProvenanceStatus != "owner_supplied_unverified" {
		return nil, fmt.Errorf("notices: holiday calendar must be labelled owner_supplied_unverified")
	}
	c.verifiedSHA256Hex = wantSHA
	return &c, nil
}

// ForState returns the calendar holidays for a Records state name.
func (c *Calendar) ForState(state string) []CalendarHoliday {
	if c == nil {
		return nil
	}
	if strings.EqualFold(state, "New Delhi") {
		state = "Delhi"
	}
	for k, v := range c.States {
		if strings.EqualFold(k, state) {
			return v
		}
	}
	return nil
}
