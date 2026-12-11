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

// Calendar is a state holiday calendar for one year. The pack ships
// per-year files (holiday_calendar_<year>.json, encoded from the owner's
// MASTER_TEMPLATE.xlsx by tools/notices_pack/convert_pack.py); they are
// Karma's compliance calendar, not a Government notification, and every use
// is labelled owner_supplied_unverified. The platform also builds a Calendar
// from the holiday entries an organisation configures (holiday_calendar.go
// in package platform), labelled with where they came from.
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

// CalendarFor returns the pack's calendar for a year (the notice data's
// calendar_year), or nil when the pack has no file for that year. There is
// no fallback to another year: a year nobody configured is reported as a
// gap (CalendarGapText), never filled from a different year's calendar.
func (p *Pack) CalendarFor(year string) *Calendar {
	if y, err := strconv.Atoi(strings.TrimSpace(year)); err == nil {
		if c, ok := p.Calendars[y]; ok {
			return c
		}
	}
	return nil
}

// CalendarGapText is the advisory gap for a year with no holiday calendar.
func CalendarGapText(year int) string {
	if year <= 0 {
		return "holiday calendar not configured: the holiday list year is not known (enter calendar_year or the notice date)"
	}
	return fmt.Sprintf("holiday calendar for %d not configured", year)
}

// CalendarYearOf is the year whose holiday calendar a location's notices
// use: the notice data's calendar_year, else the year of the notice date or
// of the date first displayed. 0 means the data does not say; the caller
// then supplies the year of the period being prepared.
func CalendarYearOf(fields map[string]string) int {
	if y, err := strconv.Atoi(strings.TrimSpace(fields["calendar_year"])); err == nil && y > 0 {
		return y
	}
	for _, k := range []string{"notice_date", "date_first_displayed"} {
		v := strings.TrimSpace(fields[k])
		if len(v) >= 4 {
			if y, err := strconv.Atoi(v[:4]); err == nil && y > 0 && len(v) == 10 && v[4] == '-' {
				return y
			}
		}
	}
	return 0
}

// ResolveSource is Resolve with the holiday calendar of the right year. A
// caller that resolved the calendar itself (the platform layers the
// organisation's configured entries) sets Source.Calendar and
// Source.CalendarResolved; otherwise the pack's file for the year is used.
// Either way a year with no calendar resolves to the gap, not to another
// year.
func (p *Pack) ResolveSource(src Source) Effective {
	if src.CalendarResolved {
		return Resolve(src, src.Calendar)
	}
	y := src.CalendarYear
	if y == 0 {
		y = CalendarYearOf(src.Data.Fields)
	}
	src.CalendarYear = y
	return Resolve(src, p.CalendarFor(strconv.Itoa(y)))
}
