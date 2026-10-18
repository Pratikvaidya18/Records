package formtsourceoutput

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
)

func pending(t *testing.T) (*Service, Job) {
	t.Helper()
	s, _ := setup(t)
	j := terminal(t, s, submit(t, s, "review-client", uuid()).ID)
	if j.Review == nil || j.Review.State != "pending" {
		t.Fatal(j)
	}
	return s, j
}
func TestSourceOutputReviewRequiredNoReadOrDownloadAutoAccepts(t *testing.T) {
	s, j := pending(t)
	for _, a := range j.Manifest.Artifacts {
		if w := request(s, "GET", "/jobs/"+j.ID+"/files/"+a.ID+"?client_id="+j.client, ""); w.Code != 409 {
			t.Fatal(w.Code)
		}
	}
	for _, p := range j.Manifest.Previews {
		if w := request(s, "GET", "/jobs/"+j.ID+"/previews/"+p.ArtifactID+"?client_id="+j.client, ""); w.Code != 200 {
			t.Fatal(w.Code)
		}
	}
	w := request(s, "GET", "/jobs/"+j.ID+"/review?client_id="+j.client, "")
	if w.Code != 200 {
		t.Fatal(w.Code)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.jobs[j.ID].Review.State != "pending" || len(s.jobs[j.ID].Review.Ledger) != 1 {
		t.Fatal("implicit acceptance")
	}
}
func TestSourceOutputAcceptanceBindsFourFilesAndAppendOnlyLedger(t *testing.T) {
	s, j := pending(t)
	before, _ := os.ReadFile(filepath.Join(j.dir, "review-ledger.jsonl"))
	j = acceptForTest(t, s, j)
	after, _ := os.ReadFile(filepath.Join(j.dir, "review-ledger.jsonl"))
	if !bytes.HasPrefix(after, before) || len(after) <= len(before) || len(j.Review.Ledger) != 2 || j.Review.Revision != 2 || j.Review.Receipt == nil || j.Review.Receipt.IdentityQualified || j.Review.Receipt.LegalQualified {
		t.Fatal("ledger or qualification")
	}
	receipt := j.Review.Receipt
	if receipt.ArtifactSetSHA256 != j.Manifest.ArtifactSetSHA256 || receipt.ReviewSnapshotSHA256 != j.Review.SnapshotSHA256 || receipt.PreviewSetSHA256 != j.Manifest.PreviewSetSHA256 || receipt.SHA256 != digestStruct(receipt, "receipt_sha256") {
		t.Fatal("receipt binding")
	}
	for _, a := range j.Manifest.Artifacts {
		w := request(s, "GET", "/jobs/"+j.ID+"/files/"+a.ID+"?client_id="+j.client, "")
		if w.Code != 200 || w.Header().Get("X-Review-Receipt-SHA256") != receipt.SHA256 {
			t.Fatal(w.Code)
		}
	}
	current, _ := os.ReadFile(filepath.Join(j.dir, "review-ledger.jsonl"))
	if !bytes.Equal(after, current) {
		t.Fatal("downloads changed approval")
	}
}
func TestSourceOutputExplicitCompleteDeclarationRequired(t *testing.T) {
	s, j := pending(t)
	good := acceptanceBody(j, uuid())
	for _, bad := range []string{strings.Replace(good, `"declaration":true`, `"declaration":false`, 1), strings.Replace(good, `"declaration":true`, `"declaration":"true"`, 1), strings.Replace(good, `,"part-ii-pdf"`, "", 1), strings.TrimSuffix(good, "}") + `,"actor":"real reviewer"}`, strings.TrimSuffix(good, "}") + `,"declaration":true}`} {
		w := request(s, "POST", "/jobs/"+j.ID+"/review-acceptance?client_id="+j.client, bad)
		if w.Code != 400 {
			t.Fatal(w.Code, bad)
		}
	}
}
func TestSourceOutputWrongSnapshotAndCrossClientReject(t *testing.T) {
	s, j := pending(t)
	body := acceptanceBody(j, uuid())
	bad := strings.Replace(body, j.Review.SnapshotSHA256, strings.Repeat("a", 64), 1)
	if w := request(s, "POST", "/jobs/"+j.ID+"/review-acceptance?client_id="+j.client, bad); w.Code != 409 {
		t.Fatal(w.Code)
	}
	if w := request(s, "POST", "/jobs/"+j.ID+"/review-acceptance?client_id=other", body); w.Code != 404 {
		t.Fatal(w.Code)
	}
}
func TestSourceOutputAcceptanceRetryAndConcurrentAcceptAreIdempotent(t *testing.T) {
	s, j := pending(t)
	body := acceptanceBody(j, uuid())
	var wg sync.WaitGroup
	codes := make(chan int, 8)
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			codes <- request(s, "POST", "/jobs/"+j.ID+"/review-acceptance?client_id="+j.client, body).Code
		}()
	}
	wg.Wait()
	close(codes)
	for c := range codes {
		if c != 200 {
			t.Fatal(c)
		}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.jobs[j.ID].Review.Ledger) != 2 {
		t.Fatal("duplicate ledger event")
	}
}
func TestSourceOutputEveryMemberAndPreviewRevalidatedOnExport(t *testing.T) {
	for _, kind := range []string{"other-artifact", "preview"} {
		t.Run(kind, func(t *testing.T) {
			s, j := pending(t)
			j = acceptForTest(t, s, j)
			sub := "final"
			name := j.Manifest.Artifacts[3].FileName
			if kind == "preview" {
				sub = "review-previews"
				name = j.Manifest.Previews[3].FileName
			}
			path := filepath.Join(j.dir, sub, name)
			original, _ := os.ReadFile(path)
			os.WriteFile(path, []byte("tampered"), 0600)
			w := request(s, "GET", "/jobs/"+j.ID+"/files/part-i-xlsx?client_id="+j.client, "")
			if w.Code != 409 {
				t.Fatal("other member did not block", w.Code)
			}
			os.WriteFile(path, original, 0600)
			w = request(s, "GET", "/jobs/"+j.ID+"/files/part-i-xlsx?client_id="+j.client, "")
			if w.Code != 409 {
				t.Fatal("restoration revived acceptance")
			}
			s.mu.Lock()
			defer s.mu.Unlock()
			r := s.jobs[j.ID].Review
			if r.State != "invalidated" || r.Revision != 3 || len(r.Ledger) != 3 || r.Ledger[2].PreviousSHA256 != r.Ledger[1].SHA256 {
				t.Fatal("missing invalidation chain")
			}
		})
	}
}
func TestSourceOutputLedgerTamperBlocksAcceptedExport(t *testing.T) {
	s, j := pending(t)
	j = acceptForTest(t, s, j)
	os.WriteFile(filepath.Join(j.dir, "review-ledger.jsonl"), []byte("changed"), 0600)
	w := request(s, "GET", "/jobs/"+j.ID+"/files/part-i-xlsx?client_id="+j.client, "")
	if w.Code != 409 {
		t.Fatal(w.Code)
	}
}
func TestSourceOutputPreviewSwapFailsManifestAdmission(t *testing.T) {
	dir := t.TempDir()
	fixture(dir, "test-pin")
	p := filepath.Join(dir, "manifest.json")
	var m Manifest
	b, _ := os.ReadFile(p)
	json.Unmarshal(b, &m)
	m.Previews[0].SourceSHA256 = m.Artifacts[1].SHA256
	m.PreviewSetSHA256 = previewSetDigest(&m)
	b, _ = json.Marshal(m)
	os.WriteFile(p, b, 0600)
	if _, e := loadManifest(dir, "test-pin", testCapture("demo")); e == nil {
		t.Fatal("cross artifact preview accepted")
	}
}
func TestSourceOutputInvalidatedRevisionPreventsAcceptance(t *testing.T) {
	s, j := pending(t)
	s.invalidate(j.ID, "SOURCE_REVISION_CHANGED")
	w := request(s, "POST", "/jobs/"+j.ID+"/review-acceptance?client_id="+j.client, acceptanceBody(j, uuid()))
	if w.Code != 409 {
		t.Fatal(w.Code)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.jobs[j.ID].Review.Receipt != nil {
		t.Fatal("stale accepted")
	}
}

type pausedCheck struct {
	inner   Runner
	entered chan bool
	release chan bool
}

func (p *pausedCheck) WorkerPin() string { return p.inner.WorkerPin() }
func (p *pausedCheck) Run(ctx context.Context, dir string, capture CapturedSource) error {
	return p.inner.Run(ctx, dir, capture)
}
func (p *pausedCheck) Check(ctx context.Context) error {
	p.entered <- true
	select {
	case <-p.release:
		return p.inner.Check(ctx)
	case <-ctx.Done():
		return ctx.Err()
	}
}
func TestSourceOutputConcurrentRevisionChangeDuringAcceptance(t *testing.T) {
	s, j := pending(t)
	gate := &pausedCheck{inner: s.runner, entered: make(chan bool, 1), release: make(chan bool)}
	s.runner = gate
	done := make(chan int, 1)
	go func() {
		done <- request(s, "POST", "/jobs/"+j.ID+"/review-acceptance?client_id="+j.client, acceptanceBody(j, uuid())).Code
	}()
	<-gate.entered
	s.invalidate(j.ID, "CONCURRENT_SOURCE_REVISION_CHANGED")
	close(gate.release)
	if code := <-done; code != 409 {
		t.Fatal(code)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.jobs[j.ID].Review.Receipt != nil {
		t.Fatal("concurrent stale approval")
	}
}
func TestSourceOutputConcurrentPreviewChangeDuringAcceptance(t *testing.T) {
	s, j := pending(t)
	gate := &pausedCheck{inner: s.runner, entered: make(chan bool, 1), release: make(chan bool)}
	s.runner = gate
	done := make(chan int, 1)
	go func() {
		done <- request(s, "POST", "/jobs/"+j.ID+"/review-acceptance?client_id="+j.client, acceptanceBody(j, uuid())).Code
	}()
	<-gate.entered
	os.WriteFile(filepath.Join(j.dir, "review-previews", j.Manifest.Previews[0].FileName), []byte("changed"), 0600)
	close(gate.release)
	if code := <-done; code != 409 {
		t.Fatal(code)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.jobs[j.ID].Review.Receipt != nil || s.jobs[j.ID].Review.State != "invalidated" {
		t.Fatal("concurrent changed preview approved")
	}
}

func TestSourceOutputObservedLedgerChangePermanentlyInvalidatesAcceptance(t *testing.T) {
	s, j := pending(t)
	path := filepath.Join(j.dir, "review-ledger.jsonl")
	original, _ := os.ReadFile(path)
	os.WriteFile(path, []byte("changed"), 0600)
	if w := request(s, "POST", "/jobs/"+j.ID+"/review-acceptance?client_id="+j.client, acceptanceBody(j, uuid())); w.Code != 409 {
		t.Fatal(w.Code)
	}
	os.WriteFile(path, original, 0600)
	if w := request(s, "POST", "/jobs/"+j.ID+"/review-acceptance?client_id="+j.client, acceptanceBody(j, uuid())); w.Code != 409 {
		t.Fatal("revived", w.Code)
	}
}
func TestSourceOutputObservedDevelopmentGuardRevokesReview(t *testing.T) {
	s, j := pending(t)
	j = acceptForTest(t, s, j)
	s.enabled = func() bool { return false }
	if request(s, "GET", "/jobs/"+j.ID+"?client_id="+j.client, "").Code != 503 {
		t.Fatal("guard")
	}
	s.enabled = func() bool { return true }
	if request(s, "GET", "/jobs/"+j.ID+"/files/part-i-xlsx?client_id="+j.client, "").Code != 409 {
		t.Fatal("review revived")
	}
}

func TestSourceOutputDevelopmentGuardRevocationDuringCurrentCheck(t *testing.T) {
	for _, action := range []string{"acceptance", "export", "preview", "status"} {
		t.Run(action, func(t *testing.T) {
			s, j := pending(t)
			if action == "export" {
				j = acceptForTest(t, s, j)
			}
			var enabled atomic.Bool
			enabled.Store(true)
			s.enabled = enabled.Load
			gate := &pausedCheck{inner: s.runner, entered: make(chan bool, 1), release: make(chan bool)}
			s.runner = gate
			done := make(chan int, 1)
			go func() {
				method, path, body := "GET", "/jobs/"+j.ID+"/files/part-i-xlsx?client_id="+j.client, ""
				if action == "acceptance" {
					method = "POST"
					path = "/jobs/" + j.ID + "/review-acceptance?client_id=" + j.client
					body = acceptanceBody(j, uuid())
				}
				if action == "preview" {
					path = "/jobs/" + j.ID + "/previews/part-i-xlsx?client_id=" + j.client
				}
				if action == "status" {
					path = "/jobs/" + j.ID + "?client_id=" + j.client
				}
				done <- request(s, method, path, body).Code
			}()
			<-gate.entered
			enabled.Store(false)
			close(gate.release)
			if code := <-done; code != 409 {
				t.Fatalf("development mode revoked during currentness check but response=%d", code)
			}
			s.mu.Lock()
			defer s.mu.Unlock()
			if s.jobs[j.ID].Review.State != "invalidated" {
				t.Fatal("review not invalidated")
			}
			if action == "acceptance" && s.jobs[j.ID].Review.Receipt != nil {
				t.Fatal("revoked acceptance committed")
			}
		})
	}
}

func TestSourceOutputInterruptedChecksPreserveReviewAndAllowRetry(t *testing.T) {
	for _, action := range []string{"acceptance", "export", "preview", "status"} {
		t.Run(action, func(t *testing.T) {
			s, j := pending(t)
			if action == "export" {
				j = acceptForTest(t, s, j)
			}
			before, _ := os.ReadFile(filepath.Join(j.dir, "review-ledger.jsonl"))
			beforeState, beforeRevision := j.Review.State, j.Review.Revision
			gate := &pausedCheck{inner: s.runner, entered: make(chan bool, 1), release: make(chan bool)}
			s.runner = gate
			method, path, body := "GET", "/jobs/"+j.ID, ""
			switch action {
			case "acceptance":
				method = "POST"
				path += "/review-acceptance"
				body = acceptanceBody(j, uuid())
			case "export":
				path += "/files/part-i-xlsx"
			case "preview":
				path += "/previews/part-i-pdf"
			}
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			req := httptest.NewRequest(method, BasePath+path+"?client_id="+j.client, strings.NewReader(body)).WithContext(ctx)
			req.Header.Set("Content-Type", "application/json")
			response := httptest.NewRecorder()
			done := make(chan bool, 1)
			go func() { s.ServeHTTP(response, req); done <- true }()
			<-gate.entered
			cancel()
			<-done
			if response.Code != 503 {
				t.Fatal("interrupted request served", response.Code)
			}
			after, _ := os.ReadFile(filepath.Join(j.dir, "review-ledger.jsonl"))
			if !bytes.Equal(before, after) {
				t.Fatal("request abort changed ledger")
			}
			s.mu.Lock()
			unchanged := s.jobs[j.ID].Review.State == beforeState && s.jobs[j.ID].Review.Revision == beforeRevision
			s.mu.Unlock()
			if !unchanged {
				t.Fatal("request abort changed review")
			}
			s.runner = gate.inner
			if request(s, method, path+"?client_id="+j.client, body).Code != 200 {
				t.Fatal("explicit safe retry failed")
			}
		})
	}
}
func TestSourceOutputAcceptanceRequiresExactCaseSensitiveKeys(t *testing.T) {
	s, j := pending(t)
	for _, key := range []string{"request_id", "artifact_set_sha256", "review_snapshot_sha256", "acknowledgment_version", "reviewed_artifact_ids", "declaration"} {
		t.Run(key, func(t *testing.T) {
			body := strings.Replace(acceptanceBody(j, uuid()), `"`+key+`":`, `"`+strings.ToUpper(key)+`":`, 1)
			if w := request(s, "POST", "/jobs/"+j.ID+"/review-acceptance?client_id="+j.client, body); w.Code != 400 {
				t.Fatal(w.Code)
			}
		})
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.jobs[j.ID].Review.State != "pending" || len(s.jobs[j.ID].Review.Ledger) != 1 {
		t.Fatal("invalid keys changed review")
	}
}
