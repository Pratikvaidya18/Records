// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

// Workstream C's only dependencies on workstream E (support access grants,
// admin_grants.go; audit log, admin_audit.go; org listing, store_admin.go).
// Kept in one file so the managed-service code reads grants and audit
// entries through these four functions only.

import (
	"time"

	"interim-registers/workforce"
)

// cGrant is the part of E's SupportGrant the managed service shows.
type cGrant struct {
	ID, Scope, Reason, CreatedByEmail string
	ExpiresAt                         time.Time
}

// cAudit is the part of E's AuditEntry used for client-visible attribution.
type cAudit struct {
	Time                                     time.Time
	ActorID, ActorEmail, ActorOrgID, GrantID string
	Method, Route                            string
	Status                                   int
}

// cGrant: the client's active grant to the Karma org, if any.
func (s *Server) cGrant(karmaOrgID, clientOrgID string) (cGrant, bool) {
	g, ok := s.activeGrant(User{OrgID: karmaOrgID}, clientOrgID)
	if !ok {
		return cGrant{}, false
	}
	return cGrant{ID: g.ID, Scope: g.Scope, Reason: g.Reason, CreatedByEmail: g.CreatedByEmail, ExpiresAt: g.ExpiresAt}, true
}

func (s *Server) cAllOrgs() []workforce.Org {
	orgs, err := s.repo.ListOrgs()
	if err != nil {
		return nil
	}
	return orgs
}

func (s *Server) cOrgName(id string) string { return s.orgNames()[id] }

// cAuditMonth reads one month of an org's audit log.
func (s *Server) cAuditMonth(orgID, month string) ([]cAudit, error) {
	list, err := s.auditLog().read(orgID, month)
	if err != nil {
		return nil, err
	}
	out := make([]cAudit, 0, len(list))
	for _, e := range list {
		out = append(out, cAudit{Time: e.Time, ActorID: e.ActorID, ActorEmail: e.ActorEmail, ActorOrgID: e.ActorOrgID, GrantID: e.GrantID,
			Method: e.Method, Route: e.Route, Status: e.Status})
	}
	return out, nil
}

// cGrantsTo lists the clients that have an active grant to the Karma org.
func (s *Server) cGrantsTo(karmaOrgID string) map[string]cGrant {
	now := s.now()
	out := map[string]cGrant{}
	for _, g := range s.listGrants(func(g SupportGrant) bool { return g.GranteeOrgID == karmaOrgID && g.Status(now) == "active" }) {
		if _, seen := out[g.OrgID]; !seen {
			out[g.OrgID] = cGrant{ID: g.ID, Scope: g.Scope, Reason: g.Reason, CreatedByEmail: g.CreatedByEmail, ExpiresAt: g.ExpiresAt}
		}
	}
	return out
}
