package notices

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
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
// It is a stored enum value (kept as is so saved notice data still reads);
// the year actually used comes from the notice data's calendar_year and the
// per-year files in the pack (Pack.CalendarFor).
const HolidaySourceCalendar = "karma_calendar_2026"

// HolidaySourceOwn selects the location's own holiday list.
const HolidaySourceOwn = "own_list"

// calendarFileRe names a per-year holiday calendar file in the pack. Each
// year is its own data file listed (with its hash) in SOURCE_MANIFEST.json;
// adding a year means adding the owner's file, not changing code.
var calendarFileRe = regexp.MustCompile(`^holiday_calendar_([0-9]{4})\.json$`)

func loadCalendar(path, wantSHA string) (*Calendar, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("notices: holiday calendar: %w", err)
	}
	if wantSHA == "" || sha256Hex(b) != wantSHA {
		return nil, fmt.Errorf("notices: %s does not match SOURCE_MANIFEST.json", filepath.Base(path))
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

// loadCalendars loads every holiday_calendar_<year>.json the manifest lists.
func (p *Pack) loadCalendars() error {
	p.Calendars = map[int]*Calendar{}
	var years []int
	for rel, sha := range p.manifest {
		m := calendarFileRe.FindStringSubmatch(rel)
		if m == nil {
			continue
		}
		y, _ := strconv.Atoi(m[1])
		c, err := loadCalendar(filepath.Join(p.Dir, rel), sha)
		if err != nil {
			return err
		}
		if c.Year != y {
			return fmt.Errorf("notices: %s says year %d", rel, c.Year)
		}
		p.Calendars[y] = c
		years = append(years, y)
	}
	if len(years) == 0 {
		return fmt.Errorf("notices: no holiday_calendar_<year>.json in SOURCE_MANIFEST.json")
	}
	sort.Ints(years)
	p.Calendar = p.Calendars[years[len(years)-1]]
	return nil
}

// CalendarYears lists the years with a holiday calendar in the pack.
func (p *Pack) CalendarYears() []int {
	var ys []int
	for y := range p.Calendars {
		ys = append(ys, y)
	}
	sort.Ints(ys)
	return ys
}

// CalendarFor returns the calendar for a year (the notice data's
// calendar_year). An empty or unknown year gives the default calendar, the
// latest year in the pack, which is what every location used before
// calendars were per year.
func (p *Pack) CalendarFor(year string) *Calendar {
	if y, err := strconv.Atoi(strings.TrimSpace(year)); err == nil {
		if c, ok := p.Calendars[y]; ok {
			return c
		}
	}
	return p.Calendar
}

// ResolveSource is Resolve with the calendar picked by the notice data's
// calendar_year.
func (p *Pack) ResolveSource(src Source) Effective {
	return Resolve(src, p.CalendarFor(src.Data.Fields["calendar_year"]))
}
