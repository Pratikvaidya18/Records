package main

// The only source-output provider configured by this optional development path.
// It reconstructs server-owned reviewed sources under the existing Store lock.
// No snapshot constructor, browser request, client_id or digest is authority.
import (
	"context"
	"errors"
	"interim-registers/internal/formtsourceoutput"
	"os"
)

type formTCompleteSourceProvider struct{}

var _ formtsourceoutput.Provider = formTCompleteSourceProvider{}

func formTCompleteEnabled() bool {
	return os.Getenv("RECORDS_DEVELOPMENT_MODE") == "synthetic-only" && os.Getenv("RECORDS_FORM_T_COMPLETE_SOURCE") == "enabled"
}
func formTCompleteBatch(client, batchID string) (*Batch, *Intake, error) {
	b := store.Batches[batchID]
	if b == nil || b.ClientID != client || len(b.Tables) != 2 {
		return nil, nil, ErrFormTCompleteSource
	}
	intakeID := b.Tables[0].IntakeID
	if intakeID == "" || b.Tables[1].IntakeID != intakeID {
		return nil, nil, ErrFormTCompleteSource
	}
	in := store.Intakes[intakeID]
	if in == nil || in.ClientID != client || in.BatchID != b.ID || len(in.Sources) != 2 {
		return nil, nil, ErrFormTCompleteSource
	}
	return b, in, nil
}
func formTCompleteRestoreLocked(ctx context.Context, client string, record FormTCompleteSourceReview) (*FormTCompleteReviewedSource, error) {
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	if record.Content.ClientID != client {
		return nil, ErrFormTCompleteSource
	}
	b, in, e := formTCompleteBatch(client, record.Content.BatchID)
	if e != nil || in.ID != record.Content.IntakeID {
		return nil, ErrFormTCompleteSource
	}
	result, e := RestoreFormTCompleteSourceReview(ctx, *b, *in, int64(b.Revision), record)
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	return result, e
}
func formTCompleteCaptureLocked(ctx context.Context, ref formtsourceoutput.SourceRef) (formtsourceoutput.CapturedSource, error) {
	empty := formtsourceoutput.CapturedSource{}
	if ctx.Err() != nil {
		return empty, ctx.Err()
	}
	if !formTCompleteEnabled() {
		return empty, formtsourceoutput.ErrDisabled
	}
	if !scopeRE.MatchString(ref.ClientID) {
		return empty, formtsourceoutput.ErrUnsupportedSource
	}
	record, ok := store.FormTCompleteReviews[ref.ReviewID]
	if !ok || record.Content.ID != ref.ReviewID || record.Content.ClientID != ref.ClientID || record.Digest != ref.ExpectedReviewDigest {
		return empty, formtsourceoutput.ErrStaleSource
	}
	source, e := formTCompleteRestoreLocked(ctx, ref.ClientID, record)
	if ctx.Err() != nil {
		return empty, ctx.Err()
	}
	if e != nil {
		return empty, formtsourceoutput.ErrStaleSource
	}
	raw, e := source.EnvelopeBytes()
	if ctx.Err() != nil {
		return empty, ctx.Err()
	}
	if errors.Is(e, ErrFormTCompleteIncomplete) {
		return empty, formtsourceoutput.ErrIncompleteSource
	}
	if e != nil {
		return empty, formtsourceoutput.ErrUnavailable
	}
	if !formTCompleteEnabled() {
		return empty, formtsourceoutput.ErrDisabled
	}
	currentness := digest(struct{ Schema, Client, Review, ReviewDigest, EnvelopeSHA256 string }{"complete-synthetic-source-currentness-v1", ref.ClientID, ref.ReviewID, record.Digest, hash(raw)})
	return formtsourceoutput.NewCapturedSource(ref, raw, currentness)
}
func (formTCompleteSourceProvider) Capture(ctx context.Context, ref formtsourceoutput.SourceRef) (formtsourceoutput.CapturedSource, error) {
	if ctx.Err() != nil {
		return formtsourceoutput.CapturedSource{}, ctx.Err()
	}
	mu.Lock()
	defer mu.Unlock()
	return formTCompleteCaptureLocked(ctx, ref)
}
func (formTCompleteSourceProvider) WithCurrent(ctx context.Context, snapshot formtsourceoutput.CapturedSource, purpose string, fn func(context.Context) error) error {
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if !formtsourceoutput.ValidPurpose(purpose) || fn == nil {
		return formtsourceoutput.ErrUnsupportedSource
	}
	mu.Lock()
	defer mu.Unlock()
	current, e := formTCompleteCaptureLocked(ctx, snapshot.SourceRef())
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if e != nil {
		return e
	}
	if current.SourceRef() != snapshot.SourceRef() || current.EnvelopeSHA256() != snapshot.EnvelopeSHA256() || current.CurrentnessReference() != snapshot.CurrentnessReference() {
		return formtsourceoutput.ErrStaleSource
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if !formTCompleteEnabled() {
		return formtsourceoutput.ErrDisabled
	}
	// Only a short admission/commit/response operation belongs here. The renderer
	// runs outside this lock. Cancellation after a committed callback does not
	// retroactively assert that unchanged source evidence became stale.
	return fn(ctx)
}
