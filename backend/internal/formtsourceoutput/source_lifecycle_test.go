package formtsourceoutput

import (
	"context"
	"errors"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func sourceProvider(s *Service) *fakeProvider { return s.provider.(*fakeProvider) }
func TestSourceOutputIncompleteNeverRuns(t *testing.T) {
	for _, err := range []error{ErrIncompleteSource, ErrStaleSource, ErrUnsupportedSource, ErrUnavailable, ErrDisabled, context.Canceled} {
		t.Run(err.Error(), func(t *testing.T) {
			s, f := setup(t)
			p := sourceProvider(s)
			p.err = err
			w := request(s, "POST", "/jobs?client_id=demo", body(uuid()))
			if w.Code < 400 {
				t.Fatal(w.Code)
			}
			f.mu.Lock()
			defer f.mu.Unlock()
			if f.calls != 0 || len(s.jobs) != 0 {
				t.Fatal("invoked runner for inadmissible source")
			}
		})
	}
}
func TestSourceOutputSourceChangeDuringRenderingBlocksCommit(t *testing.T) {
	s, f := setup(t)
	f.gate = make(chan bool)
	j := submit(t, s, "demo", uuid())
	p := sourceProvider(s)
	p.mu.Lock()
	p.epoch++
	p.mu.Unlock()
	close(f.gate)
	j = terminal(t, s, j.ID)
	if j.Status != "failed" || j.Manifest != nil || j.Review != nil {
		t.Fatal("stale generation committed")
	}
}
func TestSourceOutputSourceChangeInvalidatesAllReviewRoutes(t *testing.T) {
	for _, action := range []string{"status", "preview", "accept", "export"} {
		t.Run(action, func(t *testing.T) {
			s, j := pending(t)
			if action == "export" {
				j = acceptForTest(t, s, j)
			}
			p := sourceProvider(s)
			p.mu.Lock()
			p.epoch++
			p.mu.Unlock()
			method, path, b := "GET", "/jobs/"+j.ID, ""
			switch action {
			case "preview":
				path += "/previews/part-i-pdf"
			case "accept":
				method = "POST"
				path += "/review-acceptance"
				b = acceptanceBody(j, uuid())
			case "export":
				path += "/files/part-i-pdf"
			}
			w := request(s, method, path+"?client_id="+j.client, b)
			if w.Code != 409 {
				t.Fatal(w.Code, w.Body)
			}
			s.mu.Lock()
			defer s.mu.Unlock()
			if s.jobs[j.ID].Review.State != "invalidated" {
				t.Fatal("stale source review not invalidated")
			}
		})
	}
}
func TestSourceOutputInterruptedProviderCheckIsRetryable(t *testing.T) {
	for _, action := range []string{"status", "preview", "accept", "export"} {
		t.Run(action, func(t *testing.T) {
			s, j := pending(t)
			if action == "export" {
				j = acceptForTest(t, s, j)
			}
			p := sourceProvider(s)
			p.mu.Lock()
			p.err = context.Canceled
			p.mu.Unlock()
			method, path, b := "GET", "/jobs/"+j.ID, ""
			switch action {
			case "preview":
				path += "/previews/part-i-pdf"
			case "accept":
				method = "POST"
				path += "/review-acceptance"
				b = acceptanceBody(j, uuid())
			case "export":
				path += "/files/part-i-pdf"
			}
			w := request(s, method, path+"?client_id="+j.client, b)
			if w.Code != 503 {
				t.Fatal(w.Code)
			}
			s.mu.Lock()
			same := s.jobs[j.ID].Review.State == j.Review.State && s.jobs[j.ID].Review.Revision == j.Review.Revision
			s.mu.Unlock()
			if !same {
				t.Fatal("canceled check fabricated mutation")
			}
			p.mu.Lock()
			p.err = nil
			p.mu.Unlock()
			w = request(s, method, path+"?client_id="+j.client, b)
			if w.Code != 200 {
				t.Fatal("fresh explicit retry", w.Code, w.Body)
			}
		})
	}
}
func TestSourceOutputEveryOperationUsesFreshPurpose(t *testing.T) {
	s, j := pending(t)
	request(s, "GET", "/jobs/"+j.ID+"/previews/part-i-pdf?client_id="+j.client, "")
	j = acceptForTest(t, s, j)
	request(s, "GET", "/jobs/"+j.ID+"/files/part-i-pdf?client_id="+j.client, "")
	p := sourceProvider(s)
	p.mu.Lock()
	defer p.mu.Unlock()
	seen := map[string]bool{}
	for _, purpose := range p.purposes {
		seen[purpose] = true
	}
	for _, purpose := range []string{PurposeCompilePreflight, PurposeCompileCommit, PurposePreview, PurposeAcceptance, PurposeExport} {
		if !seen[purpose] {
			t.Fatal(purpose)
		}
	}
}
func TestSourceOutputWrongAcceptanceDoesNotInvalidateCurrentSet(t *testing.T) {
	s, j := pending(t)
	bad := strings.Replace(acceptanceBody(j, uuid()), j.Review.SnapshotSHA256, strings.Repeat("a", 64), 1)
	w := request(s, "POST", "/jobs/"+j.ID+"/review-acceptance?client_id="+j.client, bad)
	if w.Code != 409 {
		t.Fatal(w.Code)
	}
	s.mu.Lock()
	same := s.jobs[j.ID].Review.State == "pending" && s.jobs[j.ID].Review.Revision == 1
	s.mu.Unlock()
	if !same {
		t.Fatal("bad request changed valid review")
	}
	acceptForTest(t, s, j)
}
func TestSourceOutputSourcePinsRemainBoundInReceipt(t *testing.T) {
	s, j := pending(t)
	j = acceptForTest(t, s, j)
	pins := j.Review.Receipt.SetPins
	if pins["typed_fact_envelope_digest"] != j.SourceEnvelopeSHA256 || pins["source_review_digest"] != j.SourceReviewDigest || pins["source_review_id"] != j.SourceReviewID || pins["explicit_period"] != "2026-09" || pins["adapter_manifest_sha256"] != AdapterPin {
		t.Fatal(pins)
	}
}
func TestSourceOutputModeRevokedDuringProviderGate(t *testing.T) {
	s, j := pending(t)
	var enabled atomic.Bool
	enabled.Store(true)
	s.enabled = enabled.Load
	p := sourceProvider(s)
	p.mu.Lock()
	p.gate = make(chan struct{})
	p.entered = make(chan struct{}, 1)
	p.mu.Unlock()
	done := make(chan int, 1)
	go func() {
		done <- request(s, "POST", "/jobs/"+j.ID+"/review-acceptance?client_id="+j.client, acceptanceBody(j, uuid())).Code
	}()
	select {
	case <-p.entered:
	case <-time.After(3 * time.Second):
		t.Fatal("provider not entered")
	}
	enabled.Store(false)
	close(p.gate)
	if code := <-done; code != 503 {
		t.Fatal(code)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.jobs[j.ID].Review.Receipt != nil {
		t.Fatal("revoked mode accepted")
	}
}
func TestSourceOutputCancellationInsideProviderDoesNotCommit(t *testing.T) {
	s, j := pending(t)
	p := sourceProvider(s)
	p.mu.Lock()
	p.gate = make(chan struct{})
	p.entered = make(chan struct{}, 1)
	p.mu.Unlock()
	ctx, cancel := context.WithCancel(context.Background())
	r := httptest.NewRequest("POST", BasePath+"/jobs/"+j.ID+"/review-acceptance?client_id="+j.client, strings.NewReader(acceptanceBody(j, uuid()))).WithContext(ctx)
	r.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	done := make(chan struct{})
	go func() { s.ServeHTTP(w, r); close(done) }()
	<-p.entered
	cancel()
	<-done
	if w.Code != 503 {
		t.Fatal(w.Code)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.jobs[j.ID].Review.State != "pending" {
		t.Fatal("cancellation changed review")
	}
	if !errors.Is(ctx.Err(), context.Canceled) {
		t.Fatal("test did not cancel")
	}
}

func TestSourceOutputUnavailableProviderDoesNotInvalidateAcceptedSet(t *testing.T) {
	s, j := pending(t)
	j = acceptForTest(t, s, j)
	p := sourceProvider(s)
	p.mu.Lock()
	p.err = ErrUnavailable
	p.mu.Unlock()
	w := request(s, "GET", "/jobs/"+j.ID+"/files/part-i-pdf?client_id="+j.client, "")
	if w.Code != 503 {
		t.Fatal(w.Code)
	}
	s.mu.Lock()
	unchanged := s.jobs[j.ID].Review.State == "accepted" && s.jobs[j.ID].Review.Revision == j.Review.Revision
	s.mu.Unlock()
	if !unchanged {
		t.Fatal("unavailable check fabricated a source change")
	}
	p.mu.Lock()
	p.err = nil
	p.mu.Unlock()
	if request(s, "GET", "/jobs/"+j.ID+"/files/part-i-pdf?client_id="+j.client, "").Code != 200 {
		t.Fatal("fresh explicit retry failed")
	}
}

func TestSourceOutputUnsupportedSourceInvalidationDoesNotRevive(t *testing.T) {
	s, j := pending(t)
	j = acceptForTest(t, s, j)
	p := sourceProvider(s)
	p.mu.Lock()
	p.err = ErrUnsupportedSource
	p.mu.Unlock()
	w := request(s, "GET", "/jobs/"+j.ID+"/files/part-i-pdf?client_id="+j.client, "")
	if w.Code != 409 {
		t.Fatal(w.Code)
	}
	p.mu.Lock()
	p.err = nil
	p.mu.Unlock()
	if request(s, "GET", "/jobs/"+j.ID+"/files/part-i-pdf?client_id="+j.client, "").Code != 409 {
		t.Fatal("restoring supported source revived an invalidated acceptance")
	}
}
