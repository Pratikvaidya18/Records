package notices

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

// Options are the per-request choices. A nil pointer keeps the location's
// own notice-data setting.
type Options struct {
	IncludeOldLaw *bool    `json:"include_old_law,omitempty"`
	IncludeDraft  *bool    `json:"include_draft,omitempty"`
	Languages     []string `json:"languages,omitempty"` // restrict to these codes (empty = as the rules require)
}

// LangChoice is one language version of an applicable item.
type LangChoice struct {
	Lang       string `json:"lang"`
	LangName   string `json:"lang_name"`
	TextStatus string `json:"text_status"` // verbatim from CATALOG.csv text_status_by_language
	Why        string `json:"why"`         // why this language is printed
	Template   string `json:"template"`
	Include    bool   `json:"include"`
	Skipped    string `json:"skipped,omitempty"` // why it is not generated
}

// Applied is one item that applies to the location.
type Applied struct {
	ItemID       string       `json:"item_id"`
	Title        string       `json:"title"`
	Jurisdiction string       `json:"jurisdiction"`
	DisplayRule  string       `json:"display_rule"`
	Reason       string       `json:"reason"`
	Draft        bool         `json:"draft"`
	OldLaw       bool         `json:"old_law"`
	Poster       bool         `json:"poster_a3"`
	Languages    []LangChoice `json:"languages"`
}

// Applicability is the result for one location.
type Applicability struct {
	State     string    `json:"state"`
	Sphere    string    `json:"sphere"`
	Employees int       `json:"employees"`
	Items     []Applied `json:"items"`
	Gaps      []string  `json:"gaps"`
}

// The notice applicability tree (state → notice ids, headcount cut-offs,
// sphere and option conditions, state language map) is data in
// applicability.v1.json, not code. Decide is a generic evaluator of it.

//go:embed applicability.v1.json
var applicabilityJSON []byte

// ApplicabilityRule is one notice item and the conditions that select it.
type ApplicabilityRule struct {
	ID  string `json:"id"`
	Why string `json:"why"` // "{n}" is replaced by the employee count
	// When lists conditions that must all hold: a notice-data field name
	// (true when it reads Yes), "option:old_law" or "option:draft".
	When             []string `json:"when,omitempty"`
	Draft            bool     `json:"draft,omitempty"`         // needs draft-rule notices opted in; draft suffix added
	MinEmployees     int      `json:"min_employees,omitempty"` // employees_count must be at least this
	ZeroEmployeesGap string   `json:"zero_employees_gap,omitempty"`
	RequiresList     string   `json:"requires_list,omitempty"` // a notice-data list that must have rows
	MissingGap       string   `json:"missing_gap,omitempty"`   // gap when RequiresList is empty
}

// ApplicabilityState is the state-specific part of the tree.
type ApplicabilityState struct {
	State           string              `json:"state"`
	StateSphereOnly bool                `json:"state_sphere_only,omitempty"`
	Items           []ApplicabilityRule `json:"items"`
	Gaps            []string            `json:"gaps,omitempty"`
}

// ApplicabilityConfig is applicability.v1.json.
type ApplicabilityConfig struct {
	Version              int                  `json:"version"`
	Source               string               `json:"source"`
	DefaultLanguage      string               `json:"default_language"`
	LocalLanguage        map[string]string    `json:"local_language"`
	DraftSuffix          string               `json:"draft_suffix"`
	Always               []ApplicabilityRule  `json:"always"`
	Central              []ApplicabilityRule  `json:"central"`
	StateSphereOldLawGap string               `json:"state_sphere_old_law_gap"`
	EverySphere          []ApplicabilityRule  `json:"every_sphere"`
	States               []ApplicabilityState `json:"states"`
	NoStateItemsGap      string               `json:"no_state_items_gap"`
	StateNotGiven        string               `json:"state_not_given"`
}

// ParseApplicabilityConfig reads and checks an applicability config.
func ParseApplicabilityConfig(b []byte) (*ApplicabilityConfig, error) {
	var c ApplicabilityConfig
	if err := json.Unmarshal(b, &c); err != nil {
		return nil, fmt.Errorf("notices: applicability config: %w", err)
	}
	if c.Version != 1 || len(c.Always) == 0 || c.DefaultLanguage == "" {
		return nil, fmt.Errorf("notices: applicability config: version 1 with always items and a default language required")
	}
	seen := map[string]bool{}
	for _, s := range c.States {
		if s.State == "" || seen[s.State] {
			return nil, fmt.Errorf("notices: applicability config: empty or repeated state %q", s.State)
		}
		seen[s.State] = true
	}
	return &c, nil
}

// DefaultApplicability is the embedded applicability config.
var DefaultApplicability = func() *ApplicabilityConfig {
	c, err := ParseApplicabilityConfig(applicabilityJSON)
	if err != nil {
		panic(err)
	}
	return c
}()

// LocalLanguage is the pack's state → regional language map (schema.LOCAL_LANG);
// other states use the config's default (Hindi). Read from applicability.v1.json.
var LocalLanguage = DefaultApplicability.LocalLanguage

func (c *ApplicabilityConfig) localLanguage(state string) string {
	if l, ok := c.LocalLanguage[state]; ok {
		return l
	}
	return c.DefaultLanguage
}

func (c *ApplicabilityConfig) state(st string) *ApplicabilityState {
	for i := range c.States {
		if c.States[i].State == st {
			return &c.States[i]
		}
	}
	return nil
}

func boolOr(p *bool, v string) bool {
	if p != nil {
		return *p
	}
	return yes(v)
}

func atoi(s string) int {
	n, _ := strconv.Atoi(strings.TrimSpace(strings.ReplaceAll(s, ",", "")))
	return n
}

// Decide applies README §6 of the pack (and its generator, tools/generate.py)
// to one location, using the pack's applicability config (the embedded
// applicability.v1.json unless Pack.Applicability is set). It does not look
// at fonts or the PDF engine.
func (p *Pack) Decide(e Effective, opts Options) Applicability {
	cfg := p.Applicability
	if cfg == nil {
		cfg = DefaultApplicability
	}
	st := e.get("state")
	central := strings.EqualFold(e.get("sphere"), "Central")
	n := atoi(e.get("employees_count"))
	res := Applicability{State: st, Sphere: e.get("sphere"), Employees: n, Gaps: []string{}}
	type pick struct{ id, why string }
	var A []pick
	oldLaw := boolOr(opts.IncludeOldLaw, e.get("include_old_law"))
	drafts := boolOr(opts.IncludeDraft, e.get("include_draft_rule_notices"))
	apply := func(rules []ApplicabilityRule) {
	next:
		for _, r := range rules {
			for _, w := range r.When {
				switch w {
				case "option:old_law":
					if !oldLaw {
						continue next
					}
				case "option:draft":
					if !drafts {
						continue next
					}
				default:
					if !yes(e.get(w)) {
						continue next
					}
				}
			}
			if r.Draft && !drafts {
				continue
			}
			if r.MinEmployees > 0 && n < r.MinEmployees {
				if n == 0 && r.ZeroEmployeesGap != "" {
					res.Gaps = append(res.Gaps, r.ZeroEmployeesGap)
				}
				continue
			}
			if r.RequiresList != "" && len(e.Lists[r.RequiresList]) == 0 {
				if r.MissingGap != "" {
					res.Gaps = append(res.Gaps, r.MissingGap)
				}
				continue
			}
			why := strings.ReplaceAll(r.Why, "{n}", strconv.Itoa(n))
			if r.Draft {
				why += cfg.DraftSuffix
			}
			A = append(A, pick{r.ID, why})
		}
	}

	apply(cfg.Always)
	if central {
		apply(cfg.Central)
	} else if oldLaw && cfg.StateSphereOldLawGap != "" {
		res.Gaps = append(res.Gaps, cfg.StateSphereOldLawGap)
	}
	apply(cfg.EverySphere)
	sc := cfg.state(st)
	if sc != nil && (!sc.StateSphereOnly || !central) {
		apply(sc.Items)
		res.Gaps = append(res.Gaps, sc.Gaps...)
	}
	if sc == nil && !central {
		s := st
		if s == "" {
			s = cfg.StateNotGiven
		}
		res.Gaps = append(res.Gaps, strings.ReplaceAll(cfg.NoStateItemsGap, "{state}", s))
	}

	// languages wanted for Central / All-India items
	loc := cfg.localLanguage(st)
	want := []string{"en", "hi", loc}
	for _, x := range strings.Split(e.get("extra_languages"), ",") {
		if x = strings.TrimSpace(x); x != "" {
			want = append(want, x)
		}
	}
	extra := e.get("extra_languages") != ""
	if (loc != "en" && loc != "hi") || extra {
		// the regional s.50(2) notice follows the national one
		rest := append([]pick{}, A[1:]...)
		A = append(append(A[:1], pick{"LC-ALL-COW-01", fmt.Sprintf("Code on Wages s.50(2) — regional version in the state language (%s) or an extra language", LangName(loc))}), rest...)
	}
	if len(e.Lists["icc"]) == 0 {
		for _, a := range A {
			if a.id == "CA-CEN-POSH-01" {
				res.Gaps = append(res.Gaps, "POSH notice: no Internal Committee members entered")
			}
		}
	}
	for _, a := range A {
		switch {
		case (a.id == "LC-CEN-COW-03" || a.id == "LC-CEN-OSH-03") && len(e.Lists["rest_days"]) == 0:
			res.Gaps = append(res.Gaps, a.id+": no rest days entered and no weekly holiday field — rest-day table printed blank")
		case a.id == "LC-CEN-IR-01" && len(e.Lists["shifts"]) == 0:
			res.Gaps = append(res.Gaps, a.id+": no shifts entered and no hours of work field — shift table printed blank")
		}
	}
	if why, ok := strings.CutPrefix(e.ListSources["holidays"], "gap: "); ok {
		res.Gaps = append(res.Gaps, "Holiday list: "+why+" — holiday table printed blank (add the year under Settings → Holiday calendar)")
	}
	if len(e.Lists["wage_rates"]) == 0 {
		gap := "No wage rates entered — rate tables printed blank"
		if why, ok := strings.CutPrefix(e.ListSources["wage_rates"], "gap: "); ok {
			gap += " (" + why + ")"
		}
		res.Gaps = append(res.Gaps, gap)
	}
	restrict := map[string]bool{}
	for _, l := range opts.Languages {
		restrict[strings.ToLower(strings.TrimSpace(l))] = true
	}
	for _, a := range A {
		it := p.Items[a.id]
		if it == nil {
			res.Gaps = append(res.Gaps, a.id+": not in this pack")
			continue
		}
		ap := Applied{ItemID: it.ID, Title: it.Title, Jurisdiction: it.Jurisdiction, DisplayRule: it.DisplayRule, Reason: a.why,
			Draft: it.Draft, OldLaw: it.OldLaw, Poster: it.Poster}
		for _, l := range it.Languages {
			why := ""
			switch {
			case !it.Central():
				why = "state item: every language version the pack has"
			case l == "en":
				why = "English (every notice)"
			case l == "hi":
				why = "Hindi (Central notices in English and Hindi)"
			case l == loc:
				why = "regional language of " + st
			case contains(want, l):
				why = "extra language requested in notice data"
			default:
				continue
			}
			c := LangChoice{Lang: l, LangName: LangName(l), TextStatus: printedTextStatus(it.TextStatus[l]), Why: why, Template: it.Templates[l].Path, Include: true}
			if len(restrict) > 0 && !restrict[l] {
				c.Include, c.Skipped = false, "language not selected for this pack"
			}
			ap.Languages = append(ap.Languages, c)
		}
		if len(ap.Languages) == 0 {
			res.Gaps = append(res.Gaps, fmt.Sprintf("%s: no version of the item in the required languages", it.ID))
			continue
		}
		res.Items = append(res.Items, ap)
	}
	return res
}

func contains(xs []string, s string) bool {
	for _, x := range xs {
		if x == s {
			return true
		}
	}
	return false
}

// printedTextStatus drops the library's origin label ("Karma format of
// prescribed particulars ...") from a text status, the same label the render
// drops from the notice footer (mailmerge.go dropOriginLabelSegments); other
// wording such as "Unofficial translation – verify" stays. Both are
// configurable (labels.v1.json, LabelConfig); the defaults are as printed.
func printedTextStatus(s string) string {
	c := ActiveLabelConfig()
	var kept []string
	for _, part := range strings.Split(s, "; ") {
		if c.TextStatusOriginLabelPrint || !textStatusOriginRe.MatchString(strings.TrimSpace(part)) {
			kept = append(kept, part)
		}
	}
	return c.replace(strings.Join(kept, "; "))
}

var textStatusOriginRe = regexp.MustCompile(`(?i)^(text\s*:\s*)?karma format of prescribed particulars`)
