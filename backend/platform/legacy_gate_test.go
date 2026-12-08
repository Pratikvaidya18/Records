package platform

import (
	"bytes"
	"encoding/json"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

// legacyEnv mounts LegacyGate in front of a recording stand-in for the
// legacy /api/* handler, beside the v2 API, as rootHandler does in main.
type legacySeen struct {
	path, query, bound, form string
}

func legacyEnv(t *testing.T, e *testEnv) (*httptest.Server, *[]legacySeen) {
	t.Helper()
	var seen []legacySeen
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s := legacySeen{path: r.URL.Path, query: r.URL.Query().Get("client_id"), bound: LegacyClient(r)}
		if strings.HasPrefix(r.Header.Get("Content-Type"), "multipart/") {
			_ = r.ParseMultipartForm(1 << 20)
			s.form = r.FormValue("client_id")
		}
		seen = append(seen, s)
		w.WriteHeader(200)
		_, _ = w.Write([]byte(`{"ok":true}`))
	})
	mux := http.NewServeMux()
	mux.Handle("/api/v2/", e.srv.Handler())
	mux.Handle("/api/", e.srv.LegacyGate(next))
	hs := httptest.NewServer(mux)
	t.Cleanup(hs.Close)
	return hs, &seen
}

func legacyDo(t *testing.T, hs *httptest.Server, c *client, method, path string, body io.Reader, ctype string, hdr map[string]string) (int, []byte) {
	t.Helper()
	req, _ := http.NewRequest(method, hs.URL+path, body)
	if ctype != "" {
		req.Header.Set("Content-Type", ctype)
	}
	for k, v := range hdr {
		req.Header.Set(k, v)
	}
	hc := http.DefaultClient
	if c != nil {
		// the v2 sign-in cookie was set on the v2 test server's host;
		// copy it onto this server's URL.
		jar := c.c.Jar
		for _, ck := range jar.Cookies(mustURL(c.e.http.URL)) {
			req.AddCookie(ck)
		}
	}
	res, err := hc.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(res.Body)
	return res.StatusCode, b
}

func multipartBody(fields map[string]string) (*bytes.Buffer, string) {
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	for k, v := range fields {
		_ = mw.WriteField(k, v)
	}
	fw, _ := mw.CreateFormFile("files[]", "a.csv")
	_, _ = fw.Write([]byte("employee_code\nE1\n"))
	_ = mw.Close()
	return &buf, mw.FormDataContentType()
}

// Routes the classic mapping workspace calls; all of them need sign-in.
var legacyCoveredRoutes = []struct{ method, path string }{
	{"GET", "/api/fields"},
	{"GET", "/api/batches?client_id=workspace"},
	{"GET", "/api/batches/b1?client_id=workspace"},
	{"PUT", "/api/batches/b1/mapping?client_id=workspace"},
	{"POST", "/api/batches/b1/validate?client_id=workspace"},
	{"POST", "/api/batches/b1/preview?client_id=workspace"},
	{"GET", "/api/batches/b1/output-readiness?client_id=workspace"},
	{"POST", "/api/batches/b1/outputs?client_id=workspace"},
	{"GET", "/api/intakes/i1?client_id=workspace"},
	{"POST", "/api/intakes/discover"},
	{"POST", "/api/batches"},
	{"GET", "/api/mapping-templates?client_id=workspace"},
	{"POST", "/api/mapping-templates/from-source?client_id=workspace"},
	{"GET", "/api/mapping-synonyms?client_id=workspace"},
	{"GET", "/api/collection/plan?client_id=workspace"},
	{"POST", "/api/collection/responses?client_id=workspace"},
	{"GET", "/api/source-evidence?client_id=workspace"},
	{"GET", "/api/register-layouts?client_id=workspace"},
	{"GET", "/api/form-t-synthetic/capabilities?client_id=workspace"},
	{"GET", "/api/form-t-source-readiness?client_id=workspace"},
	{"GET", "/api/form-t-complete-source?client_id=workspace"},
	{"GET", "/api/form-t-source-output?client_id=workspace"},
	{"GET", "/api/session-client"},
}

func TestLegacyAPIAnonymousIs401(t *testing.T) {
	e := newEnv(t)
	hs, seen := legacyEnv(t, e)
	for _, rt := range legacyCoveredRoutes {
		st, body := legacyDo(t, hs, nil, rt.method, rt.path, strings.NewReader("{}"), "application/json", nil)
		if st != http.StatusUnauthorized || !strings.Contains(string(body), "unauthenticated") {
			t.Errorf("%s %s anonymous: %d %s", rt.method, rt.path, st, body)
		}
	}
	if len(*seen) != 0 {
		t.Fatalf("legacy handler reached anonymously: %+v", *seen)
	}
	// health stays open for deploy checks
	if st, _ := legacyDo(t, hs, nil, "GET", "/api/health", nil, "", nil); st != 200 {
		t.Fatalf("health: %d", st)
	}
}

func TestLegacyAPIBindsSignedInClient(t *testing.T) {
	e := newEnv(t)
	hs, seen := legacyEnv(t, e)
	a := e.client().mustRegister("legacy-a@example.com")
	b := e.client().mustRegister("legacy-b@example.com")

	st, body := legacyDo(t, hs, a, "GET", "/api/session-client", nil, "", nil)
	if st != 200 {
		t.Fatalf("session-client: %d %s", st, body)
	}
	var sc struct {
		ClientID string `json:"client_id"`
		OrgID    string `json:"org_id"`
	}
	_ = json.Unmarshal(body, &sc)
	if sc.OrgID != a.org || !strings.HasPrefix(sc.ClientID, a.org) || !legacyKeyRE.MatchString(sc.ClientID) {
		t.Fatalf("session-client %+v (org %s)", sc, a.org)
	}

	// The browser's client_id is replaced, whatever it says.
	for _, q := range []string{"/api/batches?client_id=someone-else", "/api/batches", "/api/batches?client_id=x&client_id=y"} {
		*seen = nil
		if st, body := legacyDo(t, hs, a, "GET", q, nil, "", nil); st != 200 {
			t.Fatalf("%s: %d %s", q, st, body)
		}
		if got := (*seen)[0]; got.query != sc.ClientID || got.bound != sc.ClientID {
			t.Fatalf("%s: handler saw %+v, want %s", q, got, sc.ClientID)
		}
	}
	// Multipart uploads: the form field is overridden too.
	*seen = nil
	mb, ct := multipartBody(map[string]string{"client_id": "someone-else", "period": "2026-09"})
	if st, body := legacyDo(t, hs, a, "POST", "/api/intakes/discover", mb, ct, nil); st != 200 {
		t.Fatalf("discover: %d %s", st, body)
	}
	if got := (*seen)[0]; got.bound != sc.ClientID || got.form != sc.ClientID {
		t.Fatalf("discover saw %+v", got)
	}
	// Another organisation gets another partition.
	*seen = nil
	if st, _ := legacyDo(t, hs, b, "GET", "/api/batches?client_id="+sc.ClientID, nil, "", nil); st != 200 {
		t.Fatal(st)
	}
	if got := (*seen)[0]; got.query == sc.ClientID || !strings.HasPrefix(got.query, b.org) {
		t.Fatalf("org B bound to %+v; org A key %s", got, sc.ClientID)
	}
	// A cross-site write is refused even with the cookie.
	if st, _ := legacyDo(t, hs, a, "PUT", "/api/batches/b1/mapping", strings.NewReader("{}"), "application/json", map[string]string{"Sec-Fetch-Site": "cross-site"}); st != http.StatusForbidden {
		t.Fatalf("cross-site write: %d", st)
	}
	if st, _ := legacyDo(t, hs, a, "PUT", "/api/batches/b1/mapping", strings.NewReader("{}"), "application/json", map[string]string{"Sec-Fetch-Site": "same-origin"}); st != 200 {
		t.Fatalf("same-origin write: %d", st)
	}
}

func TestLegacyAPIReadOnlyRoleCannotWrite(t *testing.T) {
	e := seeded(t)
	hs, _ := legacyEnv(t, e)
	aud := e.login(personaEmail("auditor"), DemoPassword)
	if st, body := legacyDo(t, hs, aud, "GET", "/api/batches", nil, "", nil); st != 200 {
		t.Fatalf("auditor read: %d %s", st, body)
	}
	if st, body := legacyDo(t, hs, aud, "PUT", "/api/batches/b1/mapping", strings.NewReader("{}"), "application/json", nil); st != http.StatusForbidden {
		t.Fatalf("auditor write: %d %s", st, body)
	}
	prep := e.login(personaEmail("preparer"), DemoPassword)
	if st, body := legacyDo(t, hs, prep, "PUT", "/api/batches/b1/mapping", strings.NewReader("{}"), "application/json", nil); st != 200 {
		t.Fatalf("preparer write: %d %s", st, body)
	}
}

func mustURL(s string) *url.URL {
	u, err := url.Parse(s)
	if err != nil {
		panic(err)
	}
	return u
}
