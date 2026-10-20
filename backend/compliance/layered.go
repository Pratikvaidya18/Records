// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package compliance

// Layered applicability: company defaults, location overrides, per-Act
// appropriate government, and registers grouped by where they are kept.
//
// Settings are layered. A company (legal entity) records defaults:
// establishment types, industry (fixed list, central-sphere industries
// included), an appropriate-government default, the central-sphere flag
// with its basis, and headcounts (direct, contract, inter-state migrant,
// women; a number or a band such as 20-49). A location may override any of
// them; every effective value carries where it came from, so a screen can
// say "inherited from company" or "overridden here".
//
// Appropriate government is decided per Act (sphere.go), not by one switch,
// and handed to Resolve as Location.AGByAct; Resolve keeps every other
// behaviour, and its old single-switch behaviour when AGByAct is nil.
//
// Registers come from two sources: the owner's obligation library
// (REGISTER_MASTER, old-law register rows with establishment type, industry,
// headcount threshold, appropriate government and maintained_by) and the
// format library through Resolve (the formats a period actually uses,
// D-015/D-017). Each register is placed at one level:
//   - company: rows with state_scope Common (EPF, ESI, Bonus, Gratuity,
//     Maternity Benefit, Equal Remuneration, Standing Orders and the other
//     employer-wide registers) and formats of employer-wide Acts — one set
//     per entity, listing the locations that bring them;
//   - location: state rows kept by the employer, principal employer or
//     occupier (S&E, Factories, Minimum Wages, Payment of Wages, BOCW) and
//     the Central Ease of Compliance forms at a location whose wage Acts are
//     Central;
//   - contractor: state rows with maintained_by Contractor (CLRA, ISMW),
//     repeated for each contractor named at the site.
// Industry filters rows whose industry_applicability is not All, and
// headcount thresholds apply with the headcount used and its source shown.
// An old-law row in a Labour Code period is "superseded" by its Code; the
// Code formats come from Resolve.

import (
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"interim-registers/rrlib"
	"interim-registers/workforce"
)

// Headcount values are a whole number ("25") or a band ("20-49", "1000+").
type Headcount struct {
	Direct   string `json:"direct"`
	Contract string `json:"contract"`
	Migrant  string `json:"migrant"`
	Women    string `json:"women"`
}

// CompanyDefaults are the company-level applicability defaults.
type CompanyDefaults struct {
	EstablishmentTypes    []string  `json:"establishment_types"`
	Industry              string    `json:"industry"`
	AppropriateGovernment string    `json:"appropriate_government"` // derived | state | central | ""
	CentralSphere         bool      `json:"central_sphere"`
	CentralSphereBasis    string    `json:"central_sphere_basis"`
	Headcount             Headcount `json:"headcount"`
	MultiStateBranches    *bool     `json:"multi_state_branches,omitempty"` // nil: derived from the locations' States
}

// LocationOverrides are a location's overrides of the company defaults
// (empty or nil = inherit).
type LocationOverrides struct {
	EstablishmentTypes    []string  `json:"establishment_types"`
	Industry              string    `json:"industry"`
	AppropriateGovernment string    `json:"appropriate_government"`
	CentralSphere         *bool     `json:"central_sphere,omitempty"`
	CentralSphereBasis    string    `json:"central_sphere_basis"`
	Headcount             Headcount `json:"headcount"`
}

// LayeredCompany is one entity with its defaults. Fallback holds values from
// other company records (the compliance profile), used for a field the
// defaults leave empty.
type LayeredCompany struct {
	EntityID    string
	Name        string
	Defaults    CompanyDefaults
	Fallback    CompanyDefaults
	AGOverrides []AGOverride
}

// LayeredLocation is one location with its overrides. Record holds the
// headcount on the location record (a band or the stored headcount).
type LayeredLocation struct {
	Location    workforce.Location
	Overrides   LocationOverrides
	Record      Headcount
	Industry    string // industry on the location record ("" = none)
	Contractors []string
	// Engagements are the contract-labour engagements at the site: a
	// contractor engaged by this company, or this company engaged as the
	// contractor of another principal employer; each may carry its own
	// appropriate government and headcounts.
	Engagements []ContractorEngagement
	// MWScheduledEmployment is the location's default scheduled employment
	// for minimum wages ("" = from the industry).
	MWScheduledEmployment string
}

// ContractorEngagement is one contract-labour engagement at a site.
type ContractorEngagement struct {
	Name                  string `json:"name"`
	SelfAsContractor      bool   `json:"self_as_contractor"`
	PrincipalEmployer     string `json:"principal_employer,omitempty"`
	AppropriateGovernment string `json:"appropriate_government,omitempty"` // central | state | "" (the location's)
	Basis                 string `json:"basis,omitempty"`
	Contract              string `json:"contract_headcount,omitempty"`
	Migrant               string `json:"migrant_headcount,omitempty"`
	governments           []ActGovernment
}

// LayeredInput is one request.
type LayeredInput struct {
	Company   LayeredCompany
	Locations []LayeredLocation
	Period    string // YYYY-MM
	// Employees (optional) decide minimum-wage government per employee
	// (ResolveEmployeeMW); their location must be one of Locations.
	Employees []workforce.Employee
}

// Setting sources.
const (
	SrcLocationOverride = "location_override"
	SrcLocationRecord   = "location_record"
	SrcCompanyDefault   = "company_default"
	SrcCompanyProfile   = "company_profile"
	SrcDerived          = "derived"
	SrcNotSet           = "not_set"
	SrcEngagement       = "contractor_engagement"
	SrcEmployee         = "employee"
	SrcLocationIndustry = "location_industry"
)

// EffStr, EffList and EffBool are effective values with their source.
type EffStr struct {
	Value  string `json:"value"`
	Source string `json:"source"`
}
type EffList struct {
	Value  []string `json:"value"`
	Source string   `json:"source"`
}
type EffBool struct {
	Value  bool   `json:"value"`
	Source string `json:"source"`
}

// EffectiveSettings of one location (or of the company itself).
type EffectiveSettings struct {
	EstablishmentTypes    EffList           `json:"establishment_types"`
	Industry              EffStr            `json:"industry"`
	AppropriateGovernment EffStr            `json:"appropriate_government"`
	CentralSphere         EffBool           `json:"central_sphere"`
	CentralSphereBasis    string            `json:"central_sphere_basis"`
	Headcount             map[string]EffStr `json:"headcount"` // direct | contract | migrant | women
	MultiStateBranches    EffBool           `json:"multi_state_branches"`
}

// Factor is one reason a register applies or not.
type Factor struct {
	Factor  string `json:"factor"`  // establishment_type | industry | threshold | appropriate_government | regime | level | format | scenario
	Outcome string `json:"outcome"` // met | not_met | unknown | info | superseded
	Text    string `json:"text"`
	Source  string `json:"source,omitempty"`
}

// LayeredRegister is one register at one level.
type LayeredRegister struct {
	Key          string         `json:"key"`
	Source       string         `json:"source"` // owner_library | format_library
	Name         string         `json:"name"`
	FormID       string         `json:"form_id"`
	ActCode      string         `json:"act_code"`
	Act          string         `json:"act"`
	Jurisdiction string         `json:"jurisdiction"` // Common | Central | state name
	MaintainedBy string         `json:"maintained_by,omitempty"`
	FormatIDs    []string       `json:"format_ids"`
	Status       string         `json:"status"` // applicable | to_confirm | not_applicable | superseded | format_not_supplied
	Level        string         `json:"level"`  // company | location | contractor
	Why          []Factor       `json:"why"`
	Government   *ActGovernment `json:"government,omitempty"`
	Locations    []string       `json:"locations,omitempty"` // company level: the locations that bring it
	Provenance   string         `json:"provenance"`
}

// RegisterGroup is Company-level, Location: <name> (state) or Contractor: <name>.
type RegisterGroup struct {
	Level        string            `json:"level"`
	Key          string            `json:"key"`
	Title        string            `json:"title"`
	LocationID   string            `json:"location_id,omitempty"`
	LocationName string            `json:"location_name,omitempty"`
	State        string            `json:"state,omitempty"`
	Contractor   string            `json:"contractor,omitempty"`
	Registers    []LayeredRegister `json:"registers"`
	Counts       map[string]int    `json:"counts"`
}

// LocationView is one location's effective settings and per-Act decisions.
type LocationView struct {
	LocationID  string                 `json:"location_id"`
	Name        string                 `json:"name"`
	State       string                 `json:"state"`
	Effective   EffectiveSettings      `json:"effective"`
	Governments []ActGovernment        `json:"governments"`
	Engagements []ContractorEngagement `json:"engagements"`
	MWDefault   MWLocationDefault      `json:"mw_default"`
	Employees   []EmployeeMW           `json:"employees"`
	mwSplit     map[string][]string    // government → employee codes
}

// LayeredResult is the explained, grouped applicability.
type LayeredResult struct {
	EntityID         string            `json:"entity_id"`
	EntityName       string            `json:"entity_name"`
	Period           string            `json:"period"`
	Regime           string            `json:"regime"`
	RegimeNote       string            `json:"regime_note"`
	Company          EffectiveSettings `json:"company"`
	Locations        []LocationView    `json:"locations"`
	Groups           []RegisterGroup   `json:"groups"`
	Counts           map[string]int    `json:"counts"`
	SphereProvenance string            `json:"sphere_provenance"`
	LibraryProvence  string            `json:"library_provenance"`
	Notes            []string          `json:"notes"`
}

// ---------- headcount ----------

// hcRange is a headcount interval; hi < 0 means no upper bound.
type hcRange struct {
	lo, hi int
	known  bool
}

var hcBandRe = regexp.MustCompile(`^(\d{1,7})\s*(?:-\s*(\d{1,7})|(\+))?$`)

// ParseHeadcount reads "25", "20-49" or "1000+"; ok is false for anything else.
func ParseHeadcount(s string) (lo, hi int, ok bool) {
	s = strings.TrimSpace(s)
	m := hcBandRe.FindStringSubmatch(s)
	if m == nil {
		return 0, 0, false
	}
	lo, _ = strconv.Atoi(m[1])
	switch {
	case m[2] != "":
		hi, _ = strconv.Atoi(m[2])
		if hi < lo {
			return 0, 0, false
		}
	case m[3] != "":
		hi = -1
	default:
		hi = lo
	}
	return lo, hi, true
}

func hcOf(s string) hcRange {
	lo, hi, ok := ParseHeadcount(s)
	return hcRange{lo, hi, ok}
}

// plus adds two ranges; an unknown second term counts as 0..unbounded so a
// known first term still gives a lower bound.
func (a hcRange) plus(b hcRange) hcRange {
	if !a.known && !b.known {
		return hcRange{}
	}
	if !a.known {
		a, b = b, a
	}
	if !b.known {
		return hcRange{a.lo, -1, true}
	}
	hi := -1
	if a.hi >= 0 && b.hi >= 0 {
		hi = a.hi + b.hi
	}
	return hcRange{a.lo + b.lo, hi, true}
}

func (a hcRange) String() string {
	switch {
	case !a.known:
		return "not supplied"
	case a.hi < 0:
		return fmt.Sprintf("%d or more", a.lo)
	case a.hi == a.lo:
		return strconv.Itoa(a.lo)
	}
	return fmt.Sprintf("%d-%d", a.lo, a.hi)
}

// thresholdOutcome compares a headcount with a threshold (applies at or
// above it).
func thresholdOutcome(t int, h hcRange) string {
	switch {
	case t <= 0:
		return "met"
	case !h.known:
		return "unknown"
	case h.lo >= t:
		return "met"
	case h.hi >= 0 && h.hi < t:
		return "not_met"
	}
	return "unknown"
}

// ---------- effective settings ----------

var layeredSourceText = map[string]string{
	SrcLocationOverride: "overridden at this location", SrcLocationRecord: "set on the location record", SrcCompanyDefault: "company default",
	SrcCompanyProfile: "company compliance profile", SrcDerived: "derived", SrcNotSet: "not set",
	SrcEngagement: "contractor engagement", SrcEmployee: "employee record", SrcLocationIndustry: "location industry",
}

func firstStr(pairs ...[2]string) EffStr {
	for _, p := range pairs {
		if strings.TrimSpace(p[0]) != "" {
			return EffStr{strings.TrimSpace(p[0]), p[1]}
		}
	}
	return EffStr{"", SrcNotSet}
}

// CompanyEffective is the company's own effective settings: defaults, then
// the compliance profile, then values derived from the locations.
func CompanyEffective(c LayeredCompany, locs []LayeredLocation) EffectiveSettings {
	d, f := c.Defaults, c.Fallback
	e := EffectiveSettings{Headcount: map[string]EffStr{}}
	switch {
	case len(d.EstablishmentTypes) > 0:
		e.EstablishmentTypes = EffList{d.EstablishmentTypes, SrcCompanyDefault}
	default:
		e.EstablishmentTypes = EffList{[]string{}, SrcNotSet}
	}
	e.Industry = firstStr([2]string{d.Industry, SrcCompanyDefault}, [2]string{f.Industry, SrcCompanyProfile})
	e.AppropriateGovernment = firstStr([2]string{d.AppropriateGovernment, SrcCompanyDefault}, [2]string{f.AppropriateGovernment, SrcCompanyProfile})
	if e.AppropriateGovernment.Value == "" {
		e.AppropriateGovernment = EffStr{"derived", SrcDerived}
	}
	e.CentralSphere = EffBool{d.CentralSphere, SrcCompanyDefault}
	e.CentralSphereBasis = d.CentralSphereBasis
	sum := map[string]hcRange{}
	all := map[string]bool{"direct": true, "contract": true, "migrant": true, "women": true}
	for _, l := range locs {
		le := LocationEffectiveHeadcount(l)
		for k := range all {
			r := hcOf(le[k].Value)
			if !r.known {
				all[k] = false
				continue
			}
			s := sum[k]
			if !s.known {
				s = hcRange{0, 0, true}
			}
			sum[k] = s.plus(r)
		}
	}
	for _, k := range []string{"direct", "contract", "migrant", "women"} {
		v := firstStr([2]string{hcField(d.Headcount, k), SrcCompanyDefault}, [2]string{hcField(f.Headcount, k), SrcCompanyProfile})
		if v.Source == SrcNotSet && all[k] && len(locs) > 0 {
			v = EffStr{sum[k].bandString(), SrcDerived}
		}
		e.Headcount[k] = v
	}
	states := map[string]bool{}
	for _, l := range locs {
		if l.Location.State != "" {
			states[normStateKey(l.Location.State)] = true
		}
	}
	if d.MultiStateBranches != nil {
		e.MultiStateBranches = EffBool{*d.MultiStateBranches, SrcCompanyDefault}
	} else {
		e.MultiStateBranches = EffBool{len(states) > 1, SrcDerived}
	}
	return e
}

func (a hcRange) bandString() string {
	switch {
	case !a.known:
		return ""
	case a.hi < 0:
		return fmt.Sprintf("%d+", a.lo)
	case a.hi == a.lo:
		return strconv.Itoa(a.lo)
	}
	return fmt.Sprintf("%d-%d", a.lo, a.hi)
}

func hcField(h Headcount, k string) string {
	switch k {
	case "direct":
		return h.Direct
	case "contract":
		return h.Contract
	case "migrant":
		return h.Migrant
	case "women":
		return h.Women
	}
	return ""
}

// LocationEffectiveHeadcount: a location's headcount comes from its own
// override or record only; the company's headcount is company-wide and is
// not spread over its locations.
func LocationEffectiveHeadcount(l LayeredLocation) map[string]EffStr {
	out := map[string]EffStr{}
	for _, k := range []string{"direct", "contract", "migrant", "women"} {
		out[k] = firstStr([2]string{hcField(l.Overrides.Headcount, k), SrcLocationOverride}, [2]string{hcField(l.Record, k), SrcLocationRecord})
	}
	return out
}

// LocationEffective layers a location over its company.
func LocationEffective(company EffectiveSettings, l LayeredLocation) EffectiveSettings {
	o := l.Overrides
	e := EffectiveSettings{Headcount: LocationEffectiveHeadcount(l), MultiStateBranches: company.MultiStateBranches}
	switch {
	case len(o.EstablishmentTypes) > 0:
		e.EstablishmentTypes = EffList{o.EstablishmentTypes, SrcLocationOverride}
	case len(l.Location.EstablishmentTypes) > 0:
		e.EstablishmentTypes = EffList{l.Location.EstablishmentTypes, SrcLocationRecord}
	default:
		e.EstablishmentTypes = company.EstablishmentTypes
	}
	e.Industry = firstStr([2]string{o.Industry, SrcLocationOverride}, [2]string{l.Industry, SrcLocationRecord}, [2]string{company.Industry.Value, company.Industry.Source})
	e.AppropriateGovernment = firstStr([2]string{o.AppropriateGovernment, SrcLocationOverride}, [2]string{l.Location.AppropriateGovernment, SrcLocationRecord},
		[2]string{company.AppropriateGovernment.Value, company.AppropriateGovernment.Source})
	if o.CentralSphere != nil {
		e.CentralSphere = EffBool{*o.CentralSphere, SrcLocationOverride}
		e.CentralSphereBasis = o.CentralSphereBasis
	} else {
		e.CentralSphere, e.CentralSphereBasis = company.CentralSphere, company.CentralSphereBasis
	}
	return e
}

// ---------- obligation rows ----------

// layeredCompanyActs are kept at the employer level (one set per entity).
var layeredCompanyActs = map[string]bool{"pf": true, "esi": true, "bonus": true, "pg": true, "mb": true, "er": true, "iesoa": true, "eecnv": true,
	"ec": true, "apprentices": true, "posh": true, "clpra": true, "code_ss": true, "code_ir": true}

// layeredContinuing: Acts not repealed by the Labour Codes (D-017 for the
// State S&E, PT and LWF Acts; the POSH, Child Labour and Apprentices Acts are
// not among the laws the Codes repeal).
var layeredContinuing = map[string]bool{"se": true, "pt": true, "lwf": true, "nfh": true, "posh": true, "clpra": true, "apprentices": true}

var layeredSuccessor = map[string]string{"iesoa": "code_ir", "ida": "code_ir", "eecnv": "code_ss", "ec": "code_ss", "eoc": "code_wages / code_oshwc"}

// layeredEoCActs: the Central Ease of Compliance forms (2017) stand in for
// the central rules' registers of these Acts.
var layeredEoCActs = []string{"mw", "pow", "er", "clra", "ismw", "bocw"}

func ownerActCode(o rrlib.Obligation) string {
	if o.ActCode != "" {
		return o.ActCode
	}
	a := strings.ToLower(o.Act)
	switch {
	case strings.Contains(a, "posh"):
		return "posh"
	case strings.Contains(a, "child labour"):
		return "clpra"
	case strings.Contains(a, "employment exchanges"):
		return "eecnv"
	case strings.Contains(a, "ease of compliance"):
		return "eoc"
	}
	return ""
}

func successor(act string) string {
	if s := successorOf[act]; s != "" {
		return s
	}
	return layeredSuccessor[act]
}

var layeredStateKeyRe = regexp.MustCompile(`[^a-z]+`)

// normStateKey compares State names across the owner library and locations
// ("New Delhi"/"Delhi", "Jammu & Kashmir"/"Jammu and Kashmir").
func normStateKey(s string) string {
	s = strings.ToLower(s)
	for _, w := range []string{"nct of ", "new delhi", "&", " and ", " islands"} {
		repl := " "
		if w == "new delhi" {
			repl = "delhi"
		}
		s = strings.ReplaceAll(s, w, repl)
	}
	return layeredStateKeyRe.ReplaceAllString(s, "")
}

// ownerTypeOutcome matches the owner's establishment_type text with the
// location's types.
func ownerTypeOutcome(est string, types []string) (string, string) {
	want := map[string][]string{
		"contractor establishment": {"contractor_site"}, "construction establishment": {"bocw_site"},
		"contractor engaging interstate migrants": {"ismw"}, "factory": {"factory"}, "shop / commercial establishment": {"shop", "commercial"},
	}[strings.ToLower(strings.TrimSpace(est))]
	switch {
	case want != nil:
		for _, t := range types {
			if containsStr(want, t) {
				return "met", fmt.Sprintf("Establishment type %s (%s)", t, est)
			}
		}
		if len(types) == 0 {
			return "unknown", fmt.Sprintf("Needs %s; the location's establishment types are not set", est)
		}
		return "not_met", fmt.Sprintf("Needs %s; the location is %s", est, strings.Join(types, ", "))
	case strings.EqualFold(est, "Designated trades"):
		return "unknown", "Applies to designated trades: confirm apprentices are engaged in one"
	case strings.HasPrefix(strings.ToLower(est), "any"):
		if len(types) == 0 {
			return "met", "Any establishment (" + est + ")"
		}
		return "met", fmt.Sprintf("Any establishment (%s); location is %s", est, strings.Join(types, ", "))
	}
	return "unknown", "Establishment type not recognised: " + est
}

// industryOutcome applies the owner's industry_applicability column.
func industryOutcome(t *SphereTable, applic, industry string) (string, string) {
	applic = strings.TrimSpace(applic)
	switch {
	case applic == "" || strings.EqualFold(applic, "All"):
		return "met", "All industries"
	case strings.EqualFold(applic, "Scheduled Employment"):
		return "met", "Scheduled employments: taken as met; confirm the work is in the State's minimum-wage schedule"
	}
	ind, ok := t.Industry(industry)
	if !ok {
		return "unknown", fmt.Sprintf("Applies to %s; the industry is not set, so it is not filtered", applic)
	}
	for _, w := range strings.Split(applic, ",") {
		if containsStr(ind.OwnerTags, strings.TrimSpace(w)) {
			return "met", fmt.Sprintf("Industry %s is within %s", ind.Label, applic)
		}
	}
	return "not_met", fmt.Sprintf("Applies to %s; industry is %s (set the location's industry if this site differs)", applic, ind.Label)
}

// headcountKind is the headcount an owner row's threshold counts.
func headcountKind(act, est, scenario string) string {
	switch {
	case act == "clra":
		return "contract"
	case act == "ismw":
		return "migrant"
	case act == "mb" || strings.Contains(strings.ToLower(est), "women") || strings.EqualFold(scenario, "Women employees"):
		return "women"
	}
	return "total"
}

var hcKindText = map[string]string{"contract": "contract labour", "migrant": "inter-state migrant workmen", "women": "women employees", "total": "persons employed (direct + contract)"}

func headcountFor(kind string, hc map[string]EffStr) (hcRange, string) {
	if kind == "total" {
		d, c := hc["direct"], hc["contract"]
		src := layeredSourceText[d.Source]
		if c.Source != d.Source {
			src += " / " + layeredSourceText[c.Source]
		}
		return hcOf(d.Value).plus(hcOf(c.Value)), src
	}
	v := hc[kind]
	return hcOf(v.Value), layeredSourceText[v.Source]
}

func thresholdFactor(threshold string, kind string, hc map[string]EffStr) Factor {
	t, err := strconv.Atoi(strings.TrimSpace(threshold))
	if err != nil || t <= 0 {
		return Factor{"threshold", "met", "No headcount threshold", "owner library headcount_threshold"}
	}
	h, src := headcountFor(kind, hc)
	out := thresholdOutcome(t, h)
	text := fmt.Sprintf("Threshold %d %s; headcount used %s (%s)", t, hcKindText[kind], h, src)
	switch out {
	case "not_met":
		text = "Below threshold: " + text
	case "unknown":
		text = "Threshold not verified: " + text
	}
	return Factor{"threshold", out, text, "owner library headcount_threshold"}
}

func regimeNote(regime string) string {
	switch regime {
	case RegimePreCode:
		return "Old-law period: the wage month ends on or before 20-11-2025, so old-law registers apply (D-015)."
	case RegimeLabourCode:
		return "Labour Code period: Code registers apply (State final rules once in force, otherwise the Central Code format); State S&E, PT and LWF registers continue (D-015, D-017)."
	case RegimeTransition:
		return "Transition month: the wage month contains 21-11-2025; both sets are offered, split the period (D-015)."
	}
	return ""
}

// ownerRegime decides an old-law owner row in the period's regime.
func ownerRegime(act, regime string) (string, Factor) {
	switch {
	case regime == RegimePreCode:
		return "", Factor{"regime", "met", "Old-law register: wage month ends on or before 20-11-2025", "D-015"}
	case layeredContinuing[act]:
		return "", Factor{"regime", "met", "Continuing Act: not repealed by the Labour Codes, register stays in use", "D-017"}
	case regime == RegimeTransition:
		return "", Factor{"regime", "met", "Transition month: old-law register offered with the Code register; split the period", "D-015"}
	}
	succ := successor(act)
	if succ == "" {
		succ = "the Labour Codes"
	}
	return "superseded", Factor{"regime", "superseded", fmt.Sprintf("Old law replaced by %s from 21-11-2025; the Code's registers are listed instead", succ), "D-015"}
}

func ownerLevel(o rrlib.Obligation) string {
	switch {
	case o.State == "Common":
		return "company"
	case strings.EqualFold(strings.TrimSpace(o.Fields["maintained_by"]), "Contractor"):
		return "contractor"
	}
	return "location"
}

// statusFrom folds factors into a status.
func statusFrom(fs []Factor) string {
	st := "applicable"
	for _, f := range fs {
		switch f.Outcome {
		case "not_met":
			return "not_applicable"
		case "unknown":
			if f.Factor != "industry" { // an unset industry does not filter
				st = "to_confirm"
			}
		}
	}
	return st
}

// ---------- resolve ----------

type layeredCtx struct {
	tbl      *SphereTable
	obl      *rrlib.Library
	lib      workforce.Library
	regime   string
	company  EffectiveSettings
	compName string
	locViews map[string]*LocationView
	fmtToObl map[string][]string // format id → owner keys linked HIGH
	repRow   map[string]*rrlib.Obligation
	apps     map[string][]workforce.Applicability // by (synthetic) location id
}

// layeredEngagementActs follow the principal employer's establishment, so a
// contractor engagement's appropriate government decides them for the
// contractor's registers.
var layeredEngagementActs = []string{"clra", "ismw", "bocw", "mw", "pow", "er", "code_wages", "code_oshwc"}

// layeredMWActs are decided per employee when employees at one location
// work in scheduled employments of different governments.
var layeredMWActs = []string{"mw", "code_wages"}

// ResolveLayered returns the layered, explained applicability of one
// company for one wage period.
func ResolveLayered(c workforce.Compliance, lib workforce.Library, obl *rrlib.Library, in LayeredInput) (LayeredResult, error) {
	tbl, err := Sphere()
	if err != nil {
		return LayeredResult{}, err
	}
	if !periodRe.MatchString(in.Period) {
		return LayeredResult{}, fmt.Errorf("period %q must be YYYY-MM", in.Period)
	}
	if obl == nil || lib == nil {
		return LayeredResult{}, fmt.Errorf("obligation library and format library are required")
	}
	x := &layeredCtx{tbl: tbl, obl: obl, lib: lib, regime: c.Regime(in.Period), locViews: map[string]*LocationView{}, compName: in.Company.Name,
		repRow: map[string]*rrlib.Obligation{}}
	x.company = CompanyEffective(in.Company, in.Locations)
	res := LayeredResult{EntityID: in.Company.EntityID, EntityName: in.Company.Name, Period: in.Period, Regime: x.regime, RegimeNote: regimeNote(x.regime),
		Company: x.company, Counts: map[string]int{}, SphereProvenance: tbl.Provenance, LibraryProvence: obl.Source.Status,
		Notes: []string{"Research reading and owner library data; not legal advice. Pending legal review."}}
	locs := append([]LayeredLocation(nil), in.Locations...)
	sort.SliceStable(locs, func(i, j int) bool { return locs[i].Location.Name < locs[j].Location.Name })
	first, _, _, _ := periodBounds(in.Period)
	var effLocs []workforce.Location
	for _, l := range locs {
		eff := LocationEffective(x.company, l)
		ctx := x.sphereCtx(l, eff)
		govs := tbl.Decide(ctx, in.Company.AGOverrides)
		v := &LocationView{LocationID: l.Location.ID, Name: l.Location.Name, State: l.Location.State, Effective: eff, Governments: govs,
			Engagements: engagementsOf(l), Employees: []EmployeeMW{}}
		def := MWDefaultFor(l, eff, govs, first)
		v.MWDefault = def
		v.mwSplit = map[string][]string{}
		for _, e := range in.Employees {
			if e.LocationID != l.Location.ID {
				continue
			}
			m := ResolveEmployeeMW(e, l.Location, first, &def)
			v.Employees = append(v.Employees, m)
			v.mwSplit[m.Government] = append(v.mwSplit[m.Government], e.Code)
		}
		x.locViews[l.Location.ID] = v
		el := effLocation(l.Location, eff, govs)
		effLocs = append(effLocs, el)
		// Employees under the other government for minimum wages bring that
		// government's wage formats too (synthetic location "<id>#mw").
		if other := otherGov(govOf(v, "mw")); other != "" && len(v.mwSplit[other]) > 0 {
			ml := el
			ml.ID = l.Location.ID + "#mw"
			ml.AGByAct = copyMap(el.AGByAct)
			for _, a := range layeredMWActs {
				ml.AGByAct[a] = other
			}
			effLocs = append(effLocs, ml)
		}
		for i, en := range v.Engagements {
			if en.AppropriateGovernment == "" {
				continue
			}
			egovs := tbl.Decide(ctx, engagementOverrides(l.Location.ID, en, in.Company.AGOverrides))
			v.Engagements[i].governments = egovs
			sl := effLocation(l.Location, eff, egovs)
			sl.ID = engagementLocID(l.Location.ID, i)
			effLocs = append(effLocs, sl)
		}
	}
	x.apps = map[string][]workforce.Applicability{}
	for _, a := range c.Resolve(lib, effLocs, workforce.BundleRequest{PeriodFrom: in.Period, PeriodTo: in.Period}) {
		x.apps[a.LocationID] = append(x.apps[a.LocationID], a)
	}
	x.linkFormats(locs)
	company := &RegisterGroup{Level: "company", Key: "company", Title: "Company-level", Counts: map[string]int{}}
	companyIdx := map[string]int{}
	x.companyOwnerRows(company, companyIdx, locs)
	var tail []RegisterGroup
	for _, l := range locs {
		v := x.locViews[l.Location.ID]
		res.Locations = append(res.Locations, *v)
		lg := RegisterGroup{Level: "location", Key: "location:" + l.Location.ID, Title: fmt.Sprintf("Location: %s (%s)", l.Location.Name, l.Location.State),
			LocationID: l.Location.ID, LocationName: l.Location.Name, State: l.Location.State, Counts: map[string]int{}}
		locRegs, contrRegs := x.registersFor(l, v, company, companyIdx, true)
		lg.Registers = locRegs
		tail = append(tail, lg)
		if len(contrRegs) == 0 || (len(v.Engagements) == 0 && !anyApplies(contrRegs)) {
			continue // no contract labour here: no contractor groups of "does not apply" rows
		}
		engs := v.Engagements
		if len(engs) == 0 {
			engs = []ContractorEngagement{{}}
		}
		for i, en := range engs {
			regs := contrRegs
			if en.governments != nil || en.Contract != "" || en.Migrant != "" {
				ev := *v
				if en.governments != nil {
					ev.Governments = en.governments
				}
				ev.Effective.Headcount = copyEff(v.Effective.Headcount)
				if en.Contract != "" {
					ev.Effective.Headcount["contract"] = EffStr{en.Contract, SrcEngagement}
				}
				if en.Migrant != "" {
					ev.Effective.Headcount["migrant"] = EffStr{en.Migrant, SrcEngagement}
				}
				ll := l
				if en.governments != nil {
					ll.Location.ID = engagementLocID(l.Location.ID, i)
				}
				_, regs = x.registersFor(ll, &ev, nil, nil, false)
			}
			tail = append(tail, x.contractorGroup(l, en, regs))
		}
	}
	res.Groups = append([]RegisterGroup{*company}, tail...)
	for gi := range res.Groups {
		g := &res.Groups[gi]
		sortRegisters(g.Registers)
		for _, r := range g.Registers {
			g.Counts[r.Status]++
			res.Counts[r.Status]++
		}
	}
	return res, nil
}

func (x *layeredCtx) sphereCtx(l LayeredLocation, eff EffectiveSettings) SphereContext {
	return SphereContext{LocationID: l.Location.ID, Industry: eff.Industry.Value, Mode: eff.AppropriateGovernment.Value,
		CentralSphere: eff.CentralSphere.Value, CentralSphereBasis: eff.CentralSphereBasis, MultiStateBranches: eff.MultiStateBranches.Value,
		EstablishmentTypes: eff.EstablishmentTypes.Value}
}

// effLocation is the location Resolve sees: effective types and the per-Act
// government; the Central Ease of Compliance forms follow the wage and
// contract-labour Acts.
func effLocation(loc workforce.Location, eff EffectiveSettings, govs []ActGovernment) workforce.Location {
	el := loc
	el.EstablishmentTypes = eff.EstablishmentTypes.Value
	el.AGByAct = AGMap(govs)
	el.AGByAct["eoc"] = "state"
	for _, a := range layeredEoCActs {
		if el.AGByAct[a] == "central" {
			el.AGByAct["eoc"] = "central"
		}
	}
	return el
}

func copyMap(m map[string]string) map[string]string {
	out := make(map[string]string, len(m))
	for k, v := range m {
		out[k] = v
	}
	return out
}

func copyEff(m map[string]EffStr) map[string]EffStr {
	out := make(map[string]EffStr, len(m))
	for k, v := range m {
		out[k] = v
	}
	return out
}

func otherGov(g *ActGovernment) string {
	if g == nil {
		return ""
	}
	if g.Government == "central" {
		return "state"
	}
	return "central"
}

func engagementLocID(id string, i int) string { return fmt.Sprintf("%s#c%d", id, i) }

func engagementOverrides(locID string, en ContractorEngagement, base []AGOverride) []AGOverride {
	out := make([]AGOverride, 0, len(base)+len(layeredEngagementActs))
	who := en.Name
	if who == "" {
		who = "unnamed contractor"
	}
	for _, a := range layeredEngagementActs {
		out = append(out, AGOverride{ActCode: a, LocationID: locID, Government: en.AppropriateGovernment,
			Reason: fmt.Sprintf("contractor engagement %s: %s", who, firstNonEmpty(en.Basis, "the principal employer's establishment decides it"))})
	}
	return append(out, base...)
}

func anyApplies(rs []LayeredRegister) bool {
	for _, r := range rs {
		if r.Status != "not_applicable" {
			return true
		}
	}
	return false
}

func firstNonEmpty(xs ...string) string {
	for _, x := range xs {
		if strings.TrimSpace(x) != "" {
			return x
		}
	}
	return ""
}

func engagementsOf(l LayeredLocation) []ContractorEngagement {
	out := append([]ContractorEngagement{}, l.Engagements...)
	seen := map[string]bool{}
	for _, e := range out {
		seen[strings.ToLower(e.Name)] = true
	}
	for _, n := range l.Contractors {
		if !seen[strings.ToLower(n)] {
			out = append(out, ContractorEngagement{Name: n})
			seen[strings.ToLower(n)] = true
		}
	}
	return out
}

func (x *layeredCtx) contractorGroup(l LayeredLocation, en ContractorEngagement, regs []LayeredRegister) RegisterGroup {
	n := en.Name
	var title, text string
	switch {
	case en.SelfAsContractor:
		pe := firstNonEmpty(en.PrincipalEmployer, l.Location.PrincipalEmployer, "the principal employer")
		if n == "" {
			n = x.compName
		}
		title = fmt.Sprintf("Contractor: %s (this company) for %s at %s", n, pe, l.Location.Name)
		text = fmt.Sprintf("This company is the contractor for %s here and keeps these registers for its own workers", pe)
	case n == "":
		title = "Contractor: not named at " + l.Location.Name
		text = "Kept by each contractor at the site; no contractor is named on the location yet"
	default:
		title = "Contractor: " + n + " at " + l.Location.Name
		text = "Kept by the contractor " + n + " for its workers at the site"
	}
	if en.AppropriateGovernment != "" {
		text += "; appropriate government for this engagement: " + en.AppropriateGovernment
	}
	cg := RegisterGroup{Level: "contractor", Key: "contractor:" + l.Location.ID + ":" + n, Title: title, LocationID: l.Location.ID,
		LocationName: l.Location.Name, State: l.Location.State, Contractor: n, Counts: map[string]int{}}
	for _, r := range regs {
		r.Why = append(append([]Factor{}, r.Why...), Factor{"level", "info", text, "owner library maintained_by"})
		cg.Registers = append(cg.Registers, r)
	}
	return cg
}

// registersFor evaluates one location (or one contractor engagement at it):
// owner rows, then the formats Resolve chose. withCompany adds formats of
// employer-wide Acts to the company group.
func (x *layeredCtx) registersFor(l LayeredLocation, v *LocationView, company *RegisterGroup, companyIdx map[string]int, withCompany bool) (loc, contr []LayeredRegister) {
	loc, contr = x.locationOwnerRows(l, v)
	apps := append([]workforce.Applicability{}, x.apps[l.Location.ID]...)
	if strings.Contains(l.Location.ID, "#c") {
		// an engagement: the Central/State formats of its own sphere
	} else {
		for _, a := range x.apps[l.Location.ID+"#mw"] {
			if f, ok := x.lib.Get(a.FormatID); ok && containsStr(layeredMWActs, f.ActCode) {
				a.Reason = "Employees under the other government's scheduled employment: " + a.Reason
				apps = append(apps, a)
			}
		}
	}
	x.formatItems(company, companyIdx, &loc, &contr, l, v, apps, withCompany)
	return loc, contr
}

func sortRegisters(rs []LayeredRegister) {
	rank := map[string]int{"applicable": 0, "to_confirm": 1, "format_not_supplied": 2, "superseded": 3, "not_applicable": 4}
	sort.SliceStable(rs, func(i, j int) bool {
		if rank[rs[i].Status] != rank[rs[j].Status] {
			return rank[rs[i].Status] < rank[rs[j].Status]
		}
		if rs[i].ActCode != rs[j].ActCode {
			return rs[i].ActCode < rs[j].ActCode
		}
		return rs[i].Key < rs[j].Key
	})
}

// linkFormats maps library formats to the owner rows they render (HIGH
// matches of the obligation library's matching engine).
func (x *layeredCtx) linkFormats(locs []LayeredLocation) {
	x.fmtToObl = map[string][]string{}
	states := map[string]bool{}
	for _, l := range locs {
		states[normStateKey(l.Location.State)] = true
	}
	ix := rrlib.NewIndex(x.lib.All())
	for _, o := range x.obl.Obligations {
		if o.Kind != "register" || (o.State != "Common" && o.State != "Central" && !states[normStateKey(o.State)]) {
			continue
		}
		cands, st := ix.Match(o, rrlib.DefaultMatch, 3)
		if st != rrlib.StatusHigh {
			continue
		}
		for _, cd := range cands {
			if cd.FormMatch && cd.StateMatch && cd.Score >= rrlib.DefaultMatch.High {
				x.fmtToObl[cd.FormatID] = append(x.fmtToObl[cd.FormatID], o.Key)
			}
		}
	}
}

func (x *layeredCtx) ownerRegister(o rrlib.Obligation, level string) LayeredRegister {
	return LayeredRegister{Key: o.Key, Source: "owner_library", Name: o.Name, FormID: o.FormID, ActCode: ownerActCode(o), Act: o.Act, Jurisdiction: o.State,
		MaintainedBy: o.Fields["maintained_by"], FormatIDs: []string{}, Level: level, Provenance: o.Provenance}
}

func govOf(v *LocationView, act string) *ActGovernment {
	for i := range v.Governments {
		if v.Governments[i].ActCode == act {
			g := v.Governments[i]
			return &g
		}
	}
	return nil
}

// companyGov summarises an Act's government across the locations.
func (x *layeredCtx) companyGov(act string, locs []LayeredLocation) (*ActGovernment, Factor) {
	by := map[string][]string{}
	var first *ActGovernment
	for _, l := range locs {
		g := govOf(x.locViews[l.Location.ID], act)
		if g == nil {
			continue
		}
		if first == nil {
			first = g
		}
		by[g.Government] = append(by[g.Government], l.Location.Name)
	}
	if first == nil {
		return nil, Factor{"appropriate_government", "info", "Appropriate government not decided for this Act in the sphere table; the register is the same in either case", ""}
	}
	if len(by) > 1 {
		return first, Factor{"appropriate_government", "info", fmt.Sprintf("Mixed: Central at %s; State at %s. One company register; inspections follow each location's government",
			strings.Join(by["central"], ", "), strings.Join(by["state"], ", ")), first.Section}
	}
	return first, Factor{"appropriate_government", "info", fmt.Sprintf("%s government at every location: %s", capitalise(first.Government), first.Reason), first.Section}
}

func (x *layeredCtx) companyOwnerRows(g *RegisterGroup, idx map[string]int, locs []LayeredLocation) {
	types := x.company.EstablishmentTypes.Value
	for _, l := range locs {
		for _, t := range x.locViews[l.Location.ID].Effective.EstablishmentTypes.Value {
			if !containsStr(types, t) {
				types = append(append([]string{}, types...), t)
			}
		}
	}
	for _, o := range x.obl.Obligations {
		if o.Kind != "register" || o.State != "Common" {
			continue
		}
		r := x.ownerRegister(o, "company")
		act := r.ActCode
		out, txt := ownerTypeOutcome(o.EstType, types)
		r.Why = append(r.Why, Factor{"establishment_type", out, txt, "owner library establishment_type"})
		io, it := industryOutcome(x.tbl, o.Fields["industry_applicability"], x.company.Industry.Value)
		r.Why = append(r.Why, Factor{"industry", io, it, "owner library industry_applicability; industry " + layeredSourceText[x.company.Industry.Source]})
		r.Why = append(r.Why, thresholdFactor(o.Fields["headcount_threshold"], headcountKind(act, o.EstType, o.Scenario), x.company.Headcount))
		if f, ok := scenarioFactor(o.Scenario); ok {
			r.Why = append(r.Why, f)
		}
		gov, gf := x.companyGov(act, locs)
		r.Government = gov
		r.Why = append(r.Why, gf)
		sup, rf := ownerRegime(act, x.regime)
		r.Why = append(r.Why, rf)
		r.Why = append(r.Why, Factor{"level", "info", "Kept once for the company (state_scope Common, maintained by " + o.Fields["maintained_by"] + ")", "owner library state_scope"})
		r.Status = statusFrom(r.Why)
		if sup != "" && r.Status != "not_applicable" {
			r.Status = sup
		}
		for _, l := range locs {
			r.Locations = append(r.Locations, l.Location.Name)
		}
		idx[r.Key] = len(g.Registers)
		g.Registers = append(g.Registers, r)
	}
}

func scenarioFactor(s string) (Factor, bool) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "accidents":
		return Factor{"scenario", "info", "Entries are made when an accident occurs", "owner library scenario_type"}, true
	case "apprentices":
		return Factor{"scenario", "unknown", "Applies when apprentices are engaged: not recorded", "owner library scenario_type"}, true
	}
	return Factor{}, false
}

func (x *layeredCtx) locationOwnerRows(l LayeredLocation, v *LocationView) (loc, contr []LayeredRegister) {
	st := normStateKey(l.Location.State)
	for _, o := range x.obl.Obligations {
		if o.Kind != "register" {
			continue
		}
		isState := normStateKey(o.State) == st && o.State != "Common" && o.State != "Central"
		isEoC := o.State == "Central" && ownerActCode(o) == "eoc"
		if !isState && !isEoC {
			continue
		}
		level := ownerLevel(o)
		if isEoC {
			level = "location"
		}
		r := x.ownerRegister(o, level)
		act := r.ActCode
		out, txt := ownerTypeOutcome(o.EstType, v.Effective.EstablishmentTypes.Value)
		r.Why = append(r.Why, Factor{"establishment_type", out, txt + " (" + layeredSourceText[v.Effective.EstablishmentTypes.Source] + ")", "owner library establishment_type"})
		io, it := industryOutcome(x.tbl, o.Fields["industry_applicability"], v.Effective.Industry.Value)
		r.Why = append(r.Why, Factor{"industry", io, it, "owner library industry_applicability; industry " + layeredSourceText[v.Effective.Industry.Source]})
		r.Why = append(r.Why, thresholdFactor(o.Fields["headcount_threshold"], headcountKind(act, o.EstType, o.Scenario), v.Effective.Headcount))
		r.Why = append(r.Why, x.locationGovFactor(&r, act, isEoC, v))
		if f, ok := x.principalFactor(o, l); ok {
			r.Why = append(r.Why, f)
		}
		sup, rf := ownerRegime(act, x.regime)
		r.Why = append(r.Why, rf)
		r.Status = statusFrom(r.Why)
		if sup != "" && r.Status != "not_applicable" {
			r.Status = sup
		}
		if level == "contractor" {
			contr = append(contr, r)
			continue
		}
		r.Why = append(r.Why, Factor{"level", "info", "Kept at this location (maintained by " + o.Fields["maintained_by"] + ")", "owner library maintained_by"})
		loc = append(loc, r)
	}
	return loc, contr
}

// principalFactor: at a site where another company is the principal
// employer, the principal employer's own registers are not this company's.
func (x *layeredCtx) principalFactor(o rrlib.Obligation, l LayeredLocation) (Factor, bool) {
	pe := strings.TrimSpace(l.Location.PrincipalEmployer)
	if !strings.EqualFold(strings.TrimSpace(o.Fields["maintained_by"]), "PE") || pe == "" || strings.EqualFold(pe, x.compName) {
		return Factor{}, false
	}
	return Factor{"level", "not_met", "Kept by the principal employer " + pe + ", not by this company", "owner library maintained_by"}, true
}

// locationGovFactor: a State row applies when the State is the Act's
// appropriate government at the location; a Central EoC row when the
// Central Government is for any of the Acts the EoC forms replace.
func (x *layeredCtx) locationGovFactor(r *LayeredRegister, act string, eoc bool, v *LocationView) Factor {
	if eoc {
		var central []string
		for _, a := range layeredEoCActs {
			if g := govOf(v, a); g != nil && g.Government == "central" {
				central = append(central, strings.ToUpper(a))
			}
		}
		if len(central) == 0 {
			return Factor{"appropriate_government", "not_met", "Ease of Compliance forms are Central rules; the State is the appropriate government for the wage and contract-labour Acts here", "sphere.v1.json"}
		}
		return Factor{"appropriate_government", "met", "Central Government for " + strings.Join(central, ", ") + " at this location: Central Ease of Compliance forms (2017)", "sphere.v1.json"}
	}
	g := govOf(v, act)
	if g == nil {
		return Factor{"appropriate_government", "info", "Act not in the sphere table: State rows apply as listed", ""}
	}
	r.Government = g
	if act == "mw" && v.mwSplit != nil && len(v.Employees) > 0 {
		st := v.mwSplit["state"]
		if len(st) == 0 {
			return Factor{"appropriate_government", "not_met", fmt.Sprintf("Every employee here is under a Central scheduled employment for minimum wages (%d employees)", len(v.Employees)), "employee mw_appropriate_government"}
		}
		return Factor{"appropriate_government", "met", fmt.Sprintf("State scheduled employment for %d of %d employees (%s): State registers list them", len(st), len(v.Employees), strings.Join(st, ", ")), "employee mw_appropriate_government"}
	}
	if g.Government == "central" {
		return Factor{"appropriate_government", "not_met", "Central Government is the appropriate government for this Act here (" + g.Reason + "): the Central rules' registers apply instead", g.Section}
	}
	return Factor{"appropriate_government", "met", "State rules (" + g.Reason + ")", g.Section}
}

// formatLevel places a format that renders no owner row.
func formatLevel(f workforce.FormatEntry) string {
	t := strings.ToLower(f.Title)
	switch {
	case layeredCompanyActs[f.ActCode]:
		return "company"
	case (f.ActCode == "clra" || f.ActCode == "ismw") && !strings.Contains(t, "register of contractors"):
		return "contractor"
	case f.ActCode == "code_oshwc" && len(f.EstTypes) == 1 && f.EstTypes[0] == "contractor_site":
		return "contractor"
	}
	return "location"
}

// representative returns an owner row of the same Act for the State (or
// Common), whose industry and threshold columns the format inherits.
func (x *layeredCtx) representative(act, state string) *rrlib.Obligation {
	k := act + "|" + normStateKey(state)
	if r, ok := x.repRow[k]; ok {
		return r
	}
	var found *rrlib.Obligation
	for i := range x.obl.Obligations {
		o := &x.obl.Obligations[i]
		if o.Kind != "register" || ownerActCode(*o) != act {
			continue
		}
		if normStateKey(o.State) == normStateKey(state) {
			found = o
			break
		}
		if o.State == "Common" && found == nil {
			found = o
		}
	}
	x.repRow[k] = found
	return found
}

func addFormat(r *LayeredRegister, f workforce.FormatEntry, a workforce.Applicability) {
	if containsStr(r.FormatIDs, f.ID) {
		return
	}
	r.FormatIDs = append(r.FormatIDs, f.ID)
	r.Why = append(r.Why, Factor{"format", "info", fmt.Sprintf("Library format %s %s (%s): %s", f.State, f.FormCode, f.ID, a.Reason), "format library (Resolve)"})
}

// formatItems places Resolve's formats: on the owner row they render when
// linked, otherwise as their own register at the Act's level.
func (x *layeredCtx) formatItems(company *RegisterGroup, companyIdx map[string]int, loc, contr *[]LayeredRegister, l LayeredLocation, v *LocationView, apps []workforce.Applicability, withCompany bool) {
	attach := func(rs []LayeredRegister, keys []string, f workforce.FormatEntry, a workforce.Applicability) bool {
		hit := false
		for i := range rs {
			if containsStr(keys, rs[i].Key) {
				addFormat(&rs[i], f, a)
				hit = true
			}
		}
		return hit
	}
	for _, a := range apps {
		if a.State == "not_applicable" {
			continue
		}
		if strings.HasPrefix(a.FormatID, "format_not_supplied:") {
			parts := strings.SplitN(a.FormatID, ":", 3)
			if len(parts) < 3 {
				continue
			}
			r := LayeredRegister{Key: a.FormatID, Source: "format_library", Name: "Format not in the library: " + parts[1], ActCode: parts[1], Jurisdiction: parts[2],
				FormatIDs: []string{}, Status: "format_not_supplied", Level: "location", Provenance: "format library",
				Why: []Factor{{"format", "unknown", a.Reason, "format library (Resolve)"}}, Government: govOf(v, parts[1])}
			if parts[1] == "clra" || parts[1] == "ismw" {
				r.Level = "contractor"
				*contr = append(*contr, r)
			} else if withCompany || r.Level != "company" {
				*loc = append(*loc, r)
			}
			continue
		}
		f, ok := x.lib.Get(a.FormatID)
		if !ok {
			continue
		}
		keys := x.fmtToObl[f.ID]
		if len(keys) > 0 {
			hit := attach(*loc, keys, f, a)
			hit = attach(*contr, keys, f, a) || hit
			if withCompany && company != nil {
				hit = attach(company.Registers, keys, f, a) || hit
			}
			if hit {
				continue
			}
		}
		level := formatLevel(f)
		if level == "company" && (!withCompany || company == nil) {
			continue
		}
		if level == "company" {
			if i, ok := companyIdx[f.ID]; ok {
				r := &company.Registers[i]
				if !containsStr(r.Locations, l.Location.Name) {
					r.Locations = append(r.Locations, l.Location.Name)
				}
				continue
			}
		}
		r := x.formatRegister(f, a, level, l, v)
		switch level {
		case "company":
			companyIdx[f.ID] = len(company.Registers)
			company.Registers = append(company.Registers, r)
		case "contractor":
			*contr = append(*contr, r)
		default:
			r.Why = append(r.Why, Factor{"level", "info", "Kept at this location", "format library"})
			*loc = append(*loc, r)
		}
	}
}

func (x *layeredCtx) formatRegister(f workforce.FormatEntry, a workforce.Applicability, level string, l LayeredLocation, v *LocationView) LayeredRegister {
	r := LayeredRegister{Key: f.ID, Source: "format_library", Name: f.Title, FormID: f.FormCode, ActCode: f.ActCode, Act: f.Act, Jurisdiction: f.State,
		FormatIDs: []string{f.ID}, Level: level, Provenance: f.Source.Origin, Government: govOf(v, f.ActCode)}
	r.Why = append(r.Why, Factor{"format", "met", a.Reason, "format library (Resolve)"})
	hc, ind, src := v.Effective.Headcount, v.Effective.Industry.Value, layeredSourceText[v.Effective.Industry.Source]
	if level == "company" {
		hc, ind, src = x.company.Headcount, x.company.Industry.Value, layeredSourceText[x.company.Industry.Source]
		r.Locations = []string{l.Location.Name}
	}
	if codeActs[f.ActCode] {
		r.Why = append(r.Why, Factor{"threshold", "info", "Labour Code thresholds are not in the owner library: not applied", ""})
	} else if o := x.representative(f.ActCode, l.Location.State); o != nil {
		io, it := industryOutcome(x.tbl, o.Fields["industry_applicability"], ind)
		r.Why = append(r.Why, Factor{"industry", io, it, "owner library industry_applicability (" + o.Key + "); industry " + src})
		r.Why = append(r.Why, thresholdFactor(o.Fields["headcount_threshold"], headcountKind(f.ActCode, o.EstType, o.Scenario), hc))
	}
	if r.Government != nil {
		r.Why = append(r.Why, Factor{"appropriate_government", "info", capitalise(r.Government.Government) + " rules: " + r.Government.Reason, r.Government.Section})
	}
	r.Status = statusFrom(r.Why)
	if a.State == "insufficient_evidence" && r.Status == "applicable" {
		r.Status = "to_confirm"
	}
	return r
}

func capitalise(s string) string {
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}
