package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"interim-registers/decimal"
	"interim-registers/internal/formtsourceoutput"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func completeNativeRequest(method, path string, body any) *httptest.ResponseRecorder {
	var raw []byte
	if body != nil {
		raw, _ = json.Marshal(body)
	}
	r := httptest.NewRequest(method, formTCompleteOutputRoot+path+"?client_id=demo", bytes.NewReader(raw))
	if body != nil {
		r.Header.Set("Content-Type", "application/json")
	}
	w := httptest.NewRecorder()
	handler(w, r)
	return w
}
func completeNativeJob(t *testing.T, w *httptest.ResponseRecorder) formtsourceoutput.Job {
	t.Helper()
	var job formtsourceoutput.Job
	if e := json.Unmarshal(w.Body.Bytes(), &job); e != nil {
		t.Fatal("native job response unreadable")
	}
	return job
}
func completeNativeCell(t *testing.T, raw []byte, address, want string) {
	t.Helper()
	d, e := discoverSource("synthetic-output.xlsx", raw, nil)
	if e != nil || len(d.Sheets) != 1 {
		t.Fatal("native XLSX readback unavailable", e)
	}
	cell := d.Sheets[0].RawCells[address]
	got := cell.LexicalValue
	if dot := strings.IndexByte(want, '.'); dot >= 0 {
		if cell.CellType != "n" && cell.CellType != "" {
			t.Fatal("native decimal is not numeric", address)
		}
		units, err := decimal.Parse(got, len(want)-dot-1, decimal.MaxMoney)
		if err != nil {
			t.Fatal("native decimal readback is not exact", address, err)
		}
		got = decimal.Format(units, len(want)-dot-1)
	}
	if strings.Count(want, "-") == 2 && cell.CellType != "d" {
		t.Fatal("native ISO date lost date type", address)
	}
	if got != want {
		t.Fatalf("native synthetic cell %s: got %q want %q", address, got, want)
	}
}

// This opt-in integration executes only the separately pinned source worker. It
// uses actual multipart intake and explicit source/output reviews, no browser or
// mock renderer, and never reads a real-client source.
func TestFormTCompleteOutputActualIntakeNativeJourney(t *testing.T) {
	if os.Getenv("RECORDS_FORM_T_NATIVE_TEST") != "enabled" {
		t.Skip("separate native source integration is opt-in")
	}
	completeProviderSetup(t)
	t.Setenv("RECORDS_FORM_T_SOURCE_OUTPUT", "enabled")
	previous := formTCompleteOutputService
	t.Cleanup(func() { formTCompleteOutputService = previous })
	runner := formtsourceoutput.ProcessRunner{}
	if e := runner.Check(context.Background()); e != nil {
		t.Fatal("pinned source worker unavailable", e)
	}
	formTCompleteOutputService = formtsourceoutput.New(runner, formTCompleteSourceProvider{}, func() bool { return formTCompleteEnabled() && os.Getenv("RECORDS_FORM_T_SOURCE_OUTPUT") == "enabled" }, t.TempDir())
	evidence := os.Getenv("RECORDS_FORM_T_NATIVE_TEST_EVIDENCE_DIR")
	if evidence != "" {
		if e := os.Mkdir(evidence, 0700); e != nil {
			t.Fatal("new evidence directory required", e)
		}
	}
	hashes := map[string]map[string]string{}
	for index, layout := range []string{"A", "B"} {
		batch, intake := completeProviderUpload(t, layout, nil)
		sourceReview := completeHTTPReview(t, batch)
		ref := formtsourceoutput.SourceRef{ClientID: "demo", ReviewID: sourceReview["review_id"], ExpectedReviewDigest: sourceReview["expected_review_digest"]}
		capture := completeProviderCapture(t, ref)
		request := map[string]string{"source_review_id": ref.ReviewID, "expected_review_digest": ref.ExpectedReviewDigest, "request_id": fmt.Sprintf("%08d-1111-4111-8111-111111111111", index+1)}
		w := completeNativeRequest("POST", "/jobs", request)
		if w.Code != 202 {
			t.Fatalf("native creation status %d: %s", w.Code, w.Body.String())
		}
		job := completeNativeJob(t, w)
		id := job.ID
		deadline := time.Now().Add(6 * time.Minute)
		for job.Status == "running" && time.Now().Before(deadline) {
			time.Sleep(400 * time.Millisecond)
			w = completeNativeRequest("GET", "/jobs/"+id, nil)
			if w.Code != 200 {
				t.Fatalf("native polling status %d", w.Code)
			}
			job = completeNativeJob(t, w)
		}
		if job.Status != "ready" || job.Manifest == nil || job.Review == nil || job.Review.State != "pending" {
			t.Fatalf("native did not publish complete pending set: status=%s code=%s", job.Status, job.Error)
		}
		if job.SourceReviewID != ref.ReviewID || job.SourceReviewDigest != ref.ExpectedReviewDigest || job.SourceEnvelopeSHA256 != capture.EnvelopeSHA256() || job.Period != "2026-09" || !job.Synthetic {
			t.Fatal("source capture or period replaced")
		}
		m := job.Manifest
		if m.Schema != "form-t-source-synthetic-artifacts-v1" || m.Profile != FormTCompleteProfileID || m.Period != "2026-09" || m.EmployeeCount != 1 || m.LegalQualified || m.ProductionQualified || m.SignatureGenerated || len(m.Artifacts) != 4 || len(m.Previews) != 4 {
			t.Fatal("manifest scope or qualification")
		}
		if m.SetPins["source_review_id"] != ref.ReviewID || m.SetPins["source_review_digest"] != ref.ExpectedReviewDigest || m.SetPins["typed_fact_envelope_digest"] != capture.EnvelopeSHA256() || m.SetPins["explicit_period"] != "2026-09" {
			t.Fatal("native set not pinned to captured source review")
		}
		w = completeNativeRequest("POST", "/jobs", request)
		if w.Code != 202 || completeNativeJob(t, w).ID != id {
			t.Fatal("job retry duplicated source render")
		}
		if w = completeNativeRequest("GET", "/jobs/"+id+"/files/part-i-xlsx", nil); w.Code != 409 {
			t.Fatal("native download before explicit acceptance")
		}
		previewByID := map[string]formtsourceoutput.Preview{}
		for _, p := range m.Previews {
			previewByID[p.ArtifactID] = p
		}
		files := map[string][]byte{}
		hashes[layout] = map[string]string{}
		for _, artifact := range m.Artifacts {
			p, ok := previewByID[artifact.ID]
			if !ok || p.SourceSHA256 != artifact.SHA256 {
				t.Fatal("preview/source set linkage")
			}
			w = completeNativeRequest("GET", "/jobs/"+id+"/previews/"+artifact.ID, nil)
			if w.Code != 200 || w.Header().Get("Content-Type") != "image/png" || hash(w.Body.Bytes()) != p.SHA256 || !bytes.HasPrefix(w.Body.Bytes(), []byte{137, 80, 78, 71, 13, 10, 26, 10}) {
				t.Fatal("native preview not verified", artifact.ID, w.Code)
			}
			files[artifact.ID+"-preview.png"] = append([]byte(nil), w.Body.Bytes()...)
		}
		accept := map[string]any{"request_id": fmt.Sprintf("%08d-2222-4222-8222-222222222222", index+1), "artifact_set_sha256": m.ArtifactSetSHA256, "review_snapshot_sha256": job.Review.SnapshotSHA256, "acknowledgment_version": job.Review.AcknowledgmentVersion, "reviewed_artifact_ids": []string{"part-i-pdf", "part-i-xlsx", "part-ii-pdf", "part-ii-xlsx"}, "declaration": true}
		if job.Review.AcknowledgmentVersion != "form-t-source-synthetic-four-file-review-v1" || !strings.Contains(job.Review.AcknowledgmentText, "September 2026") {
			t.Fatal("source review acknowledgment")
		}
		w = completeNativeRequest("POST", "/jobs/"+id+"/review-acceptance", accept)
		if w.Code != 200 {
			t.Fatal("explicit native acceptance failed", w.Code)
		}
		job = completeNativeJob(t, w)
		if job.Review == nil || job.Review.State != "accepted" || job.Review.Receipt == nil || job.Review.Receipt.IdentityQualified || job.Review.Receipt.LegalQualified {
			t.Fatal("accepted receipt boundary")
		}
		for _, artifact := range m.Artifacts {
			w = completeNativeRequest("GET", "/jobs/"+id+"/files/"+artifact.ID, nil)
			if w.Code != 200 || w.Header().Get("Content-Type") != artifact.MIME || hash(w.Body.Bytes()) != artifact.SHA256 || w.Header().Get("X-Artifact-SHA256") != artifact.SHA256 || w.Header().Get("X-Review-Receipt-SHA256") != job.Review.Receipt.SHA256 {
				t.Fatal("accepted native export verification", artifact.ID, w.Code)
			}
			files[artifact.ID+"."+artifact.Format] = append([]byte(nil), w.Body.Bytes()...)
			hashes[layout][artifact.ID] = artifact.SHA256
		}
		basic, gross, net, day15 := "125.25", "135.25", "130.25", "P"
		if layout == "B" {
			basic, gross, net, day15 = "225.50", "235.50", "230.50", "WO"
		}
		for addr, want := range map[string]string{"21:4": basic, "21:18": gross, "21:29": "5.00", "21:30": net, "21:32": ""} {
			completeNativeCell(t, files["part-ii-xlsx.xlsx"], addr, want)
		}
		for addr, want := range map[string]string{"19:26": day15, "19:42": "", "19:43": "", "19:44": "30.000", "19:7": "2026-01-01"} {
			completeNativeCell(t, files["part-i-xlsx.xlsx"], addr, want)
		}
		pdfDir := t.TempDir()
		for _, part := range []string{"part-i", "part-ii"} {
			path := filepath.Join(pdfDir, part+".pdf")
			if e := os.WriteFile(path, files[part+"-pdf.pdf"], 0600); e != nil {
				t.Fatal(e)
			}
			ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
			text, e := exec.CommandContext(ctx, "/usr/bin/pdftotext", "-layout", path, "-").Output()
			cancel()
			if e != nil {
				t.Fatal("native PDF text readback", e)
			}
			if part == "part-ii" {
				for _, value := range []string{basic, gross, net} {
					if !strings.Contains(string(text), value) {
						t.Fatal("native wage PDF missing source-sensitive exact amount", value)
					}
				}
			} else {
				foundWO := false
				for _, word := range strings.Fields(string(text)) {
					foundWO = foundWO || word == "WO"
				}
				if foundWO != (layout == "B") {
					t.Fatal("native attendance PDF day15 did not propagate")
				}
			}
			files[part+"-readback.txt"] = text
		}
		if evidence != "" {
			dir := filepath.Join(evidence, "bundle-"+strings.ToLower(layout))
			if e := os.Mkdir(dir, 0700); e != nil {
				t.Fatal(e)
			}
			for _, source := range intake.Sources {
				files[source.FileName] = source.Raw
			}
			files["source_envelope.json"] = capture.EnvelopeBytes()
			summary, _ := json.MarshalIndent(job, "", "  ")
			files["accepted-job.json"] = summary
			for name, raw := range files {
				if e := os.WriteFile(filepath.Join(dir, name), raw, 0600); e != nil {
					t.Fatal(e)
				}
			}
		}
		// The accepted set cannot be re-exported once either retained original changes.
		intake.Sources[1].Raw = append(intake.Sources[1].Raw, '\n')
		if w = completeNativeRequest("GET", "/jobs/"+id+"/files/part-i-xlsx", nil); w.Code != 409 {
			t.Fatal("changed original source still exported accepted native file", w.Code)
		}
	}
	for id, a := range hashes["A"] {
		if hashes["B"][id] == "" || hashes["B"][id] == a {
			t.Fatal("different source bundle did not change relevant native output", id)
		}
	}
}
