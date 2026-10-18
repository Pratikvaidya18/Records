package main

import (
	"bytes"
	"encoding/json"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

func namedInt(v int) *int { return &v }
func namedTestTable() Table {
	t := profileTestTable("Employee ID", "Site", "Gross")
	t.SourceKind = "csv"
	t.SourceSelectionFingerprint = "selection-one"
	t.Rows = []Row{{RowNumber: 2, Values: map[string]string{"C001": "PRIVATE-EMPLOYEE", "C002": "PRIVATE-SITE", "C003": "923456.78"}}}
	return t
}
func namedCreate(t *testing.T, table Table, name string) (NamedTemplateStore, NamedTemplateReference) {
	t.Helper()
	plan, err := prepareNamedTemplateCommit("client-a", "batch-a", 2, []NamedTemplateInput{{Table: table, Action: &NamedTemplateAction{Mode: "save_as_new", DisplayName: name}}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	return plan.Store, *plan.Results[table.ID].Saved
}
func namedBytes(t *testing.T, v any) []byte {
	t.Helper()
	b, e := json.Marshal(v)
	if e != nil {
		t.Fatal(e)
	}
	return b
}
func namedErrorCode(t *testing.T, err error, want string) {
	t.Helper()
	e, ok := err.(*namedTemplateError)
	if !ok || e.code != want {
		t.Fatalf("got %v, want %s", err, want)
	}
}

func TestNamedTemplateIndependentIdentityAndDuplicateNames(t *testing.T) {
	table := namedTestTable()
	templates, ref := namedCreate(t, table, "Payroll import")
	plan, err := prepareNamedTemplateCommit("client-a", "batch-b", 3, []NamedTemplateInput{{Table: table, Action: &NamedTemplateAction{Mode: "save_as_new", DisplayName: "Payroll import"}}}, templates)
	if err != nil {
		t.Fatal(err)
	}
	other := *plan.Results[table.ID].Saved
	if ref.ID == other.ID || len(plan.Store) != 2 || other.Version != 1 || len(templates) != 1 {
		t.Fatal("same display name or headers became identity")
	}
	table.Mappings["C003"] = "basic_wages"
	update, err := prepareNamedTemplateCommit("client-a", "batch-c", 4, []NamedTemplateInput{{Table: table, Action: &NamedTemplateAction{Mode: "update_existing", TemplateID: ref.ID, ExpectedTemplateVersion: namedInt(1), DisplayName: "Renamed payroll"}}}, plan.Store)
	if err != nil {
		t.Fatal(err)
	}
	if update.Results[table.ID].Saved.ID != ref.ID || len(update.Store[ref.ID]) != 2 || len(update.Store[other.ID]) != 1 || update.Store[ref.ID][0].DisplayName != "Payroll import" || update.Store[ref.ID][1].DisplayName != "Renamed payroll" {
		t.Fatal("rename changed identity or other source template")
	}
}

func TestNamedTemplateHistoryIsolationAndNoSamples(t *testing.T) {
	table := namedTestTable()
	templates, ref := namedCreate(t, table, "Payroll")
	before := namedBytes(t, templates)
	if bytes.Contains(before, []byte("PRIVATE-")) || bytes.Contains(before, []byte("923456.78")) {
		t.Fatal("source rows leaked into reusable rules")
	}
	table.SourceColumns[0].Label = "Changed"
	table.Mappings["C003"] = "leave_days"
	if !bytes.Equal(before, namedBytes(t, templates)) {
		t.Fatal("saved rules alias mutable source")
	}
	head, err := namedTemplateHead(templates, "client-a", ref.ID)
	if err != nil {
		t.Fatal(err)
	}
	head.Bindings[0].Label = "Also changed"
	if !bytes.Equal(before, namedBytes(t, templates)) {
		t.Fatal("read response aliases immutable history")
	}
	copyPlan, err := prepareNamedTemplateCommit("client-a", "batch-a", 2, []NamedTemplateInput{{Table: namedTestTable()}}, templates)
	if err != nil {
		t.Fatal(err)
	}
	copyPlan.Store[ref.ID][0].Bindings[0].Label = "candidate changed"
	if !bytes.Equal(before, namedBytes(t, templates)) {
		t.Fatal("candidate plan aliases original history")
	}
}

func TestNamedTemplateReuseDraftEditsAndNoTemplateUpdate(t *testing.T) {
	table := namedTestTable()
	templates, ref := namedCreate(t, table, "Payroll")
	before := namedBytes(t, templates)
	next := profileTestTable("Gross", "Employee ID", "Site")
	next.SourceKind = "csv"
	next.SourceSelectionFingerprint = "new-selection"
	next.Mappings = map[string]string{}
	next.Grain = ""
	p, _ := namedTemplateHead(templates, "client-a", ref.ID)
	comparison := compareNamedTemplate(p, next)
	if !comparison.Compatible || !comparison.ReviewRequired || comparison.Mappings["C001"] != "gross_wages" || len(next.Mappings) != 0 || next.Approved || next.Grain != "" {
		t.Fatal("reordered reuse activated source or lost semantic binding")
	}
	next.Mappings = comparison.Mappings
	next.Mappings["C001"] = "basic_wages"
	next.Grain = "daily"
	plan, err := prepareNamedTemplateCommit("client-a", "batch-next", 6, []NamedTemplateInput{{Table: next, Reference: &ref, Action: &NamedTemplateAction{Mode: "none"}}}, templates)
	if err != nil {
		t.Fatal(err)
	}
	if plan.Results[next.ID].Origin == nil || *plan.Results[next.ID].Origin != ref || plan.Results[next.ID].Saved != nil || !bytes.Equal(before, namedBytes(t, plan.Store)) {
		t.Fatal("per-run edits unexpectedly updated template")
	}
}

func TestNamedTemplateStaleAndCrossClientReferencesFail(t *testing.T) {
	table := namedTestTable()
	templates, ref := namedCreate(t, table, "Payroll")
	for _, client := range []string{"client-b", "CLIENT-A"} {
		_, err := prepareNamedTemplateCommit(client, "batch-b", 2, []NamedTemplateInput{{Table: table, Reference: &ref}}, templates)
		namedErrorCode(t, err, "TEMPLATE_NOT_FOUND")
		_, _, err = restoreNamedTemplate(templates, client, ref.ID, namedInt(1), 1)
		namedErrorCode(t, err, "TEMPLATE_NOT_FOUND")
	}
	plan, err := prepareNamedTemplateCommit("client-a", "batch-b", 3, []NamedTemplateInput{{Table: table, Action: &NamedTemplateAction{Mode: "update_existing", TemplateID: ref.ID, ExpectedTemplateVersion: namedInt(1), DisplayName: "Payroll"}}}, templates)
	if err != nil {
		t.Fatal(err)
	}
	_, err = prepareNamedTemplateCommit("client-a", "batch-c", 4, []NamedTemplateInput{{Table: table, Reference: &ref}}, plan.Store)
	namedErrorCode(t, err, "STALE_TEMPLATE_VERSION")
	for _, expected := range []*int{nil, namedInt(1), namedInt(3)} {
		_, err = prepareNamedTemplateCommit("client-a", "batch-c", 4, []NamedTemplateInput{{Table: table, Action: &NamedTemplateAction{Mode: "update_existing", TemplateID: ref.ID, ExpectedTemplateVersion: expected, DisplayName: "Payroll"}}}, plan.Store)
		namedErrorCode(t, err, "STALE_TEMPLATE_VERSION")
	}
}

func TestNamedTemplateChangedFormatsRequireExplicitReview(t *testing.T) {
	table := namedTestTable()
	templates, ref := namedCreate(t, table, "Payroll")
	changed := namedTestTable()
	changed.SourceColumns[2].Label = "Basic"
	changed.Mappings["C003"] = "basic_wages"
	p, _ := namedTemplateHead(templates, "client-a", ref.ID)
	c := compareNamedTemplate(p, changed)
	if c.Compatible || c.Mappings != nil || len(c.AddedHeaders) != 1 || c.AddedHeaders[0] != "Basic" || len(c.MissingHeaders) != 1 || c.MissingHeaders[0] != "Gross" {
		t.Fatalf("missing explicit source diff: %+v", c)
	}
	action := &NamedTemplateAction{Mode: "update_existing", TemplateID: ref.ID, ExpectedTemplateVersion: namedInt(1), DisplayName: "Payroll"}
	_, err := prepareNamedTemplateCommit("client-a", "batch-b", 3, []NamedTemplateInput{{Table: changed, Action: action}}, templates)
	namedErrorCode(t, err, "TEMPLATE_FORMAT_REVIEW_REQUIRED")
	_, err = prepareNamedTemplateCommit("client-a", "batch-b", 3, []NamedTemplateInput{{Table: changed, Reference: &ref}}, templates)
	namedErrorCode(t, err, "TEMPLATE_FORMAT_CHANGED")
	action.ReviewChangedFormat = true
	plan, err := prepareNamedTemplateCommit("client-a", "batch-b", 3, []NamedTemplateInput{{Table: changed, Action: action}}, templates)
	if err != nil {
		t.Fatal(err)
	}
	if plan.Store[ref.ID][0].Bindings[2].Label != "Gross" || plan.Store[ref.ID][1].Bindings[2].Label != "Basic" {
		t.Fatal("format update rewrote old schema")
	}
	for _, kind := range []string{"units", "mode", "kind", "policy"} {
		t.Run(kind, func(t *testing.T) {
			p, _ := namedTemplateHead(templates, "client-a", ref.ID)
			source := namedTestTable()
			switch kind {
			case "units":
				p.UnitFingerprint = "other"
			case "mode":
				source.SourceSelection = &HeaderSelection{HeaderMode: "multi"}
			case "kind":
				source.SourceKind = "xlsx"
			case "policy":
				p.NumericPolicy = "old"
			}
			c := compareNamedTemplate(p, source)
			if c.Compatible || c.Mappings != nil {
				t.Fatal("changed evidence reused")
			}
		})
	}
}

func TestNamedTemplateAmbiguityUnreviewedTargetsAndNames(t *testing.T) {
	for _, variant := range []string{"duplicate", "blank", "headerless", "unassigned", "unknown-key", "unknown-target", "duplicate-target", "invalid-grain"} {
		t.Run(variant, func(t *testing.T) {
			table := namedTestTable()
			switch variant {
			case "duplicate":
				table.SourceColumns[1].Label = "employee id"
			case "blank":
				table.SourceColumns[0].Label = " "
			case "headerless":
				table.SourceSelection = &HeaderSelection{HeaderMode: "none"}
			case "unassigned":
				delete(table.Mappings, "C003")
			case "unknown-key":
				table.Mappings["OTHER"] = ""
			case "unknown-target":
				table.Mappings["C003"] = "not-supported"
			case "duplicate-target":
				table.Mappings["C003"] = "employee_id"
			case "invalid-grain":
				table.Grain = ""
			}
			_, err := prepareNamedTemplateCommit("client-a", "batch-a", 2, []NamedTemplateInput{{Table: table, Action: &NamedTemplateAction{Mode: "save_as_new", DisplayName: "Payroll"}}}, nil)
			if err == nil {
				t.Fatal("invalid reviewed rules accepted")
			}
		})
	}
	for _, name := range []string{" ", strings.Repeat("x", 121), "Name\nNew"} {
		_, err := namedTemplateName(name)
		namedErrorCode(t, err, "INVALID_TEMPLATE_NAME")
	}
}

func TestNamedTemplateMultiTablePreflightAtomicity(t *testing.T) {
	table := namedTestTable()
	templates, ref := namedCreate(t, table, "Payroll")
	before := namedBytes(t, templates)
	other := namedTestTable()
	other.ID = "second-table"
	inputs := []NamedTemplateInput{{Table: table, Action: &NamedTemplateAction{Mode: "save_as_new", DisplayName: "New"}}, {Table: other, Reference: &NamedTemplateReference{ID: ref.ID, Version: 99}}}
	_, err := prepareNamedTemplateCommit("client-a", "batch-b", 3, inputs, templates)
	namedErrorCode(t, err, "STALE_TEMPLATE_VERSION")
	if !bytes.Equal(before, namedBytes(t, templates)) {
		t.Fatal("late failure partially saved earlier template")
	}
	a := &NamedTemplateAction{Mode: "update_existing", TemplateID: ref.ID, ExpectedTemplateVersion: namedInt(1), DisplayName: "Payroll"}
	_, err = prepareNamedTemplateCommit("client-a", "batch-b", 3, []NamedTemplateInput{{Table: table, Action: a}, {Table: other, Action: a}}, templates)
	namedErrorCode(t, err, "DUPLICATE_TEMPLATE_UPDATE")
	if !bytes.Equal(before, namedBytes(t, templates)) {
		t.Fatal("double update mutated original")
	}
}

func TestNamedTemplateRestoreAppendsAndCAS(t *testing.T) {
	table := namedTestTable()
	templates, ref := namedCreate(t, table, "Original")
	table.Mappings["C003"] = "basic_wages"
	plan, err := prepareNamedTemplateCommit("client-a", "batch-b", 3, []NamedTemplateInput{{Table: table, Action: &NamedTemplateAction{Mode: "update_existing", TemplateID: ref.ID, ExpectedTemplateVersion: namedInt(1), DisplayName: "Changed"}}}, templates)
	if err != nil {
		t.Fatal(err)
	}
	before := namedBytes(t, plan.Store)
	next, restored, err := restoreNamedTemplate(plan.Store, "client-a", ref.ID, namedInt(2), 1)
	if err != nil {
		t.Fatal(err)
	}
	if restored.Version != 3 || restored.ParentVersion != 2 || restored.RestoredFromVersion != 1 || restored.DisplayName != "Original" || restored.Bindings[2].Target != "gross_wages" || len(next[ref.ID]) != 3 {
		t.Fatal("restore did not append original rules with ancestry")
	}
	if !bytes.Equal(before, namedBytes(t, plan.Store)) || !bytes.Equal(before, namedBytes(t, NamedTemplateStore{ref.ID: next[ref.ID][:2]})) {
		t.Fatal("restore rewrote history")
	}
	_, _, err = restoreNamedTemplate(next, "client-a", ref.ID, namedInt(2), 1)
	namedErrorCode(t, err, "STALE_TEMPLATE_VERSION")
	_, _, err = restoreNamedTemplate(next, "client-a", ref.ID, namedInt(3), 99)
	namedErrorCode(t, err, "TEMPLATE_VERSION_NOT_FOUND")
}

func namedHTTP(t *testing.T, method, path string, payload any) *httptest.ResponseRecorder {
	t.Helper()
	var raw []byte
	if payload != nil {
		raw = namedBytes(t, payload)
	}
	w := httptest.NewRecorder()
	handler(w, httptest.NewRequest(method, path, bytes.NewReader(raw)))
	return w
}
func namedMappingPayload(b *Batch, action *NamedTemplateAction, reference *NamedTemplateReference) map[string]any {
	t := b.Tables[0]
	return map[string]any{"expected_revision": b.Revision, "save_profile": false, "tables": []any{map[string]any{"table_id": t.ID, "mappings": t.Mappings, "grain": t.Grain, "collapse_repeated_payroll": t.Collapse, "template_action": action, "template_reference": reference}}}
}
func namedHTTPFixture(t *testing.T) *Batch {
	t.Helper()
	setupIntake(t)
	table := namedTestTable()
	b := &Batch{ID: "named-batch", ClientID: "client-a", Revision: 1, Tables: []Table{table}, Status: "mapping_required"}
	store.Batches[b.ID] = b
	return b
}

func TestNamedTemplateHTTPPersistenceIsolationAndHistory(t *testing.T) {
	b := namedHTTPFixture(t)
	w := namedHTTP(t, "PUT", "/api/batches/"+b.ID+"/mapping?client_id=client-a", namedMappingPayload(b, &NamedTemplateAction{Mode: "save_as_new", DisplayName: "Payroll"}, nil))
	if w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	ref := *b.Tables[0].SavedTemplate
	if b.Revision != 2 || len(store.NamedTemplates) != 1 || len(store.Profiles) != 0 || len(store.MappingProfiles) != 0 || store.NamedTemplates[ref.ID][0].OriginRevision != 2 {
		t.Fatal("named save did not commit alone with batch revision")
	}
	raw, err := os.ReadFile(filepath.Join(dataDir, "store.json"))
	if err != nil {
		t.Fatal(err)
	}
	var reloaded Store
	if err = json.Unmarshal(raw, &reloaded); err != nil {
		t.Fatal(err)
	}
	if len(reloaded.NamedTemplates[ref.ID]) != 1 {
		t.Fatal("named history missing after reload")
	}
	w = namedHTTP(t, "GET", "/api/mapping-templates?client_id=client-b", nil)
	if w.Code != 200 || strings.Contains(w.Body.String(), ref.ID) || strings.Contains(w.Body.String(), "Payroll") {
		t.Fatal("cross-client list leak")
	}
	for _, suffix := range []string{"", "/review?client_id=client-b&batch_id=" + b.ID + "&table_id=" + b.Tables[0].ID} {
		path := "/api/mapping-templates/" + ref.ID + suffix
		if suffix == "" {
			path += "?client_id=client-b"
		}
		if w := namedHTTP(t, "GET", path, nil); w.Code != 404 {
			t.Fatal("cross-client read", w.Code, w.Body.String())
		}
	}
	w = namedHTTP(t, "GET", "/api/mapping-templates/"+ref.ID+"/review?client_id=client-a&batch_id="+b.ID+"&table_id="+b.Tables[0].ID, nil)
	if w.Code != 200 || !strings.Contains(w.Body.String(), `"compatible":true`) || strings.Contains(w.Body.String(), "PRIVATE-") {
		t.Fatal(w.Code, w.Body.String())
	}
	before := namedBytes(t, b)
	w = namedHTTP(t, "POST", "/api/mapping-templates/"+ref.ID+"/restore?client_id=client-a", map[string]any{"expected_template_version": 1, "source_version": 1})
	if w.Code != 201 || len(store.NamedTemplates[ref.ID]) != 2 || !bytes.Equal(before, namedBytes(t, b)) {
		t.Fatal("restore changed batch or did not append", w.Code, w.Body.String())
	}
	w = namedHTTP(t, "GET", "/api/mapping-templates/"+ref.ID+"?client_id=client-a", nil)
	if w.Code != 200 || !strings.Contains(w.Body.String(), `"current_version":2`) || !strings.Contains(w.Body.String(), `"restored_from_version":1`) {
		t.Fatal(w.Code, w.Body.String())
	}
}

func TestNamedTemplateHTTPCommitFailureRollsBackBatchAndTemplates(t *testing.T) {
	b := namedHTTPFixture(t)
	before := namedBytes(t, store)
	blocked := filepath.Join(dataDir, "blocked")
	if err := os.WriteFile(blocked, []byte("file"), 0600); err != nil {
		t.Fatal(err)
	}
	dataDir = blocked
	w := namedHTTP(t, "PUT", "/api/batches/"+b.ID+"/mapping?client_id=client-a", namedMappingPayload(b, &NamedTemplateAction{Mode: "save_as_new", DisplayName: "Payroll"}, nil))
	if w.Code != 500 || !bytes.Equal(before, namedBytes(t, store)) {
		t.Fatal("failed commit leaked batch/template mutation", w.Code, w.Body.String())
	}
}

func TestNamedTemplateHTTPConcurrentDifferentBatchUpdateCAS(t *testing.T) {
	b := namedHTTPFixture(t)
	w := namedHTTP(t, "PUT", "/api/batches/"+b.ID+"/mapping?client_id=client-a", namedMappingPayload(b, &NamedTemplateAction{Mode: "save_as_new", DisplayName: "Payroll"}, nil))
	if w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	ref := *b.Tables[0].SavedTemplate
	second := &Batch{ID: "other-batch", ClientID: b.ClientID, Revision: 1, Tables: []Table{namedTestTable()}, Status: "mapping_required"}
	store.Batches[second.ID] = second
	requests := [][]byte{namedBytes(t, namedMappingPayload(b, &NamedTemplateAction{Mode: "update_existing", TemplateID: ref.ID, ExpectedTemplateVersion: namedInt(1), DisplayName: "Updated A"}, nil)), namedBytes(t, namedMappingPayload(second, &NamedTemplateAction{Mode: "update_existing", TemplateID: ref.ID, ExpectedTemplateVersion: namedInt(1), DisplayName: "Updated B"}, nil))}
	ids := []string{b.ID, second.ID}
	start := make(chan struct{})
	codes := make(chan int, 2)
	var wg sync.WaitGroup
	for i := range requests {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			<-start
			w := httptest.NewRecorder()
			handler(w, httptest.NewRequest("PUT", "/api/batches/"+ids[i]+"/mapping?client_id=client-a", bytes.NewReader(requests[i])))
			codes <- w.Code
		}(i)
	}
	close(start)
	wg.Wait()
	close(codes)
	counts := map[int]int{}
	for code := range codes {
		counts[code]++
	}
	if counts[200] != 1 || counts[409] != 1 || len(store.NamedTemplates[ref.ID]) != 2 || store.Batches[b.ID].Revision+store.Batches[second.ID].Revision != 4 {
		t.Fatal("cross-batch template CAS failed", counts)
	}
}

func TestNamedTemplateHTTPSchemaOnlySaveDoesNotApprove(t *testing.T) {
	b := namedHTTPFixture(t)
	b.Tables[0].TemplateOnly = true
	b.Tables[0].Rows = nil
	b.Tables[0].Grain = ""
	b.Status = "template_review_required"
	before := namedBytes(t, b)
	payload := map[string]any{"batch_id": b.ID, "table_id": b.Tables[0].ID, "expected_revision": b.Revision, "source_selection_fingerprint": b.Tables[0].SourceSelectionFingerprint, "mappings": b.Tables[0].Mappings, "grain": "", "review_confirmed": true, "template_action": map[string]any{"mode": "save_as_new", "display_name": "Schema reference"}}
	w := namedHTTP(t, "POST", "/api/mapping-templates/from-source?client_id=client-a", payload)
	if w.Code != 201 || !bytes.Equal(before, namedBytes(t, b)) || len(store.NamedTemplates) != 1 {
		t.Fatal("schema save changed data approval", w.Code, w.Body.String())
	}
	for _, versions := range store.NamedTemplates {
		if !versions[0].SchemaOnly || versions[0].Grain != "" {
			t.Fatal("schema save invented row frequency")
		}
	}
	payload["expected_revision"] = 0
	if w := namedHTTP(t, "POST", "/api/mapping-templates/from-source?client_id=client-a", payload); w.Code != 409 || len(store.NamedTemplates) != 1 {
		t.Fatal("schema save ignored stale batch", w.Code)
	}
	payload["expected_revision"] = 1
	payload["source_selection_fingerprint"] = "other"
	if w := namedHTTP(t, "POST", "/api/mapping-templates/from-source?client_id=client-a", payload); w.Code != 409 {
		t.Fatal("schema save ignored source selection", w.Code)
	}
}

func TestNamedTemplateHTTPRestoreFailureAndForeignSourceIsolation(t *testing.T) {
	b := namedHTTPFixture(t)
	w := namedHTTP(t, "PUT", "/api/batches/"+b.ID+"/mapping?client_id=client-a", namedMappingPayload(b, &NamedTemplateAction{Mode: "save_as_new", DisplayName: "Payroll"}, nil))
	if w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	ref := *b.Tables[0].SavedTemplate
	foreign := &Batch{ID: "foreign-batch", ClientID: "client-b", Revision: 1, Tables: []Table{namedTestTable()}}
	store.Batches[foreign.ID] = foreign
	if w := namedHTTP(t, "GET", "/api/mapping-templates/"+ref.ID+"/review?client_id=client-a&batch_id="+foreign.ID+"&table_id="+foreign.Tables[0].ID, nil); w.Code != 404 {
		t.Fatal("template review exposed another client's source", w.Code)
	}
	if w := namedHTTP(t, "POST", "/api/mapping-templates/"+ref.ID+"/restore?client_id=client-b", map[string]any{"expected_template_version": 1, "source_version": 1}); w.Code != 404 {
		t.Fatal("foreign restore accepted", w.Code)
	}
	before := namedBytes(t, store)
	blocked := filepath.Join(dataDir, "blocked")
	if err := os.WriteFile(blocked, []byte("file"), 0600); err != nil {
		t.Fatal(err)
	}
	dataDir = blocked
	w = namedHTTP(t, "POST", "/api/mapping-templates/"+ref.ID+"/restore?client_id=client-a", map[string]any{"expected_template_version": 1, "source_version": 1})
	if w.Code != 500 || !bytes.Equal(before, namedBytes(t, store)) {
		t.Fatal("failed restore leaked version", w.Code, w.Body.String())
	}
}

func TestNamedTemplateHTTPSchemaSaveFailureAndStrictReview(t *testing.T) {
	b := namedHTTPFixture(t)
	b.Tables[0].TemplateOnly = true
	b.Tables[0].Rows = nil
	b.Tables[0].Grain = ""
	payload := map[string]any{"batch_id": b.ID, "table_id": b.Tables[0].ID, "expected_revision": 1, "source_selection_fingerprint": b.Tables[0].SourceSelectionFingerprint, "mappings": b.Tables[0].Mappings, "grain": "", "review_confirmed": true, "template_action": map[string]any{"mode": "save_as_new", "display_name": "Schema"}}
	before := namedBytes(t, store)
	payload["review_confirmed"] = false
	if w := namedHTTP(t, "POST", "/api/mapping-templates/from-source?client_id=client-a", payload); w.Code != 409 || !bytes.Equal(before, namedBytes(t, store)) {
		t.Fatal("unreviewed schema save accepted", w.Code)
	}
	payload["review_confirmed"] = true
	payload["unknown_flag"] = true
	if w := namedHTTP(t, "POST", "/api/mapping-templates/from-source?client_id=client-a", payload); w.Code != 400 || !bytes.Equal(before, namedBytes(t, store)) {
		t.Fatal("unknown schema intent ignored", w.Code)
	}
	delete(payload, "unknown_flag")
	blocked := filepath.Join(dataDir, "blocked")
	if err := os.WriteFile(blocked, []byte("file"), 0600); err != nil {
		t.Fatal(err)
	}
	dataDir = blocked
	if w := namedHTTP(t, "POST", "/api/mapping-templates/from-source?client_id=client-a", payload); w.Code != 500 || !bytes.Equal(before, namedBytes(t, store)) {
		t.Fatal("failed schema save leaked changes", w.Code)
	}
}

func TestNamedTemplateHTTPNamedActionsCannotSilentlySaveLegacy(t *testing.T) {
	b := namedHTTPFixture(t)
	before := namedBytes(t, store)
	payload := namedMappingPayload(b, &NamedTemplateAction{Mode: "save_as_new", DisplayName: "Named"}, nil)
	payload["save_profile"] = true
	if w := namedHTTP(t, "PUT", "/api/batches/"+b.ID+"/mapping?client_id=client-a", payload); w.Code != 400 || !bytes.Equal(before, namedBytes(t, store)) {
		t.Fatal("named save also wrote legacy family", w.Code)
	}
	payload["save_profile"] = false
	if w := namedHTTP(t, "PUT", "/api/batches/"+b.ID+"/mapping?client_id=client-a", payload); w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	ref := b.Tables[0].SavedTemplate
	before = namedBytes(t, store)
	payload = namedMappingPayload(b, &NamedTemplateAction{Mode: "none"}, ref)
	row := payload["tables"].([]any)[0].(map[string]any)
	row["profile_reference"] = map[string]any{"id": "legacy", "version": 1}
	if w := namedHTTP(t, "PUT", "/api/batches/"+b.ID+"/mapping?client_id=client-a", payload); w.Code != 400 || !bytes.Equal(before, namedBytes(t, store)) {
		t.Fatal("ambiguous origin references accepted", w.Code)
	}
}

func TestNamedTemplateHTTPMultiTableFailurePreservesWholeStore(t *testing.T) {
	b := namedHTTPFixture(t)
	other := namedTestTable()
	other.ID = "second"
	b.Tables = append(b.Tables, other)
	before := namedBytes(t, store)
	payload := namedMappingPayload(b, &NamedTemplateAction{Mode: "save_as_new", DisplayName: "New"}, nil)
	payload["tables"] = append(payload["tables"].([]any), map[string]any{"table_id": other.ID, "mappings": other.Mappings, "grain": other.Grain, "template_reference": map[string]any{"id": "missing", "version": 1}})
	if w := namedHTTP(t, "PUT", "/api/batches/"+b.ID+"/mapping?client_id=client-a", payload); w.Code != 404 || !bytes.Equal(before, namedBytes(t, store)) {
		t.Fatal("late named preflight partially committed", w.Code, w.Body.String())
	}
}
