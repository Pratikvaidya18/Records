// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

// Reminder rules (phase 2 workstream N). Evaluation is a pure function of
// the calendar items, the org's settings, its members and the clock, so it
// is tested with a fixed clock. Delivery is idempotent: one reminder per
// item, recipient, stage, channel and day (SentReminder keys). Tasks keep
// their own in-app chasers (tasks.go); this layer adds only the email and
// WhatsApp copies of task reminders, so nothing is chased twice in-app.

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"
)

// alertsDefaultSettings is the configuration until an administrator saves one.
func alertsDefaultSettings(orgID string) ReminderSettings {
	kinds := map[string]ReminderKindRule{}
	for k := range alertsReminderKinds {
		kinds[k] = ReminderKindRule{Enabled: true}
	}
	return ReminderSettings{OrgID: orgID, Version: 0, LeadDays: []int{7, 3, 1, 0}, OverdueDaily: true, EscalateAfterDays: 3,
		QuietStart: "21:00", QuietEnd: "08:00", Timezone: "Asia/Kolkata", Channels: map[string]bool{"in_app": true, "email": false, "whatsapp": false},
		Kinds: kinds, RegisterDueDay: 10, PayrollUploadDay: 5, LicenceLeadDays: 30, Priority: alertsDefaultPriority()}
}

// alertsMember is a recipient candidate.
type alertsMember struct {
	User  User
	Role  roleDef
	Prefs ReminderPrefs
}

// alertsDelivery is one reminder to one recipient on one channel.
type alertsDelivery struct {
	Item    CalendarItem
	Kind    string // reminder kind
	Stage   string // T-7 | T-3 | T-1 | due_today | overdue | escalated
	Channel string // in_app | email | whatsapp
	Member  alertsMember
	Key     string
}

// alertsEvaluation is the outcome of one evaluation.
type alertsEvaluation struct {
	Deliveries []alertsDelivery
	Deferred   int // email/WhatsApp held back by quiet hours
}

// alertsStage returns the stage an item is in today ("" = no reminder).
func alertsStage(it CalendarItem, set ReminderSettings) string {
	d := it.DaysUntil
	if d < 0 {
		if set.OverdueDaily || d == -1 {
			return "overdue"
		}
		return ""
	}
	if it.Kind == "task" {
		return "" // due-soon chasers come from Tasks
	}
	leads := append([]int(nil), set.LeadDays...)
	if it.Kind == "licence" && set.LicenceLeadDays > 0 {
		leads = append(leads, set.LicenceLeadDays)
	}
	for _, n := range leads {
		if n == d {
			if d == 0 {
				return "due_today"
			}
			return "T-" + strconv.Itoa(d)
		}
	}
	return ""
}

// alertsQuiet reports whether local time t is inside the quiet hours.
func alertsQuiet(t time.Time, set ReminderSettings) bool {
	parse := func(s string) (int, bool) {
		h, m, ok := strings.Cut(s, ":")
		if !ok {
			return 0, false
		}
		hh, e1 := strconv.Atoi(h)
		mm, e2 := strconv.Atoi(m)
		if e1 != nil || e2 != nil || hh < 0 || hh > 23 || mm < 0 || mm > 59 {
			return 0, false
		}
		return hh*60 + mm, true
	}
	a, ok1 := parse(set.QuietStart)
	b, ok2 := parse(set.QuietEnd)
	if !ok1 || !ok2 || a == b {
		return false
	}
	now := t.Hour()*60 + t.Minute()
	if a < b {
		return now >= a && now < b
	}
	return now >= a || now < b // wraps midnight
}

// alertsRecipients picks the members for an item and stage.
func alertsRecipients(it CalendarItem, kind, stage string, set ReminderSettings, members []alertsMember) []alertsMember {
	rule := set.Kinds[kind]
	inScope := func(m alertsMember) bool {
		if !m.Role.Scoped || len(m.User.LocationIDs) == 0 {
			return true
		}
		if it.LocationID != "" {
			return contains(m.User.LocationIDs, it.LocationID)
		}
		for _, l := range it.LocationIDs {
			if contains(m.User.LocationIDs, l) {
				return true
			}
		}
		return false
	}
	var out []alertsMember
	seen := map[string]bool{}
	add := func(m alertsMember) {
		if !seen[m.User.ID] && !m.Prefs.OptOut[kind] {
			seen[m.User.ID] = true
			out = append(out, m)
		}
	}
	if stage == "escalated" {
		for _, m := range members {
			if (len(set.EscalateRoles) == 0 && m.Role.Admin) || contains(set.EscalateRoles, m.Role.ID) {
				add(m)
			}
		}
		return out
	}
	for _, m := range members {
		if contains(it.Assignees, m.User.ID) {
			add(m)
		}
	}
	if len(it.Assignees) > 0 {
		return out // requests and tasks go to the person who owes the answer
	}
	for _, m := range members {
		if !inScope(m) {
			continue
		}
		if (len(rule.Roles) == 0 && m.Role.Admin) || contains(rule.Roles, m.Role.ID) {
			add(m)
		}
	}
	return out
}

// alertsEvaluate decides today's reminders. sent reports whether a key
// was already delivered (idempotency).
func alertsEvaluate(orgID string, items []CalendarItem, set ReminderSettings, members []alertsMember, local time.Time, sent func(string) bool) alertsEvaluation {
	var ev alertsEvaluation
	day := local.Format("2006-01-02")
	quiet := alertsQuiet(local, set)
	sort.Slice(members, func(i, j int) bool { return members[i].User.ID < members[j].User.ID })
	for _, it := range items {
		if it.Done {
			continue
		}
		kind := alertsReminderKindOf(it.Kind)
		if kind == "" || !set.Kinds[kind].Enabled {
			continue
		}
		stage := alertsStage(it, set)
		if stage == "" {
			continue
		}
		stages := []string{stage}
		if stage == "overdue" && set.EscalateAfterDays > 0 && -it.DaysUntil >= set.EscalateAfterDays {
			stages = append(stages, "escalated")
		}
		for _, st := range stages {
			for _, m := range alertsRecipients(it, kind, st, set, members) {
				for _, ch := range alertsChannelsFor(it, m, set) {
					key := strings.Join([]string{orgID, it.ID, m.User.ID, st, ch, day}, "|")
					if sent(key) {
						continue
					}
					if ch != "in_app" && quiet {
						ev.Deferred++
						continue
					}
					ev.Deliveries = append(ev.Deliveries, alertsDelivery{Item: it, Kind: kind, Stage: st, Channel: ch, Member: m, Key: key})
				}
			}
		}
	}
	return ev
}

// alertsChannelsFor lists the channels a member receives an item on: the
// org must enable a channel and the member must opt in to email and
// WhatsApp (WhatsApp also needs a phone number).
func alertsChannelsFor(it CalendarItem, m alertsMember, set ReminderSettings) []string {
	var out []string
	if set.Channels["in_app"] && it.Kind != "task" {
		out = append(out, "in_app")
	}
	if set.Channels["email"] && m.Prefs.Email && m.User.Email != "" {
		out = append(out, "email")
	}
	if set.Channels["whatsapp"] && m.Prefs.WhatsApp && m.Prefs.Phone != "" {
		out = append(out, "whatsapp")
	}
	return out
}

// alertsInAppText is the notification title and body (no personal data
// beyond what the member already sees in the app).
func alertsInAppText(d alertsDelivery) (string, string) {
	l := alertsLangs["en"]
	status := alertsStatusPhrase(l, d.Item.DaysUntil)
	title := truncate(d.Item.Title, 120) + " — " + status
	if d.Stage == "escalated" {
		title = "Escalated: " + title
	}
	body := alertsKindLabels[d.Item.Kind]
	if d.Item.LocationName != "" {
		body += " · " + d.Item.LocationName
	}
	if p := d.Item.Priority; p != nil {
		body += fmt.Sprintf(" · priority %s (%d)", p.Band, p.Score)
	}
	body += " · due " + d.Item.DueDate
	if d.Stage == "overdue" || d.Stage == "escalated" {
		if x := penaltyExposure(d.Item.PenaltyFamily); x != "" {
			body += ". " + x
		}
	}
	return title, truncate(body, 400)
}

// alertsValidateSettings checks a settings body; errors are user-facing.
func alertsValidateSettings(set *ReminderSettings) []string {
	var errs []string
	if len(set.LeadDays) == 0 || len(set.LeadDays) > 8 {
		errs = append(errs, "lead days: give 1 to 8 values")
	}
	seen := map[int]bool{}
	for _, d := range set.LeadDays {
		if d < 0 || d > 90 || seen[d] {
			errs = append(errs, "lead days must be distinct whole days from 0 (due day) to 90")
			break
		}
		seen[d] = true
	}
	sort.Sort(sort.Reverse(sort.IntSlice(set.LeadDays)))
	if set.EscalateAfterDays < 0 || set.EscalateAfterDays > 60 {
		errs = append(errs, "escalate after must be 0 (never) to 60 days")
	}
	for _, t := range []string{set.QuietStart, set.QuietEnd} {
		if t != "" && !alertsHHMM(t) {
			errs = append(errs, "quiet hours must be HH:MM")
			break
		}
	}
	if _, err := time.LoadLocation(set.Timezone); err != nil && set.Timezone != "Asia/Kolkata" {
		errs = append(errs, "unknown time zone")
	}
	for k := range set.Channels {
		if k != "in_app" && k != "email" && k != "whatsapp" {
			errs = append(errs, "channels are in_app, email and whatsapp")
			break
		}
	}
	for k, r := range set.Kinds {
		if alertsReminderKinds[k] == "" {
			errs = append(errs, "unknown reminder type "+k)
			continue
		}
		for _, role := range r.Roles {
			if _, ok := roleTable[role]; !ok {
				errs = append(errs, fmt.Sprintf("unknown role %q for %s", role, k))
			}
		}
	}
	for _, role := range set.EscalateRoles {
		if _, ok := roleTable[role]; !ok {
			errs = append(errs, fmt.Sprintf("unknown escalation role %q", role))
		}
	}
	if set.RegisterDueDay < 1 || set.RegisterDueDay > 28 || set.PayrollUploadDay < 1 || set.PayrollUploadDay > 28 {
		errs = append(errs, "register and payroll days must be 1 to 28")
	}
	if set.LicenceLeadDays < 0 || set.LicenceLeadDays > 180 {
		errs = append(errs, "licence lead days must be 0 to 180")
	}
	pw := set.Priority
	if pw == (PriorityWeights{}) {
		set.Priority = alertsDefaultPriority()
	} else {
		for _, v := range []float64{pw.Urgency, pw.Exposure, pw.Readiness, pw.Mode} {
			if v < 0 || v > 1 {
				errs = append(errs, "priority weights must be 0 to 1")
				break
			}
		}
		if pw.Urgency+pw.Exposure+pw.Readiness+pw.Mode == 0 {
			errs = append(errs, "at least one priority weight must be above 0")
		}
		if pw.HorizonDays < 1 || pw.HorizonDays > 120 {
			errs = append(errs, "priority horizon must be 1 to 120 days")
		}
	}
	return errs
}

func alertsHHMM(s string) bool {
	if len(s) != 5 || s[2] != ':' {
		return false
	}
	h, e1 := strconv.Atoi(s[:2])
	m, e2 := strconv.Atoi(s[3:])
	return e1 == nil && e2 == nil && h >= 0 && h < 24 && m >= 0 && m < 60
}
