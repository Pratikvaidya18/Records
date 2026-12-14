package platform

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"net/mail"
	"os"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"golang.org/x/crypto/argon2"

	"interim-registers/internal/identity"
	"interim-registers/workforce"
)

const (
	sessionCookie   = "records_session"
	sessionTTL      = 12 * time.Hour
	minPasswordLen  = 10
	maxPasswordLen  = 256
	argonTime       = 2
	argonMemoryKiB  = 19 * 1024
	argonThreads    = 1
	argonKeyLen     = 32
	argonSaltLen    = 16
	trialBundleCap  = 3
	emailFailLimit  = 5
	ipFailLimit     = 20
	lockBase        = 30 * time.Second
	lockMax         = 15 * time.Minute
	limiterForgetAt = time.Hour
)

// ---------- password hashing (argon2id) ----------

func hashPassword(pw string) (string, error) {
	salt := make([]byte, argonSaltLen)
	if _, err := randRead(salt); err != nil {
		return "", err
	}
	key := argon2.IDKey([]byte(pw), salt, argonTime, argonMemoryKiB, argonThreads, argonKeyLen)
	return fmt.Sprintf("$argon2id$v=%d$m=%d,t=%d,p=%d$%s$%s", argon2.Version, argonMemoryKiB, argonTime, argonThreads,
		base64.RawStdEncoding.EncodeToString(salt), base64.RawStdEncoding.EncodeToString(key)), nil
}

func verifyPassword(encoded, pw string) bool {
	parts := strings.Split(encoded, "$")
	if len(parts) != 6 || parts[1] != "argon2id" {
		return false
	}
	var m, t uint32
	var p uint8
	if _, err := fmt.Sscanf(parts[3], "m=%d,t=%d,p=%d", &m, &t, &p); err != nil {
		return false
	}
	if m == 0 || m > 1<<20 || t == 0 || t > 10 || p == 0 {
		return false
	}
	salt, err1 := base64.RawStdEncoding.DecodeString(parts[4])
	want, err2 := base64.RawStdEncoding.DecodeString(parts[5])
	if err1 != nil || err2 != nil || len(want) == 0 || len(want) > 64 {
		return false
	}
	got := argon2.IDKey([]byte(pw), salt, t, m, p, uint32(len(want)))
	return subtle.ConstantTimeCompare(got, want) == 1
}

// ---------- login rate limiting ----------

// loginLimiter is the consecutive-failure lockout (per email+IP, per IP and
// for password resets). Its state lives in an identity.LimiterStore: the
// shared Postgres store (records.rate_limit) when the server has a database,
// so every replica sees the same failures, else an in-process store.
type loginLimiter struct {
	lock  identity.Lockout
	clock func() time.Time
}

func newLoginLimiter(store identity.LimiterStore, clock func() time.Time) *loginLimiter {
	if store == nil {
		store = identity.NewMemoryLimiterStore()
	}
	if clock == nil {
		clock = time.Now
	}
	return &loginLimiter{lock: identity.Lockout{Store: store, Kind: identity.KindLockout, Base: lockBase, Max: lockMax, Forget: limiterForgetAt}, clock: clock}
}

// blockedFor returns how long the key is still locked.
func (l *loginLimiter) blockedFor(keys ...string) time.Duration {
	return l.lock.BlockedFor(context.Background(), l.clock(), keys...)
}

func (l *loginLimiter) fail(key string, threshold int) {
	l.lock.Fail(context.Background(), l.clock(), key, threshold)
}

func (l *loginLimiter) success(key string) {
	l.lock.Success(context.Background(), key)
}

// ---------- sessions ----------

func hashSessionID(id string) string {
	h := sha256.Sum256([]byte("records-session:" + id))
	return hex.EncodeToString(h[:])
}

func (s *Server) startSession(w http.ResponseWriter, r *http.Request, u User) (Session, error) {
	id := randomToken(32)
	now := s.now()
	sess := Session{
		Hash:      hashSessionID(id),
		UserID:    u.ID,
		OrgID:     u.OrgID,
		CSRF:      randomToken(32),
		CreatedAt: now,
		ExpiresAt: now.Add(sessionTTL),
		PwGen:     u.PwGen,
	}
	sess.Device, sess.IPPrefix = s.sessionMetaFrom(r)
	if err := s.repo.PutSession(sess); err != nil {
		return Session{}, err
	}
	// The new session starts on the user's last chosen client and keeps its
	// own copy from here on, so another sign-in switching clients does not
	// move this one (entities.go applyWorkContext). Best effort.
	if last, err := s.repo.WorkContext(u.OrgID, u.ID); err == nil {
		last.OrgID, last.UserID, last.Session, last.UpdatedAt = u.OrgID, u.ID, sess.Hash, now
		_ = s.repo.PutWorkContext(last)
	}
	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookie,
		Value:    id,
		Path:     "/",
		Expires:  sess.ExpiresAt,
		MaxAge:   int(sessionTTL / time.Second),
		HttpOnly: true,
		Secure:   s.secureCookies(),
		SameSite: s.sameSiteMode(),
	})
	http.SetCookie(w, s.sessionHint("1", int(sessionTTL.Seconds())))
	return sess, nil
}

func (s *Server) clearCookie(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{
		Name: sessionCookie, Value: "", Path: "/", MaxAge: -1,
		HttpOnly: true, Secure: s.secureCookies(), SameSite: s.sameSiteMode(),
	})
	http.SetCookie(w, s.sessionHint("0", -1))
}

var errUnauth = &apiError{Status: http.StatusUnauthorized, Code: "unauthenticated", Msg: "sign in required"}

func (s *Server) authenticate(r *http.Request) (*authCtx, *apiError) {
	c, err := r.Cookie(sessionCookie)
	if err != nil || c.Value == "" || len(c.Value) > 128 {
		return nil, errUnauth
	}
	sess, err := s.repo.SessionByHash(hashSessionID(c.Value))
	if err != nil {
		return nil, errUnauth
	}
	if !sess.ExpiresAt.After(s.now()) {
		_ = s.repo.DeleteSession(sess.Hash)
		return nil, errUnauth
	}
	u, err := s.repo.UserByID(sess.UserID)
	if err != nil {
		return nil, errUnauth
	}
	if !u.PasswordChangedAt.IsZero() && sess.CreatedAt.Before(u.PasswordChangedAt) {
		_ = s.repo.DeleteSession(sess.Hash)
		return nil, errUnauth
	}
	if sess.PwGen != u.PwGen {
		_ = s.repo.DeleteSession(sess.Hash)
		return nil, errUnauth
	}
	if u, err = s.asTenantMember(u, sess.OrgID); err != nil { // phase 2 A: acting in another group (onboarding.go)
		return nil, errUnauth
	}
	o, err := s.repo.Org(sess.OrgID)
	if err != nil {
		return nil, errUnauth
	}
	s.touchSession(sess) // last seen for GET /auth/sessions (auth_sessions.go)
	a := newAuthCtx(u, o, sess)
	s.applyGrant(a)
	// A browser tab names its own client in X-Records-Client, so two tabs of
	// one session can work on different clients (entities.go).
	if h, ok := r.Header[http.CanonicalHeaderKey(clientHeader)]; ok && len(h) > 0 {
		// A malformed id names no client at all rather than falling back to
		// the session's client.
		v := strings.TrimSpace(h[0])
		if v != "" && !validID(v) {
			v = "(invalid)"
		}
		a.tabEntity, a.tabEntitySet = v, true
	}
	s.applyWorkContext(a) // phase 2 A: scope to the active entity (entities.go)
	return a, nil
}

// newAuthCtx resolves the caller's role. A user whose role is unknown gets
// no capabilities (every capability route answers 403).
func newAuthCtx(u User, o workforce.Org, sess Session) *authCtx {
	a := &authCtx{User: u, Org: orgView(o), Session: sess, caps: map[string]bool{}}
	if d, ok := effectiveRole(u, o.Kind); ok {
		a.Role = d
		for _, c := range d.Caps {
			a.caps[c] = true
		}
		if d.Scoped {
			a.LocationIDs = append([]string{}, u.LocationIDs...)
			if len(a.LocationIDs) == 0 {
				// A location user with no locations sees nothing rather
				// than everything.
				a.LocationIDs = []string{"(none)"}
			}
		}
	}
	return a
}

// ---------- views ----------

type userView struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	Email     string    `json:"email"`
	OrgID     string    `json:"org_id"`
	CreatedAt time.Time `json:"created_at"`
}

type orgView = workforce.Org

func viewUser(u User) userView {
	return userView{ID: u.ID, Name: u.Name, Email: u.Email, OrgID: u.OrgID, CreatedAt: u.CreatedAt}
}

// ---------- handlers ----------

type registerReq struct {
	Name     string `json:"name"`
	Email    string `json:"email"`
	Password string `json:"password"`
	OrgName  string `json:"org_name"`
	OrgKind  string `json:"org_kind"`
	// Consent is the required privacy-notice checkbox; NoticeVersion names
	// the notice shown (privacy_notice.go).
	Consent       bool   `json:"consent"`
	NoticeVersion string `json:"notice_version"`
}

// orgKinds are the kinds a public sign-up may create. The kind "platform"
// (the Records platform team, whose administrator is platform_admin) and
// "karma" are seeded, never self-service: a sign-up that could pick them
// would make its author a system administrator.
var orgKinds = []string{"company", "consultant", "contractor", "managed_service"}

// selfServiceRole reports whether a public sign-up may hold role: an
// organisation administrator of its own new org, never a platform, Karma
// or other cross-tenant role.
func selfServiceRole(role string) bool {
	switch role {
	case "company_admin", "consultant_admin", "contractor_admin":
		return true
	}
	return false
}

func normaliseEmail(e string) (string, bool) {
	e = strings.ToLower(strings.TrimSpace(e))
	if len(e) > 254 || e == "" {
		return "", false
	}
	a, err := mail.ParseAddress(e)
	if err != nil || a.Address != e || !strings.Contains(e[strings.LastIndex(e, "@")+1:], ".") {
		return "", false
	}
	return e, true
}

func cleanText(s string, max int) (string, bool) {
	s = strings.TrimSpace(s)
	if !utf8.ValidString(s) || utf8.RuneCountInString(s) > max {
		return "", false
	}
	for _, r := range s {
		if r < 0x20 || r == 0x7f {
			return "", false
		}
	}
	return s, true
}

func (s *Server) handleRegister(w http.ResponseWriter, r *http.Request, _ params, _ *authCtx) *apiError {
	var req registerReq
	if e := decodeJSON(r, &req); e != nil {
		return e
	}
	email, ok := normaliseEmail(req.Email)
	if !ok {
		return errf(http.StatusBadRequest, "invalid_email", "a valid email is required")
	}
	if e := requirePrivacyConsent(req.Consent, req.NoticeVersion); e != nil {
		return e
	}
	name, ok := cleanText(req.Name, 120)
	if !ok || name == "" {
		return errf(http.StatusBadRequest, "invalid_name", "name is required (max 120 characters)")
	}
	orgName, ok := cleanText(req.OrgName, 160)
	if !ok || orgName == "" {
		return errf(http.StatusBadRequest, "invalid_org_name", "org_name is required (max 160 characters)")
	}
	if req.OrgKind == "" {
		req.OrgKind = "company"
	}
	if !contains(orgKinds, req.OrgKind) {
		return errf(http.StatusBadRequest, "invalid_org_kind", "org_kind must be one of %s", strings.Join(orgKinds, ", "))
	}
	if utf8.RuneCountInString(req.Password) < minPasswordLen {
		return errf(http.StatusBadRequest, "weak_password", "password must be at least %d characters", minPasswordLen)
	}
	if len(req.Password) > maxPasswordLen {
		return errf(http.StatusBadRequest, "invalid_password", "password too long")
	}
	if _, err := s.repo.UserByEmail(email); err == nil {
		return errf(http.StatusConflict, "email_taken", "an account with this email already exists")
	}
	ph, err := hashPassword(req.Password)
	if err != nil {
		return errf(http.StatusInternalServerError, "internal", "could not hash password").withCause(err)
	}
	now := s.now()
	org := workforce.Org{ID: newID("org_"), Name: orgName, Kind: req.OrgKind, CreatedAt: now}
	// The role comes from the org kind only; nothing in the request body
	// can choose it.
	role := defaultAdminRole(org.Kind)
	if !selfServiceRole(role) {
		return errf(http.StatusBadRequest, "invalid_org_kind", "org_kind must be one of %s", strings.Join(orgKinds, ", "))
	}
	u := User{ID: newID("usr_"), OrgID: org.ID, Name: name, Email: email, PasswordHash: ph, CreatedAt: now, Role: role,
		Consents: []UserConsent{{Purpose: consentPurposeAccount, Law: "dpdp", GrantedAt: now, NoticeVersion: req.NoticeVersion}}}
	sub := Subscription{OrgID: org.ID, Status: "trial", TrialTier: workforce.TierFree, BundleLimit: s.trialAllowance(), CreatedAt: now} // phase 2: published pricing
	if err := s.repo.CreateAccount(u, org, sub); err != nil {
		if errors.Is(err, ErrConflict) {
			return errf(http.StatusConflict, "email_taken", "an account with this email already exists")
		}
		return repoErr(err)
	}
	sess, err := s.startSession(w, r, u)
	if err != nil {
		return repoErr(err)
	}
	s.queueLetter(org.ID, u, "email_welcome_v1", map[string]string{"org": org.Name, "link": alertsBaseURL() + "/records"})
	writeJSON(w, http.StatusCreated, map[string]any{"user": viewUser(u), "org": org, "csrf": sess.CSRF})
	return nil
}

func (s *Server) handleLogin(w http.ResponseWriter, r *http.Request, _ params, _ *authCtx) *apiError {
	var req struct {
		Email    string `json:"email"`
		Password string `json:"password"`
	}
	if e := decodeJSON(r, &req); e != nil {
		return e
	}
	email := strings.ToLower(strings.TrimSpace(req.Email))
	if len(email) > 254 || len(req.Password) > maxPasswordLen {
		return errf(http.StatusUnauthorized, "invalid_credentials", "invalid email or password")
	}
	// The per-account lock is keyed by email and client IP together, so a
	// third party cannot keep someone else's account locked from elsewhere;
	// the per-IP lock still bounds guessing across many accounts.
	if e := s.loginRateLimited(w, r, "login"); e != nil { // sliding window (auth_sessions.go)
		return e
	}
	ip := s.clientIP(r)
	emailKey, ipKey := "email:"+email+"|ip:"+ip, "ip:"+ip
	if d := s.limiter.blockedFor(emailKey, ipKey); d > 0 {
		w.Header().Set("Retry-After", strconv.Itoa(int(d.Seconds()+0.999)))
		return errf(http.StatusTooManyRequests, "rate_limited", "too many failed sign-in attempts; try again later")
	}
	u, err := s.repo.UserByEmail(email)
	hash := s.dummyHash
	if err == nil {
		hash = u.PasswordHash
	}
	ok := verifyPassword(hash, req.Password) // always run: uniform timing
	if err != nil || !ok {
		s.limiter.fail(emailKey, emailFailLimit)
		s.limiter.fail(ipKey, ipFailLimit)
		return errf(http.StatusUnauthorized, "invalid_credentials", "invalid email or password")
	}
	s.limiter.success(emailKey)
	now := s.now()
	u.LastLoginAt = &now
	// best effort: a failed timestamp does not block sign-in. With Postgres
	// it is one row update, not a document save (Phase 2 step 2 (e)2).
	if fs, ok := s.repo.(*FileStore); ok && fs.postgres() != nil {
		_ = fs.postgres().touchLastLogin(r.Context(), u.ID, now)
	} else {
		_ = s.repo.PutUser(u)
	}
	org, err := s.repo.Org(u.OrgID)
	if err != nil {
		return repoErr(err)
	}
	if u.MFAEnabled {
		writeJSON(w, http.StatusOK, map[string]any{"mfa_required": true, "token": s.mfaToken(u.ID)})
		return nil
	}
	sess, err := s.startSession(w, r, u)
	if err != nil {
		return repoErr(err)
	}
	journalLoginSession(s.repo, r.Context(), sess, u, org)
	writeJSON(w, http.StatusOK, s.loginView(sess, u, org))
	return nil
}

const resetTTL = 30 * time.Minute

func resetMailMode() string {
	if newSMTPNotifier(os.Getenv).Configured() {
		return "sent"
	}
	return "not_configured"
}

func resetLinkBase(r *http.Request) string {
	if b := strings.TrimRight(os.Getenv("RECORDS_PUBLIC_BASE_URL"), "/"); strings.HasPrefix(b, "https://") || strings.HasPrefix(b, "http://") {
		return b
	}
	host := r.Header.Get("X-Forwarded-Host")
	if host == "" {
		host = r.Host
	}
	if r.Header.Get("X-Forwarded-Proto") != "https" || !safePublicHost(host) {
		return ""
	}
	return "https://" + host
}

func safePublicHost(host string) bool {
	if host == "" || len(host) > 253 || strings.ContainsAny(host, " /\\@?#") {
		return false
	}
	for _, c := range host {
		if (c < 'a' || c > 'z') && (c < 'A' || c > 'Z') && (c < '0' || c > '9') && c != '.' && c != '-' && c != ':' {
			return false
		}
	}
	return true
}

// handleForgotPassword always answers the same way, whether or not the email is registered.
func (s *Server) handleForgotPassword(w http.ResponseWriter, r *http.Request, _ params, _ *authCtx) *apiError {
	var req struct {
		Email string `json:"email"`
	}
	if e := decodeJSON(r, &req); e != nil {
		return e
	}
	ip := s.clientIP(r)
	if d := s.limiter.blockedFor("reset:" + ip); d > 0 {
		w.Header().Set("Retry-After", strconv.Itoa(int(d.Seconds()+0.999)))
		return errf(http.StatusTooManyRequests, "rate_limited", "too many reset requests; try again later")
	}
	s.limiter.fail("reset:"+ip, emailFailLimit)
	email := strings.ToLower(strings.TrimSpace(req.Email))
	mode := resetMailMode()
	if len(email) > 254 || !strings.Contains(email, "@") {
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "mail": mode})
		return nil
	}
	secret := randomToken(32)
	_ = sha256Hex([]byte(secret)) // same work when the address is unknown
	u, err := s.repo.UserByEmail(email)
	if err == nil {
		u.ResetHash = sha256Hex([]byte(secret))
		u.ResetExpires = s.now().Add(resetTTL)
		if putErr := s.repo.PutUser(u); putErr == nil {
			link := ""
			if base := resetLinkBase(r); base != "" {
				link = base + "/records/reset-password?token=" + secret
			}
			s.queueLetter(u.OrgID, u, "email_password_reset_v1", map[string]string{"link": link})
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "mail": mode})
	return nil
}

func (s *Server) handleResetPassword(w http.ResponseWriter, r *http.Request, _ params, _ *authCtx) *apiError {
	var req struct {
		Token    string `json:"token"`
		Password string `json:"password"`
	}
	if e := decodeJSON(r, &req); e != nil {
		return e
	}
	ip := s.clientIP(r)
	if d := s.limiter.blockedFor("reset-try:" + ip); d > 0 {
		w.Header().Set("Retry-After", strconv.Itoa(int(d.Seconds()+0.999)))
		return errf(http.StatusTooManyRequests, "rate_limited", "too many reset attempts; try again later")
	}
	n := utf8.RuneCountInString(req.Password)
	if n < minPasswordLen || n > maxPasswordLen || len(req.Token) < 20 || len(req.Token) > 128 {
		s.limiter.fail("reset-try:"+ip, ipFailLimit)
		return errf(http.StatusBadRequest, "invalid_reset", "This reset link is not valid, or the password is too short.")
	}
	u, err := s.repo.UserByResetHash(sha256Hex([]byte(req.Token)))
	if err != nil || !u.ResetExpires.After(s.now()) {
		s.limiter.fail("reset-try:"+ip, ipFailLimit)
		if err == nil {
			u.ResetHash, u.ResetExpires = "", time.Time{}
			_ = s.repo.PutUser(u)
		}
		return errf(http.StatusBadRequest, "invalid_reset", "This reset link is not valid or has expired. Ask for a new one.")
	}
	ph, err := hashPassword(req.Password)
	if err != nil {
		return errf(http.StatusInternalServerError, "internal", "could not store the password").withCause(err)
	}
	now := s.now()
	u.PasswordHash = ph
	u.PwGen++
	u.PasswordChangedAt = now
	u.ResetHash, u.ResetExpires = "", time.Time{}
	if err := s.repo.PutUser(u); err != nil {
		return repoErr(err)
	}
	s.limiter.success("reset-try:" + ip)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
	return nil
}

func (s *Server) handleChangePassword(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	var req struct {
		Current  string `json:"current_password"`
		Password string `json:"password"`
	}
	if e := decodeJSON(r, &req); e != nil {
		return e
	}
	if a == nil {
		return errf(http.StatusUnauthorized, "not_signed_in", "sign in to change the password")
	}
	n := utf8.RuneCountInString(req.Password)
	if n < minPasswordLen || n > maxPasswordLen {
		return errf(http.StatusBadRequest, "weak_password", "password must be at least %d characters", minPasswordLen)
	}
	if !verifyPassword(a.User.PasswordHash, req.Current) {
		return errf(http.StatusUnauthorized, "invalid_password", "the current password is not correct")
	}
	ph, err := hashPassword(req.Password)
	if err != nil {
		return errf(http.StatusInternalServerError, "internal", "could not store the password").withCause(err)
	}
	u := a.User
	now := s.now()
	u.PasswordHash = ph
	u.PwGen++
	u.PasswordChangedAt = now
	if err := s.repo.PutUser(u); err != nil {
		return repoErr(err)
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
	return nil
}

func (s *Server) handleLogout(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	if a != nil {
		if err := s.repo.DeleteSession(a.Session.Hash); err != nil {
			return repoErr(err)
		}
	}
	s.clearCookie(w)
	w.WriteHeader(http.StatusNoContent)
	return nil
}

// loginView matches /me so the page knows the role at once, not after a second call.
func (s *Server) loginView(sess Session, u User, org workforce.Org) map[string]any {
	a := newAuthCtx(u, org, sess)
	capsList := make([]string, 0, len(a.caps))
	for c := range a.caps {
		capsList = append(capsList, c)
	}
	sort.Strings(capsList)
	loc := a.LocationIDs
	if loc == nil {
		loc = []string{}
	}
	kind := org.Kind
	if kind == "" {
		kind = "company"
	}
	return map[string]any{"user": viewUser(u), "org": org, "csrf": sess.CSRF,
		"role": a.Role.ID, "role_label": a.Role.Label, "workspace": a.Role.Workspace, "org_kind": kind,
		"capabilities": capsList, "location_ids": loc, "mfa_enabled": u.MFAEnabled}
}

func (s *Server) handleMe(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	sub, err := s.subscriptionView(a.Org.ID)
	if err != nil {
		return repoErr(err)
	}
	capsList := make([]string, 0, len(a.caps))
	for c := range a.caps {
		capsList = append(capsList, c)
	}
	sort.Strings(capsList)
	loc := a.roleLocs // the role's own scope, not the work context's
	if loc == nil {
		loc = []string{}
	}
	kind := a.Org.Kind
	if kind == "" {
		kind = "company"
	}
	writeJSON(w, http.StatusOK, map[string]any{"user": viewUser(a.User), "org": a.Org, "csrf": a.Session.CSRF, "subscription": sub,
		"role": a.Role.ID, "role_label": a.Role.Label, "workspace": a.Role.Workspace, "org_kind": kind,
		"capabilities": capsList, "location_ids": loc, "acting": a.actingView()})
	return nil
}
