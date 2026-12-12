package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"mime/multipart"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

type formTTestLeaseKey struct{}
type formTTestAdapters struct {
	crosswalk    FormTCrosswalkReceipt
	dictionaries []FormTDictionary
	grant        FormTReviewerGrant
	failAfter    bool
	purposes     []string
}

func (a *formTTestAdapters) WithCurrentFormTFacts(ctx context.Context, scope FormTReviewScope, pins FormTSourcePins, purpose string, fn func(context.Context) error) error {
	if !scope.Synthetic || pins.SourceDigest == "" || purpose != FormTFactsInternalPurpose && purpose != FormTReadinessPurpose {
		return errFormTReview
	}
	a.purposes = append(a.purposes, purpose)
	e := fn(context.WithValue(ctx, formTTestLeaseKey{}, true))
	if a.failAfter {
		return errFormTReview
	}
	return e
}
func (a *formTTestAdapters) ResolveFormTReview(ctx context.Context, scope FormTReviewScope, pins FormTSourcePins) (FormTCrosswalkReceipt, []FormTDictionary, error) {
	if ctx.Value(formTTestLeaseKey{}) != true {
		return FormTCrosswalkReceipt{}, nil, errFormTReview
	}
	return a.crosswalk, a.dictionaries, nil
}
func (a *formTTestAdapters) AuthorizeFormTReview(ctx context.Context, scope FormTReviewScope, pins FormTSourcePins, payload string) (FormTReviewerGrant, error) {
	if ctx.Value(formTTestLeaseKey{}) != true || payload == "" {
		return FormTReviewerGrant{}, errFormTReview
	}
	return a.grant, nil
}
func formTTestPin(id string, content any) FormTReceiptPin {
	return FormTReceiptPin{ID: id, Version: 1, Digest: digest(content)}
}
func formTTestColumn(table Table, label string) string {
	for _, c := range table.SourceColumns {
		if c.Label == label {
			return c.Key
		}
	}
	return ""
}

func formTUploadTest(t *testing.T, period, name string, raw []byte, header, end int, template bool) (*Batch, *Intake) {
	t.Helper()
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	_ = mw.WriteField("client_id", "demo")
	_ = mw.WriteField("period", period)
	part, _ := mw.CreateFormFile("files[]", name)
	_, _ = part.Write(raw)
	_ = mw.Close()
	req := httptest.NewRequest("POST", "/api/intakes/discover", &body)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	w := httptest.NewRecorder()
	handler(w, req)
	if w.Code != 201 {
		t.Fatalf("synthetic discovery status %d", w.Code)
	}
	var response struct{ ID string }
	if json.Unmarshal(w.Body.Bytes(), &response) != nil {
		t.Fatal("discovery response")
	}
	in := store.Intakes[response.ID]
	confirmation := confirmationFor(in, header, end)
	for row := 1; row < header; row++ {
		if nonempty(in.Sources[0].Discovery.Sheets[0].Rows[row-1]) {
			confirmation.Sources[0].Selection.ExcludedRows = append(confirmation.Sources[0].Selection.ExcludedRows, ExcludedSourceRow{"sheet-1", row, "synthetic title reviewed"})
		}
	}
	if template {
		confirmation.Sources[0].Selection.Tables[0].TemplateOnly = true
	}
	w = postConfirmation(in, "demo", confirmation)
	if w.Code != 201 {
		t.Fatalf("synthetic confirmation status %d", w.Code)
	}
	b := store.Batches[in.BatchID]
	if !template {
		table := b.Tables[0]
		legacy := map[string]string{}
		for label, field := range map[string]string{"Employee": "employee_id", "Name": "employee_name", "Period": "period", "Basic": "basic_wages", "DA": "dearness_allowance", "Currency": "currency", "Scale": "money_scale"} {
			if col := formTTestColumn(table, label); col != "" {
				legacy[col] = field
			}
		}
		payload, _ := json.Marshal(map[string]any{"expected_revision": b.Revision, "tables": []any{map[string]any{"table_id": table.ID, "mappings": legacy, "grain": "monthly"}}})
		w = httptest.NewRecorder()
		handler(w, httptest.NewRequest("PUT", "/api/batches/"+b.ID+"/mapping?client_id=demo", bytes.NewReader(payload)))
		if w.Code != 200 {
			t.Fatalf("legacy mapping status %d", w.Code)
		}
		w = httptest.NewRecorder()
		handler(w, httptest.NewRequest("POST", "/api/batches/"+b.ID+"/validate?client_id=demo", nil))
		if w.Code != 200 {
			t.Fatalf("legacy validation status %d", w.Code)
		}
	}
	return store.Batches[in.BatchID], store.Intakes[in.ID]
}
func formTResolverTest(t *testing.T, b *Batch, in *Intake) (*FormTFactResolver, *formTTestAdapters) {
	t.Helper()
	scope := FormTReviewScope{TenantID: "synthetic-tenant", OrganizationID: "demo", BatchID: b.ID, ScopePin: "synthetic-scope-v1", Sites: []string{"synthetic-site"}, Synthetic: true}
	source, e := verifyFormTSyntheticSource(*b, *in, 1)
	if e != nil {
		t.Fatal("literal admission failed")
	}
	a := &formTTestAdapters{grant: FormTReviewerGrant{Subject: "synthetic-authenticated-owner", Mandate: formTTestPin("synthetic-owner-mandate", "explicit test source owner"), DecisionTime: "2026-10-18T09:00:00Z", Synthetic: true}}
	content := FormTCrosswalkContent{ScopePin: scope.ScopePin, SourceDigest: source.pins.SourceDigest, CompleteForExplicitSelection: true}
	first, next, _ := formTMonth(b.Period)
	content.Establishments = []FormTEstablishmentRelation{{"synthetic-entity", "synthetic-site", "synthetic-legal-establishment", first, next}}
	members := map[string]bool{}
	relations := map[string]bool{}
	for _, table := range b.Tables {
		for _, row := range table.Rows {
			employee := row.Values[formTTestColumn(table, "Employee")]
			canonical := "canonical-" + employee
			content.Rows = append(content.Rows, FormTRowScope{table.ID, row.RowNumber, "synthetic-entity", "synthetic-site"})
			relationKey := table.SourceID + ":" + employee
			if !relations[relationKey] {
				content.Employees = append(content.Employees, FormTEmployeeRelation{table.SourceID, employee, "synthetic-entity", "synthetic-site", "synthetic-legal-establishment", canonical, first, next})
				relations[relationKey] = true
			}
			if !members[canonical] {
				content.Population = append(content.Population, FormTPopulationMember{"synthetic-entity", "synthetic-site", "synthetic-legal-establishment", canonical})
				members[canonical] = true
			}
		}
	}
	a.crosswalk = FormTCrosswalkReceipt{Pin: formTTestPin("synthetic-independent-crosswalk", content), Content: content}
	codes := map[string]string{"P": "P", "A": "A", "H": "H"}
	a.dictionaries = []FormTDictionary{{formTTestPin("synthetic-reviewed-codes", codes), codes}}
	r, e := NewFormTReviewedSyntheticResolver(*b, *in, 1, scope, a, a, a)
	if e != nil {
		t.Fatal("resolver construction failed")
	}
	return r, a
}
func formTBindingTest(table Table, semantic, label string) FormTBinding {
	var def FormTSemanticDefinition
	for _, d := range formTSemanticDefinitions() {
		if d.ID == semantic {
			def = d
		}
	}
	b := FormTBinding{SemanticID: semantic, SemanticVersion: def.Version, ColumnID: formTTestColumn(table, label), Grain: def.Grain, EmployeeColumnID: formTTestColumn(table, "Employee"), PeriodColumnID: formTTestColumn(table, "Period"), SourceAuthority: "reviewed-selected-literal-source-v1"}
	if b.PeriodColumnID == "" {
		b.UseReviewedBatchPeriod = true
	}
	if def.ValueType == "decimal_money" {
		b.CurrencyColumnID = formTTestColumn(table, "Currency")
		b.ScaleColumnID = formTTestColumn(table, "Scale")
		b.NumericPolicy = formTNumericPolicy
	}
	if def.ValueType == "decimal_quantity" {
		b.UnitColumnID = formTTestColumn(table, "Unit")
		b.NumericPolicy = formTNumericPolicy
	}
	return b
}
func formTMonthlyDraftTest(b *Batch) FormTMappingReviewDraft {
	tr := FormTTableReview{TableID: b.Tables[0].ID}
	for _, pair := range [][2]string{{"pilot.employee_id", "Employee"}, {"pilot.employee_name", "Name"}, {"pilot.basic_wages", "Basic"}, {"pilot.dearness_allowance", "DA"}, {"pilot.payable_days", "Days"}} {
		if formTTestColumn(b.Tables[0], pair[1]) != "" {
			tr.Bindings = append(tr.Bindings, formTBindingTest(b.Tables[0], pair[0], pair[1]))
		}
	}
	if formTTestColumn(b.Tables[0], "Basic") != "" && formTTestColumn(b.Tables[0], "DA") != "" {
		tr.Components = []FormTComponentRule{{SemanticID: "pilot.basic_plus_da", SemanticVersion: "supplied-form-t-pilot-1.0.0", Transform: "sum-distinct-basic-and-da-v1", TransformPin: formTBasicDATransformPin()}}
	}
	return FormTMappingReviewDraft{Tables: []FormTTableReview{tr}}
}
func formTProjectTest(t *testing.T, r *FormTFactResolver, d FormTMappingReviewDraft) FormTFactProjection {
	t.Helper()
	pins, e := r.ReviewMappings(context.Background(), r.Pins(), d)
	if e != nil {
		t.Fatal("semantic review failed")
	}
	var p FormTFactProjection
	e = r.WithReviewedFacts(context.Background(), pins, func(got FormTFactProjection) error { p = got; return nil })
	if e != nil {
		t.Fatal("source projection failed")
	}
	return p
}
func formTFactTest(p FormTFactProjection, semantic string) (FormTReviewedFact, bool) {
	for _, f := range p.Facts {
		if f.SemanticID == semantic {
			return f, true
		}
	}
	return FormTReviewedFact{}, false
}
func formTRequirementTest(p FormTFactProjection, semantic string) FormTRequirementCount {
	for _, r := range p.Readiness.Requirements {
		if r.SemanticID == semantic {
			return r
		}
	}
	return FormTRequirementCount{}
}

const formTCSVHeader = "Employee,Name,Period,Basic,DA,Currency,Scale,Days,Unit\n"

func TestFormTReviewedTwoActualUploadsAreSourceSensitive(t *testing.T) {
	setupIntake(t)
	b1, in1 := formTUploadTest(t, "2026-09", "synthetic-one.csv", []byte(formTCSVHeader+"SYN-A,Sample Alpha,2026-09,100.25,25.00,INR,2,3.125,days\n"), 1, 2, false)
	b2, in2 := formTUploadTest(t, "2026-09", "synthetic-two.csv", []byte("Synthetic title\n\nDA,Employee,Scale,Name,Days,Currency,Basic,Period,Unit\n,SYN-B,2,Sample Beta,2,INR,200.50,2026-09,days\n"), 3, 4, false)
	r1, _ := formTResolverTest(t, b1, in1)
	r2, _ := formTResolverTest(t, b2, in2)
	p1 := formTProjectTest(t, r1, formTMonthlyDraftTest(b1))
	p2 := formTProjectTest(t, r2, formTMonthlyDraftTest(b2))
	f1, ok1 := formTFactTest(p1, "pilot.basic_wages")
	f2, ok2 := formTFactTest(p2, "pilot.basic_wages")
	if !ok1 || !ok2 || f1.Value.Text != "100.25" || f2.Value.Text != "200.50" || f1.Key.EstablishmentID == f1.Key.SiteID {
		t.Fatal("source values/crosswalk not retained")
	}
	if f1.Witnesses[len(f1.Witnesses)-1].RawCellAddress != "2:4" || f2.Witnesses[len(f2.Witnesses)-1].RawCellAddress != "4:7" || digest(f1.Witnesses) == digest(f2.Witnesses) {
		t.Fatal("physical lineage did not change")
	}
	total, ok := formTFactTest(p1, "pilot.basic_plus_da")
	if !ok || total.Value.Text != "125.25" || len(total.Components) != 2 || total.Components[0].Role != "basic" || total.Components[1].Role != "da" || total.Components[0].RegisteredTransform != formTBasicDATransformPin() {
		t.Fatal("distinct component lineage absent")
	}
	if _, ok := formTFactTest(p2, "pilot.basic_plus_da"); ok {
		t.Fatal("missing DA defaulted to zero")
	}
	if formTRequirementTest(p1, "pilot.basic_plus_da").Present != 1 || formTRequirementTest(p2, "pilot.basic_plus_da").Missing != 1 || p1.Readiness.OpaqueReadinessToken == p2.Readiness.OpaqueReadinessToken {
		t.Fatal("source readiness not sensitive")
	}
	if dir := os.Getenv("RECORDS_SYNTHETIC_FACTS_QA_DIR"); dir != "" {
		if e := os.MkdirAll(dir, 0700); e != nil {
			t.Fatal("cannot retain synthetic QA evidence")
		}
		evidence := struct {
			Schema        string
			First, Second FormTFactProjection
		}{"synthetic-source-sensitivity-evidence-v1", p1, p2}
		raw, e := json.MarshalIndent(evidence, "", "  ")
		if e != nil || os.WriteFile(filepath.Join(dir, "SOURCE_SENSITIVE_EXAMPLES.json"), raw, 0600) != nil {
			t.Fatal("cannot write synthetic QA evidence")
		}
	}
	again := formTProjectTest(t, r1, formTMonthlyDraftTest(b1))
	if !reflect.DeepEqual(p1, again) {
		t.Fatal("replay not deterministic")
	}
	if p1.Readiness.CompilerState != "FIXTURE_ONLY_UNSUPPORTED_FOR_SOURCE" || p1.Readiness.LegalQualified || p1.Readiness.StatutoryReleaseAllowed || p1.Readiness.PreparationAllowed {
		t.Fatal("renderer/legal guards changed")
	}
	if len(p1.Readiness.Requirements) != 44 {
		t.Fatal("output requirement catalog count")
	}
	slots := 0
	for _, r := range p1.Readiness.Requirements {
		slots += r.OutputSlots
	}
	if slots != 77 {
		t.Fatal("output slot count")
	}
	if r := formTRequirementTest(p1, "pilot.employee_signature"); r.Status != "UNSUPPORTED" || r.Reason != "CAPTURE_REQUIRED" || r.Missing != 0 || !r.UnsupportedDefinition {
		t.Fatal("capture was treated as absent source value")
	}
}

func TestFormTReviewedImmutableReceiptsPinsAndDetachedResults(t *testing.T) {
	setupIntake(t)
	b, in := formTUploadTest(t, "2026-09", "synthetic.csv", []byte(formTCSVHeader+"SYN-A,Sample Alpha,2026-09,100,25,INR,2,3,days\n"), 1, 2, false)
	r, a := formTResolverTest(t, b, in)
	draft := formTMonthlyDraftTest(b)
	p := formTProjectTest(t, r, draft)
	old := r.Pins()
	b.Tables[0].Rows[0].Values[formTTestColumn(b.Tables[0], "Basic")] = "999"
	draft.Tables[0].Bindings[0].ColumnID = "not-a-column"
	p.Facts[0].Value.Text = "mutated"
	var again FormTFactProjection
	if e := r.WithReviewedFacts(context.Background(), old, func(got FormTFactProjection) error { again = got; return nil }); e != nil {
		t.Fatal(e)
	}
	fact, _ := formTFactTest(again, "pilot.basic_wages")
	if fact.Value.Text != "100.00" {
		t.Fatal("caller mutation reached immutable projection")
	}
	changed := formTMonthlyDraftTest(b)
	changed.Tables[0].Bindings = changed.Tables[0].Bindings[:1]
	changed.Tables[0].Components = nil
	newer, e := r.ReviewMappings(context.Background(), old, changed)
	if e != nil || newer.MappingSetToken == old.MappingSetToken {
		t.Fatal("new mapping receipt absent")
	}
	if e = r.WithReviewedFacts(context.Background(), old, func(FormTFactProjection) error { return nil }); e == nil {
		t.Fatal("stale mapping accepted")
	}
	for _, mutate := range []func(*FormTSourcePins){func(p *FormTSourcePins) { p.SourceRevision++ }, func(p *FormTSourcePins) { p.BatchRevision++ }, func(p *FormTSourcePins) { p.ValidationRevision++ }, func(p *FormTSourcePins) { p.DefinitionDigest = "stale" }, func(p *FormTSourcePins) { p.CrosswalkDigest = "stale" }, func(p *FormTSourcePins) { p.AdmissionDigest = "stale" }} {
		bad := newer
		mutate(&bad)
		if r.WithReviewedFacts(context.Background(), bad, func(FormTFactProjection) error { return nil }) == nil {
			t.Fatal("stale pin accepted")
		}
	}
	a.crosswalk.Content.Establishments[0].EstablishmentID = "changed"
	a.crosswalk.Pin.Digest = digest(a.crosswalk.Content)
	if r.WithReviewedFacts(context.Background(), newer, func(FormTFactProjection) error { return nil }) == nil {
		t.Fatal("changed crosswalk accepted")
	}
}

func TestFormTReviewedInvalidValuesNeverBecomeZero(t *testing.T) {
	cases := []struct{ name, basic, da, days, unit, currency, scale, period, reason string }{
		{"blank-basic", "", "2", "3", "days", "INR", "2", "2026-09", "SOURCE_VALUE_MISSING"},
		{"precision", "1.001", "2", "3", "days", "INR", "2", "2026-09", "EXACT_NUMERIC_POLICY_UNSUPPORTED"},
		{"negative", "-1", "2", "3", "days", "INR", "2", "2026-09", "EXACT_NUMERIC_POLICY_UNSUPPORTED"},
		{"quantity-narrowing", "1", "2", "3.1234", "days", "INR", "2", "2026-09", "EXACT_NUMERIC_POLICY_UNSUPPORTED"},
		{"units", "1", "2", "3", "hours", "INR", "2", "2026-09", "QUANTITY_UNIT_MISMATCH"},
		{"currency", "1", "2", "3", "days", "USD", "2", "2026-09", "CURRENCY_SCALE_UNSUPPORTED"},
		{"scale", "1", "2", "3", "days", "INR", "3", "2026-09", "CURRENCY_SCALE_UNSUPPORTED"},
		{"period", "1", "2", "3", "days", "INR", "2", "2026-08", "SOURCE_PERIOD_MISMATCH"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			setupIntake(t)
			row := fmt.Sprintf("SYN-A,Sample, %s,%s,%s,%s,%s,%s,%s\n", tc.period, tc.basic, tc.da, tc.currency, tc.scale, tc.days, tc.unit)
			row = strings.Replace(row, ", ", ",", 1)
			b, in := formTUploadTest(t, "2026-09", "synthetic.csv", []byte(formTCSVHeader+row), 1, 2, false)
			r, _ := formTResolverTest(t, b, in)
			p := formTProjectTest(t, r, formTMonthlyDraftTest(b))
			if p.Readiness.ReasonCounts[tc.reason] == 0 {
				t.Fatal("expected exact policy reason missing")
			}
			for _, f := range p.Facts {
				if f.State == "PRESENT_ZERO" {
					t.Fatal("invalid/missing value silently became zero")
				}
			}
		})
	}
	t.Run("explicit-zero", func(t *testing.T) {
		setupIntake(t)
		b, in := formTUploadTest(t, "2026-09", "synthetic.csv", []byte(formTCSVHeader+"SYN-A,Sample,2026-09,0,0,INR,2,0,days\n"), 1, 2, false)
		r, _ := formTResolverTest(t, b, in)
		p := formTProjectTest(t, r, formTMonthlyDraftTest(b))
		f, ok := formTFactTest(p, "pilot.basic_plus_da")
		if !ok || f.State != "PRESENT_ZERO" {
			t.Fatal("explicit witnessed zero lost")
		}
	})
}

func TestFormTReviewedDailyWideAndLongCalendarKeys(t *testing.T) {
	for _, tc := range []struct {
		period, last string
		days         int
	}{{"2023-02", "2023-02-28", 28}, {"2024-02", "2024-02-29", 29}, {"2026-04", "2026-04-30", 30}, {"2026-07", "2026-07-31", 31}} {
		t.Run(tc.period, func(t *testing.T) {
			setupIntake(t)
			raw := "Employee,Period,Date,Code\nSYN-A," + tc.period + "," + tc.last + ",P\n"
			b, in := formTUploadTest(t, tc.period, "daily.csv", []byte(raw), 1, 2, false)
			r, a := formTResolverTest(t, b, in)
			binding := formTBindingTest(b.Tables[0], "pilot.attendance_code", "Code")
			binding.DateColumnID = formTTestColumn(b.Tables[0], "Date")
			binding.Dictionary = a.dictionaries[0].Pin
			p := formTProjectTest(t, r, FormTMappingReviewDraft{[]FormTTableReview{{TableID: b.Tables[0].ID, Bindings: []FormTBinding{binding}}}})
			f, ok := formTFactTest(p, "pilot.attendance_code")
			count := formTRequirementTest(p, "pilot.attendance_code")
			if !ok || f.Key.Date != tc.last || count.Required != tc.days || count.Present != 1 || count.Missing != tc.days-1 || count.NotInMonth != 31-tc.days {
				t.Fatal("daily date/calendar identity failed")
			}
		})
	}
	t.Run("wide", func(t *testing.T) {
		setupIntake(t)
		b, in := formTUploadTest(t, "2024-02", "wide.csv", []byte("Employee,Period,Day1,Day29\nSYN-A,2024-02,P,A\n"), 1, 2, false)
		r, a := formTResolverTest(t, b, in)
		tr := FormTTableReview{TableID: b.Tables[0].ID}
		for _, x := range [][2]string{{"Day1", "2024-02-01"}, {"Day29", "2024-02-29"}} {
			binding := formTBindingTest(b.Tables[0], "pilot.attendance_code", x[0])
			binding.DateLiteral = x[1]
			binding.Dictionary = a.dictionaries[0].Pin
			tr.Bindings = append(tr.Bindings, binding)
		}
		p := formTProjectTest(t, r, FormTMappingReviewDraft{[]FormTTableReview{tr}})
		if len(p.Facts) != 2 || p.Facts[0].Key.Date == p.Facts[1].Key.Date {
			t.Fatal("wide columns collapsed")
		}
		bad := tr
		bad.Bindings = append([]FormTBinding{}, tr.Bindings...)
		bad.Bindings[1].DateLiteral = "2024-02-30"
		if _, e := r.ReviewMappings(context.Background(), r.Pins(), FormTMappingReviewDraft{[]FormTTableReview{bad}}); e == nil {
			t.Fatal("invalid literal date approved")
		}
	})
	for _, date := range []string{"2023-02-29", "2026-10-01", "45000"} {
		t.Run("invalid-"+date, func(t *testing.T) {
			setupIntake(t)
			b, in := formTUploadTest(t, "2026-09", "daily.csv", []byte("Employee,Period,Date,Code\nSYN-A,2026-09,"+date+",P\n"), 1, 2, false)
			r, a := formTResolverTest(t, b, in)
			binding := formTBindingTest(b.Tables[0], "pilot.attendance_code", "Code")
			binding.DateColumnID = formTTestColumn(b.Tables[0], "Date")
			binding.Dictionary = a.dictionaries[0].Pin
			p := formTProjectTest(t, r, FormTMappingReviewDraft{[]FormTTableReview{{TableID: b.Tables[0].ID, Bindings: []FormTBinding{binding}}}})
			if len(p.Facts) != 0 || p.Readiness.ReasonCounts["SOURCE_DATE_OUTSIDE_PERIOD_OR_INVALID"] != 1 {
				t.Fatal("invalid date accepted or hidden as out-of-month calendar slot")
			}
		})
	}
}

func TestFormTReviewedCrosswalkPopulationAndDuplicateBoundaries(t *testing.T) {
	for _, name := range []string{"missing-establishment", "overlap", "gap", "population-incomplete", "population-extra", "row-extra"} {
		t.Run(name, func(t *testing.T) {
			setupIntake(t)
			b, in := formTUploadTest(t, "2026-09", "synthetic.csv", []byte(formTCSVHeader+"SYN-A,Sample,2026-09,1,2,INR,2,3,days\n"), 1, 2, false)
			r, a := formTResolverTest(t, b, in)
			switch name {
			case "missing-establishment":
				a.crosswalk.Content.Establishments = nil
			case "overlap":
				extra := a.crosswalk.Content.Establishments[0]
				extra.EffectiveFrom = "2026-09-10"
				a.crosswalk.Content.Establishments = append(a.crosswalk.Content.Establishments, extra)
			case "gap":
				a.crosswalk.Content.Employees[0].EffectiveFrom = "2026-09-02"
			case "population-incomplete":
				a.crosswalk.Content.CompleteForExplicitSelection = false
			case "population-extra":
				extra := a.crosswalk.Content.Population[0]
				extra.EmployeeID = "unseen-synthetic"
				a.crosswalk.Content.Population = append(a.crosswalk.Content.Population, extra)
			case "row-extra":
				extra := a.crosswalk.Content.Rows[0]
				extra.Row = 500
				a.crosswalk.Content.Rows = append(a.crosswalk.Content.Rows, extra)
			}
			a.crosswalk.Pin.Digest = digest(a.crosswalk.Content)
			p := formTProjectTest(t, r, formTMonthlyDraftTest(b))
			if p.Readiness.PopulationState != "INCOMPLETE" || p.Readiness.PopulationDenominatorKnown || p.Readiness.DataState != "BLOCKED" {
				t.Fatal("incomplete crosswalk/population considered complete")
			}
		})
	}
	t.Run("two-employees-no-truncation", func(t *testing.T) {
		setupIntake(t)
		b, in := formTUploadTest(t, "2026-09", "two.csv", []byte(formTCSVHeader+"SYN-A,Sample A,2026-09,1,2,INR,2,3,days\nSYN-B,Sample B,2026-09,4,5,INR,2,6,days\n"), 1, 3, false)
		r, _ := formTResolverTest(t, b, in)
		p := formTProjectTest(t, r, formTMonthlyDraftTest(b))
		if len(p.Population) != 2 || p.ResolvedRows != 2 || len(p.Facts) != 12 || p.Readiness.ReasonCounts["CURRENT_TEMPLATE_CAPACITY_ONE"] != 1 || p.Readiness.PreparationAllowed {
			t.Fatal("population silently truncated")
		}
	})
	t.Run("duplicate-full-key", func(t *testing.T) {
		setupIntake(t)
		row := "SYN-A,Sample,2026-09,1,2,INR,2,3,days\n"
		b, in := formTUploadTest(t, "2026-09", "duplicates.csv", []byte(formTCSVHeader+row+row), 1, 3, false)
		r, _ := formTResolverTest(t, b, in)
		p := formTProjectTest(t, r, formTMonthlyDraftTest(b))
		if len(p.Facts) != 0 || p.Readiness.ReasonCounts["DUPLICATE_FULL_GRAIN_KEY"] == 0 {
			t.Fatal("duplicate selected subset silently collapsed")
		}
	})
}

func TestFormTReviewedTemplateLegacyAndAdmissionBoundaries(t *testing.T) {
	t.Run("blank-template", func(t *testing.T) {
		setupIntake(t)
		b, in := formTUploadTest(t, "2026-09", "template.csv", []byte(formTCSVHeader), 1, 1, true)
		r, _ := formTResolverTest(t, b, in)
		p := formTProjectTest(t, r, FormTMappingReviewDraft{[]FormTTableReview{{TableID: b.Tables[0].ID}}})
		if len(p.Facts) != 0 || p.Readiness.DataState != "BLOCKED" || p.Readiness.PopulationDenominatorKnown || p.Readiness.ResolvedPopulationCount != 0 {
			t.Fatal("template generated facts")
		}
		for _, c := range p.Readiness.Requirements {
			if c.Required != 0 || c.Present != 0 || c.Missing != 0 {
				t.Fatal("unknown population invented denominator")
			}
		}
	})
	t.Run("legacy-approval-is-insufficient", func(t *testing.T) {
		setupIntake(t)
		b, in := formTUploadTest(t, "2026-09", "synthetic.csv", []byte(formTCSVHeader+"SYN-A,Sample,2026-09,1,2,INR,2,3,days\n"), 1, 2, false)
		r, _ := formTResolverTest(t, b, in)
		if !b.Tables[0].Approved {
			t.Fatal("test lacks actual legacy approval")
		}
		if r.WithReviewedFacts(context.Background(), r.Pins(), func(FormTFactProjection) error { return nil }) == nil {
			t.Fatal("Approved bypassed semantic review")
		}
		bad := formTClone(*b)
		bad.Tables[0].Rows[0].Values[formTTestColumn(bad.Tables[0], "Basic")] = "999"
		if _, e := verifyFormTSyntheticSource(bad, *in, 1); e == nil {
			t.Fatal("retained row mutation accepted")
		}
		bad = formTClone(*b)
		bad.Tables[0].RawCells["2:4"] = SourceCell{CellType: "csv_text", RawValue: "999", LexicalValue: "999", Presence: "value", HasValue: true}
		if _, e := verifyFormTSyntheticSource(bad, *in, 1); e == nil {
			t.Fatal("cached raw-cell mutation accepted")
		}
		changed := formTClone(*in)
		changed.Sources[0].Raw = []byte("other source")
		if _, e := verifyFormTSyntheticSource(*b, changed, 1); e == nil {
			t.Fatal("original byte replacement accepted")
		}
	})
	t.Run("review-rollback-and-mandate", func(t *testing.T) {
		setupIntake(t)
		b, in := formTUploadTest(t, "2026-09", "synthetic.csv", []byte(formTCSVHeader+"SYN-A,Sample,2026-09,1,2,INR,2,3,days\n"), 1, 2, false)
		r, a := formTResolverTest(t, b, in)
		pins := r.Pins()
		a.failAfter = true
		if _, e := r.ReviewMappings(context.Background(), pins, formTMonthlyDraftTest(b)); e == nil || r.Pins() != pins || len(r.history) != 0 {
			t.Fatal("failed review committed receipt")
		}
		a.failAfter = false
		a.grant.Subject = ""
		if _, e := r.ReviewMappings(context.Background(), pins, formTMonthlyDraftTest(b)); e == nil {
			t.Fatal("missing authenticated reviewer accepted")
		}
	})
}

func TestFormTReviewedPublicCountsAreAllowlisted(t *testing.T) {
	setupIntake(t)
	b, in := formTUploadTest(t, "2026-09", "synthetic-private-name.csv", []byte(formTCSVHeader+"SYN-PRIVATE-ID,Private Synthetic Name,2026-09,81234.56,2,INR,2,3,days\n"), 1, 2, false)
	r, a := formTResolverTest(t, b, in)
	_ = formTProjectTest(t, r, formTMonthlyDraftTest(b))
	var public FormTPublicReadiness
	if e := r.WithReadiness(context.Background(), r.Pins(), func(p FormTPublicReadiness) error { public = p; return nil }); e != nil {
		t.Fatal(e)
	}
	raw, _ := json.Marshal(public)
	for _, forbidden := range []string{"SYN-PRIVATE-ID", "Private Synthetic Name", "81234.56", "synthetic-private-name.csv", b.Tables[0].ID, b.Tables[0].FileHash, "source_row", "raw_representation", "source_digest", "snapshot_pins"} {
		if strings.Contains(string(raw), forbidden) {
			t.Fatal("private source content escaped counts projection")
		}
	}
	if len(public.OpaqueReadinessToken) != 64 || a.purposes[len(a.purposes)-1] != FormTReadinessPurpose {
		t.Fatal("dedicated readiness purpose/token absent")
	}
}

func TestFormTReviewedXLSXLiteralTypesAndUnits(t *testing.T) {
	for _, tc := range []struct {
		name, value, styles, reason string
		present                     bool
	}{
		{"literal", `<c r="D2"><v>123.40</v></c>`, "", "", true},
		{"percent", `<c r="D2" s="1"><v>0.1</v></c>`, formatStyles(9, ""), "UNIT_TRANSFORM_UNSUPPORTED", false},
		{"date-serial", `<c r="D2" s="1"><v>45000</v></c>`, formatStyles(14, ""), "UNIT_TRANSFORM_UNSUPPORTED", false},
		{"boolean", `<c r="D2" t="b"><v>0</v></c>`, "", "UNIT_TRANSFORM_UNSUPPORTED", false},
		{"blank", `<c r="D2"/>`, "", "SOURCE_VALUE_MISSING", false},
		{"empty-string", `<c r="D2" t="inlineStr"><is><t></t></is></c>`, "", "SOURCE_VALUE_MISSING", false},
		{"absent", ``, "", "SOURCE_CELL_ABSENT", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			setupIntake(t)
			header := "<row r=\"1\">"
			for i, label := range []string{"Employee", "Name", "Period", "Basic", "DA", "Currency", "Scale", "Days", "Unit"} {
				header += fmt.Sprintf(`<c r="%c1" t="inlineStr"><is><t>%s</t></is></c>`, 'A'+rune(i), label)
			}
			header += "</row>"
			row := `<row r="2"><c r="A2" t="inlineStr"><is><t>SYN-X</t></is></c><c r="B2" t="inlineStr"><is><t>Synthetic XLSX</t></is></c><c r="C2" t="inlineStr"><is><t>2026-09</t></is></c>` + tc.value + `<c r="E2"><v>5</v></c><c r="F2" t="inlineStr"><is><t>INR</t></is></c><c r="G2"><v>2</v></c><c r="H2"><v>3</v></c><c r="I2" t="inlineStr"><is><t>days</t></is></c></row>`
			raw := qaBook(t, header+row, "")
			if tc.styles != "" {
				raw = qaRewrite(t, raw, "xl/styles.xml", tc.styles)
			}
			b, in := formTUploadTest(t, "2026-09", "synthetic.xlsx", raw, 1, 2, false)
			r, _ := formTResolverTest(t, b, in)
			p := formTProjectTest(t, r, formTMonthlyDraftTest(b))
			f, ok := formTFactTest(p, "pilot.basic_wages")
			if ok != tc.present {
				t.Fatal("XLSX literal/format eligibility mismatch")
			}
			if tc.reason != "" && p.Readiness.ReasonCounts[tc.reason] == 0 {
				t.Fatal("XLSX evidence reason missing")
			}
			if ok {
				w := f.Witnesses[len(f.Witnesses)-1]
				if f.Value.Text != "123.40" || w.Raw.RawValue != "123.40" || w.FormatEvidence == nil || w.Date1904 == nil || *w.Date1904 || w.FormulaStatus != "NOT_A_FORMULA" || !formTPinOK(w.ParserAdmission) {
					t.Fatal("XLSX raw/format/epoch/admission witness missing")
				}
			}
		})
	}
}

func TestFormTReviewedReceiptBindsCrosswalkAndSelectorSemantics(t *testing.T) {
	setupIntake(t)
	b, in := formTUploadTest(t, "2026-09", "synthetic.csv", []byte(formTCSVHeader+"SYN-A,Sample,2026-09,1,2,INR,2,3,days\n"), 1, 2, false)
	first, a := formTResolverTest(t, b, in)
	second, badapters := formTResolverTest(t, b, in)
	_ = a
	badapters.crosswalk.Content.Employees[0].EmployeeID = "different-canonical-employee"
	badapters.crosswalk.Content.Population[0].EmployeeID = "different-canonical-employee"
	badapters.crosswalk.Pin.Digest = digest(badapters.crosswalk.Content)
	p1 := formTProjectTest(t, first, formTMonthlyDraftTest(b))
	p2 := formTProjectTest(t, second, formTMonthlyDraftTest(b))
	f1, _ := formTFactTest(p1, "pilot.employee_id")
	f2, _ := formTFactTest(p2, "pilot.employee_id")
	if f1.SemanticBasisReceipt.Digest == f2.SemanticBasisReceipt.Digest || f1.Key.EmployeeID == f2.Key.EmployeeID {
		t.Fatal("review receipt did not bind trusted identity dependency")
	}
	for _, name := range []string{"same-column-components", "wrong-transform-pin", "unknown-semantic", "wrong-semantic-version", "mismatched-identity-selector", "missing-currency-selector"} {
		t.Run(name, func(t *testing.T) {
			d := formTMonthlyDraftTest(b)
			switch name {
			case "same-column-components":
				d.Tables[0].Bindings[3].ColumnID = d.Tables[0].Bindings[2].ColumnID
			case "wrong-transform-pin":
				d.Tables[0].Components[0].TransformPin.Digest = digest("other transform")
			case "unknown-semantic":
				d.Tables[0].Bindings[0].SemanticID = "invented.gross"
			case "wrong-semantic-version":
				d.Tables[0].Bindings[0].SemanticVersion = "unreviewed"
			case "mismatched-identity-selector":
				d.Tables[0].Bindings[1].EmployeeColumnID = d.Tables[0].Bindings[1].ColumnID
			case "missing-currency-selector":
				d.Tables[0].Bindings[2].CurrencyColumnID = ""
			}
			if _, e := first.ReviewMappings(context.Background(), first.Pins(), d); e == nil {
				t.Fatal("invalid selector contract accepted")
			}
		})
	}
}

func TestFormTReviewedTableScopedComponentsAndNoDateReplication(t *testing.T) {
	t.Run("disjoint-selected-tables", func(t *testing.T) {
		setupIntake(t)
		in := discoverFixture(t, formTCSVHeader+"SYN-A,Sample A,2026-09,1,2,INR,2,3,days\n\n"+formTCSVHeader+"SYN-B,Sample B,2026-09,4,5,INR,2,6,days\n")
		req := confirmationFor(in, 1, 2)
		req.Sources[0].Selection.Tables = append(req.Sources[0].Selection.Tables, HeaderSelection{SheetID: "sheet-1", HeaderRow: 4, FirstDataRow: 5, LastDataRow: 5, FirstColumn: 1, LastColumn: 9})
		if w := postConfirmation(in, "demo", req); w.Code != 201 {
			t.Fatalf("multi-table selection %d", w.Code)
		}
		b := store.Batches[in.BatchID]
		r, _ := formTResolverTest(t, b, in)
		d := FormTMappingReviewDraft{}
		for _, table := range b.Tables {
			local := *b
			local.Tables = []Table{table}
			d.Tables = append(d.Tables, formTMonthlyDraftTest(&local).Tables[0])
		}
		p := formTProjectTest(t, r, d)
		if p.Readiness.ReasonCounts["COMPONENT_ROLE_OR_UNIT_MISMATCH"] != 0 || len(p.Facts) != 12 || formTRequirementTest(p, "pilot.basic_plus_da").Present != 2 {
			t.Fatal("table-scoped component rule escaped its members")
		}
	})
	t.Run("one-literal-cannot-fill-two-dates", func(t *testing.T) {
		setupIntake(t)
		b, in := formTUploadTest(t, "2026-09", "daily.csv", []byte("Employee,Period,Code\nSYN-A,2026-09,P\n"), 1, 2, false)
		r, a := formTResolverTest(t, b, in)
		binding := formTBindingTest(b.Tables[0], "pilot.attendance_code", "Code")
		binding.Dictionary = a.dictionaries[0].Pin
		binding.DateLiteral = "2026-09-01"
		second := binding
		second.DateLiteral = "2026-09-02"
		if _, e := r.ReviewMappings(context.Background(), r.Pins(), FormTMappingReviewDraft{[]FormTTableReview{{TableID: b.Tables[0].ID, Bindings: []FormTBinding{binding, second}}}}); e == nil {
			t.Fatal("one source literal replicated across dates")
		}
	})
}

func TestFormTReviewedDictionaryCannotCreateBlankFacts(t *testing.T) {
	for _, code := range []string{" ", "\t", "\n", strings.Repeat("P", 65)} {
		t.Run(fmt.Sprintf("invalid-code-%x", []byte(code)[:min(2, len(code))]), func(t *testing.T) {
			setupIntake(t)
			b, in := formTUploadTest(t, "2026-09", "daily.csv", []byte("Employee,Period,Code\nSYN-A,2026-09,P\n"), 1, 2, false)
			r, a := formTResolverTest(t, b, in)
			a.dictionaries[0].Codes["P"] = code
			a.dictionaries[0].Pin.Digest = digest(a.dictionaries[0].Codes)
			binding := formTBindingTest(b.Tables[0], "pilot.attendance_code", "Code")
			binding.Dictionary = a.dictionaries[0].Pin
			binding.DateLiteral = "2026-09-01"
			if _, e := r.ReviewMappings(context.Background(), r.Pins(), FormTMappingReviewDraft{[]FormTTableReview{{TableID: b.Tables[0].ID, Bindings: []FormTBinding{binding}}}}); e == nil {
				t.Fatal("dictionary created blank/unsupported typed fact")
			}
		})
	}
}
