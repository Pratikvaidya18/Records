package platform

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha1"
	"encoding/base32"
	"encoding/binary"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// TOTP (RFC 6238, 30-second step, 6 digits). An administrator turns it on
// from the account page. Sign-in then asks for the code.

func (s *Server) registerMFARoutes(rt *router) {
	rt.add("POST", "/auth/mfa", false, s.handleMFALogin)
	rt.addCap("POST", "/me/mfa/setup", "workspace.read", s.handleMFASetup)
	rt.addCap("POST", "/me/mfa/confirm", "workspace.read", s.handleMFAConfirm)
	rt.addCap("POST", "/me/mfa/disable", "workspace.read", s.handleMFADisable)
}

func newTOTPSecret() (string, error) {
	b := make([]byte, 20)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return base32.StdEncoding.WithPadding(base32.NoPadding).EncodeToString(b), nil
}

func totpCode(secret string, at time.Time) (string, error) {
	key, err := base32.StdEncoding.WithPadding(base32.NoPadding).DecodeString(strings.ToUpper(secret))
	if err != nil {
		return "", err
	}
	counter := uint64(at.Unix() / 30)
	var buf [8]byte
	binary.BigEndian.PutUint64(buf[:], counter)
	mac := hmac.New(sha1.New, key)
	mac.Write(buf[:])
	sum := mac.Sum(nil)
	off := sum[len(sum)-1] & 0x0f
	n := binary.BigEndian.Uint32(sum[off:off+4]) & 0x7fffffff
	return fmt.Sprintf("%06d", n%1000000), nil
}

func totpOK(secret, code string, at time.Time) bool {
	code = strings.TrimSpace(code)
	if len(code) != 6 {
		return false
	}
	for _, delta := range []time.Duration{0, -30 * time.Second, 30 * time.Second} {
		got, err := totpCode(secret, at.Add(delta))
		if err == nil && hmac.Equal([]byte(got), []byte(code)) {
			return true
		}
	}
	return false
}

func otpauthURL(email, secret string) string {
	return fmt.Sprintf("otpauth://totp/Records:%s?secret=%s&issuer=Records&digits=6&period=30",
		url.QueryEscape(email), secret)
}

type mfaChallenge struct {
	UserID string
	Exp    time.Time
}

func (s *Server) handleMFASetup(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	secret, err := newTOTPSecret()
	if err != nil {
		return errf(http.StatusInternalServerError, "internal", "could not start authenticator setup").withCause(err)
	}
	u := a.User
	u.MFAPending = secret
	if err := s.repo.PutUser(u); err != nil {
		return repoErr(err)
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"secret": secret, "otpauth": otpauthURL(u.Email, secret),
		"note": "Add this to an authenticator app, then confirm with a code. It is not on until you confirm.",
	})
	return nil
}

func (s *Server) handleMFAConfirm(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	var in struct {
		Code string `json:"code"`
	}
	if e := decodeJSON(r, &in); e != nil {
		return e
	}
	u, err := s.repo.UserByID(a.User.ID)
	if err != nil {
		return repoErr(err)
	}
	if u.MFAPending == "" || !totpOK(u.MFAPending, in.Code, s.now()) {
		return errf(http.StatusUnauthorized, "bad_code", "that code is not right; check the authenticator and try again")
	}
	u.MFASecret, u.MFAPending, u.MFAEnabled = u.MFAPending, "", true
	if err := s.repo.PutUser(u); err != nil {
		return repoErr(err)
	}
	writeJSON(w, http.StatusOK, map[string]any{"enabled": true})
	return nil
}

func (s *Server) handleMFADisable(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	var in struct {
		Code string `json:"code"`
	}
	if e := decodeJSON(r, &in); e != nil {
		return e
	}
	u, err := s.repo.UserByID(a.User.ID)
	if err != nil {
		return repoErr(err)
	}
	if !u.MFAEnabled || !totpOK(u.MFASecret, in.Code, s.now()) {
		return errf(http.StatusUnauthorized, "bad_code", "that code is not right")
	}
	u.MFASecret, u.MFAEnabled = "", false
	if err := s.repo.PutUser(u); err != nil {
		return repoErr(err)
	}
	writeJSON(w, http.StatusOK, map[string]any{"enabled": false})
	return nil
}

func (s *Server) handleMFALogin(w http.ResponseWriter, r *http.Request, _ params, _ *authCtx) *apiError {
	var in struct {
		Token string `json:"token"`
		Code  string `json:"code"`
	}
	if e := decodeJSON(r, &in); e != nil {
		return e
	}
	if e := s.loginRateLimited(w, r, "mfa"); e != nil { // sliding window (auth_sessions.go)
		return e
	}
	s.mfaMu.Lock()
	ch, ok := s.mfaChallenges[in.Token]
	if ok && s.now().After(ch.Exp) {
		delete(s.mfaChallenges, in.Token)
		ok = false
	}
	s.mfaMu.Unlock()
	if !ok {
		return errf(http.StatusUnauthorized, "mfa_expired", "the sign-in step expired; start again")
	}
	u, err := s.repo.UserByID(ch.UserID)
	if err != nil || !u.MFAEnabled || !totpOK(u.MFASecret, in.Code, s.now()) {
		return errf(http.StatusUnauthorized, "bad_code", "that code is not right")
	}
	s.mfaMu.Lock()
	delete(s.mfaChallenges, in.Token)
	s.mfaMu.Unlock()
	org, err := s.repo.Org(u.OrgID)
	if err != nil {
		return repoErr(err)
	}
	sess, err := s.startSession(w, r, u)
	if err != nil {
		return repoErr(err)
	}
	journalLoginSession(s.repo, r.Context(), sess, u, org)
	writeJSON(w, http.StatusOK, map[string]any{"user": viewUser(u), "org": org, "csrf": sess.CSRF})
	return nil
}

func (s *Server) mfaToken(userID string) string {
	b := make([]byte, 24)
	_, _ = rand.Read(b)
	tok := base32.StdEncoding.WithPadding(base32.NoPadding).EncodeToString(b)
	s.mfaMu.Lock()
	if s.mfaChallenges == nil {
		s.mfaChallenges = map[string]mfaChallenge{}
	}
	s.mfaChallenges[tok] = mfaChallenge{UserID: userID, Exp: s.now().Add(5 * time.Minute)}
	s.mfaMu.Unlock()
	return tok
}
