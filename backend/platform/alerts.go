// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

// Compliance alerts and reminders (phase 2 workstream N): routes, the
// reminder run, the calendar feed (.ics) and the background scheduler.
// The calendar is alerts_calendar.go, rules alerts_rules.go, channels
// alerts_notifier.go, templates alerts_templates.go, the penalty reference
// alerts_penalties.go and storage alerts_store.go. Mutating routes are
// recorded by the audit middleware; scheduler runs add a system entry.

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

func (s *Server) registerAlertRoutes() {
	rt := s.router
	rt.addCap("GET", "/alerts/calendar", "alerts.read", s.handleAlertsCalendar)
	rt.addCap("GET", "/alerts/summary", "alerts.read", s.handleAlertsSummary)
	rt.addCap("GET", "/alerts/settings", "alerts.read", s.handleAlertsGetSettings)
	rt.addCap("PUT", "/alerts/settings", "alerts.configure", s.handleAlertsPutSettings)
	rt.addCap("GET", "/alerts/preferences", "alerts.read", s.handleAlertsGetPrefs)
	rt.addCap("PUT", "/alerts/preferences", "alerts.read", s.handleAlertsPutPrefs)
	rt.addCap("GET", "/alerts/reminders", "alerts.read", s.handleAlertsMine)
	rt.addCap("GET", "/alerts/outbox", "alerts.outbox", s.handleAlertsOutbox)
	rt.addCap("GET", "/alerts/runs", "alerts.outbox", s.handleAlertsRuns)
	rt.addCap("POST", "/reminders/run", "alerts.run", s.handleRemindersRun)
	rt.addCap("GET", "/alerts/templates", "alerts.configure", s.handleListLetters)
	rt.addCap("PUT", "/alerts/templates/{id}", "alerts.configure", s.handlePutLetter)
	rt.addCap("GET", "/alerts/feed", "alerts.read", s.handleAlertsFeedStatus)
	rt.addCap("POST", "/alerts/feed", "alerts.read", s.handleAlertsFeedCreate)
	rt.addCap("DELETE", "/alerts/feed", "alerts.read", s.handleAlertsFeedRevoke)
	rt.addCap("GET", "/alerts/penalties", "workspace.read", s.handlePenalties)
	// The feed is read by calendar applications that cannot sign in; the
	// revocable token in the URL is the credential (only its hash is kept).
	rt.add("GET", "/alerts/calendar.ics", false, s.handleAlertsICS)
	s.startAlertsScheduler(os.Getenv("RECORDS_REMINDER_INTERVAL"))
}

// ---------- settings and preferences ----------

func (s *Server) alertsSettingsFor(orgID string) (ReminderSettings, *apiError) {
	st, err := s.alertsStore(orgID)
	if err != nil {
		return ReminderSettings{}, storageErr(err)
	}
	set := alertsDefaultSettings(orgID)
	st.read(func(a *alertsState) {
		if v, ok := a.Settings[orgID]; ok {
			set = v
		}
	})
	def := alertsDefaultSettings(orgID)
	for k, v := range def.Kinds {
		if _, ok := set.Kinds[k]; !ok {
			if set.Kinds == nil {
				set.Kinds = map[string]ReminderKindRule{}
			}
			set.Kinds[k] = v
		}
	}
	if set.Channels == nil {
		set.Channels = def.Channels
	}
	return set, nil
}

func (s *Server) handleAlertsGetSettings(w http.ResponseWriter, _ *http.Request, _ params, a *authCtx) *apiError {
	set, e := s.alertsSettingsFor(a.Org.ID)
	if e != nil {
		return e
	}
	roles := []map[string]string{}
	for _, id := range roleOrder {
		if d, ok := roleTable[id]; ok && containsAny(d.OrgKinds, a.Org.Kind) {
			roles = append(roles, map[string]string{"id": id, "label": d.Label})
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"settings": set, "kinds": alertsReminderKinds, "roles": roles,
		"channels": s.alertsChannelStatus(), "can_configure": a.can("alerts.configure"),
		"note": "Email uses the letters under Alerts. WhatsApp stays off until a business account is connected."})
	return nil
}

func containsAny(list []string, v string) bool { return contains(list, v) }

func (s *Server) handleAlertsPutSettings(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	var in ReminderSettings
	if e := decodeJSON(r, &in); e != nil {
		return e
	}
	in.Timezone = strings.TrimSpace(in.Timezone)
	if in.Timezone == "" {
		in.Timezone = "Asia/Kolkata"
	}
	if errs := alertsValidateSettings(&in); len(errs) > 0 {
		return &apiError{Status: http.StatusUnprocessableEntity, Code: "validation_failed", Msg: strings.Join(errs, "; "), Extra: map[string]any{"errors": errs}}
	}
	st, err := s.alertsStore(a.Org.ID)
	if err != nil {
		return repoErr(err)
	}
	var out ReminderSettings
	err = st.mutate(func(x *alertsState) error {
		prev := x.Settings[a.Org.ID]
		in.OrgID, in.Version, in.UpdatedBy, in.UpdatedAt = a.Org.ID, prev.Version+1, a.User.ID, s.now()
		x.Settings[a.Org.ID] = in
		out = in
		return nil
	})
	if err != nil {
		return repoErr(err)
	}
	writeJSON(w, http.StatusOK, map[string]any{"settings": out})
	return nil
}

var alertsPhoneRe = regexp.MustCompile(`^\+[1-9][0-9]{7,14}$`)

func (s *Server) alertsPrefs(orgID, userID string) ReminderPrefs {
	p := ReminderPrefs{OrgID: orgID, UserID: userID, Language: "en", OptOut: map[string]bool{}}
	if st, err := s.alertsStore(orgID); err == nil {
		st.read(func(x *alertsState) {
			if v, ok := x.Prefs[alertsPrefKey(orgID, userID)]; ok {
				p = v
			}
		})
	}
	if p.OptOut == nil {
		p.OptOut = map[string]bool{}
	}
	return p
}

func alertsPrefsView(p ReminderPrefs, email string) map[string]any {
	phone := ""
	if p.Phone != "" {
		phone = alertsMaskPhone(p.Phone)
	}
	return map[string]any{"email": p.Email, "whatsapp": p.WhatsApp, "phone_masked": phone, "has_phone": p.Phone != "", "language": p.Language,
		"opt_out": p.OptOut, "email_masked": alertsMaskEmail(email), "updated_at": p.UpdatedAt}
}

func (s *Server) handleAlertsGetPrefs(w http.ResponseWriter, _ *http.Request, _ params, a *authCtx) *apiError {
	writeJSON(w, http.StatusOK, map[string]any{"preferences": alertsPrefsView(s.alertsPrefs(a.Org.ID, a.User.ID), a.User.Email), "kinds": alertsReminderKinds})
	return nil
}

func (s *Server) handleAlertsPutPrefs(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	var in struct {
		Email    bool            `json:"email"`
		WhatsApp bool            `json:"whatsapp"`
		Phone    *string         `json:"phone"` // nil keeps the stored number; "" removes it
		Language string          `json:"language"`
		OptOut   map[string]bool `json:"opt_out"`
	}
	if e := decodeJSON(r, &in); e != nil {
		return e
	}
	p := s.alertsPrefs(a.Org.ID, a.User.ID)
	if in.Phone != nil {
		ph := strings.ReplaceAll(strings.TrimSpace(*in.Phone), " ", "")
		if ph != "" && !alertsPhoneRe.MatchString(ph) {
			return errf(http.StatusUnprocessableEntity, "validation_failed", "phone must be in international format, e.g. +919800000000")
		}
		p.Phone = ph
	}
	if in.WhatsApp && p.Phone == "" {
		return errf(http.StatusUnprocessableEntity, "validation_failed", "add a mobile number to receive WhatsApp reminders")
	}
	if in.Language == "" {
		in.Language = "en"
	}
	if in.Language != "en" && in.Language != "hi" {
		return errf(http.StatusUnprocessableEntity, "validation_failed", "language is en or hi")
	}
	for k := range in.OptOut {
		if alertsReminderKinds[k] == "" {
			return errf(http.StatusUnprocessableEntity, "validation_failed", "unknown reminder type %s", k)
		}
	}
	p.Email, p.WhatsApp, p.Language, p.UpdatedAt = in.Email, in.WhatsApp, in.Language, s.now()
	p.OptOut = map[string]bool{}
	for k, v := range in.OptOut {
		if v {
			p.OptOut[k] = true
		}
	}
	st, err := s.alertsStore(a.Org.ID)
	if err != nil {
		return repoErr(err)
	}
	if err := st.mutate(func(x *alertsState) error { x.Prefs[alertsPrefKey(a.Org.ID, a.User.ID)] = p; return nil }); err != nil {
		return repoErr(err)
	}
	writeJSON(w, http.StatusOK, map[string]any{"preferences": alertsPrefsView(p, a.User.Email)})
	return nil
}

// ---------- the run ----------

func (s *Server) alertsMembers(orgID string) []alertsMember {
	us, err := s.repo.ListUsers(orgID)
	if err != nil {
		return nil
	}
	org, _ := s.repo.Org(orgID)
	var out []alertsMember
	for _, u := range us {
		d, ok := effectiveRole(u, org.Kind)
		if !ok {
			continue
		}
		out = append(out, alertsMember{User: u, Role: d, Prefs: s.alertsPrefs(orgID, u.ID)})
	}
	return out
}

// alertsRunWindow is the calendar window one run evaluates: three months
// back (overdue items) to the furthest lead time ahead.
func alertsRunWindow(local time.Time, set ReminderSettings) (string, string) {
	lead := set.LicenceLeadDays
	for _, d := range set.LeadDays {
		if d > lead {
			lead = d
		}
	}
	return alertsMonthAdd(local.Format("2006-01"), -3), local.AddDate(0, 0, lead).Format("2006-01")
}

// runReminders evaluates the org's rules now and delivers what is due.
func (s *Server) runReminders(orgID, by string) (ReminderRun, error) {
	st, err := s.alertsStore(orgID)
	if err != nil {
		return ReminderRun{}, err
	}
	set, e := s.alertsSettingsFor(orgID)
	if e != nil {
		return ReminderRun{}, e
	}
	local, today := alertsToday(s.now(), set)
	from, to := alertsRunWindow(local, set)
	items, _ := s.buildCalendar(alertsCalendarInput{OrgID: orgID, From: from, To: to, Today: today, Settings: set})
	members := s.alertsMembers(orgID)
	var ev alertsEvaluation
	st.read(func(x *alertsState) {
		ev = alertsEvaluate(orgID, items, set, members, local, func(k string) bool { _, ok := x.Sent[k]; return ok })
	})
	now := s.now()
	run := ReminderRun{ID: newID("rmr_"), OrgID: orgID, By: by, At: now, Counts: map[string]int{}, Deferred: ev.Deferred}
	base := alertsBaseURL()
	var fresh []alertsDelivery
	var outbox []OutboxMessage
	err = st.mutate(func(x *alertsState) error {
		for _, d := range ev.Deliveries {
			if _, dup := x.Sent[d.Key]; dup {
				continue
			}
			x.Sent[d.Key] = SentReminder{Key: d.Key, OrgID: orgID, ItemID: d.Item.ID, UserID: d.Member.User.ID, Kind: d.Kind, Stage: d.Stage,
				Channel: d.Channel, Day: today, Title: truncate(d.Item.Title, 160), At: now}
			fresh = append(fresh, d)
			run.Counts[d.Channel]++
			run.Counts[d.Stage]++
			if d.Channel == "in_app" {
				continue
			}
			m := alertsRender(alertsRenderInput{Channel: d.Channel, Item: d.Item, Stage: d.Stage, Lang: d.Member.Prefs.Language, ToName: d.Member.User.Name, BaseURL: base})
			if d.Channel == "email" {
				first := "there"
				if parts := strings.Fields(d.Member.User.Name); len(parts) > 0 {
					first = parts[0]
				}
				lead := ""
				if alertsStageClass(d.Stage) == "escalated" {
					lead = "Escalated to you as an administrator: "
				}
				if sub, body, ok := s.applyLetterOverride(orgID, m.Template, map[string]string{
					"name": first, "title": truncate(d.Item.Title, 140), "location": d.Item.LocationName,
					"due": d.Item.DueDate, "status": alertsStatusPhrase(alertsLangs["en"], d.Item.DaysUntil),
					"note": d.Item.Note, "link": base + d.Item.Link, "settings": base + "/records/workspace/alerts/letters", "lead": lead,
				}); ok {
					m.Subject, m.Body = sub, body
				}
			}
			m.ID, m.OrgID, m.ToUserID, m.ToName, m.CreatedAt = newID("obx_"), orgID, d.Member.User.ID, d.Member.User.Name, now
			m.Status, m.StatusLabel = outboxNotSent, outboxNotSentLabel
			if d.Channel == "email" {
				m.ToMasked = alertsMaskEmail(d.Member.User.Email)
			} else {
				m.ToMasked = alertsMaskPhone(d.Member.Prefs.Phone)
			}
			x.Outbox[m.ID] = m
			outbox = append(outbox, m)
		}
		x.Runs = append(x.Runs, run)
		alertsPrune(x, orgID, now)
		return nil
	})
	if err != nil {
		return run, err
	}
	for _, d := range fresh {
		if d.Channel == "in_app" {
			title, body := alertsInAppText(d)
			s.alertsNotify(orgID, title, body, d.Item.Link, d.Member.User.ID)
		}
	}
	s.alertsDispatch(orgID, outbox, members)
	return run, nil
}

// alertsNotify adds an in-app notification addressed to one member
// (notifications centre, admin_notify.go).
func (s *Server) alertsNotify(orgID, title, body, link, userID string) {
	if !strings.HasPrefix(link, "/records/") {
		link = ""
	}
	n := Notification{ID: newID("ntf_"), OrgID: orgID, Kind: "reminder", Title: truncate(title, 160), Body: truncate(body, 400), Link: link,
		CreatedAt: s.now(), UserIDs: []string{userID}}
	_ = s.repo.AdminMutate(func(st *adminState) error {
		l := append(st.Notifications[orgID], n)
		if len(l) > notifyMaxPerOrg {
			l = l[len(l)-notifyMaxPerOrg:]
		}
		st.Notifications[orgID] = l
		return nil
	})
}

// alertsDispatch hands outbox messages to configured adapters. With no
// configured adapter (the case in every environment of this build) the
// messages stay "not sent — channel not configured".
func (s *Server) alertsDispatch(orgID string, msgs []OutboxMessage, members []alertsMember) {
	ns := s.alertsNotifiers()
	addr := map[string]alertsMember{}
	for _, m := range members {
		addr[m.User.ID] = m
	}
	st, err := s.alertsStore(orgID)
	if err != nil {
		return
	}
	for _, m := range msgs {
		n := ns[m.Channel]
		if n == nil || !n.Configured() {
			continue
		}
		to := addr[m.ToUserID].User.Email
		if m.Channel == "whatsapp" {
			to = addr[m.ToUserID].Prefs.Phone
		}
		id, err := n.Send(context.Background(), m, to)
		status, label, msg := "sent", "sent", ""
		if err != nil {
			status, label, msg = "failed", "failed", truncate(err.Error(), 200)
		}
		_ = st.mutate(func(x *alertsState) error {
			v := x.Outbox[m.ID]
			v.Status, v.StatusLabel, v.ProviderID, v.Error = status, label, id, msg
			x.Outbox[m.ID] = v
			return nil
		})
	}
}

func (s *Server) handleRemindersRun(w http.ResponseWriter, _ *http.Request, _ params, a *authCtx) *apiError {
	run, err := s.runReminders(a.Org.ID, a.User.ID)
	if err != nil {
		if ae, ok := err.(*apiError); ok {
			return ae
		}
		return repoErr(err)
	}
	writeJSON(w, http.StatusOK, map[string]any{"run": run,
		"note": "In-app reminders were delivered. Email and WhatsApp messages are in the Outbox, not sent: no channel is configured."})
	return nil
}

// ---------- views ----------

// GET /alerts/summary — the "Due and overdue" widget and chat answers.
func (s *Server) handleAlertsSummary(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	set, e := s.alertsSettingsFor(a.Org.ID)
	if e != nil {
		return e
	}
	local, today := alertsToday(s.now(), set)
	days := 7
	if v, err := strconv.Atoi(r.URL.Query().Get("days")); err == nil && v >= 1 && v <= 31 {
		days = v
	}
	until := local.AddDate(0, 0, days).Format("2006-01-02")
	items, notes := s.buildCalendar(alertsCalendarInput{OrgID: a.Org.ID, From: alertsMonthAdd(local.Format("2006-01"), -3), To: local.AddDate(0, 0, days).Format("2006-01"), Today: today, Settings: set})
	due, over := []CalendarItem{}, []CalendarItem{}
	byKind := map[string]int{}
	for _, it := range items {
		if it.Done || !alertsVisible(a, it, r.URL.Query().Get("entity_id"), r.URL.Query().Get("location_id"), "") {
			continue
		}
		switch {
		case it.Status == "overdue":
			over = append(over, it)
			byKind[it.Kind]++
		case it.DueDate <= until:
			due = append(due, it)
		}
	}
	sort.SliceStable(over, func(i, j int) bool { return over[i].DueDate > over[j].DueDate })
	writeJSON(w, http.StatusOK, map[string]any{"today": today, "until": until, "days": days, "due": due, "overdue": over,
		"counts": map[string]int{"due": len(due), "overdue": len(over)}, "overdue_by_kind": byKind, "notes": notes,
		"verify": "Possible exposure lines are reference material — " + penaltyVerify + "."})
	return nil
}

// GET /alerts/reminders — reminders the caller received (any channel).
func (s *Server) handleAlertsMine(w http.ResponseWriter, _ *http.Request, _ params, a *authCtx) *apiError {
	st, err := s.alertsStore(a.Org.ID)
	if err != nil {
		return repoErr(err)
	}
	out := []SentReminder{}
	st.read(func(x *alertsState) {
		for _, v := range x.Sent {
			if v.OrgID == a.Org.ID && v.UserID == a.User.ID {
				out = append(out, v)
			}
		}
	})
	sort.Slice(out, func(i, j int) bool { return out[i].At.After(out[j].At) })
	if len(out) > 200 {
		out = out[:200]
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": out})
	return nil
}

// GET /alerts/outbox?channel=&status=&limit=&offset=
func (s *Server) handleAlertsOutbox(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	q := r.URL.Query()
	ch, status := q.Get("channel"), q.Get("status")
	if ch != "" && ch != "email" && ch != "whatsapp" {
		return errf(http.StatusBadRequest, "invalid_channel", "channel is email or whatsapp")
	}
	limit, _ := strconv.Atoi(q.Get("limit"))
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	offset, _ := strconv.Atoi(q.Get("offset"))
	if offset < 0 {
		offset = 0
	}
	st, err := s.alertsStore(a.Org.ID)
	if err != nil {
		return repoErr(err)
	}
	var all []OutboxMessage
	counts := map[string]int{}
	st.read(func(x *alertsState) {
		for _, m := range x.Outbox {
			if m.OrgID != a.Org.ID {
				continue
			}
			counts[m.Channel]++
			if (ch == "" || m.Channel == ch) && (status == "" || m.Status == status) {
				all = append(all, m)
			}
		}
	})
	sort.Slice(all, func(i, j int) bool {
		if !all[i].CreatedAt.Equal(all[j].CreatedAt) {
			return all[i].CreatedAt.After(all[j].CreatedAt)
		}
		return all[i].ID < all[j].ID
	})
	total := len(all)
	if offset > total {
		offset = total
	}
	end := min(offset+limit, total)
	page := all[offset:end]
	if page == nil {
		page = []OutboxMessage{}
	}
	next := 0
	if end < total {
		next = end
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": page, "total": total, "next_offset": next, "counts": counts, "channels": s.alertsChannelStatus(),
		"note": "Outbox mode: nothing here has been sent. Messages are kept so you can see exactly what would go out once a provider is approved."})
	return nil
}

func (s *Server) handleAlertsRuns(w http.ResponseWriter, _ *http.Request, _ params, a *authCtx) *apiError {
	st, err := s.alertsStore(a.Org.ID)
	if err != nil {
		return repoErr(err)
	}
	out := []ReminderRun{}
	st.read(func(x *alertsState) {
		for i := len(x.Runs) - 1; i >= 0; i-- {
			if x.Runs[i].OrgID == a.Org.ID {
				out = append(out, x.Runs[i])
			}
		}
	})
	writeJSON(w, http.StatusOK, map[string]any{"items": out, "scheduler": s.alertsSchedulerStatus()})
	return nil
}

// ---------- calendar feed (.ics) ----------

func (s *Server) alertsFeedToken(orgID, userID string) (ICSToken, bool) {
	var t ICSToken
	ok := false
	if st, err := s.alertsStore(orgID); err == nil {
		st.read(func(x *alertsState) {
			for _, v := range x.Tokens {
				if v.OrgID == orgID && v.UserID == userID {
					t, ok = v, true
				}
			}
		})
	}
	return t, ok
}

func (s *Server) handleAlertsFeedStatus(w http.ResponseWriter, _ *http.Request, _ params, a *authCtx) *apiError {
	t, ok := s.alertsFeedToken(a.Org.ID, a.User.ID)
	out := map[string]any{"active": ok}
	if ok {
		out["hint"], out["created_at"], out["last_used"] = t.Hint, t.CreatedAt, t.LastUsed
	}
	writeJSON(w, http.StatusOK, out)
	return nil
}

// POST /alerts/feed creates (or replaces) the caller's feed token; the URL
// is shown once.
func (s *Server) handleAlertsFeedCreate(w http.ResponseWriter, _ *http.Request, _ params, a *authCtx) *apiError {
	tok := randomToken(24)
	st, err := s.alertsStore(a.Org.ID)
	if err != nil {
		return repoErr(err)
	}
	t := ICSToken{Hash: sha256Hex([]byte(tok)), OrgID: a.Org.ID, UserID: a.User.ID, Hint: tok[len(tok)-4:], CreatedAt: s.now()}
	err = st.mutate(func(x *alertsState) error {
		for k, v := range x.Tokens {
			if v.OrgID == a.Org.ID && v.UserID == a.User.ID {
				delete(x.Tokens, k)
			}
		}
		x.Tokens[t.Hash] = t
		return nil
	})
	if err != nil {
		return repoErr(err)
	}
	writeJSON(w, http.StatusCreated, map[string]any{"url": alertsBaseURL() + apiPrefix + "/alerts/calendar.ics?token=" + tok, "path": apiPrefix + "/alerts/calendar.ics?token=" + tok,
		"hint": t.Hint, "note": "Copy this link now; it is shown once. Anyone with the link can read your calendar titles and dates until you revoke it."})
	return nil
}

func (s *Server) handleAlertsFeedRevoke(w http.ResponseWriter, _ *http.Request, _ params, a *authCtx) *apiError {
	st, err := s.alertsStore(a.Org.ID)
	if err != nil {
		return repoErr(err)
	}
	n := 0
	err = st.mutate(func(x *alertsState) error {
		for k, v := range x.Tokens {
			if v.OrgID == a.Org.ID && v.UserID == a.User.ID {
				delete(x.Tokens, k)
				n++
			}
		}
		return nil
	})
	if err != nil {
		return repoErr(err)
	}
	writeJSON(w, http.StatusOK, map[string]any{"revoked": n})
	return nil
}

// GET /alerts/calendar.ics?token=
func (s *Server) handleAlertsICS(w http.ResponseWriter, r *http.Request, _ params, _ *authCtx) *apiError {
	tok := r.URL.Query().Get("token")
	if len(tok) < 20 || len(tok) > 64 {
		return errNotFoundAPI
	}
	h := sha256Hex([]byte(tok))
	st, err := s.alertsStore(s.alertsTokenOrg(h)) // the token names its tenant
	if err != nil {
		return repoErr(err)
	}
	var t ICSToken
	ok := false
	st.read(func(x *alertsState) { t, ok = x.Tokens[h] })
	if !ok {
		return errNotFoundAPI
	}
	u, err := s.repo.UserByID(t.UserID)
	if err != nil || u.OrgID != t.OrgID {
		return errNotFoundAPI
	}
	org, err := s.repo.Org(t.OrgID)
	if err != nil {
		return errNotFoundAPI
	}
	role, rok := effectiveRole(u, org.Kind)
	if !rok || !contains(role.Caps, "alerts.read") {
		return errNotFoundAPI
	}
	set, e := s.alertsSettingsFor(t.OrgID)
	if e != nil {
		return e
	}
	local, today := alertsToday(s.now(), set)
	from := alertsMonthAdd(local.Format("2006-01"), -1)
	items, _ := s.buildCalendar(alertsCalendarInput{OrgID: t.OrgID, From: from, To: alertsMonthAdd(from, 12), Today: today, Settings: set})
	scope := &authCtx{User: u, Role: role}
	if role.Scoped {
		scope.LocationIDs = u.LocationIDs
	}
	var vis []CalendarItem
	for _, it := range items {
		if alertsVisible(scope, it, "", "", "") {
			vis = append(vis, it)
		}
	}
	now := s.now()
	_ = st.mutate(func(x *alertsState) error {
		if v, ok := x.Tokens[h]; ok {
			v.LastUsed = &now
			x.Tokens[h] = v
		}
		return nil
	})
	w.Header().Set("Content-Type", "text/calendar; charset=utf-8")
	w.Header().Set("Content-Disposition", `inline; filename="records-compliance.ics"`)
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte(alertsICS(vis, now, alertsBaseURL())))
	return nil
}

// alertsICS renders all-day events (RFC 5545). Titles of requests and
// tasks are replaced by neutral labels: a feed URL can travel further than
// the app.
func alertsICS(items []CalendarItem, now time.Time, base string) string {
	var b strings.Builder
	line := func(s string) { b.WriteString(alertsICSFold(s) + "\r\n") }
	line("BEGIN:VCALENDAR")
	line("VERSION:2.0")
	line("PRODID:-//ComplyMgmt.ai//Records compliance calendar//EN")
	line("CALSCALE:GREGORIAN")
	line("METHOD:PUBLISH")
	line("X-WR-CALNAME:Records compliance calendar")
	stamp := now.UTC().Format("20060102T150405Z")
	for _, it := range items {
		d, err := time.Parse("2006-01-02", it.DueDate)
		if err != nil {
			continue
		}
		title := it.Title
		if it.Kind == "missing_data" || it.Kind == "task" {
			title = alertsSafeLabel(it)
		}
		if it.Done {
			title = "Done: " + title
		} else if it.Status == "overdue" {
			title = "Overdue: " + title
		}
		desc := alertsKindLabels[it.Kind]
		if it.LocationName != "" {
			desc += " · " + it.LocationName
		}
		if it.Exposure != "" {
			desc += "\n" + it.Exposure
		}
		desc += "\n" + base + it.Link
		line("BEGIN:VEVENT")
		line("UID:" + alertsICSEscape(strings.ReplaceAll(it.ID, ":", "-")) + "@records")
		line("DTSTAMP:" + stamp)
		line("DTSTART;VALUE=DATE:" + d.Format("20060102"))
		line("DTEND;VALUE=DATE:" + d.AddDate(0, 0, 1).Format("20060102"))
		line("SUMMARY:" + alertsICSEscape(title))
		line("DESCRIPTION:" + alertsICSEscape(desc))
		line("CATEGORIES:" + alertsICSEscape(alertsKindLabels[it.Kind]))
		if it.Done {
			line("STATUS:CANCELLED")
		} else {
			line("STATUS:CONFIRMED")
		}
		line("TRANSP:TRANSPARENT")
		line("END:VEVENT")
	}
	line("END:VCALENDAR")
	return b.String()
}

func alertsICSEscape(s string) string {
	r := strings.NewReplacer(`\`, `\\`, ";", `\;`, ",", `\,`, "\r\n", `\n`, "\n", `\n`, "\r", "")
	return r.Replace(s)
}

// alertsICSFold folds a content line at 75 octets without splitting a
// UTF-8 sequence.
func alertsICSFold(s string) string {
	if len(s) <= 75 {
		return s
	}
	var b strings.Builder
	n := 0
	for _, r := range s {
		l := len(string(r))
		if n+l > 75 {
			b.WriteString("\r\n ")
			n = 1
		}
		b.WriteRune(r)
		n += l
	}
	return b.String()
}

// ---------- scheduler ----------

// startAlertsScheduler starts the background ticker when interval parses
// as a duration of at least one minute (RECORDS_REMINDER_INTERVAL, e.g.
// "15m"). It is off when unset, which is the case in tests.
func (s *Server) startAlertsScheduler(interval string) {
	d, err := time.ParseDuration(strings.TrimSpace(interval))
	if err != nil || d < time.Minute {
		return
	}
	h := &s.alerts
	h.quit = make(chan struct{})
	h.wg.Add(1)
	go func() {
		defer h.wg.Done()
		t := time.NewTicker(d)
		defer t.Stop()
		for {
			select {
			case <-h.quit:
				return
			case <-t.C:
				s.alertsSweepAll()
			}
		}
	}()
}

func (s *Server) alertsSchedulerStatus() map[string]any {
	on := s.alerts.quit != nil
	return map[string]any{"enabled": on, "interval": os.Getenv("RECORDS_REMINDER_INTERVAL"),
		"note": "The scheduler runs when RECORDS_REMINDER_INTERVAL is set (for example 15m); runs are idempotent per item, recipient, stage, channel and day."}
}

// alertsSweepAll runs every tenant org's rules once.
func (s *Server) alertsSweepAll() {
	orgs, err := s.repo.ListOrgs()
	if err != nil {
		return
	}
	for _, o := range orgs {
		if o.Kind == "platform" || o.Kind == "karma" {
			continue
		}
		run, err := s.runReminders(o.ID, "scheduler")
		if err != nil {
			continue
		}
		total := run.Counts["in_app"] + run.Counts["email"] + run.Counts["whatsapp"]
		if total > 0 || run.Deferred > 0 {
			s.auditSystem(o.ID, "reminders.run", run.ID, fmt.Sprintf("in-app %d, email outbox %d, WhatsApp outbox %d, deferred by quiet hours %d",
				run.Counts["in_app"], run.Counts["email"], run.Counts["whatsapp"], run.Deferred))
		}
	}
}

func (s *Server) stopAlerts() {
	h := &s.alerts
	h.stopOnce.Do(func() {
		if h.quit != nil {
			close(h.quit)
			h.wg.Wait()
		}
	})
}
