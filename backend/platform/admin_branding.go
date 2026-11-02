// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

import (
	"net/http"
	"time"
)

// Per-client register branding. The only setting today is the Karma K
// watermark printed behind every register page (statutory/layout.go) and
// restored as the header picture of Karma Pack workbooks. It is on unless a
// system administrator (platform_admin, capability branding.manage, platform
// organisation) turns it off for a client organisation. Tenant users,
// including the client's own administrators, cannot change it.
//
// Stored in the admin state (store_admin.go) keyed by organisation id; an
// organisation with no entry has the watermark on, so existing data needs no
// migration.

// OrgBranding is one organisation's register branding.
type OrgBranding struct {
	OrgID            string     `json:"org_id"`
	WatermarkEnabled bool       `json:"watermark_enabled"`
	UpdatedBy        string     `json:"updated_by,omitempty"`
	UpdatedAt        *time.Time `json:"updated_at,omitempty"`
}

// brandingFor returns the organisation's branding, defaulting to watermark on.
func (s *Server) brandingFor(orgID string) OrgBranding {
	b := OrgBranding{OrgID: orgID, WatermarkEnabled: true}
	_ = s.repo.AdminRead(func(st *adminState) {
		if x, ok := st.Branding[orgID]; ok {
			b = x
		}
	})
	return b
}

// watermarkFor is what the renderer is told for this organisation's registers.
func (s *Server) watermarkFor(orgID string) bool { return s.brandingFor(orgID).WatermarkEnabled }

// GET /admin/branding — every client organisation's watermark setting.
func (s *Server) handleAdminBranding(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	if e := adminPlatformOnly(a); e != nil {
		return e
	}
	orgs, err := s.repo.ListOrgs()
	if err != nil {
		return repoErr(err)
	}
	rows := []map[string]any{}
	for _, o := range orgs {
		if o.Kind == "platform" {
			continue
		}
		b := s.brandingFor(o.ID)
		rows = append(rows, map[string]any{"org_id": o.ID, "name": o.Name, "kind": o.Kind, "watermark_enabled": b.WatermarkEnabled,
			"updated_by": b.UpdatedBy, "updated_at": b.UpdatedAt})
	}
	writeJSON(w, http.StatusOK, map[string]any{"orgs": rows})
	return nil
}

// GET /admin/orgs/{id}/branding — one organisation's setting.
func (s *Server) handleAdminOrgBranding(w http.ResponseWriter, r *http.Request, p params, a *authCtx) *apiError {
	if e := adminPlatformOnly(a); e != nil {
		return e
	}
	o, err := s.repo.Org(p["id"])
	if err != nil {
		return repoErr(err)
	}
	writeJSON(w, http.StatusOK, s.brandingFor(o.ID))
	return nil
}

// PUT /admin/orgs/{id}/branding {"watermark_enabled": bool} — system
// administrators only. New register packs for the organisation follow it.
func (s *Server) handlePutOrgBranding(w http.ResponseWriter, r *http.Request, p params, a *authCtx) *apiError {
	if e := adminPlatformOnly(a); e != nil {
		return e
	}
	var req struct {
		WatermarkEnabled *bool `json:"watermark_enabled"`
	}
	if e := decodeJSON(r, &req); e != nil {
		return e
	}
	if req.WatermarkEnabled == nil {
		return &apiError{Status: http.StatusUnprocessableEntity, Code: "validation_failed", Msg: "watermark_enabled is required",
			Extra: map[string]any{"fields": map[string]string{"watermark_enabled": "Say true to print the K watermark or false to remove it."}}}
	}
	o, err := s.repo.Org(p["id"])
	if err != nil {
		return repoErr(err)
	}
	if o.Kind == "platform" {
		return errf(http.StatusUnprocessableEntity, "validation_failed", "the platform organisation has no client registers")
	}
	now := s.now()
	out := OrgBranding{OrgID: o.ID, WatermarkEnabled: *req.WatermarkEnabled, UpdatedBy: a.User.Email, UpdatedAt: &now}
	err = s.repo.AdminMutate(func(st *adminState) error {
		if st.Branding == nil {
			st.Branding = map[string]OrgBranding{}
		}
		st.Branding[o.ID] = out
		return nil
	})
	if err != nil {
		return repoErr(err)
	}
	s.auditSystem(o.ID, map[bool]string{true: "branding.watermark_on", false: "branding.watermark_off"}[out.WatermarkEnabled], o.ID, "by "+a.User.Email)
	writeJSON(w, http.StatusOK, out)
	return nil
}
