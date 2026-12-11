package platform

import (
	"strings"
	"testing"

	"interim-registers/notices"
)

// Synthetic data only: names start with "SYN", years 2026 (packaged) and
// 2031 (nothing packaged).

type holidayDesk struct {
	e                *testEnv
	admin, prep      *client
	textiles, retail string
	tiruppur, coimb  string // Synthetic Textiles (Tamil Nadu)
	mumbai, thane    string // Synthetic Retail (Maharashtra)
	textilesCode     string
}

func newHolidayDesk(t *testing.T) *holidayDesk {
	t.Helper()
	e, textiles, retail := consultantClients(t)
	withNotices(t, e)
	d := &holidayDesk{e: e, textiles: textiles, retail: retail, textilesCode: "STX01"}
	d.admin = e.login(ConsultantDemoPersonas[0].Email, DemoPassword)
	d.prep = e.login(ConsultantDemoPersonas[1].Email, DemoPassword)
	ids := func(client string) map[string]string {
		m := map[string]string{}
		r := d.admin.doTab(client, "GET", "/locations", nil)
		for _, x := range r.json(t)["locations"].([]any) {
			l := x.(map[string]any)
			m[l["name"].(string)] = l["id"].(string)
		}
		return m
	}
	tx, rt := ids(textiles), ids(retail)
	d.tiruppur, d.coimb = tx["Tiruppur knitting unit"], tx["Coimbatore head office"]
	d.mumbai, d.thane = rt["Mumbai flagship store"], rt["Thane distribution warehouse"]
	if d.tiruppur == "" || d.coimb == "" || d.mumbai == "" || d.thane == "" {
		t.Fatalf("demo locations %v %v", tx, rt)
	}
	return d
}

// calendarOf is the holiday_calendar block of a location's notice data for
// a year (the location's notice data names the calendar and the year).
func (d *holidayDesk) calendarOf(t *testing.T, client, loc, year string) map[string]any {
	t.Helper()
	r := d.admin.doTab(client, "PUT", "/locations/"+loc+"/notice-data", map[string]any{"fields": map[string]any{"holidays_source": notices.HolidaySourceCalendar, "calendar_year": year}, "lists": map[string]any{}})
	if r.Status != 200 {
		t.Fatalf("put notice data: %d %s", r.Status, r.Body)
	}
	return d.admin.doTab(client, "GET", "/locations/"+loc+"/notice-data", nil).json(t)["holiday_calendar"].(map[string]any)
}

// F-01 (staging 49f679d): choosing a client narrows every caller's location
// list to that client, which made administrators "location-scoped" and
// refused client-scope entries with 403 out_of_scope. An administrator and a
// vertical head with a client chosen add client-scope entries, by the form
// and by import; a location user is still refused; a consultant preparer
// only for the clients they are named on.
func TestHolidayClientScopeWithClientChosen(t *testing.T) {
	d := newHolidayDesk(t)
	vhPW := "synthetic-vertical-head-pw"
	ph, err := hashPassword(vhPW)
	if err != nil {
		t.Fatal(err)
	}
	if err := d.e.srv.repo.PutUser(User{ID: newID("usr_"), OrgID: d.admin.org, Name: "Vertical Head (synthetic)", Email: "vh.holiday@example.test", PasswordHash: ph, CreatedAt: d.e.srv.now(), Role: "karma_vertical_head"}); err != nil {
		t.Fatal(err)
	}
	vh := d.e.login("vh.holiday@example.test", vhPW)

	for i, who := range []*client{d.admin, vh} {
		orgMustStatus(t, who.do("PUT", "/me/context", map[string]any{"entity_id": d.textiles}), 200, "choose client")
		day := []string{"2031-03-05", "2031-03-06"}[i]
		r := who.do("POST", "/holiday-calendar", map[string]any{"date": day, "name": "SYN Client Day", "type": "local", "scope": "client", "client_id": d.textiles})
		if r.Status != 201 {
			t.Fatalf("person %d client-scope create: %d %s", i, r.Status, r.Body)
		}
		id := r.json(t)["id"].(string)
		if r := who.do("PUT", "/holiday-calendar/"+id, map[string]any{"date": day, "name": "SYN Client Day Renamed", "type": "local", "scope": "client", "client_id": d.textiles}); r.Status != 200 {
			t.Fatalf("person %d client-scope update: %d %s", i, r.Status, r.Body)
		}
		if r := who.do("DELETE", "/holiday-calendar/"+id, nil); r.Status != 200 {
			t.Fatalf("person %d client-scope delete: %d %s", i, r.Status, r.Body)
		}
		// import (the .xlsx path): preview and commit
		book := holidayBook(t, [][]string{holidayTemplateHeader, {"07-03-2031", "SYN Imported Client Day", "local", "", "client", d.textilesCode}})
		p := orgMustStatus(t, who.holidayImport("h.xlsx", book, nil), 200, "preview")
		if c := p["counts"].(map[string]any); c["new"].(float64) != 1 || c["error"].(float64) != 0 {
			t.Fatalf("person %d import preview %v", i, c)
		}
		if r := who.holidayImport("h.xlsx", book, map[string]string{"mode": "commit"}); r.Status != 200 {
			t.Fatalf("person %d import commit: %d %s", i, r.Status, r.Body)
		}
		if r := who.holidayImport("h.xlsx", book, map[string]string{"mode": "commit"}); r.Status != 200 {
			t.Fatalf("person %d import again: %d %s", i, r.Status, r.Body)
		}
		for _, x := range holidayItems(t, who.do("GET", "/holiday-calendar?year=2031&scope=client", nil)) {
			who.do("DELETE", "/holiday-calendar/"+x["id"].(string), nil)
		}
	}

	// a preparer with the hol.manage tick: only the clients they are named on
	ids := map[string]string{}
	for _, x := range orgTestItems(t, d.admin.do("GET", "/members", nil)) {
		ids[x["email"].(string)] = x["id"].(string)
	}
	all := map[string]bool{"view": true, "add": true, "edit": true, "delete": true, "approve": true, "download": true, "export": true, "configure": true}
	if r := d.admin.do("PUT", "/members/"+ids[ConsultantDemoPersonas[1].Email]+"/grants", map[string]any{"ticks": map[string]any{"hol.manage": all, "HOL01": all}}); r.Status != 200 {
		t.Fatalf("tick preparer: %d %s", r.Status, r.Body)
	}
	orgMustStatus(t, d.prep.do("PUT", "/me/context", map[string]any{"entity_id": d.textiles}), 200, "preparer chooses their client")
	body := func(client string) map[string]any {
		return map[string]any{"date": "2031-03-08", "name": "SYN Prep Client Day", "type": "local", "scope": "client", "client_id": client}
	}
	if r := d.prep.do("POST", "/holiday-calendar", body(d.textiles)); r.Status != 201 {
		t.Fatalf("preparer, their own client: %d %s", r.Status, r.Body)
	}
	if r := d.prep.do("POST", "/holiday-calendar", body(d.retail)); r.Status != 403 || !strings.Contains(string(r.Body), "out_of_scope") {
		t.Fatalf("preparer, a client they are not named on: %d %s", r.Status, r.Body)
	}
}

// A location user (role scoped to locations) stays limited to the
// establishment entries of their own locations; global, state and client
// entries are refused. A person narrowed only by the chosen client (a role
// that is not location-scoped) is not limited.
func TestMayManageHolidayByRoleScope(t *testing.T) {
	s := &Server{}
	locUser := &authCtx{Role: roleDef{ID: "location_user", Scoped: true}, LocationIDs: []string{"loc_a"}}
	admin := &authCtx{Role: roleDef{ID: "consultant_admin"}, LocationIDs: []string{"loc_a"}} // narrowed by the chosen client
	vh := &authCtx{Role: roleDef{ID: "karma_vertical_head", Admin: true}, LocationIDs: []string{"loc_a"}}
	cases := []struct {
		name string
		a    *authCtx
		e    HolidayEntry
		want bool
	}{
		{"location user, own site", locUser, HolidayEntry{Scope: "establishment", LocationID: "loc_a"}, true},
		{"location user, other site", locUser, HolidayEntry{Scope: "establishment", LocationID: "loc_b"}, false},
		{"location user, client", locUser, HolidayEntry{Scope: "client", ClientID: "ent_1"}, false},
		{"location user, state", locUser, HolidayEntry{Scope: "state", State: "Karnataka"}, false},
		{"location user, global", locUser, HolidayEntry{Scope: "global"}, false},
		{"admin with a client chosen, client", admin, HolidayEntry{Scope: "client", ClientID: "ent_1"}, true},
		{"admin with a client chosen, global", admin, HolidayEntry{Scope: "global"}, true},
		{"vertical head with a client chosen, client", vh, HolidayEntry{Scope: "client", ClientID: "ent_1"}, true},
	}
	for _, c := range cases {
		if got := s.mayManageHoliday(c.a, c.e); got != c.want {
			t.Errorf("%s: got %v want %v", c.name, got, c.want)
		}
	}
}

// F-02 (staging 49f679d): the first 2026 entry for one location switched
// the whole organisation off the packaged 2026 calendar, so every other
// location and client printed 0 holidays. Resolution is per location: its
// own layered entries, else the packaged calendar of that year, else the
// advisory gap.
func TestHolidayEntryForOneLocationKeepsPackagedCalendarElsewhere(t *testing.T) {
	d := newHolidayDesk(t)
	before := map[string]float64{}
	for k, x := range map[string][3]string{"coimbatore": {d.textiles, d.coimb}, "thane": {d.retail, d.thane}, "mumbai": {d.retail, d.mumbai}, "tiruppur": {d.textiles, d.tiruppur}} {
		hc := d.calendarOf(t, x[0], x[1], "2026")
		if hc["source"] != "pack" || hc["holidays_for_state"].(float64) == 0 {
			t.Fatalf("%s before any entry: %v", k, hc)
		}
		before[k] = hc["holidays_for_state"].(float64)
	}
	// Location A (Tiruppur): a custom 2026 entry
	orgMustStatus(t, d.admin.doTab(d.textiles, "POST", "/holiday-calendar", map[string]any{"date": "2026-04-10", "name": "SYN Tiruppur Only", "type": "local", "scope": "establishment", "location_id": d.tiruppur}), 201, "entry for A")
	a := d.calendarOf(t, d.textiles, d.tiruppur, "2026")
	if a["source"] != "settings" || a["holidays_for_state"].(float64) != 1 {
		t.Fatalf("location A: %v", a)
	}
	// Location B (same client, same state), the other client (another state)
	for k, x := range map[string][3]string{"coimbatore": {d.textiles, d.coimb}, "thane": {d.retail, d.thane}, "mumbai": {d.retail, d.mumbai}} {
		hc := d.calendarOf(t, x[0], x[1], "2026")
		if hc["source"] != "pack" || hc["gap"] != "" || hc["holidays_for_state"].(float64) != before[k] {
			t.Fatalf("%s after A's entry: %v (had %v packaged holidays)", k, hc, before[k])
		}
	}
	// a client-scope entry reaches that client only; the other client keeps the pack
	orgMustStatus(t, d.admin.doTab(d.textiles, "POST", "/holiday-calendar", map[string]any{"date": "2026-04-11", "name": "SYN Textiles Client Day", "type": "local", "scope": "client", "client_id": d.textiles}), 201, "client entry")
	if hc := d.calendarOf(t, d.textiles, d.coimb, "2026"); hc["source"] != "settings" || hc["holidays_for_state"].(float64) != 1 {
		t.Fatalf("client entry reaches its own location: %v", hc)
	}
	if hc := d.calendarOf(t, d.retail, d.thane, "2026"); hc["source"] != "pack" || hc["holidays_for_state"].(float64) != before["thane"] {
		t.Fatalf("other client after client entry: %v", hc)
	}
	// the Settings page says that unreached locations keep the packaged calendar
	m := d.admin.doTab(d.textiles, "GET", "/holiday-calendar?year=2026", nil).json(t)
	if st := m["status"].(map[string]any); st["source"] != "settings" || st["pack_fallback"] != true {
		t.Fatalf("status %v", st)
	}

	// a year with no packaged calendar: entries for one location do not fill the others
	orgMustStatus(t, d.admin.doTab(d.textiles, "POST", "/holiday-calendar", map[string]any{"date": "2031-04-10", "name": "SYN Tiruppur 2031", "type": "local", "scope": "establishment", "location_id": d.tiruppur}), 201, "2031 entry")
	if hc := d.calendarOf(t, d.textiles, d.tiruppur, "2031"); hc["source"] != "settings" || hc["holidays_for_state"].(float64) != 1 {
		t.Fatalf("2031 location A: %v", hc)
	}
	hc := d.calendarOf(t, d.retail, d.thane, "2031")
	if hc["source"] != "settings" || hc["holidays_for_state"].(float64) != 0 || !strings.Contains(hc["gap"].(string), "holiday calendar for 2031 has no holidays for Maharashtra") {
		t.Fatalf("2031 location B: %v", hc)
	}
	// and 2027, which nobody configured, stays unconfigured everywhere
	if hc := d.calendarOf(t, d.retail, d.thane, "2027"); hc["source"] != "none" || hc["gap"] != "holiday calendar for 2027 not configured" {
		t.Fatalf("2027: %v", hc)
	}
}

// F-03: the notices pack README lists the holiday advisory of each location.
func TestNoticeReadmeListsHolidayAdvisory(t *testing.T) {
	d := newHolidayDesk(t)
	lp := &notices.LocationPack{LocationName: "SYN Site", State: "Telangana"}
	lp.Applicable.Gaps = []string{"POSH notice: no Internal Committee members entered", "Holiday list: holiday calendar for 2027 not configured — holiday table printed blank (add the year under Settings → Holiday calendar)"}
	rd := d.e.srv.noticeReadme(NoticePack{ID: "pk_syn", OrgID: d.admin.org}, []*notices.LocationPack{lp})
	if !strings.Contains(rd, "Advisory: Holiday list: holiday calendar for 2027 not configured") || strings.Contains(rd, "POSH notice") {
		t.Fatalf("README:\n%s", rd)
	}
}
