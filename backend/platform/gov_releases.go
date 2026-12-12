// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

// GOV04 review, publication and rollback. A release bundles draft layouts,
// rule versions and configurations. Separation of duties is enforced here,
// on the server, for every release: the maker (who created and submitted
// it) cannot review it, and neither the maker nor the checker can publish
// it. Submission requires passed sandbox evidence for the exact content;
// what the checker approved is frozen and is exactly what is published.
// Publishing creates a new library version per layout, layers the rule
// versions over the embedded parameters and activates the configuration;
// rollback restores the previous published versions and keeps the full
// history. Approved historical outputs are never rewritten.
//
// Workstream B's Approval API was not merged when this was built, so
// release review is implemented here (see CONTRACTS_PHASE2.md).

import (
	"fmt"
	"net/http"
	"sort"
	"strings"

	"interim-registers/editor"
)

var govOpenReleaseStatuses = []string{"draft", "in_review", "changes_requested", "approved"}

func govCanMake(a *authCtx) bool {
	return a.can("layout.write") || a.can("rule.write") || a.can("configuration.write")
}

// govReleaseEvent appends an event to a release history.
func govReleaseEvent(rel *GovRelease, a *authCtx, action, note string, s *Server) {
	rel.History = append(rel.History, GovReleaseEvent{At: s.now(), By: a.User.ID, ByName: govActorName(a), Action: action, Note: truncate(strings.TrimSpace(note), 1000)})
	rel.UpdatedAt = s.now()
}

type govReleaseReq struct {
	Title     string   `json:"title"`
	Note      string   `json:"note"`
	LayoutIDs []string `json:"layout_ids"`
	RuleIDs   []string `json:"rule_ids"`
	ConfigIDs []string `json:"config_ids"`
	ChangeIDs []string `json:"change_ids"`
}

// checkItemsFree: an item can be in only one open release at a time, and
// rules and configurations must still be drafts.
func govCheckItemsFree(g *govState, items []GovReleaseItem, self string) *apiError {
	for _, it := range items {
		switch it.Kind {
		case "rule":
			if g.Rules[it.ID].Status != "draft" {
				return errf(http.StatusConflict, "not_draft", "rule version %s is %s, not a draft", it.Label, g.Rules[it.ID].Status)
			}
		case "config":
			if g.Configs[it.ID].Status != "draft" {
				return errf(http.StatusConflict, "not_draft", "configuration %s is %s, not a draft", it.ID, g.Configs[it.ID].Status)
			}
		case "change":
			if g.Changes[it.ID].Status != "draft" {
				return errf(http.StatusConflict, "not_draft", "library change %s is %s, not a draft", it.Label, g.Changes[it.ID].Status)
			}
		}
		for _, rel := range g.Releases {
			if rel.ID == self || !contains(govOpenReleaseStatuses, rel.Status) {
				continue
			}
			for _, x := range rel.Items {
				if x.Kind == it.Kind && x.ID == it.ID {
					return errf(http.StatusConflict, "in_other_release", "%s is already in the open release %q", it.Label, rel.Title)
				}
			}
		}
	}
	return nil
}

func (s *Server) handleGovCreateRelease(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	if e := govGuard(a); e != nil {
		return e
	}
	if !govCanMake(a) {
		return errForbidden("layout.write")
	}
	var req govReleaseReq
	if e := decodeJSON(r, &req); e != nil {
		return e
	}
	title := strings.TrimSpace(req.Title)
	if title == "" || len(title) > 160 {
		return errf(http.StatusUnprocessableEntity, "invalid_title", "give the release a title (at most 160 characters)")
	}
	var out GovRelease
	var ae *apiError
	err := s.repo.GovMutate(func(g *govState) error {
		items, e := govResolveItems(g, govItemSet{req.LayoutIDs, req.RuleIDs, req.ConfigIDs, req.ChangeIDs})
		if e == nil {
			e = govCheckItemsFree(g, items, "")
		}
		if e != nil {
			ae = e
			return ErrConflict
		}
		rel := GovRelease{ID: newID("rel_"), Title: title, Note: truncate(strings.TrimSpace(req.Note), 2000), Items: items, ContentHash: govContentHash(items),
			Status: "draft", MakerID: a.User.ID, MakerName: govActorName(a), CreatedAt: s.now(), History: []GovReleaseEvent{}}
		govReleaseEvent(&rel, a, "created", "", s)
		g.Releases[rel.ID] = rel
		out = rel
		return nil
	})
	if ae != nil {
		return ae
	}
	if err != nil {
		return repoErr(err)
	}
	writeJSON(w, http.StatusCreated, s.govReleaseView(out))
	return nil
}

// releaseView adds the evidence and freshness the screens need.
func (s *Server) govReleaseView(rel GovRelease) map[string]any {
	var ev *GovSandboxRun
	var fresh, live string
	var runs []map[string]any
	s.repo.GovRead(func(g *govState) {
		if run, ok := g.Runs[rel.EvidenceID]; ok {
			ev = &run
		}
		if rel.Status == "draft" || rel.Status == "changes_requested" {
			if items, e := govResolveItems(g, govItemIDs(rel.Items)); e == nil {
				live = govContentHash(items)
			}
			// latest run for the current content
			var best *GovSandboxRun
			for _, run := range g.Runs {
				if run.ContentHash == live && (best == nil || run.RanAt.After(best.RanAt)) {
					x := run
					best = &x
				}
			}
			if best != nil {
				ev = best
			}
		}
		if ev != nil {
			if rel.Status == "draft" || rel.Status == "changes_requested" {
				fresh = govEvidenceState(g, *ev)
			} else if ev.ContentHash == rel.ContentHash {
				fresh = "current"
			} else {
				fresh = "stale"
			}
		}
		for _, run := range g.Runs {
			if run.ReleaseID == rel.ID {
				runs = append(runs, map[string]any{"id": run.ID, "status": run.Status, "ran_at": run.RanAt, "ran_by_name": run.RanByName,
					"content_hash": run.ContentHash, "result_hash": run.ResultHash})
			}
		}
	})
	sort.Slice(runs, func(i, j int) bool { return fmt.Sprint(runs[i]["ran_at"]) > fmt.Sprint(runs[j]["ran_at"]) })
	items := make([]map[string]any, 0, len(rel.Items))
	for _, it := range rel.Items {
		m := map[string]any{"kind": it.Kind, "id": it.ID, "revision": it.Revision, "hash": it.Hash, "label": it.Label, "format_id": it.FormatID, "scope": it.Scope}
		if it.Layout != nil {
			s.repo.GovRead(func(g *govState) {
				m["timeline"] = govTimeline(g, it.Layout.FormatID)
				if d, v, ok := govPublishedDraft(g, it.Layout.ID); ok {
					m["changes_from_published"], m["published_version"] = govDiffDrafts(d, it.Layout.Draft), v
				}
			})
			m["entry"] = govBuildEntry(*it.Layout, "builder_draft")
			m["target_org_name"] = it.Layout.TargetOrgName
			if it.Layout.Base != nil {
				m["changes_from_base"] = govDiffDrafts(GovLayoutDraft{DocType: it.Layout.Draft.DocType, Entry: *it.Layout.Base, Page: it.Layout.Draft.Page, Tests: it.Layout.Draft.Tests}, it.Layout.Draft)
			}
		}
		if it.Rule != nil {
			m["rule"] = govRuleView(*it.Rule)
		}
		if it.Config != nil {
			m["config"] = govConfigView(*it.Config)
		}
		if it.Change != nil {
			m["change"] = *it.Change
		}
		items = append(items, m)
	}
	var impact map[string]int
	s.repo.GovRead(func(g *govState) { impact = govReleaseImpact(rel.Items, g) })
	var evView any
	if ev != nil {
		evView = govRunView(*ev, nil)
	}
	if runs == nil {
		runs = []map[string]any{}
	}
	return map[string]any{"id": rel.ID, "title": rel.Title, "note": rel.Note, "items": items, "content_hash": rel.ContentHash, "live_content_hash": live,
		"status": rel.Status, "maker_id": rel.MakerID, "maker_name": rel.MakerName, "checker_id": rel.CheckerID, "checker_name": rel.CheckerName,
		"publisher_id": rel.PublisherID, "publisher_name": rel.PublisherName, "evidence": evView, "evidence_freshness": fresh, "runs": runs,
		"history": rel.History, "publications": rel.Publications, "impact": impact, "created_at": rel.CreatedAt, "updated_at": rel.UpdatedAt}
}

func (s *Server) handleGovListReleases(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	if e := govGuard(a); e != nil {
		return e
	}
	var rels []GovRelease
	s.repo.GovRead(func(g *govState) {
		for _, x := range g.Releases {
			rels = append(rels, x)
		}
	})
	sort.Slice(rels, func(i, j int) bool { return rels[i].UpdatedAt.After(rels[j].UpdatedAt) })
	out := []map[string]any{}
	for _, x := range rels {
		out = append(out, map[string]any{"id": x.ID, "title": x.Title, "status": x.Status, "items": len(x.Items), "maker_name": x.MakerName,
			"checker_name": x.CheckerName, "publisher_name": x.PublisherName, "updated_at": x.UpdatedAt, "labels": govReleaseLabels(x)})
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": out})
	return nil
}

func govReleaseLabels(x GovRelease) []string {
	var out []string
	for _, it := range x.Items {
		out = append(out, it.Label)
	}
	return out
}

func (s *Server) govGetRelease(id string) (GovRelease, *apiError) {
	var rel GovRelease
	var ok bool
	s.repo.GovRead(func(g *govState) { rel, ok = g.Releases[id] })
	if !ok {
		return rel, errNotFoundAPI
	}
	return rel, nil
}

func (s *Server) handleGovGetRelease(w http.ResponseWriter, r *http.Request, p params, a *authCtx) *apiError {
	if e := govGuard(a); e != nil {
		return e
	}
	rel, e := s.govGetRelease(p["id"])
	if e != nil {
		return e
	}
	writeJSON(w, http.StatusOK, s.govReleaseView(rel))
	return nil
}

// mutateRelease runs fn on one release under the store lock.
func (s *Server) govMutateRelease(id string, fn func(g *govState, rel *GovRelease) *apiError) (GovRelease, *apiError) {
	var out GovRelease
	var ae *apiError
	err := s.repo.GovMutate(func(g *govState) error {
		rel, ok := g.Releases[id]
		if !ok {
			ae = errNotFoundAPI
			return ErrNotFound
		}
		if e := fn(g, &rel); e != nil {
			ae = e
			return ErrConflict
		}
		g.Releases[rel.ID] = rel
		out = rel
		return nil
	})
	if ae != nil {
		return out, ae
	}
	if err != nil {
		return out, repoErr(err)
	}
	return out, nil
}

func (s *Server) handleGovUpdateRelease(w http.ResponseWriter, r *http.Request, p params, a *authCtx) *apiError {
	if e := govGuard(a); e != nil {
		return e
	}
	var req govReleaseReq
	if e := decodeJSON(r, &req); e != nil {
		return e
	}
	rel, e := s.govMutateRelease(p["id"], func(g *govState, rel *GovRelease) *apiError {
		if rel.MakerID != a.User.ID || !govCanMake(a) {
			return errf(http.StatusForbidden, "not_maker", "only the author who created this release can change it")
		}
		if rel.Status != "draft" && rel.Status != "changes_requested" {
			return errf(http.StatusConflict, "not_editable", "a release that is %s cannot be changed", rel.Status)
		}
		items, e := govResolveItems(g, govItemSet{req.LayoutIDs, req.RuleIDs, req.ConfigIDs, req.ChangeIDs})
		if e == nil {
			e = govCheckItemsFree(g, items, rel.ID)
		}
		if e != nil {
			return e
		}
		if t := strings.TrimSpace(req.Title); t != "" {
			rel.Title = truncate(t, 160)
		}
		rel.Note = truncate(strings.TrimSpace(req.Note), 2000)
		rel.Items, rel.ContentHash = items, govContentHash(items)
		govReleaseEvent(rel, a, "edited", "", s)
		return nil
	})
	if e != nil {
		return e
	}
	writeJSON(w, http.StatusOK, s.govReleaseView(rel))
	return nil
}

// handleSubmitRelease freezes the content and sends it to a checker. Passed
// sandbox evidence for exactly this content is required.
func (s *Server) handleGovSubmitRelease(w http.ResponseWriter, r *http.Request, p params, a *authCtx) *apiError {
	if e := govGuard(a); e != nil {
		return e
	}
	var req struct {
		Note string `json:"note"`
	}
	if e := decodeJSON(r, &req); e != nil {
		return e
	}
	rel, e := s.govMutateRelease(p["id"], func(g *govState, rel *GovRelease) *apiError {
		if rel.MakerID != a.User.ID || !govCanMake(a) {
			return errf(http.StatusForbidden, "not_maker", "only the author who created this release can submit it")
		}
		if rel.Status != "draft" && rel.Status != "changes_requested" {
			return errf(http.StatusConflict, "not_submittable", "a release that is %s cannot be submitted", rel.Status)
		}
		items, e := govResolveItems(g, govItemIDs(rel.Items))
		if e != nil {
			return e
		}
		if e := govCheckItemsFree(g, items, rel.ID); e != nil {
			return e
		}
		hash := govContentHash(items)
		var best *GovSandboxRun
		var stale bool
		for _, run := range g.Runs {
			x := run
			if run.ContentHash == hash {
				if best == nil || run.RanAt.After(best.RanAt) {
					best = &x
				}
			} else if run.ReleaseID == rel.ID {
				stale = true
			}
		}
		switch {
		case best == nil && stale:
			return errf(http.StatusConflict, "evidence_stale", "the content changed after the last sandbox run; run the sandbox again before submitting")
		case best == nil:
			return errf(http.StatusConflict, "evidence_required", "run the sandbox on this release before submitting it for review")
		case best.Status != "passed":
			return errf(http.StatusConflict, "evidence_failed", "the latest sandbox run for this content did not pass (%s); fix the drafts and run it again", best.Status)
		}
		for i := range items {
			switch items[i].Kind {
			case "layout":
				x := g.Layouts[items[i].ID]
				x.History = nil
				items[i].Layout = &x
			case "rule":
				x := g.Rules[items[i].ID]
				items[i].Rule = &x
			case "config":
				x := g.Configs[items[i].ID]
				items[i].Config = &x
			case "change":
				x := g.Changes[items[i].ID]
				items[i].Change = &x
			}
		}
		rel.Items, rel.ContentHash, rel.EvidenceID, rel.Status = items, hash, best.ID, "in_review"
		rel.CheckerID, rel.CheckerName = "", ""
		govReleaseEvent(rel, a, "submitted", req.Note+fmt.Sprintf(" (evidence %s, result %s…)", best.ID, best.ResultHash[:12]), s)
		return nil
	})
	if e != nil {
		return e
	}
	writeJSON(w, http.StatusOK, s.govReleaseView(rel))
	return nil
}

func (s *Server) handleGovReviewRelease(w http.ResponseWriter, r *http.Request, p params, a *authCtx) *apiError {
	if e := govGuard(a); e != nil {
		return e
	}
	var req struct {
		Decision string `json:"decision"` // approve | reject | changes_requested
		Note     string `json:"note"`
	}
	if e := decodeJSON(r, &req); e != nil {
		return e
	}
	rel, e := s.govMutateRelease(p["id"], func(g *govState, rel *GovRelease) *apiError {
		if rel.Status != "in_review" {
			return errf(http.StatusConflict, "not_in_review", "this release is %s, not awaiting review", rel.Status)
		}
		if rel.MakerID == a.User.ID {
			return errf(http.StatusForbidden, "self_review_denied", "you made this release; an independent checker must review it")
		}
		if run, ok := g.Runs[rel.EvidenceID]; !ok || run.ContentHash != rel.ContentHash || run.Status != "passed" {
			return errf(http.StatusConflict, "evidence_missing", "the sandbox evidence for this release is missing or does not match it")
		}
		switch req.Decision {
		case "approve":
			rel.Status = "approved"
		case "reject":
			rel.Status = "rejected"
		case "changes_requested":
			rel.Status = "changes_requested"
		default:
			return errf(http.StatusBadRequest, "invalid_decision", "decision must be approve, reject or changes_requested")
		}
		if req.Decision != "approve" && strings.TrimSpace(req.Note) == "" {
			return errf(http.StatusUnprocessableEntity, "note_required", "say what needs to change")
		}
		rel.CheckerID, rel.CheckerName = a.User.ID, govActorName(a)
		govReleaseEvent(rel, a, map[string]string{"approve": "approved", "reject": "rejected", "changes_requested": "changes requested"}[req.Decision], req.Note, s)
		return nil
	})
	if e != nil {
		return e
	}
	writeJSON(w, http.StatusOK, s.govReleaseView(rel))
	return nil
}

// checkLayering verifies the published state would load (library merge and
// rule overlay) before a publication or rollback is committed.
func (s *Server) govCheckLayering(g *govState) *apiError {
	global, byOrg := govLibraryEntries(editor.VersionsByFormat(g.Publications), s.now().Format("2006-01-02"), s.gov.baseLib)
	lib, err := govMergeLib(s.gov.baseLib, global)
	if err != nil {
		return errf(http.StatusConflict, "library_conflict", "the formats cannot be added to the library: %v", err)
	}
	for _, es := range byOrg {
		if _, err := govMergeLib(lib, es); err != nil {
			return errf(http.StatusConflict, "library_conflict", "the formats cannot be added to the library: %v", err)
		}
	}
	base, err := s.govBaseEngine()
	if err != nil {
		return errf(http.StatusInternalServerError, "registry", "%v", err)
	}
	if _, err := base.WithOverlay(govPublishedOverlay(g)); err != nil {
		return errf(http.StatusConflict, "rule_conflict", "the rule versions cannot be layered: %v", err)
	}
	return nil
}

func (s *Server) handleGovPublishRelease(w http.ResponseWriter, r *http.Request, p params, a *authCtx) *apiError {
	if e := govGuard(a); e != nil {
		return e
	}
	var req struct {
		Note          string `json:"note"`
		EffectiveFrom string `json:"effective_from"` // layouts: first day the new version applies (default: next month)
		EffectiveTo   string `json:"effective_to"`
		AckBackdate   bool   `json:"acknowledge_locked_packs"`
	}
	if e := decodeJSON(r, &req); e != nil {
		return e
	}
	if req.EffectiveFrom == "" {
		req.EffectiveFrom = govNextPeriodStart(s.now())
	}
	if !validDate(req.EffectiveFrom) || (req.EffectiveTo != "" && (!validDate(req.EffectiveTo) || req.EffectiveTo < req.EffectiveFrom)) {
		return errf(http.StatusUnprocessableEntity, "invalid_date", "effective dates must be real dates (YYYY-MM-DD), the end not before the start")
	}
	if e := s.govCheckLockedPacks(p["id"], req.EffectiveFrom, req.AckBackdate); e != nil {
		return e
	}
	rel, e := s.govMutateRelease(p["id"], func(g *govState, rel *GovRelease) *apiError {
		if rel.Status != "approved" {
			return errf(http.StatusConflict, "not_approved", "only an approved release can be published (this one is %s)", rel.Status)
		}
		if rel.MakerID == a.User.ID || rel.CheckerID == a.User.ID {
			return errf(http.StatusForbidden, "separation_of_duties", "the maker and the checker of a release cannot publish it")
		}
		if run, ok := g.Runs[rel.EvidenceID]; !ok || run.ContentHash != rel.ContentHash || run.Status != "passed" {
			return errf(http.StatusConflict, "evidence_missing", "the sandbox evidence for this release is missing or does not match it")
		}
		now := s.now()
		rel.Publications = nil
		for _, it := range rel.Items {
			switch it.Kind {
			case "layout":
				pub := govPublishVersion(g, *it.Layout, rel, req.EffectiveFrom, req.EffectiveTo, now, govActorName(a))
				g.Publications = append(g.Publications, pub)
				rel.Publications = append(rel.Publications, pub.ID)
			case "rule":
				x := *it.Rule
				x.Status, x.PublishedAt, x.ReleaseID, x.UpdatedAt = "published", &now, rel.ID, now
				g.Rules[x.ID] = x
			case "change":
				x := *it.Change
				x.Status, x.PublishedAt, x.ReleaseID, x.UpdatedAt = "published", &now, rel.ID, now
				g.Changes[x.ID] = x
			case "config":
				x := *it.Config
				prev, has := govActiveConfig(g)
				if has {
					prev.Status = "superseded"
					g.Configs[prev.ID] = prev
					x.Version = prev.Version + 1
				} else {
					x.Version = 1
				}
				x.Status, x.PublishedAt, x.ReleaseID, x.UpdatedAt = "published", &now, rel.ID, now
				g.Configs[x.ID] = x
			}
		}
		if e := s.govCheckLayering(g); e != nil {
			return e
		}
		rel.Status, rel.PublisherID, rel.PublisherName = "published", a.User.ID, govActorName(a)
		govReleaseEvent(rel, a, "published", strings.TrimSpace(req.Note+" (effective from "+req.EffectiveFrom+")"), s)
		return nil
	})
	if e != nil {
		return e
	}
	if err := s.govReload(); err != nil {
		return errf(http.StatusInternalServerError, "reload_failed", "published, but the runtime could not reload: %v", err)
	}
	writeJSON(w, http.StatusOK, s.govReleaseView(rel))
	return nil
}

type govRollbackStep struct {
	Kind   string `json:"kind"`
	Label  string `json:"label"`
	Before string `json:"before"`
	After  string `json:"after"`
}

// rollbackPlan says what a rollback would do, or why it cannot.
func govRollbackPlan(g *govState, rel GovRelease) ([]govRollbackStep, *apiError) {
	if rel.Status != "published" {
		return nil, errf(http.StatusConflict, "not_published", "only a published release can be rolled back (this one is %s)", rel.Status)
	}
	steps := []govRollbackStep{}
	mine := map[string]bool{}
	for _, id := range rel.Publications {
		mine[id] = true
	}
	for _, p := range g.Publications {
		if !mine[p.ID] {
			continue
		}
		if p.Status != "active" {
			return nil, errf(http.StatusConflict, "superseded", "%s version %d was superseded by a later release; roll that release back first", p.FormatID, p.Version)
		}
		if q, blocked := govPubBlockedBy(g, p.ID); blocked {
			return nil, errf(http.StatusConflict, "superseded", "%s version %d is followed by version %d (from %s); roll that release back first", p.FormatID, p.Version, q.Version, govOrDashFrom(q.EffectiveFrom))
		}
		after := govRollbackAfter(g, p)
		steps = append(steps, govRollbackStep{Kind: "layout", Label: p.Entry.FormCode + " · " + p.Entry.Title,
			Before: fmt.Sprintf("version %d from %s", p.Version, govOrDashFrom(p.EffectiveFrom)), After: after})
	}
	for _, it := range rel.Items {
		switch it.Kind {
		case "rule":
			x := g.Rules[it.ID]
			if x.Status != "published" {
				continue
			}
			steps = append(steps, govRollbackStep{Kind: "rule", Label: it.Label, Before: "in force from " + x.Param.EffectiveFrom, After: "withdrawn; the earlier value applies again"})
		case "change":
			if g.Changes[it.ID].Status == "published" {
				steps = append(steps, govRollbackStep{Kind: "change", Label: it.Label, Before: "published", After: "withdrawn; the library is as it was before this change"})
			}
		case "config":
			x := g.Configs[it.ID]
			act, _ := govActiveConfig(g)
			if act.ID != x.ID {
				return nil, errf(http.StatusConflict, "superseded", "the configuration was superseded by a later release; roll that release back first")
			}
			steps = append(steps, govRollbackStep{Kind: "config", Label: it.Label, Before: fmt.Sprintf("version %d", x.Version), After: "the previous labels and toggles apply again"})
		}
	}
	return steps, nil
}

func (s *Server) handleGovRollbackPreview(w http.ResponseWriter, r *http.Request, p params, a *authCtx) *apiError {
	if e := govGuard(a); e != nil {
		return e
	}
	var steps []govRollbackStep
	var e *apiError
	var found bool
	s.repo.GovRead(func(g *govState) {
		rel, ok := g.Releases[p["id"]]
		if !ok {
			return
		}
		found = true
		steps, e = govRollbackPlan(g, rel)
	})
	if !found {
		return errNotFoundAPI
	}
	if e != nil {
		writeJSON(w, http.StatusOK, map[string]any{"possible": false, "reason": e.Msg, "steps": []govRollbackStep{}})
		return nil
	}
	writeJSON(w, http.StatusOK, map[string]any{"possible": true, "steps": steps,
		"note": "Rollback is recorded in the release history. Outputs already generated with the rolled-back version are not changed."})
	return nil
}

func (s *Server) handleGovRollbackRelease(w http.ResponseWriter, r *http.Request, p params, a *authCtx) *apiError {
	if e := govGuard(a); e != nil {
		return e
	}
	var req struct {
		Note string `json:"note"`
	}
	if e := decodeJSON(r, &req); e != nil {
		return e
	}
	if strings.TrimSpace(req.Note) == "" {
		return errf(http.StatusUnprocessableEntity, "note_required", "say why the release is rolled back")
	}
	rel, e := s.govMutateRelease(p["id"], func(g *govState, rel *GovRelease) *apiError {
		if rel.MakerID == a.User.ID {
			return errf(http.StatusForbidden, "separation_of_duties", "the maker of a release cannot roll it back")
		}
		if _, e := govRollbackPlan(g, *rel); e != nil {
			return e
		}
		now := s.now()
		mine := map[string]bool{}
		for _, id := range rel.Publications {
			mine[id] = true
		}
		for i := range g.Publications {
			p := &g.Publications[i]
			if !mine[p.ID] {
				continue
			}
			govUndoVersion(g, p.ID)
		}
		for _, it := range rel.Items {
			switch it.Kind {
			case "rule":
				x := g.Rules[it.ID]
				x.Status, x.UpdatedAt = "rolled_back", now
				g.Rules[x.ID] = x
			case "change":
				x := g.Changes[it.ID]
				x.Status, x.UpdatedAt = "rolled_back", now
				g.Changes[x.ID] = x
			case "config":
				x := g.Configs[it.ID]
				x.Status, x.UpdatedAt = "rolled_back", now
				g.Configs[x.ID] = x
				var prev *GovConfig
				for _, c := range g.Configs {
					if c.Status == "superseded" && (prev == nil || c.Version > prev.Version) {
						cc := c
						prev = &cc
					}
				}
				if prev != nil {
					prev.Status = "published"
					g.Configs[prev.ID] = *prev
				}
			}
		}
		if e := s.govCheckLayering(g); e != nil {
			return e
		}
		rel.Status = "rolled_back"
		govReleaseEvent(rel, a, "rolled back", req.Note, s)
		return nil
	})
	if e != nil {
		return e
	}
	if err := s.govReload(); err != nil {
		return errf(http.StatusInternalServerError, "reload_failed", "rolled back, but the runtime could not reload: %v", err)
	}
	writeJSON(w, http.StatusOK, s.govReleaseView(rel))
	return nil
}

func (s *Server) handleGovListPublications(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	if e := govGuard(a); e != nil {
		return e
	}
	out := []map[string]any{}
	s.repo.GovRead(func(g *govState) {
		for i := len(g.Publications) - 1; i >= 0; i-- {
			p := g.Publications[i]
			out = append(out, map[string]any{"id": p.ID, "format_id": p.FormatID, "version": p.Version, "title": p.Entry.Title, "form_code": p.Entry.FormCode,
				"state": p.Entry.State, "act_code": p.Entry.ActCode, "scope": p.Scope, "target_org_id": p.TargetOrgID, "status": p.Status,
				"release_id": p.ReleaseID, "published_at": p.PublishedAt, "published_by": p.PublishedBy, "revision": p.Revision,
				"effective_from": p.EffectiveFrom, "effective_to": p.EffectiveTo, "layout_id": p.LayoutID, "replaces_base": p.ReplacesBase})
		}
	})
	writeJSON(w, http.StatusOK, map[string]any{"items": out})
	return nil
}

// govRollbackAfter says in words what applies once publication p is withdrawn.
func govRollbackAfter(g *govState, p GovLibraryPublication) string {
	var parts []string
	for _, c := range p.Clipped {
		for _, q := range g.Publications {
			if q.ID == c.PubID {
				parts = append(parts, fmt.Sprintf("version %d applies again until %s", q.Version, govOrDashTo(c.PrevTo)))
			}
		}
	}
	for _, id := range p.Superseded {
		for _, q := range g.Publications {
			if q.ID == id {
				parts = append(parts, fmt.Sprintf("version %d is restored", q.Version))
			}
		}
	}
	if len(parts) == 0 {
		if p.ReplacesBase {
			return "the original catalogue format applies again"
		}
		return "removed from the library (no earlier version)"
	}
	return strings.Join(parts, "; ")
}

func govOrDashTo(d string) string {
	if d == "" {
		return "a later version"
	}
	return d
}

// govCheckLockedPacks refuses a back-dated publication over locked packs
// unless the publisher acknowledged them (locked packs are never rewritten;
// the acknowledgement records that the new version differs from them).
func (s *Server) govCheckLockedPacks(releaseID, from string, ack bool) *apiError {
	rel, e := s.govGetRelease(releaseID)
	if e != nil {
		return e
	}
	if from >= s.now().Format("2006-01-02") || ack {
		return nil
	}
	var all []govLockedPack
	for _, it := range rel.Items {
		if it.Kind != "layout" || it.Layout == nil {
			continue
		}
		locks, err := s.repo.GovLockedPacks(it.Layout.FormatID, from[:7])
		if err != nil {
			return repoErr(err)
		}
		all = append(all, locks...)
	}
	if len(all) == 0 {
		return nil
	}
	return &apiError{Status: http.StatusConflict, Code: "backdated_over_locked_packs",
		Msg:   fmt.Sprintf("This date is in the past and %d locked pack(s) already printed the previous version for those periods. They will not change. Confirm to publish anyway, or choose a later date.", len(all)),
		Extra: map[string]any{"locked_packs": all}}
}

// govPublishedDraft is the draft of the layout's newest active version.
func govPublishedDraft(g *govState, layoutID string) (GovLayoutDraft, int, bool) {
	l, ok := g.Layouts[layoutID]
	if !ok {
		return GovLayoutDraft{}, 0, false
	}
	var best *GovLibraryPublication
	for i := range g.Publications {
		p := &g.Publications[i]
		if p.LayoutID == layoutID && p.Status == "active" && (best == nil || p.Version > best.Version) {
			best = p
		}
	}
	if best == nil {
		return GovLayoutDraft{}, 0, false
	}
	for _, h := range l.History {
		if h.Revision == best.Revision {
			return h.Draft, best.Version, true
		}
	}
	return GovLayoutDraft{}, 0, false
}
