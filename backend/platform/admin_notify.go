// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

// Notifications centre, activity log, admin dashboard and change log (phase
// 2, workstream E; owner sitemap CL-NTF-01, CL-ACT-01, ADM-DASH-01,
// ADM-AUD-01). Notifications are in-app only: nothing is emailed or texted.

import (
	"fmt"
	"net/http"
	"sort"
	"strings"
	"time"
)

// Notification is one in-app message to an org's members.
type Notification struct {
	ID        string          `json:"id"`
	OrgID     string          `json:"org_id"`
	Kind      string          `json:"kind"` // system | ops | billing
	Title     string          `json:"title"`
	Body      string          `json:"body,omitempty"`
	Link      string          `json:"link,omitempty"` // same-app path
	CreatedAt time.Time       `json:"created_at"`
	ReadBy    map[string]bool `json:"read_by,omitempty"`
	// UserIDs limits the notification to these members (phase 2 N:
	// reminders by role); empty means every member of the org.
	UserIDs []string `json:"user_ids,omitempty"`
}

const notifyMaxPerOrg = 200

// notify stores an in-app notification for every member of orgID.
func (s *Server) notify(orgID, kind, title, body, link string) {
	if orgID == "" {
		return
	}
	if !strings.HasPrefix(link, "/records/") && !strings.HasPrefix(link, "/myspace/") {
		link = ""
	}
	n := Notification{ID: newID("ntf_"), OrgID: orgID, Kind: kind, Title: truncate(title, 160), Body: truncate(body, 400), Link: link, CreatedAt: s.now()}
	_ = s.repo.AdminMutate(func(st *adminState) error {
		l := append(st.Notifications[orgID], n)
		if len(l) > notifyMaxPerOrg {
			l = l[len(l)-notifyMaxPerOrg:]
		}
		st.Notifications[orgID] = l
		return nil
	})
}

// notifyAll sends a system notification to every org (operations notices).
func (s *Server) notifyAll(kind, title, body string) {
	orgs, err := s.repo.ListOrgs()
	if err != nil {
		return
	}
	for _, o := range orgs {
		s.notify(o.ID, kind, title, body, "")
	}
}

// GET /notifications?kind=&unread=1
func (s *Server) handleNotifications(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	kind := r.URL.Query().Get("kind")
	if kind != "" && !contains([]string{"system", "ops", "billing", "reminder"}, kind) { // phase 2 N: reminder
		return errf(http.StatusBadRequest, "invalid_kind", "kind is system, ops, billing or reminder")
	}
	unreadOnly := r.URL.Query().Get("unread") == "1"
	var all []Notification
	_ = s.repo.AdminRead(func(st *adminState) { all = st.Notifications[a.Org.ID] })
	items := []map[string]any{}
	unread := map[string]int{}
	for i := len(all) - 1; i >= 0; i-- {
		n := all[i]
		if len(n.UserIDs) > 0 && !contains(n.UserIDs, a.User.ID) { // phase 2 N: addressed reminders
			continue
		}
		read := n.ReadBy[a.User.ID]
		if !read {
			unread[n.Kind]++
			unread["all"]++
		}
		if (kind != "" && n.Kind != kind) || (unreadOnly && read) {
			continue
		}
		items = append(items, map[string]any{"id": n.ID, "kind": n.Kind, "title": n.Title, "body": n.Body, "link": n.Link, "created_at": n.CreatedAt, "read": read})
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items, "unread": unread, "channel": "in-app only: nothing is emailed or texted in this build"})
	return nil
}

// POST /notifications/read {ids: [...]} or {all: true}
func (s *Server) handleNotificationsRead(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	var req struct {
		IDs []string `json:"ids"`
		All bool     `json:"all"`
	}
	if e := decodeJSON(r, &req); e != nil {
		return e
	}
	if !req.All && (len(req.IDs) == 0 || len(req.IDs) > notifyMaxPerOrg) {
		return errf(http.StatusUnprocessableEntity, "validation_failed", "name the notifications to mark read, or all")
	}
	n := 0
	err := s.repo.AdminMutate(func(st *adminState) error {
		l := st.Notifications[a.Org.ID]
		for i := range l {
			if req.All || contains(req.IDs, l[i].ID) {
				if l[i].ReadBy == nil {
					l[i].ReadBy = map[string]bool{}
				}
				if !l[i].ReadBy[a.User.ID] {
					l[i].ReadBy[a.User.ID] = true
					n++
				}
			}
		}
		st.Notifications[a.Org.ID] = l
		return nil
	})
	if err != nil {
		return repoErr(err)
	}
	writeJSON(w, http.StatusOK, map[string]any{"marked": n})
	return nil
}

// ---------- activity log (CL-ACT-01) ----------

// activityRouteSummaries turn route patterns into plain sentences.
var activityRouteSummaries = map[string]string{
	"POST /auth/login":                          "Signed in",
	"POST /auth/register":                       "Created the account",
	"POST /auth/logout":                         "Signed out",
	"POST /datasets/sample":                     "Loaded the synthetic demo data",
	"POST /datasets/upload":                     "Uploaded a dataset",
	"POST /bundles":                             "Started generating a register pack",
	"POST /locations":                           "Added a location",
	"PUT /locations/{id}":                       "Changed a location",
	"DELETE /locations/{id}":                    "Removed a location",
	"POST /members":                             "Added a person",
	"PATCH /members/{id}":                       "Changed a person's role",
	"DELETE /members/{id}":                      "Removed a person",
	"POST /checkout":                            "Bought a plan (TEST MODE)",
	"POST /billing/credits/checkout":            "Bought credits or a credits plan (TEST MODE)",
	"PUT /billing/settings":                     "Changed billing settings",
	"POST /returns/{id}/status":                 "Recorded filing status of a return",
	"POST /returns/{id}/generate":               "Generated a return file",
	"POST /validations":                         "Ran validation checks",
	"POST /support/grants":                      "Granted support access",
	"POST /support/grants/{id}/revoke":          "Revoked support access",
	"POST /privacy/export":                      "Exported the organisation's data",
	"POST /privacy/delete-requests":             "Requested deletion of the organisation's data",
	"POST /privacy/delete-requests/{id}/cancel": "Cancelled the data deletion request",
	"PUT /privacy/retention":                    "Changed retention settings",
	"POST /notices/packs":                       "Generated a notices pack",
	"PUT /locations/{id}/notice-data":           "Changed notice data",
	"GET /bundles/{id}/download.zip":            "Downloaded a register pack",
}

func activitySummary(e AuditEntry) string {
	if e.Action != "" {
		switch e.Action {
		case "privacy.delete_executed":
			return "Organisation data deleted after the 7-day hold (system)"
		case "retention.deleted":
			return "Removed by the retention schedule (system)"
		case "privacy.hold_placed":
			return "Legal hold placed by the platform"
		case "privacy.hold_released":
			return "Legal hold released by the platform"
		}
		return e.Action
	}
	s, ok := activityRouteSummaries[e.Method+" "+e.Route]
	if !ok {
		if e.Method == "GET" {
			s = "Viewed " + e.Route
		} else {
			s = adminTitleWord(strings.ToLower(e.Method)) + " " + e.Route
		}
	}
	if e.Status >= 400 {
		s += fmt.Sprintf(" — refused (%d %s)", e.Status, e.ErrorCode)
	}
	if e.GrantID != "" {
		s += " · support access under grant"
	}
	return s
}

// GET /activity?mine=1&q=&from=&to= — the org's audit trail in plain words.
// Administrators and auditors see everyone; other roles see their own.
func (s *Server) handleActivity(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	f, e := s.parseAuditFilter(a, r)
	if e != nil {
		return e
	}
	f.orgs = []string{a.Org.ID}
	all := a.can("audit.read") || a.Role.ID == "auditor"
	mine := !all || r.URL.Query().Get("mine") == "1"
	if mine {
		f.limit = 5000
	}
	items, more, _ := s.queryAudit(f)
	out := []map[string]any{}
	for _, x := range items {
		if mine && x.ActorID != a.User.ID {
			continue
		}
		out = append(out, map[string]any{"time": x.Time, "actor": x.ActorEmail, "actor_role": x.ActorRole, "summary": activitySummary(x),
			"subject_id": x.SubjectID, "status": x.Status, "grant_id": x.GrantID, "request_id": x.RequestID})
		if len(out) >= 200 {
			more = true
			break
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": out, "more": more, "scope": map[bool]string{true: "mine", false: "organisation"}[mine], "can_see_all": all})
	return nil
}

// ---------- admin dashboard (ADM-DASH-01) ----------

// GET /admin/dashboard
func (s *Server) handleAdminDashboard(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	if e := adminPlatformOnly(a); e != nil {
		return e
	}
	now := s.now()
	// library coverage
	acts, states := map[string]bool{}, map[string]bool{}
	noColumns, unbound := []map[string]string{}, 0
	entries := s.lib.All()
	for _, en := range entries {
		acts[en.ActCode] = true
		states[en.State] = true
		if len(en.Columns) == 0 {
			noColumns = append(noColumns, map[string]string{"id": en.ID, "title": en.Title, "state": en.State})
		}
		for _, c := range en.Columns {
			if c.Binding == "" {
				unbound++
			}
		}
	}
	// tenants and people
	orgs, _ := s.repo.ListOrgs()
	kinds := map[string]int{}
	users := 0
	for _, o := range orgs {
		kinds[o.Kind]++
		us, _ := s.repo.ListUsers(o.ID)
		users += len(us)
	}
	// releases (workstream D)
	pending := []map[string]any{}
	published := 0
	s.repo.GovRead(func(g *govState) {
		for _, rl := range g.Releases {
			switch rl.Status {
			case "published":
				published++
			case "draft", "in_review", "changes_requested", "approved":
				pending = append(pending, map[string]any{"id": rl.ID, "title": rl.Title, "status": rl.Status, "maker": rl.MakerName, "updated_at": rl.UpdatedAt, "items": len(rl.Items)})
			}
		}
	})
	sort.Slice(pending, func(i, j int) bool {
		return pending[i]["updated_at"].(time.Time).After(pending[j]["updated_at"].(time.Time))
	})
	// operations
	active, failed24 := 0, 0
	if bs, err := s.repo.ListBundlesByStatus("queued", "running", "failed", "partial"); err == nil {
		for _, b := range bs {
			if b.Status == "queued" || b.Status == "running" {
				active++
			} else if now.Sub(b.CreatedAt) < 24*time.Hour {
				failed24 += b.Failed
			}
		}
	}
	// privacy, grants, configs
	var pendingDeletes, holds, activeGrants int
	configs := map[string]any{}
	_ = s.repo.AdminRead(func(st *adminState) {
		for _, d := range st.DeleteRequests {
			if d.Status == "pending" {
				pendingDeletes++
			}
		}
		for _, r := range st.Retention {
			if r.LegalHold {
				holds++
			}
		}
		for _, g := range st.Grants {
			if g.Status(now) == "active" {
				activeGrants++
			}
		}
		for _, k := range []string{"content", "pricing", "invoice", "tours"} {
			p, ok := configLatestPublished(st.Configs[k])
			_, _, draft := configCurrentDraft(st.Configs[k])
			v := 0
			if ok {
				v = p.Version
			}
			configs[k] = map[string]any{"published_version": v, "draft": draft}
		}
	})
	// audit chain of the current month
	month := now.Format("2006-01")
	chainOK, files := true, 0
	for _, org := range s.auditLog().orgs() {
		for _, m := range s.auditLog().months(org) {
			if m == month {
				files++
				if !s.auditLog().verify(org, m).OK {
					chainOK = false
				}
			}
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"generated_at": now,
		"coverage":          map[string]any{"formats": len(entries), "acts": len(acts), "states": len(states), "unbound_columns": unbound},
		"missing_templates": noColumns,
		"releases":          map[string]any{"pending": pending, "published": published},
		"tenants":           map[string]any{"by_kind": kinds, "users": users},
		"operations":        map[string]any{"active_jobs": active, "failed_items_24h": failed24, "intake": s.opsState()},
		"privacy":           map[string]any{"pending_delete_requests": pendingDeletes, "legal_holds": holds, "active_support_grants": activeGrants},
		"configs":           configs,
		"audit":             map[string]any{"month": month, "files": files, "chain_ok": chainOK},
		"note":              "Missing templates are library formats with no printable columns; the owner's 404-obligation tracker is compared in the governance screens."})
	return nil
}

// ---------- change log (ADM-AUD-01) ----------

// GET /admin/changes — configuration versions (CMS, pricing, invoice),
// governance releases and platform settings changes, newest first.
func (s *Server) handleChangeLog(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	if e := adminPlatformOnly(a); e != nil {
		return e
	}
	type change struct {
		At       time.Time `json:"at"`
		Area     string    `json:"area"`
		What     string    `json:"what"`
		By       string    `json:"by"`
		Status   string    `json:"status"`
		Kind     string    `json:"kind,omitempty"`
		Version  int       `json:"version,omitempty"`
		Rollback bool      `json:"can_rollback"`
		Link     string    `json:"link,omitempty"`
	}
	writeCap := map[string]string{"content": "content.write", "pricing": "pricing.write", "invoice": "billing.manage_platform", "tours": "tours.write"}
	area := map[string]string{"content": "CMS copy", "pricing": "Pricing and credits", "invoice": "Invoice configuration", "tours": "Guided tours"}
	link := map[string]string{"content": "/records/workspace/admin/content", "pricing": "/records/workspace/admin/pricing", "invoice": "/records/workspace/admin/invoices", "tours": "/records/workspace/admin/tours"}
	var out []change
	_ = s.repo.AdminRead(func(st *adminState) {
		for _, k := range []string{"content", "pricing", "invoice", "tours"} {
			for _, v := range st.Configs[k] {
				at, by := v.UpdatedAt, v.UpdatedBy
				what := fmt.Sprintf("Version %d %s", v.Version, v.Status)
				if v.PublishedAt != nil {
					at, by = *v.PublishedAt, v.PublishedBy
				}
				if v.Note != "" {
					what += " — " + v.Note
				}
				out = append(out, change{At: at, Area: area[k], What: what, By: by, Status: v.Status, Kind: k, Version: v.Version,
					Rollback: (v.Status == "superseded" || v.Status == "published") && a.can(writeCap[k]), Link: link[k]})
			}
		}
	})
	s.repo.GovRead(func(g *govState) {
		for _, rl := range g.Releases {
			for _, h := range rl.History {
				out = append(out, change{At: h.At, Area: "Governance release", What: rl.Title + ": " + h.Action, By: h.ByName, Status: rl.Status,
					Link: "/records/workspace/governance/releases"})
			}
		}
	})
	if plat := a.Org.ID; plat != "" {
		for _, m := range s.auditLog().months(plat) {
			es, _ := s.auditLog().read(plat, m)
			for _, e := range es {
				if e.Method == "GET" || e.Status >= 400 || !(strings.HasPrefix(e.Route, "/admin/operations") || strings.HasPrefix(e.Route, "/admin/privacy") || strings.HasPrefix(e.Route, "/members")) {
					continue
				}
				out = append(out, change{At: e.Time, Area: "Platform settings", What: e.Method + " " + e.Route + " " + e.SubjectID, By: e.ActorEmail, Status: "applied"})
			}
			if len(out) > 1000 {
				break
			}
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].At.After(out[j].At) })
	if len(out) > 300 {
		out = out[:300]
	}
	if out == nil {
		out = []change{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": out, "rollback": "Rollback publishes a new version with the old content; nothing is edited in place and the history is kept."})
	return nil
}
