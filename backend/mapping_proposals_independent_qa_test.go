package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"reflect"
	"testing"
)

func TestMappingProposalIndependentPolicyDriftAbstains(t *testing.T) {
	setupIntake(t)
	original := proposalTable("Employee Code", "Employee Name", "Gross Salary")
	original.Mappings = map[string]string{"column_1": "employee_id", "column_2": "", "column_3": "basic_wages"}
	saveMappingProfile(&Batch{ID: "origin", ClientID: "demo", Revision: 1}, &original)
	family := profileFamily("demo", original)
	store.MappingProfiles[family][0].NumericPolicy = "retired-numeric-policy"
	next := proposalTable("Employee Code", "Employee Name", "Gross Salary")
	suggestSavedProfiles("demo", &next)
	suggestMappingProposals("demo", &next)
	for _, p := range next.MappingProposals {
		if p.Target != "" || p.Status == "suggested" {
			t.Errorf("incompatible saved numeric policy fell through to generic mapping: %+v; reasons=%v", p, next.ProfileReviewReasons)
		}
	}
}

func TestMappingProposalIndependentHeaderStructureDriftAbstains(t *testing.T) {
	for _, tc := range []struct {
		name, oldMode, newMode, oldGroup, newGroup string
		labels                                     []string
	}{
		{"single to multi", "single", "multi", "", "Payroll", []string{"Employee Code", "Employee Name", "Gross Salary"}},
		{"multi to single", "multi", "single", "Payroll", "", []string{"Employee Code", "Employee Name", "Gross Salary"}},
		{"changed multi components", "multi", "multi", "Actual", "Projected", []string{"Employee Code", "Employee Name", "Gross Salary"}},
		{"one column changed structure", "single", "multi", "", "Payroll", []string{"Gross Salary"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			setupIntake(t)
			makeTable := func(mode, group string) Table {
				table := proposalTable(tc.labels...)
				table.SourceSelection = &HeaderSelection{HeaderMode: mode}
				if mode == "multi" {
					for i := range table.SourceColumns {
						c := &table.SourceColumns[i]
						c.RawHeaders = []RawHeaderCell{{Row: 1, Column: c.Column, Value: group}, {Row: 2, Column: c.Column, Value: c.Label}}
					}
				}
				return table
			}
			original := makeTable(tc.oldMode, tc.oldGroup)
			for _, c := range original.SourceColumns {
				original.Mappings[c.Key] = ""
			}
			saveMappingProfile(&Batch{ID: "origin", ClientID: "demo", Revision: 1}, &original)
			next := makeTable(tc.newMode, tc.newGroup)
			suggestSavedProfiles("demo", &next)
			suggestMappingProposals("demo", &next)
			for _, p := range next.MappingProposals {
				if p.Target != "" || p.Status == "suggested" {
					t.Errorf("same-label header structure drift fell through to generic mapping: %+v; reasons=%v", p, next.ProfileReviewReasons)
				}
			}
		})
	}
}

func TestMappingProposalIndependentForgedCrossClientReference(t *testing.T) {
	setupIntake(t)
	original := proposalTable("Employee Code", "Employee Name", "Gross Salary")
	original.Mappings = map[string]string{"column_1": "employee_id", "column_2": "", "column_3": "basic_wages"}
	saveMappingProfile(&Batch{ID: "origin", ClientID: "client-a", Revision: 1}, &original)
	next := proposalTable("Employee Code", "Employee Name", "Gross Salary")
	suggestSavedProfiles("client-a", &next)
	// A wrong-client table snapshot must not be usable even if accidentally supplied.
	suggestMappingProposals("client-b", &next)
	for _, p := range next.MappingProposals {
		if p.Target != "" || p.ProfileReference != nil || p.Origin == "client_profile" || p.Status == "suggested" {
			t.Fatalf("foreign profile was used or silently replaced: %+v", p)
		}
	}
}

func TestMappingProposalIndependentSingleColumnDriftWithCompetingFamily(t *testing.T) {
	setupIntake(t)
	original := proposalTable("Gross Salary")
	original.Mappings = map[string]string{"column_1": ""}
	b := &Batch{ID: "origin", ClientID: "demo", Revision: 1}
	saveMappingProfile(b, &original)
	originalFamily := profileFamily("demo", original)
	// A partially overlapping family must not hide an exact previous one-column
	// family merely because the former hash wins the deterministic tie-break.
	found := false
	for i := 0; i < 100; i++ {
		other := proposalTable("Gross Salary", fmt.Sprintf("Unrelated Column %d", i))
		other.Mappings = map[string]string{"column_1": "gross_wages", "column_2": ""}
		if profileFamily("demo", other) < originalFamily {
			saveMappingProfile(b, &other)
			found = true
			break
		}
	}
	if !found {
		t.Fatal("test fixture could not establish lexical tie-break")
	}
	next := proposalTable("Gross Salary")
	next.SourceSelection = &HeaderSelection{HeaderMode: "multi"}
	next.SourceColumns[0].RawHeaders = []RawHeaderCell{{Row: 1, Column: 1, Value: "Payroll"}, {Row: 2, Column: 1, Value: "Gross Salary"}}
	suggestSavedProfiles("demo", &next)
	suggestMappingProposals("demo", &next)
	if p := next.MappingProposals[0]; p.Target != "" || p.Status == "suggested" {
		t.Fatalf("competing profile family hid same-label structure drift: %+v; reasons=%v", p, next.ProfileReviewReasons)
	}
}

func TestMappingProposalIndependentEvidenceSnapshotNotAliased(t *testing.T) {
	setupIntake(t)
	original := proposalTable("Employee Code", "Employee Name", "Gross Salary")
	original.Mappings = map[string]string{"column_1": "employee_id", "column_2": "", "column_3": "basic_wages"}
	saveMappingProfile(&Batch{ID: "origin", ClientID: "demo", Revision: 1}, &original)
	next := proposalTable("Employee Code", "Employee Name", "Gross Salary")
	suggestSavedProfiles("demo", &next)
	suggestMappingProposals("demo", &next)
	before, _ := json.Marshal(next.MappingProposals)
	next.ProfileSuggestions[0].Version++
	next.ProfileSuggestions[0].Mappings["column_2"] = "employee_name"
	saveMappingProfile(&Batch{ID: "origin", ClientID: "demo", Revision: 2}, &original)
	after, _ := json.Marshal(next.MappingProposals)
	if !bytes.Equal(before, after) {
		t.Fatal("later source suggestion or saved-profile changes rewrote proposal snapshot")
	}
}

func TestMappingProposalIndependentMetadataCannotAuthorizeMapping(t *testing.T) {
	setupIntake(t)
	in := discoverFixture(t, "Employee Code,Employee Name,Gross Salary\n001,Synthetic Person,100.00\n")
	if w := postConfirmation(in, "demo", confirmationFor(in, 1, 2)); w.Code != 201 {
		t.Fatal(w.Code, w.Body.String())
	}
	b := store.Batches[in.BatchID]
	original := b.Tables[0]
	for _, tc := range []struct {
		name string
		body map[string]any
		want int
	}{
		{"missing revision", map[string]any{"tables": []any{map[string]any{"table_id": original.ID, "grain": "monthly", "mapping_proposals": original.MappingProposals, "approved": true}}}, 409},
		{"duplicate targets", map[string]any{"expected_revision": 1, "tables": []any{map[string]any{"table_id": original.ID, "grain": "monthly", "mappings": map[string]string{"column_1": "employee_id", "column_2": "employee_id"}, "mapping_proposals": original.MappingProposals, "approved": true}}}, 400},
		{"unsupported target", map[string]any{"expected_revision": 1, "tables": []any{map[string]any{"table_id": original.ID, "grain": "monthly", "mappings": map[string]string{"column_1": "unsupported_field"}, "mapping_proposals": original.MappingProposals, "approved": true}}}, 400},
		{"missing frequency", map[string]any{"expected_revision": 1, "tables": []any{map[string]any{"table_id": original.ID, "mappings": map[string]string{"column_1": "employee_id"}, "mapping_proposals": original.MappingProposals, "approved": true}}}, 400},
	} {
		t.Run(tc.name, func(t *testing.T) {
			raw, _ := json.Marshal(tc.body)
			w := httptest.NewRecorder()
			handler(w, httptest.NewRequest("PUT", "/api/batches/"+b.ID+"/mapping?client_id=demo", bytes.NewReader(raw)))
			if w.Code != tc.want {
				t.Fatalf("got %d want %d: %s", w.Code, tc.want, w.Body.String())
			}
			if current := store.Batches[b.ID]; current.Revision != 1 || current.Tables[0].Approved || !reflect.DeepEqual(original, current.Tables[0]) {
				t.Fatal("rejected mapping metadata mutated source or approved mapping")
			}
		})
	}
}

func TestMappingProposalIndependentNormalizationAndAbstention(t *testing.T) {
	setupIntake(t)
	headerless := proposalTable("Employee Code", "Net Pay", "Attendance Days")
	headerless.SourceSelection = &HeaderSelection{HeaderMode: "none"}
	suggestMappingProposals("demo", &headerless)
	for _, p := range headerless.MappingProposals {
		if p.Status != "unresolved" || p.Target != "" || p.RuleID != "headerless-manual-review" {
			t.Errorf("headerless canonical-looking values inferred: %+v", p)
		}
	}
	for _, label := range []string{"  SaLaRy  ", "\tFIRST_name\n", "paid-days", "\tWorking   Days\n", "employee", "total earnings", "family-name"} {
		next := proposalTable(label)
		suggestMappingProposals("demo", &next)
		if p := next.MappingProposals[0]; p.Status != "ambiguous" || p.Target != "" {
			t.Errorf("ambiguous normalized label inferred: %+v", p)
		}
	}
	for _, label := range []string{"Salary (net?)", "Att. days", "Employee #", "employee.id", "Nét pay", "employee 1d"} {
		next := proposalTable(label)
		suggestMappingProposals("demo", &next)
		if p := next.MappingProposals[0]; p.Status != "unresolved" || p.Target != "" {
			t.Errorf("unqualified fuzzy label inferred: %+v", p)
		}
	}
}
