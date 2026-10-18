package collectionplan

import (
	"errors"
	"fmt"
	"reflect"
	"sort"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

// ErrCatalogUnavailable prevents empty catalogs from producing a false 0/0
// readiness claim. An adapter must return unavailable/unknown, not an empty pass.
var ErrCatalogUnavailable = errors.New("collection-plan catalog unavailable")

type caseKey struct {
	Register Pin
	Target   Target
}
type populationKey struct {
	Target  Target
	GrainID string
}
type conditionKey struct {
	Case                            caseKey
	ConditionID, GrainID, RecordKey string
}
type index struct {
	fields              map[string]FieldDefinition
	grains              map[string]GrainDefinition
	registers           map[Pin]Register
	packs               map[Pin]Pack
	targets             map[Target]bool
	assessments         map[caseKey]Assessment
	populations         map[populationKey]Population
	states              map[FieldKey]FieldState
	conditions          map[conditionKey]ConditionDecision
	selected, purchased map[Pin]bool
}

func validID(s string) bool {
	if strings.TrimSpace(s) == "" || !utf8.ValidString(s) {
		return false
	}
	for _, r := range s {
		if unicode.IsControl(r) {
			return false
		}
	}
	return true
}
func validPin(p Pin) bool { return validID(p.ID) && validID(p.Version) }
func validTarget(t Target) bool {
	if !validID(t.Scope.TenantID) || !validID(t.Scope.ClientID) || !validID(t.Scope.EntityID) || !validID(t.Scope.EstablishmentID) {
		return false
	}
	a, e := time.Parse("2006-01-02", t.Period.Start)
	b, f := time.Parse("2006-01-02", t.Period.End)
	return e == nil && f == nil && a.Before(b)
}
func stringSet(v []string) ([]string, error) {
	out := append([]string(nil), v...)
	sort.Strings(out)
	for i, s := range out {
		if !validID(s) || (i > 0 && out[i-1] == s) {
			return nil, fmt.Errorf("empty or duplicate identifier %q", s)
		}
	}
	return out, nil
}
func buildIndex(r Request) (*index, error) {
	if len(r.Catalog.Registers) == 0 {
		return nil, ErrCatalogUnavailable
	}
	if r.Schema != SchemaVersion || !validPin(r.Catalog.Pin) || !validID(r.ValidationVersion) || !validID(r.SnapshotID) {
		return nil, fmt.Errorf("schema, catalog pin, snapshot ID and validation version are required")
	}
	if len(r.Targets) == 0 {
		return nil, fmt.Errorf("at least one target is required")
	}
	if r.Universe.Complete && !validID(r.Universe.EvidenceRef) {
		return nil, fmt.Errorf("complete universe requires evidence")
	}
	x := &index{fields: map[string]FieldDefinition{}, grains: map[string]GrainDefinition{}, registers: map[Pin]Register{}, packs: map[Pin]Pack{}, targets: map[Target]bool{}, assessments: map[caseKey]Assessment{}, populations: map[populationKey]Population{}, states: map[FieldKey]FieldState{}, conditions: map[conditionKey]ConditionDecision{}, selected: map[Pin]bool{}, purchased: map[Pin]bool{}}
	for _, f := range r.Catalog.Fields {
		if !validID(f.ID) || !validID(f.SemanticVersion) || !validID(f.Meaning) || !validID(f.ValueType) || !validID(f.Unit) {
			return nil, fmt.Errorf("field %q lacks semantic definition/version/type/unit", f.ID)
		}
		if prior, exists := x.fields[f.ID]; exists && prior != f {
			return nil, fmt.Errorf("semantic conflict for field %q: use a distinct stable ID or a consistent version", f.ID)
		}
		x.fields[f.ID] = f
	}
	for _, g := range r.Catalog.Grains {
		if !validID(g.ID) || len(g.JoinFieldIDs) == 0 {
			return nil, fmt.Errorf("grain %q requires explicit join fields", g.ID)
		}
		keys, err := stringSet(g.JoinFieldIDs)
		if err != nil {
			return nil, err
		}
		g.JoinFieldIDs = keys
		for _, f := range keys {
			if _, ok := x.fields[f]; !ok {
				return nil, fmt.Errorf("grain %q references unknown field %q", g.ID, f)
			}
		}
		if prior, exists := x.grains[g.ID]; exists && !reflect.DeepEqual(prior, g) {
			return nil, fmt.Errorf("conflicting grain definition %q", g.ID)
		}
		x.grains[g.ID] = g
	}
	for _, reg := range r.Catalog.Registers {
		if !validPin(reg.Pin) || !validID(reg.LawID) || !validID(reg.Jurisdiction) {
			return nil, fmt.Errorf("register requires pin, law and jurisdiction")
		}
		if _, ok := x.registers[reg.Pin]; ok {
			return nil, fmt.Errorf("duplicate register pin %v", reg.Pin)
		}
		clauseIDs := map[string]bool{}
		for _, c := range reg.Clauses {
			if !validID(c.ID) || clauseIDs[c.ID] {
				return nil, fmt.Errorf("empty or duplicate clause ID in %v", reg.Pin)
			}
			clauseIDs[c.ID] = true
			if c.ConditionID != "" && !validID(c.ConditionID) {
				return nil, fmt.Errorf("invalid condition ID")
			}
			if c.Mode != AllOf && c.Mode != AnyOf {
				return nil, fmt.Errorf("unsupported clause mode %q", c.Mode)
			}
			if _, ok := x.grains[c.GrainID]; !ok {
				return nil, fmt.Errorf("unknown grain %q", c.GrainID)
			}
			if len(c.FieldIDs) == 0 {
				return nil, fmt.Errorf("clause %q has no fields", c.ID)
			}
			if _, err := stringSet(c.FieldIDs); err != nil {
				return nil, err
			}
			for _, f := range c.FieldIDs {
				if _, ok := x.fields[f]; !ok {
					return nil, fmt.Errorf("clause %q references unknown field %q", c.ID, f)
				}
			}
		}
		x.registers[reg.Pin] = reg
	}
	for _, p := range r.Catalog.Packs {
		if !validPin(p.Pin) {
			return nil, fmt.Errorf("pack requires a versioned pin")
		}
		if _, ok := x.packs[p.Pin]; ok {
			return nil, fmt.Errorf("duplicate pack %v", p.Pin)
		}
		seen := map[Pin]bool{}
		for _, reg := range p.Registers {
			if _, ok := x.registers[reg]; !ok || seen[reg] {
				return nil, fmt.Errorf("pack %v has unknown or duplicate register %v", p.Pin, reg)
			}
			seen[reg] = true
		}
		x.packs[p.Pin] = p
	}
	for _, t := range r.Targets {
		if !validTarget(t) || x.targets[t] {
			return nil, fmt.Errorf("invalid or duplicate scope/period target")
		}
		x.targets[t] = true
	}
	for _, set := range []struct {
		pins []Pin
		out  map[Pin]bool
	}{{r.SelectedPacks, x.selected}, {r.PurchasedPacks, x.purchased}} {
		for _, p := range set.pins {
			pack, ok := x.packs[p]
			if !ok {
				return nil, fmt.Errorf("unknown pack pin %v", p)
			}
			for _, reg := range pack.Registers {
				set.out[reg] = true
			}
		}
	}
	validCase := func(reg Pin, target Target) bool { _, ok := x.registers[reg]; return ok && x.targets[target] }
	for _, a := range r.Assessments {
		if !validCase(a.Register, a.Target) {
			return nil, fmt.Errorf("assessment references an unknown register/target")
		}
		if (a.Applicability == Applicable || a.Applicability == NotApplicable || a.Qualification == Qualified || a.Qualification == NotQualified || a.Generator == Supported) && !validID(a.DecisionVersion) {
			return nil, fmt.Errorf("known assessment decisions require a version")
		}
		key := caseKey{a.Register, a.Target}
		if _, ok := x.assessments[key]; ok {
			return nil, fmt.Errorf("duplicate assessment")
		}
		switch a.Applicability {
		case "", ApplicabilityUnknown, ApplicabilityUnsupported:
		case Applicable, NotApplicable:
			if !validID(a.ApplicabilityEvidence) {
				return nil, fmt.Errorf("known applicability requires evidence")
			}
		default:
			return nil, fmt.Errorf("invalid applicability")
		}
		switch a.Qualification {
		case "", QualificationUnknown:
		case Qualified, NotQualified:
			if !validID(a.QualificationEvidence) {
				return nil, fmt.Errorf("known qualification requires evidence")
			}
		default:
			return nil, fmt.Errorf("invalid qualification")
		}
		switch a.Generator {
		case "", SupportUnknown, Unsupported:
		case Supported:
			if !validID(a.GeneratorEvidence) {
				return nil, fmt.Errorf("supported generator requires evidence")
			}
		default:
			return nil, fmt.Errorf("invalid generator support")
		}
		x.assessments[key] = a
	}
	for _, p := range r.Populations {
		if !x.targets[p.Target] {
			return nil, fmt.Errorf("population is outside requested targets")
		}
		if _, ok := x.grains[p.GrainID]; !ok {
			return nil, fmt.Errorf("population has unknown grain")
		}
		key := populationKey{p.Target, p.GrainID}
		if _, ok := x.populations[key]; ok {
			return nil, fmt.Errorf("duplicate population")
		}
		if (p.Complete || len(p.RecordKeys) > 0) && !validID(p.EvidenceRef) {
			return nil, fmt.Errorf("complete population requires evidence")
		}
		keys, err := stringSet(p.RecordKeys)
		if err != nil {
			return nil, err
		}
		p.RecordKeys = keys
		x.populations[key] = p
	}
	for _, s := range r.Fields {
		if !x.targets[s.Key.Target] || !validID(s.Key.RecordKey) {
			return nil, fmt.Errorf("field state has invalid record or scope")
		}
		if _, ok := x.grains[s.Key.GrainID]; !ok {
			return nil, fmt.Errorf("field state has unknown grain")
		}
		if _, ok := x.fields[s.Key.FieldID]; !ok {
			return nil, fmt.Errorf("field state has unknown field")
		}
		switch s.State {
		case Confirmed, Missing, Invalid, Unmapped, Unverified, Cached:
		default:
			return nil, fmt.Errorf("invalid field state %q", s.State)
		}
		if _, ok := x.states[s.Key]; ok {
			return nil, fmt.Errorf("duplicate field state; resolve source authority before planning")
		}
		x.states[s.Key] = s
	}
	for _, c := range r.Conditions {
		if !validCase(c.Register, c.Target) || !validID(c.RecordKey) {
			return nil, fmt.Errorf("condition references unknown register/target or empty record")
		}
		found := false
		for _, clause := range x.registers[c.Register].Clauses {
			if clause.ConditionID == c.ConditionID && c.ConditionID != "" && clause.GrainID == c.GrainID {
				found = true
			}
		}
		if !found {
			return nil, fmt.Errorf("condition is not declared by the register at that grain")
		}
		switch c.State {
		case True, False, Unknown:
		default:
			return nil, fmt.Errorf("invalid condition state")
		}
		key := conditionKey{caseKey{c.Register, c.Target}, c.ConditionID, c.GrainID, c.RecordKey}
		if _, ok := x.conditions[key]; ok {
			return nil, fmt.Errorf("duplicate condition decision")
		}
		x.conditions[key] = c
	}
	return x, nil
}
