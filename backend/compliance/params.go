package compliance

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"math/big"
	"sort"
	"strings"

	"interim-registers/workforce"
)

//go:embed params.v1.json
var paramsJSON []byte

// Slab is one band of a slab table (professional tax). Max "" = no upper limit.
// Bounds are inclusive. Gender "" applies to all genders.
type Slab struct {
	Min          string            `json:"min"`
	Max          string            `json:"max,omitempty"`
	Amount       string            `json:"amount"`
	Gender       string            `json:"gender,omitempty"`
	MonthAmounts map[string]string `json:"month_amounts,omitempty"` // "02" → amount for February
}

// Param is one effective-dated parameter. Dates are YYYY-MM-DD; an empty
// EffectiveFrom means "since before any period this product handles" and an
// empty EffectiveTo means "until further notice". Both bounds are inclusive.
type Param struct {
	Key           string `json:"key"`
	Value         string `json:"value,omitempty"`
	Unit          string `json:"unit,omitempty"`
	EffectiveFrom string `json:"effective_from"`
	EffectiveTo   string `json:"effective_to,omitempty"`
	Jurisdiction  string `json:"jurisdiction"`
	Category      string `json:"category,omitempty"`
	Rounding      string `json:"rounding,omitempty"`
	Slabs         []Slab `json:"slabs,omitempty"`
	// AppliesTo limits a rate to locations with one of these establishment
	// types (for example a shops-and-commercial minimum wage). Empty = all.
	AppliesTo  []string             `json:"applies_to,omitempty"`
	Provenance workforce.Provenance `json:"provenance"`
}

func (p Param) covers(date string) bool {
	if p.EffectiveFrom != "" && date < p.EffectiveFrom {
		return false
	}
	if p.EffectiveTo != "" && date > p.EffectiveTo {
		return false
	}
	return true
}

func (p Param) overlaps(from, to string) bool {
	if p.EffectiveTo != "" && p.EffectiveTo < from {
		return false
	}
	if p.EffectiveFrom != "" && p.EffectiveFrom > to {
		return false
	}
	return true
}

// Use converts a parameter to the report form.
func (p Param) Use() workforce.ParamUse {
	v := p.Value
	if len(p.Slabs) > 0 {
		b, _ := json.Marshal(p.Slabs)
		v = string(b)
	}
	key := p.Key
	if p.Jurisdiction != "" && p.Jurisdiction != "Central" {
		key += "[" + p.Jurisdiction
		if p.Category != "" {
			key += "/" + p.Category
		}
		key += "]"
	}
	return workforce.ParamUse{Key: key, Value: v, EffectiveFrom: p.EffectiveFrom, Provenance: p.Provenance}
}

// Registry holds all parameters.
type Registry struct {
	Version string  `json:"version"`
	Note    string  `json:"note"`
	Params  []Param `json:"parameters"`
}

var validStatus = map[string]bool{
	"official_verified": true, "corroborated_secondary": true,
	"owner_supplied_unverified": true, "engineering_default": true,
}

// LoadRegistry parses and validates a registry document.
func LoadRegistry(b []byte) (*Registry, error) {
	var r Registry
	dec := json.NewDecoder(strings.NewReader(string(b)))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&r); err != nil {
		return nil, fmt.Errorf("params: %w", err)
	}
	type gk struct{ k, j, c string }
	groups := map[gk][]Param{}
	for i, p := range r.Params {
		if p.Key == "" || p.Jurisdiction == "" {
			return nil, fmt.Errorf("params[%d]: key and jurisdiction required", i)
		}
		if !validStatus[p.Provenance.Status] || strings.TrimSpace(p.Provenance.Source) == "" {
			return nil, fmt.Errorf("params[%d] %s: provenance source/status invalid", i, p.Key)
		}
		if p.EffectiveFrom != "" && !isDate(p.EffectiveFrom) || p.EffectiveTo != "" && !isDate(p.EffectiveTo) {
			return nil, fmt.Errorf("params[%d] %s: bad effective date", i, p.Key)
		}
		if p.EffectiveFrom != "" && p.EffectiveTo != "" && p.EffectiveTo < p.EffectiveFrom {
			return nil, fmt.Errorf("params[%d] %s: effective_to before effective_from", i, p.Key)
		}
		if p.Unit != "date" && len(p.Slabs) == 0 {
			if _, ok, err := parseDec(p.Value); err != nil || !ok {
				return nil, fmt.Errorf("params[%d] %s: value %q is not a decimal", i, p.Key, p.Value)
			}
		}
		for _, s := range p.Slabs {
			for _, v := range append([]string{s.Min, s.Amount}, s.Max) {
				if _, _, err := parseDec(v); err != nil {
					return nil, fmt.Errorf("params[%d] %s: slab: %v", i, p.Key, err)
				}
			}
			for _, v := range s.MonthAmounts {
				if _, ok, err := parseDec(v); err != nil || !ok {
					return nil, fmt.Errorf("params[%d] %s: slab month amount %q", i, p.Key, v)
				}
			}
		}
		if p.Rounding != "" {
			switch p.Rounding {
			case "nearest_rupee_half_up", "ceil_rupee", "paise_half_up":
			default:
				return nil, fmt.Errorf("params[%d] %s: unknown rounding %q", i, p.Key, p.Rounding)
			}
		}
		k := gk{p.Key, p.Jurisdiction, p.Category}
		groups[k] = append(groups[k], p)
	}
	for k, ps := range groups {
		sort.Slice(ps, func(a, b int) bool { return ps[a].EffectiveFrom < ps[b].EffectiveFrom })
		for i := 1; i < len(ps); i++ {
			prevTo := ps[i-1].EffectiveTo
			if prevTo == "" || prevTo >= ps[i].EffectiveFrom {
				return nil, fmt.Errorf("params %s/%s/%s: overlapping effective periods", k.k, k.j, k.c)
			}
		}
	}
	return &r, nil
}

// Lookup returns the parameter in force on date (YYYY-MM-DD).
func (r *Registry) Lookup(key, jurisdiction, category, date string) (Param, bool) {
	for _, p := range r.Params {
		if p.Key == key && p.Jurisdiction == jurisdiction && p.Category == category && p.covers(date) {
			return p, true
		}
	}
	return Param{}, false
}

// Within returns the versions of a parameter in force at any time in [from, to].
func (r *Registry) Within(key, jurisdiction, category, from, to string) []Param {
	var out []Param
	for _, p := range r.Params {
		if p.Key == key && p.Jurisdiction == jurisdiction && p.Category == category && p.overlaps(from, to) {
			out = append(out, p)
		}
	}
	sort.Slice(out, func(a, b int) bool { return out[a].EffectiveFrom < out[b].EffectiveFrom })
	return out
}

// HasKey reports whether any version exists for key/jurisdiction.
func (r *Registry) HasKey(key, jurisdiction string) bool {
	for _, p := range r.Params {
		if p.Key == key && p.Jurisdiction == jurisdiction {
			return true
		}
	}
	return false
}

// At returns every parameter in force on date (for GET /parameters).
func (r *Registry) At(date string) []workforce.ParamUse {
	var out []workforce.ParamUse
	for _, p := range r.Params {
		if p.covers(date) {
			out = append(out, p.Use())
		}
	}
	return out
}

// slabAmount returns the slab amount for wage/gender/month ("01".."12").
// ok=false when no slab matches (e.g. gender not supplied for a gendered table).
func slabAmount(p Param, wage *big.Rat, gender, month string) (*big.Rat, bool) {
	gendered := false
	for _, s := range p.Slabs {
		if s.Gender != "" {
			gendered = true
		}
	}
	if gendered && gender != "M" && gender != "F" {
		return nil, false
	}
	for _, s := range p.Slabs {
		if gendered && s.Gender != gender {
			continue
		}
		lo := mustDec(s.Min)
		if wage.Cmp(lo) < 0 {
			continue
		}
		if s.Max != "" && wage.Cmp(mustDec(s.Max)) > 0 {
			continue
		}
		if v, ok := s.MonthAmounts[month]; ok {
			return mustDec(v), true
		}
		return mustDec(s.Amount), true
	}
	return nil, false
}
