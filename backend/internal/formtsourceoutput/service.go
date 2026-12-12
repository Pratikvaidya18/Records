// Package formtsourceoutput is a reviewed-source synthetic development preview service.
// It accepts only stored source-review references, not browser facts or production authority.
package formtsourceoutput

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"sort"
	"strings"
	"sync"
)

const BasePath = "/api/form-t-source-output"
const ProfileID = "synthetic-september-complete-source-v1"
const Period = "2026-09"
const MaxArtifactBytes = 16 * 1024 * 1024
const maxJobs = 8

var uuidRE = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`)
var clientRE = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_-]{0,63}$`)
var errInvalid = errors.New("invalid preview artifact")
var errReviewConflict = errors.New("review request does not match current set")

type Artifact struct {
	ID       string `json:"artifact_id"`
	Part     string `json:"part_id"`
	Format   string `json:"format"`
	FileName string `json:"file_name"`
	MIME     string `json:"mime_type"`
	Bytes    int64  `json:"byte_length"`
	SHA256   string `json:"sha256"`
}
type Manifest struct {
	Previews            []Preview         `json:"previews"`
	PreviewSetSHA256    string            `json:"preview_set_sha256"`
	SetPins             map[string]string `json:"set_pins"`
	ArtifactSetSHA256   string            `json:"artifact_set_sha256"`
	Schema              string            `json:"schema_version"`
	Synthetic           bool              `json:"synthetic"`
	Profile             string            `json:"profile_id"`
	Period              string            `json:"period"`
	EmployeeCount       int               `json:"employee_count"`
	LegalQualified      bool              `json:"legal_qualified"`
	ProductionQualified bool              `json:"production_qualified"`
	SignatureGenerated  bool              `json:"signature_generated"`
	CompilerPin         string            `json:"compiler_manifest_sha256"`
	AdapterPin          string            `json:"adapter_manifest_sha256"`
	NativePin           string            `json:"native_baseline_manifest_sha256"`
	WorkerPin           string            `json:"worker_pins_sha256"`
	Artifacts           []Artifact        `json:"artifacts"`
	Limitations         []string          `json:"limitations"`
}
type Job struct {
	SourceReviewID         string `json:"source_review_id"`
	SourceReviewDigest     string `json:"source_review_digest"`
	SourceEnvelopeSHA256   string `json:"source_envelope_sha256"`
	capture                CapturedSource
	Review                 *ReviewState `json:"review,omitempty"`
	ledgerBytes            []byte
	ID                     string    `json:"job_id"`
	Status                 string    `json:"status"`
	Synthetic              bool      `json:"synthetic"`
	Period                 string    `json:"period"`
	Label                  string    `json:"label"`
	Error                  string    `json:"error_code,omitempty"`
	Manifest               *Manifest `json:"manifest,omitempty"`
	client, requestID, dir string
}
type Runner interface {
	Check(context.Context) error
	Run(context.Context, string, CapturedSource) error
	WorkerPin() string
}
type Service struct {
	mu       sync.Mutex
	jobs     map[string]*Job
	requests map[string]string
	busy     bool
	runner   Runner
	provider Provider
	enabled  func() bool
	root     string
}

func New(runner Runner, provider Provider, enabled func() bool, root string) *Service {
	return &Service{jobs: map[string]*Job{}, requests: map[string]string{}, runner: runner, provider: provider, enabled: enabled, root: root}
}
func uuid() string {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	b[6] = (b[6] & 15) | 64
	b[8] = (b[8] & 63) | 128
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:])
}
func respond(w http.ResponseWriter, code int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(body)
}
func fail(w http.ResponseWriter, code int, reason string) {
	respond(w, code, map[string]string{"error_code": reason})
}
func (s *Service) current(ctx context.Context) error {
	if s.provider == nil {
		return ErrUnavailable
	}
	if !s.enabled() {
		return ErrDisabled
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := s.runner.Check(ctx); err != nil {
		return err
	}
	// Currentness may block while source/runtime pins are checked. Revocation
	// during that check must fail before accepting or serving any result.
	if !s.enabled() {
		return ErrDisabled
	}
	return ctx.Err()
}
func (s *Service) currentFailure(w http.ResponseWriter, id string, err error) {
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) || errors.Is(err, ErrUnavailable) {
		// A normal request abort or check timeout is not evidence that any
		// pinned input changed. Do not mutate an otherwise unchanged review.
		fail(w, 503, "CURRENTNESS_CHECK_INTERRUPTED")
		return
	}
	s.invalidate(id, "ARTIFACT_OR_PIN_CHANGED")
	fail(w, 409, "REVIEW_NO_LONGER_CURRENT")
}
func decodeRequest(r *http.Request) (map[string]string, error) {
	if r.Header.Get("Content-Type") != "application/json" {
		return nil, errInvalid
	}
	raw, readErr := io.ReadAll(io.LimitReader(r.Body, 4097))
	if readErr != nil || len(raw) > 4096 {
		return nil, errInvalid
	}
	d := json.NewDecoder(bytes.NewReader(raw))
	tok, e := d.Token()
	if e != nil || tok != json.Delim('{') {
		return nil, errInvalid
	}
	m := map[string]string{}
	for d.More() {
		t, e := d.Token()
		if e != nil {
			return nil, errInvalid
		}
		k, ok := t.(string)
		if !ok {
			return nil, errInvalid
		}
		if _, exists := m[k]; exists {
			return nil, errInvalid
		}
		if k != "source_review_id" && k != "expected_review_digest" && k != "request_id" {
			return nil, errInvalid
		}
		var v string
		if d.Decode(&v) != nil {
			return nil, errInvalid
		}
		m[k] = v
	}
	if _, e = d.Token(); e != nil {
		return nil, errInvalid
	}
	if d.Decode(new(any)) != io.EOF {
		return nil, errInvalid
	}
	if len(m) != 3 || !safeReference(m["source_review_id"], 128) || !digestPattern.MatchString(m["expected_review_digest"]) || !uuidRE.MatchString(m["request_id"]) {
		return nil, errInvalid
	}
	return m, nil
}
func (s *Service) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	if !s.enabled() {
		s.mu.Lock()
		ids := []string{}
		for id, j := range s.jobs {
			if j.Status == "ready" {
				ids = append(ids, id)
			}
		}
		s.mu.Unlock()
		for _, id := range ids {
			s.invalidate(id, "DEVELOPMENT_MODE_DISABLED")
		}
		fail(w, 503, "SOURCE_OUTPUT_DISABLED")
		return
	}
	q, queryErr := url.ParseQuery(r.URL.RawQuery)
	if queryErr != nil || len(q) != 1 || len(q["client_id"]) != 1 || !clientRE.MatchString(q.Get("client_id")) {
		fail(w, 400, "CLIENT_SCOPE_REQUIRED")
		return
	}
	client := q.Get("client_id")
	p := strings.TrimPrefix(r.URL.Path, BasePath)
	if p == "/capabilities" && r.Method == http.MethodGet {
		if s.current(r.Context()) != nil {
			fail(w, 503, "PIPELINE_PINS_UNAVAILABLE")
			return
		}
		respond(w, 200, map[string]any{"enabled": true, "mode": "reviewed_synthetic_uploads_only", "profile_id": ProfileID, "period": Period, "synthetic": true, "employee_count": 1, "parts": []map[string]any{{"part_id": "part-i", "label": "Part I — Muster roll", "formats": []string{"xlsx", "pdf"}}, {"part_id": "part-ii", "label": "Part II — Wages", "formats": []string{"xlsx", "pdf"}}}, "limitations": []string{"Reviewed uploaded synthetic source profile; one employee and two original files.", "Original print scale: 26% and 34%.", "Development client partitioning is not authentication; no production or legal qualification."}})
		return
	}
	if p == "/jobs" && r.Method == http.MethodPost {
		m, err := decodeRequest(r)
		if err != nil {
			fail(w, 400, "INVALID_SOURCE_REVIEW_REQUEST")
			return
		}
		if err = s.current(r.Context()); err != nil {
			s.sourceFailure(w, "", err)
			return
		}
		ref := SourceRef{ClientID: client, ReviewID: m["source_review_id"], ExpectedReviewDigest: m["expected_review_digest"]}
		capture, err := s.provider.Capture(r.Context(), ref)
		if err != nil {
			s.sourceFailure(w, "", err)
			return
		}
		var result *Job
		status := 202
		reason := ""
		start := false
		err = s.provider.WithCurrent(r.Context(), capture, PurposeCompilePreflight, func(ctx context.Context) error {
			if err := ctx.Err(); err != nil {
				return err
			}
			if !s.enabled() {
				return ErrDisabled
			}
			s.mu.Lock()
			defer s.mu.Unlock()
			key := client + ":" + m["request_id"]
			if id, ok := s.requests[key]; ok {
				j := s.jobs[id]
				if j.capture.SourceRef() != ref || j.capture.EnvelopeSHA256() != capture.EnvelopeSHA256() {
					status = 409
					reason = "REQUEST_ID_SOURCE_CONFLICT"
					return nil
				}
				copied := *j
				result = &copied
				return nil
			}
			if s.busy {
				status = 409
				reason = "RENDERER_BUSY"
				return nil
			}
			if len(s.jobs) >= maxJobs {
				status = 429
				reason = "SESSION_JOB_LIMIT"
				return nil
			}
			dir, e := os.MkdirTemp(s.root, "form-t-source-job-")
			if e != nil {
				return ErrUnavailable
			}
			job := &Job{ID: uuid(), Status: "running", Synthetic: true, Period: Period, Label: "Reviewed uploaded synthetic sources · one employee · September 2026", SourceReviewID: ref.ReviewID, SourceReviewDigest: ref.ExpectedReviewDigest, SourceEnvelopeSHA256: capture.EnvelopeSHA256(), capture: capture, client: client, requestID: m["request_id"], dir: dir}
			s.jobs[job.ID] = job
			s.requests[key] = job.ID
			s.busy = true
			copied := *job
			result = &copied
			start = true
			return nil
		})
		if err != nil {
			s.sourceFailure(w, "", err)
			return
		}
		if reason != "" {
			fail(w, status, reason)
			return
		}
		if start {
			go s.execute(result.ID, result.dir, result.capture)
		}
		respond(w, status, result)
		return
	}

	pieces := strings.Split(strings.Trim(p, "/"), "/")
	if len(pieces) < 2 || len(pieces) > 4 || pieces[0] != "jobs" || !uuidRE.MatchString(pieces[1]) {
		fail(w, 404, "NOT_FOUND")
		return
	}
	reviewAction := len(pieces) == 3 && pieces[2] == "review-acceptance" && r.Method == http.MethodPost
	reviewRead := len(pieces) == 3 && pieces[2] == "review" && r.Method == http.MethodGet
	if !reviewAction && !reviewRead && r.Method != http.MethodGet {
		fail(w, 404, "NOT_FOUND")
		return
	}
	if len(pieces) == 3 && !reviewAction && !reviewRead {
		fail(w, 404, "NOT_FOUND")
		return
	}
	if len(pieces) == 4 && pieces[2] != "files" && pieces[2] != "previews" {
		fail(w, 404, "NOT_FOUND")
		return
	}
	s.mu.Lock()
	job, ok := s.jobs[pieces[1]]
	if !ok || job.client != client {
		s.mu.Unlock()
		fail(w, 404, "NOT_FOUND")
		return
	}
	copyJob := *job
	s.mu.Unlock()
	if copyJob.Status != "ready" {
		if len(pieces) == 2 {
			respond(w, 200, &copyJob)
		} else {
			fail(w, 409, "ARTIFACTS_NOT_READY")
		}
		return
	}
	if copyJob.Review == nil {
		fail(w, 409, "REVIEW_NOT_AVAILABLE")
		return
	}
	if reviewAction {
		s.acceptReview(w, r, &copyJob)
		return
	}
	if copyJob.Review.State == "invalidated" {
		if len(pieces) < 4 {
			respond(w, 200, &copyJob)
		} else {
			fail(w, 409, "REVIEW_NO_LONGER_CURRENT")
		}
		return
	}
	files, previews, err := s.completeCurrent(r, &copyJob)
	if err != nil {
		s.currentFailure(w, copyJob.ID, err)
		return
	}
	purpose := PurposePreview
	if len(pieces) == 4 && pieces[2] == "files" {
		purpose = PurposeExport
	}
	err = s.provider.WithCurrent(r.Context(), copyJob.capture, purpose, func(ctx context.Context) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		if !s.enabled() {
			return ErrDisabled
		}
		s.mu.Lock()
		defer s.mu.Unlock()
		live := s.jobs[copyJob.ID]
		if live == nil || live.Review == nil || live.Review.State == "invalidated" || !ledgerCurrent(live) {
			return ErrStaleSource
		}
		if live.Manifest.ArtifactSetSHA256 != copyJob.Manifest.ArtifactSetSHA256 || live.Review.SnapshotSHA256 != copyJob.Review.SnapshotSHA256 {
			return ErrStaleSource
		}
		copyJob = *live
		return nil
	})
	if err != nil {
		s.sourceFailure(w, copyJob.ID, err)
		return
	}

	if len(pieces) < 4 {
		respond(w, 200, &copyJob)
		return
	}
	if pieces[2] == "previews" {
		body, ok := previews[pieces[3]]
		if !ok {
			fail(w, 404, "NOT_FOUND")
			return
		}
		w.Header().Set("Content-Type", "image/png")
		w.Header().Set("Content-Disposition", "inline")
		w.WriteHeader(200)
		_, _ = w.Write(body)
		return
	}
	if copyJob.Review.State != "accepted" || copyJob.Review.Receipt == nil || copyJob.Review.Receipt.ArtifactSetSHA256 != copyJob.Manifest.ArtifactSetSHA256 || copyJob.Review.Receipt.ReviewSnapshotSHA256 != copyJob.Review.SnapshotSHA256 {
		fail(w, 409, "REVIEW_ACCEPTANCE_REQUIRED")
		return
	}
	var artifact *Artifact
	for i := range copyJob.Manifest.Artifacts {
		if copyJob.Manifest.Artifacts[i].ID == pieces[3] {
			artifact = &copyJob.Manifest.Artifacts[i]
			break
		}
	}
	if artifact == nil {
		fail(w, 404, "NOT_FOUND")
		return
	}
	body := files[artifact.ID]
	w.Header().Set("Content-Type", artifact.MIME)
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, artifact.FileName))
	w.Header().Set("Content-Length", fmt.Sprint(len(body)))
	w.Header().Set("X-Artifact-SHA256", artifact.SHA256)
	w.Header().Set("X-Review-Receipt-SHA256", copyJob.Review.Receipt.SHA256)
	w.WriteHeader(200)
	_, _ = w.Write(body)
}

func (s *Service) execute(id, dir string, capture CapturedSource) {
	ctx, cancel := context.WithTimeout(context.Background(), WorkerTimeout)
	defer cancel()
	err := s.runner.Run(ctx, dir, capture)
	var manifest *Manifest
	if err == nil {
		manifest, err = loadManifest(dir, s.runner.WorkerPin(), capture)
	}
	if err == nil {
		err = s.current(ctx)
	}
	if err == nil {
		err = s.provider.WithCurrent(ctx, capture, PurposeCompileCommit, func(ctx context.Context) error {
			if e := ctx.Err(); e != nil {
				return e
			}
			if !s.enabled() {
				return ErrDisabled
			}
			s.mu.Lock()
			defer s.mu.Unlock()
			j := s.jobs[id]
			if j == nil || j.capture.EnvelopeSHA256() != capture.EnvelopeSHA256() {
				return ErrStaleSource
			}
			j.Manifest = manifest
			review := &ReviewState{State: "pending", Revision: 1, AcknowledgmentVersion: acknowledgmentVersion, AcknowledgmentText: acknowledgmentText}
			review.SnapshotSHA256 = reviewSnapshot(j)
			if e := appendLedger(j, review, "generated", ""); e != nil {
				j.Manifest = nil
				return e
			}
			j.Status = "ready"
			return nil
		})
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.busy = false
	if err != nil {
		j := s.jobs[id]
		j.Status = "failed"
		j.Error = "SOURCE_SYNTHETIC_RENDER_FAILED"
		j.Manifest = nil
		j.Review = nil
	}
}
func (s *Service) sourceFailure(w http.ResponseWriter, id string, err error) {
	if errors.Is(err, errReviewConflict) {
		fail(w, 409, "REVIEW_NO_LONGER_CURRENT")
		return
	}
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) || errors.Is(err, ErrUnavailable) {
		fail(w, 503, "SOURCE_CURRENTNESS_UNAVAILABLE")
		return
	}
	if errors.Is(err, ErrDisabled) {
		if id != "" {
			s.invalidate(id, "DEVELOPMENT_MODE_DISABLED")
		}
		fail(w, 503, "SOURCE_OUTPUT_DISABLED")
		return
	}
	if errors.Is(err, ErrIncompleteSource) {
		if id != "" {
			s.invalidate(id, "SOURCE_NO_LONGER_COMPLETE")
		}
		fail(w, 409, "SOURCE_NO_LONGER_COMPLETE")
		return
	}
	if errors.Is(err, ErrUnsupportedSource) {
		if id != "" {
			s.invalidate(id, "SOURCE_PROFILE_NO_LONGER_SUPPORTED")
		}
		fail(w, 409, "SOURCE_PROFILE_UNSUPPORTED")
		return
	}
	if id != "" {
		s.invalidate(id, "SOURCE_OR_REVIEW_CHANGED")
	}
	fail(w, 409, "SOURCE_REVIEW_NO_LONGER_CURRENT")
}
func loadManifest(dir, workerPin string, capture CapturedSource) (*Manifest, error) {
	p := filepath.Join(dir, "manifest.json")
	st, err := os.Lstat(p)
	if err != nil || !st.Mode().IsRegular() || st.Size() > 65536 {
		return nil, errInvalid
	}
	b, err := os.ReadFile(p)
	if err != nil {
		return nil, err
	}
	d := json.NewDecoder(bytes.NewReader(b))
	d.DisallowUnknownFields()
	var m Manifest
	if d.Decode(&m) != nil || d.Decode(new(any)) != io.EOF {
		return nil, errInvalid
	}
	if m.Schema != "form-t-source-synthetic-artifacts-v1" || !m.Synthetic || m.Profile != ProfileID || m.Period != Period || m.EmployeeCount != 1 || m.LegalQualified || m.ProductionQualified || m.SignatureGenerated || m.WorkerPin != workerPin || m.CompilerPin != CompilerPin || m.AdapterPin != AdapterPin || m.NativePin != NativePin || len(m.Artifacts) != 4 {
		return nil, errInvalid
	}
	pins, pinErr := expectedSetPins(dir, workerPin, capture)
	if pinErr != nil || !reflect.DeepEqual(m.SetPins, pins) || m.ArtifactSetSHA256 != artifactSetDigest(&m) {
		return nil, errInvalid
	}
	seen := map[string]bool{}
	for _, a := range m.Artifacts {
		stem := ""
		if a.Part == "part-i" {
			stem = "Form_T_Part_I_Synthetic"
		} else if a.Part == "part-ii" {
			stem = "Form_T_Part_II_Synthetic"
		} else {
			return nil, errInvalid
		}
		mime := ""
		if a.Format == "pdf" {
			mime = "application/pdf"
		} else if a.Format == "xlsx" {
			mime = "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet"
		} else {
			return nil, errInvalid
		}
		if a.ID != a.Part+"-"+a.Format || seen[a.ID] || a.FileName != stem+"."+a.Format || a.MIME != mime {
			return nil, errInvalid
		}
		seen[a.ID] = true
		if _, err := readVerified(dir, a); err != nil {
			return nil, err
		}
	}
	entries, err := os.ReadDir(filepath.Join(dir, "final"))
	if err != nil || len(entries) != 4 {
		return nil, errInvalid
	}
	if err := validatePreviews(dir, &m); err != nil {
		return nil, err
	}
	return &m, nil
}
func readVerified(dir string, a Artifact) ([]byte, error) {
	return readBounded(dir, "final", a.FileName, a.Bytes, a.SHA256)
}

func expectedSetPins(dir, workerPin string, capture CapturedSource) (map[string]string, error) {
	var env struct {
		Schema    string                     `json:"schema"`
		Mode      string                     `json:"mode"`
		ProfileID string                     `json:"profile_id"`
		Period    string                     `json:"period"`
		Pins      map[string]json.RawMessage `json:"pins"`
	}
	if json.Unmarshal(capture.EnvelopeBytes(), &env) != nil || env.Schema != "form-t-reviewed-source-envelope-v1" || env.Mode != "reviewed_synthetic_uploads_only" || env.ProfileID != ProfileID || env.Period != Period {
		return nil, errInvalid
	}
	pins := map[string]string{"selection_id": "supplied-ka-form-t-pilot", "selection_version": "1.0.0", "compiler_contract_digest": "422a523a2fd3000c735740c0748ee28a9e51b3342b26c9c27f49777bc879eecf", "template_part_i_sha256": "3e7fd9695baef219347869ac0a0fbf1731ed524fb482736010ace18c7c998b5b", "template_part_ii_sha256": "f94d8e8b74baa4cc8df2f2f0a793b3a115cf93285f35d5a507129af788d5b44e", "typed_fact_envelope_digest": capture.EnvelopeSHA256(), "explicit_period": Period, "source_review_id": capture.SourceRef().ReviewID, "source_review_digest": capture.SourceRef().ExpectedReviewDigest, "renderer_version_manifest_digest": workerPin, "adapter_manifest_sha256": AdapterPin, "compiler_version": "form-t-reviewed-source-compiler-1.0.0"}
	h := sha256.Sum256([]byte(capture.CurrentnessReference()))
	pins["source_currentness_reference_sha256"] = hex.EncodeToString(h[:])
	for _, key := range []string{"source_snapshot_sha256", "source_selection_sha256", "parser_admission_sha256", "mapping_review_sha256", "crosswalk_sha256", "catalog_sha256", "transform_policy_sha256", "status_policy_sha256", "profile_sha256", "population_sha256", "review_digest"} {
		var value string
		if json.Unmarshal(env.Pins[key], &value) != nil || !digestPattern.MatchString(value) {
			return nil, errInvalid
		}
		pins[key] = value
	}
	var reviewID string
	if json.Unmarshal(env.Pins["review_id"], &reviewID) != nil || reviewID != capture.SourceRef().ReviewID || pins["review_digest"] != capture.SourceRef().ExpectedReviewDigest {
		return nil, errInvalid
	}
	typedDir, e := os.Lstat(filepath.Join(dir, "typed"))
	if e != nil || !typedDir.IsDir() || typedDir.Mode()&os.ModeSymlink != 0 {
		return nil, errInvalid
	}
	for name, key := range map[string]string{"cell_plan.json": "compiler_cell_plan_digest", "compiler_request.json": "compiler_request_digest"} {
		p := filepath.Join(dir, "typed", name)
		st, e := os.Lstat(p)
		if e != nil || !st.Mode().IsRegular() || st.Size() <= 0 || st.Size() > MaxArtifactBytes {
			return nil, errInvalid
		}
		b, e := os.ReadFile(p)
		if e != nil {
			return nil, e
		}
		h := sha256.Sum256(b)
		pins[key] = hex.EncodeToString(h[:])
	}
	return pins, nil
}
func artifactSetDigest(m *Manifest) string {
	a := append([]Artifact(nil), m.Artifacts...)
	sort.Slice(a, func(i, j int) bool {
		if a[i].Part != a[j].Part {
			return a[i].Part < a[j].Part
		}
		return a[i].Format < a[j].Format
	})
	records := []map[string]any{}
	for _, f := range a {
		records = append(records, map[string]any{"artifact_id": f.ID, "part_id": f.Part, "format": f.Format, "file_name": f.FileName, "mime_type": f.MIME, "byte_length": f.Bytes, "sha256": f.SHA256})
	}
	b, _ := json.Marshal(map[string]any{"schema": "form-t-source-synthetic-artifact-set-v1", "set_pins": m.SetPins, "artifacts": records})
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:])
}
