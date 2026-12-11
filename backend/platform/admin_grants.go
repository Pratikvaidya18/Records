// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

// Support access grants (phase 2, workstream E; ADM04).
//
// A client org's administrator grants a support org (the platform support
// org, or a Karma managed-service org) time-bound access with scope "read"
// (read-only) or "prepare" (adds preparation work). A support user then sends
// X-Records-Acting-Org: <client org id> with each request; authenticate
// switches the caller into the client org with the grant's capabilities
// only, and every request made that way is written to the client's audit log
// (and to the support org's own log) with the grant id. Revoking or expiry
// ends the access at the next request.
//
// Other workstreams consume a grant through s.activeGrant(user, clientOrgID)
// (workstream C: Karma). A role may act under a grant only when it holds the
// capability support.access.

import (
	"net/http"
	"sort"
	"strings"
	"time"

	"interim-registers/workforce"
)

const (
	grantActingHeader = "X-Records-Acting-Org"
	grantMaxHours     = 720 // 30 days
	grantMaxActive    = 20
)

var grantScopes = []string{"read", "prepare"}

// activeGrant returns the grant under which user u may act in clientOrgID
// now: unrevoked, unexpired, granted to u's org. A prepare grant wins over a
// read grant; otherwise the one that lasts longest.
func (s *Server) activeGrant(u User, clientOrgID string) (SupportGrant, bool) {
	var best SupportGrant
	found := false
	now := s.now()
	_ = s.repo.AdminRead(func(st *adminState) {
		for _, g := range st.Grants {
			if g.OrgID != clientOrgID || g.GranteeOrgID != u.OrgID || g.Status(now) != "active" {
				continue
			}
			if !found || (g.Scope == "prepare" && best.Scope != "prepare") ||
				(g.Scope == best.Scope && g.ExpiresAt.After(best.ExpiresAt)) {
				best, found = g, true
			}
		}
	})
	return best, found
}

func grantWorkspaceForKind(kind string) string {
	switch kind {
	case "consultant":
		return "consultant"
	case "contractor":
		return "contractor"
	}
	return "company"
}

// grantScopeCaps mirrors the client's own roles so a grant never gives more
// than a member of that org could hold: read = the auditor role (read-only,
// including the read capabilities other areas add to it); prepare = the
// preparer role of the org kind. Administration capabilities (people,
// billing, locations, privacy, grants) are never included.
func grantScopeCaps(scope, orgKind string) []string {
	base := roleTable["auditor"].Caps
	if scope == "prepare" {
		id := "preparer"
		switch orgKind {
		case "consultant":
			id = "consultant_preparer"
		case "contractor":
			id = "contractor_preparer"
		}
		base = caps(base, roleTable[id].Caps)
	}
	out := []string{}
	for _, c := range base {
		if !contains(grantNeverCaps, c) {
			out = append(out, c)
		}
	}
	return out
}

var grantNeverCaps = []string{"access.manage", "branding.manage", "security.manage", "billing.manage", "location.manage", "organization.manage", "privacy.manage", "support.grant",
	"dataset.delete", "audit.read", "activity.read"}

// actingCtx switches an authenticated caller into a client org when the
// request names one in X-Records-Acting-Org and an active grant allows it.
func (s *Server) actingCtx(r *http.Request, a *authCtx) (*authCtx, *apiError) {
	target := strings.TrimSpace(r.Header.Get(grantActingHeader))
	if target == "" || a == nil {
		return a, nil
	}
	noGrant := &apiError{Status: http.StatusForbidden, Code: "no_active_grant",
		Msg: "there is no active support access grant for this organisation; ask its administrator to grant access"}
	if !validID(target) || target == a.Org.ID || !a.can("support.access") {
		return nil, noGrant
	}
	g, ok := s.activeGrant(a.User, target)
	if !ok {
		return nil, noGrant
	}
	o, err := s.repo.Org(target)
	if err != nil {
		return nil, noGrant
	}
	scope := "read-only"
	if g.Scope == "prepare" {
		scope = "prepare"
	}
	c := &authCtx{User: a.User, Org: orgView(o), Session: a.Session, caps: map[string]bool{}, Grant: &g}
	c.Role = roleDef{ID: a.Role.ID, Label: a.Role.Label + " · support access (" + scope + ")", Workspace: grantWorkspaceForKind(o.Kind),
		OrgKinds: []string{o.Kind}, Caps: grantScopeCaps(g.Scope, o.Kind)}
	for _, x := range c.Role.Caps {
		c.caps[x] = true
	}
	// Unless the person holds support.unrestricted (ACT.full on the access
	// matrix), they work in the client with the grant's rights narrowed to
	// what their own ticks give. The check names a permission, never a role.
	if !a.can("support.unrestricted") {
		for x := range c.caps {
			if !a.caps[x] && !supportBaselineCaps[x] {
				delete(c.caps, x)
			}
		}
	}
	return c, nil
}

// supportBaselineCaps stay with a limited support person inside a client:
// they are not work rights, only what any signed-in view needs.
var supportBaselineCaps = map[string]bool{"workspace.read": true, "context.set": true}

// grantGate refuses every mutating request under a read-only grant.
func (a *authCtx) grantGate(method string) *apiError {
	if a == nil || a.Grant == nil || a.Grant.Scope == "prepare" || !isMutating(method) {
		return nil
	}
	return &apiError{Status: http.StatusForbidden, Code: "read_only_access", Msg: "support access under this grant is read-only"}
}

// actingView is the "acting" block of GET /me (nil when not acting).
func (a *authCtx) actingView() map[string]any {
	if a == nil || a.Grant == nil {
		return nil
	}
	g := a.Grant
	return map[string]any{"grant_id": g.ID, "scope": g.Scope, "expires_at": g.ExpiresAt, "client_org_id": g.OrgID,
		"client_org_name": a.Org.Name, "actor_org_id": a.User.OrgID, "reason": g.Reason}
}

// ---------- handlers ----------

func (s *Server) granteeOrgs() []map[string]string {
	out := []map[string]string{}
	orgs, _ := s.repo.ListOrgs()
	for _, o := range orgs {
		if o.Kind == "platform" || o.Kind == "karma" || o.Kind == "consultant" {
			out = append(out, map[string]string{"id": o.ID, "name": o.Name, "kind": o.Kind})
		}
	}
	return out
}

func (s *Server) grantView(g SupportGrant) map[string]any {
	return map[string]any{"id": g.ID, "org_id": g.OrgID, "grantee_org_id": g.GranteeOrgID, "grantee_org_name": g.GranteeOrgName,
		"grantee_kind": g.GranteeKind, "scope": g.Scope, "reason": g.Reason, "created_by_email": g.CreatedByEmail, "created_at": g.CreatedAt,
		"expires_at": g.ExpiresAt, "revoked_at": g.RevokedAt, "status": g.Status(s.now())}
}

func (s *Server) listGrants(match func(SupportGrant) bool) []SupportGrant {
	var out []SupportGrant
	_ = s.repo.AdminRead(func(st *adminState) {
		for _, g := range st.Grants {
			if match(g) {
				out = append(out, g)
			}
		}
	})
	sort.Slice(out, func(i, j int) bool { return out[i].CreatedAt.After(out[j].CreatedAt) })
	return out
}

// GET /support/grants — the grants this org has given.
func (s *Server) handleListGrants(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	items := []map[string]any{}
	for _, g := range s.listGrants(func(g SupportGrant) bool { return g.OrgID == a.Org.ID }) {
		items = append(items, s.grantView(g))
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items, "grantees": s.granteeOrgs(), "scopes": grantScopes, "max_hours": grantMaxHours,
		"note": "A grant lets the named support organisation open this workspace until it expires or you revoke it. Every request they make is recorded in your audit log."})
	return nil
}

// POST /support/grants {grantee_org_id, scope, hours, reason}
func (s *Server) handleCreateGrant(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	var req struct {
		GranteeOrgID string `json:"grantee_org_id"`
		Scope        string `json:"scope"`
		Hours        int    `json:"hours"`
		Reason       string `json:"reason"`
	}
	if e := decodeJSON(r, &req); e != nil {
		return e
	}
	fields := map[string]string{}
	if !contains(grantScopes, req.Scope) {
		fields["scope"] = "Choose read or prepare."
	}
	if req.Hours < 1 || req.Hours > grantMaxHours {
		fields["hours"] = "Between 1 hour and 30 days (720 hours)."
	}
	reason, ok := cleanText(req.Reason, 200)
	if !ok || len(reason) < 5 {
		fields["reason"] = "Say why access is needed (5 to 200 characters)."
	}
	var grantee workforce.Org
	if !validID(req.GranteeOrgID) || req.GranteeOrgID == a.Org.ID {
		fields["grantee_org_id"] = "Choose a support organisation."
	} else if o, err := s.repo.Org(req.GranteeOrgID); err != nil || (o.Kind != "platform" && o.Kind != "karma" && o.Kind != "consultant") {
		fields["grantee_org_id"] = "Choose a support organisation or a consultant."
	} else {
		grantee = o
	}
	if len(fields) > 0 {
		return &apiError{Status: http.StatusUnprocessableEntity, Code: "validation_failed", Msg: "check the highlighted fields", Extra: map[string]any{"fields": fields}}
	}
	now := s.now()
	g := SupportGrant{ID: newID("grt_"), OrgID: a.Org.ID, GranteeOrgID: grantee.ID, GranteeOrgName: grantee.Name, GranteeKind: grantee.Kind,
		Scope: req.Scope, Reason: reason, CreatedBy: a.User.ID, CreatedByEmail: a.User.Email, CreatedAt: now, ExpiresAt: now.Add(time.Duration(req.Hours) * time.Hour)}
	err := s.repo.AdminMutate(func(st *adminState) error {
		n := 0
		for _, x := range st.Grants {
			if x.OrgID == a.Org.ID && x.Status(now) == "active" {
				n++
			}
		}
		if n >= grantMaxActive {
			return grantErrTooMany
		}
		st.Grants[g.ID] = g
		return nil
	})
	if err == grantErrTooMany {
		return errf(http.StatusConflict, "too_many_grants", "this organisation already has %d active grants; revoke one first", grantMaxActive)
	}
	if err != nil {
		return repoErr(err)
	}
	s.notify(a.Org.ID, "system", "Support access granted to "+g.GranteeOrgName, "Scope "+g.Scope+" until "+g.ExpiresAt.Format("02 Jan 2006 15:04")+" UTC. Every request is in your activity log.", "/records/workspace/admin/security")
	writeJSON(w, http.StatusCreated, s.grantView(g))
	return nil
}

var grantErrTooMany = &apiError{Code: "too_many_grants"}

// POST /support/grants/{id}/revoke
func (s *Server) handleRevokeGrant(w http.ResponseWriter, r *http.Request, p params, a *authCtx) *apiError {
	var out SupportGrant
	now := s.now()
	err := s.repo.AdminMutate(func(st *adminState) error {
		g, ok := st.Grants[p["id"]]
		if !ok || g.OrgID != a.Org.ID {
			return ErrNotFound
		}
		if g.RevokedAt == nil {
			g.RevokedAt, g.RevokedBy = &now, a.User.ID
			st.Grants[g.ID] = g
		}
		out = g
		return nil
	})
	if err != nil {
		return repoErr(err)
	}
	writeJSON(w, http.StatusOK, s.grantView(out))
	return nil
}

// GET /support/access — grants given to the caller's (support) org.
func (s *Server) handleSupportAccess(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	names := s.orgNames()
	now := s.now()
	items := []map[string]any{}
	for _, g := range s.listGrants(func(g SupportGrant) bool {
		return g.GranteeOrgID == a.User.OrgID && (g.Status(now) == "active" || now.Sub(g.ExpiresAt) < 7*24*time.Hour)
	}) {
		v := s.grantView(g)
		v["client_org_name"] = names[g.OrgID]
		items = append(items, v)
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items, "header": grantActingHeader,
		"note": "Open a client workspace only for the reason stated in its grant. Every request is recorded in the client's audit log with your name and the grant."})
	return nil
}

// authenticateActing is authenticate followed by actingCtx (used by the router).
func (s *Server) authenticateActing(r *http.Request) (*authCtx, *apiError) {
	a, e := s.authenticate(r)
	if e != nil {
		return a, e
	}
	return s.actingCtx(r, a)
}
