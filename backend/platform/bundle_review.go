package platform

// Re-run comparison, sign-off and the run's audit trail
// (records-product-gaps).
//
//   - GET  /bundles/{id}/diff?against=<id>  what changed since an earlier
//     run of the same scope: registers added, removed, changed (input data,
//     page content, status, missing values) and whether the dataset moved
//   - GET  /bundles/{id}/signoffs, POST     a reviewer's or auditor's
//     decision on the run or on one finding; it never changes the run
//   - GET  /bundles/{id}/trail              one time-ordered list of what
//     happened to the run: generation, chases (and how each was delivered),
//     requests and their answers, client-link use, sign-offs

import (
	"net/http"
	"sort"
	"strings"
	"time"
)

func (s *Server) registerBundleReviewRoutes() {
	rt := s.router
	rt.addCap("GET", "/bundles/{id}/diff", "output.read", s.handleBundleDiff)
	rt.addCap("GET", "/bundles/{id}/signoffs", "output.read", s.handleListSignoffs)
	rt.addCap("POST", "/bundles/{id}/signoffs", "audit.signoff", s.handleCreateSignoff)
	rt.addCap("GET", "/bundles/{id}/trail", "output.read", s.handleBundleTrail)
}

// ---------- diff ----------

func bundleItemKey(it BundleItem) string {
	return it.FormatID + "|" + it.LocationID + "|" + it.Period + "|" + it.Contractor
}

func sameStringSet(a, b []string) bool {
	x, y := append([]string(nil), a...), append([]string(nil), b...)
	sort.Strings(x)
	sort.Strings(y)
	return strings.Join(x, ",") == strings.Join(y, ",")
}

// previousRun finds the run to compare with: the recorded previous version,
// else the latest earlier run over the same sites and months.
func (s *Server) previousRun(a *authCtx, b Bundle) (Bundle, bool) {
	if b.Origin != nil && b.Origin.PreviousID != "" {
		if p, err := s.repo.Bundle(a.Org.ID, b.Origin.PreviousID); err == nil {
			return p, true
		}
	}
	all, err := s.repo.ListBundles(a.Org.ID)
	if err != nil {
		return Bundle{}, false
	}
	bl, bp := bundleScopeSets(b)
	var best Bundle
	found := false
	for _, x := range all {
		if x.ID == b.ID || !x.CreatedAt.Before(b.CreatedAt) || (x.Status != "done" && x.Status != "partial") {
			continue
		}
		xl, xp := bundleScopeSets(x)
		if !sameStringSet(bl, xl) || !sameStringSet(bp, xp) {
			continue
		}
		if !found || x.CreatedAt.After(best.CreatedAt) {
			best, found = x, true
		}
	}
	return best, found
}

func diffItemView(it BundleItem) map[string]any {
	return map[string]any{"format_id": it.FormatID, "title": nonEmpty(it.Title, it.FormatID), "location_id": it.LocationID,
		"location_name": it.LocationName, "period": it.Period, "contractor": it.Contractor, "status": it.Status,
		"missing_count": it.MissingCount, "pages": it.Pages}
}

func (s *Server) handleBundleDiff(w http.ResponseWriter, r *http.Request, p params, a *authCtx) *apiError {
	b, e := s.scopedBundle(a, p["id"])
	if e != nil {
		return e
	}
	var prev Bundle
	if id := r.URL.Query().Get("against"); id != "" {
		x, e := s.scopedBundle(a, id)
		if e != nil {
			return e
		}
		prev = x
	} else {
		x, ok := s.previousRun(a, b)
		if !ok {
			writeJSON(w, http.StatusOK, map[string]any{"bundle_id": b.ID, "against": nil, "added": []any{}, "removed": []any{},
				"changed": []any{}, "unchanged": 0, "note": "No earlier run of the same sites and months to compare with."})
			return nil
		}
		prev = x
	}
	old := map[string]BundleItem{}
	for _, it := range prev.Items {
		old[bundleItemKey(it)] = it
	}
	added, changed, removed := []map[string]any{}, []map[string]any{}, []map[string]any{}
	unchanged := 0
	seen := map[string]bool{}
	for _, it := range b.Items {
		k := bundleItemKey(it)
		seen[k] = true
		o, ok := old[k]
		if !ok {
			added = append(added, diffItemView(it))
			continue
		}
		var why []string
		if o.Status != it.Status {
			why = append(why, "status "+o.Status+" → "+it.Status)
		}
		if o.MissingCount != it.MissingCount {
			why = append(why, "missing values "+itoa(o.MissingCount)+" → "+itoa(it.MissingCount))
		}
		dataChanged := o.InputHash != "" && it.InputHash != "" && o.InputHash != it.InputHash
		if dataChanged {
			why = append(why, "input data changed")
		}
		if o.PDFSHA256 != "" && it.PDFSHA256 != "" && o.PDFSHA256 != it.PDFSHA256 && !dataChanged && it.ReusedFrom == "" {
			why = append(why, "page content changed (same data: format or renderer)")
		}
		if o.Pages != it.Pages && it.Pages > 0 && o.Pages > 0 {
			why = append(why, "pages "+itoa(o.Pages)+" → "+itoa(it.Pages))
		}
		if len(why) == 0 {
			unchanged++
			continue
		}
		v := diffItemView(it)
		v["changes"], v["before"] = why, diffItemView(o)
		changed = append(changed, v)
	}
	for _, it := range prev.Items {
		if !seen[bundleItemKey(it)] {
			removed = append(removed, diffItemView(it))
		}
	}
	out := map[string]any{"bundle_id": b.ID, "against": map[string]any{"id": prev.ID, "created_at": prev.CreatedAt, "status": prev.Status,
		"dataset_id": prev.Request.DatasetID}, "dataset_changed": prev.Request.DatasetID != b.Request.DatasetID,
		"dataset_id": b.Request.DatasetID, "added": added, "removed": removed, "changed": changed, "unchanged": unchanged}
	switch {
	case len(added)+len(removed)+len(changed) == 0:
		out["note"] = "Nothing changed since run " + prev.ID + "."
	default:
		out["note"] = itoa(len(changed)) + " changed, " + itoa(len(added)) + " added, " + itoa(len(removed)) + " removed since run " + prev.ID + "."
	}
	writeJSON(w, http.StatusOK, out)
	return nil
}

// ---------- sign-off ----------

var signoffDecisions = map[string]string{"signed_off": "Signed off", "exceptions": "Signed off with exceptions", "not_signed_off": "Not signed off"}

func (s *Server) signoffView(x Signoff, names map[string]string) map[string]any {
	return map[string]any{"id": x.ID, "bundle_id": x.BundleID, "scope": x.Scope, "item_key": x.ItemKey, "decision": x.Decision,
		"decision_label": signoffDecisions[x.Decision], "note": x.Note, "zip_sha256": x.ZipSHA256, "by_name": names[x.By],
		"by_role": x.ByRole, "at": x.At}
}

func (s *Server) handleListSignoffs(w http.ResponseWriter, r *http.Request, p params, a *authCtx) *apiError {
	b, e := s.scopedBundle(a, p["id"])
	if e != nil {
		return e
	}
	all, _ := s.repo.ListSignoffs(a.Org.ID)
	names := s.memberNames(a.Org.ID)
	out := []map[string]any{}
	var current map[string]any
	for _, x := range all { // newest first
		if x.BundleID != b.ID {
			continue
		}
		v := s.signoffView(x, names)
		out = append(out, v)
		if current == nil && x.Scope == "run" {
			current = v
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"signoffs": out, "current": current, "can_sign": a.can("audit.signoff"),
		"note": "A sign-off records a decision; it does not change the registers."})
	return nil
}

func (s *Server) handleCreateSignoff(w http.ResponseWriter, r *http.Request, p params, a *authCtx) *apiError {
	b, e := s.scopedBundle(a, p["id"])
	if e != nil {
		return e
	}
	var body struct {
		Decision string `json:"decision"`
		Note     string `json:"note"`
		ItemKey  string `json:"item_key"`
	}
	if e := decodeJSON(r, &body); e != nil {
		return e
	}
	if _, ok := signoffDecisions[body.Decision]; !ok {
		return errf(http.StatusBadRequest, "invalid_decision", "decision must be signed_off, exceptions or not_signed_off")
	}
	note, ok := cleanNote(body.Note, 1000)
	if !ok {
		return errf(http.StatusBadRequest, "invalid_request", "note is too long")
	}
	if body.Decision != "signed_off" && strings.TrimSpace(note) == "" {
		return errf(http.StatusBadRequest, "note_required", "say what the exceptions or the reason are")
	}
	key, ok := cleanText(body.ItemKey, 200)
	if !ok {
		return errf(http.StatusBadRequest, "invalid_request", "item_key is invalid")
	}
	if b.Status != "done" && b.Status != "partial" {
		return errf(http.StatusConflict, "run_not_finished", "sign off a finished run (this one is %s)", b.Status)
	}
	scope := "run"
	if key != "" {
		scope = "finding"
	}
	x := Signoff{ID: newID("sgn_"), OrgID: a.Org.ID, BundleID: b.ID, Scope: scope, ItemKey: key, Decision: body.Decision, Note: note,
		ZipSHA256: b.ZipSHA256, By: a.User.ID, ByRole: a.Role.ID, At: s.now()}
	if err := s.repo.PutSignoff(x); err != nil {
		return repoErr(err)
	}
	s.writeAudit(AuditEntry{Time: x.At, RequestID: newID("req_"), OrgID: a.Org.ID, ActorID: a.User.ID, ActorEmail: a.User.Email, ActorRole: a.Role.ID,
		ActorOrgID: a.User.OrgID, Method: "POST", Route: "/bundles/{id}/signoffs", SubjectID: b.ID, Status: http.StatusCreated,
		Action: "signoff." + x.Decision, Detail: truncate(scope+" "+key, 200)})
	writeJSON(w, http.StatusCreated, s.signoffView(x, s.memberNames(a.Org.ID)))
	return nil
}

// ---------- trail ----------

type trailEvent struct {
	At     time.Time `json:"at"`
	Kind   string    `json:"kind"`
	Action string    `json:"action"`
	By     string    `json:"by_name"`
	Detail string    `json:"detail"`
	Ref    string    `json:"ref,omitempty"`
}

func (s *Server) handleBundleTrail(w http.ResponseWriter, r *http.Request, p params, a *authCtx) *apiError {
	b, e := s.scopedBundle(a, p["id"])
	if e != nil {
		return e
	}
	names := s.memberNames(a.Org.ID)
	who := func(id string) string {
		switch {
		case id == "system":
			return "Records (automatic)"
		case strings.HasPrefix(id, "contact:"):
			return "Client contact (by link)"
		}
		return nonEmpty(names[id], id)
	}
	ev := []trailEvent{{At: b.CreatedAt, Kind: "run", Action: "created", Detail: itoa(b.Total) + " register(s) asked for", Ref: b.ID}}
	if b.FinishedAt != nil {
		ev = append(ev, trailEvent{At: *b.FinishedAt, Kind: "run", Action: b.Status, Detail: itoa(b.Done) + " done, " + itoa(b.Failed) + " not produced", Ref: b.ID})
	}
	if chs, err := s.repo.ListChases(a.Org.ID); err == nil {
		for _, c := range chs {
			if c.BundleID != b.ID {
				continue
			}
			d := "to " + nonEmpty(c.ToName, "client") + ", " + itoa(c.Outstanding) + " outstanding: " + nonEmpty(c.DeliveryLabel, chaseCopyLabel)
			ev = append(ev, trailEvent{At: c.CreatedAt, Kind: "chase", Action: nonEmpty(c.Stage, "first"), By: who(c.CreatedBy), Detail: d, Ref: c.ID})
			if c.StoppedAt != nil {
				ev = append(ev, trailEvent{At: *c.StoppedAt, Kind: "chase", Action: "stopped", Detail: c.StopReason, Ref: c.ID})
			}
		}
	}
	if rqs, err := s.repo.ListInfoRequests(a.Org.ID); err == nil {
		for _, rq := range rqs {
			if rq.BundleID != b.ID {
				continue
			}
			for _, h := range rq.History {
				ev = append(ev, trailEvent{At: h.At, Kind: "request", Action: h.Action, By: who(h.By), Detail: truncate(rq.Title+": "+h.Note, 300), Ref: rq.ID})
			}
		}
	}
	if ls, err := s.repo.ListRequestLinks(a.Org.ID); err == nil {
		for _, l := range ls {
			if l.BundleID != b.ID {
				continue
			}
			for _, x := range l.Events {
				if x.Action == "opened" {
					continue // opens are in the audit log; keep the trail readable
				}
				by := who(x.By)
				if strings.HasPrefix(x.By, "contact:") {
					by = l.ContactName + " (by link)"
				}
				ev = append(ev, trailEvent{At: x.At, Kind: "link", Action: x.Action, By: by, Detail: x.Detail, Ref: l.ID})
			}
		}
	}
	if sg, err := s.repo.ListSignoffs(a.Org.ID); err == nil {
		for _, x := range sg {
			if x.BundleID == b.ID {
				ev = append(ev, trailEvent{At: x.At, Kind: "signoff", Action: x.Decision, By: who(x.By), Detail: truncate(signoffDecisions[x.Decision]+" "+x.ItemKey+": "+x.Note, 300), Ref: x.ID})
			}
		}
	}
	sort.SliceStable(ev, func(i, j int) bool { return ev[i].At.Before(ev[j].At) })
	writeJSON(w, http.StatusOK, map[string]any{"bundle_id": b.ID, "events": ev})
	return nil
}
