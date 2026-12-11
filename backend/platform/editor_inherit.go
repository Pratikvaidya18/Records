// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

// Register Editor follow-ups to Phase 1a:
//   1-C  copy from any scope (global, client, client to client) with lineage
//   D2   a copy follows later parent fixes as an overlay: the author sees
//        what changed upstream and rebases it into a new draft revision, or
//        detaches the copy (fork). A rebase never publishes: the draft goes
//        through maker, checker and publisher like any other change (D3).
//   1-F  history is archived, never dropped; publication history and a
//        publication-to-publication diff.
// Storage is unchanged (the governance document); no new tables (3-A).

import (
	"encoding/json"
	"fmt"
	"net/http"
	"sort"
	"strings"

	"interim-registers/workforce"
)

// ---------- 1-C: copy source and lineage ----------

// govCopySource finds the entry a copy starts from and its lineage.
func (s *Server) govCopySource(req govCreateLayoutReq) (workforce.FormatEntry, GovLayoutOrigin, *apiError) {
	var lin GovLayoutOrigin
	switch {
	case req.SourcePublicationID != "":
		var pub *GovLibraryPublication
		s.repo.GovRead(func(g *govState) {
			for i := range g.Publications {
				if g.Publications[i].ID == req.SourcePublicationID {
					x := g.Publications[i]
					pub = &x
				}
			}
		})
		if pub == nil {
			return workforce.FormatEntry{}, lin, errf(http.StatusUnprocessableEntity, "unknown_publication", "choose a published version to copy")
		}
		lin = GovLayoutOrigin{ParentLayoutID: pub.LayoutID, ParentPublicationID: pub.ID, ParentFormatID: pub.FormatID, ParentScope: pub.Scope,
			ParentOrgID: pub.TargetOrgID, ParentVersion: pub.Version}
		e := pub.Entry
		e.ID = pub.FormatID
		return e, lin, nil
	case req.SourceLayoutID != "":
		var src GovLayout
		var ok bool
		s.repo.GovRead(func(g *govState) { src, ok = g.Layouts[req.SourceLayoutID] })
		if !ok || src.Status == "archived" {
			return workforce.FormatEntry{}, lin, errf(http.StatusUnprocessableEntity, "unknown_layout", "choose an existing layout to copy")
		}
		lin = GovLayoutOrigin{ParentLayoutID: src.ID, ParentFormatID: src.FormatID, ParentScope: src.Scope, ParentOrgID: src.TargetOrgID}
		lin.ParentPublicationID, lin.ParentVersion = s.govActivePublication(src.FormatID, src.Scope, src.TargetOrgID)
		e := src.Draft.Entry
		e.ID = src.FormatID
		return e, lin, nil
	case req.SourceOrgID != "":
		if o, err := s.repo.Org(req.SourceOrgID); err != nil || o.Kind == "platform" {
			return workforce.FormatEntry{}, lin, errf(http.StatusUnprocessableEntity, "invalid_source_org", "choose the client whose format you copy")
		}
		src, ok := s.libFor(req.SourceOrgID).Get(req.FormatID)
		if !ok {
			return workforce.FormatEntry{}, lin, errf(http.StatusUnprocessableEntity, "unknown_format", "choose an existing format to start from")
		}
		lin = GovLayoutOrigin{ParentFormatID: src.ID, ParentScope: "global"}
		if pid, v := s.govActivePublication(src.ID, "org", req.SourceOrgID); pid != "" {
			lin.ParentScope, lin.ParentOrgID, lin.ParentPublicationID, lin.ParentVersion = "org", req.SourceOrgID, pid, v
		} else {
			lin.ParentPublicationID, lin.ParentVersion = s.govActivePublication(src.ID, "global", "")
		}
		return src, lin, nil
	default:
		src, ok := s.gov.global.Get(req.FormatID)
		if !ok {
			return workforce.FormatEntry{}, lin, errf(http.StatusUnprocessableEntity, "unknown_format", "choose an existing format to start from")
		}
		lin = GovLayoutOrigin{ParentFormatID: src.ID, ParentScope: "global"}
		lin.ParentPublicationID, lin.ParentVersion = s.govActivePublication(src.ID, "global", "")
		return src, lin, nil
	}
}

// govActivePublication is the active (latest) publication of a format in a scope.
func (s *Server) govActivePublication(formatID, scope, orgID string) (string, int) {
	id, ver := "", 0
	s.repo.GovRead(func(g *govState) {
		for _, p := range g.Publications {
			if p.FormatID != formatID || p.Status != "active" || p.Scope != scope || (scope == "org" && p.TargetOrgID != orgID) {
				continue
			}
			if p.Version > ver {
				id, ver = p.ID, p.Version
			}
		}
	})
	return id, ver
}

// govInheritMode applies D2: a global parent copied for one client follows
// later global fixes (overlay) unless the author asks for a fork.
func govInheritMode(mode, parentScope, targetScope string, replace bool) (string, *apiError) {
	switch mode {
	case "fork", "overlay":
	case "":
		mode = "fork"
		if parentScope == "global" && targetScope == "org" && !replace {
			mode = "overlay"
		}
	default:
		return "", errf(http.StatusBadRequest, "invalid_mode", "mode must be fork or overlay")
	}
	if replace && mode == "overlay" {
		return "", errf(http.StatusBadRequest, "invalid_mode", "a replacement of a catalogue format is not an overlay")
	}
	return mode, nil
}

// ---------- D2: upstream, rebase, detach ----------

// govUpstream is the parent as it is now.
func (s *Server) govUpstream(l GovLayout) (workforce.FormatEntry, string, int, bool) {
	o := l.Origin
	if o.ParentFormatID == "" {
		return workforce.FormatEntry{}, "", 0, false
	}
	var lib workforce.Library = govLibView{s}
	if o.ParentScope == "org" {
		lib = s.libFor(o.ParentOrgID)
	}
	e, ok := lib.Get(o.ParentFormatID)
	if !ok {
		return workforce.FormatEntry{}, "", 0, false
	}
	scope := o.ParentScope
	if scope == "" {
		scope = "global"
	}
	pid, ver := s.govActivePublication(o.ParentFormatID, scope, o.ParentOrgID)
	return govCloneEntry(e), pid, ver, true // normalised like the Base snapshot
}

func govEntryHash(e workforce.FormatEntry) string {
	e.ID = ""
	return govHashJSON(e)
}

// govInheritanceSummary is the lineage block of the layout view.
func (s *Server) govInheritanceSummary(l GovLayout) map[string]any {
	out := map[string]any{"mode": l.Origin.InheritMode, "parent_format_id": l.Origin.ParentFormatID, "parent_scope": l.Origin.ParentScope,
		"parent_org_id": l.Origin.ParentOrgID, "parent_layout_id": l.Origin.ParentLayoutID, "parent_publication_id": l.Origin.ParentPublicationID,
		"parent_version": l.Origin.ParentVersion, "detached_at": l.Origin.DetachedAt, "upstream_changed": false}
	if l.Base != nil {
		if up, _, _, ok := s.govUpstream(l); ok {
			out["upstream_changed"] = govEntryHash(up) != govEntryHash(*l.Base)
		}
	}
	children := []string{}
	s.repo.GovRead(func(g *govState) {
		for _, c := range g.Layouts {
			if c.Status != "archived" && c.ID != l.ID && (c.Origin.ParentLayoutID == l.ID || (c.Origin.ParentFormatID != "" && c.Origin.ParentFormatID == l.FormatID)) {
				children = append(children, c.ID)
			}
		}
	})
	sort.Strings(children)
	out["children"] = children
	return out
}

// govRebaseResult lists what a three-way merge of base → parent into the
// child does: changes taken from the parent, and conflicts (both sides
// changed the same thing; the copy's value is kept).
type govRebaseResult struct {
	Applied   []govLayoutChange `json:"applied"`
	Conflicts []govLayoutChange `json:"conflicts"`
}

// govRebaseEntry merges the parent's changes since base into child. Fields
// are merged per JSON field, columns per column key.
func govRebaseEntry(base, parent, child workforce.FormatEntry) (workforce.FormatEntry, govRebaseResult) {
	res := govRebaseResult{Applied: []govLayoutChange{}, Conflicts: []govLayoutChange{}}
	fields := func(e workforce.FormatEntry) map[string]json.RawMessage {
		b, _ := json.Marshal(e)
		m := map[string]json.RawMessage{}
		_ = json.Unmarshal(b, &m)
		return m
	}
	bm, pm, cm := fields(base), fields(parent), fields(child)
	keys := []string{}
	for k := range pm {
		keys = append(keys, k)
	}
	for k := range bm {
		if _, ok := pm[k]; !ok {
			keys = append(keys, k)
		}
	}
	sort.Strings(keys)
	out := map[string]json.RawMessage{}
	for k, v := range cm {
		out[k] = v
	}
	for _, k := range keys {
		if k == "id" || k == "columns" {
			continue
		}
		b, p, c := string(bm[k]), string(pm[k]), string(cm[k])
		switch {
		case p == b || p == c:
		case c == b:
			if pm[k] == nil {
				delete(out, k)
			} else {
				out[k] = pm[k]
			}
			res.Applied = append(res.Applied, govLayoutChange{Kind: "field_changed", Key: k, Label: k, Before: truncate(b, 200), After: truncate(p, 200)})
		default:
			res.Conflicts = append(res.Conflicts, govLayoutChange{Kind: "field_conflict", Key: k, Label: k, Before: truncate(p, 200), After: truncate(c, 200)})
		}
	}
	var merged workforce.FormatEntry
	b, _ := json.Marshal(out)
	_ = json.Unmarshal(b, &merged)

	idx := func(cols []workforce.Column) map[string]workforce.Column {
		m := map[string]workforce.Column{}
		for _, c := range cols {
			m[c.Key] = c
		}
		return m
	}
	bc, pc, cc := idx(base.Columns), idx(parent.Columns), idx(child.Columns)
	same := func(x, y workforce.Column) bool { return govHashJSON(x) == govHashJSON(y) }
	cols := []workforce.Column{}
	for _, c := range child.Columns {
		bx, inBase := bc[c.Key]
		px, inParent := pc[c.Key]
		switch {
		case !inBase: // the copy's own column
			cols = append(cols, c)
		case !inParent: // the parent removed it
			if same(c, bx) {
				res.Applied = append(res.Applied, govLayoutChange{Kind: "column_removed", Key: c.Key, Label: c.Label, Before: c.Binding})
				continue
			}
			res.Conflicts = append(res.Conflicts, govLayoutChange{Kind: "column_conflict", Key: c.Key, Label: c.Label, Before: "removed by the parent", After: "changed in this copy"})
			cols = append(cols, c)
		case same(px, bx) || same(px, c):
			cols = append(cols, c)
		case same(c, bx):
			res.Applied = append(res.Applied, govLayoutChange{Kind: "column_changed", Key: c.Key, Label: px.Label, Before: c.Label + " / " + c.Binding, After: px.Label + " / " + px.Binding})
			cols = append(cols, px)
		default:
			res.Conflicts = append(res.Conflicts, govLayoutChange{Kind: "column_conflict", Key: c.Key, Label: c.Label, Before: px.Label + " / " + px.Binding, After: c.Label + " / " + c.Binding})
			cols = append(cols, c)
		}
	}
	for i, p := range parent.Columns {
		if bx, inBase := bc[p.Key]; inBase {
			if _, kept := cc[p.Key]; !kept && !same(p, bx) {
				res.Conflicts = append(res.Conflicts, govLayoutChange{Kind: "column_conflict", Key: p.Key, Label: p.Label, Before: "changed by the parent", After: "removed in this copy"})
			}
			continue
		}
		if _, clash := cc[p.Key]; clash {
			res.Conflicts = append(res.Conflicts, govLayoutChange{Kind: "column_conflict", Key: p.Key, Label: p.Label, Before: "added by the parent", After: "key already used in this copy"})
			continue
		}
		at := 0 // after the parent's previous column, else first
		if i > 0 {
			at = len(cols)
			for j := range cols {
				if cols[j].Key == parent.Columns[i-1].Key {
					at = j + 1
				}
			}
		}
		cols = append(cols[:at], append([]workforce.Column{p}, cols[at:]...)...)
		res.Applied = append(res.Applied, govLayoutChange{Kind: "column_added", Key: p.Key, Label: p.Label, After: p.Binding})
	}
	merged.Columns = cols
	merged.ID = child.ID
	return merged, res
}

// handleGovLayoutUpstream shows what changed in the parent since the copy
// (or the last rebase) and what a rebase would do. Nothing is stored.
func (s *Server) handleGovLayoutUpstream(w http.ResponseWriter, r *http.Request, p params, a *authCtx) *apiError {
	if e := govGuard(a); e != nil {
		return e
	}
	l, e := s.govGetLayout(p["id"])
	if e != nil {
		return e
	}
	out := map[string]any{"inheritance": s.govInheritanceSummary(l)}
	up, pid, ver, ok := s.govUpstream(l)
	if l.Base == nil || !ok {
		out["available"] = false
		writeJSON(w, http.StatusOK, out)
		return nil
	}
	_, res := govRebaseEntry(*l.Base, up, l.Draft.Entry)
	out["available"] = true
	out["parent_publication_id"], out["parent_version"] = pid, ver
	out["parent_changes"] = govDiffDrafts(GovLayoutDraft{Entry: *l.Base, Page: l.Draft.Page}, GovLayoutDraft{Entry: up, Page: l.Draft.Page})
	out["rebase_preview"] = res
	writeJSON(w, http.StatusOK, out)
	return nil
}

// handleGovLayoutRebase pulls the parent's changes into a new draft
// revision of an overlay copy. It never publishes.
func (s *Server) handleGovLayoutRebase(w http.ResponseWriter, r *http.Request, p params, a *authCtx) *apiError {
	if e := govGuard(a); e != nil {
		return e
	}
	var req struct {
		ExpectedRevision int `json:"expected_revision"`
	}
	if e := decodeJSON(r, &req); e != nil {
		return e
	}
	l0, e := s.govGetLayout(p["id"])
	if e != nil {
		return e
	}
	up, pid, ver, ok := s.govUpstream(l0)
	if !ok || l0.Base == nil {
		return errf(http.StatusConflict, "no_parent", "this layout has no parent format to follow")
	}
	var out GovLayout
	var res govRebaseResult
	var ae *apiError
	err := s.repo.GovMutate(func(g *govState) error {
		l, ok := g.Layouts[p["id"]]
		if !ok {
			return ErrNotFound
		}
		switch {
		case l.Status == "archived":
			ae = errf(http.StatusConflict, "archived", "this layout is archived")
		case l.Origin.InheritMode != "overlay":
			ae = errf(http.StatusConflict, "not_overlay", "only a copy that follows its parent (overlay) can be rebased; this one is independent")
		case req.ExpectedRevision != l.Revision:
			ae = &apiError{Status: http.StatusConflict, Code: "stale_revision", Msg: "someone saved a newer revision; reload first", Extra: map[string]any{"current_revision": l.Revision}}
		}
		if ae != nil {
			return ErrConflict
		}
		var merged workforce.FormatEntry
		merged, res = govRebaseEntry(*l.Base, up, l.Draft.Entry)
		if e := govLockGate(a, l.Draft.Entry, merged); e != nil { // D4
			ae = e
			return ErrConflict
		}
		nb := govCloneEntry(up)
		l.Base = &nb
		l.Origin.ParentPublicationID, l.Origin.ParentVersion = pid, ver
		d := l.Draft
		d.Entry = merged
		d.Entry.ID = l.FormatID
		l.Draft, l.Hash, l.Revision, l.UpdatedAt = d, govHashJSON(d), l.Revision+1, s.now()
		note := "Rebased on parent " + l.Origin.ParentFormatID
		if ver > 0 {
			note += fmt.Sprintf(" version %d", ver)
		}
		note += fmt.Sprintf(": %d change(s) taken, %d conflict(s) kept as in this copy", len(res.Applied), len(res.Conflicts))
		l.History = append(l.History, GovLayoutRevision{Revision: l.Revision, Hash: l.Hash, SavedAt: l.UpdatedAt, SavedBy: a.User.ID, SavedName: govActorName(a), Note: note, Draft: l.Draft})
		govArchiveOverflow(&l)
		g.Layouts[l.ID] = l
		out = l
		return nil
	})
	if ae != nil {
		return ae
	}
	if err != nil {
		return repoErr(err)
	}
	writeJSON(w, http.StatusOK, map[string]any{"layout": s.govLayoutView(out), "applied": res.Applied, "conflicts": res.Conflicts,
		"note": "The rebase is a new draft revision. Nothing is published: submit it in a release for checker review and publication."})
	return nil
}

// handleGovLayoutDetach turns an overlay copy into an independent fork.
func (s *Server) handleGovLayoutDetach(w http.ResponseWriter, r *http.Request, p params, a *authCtx) *apiError {
	if e := govGuard(a); e != nil {
		return e
	}
	var out GovLayout
	var ae *apiError
	err := s.repo.GovMutate(func(g *govState) error {
		l, ok := g.Layouts[p["id"]]
		if !ok {
			return ErrNotFound
		}
		if l.Origin.InheritMode != "overlay" {
			ae = errf(http.StatusConflict, "not_overlay", "this layout does not follow a parent")
			return ErrConflict
		}
		now := s.now()
		l.Origin.InheritMode, l.Origin.DetachedAt, l.Origin.DetachedBy, l.UpdatedAt = "fork", &now, a.User.ID, now
		g.Layouts[l.ID] = l
		out = l
		return nil
	})
	if ae != nil {
		return ae
	}
	if err != nil {
		return repoErr(err)
	}
	writeJSON(w, http.StatusOK, s.govLayoutView(out))
	return nil
}

// ---------- 1-F: archived history, publication history and diff ----------

// govArchiveOverflow keeps the first revision and the latest ones in
// History and moves the rest to Archived instead of dropping them.
func govArchiveOverflow(l *GovLayout) {
	if len(l.History) <= govMaxLayoutHistory {
		return
	}
	cut := len(l.History) - govMaxLayoutHistory + 1
	l.Archived = append(l.Archived, l.History[1:cut]...)
	l.History = append(l.History[:1:1], l.History[cut:]...)
}

// govFindRevision looks a revision up in the history, then the archive.
func govFindRevision(l *GovLayout, rev int) *GovLayoutRevision {
	for i := range l.History {
		if l.History[i].Revision == rev {
			return &l.History[i]
		}
	}
	for i := range l.Archived {
		if l.Archived[i].Revision == rev {
			return &l.Archived[i]
		}
	}
	return nil
}

func (s *Server) handleGovLayoutArchive(w http.ResponseWriter, r *http.Request, p params, a *authCtx) *apiError {
	if e := govGuard(a); e != nil {
		return e
	}
	l, e := s.govGetLayout(p["id"])
	if e != nil {
		return e
	}
	list := make([]map[string]any, 0, len(l.Archived))
	for i := len(l.Archived) - 1; i >= 0; i-- {
		h := l.Archived[i]
		list = append(list, map[string]any{"revision": h.Revision, "hash": h.Hash, "saved_at": h.SavedAt, "saved_by_name": h.SavedName, "note": h.Note,
			"columns": len(h.Draft.Entry.Columns)})
	}
	writeJSON(w, http.StatusOK, map[string]any{"layout_id": l.ID, "archived": list})
	return nil
}

// handleGovPublicationHistory lists every publication of a format (active,
// superseded and rolled back) in version order.
func (s *Server) handleGovPublicationHistory(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	if e := govGuard(a); e != nil {
		return e
	}
	fid := r.URL.Query().Get("format_id")
	if fid == "" {
		return errf(http.StatusBadRequest, "required", "format_id is required")
	}
	list := []GovLibraryPublication{}
	s.repo.GovRead(func(g *govState) {
		for _, p := range g.Publications {
			if p.FormatID == fid {
				p.Entry = workforce.FormatEntry{}
				list = append(list, p)
			}
		}
	})
	sort.SliceStable(list, func(i, j int) bool { return list[i].Version < list[j].Version })
	writeJSON(w, http.StatusOK, map[string]any{"format_id": fid, "publications": list})
	return nil
}

// handleGovPublicationDiff compares two publications (?from=&to=).
func (s *Server) handleGovPublicationDiff(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	if e := govGuard(a); e != nil {
		return e
	}
	q := r.URL.Query()
	var from, to *GovLibraryPublication
	s.repo.GovRead(func(g *govState) {
		for i := range g.Publications {
			x := g.Publications[i]
			if x.ID == q.Get("from") {
				from = &x
			}
			if x.ID == q.Get("to") {
				to = &x
			}
		}
	})
	if from == nil || to == nil {
		return errf(http.StatusNotFound, "not_found", "both publications must exist")
	}
	label := func(p *GovLibraryPublication) string {
		from := p.EffectiveFrom
		if from == "" {
			from = "the beginning"
		}
		return strings.TrimSpace(fmt.Sprintf("%s version %d (%s, from %s)", p.FormatID, p.Version, p.Status, from))
	}
	writeJSON(w, http.StatusOK, map[string]any{"from": label(from), "to": label(to), "same_format": from.FormatID == to.FormatID,
		"changes": govDiffDrafts(GovLayoutDraft{Entry: from.Entry, Page: from.Page}, GovLayoutDraft{Entry: to.Entry, Page: to.Page})})
	return nil
}
