package main

import (
	"encoding/csv"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCSVRejectsDuplicateHeaders(t *testing.T) {
	_, e := parseFile("x.csv", []byte("id,id\n1,2"))
	if e == nil {
		t.Fatal("duplicate header accepted")
	}
}
func TestCSVSafety(t *testing.T) {
	for _, s := range []string{"=1+1", " @evil", "-5", "+SUM(A1)", "\t=1"} {
		if !strings.HasPrefix(safeCSV(s), "'") {
			t.Fatal("unsafe CSV", s)
		}
	}
	if safeCSV("normal") != "normal" {
		t.Fatal("plain value altered")
	}
}
func TestMissingNotZero(t *testing.T) {
	b := fixture("", "monthly")
	validate(b)
	if b.Canonical[0].Gross != nil {
		t.Fatal("missing replaced by zero")
	}
	b = fixture("0", "monthly")
	validate(b)
	if b.Canonical[0].Gross == nil || *b.Canonical[0].Gross != 0 {
		t.Fatal("zero lost")
	}
}
func fixture(wage, grain string) *Batch {
	return &Batch{Period: "2026-09", Tables: []Table{{ID: "t", Approved: true, Grain: grain, Headers: []string{"employee_id", "establishment", "gross_wages", "currency"}, Mappings: map[string]string{"employee_id": "employee_id", "establishment": "establishment", "gross_wages": "gross_wages", "currency": "currency"}, Rows: []Row{{2, map[string]string{"employee_id": "synthetic-1", "establishment": "demo-site", "gross_wages": wage, "currency": "INR"}}}}}}
}
func TestMonthlyWageNotMultiplied(t *testing.T) {
	b := fixture("30000", "monthly")
	a := Table{ID: "a", Approved: true, Grain: "daily", Headers: []string{"employee_id", "establishment", "date", "attendance_days"}, Mappings: map[string]string{"employee_id": "employee_id", "establishment": "establishment", "date": "date", "attendance_days": "attendance_days"}}
	for i := 1; i <= 30; i++ {
		a.Rows = append(a.Rows, Row{i + 1, map[string]string{"employee_id": "synthetic-1", "establishment": "demo-site", "date": "2026-09-" + two(i), "attendance_days": "1"}})
	}
	b.Tables = append(b.Tables, a)
	validate(b)
	if *b.Canonical[0].Gross != 30000 || *b.Canonical[0].Attendance != 30 {
		t.Fatalf("incorrect aggregation %+v", b.Canonical[0])
	}
	for _, f := range b.Findings {
		if f.Blocking {
			t.Fatal(f)
		}
	}
}
func two(i int) string {
	const digits = "0123456789"
	return string([]byte{digits[i/10], digits[i%10]})
}

func TestAnomalyHeaderFormulaEscaped(t *testing.T) {
	oldStore, oldDir := store, dataDir
	defer func() { store = oldStore; dataDir = oldDir }()
	b := fixture("30000", "monthly")
	b.ID = "b"
	b.ClientID = "demo"
	b.Tables[0].Headers = append(b.Tables[0].Headers, "=HYPERLINK(\"evil\")")
	validate(b)
	store = Store{Batches: map[string]*Batch{"b": b}, Profiles: map[string]Profile{}}
	w := httptest.NewRecorder()
	handler(w, httptest.NewRequest("GET", "/api/batches/b/anomalies.csv?client_id=demo", nil))
	records, err := csv.NewReader(strings.NewReader(w.Body.String())).ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, r := range records[1:] {
		if strings.Contains(r[7], "HYPERLINK") {
			found = true
			if !strings.HasPrefix(r[7], "'=") {
				t.Fatalf("unsafe field %q", r[7])
			}
		}
	}
	if !found {
		t.Fatal("missing untrusted-header finding")
	}
}
func TestFailedSaveRollsBackMutations(t *testing.T) {
	oldStore, oldDir := store, dataDir
	defer func() { store = oldStore; dataDir = oldDir }()
	root := t.TempDir()
	blocked := filepath.Join(root, "not-a-directory")
	if err := os.WriteFile(blocked, []byte("x"), 0600); err != nil {
		t.Fatal(err)
	}
	dataDir = blocked
	b := fixture("30000", "monthly")
	b.ID = "b"
	b.ClientID = "demo"
	b.Revision = 1
	store = Store{Batches: map[string]*Batch{"b": b}, Profiles: map[string]Profile{}}
	preview := func() int {
		w := httptest.NewRecorder()
		handler(w, httptest.NewRequest("POST", "/api/batches/b/preview?client_id=demo", strings.NewReader(`{"acknowledge_warnings":true}`)))
		return w.Code
	}
	for i := 0; i < 2; i++ {
		if code := preview(); code != 500 {
			t.Fatalf("failed preview retry returned %d", code)
		}
		if store.Batches["b"].Preview != nil || len(store.Batches["b"].History) != 0 || store.Batches["b"].ValidationVersion != 0 {
			t.Fatal("uncommitted preview/validation leaked")
		}
	}
	w := httptest.NewRecorder()
	handler(w, httptest.NewRequest("PUT", "/api/batches/b/mapping?client_id=demo", strings.NewReader(`{"expected_revision":1,"tables":[{"table_id":"t","mappings":{"employee_id":"employee_id","establishment":"establishment","gross_wages":"gross_wages","currency":"currency"},"grain":"monthly"}],"save_profile":true}`)))
	if w.Code != 500 {
		t.Fatalf("mapping returned %d", w.Code)
	}
	if store.Batches["b"].Revision != 1 || len(store.Profiles) != 0 {
		t.Fatal("uncommitted mapping/profile leaked")
	}
	dataDir = filepath.Join(root, "valid")
	if code := preview(); code != 200 {
		t.Fatalf("recovered preview returned %d", code)
	}
	if store.Batches["b"].Preview == nil || store.Batches["b"].Preview.Version != 1 {
		t.Fatal("recovery produced wrong artifact version")
	}
}
