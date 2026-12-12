package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"interim-registers/access"
	"interim-registers/render"
	"interim-registers/storage"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

// All synthetic identity, directory, registry, policy and object adapters are test-only.
// Test identity is selected by an opaque fixture cookie; no production header adapter.
type appFixture struct {
	denyDatasetAuthority                           bool
	mu                                             sync.Mutex
	now                                            time.Time
	binding                                        ScopeBinding
	versions                                       []storage.Version
	objects                                        map[string][]byte
	revoked, deny, failCommit, failObject, corrupt bool
	grants                                         map[string][]access.Grant
	renderCalls                                    int
	renderHook                                     func()
	handler                                        http.Handler
}

func (f *appFixture) AuthorizeDatasetAcceptance(_ context.Context, p access.Principal, b ScopeBinding) error {
	if f.denyDatasetAuthority || p.Subject() != "maker" || b.Pin != f.binding.Pin {
		return errApplication
	}
	return nil
}
func (f *appFixture) ValidateConfiguration() error { return nil }
func (f *appFixture) Authenticate(_ context.Context, r *http.Request) (access.Identity, error) {
	c, e := r.Cookie("fixture-session")
	if e != nil || f.grants[c.Value] == nil {
		return access.Identity{}, access.ErrDenied
	}
	return access.Identity{Subject: c.Value, Issuer: "fixture", Audience: "fixture", SessionID: c.Value, ExpiresAt: f.now.Add(time.Hour), AuthenticatedAt: f.now, MFA: true}, nil
}
func (f *appFixture) Lookup(_ context.Context, s string) ([]access.Grant, error) {
	return f.grants[s], nil
}
func (f *appFixture) SessionActive(context.Context, string, string) (bool, error) {
	return !f.revoked, nil
}
func (f *appFixture) Resolve(_ context.Context, _ access.Principal, id string) (ScopeBinding, error) {
	if id != f.binding.BatchID {
		return ScopeBinding{}, errApplication
	}
	b := f.binding
	b.Sites = append([]string(nil), b.Sites...)
	return b, nil
}
func (f *appFixture) WithCurrent(_ context.Context, _ access.Principal, _ access.Action, b ScopeBinding, fn func() error) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.deny || f.revoked || b.Pin != f.binding.Pin || b.SourceDigest != f.binding.SourceDigest {
		return errApplication
	}
	return fn()
}
func cloneVersion(v storage.Version) storage.Version {
	raw, _ := json.Marshal(v)
	var c storage.Version
	json.Unmarshal(raw, &c)
	return c
}
func (f *appFixture) Load(ctx context.Context, id string, revision int64) (storage.Version, error) {
	if _, e := (ApplicationStorageAuthenticator{}).Authenticate(ctx); e != nil {
		return storage.Version{}, e
	}
	if id != f.binding.BatchID {
		return storage.Version{}, storage.ErrNotFound
	}
	if revision == 0 {
		revision = int64(len(f.versions))
	}
	if revision < 1 || int(revision) > len(f.versions) {
		return storage.Version{}, storage.ErrNotFound
	}
	return cloneVersion(f.versions[revision-1]), nil
}
func (f *appFixture) Commit(ctx context.Context, c storage.Change) (int64, error) {
	s, e := (ApplicationStorageAuthenticator{}).Authenticate(ctx)
	if e != nil {
		return 0, e
	}
	sites, e := (ApplicationResourceSites{}).ResourceSites(ctx, s, c)
	if e != nil || len(sites) != 2 {
		return 0, storage.ErrUnauthorized
	}
	if f.failCommit {
		return 0, errors.New("synthetic database failure")
	}
	if c.ExpectedRevision != int64(len(f.versions)) {
		return 0, storage.ErrConflict
	}
	reviewEnvelope, _ := json.Marshal(struct {
		Actor  string          `json:"actor"`
		Detail json.RawMessage `json:"detail"`
	}{s.Actor, c.Review})
	v := cloneVersion(storage.Version{Revision: c.ExpectedRevision + 1, Snapshot: c.Snapshot, Artifacts: c.Artifacts, Documents: []storage.Document{{Kind: "review", ID: "commit", Payload: reviewEnvelope}}})
	f.versions = append(f.versions, v)
	return v.Revision, nil
}
func (f *appFixture) PutIfAbsent(_ context.Context, _ storage.Scope, key, digest string, size int64, r io.Reader) error {
	if f.failObject {
		return errors.New("synthetic object failure")
	}
	raw, e := io.ReadAll(r)
	if e != nil || hash(raw) != digest || int64(len(raw)) != size {
		return errApplication
	}
	if old, ok := f.objects[key]; ok && !bytes.Equal(old, raw) {
		return errApplication
	}
	f.objects[key] = raw
	return nil
}
func (f *appFixture) Open(_ context.Context, _ storage.Scope, key string) (io.ReadCloser, error) {
	raw, ok := f.objects[key]
	if !ok {
		return nil, errApplication
	}
	if f.corrupt {
		raw = []byte("corrupted")
	}
	return io.NopCloser(bytes.NewReader(raw)), nil
}
func newAppFixture(t *testing.T) *appFixture {
	t.Helper()
	f := &appFixture{now: time.Date(2026, 10, 17, 12, 0, 0, 0, time.UTC), objects: map[string][]byte{}, grants: map[string][]access.Grant{}}
	b := fixture("100", "monthly")
	b.ID = "synthetic-b"
	b.ClientID = "org"
	b.Revision = 1
	// Two represented sites, both requiring grants.
	second := b.Tables[0].Rows[0]
	second.Values = map[string]string{"employee_id": "synthetic-2", "establishment": "second-site", "gross_wages": "200", "currency": "INR"}
	second.RowNumber = 3
	b.Tables[0].Rows = append(b.Tables[0].Rows, second)
	b.Tables[0].Headers = append(b.Tables[0].Headers, "employee_name", "attendance_days")
	b.Tables[0].Mappings["employee_name"] = "employee_name"
	b.Tables[0].Mappings["attendance_days"] = "attendance_days"
	for i := range b.Tables[0].Rows {
		b.Tables[0].Rows[i].Values["employee_name"] = "Synthetic Person"
		b.Tables[0].Rows[i].Values["attendance_days"] = "20"
	}

	raw, _ := json.Marshal(b)
	f.versions = []storage.Version{{Revision: 1, Snapshot: raw}}
	f.binding = ScopeBinding{Tenant: "tenant", Organization: "org", BatchID: b.ID, Pin: "scope-policy-source-v1", SourceDigest: hash(raw), Sites: []string{"first", "second"}, SourceRevision: 1, Synthetic: true}
	// Existing preparation tests start with an explicitly preaccepted synthetic source.
	_, datasetDigest, e := canonicalReport(f.versions[0], f.binding)
	if e != nil {
		t.Fatal(e)
	}
	detail := canonicalReview{canonicalReviewOperation, datasetDigest, f.binding.Pin, f.binding.SourceDigest, f.binding.SourceRevision, f.now.Format(time.RFC3339Nano)}
	accepted, _ := json.Marshal(struct {
		Actor  string          `json:"actor"`
		Detail canonicalReview `json:"detail"`
	}{"maker", detail})
	f.versions[0].Documents = []storage.Document{{Kind: "review", ID: "commit", Payload: accepted}}
	for subject, role := range map[string]access.Role{"maker": access.Maker, "reviewer": access.Reviewer, "billing": access.Billing, "subset": access.Maker, "foreign": access.Maker} {
		for _, site := range []string{"first", "second"} {
			if subject == "subset" && site == "second" {
				continue
			}
			tenant := "tenant"
			if subject == "foreign" {
				tenant = "other"
			}
			f.grants[subject] = append(f.grants[subject], access.Grant{Scope: access.Scope{Tenant: tenant, Organization: "org", Site: site}, Role: role, ExpiresAt: f.now.Add(time.Hour)})
		}
	}
	svc, e := access.New(access.Config{Issuer: "fixture", Audience: "fixture", Adapter: f, Directory: f, Assurance: access.StrictAssurance{MaxAge: time.Hour}})
	if e != nil {
		t.Fatal(e)
	}
	a := &Application{Access: svc, DatasetAuthority: f, Registry: f, Fence: f, Repository: f, Objects: f, Clock: func() time.Time { return f.now }, Render: func(_ context.Context, r render.Request) (render.Result, error) {
		f.renderCalls++
		if f.renderHook != nil {
			f.renderHook()
		}
		pdf := []byte("synthetic PDF " + r.ManifestHash)
		xlsx := []byte("synthetic XLSX " + r.ManifestHash)
		return render.Result{PDF: pdf, XLSX: xlsx, PDFSHA256: hash(pdf), XLSXSHA256: hash(xlsx)}, nil
	}}
	f.handler, e = NewHandler(a)
	if e != nil {
		t.Fatal(e)
	}
	return f
}
func (f *appFixture) request(method, path, user, body, match string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, path, strings.NewReader(body))
	if user != "" {
		r.AddCookie(&http.Cookie{Name: "fixture-session", Value: user})
	}
	if match != "" {
		r.Header.Set("If-Match", match)
	}
	w := httptest.NewRecorder()
	f.handler.ServeHTTP(w, r)
	return w
}
func TestApplicationPrivatePrepareExactPreviewReview(t *testing.T) {
	f := newAppFixture(t)
	w := f.request("POST", "/api/batches/synthetic-b/prepare", "maker", "", "")
	if w.Code != 201 {
		t.Fatalf("prepare %d %s", w.Code, w.Body)
	}
	var b Batch
	json.Unmarshal(f.versions[1].Snapshot, &b)
	o := b.Outputs[0]
	if o.LegalQualification || strings.Contains(string(o.Manifest), `"tables"`) {
		t.Fatal("qualification or raw source projection")
	}
	if w = f.request("GET", "/api/batches/synthetic-b/preview.pdf", "reviewer", "", ""); w.Code != 200 || hash(w.Body.Bytes()) != o.PDFHash {
		t.Fatalf("preview %d %s", w.Code, w.Body)
	}
	match := `"` + artifactSetDigest(o) + `"`
	if w = f.request("POST", "/api/batches/synthetic-b/review", "reviewer", "", match); w.Code != 201 {
		t.Fatalf("review %d %s", w.Code, w.Body)
	}
	json.Unmarshal(f.versions[2].Snapshot, &b)
	if b.Outputs[0].Reviews[0].Actor != "reviewer" {
		t.Fatal("untrusted attribution")
	}
	if w = f.request("POST", "/api/batches/synthetic-b/prepare", "maker", "", ""); w.Code != 200 || f.renderCalls != 1 {
		t.Fatalf("retry %d render=%d", w.Code, f.renderCalls)
	}

	if w = f.request("GET", "/api/batches/synthetic-b/preview.pdf", "reviewer", "", ""); w.Code != 200 || hash(w.Body.Bytes()) != o.PDFHash {
		t.Fatal("review changed exact preview")
	}
}
func TestApplicationDeniesAuthorityForgeryAndUnsupportedRoutes(t *testing.T) {
	for _, user := range []string{"", "subset", "foreign", "billing"} {
		t.Run(user, func(t *testing.T) {
			f := newAppFixture(t)
			w := f.request("POST", "/api/batches/synthetic-b/prepare", user, "", "")
			if w.Code < 400 || len(f.versions) != 1 || f.renderCalls != 0 {
				t.Fatalf("allowed %s", user)
			}
		})
	}
	for _, path := range []string{"/api/candidates", "/api/batches/synthetic-b/publish", "/api/batches/synthetic-b/download.pdf", "/api/batches/synthetic-b/history", "/api/batches/synthetic-b/prepare?client_id=org"} {
		f := newAppFixture(t)
		if w := f.request("POST", path, "maker", "", ""); w.Code < 400 {
			t.Fatal(path)
		}
	}
	for _, body := range []string{`{"actor":"reviewer"}`, `{"paid":true}`, `{"allow":true}`, `{"site_ids":["first"]}`} {
		f := newAppFixture(t)
		if w := f.request("POST", "/api/batches/synthetic-b/prepare", "maker", body, ""); w.Code != 400 {
			t.Fatal(body)
		}
	}
	if _, e := NewHandler(&Application{}); e == nil {
		t.Fatal("missing dependencies allowed")
	}
	if _, e := (ApplicationStorageAuthenticator{}).Authenticate(context.Background()); e == nil {
		t.Fatal("unsealed context allowed")
	}
}
func TestApplicationFencesFailuresAndImmutableBytes(t *testing.T) {
	for _, failure := range []string{"policy", "revoked", "source", "cas", "object", "database", "renderer-corrupt"} {
		t.Run(failure, func(t *testing.T) {
			f := newAppFixture(t)
			original := append([]byte(nil), f.versions[0].Snapshot...)
			f.renderHook = func() {
				switch failure {
				case "policy":
					f.binding.Pin = "changed"
				case "revoked":
					f.revoked = true
				case "source":
					f.binding.SourceDigest = "changed"
				case "cas":
					f.versions = append(f.versions, cloneVersion(f.versions[0]))
				case "object":
					f.failObject = true
				case "database":
					f.failCommit = true
				case "renderer-corrupt":
					f.corrupt = true
				}
			}
			w := f.request("POST", "/api/batches/synthetic-b/prepare", "maker", "", "")
			if f.renderCalls != 1 {
				t.Fatal("failure injection never reached rendering")
			}
			if w.Code < 400 {
				t.Fatalf("failure exposed result %s", w.Body)
			}
			if !bytes.Equal(original, f.versions[0].Snapshot) {
				t.Fatal("historical bytes altered")
			}
			var b Batch
			json.Unmarshal(f.versions[len(f.versions)-1].Snapshot, &b)
			if len(b.Outputs) != 0 {
				t.Fatal("half-result visible")
			}
		})
	}
	f := newAppFixture(t)
	f.request("POST", "/api/batches/synthetic-b/prepare", "maker", "", "")
	f.deny = true
	if w := f.request("GET", "/api/batches/synthetic-b/preview.pdf", "maker", "", ""); w.Code < 400 || bytes.Contains(w.Body.Bytes(), []byte("synthetic PDF")) {
		t.Fatal("disclosure after revocation")
	}
}
func TestApplicationIndependentReviewAndExactHash(t *testing.T) {
	f := newAppFixture(t)
	f.request("POST", "/api/batches/synthetic-b/prepare", "maker", "", "")
	var b Batch
	json.Unmarshal(f.versions[1].Snapshot, &b)
	match := `"` + artifactSetDigest(b.Outputs[0]) + `"`
	// Even a maker with reviewer grants cannot approve their own preparation.
	f.grants["maker"] = append(f.grants["maker"], f.grants["reviewer"]...)
	for _, test := range []struct{ user, match string }{{"maker", match}, {"reviewer", "wrong"}, {"billing", match}} {
		if w := f.request("POST", "/api/batches/synthetic-b/review", test.user, "", test.match); w.Code < 400 {
			t.Fatal("invalid acceptance")
		}
	}
	f.corrupt = true
	if w := f.request("POST", "/api/batches/synthetic-b/review", "reviewer", "", match); w.Code < 400 {
		t.Fatal("corrupt acceptance")
	}
}

func TestApplicationRealRendererSyntheticSequence(t *testing.T) {
	requireDraftRenderer(t)
	f := newAppFixture(t)
	svc, e := access.New(access.Config{Issuer: "fixture", Audience: "fixture", Adapter: f, Directory: f, Assurance: access.StrictAssurance{MaxAge: time.Hour}})
	if e != nil {
		t.Fatal(e)
	}
	f.handler, e = NewHandler(&Application{Access: svc, DatasetAuthority: f, Registry: f, Fence: f, Repository: f, Objects: f, Clock: func() time.Time { return f.now }, Render: func(ctx context.Context, r render.Request) (render.Result, error) {
		out, e := render.Generate(ctx, r)
		if e != nil {
			return render.Result{}, e
		}
		return *out, nil
	}})
	if e != nil {
		t.Fatal(e)
	}
	w := f.request("POST", "/api/batches/synthetic-b/prepare", "maker", "", "")
	if w.Code != 201 {
		t.Fatalf("real render %d %s", w.Code, w.Body)
	}
	w = f.request("GET", "/api/batches/synthetic-b/preview.pdf", "reviewer", "", "")
	if w.Code != 200 || !bytes.HasPrefix(w.Body.Bytes(), []byte("%PDF-")) {
		t.Fatalf("real PDF %d", w.Code)
	}
	var b Batch
	json.Unmarshal(f.versions[1].Snapshot, &b)
	o := b.Outputs[0]
	if hash(w.Body.Bytes()) != o.PDFHash {
		t.Fatal("real PDF integrity")
	}
	for key, raw := range f.objects {
		if strings.HasSuffix(key, ".xlsx") && (!bytes.HasPrefix(raw, []byte("PK")) || hash(raw) != o.XLSXHash) {
			t.Fatal("real XLSX integrity")
		}
	}
	if w = f.request("POST", "/api/batches/synthetic-b/review", "reviewer", "", `"`+artifactSetDigest(o)+`"`); w.Code != 201 {
		t.Fatalf("real review %d", w.Code)
	}
}

func TestApplicationLocalFenceRevocationOrdering(t *testing.T) {
	f := newAppFixture(t)
	entered := make(chan struct{})
	resume := make(chan struct{})
	done := make(chan *httptest.ResponseRecorder, 1)
	f.renderHook = func() { close(entered); <-resume }
	go func() { done <- f.request("POST", "/api/batches/synthetic-b/prepare", "maker", "", "") }()
	<-entered
	f.mu.Lock()
	f.revoked = true
	f.mu.Unlock()
	close(resume)
	if w := <-done; w.Code < 400 || len(f.versions) != 1 {
		t.Fatal("revocation before commit did not deny")
	}
}
