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

func formTDevSetupTest(t *testing.T) {
	setupIntake(t)
	t.Setenv("RECORDS_DEVELOPMENT_MODE", "synthetic-only")
	t.Setenv("RECORDS_FORM_T_SOURCE_READINESS", "enabled")
}
func formTDevRequestTest(method, path string, body any) *httptest.ResponseRecorder {
	var raw []byte
	if s, ok := body.(string); ok {
		raw = []byte(s)
	} else if body != nil {
		raw, _ = json.Marshal(body)
	}
	w := httptest.NewRecorder()
	r := httptest.NewRequest(method, formTDevRoot+path+"?client_id=demo", bytes.NewReader(raw))
	r.Header.Set("Content-Type", "application/json")
	handler(w, r)
	return w
}
func formTDevProposalTest(t *testing.T, b *Batch) formTDevProposal {
	t.Helper()
	w := formTDevRequestTest("GET", "/batches/"+b.ID+"/proposal", nil)
	if w.Code != 200 {
		t.Fatalf("proposal status %d", w.Code)
	}
	var p formTDevProposal
	if json.Unmarshal(w.Body.Bytes(), &p) != nil {
		t.Fatal("proposal JSON")
	}
	return p
}
func formTDevReviewTest(t *testing.T, b *Batch) map[string]string {
	t.Helper()
	p := formTDevProposalTest(t, b)
	w := formTDevRequestTest("POST", "/reviews", map[string]any{"batch_id": b.ID, "expected_batch_revision": p.ExpectedBatchRevision, "expected_validation_revision": p.ExpectedValidationRevision, "profile_id": p.ProfileID, "proposal_token": p.Token})
	if w.Code != 201 && w.Code != 200 {
		t.Fatalf("review status %d", w.Code)
	}
	var v struct {
		ID     string `json:"review_id"`
		Digest string `json:"review_digest"`
	}
	if json.Unmarshal(w.Body.Bytes(), &v) != nil {
		t.Fatal("review JSON")
	}
	return map[string]string{"review_id": v.ID, "expected_review_digest": v.Digest}
}
func formTDevReadinessTest(t *testing.T, body map[string]string) FormTPublicReadiness {
	t.Helper()
	w := formTDevRequestTest("POST", "/readiness", body)
	if w.Code != 200 {
		t.Fatalf("readiness status %d", w.Code)
	}
	var v struct {
		Readiness FormTPublicReadiness `json:"readiness"`
	}
	if json.Unmarshal(w.Body.Bytes(), &v) != nil {
		t.Fatal("readiness JSON")
	}
	return v.Readiness
}
func formTDevSampleBatchTest(t *testing.T, layout string) (*Batch, *Intake) {
	t.Helper()
	w := formTDevRequestTest("GET", "/samples/"+layout+".csv", nil)
	if w.Code != 200 {
		t.Fatal("sample unavailable")
	}
	header, end := 1, 2
	if layout == "layout-b" {
		header, end = 3, 4
	}
	return formTUploadTest(t, "2026-09", layout+".csv", w.Body.Bytes(), header, end, false)
}

func TestFormTSourceReadinessTwoUploadsHTTPAndRestart(t *testing.T) {
	formTDevSetupTest(t)
	b1, _ := formTDevSampleBatchTest(t, "layout-a")
	b2, _ := formTDevSampleBatchTest(t, "layout-b")
	review1 := formTDevReviewTest(t, b1)
	review2 := formTDevReviewTest(t, b2)
	p1 := formTDevReadinessTest(t, review1)
	p2 := formTDevReadinessTest(t, review2)
	if len(p1.Requirements) != 44 || len(p2.Requirements) != 44 || p1.PreparationAllowed || p2.StatutoryReleaseAllowed {
		t.Fatal("readiness boundary")
	}
	lookup := func(p FormTPublicReadiness, id string) FormTRequirementCount {
		for _, v := range p.Requirements {
			if v.SemanticID == id {
				return v
			}
		}
		return FormTRequirementCount{}
	}
	if lookup(p1, "pilot.basic_plus_da").Present != 1 || lookup(p2, "pilot.basic_plus_da").Missing != 1 || p1.OpaqueReadinessToken == p2.OpaqueReadinessToken {
		t.Fatal("source-dependent readiness lost")
	}
	for i, r := range []map[string]string{review1, review2} {
		w := formTDevRequestTest("POST", "/witness", r)
		if w.Code != 200 {
			t.Fatal("witness unavailable")
		}
		var v struct {
			Sample struct {
				Value  string `json:"exact_value"`
				Row    int    `json:"source_row"`
				Column int    `json:"physical_column"`
			} `json:"witness_sample"`
		}
		_ = json.Unmarshal(w.Body.Bytes(), &v)
		if i == 0 && (v.Sample.Value != "100.25" || v.Sample.Row != 2 || v.Sample.Column != 4) || i == 1 && (v.Sample.Value != "200.50" || v.Sample.Row != 4 || v.Sample.Column != 7) {
			t.Fatal("witness did not come from selected source")
		}
	}
	if got := formTDevReviewTest(t, b1); got["review_id"] != review1["review_id"] || len(store.FormTSourceReviews) != 2 {
		t.Fatal("review retry duplicated receipt")
	}
	before, _ := json.Marshal(p1)
	raw, e := os.ReadFile(filepath.Join(dataDir, "store.json"))
	if e != nil {
		t.Fatal(e)
	}
	var restored Store
	if json.Unmarshal(raw, &restored) != nil {
		t.Fatal("store restore")
	}
	store = restored
	after, _ := json.Marshal(formTDevReadinessTest(t, review1))
	if !bytes.Equal(before, after) {
		t.Fatal("persisted review/readiness replay changed")
	}
	if len(store.Artifacts) != 0 || len(store.Batches[b1.ID].Outputs) != 0 || len(store.Batches[b2.ID].Outputs) != 0 {
		t.Fatal("readiness generated artifacts")
	}
}
func TestFormTSourceReadinessCurrentSourceAndSelectionJointlyChecked(t *testing.T) {
	for _, name := range []string{"source-id", "intake-id", "selection", "raw-bytes", "physical-row", "batch-revision", "validation-revision", "cross-batch-table", "stored-receipt"} {
		t.Run(name, func(t *testing.T) {
			formTDevSetupTest(t)
			b, in := formTDevSampleBatchTest(t, "layout-a")
			r := formTDevReviewTest(t, b)
			switch name {
			case "source-id":
				in.Sources[0].ID = "different-source"
			case "intake-id":
				b.Tables[0].IntakeID = "different-intake"
			case "selection":
				b.Tables[0].SourceSelection.FirstColumn = 2
			case "raw-bytes":
				in.Sources[0].Raw = bytes.ReplaceAll(in.Sources[0].Raw, []byte("100.25"), []byte("900.25"))
			case "physical-row":
				b.Tables[0].Rows[0].RowNumber = 9
			case "batch-revision":
				b.Revision++
			case "validation-revision":
				b.ValidationVersion++
			case "cross-batch-table":
				other, _ := formTDevSampleBatchTest(t, "layout-b")
				b.Tables[0] = other.Tables[0]
			case "stored-receipt":
				record := store.FormTSourceReviews[r["review_id"]]
				record.Content.Receipts[0].Content.Table.Bindings[0].SemanticID = "pilot.gross"
				store.FormTSourceReviews[r["review_id"]] = record
			}
			for _, route := range []string{"/readiness", "/witness"} {
				w := formTDevRequestTest("POST", route, r)
				if w.Code != 409 {
					t.Fatalf("stale %s status %d", route, w.Code)
				}
				if strings.Contains(w.Body.String(), "100.25") || strings.Contains(w.Body.String(), "witness_sample") {
					t.Fatal("stale source detail disclosed")
				}
			}
		})
	}
}
func TestFormTSourceReadinessExactRequestsAndNamespace(t *testing.T) {
	formTDevSetupTest(t)
	b, _ := formTDevSampleBatchTest(t, "layout-a")
	proposal := formTDevProposalTest(t, b)
	valid := map[string]any{"batch_id": b.ID, "expected_batch_revision": proposal.ExpectedBatchRevision, "expected_validation_revision": proposal.ExpectedValidationRevision, "profile_id": proposal.ProfileID, "proposal_token": proposal.Token}
	for _, name := range []string{"unknown-facts", "case-alias", "null-revision", "duplicate", "trailing-object"} {
		t.Run(name, func(t *testing.T) {
			body := formTClone(valid)
			var payload any = body
			switch name {
			case "unknown-facts":
				body["field_values"] = map[string]string{"basic": "999"}
			case "case-alias":
				body["Batch_ID"] = body["batch_id"]
				delete(body, "batch_id")
			case "null-revision":
				body["expected_validation_revision"] = nil
			case "duplicate":
				raw, _ := json.Marshal(body)
				payload = strings.TrimSuffix(string(raw), "}") + `,"batch_id":"other"}`
			case "trailing-object":
				raw, _ := json.Marshal(body)
				payload = string(raw) + " {}"
			}
			w := formTDevRequestTest("POST", "/reviews", payload)
			if w.Code != 400 || len(store.FormTSourceReviews) != 0 {
				t.Fatal("nonexact request accepted")
			}
		})
	}
	review := formTDevReviewTest(t, b)
	raw, _ := json.Marshal(review)
	w := httptest.NewRecorder()
	handler(w, httptest.NewRequest("POST", formTDevRoot+"/readiness?client_id=other", bytes.NewReader(raw)))
	if w.Code != 404 {
		t.Fatal("review crossed development namespace")
	}
	bad := formTClone(review)
	bad["expected_review_digest"] = "stale"
	if w := formTDevRequestTest("POST", "/readiness", bad); w.Code != 409 {
		t.Fatal("stale record digest accepted")
	}
}
func TestFormTSourceReadinessDisabledUnsupportedAndCanceled(t *testing.T) {
	t.Run("disabled", func(t *testing.T) {
		formTDevSetupTest(t)
		t.Setenv("RECORDS_FORM_T_SOURCE_READINESS", "")
		w := formTDevRequestTest("GET", "/capabilities", nil)
		if w.Code != 200 || !strings.Contains(w.Body.String(), `"enabled":false`) {
			t.Fatal("disabled capability")
		}
		if w := formTDevRequestTest("GET", "/samples/layout-a.csv", nil); w.Code != 503 {
			t.Fatal("disabled source demonstration ran")
		}
	})
	t.Run("unknown-synthetic-identity", func(t *testing.T) {
		formTDevSetupTest(t)
		raw := formTCSVHeader + "UNREGISTERED,Unregistered Synthetic,2026-09,1,2,INR,2,3,days\n"
		b, _ := formTUploadTest(t, "2026-09", "unknown.csv", []byte(raw), 1, 2, false)
		w := formTDevRequestTest("GET", "/batches/"+b.ID+"/proposal", nil)
		if w.Code != 422 || len(store.FormTSourceReviews) != 0 {
			t.Fatal("unregistered source used fixture crosswalk")
		}
	})
	t.Run("cancellation-does-not-invalidate", func(t *testing.T) {
		formTDevSetupTest(t)
		b, _ := formTDevSampleBatchTest(t, "layout-a")
		review := formTDevReviewTest(t, b)
		before := store.FormTSourceReviews[review["review_id"]].Digest
		raw, _ := json.Marshal(review)
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		request := httptest.NewRequest("POST", formTDevRoot+"/readiness?client_id=demo", bytes.NewReader(raw)).WithContext(ctx)
		w := httptest.NewRecorder()
		handler(w, request)
		if w.Code != 408 || store.FormTSourceReviews[review["review_id"]].Digest != before {
			t.Fatal("cancellation invented stale source evidence")
		}
		_ = formTDevReadinessTest(t, review)
	})
}
func TestFormTSourceReadinessPersistenceFailureRollsBack(t *testing.T) {
	formTDevSetupTest(t)
	b, _ := formTDevSampleBatchTest(t, "layout-a")
	p := formTDevProposalTest(t, b)
	blocked := filepath.Join(t.TempDir(), "file")
	if os.WriteFile(blocked, []byte("blocked"), 0600) != nil {
		t.Fatal("test file")
	}
	dataDir = blocked
	w := formTDevRequestTest("POST", "/reviews", map[string]any{"batch_id": b.ID, "expected_batch_revision": p.ExpectedBatchRevision, "expected_validation_revision": p.ExpectedValidationRevision, "profile_id": p.ProfileID, "proposal_token": p.Token})
	if w.Code != 500 || len(store.FormTSourceReviews) != 0 {
		t.Fatal("failed local persistence retained a successful review")
	}
}

// Simulate cancellation just after an Err check, while source verification or
// projection is still in progress. The next boundary must fail closed.
type formTDevCancelAfterCheck struct {
	context.Context
	cancel        context.CancelFunc
	checks, after int
}

func (c *formTDevCancelAfterCheck) Err() error {
	result := c.Context.Err()
	c.checks++
	if c.checks == c.after {
		c.cancel()
	}
	return result
}
func TestFormTSourceReadinessMalformedQuery(t *testing.T) {
	formTDevSetupTest(t)
	for _, query := range []string{"client_id=demo&extra=%zz", "client_id=demo&client_id=%zz", "client_id=demo&%zz=ignored", "client_id=demo;extra=x", "client_id=demo&client_id=demo", "client_id=demo&extra=x"} {
		w := httptest.NewRecorder()
		handler(w, httptest.NewRequest("GET", formTDevRoot+"/capabilities?"+query, nil))
		if w.Code != 400 {
			t.Fatalf("malformed or nonexact query accepted: %d", w.Code)
		}
	}
}
func TestFormTSourceReadinessCancellationDuringWork(t *testing.T) {
	for _, route := range []string{"/readiness", "/witness", "/reviews"} {
		for check := 1; check <= 4; check++ {
			t.Run(route+"-"+string(rune('0'+check)), func(t *testing.T) {
				formTDevSetupTest(t)
				b, _ := formTDevSampleBatchTest(t, "layout-a")
				var body any
				if route == "/reviews" {
					p := formTDevProposalTest(t, b)
					body = map[string]any{"batch_id": b.ID, "expected_batch_revision": p.ExpectedBatchRevision, "expected_validation_revision": p.ExpectedValidationRevision, "profile_id": p.ProfileID, "proposal_token": p.Token}
				} else {
					body = formTDevReviewTest(t, b)
				}
				before := digest(store.FormTSourceReviews)
				raw, _ := json.Marshal(body)
				parent, cancel := context.WithCancel(context.Background())
				defer cancel()
				ctx := &formTDevCancelAfterCheck{Context: parent, cancel: cancel, after: check}
				w := httptest.NewRecorder()
				handler(w, httptest.NewRequest("POST", formTDevRoot+route+"?client_id=demo", bytes.NewReader(raw)).WithContext(ctx))
				if w.Code != 408 || strings.Contains(w.Body.String(), "100.25") || strings.Contains(w.Body.String(), "witness_sample") || digest(store.FormTSourceReviews) != before {
					t.Fatalf("cancellation boundary %d status %d committed or exposed source output", check, w.Code)
				}
				if route != "/reviews" {
					_ = formTDevReadinessTest(t, body.(map[string]string))
				}
			})
		}
	}
}
