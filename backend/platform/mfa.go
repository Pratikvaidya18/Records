// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

// Two-factor sign-in (workstream K; GAPS SC-014). A user enrols an
// authenticator app (TOTP, RFC 6238) by QR code or by typing the key, and
// gets ten one-time recovery codes. Once enrolled, sign-in asks for a code
// after the password: a TOTP code, a recovery code, or a one-time code sent
// by email or SMS through the configured providers (providers.go).
//
// Policy (settings, per organisation, sensitive): security.mfa_policy is
// required_for_sensitive (default: approvers, administrators and anyone
// holding a capability in mfaSensitiveCaps), required_for_all or optional.
// security.mfa_enforce_unenrolled decides whether a required user who has
// not enrolled yet may still work (false: they are asked to enrol on every
// screen) or may only enrol (true). Enrolled users always need the second
// factor. Attempts are rate limited per user and per IP like passwords, and
// every enrolment, reset, recovery-code use and failure is audited.

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

// mfaSensitiveCaps are capabilities whose holders need a second factor
// under the default policy.
var mfaSensitiveCaps = []string{"approval.decide", "access.manage", "settings.write", "settings.approve", "release.publish", "release.check",
	"release.review", "billing.manage_platform", "privacy.manage", "support.access", "pricing.write", "operations.manage", "content.write", "tours.write"}

const (
	mfaChallengeTTL   = 5 * time.Minute
	mfaMaxAttempts    = 5
	mfaMaxOTPSends    = 3
	mfaRecoveryCount  = 10
	mfaIssuerFallback = "ComplyMgmt Records"
)

func init() {
	n := len(settingDefs)
	settingDefs = append(settingDefs,
		settingDef{Key: "security.mfa_policy", Area: "Security", Label: "Two-factor sign-in policy",
			Description: "Who must use a second factor at sign-in: required_for_sensitive (approvers, administrators and holders of sensitive capabilities), required_for_all, or optional.",
			Kind:        settingKindEditable, Class: "org_preference", Type: "enum", Options: []string{"required_for_sensitive", "required_for_all", "optional"},
			Default: func() any { return "required_for_sensitive" }, Cap: settingsEditCap, OrgCap: "access.manage", Scopes: settingsAllScopes, Sensitive: true,
			ReadBy: "platform/mfa.go mfaRequired (sign-in and the enrolment prompt)"},
		settingDef{Key: "security.mfa_enforce_unenrolled", Area: "Security", Label: "Block required users until they enrol",
			Description: "Off: a required user who has not enrolled yet is asked to enrol on every screen. On: they can only enrol until they do. Enrolled users always need the second factor.",
			Kind:        settingKindEditable, Class: "org_preference", Type: "bool", Default: func() any { return false },
			Cap: settingsEditCap, OrgCap: "access.manage", Scopes: settingsAllScopes, Sensitive: true, ReadBy: "platform/mfa.go mfaGate"},
	)
	for i := n; i < len(settingDefs); i++ {
		settingByKey[settingDefs[i].Key] = &settingDefs[i]
	}
}

// ---------- storage ----------

// MFARecord is one user's second factor. The TOTP secret is needed to
// verify codes, so it is stored (encryption at rest arrives with the
// PostgreSQL store, ENGINEERING_STANDARDS §5); recovery codes are hashes.
type MFARecord struct {
	UserID     string     `json:"user_id"`
	OrgID      string     `json:"org_id"`
	Secret     string     `json:"secret,omitempty"`
	Pending    string     `json:"pending,omitempty"`
	Enrolled   bool       `json:"enrolled"`
	EnrolledAt *time.Time `json:"enrolled_at,omitempty"`
	LastStep   int64      `json:"last_step"`
	Recovery   []string   `json:"recovery"`
}

type mfaFileStore struct {
	mu     sync.Mutex
	path   string
	loaded bool
	recs   map[string]MFARecord
}

var mfaStores sync.Map // DataDir → *mfaFileStore

func (s *Server) mfaStore() *mfaFileStore {
	v, _ := mfaStores.LoadOrStore(s.cfg.DataDir, &mfaFileStore{path: filepath.Join(s.cfg.DataDir, "settings", "mfa.json")})
	return v.(*mfaFileStore)
}

func (m *mfaFileStore) load() {
	if m.loaded {
		return
	}
	m.loaded, m.recs = true, map[string]MFARecord{}
	if b, err := readDoc(m.path); err == nil {
		_ = json.Unmarshal(b, &m.recs)
	}
}

func (m *mfaFileStore) get(userID string) (MFARecord, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.load()
	r, ok := m.recs[userID]
	return r, ok
}

func (m *mfaFileStore) update(userID string, fn func(r *MFARecord) error) (MFARecord, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.load()
	r := m.recs[userID]
	r.UserID = userID
	if err := fn(&r); err != nil {
		return r, err
	}
	next := make(map[string]MFARecord, len(m.recs)+1)
	for k, v := range m.recs {
		next[k] = v
	}
	next[userID] = r
	b, err := json.MarshalIndent(next, "", " ")
	if err != nil {
		return r, err
	}
	if err := os.MkdirAll(filepath.Dir(m.path), 0o700); err != nil {
		return r, fmt.Errorf("create mfa directory: %w", err)
	}
	if err := writeDoc(m.path, b); err != nil {
		return r, fmt.Errorf("write mfa: %w", err)
	}
	m.recs = next
	return r, nil
}

// ---------- policy ----------

func (s *Server) mfaRequired(u User) bool {
	org, err := s.repo.Org(u.OrgID)
	if err != nil {
		return false
	}
	var policy string
	s.settingDecode(u.OrgID, "security.mfa_policy", &policy)
	switch policy {
	case "optional":
		return false
	case "required_for_all":
		return true
	}
	role, ok := effectiveRole(u, org.Kind)
	if !ok {
		return false
	}
	if role.Admin {
		return true
	}
	for _, c := range mfaSensitiveCaps {
		if contains(role.Caps, c) {
			return true
		}
	}
	return false
}

func (s *Server) mfaEnrolled(userID string) bool {
	r, ok := s.mfaStore().get(userID)
	return ok && r.Enrolled
}

// mfaGate refuses work to a required, unenrolled user when the policy
// blocks them; enrolment, sign-out and /me stay open.
func (s *Server) mfaGate(rte *route, a *authCtx) *apiError {
	if a == nil || !rte.auth {
		return nil
	}
	if len(rte.segs) > 0 && (rte.segs[0] == "auth" || rte.segs[0] == "me") {
		return nil
	}
	var enforce bool
	s.settingDecode(a.User.OrgID, "security.mfa_enforce_unenrolled", &enforce)
	if !enforce || s.mfaEnrolled(a.User.ID) || !s.mfaRequired(a.User) {
		return nil
	}
	return &apiError{Status: http.StatusForbidden, Code: "mfa_enrolment_required", Msg: "set up two-factor sign-in before continuing (Account → Two-factor sign-in)"}
}

// ---------- sign-in challenge ----------

type mfaChallenge struct {
	ID        string
	UserID    string
	Expires   time.Time
	Attempts  int
	OTPHash   string
	OTPExpire time.Time
	OTPSends  int
}

var mfaChallenges sync.Map // *Server → *sync.Map[id]*mfaChallenge

func (s *Server) mfaChallenges() *sync.Map {
	v, _ := mfaChallenges.LoadOrStore(s, &sync.Map{})
	return v.(*sync.Map)
}

func mfaRandomHex(n int) string {
	b := make([]byte, n)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

// mfaLoginStep runs after a correct password: an enrolled user gets a
// challenge instead of a session. It reports whether it answered.
func (s *Server) mfaLoginStep(w http.ResponseWriter, u User) bool {
	if !s.mfaEnrolled(u.ID) {
		return false
	}
	ch := &mfaChallenge{ID: mfaRandomHex(24), UserID: u.ID, Expires: s.now().Add(mfaChallengeTTL)}
	s.mfaChallenges().Store(ch.ID, ch)
	writeJSON(w, http.StatusOK, map[string]any{"mfa_required": true, "challenge": ch.ID, "methods": s.mfaMethods(u), "expires_in": int(mfaChallengeTTL.Seconds())})
	return true
}

// mfaMethods lists what the user can answer a challenge with.
func (s *Server) mfaMethods(u User) []string {
	m := []string{"totp", "recovery"}
	if n := s.alertsNotifiers()["email"]; n != nil && n.Configured() {
		m = append(m, "email_otp")
	}
	if s.smsNotifier().Configured() && s.alertsPrefs(u.OrgID, u.ID).Phone != "" {
		m = append(m, "sms_otp")
	}
	return m
}

func (s *Server) mfaAudit(orgID string, u User, action, detail string) {
	s.writeAudit(AuditEntry{Time: s.now(), RequestID: newID("req_"), OrgID: orgID, ActorID: u.ID, ActorEmail: u.Email, ActorOrgID: u.OrgID,
		Method: "SYSTEM", Route: "(mfa)", Action: action, SubjectID: u.ID, Detail: truncate(detail, 300), Status: http.StatusOK})
}

var errMFABad = errors.New("bad code")

func (s *Server) handleMFAVerify(w http.ResponseWriter, r *http.Request, _ params, _ *authCtx) *apiError {
	var req struct {
		Challenge string `json:"challenge"`
		Code      string `json:"code"`
	}
	if e := decodeJSON(r, &req); e != nil {
		return e
	}
	v, ok := s.mfaChallenges().Load(req.Challenge)
	if !ok || len(req.Challenge) != 48 {
		return errf(http.StatusUnauthorized, "mfa_challenge_expired", "the sign-in step has expired; sign in again")
	}
	ch := v.(*mfaChallenge)
	ip := clientIP(r)
	userKey, ipKey := "mfa:"+ch.UserID+"|ip:"+ip, "ip:"+ip
	if d := s.limiter.blockedFor(userKey, ipKey); d > 0 {
		w.Header().Set("Retry-After", strconv.Itoa(int(d.Seconds()+0.999)))
		return errf(http.StatusTooManyRequests, "rate_limited", "too many wrong codes; try again later")
	}
	if s.now().After(ch.Expires) || ch.Attempts >= mfaMaxAttempts {
		s.mfaChallenges().Delete(ch.ID)
		return errf(http.StatusUnauthorized, "mfa_challenge_expired", "the sign-in step has expired; sign in again")
	}
	u, err := s.repo.UserByID(ch.UserID)
	if err != nil {
		return errf(http.StatusUnauthorized, "mfa_challenge_expired", "the sign-in step has expired; sign in again")
	}
	code := strings.TrimSpace(req.Code)
	method := ""
	_, err = s.mfaStore().update(u.ID, func(rec *MFARecord) error {
		if step, ok := totpVerify(rec.Secret, code, s.now(), rec.LastStep); ok && rec.Enrolled {
			rec.LastStep, method = step, "totp"
			return nil
		}
		if ch.OTPHash != "" && s.now().Before(ch.OTPExpire) && mfaHash(code) == ch.OTPHash {
			ch.OTPHash, method = "", "otp"
			return nil
		}
		h := mfaHash(code)
		for i, x := range rec.Recovery {
			if x == h {
				rec.Recovery = append(rec.Recovery[:i:i], rec.Recovery[i+1:]...)
				method = "recovery"
				return nil
			}
		}
		return errMFABad
	})
	if errors.Is(err, errMFABad) {
		ch.Attempts++
		s.limiter.fail(userKey, emailFailLimit)
		s.limiter.fail(ipKey, ipFailLimit)
		s.mfaAudit(u.OrgID, u, "mfa.failed", fmt.Sprintf("wrong second-factor code (attempt %d of %d)", ch.Attempts, mfaMaxAttempts))
		return errf(http.StatusUnauthorized, "mfa_invalid_code", "the code is not correct")
	}
	if err != nil {
		return repoErr(err)
	}
	s.mfaChallenges().Delete(ch.ID)
	s.limiter.success(userKey)
	org, err := s.repo.Org(u.OrgID)
	if err != nil {
		return repoErr(err)
	}
	sess, err := s.startSession(w, u)
	if err != nil {
		return repoErr(err)
	}
	if method == "recovery" {
		rec, _ := s.mfaStore().get(u.ID)
		s.mfaAudit(u.OrgID, u, "mfa.recovery_code_used", fmt.Sprintf("%d recovery codes left", len(rec.Recovery)))
	}
	writeJSON(w, http.StatusOK, map[string]any{"user": viewUser(u), "org": org, "csrf": sess.CSRF, "mfa_method": method})
	return nil
}

// handleMFASendOTP sends a one-time code by email or SMS when that provider
// is configured and live sending is approved.
func (s *Server) handleMFASendOTP(w http.ResponseWriter, r *http.Request, _ params, _ *authCtx) *apiError {
	var req struct {
		Challenge string `json:"challenge"`
		Channel   string `json:"channel"`
	}
	if e := decodeJSON(r, &req); e != nil {
		return e
	}
	v, ok := s.mfaChallenges().Load(req.Challenge)
	if !ok {
		return errf(http.StatusUnauthorized, "mfa_challenge_expired", "the sign-in step has expired; sign in again")
	}
	ch := v.(*mfaChallenge)
	if s.now().After(ch.Expires) || ch.OTPSends >= mfaMaxOTPSends {
		return errf(http.StatusTooManyRequests, "rate_limited", "no more codes can be sent for this sign-in; sign in again")
	}
	u, err := s.repo.UserByID(ch.UserID)
	if err != nil {
		return errNotFoundAPI
	}
	var n Notifier
	to := ""
	switch req.Channel {
	case "email":
		n, to = s.alertsNotifiers()["email"], u.Email
	case "sms":
		n, to = s.smsNotifier(), s.alertsPrefs(u.OrgID, u.ID).Phone
	default:
		return errf(http.StatusBadRequest, "invalid_channel", "channel must be email or sms")
	}
	if n == nil || !n.Configured() || to == "" {
		return errf(http.StatusConflict, "channel_not_configured", "codes cannot be sent by %s yet; use your authenticator app or a recovery code", req.Channel)
	}
	code := fmt.Sprintf("%06d", int(mfaRandUint32()%1000000))
	ch.OTPSends++
	msg := OutboxMessage{Channel: req.Channel, Template: "otp", Subject: "Your Records sign-in code", Variables: []string{code},
		Body: "Your Records sign-in code is " + code + ". It expires in 5 minutes. If you did not try to sign in, tell your administrator."}
	if _, err := n.Send(r.Context(), msg, to); err != nil {
		return errf(http.StatusBadGateway, "send_failed", "the code could not be sent; use your authenticator app or a recovery code")
	}
	ch.OTPHash, ch.OTPExpire = mfaHash(code), s.now().Add(mfaChallengeTTL)
	s.mfaAudit(u.OrgID, u, "mfa.otp_sent", "one-time code sent by "+req.Channel)
	writeJSON(w, http.StatusOK, map[string]any{"sent": true, "channel": req.Channel})
	return nil
}

func mfaRandUint32() uint32 {
	b := make([]byte, 4)
	_, _ = rand.Read(b)
	return uint32(b[0])<<24 | uint32(b[1])<<16 | uint32(b[2])<<8 | uint32(b[3])
}

// ---------- enrolment ----------

func (s *Server) registerMFARoutes(rt *router) {
	rt.add("POST", "/auth/mfa/verify", false, s.handleMFAVerify)
	rt.add("POST", "/auth/mfa/otp", false, s.handleMFASendOTP)
	rt.addCap("GET", "/auth/mfa", "account.security", s.handleMFAStatus)
	rt.addCap("POST", "/auth/mfa/enrol", "account.security", s.handleMFAEnrol)
	rt.addCap("POST", "/auth/mfa/enrol/confirm", "account.security", s.handleMFAConfirm)
	rt.addCap("POST", "/auth/mfa/recovery-codes", "account.security", s.handleMFARecoveryCodes)
	rt.addCap("POST", "/auth/mfa/disable", "account.security", s.handleMFADisable)
	rt.addCap("POST", "/auth/mfa/reset/{id}", "access.manage", s.handleMFAReset)
}

func (s *Server) mfaIssuer() string {
	if c, ok := s.providerConfig("two_factor"); ok && c.Fields["issuer"] != "" {
		return c.Fields["issuer"]
	}
	return mfaIssuerFallback
}

func (s *Server) handleMFAStatus(w http.ResponseWriter, _ *http.Request, _ params, a *authCtx) *apiError {
	rec, _ := s.mfaStore().get(a.User.ID)
	var enforce bool
	var policy string
	s.settingDecode(a.User.OrgID, "security.mfa_enforce_unenrolled", &enforce)
	s.settingDecode(a.User.OrgID, "security.mfa_policy", &policy)
	writeJSON(w, http.StatusOK, map[string]any{"enrolled": rec.Enrolled, "enrolled_at": rec.EnrolledAt, "required": s.mfaRequired(a.User), "enforced": enforce,
		"policy": policy, "recovery_remaining": len(rec.Recovery), "methods": s.mfaMethods(a.User), "pending": rec.Pending != ""})
	return nil
}

func (s *Server) handleMFAEnrol(w http.ResponseWriter, _ *http.Request, _ params, a *authCtx) *apiError {
	if s.mfaEnrolled(a.User.ID) {
		return errf(http.StatusConflict, "already_enrolled", "two-factor sign-in is already set up; turn it off or ask an administrator to reset it first")
	}
	secret, err := totpNewSecret()
	if err != nil {
		return errf(http.StatusInternalServerError, "internal", "could not create a key")
	}
	if _, err := s.mfaStore().update(a.User.ID, func(r *MFARecord) error { r.OrgID, r.Pending = a.User.OrgID, secret; return nil }); err != nil {
		return repoErr(err)
	}
	uri := totpURI(s.mfaIssuer(), a.User.Email, secret)
	qr, err := qrEncode(uri)
	svg := ""
	if err == nil {
		svg = qr.svg()
	}
	writeJSON(w, http.StatusOK, map[string]any{"secret": secret, "otpauth_uri": uri, "qr_svg": svg, "issuer": s.mfaIssuer(), "account": a.User.Email})
	return nil
}

func (s *Server) handleMFAConfirm(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	var req struct {
		Code string `json:"code"`
	}
	if e := decodeJSON(r, &req); e != nil {
		return e
	}
	codes, hashes, err := mfaRecoveryCodes(mfaRecoveryCount)
	if err != nil {
		return errf(http.StatusInternalServerError, "internal", "could not create recovery codes")
	}
	_, err = s.mfaStore().update(a.User.ID, func(rec *MFARecord) error {
		if rec.Pending == "" {
			return ErrConflict
		}
		step, ok := totpVerify(rec.Pending, req.Code, s.now(), 0)
		if !ok {
			return errMFABad
		}
		now := s.now()
		rec.Secret, rec.Pending, rec.Enrolled, rec.EnrolledAt, rec.LastStep, rec.Recovery = rec.Pending, "", true, &now, step, hashes
		return nil
	})
	switch {
	case errors.Is(err, ErrConflict):
		return errf(http.StatusConflict, "no_pending_enrolment", "start the set-up again")
	case errors.Is(err, errMFABad):
		return &apiError{Status: http.StatusUnprocessableEntity, Code: "mfa_invalid_code", Msg: "the code is not correct; check the time on your phone and try the next code",
			Extra: map[string]any{"fields": map[string]string{"code": "The code is not correct."}}}
	case err != nil:
		return repoErr(err)
	}
	s.mfaAudit(a.User.OrgID, a.User, "mfa.enrolled", "authenticator app set up; recovery codes issued")
	writeJSON(w, http.StatusOK, map[string]any{"enrolled": true, "recovery_codes": codes})
	return nil
}

// mfaCheckCurrent verifies a current TOTP or recovery code of the caller.
func (s *Server) mfaCheckCurrent(userID, code string) error {
	_, err := s.mfaStore().update(userID, func(rec *MFARecord) error {
		if !rec.Enrolled {
			return ErrConflict
		}
		if step, ok := totpVerify(rec.Secret, code, s.now(), rec.LastStep); ok {
			rec.LastStep = step
			return nil
		}
		h := mfaHash(code)
		for i, x := range rec.Recovery {
			if x == h {
				rec.Recovery = append(rec.Recovery[:i:i], rec.Recovery[i+1:]...)
				return nil
			}
		}
		return errMFABad
	})
	return err
}

func (s *Server) handleMFARecoveryCodes(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	var req struct {
		Code string `json:"code"`
	}
	if e := decodeJSON(r, &req); e != nil {
		return e
	}
	if err := s.mfaCheckCurrent(a.User.ID, req.Code); err != nil {
		return mfaCodeErr(err)
	}
	codes, hashes, err := mfaRecoveryCodes(mfaRecoveryCount)
	if err != nil {
		return errf(http.StatusInternalServerError, "internal", "could not create recovery codes")
	}
	if _, err := s.mfaStore().update(a.User.ID, func(rec *MFARecord) error { rec.Recovery = hashes; return nil }); err != nil {
		return repoErr(err)
	}
	s.mfaAudit(a.User.OrgID, a.User, "mfa.recovery_codes_replaced", "new recovery codes issued; old ones no longer work")
	writeJSON(w, http.StatusOK, map[string]any{"recovery_codes": codes})
	return nil
}

func mfaCodeErr(err error) *apiError {
	switch {
	case errors.Is(err, ErrConflict):
		return errf(http.StatusConflict, "not_enrolled", "two-factor sign-in is not set up")
	case errors.Is(err, errMFABad):
		return errf(http.StatusUnprocessableEntity, "mfa_invalid_code", "the code is not correct")
	}
	return repoErr(err)
}

func (s *Server) handleMFADisable(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	var req struct {
		Code string `json:"code"`
	}
	if e := decodeJSON(r, &req); e != nil {
		return e
	}
	if s.mfaRequired(a.User) {
		return errf(http.StatusConflict, "mfa_required_by_policy", "your organisation requires two-factor sign-in for your role; it cannot be turned off")
	}
	if err := s.mfaCheckCurrent(a.User.ID, req.Code); err != nil {
		return mfaCodeErr(err)
	}
	if _, err := s.mfaStore().update(a.User.ID, func(rec *MFARecord) error { *rec = MFARecord{UserID: rec.UserID, OrgID: rec.OrgID}; return nil }); err != nil {
		return repoErr(err)
	}
	s.mfaAudit(a.User.OrgID, a.User, "mfa.disabled", "turned off by the user")
	writeJSON(w, http.StatusOK, map[string]any{"enrolled": false})
	return nil
}

// handleMFAReset lets an administrator clear another member's second factor
// (lost phone and recovery codes); the member enrols again.
func (s *Server) handleMFAReset(w http.ResponseWriter, _ *http.Request, p params, a *authCtx) *apiError {
	u, err := s.repo.UserByID(p["id"])
	if err != nil || u.OrgID != a.Org.ID {
		return errNotFoundAPI
	}
	if u.ID == a.User.ID {
		return errf(http.StatusConflict, "not_self", "another administrator must reset your two-factor sign-in")
	}
	if _, err := s.mfaStore().update(u.ID, func(rec *MFARecord) error { *rec = MFARecord{UserID: rec.UserID, OrgID: u.OrgID}; return nil }); err != nil {
		return repoErr(err)
	}
	s.mfaAudit(a.Org.ID, a.User, "mfa.reset", "second factor of "+u.Email+" reset by an administrator")
	writeJSON(w, http.StatusOK, map[string]any{"reset": true, "user_id": u.ID})
	return nil
}
