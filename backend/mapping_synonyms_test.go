package main

import (
	"bytes"
	"encoding/json"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func synonymFixture(t *testing.T, client string) (*Batch, SynonymLearningInput) {
	t.Helper()
	table := proposalTable("Special Allowance", "Employee Code")
	table.ID = "source-table"
	table.SourceKind = "csv"
	table.FileName = "private-vendor.csv"
	table.Grain = "monthly"
	table.Mappings = map[string]string{"column_1": "other_cash_allowances", "column_2": "employee_id"}
	table.Rows = []Row{{RowNumber: 2, Values: map[string]string{"column_1": "12345.67", "column_2": "private-person-id"}}}
	b := &Batch{ID: client + "-batch", ClientID: client, Revision: 1, Status: "mapping_required", Tables: []Table{table}}
	store.Batches[b.ID] = b
	input := SynonymLearningInput{SourceKey: "column_1", ExpectedTarget: "other_cash_allowances", Context: SynonymContext{SourcePurpose: "private-vendor-payroll", Domain: "payroll", DataType: "money", Unit: "INR:2/month", ProfileKey: "private-client-payroll-profile"}, Actor: "Private reviewer", Note: "Reviewed the source definition and units", ReviewConfirmed: true}
	return b, input
}
func synonymHTTP(t *testing.T, method, path string, body any) *httptest.ResponseRecorder {
	t.Helper()
	raw, _ := json.Marshal(body)
	w := httptest.NewRecorder()
	handler(w, httptest.NewRequest(method, path, bytes.NewReader(raw)))
	return w
}
func synonymMappingBody(b *Batch, in SynonymLearningInput) map[string]any {
	t := b.Tables[0]
	return map[string]any{"expected_revision": b.Revision, "save_profile": false, "tables": []any{map[string]any{"table_id": t.ID, "mappings": t.Mappings, "grain": t.Grain, "synonym_learning": []SynonymLearningInput{in}}}}
}
func commitSynonym(t *testing.T, b *Batch, in SynonymLearningInput) ClientSynonymVersion {
	t.Helper()
	w := synonymHTTP(t, "PUT", "/api/batches/"+b.ID+"/mapping?client_id="+b.ClientID, synonymMappingBody(b, in))
	if w.Code != 200 {
		t.Fatalf("mapping %d %s", w.Code, w.Body.String())
	}
	receipt := b.Tables[0].SynonymLearningReceipts[0]
	return store.MappingSynonyms.ClientRules[receipt.ID][receipt.Version-1]
}
func synonymResolveFixture(t *testing.T, client string, table Table, c SynonymContext) SynonymSuggestion {
	t.Helper()
	copy := table
	suggestMappingProposals(client, &copy)
	col, _ := synonymColumn(copy, "column_1")
	return resolveSynonymSuggestion(client, copy, col, c, store.MappingSynonyms, copy.MappingProposals[0])
}
func TestSynonymAtomicLearningAndSanitizedSharedCandidate(t *testing.T) {
	setupIntake(t)
	b, in := synonymFixture(t, "client-a")
	in.ShareCandidate = true
	in.GenericLabelReviewed = true
	beforeRows := append([]Row(nil), b.Tables[0].Rows...)
	p := commitSynonym(t, b, in)
	if p.Version != 1 || p.OriginRevision != 2 || p.OriginBatch != b.ID || p.Actor != in.Actor || p.ActorAssurance != "self_entered_development_label" || p.SemanticLayer != synonymLayer || p.LegalClassification != "not_assessed" || p.SharedCandidate == nil || b.Revision != 2 {
		t.Fatalf("missing learning evidence %+v", p)
	}
	if !reflect.DeepEqual(beforeRows, b.Tables[0].Rows) {
		t.Fatal("learning changed source rows")
	}
	w := synonymHTTP(t, "GET", "/api/mapping-synonyms?client_id=client-b", nil)
	if w.Code != 200 {
		t.Fatal(w.Body.String())
	}
	for _, private := range []string{"client-a", "private-vendor", "private-client", "Private reviewer", "12345.67", "private-person-id", "INR", "origin_batch", "source_selection_fingerprint", "actor"} {
		if strings.Contains(w.Body.String(), private) {
			t.Fatalf("private metadata leaked: %s / %s", private, w.Body.String())
		}
	}
	var view struct {
		ClientRules []ClientSynonymVersion `json:"client_rules"`
		Shared      []SharedSynonymVersion `json:"shared_suggestions"`
	}
	json.Unmarshal(w.Body.Bytes(), &view)
	if len(view.ClientRules) != 0 || len(view.Shared) != 1 || view.Shared[0].Status != "candidate" || view.Shared[0].Target != "other_cash_allowances" {
		t.Fatalf("bad shared projection %s", w.Body.String())
	}
	raw, err := os.ReadFile(filepath.Join(dataDir, "store.json"))
	if err != nil {
		t.Fatal(err)
	}
	var persisted Store
	if err = json.Unmarshal(raw, &persisted); err != nil {
		t.Fatal(err)
	}
	if len(persisted.MappingSynonyms.ClientRules[p.ID]) != 1 {
		t.Fatal("dictionary not persisted")
	}
}
func TestSynonymAtomicInvalidAndPersistenceRollback(t *testing.T) {
	for _, kind := range []string{"context", "generic-review", "proprietary-format", "target", "version", "storage"} {
		t.Run(kind, func(t *testing.T) {
			setupIntake(t)
			b, in := synonymFixture(t, "client-a")
			switch kind {
			case "context":
				in.Context.Unit = ""
			case "generic-review":
				in.ShareCandidate = true
			case "proprietary-format":
				in.ShareCandidate = true
				in.GenericLabelReviewed = true
				b.Tables[0].SourceColumns[0].Label = "Private-123@example.com"
			case "target":
				in.ExpectedTarget = "gross_wages"
			case "version":
				in.ExpectedVersion = 3
			case "storage":
				path := filepath.Join(t.TempDir(), "file")
				os.WriteFile(path, []byte("not a directory"), 0600)
				dataDir = path
			}
			before, _ := json.Marshal(store)
			w := synonymHTTP(t, "PUT", "/api/batches/"+b.ID+"/mapping?client_id=client-a", synonymMappingBody(b, in))
			if w.Code < 400 {
				t.Fatalf("unsafe commit %d %s", w.Code, w.Body.String())
			}
			after, _ := json.Marshal(store)
			if !bytes.Equal(before, after) {
				t.Fatalf("%s changed store despite rejection", kind)
			}
		})
	}
}
func TestSynonymClientIsolationContextAndFormatDrift(t *testing.T) {
	setupIntake(t)
	b, in := synonymFixture(t, "client-a")
	p := commitSynonym(t, b, in)
	table := b.Tables[0]
	table.Mappings = map[string]string{}
	table.Approved = false
	if got := synonymResolveFixture(t, "client-a", table, in.Context); got.Target != p.Target || got.Origin != "client_dictionary" || got.Status != "suggested" {
		t.Fatalf("missing client suggestion %+v", got)
	}
	if got := synonymResolveFixture(t, "client-b", table, in.Context); got.Target != "" || got.DictionaryReference != nil {
		t.Fatalf("cross-client match %+v", got)
	}
	for _, change := range []func(*SynonymContext){func(c *SynonymContext) { c.Domain = "deductions" }, func(c *SynonymContext) { c.Unit = "USD:2/month" }, func(c *SynonymContext) { c.ProfileKey = "different-profile" }, func(c *SynonymContext) { c.SourcePurpose = "different-purpose" }, func(c *SynonymContext) { c.DataType = "quantity" }} {
		c := in.Context
		change(&c)
		if got := synonymResolveFixture(t, "client-a", table, c); got.Target != "" || got.DictionaryReference != nil {
			t.Fatalf("context bleed %+v", got)
		}
	}
	table.SourceKind = "xlsx"
	table.Formats = &SheetFormats{Version: "source-formats-v1", Cells: map[string]CellFormat{"2:1": {CellType: "n", FormatCode: "0.00", Class: "plain_numeric"}}}
	got := synonymResolveFixture(t, "client-a", table, in.Context)
	if got.Target != "" || got.Origin != "client_dictionary" || !strings.Contains(got.Reason, "format") {
		t.Fatalf("format drift reused %+v", got)
	}
	w := synonymHTTP(t, "GET", "/api/mapping-synonyms/"+p.ID+"?client_id=client-b", nil)
	if w.Code != 404 || strings.Contains(w.Body.String(), p.Label) {
		t.Fatal("foreign history disclosed")
	}
}
func TestSynonymManualOverrideAndProfilePrecedence(t *testing.T) {
	setupIntake(t)
	b, in := synonymFixture(t, "client-a")
	commitSynonym(t, b, in)
	table := b.Tables[0]
	for _, manual := range []string{"basic_wages", ""} {
		table.Mappings = map[string]string{"column_1": manual}
		got := synonymResolveFixture(t, "client-a", table, in.Context)
		if got.Target != manual || got.Origin != "existing_mapping" {
			t.Fatalf("manual choice overwritten %+v", got)
		}
	}
	profile := b.Tables[0]
	profile.Mappings["column_1"] = "basic_wages"
	saveMappingProfile(b, &profile)
	table.Mappings = map[string]string{}
	suggestSavedProfiles("client-a", &table)
	got := synonymResolveFixture(t, "client-a", table, in.Context)
	if got.Target != "basic_wages" || got.Origin != "client_profile" {
		t.Fatalf("profile precedence lost %+v", got)
	}
}
func TestSynonymCorrectionDisableRestoreAndConflict(t *testing.T) {
	setupIntake(t)
	b, in := synonymFixture(t, "client-a")
	v1 := commitSynonym(t, b, in)
	in.RuleID = v1.ID
	in.ExpectedVersion = 1
	in.ExpectedTarget = "basic_wages"
	b.Tables[0].Mappings["column_1"] = "basic_wages"
	v2 := commitSynonym(t, b, in)
	if v2.Version != 2 || v2.ParentVersion != 1 || store.MappingSynonyms.ClientRules[v1.ID][0].Target != "other_cash_allowances" {
		t.Fatal("correction rewrote history")
	}
	before, _ := json.Marshal(store)
	w := synonymHTTP(t, "PUT", "/api/batches/"+b.ID+"/mapping?client_id=client-a", synonymMappingBody(b, in))
	if w.Code != 409 {
		t.Fatal("stale dictionary edit accepted")
	}
	after, _ := json.Marshal(store)
	if !bytes.Equal(before, after) {
		t.Fatal("conflict mutated store")
	}
	w = synonymHTTP(t, "POST", "/api/mapping-synonyms/"+v1.ID+"/status?client_id=client-a", map[string]any{"expected_version": 2, "status": "disabled", "actor": "Reviewer", "note": "Pause this alias", "review_confirmed": true})
	if w.Code != 200 {
		t.Fatal(w.Body.String())
	}
	table := b.Tables[0]
	table.Mappings = map[string]string{}
	if got := synonymResolveFixture(t, "client-a", table, in.Context); got.Target != "" || !strings.Contains(got.Reason, "disabled") {
		t.Fatal("disabled alias remained active")
	}
	w = synonymHTTP(t, "POST", "/api/mapping-synonyms/"+v1.ID+"/restore?client_id=client-a", map[string]any{"expected_version": 3, "source_version": 1, "actor": "Reviewer", "note": "Restore original source recognition", "review_confirmed": true})
	if w.Code != 200 {
		t.Fatal(w.Body.String())
	}
	versions := store.MappingSynonyms.ClientRules[v1.ID]
	if len(versions) != 4 || versions[3].RestoredFromVersion != 1 || versions[3].Target != v1.Target || versions[3].ParentVersion != 3 || b.Revision != 3 || b.Tables[0].Mappings["column_1"] != "basic_wages" {
		t.Fatal("restore changed mapping or rewrote versions")
	}
}
func TestSynonymSharedCandidatesConflictsAndExplicitReviewSeam(t *testing.T) {
	setupIntake(t)
	a, in := synonymFixture(t, "client-a")
	in.ShareCandidate = true
	in.GenericLabelReviewed = true
	p := commitSynonym(t, a, in)
	table := a.Tables[0]
	table.Mappings = map[string]string{}
	got := synonymResolveFixture(t, "client-b", table, in.Context)
	if got.Target != p.Target || got.Origin != "shared_candidate" || !got.ReviewRequired || got.LegalClassification != "not_assessed" {
		t.Fatalf("shared candidate unavailable or auto-approved %+v", got)
	}
	b, other := synonymFixture(t, "client-b")
	other.ShareCandidate = true
	other.GenericLabelReviewed = true
	other.ExpectedTarget = "basic_wages"
	b.Tables[0].Mappings["column_1"] = "basic_wages"
	commitSynonym(t, b, other)
	got = synonymResolveFixture(t, "client-c", table, in.Context)
	if got.Status != "conflict" || got.Target != "" || len(got.CandidateTargets) != 2 || len(got.Alternatives) != 2 {
		t.Fatalf("shared conflict hidden %+v", got)
	}
	before, _ := json.Marshal(store.MappingSynonyms)
	_, _, err := reviewSharedSynonym(store.MappingSynonyms, p.SharedCandidate.ID, 1, "reviewed", "", "", false)
	if err == nil {
		t.Fatal("implicit promotion accepted")
	}
	after, _ := json.Marshal(store.MappingSynonyms)
	if !bytes.Equal(before, after) {
		t.Fatal("failed review changed data")
	}
	next, reviewed, err := reviewSharedSynonym(store.MappingSynonyms, p.SharedCandidate.ID, 1, "reviewed", "Shared reviewer", "Reviewed generic source definition only", true)
	if err != nil {
		t.Fatal(err)
	}
	store.MappingSynonyms = next
	if reviewed.Status != "reviewed" || reviewed.Version != 2 {
		t.Fatal("explicit review did not append")
	}
	got = synonymResolveFixture(t, "client-c", table, in.Context)
	if got.Origin != "reviewed_shared" || got.Target != p.Target || len(got.Alternatives) != 2 {
		t.Fatalf("reviewed priority or visible alternatives lost %+v", got)
	}
	got = synonymResolveFixture(t, "client-b", table, in.Context)
	if got.Origin != "client_dictionary" || got.Target != "basic_wages" {
		t.Fatal("shared rule overrode client rule")
	}
}
func TestSynonymSuggestionHTTPPinsNoLegalInferenceAndNoMutation(t *testing.T) {
	setupIntake(t)
	b, in := synonymFixture(t, "client-a")
	commitSynonym(t, b, in)
	empty := map[string]string{}
	req := map[string]any{"batch_id": b.ID, "table_id": b.Tables[0].ID, "expected_revision": b.Revision, "source_selection_fingerprint": b.Tables[0].SourceSelectionFingerprint, "draft_mappings": empty, "grain": "monthly", "columns": []any{map[string]any{"source_key": "column_1", "context": in.Context}}}
	before, _ := json.Marshal(store)
	w := synonymHTTP(t, "POST", "/api/mapping-synonyms/suggestions?client_id=client-a", req)
	if w.Code != 200 || !strings.Contains(w.Body.String(), `"origin":"client_dictionary"`) || !strings.Contains(w.Body.String(), `"ai_status":"not_configured"`) || !strings.Contains(w.Body.String(), `"legal_classification":"not_assessed"`) {
		t.Fatalf("suggestion %d %s", w.Code, w.Body.String())
	}
	after, _ := json.Marshal(store)
	if !bytes.Equal(before, after) {
		t.Fatal("suggestion changed source or approval")
	}
	req["expected_revision"] = 0
	w = synonymHTTP(t, "POST", "/api/mapping-synonyms/suggestions?client_id=client-a", req)
	if w.Code != 409 {
		t.Fatal("unpinned suggestions accepted")
	}
	req["expected_revision"] = b.Revision
	req["legal_classification"] = "included_in_wages"
	w = synonymHTTP(t, "POST", "/api/mapping-synonyms/suggestions?client_id=client-a", req)
	if w.Code != 400 {
		t.Fatal("legal classification request accepted")
	}
}
func TestSynonymDifferentMeaningNeedsDistinctContextAndExplicitUpdate(t *testing.T) {
	setupIntake(t)
	b, in := synonymFixture(t, "client-a")
	first := commitSynonym(t, b, in)
	in.ExpectedTarget = "basic_wages"
	b.Tables[0].Mappings["column_1"] = "basic_wages"
	w := synonymHTTP(t, "PUT", "/api/batches/"+b.ID+"/mapping?client_id=client-a", synonymMappingBody(b, in))
	if w.Code != 409 {
		t.Fatal("same-context conflicting alias silently added")
	}
	in.Context.ProfileKey = "different-reviewed-profile"
	second := commitSynonym(t, b, in)
	if second.ID == first.ID || second.Context == first.Context {
		t.Fatal("same label forced same meaning")
	}
	table := b.Tables[0]
	table.Mappings = map[string]string{}
	if got := synonymResolveFixture(t, "client-a", table, first.Context); got.Target != first.Target {
		t.Fatal("old context overwritten")
	}
	if got := synonymResolveFixture(t, "client-a", table, second.Context); got.Target != second.Target {
		t.Fatal("new context unavailable")
	}
}

func TestSynonymGrainAndXLSXFormatChangesRequireNewReview(t *testing.T) {
	setupIntake(t)
	b, in := synonymFixture(t, "client-a")
	b.Tables[0].SourceKind = "xlsx"
	b.Tables[0].Formats = &SheetFormats{Version: "formats-v1", Cells: map[string]CellFormat{"2:1": {CellType: "n", FormatCode: "0.00", Class: "plain_numeric"}}}
	commitSynonym(t, b, in)
	base := b.Tables[0]
	base.Mappings = map[string]string{}
	for _, change := range []string{"grain", "collapse", "format", "epoch", "header"} {
		table := base
		switch change {
		case "grain":
			table.Grain = "daily"
		case "collapse":
			table.Collapse = true
		case "format":
			table.Formats = &SheetFormats{Version: "formats-v1", Cells: map[string]CellFormat{"2:1": {CellType: "n", FormatCode: "0%", Class: "percent"}}}
		case "epoch":
			table.Formats = &SheetFormats{Version: "formats-v1", Date1904: true, Cells: base.Formats.Cells}
		case "header":
			table.SourceSelection = &HeaderSelection{HeaderMode: "multi"}
		}
		if got := synonymResolveFixture(t, "client-a", table, in.Context); got.Target != "" || got.Origin != "client_dictionary" {
			t.Fatalf("%s drift reused: %+v", change, got)
		}
	}
}
func TestSynonymUnknownLegalMetadataAndNamedTemplateAtomicity(t *testing.T) {
	setupIntake(t)
	b, in := synonymFixture(t, "client-a")
	body := synonymMappingBody(b, in)
	tables := body["tables"].([]any)
	entry := tables[0].(map[string]any)
	raw, _ := json.Marshal(in)
	var learning map[string]any
	json.Unmarshal(raw, &learning)
	learning["legal_classification"] = "included_in_minimum_wages"
	entry["synonym_learning"] = []any{learning}
	before, _ := json.Marshal(store)
	w := synonymHTTP(t, "PUT", "/api/batches/"+b.ID+"/mapping?client_id=client-a", body)
	if w.Code != 400 {
		t.Fatalf("unsupported legal metadata accepted %d %s", w.Code, w.Body.String())
	}
	after, _ := json.Marshal(store)
	if !bytes.Equal(before, after) {
		t.Fatal("invalid learning changed mappings")
	}
	in.Context.Unit = ""
	entry["synonym_learning"] = []SynonymLearningInput{in}
	entry["template_action"] = map[string]any{"mode": "save_as_new", "display_name": "Candidate template"}
	w = synonymHTTP(t, "PUT", "/api/batches/"+b.ID+"/mapping?client_id=client-a", body)
	if w.Code < 400 {
		t.Fatal("invalid learning committed a template")
	}
	after, _ = json.Marshal(store)
	if !bytes.Equal(before, after) {
		t.Fatal("named template preflight escaped atomic rejection")
	}
}
func TestSynonymIntakeRequiresContextBeforeGenericFallback(t *testing.T) {
	setupIntake(t)
	b, in := synonymFixture(t, "client-a")
	b.Tables[0].SourceColumns[0].Label = "Gross Salary"
	in.ExpectedTarget = "basic_wages"
	b.Tables[0].Mappings["column_1"] = "basic_wages"
	commitSynonym(t, b, in)
	fresh := b.Tables[0]
	fresh.Mappings = map[string]string{}
	suggestMappingProposals("client-a", &fresh)
	if fresh.MappingProposals[0].Target != "" || fresh.MappingProposals[0].RuleID != "dictionary-context-required" {
		t.Fatal("generic alias bypassed unreviewed dictionary context")
	}
	if got := synonymResolveFixture(t, "client-a", fresh, in.Context); got.Target != "basic_wages" || got.Origin != "client_dictionary" {
		t.Fatal("reviewed context failed to select client dictionary")
	}
	otherContext := in.Context
	otherContext.ProfileKey = "other-source"
	if got := synonymResolveFixture(t, "client-a", fresh, otherContext); got.Target != "gross_wages" || got.Origin != "reviewed_shared" {
		t.Fatal("reviewed local tier unavailable for other explicit context")
	}
}
