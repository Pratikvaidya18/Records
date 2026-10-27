// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

// RUN15 Secure delivery and receipts. An approved artefact version (bundle
// ZIP, return file, notices pack) is shared with a member or an external
// recipient through a time-limited link token. No email is sent: the page
// shows the link for the sender to copy. Only the token's sha256 is stored.
// Links expire and can be revoked. Every download (by link, or a member's
// own bundle download) is recorded as a receipt: who, when, a hash of the
// IP address and the artefact hash. Delivery is never a filing.
//
// External links need nothing beyond the token; they are rate limited per
// address and per token, answer 404 for any unknown, expired or revoked
// token alike, and expose only that one artefact and its sender's name.

import (
	"fmt"
	"net/http"
	"strings"
	"sync"
	"time"
)

const (
	defaultLinkHours = 72
	maxLinkHours     = 30 * 24
	deliveryNote     = "Delivered for review. Delivery is not a filing with any authority, and a downloaded file is not a filed return."
)

func (s *Server) registerDeliveryRoutes() {
	rt := s.router
	rt.addCap("GET", "/delivery/links", "delivery.read", s.handleListDeliveryLinks)
	rt.addCap("POST", "/delivery/links", "delivery.send", s.handleCreateDeliveryLink)
	rt.addCap("POST", "/delivery/links/{id}/revoke", "delivery.revoke", s.handleRevokeDeliveryLink)
	rt.addCap("GET", "/delivery/receipts", "delivery.read", s.handleListReceipts)
	// Public: the token is the only credential. A signed-in member link
	// also checks the session (sharedAccess).
	rt.add("GET", "/shared/{token}", false, s.handleSharedInfo)
	rt.add("GET", "/shared/{token}/download", false, s.handleSharedDownload)
}

// ---------- rate limiting for public links ----------

type hitWindow struct {
	start time.Time
	n     int
}

type sharedLimiter struct {
	mu   sync.Mutex
	hits map[string]*hitWindow
}

var (
	sharedLimitersMu sync.Mutex
	sharedLimiters   = map[*Server]*sharedLimiter{}
)

func (s *Server) sharedLimiter() *sharedLimiter {
	sharedLimitersMu.Lock()
	defer sharedLimitersMu.Unlock()
	l := sharedLimiters[s]
	if l == nil {
		l = &sharedLimiter{hits: map[string]*hitWindow{}}
		sharedLimiters[s] = l
	}
	return l
}

// allow counts one hit for key in a one-minute window.
func (l *sharedLimiter) allow(now time.Time, key string, max int) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	if len(l.hits) > 10000 {
		for k, w := range l.hits {
			if now.Sub(w.start) > time.Minute {
				delete(l.hits, k)
			}
		}
	}
	w := l.hits[key]
	if w == nil || now.Sub(w.start) > time.Minute {
		w = &hitWindow{start: now}
		l.hits[key] = w
	}
	w.n++
	return w.n <= max
}

const (
	sharedPerIPPerMinute    = 30
	sharedPerTokenPerMinute = 10
)

func ipHash(orgID, ip string) string { return bHashParts("records-ip-v1", orgID, ip)[:32] }

// ---------- views ----------

func linkStatus(l DeliveryLink, now time.Time) string {
	switch {
	case l.RevokedAt != nil:
		return "revoked"
	case !l.ExpiresAt.After(now):
		return "expired"
	}
	return "active"
}

func (s *Server) linkView(l DeliveryLink, names map[string]string) map[string]any {
	return map[string]any{"id": l.ID, "subject_type": l.SubjectType, "subject_id": l.SubjectID, "title": l.Title,
		"version_hash": l.VersionHash, "approval_id": l.ApprovalID, "recipient": l.Recipient, "note": l.Note,
		"created_by": l.CreatedBy, "created_by_name": names[l.CreatedBy], "created_at": l.CreatedAt, "expires_at": l.ExpiresAt,
		"revoked_at": l.RevokedAt, "revoked_by_name": names[l.RevokedBy], "downloads": l.Downloads, "last_access_at": l.LastAccess,
		"status": linkStatus(l, s.now()), "artefact_sha256": l.ArtefactSHA256, "signed_pack": l.ArtefactSHA256 != ""}
}

// ---------- member handlers ----------

func (s *Server) handleListDeliveryLinks(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	list, err := s.repo.ListDeliveryLinks(a.Org.ID)
	if err != nil {
		return repoErr(err)
	}
	q := r.URL.Query()
	off, lim, pe := reviewPage(r)
	if pe != nil {
		return pe
	}
	names := s.memberNames(a.Org.ID)
	out := []map[string]any{}
	for _, l := range list {
		if !scopeCovers(a, l.LocationIDs) && l.Recipient.UserID != a.User.ID {
			continue
		}
		if q.Get("box") == "to_me" && l.Recipient.UserID != a.User.ID {
			continue
		}
		if t := q.Get("subject_type"); t != "" && l.SubjectType != t {
			continue
		}
		if id := q.Get("subject_id"); id != "" && l.SubjectID != id {
			continue
		}
		v := s.linkView(l, names)
		if l.Recipient.UserID == a.User.ID {
			v["for_me"] = true
		}
		out = append(out, v)
	}
	out, page := reviewSlice(out, off, lim)
	writeJSON(w, http.StatusOK, map[string]any{"links": out, "note": deliveryNote, "page": page})
	return nil
}

func (s *Server) handleCreateDeliveryLink(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	var req struct {
		SubjectType    string            `json:"subject_type"`
		SubjectID      string            `json:"subject_id"`
		Recipient      DeliveryRecipient `json:"recipient"`
		ExpiresInHours int               `json:"expires_in_hours"`
		Note           string            `json:"note"`
	}
	if e := decodeJSON(r, &req); e != nil {
		return e
	}
	if req.ExpiresInHours == 0 {
		req.ExpiresInHours = defaultLinkHours
	}
	if req.ExpiresInHours < 1 || req.ExpiresInHours > maxLinkHours {
		return errf(http.StatusBadRequest, "invalid_expiry", "expires_in_hours must be between 1 and %d", maxLinkHours)
	}
	note, ok := cleanNote(req.Note, 1000)
	if !ok {
		return errf(http.StatusBadRequest, "invalid_note", "note must be at most 1000 characters of plain text")
	}
	rc := req.Recipient
	switch rc.Kind {
	case "member":
		u, err := s.repo.UserByID(rc.UserID)
		if err != nil || u.OrgID != a.Org.ID {
			return errf(http.StatusBadRequest, "invalid_recipient", "the recipient must be a member of this organisation")
		}
		rc = DeliveryRecipient{Kind: "member", UserID: u.ID, Name: u.Name, Email: u.Email}
	case "external":
		name, ok := cleanText(rc.Name, 120)
		if !ok || name == "" {
			return errf(http.StatusBadRequest, "invalid_recipient", "an external recipient needs a name (at most 120 characters)")
		}
		email := ""
		if rc.Email != "" {
			e, ok := normaliseEmail(rc.Email)
			if !ok {
				return errf(http.StatusBadRequest, "invalid_recipient", "the recipient email is not valid")
			}
			email = e
		}
		rc = DeliveryRecipient{Kind: "external", Name: name, Email: email}
	default:
		return errf(http.StatusBadRequest, "invalid_recipient", "recipient.kind must be member or external")
	}
	sub, e := s.resolveSubject(a, req.SubjectType, req.SubjectID)
	if e != nil {
		return e
	}
	if sub.load == nil || sub.ArtefactSHA == "" {
		return errf(http.StatusConflict, "not_ready", "there is no finished file to deliver")
	}
	ap, ok := s.approvedApproval(a.Org.ID, sub)
	if !ok {
		return errf(http.StatusConflict, "approval_required", "only an approved version can be delivered; request approval in Review and approval first")
	}
	// Sharing a file is charged like downloading it (once per bundle or
	// return generation; never for notices packs).
	tok := randomToken(24)
	now := s.now()
	l := DeliveryLink{ID: newID("dlv_"), OrgID: a.Org.ID, SubjectType: sub.Type, SubjectID: sub.ID, VersionHash: sub.VersionHash, ApprovalID: ap.ID,
		Title: sub.Title, LocationIDs: sub.LocationIDs, TokenHash: sha256Hex([]byte(tok)), Recipient: rc, Note: note, CreatedBy: a.User.ID,
		CreatedAt: now, ExpiresAt: now.Add(time.Duration(req.ExpiresInHours) * time.Hour)}
	var man SignedManifest
	switch sub.Type {
	case "bundle":
		if b, err := s.repo.Bundle(a.Org.ID, sub.ID); err == nil { // workstream O1: every register signed first (D-025)
			if e := s.requireSignedRegisters(b); e != nil {
				return e
			}
			// D-025: the signed registers are delivered (delivery_signed.go)
			sha, m, err := s.storeSignedDeliveryPack(b, ap, now)
			if err != nil {
				return errf(http.StatusInternalServerError, "signed_pack", "the signed pack could not be built: %s", err.Error())
			}
			l.ArtefactSHA256, man = sha, m
		}
		if e := s.chargeDownload(a, sub.ID); e != nil {
			return e
		}
	case "return_generation":
		if g, e := s.scopedGeneration(a, sub.ID); e == nil {
			if e := s.chargeDownload(a, g.GenerationID); e != nil {
				return e
			}
		}
	}
	if err := s.repo.PutDeliveryLink(l); err != nil {
		return repoErr(err)
	}
	if l.ArtefactSHA256 != "" {
		// the approval keeps its hash and decision; the signed pack made from it is recorded beside it
		if err := s.linkSignedCopy(a.Org.ID, ap.ID, ApprovalSignedCopy{SHA256: l.ArtefactSHA256, Channel: "link", LinkID: l.ID, At: now, By: a.User.ID,
			Digital: man.Digital, Hand: man.Hand, Unsigned: man.Unsigned}); err != nil {
			return repoErr(err)
		}
		s.auditSystem(a.Org.ID, "delivery.signed_pack", l.SubjectID, fmt.Sprintf("signed pack %s (%d digital, %d by hand, %d unsigned) for approved version %s, approval %s, link %s",
			l.ArtefactSHA256[:16], man.Digital, man.Hand, man.Unsigned, l.VersionHash[:16], ap.ID, l.ID))
	}
	v := s.linkView(l, s.memberNames(a.Org.ID))
	v["token"] = tok
	v["url"] = "/records/shared/" + tok
	v["note_delivery"] = deliveryNote
	v["no_email_sent"] = "No email was sent. Copy the link and give it to the recipient yourself; it is shown only once."
	writeJSON(w, http.StatusCreated, v)
	return nil
}

func (s *Server) handleRevokeDeliveryLink(w http.ResponseWriter, r *http.Request, p params, a *authCtx) *apiError {
	l, err := s.repo.DeliveryLink(a.Org.ID, p["id"])
	if err != nil {
		return repoErr(err)
	}
	if !scopeCovers(a, l.LocationIDs) {
		return errNotFoundAPI
	}
	now := s.now()
	l, err = s.repo.UpdateDeliveryLink(a.Org.ID, l.ID, func(x *DeliveryLink) error {
		if x.RevokedAt != nil {
			return errAlreadyDecided
		}
		x.RevokedAt, x.RevokedBy = &now, a.User.ID
		return nil
	})
	if err == errAlreadyDecided {
		return errf(http.StatusConflict, "already_revoked", "this link is already revoked")
	}
	if err != nil {
		return repoErr(err)
	}
	writeJSON(w, http.StatusOK, s.linkView(l, s.memberNames(a.Org.ID)))
	return nil
}

func (s *Server) handleListReceipts(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	list, err := s.repo.ListReceipts(a.Org.ID)
	if err != nil {
		return repoErr(err)
	}
	q := r.URL.Query()
	off, lim, pe := reviewPage(r)
	if pe != nil {
		return pe
	}
	links := map[string]DeliveryLink{}
	if ls, err := s.repo.ListDeliveryLinks(a.Org.ID); err == nil {
		for _, l := range ls {
			links[l.ID] = l
		}
	}
	out := []DeliveryReceipt{}
	for _, x := range list {
		if t := q.Get("subject_type"); t != "" && x.SubjectType != t {
			continue
		}
		if id := q.Get("subject_id"); id != "" && x.SubjectID != id {
			continue
		}
		if id := q.Get("link_id"); id != "" && x.LinkID != id {
			continue
		}
		if a.scoped() {
			// location users see receipts of links in their scope only
			l, ok := links[x.LinkID]
			if !ok || !scopeCovers(a, l.LocationIDs) {
				if x.Who != a.User.ID {
					continue
				}
			}
		}
		out = append(out, x)
	}
	out, page := reviewSlice(out, off, lim)
	writeJSON(w, http.StatusOK, map[string]any{"receipts": out, "note": deliveryNote, "page": page})
	return nil
}

// recordMemberReceipt logs a signed-in member's download.
func (s *Server) recordMemberReceipt(a *authCtx, r *http.Request, typ, id, sha string, approved bool) {
	_ = s.repo.AddReceipt(DeliveryReceipt{ID: newID("rcp_"), OrgID: a.Org.ID, SubjectType: typ, SubjectID: id, ArtefactSHA256: sha,
		Who: a.User.ID, WhoLabel: a.User.Name, Channel: "member", IPHash: ipHash(a.Org.ID, clientIP(r)), At: s.now(), Approved: approved})
}

// ---------- public link handlers ----------

// sharedLink resolves a token. Unknown, expired and revoked tokens are all
// 404 (indistinguishable); rate limits answer 429.
func (s *Server) sharedLink(w http.ResponseWriter, r *http.Request, token string) (DeliveryLink, *apiError) {
	now := s.now()
	lim := s.sharedLimiter()
	if !lim.allow(now, "ip|"+clientIP(r), sharedPerIPPerMinute) {
		w.Header().Set("Retry-After", "60")
		return DeliveryLink{}, errf(http.StatusTooManyRequests, "rate_limited", "too many requests; try again in a minute")
	}
	if len(token) < 20 || len(token) > 64 {
		return DeliveryLink{}, errNotFoundAPI
	}
	th := sha256Hex([]byte(token))
	if !lim.allow(now, "tok|"+th, sharedPerTokenPerMinute) {
		w.Header().Set("Retry-After", "60")
		return DeliveryLink{}, errf(http.StatusTooManyRequests, "rate_limited", "too many requests for this link; try again in a minute")
	}
	l, err := s.repo.DeliveryLinkByTokenHash(th)
	if err != nil || linkStatus(l, now) != "active" {
		return DeliveryLink{}, errNotFoundAPI
	}
	if l.Recipient.Kind == "member" {
		a, aerr := s.authenticate(r)
		if aerr != nil || a.User.ID != l.Recipient.UserID {
			return DeliveryLink{}, errf(http.StatusForbidden, "sign_in_required", "this link is for %s: sign in as that member to open it", l.Recipient.Name)
		}
	}
	return l, nil
}

// sharedSubject resolves the link's subject as the org (unscoped) and
// checks that it is still the delivered version.
func (s *Server) sharedSubject(l DeliveryLink) (reviewSubject, *apiError) {
	o, err := s.repo.Org(l.OrgID)
	if err != nil {
		return reviewSubject{}, errNotFoundAPI
	}
	sys := &authCtx{Org: orgView(o), caps: map[string]bool{}}
	sub, e := s.resolveSubject(sys, l.SubjectType, l.SubjectID)
	if e != nil || sub.load == nil {
		return reviewSubject{}, errNotFoundAPI
	}
	if sub.VersionHash != l.VersionHash {
		return reviewSubject{}, errf(http.StatusGone, "superseded", "the shared version was replaced; ask the sender for a new link")
	}
	return sub, nil
}

func (s *Server) handleSharedInfo(w http.ResponseWriter, r *http.Request, p params, _ *authCtx) *apiError {
	l, e := s.sharedLink(w, r, p["token"])
	if e != nil {
		return e
	}
	sub, e := s.sharedSubject(l)
	if e != nil {
		return e
	}
	org, _ := s.repo.Org(l.OrgID)
	sender := s.memberNames(l.OrgID)[l.CreatedBy]
	name, sha := sharedFile(l, sub)
	writeJSON(w, http.StatusOK, map[string]any{"title": l.Title, "subject_type": l.SubjectType, "file_name": name,
		"artefact_sha256": sha, "approved_sha256": sub.ArtefactSHA, "signed_pack": l.ArtefactSHA256 != "",
		"version_hash": l.VersionHash, "approved": true, "recipient": map[string]any{"kind": l.Recipient.Kind, "name": l.Recipient.Name},
		"from_org": org.Name, "from": sender, "shared_at": l.CreatedAt, "expires_at": l.ExpiresAt, "message": l.Note, "note": deliveryNote})
	return nil
}

func (s *Server) handleSharedDownload(w http.ResponseWriter, r *http.Request, p params, _ *authCtx) *apiError {
	l, e := s.sharedLink(w, r, p["token"])
	if e != nil {
		return e
	}
	sub, e := s.sharedSubject(l)
	if e != nil {
		return e
	}
	var data []byte
	if l.ArtefactSHA256 != "" {
		data, e = s.loadSignedDeliveryPack(l)
	} else {
		data, e = sub.load()
	}
	if e != nil {
		return e
	}
	name, sha := sharedFile(l, sub)
	now := s.now()
	who, label := "external:"+l.Recipient.Name, l.Recipient.Name+" (external, by link)"
	if l.Recipient.Kind == "member" {
		who, label = l.Recipient.UserID, l.Recipient.Name+" (member, by link)"
	}
	if err := s.repo.AddReceipt(DeliveryReceipt{ID: newID("rcp_"), OrgID: l.OrgID, LinkID: l.ID, SubjectType: l.SubjectType, SubjectID: l.SubjectID,
		ArtefactSHA256: sha, Who: who, WhoLabel: label, Channel: "link", IPHash: ipHash(l.OrgID, clientIP(r)), At: now, Approved: true}); err != nil {
		return repoErr(err) // no receipt, no download
	}
	_, _ = s.repo.UpdateDeliveryLink(l.OrgID, l.ID, func(x *DeliveryLink) error { x.Downloads++; x.LastAccess = &now; return nil })
	w.Header().Set("Content-Type", sub.ContentType)
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, strings.ReplaceAll(name, `"`, "")))
	w.Header().Set("X-Content-SHA256", sha)
	if l.ArtefactSHA256 != "" {
		w.Header().Set("X-Approved-SHA256", sub.ArtefactSHA)
	}
	w.Header().Set("X-Records-Note", deliveryNote)
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(data)
	return nil
}

// sharedFile is the name and hash of the file a link serves: the signed pack
// built at creation, else the approved artefact.
func sharedFile(l DeliveryLink, sub reviewSubject) (string, string) {
	if l.ArtefactSHA256 != "" {
		return strings.TrimSuffix(sub.Filename, ".zip") + "-signed.zip", l.ArtefactSHA256
	}
	return sub.Filename, sub.ArtefactSHA
}
