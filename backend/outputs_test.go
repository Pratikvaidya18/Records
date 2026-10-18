package main

import (
	"encoding/json"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func outputFixture(t *testing.T) *Batch {
	t.Helper()
	dataDir = t.TempDir()
	b := &Batch{ID: "batch1", ClientID: "demo", Revision: 2, Period: "2026-09"}
	raw, _ := json.Marshal(map[string]any{"batch_id": b.ID, "client_id": b.ClientID, "source_revision": 2, "template_id": "data-quality-summary-v1"})
	a := ArtifactBytes{[]byte("xlsx fixture bytes"), []byte("pdf fixture bytes")}
	b.Outputs = []Output{{Version: 1, SourceRevision: 2, TemplateID: "data-quality-summary-v1", Manifest: raw, ManifestHash: hash(raw), XLSXHash: hash(a.XLSX), PDFHash: hash(a.PDF), ReviewStatus: "not_reviewed"}}
	store = Store{Batches: map[string]*Batch{b.ID: b}, Profiles: map[string]Profile{}, Artifacts: map[string]ArtifactBytes{"batch1:1": a}}
	return b
}
func TestOutputImmutableRestartAndIsolation(t *testing.T) {
	oldStore, oldDir := store, dataDir
	defer func() { store = oldStore; dataDir = oldDir }()
	b := outputFixture(t)
	if e := save(); e != nil {
		t.Fatal(e)
	}
	raw, e := os.ReadFile(filepath.Join(dataDir, "store.json"))
	if e != nil {
		t.Fatal(e)
	}
	store = Store{}
	if e = json.Unmarshal(raw, &store); e != nil {
		t.Fatal(e)
	}
	b = store.Batches[b.ID]
	for _, path := range []string{"preview.pdf", "download.pdf", "download.xlsx", "manifest"} {
		w := httptest.NewRecorder()
		handler(w, httptest.NewRequest("GET", "/api/batches/batch1/outputs/1/"+path+"?client_id=demo", nil))
		if w.Code != 200 {
			t.Fatalf("%s restart: %d %s", path, w.Code, w.Body)
		}
	}
	w := httptest.NewRecorder()
	handler(w, httptest.NewRequest("GET", "/api/batches/batch1/outputs/1/download.pdf?client_id=other", nil))
	if w.Code != 404 {
		t.Fatal("scope bypass", w.Code)
	}
	b.Revision++
	w = httptest.NewRecorder()
	handler(w, httptest.NewRequest("POST", "/api/batches/batch1/outputs/1/review?client_id=demo", strings.NewReader(`{"decision":"reviewed","actor":"dev"}`)))
	if w.Code != 409 {
		t.Fatal("old version review", w.Code)
	}
	w = httptest.NewRecorder()
	handler(w, httptest.NewRequest("GET", "/api/batches/batch1/outputs/1/download.pdf?client_id=demo", nil))
	if w.Code != 200 {
		t.Fatal("history lost")
	}
}
func TestOutputIntegrityCorruption(t *testing.T) {
	oldStore, oldDir := store, dataDir
	defer func() { store = oldStore; dataDir = oldDir }()
	b := outputFixture(t)
	b.Outputs[0].Manifest = json.RawMessage(`{"batch_id":"foreign"}`)
	w := httptest.NewRecorder()
	handler(w, httptest.NewRequest("GET", "/api/batches/batch1/outputs/1/download.pdf?client_id=demo", nil))
	if w.Code != 409 {
		t.Fatal("corrupted manifest accepted", w.Code)
	}
	b = outputFixture(t)
	a := store.Artifacts["batch1:1"]
	a.PDF = []byte("modified")
	store.Artifacts["batch1:1"] = a
	if outputIntegrity(b, &b.Outputs[0]) {
		t.Fatal("corrupt bytes accepted")
	}
}
func TestFormValuesConflictAndMissingPreserved(t *testing.T) {
	b := fixture("100", "monthly")
	b.Tables[0].Headers = append(b.Tables[0].Headers, "designation", "net_paid")
	b.Tables[0].Mappings["designation"] = "designation"
	b.Tables[0].Mappings["net_paid"] = "net_paid"
	b.Tables[0].Rows[0].Values["designation"] = "Fitter"
	b.Tables[0].Rows[0].Values["net_paid"] = "0"
	validate(b)
	if b.Canonical[0].FormValues["net_paid"] != "0.00" || b.Tables[0].Rows[0].Values["net_paid"] != "0" || b.Canonical[0].FormValues["basic_wages"] != "" {
		t.Fatal("zero or missing form value changed")
	}
}

func TestReviewPersistenceFailureRollsBack(t *testing.T) {
	oldStore, oldDir := store, dataDir
	defer func() { store = oldStore; dataDir = oldDir }()
	outputFixture(t)
	bad := filepath.Join(t.TempDir(), "not-a-directory")
	if e := os.WriteFile(bad, []byte("x"), 0600); e != nil {
		t.Fatal(e)
	}
	dataDir = bad
	w := httptest.NewRecorder()
	handler(w, httptest.NewRequest("POST", "/api/batches/batch1/outputs/1/review?client_id=demo", strings.NewReader(`{"decision":"reviewed","actor":"Synthetic reviewer"}`)))
	if w.Code != 500 {
		t.Fatalf("expected failed persistence: %d %s", w.Code, w.Body)
	}
	o := store.Batches["batch1"].Outputs[0]
	if o.ReviewStatus != "not_reviewed" || len(o.Reviews) != 0 {
		t.Fatal("failed review leaked in-memory event")
	}
}

func TestSupersededTemplateRequiresExplicitSelection(t *testing.T) {
	oldStore, oldDir := store, dataDir
	defer func() { store = oldStore; dataDir = oldDir }()
	b := outputFixture(t)
	before, _ := json.Marshal(b)
	for _, template := range []string{"data-quality-summary-v1", "clra-form-xvii-draft-v1"} {
		w := httptest.NewRecorder()
		handler(w, httptest.NewRequest("POST", "/api/batches/batch1/outputs?client_id=demo", strings.NewReader(`{"template_id":"`+template+`","acknowledge_warnings":true}`)))
		if w.Code != 409 || !strings.Contains(w.Body.String(), "TEMPLATE_VERSION_SUPERSEDED") || !strings.Contains(w.Body.String(), "current_template_id") {
			t.Fatalf("silent template upgrade: %d %s", w.Code, w.Body)
		}
	}
	after, _ := json.Marshal(store.Batches[b.ID])
	if string(before) != string(after) {
		t.Fatal("superseded request changed stored batch")
	}
	w := httptest.NewRecorder()
	handler(w, httptest.NewRequest("GET", "/api/batches/batch1/outputs/1/download.pdf?client_id=demo", nil))
	if w.Code != 200 {
		t.Fatal("historical v1 download denied")
	}
}
