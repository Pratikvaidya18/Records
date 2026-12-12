package main

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"interim-registers/platform"
)

func TestListenAddressDefaultsToLoopbackAndGuardsPublicBinding(t *testing.T) {
	env := func(m map[string]string) func(string) string { return func(k string) string { return m[k] } }
	if a, err := listenAddress(env(nil)); err != nil || a != "127.0.0.1:8080" {
		t.Fatal(a, err)
	}
	if a, err := listenAddress(env(map[string]string{"RECORDS_LISTEN": "127.0.0.1:9000"})); err != nil || a != "127.0.0.1:9000" {
		t.Fatal(a, err)
	}
	if _, err := listenAddress(env(map[string]string{"RECORDS_LISTEN": "0.0.0.0:8080"})); err == nil {
		t.Fatal("public binding allowed without acknowledgement")
	}
	if a, err := listenAddress(env(map[string]string{"RECORDS_LISTEN": "0.0.0.0:8080", "RECORDS_DEMO_DEPLOYMENT": "synthetic-data-acknowledged"})); err != nil || a != "0.0.0.0:8080" {
		t.Fatal(a, err)
	}
	if _, err := listenAddress(env(map[string]string{"RECORDS_LISTEN": "nonsense"})); err == nil {
		t.Fatal("malformed address accepted")
	}
}

func TestRootHandlerRoutesAPIAndServesSPA(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "index.html"), []byte("<html>shell</html>"), 0600)
	os.MkdirAll(filepath.Join(dir, "assets"), 0700)
	os.WriteFile(filepath.Join(dir, "assets", "app.js"), []byte("console.log(1)"), 0600)
	v2 := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write([]byte("v2")) })
	legacy := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write([]byte("legacy")) })
	h := rootHandler(v2, legacy, dir)
	get := func(p string) (int, string) {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest("GET", p, nil))
		return w.Code, w.Body.String()
	}
	if _, b := get("/api/v2/me"); b != "v2" {
		t.Fatal("v2 not routed", b)
	}
	if _, b := get("/api/health"); b != "legacy" {
		t.Fatal("legacy not routed", b)
	}
	if c, b := get("/app/bundles/abc"); c != 200 || !strings.Contains(b, "shell") {
		t.Fatal("SPA fallback failed", c, b)
	}
	if _, b := get("/assets/app.js"); !strings.Contains(b, "console") {
		t.Fatal("asset not served", b)
	}
	if c, _ := get("/assets/../../etc/passwd"); c == 200 {
		t.Fatal("traversal served")
	}
	if c, _ := get("/assets/missing.js"); c != 404 {
		t.Fatal("missing asset must 404, not return the shell", c)
	}
}

func TestTestModePaymentsFlag(t *testing.T) {
	env := func(m map[string]string) func(string) string { return func(k string) string { return m[k] } }
	for _, c := range []struct {
		m    map[string]string
		want bool
		err  bool
	}{
		{map[string]string{}, false, false},
		{map[string]string{"RECORDS_DEVELOPMENT_MODE": "synthetic-only"}, true, false},
		{map[string]string{"RECORDS_DEVELOPMENT_MODE": "synthetic-only", "RECORDS_TEST_MODE_PAYMENTS": "off"}, false, false},
		{map[string]string{"RECORDS_TEST_MODE_PAYMENTS": "on"}, true, false},
		{map[string]string{"RECORDS_TEST_MODE_PAYMENTS": "yes"}, false, true},
	} {
		got, err := testModePayments(env(c.m))
		if got != c.want || (err != nil) != c.err {
			t.Fatalf("%v: got %v %v", c.m, got, err)
		}
	}
}

func TestSeedDemoFlag(t *testing.T) {
	env := func(m map[string]string) func(string) string { return func(k string) string { return m[k] } }
	for _, tc := range []struct {
		vars map[string]string
		want bool
		err  bool
	}{
		{map[string]string{}, false, false},
		{map[string]string{"RECORDS_DEVELOPMENT_MODE": "synthetic-only"}, true, false},
		{map[string]string{"RECORDS_DEVELOPMENT_MODE": "synthetic-only", "RECORDS_SEED_DEMO": "off"}, false, false},
		{map[string]string{"RECORDS_SEED_DEMO": "on"}, false, true},
		{map[string]string{"RECORDS_DEVELOPMENT_MODE": "synthetic-only", "RECORDS_SEED_DEMO": "yes"}, false, true},
	} {
		got, err := seedDemo(env(tc.vars))
		if got != tc.want || (err != nil) != tc.err {
			t.Errorf("%v: got %v, %v", tc.vars, got, err)
		}
	}
}

// S-02: HTML/SPA routes must carry the same HSTS policy as /api/v2.
func TestRootHandlerSendsHSTSOnHTMLRoutes(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "index.html"), []byte("<!doctype html><title>Records</title>"), 0o600); err != nil {
		t.Fatal(err)
	}
	v2 := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Strict-Transport-Security", platform.HSTSHeaderValue)
	})
	legacy := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(204) })
	for _, static := range []string{dir, ""} {
		h := rootHandler(v2, legacy, static)
		paths := []string{"/records", "/myspace/records", "/records/workspace/holiday-calendar", "/", "/api/v2/me", "/api/legacy"}
		for _, p := range paths {
			for _, m := range []string{http.MethodGet, http.MethodHead} {
				rr := httptest.NewRecorder()
				h.ServeHTTP(rr, httptest.NewRequest(m, p, nil))
				if got := rr.Header().Get("Strict-Transport-Security"); got != platform.HSTSHeaderValue {
					t.Fatalf("static=%q %s %s: Strict-Transport-Security=%q, want %q", static, m, p, got, platform.HSTSHeaderValue)
				}
			}
		}
		if static != "" {
			rr := httptest.NewRecorder()
			h.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, "/myspace/records", nil))
			if rr.Code != 200 || !strings.Contains(rr.Body.String(), "Records") {
				t.Fatalf("/myspace/records did not serve the SPA shell: %d", rr.Code)
			}
		}
	}
}
