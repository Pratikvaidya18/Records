// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

// Managed service (phase 2, workstream C): client service requests and the
// Karma case queue (KAR01), case work and escalation (KAR02).
//
// A member of a client org asks for help (POST /service/requests). The
// request becomes a case in the queue of a Karma org (kind "karma"): the org
// the client has granted support access to, otherwise the oldest Karma org.
// Karma managers triage, assign, prioritise and resolve escalations; Karma
// operators work only the cases assigned to them. Karma staff never act in
// the client workspace through this API: preparing data, bundles or return
// files happens in the client workspace under the client's active support
// access grant (admin_grants.go), and every request made that way is in the
// client's audit log, which the client sees attributed in its request view.
//
// Service targets are Karma's internal working targets by priority, shown as
// such; they are not a contractual promise. No email or SMS is sent.

import (
	"fmt"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"

	"interim-registers/workforce"
)

var (
	serviceTypes = map[string]string{
		"prepare_registers": "Prepare registers",
		"prepare_returns":   "Prepare returns",
		"advisory":          "Advisory",
		"notices":           "Notices and abstracts",
		"format_discussion": "Format discussion",
		"excel_copy":        "Excel copy of a register",
		"register_feedback": "Register feedback",
		"other":             "Other",
	}
	caseStatuses   = []string{"new", "triaged", "in_progress", "waiting_client", "ready_for_review", "delivered", "closed"}
	casePriorities = map[string]time.Duration{"urgent": 24 * time.Hour, "high": 3 * 24 * time.Hour, "normal": 5 * 24 * time.Hour, "low": 10 * 24 * time.Hour}
	caseNext       = map[string][]string{
		"new":              {"triaged", "closed"},
		"triaged":          {"in_progress", "waiting_client", "closed"},
		"in_progress":      {"waiting_client", "ready_for_review", "triaged"},
		"waiting_client":   {"in_progress", "closed"},
		"ready_for_review": {"in_progress", "delivered"},
		"delivered":        {"closed", "in_progress"},
		"closed":           {},
	}
	statusLabels = map[string]string{"new": "New", "triaged": "Triaged", "in_progress": "In progress", "waiting_client": "Waiting for client",
		"ready_for_review": "Ready for review", "delivered": "Delivered", "closed": "Closed"}
	escalationLevels = map[string]string{"manager": "Karma service manager", "policy_legal": "Policy / legal review"}
)

const (
	serviceTargetNote = "Service targets are Karma's internal working targets by priority (urgent 1 day, high 3 days, normal 5 days, low 10 days from the request). They are not a contractual service level."
	serviceNote       = "Karma works in your workspace only while you grant support access, and every action is listed here with the person's name. Records does not file returns; delivered files are prepared from your data."
	maxCaseText       = 4000
	maxTimeline       = 500
	dueSoonWindow     = 24 * time.Hour
)

// ---------- helpers ----------

func (s *Server) svcKarmaOrgs() []workforce.Org {
	var out []workforce.Org
	for _, o := range s.cAllOrgs() {
		if o.Kind == "karma" {
			out = append(out, o)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if !out[i].CreatedAt.Equal(out[j].CreatedAt) {
			return out[i].CreatedAt.Before(out[j].CreatedAt)
		}
		return out[i].ID < out[j].ID
	})
	return out
}

// karmaOrgFor picks the Karma org that receives a client's request: one the
// client has an active grant for, otherwise the oldest Karma org.
func (s *Server) svcKarmaOrgFor(clientOrgID string) (workforce.Org, bool) {
	orgs := s.svcKarmaOrgs()
	if len(orgs) == 0 {
		return workforce.Org{}, false
	}
	for _, o := range orgs {
		if _, ok := s.cGrant(o.ID, clientOrgID); ok {
			return o, true
		}
	}
	return orgs[0], true
}

func svcIsKarma(a *authCtx) bool {
	return a != nil && (a.can("service.manage") || a.can("service.work"))
}

func (a *authCtx) svcHomeOrg() string { return a.User.OrgID }

func svcDisplayName(u User) string {
	if strings.TrimSpace(u.Name) != "" {
		return u.Name
	}
	return u.Email
}

func (s *Server) svcEvent(a *authCtx, side, kind, text string, internal bool) CaseEvent {
	return CaseEvent{ID: newID("evt_"), At: s.now(), Kind: kind, Side: side, ActorID: a.User.ID, ActorName: svcDisplayName(a.User), Text: text, Internal: internal}
}

func svcAppendEvent(c *ServiceCase, e CaseEvent) error {
	if len(c.Timeline) >= maxTimeline {
		return errf(http.StatusConflict, "timeline_full", "this case has reached %d timeline entries; close it and open a new request", maxTimeline)
	}
	c.Timeline = append(c.Timeline, e)
	c.UpdatedAt = e.At
	return nil
}

// karmaCase loads a case of the caller's Karma org. Operators see only the
// cases assigned to them.
func (s *Server) svcKarmaCase(a *authCtx, id string) (ServiceCase, *apiError) {
	c, err := s.repo.Case(id)
	if err != nil || c.KarmaOrgID != a.svcHomeOrg() {
		return ServiceCase{}, errNotFoundAPI
	}
	if !a.can("service.manage") && c.AssigneeID != a.User.ID {
		return ServiceCase{}, errNotFoundAPI
	}
	return c, nil
}

func (s *Server) svcClientCase(a *authCtx, id string) (ServiceCase, *apiError) {
	c, err := s.repo.Case(id)
	if err != nil || c.ClientOrgID != a.Org.ID {
		return ServiceCase{}, errNotFoundAPI
	}
	return c, nil
}

func svcSLAState(c ServiceCase, now time.Time) string {
	switch {
	case c.Status == "delivered" || c.Status == "closed":
		return "met_or_closed"
	case now.After(c.DueAt):
		return "breached"
	case c.DueAt.Sub(now) <= dueSoonWindow:
		return "due_soon"
	}
	return "on_track"
}

func svcEscalated(c ServiceCase) bool { return c.Escalation != nil && c.Escalation.ResolvedAt == nil }

func (s *Server) svcCaseSummary(c ServiceCase) map[string]any {
	now := s.now()
	return map[string]any{"id": c.ID, "number": c.Number, "reference": svcCaseRef(c), "client_org_id": c.ClientOrgID, "client_org_name": c.ClientOrgName,
		"type": c.Type, "type_label": serviceTypes[c.Type], "title": c.Title, "status": c.Status, "status_label": statusLabels[c.Status],
		"priority": c.Priority, "assignee_id": c.AssigneeID, "assignee_name": c.AssigneeName, "due_at": c.DueAt, "sla": svcSLAState(c, now),
		"escalated": svcEscalated(c), "subject": c.Subject, "created_at": c.CreatedAt, "updated_at": c.UpdatedAt, "created_by_name": c.CreatedByName,
		"attachments": len(c.Attachments)}
}

func svcCaseRef(c ServiceCase) string { return fmt.Sprintf("SR-%04d", c.Number) }

// grantFor is the client's active grant to the case's Karma org, if any.
func (s *Server) svcGrantFor(c ServiceCase) (cGrant, bool) {
	return s.cGrant(c.KarmaOrgID, c.ClientOrgID)
}

// ---------- attribution from the audit log ----------

var auditPhrases = []struct{ method, prefix, text string }{
	{"POST", "/bundles", "generated a register bundle"},
	{"POST", "/validations", "ran the mandatory checks"},
	{"POST", "/restructure", "ran the Wage Code restructuring check"},
	{"POST", "/returns/{id}/generate", "generated a return file"},
	{"POST", "/returns/{id}/status", "recorded a return status"},
	{"POST", "/workbench/drafts", "opened a return in the workbench"},
	{"PUT", "/workbench/drafts/{id}", "saved a return workbench version"},
	{"POST", "/workbench/drafts/{id}/generate", "generated a return from the workbench"},
	{"POST", "/workbench/drafts/{id}/prefill", "refreshed a workbench prefill"},
	{"POST", "/notices", "generated a notices pack"},
	{"GET", "/bundles/{id}/download.zip", "downloaded a bundle"},
	{"GET", "/bundles/{id}/advisory.pdf", "downloaded a bundle advisory"},
	{"GET", "/returns/{id}/files/{name}", "downloaded a return file"},
	{"GET", "/workbench/drafts/{id}/files/{name}", "downloaded a workbench return"},
}

func svcAuditPhrase(e cAudit) string {
	for _, p := range auditPhrases {
		if p.method == e.Method && p.prefix == e.Route {
			return p.text
		}
	}
	if e.Method == "GET" {
		return "viewed the workspace"
	}
	return strings.ToLower(e.Method) + " " + e.Route
}

// supportActivity lists what users of karmaOrgID did in clientOrgID under a
// grant since from, newest first, each attributed by name. Reads (GET) are
// folded into one "viewed the workspace" line per person per day.
func (s *Server) svcSupportActivity(clientOrgID, karmaOrgID, clientName string, from time.Time, limit int) []map[string]any {
	now := s.now()
	var entries []cAudit
	for m := time.Date(from.Year(), from.Month(), 1, 0, 0, 0, 0, time.UTC); !m.After(now); m = m.AddDate(0, 1, 0) {
		list, err := s.cAuditMonth(clientOrgID, m.Format("2006-01"))
		if err != nil {
			continue
		}
		for _, e := range list {
			if e.GrantID == "" || e.ActorOrgID != karmaOrgID || e.Time.Before(from) {
				continue
			}
			entries = append(entries, e)
		}
	}
	sort.SliceStable(entries, func(i, j int) bool { return entries[i].Time.After(entries[j].Time) })
	names := map[string]string{}
	role := map[string]string{}
	out := []map[string]any{}
	seenView := map[string]bool{}
	for _, e := range entries {
		name, ok := names[e.ActorID]
		if !ok {
			name = e.ActorEmail
			if u, err := s.repo.UserByID(e.ActorID); err == nil {
				name = svcDisplayName(u)
				role[e.ActorID] = roleTable[u.Role].Label
			}
			names[e.ActorID] = name
		}
		what := svcAuditPhrase(e)
		if e.Method == "GET" && !strings.Contains(e.Route, "download") && !strings.Contains(e.Route, "/files/") {
			key := e.ActorID + "|" + e.Time.Format("2006-01-02")
			if seenView[key] {
				continue
			}
			seenView[key] = true
			what = "viewed the workspace"
		}
		who := role[e.ActorID]
		if who == "" {
			who = "Karma operator"
		}
		outcome := ""
		if e.Status >= 400 {
			outcome = fmt.Sprintf(" (refused, %d)", e.Status)
		}
		out = append(out, map[string]any{"at": e.Time, "actor_name": name, "actor_email": e.ActorEmail, "grant_id": e.GrantID,
			"method": e.Method, "route": e.Route, "status": e.Status,
			"summary": fmt.Sprintf("%s %s on behalf of %s: %s%s", who, name, clientName, what, outcome)})
		if len(out) >= limit {
			break
		}
	}
	return out
}

// ---------- client side ----------

func (s *Server) svcClientCaseView(c ServiceCase) map[string]any {
	v := s.svcCaseSummary(c)
	tl := []CaseEvent{}
	for _, e := range c.Timeline {
		if !e.Internal {
			tl = append(tl, e)
		}
	}
	v["timeline"] = tl
	v["notes"] = c.Notes
	v["attachments_list"] = s.svcAttachmentViews(c)
	v["support_activity"] = s.svcSupportActivity(c.ClientOrgID, c.KarmaOrgID, c.ClientOrgName, c.CreatedAt, 100)
	if g, ok := s.svcGrantFor(c); ok {
		v["grant"] = map[string]any{"id": g.ID, "scope": g.Scope, "expires_at": g.ExpiresAt}
	} else {
		v["grant"] = nil
	}
	v["karma_org_name"] = s.cOrgName(c.KarmaOrgID)
	return v
}

func (s *Server) svcAttachmentViews(c ServiceCase) []map[string]any {
	out := []map[string]any{}
	for _, at := range c.Attachments {
		link := ""
		switch at.Kind {
		case "bundle":
			link = "/records/workspace/runs/" + at.RefID + "/preview"
		case "return_generation":
			link = "/records/workspace/returns?item=" + at.RefID
		case "workbench":
			link = "/records/workspace/returns/" + at.RefID
		case "notice_pack":
			link = "/records/workspace/inspection-packs/new"
		}
		out = append(out, map[string]any{"id": at.ID, "kind": at.Kind, "ref_id": at.RefID, "label": at.Label, "sha256": at.SHA256,
			"added_by": at.AddedBy, "added_at": at.AddedAt, "link": link})
	}
	return out
}

func (s *Server) handleSvcCreateServiceRequest(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	var in struct {
		Type    string      `json:"type"`
		Title   string      `json:"title"`
		Notes   string      `json:"notes"`
		Subject CaseSubject `json:"subject"`
	}
	if e := decodeJSON(r, &in); e != nil {
		return e
	}
	if a.Org.Kind == "karma" || a.Org.Kind == "platform" {
		return errf(http.StatusForbidden, "not_a_client", "service requests are made by client organisations")
	}
	fields := map[string]string{}
	if _, ok := serviceTypes[in.Type]; !ok {
		fields["type"] = "Choose what you need help with."
	}
	title, ok := cleanText(in.Title, 140)
	if !ok {
		fields["title"] = "A short title of at most 140 characters, on one line."
	}
	notes := strings.TrimSpace(in.Notes)
	if len([]rune(notes)) > maxCaseText {
		fields["notes"] = fmt.Sprintf("At most %d characters.", maxCaseText)
	} else if len([]rune(notes)) < 10 {
		fields["notes"] = "Describe what you need in at least 10 characters."
	}
	sub := in.Subject
	if sub.LocationID != "" {
		loc, err := s.repo.Location(a.Org.ID, sub.LocationID)
		if err != nil || !a.inScope(loc.ID) {
			fields["subject.location_id"] = "Choose one of your locations."
		} else {
			sub.LocationName = loc.Name
		}
	}
	if sub.Period != "" && !periodParam.MatchString(sub.Period) {
		fields["subject.period"] = "Use YYYY-MM."
	}
	if sub.BundleID != "" {
		if _, err := s.repo.Bundle(a.Org.ID, sub.BundleID); err != nil {
			fields["subject.bundle_id"] = "Choose one of your bundles."
		}
	}
	if sub.EntityID != "" && (!validID(sub.EntityID) || len(sub.EntityID) > 40) {
		fields["subject.entity_id"] = "Unknown entity."
	}
	if len(fields) > 0 {
		return &apiError{Status: http.StatusUnprocessableEntity, Code: "validation_failed", Msg: "check the highlighted fields", Extra: map[string]any{"fields": fields}}
	}
	karma, ok := s.svcKarmaOrgFor(a.Org.ID)
	if !ok {
		return errf(http.StatusServiceUnavailable, "no_service_provider", "no Karma managed-service team is set up on this server yet")
	}
	if title == "" {
		title = serviceTypes[in.Type]
		if sub.LocationName != "" {
			title += " — " + sub.LocationName
		}
		if sub.Period != "" {
			title += " · " + sub.Period
		}
	}
	now := s.now()
	c := ServiceCase{ID: newID("svc_"), ClientOrgID: a.Org.ID, ClientOrgName: a.Org.Name, KarmaOrgID: karma.ID, Type: in.Type, Title: title,
		Notes: notes, Subject: sub, Status: "new", Priority: "normal", DueAt: now.Add(casePriorities["normal"]),
		CreatedByID: a.User.ID, CreatedByName: svcDisplayName(a.User), CreatedAt: now, UpdatedAt: now,
		Timeline: []CaseEvent{}, Handoffs: []CaseHandoff{}, Attachments: []CaseAttachment{}}
	_ = svcAppendEvent(&c, s.svcEvent(a, "client", "created", fmt.Sprintf("%s asked for help: %s", svcDisplayName(a.User), serviceTypes[in.Type]), false))
	c, err := s.repo.CreateCase(c)
	if err != nil {
		return repoErr(err)
	}
	if c.Type == "excel_copy" {
		if fs, ok := s.repo.(*FileStore); ok {
			fs.JournalExcel(r.Context(), ExcelJournal{
				TenantID: a.Org.ID, TenantName: a.Org.Name, TenantKind: a.Org.Kind,
				UserID: a.User.ID, RequestID: c.ID, BundleID: c.Subject.BundleID,
				LocationID: c.Subject.LocationID, Period: c.Subject.Period,
			})
		}
	}
	writeJSON(w, http.StatusCreated, s.svcClientCaseView(c))
	return nil
}

func (s *Server) handleSvcListServiceRequests(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	list, err := s.repo.ListCases(func(c ServiceCase) bool { return c.ClientOrgID == a.Org.ID })
	if err != nil {
		return repoErr(err)
	}
	items := []map[string]any{}
	open := 0
	for _, c := range list {
		items = append(items, s.svcCaseSummary(c))
		if c.Status != "closed" {
			open++
		}
	}
	_, provider := s.svcKarmaOrgFor(a.Org.ID)
	types := []map[string]string{}
	for _, k := range []string{"prepare_registers", "prepare_returns", "advisory", "notices", "other"} {
		types = append(types, map[string]string{"id": k, "label": serviceTypes[k]})
	}
	total := len(items)
	from, to, next, pe := svcPage(r, total)
	if pe != nil {
		return pe
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items[from:to], "next_cursor": next, "open": open, "total": total, "types": types,
		"provider_available": provider, "note": serviceNote, "target_note": serviceTargetNote})
	return nil
}

func (s *Server) handleSvcGetServiceRequest(w http.ResponseWriter, r *http.Request, p params, a *authCtx) *apiError {
	c, e := s.svcClientCase(a, p["id"])
	if e != nil {
		return e
	}
	writeJSON(w, http.StatusOK, s.svcClientCaseView(c))
	return nil
}

// POST /service/requests/{id}/reply {text}: the client answers or adds
// information; a case waiting for the client goes back to work.
func (s *Server) handleSvcReplyServiceRequest(w http.ResponseWriter, r *http.Request, p params, a *authCtx) *apiError {
	var in struct {
		Text string `json:"text"`
	}
	if e := decodeJSON(r, &in); e != nil {
		return e
	}
	text := strings.TrimSpace(in.Text)
	if len([]rune(text)) < 2 || len([]rune(text)) > maxCaseText {
		return errf(http.StatusUnprocessableEntity, "validation_failed", "write a reply of 2 to %d characters", maxCaseText)
	}
	if _, e := s.svcClientCase(a, p["id"]); e != nil {
		return e
	}
	c, err := s.repo.UpdateCase(p["id"], func(c *ServiceCase) error {
		if c.Status == "closed" {
			return errf(http.StatusConflict, "case_closed", "this request is closed; open a new request")
		}
		if err := svcAppendEvent(c, s.svcEvent(a, "client", "client_reply", text, false)); err != nil {
			return err
		}
		if c.Status == "waiting_client" {
			ev := s.svcEvent(a, "client", "status", "Back to Karma after the client's reply", false)
			ev.From, ev.To = c.Status, "in_progress"
			c.Status = "in_progress"
			return svcAppendEvent(c, ev)
		}
		return nil
	})
	if err != nil {
		return svcAPIErr(err)
	}
	writeJSON(w, http.StatusOK, s.svcClientCaseView(c))
	return nil
}

func svcAPIErr(err error) *apiError {
	if ae, ok := err.(*apiError); ok {
		return ae
	}
	return repoErr(err)
}

// ---------- Karma side ----------

func (s *Server) handleSvcListCases(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	q := r.URL.Query()
	home := a.svcHomeOrg()
	manager := a.can("service.manage")
	visible, err := s.repo.ListCases(func(c ServiceCase) bool {
		return c.KarmaOrgID == home && (manager || c.AssigneeID == a.User.ID)
	})
	if err != nil {
		return repoErr(err)
	}
	now := s.now()
	counts := map[string]int{"total": len(visible), "unassigned": 0, "breached": 0, "due_soon": 0, "escalated": 0, "mine": 0, "open": 0}
	byStatus := map[string]int{}
	for _, st := range caseStatuses {
		byStatus[st] = 0
	}
	clients := map[string]string{}
	for _, c := range visible {
		byStatus[c.Status]++
		clients[c.ClientOrgID] = c.ClientOrgName
		if c.Status != "closed" {
			counts["open"]++
			if c.AssigneeID == "" {
				counts["unassigned"]++
			}
			if svcEscalated(c) {
				counts["escalated"]++
			}
			switch svcSLAState(c, now) {
			case "breached":
				counts["breached"]++
			case "due_soon":
				counts["due_soon"]++
			}
		}
		if c.AssigneeID == a.User.ID && c.Status != "closed" {
			counts["mine"]++
		}
	}
	statuses := svcSplitList(q.Get("status"))
	assignee, priority, client, sla, text := q.Get("assignee"), q.Get("priority"), q.Get("client"), q.Get("sla"), strings.ToLower(strings.TrimSpace(q.Get("q")))
	items := []map[string]any{}
	for _, c := range visible {
		if len(statuses) > 0 && !contains(statuses, c.Status) {
			continue
		}
		if len(statuses) == 0 && q.Get("include_closed") != "true" && c.Status == "closed" {
			continue
		}
		switch assignee {
		case "", "any":
		case "none":
			if c.AssigneeID != "" {
				continue
			}
		case "me":
			if c.AssigneeID != a.User.ID {
				continue
			}
		default:
			if c.AssigneeID != assignee {
				continue
			}
		}
		if priority != "" && c.Priority != priority {
			continue
		}
		if client != "" && c.ClientOrgID != client {
			continue
		}
		if sla != "" && svcSLAState(c, now) != sla {
			continue
		}
		if q.Get("escalated") == "true" && !svcEscalated(c) {
			continue
		}
		if text != "" && !strings.Contains(strings.ToLower(c.Title+" "+c.ClientOrgName+" "+svcCaseRef(c)), text) {
			continue
		}
		items = append(items, s.svcCaseSummary(c))
	}
	clientList := []map[string]string{}
	for id, n := range clients {
		clientList = append(clientList, map[string]string{"id": id, "name": n})
	}
	sort.Slice(clientList, func(i, j int) bool { return clientList[i]["name"] < clientList[j]["name"] })
	staff, _ := s.svcKarmaStaff(home)
	from, to, next, pe := svcPage(r, len(items))
	if pe != nil {
		return pe
	}
	matched := len(items)
	items = items[from:to]
	writeJSON(w, http.StatusOK, map[string]any{"items": items, "matched": matched, "next_cursor": next, "counts": counts, "by_status": byStatus, "clients": clientList, "staff": staff,
		"scope":    map[bool]string{true: "all cases of your Karma team", false: "cases assigned to you"}[manager],
		"statuses": caseStatuses, "status_labels": statusLabels, "priorities": []string{"urgent", "high", "normal", "low"},
		"target_note": serviceTargetNote})
	return nil
}

func svcSplitList(v string) []string {
	var out []string
	for _, x := range strings.Split(v, ",") {
		if x = strings.TrimSpace(x); x != "" {
			out = append(out, x)
		}
	}
	return out
}

func (s *Server) svcKarmaStaff(orgID string) ([]map[string]string, error) {
	users, err := s.repo.ListUsers(orgID)
	if err != nil {
		return nil, err
	}
	out := []map[string]string{}
	for _, u := range users {
		if u.Role == "karma_manager" || u.Role == "karma_operator" {
			out = append(out, map[string]string{"id": u.ID, "name": svcDisplayName(u), "email": u.Email, "role": u.Role, "role_label": roleTable[u.Role].Label})
		}
	}
	return out, nil
}

func (s *Server) handleSvcServiceStaff(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	staff, err := s.svcKarmaStaff(a.svcHomeOrg())
	if err != nil {
		return repoErr(err)
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": staff})
	return nil
}

func (s *Server) svcKarmaCaseView(a *authCtx, c ServiceCase) map[string]any {
	v := s.svcCaseSummary(c)
	v["notes"] = c.Notes
	v["timeline"] = c.Timeline
	v["handoffs"] = c.Handoffs
	v["escalation"] = c.Escalation
	v["attachments_list"] = s.svcAttachmentViews(c)
	v["next_statuses"] = caseNext[c.Status]
	v["created_by_name"] = c.CreatedByName
	ctx := map[string]any{"client_org_id": c.ClientOrgID, "client_org_name": c.ClientOrgName, "requested_by": c.CreatedByName,
		"subject_location": c.Subject.LocationName, "subject_period": c.Subject.Period}
	if g, ok := s.svcGrantFor(c); ok {
		v["grant"] = map[string]any{"id": g.ID, "scope": g.Scope, "expires_at": g.ExpiresAt, "reason": g.Reason, "created_by_email": g.CreatedByEmail}
		// With a grant the case shows a little of the client's workspace.
		if locs, err := s.repo.ListLocations(c.ClientOrgID); err == nil {
			names := []string{}
			for _, l := range locs {
				names = append(names, l.Name+" ("+l.State+")")
			}
			ctx["locations"] = names
		}
		if ds, err := s.repo.ListDatasets(c.ClientOrgID); err == nil {
			ctx["datasets"] = len(ds)
			if len(ds) > 0 {
				last := ds[len(ds)-1]
				ctx["latest_dataset"] = map[string]any{"name": last.Name, "periods": last.Periods, "employees": len(last.Employees)}
			}
		}
		if bs, err := s.repo.ListBundles(c.ClientOrgID); err == nil {
			ctx["bundles"] = len(bs)
			recent := []map[string]any{}
			for i, b := range bs {
				if i >= 5 {
					break
				}
				recent = append(recent, map[string]any{"id": b.ID, "status": b.Status, "total": b.Total, "created_at": b.CreatedAt})
			}
			ctx["recent_bundles"] = recent
		}
		if ds, err := s.repo.ListDrafts(c.ClientOrgID); err == nil {
			recent := []map[string]any{}
			for _, d := range ds {
				if len(d.Generations) > 0 {
					recent = append(recent, map[string]any{"id": d.ID, "form_id": d.FormID, "period": d.Period, "generated_at": d.Generations[len(d.Generations)-1].CreatedAt})
				}
			}
			ctx["workbench_returns"] = recent
		}
	} else {
		v["grant"] = nil
		ctx["grant_needed"] = "The client has not granted Karma access, or the grant has expired. Ask the client to grant access from their Managed service requests view; until then only the request itself is visible."
	}
	v["client_context"] = ctx
	v["support_activity"] = s.svcSupportActivity(c.ClientOrgID, c.KarmaOrgID, c.ClientOrgName, c.CreatedAt, 100)
	v["can"] = map[string]bool{"manage": a.can("service.manage"), "work": a.can("service.work") && c.AssigneeID == a.User.ID,
		"enter_workspace": a.can("support.access") && c.AssigneeID == a.User.ID && v["grant"] != nil}
	v["target_note"] = serviceTargetNote
	return v
}

func (s *Server) handleSvcGetCase(w http.ResponseWriter, r *http.Request, p params, a *authCtx) *apiError {
	c, e := s.svcKarmaCase(a, p["id"])
	if e != nil {
		return e
	}
	writeJSON(w, http.StatusOK, s.svcKarmaCaseView(a, c))
	return nil
}

// mutateCase loads a visible case, checks the caller may work it and applies fn.
func (s *Server) svcMutateCase(w http.ResponseWriter, a *authCtx, id string, managerOnly bool, fn func(c *ServiceCase) *apiError) *apiError {
	c, e := s.svcKarmaCase(a, id)
	if e != nil {
		return e
	}
	if managerOnly && !a.can("service.manage") {
		return errForbidden("service.manage")
	}
	if !a.can("service.manage") && !(a.can("service.work") && c.AssigneeID == a.User.ID) {
		return errForbidden("service.work")
	}
	out, err := s.repo.UpdateCase(id, func(c *ServiceCase) error {
		if ae := fn(c); ae != nil {
			return ae
		}
		return nil
	})
	if err != nil {
		return svcAPIErr(err)
	}
	writeJSON(w, http.StatusOK, s.svcKarmaCaseView(a, out))
	return nil
}

func (s *Server) svcStaffUser(orgID, userID string) (User, bool) {
	u, err := s.repo.UserByID(userID)
	if err != nil || u.OrgID != orgID || (u.Role != "karma_manager" && u.Role != "karma_operator") {
		return User{}, false
	}
	return u, true
}

func (s *Server) svcAssign(a *authCtx, c *ServiceCase, to User, note string) *apiError {
	if c.AssigneeID == to.ID {
		return errf(http.StatusConflict, "already_assigned", "the case is already assigned to %s", svcDisplayName(to))
	}
	h := CaseHandoff{At: s.now(), FromID: c.AssigneeID, FromName: c.AssigneeName, ToID: to.ID, ToName: svcDisplayName(to), ByID: a.User.ID, ByName: svcDisplayName(a.User), Note: note}
	c.Handoffs = append(c.Handoffs, h)
	text := "Assigned to " + svcDisplayName(to)
	if c.AssigneeID != "" {
		text = fmt.Sprintf("Handed off from %s to %s", c.AssigneeName, svcDisplayName(to))
	}
	if note != "" {
		text += ": " + note
	}
	ev := s.svcEvent(a, "karma", "assigned", text, false)
	ev.From, ev.To = c.AssigneeName, svcDisplayName(to)
	c.AssigneeID, c.AssigneeName = to.ID, svcDisplayName(to)
	if c.Status == "new" {
		c.Status = "triaged"
		ev.Text += " (triaged)"
	}
	if err := svcAppendEvent(c, ev); err != nil {
		return svcAPIErr(err)
	}
	return nil
}

func svcReadNote(r *http.Request, max int, field string, required bool) (map[string]any, string, *apiError) {
	var in map[string]any
	if e := decodeJSON(r, &in); e != nil {
		return nil, "", e
	}
	s, _ := in[field].(string)
	s = strings.TrimSpace(s)
	if len([]rune(s)) > max || (required && len([]rune(s)) < 2) {
		return nil, "", errf(http.StatusUnprocessableEntity, "validation_failed", "%s: 2 to %d characters", field, max)
	}
	return in, s, nil
}

// POST /service/cases/{id}/assign {assignee_id, note}
func (s *Server) handleSvcAssignCase(w http.ResponseWriter, r *http.Request, p params, a *authCtx) *apiError {
	in, note, e := svcReadNote(r, 500, "note", false)
	if e != nil {
		return e
	}
	id, _ := in["assignee_id"].(string)
	to, ok := s.svcStaffUser(a.svcHomeOrg(), id)
	if !ok {
		return errf(http.StatusUnprocessableEntity, "validation_failed", "choose a member of your Karma team")
	}
	return s.svcMutateCase(w, a, p["id"], true, func(c *ServiceCase) *apiError { return s.svcAssign(a, c, to, note) })
}

// POST /service/cases/{id}/handoff {to_user_id, note}: the assignee hands the
// case to a colleague (managers may hand off any case).
func (s *Server) handleSvcHandoffCase(w http.ResponseWriter, r *http.Request, p params, a *authCtx) *apiError {
	in, note, e := svcReadNote(r, 500, "note", true)
	if e != nil {
		return e
	}
	id, _ := in["to_user_id"].(string)
	to, ok := s.svcStaffUser(a.svcHomeOrg(), id)
	if !ok {
		return errf(http.StatusUnprocessableEntity, "validation_failed", "choose a member of your Karma team")
	}
	return s.svcMutateCase(w, a, p["id"], false, func(c *ServiceCase) *apiError {
		if c.Status == "closed" {
			return errf(http.StatusConflict, "case_closed", "a closed case cannot be handed off")
		}
		return s.svcAssign(a, c, to, note)
	})
}

// POST /service/cases/{id}/status {status, note}
func (s *Server) handleSvcCaseStatus(w http.ResponseWriter, r *http.Request, p params, a *authCtx) *apiError {
	in, note, e := svcReadNote(r, 1000, "note", false)
	if e != nil {
		return e
	}
	to, _ := in["status"].(string)
	return s.svcMutateCase(w, a, p["id"], false, func(c *ServiceCase) *apiError {
		if !contains(caseNext[c.Status], to) {
			return &apiError{Status: http.StatusConflict, Code: "invalid_transition", Msg: fmt.Sprintf("a %s case cannot move to %s", statusLabels[c.Status], svcStatusLabel(to)),
				Extra: map[string]any{"allowed": caseNext[c.Status]}}
		}
		switch to {
		case "in_progress":
			if c.AssigneeID == "" {
				return errf(http.StatusConflict, "unassigned", "assign the case before work starts")
			}
		case "ready_for_review":
			if len(c.Attachments) == 0 {
				return errf(http.StatusConflict, "nothing_to_review", "attach the prepared bundle, return or notices pack before asking for review")
			}
		case "delivered":
			if svcEscalated(*c) {
				return errf(http.StatusConflict, "escalation_open", "an open escalation blocks delivery until it is resolved with evidence")
			}
			if len(c.Attachments) == 0 {
				return errf(http.StatusConflict, "nothing_to_deliver", "attach what is delivered first")
			}
			if !a.can("service.manage") {
				return errForbidden("service.manage")
			}
			if c.AssigneeID == a.User.ID {
				return errf(http.StatusConflict, "checker_required", "the internal check must be done by someone other than the person who prepared the case")
			}
		case "closed":
			if c.Status != "delivered" && c.Status != "waiting_client" && !a.can("service.manage") {
				return errForbidden("service.manage")
			}
			if c.Status != "delivered" && note == "" {
				return errf(http.StatusUnprocessableEntity, "note_required", "say why the case is closed without delivery")
			}
		case "triaged":
			if c.Status == "new" && !a.can("service.manage") {
				return errForbidden("service.manage")
			}
		}
		text := fmt.Sprintf("Status: %s → %s", statusLabels[c.Status], statusLabels[to])
		if note != "" {
			text += ". " + note
		}
		ev := s.svcEvent(a, "karma", "status", text, false)
		ev.From, ev.To = c.Status, to
		c.Status = to
		if to == "closed" {
			now := s.now()
			c.ClosedAt = &now
		}
		if err := svcAppendEvent(c, ev); err != nil {
			return svcAPIErr(err)
		}
		return nil
	})
}

func svcStatusLabel(s string) string {
	if l, ok := statusLabels[s]; ok {
		return l
	}
	if s == "" {
		return "—"
	}
	return s
}

// POST /service/cases/{id}/priority {priority}
func (s *Server) handleSvcCasePriority(w http.ResponseWriter, r *http.Request, p params, a *authCtx) *apiError {
	in, _, e := svcReadNote(r, 500, "note", false)
	if e != nil {
		return e
	}
	pr, _ := in["priority"].(string)
	d, ok := casePriorities[pr]
	if !ok {
		return errf(http.StatusUnprocessableEntity, "validation_failed", "priority must be urgent, high, normal or low")
	}
	return s.svcMutateCase(w, a, p["id"], true, func(c *ServiceCase) *apiError {
		ev := s.svcEvent(a, "karma", "priority", fmt.Sprintf("Priority %s → %s; service target now %s", c.Priority, pr, c.CreatedAt.Add(d).Format("02 Jan 2006 15:04 UTC")), true)
		ev.From, ev.To = c.Priority, pr
		c.Priority, c.DueAt = pr, c.CreatedAt.Add(d)
		return svcAPIErrOrNil(svcAppendEvent(c, ev))
	})
}

func svcAPIErrOrNil(err error) *apiError {
	if err == nil {
		return nil
	}
	return svcAPIErr(err)
}

// POST /service/cases/{id}/notes {text, internal}
func (s *Server) handleSvcCaseNote(w http.ResponseWriter, r *http.Request, p params, a *authCtx) *apiError {
	in, text, e := svcReadNote(r, maxCaseText, "text", true)
	if e != nil {
		return e
	}
	internal, _ := in["internal"].(bool)
	return s.svcMutateCase(w, a, p["id"], false, func(c *ServiceCase) *apiError {
		return svcAPIErrOrNil(svcAppendEvent(c, s.svcEvent(a, "karma", "note", text, internal)))
	})
}

// POST /service/cases/{id}/request-info {text}: asks the client; the case
// waits for the client's reply.
func (s *Server) handleSvcCaseRequestInfo(w http.ResponseWriter, r *http.Request, p params, a *authCtx) *apiError {
	_, text, e := svcReadNote(r, maxCaseText, "text", true)
	if e != nil {
		return e
	}
	return s.svcMutateCase(w, a, p["id"], false, func(c *ServiceCase) *apiError {
		if c.Status == "closed" || c.Status == "delivered" || c.Status == "new" {
			return errf(http.StatusConflict, "invalid_transition", "information can be requested while the case is triaged or being worked")
		}
		ev := s.svcEvent(a, "karma", "info_requested", text, false)
		ev.From, ev.To = c.Status, "waiting_client"
		c.Status = "waiting_client"
		return svcAPIErrOrNil(svcAppendEvent(c, ev))
	})
}

// POST /service/cases/{id}/escalate {level, reason}
func (s *Server) handleSvcCaseEscalate(w http.ResponseWriter, r *http.Request, p params, a *authCtx) *apiError {
	in, reason, e := svcReadNote(r, 1000, "reason", true)
	if e != nil {
		return e
	}
	level, _ := in["level"].(string)
	if _, ok := escalationLevels[level]; !ok {
		return errf(http.StatusUnprocessableEntity, "validation_failed", "level must be manager or policy_legal")
	}
	return s.svcMutateCase(w, a, p["id"], false, func(c *ServiceCase) *apiError {
		if svcEscalated(*c) {
			return errf(http.StatusConflict, "already_escalated", "the case already has an open escalation")
		}
		if c.Status == "closed" {
			return errf(http.StatusConflict, "case_closed", "a closed case cannot be escalated")
		}
		c.Escalation = &CaseEscalation{Level: level, Reason: reason, RaisedByID: a.User.ID, RaisedByName: svcDisplayName(a.User), RaisedAt: s.now()}
		return svcAPIErrOrNil(svcAppendEvent(c, s.svcEvent(a, "karma", "escalated", "Escalated to "+escalationLevels[level]+": "+reason+". Delivery is blocked until it is resolved.", true)))
	})
}

// POST /service/cases/{id}/escalation/resolve {resolution}
func (s *Server) handleSvcCaseResolveEscalation(w http.ResponseWriter, r *http.Request, p params, a *authCtx) *apiError {
	_, res, e := svcReadNote(r, 1000, "resolution", true)
	if e != nil {
		return e
	}
	return s.svcMutateCase(w, a, p["id"], true, func(c *ServiceCase) *apiError {
		if !svcEscalated(*c) {
			return errf(http.StatusConflict, "no_escalation", "the case has no open escalation")
		}
		now := s.now()
		c.Escalation.ResolvedAt, c.Escalation.ResolvedBy, c.Escalation.Resolution = &now, svcDisplayName(a.User), res
		return svcAPIErrOrNil(svcAppendEvent(c, s.svcEvent(a, "karma", "escalation_resolved", "Escalation resolved: "+res, true)))
	})
}

// POST /service/cases/{id}/attachments {kind, ref_id}: attaches an output the
// operator produced in the client workspace. It must exist in the client
// org, and the client's grant must be active.
func (s *Server) handleSvcCaseAttach(w http.ResponseWriter, r *http.Request, p params, a *authCtx) *apiError {
	var in struct {
		Kind  string `json:"kind"`
		RefID string `json:"ref_id"`
	}
	if e := decodeJSON(r, &in); e != nil {
		return e
	}
	c, e := s.svcKarmaCase(a, p["id"])
	if e != nil {
		return e
	}
	if _, ok := s.svcGrantFor(c); !ok {
		return errf(http.StatusForbidden, "no_active_grant", "the client's support access grant is not active; outputs can be attached only while it is")
	}
	at := CaseAttachment{ID: newID("att_"), Kind: in.Kind, RefID: in.RefID, AddedBy: svcDisplayName(a.User), AddedAt: s.now()}
	switch in.Kind {
	case "bundle":
		b, err := s.repo.Bundle(c.ClientOrgID, in.RefID)
		if err != nil {
			return errf(http.StatusUnprocessableEntity, "unknown_output", "no such bundle in the client's workspace")
		}
		if b.Status != "done" && b.Status != "partial" {
			return errf(http.StatusConflict, "not_finished", "the bundle has not finished generating")
		}
		at.Label = fmt.Sprintf("Register bundle %s (%d registers, %s)", b.ID, b.Total, b.Status)
		at.SHA256 = b.ZipSHA256
	case "return_generation":
		if !strings.HasPrefix(in.RefID, "ret_") || len(in.RefID) != 24 || !isLowerHex(in.RefID[4:]) {
			return errf(http.StatusUnprocessableEntity, "unknown_output", "no such return file in the client's workspace")
		}
		g, err := s.loadGeneration(c.ClientOrgID, in.RefID)
		if err != nil {
			return errf(http.StatusUnprocessableEntity, "unknown_output", "no such return file in the client's workspace")
		}
		at.Label = fmt.Sprintf("Return file %s for %s (%s)", g.Result.FormatTitle, g.Period, g.GenerationID)
		if len(g.Result.Files) > 0 {
			at.SHA256 = g.Result.Files[0].SHA256
		}
	case "workbench":
		d, err := s.repo.Draft(c.ClientOrgID, in.RefID)
		if err != nil || len(d.Generations) == 0 {
			return errf(http.StatusUnprocessableEntity, "unknown_output", "no generated workbench return with that id in the client's workspace")
		}
		g := d.Generations[len(d.Generations)-1]
		at.Label = fmt.Sprintf("%s (%s, version %d)", g.Name, d.Period, g.Version)
		at.SHA256 = g.SHA256
	default:
		return errf(http.StatusUnprocessableEntity, "validation_failed", "kind must be bundle, return_generation or workbench")
	}
	return s.svcMutateCase(w, a, p["id"], false, func(c *ServiceCase) *apiError {
		for _, x := range c.Attachments {
			if x.Kind == at.Kind && x.RefID == at.RefID && x.SHA256 == at.SHA256 {
				return errf(http.StatusConflict, "already_attached", "that output is already attached")
			}
		}
		if len(c.Attachments) >= 50 {
			return errf(http.StatusConflict, "too_many_attachments", "at most 50 outputs per case")
		}
		c.Attachments = append(c.Attachments, at)
		return svcAPIErrOrNil(svcAppendEvent(c, s.svcEvent(a, "karma", "attached", "Attached "+at.Label, false)))
	})
}

// POST /service/cases/bulk {ids, action: triage|assign|priority, assignee_id, priority}
func (s *Server) handleSvcBulkCases(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	var in struct {
		IDs        []string `json:"ids"`
		Action     string   `json:"action"`
		AssigneeID string   `json:"assignee_id"`
		Priority   string   `json:"priority"`
	}
	if e := decodeJSON(r, &in); e != nil {
		return e
	}
	if len(in.IDs) == 0 || len(in.IDs) > 100 {
		return errf(http.StatusUnprocessableEntity, "validation_failed", "choose 1 to 100 cases")
	}
	var to User
	switch in.Action {
	case "triage":
	case "assign":
		u, ok := s.svcStaffUser(a.svcHomeOrg(), in.AssigneeID)
		if !ok {
			return errf(http.StatusUnprocessableEntity, "validation_failed", "choose a member of your Karma team")
		}
		to = u
	case "priority":
		if _, ok := casePriorities[in.Priority]; !ok {
			return errf(http.StatusUnprocessableEntity, "validation_failed", "priority must be urgent, high, normal or low")
		}
	default:
		return errf(http.StatusUnprocessableEntity, "validation_failed", "action must be triage, assign or priority")
	}
	results := []map[string]any{}
	done := 0
	for _, id := range in.IDs {
		res := map[string]any{"id": id}
		if _, e := s.svcKarmaCase(a, id); e != nil {
			res["error"] = "not found"
			results = append(results, res)
			continue
		}
		_, err := s.repo.UpdateCase(id, func(c *ServiceCase) error {
			switch in.Action {
			case "triage":
				if c.Status != "new" {
					return errf(http.StatusConflict, "invalid_transition", "only new cases are triaged")
				}
				ev := s.svcEvent(a, "karma", "status", "Status: New → Triaged", false)
				ev.From, ev.To = "new", "triaged"
				c.Status = "triaged"
				return svcAppendEvent(c, ev)
			case "assign":
				if ae := s.svcAssign(a, c, to, ""); ae != nil {
					return ae
				}
			case "priority":
				ev := s.svcEvent(a, "karma", "priority", fmt.Sprintf("Priority %s → %s", c.Priority, in.Priority), true)
				c.Priority, c.DueAt = in.Priority, c.CreatedAt.Add(casePriorities[in.Priority])
				return svcAppendEvent(c, ev)
			}
			return nil
		})
		if err != nil {
			res["error"] = svcAPIErr(err).Msg
		} else {
			res["ok"] = true
			done++
		}
		results = append(results, res)
	}
	writeJSON(w, http.StatusOK, map[string]any{"done": done, "results": results})
	return nil
}

// registerServiceRoutes adds the managed-service routes (phase 2 C).
func (s *Server) registerServiceRoutes() {
	rt := s.router
	// client side
	rt.addCap("POST", "/service/requests", "service.request", s.handleSvcCreateServiceRequest)
	rt.addCap("GET", "/service/requests", "workspace.read", s.handleSvcListServiceRequests)
	rt.addCap("GET", "/service/requests/{id}", "workspace.read", s.handleSvcGetServiceRequest)
	rt.addCap("POST", "/service/requests/{id}/reply", "service.request", s.handleSvcReplyServiceRequest)
	// Karma side. Shared work routes need service.read and check
	// service.work (assignee) or service.manage in the handler.
	rt.addCap("GET", "/service/cases", "service.read", s.handleSvcListCases)
	rt.addCap("POST", "/service/cases/bulk", "service.manage", s.handleSvcBulkCases)
	rt.addCap("GET", "/service/cases/{id}", "service.read", s.handleSvcGetCase)
	rt.addCap("POST", "/service/cases/{id}/assign", "service.manage", s.handleSvcAssignCase)
	rt.addCap("POST", "/service/cases/{id}/priority", "service.manage", s.handleSvcCasePriority)
	rt.addCap("POST", "/service/cases/{id}/escalation/resolve", "service.manage", s.handleSvcCaseResolveEscalation)
	rt.addCap("POST", "/service/cases/{id}/status", "service.read", s.handleSvcCaseStatus)
	rt.addCap("POST", "/service/cases/{id}/notes", "service.read", s.handleSvcCaseNote)
	rt.addCap("POST", "/service/cases/{id}/request-info", "service.read", s.handleSvcCaseRequestInfo)
	rt.addCap("POST", "/service/cases/{id}/escalate", "service.read", s.handleSvcCaseEscalate)
	rt.addCap("POST", "/service/cases/{id}/handoff", "service.read", s.handleSvcHandoffCase)
	rt.addCap("POST", "/service/cases/{id}/attachments", "service.read", s.handleSvcCaseAttach)
	rt.addCap("GET", "/service/staff", "service.read", s.handleSvcServiceStaff)
	s.registerWorkbenchRoutes()
	s.registerReturnWorkspaceRoutes()
	s.registerOpsRoutes()
}

// svcPage reads ?limit= (1–200, default 100) and ?cursor= (an opaque offset
// returned as next_cursor) so every list endpoint of the managed service and
// workbench is paginated. The cursor is an offset because these lists are
// sorted in memory today; the PostgreSQL adapter replaces it with a keyset.
func svcPage(r *http.Request, n int) (from, to int, next string, e *apiError) {
	q := r.URL.Query()
	limit := 100
	if v := q.Get("limit"); v != "" {
		x, err := strconv.Atoi(v)
		if err != nil || x < 1 || x > 200 {
			return 0, 0, "", errf(http.StatusBadRequest, "bad_limit", "limit must be 1 to 200")
		}
		limit = x
	}
	if v := q.Get("cursor"); v != "" {
		x, err := strconv.Atoi(v)
		if err != nil || x < 0 || x > n {
			return 0, 0, "", errf(http.StatusBadRequest, "bad_cursor", "unknown cursor")
		}
		from = x
	}
	to = from + limit
	if to > n {
		to = n
	} else if to < n {
		next = strconv.Itoa(to)
	}
	return from, to, next, nil
}
