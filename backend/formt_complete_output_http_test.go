package main

import (
	"bytes"
	"context"
	"encoding/json"
	"interim-registers/internal/formtsourceoutput"
	"net/http/httptest"
	"strings"
	"testing"
)

type completeOutputHookRunner struct{ runs int }

func (*completeOutputHookRunner) Check(context.Context) error { return nil }
func (r *completeOutputHookRunner) Run(context.Context, string, formtsourceoutput.CapturedSource) error {
	r.runs++
	return formtsourceoutput.ErrUnavailable
}
func (*completeOutputHookRunner) WorkerPin() string { return strings.Repeat("a", 64) }

type completeOutputLockProbe struct {
	unlocked bool
	calls    int
}

func (p *completeOutputLockProbe) Capture(context.Context, formtsourceoutput.SourceRef) (formtsourceoutput.CapturedSource, error) {
	p.calls++
	p.unlocked = mu.TryLock()
	if p.unlocked {
		mu.Unlock()
	}
	return formtsourceoutput.CapturedSource{}, formtsourceoutput.ErrIncompleteSource
}
func (*completeOutputLockProbe) WithCurrent(context.Context, formtsourceoutput.CapturedSource, string, func(context.Context) error) error {
	return formtsourceoutput.ErrUnavailable
}
func completeOutputHookRequest(ref formtsourceoutput.SourceRef) *httptest.ResponseRecorder {
	raw, _ := json.Marshal(map[string]string{"source_review_id": ref.ReviewID, "expected_review_digest": ref.ExpectedReviewDigest, "request_id": "11111111-1111-4111-8111-111111111111"})
	r := httptest.NewRequest("POST", formTCompleteOutputRoot+"/jobs?client_id="+ref.ClientID, bytes.NewReader(raw))
	r.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	handler(w, r)
	return w
}
func TestFormTCompleteOutputHookOutsideSourceLock(t *testing.T) {
	previous := formTCompleteOutputService
	t.Cleanup(func() { formTCompleteOutputService = previous })
	runner := &completeOutputHookRunner{}
	probe := &completeOutputLockProbe{}
	formTCompleteOutputService = formtsourceoutput.New(runner, probe, func() bool { return true }, t.TempDir())
	w := completeOutputHookRequest(formtsourceoutput.SourceRef{ClientID: "demo", ReviewID: "synthetic-test-review", ExpectedReviewDigest: strings.Repeat("b", 64)})
	if w.Code != 409 || !probe.unlocked || probe.calls != 1 || runner.runs != 0 {
		t.Fatal("source-output hook lock/preflight boundary", w.Code, probe.unlocked, probe.calls, runner.runs)
	}
}
func TestFormTCompleteOutputRealIncompleteSourceNeverRenders(t *testing.T) {
	completeProviderSetup(t)
	b, in := completeProviderUpload(t, "A", func(kind string, rows [][]string) [][]string {
		if kind == "payroll" {
			for col, h := range rows[0] {
				if h == "DearnessAllowance" {
					rows[1][col] = ""
				}
			}
		}
		return rows
	})
	ref := completeProviderReview(t, b, in, "output-missing-da")
	previous := formTCompleteOutputService
	t.Cleanup(func() { formTCompleteOutputService = previous })
	runner := &completeOutputHookRunner{}
	formTCompleteOutputService = formtsourceoutput.New(runner, formTCompleteSourceProvider{}, func() bool { return true }, t.TempDir())
	w := completeOutputHookRequest(ref)
	if w.Code != 409 || runner.runs != 0 || !bytes.Contains(w.Body.Bytes(), []byte("SOURCE_NO_LONGER_COMPLETE")) {
		t.Fatal("incomplete actual intake reached output runner", w.Code, runner.runs)
	}
}
func TestFormTCompleteOutputNeedsSeparateActivation(t *testing.T) {
	for _, missing := range []string{"RECORDS_DEVELOPMENT_MODE", "RECORDS_FORM_T_COMPLETE_SOURCE", "RECORDS_FORM_T_SOURCE_OUTPUT"} {
		t.Run(missing, func(t *testing.T) {
			t.Setenv("RECORDS_DEVELOPMENT_MODE", "synthetic-only")
			t.Setenv("RECORDS_FORM_T_COMPLETE_SOURCE", "enabled")
			t.Setenv("RECORDS_FORM_T_SOURCE_OUTPUT", "enabled")
			t.Setenv(missing, "")
			w := httptest.NewRecorder()
			handler(w, httptest.NewRequest("GET", formTCompleteOutputRoot+"/capabilities?client_id=demo", nil))
			if w.Code != 503 {
				t.Fatal("missing activation accepted", missing, w.Code)
			}
		})
	}
}
