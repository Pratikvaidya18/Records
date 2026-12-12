// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

import (
	"net/http"
	"time"

	"interim-registers/workforce"
)

// ---------- tenants (CL-TEN-01/02) ----------

// asTenantMember resolves a user acting in another tenant through a
// membership (called by authenticate when the session's org is not the
// user's home org).
func (s *Server) asTenantMember(u User, orgID string) (User, error) {
	if u.OrgID == orgID {
		return u, nil
	}
	m, err := s.repo.Membership(u.ID, orgID)
	if err != nil {
		return u, err
	}
	u.OrgID, u.Role, u.LocationIDs = orgID, m.Role, m.LocationIDs
	return u, nil
}

type onboardingTenantView struct {
	OrgID       string     `json:"org_id"`
	Name        string     `json:"name"`
	Kind        string     `json:"kind"`
	Role        string     `json:"role"`
	RoleLabel   string     `json:"role_label"`
	LastUsedAt  *time.Time `json:"last_used_at"`
	Current     bool       `json:"current"`
	Home        bool       `json:"home"`
	BillingMode string     `json:"billing_mode"`
	Companies   int        `json:"companies"`
}

func (s *Server) handleListTenants(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	home, err := s.repo.UserByID(a.User.ID)
	if err != nil {
		return repoErr(err)
	}
	ms, err := s.repo.ListMemberships(a.User.ID)
	if err != nil {
		return repoErr(err)
	}
	view := func(orgID, role string, last *time.Time, isHome bool) (onboardingTenantView, bool) {
		o, err := s.repo.Org(orgID)
		if err != nil {
			return onboardingTenantView{}, false
		}
		d, _ := effectiveRole(User{Role: role}, o.Kind)
		ts, _ := s.repo.TenantSettings(orgID)
		if ts.BillingMode == "" {
			ts.BillingMode = "tenant"
		}
		ents, _ := s.repo.ListEntities(orgID)
		return onboardingTenantView{OrgID: o.ID, Name: o.Name, Kind: orgKindOr(o.Kind), Role: d.ID, RoleLabel: d.Label, LastUsedAt: last,
			Current: o.ID == a.Org.ID, Home: isHome, BillingMode: ts.BillingMode, Companies: len(ents)}, true
	}
	out := []onboardingTenantView{}
	if v, ok := view(home.OrgID, home.Role, home.LastLoginAt, true); ok {
		out = append(out, v)
	}
	for _, m := range ms {
		if v, ok := view(m.OrgID, m.Role, m.LastUsedAt, false); ok {
			out = append(out, v)
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": out, "can_create": a.can("tenant.create"),
		"note": "A group (tenant) holds one or more companies. People added under People and access belong to one group; the group's creator joins it as group administrator."})
	return nil
}

func (s *Server) handleCreateTenant(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	var in struct {
		Name        string `json:"name"`
		BillingMode string `json:"billing_mode"`
	}
	if e := decodeJSON(r, &in); e != nil {
		return e
	}
	name, ok := cleanText(in.Name, 160)
	var errs []string
	if !ok || name == "" {
		errs = append(errs, "Group name is required.")
	}
	if in.BillingMode != "tenant" && in.BillingMode != "company" {
		errs = append(errs, "billing mode must be tenant or company")
	}
	if len(errs) > 0 {
		return validationErr(errs)
	}
	if e := s.refuseDuplicateGroup(a.User.ID, name); e != nil {
		return e
	}
	now := s.now()
	org := workforce.Org{ID: newID("org_"), Name: name, Kind: "company", CreatedAt: now}
	sub := Subscription{OrgID: org.ID, Status: "trial", TrialTier: workforce.TierFree, BundleLimit: trialBundleCap, CreatedAt: now}
	ts := TenantSettings{OrgID: org.ID, BillingMode: in.BillingMode, Timezone: "Asia/Kolkata", Currency: "INR", CreatedBy: a.User.ID, CreatedAt: now}
	def := Entity{ID: newID("ent_"), OrgID: org.ID, Kind: "company", Name: name, Registrations: map[string]string{}, Status: "active", IsDefault: true,
		Version: 1, CreatedAt: now, UpdatedAt: now}
	m := Membership{ID: newID("mem_"), UserID: a.User.ID, OrgID: org.ID, Role: "group_admin", CreatedAt: now}
	if err := s.repo.CreateTenant(org, sub, ts, def, m); err != nil {
		return repoErr(err)
	}
	writeJSON(w, http.StatusCreated, map[string]any{"org": org, "settings": ts, "message": "Group created. Add your first company."})
	return nil
}

func (s *Server) handleSwitchTenant(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	var in struct {
		OrgID string `json:"org_id"`
	}
	if e := decodeJSON(r, &in); e != nil {
		return e
	}
	home, err := s.repo.UserByID(a.User.ID)
	if err != nil {
		return repoErr(err)
	}
	if in.OrgID != home.OrgID {
		if _, err := s.repo.Membership(a.User.ID, in.OrgID); err != nil {
			return errNotFoundAPI
		}
		_ = s.repo.TouchMembership(a.User.ID, in.OrgID, s.now())
	}
	if err := s.repo.SetSessionOrg(a.Session.Hash, in.OrgID); err != nil {
		return repoErr(err)
	}
	o, _ := s.repo.Org(in.OrgID)
	writeJSON(w, http.StatusOK, map[string]any{"org": o})
	return nil
}
