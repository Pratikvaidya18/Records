package main

// This file is an internal, injectable SYNTHETIC-ONLY milestone. It adds no HTTP
// route, production authority, Store -> VersionRepository admission or renderer.
import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"sort"
	"strings"
	"sync"
	"time"
)

const FormTReviewedFactsSchema = "form-t-reviewed-source-facts-synthetic-1"
const FormTFactsInternalPurpose = "synthetic_form_t_internal_reviewed_facts"
const FormTReadinessPurpose = "synthetic_form_t_readiness_counts"
const formTNumericPolicy = "form-t-exact-money2-quantity3-nonnegative-v1"

func formTBasicDATransformPin() FormTReceiptPin {
	return FormTReceiptPin{ID: "sum-distinct-basic-and-da", Version: 1, Digest: digest(struct{ Policy, Inputs, Unit, Grain string }{"sum-distinct-basic-and-da-v1", "basic:pilot.basic_wages;da:pilot.dearness_allowance", "INR-major-scale2-exact-no-rounding", "employee_establishment_month;full-key-equality;distinct-witnesses"})}
}

var errFormTReview = errors.New("reviewed synthetic source unavailable or stale")

type FormTReceiptPin struct {
	ID      string `json:"id"`
	Version int    `json:"version"`
	Digest  string `json:"canonical_content_sha256"`
}
type FormTSourcePins struct {
	SourceRevision     int64  `json:"source_revision"`
	SourceDigest       string `json:"source_digest"`
	BatchRevision      int    `json:"batch_revision"`
	ValidationRevision int    `json:"validation_revision"`
	SelectionDigest    string `json:"selection_digest"`
	DefinitionDigest   string `json:"definition_digest"`
	AdmissionDigest    string `json:"admission_digest"`
	MappingSetToken    string `json:"mapping_set_token"`
	CrosswalkDigest    string `json:"crosswalk_digest"`
}
type FormTReviewScope struct {
	TenantID, OrganizationID, BatchID, ScopePin string
	Sites                                       []string
	Synthetic                                   bool
}
type FormTReviewerGrant struct {
	Subject      string
	Mandate      FormTReceiptPin
	DecisionTime string
	Synthetic    bool
}

// Implementations must resolve an authenticated source-owner mandate, not a
// client-supplied actor/approved flag. Only test implementations exist today.
type FormTReviewAuthority interface {
	AuthorizeFormTReview(context.Context, FormTReviewScope, FormTSourcePins, string) (FormTReviewerGrant, error)
}

// The lease must cover the entire callback, current source/review dependencies,
// all sites, principal and the specified purpose. This interface is not configured
// by main, and its existence does not qualify a privacy policy or production auth.
type FormTFactsLease interface {
	WithCurrentFormTFacts(context.Context, FormTReviewScope, FormTSourcePins, string, func(context.Context) error) error
}
type FormTTrustedReviewResolver interface {
	ResolveFormTReview(context.Context, FormTReviewScope, FormTSourcePins) (FormTCrosswalkReceipt, []FormTDictionary, error)
}
type FormTRowScope struct {
	TableID          string
	Row              int
	EntityID, SiteID string
}
type FormTEstablishmentRelation struct{ EntityID, SiteID, EstablishmentID, EffectiveFrom, EffectiveToExclusive string }
type FormTEmployeeRelation struct{ SourceID, SourceEmployeeKey, EntityID, SiteID, EstablishmentID, EmployeeID, EffectiveFrom, EffectiveToExclusive string }
type FormTPopulationMember struct{ EntityID, SiteID, EstablishmentID, EmployeeID string }
type FormTCrosswalkContent struct {
	ScopePin, SourceDigest       string
	Rows                         []FormTRowScope
	Establishments               []FormTEstablishmentRelation
	Employees                    []FormTEmployeeRelation
	Population                   []FormTPopulationMember
	CompleteForExplicitSelection bool
}
type FormTCrosswalkReceipt struct {
	Pin     FormTReceiptPin
	Content FormTCrosswalkContent
}
type FormTDictionary struct {
	Pin   FormTReceiptPin
	Codes map[string]string
}

type FormTBinding struct {
	SemanticID             string          `json:"semantic_id"`
	SemanticVersion        string          `json:"semantic_version"`
	ColumnID               string          `json:"source_column_id"`
	Grain                  string          `json:"grain"`
	EmployeeColumnID       string          `json:"employee_column_id"`
	PeriodColumnID         string          `json:"period_column_id"`
	UseReviewedBatchPeriod bool            `json:"use_reviewed_batch_period"`
	DateColumnID           string          `json:"date_column_id,omitempty"`
	DateLiteral            string          `json:"date_literal,omitempty"`
	CurrencyColumnID       string          `json:"currency_column_id,omitempty"`
	ScaleColumnID          string          `json:"scale_column_id,omitempty"`
	UnitColumnID           string          `json:"unit_column_id,omitempty"`
	NumericPolicy          string          `json:"numeric_policy,omitempty"`
	Dictionary             FormTReceiptPin `json:"dictionary,omitempty"`
	SourceAuthority        string          `json:"source_authority"`
}
type FormTComponentRule struct {
	SemanticID, SemanticVersion, Transform string
	TransformPin                           FormTReceiptPin
}
type FormTTableReview struct {
	TableID    string
	Bindings   []FormTBinding
	Components []FormTComponentRule
}
type FormTMappingReviewDraft struct{ Tables []FormTTableReview }
type FormTMappingReceiptContent struct {
	ReviewedPayloadDigest string
	CrosswalkReceipt      FormTReceiptPin
	DictionarySetDigest   string
	Schema                string
	SourcePins            FormTSourcePins
	ScopePin              string
	Table                 FormTTableReview
	Reviewer              FormTReviewerGrant
	Supersedes            *FormTReceiptPin
}
type FormTMappingReviewReceipt struct {
	Pin     FormTReceiptPin
	Content FormTMappingReceiptContent
}

// Both wrappers have private fields. A JSON body cannot mint verified inputs.
// They are detached snapshots; no legacy Approved flag is an authority input.
type VerifiedSourceSnapshot struct {
	originals        []IntakeSource
	selectionReceipt IntakeConfirmation
	batch            Batch
	pins             FormTSourcePins
	parserPins       map[string]FormTReceiptPin
	valid            bool
}
type ResolvedFormTReviewSet struct {
	receipts     []FormTMappingReviewReceipt
	crosswalk    FormTCrosswalkReceipt
	dictionaries []FormTDictionary
	pins         FormTSourcePins
	scope        FormTReviewScope
	valid        bool
}
type FormTFactResolver struct {
	mu        sync.Mutex
	source    VerifiedSourceSnapshot
	scope     FormTReviewScope
	authority FormTReviewAuthority
	trusted   FormTTrustedReviewResolver
	lease     FormTFactsLease
	active    ResolvedFormTReviewSet
	history   []ResolvedFormTReviewSet
	secret    [32]byte
}

// Canonical hashes here mean encoding/json of typed Go structs (field order) and
// sorted string-map keys, UTF-8 with Go HTML escaping. This is NOT RFC 8785/JCS.
func formTClone[T any](v T) T {
	raw, err := json.Marshal(v)
	if err != nil {
		panic("unserializable internal Form T type")
	}
	var out T
	if json.Unmarshal(raw, &out) != nil {
		panic("invalid internal Form T type")
	}
	return out
}
func formTPinOK(p FormTReceiptPin) bool {
	raw, e := hex.DecodeString(p.Digest)
	return p.ID != "" && p.Version > 0 && e == nil && len(raw) == sha256.Size && p.Digest == strings.ToLower(p.Digest)
}
func formTTableEvidence(t Table) any {
	return struct {
		SourceKind, FileHash, SheetName string
		Selection                       *HeaderSelection
		Columns                         []SourceColumn
		Headers                         []string
		Rows                            []Row
		RawCells                        map[string]SourceCell
		Formats                         *SheetFormats
		TemplateOnly                    bool
	}{t.SourceKind, t.FileHash, t.SheetName, t.SourceSelection, t.SourceColumns, t.Headers, t.Rows, t.RawCells, t.Formats, t.TemplateOnly}
}

func verifyFormTSyntheticSource(batch Batch, intake Intake, revision int64) (VerifiedSourceSnapshot, error) {
	b, in := formTClone(batch), formTClone(intake)
	if revision < 1 || b.ID == "" || b.ClientID == "" || b.Revision < 1 || b.ValidationVersion < 0 || !validPeriod(b.Period) || in.BatchID != b.ID || in.ClientID != b.ClientID || in.Period != b.Period || in.ID == "" || in.ConfirmedRequest == nil || !in.ConfirmedRequest.Confirmed || in.ConfirmedRequest.Version != in.Version || digest(in.ConfirmedRequest) != in.ConfirmationFingerprint || len(in.Sources) == 0 || len(in.Sources) > 12 || len(b.Tables) == 0 || len(b.Tables) > 100 || len(b.CollectionResponses) > 0 {
		return VerifiedSourceSnapshot{}, errFormTReview
	}
	if len(in.ConfirmedRequest.Sources) != len(in.Sources) {
		return VerifiedSourceSnapshot{}, errFormTReview
	}
	tableSeen, sourceSeen := map[string]bool{}, map[string]bool{}
	parserPins := map[string]FormTReceiptPin{}
	for _, choice := range in.ConfirmedRequest.Sources {
		var source *IntakeSource
		for i := range in.Sources {
			if in.Sources[i].ID == choice.SourceID {
				if source != nil {
					return VerifiedSourceSnapshot{}, errFormTReview
				}
				source = &in.Sources[i]
			}
		}
		if source == nil || source.ID == "" || sourceSeen[source.ID] {
			return VerifiedSourceSnapshot{}, errFormTReview
		}
		sourceSeen[source.ID] = true
		// Reparse original bytes. A forged cached Discovery/Table or formula cache
		// cannot gain literal-only admission just by carrying a matching DTO hash.
		discovered, err := discoverSource(source.FileName, source.Raw, nil)
		if err != nil || source.Discovery == nil || discovered.FileHash != source.Discovery.FileHash || discovered.GridHash != source.Discovery.GridHash {
			return VerifiedSourceSnapshot{}, errFormTReview
		}
		selected, err := confirmSource(discovered, choice.Selection)
		if err != nil {
			return VerifiedSourceSnapshot{}, errFormTReview
		}
		for _, item := range selected {
			matches := 0
			for _, t := range b.Tables {
				if t.SourceID != source.ID || !reflect.DeepEqual(t.SourceSelection, &item.Selection) {
					continue
				}
				matches++
				if t.ID == "" || tableSeen[t.ID] || t.IntakeID != in.ID || t.SourceGridHash != discovered.GridHash || t.SourceSheetHash != choice.Selection.SheetHashes[item.Selection.SheetID] || digest(formTTableEvidence(t)) != digest(formTTableEvidence(item.Table)) {
					return VerifiedSourceSnapshot{}, errFormTReview
				}
				tableSeen[t.ID] = true
				content := struct{ Policy, SourceID, OriginalDigest, GridDigest, SelectionDigest, TableDigest string }{"strict-guided-literal-reparse-v1", source.ID, discovered.FileHash, discovered.GridHash, digest(choice.Selection), digest(formTTableEvidence(t))}
				parserPins[t.ID] = FormTReceiptPin{ID: "form-t-literal-admission:" + t.ID, Version: 1, Digest: digest(content)}
			}
			if matches != 1 {
				return VerifiedSourceSnapshot{}, errFormTReview
			}
		}
	}
	if len(tableSeen) != len(b.Tables) {
		return VerifiedSourceSnapshot{}, errFormTReview
	}
	raw, _ := json.Marshal(b)
	pins := FormTSourcePins{SourceRevision: revision, SourceDigest: hash(raw), BatchRevision: b.Revision, ValidationRevision: b.ValidationVersion, SelectionDigest: in.ConfirmationFingerprint, DefinitionDigest: digest(formTSemanticDefinitions()), AdmissionDigest: digest(parserPins)}
	return VerifiedSourceSnapshot{batch: b, pins: pins, parserPins: parserPins, originals: in.Sources, selectionReceipt: *in.ConfirmedRequest, valid: true}, nil
}

// NewFormTReviewedSyntheticResolver verifies literal evidence, not a production
// admission transaction. Trusted adapters and current-purpose leases are mandatory;
// absent adapters leave this entire internal path unavailable.
func NewFormTReviewedSyntheticResolver(batch Batch, intake Intake, sourceRevision int64, scope FormTReviewScope, authority FormTReviewAuthority, trusted FormTTrustedReviewResolver, lease FormTFactsLease) (*FormTFactResolver, error) {
	if !scope.Synthetic || scope.TenantID == "" || scope.OrganizationID != batch.ClientID || scope.BatchID != batch.ID || scope.ScopePin == "" || len(scope.Sites) == 0 || authority == nil || trusted == nil || lease == nil {
		return nil, errFormTReview
	}
	seen := map[string]bool{}
	for _, site := range scope.Sites {
		if site == "" || seen[site] {
			return nil, errFormTReview
		}
		seen[site] = true
	}
	source, err := verifyFormTSyntheticSource(batch, intake, sourceRevision)
	if err != nil {
		return nil, err
	}
	r := &FormTFactResolver{source: source, scope: formTClone(scope), authority: authority, trusted: trusted, lease: lease}
	if _, err := rand.Read(r.secret[:]); err != nil {
		return nil, errFormTReview
	}
	return r, nil
}
func (r *FormTFactResolver) Pins() FormTSourcePins {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.active.valid {
		return r.active.pins
	}
	return r.source.pins
}

func formTValidateDraft(s VerifiedSourceSnapshot, d FormTMappingReviewDraft, dicts []FormTDictionary) error {
	defs := map[string]FormTSemanticDefinition{}
	for _, v := range formTSemanticDefinitions() {
		defs[v.ID] = v
	}
	dictionaries := map[FormTReceiptPin]bool{}
	for _, v := range dicts {
		if !formTPinOK(v.Pin) || v.Pin.Digest != digest(v.Codes) || len(v.Codes) == 0 || dictionaries[v.Pin] {
			return errFormTReview
		}
		dictionaries[v.Pin] = true
		for k, x := range v.Codes {
			if strings.TrimSpace(k) == "" || strings.TrimSpace(x) == "" || len(k) > 64 || len(x) > 64 || strings.ContainsAny(k+x, "\x00\r\n") {
				return errFormTReview
			}
		}
	}
	if len(d.Tables) != len(s.batch.Tables) {
		return errFormTReview
	}
	seen := map[string]bool{}
	for _, tr := range d.Tables {
		var table *Table
		for i := range s.batch.Tables {
			if s.batch.Tables[i].ID == tr.TableID {
				table = &s.batch.Tables[i]
			}
		}
		if table == nil || seen[tr.TableID] || len(tr.Bindings) > 512 || len(tr.Components) > 1 {
			return errFormTReview
		}
		seen[tr.TableID] = true
		cols := map[string]bool{}
		for _, c := range table.SourceColumns {
			cols[c.Key] = true
		}
		bindings := map[string]bool{}
		for index, b := range tr.Bindings {
			if index > 0 {
				first := tr.Bindings[0]
				if b.EmployeeColumnID != first.EmployeeColumnID || b.PeriodColumnID != first.PeriodColumnID || b.UseReviewedBatchPeriod != first.UseReviewedBatchPeriod {
					return errFormTReview
				}
			}
			def, ok := defs[b.SemanticID]
			if !ok || def.Version != b.SemanticVersion || def.Grain != b.Grain || !cols[b.ColumnID] || !cols[b.EmployeeColumnID] || b.SourceAuthority != "reviewed-selected-literal-source-v1" || ((b.PeriodColumnID != "") == b.UseReviewedBatchPeriod) || (b.PeriodColumnID != "" && !cols[b.PeriodColumnID]) {
				return errFormTReview
			}
			for _, c := range []string{b.DateColumnID, b.CurrencyColumnID, b.ScaleColumnID, b.UnitColumnID} {
				if c != "" && !cols[c] {
					return errFormTReview
				}
			}
			if b.Grain == "employee_establishment_date" {
				if (b.DateColumnID == "") == (b.DateLiteral == "") {
					return errFormTReview
				}
				if b.DateLiteral != "" {
					day, e := time.Parse("2006-01-02", b.DateLiteral)
					if e != nil || day.Format("2006-01") != s.batch.Period {
						return errFormTReview
					}
				}
				if !dictionaries[b.Dictionary] {
					return errFormTReview
				}
			} else if b.DateColumnID != "" || b.DateLiteral != "" || b.Dictionary != (FormTReceiptPin{}) {
				return errFormTReview
			}
			if def.ValueType == "decimal_money" {
				if b.NumericPolicy != formTNumericPolicy || b.CurrencyColumnID == "" || b.ScaleColumnID == "" || b.UnitColumnID != "" {
					return errFormTReview
				}
			} else if def.ValueType == "decimal_quantity" {
				if b.NumericPolicy != formTNumericPolicy || b.UnitColumnID == "" || b.CurrencyColumnID != "" || b.ScaleColumnID != "" {
					return errFormTReview
				}
			} else if b.NumericPolicy != "" || b.CurrencyColumnID != "" || b.ScaleColumnID != "" || b.UnitColumnID != "" {
				return errFormTReview
			}
			// A literal value cell cannot be replicated across meanings or dates.
			// Wide attendance needs separate physical columns; long form needs separate rows.
			key := b.ColumnID
			if bindings[key] {
				return errFormTReview
			}
			bindings[key] = true
		}
		for _, c := range tr.Components {
			def := defs[c.SemanticID]
			if c.SemanticID != "pilot.basic_plus_da" || c.SemanticVersion != def.Version || c.Transform != "sum-distinct-basic-and-da-v1" || c.TransformPin != formTBasicDATransformPin() {
				return errFormTReview
			}
		}
	}
	return nil
}

// ReviewMappings is an internal synthetic adapter seam, never a browser DTO route.
// The immutable receipt binds exact selectors, source/pre-review pins, dictionaries,
// independent trusted crosswalk, reviewer mandate, timestamp and predecessor.
func (r *FormTFactResolver) ReviewMappings(ctx context.Context, expected FormTSourcePins, draft FormTMappingReviewDraft) (FormTSourcePins, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	current := r.source.pins
	if r.active.valid {
		current = r.active.pins
	}
	if expected != current {
		return FormTSourcePins{}, errFormTReview
	}
	d := formTClone(draft)
	var result FormTSourcePins
	previousActive, previousHistory := r.active, len(r.history)
	err := r.lease.WithCurrentFormTFacts(ctx, formTClone(r.scope), current, FormTFactsInternalPurpose, func(ctx context.Context) error {
		crosswalk, dicts, err := r.trusted.ResolveFormTReview(ctx, formTClone(r.scope), r.source.pins)
		if err != nil {
			return errFormTReview
		}
		crosswalk, dicts = formTClone(crosswalk), formTClone(dicts)
		if !formTPinOK(crosswalk.Pin) || crosswalk.Pin.Digest != digest(crosswalk.Content) || crosswalk.Content.ScopePin != r.scope.ScopePin || crosswalk.Content.SourceDigest != r.source.pins.SourceDigest || formTValidateDraft(r.source, d, dicts) != nil {
			return errFormTReview
		}
		reviewDigest := digest(struct {
			Draft        FormTMappingReviewDraft
			Crosswalk    FormTCrosswalkReceipt
			Dictionaries []FormTDictionary
		}{d, crosswalk, dicts})
		grant, err := r.authority.AuthorizeFormTReview(ctx, formTClone(r.scope), r.source.pins, reviewDigest)
		if err != nil || !grant.Synthetic || grant.Subject == "" || !formTPinOK(grant.Mandate) {
			return errFormTReview
		}
		if _, err = time.Parse(time.RFC3339Nano, grant.DecisionTime); err != nil {
			return errFormTReview
		}
		set := ResolvedFormTReviewSet{crosswalk: crosswalk, dictionaries: dicts, scope: formTClone(r.scope), pins: r.source.pins, valid: true}
		sort.Slice(d.Tables, func(i, j int) bool { return d.Tables[i].TableID < d.Tables[j].TableID })
		for _, tr := range d.Tables {
			var previous *FormTMappingReviewReceipt
			for i := range r.active.receipts {
				if r.active.receipts[i].Content.Table.TableID == tr.TableID {
					v := r.active.receipts[i]
					previous = &v
				}
			}
			content := FormTMappingReceiptContent{Schema: FormTReviewedFactsSchema, SourcePins: r.source.pins, ScopePin: r.scope.ScopePin, Table: tr, Reviewer: grant, ReviewedPayloadDigest: reviewDigest, CrosswalkReceipt: crosswalk.Pin, DictionarySetDigest: digest(dicts)}
			version := 1
			receiptID := "form-t-semantic-review:" + tr.TableID
			if previous != nil {
				if reflect.DeepEqual(previous.Content.Table, tr) && reflect.DeepEqual(r.active.crosswalk, crosswalk) && reflect.DeepEqual(r.active.dictionaries, dicts) && previous.Content.Reviewer.Subject == grant.Subject && previous.Content.Reviewer.Mandate == grant.Mandate {
					set.receipts = append(set.receipts, *previous)
					continue
				}
				p := previous.Pin
				content.Supersedes = &p
				version = p.Version + 1
			}
			set.receipts = append(set.receipts, FormTMappingReviewReceipt{Pin: FormTReceiptPin{receiptID, version, digest(content)}, Content: content})
		}
		set.pins.CrosswalkDigest = digest(struct {
			Crosswalk    FormTCrosswalkReceipt
			Dictionaries []FormTDictionary
		}{crosswalk, dicts})
		set.pins.MappingSetToken = digest(set.receipts)
		r.active = set
		r.history = append(r.history, set)
		result = set.pins
		return nil
	})
	if err != nil {
		r.active = previousActive
		r.history = r.history[:previousHistory]
		return FormTSourcePins{}, errFormTReview
	}
	return result, nil
}

func (r *FormTFactResolver) WithReviewedFacts(ctx context.Context, expected FormTSourcePins, fn func(FormTFactProjection) error) error {
	return r.withProjection(ctx, expected, FormTFactsInternalPurpose, fn)
}
func (r *FormTFactResolver) WithReadiness(ctx context.Context, expected FormTSourcePins, fn func(FormTPublicReadiness) error) error {
	if fn == nil {
		return errFormTReview
	}
	return r.withProjection(ctx, expected, FormTReadinessPurpose, func(p FormTFactProjection) error { return fn(p.PublicReadiness()) })
}
func (r *FormTFactResolver) withProjection(ctx context.Context, expected FormTSourcePins, purpose string, fn func(FormTFactProjection) error) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if !r.active.valid || expected != r.active.pins || fn == nil {
		return errFormTReview
	}
	return r.lease.WithCurrentFormTFacts(ctx, formTClone(r.scope), expected, purpose, func(ctx context.Context) error {
		// Re-resolve authority dependencies inside this lease. A serialized receipt or
		// a cached readiness token cannot authorize later read/commit/download effects.
		cw, dicts, e := r.trusted.ResolveFormTReview(ctx, formTClone(r.scope), r.source.pins)
		if e != nil || digest(struct {
			Crosswalk    FormTCrosswalkReceipt
			Dictionaries []FormTDictionary
		}{cw, dicts}) != expected.CrosswalkDigest {
			return errFormTReview
		}
		p, e := BuildReviewedFormTFacts(r.source, r.active)
		if e != nil {
			return e
		}
		mac := hmac.New(sha256.New, r.secret[:])
		mac.Write([]byte(digest(p)))
		p.Readiness.OpaqueReadinessToken = hex.EncodeToString(mac.Sum(nil))
		return fn(formTClone(p))
	})
}
func formTSourceAddress(row, col int) string { return fmt.Sprintf("%d:%d", row, col) }
