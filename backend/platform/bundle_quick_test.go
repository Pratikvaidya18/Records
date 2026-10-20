// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"interim-registers/compliance"
	"interim-registers/library"
	"interim-registers/workforce"
)

// newEnvReal serves the real format library and compliance engine with the
// fake renderer, on the synthetic demo company.
func newEnvReal(t *testing.T, rend workforce.Renderer) *testEnv {
	t.Helper()
	lib, err := library.Load()
	if err != nil {
		t.Fatal(err)
	}
	eng, err := compliance.New()
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	clock := &testClock{t: time.Date(2026, 10, 18, 9, 0, 0, 0, time.UTC)}
	fr, _ := rend.(*fakeRenderer)
	srv, err := NewServer(Config{DataDir: dir, Clock: clock.Now, TestModePayments: true}, lib, rend, eng)
	if err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	mux.Handle("/api/v2/", srv.Handler())
	hs := httptest.NewServer(mux)
	e := &testEnv{t: t, srv: srv, http: hs, rend: fr, clock: clock, dir: dir}
	t.Cleanup(func() { hs.Close(); srv.Close() })
	return e
}

type quickPresetView struct {
	ID          string       `json:"id"`
	Kind        string       `json:"kind"`
	Unavailable string       `json:"unavailable"`
	LocationID  string       `json:"location_id"`
	Contractor  string       `json:"contractor"`
	Summary     quickSummary `json:"summary"`
}

func quickList(t *testing.T, c *client, query string) (map[string]quickPresetView, map[string]any) {
	t.Helper()
	r := c.do("GET", "/quick-bundles"+query, nil)
	if r.Status != http.StatusOK {
		t.Fatalf("quick-bundles: %d %s", r.Status, r.Body)
	}
	var body struct {
		Presets []json.RawMessage `json:"presets"`
	}
	if err := json.Unmarshal(r.Body, &body); err != nil {
		t.Fatal(err)
	}
	out := map[string]quickPresetView{}
	for _, raw := range body.Presets {
		var v quickPresetView
		if err := json.Unmarshal(raw, &v); err != nil {
			// notices and returns summaries have another shape
			var head struct{ ID, Kind, Unavailable string }
			_ = json.Unmarshal(raw, &head)
			v = quickPresetView{ID: head.ID, Kind: head.Kind, Unavailable: head.Unavailable}
		}
		out[v.ID] = v
	}
	return out, r.json(t)
}

// TestQuickPresetsResolveOnDemoData checks what each preset contains on the
// synthetic demo company (Bengaluru shop, Pune factory, Chennai contractor
// site, Gurugram shop) for the last closed month, Sep 2026.
func TestQuickPresetsResolveOnDemoData(t *testing.T) {
	e := newEnvReal(t, &fakeRenderer{})
	c := e.client().mustRegister("quick-demo@example.com")
	c.sample()
	ps, raw := quickList(t, c, "")
	ctx := raw["context"].(map[string]any)
	if ctx["period_end"] != "2026-09" || ctx["last_closed_month"] != "2026-09" {
		t.Fatalf("context: %v", ctx)
	}
	for _, h := range raw["hidden"].([]any) {
		m := h.(map[string]any)
		if !strings.Contains(m["reason"].(string), "Returns") {
			t.Errorf("hidden %v: reason must point to Returns", m["id"])
		}
	}
	for _, id := range []string{"pt", "lwf"} {
		if _, ok := ps[id]; ok {
			t.Errorf("preset %s must not be offered (PG-18)", id)
		}
	}
	lib, _ := library.Load()
	acts := func(v quickPresetView) map[string]bool {
		m := map[string]bool{}
		for k := range v.Summary.ByAct {
			m[strings.ToLower(k)] = true
		}
		return m
	}
	for id, v := range ps {
		t.Logf("%-16s unavailable=%q registers=%d locations=%v period=%s..%s by_act=%v blocked=%d credits=%v",
			id, v.Unavailable, v.Summary.Registers, v.Summary.LocationNames, v.Summary.PeriodFrom, v.Summary.PeriodTo, v.Summary.ByAct, v.Summary.BlockedLayouts, v.Summary.Credits)
	}
	month := ps["month_registers"]
	if month.Summary.Registers == 0 || month.Summary.Locations != 4 || month.Summary.PeriodFrom != "2026-09" || month.Summary.PeriodTo != "2026-09" {
		t.Fatalf("month registers: %+v", month.Summary)
	}
	// Every other register preset is a subset of the month's registers or
	// annual ones; each names only its own Acts.
	if a := acts(ps["se"]); len(a) != 1 || !a["se"] {
		t.Errorf("S&E pack Acts: %v", a)
	}
	// Sep 2026 is a Labour Code period: the contractor site's OSH Code and
	// Code on Wages registers replace the CLRA forms.
	if a := acts(ps["clra"]); len(a) == 0 || a["se"] || a["code_ss"] || a["code_ir"] {
		t.Errorf("CLRA pack Acts: %v", a)
	}
	if ps["clra"].Contractor == "" || ps["clra"].Summary.LocationNames[0] != "Chennai contractor site" {
		t.Errorf("CLRA pack: contractor %q at %v", ps["clra"].Contractor, ps["clra"].Summary.LocationNames)
	}
	for _, id := range []string{"labour", "factory"} {
		if ps[id].Summary.Locations != 1 {
			t.Errorf("%s pack must cover the one chosen location: %+v", id, ps[id].Summary)
		}
	}
	if ps["factory"].Summary.LocationNames[0] != "Pune plant" {
		t.Errorf("factory default location: %v", ps["factory"].Summary.LocationNames)
	}
	if ps["bocw"].Unavailable == "" || !strings.Contains(ps["bocw"].Unavailable, "construction site") {
		t.Errorf("BOCW pack has no site in the demo and must say so: %q", ps["bocw"].Unavailable)
	}
	for _, id := range []string{"pf", "esi"} {
		if ps[id].Summary.Registers == 0 || ps[id].Summary.Locations == 0 {
			t.Errorf("%s pack is empty: %+v", id, ps[id].Summary)
		}
	}
	// Annual registers are annual formats only; the month's registers none.
	req := ps["annual"].Summary.Request
	if req.PeriodFrom != "2026-09" {
		t.Errorf("annual request: %+v", req)
	}
	if ps["annual"].Summary.Registers == 0 {
		t.Errorf("annual pack is empty")
	}
	_ = lib
	for _, id := range []string{"notices", "returns"} {
		if _, ok := ps[id]; !ok {
			t.Errorf("preset %s missing", id)
		}
	}
	if ps["month_registers"].Summary.Credits["credits_mode"] != false {
		t.Errorf("credits note: %v", ps["month_registers"].Summary.Credits)
	}
}

// TestQuickPresetFormsMatchFilter runs the month and annual presets and
// checks every generated item's format against the preset's rule.
func TestQuickPresetFormsMatchFilter(t *testing.T) {
	e := newEnvReal(t, &fakeRenderer{})
	c := e.client().mustRegister("quick-forms@example.com")
	c.sample()
	lib, _ := library.Load()
	for _, tc := range []struct {
		preset string
		ok     func(workforce.FormatEntry) bool
	}{
		{"month_registers", func(f workforce.FormatEntry) bool { return f.Kind == "register" && f.Frequency != "annual" }},
		{"annual", func(f workforce.FormatEntry) bool { return f.Frequency == "annual" }},
		{"se", func(f workforce.FormatEntry) bool { return f.ActCode == "se" }},
		{"pf", func(f workforce.FormatEntry) bool { return f.Kind != "" }},
	} {
		r := c.do("POST", "/quick-bundles/run", map[string]any{"preset": tc.preset})
		if r.Status != http.StatusAccepted {
			t.Fatalf("%s: %d %s", tc.preset, r.Status, r.Body)
		}
		b := waitLong(t, c, r.json(t)["id"].(string))
		for _, raw := range b["items"].([]any) {
			it := raw.(map[string]any)
			f, ok := lib.Get(it["format_id"].(string))
			if !ok || !tc.ok(f) {
				t.Errorf("%s: item %v does not match the preset", tc.preset, it["format_id"])
			}
			if it["period"] != "2026-09" {
				t.Errorf("%s: period %v", tc.preset, it["period"])
			}
		}
		o := b["origin"].(map[string]any)
		if o["preset"] != tc.preset || o["key"] == "" {
			t.Errorf("%s: origin %v", tc.preset, o)
		}
	}
}

// TestQuickContractorPack keeps only CLRA registers of the chosen contractor's site.
func TestQuickContractorPack(t *testing.T) {
	e := newEnvReal(t, &fakeRenderer{})
	c := e.client().mustRegister("quick-clra@example.com")
	c.sample()
	r := c.do("POST", "/quick-bundles/preview", map[string]any{"preset": "clra"})
	if r.Status != http.StatusUnprocessableEntity || !strings.Contains(string(r.Body), "contractor_required") {
		t.Fatalf("no contractor: %d %s", r.Status, r.Body)
	}
	r = c.do("POST", "/quick-bundles/preview", map[string]any{"preset": "clra", "contractor": "Nobody LLP"})
	if r.Status != http.StatusUnprocessableEntity {
		t.Fatalf("unknown contractor: %d %s", r.Status, r.Body)
	}
	r = c.do("POST", "/quick-bundles/run", map[string]any{"preset": "clra", "contractor": "demo facility services llp (synthetic)"})
	if r.Status != http.StatusAccepted {
		t.Fatalf("run: %d %s", r.Status, r.Body)
	}
	b := waitLong(t, c, r.json(t)["id"].(string))
	if len(b["items"].([]any)) == 0 {
		t.Fatal("no items")
	}
	for _, raw := range b["items"].([]any) {
		it := raw.(map[string]any)
		if !contains([]string{"clra", "code_oshwc", "code_wages"}, it["act_code"].(string)) || it["location_name"] != "Chennai contractor site" {
			t.Errorf("item %v %v", it["act_code"], it["location_name"])
		}
	}
}

// TestQuickLocationPresetNeedsLocation: a location preset refuses to run
// without one and a scoped user cannot pick a location outside scope.
func TestQuickLocationPresetNeedsLocation(t *testing.T) {
	e := newEnvReal(t, &fakeRenderer{})
	c := e.client().mustRegister("quick-loc@example.com")
	c.sample()
	r := c.do("POST", "/quick-bundles/run", map[string]any{"preset": "labour"})
	if r.Status != http.StatusUnprocessableEntity || !strings.Contains(string(r.Body), "location_required") {
		t.Fatalf("%d %s", r.Status, r.Body)
	}
	r = c.do("POST", "/quick-bundles/run", map[string]any{"preset": "notices"})
	if r.Status != http.StatusUnprocessableEntity {
		t.Fatalf("notices is not a register bundle: %d %s", r.Status, r.Body)
	}
	r = c.do("POST", "/quick-bundles/run", map[string]any{"preset": "nope"})
	if r.Status != http.StatusBadRequest {
		t.Fatalf("unknown preset: %d", r.Status)
	}
}

// ---------- saved presets and schedule ----------

func TestSavedPresetCRUDAndVisibility(t *testing.T) {
	e := newEnv(t)
	c := e.client().mustRegister("preset-owner@example.com")
	c.sample()
	r := c.do("POST", "/bundle-presets", map[string]any{"name": "Monthly S&E", "base": "custom", "act_codes": []string{"se"}, "period_rule": "last_closed_month", "visibility": "private"})
	if r.Status != http.StatusCreated {
		t.Fatalf("create: %d %s", r.Status, r.Body)
	}
	id := r.json(t)["id"].(string)
	for _, bad := range []map[string]any{
		{"name": ""},
		{"name": "x", "period_rule": "someday"},
		{"name": "x", "period_rule": "fixed", "period_from": "2026-09", "period_to": "2026-01"},
		{"name": "x", "schedule": map[string]any{"monthly": true, "day": 31}},
		{"name": "x", "base": "labour"},
		{"name": "x", "base": "notices"},
	} {
		if r := c.do("POST", "/bundle-presets", bad); r.Status != http.StatusUnprocessableEntity {
			t.Errorf("%v: %d %s", bad, r.Status, r.Body)
		}
	}
	// Another org does not see it.
	o := e.client().mustRegister("preset-other@example.com")
	if r := o.do("POST", "/bundle-presets/"+id+"/run", nil); r.Status != http.StatusNotFound {
		t.Fatalf("other org run: %d", r.Status)
	}
	if r := o.do("GET", "/bundle-presets", nil); strings.Contains(string(r.Body), id) {
		t.Fatal("other org lists the preset")
	}
	// One click rerun.
	r = c.do("POST", "/bundle-presets/"+id+"/run", nil)
	if r.Status != http.StatusAccepted {
		t.Fatalf("run: %d %s", r.Status, r.Body)
	}
	b := waitLong(t, c, r.json(t)["id"].(string))
	if b["origin"].(map[string]any)["saved_name"] != "Monthly S&E" {
		t.Fatalf("origin: %v", b["origin"])
	}
	if r := c.do("PUT", "/bundle-presets/"+id, map[string]any{"name": "Monthly S&E (renamed)", "act_codes": []string{"se"}}); r.Status != http.StatusOK {
		t.Fatalf("update: %d %s", r.Status, r.Body)
	}
	if r := c.do("DELETE", "/bundle-presets/"+id, nil); r.Status != http.StatusNoContent {
		t.Fatalf("delete: %d %s", r.Status, r.Body)
	}
}

// TestScheduledPresetIdempotent: the monthly schedule creates one bundle
// per preset and period however many passes run, waits (and says so once)
// while the period has no data, and notifies when the bundle is ready.
func TestScheduledPresetIdempotent(t *testing.T) {
	e := newEnv(t)
	c := e.client().mustRegister("preset-sched@example.com")
	c.sample()
	r := c.do("POST", "/bundle-presets", map[string]any{"name": "S&E every month", "act_codes": []string{"se"}, "schedule": map[string]any{"monthly": true, "day": 3}})
	if r.Status != http.StatusCreated {
		t.Fatalf("create: %d %s", r.Status, r.Body)
	}
	id := r.json(t)["id"].(string)
	countScheduled := func() (n int, last string) {
		bs, _ := e.srv.repo.ListBundles(c.org)
		for _, b := range bs {
			if b.Origin != nil && b.Origin.Scheduled && b.Origin.SavedPresetID == id {
				n++
				last = b.ID
			}
		}
		return
	}
	// 18 Oct 2026: Sep 2026 has closed and day 3 has passed.
	for i := 0; i < 3; i++ {
		e.srv.runQuickSchedules()
	}
	n, bid := countScheduled()
	if n != 1 {
		t.Fatalf("scheduled bundles after 3 passes: %d", n)
	}
	b := waitLong(t, c, bid)
	if b["request"].(map[string]any)["period_to"] != "2026-09" {
		t.Fatalf("period: %v", b["request"])
	}
	time.Sleep(50 * time.Millisecond)
	e.srv.runQuickSchedules()
	if n, _ := countScheduled(); n != 1 {
		t.Fatalf("after finish: %d", n)
	}
	// The run log lost (a restart between creating and recording): the
	// bundle is found, not created again.
	if _, err := e.srv.repo.UpdateBundlePreset(c.org, id, func(p *BundlePreset) error { p.Runs = nil; return nil }); err != nil {
		t.Fatal(err)
	}
	e.srv.runQuickSchedules()
	if n, _ := countScheduled(); n != 1 {
		t.Fatalf("after losing the run log: %d", n)
	}
	p, _ := e.srv.repo.BundlePreset(c.org, id)
	if len(p.Runs) != 1 || p.Runs[0].State != "started" || p.Runs[0].BundleID != bid {
		t.Fatalf("runs: %+v", p.Runs)
	}
	waitNote := func(sub string) bool {
		deadline := time.Now().Add(30 * time.Second)
		for time.Now().Before(deadline) {
			if strings.Contains(string(c.do("GET", "/notifications", nil).Body), sub) {
				return true
			}
			time.Sleep(20 * time.Millisecond)
		}
		return false
	}
	if !waitNote(`Scheduled pack \"S&E every month\" for Sep 2026 is ready`) && !waitNote("is ready") {
		t.Fatalf("no ready notification: %s", c.do("GET", "/notifications", nil).Body)
	}
	// November: Oct 2026 has no data, so the run waits and notifies once.
	e.clock.Advance(20 * 24 * time.Hour)
	e.srv.runQuickSchedules()
	e.srv.runQuickSchedules()
	if n, _ := countScheduled(); n != 1 {
		t.Fatalf("no data must not create a bundle: %d", n)
	}
	p, _ = e.srv.repo.BundlePreset(c.org, id)
	last := p.Runs[len(p.Runs)-1]
	if last.Period != "2026-10" || last.State != "waiting" || !strings.Contains(last.Reason, "Oct 2026") || !last.Notified {
		t.Fatalf("waiting run: %+v", last)
	}
	// The session has expired by November; read the in-app notifications directly.
	notes := 0
	_ = e.srv.repo.AdminRead(func(st *adminState) {
		for _, n := range st.Notifications[c.org] {
			if strings.Contains(n.Title, "is waiting") {
				notes++
			}
		}
	})
	if notes != 1 {
		t.Fatalf("waiting notifications: %d", notes)
	}
}

// TestScheduleBeforeDayWaits: nothing runs before the schedule day.
func TestScheduleBeforeDayWaits(t *testing.T) {
	e := newEnv(t)
	c := e.client().mustRegister("preset-day@example.com")
	c.sample()
	if r := c.do("POST", "/bundle-presets", map[string]any{"name": "Late", "act_codes": []string{"se"}, "schedule": map[string]any{"monthly": true, "day": 25}}); r.Status != http.StatusCreated {
		t.Fatal(r.Status)
	}
	e.srv.runQuickSchedules()
	bs, _ := e.srv.repo.ListBundles(c.org)
	if len(bs) != 0 {
		t.Fatalf("ran before its day: %d", len(bs))
	}
}

// ---------- blocked layouts (PG-17) ----------

func TestBlockedLayoutReportedNotDone(t *testing.T) {
	lib := newFakeLib()
	// A Karnataka S&E format whose only column is unbound: an empty register.
	lib.entries = append(lib.entries, workforce.FormatEntry{ID: "se-karnataka-form-unbound", ActCode: "se", State: "Karnataka", FormCode: "Form V", Title: "Register extracted without bindings",
		Regime: "pre_code", EstTypes: []string{"shop", "commercial"}, Columns: []workforce.Column{{Key: "c01", Label: "(29) (30) (31)", Binding: ""}}})
	e := newEnvLib(t, lib)
	c := e.client().mustRegister("blocked@example.com")
	ds := c.sample()
	loc := firstLocation(t, c, "Bengaluru HQ office")
	r := c.do("POST", "/bundles", map[string]any{"dataset_id": ds, "period_from": "2026-09", "period_to": "2026-09", "location_ids": []string{loc}, "act_codes": []string{"se"}})
	if r.Status != http.StatusAccepted {
		t.Fatalf("%d %s", r.Status, r.Body)
	}
	b := waitLong(t, c, r.json(t)["id"].(string))
	var blocked map[string]any
	for _, raw := range b["items"].([]any) {
		if it := raw.(map[string]any); it["format_id"] == "se-karnataka-form-unbound" {
			blocked = it
		}
	}
	if blocked == nil || blocked["status"] == "done" || !strings.HasPrefix(blocked["blocked"].(string), "blocked — layout has no data bindings") {
		t.Fatalf("item: %v", blocked)
	}
	zr := downloadZip(t, c, "/bundles/"+b["id"].(string)+"/download.zip")
	readme, index := zipText(t, zr, "README.txt"), zipText(t, zr, "index.csv")
	if !strings.Contains(readme, "Blocked (not generated") || !strings.Contains(readme, "blocked — layout has no data bindings") {
		t.Fatalf("README:\n%s", readme)
	}
	if !strings.Contains(index, ",blocked,") {
		t.Fatalf("index.csv:\n%s", index)
	}
	for _, f := range zr.File {
		if strings.Contains(f.Name, "Form V") {
			t.Fatalf("blocked item in the ZIP: %s", f.Name)
		}
	}
	// A single file of a blocked item says why.
	n := int(blocked["n"].(float64))
	if r := c.do("GET", "/bundles/"+b["id"].(string)+"/files/"+itoa(n), nil); r.Status != http.StatusConflict || !strings.Contains(string(r.Body), "no data bindings") {
		t.Fatalf("blocked file: %d %s", r.Status, r.Body)
	}
}

// ---------- reuse by content hash ----------

func TestReuseUnchangedItemsFromPreviousVersion(t *testing.T) {
	e := newEnv(t)
	c := e.client().mustRegister("reuse@example.com")
	ds := c.sample()
	req := map[string]any{"dataset_id": ds, "period_from": "2026-08", "period_to": "2026-09", "act_codes": []string{"se"}}
	r := c.do("POST", "/bundles", req)
	first := waitLong(t, c, r.json(t)["id"].(string))
	rendered := len(e.rend.requests())
	if rendered == 0 {
		t.Fatal("nothing rendered")
	}
	e.clock.Advance(time.Minute)
	r = c.do("POST", "/bundles", req)
	second := waitLong(t, c, r.json(t)["id"].(string))
	if got := len(e.rend.requests()); got != rendered {
		t.Fatalf("unchanged items were rendered again: %d → %d", rendered, got)
	}
	o := second["origin"].(map[string]any)
	if o["previous_id"] != first["id"] || int(o["reused"].(float64)) != len(second["items"].([]any)) {
		t.Fatalf("origin: %v", o)
	}
	fi, si := first["items"].([]any), second["items"].([]any)
	for i := range si {
		a, b := fi[i].(map[string]any), si[i].(map[string]any)
		if b["reused_from"] != first["id"] || a["pdf_sha256"] != b["pdf_sha256"] || a["input_hash"] != b["input_hash"] || a["missing_count"] != b["missing_count"] {
			t.Fatalf("item %d: %v vs %v", i, a, b)
		}
	}
	zr := downloadZip(t, c, "/bundles/"+second["id"].(string)+"/download.zip")
	if !strings.Contains(zipText(t, zr, "README.txt"), "Reused unchanged from the previous version "+first["id"].(string)) {
		t.Fatal("README does not list reused items")
	}
	// Changed data for one location: only that location is rendered again.
	loc := firstLocation(t, c, "Bengaluru HQ office")
	dsx, _ := e.srv.repo.Dataset(c.org, ds)
	for i := range dsx.Months {
		if dsx.Months[i].LocationID == loc && dsx.Months[i].Period == "2026-09" {
			dsx.Months[i].DaysWorked = "19"
			break
		}
	}
	if err := e.srv.repo.PutDataset(dsx); err != nil {
		t.Fatal(err)
	}
	before := len(e.rend.requests())
	e.clock.Advance(time.Minute)
	r = c.do("POST", "/bundles", req)
	third := waitLong(t, c, r.json(t)["id"].(string))
	again := e.rend.requests()[before:]
	if len(again) == 0 {
		t.Fatal("changed data was not rendered again")
	}
	for _, q := range again {
		// Other months at the location read the changed month as history
		// (annual totals), so they are rendered again too; other locations are not.
		if q.Location.ID != loc {
			t.Fatalf("rendered again without a change: %s %s", q.Location.Name, q.Period)
		}
	}
	if third["origin"].(map[string]any)["previous_id"] != second["id"] {
		t.Fatalf("previous: %v", third["origin"])
	}
}

// ---------- concurrency ----------

type slowRenderer struct {
	fakeRenderer
	inFlight, peak atomic.Int32
	delay          time.Duration
}

func (s *slowRenderer) Render(ctx context.Context, r workforce.RenderRequest) (*workforce.RenderResult, error) {
	n := s.inFlight.Add(1)
	for {
		p := s.peak.Load()
		if n <= p || s.peak.CompareAndSwap(p, n) {
			break
		}
	}
	time.Sleep(s.delay)
	s.inFlight.Add(-1)
	return s.fakeRenderer.Render(ctx, r)
}

func TestBundleWorkersBounded(t *testing.T) {
	t.Setenv("RECORDS_BUNDLE_WORKERS", "3")
	if bundleWorkerCount() != 3 {
		t.Fatal("RECORDS_BUNDLE_WORKERS ignored")
	}
	t.Setenv("RECORDS_BUNDLE_WORKERS", "99")
	if n := bundleWorkerCount(); n < 2 || n > 4 {
		t.Fatalf("out-of-range setting must fall back to 2..4: %d", n)
	}
	t.Setenv("RECORDS_BUNDLE_WORKERS", "3")
	rend := &slowRenderer{delay: 250 * time.Millisecond}
	e := newEnvRend(t, rend)
	c := e.client().mustRegister("workers@example.com")
	ds := c.sample()
	start := time.Now()
	r := c.do("POST", "/bundles", map[string]any{"dataset_id": ds, "period_from": "2026-01", "period_to": "2026-09", "act_codes": []string{"se"}})
	if r.Status != http.StatusAccepted {
		t.Fatalf("%d %s", r.Status, r.Body)
	}
	total := int(r.json(t)["total"].(float64))
	b := waitLong(t, c, r.json(t)["id"].(string))
	took := time.Since(start)
	if b["status"] != "done" || total < 9 {
		t.Fatalf("status %v total %d", b["status"], total)
	}
	// The pool is never exceeded and is actually used in parallel (the exact
	// peak depends on scheduling on a loaded machine).
	if p := rend.peak.Load(); p > 3 || p < 2 {
		t.Fatalf("peak concurrent renders %d, want 2..3 for a pool of 3", p)
	}
	o := b["origin"].(map[string]any)
	if o["first_done_at"] == nil {
		t.Fatal("first_done_at not recorded")
	}
	t.Logf("%d items in %v with 3 workers (serial would be %v)", total, took, time.Duration(total)*rend.delay)
}

// ---------- progress and downloads ----------

func TestProgressLongPollAndDownloads(t *testing.T) {
	rend := &slowRenderer{delay: 30 * time.Millisecond}
	e := newEnvRend(t, rend)
	c := e.client().mustRegister("progress@example.com")
	ds := c.sample()
	r := c.do("POST", "/bundles", map[string]any{"dataset_id": ds, "period_from": "2026-09", "period_to": "2026-09"})
	id := r.json(t)["id"].(string)
	since, seen := "", 0
	deadline := time.Now().Add(90 * time.Second)
	var last map[string]any
	for time.Now().Before(deadline) {
		r := c.do("GET", "/bundles/"+id+"/progress?since="+since, nil)
		if r.Status != http.StatusOK {
			t.Fatalf("progress: %d %s", r.Status, r.Body)
		}
		last = r.json(t)
		seen++
		if last["fingerprint"] == since {
			t.Fatal("long poll returned without a change before the bundle finished")
		}
		since = last["fingerprint"].(string)
		if s := last["status"]; s == "done" || s == "partial" || s == "failed" {
			break
		}
	}
	if last["status"] != "partial" { // the fake PF format always fails
		t.Fatalf("final: %v", last["status"])
	}
	if seen < 2 {
		t.Fatalf("progress answered %d time(s)", seen)
	}
	// Single file: inline PDF named by the convention.
	var doneN int
	var it map[string]any
	for _, raw := range last["items"].([]any) {
		if x := raw.(map[string]any); x["status"] == "done" {
			doneN, it = int(x["n"].(float64)), x
			break
		}
	}
	f := c.do("GET", "/bundles/"+id+"/files/"+itoa(doneN), nil)
	if f.Status != http.StatusOK || f.Header.Get("Content-Type") != "application/pdf" || !strings.HasPrefix(f.Header.Get("Content-Disposition"), "inline;") {
		t.Fatalf("file: %d %v", f.Status, f.Header)
	}
	base := it["pdf_path"].(string)[strings.LastIndex(it["pdf_path"].(string), "/")+1:]
	if !strings.Contains(f.Header.Get("Content-Disposition"), strings.ReplaceAll(base, " ", "%20")) {
		t.Fatalf("file name %q not in %q", base, f.Header.Get("Content-Disposition"))
	}
	if parts := strings.Split(it["pdf_path"].(string), "/"); len(parts) != 4 || parts[1] != strings.ToUpper(it["act_code"].(string)) || parts[2] != it["period"] {
		t.Fatalf("path convention <Location>/<Act>/<Period>/<Form> - <Title>.pdf: %v", it["pdf_path"])
	}
	// BRD R14.01: the preview is the delivered document. The inline view, the
	// item PDF and the ZIP entry are the same stored bytes, with the hash the
	// item records; nothing is rendered a second time for the preview.
	rendersBefore := len(rend.requests())
	want := it["pdf_sha256"].(string)
	item := c.do("GET", "/bundles/"+id+"/items/"+itoa(doneN)+".pdf", nil)
	full := downloadZip(t, c, "/bundles/"+id+"/download.zip")
	var zipSHA string
	for _, zf := range full.File {
		if zf.Name == it["pdf_path"] {
			rc, _ := zf.Open()
			var buf bytes.Buffer
			_, _ = buf.ReadFrom(rc)
			rc.Close()
			zipSHA = sha256Hex(buf.Bytes())
		}
	}
	if got := sha256Hex(f.Body); got != want || f.Header.Get("X-Content-SHA256") != want || sha256Hex(item.Body) != want || zipSHA != want {
		t.Fatalf("preview %s, header %s, item %s, zip %s, recorded %s", got, f.Header.Get("X-Content-SHA256"), sha256Hex(item.Body), zipSHA, want)
	}
	if len(rend.requests()) != rendersBefore {
		t.Fatal("opening the preview rendered the register again")
	}
	x := c.do("GET", "/bundles/"+id+"/files/"+itoa(doneN)+"?type=xlsx&disposition=attachment", nil)
	if x.Status != http.StatusOK || !strings.HasPrefix(x.Header.Get("Content-Disposition"), "attachment;") {
		t.Fatalf("xlsx: %d %v", x.Status, x.Header)
	}
	if b := c.do("GET", "/bundles/"+id+"/files/"+itoa(doneN)+"?type=exe", nil); b.Status != http.StatusBadRequest {
		t.Fatalf("bad type: %d", b.Status)
	}
	// Per-location ZIP: only that location's files, with its own index and README.
	loc := it["location_id"].(string)
	zr := downloadZip(t, c, "/bundles/"+id+"/locations/"+loc+"/download.zip")
	for _, f := range zr.File {
		if f.Name != "index.csv" && f.Name != "README.txt" && !strings.HasPrefix(f.Name, it["location_name"].(string)+"/") {
			t.Fatalf("other location's file in the location ZIP: %s", f.Name)
		}
	}
	if !strings.Contains(zipText(t, zr, "README.txt"), it["location_name"].(string)) {
		t.Fatal("README does not name the location")
	}
	if r := c.do("GET", "/bundles/"+id+"/locations/loc_nope/download.zip", nil); r.Status != http.StatusNotFound {
		t.Fatalf("unknown location: %d", r.Status)
	}
	// Another org sees none of it.
	o := e.client().mustRegister("progress-other@example.com")
	for _, p := range []string{"/progress", "/files/1", "/locations/" + loc + "/download.zip"} {
		if r := o.do("GET", "/bundles/"+id+p, nil); r.Status != http.StatusNotFound {
			t.Fatalf("other org %s: %d", p, r.Status)
		}
	}
}

// ---------- helpers ----------

// newEnvLib serves a given fake library with the fake renderer.
func newEnvLib(t *testing.T, lib fakeLib) *testEnv {
	t.Helper()
	dir := t.TempDir()
	clock := &testClock{t: time.Date(2026, 10, 18, 9, 0, 0, 0, time.UTC)}
	rend := &fakeRenderer{}
	srv, err := NewServer(Config{DataDir: dir, Clock: clock.Now, TestModePayments: true}, lib, rend, fakeCompliance{})
	if err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	mux.Handle("/api/v2/", srv.Handler())
	hs := httptest.NewServer(mux)
	e := &testEnv{t: t, srv: srv, http: hs, rend: rend, clock: clock, dir: dir}
	t.Cleanup(func() { hs.Close(); srv.Close() })
	return e
}

// waitLong waits for a bundle like client.waitBundle but tolerates a heavily
// loaded test machine (other packages' tests run alongside).
func waitLong(t *testing.T, c *client, id string) map[string]any {
	t.Helper()
	deadline := time.Now().Add(90 * time.Second)
	for time.Now().Before(deadline) {
		m := c.do("GET", "/bundles/"+id, nil).json(t)
		switch m["status"] {
		case "done", "partial", "failed", "blocked":
			return m
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("bundle %s did not finish", id)
	return nil
}

func firstLocation(t *testing.T, c *client, name string) string {
	t.Helper()
	r := c.do("GET", "/locations", nil)
	var body struct {
		Locations []workforce.Location `json:"locations"`
	}
	if err := json.Unmarshal(r.Body, &body); err != nil {
		t.Fatal(err)
	}
	for _, l := range body.Locations {
		if l.Name == name {
			return l.ID
		}
	}
	t.Fatalf("no location %s", name)
	return ""
}

func downloadZip(t *testing.T, c *client, path string) *zip.Reader {
	t.Helper()
	r := c.do("GET", path, nil)
	if r.Status != http.StatusOK {
		t.Fatalf("%s: %d %s", path, r.Status, r.Body)
	}
	zr, err := zip.NewReader(bytes.NewReader(r.Body), int64(len(r.Body)))
	if err != nil {
		t.Fatal(err)
	}
	return zr
}

func zipText(t *testing.T, zr *zip.Reader, name string) string {
	t.Helper()
	for _, f := range zr.File {
		if f.Name == name {
			rc, err := f.Open()
			if err != nil {
				t.Fatal(err)
			}
			defer rc.Close()
			var buf bytes.Buffer
			_, _ = buf.ReadFrom(rc)
			return buf.String()
		}
	}
	t.Fatalf("%s not in the ZIP", name)
	return ""
}

// ---------- owner pack shapes, unticking and the duration rule ----------

func runPack(t *testing.T, c *client, body map[string]any) map[string]any {
	t.Helper()
	r := c.do("POST", "/quick-bundles/run", body)
	if r.Status != http.StatusAccepted {
		t.Fatalf("%v: %d %s", body, r.Status, r.Body)
	}
	return waitLong(t, c, r.json(t)["id"].(string))
}

// TestPackShapesOnDemoData: each pack shape on the synthetic demo company.
func TestPackShapesOnDemoData(t *testing.T) {
	e := newEnvReal(t, &fakeRenderer{})
	c := e.client().mustRegister("pack-shapes@example.com")
	c.sample()
	pune := firstLocation(t, c, "Pune plant")
	items := func(b map[string]any) []map[string]any {
		var out []map[string]any
		for _, raw := range b["items"].([]any) {
			out = append(out, raw.(map[string]any))
		}
		return out
	}
	// (b) Act-wise across locations: S&E registers at every shop.
	act := runPack(t, c, map[string]any{"shape": "act", "act_codes": []string{"se"}})
	locs := map[string]bool{}
	for _, it := range items(act) {
		if it["act_code"] != "se" {
			t.Fatalf("act pack holds %v", it["act_code"])
		}
		locs[it["location_name"].(string)] = true
	}
	if len(locs) != 2 || act["origin"].(map[string]any)["preset_title"] != "Act-wise pack: SE" {
		t.Fatalf("act pack: %v %v", locs, act["origin"])
	}
	// (c) Location-wise across Acts: Pune only, several Acts.
	loc := runPack(t, c, map[string]any{"shape": "location", "location_id": pune})
	acts := map[string]bool{}
	for _, it := range items(loc) {
		if it["location_id"] != pune {
			t.Fatalf("location pack holds %v", it["location_name"])
		}
		acts[it["act_code"].(string)] = true
	}
	if len(acts) < 2 {
		t.Fatalf("location pack Acts: %v", acts)
	}
	// (a) A single register for one month.
	one := items(loc)[0]
	single := runPack(t, c, map[string]any{"shape": "single", "location_id": pune, "format_id": one["format_id"], "period_rule": "last_3_closed_months"})
	if got := items(single); len(got) != 1 || got[0]["format_id"] != one["format_id"] || got[0]["period"] != "2026-09" {
		t.Fatalf("single: %v", got)
	}
	// (d) Purpose packs, including audit; month_registers is not a purpose.
	for _, purpose := range []string{"pf", "esi", "se", "annual"} {
		if b := runPack(t, c, map[string]any{"shape": "purpose", "preset": purpose}); len(items(b)) == 0 {
			t.Errorf("purpose %s is empty", purpose)
		}
	}
	if b := runPack(t, c, map[string]any{"shape": "purpose", "preset": "labour", "location_id": pune}); len(items(b)) == 0 {
		t.Error("labour purpose pack is empty")
	}
	if r := c.do("POST", "/quick-bundles/run", map[string]any{"shape": "purpose", "preset": "month_registers"}); r.Status != http.StatusUnprocessableEntity {
		t.Errorf("month_registers as purpose: %d", r.Status)
	}
	if r := c.do("POST", "/quick-bundles/run", map[string]any{"shape": "act"}); r.Status != http.StatusUnprocessableEntity {
		t.Errorf("act pack without Acts: %d", r.Status)
	}
	if r := c.do("POST", "/quick-bundles/run", map[string]any{"shape": "bogus"}); r.Status != http.StatusBadRequest {
		t.Errorf("unknown shape: %d", r.Status)
	}
}

// TestPackUntickReflectedInZipAndIndex: a pre-ticked purpose pack with a
// location, a register and a single item unticked.
func TestPackUntickReflectedInZipAndIndex(t *testing.T) {
	e := newEnvReal(t, &fakeRenderer{})
	c := e.client().mustRegister("pack-untick@example.com")
	c.sample()
	ggn := firstLocation(t, c, "Gurugram sales office")
	r := c.do("POST", "/quick-bundles/preview", map[string]any{"shape": "purpose", "preset": "esi"})
	if r.Status != http.StatusOK {
		t.Fatalf("preview: %d %s", r.Status, r.Body)
	}
	var full quickSummary
	_ = json.Unmarshal(r.Body, &full)
	if len(full.Items) != full.Registers || full.Unticked != 0 {
		t.Fatalf("pre-ticked preview: %d items for %d registers", len(full.Items), full.Registers)
	}
	var someFormat, oneItem string
	for _, it := range full.Items {
		if it.LocationID != ggn && someFormat == "" {
			someFormat = it.FormatID
		}
	}
	for _, it := range full.Items {
		if it.LocationID != ggn && it.FormatID != someFormat {
			oneItem = it.FormatID + "|" + it.LocationID + "|" + it.Period
			break
		}
	}
	ex := map[string]any{"location_ids": []string{ggn}, "format_ids": []string{someFormat}, "items": []string{oneItem}}
	r = c.do("POST", "/quick-bundles/preview", map[string]any{"shape": "purpose", "preset": "esi", "exclude": ex})
	var part quickSummary
	_ = json.Unmarshal(r.Body, &part)
	if part.Unticked == 0 || part.Registers+part.Unticked != full.Registers {
		t.Fatalf("unticked preview: %d + %d vs %d", part.Registers, part.Unticked, full.Registers)
	}
	b := runPack(t, c, map[string]any{"shape": "purpose", "preset": "esi", "exclude": ex})
	if len(b["items"].([]any)) != part.Registers {
		t.Fatalf("items %d, preview %d", len(b["items"].([]any)), part.Registers)
	}
	zr := downloadZip(t, c, "/bundles/"+b["id"].(string)+"/download.zip")
	for _, f := range zr.File {
		if strings.HasPrefix(f.Name, "Gurugram sales office/") {
			t.Fatalf("unticked location in the ZIP: %s", f.Name)
		}
	}
	index, readme := zipText(t, zr, "index.csv"), zipText(t, zr, "README.txt")
	if n := strings.Count(index, ",unticked,"); n != part.Unticked {
		t.Fatalf("index.csv unticked rows %d, want %d:\n%s", n, part.Unticked, index)
	}
	for _, want := range []string{"unticked location by Test User <pack-untick@example.com>", "unticked register by", "unticked item by"} {
		if !strings.Contains(index, want) {
			t.Errorf("index.csv lacks %q", want)
		}
	}
	if !strings.Contains(readme, "Unticked before generation by Test User <pack-untick@example.com>") {
		t.Fatalf("README:\n%s", readme)
	}
	// A different selection is a different pack: nothing reused from the full one.
	if b["origin"].(map[string]any)["exclude_key"] == "" {
		t.Fatal("exclude_key not recorded")
	}
}

// TestPackDurationRule: up to 3 months is generated in the portal; a
// 12-month pack runs in the background, is listed under Downloads, notifies
// in-app, and writes an e-mail with an expiring link to the outbox (not sent).
func TestPackDurationRule(t *testing.T) {
	e := newEnv(t)
	c := e.client().mustRegister("pack-duration@example.com")
	c.sample()
	r := c.do("GET", "/packs/settings", nil)
	if r.json(t)["sync_max_months"].(float64) != 3 {
		t.Fatalf("settings: %s", r.Body)
	}
	short := runPack(t, c, map[string]any{"shape": "act", "act_codes": []string{"se"}, "period_rule": "last_3_closed_months"})
	if short["origin"].(map[string]any)["background"] == true {
		t.Fatal("a 3-month pack must be generated in the portal")
	}
	r = c.do("POST", "/quick-bundles/preview", map[string]any{"shape": "act", "act_codes": []string{"se"}, "period_rule": "fixed", "period_from": "2025-10", "period_to": "2026-09"})
	if r.json(t)["background"] != true || !strings.Contains(r.json(t)["delivery"].(string), "Downloads") {
		t.Fatalf("preview must announce background delivery: %s", r.Body)
	}
	long := runPack(t, c, map[string]any{"shape": "act", "act_codes": []string{"se"}, "period_rule": "fixed", "period_from": "2025-10", "period_to": "2026-09"})
	if long["origin"].(map[string]any)["background"] != true {
		t.Fatalf("a 12-month pack must run in the background: %v", long["origin"])
	}
	// Downloads lists only the background pack, with its link expiry.
	var dl map[string]any
	deadline := time.Now().Add(30 * time.Second)
	for time.Now().Before(deadline) {
		r = c.do("GET", "/packs/downloads", nil)
		list := r.json(t)["downloads"].([]any)
		if len(list) == 1 && list[0].(map[string]any)["link_expires_at"] != nil {
			dl = list[0].(map[string]any)
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if dl == nil || dl["id"] != long["id"] || dl["download_path"] == nil {
		t.Fatalf("downloads: %s", r.Body)
	}
	if !strings.Contains(string(c.do("GET", "/notifications", nil).Body), "Your pack is ready in Downloads") {
		t.Fatal("no in-app notification")
	}
	// The e-mail is in the outbox, not sent, with an expiring link.
	st, _ := e.srv.alertsStore()
	var msg OutboxMessage
	st.read(func(x *alertsState) {
		for _, m := range x.Outbox {
			if m.MessageType == "pack_ready" && m.ItemID == long["id"] {
				msg = m
			}
		}
	})
	if msg.ID == "" || msg.Status != outboxNotSent || msg.Channel != "email" || msg.ToMasked == "pack-duration@example.com" {
		t.Fatalf("outbox: %+v", msg)
	}
	i := strings.Index(msg.Body, "/pack-links/")
	tok := msg.Body[i+len("/pack-links/") : i+len("/pack-links/")+48]
	// No outbox e-mail for the in-portal pack.
	st.read(func(x *alertsState) {
		for _, m := range x.Outbox {
			if m.ItemID == short["id"] {
				t.Fatal("a portal pack must not e-mail")
			}
		}
	})
	// The link works for the recipient only, and expires.
	if r := c.do("GET", "/pack-links/"+tok+"/download.zip", nil); r.Status != http.StatusOK || r.Header.Get("Content-Type") != "application/zip" {
		t.Fatalf("link: %d %s", r.Status, r.Body)
	}
	o := e.client().mustRegister("pack-other@example.com")
	if r := o.do("GET", "/pack-links/"+tok+"/download.zip", nil); r.Status != http.StatusNotFound {
		t.Fatalf("another org used the link: %d", r.Status)
	}
	e.clock.Advance(8 * 24 * time.Hour)
	c2 := e.client()
	if r := c2.do("POST", "/auth/login", map[string]any{"email": "pack-duration@example.com", "password": "correct horse battery"}); r.Status != http.StatusOK {
		t.Fatalf("login: %d", r.Status)
	} else {
		c2.csrf = r.json(t)["csrf"].(string)
	}
	if r := c2.do("GET", "/pack-links/"+tok+"/download.zip", nil); r.Status != http.StatusGone {
		t.Fatalf("expired link: %d", r.Status)
	}
}

// ---------- register-blocking rules decided before rendering (PG-L09) ----------

// blockingCompliance reports owner register-blocking rules from validation.
type blockingCompliance struct {
	fakeCompliance
	blocks []workforce.RuleBlock
}

func (b blockingCompliance) Validate(ds workforce.Dataset, locs []workforce.Location, periods []string, tier string) workforce.ValidationReport {
	r := b.fakeCompliance.Validate(ds, locs, periods, tier)
	for _, x := range b.blocks {
		if x.StopRun {
			r.StopRunBy = append(r.StopRunBy, x)
		} else {
			r.RegisterBlocks = append(r.RegisterBlocks, x)
		}
	}
	return r
}

func newEnvComp(t *testing.T, comp workforce.Compliance) *testEnv {
	t.Helper()
	dir := t.TempDir()
	clock := &testClock{t: time.Date(2026, 10, 18, 9, 0, 0, 0, time.UTC)}
	rend := &fakeRenderer{}
	srv, err := NewServer(Config{DataDir: dir, Clock: clock.Now, TestModePayments: true}, newFakeLib(), rend, comp)
	if err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	mux.Handle("/api/v2/", srv.Handler())
	hs := httptest.NewServer(mux)
	e := &testEnv{t: t, srv: srv, http: hs, rend: rend, clock: clock, dir: dir}
	t.Cleanup(func() { hs.Close(); srv.Close() })
	return e
}

func TestFullyBlockedBundleFinishesAtOnce(t *testing.T) {
	e := newEnvComp(t, blockingCompliance{blocks: []workforce.RuleBlock{{RuleID: "R-STOP-01", Message: "Wage below the minimum wage", StopRun: true, FixHint: "correct the basic wage"}}})
	c := e.client().mustRegister("blocked-all@example.com")
	ds := c.sample()
	start := time.Now()
	r := c.do("POST", "/bundles", map[string]any{"dataset_id": ds, "period_from": "2025-10", "period_to": "2026-09"})
	if r.Status != http.StatusAccepted {
		t.Fatalf("%d %s", r.Status, r.Body)
	}
	m := r.json(t)
	if m["status"] != "blocked" {
		t.Fatalf("create answered %v, want blocked at once", m["status"])
	}
	b := c.do("GET", "/bundles/"+m["id"].(string), nil).json(t)
	if took := time.Since(start); took > 5*time.Second {
		t.Fatalf("took %v", took)
	}
	if b["status"] != "blocked" || b["finished_at"] == nil || !strings.Contains(b["error"].(string), "R-STOP-01: Wage below the minimum wage") {
		t.Fatalf("bundle: %v %v", b["status"], b["error"])
	}
	if int(b["failed"].(float64)) != int(b["total"].(float64)) {
		t.Fatalf("failed %v of %v", b["failed"], b["total"])
	}
	for _, raw := range b["items"].([]any) {
		it := raw.(map[string]any)
		if !strings.HasPrefix(it["blocked"].(string), "blocked — validation rule R-STOP-01") {
			t.Fatalf("item reason: %v", it["blocked"])
		}
	}
	if n := len(e.rend.requests()); n != 0 {
		t.Fatalf("%d blocked items were rendered", n)
	}
	// It holds no queue slot: three more bundles can still be started.
	if bs, _ := e.srv.repo.ListBundlesByStatus("queued", "running"); len(bs) != 0 {
		t.Fatalf("active bundles: %d", len(bs))
	}
	if !strings.Contains(string(c.do("GET", "/notifications", nil).Body), "Register pack blocked") {
		t.Fatal("no notification")
	}
}

func TestPartlyBlockedBundleSkipsBlockedItems(t *testing.T) {
	e := newEnvComp(t, blockingCompliance{})
	c := e.client().mustRegister("blocked-part@example.com")
	ds := c.sample()
	blr := firstLocation(t, c, "Bengaluru HQ office")
	e.srv.comp = blockingCompliance{blocks: []workforce.RuleBlock{{RuleID: "R-PF-02", Message: "PF wages missing", Registers: []string{"ALL"}, LocationID: blr}}}
	r := c.do("POST", "/bundles", map[string]any{"dataset_id": ds, "period_from": "2025-10", "period_to": "2025-10"})
	if r.Status != http.StatusAccepted {
		t.Fatalf("%d %s", r.Status, r.Body)
	}
	b := waitLong(t, c, r.json(t)["id"].(string))
	blocked, done := 0, 0
	for _, raw := range b["items"].([]any) {
		it := raw.(map[string]any)
		if it["location_id"] == blr {
			blocked++
			if it["blocked"] == nil || it["status"] != "failed" {
				t.Fatalf("Bengaluru item not blocked: %v", it)
			}
		} else if it["status"] == "done" {
			done++
		}
	}
	for _, q := range e.rend.requests() {
		if q.Location.ID == blr {
			t.Fatal("a blocked item was rendered")
		}
	}
	if blocked == 0 || done == 0 || b["status"] != "partial" {
		t.Fatalf("blocked %d done %d status %v", blocked, done, b["status"])
	}
}
