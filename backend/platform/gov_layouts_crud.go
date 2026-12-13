// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

import (
	"fmt"
	"net/http"
	"sort"
	"strconv"
	"strings"

	"interim-registers/library"
	"interim-registers/workforce"
)

func (s *Server) handleGovListLayouts(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	if e := govGuard(a); e != nil {
		return e
	}
	out := []govLayoutSummary{}
	s.repo.GovRead(func(g *govState) {
		for _, l := range g.Layouts {
			if l.Status == "archived" && r.URL.Query().Get("archived") != "1" {
				continue
			}
			active, _ := govPublishedVersion(g, l.FormatID)
			e := l.Draft.Entry
			out = append(out, govLayoutSummary{ID: l.ID, FormatID: l.FormatID, Title: e.Title, ActCode: e.ActCode, State: e.State, FormCode: e.FormCode,
				DocType: l.Draft.DocType, Scope: l.Scope, TargetOrg: l.TargetOrgName, Columns: len(e.Columns), Revision: l.Revision, Status: l.Status,
				Published: active, UpdatedAt: l.UpdatedAt, CreatedName: l.CreatedName, OriginKind: l.Origin.Kind})
		}
	})
	sort.Slice(out, func(i, j int) bool { return out[i].UpdatedAt.After(out[j].UpdatedAt) })
	writeJSON(w, http.StatusOK, map[string]any{"items": out})
	return nil
}

func (s *Server) govLayoutView(l GovLayout) map[string]any {
	hist := make([]map[string]any, 0, len(l.History))
	for i := len(l.History) - 1; i >= 0; i-- {
		h := l.History[i]
		hist = append(hist, map[string]any{"revision": h.Revision, "hash": h.Hash, "saved_at": h.SavedAt, "saved_by_name": h.SavedName, "note": h.Note,
			"columns": len(h.Draft.Entry.Columns)})
	}
	var pubs []GovLibraryPublication
	var releases []map[string]any
	s.repo.GovRead(func(g *govState) {
		for _, p := range g.Publications {
			if p.FormatID == l.FormatID {
				p.Entry = workforce.FormatEntry{}
				pubs = append(pubs, p)
			}
		}
		for _, rel := range g.Releases {
			for _, it := range rel.Items {
				if it.Kind == "layout" && it.ID == l.ID {
					releases = append(releases, map[string]any{"id": rel.ID, "title": rel.Title, "status": rel.Status, "revision": it.Revision,
						"current": it.Hash == l.Hash})
				}
			}
		}
	})
	if pubs == nil {
		pubs = []GovLibraryPublication{}
	}
	if releases == nil {
		releases = []map[string]any{}
	}
	return map[string]any{"id": l.ID, "format_id": l.FormatID, "scope": l.Scope, "target_org_id": l.TargetOrgID, "target_org_name": l.TargetOrgName,
		"origin": l.Origin, "base_format": l.Base != nil, "draft": l.Draft, "revision": l.Revision, "hash": l.Hash, "status": l.Status,
		"history": hist, "publications": pubs, "releases": releases, "created_by_name": l.CreatedName, "created_at": l.CreatedAt, "updated_at": l.UpdatedAt,
		"printed_entry": govBuildEntry(l, "builder_draft"), "inheritance": s.govInheritanceSummary(l), "archived_revisions": len(l.Archived)}
}

func (s *Server) govGetLayout(id string) (GovLayout, *apiError) {
	var l GovLayout
	var ok bool
	s.repo.GovRead(func(g *govState) { l, ok = g.Layouts[id] })
	if !ok {
		return l, errNotFoundAPI
	}
	return l, nil
}

func (s *Server) handleGovGetLayout(w http.ResponseWriter, r *http.Request, p params, a *authCtx) *apiError {
	if e := govGuard(a); e != nil {
		return e
	}
	l, e := s.govGetLayout(p["id"])
	if e != nil {
		return e
	}
	writeJSON(w, http.StatusOK, s.govLayoutView(l))
	return nil
}

// ---------- save (autosave), restore, archive ----------

type govSaveLayoutReq struct {
	ExpectedRevision int             `json:"expected_revision"`
	Draft            *GovLayoutDraft `json:"draft"`
	Scope            string          `json:"scope"`
	TargetOrgID      string          `json:"target_org_id"`
	Note             string          `json:"note"`
}

// checkDraftSafety rejects what can never be saved: oversized drafts,
// bindings outside the grammar (including any attempt at an expression)
// and spreadsheet-formula text. Incomplete drafts are saved; validation
// reports what is missing.
func govCheckDraftSafety(d *GovLayoutDraft) []govIssue {
	var out []govIssue
	e := &d.Entry
	if len(e.Columns) > govMaxLayoutColumns || len(e.HeaderFields) > govMaxLayoutHeader || len(e.TitleLines) > govMaxLayoutLines ||
		len(e.FooterLines) > govMaxLayoutLines || len(d.Tests) > govMaxLayoutTests {
		out = append(out, govNewIssue("error", "too_large", "", fmt.Sprintf("A layout may have at most %d columns, %d header fields, %d title or footer lines and %d test cases.", govMaxLayoutColumns, govMaxLayoutHeader, govMaxLayoutLines, govMaxLayoutTests)))
	}
	for i, c := range e.Columns {
		if !library.ValidBinding(c.Binding) {
			out = append(out, govNewIssue("error", "invalid_binding", fmt.Sprintf("columns[%d]", i), fmt.Sprintf("Column %q: %q is not a field or an approved calculation. Choose a field from the list.", c.Label, truncate(c.Binding, 80))))
		}
	}
	for i, h := range e.HeaderFields {
		if !library.ValidBinding(h.Binding) {
			out = append(out, govNewIssue("error", "invalid_binding", fmt.Sprintf("header_fields[%d]", i), fmt.Sprintf("Header %q: %q is not a field. Choose one from the list.", h.Label, truncate(h.Binding, 80))))
		}
	}
	out = append(out, govCanvasSafety(e.Canvas)...)
	for _, t := range d.Tests {
		if len(t.Expect) > govMaxLayoutExpect {
			out = append(out, govNewIssue("error", "too_large", "tests", fmt.Sprintf("A test case may check at most %d cells.", govMaxLayoutExpect)))
		}
	}
	return out
}

func (s *Server) handleGovSaveLayout(w http.ResponseWriter, r *http.Request, p params, a *authCtx) *apiError {
	if e := govGuard(a); e != nil {
		return e
	}
	var req govSaveLayoutReq
	if e := decodeJSON(r, &req); e != nil {
		return e
	}
	if req.Draft == nil {
		return errf(http.StatusBadRequest, "invalid_draft", "draft is required")
	}
	govNormaliseDraft(req.Draft)
	if e := govLockGate(a, req.Draft.Entry); e != nil { // D4: setting or keeping a lock (editor_access.go)
		return e
	}
	if bad := govCheckDraftSafety(req.Draft); len(bad) > 0 {
		return &apiError{Status: http.StatusUnprocessableEntity, Code: "unsafe_draft", Msg: bad[0].Message, Extra: map[string]any{"issues": bad}}
	}
	// Resolve the target org before taking the store lock (applyScope reads orgs).
	var scoped GovLayout
	if req.Scope != "" {
		if e := s.govApplyScope(&scoped, req.Scope, req.TargetOrgID); e != nil {
			return e
		}
	}
	var out GovLayout
	var conflict *apiError
	err := s.repo.GovMutate(func(g *govState) error {
		l, ok := g.Layouts[p["id"]]
		if !ok {
			return ErrNotFound
		}
		if l.Status == "archived" {
			conflict = errf(http.StatusConflict, "archived", "this layout is archived")
			return ErrConflict
		}
		if e := govLockGate(a, l.Draft.Entry); e != nil { // D4: changing or unlocking a locked format
			conflict = e
			return ErrConflict
		}
		if req.ExpectedRevision != l.Revision {
			conflict = &apiError{Status: http.StatusConflict, Code: "stale_revision", Msg: "someone saved a newer revision; reload and compare before saving again",
				Extra: map[string]any{"current_revision": l.Revision, "current_hash": l.Hash}}
			return ErrConflict
		}
		if req.Scope != "" && (req.Scope != l.Scope || req.TargetOrgID != l.TargetOrgID) {
			l.Scope, l.TargetOrgID, l.TargetOrgName = scoped.Scope, scoped.TargetOrgID, scoped.TargetOrgName
		}
		req.Draft.Entry.ID = l.FormatID
		h := govHashJSON(req.Draft)
		scopeChanged := g.Layouts[p["id"]].Scope != l.Scope || g.Layouts[p["id"]].TargetOrgID != l.TargetOrgID
		if h == l.Hash && !scopeChanged {
			out = l
			return nil
		}
		l.Draft, l.Hash, l.Revision, l.UpdatedAt = *req.Draft, h, l.Revision+1, s.now()
		l.History = append(l.History, GovLayoutRevision{Revision: l.Revision, Hash: h, SavedAt: l.UpdatedAt, SavedBy: a.User.ID, SavedName: govActorName(a),
			Note: truncate(strings.TrimSpace(req.Note), 200), Draft: l.Draft})
		govArchiveOverflow(&l) // 1-F: keep the first revision and the latest ones; older ones move to the archive
		g.Layouts[l.ID] = l
		out = l
		return nil
	})
	if conflict != nil {
		return conflict
	}
	if err != nil {
		return repoErr(err)
	}
	writeJSON(w, http.StatusOK, s.govLayoutView(out))
	return nil
}

// normaliseDraft trims text and fills defaults; it never changes meaning.
func govNormaliseDraft(d *GovLayoutDraft) {
	e := &d.Entry
	e.Title = strings.TrimSpace(e.Title)
	e.FormCode = strings.TrimSpace(e.FormCode)
	e.ActCode = strings.ToLower(strings.TrimSpace(e.ActCode))
	e.State = strings.TrimSpace(e.State)
	if e.Columns == nil {
		e.Columns = []workforce.Column{}
	}
	if e.EstTypes == nil {
		e.EstTypes = []string{}
	}
	if e.HeaderFields == nil {
		e.HeaderFields = []workforce.HeaderField{}
	}
	for i := range e.Columns {
		c := &e.Columns[i]
		c.Label, c.Group, c.Number, c.Key = strings.TrimSpace(c.Label), strings.TrimSpace(c.Group), strings.TrimSpace(c.Number), strings.TrimSpace(c.Key)
		if strings.HasPrefix(c.Binding, "att.day:") {
			c.Repeat = "days"
		} else if c.Repeat == "days" {
			c.Repeat = ""
		}
	}
	if d.Tests == nil {
		d.Tests = []GovLayoutTest{}
	}
	for i := range d.Tests {
		if d.Tests[i].Expect == nil {
			d.Tests[i].Expect = []GovLayoutTestValue{}
		}
	}
	if d.Page.Size == "" {
		d.Page.Size = "auto"
	}
	if d.Page.WatermarkZone == "" {
		d.Page.WatermarkZone = "centre"
	}
	e.Orientation = d.Page.Orientation
}

func (s *Server) handleGovLayoutRevision(w http.ResponseWriter, r *http.Request, p params, a *authCtx) *apiError {
	if e := govGuard(a); e != nil {
		return e
	}
	l, e := s.govGetLayout(p["id"])
	if e != nil {
		return e
	}
	rev, _ := strconv.Atoi(p["rev"])
	if h := govFindRevision(&l, rev); h != nil { // 1-F: archived revisions too
		writeJSON(w, http.StatusOK, *h)
		return nil
	}
	return errNotFoundAPI
}

func (s *Server) handleGovRestoreLayout(w http.ResponseWriter, r *http.Request, p params, a *authCtx) *apiError {
	if e := govGuard(a); e != nil {
		return e
	}
	var req struct {
		Revision         int `json:"revision"`
		ExpectedRevision int `json:"expected_revision"`
	}
	if e := decodeJSON(r, &req); e != nil {
		return e
	}
	var out GovLayout
	var conflict *apiError
	err := s.repo.GovMutate(func(g *govState) error {
		l, ok := g.Layouts[p["id"]]
		if !ok {
			return ErrNotFound
		}
		if req.ExpectedRevision != l.Revision {
			conflict = &apiError{Status: http.StatusConflict, Code: "stale_revision", Msg: "someone saved a newer revision; reload first",
				Extra: map[string]any{"current_revision": l.Revision}}
			return ErrConflict
		}
		src := govFindRevision(&l, req.Revision)
		if src == nil {
			return ErrNotFound
		}
		if e := govLockGate(a, l.Draft.Entry, src.Draft.Entry); e != nil { // D4
			conflict = e
			return ErrConflict
		}
		l.Draft, l.Hash, l.Revision, l.UpdatedAt = src.Draft, src.Hash, l.Revision+1, s.now()
		l.History = append(l.History, GovLayoutRevision{Revision: l.Revision, Hash: l.Hash, SavedAt: l.UpdatedAt, SavedBy: a.User.ID, SavedName: govActorName(a),
			Note: fmt.Sprintf("Restored revision %d", req.Revision), Draft: l.Draft})
		g.Layouts[l.ID] = l
		out = l
		return nil
	})
	if conflict != nil {
		return conflict
	}
	if err != nil {
		return repoErr(err)
	}
	writeJSON(w, http.StatusOK, s.govLayoutView(out))
	return nil
}

func (s *Server) handleGovArchiveLayout(w http.ResponseWriter, r *http.Request, p params, a *authCtx) *apiError {
	if e := govGuard(a); e != nil {
		return e
	}
	var conflict *apiError
	err := s.repo.GovMutate(func(g *govState) error {
		l, ok := g.Layouts[p["id"]]
		if !ok {
			return ErrNotFound
		}
		if e := govLockGate(a, l.Draft.Entry); e != nil { // D4
			conflict = e
			return ErrConflict
		}
		if active, _ := govPublishedVersion(g, l.FormatID); active > 0 {
			conflict = errf(http.StatusConflict, "published", "a published layout cannot be archived; roll its release back first")
			return ErrConflict
		}
		for _, rel := range g.Releases {
			if rel.Status == "in_review" || rel.Status == "approved" {
				for _, it := range rel.Items {
					if it.ID == l.ID {
						conflict = errf(http.StatusConflict, "in_release", "this layout is in release %s awaiting a decision", rel.Title)
						return ErrConflict
					}
				}
			}
		}
		l.Status, l.UpdatedAt = "archived", s.now()
		g.Layouts[l.ID] = l
		return nil
	})
	if conflict != nil {
		return conflict
	}
	if err != nil {
		return repoErr(err)
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

// ---------- printed entry ----------

// buildEntry is the catalogue entry a layout prints as: bilingual headings
// joined with " / ", builder provenance, the page orientation.
func govBuildEntry(l GovLayout, status string) workforce.FormatEntry {
	e := govCloneEntry(l.Draft.Entry)
	e.ID = l.FormatID
	if e.Kind == "" {
		e.Kind = "register"
	}
	if e.Frequency == "" {
		e.Frequency = "monthly"
	}
	lang := "en"
	translated := govApplyTranslation(&e, l.Draft)
	if translated {
		lang = l.Draft.PrintLanguage
	}
	for i := range e.Columns {
		c := &e.Columns[i]
		if loc := strings.TrimSpace(l.Draft.LocalLabels[c.Key]); loc != "" && l.Draft.LocalLanguage != "" && !translated {
			c.Label = c.Label + " / " + loc
			lang = "en+" + l.Draft.LocalLanguage
		}
		if c.Binding != "" {
			c.Confidence = 1
		}
	}
	e.Language = lang
	e.Orientation = l.Draft.Page.Orientation
	if e.Orientation == "" {
		e.Orientation = "landscape"
	}
	e.Source = workforce.FormatSource{Type: "builder", Origin: "records_builder", SHA256: l.Origin.FileSHA256, Sheet: l.Origin.Sheet,
		Cite: "Records register builder layout " + l.ID}
	if l.Origin.Kind == "copy" {
		e.Source.Cite += " (started from " + l.Origin.FormatID + ")"
	}
	e.Status = status
	e.Notes = append(e.Notes, "Document type: "+l.Draft.DocType+". Built with the Records register builder; maker-checker reviewed before publication.")
	e.DataStartRow, e.HeaderRows = 0, nil
	for i := range e.Columns {
		e.Columns[i].Col, e.Columns[i].Cell = 0, ""
	}
	govApplyCanvasOrder(&e)
	return e
}
