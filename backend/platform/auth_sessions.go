// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

// Session management, revocation and sign-in rate limiting (Layer 1,
// security and DPDP).
//
//   - GET  /auth/sessions             the caller's own active sessions: when
//     each started and was last seen, a device summary ("Chrome on Windows")
//     and a masked network ("203.0.113.x"). A session is named by an opaque
//     reference derived from its hash; neither the cookie value nor the hash
//     is ever returned.
//   - POST /auth/sessions/revoke-all  signs out the caller's other sessions,
//     or every session including this one with {"include_current": true}.
//   - POST /admin/users/{id}/revoke-sessions  a holder of security.manage
//     (never under a support grant) signs a user out everywhere.
//
// Every revocation is written to the hash-chained audit log
// (admin_audit.go) of the user's organisation.
//
// Sign-in rate limiting: on top of the consecutive-failure lockout in
// auth.go (per email+IP and per IP), every sign-in attempt from one client
// IP counts in a sliding window. Past the limit the server answers 429
// Too Many Requests with Retry-After. The limit is RECORDS_LOGIN_RATE_LIMIT
// ("attempts/window", e.g. "100/5m"; "off" or "0" disables it), or
// Config.LoginRateMax / Config.LoginRateWindow, default 100 per 5 minutes.

import (
	"context"
	"net/http"
	"os"
	"strconv"
	"sync"
	"time"

	"interim-registers/internal/identity"
)

const (
	defaultLoginRateMax    = 100
	defaultLoginRateWindow = 5 * time.Minute
	sessionSeenEvery       = time.Minute // last-seen granularity
)

// ---------- sliding-window rate limit ----------

// rateWindow is the sign-in sliding window. Its state lives in an
// identity.LimiterStore, shared between replicas when Postgres is configured.
type rateWindow struct {
	store identity.LimiterStore
	max   int
	win   time.Duration
	clock func() time.Time
}

// newRateWindow is a window on its own in-process store.
func newRateWindow(max int, win time.Duration, clock func() time.Time) *rateWindow {
	return newStoreRateWindow(identity.NewMemoryLimiterStore(), max, win, clock)
}

func newStoreRateWindow(store identity.LimiterStore, max int, win time.Duration, clock func() time.Time) *rateWindow {
	if clock == nil {
		clock = time.Now
	}
	if store == nil {
		store = identity.NewMemoryLimiterStore()
	}
	return &rateWindow{store: store, max: max, win: win, clock: clock}
}

// allow records an attempt for key and reports whether it is within the
// limit; when it is not, retry is how long until the oldest attempt in the
// window drops out. A refused attempt is not counted.
func (w *rateWindow) allow(key string) (ok bool, retry time.Duration) {
	if w == nil {
		return true, 0
	}
	return identity.SlidingAllow(context.Background(), w.store, identity.KindLoginWindow, key, w.max, w.win, w.clock().UTC())
}

// loginRateConfig resolves the sliding-window limit: Config first, then
// RECORDS_LOGIN_RATE_LIMIT, then the default. max <= 0 disables it.
func loginRateConfig(cfg Config, getenv func(string) string) (int, time.Duration) {
	if cfg.LoginRateMax != 0 || cfg.LoginRateWindow != 0 {
		win := cfg.LoginRateWindow
		if win <= 0 {
			win = defaultLoginRateWindow
		}
		return cfg.LoginRateMax, win
	}
	return identity.ParseRateLimit(getenv("RECORDS_LOGIN_RATE_LIMIT"), defaultLoginRateMax, defaultLoginRateWindow)
}

func (s *Server) loginRate() *rateWindow {
	s.sessMeta.once.Do(func() {
		max, win := loginRateConfig(s.cfg, os.Getenv)
		s.sessMeta.rate = newStoreRateWindow(s.limits, max, win, s.cfg.Clock)
	})
	return s.sessMeta.rate
}

// loginRateLimited counts a sign-in attempt from the request's client IP and
// answers 429 with Retry-After when the window is full.
func (s *Server) loginRateLimited(w http.ResponseWriter, r *http.Request, kind string) *apiError {
	ok, retry := s.loginRate().allow(kind + "|ip:" + s.clientIP(r))
	if ok {
		return nil
	}
	w.Header().Set("Retry-After", strconv.Itoa(int(retry.Seconds()+0.999)))
	return errf(http.StatusTooManyRequests, "rate_limited", "too many sign-in attempts from this network; try again later")
}

// ---------- session metadata ----------

type sessionMetaHolder struct {
	once sync.Once
	rate *rateWindow
	mu   sync.Mutex
	seen map[string]seenEntry // session hash -> last request (in memory only)
}

type seenEntry struct {
	user string
	at   time.Time
}

// touchSession notes that the session was used now, at minute granularity.
func (s *Server) touchSession(sess Session) {
	h := &s.sessMeta
	now := s.now()
	h.mu.Lock()
	if h.seen == nil {
		h.seen = map[string]seenEntry{}
	}
	if e, ok := h.seen[sess.Hash]; ok && now.Sub(e.at) < sessionSeenEvery {
		h.mu.Unlock()
		return
	}
	h.seen[sess.Hash] = seenEntry{user: sess.UserID, at: now}
	h.mu.Unlock()
	// Durable copy (user_session.last_seen_at) so it survives restarts and
	// agrees between replicas; written at most once per sessionSeenEvery.
	if f, ok := s.repo.(*FileStore); ok {
		f.touchSessionSeen(sess, now)
	}
}

// lastSeen is the later of this process's note and the stored
// user_session.last_seen_at (durable), else when the session started.
func (s *Server) lastSeen(sess Session, stored map[string]time.Time) time.Time {
	h := &s.sessMeta
	h.mu.Lock()
	e, ok := h.seen[sess.Hash]
	h.mu.Unlock()
	at := sess.CreatedAt
	if ok && e.at.After(at) {
		at = e.at
	}
	if t, ok := stored[sess.Hash]; ok && t.After(at) {
		at = t
	}
	return at
}

// forgetSeenOf drops the user's last-seen entries of sessions that no longer exist.
func (s *Server) forgetSeenOf(userID string) {
	live := map[string]bool{}
	if list, err := s.repo.ListUserSessions(userID); err == nil {
		for _, x := range list {
			live[x.Hash] = true
		}
	}
	h := &s.sessMeta
	h.mu.Lock()
	defer h.mu.Unlock()
	for k, e := range h.seen {
		if e.user == userID && !live[k] {
			delete(h.seen, k)
		}
	}
}

// deviceSummary reduces a user agent to "<browser> on <system>".
func deviceSummary(ua string) string { return identity.DeviceSummary(ua) }

// maskIP keeps the network part only: IPv4 /24, IPv6 /48.
func maskIP(ip string) string { return identity.MaskIP(ip) }

func (s *Server) sessionMetaFrom(r *http.Request) (device, ipPrefix string) {
	if r == nil {
		return "", ""
	}
	return deviceSummary(r.UserAgent()), maskIP(s.clientIP(r))
}

// sessionRef is the opaque public name of a session.
func sessionRef(hash string) string { return identity.SessionRef(hash) }

type sessionView struct {
	ID        string    `json:"id"`
	Current   bool      `json:"current"`
	OrgID     string    `json:"org_id"`
	CreatedAt time.Time `json:"created_at"`
	LastSeen  time.Time `json:"last_seen_at"`
	ExpiresAt time.Time `json:"expires_at"`
	Device    string    `json:"device"`
	IPPrefix  string    `json:"ip_prefix"`
}

func (s *Server) viewSessions(list []Session, current string) []sessionView {
	out := make([]sessionView, 0, len(list))
	var stored map[string]time.Time
	if f, ok := s.repo.(*FileStore); ok {
		stored = f.sessionsSeen(list)
	}
	for _, x := range list {
		dev := x.Device
		if dev == "" {
			dev = "Unknown device"
		}
		out = append(out, sessionView{ID: sessionRef(x.Hash), Current: x.Hash == current, OrgID: x.OrgID, CreatedAt: x.CreatedAt,
			LastSeen: s.lastSeen(x, stored), ExpiresAt: x.ExpiresAt, Device: dev, IPPrefix: x.IPPrefix})
	}
	return out
}

// auditBy writes an explicit, named audit event for the caller.
func (s *Server) auditBy(a *authCtx, orgID, action, subject, detail string, r *http.Request) {
	e := AuditEntry{Time: s.now(), RequestID: newID("req_"), OrgID: orgID, ActorID: a.User.ID, ActorEmail: a.User.Email,
		ActorRole: a.Role.ID, ActorOrgID: a.User.OrgID, Method: r.Method, Route: r.URL.Path, Action: action,
		SubjectID: subject, Detail: truncate(detail, 300), Status: http.StatusOK}
	s.writeAudit(e)
	if a.User.OrgID != "" && a.User.OrgID != orgID {
		e.OrgID = a.User.OrgID // the actor's own org sees it too
		s.writeAudit(e)
	}
}

// ---------- handlers ----------

func (s *Server) registerSessionRoutes(rt *router) {
	rt.addCap("GET", "/auth/sessions", "workspace.read", s.handleListSessions)
	rt.addCap("POST", "/auth/sessions/revoke-all", "workspace.read", s.handleRevokeAllSessions)
	rt.addCap("POST", "/admin/users/{id}/revoke-sessions", "security.manage", s.handleAdminRevokeSessions)
}

// GET /auth/sessions
func (s *Server) handleListSessions(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	list, err := s.repo.ListUserSessions(a.User.ID)
	if err != nil {
		return repoErr(err)
	}
	writeJSON(w, http.StatusOK, map[string]any{"sessions": s.viewSessions(list, a.Session.Hash), "session_ttl_hours": int(sessionTTL / time.Hour)})
	return nil
}

// POST /auth/sessions/revoke-all {include_current?: bool}
func (s *Server) handleRevokeAllSessions(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	var req struct {
		IncludeCurrent bool `json:"include_current"`
	}
	if r.ContentLength != 0 {
		if e := decodeJSON(r, &req); e != nil {
			return e
		}
	}
	if a.Grant != nil {
		return errf(http.StatusForbidden, "forbidden", "sessions cannot be revoked under a support grant")
	}
	keep := a.Session.Hash
	if req.IncludeCurrent {
		keep = ""
	}
	n, err := s.repo.DeleteUserSessions(a.User.ID, keep)
	if err != nil {
		return repoErr(err)
	}
	s.forgetSeenOf(a.User.ID)
	detail := "signed out " + strconv.Itoa(n) + " other session(s)"
	if req.IncludeCurrent {
		detail = "signed out " + strconv.Itoa(n) + " session(s) including this one"
		s.clearCookie(w)
	}
	s.auditBy(a, a.User.OrgID, "auth.sessions_revoked", a.User.ID, detail, r)
	writeJSON(w, http.StatusOK, map[string]any{"revoked": n, "signed_out": req.IncludeCurrent})
	return nil
}

// POST /admin/users/{id}/revoke-sessions
func (s *Server) handleAdminRevokeSessions(w http.ResponseWriter, r *http.Request, p params, a *authCtx) *apiError {
	if e := securityManageOnly(a); e != nil {
		return e
	}
	id := p["id"]
	if !validID(id) {
		return errNotFoundAPI
	}
	u, err := s.repo.UserByID(id)
	if err != nil {
		return errNotFoundAPI
	}
	keep := ""
	if u.ID == a.User.ID {
		keep = a.Session.Hash // an administrator revoking their own sessions keeps this one
	}
	n, err := s.repo.DeleteUserSessions(u.ID, keep)
	if err != nil {
		return repoErr(err)
	}
	s.forgetSeenOf(u.ID)
	s.auditBy(a, u.OrgID, "auth.sessions_revoked_by_admin", u.ID, "signed out "+strconv.Itoa(n)+" session(s) of "+u.Email+" by "+a.User.Email, r)
	writeJSON(w, http.StatusOK, map[string]any{"user_id": u.ID, "revoked": n})
	return nil
}
