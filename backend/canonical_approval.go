package main

import (
	"context"
	"encoding/json"
	"interim-registers/access"
	"interim-registers/decimal"
	"interim-registers/storage"
	"net/http"
	"time"
)

// Canonical approval is a typed, immutable data-quality review event. It is
// separate from exact artifact review and never asserts legal compliance.
// DatasetAcceptanceAuthority resolves a current client/source-owner mandate for
// this exact source/scope. Generic editing rights alone are insufficient. Its
// mandate revisions must participate in CurrentFence; tests alone supply it.
type DatasetAcceptanceAuthority interface {
	AuthorizeDatasetAcceptance(context.Context, access.Principal, ScopeBinding) error
}

type canonicalReview struct {
	Operation      string `json:"operation"`
	Digest         string `json:"dataset_report_digest"`
	Pin            string `json:"admission_pin"`
	SourceDigest   string `json:"source_digest"`
	SourceRevision int64  `json:"source_revision"`
	At             string `json:"at"`
}

const canonicalReviewOperation = "synthetic_canonical_dataset_findings_accepted"

func canonicalReport(v storage.Version, b ScopeBinding) (json.RawMessage, string, error) {
	if hash(v.Snapshot) != b.SourceDigest || v.Revision < b.SourceRevision {
		return nil, "", storage.ErrConflict
	}
	var batch Batch
	if json.Unmarshal(v.Snapshot, &batch) != nil || batch.ID != b.BatchID || batch.ClientID != b.Organization || len(batch.Outputs) != 0 {
		return nil, "", errApplication
	}
	validate(&batch)
	// Bind the entire immutable input snapshot, not only known canonical fields.
	// This catches unknown/new metadata and findings schema changes as well.
	raw, e := json.Marshal(struct {
		Schema        string          `json:"schema"`
		Binding       ScopeBinding    `json:"binding"`
		Source        json.RawMessage `json:"source_snapshot"`
		Canonical     any             `json:"canonical"`
		Findings      any             `json:"findings"`
		Legal         bool            `json:"legal_qualification"`
		RuleVersion   string          `json:"rule_version"`
		NumericPolicy string          `json:"numeric_policy"`
	}{"synthetic-canonical-findings-v1", b, v.Snapshot, batch.Canonical, batch.Findings, false, "dq-dev-1", decimal.Version})
	if e != nil {
		return nil, "", e
	}
	return raw, hash(raw), nil
}
func canonicalAccepted(v storage.Version, b ScopeBinding, digest string) bool {
	for _, d := range v.Documents {
		if d.Kind != "review" || d.ID != "commit" {
			continue
		}
		var envelope struct {
			Actor  string          `json:"actor"`
			Detail canonicalReview `json:"detail"`
		}
		if json.Unmarshal(d.Payload, &envelope) == nil && envelope.Actor != "" && envelope.Detail.Operation == canonicalReviewOperation && envelope.Detail.Digest == digest && envelope.Detail.Pin == b.Pin && envelope.Detail.SourceDigest == b.SourceDigest && envelope.Detail.SourceRevision == b.SourceRevision && envelope.Detail.At != "" {
			return true
		}
	}
	return false
}
func (a *Application) dataset(ctx context.Context, p access.Principal, b ScopeBinding, accept bool, match string, w http.ResponseWriter) error {
	action := access.Read
	if accept {
		action = access.Edit
	}
	return a.current(ctx, p, action, b, "", func(ctx context.Context, _ storage.Scope) error {
		if accept {
			if e := a.DatasetAuthority.AuthorizeDatasetAcceptance(ctx, p, b); e != nil {
				return e
			}
		}
		v, e := a.Repository.Load(ctx, b.BatchID, 0)
		if e != nil {
			return e
		}
		raw, digest, e := canonicalReport(v, b)
		if e != nil {
			return e
		}
		if !accept {
			// The review response excludes raw tables/source bytes and optional
			// fields. They remain digest-bound without becoming a disclosure.
			var report map[string]json.RawMessage
			if json.Unmarshal(raw, &report) != nil {
				return errApplication
			}
			delete(report, "source_snapshot")
			var source Batch
			if json.Unmarshal(v.Snapshot, &source) != nil {
				return errApplication
			}
			validate(&source)
			rows := make([]map[string]string, 0, len(source.Canonical))
			for _, f := range source.Canonical {
				rows = append(rows, map[string]string{"employee_id": f.EmployeeID, "employee_name": f.EmployeeName, "establishment": f.Establishment, "period": f.Period, "gross_wages": exactValue(f, "gross_wages", f.Gross), "attendance_days": exactValue(f, "attendance_days", f.Attendance), "leave_days": exactValue(f, "leave_days", f.Leave), "currency": f.Currency})
			}
			report["canonical"], _ = json.Marshal(rows)
			raw, _ = json.Marshal(report)
			w.Header().Set("ETag", `"`+digest+`"`)
			reply(w, 200, map[string]any{"dataset_report": json.RawMessage(raw), "dataset_report_digest": digest, "accepted": canonicalAccepted(v, b, digest), "statutory_release_allowed": false})
			return nil
		}
		if match != `"`+digest+`"` {
			return storage.ErrConflict
		}
		if canonicalAccepted(v, b, digest) {
			reply(w, 200, map[string]any{"accepted": true, "dataset_report_digest": digest, "statutory_release_allowed": false})
			return nil
		}
		review, _ := json.Marshal(canonicalReview{canonicalReviewOperation, digest, b.Pin, b.SourceDigest, b.SourceRevision, a.Clock().UTC().Format(time.RFC3339Nano)})
		rev, e := a.Repository.Commit(ctx, storage.Change{BatchID: b.BatchID, ExpectedRevision: v.Revision, Snapshot: v.Snapshot, Review: review})
		if e != nil {
			return e
		}
		reply(w, 201, map[string]any{"accepted": true, "revision": rev, "dataset_report_digest": digest, "statutory_release_allowed": false})
		return nil
	})
}
