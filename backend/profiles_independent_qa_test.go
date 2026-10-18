package main

import (
	"bytes"
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestProfileQADeepIsolationAndNoSamples(t *testing.T) {
	b, table := setupProfileTest(t)
	table.Rows = []Row{{2, map[string]string{"C001": "SECRET-EMPLOYEE", "C003": "923456.78"}}}
	saveMappingProfile(b, &table)
	ref := *table.SavedProfile
	before, _ := json.Marshal(store.MappingProfiles)
	table.SourceColumns[0].Label = "MUTATED"
	table.Mappings["C003"] = "leave_days"
	table.SavedProfile.Version = 999
	after, _ := json.Marshal(store.MappingProfiles)
	if string(before) != string(after) {
		t.Fatal("profile aliases mutable table")
	}
	if strings.Contains(string(after), "SECRET-EMPLOYEE") || strings.Contains(string(after), "923456.78") {
		t.Fatal("profile retained source values")
	}
	next := profileTestTable("Employee ID", "Site", "Gross")
	suggestSavedProfiles(b.ClientID, &next)
	next.ProfileSuggestions[0].Mappings["C001"] = "leave_days"
	next.ProfileSuggestions[0].Version = 888
	again := profileTestTable("Employee ID", "Site", "Gross")
	suggestSavedProfiles(b.ClientID, &again)
	if again.ProfileSuggestions[0].Mappings["C001"] != "employee_id" || again.ProfileSuggestions[0].Version != ref.Version {
		t.Fatal("suggestion aliases saved profile")
	}
	for _, labels := range [][]string{{"Employee ID", "Site", "Gross"}, {"Employee ID", "Site", "Private balance"}} {
		other := profileTestTable(labels...)
		suggestSavedProfiles("OTHER", &other)
		if len(other.ProfileSuggestions) > 0 || len(other.ProfileReviewReasons) > 0 {
			t.Fatal("cross-client profile or label leak")
		}
	}
}
func TestProfileQASuggestionCannotValidate(t *testing.T) {
	setupProfileTest(t)
	next := profileTestTable("Employee ID", "Site", "Gross")
	next.Mappings = map[string]string{}
	next.Grain = ""
	next.Rows = []Row{{2, map[string]string{"C001": "1", "C002": "A", "C003": "12.00"}}}
	suggestSavedProfiles("client-one", &next)
	if len(next.ProfileSuggestions) != 1 || !next.ProfileSuggestions[0].ReviewRequired || len(next.Mappings) != 0 || next.Grain != "" {
		t.Fatal("profile activated semantics")
	}
	b := &Batch{Period: "2026-09", Tables: []Table{next}}
	validate(b)
	found := false
	for _, f := range b.Findings {
		found = found || f.Code == "MAPPING_REVIEW_REQUIRED" && f.Blocking
	}
	if !found || len(b.Canonical) != 0 {
		t.Fatal("unreviewed profile validated")
	}
}
func TestProfileQAStrictNumericAfterReview(t *testing.T) {
	setupProfileTest(t)
	for _, raw := range []string{"$12.00", "1,234.00", "12.345", "1e3", "NaN"} {
		next := profileTestTable("Employee ID", "Site", "Gross")
		suggestSavedProfiles("client-one", &next)
		next.Mappings = next.ProfileSuggestions[0].Mappings
		next.Grain = next.ProfileSuggestions[0].Grain
		next.Approved = true
		next.Rows = []Row{{2, map[string]string{"C001": "1", "C002": "A", "C003": raw}}}
		b := &Batch{Period: "2026-09", Tables: []Table{next}}
		validate(b)
		found := false
		for _, f := range b.Findings {
			found = found || f.Code == "INVALID_NUMBER" && f.Blocking
		}
		if !found {
			t.Fatalf("reviewed profile bypassed decimal policy for %q", raw)
		}
	}
}
func TestProfileQAUnitsGrainRemainReviewOnly(t *testing.T) {
	setupProfileTest(t)
	next := profileTestTable("Employee ID", "Site", "Gross")
	next.Grain = "daily"
	next.Collapse = false
	next.Mappings = map[string]string{"C003": "attendance_days"}
	suggestSavedProfiles("client-one", &next)
	if next.Grain != "daily" || next.Collapse || next.Mappings["C003"] != "attendance_days" || next.Approved {
		t.Fatal("saved profile overwrote changed semantics")
	}
	if len(next.ProfileReviewReasons) == 0 || !strings.Contains(next.ProfileReviewReasons[0], "units") {
		t.Fatal("no units review warning")
	}
	renamed := profileTestTable("Employee ID", "Site", "Gross (cents)")
	suggestSavedProfiles("client-one", &renamed)
	if len(renamed.ProfileSuggestions) != 0 {
		t.Fatal("changed unit label reused")
	}
}
func TestProfileQANumericCurrencyProvenance(t *testing.T) {
	setupProfileTest(t)
	next := profileTestTable("Employee ID", "Site", "Gross")
	suggestSavedProfiles("client-one", &next)
	next.Mappings = next.ProfileSuggestions[0].Mappings
	next.Approved = true
	next.Rows = []Row{{2, map[string]string{"C001": "1", "C002": "A", "C003": "12.00"}}}
	// Currency on an attendance source must never supply unknown payroll currency.
	attendance := Table{ID: "attendance", Approved: true, Grain: "monthly", Headers: []string{"id", "site", "days", "ccy"}, Mappings: map[string]string{"id": "employee_id", "site": "establishment", "days": "attendance_days", "ccy": "currency"}, Rows: []Row{{2, map[string]string{"id": "1", "site": "A", "days": "1", "ccy": "USD"}}}}
	b := &Batch{Period: "2026-09", Tables: []Table{next, attendance}}
	validate(b)
	if len(b.Canonical) != 1 || b.Canonical[0].Currency != "" {
		t.Fatalf("attendance currency contaminated recovered payroll: %+v", b.Canonical)
	}
}

func TestProfileQAHTTPOriginAndAtomicMultiTable(t *testing.T) {
	setupIntake(t)
	in := discoverFixture(t, "Employee ID,Site,Gross\n001,Plant,10.00\n")
	if w := postConfirmation(in, "demo", confirmationFor(in, 1, 2)); w.Code != 201 {
		t.Fatal(w.Code, w.Body.String())
	}
	b := store.Batches[in.BatchID]
	first := b.Tables[0]
	second := first
	second.ID = "second-table"
	b.Tables = append(b.Tables, second)
	send := func(tables []any, save bool) int {
		raw, _ := json.Marshal(map[string]any{"expected_revision": b.Revision, "tables": tables, "save_profile": save})
		w := httptest.NewRecorder()
		handler(w, httptest.NewRequest("PUT", "/api/batches/"+b.ID+"/mapping?client_id=demo", bytes.NewReader(raw)))
		return w.Code
	}
	spec := func(id string, ref *ProfileReference, field string) any {
		return map[string]any{"table_id": id, "mappings": map[string]string{"column_1": "employee_id", "column_2": "establishment", "column_3": field}, "grain": "monthly", "profile_reference": ref}
	}
	if code := send([]any{spec(first.ID, nil, "gross_wages")}, true); code != 200 {
		t.Fatal(code)
	}
	if b.Tables[1].SavedProfile != nil {
		t.Fatal("saved unsubmitted table")
	}
	ref := *b.Tables[0].SavedProfile
	if code := send([]any{spec(first.ID, &ref, "basic_wages")}, true); code != 200 {
		t.Fatal(code)
	}
	if *b.Tables[0].MappingOrigin != ref || b.Tables[0].SavedProfile.Version != ref.Version+1 {
		t.Fatal("suggestion origin or new saved version lost")
	}
	before, _ := json.Marshal(store)
	if code := send([]any{spec(second.ID, nil, "gross_wages"), spec(first.ID, &ref, "gross_wages")}, true); code != 409 {
		t.Fatal("stale profile accepted", code)
	}
	after, _ := json.Marshal(store)
	if string(before) != string(after) {
		t.Fatal("stale multi-table request partially committed")
	}
}
