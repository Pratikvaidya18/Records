package collectionplan

import (
	"encoding/json"
	"errors"
	"math/rand"
	"os"
	"reflect"
	"strings"
	"testing"
)

// All catalogs and legal/commercial labels in this file are synthetic test-only
// fixtures. They are not approved products, laws, or requirement definitions.
func fixture() Request {
	target := Target{Scope: Scope{"test-tenant", "test-client", "test-entity", "test-establishment"}, Period: Period{"2026-10-01", "2026-11-01"}}
	r1, r2 := Pin{"fixture-register-a", "v1"}, Pin{"fixture-register-b", "v1"}
	base, extended := Pin{"fixture-pack-a", "v1"}, Pin{"fixture-pack-b", "v1"}
	r := Request{SnapshotID: "synthetic-snapshot-v1", Schema: SchemaVersion, ValidationVersion: "test-validation-v1", Universe: Universe{true, "synthetic-universe-evidence"}, Targets: []Target{target}, SelectedPacks: []Pin{base, extended}, PurchasedPacks: []Pin{base},
		Catalog: Catalog{Pin: Pin{"synthetic-test-only", "v1"}, TestOnly: true,
			Grains: []GrainDefinition{{"employee_month", []string{"employee_id"}}, {"employee_day", []string{"employee_id", "date"}}},
			Registers: []Register{
				{r1, "fixture-law-a", "fixture-jurisdiction-a", []Clause{{ID: "name-and-pay", GrainID: "employee_month", Mode: AllOf, FieldIDs: []string{"employee_name", "gross_wages"}}, {ID: "optional-remarks", GrainID: "employee_month", Mode: AllOf, FieldIDs: []string{"remarks"}, Optional: true}}},
				{r2, "fixture-law-b", "fixture-jurisdiction-b", []Clause{{ID: "pay-and-attendance", GrainID: "employee_month", Mode: AllOf, FieldIDs: []string{"gross_wages", "attendance_days"}}}},
			}, Packs: []Pack{{base, []Pin{r1}}, {extended, []Pin{r1, r2}}}},
		Populations: []Population{{Target: target, GrainID: "employee_month", RecordKeys: []string{"record-001", "record-002"}, Complete: true, EvidenceRef: "synthetic-roster-evidence", ValidationVersion: "test-validation-v1"}},
	}
	for _, id := range []string{"employee_id", "employee_name", "gross_wages", "attendance_days", "remarks", "date", "reference_a", "reference_b"} {
		r.Catalog.Fields = append(r.Catalog.Fields, FieldDefinition{id, "fixture-semantic-v1", "Synthetic test meaning for " + id, "string", "test-unit"})
	}
	for _, reg := range []Pin{r1, r2} {
		r.Assessments = append(r.Assessments, Assessment{DecisionVersion: "synthetic-decision-v1", Register: reg, Target: target, Applicability: Applicable, ApplicabilityEvidence: "fixture-applicability", Qualification: Qualified, QualificationEvidence: "fixture-qualification", Generator: Supported, GeneratorEvidence: "fixture-renderer"})
	}
	for _, record := range r.Populations[0].RecordKeys {
		confirm(&r, target, "employee_month", record, "employee_id")
	}
	return r
}
func confirm(r *Request, target Target, grain, record, field string) {
	r.Fields = append(r.Fields, FieldState{Key: FieldKey{target, grain, record, field}, State: Confirmed, ValuePresent: true, SemanticVersion: "fixture-semantic-v1", ValidationVersion: r.ValidationVersion, EvidenceRef: "synthetic-field-evidence"})
}
func complete(r *Request) {
	for _, record := range r.Populations[0].RecordKeys {
		for _, field := range []string{"employee_name", "gross_wages", "attendance_days"} {
			confirm(r, r.Targets[0], "employee_month", record, field)
		}
	}
}
func mustBuild(t *testing.T, r Request) Plan {
	t.Helper()
	p, err := Build(r)
	if err != nil {
		t.Fatal(err)
	}
	return p
}
func result(t *testing.T, p Plan, pin Pin, target Target) RegisterResult {
	t.Helper()
	for _, r := range p.Registers {
		if r.Register == pin && r.Target == target {
			return r
		}
	}
	t.Fatal("register result absent")
	return RegisterResult{}
}
func hasGap(p Plan, key FieldKey) bool {
	for _, g := range p.Gaps {
		if g.Key == key {
			return true
		}
	}
	return false
}

func TestOverlappingPacksUnionAndGapsDeduplicate(t *testing.T) {
	r := fixture()
	p := mustBuild(t, r)
	if len(p.TemplateColumns) != 4 {
		t.Fatalf("want identity plus three shared fields, got %d", len(p.TemplateColumns))
	}
	if len(p.Gaps) != 6 {
		t.Fatalf("want three missing fields for two rows, got %d", len(p.Gaps))
	}
	for _, gap := range p.Gaps {
		if gap.Key.FieldID == "gross_wages" && len(gap.RequiredBy) != 2 {
			t.Fatal("shared gap lost a requirement")
		}
		if gap.Key.FieldID == "employee_id" {
			t.Fatal("confirmed join key was recollected")
		}
		if len(gap.JoinContext) != 1 || !gap.JoinContext[0].ReuseConfirmed {
			t.Fatal("confirmed join context not preserved")
		}
	}
	if len(p.PreserveConfirmed) != 2 || p.UpdatePolicy != "fill_unresolved_only_preserve_confirmed" {
		t.Fatal("confirmed evidence must be preserved")
	}
	if p.Summary.ApplicableTotal == nil || *p.Summary.ApplicableTotal != 2 {
		t.Fatal("expected distinct law-specific register instances")
	}
}
func TestOptionalFieldsDoNotAffectReadiness(t *testing.T) {
	r := fixture()
	complete(&r)
	p := mustBuild(t, r)
	if p.Summary.DataReadyApplicable != 2 || len(p.Gaps) != 0 {
		t.Fatalf("optional remarks blocked readiness: %+v", p)
	}
	for _, c := range p.TemplateColumns {
		if c.FieldID == "remarks" {
			t.Fatal("optional field included as required collection")
		}
	}
}
func TestApplicableUnpaidAndUnselectedRemainVisible(t *testing.T) {
	r := fixture()
	complete(&r)
	r.SelectedPacks = r.SelectedPacks[:1]
	p := mustBuild(t, r)
	x := result(t, p, r.Catalog.Registers[1].Pin, r.Targets[0])
	if x.Selected || x.Purchased || x.Applicability != Applicable || x.DataReady != Ready || !x.Generatable {
		t.Fatalf("commercial selection altered applicability/readiness: %+v", x)
	}
	if p.Summary.KnownApplicable != 2 || p.Summary.ApplicableOutsideSelection != 1 || p.Summary.ApplicableNotPurchased != 1 {
		t.Fatal("unpaid applicable register disappeared")
	}
	for _, c := range p.TemplateColumns {
		if c.FieldID == "attendance_days" {
			t.Fatal("unselected pack expanded requested collection")
		}
	}
}
func TestSelectedUnpaidStillCollectsApplicableGaps(t *testing.T) {
	r := fixture()
	r.PurchasedPacks = nil
	p := mustBuild(t, r)
	if len(p.Gaps) != 6 || p.Summary.ApplicableNotPurchased != 2 {
		t.Fatal("payment status hid required information")
	}
}
func TestUnknownApplicabilityKeepsDenominatorUnknown(t *testing.T) {
	for _, state := range []Applicability{ApplicabilityUnknown, ApplicabilityUnsupported} {
		t.Run(string(state), func(t *testing.T) {
			r := fixture()
			complete(&r)
			r.Assessments[1].Applicability = state
			p := mustBuild(t, r)
			if p.Summary.ApplicableTotal != nil || p.Summary.KnownApplicable != 1 || p.Summary.DataReadyApplicable != 1 || p.Summary.UnknownApplicability != 1 {
				t.Fatalf("invented denominator: %+v", p.Summary)
			}
			if len(p.Decisions) != 1 || p.Decisions[0].Code != "applicability_unresolved" {
				t.Fatal("applicability decision gap absent")
			}
			if result(t, p, r.Catalog.Registers[1].Pin, r.Targets[0]).Generatable {
				t.Fatal("unknown applicability marked generatable")
			}
		})
	}
}
func TestPartialUniverseAndOmittedAssessmentFailClosed(t *testing.T) {
	r := fixture()
	r.Universe = Universe{}
	p := mustBuild(t, r)
	if p.Summary.ApplicableTotal != nil {
		t.Fatal("partial catalog produced exact denominator")
	}
	r = fixture()
	r.Assessments = r.Assessments[:1]
	p = mustBuild(t, r)
	if p.Summary.ApplicableTotal != nil || p.Summary.UnknownApplicability != 1 {
		t.Fatal("omitted assessment was treated as not applicable")
	}
}
func TestNotApplicableDoesNotCreateCollectionGaps(t *testing.T) {
	r := fixture()
	r.Assessments[1].Applicability = NotApplicable
	p := mustBuild(t, r)
	if p.Summary.ApplicableTotal == nil || *p.Summary.ApplicableTotal != 1 {
		t.Fatal("wrong applicability denominator")
	}
	for _, gap := range p.Gaps {
		if gap.Key.FieldID == "attendance_days" {
			t.Fatal("nonapplicable requirement collected")
		}
	}
}
func TestDifferentPeriodsAndScopesCannotReuseEvidence(t *testing.T) {
	for _, dimension := range []string{"tenant", "client", "entity", "establishment", "period"} {
		t.Run(dimension, func(t *testing.T) {
			r := fixture()
			complete(&r)
			other := r.Targets[0]
			switch dimension {
			case "tenant":
				other.Scope.TenantID = "other"
			case "client":
				other.Scope.ClientID = "other"
			case "entity":
				other.Scope.EntityID = "other"
			case "establishment":
				other.Scope.EstablishmentID = "other"
			case "period":
				other.Period = Period{"2026-11-01", "2026-12-01"}
			}
			r.Targets = append(r.Targets, other)
			pop := r.Populations[0]
			pop.Target = other
			r.Populations = append(r.Populations, pop)
			for _, a := range append([]Assessment(nil), r.Assessments...) {
				a.Target = other
				r.Assessments = append(r.Assessments, a)
			}
			p := mustBuild(t, r)
			if p.Summary.DataReadyApplicable != 2 || p.Summary.KnownApplicable != 4 {
				t.Fatal("scope/period instances collapsed")
			}
			for _, reg := range r.Catalog.Registers {
				if result(t, p, reg.Pin, other).DataReady != Incomplete {
					t.Fatal("different scope reused field evidence")
				}
			}
			for _, gap := range p.Gaps {
				if gap.Key.Target != other {
					t.Fatal("confirmed original scope was recollected")
				}
			}
		})
	}
}
func TestWrongGrainCannotSatisfyRequirement(t *testing.T) {
	r := fixture()
	complete(&r)
	for i := range r.Fields {
		if r.Fields[i].Key.FieldID == "gross_wages" {
			r.Fields[i].Key.GrainID = "employee_day"
		}
	}
	p := mustBuild(t, r)
	if p.Summary.DataReadyApplicable != 0 || len(p.Gaps) != 2 {
		t.Fatal("daily source evidence satisfied monthly requirement")
	}
}
func TestHeaderPresenceAndBlankValuesNeverMeanComplete(t *testing.T) {
	r := fixture()
	p := mustBuild(t, r)
	if p.Summary.DataReadyApplicable != 0 || len(p.Gaps) != 6 {
		t.Fatal("field definitions were treated as row values")
	}
	complete(&r)
	for i := range r.Fields {
		if r.Fields[i].Key.FieldID == "gross_wages" {
			r.Fields[i].ValuePresent = false
		}
	}
	p = mustBuild(t, r)
	if len(p.Gaps) != 2 {
		t.Fatal("blank confirmed values incorrectly counted")
	}
	for _, g := range p.Gaps {
		if g.Reason != "blank_value" {
			t.Fatal("blank reason lost")
		}
	}
}
func TestAllUnresolvedFieldStatesRemainGaps(t *testing.T) {
	for _, state := range []ValueState{Missing, Invalid, Unmapped, Unverified, Cached} {
		t.Run(string(state), func(t *testing.T) {
			r := fixture()
			complete(&r)
			for i := range r.Fields {
				if r.Fields[i].Key.FieldID == "gross_wages" {
					r.Fields[i].State = state
				}
			}
			p := mustBuild(t, r)
			if len(p.Gaps) != 2 || p.Summary.DataReadyApplicable != 0 {
				t.Fatalf("%s counted as confirmed", state)
			}
			for _, g := range p.Gaps {
				if g.State != state {
					t.Fatal("field state not retained")
				}
			}
		})
	}
}
func TestStaleOrUnprovedFieldEvidenceRequiresRevalidation(t *testing.T) {
	for _, change := range []string{"validation", "semantic", "evidence"} {
		t.Run(change, func(t *testing.T) {
			r := fixture()
			complete(&r)
			for i := range r.Fields {
				if r.Fields[i].Key.FieldID != "gross_wages" {
					continue
				}
				switch change {
				case "validation":
					r.Fields[i].ValidationVersion = "older"
				case "semantic":
					r.Fields[i].SemanticVersion = "older"
				case "evidence":
					r.Fields[i].EvidenceRef = ""
				}
			}
			p := mustBuild(t, r)
			if len(p.Gaps) != 2 {
				t.Fatal("unproved evidence was accepted")
			}
			for _, g := range p.Gaps {
				if g.State != Unverified {
					t.Fatal("must require revalidation")
				}
			}
		})
	}
}
func TestPopulationMustBeKnownIncludingZeroRecords(t *testing.T) {
	r := fixture()
	complete(&r)
	r.Populations = nil
	p := mustBuild(t, r)
	if p.Summary.DataReadyApplicable != 0 || len(p.Decisions) != 2 || len(p.Gaps) != 0 {
		t.Fatal("unknown population became empty complete population")
	}
	r = fixture()
	r.Populations[0].RecordKeys = nil
	r.Fields = nil
	p = mustBuild(t, r)
	if p.Summary.DataReadyApplicable != 2 {
		t.Fatal("evidenced zero population should be supported")
	}
	r.Populations[0].ValidationVersion = "old"
	p = mustBuild(t, r)
	if p.Summary.DataReadyApplicable != 0 {
		t.Fatal("stale zero population accepted")
	}
}
func TestStalePopulationDoesNotRequestStaleRows(t *testing.T) {
	r := fixture()
	r.Populations[0].ValidationVersion = "old"
	p := mustBuild(t, r)
	if len(p.Gaps) != 0 || len(p.Decisions) != 2 {
		t.Fatal("stale population emitted row collection requests")
	}
}
func TestUnknownConditionIsExplicitAndFalseConditionDoesNotCollect(t *testing.T) {
	r := fixture()
	complete(&r)
	reg := &r.Catalog.Registers[0]
	reg.Clauses = append(reg.Clauses, Clause{ID: "conditional-reference", GrainID: "employee_month", Mode: AllOf, FieldIDs: []string{"reference_a"}, ConditionID: "fixture-trigger"})
	p := mustBuild(t, r)
	if len(p.Gaps) != 0 || len(p.Decisions) != 2 || result(t, p, reg.Pin, r.Targets[0]).DataReady != ReadinessUnknown {
		t.Fatal("unknown condition invented required data")
	}
	for i, record := range r.Populations[0].RecordKeys {
		truth := False
		if i == 0 {
			truth = True
		}
		r.Conditions = append(r.Conditions, ConditionDecision{Register: reg.Pin, Target: r.Targets[0], ConditionID: "fixture-trigger", GrainID: "employee_month", RecordKey: record, State: truth, EvidenceRef: "fixture-trigger-proof", ValidationVersion: r.ValidationVersion})
	}
	p = mustBuild(t, r)
	if len(p.Gaps) != 1 || p.Gaps[0].Key.FieldID != "reference_a" || p.Gaps[0].Key.RecordKey != "record-001" || len(p.Decisions) != 0 {
		t.Fatal("condition did not respect row-level evidence")
	}
}
func TestAlternativesRemainChoicesAndSharedChoicesDeduplicate(t *testing.T) {
	r := fixture()
	complete(&r)
	for i := range r.Catalog.Registers {
		r.Catalog.Registers[i].Clauses = append(r.Catalog.Registers[i].Clauses, Clause{ID: "reference-choice", GrainID: "employee_month", Mode: AnyOf, FieldIDs: []string{"reference_a", "reference_b"}})
	}
	p := mustBuild(t, r)
	if len(p.Gaps) != 0 || len(p.Alternatives) != 2 {
		t.Fatal("alternatives were forced individually or duplicated")
	}
	for _, a := range p.Alternatives {
		if a.Choose != 1 || len(a.Options) != 2 || len(a.RequiredBy) != 2 {
			t.Fatal("explicit choice or requiring registers lost")
		}
	}
	for _, record := range r.Populations[0].RecordKeys {
		confirm(&r, r.Targets[0], "employee_month", record, "reference_b")
	}
	p = mustBuild(t, r)
	if len(p.Alternatives) != 0 || p.Summary.DataReadyApplicable != 2 {
		t.Fatal("satisfied alternative still recollected")
	}
}
func TestMissingJoinKeysAreRequiredWithoutOverwritingConfirmedData(t *testing.T) {
	r := fixture()
	complete(&r)
	r.Fields = r.Fields[2:]
	p := mustBuild(t, r)
	if len(p.Gaps) != 2 || len(p.PreserveConfirmed) != 6 {
		t.Fatal("join-key gap not isolated")
	}
	for _, g := range p.Gaps {
		if g.Key.FieldID != "employee_id" {
			t.Fatal("confirmed values recollected")
		}
	}
}
func TestQualificationAndGeneratorAreIndependentOfData(t *testing.T) {
	r := fixture()
	complete(&r)
	r.Assessments[0].Qualification = QualificationUnknown
	r.Assessments[1].Generator = Unsupported
	p := mustBuild(t, r)
	if p.Summary.DataReadyApplicable != 2 {
		t.Fatal("qualification incorrectly changed data readiness")
	}
	for _, v := range p.Registers {
		if v.Generatable {
			t.Fatal("unqualified/unsupported register generatable")
		}
	}
}
func TestDuplicateSemanticConflictsAndStateAuthorityAreRejected(t *testing.T) {
	r := fixture()
	r.Catalog.Fields = append(r.Catalog.Fields, r.Catalog.Fields[0])
	if _, err := Build(r); err != nil {
		t.Fatal("identical field definitions should deduplicate")
	}
	r.Catalog.Fields[len(r.Catalog.Fields)-1].Unit = "conflicting-unit"
	if _, err := Build(r); err == nil || !strings.Contains(err.Error(), "semantic conflict") {
		t.Fatal("semantic collision was silently merged")
	}
	r = fixture()
	r.Fields = append(r.Fields, r.Fields[0])
	if _, err := Build(r); err == nil {
		t.Fatal("competing same-key evidence accepted")
	}
}
func TestMalformedPinsTargetsAndReferencesAreRejected(t *testing.T) {
	cases := []struct {
		name   string
		change func(*Request)
	}{
		{"stale pack", func(r *Request) { r.SelectedPacks[0].Version = "stale" }},
		{"unknown field", func(r *Request) { r.Catalog.Registers[0].Clauses[0].FieldIDs[0] = "unknown" }},
		{"scope missing", func(r *Request) { r.Targets[0].Scope.TenantID = "" }},
		{"reversed period", func(r *Request) { r.Targets[0].Period.End = "2026-09-01" }},
		{"unknown decision", func(r *Request) { r.Assessments[0].Applicability = "perhaps" }},
		{"unproved applicability", func(r *Request) { r.Assessments[0].ApplicabilityEvidence = "" }},
		{"unproved universe", func(r *Request) { r.Universe.EvidenceRef = "" }},
		{"duplicate population record", func(r *Request) { r.Populations[0].RecordKeys = []string{"same", "same"} }},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			r := fixture()
			c.change(&r)
			if _, err := Build(r); err == nil {
				t.Fatal("invalid request accepted")
			}
		})
	}
}
func TestDeterministicPlanAndRequestUnchanged(t *testing.T) {
	r := fixture()
	before, _ := json.Marshal(r)
	expected := mustBuild(t, r)
	after, _ := json.Marshal(r)
	if string(before) != string(after) {
		t.Fatal("Build mutated request")
	}
	for seed := int64(0); seed < 25; seed++ {
		rng := rand.New(rand.NewSource(seed))
		rng.Shuffle(len(r.Catalog.Fields), func(i, j int) { r.Catalog.Fields[i], r.Catalog.Fields[j] = r.Catalog.Fields[j], r.Catalog.Fields[i] })
		rng.Shuffle(len(r.Catalog.Registers), func(i, j int) {
			r.Catalog.Registers[i], r.Catalog.Registers[j] = r.Catalog.Registers[j], r.Catalog.Registers[i]
		})
		rng.Shuffle(len(r.Fields), func(i, j int) { r.Fields[i], r.Fields[j] = r.Fields[j], r.Fields[i] })
		rng.Shuffle(len(r.Populations[0].RecordKeys), func(i, j int) {
			r.Populations[0].RecordKeys[i], r.Populations[0].RecordKeys[j] = r.Populations[0].RecordKeys[j], r.Populations[0].RecordKeys[i]
		})
		if got := mustBuild(t, r); !reflect.DeepEqual(expected, got) {
			t.Fatalf("nondeterministic plan seed %d", seed)
		}
	}
}
func TestOpaqueIdentitySeparatorsNeverCollide(t *testing.T) {
	r := fixture()
	r.Targets[0].Scope.ClientID = "a|b"
	other := r.Targets[0]
	other.Scope.ClientID = "a"
	other.Scope.EntityID = "b|" + other.Scope.EntityID
	// Rebuild evidence references after changing the first target.
	for i := range r.Assessments {
		r.Assessments[i].Target = r.Targets[0]
	}
	r.Populations[0].Target = r.Targets[0]
	for i := range r.Fields {
		r.Fields[i].Key.Target = r.Targets[0]
	}
	r.Targets = append(r.Targets, other)
	p := mustBuild(t, r)
	if len(p.Registers) != 4 || p.Summary.UnknownApplicability != 2 {
		t.Fatal("opaque scoped identifiers collapsed")
	}
}
func TestExampleIsExplicitlySyntheticAndExecutable(t *testing.T) {
	data, err := os.ReadFile("testdata/example.request.json")
	if err != nil {
		t.Fatal(err)
	}
	var r Request
	if err := json.Unmarshal(data, &r); err != nil {
		t.Fatal(err)
	}
	if !r.Catalog.TestOnly {
		t.Fatal("example catalog is not labeled test-only")
	}
	p := mustBuild(t, r)
	if len(p.Gaps) != 1 || p.Gaps[0].Key.FieldID != "gross_wages" {
		t.Fatal("example gap differs from documented contract")
	}
}

func TestEmptyCatalogIsUnavailableNeverZeroOfZero(t *testing.T) {
	r := fixture()
	r.Catalog.Registers = nil
	if p, err := Build(r); !errors.Is(err, ErrCatalogUnavailable) || p.Schema != "" {
		t.Fatal("empty catalog produced a purported plan")
	}
}
