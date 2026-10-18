package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func proposalTable(labels ...string) Table {
	t := Table{Mappings: map[string]string{}, Fingerprint: "selection-v1", SourceSelectionFingerprint: "selection-v1"}
	for i, label := range labels {
		key := fmt.Sprintf("column_%d", i+1)
		t.Headers = append(t.Headers, key)
		t.SourceColumns = append(t.SourceColumns, SourceColumn{Key: key, Label: label, Column: i + 1})
	}
	return t
}

func TestMappingProposalsSafeAliasesAndTraceability(t *testing.T) {
	setupIntake(t)
	table := proposalTable("Employee Code", "Employee Name", "Basic Salary", "Gross Earnings", "Net Pay", "Attendance Days")
	suggestMappingProposals("demo", &table)
	want := []string{"employee_id", "employee_name", "basic_wages", "gross_wages", "net_paid", "attendance_days"}
	for i, p := range table.MappingProposals {
		if p.Status != "suggested" || p.Target != want[i] || p.RuleID == "" || p.RuleVersion != mappingProposalVersion || p.SourceKey != table.Headers[i] || p.SourceSelectionFingerprint != "selection-v1" || p.SchemaVersion != mappingProposalSchema || !p.ReviewRequired || p.ProfileReference != nil {
			t.Fatalf("bad proposal %d: %+v", i, p)
		}
	}
	if table.MappingProposals[0].Origin != "global_alias" || table.MappingProposals[1].Origin != "canonical_label" || len(table.Mappings) != 0 || table.Approved || table.Grain != "" {
		t.Fatal("proposal became a mapping, grain declaration or approval")
	}
}

func TestMappingProposalsAmbiguityAndUnsupportedFields(t *testing.T) {
	setupIntake(t)
	for _, label := range []string{"Salary", "Name", "First Name", "Last Name", "Paid Days", "Present Days", "Working Days", "Days", "Leave", "Amount"} {
		t.Run(label, func(t *testing.T) {
			table := proposalTable(label)
			suggestMappingProposals("demo", &table)
			p := table.MappingProposals[0]
			if p.Status != "ambiguous" || p.Target != "" || p.Reason == "" {
				t.Fatalf("ambiguous label activated: %+v", p)
			}
		})
	}
	for _, label := range []string{"DOB", "Payment Date", "Location Code", "first_name_extra", "Unfamiliar Amount", "Empl. Cd."} {
		table := proposalTable(label)
		suggestMappingProposals("demo", &table)
		if p := table.MappingProposals[0]; p.Status != "unresolved" || p.Target != "" {
			t.Fatalf("unsupported crosswalk/fuzzy label activated: %+v", p)
		}
	}
}

func TestMappingProposalsCollisionsAndDuplicateLabels(t *testing.T) {
	setupIntake(t)
	for _, labels := range [][]string{{"Employee ID", "Employee Code"}, {"Net Pay", "Net Salary"}} {
		table := proposalTable(labels...)
		suggestMappingProposals("demo", &table)
		for _, p := range table.MappingProposals {
			if p.Status != "conflict" || p.Target != "" || len(p.CandidateTargets) != 1 {
				t.Fatalf("collision selected a winner: %+v", p)
			}
		}
	}
	table := proposalTable("Employee Code", " employee-code ")
	suggestMappingProposals("demo", &table)
	for _, p := range table.MappingProposals {
		if p.Status != "ambiguous" || p.Target != "" || p.RuleID != "duplicate-label" {
			t.Fatalf("duplicate labels inferred by position: %+v", p)
		}
	}
}

func TestMappingProposalsPreserveExistingMappingsAndSource(t *testing.T) {
	setupIntake(t)
	table := proposalTable("Employee Code", "Employee Name", "Gross Salary", "Employee ID")
	table.Mappings = map[string]string{"column_1": "employee_id", "column_2": "", "column_3": "basic_wages"}
	table.Rows = []Row{{RowNumber: 8, Values: map[string]string{"column_1": "001", "column_2": "Synthetic Person", "column_3": "100.00"}}}
	table.Grain, table.Collapse, table.Approved = "monthly", true, true
	before, _ := json.Marshal(table)
	suggestMappingProposals("demo", &table)
	if table.MappingProposals[0].Status != "existing_mapping" || table.MappingProposals[1].Status != "preserved_blank" || table.MappingProposals[2].Target != "basic_wages" || table.MappingProposals[3].Status != "conflict" {
		t.Fatalf("existing mapping/blank not preserved: %+v", table.MappingProposals)
	}
	metadata, _ := json.Marshal(table.MappingProposals)
	if strings.Contains(string(metadata), "Synthetic Person") || strings.Contains(string(metadata), "100.00") {
		t.Fatal("source rows leaked into mapping metadata")
	}
	table.MappingProposals = nil
	after, _ := json.Marshal(table)
	if !bytes.Equal(before, after) {
		t.Fatal("resolver changed non-proposal state")
	}
}

func TestMappingProposalsClientProfilePrecedenceAndIsolation(t *testing.T) {
	setupIntake(t)
	first := proposalTable("Employee Code", "Employee Name", "Gross Salary", "Salary")
	first.Mappings = map[string]string{"column_1": "employee_id", "column_2": "", "column_3": "basic_wages", "column_4": "net_paid"}
	first.Grain = "monthly"
	b := &Batch{ID: "origin", ClientID: "client-a", Revision: 2}
	saveMappingProfile(b, &first)
	next := proposalTable("Salary", "Employee Name", "Employee Code", "Gross Salary")
	suggestSavedProfiles("client-a", &next)
	suggestMappingProposals("client-a", &next)
	want := []string{"net_paid", "", "employee_id", "basic_wages"}
	for i, p := range next.MappingProposals {
		if p.Target != want[i] || p.Origin != "client_profile" || p.ProfileReference == nil || *p.ProfileReference != *first.SavedProfile || p.RuleVersion != "1" {
			t.Fatalf("profile precedence lost: %+v", p)
		}
	}
	if next.MappingProposals[1].Status != "preserved_blank" || next.MappingProposals[0].Status != "client_profile" || len(next.Mappings) > 0 || next.Grain != "" || next.Approved {
		t.Fatal("profile blank or suggestion semantics lost")
	}
	other := proposalTable("Salary", "Employee Name", "Employee Code", "Gross Salary")
	suggestSavedProfiles("client-b", &other)
	suggestMappingProposals("client-b", &other)
	if other.MappingProposals[0].Status != "ambiguous" || other.MappingProposals[1].Target != "employee_name" || other.MappingProposals[3].Target != "gross_wages" {
		t.Fatal("another client's bindings influenced proposals")
	}
	for _, p := range other.MappingProposals {
		if p.ProfileReference != nil || p.Origin == "client_profile" || strings.Contains(p.Reason, "client-a") {
			t.Fatal("cross-client profile information exposed")
		}
	}
}

func TestMappingProposalsDriftAndStaleProfileAbstain(t *testing.T) {
	setupIntake(t)
	first := proposalTable("Employee Code", "Employee Name", "Gross Salary")
	first.Mappings = map[string]string{"column_1": "employee_id", "column_2": "employee_name", "column_3": "gross_wages"}
	b := &Batch{ID: "origin", ClientID: "demo", Revision: 2}
	saveMappingProfile(b, &first)
	next := proposalTable("Employee Code", "Employee Name", "Gross Salary")
	suggestSavedProfiles("demo", &next)
	saveMappingProfile(b, &first) // suggestion is now stale
	suggestMappingProposals("demo", &next)
	for _, p := range next.MappingProposals {
		if p.Status != "unresolved" || p.Target != "" || p.RuleID != "client-profile-review" {
			t.Fatalf("stale profile fell back to generic aliases: %+v", p)
		}
	}
	renamed := proposalTable("Employee Code", "Employee Name", "Net Salary")
	suggestSavedProfiles("demo", &renamed)
	if len(renamed.ProfileReviewReasons) == 0 {
		t.Fatal("expected drift reasons")
	}
	suggestMappingProposals("demo", &renamed)
	for _, p := range renamed.MappingProposals {
		if p.Status != "unresolved" || p.Target != "" {
			t.Fatalf("known profile drift was disguised: %+v", p)
		}
	}
}

func TestMappingProposalsHeaderlessAndBlankAbstain(t *testing.T) {
	setupIntake(t)
	for _, mode := range []string{"none", "single"} {
		table := proposalTable("", "")
		table.SourceSelection = &HeaderSelection{HeaderMode: mode}
		suggestSavedProfiles("demo", &table)
		suggestMappingProposals("demo", &table)
		for _, p := range table.MappingProposals {
			if p.Status != "unresolved" || p.Target != "" {
				t.Fatalf("blank/headerless inference: %+v", p)
			}
		}
	}
}

func TestMappingProposalsSingleColumnStructureDriftAbstains(t *testing.T) {
	setupIntake(t)
	first := proposalTable("Gross Salary")
	first.Mappings = map[string]string{"column_1": ""}
	saveMappingProfile(&Batch{ID: "origin", ClientID: "demo", Revision: 1}, &first)
	next := proposalTable("Gross Salary")
	next.SourceSelection = &HeaderSelection{HeaderMode: "multi"}
	suggestSavedProfiles("demo", &next)
	suggestMappingProposals("demo", &next)
	if len(next.ProfileReviewReasons) == 0 || next.MappingProposals[0].Status != "unresolved" || next.MappingProposals[0].Target != "" {
		t.Fatal("same-label one-column structure drift bypassed historical blank binding")
	}
}

func TestMappingProposalsHTTPPersistenceRevisionAndIdempotency(t *testing.T) {
	setupIntake(t)
	in := discoverFixture(t, "Employee Code,Employee Name,Salary,Attendance Days\n001,Synthetic Person,100.00,20\n")
	req := confirmationFor(in, 1, 2)
	w := postConfirmation(in, "demo", req)
	if w.Code != 201 {
		t.Fatal(w.Code, w.Body.String())
	}
	b := store.Batches[in.BatchID]
	table := b.Tables[0]
	if len(table.MappingProposals) != 4 || table.MappingProposals[0].Target != "employee_id" || table.MappingProposals[2].Status != "ambiguous" || len(table.Mappings) > 0 || table.Approved {
		t.Fatalf("guided resolver missing or activated: %+v", table)
	}
	w = postConfirmation(in, "demo", req)
	var retry Batch
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &retry) != nil || !reflect.DeepEqual(retry.Tables[0].MappingProposals, table.MappingProposals) {
		t.Fatal("confirmation retry changed proposal snapshot")
	}
	data, err := os.ReadFile(filepath.Join(dataDir, "store.json"))
	if err != nil {
		t.Fatal(err)
	}
	var restored Store
	if json.Unmarshal(data, &restored) != nil || !reflect.DeepEqual(restored.Batches[b.ID].Tables[0].MappingProposals, table.MappingProposals) {
		t.Fatal("proposal provenance was not persisted")
	}
	put := func(revision int) *httptest.ResponseRecorder {
		payload, _ := json.Marshal(map[string]any{"expected_revision": revision, "tables": []any{map[string]any{"table_id": table.ID, "mappings": map[string]string{"column_1": "employee_id", "column_2": "employee_name", "column_3": "gross_wages", "column_4": "attendance_days"}, "grain": "monthly"}}})
		out := httptest.NewRecorder()
		handler(out, httptest.NewRequest("PUT", "/api/batches/"+b.ID+"/mapping?client_id=demo", bytes.NewReader(payload)))
		return out
	}
	if w = put(0); w.Code != 409 || store.Batches[b.ID].Tables[0].Approved {
		t.Fatal("proposal metadata bypassed revision or approval gate")
	}
	if w = put(1); w.Code != 200 || !store.Batches[b.ID].Tables[0].Approved || store.Batches[b.ID].Revision != 2 {
		t.Fatal("deliberate normal mapping approval failed", w.Code, w.Body.String())
	}
	if !reflect.DeepEqual(store.Batches[b.ID].Tables[0].MappingProposals, table.MappingProposals) {
		t.Fatal("approval rewrote the initial proposal provenance")
	}
}

func TestMappingProposalRulesOnlyTargetSupportedFields(t *testing.T) {
	allowed := map[string]bool{}
	for _, f := range fields {
		allowed[f] = true
	}
	for label, target := range proposalAliases {
		if !allowed[target] || ambiguousProposalLabel(label) != "" || proposalLabel(label) != label {
			t.Fatalf("invalid alias %q -> %q", label, target)
		}
	}
}
