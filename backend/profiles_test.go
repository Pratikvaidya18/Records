package main

import (
	"bytes"
	"encoding/json"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func profileTestTable(labels ...string) Table {
	t := Table{ID: "table", Mappings: map[string]string{}, Grain: "monthly", Fingerprint: "content-one", FileName: "January.csv"}
	for i, label := range labels {
		key := []string{"C001", "C002", "C003", "C004"}[i]
		t.Headers = append(t.Headers, key)
		t.SourceColumns = append(t.SourceColumns, SourceColumn{Key: key, Label: label, Column: i + 1})
	}
	t.Mappings["C001"] = "employee_id"
	t.Mappings["C002"] = "establishment"
	t.Mappings["C003"] = "gross_wages"
	return t
}
func setupProfileTest(t *testing.T) (*Batch, Table) {
	old := store
	t.Cleanup(func() { store = old })
	store = Store{MappingProfiles: map[string][]MappingProfileVersion{}}
	table := profileTestTable("Employee ID", "Site", "Gross")
	b := &Batch{ID: "batch-one", ClientID: "client-one", Revision: 2}
	saveMappingProfile(b, &table)
	return b, table
}
func TestProfileNextMonthTitleRows(t *testing.T) {
	_, first := setupProfileTest(t)
	next := profileTestTable("Employee ID", "Site", "Gross")
	next.FileName = "February.csv"
	next.Fingerprint = "different-content-and-selection"
	next.Rows = []Row{{RowNumber: 8, Values: map[string]string{"C003": "900.00"}}}
	next.SourceSelection = &HeaderSelection{HeaderRow: 7}
	suggestSavedProfiles("client-one", &next)
	if len(next.ProfileSuggestions) != 1 || next.StructuralFingerprint != first.StructuralFingerprint || next.SourceSelectionFingerprint == first.SourceSelectionFingerprint {
		t.Fatal("data/title layout affected structural compatibility")
	}
	if next.Approved || next.ProfileReused {
		t.Fatal("suggestion became approval")
	}
}
func TestProfileColumnReorderUsesLabels(t *testing.T) {
	setupProfileTest(t)
	next := profileTestTable("Gross", "Employee ID", "Site")
	suggestSavedProfiles("client-one", &next)
	if len(next.ProfileSuggestions) != 1 || next.ProfileSuggestions[0].Mappings["C001"] != "gross_wages" || next.ProfileSuggestions[0].Mappings["C002"] != "employee_id" {
		t.Fatal("reordered positional mapping")
	}
}
func TestProfileUnsafeHeadersDoNotReuse(t *testing.T) {
	setupProfileTest(t)
	for _, labels := range [][]string{{"Worker Code", "Site", "Gross"}, {"Employee ID", "Employee ID", "Gross"}, {"employee id", " Employee ID ", "Gross"}, {"Account", "Department", "Balance"}} {
		next := profileTestTable(labels...)
		suggestSavedProfiles("client-one", &next)
		if len(next.ProfileSuggestions) > 0 {
			t.Fatalf("unsafe header reuse: %v", labels)
		}
	}
}
func TestProfileClientIsolation(t *testing.T) {
	setupProfileTest(t)
	next := profileTestTable("Employee ID", "Site", "Gross")
	suggestSavedProfiles("client-two", &next)
	if len(next.ProfileSuggestions) > 0 {
		t.Fatal("cross-client profile")
	}
}
func TestProfileStaleVersionAndImmutableHistory(t *testing.T) {
	b, table := setupProfileTest(t)
	old := *table.SavedProfile
	oldRaw, _ := json.Marshal(store.MappingProfiles[old.ID][0])
	table.Mappings["C003"] = "basic_wages"
	b.Revision++
	saveMappingProfile(b, &table)
	if validateProfileReference(b.ClientID, table, &old) == nil {
		t.Fatal("stale profile accepted")
	}
	if validateProfileReference(b.ClientID, table, table.SavedProfile) != nil {
		t.Fatal("current profile rejected")
	}
	after, _ := json.Marshal(store.MappingProfiles[old.ID][0])
	if string(oldRaw) != string(after) {
		t.Fatal("old version mutated")
	}
	if validateProfileReference("another-client", table, table.SavedProfile) == nil {
		t.Fatal("reference bypasses client isolation")
	}
}
func TestStructuralFingerprintCapturesRules(t *testing.T) {
	_, base := setupProfileTest(t)
	first := structuralSchemaFingerprint(base)
	base.Grain = "daily"
	if structuralSchemaFingerprint(base) == first {
		t.Fatal("grain missing from schema")
	}
	base.Grain = "monthly"
	base.Mappings["C003"] = "basic_wages"
	if structuralSchemaFingerprint(base) == first {
		t.Fatal("domain missing from schema")
	}
	if profilePolicy != "strict-decimal-v1/no-currency-transform" {
		t.Fatal("unexpected currency transform")
	}
}

func TestChangedMandatoryHeaderExplainsReview(t *testing.T) {
	setupProfileTest(t)
	next := profileTestTable("Worker Code", "Site", "Gross")
	suggestSavedProfiles("client-one", &next)
	if len(next.ProfileSuggestions) != 0 || len(next.ProfileReviewReasons) != 2 {
		t.Fatalf("missing targeted review: %+v", next.ProfileReviewReasons)
	}
}

func TestProfileHTTPPersistenceAndStaleReject(t *testing.T) {
	setupIntake(t)
	first := discoverFixture(t, "Employee ID,Site,Gross\n001,Plant,10.00\n")
	if w := postConfirmation(first, "demo", confirmationFor(first, 1, 2)); w.Code != 201 {
		t.Fatal(w.Code, w.Body.String())
	}
	b := store.Batches[first.BatchID]
	table := b.Tables[0]
	put := func(ref *ProfileReference) int {
		payload := map[string]any{"expected_revision": b.Revision, "tables": []any{map[string]any{"table_id": table.ID, "mappings": map[string]string{"column_1": "employee_id", "column_2": "establishment", "column_3": "gross_wages"}, "grain": "monthly", "profile_reference": ref}}, "save_profile": true}
		raw, _ := json.Marshal(payload)
		w := httptest.NewRecorder()
		handler(w, httptest.NewRequest("PUT", "/api/batches/"+b.ID+"/mapping?client_id=demo", bytes.NewReader(raw)))
		return w.Code
	}
	if code := put(nil); code != 200 {
		t.Fatal(code)
	}
	ref := *b.Tables[0].SavedProfile
	next := discoverFixture(t, "Employee ID,Site,Gross\n002,Plant,20.00\n")
	if w := postConfirmation(next, "demo", confirmationFor(next, 1, 2)); w.Code != 201 {
		t.Fatal(w.Code, w.Body.String())
	}
	nextTable := store.Batches[next.BatchID].Tables[0]
	if len(nextTable.ProfileSuggestions) != 1 || nextTable.Approved || len(nextTable.Mappings) != 0 {
		t.Fatal("HTTP suggestion activated mapping or missing")
	}
	if code := put(&ref); code != 200 {
		t.Fatal(code)
	}
	revision := b.Revision
	if code := put(&ref); code != 409 || store.Batches[b.ID].Revision != revision {
		t.Fatal("HTTP stale write was not rejected atomically", code)
	}
	raw, err := os.ReadFile(filepath.Join(dataDir, "store.json"))
	if err != nil {
		t.Fatal(err)
	}
	var persisted Store
	if err = json.Unmarshal(raw, &persisted); err != nil {
		t.Fatal(err)
	}
	if len(persisted.MappingProfiles[ref.ID]) != 2 {
		t.Fatal("profile versions not persisted")
	}
}
