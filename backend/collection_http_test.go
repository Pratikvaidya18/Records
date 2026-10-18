package main

import (
	"encoding/csv"
	"encoding/json"
	"fmt"
	cp "interim-registers/internal/collectionplan"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"
)

func collectionTestState(t *testing.T, b *Batch) {
	t.Helper()
	previous, dir := store, dataDir
	t.Cleanup(func() { store = previous; dataDir = dir })
	dataDir = t.TempDir()
	store = Store{Batches: map[string]*Batch{}, Profiles: map[string]Profile{}, Artifacts: map[string]ArtifactBytes{}}
	if b != nil {
		store.Batches[b.ID] = b
	}
}
func collectionFixture() *Batch {
	b := fixture("100.00", "monthly")
	b.ID = "collection-batch"
	b.ClientID = "collection-demo"
	b.Revision = 1
	table := &b.Tables[0]
	table.FileName = "synthetic-only.csv"
	for field, value := range map[string]string{"employee_name": "Synthetic Person", "money_scale": "2", "attendance_days": "20"} {
		table.Headers = append(table.Headers, field)
		table.Mappings[field] = field
		table.Rows[0].Values[field] = value
	}
	validate(b)
	return b
}
func collectionSelection(b *Batch, packs ...string) collectionPublicRequest {
	req := collectionPublicRequest{Catalog: syntheticCollectionCatalog().Pin, Period: "2026-09", SelectedPacks: []cp.Pin{}}
	for _, p := range packs {
		req.SelectedPacks = append(req.SelectedPacks, cp.Pin{ID: p, Version: "1.0.0"})
	}
	if b != nil {
		revision, version := b.Revision, b.ValidationVersion
		req.BatchID = b.ID
		req.ExpectedRevision = &revision
		req.ExpectedValidationVersion = &version
	}
	return req
}
func collectionCall(t *testing.T, path, client string, body any) *httptest.ResponseRecorder {
	t.Helper()
	raw, err := json.Marshal(body)
	if err != nil {
		t.Fatal(err)
	}
	w := httptest.NewRecorder()
	handler(w, httptest.NewRequest("POST", path+"?client_id="+client, strings.NewReader(string(raw))))
	return w
}
func collectionPlan(t *testing.T, req collectionPublicRequest) collectionResponse {
	t.Helper()
	w := collectionCall(t, "/api/collection/plan", "collection-demo", req)
	if w.Code != 200 {
		t.Fatalf("plan %d %s", w.Code, w.Body.String())
	}
	var result collectionResponse
	if err := json.Unmarshal(w.Body.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	return result
}
func TestCollectionCatalogTrustBoundary(t *testing.T) {
	collectionTestState(t, nil)
	w := httptest.NewRecorder()
	handler(w, httptest.NewRequest("GET", "/api/collection/catalog?client_id=collection-demo", nil))
	if w.Code != 200 || !strings.Contains(w.Body.String(), `"test_only":true`) {
		t.Fatal(w.Code, w.Body.String())
	}
	for _, authority := range []string{"assessments", "fields", "populations", "purchased_packs", "universe", "qualified", "applicable", "test_only", "targets"} {
		req := map[string]any{"catalog": syntheticCollectionCatalog().Pin, "selected_packs": []cp.Pin{{ID: "synthetic-payroll", Version: "1.0.0"}}, "period": "2026-09", authority: true}
		got := collectionCall(t, "/api/collection/plan", "collection-demo", req)
		if got.Code != 400 {
			t.Errorf("client authority %s accepted: %d", authority, got.Code)
		}
	}
	req := collectionSelection(nil, "synthetic-payroll")
	req.Catalog.Version = "0"
	if got := collectionCall(t, "/api/collection/plan", "collection-demo", req); got.Code != 409 {
		t.Fatal(got.Code)
	}
	req = collectionSelection(nil, "synthetic-payroll")
	req.SelectedPacks[0].Version = "0"
	if got := collectionCall(t, "/api/collection/plan", "collection-demo", req); got.Code != 409 {
		t.Fatal(got.Code)
	}
	req = collectionSelection(nil, "synthetic-payroll", "synthetic-payroll")
	if got := collectionCall(t, "/api/collection/plan", "collection-demo", req); got.Code != 409 {
		t.Fatal(got.Code)
	}
	for _, body := range []string{`{} {}`, `{"catalog":{"id":"synthetic-input-catalog","version":"1.0.0"},"selected_packs":[],"period":"2026-09"}`} {
		w = httptest.NewRecorder()
		handler(w, httptest.NewRequest("POST", "/api/collection/plan?client_id=collection-demo", strings.NewReader(body)))
		if w.Code != 400 {
			t.Fatal(w.Code)
		}
	}
}
func TestCollectionUnionProjectionAndUnknownLegalDenominator(t *testing.T) {
	collectionTestState(t, nil)
	a := collectionPlan(t, collectionSelection(nil, "synthetic-payroll"))
	union := collectionPlan(t, collectionSelection(nil, "synthetic-payroll", "synthetic-attendance"))
	if len(a.Plan.TemplateColumns) != 7 || len(union.Plan.TemplateColumns) != 8 {
		t.Fatal(len(a.Plan.TemplateColumns), len(union.Plan.TemplateColumns))
	}
	for _, c := range union.Plan.TemplateColumns {
		if c.FieldID == "employee_id" && len(c.RequiredBy) != 2 {
			t.Fatal("shared join provenance not retained", c)
		}
	}
	if union.Plan.Summary.ApplicableTotal != nil || !union.Plan.Summary.UnenumeratedApplicabilityUnknown || union.Plan.Summary.KnownApplicable != 3 || union.Plan.Summary.UnknownApplicability != 1 || union.Plan.Summary.ApplicableNotPurchased != 3 || union.Plan.Summary.ApplicableOutsideSelection != 1 {
		t.Fatalf("bad summary %+v", union.Plan.Summary)
	}
	for _, r := range union.Plan.Registers {
		if r.Generatable || r.LegallyQualified != cp.NotQualified || r.Purchased {
			t.Fatal("false authority", r)
		}
	}
	if len(union.Plan.Registers) != 4 {
		t.Fatal("unselected or unknown requirement hidden")
	}
	back := collectionPlan(t, collectionSelection(nil, "synthetic-payroll"))
	if !reflect.DeepEqual(a.Plan, back.Plan) {
		t.Fatal("deselect/retry is not deterministic")
	}
	unknown := collectionPlan(t, collectionSelection(nil, "synthetic-undetermined"))
	if len(unknown.Plan.Gaps) != 0 || len(unknown.Plan.Decisions) == 0 || unknown.Plan.Decisions[0].Code != "applicability_unresolved" {
		t.Fatal(unknown.Plan)
	}
}
func TestCollectionMissingOnlyPreservesSourceAndTemplates(t *testing.T) {
	b := collectionFixture()
	collectionTestState(t, b)
	before, _ := json.Marshal(store)
	plan := collectionPlan(t, collectionSelection(b, "synthetic-combined"))
	if len(plan.Plan.Gaps) != 1 || plan.Plan.Gaps[0].Key.FieldID != "leave_days" {
		t.Fatalf("not missing only: %+v", plan.Plan.Gaps)
	}
	if plan.Plan.Summary.DataReadyApplicable != 2 {
		t.Fatalf("readiness %+v", plan.Plan.Summary)
	}
	if len(plan.Plan.PreserveConfirmed) != 8 {
		t.Fatalf("preserved %d", len(plan.Plan.PreserveConfirmed))
	}
	if len(plan.Records) != 1 || plan.Records[0].Sources[0].Row != 2 {
		t.Fatal("missing source-row context", plan.Records)
	}
	after, _ := json.Marshal(store)
	if string(before) != string(after) {
		t.Fatal("planning mutated mappings, sources, validation or templates")
	}
	req := collectionSelection(b, "synthetic-combined")
	req.ExpectedSnapshotID = plan.Plan.SnapshotID
	download := collectionCall(t, "/api/collection/missing.csv", b.ClientID, req)
	if download.Code != 200 {
		t.Fatal(download.Code, download.Body.String())
	}
	rows, err := csv.NewReader(strings.NewReader(download.Body.String())).ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 2 || rows[1][9] != "leave_days" || rows[1][12] != "" || strings.Contains(download.Body.String(), "Synthetic Person") || strings.Contains(download.Body.String(), "100.00") {
		t.Fatal("requested existing values or populated missing", rows)
	}
}
func TestCollectionDownloadSnapshotAndSourceRevision(t *testing.T) {
	b := collectionFixture()
	collectionTestState(t, b)
	req := collectionSelection(b, "synthetic-payroll")
	plan := collectionPlan(t, req)
	if got := collectionCall(t, "/api/collection/template.csv", b.ClientID, req); got.Code != 409 {
		t.Fatal("unreviewed download", got.Code)
	}
	req.ExpectedSnapshotID = plan.Plan.SnapshotID
	got := collectionCall(t, "/api/collection/template.csv", b.ClientID, req)
	rows, err := csv.NewReader(strings.NewReader(got.Body.String())).ReadAll()
	if got.Code != 200 || err != nil || len(rows) != 1 || len(rows[0]) != 7 {
		t.Fatal(got.Code, rows, err)
	}
	if got.Header().Get("X-Collection-Snapshot") != plan.Plan.SnapshotID {
		t.Fatal("snapshot header")
	}
	if got := collectionCall(t, "/api/collection/plan", "other-client", req); got.Code != 404 {
		t.Fatal("cross-client plan", got.Code)
	}
	b.Revision++
	if got := collectionCall(t, "/api/collection/missing.csv", b.ClientID, req); got.Code != 409 {
		t.Fatal("stale revision download", got.Code)
	}
	req = collectionSelection(b, "synthetic-payroll")
	req.ExpectedSnapshotID = plan.Plan.SnapshotID
	if got := collectionCall(t, "/api/collection/template.csv", b.ClientID, req); got.Code != 409 {
		t.Fatal("stale snapshot download", got.Code)
	}
	req.ExpectedSnapshotID = collectionPlan(t, req).Plan.SnapshotID
	b.ValidationVersion++
	if got := collectionCall(t, "/api/collection/template.csv", b.ClientID, req); got.Code != 409 {
		t.Fatal("stale validation download", got.Code)
	}
}
func TestCollectionPartialFieldsAndRejectedRowsStayVisible(t *testing.T) {
	b := collectionFixture()
	b.Tables[0].Rows[0].Values["gross_wages"] = "not-a-number"
	validate(b)
	collectionTestState(t, b)
	plan := collectionPlan(t, collectionSelection(b, "synthetic-payroll"))
	if len(plan.Plan.Gaps) != 1 || plan.Plan.Gaps[0].Key.FieldID != "gross_wages" || plan.Plan.Gaps[0].State != cp.Invalid {
		t.Fatalf("partial validity lost %+v", plan.Plan.Gaps)
	}
	b.Tables[0].Rows = append(b.Tables[0].Rows, Row{3, map[string]string{"employee_id": "", "establishment": "demo-site", "gross_wages": "200", "currency": "INR", "money_scale": "2"}})
	validate(b)
	plan = collectionPlan(t, collectionSelection(b, "synthetic-payroll"))
	if len(plan.Records) != 2 || len(plan.Plan.Decisions) == 0 || plan.Plan.Summary.DataReadyApplicable != 0 {
		t.Fatal("rejected row disappeared", plan)
	}
	found := false
	for _, r := range plan.Records {
		for _, s := range r.Sources {
			found = found || s.Row == 3
		}
	}
	if !found {
		t.Fatal("missing invalid source row")
	}
}
func TestCollectionSchemaUnvalidatedAndDailyNeverReady(t *testing.T) {
	for _, kind := range []string{"schema", "unvalidated", "daily"} {
		t.Run(kind, func(t *testing.T) {
			b := collectionFixture()
			switch kind {
			case "schema":
				b.Tables[0].TemplateOnly = true
				b.Tables[0].Rows = nil
				validate(b)
			case "unvalidated":
				b.Status = "mapped"
				b.Canonical = nil
				b.Findings = nil
			case "daily":
				b.Tables[0].Grain = "daily"
				b.Tables[0].Mappings["date"] = "date"
				b.Tables[0].Rows[0].Values["date"] = "2026-09-01"
				b.Tables[0].Rows[0].Values["attendance_days"] = "1"
				validate(b)
			}
			collectionTestState(t, b)
			plan := collectionPlan(t, collectionSelection(b, "synthetic-combined"))
			if len(plan.Plan.PreserveConfirmed) != 0 || plan.Plan.Summary.DataReadyApplicable != 0 || len(plan.Plan.Decisions) == 0 {
				t.Fatal(kind, plan)
			}
		})
	}
}
func TestCollectionConflictingAuthorityAndUnitEvidence(t *testing.T) {
	for _, kind := range []string{"duplicate", "missing-unit-evidence", "scale"} {
		t.Run(kind, func(t *testing.T) {
			b := collectionFixture()
			switch kind {
			case "duplicate":
				copy := b.Tables[0]
				copy.ID = "other-source"
				b.Tables = append(b.Tables, copy)
			case "missing-unit-evidence":
				b.Tables[0].SourceKind = "xlsx"
			case "scale":
				b.Tables[0].Rows[0].Values["money_scale"] = "3"
			}
			validate(b)
			collectionTestState(t, b)
			plan := collectionPlan(t, collectionSelection(b, "synthetic-payroll"))
			for _, key := range plan.Plan.PreserveConfirmed {
				if key.FieldID == "gross_wages" {
					t.Fatal("confirmed unqualified wage", kind)
				}
			}
		})
	}
}

func TestCollectionOtherRecordAggregateFailurePreservesValidFields(t *testing.T) {
	b := collectionFixture()
	table := &b.Tables[0]
	table.Headers = append(table.Headers, "leave_days")
	table.Mappings["leave_days"] = "leave_days"
	table.Rows[0].Values["leave_days"] = "0"
	other := map[string]string{}
	for k, v := range table.Rows[0].Values {
		other[k] = v
	}
	other["employee_id"] = "synthetic-2"
	other["attendance_days"] = "30"
	other["leave_days"] = "5"
	table.Rows = append(table.Rows, Row{3, other})
	validate(b)
	collectionTestState(t, b)
	plan := collectionPlan(t, collectionSelection(b, "synthetic-combined"))
	if len(plan.Plan.Gaps) != 2 {
		t.Fatalf("other record invalidated confirmed fields: %+v", plan.Plan.Gaps)
	}
	for _, gap := range plan.Plan.Gaps {
		for _, record := range plan.Records {
			if record.RecordKey == gap.Key.RecordKey && record.Sources[0].Row != 3 {
				t.Fatal("valid record was requested again", gap)
			}
		}
	}
}

func TestCollectionMixedGrainSourceConflictNeverConfirmsMonthlyWage(t *testing.T) {
	b := collectionFixture()
	daily := fixture("200.00", "daily").Tables[0]
	daily.ID = "daily-conflicting"
	daily.Mappings["date"] = "date"
	daily.Rows[0].Values["date"] = "2026-09-01"
	b.Tables = append(b.Tables, daily)
	validate(b)
	collectionTestState(t, b)
	plan := collectionPlan(t, collectionSelection(b, "synthetic-payroll"))
	for _, key := range plan.Plan.PreserveConfirmed {
		if key.FieldID == "gross_wages" {
			t.Fatal("overlapping source authority was hidden by later-row finding")
		}
	}
}
func TestCollectionBoundedPopulationScale(t *testing.T) {
	b := collectionFixture()
	original := b.Tables[0].Rows[0]
	b.Tables[0].Rows = nil
	for n := 0; n < 5000; n++ {
		values := map[string]string{}
		for key, value := range original.Values {
			values[key] = value
		}
		values["employee_id"] = fmt.Sprintf("synthetic-%05d", n)
		b.Tables[0].Rows = append(b.Tables[0].Rows, Row{n + 2, values})
	}
	validate(b)
	started := time.Now()
	result, err := buildCollectionResponse(b.ClientID, collectionSelection(b, "synthetic-combined"), b)
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Records) != 5000 || len(result.Plan.Gaps) != 5000 || len(result.Plan.PreserveConfirmed) != 40000 {
		t.Fatal("bounded planning lost records", len(result.Records), len(result.Plan.Gaps), len(result.Plan.PreserveConfirmed))
	}
	t.Logf("5000 source rows planned in %s without per-field population scans", time.Since(started))
}

func TestCollectionOtherGrainValueIsNotAnEditableMissingMonthlyValue(t *testing.T) {
	b := collectionFixture()
	b.Tables[0].Rows[0].Values["gross_wages"] = ""
	daily := fixture("200.00", "daily").Tables[0]
	daily.ID = "daily-existing"
	daily.Mappings["date"] = "date"
	daily.Rows[0].Values["date"] = "2026-09-01"
	b.Tables = append(b.Tables, daily)
	validate(b)
	collectionTestState(t, b)
	plan := collectionPlan(t, collectionSelection(b, "synthetic-payroll"))
	found := false
	for _, gap := range plan.Plan.Gaps {
		if gap.Key.FieldID == "gross_wages" {
			found = true
			if gap.State != cp.Unverified {
				t.Fatalf("existing other-grain value became %s, want unverified", gap.State)
			}
		}
	}
	if !found {
		t.Fatal("other-grain authority disappeared from unresolved requests")
	}
}
