package main

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestCanonicalApprovalRequiredThenExactOutputReview(t *testing.T) {
	f := newAppFixture(t)
	f.versions[0].Documents = nil
	if w := f.request("POST", "/api/batches/synthetic-b/prepare", "maker", "", ""); w.Code != 409 || f.renderCalls != 0 {
		t.Fatalf("unaccepted source generated: %d", w.Code)
	}
	w := f.request("GET", "/api/batches/synthetic-b/dataset", "maker", "", "")
	if w.Code != 200 || w.Header().Get("ETag") == "" || strings.Contains(w.Body.String(), "source_snapshot") || strings.Contains(w.Body.String(), `"tables"`) {
		t.Fatalf("report %d %s", w.Code, w.Body)
	}
	match := w.Header().Get("ETag")
	if w = f.request("POST", "/api/batches/synthetic-b/accept-dataset", "maker", "", match); w.Code != 201 {
		t.Fatalf("accept %d %s", w.Code, w.Body)
	}
	if w = f.request("POST", "/api/batches/synthetic-b/accept-dataset", "maker", "", match); w.Code != 200 || len(f.versions) != 2 {
		t.Fatal("retry duplicated acceptance")
	}
	if w = f.request("POST", "/api/batches/synthetic-b/prepare", "maker", "", ""); w.Code != 201 {
		t.Fatalf("prepare %d %s", w.Code, w.Body)
	}
	var b Batch
	json.Unmarshal(f.versions[2].Snapshot, &b)
	if len(b.Outputs) != 1 || len(b.Outputs[0].Reviews) != 0 || b.Outputs[0].ReviewStatus != "not_reviewed" {
		t.Fatal("data acceptance became output approval")
	}
	if w = f.request("POST", "/api/batches/synthetic-b/review", "reviewer", "", `"`+artifactSetDigest(b.Outputs[0])+`"`); w.Code != 201 {
		t.Fatalf("artifact review %d %s", w.Code, w.Body)
	}
}
func TestCanonicalApprovalRejectsStaleUnknownAndForgedEvidence(t *testing.T) {
	for _, change := range []string{"policy", "unknown-metadata", "unknown-finding", "source", "actor-label", "artifact-purpose", "missing-actor"} {
		t.Run(change, func(t *testing.T) {
			f := newAppFixture(t)
			switch change {
			case "policy":
				f.binding.Pin = "new-policy-version"
			case "unknown-metadata", "unknown-finding":
				var doc map[string]json.RawMessage
				json.Unmarshal(f.versions[0].Snapshot, &doc)
				if change == "unknown-metadata" {
					doc["future_metadata"] = json.RawMessage(`{"version":2}`)
				} else {
					doc["future_findings"] = json.RawMessage(`[{"code":"NEW_UNRESOLVED_CHECK"}]`)
				}
				f.versions[0].Snapshot, _ = json.Marshal(doc)
				f.binding.SourceDigest = hash(f.versions[0].Snapshot)
			case "source":
				f.binding.SourceRevision++
			case "actor-label":
				f.versions[0].Documents[0].Payload = json.RawMessage(`{"actor":"browser-label","detail":{"operation":"synthetic_canonical_dataset_findings_accepted","dataset_report_digest":"forged"}}`)
			case "artifact-purpose":
				f.versions[0].Documents[0].Payload = json.RawMessage(strings.ReplaceAll(string(f.versions[0].Documents[0].Payload), canonicalReviewOperation, "synthetic_exact_artifacts_accepted"))
			case "missing-actor":
				f.versions[0].Documents[0].Payload = json.RawMessage(strings.ReplaceAll(string(f.versions[0].Documents[0].Payload), `"actor":"maker"`, `"actor":""`))
			}
			if w := f.request("POST", "/api/batches/synthetic-b/prepare", "maker", "", ""); w.Code != 409 || f.renderCalls != 0 {
				t.Fatalf("stale acceptance %d calls %d", w.Code, f.renderCalls)
			}
		})
	}
}
func TestCanonicalAcceptanceRequiresCurrentAuthorityAndExactDigest(t *testing.T) {
	for _, user := range []string{"", "billing", "subset", "foreign", "reviewer"} {
		f := newAppFixture(t)
		f.versions[0].Documents = nil
		report := f.request("GET", "/api/batches/synthetic-b/dataset", "maker", "", "")
		w := f.request("POST", "/api/batches/synthetic-b/accept-dataset", user, "", report.Header().Get("ETag"))
		if w.Code < 400 || len(f.versions) != 1 {
			t.Fatalf("unauthorized %q acceptance %d", user, w.Code)
		}
	}
	f := newAppFixture(t)
	f.versions[0].Documents = nil
	for _, body := range []string{`{"actor":"maker"}`, `{"accepted":true}`} {
		if w := f.request("POST", "/api/batches/synthetic-b/accept-dataset", "maker", body, ""); w.Code != 400 {
			t.Fatal("browser approval accepted")
		}
	}
	if w := f.request("POST", "/api/batches/synthetic-b/accept-dataset", "maker", "", `"stale"`); w.Code != 409 {
		t.Fatal("wrong digest")
	}
	f.failCommit = true
	report := f.request("GET", "/api/batches/synthetic-b/dataset", "maker", "", "")
	if w := f.request("POST", "/api/batches/synthetic-b/accept-dataset", "maker", "", report.Header().Get("ETag")); w.Code < 400 || len(f.versions) != 1 {
		t.Fatal("failed acceptance persisted")
	}
}

func TestCanonicalAcceptanceRequiresSourceOwnerBeyondEdit(t *testing.T) {
	f := newAppFixture(t)
	f.versions[0].Documents = nil
	report := f.request("GET", "/api/batches/synthetic-b/dataset", "maker", "", "")
	f.denyDatasetAuthority = true
	if w := f.request("POST", "/api/batches/synthetic-b/accept-dataset", "maker", "", report.Header().Get("ETag")); w.Code != 403 || len(f.versions) != 1 {
		t.Fatal("edit role replaced source-owner mandate")
	}
}
