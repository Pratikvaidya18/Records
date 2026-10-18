package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"mime/multipart"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func setupIntake(t *testing.T) {
	t.Helper()
	old, dir := store, dataDir
	t.Cleanup(func() { store = old; dataDir = dir })
	store = Store{Batches: map[string]*Batch{}, Profiles: map[string]Profile{}}
	dataDir = t.TempDir()
}
func discoverFixture(t *testing.T, csv string) *Intake {
	t.Helper()
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	mw.WriteField("client_id", "demo")
	mw.WriteField("period", "2026-09")
	f, _ := mw.CreateFormFile("files[]", "synthetic.csv")
	f.Write([]byte(csv))
	mw.Close()
	r := httptest.NewRequest("POST", "/api/intakes/discover", &body)
	r.Header.Set("Content-Type", mw.FormDataContentType())
	w := httptest.NewRecorder()
	handler(w, r)
	if w.Code != 201 {
		t.Fatalf("discover %d %s", w.Code, w.Body.String())
	}
	var v struct {
		ID string `json:"id"`
	}
	json.Unmarshal(w.Body.Bytes(), &v)
	return store.Intakes[v.ID]
}
func confirmationFor(in *Intake, header, end int) IntakeConfirmation {
	s := in.Sources[0]
	d := s.Discovery
	hashes := map[string]string{}
	for _, sh := range d.Sheets {
		hashes[sh.ID] = sh.GridHash
	}
	return IntakeConfirmation{Version: 1, Confirmed: true, Sources: []IntakeSourceConfirmation{{SourceID: s.ID, Selection: SelectionRequest{FileHash: d.FileHash, GridHash: d.GridHash, SheetHashes: hashes, Confirmed: true, Tables: []HeaderSelection{{SheetID: d.Sheets[0].ID, HeaderRow: header, FirstDataRow: header + 1, LastDataRow: end, FirstColumn: 1, LastColumn: len(d.Sheets[0].Rows[header-1])}}}}}}
}
func postConfirmation(in *Intake, client string, req IntakeConfirmation) *httptest.ResponseRecorder {
	raw, _ := json.Marshal(req)
	w := httptest.NewRecorder()
	handler(w, httptest.NewRequest("POST", "/api/intakes/"+in.ID+"/confirm?client_id="+client, bytes.NewReader(raw)))
	return w
}
func TestGuidedIntakeHTTPBoundaryAndIdempotency(t *testing.T) {
	setupIntake(t)
	in := discoverFixture(t, "Client title\nMonth 09\n\n\nemployee_id,name,name\n001,Alice,Alice\n")
	if len(store.Batches) != 0 {
		t.Fatal("discovery imported batch")
	}
	d := in.Sources[0].Discovery
	found := false
	for _, c := range d.Sheets[0].Candidates {
		found = found || c.HeaderRow == 5
	}
	if !found {
		t.Fatal("row5 candidate missing")
	}
	req := confirmationFor(in, 5, 6)
	req.Sources[0].Selection.ExcludedRows = []ExcludedSourceRow{{"sheet-1", 1, "title"}, {"sheet-1", 2, "metadata"}}
	if w := postConfirmation(in, "other", req); w.Code != 404 {
		t.Fatal(w.Code)
	}
	stale := req
	stale.Version = 2
	if w := postConfirmation(in, "demo", stale); w.Code != 409 {
		t.Fatal(w.Code)
	}
	w := postConfirmation(in, "demo", req)
	if w.Code != 201 {
		t.Fatalf("%d %s", w.Code, w.Body.String())
	}
	var b Batch
	json.Unmarshal(w.Body.Bytes(), &b)
	if len(b.Tables) != 1 || b.Tables[0].Approved || b.Tables[0].Grain != "" || len(b.Tables[0].Mappings) != 0 || b.Tables[0].Rows[0].Values["column_1"] != "001" || b.Tables[0].Rows[0].RowNumber != 6 || b.Tables[0].SourceColumns[1].Label != "name" || b.Tables[0].SourceColumns[2].Label != "name" {
		t.Fatalf("lost source/mapping invariants %+v", b.Tables)
	}
	w = postConfirmation(in, "demo", req)
	if w.Code != 200 || !strings.Contains(w.Body.String(), b.ID) || len(store.Batches) != 1 {
		t.Fatal("retry not idempotent")
	}
	req.Sources[0].Selection.ExcludedRows[0].Reason = "changed"
	if w = postConfirmation(in, "demo", req); w.Code != 409 {
		t.Fatal("changed confirm accepted")
	}
	persisted, _ := os.ReadFile(filepath.Join(dataDir, "store.json"))
	var restored Store
	if e := json.Unmarshal(persisted, &restored); e != nil {
		t.Fatal(e)
	}
	if restored.Intakes[in.ID].ConfirmedRequest == nil || string(restored.Intakes[in.ID].Sources[0].Raw) == "" {
		t.Fatal("audit/source evidence missing")
	}
}
func TestGuidedIntakeHTTPMultiTableAndTotals(t *testing.T) {
	setupIntake(t)
	in := discoverFixture(t, "id,name\n001,Alice\n\nid,name\nTotal,Person\n")
	req := confirmationFor(in, 1, 2)
	w := postConfirmation(in, "demo", req)
	if w.Code != 422 || !strings.Contains(w.Body.String(), "unaccounted_rows") {
		t.Fatal(w.Code, w.Body.String())
	}
	req.Sources[0].Selection.Tables = append(req.Sources[0].Selection.Tables, HeaderSelection{SheetID: "sheet-1", HeaderRow: 4, FirstDataRow: 5, LastDataRow: 5, FirstColumn: 1, LastColumn: 2})
	w = postConfirmation(in, "demo", req)
	if w.Code != 422 || !strings.Contains(w.Body.String(), "footer") {
		t.Fatal(w.Code, w.Body.String())
	}
	req.Sources[0].Selection.ReviewedDataRows = []ExcludedSourceRow{{"sheet-1", 5, "Verified literal employee identity"}}
	w = postConfirmation(in, "demo", req)
	if w.Code != 201 {
		t.Fatal(w.Code, w.Body.String())
	}
	b := store.Batches[in.BatchID]
	if len(b.Tables) != 2 || b.Tables[1].Rows[0].Values["column_1"] != "Total" {
		t.Fatal("Total identity dropped")
	}
}
func TestGuidedIntakeStaleExpiryPaginationAndRollback(t *testing.T) {
	setupIntake(t)
	in := discoverFixture(t, "id,name\n001,Alice\n")
	req := confirmationFor(in, 1, 2)
	req.Sources[0].Selection.SheetHashes["sheet-1"] = "stale"
	if w := postConfirmation(in, "demo", req); w.Code != 409 {
		t.Fatal(w.Code)
	}
	req = confirmationFor(in, 1, 2)
	w := httptest.NewRecorder()
	handler(w, httptest.NewRequest("GET", "/api/intakes/"+in.ID+"/sources/"+in.Sources[0].ID+"/sheets/sheet-1?client_id=demo&offset=1&limit=1", nil))
	if w.Code != 200 || !strings.Contains(w.Body.String(), "001") {
		t.Fatal(w.Code, w.Body.String())
	}
	root := t.TempDir()
	blocked := filepath.Join(root, "file")
	os.WriteFile(blocked, []byte("x"), 0600)
	dataDir = blocked
	w = postConfirmation(in, "demo", req)
	if w.Code != 500 || len(store.Batches) != 0 || store.Intakes[in.ID].BatchID != "" {
		t.Fatal("failed persistence did not rollback")
	}
	in = store.Intakes[in.ID]
	in.ExpiresAt = time.Now().Add(-time.Hour).UTC().Format(time.RFC3339)
	if w = postConfirmation(in, "demo", req); w.Code != 410 {
		t.Fatal(w.Code)
	}
}

func TestGuidedIntakeUsesExistingMappingAndNormalization(t *testing.T) {
	setupIntake(t)
	in := discoverFixture(t, "employee_id,employee_name,establishment,gross_wages,basic_wages,currency\n001,Alice,Site A,30000,25000,INR\n")
	req := confirmationFor(in, 1, 2)
	if w := postConfirmation(in, "demo", req); w.Code != 201 {
		t.Fatal(w.Code, w.Body.String())
	}
	b := store.Batches[in.BatchID]
	table := b.Tables[0]
	mapping := map[string]any{"expected_revision": b.Revision, "tables": []any{map[string]any{"table_id": table.ID, "mappings": map[string]string{"column_1": "employee_id", "column_2": "employee_name", "column_3": "establishment", "column_4": "gross_wages", "column_5": "basic_wages", "column_6": "currency"}, "grain": "monthly"}}, "save_profile": true}
	raw, _ := json.Marshal(mapping)
	w := httptest.NewRecorder()
	handler(w, httptest.NewRequest("PUT", "/api/batches/"+b.ID+"/mapping?client_id=demo", bytes.NewReader(raw)))
	if w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	w = httptest.NewRecorder()
	handler(w, httptest.NewRequest("POST", "/api/batches/"+b.ID+"/validate?client_id=demo", nil))
	if w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	b = store.Batches[in.BatchID]
	if len(b.Canonical) != 1 || b.Canonical[0].EmployeeID != "001" || *b.Canonical[0].Gross != 30000 || b.Canonical[0].FormValues["basic_wages"] != "25000.00" || b.Tables[0].Rows[0].Values["column_5"] != "25000" {
		t.Fatalf("normalized pipeline changed %+v", b.Canonical)
	}
	if b.Tables[0].SourceGridHash == "" || b.Tables[0].SourceSheetHash == "" || b.Tables[0].SourceColumns[4].Label != "basic_wages" {
		t.Fatal("source fields/lineage lost")
	}
}

func TestGuidedIntakeRejectsSharedStringAmplification(t *testing.T) {
	rows := ""
	for n := 1; n <= 17; n++ {
		rows += fmt.Sprintf(`<row r="%d"><c r="A%d" t="s"><v>0</v></c></row>`, n, n)
	}
	raw := qaBook(t, rows, "")
	raw = qaRewrite(t, raw, "xl/sharedStrings.xml", "<sst><si><t>"+strings.Repeat("a", 1<<20)+"</t></si></sst>")
	if _, e := discoverSource("amplification.xlsx", raw, nil); e == nil || !strings.Contains(e.Error(), "expanded source text") {
		t.Fatalf("unbounded expanded grid accepted: %v", e)
	}
}
