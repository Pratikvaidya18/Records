package main

import (
	"encoding/json"
	"net/http/httptest"
	"testing"
)

var readinessFields = []string{"employee_id", "employee_name", "establishment", "period", "gross_wages", "currency", "employee_register_reference", "designation", "days_worked", "daily_or_piece_rate", "basic_wages", "dearness_allowance", "overtime_wages", "other_cash_allowances", "benefit_value", "total_wages", "pf", "esi", "fines", "damage_loss_deductions", "other_deductions", "total_deductions", "net_paid"}

func readinessRow(id, site, da string) map[string]string {
	return map[string]string{"employee_id": id, "employee_name": "Synthetic " + id, "establishment": site, "period": "2026-09", "gross_wages": "30000.00", "currency": "INR", "employee_register_reference": "WR-" + id, "designation": "Clerk", "days_worked": "26", "daily_or_piece_rate": "1000.00", "basic_wages": "26000.00", "dearness_allowance": da, "overtime_wages": "0.00", "other_cash_allowances": "2000.00", "benefit_value": "0.00", "total_wages": "30000.00", "pf": "1800.00", "esi": "225.00", "fines": "0.00", "damage_loss_deductions": "0.00", "other_deductions": "0.00", "total_deductions": "2025.00", "net_paid": "27975.00"}
}

func readinessBatch(t *testing.T, rows ...map[string]string) *Batch {
	t.Helper()
	dataDir = t.TempDir()
	mappings := map[string]string{}
	for _, f := range readinessFields {
		mappings[f] = f
	}
	tbl := Table{ID: "t", Approved: true, Grain: "monthly", Headers: readinessFields, Mappings: mappings}
	for i, r := range rows {
		tbl.Rows = append(tbl.Rows, Row{i + 2, r})
	}
	b := &Batch{ID: "rb", ClientID: "demo", Period: "2026-09", Revision: 1, Tables: []Table{tbl}}
	validate(b)
	store = Store{Batches: map[string]*Batch{b.ID: b}, Profiles: map[string]Profile{}, Artifacts: map[string]ArtifactBytes{}}
	return b
}

func readinessOf(t *testing.T) (map[string]outputReadiness, []byte) {
	t.Helper()
	before, _ := json.Marshal(store.Batches["rb"])
	w := httptest.NewRecorder()
	handler(w, httptest.NewRequest("GET", "/api/batches/rb/output-readiness?client_id=demo", nil))
	if w.Code != 200 {
		t.Fatalf("readiness %d %s", w.Code, w.Body.String())
	}
	after, _ := json.Marshal(store.Batches["rb"])
	if string(before) != string(after) {
		t.Fatal("readiness changed the stored batch")
	}
	var body struct{ Outputs []outputReadiness }
	json.Unmarshal(w.Body.Bytes(), &body)
	out := map[string]outputReadiness{}
	for _, o := range body.Outputs {
		out[o.TemplateID] = o
	}
	return out, before
}

func TestOutputReadinessCompleteSourceIsReadyAndReadOnly(t *testing.T) {
	readinessBatch(t, readinessRow("E1", "SITE-A", "2000.00"), readinessRow("E2", "SITE-A", "2000.00"))
	out, _ := readinessOf(t)
	for _, id := range []string{"data-quality-summary-v2", "clra-form-xvii-draft-v2"} {
		if out[id].Status != "ready_for_scope" || len(out[id].RecordBlockers) != 0 || out[id].DataBlockers != 0 {
			t.Fatalf("%s: %+v", id, out[id])
		}
	}
	if len(out["clra-form-xvii-draft-v2"].ScopeRequired) == 0 {
		t.Fatal("form scope still needed must be listed, not guessed")
	}
}

func TestOutputReadinessNamesMissingRecordFact(t *testing.T) {
	readinessBatch(t, readinessRow("E1", "SITE-A", "2000.00"), readinessRow("E2", "SITE-A", ""))
	out, _ := readinessOf(t)
	form := out["clra-form-xvii-draft-v2"]
	if form.Status != "blocked_by_record_facts" || len(form.RecordBlockers) != 1 {
		t.Fatalf("%+v", form)
	}
	f := form.RecordBlockers[0]
	if f.Code != "MISSING_REQUIRED_FORM_FIELD" || f.Field != "dearness_allowance" || f.EmployeeID != "E2" {
		t.Fatalf("blocker does not name the missing fact: %+v", f)
	}
	if out["data-quality-summary-v2"].Status != "ready_for_scope" {
		t.Fatalf("summary does not need DA: %+v", out["data-quality-summary-v2"])
	}
}

// Review finding 1: a preparation-only blocker must be named, not counted as an
// invisible data-check finding.
func TestOutputReadinessNamesPreparationOnlyBlockers(t *testing.T) {
	b := readinessBatch(t, readinessRow("E1", "SITE-A", "2000.00"), readinessRow("E2", "SITE-B", "2000.00"))
	for _, f := range b.Findings {
		if f.Blocking {
			t.Fatalf("fixture must have no blocking data findings: %+v", f)
		}
	}
	out, _ := readinessOf(t)
	form := out["clra-form-xvii-draft-v2"]
	if form.DataBlockers != 0 || form.Status != "blocked_by_record_facts" {
		t.Fatalf("%+v", form)
	}
	found := false
	for _, f := range form.RecordBlockers {
		found = found || (f.Code == "FORM_ESTABLISHMENT_SCOPE" && f.Message != "")
	}
	if !found {
		t.Fatalf("multi-establishment blocker not named: %+v", form.RecordBlockers)
	}
}
