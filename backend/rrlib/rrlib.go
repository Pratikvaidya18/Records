// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

// Package rrlib is the master obligation library (owner sitemap ADM-LIB-01):
// the owner's register and return obligations, applicability matrix, state
// Act coverage, recognition schema and template inventory, encoded from
// "Registers Returns Engine Complete Repository.xlsx" by
// tools/owner_rr/build_obligations.py (provenance owner_supplied_unverified,
// source sha256 recorded). It also holds the template matching engine that
// links each obligation to a format in the Records library.
package rrlib

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"regexp"
	"sort"
	"strings"
	"sync"

	"interim-registers/workforce"
)

//go:embed obligations.v1.json
var obligationsJSON []byte

// Schema of the encoded document.
const Schema = "records-obligation-library-v1"

type Source struct {
	File   string `json:"file"`
	SHA256 string `json:"sha256"`
	Status string `json:"status"`
	Note   string `json:"note"`
}

type sheet struct {
	Sheet   string              `json:"sheet"`
	Columns []string            `json:"columns"`
	Rows    []map[string]string `json:"rows"`
}

type doc struct {
	Schema        string `json:"schema"`
	Source        Source `json:"source"`
	Registers     sheet  `json:"registers"`
	Returns       sheet  `json:"returns"`
	Applicability sheet  `json:"applicability"`
	Coverage      sheet  `json:"coverage"`
	Recognition   sheet  `json:"recognition"`
	Templates     sheet  `json:"templates"`
}

// Obligation is one register or return obligation. Fields keeps every
// owner column verbatim (text); the typed fields are the ones the screens
// filter and match on.
type Obligation struct {
	Key        string            `json:"key"`
	Kind       string            `json:"kind"` // register | return
	Name       string            `json:"name"`
	FormID     string            `json:"form_id"`
	Act        string            `json:"act"`
	ActCode    string            `json:"act_code"`
	State      string            `json:"state"` // Common | Central | state name
	Frequency  string            `json:"frequency"`
	AG         string            `json:"appropriate_government"`
	EstType    string            `json:"establishment_type"`
	Scenario   string            `json:"scenario"`
	AutoGen    string            `json:"auto_generation"`
	Fields     map[string]string `json:"fields"`
	SourceRow  int               `json:"source_row"` // spreadsheet row in the owner sheet
	SourceTab  string            `json:"source_sheet"`
	OwnerTpl   string            `json:"owner_template_status"` // the owner's template_status column (Y/N), as supplied
	Provenance string            `json:"provenance"`
}

// Asset is one owner template file listed in TEMPLATE_INVENTORY (or
// ingested from a ZIP by the platform).
type Asset struct {
	ID       string `json:"asset_id"`
	Path     string `json:"zip_path"`
	FileName string `json:"file_name"`
	State    string `json:"inferred_state"`
	Act      string `json:"inferred_act"`
	FormID   string `json:"inferred_form_id"`
	FileType string `json:"file_type"`
	Columns  string `json:"column_count,omitempty"`
	Keywords string `json:"recognition_keywords,omitempty"`
	Origin   string `json:"origin"` // inventory | zip
	Status   string `json:"status"` // active | retired
}

// Library is the loaded obligation library (immutable).
type Library struct {
	Source        Source
	Obligations   []Obligation
	byKey         map[string]int
	Assets        []Asset
	Applicability []map[string]string
	Coverage      []map[string]string
	Recognition   []map[string]string
	CoverageCols  []string
}

var (
	loadOnce sync.Once
	loaded   *Library
	loadErr  error
)

// Load parses the embedded library once.
func Load() (*Library, error) {
	loadOnce.Do(func() { loaded, loadErr = parse(obligationsJSON) })
	return loaded, loadErr
}

func parse(b []byte) (*Library, error) {
	var d doc
	if err := json.Unmarshal(b, &d); err != nil {
		return nil, fmt.Errorf("rrlib: %w", err)
	}
	if d.Schema != Schema || d.Source.SHA256 == "" {
		return nil, fmt.Errorf("rrlib: schema %q or source hash missing", d.Schema)
	}
	l := &Library{Source: d.Source, byKey: map[string]int{}, Applicability: d.Applicability.Rows, Coverage: d.Coverage.Rows,
		Recognition: d.Recognition.Rows, CoverageCols: d.Coverage.Columns}
	add := func(o Obligation) error {
		if o.Key == "" {
			return fmt.Errorf("rrlib: %s row %d has no key", o.SourceTab, o.SourceRow)
		}
		if _, dup := l.byKey[o.Key]; dup {
			return fmt.Errorf("rrlib: duplicate key %q", o.Key)
		}
		l.byKey[o.Key] = len(l.Obligations)
		l.Obligations = append(l.Obligations, o)
		return nil
	}
	for i, r := range d.Registers.Rows {
		o := Obligation{Key: r["register_key"], Kind: "register", Name: r["register_name"], FormID: r["form_id"], Act: r["applicable_act"],
			State: r["state_scope"], Frequency: r["frequency"], AG: r["appropriate_government"], EstType: r["establishment_type"],
			Scenario: r["scenario_type"], AutoGen: r["auto_generation"], Fields: r, SourceRow: i + 2, SourceTab: d.Registers.Sheet,
			OwnerTpl: r["template_status"], Provenance: d.Source.Status}
		o.ActCode = ActCode(o.Act)
		if err := add(o); err != nil {
			return nil, err
		}
	}
	for i, r := range d.Returns.Rows {
		o := Obligation{Key: "return|" + r["return_key"], Kind: "return", Name: r["return_name"], FormID: r["form_id"], Act: r["applicable_act"],
			State: r["state_scope"], Frequency: r["filing_frequency"], EstType: r["establishment_type"], AutoGen: r["auto_generation"],
			Fields: r, SourceRow: i + 2, SourceTab: d.Returns.Sheet, Provenance: d.Source.Status}
		o.ActCode = ActCode(o.Act)
		if r["return_key"] == "" {
			o.Key = ""
		}
		if err := add(o); err != nil {
			return nil, err
		}
	}
	for i, r := range d.Templates.Rows {
		ft := strings.TrimPrefix(strings.ToLower(pathExt(r["filename"])), ".")
		l.Assets = append(l.Assets, Asset{ID: fmt.Sprintf("inv-%04d", i+1), Path: r["file_path"], FileName: r["filename"], State: r["state"],
			Act: r["act_category"], FormID: r["form_id"], FileType: ft, Columns: r["column_count"], Keywords: r["recognition_keywords"],
			Origin: "inventory", Status: "active"})
	}
	return l, nil
}

func pathExt(p string) string {
	if i := strings.LastIndexByte(p, '.'); i >= 0 {
		return p[i:]
	}
	return ""
}

// Get returns the obligation with key.
func (l *Library) Get(key string) (Obligation, bool) {
	i, ok := l.byKey[key]
	if !ok {
		return Obligation{}, false
	}
	return l.Obligations[i], true
}

// ---------- normalisation ----------

var actRules = []struct {
	re   *regexp.Regexp
	code string
}{
	// Matched before the Codes' "osh" pattern, which "POSH" would otherwise hit.
	{regexp.MustCompile(`\bposh\b|sexual harassment`), "posh"},
	{regexp.MustCompile(`ease of compliance`), "eoc"},
	{regexp.MustCompile(`child labour|child and adolescent`), "clpra"},
	{regexp.MustCompile(`employment exchange`), "eecnv"},
	{regexp.MustCompile(`contract labour|clra`), "clra"},
	{regexp.MustCompile(`inter.?state|ismw|migrant`), "ismw"},
	{regexp.MustCompile(`building|bocw|construction`), "bocw"},
	{regexp.MustCompile(`minimum wages`), "mw"},
	{regexp.MustCompile(`payment of wages`), "pow"},
	{regexp.MustCompile(`payment of bonus|bonus`), "bonus"},
	{regexp.MustCompile(`gratuity`), "pg"},
	{regexp.MustCompile(`maternity`), "mb"},
	{regexp.MustCompile(`equal remuneration`), "er"},
	{regexp.MustCompile(`shops?|commercial establishment|s&e`), "se"},
	{regexp.MustCompile(`factor`), "factories"},
	{regexp.MustCompile(`provident|epf`), "pf"},
	{regexp.MustCompile(`state insurance|\besi`), "esi"},
	{regexp.MustCompile(`professional tax|\bpt\b|profession`), "pt"},
	{regexp.MustCompile(`welfare fund|\blwf`), "lwf"},
	{regexp.MustCompile(`standing orders|ie\(so\)`), "iesoa"},
	{regexp.MustCompile(`code on wages`), "code_wages"},
	{regexp.MustCompile(`social security`), "code_ss"},
	{regexp.MustCompile(`occupational safety|osh`), "code_oshwc"},
	{regexp.MustCompile(`industrial relations`), "code_ir"},
	{regexp.MustCompile(`employees.? compensation|workmen.?s compensation`), "ec"},
	{regexp.MustCompile(`apprentice`), "apprentices"},
}

// ActCode maps an owner act name (or act category) to a Records act code ("" if unknown).
func ActCode(act string) string {
	a := strings.ToLower(act)
	for _, r := range actRules {
		if r.re.MatchString(a) {
			return r.code
		}
	}
	return ""
}

var (
	nonAlnum    = regexp.MustCompile(`[^a-z0-9]+`)
	formWordsRe = regexp.MustCompile(`\bforms?\b|\bno\.?\b|\bregister\b`)
)

// FormIDs splits an owner form id ("EoC Form A / Form XIII") into its
// normalised alternatives ("a", "xiii").
func FormIDs(id string) []string {
	var out []string
	for _, part := range strings.Split(id, "/") {
		p := strings.ToLower(part)
		p = strings.ReplaceAll(p, "eoc", " ")
		p = formWordsRe.ReplaceAllString(p, " ")
		p = strings.Trim(nonAlnum.ReplaceAllString(p, " "), " ")
		p = strings.Join(strings.Fields(p), " ")
		if p != "" && p != "state" && p != "-" {
			out = append(out, p)
		}
	}
	return out
}

func normState(s string) string {
	s = strings.ToLower(strings.TrimSpace(strings.ReplaceAll(s, "_", " ")))
	switch s {
	case "new delhi", "nct of delhi", "delhi":
		return "delhi"
	// The owner's sheets, the Karma pack and the format catalogue spell three
	// UTs differently; without these aliases their formats never matched.
	case "andaman & nicobar", "andaman and nicobar", "andaman and nicobar islands", "andaman & nicobar islands":
		return "andaman and nicobar"
	case "jammu & kashmir", "jammu and kashmir":
		return "jammu and kashmir"
	case "dadra nagar haveli & daman diu", "dadra and nagar haveli and daman and diu", "dadra & nagar haveli and daman & diu",
		"dadra nagar haveli and daman diu":
		return "dnhdd"
	case "pondicherry":
		return "puducherry"
	case "orissa":
		return "odisha"
	case "common", "central", "all":
		return "central"
	}
	return s
}

func words(s string) map[string]bool {
	out := map[string]bool{}
	for _, w := range strings.Fields(nonAlnum.ReplaceAllString(strings.ToLower(s), " ")) {
		if len(w) > 2 && w != "the" && w != "and" && w != "for" && w != "register" && w != "form" {
			out[w] = true
		}
	}
	return out
}

func jaccard(a, b map[string]bool) float64 {
	if len(a) == 0 || len(b) == 0 {
		return 0
	}
	n := 0
	for w := range a {
		if b[w] {
			n++
		}
	}
	return float64(n) / float64(len(a)+len(b)-n)
}

// ---------- matching engine (ADM-TPL-02) ----------

// MatchConfig weights the four signals and sets the status thresholds.
type MatchConfig struct {
	WeightForm  float64 `json:"weight_form_id"`
	WeightName  float64 `json:"weight_name"`
	WeightState float64 `json:"weight_state"`
	WeightAct   float64 `json:"weight_act"`
	High        float64 `json:"high"`   // HIGH if score ≥ High (and form id and state match)
	Review      float64 `json:"review"` // REVIEW if score ≥ Review
	Low         float64 `json:"low"`    // LOW if score ≥ Low; below = NOT_FOUND
}

// DefaultMatch is the engineering default (owner to tune in ADM-TPL-02).
var DefaultMatch = MatchConfig{WeightForm: 0.45, WeightName: 0.10, WeightState: 0.30, WeightAct: 0.15, High: 0.75, Review: 0.5, Low: 0.25}

// Validate checks weights and thresholds.
func (c MatchConfig) Validate() error {
	for _, w := range []float64{c.WeightForm, c.WeightName, c.WeightState, c.WeightAct} {
		if w < 0 || w > 1 {
			return fmt.Errorf("weights must be between 0 and 1")
		}
	}
	if s := c.WeightForm + c.WeightName + c.WeightState + c.WeightAct; s < 0.99 || s > 1.01 {
		return fmt.Errorf("weights must add up to 1 (they add up to %.2f)", s)
	}
	if !(c.Low > 0 && c.Low < c.Review && c.Review < c.High && c.High <= 1) {
		return fmt.Errorf("thresholds must satisfy 0 < LOW < REVIEW < HIGH ≤ 1")
	}
	return nil
}

// Candidate is one scored library format for an obligation.
type Candidate struct {
	FormatID   string  `json:"format_id"`
	Title      string  `json:"title"`
	FormCode   string  `json:"form_code"`
	State      string  `json:"state"`
	ActCode    string  `json:"act_code"`
	Score      float64 `json:"score"`
	FormMatch  bool    `json:"form_match"`
	StateMatch bool    `json:"state_match"`
	ActMatch   bool    `json:"act_match"`
	NameScore  float64 `json:"name_score"`
}

// Status values.
const (
	StatusHigh     = "HIGH"
	StatusReview   = "REVIEW"
	StatusLow      = "LOW"
	StatusNotFound = "NOT_FOUND"
	StatusMapped   = "MAPPED" // confirmed by a person (published assignment)
)

// Index pre-normalises library formats for matching.
type Index struct {
	entries []indexed
}

type indexed struct {
	e     workforce.FormatEntry
	forms map[string]bool
	state string
	words map[string]bool
}

// NewIndex indexes formats for matching.
func NewIndex(formats []workforce.FormatEntry) *Index {
	ix := &Index{}
	for _, e := range formats {
		f := map[string]bool{}
		for _, x := range FormIDs(e.FormCode) {
			f[x] = true
		}
		ix.entries = append(ix.entries, indexed{e: e, forms: f, state: normState(e.State), words: words(e.Title)})
	}
	return ix
}

// Match scores every format for o and returns the best (up to n) and the status.
func (ix *Index) Match(o Obligation, cfg MatchConfig, n int) ([]Candidate, string) {
	forms := FormIDs(o.FormID)
	st := normState(o.State)
	ow := words(o.Name)
	var out []Candidate
	for _, x := range ix.entries {
		c := Candidate{FormatID: x.e.ID, Title: x.e.Title, FormCode: x.e.FormCode, State: x.e.State, ActCode: x.e.ActCode}
		for _, f := range forms {
			if x.forms[f] {
				c.FormMatch = true
			}
		}
		c.StateMatch = x.state == st || (st == "central" && x.state == "central")
		c.ActMatch = o.ActCode != "" && o.ActCode == x.e.ActCode
		c.NameScore = jaccard(ow, x.words)
		s := c.NameScore * cfg.WeightName
		if c.FormMatch {
			s += cfg.WeightForm
		}
		if c.StateMatch {
			s += cfg.WeightState
		}
		if c.ActMatch {
			s += cfg.WeightAct
		}
		c.Score = float64(int(s*1000+0.5)) / 1000
		if c.Score > 0 && (c.FormMatch || c.StateMatch && c.ActMatch) {
			out = append(out, c)
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Score != out[j].Score {
			return out[i].Score > out[j].Score
		}
		return out[i].FormatID < out[j].FormatID
	})
	if len(out) > n {
		out = out[:n]
	}
	return out, StatusOf(out, cfg)
}

// StatusOf classifies the best candidate. HIGH (linked) needs the form id
// and the state to match; everything else goes to the resolver queue.
func StatusOf(cands []Candidate, cfg MatchConfig) string {
	if len(cands) == 0 {
		return StatusNotFound
	}
	b := cands[0]
	switch {
	case b.Score >= cfg.High && b.FormMatch && b.StateMatch:
		return StatusHigh
	case b.Score >= cfg.Review:
		return StatusReview
	case b.Score >= cfg.Low:
		return StatusLow
	}
	return StatusNotFound
}

// AssetFolders builds the Common/Central/State folder tree of assets.
func AssetFolders(assets []Asset) map[string]map[string]int {
	tree := map[string]map[string]int{}
	for _, a := range assets {
		parts := strings.SplitN(a.Path, "/", 3)
		top, sub := parts[0], ""
		if len(parts) > 2 {
			sub = parts[1]
		}
		if tree[top] == nil {
			tree[top] = map[string]int{}
		}
		tree[top][sub]++
	}
	return tree
}
