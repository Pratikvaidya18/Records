package main

import (
	"encoding/json"
	"interim-registers/decimal"
	"sort"
	"strings"
	"time"
)

type FormTFactKey struct {
	TenantID        string `json:"tenant_id"`
	EntityID        string `json:"entity_id"`
	SiteID          string `json:"site_id"`
	EstablishmentID string `json:"establishment_id"`
	EmployeeID      string `json:"employee_id"`
	Period          string `json:"period"`
	Date            string `json:"date,omitempty"`
}
type FormTTypedValue struct {
	Type       string           `json:"type"`
	Text       string           `json:"exact_value"`
	Unit       string           `json:"unit"`
	Currency   string           `json:"currency,omitempty"`
	Scale      int              `json:"scale,omitempty"`
	Dictionary *FormTReceiptPin `json:"dictionary,omitempty"`
}
type FormTCellWitness struct {
	Role                    string          `json:"role"`
	SourceID                string          `json:"source_id"`
	OriginalSourceSHA256    string          `json:"original_source_sha256"`
	ParserAdmission         FormTReceiptPin `json:"parser_admission_receipt"`
	TableID                 string          `json:"table_id"`
	SheetID                 string          `json:"sheet_id"`
	SheetContentSHA256      string          `json:"sheet_content_sha256"`
	SelectionFingerprint    string          `json:"selection_fingerprint"`
	SourceRow               int             `json:"source_row"`
	SourceColumnID          string          `json:"source_column_id"`
	PhysicalColumn          int             `json:"physical_column"`
	RawHeaders              []RawHeaderCell `json:"raw_header_cells"`
	Headerless              bool            `json:"explicit_headerless"`
	RawCellAddress          string          `json:"raw_cell_address"`
	Raw                     SourceCell      `json:"raw_representation"`
	RawRepresentationSHA256 string          `json:"raw_representation_sha256"`
	TypedValueSHA256        string          `json:"typed_value_sha256"`
	FormulaStatus           string          `json:"formula_status"`
	FormatEvidence          *CellFormat     `json:"format_evidence,omitempty"`
	Date1904                *bool           `json:"date1904,omitempty"`
	MappingReceipt          FormTReceiptPin `json:"mapping_receipt"`
	CrosswalkReceipt        FormTReceiptPin `json:"crosswalk_receipt"`
}
type FormTComponentEdge struct {
	FactID              string          `json:"component_fact_id"`
	Role                string          `json:"role"`
	TransformReceipt    FormTReceiptPin `json:"transform_receipt"`
	RegisteredTransform FormTReceiptPin `json:"registered_transform"`
}
type FormTReviewedFact struct {
	ID                   string               `json:"fact_id"`
	SemanticID           string               `json:"semantic_id"`
	SemanticVersion      string               `json:"semantic_version"`
	Grain                string               `json:"grain"`
	Key                  FormTFactKey         `json:"key"`
	State                string               `json:"state"`
	Value                FormTTypedValue      `json:"value"`
	Witnesses            []FormTCellWitness   `json:"witnesses"`
	Components           []FormTComponentEdge `json:"components"`
	SemanticBasisReceipt FormTReceiptPin      `json:"semantic_basis_receipt"`
}
type FormTPrivateIssue struct {
	SemanticID string `json:"semantic_id,omitempty"`
	Reason     string `json:"reason"`
	TableID    string `json:"table_id,omitempty"`
	Row        int    `json:"source_row,omitempty"`
}
type FormTRequirementCount struct {
	SemanticID            string `json:"semantic_id"`
	Grain                 string `json:"grain"`
	Status                string `json:"status"`
	Reason                string `json:"reason"`
	OutputSlots           int    `json:"output_slots"`
	Required              int    `json:"required_instances"`
	Present               int    `json:"present"`
	Missing               int    `json:"missing"`
	Invalid               int    `json:"invalid_issue_count"`
	Unsupported           int    `json:"unsupported"`
	NotInMonth            int    `json:"not_in_month"`
	UnsupportedDefinition bool   `json:"unsupported_definition"`
}
type FormTPublicReadiness struct {
	Schema                     string                  `json:"schema"`
	SelectedDefinitionPin      string                  `json:"selected_definition_pin"`
	OpaqueReadinessToken       string                  `json:"opaque_readiness_token"`
	DataState                  string                  `json:"data_state"`
	PopulationState            string                  `json:"population_state"`
	AdmissionState             string                  `json:"admission_state"`
	CompilerState              string                  `json:"compiler_state"`
	LegalQualified             bool                    `json:"legal_qualified"`
	StatutoryReleaseAllowed    bool                    `json:"statutory_release_allowed"`
	PreparationAllowed         bool                    `json:"preparation_allowed"`
	PopulationDenominatorKnown bool                    `json:"population_denominator_known"`
	ResolvedPopulationCount    int                     `json:"resolved_population_count"`
	CountBasis                 string                  `json:"count_basis"`
	Requirements               []FormTRequirementCount `json:"requirements"`
	ReasonCounts               map[string]int          `json:"reason_counts"`
}
type FormTFactProjection struct {
	Schema       string                  `json:"schema"`
	Period       string                  `json:"period"`
	Pins         FormTSourcePins         `json:"snapshot_pins"`
	SelectedRows int                     `json:"selected_rows"`
	ResolvedRows int                     `json:"resolved_rows"`
	Population   []FormTPopulationMember `json:"population"`
	Facts        []FormTReviewedFact     `json:"facts"`
	Issues       []FormTPrivateIssue     `json:"issues"`
	Readiness    FormTPublicReadiness    `json:"readiness"`
}

func (p FormTFactProjection) PublicReadiness() FormTPublicReadiness { return formTClone(p.Readiness) }
func formTMonth(period string) (string, string, int) {
	t, _ := time.Parse("2006-01", period)
	end := t.AddDate(0, 1, 0)
	return t.Format("2006-01-02"), end.Format("2006-01-02"), end.AddDate(0, 0, -1).Day()
}
func formTCovers(start, end, period string) bool {
	a, e1 := time.Parse("2006-01-02", start)
	b, e2 := time.Parse("2006-01-02", end)
	first, next, _ := formTMonth(period)
	return e1 == nil && e2 == nil && a.Before(b) && start <= first && end >= next
}
func formTIntervalIntersects(start, end, period string) (bool, bool) {
	a, e1 := time.Parse("2006-01-02", start)
	b, e2 := time.Parse("2006-01-02", end)
	if e1 != nil || e2 != nil || !a.Before(b) {
		return false, false
	}
	first, next, _ := formTMonth(period)
	return start < next && end > first, true
}
func formTMemberKey(m FormTPopulationMember) string { return digest(m) }
func formTFactIdentity(semantic, version, grain string, key FormTFactKey) string {
	return digest(struct {
		Semantic, Version, Grain string
		Key                      FormTFactKey
	}{semantic, version, grain, key})
}
func formTSupported(def FormTSemanticDefinition) bool {
	switch def.Support {
	case "LITERAL", "MONTHLY_MONEY_LITERAL", "MONTHLY_QUANTITY_LITERAL", "DAILY_CODE":
		return true
	}
	return false
}

func formTExtract(s VerifiedSourceSnapshot, set ResolvedFormTReviewSet, t Table, row Row, column, role string, receipt FormTReceiptPin) (string, FormTCellWitness, string) {
	var col *SourceColumn
	for i := range t.SourceColumns {
		if t.SourceColumns[i].Key == column {
			if col != nil {
				return "", FormTCellWitness{}, "SOURCE_COLUMN_AMBIGUOUS"
			}
			c := t.SourceColumns[i]
			col = &c
		}
	}
	if col == nil || t.SourceSelection == nil {
		return "", FormTCellWitness{}, "SOURCE_COLUMN_UNVERIFIED"
	}
	address := formTSourceAddress(row.RowNumber, col.Column)
	raw, present := t.RawCells[address]
	value, ok := row.Values[column]
	if !present {
		return "", FormTCellWitness{}, "SOURCE_CELL_ABSENT"
	}
	if !ok || value != raw.LexicalValue {
		return "", FormTCellWitness{}, "SOURCE_ROW_RAW_MISMATCH"
	}
	w := FormTCellWitness{Role: role, SourceID: t.SourceID, OriginalSourceSHA256: t.FileHash, ParserAdmission: s.parserPins[t.ID], TableID: t.ID, SheetID: t.SourceSelection.SheetID, SheetContentSHA256: t.SourceSheetHash, SelectionFingerprint: s.pins.SelectionDigest, SourceRow: row.RowNumber, SourceColumnID: column, PhysicalColumn: col.Column, RawHeaders: append([]RawHeaderCell{}, col.RawHeaders...), Headerless: t.SourceSelection.HeaderMode == "none", RawCellAddress: address, Raw: raw, RawRepresentationSHA256: digest(raw), TypedValueSHA256: digest(value), FormulaStatus: "NOT_A_FORMULA", MappingReceipt: receipt, CrosswalkReceipt: set.crosswalk.Pin}
	if t.SourceKind == "xlsx" {
		if t.Formats == nil {
			return "", w, "FORMAT_EVIDENCE_MISSING"
		}
		ev, ok := t.Formats.Cells[address]
		if !ok {
			return "", w, "FORMAT_EVIDENCE_MISSING"
		}
		w.FormatEvidence = &ev
		epoch := t.Formats.Date1904
		w.Date1904 = &epoch
		if ev.GhostDate1900 || ev.InheritanceReview || ev.CellType == "e" {
			return "", w, "FORMAT_TRANSFORM_UNSUPPORTED"
		}
	}
	if !raw.HasValue || strings.TrimSpace(value) == "" {
		return "", w, "SOURCE_VALUE_MISSING"
	}
	return value, w, ""
}
func formTValue(def FormTSemanticDefinition, b FormTBinding, value string, w FormTCellWitness, controls map[string]string, dicts []FormTDictionary) (FormTTypedValue, string) {
	out := FormTTypedValue{Type: def.ValueType, Text: value, Unit: def.Unit}
	switch def.ValueType {
	case "literal_text":
		if len(value) > 2048 || strings.ContainsRune(value, 0) {
			return out, "TEXT_VALUE_UNSUPPORTED"
		}
	case "decimal_money", "decimal_quantity":
		if w.Raw.CellType == "b" || w.Raw.CellType == "d" || (w.FormatEvidence != nil && w.FormatEvidence.Class != "plain_numeric") {
			return out, "UNIT_TRANSFORM_UNSUPPORTED"
		}
		scale, max := 3, int64(999999999999999)
		if def.ValueType == "decimal_money" {
			if controls["currency"] != "INR" || controls["scale"] != "2" {
				return out, "CURRENCY_SCALE_UNSUPPORTED"
			}
			scale, max = 2, decimal.MaxMoney
			out.Currency = "INR"
		} else if controls["unit"] != def.Unit {
			return out, "QUANTITY_UNIT_MISMATCH"
		}
		n, e := decimal.Parse(value, scale, max)
		if e != nil {
			return out, "EXACT_NUMERIC_POLICY_UNSUPPORTED"
		}
		out.Text = decimal.Format(n, scale)
		out.Scale = scale
	case "attendance_code":
		found := false
		for _, d := range dicts {
			if d.Pin == b.Dictionary {
				v, ok := d.Codes[value]
				if !ok {
					return out, "ATTENDANCE_CODE_UNMAPPED"
				}
				out.Text = v
				pin := d.Pin
				out.Dictionary = &pin
				found = true
			}
		}
		if !found {
			return out, "DICTIONARY_UNVERIFIED"
		}
	default:
		return out, "VALUE_TYPE_UNSUPPORTED"
	}
	return out, ""
}
func formTResolveIdentity(set ResolvedFormTReviewSet, t Table, row Row, sourceEmployee, period string) (FormTFactKey, string) {
	key := FormTFactKey{TenantID: set.scope.TenantID, Period: period}
	matches := 0
	for _, r := range set.crosswalk.Content.Rows {
		if r.TableID == t.ID && r.Row == row.RowNumber {
			matches++
			key.EntityID = r.EntityID
			key.SiteID = r.SiteID
		}
	}
	if matches != 1 || key.EntityID == "" || key.SiteID == "" {
		return key, "ROW_SCOPE_UNRESOLVED"
	}
	allowed := false
	for _, site := range set.scope.Sites {
		allowed = allowed || site == key.SiteID
	}
	if !allowed {
		return key, "ROW_SCOPE_OUTSIDE_SELECTION"
	}
	matches = 0
	for _, e := range set.crosswalk.Content.Establishments {
		if e.EntityID == key.EntityID && e.SiteID == key.SiteID {
			overlaps, valid := formTIntervalIntersects(e.EffectiveFrom, e.EffectiveToExclusive, period)
			if !valid || overlaps && !formTCovers(e.EffectiveFrom, e.EffectiveToExclusive, period) {
				return key, "ESTABLISHMENT_EFFECTIVE_SCOPE_UNSUPPORTED"
			}
			if !overlaps {
				continue
			}
			matches++
			key.EstablishmentID = e.EstablishmentID
		}
	}
	if matches != 1 || key.EstablishmentID == "" {
		return key, "ESTABLISHMENT_CROSSWALK_UNRESOLVED"
	}
	matches = 0
	for _, e := range set.crosswalk.Content.Employees {
		if e.SourceID == t.SourceID && e.SourceEmployeeKey == sourceEmployee && e.EntityID == key.EntityID && e.SiteID == key.SiteID && e.EstablishmentID == key.EstablishmentID {
			overlaps, valid := formTIntervalIntersects(e.EffectiveFrom, e.EffectiveToExclusive, period)
			if !valid || overlaps && !formTCovers(e.EffectiveFrom, e.EffectiveToExclusive, period) {
				return key, "EMPLOYEE_EFFECTIVE_SCOPE_UNSUPPORTED"
			}
			if !overlaps {
				continue
			}
			matches++
			key.EmployeeID = e.EmployeeID
		}
	}
	if matches != 1 || key.EmployeeID == "" {
		return key, "EMPLOYEE_CROSSWALK_UNRESOLVED"
	}
	return key, ""
}

// Pure internal builder: no global Store, Canonical values, renderer, I/O, mutation
// or fixture fallback. Values/witnesses stay internal; PublicReadiness is allowlisted.
func BuildReviewedFormTFacts(source VerifiedSourceSnapshot, review ResolvedFormTReviewSet) (FormTFactProjection, error) {
	sourcePins := review.pins
	sourcePins.MappingSetToken = ""
	sourcePins.CrosswalkDigest = ""
	if sourcePins != source.pins || digest(source.batch) != source.pins.SourceDigest || digest(source.parserPins) != source.pins.AdmissionDigest || digest(source.selectionReceipt) != source.pins.SelectionDigest || review.pins.CrosswalkDigest != digest(struct {
		Crosswalk    FormTCrosswalkReceipt
		Dictionaries []FormTDictionary
	}{review.crosswalk, review.dictionaries}) {
		return FormTFactProjection{}, errFormTReview
	}
	if !source.valid || !review.valid || source.pins.SourceDigest != review.pins.SourceDigest || source.pins.DefinitionDigest != digest(formTSemanticDefinitions()) || review.pins.MappingSetToken != digest(review.receipts) || review.crosswalk.Pin.Digest != digest(review.crosswalk.Content) {
		return FormTFactProjection{}, errFormTReview
	}
	for _, r := range review.receipts {
		if !formTPinOK(r.Pin) || r.Pin.Digest != digest(r.Content) || r.Content.SourcePins != source.pins || r.Content.ScopePin != review.scope.ScopePin || r.Content.ReviewedPayloadDigest == "" || r.Content.CrosswalkReceipt != review.crosswalk.Pin || r.Content.DictionarySetDigest != digest(review.dictionaries) {
			return FormTFactProjection{}, errFormTReview
		}
	}
	p := FormTFactProjection{Schema: FormTReviewedFactsSchema, Period: source.batch.Period, Pins: review.pins, Population: []FormTPopulationMember{}, Facts: []FormTReviewedFact{}, Issues: []FormTPrivateIssue{}}
	p.Readiness = FormTPublicReadiness{Schema: FormTReviewedFactsSchema, SelectedDefinitionPin: source.pins.DefinitionDigest, DataState: "BLOCKED", PopulationState: "UNKNOWN", AdmissionState: "VERIFIED_SYNTHETIC", CompilerState: "FIXTURE_ONLY_UNSUPPORTED_FOR_SOURCE", Requirements: []FormTRequirementCount{}, ReasonCounts: map[string]int{}}
	p.Readiness.ReasonCounts["SCOPE_FACT_DEFINITIONS_UNSUPPORTED"] = 1
	p.Readiness.ReasonCounts["SOURCE_COMPILER_UNAVAILABLE"] = 1
	addIssue := func(semantic, reason, table string, row int) {
		p.Issues = append(p.Issues, FormTPrivateIssue{semantic, reason, table, row})
		p.Readiness.ReasonCounts[reason]++
	}
	defs := map[string]FormTSemanticDefinition{}
	for _, d := range formTSemanticDefinitions() {
		defs[d.ID] = d
	}
	facts := map[string]FormTReviewedFact{}
	conflicts := map[string]bool{}
	population := map[string]FormTPopulationMember{}
	tableMembers := map[string]map[string]FormTPopulationMember{}
	resolvedPhysical := map[string]bool{}
	mapped := map[string]bool{}
	derivedReviewed := map[string]bool{}
	addFact := func(f FormTReviewedFact) {
		if _, exists := facts[f.ID]; exists || conflicts[f.ID] {
			conflicts[f.ID] = true
			delete(facts, f.ID)
			addIssue(f.SemanticID, "DUPLICATE_FULL_GRAIN_KEY", "", 0)
			return
		}
		facts[f.ID] = f
	}
	selectedRows := map[string]bool{}
	for _, t := range source.batch.Tables {
		for _, row := range t.Rows {
			selectedRows[t.ID+":"+formTSourceAddress(row.RowNumber, 0)] = true
			p.SelectedRows++
		}
	}
	crosswalkRows := map[string]bool{}
	for _, r := range review.crosswalk.Content.Rows {
		key := r.TableID + ":" + formTSourceAddress(r.Row, 0)
		if crosswalkRows[key] || !selectedRows[key] {
			addIssue("", "CROSSWALK_ROW_SET_MISMATCH", "", 0)
		}
		crosswalkRows[key] = true
	}
	if len(crosswalkRows) != len(selectedRows) {
		addIssue("", "CROSSWALK_ROW_SET_MISMATCH", "", 0)
	}
	for _, table := range source.batch.Tables {
		var receipt *FormTMappingReviewReceipt
		for i := range review.receipts {
			if review.receipts[i].Content.Table.TableID == table.ID {
				r := review.receipts[i]
				receipt = &r
			}
		}
		if receipt == nil {
			return FormTFactProjection{}, errFormTReview
		}
		tr := receipt.Content.Table
		if len(tr.Bindings) == 0 && len(table.Rows) > 0 {
			addIssue("", "TABLE_SEMANTIC_MAPPING_MISSING", table.ID, 0)
		}
		for _, binding := range tr.Bindings {
			def := defs[binding.SemanticID]
			mapped[def.ID] = true
			if !formTSupported(def) {
				addIssue(def.ID, def.Support, table.ID, 0)
				continue
			}
			for _, row := range table.Rows {
				controls := map[string]string{}
				witnesses := []FormTCellWitness{}
				bad := false
				selectors := []struct{ role, column string }{{"employee_key", binding.EmployeeColumnID}, {"period", binding.PeriodColumnID}, {"date", binding.DateColumnID}, {"currency", binding.CurrencyColumnID}, {"scale", binding.ScaleColumnID}, {"unit", binding.UnitColumnID}}
				for _, sel := range selectors {
					if sel.column == "" {
						continue
					}
					v, w, reason := formTExtract(source, review, table, row, sel.column, sel.role, receipt.Pin)
					if reason != "" {
						addIssue(def.ID, reason, table.ID, row.RowNumber)
						bad = true
						break
					}
					controls[sel.role] = v
					witnesses = append(witnesses, w)
				}
				if bad {
					continue
				}
				period := controls["period"]
				if binding.UseReviewedBatchPeriod {
					period = source.batch.Period
				}
				if period != source.batch.Period {
					addIssue(def.ID, "SOURCE_PERIOD_MISMATCH", table.ID, row.RowNumber)
					continue
				}
				key, reason := formTResolveIdentity(review, table, row, controls["employee_key"], period)
				if reason != "" {
					addIssue(def.ID, reason, table.ID, row.RowNumber)
					continue
				}
				if def.Grain == "employee_establishment_date" {
					date := controls["date"]
					if binding.DateLiteral != "" {
						date = binding.DateLiteral
					}
					day, e := time.Parse("2006-01-02", date)
					if e != nil || day.Format("2006-01") != period {
						addIssue(def.ID, "SOURCE_DATE_OUTSIDE_PERIOD_OR_INVALID", table.ID, row.RowNumber)
						continue
					}
					key.Date = date
				}
				member := FormTPopulationMember{key.EntityID, key.SiteID, key.EstablishmentID, key.EmployeeID}
				population[formTMemberKey(member)] = member
				if tableMembers[table.ID] == nil {
					tableMembers[table.ID] = map[string]FormTPopulationMember{}
				}
				tableMembers[table.ID][formTMemberKey(member)] = member
				resolvedPhysical[table.ID+":"+formTSourceAddress(row.RowNumber, 0)] = true
				value, w, reason := formTExtract(source, review, table, row, binding.ColumnID, "value", receipt.Pin)
				if reason != "" {
					addIssue(def.ID, reason, table.ID, row.RowNumber)
					continue
				}
				typed, reason := formTValue(def, binding, value, w, controls, review.dictionaries)
				if reason != "" {
					addIssue(def.ID, reason, table.ID, row.RowNumber)
					continue
				}
				w.TypedValueSHA256 = digest(typed)
				witnesses = append(witnesses, w)
				state := "PRESENT"
				if (def.ValueType == "decimal_money" || def.ValueType == "decimal_quantity") && strings.Trim(typed.Text, "0.") == "" {
					state = "PRESENT_ZERO"
				}
				addFact(FormTReviewedFact{ID: formTFactIdentity(def.ID, def.Version, def.Grain, key), SemanticID: def.ID, SemanticVersion: def.Version, Grain: def.Grain, Key: key, State: state, Value: typed, Witnesses: witnesses, Components: []FormTComponentEdge{}, SemanticBasisReceipt: receipt.Pin})
			}
		}
	}
	// The only derived transform is a distinct-role basic + DA sum; no recursive
	// arbitrary expression, aggregate-control reuse or period allocation is accepted.
	for _, receipt := range review.receipts {
		for _, rule := range receipt.Content.Table.Components {
			mapped[rule.SemanticID] = true
			derivedReviewed[rule.SemanticID] = true
			for _, member := range tableMembers[receipt.Content.Table.TableID] {
				key := FormTFactKey{TenantID: review.scope.TenantID, EntityID: member.EntityID, SiteID: member.SiteID, EstablishmentID: member.EstablishmentID, EmployeeID: member.EmployeeID, Period: source.batch.Period}
				basicDef, daDef := defs["pilot.basic_wages"], defs["pilot.dearness_allowance"]
				basic, ok1 := facts[formTFactIdentity(basicDef.ID, basicDef.Version, basicDef.Grain, key)]
				da, ok2 := facts[formTFactIdentity(daDef.ID, daDef.Version, daDef.Grain, key)]
				if !ok1 || !ok2 {
					addIssue(rule.SemanticID, "DISTINCT_BASIC_DA_COMPONENTS_MISSING", receipt.Content.Table.TableID, 0)
					continue
				}
				valueWitness := func(f FormTReviewedFact) (FormTCellWitness, bool) {
					for _, w := range f.Witnesses {
						if w.Role == "value" {
							return w, true
						}
					}
					return FormTCellWitness{}, false
				}
				bw, bok := valueWitness(basic)
				dw, dok := valueWitness(da)
				if !bok || !dok || bw.TableID != receipt.Content.Table.TableID || dw.TableID != receipt.Content.Table.TableID || bw.SourceID == dw.SourceID && bw.SheetID == dw.SheetID && bw.RawCellAddress == dw.RawCellAddress || basic.Value.Currency != da.Value.Currency || basic.Value.Scale != da.Value.Scale || basic.Value.Unit != da.Value.Unit {
					addIssue(rule.SemanticID, "COMPONENT_ROLE_OR_UNIT_MISMATCH", "", 0)
					continue
				}
				a, e1 := decimal.Parse(basic.Value.Text, 2, decimal.MaxMoney)
				b, e2 := decimal.Parse(da.Value.Text, 2, decimal.MaxMoney)
				sum, e3 := decimal.Add(a, b)
				if e1 != nil || e2 != nil || e3 != nil || sum > decimal.MaxMoney {
					addIssue(rule.SemanticID, "COMPONENT_SUM_OUTSIDE_POLICY", "", 0)
					continue
				}
				def := defs[rule.SemanticID]
				value := basic.Value
				value.Text = decimal.Format(sum, 2)
				state := "PRESENT"
				if sum == 0 {
					state = "PRESENT_ZERO"
				}
				addFact(FormTReviewedFact{ID: formTFactIdentity(def.ID, def.Version, def.Grain, key), SemanticID: def.ID, SemanticVersion: def.Version, Grain: def.Grain, Key: key, State: state, Value: value, Witnesses: []FormTCellWitness{}, Components: []FormTComponentEdge{{basic.ID, "basic", receipt.Pin, rule.TransformPin}, {da.ID, "da", receipt.Pin, rule.TransformPin}}, SemanticBasisReceipt: receipt.Pin})
			}
		}
	}
	for _, m := range population {
		p.Population = append(p.Population, m)
	}
	sort.Slice(p.Population, func(i, j int) bool { return formTMemberKey(p.Population[i]) < formTMemberKey(p.Population[j]) })
	p.ResolvedRows = len(resolvedPhysical)
	expectedMembers := map[string]bool{}
	populationOK := review.crosswalk.Content.CompleteForExplicitSelection && len(population) > 0 && p.ResolvedRows == p.SelectedRows
	for _, m := range review.crosswalk.Content.Population {
		k := formTMemberKey(m)
		if expectedMembers[k] || m.EntityID == "" || m.SiteID == "" || m.EstablishmentID == "" || m.EmployeeID == "" {
			populationOK = false
		}
		expectedMembers[k] = true
		if _, ok := population[k]; !ok {
			populationOK = false
		}
	}
	if len(expectedMembers) != len(population) || p.Readiness.ReasonCounts["CROSSWALK_ROW_SET_MISMATCH"] > 0 {
		populationOK = false
	}
	if populationOK {
		p.Readiness.PopulationState = "COMPLETE_FOR_EXPLICIT_SELECTION"
	} else if p.SelectedRows > 0 {
		p.Readiness.PopulationState = "INCOMPLETE"
		addIssue("", "POPULATION_INCOMPLETE", "", 0)
	} else {
		addIssue("", "NO_SELECTED_SOURCE_ROWS", "", 0)
	}
	if len(population) > 1 {
		addIssue("", "CURRENT_TEMPLATE_CAPACITY_ONE", "", 0)
	}
	for _, fact := range facts {
		p.Facts = append(p.Facts, fact)
	}
	sort.Slice(p.Facts, func(i, j int) bool { return p.Facts[i].ID < p.Facts[j].ID })
	present := map[string]int{}
	invalid := map[string]int{}
	for _, f := range p.Facts {
		present[f.SemanticID]++
	}
	for _, issue := range p.Issues {
		if issue.SemanticID != "" && issue.Reason != defs[issue.SemanticID].Support && issue.Reason != "SOURCE_VALUE_MISSING" && issue.Reason != "SOURCE_CELL_ABSENT" && issue.Reason != "DISTINCT_BASIC_DA_COMPONENTS_MISSING" {
			invalid[issue.SemanticID]++
		}
	}
	_, _, days := formTMonth(source.batch.Period)
	members := len(population)
	p.Readiness.PopulationDenominatorKnown = populationOK
	p.Readiness.ResolvedPopulationCount = members
	p.Readiness.CountBasis = "RESOLVED_SELECTED_MEMBERS_LOWER_BOUND"
	if populationOK {
		p.Readiness.CountBasis = "COMPLETE_EXPLICIT_SELECTED_MEMBERS"
	}
	for _, def := range formTSemanticDefinitions() {
		if def.OutputSlots == 0 {
			continue
		}
		n := members
		notInMonth := 0
		if def.Grain == "employee_establishment_date" {
			n = members * days
			notInMonth = members * (31 - days)
		}
		count := FormTRequirementCount{SemanticID: def.ID, Grain: def.Grain, OutputSlots: def.OutputSlots, Required: n, Present: present[def.ID], Missing: max(0, n-present[def.ID]), Invalid: invalid[def.ID], NotInMonth: notInMonth}
		count.Status = "MISSING"
		count.Reason = "SEMANTIC_MAPPING_REQUIRED"
		if mapped[def.ID] {
			count.Reason = "SOURCE_EVIDENCE_MISSING"
		}
		if !formTSupported(def) && !derivedReviewed[def.ID] {
			count.UnsupportedDefinition = true
			count.Unsupported = count.Missing
			count.Missing = 0
			count.Status = "UNSUPPORTED"
			count.Reason = def.Support
		}
		if count.Invalid > 0 {
			count.Status = "INVALID"
			count.Reason = "SOURCE_REQUIREMENT_INVALID"
		} else if n > 0 && count.Present == n {
			count.Status = "CONFIRMED"
			count.Reason = "REVIEWED_SOURCE_FACTS"
		} else if count.Present > 0 {
			count.Status = "PARTIAL"
			count.Reason = "SOURCE_REQUIREMENT_INCOMPLETE"
		}
		if n == 0 && !count.UnsupportedDefinition {
			count.Status = "UNKNOWN"
			count.Reason = "POPULATION_DENOMINATOR_UNKNOWN"
		}
		p.Readiness.Requirements = append(p.Readiness.Requirements, count)
	}
	if len(p.Facts) > 0 {
		p.Readiness.DataState = "PARTIAL"
	}
	invalidTotal := 0
	for _, n := range invalid {
		invalidTotal += n
	}
	if !populationOK || len(conflicts) > 0 || invalidTotal > 0 {
		p.Readiness.DataState = "BLOCKED"
	}
	sort.Slice(p.Issues, func(i, j int) bool {
		a, _ := json.Marshal(p.Issues[i])
		b, _ := json.Marshal(p.Issues[j])
		return string(a) < string(b)
	})
	return p, nil
}
