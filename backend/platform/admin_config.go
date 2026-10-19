// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

// Versioned configuration shared by the CMS copy (ADM01) and the pricing
// configuration (ADM02): one editable draft, publish, rollback.
//
//   draft      → PUT .../draft {data, expected_revision, note}
//   publish    → POST .../publish {expected_revision}: the draft becomes the
//                published version; the previous one is superseded
//   rollback   → POST .../versions/{v}/rollback: a new published version
//                with the data of version v (nothing is edited in place)
//   discard    → DELETE .../draft
//
// Version 0 means the built-in default (no published configuration).

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
)

var (
	configErrStaleRevision = errors.New("stale revision")
	configErrNoDraft       = errors.New("no draft")
)

type adminConfigKind struct {
	kind string
	// validate checks and normalises data; it returns field errors.
	validate func(data json.RawMessage) (json.RawMessage, map[string]string)
	// builtin is the data of version 0.
	builtin func() json.RawMessage
}

func configLatestPublished(vs []ConfigVersion) (ConfigVersion, bool) {
	for i := len(vs) - 1; i >= 0; i-- {
		if vs[i].Status == "published" {
			return vs[i], true
		}
	}
	return ConfigVersion{}, false
}

func configCurrentDraft(vs []ConfigVersion) (ConfigVersion, int, bool) {
	for i := len(vs) - 1; i >= 0; i-- {
		if vs[i].Status == "draft" {
			return vs[i], i, true
		}
	}
	return ConfigVersion{}, -1, false
}

// published returns the published data of kind, or nil (built-in).
func (s *Server) publishedConfig(kind string) (ConfigVersion, bool) {
	var v ConfigVersion
	var ok bool
	_ = s.repo.AdminRead(func(st *adminState) { v, ok = configLatestPublished(st.Configs[kind]) })
	return v, ok
}

func configMeta(v ConfigVersion) map[string]any {
	return map[string]any{"version": v.Version, "status": v.Status, "revision": v.Revision, "note": v.Note, "based_on": v.BasedOn,
		"rollback_of": v.RollbackOf, "created_by": v.CreatedBy, "created_at": v.CreatedAt, "updated_by": v.UpdatedBy, "updated_at": v.UpdatedAt,
		"published_by": v.PublishedBy, "published_at": v.PublishedAt, "superseded_at": v.SupersededAt}
}

// configState is the GET body: versions (newest first, without data), the
// draft and the published version with data.
func (s *Server) configState(k adminConfigKind) map[string]any {
	var vs []ConfigVersion
	_ = s.repo.AdminRead(func(st *adminState) { vs = st.Configs[k.kind] })
	metas := []map[string]any{}
	for i := len(vs) - 1; i >= 0; i-- {
		metas = append(metas, configMeta(vs[i]))
	}
	out := map[string]any{"versions": metas, "draft": nil, "builtin": json.RawMessage(k.builtin())}
	if d, _, ok := configCurrentDraft(vs); ok {
		m := configMeta(d)
		m["data"] = d.Data
		out["draft"] = m
	}
	if p, ok := configLatestPublished(vs); ok {
		m := configMeta(p)
		m["data"] = p.Data
		out["published"] = m
	} else {
		out["published"] = map[string]any{"version": 0, "status": "built-in", "data": json.RawMessage(k.builtin())}
	}
	return out
}

func configValidationErr(fields map[string]string) *apiError {
	return &apiError{Status: http.StatusUnprocessableEntity, Code: "validation_failed", Msg: "the configuration has errors; nothing was saved",
		Extra: map[string]any{"fields": fields}}
}

func (s *Server) saveDraft(k adminConfigKind, a *authCtx, r *http.Request) (map[string]any, *apiError) {
	var req struct {
		Data             json.RawMessage `json:"data"`
		ExpectedRevision *int            `json:"expected_revision"`
		Note             string          `json:"note"`
	}
	if e := decodeJSON(r, &req); e != nil {
		return nil, e
	}
	note, ok := cleanText(req.Note, 200)
	if !ok {
		return nil, configValidationErr(map[string]string{"note": "Up to 200 characters, no control characters."})
	}
	data, fields := k.validate(req.Data)
	if len(fields) > 0 {
		return nil, configValidationErr(fields)
	}
	now := s.now()
	var saved ConfigVersion
	var current int
	err := s.repo.AdminMutate(func(st *adminState) error {
		vs := st.Configs[k.kind]
		d, i, ok := configCurrentDraft(vs)
		if ok {
			if req.ExpectedRevision != nil && *req.ExpectedRevision != d.Revision {
				current = d.Revision
				return configErrStaleRevision
			}
			d.Data, d.Revision, d.UpdatedBy, d.UpdatedAt, d.Note = data, d.Revision+1, a.User.Email, now, note
			vs[i] = d
		} else {
			if req.ExpectedRevision != nil && *req.ExpectedRevision != 0 {
				return configErrStaleRevision
			}
			base := 0
			if p, ok := configLatestPublished(vs); ok {
				base = p.Version
			}
			d = ConfigVersion{Kind: k.kind, Version: len(vs) + 1, Status: "draft", Revision: 1, Data: data, Note: note, BasedOn: base,
				CreatedBy: a.User.Email, CreatedAt: now, UpdatedBy: a.User.Email, UpdatedAt: now}
			vs = append(vs, d)
		}
		st.Configs[k.kind] = vs
		saved = d
		return nil
	})
	if errors.Is(err, configErrStaleRevision) {
		return nil, &apiError{Status: http.StatusConflict, Code: "stale_revision", Msg: "someone else changed this draft; reload it before saving",
			Extra: map[string]any{"current_revision": current}}
	}
	if err != nil {
		return nil, repoErr(err)
	}
	m := configMeta(saved)
	m["data"] = saved.Data
	return m, nil
}

func (s *Server) publishDraft(k adminConfigKind, a *authCtx, r *http.Request) (map[string]any, *apiError) {
	var req struct {
		ExpectedRevision *int `json:"expected_revision"`
	}
	if r.ContentLength != 0 {
		if e := decodeJSON(r, &req); e != nil {
			return nil, e
		}
	}
	now := s.now()
	var out ConfigVersion
	var fields map[string]string
	err := s.repo.AdminMutate(func(st *adminState) error {
		vs := st.Configs[k.kind]
		d, i, ok := configCurrentDraft(vs)
		if !ok {
			return configErrNoDraft
		}
		if req.ExpectedRevision != nil && *req.ExpectedRevision != d.Revision {
			return configErrStaleRevision
		}
		// validate again: the rules may be stricter than when it was saved
		if _, f := k.validate(d.Data); len(f) > 0 {
			fields = f
			return configErrStaleRevision
		}
		for j := range vs {
			if vs[j].Status == "published" {
				vs[j].Status, vs[j].SupersededAt = "superseded", &now
			}
		}
		d.Status, d.PublishedBy, d.PublishedAt = "published", a.User.Email, &now
		vs[i] = d
		st.Configs[k.kind] = vs
		out = d
		return nil
	})
	switch {
	case len(fields) > 0:
		return nil, configValidationErr(fields)
	case errors.Is(err, configErrNoDraft):
		return nil, errf(http.StatusConflict, "no_draft", "there is no draft to publish")
	case errors.Is(err, configErrStaleRevision):
		return nil, errf(http.StatusConflict, "stale_revision", "the draft changed since you loaded it; reload before publishing")
	case err != nil:
		return nil, repoErr(err)
	}
	return configMeta(out), nil
}

func (s *Server) discardDraft(k adminConfigKind) *apiError {
	err := s.repo.AdminMutate(func(st *adminState) error {
		vs := st.Configs[k.kind]
		_, i, ok := configCurrentDraft(vs)
		if !ok {
			return configErrNoDraft
		}
		vs[i].Status = "discarded"
		st.Configs[k.kind] = vs
		return nil
	})
	if errors.Is(err, configErrNoDraft) {
		return errf(http.StatusConflict, "no_draft", "there is no draft to discard")
	}
	return repoErr(err)
}

// rollback publishes a new version with the data of version v (0 = built-in).
func (s *Server) rollbackTo(k adminConfigKind, a *authCtx, vstr string) (map[string]any, *apiError) {
	v, err := strconv.Atoi(vstr)
	if err != nil || v < 0 {
		return nil, errNotFoundAPI
	}
	now := s.now()
	var out ConfigVersion
	err = s.repo.AdminMutate(func(st *adminState) error {
		vs := st.Configs[k.kind]
		var data json.RawMessage
		if v == 0 {
			data = k.builtin()
		} else {
			if v > len(vs) || vs[v-1].Status == "draft" || vs[v-1].Status == "discarded" {
				return ErrNotFound
			}
			data = vs[v-1].Data
		}
		base := 0
		if p, ok := configLatestPublished(vs); ok {
			base = p.Version
		}
		for j := range vs {
			if vs[j].Status == "published" {
				vs[j].Status, vs[j].SupersededAt = "superseded", &now
			}
		}
		note := "Rollback to version " + strconv.Itoa(v)
		if v == 0 {
			note = "Rollback to the built-in default"
		}
		out = ConfigVersion{Kind: k.kind, Version: len(vs) + 1, Status: "published", Revision: 1, Data: data, BasedOn: base, RollbackOf: v,
			Note: note, CreatedBy: a.User.Email, CreatedAt: now, UpdatedBy: a.User.Email, UpdatedAt: now, PublishedBy: a.User.Email, PublishedAt: &now}
		// a pending draft stays a draft but is now based on an older version
		st.Configs[k.kind] = append(vs, out)
		return nil
	})
	if err != nil {
		return nil, repoErr(err)
	}
	return configMeta(out), nil
}

func (s *Server) configVersion(k adminConfigKind, vstr string) (map[string]any, *apiError) {
	v, err := strconv.Atoi(vstr)
	if err != nil || v < 0 {
		return nil, errNotFoundAPI
	}
	if v == 0 {
		return map[string]any{"version": 0, "status": "built-in", "data": json.RawMessage(k.builtin())}, nil
	}
	var out map[string]any
	_ = s.repo.AdminRead(func(st *adminState) {
		vs := st.Configs[k.kind]
		if v <= len(vs) {
			out = configMeta(vs[v-1])
			out["data"] = vs[v-1].Data
		}
	})
	if out == nil {
		return nil, errNotFoundAPI
	}
	return out, nil
}

// configHandlers registers the shared routes of one kind under base.
func (s *Server) configRoutes(rt *router, base, readCap, writeCap string, k adminConfigKind) {
	rt.addCap("GET", base, readCap, func(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
		st := s.configState(k)
		st["can_write"] = a.can(writeCap)
		writeJSON(w, http.StatusOK, st)
		return nil
	})
	rt.addCap("GET", base+"/versions/{id}", readCap, func(w http.ResponseWriter, r *http.Request, p params, a *authCtx) *apiError {
		m, e := s.configVersion(k, p["id"])
		if e != nil {
			return e
		}
		writeJSON(w, http.StatusOK, m)
		return nil
	})
	rt.addCap("PUT", base+"/draft", writeCap, func(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
		m, e := s.saveDraft(k, a, r)
		if e != nil {
			return e
		}
		writeJSON(w, http.StatusOK, m)
		return nil
	})
	rt.addCap("DELETE", base+"/draft", writeCap, func(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
		if e := s.discardDraft(k); e != nil {
			return e
		}
		w.WriteHeader(http.StatusNoContent)
		return nil
	})
	rt.addCap("POST", base+"/publish", writeCap, func(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
		m, e := s.publishDraft(k, a, r)
		if e != nil {
			return e
		}
		writeJSON(w, http.StatusOK, m)
		return nil
	})
	rt.addCap("POST", base+"/versions/{id}/rollback", writeCap, func(w http.ResponseWriter, r *http.Request, p params, a *authCtx) *apiError {
		m, e := s.rollbackTo(k, a, p["id"])
		if e != nil {
			return e
		}
		writeJSON(w, http.StatusCreated, m)
		return nil
	})
}
