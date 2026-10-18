// Package returns assembles versioned review datasets. It does not file or publish statutory returns.
package returns

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math"
	"sort"
	"sync"
	"time"
)

type Scope struct{ Tenant, Organisation, Site, Registration string }
type Period struct{ ID, Start, End string } // Inclusive ISO dates; supplied explicitly, never inferred from upload time.
type Field struct {
	Name, Kind string
	Required   bool
} // text, integer, boolean
// ReviewedReturnDefinition supplies exact technical semantics; review is NOT legal qualification.
type ReviewedReturnDefinition struct {
	ID, Revision, ReviewReference, PackVersion, TemplateVersion, EffectiveRuleVersion string
	EffectiveFrom, EffectiveThrough                                                   string
	Frequency                                                                         string // monthly, quarterly, annual, event; labels do not infer legal calendar rules
	RequiredPeriods                                                                   []Period
	ExtraInputs                                                                       []Field
	Aggregates                                                                        []Aggregate
	GroupByContractor, AllowVerifiedNil                                               bool
	Qualification                                                                     string // illustrative or unqualified; neither permits statutory publication
}
type Aggregate struct{ Name, Operation, Field string } // only explicit sum_minor_units supported
// Wage facts are one employee/month; nil values mean missing, not zero.
type Fact struct {
	Employee, Month, Contractor, EventDate string
	MinorUnits                             map[string]*int64
}
type Snapshot struct {
	ID, Revision, SourceHash, Kind, Currency string // Kind: direct or register_snapshot (optional)
	Scope                                    Scope
	Period                                   Period
	Facts                                    []Fact
	NilDeclaration, NilEvidence              string
	Validated                                bool
}
type SourceState struct {
	Revision, Hash string
	Tombstoned     bool
}
type Request struct {
	Scope        Scope
	FilingPeriod Period
	Definition   ReviewedReturnDefinition
	Sources      []Snapshot
	Extras       map[string]any
	Currency     string
}
type Group struct {
	Contractor string
	Totals     map[string]int64
}
type Package struct {
	ID, Hash, PreviousHash      string
	Version                     int
	Request                     Request
	Groups                      []Group
	PreparationStatus           string
	StatutoryPublicationAllowed bool
}

func digest(v any) string {
	b, err := json.Marshal(v)
	if err != nil {
		return ""
	}
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:])
}

// SnapshotHash covers all source facts, scope, nil evidence and period, excluding its own hash.
func SnapshotHash(s Snapshot) string { s.SourceHash = ""; return digest(s) }
func clone[T any](v T) T             { b, _ := json.Marshal(v); var out T; _ = json.Unmarshal(b, &out); return out }
func fail(code string) error         { return fmt.Errorf("%s", code) }
func dates(p Period) (time.Time, time.Time, error) {
	a, e := time.Parse("2006-01-02", p.Start)
	if e != nil {
		return a, a, fail("INVALID_PERIOD")
	}
	b, e := time.Parse("2006-01-02", p.End)
	if e != nil || b.Before(a) || p.ID == "" {
		return a, b, fail("INVALID_PERIOD")
	}
	return a, b, nil
}
func validScope(s Scope) bool {
	return s.Tenant != "" && s.Organisation != "" && s.Site != "" && s.Registration != ""
}
func validateExtras(d ReviewedReturnDefinition, extras map[string]any) error {
	known := map[string]bool{}
	for _, f := range d.ExtraInputs {
		if f.Name == "" || known[f.Name] {
			return fail("INVALID_EXTRA_SCHEMA")
		}
		known[f.Name] = true
		if f.Kind != "text" && f.Kind != "integer" && f.Kind != "boolean" {
			return fail("INVALID_EXTRA_SCHEMA")
		}
		v, ok := extras[f.Name]
		if !ok || v == nil {
			if f.Required {
				return fail("MISSING_EXTRA_INPUT")
			}
			continue
		}
		switch f.Kind {
		case "text":
			s, ok := v.(string)
			if !ok || s == "" {
				return fail("INVALID_EXTRA_INPUT")
			}
		case "integer":
			switch n := v.(type) {
			case int:
				if n > 9007199254740991 || n < -9007199254740991 {
					return fail("INVALID_EXTRA_INPUT")
				}
			case int64:
				if n > 9007199254740991 || n < -9007199254740991 {
					return fail("INVALID_EXTRA_INPUT")
				}
			case float64:
				if math.Trunc(n) != n || math.Abs(n) > 9007199254740991 {
					return fail("INVALID_EXTRA_INPUT")
				}
			default:
				return fail("INVALID_EXTRA_INPUT")
			}
		case "boolean":
			if _, ok := v.(bool); !ok {
				return fail("INVALID_EXTRA_INPUT")
			}
		default:
			return fail("INVALID_EXTRA_SCHEMA")
		}
	}
	for name := range extras {
		if !known[name] {
			return fail("UNKNOWN_EXTRA_INPUT")
		}
	}
	return nil
}

// Assemble requires a trusted caller's current source inventory, including tombstones.
// That adapter must perform current authorization; namespace comparison is not authentication.
func Assemble(r Request, current map[string]SourceState) (Package, error) {
	d := r.Definition
	if !validScope(r.Scope) || r.Currency == "" {
		return Package{}, fail("MISSING_SCOPE_OR_CURRENCY")
	}
	if d.ID == "" || d.Revision == "" || d.ReviewReference == "" || d.PackVersion == "" || d.TemplateVersion == "" || d.EffectiveRuleVersion == "" {
		return Package{}, fail("UNREVIEWED_DEFINITION")
	}
	if d.Qualification != "illustrative" && d.Qualification != "unqualified" {
		return Package{}, fail("QUALIFIED_PUBLICATION_NOT_IMPLEMENTED")
	}
	switch d.Frequency {
	case "monthly", "quarterly", "annual", "event":
	default:
		return Package{}, fail("UNSUPPORTED_FREQUENCY")
	}
	start, end, err := dates(r.FilingPeriod)
	if err != nil {
		return Package{}, err
	}
	ef, et, err := dates(Period{ID: "effective", Start: d.EffectiveFrom, End: d.EffectiveThrough})
	if err != nil || start.Before(ef) || end.After(et) {
		return Package{}, fail("EFFECTIVE_RULE_OUTSIDE_PERIOD")
	}
	if err = validateExtras(d, r.Extras); err != nil {
		return Package{}, err
	}
	if len(d.RequiredPeriods) == 0 || len(d.Aggregates) == 0 {
		return Package{}, fail("INCOMPLETE_DEFINITION")
	}
	periods := append([]Period{}, d.RequiredPeriods...)
	sort.Slice(periods, func(i, j int) bool { return periods[i].Start < periods[j].Start })
	required := map[string]Period{}
	next := start
	for _, p := range periods {
		a, b, e := dates(p)
		if e != nil {
			return Package{}, e
		}
		if _, ok := required[p.ID]; ok {
			return Package{}, fail("DUPLICATE_PERIOD")
		}
		if !a.Equal(next) || b.After(end) {
			return Package{}, fail("PERIOD_GAP_OR_OVERLAP")
		}
		required[p.ID] = p
		next = b.AddDate(0, 0, 1)
	}
	if !next.Equal(end.AddDate(0, 0, 1)) {
		return Package{}, fail("PERIOD_GAP_OR_OVERLAP")
	}
	aggNames := map[string]bool{}
	for _, a := range d.Aggregates {
		if a.Name == "" || a.Field == "" || aggNames[a.Name] || a.Operation != "sum_minor_units" {
			return Package{}, fail("UNSUPPORTED_AGGREGATE")
		}
		aggNames[a.Name] = true
	}
	covered := map[string]bool{}
	employees := map[string]bool{}
	sourceIDs := map[string]bool{}
	groups := map[string]map[string]int64{}
	for _, s := range r.Sources {
		if s.Scope != r.Scope {
			return Package{}, fail("MIXED_SCOPE")
		}
		if !s.Validated || s.ID == "" || s.Revision == "" || s.Currency != r.Currency {
			return Package{}, fail("INVALID_SOURCE")
		}
		if s.Kind != "direct" && s.Kind != "register_snapshot" {
			return Package{}, fail("INVALID_SOURCE_KIND")
		}
		if sourceIDs[s.ID] {
			return Package{}, fail("DUPLICATE_SOURCE")
		}
		sourceIDs[s.ID] = true
		st, ok := current[s.ID]
		if !ok || st.Tombstoned {
			return Package{}, fail("SOURCE_UNAVAILABLE_OR_TOMBSTONED")
		}
		if st.Revision != s.Revision || st.Hash != s.SourceHash || s.SourceHash != SnapshotHash(s) {
			return Package{}, fail("STALE_OR_TAMPERED_SOURCE")
		}
		p, ok := required[s.Period.ID]
		if !ok || p != s.Period {
			return Package{}, fail("UNEXPECTED_PERIOD")
		}
		if covered[p.ID] {
			return Package{}, fail("DUPLICATE_PERIOD")
		}
		covered[p.ID] = true
		if len(s.Facts) == 0 {
			if !d.AllowVerifiedNil || s.NilDeclaration == "" || s.NilEvidence == "" {
				return Package{}, fail("MISSING_INPUT_NOT_NIL")
			}
			continue
		}
		if s.NilDeclaration != "" || s.NilEvidence != "" {
			return Package{}, fail("CONTRADICTORY_NIL")
		}
		for _, f := range s.Facts {
			month, e := time.Parse("2006-01", f.Month)
			if e != nil || f.Employee == "" {
				return Package{}, fail("INVALID_EMPLOYEE_MONTH")
			}
			a, b, _ := dates(p)
			if d.Frequency == "event" {
				event, e := time.Parse("2006-01-02", f.EventDate)
				if e != nil || event.Before(a) || event.After(b) || event.Format("2006-01") != f.Month {
					return Package{}, fail("INVALID_EVENT_DATE")
				}
			} else {
				if f.EventDate != "" {
					return Package{}, fail("UNEXPECTED_EVENT_DATE")
				}
				last := month.AddDate(0, 1, -1)
				if month.Before(a) || last.After(b) {
					return Package{}, fail("FACT_OUTSIDE_PERIOD")
				}
			}
			key := f.Employee + "\x00" + f.Month
			if employees[key] {
				return Package{}, fail("DUPLICATE_EMPLOYEE_MONTH")
			}
			employees[key] = true
			group := ""
			if d.GroupByContractor {
				if f.Contractor == "" {
					return Package{}, fail("MISSING_CONTRACTOR")
				}
				group = f.Contractor
			}
			if groups[group] == nil {
				groups[group] = map[string]int64{}
			}
			for _, ag := range d.Aggregates {
				v, ok := f.MinorUnits[ag.Field]
				if !ok || v == nil {
					return Package{}, fail("MISSING_AMOUNT")
				}
				old := groups[group][ag.Name]
				if (*v > 0 && old > math.MaxInt64-*v) || (*v < 0 && old < math.MinInt64-*v) {
					return Package{}, fail("AMOUNT_OVERFLOW")
				}
				groups[group][ag.Name] = old + *v
			}
		}
	}
	if len(covered) != len(required) {
		return Package{}, fail("MISSING_REQUIRED_PERIOD")
	}
	result := Package{Request: clone(r), PreparationStatus: "illustrative_review_dataset", StatutoryPublicationAllowed: false}
	keys := []string{}
	for k := range groups {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		result.Groups = append(result.Groups, Group{k, groups[k]})
	}
	result.Hash = digest(struct {
		Request Request
		Groups  []Group
	}{result.Request, result.Groups})
	return result, nil
}

// Store is in-memory only: no persistence, security boundary, or approval service.
type Store struct {
	mu       sync.Mutex
	versions map[string][]Package
}

func NewStore() *Store { return &Store{versions: map[string][]Package{}} }
func (s *Store) Prepare(r Request, current map[string]SourceState) (Package, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	p, e := Assemble(r, current)
	if e != nil {
		return Package{}, e
	}
	key := digest(struct {
		Scope      Scope
		Period     Period
		Definition string
		Pack       string
	}{r.Scope, r.FilingPeriod, r.Definition.ID, r.Definition.PackVersion})
	vs := s.versions[key]
	if len(vs) > 0 {
		last := vs[len(vs)-1]
		if last.Hash == p.Hash {
			return clone(last), nil
		}
		p.PreviousHash = last.Hash
	}
	p.ID = key
	p.Version = len(vs) + 1
	s.versions[key] = append(vs, clone(p))
	return clone(p), nil
}

// Get preserves historical bytes; caller must enforce current access and display staleness separately.
func (s *Store) Get(scope Scope, id string, version int) (Package, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	vs := s.versions[id]
	if version < 1 || version > len(vs) || vs[version-1].Request.Scope != scope {
		return Package{}, fail("NOT_FOUND")
	}
	return clone(vs[version-1]), nil
}
func PublishStatutory(Package) error { return fail("STATUTORY_PUBLICATION_UNAVAILABLE") }
