package main

// Optional, explicitly synthetic test profile. No route accepts facts or a
// browser-authored envelope. Called only under the existing Store mutex.
import (
	"io"
	"net/http"
	"net/url"
	"strings"
)

const formTCompleteHTTPRoot = "/api/form-t-complete-source"
const formTCompleteHTTPSchema = "form-t-complete-source-local-v1"

func formTCompleteCurrentFailure(w http.ResponseWriter, r *http.Request) {
	if r.Context().Err() != nil {
		formTDevFailure(w, 408, "REQUEST_CANCELED", "The check was canceled. An unchanged source review can be retried.")
		return
	}
	if !formTCompleteEnabled() {
		formTDevFailure(w, 503, "COMPLETE_SYNTHETIC_SOURCE_DISABLED", "The optional complete synthetic source example is disabled.")
		return
	}
	formTDevFailure(w, 409, "SOURCE_REVIEW_STALE", "The source selection, review or dependency pins changed. Inspect the current source and explicitly review it again.")
}
func formTCompleteReviewView(record FormTCompleteSourceReview) any {
	return map[string]any{"review_id": record.Content.ID, "review_digest": record.Digest, "batch_id": record.Content.BatchID, "profile_id": record.Content.ProfileID, "synthetic_only": true, "identity_qualified": false}
}
func formTCompleteProposalView(p FormTCompleteProposal) any {
	return map[string]any{"schema": formTCompleteHTTPSchema, "profile_id": p.ProfileID, "profile_label": p.ProfileLabel, "batch_id": p.BatchID, "expected_batch_revision": p.ExpectedBatchRevision, "expected_validation_revision": p.ExpectedValidationRevision, "proposal_token": p.Token, "selected_rows": p.SelectedRows, "scope_label": p.ScopeLabel, "synthetic_only": true, "identity_qualified": false, "selectors": p.Selectors}
}
func formTCompletePublicReadiness(p FormTCompleteReadiness) any {
	// Explicit public count type; the digest is a definition/version label only.
	return struct {
		FormTCompleteReadiness
		DefinitionPin string `json:"definition_pin"`
	}{p, p.DefinitionPin.Digest}
}
func formTCompleteBasicWitness(s *FormTCompleteReviewedSource) any {
	sample, ok := s.BasicWitness()
	if !ok {
		return nil
	}
	return sample
}

func formTCompleteSourceRoute(w http.ResponseWriter, r *http.Request) {
	query, e := url.ParseQuery(r.URL.RawQuery)
	client := query.Get("client_id")
	if e != nil || !scopeRE.MatchString(client) || len(query) != 1 || len(query["client_id"]) != 1 {
		formTDevFailure(w, 400, "INVALID_CLIENT", "Exactly one development client_id is required.")
		return
	}
	if r.Context().Err() != nil {
		formTCompleteCurrentFailure(w, r)
		return
	}
	tail := strings.TrimPrefix(r.URL.Path, formTCompleteHTTPRoot)
	if tail == "/capabilities" && r.Method == "GET" {
		samples := []map[string]any{}
		for _, bundle := range []string{"bundle-a", "bundle-b"} {
			files := []map[string]string{}
			for _, role := range []string{"payroll", "attendance"} {
				files = append(files, map[string]string{"role": role, "label": role + " CSV", "url": formTCompleteHTTPRoot + "/samples/" + bundle + "/" + role + ".csv?client_id=" + client})
			}
			label := "Complete sample A · basic 100.25"
			if bundle == "bundle-b" {
				label = "Complete sample B · basic 200.50, reordered source layout"
			}
			samples = append(samples, map[string]any{"id": bundle, "label": label, "files": files})
		}
		reply(w, 200, map[string]any{"schema": formTCompleteHTTPSchema, "enabled": formTCompleteEnabled(), "synthetic_only": true, "identity_qualified": false, "profile_id": FormTCompleteProfileID, "profile_label": "Optional complete September synthetic example", "period": "2026-09", "body_requirement_count": 44, "scope_requirement_count": 4, "body_slots": 77, "planned_cells": 85, "optional_test_contract_not_user_format_requirement": true, "samples": samples})
		return
	}
	if !formTCompleteEnabled() {
		formTDevFailure(w, 503, "COMPLETE_SYNTHETIC_SOURCE_DISABLED", "The optional complete synthetic source example is disabled.")
		return
	}
	parts := strings.Split(strings.Trim(tail, "/"), "/")
	if len(parts) == 3 && parts[0] == "samples" && r.Method == "GET" {
		layout := ""
		if parts[1] == "bundle-a" {
			layout = "A"
		}
		if parts[1] == "bundle-b" {
			layout = "B"
		}
		kind := strings.TrimSuffix(parts[2], ".csv")
		if layout == "" || parts[2] != kind+".csv" || kind != "payroll" && kind != "attendance" {
			formTDevFailure(w, 404, "NOT_FOUND", "Synthetic sample not found.")
			return
		}
		raw, e := SampleFormTCompleteCSV(layout, kind)
		if e != nil {
			formTDevFailure(w, 500, "SAMPLE_UNAVAILABLE", "The synthetic example could not be prepared.")
			return
		}
		if r.Context().Err() != nil || !formTCompleteEnabled() {
			formTCompleteCurrentFailure(w, r)
			return
		}
		w.Header().Set("Content-Type", "text/csv; charset=utf-8")
		w.Header().Set("Content-Disposition", `attachment; filename="form-t-complete-`+parts[1]+`-`+kind+`.csv"`)
		w.WriteHeader(200)
		_, _ = io.WriteString(w, string(raw))
		return
	}
	if len(parts) == 3 && parts[0] == "batches" && parts[2] == "proposal" && r.Method == "GET" {
		b, in, e := formTCompleteBatch(client, parts[1])
		if e != nil {
			formTDevFailure(w, 422, "COMPLETE_SYNTHETIC_PROFILE_UNSUPPORTED", "Use the two confirmed September synthetic example sources for this optional test profile.")
			return
		}
		p, e := ProposeFormTCompleteSource(*b, *in, int64(b.Revision))
		if e != nil {
			formTDevFailure(w, 422, "COMPLETE_SYNTHETIC_PROFILE_UNSUPPORTED", "The confirmed source does not match this finite synthetic profile or its retained evidence changed. No fixture values were substituted.")
			return
		}
		if r.Context().Err() != nil || !formTCompleteEnabled() {
			formTCompleteCurrentFailure(w, r)
			return
		}
		reply(w, 200, formTCompleteProposalView(p))
		return
	}
	if tail == "/reviews" && r.Method == "POST" {
		var req struct {
			BatchID                    string `json:"batch_id"`
			ExpectedBatchRevision      int    `json:"expected_batch_revision"`
			ExpectedValidationRevision int    `json:"expected_validation_revision"`
			ProfileID                  string `json:"profile_id"`
			ProposalToken              string `json:"proposal_token"`
		}
		if !formTDevJSON(w, r, []string{"batch_id", "expected_batch_revision", "expected_validation_revision", "profile_id", "proposal_token"}, &req) {
			return
		}
		b, in, e := formTCompleteBatch(client, req.BatchID)
		if e != nil || req.ProfileID != FormTCompleteProfileID {
			formTDevFailure(w, 422, "COMPLETE_SYNTHETIC_PROFILE_UNSUPPORTED", "The selected complete synthetic profile is unavailable.")
			return
		}
		p, e := ProposeFormTCompleteSource(*b, *in, int64(b.Revision))
		if e != nil || p.Token != req.ProposalToken || b.Revision != req.ExpectedBatchRevision || b.ValidationVersion != req.ExpectedValidationRevision {
			formTCompleteCurrentFailure(w, r)
			return
		}
		for reviewKey, record := range store.FormTCompleteReviews {
			if record.Content.ClientID != client || record.Content.BatchID != b.ID || record.Content.ProposalToken != p.Token {
				continue
			}
			if reviewKey != record.Content.ID {
				formTCompleteCurrentFailure(w, r)
				return
			}
			if _, e := formTCompleteRestoreLocked(r.Context(), client, record); e != nil {
				formTCompleteCurrentFailure(w, r)
				return
			}
			if r.Context().Err() != nil || !formTCompleteEnabled() {
				formTCompleteCurrentFailure(w, r)
				return
			}
			reply(w, 200, formTCompleteReviewView(record))
			return
		}
		if len(store.FormTCompleteReviews) >= 128 {
			formTDevFailure(w, 409, "LOCAL_REVIEW_CAPACITY", "The bounded local review capacity is full.")
			return
		}
		record, e := CreateFormTCompleteSourceReview(r.Context(), *b, *in, int64(b.Revision), p.Token, id(), now())
		if e != nil {
			formTCompleteCurrentFailure(w, r)
			return
		}
		// Observe cancellation before inserting or persisting the new immutable review.
		if r.Context().Err() != nil || !formTCompleteEnabled() {
			formTCompleteCurrentFailure(w, r)
			return
		}
		if store.FormTCompleteReviews == nil {
			store.FormTCompleteReviews = map[string]FormTCompleteSourceReview{}
		}
		store.FormTCompleteReviews[record.Content.ID] = record
		if e := save(); e != nil {
			formTDevFailure(w, 500, "REVIEW_NOT_SAVED", "The source review could not be saved; this attempt provides no successful new review.")
			return
		}
		// The admission has committed. A later mode change does not undo it or
		// emit a 5xx that would trigger the handler's pre-commit rollback. An
		// interrupted response is recovered using the same immutable receipt.
		if r.Context().Err() != nil {
			formTCompleteCurrentFailure(w, r)
			return
		}
		reply(w, 201, formTCompleteReviewView(record))
		return
	}
	if (tail == "/readiness" || tail == "/witness") && r.Method == "POST" {
		var req struct {
			ReviewID       string `json:"review_id"`
			ExpectedDigest string `json:"expected_review_digest"`
		}
		if !formTDevJSON(w, r, []string{"review_id", "expected_review_digest"}, &req) {
			return
		}
		record, ok := store.FormTCompleteReviews[req.ReviewID]
		if !ok || record.Content.ClientID != client {
			formTDevFailure(w, 404, "REVIEW_NOT_FOUND", "Synthetic source review not found in this development namespace.")
			return
		}
		if record.Content.ID != req.ReviewID || record.Digest != req.ExpectedDigest {
			formTCompleteCurrentFailure(w, r)
			return
		}
		source, e := formTCompleteRestoreLocked(r.Context(), client, record)
		if e != nil {
			formTCompleteCurrentFailure(w, r)
			return
		}
		if tail == "/readiness" {
			public := formTCompletePublicReadiness(source.Readiness())
			if r.Context().Err() != nil || !formTCompleteEnabled() {
				formTCompleteCurrentFailure(w, r)
				return
			}
			reply(w, 200, map[string]any{"review_id": record.Content.ID, "review_digest": record.Digest, "readiness": public})
			return
		}
		witness := formTCompleteBasicWitness(source)
		reason := "NO_CONFIRMED_SOURCE_WITNESS"
		if witness != nil {
			reason = "VERIFIED_SYNTHETIC_LITERAL"
		}
		if r.Context().Err() != nil || !formTCompleteEnabled() {
			formTCompleteCurrentFailure(w, r)
			return
		}
		reply(w, 200, map[string]any{"review_id": record.Content.ID, "review_digest": record.Digest, "witness_sample": witness, "reason": reason})
		return
	}
	formTDevFailure(w, 404, "NOT_FOUND", "Unsupported complete synthetic source operation.")
}
