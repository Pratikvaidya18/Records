// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"regexp"
)

// The classic mapping workspace (frontend/src/App.vue and the components it
// embeds) still talks to the legacy /api/* handlers in package main, which
// partition their data by a client_id request parameter. LegacyGate puts
// those handlers behind the platform sign-in and replaces client_id with a
// key derived from the signed-in organisation and its active client, so a
// browser can no longer name another organisation's partition.
//
// Rules:
//   - /api/health stays open (deploy and uptime checks).
//   - GET /api/session-client answers {"client_id": key} so the classic
//     workspace can show and send the key it is bound to.
//   - every other path needs a valid session (401 otherwise); reads need
//     mapping.read, writes need source.write; read-only support grants
//     cannot write; a consultant desk with no client chosen gets 409
//     client_required, as on the v2 API.
//   - a write that the browser marks cross-site is refused (the session
//     cookie is SameSite=Strict as well).
//   - the query parameter client_id is set to the key on every request
//     (overwriting whatever the browser sent); the two multipart handlers
//     that read client_id from the form body use LegacyClient(r) first.

type legacyClientKey struct{}

var legacyKeyRE = regexp.MustCompile(`^[A-Za-z0-9_-]{1,64}$`)

// LegacyClient is the client key LegacyGate bound to this request ("" when
// the request did not pass through the gate).
func LegacyClient(r *http.Request) string {
	v, _ := r.Context().Value(legacyClientKey{}).(string)
	return v
}

// legacyClientFor is the partition key of the caller's organisation and
// active (or default) client.
func (s *Server) legacyClientFor(a *authCtx) string {
	key := a.Org.ID
	if ent := s.contextEntityID(a); ent != "" {
		key += "--" + ent
	}
	if !legacyKeyRE.MatchString(key) {
		sum := sha256.Sum256([]byte(key))
		key = "c-" + hex.EncodeToString(sum[:])[:40]
	}
	return key
}

// LegacyGate wraps the legacy /api/* handler.
func (s *Server) LegacyGate(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/health" || r.Method == http.MethodOptions {
			next.ServeHTTP(w, r)
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		a, e := s.authenticateActing(r)
		if e != nil {
			writeErr(w, e)
			return
		}
		write := isMutating(r.Method)
		need := "mapping.read"
		if write {
			need = "source.write"
		}
		if !a.can(need) {
			writeErr(w, errForbidden(need))
			return
		}
		if e := a.grantGate(r.Method); e != nil {
			writeErr(w, e)
			return
		}
		if e := legacyTemplateWriteGate(r, a); e != nil { // Register Editor D1 (editor_access.go)
			writeErr(w, e)
			return
		}
		if e := s.contextGate("source.write", a); e != nil {
			writeErr(w, e)
			return
		}
		if write && r.Header.Get("Sec-Fetch-Site") == "cross-site" {
			writeErr(w, errf(http.StatusForbidden, "cross_site", "cross-site request refused"))
			return
		}
		client := s.legacyClientFor(a)
		if r.URL.Path == "/api/session-client" {
			if r.Method != http.MethodGet {
				writeErr(w, errf(http.StatusMethodNotAllowed, "method_not_allowed", "use GET"))
				return
			}
			writeJSON(w, http.StatusOK, map[string]any{"client_id": client, "org_id": a.Org.ID, "entity_id": s.contextEntityID(a)})
			return
		}
		r2 := r.WithContext(context.WithValue(r.Context(), legacyClientKey{}, client))
		u := *r.URL
		q := u.Query()
		q.Set("client_id", client)
		u.RawQuery = q.Encode()
		r2.URL = &u
		r2.RequestURI = u.RequestURI()
		next.ServeHTTP(w, r2)
	})
}
