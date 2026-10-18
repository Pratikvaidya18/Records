package collectionplan

import (
	"encoding/json"
	"sort"
)

// Build is deterministic, does not mutate its request, and never changes saved
// source data or mapping templates. It is not an authorization or legal engine.
func Build(r Request) (Plan, error) {
	x, err := buildIndex(r)
	if err != nil {
		return Plan{}, err
	}
	p := Plan{SnapshotID: r.SnapshotID, Universe: r.Universe, Summary: Summary{UnenumeratedApplicabilityUnknown: !r.Universe.Complete}, Schema: SchemaVersion, Catalog: r.Catalog.Pin, TestOnly: r.Catalog.TestOnly, ValidationVersion: r.ValidationVersion,
		Registers: []RegisterResult{}, TemplateColumns: []TemplateColumn{}, Gaps: []Gap{}, Alternatives: []AlternativeGap{}, Decisions: []DecisionGap{}, PreserveConfirmed: []FieldKey{},
		MetadataKeys: []string{"tenant_id", "client_id", "entity_id", "establishment_id", "period.start", "period.end", "grain_id", "record_key"}, UpdatePolicy: "fill_unresolved_only_preserve_confirmed"}
	b := builder{request: r, index: x, plan: &p, columns: map[columnKey]*TemplateColumn{}, gaps: map[FieldKey]*Gap{}, alternatives: map[string]*AlternativeGap{}}
	for key := range x.states {
		state, _ := b.state(key)
		if state == Confirmed {
			p.PreserveConfirmed = append(p.PreserveConfirmed, key)
		}
	}
	for _, target := range r.Targets {
		for _, reg := range r.Catalog.Registers {
			b.register(reg, target)
		}
	}
	if r.Universe.Complete && p.Summary.UnknownApplicability == 0 {
		n := p.Summary.KnownApplicable
		p.Summary.ApplicableTotal = &n
	}
	for _, c := range b.columns {
		sort.Strings(c.Roles)
		sortJSON(c.RequiredBy)
		p.TemplateColumns = append(p.TemplateColumns, *c)
	}
	for _, g := range b.gaps {
		sortJSON(g.RequiredBy)
		p.Gaps = append(p.Gaps, *g)
	}
	for _, alternative := range b.alternatives {
		sortJSON(alternative.RequiredBy)
		p.Alternatives = append(p.Alternatives, *alternative)
	}
	sortJSON(p.Registers)
	sortJSON(p.TemplateColumns)
	sortJSON(p.Gaps)
	sortJSON(p.Alternatives)
	sortJSON(p.Decisions)
	sortJSON(p.PreserveConfirmed)
	return p, nil
}

type columnKey struct{ FieldID, GrainID string }
type builder struct {
	request      Request
	index        *index
	plan         *Plan
	columns      map[columnKey]*TemplateColumn
	gaps         map[FieldKey]*Gap
	alternatives map[string]*AlternativeGap
}

// JSON over fixed-field structs gives unambiguous ordering, including opaque IDs
// containing separators. It is not used to merge or normalize identities.
func sortJSON[T any](items []T) {
	sort.Slice(items, func(i, j int) bool {
		a, _ := json.Marshal(items[i])
		b, _ := json.Marshal(items[j])
		return string(a) < string(b)
	})
}
func appendUnique[T comparable](xs []T, v T) []T {
	for _, x := range xs {
		if x == v {
			return xs
		}
	}
	return append(xs, v)
}

func (b *builder) state(k FieldKey) (ValueState, string) {
	s, exists := b.index.states[k]
	if !exists {
		return Missing, "no_field_level_evidence"
	}
	if s.State != Confirmed {
		return s.State, string(s.State)
	}
	if !s.ValuePresent {
		return Missing, "blank_value"
	}
	if s.SemanticVersion != b.index.fields[k.FieldID].SemanticVersion {
		return Unverified, "semantic_version_mismatch"
	}
	if s.ValidationVersion != b.request.ValidationVersion {
		return Unverified, "stale_validation"
	}
	if !validID(s.EvidenceRef) {
		return Unverified, "validation_evidence_missing"
	}
	return Confirmed, "confirmed"
}
func (b *builder) condition(reg Pin, target Target, c Clause, record string) Truth {
	if c.ConditionID == "" {
		return True
	}
	d, ok := b.index.conditions[conditionKey{caseKey{reg, target}, c.ConditionID, c.GrainID, record}]
	if !ok || d.ValidationVersion != b.request.ValidationVersion || !validID(d.EvidenceRef) {
		return Unknown
	}
	return d.State
}
func (b *builder) keys(target Target, grain, record string) []KeyContext {
	out := []KeyContext{}
	for _, field := range b.index.grains[grain].JoinFieldIDs {
		s, _ := b.state(FieldKey{target, grain, record, field})
		out = append(out, KeyContext{FieldID: field, State: s, ReuseConfirmed: s == Confirmed})
	}
	return out
}
func (b *builder) column(field, grain, role string, ref RequirementRef) {
	key := columnKey{field, grain}
	c := b.columns[key]
	if c == nil {
		c = &TemplateColumn{FieldID: field, SemanticVersion: b.index.fields[field].SemanticVersion, GrainID: grain, Roles: []string{}, RequiredBy: []RequirementRef{}}
		b.columns[key] = c
	}
	c.Roles = appendUnique(c.Roles, role)
	c.RequiredBy = appendUnique(c.RequiredBy, ref)
}
func (b *builder) gap(key FieldKey, ref RequirementRef) {
	state, reason := b.state(key)
	if state == Confirmed {
		return
	}
	g := b.gaps[key]
	if g == nil {
		g = &Gap{Key: key, State: state, Reason: reason, RequiredBy: []RequirementRef{}, JoinContext: b.keys(key.Target, key.GrainID, key.RecordKey)}
		b.gaps[key] = g
	}
	g.RequiredBy = appendUnique(g.RequiredBy, ref)
}
func (b *builder) decision(ref RequirementRef, code, grain, record, condition string) {
	b.plan.Decisions = append(b.plan.Decisions, DecisionGap{Requirement: ref, Code: code, GrainID: grain, RecordKey: record, ConditionID: condition})
}
func (b *builder) register(reg Register, target Target) {
	a := b.index.assessments[caseKey{reg.Pin, target}]
	if a.Applicability == "" {
		a.Applicability = ApplicabilityUnknown
	}
	if a.Qualification == "" {
		a.Qualification = QualificationUnknown
	}
	if a.Generator == "" {
		a.Generator = SupportUnknown
	}
	out := RegisterResult{DecisionVersion: a.DecisionVersion, ApplicabilityEvidence: a.ApplicabilityEvidence, QualificationEvidence: a.QualificationEvidence, GeneratorEvidence: a.GeneratorEvidence, Register: reg.Pin, Target: target, LawID: reg.LawID, Jurisdiction: reg.Jurisdiction, Applicability: a.Applicability, DataReady: Ready, LegallyQualified: a.Qualification, Generator: a.Generator, Selected: b.index.selected[reg.Pin], Purchased: b.index.purchased[reg.Pin], Issues: []Issue{}}
	knownMissing, unknown := false, false
	collect := out.Selected && a.Applicability == Applicable
	if out.Selected && (a.Applicability == ApplicabilityUnknown || a.Applicability == ApplicabilityUnsupported) {
		b.decision(RequirementRef{reg.Pin, target, ""}, "applicability_unresolved", "", "", "")
	}
	if len(reg.Clauses) == 0 {
		unknown = true
		out.Issues = append(out.Issues, Issue{Code: "requirement_specification_missing"})
		if collect {
			b.decision(RequirementRef{reg.Pin, target, ""}, "requirement_specification_missing", "", "", "")
		}
	}
	for _, c := range reg.Clauses {
		if c.Optional {
			continue
		}
		ref := RequirementRef{reg.Pin, target, c.ID}
		if out.Selected && a.Applicability != NotApplicable {
			role := "required"
			if a.Applicability != Applicable {
				role = "applicability_unknown"
			} else if c.ConditionID != "" {
				role = "conditional"
			} else if c.Mode == AnyOf {
				role = "alternative"
			}
			for _, field := range c.FieldIDs {
				b.column(field, c.GrainID, role, ref)
				if c.Mode == AnyOf {
					b.column(field, c.GrainID, "alternative", ref)
				}
			}
			for _, field := range b.index.grains[c.GrainID].JoinFieldIDs {
				b.column(field, c.GrainID, "join", ref)
			}
		}
		pop, found := b.index.populations[populationKey{target, c.GrainID}]
		if !found || !pop.Complete || pop.ValidationVersion != b.request.ValidationVersion {
			unknown = true
			out.Issues = append(out.Issues, Issue{Code: "population_unverified", GrainID: c.GrainID, ClauseID: c.ID})
			if collect {
				b.decision(ref, "population_unverified", c.GrainID, "", "")
			}
			// A partial population's known records can still produce useful gaps.
		}
		if pop.ValidationVersion != b.request.ValidationVersion {
			continue
		} // Stale row populations cannot create collection requests.
		for _, record := range pop.RecordKeys {
			truth := b.condition(reg.Pin, target, c, record)
			if truth == False {
				continue
			}
			if truth == Unknown {
				unknown = true
				out.Issues = append(out.Issues, Issue{Code: "condition_unresolved", GrainID: c.GrainID, RecordKey: record, ClauseID: c.ID})
				if collect {
					b.decision(ref, "condition_unresolved", c.GrainID, record, c.ConditionID)
				}
				continue
			}
			for _, field := range b.index.grains[c.GrainID].JoinFieldIDs {
				key := FieldKey{target, c.GrainID, record, field}
				state, reason := b.state(key)
				if state != Confirmed {
					knownMissing = true
					out.Issues = append(out.Issues, Issue{Code: "join_" + reason, GrainID: c.GrainID, RecordKey: record, ClauseID: c.ID, FieldID: field})
					if collect {
						b.gap(key, ref)
					}
				}
			}
			if c.Mode == AnyOf {
				options := []AlternativeOption{}
				satisfied := false
				for _, field := range c.FieldIDs {
					key := FieldKey{target, c.GrainID, record, field}
					state, reason := b.state(key)
					if state == Confirmed {
						satisfied = true
					}
					options = append(options, AlternativeOption{Key: key, State: state, Reason: reason})
				}
				if !satisfied {
					knownMissing = true
					out.Issues = append(out.Issues, Issue{Code: "alternative_required", GrainID: c.GrainID, RecordKey: record, ClauseID: c.ID})
					if collect {
						sortJSON(options)
						encoded, _ := json.Marshal(options)
						key := string(encoded)
						alternative := b.alternatives[key]
						if alternative == nil {
							alternative = &AlternativeGap{RequiredBy: []RequirementRef{}, GrainID: c.GrainID, RecordKey: record, Choose: 1, Options: options, JoinContext: b.keys(target, c.GrainID, record)}
							b.alternatives[key] = alternative
						}
						alternative.RequiredBy = appendUnique(alternative.RequiredBy, ref)
					}
				}
			} else {
				for _, field := range c.FieldIDs {
					key := FieldKey{target, c.GrainID, record, field}
					state, reason := b.state(key)
					if state != Confirmed {
						knownMissing = true
						out.Issues = append(out.Issues, Issue{Code: reason, GrainID: c.GrainID, RecordKey: record, ClauseID: c.ID, FieldID: field})
						if collect {
							b.gap(key, ref)
						}
					}
				}
			}
		}
	}
	if unknown {
		out.DataReady = ReadinessUnknown
	} else if knownMissing {
		out.DataReady = Incomplete
	}
	out.Generatable = out.DataReady == Ready && out.Applicability == Applicable && out.LegallyQualified == Qualified && out.Generator == Supported
	switch out.Applicability {
	case Applicable:
		b.plan.Summary.KnownApplicable++
		if out.DataReady == Ready {
			b.plan.Summary.DataReadyApplicable++
		}
		if !out.Selected {
			b.plan.Summary.ApplicableOutsideSelection++
		}
		if !out.Purchased {
			b.plan.Summary.ApplicableNotPurchased++
		}
	case ApplicabilityUnknown, ApplicabilityUnsupported:
		b.plan.Summary.UnknownApplicability++
	}
	sortJSON(out.Issues)
	b.plan.Registers = append(b.plan.Registers, out)
}
