// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

// Request states (R11.06) and classification requests (R08.06).
//
//	prepared   a draft; only members who can write requests see it
//	sent       authorised and sent to the assignee (authorising user kept)
//	answered   the assignee submitted values
//	validated  the answers were checked and applied (a new dataset version,
//	           or the organisation's component decisions)
//	resolved   the output uses them (a bundle generated from the new
//	           dataset version, or the decisions in force)
//	rejected   the answers were refused, with a reason
//
// A component that nobody has classified is unknown (R08.06): the results
// that depend on it are not computed, and a classification request is
// prepared for the organisation's administrator to authorise and send.

import (
	"fmt"
	"math/big"
	"net/http"
	"strings"
	"time"

	"interim-registers/compliance"
	"interim-registers/workforce"
)

const (
	reqPrepared  = "prepared"
	reqSent      = "sent"
	reqAnswered  = "answered"
	reqValidated = "validated"
	reqResolved  = "resolved"
	reqRejected  = "rejected"

	reqKindFacts = "facts"
	reqKindClass = "classification"
)

// reqStatus reads a stored status, mapping the names used before R11.06.
func reqStatus(rq InfoRequest) string {
	switch rq.Status {
	case "open", "":
		return reqSent
	case "accepted":
		return reqValidated
	}
	return rq.Status
}

func reqKind(rq InfoRequest) string {
	if rq.Kind == "" {
		return reqKindFacts
	}
	return rq.Kind
}

// reqPending: the request still waits on someone (a duplicate is refused).
func reqPending(rq InfoRequest) bool {
	switch reqStatus(rq) {
	case reqPrepared, reqSent, reqAnswered:
		return true
	}
	return false
}

// reqStatusMatches filters a list; "open" keeps meaning "sent".
func reqStatusMatches(rq InfoRequest, want string) bool {
	if want == "open" {
		want = reqSent
	}
	return reqStatus(rq) == want
}

// reqOpen sets the first state of a new request: prepared, or sent and
// authorised by its creator.
func reqOpen(rq *InfoRequest, by string, now time.Time, prepare bool) {
	if prepare {
		rq.Status = reqPrepared
		rq.History = append(rq.History, ApprovalEvent{At: now, By: by, Action: reqPrepared, Note: "draft: not visible to the assignee until sent"})
		return
	}
	rq.Status, rq.AuthorisedBy, rq.AuthorisedAt = reqSent, by, &now
	rq.History = append(rq.History, ApprovalEvent{At: now, By: by, Action: reqSent, Note: "authorised and sent"})
}

// reqSteps is the state track for the screen: each state and whether it is
// reached.
func reqSteps(rq InfoRequest) []map[string]any {
	order := []string{reqPrepared, reqSent, reqAnswered, reqValidated, reqResolved}
	cur := reqStatus(rq)
	at := -1
	for i, st := range order {
		if st == cur {
			at = i
		}
	}
	if cur == reqRejected {
		at = 2
	}
	out := make([]map[string]any, 0, len(order)+1)
	for i, st := range order {
		out = append(out, map[string]any{"state": st, "done": i <= at, "current": st == cur})
	}
	if cur == reqRejected {
		out = append(out, map[string]any{"state": reqRejected, "done": true, "current": true})
	}
	return out
}

func reqNote(rq InfoRequest) string {
	if reqKind(rq) == reqKindClass {
		return "In-app only: nothing was emailed. Validated answers become the organisation's s.2(y) decisions; until then the components are unknown and the results that depend on them are not computed."
	}
	return "In-app only: nothing was emailed. Answers become a new dataset version only when validated; the request is resolved once a bundle is generated from that version."
}

// POST /requests/{id}/send authorises a prepared request and sends it.
func (s *Server) handleSendInfoRequest(w http.ResponseWriter, r *http.Request, p params, a *authCtx) *apiError {
	var req struct {
		Note string `json:"note"`
	}
	if e := decodeJSON(r, &req); e != nil {
		return e
	}
	note, ok := cleanNote(req.Note, 1000)
	if !ok {
		return errf(http.StatusBadRequest, "invalid_note", "note must be at most 1000 characters")
	}
	rq, e := s.infoFor(a, p["id"])
	if e != nil {
		return e
	}
	now := s.now()
	rq, err := s.repo.UpdateInfoRequest(a.Org.ID, rq.ID, func(x *InfoRequest) error {
		if reqStatus(*x) != reqPrepared {
			return errAlreadyDecided
		}
		x.Status, x.AuthorisedBy, x.AuthorisedAt = reqSent, a.User.ID, &now
		x.History = append(x.History, ApprovalEvent{At: now, By: a.User.ID, Action: reqSent, Note: strings.TrimSpace("authorised and sent. " + note)})
		return nil
	})
	if err == errAlreadyDecided {
		return errf(http.StatusConflict, "not_prepared", "only a prepared request can be sent")
	}
	if err != nil {
		return repoErr(err)
	}
	writeJSON(w, http.StatusOK, s.infoView(rq, s.memberNames(a.Org.ID), a))
	return nil
}

// resolveInfoRequest closes a validated request. A facts request resolves
// when a bundle has been generated from the dataset version it produced; a
// classification request resolves once its decisions are in force.
func (s *Server) resolveInfoRequest(w http.ResponseWriter, a *authCtx, rq InfoRequest, note string) *apiError {
	if reqStatus(rq) != reqValidated {
		return errf(http.StatusConflict, "not_validated", "only a validated request can be resolved (it is %s)", reqStatus(rq))
	}
	bundleID := ""
	if reqKind(rq) == reqKindFacts {
		bundleID = s.bundleFromDataset(a.Org.ID, rq.ResultDatasetID)
		if bundleID == "" {
			return errf(http.StatusConflict, "not_regenerated", "generate a bundle from the new dataset version %s first; the request resolves when the output uses the answers", rq.ResultDatasetID)
		}
	}
	now := s.now()
	rq, err := s.repo.UpdateInfoRequest(a.Org.ID, rq.ID, func(x *InfoRequest) error {
		if reqStatus(*x) != reqValidated {
			return errAlreadyDecided
		}
		x.Status, x.ResolvedBy, x.ResolvedAt, x.ResolvedBundleID = reqResolved, a.User.ID, &now, bundleID
		msg := note
		if bundleID != "" {
			msg = strings.TrimSpace("used by bundle " + bundleID + ". " + note)
		}
		x.History = append(x.History, ApprovalEvent{At: now, By: a.User.ID, Action: reqResolved, Note: msg})
		return nil
	})
	if err == errAlreadyDecided {
		return errf(http.StatusConflict, "already_decided", "this request was already resolved")
	}
	if err != nil {
		return repoErr(err)
	}
	writeJSON(w, http.StatusOK, s.infoView(rq, s.memberNames(a.Org.ID), a))
	return nil
}

// bundleFromDataset is the newest finished bundle generated from datasetID.
func (s *Server) bundleFromDataset(orgID, datasetID string) string {
	list, err := s.repo.ListBundles(orgID)
	if err != nil || datasetID == "" {
		return ""
	}
	best := Bundle{}
	for _, b := range list {
		if b.Request.DatasetID == datasetID && (b.Status == "done" || b.Status == "partial") && b.CreatedAt.After(best.CreatedAt) {
			best = b
		}
	}
	return best.ID
}

// ---------- classification requests (R08.06) ----------

// classAnswerOptions are the answers a classification item accepts.
func classAnswerOptions() []string {
	out := []string{compliance.ClassWages, compliance.ClassNotWages}
	for _, c := range sortedKeys(compliance.S2yClauses) {
		out = append(out, compliance.ClassExcluded+":"+c)
	}
	return out
}

// unknownComponents lists the earning keys paid (non-zero) in months whose
// s.2(y) treatment is unknown in the scope: not named by s.2(y) and not
// decided by the organisation or the client.
func (s *Server) unknownComponents(orgID, entityID string, months []workforce.MonthRecord) []string {
	decided := s.scopedClasses(orgID, entityID)
	seen := map[string]bool{}
	for _, m := range months {
		for k, v := range m.Earnings {
			x, ok := new(big.Rat).SetString(v)
			if !ok || x.Sign() == 0 || compliance.NamedInS2Y(k) || decided[k].Class != "" {
				continue
			}
			seen[k] = true
		}
	}
	return sortedKeys(seen)
}

// classificationAssignee is who answers a classification request: the
// first administrator who can answer requests, else the caller.
func (s *Server) classificationAssignee(a *authCtx) User {
	users, err := s.repo.ListUsers(a.Org.ID)
	if err == nil {
		for _, role := range []string{"company_admin", "consultant_admin", "contractor_admin", "group_admin"} {
			for _, u := range users {
				if u.Role == role && userCan(u, a.Org.Kind, "collection.respond") {
					return u
				}
			}
		}
	}
	return a.User
}

// raiseClassificationRequest prepares one request for the unknown
// components of ds that no pending request already asks about. It returns
// the request, or nil when nothing is unknown or everything is asked.
func (s *Server) raiseClassificationRequest(a *authCtx, ds workforce.Dataset, period string) (*InfoRequest, error) {
	scope := s.clientScope(a)
	months := ds.Months
	if period != "" {
		months = nil
		for _, m := range ds.Months {
			if m.Period == period {
				months = append(months, m)
			}
		}
	}
	keys := s.unknownComponents(a.Org.ID, scope, months)
	existing, err := s.repo.ListInfoRequests(a.Org.ID)
	if err != nil {
		return nil, fmt.Errorf("list requests: %w", err)
	}
	asked := map[string]bool{}
	for _, x := range existing {
		if reqKind(x) == reqKindClass && x.EntityID == scope && reqPending(x) {
			for _, f := range x.Fields {
				asked[strings.TrimPrefix(f, "class.")] = true
			}
		}
	}
	var fields []string
	var items []InfoRequestItem
	locSet := map[string]bool{}
	for _, k := range keys {
		if asked[k] {
			continue
		}
		fields = append(fields, "class."+k)
		items = append(items, InfoRequestItem{Field: "class." + k, Label: "s.2(y) treatment of " + labelOrKey(k), Kind: "enum", Enum: classAnswerOptions()})
	}
	if len(items) == 0 {
		return nil, nil
	}
	for _, m := range months {
		for _, k := range keys {
			if m.Earnings[k] != "" {
				locSet[m.LocationID] = true
			}
		}
	}
	u := s.classificationAssignee(a)
	now := s.now()
	rq := InfoRequest{ID: newID("req_"), OrgID: a.Org.ID, Kind: reqKindClass, EntityID: scope, DatasetID: ds.ID, Period: period,
		Title:      truncate(fmt.Sprintf("Classify %d pay component(s) under s.2(y): %s", len(items), strings.Join(bFirstN(trimClass(fields), 6), ", ")), 160),
		Message:    "These components are paid but nobody has decided their s.2(y) treatment. Until they are classified the 50% wage rule and PF on the add-back are not computed for the records that pay them.",
		AssigneeID: u.ID, Fields: fields, Items: items, LocationIDs: sortedKeys(locSet), CreatedBy: a.User.ID, CreatedAt: now,
		History: []ApprovalEvent{{At: now, By: a.User.ID, Action: "created", Note: "raised for unknown components; addressed to " + u.Name}}}
	reqOpen(&rq, a.User.ID, now, true)
	if err := s.repo.PutInfoRequest(rq); err != nil {
		return nil, fmt.Errorf("store classification request: %w", err)
	}
	return &rq, nil
}

func trimClass(fields []string) []string {
	out := make([]string, len(fields))
	for i, f := range fields {
		out[i] = strings.TrimPrefix(f, "class.")
	}
	return out
}

func labelOrKey(k string) string {
	if l := earningLabels[k]; l != "" {
		return l + " (" + k + ")"
	}
	return k
}

// POST /facts/classification/requests {dataset_id, period?} raises the
// classification request for a dataset's unknown components.
func (s *Server) handleRaiseClassificationRequest(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	var req struct {
		DatasetID string `json:"dataset_id"`
		Period    string `json:"period"`
	}
	if e := decodeJSON(r, &req); e != nil {
		return e
	}
	if req.Period != "" && !validPeriod(req.Period) {
		return errf(http.StatusBadRequest, "invalid_period", "period must be YYYY-MM")
	}
	ds, locs, e := s.scopeFor(a, req.DatasetID, nil, nil)
	if e != nil {
		return e
	}
	ds = filterDataset(ds, locs, nil)
	rq, err := s.raiseClassificationRequest(a, ds, req.Period)
	if err != nil {
		return repoErr(err)
	}
	if rq == nil {
		writeJSON(w, http.StatusOK, map[string]any{"request": nil, "unknown": s.unknownComponents(a.Org.ID, s.clientScope(a), ds.Months),
			"note": "Nothing new to ask: every paid component is classified or already in a pending request."})
		return nil
	}
	writeJSON(w, http.StatusCreated, map[string]any{"request": s.infoView(*rq, s.memberNames(a.Org.ID), a)})
	return nil
}

// applyClassificationAnswers records each answered item as the scope's
// component decision, citing the request.
func (s *Server) applyClassificationAnswers(a *authCtx, rq InfoRequest) *apiError {
	names := s.memberNames(a.Org.ID)
	current := s.scopedClasses(a.Org.ID, rq.EntityID)
	n := 0
	for _, it := range rq.Items {
		if it.Value == "" {
			continue
		}
		key := strings.TrimPrefix(it.Field, "class.")
		class, clause, _ := strings.Cut(it.Value, ":")
		d := workforce.WageComponentClass{Class: class, Clause: clause}
		if !compliance.ValidWageClass(key, d) {
			return errf(http.StatusUnprocessableEntity, "invalid_answers", "%s: %q is not a valid s.2(y) treatment", key, it.Value)
		}
		c := ComponentClass{OrgID: a.Org.ID, EntityID: rq.EntityID, Key: key, Class: class, Clause: clause, DecidedBy: rq.AnsweredBy, DecidedAt: s.now(),
			Note: fmt.Sprintf("answered via request %s by %s; validated by %s", rq.ID, names[rq.AnsweredBy], names[a.User.ID])}
		if x, ok := current[key]; ok {
			c.Master = x.Master
		}
		if err := s.repo.PutComponentClass(c); err != nil {
			return repoErr(err)
		}
		n++
	}
	if n == 0 {
		return errf(http.StatusUnprocessableEntity, "no_answers", "the request has no supplied values")
	}
	return nil
}

// pendingClassRequests are the scope's classification requests still
// waiting on someone, for the classification screen.
func (s *Server) pendingClassRequests(orgID, entityID string) []map[string]any {
	list, _ := s.repo.ListInfoRequests(orgID)
	out := []map[string]any{}
	for _, x := range list {
		if reqKind(x) == reqKindClass && x.EntityID == entityID && reqPending(x) {
			out = append(out, map[string]any{"id": x.ID, "status": reqStatus(x), "components": trimClass(x.Fields)})
		}
	}
	return out
}
