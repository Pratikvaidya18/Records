package platform

// Client request links (records-product-gaps).
//
// A client contact is not a member, so they cannot sign in. A request link
// lets one contact answer the open request items of one run and upload a
// file, without an account:
//
//   - scoped: the link names the run and the requests it covers; the contact
//     sees and answers only those items while they are open
//   - expiring: 1 to 30 days (default 14)
//   - revocable: POST /request-links/{id}/revoke ends it at once
//   - only the SHA-256 of the token is stored; the token is shown once
//   - every open, answer, upload and revoke is written to the org's audit
//     log and to the link's own event list
//
// An uploaded file is staged as a mapping session (RUN05 intake) for staff
// to check and convert; nothing reaches the registers unseen. Answers go to
// the request as "answered" and become data only when staff accept them.

import (
	"io"
	"net/http"
	"path/filepath"
	"strings"
	"time"
)

const (
	requestLinkDefaultDays = 14
	requestLinkMaxDays     = 30
	requestLinkPath        = "/records/r/"
)

func (s *Server) registerRequestLinkRoutes() {
	rt := s.router
	rt.addCap("GET", "/bundles/{id}/request-links", "collection.read", s.handleListRequestLinks)
	rt.addCap("POST", "/bundles/{id}/request-links", "collection.write", s.handleCreateRequestLink)
	rt.addCap("POST", "/request-links/{id}/revoke", "collection.write", s.handleRevokeRequestLink)
	// The contact has no session: the token in the path is the credential.
	rt.add("GET", "/public/request-links/{token}", false, s.handlePublicRequestLink)
	rt.add("POST", "/public/request-links/{token}/requests/{rid}/answer", false, s.handlePublicAnswer)
	rt.add("POST", "/public/request-links/{token}/upload", false, s.handlePublicUpload)
}

func requestLinkStatus(l RequestLink, now time.Time) string {
	switch {
	case l.RevokedAt != nil:
		return "revoked"
	case !now.Before(l.ExpiresAt):
		return "expired"
	}
	return "active"
}

// createRequestLink makes a link for open requests of the bundle. It
// returns the link and the token (shown once).
func (s *Server) createRequestLink(a *authCtx, b Bundle, requestIDs, itemKeys []string, name, email string, days int) (RequestLink, string, *apiError) {
	if days == 0 {
		days = requestLinkDefaultDays
	}
	if days < 1 || days > requestLinkMaxDays {
		return RequestLink{}, "", errf(http.StatusBadRequest, "invalid_request", "link_days must be between 1 and %d", requestLinkMaxDays)
	}
	if len(requestIDs) == 0 || len(requestIDs) > 50 {
		return RequestLink{}, "", errf(http.StatusBadRequest, "invalid_request", "name between 1 and 50 open requests of this run")
	}
	var ids []string
	for _, id := range requestIDs {
		rq, err := s.repo.InfoRequest(a.Org.ID, id)
		if err != nil || rq.BundleID != b.ID || !infoVisible(a, rq) {
			return RequestLink{}, "", errf(http.StatusBadRequest, "unknown_request", "%s is not a request of this run", truncate(id, 60))
		}
		if rq.Status != "open" && rq.Status != "answered" {
			return RequestLink{}, "", errf(http.StatusConflict, "request_closed", "request %s is %s", rq.ID, rq.Status)
		}
		if !contains(ids, id) {
			ids = append(ids, id)
		}
	}
	name, ok := cleanText(name, 120)
	if !ok {
		return RequestLink{}, "", errf(http.StatusBadRequest, "invalid_request", "contact_name is too long or has control characters")
	}
	if name == "" {
		name = "Client contact"
	}
	now := s.now()
	tok := randomToken(24)
	l := RequestLink{ID: newID("rql_"), OrgID: a.Org.ID, BundleID: b.ID, RequestIDs: ids, ItemKeys: itemKeys, ContactName: name,
		ContactEmail: strings.TrimSpace(email), TokenHash: sha256Hex([]byte(tok)), CreatedBy: a.User.ID, CreatedAt: now,
		ExpiresAt: now.AddDate(0, 0, days),
		Events:    []LinkEvent{{At: now, Action: "created", By: a.User.ID, Detail: truncate("for "+name+", "+itoa(len(ids))+" request(s), until "+now.AddDate(0, 0, days).Format("2006-01-02"), 200)}}}
	if err := s.repo.PutRequestLink(l); err != nil {
		return RequestLink{}, "", repoErr(err)
	}
	for _, id := range ids {
		_, _ = s.repo.UpdateInfoRequest(a.Org.ID, id, func(rq *InfoRequest) error {
			rq.History = append(rq.History, ApprovalEvent{At: now, By: a.User.ID, Action: "link_created",
				Note: truncate("Client link "+l.ID+" for "+name+" until "+l.ExpiresAt.Format("2006-01-02"), 300)})
			return nil
		})
	}
	s.writeAudit(AuditEntry{Time: now, RequestID: newID("req_"), OrgID: a.Org.ID, ActorID: a.User.ID, ActorEmail: a.User.Email, ActorRole: a.Role.ID,
		ActorOrgID: a.User.OrgID, Method: "POST", Route: "/bundles/{id}/request-links", SubjectID: l.ID, Status: http.StatusCreated,
		Action: "request_link.created", Detail: truncate("run "+b.ID+", "+itoa(len(ids))+" request(s), expires "+l.ExpiresAt.Format("2006-01-02"), 300)})
	return l, tok, nil
}

func (s *Server) requestLinkView(l RequestLink, names map[string]string) map[string]any {
	ev := make([]map[string]any, 0, len(l.Events))
	for _, e := range l.Events {
		by := names[e.By]
		if strings.HasPrefix(e.By, "contact:") {
			by = l.ContactName + " (by link)"
		}
		ev = append(ev, map[string]any{"at": e.At, "action": e.Action, "by_name": by, "detail": e.Detail})
	}
	ups := l.Uploads
	if ups == nil {
		ups = []LinkFile{}
	}
	return map[string]any{"id": l.ID, "bundle_id": l.BundleID, "request_ids": l.RequestIDs, "contact_name": l.ContactName,
		"contact_email": l.ContactEmail, "created_by_name": names[l.CreatedBy], "created_at": l.CreatedAt, "expires_at": l.ExpiresAt,
		"revoked_at": l.RevokedAt, "last_used_at": l.LastUsedAt, "status": requestLinkStatus(l, s.now()), "uploads": ups, "events": ev}
}

func (s *Server) handleListRequestLinks(w http.ResponseWriter, r *http.Request, p params, a *authCtx) *apiError {
	b, e := s.scopedBundle(a, p["id"])
	if e != nil {
		return e
	}
	all, _ := s.repo.ListRequestLinks(a.Org.ID)
	names := s.memberNames(a.Org.ID)
	out := []map[string]any{}
	for _, l := range all {
		if l.BundleID == b.ID {
			out = append(out, s.requestLinkView(l, names))
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"links": out, "note": "A link lets the contact answer only the requests it names, until it expires or you revoke it. Nothing is emailed by creating it."})
	return nil
}

func (s *Server) handleCreateRequestLink(w http.ResponseWriter, r *http.Request, p params, a *authCtx) *apiError {
	b, e := s.scopedBundle(a, p["id"])
	if e != nil {
		return e
	}
	var body struct {
		RequestIDs   []string `json:"request_ids"`
		ContactName  string   `json:"contact_name"`
		ContactEmail string   `json:"contact_email"`
		Days         int      `json:"days"`
	}
	if e := decodeJSON(r, &body); e != nil {
		return e
	}
	em := strings.TrimSpace(body.ContactEmail)
	if em != "" && (len(em) > 200 || !strings.Contains(em, "@") || strings.ContainsAny(em, " \r\n<>,;")) {
		return errf(http.StatusBadRequest, "invalid_request", "contact_email is not an email address")
	}
	if len(body.RequestIDs) == 0 {
		// every open request of the run
		all, _ := s.repo.ListInfoRequests(a.Org.ID)
		for _, rq := range all {
			if rq.BundleID == b.ID && (rq.Status == "open" || rq.Status == "answered") && infoVisible(a, rq) {
				body.RequestIDs = append(body.RequestIDs, rq.ID)
			}
		}
		if len(body.RequestIDs) == 0 {
			return errf(http.StatusConflict, "no_open_request", "this run has no open request to share; create a request first")
		}
	}
	l, tok, e := s.createRequestLink(a, b, body.RequestIDs, nil, body.ContactName, em, body.Days)
	if e != nil {
		return e
	}
	out := s.requestLinkView(l, s.memberNames(a.Org.ID))
	out["token"], out["path"] = tok, requestLinkPath+tok
	out["note"] = "Copy the link now: it is shown once. Nothing was emailed."
	writeJSON(w, http.StatusCreated, out)
	return nil
}

func (s *Server) handleRevokeRequestLink(w http.ResponseWriter, r *http.Request, p params, a *authCtx) *apiError {
	l, err := s.repo.RequestLink(a.Org.ID, p["id"])
	if err != nil {
		return repoErr(err)
	}
	if _, e := s.scopedBundle(a, l.BundleID); e != nil {
		return e
	}
	now := s.now()
	l, err = s.repo.UpdateRequestLink(a.Org.ID, l.ID, func(x *RequestLink) error {
		if x.RevokedAt != nil {
			return errAlreadyDecided
		}
		x.RevokedAt, x.RevokedBy = &now, a.User.ID
		x.Events = append(x.Events, LinkEvent{At: now, Action: "revoked", By: a.User.ID})
		return nil
	})
	switch err {
	case nil:
	case errAlreadyDecided:
		return errf(http.StatusConflict, "already_revoked", "this link is already revoked")
	default:
		return repoErr(err)
	}
	s.writeAudit(AuditEntry{Time: now, RequestID: newID("req_"), OrgID: a.Org.ID, ActorID: a.User.ID, ActorEmail: a.User.Email, ActorRole: a.Role.ID,
		ActorOrgID: a.User.OrgID, Method: "POST", Route: "/request-links/{id}/revoke", SubjectID: l.ID, Status: http.StatusOK, Action: "request_link.revoked"})
	writeJSON(w, http.StatusOK, s.requestLinkView(l, s.memberNames(a.Org.ID)))
	return nil
}

// ---------- the contact's side ----------

// publicLink resolves an active link from its token, rate-limited like the
// delivery links. Unknown, expired and revoked links are all 404.
func (s *Server) publicLink(w http.ResponseWriter, r *http.Request, token string) (RequestLink, *apiError) {
	now := s.now()
	lim := s.sharedLimiter()
	if !lim.allow(now, "ip|"+clientIP(r), sharedPerIPPerMinute) {
		w.Header().Set("Retry-After", "60")
		return RequestLink{}, errf(http.StatusTooManyRequests, "rate_limited", "too many requests; try again in a minute")
	}
	if len(token) < 20 || len(token) > 64 {
		return RequestLink{}, errNotFoundAPI
	}
	th := sha256Hex([]byte(token))
	if !lim.allow(now, "rql|"+th, sharedPerTokenPerMinute*3) {
		w.Header().Set("Retry-After", "60")
		return RequestLink{}, errf(http.StatusTooManyRequests, "rate_limited", "too many requests for this link; try again in a minute")
	}
	l, err := s.repo.RequestLinkByTokenHash(th)
	if err != nil {
		return RequestLink{}, errNotFoundAPI
	}
	if st := requestLinkStatus(l, now); st != "active" {
		s.linkAudit(l, r, "request_link.refused", "link is "+st, http.StatusNotFound)
		return RequestLink{}, errf(http.StatusNotFound, "link_"+st, "this link has %s; ask the sender for a new one", map[string]string{"revoked": "been withdrawn", "expired": "expired"}[st])
	}
	return l, nil
}

func (s *Server) linkAudit(l RequestLink, r *http.Request, action, detail string, status int) {
	s.writeAudit(AuditEntry{Time: s.now(), RequestID: newID("req_"), OrgID: l.OrgID, ActorID: "contact:" + l.ID,
		ActorEmail: alertsMaskEmail(l.ContactEmail), ActorRole: "client_contact", Method: r.Method, Route: "/public/request-links/{token}",
		SubjectID: l.ID, Status: status, Action: action, Detail: truncate(detail+" (ip "+ipHash(l.OrgID, clientIP(r))[:12]+")", 300)})
}

func (s *Server) linkEvent(l RequestLink, action, detail string, file *LinkFile) {
	now := s.now()
	_, _ = s.repo.UpdateRequestLink(l.OrgID, l.ID, func(x *RequestLink) error {
		x.LastUsedAt = &now
		x.Events = append(x.Events, LinkEvent{At: now, Action: action, By: "contact:" + l.ID, Detail: truncate(detail, 200)})
		if len(x.Events) > 200 {
			x.Events = x.Events[len(x.Events)-200:]
		}
		if file != nil {
			x.Uploads = append(x.Uploads, *file)
		}
		return nil
	})
}

func (s *Server) handlePublicRequestLink(w http.ResponseWriter, r *http.Request, p params, _ *authCtx) *apiError {
	l, e := s.publicLink(w, r, p["token"])
	if e != nil {
		return e
	}
	org, _ := s.repo.Org(l.OrgID)
	sender := s.memberNames(l.OrgID)[l.CreatedBy]
	var reqs []map[string]any
	locNames := map[string]string{}
	if locs, err := s.repo.ListLocations(l.OrgID); err == nil {
		for _, x := range locs {
			locNames[x.ID] = x.Name
		}
	}
	for _, id := range l.RequestIDs {
		rq, err := s.repo.InfoRequest(l.OrgID, id)
		if err != nil || rq.BundleID != l.BundleID {
			continue
		}
		open := rq.Status == "open" || rq.Status == "answered"
		items := []map[string]any{}
		if open {
			for i, it := range rq.Items {
				items = append(items, map[string]any{"index": i, "label": it.Label, "kind": it.Kind, "enum": it.Enum,
					"employee_code": it.EmployeeCode, "employee_name": it.EmployeeName, "period": it.Period,
					"location_name": locNames[it.LocationID], "value": it.Value})
			}
		}
		reqs = append(reqs, map[string]any{"id": rq.ID, "title": rq.Title, "message": rq.Message, "due_date": rq.DueDate,
			"status": rq.Status, "open": open, "items": items})
	}
	if reqs == nil {
		reqs = []map[string]any{}
	}
	ups := []map[string]any{}
	for _, u := range l.Uploads {
		ups = append(ups, map[string]any{"filename": u.Filename, "rows": u.Rows, "at": u.At})
	}
	s.linkEvent(l, "opened", "", nil)
	s.linkAudit(l, r, "request_link.opened", itoa(len(reqs))+" request(s)", http.StatusOK)
	writeJSON(w, http.StatusOK, map[string]any{"from_org": org.Name, "from": sender, "contact_name": l.ContactName,
		"expires_at": l.ExpiresAt, "requests": reqs, "uploads": ups,
		"note": "Answer what you can and press Send. You can also upload a filled input template or your own file; " + nonEmpty(org.Name, "the team") + " checks it before it is used."})
	return nil
}

func (s *Server) handlePublicAnswer(w http.ResponseWriter, r *http.Request, p params, _ *authCtx) *apiError {
	l, e := s.publicLink(w, r, p["token"])
	if e != nil {
		return e
	}
	if !contains(l.RequestIDs, p["rid"]) {
		s.linkAudit(l, r, "request_link.refused", "request outside the link", http.StatusNotFound)
		return errNotFoundAPI
	}
	rq, err := s.repo.InfoRequest(l.OrgID, p["rid"])
	if err != nil || rq.BundleID != l.BundleID {
		return errNotFoundAPI
	}
	var req struct {
		Answers []infoAnswer `json:"answers"`
		Submit  bool         `json:"submit"`
	}
	if e := decodeJSON(r, &req); e != nil {
		return e
	}
	rq, e = s.answerInfoRequest(l.OrgID, rq, req.Answers, req.Submit, "contact:"+l.ID, l.ContactName+" (by link)")
	if e != nil {
		return e
	}
	n := 0
	for _, it := range rq.Items {
		if it.Value != "" {
			n++
		}
	}
	act := "saved"
	if req.Submit {
		act = "answered"
		users := map[string]bool{rq.CreatedBy: true, l.CreatedBy: true}
		for uid := range users {
			if uid != "" {
				s.alertsNotify(l.OrgID, "Answered by "+l.ContactName, truncate(rq.Title, 120)+": "+itoa(n)+" of "+itoa(len(rq.Items))+" values. Review and accept them.",
					"/records/workspace/runs/"+rq.BundleID+"/requests", uid)
			}
		}
	}
	s.linkEvent(l, act, rq.ID+": "+itoa(n)+" of "+itoa(len(rq.Items))+" values", nil)
	s.linkAudit(l, r, "request_link."+act, rq.ID+": "+itoa(n)+" of "+itoa(len(rq.Items))+" values", http.StatusOK)
	writeJSON(w, http.StatusOK, map[string]any{"request_id": rq.ID, "status": rq.Status, "answered_count": n, "item_count": len(rq.Items),
		"note": "Thank you. Your answers were saved; the team reviews them before they are used."})
	return nil
}

func (s *Server) handlePublicUpload(w http.ResponseWriter, r *http.Request, p params, _ *authCtx) *apiError {
	l, e := s.publicLink(w, r, p["token"])
	if e != nil {
		return e
	}
	if len(l.Uploads) >= 20 {
		return errf(http.StatusConflict, "too_many_uploads", "this link already has 20 files; ask the sender for a new link")
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxUploadBytes+64<<10)
	if err := r.ParseMultipartForm(maxUploadBytes); err != nil {
		return errf(http.StatusBadRequest, "invalid_upload", "expected multipart/form-data with a 'file' field of at most %d bytes", maxUploadBytes)
	}
	if r.MultipartForm != nil {
		defer r.MultipartForm.RemoveAll()
	}
	f, fh, err := r.FormFile("file")
	if err != nil {
		return errf(http.StatusBadRequest, "invalid_upload", "missing 'file' field")
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, maxUploadBytes+1))
	if err != nil || len(data) > maxUploadBytes {
		return errf(http.StatusRequestEntityTooLarge, "too_large", "file exceeds %d bytes", maxUploadBytes)
	}
	if len(data) == 0 {
		return errf(http.StatusBadRequest, "invalid_upload", "file is empty")
	}
	parsed, e := parseMappingFile(data, fh.Filename, "")
	if e != nil {
		s.linkAudit(l, r, "request_link.upload_refused", e.Code, e.Status)
		return e
	}
	name, _ := cleanText(filepath.Base(fh.Filename), 160)
	now := s.now()
	ms := parsed
	ms.ID, ms.OrgID, ms.Filename, ms.CreatedBy, ms.CreatedAt, ms.ExpiresAt = newID("map_"), l.OrgID, name, "contact:"+l.ID, now, now.Add(mappingTTL)
	ms.BatchID, ms.SiteTags = newID("bat_"), []string{"from " + truncate(l.ContactName, 60)}
	if err := s.repo.PutMappingSession(ms); err != nil {
		return repoErr(err)
	}
	lf := LinkFile{MappingSessionID: ms.ID, BatchID: ms.BatchID, Filename: name, SHA256: ms.SHA256, Rows: len(ms.Cells), At: now}
	s.linkEvent(l, "uploaded", name+" ("+itoa(len(ms.Cells))+" rows)", &lf)
	s.linkAudit(l, r, "request_link.uploaded", ms.ID+", "+itoa(len(ms.Cells))+" rows, sha256 "+ms.SHA256[:12], http.StatusCreated)
	s.alertsNotify(l.OrgID, "File from "+l.ContactName, name+" ("+itoa(len(ms.Cells))+" rows) is waiting in the upload intake. Check the mapping and convert it.",
		"/records/workspace/runs/"+l.BundleID+"/requests", l.CreatedBy)
	writeJSON(w, http.StatusCreated, map[string]any{"filename": name, "rows": len(ms.Cells), "at": now,
		"note": "Received. The team checks the file before it is used."})
	return nil
}
