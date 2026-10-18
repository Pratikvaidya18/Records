package main

import (
	"encoding/json"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func collectionFillRequest(t *testing.T, b *Batch, fields map[string]string) collectionResponseRequest {
	t.Helper()
	public := collectionSelection(b, "synthetic-combined")
	plan := collectionPlan(t, public)
	public.ExpectedSnapshotID = plan.Plan.SnapshotID
	updates := []collectionUpdate{}
	for field, value := range fields {
		updates = append(updates, collectionUpdate{plan.Records[0].RecordKey, field, value})
	}
	return collectionResponseRequest{public, updates}
}
func collectionApply(t *testing.T, b *Batch, req collectionResponseRequest) *httptest.ResponseRecorder {
	t.Helper()
	return collectionCall(t, "/api/collection/responses", b.ClientID, req)
}
func TestCollectionResponseFillOnlyWithLineageAndIdempotency(t *testing.T) {
	b := collectionFixture()
	collectionTestState(t, b)
	rawTables, _ := json.Marshal(b.Tables)
	req := collectionFillRequest(t, b, map[string]string{"leave_days": " 0.0 "})
	raw, _ := json.MarshalIndent(req, "", "  ")
	w := httptest.NewRecorder()
	handler(w, httptest.NewRequest("POST", "/api/collection/responses?client_id="+b.ClientID, strings.NewReader(string(raw))))
	if w.Code != 201 {
		t.Fatalf("apply %d %s", w.Code, w.Body.String())
	}
	current := store.Batches[b.ID]
	if current.Revision != b.Revision+1 || current.ValidationVersion != b.ValidationVersion+1 || current.Canonical[0].ExactValues["leave_days"] != "0.000000" {
		t.Fatal("not validated/committed", current)
	}
	afterTables, _ := json.Marshal(current.Tables)
	if string(rawTables) != string(afterTables) {
		t.Fatal("original tables mutated")
	}
	receipt := current.CollectionResponses[0]
	if string(receipt.RawRequest) != string(raw) || receipt.RawSHA256 != hash(raw) || receipt.Values[0].Value != " 0.0 " {
		t.Fatal("raw response evidence lost", receipt)
	}
	found := false
	for _, source := range current.Canonical[0].Sources {
		found = found || strings.Contains(source, "collection-response:"+receipt.ID)
	}
	if !found {
		t.Fatal("supplemental lineage lost")
	}
	plan := collectionPlan(t, collectionSelection(current, "synthetic-combined"))
	if len(plan.Plan.Gaps) != 0 || plan.Plan.Summary.DataReadyApplicable != 3 {
		t.Fatal("not recomputed", plan.Plan)
	}
	before, _ := json.Marshal(store)
	// Simulate process reload to verify exact request bytes and replay survive JSON persistence.
	disk, err := os.ReadFile(filepath.Join(dataDir, "store.json"))
	if err != nil {
		t.Fatal(err)
	}
	var reloaded Store
	if err = json.Unmarshal(disk, &reloaded); err != nil {
		t.Fatal(err)
	}
	store = reloaded
	retry := collectionApply(t, b, req)
	if retry.Code != 200 || !strings.Contains(retry.Body.String(), `"duplicate":true`) {
		t.Fatal("retry not idempotent", retry.Code, retry.Body.String())
	}
	after, _ := json.Marshal(store)
	if string(before) != string(after) {
		t.Fatal("retry mutated state")
	}
}
func TestCollectionResponseMappedBlankFilledWithoutRawOverwrite(t *testing.T) {
	b := collectionFixture()
	table := &b.Tables[0]
	table.Headers = append(table.Headers, "leave_days")
	table.Mappings["leave_days"] = "leave_days"
	table.Rows[0].Values["leave_days"] = ""
	validate(b)
	collectionTestState(t, b)
	req := collectionFillRequest(t, b, map[string]string{"leave_days": "1.5"})
	w := collectionApply(t, b, req)
	if w.Code != 201 {
		t.Fatal(w.Code, w.Body.String())
	}
	current := store.Batches[b.ID]
	if current.Tables[0].Rows[0].Values["leave_days"] != "" || current.Canonical[0].ExactValues["leave_days"] != "1.500000" {
		t.Fatal("source or exact value changed")
	}
	for _, f := range current.Findings {
		if f.Code == "MISSING_VALUE" && f.Field == "leave_days" {
			t.Fatal("blank-source missing error not composed with supplemental evidence", f)
		}
	}
}
func TestCollectionResponseAtomicRejections(t *testing.T) {
	for _, scenario := range []string{"confirmed", "unknown-field", "cross-record", "identity", "invalid-number", "out-of-range", "duplicate", "blank", "numeric-json", "stale-revision", "stale-validation", "stale-snapshot", "wrong-period"} {
		t.Run(scenario, func(t *testing.T) {
			b := collectionFixture()
			collectionTestState(t, b)
			req := collectionFillRequest(t, b, map[string]string{"leave_days": "1"})
			expected := 422
			switch scenario {
			case "confirmed":
				req.Updates[0].FieldID = "gross_wages"
			case "unknown-field":
				req.Updates[0].FieldID = "invented-legal-field"
			case "cross-record":
				req.Updates[0].RecordKey = "different-record"
			case "identity":
				req.Updates[0].FieldID = "employee_id"
			case "invalid-number":
				req.Updates[0].Value = "1e2"
			case "out-of-range":
				req.Updates[0].Value = "29"
			case "duplicate":
				req.Updates = append(req.Updates, req.Updates[0])
				expected = 400
			case "blank":
				req.Updates[0].Value = " "
			case "numeric-json":
				expected = 400
			case "stale-revision":
				n := 0
				req.ExpectedRevision = &n
				expected = 409
			case "stale-validation":
				n := 0
				req.ExpectedValidationVersion = &n
				expected = 409
			case "stale-snapshot":
				req.ExpectedSnapshotID = "stale"
				expected = 409
			case "wrong-period":
				req.Period = "2026-10"
				expected = 409
			}
			before, _ := json.Marshal(store)
			var w *httptest.ResponseRecorder
			if scenario == "numeric-json" {
				raw, _ := json.Marshal(req)
				body := strings.Replace(string(raw), `"value":"1"`, `"value":1`, 1)
				w = httptest.NewRecorder()
				handler(w, httptest.NewRequest("POST", "/api/collection/responses?client_id="+b.ClientID, strings.NewReader(body)))
			} else {
				w = collectionApply(t, b, req)
			}
			if w.Code != expected {
				t.Fatalf("%s %d %s", scenario, w.Code, w.Body.String())
			}
			after, _ := json.Marshal(store)
			if string(before) != string(after) {
				t.Fatal("failed response mutated state")
			}
		})
	}
}
func TestCollectionResponseMultipleFieldsAllOrNothing(t *testing.T) {
	b := collectionFixture()
	delete(b.Tables[0].Rows[0].Values, "employee_name")
	validate(b)
	collectionTestState(t, b)
	req := collectionFillRequest(t, b, map[string]string{"employee_name": "Reviewed Synthetic Name", "leave_days": "99"})
	before, _ := json.Marshal(store)
	if w := collectionApply(t, b, req); w.Code != 422 {
		t.Fatal(w.Code, w.Body.String())
	}
	after, _ := json.Marshal(store)
	if string(before) != string(after) {
		t.Fatal("valid half committed")
	}
	for i := range req.Updates {
		if req.Updates[i].FieldID == "leave_days" {
			req.Updates[i].Value = "0"
		}
	}
	if w := collectionApply(t, b, req); w.Code != 201 {
		t.Fatal(w.Code, w.Body.String())
	}
	if store.Batches[b.ID].Canonical[0].EmployeeName != "Reviewed Synthetic Name" {
		t.Fatal("name not composed")
	}
}
func TestCollectionResponseMultiSourceOrInvalidAuthorityRejected(t *testing.T) {
	for _, kind := range []string{"multiple", "invalid-value", "identity-missing"} {
		t.Run(kind, func(t *testing.T) {
			b := collectionFixture()
			switch kind {
			case "multiple":
				other := Table{ID: "identity-only", Approved: true, Grain: "monthly", Headers: []string{"employee_id", "establishment"}, Mappings: map[string]string{"employee_id": "employee_id", "establishment": "establishment"}, Rows: []Row{{2, map[string]string{"employee_id": "synthetic-1", "establishment": "demo-site"}}}}
				b.Tables = append(b.Tables, other)
			case "invalid-value":
				b.Tables[0].Mappings["leave_days"] = "leave_days"
				b.Tables[0].Rows[0].Values["leave_days"] = "invalid"
			case "identity-missing":
				b.Tables[0].Rows[0].Values["employee_id"] = ""
			}
			validate(b)
			collectionTestState(t, b)
			req := collectionFillRequest(t, b, map[string]string{"leave_days": "0"})
			if w := collectionApply(t, b, req); w.Code != 422 {
				t.Fatal(kind, w.Code, w.Body.String())
			}
			if len(b.CollectionResponses) != 0 {
				t.Fatal("invalid authority saved")
			}
		})
	}
}
func TestCollectionResponsePersistenceFailureRollsBack(t *testing.T) {
	b := collectionFixture()
	collectionTestState(t, b)
	req := collectionFillRequest(t, b, map[string]string{"leave_days": "0"})
	before, _ := json.Marshal(store)
	blocker := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(blocker, []byte("not a directory"), 0600); err != nil {
		t.Fatal(err)
	}
	dataDir = blocker
	w := collectionApply(t, b, req)
	if w.Code != 500 {
		t.Fatal(w.Code, w.Body.String())
	}
	after, _ := json.Marshal(store)
	if string(before) != string(after) {
		t.Fatal("uncommitted supplement leaked")
	}
	dataDir = t.TempDir()
	if w := collectionApply(t, b, req); w.Code != 201 {
		t.Fatal("authorized exact retry after repair", w.Code, w.Body.String())
	}
}
func TestCollectionResponseChangedSourceAndCorruptEvidenceFailClosed(t *testing.T) {
	for _, kind := range []string{"mapping", "raw-evidence", "value"} {
		t.Run(kind, func(t *testing.T) {
			b := collectionFixture()
			collectionTestState(t, b)
			req := collectionFillRequest(t, b, map[string]string{"leave_days": "0"})
			if w := collectionApply(t, b, req); w.Code != 201 {
				t.Fatal(w.Code, w.Body.String())
			}
			current := store.Batches[b.ID]
			// Data preview uses no document renderer; establish a cached preview first.
			w := httptest.NewRecorder()
			handler(w, httptest.NewRequest("POST", "/api/batches/"+b.ID+"/preview?client_id="+b.ClientID, strings.NewReader(`{"acknowledge_warnings":true}`)))
			if w.Code != 200 {
				t.Fatal(w.Code, w.Body.String())
			}
			switch kind {
			case "mapping":
				current.Tables[0].Mappings["employee_name"] = ""
			case "raw-evidence":
				current.CollectionResponses[0].RawRequest[0] = '!'
			case "value":
				current.CollectionResponses[0].Values[0].Value = "5"
			}
			if _, err := collectionSupplementIndex(current); err == nil {
				t.Fatal("corrupt binding accepted")
			}
			for _, path := range []string{"preview", "export.csv"} {
				method := "GET"
				if path == "preview" {
					method = "POST"
				}
				w = httptest.NewRecorder()
				handler(w, httptest.NewRequest(method, "/api/batches/"+b.ID+"/"+path+"?client_id="+b.ClientID, strings.NewReader(`{"acknowledge_warnings":true}`)))
				if w.Code != 409 {
					t.Fatal("cached route bypassed integrity", path, w.Code)
				}
			}
			validate(current)
			if current.Status != "blocked" || len(current.Canonical) != 0 || current.Findings[0].Code != "SUPPLEMENT_EVIDENCE_REVIEW" {
				t.Fatal("invalid evidence used by validation")
			}
		})
	}
}
func TestCollectionResponseManifestPinsSupplementWithoutRendering(t *testing.T) {
	b := collectionFixture()
	collectionTestState(t, b)
	req := collectionFillRequest(t, b, map[string]string{"leave_days": "0"})
	if w := collectionApply(t, b, req); w.Code != 201 {
		t.Fatal(w.Code, w.Body.String())
	}
	current := store.Batches[b.ID]
	raw, _, err := preparationManifest(current, preparationRequest{TemplateID: "data-quality-summary-v2", Scope: map[string]string{}, Ack: true}, "synthetic-test", "source-review")
	if err != nil || !strings.Contains(string(raw), `"collection_responses"`) || !strings.Contains(string(raw), current.CollectionResponses[0].ContentHash) {
		t.Fatal("manifest lost supplemental evidence", err)
	}
}

func TestCollectionResponseSparseRowsAndRepeatedSupplements(t *testing.T) {
	b := collectionFixture()
	second := map[string]string{}
	for key, value := range b.Tables[0].Rows[0].Values {
		second[key] = value
	}
	second["employee_id"] = "synthetic-2"
	b.Tables[0].Rows = append(b.Tables[0].Rows, Row{3, second})
	validate(b)
	collectionTestState(t, b)
	public := collectionSelection(b, "synthetic-combined")
	plan := collectionPlan(t, public)
	public.ExpectedSnapshotID = plan.Plan.SnapshotID
	req := collectionResponseRequest{public, []collectionUpdate{{plan.Records[0].RecordKey, "leave_days", "1"}}}
	if w := collectionApply(t, b, req); w.Code != 201 {
		t.Fatal(w.Code, w.Body.String())
	}
	current := store.Batches[b.ID]
	next := collectionPlan(t, collectionSelection(current, "synthetic-combined"))
	if len(next.Plan.Gaps) != 1 || next.Plan.Gaps[0].Key.RecordKey == req.Updates[0].RecordKey {
		t.Fatal("other missing row overwritten or invented", next.Plan.Gaps)
	}
	public = collectionSelection(current, "synthetic-combined")
	public.ExpectedSnapshotID = next.Plan.SnapshotID
	secondRequest := collectionResponseRequest{public, []collectionUpdate{{next.Plan.Gaps[0].Key.RecordKey, "leave_days", "2"}}}
	if w := collectionApply(t, current, secondRequest); w.Code != 201 {
		t.Fatal(w.Code, w.Body.String())
	}
	current = store.Batches[b.ID]
	if len(current.CollectionResponses) != 2 || len(collectionPlan(t, collectionSelection(current, "synthetic-combined")).Plan.Gaps) != 0 {
		t.Fatal("repeat missing response not composed")
	}
	if len(current.Tables[0].Headers) != len(b.Tables[0].Headers) || current.Tables[0].Rows[0].Values["leave_days"] != "" || current.Tables[0].Rows[1].Values["leave_days"] != "" {
		t.Fatal("raw data changed")
	}
}
func TestCollectionResponseMonetaryDependencyIsAtomic(t *testing.T) {
	b := collectionFixture()
	b.Tables[0].Rows[0].Values["gross_wages"] = ""
	b.Tables[0].Rows[0].Values["currency"] = ""
	b.Tables[0].Rows[0].Values["money_scale"] = ""
	validate(b)
	collectionTestState(t, b)
	req := collectionFillRequest(t, b, map[string]string{"gross_wages": "9007199254.99"})
	if w := collectionApply(t, b, req); w.Code != 422 {
		t.Fatal("undeclared currency passed", w.Code, w.Body.String())
	}
	req = collectionFillRequest(t, b, map[string]string{"gross_wages": "9007199254.99", "currency": "INR", "money_scale": "2"})
	if w := collectionApply(t, b, req); w.Code != 201 {
		t.Fatal(w.Code, w.Body.String())
	}
	current := store.Batches[b.ID]
	if current.Canonical[0].ExactValues["gross_wages"] != "9007199254.99" || current.Canonical[0].Currency != "INR" {
		t.Fatal("exact money or own-source declaration lost")
	}
}
func TestCollectionResponseCrossClientAndAuthorityClaimsRejected(t *testing.T) {
	b := collectionFixture()
	collectionTestState(t, b)
	req := collectionFillRequest(t, b, map[string]string{"leave_days": "0"})
	before, _ := json.Marshal(store)
	if w := collectionCall(t, "/api/collection/responses", "other-client", req); w.Code != 404 {
		t.Fatal(w.Code, w.Body.String())
	}
	raw, _ := json.Marshal(req)
	injected := strings.TrimSuffix(string(raw), "}") + `,"qualified":true}`
	w := httptest.NewRecorder()
	handler(w, httptest.NewRequest("POST", "/api/collection/responses?client_id="+b.ClientID, strings.NewReader(injected)))
	if w.Code != 400 {
		t.Fatal(w.Code, w.Body.String())
	}
	after, _ := json.Marshal(store)
	if string(before) != string(after) {
		t.Fatal("unauthorized mutation")
	}
}

func TestCollectionResponseIdentityScopeIsBoundToEvidence(t *testing.T) {
	for _, field := range []string{"batch", "client", "period"} {
		t.Run(field, func(t *testing.T) {
			b := collectionFixture()
			collectionTestState(t, b)
			req := collectionFillRequest(t, b, map[string]string{"leave_days": "0"})
			if w := collectionApply(t, b, req); w.Code != 201 {
				t.Fatal(w.Code, w.Body.String())
			}
			current := store.Batches[b.ID]
			switch field {
			case "batch":
				current.ID = "another-batch"
			case "client":
				current.ClientID = "another-client"
			case "period":
				current.Period = "2026-10"
			}
			if _, err := collectionSupplementIndex(current); err == nil {
				t.Fatal("old supplemental value crossed immutable scope", field)
			}
			validate(current)
			if len(current.Canonical) != 0 || current.Status != "blocked" {
				t.Fatal("scope drift reused value")
			}
		})
	}
}
