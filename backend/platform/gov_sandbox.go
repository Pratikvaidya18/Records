// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

// GOV03 sandbox and regression evidence. A run takes the current drafts of
// a release (or a hand-picked set of layouts, rules and configurations),
// runs every stored test case through the statutory renderer's dry run,
// renders one real page snapshot per layout, runs the validation engine on
// the synthetic demo dataset with the published rules (baseline) and with
// the draft rules layered on top (candidate), and stores the diff with who
// ran it, when, and the hashes of every input and the result. Evidence is
// bound to the exact content hash: any later edit makes it stale.

import (
	"context"
	"fmt"
	"net/http"
	"sort"
	"strings"
	"time"

	"interim-registers/compliance"
	"interim-registers/render"
	"interim-registers/statutory"
	"interim-registers/workforce"
)

type govOutputDiff struct {
	Baseline       string   `json:"baseline"`
	RowsBefore     int      `json:"rows_before"`
	RowsAfter      int      `json:"rows_after"`
	ColumnsAdded   []string `json:"columns_added"`
	ColumnsRemoved []string `json:"columns_removed"`
	CellsChanged   int      `json:"cells_changed"`
	Samples        []string `json:"samples"`
}

type govSandboxLayout struct {
	LayoutID  string               `json:"layout_id"`
	FormatID  string               `json:"format_id"`
	Title     string               `json:"title"`
	Revision  int                  `json:"revision"`
	Hash      string               `json:"hash"`
	Issues    []govIssue           `json:"issues"`
	Tests     []govTestResult      `json:"tests"`
	Missing   []govMissingByColumn `json:"missing_bindings"`
	Baseline  string               `json:"baseline"`
	Diffs     []govOutputDiff      `json:"diffs"`
	PDFSHA256 string               `json:"pdf_sha256"`
	Pages     int                  `json:"pages"`
	PageSize  string               `json:"page_size"`
	RenderErr string               `json:"render_error,omitempty"`
	Passed    bool                 `json:"passed"`
}

type govFindingDiff struct {
	Key      string `json:"key"`
	Check    string `json:"check"`
	Employee string `json:"employee,omitempty"`
	Period   string `json:"period,omitempty"`
	Severity string `json:"severity"`
	Before   string `json:"before,omitempty"`
	After    string `json:"after,omitempty"`
}

type govParamDiff struct {
	Key    string `json:"key"`
	Before string `json:"before"`
	After  string `json:"after"`
}

type govSandboxRuleItem struct {
	ID       string     `json:"id"`
	Key      string     `json:"key"`
	Scope    string     `json:"scope"`
	Value    string     `json:"value"`
	Interval string     `json:"interval"`
	Issues   []govIssue `json:"issues"`
}

type govSandboxRules struct {
	Rules       []govSandboxRuleItem `json:"rules"`
	Dataset     string               `json:"dataset"`
	DatasetHash string               `json:"dataset_hash"`
	Periods     []string             `json:"periods"`
	Tier        string               `json:"tier"`
	Baseline    map[string]int       `json:"baseline"`
	Candidate   map[string]int       `json:"candidate"`
	Added       []govFindingDiff     `json:"added"`
	Removed     []govFindingDiff     `json:"removed"`
	Changed     []govFindingDiff     `json:"changed"`
	Params      []govParamDiff       `json:"parameters_changed"`
	Error       string               `json:"error,omitempty"`
	Passed      bool                 `json:"passed"`
}

type govSandboxConfig struct {
	ID      string         `json:"id"`
	Issues  []govIssue     `json:"issues"`
	Changed []govParamDiff `json:"changed"`
	Passed  bool           `json:"passed"`
}

// releaseContent resolves the current drafts behind a set of items and the
// content hash that evidence and submission are bound to.
func govResolveItems(g *govState, set govItemSet) ([]GovReleaseItem, *apiError) {
	layoutIDs, ruleIDs, configIDs := set.Layouts, set.Rules, set.Configs
	var items []GovReleaseItem
	seen := map[string]bool{}
	for _, id := range layoutIDs {
		l, ok := g.Layouts[id]
		if !ok || l.Status == "archived" {
			return nil, errf(http.StatusUnprocessableEntity, "unknown_layout", "layout %s not found", truncate(id, 40))
		}
		if seen["l"+id] {
			continue
		}
		seen["l"+id] = true
		items = append(items, GovReleaseItem{Kind: "layout", ID: id, Revision: l.Revision, Hash: l.Hash, Label: l.Draft.Entry.FormCode + " · " + l.Draft.Entry.Title,
			FormatID: l.FormatID, Scope: l.Scope})
	}
	for _, id := range ruleIDs {
		r, ok := g.Rules[id]
		if !ok {
			return nil, errf(http.StatusUnprocessableEntity, "unknown_rule", "rule version %s not found", truncate(id, 40))
		}
		if seen["r"+id] {
			continue
		}
		seen["r"+id] = true
		items = append(items, GovReleaseItem{Kind: "rule", ID: id, Hash: r.Hash, Label: fmt.Sprintf("%s [%s] = %s from %s", r.Param.Key, r.Param.Jurisdiction, r.Param.Value, r.Param.EffectiveFrom)})
	}
	for _, id := range configIDs {
		c, ok := g.Configs[id]
		if !ok {
			return nil, errf(http.StatusUnprocessableEntity, "unknown_config", "configuration %s not found", truncate(id, 40))
		}
		if seen["c"+id] {
			continue
		}
		seen["c"+id] = true
		items = append(items, GovReleaseItem{Kind: "config", ID: id, Hash: c.Hash, Label: fmt.Sprintf("Screen labels (%d) and workflow toggles (%d)", len(c.Labels), len(c.Workflow))})
	}
	for _, id := range set.Changes {
		c, ok := g.Changes[id]
		if !ok {
			return nil, errf(http.StatusUnprocessableEntity, "unknown_change", "library change %s not found", truncate(id, 40))
		}
		if seen["x"+id] {
			continue
		}
		seen["x"+id] = true
		items = append(items, GovReleaseItem{Kind: "change", ID: id, Hash: c.Hash, Label: govChangeLabel(c)})
	}
	if len(items) == 0 {
		return nil, errf(http.StatusUnprocessableEntity, "empty", "choose at least one layout, rule version, configuration or library change")
	}
	return items, nil
}

func govContentHash(items []GovReleaseItem) string {
	type k struct {
		Kind, ID, Hash string
		Revision       int
	}
	var ks []k
	for _, it := range items {
		ks = append(ks, k{it.Kind, it.ID, it.Hash, it.Revision})
	}
	sort.Slice(ks, func(i, j int) bool { return ks[i].Kind+ks[i].ID < ks[j].Kind+ks[j].ID })
	return govHashJSON(ks)
}

// govItemSet names the drafts a release or sandbox run covers.
type govItemSet struct {
	Layouts []string `json:"layout_ids"`
	Rules   []string `json:"rule_ids"`
	Configs []string `json:"config_ids"`
	Changes []string `json:"change_ids"`
}

func govItemIDs(items []GovReleaseItem) (set govItemSet) {
	for _, it := range items {
		switch it.Kind {
		case "change":
			set.Changes = append(set.Changes, it.ID)
		case "layout":
			set.Layouts = append(set.Layouts, it.ID)
		case "rule":
			set.Rules = append(set.Rules, it.ID)
		case "config":
			set.Configs = append(set.Configs, it.ID)
		}
	}
	return
}

// ---------- run ----------

type govRunReq struct {
	ReleaseID string   `json:"release_id"`
	LayoutIDs []string `json:"layout_ids"`
	RuleIDs   []string `json:"rule_ids"`
	ConfigIDs []string `json:"config_ids"`
	ChangeIDs []string `json:"change_ids"`
}

func (s *Server) handleGovCreateRun(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	if e := govGuard(a); e != nil {
		return e
	}
	var req govRunReq
	if e := decodeJSON(r, &req); e != nil {
		return e
	}
	var items []GovReleaseItem
	var layouts []GovLayout
	var rules []GovRule
	var configs []GovConfig
	var changes []GovChange
	var published []compliance.Param
	var active GovConfig
	var e *apiError
	var pubs []GovLibraryPublication
	s.repo.GovRead(func(g *govState) {
		if req.ReleaseID != "" {
			rel, ok := g.Releases[req.ReleaseID]
			if !ok {
				e = errNotFoundAPI
				return
			}
			set := govItemIDs(rel.Items)
			req.LayoutIDs, req.RuleIDs, req.ConfigIDs, req.ChangeIDs = set.Layouts, set.Rules, set.Configs, set.Changes
		}
		items, e = govResolveItems(g, govItemSet{req.LayoutIDs, req.RuleIDs, req.ConfigIDs, req.ChangeIDs})
		if e != nil {
			return
		}
		for _, it := range items {
			switch it.Kind {
			case "layout":
				layouts = append(layouts, g.Layouts[it.ID])
			case "rule":
				rules = append(rules, g.Rules[it.ID])
			case "config":
				configs = append(configs, g.Configs[it.ID])
			case "change":
				changes = append(changes, g.Changes[it.ID])
			}
		}
		published = govPublishedOverlay(g)
		active, _ = govActiveConfig(g)
		pubs = append(pubs, g.Publications...)
	})
	if e != nil {
		return e
	}
	ctx, cancel := context.WithTimeout(r.Context(), 3*time.Minute)
	defer cancel()
	run := GovSandboxRun{ID: newID("sbx_"), ReleaseID: req.ReleaseID, ContentHash: govContentHash(items), Datasets: map[string]string{"synthetic_demo": govDemoSet().hash},
		Layouts: []govSandboxLayout{}, RanBy: a.User.ID, RanByName: govActorName(a), RanAt: s.now()}
	for _, it := range items {
		it.Layout, it.Rule, it.Config = nil, nil, nil
		run.Items = append(run.Items, it)
	}
	passed := true
	for _, l := range layouts {
		res := s.govSandboxLayout(ctx, l, pubs)
		passed = passed && res.Passed
		run.Layouts = append(run.Layouts, res)
	}
	if len(rules) > 0 {
		res := s.govSandboxRules(rules, published)
		passed = passed && res.Passed
		run.Rules = &res
	}
	var cfgResults []govSandboxConfig
	for _, c := range configs {
		issues := govConfigIssues(c.Labels, c.Workflow)
		sc := govSandboxConfig{ID: c.ID, Issues: issues, Changed: []govParamDiff{}, Passed: govConfigRejected(issues) == nil}
		for id, v := range c.Labels {
			if active.Labels[id] != v {
				sc.Changed = append(sc.Changed, govParamDiff{Key: "label " + id, Before: govOrDefault(active.Labels[id], govScreens[id]), After: v})
			}
		}
		for k, v := range c.Workflow {
			if active.Workflow[k] != v {
				sc.Changed = append(sc.Changed, govParamDiff{Key: "toggle " + k, Before: fmt.Sprint(active.Workflow[k]), After: fmt.Sprint(v)})
			}
		}
		sort.Slice(sc.Changed, func(i, j int) bool { return sc.Changed[i].Key < sc.Changed[j].Key })
		passed = passed && sc.Passed
		cfgResults = append(cfgResults, sc)
	}
	// Library changes count toward the verdict: a release's review accepts
	// only a "passed" run as evidence.
	if len(changes) > 0 {
		res := s.govSandboxChanges(changes)
		passed = passed && res.Passed
		run.Library = &res
	}
	run.Status = "passed"
	if !passed {
		run.Status = "failed"
	}
	for _, l := range run.Layouts {
		if l.RenderErr != "" {
			run.Status = "error"
		}
	}
	run.Configs = cfgResults
	run.Summary = govSummariseRun(run, cfgResults)
	run.ResultHash = govHashJSON([]any{run.Layouts, run.Rules, run.Configs, run.Library, run.Status})
	stored := run
	if err := s.repo.GovMutate(func(g *govState) error {
		g.Runs[stored.ID] = stored
		govPruneRuns(g, 200)
		return nil
	}); err != nil {
		return repoErr(err)
	}
	v := govRunView(run, items)
	writeJSON(w, http.StatusCreated, v)
	return nil
}

func govOrDefault(v, d string) string {
	if v == "" {
		return d
	}
	return v
}

func govPruneRuns(g *govState, keep int) {
	if len(g.Runs) <= keep {
		return
	}
	var runs []GovSandboxRun
	for _, r := range g.Runs {
		runs = append(runs, r)
	}
	sort.Slice(runs, func(i, j int) bool { return runs[i].RanAt.After(runs[j].RanAt) })
	used := map[string]bool{}
	for _, rel := range g.Releases {
		used[rel.EvidenceID] = true
	}
	for _, r := range runs[keep:] {
		if !used[r.ID] {
			delete(g.Runs, r.ID)
		}
	}
}

func govSummariseRun(run GovSandboxRun, cfgs []govSandboxConfig) string {
	var parts []string
	for _, l := range run.Layouts {
		pass := 0
		for _, t := range l.Tests {
			if t.Passed {
				pass++
			}
		}
		parts = append(parts, fmt.Sprintf("%s: %d of %d tests passed", l.Title, pass, len(l.Tests)))
	}
	if run.Rules != nil {
		parts = append(parts, fmt.Sprintf("rules: %d findings added, %d removed, %d changed on the demo dataset", len(run.Rules.Added), len(run.Rules.Removed), len(run.Rules.Changed)))
	}
	for _, c := range cfgs {
		parts = append(parts, fmt.Sprintf("configuration: %d changes", len(c.Changed)))
	}
	return strings.Join(parts, "; ")
}

func (s *Server) govSandboxLayout(ctx context.Context, l GovLayout, pubs []GovLibraryPublication) govSandboxLayout {
	v := s.govValidateLayout(ctx, l)
	res := govSandboxLayout{LayoutID: l.ID, FormatID: l.FormatID, Title: l.Draft.Entry.Title, Revision: l.Revision, Hash: l.Hash, Issues: v.Issues,
		Tests: v.Tests, Missing: v.Missing, Diffs: []govOutputDiff{}, PageSize: v.PageSize, Pages: v.Pages}
	if res.Issues == nil {
		res.Issues = []govIssue{}
	}
	// Baseline: the active published version, else the format it was copied from.
	var baseEntry *workforce.FormatEntry
	var basePage GovLayoutPage
	for _, p := range pubs {
		if p.FormatID == l.FormatID && p.Status == "active" {
			e := p.Entry
			baseEntry, basePage = &e, p.Page
			res.Baseline = fmt.Sprintf("published version %d", p.Version)
		}
	}
	if baseEntry == nil && l.Base != nil {
		e := govCloneEntry(*l.Base)
		baseEntry, basePage = &e, l.Draft.Page
		res.Baseline = "original format " + l.Base.ID
	}
	if res.Baseline == "" {
		res.Baseline = "none: a new format"
	}
	ins, ok := s.rend.(govInspector)
	if ok && baseEntry != nil {
		for i, t := range l.Draft.Tests {
			if i >= len(v.Tests) {
				break
			}
			before := s.govRunTest(ctx, ins, *baseEntry, basePage, GovLayoutTest{ID: t.ID, Dataset: t.Dataset, Location: t.Location, Period: t.Period})
			res.Diffs = append(res.Diffs, govDiffOutputs(t.Name, before, v.Tests[i]))
		}
	}
	for i := range res.Tests {
		res.Tests[i].Cells = nil
	}
	// One real page snapshot through the PDF engine.
	if len(l.Draft.Tests) > 0 && len(l.Draft.Entry.Columns) > 0 && v.Counts["error"] == 0 {
		rr, err := govDemoSet().request(govBuildEntry(l, "builder_draft"), l.Draft.Tests[0])
		if err == nil {
			rr.PreparedAt = time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC) // reproducible snapshot
			out, err := safeRender(statutory.WithPageSetup(ctx, l.Draft.Page.setup()), s.rend, rr)
			if err != nil {
				res.RenderErr = truncate(err.Error(), 300)
			} else {
				res.PDFSHA256, res.Pages = out.PDFSHA256, out.Pages
			}
		}
	}
	res.Passed = v.OK && res.RenderErr == ""
	return res
}

func govDiffOutputs(name string, before, after govTestResult) govOutputDiff {
	d := govOutputDiff{Baseline: name, RowsBefore: len(before.Cells), RowsAfter: len(after.Cells), ColumnsAdded: []string{}, ColumnsRemoved: []string{}, Samples: []string{}}
	bi := map[string]int{}
	for i, k := range before.Columns {
		bi[k] = i
	}
	ai := map[string]int{}
	for i, k := range after.Columns {
		ai[k] = i
		if _, ok := bi[k]; !ok {
			d.ColumnsAdded = append(d.ColumnsAdded, k)
		}
	}
	for _, k := range before.Columns {
		if _, ok := ai[k]; !ok {
			d.ColumnsRemoved = append(d.ColumnsRemoved, k)
		}
	}
	for k, j := range ai {
		i, ok := bi[k]
		if !ok {
			continue
		}
		for r := 0; r < len(after.Cells) && r < len(before.Cells); r++ {
			var x, y string
			if i < len(before.Cells[r]) {
				x = before.Cells[r][i]
			}
			if j < len(after.Cells[r]) {
				y = after.Cells[r][j]
			}
			if x != y {
				d.CellsChanged++
				if len(d.Samples) < 5 {
					d.Samples = append(d.Samples, fmt.Sprintf("row %d, %s: %q → %q", r+1, k, x, y))
				}
			}
		}
	}
	sort.Strings(d.ColumnsAdded)
	sort.Strings(d.ColumnsRemoved)
	sort.Strings(d.Samples)
	return d
}

func govFindingKey(f workforce.Finding) string {
	return strings.Join([]string{f.Check, f.Employee, f.LocationID, f.Period, f.Field}, "|")
}

func (s *Server) govSandboxRules(rules []GovRule, published []compliance.Param) govSandboxRules {
	demo := govDemoSet()
	res := govSandboxRules{Dataset: "synthetic demo company", DatasetHash: demo.hash, Periods: demo.ds.Periods, Tier: workforce.TierPlatinum,
		Added: []govFindingDiff{}, Removed: []govFindingDiff{}, Changed: []govFindingDiff{}, Params: []govParamDiff{}, Rules: []govSandboxRuleItem{}}
	res.Passed = true
	var overlay []compliance.Param
	for _, r := range rules {
		rc, _ := s.govCheckRule(govRuleReqFrom(r), r.ID)
		item := govSandboxRuleItem{ID: r.ID, Key: r.Param.Key, Scope: strings.Trim(r.Param.Jurisdiction+" "+r.Param.Category, " "), Value: r.Param.Value,
			Interval: govInterval(r.Param), Issues: rc.Issues}
		if r.Status == "published" {
			item.Issues = []govIssue{}
		}
		if govRuleRejected(rc) != nil && r.Status != "published" {
			res.Passed = false
		}
		res.Rules = append(res.Rules, item)
		overlay = append(overlay, r.Param)
	}
	base, err := s.govBaseEngine()
	if err != nil {
		res.Error, res.Passed = err.Error(), false
		return res
	}
	baseline, err := base.WithOverlay(published)
	if err != nil {
		res.Error, res.Passed = "baseline: "+err.Error(), false
		return res
	}
	candidate, err := base.WithOverlay(append(append([]compliance.Param(nil), published...), overlay...))
	if err != nil {
		res.Error, res.Passed = "the draft rules cannot be layered: "+err.Error(), false
		return res
	}
	before := baseline.Validate(demo.ds, demo.locs, demo.ds.Periods, workforce.TierPlatinum)
	after := candidate.Validate(demo.ds, demo.locs, demo.ds.Periods, workforce.TierPlatinum)
	res.Baseline = map[string]int{"checks_run": before.ChecksRun, "checks_passed": before.ChecksPassed, "findings": len(before.Findings)}
	res.Candidate = map[string]int{"checks_run": after.ChecksRun, "checks_passed": after.ChecksPassed, "findings": len(after.Findings)}
	bm := map[string]workforce.Finding{}
	for _, f := range before.Findings {
		bm[govFindingKey(f)] = f
	}
	am := map[string]workforce.Finding{}
	for _, f := range after.Findings {
		k := govFindingKey(f)
		am[k] = f
		o, ok := bm[k]
		switch {
		case !ok:
			res.Added = append(res.Added, govFindingDiff{Key: k, Check: f.Check, Employee: f.Employee, Period: f.Period, Severity: f.Severity, After: f.Message})
		case o.Message != f.Message || o.Observed != f.Observed || o.Expected != f.Expected:
			res.Changed = append(res.Changed, govFindingDiff{Key: k, Check: f.Check, Employee: f.Employee, Period: f.Period, Severity: f.Severity, Before: o.Message, After: f.Message})
		}
	}
	for k, f := range bm {
		if _, ok := am[k]; !ok {
			res.Removed = append(res.Removed, govFindingDiff{Key: k, Check: f.Check, Employee: f.Employee, Period: f.Period, Severity: f.Severity, Before: f.Message})
		}
	}
	for _, l := range [][]govFindingDiff{res.Added, res.Removed, res.Changed} {
		sort.Slice(l, func(i, j int) bool { return l[i].Key < l[j].Key })
	}
	pb := map[string]string{}
	for _, p := range before.Parameters {
		pb[p.Key+"@"+p.EffectiveFrom] = p.Value
	}
	pa := map[string]string{}
	for _, p := range after.Parameters {
		pa[p.Key+"@"+p.EffectiveFrom] = p.Value
	}
	for k, v := range pa {
		if pb[k] != v {
			res.Params = append(res.Params, govParamDiff{Key: k, Before: pb[k], After: v})
		}
	}
	for k, v := range pb {
		if _, ok := pa[k]; !ok {
			res.Params = append(res.Params, govParamDiff{Key: k, Before: v, After: ""})
		}
	}
	sort.Slice(res.Params, func(i, j int) bool { return res.Params[i].Key < res.Params[j].Key })
	return res
}

// ---------- read ----------

// evidenceState says whether a run still matches the current drafts.
func govEvidenceState(g *govState, run GovSandboxRun) string {
	items, e := govResolveItems(g, govItemIDs(run.Items))
	if e != nil {
		return "stale"
	}
	if govContentHash(items) != run.ContentHash {
		return "stale"
	}
	return "current"
}

func govRunView(run GovSandboxRun, items []GovReleaseItem) map[string]any {
	return map[string]any{"id": run.ID, "release_id": run.ReleaseID, "items": run.Items, "content_hash": run.ContentHash, "dataset_hashes": run.Datasets,
		"status": run.Status, "summary": run.Summary, "layouts": run.Layouts, "rules": run.Rules, "configs": run.Configs, "library": run.Library, "result_hash": run.ResultHash,
		"ran_by_name": run.RanByName, "ran_at": run.RanAt,
		"note": "Synthetic fixtures only. A green run proves the outputs match their stated test values for the stated scope; it does not prove legal correctness."}
}

func (s *Server) handleGovListRuns(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	if e := govGuard(a); e != nil {
		return e
	}
	rel := r.URL.Query().Get("release_id")
	out := []map[string]any{}
	s.repo.GovRead(func(g *govState) {
		var runs []GovSandboxRun
		for _, x := range g.Runs {
			if rel == "" || x.ReleaseID == rel {
				runs = append(runs, x)
			}
		}
		sort.Slice(runs, func(i, j int) bool { return runs[i].RanAt.After(runs[j].RanAt) })
		for _, x := range runs {
			out = append(out, map[string]any{"id": x.ID, "release_id": x.ReleaseID, "status": x.Status, "summary": x.Summary, "ran_by_name": x.RanByName,
				"ran_at": x.RanAt, "content_hash": x.ContentHash, "result_hash": x.ResultHash, "items": x.Items, "freshness": govEvidenceState(g, x)})
		}
	})
	writeJSON(w, http.StatusOK, map[string]any{"items": out})
	return nil
}

func (s *Server) handleGovGetRun(w http.ResponseWriter, r *http.Request, p params, a *authCtx) *apiError {
	if e := govGuard(a); e != nil {
		return e
	}
	var run GovSandboxRun
	var ok bool
	var fresh string
	s.repo.GovRead(func(g *govState) {
		run, ok = g.Runs[p["id"]]
		if ok {
			fresh = govEvidenceState(g, run)
		}
	})
	if !ok {
		return errNotFoundAPI
	}
	v := govRunView(run, nil)
	v["freshness"] = fresh
	writeJSON(w, http.StatusOK, v)
	return nil
}

var _ = render.Blocker{}
