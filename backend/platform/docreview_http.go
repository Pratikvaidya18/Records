// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

// Document Review API.
//
// Service API for calling modules: /svc/docreview/v1 on the service
// framework (svc/docreview, docs/project/SERVICES.md). The framework
// authenticates the service account, binds the tenant (the Records
// organisation, X-Tenant-ID), verifies the plan entitlement, limits the
// rate, replays idempotent calls, runs review passes as jobs with signed
// callbacks and audits every call; Records carries out the operations here
// (DocReview):
//
//	open | upload | invite | review | status | remarks | trail | deliveries | sample
//
// MySpace API (session; the review card; participants see only their own
// submissions): /docreview/submissions[/{id}[/documents|/review|/items/{key}/…]]
// and the auditor's decision.
//
// Every lookup is inside the caller's tenant: another tenant's submission
// is never found.

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"sort"
	"strings"
	"unicode/utf8"

	"interim-registers/docreview"
	"interim-registers/returnsout"
	"interim-registers/svc"
	drsvc "interim-registers/svc/docreview"
	"interim-registers/workforce"
)

const (
	drGuestRole = "docreview_guest"
	drMaxItems  = 60
	drMaxRoster = 5000
	drMaxDocs   = 200
)

func (s *Server) registerDocReviewRoutes() {
	rt := s.router
	ses := func(method, path, c string, h func(http.ResponseWriter, *http.Request, params, *drPrincipal) *apiError) {
		rt.addCap(method, "/docreview"+path, c, func(w http.ResponseWriter, r *http.Request, p params, a *authCtx) *apiError {
			return h(w, r, p, &drPrincipal{OrgID: a.Org.ID, ActorID: a.User.ID, ActorName: a.User.Name, User: a})
		})
	}
	ses("GET", "/submissions", "docreview.respond", s.drHandleList)
	ses("GET", "/submissions/{id}", "docreview.respond", s.drHandleGet)
	ses("GET", "/submissions/{id}/trail", "docreview.respond", s.drHandleTrail)
	ses("POST", "/submissions/{id}/documents", "docreview.respond", s.drHandleUpload)
	ses("POST", "/submissions/{id}/review", "docreview.respond", s.drHandleReview)
	ses("GET", "/jobs/{id}", "docreview.respond", s.drHandleJob)
	ses("GET", "/submissions/{id}/items/{key}/sample.xlsx", "docreview.respond", s.drHandleSample("xlsx"))
	ses("GET", "/submissions/{id}/items/{key}/sample.pdf", "docreview.respond", s.drHandleSample("pdf"))
	ses("GET", "/submissions/{id}/documents/{doc}/download", "docreview.respond", s.drHandleDownload)
	ses("POST", "/submissions/{id}/items/{key}/decision", "docreview.audit", s.drHandleDecision)
	rt.addCap("GET", "/docreview/templates", "docreview.open", s.drHandleTemplates) // opening a review by hand (docreview_open.go)
	rt.addCap("POST", "/docreview/submissions", "docreview.open", s.drHandleOpen)
	s.registerCCDocReview() // contractor compliance uses the service through the client (docreview_cc.go)
}

// drPrincipal is the caller: a service account (through the framework) or
// a signed-in user.
type drPrincipal struct {
	OrgID     string
	ActorID   string
	ActorName string
	Service   *drsvc.Caller
	User      *authCtx
}

func (p *drPrincipal) via() string {
	if p.Service != nil {
		return "api"
	}
	return "myspace"
}

func (p *drPrincipal) actor() string {
	if p.Service != nil {
		return "service:" + p.Service.Module + " (" + p.Service.AccountID + ")"
	}
	return p.ActorName + " (" + p.ActorID + ")"
}

// ---------- the service backend ----------

// DocReviewBackend is the backend of the docreview service (svc/docreview).
func (s *Server) DocReviewBackend() drsvc.Backend { return s }

func drSvcErr(e *apiError) *svc.Error {
	if e == nil {
		return nil
	}
	return svc.Errorf(e.Status, e.Code, "%s", e.Msg)
}

func drDecode(in json.RawMessage, v any) *svc.Error {
	dec := json.NewDecoder(strings.NewReader(string(in)))
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		return svc.Errorf(http.StatusBadRequest, "invalid_input", "invalid input: %v", err)
	}
	return nil
}

type drRef struct {
	SubmissionID string `json:"submission_id"`
}

// DocReview carries out one operation for a calling module.
func (s *Server) DocReview(ctx context.Context, c drsvc.Caller, op string, in json.RawMessage) (any, *svc.Error) {
	if !validID(c.Tenant) {
		return nil, svc.Errorf(http.StatusNotFound, "tenant_unknown", "tenant %s is not a Records organisation", c.Tenant)
	}
	if _, err := s.repo.Org(c.Tenant); err != nil {
		return nil, svc.Errorf(http.StatusNotFound, "tenant_unknown", "tenant %s is not a Records organisation", c.Tenant)
	}
	p := &drPrincipal{OrgID: c.Tenant, ActorID: c.AccountID, ActorName: c.Module, Service: &c}
	ref := func() (string, *svc.Error) {
		var r drRef
		if e := drDecode(in, &r); e != nil {
			return "", e
		}
		return r.SubmissionID, nil
	}
	switch op {
	case "open":
		var req drCreateReq
		if e := drDecode(in, &req); e != nil {
			return nil, e
		}
		out, e := s.drCreate(p, req)
		return out, drSvcErr(e)
	case "upload":
		var req struct {
			SubmissionID  string            `json:"submission_id"`
			FileName      string            `json:"file_name"`
			ContentBase64 string            `json:"content_base64"`
			Label         string            `json:"label"`
			Fields        map[string]string `json:"fields"`
		}
		if e := drDecode(in, &req); e != nil {
			return nil, e
		}
		data, err := base64.StdEncoding.DecodeString(req.ContentBase64)
		if err != nil {
			return nil, svc.Errorf(http.StatusBadRequest, "invalid_input", "content_base64 is not base64")
		}
		sub, e := s.drSubFor(p, req.SubmissionID)
		if e != nil {
			return nil, drSvcErr(e)
		}
		d, e := s.drAddDocument(p, sub, req.FileName, data, req.Label, req.Fields)
		return d, drSvcErr(e)
	case "invite":
		var req struct {
			SubmissionID string `json:"submission_id"`
			drParticipantInput
		}
		if e := drDecode(in, &req); e != nil {
			return nil, e
		}
		out, e := s.drInvite(p, req.SubmissionID, req.drParticipantInput)
		return out, drSvcErr(e)
	case "review":
		id, se := ref()
		if se != nil {
			return nil, se
		}
		out, e := s.drReviewNow(p, id)
		return out, drSvcErr(e)
	case "status":
		id, se := ref()
		if se != nil {
			return nil, se
		}
		sub, e := s.drSubFor(p, id)
		if e != nil {
			return nil, drSvcErr(e)
		}
		return s.drView(sub, p), nil
	case "remarks", "trail", "deliveries":
		id, se := ref()
		if se != nil {
			return nil, se
		}
		sub, e := s.drSubFor(p, id)
		if e != nil {
			return nil, drSvcErr(e)
		}
		switch op {
		case "remarks":
			return drRemarksView(sub), nil
		case "trail":
			return drTrailView(sub), nil
		}
		return s.drDeliveriesView(sub), nil
	case "sample":
		var req struct {
			SubmissionID string `json:"submission_id"`
			Key          string `json:"key"`
			Format       string `json:"format"`
		}
		if e := drDecode(in, &req); e != nil {
			return nil, e
		}
		name, ctype, data, e := s.drSample(ctx, p, req.SubmissionID, req.Key, firstNonEmptyStr(req.Format, "xlsx"))
		if e != nil {
			return nil, drSvcErr(e)
		}
		return map[string]any{"file_name": name, "content_type": ctype, "content_base64": base64.StdEncoding.EncodeToString(data)}, nil
	}
	return nil, svc.Errorf(http.StatusNotFound, "not_found", "no operation %s", op)
}

// drSubFor finds a submission the caller may see: a calling module sees its
// tenant's submissions, a user with docreview.read the organisation's,
// anyone else only those they take part in.
func (s *Server) drSubFor(p *drPrincipal, id string) (DRSubmission, *apiError) {
	st, err := s.drStore()
	if err != nil {
		return DRSubmission{}, repoErr(err)
	}
	var sub DRSubmission
	st.read(func(x *drState) { sub = x.Submissions[id] })
	if sub.ID == "" || sub.OrgID != p.OrgID || !s.drVisible(p, sub) {
		return DRSubmission{}, errNotFoundAPI
	}
	return sub, nil
}

func (s *Server) drVisible(p *drPrincipal, sub DRSubmission) bool {
	if sub.OrgID != p.OrgID {
		return false
	}
	if p.Service != nil || p.User.can("docreview.read") {
		return true
	}
	return sub.AuditorID == p.ActorID || drIsParticipant(sub, p.ActorID)
}

// ---------- open ----------

type drParticipantInput struct {
	UserID          string `json:"user_id,omitempty"`
	Email           string `json:"email,omitempty"`
	Name            string `json:"name,omitempty"`
	InitialPassword string `json:"initial_password,omitempty"`
}

type drCreateReq struct {
	ExternalRef   string               `json:"external_ref,omitempty"`
	Title         string               `json:"title"`
	Period        string               `json:"period,omitempty"`
	State         string               `json:"state,omitempty"`
	Checklist     []drItemInput        `json:"checklist"`
	Roster        []docreview.Employee `json:"roster,omitempty"`
	Participants  []drParticipantInput `json:"participants,omitempty"`
	AuditorUserID string               `json:"auditor_user_id,omitempty"`
	CallbackURL   string               `json:"callback_url,omitempty"`
}

func (s *Server) drCreate(p *drPrincipal, in drCreateReq) (map[string]any, *apiError) {
	bad := func(f string, a ...any) *apiError { return errf(http.StatusBadRequest, "invalid_input", f, a...) }
	title, ok := cleanText(in.Title, 200)
	if !ok || title == "" {
		return nil, bad("title is required (plain text, at most 200 characters)")
	}
	ref, ok := cleanText(in.ExternalRef, 120)
	if !ok {
		return nil, bad("external_ref must be plain text, at most 120 characters")
	}
	if in.Period != "" && !validPeriod(in.Period) {
		return nil, bad("period must be YYYY-MM")
	}
	stName, _ := cleanText(in.State, 60)
	if len(in.Checklist) == 0 || len(in.Checklist) > drMaxItems {
		return nil, bad("checklist needs 1 to %d items", drMaxItems)
	}
	if len(in.Roster) > drMaxRoster {
		return nil, bad("roster may list at most %d employees", drMaxRoster)
	}
	if err := drCheckCallback(in.CallbackURL); err != nil {
		return nil, bad("%s", err.Error())
	}
	tier := workforce.TierFree
	sub := DRSubmission{ID: newID("drs_"), OrgID: p.OrgID, Module: "records", ExternalRef: ref, Title: title, Period: in.Period, State: stName,
		States: map[string]docreview.ItemState{}, Rounds: []DRRound{}, Participants: []DRParticipant{}, Trail: []DRTrailEntry{},
		CreatedBy: p.actor(), CreatedAt: s.now(), UpdatedAt: s.now()}
	if c := p.Service; c != nil {
		sub.AccountID, sub.Module = c.AccountID, c.Module
		if validTier(c.Tier) {
			tier = c.Tier // verified by the framework from the signed entitlement
		}
		if in.CallbackURL != "" {
			if c.WebhookSecret == "" {
				return nil, bad("callback_url needs a webhook secret on the service account to sign the events")
			}
			sub.CallbackURL, sub.CallbackSecret = in.CallbackURL, c.WebhookSecret
		}
	} else {
		if in.CallbackURL != "" {
			return nil, bad("callback_url is for calling modules")
		}
		if have, _, err := s.effectiveTier(p.OrgID); err == nil && validTier(have) {
			tier = have // opened by hand: the organisation's own plan
		}
	}
	sub.Tier = tier
	seen := map[string]bool{}
	for _, x := range in.Checklist {
		it, err := s.drItem(x)
		if err != nil {
			return nil, errf(http.StatusUnprocessableEntity, "invalid_checklist", "%s", err.Error())
		}
		if seen[it.Key] {
			return nil, errf(http.StatusUnprocessableEntity, "invalid_checklist", "item key %s is used twice", it.Key)
		}
		seen[it.Key] = true
		sub.Items = append(sub.Items, it)
	}
	for _, e := range in.Roster {
		c, ok1 := cleanText(e.Code, 40)
		n, ok2 := cleanText(e.Name, 120)
		if !ok1 || !ok2 || (c == "" && n == "") {
			return nil, bad("each roster entry needs a code or a name (plain text)")
		}
		e.Code, e.Name = c, n
		sub.Roster = append(sub.Roster, e)
	}
	if in.AuditorUserID != "" {
		u, ok := s.hMember(p.OrgID, in.AuditorUserID)
		if !ok {
			return nil, errf(http.StatusUnprocessableEntity, "unknown_auditor", "auditor_user_id must be a member of this organisation")
		}
		sub.AuditorID = u.ID
	}
	invited := []map[string]any{}
	for _, x := range in.Participants {
		part, created, e := s.drParticipant(p.OrgID, x)
		if e != nil {
			return nil, e
		}
		if !drIsParticipant(sub, part.UserID) {
			sub.Participants = append(sub.Participants, part)
		}
		invited = append(invited, map[string]any{"user_id": part.UserID, "created": created, "guest": part.Guest})
	}
	pol := s.drPolicyFor(p.OrgID)
	sub.Status = docreview.Summarize(sub.Items, sub.States, nil, nil, 0, pol.Limits)
	sub.trail(s.now(), p.actor(), "submission_opened", "", fmt.Sprintf("%s: %d checklist item(s), tier %s, %d participant(s)", title, len(sub.Items), sub.Tier, len(sub.Participants)))
	st, err := s.drStore()
	if err != nil {
		return nil, repoErr(err)
	}
	if err := st.mutate(func(x *drState) error { x.Submissions[sub.ID] = sub; return nil }); err != nil {
		return nil, repoErr(err)
	}
	s.auditSystem(p.OrgID, "docreview.submission.open", sub.ID, sub.Module+" "+ref)
	s.drNotifyOpened(sub)
	out := s.drView(sub, p)
	out["participants_invited"] = invited
	return out, nil
}

func drIsParticipant(sub DRSubmission, userID string) bool {
	for _, x := range sub.Participants {
		if x.UserID == userID {
			return true
		}
	}
	return false
}

// drParticipant resolves an existing member or invites an external user
// (role docreview_guest) who sees only the submissions they are invited to.
func (s *Server) drParticipant(orgID string, x drParticipantInput) (DRParticipant, bool, *apiError) {
	if x.UserID != "" {
		u, ok := s.hMember(orgID, x.UserID)
		if !ok {
			return DRParticipant{}, false, errf(http.StatusUnprocessableEntity, "unknown_participant", "participant %s is not a member of this organisation", x.UserID)
		}
		return DRParticipant{UserID: u.ID, Name: u.Name, Guest: u.Role == drGuestRole}, false, nil
	}
	email, ok := normaliseEmail(x.Email)
	if !ok {
		return DRParticipant{}, false, errf(http.StatusBadRequest, "invalid_email", "a participant needs user_id or a valid email")
	}
	u, err := s.repo.UserByEmail(email)
	switch {
	case err == nil && u.OrgID != orgID:
		return DRParticipant{}, false, errf(http.StatusConflict, "email_taken", "this email belongs to another account; invite a different address")
	case err == nil:
		return DRParticipant{UserID: u.ID, Name: u.Name, Guest: u.Role == drGuestRole}, false, nil
	case !errors.Is(err, ErrNotFound):
		return DRParticipant{}, false, repoErr(err)
	}
	name, ok := cleanText(x.Name, 120)
	if !ok || name == "" {
		return DRParticipant{}, false, errf(http.StatusBadRequest, "invalid_name", "an invited participant needs a name (max 120 characters)")
	}
	if utf8.RuneCountInString(x.InitialPassword) < minPasswordLen || len(x.InitialPassword) > maxPasswordLen {
		return DRParticipant{}, false, errf(http.StatusBadRequest, "weak_password", "initial_password must be %d to %d characters (Records sends no email; the calling module hands it over)", minPasswordLen, maxPasswordLen)
	}
	ph, err := hashPassword(x.InitialPassword)
	if err != nil {
		return DRParticipant{}, false, errf(http.StatusInternalServerError, "internal", "could not hash password")
	}
	u = User{ID: newID("usr_"), OrgID: orgID, Name: name, Email: email, PasswordHash: ph, CreatedAt: s.now(), Role: drGuestRole}
	if err := s.repo.PutUser(u); err != nil {
		return DRParticipant{}, false, repoErr(err)
	}
	return DRParticipant{UserID: u.ID, Name: u.Name, Guest: true}, true, nil
}

func (s *Server) drNotifyOpened(sub DRSubmission) {
	for _, x := range sub.Participants {
		_ = s.repo.AppendChat(ChatMessage{ID: newID("msg_"), OrgID: sub.OrgID, UserID: x.UserID, Role: "assistant",
			Text: truncate(fmt.Sprintf("%s asks you for %d document(s): %s. Upload them on the card and send them for review.", sub.Title, len(sub.Items), drItemNames(sub.Items, 6)), chatMaxText),
			Card: drCard(sub), CreatedAt: s.now()}, chatKeep)
	}
}

func drItemNames(items []docreview.Item, n int) string {
	var out []string
	for i, it := range items {
		if i == n {
			out = append(out, fmt.Sprintf("and %d more", len(items)-n))
			break
		}
		out = append(out, it.Label)
	}
	return strings.Join(out, "; ")
}

func (s *Server) drInvite(p *drPrincipal, id string, in drParticipantInput) (map[string]any, *apiError) {
	sub, e := s.drSubFor(p, id)
	if e != nil {
		return nil, e
	}
	part, created, e := s.drParticipant(p.OrgID, in)
	if e != nil {
		return nil, e
	}
	st, _ := s.drStore()
	err := st.mutate(func(x *drState) error {
		cur := x.Submissions[sub.ID]
		if !drIsParticipant(cur, part.UserID) {
			cur.Participants = append(cur.Participants, part)
			cur.trail(s.now(), p.actor(), "participant_added", "", part.Name+" ("+part.UserID+")")
		}
		x.Submissions[sub.ID] = cur
		sub = cur
		return nil
	})
	if err != nil {
		return nil, repoErr(err)
	}
	s.drNotifyOpened(DRSubmission{ID: sub.ID, OrgID: sub.OrgID, Title: sub.Title, Module: sub.Module, Items: sub.Items, Participants: []DRParticipant{part}})
	return map[string]any{"user_id": part.UserID, "name": part.Name, "guest": part.Guest, "created": created, "role": drGuestRole}, nil
}

// ---------- views ----------

func (s *Server) drSampleURL(sub DRSubmission, it docreview.Item) string {
	if it.Kind == docreview.KindProof {
		return ""
	}
	return "/api/v2/docreview/submissions/" + sub.ID + "/items/" + it.Key + "/sample.xlsx"
}

// drView is the submission as the API returns it.
func (s *Server) drView(sub DRSubmission, p *drPrincipal) map[string]any {
	st, _ := s.drStore()
	var docs []DRDocument
	if st != nil {
		st.read(func(x *drState) { docs = drCurrentDocs(x, sub.OrgID, sub.ID) })
	}
	items := []map[string]any{}
	samples := map[string]string{}
	for _, it := range sub.Items {
		u := s.drSampleURL(sub, it)
		samples[it.Key] = u
		m := map[string]any{"key": it.Key, "label": it.Label, "doc_type": it.DocType, "kind": it.Kind, "required": it.Required, "sample_url": u, "required_fields": it.RequiredFields}
		if it.Format != nil {
			cols := []string{}
			for _, c := range it.Format.Columns {
				if c.Required {
					cols = append(cols, c.Label)
				}
			}
			m["format"] = map[string]any{"id": it.Format.ID, "form_code": it.Format.FormCode, "title": it.Format.Title, "name": docreview.FormatName(it.Format), "required_columns": cols}
		}
		items = append(items, m)
	}
	status := sub.Status
	rej := []map[string]any{}
	for _, r := range append(append([]docreview.Ref{}, status.Rejected...), status.WithAuditor...) {
		rej = append(rej, map[string]any{"key": r.Key, "label": r.Label, "document_id": r.DocumentID, "file_name": r.FileName, "reasons": r.Reasons, "sample_url": samples[r.Key]})
	}
	dv := []map[string]any{}
	for _, d := range docs {
		dv = append(dv, map[string]any{"id": d.ID, "label": d.Label, "file_name": d.FileName, "file_kind": d.FileKind, "size": d.Size, "sha256": d.SHA256, "version": d.Version,
			"uploaded_by": d.UploadedBy, "uploaded_via": d.UploadedVia, "uploaded_at": d.UploadedAt, "fields": d.Fields})
	}
	out := map[string]any{"id": sub.ID, "module": sub.Module, "external_ref": sub.ExternalRef, "title": sub.Title, "period": sub.Period, "state": sub.State,
		"tier": sub.Tier, "busy": sub.Busy, "created_at": sub.CreatedAt, "updated_at": sub.UpdatedAt, "checklist": items, "documents": dv,
		"participants": sub.Participants, "status": status, "rejected": rej, "remarks": docreview.Remarks(status),
		"summary": map[string]any{"submitted": status.Submitted, "required": status.Required, "format_ok": status.FormatOK, "content_complete": status.ContentComplete,
			"reconciliation": status.Reconciliation, "figures": status.Figures, "validation": status.Validation, "compliance": status.Compliance,
			"round": status.Round, "max_rounds": status.MaxRounds}}
	if n := len(sub.Rounds); n > 0 {
		last := sub.Rounds[n-1]
		out["last_round"] = map[string]any{"n": last.N, "at": last.At, "assignments": last.Assignments, "documents": last.Docs}
	}
	if p.User != nil {
		out["can_respond"] = drIsParticipant(sub, p.ActorID) || p.User.can("docreview.read")
		out["can_decide"] = p.User.can("docreview.audit")
	}
	return out
}

func drRemarksView(sub DRSubmission) map[string]any {
	lines := docreview.Remarks(sub.Status)
	return map[string]any{"remarks": lines, "text": strings.Join(lines, "\n"), "compliance": sub.Status.Compliance}
}

func drTrailView(sub DRSubmission) map[string]any {
	return map[string]any{"trail": sub.Trail, "intact": drVerifyTrail(sub) == 0, "broken_at": drVerifyTrail(sub)}
}

func (s *Server) drDeliveriesView(sub DRSubmission) map[string]any {
	st, _ := s.drStore()
	out := []DRDelivery{}
	st.read(func(x *drState) {
		for _, d := range x.Deliveries {
			if d.OrgID == sub.OrgID && d.SubmissionID == sub.ID {
				out = append(out, d)
			}
		}
	})
	sort.Slice(out, func(i, j int) bool { return out[i].CreatedAt.Before(out[j].CreatedAt) })
	return map[string]any{"deliveries": out}
}

func (s *Server) drHandleGet(w http.ResponseWriter, _ *http.Request, pp params, p *drPrincipal) *apiError {
	sub, e := s.drSubFor(p, pp["id"])
	if e != nil {
		return e
	}
	writeJSON(w, http.StatusOK, s.drView(sub, p))
	return nil
}

func (s *Server) drHandleList(w http.ResponseWriter, _ *http.Request, _ params, p *drPrincipal) *apiError {
	st, err := s.drStore()
	if err != nil {
		return repoErr(err)
	}
	var subs []DRSubmission
	st.read(func(x *drState) {
		for _, sub := range x.Submissions {
			if sub.OrgID == p.OrgID && s.drVisible(p, sub) {
				subs = append(subs, sub)
			}
		}
	})
	sort.Slice(subs, func(i, j int) bool { return subs[i].UpdatedAt.After(subs[j].UpdatedAt) })
	items := []map[string]any{}
	for i, sub := range subs {
		if i == 200 {
			break
		}
		st := sub.Status
		items = append(items, map[string]any{"id": sub.ID, "title": sub.Title, "module": sub.Module, "external_ref": sub.ExternalRef, "period": sub.Period,
			"state": st.State, "compliance": st.Compliance, "round": st.Round, "max_rounds": st.MaxRounds, "submitted": st.Submitted, "required": st.Required,
			"format_ok": st.FormatOK, "content_complete": st.ContentComplete, "updated_at": sub.UpdatedAt, "busy": sub.Busy})
	}
	writeJSON(w, http.StatusOK, map[string]any{"submissions": items, "total": len(subs)})
	return nil
}

// drFindByRef is a calling module's own submission for an external
// reference (contractor compliance reuses the month's review).
func (s *Server) drFindByRef(orgID, module, ref string) string {
	st, err := s.drStore()
	if err != nil {
		return ""
	}
	id := ""
	st.read(func(x *drState) {
		for _, sub := range x.Submissions {
			if sub.OrgID == orgID && sub.Module == module && sub.ExternalRef == ref && (id == "" || sub.CreatedAt.After(x.Submissions[id].CreatedAt)) {
				id = sub.ID
			}
		}
	})
	return id
}

func (s *Server) drHandleTrail(w http.ResponseWriter, _ *http.Request, pp params, p *drPrincipal) *apiError {
	sub, e := s.drSubFor(p, pp["id"])
	if e != nil {
		return e
	}
	writeJSON(w, http.StatusOK, drTrailView(sub))
	return nil
}

// ---------- upload and review ----------

var drFieldNames = []string{"reference", "amount", "paid_on", "valid_from", "valid_to", "headcount", "licence_no"}

func (s *Server) drHandleUpload(w http.ResponseWriter, r *http.Request, pp params, p *drPrincipal) *apiError {
	sub, e := s.drSubFor(p, pp["id"])
	if e != nil {
		return e
	}
	r.Body = http.MaxBytesReader(w, r.Body, hEvidenceMaxBytes+64<<10)
	if err := r.ParseMultipartForm(1 << 20); err != nil {
		var mbe *http.MaxBytesError
		if errors.As(err, &mbe) {
			return errf(http.StatusRequestEntityTooLarge, "too_large", "the file is larger than %d MB", hEvidenceMaxBytes>>20)
		}
		return errf(http.StatusBadRequest, "invalid_upload", "send the file as multipart/form-data")
	}
	defer r.MultipartForm.RemoveAll()
	f, hdr, err := r.FormFile("file")
	if err != nil {
		return errf(http.StatusBadRequest, "file_required", "a file is required")
	}
	data, err := io.ReadAll(io.LimitReader(f, hEvidenceMaxBytes+1))
	f.Close()
	if err != nil {
		return errf(http.StatusBadRequest, "invalid_upload", "the file could not be read")
	}
	fields := map[string]string{}
	for _, k := range drFieldNames {
		if v := strings.TrimSpace(r.FormValue(k)); v != "" {
			fields[k] = v
		}
	}
	doc, e := s.drAddDocument(p, sub, hdr.Filename, data, strings.TrimSpace(r.FormValue("label")), fields)
	if e != nil {
		return e
	}
	writeJSON(w, http.StatusCreated, doc)
	return nil
}

// drAddDocument checks and stores one uploaded document.
func (s *Server) drAddDocument(p *drPrincipal, sub DRSubmission, name string, data []byte, label string, in map[string]string) (DRDocument, *apiError) {
	if e := drOpenForChanges(sub); e != nil {
		return DRDocument{}, e
	}
	if len(data) == 0 || len(data) > hEvidenceMaxBytes {
		return DRDocument{}, errf(http.StatusBadRequest, "invalid_upload", "the file is empty or larger than %d MB", hEvidenceMaxBytes>>20)
	}
	name = strings.TrimSpace(name)
	if name == "" || len(name) > 200 {
		return DRDocument{}, errf(http.StatusBadRequest, "invalid_upload", "file_name is required (at most 200 characters)")
	}
	kind, kerr := drFileKind(name, data)
	if kerr != nil {
		return DRDocument{}, errf(http.StatusUnprocessableEntity, "rejected_file", "%s", kerr.Error())
	}
	if label != "" {
		if _, ok := drItemByKey(sub, label); !ok {
			return DRDocument{}, errf(http.StatusBadRequest, "invalid_label", "label must be a checklist item key of this submission")
		}
	}
	fields := map[string]string{}
	for k, v := range in {
		if !contains(drFieldNames, k) {
			return DRDocument{}, errf(http.StatusBadRequest, "invalid_input", "unknown field %s (use %s)", k, strings.Join(drFieldNames, ", "))
		}
		t, ok := cleanText(v, 120)
		if !ok {
			return DRDocument{}, errf(http.StatusBadRequest, "invalid_input", "%s must be plain text (at most 120 characters)", k)
		}
		if t != "" {
			fields[k] = t
		}
	}
	doc := DRDocument{ID: newID("drd_"), OrgID: p.OrgID, SubmissionID: sub.ID, Label: label, FileName: sanitizeName(name), FileKind: kind, ContentType: drContentType(kind),
		Size: int64(len(data)), SHA256: sha256Hex(data), Version: 1, Fields: fields, UploadedBy: p.actor(), UploadedVia: p.via(), UploadedAt: s.now()}
	if err := s.hPutEvidenceBytes(p.OrgID, doc.ID, data); err != nil {
		return DRDocument{}, errf(http.StatusInternalServerError, "storage", "the file could not be stored")
	}
	st, _ := s.drStore()
	var ae *apiError
	err := st.mutate(func(x *drState) error {
		cur := x.Submissions[sub.ID]
		if ae = drOpenForChanges(cur); ae != nil {
			return errors.New(ae.Msg)
		}
		n := 0
		for id, o := range x.Documents {
			if o.SubmissionID != sub.ID || o.OrgID != p.OrgID {
				continue
			}
			if !o.Superseded {
				n++
			}
			if label != "" && o.Label == label {
				if o.Version >= doc.Version {
					doc.Version = o.Version + 1
				}
				if !o.Superseded {
					o.Superseded = true
					x.Documents[id] = o
					n--
				}
			}
		}
		if n >= drMaxDocs {
			ae = errf(http.StatusConflict, "too_many_documents", "a submission holds at most %d documents", drMaxDocs)
			return errors.New(ae.Msg)
		}
		x.Documents[doc.ID] = doc
		cur.UpdatedAt = s.now()
		cur.trail(s.now(), p.actor(), "document_uploaded", label, fmt.Sprintf("%s %s v%d (%s, sha256 %s…) via %s", doc.ID, doc.FileName, doc.Version, kind, doc.SHA256[:12], p.via()))
		x.Submissions[sub.ID] = cur
		return nil
	})
	if ae != nil {
		return DRDocument{}, ae
	}
	if err != nil {
		return DRDocument{}, repoErr(err)
	}
	return doc, nil
}

func drOpenForChanges(sub DRSubmission) *apiError {
	switch {
	case sub.Busy:
		return errf(http.StatusConflict, "review_running", "a review pass is running; wait for it to finish")
	case sub.Status.State == "completed":
		return errf(http.StatusConflict, "review_completed", "the review of this submission is complete")
	case sub.Round > 0 && sub.Status.State == "with_auditor":
		return errf(http.StatusConflict, "with_auditor", "nothing waits for resubmission; the remaining items are with the auditor")
	}
	return nil
}

func (s *Server) drHandleReview(w http.ResponseWriter, _ *http.Request, pp params, p *drPrincipal) *apiError {
	sub, e := s.drSubFor(p, pp["id"])
	if e != nil {
		return e
	}
	job, e := s.drStartReview(p, sub.ID)
	if e != nil {
		return e
	}
	writeJSON(w, http.StatusAccepted, job)
	return nil
}

// drClaim marks the submission busy for one pass.
func (s *Server) drClaim(p *drPrincipal, subID, jobID string) (int, *apiError) {
	st, err := s.drStore()
	if err != nil {
		return 0, repoErr(err)
	}
	round := 0
	var ae *apiError
	err = st.mutate(func(x *drState) error {
		cur := x.Submissions[subID]
		if ae = drOpenForChanges(cur); ae != nil {
			return errors.New(ae.Msg)
		}
		cur.Busy = true
		round = cur.Round + 1
		cur.trail(s.now(), p.actor(), "review_requested", "", fmt.Sprintf("round %d%s", round, map[bool]string{true: " (job " + jobID + ")", false: ""}[jobID != ""]))
		x.Submissions[subID] = cur
		return nil
	})
	if ae != nil {
		return 0, ae
	}
	if err != nil {
		return 0, repoErr(err)
	}
	return round, nil
}

func (s *Server) drRelease(subID string, rerr error) {
	if rerr == nil {
		return
	}
	st, _ := s.drStore()
	_ = st.mutate(func(x *drState) error {
		cur := x.Submissions[subID]
		cur.Busy = false
		cur.trail(s.now(), "docreview", "round_failed", "", rerr.Error())
		x.Submissions[subID] = cur
		return nil
	})
}

// drReviewNow runs one pass for a calling module (the framework runs it as
// a job when asked to) and returns the submission.
func (s *Server) drReviewNow(p *drPrincipal, subID string) (map[string]any, *apiError) {
	if _, e := s.drSubFor(p, subID); e != nil {
		return nil, e
	}
	if _, e := s.drClaim(p, subID, ""); e != nil {
		return nil, e
	}
	s.dr.wg.Add(1)
	defer s.dr.wg.Done()
	if s.dr.sem != nil {
		s.dr.sem <- struct{}{}
		defer func() { <-s.dr.sem }()
	}
	_, err := s.drRunRound(p.OrgID, subID, p.actor())
	s.drRelease(subID, err)
	if err != nil {
		return nil, errf(http.StatusInternalServerError, "review_failed", "the review pass failed; try again")
	}
	sub, e := s.drSubFor(p, subID)
	if e != nil {
		return nil, e
	}
	return s.drView(sub, p), nil
}

// drStartReview runs the pass in the background for MySpace (polled with
// GET /docreview/jobs/{id}).
func (s *Server) drStartReview(p *drPrincipal, subID string) (DRJob, *apiError) {
	st, err := s.drStore()
	if err != nil {
		return DRJob{}, repoErr(err)
	}
	job := DRJob{ID: newID("drj_"), OrgID: p.OrgID, SubmissionID: subID, Status: "queued", CreatedAt: s.now()}
	round, e := s.drClaim(p, subID, job.ID)
	if e != nil {
		return DRJob{}, e
	}
	job.Round = round
	if err := st.mutate(func(x *drState) error { x.Jobs[job.ID] = job; return nil }); err != nil {
		s.drRelease(subID, err)
		return DRJob{}, repoErr(err)
	}
	actor := p.actor()
	ok := s.drGo(func() {
		s.dr.sem <- struct{}{}
		defer func() { <-s.dr.sem }()
		_ = st.mutate(func(x *drState) error { j := x.Jobs[job.ID]; j.Status = "running"; x.Jobs[job.ID] = j; return nil })
		_, rerr := s.drRunRound(p.OrgID, subID, actor)
		s.drRelease(subID, rerr)
		now := s.now()
		_ = st.mutate(func(x *drState) error {
			j := x.Jobs[job.ID]
			j.Status, j.FinishedAt = "done", &now
			if rerr != nil {
				j.Status, j.Error = "failed", "the review pass failed; try again"
			}
			x.Jobs[job.ID] = j
			return nil
		})
	})
	if !ok {
		s.drRelease(subID, errors.New("the service is shutting down"))
		return DRJob{}, errf(http.StatusServiceUnavailable, "shutting_down", "the service is shutting down")
	}
	return job, nil
}

func (s *Server) drHandleJob(w http.ResponseWriter, _ *http.Request, pp params, p *drPrincipal) *apiError {
	st, err := s.drStore()
	if err != nil {
		return repoErr(err)
	}
	var j DRJob
	st.read(func(x *drState) { j = x.Jobs[pp["id"]] })
	if j.ID == "" || j.OrgID != p.OrgID {
		return errNotFoundAPI
	}
	if _, e := s.drSubFor(p, j.SubmissionID); e != nil {
		return e
	}
	writeJSON(w, http.StatusOK, j)
	return nil
}

func (s *Server) drHandleDownload(w http.ResponseWriter, _ *http.Request, pp params, p *drPrincipal) *apiError {
	sub, e := s.drSubFor(p, pp["id"])
	if e != nil {
		return e
	}
	st, _ := s.drStore()
	var d DRDocument
	st.read(func(x *drState) { d = x.Documents[pp["doc"]] })
	if d.ID == "" || d.OrgID != sub.OrgID || d.SubmissionID != sub.ID {
		return errNotFoundAPI
	}
	data, err := s.hEvidenceBytes(RecordEvidence{ID: d.ID, OrgID: d.OrgID, SHA256: d.SHA256})
	if err != nil {
		return errf(http.StatusInternalServerError, "integrity", "the stored file failed its integrity check")
	}
	w.Header().Set("Content-Type", d.ContentType)
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, strings.ReplaceAll(d.FileName, `"`, "")))
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(data)
	return nil
}

// ---------- prescribed format samples ----------

// drSampleSheet is the blank prescribed format, written from the library
// entry (or the statutory file layout).
func drSampleSheet(it docreview.Item) (string, []xlsxSheet, []byte) {
	switch it.Kind {
	case docreview.KindECR:
		txt := "# EPFO ECR 2.0: one member per line, 11 fields separated by #~# (no heading line in the file you upload).\n" +
			"# UAN#~#Member name#~#Gross wages#~#EPF wages#~#EPS wages#~#EDLI wages#~#EPF contribution remitted#~#EPS contribution remitted#~#EPF-EPS difference remitted#~#NCP days#~#Refund of advances\n" +
			"# Amounts in whole rupees. Delete these comment lines before uploading.\n"
		return "ecr-format.txt", nil, []byte(txt)
	case docreview.KindESIC:
		head := append([]string{}, returnsout.ESICHeaders...)
		rows := [][]string{head}
		for i := 0; i < 5; i++ {
			rows = append(rows, make([]string, len(head)))
		}
		return "esic-monthly-contribution-format.xlsx", []xlsxSheet{{Name: "ESIC MC", Rows: rows, Bold: 1}}, nil
	}
	f := it.Format
	rows := [][]string{}
	if f.FormCode != "" {
		rows = append(rows, []string{f.FormCode})
	}
	rows = append(rows, []string{f.Title})
	if ref := strings.Trim(strings.Join([]string{f.Act, f.RuleRef, f.State}, " · "), " ·"); ref != "" {
		rows = append(rows, []string{ref})
	}
	rows = append(rows, []string{"Prescribed format from the Records register and returns library (" + f.ID + "). Keep the form number and these column headings; fill one row per employee."}, []string{})
	bold := len(rows) + 1
	var head []string
	for _, c := range f.Columns {
		if c.Repeat == "days" {
			for d := 1; d <= 31; d++ {
				head = append(head, fmt.Sprint(d))
			}
			continue
		}
		head = append(head, c.Label)
	}
	rows = append(rows, head)
	for i := 0; i < 10; i++ {
		rows = append(rows, make([]string, len(head)))
	}
	name := strings.ToLower(strings.ReplaceAll(firstNonEmptyStr(f.FormCode, "format")+"-"+f.ID, " ", "-")) + ".xlsx"
	return name, []xlsxSheet{{Name: "Format", Rows: rows, Bold: bold}}, nil
}

// drSample is the blank prescribed format of an item: XLSX (or the ECR
// layout as text) written from the library, or PDF printed by the renderer.
func (s *Server) drSample(ctx context.Context, p *drPrincipal, subID, key, format string) (string, string, []byte, *apiError) {
	sub, e := s.drSubFor(p, subID)
	if e != nil {
		return "", "", nil, e
	}
	it, ok := drItemByKey(sub, key)
	if !ok {
		return "", "", nil, errNotFoundAPI
	}
	if it.Kind == docreview.KindProof {
		return "", "", nil, errf(http.StatusNotFound, "no_prescribed_format", "“%s” has no prescribed tabular format; upload the receipt or certificate itself", it.Label)
	}
	if format == "pdf" {
		if it.Format == nil {
			return "", "", nil, errf(http.StatusNotFound, "no_pdf", "this statutory file has no printed form; ask for xlsx")
		}
		entry, ok := s.lib.Get(it.Format.ID)
		if !ok {
			return "", "", nil, errNotFoundAPI
		}
		o, err := s.repo.Org(sub.OrgID)
		if err != nil {
			return "", "", nil, repoErr(err)
		}
		res, err := s.rend.Render(ctx, workforce.RenderRequest{Entry: entry, Org: o, Location: workforce.Location{ID: "drloc", OrgID: sub.OrgID, Name: "—", State: sub.State},
			Period: firstNonEmptyStr(sub.Period, s.now().Format("2006-01")), Watermark: true, Status: "Blank prescribed format · sample for re-upload", PreparedAt: s.now()})
		if err != nil || res == nil || len(res.PDF) == 0 {
			return "", "", nil, errf(http.StatusServiceUnavailable, "renderer_unavailable", "the PDF renderer is not available here; ask for xlsx")
		}
		return sanitizeName(entry.ID) + ".pdf", "application/pdf", res.PDF, nil
	}
	if format != "xlsx" {
		return "", "", nil, errf(http.StatusBadRequest, "invalid_input", "format must be xlsx or pdf")
	}
	name, sheets, raw := drSampleSheet(it)
	ctype := "text/plain; charset=utf-8"
	if sheets != nil {
		b, err := writeXLSX(sheets)
		if err != nil {
			return "", "", nil, errf(http.StatusInternalServerError, "internal", "could not write the format")
		}
		raw, ctype = b, hEvidenceKinds["xlsx"]
	}
	return sanitizeName(name), ctype, raw, nil
}

func (s *Server) drHandleSample(format string) func(http.ResponseWriter, *http.Request, params, *drPrincipal) *apiError {
	return func(w http.ResponseWriter, r *http.Request, pp params, p *drPrincipal) *apiError {
		name, ctype, data, e := s.drSample(r.Context(), p, pp["id"], pp["key"], format)
		if e != nil {
			return e
		}
		w.Header().Set("Content-Type", ctype)
		w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, name))
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(data)
		return nil
	}
}

// ---------- the auditor's decision ----------

func (s *Server) drHandleDecision(w http.ResponseWriter, r *http.Request, pp params, p *drPrincipal) *apiError {
	sub, e := s.drSubFor(p, pp["id"])
	if e != nil {
		return e
	}
	var in struct {
		Decision string `json:"decision"`
		Note     string `json:"note"`
	}
	if e := decodeJSON(r, &in); e != nil {
		return e
	}
	note, ok := cleanText(in.Note, 1000)
	if !ok || (in.Decision != "accept" && in.Decision != "reject") || (in.Decision == "reject" && len(note) < 5) {
		return errf(http.StatusBadRequest, "validation", "decision must be accept or reject; a rejection needs a note of at least 5 characters")
	}
	key := pp["key"]
	if sub.States[key].Status != docreview.StWithAuditor {
		return errf(http.StatusConflict, "not_with_auditor", "this item is not waiting for an auditor's decision")
	}
	if drIsParticipant(sub, p.ActorID) && !p.User.can("docreview.read") {
		return errf(http.StatusForbidden, "own_submission", "a submitter cannot decide on their own document")
	}
	st, _ := s.drStore()
	now := s.now()
	limits := s.drPolicyFor(sub.OrgID).Limits // outside the store's lock
	var taskID string
	err := st.mutate(func(x *drState) error {
		cur := x.Submissions[sub.ID]
		is := cur.States[key]
		if is.Status != docreview.StWithAuditor {
			return ErrConflict
		}
		is.Status, is.Decision, is.DecisionNote = docreview.StAuditorAccepted, in.Decision, note
		if in.Decision == "reject" {
			is.Status = docreview.StAuditorRejected
		}
		taskID = is.TaskID
		cur.States[key] = is
		var res *docreview.Result
		var val *docreview.Validation
		if n := len(cur.Rounds); n > 0 {
			last := cur.Rounds[n-1]
			res = &docreview.Result{Docs: last.Docs, Reconciliation: last.Reconciliation, Figures: last.Figures}
			val = last.Validation
		}
		cur.Status = docreview.Summarize(cur.Items, cur.States, res, val, cur.Round, limits)
		cur.UpdatedAt = now
		cur.trail(now, p.actor(), "auditor_"+in.Decision, key, note)
		cur.trail(now, "docreview", "outcome", "", cur.Status.State+" / "+cur.Status.Compliance)
		x.Submissions[sub.ID] = cur
		sub = cur
		return nil
	})
	if err != nil {
		return repoErr(err)
	}
	if taskID != "" {
		if t, err := s.repo.WorkTask(sub.OrgID, taskID); err == nil && t.Status != "done" {
			t.Status, t.DoneAt, t.UpdatedAt = "done", &now, now
			t.History = append(t.History, ScopeHistoryEntry{At: now, By: p.ActorID, ByName: p.ActorName, Action: "done", Note: "document " + in.Decision + "ed in the review"})
			_ = s.repo.PutWorkTask(t)
		}
	}
	s.auditSystem(sub.OrgID, "docreview.auditor."+in.Decision, sub.ID, key)
	s.drNotifyParticipants(sub, sub.Status)
	event := "docreview.round_completed"
	if sub.Status.State == "completed" {
		event = "docreview.completed"
	}
	s.drQueueWebhook(sub, event)
	writeJSON(w, http.StatusOK, s.drView(sub, p))
	return nil
}
