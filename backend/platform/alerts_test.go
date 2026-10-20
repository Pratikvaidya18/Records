// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	"interim-registers/workforce"
)

// ---------- fixtures ----------

// alertsTestCompliance adds a deterministic returns calendar to the fake
// engine: one EPF item per location and month, due on the 15th.
type alertsTestCompliance struct{ fakeCompliance }

func (alertsTestCompliance) ReturnsCalendar(locs []workforce.Location, from, to, today string) ([]workforce.ReturnDue, []workforce.ReturnUnsupported) {
	var out []workforce.ReturnDue
	for _, l := range locs {
		for _, p := range periodsBetween(from, to) {
			due := p + "-15"
			st := "due"
			if due < today {
				st = "overdue"
			}
			out = append(out, workforce.ReturnDue{ID: "epf-" + l.ID + "-" + p, LocationID: l.ID, LocationName: l.Name, State: l.State,
				Obligation: "EPF contribution and ECR (monthly)", ActCode: "epf", Period: p, DueDate: due, Status: st, ComputedStatus: st,
				Provenance: workforce.Provenance{Source: "synthetic test rule", Status: "official_verified"}})
		}
	}
	return out, nil
}

func newAlertsEnv(t *testing.T, at time.Time) *testEnv {
	t.Helper()
	clock := &testClock{t: at}
	rend := &fakeRenderer{}
	srv, err := NewServer(Config{DataDir: t.TempDir(), Clock: clock.Now, TestModePayments: true}, newFakeLib(), rend, alertsTestCompliance{})
	if err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	mux.Handle("/api/v2/", srv.Handler())
	hs := httptest.NewServer(mux)
	e := &testEnv{t: t, srv: srv, http: hs, rend: rend, clock: clock}
	t.Cleanup(func() { hs.Close(); srv.Close() })
	return e
}

func (c *client) alertsLogin(email, password string) *client {
	c.e.t.Helper()
	r := c.do("POST", "/auth/login", map[string]any{"email": email, "password": password})
	if r.Status != http.StatusOK {
		c.e.t.Fatalf("login %s: %d %s", email, r.Status, r.Body)
	}
	c.csrf = r.json(c.e.t)["csrf"].(string)
	return c
}

func alertsMkLocation(t *testing.T, c *client, name string) string {
	t.Helper()
	r := c.do("POST", "/locations", map[string]any{"name": name, "state": "Karnataka", "city": "Bengaluru", "establishment_types": []string{"shop"}})
	if r.Status != http.StatusCreated {
		t.Fatalf("location: %d %s", r.Status, r.Body)
	}
	return r.json(t)["id"].(string)
}

func alertsItem(kind string, days int) CalendarItem {
	return CalendarItem{ID: kind + "-x", Kind: kind, Title: "Item", DueDate: "2026-10-20", DaysUntil: days, LocationID: "loc_1"}
}

// ---------- rule evaluation (fixed clock) ----------

func TestAlertsStageLeadTimesAndEscalation(t *testing.T) {
	set := alertsDefaultSettings("org")
	cases := map[int]string{7: "T-7", 5: "", 3: "T-3", 1: "T-1", 0: "due_today", -1: "overdue", -9: "overdue"}
	for d, want := range cases {
		if got := alertsStage(alertsItem("return", d), set); got != want {
			t.Errorf("days %d: stage %q, want %q", d, got, want)
		}
	}
	if got := alertsStage(alertsItem("licence", 30), set); got != "T-30" {
		t.Errorf("licence lead 30: %q", got)
	}
	if got := alertsStage(alertsItem("task", 1), set); got != "" {
		t.Errorf("tasks keep their own due-soon chasers, got %q", got)
	}
	set.OverdueDaily = false
	if alertsStage(alertsItem("return", -2), set) != "" || alertsStage(alertsItem("return", -1), set) != "overdue" {
		t.Error("without daily overdue reminders only the first overdue day reminds")
	}

	members := []alertsMember{
		{User: User{ID: "usr_admin", Email: "a@example.com"}, Role: roleTable["company_admin"], Prefs: ReminderPrefs{OptOut: map[string]bool{}}},
		{User: User{ID: "usr_prep", Email: "p@example.com"}, Role: roleTable["preparer"], Prefs: ReminderPrefs{OptOut: map[string]bool{}}},
	}
	set = alertsDefaultSettings("org")
	local := time.Date(2026, 10, 20, 10, 0, 0, 0, alertsIST)
	none := func(string) bool { return false }
	ev := alertsEvaluate("org", []CalendarItem{alertsItem("return", -2)}, set, members, local, none)
	if len(ev.Deliveries) != 1 || ev.Deliveries[0].Stage != "overdue" || ev.Deliveries[0].Member.User.ID != "usr_admin" {
		t.Fatalf("2 days overdue: %+v", ev.Deliveries)
	}
	set.Kinds["return_due"] = ReminderKindRule{Enabled: true, Roles: []string{"preparer"}}
	ev = alertsEvaluate("org", []CalendarItem{alertsItem("return", -3)}, set, members, local, none)
	stages := map[string]string{}
	for _, d := range ev.Deliveries {
		stages[d.Member.User.ID+"|"+d.Stage] = d.Channel
	}
	if _, ok := stages["usr_prep|overdue"]; !ok {
		t.Errorf("preparer should get the overdue reminder: %v", stages)
	}
	if _, ok := stages["usr_admin|escalated"]; !ok {
		t.Errorf("after 3 days the administrator is escalated to: %v", stages)
	}
	if _, ok := stages["usr_admin|overdue"]; ok {
		t.Errorf("the role rule names preparers only: %v", stages)
	}
	set.Kinds["return_due"] = ReminderKindRule{Enabled: false}
	if ev := alertsEvaluate("org", []CalendarItem{alertsItem("return", -3)}, set, members, local, none); len(ev.Deliveries) != 0 {
		t.Error("a disabled reminder type sends nothing")
	}
}

func TestAlertsQuietHoursAndIdempotency(t *testing.T) {
	set := alertsDefaultSettings("org")
	set.Channels = map[string]bool{"in_app": true, "email": true, "whatsapp": true}
	m := alertsMember{User: User{ID: "usr_a", Email: "a@example.com", Name: "Asha Admin"}, Role: roleTable["company_admin"],
		Prefs: ReminderPrefs{Email: true, WhatsApp: true, Phone: "+919800000001", OptOut: map[string]bool{}}}
	items := []CalendarItem{alertsItem("return", 3)}
	for _, tc := range []struct {
		h, min int
		quiet  bool
	}{{22, 0, true}, {2, 30, true}, {7, 59, true}, {8, 0, false}, {20, 59, false}, {21, 0, true}} {
		if got := alertsQuiet(time.Date(2026, 10, 18, tc.h, tc.min, 0, 0, alertsIST), set); got != tc.quiet {
			t.Errorf("%02d:%02d quiet=%v want %v", tc.h, tc.min, got, tc.quiet)
		}
	}
	night := time.Date(2026, 10, 18, 23, 0, 0, 0, alertsIST)
	ev := alertsEvaluate("org", items, set, []alertsMember{m}, night, func(string) bool { return false })
	if len(ev.Deliveries) != 1 || ev.Deliveries[0].Channel != "in_app" || ev.Deferred != 2 {
		t.Fatalf("quiet hours: in-app only, email and WhatsApp deferred: %+v deferred %d", ev.Deliveries, ev.Deferred)
	}
	day := time.Date(2026, 10, 18, 10, 0, 0, 0, alertsIST)
	sent := map[string]bool{}
	ev = alertsEvaluate("org", items, set, []alertsMember{m}, day, func(k string) bool { return sent[k] })
	if len(ev.Deliveries) != 3 {
		t.Fatalf("daytime: three channels, got %d", len(ev.Deliveries))
	}
	for _, d := range ev.Deliveries {
		sent[d.Key] = true
	}
	if ev := alertsEvaluate("org", items, set, []alertsMember{m}, day, func(k string) bool { return sent[k] }); len(ev.Deliveries) != 0 {
		t.Fatalf("same day again: nothing new, got %d", len(ev.Deliveries))
	}
	if ev := alertsEvaluate("org", items, set, []alertsMember{m}, day.AddDate(0, 0, 1), func(k string) bool { return sent[k] }); len(ev.Deliveries) != 3 {
		t.Fatalf("next day: a new reminder per channel, got %d", len(ev.Deliveries))
	}
	m.Prefs.OptOut["return_due"] = true
	if ev := alertsEvaluate("org", items, set, []alertsMember{m}, day, func(string) bool { return false }); len(ev.Deliveries) != 0 {
		t.Fatal("an opted-out reminder type is not sent on any channel")
	}
}

func TestAlertsLocationScopedRecipients(t *testing.T) {
	set := alertsDefaultSettings("org")
	set.Kinds["return_due"] = ReminderKindRule{Enabled: true, Roles: []string{"location_user"}}
	lu := alertsMember{User: User{ID: "usr_lu", LocationIDs: []string{"loc_2"}}, Role: roleTable["location_user"], Prefs: ReminderPrefs{OptOut: map[string]bool{}}}
	it1, it2 := alertsItem("return", 1), alertsItem("return", 1)
	it2.ID, it2.LocationID = "other", "loc_2"
	ev := alertsEvaluate("org", []CalendarItem{it1, it2}, set, []alertsMember{lu}, time.Date(2026, 10, 18, 10, 0, 0, 0, alertsIST), func(string) bool { return false })
	if len(ev.Deliveries) != 1 || ev.Deliveries[0].Item.LocationID != "loc_2" {
		t.Fatalf("a location user hears only about their locations: %+v", ev.Deliveries)
	}
}

// ---------- outbox rendering ----------

func TestAlertsWhatsAppCarriesNoPersonalData(t *testing.T) {
	risky := []CalendarItem{
		{ID: "req:1", Kind: "missing_data", Title: "Missing information requested: salary ₹25,000 of Ramesh Kumar", DueDate: "2026-10-20", DaysUntil: -2, LocationName: "Pune plant", Link: "/records/workspace/x"},
		{ID: "task:1", Kind: "task", Title: "Fix bank account 123456789012 for Sunita", DueDate: "2026-10-20", DaysUntil: -4, Link: "/records/workspace/tasks/1"},
		{ID: "ret:1", Kind: "return", Title: "EPF contribution Rs 45000 arrears", DueDate: "2026-10-15", DaysUntil: -3, LocationName: "Site 400001", Link: "/records/workspace/returns/1", PenaltyFamily: "pf_late"},
	}
	for _, it := range risky {
		for _, lang := range []string{"en", "hi"} {
			for _, stage := range []string{"T-3", "overdue", "escalated"} {
				m := alertsRender(alertsRenderInput{Channel: "whatsapp", Item: it, Stage: stage, Lang: lang, ToName: "Asha Admin", BaseURL: "https://records.example"})
				all := m.Body + strings.Join(m.Variables, " ")
				for _, bad := range []string{"₹", "25,000", "Ramesh", "Sunita", "123456789012", "45000", "Asha", "400001", "Rs "} {
					if strings.Contains(all, bad) {
						t.Errorf("%s %s %s: WhatsApp text contains %q: %s", it.ID, lang, stage, bad, all)
					}
				}
				if !strings.HasPrefix(m.Template, "records_") || len(m.Variables) != 5 || !strings.Contains(m.Body, "STOP") {
					t.Errorf("template %q vars %d body %q", m.Template, len(m.Variables), m.Body)
				}
				if !strings.HasPrefix(m.Variables[4], "https://records.example/records/") {
					t.Errorf("WhatsApp links into the app: %q", m.Variables[4])
				}
			}
		}
	}
	m := alertsRender(alertsRenderInput{Channel: "email", Item: risky[2], Stage: "overdue", Lang: "en", ToName: "Asha Admin", BaseURL: "https://records.example"})
	if !strings.Contains(m.Body, "Possible exposure") || !strings.Contains(m.Body, "verify with your adviser") || !strings.Contains(m.Body, "Reminder settings") {
		t.Errorf("overdue email carries the penalty reference and opt-out text: %s", m.Body)
	}
	hi := alertsRender(alertsRenderInput{Channel: "email", Item: risky[2], Stage: "T-3", Lang: "hi", ToName: "Asha", BaseURL: "https://records.example"})
	if !strings.Contains(hi.Body, "नमस्ते") || strings.Contains(hi.Body, "Possible exposure") {
		t.Errorf("Hindi upcoming email: %s", hi.Body)
	}
}

// ---------- adapters (fakes only; nothing leaves the machine) ----------

func TestAlertsWhatsAppAdapterAgainstFake(t *testing.T) {
	var got map[string]any
	var auth, path string
	fake := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		auth, path = r.Header.Get("Authorization"), r.URL.Path
		_ = json.NewDecoder(r.Body).Decode(&got)
		_, _ = w.Write([]byte(`{"messages":[{"id":"wamid.fake1"}]}`))
	}))
	defer fake.Close()
	env := map[string]string{"RECORDS_WHATSAPP_TOKEN": "test-token", "RECORDS_WHATSAPP_PHONE_NUMBER_ID": "1234", "RECORDS_WHATSAPP_API_BASE": fake.URL}
	n := newWhatsAppNotifier(func(k string) string { return env[k] })
	if n.Configured() {
		t.Fatal("without RECORDS_NOTIFY_LIVE=1 the adapter is never configured")
	}
	if _, err := n.Send(context.Background(), OutboxMessage{}, "+919800000001"); err == nil {
		t.Fatal("an unconfigured adapter refuses to send")
	}
	env["RECORDS_NOTIFY_LIVE"] = "1"
	n = newWhatsAppNotifier(func(k string) string { return env[k] })
	m := alertsRender(alertsRenderInput{Channel: "whatsapp", Item: CalendarItem{ID: "ret:1", Kind: "return", Title: "ESI contribution", DueDate: "2026-10-15", DaysUntil: -1, Link: "/records/workspace/returns/1"},
		Stage: "overdue", Lang: "hi", BaseURL: "https://records.example"})
	id, err := n.Send(context.Background(), m, "+919800000001")
	if err != nil || id != "wamid.fake1" {
		t.Fatalf("send: %q %v", id, err)
	}
	if auth != "Bearer test-token" || path != "/v21.0/1234/messages" {
		t.Errorf("auth %q path %q", auth, path)
	}
	tpl := got["template"].(map[string]any)
	if got["to"] != "919800000001" || tpl["name"] != "records_return_due_overdue_v1" || tpl["language"].(map[string]any)["code"] != "hi" {
		t.Errorf("payload: %v", got)
	}
	if ps := tpl["components"].([]any)[0].(map[string]any)["parameters"].([]any); len(ps) != 5 {
		t.Errorf("five body variables, got %d", len(ps))
	}
}

// alertsFakeSMTP accepts one message on a local listener.
func alertsFakeSMTP(t *testing.T) (string, string, func() string) {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	var mu sync.Mutex
	var data strings.Builder
	done := make(chan struct{})
	go func() {
		defer close(done)
		c, err := ln.Accept()
		if err != nil {
			return
		}
		defer c.Close()
		_ = c.SetDeadline(time.Now().Add(10 * time.Second))
		rd := bufio.NewReader(c)
		say := func(s string) { _, _ = io.WriteString(c, s+"\r\n") }
		say("220 fake ESMTP")
		inData := false
		for {
			line, err := rd.ReadString('\n')
			if err != nil {
				return
			}
			if inData {
				if line == ".\r\n" {
					inData = false
					say("250 queued")
					continue
				}
				mu.Lock()
				data.WriteString(line)
				mu.Unlock()
				continue
			}
			cmd := strings.ToUpper(strings.TrimSpace(line))
			switch {
			case strings.HasPrefix(cmd, "EHLO"):
				_, _ = io.WriteString(c, "250-fake\r\n250 AUTH PLAIN\r\n")
			case strings.HasPrefix(cmd, "AUTH"):
				say("235 ok")
			case strings.HasPrefix(cmd, "MAIL"), strings.HasPrefix(cmd, "RCPT"):
				say("250 ok")
			case cmd == "DATA":
				inData = true
				say("354 go")
			case cmd == "QUIT":
				say("221 bye")
				return
			default:
				say("250 ok")
			}
		}
	}()
	host, port, _ := net.SplitHostPort(ln.Addr().String())
	t.Cleanup(func() { ln.Close() })
	return host, port, func() string { <-done; mu.Lock(); defer mu.Unlock(); return data.String() }
}

func TestAlertsSMTPAdapterAgainstFake(t *testing.T) {
	host, port, read := alertsFakeSMTP(t)
	env := map[string]string{"RECORDS_SMTP_HOST": host, "RECORDS_SMTP_PORT": port, "RECORDS_SMTP_USERNAME": "u", "RECORDS_SMTP_PASSWORD": "p",
		"RECORDS_SMTP_FROM": "reminders@records.example", "RECORDS_NOTIFY_LIVE": "1"}
	n := newSMTPNotifier(func(k string) string { return env[k] })
	if !n.Configured() {
		t.Fatal("complete configuration with the live switch is configured")
	}
	m := alertsRender(alertsRenderInput{Channel: "email", Item: CalendarItem{ID: "ret:1", Kind: "return", Title: "ESI contribution", DueDate: "2026-10-15", DaysUntil: 2, Link: "/records/workspace/returns/1"},
		Stage: "T-2", Lang: "en", ToName: "Asha", BaseURL: "https://records.example"})
	if _, err := n.Send(context.Background(), m, "asha@example.com"); err != nil {
		t.Fatal(err)
	}
	got := read()
	if !strings.Contains(got, "Subject: Records: ESI contribution") || !strings.Contains(got, "To: asha@example.com") {
		t.Errorf("message: %s", got)
	}
	if _, err := n.Send(context.Background(), OutboxMessage{Subject: "x\r\nBcc: evil@example.com"}, "a@example.com"); err == nil {
		t.Error("header injection is refused")
	}
}

// ---------- end to end ----------

func TestAlertsRunOutboxInAppAndTenancy(t *testing.T) {
	e := newAlertsEnv(t, time.Date(2026, 10, 18, 9, 0, 0, 0, time.UTC)) // 14:30 IST
	if e.srv.alerts.quit != nil {
		t.Fatal("the scheduler is off unless RECORDS_REMINDER_INTERVAL is set")
	}
	a := e.client().mustRegister("alerts-a@example.com")
	b := e.client().mustRegister("alerts-b@example.com")
	l1 := alertsMkLocation(t, a, "Bengaluru office")
	l2 := alertsMkLocation(t, a, "Mysuru site")
	alertsMkLocation(t, b, "Other org site")
	if r := a.do("POST", "/members", map[string]any{"email": "alerts-lu@example.com", "name": "Lata Location", "role": "location_user", "location_ids": []string{l2}, "initial_password": "correct horse battery"}); r.Status != 201 {
		t.Fatalf("member: %d %s", r.Status, r.Body)
	}
	lu := e.client().alertsLogin("alerts-lu@example.com", "correct horse battery")

	// calendar: returns, registers, payroll, notices for both locations
	r := a.do("GET", "/alerts/calendar?from=2026-10&to=2026-10", nil)
	if r.Status != 200 {
		t.Fatalf("calendar: %d %s", r.Status, r.Body)
	}
	cal := r.json(t)
	kinds := map[string]int{}
	var overdueRet map[string]any
	for _, x := range cal["items"].([]any) {
		it := x.(map[string]any)
		kinds[it["kind"].(string)]++
		if it["kind"] == "return" && it["location_id"] == l1 && it["status"] == "overdue" {
			overdueRet = it
		}
	}
	for _, k := range []string{"return", "register", "payroll_upload", "notice"} {
		if kinds[k] == 0 {
			t.Errorf("calendar has no %s item: %v", k, kinds)
		}
	}
	if overdueRet == nil || !strings.Contains(overdueRet["exposure"].(string), "Possible exposure") || !strings.Contains(overdueRet["exposure"].(string), "verify with your adviser") {
		t.Fatalf("overdue EPF return shows possible exposure: %v", overdueRet)
	}
	// location scoping of the calendar
	for _, x := range lu.do("GET", "/alerts/calendar?from=2026-10&to=2026-10", nil).json(t)["items"].([]any) {
		if loc := x.(map[string]any)["location_id"]; loc != l2 {
			t.Fatalf("location user sees another location's item: %v", x)
		}
	}
	// tenancy: org B sees none of A's locations
	for _, x := range b.do("GET", "/alerts/calendar?from=2026-10&to=2026-10", nil).json(t)["items"].([]any) {
		if loc := x.(map[string]any)["location_id"]; loc == l1 || loc == l2 {
			t.Fatal("org B sees org A's calendar")
		}
	}

	// configure: email and WhatsApp on, return reminders also to location users
	set := a.do("GET", "/alerts/settings", nil).json(t)["settings"].(map[string]any)
	set["channels"] = map[string]bool{"in_app": true, "email": true, "whatsapp": true}
	set["kinds"].(map[string]any)["return_due"] = map[string]any{"enabled": true, "roles": []string{"company_admin", "location_user"}}
	if r := a.do("PUT", "/alerts/settings", set); r.Status != 200 {
		t.Fatalf("settings: %d %s", r.Status, r.Body)
	}
	if r := lu.do("PUT", "/alerts/settings", set); r.Status != 403 {
		t.Fatalf("a location user cannot configure rules: %d", r.Status)
	}
	bad := map[string]any{}
	for k, v := range set {
		bad[k] = v
	}
	bad["lead_days"] = []int{-1}
	if r := a.do("PUT", "/alerts/settings", bad); r.Status != 422 {
		t.Fatalf("invalid lead days: %d", r.Status)
	}
	if r := a.do("PUT", "/alerts/preferences", map[string]any{"email": true, "whatsapp": true, "phone": "+919800000001", "language": "hi"}); r.Status != 200 {
		t.Fatalf("prefs: %d %s", r.Status, r.Body)
	} else if p := r.json(t)["preferences"].(map[string]any); p["phone_masked"] != "•••• 0001" {
		t.Errorf("phone is shown masked: %v", p)
	}
	if r := a.do("PUT", "/alerts/preferences", map[string]any{"whatsapp": true, "phone": "98000"}); r.Status != 422 {
		t.Errorf("a bad phone is refused: %d", r.Status)
	}

	// run
	if r := lu.do("POST", "/reminders/run", nil); r.Status != 403 {
		t.Fatalf("only administrators run reminders: %d", r.Status)
	}
	r = a.do("POST", "/reminders/run", nil)
	if r.Status != 200 {
		t.Fatalf("run: %d %s", r.Status, r.Body)
	}
	counts := r.json(t)["run"].(map[string]any)["counts"].(map[string]any)
	if counts["in_app"] == nil || counts["email"] == nil || counts["whatsapp"] == nil {
		t.Fatalf("run counts: %v", counts)
	}
	again := a.do("POST", "/reminders/run", nil).json(t)["run"].(map[string]any)["counts"].(map[string]any)
	if len(again) != 0 {
		t.Fatalf("a second run the same day delivers nothing new: %v", again)
	}
	// outbox: rendered, not sent, masked addresses, admin only, own org only
	ob := a.do("GET", "/alerts/outbox?limit=200", nil)
	if ob.Status != 200 {
		t.Fatalf("outbox: %d %s", ob.Status, ob.Body)
	}
	items := ob.json(t)["items"].([]any)
	if len(items) == 0 {
		t.Fatal("outbox is empty")
	}
	for _, x := range items {
		m := x.(map[string]any)
		if m["status"] != outboxNotSent || m["status_label"] != "not sent — channel not configured" {
			t.Fatalf("outbox mode only: %v", m)
		}
		if strings.Contains(m["to_masked"].(string), "alerts-a@") || strings.Contains(fmt.Sprint(m), "919800000001") {
			t.Fatalf("raw address in outbox: %v", m)
		}
	}
	if r := lu.do("GET", "/alerts/outbox", nil); r.Status != 403 {
		t.Fatalf("outbox is for administrators: %d", r.Status)
	}
	if n := len(b.do("GET", "/alerts/outbox", nil).json(t)["items"].([]any)); n != 0 {
		t.Fatalf("org B sees org A's outbox: %d", n)
	}
	// in-app: addressed notifications
	ntf := func(c *client) []any {
		return c.do("GET", "/notifications?kind=reminder", nil).json(t)["items"].([]any)
	}
	if len(ntf(a)) == 0 {
		t.Fatal("administrator has in-app reminders")
	}
	luN := ntf(lu)
	if len(luN) == 0 {
		t.Fatal("location user has return reminders for their location")
	}
	for _, x := range luN {
		if strings.Contains(fmt.Sprint(x), "Bengaluru office") {
			t.Fatalf("location user got a reminder for another location: %v", x)
		}
	}
	if len(ntf(b)) != 0 {
		t.Fatal("org B received org A's reminders")
	}
	// audit: the manual run is recorded by the middleware
	au := a.do("GET", "/audit?limit=50", nil)
	if au.Status == 200 && !strings.Contains(string(au.Body), "/reminders/run") {
		t.Error("the run is in the audit log")
	}
	// summary widget
	sm := a.do("GET", "/alerts/summary", nil).json(t)
	if sm["counts"].(map[string]any)["overdue"].(float64) == 0 {
		t.Errorf("summary: %v", sm["counts"])
	}
}

func TestAlertsICSFeed(t *testing.T) {
	e := newAlertsEnv(t, time.Date(2026, 10, 18, 9, 0, 0, 0, time.UTC))
	a := e.client().mustRegister("ics-a@example.com")
	b := e.client().mustRegister("ics-b@example.com")
	alertsMkLocation(t, a, "Bengaluru office")
	if r := e.client().raw("GET", "/alerts/calendar.ics?token=not-a-real-token-at-all-xx", nil, "", nil); r.Status != 404 {
		t.Fatalf("unknown token: %d", r.Status)
	}
	r := a.do("POST", "/alerts/feed", nil)
	if r.Status != 201 {
		t.Fatalf("feed: %d %s", r.Status, r.Body)
	}
	path := strings.TrimPrefix(r.json(t)["path"].(string), "/api/v2")
	anon := e.client()
	f := anon.raw("GET", path, nil, "", nil)
	if f.Status != 200 || !strings.HasPrefix(f.Header.Get("Content-Type"), "text/calendar") {
		t.Fatalf("ics: %d %s", f.Status, f.Header)
	}
	body := string(f.Body)
	for _, want := range []string{"BEGIN:VCALENDAR\r\n", "BEGIN:VEVENT", "DTSTART;VALUE=DATE:", "EPF contribution", "END:VCALENDAR\r\n"} {
		if !strings.Contains(body, want) {
			t.Errorf("ics lacks %q", want)
		}
	}
	for _, ln := range strings.Split(body, "\r\n") {
		if len(ln) > 75 {
			t.Fatalf("unfolded line: %q", ln)
		}
	}
	if st := a.do("GET", "/alerts/feed", nil).json(t); st["active"] != true || st["last_used"] == nil {
		t.Errorf("status: %v", st)
	}
	if bf := b.do("GET", "/alerts/feed", nil).json(t); bf["active"] != false {
		t.Error("org B has no feed")
	}
	if r := a.do("DELETE", "/alerts/feed", nil); r.Status != 200 {
		t.Fatalf("revoke: %d", r.Status)
	}
	if r := anon.raw("GET", path, nil, "", nil); r.Status != 404 {
		t.Fatalf("revoked token still works: %d", r.Status)
	}
}

// ---------- penalty library ----------

func TestPenaltyLibraryIntegrity(t *testing.T) {
	lib, err := penalties()
	if err != nil {
		t.Fatal(err)
	}
	if len(lib.Entries) < 15 {
		t.Fatalf("library has %d entries", len(lib.Entries))
	}
	ids := map[string]bool{}
	fams := map[string]int{}
	for _, e := range lib.Entries {
		if ids[e.ID] {
			t.Errorf("duplicate id %s", e.ID)
		}
		ids[e.ID] = true
		if lib.Families[e.Family] == "" {
			t.Errorf("%s: unknown family %s", e.ID, e.Family)
		}
		fams[e.Family]++
		if e.Provenance != "records_research_unverified" || e.Verify != "verify with your adviser" {
			t.Errorf("%s: provenance %q verify %q", e.ID, e.Provenance, e.Verify)
		}
		if e.Unsourced {
			if e.UnsourcedReason == "" {
				t.Errorf("%s: unsourced entries say why", e.ID)
			}
			if e.PenaltySummary != "" {
				t.Errorf("%s: an unsourced entry shows no figure", e.ID)
			}
			continue
		}
		if len(e.Sources) == 0 {
			t.Errorf("%s: no source and not marked unsourced", e.ID)
		}
		for _, s := range e.Sources {
			if !strings.HasPrefix(s.URL, "https://") || s.Title == "" {
				t.Errorf("%s: source %+v", e.ID, s)
			}
		}
		if e.PenaltySummary == "" || (e.ProvisionOld == "" && e.ProvisionCode == "") {
			t.Errorf("%s: sourced entries name the provision and the penalty", e.ID)
		}
	}
	for f := range lib.Families {
		if fams[f] == 0 {
			t.Errorf("family %s has no entry", f)
		}
	}
	if x := penaltyExposure("pf_late"); !strings.HasPrefix(x, "Possible exposure: ") || !strings.Contains(x, "verify with your adviser") {
		t.Errorf("exposure: %q", x)
	}
	if penaltyExposure("lwf_late") != "" {
		t.Error("an unsourced family shows no exposure line")
	}
	e := newAlertsEnv(t, time.Date(2026, 10, 18, 9, 0, 0, 0, time.UTC))
	a := e.client().mustRegister("pen-a@example.com")
	r := a.do("GET", "/alerts/penalties?q=pf", nil)
	if r.Status != 200 || !strings.Contains(string(r.Body), "pf-s14b") || !strings.Contains(string(r.Body), "owner_matrix") {
		t.Fatalf("penalties: %d %s", r.Status, r.Body)
	}
	if r := a.do("GET", "/alerts/penalties?family=nope", nil); r.Status != 400 {
		t.Fatalf("unknown family: %d", r.Status)
	}
}

// ---------- priority score and data-gap chasers ----------

func TestAlertsReturnPriorityScore(t *testing.T) {
	w := alertsDefaultPriority() // 0.4 urgency, 0.25 exposure, 0.25 readiness, 0.1 mode, horizon 30
	// overdue PF return, data pending, offline: every component 1 → 100
	if p := ReturnPriorityScore(PriorityInput{DaysUntil: -2, PenaltyFamily: "pf_late", Readiness: "data_pending"}, w); p.Score != 100 || p.Band != "high" {
		t.Fatalf("overdue, pending, offline PF: %+v", p)
	}
	// 15 days out (urgency 0.5), LWF unsourced (0.4), data ready (0.2), online (0.5):
	// 100 × (0.4×0.5 + 0.25×0.4 + 0.25×0.2 + 0.1×0.5) / 1.0 = 40 → medium
	if p := ReturnPriorityScore(PriorityInput{DaysUntil: 15, PenaltyFamily: "lwf_late", Readiness: "data_ready", Online: true}, w); p.Score != 40 || p.Band != "medium" || p.Mode != "online" {
		t.Fatalf("hand-worked medium: %+v", p)
	}
	// beyond the horizon, ready, online, unsourced → low
	if p := ReturnPriorityScore(PriorityInput{DaysUntil: 60, PenaltyFamily: "lwf_late", Readiness: "data_ready", Online: true}, w); p.Band != "low" {
		t.Fatalf("far away: %+v", p)
	}
	// weights are settings: urgency only
	if p := ReturnPriorityScore(PriorityInput{DaysUntil: 15}, PriorityWeights{Urgency: 1, HorizonDays: 30}); p.Score != 50 {
		t.Fatalf("urgency-only weights: %+v", p)
	}
	set := alertsDefaultSettings("o")
	set.Priority = PriorityWeights{Urgency: 2, HorizonDays: 30}
	if errs := alertsValidateSettings(&set); len(errs) == 0 {
		t.Fatal("a weight above 1 is refused")
	}
}

func TestAlertsDataGapChasersFromReadinessLedger(t *testing.T) {
	e := newAlertsEnv(t, time.Date(2026, 10, 18, 9, 0, 0, 0, time.UTC))
	a := e.client().mustRegister("gap-a@example.com")
	loc := alertsMkLocation(t, a, "Bengaluru office")
	if r := a.do("POST", "/members", map[string]any{"email": "gap-prep@example.com", "name": "Pran Preparer", "role": "preparer", "initial_password": "correct horse battery"}); r.Status != 201 {
		t.Fatalf("member: %d %s", r.Status, r.Body)
	}
	prep := e.client().alertsLogin("gap-prep@example.com", "correct horse battery")
	prepID := prep.do("GET", "/me", nil).json(t)["user"].(map[string]any)["id"].(string)
	retID := "ret:epf-" + loc + "-2026-10"
	prevReadiness := alertsReadinessSource
	alertsReadinessSource = func(_ *Server, orgID string) []alertsReadinessGap {
		return []alertsReadinessGap{{ID: "g1", Title: "Attendance for 2026-10 (Bengaluru office)", BlocksKind: "return", BlocksRef: retID, LocationID: loc,
			Period: "2026-10", OwnerUserID: prepID, DueDate: "2026-10-17", ChatLink: "/myspace/records?card=gap-g1"}}
	}
	t.Cleanup(func() { alertsReadinessSource = prevReadiness })

	pr := a.do("GET", "/alerts/priority/returns", nil)
	if pr.Status != 200 {
		t.Fatalf("priority: %d %s", pr.Status, pr.Body)
	}
	var found map[string]any
	for _, x := range pr.json(t)["items"].([]any) {
		if x.(map[string]any)["id"] == retID {
			found = x.(map[string]any)
		}
	}
	if found == nil || found["priority"].(map[string]any)["readiness"] != "data_pending" {
		t.Fatalf("the ledger gap marks the return data pending: %v", found)
	}
	if r := a.do("POST", "/reminders/run", nil); r.Status != 200 {
		t.Fatalf("run: %d", r.Status)
	}
	var gapNote map[string]any
	for _, x := range prep.do("GET", "/notifications?kind=reminder", nil).json(t)["items"].([]any) {
		if strings.HasPrefix(x.(map[string]any)["title"].(string), "Data needed:") {
			gapNote = x.(map[string]any)
		}
	}
	if gapNote == nil || gapNote["link"] != "/myspace/records?card=gap-g1" {
		t.Fatalf("the preparer who owes the data gets the chaser linking to the chat card: %v", gapNote)
	}
	sc := a.do("GET", "/alerts/settings/schema", nil).json(t)
	if !strings.Contains(fmt.Sprint(sc["settings"]), "priority.readiness") {
		t.Fatalf("schema lists the priority weights: %v", sc)
	}
}

// ---------- internal alerts: MW revision watch and freshness review ----------

// alertsFakeReview is a mutable stand-in for V's review workflow.
type alertsFakeReview struct {
	mu sync.Mutex
	st alertsReviewState
}

func (f *alertsFakeReview) install(t *testing.T) {
	prev := alertsReviewSource
	alertsReviewSource = func(*Server) alertsReviewState {
		f.mu.Lock()
		defer f.mu.Unlock()
		out := f.st
		out.MW = append([]alertsMWCycle(nil), f.st.MW...)
		out.Quarterly = append([]alertsQuarterItem(nil), f.st.Quarterly...)
		out.Published = append([]alertsMWPublication(nil), f.st.Published...)
		return out
	}
	t.Cleanup(func() { alertsReviewSource = prev })
}

func (f *alertsFakeReview) edit(fn func(st *alertsReviewState)) {
	f.mu.Lock()
	fn(&f.st)
	f.mu.Unlock()
}

func alertsSetDay(e *testEnv, y, m, d int) {
	e.clock.mu.Lock()
	e.clock.t = time.Date(y, time.Month(m), d, 4, 30, 0, 0, time.UTC) // 10:00 IST
	e.clock.mu.Unlock()
}

func alertsReminderStages(t *testing.T, c *client, kind string) []string {
	t.Helper()
	var out []string
	r := c.do("GET", "/alerts/reminders", nil)
	if r.Status != 200 {
		t.Fatalf("reminders: %d %s", r.Status, r.Body)
	}
	for _, x := range r.json(t)["items"].([]any) {
		m := x.(map[string]any)
		if m["kind"] == kind {
			out = append(out, m["stage"].(string))
		}
	}
	sort.Strings(out)
	return out
}

func alertsFindTask(t *testing.T, c *client, prefix string) map[string]any {
	t.Helper()
	var found map[string]any
	r := c.do("GET", "/tasks?limit=100", nil)
	if r.Status != 200 {
		t.Fatalf("tasks: %d %s", r.Status, r.Body)
	}
	for _, x := range r.json(t)["items"].([]any) {
		tk := x.(map[string]any)
		if tt, ok := tk["task"].(map[string]any); ok {
			tk = tt
		}
		if strings.HasPrefix(fmt.Sprint(tk["title"]), prefix) {
			if found != nil {
				t.Fatalf("one task per subject, found two for %q", prefix)
			}
			found = tk
		}
	}
	return found
}

func TestAlertsMWRevisionSequenceToPublish(t *testing.T) {
	e := newAlertsEnv(t, time.Date(2026, 10, 2, 4, 30, 0, 0, time.UTC))
	if err := e.srv.SeedPlatform(); err != nil {
		t.Fatal(err)
	}
	fake := &alertsFakeReview{st: alertsReviewState{MW: []alertsMWCycle{{ItemID: "mw:Karnataka:2026-11-01", State: "Karnataka", Label: "MW/VDA revision",
		Expected: "2026-11-01", Status: "upcoming", Source: "synthetic test calendar"}}}}
	fake.install(t)
	author := e.client().alertsLogin("author.demo@records.example", DemoPassword)
	padmin := e.client().alertsLogin("platform_admin.demo@records.example", DemoPassword)
	tenant := e.client().mustRegister("mw-client@example.com")
	alertsMkLocation(t, tenant, "Bengaluru office") // Karnataka
	other := e.client().mustRegister("mw-other@example.com")
	if r := other.do("POST", "/locations", map[string]any{"name": "Delhi office", "state": "Delhi", "city": "New Delhi", "establishment_types": []string{"shop"}}); r.Status != 201 {
		t.Fatalf("location: %d %s", r.Status, r.Body)
	}
	if r := tenant.do("GET", "/alerts/internal", nil); r.Status != 403 {
		t.Fatalf("tenants cannot see internal alerts: %d", r.Status)
	}
	ov := author.do("GET", "/alerts/internal", nil)
	if ov.Status != 200 {
		t.Fatalf("overview: %d %s", ov.Status, ov.Body)
	}
	authorID := author.do("GET", "/me", nil).json(t)["user"].(map[string]any)["id"].(string)
	set := ov.json(t)["settings"].(map[string]any)
	set["state_assignees"] = map[string]string{"Karnataka": authorID}
	if r := author.do("PUT", "/alerts/internal/settings", set); r.Status != 403 {
		t.Fatalf("only the platform administrator changes internal settings: %d", r.Status)
	}
	if r := padmin.do("PUT", "/alerts/internal/settings", set); r.Status != 200 {
		t.Fatalf("settings: %d %s", r.Status, r.Body)
	}
	run := func() {
		t.Helper()
		// the clock moves by weeks, past the session timeouts: sign in again
		author.alertsLogin("author.demo@records.example", DemoPassword)
		padmin.alertsLogin("platform_admin.demo@records.example", DemoPassword)
		tenant.alertsLogin("mw-client@example.com", "correct horse battery")
		other.alertsLogin("mw-other@example.com", "correct horse battery")
		if r := author.do("POST", "/alerts/internal/run", nil); r.Status != 200 {
			t.Fatalf("run: %d %s", r.Status, r.Body)
		}
	}
	run() // 2 Oct: T-30
	run() // same day again: nothing new
	for _, d := range [][3]int{{2026, 10, 10}, {2026, 10, 18}, {2026, 10, 25}, {2026, 10, 31}, {2026, 11, 1}, {2026, 11, 2}, {2026, 11, 4}} {
		alertsSetDay(e, d[0], d[1], d[2])
		run()
	}
	if got := strings.Join(alertsReminderStages(t, author, "mw_revision"), ","); got != "T-1,T-14,T-30,T-7,due_today,overdue,overdue" {
		t.Fatalf("author's alert sequence: %s", got)
	}
	if esc := strings.Join(alertsReminderStages(t, padmin, "mw_revision"), ","); !strings.Contains(esc, "escalated") {
		t.Fatalf("after 3 days overdue the platform administrator is escalated to: %s", esc)
	}
	task := alertsFindTask(t, author, "Karnataka MW/VDA revision")
	if task == nil || task["owner_id"] != authorID || task["status"] == "done" || len(task["history"].([]any)) < 7 ||
		!strings.Contains(fmt.Sprint(task["summary"]), "/governance/releases") || !strings.Contains(fmt.Sprint(task["summary"]), "/governance/rules") {
		t.Fatalf("revision task: %v", task)
	}
	// V closes the cycle as published with rates effective 1 Nov
	fake.edit(func(st *alertsReviewState) {
		st.MW[0].Status = "current"
		st.Published = append(st.Published, alertsMWPublication{Key: "mw:Karnataka:2026-11-01|c1", State: "Karnataka", Effective: "2026-11-01"})
	})
	alertsSetDay(e, 2026, 11, 5)
	run()
	before := len(alertsReminderStages(t, author, "mw_revision"))
	run()
	if len(alertsReminderStages(t, author, "mw_revision")) != before {
		t.Fatal("no more alerts once the cycle is closed")
	}
	if tk := alertsFindTask(t, author, "Karnataka MW/VDA revision"); tk["status"] != "done" {
		t.Fatalf("the close-out closes the task: %v", tk["status"])
	}
	var notice map[string]any
	for _, x := range tenant.do("GET", "/notifications?kind=reminder", nil).json(t)["items"].([]any) {
		if x.(map[string]any)["title"] == "Revised minimum wages for Karnataka effective 2026-11-01; re-validate 2026-11" {
			if notice != nil {
				t.Fatal("the client is told once")
			}
			notice = x.(map[string]any)
		}
	}
	if notice == nil {
		t.Fatal("the Karnataka client is told about the revised rates")
	}
	if n := len(other.do("GET", "/alerts/mw-notices", nil).json(t)["items"].([]any)); n != 0 {
		t.Fatal("an org without a Karnataka location gets no notice")
	}
	ns := tenant.do("GET", "/alerts/mw-notices", nil).json(t)["items"].([]any)
	if len(ns) != 1 {
		t.Fatalf("client notices: %v", ns)
	}
	nid := ns[0].(map[string]any)["id"].(string)
	if r := tenant.do("POST", "/alerts/mw-notices/"+nid+"/revalidate", nil); r.Status != 422 {
		t.Fatalf("no data for 2026-11 yet: %d %s", r.Status, r.Body)
	}
	if r := other.do("POST", "/alerts/mw-notices/"+nid+"/revalidate", nil); r.Status != 404 {
		t.Fatalf("another org's notice: %d", r.Status)
	}
}

func TestAlertsMWRevalidateOneClick(t *testing.T) {
	e := newAlertsEnv(t, time.Date(2026, 10, 2, 4, 30, 0, 0, time.UTC))
	a := e.client().mustRegister("mw-reval@example.com")
	a.sample()
	var period string
	var dss struct {
		Datasets []map[string]any `json:"datasets"`
	}
	if err := json.Unmarshal(a.do("GET", "/datasets", nil).Body, &dss); err != nil {
		t.Fatal(err)
	}
	for _, d := range dss.Datasets {
		ps := d["periods"].([]any)
		period = ps[len(ps)-1].(string)
	}
	if period == "" {
		t.Skip("sample dataset has no periods")
	}
	if n := e.srv.AlertsMWPublished("synthetic|1", "Karnataka", period+"-01", period); n != 1 {
		t.Fatalf("orgs notified: %d", n)
	}
	if n := e.srv.AlertsMWPublished("synthetic|1", "Karnataka", period+"-01", period); n != 0 {
		t.Fatal("a publication is announced once")
	}
	nid := a.do("GET", "/alerts/mw-notices", nil).json(t)["items"].([]any)[0].(map[string]any)["id"].(string)
	r := a.do("POST", "/alerts/mw-notices/"+nid+"/revalidate", nil)
	if r.Status != 200 || !strings.Contains(fmt.Sprint(r.json(t)["result"]), "checks run") {
		t.Fatalf("revalidate: %d %s", r.Status, r.Body)
	}
}

func TestAlertsQuarterlyFreshnessReview(t *testing.T) {
	e := newAlertsEnv(t, time.Date(2026, 10, 2, 4, 30, 0, 0, time.UTC))
	if err := e.srv.SeedPlatform(); err != nil {
		t.Fatal(err)
	}
	fake := &alertsFakeReview{st: alertsReviewState{Quarterly: []alertsQuarterItem{
		{ID: "q:2026-10-01:pt:Karnataka", Quarter: "2026-10-01", Family: "Professional tax slabs", State: "Karnataka"},
		{ID: "q:2026-10-01:lwf:Delhi", Quarter: "2026-10-01", Family: "Labour welfare fund rates", State: "Delhi"}}}}
	fake.install(t)
	author := e.client().alertsLogin("author.demo@records.example", DemoPassword)
	padmin := e.client().alertsLogin("platform_admin.demo@records.example", DemoPassword)
	qs := author.do("GET", "/alerts/internal", nil).json(t)["quarters"].([]any)
	if len(qs) != 1 {
		t.Fatalf("one checklist per quarter: %v", qs)
	}
	q := qs[0].(map[string]any)
	if q["due_date"] != "2026-10-16" || q["total"].(float64) != 2 || q["closed"].(float64) != 0 {
		t.Fatalf("checklist: %v", q)
	}
	author.do("POST", "/alerts/internal/run", nil) // 2 Oct: 14 days to the close-out date, no lead time matches
	alertsSetDay(e, 2026, 10, 20)                  // 4 days past: overdue and escalated
	author.alertsLogin("author.demo@records.example", DemoPassword)
	padmin.alertsLogin("platform_admin.demo@records.example", DemoPassword)
	author.do("POST", "/alerts/internal/run", nil)
	if got := strings.Join(alertsReminderStages(t, padmin, "freshness_review"), ","); !strings.Contains(got, "escalated") {
		t.Fatalf("an open review past its window escalates: %s", got)
	}
	tk := alertsFindTask(t, author, "Quarterly freshness review")
	if tk == nil || tk["status"] == "done" {
		t.Fatalf("checklist task: %v", tk)
	}
	fake.edit(func(st *alertsReviewState) { st.Quarterly[0].Closed = true })
	if q := author.do("GET", "/alerts/internal", nil).json(t)["quarters"].([]any)[0].(map[string]any); q["closed"].(float64) != 1 {
		t.Fatalf("progress: %v", q)
	}
	fake.edit(func(st *alertsReviewState) { st.Quarterly[1].Closed = true })
	alertsSetDay(e, 2026, 10, 21)
	author.alertsLogin("author.demo@records.example", DemoPassword)
	padmin.alertsLogin("platform_admin.demo@records.example", DemoPassword)
	before := len(alertsReminderStages(t, padmin, "freshness_review"))
	author.do("POST", "/alerts/internal/run", nil)
	if len(alertsReminderStages(t, padmin, "freshness_review")) != before {
		t.Fatal("a closed review is not chased")
	}
	if tk := alertsFindTask(t, author, "Quarterly freshness review"); tk["status"] != "done" {
		t.Fatalf("closing every item closes the task: %v", tk["status"])
	}
	// the next quarter's items make a second checklist
	fake.edit(func(st *alertsReviewState) {
		st.Quarterly = append(st.Quarterly, alertsQuarterItem{ID: "q:2027-01-01:pt:Karnataka", Quarter: "2027-01-01", Family: "Professional tax slabs", State: "Karnataka"})
	})
	if n := len(author.do("GET", "/alerts/internal", nil).json(t)["quarters"].([]any)); n != 2 {
		t.Fatalf("2027-Q1 checklist: %d", n)
	}
}
