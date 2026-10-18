package main

import (
	"bytes"
	"encoding/json"
	"io"
	"mime/multipart"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func evidenceTestBridge(t *testing.T) (*evidenceBridge, *evidenceIndex) {
	t.Helper()
	dir := t.TempDir()
	b := &evidenceBridge{root: filepath.Join(dir, "evidence"), indexPath: filepath.Join(dir, "index.json")}
	i := &evidenceIndex{Version: evidenceIndexVersion, References: map[string]evidenceReference{}, Selections: map[string]evidenceSelection{}}
	return b, i
}
func evidenceTestRef() evidenceReference {
	return evidenceReference{strings.Repeat("a", 32), "synthetic", "2024-06", strings.Repeat("b", 64), strings.Repeat("c", 64), "2026-10-18T00:00:00Z"}
}
func evidenceTestSelection(ref evidenceReference) evidenceSelectionRequest {
	return evidenceSelectionRequest{ref.ManifestSHA256, ref.SourceSHA256, "earnings", "monthly", evidenceRange{1, 1, 500, 1, 100}, map[string]string{"1": "employee_id", "2": "gross_wages"}, "One monthly earnings table", true}
}
func evidenceTestResult(ref evidenceReference) map[string]any {
	return map[string]any{"accepted": false, "canonical_admission": "forbidden_in_this_adapter", "source_sha256": ref.SourceSHA256, "manifest_sha256": ref.ManifestSHA256, "evidence_id": ref.ID, "schema": "review-only-evidence-selection-count-v1", "selected_explicit_cells": 50000, "cumulative_source_selected_cells": 50000, "selected_formula_cells": 0, "source_total_explicit_cells": 120000, "source_exceeds_existing_application_cap": true, "parser_sha256": strings.Repeat("f", 64), "chunked_parser_sha256": strings.Repeat("e", 64), "selection_content_sha256": strings.Repeat("d", 64), "required_review_gates": []string{"original_source_hash_and_selected_range_binding", "formula_cache_freshness_evidence", "formula_and_named_dependency_resolution", "explicit_cache_use_approval", "numeric_precision_and_identity_review", "date_style_epoch_and_unit_review", "mapping_grain_and_period_review", "existing_canonical_validation_and_legal_qualification"}}
}
func evidenceRequest(b *evidenceBridge, method, path string, body any) *httptest.ResponseRecorder {
	var input bytes.Buffer
	if body != nil {
		json.NewEncoder(&input).Encode(body)
	}
	r := httptest.NewRequest(method, path, &input)
	w := httptest.NewRecorder()
	b.serve(w, r)
	return w
}
func evidenceMultipart(t *testing.T, data []byte) (*bytes.Buffer, string) {
	t.Helper()
	body := &bytes.Buffer{}
	m := multipart.NewWriter(body)
	p, e := m.CreateFormFile("file", "synthetic.xls")
	if e != nil {
		t.Fatal(e)
	}
	p.Write(data)
	m.Close()
	return body, m.FormDataContentType()
}
func TestEvidenceConfigurationDisabledAndServerOwned(t *testing.T) {
	t.Setenv("RECORDS_DEVELOPMENT_MODE", "synthetic-only")
	t.Setenv("RECORDS_EVIDENCE_PYTHON", "")
	t.Setenv("RECORDS_EVIDENCE_BRIDGE", "")
	if _, e := configuredEvidenceBridge(); e == nil || e.Error() != "EVIDENCE_BRIDGE_NOT_CONFIGURED" {
		t.Fatalf("expected disabled, got %v", e)
	}
	t.Setenv("RECORDS_EVIDENCE_PYTHON", "relative-python")
	t.Setenv("RECORDS_EVIDENCE_BRIDGE", "relative-cli")
	if _, e := configuredEvidenceBridge(); e == nil || e.Error() != "EVIDENCE_OPERATOR_CONFIG_INVALID" {
		t.Fatalf("expected trusted absolute config, got %v", e)
	}
	b, _ := evidenceTestBridge(t)
	w := evidenceRequest(b, "GET", "/api/source-evidence?client_id=synthetic&store_root=/tmp/other", nil)
	if w.Code != 400 {
		t.Fatalf("request-selected root accepted: %d", w.Code)
	}
}
func TestEvidenceUploadRetryAndNoCanonicalMutation(t *testing.T) {
	b, i := evidenceTestBridge(t)
	data := []byte("synthetic-only-fixture")
	ref := evidenceTestRef()
	ref.SourceSHA256 = hash(data)
	calls := 0
	b.run = func(command, eid, path string, req any) (map[string]any, error) {
		if command == "inspect" {
			calls++
			got, e := os.ReadFile(path)
			if e != nil || !bytes.Equal(got, data) {
				t.Fatal("bounded source mismatch")
			}
		}
		return evidenceTestResult(ref), nil
	}
	before, _ := json.Marshal(store)
	for n := 0; n < 2; n++ {
		body, ctype := evidenceMultipart(t, data)
		r := httptest.NewRequest("POST", "/api/source-evidence?client_id=synthetic&period=2024-06", body)
		r.Header.Set("Content-Type", ctype)
		w := httptest.NewRecorder()
		b.serve(w, r)
		want := 201
		if n == 1 {
			want = 200
		}
		if w.Code != want {
			t.Fatalf("upload %d: %d %s", n, w.Code, w.Body.String())
		}
	}
	if calls != 1 {
		t.Fatalf("retry reparsed source %d times", calls)
	}
	loaded, e := b.load()
	if e != nil || len(loaded.References) != 1 {
		t.Fatalf("reference missing: %v", e)
	}
	_ = i
	after, _ := json.Marshal(store)
	if !bytes.Equal(before, after) {
		t.Fatal("evidence changed canonical application store")
	}
}
func TestEvidenceClientScopeAndBoundedPage(t *testing.T) {
	b, i := evidenceTestBridge(t)
	ref := evidenceTestRef()
	i.References[ref.ID] = ref
	b.save(*i)
	calls := 0
	b.run = func(command, eid, path string, req any) (map[string]any, error) {
		calls++
		if command != "page" {
			t.Fatal(command)
		}
		return evidenceTestResult(ref), nil
	}
	for _, path := range []string{"/api/source-evidence/" + ref.ID + "?client_id=other", "/api/source-evidence/" + ref.ID + "/cells?client_id=synthetic&limit=501", "/api/source-evidence/" + ref.ID + "/cells?client_id=synthetic&offset=-1"} {
		w := evidenceRequest(b, "GET", path, nil)
		if w.Code < 400 {
			t.Fatalf("invalid access accepted %s", path)
		}
	}
	if calls != 0 {
		t.Fatal("invalid request reached parser")
	}
	w := evidenceRequest(b, "GET", "/api/source-evidence/"+ref.ID+"/cells?client_id=synthetic&sheet_index=1&offset=0&limit=100", nil)
	if w.Code != 200 || w.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("page %d %s", w.Code, w.Body.String())
	}
}
func TestEvidenceSelectionIdempotentReloadAndStrictRequest(t *testing.T) {
	b, i := evidenceTestBridge(t)
	ref := evidenceTestRef()
	i.References[ref.ID] = ref
	b.save(*i)
	calls := 0
	b.run = func(command, eid, path string, req any) (map[string]any, error) {
		calls++
		return evidenceTestResult(ref), nil
	}
	path := "/api/source-evidence/" + ref.ID + "/selections?client_id=synthetic"
	req := evidenceTestSelection(ref)
	w := evidenceRequest(b, "POST", path, req)
	if w.Code != 201 {
		t.Fatalf("selection: %d %s", w.Code, w.Body.String())
	}
	first := w.Body.String()
	w = evidenceRequest(b, "POST", path, req)
	if w.Code != 200 || w.Body.String() != first {
		t.Fatal("retry not idempotent")
	}
	if calls != 2 {
		t.Fatalf("retry should reverify current evidence, calls %d", calls)
	}
	loaded, e := b.load()
	if e != nil || len(loaded.Selections) != 1 {
		t.Fatal("selection did not survive reload")
	}
	raw, _ := json.Marshal(req)
	var bad map[string]any
	json.Unmarshal(raw, &bad)
	bad["cache_trusted"] = true
	if got := evidenceRequest(b, "POST", path, bad).Code; got != 400 {
		t.Fatalf("caller cache authority accepted: %d", got)
	}
	req.ExpectedManifestSHA256 = strings.Repeat("d", 64)
	if got := evidenceRequest(b, "POST", path, req).Code; got != 409 {
		t.Fatalf("stale manifest accepted %d", got)
	}
}
func TestEvidenceCumulativeSelectionAcrossReuploadAndPeriod(t *testing.T) {
	b, i := evidenceTestBridge(t)
	ref := evidenceTestRef()
	i.References[ref.ID] = ref
	second := ref
	second.ID = strings.Repeat("d", 32)
	second.ManifestSHA256 = strings.Repeat("e", 64)
	second.Period = "2024-07"
	i.References[second.ID] = second
	b.save(*i)
	b.run = func(command, eid, path string, request any) (map[string]any, error) {
		args := request.(map[string]any)
		prior := args["previous_ranges"].([]evidenceRange)
		if eid == ref.ID {
			if len(prior) != 0 {
				t.Fatal("unexpected prior")
			}
			return evidenceTestResult(ref), nil
		}
		if len(prior) != 1 {
			t.Fatal("reupload/period reset cumulative bound")
		}
		return map[string]any{"accepted": false, "inspection_status": "rejected", "reason": "CUMULATIVE_SOURCE_SELECTION_CELL_LIMIT"}, nil
	}
	if w := evidenceRequest(b, "POST", "/api/source-evidence/"+ref.ID+"/selections?client_id=synthetic", evidenceTestSelection(ref)); w.Code != 201 {
		t.Fatal(w.Body.String())
	}
	req := evidenceTestSelection(second)
	req.Range.FirstRow = 501
	req.Range.LastRow = 1001
	if w := evidenceRequest(b, "POST", "/api/source-evidence/"+second.ID+"/selections?client_id=synthetic", req); w.Code != 422 {
		t.Fatalf("cap bypass %d %s", w.Code, w.Body.String())
	}
	loaded, _ := b.load()
	if len(loaded.Selections) != 1 {
		t.Fatal("failed selection persisted")
	}
}
func TestEvidenceSelectionMappingAndRangeValidation(t *testing.T) {
	ref := evidenceTestRef()
	cases := []func(*evidenceSelectionRequest){func(r *evidenceSelectionRequest) { r.AcknowledgeReviewOnly = false }, func(r *evidenceSelectionRequest) { r.Domain = "invented" }, func(r *evidenceSelectionRequest) { r.Range.FirstRow = 0 }, func(r *evidenceSelectionRequest) { r.MappingDraft = map[string]string{"101": "employee_id"} }, func(r *evidenceSelectionRequest) {
		r.MappingDraft = map[string]string{"1": "employee_id", "2": "employee_id"}
	}, func(r *evidenceSelectionRequest) { r.MappingDraft = map[string]string{"1": "unknown_field"} }}
	for n, change := range cases {
		r := evidenceTestSelection(ref)
		change(&r)
		if validateEvidenceSelection(r) == "" {
			t.Fatalf("invalid request %d accepted", n)
		}
	}
}
func TestEvidenceFailedPersistencePreservesPriorIndex(t *testing.T) {
	b, i := evidenceTestBridge(t)
	ref := evidenceTestRef()
	i.References[ref.ID] = ref
	if e := b.save(*i); e != nil {
		t.Fatal(e)
	}
	before, _ := os.ReadFile(b.indexPath)
	b.run = func(command, eid, path string, req any) (map[string]any, error) { return evidenceTestResult(ref), nil }
	lock, lockErr := b.transactionLock()
	if lockErr != nil {
		t.Fatal(lockErr)
	}
	lock.Close()
	dir := filepath.Dir(b.indexPath)
	os.Chmod(dir, 0500)
	defer os.Chmod(dir, 0700)
	// A process with CAP_DAC_OVERRIDE (e.g. root in a container) ignores the
	// read-only directory, so the failure this test needs cannot be induced.
	if probe, err := os.CreateTemp(dir, "probe"); err == nil {
		probe.Close()
		os.Remove(probe.Name())
		t.Skip("directory permissions are not enforced for this process (privileged user); run as an unprivileged user")
	}
	w := evidenceRequest(b, "POST", "/api/source-evidence/"+ref.ID+"/selections?client_id=synthetic", evidenceTestSelection(ref))
	if w.Code != 500 {
		t.Fatalf("want failed save: %d %s", w.Code, w.Body.String())
	}
	after, _ := os.ReadFile(b.indexPath)
	if !bytes.Equal(before, after) {
		t.Fatal("failed save changed persisted index")
	}
}
func TestEvidenceRealCLIIntegrationSyntheticOnly(t *testing.T) {
	cli := os.Getenv("RECORDS_EVIDENCE_REAL_CLI")
	python := os.Getenv("RECORDS_EVIDENCE_REAL_PYTHON")
	if cli == "" || python == "" {
		t.Skip("explicit synthetic-only interpreter integration config required")
	}
	b, _ := evidenceTestBridge(t)
	b.run = func(command, eid, path string, request any) (map[string]any, error) {
		return runEvidenceCommand(python, cli, b.root, command, eid, path, request)
	}
	script := "import sys;sys.path.insert(0,sys.argv[1]);sys.path.insert(0,sys.argv[2]);from test_chunked_evidence import synthetic;sys.stdout.buffer.write(synthetic(1001))"
	data, e := exec.Command(python, "-I", "-c", script, filepath.Join(filepath.Dir(cli), "tests"), filepath.Dir(cli)).Output()
	if e != nil {
		t.Fatal(e)
	}
	body, ctype := evidenceMultipart(t, data)
	r := httptest.NewRequest("POST", "/api/source-evidence?client_id=synthetic&period=2024-06", body)
	r.Header.Set("Content-Type", ctype)
	w := httptest.NewRecorder()
	b.serve(w, r)
	if w.Code != 201 {
		t.Fatalf("real intake %d %s", w.Code, w.Body.String())
	}
	loaded, e := b.load()
	if e != nil {
		t.Fatal(e)
	}
	var ref evidenceReference
	for _, x := range loaded.References {
		ref = x
	}
	w = evidenceRequest(b, "GET", "/api/source-evidence/"+ref.ID+"/cells?client_id=synthetic&limit=3", nil)
	if w.Code != 200 {
		t.Fatal(w.Body.String())
	}
	var page map[string]any
	json.Unmarshal(w.Body.Bytes(), &page)
	if len(page["cells"].([]any)) != 3 || page["accepted"] != false {
		t.Fatal("bad private page")
	}
	req := evidenceTestSelection(ref)
	req.Range.LastRow = 10
	w = evidenceRequest(b, "POST", "/api/source-evidence/"+ref.ID+"/selections?client_id=synthetic", req)
	if w.Code != 201 {
		t.Fatalf("real selection %d %s", w.Code, w.Body.String())
	}
	// Completed stores are intentionally read-only; restore test-owned directory
	// modes solely so the synthetic fixture can be removed by TempDir cleanup.
	filepath.WalkDir(b.root, func(path string, d os.DirEntry, err error) error {
		if err == nil && d.IsDir() {
			os.Chmod(path, 0700)
		}
		return nil
	})
}

func TestEvidenceBoundedWriterDoesNotExposeReadFrom(t *testing.T) {
	output := &evidenceBoundedWriter{}
	if _, ok := any(output).(io.ReaderFrom); ok {
		t.Fatal("unbounded ReaderFrom exposed")
	}
	_, err := io.Copy(output, strings.NewReader(strings.Repeat("x", evidenceOutputBytes+1)))
	if err == nil || output.buffer.Len() > evidenceOutputBytes {
		t.Fatal("output byte bound bypassed")
	}
}
func TestEvidenceActualSubprocessRejectsOversizedValidJSON(t *testing.T) {
	python := os.Getenv("RECORDS_EVIDENCE_REAL_PYTHON")
	if python == "" {
		t.Skip("explicit interpreter integration configuration required")
	}
	path := filepath.Join(t.TempDir(), "synthetic_output.py")
	script := `import json
print(json.dumps({"accepted":False,"canonical_admission":"forbidden","padding":"x"*(3*1024*1024+1)}))
`
	if err := os.WriteFile(path, []byte(script), 0600); err != nil {
		t.Fatal(err)
	}
	result, err := runEvidenceCommand(python, path, t.TempDir(), "manifest", strings.Repeat("a", 32), "", nil)
	if err == nil || result != nil || err.Error() != "EVIDENCE_OUTPUT_LIMIT" {
		t.Fatal("oversized valid JSON did not stop at the output bound")
	}
}
func TestEvidenceTransactionLockExcludesSecondRequest(t *testing.T) {
	b, _ := evidenceTestBridge(t)
	lock, err := b.transactionLock()
	if err != nil {
		t.Fatal(err)
	}
	defer lock.Close()
	w := evidenceRequest(b, "GET", "/api/source-evidence?client_id=synthetic", nil)
	if w.Code != 429 {
		t.Fatalf("parallel transaction was not refused: %d", w.Code)
	}
}
