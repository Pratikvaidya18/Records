// Package formtsourceoutput defines a private, synthetic-upload-only source seam.
// It does not itself authorize sources, expose HTTP, render, or qualify identity.
package formtsourceoutput

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"regexp"
	"unicode/utf8"
)

const MaxEnvelopeBytes = 2 * 1024 * 1024
const (
	PurposeCompilePreflight = "synthetic_form_t_source_compile_preflight_v1"
	PurposeCompileCommit    = "synthetic_form_t_source_compile_commit_v1"
	PurposePreview          = "synthetic_form_t_source_artifact_preview_v1"
	PurposeAcceptance       = "synthetic_form_t_source_artifact_acceptance_v1"
	PurposeExport           = "synthetic_form_t_source_artifact_export_v1"
)

var (
	ErrInvalidCapture    = errors.New("invalid synthetic Form T source capture")
	ErrStaleSource       = errors.New("synthetic Form T source or review is stale")
	ErrIncompleteSource  = errors.New("synthetic Form T source is incomplete")
	ErrUnsupportedSource = errors.New("synthetic Form T source profile or meaning is unsupported")
	ErrDisabled          = errors.New("synthetic Form T source preparation is disabled")
	ErrUnavailable       = errors.New("synthetic Form T source preparation is unavailable")
)
var digestPattern = regexp.MustCompile(`^[a-f0-9]{64}$`)

// SourceRef is a stored-review selector, never a fact/receipt payload.
// ClientID is a local development partition, not authenticated identity.
type SourceRef struct {
	ClientID             string
	ReviewID             string
	ExpectedReviewDigest string
}

// CapturedSource is immutable by construction. Its private fields prevent an
// HTTP JSON decoder from minting it. The configured Provider is still responsible
// for verifying source authority/currentness; the constructor is not authority.
type CapturedSource struct {
	ref                  SourceRef
	envelope             []byte
	envelopeSHA256       string
	currentnessReference string
}

func safeReference(s string, maximum int) bool {
	if len(s) == 0 || len(s) > maximum || !utf8.ValidString(s) {
		return false
	}
	for _, r := range s {
		if r < 32 || r > 126 {
			return false
		}
	}
	return true
}

func NewCapturedSource(ref SourceRef, envelope []byte, currentnessReference string) (CapturedSource, error) {
	trimmed := bytes.TrimSpace(envelope)
	if !safeReference(ref.ClientID, 64) || !safeReference(ref.ReviewID, 128) || !digestPattern.MatchString(ref.ExpectedReviewDigest) || !safeReference(currentnessReference, 1024) || len(envelope) == 0 || len(envelope) > MaxEnvelopeBytes || !utf8.Valid(envelope) || len(trimmed) == 0 || trimmed[0] != '{' || !json.Valid(envelope) {
		return CapturedSource{}, ErrInvalidCapture
	}
	sum := sha256.Sum256(envelope)
	return CapturedSource{ref: ref, envelope: append([]byte(nil), envelope...), envelopeSHA256: hex.EncodeToString(sum[:]), currentnessReference: currentnessReference}, nil
}
func (s CapturedSource) SourceRef() SourceRef         { return s.ref }
func (s CapturedSource) EnvelopeBytes() []byte        { return append([]byte(nil), s.envelope...) }
func (s CapturedSource) EnvelopeSHA256() string       { return s.envelopeSHA256 }
func (s CapturedSource) CurrentnessReference() string { return s.currentnessReference }
func ValidPurpose(purpose string) bool {
	switch purpose {
	case PurposeCompilePreflight, PurposeCompileCommit, PurposePreview, PurposeAcceptance, PurposeExport:
		return true
	}
	return false
}

// Capture verifies the complete current source/review dependency set and returns
// exact server-written envelope bytes. WithCurrent re-resolves that same set
// under the provider's current serialized boundary and invokes the short callback
// only while it remains current for the exact purpose. Never run rendering inside
// this callback. A stored capture receipt is not a fresh production/privacy lease.
// Cancellation must block the operation without inventing source-change evidence.
// Return context.Canceled/DeadlineExceeded unchanged for interrupted checks; use
// the package sentinels for stale/incomplete/unsupported/disabled/unavailable.
// A cancellation after a callback has committed must not retroactively report
// that the already committed result was stale. Output jobs stay outside the
// source-digest fields, so preparation cannot invalidate its own source review.
type Provider interface {
	Capture(context.Context, SourceRef) (CapturedSource, error)
	WithCurrent(context.Context, CapturedSource, string, func(context.Context) error) error
}
