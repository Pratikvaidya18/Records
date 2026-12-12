package main

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func completeHTTPRequest(method, path string, body any) *httptest.ResponseRecorder {
	var raw []byte
	if s, ok := body.(string); ok {
		raw = []byte(s)
	} else if body != nil {
		raw, _ = json.Marshal(body)
	}
	r := httptest.NewRequest(method, formTCompleteHTTPRoot+path+"?client_id=demo", bytes.NewReader(raw))
	r.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	handler(w, r)
	return w
}
func completeHTTPReview(t *testing.T, b *Batch) map[string]string {
	t.Helper()
	w := completeHTTPRequest("GET", "/batches/"+b.ID+"/proposal", nil)
	if w.Code != 200 {
		t.Fatal("proposal", w.Code)
	}
	var p FormTCompleteProposal
	if e := json.Unmarshal(w.Body.Bytes(), &p); e != nil {
		t.Fatal(e)
	}
	req := map[string]any{"batch_id": b.ID, "expected_batch_revision": p.ExpectedBatchRevision, "expected_validation_revision": p.ExpectedValidationRevision, "profile_id": p.ProfileID, "proposal_token": p.Token}
	w = completeHTTPRequest("POST", "/reviews", req)
	if w.Code != 201 {
		t.Fatal("review", w.Code)
	}
	first := append([]byte(nil), w.Body.Bytes()...)
	w = completeHTTPRequest("POST", "/reviews", req)
	if w.Code != 200 || !bytes.Equal(first, w.Body.Bytes()) {
		t.Fatal("review retry not idempotent")
	}
	var view struct {
		ID     string `json:"review_id"`
		Digest string `json:"review_digest"`
	}
	if json.Unmarshal(first, &view) != nil {
		t.Fatal("review JSON")
	}
	return map[string]string{"review_id": view.ID, "expected_review_digest": view.Digest}
}
func TestFormTCompleteHTTPActualUploadsReadinessWitnessAndRestart(t *testing.T) {
	completeProviderSetup(t)
	var references []map[string]string
	var witnesses []FormTCompleteWitnessSample
	for _, layout := range []string{"A", "B"} {
		b, _ := completeProviderUpload(t, layout, nil)
		review := completeHTTPReview(t, b)
		references = append(references, review)
		w := completeHTTPRequest("POST", "/readiness", review)
		if w.Code != 200 {
			t.Fatal("readiness", w.Code)
		}
		var v struct {
			ReviewID  string `json:"review_id"`
			Digest    string `json:"review_digest"`
			Readiness struct {
				FormTCompleteReadiness
				DefinitionPin string `json:"definition_pin"`
			} `json:"readiness"`
		}
		if e := json.Unmarshal(w.Body.Bytes(), &v); e != nil {
			t.Fatal(e)
		}
		r := v.Readiness
		if v.ReviewID != review["review_id"] || v.Digest != review["expected_review_digest"] || !r.CompleteForSyntheticPreview || r.LegalQualified || r.StatutoryReleaseAllowed || r.BodySlots != 77 || r.PlannedCells != 85 || r.BodyInstances != 73 || len(r.Requirements) != 44 || len(r.ScopeRequirements) != 4 || len(r.DefinitionPin) != 64 {
			t.Fatal("public readiness boundary")
		}
		for _, forbidden := range []string{"canonical_bytes_base64", "value_witness_ids", "original_bytes_base64", "raw_representation_bytes_base64", "source_envelope"} {
			if bytes.Contains(w.Body.Bytes(), []byte(forbidden)) {
				t.Fatal("private proof leaked into count response")
			}
		}
		w = completeHTTPRequest("POST", "/witness", review)
		if w.Code != 200 {
			t.Fatal("witness", w.Code)
		}
		var witness struct {
			Sample FormTCompleteWitnessSample `json:"witness_sample"`
		}
		if json.Unmarshal(w.Body.Bytes(), &witness) != nil {
			t.Fatal("witness JSON")
		}
		witnesses = append(witnesses, witness.Sample)
	}
	if witnesses[0].ExactValue != "100.25" || witnesses[1].ExactValue != "200.50" || witnesses[0].SourceRow != 2 || witnesses[1].SourceRow != 4 || witnesses[0].PhysicalColumn == witnesses[1].PhysicalColumn {
		t.Fatal("actual value and physical lineage did not propagate")
	}
	raw, e := os.ReadFile(filepath.Join(dataDir, "store.json"))
	if e != nil {
		t.Fatal(e)
	}
	var restored Store
	if json.Unmarshal(raw, &restored) != nil {
		t.Fatal("restart JSON")
	}
	store = restored
	for _, ref := range references {
		if w := completeHTTPRequest("POST", "/readiness", ref); w.Code != 200 {
			t.Fatal("restart rejected current review", w.Code)
		}
	}
}
func TestFormTCompleteHTTPMissingSourceNoFallback(t *testing.T) {
	completeProviderSetup(t)
	b, _ := completeProviderUpload(t, "A", func(kind string, rows [][]string) [][]string {
		if kind == "payroll" {
			for i, h := range rows[0] {
				if h == "DearnessAllowance" {
					rows[1][i] = ""
				}
			}
		}
		return rows
	})
	ref := completeHTTPReview(t, b)
	w := completeHTTPRequest("POST", "/readiness", ref)
	if w.Code != 200 {
		t.Fatal(w.Code)
	}
	var v struct {
		Readiness struct {
			Complete     bool                            `json:"complete_for_synthetic_preview"`
			Issues       int                             `json:"issue_count"`
			Requirements []FormTCompleteRequirementCount `json:"requirements"`
		} `json:"readiness"`
	}
	if json.Unmarshal(w.Body.Bytes(), &v) != nil {
		t.Fatal("JSON")
	}
	if v.Readiness.Complete || v.Readiness.Issues == 0 {
		t.Fatal("missing DA became fixture data")
	}
	found := false
	for _, r := range v.Readiness.Requirements {
		if r.SemanticID == "pilot.basic_plus_da" && r.Missing > 0 {
			found = true
		}
	}
	if !found {
		t.Fatal("missing semantic not visible")
	}
}
func TestFormTCompleteHTTPExactRequestsAndStale(t *testing.T) {
	completeProviderSetup(t)
	b, in := completeProviderUpload(t, "A", nil)
	ref := completeHTTPReview(t, b)
	for _, body := range []string{
		`{"review_id":"x","expected_review_digest":"y","facts":[]}`,
		`{"Review_ID":"x","expected_review_digest":"y"}`,
		`{"review_id":"x","review_id":"x","expected_review_digest":"y"}`,
		`{"review_id":null,"expected_review_digest":"y"}`,
		`{"review_id":"x","expected_review_digest":"y"} {}`,
	} {
		if w := completeHTTPRequest("POST", "/readiness", body); w.Code != 400 {
			t.Fatal("non-exact request accepted", w.Code)
		}
	}
	for _, query := range []string{"client_id=demo&client_id=demo", "client_id=demo&extra=x", "client_id=demo&ignored=%zz", "client_id=demo;ignored=x"} {
		w := httptest.NewRecorder()
		handler(w, httptest.NewRequest("GET", formTCompleteHTTPRoot+"/capabilities?"+query, nil))
		if w.Code != 400 {
			t.Fatal("non-exact query accepted", w.Code)
		}
	}
	r := httptest.NewRequest("POST", formTCompleteHTTPRoot+"/readiness?client_id=demo", strings.NewReader(`{"review_id":"x","expected_review_digest":"y"}`))
	ctx, cancel := context.WithCancel(r.Context())
	cancel()
	w := httptest.NewRecorder()
	handler(w, r.WithContext(ctx))
	if w.Code != 408 {
		t.Fatal("cancellation misreported", w.Code)
	}
	in.Sources[1].Raw = append(in.Sources[1].Raw, '\n')
	if w := completeHTTPRequest("POST", "/readiness", ref); w.Code != 409 {
		t.Fatal("stale original accepted", w.Code)
	}
}
func TestFormTCompleteHTTPDisabledSamplesAndSaveRollback(t *testing.T) {
	completeProviderSetup(t)
	for _, bundle := range []string{"bundle-a", "bundle-b"} {
		for _, kind := range []string{"payroll", "attendance"} {
			w := completeHTTPRequest("GET", "/samples/"+bundle+"/"+kind+".csv", nil)
			if w.Code != 200 || w.Header().Get("Content-Type") != "text/csv; charset=utf-8" {
				t.Fatal("source sample", w.Code)
			}
		}
	}
	b, _ := completeProviderUpload(t, "A", nil)
	w := completeHTTPRequest("GET", "/batches/"+b.ID+"/proposal", nil)
	var p FormTCompleteProposal
	json.Unmarshal(w.Body.Bytes(), &p)
	blocked := filepath.Join(t.TempDir(), "file")
	if e := os.WriteFile(blocked, []byte("synthetic test"), 0600); e != nil {
		t.Fatal(e)
	}
	dataDir = blocked
	w = completeHTTPRequest("POST", "/reviews", map[string]any{"batch_id": b.ID, "expected_batch_revision": p.ExpectedBatchRevision, "expected_validation_revision": p.ExpectedValidationRevision, "profile_id": p.ProfileID, "proposal_token": p.Token})
	if w.Code != 500 || len(store.FormTCompleteReviews) != 0 {
		t.Fatal("failed save left admitted review", w.Code)
	}
	t.Setenv("RECORDS_FORM_T_COMPLETE_SOURCE", "")
	if w := completeHTTPRequest("POST", "/readiness", map[string]string{"review_id": "x", "expected_review_digest": "y"}); w.Code != 503 {
		t.Fatal("disabled route", w.Code)
	}
	w = completeHTTPRequest("GET", "/capabilities", nil)
	if w.Code != 200 || !bytes.Contains(w.Body.Bytes(), []byte(`"enabled":false`)) {
		t.Fatal("disabled capability")
	}
}

func TestFormTCompleteHTTPLateModeRevocation(t *testing.T) {
	completeProviderSetup(t)
	b, _ := completeProviderUpload(t, "A", nil)
	ref := completeHTTPReview(t, b)
	for _, path := range []string{"/readiness", "/witness"} {
		raw, _ := json.Marshal(ref)
		measure := &completeProviderModeContext{Context: context.Background()}
		r := httptest.NewRequest("POST", formTCompleteHTTPRoot+path+"?client_id=demo", bytes.NewReader(raw))
		r.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		handler(w, r.WithContext(measure))
		if w.Code != 200 {
			t.Fatal("measure request", w.Code)
		}
		late := &completeProviderModeContext{Context: context.Background(), at: measure.checks, disable: func() { t.Setenv("RECORDS_FORM_T_COMPLETE_SOURCE", "") }}
		r = httptest.NewRequest("POST", formTCompleteHTTPRoot+path+"?client_id=demo", bytes.NewReader(raw))
		r.Header.Set("Content-Type", "application/json")
		w = httptest.NewRecorder()
		handler(w, r.WithContext(late))
		if w.Code != 503 {
			t.Fatal("late revocation ignored", path, w.Code)
		}
		t.Setenv("RECORDS_FORM_T_COMPLETE_SOURCE", "enabled")
	}
}

func TestFormTCompleteHTTPCommittedReviewRemainsIdempotent(t *testing.T) {
	for _, lateCancel := range []bool{false, true} {
		t.Run(map[bool]string{false: "post_commit_mode", true: "post_commit_cancel"}[lateCancel], func(t *testing.T) {
			completeProviderSetup(t)
			b, _ := completeProviderUpload(t, "A", nil)
			w := completeHTTPRequest("GET", "/batches/"+b.ID+"/proposal", nil)
			var p FormTCompleteProposal
			if e := json.Unmarshal(w.Body.Bytes(), &p); e != nil {
				t.Fatal(e)
			}
			raw, _ := json.Marshal(map[string]any{"batch_id": b.ID, "expected_batch_revision": p.ExpectedBatchRevision, "expected_validation_revision": p.ExpectedValidationRevision, "profile_id": p.ProfileID, "proposal_token": p.Token})
			call := func(ctx context.Context) *httptest.ResponseRecorder {
				r := httptest.NewRequest("POST", formTCompleteHTTPRoot+"/reviews?client_id=demo", bytes.NewReader(raw))
				r.Header.Set("Content-Type", "application/json")
				w := httptest.NewRecorder()
				handler(w, r.WithContext(ctx))
				return w
			}
			measure := &completeProviderModeContext{Context: context.Background()}
			if w = call(measure); w.Code != 201 {
				t.Fatal("measure commit", w.Code)
			}
			store.FormTCompleteReviews = nil
			if e := save(); e != nil {
				t.Fatal(e)
			}
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			late := &completeProviderModeContext{Context: ctx, at: measure.checks, disable: func() {
				if lateCancel {
					cancel()
				} else {
					t.Setenv("RECORDS_FORM_T_COMPLETE_SOURCE", "")
				}
			}}
			w = call(late)
			want := 201
			if lateCancel {
				want = 408
			}
			if w.Code != want || len(store.FormTCompleteReviews) != 1 {
				t.Fatal("committed review was rolled back", w.Code)
			}
			diskBytes, e := os.ReadFile(filepath.Join(dataDir, "store.json"))
			if e != nil {
				t.Fatal(e)
			}
			var disk Store
			if e = json.Unmarshal(diskBytes, &disk); e != nil {
				t.Fatal(e)
			}
			if len(disk.FormTCompleteReviews) != 1 {
				t.Fatal("persisted review absent")
			}
			var committed FormTCompleteSourceReview
			for id, record := range store.FormTCompleteReviews {
				committed = record
				if disk.FormTCompleteReviews[id].Digest != record.Digest {
					t.Fatal("memory/disk divergence")
				}
			}
			t.Setenv("RECORDS_FORM_T_COMPLETE_SOURCE", "enabled")
			w = call(context.Background())
			if w.Code != 200 {
				t.Fatal("retry duplicated committed review", w.Code)
			}
			var result struct {
				ID     string `json:"review_id"`
				Digest string `json:"review_digest"`
			}
			json.Unmarshal(w.Body.Bytes(), &result)
			if result.ID != committed.Content.ID || result.Digest != committed.Digest {
				t.Fatal("retry changed committed identity")
			}
		})
	}
}
func TestFormTCompleteHTTPSelectedReviewKeyMustMatchReceipt(t *testing.T) {
	completeProviderSetup(t)
	b, _ := completeProviderUpload(t, "A", nil)
	ref := completeHTTPReview(t, b)
	record := store.FormTCompleteReviews[ref["review_id"]]
	delete(store.FormTCompleteReviews, ref["review_id"])
	store.FormTCompleteReviews["mismatched-map-key"] = record
	ref["review_id"] = "mismatched-map-key"
	for _, path := range []string{"/readiness", "/witness"} {
		if w := completeHTTPRequest("POST", path, ref); w.Code != 409 {
			t.Fatal("map key/receipt identity mismatch admitted", path, w.Code)
		}
	}
	w := completeHTTPRequest("GET", "/batches/"+b.ID+"/proposal", nil)
	var p FormTCompleteProposal
	json.Unmarshal(w.Body.Bytes(), &p)
	w = completeHTTPRequest("POST", "/reviews", map[string]any{"batch_id": b.ID, "expected_batch_revision": p.ExpectedBatchRevision, "expected_validation_revision": p.ExpectedValidationRevision, "profile_id": p.ProfileID, "proposal_token": p.Token})
	if w.Code != 409 {
		t.Fatal("idempotent lookup accepted mismatched key", w.Code)
	}
}
