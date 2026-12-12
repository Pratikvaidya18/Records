package platform

import (
	"strings"
	"testing"
)

// Holiday dates: dd-mm-yyyy, ISO and Excel serials are read; dates that do
// not exist and other text are refused with a sentence.
func TestHolidayDateFormats(t *testing.T) {
	for in, want := range map[string]string{
		"26-01-2031": "2031-01-26", "26/01/2031": "2031-01-26", "26.1.2031": "2031-01-26", "2031-01-26": "2031-01-26",
		"2031-1-6": "2031-01-06", "45658": "2025-01-01", "2031-01-26 00:00:00": "2031-01-26", "29-02-2032": "2032-02-29",
	} {
		got, err := parseHolidayDate(in, false)
		if err != nil || got != want {
			t.Errorf("%q: got %q %v, want %q", in, got, err, want)
		}
	}
	if got, err := parseHolidayDate("45658", true); err != nil || got != "2025-01-01" {
		t.Errorf("numeric serial: %q %v", got, err)
	}
	for _, bad := range []string{"", "31-02-2031", "29-02-2031", "2031/13/01", "Republic Day", "01-2031", "0", "45658.5"} {
		if got, err := parseHolidayDate(bad, false); err == nil {
			t.Errorf("%q accepted as %q", bad, got)
		}
	}
}

func holidayBook(t *testing.T, rows [][]string) []byte {
	t.Helper()
	b, err := writeXLSX([]xlsxSheet{{Name: "README", Rows: [][]string{{"notes"}}}, {Name: "Holidays", Rows: rows}})
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// The Excel template: the header row may sit below a title, columns are
// found by name, blank rows are skipped, and each row keeps its sheet row
// number for the preview. A sheet without the columns is refused.
func TestParseHolidayXLSX(t *testing.T) {
	data := holidayBook(t, [][]string{
		{"Synthetic holiday list"},
		{"Holiday name", "Date", "Type", "State", "Scope"},
		{"SYN Day One", "26-01-2031", "national", "", "global"},
		{"SYN Day Two", "2031-03-14", "festival", "Karnataka", ""},
		{"", "", "", "", ""},
		{"SYN Serial", "47849", "state", "Kerala", "state"},
		{"SYN Bad", "31-02-2031", "state", "Kerala", "state"},
		{"", "01-05-2031", "state", "Kerala", "state"},
	})
	rows, skips, err := parseHolidayXLSX(data)
	if err != nil {
		t.Fatal(err)
	}
	if len(skips) != 0 || len(rows) != 5 {
		t.Fatalf("rows %d skips %v", len(rows), skips)
	}
	if r := rows[0]; r.Line != 3 || r.Date != "2031-01-26" || r.Name != "SYN Day One" || r.Scope != "global" || r.Type != "national" {
		t.Fatalf("row 1 %+v", r)
	}
	if r := rows[1]; r.Line != 4 || r.Date != "2031-03-14" || r.State != "Karnataka" {
		t.Fatalf("row 2 %+v", r)
	}
	if r := rows[2]; r.Line != 6 || r.Date != "2031-01-01" {
		t.Fatalf("serial row %+v", r)
	}
	if r := rows[3]; r.DateErr == "" || !strings.Contains(r.DateErr, "does not exist") {
		t.Fatalf("bad date row %+v", r)
	}
	if r := rows[4]; r.Name != "" || r.Date != "2031-05-01" {
		t.Fatalf("nameless row %+v", r)
	}
	if _, _, err := parseHolidayXLSX(holidayBook(t, [][]string{{"When", "What"}, {"x", "y"}})); err == nil || !strings.Contains(err.Error(), "Date and Holiday name") {
		t.Fatalf("headerless sheet: %v", err)
	}
	if _, _, err := parseHolidayXLSX([]byte("not a zip")); err == nil {
		t.Fatal("garbage accepted")
	}
}

const synICS = "BEGIN:VCALENDAR\r\nVERSION:2.0\r\nPRODID:-//Synthetic//EN\r\n" +
	"BEGIN:VTIMEZONE\r\nTZID:Asia/Kolkata\r\nBEGIN:STANDARD\r\nDTSTART:19700101T000000\r\nTZOFFSETFROM:+0530\r\nTZOFFSETTO:+0530\r\nEND:STANDARD\r\nEND:VTIMEZONE\r\n" +
	// all-day, one day
	"BEGIN:VEVENT\r\nUID:a\r\nDTSTART;VALUE=DATE:20310126\r\nDTEND;VALUE=DATE:20310127\r\nSUMMARY:SYN All Day\r\nEND:VEVENT\r\n" +
	// date-time in UTC: 20:00 UTC on the 25th is the 26th in India
	"BEGIN:VEVENT\r\nUID:b\r\nDTSTART:20310225T200000Z\r\nDTEND:20310225T210000Z\r\nSUMMARY:SYN UTC Evening\r\nEND:VEVENT\r\n" +
	// multi-day all-day range: DTEND is exclusive, three days
	"BEGIN:VEVENT\r\nUID:c\r\nDTSTART;VALUE=DATE:20310410\r\nDTEND;VALUE=DATE:20310413\r\nSUMMARY:SYN Three\r\n  Days\r\nEND:VEVENT\r\n" +
	// yearly repeat from 2020, expanded only within the requested years, one year excluded
	"BEGIN:VEVENT\r\nUID:d\r\nDTSTART;VALUE=DATE:20200815\r\nRRULE:FREQ=YEARLY\r\nEXDATE;VALUE=DATE:20320815\r\nSUMMARY:SYN Yearly\\, Repeating\r\nBEGIN:VALARM\r\nACTION:DISPLAY\r\nTRIGGER:-PT15M\r\nEND:VALARM\r\nEND:VEVENT\r\n" +
	// yearly with COUNT that ends before the requested years
	"BEGIN:VEVENT\r\nUID:e\r\nDTSTART;VALUE=DATE:20200102\r\nRRULE:FREQ=YEARLY;COUNT=3\r\nSUMMARY:SYN Ended\r\nEND:VEVENT\r\n" +
	// a monthly repeat is not guessed
	"BEGIN:VEVENT\r\nUID:f\r\nDTSTART;VALUE=DATE:20310105\r\nRRULE:FREQ=MONTHLY\r\nSUMMARY:SYN Monthly\r\nEND:VEVENT\r\n" +
	// outside the requested years
	"BEGIN:VEVENT\r\nUID:g\r\nDTSTART;VALUE=DATE:20290101\r\nSUMMARY:SYN Too Early\r\nEND:VEVENT\r\n" +
	// no summary
	"BEGIN:VEVENT\r\nUID:h\r\nDTSTART;VALUE=DATE:20310301\r\nEND:VEVENT\r\n" +
	// not an event
	"BEGIN:VTODO\r\nUID:i\r\nSUMMARY:SYN Task\r\nEND:VTODO\r\n" +
	"this line is not iCalendar\r\n" +
	// date-time with TZID, taken as written; CATEGORIES carries the type
	"BEGIN:VEVENT\r\nUID:j\r\nDTSTART;TZID=Asia/Kolkata:20311102T100000\r\nCATEGORIES:restricted\r\nSUMMARY:SYN Local Time\r\nEND:VEVENT\r\n" +
	"END:VCALENDAR\r\n"

func TestParseHolidayICS(t *testing.T) {
	rows, skips, err := parseHolidayICS([]byte(synICS), 2031, 2032)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, r := range rows {
		got = append(got, r.Date+" "+r.Name+" "+r.Type)
	}
	want := []string{
		"2031-01-26 SYN All Day ",
		"2031-02-26 SYN UTC Evening ",
		"2031-04-10 SYN Three Days ", "2031-04-11 SYN Three Days ", "2031-04-12 SYN Three Days ",
		"2031-08-15 SYN Yearly, Repeating ",
		"2031-11-02 SYN Local Time restricted",
	}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Fatalf("rows:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	var reasons []string
	for _, s := range skips {
		reasons = append(reasons, s.Reason)
	}
	all := strings.Join(reasons, "\n")
	for _, w := range []string{"VTODO is not an event", "not an iCalendar line", "only yearly repeats are expanded", "outside 2031–2032", "no SUMMARY", `"SYN Ended"`} {
		if !strings.Contains(all, w) {
			t.Errorf("skipped lines miss %q:\n%s", w, all)
		}
	}
	if strings.Contains(all, "VTIMEZONE") || strings.Contains(all, "VALARM") {
		t.Errorf("calendar parts reported as skipped events:\n%s", all)
	}
	// the yearly event gives exactly the requested years, nothing more
	rows, _, _ = parseHolidayICS([]byte(synICS), 2033, 2035)
	n := 0
	for _, r := range rows {
		if strings.HasPrefix(r.Name, "SYN Yearly") {
			n++
		}
	}
	if n != 3 {
		t.Fatalf("yearly 2033–2035 gave %d rows", n)
	}
	if _, _, err := parseHolidayICS([]byte("Date,Holiday\n2031-01-01,x\n"), 2031, 2031); err == nil {
		t.Fatal("a CSV accepted as iCalendar")
	}
	// 29 February repeats only in leap years
	feb := "BEGIN:VCALENDAR\nBEGIN:VEVENT\nDTSTART;VALUE=DATE:20280229\nRRULE:FREQ=YEARLY\nSUMMARY:SYN Leap\nEND:VEVENT\nEND:VCALENDAR\n"
	rows, _, _ = parseHolidayICS([]byte(feb), 2029, 2032)
	if len(rows) != 1 || rows[0].Date != "2032-02-29" {
		t.Fatalf("leap day: %+v", rows)
	}
}
