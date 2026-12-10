package main

import (
	"bytes"
	"encoding/json"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"interim-registers/platform"
)

// The real legacy handler behind the platform sign-in, wired by buildV2 as
// main does: anonymous requests get 401, and each organisation only sees
// the runs of its own partition whatever client_id the browser sends.
func TestLegacyAPIRequiresSignInEndToEnd(t *testing.T) {
	oldStore, oldDir, oldGate := store, dataDir, legacyGate
	defer func() { store, dataDir, legacyGate = oldStore, oldDir, oldGate }()
	dataDir = t.TempDir()
	store = Store{Batches: map[string]*Batch{}, Profiles: map[string]Profile{}}
	env := map[string]string{"RECORDS_FORMATS_DIR": filepath.Join("..", "formats", "source")}
	v2, closeV2, err := buildV2(dataDir, func(k string) string { return env[k] })
	if err != nil {
		t.Fatal(err)
	}
	defer closeV2()
	hs := httptest.NewServer(rootHandler(v2, legacyGate(http.HandlerFunc(handler)), ""))
	defer hs.Close()

	type cl struct {
		c    *http.Client
		csrf string
	}
	do := func(c *cl, method, path string, body io.Reader, ctype string) (int, []byte) {
		req, _ := http.NewRequest(method, hs.URL+path, body)
		if ctype != "" {
			req.Header.Set("Content-Type", ctype)
		}
		if c != nil && c.csrf != "" {
			req.Header.Set("X-CSRF-Token", c.csrf)
		}
		hc := http.DefaultClient
		if c != nil {
			hc = c.c
		}
		res, err := hc.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		b, _ := io.ReadAll(res.Body)
		return res.StatusCode, b
	}
	register := func(email string) *cl {
		jar, _ := cookiejar.New(nil)
		c := &cl{c: &http.Client{Jar: jar}}
		b, _ := json.Marshal(map[string]any{"consent": true, "notice_version": platform.PrivacyNoticeVersion, "name": "Legacy Tester", "email": email, "password": "correct horse battery", "org_name": "Synthetic " + email, "org_kind": "company"})
		st, body := do(c, "POST", "/api/v2/auth/register", bytes.NewReader(b), "application/json")
		if st != 201 {
			t.Fatalf("register %s: %d %s", email, st, body)
		}
		var m map[string]any
		_ = json.Unmarshal(body, &m)
		c.csrf, _ = m["csrf"].(string)
		return c
	}
	if st, _ := do(nil, "GET", "/api/health", nil, ""); st != 200 {
		t.Fatalf("health: %d", st)
	}
	for _, p := range []string{"/api/fields", "/api/batches?client_id=workspace", "/api/mapping-templates?client_id=workspace"} {
		if st, body := do(nil, "GET", p, nil, ""); st != 401 {
			t.Fatalf("anonymous %s: %d %s", p, st, body)
		}
	}
	a, b := register("legacy-e2e-a@example.com"), register("legacy-e2e-b@example.com")
	var key struct {
		ClientID string `json:"client_id"`
	}
	st, body := do(a, "GET", "/api/session-client", nil, "")
	if st != 200 || json.Unmarshal(body, &key) != nil || key.ClientID == "" {
		t.Fatalf("session-client: %d %s", st, body)
	}
	if st, body := do(a, "GET", "/api/fields", nil, ""); st != 200 || !strings.Contains(string(body), "employee") {
		t.Fatalf("fields signed in: %d %.200s", st, body)
	}
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	_ = mw.WriteField("client_id", "workspace")
	_ = mw.WriteField("period", "2026-09")
	fw, _ := mw.CreateFormFile("files[]", "wages.csv")
	_, _ = fw.Write([]byte("employee_id,employee_name,gross_wages\nE1,Asha,1000\n"))
	_ = mw.Close()
	if st, body := do(a, "POST", "/api/batches", &buf, mw.FormDataContentType()); st != 201 && st != 200 {
		t.Fatalf("upload: %d %.300s", st, body)
	}
	list := func(c *cl, asked string) []map[string]any {
		st, body := do(c, "GET", "/api/batches?client_id="+asked, nil, "")
		if st != 200 {
			t.Fatalf("list: %d %s", st, body)
		}
		var r struct {
			Batches []map[string]any `json:"batches"`
		}
		_ = json.Unmarshal(body, &r)
		return r.Batches
	}
	got := list(a, "anything")
	if len(got) != 1 || got[0]["client_id"] != key.ClientID {
		t.Fatalf("org A runs: %+v (key %s)", got, key.ClientID)
	}
	if got := list(b, key.ClientID); len(got) != 0 {
		t.Fatalf("org B sees org A's runs by naming its key: %+v", got)
	}
	id, _ := got[0]["id"].(string)
	if st, _ := do(b, "GET", "/api/batches/"+id+"?client_id="+key.ClientID, nil, ""); st != 404 {
		t.Fatalf("org B opened org A's run: %d", st)
	}
	if st, _ := do(a, "GET", "/api/batches/"+id+"?client_id=whatever", nil, ""); st != 200 {
		t.Fatalf("org A reopen: %d", st)
	}
}
