// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

import (
	"errors"
	"net/http"
)

// Engagement create and read through the API (11 Dec 2026, item 10).
// PUT /clients/{id}/engagement already creates-or-updates; these two add the
// explicit verbs a caller expects:
//
//	POST /clients/{id}/engagement  records a new engagement (201); 409
//	                               engagement_exists when one is already there
//	                               (update it with PUT and its version).
//	GET  /clients/{id}/engagement  returns it (same shape as PUT), 404
//	                               no_engagement when none is recorded.
//
// The body of POST is the PUT body (scope, services, start_date, end_date,
// client_contacts, preparer_id, reviewer_id, note); version is not used.
func (s *Server) registerEngagementRoutes() {
	rt := s.router
	rt.addCap("POST", "/clients/{id}/engagement", "client.manage", s.handlePostEngagement)
	rt.addCap("GET", "/clients/{id}/engagement", "client.read", s.handleGetEngagement)
}

func (s *Server) handleGetEngagement(w http.ResponseWriter, r *http.Request, p params, a *authCtx) *apiError {
	ent, _, ae := s.clientFromPath(a, p["id"])
	if ae != nil {
		return ae
	}
	members, _, err := s.memberRefs(a.Org.ID, a.Org.Kind)
	if err != nil {
		return repoErr(err)
	}
	eng, err := s.repo.Engagement(a.Org.ID, ent.ID)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			return errf(http.StatusNotFound, "no_engagement", "no engagement is recorded for this client")
		}
		return repoErr(err)
	}
	writeJSON(w, http.StatusOK, viewEngagement(&eng, members, s.now().Format("2006-01-02")))
	return nil
}

func (s *Server) handlePostEngagement(w http.ResponseWriter, r *http.Request, p params, a *authCtx) *apiError {
	ent, _, ae := s.clientFromPath(a, p["id"])
	if ae != nil {
		return ae
	}
	if _, err := s.repo.Engagement(a.Org.ID, ent.ID); err == nil {
		return errf(http.StatusConflict, "engagement_exists", "this client already has an engagement; update it with PUT /clients/{id}/engagement and its version")
	} else if !errors.Is(err, ErrNotFound) {
		return repoErr(err)
	}
	var in engagementInput
	if e := decodeJSON(r, &in); e != nil {
		return e
	}
	members, _, err := s.memberRefs(a.Org.ID, a.Org.Kind)
	if err != nil {
		return repoErr(err)
	}
	eng, errs := s.normaliseEngagement(a, in, members)
	if len(errs) > 0 {
		return validationErr(errs)
	}
	now := s.now()
	eng.OrgID, eng.EntityID, eng.UpdatedAt, eng.UpdatedBy = a.Org.ID, ent.ID, now, a.User.ID
	eng.Version, eng.CreatedAt = 1, now
	note, _ := cleanText(in.Note, 300)
	ch := EntityChange{ID: newID("ech_"), OrgID: a.Org.ID, EntityID: ent.ID, Version: 1, Action: "engagement_updated",
		Changes: diffEngagement(Engagement{}, eng, members), Note: note, ActorID: a.User.ID, ActorName: a.User.Name, At: now}
	if err := s.repo.PutEngagement(eng, ch, 0); err != nil {
		if errors.Is(err, ErrVersionConflict) {
			return errf(http.StatusConflict, "engagement_exists", "this client already has an engagement; update it with PUT /clients/{id}/engagement and its version")
		}
		return repoErr(err)
	}
	writeJSON(w, http.StatusCreated, viewEngagement(&eng, members, now.Format("2006-01-02")))
	return nil
}
