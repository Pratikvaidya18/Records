package platform

import (
	"bytes"
	"context"
	"mime/multipart"
	"net/http"
	"os"
	"sort"
	"strconv"
	"strings"
	"testing"
	"time"

	"interim-registers/workforce"
)

// Every holiday in these tests is SYNTHETIC: names start with "SYN" and the
// years (2031–2035) are far from any real calendar. No real holiday data is
// added anywhere.

func (c *client) holidayImport(name string, data []byte, fields map[string]string) resp {
	c.e.t.Helper()
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	for k, v := range fields {
		_ = mw.WriteField(k, v)
	}
	fw, _ := mw.CreateFormFile("file", name)
	fw.Write(data)
	mw.Close()
	return c.raw("POST", "/holiday-calendar/import", &buf, mw.FormDataContentType(), map[string]string{"X-CSRF-Token": c.csrf})
}

func holidayItems(t *testing.T, r resp) []map[string]any {
	t.Helper()
	if r.Status != 200 {
		t.Fatalf("list: %d %s", r.Status, r.Body)
	}
	var out []map[string]any
	for _, x := range r.json(t)["items"].([]any) {
		out = append(out, x.(map[string]any))
	}
	return out
}

// Layers: for one date the most specific level wins; entries of other
// states, clients and locations do not reach the location.
func TestHolidayLayering(t *testing.T) {
	loc := workforce.Location{ID: "loc-1", State: "Karnataka", EntityID: "ent-1"}
	e := func(id, scope, date, name string) HolidayEntry {
		h := HolidayEntry{ID: id, Scope: scope, Date: date, Name: name, Type: "local"}
		switch scope {
		case "state":
			h.State = "karnataka"
		case "client":
			h.ClientID = "ent-1"
		case "establishment":
			h.LocationID = "loc-1"
		}
		return h
	}
	other := HolidayEntry{ID: "o1", Scope: "state", State: "Kerala", Date: "2031-01-03", Name: "SYN Other State"}
	otherLoc := HolidayEntry{ID: "o2", Scope: "establishment", LocationID: "loc-2", Date: "2031-01-01", Name: "SYN Other Site"}
	otherClient := HolidayEntry{ID: "o3", Scope: "client", ClientID: "ent-2", Date: "2031-01-02", Name: "SYN Other Client"}
	got := layerHolidays([]HolidayEntry{
		e("g1", "global", "2031-01-01", "SYN Global One"),
		e("s1", "state", "2031-01-01", "SYN State One"),
		e("c1", "client", "2031-01-01", "SYN Client One"),
		e("x1", "establishment", "2031-01-01", "SYN Site One"),
		e("g2", "global", "2031-01-02", "SYN Global Two"),
		e("s2", "state", "2031-01-02", "SYN State Two"),
		e("s2b", "state", "2031-01-02", "SYN State Two B"),
		e("g3", "global", "2031-01-03", "SYN Global Three"),
		other, otherLoc, otherClient,
	}, loc)
	var lines []string
	for _, h := range got {
		lines = append(lines, h.Date+" "+h.Holiday+" "+h.Scope+" "+h.Day)
	}
	want := []string{
		"2031-01-01 SYN Site One establishment Wednesday",
		"2031-01-02 SYN State Two state Thursday",
		"2031-01-02 SYN State Two B state Thursday",
		"2031-01-03 SYN Global Three global Friday",
	}
	if strings.Join(lines, "\n") != strings.Join(want, "\n") {
		t.Fatalf("layered:\n%s", strings.Join(lines, "\n"))
	}
	// New Delhi (catalogue spelling) and Delhi are one state
	if g := layerHolidays([]HolidayEntry{{ID: "d", Scope: "state", State: "Delhi", Date: "2031-02-02", Name: "SYN Delhi"}}, workforce.Location{ID: "x", State: "New Delhi"}); len(g) != 1 {
		t.Fatalf("Delhi alias: %v", g)
	}
}

// The API: add, list with filters, edit, delete, duplicates and validation.
func TestHolidayCalendarCRUD(t *testing.T) {
	e := newEnv(t)
	a := e.client().mustRegister("hol-crud@example.com")
	loc := orgMustStatus(t, a.do("POST", "/locations", map[string]any{"name": "SYN Site", "state": "Karnataka", "city": "Bengaluru", "establishment_types": []string{"shop"}}), 201, "location")
	locID := loc["id"].(string)

	r := a.do("POST", "/holiday-calendar", map[string]any{"date": "26-01-2031", "name": "SYN Global Day", "type": "national", "scope": "global"})
	g := orgMustStatus(t, r, 201, "create global")
	if g["date"] != "2031-01-26" || g["source"] != "manual" || g["created_by"] != "hol-crud@example.com" {
		t.Fatalf("created %v", g)
	}
	orgMustStatus(t, a.do("POST", "/holiday-calendar", map[string]any{"date": "2031-03-10", "name": "SYN State Day", "type": "state", "scope": "state", "state": "karnataka"}), 201, "create state")
	orgMustStatus(t, a.do("POST", "/holiday-calendar", map[string]any{"date": "2031-03-11", "name": "SYN Site Day", "type": "local", "scope": "establishment", "location_id": locID}), 201, "create site")
	orgMustStatus(t, a.do("POST", "/holiday-calendar", map[string]any{"date": "2032-01-01", "name": "SYN Next Year", "type": "festival", "scope": "global"}), 201, "create next year")

	// duplicate: same scope, date and name (case-insensitive)
	if r := a.do("POST", "/holiday-calendar", map[string]any{"date": "2031-01-26", "name": "syn global day", "type": "national", "scope": "global"}); r.Status != 409 {
		t.Fatalf("duplicate: %d %s", r.Status, r.Body)
	}
	// validation: one sentence per problem
	r = a.do("POST", "/holiday-calendar", map[string]any{"date": "31-02-2031", "name": "", "type": "picnic", "scope": "state", "state": "Atlantis"})
	if r.Status != 422 {
		t.Fatalf("invalid: %d %s", r.Status, r.Body)
	}
	got := strings.Join(errorsOf(t, r), "\n")
	for _, w := range []string{`date "31-02-2031" does not exist`, "holiday name is required", `type "picnic" must be one of`, `state "Atlantis" is not one of`} {
		if !strings.Contains(got, w) {
			t.Errorf("missing %q in %s", w, got)
		}
	}
	if r := a.do("POST", "/holiday-calendar", map[string]any{"date": "2031-05-01", "name": "SYN X", "type": "local", "scope": "establishment", "location_id": "loc_nope"}); r.Status != 422 {
		t.Fatalf("unknown location: %d", r.Status)
	}

	// list: the year, filters, facets and years
	m := a.do("GET", "/holiday-calendar?year=2031", nil).json(t)
	if m["total"].(float64) != 3 || len(m["items"].([]any)) != 3 {
		t.Fatalf("2031 list %v", m["items"])
	}
	ys := m["years"].([]any)
	if !strings.Contains(strings.Trim(strings.Join(strings.Fields(strings.Trim(jsonString(ys), "[]")), ""), " "), "2031") || m["status"].(map[string]any)["source"] != "settings" {
		t.Fatalf("years %v status %v", ys, m["status"])
	}
	if it := holidayItems(t, a.do("GET", "/holiday-calendar?year=2031&scope=state", nil)); len(it) != 1 || it[0]["state"] != "Karnataka" {
		t.Fatalf("scope filter %v", it)
	}
	if it := holidayItems(t, a.do("GET", "/holiday-calendar?year=2031&q=site", nil)); len(it) != 1 || it[0]["location_name"] != "SYN Site" {
		t.Fatalf("search %v", it)
	}
	// the effective calendar of the site: all three
	eff := a.do("GET", "/holiday-calendar/effective?year=2031&location_id="+locID, nil).json(t)["calendar"].(map[string]any)
	if eff["source"] != "settings" || len(eff["holidays"].([]any)) != 3 {
		t.Fatalf("effective %v", eff)
	}

	// edit: move the state day; the edit keeps who created it
	id := g["id"].(string)
	r = a.do("PUT", "/holiday-calendar/"+id, map[string]any{"date": "2031-01-27", "name": "SYN Global Day (moved)", "type": "national", "scope": "global"})
	if u := orgMustStatus(t, r, 200, "update"); u["date"] != "2031-01-27" || u["created_by"] != "hol-crud@example.com" || u["source"] != "manual" {
		t.Fatalf("updated %v", u)
	}
	if r := a.do("DELETE", "/holiday-calendar/"+id, nil); r.Status != 200 {
		t.Fatalf("delete %d", r.Status)
	}
	if r := a.do("DELETE", "/holiday-calendar/"+id, nil); r.Status != 404 {
		t.Fatalf("second delete %d", r.Status)
	}
	// another organisation sees none of it
	b := e.client().mustRegister("hol-other@example.com")
	if it := holidayItems(t, b.do("GET", "/holiday-calendar?year=2031", nil)); len(it) != 0 {
		t.Fatalf("other org sees %v", it)
	}
	if r := b.do("PUT", "/holiday-calendar/"+id, map[string]any{"date": "2031-01-27", "name": "x", "type": "national"}); r.Status != 404 {
		t.Fatalf("other org edit: %d", r.Status)
	}
}

func jsonString(v any) string {
	var parts []string
	for _, x := range v.([]any) {
		parts = append(parts, strconv.Itoa(int(x.(float64))))
	}
	return "[" + strings.Join(parts, " ") + "]"
}

// Import: preview lists new rows, duplicates (saved and repeated in the
// file) and errors; commit is refused while errors remain and saves only the
// new rows; the template parses back; .ics needs the year range.
func TestHolidayCalendarImport(t *testing.T) {
	e := newEnv(t)
	a := e.client().mustRegister("hol-import@example.com")
	orgMustStatus(t, a.do("POST", "/holiday-calendar", map[string]any{"date": "2031-01-26", "name": "SYN Saved", "type": "national", "scope": "global"}), 201, "seed one")

	bad := holidayBook(t, [][]string{
		holidayTemplateHeader,
		{"26-01-2031", "SYN Saved", "national", "", "global"},
		{"14-03-2031", "SYN New", "festival", "Karnataka", ""},
		{"2031-03-14", "SYN New", "festival", "Karnataka", "state"},
		{"47849", "SYN Serial", "state", "Kerala", "state"},
		{"31-02-2031", "SYN Bad Date", "state", "Kerala", "state"},
	})
	r := a.holidayImport("holidays.xlsx", bad, nil)
	p := orgMustStatus(t, r, 200, "preview")
	c := p["counts"].(map[string]any)
	if c["new"].(float64) != 2 || c["duplicate"].(float64) != 1 || c["duplicate_in_file"].(float64) != 1 || c["error"].(float64) != 1 || p["mode"] != "preview" {
		t.Fatalf("preview counts %v", c)
	}
	rows := p["rows"].([]any)
	if rw := rows[3].(map[string]any); rw["date"] != "2031-01-01" || rw["state"] != "Kerala" {
		t.Fatalf("serial row %v", rw)
	}
	if rw := rows[4].(map[string]any); rw["status"] != "error" || rw["line"].(float64) != 6 {
		t.Fatalf("error row %v", rw)
	}
	if it := holidayItems(t, a.do("GET", "/holiday-calendar?year=2031", nil)); len(it) != 1 {
		t.Fatalf("preview saved rows: %v", it)
	}
	if r := a.holidayImport("holidays.xlsx", bad, map[string]string{"mode": "commit"}); r.Status != 422 || !strings.Contains(string(r.Body), "nothing was saved") {
		t.Fatalf("commit with errors: %d %s", r.Status, r.Body)
	}
	good := holidayBook(t, [][]string{
		holidayTemplateHeader,
		{"26-01-2031", "SYN Saved", "national", "", "global"},
		{"14-03-2031", "SYN New", "festival", "Karnataka", ""},
		{"47849", "SYN Serial", "state", "Kerala", "state"},
	})
	r = a.holidayImport("holidays.xlsx", good, map[string]string{"mode": "commit"})
	if m := orgMustStatus(t, r, 200, "commit"); m["committed"].(float64) != 2 || !strings.Contains(m["message"].(string), "2 holiday(s) added") {
		t.Fatalf("commit %v", m)
	}
	it := holidayItems(t, a.do("GET", "/holiday-calendar?year=2031", nil))
	if len(it) != 3 {
		t.Fatalf("after commit %v", it)
	}
	for _, h := range it {
		if h["name"] != "SYN Saved" && h["source"] != "xlsx" {
			t.Fatalf("source %v", h)
		}
	}
	// importing the same file again adds nothing
	if m := orgMustStatus(t, a.holidayImport("holidays.xlsx", good, map[string]string{"mode": "commit"}), 200, "again"); m["committed"].(float64) != 0 {
		t.Fatalf("re-import %v", m)
	}

	// .ics: the dialog's type and place apply; the year range is required
	if r := a.holidayImport("cal.ics", []byte(synICS), map[string]string{"type": "festival", "scope": "state", "state": "Goa"}); r.Status != 400 {
		t.Fatalf("ics without years: %d %s", r.Status, r.Body)
	}
	r = a.holidayImport("cal.ics", []byte(synICS), map[string]string{"type": "festival", "scope": "state", "state": "Goa", "year_from": "2031", "year_to": "2031"})
	p = orgMustStatus(t, r, 200, "ics preview")
	if c := p["counts"].(map[string]any); c["new"].(float64) != 7 || c["error"].(float64) != 0 {
		t.Fatalf("ics counts %v rows %v", c, p["rows"])
	}
	if len(p["skipped"].([]any)) < 5 {
		t.Fatalf("ics skipped %v", p["skipped"])
	}
	for _, x := range p["rows"].([]any) {
		rw := x.(map[string]any)
		want := "festival"
		if rw["name"] == "SYN Local Time" {
			want = "restricted" // CATEGORIES names a known type
		}
		if rw["state"] != "Goa" || rw["scope"] != "state" || rw["type"] != want {
			t.Fatalf("ics row %v", rw)
		}
	}
	if m := orgMustStatus(t, a.holidayImport("cal.ics", []byte(synICS), map[string]string{"mode": "commit", "type": "festival", "scope": "state", "state": "Goa", "year_from": "2031", "year_to": "2031"}), 200, "ics commit"); m["committed"].(float64) != 7 {
		t.Fatalf("ics commit %v", m)
	}
	if r := a.holidayImport("cal.csv", []byte("x"), nil); r.Status != 400 {
		t.Fatalf("csv: %d", r.Status)
	}

	// the template downloads and is read back by the importer
	tr := a.do("GET", "/holiday-calendar/template.xlsx", nil)
	if tr.Status != 200 || !strings.Contains(tr.Header.Get("Content-Disposition"), "records-holiday-calendar-template.xlsx") {
		t.Fatalf("template %d %v", tr.Status, tr.Header)
	}
	if rows, _, err := parseHolidayXLSX(tr.Body); err != nil || len(rows) != 0 {
		t.Fatalf("template parse: %v %v", rows, err)
	}
	book, _ := readXLSX(tr.Body)
	head := book.Sheets["Holidays"][0]
	var names []string
	for _, c := range head {
		names = append(names, c.V)
	}
	if strings.Join(names, ",") != "Date,Holiday name,Type,State,Scope,Client,Location" {
		t.Fatalf("template header %v", names)
	}
	for _, sh := range book.Sheets {
		for _, row := range sh {
			for _, c := range row {
				if strings.Contains(c.V, "2027") {
					t.Fatalf("template carries a year: %q", c.V)
				}
			}
		}
	}
}

// Rights are granular access, not role ids: an auditor reads but cannot
// change; a preparer cannot change until their own ticks give hol.manage;
// unticking HOL01 removes reading.
func TestHolidayCalendarPermissions(t *testing.T) {
	e := seeded(t)
	admin := e.login(personaEmail("company_admin"), DemoPassword)
	aud := e.login(personaEmail("auditor"), DemoPassword)
	prep := e.login(personaEmail("preparer"), DemoPassword)
	body := map[string]any{"date": "2031-06-01", "name": "SYN Perm", "type": "local", "scope": "global"}
	if r := aud.do("GET", "/holiday-calendar?year=2031", nil); r.Status != 200 {
		t.Fatalf("auditor read: %d", r.Status)
	}
	if r := aud.do("POST", "/holiday-calendar", body); r.Status != 403 || !strings.Contains(string(r.Body), "holiday_calendar.manage") {
		t.Fatalf("auditor write: %d %s", r.Status, r.Body)
	}
	if r := prep.do("POST", "/holiday-calendar", body); r.Status != 403 {
		t.Fatalf("preparer write: %d", r.Status)
	}
	if r := prep.holidayImport("h.xlsx", holidayBook(t, [][]string{holidayTemplateHeader}), nil); r.Status != 403 {
		t.Fatalf("preparer import: %d", r.Status)
	}
	if m := admin.do("GET", "/holiday-calendar?year=2031", nil).json(t); m["can_manage"] != true {
		t.Fatalf("admin can_manage %v", m["can_manage"])
	}
	ids := map[string]string{}
	for _, x := range orgTestItems(t, admin.do("GET", "/members", nil)) {
		ids[x["email"].(string)] = x["id"].(string)
	}
	all := map[string]bool{"view": true, "add": true, "edit": true, "delete": true, "approve": true, "download": true, "export": true, "configure": true}
	if r := admin.do("PUT", "/members/"+ids[personaEmail("preparer")]+"/grants", map[string]any{"ticks": map[string]any{"hol.manage": all}}); r.Status != 200 {
		t.Fatalf("tick preparer: %d %s", r.Status, r.Body)
	}
	if r := prep.do("POST", "/holiday-calendar", body); r.Status != 201 {
		t.Fatalf("preparer with hol.manage: %d %s", r.Status, r.Body)
	}
	if r := admin.do("PUT", "/members/"+ids[personaEmail("auditor")]+"/grants", map[string]any{"ticks": map[string]any{"HOL01": map[string]bool{}}}); r.Status != 200 {
		t.Fatalf("untick auditor: %d", r.Status)
	}
	if r := aud.do("GET", "/holiday-calendar?year=2031", nil); r.Status != 403 {
		t.Fatalf("auditor after untick: %d", r.Status)
	}
	// the access screen lists the two rows
	cat := admin.do("GET", "/uam/catalogue", nil)
	if !strings.Contains(string(cat.Body), `"HOL01"`) || !strings.Contains(string(cat.Body), `"hol.manage"`) {
		t.Fatalf("catalogue lacks the holiday rows")
	}
	// a location user manages only their own establishment's entries
	loc := e.login(personaEmail("location_user"), DemoPassword)
	locIDs := demoLocIDs(t, admin)
	if r := admin.do("PUT", "/members/"+ids[personaEmail("location_user")]+"/grants", map[string]any{"ticks": map[string]any{"hol.manage": all, "HOL01": all}}); r.Status != 200 {
		t.Fatalf("tick location user: %d", r.Status)
	}
	if r := loc.do("POST", "/holiday-calendar", body); r.Status != 403 {
		t.Fatalf("location user global entry: %d", r.Status)
	}
	own := map[string]any{"date": "2031-06-02", "name": "SYN Own Site", "type": "local", "scope": "establishment", "location_id": locIDs["Bengaluru HQ office"]}
	if r := loc.do("POST", "/holiday-calendar", own); r.Status != 201 {
		t.Fatalf("location user own site: %d %s", r.Status, r.Body)
	}
}

// The defaults per role come from the configuration file; a file naming an
// unknown role or capability is refused.
func TestHolidayAccessConfig(t *testing.T) {
	for _, id := range []string{"company_admin", "consultant_admin", "contractor_admin"} {
		if !contains(roleTable[id].Caps, "holiday_calendar.manage") || !contains(roleTable[id].Caps, "holiday_calendar.read") {
			t.Errorf("%s defaults %v", id, roleTable[id].Caps)
		}
	}
	for _, id := range []string{"auditor", "preparer", "reviewer"} {
		if contains(roleTable[id].Caps, "holiday_calendar.manage") || !contains(roleTable[id].Caps, "holiday_calendar.read") {
			t.Errorf("%s defaults", id)
		}
	}
	if _, err := loadHolidayAccess([]byte(`{"capabilities":{"holiday_calendar.read":["no_such_role"]}}`), roleTable); err == nil {
		t.Error("unknown role accepted")
	}
	if _, err := loadHolidayAccess([]byte(`{"capabilities":{"holiday_calendar.delete_all":["company_admin"]}}`), roleTable); err == nil {
		t.Error("unknown capability accepted")
	}
}

func noticeGaps(t *testing.T, m map[string]any) []string {
	t.Helper()
	var out []string
	for _, g := range m["applicability"].(map[string]any)["gaps"].([]any) {
		out = append(out, g.(string))
	}
	return out
}

// Notices use the configured entries for the notice data's year; a year
// nobody configured gives the advisory gap, and the packaged calendar is
// used only for a year the organisation has not configured at all.
func TestNoticesUseConfiguredHolidayCalendar(t *testing.T) {
	e := seeded(t)
	withNotices(t, e)
	admin := e.login(personaEmail("company_admin"), DemoPassword)
	blr := demoLocIDs(t, admin)["Bengaluru HQ office"]
	put := func(year string) map[string]any {
		r := admin.do("PUT", "/locations/"+blr+"/notice-data", map[string]any{"fields": map[string]any{"holidays_source": "karma_calendar_2026", "calendar_year": year}, "lists": map[string]any{"holidays": []any{}}})
		if r.Status != 200 {
			t.Fatalf("put notice data: %d %s", r.Status, r.Body)
		}
		return admin.do("GET", "/locations/"+blr+"/notice-data", nil).json(t)
	}
	// 2031: nothing configured, no packaged file → the gap, no rows
	m := put("2031")
	hc := m["holiday_calendar"].(map[string]any)
	if hc["source"] != "none" || hc["gap"] != "holiday calendar for 2031 not configured" {
		t.Fatalf("2031 calendar %v", hc)
	}
	if g := strings.Join(noticeGaps(t, m), "\n"); !strings.Contains(g, "holiday calendar for 2031 not configured") {
		t.Fatalf("2031 gaps %s", g)
	}
	if _, ok := m["effective"].(map[string]any)["lists"].(map[string]any)["holidays"]; ok {
		t.Fatal("2031 filled holidays from another year")
	}
	// configure 2031: a state entry and an establishment entry
	orgMustStatus(t, admin.do("POST", "/holiday-calendar", map[string]any{"date": "2031-04-14", "name": "SYN State Entry", "type": "state", "scope": "state", "state": "Karnataka"}), 201, "state entry")
	orgMustStatus(t, admin.do("POST", "/holiday-calendar", map[string]any{"date": "2031-04-15", "name": "SYN Site Entry", "type": "local", "scope": "establishment", "location_id": blr}), 201, "site entry")
	orgMustStatus(t, admin.do("POST", "/holiday-calendar", map[string]any{"date": "2031-04-16", "name": "SYN Kerala Only", "type": "state", "scope": "state", "state": "Kerala"}), 201, "other state")
	m = put("2031")
	hc = m["holiday_calendar"].(map[string]any)
	if hc["source"] != "settings" || hc["holidays_for_state"].(float64) != 2 || hc["gap"] != "" {
		t.Fatalf("configured 2031 %v", hc)
	}
	eff := m["effective"].(map[string]any)
	var names []string
	for _, x := range eff["lists"].(map[string]any)["holidays"].([]any) {
		names = append(names, x.(map[string]any)["holiday"].(string))
	}
	sort.Strings(names)
	if strings.Join(names, ",") != "SYN Site Entry,SYN State Entry" || !strings.Contains(eff["list_sources"].(map[string]any)["holidays"].(string), "configured in Records") {
		t.Fatalf("notice holidays %v %v", names, eff["list_sources"])
	}
	for _, g := range noticeGaps(t, m) {
		if strings.Contains(g, "Holiday list") {
			t.Fatalf("gap after configuring: %s", g)
		}
	}
	// the packaged year still works while that year is not configured
	m = put("2026")
	if hc := m["holiday_calendar"].(map[string]any); hc["source"] != "pack" || hc["provenance_status"] != "owner_supplied_unverified" || hc["holidays_for_state"].(float64) == 0 {
		t.Fatalf("2026 pack fallback %v", hc)
	}
	// and the packaged year can be imported once as seed entries
	sp := orgMustStatus(t, admin.do("POST", "/holiday-calendar/seed", map[string]any{"year": 2026, "mode": "preview"}), 200, "seed preview")
	if sp["counts"].(map[string]any)["new"].(float64) == 0 || sp["counts"].(map[string]any)["error"].(float64) != 0 {
		t.Fatalf("seed preview %v", sp["counts"])
	}
	sc := orgMustStatus(t, admin.do("POST", "/holiday-calendar/seed", map[string]any{"year": 2026, "mode": "commit"}), 200, "seed commit")
	if again := orgMustStatus(t, admin.do("POST", "/holiday-calendar/seed", map[string]any{"year": 2026, "mode": "commit"}), 200, "seed again"); again["committed"].(float64) != 0 || sc["committed"].(float64) == 0 {
		t.Fatalf("seed twice: %v then %v", sc["committed"], again["committed"])
	}
	m = put("2026")
	if hc := m["holiday_calendar"].(map[string]any); hc["source"] != "settings" || hc["holidays_for_state"].(float64) == 0 {
		t.Fatalf("2026 after seed %v", hc)
	}
	if r := admin.do("POST", "/holiday-calendar/seed", map[string]any{"year": 2031, "mode": "preview"}); r.Status != 404 {
		t.Fatalf("seed for a year with no packaged file: %d", r.Status)
	}
}

// With Postgres the entries are rows of records.holiday_calendar_entry:
// insert, duplicate refusal by the unique index, update, delete, and one
// tenant's rows are not another's.
func TestPostgresHolidayCalendarEntries(t *testing.T) {
	dsn := os.Getenv("RECORDS_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("RECORDS_TEST_DATABASE_URL is not set")
	}
	n := strconv.FormatInt(time.Now().UnixNano(), 10)
	when := time.Date(2026, 12, 11, 9, 0, 0, 0, time.UTC)
	fs, err := OpenFileStoreDSN(t.TempDir(), func() time.Time { return when }, dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { fs.postgres().Close() })
	orgs := []workforce.Org{{ID: "org-hol-a-" + n, Name: "SYN Hol A", Kind: "company", CreatedAt: when}, {ID: "org-hol-b-" + n, Name: "SYN Hol B", Kind: "company", CreatedAt: when}}
	for i, o := range orgs {
		if err := fs.CreateAccount(User{ID: "usr-hol-" + strconv.Itoa(i) + n, OrgID: o.ID, Name: "Ada", Email: "hol-" + strconv.Itoa(i) + n + "@example.com", PasswordHash: "h", Role: "company_admin", CreatedAt: when},
			o, Subscription{OrgID: o.ID, Status: "trial", TrialTier: "basic", BundleLimit: 3, CreatedAt: when}); err != nil {
			t.Fatal(err)
		}
	}
	pool, ok := fs.journalPool()
	if !ok {
		t.Fatal("no pool")
	}
	st := &holidayPgStore{pool: pool}
	ctx := context.Background()
	mk := func(id, scope, date, name string) HolidayEntry {
		h := HolidayEntry{ID: id + n, OrgID: orgs[0].ID, Scope: scope, Date: date, Name: name, Type: "local", Source: "manual", CreatedBy: "t", CreatedAt: when, UpdatedAt: when}
		if scope == "state" {
			h.State = "Karnataka"
		}
		return h
	}
	if err := st.insert(ctx, orgs[0], []HolidayEntry{mk("h1", "global", "2031-01-01", "SYN One"), mk("h2", "state", "2031-01-01", "SYN One")}); err != nil {
		t.Fatal(err)
	}
	if err := st.insert(ctx, orgs[0], []HolidayEntry{mk("h3", "global", "2031-01-01", "syn one")}); err != ErrConflict {
		t.Fatalf("duplicate: %v", err)
	}
	// all or nothing: the batch with a duplicate saved nothing
	if err := st.insert(ctx, orgs[0], []HolidayEntry{mk("h4", "global", "2031-02-02", "SYN Two"), mk("h5", "global", "2031-01-01", "SYN ONE")}); err != ErrConflict {
		t.Fatalf("batch duplicate: %v", err)
	}
	es, err := st.list(ctx, orgs[0].ID, holidayFilter{Year: 2031})
	if err != nil || len(es) != 2 {
		t.Fatalf("list %v %v", es, err)
	}
	if ys, _ := st.years(ctx, orgs[0].ID); len(ys) != 1 || ys[0] != 2031 {
		t.Fatalf("years %v", ys)
	}
	e1 := es[0]
	e1.Name, e1.Date = "SYN One Moved", "2031-01-05"
	if err := st.update(ctx, e1); err != nil {
		t.Fatal(err)
	}
	if g, err := st.get(ctx, orgs[0].ID, e1.ID); err != nil || g.Date != "2031-01-05" || g.Name != "SYN One Moved" {
		t.Fatalf("get %v %v", g, err)
	}
	if es, _ := st.list(ctx, orgs[1].ID, holidayFilter{}); len(es) != 0 {
		t.Fatalf("other tenant sees %v", es)
	}
	if _, err := st.get(ctx, orgs[1].ID, e1.ID); err != ErrNotFound {
		t.Fatalf("other tenant get: %v", err)
	}
	if err := st.remove(ctx, orgs[1].ID, e1.ID); err != ErrNotFound {
		t.Fatalf("other tenant delete: %v", err)
	}
	if err := st.remove(ctx, orgs[0].ID, e1.ID); err != nil {
		t.Fatal(err)
	}
	// the server uses the table when a database is configured
	srv := &Server{repo: fs, cfg: Config{DataDir: t.TempDir()}}
	hs, ae := srv.holidayStore()
	if ae != nil || hs.kind() != "postgres" {
		t.Fatalf("store %v %v", hs, ae)
	}
	_ = http.StatusOK
}
