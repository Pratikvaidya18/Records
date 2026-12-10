// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

import "net/http"

// Staging spot-check t39 (item 3, team gaps item 5): a browser tab that
// names a client in X-Records-Client which the caller cannot work on used
// to get 200 with empty lists on the client screens. tabClientRefusal says
// why the named client did not become the active one:
//   - no such client in the caller's org, or a malformed id: 404 not_found
//     (the same answer GET /datasets gives on the nine-gaps branch);
//   - a consultant preparer not named on the client: 403 not_assigned with
//     the rule (namedPreparerRule);
//   - a location-scoped role holding none of the client's locations: 403
//     out_of_scope.
//
// A desk that names one of its own non-client entities is told not_found:
// on a desk only clients can be worked on. An inactive client keeps the
// earlier answer (no client chosen). A tab that names no client, or the
// client that is active, is never refused.
func (s *Server) tabClientRefusal(a *authCtx) *apiError {
	if a == nil || !a.tabEntitySet || a.tabEntity == "" {
		return nil
	}
	if a.activeEntity != nil && a.activeEntity.ID == a.tabEntity {
		return nil
	}
	if a.notAssigned != "" && a.notAssigned == a.tabEntity {
		return errNotAssigned(a.notAssigned)
	}
	if !validID(a.tabEntity) {
		return errNotFoundAPI
	}
	e, err := s.repo.Entity(a.Org.ID, a.tabEntity)
	if err != nil || e.OrgID != a.Org.ID {
		return errNotFoundAPI
	}
	if portfolioDesk(a) && e.Kind != "client" {
		return errNotFoundAPI
	}
	if e.Status == "inactive" {
		return nil
	}
	all, locs, err := s.orgEntities(a.Org.ID)
	if err != nil {
		return nil
	}
	if !s.entityAllowed(a, e, all, locs) {
		if a.Role.ID == "consultant_preparer" && e.Kind == "client" {
			return errNotAssigned(e.ID)
		}
		return errf(http.StatusForbidden, "out_of_scope", "this client has none of the locations your role covers")
	}
	return nil
}

// tabClientCaps are the routes that read or change one client's data, so a
// tab naming a client the caller cannot use is refused on them (GET
// /me/context is refused in its handler). Org-wide screens (the portfolio,
// members, masters) and PUT /me/context, which is how a tab leaves a client
// it cannot use, are not.
var tabClientCaps = map[string]bool{"location.read": true, "source.read": true, "output.read": true, "mapping.read": true,
	"validation.read": true, "run.read": true, "return.read": true}

func (s *Server) tabClientGate(capability string, a *authCtx) *apiError {
	if !tabClientCaps[capability] && !entityClientGatedCaps[capability] {
		return nil
	}
	return s.tabClientRefusal(a)
}
