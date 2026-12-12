package platform

import (
	"crypto/subtle"
	"log"
	"net/http"
	"net/url"
	"runtime/debug"
	"strings"

	"interim-registers/internal/identity"
)

// params holds the {name} path segments of a matched route.
type params map[string]string

// authCtx is the authenticated caller. It is nil on public routes.
type authCtx struct {
	User    User
	Org     orgView
	Session Session
	// Role is the caller's effective role; caps its capability set.
	// LocationIDs is non-empty only for a location-scoped role.
	Role        roleDef
	LocationIDs []string
	caps        map[string]bool
	// phase 2: administration — set when acting in a client org under a
	// support access grant (admin_grants.go)
	Grant  *SupportGrant
	Notify uamNotify
	// phase 2 workstream A (entities.go): the persisted work context, the
	// active entity, the role-level location scope before the context
	// narrowed LocationIDs, and whether a consultant still has to choose a client.
	Ctx          WorkContext
	activeEntity *Entity
	roleLocs     []string
	needsClient  bool
	// notAssigned names the client a consultant preparer chose but is not
	// the named preparer or reviewer of (entities.go namedPreparerRule).
	notAssigned  string
	clientAccess map[string]bool // request-scoped (entities.go preparerClients)
	// tabEntity is the client this browser tab works on (X-Records-Client);
	// tabEntitySet is true when the request named one, even as "".
	tabEntity    string
	tabEntitySet bool
	// unknownClient is set when X-Records-Client names a client id that
	// does not exist in the organisation (GET /datasets answers 404).
	unknownClient bool
}

type handlerFunc func(w http.ResponseWriter, r *http.Request, p params, a *authCtx) *apiError

type route struct {
	method string
	segs   []string
	auth   bool // requires a session (and CSRF on mutating methods)
	csrf   bool // when auth is false: still check CSRF if a session is present
	// logoutSoftCSRF: a request the browser itself marks same-origin
	// (Sec-Fetch-Site / Origin) is let through without a matching token. Only
	// sign-out uses it: a tab holding the token of an earlier sign-in (same
	// cookie jar) must still be able to sign out. Ending a session does no
	// harm to the user's data, and a cross-site page is still refused.
	logoutSoftCSRF bool
	cap            string // capability required (auth routes); "" = any signed-in user
	h              handlerFunc
}

type router struct {
	s      *Server
	routes []route
}

func (rt *router) add(method, path string, auth bool, h handlerFunc) {
	rt.routes = append(rt.routes, route{method: method, segs: splitPath(path), auth: auth, h: h})
}

// addCap registers a signed-in route that requires capability c.
func (rt *router) addCap(method, path, c string, h handlerFunc) {
	rt.routes = append(rt.routes, route{method: method, segs: splitPath(path), auth: true, cap: c, h: h})
}

func splitPath(p string) []string {
	p = strings.Trim(p, "/")
	if p == "" {
		return nil
	}
	return strings.Split(p, "/")
}

func match(segs, path []string) (params, bool) {
	if len(segs) != len(path) {
		return nil, false
	}
	var p params
	for i, s := range segs {
		if strings.HasPrefix(s, "{") && strings.HasSuffix(s, "}") {
			if path[i] == "" {
				return nil, false
			}
			if p == nil {
				p = params{}
			}
			p[s[1:len(s)-1]] = path[i]
			continue
		}
		if s != path[i] {
			return nil, false
		}
	}
	return p, true
}

func isMutating(m string) bool {
	return m == http.MethodPost || m == http.MethodPut || m == http.MethodDelete || m == http.MethodPatch
}

const apiPrefix = "/api/v2"

// HSTSHeaderValue is the Strict-Transport-Security policy sent on every
// response: the /api/v2 router and the HTML/SPA shell (backend/server.go) share it.
const HSTSHeaderValue = identity.HSTSHeaderValue

func (rt *router) replyErr(w http.ResponseWriter, r *http.Request, a *authCtx, e *apiError) {
	logHiddenCause(r, a, e)
	writeErr(w, e)
}

func (rt *router) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	rec := rt.s.beginAudit(w, r) // phase 2: administration — audit log (admin_audit.go)
	defer rec.finish()
	w = rec
	h := w.Header()
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Cache-Control", "no-store")
	h.Set("Referrer-Policy", "no-referrer")
	h.Set("X-Frame-Options", "DENY")
	h.Set("Strict-Transport-Security", HSTSHeaderValue)
	defer func() {
		if rec := recover(); rec != nil {
			log.Printf("platform: panic serving %s %s: %v\n%s", r.Method, r.URL.Path, rec, debug.Stack())
			writeErr(w, errf(http.StatusInternalServerError, "internal", "internal error"))
		}
	}()

	// Works whether or not the caller strips the /api/v2 prefix when mounting.
	path := r.URL.Path
	if strings.HasPrefix(path, apiPrefix+"/") || path == apiPrefix {
		path = strings.TrimPrefix(path, apiPrefix)
	}
	segs := splitPath(path)
	var allowed []string
	for _, rte := range rt.routes {
		p, ok := match(rte.segs, segs)
		if !ok {
			continue
		}
		if rte.method != r.Method && !(rte.method == http.MethodGet && r.Method == http.MethodHead) {
			allowed = append(allowed, rte.method)
			continue
		}
		rec.matched(&rte, p)
		var a *authCtx
		if rte.auth || rte.csrf {
			var aerr *apiError
			a, aerr = rt.s.authenticateActing(r) // phase 2: support access grants (admin_grants.go)
			rec.auth = a
			if aerr != nil && rte.auth {
				rt.replyErr(w, r, a, aerr)
				return
			}
			if a != nil && isMutating(r.Method) {
				tok := r.Header.Get("X-CSRF-Token")
				if (tok == "" || subtle.ConstantTimeCompare([]byte(tok), []byte(a.Session.CSRF)) != 1) && !(rte.logoutSoftCSRF && sameOriginRequest(r)) {
					rt.replyErr(w, r, a, errf(http.StatusForbidden, "csrf", "missing or invalid X-CSRF-Token"))
					return
				}
			}
		}
		if rte.cap != "" && !a.can(rte.cap) {
			rt.replyErr(w, r, a, errForbidden(rte.cap))
			return
		}
		if e := a.grantGate(r.Method); e != nil { // phase 2: read-only support access
			rt.replyErr(w, r, a, e)
			return
		}
		if e := rt.s.contextGate(rte.cap, a); e != nil { // phase 2 A: consultant client gate
			rt.replyErr(w, r, a, e)
			return
		}
		if e := rte.h(w, r, p, a); e != nil {
			rt.replyErr(w, r, a, e)
		}
		return
	}
	if len(allowed) > 0 {
		h.Set("Allow", strings.Join(allowed, ", "))
		rt.replyErr(w, r, nil, errf(http.StatusMethodNotAllowed, "method_not_allowed", "method %s not allowed", r.Method))
		return
	}
	rt.replyErr(w, r, nil, errNotFoundAPI)
}

// sameOriginRequest reports whether the browser says the request came from
// this site: Sec-Fetch-Site same-origin, or an Origin whose host is the
// request host. A request with neither header (a script, curl) is not.
func sameOriginRequest(r *http.Request) bool {
	switch r.Header.Get("Sec-Fetch-Site") {
	case "same-origin":
		return true
	case "":
	default:
		return false
	}
	o := r.Header.Get("Origin")
	if o == "" {
		return false
	}
	u, err := url.Parse(o)
	return err == nil && u.Host != "" && u.Host == r.Host
}
