// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

// Parameter freshness (workstream V): how current each statutory parameter
// family is, per state, and the researched rows and conflicts behind it.
//
//	GET  /freshness                 public: every family and jurisdiction with its status today
//	                                (?family=&jurisdiction=); no tenant data
//	GET  /admin/freshness           platform org: entries, researched rows, conflicts for the
//	                                owner, sources and unreachable sites; posts "parameter due
//	                                for review" notifications to the platform org once a day
//	POST /admin/freshness/review    platform org: post the review notifications now
//
// Notifications are in-app only (notification centre, kind "reminder"), one
// per family and jurisdiction per seven days. Workstream N's calendar can
// list the same items through s.FreshnessReviewItems.

import (
	"fmt"
	"net/http"
	"sort"
	"strings"
	"time"

	"interim-registers/compliance"
	"interim-registers/workforce"
)

func (s *Server) registerFreshnessRoutes(rt *router) {
	rt.add("GET", "/freshness", false, s.handleFreshnessPublic)
	rt.addCap("GET", "/admin/freshness", "freshness.read", s.handleFreshnessAdmin)
	rt.addCap("POST", "/admin/freshness/review", "freshness.review", s.handleFreshnessReview)
	s.registerFreshnessReviewRoutes(rt) // freshness_reviews.go
}

// freshnessViews renders every entry with its status on the server's day.
func (s *Server) freshnessViews(family, jurisdiction string) []workforce.ParamFreshness {
	today := s.now()
	var out []workforce.ParamFreshness
	for _, e := range compliance.FreshnessEntries() {
		if family != "" && e.Family != family {
			continue
		}
		if jurisdiction != "" && !strings.EqualFold(e.Jurisdiction, jurisdiction) {
			continue
		}
		out = append(out, compliance.FreshnessView(e, today, ""))
	}
	return out
}

func freshnessCounts(vs []workforce.ParamFreshness) map[string]int {
	c := map[string]int{"fresh": 0, "due": 0, "stale": 0, "unknown": 0}
	for _, v := range vs {
		c[v.Status]++
	}
	return c
}

// GET /freshness
func (s *Server) handleFreshnessPublic(w http.ResponseWriter, r *http.Request, _ params, _ *authCtx) *apiError {
	q := r.URL.Query()
	vs := s.freshnessViews(q.Get("family"), q.Get("jurisdiction"))
	writeJSON(w, http.StatusOK, map[string]any{
		"as_of_day": s.now().Format("2006-01-02"), "built": compliance.FreshnessBuilt(), "items": vs, "counts": freshnessCounts(vs),
		"note": "Freshness of the statutory parameters Records uses. A researched value is never a legal opinion; see the sources on each entry.",
	})
	return nil
}

func freshnessPlatformOnly(a *authCtx) *apiError {
	if a == nil || a.Org.Kind != "platform" {
		return &apiError{Status: http.StatusForbidden, Code: "platform_only", Msg: "data freshness is available to the Records platform team only"}
	}
	return nil
}

// GET /admin/freshness
func (s *Server) handleFreshnessAdmin(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	if e := freshnessPlatformOnly(a); e != nil {
		return e
	}
	posted := s.FreshnessReviewNotify()
	vs := s.freshnessViews(r.URL.Query().Get("family"), r.URL.Query().Get("jurisdiction"))
	entries := map[string]compliance.FreshnessEntry{}
	for _, e := range compliance.FreshnessEntries() {
		entries[e.ID] = e
	}
	items := make([]map[string]any, 0, len(vs))
	for _, v := range vs {
		e := entries[v.ID]
		items = append(items, map[string]any{"freshness": v, "verified_basis": e.VerifiedBasis, "revision_cycle": e.RevisionCycleLabel,
			"owner_rows": e.OwnerRows, "research_rows": e.ResearchRows, "param_rows": e.ParamRows, "held_in": e.HeldIn, "note": e.Note, "sources": e.Sources})
	}
	doc := compliance.Research()
	writeJSON(w, http.StatusOK, map[string]any{
		"as_of_day": s.now().Format("2006-01-02"), "built": compliance.FreshnessBuilt(), "counts": freshnessCounts(vs), "items": items,
		"conflicts": doc.Conflicts, "sources": doc.Sources, "unreachable": doc.Unreachable, "reachable": doc.Reachable,
		"research_note": doc.Note, "owner_reference_access": doc.OwnerAccess, "research_min_wage_rows": len(doc.MinWage),
		"research_parameter_rows": len(doc.Parameters), "research_code_rule_rows": len(doc.CodeRules), "notifications_posted": posted,
	})
	return nil
}

// POST /admin/freshness/review
func (s *Server) handleFreshnessReview(w http.ResponseWriter, _ *http.Request, _ params, a *authCtx) *apiError {
	if e := freshnessPlatformOnly(a); e != nil {
		return e
	}
	writeJSON(w, http.StatusOK, map[string]any{"posted": s.FreshnessReviewNotify(), "items": s.FreshnessReviewItems()})
	return nil
}

// FreshnessReviewItem is one parameter family due for review.
type FreshnessReviewItem struct {
	ID      string `json:"id"`
	Title   string `json:"title"`
	Status  string `json:"status"` // due | stale
	DueDate string `json:"due_date"`
	Label   string `json:"label"`
	Link    string `json:"link"`
}

// FreshnessReviewItems lists the families whose status is due or stale today
// (stale first). Workstream N's calendar may show them to the platform org.
func (s *Server) FreshnessReviewItems() []FreshnessReviewItem {
	var out []FreshnessReviewItem
	for _, v := range s.freshnessViews("", "") {
		if v.Status != "due" && v.Status != "stale" {
			continue
		}
		due := v.NextExpected
		if due == "" {
			due = s.now().Format("2006-01-02")
		}
		out = append(out, FreshnessReviewItem{ID: "freshness:" + v.ID, Status: v.Status, DueDate: due, Label: v.Label,
			Title: fmt.Sprintf("Parameter due for review: %s %s (%s)", v.FamilyLabel, v.Jurisdiction, v.Status),
			Link:  "/records/workspace/admin/freshness?id=" + v.ID})
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Status != out[j].Status {
			return out[i].Status == "stale"
		}
		return out[i].ID < out[j].ID
	})
	return out
}

// freshnessNotifyEvery limits review notifications to one per item per week.
const freshnessNotifyEvery = 7 * 24 * time.Hour

// FreshnessReviewNotify posts an in-app "parameter due for review"
// notification to the platform org for each due or stale family not already
// notified in the last seven days; it returns how many it posted.
func (s *Server) FreshnessReviewNotify() int {
	items := s.FreshnessReviewItems()
	if len(items) == 0 {
		return 0
	}
	recent := map[string]bool{}
	cut := s.now().Add(-freshnessNotifyEvery)
	_ = s.repo.AdminRead(func(st *adminState) {
		for _, n := range st.Notifications[PlatformOrgID] {
			if n.Kind == "reminder" && n.CreatedAt.After(cut) {
				recent[n.Title] = true
			}
		}
	})
	posted := 0
	for _, it := range items {
		if recent[it.Title] {
			continue
		}
		s.notify(PlatformOrgID, "reminder", it.Title, it.Label, it.Link)
		posted++
	}
	return posted
}
