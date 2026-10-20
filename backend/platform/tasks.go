// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

// Tasks (workstream H): CL-TASK-01 tasks home (mine / all / overdue / by
// run), CL-TASK-02 task detail with comments and attachments, CL-TASK-03 SLA
// and escalations with in-app chasers. No email or SMS is ever sent.
// Tasks link to findings, missing facts, scope requests, returns,
// anomalies, records and recommendations.

import (
	"fmt"
	"net/http"
	"sort"
	"strings"
	"time"
)

// hTaskSLA is the SLA policy (days to due by severity) and the overdue rules.
var hTaskSLA = struct {
	Days          map[string]int `json:"days_by_severity"`
	DueSoonDays   int            `json:"due_soon_days"`
	EscalateAfter int            `json:"escalate_after_days_overdue"`
}{Days: map[string]int{"critical": 2, "high": 5, "medium": 10, "low": 20}, DueSoonDays: 1, EscalateAfter: 3}

var (
	hTaskTypes    = map[string]string{"data_gap": "Data gap", "mapping": "Mapping", "template": "Template", "audit_fix": "Audit fix", "return_evidence": "Return evidence", "scope": "Scope", "record_evidence": "Record evidence", "other": "Other"}
	hTaskStatuses = map[string]bool{"new": true, "in_progress": true, "waiting": true, "done": true}
	hTaskLinks    = map[string]bool{"finding": true, "missing_fact": true, "scope_request": true, "return": true, "anomaly": true, "record": true, "recommendation": true, "scope_item": true, "none": true}
)

type hTaskInput struct {
	Title      string       `json:"title"`
	Type       string       `json:"type"`
	Severity   string       `json:"severity"`
	LocationID string       `json:"location_id"`
	Period     string       `json:"period"`
	RunID      string       `json:"run_id"`
	Link       WorkTaskLink `json:"link"`
	OwnerID    string       `json:"owner_id"`
	DueDate    string       `json:"due_date"`
	Checklist  []string     `json:"checklist"`
	Summary    string       `json:"summary"`
}

func (s *Server) registerTaskRoutes() {
	rt := s.router
	rt.addCap("GET", "/tasks", "task.read", s.hHandleListTasks)
	rt.addCap("POST", "/tasks", "task.write", s.hHandleCreateTask)
	rt.addCap("GET", "/tasks/sla", "task.read", s.hHandleTaskSLA)
	rt.addCap("POST", "/tasks/sla/run", "task.write", s.hHandleRunSLA)
	rt.addCap("GET", "/tasks/chasers", "task.read", s.hHandleChasers)
	rt.addCap("POST", "/tasks/chasers/{id}/read", "task.read", s.hHandleChaserRead)
	rt.addCap("GET", "/tasks/{id}", "task.read", s.hHandleGetTask)
	rt.addCap("PATCH", "/tasks/{id}", "task.write", s.hHandleUpdateTask)
	rt.addCap("POST", "/tasks/{id}/comments", "task.write", s.hHandleTaskComment)
	rt.addCap("POST", "/tasks/{id}/attachments", "task.write", s.hHandleTaskAttachment)
}

func (s *Server) hMember(orgID, id string) (User, bool) {
	u, err := s.repo.UserByID(id)
	if err != nil || u.OrgID != orgID {
		return User{}, false
	}
	return u, true
}

// hCheckLink verifies that what a task links to exists in this org.
func (s *Server) hCheckLink(a *authCtx, l WorkTaskLink) *apiError {
	if !hTaskLinks[l.Type] {
		return errf(http.StatusBadRequest, "invalid_link", "link type must be one of finding, missing_fact, scope_request, return, anomaly, record, recommendation, scope_item or none")
	}
	bad := errf(http.StatusUnprocessableEntity, "unknown_link", "the linked %s was not found in this organisation", l.Type)
	switch l.Type {
	case "none", "recommendation":
		return nil
	case "finding":
		snaps, _ := s.repo.ListInsightScoreSnapshots(a.Org.ID)
		for _, sn := range snaps {
			for _, f := range sn.Findings {
				if f.Key == l.ID && (f.LocationID == "" || a.inScope(f.LocationID)) {
					return nil
				}
			}
		}
		return bad
	case "missing_fact":
		bid, _, _ := strings.Cut(l.ID, "|")
		if b, err := s.repo.Bundle(a.Org.ID, bid); err == nil && bundleInScope(a, b) {
			return nil
		}
		return bad
	case "scope_request":
		if c, err := s.repo.ScopeRequest(a.Org.ID, l.ID); err == nil && a.inScope(c.LocationID) {
			return nil
		}
		return bad
	case "return":
		if it, _ := s.findReturn(a, l.ID); it != nil {
			return nil
		}
		return bad
	case "anomaly":
		rid, _, _ := strings.Cut(l.ID, "|")
		if _, err := s.repo.InsightAnomalyReport(a.Org.ID, rid); err == nil {
			return nil
		}
		return bad
	case "record", "scope_item":
		if _, _, e := s.hFindScopeItem(a, l.ID); e == nil {
			return nil
		}
		return bad
	}
	return bad
}

func (s *Server) hNewTask(a *authCtx, in hTaskInput) (WorkTask, *apiError) {
	t, e := s.hBuildTask(a, in)
	if e != nil {
		return WorkTask{}, e
	}
	if err := s.repo.PutWorkTask(t); err != nil {
		return WorkTask{}, repoErr(err)
	}
	return t, nil
}

// hBuildTask validates a new task and fills its defaults without saving it
// (the bulk task import saves many in one batch, bulk_kinds_work.go).
func (s *Server) hBuildTask(a *authCtx, in hTaskInput) (WorkTask, *apiError) {
	in.Title, in.Summary = strings.TrimSpace(in.Title), strings.TrimSpace(in.Summary)
	if in.Title == "" || len(in.Title) > 200 {
		return WorkTask{}, errf(http.StatusBadRequest, "title_required", "a title is required (at most 200 characters)")
	}
	if len(in.Summary) > 2000 || len(in.Checklist) > 20 {
		return WorkTask{}, errf(http.StatusBadRequest, "too_long", "summary ≤ 2000 characters, at most 20 checklist items")
	}
	if in.Type == "" {
		in.Type = "other"
	}
	if _, ok := hTaskTypes[in.Type]; !ok {
		return WorkTask{}, errf(http.StatusBadRequest, "invalid_type", "unknown task type")
	}
	if in.Severity == "" {
		in.Severity = "medium"
	}
	days, ok := s.kTaskSLA(a.Org.ID).Days[in.Severity] // workstream K: tasks.sla_days (settings.go)
	if !ok {
		return WorkTask{}, errf(http.StatusBadRequest, "invalid_severity", "severity must be critical, high, medium or low")
	}
	if in.LocationID != "" {
		if _, err := s.repo.Location(a.Org.ID, in.LocationID); err != nil {
			return WorkTask{}, errNotFoundAPI
		}
		if !a.inScope(in.LocationID) {
			return WorkTask{}, errOutOfScope
		}
	} else if a.scoped() {
		return WorkTask{}, errf(http.StatusBadRequest, "location_required", "choose one of your locations")
	}
	if in.Period != "" && !validPeriod(in.Period) {
		return WorkTask{}, errf(http.StatusBadRequest, "invalid_period", "period must be YYYY-MM")
	}
	if in.Link.Type == "" {
		in.Link.Type = "none"
	}
	if e := s.hCheckLink(a, in.Link); e != nil {
		return WorkTask{}, e
	}
	if in.DueDate == "" {
		in.DueDate = s.now().AddDate(0, 0, days).Format("2006-01-02")
	} else if !validDate(in.DueDate) {
		return WorkTask{}, errf(http.StatusBadRequest, "invalid_date", "due_date must be YYYY-MM-DD")
	}
	owner := a.User
	if in.OwnerID != "" {
		u, ok := s.hMember(a.Org.ID, in.OwnerID)
		if !ok {
			return WorkTask{}, errf(http.StatusUnprocessableEntity, "unknown_owner", "the owner must be a member of this organisation")
		}
		owner = u
	}
	now := s.now()
	cl := []string{}
	for _, c := range in.Checklist {
		if c = strings.TrimSpace(c); c != "" {
			cl = append(cl, truncate(c, 200))
		}
	}
	t := WorkTask{ID: newID("tsk_"), OrgID: a.Org.ID, Title: in.Title, Type: in.Type, Severity: in.Severity, Status: "new", LocationID: in.LocationID,
		Period: in.Period, RunID: in.RunID, Link: in.Link, Checklist: cl, Summary: in.Summary, OwnerID: owner.ID, OwnerName: owner.Name, DueDate: in.DueDate,
		SLADays: days, Comments: []WorkTaskComment{}, Attachments: []string{}, CreatedBy: a.User.ID, CreatedAt: now, UpdatedAt: now,
		History: []ScopeHistoryEntry{{At: now, By: a.User.ID, ByName: a.User.Name, Action: "created", Note: "owner " + owner.Name + ", due " + in.DueDate}}}
	return t, nil
}

func (s *Server) hHandleCreateTask(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	var in hTaskInput
	if e := decodeJSON(r, &in); e != nil {
		return e
	}
	t, e := s.hNewTask(a, in)
	if e != nil {
		return e
	}
	writeJSON(w, http.StatusCreated, hTaskView(t, s.now()))
	return nil
}

func hTaskView(t WorkTask, now time.Time) map[string]any {
	today := now.Format("2006-01-02")
	overdue := t.Status != "done" && t.DueDate < today
	days := 0
	if overdue {
		d, _ := time.Parse("2006-01-02", t.DueDate)
		days = int(now.Sub(d).Hours() / 24)
	}
	return map[string]any{"task": t, "overdue": overdue, "days_overdue": days}
}

func (s *Server) hVisibleTasks(a *authCtx) ([]WorkTask, *apiError) {
	list, err := s.repo.ListWorkTasks(a.Org.ID)
	if err != nil {
		return nil, repoErr(err)
	}
	out := []WorkTask{}
	for _, t := range list {
		if t.LocationID == "" && a.scoped() && t.OwnerID != a.User.ID {
			continue
		}
		if t.LocationID != "" && !a.inScope(t.LocationID) {
			continue
		}
		out = append(out, t)
	}
	return out, nil
}

func (s *Server) hHandleListTasks(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	limit, offset, e := hPageParams(r)
	if e != nil {
		return e
	}
	s.hSweepSLA(a.Org.ID)
	list, e := s.hVisibleTasks(a)
	if e != nil {
		return e
	}
	q := r.URL.Query()
	view := q.Get("view")
	now := s.now()
	items := []map[string]any{}
	counts := map[string]int{}
	byRun := map[string]int{}
	for _, t := range list {
		v := hTaskView(t, now)
		if t.OwnerID == a.User.ID && t.Status != "done" {
			counts["mine"]++
		}
		if v["overdue"].(bool) {
			counts["overdue"]++
		}
		if t.Status != "done" {
			counts["open"]++
		}
		if t.RunID != "" {
			byRun[t.RunID]++
		}
		switch view {
		case "mine":
			if t.OwnerID != a.User.ID {
				continue
			}
		case "overdue":
			if !v["overdue"].(bool) {
				continue
			}
		case "by_run":
			if t.RunID == "" {
				continue
			}
		}
		if st := q.Get("status"); st != "" && t.Status != st {
			continue
		}
		if rid := q.Get("run_id"); rid != "" && t.RunID != rid {
			continue
		}
		items = append(items, v)
	}
	counts["all"] = len(list)
	members := []map[string]string{}
	if us, err := s.repo.ListUsers(a.Org.ID); err == nil {
		for _, u := range us {
			members = append(members, map[string]string{"id": u.ID, "name": u.Name})
		}
	}
	page, next := hPage(items, limit, offset)
	writeJSON(w, http.StatusOK, map[string]any{"items": page, "next_offset": next, "total": len(items), "counts": counts, "by_run": byRun, "types": hTaskTypes, "members": members, "me": a.User.ID})
	return nil
}

func (s *Server) hTaskFor(a *authCtx, id string) (WorkTask, *apiError) {
	t, err := s.repo.WorkTask(a.Org.ID, id)
	if err != nil {
		return t, errNotFoundAPI
	}
	if (t.LocationID != "" && !a.inScope(t.LocationID)) || (t.LocationID == "" && a.scoped() && t.OwnerID != a.User.ID) {
		return t, errNotFoundAPI
	}
	return t, nil
}

func (s *Server) hHandleGetTask(w http.ResponseWriter, r *http.Request, p params, a *authCtx) *apiError {
	s.hSweepSLA(a.Org.ID)
	t, e := s.hTaskFor(a, p["id"])
	if e != nil {
		return e
	}
	v := hTaskView(t, s.now())
	atts := []RecordEvidence{}
	if len(t.Attachments) > 0 {
		all, err := s.repo.ListRecordEvidence(a.Org.ID)
		if err != nil {
			return repoErr(err)
		}
		for _, ev := range all {
			if contains(t.Attachments, ev.ID) {
				atts = append(atts, ev)
			}
		}
	}
	v["attachments"] = atts
	v["can_close"] = t.OwnerID == a.User.ID || a.can("task.manage")
	members := []map[string]string{}
	if us, err := s.repo.ListUsers(a.Org.ID); err == nil {
		for _, u := range us {
			members = append(members, map[string]string{"id": u.ID, "name": u.Name})
		}
	}
	v["members"] = members
	writeJSON(w, http.StatusOK, v)
	return nil
}

func (s *Server) hHandleUpdateTask(w http.ResponseWriter, r *http.Request, p params, a *authCtx) *apiError {
	var in struct {
		Status  *string `json:"status"`
		OwnerID *string `json:"owner_id"`
		DueDate *string `json:"due_date"`
		Note    string  `json:"note"`
	}
	if e := decodeJSON(r, &in); e != nil {
		return e
	}
	t, e := s.hTaskFor(a, p["id"])
	if e != nil {
		return e
	}
	isOwner := t.OwnerID == a.User.ID
	if in.Status != nil {
		if !hTaskStatuses[*in.Status] {
			return errf(http.StatusBadRequest, "invalid_status", "status must be new, in_progress, waiting or done")
		}
		if (*in.Status == "done" || t.Status == "done") && !isOwner && !a.can("task.manage") {
			return errf(http.StatusForbidden, "not_owner", "Only owner or admin can close this task.")
		}
	}
	if (in.OwnerID != nil || in.DueDate != nil) && !isOwner && !a.can("task.manage") && t.CreatedBy != a.User.ID {
		return errf(http.StatusForbidden, "not_owner", "only the owner, the creator or an administrator can reassign or reschedule")
	}
	var newOwner User
	if in.OwnerID != nil {
		u, ok := s.hMember(a.Org.ID, *in.OwnerID)
		if !ok {
			return errf(http.StatusUnprocessableEntity, "unknown_owner", "the owner must be a member of this organisation")
		}
		newOwner = u
	}
	if in.DueDate != nil && !validDate(*in.DueDate) {
		return errf(http.StatusBadRequest, "invalid_date", "due_date must be YYYY-MM-DD")
	}
	now := s.now()
	t, err := s.repo.UpdateWorkTask(a.Org.ID, t.ID, func(x *WorkTask) error {
		h := ScopeHistoryEntry{At: now, By: a.User.ID, ByName: a.User.Name, Note: strings.TrimSpace(in.Note)}
		if in.Status != nil && *in.Status != x.Status {
			h.Action = "status " + x.Status + " → " + *in.Status
			x.Status = *in.Status
			if x.Status == "done" {
				x.DoneAt = &now
			} else {
				x.DoneAt = nil
			}
			x.History = append(x.History, h)
		}
		if in.OwnerID != nil && newOwner.ID != x.OwnerID {
			h.Action = "owner " + x.OwnerName + " → " + newOwner.Name
			x.OwnerID, x.OwnerName, x.Escalation = newOwner.ID, newOwner.Name, 0
			x.History = append(x.History, h)
		}
		if in.DueDate != nil && *in.DueDate != x.DueDate {
			h.Action = "due " + x.DueDate + " → " + *in.DueDate
			x.DueDate, x.Escalation = *in.DueDate, 0
			x.History = append(x.History, h)
		}
		x.UpdatedAt = now
		return nil
	})
	if err != nil {
		return repoErr(err)
	}
	writeJSON(w, http.StatusOK, hTaskView(t, now))
	return nil
}

func (s *Server) hHandleTaskComment(w http.ResponseWriter, r *http.Request, p params, a *authCtx) *apiError {
	var in struct {
		Text string `json:"text"`
	}
	if e := decodeJSON(r, &in); e != nil {
		return e
	}
	in.Text = strings.TrimSpace(in.Text)
	if in.Text == "" || len(in.Text) > 2000 {
		return errf(http.StatusBadRequest, "text_required", "a comment needs text (at most 2000 characters)")
	}
	t, e := s.hTaskFor(a, p["id"])
	if e != nil {
		return e
	}
	now := s.now()
	t, err := s.repo.UpdateWorkTask(a.Org.ID, t.ID, func(x *WorkTask) error {
		if len(x.Comments) >= 500 {
			return ErrConflict
		}
		x.Comments = append(x.Comments, WorkTaskComment{ID: newID("tcm_"), By: a.User.ID, ByName: a.User.Name, At: now, Text: in.Text})
		x.UpdatedAt = now
		return nil
	})
	if err != nil {
		return repoErr(err)
	}
	writeJSON(w, http.StatusCreated, hTaskView(t, now))
	return nil
}

func (s *Server) hHandleTaskAttachment(w http.ResponseWriter, r *http.Request, p params, a *authCtx) *apiError {
	var in struct {
		EvidenceID string `json:"evidence_id"`
	}
	if e := decodeJSON(r, &in); e != nil {
		return e
	}
	t, e := s.hTaskFor(a, p["id"])
	if e != nil {
		return e
	}
	if e := s.hCheckEvidenceRef(a, in.EvidenceID); e != nil || in.EvidenceID == "" {
		if e == nil {
			e = errf(http.StatusBadRequest, "evidence_required", "upload the file first and send its evidence_id")
		}
		return e
	}
	now := s.now()
	t, err := s.repo.UpdateWorkTask(a.Org.ID, t.ID, func(x *WorkTask) error {
		if !contains(x.Attachments, in.EvidenceID) {
			x.Attachments = append(x.Attachments, in.EvidenceID)
			x.History = append(x.History, ScopeHistoryEntry{At: now, By: a.User.ID, ByName: a.User.Name, Action: "attachment added", Note: in.EvidenceID})
		}
		x.UpdatedAt = now
		return nil
	})
	if err != nil {
		return repoErr(err)
	}
	writeJSON(w, http.StatusOK, hTaskView(t, now))
	return nil
}

// ---------- SLA sweep and chasers ----------

// hSweepSLA sends in-app chasers and escalates overdue tasks. It is
// idempotent per task, user, kind and day.
func (s *Server) hSweepSLA(orgID string) map[string]int {
	out := map[string]int{}
	list, err := s.repo.ListWorkTasks(orgID)
	if err != nil {
		return out
	}
	now := s.now()
	today := now.Format("2006-01-02")
	sla := s.kTaskSLA(orgID) // workstream K: tasks.* settings (settings.go)
	soon := now.AddDate(0, 0, sla.DueSoonDays).Format("2006-01-02")
	var admins []User
	if us, err := s.repo.ListUsers(orgID); err == nil {
		org, _ := s.repo.Org(orgID)
		for _, u := range us {
			if d, ok := effectiveRole(u, org.Kind); ok && d.Admin {
				admins = append(admins, u)
			}
		}
	}
	send := func(t WorkTask, uid, kind string, level int, msg string) {
		ok, _ := s.repo.AddTaskChaser(TaskChaser{ID: newID("chs_"), OrgID: orgID, TaskID: t.ID, UserID: uid, Level: level, Kind: kind, Message: msg, Day: today, At: now})
		if ok {
			out[kind]++
		}
	}
	for _, t := range list {
		if t.Status == "done" {
			continue
		}
		switch {
		case t.DueDate < today:
			d, _ := time.Parse("2006-01-02", t.DueDate)
			late := int(now.Sub(d).Hours() / 24)
			send(t, t.OwnerID, "overdue", 1, fmt.Sprintf("Overdue by %d day(s): %s (due %s)", late, t.Title, t.DueDate))
			level := 1
			if late >= sla.EscalateAfter {
				level = 2
				for _, ad := range admins {
					if ad.ID != t.OwnerID {
						send(t, ad.ID, "escalated", 2, fmt.Sprintf("Escalated: %s is %d day(s) overdue (owner %s)", t.Title, late, t.OwnerName))
					}
				}
			}
			if t.Escalation < level {
				_, _ = s.repo.UpdateWorkTask(orgID, t.ID, func(x *WorkTask) error {
					x.Escalation = level
					x.History = append(x.History, ScopeHistoryEntry{At: now, By: "system", ByName: "SLA", Action: map[int]string{1: "chaser sent (overdue)", 2: "escalated to administrators"}[level]})
					return nil
				})
			}
		case t.DueDate <= soon:
			send(t, t.OwnerID, "due_soon", 0, fmt.Sprintf("Due %s: %s", t.DueDate, t.Title))
		}
	}
	return out
}

func (s *Server) hHandleRunSLA(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	writeJSON(w, http.StatusOK, map[string]any{"sent": s.hSweepSLA(a.Org.ID)})
	return nil
}

func (s *Server) hHandleTaskSLA(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	s.hSweepSLA(a.Org.ID)
	list, e := s.hVisibleTasks(a)
	if e != nil {
		return e
	}
	now := s.now()
	rows := []map[string]any{}
	for _, t := range list {
		v := hTaskView(t, now)
		if t.Status != "done" && (v["overdue"].(bool) || t.Escalation > 0 || t.DueDate <= now.AddDate(0, 0, s.kTaskSLA(a.Org.ID).DueSoonDays).Format("2006-01-02")) {
			rows = append(rows, v)
		}
	}
	sort.Slice(rows, func(i, j int) bool {
		return rows[i]["task"].(WorkTask).DueDate < rows[j]["task"].(WorkTask).DueDate
	})
	ch, _ := s.repo.ListTaskChasers(a.Org.ID)
	hist := []TaskChaser{}
	for _, c := range ch {
		if len(hist) < 100 {
			hist = append(hist, c)
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"policy": s.kTaskSLA(a.Org.ID), "attention": rows, "chasers": hist,
		"note": "Chasers are in-app only: no email or SMS is sent."})
	return nil
}

func (s *Server) hHandleChasers(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	s.hSweepSLA(a.Org.ID)
	ch, err := s.repo.ListTaskChasers(a.Org.ID)
	if err != nil {
		return repoErr(err)
	}
	mine := []TaskChaser{}
	unread := 0
	for _, c := range ch {
		if c.UserID == a.User.ID {
			mine = append(mine, c)
			if c.ReadAt == nil {
				unread++
			}
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": mine, "unread": unread})
	return nil
}

func (s *Server) hHandleChaserRead(w http.ResponseWriter, r *http.Request, p params, a *authCtx) *apiError {
	if err := s.repo.MarkTaskChaserRead(a.Org.ID, a.User.ID, p["id"], s.now()); err != nil {
		return repoErr(err)
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
	return nil
}

// hAutoCloseTasks closes finding tasks whose finding is gone from a fresh
// snapshot of the same period (the auto-close rule of CL-TASK-01).
func (s *Server) hAutoCloseTasks(a *authCtx, snaps []InsightScoreSnapshot) {
	tasks, err := s.repo.ListWorkTasks(a.Org.ID)
	if err != nil {
		return
	}
	now := s.now()
	for _, sn := range snaps {
		present := map[string]bool{}
		for _, f := range sn.Findings {
			present[f.Key] = true
		}
		for _, t := range tasks {
			if t.Status == "done" || t.Link.Type != "finding" || t.Period != sn.Period || present[t.Link.ID] {
				continue
			}
			_, _ = s.repo.UpdateWorkTask(a.Org.ID, t.ID, func(x *WorkTask) error {
				x.Status, x.DoneAt, x.UpdatedAt = "done", &now, now
				x.History = append(x.History, ScopeHistoryEntry{At: now, By: "system", ByName: "Checks", Action: "auto-closed", Note: "the finding is no longer present in score snapshot " + sn.ID})
				return nil
			})
		}
	}
}
