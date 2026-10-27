// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package formtsourceoutput

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

type fakeRunner struct {
	mu    sync.Mutex
	bad   bool
	fail  bool
	gate  chan bool
	calls int
}

func (f *fakeRunner) WorkerPin() string { return "test-pin" }
func (f *fakeRunner) Check(context.Context) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.bad {
		return errors.New("changed")
	}
	return nil
}
func (f *fakeRunner) Run(ctx context.Context, dir string, capture CapturedSource) error {
	f.mu.Lock()
	f.calls++
	f.mu.Unlock()
	if f.gate != nil {
		select {
		case <-f.gate:
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	if f.fail {
		return errors.New("failed")
	}
	return fixtureCapture(dir, f.WorkerPin(), capture)
}
func fixture(dir, pin string) error { return fixtureCapture(dir, pin, testCapture("demo")) }
func fixtureCapture(dir, pin string, capture CapturedSource) error {
	os.Mkdir(filepath.Join(dir, "final"), 0700)
	m := Manifest{Schema: "form-t-source-synthetic-artifacts-v1", Synthetic: true, Profile: ProfileID, Period: Period, EmployeeCount: 1, CompilerPin: CompilerPin, AdapterPin: AdapterPin, NativePin: NativePin, WorkerPin: pin}
	for _, p := range []string{"part-i", "part-ii"} {
		stem := "Form_T_Part_I_Synthetic"
		if p == "part-ii" {
			stem = "Form_T_Part_II_Synthetic"
		}
		for _, format := range []string{"xlsx", "pdf"} {
			b := []byte("mock artifact " + p + format)
			h := sha256.Sum256(b)
			mime := "application/pdf"
			if format == "xlsx" {
				mime = "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet"
			}
			a := Artifact{ID: p + "-" + format, Part: p, Format: format, FileName: stem + "." + format, MIME: mime, Bytes: int64(len(b)), SHA256: hex.EncodeToString(h[:])}
			os.WriteFile(filepath.Join(dir, "final", a.FileName), b, 0600)
			m.Artifacts = append(m.Artifacts, a)
		}
	}
	os.Mkdir(filepath.Join(dir, "review-previews"), 0700)
	for _, a := range m.Artifacts {
		body := []byte("\x89PNG\r\n\x1a\nmock " + a.ID)
		h := sha256.Sum256(body)
		p := Preview{ArtifactID: a.ID, FileName: a.ID + ".png", MIME: "image/png", Bytes: int64(len(body)), SHA256: hex.EncodeToString(h[:]), SourceSHA256: a.SHA256}
		os.WriteFile(filepath.Join(dir, "review-previews", p.FileName), body, 0600)
		m.Previews = append(m.Previews, p)
	}
	os.Mkdir(filepath.Join(dir, "typed"), 0700)
	for _, name := range []string{"compiler_request.json", "cell_plan.json"} {
		b, e := os.ReadFile("testdata/synthetic-source/" + name)
		if e != nil {
			return e
		}
		if e = os.WriteFile(filepath.Join(dir, "typed", name), b, 0600); e != nil {
			return e
		}
	}
	var e error
	m.SetPins, e = expectedSetPins(dir, pin, capture)
	if e != nil {
		return e
	}
	m.ArtifactSetSHA256 = artifactSetDigest(&m)
	m.PreviewSetSHA256 = previewSetDigest(&m)
	b, _ := json.Marshal(m)
	return os.WriteFile(filepath.Join(dir, "manifest.json"), b, 0600)
}
func setup(t *testing.T) (*Service, *fakeRunner) {
	t.Helper()
	f := &fakeRunner{}
	return New(f, &fakeProvider{}, func() bool { return true }, t.TempDir()), f
}
func request(s *Service, method, path, body string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, BasePath+path, strings.NewReader(body))
	r.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	s.ServeHTTP(w, r)
	return w
}
func body(id string) string {
	ref := testCapture("demo").SourceRef()
	b, _ := json.Marshal(map[string]string{"source_review_id": ref.ReviewID, "expected_review_digest": ref.ExpectedReviewDigest, "request_id": id})
	return string(b)
}

func submit(t *testing.T, s *Service, client, id string) Job {
	t.Helper()
	w := request(s, "POST", "/jobs?client_id="+client, body(id))
	if w.Code != 202 {
		t.Fatalf("post %d %s", w.Code, w.Body)
	}
	var j Job
	json.Unmarshal(w.Body.Bytes(), &j)
	return j
}

// terminal waits for the job to leave "running". The job runs on its own
// goroutine (hashing, previews, the review snapshot), so how long it takes
// depends on the machine's load: wait for the state, bounded only by a
// deadline far above any normal run, rather than by a fixed 0.5 s budget
// that a loaded full-suite run overshoots.
func terminal(t *testing.T, s *Service, id string) Job {
	t.Helper()
	deadline := time.Now().Add(2 * time.Minute)
	for {
		s.mu.Lock()
		j := *s.jobs[id]
		s.mu.Unlock()
		if j.Status != "running" {
			return j
		}
		if time.Now().After(deadline) {
			t.Fatalf("job %s still running after 2 minutes", id)
		}
		time.Sleep(5 * time.Millisecond)
	}
}
func TestSourceOutputCapabilities(t *testing.T) {
	s, _ := setup(t)
	w := request(s, "GET", "/capabilities?client_id=demo", "")
	if w.Code != 200 || !strings.Contains(w.Body.String(), ProfileID) {
		t.Fatal(w.Code, w.Body)
	}
}
func TestSourceOutputProductionGuardEveryRoute(t *testing.T) {
	s, _ := setup(t)
	s.enabled = func() bool { return false }
	for _, path := range []string{"/capabilities?client_id=demo", "/jobs?client_id=demo", "/jobs/" + uuid() + "?client_id=demo"} {
		if request(s, "GET", path, "").Code != 503 {
			t.Fatal(path)
		}
	}
}
func TestSourceOutputClientPartitionValidation(t *testing.T) {
	s, _ := setup(t)
	for _, q := range []string{"", "?client_id=", "?client_id=../x", "?client_id=a&client_id=b", "?client_id=a&extra=x", "?client_id=a&ignored=%zz", "?client_id=a;ignored=1"} {
		if request(s, "GET", "/capabilities"+q, "").Code != 400 {
			t.Fatal(q)
		}
	}
}
func TestSourceOutputOnlyReferenceRequestAccepted(t *testing.T) {
	s, _ := setup(t)
	good := body(uuid())
	for _, b := range []string{strings.Replace(good, "source_review_id", "SOURCE_REVIEW_ID", 1), strings.Replace(good, "request_id", "facts", 1), strings.TrimSuffix(good, "}") + `,"facts":{}}`, good + `{}`, `[]`, strings.TrimSuffix(good, "}") + `,"period":"2026-09"}`, strings.TrimSuffix(good, "}") + `,"source_review_id":"duplicate"}`} {
		if request(s, "POST", "/jobs?client_id=demo", b).Code != 400 {
			t.Fatal(b)
		}
	}
}
func TestSourceOutputIdempotencyAndBusy(t *testing.T) {
	s, f := setup(t)
	f.gate = make(chan bool)
	id := uuid()
	a := submit(t, s, "a", id)
	b := submit(t, s, "a", id)
	if a.ID != b.ID {
		t.Fatal("not idempotent")
	}
	if request(s, "POST", "/jobs?client_id=a", body(uuid())).Code != 409 {
		t.Fatal("busy")
	}
	close(f.gate)
	terminal(t, s, a.ID)
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.calls != 1 {
		t.Fatal(f.calls)
	}
}
func TestSourceOutputFourDownloadManifest(t *testing.T) {
	s, _ := setup(t)
	j := terminal(t, s, submit(t, s, "demo", uuid()).ID)
	j = acceptForTest(t, s, j)
	if j.Status != "ready" || len(j.Manifest.Artifacts) != 4 {
		t.Fatal(j)
	}
	for _, a := range j.Manifest.Artifacts {
		w := request(s, "GET", "/jobs/"+j.ID+"/files/"+a.ID+"?client_id=demo", "")
		if w.Code != 200 || w.Header().Get("X-Artifact-SHA256") != a.SHA256 || int64(w.Body.Len()) != a.Bytes {
			t.Fatal(a.ID, w.Code)
		}
	}
}
func TestSourceOutputCrossClientStatusAndDownload(t *testing.T) {
	s, _ := setup(t)
	j := terminal(t, s, submit(t, s, "a", uuid()).ID)
	for _, p := range []string{"/jobs/" + j.ID, "/jobs/" + j.ID + "/files/part-i-pdf"} {
		if request(s, "GET", p+"?client_id=b", "").Code != 404 {
			t.Fatal(p)
		}
	}
}
func TestSourceOutputNoDownloadsBeforeReady(t *testing.T) {
	s, f := setup(t)
	f.gate = make(chan bool)
	j := submit(t, s, "a", uuid())
	if request(s, "GET", "/jobs/"+j.ID+"/files/part-i-pdf?client_id=a", "").Code != 409 {
		t.Fatal("ready too soon")
	}
	close(f.gate)
	terminal(t, s, j.ID)
}
func TestSourceOutputFailureCannotPublish(t *testing.T) {
	s, f := setup(t)
	f.fail = true
	j := terminal(t, s, submit(t, s, "a", uuid()).ID)
	if j.Status != "failed" || j.Manifest != nil {
		t.Fatal(j)
	}
}
func TestSourceOutputCurrentnessAtCommit(t *testing.T) {
	s, f := setup(t)
	f.gate = make(chan bool)
	j := submit(t, s, "a", uuid())
	f.mu.Lock()
	f.bad = true
	f.mu.Unlock()
	close(f.gate)
	j = terminal(t, s, j.ID)
	if j.Status != "failed" {
		t.Fatal(j)
	}
}
func TestSourceOutputCurrentnessAtDownloadAndStatus(t *testing.T) {
	s, f := setup(t)
	j := terminal(t, s, submit(t, s, "a", uuid()).ID)
	f.mu.Lock()
	f.bad = true
	f.mu.Unlock()
	for _, p := range []string{"/jobs/" + j.ID, "/jobs/" + j.ID + "/files/part-i-pdf"} {
		if request(s, "GET", p+"?client_id=a", "").Code != 409 {
			t.Fatal(p)
		}
	}
}
func TestSourceOutputArtifactTamper(t *testing.T) {
	s, _ := setup(t)
	j := terminal(t, s, submit(t, s, "a", uuid()).ID)
	j = acceptForTest(t, s, j)
	os.WriteFile(filepath.Join(j.dir, "final", j.Manifest.Artifacts[0].FileName), []byte("tamper"), 0600)
	if request(s, "GET", "/jobs/"+j.ID+"/files/part-i-xlsx?client_id=a", "").Code != 409 {
		t.Fatal("tamper passed")
	}
}
func TestSourceOutputRetentionBound(t *testing.T) {
	s, _ := setup(t)
	for i := 0; i < maxJobs; i++ {
		terminal(t, s, submit(t, s, "a", uuid()).ID)
	}
	if request(s, "POST", "/jobs?client_id=a", body(uuid())).Code != 429 {
		t.Fatal("no cap")
	}
}
func TestSourceOutputUnknownPathsFail(t *testing.T) {
	s, _ := setup(t)
	for _, p := range []string{"/other", "/jobs/not-id", "/jobs/" + uuid() + "/files/../../x", "/jobs/" + uuid() + "/extra/x"} {
		if request(s, "GET", p+"?client_id=a", "").Code != 404 {
			t.Fatal(p)
		}
	}
}
func TestSourceOutputRejectIncompleteManifest(t *testing.T) {
	dir := t.TempDir()
	fixture(dir, "test-pin")
	os.Remove(filepath.Join(dir, "final", "Form_T_Part_I_Synthetic.pdf"))
	if _, e := loadManifest(dir, "test-pin", testCapture("demo")); e == nil {
		t.Fatal("missing passed")
	}
}
func TestSourceOutputRejectSwappedManifest(t *testing.T) {
	dir := t.TempDir()
	fixture(dir, "test-pin")
	p := filepath.Join(dir, "manifest.json")
	var m Manifest
	b, _ := os.ReadFile(p)
	json.Unmarshal(b, &m)
	m.Artifacts[0] = m.Artifacts[1]
	b, _ = json.Marshal(m)
	os.WriteFile(p, b, 0600)
	if _, e := loadManifest(dir, "test-pin", testCapture("demo")); e == nil {
		t.Fatal("duplicate passed")
	}
}
func TestSourceOutputRejectSymlinkArtifact(t *testing.T) {
	dir := t.TempDir()
	fixture(dir, "test-pin")
	p := filepath.Join(dir, "final", "Form_T_Part_I_Synthetic.pdf")
	data, _ := os.ReadFile(p)
	os.Remove(p)
	target := filepath.Join(dir, "target")
	os.WriteFile(target, data, 0600)
	os.Symlink(target, p)
	if _, e := loadManifest(dir, "test-pin", testCapture("demo")); e == nil {
		t.Fatal("symlink passed")
	}
}
func TestSourceOutputNoLegacyRendererImports(t *testing.T) {
	for _, n := range []string{"service.go", "worker.go"} {
		b, e := os.ReadFile(n)
		if e != nil {
			t.Fatal(e)
		}
		if strings.Contains(string(b), `"interim-registers/render"`) || strings.Contains(string(b), `"fitz"`) {
			t.Fatal("held renderer")
		}
	}
}

func TestSourceOutputLargeRequestRejected(t *testing.T) {
	s, _ := setup(t)
	if request(s, "POST", "/jobs?client_id=a", body(uuid())+strings.Repeat(" ", 4097)).Code != 400 {
		t.Fatal("oversize accepted")
	}
}
func TestSourceOutputCancelledProcessNotStarted(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if !errors.Is(process(ctx, []string{"--check-pins"}, nil), context.Canceled) {
		t.Fatal("cancel not honored")
	}
}
func TestSourceOutputProductionModeRevocationAtCommit(t *testing.T) {
	s, f := setup(t)
	f.gate = make(chan bool)
	var lock sync.Mutex
	enabled := true
	s.enabled = func() bool { lock.Lock(); defer lock.Unlock(); return enabled }
	j := submit(t, s, "a", uuid())
	lock.Lock()
	enabled = false
	lock.Unlock()
	close(f.gate)
	j = terminal(t, s, j.ID)
	if j.Status != "failed" {
		t.Fatal("revoked mode published")
	}
}

func TestSourceOutputSetPinsAndDigestBinding(t *testing.T) {
	for _, kind := range []string{"pin", "digest", "file"} {
		t.Run(kind, func(t *testing.T) {
			dir := t.TempDir()
			fixture(dir, "test-pin")
			p := filepath.Join(dir, "manifest.json")
			var m Manifest
			b, _ := os.ReadFile(p)
			json.Unmarshal(b, &m)
			if kind == "pin" {
				m.SetPins["population_digest"] = "other"
			} else if kind == "digest" {
				m.ArtifactSetSHA256 = "wrong"
			} else {
				m.Artifacts[0].Bytes++
			}
			b, _ = json.Marshal(m)
			os.WriteFile(p, b, 0600)
			if _, e := loadManifest(dir, "test-pin", testCapture("demo")); e == nil {
				t.Fatal("set binding passed tamper")
			}
		})
	}
}

func acceptanceBody(j Job, id string) string {
	b, _ := json.Marshal(map[string]any{"request_id": id, "artifact_set_sha256": j.Manifest.ArtifactSetSHA256, "review_snapshot_sha256": j.Review.SnapshotSHA256, "acknowledgment_version": acknowledgmentVersion, "reviewed_artifact_ids": []string{"part-i-xlsx", "part-i-pdf", "part-ii-xlsx", "part-ii-pdf"}, "declaration": true})
	return string(b)
}
func acceptForTest(t *testing.T, s *Service, j Job) Job {
	t.Helper()
	if j.Status != "ready" {
		t.Fatal("job not ready", j.Status)
	}
	w := request(s, "POST", "/jobs/"+j.ID+"/review-acceptance?client_id="+j.client, acceptanceBody(j, uuid()))
	if w.Code != 200 {
		t.Fatal(w.Code, w.Body)
	}
	s.mu.Lock()
	out := *s.jobs[j.ID]
	s.mu.Unlock()
	return out
}
