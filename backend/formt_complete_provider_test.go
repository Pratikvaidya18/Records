package main

import (
	"bytes"
	"context"
	"encoding/csv"
	"encoding/json"
	"errors"
	"interim-registers/internal/formtsourceoutput"
	"mime/multipart"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// These tests use the actual multipart discovery and explicit source-selection
// confirmation path. No preassembled Batch or known-fixture fact fallback is used.
func completeProviderUpload(t *testing.T, layout string, edit func(kind string, rows [][]string) [][]string) (*Batch, *Intake) {
	t.Helper()
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	if e := mw.WriteField("client_id", "demo"); e != nil {
		t.Fatal(e)
	}
	if e := mw.WriteField("period", "2026-09"); e != nil {
		t.Fatal(e)
	}
	for _, kind := range []string{"payroll", "attendance"} {
		raw, e := SampleFormTCompleteCSV(layout, kind)
		if e != nil {
			t.Fatal(e)
		}
		if edit != nil {
			rr := csv.NewReader(bytes.NewReader(raw))
			rr.FieldsPerRecord = -1
			rows, e := rr.ReadAll()
			if e != nil {
				t.Fatal(e)
			}
			var b bytes.Buffer
			ww := csv.NewWriter(&b)
			if e = ww.WriteAll(edit(kind, rows)); e != nil {
				t.Fatal(e)
			}
			raw = b.Bytes()
		}
		f, e := mw.CreateFormFile("files[]", "synthetic-"+kind+".csv")
		if e != nil {
			t.Fatal(e)
		}
		if _, e = f.Write(raw); e != nil {
			t.Fatal(e)
		}
	}
	if e := mw.Close(); e != nil {
		t.Fatal(e)
	}
	r := httptest.NewRequest("POST", "/api/intakes/discover", &body)
	r.Header.Set("Content-Type", mw.FormDataContentType())
	w := httptest.NewRecorder()
	handler(w, r)
	if w.Code != 201 {
		t.Fatalf("two-source discovery status %d", w.Code)
	}
	var view struct {
		ID string `json:"id"`
	}
	if json.Unmarshal(w.Body.Bytes(), &view) != nil {
		t.Fatal("discovery JSON")
	}
	in := store.Intakes[view.ID]
	if in == nil || len(in.Sources) != 2 {
		t.Fatal("source evidence absent")
	}
	req := IntakeConfirmation{Version: in.Version, Confirmed: true}
	header := 1
	if strings.EqualFold(layout, "B") {
		header = 3
	}
	for _, s := range in.Sources {
		d := s.Discovery
		hashes := map[string]string{}
		for _, sh := range d.Sheets {
			hashes[sh.ID] = sh.GridHash
		}
		sh := d.Sheets[0]
		sel := SelectionRequest{FileHash: d.FileHash, GridHash: d.GridHash, SheetHashes: hashes, Confirmed: true, Tables: []HeaderSelection{{SheetID: sh.ID, HeaderRow: header, FirstDataRow: header + 1, LastDataRow: len(sh.Rows), FirstColumn: 1, LastColumn: len(sh.Rows[header-1])}}}
		if header == 3 {
			sel.ExcludedRows = []ExcludedSourceRow{{SheetID: sh.ID, Row: 1, Reason: "Reviewed synthetic title outside selected data"}}
		}
		req.Sources = append(req.Sources, IntakeSourceConfirmation{SourceID: s.ID, Selection: sel})
	}
	w = postConfirmation(in, "demo", req)
	if w.Code != 201 {
		t.Fatalf("two-source selection status %d", w.Code)
	}
	return store.Batches[in.BatchID], in
}
func completeProviderSetup(t *testing.T) {
	t.Helper()
	setupIntake(t)
	t.Setenv("RECORDS_DEVELOPMENT_MODE", "synthetic-only")
	t.Setenv("RECORDS_FORM_T_COMPLETE_SOURCE", "enabled")
}
func completeProviderReview(t *testing.T, b *Batch, in *Intake, id string) formtsourceoutput.SourceRef {
	t.Helper()
	p, e := ProposeFormTCompleteSource(*b, *in, int64(b.Revision))
	if e != nil {
		t.Fatal("source proposal rejected", e)
	}
	rec, e := CreateFormTCompleteSourceReview(context.Background(), *b, *in, int64(b.Revision), p.Token, id, "2026-10-18T10:00:00Z")
	if e != nil {
		t.Fatal("source review rejected", e)
	}
	if store.FormTCompleteReviews == nil {
		store.FormTCompleteReviews = map[string]FormTCompleteSourceReview{}
	}
	store.FormTCompleteReviews[id] = rec
	return formtsourceoutput.SourceRef{ClientID: "demo", ReviewID: id, ExpectedReviewDigest: rec.Digest}
}
func completeProviderCapture(t *testing.T, ref formtsourceoutput.SourceRef) formtsourceoutput.CapturedSource {
	t.Helper()
	snap, e := (formTCompleteSourceProvider{}).Capture(context.Background(), ref)
	if e != nil {
		t.Fatal("source capture rejected", e)
	}
	return snap
}
func TestFormTCompleteProviderActualUploadsDistinctCurrentAndRestart(t *testing.T) {
	completeProviderSetup(t)
	provider := formTCompleteSourceProvider{}
	a, ia := completeProviderUpload(t, "A", nil)
	ra := completeProviderReview(t, a, ia, "provider-a")
	sa := completeProviderCapture(t, ra)
	b, ib := completeProviderUpload(t, "B", nil)
	rb := completeProviderReview(t, b, ib, "provider-b")
	sb := completeProviderCapture(t, rb)
	if sa.EnvelopeSHA256() == sb.EnvelopeSHA256() || bytes.Equal(sa.EnvelopeBytes(), sb.EnvelopeBytes()) || sa.CurrentnessReference() == sb.CurrentnessReference() {
		t.Fatal("source-sensitive captures collapsed")
	}
	for _, s := range []formtsourceoutput.CapturedSource{sa, sb} {
		got := s.EnvelopeBytes()
		if hash(got) != s.EnvelopeSHA256() {
			t.Fatal("exact envelope hash lost")
		}
		got[0] = 'x'
		if !json.Valid(s.EnvelopeBytes()) {
			t.Fatal("capture bytes mutable")
		}
		for _, purpose := range []string{formtsourceoutput.PurposeCompilePreflight, formtsourceoutput.PurposeCompileCommit, formtsourceoutput.PurposePreview, formtsourceoutput.PurposeAcceptance, formtsourceoutput.PurposeExport} {
			calls := 0
			e := provider.WithCurrent(context.Background(), s, purpose, func(context.Context) error { calls++; return nil })
			if e != nil || calls != 1 {
				t.Fatal("current operation blocked", e)
			}
		}
	}
	if e := save(); e != nil {
		t.Fatal(e)
	}
	raw, e := os.ReadFile(filepath.Join(dataDir, "store.json"))
	if e != nil {
		t.Fatal(e)
	}
	var restored Store
	if e = json.Unmarshal(raw, &restored); e != nil {
		t.Fatal(e)
	}
	store = restored
	if now := completeProviderCapture(t, ra); now.EnvelopeSHA256() != sa.EnvelopeSHA256() || now.CurrentnessReference() != sa.CurrentnessReference() {
		t.Fatal("restart drift")
	}
}
func TestFormTCompleteProviderJointSourceCurrentness(t *testing.T) {
	cases := []struct {
		name   string
		mutate func(*Batch, *Intake, formtsourceoutput.SourceRef)
	}{
		{"original_payroll_bytes", func(_ *Batch, in *Intake, _ formtsourceoutput.SourceRef) {
			in.Sources[0].Raw = append(in.Sources[0].Raw, '\n')
		}},
		{"original_attendance_bytes", func(_ *Batch, in *Intake, _ formtsourceoutput.SourceRef) {
			in.Sources[1].Raw = append(in.Sources[1].Raw, '\n')
		}},
		{"source_id", func(_ *Batch, in *Intake, _ formtsourceoutput.SourceRef) { in.Sources[1].ID = "different-source" }},
		{"table_source_id", func(b *Batch, _ *Intake, _ formtsourceoutput.SourceRef) { b.Tables[1].SourceID = b.Tables[0].SourceID }},
		{"selection", func(_ *Batch, in *Intake, _ formtsourceoutput.SourceRef) {
			in.ConfirmedRequest.Sources[1].Selection.Tables[0].LastDataRow--
		}},
		{"intake_id", func(b *Batch, _ *Intake, _ formtsourceoutput.SourceRef) { b.Tables[1].IntakeID = "different-intake" }},
		{"batch_id", func(_ *Batch, in *Intake, _ formtsourceoutput.SourceRef) { in.BatchID = "different-batch" }},
		{"batch_revision", func(b *Batch, _ *Intake, _ formtsourceoutput.SourceRef) { b.Revision++ }},
		{"validation_revision", func(b *Batch, _ *Intake, _ formtsourceoutput.SourceRef) { b.ValidationVersion++ }},
		{"period", func(b *Batch, _ *Intake, _ formtsourceoutput.SourceRef) { b.Period = "2026-08" }},
		{"receipt_bytes", func(_ *Batch, _ *Intake, r formtsourceoutput.SourceRef) {
			v := store.FormTCompleteReviews[r.ReviewID]
			v.Receipt.CanonicalBytes = append(v.Receipt.CanonicalBytes, ' ')
			store.FormTCompleteReviews[r.ReviewID] = v
		}},
		{"selector", func(_ *Batch, _ *Intake, r formtsourceoutput.SourceRef) {
			v := store.FormTCompleteReviews[r.ReviewID]
			v.Content.Selectors[0].Column++
			store.FormTCompleteReviews[r.ReviewID] = v
		}},
		{"crosswalk", func(_ *Batch, _ *Intake, r formtsourceoutput.SourceRef) {
			v := store.FormTCompleteReviews[r.ReviewID]
			v.Content.Crosswalk.Content.Population[0].EstablishmentID = "untrusted"
			store.FormTCompleteReviews[r.ReviewID] = v
		}},
	}
	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			completeProviderSetup(t)
			b, in := completeProviderUpload(t, "A", nil)
			ref := completeProviderReview(t, b, in, "provider-current")
			snap := completeProviderCapture(t, ref)
			tt.mutate(b, in, ref)
			calls := 0
			e := (formTCompleteSourceProvider{}).WithCurrent(context.Background(), snap, formtsourceoutput.PurposeCompileCommit, func(context.Context) error { calls++; return nil })
			if !errors.Is(e, formtsourceoutput.ErrStaleSource) || calls != 0 {
				t.Fatal("stale source admitted", e)
			}
		})
	}
}
func TestFormTCompleteProviderIncompleteUnknownAndCancellation(t *testing.T) {
	completeProviderSetup(t)
	b, in := completeProviderUpload(t, "A", func(kind string, rows [][]string) [][]string {
		if kind == "payroll" {
			for n, h := range rows[0] {
				if h == "DearnessAllowance" {
					rows[1][n] = ""
				}
			}
		}
		return rows
	})
	ref := completeProviderReview(t, b, in, "provider-incomplete")
	if _, e := (formTCompleteSourceProvider{}).Capture(context.Background(), ref); !errors.Is(e, formtsourceoutput.ErrIncompleteSource) {
		t.Fatal("missing evidence admitted", e)
	}
	b, in = completeProviderUpload(t, "B", nil)
	ref = completeProviderReview(t, b, in, "provider-complete")
	snap := completeProviderCapture(t, ref)
	p := formTCompleteSourceProvider{}
	other := ref
	other.ClientID = "other"
	if _, e := p.Capture(context.Background(), other); !errors.Is(e, formtsourceoutput.ErrStaleSource) {
		t.Fatal("partition mismatch admitted", e)
	}
	other = ref
	other.ExpectedReviewDigest = strings.Repeat("0", 64)
	if _, e := p.Capture(context.Background(), other); !errors.Is(e, formtsourceoutput.ErrStaleSource) {
		t.Fatal("review mismatch admitted", e)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, e := p.Capture(ctx, ref); !errors.Is(e, context.Canceled) {
		t.Fatal("cancellation misreported", e)
	}
	calls := 0
	if e := p.WithCurrent(ctx, snap, formtsourceoutput.PurposeCompileCommit, func(context.Context) error { calls++; return nil }); !errors.Is(e, context.Canceled) || calls != 0 {
		t.Fatal("canceled commit invoked", e)
	}
	ctx, cancel = context.WithCancel(context.Background())
	if e := p.WithCurrent(ctx, snap, formtsourceoutput.PurposeCompileCommit, func(context.Context) error { cancel(); return nil }); e != nil {
		t.Fatal("committed operation retroactively stale", e)
	}
	if now := completeProviderCapture(t, ref); now.CurrentnessReference() != snap.CurrentnessReference() {
		t.Fatal("cancellation invalidated source")
	}
	t.Setenv("RECORDS_FORM_T_COMPLETE_SOURCE", "")
	if _, e := p.Capture(context.Background(), ref); !errors.Is(e, formtsourceoutput.ErrDisabled) {
		t.Fatal("disabled provider admitted", e)
	}
}

// Explicit test-only evidence export uses generated synthetic uploads and the
// same HTTP intake/provider path. It is never enabled by a runtime route.
func TestFormTCompleteProviderEmitSyntheticEvidence(t *testing.T) {
	destination := os.Getenv("RECORDS_COMPLETE_TEST_EVIDENCE_DIR")
	if destination == "" {
		t.Skip("no synthetic evidence destination requested")
	}
	completeProviderSetup(t)
	if e := os.MkdirAll(destination, 0700); e != nil {
		t.Fatal(e)
	}
	for _, layout := range []string{"A", "B"} {
		b, in := completeProviderUpload(t, layout, nil)
		ref := completeProviderReview(t, b, in, "actual-intake-"+layout)
		snapshot := completeProviderCapture(t, ref)
		dir := filepath.Join(destination, "bundle-"+strings.ToLower(layout))
		if e := os.MkdirAll(dir, 0700); e != nil {
			t.Fatal(e)
		}
		files := map[string][]byte{"source_envelope.json": snapshot.EnvelopeBytes(), "source_envelope.sha256": []byte(snapshot.EnvelopeSHA256() + "\n")}
		for _, source := range in.Sources {
			files[source.FileName] = source.Raw
		}
		review, _ := json.MarshalIndent(store.FormTCompleteReviews[ref.ReviewID], "", "  ")
		files["review.json"] = review
		for name, raw := range files {
			if e := os.WriteFile(filepath.Join(dir, name), raw, 0600); e != nil {
				t.Fatal(e)
			}
		}
	}
}

type completeProviderModeContext struct {
	context.Context
	checks  int
	at      int
	disable func()
}

func (c *completeProviderModeContext) Err() error {
	c.checks++
	if c.at > 0 && c.checks == c.at {
		c.disable()
	}
	return c.Context.Err()
}
func TestFormTCompleteProviderModeCheckedAtCommitBoundary(t *testing.T) {
	completeProviderSetup(t)
	b, in := completeProviderUpload(t, "A", nil)
	ref := completeProviderReview(t, b, in, "provider-mode")
	p := formTCompleteSourceProvider{}
	measure := &completeProviderModeContext{Context: context.Background()}
	if _, e := p.Capture(measure, ref); e != nil {
		t.Fatal(e)
	}
	late := &completeProviderModeContext{Context: context.Background(), at: measure.checks, disable: func() { t.Setenv("RECORDS_FORM_T_COMPLETE_SOURCE", "") }}
	if _, e := p.Capture(late, ref); !errors.Is(e, formtsourceoutput.ErrDisabled) {
		t.Fatal("capture ignored final mode revocation", e)
	}
	t.Setenv("RECORDS_FORM_T_COMPLETE_SOURCE", "enabled")
	snap := completeProviderCapture(t, ref)
	measure = &completeProviderModeContext{Context: context.Background()}
	if e := p.WithCurrent(measure, snap, formtsourceoutput.PurposeCompileCommit, func(context.Context) error { return nil }); e != nil {
		t.Fatal(e)
	}
	calls := 0
	late = &completeProviderModeContext{Context: context.Background(), at: measure.checks, disable: func() { t.Setenv("RECORDS_FORM_T_COMPLETE_SOURCE", "") }}
	if e := p.WithCurrent(late, snap, formtsourceoutput.PurposeCompileCommit, func(context.Context) error { calls++; return nil }); !errors.Is(e, formtsourceoutput.ErrDisabled) || calls != 0 {
		t.Fatal("commit ignored final mode revocation", e)
	}
}
