// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package compliance

// Appropriate government per Act (sphere.v1.json).
//
// An employer is not "central" or "state" as a whole: each Act defines its
// own appropriate government. A bank is Central for the Equal Remuneration
// Act but State for the Maternity Benefit Act; a private company with
// branches in several States is Central for the Payment of Gratuity Act;
// Shops and Establishments, Professional Tax, Labour Welfare Fund, National
// and Festival Holidays and Factories registers are the State's for every
// employer; EPF and ESI registers are always central. The table records, for
// each Act, the kind of rule, the central-sphere industries it names, the
// section, a plain-words summary and the public copy it was read from, with
// provenance records_research_unverified (pending legal review).

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"sync"
)

//go:embed sphere.v1.json
var sphereJSON []byte

// Sphere kinds.
const (
	SphereFollows       = "follows_appropriate_government"
	SphereAlwaysState   = "always_state"
	SphereAlwaysCentral = "always_central"
)

// SphereIndustry is one entry of the fixed industry list.
type SphereIndustry struct {
	Key           string   `json:"key"`
	Label         string   `json:"label"`
	CentralSphere bool     `json:"central_sphere"`
	OwnerTags     []string `json:"owner_industry_tags"` // industry_applicability words of the owner library it satisfies
}

// SphereAct is one Act's appropriate-government rule.
type SphereAct struct {
	ActCode       string   `json:"act_code"`
	Act           string   `json:"act"`
	Kind          string   `json:"kind"`
	Section       string   `json:"section"`
	CentralFor    []string `json:"central_for,omitempty"`     // industry keys the definition names
	CentralIf     []string `json:"central_if,omitempty"`      // conditions: multi_state_branches
	StateForTypes []string `json:"state_for_types,omitempty"` // establishment types the State keeps
	Basis         string   `json:"basis"`
	SourceURL     string   `json:"source_url"`
	Checked       string   `json:"checked"`
}

// SphereTable is the loaded sphere.v1.json.
type SphereTable struct {
	Schema     string           `json:"schema"`
	Provenance string           `json:"provenance"`
	AsOf       string           `json:"as_of"`
	Note       string           `json:"note"`
	Industries []SphereIndustry `json:"industries"`
	Acts       []SphereAct      `json:"acts"`
	acts       map[string]int
	industries map[string]int
}

var (
	sphereOnce   sync.Once
	sphereLoaded *SphereTable
	sphereErr    error
)

// Sphere returns the embedded per-Act appropriate-government table.
func Sphere() (*SphereTable, error) {
	sphereOnce.Do(func() { sphereLoaded, sphereErr = parseSphere(sphereJSON) })
	return sphereLoaded, sphereErr
}

func parseSphere(b []byte) (*SphereTable, error) {
	var t SphereTable
	if err := json.Unmarshal(b, &t); err != nil {
		return nil, fmt.Errorf("sphere table: %w", err)
	}
	if t.Schema != "records-sphere-v1" || t.Provenance == "" {
		return nil, fmt.Errorf("sphere table: schema %q or provenance missing", t.Schema)
	}
	t.acts, t.industries = map[string]int{}, map[string]int{}
	for i, x := range t.Industries {
		if x.Key == "" || x.Label == "" {
			return nil, fmt.Errorf("sphere table: industry %d without key or label", i)
		}
		t.industries[x.Key] = i
	}
	for i, a := range t.Acts {
		if _, dup := t.acts[a.ActCode]; dup || a.ActCode == "" {
			return nil, fmt.Errorf("sphere table: act %q missing or duplicated", a.ActCode)
		}
		if a.Basis == "" || a.SourceURL == "" || a.Section == "" {
			return nil, fmt.Errorf("sphere table: act %s needs section, basis and source", a.ActCode)
		}
		switch a.Kind {
		case SphereFollows, SphereAlwaysState, SphereAlwaysCentral:
		default:
			return nil, fmt.Errorf("sphere table: act %s has unknown kind %q", a.ActCode, a.Kind)
		}
		for _, k := range a.CentralFor {
			if _, ok := t.industries[k]; !ok {
				return nil, fmt.Errorf("sphere table: act %s names unknown industry %q", a.ActCode, k)
			}
		}
		t.acts[a.ActCode] = i
	}
	return &t, nil
}

// Act returns the rule for an Act code.
func (t *SphereTable) Act(code string) (SphereAct, bool) {
	i, ok := t.acts[code]
	if !ok {
		return SphereAct{}, false
	}
	return t.Acts[i], true
}

// Industry returns an industry of the fixed list.
func (t *SphereTable) Industry(key string) (SphereIndustry, bool) {
	i, ok := t.industries[key]
	if !ok {
		return SphereIndustry{}, false
	}
	return t.Industries[i], true
}

// AGOverride is a recorded per-Act decision (company settings, CL-COMP-03):
// for one location, or for every location of the company when LocationID is
// empty.
type AGOverride struct {
	ActCode    string `json:"act_code"`
	LocationID string `json:"location_id,omitempty"`
	Government string `json:"government"`
	Reason     string `json:"reason"`
}

// ActGovernment is the decided appropriate government of one Act at one
// location, with how it was decided and the legal basis text.
type ActGovernment struct {
	ActCode    string `json:"act_code"`
	Act        string `json:"act"`
	Government string `json:"government"` // central | state
	DecidedBy  string `json:"decided_by"` // act_rule | override | industry | condition | establishment_type | default
	Reason     string `json:"reason"`
	Section    string `json:"section"`
	Basis      string `json:"basis"`
	SourceURL  string `json:"source_url"`
	Checked    string `json:"checked"`
	Provenance string `json:"provenance"`
}

// SphereContext is what the per-Act decision reads from a location's
// effective settings.
type SphereContext struct {
	LocationID         string
	Industry           string // key of the fixed list, "" when not set
	Mode               string // derived | state | central ("" = derived)
	CentralSphere      bool   // establishment of or under the Central Government / CPSU
	CentralSphereBasis string
	MultiStateBranches bool
	EstablishmentTypes []string
}

// categories are the central-sphere industry keys that describe the
// location: its industry when it is a central-sphere one, plus cpsu when the
// central-sphere flag is set.
func (t *SphereTable) categories(c SphereContext) []string {
	var out []string
	if ind, ok := t.Industry(c.Industry); ok && ind.CentralSphere {
		out = append(out, ind.Key)
	}
	if c.CentralSphere && !containsStr(out, "cpsu") && !containsStr(out, "central_government") {
		out = append(out, "cpsu", "central_government")
	}
	return out
}

func containsStr(xs []string, s string) bool {
	for _, x := range xs {
		if x == s {
			return true
		}
	}
	return false
}

// Decide returns the appropriate government of every Act in the table for
// one location. Order: an Act that is always State or always central; a
// recorded override (this location first, then company-wide); an
// establishment type the Act leaves to the State; the Act's own list of
// central-sphere industries when the location has one; a condition the Act
// names (branches in more than one State); a blanket "central" or "state"
// default; otherwise State.
func (t *SphereTable) Decide(c SphereContext, overrides []AGOverride) []ActGovernment {
	cats := t.categories(c)
	out := make([]ActGovernment, 0, len(t.Acts))
	for _, a := range t.Acts {
		g := ActGovernment{ActCode: a.ActCode, Act: a.Act, Section: a.Section, Basis: a.Basis, SourceURL: a.SourceURL, Checked: a.Checked, Provenance: t.Provenance}
		t.decideOne(&g, a, c, cats, overrides)
		out = append(out, g)
	}
	return out
}

func (t *SphereTable) decideOne(g *ActGovernment, a SphereAct, c SphereContext, cats []string, overrides []AGOverride) {
	switch a.Kind {
	case SphereAlwaysState:
		g.Government, g.DecidedBy, g.Reason = "state", "act_rule", "State rules for every employer under this Act ("+a.Section+")"
		return
	case SphereAlwaysCentral:
		g.Government, g.DecidedBy, g.Reason = "central", "act_rule", "Central rules for every employer under this Act ("+a.Section+")"
		return
	}
	if o, ok := pickOverride(overrides, a.ActCode, c.LocationID); ok {
		where := "for every location of the company"
		if o.LocationID != "" {
			where = "for this location"
		}
		g.Government, g.DecidedBy, g.Reason = o.Government, "override", fmt.Sprintf("Recorded override %s: %s", where, o.Reason)
		return
	}
	for _, ty := range c.EstablishmentTypes {
		if containsStr(a.StateForTypes, ty) {
			g.Government, g.DecidedBy, g.Reason = "state", "establishment_type", fmt.Sprintf("Establishment type %s: %s leaves it to the State", ty, a.Section)
			return
		}
	}
	if len(cats) > 0 {
		var hit []string
		for _, k := range cats {
			if containsStr(a.CentralFor, k) {
				hit = append(hit, t.label(k))
			}
		}
		names := make([]string, 0, len(cats))
		for _, k := range cats {
			names = append(names, t.label(k))
		}
		if len(hit) > 0 {
			g.Government, g.DecidedBy, g.Reason = "central", "industry", fmt.Sprintf("%s names %s among the Central Government's establishments", a.Section, strings.Join(hit, ", "))
			if c.CentralSphere && c.CentralSphereBasis != "" {
				g.Reason += " (central-sphere basis recorded: " + c.CentralSphereBasis + ")"
			}
			return
		}
		if !(containsStr(a.CentralIf, "multi_state_branches") && c.MultiStateBranches) {
			g.Government, g.DecidedBy = "state", "industry"
			g.Reason = fmt.Sprintf("%s does not name %s, so the State is the appropriate government for this Act", a.Section, strings.Join(names, ", "))
			if c.Mode == "central" {
				g.Reason += "; the blanket 'central' default is not applied to this Act"
			}
			return
		}
	}
	if containsStr(a.CentralIf, "multi_state_branches") && c.MultiStateBranches {
		g.Government, g.DecidedBy, g.Reason = "central", "condition", "The establishment has branches in more than one State ("+a.Section+")"
		return
	}
	switch c.Mode {
	case "central":
		g.Government, g.DecidedBy, g.Reason = "central", "default", "Appropriate government default 'central' with no central-sphere industry recorded: confirm the industry so each Act can be decided on its own definition"
	case "state":
		g.Government, g.DecidedBy, g.Reason = "state", "default", "Appropriate government default 'state'"
	default:
		g.Government, g.DecidedBy, g.Reason = "state", "default", "No central-sphere industry recorded: the State is the appropriate government ("+a.Section+")"
	}
}

func (t *SphereTable) label(k string) string {
	if x, ok := t.Industry(k); ok {
		return x.Label
	}
	return k
}

func pickOverride(os []AGOverride, act, loc string) (AGOverride, bool) {
	var company *AGOverride
	for i := range os {
		o := os[i]
		if o.ActCode != act || (o.Government != "central" && o.Government != "state") {
			continue
		}
		if o.LocationID != "" && o.LocationID == loc {
			return o, true
		}
		if o.LocationID == "" && company == nil {
			company = &os[i]
		}
	}
	if company != nil {
		return *company, true
	}
	return AGOverride{}, false
}

// AGMap turns decisions into the per-Act map Resolve reads
// (workforce.Location.AGByAct).
func AGMap(gs []ActGovernment) map[string]string {
	m := make(map[string]string, len(gs))
	for _, g := range gs {
		m[g.ActCode] = g.Government
	}
	return m
}

// IndustryKeys lists the fixed industry keys, central-sphere ones last.
func (t *SphereTable) IndustryKeys() []string {
	out := make([]string, 0, len(t.Industries))
	for _, x := range t.Industries {
		out = append(out, x.Key)
	}
	sort.SliceStable(out, func(i, j int) bool {
		a, _ := t.Industry(out[i])
		b, _ := t.Industry(out[j])
		return !a.CentralSphere && b.CentralSphere
	})
	return out
}
