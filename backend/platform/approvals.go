// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

// RUN12 Review and exact-version approval, HOME04 My approvals
// (docs/project/CONTRACTS_PHASE2.md, "Approvals").
//
// An approval binds the sha256 of one artefact version: a bundle's manifest
// (ZIP hash and every item hash), a return file generation, or a notices
// pack. When the subject's current version hash differs from the approval's
// the approval is stale and cannot be decided or used for delivery; a new
// request is needed. The requester (maker) can never decide (checker); the
// decider must hold approval.decide and, when the request names a reviewer,
// be that reviewer. Every decision carries a note.
//
// Bundles carry a review state derived from approvals and deliveries:
// preview → submitted → approved → released. The org setting
// require_approval_before_download (default off) makes a bundle ZIP download
// require an approval of its current version.

import (
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
)

func (s *Server) registerReviewRoutes() {
	rt := s.router
	rt.addCap("GET", "/approvals", "approval.read", s.handleListApprovals)
	rt.addCap("POST", "/approvals", "approval.request", s.handleRequestApproval)
	rt.addCap("GET", "/approvals/{id}", "approval.read", s.handleGetApproval)
	rt.addCap("POST", "/approvals/{id}/decision", "approval.decide", s.handleDecideApproval)
	rt.addCap("POST", "/approvals/{id}/withdraw", "approval.request", s.handleWithdrawApproval)
	rt.addCap("GET", "/review/subjects/{type}/{id}", "approval.read", s.handleReviewSubject)
	rt.addCap("GET", "/review/settings", "approval.read", s.handleGetReviewSettings)
	rt.addCap("PUT", "/review/settings", "organization.manage", s.handlePutReviewSettings)
	rt.addCap("GET", "/review/reviewers", "approval.read", s.handleListReviewers)
	s.registerFactsRoutes()
	s.registerInfoRequestRoutes()
	s.registerAdvisoryRoutes()
	s.registerDeliveryRoutes()
	s.registerMappingRoutes()
}

// ---------- subjects ----------

// reviewSubject is the current version of something that can be approved.
type reviewSubject struct {
	Type        string
	ID          string
	Title       string
	VersionHash string // "" when the subject has no finished version yet
	LocationIDs []string
	CreatedBy   string
	// artefact is the downloadable file for delivery (hash = ArtefactSHA).
	ArtefactSHA string
	Filename    string
	ContentType string
	load        func() ([]byte, *apiError)
	// Covers are the current versions of the subject's inputs; CoverIssue
	// says why the version was already built from outdated inputs (R12.04).
	Covers     map[string]string
	CoverIssue string
}

// subjectResolver finds the current version of a subject in the caller's
// org and scope. Other workstreams may register theirs (e.g. layout_release,
// rule_release) with registerApprovalSubject.
type subjectResolver func(s *Server, a *authCtx, id string) (reviewSubject, *apiError)

var (
	approvalSubjectsMu sync.RWMutex
	approvalSubjects   = map[string]subjectResolver{}
)

// registerApprovalSubject lets another workstream make its artefacts
// approvable through this API (e.g. D's layout_release and rule_release).
func registerApprovalSubject(subjectType string, r subjectResolver) {
	approvalSubjectsMu.Lock()
	defer approvalSubjectsMu.Unlock()
	approvalSubjects[subjectType] = r
}

func init() {
	registerApprovalSubject("bundle", (*Server).bundleSubject)
	registerApprovalSubject("return_generation", (*Server).returnSubject)
	registerApprovalSubject("notice_pack", (*Server).noticePackSubject)
}

func (s *Server) resolveSubject(a *authCtx, typ, id string) (reviewSubject, *apiError) {
	approvalSubjectsMu.RLock()
	r := approvalSubjects[typ]
	approvalSubjectsMu.RUnlock()
	if r == nil {
		return reviewSubject{}, errf(http.StatusBadRequest, "invalid_subject_type", "subject_type must be bundle, return_generation or notice_pack")
	}
	if id == "" || len(id) > 64 {
		return reviewSubject{}, errNotFoundAPI
	}
	return r(s, a, id)
}

func bHashParts(parts ...string) string {
	h := sha256.New()
	for _, p := range parts {
		h.Write([]byte(p))
		h.Write([]byte{0})
	}
	return hex.EncodeToString(h.Sum(nil))
}

// bundleManifestHash is the version hash of a bundle: its ZIP and every
// rendered file, in item order.
func bundleManifestHash(b Bundle) string {
	if b.ZipSHA256 == "" || (b.Status != "done" && b.Status != "partial") {
		return ""
	}
	parts := []string{"bundle-manifest-v1", b.ID, b.ZipSHA256, b.Request.DatasetID}
	for _, it := range b.Items {
		parts = append(parts, it.Status, it.PDFSHA256, it.XLSXSHA256)
	}
	return bHashParts(parts...)
}

func bundleLocations(b Bundle) []string {
	seen := map[string]bool{}
	var out []string
	for _, id := range b.Request.LocationIDs {
		if !seen[id] {
			seen[id] = true
			out = append(out, id)
		}
	}
	for _, it := range b.Items {
		if !seen[it.LocationID] {
			seen[it.LocationID] = true
			out = append(out, it.LocationID)
		}
	}
	return out
}

func (s *Server) bundleSubject(a *authCtx, id string) (reviewSubject, *apiError) {
	b, err := s.repo.Bundle(a.Org.ID, id)
	if err != nil {
		return reviewSubject{}, repoErr(err)
	}
	if !bundleInScope(a, b) {
		return reviewSubject{}, errNotFoundAPI
	}
	title := "Bundle " + b.ID
	if b.Request.PeriodFrom != "" {
		title += " · " + b.Request.PeriodFrom
		if b.Request.PeriodTo != b.Request.PeriodFrom {
			title += " to " + b.Request.PeriodTo
		}
	}
	title += " · " + itoa(b.Done) + " register(s)"
	covers, issue := s.bundleCovers(a.Org.ID, b)
	return reviewSubject{Type: "bundle", ID: b.ID, Title: title, VersionHash: bundleManifestHash(b), LocationIDs: bundleLocations(b), Covers: covers, CoverIssue: issue,
		ArtefactSHA: b.ZipSHA256, Filename: "records-bundle-" + b.ID + ".zip", ContentType: "application/zip",
		load: func() ([]byte, *apiError) {
			data, err := s.arts.Get("bundles/" + b.ID + ".zip")
			if err != nil {
				return nil, repoErr(err)
			}
			if sha256Hex(data) != b.ZipSHA256 {
				return nil, errf(http.StatusInternalServerError, "integrity", "stored bundle failed its integrity check")
			}
			return data, nil
		}}, nil
}

func generationHash(g returnGeneration) string {
	parts := []string{"return-generation-v1", g.ReturnID, g.GenerationID, g.DatasetID, g.CreatedAt.UTC().Format(time.RFC3339Nano)}
	for _, f := range g.Result.Files {
		parts = append(parts, f.Name, f.SHA256)
	}
	return bHashParts(parts...)
}

func (s *Server) returnSubject(a *authCtx, id string) (reviewSubject, *apiError) {
	g, e := s.scopedGeneration(a, id)
	if e != nil {
		return reviewSubject{}, e
	}
	title := "Return file " + g.RuleKey + " · " + g.Period + " · " + s.locationLabel(a.Org.ID, g.LocationID)
	sub := reviewSubject{Type: "return_generation", ID: g.ReturnID, Title: title, VersionHash: generationHash(g), LocationIDs: []string{g.LocationID}}
	if len(g.Result.Files) > 0 {
		f := g.Result.Files[0]
		sub.ArtefactSHA, sub.Filename, sub.ContentType = f.SHA256, f.Name, f.ContentType
		sub.load = func() ([]byte, *apiError) {
			data, err := s.arts.Get(returnArtifact(g.OrgID, g.ReturnID, g.GenerationID, f.Name))
			if err != nil {
				return nil, repoErr(err)
			}
			if sha256Hex(data) != f.SHA256 {
				return nil, errf(http.StatusInternalServerError, "integrity", "stored return file failed its integrity check")
			}
			return data, nil
		}
	}
	return sub, nil
}

func (s *Server) noticePackSubject(a *authCtx, id string) (reviewSubject, *apiError) {
	pk, st, e := s.noticePackFor(a, id)
	if e != nil {
		return reviewSubject{}, e
	}
	sub := reviewSubject{Type: "notice_pack", ID: pk.ID, Title: "Notices pack " + pk.ID, LocationIDs: pk.Request.LocationIDs,
		ArtefactSHA: pk.ZipSHA256, Filename: "records-notices-" + pk.ID + ".zip", ContentType: "application/zip",
		load: func() ([]byte, *apiError) { return s.noticeZip(pk, st) }}
	if pk.ZipSHA256 != "" && (pk.Status == "done" || pk.Status == "partial") {
		sub.VersionHash = bHashParts("notice-pack-v1", pk.ID, pk.ZipSHA256)
	}
	return sub, nil
}

// ---------- helpers ----------

// cleanNote accepts multi-line text without other control characters.
func cleanNote(s string, max int) (string, bool) {
	s = strings.TrimSpace(strings.ReplaceAll(s, "\r\n", "\n"))
	if !utf8.ValidString(s) || utf8.RuneCountInString(s) > max {
		return "", false
	}
	for _, r := range s {
		if (r < 0x20 && r != '\n' && r != '\t') || r == 0x7f {
			return "", false
		}
	}
	return s, true
}

// userCan reports whether a stored user's role holds capability c.
func userCan(u User, orgKind, c string) bool {
	d, ok := effectiveRole(u, orgKind)
	return ok && contains(d.Caps, c)
}

// memberNames maps the org's user ids to names (for views).
func (s *Server) memberNames(orgID string) map[string]string {
	out := map[string]string{}
	users, _ := s.repo.ListUsers(orgID)
	for _, u := range users {
		out[u.ID] = u.Name
	}
	return out
}

func scopeCovers(a *authCtx, locIDs []string) bool {
	if !a.scoped() {
		return true
	}
	if len(locIDs) == 0 {
		return false
	}
	for _, id := range locIDs {
		if !a.inScope(id) {
			return false
		}
	}
	return true
}

// currentHash returns the subject's current version hash ("" when it no
// longer exists or has no finished version).
func (s *Server) approvalView(a *authCtx, ap Approval, names map[string]string, now subjectNow) map[string]any {
	current := now.hash
	stale := current != ap.VersionHash
	changes := coverChanges(ap.Covers, now.covers)
	superseded := !stale && len(changes) > 0
	hist := make([]map[string]any, 0, len(ap.History))
	for _, h := range ap.History {
		hist = append(hist, map[string]any{"at": h.At, "by": h.By, "by_name": names[h.By], "action": h.Action, "note": h.Note})
	}
	state := ap.Status
	if stale && (ap.Status == "pending" || ap.Status == "approved") {
		state = "stale"
	}
	if superseded && (ap.Status == "pending" || ap.Status == "approved") {
		state = "superseded"
	}
	canDecide := a.can("approval.decide") && ap.Status == "pending" && !stale && !superseded && ap.RequestedBy != a.User.ID &&
		(ap.ReviewerID == "" || ap.ReviewerID == a.User.ID)
	why := ""
	switch {
	case ap.Status != "pending":
		why = "already decided"
	case stale:
		why = "the artefact changed after this request; request approval of the new version"
	case superseded:
		why = "an input changed after this request (" + coverLabels(changes) + "); regenerate and request approval again"
	case ap.RequestedBy == a.User.ID:
		why = "you requested this approval; another person must decide (maker and checker differ)"
	case !a.can("approval.decide"):
		why = "your role cannot decide approvals"
	case ap.ReviewerID != "" && ap.ReviewerID != a.User.ID:
		why = "assigned to " + names[ap.ReviewerID]
	}
	return map[string]any{
		"id": ap.ID, "subject_type": ap.SubjectType, "subject_id": ap.SubjectID, "title": ap.Title,
		"version_hash": ap.VersionHash, "current_version_hash": current, "stale": stale, "state": state,
		"status": ap.Status, "requested_by": ap.RequestedBy, "requested_by_name": names[ap.RequestedBy], "requested_at": ap.RequestedAt,
		"request_note": ap.RequestNote, "reviewer_id": ap.ReviewerID, "reviewer_name": names[ap.ReviewerID], "due_date": ap.DueDate,
		"decided_by": ap.DecidedBy, "decided_by_name": names[ap.DecidedBy], "decided_at": ap.DecidedAt, "note": ap.Note,
		"history": hist, "location_ids": ap.LocationIDs, "can_decide": canDecide, "cannot_decide_reason": why,
		"covers": ap.Covers, "superseded": superseded, "changed_inputs": changes,
		"signed_copies": ap.SignedCopies, // D-025: signed packs made from this approved version (delivery_signed.go)
	}
}

func (s *Server) visibleApprovals(a *authCtx) ([]Approval, error) {
	list, err := s.repo.ListApprovals(a.Org.ID)
	if err != nil {
		return nil, err
	}
	out := list[:0]
	for _, ap := range list {
		if scopeCovers(a, ap.LocationIDs) {
			out = append(out, ap)
		}
	}
	return out, nil
}

// ---------- handlers ----------

func (s *Server) handleListApprovals(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	q := r.URL.Query()
	off, lim, pe := reviewPage(r)
	if pe != nil {
		return pe
	}
	list, err := s.visibleApprovals(a)
	if err != nil {
		return repoErr(err)
	}
	names := s.memberNames(a.Org.ID)
	hashes := map[string]subjectNow{}
	box, status, typ := q.Get("box"), q.Get("status"), q.Get("subject_type")
	out := []map[string]any{}
	counts := map[string]int{"pending_for_me": 0, "requested_by_me": 0}
	for _, ap := range list {
		k := ap.SubjectType + "|" + ap.SubjectID
		if _, ok := hashes[k]; !ok {
			hashes[k] = s.currentOf(a, ap.SubjectType, ap.SubjectID)
		}
		v := s.approvalView(a, ap, names, hashes[k])
		forMe := ap.Status == "pending" && ap.RequestedBy != a.User.ID && a.can("approval.decide") && (ap.ReviewerID == "" || ap.ReviewerID == a.User.ID)
		mine := ap.RequestedBy == a.User.ID
		v["for_me"], v["mine"] = forMe, mine
		if forMe {
			counts["pending_for_me"]++
		}
		if mine {
			counts["requested_by_me"]++
		}
		switch box {
		case "for_me":
			if !forMe {
				continue
			}
		case "mine":
			if !mine {
				continue
			}
		}
		if status != "" && v["state"] != status && ap.Status != status {
			continue
		}
		if typ != "" && ap.SubjectType != typ {
			continue
		}
		if sid := q.Get("subject_id"); sid != "" && ap.SubjectID != sid {
			continue
		}
		out = append(out, v)
	}
	out, page := reviewSlice(out, off, lim)
	writeJSON(w, http.StatusOK, map[string]any{"approvals": out, "counts": counts, "page": page})
	return nil
}

type approvalReq struct {
	SubjectType string `json:"subject_type"`
	SubjectID   string `json:"subject_id"`
	ReviewerID  string `json:"reviewer_id"`
	Note        string `json:"note"`
	DueDate     string `json:"due_date"`
}

func (s *Server) handleRequestApproval(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	var req approvalReq
	if e := decodeJSON(r, &req); e != nil {
		return e
	}
	ap, e := s.requestApproval(a, req)
	if e != nil {
		return e
	}
	writeJSON(w, http.StatusCreated, s.approvalView(a, ap, s.memberNames(a.Org.ID), subjectNow{hash: ap.VersionHash, covers: ap.Covers}))
	return nil
}

// requestApproval creates a pending approval of the subject's current
// version (other workstreams may call it directly).
func (s *Server) requestApproval(a *authCtx, req approvalReq) (Approval, *apiError) {
	note, ok := cleanNote(req.Note, 2000)
	if !ok {
		return Approval{}, errf(http.StatusBadRequest, "invalid_note", "note must be at most 2000 characters of plain text")
	}
	if req.DueDate != "" && !validDate(req.DueDate) {
		return Approval{}, errf(http.StatusBadRequest, "invalid_due_date", "due_date must be YYYY-MM-DD")
	}
	sub, e := s.resolveSubject(a, req.SubjectType, req.SubjectID)
	if e != nil {
		return Approval{}, e
	}
	if sub.VersionHash == "" {
		return Approval{}, errf(http.StatusConflict, "not_ready", "this %s has no finished version to approve yet", strings.ReplaceAll(sub.Type, "_", " "))
	}
	if sub.CoverIssue != "" {
		return Approval{}, errf(http.StatusConflict, "superseded_inputs", "this version was built from outdated inputs: %s; regenerate it before requesting approval", sub.CoverIssue)
	}
	if req.ReviewerID != "" {
		u, err := s.repo.UserByID(req.ReviewerID)
		if err != nil || u.OrgID != a.Org.ID {
			return Approval{}, errf(http.StatusBadRequest, "invalid_reviewer", "the reviewer must be a member of this organisation")
		}
		if u.ID == a.User.ID {
			return Approval{}, errf(http.StatusBadRequest, "self_review", "you cannot be the reviewer of your own request (maker and checker differ)")
		}
		if !userCan(u, a.Org.Kind, "approval.decide") {
			return Approval{}, errf(http.StatusBadRequest, "invalid_reviewer", "%s's role cannot decide approvals", u.Name)
		}
	}
	existing, err := s.repo.ListApprovals(a.Org.ID)
	if err != nil {
		return Approval{}, repoErr(err)
	}
	for _, x := range existing {
		if x.SubjectType == sub.Type && x.SubjectID == sub.ID && x.VersionHash == sub.VersionHash && (x.Status == "pending" || x.Status == "approved") &&
			len(coverChanges(x.Covers, sub.Covers)) == 0 {
			return Approval{}, &apiError{Status: http.StatusConflict, Code: "already_" + map[string]string{"pending": "requested", "approved": "approved"}[x.Status],
				Msg: "this exact version already has a " + x.Status + " approval", Extra: map[string]any{"approval_id": x.ID}}
		}
	}
	now := s.now()
	ap := Approval{ID: newID("apr_"), OrgID: a.Org.ID, SubjectType: sub.Type, SubjectID: sub.ID, VersionHash: sub.VersionHash, Title: sub.Title,
		LocationIDs: sub.LocationIDs, Status: "pending", RequestedBy: a.User.ID, RequestedAt: now, RequestNote: note, ReviewerID: req.ReviewerID,
		DueDate: req.DueDate, Covers: sub.Covers, History: []ApprovalEvent{{At: now, By: a.User.ID, Action: "requested", Note: note}}}
	// Earlier pending requests for older versions are superseded.
	for _, x := range existing {
		if x.SubjectType == sub.Type && x.SubjectID == sub.ID && x.Status == "pending" && (x.VersionHash != sub.VersionHash || len(coverChanges(x.Covers, sub.Covers)) > 0) {
			_, _ = s.repo.UpdateApproval(a.Org.ID, x.ID, func(p *Approval) error {
				p.Status = "withdrawn"
				p.History = append(p.History, ApprovalEvent{At: now, By: a.User.ID, Action: "withdrawn", Note: "superseded by " + ap.ID + " for a newer version"})
				return nil
			})
		}
	}
	if err := s.repo.PutApproval(ap); err != nil {
		return Approval{}, repoErr(err)
	}
	return ap, nil
}

func (s *Server) approvalFor(a *authCtx, id string) (Approval, *apiError) {
	ap, err := s.repo.Approval(a.Org.ID, id)
	if err != nil {
		return ap, repoErr(err)
	}
	if !scopeCovers(a, ap.LocationIDs) {
		return ap, errNotFoundAPI
	}
	return ap, nil
}

func (s *Server) handleGetApproval(w http.ResponseWriter, r *http.Request, p params, a *authCtx) *apiError {
	ap, e := s.approvalFor(a, p["id"])
	if e != nil {
		return e
	}
	v := s.approvalView(a, ap, s.memberNames(a.Org.ID), s.currentOf(a, ap.SubjectType, ap.SubjectID))
	if ap.SubjectType == "bundle" {
		if b, err := s.repo.Bundle(a.Org.ID, ap.SubjectID); err == nil {
			v["subject"] = s.bundleEvidence(a, b)
		}
	}
	writeJSON(w, http.StatusOK, v)
	return nil
}

// bundleEvidence is what a reviewer sees about the bundle: scope, items,
// hashes and missing facts.
func (s *Server) bundleEvidence(a *authCtx, b Bundle) map[string]any {
	missing := map[string]int{}
	total := 0
	for _, it := range b.Items {
		for k, n := range it.MissingByBinding {
			missing[k] += n
			total += n
		}
	}
	ds, _ := s.repo.Dataset(a.Org.ID, b.Request.DatasetID)
	return map[string]any{"bundle_id": b.ID, "status": b.Status, "request": b.Request, "items": b.Items, "not_rendered": len(b.Skipped),
		"zip_sha256": b.ZipSHA256, "manifest_hash": bundleManifestHash(b), "missing_by_binding": missing, "missing_total": total,
		"dataset":     map[string]any{"id": ds.ID, "name": ds.Name, "source_hash": ds.SourceHash, "origin": ds.Origin},
		"finished_at": b.FinishedAt, "tier": b.Tier}
}

func (s *Server) handleDecideApproval(w http.ResponseWriter, r *http.Request, p params, a *authCtx) *apiError {
	var req struct {
		Decision            string `json:"decision"` // approve | reject | request_changes
		Note                string `json:"note"`
		ExpectedVersionHash string `json:"expected_version_hash"`
	}
	if e := decodeJSON(r, &req); e != nil {
		return e
	}
	status := map[string]string{"approve": "approved", "reject": "rejected", "request_changes": "changes_requested"}[req.Decision]
	if status == "" {
		return errf(http.StatusBadRequest, "invalid_decision", "decision must be approve, reject or request_changes")
	}
	note, ok := cleanNote(req.Note, 2000)
	if !ok || note == "" {
		return errf(http.StatusBadRequest, "note_required", "every decision needs a note (at most 2000 characters)")
	}
	ap, e := s.approvalFor(a, p["id"])
	if e != nil {
		return e
	}
	if ap.RequestedBy == a.User.ID {
		return errf(http.StatusForbidden, "maker_checker", "you requested this approval; a different person must decide it")
	}
	if ap.ReviewerID != "" && ap.ReviewerID != a.User.ID {
		return errf(http.StatusForbidden, "not_assigned", "this approval is assigned to another reviewer")
	}
	now0 := s.currentOf(a, ap.SubjectType, ap.SubjectID)
	cur := now0.hash
	if cur != ap.VersionHash || (req.ExpectedVersionHash != "" && req.ExpectedVersionHash != ap.VersionHash) {
		return &apiError{Status: http.StatusConflict, Code: "stale_version", Msg: "the artefact changed after this approval was requested; the decision was not recorded",
			Extra: map[string]any{"current_version_hash": cur, "approval_version_hash": ap.VersionHash}}
	}
	if ch := coverChanges(ap.Covers, now0.covers); len(ch) > 0 {
		return &apiError{Status: http.StatusConflict, Code: "superseded", Msg: "an input changed after this approval was requested (" + coverLabels(ch) + "); the decision was not recorded",
			Extra: map[string]any{"changed_inputs": ch}}
	}
	now := s.now()
	ap, err := s.repo.UpdateApproval(a.Org.ID, ap.ID, func(x *Approval) error {
		if x.Status != "pending" {
			return errAlreadyDecided
		}
		x.Status, x.DecidedBy, x.DecidedAt, x.Note = status, a.User.ID, &now, note
		x.History = append(x.History, ApprovalEvent{At: now, By: a.User.ID, Action: status, Note: note})
		return nil
	})
	if err == errAlreadyDecided {
		return errf(http.StatusConflict, "already_decided", "this approval was already decided")
	}
	if err != nil {
		return repoErr(err)
	}
	writeJSON(w, http.StatusOK, s.approvalView(a, ap, s.memberNames(a.Org.ID), now0))
	return nil
}

var errAlreadyDecided = errNoChangeT("already decided")

type errNoChangeT string

func (e errNoChangeT) Error() string { return string(e) }

func (s *Server) handleWithdrawApproval(w http.ResponseWriter, r *http.Request, p params, a *authCtx) *apiError {
	ap, e := s.approvalFor(a, p["id"])
	if e != nil {
		return e
	}
	if ap.RequestedBy != a.User.ID && !a.Role.Admin {
		return errf(http.StatusForbidden, "not_requester", "only the requester or an administrator can withdraw a request")
	}
	now := s.now()
	ap, err := s.repo.UpdateApproval(a.Org.ID, ap.ID, func(x *Approval) error {
		if x.Status != "pending" {
			return errAlreadyDecided
		}
		x.Status = "withdrawn"
		x.History = append(x.History, ApprovalEvent{At: now, By: a.User.ID, Action: "withdrawn"})
		return nil
	})
	if err == errAlreadyDecided {
		return errf(http.StatusConflict, "already_decided", "only a pending request can be withdrawn")
	}
	if err != nil {
		return repoErr(err)
	}
	writeJSON(w, http.StatusOK, s.approvalView(a, ap, s.memberNames(a.Org.ID), s.currentOf(a, ap.SubjectType, ap.SubjectID)))
	return nil
}

// reviewState summarises a subject: preview → submitted → approved → released.
func (s *Server) reviewState(a *authCtx, sub reviewSubject) map[string]any {
	list, _ := s.repo.ListApprovals(a.Org.ID)
	names := s.memberNames(a.Org.ID)
	var latest, current *Approval
	history := []map[string]any{}
	for i := range list {
		ap := list[i]
		if ap.SubjectType != sub.Type || ap.SubjectID != sub.ID {
			continue
		}
		if latest == nil {
			latest = &list[i]
		}
		superseded := len(coverChanges(ap.Covers, sub.Covers)) > 0
		if current == nil && ap.VersionHash == sub.VersionHash && ap.Status != "withdrawn" && !superseded {
			current = &list[i]
		}
		history = append(history, s.approvalView(a, ap, names, subjectNow{hash: sub.VersionHash, covers: sub.Covers}))
	}
	state := "preview"
	if current != nil {
		switch current.Status {
		case "pending":
			state = "submitted"
		case "approved":
			state = "approved"
			if s.released(a.Org.ID, sub) {
				state = "released"
			}
		case "rejected", "changes_requested":
			state = current.Status
		}
	}
	settings, _ := s.repo.ReviewSettings(a.Org.ID)
	out := map[string]any{"subject_type": sub.Type, "subject_id": sub.ID, "title": sub.Title, "version_hash": sub.VersionHash,
		"artefact_sha256": sub.ArtefactSHA, "review_state": state, "approvals": history,
		"require_approval_before_download": settings.RequireApprovalBeforeDownload || s.platformRequiresApproval(),
		"platform_requires_approval":       s.platformRequiresApproval(), "ready": sub.VersionHash != ""}
	if current != nil {
		out["current_approval_id"] = current.ID
	}
	if latest != nil && (current == nil || latest.ID != current.ID) && latest.Status != "withdrawn" {
		out["stale_approval_id"] = latest.ID
	}
	if latest != nil && current == nil && latest.VersionHash == sub.VersionHash && (latest.Status == "approved" || latest.Status == "pending") {
		if ch := coverChanges(latest.Covers, sub.Covers); len(ch) > 0 {
			out["review_state"], out["superseded_inputs"] = "superseded", ch // R12.04
		}
	}
	return out
}

// released reports whether an approved version has been delivered: shared
// by link or downloaded after approval.
func (s *Server) released(orgID string, sub reviewSubject) bool {
	links, _ := s.repo.ListDeliveryLinks(orgID)
	for _, l := range links {
		if l.SubjectType == sub.Type && l.SubjectID == sub.ID && l.VersionHash == sub.VersionHash {
			return true
		}
	}
	rs, _ := s.repo.ListReceipts(orgID)
	for _, x := range rs {
		if x.SubjectType == sub.Type && x.SubjectID == sub.ID && x.ArtefactSHA256 == sub.ArtefactSHA && x.Channel == "member" && x.Approved {
			return true
		}
	}
	return false
}

// approvedApproval returns the approval of the subject's current version.
func (s *Server) approvedApproval(orgID string, sub reviewSubject) (Approval, bool) {
	list, _ := s.repo.ListApprovals(orgID)
	for _, ap := range list {
		if ap.SubjectType == sub.Type && ap.SubjectID == sub.ID && ap.VersionHash == sub.VersionHash && ap.Status == "approved" && sub.VersionHash != "" &&
			len(coverChanges(ap.Covers, sub.Covers)) == 0 {
			return ap, true
		}
	}
	return Approval{}, false
}

func (s *Server) handleReviewSubject(w http.ResponseWriter, r *http.Request, p params, a *authCtx) *apiError {
	sub, e := s.resolveSubject(a, p["type"], p["id"])
	if e != nil {
		return e
	}
	out := s.reviewState(a, sub)
	if sub.Type == "bundle" {
		if b, err := s.repo.Bundle(a.Org.ID, sub.ID); err == nil {
			out["subject"] = s.bundleEvidence(a, b)
		}
	}
	writeJSON(w, http.StatusOK, out)
	return nil
}

func (s *Server) handleGetReviewSettings(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	rs, err := s.repo.ReviewSettings(a.Org.ID)
	if err != nil {
		return repoErr(err)
	}
	writeJSON(w, http.StatusOK, map[string]any{"org_id": rs.OrgID, "require_approval_before_download": rs.RequireApprovalBeforeDownload,
		"updated_by": rs.UpdatedBy, "updated_at": rs.UpdatedAt, "platform_requires_approval": s.platformRequiresApproval(),
		"effective": rs.RequireApprovalBeforeDownload || s.platformRequiresApproval()})
	return nil
}

func (s *Server) handlePutReviewSettings(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	var req struct {
		RequireApprovalBeforeDownload *bool `json:"require_approval_before_download"`
	}
	if e := decodeJSON(r, &req); e != nil {
		return e
	}
	if req.RequireApprovalBeforeDownload == nil {
		return errf(http.StatusBadRequest, "invalid_request", "require_approval_before_download is required")
	}
	now := s.now()
	rs := ReviewSettings{OrgID: a.Org.ID, RequireApprovalBeforeDownload: *req.RequireApprovalBeforeDownload, UpdatedBy: a.User.ID, UpdatedAt: &now}
	if err := s.repo.PutReviewSettings(rs); err != nil {
		return repoErr(err)
	}
	writeJSON(w, http.StatusOK, rs)
	return nil
}

// handleListReviewers lists the members who may decide approvals (for the
// reviewer picker) without exposing more than name and role.
func (s *Server) handleListReviewers(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	users, err := s.repo.ListUsers(a.Org.ID)
	if err != nil {
		return repoErr(err)
	}
	out := []map[string]any{}
	for _, u := range users {
		d, ok := effectiveRole(u, a.Org.Kind)
		if !ok {
			continue
		}
		out = append(out, map[string]any{"id": u.ID, "name": u.Name, "role": d.ID, "role_label": d.Label,
			"can_decide": contains(d.Caps, "approval.decide"), "can_respond": contains(d.Caps, "collection.respond"), "self": u.ID == a.User.ID})
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i]["name"].(string) < out[j]["name"].(string) })
	writeJSON(w, http.StatusOK, map[string]any{"members": out})
	return nil
}

// requireApprovedDownload enforces require_approval_before_download for a
// bundle ZIP download. The return values say whether the version is
// approved (for the receipt).
func (s *Server) requireApprovedDownload(a *authCtx, b Bundle) (bool, *apiError) {
	sub := reviewSubject{Type: "bundle", ID: b.ID, VersionHash: bundleManifestHash(b), ArtefactSHA: b.ZipSHA256}
	_, approved := s.approvedApproval(a.Org.ID, sub)
	rs, err := s.repo.ReviewSettings(a.Org.ID)
	if err != nil {
		return false, repoErr(err)
	}
	if (rs.RequireApprovalBeforeDownload || s.platformRequiresApproval()) && !approved {
		return false, errf(http.StatusConflict, "approval_required", "this organisation requires an approval of the exact bundle version before download; request one in Approval")
	}
	return approved, nil
}

// bundleReviewState is the review state shown on a bundle.
func (s *Server) bundleReviewState(a *authCtx, b Bundle) string {
	sub := reviewSubject{Type: "bundle", ID: b.ID, VersionHash: bundleManifestHash(b), ArtefactSHA: b.ZipSHA256}
	st, _ := s.reviewState(a, sub)["review_state"].(string)
	return st
}

// platformRequiresApproval reads the published platform workflow toggle of
// the same name (governance config, workstream D).
func (s *Server) platformRequiresApproval() bool {
	s.gov.mu.RLock()
	defer s.gov.mu.RUnlock()
	return s.gov.workflow["require_approval_before_download"]
}

// reviewPageDefault and reviewPageMax bound every list of workstream B so a
// response never grows with an org's history.
const (
	reviewPageDefault = 100
	reviewPageMax     = 500
)

// reviewPage reads ?limit and ?offset with strict validation.
func reviewPage(r *http.Request) (offset, limit int, e *apiError) {
	q := r.URL.Query()
	limit = reviewPageDefault
	if v := q.Get("limit"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 || n > reviewPageMax {
			return 0, 0, errf(http.StatusBadRequest, "invalid_limit", "limit must be between 1 and %d", reviewPageMax)
		}
		limit = n
	}
	if v := q.Get("offset"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 0 {
			return 0, 0, errf(http.StatusBadRequest, "invalid_offset", "offset must be a non-negative integer")
		}
		offset = n
	}
	return offset, limit, nil
}

// reviewSlice cuts one page from a filtered list and describes it.
func reviewSlice[T any](items []T, offset, limit int) ([]T, map[string]any) {
	total := len(items)
	if offset > total {
		offset = total
	}
	end := offset + limit
	if end > total {
		end = total
	}
	page := map[string]any{"offset": offset, "limit": limit, "total": total}
	if end < total {
		page["next_offset"] = end
	}
	return items[offset:end], page
}
