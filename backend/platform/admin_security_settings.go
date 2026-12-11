// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

import (
	"net/http"
	"strings"
	"sync"
	"time"
)

// Security and session flags (Admin Settings). A holder of security.manage
// (the system administrator and the Karma vertical head, in the platform
// organisation or the Karma desk organisation) can view and change the
// session-cookie flags at run time:
//
//   - secure_cookies: the Secure attribute of the session cookie. The initial
//     default is the RECORDS_SECURE_COOKIES environment variable (Config
//     .SecureCookies). Until an administrator saves a choice the environment
//     decides; "reset" returns to it. Secure cookies only work over HTTPS, so
//     turning them on is refused unless the request itself arrived over HTTPS
//     (directly, or through a proxy that sets X-Forwarded-Proto: https);
//     otherwise every browser would drop the session cookie and lock everyone
//     out, the administrator included.
//   - same_site: strict (default) or lax. None is not offered: it would need
//     Secure and weakens CSRF protection.
//
// A change applies to cookies set from then on (sign-in and sign-out);
// sessions that already exist keep working. The settings live in the
// administration state (store_admin.go) and are cached in memory because the
// cookie is set on every sign-in.

// SecuritySettings is the stored override. A nil SecureCookies or an empty
// SameSite means "use the default" (environment, then strict).
type SecuritySettings struct {
	SecureCookies *bool      `json:"secure_cookies,omitempty"`
	SameSite      string     `json:"same_site,omitempty"`
	UpdatedBy     string     `json:"updated_by,omitempty"`
	UpdatedAt     *time.Time `json:"updated_at,omitempty"`
}

type securityHolder struct {
	mu     sync.RWMutex
	loaded bool
	set    SecuritySettings
}

const (
	sameSiteStrict = "strict"
	sameSiteLax    = "lax"
)

// securitySettings returns the stored override, loading it once.
func (s *Server) securitySettings() SecuritySettings {
	h := &s.security
	h.mu.RLock()
	if h.loaded {
		v := h.set
		h.mu.RUnlock()
		return v
	}
	h.mu.RUnlock()
	h.mu.Lock()
	defer h.mu.Unlock()
	if !h.loaded {
		_ = s.repo.AdminRead(func(st *adminState) { h.set = st.Security })
		h.loaded = true
	}
	return h.set
}

// secureCookies is the effective Secure attribute for the session cookie.
func (s *Server) secureCookies() bool {
	if v := s.securitySettings().SecureCookies; v != nil {
		return *v
	}
	return s.cfg.SecureCookies
}

// sameSiteMode is the effective SameSite attribute for the session cookie.
func (s *Server) sameSiteMode() http.SameSite {
	if s.securitySettings().SameSite == sameSiteLax {
		return http.SameSiteLaxMode
	}
	return http.SameSiteStrictMode
}

func (s *Server) effectiveSameSite() string {
	if s.securitySettings().SameSite == sameSiteLax {
		return sameSiteLax
	}
	return sameSiteStrict
}

// requestIsHTTPS reports whether this request reached the server over TLS.
func requestIsHTTPS(r *http.Request) bool {
	if r.TLS != nil {
		return true
	}
	return strings.EqualFold(strings.TrimSpace(strings.Split(r.Header.Get("X-Forwarded-Proto"), ",")[0]), "https")
}

func (s *Server) securityView(r *http.Request) map[string]any {
	set := s.securitySettings()
	src := "environment"
	if set.SecureCookies != nil {
		src = "setting"
	}
	return map[string]any{
		"secure_cookies":        s.secureCookies(),
		"secure_cookies_source": src,
		"secure_cookies_env":    s.cfg.SecureCookies,
		"same_site":             s.effectiveSameSite(),
		"same_site_options":     []string{sameSiteStrict, sameSiteLax},
		"request_is_https":      requestIsHTTPS(r),
		"updated_by":            set.UpdatedBy,
		"updated_at":            set.UpdatedAt,
		"note":                  "Secure cookies work only over HTTPS: turn them on only when the site is served on https://. With them on, a browser on plain http:// cannot sign in. Changes apply to the next sign-in or sign-out; people already signed in stay signed in.",
		"env_var":               "RECORDS_SECURE_COOKIES",
	}
}

// securityErrNotOwn is the refusal for a support grant or a caller without
// security.manage. The route table already requires security.manage, which no
// grant can carry (grantNeverCaps), so this is a second lock. The setting is
// global to the deployment and is not tied to the platform organisation: it is
// open to every holder of security.manage, including the system administrator
// and vertical head who sign in under the Karma desk organisation.
var securityErrNotOwn = &apiError{Status: http.StatusForbidden, Code: "forbidden", Msg: "session-cookie settings cannot be opened under a support grant"}

func securityManageOnly(a *authCtx) *apiError {
	if a.Grant != nil || !a.can("security.manage") {
		return securityErrNotOwn
	}
	return nil
}

// GET /admin/security-settings
func (s *Server) handleGetSecuritySettings(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	if e := securityManageOnly(a); e != nil {
		return e
	}
	writeJSON(w, http.StatusOK, s.securityView(r))
	return nil
}

// PUT /admin/security-settings {secure_cookies?: bool, same_site?: "strict"|"lax", reset?: bool}
func (s *Server) handlePutSecuritySettings(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	if e := securityManageOnly(a); e != nil {
		return e
	}
	var req struct {
		SecureCookies *bool   `json:"secure_cookies"`
		SameSite      *string `json:"same_site"`
		Reset         bool    `json:"reset"`
	}
	if e := decodeJSON(r, &req); e != nil {
		return e
	}
	bad := func(field, msg string) *apiError {
		return &apiError{Status: http.StatusUnprocessableEntity, Code: "validation_failed", Msg: msg,
			Extra: map[string]any{"fields": map[string]string{field: msg}}}
	}
	if !req.Reset && req.SecureCookies == nil && req.SameSite == nil {
		return bad("secure_cookies", "Send secure_cookies, same_site or reset.")
	}
	var site string
	if req.SameSite != nil {
		site = strings.ToLower(strings.TrimSpace(*req.SameSite))
		if site != sameSiteStrict && site != sameSiteLax {
			return bad("same_site", "same_site must be strict or lax.")
		}
	}
	if req.SecureCookies != nil && *req.SecureCookies && !req.Reset && !requestIsHTTPS(r) {
		return &apiError{Status: http.StatusUnprocessableEntity, Code: "secure_cookies_needs_https",
			Msg:   "Secure cookies need HTTPS. This request arrived over plain HTTP, so turning them on would stop every browser from signing in. Open the site on https:// and try again.",
			Extra: map[string]any{"fields": map[string]string{"secure_cookies": "Open Records on https:// to turn this on."}}}
	}
	now := s.now()
	h := &s.security
	var next SecuritySettings
	h.mu.Lock()
	err := s.repo.AdminMutate(func(st *adminState) error {
		cur := st.Security
		if req.Reset {
			cur = SecuritySettings{}
		}
		if !req.Reset && req.SecureCookies != nil {
			v := *req.SecureCookies
			cur.SecureCookies = &v
		}
		if !req.Reset && req.SameSite != nil {
			cur.SameSite = site
			if site == sameSiteStrict {
				cur.SameSite = "" // strict is the default
			}
		}
		cur.UpdatedBy, cur.UpdatedAt = a.User.Email, &now
		st.Security = cur
		next = cur
		return nil
	})
	if err == nil {
		h.set, h.loaded = next, true
	}
	h.mu.Unlock() // before securityView, which reads the cached setting
	if err != nil {
		return repoErr(err)
	}
	detail := "by " + a.User.Email
	if req.Reset {
		detail += ": reset to environment default"
	}
	s.auditSystem(a.Org.ID, "security.settings_changed", a.Org.ID, detail)
	writeJSON(w, http.StatusOK, s.securityView(r))
	return nil
}
