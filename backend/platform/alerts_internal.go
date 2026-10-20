// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

// Internal alerts (phase 2 workstream N) for the platform and Karma teams,
// on top of workstream V's parameter review workflow (freshness_reviews.go),
// which owns the minimum-wage revision calendar, the quarterly review items
// and their close-outs. This file adds only the reminders around them:
//
//  1. Minimum-wage revision watch: for each state's open revision cycle,
//     lead-time alerts before the expected date ("Karnataka MW/VDA revision
//     expected 2027-04-01 — watch for the notification"), an alert on the
//     day, daily overdue chasers and escalation after N days, until V's
//     workflow closes the cycle (published or no revision notified). The
//     first alert opens a task (workstream H's tasks) for the state's rate
//     owner, linking to the rate-entry and release screens; later alerts
//     are added to its history, and the close-out closes it.
//  2. When V records a published revision, every tenant organisation with a
//     location in the state gets an in-app notice "Revised minimum wages for
//     <state> effective <date>; re-validate <period>" with a one-click
//     re-validation (POST /alerts/mw-notices/{id}/revalidate).
//  3. The quarterly freshness review: one checklist per quarter (V's items),
//     with progress, chasers and escalation while it is open after the
//     quarter's first N days.
//
// In-app is live; email and WhatsApp go to the outbox. Recipients, lead
// times, escalation, per-state assignees and N are settings
// (InternalAlertSettings; schema at /alerts/internal/settings/schema).

import (
	"fmt"
	"net/http"
	"sort"
	"strings"
	"time"

	"interim-registers/workforce"
)

// InternalAlertSettings is the platform-wide configuration.
type InternalAlertSettings struct {
	Version           int               `json:"version"`
	Recipients        []string          `json:"recipients"`     // role ids
	EscalateRoles     []string          `json:"escalate_roles"` // role ids
	LeadDays          []int             `json:"lead_days"`
	EscalateAfterDays int               `json:"escalate_after_days"`
	StateAssignees    map[string]string `json:"state_assignees"` // state → user id owning its rates
	FreshnessOwner    string            `json:"freshness_owner"` // user id; empty: first compliance author
	FreshnessDays     int               `json:"freshness_close_days"`
	Channels          map[string]bool   `json:"channels"`
	UpdatedBy         string            `json:"updated_by,omitempty"`
	UpdatedAt         time.Time         `json:"updated_at"`
}

func alertsDefaultInternal() InternalAlertSettings {
	return InternalAlertSettings{Recipients: []string{"compliance_author", "karma_manager", "karma_operator", "platform_admin"},
		EscalateRoles: []string{"karma_manager", "platform_admin"}, LeadDays: []int{30, 14, 7, 1, 0}, EscalateAfterDays: 3,
		StateAssignees: map[string]string{}, FreshnessDays: 15, Channels: map[string]bool{"in_app": true, "email": false, "whatsapp": false}}
}

// alertsMWCycle is one open minimum-wage revision cycle (V's calendar).
type alertsMWCycle struct {
	ItemID   string `json:"item_id"`
	State    string `json:"state"`
	Label    string `json:"label"`
	Expected string `json:"expected"`
	Status   string `json:"status"` // upcoming | due | overdue | current
	Source   string `json:"source"`
}

// alertsQuarterItem is one quarterly review item (V's checklist line).
type alertsQuarterItem struct {
	ID      string `json:"id"`
	Quarter string `json:"quarter"` // quarter start YYYY-MM-DD
	Family  string `json:"family"`
	State   string `json:"state"`
	Closed  bool   `json:"closed"`
}

// alertsMWPublication is a published revision recorded by V.
type alertsMWPublication struct {
	Key       string // unique per close-out
	State     string
	Effective string // YYYY-MM-DD
}

// alertsReviewState is what the internal alerts read from V.
type alertsReviewState struct {
	MW        []alertsMWCycle
	Quarterly []alertsQuarterItem
	Published []alertsMWPublication
	Link      string // V's review screen
}

// alertsReviewSource reads V's review workflow (alerts_bridges.go); tests
// replace it.
var alertsReviewSource func(s *Server) alertsReviewState

// MWNotice is the client-side notice of a published revision.
type MWNotice struct {
	ID            string     `json:"id"`
	OrgID         string     `json:"org_id"`
	PublicationID string     `json:"publication"`
	State         string     `json:"state"`
	Effective     string     `json:"effective_date"`
	Period        string     `json:"period"`
	LocationIDs   []string   `json:"location_ids"`
	CreatedAt     time.Time  `json:"created_at"`
	RevalidatedAt *time.Time `json:"revalidated_at,omitempty"`
	Result        string     `json:"result,omitempty"`
}

// alertsTaskRef links an internal alert subject to its task.
type alertsTaskRef struct {
	TaskID string `json:"task_id"`
	OrgID  string `json:"org_id"`
	Closed bool   `json:"closed"`
}

const (
	alertsMWRatesLink   = "/records/workspace/governance/rules"
	alertsMWReleaseLink = "/records/workspace/governance/releases"
	alertsInternalLink  = "/records/workspace/alerts/internal"
)

func (s *Server) alertsReview() alertsReviewState {
	if alertsReviewSource == nil {
		return alertsReviewState{}
	}
	return alertsReviewSource(s)
}

// alertsInternalMember is a recipient across platform and Karma orgs.
type alertsInternalMember struct {
	alertsMember
	OrgID string
}

func (s *Server) alertsInternalMembers() []alertsInternalMember {
	var out []alertsInternalMember
	orgs, _ := s.repo.ListOrgs()
	for _, o := range orgs {
		if o.Kind != "platform" && o.Kind != "karma" {
			continue
		}
		for _, m := range s.alertsMembers(o.ID) {
			out = append(out, alertsInternalMember{alertsMember: m, OrgID: o.ID})
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].User.ID < out[j].User.ID })
	return out
}

func (s *Server) alertsInternalSettings() InternalAlertSettings {
	set := alertsDefaultInternal()
	if st, err := s.alertsStore(); err == nil {
		st.read(func(x *alertsState) {
			if x.Internal != nil {
				set = *x.Internal
			}
		})
	}
	if set.StateAssignees == nil {
		set.StateAssignees = map[string]string{}
	}
	if set.Channels == nil {
		set.Channels = alertsDefaultInternal().Channels
	}
	return set
}

// alertsChecklist is one quarter's review: V's items with progress.
type alertsChecklist struct {
	Quarter string              `json:"quarter"`
	DueDate string              `json:"due_date"`
	Total   int                 `json:"total"`
	Closed  int                 `json:"closed"`
	Items   []alertsQuarterItem `json:"items"`
}

func alertsQuarterChecklists(items []alertsQuarterItem, closeDays int) []alertsChecklist {
	by := map[string]*alertsChecklist{}
	for _, it := range items {
		c := by[it.Quarter]
		if c == nil {
			due := it.Quarter
			if t, err := time.Parse("2006-01-02", it.Quarter); err == nil {
				due = t.AddDate(0, 0, closeDays).Format("2006-01-02")
			}
			c = &alertsChecklist{Quarter: it.Quarter, DueDate: due}
			by[it.Quarter] = c
		}
		c.Items = append(c.Items, it)
		c.Total++
		if it.Closed {
			c.Closed++
		}
	}
	out := []alertsChecklist{}
	for _, c := range by {
		out = append(out, *c)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Quarter > out[j].Quarter })
	return out
}

// alertsInternalItems turns V's state into calendar items for the rules.
func alertsInternalItems(rv alertsReviewState, set InternalAlertSettings, today string) []CalendarItem {
	var items []CalendarItem
	for _, m := range rv.MW {
		if m.Status == "current" || !validDate(m.Expected) {
			continue
		}
		it := CalendarItem{ID: m.ItemID, Kind: "mw_revision", Title: m.State + " " + alertsOr(m.Label, "MW/VDA revision") + " expected " + m.Expected + " — watch for the notification",
			LocationName: m.State, DueDate: m.Expected, Recurrence: "half_yearly", Link: alertsInternalLink, Source: m.Source}
		alertsFinish(&it, today)
		items = append(items, it)
	}
	for _, c := range alertsQuarterChecklists(rv.Quarterly, set.FreshnessDays) {
		it := CalendarItem{ID: "fr:" + c.Quarter, Kind: "freshness_review", Title: fmt.Sprintf("Quarterly freshness review from %s — %d of %d closed", c.Quarter, c.Closed, c.Total),
			DueDate: c.DueDate, Done: c.Closed == c.Total, Recurrence: "quarterly", Link: alertsInternalLink, Source: "Parameter review"}
		alertsFinish(&it, today)
		items = append(items, it)
	}
	return items
}

// runInternalReminders evaluates the MW revision watch and the quarterly
// review for the internal roles, keeps their tasks in step and notifies
// tenants of published revisions.
func (s *Server) runInternalReminders(by string) (ReminderRun, error) {
	now := s.now()
	local, today := alertsToday(now, ReminderSettings{Timezone: "Asia/Kolkata"})
	st, err := s.alertsStore()
	if err != nil {
		return ReminderRun{}, err
	}
	set := s.alertsInternalSettings()
	rv := s.alertsReview()
	s.alertsNoticePublications(rv)
	items := alertsInternalItems(rv, set, today)
	s.alertsCloseFinishedTasks(items)
	rs := ReminderSettings{LeadDays: set.LeadDays, OverdueDaily: true, EscalateAfterDays: set.EscalateAfterDays, EscalateRoles: set.EscalateRoles,
		Timezone: "Asia/Kolkata", Channels: set.Channels, Kinds: map[string]ReminderKindRule{
			"mw_revision": {Enabled: true, Roles: set.Recipients}, "freshness_review": {Enabled: true, Roles: set.Recipients}}}
	members := s.alertsInternalMembers()
	byUser := map[string]alertsInternalMember{}
	plain := make([]alertsMember, 0, len(members))
	for _, m := range members {
		byUser[m.User.ID] = m
		plain = append(plain, m.alertsMember)
	}
	var ev alertsEvaluation
	st.read(func(x *alertsState) {
		ev = alertsEvaluate("internal", items, rs, plain, local, func(k string) bool { _, ok := x.Sent[k]; return ok })
	})
	run := ReminderRun{ID: newID("rmr_"), OrgID: "internal", By: by, At: now, Counts: map[string]int{}, Deferred: ev.Deferred}
	base := alertsBaseURL()
	var fresh []alertsDelivery
	err = st.mutate(func(x *alertsState) error {
		for _, d := range ev.Deliveries {
			if _, dup := x.Sent[d.Key]; dup {
				continue
			}
			m := byUser[d.Member.User.ID]
			x.Sent[d.Key] = SentReminder{Key: d.Key, OrgID: m.OrgID, ItemID: d.Item.ID, UserID: d.Member.User.ID, Kind: d.Kind, Stage: d.Stage, Channel: d.Channel, Day: today, Title: d.Item.Title, At: now}
			fresh = append(fresh, d)
			run.Counts[d.Channel]++
			run.Counts[d.Stage]++
			if d.Channel == "in_app" {
				continue
			}
			msg := alertsRender(alertsRenderInput{Channel: d.Channel, Item: d.Item, Stage: d.Stage, Lang: d.Member.Prefs.Language, ToName: d.Member.User.Name, BaseURL: base})
			msg.ID, msg.OrgID, msg.ToUserID, msg.ToName, msg.CreatedAt = newID("obx_"), m.OrgID, d.Member.User.ID, d.Member.User.Name, now
			msg.Status, msg.StatusLabel = outboxNotSent, outboxNotSentLabel
			if d.Channel == "email" {
				msg.ToMasked = alertsMaskEmail(d.Member.User.Email)
			} else {
				msg.ToMasked = alertsMaskPhone(d.Member.Prefs.Phone)
			}
			x.Outbox[msg.ID] = msg
		}
		x.Runs = append(x.Runs, run)
		alertsPrune(x, "internal", now)
		return nil
	})
	if err != nil {
		return run, err
	}
	stages := map[string]string{}
	itemByID := map[string]CalendarItem{}
	for _, d := range fresh {
		if d.Channel == "in_app" {
			title, body := alertsInAppText(d)
			s.alertsNotify(byUser[d.Member.User.ID].OrgID, title, body, d.Item.Link, d.Member.User.ID)
		}
		if stages[d.Item.ID] != "escalated" {
			stages[d.Item.ID] = d.Stage
		}
		itemByID[d.Item.ID] = d.Item
	}
	ids := make([]string, 0, len(stages))
	for id := range stages {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for _, id := range ids {
		s.alertsInternalTask(itemByID[id], stages[id], set, members)
	}
	return run, nil
}

// alertsInternalTask opens the subject's task on its first alert and adds
// each later alert to the task history.
func (s *Server) alertsInternalTask(it CalendarItem, stage string, set InternalAlertSettings, members []alertsInternalMember) {
	st, err := s.alertsStore()
	if err != nil {
		return
	}
	now := s.now()
	var ref alertsTaskRef
	st.read(func(x *alertsState) { ref = x.InternalTasks[it.ID] })
	note := map[string]string{"overdue": "overdue chaser sent", "escalated": "escalated to managers", "due_today": "due today"}[stage]
	if note == "" {
		note = "reminder sent (" + stage + ")"
	}
	if ref.TaskID != "" {
		_, _ = s.repo.UpdateWorkTask(ref.OrgID, ref.TaskID, func(t *WorkTask) error {
			t.History = append(t.History, ScopeHistoryEntry{At: now, By: "system", ByName: "Internal alerts", Action: note})
			if stage == "escalated" {
				t.Escalation = 2
			}
			t.UpdatedAt = now
			return nil
		})
		return
	}
	ownerID := set.FreshnessOwner
	checklist := []string{"Review every family and state on the list", "Close each item in the parameter review with its source", "Enter and publish revisions found"}
	summary := "Parameter review: " + alertsInternalLink
	if it.Kind == "mw_revision" {
		ownerID = set.StateAssignees[it.LocationName]
		checklist = []string{"Watch the state gazette for the notification", "Enter the revised rates (Legal sources and effective-dated rules)",
			"Publish the rule release", "Close the cycle in the parameter review: published, or no revision notified"}
		summary = "Rates: " + alertsMWRatesLink + " · Release: " + alertsMWReleaseLink + " · Review: " + alertsInternalLink
	}
	var owner *alertsInternalMember
	for i := range members {
		if members[i].User.ID == ownerID {
			owner = &members[i]
		}
	}
	for i := range members {
		if owner == nil && members[i].Role.ID == "compliance_author" {
			owner = &members[i]
		}
	}
	if owner == nil && len(members) > 0 {
		owner = &members[0]
	}
	if owner == nil {
		return
	}
	title := strings.TrimSuffix(it.Title, " — watch for the notification")
	t := WorkTask{ID: newID("tsk_"), OrgID: owner.OrgID, Title: truncate(title, 160), Type: "other", Severity: "high", Status: "new",
		Link: WorkTaskLink{Type: "none", Label: "Internal alerts"}, Checklist: checklist, Summary: summary, OwnerID: owner.User.ID, OwnerName: owner.User.Name,
		DueDate: it.DueDate, Comments: []WorkTaskComment{}, Attachments: []string{}, CreatedBy: "system", CreatedAt: now, UpdatedAt: now,
		History: []ScopeHistoryEntry{{At: now, By: "system", ByName: "Internal alerts", Action: "created", Note: note}}}
	if err := s.repo.PutWorkTask(t); err != nil {
		return
	}
	_ = st.mutate(func(x *alertsState) error {
		x.InternalTasks[it.ID] = alertsTaskRef{TaskID: t.ID, OrgID: t.OrgID}
		return nil
	})
}

// alertsCloseFinishedTasks closes the tasks of cycles V has closed and of
// quarters whose items are all closed.
func (s *Server) alertsCloseFinishedTasks(items []CalendarItem) {
	st, err := s.alertsStore()
	if err != nil {
		return
	}
	open := map[string]bool{}
	for _, it := range items {
		if !it.Done {
			open[it.ID] = true
		}
	}
	toClose := map[string]alertsTaskRef{}
	st.read(func(x *alertsState) {
		for id, ref := range x.InternalTasks {
			if !ref.Closed && !open[id] {
				toClose[id] = ref
			}
		}
	})
	now := s.now()
	for id, ref := range toClose {
		action := "closed in the parameter review"
		if strings.HasPrefix(id, "fr:") {
			action = "every quarterly item closed"
		}
		_, _ = s.repo.UpdateWorkTask(ref.OrgID, ref.TaskID, func(t *WorkTask) error {
			t.Status, t.DoneAt, t.UpdatedAt = "done", &now, now
			t.History = append(t.History, ScopeHistoryEntry{At: now, By: "system", ByName: "Internal alerts", Action: action})
			return nil
		})
		_ = st.mutate(func(x *alertsState) error {
			r := x.InternalTasks[id]
			r.Closed = true
			x.InternalTasks[id] = r
			return nil
		})
	}
}

// alertsNoticePublications notifies tenants of publications not yet sent.
func (s *Server) alertsNoticePublications(rv alertsReviewState) {
	st, err := s.alertsStore()
	if err != nil {
		return
	}
	for _, p := range rv.Published {
		done := false
		st.read(func(x *alertsState) { done = x.NoticedPublications[p.Key] })
		if done || !validDate(p.Effective) {
			continue
		}
		s.AlertsMWPublished(p.Key, p.State, p.Effective, p.Effective[:7])
	}
}

// AlertsMWPublished notifies every tenant organisation with a location in
// the state that revised minimum wages are published, once per key. V's
// close-out (outcome "published") reaches it through the next run; other
// publishing paths may call it directly. It returns the orgs notified.
func (s *Server) AlertsMWPublished(key, state, effective, period string) int {
	st, err := s.alertsStore()
	if err != nil {
		return 0
	}
	first := false
	_ = st.mutate(func(x *alertsState) error {
		if !x.NoticedPublications[key] {
			x.NoticedPublications[key] = true
			first = true
		}
		return nil
	})
	if !first {
		return 0
	}
	now := s.now()
	n := 0
	orgs, _ := s.repo.ListOrgs()
	for _, o := range orgs {
		if o.Kind == "platform" || o.Kind == "karma" {
			continue
		}
		locs, _ := s.repo.ListLocations(o.ID)
		var ids []string
		for _, l := range locs {
			if strings.EqualFold(alertsStateKey(l.State), alertsStateKey(state)) {
				ids = append(ids, l.ID)
			}
		}
		if len(ids) == 0 {
			continue
		}
		nt := MWNotice{ID: newID("mwn_"), OrgID: o.ID, PublicationID: key, State: state, Effective: effective, Period: period, LocationIDs: ids, CreatedAt: now}
		_ = st.mutate(func(x *alertsState) error { x.MWNotices[nt.ID] = nt; return nil })
		s.alertsOrgNotify(o.ID, fmt.Sprintf("Revised minimum wages for %s effective %s; re-validate %s", state, effective, period),
			"Re-run validation for "+period+" so the checks use the revised rates: one click under Due and overdue on the workspace overview.",
			"/records/workspace?mw_notice="+nt.ID)
		n++
	}
	s.auditSystem(PlatformOrgID, "alerts.mw_published", key, fmt.Sprintf("%s effective %s; %d organisations notified", state, effective, n))
	return n
}

// alertsOrgNotify notifies every member of a tenant org (kind reminder).
func (s *Server) alertsOrgNotify(orgID, title, body, link string) {
	n := Notification{ID: newID("ntf_"), OrgID: orgID, Kind: "reminder", Title: truncate(title, 160), Body: truncate(body, 400), Link: link, CreatedAt: s.now()}
	_ = s.repo.AdminMutate(func(st *adminState) error {
		l := append(st.Notifications[orgID], n)
		if len(l) > notifyMaxPerOrg {
			l = l[len(l)-notifyMaxPerOrg:]
		}
		st.Notifications[orgID] = l
		return nil
	})
}

// ---------- HTTP ----------

func (s *Server) registerInternalAlertRoutes() {
	rt := s.router
	rt.addCap("GET", "/alerts/internal", "alerts.internal", s.handleInternalOverview)
	rt.addCap("PUT", "/alerts/internal/settings", "alerts.internal.configure", s.handleInternalSettings)
	rt.addCap("GET", "/alerts/internal/settings/schema", "alerts.internal", s.handleInternalSchema)
	rt.addCap("POST", "/alerts/internal/run", "alerts.internal", s.handleInternalRun)
	rt.addCap("GET", "/alerts/mw-notices", "alerts.read", s.handleMWNotices)
	rt.addCap("POST", "/alerts/mw-notices/{id}/revalidate", "validation.run", s.handleMWRevalidate)
}

func (s *Server) handleInternalOverview(w http.ResponseWriter, _ *http.Request, _ params, _ *authCtx) *apiError {
	set := s.alertsInternalSettings()
	_, today := alertsToday(s.now(), ReminderSettings{Timezone: "Asia/Kolkata"})
	rv := s.alertsReview()
	mw := []map[string]any{}
	for _, m := range rv.MW {
		mw = append(mw, map[string]any{"cycle": m, "days_until": alertsDaysBetween(today, m.Expected)})
	}
	st, err := s.alertsStore()
	if err != nil {
		return repoErr(err)
	}
	tasks := map[string]alertsTaskRef{}
	st.read(func(x *alertsState) {
		for k, v := range x.InternalTasks {
			tasks[k] = v
		}
	})
	people := []map[string]string{}
	for _, m := range s.alertsInternalMembers() {
		people = append(people, map[string]string{"id": m.User.ID, "name": m.User.Name, "role": m.Role.ID})
	}
	writeJSON(w, http.StatusOK, map[string]any{"today": today, "settings": set, "min_wage": mw, "quarters": alertsQuarterChecklists(rv.Quarterly, set.FreshnessDays),
		"tasks": tasks, "people": people, "review_link": alertsOr(rv.Link, "/records/admin/freshness?tab=reviews"),
		"links": map[string]string{"rates": alertsMWRatesLink, "release": alertsMWReleaseLink},
		"note":  "Revision cycles and quarterly items come from the parameter review, where they are closed with a source. Alerts and chasers are in-app; email and WhatsApp stay in the outbox."})
	return nil
}

func (s *Server) handleInternalSettings(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	var in InternalAlertSettings
	if e := decodeJSON(r, &in); e != nil {
		return e
	}
	var errs []string
	if len(in.LeadDays) == 0 || len(in.LeadDays) > 8 {
		errs = append(errs, "give 1 to 8 lead times")
	}
	for _, d := range in.LeadDays {
		if d < 0 || d > 120 {
			errs = append(errs, "lead days must be 0 to 120")
			break
		}
	}
	if in.EscalateAfterDays < 0 || in.EscalateAfterDays > 60 || in.FreshnessDays < 1 || in.FreshnessDays > 90 {
		errs = append(errs, "escalate after is 0 to 60 days; freshness close days 1 to 90")
	}
	for _, role := range append(append([]string{}, in.Recipients...), in.EscalateRoles...) {
		if _, ok := roleTable[role]; !ok {
			errs = append(errs, "unknown role "+role)
		}
	}
	if len(errs) > 0 {
		return &apiError{Status: http.StatusUnprocessableEntity, Code: "validation_failed", Msg: strings.Join(errs, "; "), Extra: map[string]any{"errors": errs}}
	}
	sort.Sort(sort.Reverse(sort.IntSlice(in.LeadDays)))
	if in.StateAssignees == nil {
		in.StateAssignees = map[string]string{}
	}
	if in.Channels == nil {
		in.Channels = alertsDefaultInternal().Channels
	}
	st, err := s.alertsStore()
	if err != nil {
		return repoErr(err)
	}
	err = st.mutate(func(x *alertsState) error {
		prev := 0
		if x.Internal != nil {
			prev = x.Internal.Version
		}
		in.Version, in.UpdatedBy, in.UpdatedAt = prev+1, a.User.ID, s.now()
		v := in
		x.Internal = &v
		return nil
	})
	if err != nil {
		return repoErr(err)
	}
	writeJSON(w, http.StatusOK, map[string]any{"settings": in})
	return nil
}

func (s *Server) handleInternalSchema(w http.ResponseWriter, _ *http.Request, _ params, _ *authCtx) *apiError {
	d := alertsDefaultInternal()
	writeJSON(w, http.StatusOK, map[string]any{"area": "alerts.internal", "endpoint": apiPrefix + "/alerts/internal/settings", "settings": []AlertsSettingSpec{
		{Key: "recipients", Label: "Recipients (roles)", Type: "string_list", Default: d.Recipients},
		{Key: "escalate_roles", Label: "Escalate to (roles)", Type: "string_list", Default: d.EscalateRoles},
		{Key: "lead_days", Label: "Lead times before the expected revision", Type: "int_list", Default: d.LeadDays, Min: 0, Max: 120},
		{Key: "escalate_after_days", Label: "Escalate after (days overdue)", Type: "int", Default: d.EscalateAfterDays, Min: 0, Max: 60},
		{Key: "state_assignees", Label: "Rate owner per state (user id)", Type: "map", Default: d.StateAssignees},
		{Key: "freshness_owner", Label: "Quarterly review owner (user id)", Type: "string", Default: ""},
		{Key: "freshness_close_days", Label: "Close the quarterly review within (days of the quarter start)", Type: "int", Default: d.FreshnessDays, Min: 1, Max: 90},
		{Key: "channels", Label: "Channels", Type: "map", Default: d.Channels},
	}})
	return nil
}

func (s *Server) handleInternalRun(w http.ResponseWriter, _ *http.Request, _ params, a *authCtx) *apiError {
	run, err := s.runInternalReminders(a.User.ID)
	if err != nil {
		return repoErr(err)
	}
	writeJSON(w, http.StatusOK, map[string]any{"run": run})
	return nil
}

func (s *Server) handleMWNotices(w http.ResponseWriter, _ *http.Request, _ params, a *authCtx) *apiError {
	st, err := s.alertsStore()
	if err != nil {
		return repoErr(err)
	}
	out := []MWNotice{}
	st.read(func(x *alertsState) {
		for _, n := range x.MWNotices {
			if n.OrgID != a.Org.ID {
				continue
			}
			vis := !a.scoped()
			for _, l := range n.LocationIDs {
				vis = vis || a.inScope(l)
			}
			if vis {
				out = append(out, n)
			}
		}
	})
	sort.Slice(out, func(i, j int) bool { return out[i].CreatedAt.After(out[j].CreatedAt) })
	writeJSON(w, http.StatusOK, map[string]any{"items": out})
	return nil
}

// POST /alerts/mw-notices/{id}/revalidate — re-runs validation for the
// notice's period and locations on the newest dataset holding the period.
func (s *Server) handleMWRevalidate(w http.ResponseWriter, _ *http.Request, p params, a *authCtx) *apiError {
	st, err := s.alertsStore()
	if err != nil {
		return repoErr(err)
	}
	var n MWNotice
	ok := false
	st.read(func(x *alertsState) { n, ok = x.MWNotices[p["id"]] })
	if !ok || n.OrgID != a.Org.ID {
		return errNotFoundAPI
	}
	dss, err := s.repo.ListDatasets(a.Org.ID)
	if err != nil {
		return repoErr(err)
	}
	var ds *workforce.Dataset
	for i := range dss {
		if contains(dss[i].Periods, n.Period) && (ds == nil || dss[i].CreatedAt.After(ds.CreatedAt)) {
			ds = &dss[i]
		}
	}
	if ds == nil {
		return errf(http.StatusUnprocessableEntity, "no_data", "no dataset holds %s yet; upload it first", n.Period)
	}
	var locIDs []string
	for _, l := range n.LocationIDs {
		if a.inScope(l) {
			locIDs = append(locIDs, l)
		}
	}
	if len(locIDs) == 0 {
		return errOutOfScope
	}
	full, locs, e := s.scopeFor(a, ds.ID, locIDs, nil)
	if e != nil {
		return e
	}
	sub := filterDataset(full, locs, []string{n.Period})
	rep, err := safeCall(func() workforce.ValidationReport {
		return s.compFor(a.Org.ID).Validate(sub, locs, []string{n.Period}, workforce.TierFree)
	})
	if err != nil {
		return errf(http.StatusInternalServerError, "compliance_failed", "validation could not be completed")
	}
	now := s.now()
	res := fmt.Sprintf("%d checks run, %d passed, %d findings", rep.ChecksRun, rep.ChecksPassed, len(rep.Findings))
	_ = st.mutate(func(x *alertsState) error {
		v := x.MWNotices[n.ID]
		v.RevalidatedAt, v.Result = &now, res
		x.MWNotices[n.ID] = v
		return nil
	})
	writeJSON(w, http.StatusOK, map[string]any{"notice_id": n.ID, "dataset_id": ds.ID, "period": n.Period, "result": res,
		"link": "/records/workspace/runs/new/validation"})
	return nil
}

// alertsStateKey normalises a state name ("Delhi" and "New Delhi" agree).
func alertsStateKey(s string) string {
	if c, ok := canonicalState(s); ok {
		return c
	}
	return s
}
