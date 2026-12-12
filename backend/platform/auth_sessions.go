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
	"crypto/sha256"
	"encoding/hex"
	"net"
	"net/http"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	defaultLoginRateMax    = 100
	defaultLoginRateWindow = 5 * time.Minute
	sessionSeenEvery       = time.Minute // last-seen granularity
)

// ---------- sliding-window rate limit ----------

type rateWindow struct {
	mu    sync.Mutex
	hits  map[string][]time.Time
	max   int
	win   time.Duration
	clock func() time.Time
}

func newRateWindow(max int, win time.Duration, clock func() time.Time) *rateWindow {
	return &rateWindow{hits: map[string][]time.Time{}, max: max, win: win, clock: clock}
}

// allow records an attempt for key and reports whether it is within the
// limit; when it is not, retry is how long until the oldest attempt in the
// window drops out. A refused attempt is not counted.
func (w *rateWindow) allow(key string) (ok bool, retry time.Duration) {
	if w == nil || w.max <= 0 || w.win <= 0 {
		return true, 0
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	now := w.clock()
	cut := now.Add(-w.win)
	for k, ts := range w.hits { // forget idle keys
		if len(ts) > 0 && !ts[len(ts)-1].After(cut) {
			delete(w.hits, k)
		}
	}
	ts := w.hits[key]
	i := 0
	for i < len(ts) && !ts[i].After(cut) {
		i++
	}
	ts = ts[i:]
	if len(ts) >= w.max {
		w.hits[key] = ts
		d := ts[0].Add(w.win).Sub(now)
		if d < time.Second {
			d = time.Second
		}
		return false, d
	}
	w.hits[key] = append(ts, now)
	return true, 0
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
	v := strings.ToLower(strings.TrimSpace(getenv("RECORDS_LOGIN_RATE_LIMIT")))
	switch v {
	case "":
		return defaultLoginRateMax, defaultLoginRateWindow
	case "off", "0", "false", "none":
		return 0, defaultLoginRateWindow
	}
	n, w, ok := strings.Cut(v, "/")
	max, err := strconv.Atoi(strings.TrimSpace(n))
	if err != nil || max < 0 {
		return defaultLoginRateMax, defaultLoginRateWindow
	}
	win := defaultLoginRateWindow
	if ok {
		if d, err := time.ParseDuration(strings.TrimSpace(w)); err == nil && d > 0 {
			win = d
		}
	}
	return max, win
}

func (s *Server) loginRate() *rateWindow {
	s.sessMeta.once.Do(func() {
		max, win := loginRateConfig(s.cfg, os.Getenv)
		s.sessMeta.rate = newRateWindow(max, win, s.cfg.Clock)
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
	defer h.mu.Unlock()
	if h.seen == nil {
		h.seen = map[string]seenEntry{}
	}
	if e, ok := h.seen[sess.Hash]; ok && now.Sub(e.at) < sessionSeenEvery {
		return
	}
	h.seen[sess.Hash] = seenEntry{user: sess.UserID, at: now}
}

func (s *Server) lastSeen(sess Session) time.Time {
	h := &s.sessMeta
	h.mu.Lock()
	defer h.mu.Unlock()
	if e, ok := h.seen[sess.Hash]; ok {
		return e.at
	}
	return sess.CreatedAt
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
func deviceSummary(ua string) string {
	ua = strings.ToLower(ua)
	if strings.TrimSpace(ua) == "" {
		return "Unknown device"
	}
	browser := "Other browser"
	switch {
	case strings.Contains(ua, "edg/"):
		browser = "Edge"
	case strings.Contains(ua, "opr/") || strings.Contains(ua, "opera"):
		browser = "Opera"
	case strings.Contains(ua, "firefox/"):
		browser = "Firefox"
	case strings.Contains(ua, "chrome/") || strings.Contains(ua, "crios/"):
		browser = "Chrome"
	case strings.Contains(ua, "safari/"):
		browser = "Safari"
	case strings.Contains(ua, "curl/") || strings.Contains(ua, "python") || strings.Contains(ua, "go-http-client") || strings.Contains(ua, "playwright") || strings.Contains(ua, "headless"):
		browser = "Script or automated client"
	}
	osName := "unknown system"
	switch {
	case strings.Contains(ua, "android"):
		osName = "Android"
	case strings.Contains(ua, "iphone") || strings.Contains(ua, "ipad"):
		osName = "iOS"
	case strings.Contains(ua, "windows"):
		osName = "Windows"
	case strings.Contains(ua, "mac os") || strings.Contains(ua, "macintosh"):
		osName = "macOS"
	case strings.Contains(ua, "linux"):
		osName = "Linux"
	}
	return browser + " on " + osName
}

// maskIP keeps the network part only: IPv4 /24, IPv6 /48.
func maskIP(ip string) string {
	p := net.ParseIP(strings.TrimSpace(ip))
	if p == nil {
		return ""
	}
	if v4 := p.To4(); v4 != nil {
		return strconv.Itoa(int(v4[0])) + "." + strconv.Itoa(int(v4[1])) + "." + strconv.Itoa(int(v4[2])) + ".x"
	}
	return p.Mask(net.CIDRMask(48, 128)).String() + "/48"
}

func (s *Server) sessionMetaFrom(r *http.Request) (device, ipPrefix string) {
	if r == nil {
		return "", ""
	}
	return deviceSummary(r.UserAgent()), maskIP(s.clientIP(r))
}

// sessionRef is the opaque public name of a session.
func sessionRef(hash string) string {
	h := sha256.Sum256([]byte("records-session-ref:" + hash))
	return "ses_" + hex.EncodeToString(h[:8])
}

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
	for _, x := range list {
		dev := x.Device
		if dev == "" {
			dev = "Unknown device"
		}
		out = append(out, sessionView{ID: sessionRef(x.Hash), Current: x.Hash == current, OrgID: x.OrgID, CreatedAt: x.CreatedAt,
			LastSeen: s.lastSeen(x), ExpiresAt: x.ExpiresAt, Device: dev, IPPrefix: x.IPPrefix})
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
