package main

// Isolated review-only development bridge. This file never mutates Store,
// creates a Table/Batch, evaluates formulas, trusts caches, or admits source data.
import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"syscall"
	"time"
)

const evidenceSourceBytes = 8 << 20
const evidenceOutputBytes = 3 << 20
const evidenceIndexBytes = 1 << 20
const evidenceSelectionLimit = 64
const evidenceIndexVersion = 2

var evidenceSelectionIDRE = regexp.MustCompile(`^[a-f0-9]{24}$`)
var evidenceIDRE = regexp.MustCompile(`^[a-f0-9]{32}$`)
var evidenceHashRE = regexp.MustCompile(`^[a-f0-9]{64}$`)
var evidenceReasonRE = regexp.MustCompile(`^[A-Z0-9_]{1,96}$`)
var evidenceRequestSlot = make(chan struct{}, 1)

type evidenceRange struct {
	SheetIndex  int `json:"sheet_index"`
	FirstRow    int `json:"first_row"`
	LastRow     int `json:"last_row"`
	FirstColumn int `json:"first_column"`
	LastColumn  int `json:"last_column"`
}
type evidenceSelectionRequest struct {
	ExpectedManifestSHA256 string            `json:"expected_manifest_sha256"`
	ExpectedSourceSHA256   string            `json:"expected_source_sha256"`
	Domain                 string            `json:"domain"`
	RecordGrain            string            `json:"record_grain"`
	Range                  evidenceRange     `json:"range"`
	MappingDraft           map[string]string `json:"mapping_draft"`
	SelectionPurpose       string            `json:"selection_purpose"`
	AcknowledgeReviewOnly  bool              `json:"acknowledge_review_only"`
}
type evidenceReference struct {
	ID             string `json:"evidence_id"`
	ClientID       string `json:"client_id"`
	Period         string `json:"period"`
	SourceSHA256   string `json:"source_sha256"`
	ManifestSHA256 string `json:"manifest_sha256"`
	CreatedAt      string `json:"created_at"`
}
type evidenceSelection struct {
	ID                 string                   `json:"selection_id"`
	EvidenceID         string                   `json:"evidence_id"`
	ClientID           string                   `json:"client_id"`
	Period             string                   `json:"period"`
	SourceSHA256       string                   `json:"source_sha256"`
	Fingerprint        string                   `json:"selection_fingerprint"`
	Request            evidenceSelectionRequest `json:"request"`
	Receipt            map[string]any           `json:"receipt"`
	ReceiptSHA256      string                   `json:"receipt_sha256"`
	Status             string                   `json:"status"`
	Accepted           bool                     `json:"accepted"`
	CanonicalAdmission string                   `json:"canonical_admission"`
	CreatedAt          string                   `json:"created_at"`
}
type evidenceIndex struct {
	Version    int                          `json:"version"`
	References map[string]evidenceReference `json:"references"`
	Selections map[string]evidenceSelection `json:"selections"`
}
type evidenceCommand func(command, evidenceID, sourcePath string, request any) (map[string]any, error)
type evidenceBridge struct {
	root      string
	indexPath string
	run       evidenceCommand
}

func evidenceFailure(w http.ResponseWriter, status int, code string) {
	reply(w, status, map[string]any{"code": code, "accepted": false, "canonical_admission": "forbidden", "mode": "synthetic-development-review-only"})
}
func evidenceRejected(result map[string]any) string {
	if result["inspection_status"] == "rejected" {
		if code, ok := result["reason"].(string); ok && evidenceReasonRE.MatchString(code) {
			return code
		}
		return "EVIDENCE_WORKER_REJECTED"
	}
	return ""
}
func evidenceString(result map[string]any, key string) string { v, _ := result[key].(string); return v }
func evidenceInt(result map[string]any, key string) int {
	switch v := result[key].(type) {
	case int:
		return v
	case float64:
		if v >= 0 && v <= 250000 && float64(int(v)) == v {
			return int(v)
		}
	}
	return -1
}

// Configuration is operator-controlled and deliberately unavailable in requests.
func configuredEvidenceBridge() (*evidenceBridge, error) {
	if os.Getenv("RECORDS_DEVELOPMENT_MODE") != "synthetic-only" {
		return nil, errors.New("EVIDENCE_DEVELOPMENT_MODE_REQUIRED")
	}
	python, cli := os.Getenv("RECORDS_EVIDENCE_PYTHON"), os.Getenv("RECORDS_EVIDENCE_BRIDGE")
	if python == "" || cli == "" {
		return nil, errors.New("EVIDENCE_BRIDGE_NOT_CONFIGURED")
	}
	for _, p := range []string{python, cli} {
		if !filepath.IsAbs(p) {
			return nil, errors.New("EVIDENCE_OPERATOR_CONFIG_INVALID")
		}
		st, err := os.Stat(p)
		if err != nil || !st.Mode().IsRegular() {
			return nil, errors.New("EVIDENCE_OPERATOR_CONFIG_INVALID")
		}
	}
	base, err := filepath.Abs(dataDir)
	if err != nil {
		return nil, errors.New("EVIDENCE_OPERATOR_CONFIG_INVALID")
	}
	if err = os.MkdirAll(base, 0700); err != nil {
		return nil, errors.New("EVIDENCE_STORE_UNAVAILABLE")
	}
	st, err := os.Lstat(base)
	if err != nil || !st.IsDir() || st.Mode()&os.ModeSymlink != 0 || st.Mode().Perm()&0077 != 0 {
		return nil, errors.New("EVIDENCE_STORE_NOT_PRIVATE")
	}
	bridge := &evidenceBridge{root: filepath.Join(base, "source-evidence"), indexPath: filepath.Join(base, "source-evidence-index.json")}
	bridge.run = func(command, evidenceID, sourcePath string, request any) (map[string]any, error) {
		return runEvidenceCommand(python, cli, bridge.root, command, evidenceID, sourcePath, request)
	}
	return bridge, nil
}

type evidenceBoundedWriter struct {
	buffer   bytes.Buffer
	overflow bool
}

func (b *evidenceBoundedWriter) Write(p []byte) (int, error) {
	if b.buffer.Len()+len(p) > evidenceOutputBytes {
		b.overflow = true
		return 0, errors.New("EVIDENCE_OUTPUT_LIMIT")
	}
	return b.buffer.Write(p)
}
func runEvidenceCommand(python, cli, root, command, evidenceID, sourcePath string, request any) (map[string]any, error) {
	args := []string{"-I", cli, command, root}
	if command == "inspect" {
		args = append(args, sourcePath)
	} else {
		args = append(args, evidenceID)
	}
	// A disconnect cannot orphan the inner bounded parser: finish the fixed child
	// operation. This outer bound exceeds the adapter's 60-second wall limit.
	ctx, cancel := context.WithTimeout(context.Background(), 75*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, python, args...)
	cmd.Env = []string{"PATH=/usr/bin:/bin", "LANG=C.UTF-8", "LC_ALL=C.UTF-8"}
	if request != nil {
		raw, err := json.Marshal(request)
		if err != nil || len(raw) > 16384 {
			return nil, errors.New("EVIDENCE_REQUEST_LIMIT")
		}
		cmd.Stdin = bytes.NewReader(raw)
	}
	output := &evidenceBoundedWriter{}
	cmd.Stdout = output
	cmd.Stderr = io.Discard
	if err := cmd.Run(); err != nil {
		if output.overflow {
			return nil, errors.New("EVIDENCE_OUTPUT_LIMIT")
		}
		return nil, errors.New("EVIDENCE_WORKER_FAILED")
	}
	var result map[string]any
	if err := json.Unmarshal(output.buffer.Bytes(), &result); err != nil {
		return nil, errors.New("EVIDENCE_WORKER_RESPONSE_INVALID")
	}
	if result["accepted"] != false || (result["canonical_admission"] != "forbidden" && result["canonical_admission"] != "forbidden_in_this_adapter") {
		return nil, errors.New("EVIDENCE_ADMISSION_STATE_INVALID")
	}
	return result, nil
}

func (b *evidenceBridge) load() (evidenceIndex, error) {
	empty := evidenceIndex{Version: evidenceIndexVersion, References: map[string]evidenceReference{}, Selections: map[string]evidenceSelection{}}
	st, err := os.Lstat(b.indexPath)
	if os.IsNotExist(err) {
		return empty, nil
	}
	if err != nil || !st.Mode().IsRegular() || st.Mode()&os.ModeSymlink != 0 || st.Size() > evidenceIndexBytes || st.Mode().Perm()&0077 != 0 {
		return empty, errors.New("EVIDENCE_INDEX_INVALID")
	}
	raw, err := os.ReadFile(b.indexPath)
	if err != nil || len(raw) > evidenceIndexBytes {
		return empty, errors.New("EVIDENCE_INDEX_INVALID")
	}
	var index evidenceIndex
	if err = json.Unmarshal(raw, &index); err != nil || index.Version != evidenceIndexVersion || index.References == nil || index.Selections == nil || len(index.References) > 4 || len(index.Selections) > evidenceSelectionLimit {
		return empty, errors.New("EVIDENCE_INDEX_INVALID")
	}
	for key, ref := range index.References {
		if key != ref.ID || !evidenceIDRE.MatchString(ref.ID) || !scopeRE.MatchString(ref.ClientID) || !validPeriod(ref.Period) || !evidenceHashRE.MatchString(ref.SourceSHA256) || !evidenceHashRE.MatchString(ref.ManifestSHA256) {
			return empty, errors.New("EVIDENCE_INDEX_INVALID")
		}
	}
	seenFingerprints := map[string]bool{}
	for key, selection := range index.Selections {
		ref, exists := index.References[selection.EvidenceID]
		if !exists || key != selection.ID || !evidenceSelectionIDRE.MatchString(selection.ID) || selection.Accepted || selection.CanonicalAdmission != "forbidden" || selection.Status != "quarantined_mapping_draft" || selection.ClientID != ref.ClientID || selection.Period != ref.Period || selection.SourceSHA256 != ref.SourceSHA256 || validateEvidenceSelection(selection.Request) != "" || selection.Request.ExpectedSourceSHA256 != ref.SourceSHA256 || selection.Request.ExpectedManifestSHA256 != ref.ManifestSHA256 || selection.Fingerprint != evidenceSelectionFingerprint(ref, selection.Request) || !validEvidenceSelectionReceipt(selection.Receipt, ref) {
			return empty, errors.New("EVIDENCE_INDEX_INVALID")
		}
		rawReceipt, e := json.Marshal(selection.Receipt)
		if e != nil || !evidenceHashRE.MatchString(selection.ReceiptSHA256) || hash(rawReceipt) != selection.ReceiptSHA256 || seenFingerprints[selection.Fingerprint] {
			return empty, errors.New("EVIDENCE_INDEX_INVALID")
		}
		if _, e := time.Parse(time.RFC3339, selection.CreatedAt); e != nil {
			return empty, errors.New("EVIDENCE_INDEX_INVALID")
		}
		seenFingerprints[selection.Fingerprint] = true
	}

	return index, nil
}
func (b *evidenceBridge) save(index evidenceIndex) error {
	raw, err := json.Marshal(index)
	if err != nil || len(raw) > evidenceIndexBytes {
		return errors.New("EVIDENCE_INDEX_LIMIT")
	}
	tmp, err := os.CreateTemp(filepath.Dir(b.indexPath), ".evidence-index-*")
	if err != nil {
		return errors.New("EVIDENCE_INDEX_SAVE_FAILED")
	}
	name := tmp.Name()
	defer os.Remove(name)
	if _, err = tmp.Write(raw); err == nil {
		err = tmp.Sync()
	}
	closeErr := tmp.Close()
	if err != nil || closeErr != nil {
		return errors.New("EVIDENCE_INDEX_SAVE_FAILED")
	}
	if err = os.Rename(name, b.indexPath); err != nil {
		return errors.New("EVIDENCE_INDEX_SAVE_FAILED")
	}
	return nil
}

func sourceEvidenceRoute(w http.ResponseWriter, r *http.Request) {
	select {
	case evidenceRequestSlot <- struct{}{}:
		defer func() { <-evidenceRequestSlot }()
	default:
		evidenceFailure(w, 429, "EVIDENCE_STORE_BUSY")
		return
	}
	bridge, err := configuredEvidenceBridge()
	if err != nil {
		evidenceFailure(w, 503, err.Error())
		return
	}
	bridge.serve(w, r)
}
func (b *evidenceBridge) serve(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	lock, err := b.transactionLock()
	if err != nil {
		if errors.Is(err, syscall.EWOULDBLOCK) || errors.Is(err, syscall.EAGAIN) {
			evidenceFailure(w, 429, "EVIDENCE_STORE_BUSY")
		} else {
			evidenceFailure(w, 500, "EVIDENCE_INDEX_LOCK_FAILED")
		}
		return
	}
	defer lock.Close()

	client := r.URL.Query().Get("client_id")
	if !scopeRE.MatchString(client) {
		evidenceFailure(w, 400, "CLIENT_REQUIRED")
		return
	}
	for key, values := range r.URL.Query() {
		if len(values) != 1 {
			evidenceFailure(w, 400, "EVIDENCE_QUERY_INVALID")
			return
		}
		if key != "client_id" && key != "period" && key != "sheet_index" && key != "offset" && key != "limit" {
			evidenceFailure(w, 400, "EVIDENCE_QUERY_INVALID")
			return
		}
	}
	index, err := b.load()
	if err != nil {
		evidenceFailure(w, 500, err.Error())
		return
	}
	parts := strings.Split(strings.Trim(r.URL.Path, "/"), "/")
	if len(parts) < 2 || parts[0] != "api" || parts[1] != "source-evidence" {
		evidenceFailure(w, 404, "EVIDENCE_ROUTE_NOT_FOUND")
		return
	}
	if len(parts) == 2 {
		if r.Method == "POST" {
			b.upload(w, r, client, &index)
			return
		}
		if r.Method == "GET" {
			refs := []evidenceReference{}
			for _, ref := range index.References {
				if ref.ClientID == client {
					refs = append(refs, ref)
				}
			}
			reply(w, 200, map[string]any{"references": refs, "accepted": false, "canonical_admission": "forbidden", "mode": "synthetic-development-review-only", "max_cumulative_source_selected_cells": maxWorkbookEvidenceCells})
			return
		}
		evidenceFailure(w, 405, "METHOD_NOT_ALLOWED")
		return
	}
	if !evidenceIDRE.MatchString(parts[2]) {
		evidenceFailure(w, 404, "EVIDENCE_NOT_FOUND")
		return
	}
	ref, ok := index.References[parts[2]]
	if !ok || ref.ClientID != client {
		evidenceFailure(w, 404, "EVIDENCE_NOT_FOUND")
		return
	}
	if len(parts) == 4 && parts[3] == "selections" {
		if r.Method == "POST" {
			b.selectRange(w, r, ref, &index)
			return
		}
		if r.Method == "GET" {
			out := []evidenceSelection{}
			for _, s := range index.Selections {
				if s.ClientID == client && s.EvidenceID == ref.ID {
					out = append(out, s)
				}
			}
			reply(w, 200, map[string]any{"selections": out, "accepted": false, "canonical_admission": "forbidden"})
			return
		}
	}
	if r.Method != "GET" {
		evidenceFailure(w, 405, "METHOD_NOT_ALLOWED")
		return
	}
	command := "manifest"
	var request any
	if len(parts) == 4 && parts[3] == "cells" {
		command = "page"
		values := map[string]int{"sheet_index": 1, "offset": 0, "limit": 100}
		for key := range values {
			if raw := r.URL.Query().Get(key); raw != "" {
				n, e := strconv.Atoi(raw)
				if e != nil {
					evidenceFailure(w, 400, "PAGE_PARAMETERS_INVALID")
					return
				}
				values[key] = n
			}
		}
		if values["sheet_index"] < 1 || values["offset"] < 0 || values["limit"] < 1 || values["limit"] > 500 {
			evidenceFailure(w, 400, "PAGE_PARAMETERS_INVALID")
			return
		}
		request = values
	} else if len(parts) != 3 {
		evidenceFailure(w, 404, "EVIDENCE_ROUTE_NOT_FOUND")
		return
	}
	result, err := b.run(command, ref.ID, "", request)
	if err != nil {
		evidenceFailure(w, 500, "EVIDENCE_WORKER_FAILED")
		return
	}
	if code := evidenceRejected(result); code != "" {
		evidenceFailure(w, 422, code)
		return
	}
	if evidenceString(result, "source_sha256") != ref.SourceSHA256 || evidenceString(result, "manifest_sha256") != ref.ManifestSHA256 {
		evidenceFailure(w, 409, "EVIDENCE_SOURCE_CHANGED")
		return
	}
	result["mode"] = "synthetic-development-review-only"
	result["client_id"] = client
	result["period"] = ref.Period
	reply(w, 200, result)
}

func (b *evidenceBridge) upload(w http.ResponseWriter, r *http.Request, client string, index *evidenceIndex) {
	period := r.URL.Query().Get("period")
	if !validPeriod(period) {
		evidenceFailure(w, 400, "PERIOD_REQUIRED")
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, evidenceSourceBytes+(64<<10))
	multipart, err := r.MultipartReader()
	if err != nil {
		evidenceFailure(w, 400, "EVIDENCE_UPLOAD_INVALID")
		return
	}
	part, err := multipart.NextPart()
	if err != nil || part.FormName() != "file" || part.FileName() == "" {
		evidenceFailure(w, 400, "EVIDENCE_UPLOAD_INVALID")
		return
	}
	tmp, err := os.CreateTemp(filepath.Dir(b.indexPath), ".source-upload-*")
	if err != nil {
		evidenceFailure(w, 500, "EVIDENCE_UPLOAD_STORAGE_FAILED")
		return
	}
	name := tmp.Name()
	defer os.Remove(name)
	n, copyErr := io.Copy(tmp, io.LimitReader(part, evidenceSourceBytes+1))
	closeErr := tmp.Close()
	part.Close()
	if copyErr != nil || closeErr != nil || n == 0 || n > evidenceSourceBytes {
		evidenceFailure(w, 413, "EVIDENCE_SOURCE_BYTE_LIMIT")
		return
	}
	if _, err = multipart.NextPart(); err != io.EOF {
		evidenceFailure(w, 400, "EVIDENCE_UPLOAD_EXACTLY_ONE_FILE")
		return
	}
	raw, err := os.ReadFile(name)
	if err != nil {
		evidenceFailure(w, 500, "EVIDENCE_UPLOAD_STORAGE_FAILED")
		return
	}
	sourceHash := hash(raw)
	// A retry reuses the immutable original rather than burning quota or resetting
	// cumulative selection accounting. Original filenames are never persisted.
	for _, ref := range index.References {
		if ref.ClientID == client && ref.Period == period && ref.SourceSHA256 == sourceHash {
			result, e := b.run("manifest", ref.ID, "", nil)
			if e != nil {
				evidenceFailure(w, 500, "EVIDENCE_WORKER_FAILED")
				return
			}
			if code := evidenceRejected(result); code != "" {
				evidenceFailure(w, 422, code)
				return
			}
			if evidenceString(result, "manifest_sha256") != ref.ManifestSHA256 || evidenceString(result, "source_sha256") != ref.SourceSHA256 {
				evidenceFailure(w, 409, "EVIDENCE_SOURCE_CHANGED")
				return
			}
			result["mode"] = "synthetic-development-review-only"
			result["period"] = period
			reply(w, 200, result)
			return
		}
	}
	if len(index.References) >= 4 {
		evidenceFailure(w, 422, "EVIDENCE_REFERENCE_QUOTA")
		return
	}
	result, err := b.run("inspect", "", name, nil)
	if err != nil {
		evidenceFailure(w, 500, "EVIDENCE_WORKER_FAILED")
		return
	}
	if code := evidenceRejected(result); code != "" {
		evidenceFailure(w, 422, code)
		return
	}
	eid, digest := evidenceString(result, "evidence_id"), evidenceString(result, "manifest_sha256")
	if !evidenceIDRE.MatchString(eid) || !evidenceHashRE.MatchString(digest) || evidenceString(result, "source_sha256") != sourceHash || result["accepted"] != false {
		evidenceFailure(w, 500, "EVIDENCE_WORKER_BINDING_INVALID")
		return
	}
	if _, exists := index.References[eid]; exists {
		evidenceFailure(w, 500, "EVIDENCE_ID_COLLISION")
		return
	}
	if len(index.References) >= 4 {
		evidenceFailure(w, 422, "EVIDENCE_REFERENCE_QUOTA")
		return
	}
	index.References[eid] = evidenceReference{eid, client, period, sourceHash, digest, now()}
	if err = b.save(*index); err != nil {
		evidenceFailure(w, 500, "EVIDENCE_INDEX_SAVE_FAILED")
		return
	}
	result["mode"] = "synthetic-development-review-only"
	result["period"] = period
	result["client_id"] = client
	reply(w, 201, result)
}

func validateEvidenceSelection(req evidenceSelectionRequest) string {
	if !evidenceHashRE.MatchString(req.ExpectedManifestSHA256) || !evidenceHashRE.MatchString(req.ExpectedSourceSHA256) || !req.AcknowledgeReviewOnly {
		return "EVIDENCE_REVIEW_PRECONDITION_REQUIRED"
	}
	domains := map[string]bool{"employees": true, "earnings": true, "attendance_leave": true, "accidents": true}
	grains := map[string]bool{"employee": true, "monthly": true, "daily": true, "event": true}
	if !domains[req.Domain] || !grains[req.RecordGrain] || len(strings.TrimSpace(req.SelectionPurpose)) < 8 || len(req.SelectionPurpose) > 256 {
		return "EVIDENCE_DOMAIN_GRAIN_PURPOSE_REQUIRED"
	}
	x := req.Range
	if x.SheetIndex < 1 || x.SheetIndex > 24 || x.FirstRow < 1 || x.LastRow < x.FirstRow || x.LastRow > maxSourceRows || x.FirstColumn < 1 || x.LastColumn < x.FirstColumn || x.LastColumn > hardMaxIntakeColumns {
		return "SELECTION_RANGE_INVALID"
	}
	if len(req.MappingDraft) == 0 || len(req.MappingDraft) > hardMaxIntakeColumns {
		return "MAPPING_DRAFT_REQUIRED"
	}
	allowed := map[string]bool{"": true}
	for _, f := range fields {
		allowed[f] = true
	}
	targets := map[string]bool{}
	for column, target := range req.MappingDraft {
		n, err := strconv.Atoi(column)
		if err != nil || strconv.Itoa(n) != column || n < x.FirstColumn || n > x.LastColumn || !allowed[target] {
			return "MAPPING_DRAFT_INVALID"
		}
		if target != "" {
			if targets[target] {
				return "MAPPING_DRAFT_DUPLICATE_TARGET"
			}
			targets[target] = true
		}
	}
	return ""
}
func evidenceSelectionFingerprint(ref evidenceReference, req evidenceSelectionRequest) string {
	raw, _ := json.Marshal(struct {
		Ref     evidenceReference        `json:"ref"`
		Request evidenceSelectionRequest `json:"request"`
	}{ref, req})
	return hash(raw)
}
func validEvidenceSelectionReceipt(result map[string]any, ref evidenceReference) bool {
	selected, cumulative, formulas, total := evidenceInt(result, "selected_explicit_cells"), evidenceInt(result, "cumulative_source_selected_cells"), evidenceInt(result, "selected_formula_cells"), evidenceInt(result, "source_total_explicit_cells")
	if result["accepted"] != false || result["canonical_admission"] != "forbidden_in_this_adapter" || result["schema"] != "review-only-evidence-selection-count-v1" || evidenceString(result, "source_sha256") != ref.SourceSHA256 || evidenceString(result, "manifest_sha256") != ref.ManifestSHA256 || selected < 1 || cumulative < selected || cumulative > maxWorkbookEvidenceCells || formulas < 0 || formulas > selected || total < cumulative || total > maxSourceGridCells || result["source_exceeds_existing_application_cap"] != (total > maxWorkbookEvidenceCells) {
		return false
	}
	for _, key := range []string{"parser_sha256", "chunked_parser_sha256", "selection_content_sha256"} {
		if !evidenceHashRE.MatchString(evidenceString(result, key)) {
			return false
		}
	}
	gates, ok := result["required_review_gates"].([]any)
	if !ok {
		if values, valid := result["required_review_gates"].([]string); valid {
			gates = make([]any, len(values))
			for i, v := range values {
				gates[i] = v
			}
			ok = true
		}
	}
	required := []string{"original_source_hash_and_selected_range_binding", "formula_cache_freshness_evidence", "formula_and_named_dependency_resolution", "explicit_cache_use_approval", "numeric_precision_and_identity_review", "date_style_epoch_and_unit_review", "mapping_grain_and_period_review", "existing_canonical_validation_and_legal_qualification"}
	if !ok || len(gates) != len(required) {
		return false
	}
	for i, g := range required {
		if gates[i] != g {
			return false
		}
	}
	return true
}
func evidenceSelectionView(selection evidenceSelection, currentCount int) map[string]any {
	raw, _ := json.Marshal(selection)
	var view map[string]any
	json.Unmarshal(raw, &view)
	view["current_cumulative_source_selected_cells"] = currentCount
	return view
}
func (b *evidenceBridge) transactionLock() (*os.File, error) {
	fd, err := syscall.Open(filepath.Join(filepath.Dir(b.indexPath), ".source-evidence-transaction.lock"), syscall.O_CREAT|syscall.O_RDWR|syscall.O_NOFOLLOW, 0600)
	if err != nil {
		return nil, err
	}
	file := os.NewFile(uintptr(fd), "source-evidence-transaction-lock")
	if err = syscall.Flock(fd, syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		file.Close()
		return nil, err
	}
	return file, nil
}
func (b *evidenceBridge) selectRange(w http.ResponseWriter, r *http.Request, ref evidenceReference, index *evidenceIndex) {
	var req evidenceSelectionRequest
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16<<10))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&req); err != nil {
		evidenceFailure(w, 400, "EVIDENCE_SELECTION_REQUEST_INVALID")
		return
	}
	var extra any
	if decoder.Decode(&extra) != io.EOF {
		evidenceFailure(w, 400, "EVIDENCE_SELECTION_REQUEST_INVALID")
		return
	}
	if code := validateEvidenceSelection(req); code != "" {
		evidenceFailure(w, 400, code)
		return
	}
	if req.ExpectedSourceSHA256 != ref.SourceSHA256 || req.ExpectedManifestSHA256 != ref.ManifestSHA256 {
		evidenceFailure(w, 409, "EVIDENCE_SOURCE_CHANGED")
		return
	}
	fingerprint := evidenceSelectionFingerprint(ref, req)
	var existing *evidenceSelection
	for _, selection := range index.Selections {
		if selection.ClientID == ref.ClientID && selection.Fingerprint == fingerprint {
			x := selection
			existing = &x
			break
		}
	}
	if existing == nil && len(index.Selections) >= evidenceSelectionLimit {
		evidenceFailure(w, 422, "SELECTION_COUNT_LIMIT")
		return
	}
	prior := []evidenceRange{}
	for _, selection := range index.Selections {
		if selection.ClientID == ref.ClientID && selection.SourceSHA256 == ref.SourceSHA256 && (existing == nil || selection.ID != existing.ID) {
			prior = append(prior, selection.Request.Range)
		}
	}
	request := map[string]any{"expected_manifest_sha256": ref.ManifestSHA256, "expected_source_sha256": ref.SourceSHA256, "range": req.Range, "previous_ranges": prior}
	// Recompute on replay too. This verifies original, manifest AND selected chunks;
	// a previous successful response is never evidence of current artifact integrity.
	result, err := b.run("selection", ref.ID, "", request)
	if err != nil {
		evidenceFailure(w, 500, "EVIDENCE_WORKER_FAILED")
		return
	}
	if code := evidenceRejected(result); code != "" {
		evidenceFailure(w, 422, code)
		return
	}
	if !validEvidenceSelectionReceipt(result, ref) {
		evidenceFailure(w, 422, "EVIDENCE_SELECTION_RECEIPT_INVALID")
		return
	}
	cumulative := evidenceInt(result, "cumulative_source_selected_cells")
	if existing != nil {
		if evidenceString(result, "selection_content_sha256") != evidenceString(existing.Receipt, "selection_content_sha256") || evidenceInt(result, "selected_explicit_cells") != evidenceInt(existing.Receipt, "selected_explicit_cells") || evidenceInt(result, "selected_formula_cells") != evidenceInt(existing.Receipt, "selected_formula_cells") {
			evidenceFailure(w, 409, "EVIDENCE_SOURCE_CHANGED")
			return
		}
		reply(w, 200, evidenceSelectionView(*existing, cumulative))
		return
	}
	rawReceipt, _ := json.Marshal(result)
	selection := evidenceSelection{ID: id(), EvidenceID: ref.ID, ClientID: ref.ClientID, Period: ref.Period, SourceSHA256: ref.SourceSHA256, Fingerprint: fingerprint, Request: req, Receipt: result, ReceiptSHA256: hash(rawReceipt), Status: "quarantined_mapping_draft", Accepted: false, CanonicalAdmission: "forbidden", CreatedAt: now()}
	index.Selections[selection.ID] = selection
	if err = b.save(*index); err != nil {
		evidenceFailure(w, 500, "EVIDENCE_INDEX_SAVE_FAILED")
		return
	}
	reply(w, 201, evidenceSelectionView(selection, cumulative))
}
