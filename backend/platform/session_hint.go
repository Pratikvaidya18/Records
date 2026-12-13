// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

import (
	"net/http"
	"strings"
)

// Session hint cookie (staging retest f0cb905: the Help page logged a 401 on
// /api/v2/me).
//
// The SPA shell asks GET /api/v2/me on every full page load to learn whether
// someone is signed in. For a signed-out visitor that answer is 401, and the
// browser writes "Failed to load resource: the server responded with a status
// of 401" to the console although the page handles it. The session cookie is
// HttpOnly, so the page cannot know beforehand whether to ask.
//
// records_signed_in is a readable (not HttpOnly) hint with no secret in it:
// "1" while the browser holds a session cookie. It is set when a session
// starts, cleared when the session cookie is cleared, and refreshed on every
// SPA shell response from the session cookie the request carries, so sessions
// that started before this change get it too. The page skips the /me probe
// only when the hint says "0", which this server always sends with the shell;
// a shell served without it (the Vite dev server) keeps the old behaviour.

const sessionHintCookie = "records_signed_in"

func (s *Server) sessionHint(value string, maxAge int) *http.Cookie {
	return &http.Cookie{
		Name: sessionHintCookie, Value: value, Path: "/", MaxAge: maxAge,
		Secure: s.secureCookies(), SameSite: s.sameSiteMode(),
	}
}

func (s *Server) setSessionHint(w http.ResponseWriter, r *http.Request) {
	if c, err := r.Cookie(sessionCookie); err == nil && c.Value != "" {
		http.SetCookie(w, s.sessionHint("1", int(sessionTTL.Seconds())))
		return
	}
	http.SetCookie(w, s.sessionHint("0", 0))
}

// SessionHintShell refreshes the hint cookie on SPA shell responses (every
// GET/HEAD outside /api/, /assets/, /brand/ and /downloads/). A nil server
// leaves the handler unchanged.
func SessionHintShell(s *Server, next http.Handler) http.Handler {
	if s == nil {
		return next
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p := r.URL.Path
		if (r.Method == http.MethodGet || r.Method == http.MethodHead) && !strings.HasPrefix(p, "/api/") &&
			!strings.HasPrefix(p, "/assets/") && !strings.HasPrefix(p, "/brand/") && !strings.HasPrefix(p, "/downloads/") {
			s.setSessionHint(w, r)
		}
		next.ServeHTTP(w, r)
	})
}
