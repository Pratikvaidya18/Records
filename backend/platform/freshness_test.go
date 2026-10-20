// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

import (
	"strings"
	"testing"
	"time"

	"interim-registers/compliance"
)

// The registry is public; the admin screen and review workflow are for the
// platform org only; due and stale families notify the platform org once a week.
func TestFreshnessRoutesAndReviewNotifications(t *testing.T) {
	e := newGovEnv(t) // clock 18 Oct 2026
	var pub struct {
		Items []map[string]any `json:"items"`
	}
	decodeInto(t, e.client().do("GET", "/freshness?family=min_wage", nil), &pub)
	if len(pub.Items) != 37 {
		t.Fatalf("public min_wage entries: %d", len(pub.Items))
	}
	tenant := e.client().mustRegister("tenant-fresh@example.com")
	if r := tenant.do("GET", "/admin/freshness", nil); r.Status != 403 {
		t.Fatalf("tenant reached admin freshness: %d", r.Status)
	}
	admin := e.persona("platform_admin.demo@records.example")
	r := admin.do("GET", "/admin/freshness", nil)
	if r.Status != 200 {
		t.Fatalf("admin freshness: %d %s", r.Status, r.Body)
	}
	body := r.json(t)
	if n := body["notifications_posted"].(float64); n < 1 {
		t.Fatalf("no review notifications posted")
	}
	if len(body["conflicts"].([]any)) == 0 || len(body["unreachable"].([]any)) == 0 {
		t.Fatal("conflicts / unreachable missing")
	}
	// idempotent within the week
	if n := admin.do("POST", "/admin/freshness/review", map[string]any{}).json(t)["posted"].(float64); n != 0 {
		t.Fatalf("second review posted %v notifications", n)
	}
	n := admin.do("GET", "/notifications?kind=reminder", nil).json(t)
	found := false
	for _, it := range n["items"].([]any) {
		if strings.Contains(it.(map[string]any)["title"].(string), "Parameter due for review: Minimum wages Delhi (stale)") {
			found = true
		}
	}
	if !found {
		t.Fatalf("Delhi review notification missing: %v", n["items"])
	}
	// a compliance author reads but cannot close or change settings
	author := e.persona("author.demo@records.example")
	if r := author.do("GET", "/admin/freshness/reviews", nil); r.Status != 200 {
		t.Fatalf("author reviews: %d", r.Status)
	}
	if r := author.do("POST", "/admin/freshness/quarterly/run", map[string]any{}); r.Status != 403 {
		t.Fatalf("author ran quarterly: %d", r.Status)
	}
}

func mwState(t *testing.T, view map[string]any, jur string) map[string]any {
	t.Helper()
	for _, m := range view["min_wage"].([]any) {
		if mm := m.(map[string]any); mm["jurisdiction"] == jur {
			return mm
		}
	}
	t.Fatalf("no calendar state for %s", jur)
	return nil
}

// Close-out by "no revision" and by a published rule release; quarterly items
// are created once per quarter and close with a source.
func TestFreshnessCloseOutAndQuarterly(t *testing.T) {
	e := newGovEnv(t)
	admin := e.persona("platform_admin.demo@records.example")
	view := admin.do("GET", "/admin/freshness/reviews", nil).json(t)
	if q := len(view["quarterly"].([]any)); q == 0 {
		t.Fatal("no quarterly items on 18 Oct 2026")
	}
	if c := admin.do("POST", "/admin/freshness/quarterly/run", map[string]any{}).json(t)["created"].(float64); c != 0 {
		t.Fatalf("quarterly run not idempotent: created %v", c)
	}
	dl := mwState(t, view, "Delhi")
	if dl["status"] != "overdue" || dl["item_id"] != "mw:Delhi:2026-04-01" {
		t.Fatalf("Delhi: %v %v", dl["status"], dl["item_id"])
	}
	// a source is required
	if r := admin.do("POST", "/admin/freshness/reviews/close", map[string]any{"item_id": "mw:Delhi:2026-04-01", "outcome": "no_revision"}); r.Status != 400 {
		t.Fatalf("closed without source: %d", r.Status)
	}
	r := admin.do("POST", "/admin/freshness/reviews/close", map[string]any{"item_id": "mw:Delhi:2026-04-01", "outcome": "no_revision", "source_url": "https://example.org/delhi"})
	if r.Status != 200 {
		t.Fatalf("no-revision close: %d %s", r.Status, r.Body)
	}
	dl = mwState(t, r.json(t)["view"].(map[string]any), "Delhi")
	if dl["expected"] != "2026-10-01" || dl["status"] != "due" {
		t.Fatalf("after no-revision: %v %v", dl["status"], dl["expected"])
	}
	// published: the release must exist, be published and carry Delhi minimum wages
	if r := admin.do("POST", "/admin/freshness/reviews/close", map[string]any{"item_id": "mw:Delhi:2026-10-01", "outcome": "published", "source_url": "https://example.org/delhi-oct", "release_id": "rel_x"}); r.Status != 404 {
		t.Fatalf("unknown release: %d", r.Status)
	}
	rel := GovRelease{ID: "rel_dl", Title: "Delhi MW Oct 2026 (synthetic)", Status: "published", Items: []GovReleaseItem{{Kind: "rule", ID: "rule_dl",
		Rule: &GovRule{ID: "rule_dl", Param: compliance.Param{Key: "min_wage.monthly", Jurisdiction: "Delhi", Category: "unskilled", Value: "19000.00", EffectiveFrom: "2026-10-01"}}}},
		CreatedAt: time.Now(), UpdatedAt: time.Now()}
	if err := e.srv.repo.GovMutate(func(g *govState) error { g.Releases[rel.ID] = rel; return nil }); err != nil {
		t.Fatal(err)
	}
	r = admin.do("POST", "/admin/freshness/reviews/close", map[string]any{"item_id": "mw:Delhi:2026-10-01", "outcome": "published", "source_url": "https://example.org/delhi-oct", "release_id": "rel_dl"})
	if r.Status != 200 {
		t.Fatalf("publish close: %d %s", r.Status, r.Body)
	}
	dl = mwState(t, r.json(t)["view"].(map[string]any), "Delhi")
	if dl["status"] != "current" || dl["effective_as_of"] != "2026-10-01" || dl["expected"] != "2027-04-01" {
		t.Fatalf("after publish: %v %v %v", dl["status"], dl["effective_as_of"], dl["expected"])
	}
	// quarterly close
	var qid string
	for _, q := range view["quarterly"].([]any) {
		if it := q.(map[string]any)["item"].(map[string]any); it["id"] == "q:2026-10-01:pt/Karnataka" {
			qid = it["id"].(string)
		}
	}
	if qid == "" {
		t.Fatal("quarterly item for pt/Karnataka missing")
	}
	if r := admin.do("POST", "/admin/freshness/reviews/close", map[string]any{"item_id": qid, "outcome": "confirmed_unchanged", "source_url": "https://example.org/ka-pt"}); r.Status != 200 {
		t.Fatalf("quarterly close: %d %s", r.Status, r.Body)
	}
	if r := admin.do("POST", "/admin/freshness/reviews/close", map[string]any{"item_id": qid, "outcome": "confirmed_unchanged", "source_url": "https://example.org/ka-pt"}); r.Status != 409 {
		t.Fatalf("closed twice: %d", r.Status)
	}
	// settings are validated and versioned
	if r := admin.do("PUT", "/admin/freshness/settings", map[string]any{"upcoming_days": 0, "overdue_days": 10}); r.Status != 400 {
		t.Fatalf("bad settings accepted: %d", r.Status)
	}
	if r := admin.do("PUT", "/admin/freshness/settings", map[string]any{"upcoming_days": 60, "overdue_days": 10, "quarter_start_months": []int{1, 4, 7, 10}}); r.Status != 200 {
		t.Fatalf("settings: %d %s", r.Status, r.Body)
	}
}
