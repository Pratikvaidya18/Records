package main

// Separate, bounded synthetic v2 source admission. This file has no Store, HTTP,
// renderer, production authority, signing or statutory release behavior.
import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"interim-registers/decimal"
	"sort"
	"strings"
	"time"
)

var ErrFormTCompleteSource = errors.New("complete synthetic source review unavailable or stale")
var ErrFormTCompleteIncomplete = errors.New("complete synthetic source requirements are not satisfied")

type FormTCompleteSelector struct {
	TableID    string `json:"table_id"`
	TableRole  string `json:"table_role"`
	ColumnID   string `json:"source_column_id"`
	Label      string `json:"source_label"`
	Column     int    `json:"physical_column"`
	SemanticID string `json:"semantic_id"`
	Grain      string `json:"grain"`
	Unit       string `json:"unit"`
}
type FormTCompleteProposal struct {
	Schema                     string                  `json:"schema"`
	ProfileID                  string                  `json:"profile_id"`
	ProfileLabel               string                  `json:"profile_label"`
	BatchID                    string                  `json:"batch_id"`
	ExpectedBatchRevision      int                     `json:"expected_batch_revision"`
	ExpectedValidationRevision int                     `json:"expected_validation_revision"`
	Token                      string                  `json:"proposal_token"`
	Selectors                  []FormTCompleteSelector `json:"selectors"`
	SelectedRows               int                     `json:"selected_rows"`
	ScopeLabel                 string                  `json:"scope_label"`
	SyntheticOnly              bool                    `json:"synthetic_only"`
	IdentityQualified          bool                    `json:"identity_qualified"`
	Pins                       FormTSourcePins         `json:"pins"`
	DefinitionPin              FormTReceiptPin         `json:"definition_pin"`
	ProfilePin                 FormTReceiptPin         `json:"profile_pin"`
}
type FormTCompleteReceipt struct {
	ID             string `json:"id"`
	Version        int    `json:"version"`
	Encoding       string `json:"encoding"`
	CanonicalBytes []byte `json:"canonical_bytes_base64"`
	SHA256         string `json:"sha256"`
}
type FormTCompleteReviewContent struct {
	Schema        string                  `json:"schema"`
	ID            string                  `json:"review_id"`
	ClientID      string                  `json:"client_id"`
	BatchID       string                  `json:"batch_id"`
	IntakeID      string                  `json:"intake_id"`
	ProfileID     string                  `json:"profile_id"`
	ProposalToken string                  `json:"proposal_token"`
	Pins          FormTSourcePins         `json:"pins"`
	ProfilePin    FormTReceiptPin         `json:"profile_pin"`
	DefinitionPin FormTReceiptPin         `json:"definition_pin"`
	PolicyPin     FormTReceiptPin         `json:"policy_pin"`
	Selectors     []FormTCompleteSelector `json:"selectors"`
	Crosswalk     FormTCrosswalkReceipt   `json:"crosswalk"`
	Grant         FormTReviewerGrant      `json:"server_grant"`
	CreatedAt     string                  `json:"created_at"`
}
type FormTCompleteSourceReview struct {
	Content FormTCompleteReviewContent `json:"content"`
	Digest  string                     `json:"review_digest"`
	Receipt FormTCompleteReceipt       `json:"receipt"`
}
type FormTCompleteKey struct {
	TenantID             string `json:"tenant_id"`
	EntityID             string `json:"entity_id"`
	SiteID               string `json:"site_id"`
	EstablishmentID      string `json:"establishment_id"`
	EmployeeID           string `json:"employee_id"`
	Period               string `json:"period"`
	Date                 string `json:"date,omitempty"`
	EffectiveFrom        string `json:"effective_from,omitempty"`
	EffectiveToExclusive string `json:"effective_to_exclusive,omitempty"`
	EventID              string `json:"event_id,omitempty"`
	EventDate            string `json:"event_date,omitempty"`
	WagePeriod           string `json:"wage_period,omitempty"`
}
type FormTCompleteEdge struct {
	FactID string `json:"fact_id"`
	Role   string `json:"role"`
}
type FormTCompleteFact struct {
	ID                string              `json:"id"`
	SemanticID        string              `json:"semantic_id"`
	Version           string              `json:"semantic_version"`
	Grain             string              `json:"grain"`
	Key               FormTCompleteKey    `json:"key"`
	State             string              `json:"state"`
	Value             FormTTypedValue     `json:"value"`
	ValueWitnessIDs   []string            `json:"value_witness_ids"`
	ControlWitnessIDs []string            `json:"control_witness_ids"`
	Components        []FormTCompleteEdge `json:"components"`
	TransformID       string              `json:"transform_id"`
}
type FormTCompleteRequirement struct {
	ID         string           `json:"id"`
	SemanticID string           `json:"semantic_id"`
	Key        FormTCompleteKey `json:"key"`
	State      string           `json:"state"`
	FactID     string           `json:"fact_id,omitempty"`
	WitnessIDs []string         `json:"witness_ids"`
	PolicyID   string           `json:"policy_id"`
}
type FormTCompleteCoverage struct {
	ID          string           `json:"id"`
	Key         FormTCompleteKey `json:"key"`
	Domain      string           `json:"domain"`
	State       string           `json:"state"`
	From        string           `json:"from"`
	ToExclusive string           `json:"to_exclusive"`
	WitnessIDs  []string         `json:"witness_ids"`
	PolicyID    string           `json:"policy_id"`
}
type FormTCompleteOriginal struct {
	SourceID  string           `json:"source_id"`
	FileName  string           `json:"file_name"`
	Bytes     []byte           `json:"original_bytes_base64"`
	SHA256    string           `json:"sha256"`
	TableID   string           `json:"table_id"`
	Role      string           `json:"role"`
	Selection SelectionRequest `json:"selection"`
	ParserPin FormTReceiptPin  `json:"parser_pin"`
}
type FormTCompleteProjection struct {
	Schema             string                      `json:"schema"`
	Mode               string                      `json:"mode"`
	ProfileID          string                      `json:"profile_id"`
	Period             string                      `json:"period"`
	Pins               FormTSourcePins             `json:"pins"`
	ProfilePin         FormTReceiptPin             `json:"profile_pin"`
	DefinitionPin      FormTReceiptPin             `json:"definition_pin"`
	PolicyPin          FormTReceiptPin             `json:"policy_pin"`
	ReviewID           string                      `json:"review_id"`
	ReviewDigest       string                      `json:"review_digest"`
	Originals          []FormTCompleteOriginal     `json:"originals"`
	Crosswalk          FormTCrosswalkReceipt       `json:"crosswalk"`
	Witnesses          map[string]FormTCellWitness `json:"witnesses"`
	Facts              []FormTCompleteFact         `json:"facts"`
	ScopeFacts         []FormTCompleteFact         `json:"scope_facts"`
	CoverageAssertions []FormTCompleteCoverage     `json:"coverage_assertions"`
	Requirements       []FormTCompleteRequirement  `json:"requirements"`
	Receipts           []FormTCompleteReceipt      `json:"receipts"`
}
type FormTCompleteRequirementCount struct {
	FormTRequirementCount
	Generated       int `json:"generated"`
	NoneConfirmed   int `json:"none_confirmed"`
	CaptureRequired int `json:"capture_required"`
}
type FormTCompleteReadiness struct {
	Schema                      string                          `json:"schema"`
	ProfileID                   string                          `json:"profile_id"`
	Period                      string                          `json:"period"`
	DefinitionPin               FormTReceiptPin                 `json:"definition_pin"`
	DataState                   string                          `json:"data_state"`
	PopulationState             string                          `json:"population_state"`
	ResolvedPopulationCount     int                             `json:"resolved_population_count"`
	SelectedRows                int                             `json:"selected_rows"`
	BodyRequirementCount        int                             `json:"body_requirement_count"`
	ScopeRequirementCount       int                             `json:"scope_requirement_count"`
	BodyInstances               int                             `json:"body_instances"`
	BodySlots                   int                             `json:"body_slots"`
	HeaderWrites                int                             `json:"header_writes"`
	PlannedCells                int                             `json:"planned_cells"`
	PresentValues               int                             `json:"present_values"`
	Generated                   int                             `json:"generated"`
	NoneConfirmed               int                             `json:"none_confirmed"`
	CaptureRequired             int                             `json:"capture_required"`
	IssueCount                  int                             `json:"issue_count"`
	BlockingReasons             []string                        `json:"blocking_reasons"`
	CompleteForSyntheticPreview bool                            `json:"complete_for_synthetic_preview"`
	LegalQualified              bool                            `json:"legal_qualified"`
	StatutoryReleaseAllowed     bool                            `json:"statutory_release_allowed"`
	Requirements                []FormTCompleteRequirementCount `json:"requirements"`
	ScopeRequirements           []FormTCompleteRequirementCount `json:"scope_requirements"`
}
type FormTCompleteReviewedSource struct {
	projection FormTCompleteProjection
	readiness  FormTCompleteReadiness
	issues     []FormTPrivateIssue
	valid      bool
}

func (r *FormTCompleteReviewedSource) Readiness() FormTCompleteReadiness {
	if r == nil || !r.valid {
		return FormTCompleteReadiness{Schema: FormTCompleteSchema, DataState: "BLOCKED"}
	}
	return formTClone(r.readiness)
}
func (r *FormTCompleteReviewedSource) Projection() (FormTCompleteProjection, error) {
	if r == nil || !r.valid {
		return FormTCompleteProjection{}, ErrFormTCompleteSource
	}
	if !r.readiness.CompleteForSyntheticPreview {
		return FormTCompleteProjection{}, ErrFormTCompleteIncomplete
	}
	return formTClone(r.projection), nil
}

func formTCompleteReceipt(id string, v any) FormTCompleteReceipt {
	raw, _ := json.Marshal(v)
	return FormTCompleteReceipt{id, 1, "go-encoding-json-v1", raw, hash(raw)}
}
func formTCompletePolicies() any {
	return struct {
		Version, Numeric, Master, Scope, Coverage, Payment, Signature, Reuse, AssertionID string
		Earnings, Deductions, Transforms                                                  []string
	}{
		"form-t-complete-policies-v1", "INR-scale2;quantity-scale3;nonnegative;no-rounding;money-cap99999999999999;quantity-cap999999999;payable-per-day<=1;month<=30",
		"one-full-month-effective-interval;joining-1900-01-01-through-period-first", "separate-site-legal-establishment;one-complete-member;per-source-crosswalk",
		"full-month-none-confirmed-OT-NFH-arrears-suspension;actual-exact-zero-required;complete-finite-components",
		"one-confirmed-synthetic-payment;2026-10-05;allocated-only-2026-09;amount=positive-reconciled-net;BANK_TRANSFER / reference",
		"UNCAPTURED->CAPTURE_REQUIRED;no-signature-fact", "distinct-value-witnesses;shared-labelled-control-edges-only", "SYN-COVERAGE-SEP-001",
		formTCompleteEarnings, formTCompleteDeductions, []string{"literal-text-v1", "literal-iso-date-v1", "normalize-money2-v1", "normalize-quantity3-v1", "attendance-dictionary-v1", "designation-department-v1", "sum-distinct-basic-da-v1", "sum-daily-v1", "named-component-v1", "sum-fourteen-earnings-v1", "sum-ten-deductions-v1", "gross-minus-deductions-v1", "payment-display-v1"},
	}
}
func formTCompletePin(id string, v any) FormTReceiptPin {
	return FormTReceiptPin{ID: id, Version: 1, Digest: digest(v)}
}
func formTCompleteProfilePin() FormTReceiptPin {
	return FormTReceiptPin{ID: FormTCompleteProfileID, Version: 1, Digest: hash(formTCompleteProfileBytes)}
}
func formTCompleteCatalogPin() FormTReceiptPin {
	return formTCompletePin("form-t-complete-catalog-v2", FormTCompleteCatalog())
}
func formTCompletePolicyPin() FormTReceiptPin {
	return formTCompletePin("form-t-complete-policies-v1", formTCompletePolicies())
}

type formTCompleteTable struct {
	table   Table
	role    string
	columns map[string]SourceColumn
}

func formTCompleteTables(s VerifiedSourceSnapshot) ([]formTCompleteTable, error) {
	if s.batch.Period != formTCompletePeriod || len(s.originals) != 2 || len(s.batch.Tables) != 2 {
		return nil, ErrFormTCompleteSource
	}
	p := formTCompleteProfileValue()
	roles := map[string]bool{}
	sources := map[string]bool{}
	out := []formTCompleteTable{}
	for _, t := range s.batch.Tables {
		if t.SourceKind != "csv" || t.TemplateOnly || t.SourceSelection == nil || t.SourceSelection.HeaderMode != "" && t.SourceSelection.HeaderMode != "single" || sources[t.SourceID] {
			return nil, ErrFormTCompleteSource
		}
		sources[t.SourceID] = true
		cols := map[string]SourceColumn{}
		for _, c := range t.SourceColumns {
			if c.Label == "" || cols[c.Label].Key != "" || len(c.RawHeaders) != 1 || c.RawHeaders[0].Value != c.Label || c.RawHeaders[0].Column != c.Column {
				return nil, ErrFormTCompleteSource
			}
			cols[c.Label] = c
		}
		role := "payroll"
		headers := p.Payroll.Headers
		if _, ok := cols["Date"]; ok {
			role = "attendance"
			headers = p.Attendance.Headers
		}
		if roles[role] || len(t.Rows) == 0 || role == "payroll" && len(t.Rows) != 1 || role == "attendance" && len(t.Rows) > 31 {
			return nil, ErrFormTCompleteSource
		}
		roles[role] = true
		allowed := map[string]bool{}
		for _, h := range headers {
			allowed[h] = true
		}
		for h := range cols {
			if !allowed[h] {
				return nil, ErrFormTCompleteSource
			}
		}
		for _, r := range t.Rows {
			for _, h := range []string{"EmployeeKey", "SourceSiteKey"} {
				if r.Values[cols[h].Key] != p.Identity[h] {
					return nil, ErrFormTCompleteSource
				}
			}
			if role == "payroll" {
				for _, h := range []string{"SourceEntityKey", "SourceEstablishmentKey", "EmployeeName"} {
					v := r.Values[cols[h].Key]
					if v != "" && v != p.Identity[h] {
						return nil, ErrFormTCompleteSource
					}
				}
				if v := r.Values[cols["ProfileId"].Key]; v != "" && v != FormTCompleteProfileID {
					return nil, ErrFormTCompleteSource
				}
			}
		}
		out = append(out, formTCompleteTable{t, role, cols})
	}
	if len(roles) != 2 {
		return nil, ErrFormTCompleteSource
	}
	sort.Slice(out, func(i, j int) bool { return out[i].role < out[j].role })
	return out, nil
}
func formTCompleteSelectorFor(t formTCompleteTable, c SourceColumn) FormTCompleteSelector {
	semantic := "control." + c.Label
	grain := "source_control"
	unit := "reviewed_literal"
	labels := map[string]string{}
	if t.role == "payroll" {
		for h, id := range formTCompleteMoneyColumns {
			labels[h] = "pilot." + id
		}
		for h, id := range map[string]string{"EmployeeKey": "employee_id", "EmployeeName": "employee_name", "ParentSpouseName": "parent_spouse_name", "SexAsRecorded": "sex_as_recorded", "Designation": "designation_department", "Department": "designation_department", "JoiningDate": "date_of_joining", "ESICNumber": "esic_number", "PFNumber": "pf_number", "UANNumber": "uan_number", "FixedWagesIncludingVDA": "fixed_wages_including_vda", "PaymentAmount": "payment_amount", "PaymentMode": "payment_mode_cheque", "PaymentReference": "payment_mode_cheque"} {
			labels[h] = "pilot." + id
		}
		for h, id := range map[string]string{"Period": "period", "EstablishmentNameAddress": "establishment_name_address", "EmployerNameAddress": "employer_name_address", "Location": "location"} {
			labels[h] = "scope." + id
		}
	} else {
		for h, id := range map[string]string{"AttendanceCode": "attendance_code", "PayableUnits": "daily_payable_units", "OvertimeHours": "daily_overtime_hours", "OvertimeWagesAllocated": "daily_overtime_wages", "NFHAllowanceAllocated": "daily_nfh_allowance"} {
			labels[h] = "pilot." + id
		}
	}
	if id := labels[c.Label]; id != "" {
		semantic = id
		for _, d := range FormTCompleteCatalog() {
			if d.ID == id {
				grain = d.Grain
				unit = d.Unit
				break
			}
		}
	}
	return FormTCompleteSelector{t.table.ID, t.role, c.Key, c.Label, c.Column, semantic, grain, unit}
}

func ProposeFormTCompleteSource(batch Batch, intake Intake, sourceRevision int64) (FormTCompleteProposal, error) {
	s, e := verifyFormTSyntheticSource(batch, intake, sourceRevision)
	if e != nil {
		return FormTCompleteProposal{}, ErrFormTCompleteSource
	}
	tables, e := formTCompleteTables(s)
	if e != nil {
		return FormTCompleteProposal{}, e
	}
	pins := s.pins
	pins.DefinitionDigest = formTCompleteCatalogPin().Digest
	p := FormTCompleteProposal{Schema: FormTCompleteSchema, ProfileID: FormTCompleteProfileID, ProfileLabel: "Complete September synthetic source example", BatchID: batch.ID, ExpectedBatchRevision: batch.Revision, ExpectedValidationRevision: batch.ValidationVersion, Selectors: []FormTCompleteSelector{}, ScopeLabel: "One separately crosswalked synthetic employee, site and legal establishment", SyntheticOnly: true, Pins: pins, DefinitionPin: formTCompleteCatalogPin(), ProfilePin: formTCompleteProfilePin()}
	for _, t := range tables {
		p.SelectedRows += len(t.table.Rows)
		for _, c := range t.table.SourceColumns {
			p.Selectors = append(p.Selectors, formTCompleteSelectorFor(t, c))
		}
	}
	p.Token = digest(struct {
		Proposal FormTCompleteProposal
		Policy   FormTReceiptPin
	}{p, formTCompletePolicyPin()})
	return p, nil
}
func formTCompleteCrosswalk(s VerifiedSourceSnapshot, tables []formTCompleteTable) FormTCrosswalkReceipt {
	p := formTCompleteProfileValue()
	id := p.Identity
	cw := FormTCrosswalkContent{ScopePin: digest(struct{ Source, Profile string }{s.pins.SourceDigest, formTCompleteProfilePin().Digest}), SourceDigest: s.pins.SourceDigest, CompleteForExplicitSelection: true, Population: []FormTPopulationMember{{id["canonical_entity_id"], id["canonical_site_id"], id["canonical_establishment_id"], id["canonical_employee_id"]}}, Establishments: []FormTEstablishmentRelation{{id["canonical_entity_id"], id["canonical_site_id"], id["canonical_establishment_id"], formTCompleteFirst, formTCompleteNext}}}
	for _, t := range tables {
		cw.Employees = append(cw.Employees, FormTEmployeeRelation{t.table.SourceID, id["EmployeeKey"], id["canonical_entity_id"], id["canonical_site_id"], id["canonical_establishment_id"], id["canonical_employee_id"], formTCompleteFirst, formTCompleteNext})
		for _, r := range t.table.Rows {
			cw.Rows = append(cw.Rows, FormTRowScope{t.table.ID, r.RowNumber, id["canonical_entity_id"], id["canonical_site_id"]})
		}
	}
	return FormTCrosswalkReceipt{Pin: formTCompletePin("complete-synthetic-source-crosswalk-v1", cw), Content: cw}
}
func CreateFormTCompleteSourceReview(ctx context.Context, batch Batch, intake Intake, sourceRevision int64, expectedProposalToken, reviewID, createdAt string) (FormTCompleteSourceReview, error) {
	if ctx.Err() != nil {
		return FormTCompleteSourceReview{}, ctx.Err()
	}
	if reviewID == "" || len(reviewID) > 104 || strings.ContainsAny(reviewID, "\x00\r\n") {
		return FormTCompleteSourceReview{}, ErrFormTCompleteSource
	}
	if _, e := time.Parse(time.RFC3339Nano, createdAt); e != nil {
		return FormTCompleteSourceReview{}, ErrFormTCompleteSource
	}
	p, e := ProposeFormTCompleteSource(batch, intake, sourceRevision)
	if e != nil || p.Token != expectedProposalToken {
		return FormTCompleteSourceReview{}, ErrFormTCompleteSource
	}
	s, e := verifyFormTSyntheticSource(batch, intake, sourceRevision)
	if e != nil {
		return FormTCompleteSourceReview{}, ErrFormTCompleteSource
	}
	tables, _ := formTCompleteTables(s)
	cw := formTCompleteCrosswalk(s, tables)
	content := FormTCompleteReviewContent{Schema: FormTCompleteSchema, ID: reviewID, ClientID: batch.ClientID, BatchID: batch.ID, IntakeID: intake.ID, ProfileID: FormTCompleteProfileID, ProposalToken: p.Token, Pins: p.Pins, ProfilePin: p.ProfilePin, DefinitionPin: p.DefinitionPin, PolicyPin: formTCompletePolicyPin(), Selectors: p.Selectors, Crosswalk: cw, CreatedAt: createdAt}
	content.Grant = FormTReviewerGrant{Subject: "local-complete-synthetic-source-reviewer", Mandate: formTCompletePin("local-complete-synthetic-review-mandate-v1", struct{ Profile, Source, Proposal string }{FormTCompleteProfileID, p.Pins.SourceDigest, p.Token}), DecisionTime: createdAt, Synthetic: true}
	receipt := formTCompleteReceipt("complete-source-review:"+reviewID, content)
	if ctx.Err() != nil {
		return FormTCompleteSourceReview{}, ctx.Err()
	}
	return FormTCompleteSourceReview{content, receipt.SHA256, receipt}, nil
}
func RestoreFormTCompleteSourceReview(ctx context.Context, batch Batch, intake Intake, sourceRevision int64, record FormTCompleteSourceReview) (*FormTCompleteReviewedSource, error) {
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	expected, e := CreateFormTCompleteSourceReview(ctx, batch, intake, sourceRevision, record.Content.ProposalToken, record.Content.ID, record.Content.CreatedAt)
	if e != nil {
		return nil, e
	}
	a, _ := json.Marshal(expected)
	b, _ := json.Marshal(record)
	if !bytes.Equal(a, b) {
		return nil, ErrFormTCompleteSource
	}
	s, e := verifyFormTSyntheticSource(batch, intake, sourceRevision)
	if e != nil {
		return nil, ErrFormTCompleteSource
	}
	tables, e := formTCompleteTables(s)
	if e != nil {
		return nil, e
	}
	out := formTCompleteBuild(s, tables, record)
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	return out, nil
}

type formTCompleteCells struct {
	t           formTCompleteTable
	row         Row
	values, ids map[string]string
}
type formTCompleteBuilder struct {
	source  VerifiedSourceSnapshot
	review  FormTCompleteSourceReview
	out     *FormTCompleteReviewedSource
	base    FormTCompleteKey
	facts   map[string]FormTCompleteFact
	units   map[string]int64
	payroll formTCompleteCells
}

func (b *formTCompleteBuilder) issue(semantic, reason string, c formTCompleteCells) {
	b.out.issues = append(b.out.issues, FormTPrivateIssue{SemanticID: semantic, Reason: reason, TableID: c.t.table.ID, Row: c.row.RowNumber})
}
func (b *formTCompleteBuilder) cells(t formTCompleteTable, row Row, headers []string) formTCompleteCells {
	c := formTCompleteCells{t, row, map[string]string{}, map[string]string{}}
	for _, h := range headers {
		col, ok := t.columns[h]
		if !ok {
			b.issue("control."+h, "REQUIRED_SOURCE_COLUMN_MISSING", c)
			continue
		}
		address := fmt.Sprintf("%d:%d", row.RowNumber, col.Column)
		raw, present := t.table.RawCells[address]
		v, ok := row.Values[col.Key]
		if !present || !ok || raw.LexicalValue != v {
			b.issue("control."+h, "SOURCE_CELL_UNVERIFIED", c)
			continue
		}
		id := "w-" + hash([]byte(t.table.SourceID + "|" + t.table.ID + "|" + address))[:40]
		w := FormTCellWitness{Role: "source_cell", SourceID: t.table.SourceID, OriginalSourceSHA256: t.table.FileHash, ParserAdmission: b.source.parserPins[t.table.ID], TableID: t.table.ID, SheetID: t.table.SourceSelection.SheetID, SheetContentSHA256: t.table.SourceSheetHash, SelectionFingerprint: b.source.pins.SelectionDigest, SourceRow: row.RowNumber, SourceColumnID: col.Key, PhysicalColumn: col.Column, RawHeaders: append([]RawHeaderCell{}, col.RawHeaders...), RawCellAddress: address, Raw: raw, RawRepresentationSHA256: digest(raw), TypedValueSHA256: "", FormulaStatus: "NOT_A_FORMULA", MappingReceipt: FormTReceiptPin{ID: b.review.Receipt.ID, Version: 1, Digest: b.review.Digest}, CrosswalkReceipt: b.review.Content.Crosswalk.Pin}
		b.out.projection.Witnesses[id] = w
		c.ids[h] = id
		if !raw.HasValue || strings.TrimSpace(v) == "" {
			b.issue("control."+h, "SOURCE_VALUE_MISSING", c)
			continue
		}
		if raw.CellType != "csv_text" || len(v) > 2048 || strings.ContainsAny(v, "\x00\r\n") || strings.ContainsAny(v[:1], "=+@") {
			b.issue("control."+h, "SOURCE_LITERAL_UNSUPPORTED", c)
			continue
		}
		c.values[h] = v
	}
	return c
}
func (b *formTCompleteBuilder) expect(c formTCompleteCells, h, want string) bool {
	if c.values[h] != want {
		b.issue("control."+h, "SOURCE_DECLARATION_MISSING_OR_UNSUPPORTED", c)
		return false
	}
	return true
}
func formTCompleteRefs(c formTCompleteCells, headers ...string) []string {
	out := []string{}
	for _, h := range headers {
		if id := c.ids[h]; id != "" {
			out = append(out, id)
		}
	}
	return out
}
func formTCompleteFactID(semantic string, key FormTCompleteKey) string {
	return "f-" + strings.TrimPrefix(semantic, "pilot.") + "-" + digest(key)[:20]
}
func (b *formTCompleteBuilder) add(semantic, grain string, key FormTCompleteKey, v FormTTypedValue, valueRefs, controlRefs []string, edges []FormTCompleteEdge, transform string, n *int64) FormTCompleteFact {
	state := "PRESENT"
	if n != nil && *n == 0 {
		state = "PRESENT_ZERO"
	}
	f := FormTCompleteFact{ID: formTCompleteFactID(semantic, key), SemanticID: semantic, Version: formTCompleteVersion, Grain: grain, Key: key, State: state, Value: v, ValueWitnessIDs: append([]string{}, valueRefs...), ControlWitnessIDs: append([]string{}, controlRefs...), Components: append([]FormTCompleteEdge{}, edges...), TransformID: transform}
	if _, ok := b.facts[f.ID]; ok {
		b.issue(semantic, "DUPLICATE_FULL_FACT_KEY", b.payroll)
		return FormTCompleteFact{}
	}
	b.facts[f.ID] = f
	// Only an actual value edge binds a witness to a typed output. Shared control
	// cells keep their raw representation hash and are never mislabeled as values.
	for _, wid := range f.ValueWitnessIDs {
		w := b.out.projection.Witnesses[wid]
		w.TypedValueSHA256 = digest(v)
		b.out.projection.Witnesses[wid] = w
	}
	if n != nil {
		b.units[f.ID] = *n
	}
	b.out.projection.Facts = append(b.out.projection.Facts, f)
	return f
}
func (b *formTCompleteBuilder) literal(c formTCompleteCells, h, semantic, grain string, key FormTCompleteKey, typ, unit string, extraControls ...string) FormTCompleteFact {
	raw := c.values[h]
	if raw == "" {
		return FormTCompleteFact{}
	}
	controls := append([]string{"EmployeeKey", "SourceSiteKey", "Period"}, extraControls...)
	transform := "literal-text-v1"
	if typ == "iso_date" {
		transform = "literal-iso-date-v1"
	}
	return b.add(semantic, grain, key, FormTTypedValue{Type: typ, Text: raw, Unit: unit}, formTCompleteRefs(c, h), formTCompleteRefs(c, controls...), nil, transform, nil)
}
func (b *formTCompleteBuilder) number(c formTCompleteCells, h, semantic, grain string, key FormTCompleteKey, unit string, scale int, extraControls ...string) FormTCompleteFact {
	raw := c.values[h]
	if raw == "" {
		return FormTCompleteFact{}
	}
	max := int64(999999999)
	typ, transform := "decimal_quantity", "normalize-quantity3-v1"
	controls := []string{"EmployeeKey", "SourceSiteKey", "Period"}
	if scale == 2 {
		max = decimal.MaxMoney
		typ = "decimal_money"
		transform = "normalize-money2-v1"
		controls = append(controls, "Currency", "MoneyScale")
	}
	n, e := decimal.Parse(raw, scale, max)
	if e != nil {
		b.issue(semantic, "EXACT_DECIMAL_INVALID_NO_ROUNDING", c)
		return FormTCompleteFact{}
	}
	v := FormTTypedValue{Type: typ, Text: decimal.Format(n, scale), Unit: unit, Scale: scale}
	if scale == 2 {
		v.Currency = "INR"
	}
	controls = append(controls, extraControls...)
	return b.add(semantic, grain, key, v, formTCompleteRefs(c, h), formTCompleteRefs(c, controls...), nil, transform, &n)
}
func (b *formTCompleteBuilder) lookup(semantic string, key FormTCompleteKey) (FormTCompleteFact, bool) {
	f, ok := b.facts[formTCompleteFactID(semantic, key)]
	return f, ok
}
func (b *formTCompleteBuilder) aggregate(semantic, transform string, inputs []FormTCompleteFact, roles []string, control string, unit string, scale int, subtract bool) FormTCompleteFact {
	if len(inputs) == 0 {
		return FormTCompleteFact{}
	}
	var n int64
	edges := []FormTCompleteEdge{}
	seen := map[string]bool{}
	for i, f := range inputs {
		if f.ID == "" || seen[f.ID] {
			return FormTCompleteFact{}
		}
		seen[f.ID] = true
		q, ok := b.units[f.ID]
		if !ok {
			return FormTCompleteFact{}
		}
		if subtract && i > 0 {
			n -= q
		} else {
			n += q
		}
		edges = append(edges, FormTCompleteEdge{f.ID, roles[i]})
	}
	max := int64(999999999)
	typ := "decimal_quantity"
	if scale == 2 {
		max = decimal.MaxMoney
		typ = "decimal_money"
	}
	if n < 0 || n > max {
		b.issue("pilot."+semantic, "AGGREGATE_OUTSIDE_EXACT_RANGE", b.payroll)
		return FormTCompleteFact{}
	}
	refs := formTCompleteRefs(b.payroll, "EmployeeKey", "SourceSiteKey", "Period")
	if scale == 2 {
		refs = append(refs, formTCompleteRefs(b.payroll, "Currency", "MoneyScale")...)
	}
	if control != "" {
		q, e := decimal.Parse(b.payroll.values[control], scale, max)
		if e != nil || q != n {
			b.issue("pilot."+semantic, "UPLOADED_CONTROL_RECONCILIATION_FAILED", b.payroll)
			return FormTCompleteFact{}
		}
		refs = append(refs, formTCompleteRefs(b.payroll, control)...)
	}
	v := FormTTypedValue{Type: typ, Text: decimal.Format(n, scale), Unit: unit, Scale: scale}
	if scale == 2 {
		v.Currency = "INR"
	}
	return b.add("pilot."+semantic, "employee_establishment_month", b.base, v, nil, refs, edges, transform, &n)
}
func (b *formTCompleteBuilder) fullInterval(c formTCompleteCells, start, end string) bool {
	a, ea := time.Parse("2006-01-02", c.values[start])
	z, ez := time.Parse("2006-01-02", c.values[end])
	first, _ := time.Parse("2006-01-02", formTCompleteFirst)
	next, _ := time.Parse("2006-01-02", formTCompleteNext)
	if ea != nil || ez != nil || a.Format("2006-01-02") != c.values[start] || z.Format("2006-01-02") != c.values[end] || a.After(first) || z.Before(next) || !z.After(a) {
		b.issue("control.effective_interval", "FULL_MONTH_EFFECTIVE_COVERAGE_REQUIRED", c)
		return false
	}
	return true
}
func formTCompleteBuild(source VerifiedSourceSnapshot, tables []formTCompleteTable, review FormTCompleteSourceReview) *FormTCompleteReviewedSource {
	p := formTCompleteProfileValue()
	id := p.Identity
	out := &FormTCompleteReviewedSource{valid: true, issues: []FormTPrivateIssue{}, projection: FormTCompleteProjection{Schema: FormTCompleteSchema, Mode: FormTCompleteMode, ProfileID: FormTCompleteProfileID, Period: formTCompletePeriod, Pins: review.Content.Pins, ProfilePin: review.Content.ProfilePin, DefinitionPin: review.Content.DefinitionPin, PolicyPin: review.Content.PolicyPin, ReviewID: review.Content.ID, ReviewDigest: review.Digest, Crosswalk: review.Content.Crosswalk, Witnesses: map[string]FormTCellWitness{}, Facts: []FormTCompleteFact{}, ScopeFacts: []FormTCompleteFact{}, CoverageAssertions: []FormTCompleteCoverage{}, Requirements: []FormTCompleteRequirement{}, Receipts: []FormTCompleteReceipt{review.Receipt, formTCompleteReceipt(review.Content.PolicyPin.ID, formTCompletePolicies()), formTCompleteReceipt(review.Content.DefinitionPin.ID, FormTCompleteCatalog()), formTCompleteReceipt(review.Content.Crosswalk.Pin.ID, review.Content.Crosswalk.Content)}}}
	b := &formTCompleteBuilder{source: source, review: review, out: out, base: FormTCompleteKey{TenantID: id["tenant_id"], EntityID: id["canonical_entity_id"], SiteID: id["canonical_site_id"], EstablishmentID: id["canonical_establishment_id"], EmployeeID: id["canonical_employee_id"], Period: formTCompletePeriod}, facts: map[string]FormTCompleteFact{}, units: map[string]int64{}}
	var daily []formTCompleteCells
	for _, t := range tables {
		var choice SelectionRequest
		for _, q := range source.selectionReceipt.Sources {
			if q.SourceID == t.table.SourceID {
				choice = q.Selection
			}
		}
		content := struct{ Policy, SourceID, OriginalDigest, GridDigest, SelectionDigest, TableDigest string }{"strict-guided-literal-reparse-v1", t.table.SourceID, t.table.FileHash, t.table.SourceGridHash, digest(choice), digest(formTTableEvidence(t.table))}
		receipt := formTCompleteReceipt(source.parserPins[t.table.ID].ID, content)
		if receipt.SHA256 != source.parserPins[t.table.ID].Digest {
			b.issue("source.parser", "PARSER_RECEIPT_CONTENT_MISMATCH", b.payroll)
		}
		out.projection.Receipts = append(out.projection.Receipts, receipt)
		for _, s := range source.originals {
			if s.ID == t.table.SourceID {
				for _, selection := range source.selectionReceipt.Sources {
					if selection.SourceID == s.ID {
						out.projection.Originals = append(out.projection.Originals, FormTCompleteOriginal{s.ID, s.FileName, append([]byte(nil), s.Raw...), hash(s.Raw), t.table.ID, t.role, selection.Selection, source.parserPins[t.table.ID]})
					}
				}
			}
		}
		headers := p.Payroll.Headers
		if t.role == "attendance" {
			headers = p.Attendance.Headers
		}
		for _, row := range t.table.Rows {
			c := b.cells(t, row, headers)
			if t.role == "payroll" {
				b.payroll = c
			} else {
				daily = append(daily, c)
			}
		}
	}
	c := b.payroll
	// Every literal policy is explicitly witnessed; absent/unsupported policies
	// invalidate complete preparation even when unrelated amounts can be inspected.
	for h, want := range p.LiteralPolicies {
		if _, ok := c.t.columns[h]; ok {
			b.expect(c, h, want)
		}
	}
	for _, h := range []string{"ProfileId", "Period", "SourceEntityKey", "SourceEstablishmentKey", "EmployeeName"} {
		want := id[h]
		if h == "ProfileId" {
			want = FormTCompleteProfileID
		}
		if h == "Period" {
			want = formTCompletePeriod
		}
		b.expect(c, h, want)
	}
	for h, want := range p.ScopeText {
		b.expect(c, h, want)
	}
	for h, want := range p.MasterText {
		b.expect(c, h, want)
	}
	masterOK := b.fullInterval(c, "MasterEffectiveFrom", "MasterEffectiveToExclusive")
	scopeOK := b.fullInterval(c, "ScopeEffectiveFrom", "ScopeEffectiveToExclusive")
	effective := b.base
	effective.EffectiveFrom = c.values["MasterEffectiveFrom"]
	effective.EffectiveToExclusive = c.values["MasterEffectiveToExclusive"]
	b.literal(c, "EmployeeKey", "pilot.employee_id", "employee_establishment_month", b.base, "literal_text", "opaque_identifier")
	b.literal(c, "EmployeeName", "pilot.employee_name", "employee_establishment_month", b.base, "literal_text", "text")
	if masterOK {
		for _, pair := range [][3]string{{"ParentSpouseName", "parent_spouse_name", "text"}, {"SexAsRecorded", "sex_as_recorded", "text"}, {"ESICNumber", "esic_number", "opaque_identifier"}, {"PFNumber", "pf_number", "opaque_identifier"}, {"UANNumber", "uan_number", "opaque_identifier"}} {
			b.literal(c, pair[0], "pilot."+pair[1], "employee_establishment_effective_date", effective, "literal_text", pair[2], "MasterEffectiveFrom", "MasterEffectiveToExclusive", "RelationshipKind")
		}
		if c.values["Designation"] != "" && c.values["Department"] != "" {
			b.add("pilot.designation_department", "employee_establishment_effective_date", effective, FormTTypedValue{Type: "literal_text", Text: c.values["Designation"] + " / " + c.values["Department"], Unit: "text"}, formTCompleteRefs(c, "Designation", "Department"), formTCompleteRefs(c, "EmployeeKey", "SourceSiteKey", "Period", "MasterEffectiveFrom", "MasterEffectiveToExclusive"), nil, "designation-department-v1", nil)
		}
		join, e := time.Parse("2006-01-02", c.values["JoiningDate"])
		if e != nil || join.Format("2006-01-02") != c.values["JoiningDate"] || c.values["JoiningDate"] < "1900-01-01" || c.values["JoiningDate"] > formTCompleteFirst {
			b.issue("pilot.date_of_joining", "JOINING_DATE_OUTSIDE_FULL_MONTH_EMPLOYMENT_POLICY", c)
		} else {
			b.literal(c, "JoiningDate", "pilot.date_of_joining", "employee_establishment_effective_date", effective, "iso_date", "YYYY-MM-DD", "MasterEffectiveFrom", "MasterEffectiveToExclusive")
		}
		b.number(c, "FixedWagesIncludingVDA", "pilot.fixed_wages_including_vda", "employee_establishment_effective_date", effective, "declared_currency_major_units", 2, "FixedWageRateUnit", "FixedWageBasis", "MasterEffectiveFrom", "MasterEffectiveToExclusive")
	}
	if scopeOK {
		scope := b.base
		scope.EmployeeID = ""
		scope.EffectiveFrom = c.values["ScopeEffectiveFrom"]
		scope.EffectiveToExclusive = c.values["ScopeEffectiveToExclusive"]
		for _, pair := range [][2]string{{"Period", "period"}, {"EstablishmentNameAddress", "establishment_name_address"}, {"EmployerNameAddress", "employer_name_address"}, {"Location", "location"}} {
			v := c.values[pair[0]]
			if v == "" {
				continue
			}
			typ, unit := "literal_text", "text"
			if pair[0] == "Period" {
				typ = "period"
				unit = "YYYY-MM"
			}
			out.projection.ScopeFacts = append(out.projection.ScopeFacts, FormTCompleteFact{ID: "scope-" + pair[1], SemanticID: "scope." + pair[1], Version: formTCompleteVersion, Grain: "establishment_effective_period", Key: scope, State: "PRESENT", Value: FormTTypedValue{Type: typ, Text: v, Unit: unit}, ValueWitnessIDs: formTCompleteRefs(c, pair[0]), ControlWitnessIDs: formTCompleteRefs(c, "SourceEntityKey", "SourceSiteKey", "SourceEstablishmentKey", "Period", "ScopeEffectiveFrom", "ScopeEffectiveToExclusive"), Components: []FormTCompleteEdge{}, TransformID: "literal-text-v1"})
		}
	}
	coverageOK := b.expect(c, "CoverageStart", formTCompleteFirst) && b.expect(c, "CoverageEndExclusive", formTCompleteNext)
	if c.values["AssertionId"] != "SYN-COVERAGE-SEP-001" {
		b.issue("coverage.assertion", "ASSERTION_ID_UNSUPPORTED", c)
		coverageOK = false
	}
	if coverageOK {
		for _, pair := range [][2]string{{"SuspensionCoverage", "SUSPENSION"}, {"OTCoverage", "OT"}, {"NFHCoverage", "NFH"}, {"ArrearsCoverage", "ARREARS"}, {"EarningsComponentCoverage", "EARNINGS_COMPONENTS"}, {"DeductionsComponentCoverage", "DEDUCTIONS_COMPONENTS"}} {
			if c.values[pair[0]] == p.LiteralPolicies[pair[0]] {
				out.projection.CoverageAssertions = append(out.projection.CoverageAssertions, FormTCompleteCoverage{ID: "coverage-" + pair[1], Key: b.base, Domain: pair[1], State: c.values[pair[0]], From: formTCompleteFirst, ToExclusive: formTCompleteNext, WitnessIDs: formTCompleteRefs(c, "AssertionId", "CoverageStart", "CoverageEndExclusive", pair[0], "EmployeeKey", "SourceSiteKey", "Period"), PolicyID: review.Content.PolicyPin.ID})
			}
		}
	}
	// Distinct actual value cells supply every monetary component once.
	moneyHeaders := make([]string, 0, len(formTCompleteMoneyColumns))
	for h := range formTCompleteMoneyColumns {
		moneyHeaders = append(moneyHeaders, h)
	}
	sort.Strings(moneyHeaders)
	for _, h := range moneyHeaders {
		f := b.number(c, h, "pilot."+formTCompleteMoneyColumns[h], "employee_establishment_month", b.base, "declared_currency_major_units", 2, "EarningsComponentCoverage", "DeductionsComponentCoverage")
		if (h == "Arrears" || h == "SubsistenceAllowance") && f.ID != "" && b.units[f.ID] != 0 {
			b.issue(f.SemanticID, "POSITIVE_SPECIAL_EVENT_UNSUPPORTED", c)
		}
	}
	for _, pair := range [][3]string{{"other_earnings", "other_earnings_component", "OtherEarningsComponentKind"}, {"other_deductions", "other_deductions_component", "OtherDeductionsComponentKind"}} {
		f, _ := b.lookup("pilot."+pair[1], b.base)
		result := b.aggregate(pair[0], "named-component-v1", []FormTCompleteFact{f}, []string{p.LiteralPolicies[pair[2]]}, "", "declared_currency_major_units", 2, false)
		if result.ID != "" {
			b.addControls(result.ID, formTCompleteRefs(c, pair[2], "EarningsComponentCoverage", "DeductionsComponentCoverage"))
		}
	}
	basic, _ := b.lookup("pilot.basic_wages", b.base)
	da, _ := b.lookup("pilot.dearness_allowance", b.base)
	b.aggregate("basic_plus_da", "sum-distinct-basic-da-v1", []FormTCompleteFact{basic, da}, []string{"basic_wages", "dearness_allowance"}, "", "declared_currency_major_units", 2, false)
	// Dates, quantities and allocation amounts remain separate meanings. P/WO/A
	// never determines payable units.
	sort.Slice(daily, func(i, j int) bool { return daily[i].values["Date"] < daily[j].values["Date"] })
	seenDates := map[string]bool{}
	dailyFacts := map[string][]FormTCompleteFact{}
	for _, d := range daily {
		for h, want := range map[string]string{"Period": formTCompletePeriod, "PayableUnit": "days", "HourUnit": "hours", "Currency": "INR", "MoneyScale": "2", "AllocationBasis": p.LiteralPolicies["AllocationBasis"]} {
			b.expect(d, h, want)
		}
		date, e := time.Parse("2006-01-02", d.values["Date"])
		if e != nil || date.Format("2006-01-02") != d.values["Date"] || d.values["Date"] < formTCompleteFirst || d.values["Date"] >= formTCompleteNext || seenDates[d.values["Date"]] {
			b.issue("pilot.attendance_code", "DATE_MISSING_DUPLICATE_OR_OUTSIDE_MONTH", d)
			continue
		}
		seenDates[d.values["Date"]] = true
		key := b.base
		key.Date = d.values["Date"]
		if code, ok := p.Attendance.Codes[d.values["AttendanceCode"]]; ok {
			b.add("pilot.attendance_code", "employee_establishment_date", key, FormTTypedValue{Type: "attendance_code", Text: code, Unit: "reviewed_code"}, formTCompleteRefs(d, "AttendanceCode"), formTCompleteRefs(d, "EmployeeKey", "SourceSiteKey", "Period", "Date"), nil, "attendance-dictionary-v1", nil)
		} else {
			b.issue("pilot.attendance_code", "ATTENDANCE_CODE_UNMAPPED", d)
		}
		for _, entry := range []struct {
			h, s, unit string
			scale      int
		}{{"PayableUnits", "daily_payable_units", "days", 3}, {"OvertimeHours", "daily_overtime_hours", "hours", 3}, {"OvertimeWagesAllocated", "daily_overtime_wages", "declared_currency_major_units", 2}, {"NFHAllowanceAllocated", "daily_nfh_allowance", "declared_currency_major_units", 2}} {
			f := b.number(d, entry.h, "pilot."+entry.s, "employee_establishment_date", key, entry.unit, entry.scale, "Date", "PayableUnit", "HourUnit", "AllocationBasis")
			if f.ID == "" {
				continue
			}
			n := b.units[f.ID]
			if entry.h == "PayableUnits" {
				if n > 1000 {
					b.issue(f.SemanticID, "DAILY_PAYABLE_UNITS_OUTSIDE_POLICY", d)
				}
			} else if n != 0 {
				b.issue(f.SemanticID, "POSITIVE_SPECIAL_EVENT_UNSUPPORTED", d)
			}
			dailyFacts[entry.s] = append(dailyFacts[entry.s], f)
		}
	}
	for day := 1; day <= 30; day++ {
		date := fmt.Sprintf("2026-09-%02d", day)
		if !seenDates[date] {
			b.issue("pilot.attendance_code", "REAL_CALENDAR_DATE_MISSING", c)
		}
	}
	for _, entry := range []struct {
		s, input, control, unit string
		scale                   int
	}{{"payable_days", "daily_payable_units", "PayableDaysControl", "days", 3}, {"overtime_hours", "daily_overtime_hours", "OvertimeHoursControl", "hours", 3}, {"overtime_wages", "daily_overtime_wages", "OvertimeWagesControl", "declared_currency_major_units", 2}, {"national_festival_allowance", "daily_nfh_allowance", "NFHAllowanceControl", "declared_currency_major_units", 2}} {
		fs := dailyFacts[entry.input]
		if len(fs) != 30 {
			continue
		}
		roles := make([]string, len(fs))
		for i, f := range fs {
			roles[i] = f.Key.Date
		}
		f := b.aggregate(entry.s, "sum-daily-v1", fs, roles, entry.control, entry.unit, entry.scale, false)
		if f.ID != "" {
			b.addControls(f.ID, formTCompleteRefs(c, "CoverageStart", "CoverageEndExclusive", "OTCoverage", "NFHCoverage", "PayableDayUnit", "OvertimeHourUnit"))
		}
	}
	for _, entry := range []struct {
		semantic, transform, control string
		inputs                       []string
	}{{"gross", "sum-fourteen-earnings-v1", "GrossControl", formTCompleteEarnings}, {"total_deductions", "sum-ten-deductions-v1", "TotalDeductionsControl", formTCompleteDeductions}} {
		fs := []FormTCompleteFact{}
		for _, s := range entry.inputs {
			f, _ := b.lookup("pilot."+s, b.base)
			fs = append(fs, f)
		}
		b.aggregate(entry.semantic, entry.transform, fs, entry.inputs, entry.control, "declared_currency_major_units", 2, false)
	}
	gross, _ := b.lookup("pilot.gross", b.base)
	deductions, _ := b.lookup("pilot.total_deductions", b.base)
	net := b.aggregate("net_payable", "gross-minus-deductions-v1", []FormTCompleteFact{gross, deductions}, []string{"gross", "total_deductions"}, "NetPayableControl", "declared_currency_major_units", 2, true)
	paymentOK := true
	for h, want := range map[string]string{"PaymentEventId": "SYN-PAY-SEP-001", "PaymentDate": "2026-10-05", "PaymentWagePeriod": formTCompletePeriod, "PaymentReference": "SYN-REF-SEP-001", "PaymentMode": "BANK_TRANSFER", "PaymentStatus": "CONFIRMED_SYNTHETIC_PAYMENT"} {
		if !b.expect(c, h, want) {
			paymentOK = false
		}
	}
	event := b.base
	event.EventID = c.values["PaymentEventId"]
	event.EventDate = c.values["PaymentDate"]
	event.WagePeriod = c.values["PaymentWagePeriod"]
	payment := b.number(c, "PaymentAmount", "pilot.payment_amount", "employee_establishment_payment_event", event, "declared_currency_major_units", 2, "PaymentEventId", "PaymentDate", "PaymentWagePeriod", "PaymentMode", "PaymentReference", "PaymentStatus")
	if net.ID == "" || payment.ID == "" || b.units[payment.ID] <= 0 || b.units[payment.ID] != b.units[net.ID] {
		b.issue("pilot.payment_mode_cheque", "PAYMENT_AMOUNT_MUST_EQUAL_POSITIVE_RECONCILED_NET", c)
		paymentOK = false
	}
	if paymentOK {
		b.add("pilot.payment_mode_cheque", "employee_establishment_payment_event", event, FormTTypedValue{Type: "literal_text", Text: "Bank transfer / " + c.values["PaymentReference"], Unit: "text"}, formTCompleteRefs(c, "PaymentMode", "PaymentReference"), formTCompleteRefs(c, "EmployeeKey", "SourceSiteKey", "Period", "PaymentEventId", "PaymentDate", "PaymentWagePeriod", "PaymentStatus"), []FormTCompleteEdge{{payment.ID, "payment_amount"}, {net.ID, "reconciled_net"}}, "payment-display-v1", nil)
	}
	for _, f := range out.projection.ScopeFacts {
		for _, wid := range f.ValueWitnessIDs {
			w := out.projection.Witnesses[wid]
			w.TypedValueSHA256 = digest(f.Value)
			out.projection.Witnesses[wid] = w
		}
	}
	b.requirements(effective, event)
	return out
}
func (b *formTCompleteBuilder) addControls(id string, refs []string) {
	f := b.facts[id]
	f.ControlWitnessIDs = append(f.ControlWitnessIDs, refs...)
	f.ControlWitnessIDs = formTCompleteUnique(f.ControlWitnessIDs)
	b.facts[id] = f
	for i := range b.out.projection.Facts {
		if b.out.projection.Facts[i].ID == id {
			b.out.projection.Facts[i] = f
			return
		}
	}
}
func formTCompleteUnique(v []string) []string {
	out := []string{}
	seen := map[string]bool{}
	for _, s := range v {
		if !seen[s] {
			seen[s] = true
			out = append(out, s)
		}
	}
	return out
}
func (b *formTCompleteBuilder) requirements(effective, event FormTCompleteKey) {
	r := FormTCompleteReadiness{Schema: FormTCompleteSchema, ProfileID: FormTCompleteProfileID, Period: formTCompletePeriod, DefinitionPin: b.review.Content.DefinitionPin, DataState: "BLOCKED", PopulationState: "RESOLVED_SYNTHETIC", ResolvedPopulationCount: 1, SelectedRows: len(b.review.Content.Crosswalk.Content.Rows), BodyRequirementCount: 44, ScopeRequirementCount: 4, BodyInstances: 73, BodySlots: 77, HeaderWrites: 8, PlannedCells: 85, Requirements: []FormTCompleteRequirementCount{}, ScopeRequirements: []FormTCompleteRequirementCount{}}
	coverage := map[string]FormTCompleteCoverage{}
	for _, c := range b.out.projection.CoverageAssertions {
		coverage[c.Domain] = c
	}
	for _, d := range FormTCompleteCatalog() {
		if d.OutputSlots == 0 {
			continue
		}
		count := FormTCompleteRequirementCount{FormTRequirementCount: FormTRequirementCount{SemanticID: d.ID, Grain: d.Grain, OutputSlots: d.OutputSlots, Required: 1, Status: "PRESENT"}}
		instances := 1
		if d.ID == "pilot.attendance_code" {
			instances = 30
			count.Required = 30
			count.NotInMonth = 1
		}
		for i := 1; i <= instances; i++ {
			key := b.base
			if d.Grain == "employee_establishment_effective_date" {
				key = effective
			}
			if d.ID == "pilot.attendance_code" {
				key.Date = fmt.Sprintf("2026-09-%02d", i)
			}
			if d.ID == "pilot.payment_mode_cheque" {
				key = event
			}
			req := FormTCompleteRequirement{ID: "req-" + strings.TrimPrefix(d.ID, "pilot.") + "-" + digest(key)[:20], SemanticID: d.ID, Key: key, State: "MISSING", WitnessIDs: []string{}, PolicyID: b.review.Content.PolicyPin.ID}
			switch d.ID {
			case "pilot.serial":
				req.State = "GENERATED"
				count.Generated++
				r.Generated++
			case "pilot.suspension_dates":
				if c, ok := coverage["SUSPENSION"]; ok {
					req.State = "NONE_CONFIRMED"
					req.WitnessIDs = c.WitnessIDs
					count.NoneConfirmed++
					r.NoneConfirmed++
				}
			case "pilot.employee_signature":
				if b.payroll.values["SignatureCaptureState"] == "UNCAPTURED" {
					req.State = "CAPTURE_REQUIRED"
					req.WitnessIDs = formTCompleteRefs(b.payroll, "SignatureCaptureState", "EmployeeKey", "SourceSiteKey", "Period")
					count.CaptureRequired++
					r.CaptureRequired++
				}
			default:
				if f, ok := b.lookup(d.ID, key); ok {
					req.State = f.State
					req.FactID = f.ID
					count.Present++
					r.PresentValues++
				}
			}
			if req.State == "MISSING" {
				count.Missing++
				count.Status = "MISSING"
				count.Reason = "Required reviewed source evidence is missing or invalid"
			}
			b.out.projection.Requirements = append(b.out.projection.Requirements, req)
		}
		if count.Generated > 0 {
			count.Status = "GENERATED"
		}
		if count.NoneConfirmed > 0 {
			count.Status = "NONE_CONFIRMED"
		}
		if count.CaptureRequired > 0 {
			count.Status = "CAPTURE_REQUIRED"
		}
		r.Requirements = append(r.Requirements, count)
	}
	for _, semantic := range []string{"scope.period", "scope.establishment_name_address", "scope.employer_name_address", "scope.location"} {
		c := FormTCompleteRequirementCount{FormTRequirementCount: FormTRequirementCount{SemanticID: semantic, Grain: "establishment_effective_period", OutputSlots: 2, Required: 1, Status: "MISSING", Missing: 1}}
		for _, f := range b.out.projection.ScopeFacts {
			if f.SemanticID == semantic {
				c.Present = 1
				c.Missing = 0
				c.Status = "PRESENT"
			}
		}
		r.ScopeRequirements = append(r.ScopeRequirements, c)
	}
	for _, issue := range b.out.issues {
		for i := range r.Requirements {
			if r.Requirements[i].SemanticID == issue.SemanticID {
				r.Requirements[i].Invalid++
				r.Requirements[i].Status = "BLOCKED"
				r.Requirements[i].Reason = issue.Reason
			}
		}
	}
	r.BlockingReasons = []string{}
	for _, issue := range b.out.issues {
		r.BlockingReasons = append(r.BlockingReasons, issue.SemanticID+":"+issue.Reason)
	}
	for _, requirement := range append(append([]FormTCompleteRequirementCount{}, r.Requirements...), r.ScopeRequirements...) {
		if requirement.Missing > 0 {
			r.BlockingReasons = append(r.BlockingReasons, requirement.SemanticID+":REQUIRED_FACT_MISSING")
		}
	}
	r.BlockingReasons = formTCompleteUnique(r.BlockingReasons)
	sort.Strings(r.BlockingReasons)
	r.IssueCount = len(b.out.issues)
	r.CompleteForSyntheticPreview = r.IssueCount == 0 && r.PresentValues == 70 && r.Generated == 1 && r.NoneConfirmed == 1 && r.CaptureRequired == 1 && len(b.out.projection.Requirements) == 73 && len(b.out.projection.ScopeFacts) == 4 && len(b.out.projection.CoverageAssertions) == 6
	if r.CompleteForSyntheticPreview {
		r.DataState = "COMPLETE_SYNTHETIC"
	}
	b.out.readiness = r
}

// EnvelopeBytes is the only complete transport path. The wire schema is owned
// by the separately versioned adapter; no HTTP JSON body can mint this wrapper.
// Receipt bytes are transported unchanged. No cross-language digest equivalence
// is assumed for Go typed-struct JSON or retained source bytes.
func (r *FormTCompleteReviewedSource) EnvelopeBytes() ([]byte, error) {
	p, e := r.Projection()
	if e != nil {
		return nil, e
	}
	reviewReceipt := p.Receipts[0]
	policyID := p.PolicyPin.ID
	receipts := append([]FormTCompleteReceipt{}, p.Receipts...)
	var review FormTCompleteReviewContent
	if json.Unmarshal(reviewReceipt.CanonicalBytes, &review) != nil {
		return nil, ErrFormTCompleteSource
	}
	keyMap := func(k FormTCompleteKey, scope bool) map[string]any {
		m := map[string]any{"tenant_id": k.TenantID, "entity_id": k.EntityID, "site_id": k.SiteID, "establishment_id": k.EstablishmentID, "period": k.Period}
		if !scope {
			m["employee_id"] = k.EmployeeID
		}
		if k.Date != "" {
			m["date"] = k.Date
		}
		if k.EffectiveFrom != "" {
			m["effective_from"] = k.EffectiveFrom
			m["effective_to_exclusive"] = k.EffectiveToExclusive
		}
		if k.EventID != "" {
			m["event_id"] = k.EventID
			m["event_date"] = k.EventDate
			m["allocation_period"] = k.WagePeriod
		}
		return m
	}
	member := keyMap(FormTCompleteKey{TenantID: formTCompleteProfileValue().Identity["tenant_id"], EntityID: p.Crosswalk.Content.Population[0].EntityID, SiteID: p.Crosswalk.Content.Population[0].SiteID, EstablishmentID: p.Crosswalk.Content.Population[0].EstablishmentID, EmployeeID: p.Crosswalk.Content.Population[0].EmployeeID, Period: p.Period}, false)
	populationReceipt := formTCompleteReceipt("complete-source-population-v1", []map[string]any{member})
	receipts = append(receipts, populationReceipt)
	sources := []map[string]any{}
	parserIDs := map[string]string{}
	selectionIDs := map[string]string{}
	for _, o := range p.Originals {
		parserIDs[o.TableID] = o.ParserPin.ID
		selectionID := "selection:" + o.SourceID
		selectionIDs[o.SourceID] = selectionID
		receipts = append(receipts, formTCompleteReceipt(selectionID, o.Selection))
		// The parser receipt itself was materialized during source build from the
		// exact same typed content used by strict original-byte admission.
		rows := []int{}
		var sel HeaderSelection
		for _, s := range o.Selection.Tables {
			sel = s
			for n := s.FirstDataRow; n <= s.LastDataRow; n++ {
				rows = append(rows, n)
			}
		}
		excluded := []map[string]any{}
		for _, x := range o.Selection.ExcludedRows {
			excluded = append(excluded, map[string]any{"row": x.Row, "reason": x.Reason})
		}
		sources = append(sources, map[string]any{"source_id": o.SourceID, "intake_id": review.IntakeID, "table_id": o.TableID, "sheet_id": sel.SheetID, "file_name": o.FileName, "role": o.Role, "sha256": o.SHA256, "original_bytes_base64": o.Bytes, "header_row": sel.HeaderRow, "data_rows": rows, "excluded_rows": excluded, "parser_receipt_id": o.ParserPin.ID, "selection_receipt_id": selectionID})
	}
	witnesses := []map[string]any{}
	wids := make([]string, 0, len(p.Witnesses))
	for id := range p.Witnesses {
		wids = append(wids, id)
	}
	sort.Strings(wids)
	for _, id := range wids {
		w := p.Witnesses[id]
		raw, _ := json.Marshal(w.Raw)
		header := ""
		if len(w.RawHeaders) == 1 {
			header = w.RawHeaders[0].Value
		}
		witnesses = append(witnesses, map[string]any{"id": id, "source_id": w.SourceID, "table_id": w.TableID, "sheet_id": w.SheetID, "row": w.SourceRow, "column": w.PhysicalColumn, "column_id": w.SourceColumnID, "header": header, "raw_value": w.Raw.LexicalValue, "raw_kind": w.Raw.CellType, "has_value": w.Raw.HasValue, "formula_status": w.FormulaStatus, "raw_representation_bytes_base64": raw, "raw_representation_sha256": hash(raw), "parser_receipt_id": parserIDs[w.TableID], "mapping_receipt_id": reviewReceipt.ID, "selection_receipt_id": selectionIDs[w.SourceID], "crosswalk_receipt_id": p.Crosswalk.Pin.ID})
	}
	facts := []map[string]any{}
	scopeFacts := []map[string]any{}
	for _, group := range [][]FormTCompleteFact{p.Facts, p.ScopeFacts} {
		for _, f := range group {
			scope := strings.HasPrefix(f.SemanticID, "scope.")
			value := map[string]any{"type": f.Value.Type, "exact_value": f.Value.Text, "unit": f.Value.Unit}
			if f.Value.Currency != "" {
				value["currency"] = f.Value.Currency
			}
			if f.Value.Scale != 0 {
				value["scale"] = f.Value.Scale
			}
			m := map[string]any{"id": f.ID, "semantic_id": f.SemanticID, "semantic_version": f.Version, "grain": f.Grain, "key": keyMap(f.Key, scope), "state": f.State, "value": value, "value_witness_ids": formTCompleteUnique(f.ValueWitnessIDs), "control_witness_ids": formTCompleteUnique(f.ControlWitnessIDs), "semantic_receipt_id": reviewReceipt.ID, "status_receipt_id": reviewReceipt.ID, "policy_receipt_ids": []string{policyID, p.DefinitionPin.ID}}
			if scope {
				scopeFacts = append(scopeFacts, m)
			} else {
				m["components"] = f.Components
				m["transform_id"] = f.TransformID
				facts = append(facts, m)
			}
		}
	}
	coverage := []map[string]any{}
	for _, c := range p.CoverageAssertions {
		coverage = append(coverage, map[string]any{"id": c.ID, "domain": c.Domain, "key": keyMap(c.Key, false), "from": c.From, "to_exclusive": c.ToExclusive, "state": c.State, "witness_ids": c.WitnessIDs, "review_receipt_id": reviewReceipt.ID, "policy_receipt_id": policyID})
	}
	definitions := map[string]FormTSemanticDefinition{}
	for _, d := range FormTCompleteCatalog() {
		definitions[d.ID] = d
	}
	requirements := []map[string]any{}
	for _, q := range p.Requirements {
		grain := definitions[q.SemanticID].Grain
		if q.SemanticID == "pilot.payment_mode_cheque" {
			grain = "employee_establishment_payment_event"
		}
		m := map[string]any{"id": q.ID, "semantic_id": q.SemanticID, "semantic_version": formTCompleteVersion, "grain": grain, "key": keyMap(q.Key, false), "state": q.State, "witness_ids": q.WitnessIDs, "review_receipt_id": reviewReceipt.ID, "policy_receipt_id": policyID}
		if q.FactID != "" {
			m["fact_id"] = q.FactID
		}
		if q.State == "NONE_CONFIRMED" {
			m["coverage_assertion_id"] = "coverage-SUSPENSION"
		}
		requirements = append(requirements, m)
	}
	crossrows := []map[string]any{}
	for _, c := range p.Crosswalk.Content.Employees {
		crossrows = append(crossrows, map[string]any{"source_id": c.SourceID, "source_employee_key": c.SourceEmployeeKey, "entity_id": c.EntityID, "site_id": c.SiteID, "establishment_id": c.EstablishmentID, "employee_id": c.EmployeeID, "effective_from": c.EffectiveFrom, "effective_to_exclusive": c.EffectiveToExclusive})
	}
	receiptIDs := []string{}
	for _, receipt := range receipts {
		receiptIDs = append(receiptIDs, receipt.ID)
	}
	envelope := map[string]any{"schema": "form-t-reviewed-source-envelope-v1", "mode": FormTCompleteMode, "profile_id": p.ProfileID, "profile_sha256": p.ProfilePin.Digest, "period": p.Period, "currency": "INR", "money_scale": 2, "quantity_scale": 3,
		"pins":      map[string]any{"source_snapshot_sha256": p.Pins.SourceDigest, "source_selection_sha256": p.Pins.SelectionDigest, "parser_admission_sha256": p.Pins.AdmissionDigest, "mapping_review_sha256": p.ReviewDigest, "crosswalk_sha256": p.Crosswalk.Pin.Digest, "catalog_sha256": p.DefinitionPin.Digest, "transform_policy_sha256": p.PolicyPin.Digest, "status_policy_sha256": p.PolicyPin.Digest, "profile_sha256": p.ProfilePin.Digest, "population_sha256": populationReceipt.SHA256, "review_digest": p.ReviewDigest, "review_id": p.ReviewID, "batch_revision": p.Pins.BatchRevision, "validation_revision": p.Pins.ValidationRevision, "receipt_ids": receiptIDs},
		"originals": sources, "witnesses": witnesses, "facts": facts, "scope_facts": scopeFacts, "coverage_assertions": coverage, "requirements": requirements, "population": map[string]any{"complete": true, "count": 1, "members": []map[string]any{member}, "review_receipt_id": populationReceipt.ID}, "crosswalk": map[string]any{"receipt_id": p.Crosswalk.Pin.ID, "rows": crossrows}, "receipts": receipts}
	raw, e := json.Marshal(envelope)
	if e != nil || len(raw) > 2*1024*1024 {
		return nil, ErrFormTCompleteSource
	}
	return raw, nil
}

type FormTCompleteWitnessSample struct {
	SemanticID       string `json:"semantic_id"`
	ExactValue       string `json:"exact_value"`
	Unit             string `json:"unit"`
	Currency         string `json:"currency"`
	SourceRow        int    `json:"source_row"`
	PhysicalColumn   int    `json:"physical_column"`
	SourceLabel      string `json:"source_label"`
	RawValue         string `json:"raw_value"`
	RawKind          string `json:"raw_kind"`
	FormulaStatus    string `json:"formula_status"`
	MappingReceiptID string `json:"mapping_receipt_id"`
}

func (r *FormTCompleteReviewedSource) BasicWitness() (FormTCompleteWitnessSample, bool) {
	if r == nil || !r.valid {
		return FormTCompleteWitnessSample{}, false
	}
	for _, f := range r.projection.Facts {
		if f.SemanticID == "pilot.basic_wages" && len(f.ValueWitnessIDs) == 1 {
			w, ok := r.projection.Witnesses[f.ValueWitnessIDs[0]]
			if !ok || len(w.RawHeaders) != 1 {
				return FormTCompleteWitnessSample{}, false
			}
			return FormTCompleteWitnessSample{f.SemanticID, f.Value.Text, f.Value.Unit, f.Value.Currency, w.SourceRow, w.PhysicalColumn, w.RawHeaders[0].Value, w.Raw.LexicalValue, w.Raw.CellType, w.FormulaStatus, w.MappingReceipt.ID}, true
		}
	}
	return FormTCompleteWitnessSample{}, false
}
