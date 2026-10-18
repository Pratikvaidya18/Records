package formtsourceoutput

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"time"
)

const acknowledgmentVersion = "form-t-source-synthetic-four-file-review-v1"
const acknowledgmentText = "I have reviewed all four synthetic Form T artifacts and their previews for September 2026. This is a development-only declaration, not qualified identity, legal approval, a signature or permission to use real data."

type Preview struct {
	ArtifactID   string `json:"artifact_id"`
	FileName     string `json:"file_name"`
	MIME         string `json:"mime_type"`
	Bytes        int64  `json:"byte_length"`
	SHA256       string `json:"sha256"`
	SourceSHA256 string `json:"source_artifact_sha256"`
}
type ReviewReceipt struct {
	Period                string            `json:"period"`
	SetPins               map[string]string `json:"set_pins"`
	Artifacts             []Artifact        `json:"artifacts"`
	Previews              []Preview         `json:"previews"`
	ID                    string            `json:"receipt_id"`
	SHA256                string            `json:"receipt_sha256"`
	AcceptedAt            string            `json:"accepted_at"`
	JobID                 string            `json:"job_id"`
	ArtifactSetSHA256     string            `json:"artifact_set_sha256"`
	ReviewSnapshotSHA256  string            `json:"review_snapshot_sha256"`
	PreviewSetSHA256      string            `json:"preview_set_sha256"`
	ClientPartitionSHA256 string            `json:"client_partition_sha256"`
	AcknowledgmentVersion string            `json:"acknowledgment_version"`
	ReviewedArtifactIDs   []string          `json:"reviewed_artifact_ids"`
	RequestID             string            `json:"request_id"`
	ReviewedRevision      int               `json:"reviewed_revision"`
	IdentityQualified     bool              `json:"identity_qualified"`
	LegalQualified        bool              `json:"legal_qualified"`
}
type ReviewEvent struct {
	Receipt           *ReviewReceipt `json:"receipt,omitempty"`
	Revision          int            `json:"revision"`
	Type              string         `json:"type"`
	At                string         `json:"at"`
	ArtifactSetSHA256 string         `json:"artifact_set_sha256"`
	SnapshotSHA256    string         `json:"review_snapshot_sha256"`
	ReceiptSHA256     string         `json:"receipt_sha256,omitempty"`
	Reason            string         `json:"reason,omitempty"`
	PreviousSHA256    string         `json:"previous_event_sha256"`
	SHA256            string         `json:"event_sha256"`
}
type ReviewState struct {
	State                 string         `json:"state"`
	Revision              int            `json:"revision"`
	SnapshotSHA256        string         `json:"snapshot_sha256"`
	AcknowledgmentVersion string         `json:"acknowledgment_version"`
	AcknowledgmentText    string         `json:"acknowledgment_text"`
	Receipt               *ReviewReceipt `json:"receipt,omitempty"`
	InvalidationReason    string         `json:"invalidation_reason,omitempty"`
	Ledger                []ReviewEvent  `json:"ledger"`
}

func digestJSON(x any) string {
	b, _ := json.Marshal(x)
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:])
}
func digestStruct(x any, exclude string) string {
	b, _ := json.Marshal(x)
	var m map[string]any
	_ = json.Unmarshal(b, &m)
	delete(m, exclude)
	return digestJSON(m)
}
func previewSetDigest(m *Manifest) string {
	a := append([]Preview(nil), m.Previews...)
	sort.Slice(a, func(i, j int) bool { return a[i].ArtifactID < a[j].ArtifactID })
	items := []map[string]any{}
	for _, p := range a {
		items = append(items, map[string]any{"artifact_id": p.ArtifactID, "file_name": p.FileName, "mime_type": p.MIME, "byte_length": p.Bytes, "sha256": p.SHA256, "source_artifact_sha256": p.SourceSHA256})
	}
	return digestJSON(map[string]any{"schema": "form-t-source-synthetic-preview-set-v1", "artifact_set_sha256": m.ArtifactSetSHA256, "previews": items})
}
func reviewSnapshot(j *Job) string {
	return digestJSON(map[string]any{"schema": "form-t-source-synthetic-review-snapshot-v1", "job_id": j.ID, "reviewed_revision": 1, "period": j.Period, "artifact_set_sha256": j.Manifest.ArtifactSetSHA256, "preview_set_sha256": j.Manifest.PreviewSetSHA256, "set_pins": j.Manifest.SetPins, "acknowledgment_version": acknowledgmentVersion, "acknowledgment_text": acknowledgmentText})
}
func validatePreviews(dir string, m *Manifest) error {
	if len(m.Previews) != 4 || m.PreviewSetSHA256 != previewSetDigest(m) {
		return errInvalid
	}
	files := map[string]string{}
	for _, a := range m.Artifacts {
		files[a.ID] = a.SHA256
	}
	seen := map[string]bool{}
	for _, p := range m.Previews {
		if files[p.ArtifactID] == "" || p.SourceSHA256 != files[p.ArtifactID] || seen[p.ArtifactID] || p.FileName != p.ArtifactID+".png" || p.MIME != "image/png" {
			return errInvalid
		}
		seen[p.ArtifactID] = true
		if _, e := readPreview(dir, p); e != nil {
			return e
		}
	}
	entries, e := os.ReadDir(filepath.Join(dir, "review-previews"))
	if e != nil || len(entries) != 4 {
		return errInvalid
	}
	return nil
}
func readPreview(dir string, p Preview) ([]byte, error) {
	b, e := readBounded(dir, "review-previews", p.FileName, p.Bytes, p.SHA256)
	if e != nil {
		return nil, e
	}
	if !bytes.HasPrefix(b, []byte("\x89PNG\r\n\x1a\n")) {
		return nil, errInvalid
	}
	return b, nil
}
func readBounded(dir, subdir, name string, size int64, pin string) ([]byte, error) {
	if size <= 0 || size > MaxArtifactBytes || len(pin) != 64 || filepath.Base(name) != name {
		return nil, errInvalid
	}
	root := filepath.Join(dir, subdir)
	parent, e := os.Lstat(root)
	if e != nil || !parent.IsDir() || parent.Mode()&os.ModeSymlink != 0 {
		return nil, errInvalid
	}
	p := filepath.Join(root, name)
	st, e := os.Lstat(p)
	if e != nil || !st.Mode().IsRegular() || st.Size() != size {
		return nil, errInvalid
	}
	f, e := os.Open(p)
	if e != nil {
		return nil, e
	}
	defer f.Close()
	b, e := io.ReadAll(io.LimitReader(f, MaxArtifactBytes+1))
	if e != nil || int64(len(b)) != size {
		return nil, errInvalid
	}
	h := sha256.Sum256(b)
	if hex.EncodeToString(h[:]) != pin {
		return nil, errInvalid
	}
	return b, nil
}
func (s *Service) completeCurrent(r *http.Request, j *Job) (map[string][]byte, map[string][]byte, error) {
	if e := s.current(r.Context()); e != nil {
		return nil, nil, e
	}
	expected, pe := expectedSetPins(j.dir, s.runner.WorkerPin(), j.capture)
	if pe != nil || j.Manifest == nil || !reflect.DeepEqual(j.Manifest.SetPins, expected) || j.Manifest.ArtifactSetSHA256 != artifactSetDigest(j.Manifest) || j.Manifest.PreviewSetSHA256 != previewSetDigest(j.Manifest) {
		return nil, nil, errInvalid
	}
	files := map[string][]byte{}
	previews := map[string][]byte{}
	for _, a := range j.Manifest.Artifacts {
		b, e := readVerified(j.dir, a)
		if e != nil {
			return nil, nil, e
		}
		files[a.ID] = b
	}
	for _, p := range j.Manifest.Previews {
		b, e := readPreview(j.dir, p)
		if e != nil {
			return nil, nil, e
		}
		previews[p.ArtifactID] = b
	}
	if len(files) != 4 || len(previews) != 4 {
		return nil, nil, errInvalid
	}
	if err := r.Context().Err(); err != nil {
		return nil, nil, err
	}
	return files, previews, nil
}

// Call with s.mu held. No update or truncation of earlier events is permitted.
func appendLedger(j *Job, next *ReviewState, eventType, reason string) error {
	path := filepath.Join(j.dir, "review-ledger.jsonl")
	existing := []byte{}
	if len(j.ledgerBytes) > 0 {
		st, e := os.Lstat(path)
		if e != nil || !st.Mode().IsRegular() {
			return errInvalid
		}
		existing, e = os.ReadFile(path)
		if e != nil || !bytes.Equal(existing, j.ledgerBytes) {
			return errInvalid
		}
	}
	prev := ""
	if j.Review != nil && len(j.Review.Ledger) > 0 {
		prev = j.Review.Ledger[len(j.Review.Ledger)-1].SHA256
	}
	event := ReviewEvent{Revision: next.Revision, Type: eventType, At: time.Now().UTC().Format(time.RFC3339Nano), ArtifactSetSHA256: j.Manifest.ArtifactSetSHA256, SnapshotSHA256: next.SnapshotSHA256, PreviousSHA256: prev, Reason: reason}
	if next.Receipt != nil {
		event.ReceiptSHA256 = next.Receipt.SHA256
	}
	if eventType == "accepted" {
		event.Receipt = next.Receipt
	}
	event.SHA256 = digestStruct(event, "event_sha256")
	line, e := json.Marshal(event)
	if e != nil {
		return e
	}
	line = append(line, '\n')
	flags := os.O_WRONLY | os.O_APPEND
	if len(j.ledgerBytes) == 0 {
		flags |= os.O_CREATE | os.O_EXCL
	}
	f, e := os.OpenFile(path, flags, 0600)
	if e != nil {
		return e
	}
	n, e := f.Write(line)
	if e == nil && n != len(line) {
		e = io.ErrShortWrite
	}
	if e == nil {
		e = f.Sync()
	}
	closeErr := f.Close()
	if e != nil {
		return e
	}
	if closeErr != nil {
		return closeErr
	}
	next.Ledger = append(append([]ReviewEvent(nil), next.Ledger...), event)
	j.ledgerBytes = append(append([]byte(nil), existing...), line...)
	j.Review = next
	return nil
}
func ledgerCurrent(j *Job) bool {
	if j.Review == nil || len(j.ledgerBytes) == 0 {
		return false
	}
	p := filepath.Join(j.dir, "review-ledger.jsonl")
	st, e := os.Lstat(p)
	if e != nil || !st.Mode().IsRegular() || st.Size() != int64(len(j.ledgerBytes)) {
		return false
	}
	b, e := os.ReadFile(p)
	return e == nil && bytes.Equal(b, j.ledgerBytes)
}
func (s *Service) invalidate(id, reason string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	j := s.jobs[id]
	if j == nil || j.Review == nil || j.Review.State == "invalidated" {
		return
	}
	next := *j.Review
	next.State = "invalidated"
	next.Revision++
	next.InvalidationReason = reason
	if e := appendLedger(j, &next, "invalidated", reason); e != nil {
		next.InvalidationReason = "REVIEW_LEDGER_INTEGRITY_FAILED"
		j.Review = &next
	}
}

type acceptanceRequest struct {
	RequestID         string   `json:"request_id"`
	ArtifactSetSHA256 string   `json:"artifact_set_sha256"`
	SnapshotSHA256    string   `json:"review_snapshot_sha256"`
	Version           string   `json:"acknowledgment_version"`
	ArtifactIDs       []string `json:"reviewed_artifact_ids"`
	Declaration       bool     `json:"declaration"`
}

func decodeAcceptance(r *http.Request) (acceptanceRequest, error) {
	var out acceptanceRequest
	if r.Header.Get("Content-Type") != "application/json" {
		return out, errInvalid
	}
	b, e := io.ReadAll(io.LimitReader(r.Body, 4097))
	if e != nil || len(b) > 4096 {
		return out, errInvalid
	}
	d := json.NewDecoder(bytes.NewReader(b))
	tok, e := d.Token()
	if e != nil || tok != json.Delim('{') {
		return out, errInvalid
	}
	keys := map[string]bool{}
	for d.More() {
		t, e := d.Token()
		if e != nil {
			return out, errInvalid
		}
		k, ok := t.(string)
		if !ok || keys[k] {
			return out, errInvalid
		}
		switch k {
		case "request_id", "artifact_set_sha256", "review_snapshot_sha256", "acknowledgment_version", "reviewed_artifact_ids", "declaration":
		default:
			return out, errInvalid
		}
		keys[k] = true
		var x json.RawMessage
		if d.Decode(&x) != nil {
			return out, errInvalid
		}
	}
	if _, e = d.Token(); e != nil || d.Decode(new(any)) != io.EOF {
		return out, errInvalid
	}
	if len(keys) != 6 {
		return out, errInvalid
	}
	decoder := json.NewDecoder(bytes.NewReader(b))
	decoder.DisallowUnknownFields()
	if decoder.Decode(&out) != nil {
		return out, errInvalid
	}
	expected := []string{"part-i-pdf", "part-i-xlsx", "part-ii-pdf", "part-ii-xlsx"}
	ids := append([]string(nil), out.ArtifactIDs...)
	sort.Strings(ids)
	if !out.Declaration || out.Version != acknowledgmentVersion || !uuidRE.MatchString(out.RequestID) || len(out.ArtifactSetSHA256) != 64 || len(out.SnapshotSHA256) != 64 || !reflect.DeepEqual(ids, expected) {
		return out, errInvalid
	}
	return out, nil
}
func (s *Service) acceptReview(w http.ResponseWriter, r *http.Request, j *Job) {
	req, e := decodeAcceptance(r)
	if e != nil {
		fail(w, 400, "EXPLICIT_FOUR_FILE_DECLARATION_REQUIRED")
		return
	}
	if _, _, e = s.completeCurrent(r, j); e != nil {
		s.currentFailure(w, j.ID, e)
		return
	}
	var response *Job
	e = s.provider.WithCurrent(r.Context(), j.capture, PurposeAcceptance, func(ctx context.Context) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		if !s.enabled() {
			return ErrDisabled
		}
		s.mu.Lock()
		defer s.mu.Unlock()
		current := s.jobs[j.ID]
		if current == nil || current.Review == nil || current.Review.State == "invalidated" || !ledgerCurrent(current) {
			return ErrStaleSource
		}
		if req.ArtifactSetSHA256 != current.Manifest.ArtifactSetSHA256 || req.SnapshotSHA256 != current.Review.SnapshotSHA256 {
			return errReviewConflict
		}
		if current.Review.State == "accepted" {
			copied := *current
			response = &copied
			return nil
		}
		h := sha256.Sum256([]byte(current.client))
		receipt := &ReviewReceipt{ID: uuid(), AcceptedAt: time.Now().UTC().Format(time.RFC3339Nano), JobID: current.ID, ArtifactSetSHA256: current.Manifest.ArtifactSetSHA256, ReviewSnapshotSHA256: current.Review.SnapshotSHA256, PreviewSetSHA256: current.Manifest.PreviewSetSHA256, ClientPartitionSHA256: hex.EncodeToString(h[:]), AcknowledgmentVersion: acknowledgmentVersion, ReviewedArtifactIDs: []string{"part-i-pdf", "part-i-xlsx", "part-ii-pdf", "part-ii-xlsx"}, RequestID: req.RequestID, ReviewedRevision: current.Review.Revision, Period: current.Period}
		receipt.SetPins = map[string]string{}
		for k, v := range current.Manifest.SetPins {
			receipt.SetPins[k] = v
		}
		receipt.Artifacts = append([]Artifact(nil), current.Manifest.Artifacts...)
		receipt.Previews = append([]Preview(nil), current.Manifest.Previews...)
		receipt.SHA256 = digestStruct(receipt, "receipt_sha256")
		next := *current.Review
		next.State = "accepted"
		next.Revision++
		next.Receipt = receipt
		if e := appendLedger(current, &next, "accepted", ""); e != nil {
			return ErrUnavailable
		}
		copied := *current
		response = &copied
		return nil
	})
	if e != nil {
		s.sourceFailure(w, j.ID, e)
		return
	}
	respond(w, 200, response)
}
