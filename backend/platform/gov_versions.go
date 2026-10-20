// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

// Date-wise versions of builder formats. Each publication carries an
// effective interval; a wage period uses the version in force on its first
// day (or, for a version that starts inside the period, that version), so a
// September register can use version 2 while August keeps version 1. The
// library listing shows the version in force today with its validity
// widened to the whole timeline, so applicability sees every period the
// format covers. Formats that replace a catalogue entry fall back to the
// catalogue entry before their first version.

import (
	"context"
	"fmt"
	"net/http"
	"sort"
	"strings"
	"time"

	"interim-registers/library"
	"interim-registers/render"
	"interim-registers/statutory"
	"interim-registers/workforce"
)

// govVersionsByFormat groups active publications by format id, oldest first.
func govVersionsByFormat(pubs []GovLibraryPublication) map[string][]GovLibraryPublication {
	out := map[string][]GovLibraryPublication{}
	for _, p := range pubs {
		if p.Status == "active" {
			out[p.FormatID] = append(out[p.FormatID], p)
		}
	}
	for k := range out {
		v := out[k]
		sort.SliceStable(v, func(i, j int) bool { return v[i].EffectiveFrom < v[j].EffectiveFrom })
	}
	return out
}

func govInForce(p GovLibraryPublication, day string) bool {
	return (p.EffectiveFrom == "" || p.EffectiveFrom <= day) && (p.EffectiveTo == "" || p.EffectiveTo >= day)
}

// govVersionForPeriod picks the version for a YYYY-MM wage period.
func govVersionForPeriod(versions []GovLibraryPublication, period string) (GovLibraryPublication, bool) {
	first := period + "-01"
	last := period + "-31"
	if t, err := time.Parse("2006-01", period); err == nil {
		last = t.AddDate(0, 1, -1).Format("2006-01-02")
	}
	for i := len(versions) - 1; i >= 0; i-- {
		if govInForce(versions[i], first) {
			return versions[i], true
		}
	}
	for _, v := range versions {
		if v.EffectiveFrom > first && v.EffectiveFrom <= last {
			return v, true
		}
	}
	return GovLibraryPublication{}, false
}

// govListingEntry is the entry the library lists for a format: the version
// in force on today (else the latest), valid over the whole timeline.
func govListingEntry(versions []GovLibraryPublication, today string, base *workforce.FormatEntry) workforce.FormatEntry {
	pick := versions[len(versions)-1]
	for _, v := range versions {
		if govInForce(v, today) {
			pick = v
		}
	}
	e := pick.Entry
	ownFrom, ownTo := e.ValidFrom, e.ValidTo // the form's own validity, as authored
	e.ValidFrom, e.ValidTo = versions[0].EffectiveFrom, versions[len(versions)-1].EffectiveTo
	if base != nil { // before the first version the catalogue entry applies
		e.ValidFrom = base.ValidFrom
		if base.ValidTo == "" || (e.ValidTo != "" && base.ValidTo > e.ValidTo) {
			e.ValidTo = base.ValidTo
		}
	}
	if ownFrom > e.ValidFrom {
		e.ValidFrom = ownFrom
	}
	if ownTo != "" && (e.ValidTo == "" || ownTo < e.ValidTo) {
		e.ValidTo = ownTo
	}
	return e
}

// govEntryFor returns the entry (and builder page setup, if any) an org
// renders for formatID in a wage period.
func (s *Server) govEntryFor(orgID, formatID, period string) (workforce.FormatEntry, *GovLayoutPage, bool) {
	g := &s.gov
	if g.ready && validPeriod(period) {
		g.mu.RLock()
		versions := g.versions[formatID]
		g.mu.RUnlock()
		var mine []GovLibraryPublication
		for _, v := range versions {
			if v.Scope != "org" || v.TargetOrgID == orgID {
				mine = append(mine, v)
			}
		}
		if v, ok := govVersionForPeriod(mine, period); ok {
			page := v.Page
			return v.Entry, &page, true
		}
		if len(mine) > 0 && !mine[0].ReplacesBase {
			return workforce.FormatEntry{}, nil, false // the format starts later
		}
		if len(mine) > 0 {
			e, ok := g.baseLib.Get(formatID)
			return e, nil, ok
		}
	}
	e, ok := s.libFor(orgID).Get(formatID)
	return e, nil, ok
}

// govRenderPage applies a builder page setup to a render context.
func govRenderPage(ctx context.Context, page *GovLayoutPage) context.Context {
	if page == nil {
		return ctx
	}
	ctx = statutory.WithPageSetup(ctx, page.setup())
	if p, ok := statutory.PrintProfileByID(page.PrintProfile); ok && page.PrintProfile != "standard" {
		ctx = statutory.WithPrintProfile(ctx, p)
	}
	return ctx
}

// ---------- layouts without data bindings (gaps PG-17) ----------

// govHandFilled mirrors the renderer's hand-filled register: every column
// reviewed, at least one filled by hand.
func govHandFilled(e workforce.FormatEntry) bool {
	hand := false
	for _, c := range e.Columns {
		switch {
		case c.Binding == "blank_by_design":
			hand = true
		case c.Binding == "calc.serial", strings.HasPrefix(c.Binding, "loc."), strings.HasPrefix(c.Binding, "org."), strings.HasPrefix(c.Binding, "sign."),
			strings.HasPrefix(c.Binding, library.ConstPrefix):
		default:
			return false
		}
	}
	return hand
}

func govDataBinding(b string) bool {
	return !(b == "" || b == "blank_by_design" || b == "calc.serial" || strings.HasPrefix(b, "sign.") ||
		strings.HasPrefix(b, "loc.") || strings.HasPrefix(b, "org.") || strings.HasPrefix(b, "calc.period") || strings.HasPrefix(b, library.ConstPrefix))
}

// govNoDataBindings reports a format none of whose columns or header
// fields is bound to employee or wage data: it would print an empty register.
// A register whose every column was reviewed (filled by hand, serial or
// establishment details) is not blocked: it prints as a ruled form.
func govNoDataBindings(e workforce.FormatEntry) bool {
	if govHandFilled(e) {
		return false
	}
	for _, c := range e.Columns {
		if govDataBinding(c.Binding) {
			return false
		}
	}
	for _, h := range e.HeaderFields {
		if govDataBinding(h.Binding) {
			return false
		}
	}
	return true
}

// govNoBindingsError blocks a bundle item instead of rendering empty pages.
func govNoBindingsError(e workforce.FormatEntry) error {
	return &render.BlockedError{Blockers: []render.Blocker{{Code: "NO_DATA_BINDINGS", Field: e.ID,
		Message: "Layout has no data bindings: no column is linked to employee or wage data. Open it in the register builder to bind its columns."}}}
}

// handleGovNeedsBindings lists library formats with no data bindings, with
// the builder layout already fixing each one (if any).
func (s *Server) handleGovNeedsBindings(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	if e := govGuard(a); e != nil {
		return e
	}
	q := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("q")))
	if len(q) > 200 {
		return errf(http.StatusBadRequest, "bad_query", "q too long")
	}
	fixing := map[string]string{}
	s.repo.GovRead(func(g *govState) {
		for _, l := range g.Layouts {
			if l.ReplacesBase && l.Status != "archived" {
				fixing[l.FormatID] = l.ID
			}
		}
	})
	type row struct {
		ID       string `json:"id"`
		FormCode string `json:"form_code"`
		Title    string `json:"title"`
		State    string `json:"state"`
		ActCode  string `json:"act_code"`
		Columns  int    `json:"columns"`
		LayoutID string `json:"layout_id,omitempty"`
	}
	out := []row{}
	total := 0
	for _, e := range s.gov.baseLib.All() {
		if !govNoDataBindings(e) {
			continue
		}
		if cur, ok := s.lib.Get(e.ID); ok && !govNoDataBindings(cur) {
			continue // a published replacement already binds it
		}
		total++
		if q != "" && !strings.Contains(strings.ToLower(e.ID+" "+e.Title+" "+e.FormCode+" "+e.State), q) {
			continue
		}
		out = append(out, row{ID: e.ID, FormCode: e.FormCode, Title: e.Title, State: e.State, ActCode: e.ActCode, Columns: len(e.Columns), LayoutID: fixing[e.ID]})
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": out, "total": total,
		"note": "These library formats have no column or header field linked to employee or wage data, so bundles block them instead of printing empty registers. Fix one by opening it in the builder: it is republished under the same format id after review."})
	return nil
}

// ---------- publishing with an effective date ----------

// govNextPeriodStart is the default effective date: the first day of the
// next month.
func govNextPeriodStart(now time.Time) string {
	t := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.UTC).AddDate(0, 1, 0)
	return t.Format("2006-01-02")
}

// govPublishVersion appends a new version of l effective from..to and
// clips or supersedes the versions it overlaps. It returns the publication.
func govPublishVersion(g *govState, l GovLayout, rel *GovRelease, from, to string, now time.Time, by string) GovLibraryPublication {
	_, latest := govPublishedVersion(g, l.FormatID)
	pub := GovLibraryPublication{ID: newID("pub_"), FormatID: l.FormatID, Version: latest + 1, LayoutID: l.ID, Revision: l.Revision, Hash: l.Hash,
		ReleaseID: rel.ID, Scope: l.Scope, TargetOrgID: l.TargetOrgID, Page: l.Draft.Page, Status: "active", PublishedAt: now, PublishedBy: by,
		EffectiveFrom: from, EffectiveTo: to, ReplacesBase: l.ReplacesBase, Applies: l.Draft.Applies}
	for i := range g.Publications {
		p := &g.Publications[i]
		if p.FormatID != l.FormatID || p.Status != "active" {
			continue
		}
		switch {
		case p.EffectiveFrom >= from && (to == "" || (p.EffectiveTo != "" && p.EffectiveTo <= to)):
			p.Status = "superseded"
			pub.Superseded = append(pub.Superseded, p.ID)
		case p.EffectiveFrom < from && (p.EffectiveTo == "" || p.EffectiveTo >= from):
			pub.Clipped = append(pub.Clipped, GovPubClip{PubID: p.ID, PrevTo: p.EffectiveTo})
			p.EffectiveTo = govShiftDay(from, -1)
		}
	}
	entry := govBuildEntry(l, "builder_published")
	entry.Notes = append(entry.Notes, fmt.Sprintf("Version %d, effective from %s, release %s, published %s.", pub.Version, govOrDashFrom(from), rel.ID, now.Format("2006-01-02")))
	pub.Entry = entry
	return pub
}

func govOrDashFrom(d string) string {
	if d == "" {
		return "the beginning"
	}
	return d
}

// govUndoVersion rolls one publication back: it is withdrawn, the versions
// it clipped get their end date back and those it superseded apply again.
func govUndoVersion(g *govState, pubID string) {
	var pub *GovLibraryPublication
	for i := range g.Publications {
		if g.Publications[i].ID == pubID {
			pub = &g.Publications[i]
		}
	}
	if pub == nil {
		return
	}
	pub.Status = "rolled_back"
	for i := range g.Publications {
		p := &g.Publications[i]
		for _, c := range pub.Clipped {
			if c.PubID == p.ID {
				p.EffectiveTo = c.PrevTo
			}
		}
		for _, id := range pub.Superseded {
			if id == p.ID && p.Status == "superseded" {
				p.Status = "active"
			}
		}
	}
}

// govPubBlockedBy reports a later active publication that clipped or
// superseded pubID (it must be rolled back first).
func govPubBlockedBy(g *govState, pubID string) (GovLibraryPublication, bool) {
	for _, p := range g.Publications {
		if p.Status != "active" || p.ID == pubID {
			continue
		}
		for _, c := range p.Clipped {
			if c.PubID == pubID {
				return p, true
			}
		}
		for _, id := range p.Superseded {
			if id == pubID {
				return p, true
			}
		}
	}
	return GovLibraryPublication{}, false
}

// govLockedPack is a final (locked) pack that already printed a format for
// a wage period on or after a proposed effective date.
type govLockedPack struct {
	OrgID    string    `json:"org_id"`
	BundleID string    `json:"bundle_id"`
	Period   string    `json:"period"`
	LockedAt time.Time `json:"locked_at"`
}

// govPublishPreview reports, per layout in an approved release, the date it
// would take effect and any locked packs a back-dated version would contradict.
func (s *Server) handleGovPublishPreview(w http.ResponseWriter, r *http.Request, p params, a *authCtx) *apiError {
	if e := govGuard(a); e != nil {
		return e
	}
	rel, e := s.govGetRelease(p["id"])
	if e != nil {
		return e
	}
	from := r.URL.Query().Get("effective_from")
	if from == "" {
		from = govNextPeriodStart(s.now())
	}
	if !validDate(from) {
		return errf(http.StatusBadRequest, "invalid_date", "effective_from must be YYYY-MM-DD")
	}
	out := []map[string]any{}
	for _, it := range rel.Items {
		if it.Kind != "layout" || it.Layout == nil {
			continue
		}
		locks, err := s.repo.GovLockedPacks(it.Layout.FormatID, from[:7])
		if err != nil {
			return repoErr(err)
		}
		var timeline []GovLibraryPublication
		s.repo.GovRead(func(g *govState) { timeline = govTimeline(g, it.Layout.FormatID) })
		out = append(out, map[string]any{"format_id": it.Layout.FormatID, "label": it.Label, "locked_packs": locks, "timeline": timeline,
			"backdated": from < s.now().Format("2006-01-02")})
	}
	writeJSON(w, http.StatusOK, map[string]any{"effective_from": from, "default_effective_from": govNextPeriodStart(s.now()), "layouts": out,
		"note": "Wage periods from this date use the new version; earlier periods keep the previous one. Locked packs are never rewritten."})
	return nil
}

// govTimeline lists every publication of a format (newest first), without entries.
func govTimeline(g *govState, formatID string) []GovLibraryPublication {
	out := []GovLibraryPublication{}
	for i := len(g.Publications) - 1; i >= 0; i-- {
		p := g.Publications[i]
		if p.FormatID == formatID {
			p.Entry = workforce.FormatEntry{Title: p.Entry.Title, FormCode: p.Entry.FormCode}
			out = append(out, p)
		}
	}
	return out
}

// govLibraryEntries builds the listing entries, global and per org.
func govLibraryEntries(versions map[string][]GovLibraryPublication, today string, base workforce.Library) ([]workforce.FormatEntry, map[string][]workforce.FormatEntry) {
	var global []workforce.FormatEntry
	byOrg := map[string][]workforce.FormatEntry{}
	ids := make([]string, 0, len(versions))
	for id := range versions {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for _, id := range ids {
		groups := map[string][]GovLibraryPublication{}
		for _, v := range versions[id] {
			k := ""
			if v.Scope == "org" {
				k = v.TargetOrgID
			}
			groups[k] = append(groups[k], v)
		}
		for org, vs := range groups {
			var b *workforce.FormatEntry
			if vs[0].ReplacesBase {
				if e, ok := base.Get(id); ok {
					b = &e
				}
			}
			e := govListingEntry(vs, today, b)
			if org == "" {
				global = append(global, e)
			} else {
				byOrg[org] = append(byOrg[org], e)
			}
		}
	}
	return global, byOrg
}

// ---------- where a layout applies (builder applicability) ----------

// govLimitApplicability marks an item not applicable when the version of its
// layout in force for the period is limited to other locations or
// contractors of the organisation.
func (s *Server) govLimitApplicability(items []workforce.Applicability, locs []workforce.Location) []workforce.Applicability {
	g := &s.gov
	if !g.ready || len(items) == 0 {
		return items
	}
	orgOf := make(map[string]string, len(locs))
	for _, l := range locs {
		orgOf[l.ID] = l.OrgID
	}
	g.mu.RLock()
	defer g.mu.RUnlock()
	for i, it := range items {
		versions := g.versions[it.FormatID]
		if len(versions) == 0 || it.State != "applicable" {
			continue
		}
		var mine []GovLibraryPublication
		for _, v := range versions {
			if v.Scope == "org" && v.TargetOrgID == orgOf[it.LocationID] {
				mine = append(mine, v)
			}
		}
		v, ok := govVersionForPeriod(mine, it.Period)
		if !ok || v.Applies == nil {
			continue
		}
		if a := v.Applies; len(a.LocationIDs) > 0 && !contains(a.LocationIDs, it.LocationID) {
			items[i].State, items[i].Reason = "not_applicable", "The register builder limits this layout to other locations of the organisation."
		} else if len(a.Contractors) > 0 && it.Contractor != "" && !contains(a.Contractors, it.Contractor) {
			items[i].State, items[i].Reason = "not_applicable", "The register builder limits this layout to other contractors at this site."
		}
	}
	return items
}
