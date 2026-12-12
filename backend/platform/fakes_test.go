package platform

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"interim-registers/workforce"
)

// ---------- fakes ----------

type fakeLib struct{ entries []workforce.FormatEntry }

func (f fakeLib) All() []workforce.FormatEntry { return f.entries }
func (f fakeLib) Get(id string) (workforce.FormatEntry, bool) {
	for _, e := range f.entries {
		if e.ID == id {
			return e, true
		}
	}
	return workforce.FormatEntry{}, false
}

const failFormat = "pf-central-form-12a"

func newFakeLib() fakeLib {
	col := []workforce.Column{{Key: "c01", Label: "Sl. No.", Binding: "calc.serial"}, {Key: "c02", Label: "Name", Binding: "emp.name"}, {Key: "c03", Label: "Remarks", Binding: ""}}
	return fakeLib{entries: []workforce.FormatEntry{
		{ID: "se-karnataka-form-t", ActCode: "se", Act: "Karnataka Shops and Commercial Establishments Act, 1961", State: "Karnataka", FormCode: "Form T", Title: "Combined muster roll cum register of wages", Regime: "pre_code", EstTypes: []string{"shop", "commercial"}, Columns: col},
		{ID: "lc-karnataka-wage-register", ActCode: "code_wages", State: "Karnataka", FormCode: "Form I", Title: "Register of wages (Labour Code)", Regime: "labour_code", EstTypes: []string{"shop", "commercial"}, Columns: col},
		{ID: "clra-tamil-nadu-form-xxiii", ActCode: "clra", State: "Tamil Nadu", FormCode: "Form XXIII", Title: "Register of / overtime: ..\\workmen", Regime: "pre_code", EstTypes: []string{"contractor_site"}, Columns: col},
		{ID: "factories-maharashtra-form-25", ActCode: "factories", State: "Maharashtra", FormCode: "Form 25", Title: "Muster roll", Regime: "pre_code", EstTypes: []string{"factory"}, Columns: col},
		{ID: failFormat, ActCode: "pf", State: "Central", FormCode: "Form 12A", Title: "Statement of contribution", Regime: "pre_code", EstTypes: []string{"shop", "commercial", "factory", "contractor_site"}, Columns: col},
	}}
}

type fakeRenderer struct {
	mu   sync.Mutex
	reqs []workforce.RenderRequest
}

func (f *fakeRenderer) Render(ctx context.Context, r workforce.RenderRequest) (*workforce.RenderResult, error) {
	f.mu.Lock()
	f.reqs = append(f.reqs, r)
	f.mu.Unlock()
	if r.Entry.ID == failFormat {
		return nil, errors.New("synthetic render failure")
	}
	pdf := []byte("%PDF-1.4\n% fake " + r.Entry.ID + " " + r.Period + " " + r.Location.Name + "\n")
	var missing []workforce.MissingFact
	for range r.Employees {
		missing = append(missing, workforce.MissingFact{FormatID: r.Entry.ID, Column: "Remarks", Binding: "", Reason: "unbound_column"})
	}
	return &workforce.RenderResult{PDF: pdf, XLSX: []byte("PK fake xlsx"), PDFSHA256: sha256Hex(pdf), Pages: 1, Missing: missing}, nil
}

func (f *fakeRenderer) requests() []workforce.RenderRequest {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]workforce.RenderRequest(nil), f.reqs...)
}

type fakeCompliance struct{}

func (fakeCompliance) Regime(p string) string {
	switch {
	case p < "2025-11":
		return "pre_code"
	case p == "2025-11":
		return "transition"
	}
	return "labour_code"
}

func (fakeCompliance) Validate(ds workforce.Dataset, locs []workforce.Location, periods []string, tier string) workforce.ValidationReport {
	return workforce.ValidationReport{Tier: tier, Regime: "labour_code", ChecksRun: len(ds.Months), ChecksPassed: len(ds.Months),
		Findings: []workforce.Finding{}, LockedByTier: map[string]int{}, Unchecked: []string{},
		Parameters: []workforce.ParamUse{{Key: "epf.wage_ceiling", Value: "15000.00", EffectiveFrom: "2014-09-01",
			Provenance: workforce.Provenance{Source: "fake", Status: "official_verified"}}}}
}

// Resolve mimics the format-regime rule: pre-code state formats remain in
// use (Karnataka has no final Labour Code rules in the fake).
func (fakeCompliance) Resolve(lib workforce.Library, locs []workforce.Location, req workforce.BundleRequest) []workforce.Applicability {
	var out []workforce.Applicability
	for _, l := range locs {
		for _, p := range periodsBetween(req.PeriodFrom, req.PeriodTo) {
			for _, e := range lib.All() {
				if len(req.FormatIDs) > 0 && !contains(req.FormatIDs, e.ID) {
					continue
				}
				if len(req.ActCodes) > 0 && !contains(req.ActCodes, e.ActCode) {
					continue
				}
				if e.State != l.State && e.State != "Central" {
					continue
				}
				a := workforce.Applicability{FormatID: e.ID, LocationID: l.ID, Period: p, State: "applicable", Reason: "establishment type matches"}
				if e.Regime == "labour_code" {
					a.State, a.Reason = "not_applicable", "Pre-code state format used: "+l.State+" final Labour Code rules not notified (per research, drafts only)"
				} else if e.Regime == "pre_code" && e.State == l.State && p >= "2025-11" {
					a.Reason = "Pre-code state format used: " + l.State + " final Labour Code rules not notified (per research, drafts only)"
				}
				out = append(out, a)
			}
		}
	}
	return out
}

func (fakeCompliance) Restructure(ds workforce.Dataset, period string) workforce.RestructureReport {
	return workforce.RestructureReport{Period: period, Summary: map[string]string{"employees": "0"}, Caveats: []string{"fake"}}
}

// ---------- harness ----------

type testEnv struct {
	t     *testing.T
	srv   *Server
	http  *httptest.Server
	rend  *fakeRenderer
	clock *testClock
	dir   string
}

type testClock struct {
	mu sync.Mutex
	t  time.Time
}

func (c *testClock) Now() time.Time { c.mu.Lock(); defer c.mu.Unlock(); return c.t }
func (c *testClock) Advance(d time.Duration) {
	c.mu.Lock()
	c.t = c.t.Add(d)
	c.mu.Unlock()
}

func newEnv(t *testing.T) *testEnv {
	t.Helper()
	dir := t.TempDir()
	return newEnvAt(t, dir, &testClock{t: time.Date(2026, 10, 18, 9, 0, 0, 0, time.UTC)})
}

func newEnvAt(t *testing.T, dir string, clock *testClock) *testEnv {
	t.Helper()
	rend := &fakeRenderer{}
	srv, err := NewServer(Config{DataDir: dir, Clock: clock.Now, TestModePayments: true}, newFakeLib(), rend, fakeCompliance{})
	if err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	mux.Handle("/api/v2/", srv.Handler())
	hs := httptest.NewServer(mux)
	e := &testEnv{t: t, srv: srv, http: hs, rend: rend, clock: clock, dir: dir}
	t.Cleanup(func() { hs.Close(); srv.Close() })
	return e
}

type client struct {
	e    *testEnv
	c    *http.Client
	csrf string
	org  string
}

func (e *testEnv) client() *client {
	jar, _ := cookiejar.New(nil)
	return &client{e: e, c: &http.Client{Jar: jar}}
}

type resp struct {
	Status int
	Body   []byte
	Header http.Header
}

func (r resp) json(t *testing.T) map[string]any {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal(r.Body, &m); err != nil {
		t.Fatalf("not JSON (%d): %s", r.Status, r.Body)
	}
	return m
}

func (c *client) raw(method, path string, body io.Reader, ctype string, hdr map[string]string) resp {
	c.e.t.Helper()
	req, _ := http.NewRequest(method, c.e.http.URL+"/api/v2"+path, body)
	if ctype != "" {
		req.Header.Set("Content-Type", ctype)
	}
	for k, v := range hdr {
		req.Header.Set(k, v)
	}
	res, err := c.c.Do(req)
	if err != nil {
		c.e.t.Fatal(err)
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(res.Body)
	return resp{Status: res.StatusCode, Body: b, Header: res.Header}
}

// do sends JSON with the client's CSRF token.
func (c *client) do(method, path string, body any) resp {
	c.e.t.Helper()
	var rd io.Reader
	ct := ""
	if body != nil {
		b, _ := json.Marshal(body)
		rd, ct = bytes.NewReader(b), "application/json"
	}
	h := map[string]string{}
	if c.csrf != "" {
		h["X-CSRF-Token"] = c.csrf
	}
	return c.raw(method, path, rd, ct, h)
}

func (c *client) register(email string) resp {
	c.e.t.Helper()
	r := c.do("POST", "/auth/register", map[string]any{"consent": true, "notice_version": PrivacyNoticeVersion, "name": "Test User", "email": email, "password": "correct horse battery", "org_name": "Synthetic Org " + email, "org_kind": "company"})
	if r.Status == http.StatusCreated {
		m := r.json(c.e.t)
		c.csrf = m["csrf"].(string)
		c.org = m["org"].(map[string]any)["id"].(string)
	}
	return r
}

func (c *client) mustRegister(email string) *client {
	c.e.t.Helper()
	if r := c.register(email); r.Status != http.StatusCreated {
		c.e.t.Fatalf("register: %d %s", r.Status, r.Body)
	}
	return c
}

func (c *client) upload(filename string, data []byte) resp {
	c.e.t.Helper()
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	_ = mw.WriteField("consent", "true")
	_ = mw.WriteField("notice_version", PrivacyNoticeVersion)
	fw, _ := mw.CreateFormFile("file", filename)
	fw.Write(data)
	mw.Close()
	return c.raw("POST", "/datasets/upload", &buf, mw.FormDataContentType(), map[string]string{"X-CSRF-Token": c.csrf})
}

func (c *client) sample() string {
	c.e.t.Helper()
	r := c.do("POST", "/datasets/sample", map[string]any{"template": "demo"})
	if r.Status != http.StatusCreated {
		c.e.t.Fatalf("sample: %d %s", r.Status, r.Body)
	}
	return r.json(c.e.t)["id"].(string)
}

func (c *client) waitBundle(id string) map[string]any {
	c.e.t.Helper()
	deadline := time.Now().Add(15 * time.Second)
	for time.Now().Before(deadline) {
		r := c.do("GET", "/bundles/"+id, nil)
		m := r.json(c.e.t)
		switch m["status"] {
		case "done", "partial", "failed":
			return m
		}
		time.Sleep(10 * time.Millisecond)
	}
	c.e.t.Fatalf("bundle %s did not finish", id)
	return nil
}

func hasPrefixAny(s string, ps ...string) bool {
	for _, p := range ps {
		if strings.HasPrefix(s, p) {
			return true
		}
	}
	return false
}
