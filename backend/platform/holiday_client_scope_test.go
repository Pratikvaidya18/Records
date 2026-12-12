// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

import (
	"strings"
	"testing"
)

// F-01 (Marvel/DC run on d5b734e, 12 Dec 2026): a consultant preparer who is
// not named on a client was handed that client's client-scope holiday and the
// client's id by GET /holiday-calendar. Client-scope entries are read only by
// callers who may work on the client; an administrator sees every client's;
// global and state entries stay visible to everyone.
func TestHolidayListHidesClientScopeOfUnassignedClient(t *testing.T) {
	d := newHolidayDesk(t)
	const year = "2031"
	add := func(date, name string, extra map[string]any) {
		body := map[string]any{"date": date, "name": name, "type": "local"}
		for k, v := range extra {
			body[k] = v
		}
		orgMustStatus(t, d.admin.doTab(d.textiles, "POST", "/holiday-calendar", body), 201, name)
	}
	add(year+"-03-05", "SYN Textiles Client Day", map[string]any{"scope": "client", "client_id": d.textiles})
	add(year+"-03-06", "SYN Retail Client Day", map[string]any{"scope": "client", "client_id": d.retail})
	add(year+"-03-07", "SYN Org Wide Day", map[string]any{"scope": "global"})
	add(year+"-03-08", "SYN Retail Site Day", map[string]any{"scope": "establishment", "location_id": d.mumbai})

	body := func(c *client, tab string) (string, map[string]any) {
		t.Helper()
		r := c.doTab(tab, "GET", "/holiday-calendar?year="+year, nil)
		if r.Status != 200 {
			t.Fatalf("list: %d %s", r.Status, r.Body)
		}
		return string(r.Body), r.json(t)
	}
	names := func(m map[string]any) map[string]bool {
		out := map[string]bool{}
		for _, x := range m["items"].([]any) {
			out[x.(map[string]any)["name"].(string)] = true
		}
		return out
	}

	// The preparer is named on Textiles only.
	for _, tab := range []string{d.textiles, ""} {
		raw, m := body(d.prep, tab)
		got := names(m)
		if !got["SYN Textiles Client Day"] || !got["SYN Org Wide Day"] {
			t.Fatalf("tab %q: assigned client's and org-wide holidays must show: %v", tab, got)
		}
		if got["SYN Retail Client Day"] || got["SYN Retail Site Day"] {
			t.Fatalf("tab %q: unassigned client's holidays leaked: %v", tab, got)
		}
		if strings.Contains(raw, d.retail) || strings.Contains(raw, "SYN Retail") {
			t.Fatalf("tab %q: unassigned client id or name in the payload: %s", tab, raw)
		}
		if m["total"].(float64) != 2 {
			t.Fatalf("tab %q: total counts only readable entries, got %v", tab, m["total"])
		}
		if sc := m["facets"].(map[string]any)["scopes"].([]any); len(sc) != 2 {
			t.Fatalf("tab %q: facets count hidden entries: %v", tab, sc)
		}
		// narrowing by the foreign client id finds nothing
		r := d.prep.doTab(tab, "GET", "/holiday-calendar?year="+year+"&client_id="+d.retail, nil)
		if r.Status != 200 || len(r.json(t)["items"].([]any)) != 0 {
			t.Fatalf("tab %q: filter by an unassigned client: %d %s", tab, r.Status, r.Body)
		}
	}

	// Once named on Retail the preparer sees its client holiday too.
	pid := d.prep.do("GET", "/me", nil).json(t)["user"].(map[string]any)["id"].(string)
	orgMustStatus(t, d.admin.do("PUT", "/clients/"+d.retail+"/preparer", map[string]any{"preparer_id": pid}), 200, "assign")
	prep := d.e.login(ConsultantDemoPersonas[1].Email, DemoPassword)
	if got := names(func() map[string]any { _, m := body(prep, d.textiles); return m }()); !got["SYN Retail Client Day"] || !got["SYN Textiles Client Day"] {
		t.Fatalf("after assignment: %v", got)
	}

	// Administrators see every client's entries, with the client id.
	raw, m := body(d.admin, d.textiles)
	got := names(m)
	for _, n := range []string{"SYN Textiles Client Day", "SYN Retail Client Day", "SYN Org Wide Day"} {
		if !got[n] {
			t.Fatalf("administrator misses %q: %v", n, got)
		}
	}
	if !strings.Contains(raw, d.retail) {
		t.Fatalf("administrator should get the client id: %s", raw)
	}
}

// holidayReader is the read test of GET /holiday-calendar: global and state
// entries for all, establishment entries inside the location scope, client
// entries only for a client the caller may work on, and an unknown client
// only for an administrator.
func TestHolidayReaderByRoleAndClient(t *testing.T) {
	e, textiles, retail := consultantClients(t)
	s := e.srv
	org := e.login(ConsultantDemoPersonas[0].Email, DemoPassword).org
	adm := &authCtx{Org: orgView{ID: org}, Role: roleDef{ID: "consultant_admin", Admin: true}}
	prep := &authCtx{Org: adm.Org, Role: roleDef{ID: "consultant_preparer"}, clientAccess: map[string]bool{textiles: true}, LocationIDs: []string{"loc_a"}}
	cases := []struct {
		name string
		a    *authCtx
		e    HolidayEntry
		want bool
	}{
		{"admin, other client", adm, HolidayEntry{Scope: "client", ClientID: retail}, true},
		{"admin, unknown client", adm, HolidayEntry{Scope: "client", ClientID: "ent_gone"}, true},
		{"preparer, assigned client", prep, HolidayEntry{Scope: "client", ClientID: textiles}, true},
		{"preparer, unassigned client", prep, HolidayEntry{Scope: "client", ClientID: retail}, false},
		{"preparer, unknown client", prep, HolidayEntry{Scope: "client", ClientID: "ent_gone"}, false},
		{"preparer, global", prep, HolidayEntry{Scope: "global"}, true},
		{"preparer, state", prep, HolidayEntry{Scope: "state", State: "Karnataka"}, true},
		{"preparer, own site", prep, HolidayEntry{Scope: "establishment", LocationID: "loc_a"}, true},
		{"preparer, other site", prep, HolidayEntry{Scope: "establishment", LocationID: "loc_b"}, false},
	}
	for _, c := range cases {
		if got := s.holidayReader(c.a)(c.e); got != c.want {
			t.Errorf("%s: got %v want %v", c.name, got, c.want)
		}
	}
}
