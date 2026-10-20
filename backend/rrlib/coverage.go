// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package rrlib

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"interim-registers/workforce"
)

// State coverage: every register obligation of REGISTER_MASTER is resolved
// to a printable format by deterministic rules, each recorded with its method,
// or reported as needing review or as missing (with what was tried). The
// matcher scores (Index.Match) stay what the resolver queue shows; coverage
// adds the act check the matcher lacks and the jurisdiction rules of
// jurisdictions.v1.json.

//go:embed jurisdictions.v1.json
var jurisdictionsJSON []byte

// Coverage statuses, from best to worst.
const (
	CovReady         = "printable_ready"        // own-jurisdiction official or owner-supplied layout with data bindings
	CovFallback      = "central_form_fallback"  // another jurisdiction's form under a recorded rule (pending legal review)
	CovOwnerTemplate = "owner_generic_template" // the owner's generic v3 layout; printable, not an official specimen
	CovUnbound       = "linked_not_printable"   // linked layout has no bound column, or cannot be planned on a page
	CovReview        = "review_needed"
	CovMissing       = "missing"
)

// Resolution methods.
const (
	MethodSameJurisdiction = "form_act_jurisdiction_unique"     // one format with the same jurisdiction, Act and form number
	MethodPreferred        = "form_act_jurisdiction_preferred"  // several; the Karma pack's preferred flag picks one
	MethodTitle            = "form_act_jurisdiction_best_title" // several; one title is strictly closest to the register name
	MethodEoC              = "form_act_jurisdiction_eoc"        // several; the EoC 2017 form replaces the old Central Rules form
	MethodNoForm           = "act_jurisdiction_unique"          // no form number in the obligation; one format for the Act
	MethodRule             = "jurisdiction_rule"                // via a jurisdictions.v1.json rule
	MethodOwnerTemplate    = "owner_template_v3"
)

// Source is one document a jurisdiction rule relies on.
type JurisdictionSource struct {
	Title     string `json:"title"`
	URL       string `json:"url"`
	Publisher string `json:"publisher"`
	Retrieved string `json:"retrieved"`
	SHA256    string `json:"sha256"`
}

// JurisdictionRule lets a jurisdiction use another jurisdiction's forms for some Acts.
type JurisdictionRule struct {
	ID            string   `json:"id"`
	Kind          string   `json:"kind"` // central_fallback | adopted_state_rules
	Jurisdictions []string `json:"jurisdictions"`
	Acts          []string `json:"acts"`
	UseState      string   `json:"use_state"`
	Basis         string   `json:"basis"`
	Sources       []string `json:"sources"`
}

// Blocked records why no form could be obtained and what was tried.
type Blocked struct {
	Jurisdictions []string `json:"jurisdictions"`
	Acts          []string `json:"acts"`
	Reason        string   `json:"reason"`
	Tried         []string `json:"tried"`
	Sources       []string `json:"sources"`
}

// Jurisdictions is the parsed jurisdictions.v1.json.
type Jurisdictions struct {
	Schema  string                        `json:"schema"`
	Note    string                        `json:"note"`
	Sources map[string]JurisdictionSource `json:"sources"`
	Rules   []JurisdictionRule            `json:"rules"`
	Blocked []Blocked                     `json:"blocked"`
}

// LoadJurisdictions parses the embedded rules and checks every cited source exists.
func LoadJurisdictions() (*Jurisdictions, error) {
	var j Jurisdictions
	if err := json.Unmarshal(jurisdictionsJSON, &j); err != nil {
		return nil, fmt.Errorf("rrlib: jurisdictions: %w", err)
	}
	for _, r := range j.Rules {
		for _, s := range r.Sources {
			if _, ok := j.Sources[s]; !ok {
				return nil, fmt.Errorf("rrlib: rule %s cites unknown source %s", r.ID, s)
			}
		}
	}
	for _, b := range j.Blocked {
		for _, s := range b.Sources {
			if _, ok := j.Sources[s]; !ok {
				return nil, fmt.Errorf("rrlib: blocked entry cites unknown source %s", s)
			}
		}
	}
	return &j, nil
}

func (j *Jurisdictions) rule(state, act string) *JurisdictionRule {
	for i, r := range j.Rules {
		if containsNorm(r.Jurisdictions, state) && contains(r.Acts, act) {
			return &j.Rules[i]
		}
	}
	return nil
}

func (j *Jurisdictions) blocked(state, act string) *Blocked {
	for i, b := range j.Blocked {
		if containsNorm(b.Jurisdictions, state) && contains(b.Acts, act) {
			return &j.Blocked[i]
		}
	}
	return nil
}

func contains(xs []string, x string) bool {
	for _, y := range xs {
		if y == x {
			return true
		}
	}
	return false
}

func containsNorm(xs []string, st string) bool {
	for _, y := range xs {
		if normState(y) == normState(st) {
			return true
		}
	}
	return false
}

// CoverageItem is the resolution of one register obligation.
type CoverageItem struct {
	Key           string   `json:"key"`
	State         string   `json:"state"`
	Act           string   `json:"act"`
	ActCode       string   `json:"act_code"`
	FormID        string   `json:"form_id"`
	Name          string   `json:"name"`
	AG            string   `json:"appropriate_government"`
	MatcherStatus string   `json:"matcher_status"` // Index.Match status (resolver queue)
	MatcherFormat string   `json:"matcher_format,omitempty"`
	MatcherWrong  bool     `json:"matcher_act_mismatch,omitempty"` // matcher HIGH on a format of another Act
	Status        string   `json:"status"`
	Method        string   `json:"method,omitempty"`
	FormatID      string   `json:"format_id,omitempty"`
	FormatState   string   `json:"format_state,omitempty"`
	FormatOrigin  string   `json:"format_origin,omitempty"`
	BoundColumns  int      `json:"bound_columns"`
	Columns       int      `json:"columns"`
	RuleID        string   `json:"rule_id,omitempty"`
	CentralSphere string   `json:"central_sphere_format,omitempty"` // Central form for central-sphere establishments (AG Central/Both)
	Candidates    []string `json:"candidates,omitempty"`
	Note          string   `json:"note,omitempty"`
}

// CoverageTotals counts items by status.
type CoverageTotals struct {
	Obligations   int `json:"obligations"`
	Ready         int `json:"printable_ready"`
	Fallback      int `json:"central_form_fallback"`
	OwnerTemplate int `json:"owner_generic_template"`
	Unbound       int `json:"linked_not_printable"`
	Review        int `json:"review_needed"`
	Missing       int `json:"missing"`
	MatcherWrong  int `json:"matcher_act_mismatch"`
}

func (t *CoverageTotals) add(it CoverageItem) {
	t.Obligations++
	switch it.Status {
	case CovReady:
		t.Ready++
	case CovFallback:
		t.Fallback++
	case CovOwnerTemplate:
		t.OwnerTemplate++
	case CovUnbound:
		t.Unbound++
	case CovReview:
		t.Review++
	default:
		t.Missing++
	}
	if it.MatcherWrong {
		t.MatcherWrong++
	}
}

// Coverage is the report written to coverage.v1.json.
type Coverage struct {
	Schema    string                        `json:"schema"`
	Note      string                        `json:"note"`
	Source    Source                        `json:"source"`
	Formats   int                           `json:"formats_considered"`
	Totals    CoverageTotals                `json:"totals"`
	ByState   map[string]*CoverageTotals    `json:"by_state"`
	Baseline  CoverageTotals                `json:"baseline_matcher"` // matcher HIGH = linked, before coverage rules
	Rules     []JurisdictionRule            `json:"rules"`
	Blocked   []Blocked                     `json:"blocked"`
	Citations map[string]JurisdictionSource `json:"sources"`
	Items     []CoverageItem                `json:"items"`
}

// CoverageSchema is the schema of coverage.v1.json.
const CoverageSchema = "records-state-coverage-v1"

func boundColumns(e workforce.FormatEntry) int {
	n := 0
	for _, c := range e.Columns {
		if c.Binding != "" && c.Binding != "calc.serial" && c.Binding != "blank_by_design" {
			n++
		}
	}
	if len(e.Columns) == 0 { // cards: the bound header lines carry the data
		for _, h := range e.HeaderFields {
			if h.Binding != "" {
				n++
			}
		}
	}
	return n
}

// formParts splits an owner form id into normalised alternatives and marks
// the EoC 2017 ones ("EoC Form A / Form XIII" → a (EoC), xiii).
func formParts(id string) (all []string, eoc map[string]bool) {
	eoc = map[string]bool{}
	for _, part := range strings.Split(id, "/") {
		ids := FormIDs(part)
		for _, x := range ids {
			all = append(all, x)
			if strings.Contains(strings.ToLower(part), "eoc") {
				eoc[x] = true
			}
		}
	}
	return all, eoc
}

// covFormat is a format with its normalised state, form ids and title words.
type covFormat struct {
	e     workforce.FormatEntry
	state string
	forms []string
	words map[string]bool
}

type covCand struct {
	e     workforce.FormatEntry
	eoc   bool
	act   bool // the format's Act is the obligation's own (not the combined EoC Act)
	parts int  // how many of the obligation's form alternatives the format's form code names
	title float64
}

// PrintCheck reports why a layout cannot be printed ("" when it can). The
// renderer's dry run (statutory.Inspect) is the check used for the report.
type PrintCheck func(workforce.FormatEntry) string

// Resolve computes the coverage of every register obligation in l against formats.
func Resolve(l *Library, formats []workforce.FormatEntry, j *Jurisdictions) *Coverage {
	return ResolveWith(l, formats, j, nil)
}

// ResolveWith is Resolve with a printability check applied to every linked layout.
func ResolveWith(l *Library, formats []workforce.FormatEntry, j *Jurisdictions, check PrintCheck) *Coverage {
	ix := NewIndex(formats)
	var before []workforce.FormatEntry
	for _, e := range formats {
		if e.Source.Origin != "owner_template_v3" && e.Source.Origin != "researched_official" {
			before = append(before, e)
		}
	}
	bix := NewIndex(before)
	byForm := map[string][]covFormat{}
	for _, e := range formats {
		if e.Regime == "labour_code" || e.Kind == "return" || e.Kind == "notice" {
			continue // old-law register obligations are met by old-law layouts only (D-015)
		}
		byForm[e.ActCode] = append(byForm[e.ActCode], covFormat{e: e, state: normState(e.State), forms: FormIDs(e.FormCode), words: words(e.Title)})
	}
	cov := &Coverage{Schema: CoverageSchema, Source: l.Source, Formats: len(formats), ByState: map[string]*CoverageTotals{},
		Rules: j.Rules, Blocked: j.Blocked, Citations: j.Sources,
		Note: "Each REGISTER_MASTER obligation resolved to a printable format by the rules in rrlib/coverage.go. printable_ready: own-jurisdiction layout with data bindings; central_form_fallback: another jurisdiction's form under a recorded rule, pending legal review; owner_generic_template: the owner's generic layout, not an official specimen. Nothing here is legal verification."}
	for _, o := range l.Obligations {
		if o.Kind != "register" {
			continue
		}
		it := resolveOne(o, ix, byForm, j, check)
		cov.Items = append(cov.Items, it)
		cov.Totals.add(it)
		st := o.State
		if cov.ByState[st] == nil {
			cov.ByState[st] = &CoverageTotals{}
		}
		cov.ByState[st].add(it)
		// Baseline: the matcher alone over the catalogue without the layouts added for coverage.
		bc, bst := bix.Match(o, DefaultMatch, 1)
		b := CoverageItem{Status: CovReview, MatcherWrong: bst == StatusHigh && !bc[0].ActMatch}
		switch bst {
		case StatusHigh:
			b.Status = CovReady
		case StatusNotFound:
			b.Status = CovMissing
		}
		cov.Baseline.add(b)
	}
	return cov
}

func resolveOne(o Obligation, ix *Index, byForm map[string][]covFormat, j *Jurisdictions, check PrintCheck) CoverageItem {
	it := CoverageItem{Key: o.Key, State: o.State, Act: o.Act, ActCode: o.ActCode, FormID: o.FormID, Name: o.Name, AG: o.AG}
	cands, st := ix.Match(o, DefaultMatch, 5)
	it.MatcherStatus = st
	if st == StatusHigh {
		it.MatcherFormat = cands[0].FormatID
		it.MatcherWrong = !cands[0].ActMatch
	}
	forms, eoc := formParts(o.FormID)
	ow := words(o.Name)
	pool := func(state string, origin func(string) bool) []covCand {
		var out []covCand
		for i, code := range []string{o.ActCode, "eoc"} {
			if code == "" || i == 1 && o.ActCode == "eoc" {
				continue
			}
			ns := normState(state)
			for _, x := range byForm[code] {
				e := x.e
				if x.state != ns || !origin(e.Source.Origin) {
					continue
				}
				c := covCand{e: e, act: code == o.ActCode, title: jaccard(ow, x.words)}
				fm := false
				for _, f := range x.forms {
					for _, x := range forms {
						if f == x {
							fm = true
							c.parts++
							c.eoc = c.eoc || eoc[x]
						}
					}
				}
				// An EoC-Act format answers only the obligation's EoC alternative.
				if code == "eoc" && o.ActCode != "eoc" && !c.eoc {
					continue
				}
				if len(forms) > 0 && !fm {
					continue
				}
				out = append(out, c)
			}
		}
		return out
	}
	official := func(org string) bool { return org != "owner_template_v3" }
	ownerTpl := func(org string) bool { return org == "owner_template_v3" }
	link := func(c covCand, status, method string) {
		it.FormatID, it.FormatState, it.FormatOrigin = c.e.ID, c.e.State, c.e.Source.Origin
		it.BoundColumns, it.Columns = boundColumns(c.e), len(c.e.Columns)
		it.Status, it.Method = status, method
		if it.BoundColumns == 0 && status != CovFallback {
			it.Status = CovUnbound
			it.Note = "linked layout has no bound data column (PG-17)"
		} else if check != nil {
			if why := check(c.e); why != "" {
				it.Status, it.Note = CovUnbound, "linked layout cannot be printed: "+why
			}
		}
	}
	if o.AG == "Central" || o.AG == "Both" {
		if p := pool("Central", official); len(p) > 0 {
			if c, _, ok := pickOne(p, len(forms) > 0, true); ok {
				it.CentralSphere = c.e.ID
			}
		}
	}
	// 1. Own jurisdiction.
	if p := pool(o.State, official); len(p) > 0 {
		if c, m, ok := pickOne(p, len(forms) > 0, normState(o.State) == "central"); ok {
			link(c, CovReady, m)
			return it
		}
		it.Status, it.Candidates = CovReview, candIDs(p)
		it.Note = "several layouts of this jurisdiction match the Act and form number; none is preferred"
		return it
	}
	// 2. A recorded jurisdiction rule.
	if r := j.rule(o.State, o.ActCode); r != nil {
		p := pool(r.UseState, official)
		if c, m, ok := pickOne(p, len(forms) > 0, r.UseState == "Central"); ok {
			link(c, CovFallback, MethodRule+":"+r.ID+" ("+m+")")
			it.RuleID = r.ID
			if it.BoundColumns == 0 {
				it.Status, it.Note = CovUnbound, "fallback layout has no bound data column (PG-17)"
			}
			if it.Status == CovUnbound {
				it.Method += "; " + string(CovFallback)
			}
			return it
		}
		it.RuleID = r.ID
		it.Note = fmt.Sprintf("rule %s points to %s, which has no single matching layout", r.ID, r.UseState)
	}
	// 3. The owner's generic template for the jurisdiction.
	if p := pool(o.State, ownerTpl); len(p) > 0 {
		if c, _, ok := pickOne(p, len(forms) > 0, false); ok {
			link(c, CovOwnerTemplate, MethodOwnerTemplate)
			if b := j.blocked(o.State, o.ActCode); b != nil {
				it.Note = strings.TrimPrefix(it.Note+"; official form text not obtained: "+b.Reason, "; ")
			}
			return it
		}
	}
	// 4. Nothing printable.
	var other []covCand
	for _, code := range []string{o.ActCode} {
		for _, x := range byForm[code] {
			if official(x.e.Source.Origin) {
				for _, f := range x.forms {
					if contains(forms, f) {
						other = append(other, covCand{e: x.e})
						break
					}
				}
			}
		}
	}
	if b := j.blocked(o.State, o.ActCode); b != nil {
		it.Status, it.Note = CovMissing, "blocked — form text not obtainable: "+b.Reason+" Tried: "+strings.Join(b.Tried, "; ")
	} else if len(other) > 0 {
		it.Status, it.Candidates = CovReview, candIDs(other)
		if it.Note == "" {
			it.Note = "the form number exists only for other jurisdictions; this jurisdiction's rules were not checked"
		}
	} else {
		it.Status = CovMissing
		if it.Note == "" {
			it.Note = "no layout for this Act and form number in the library"
		}
	}
	return it
}

// pickOne chooses one candidate deterministically or reports ambiguity.
func pickOne(p []covCand, hasForm, preferEoC bool) (covCand, string, bool) {
	if len(p) == 0 {
		return covCand{}, "", false
	}
	method := MethodSameJurisdiction
	if !hasForm {
		method = MethodNoForm
	}
	if len(p) == 1 {
		return p[0], method, true
	}
	if preferEoC {
		var e []covCand
		for _, c := range p {
			if c.eoc {
				e = append(e, c)
			}
		}
		if len(e) == 1 {
			return e[0], MethodEoC, true
		}
		if len(e) > 1 {
			p = e
		}
	}
	// A format naming both alternatives ("EoC Form B / Form XVII") is closer
	// than one sharing only the combined EoC letter.
	best, nb := 0, 0
	for _, c := range p {
		if c.parts > best {
			best, nb = c.parts, 0
		}
		if c.parts == best {
			nb++
		}
	}
	if best > 1 {
		var top []covCand
		for _, c := range p {
			if c.parts == best {
				top = append(top, c)
			}
		}
		if nb == 1 {
			return top[0], method, true
		}
		p = top
	}
	var own []covCand
	for _, c := range p {
		if c.act {
			own = append(own, c)
		}
	}
	if len(own) == 1 {
		return own[0], method, true
	}
	if len(own) > 1 {
		p = own
	}
	var pref []covCand
	for _, c := range p {
		if c.e.Preferred != nil && *c.e.Preferred {
			pref = append(pref, c)
		}
	}
	if len(pref) == 1 {
		return pref[0], MethodPreferred, true
	}
	if len(pref) > 1 {
		p = pref
	}
	s := append([]covCand(nil), p...)
	sort.SliceStable(s, func(a, b int) bool { return s[a].title > s[b].title })
	if s[0].title > 0 && s[0].title > s[1].title {
		return s[0], MethodTitle, true
	}
	return covCand{}, "", false
}

func candIDs(p []covCand) []string {
	var out []string
	for _, c := range p {
		out = append(out, c.e.ID)
	}
	sort.Strings(out)
	if len(out) > 5 {
		out = out[:5]
	}
	return out
}
