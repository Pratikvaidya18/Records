// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

// Holiday calendar importers: the Excel template (Date, Holiday name, Type,
// State, Scope, optional Client and Location) and iCalendar (.ics) files.
// Both only parse; holiday_calendar.go validates the rows, finds duplicates
// and saves. Nothing here knows a year: an .ics yearly repeat is expanded
// only inside the year range the person asked for.

import (
	"bufio"
	"bytes"
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// holidayRaw is one parsed row before validation. Line is the spreadsheet
// row (1-based) or the .ics line where the event began.
type holidayRaw struct {
	Line     int
	Date     string // YYYY-MM-DD when DateErr is empty
	DateErr  string
	Name     string
	Type     string
	Scope    string
	State    string
	Client   string
	Location string
}

// holidaySkip is an input line or event the importer did not turn into a row.
type holidaySkip struct {
	Line   int    `json:"line"`
	Reason string `json:"reason"`
}

const (
	holidayMaxRows     = 5000 // rows (or expanded days) per file
	holidayMaxSpanDays = 31   // a multi-day event longer than this is refused
	holidayMaxYears    = 10   // widest year range an import may ask for
)

var (
	isoDateRe = regexp.MustCompile(`^([0-9]{4})-([0-9]{1,2})-([0-9]{1,2})$`)
	dmyDateRe = regexp.MustCompile(`^([0-9]{1,2})[-/.]([0-9]{1,2})[-/.]([0-9]{4})$`)
)

// parseHolidayDate reads 2027-01-26, 26-01-2027, 26/01/2027, 26.01.2027 and,
// when numeric is set (a number cell), an Excel serial date. The result is
// YYYY-MM-DD. A date that does not exist (31-02-2027) is refused.
func parseHolidayDate(v string, numeric bool) (string, error) {
	v = strings.TrimSpace(v)
	if v == "" {
		return "", fmt.Errorf("date is required")
	}
	if numeric || isExcelSerial(v) {
		if d, ok := excelSerialDate(v); ok {
			return d, nil
		}
		if f, err := strconv.ParseFloat(v, 64); err == nil && f == math.Trunc(f) {
			return "", fmt.Errorf("date %q is not a valid Excel date", v)
		}
	}
	// a date cell typed with a time ("2027-01-26 00:00:00" or "...T00:00:00")
	if len(v) > 10 && (v[10] == ' ' || v[10] == 'T') && isoDateRe.MatchString(v[:10]) {
		v = v[:10]
	}
	var y, m, d int
	if g := isoDateRe.FindStringSubmatch(v); g != nil {
		y, _ = strconv.Atoi(g[1])
		m, _ = strconv.Atoi(g[2])
		d, _ = strconv.Atoi(g[3])
	} else if g := dmyDateRe.FindStringSubmatch(v); g != nil {
		d, _ = strconv.Atoi(g[1])
		m, _ = strconv.Atoi(g[2])
		y, _ = strconv.Atoi(g[3])
	} else {
		return "", fmt.Errorf("date %q is not a date: use dd-mm-yyyy or yyyy-mm-dd", v)
	}
	t := time.Date(y, time.Month(m), d, 0, 0, 0, 0, time.UTC)
	if y < 1900 || t.Year() != y || int(t.Month()) != m || t.Day() != d {
		return "", fmt.Errorf("date %q does not exist", v)
	}
	return t.Format("2006-01-02"), nil
}

func isExcelSerial(v string) bool {
	if v == "" || len(v) > 7 {
		return false
	}
	for _, r := range v {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

// holidayColumns are the template columns: header text (lower case) → key.
var holidayColumns = map[string]string{
	"date": "date", "holiday date": "date",
	"holiday name": "name", "holiday": "name", "name": "name",
	"type": "type", "holiday type": "type",
	"state": "state", "state / ut": "state", "state/ut": "state",
	"scope": "scope", "level": "scope",
	"client": "client", "client code": "client",
	"location": "location", "establishment": "location", "location id": "location",
}

// holidayTemplateHeader is row 1 of the downloadable template.
var holidayTemplateHeader = []string{"Date", "Holiday name", "Type", "State", "Scope", "Client", "Location"}

// parseHolidayXLSX reads the Holidays sheet (else the first sheet). The
// header row is the first row that names both a date and a holiday name
// column; rows above it are ignored, blank rows are skipped.
func parseHolidayXLSX(data []byte) ([]holidayRaw, []holidaySkip, error) {
	book, err := readXLSX(data)
	if err != nil {
		return nil, nil, err
	}
	sheet := ""
	for _, n := range book.Order {
		if strings.EqualFold(strings.TrimSpace(n), "Holidays") {
			sheet = n
		}
	}
	if sheet == "" {
		for _, n := range book.Order {
			if !strings.EqualFold(n, "README") && !strings.EqualFold(n, "Lists") {
				sheet = n
				break
			}
		}
	}
	rows := book.Sheets[sheet]
	head, cols := -1, map[string]int{}
	for i, r := range rows {
		c := map[string]int{}
		for j, cell := range r {
			if k, ok := holidayColumns[strings.ToLower(strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(cell.V), "*")))]; ok {
				if _, dup := c[k]; !dup {
					c[k] = j
				}
			}
		}
		if _, okD := c["date"]; okD {
			if _, okN := c["name"]; okN {
				head, cols = i, c
				break
			}
		}
		if i > 20 {
			break
		}
	}
	if head < 0 {
		return nil, nil, fmt.Errorf("the sheet %q has no header row with the columns Date and Holiday name (download the template)", sheet)
	}
	var out []holidayRaw
	var skips []holidaySkip
	get := func(r []xcell, k string) (xcell, bool) {
		j, ok := cols[k]
		if !ok || j >= len(r) {
			return xcell{}, false
		}
		return r[j], true
	}
	for i := head + 1; i < len(rows); i++ {
		r := rows[i]
		blank := true
		for _, c := range r {
			if strings.TrimSpace(c.V) != "" {
				blank = false
			}
		}
		if blank {
			continue
		}
		if len(out) >= holidayMaxRows {
			return nil, nil, fmt.Errorf("the file has more than %d holiday rows", holidayMaxRows)
		}
		h := holidayRaw{Line: i + 1}
		formula := false
		for _, c := range r {
			if c.Formula || c.Error {
				formula = true
			}
		}
		if formula {
			skips = append(skips, holidaySkip{Line: i + 1, Reason: "formula or error cell: paste values"})
			continue
		}
		if c, ok := get(r, "date"); ok {
			h.Date, err = parseHolidayDate(c.V, c.Numeric)
			if err != nil {
				h.DateErr = err.Error()
			}
		} else {
			h.DateErr = "date is required"
		}
		for k, dst := range map[string]*string{"name": &h.Name, "type": &h.Type, "scope": &h.Scope, "state": &h.State, "client": &h.Client, "location": &h.Location} {
			if c, ok := get(r, k); ok {
				*dst = strings.TrimSpace(c.V)
			}
		}
		out = append(out, h)
	}
	return out, skips, nil
}

// ---------- iCalendar ----------

type icsProp struct {
	Name   string
	Params map[string]string
	Value  string
	Line   int
}

// icsUnfold joins folded lines (RFC 5545 3.1: a line starting with a space
// or tab continues the previous one) and keeps the first line number.
func icsUnfold(data []byte) ([]string, []int) {
	data = bytes.TrimPrefix(data, []byte("\xef\xbb\xbf"))
	sc := bufio.NewScanner(bytes.NewReader(data))
	sc.Buffer(make([]byte, 64*1024), 1<<20)
	var lines []string
	var nums []int
	n := 0
	for sc.Scan() {
		n++
		l := strings.TrimRight(sc.Text(), "\r")
		if (strings.HasPrefix(l, " ") || strings.HasPrefix(l, "\t")) && len(lines) > 0 {
			lines[len(lines)-1] += l[1:]
			continue
		}
		lines = append(lines, l)
		nums = append(nums, n)
	}
	return lines, nums
}

func icsParse(line string, n int) (icsProp, bool) {
	// NAME;PARAM=V;PARAM="V:x":VALUE — the first colon outside quotes ends the name part
	inQ := false
	cut := -1
	for i, r := range line {
		if r == '"' {
			inQ = !inQ
		}
		if r == ':' && !inQ {
			cut = i
			break
		}
	}
	if cut <= 0 {
		return icsProp{}, false
	}
	head, val := line[:cut], line[cut+1:]
	parts := strings.Split(head, ";")
	p := icsProp{Name: strings.ToUpper(strings.TrimSpace(parts[0])), Params: map[string]string{}, Value: val, Line: n}
	for _, x := range parts[1:] {
		if k, v, ok := strings.Cut(x, "="); ok {
			p.Params[strings.ToUpper(strings.TrimSpace(k))] = strings.Trim(v, `"`)
		}
	}
	return p, p.Name != ""
}

func icsText(v string) string {
	r := strings.NewReplacer(`\n`, " ", `\N`, " ", `\,`, ",", `\;`, ";", `\\`, `\`)
	return strings.TrimSpace(r.Replace(v))
}

var istZone = time.FixedZone("IST", 5*3600+1800)

// icsDate reads a DTSTART/DTEND value: a DATE (20270126) or a DATE-TIME
// (20270126T090000, ...Z in UTC — converted to India time — or with a TZID,
// taken as written). allDay is true for a DATE value.
func icsDate(p icsProp) (d time.Time, allDay, midnight bool, err error) {
	v := strings.TrimSpace(p.Value)
	if strings.EqualFold(p.Params["VALUE"], "DATE") || (len(v) == 8 && !strings.Contains(v, "T")) {
		t, e := time.Parse("20060102", v)
		if e != nil {
			return time.Time{}, false, false, fmt.Errorf("%s %q is not a date", p.Name, v)
		}
		return t, true, true, nil
	}
	utc := strings.HasSuffix(v, "Z")
	v = strings.TrimSuffix(v, "Z")
	t, e := time.Parse("20060102T150405", v)
	if e != nil {
		return time.Time{}, false, false, fmt.Errorf("%s %q is not a date or date-time", p.Name, p.Value)
	}
	if utc {
		t = time.Date(t.Year(), t.Month(), t.Day(), t.Hour(), t.Minute(), t.Second(), 0, time.UTC).In(istZone)
	}
	day := time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC)
	return day, false, t.Hour() == 0 && t.Minute() == 0 && t.Second() == 0, nil
}

type icsEvent struct {
	Line     int
	Summary  string
	Start    *icsProp
	End      *icsProp
	Duration string
	RRule    string
	ExDates  []icsProp
	Category string
}

var icsDurDays = regexp.MustCompile(`^P(?:([0-9]+)W)?(?:([0-9]+)D)?(?:T.*)?$`)

// parseHolidayICS reads VEVENTs. Each event gives one row per day it
// covers (DTEND is exclusive for all-day events). A FREQ=YEARLY RRULE is
// expanded for the years fromYear..toYear only; other repeats are reported,
// not guessed. Events outside fromYear..toYear, components that are not
// events, and lines that cannot be read are reported as skipped.
func parseHolidayICS(data []byte, fromYear, toYear int) ([]holidayRaw, []holidaySkip, error) {
	lines, nums := icsUnfold(data)
	var skips []holidaySkip
	var events []icsEvent
	sawCal := false
	var stack []string
	var cur *icsEvent
	for i, l := range lines {
		n := nums[i]
		if strings.TrimSpace(l) == "" {
			continue
		}
		p, ok := icsParse(l, n)
		if !ok {
			skips = append(skips, holidaySkip{Line: n, Reason: "not an iCalendar line"})
			continue
		}
		switch p.Name {
		case "BEGIN":
			comp := strings.ToUpper(strings.TrimSpace(p.Value))
			if comp == "VCALENDAR" {
				sawCal = true
			}
			if comp == "VEVENT" && len(stack) > 0 && stack[len(stack)-1] == "VCALENDAR" {
				cur = &icsEvent{Line: n}
			} else if comp != "VCALENDAR" && comp != "VTIMEZONE" && (len(stack) == 0 || stack[len(stack)-1] == "VCALENDAR") {
				// VTIMEZONE belongs to the calendar; other components (to-dos,
				// journals, free/busy) are not holidays and are reported.
				skips = append(skips, holidaySkip{Line: n, Reason: comp + " is not an event: ignored"})
			}
			stack = append(stack, comp)
			continue
		case "END":
			comp := strings.ToUpper(strings.TrimSpace(p.Value))
			if len(stack) > 0 && stack[len(stack)-1] == comp {
				stack = stack[:len(stack)-1]
			}
			if comp == "VEVENT" && cur != nil && (len(stack) == 0 || stack[len(stack)-1] == "VCALENDAR") {
				events = append(events, *cur)
				cur = nil
			}
			continue
		}
		if cur == nil || len(stack) == 0 || stack[len(stack)-1] != "VEVENT" {
			continue // calendar properties, VTIMEZONE and VALARM contents
		}
		pp := p
		switch p.Name {
		case "SUMMARY":
			cur.Summary = icsText(p.Value)
		case "DTSTART":
			cur.Start = &pp
		case "DTEND":
			cur.End = &pp
		case "DURATION":
			cur.Duration = strings.ToUpper(strings.TrimSpace(p.Value))
		case "RRULE":
			cur.RRule = strings.ToUpper(strings.TrimSpace(p.Value))
		case "EXDATE":
			cur.ExDates = append(cur.ExDates, pp)
		case "CATEGORIES":
			cur.Category = icsText(p.Value)
		}
	}
	if !sawCal {
		return nil, nil, fmt.Errorf("not an iCalendar file: no BEGIN:VCALENDAR")
	}
	var out []holidayRaw
	for _, ev := range events {
		rows, why := expandICSEvent(ev, fromYear, toYear)
		if why != "" {
			skips = append(skips, holidaySkip{Line: ev.Line, Reason: why})
		}
		out = append(out, rows...)
		if len(out) > holidayMaxRows {
			return nil, nil, fmt.Errorf("the file gives more than %d holiday days", holidayMaxRows)
		}
	}
	return out, skips, nil
}

func expandICSEvent(ev icsEvent, fromYear, toYear int) ([]holidayRaw, string) {
	label := ev.Summary
	if label == "" {
		label = "event"
	}
	if ev.Start == nil {
		return nil, fmt.Sprintf("%q has no DTSTART: skipped", label)
	}
	if ev.Summary == "" {
		return nil, "an event has no SUMMARY (holiday name): skipped"
	}
	start, allDay, _, err := icsDate(*ev.Start)
	if err != nil {
		return nil, fmt.Sprintf("%q: %v", label, err)
	}
	days := 1
	if ev.End != nil {
		end, _, endMidnight, err := icsDate(*ev.End)
		if err != nil {
			return nil, fmt.Sprintf("%q: %v", label, err)
		}
		span := int(end.Sub(start).Hours() / 24)
		if allDay || endMidnight {
			days = span // exclusive end
		} else {
			days = span + 1
		}
		if days < 1 {
			days = 1
		}
	} else if ev.Duration != "" {
		if g := icsDurDays.FindStringSubmatch(ev.Duration); g != nil {
			w, _ := strconv.Atoi(g[1])
			d, _ := strconv.Atoi(g[2])
			if n := w*7 + d; n > 0 {
				days = n
			}
		}
	}
	if days > holidayMaxSpanDays {
		return nil, fmt.Sprintf("%q runs %d days (more than %d): skipped", label, days, holidayMaxSpanDays)
	}
	ex := map[string]bool{}
	for _, x := range ev.ExDates {
		for _, v := range strings.Split(x.Value, ",") {
			xp := x
			xp.Value = v
			if d, _, _, err := icsDate(xp); err == nil {
				ex[d.Format("2006-01-02")] = true
			}
		}
	}
	var starts []time.Time
	if ev.RRule == "" {
		starts = []time.Time{start}
	} else {
		var why string
		starts, why = expandYearly(ev.RRule, start, fromYear, toYear)
		if why != "" {
			return nil, fmt.Sprintf("%q: %s", label, why)
		}
	}
	var out []holidayRaw
	outside := 0
	for _, s := range starts {
		if ex[s.Format("2006-01-02")] {
			continue
		}
		for k := 0; k < days; k++ {
			d := s.AddDate(0, 0, k)
			if d.Year() < fromYear || d.Year() > toYear {
				outside++
				continue
			}
			out = append(out, holidayRaw{Line: ev.Line, Date: d.Format("2006-01-02"), Name: ev.Summary, Type: ev.Category})
		}
	}
	if len(out) == 0 && outside > 0 {
		return nil, fmt.Sprintf("%q (%s) is outside %s: skipped", label, start.Format("2006-01-02"), yearRangeText(fromYear, toYear))
	}
	if len(out) == 0 && len(starts) == 0 {
		return nil, fmt.Sprintf("%q repeats from %s but has no day in %s: skipped", label, start.Format("2006-01-02"), yearRangeText(fromYear, toYear))
	}
	return out, ""
}

func yearRangeText(a, b int) string {
	if a == b {
		return strconv.Itoa(a)
	}
	return fmt.Sprintf("%d–%d", a, b)
}

// expandYearly lists the yearly occurrences of start inside fromYear..toYear.
// Supported: FREQ=YEARLY with INTERVAL, COUNT, UNTIL, and BYMONTH/BYMONTHDAY
// equal to the start date. Anything else is refused with the reason.
func expandYearly(rule string, start time.Time, fromYear, toYear int) ([]time.Time, string) {
	parts := map[string]string{}
	for _, x := range strings.Split(rule, ";") {
		if k, v, ok := strings.Cut(x, "="); ok {
			parts[strings.TrimSpace(k)] = strings.TrimSpace(v)
		}
	}
	if parts["FREQ"] != "YEARLY" {
		return nil, fmt.Sprintf("repeats %s: only yearly repeats are expanded", strings.ToLower(firstNonEmpty(parts["FREQ"], "in an unknown way")))
	}
	for k, v := range parts {
		switch k {
		case "FREQ", "INTERVAL", "COUNT", "UNTIL", "WKST":
		case "BYMONTH":
			if v != strconv.Itoa(int(start.Month())) {
				return nil, "RRULE " + k + "=" + v + " is not supported (only the start date's month and day repeat)"
			}
		case "BYMONTHDAY":
			if v != strconv.Itoa(start.Day()) {
				return nil, "RRULE " + k + "=" + v + " is not supported (only the start date's month and day repeat)"
			}
		default:
			return nil, "RRULE " + k + " is not supported: a holiday that moves each year must be listed per year"
		}
	}
	interval := 1
	if v := parts["INTERVAL"]; v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 {
			return nil, "RRULE INTERVAL " + v + " is not a positive number"
		}
		interval = n
	}
	count := -1
	if v := parts["COUNT"]; v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 {
			return nil, "RRULE COUNT " + v + " is not a positive number"
		}
		count = n
	}
	until := ""
	if v := parts["UNTIL"]; v != "" {
		if len(v) < 8 {
			return nil, "RRULE UNTIL " + v + " is not a date"
		}
		until = v[:4] + "-" + v[4:6] + "-" + v[6:8]
	}
	var out []time.Time
	n := 0
	for y := start.Year(); y <= toYear; y += interval {
		d := time.Date(y, start.Month(), start.Day(), 0, 0, 0, 0, time.UTC)
		if d.Month() != start.Month() { // 29 February in a year without it
			continue
		}
		if until != "" && d.Format("2006-01-02") > until {
			break
		}
		n++
		if count >= 0 && n > count {
			break
		}
		if y >= fromYear {
			out = append(out, d)
		}
	}
	return out, ""
}
