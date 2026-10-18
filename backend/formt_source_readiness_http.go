package main

// Optional local synthetic demonstration. This route never enters or replaces
// the protected Application; client_id is only the existing development namespace.
import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"os"
	"sort"
	"strings"
)

const formTDevProfileID = "synthetic-payroll-literals-v1"
const formTDevSchema = "form-t-source-readiness-local-v1"
const formTDevRoot = "/api/form-t-source-readiness"

type FormTLocalSourceReviewContent struct {
	ID            string                      `json:"review_id"`
	ClientID      string                      `json:"client_id"`
	BatchID       string                      `json:"batch_id"`
	IntakeID      string                      `json:"intake_id"`
	ProfileID     string                      `json:"profile_id"`
	ProposalToken string                      `json:"proposal_token"`
	Pins          FormTSourcePins             `json:"pins"`
	Receipts      []FormTMappingReviewReceipt `json:"mapping_receipts"`
	Crosswalk     FormTCrosswalkReceipt       `json:"crosswalk_receipt"`
	Dictionaries  []FormTDictionary           `json:"dictionaries"`
	ReadinessSeed string                      `json:"readiness_seed"`
	CreatedAt     string                      `json:"created_at"`
}
type FormTLocalSourceReview struct {
	Content FormTLocalSourceReviewContent `json:"content"`
	Digest  string                        `json:"review_digest"`
}
type formTDevSelector struct {
	ColumnID   string `json:"source_column_id"`
	Label      string `json:"source_label"`
	Column     int    `json:"physical_column"`
	SemanticID string `json:"semantic_id"`
	Grain      string `json:"grain"`
	Unit       string `json:"unit"`
}
type formTDevProposal struct {
	Schema                     string             `json:"schema"`
	ProfileID                  string             `json:"profile_id"`
	ProfileLabel               string             `json:"profile_label"`
	BatchID                    string             `json:"batch_id"`
	ExpectedBatchRevision      int                `json:"expected_batch_revision"`
	ExpectedValidationRevision int                `json:"expected_validation_revision"`
	Token                      string             `json:"proposal_token"`
	Selectors                  []formTDevSelector `json:"selectors"`
	SelectedRows               int                `json:"selected_rows"`
	ScopeLabel                 string             `json:"scope_label"`
	SyntheticOnly              bool               `json:"synthetic_only"`
	IdentityQualified          bool               `json:"identity_qualified"`
}

type formTDevLeaseKey struct{}
type formTDevAdapters struct {
	client, batchID, intakeID string
	pins                      FormTSourcePins
	scope                     FormTReviewScope
	crosswalk                 FormTCrosswalkReceipt
}

func (a *formTDevAdapters) WithCurrentFormTFacts(ctx context.Context, scope FormTReviewScope, pins FormTSourcePins, purpose string, fn func(context.Context) error) error {
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if !formTDevEnabled() || scope.ScopePin != a.scope.ScopePin || scope.TenantID != a.scope.TenantID || scope.OrganizationID != a.client || purpose != FormTFactsInternalPurpose && purpose != FormTReadinessPurpose {
		return errFormTReview
	}
	// The HTTP caller holds the same Store mutex throughout source lookup, exact
	// reparse, projection and response. Source/table/selection identities are checked
	// jointly; no cached review is permission to substitute a different intake.
	b, in := store.Batches[a.batchID], store.Intakes[a.intakeID]
	if b == nil || in == nil || b.ClientID != a.client || in.ClientID != a.client {
		return errFormTReview
	}
	current, e := verifyFormTSyntheticSource(*b, *in, int64(b.Revision))
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if e != nil || current.pins != a.pins {
		return errFormTReview
	}
	base := pins
	base.MappingSetToken = ""
	base.CrosswalkDigest = ""
	if base != a.pins {
		return errFormTReview
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	return fn(context.WithValue(ctx, formTDevLeaseKey{}, a.scope.ScopePin))
}
func (a *formTDevAdapters) ResolveFormTReview(ctx context.Context, scope FormTReviewScope, pins FormTSourcePins) (FormTCrosswalkReceipt, []FormTDictionary, error) {
	if ctx.Value(formTDevLeaseKey{}) != a.scope.ScopePin || pins != a.pins {
		return FormTCrosswalkReceipt{}, nil, errFormTReview
	}
	return formTClone(a.crosswalk), []FormTDictionary{}, nil
}
func (a *formTDevAdapters) AuthorizeFormTReview(ctx context.Context, scope FormTReviewScope, pins FormTSourcePins, payload string) (FormTReviewerGrant, error) {
	if ctx.Value(formTDevLeaseKey{}) != a.scope.ScopePin || pins != a.pins || payload == "" {
		return FormTReviewerGrant{}, errFormTReview
	}
	return FormTReviewerGrant{Subject: "local-synthetic-profile-reviewer", Mandate: FormTReceiptPin{ID: "local-synthetic-profile-mandate", Version: 1, Digest: digest(struct{ Profile, Scope, Source string }{formTDevProfileID, a.scope.ScopePin, pins.SourceDigest})}, DecisionTime: now(), Synthetic: true}, nil
}
func formTDevEnabled() bool {
	return os.Getenv("RECORDS_DEVELOPMENT_MODE") == "synthetic-only" && os.Getenv("RECORDS_FORM_T_SOURCE_READINESS") == "enabled"
}
func formTDevFailure(w http.ResponseWriter, status int, code, message string) {
	reply(w, status, map[string]string{"error": message, "code": code})
}
func formTDevCurrentFailure(w http.ResponseWriter, r *http.Request) {
	if r.Context().Err() != nil {
		formTDevFailure(w, 408, "REQUEST_CANCELED", "The request was canceled. Recheck the existing review when ready.")
		return
	}
	formTDevFailure(w, 409, "SOURCE_REVIEW_STALE", "The retained source, selected scope or review pins changed. Inspect the current source and review it again.")
}
func formTDevJSON(w http.ResponseWriter, r *http.Request, keys []string, out any) bool {
	raw, e := io.ReadAll(http.MaxBytesReader(w, r.Body, 16<<10))
	if e != nil || !collectionUniqueJSON(raw) {
		formTDevFailure(w, 400, "INVALID_REQUEST", "Use one bounded JSON object with exact allowed keys.")
		return false
	}
	var fields map[string]json.RawMessage
	if json.Unmarshal(raw, &fields) != nil || fields == nil || len(fields) != len(keys) {
		formTDevFailure(w, 400, "INVALID_REQUEST", "Use exactly the supported request fields.")
		return false
	}
	for _, key := range keys {
		if rawValue, ok := fields[key]; !ok || bytes.Equal(bytes.TrimSpace(rawValue), []byte("null")) {
			formTDevFailure(w, 400, "INVALID_REQUEST", "Use exactly the supported request fields.")
			return false
		}
	}
	d := json.NewDecoder(bytes.NewReader(raw))
	d.DisallowUnknownFields()
	if d.Decode(out) != nil {
		formTDevFailure(w, 400, "INVALID_REQUEST", "The request field types are invalid.")
		return false
	}
	return true
}
func formTDevBatch(client, batchID string) (*Batch, *Intake, error) {
	b := store.Batches[batchID]
	if b == nil || b.ClientID != client || len(b.Tables) != 1 || len(b.Tables[0].Rows) > 2 {
		return nil, nil, errFormTReview
	}
	table := b.Tables[0]
	in := store.Intakes[table.IntakeID]
	if in == nil || in.ClientID != client || in.BatchID != b.ID || len(in.Sources) != 1 || in.Sources[0].ID != table.SourceID {
		return nil, nil, errFormTReview
	}
	return b, in, nil
}
func formTDevProfile(b *Batch) (FormTMappingReviewDraft, []formTDevSelector, error) {
	if len(b.Tables) != 1 {
		return FormTMappingReviewDraft{}, nil, errFormTReview
	}
	t := b.Tables[0]
	if t.TemplateOnly || len(t.Rows) == 0 || len(t.SourceColumns) != 9 || t.SourceSelection == nil || (t.SourceSelection.HeaderMode != "" && t.SourceSelection.HeaderMode != "single") {
		return FormTMappingReviewDraft{}, nil, errFormTReview
	}
	labels := map[string]string{}
	columns := map[string]SourceColumn{}
	allowed := map[string]bool{}
	for _, label := range []string{"Employee", "Name", "Period", "Basic", "DA", "Currency", "Scale", "Days", "Unit"} {
		allowed[label] = true
	}
	for _, c := range t.SourceColumns {
		if !allowed[c.Label] || labels[c.Label] != "" || len(c.RawHeaders) != 1 || c.RawHeaders[0].Value != c.Label {
			return FormTMappingReviewDraft{}, nil, errFormTReview
		}
		labels[c.Label] = c.Key
		columns[c.Key] = c
	}
	// Fixed synthetic identity vocabulary is a scope restriction, not a source-value
	// fallback. Amounts, blanks, units and periods come only from the uploaded cells.
	names := map[string]string{"SYN-A": "Sample Alpha", "SYN-B": "Sample Beta"}
	for _, row := range t.Rows {
		emp := row.Values[labels["Employee"]]
		if names[emp] == "" || row.Values[labels["Name"]] != names[emp] {
			return FormTMappingReviewDraft{}, nil, errFormTReview
		}
	}
	defs := map[string]FormTSemanticDefinition{}
	for _, d := range formTSemanticDefinitions() {
		defs[d.ID] = d
	}
	tr := FormTTableReview{TableID: t.ID}
	selectors := []formTDevSelector{}
	for _, pair := range [][2]string{{"Employee", "pilot.employee_id"}, {"Name", "pilot.employee_name"}, {"Basic", "pilot.basic_wages"}, {"DA", "pilot.dearness_allowance"}, {"Days", "pilot.payable_days"}} {
		def := defs[pair[1]]
		binding := FormTBinding{SemanticID: def.ID, SemanticVersion: def.Version, ColumnID: labels[pair[0]], Grain: def.Grain, EmployeeColumnID: labels["Employee"], PeriodColumnID: labels["Period"], SourceAuthority: "reviewed-selected-literal-source-v1"}
		if def.ValueType == "decimal_money" {
			binding.CurrencyColumnID = labels["Currency"]
			binding.ScaleColumnID = labels["Scale"]
			binding.NumericPolicy = formTNumericPolicy
		}
		if def.ValueType == "decimal_quantity" {
			binding.UnitColumnID = labels["Unit"]
			binding.NumericPolicy = formTNumericPolicy
		}
		tr.Bindings = append(tr.Bindings, binding)
		c := columns[binding.ColumnID]
		selectors = append(selectors, formTDevSelector{c.Key, c.Label, c.Column, def.ID, def.Grain, def.Unit})
	}
	tr.Components = []FormTComponentRule{{SemanticID: "pilot.basic_plus_da", SemanticVersion: defs["pilot.basic_plus_da"].Version, Transform: "sum-distinct-basic-and-da-v1", TransformPin: formTBasicDATransformPin()}}
	// Expose the reviewed control selectors too, so their source declarations are
	// visible before creating the immutable semantic review.
	for _, pair := range [][2]string{{"Period", "control.reviewed_period"}, {"Currency", "control.declared_currency"}, {"Scale", "control.declared_money_scale"}, {"Unit", "control.declared_quantity_unit"}} {
		c := columns[labels[pair[0]]]
		selectors = append(selectors, formTDevSelector{c.Key, c.Label, c.Column, pair[1], "source_control", "reviewed_literal"})
	}
	sort.Slice(selectors, func(i, j int) bool { return selectors[i].Column < selectors[j].Column })
	return FormTMappingReviewDraft{Tables: []FormTTableReview{tr}}, selectors, nil
}
func formTDevResolver(b *Batch, in *Intake) (*FormTFactResolver, FormTMappingReviewDraft, formTDevProposal, error) {
	draft, selectors, e := formTDevProfile(b)
	if e != nil {
		return nil, draft, formTDevProposal{}, e
	}
	source, e := verifyFormTSyntheticSource(*b, *in, int64(b.Revision))
	if e != nil {
		return nil, draft, formTDevProposal{}, e
	}
	scope := FormTReviewScope{TenantID: "local-synthetic-tenant", OrganizationID: b.ClientID, BatchID: b.ID, ScopePin: digest(struct{ Client, Batch, Source, Profile string }{b.ClientID, b.ID, source.pins.SourceDigest, formTDevProfileID}), Sites: []string{"synthetic-review-site"}, Synthetic: true}
	first, next, _ := formTMonth(b.Period)
	cw := FormTCrosswalkContent{ScopePin: scope.ScopePin, SourceDigest: source.pins.SourceDigest, CompleteForExplicitSelection: true, Establishments: []FormTEstablishmentRelation{{"synthetic-review-entity", "synthetic-review-site", "synthetic-review-legal-establishment", first, next}}}
	employeeColumn := draft.Tables[0].Bindings[0].EmployeeColumnID
	seen := map[string]bool{}
	for _, row := range b.Tables[0].Rows {
		key := row.Values[employeeColumn]
		canonical := map[string]string{"SYN-A": "synthetic-employee-a", "SYN-B": "synthetic-employee-b"}[key]
		cw.Rows = append(cw.Rows, FormTRowScope{b.Tables[0].ID, row.RowNumber, "synthetic-review-entity", "synthetic-review-site"})
		if !seen[key] {
			seen[key] = true
			cw.Employees = append(cw.Employees, FormTEmployeeRelation{b.Tables[0].SourceID, key, "synthetic-review-entity", "synthetic-review-site", "synthetic-review-legal-establishment", canonical, first, next})
			cw.Population = append(cw.Population, FormTPopulationMember{"synthetic-review-entity", "synthetic-review-site", "synthetic-review-legal-establishment", canonical})
		}
	}
	adapters := &formTDevAdapters{client: b.ClientID, batchID: b.ID, intakeID: in.ID, pins: source.pins, scope: scope, crosswalk: FormTCrosswalkReceipt{Pin: FormTReceiptPin{ID: "synthetic-profile-crosswalk:" + b.ID, Version: 1, Digest: digest(cw)}, Content: cw}}
	resolver, e := NewFormTReviewedSyntheticResolver(*b, *in, int64(b.Revision), scope, adapters, adapters, adapters)
	if e != nil {
		return nil, draft, formTDevProposal{}, e
	}
	token := digest(struct {
		Pins      FormTSourcePins
		Profile   string
		Draft     FormTMappingReviewDraft
		Crosswalk FormTCrosswalkReceipt
	}{source.pins, formTDevProfileID, draft, adapters.crosswalk})
	proposal := formTDevProposal{Schema: formTDevSchema, ProfileID: formTDevProfileID, ProfileLabel: "Reviewed synthetic payroll literals", BatchID: b.ID, ExpectedBatchRevision: b.Revision, ExpectedValidationRevision: b.ValidationVersion, Token: token, Selectors: selectors, SelectedRows: len(b.Tables[0].Rows), ScopeLabel: "Synthetic review site → separate synthetic legal establishment; SYN-A/SYN-B only", SyntheticOnly: true}
	return resolver, draft, proposal, nil
}
func formTDevReviewView(record FormTLocalSourceReview) any {
	return map[string]any{"review_id": record.Content.ID, "review_digest": record.Digest, "batch_id": record.Content.BatchID, "profile_id": record.Content.ProfileID, "synthetic_only": true, "identity_qualified": false}
}
func formTDevRestore(client string, record FormTLocalSourceReview) (*FormTFactResolver, error) {
	c := record.Content
	if c.ClientID != client || record.Digest != digest(c) || c.ProfileID != formTDevProfileID || len(c.ReadinessSeed) != 64 {
		return nil, errFormTReview
	}
	b, in, e := formTDevBatch(client, c.BatchID)
	if e != nil || in.ID != c.IntakeID {
		return nil, errFormTReview
	}
	resolver, _, proposal, e := formTDevResolver(b, in)
	if e != nil || proposal.Token != c.ProposalToken {
		return nil, errFormTReview
	}
	resolver.secret = sha256.Sum256([]byte(c.ReadinessSeed))
	resolver.active = ResolvedFormTReviewSet{receipts: formTClone(c.Receipts), crosswalk: formTClone(c.Crosswalk), dictionaries: formTClone(c.Dictionaries), pins: c.Pins, scope: formTClone(resolver.scope), valid: true}
	if _, e = BuildReviewedFormTFacts(resolver.source, resolver.active); e != nil {
		return nil, errFormTReview
	}
	return resolver, nil
}

// formTSourceReadinessRoute must be called only while the legacy Store mutex and
// its existing mutation rollback guard are held. It cannot authorize real data.
func formTSourceReadinessRoute(w http.ResponseWriter, r *http.Request) {
	query, queryErr := url.ParseQuery(r.URL.RawQuery)
	client := query.Get("client_id")
	if queryErr != nil || !scopeRE.MatchString(client) || len(query) != 1 || len(query["client_id"]) != 1 {
		formTDevFailure(w, 400, "INVALID_CLIENT", "One explicit development client_id is required.")
		return
	}
	if r.Context().Err() != nil {
		formTDevCurrentFailure(w, r)
		return
	}
	tail := strings.TrimPrefix(r.URL.Path, formTDevRoot)
	if tail == "/capabilities" && r.Method == "GET" {
		reply(w, 200, map[string]any{"schema": formTDevSchema, "enabled": formTDevEnabled(), "synthetic_only": true, "identity_qualified": false, "semantic_requirements": 44, "output_slots": 77, "profiles": []map[string]string{{"id": formTDevProfileID, "label": "Reviewed synthetic payroll literals"}}, "samples": []map[string]string{{"id": "layout-a", "label": "Sample A · 100.25 basic + 25.00 DA", "url": formTDevRoot + "/samples/layout-a.csv?client_id=" + client}, {"id": "layout-b", "label": "Sample B · reordered columns, 200.50 basic, missing DA", "url": formTDevRoot + "/samples/layout-b.csv?client_id=" + client}}})
		return
	}
	if !formTDevEnabled() {
		formTDevFailure(w, 503, "SYNTHETIC_SOURCE_READINESS_DISABLED", "This optional source-readiness demonstration is disabled.")
		return
	}
	if strings.HasPrefix(tail, "/samples/") && r.Method == "GET" {
		var raw, name string
		switch tail {
		case "/samples/layout-a.csv":
			name = "form-t-synthetic-layout-a.csv"
			raw = "Employee,Name,Period,Basic,DA,Currency,Scale,Days,Unit\nSYN-A,Sample Alpha,2026-09,100.25,25.00,INR,2,3.125,days\n"
		case "/samples/layout-b.csv":
			name = "form-t-synthetic-layout-b.csv"
			raw = "Synthetic title\n\nDA,Employee,Scale,Name,Days,Currency,Basic,Period,Unit\n,SYN-B,2,Sample Beta,2,INR,200.50,2026-09,days\n"
		default:
			formTDevFailure(w, 404, "NOT_FOUND", "Synthetic sample not found.")
			return
		}
		w.Header().Set("Content-Type", "text/csv; charset=utf-8")
		w.Header().Set("Content-Disposition", `attachment; filename="`+name+`"`)
		w.WriteHeader(200)
		_, _ = io.WriteString(w, raw)
		return
	}
	parts := strings.Split(strings.Trim(tail, "/"), "/")
	if len(parts) == 3 && parts[0] == "batches" && parts[2] == "proposal" && r.Method == "GET" {
		b, in, e := formTDevBatch(client, parts[1])
		if e != nil {
			formTDevFailure(w, 422, "SYNTHETIC_PROFILE_UNSUPPORTED", "Use one confirmed synthetic sample table with at most two SYN-A/SYN-B rows and the registered literal headers.")
			return
		}
		_, _, proposal, e := formTDevResolver(b, in)
		if e != nil {
			formTDevFailure(w, 422, "SYNTHETIC_PROFILE_UNSUPPORTED", "This selected source does not match the known synthetic identity/header profile, or its retained evidence changed. No fixture facts were substituted.")
			return
		}
		if r.Context().Err() != nil {
			formTDevCurrentFailure(w, r)
			return
		}
		reply(w, 200, proposal)
		return
	}
	if tail == "/reviews" && r.Method == "POST" {
		var req struct {
			BatchID                    string `json:"batch_id"`
			ExpectedBatchRevision      int    `json:"expected_batch_revision"`
			ExpectedValidationRevision int    `json:"expected_validation_revision"`
			ProfileID                  string `json:"profile_id"`
			ProposalToken              string `json:"proposal_token"`
		}
		if !formTDevJSON(w, r, []string{"batch_id", "expected_batch_revision", "expected_validation_revision", "profile_id", "proposal_token"}, &req) {
			return
		}
		b, in, e := formTDevBatch(client, req.BatchID)
		if e != nil || req.ProfileID != formTDevProfileID {
			formTDevFailure(w, 422, "SYNTHETIC_PROFILE_UNSUPPORTED", "The selected synthetic batch/profile is unavailable.")
			return
		}
		resolver, draft, proposal, e := formTDevResolver(b, in)
		if e != nil || proposal.Token != req.ProposalToken || b.Revision != req.ExpectedBatchRevision || b.ValidationVersion != req.ExpectedValidationRevision {
			formTDevCurrentFailure(w, r)
			return
		}
		for _, record := range store.FormTSourceReviews {
			if record.Content.ClientID == client && record.Content.BatchID == b.ID && record.Content.ProposalToken == proposal.Token {
				if _, e := formTDevRestore(client, record); e != nil {
					formTDevCurrentFailure(w, r)
					return
				}
				if r.Context().Err() != nil {
					formTDevCurrentFailure(w, r)
					return
				}
				reply(w, 200, formTDevReviewView(record))
				return
			}
		}
		if len(store.FormTSourceReviews) >= 128 {
			formTDevFailure(w, 409, "LOCAL_REVIEW_CAPACITY", "This bounded demonstration has reached its local review capacity.")
			return
		}
		pins, e := resolver.ReviewMappings(r.Context(), resolver.Pins(), draft)
		if e != nil {
			formTDevCurrentFailure(w, r)
			return
		}
		content := FormTLocalSourceReviewContent{ID: id(), ClientID: client, BatchID: b.ID, IntakeID: in.ID, ProfileID: formTDevProfileID, ProposalToken: proposal.Token, Pins: pins, Receipts: resolver.active.receipts, Crosswalk: resolver.active.crosswalk, Dictionaries: resolver.active.dictionaries, CreatedAt: now(), ReadinessSeed: hash([]byte(id() + id()))}
		record := FormTLocalSourceReview{Content: content, Digest: digest(content)}
		// Cancellation observed before the persistence boundary creates no record.
		// Once save succeeds, an interrupted response is safely retried by proposal.
		if r.Context().Err() != nil {
			formTDevCurrentFailure(w, r)
			return
		}
		if store.FormTSourceReviews == nil {
			store.FormTSourceReviews = map[string]FormTLocalSourceReview{}
		}
		store.FormTSourceReviews[content.ID] = record
		if e := save(); e != nil {
			formTDevFailure(w, 500, "REVIEW_NOT_SAVED", "The synthetic review could not be saved. No readiness is available from this attempt.")
			return
		}
		if r.Context().Err() != nil {
			formTDevCurrentFailure(w, r)
			return
		}
		reply(w, 201, formTDevReviewView(record))
		return
	}
	if (tail == "/readiness" || tail == "/witness") && r.Method == "POST" {
		var req struct {
			ReviewID       string `json:"review_id"`
			ExpectedDigest string `json:"expected_review_digest"`
		}
		if !formTDevJSON(w, r, []string{"review_id", "expected_review_digest"}, &req) {
			return
		}
		record, ok := store.FormTSourceReviews[req.ReviewID]
		if !ok || record.Content.ClientID != client {
			formTDevFailure(w, 404, "REVIEW_NOT_FOUND", "Synthetic review not found in this development namespace.")
			return
		}
		if record.Digest != req.ExpectedDigest {
			formTDevCurrentFailure(w, r)
			return
		}
		resolver, e := formTDevRestore(client, record)
		if e != nil {
			formTDevCurrentFailure(w, r)
			return
		}
		if tail == "/readiness" {
			e = resolver.WithReadiness(r.Context(), record.Content.Pins, func(p FormTPublicReadiness) error {
				if e := r.Context().Err(); e != nil {
					return e
				}
				reply(w, 200, map[string]any{"review_id": record.Content.ID, "review_digest": record.Digest, "readiness": p})
				return nil
			})
		} else {
			e = resolver.WithReviewedFacts(r.Context(), record.Content.Pins, func(p FormTFactProjection) error {
				var sample any
				reason := "NO_CONFIRMED_SOURCE_WITNESS"
				for _, fact := range p.Facts {
					if fact.SemanticID != "pilot.basic_wages" {
						continue
					}
					for _, witness := range fact.Witnesses {
						if witness.Role != "value" {
							continue
						}
						label := ""
						if len(witness.RawHeaders) > 0 {
							label = witness.RawHeaders[len(witness.RawHeaders)-1].Value
						}
						sample = map[string]any{"semantic_id": fact.SemanticID, "exact_value": fact.Value.Text, "unit": fact.Value.Unit, "currency": fact.Value.Currency, "source_row": witness.SourceRow, "physical_column": witness.PhysicalColumn, "source_label": label, "raw_value": witness.Raw.RawValue, "raw_kind": witness.Raw.CellType, "formula_status": witness.FormulaStatus, "mapping_receipt_id": witness.MappingReceipt.ID}
						reason = "VERIFIED_SYNTHETIC_LITERAL"
						break
					}
					break
				}
				if e := r.Context().Err(); e != nil {
					return e
				}
				reply(w, 200, map[string]any{"review_id": record.Content.ID, "review_digest": record.Digest, "witness_sample": sample, "reason": reason})
				return nil
			})
		}
		if e != nil {
			formTDevCurrentFailure(w, r)
		}
		return
	}
	formTDevFailure(w, 404, "NOT_FOUND", "Unsupported synthetic source-readiness operation.")
}
