package notices

import (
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

// LocalLanguage is the pack's state → regional language map (schema.LOCAL_LANG);
// other states use Hindi.
var LocalLanguage = map[string]string{
	"Maharashtra": "mr", "Karnataka": "kn", "Tamil Nadu": "ta", "Puducherry": "ta", "Andhra Pradesh": "te", "Telangana": "te",
	"Gujarat": "gu", "West Bengal": "bn", "Tripura": "bn", "Kerala": "ml", "Lakshadweep": "ml", "Punjab": "pa", "Odisha": "or",
	"Goa": "mr", "Dadra and Nagar Haveli and Daman and Diu": "gu",
}

func localLanguage(state string) string {
	if l, ok := LocalLanguage[state]; ok {
		return l
	}
	return "hi"
}

// stateSpecific lists the states with their own items in the pack.
var stateSpecific = []string{"Maharashtra", "Karnataka", "Tamil Nadu", "Andhra Pradesh", "Uttar Pradesh", "Rajasthan", "Ladakh", "Mizoram", "Gujarat", "Telangana"}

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
// to one location. It does not look at fonts or the PDF engine.
func (p *Pack) Decide(e Effective, opts Options) Applicability {
	st := e.get("state")
	central := strings.EqualFold(e.get("sphere"), "Central")
	n := atoi(e.get("employees_count"))
	res := Applicability{State: st, Sphere: e.get("sphere"), Employees: n, Gaps: []string{}}
	type pick struct{ id, why string }
	var A []pick
	add := func(id, why string) { A = append(A, pick{id, why}) }

	add("LC-CEN-COW-01", "Code on Wages s.50(2) — every establishment")
	add("GEN-ALL-HOL-01", "holiday list notice — every establishment (state law)")
	if central {
		for _, x := range []pick{{"LC-CEN-COW-02", "Appropriate Government = Central: Wages (C) Rules r.15 — fines are imposed (Fines rows entered)"},
			{"LC-CEN-COW-03", "Appropriate Government = Central: Wages (C) Rules r.6 rest-day notice"},
			{"LC-CEN-OSH-01", "Appropriate Government = Central: OSH (C) Rules r.71 Form XII"},
			{"LC-CEN-OSH-02", "Appropriate Government = Central: OSH (C) Rules r.73 display notice"},
			{"LC-CEN-OSH-03", "Appropriate Government = Central: OSH (C) Rules r.67, r.68(2) holiday notice"},
			{"LC-CEN-SS-02", "Appropriate Government = Central: SS (C) Rules r.53(4) authorised-officer notice"}} {
			if x.id == "LC-CEN-COW-02" && len(e.Lists["fines"]) == 0 {
				res.Gaps = append(res.Gaps, "LC-CEN-COW-02 skipped: no Fines rows (notice needed only where fines are imposed)")
				continue
			}
			A = append(A, x)
		}
		if yes(e.get("women_employed")) {
			add("LC-CEN-SS-01", "Appropriate Government = Central: SS Code s.71 Form XIV maternity abstract — women employed")
		}
		if n >= 300 {
			add("LC-CEN-IR-01", fmt.Sprintf("Appropriate Government = Central: Model Standing Orders notice — %d workers (300 or more)", n))
		}
		if boolOr(opts.IncludeOldLaw, e.get("include_old_law")) {
			add("OL-CEN-MW-01", "old-law notices requested (periods up to 20-11-2025): MW (C) Rules r.22 Form IX-A")
			if yes(e.get("clra_applicable")) {
				add("OL-CEN-CLRA-01", "old-law notices requested: CLRA (C) Rules r.81(1)(i) — contract labour")
			}
			if yes(e.get("ismw_applicable")) {
				add("OL-CEN-ISMW-01", "old-law notices requested: ISMW (C) Rules r.55(1)(i) — inter-State migrant workmen")
			}
		}
	} else if boolOr(opts.IncludeOldLaw, e.get("include_old_law")) {
		res.Gaps = append(res.Gaps, "old-law notices in the pack are Central-sphere notices only; none printed for a State-sphere establishment")
	}
	if n >= 10 {
		add("CA-CEN-POSH-01", fmt.Sprintf("POSH Act s.19(b) — %d employees (10 or more)", n))
	} else if n == 0 {
		res.Gaps = append(res.Gaps, "number of employees not given: the POSH s.19(b) notice (10 or more employees) is not printed")
	}
	drafts := boolOr(opts.IncludeDraft, e.get("include_draft_rule_notices"))
	draftWhy := func(s string) string {
		return s + " — DRAFT rules, not in force; printed because draft-rule notices were opted in"
	}
	switch {
	case st == "Maharashtra":
		add("ST-MH-SE-01", "Maharashtra: MH S&E (RE&CS) Rules 2018 r.14 Form M")
		if yes(e.get("shift_working")) {
			add("ST-MH-SE-02", "Maharashtra: MH S&E Rules 2018 r.16 Form N — shift working")
		}
		if drafts {
			add("LC-MH-OSH-01", draftWhy("Maharashtra: draft MH OSH Rules 2026 r.27 Form 9"))
			add("LC-MH-OSH-02", draftWhy("Maharashtra: draft MH OSH Rules 2026 r.29 display notice"))
		}
	case st == "Karnataka":
		add("ST-KA-SE-01", "Karnataka: Karnataka Shops and Commercial Establishments Rules, 1963 r.24(4) Form P")
		if drafts {
			add("LC-KA-OSH-01", draftWhy("Karnataka: draft KA OSH Rules 2026 r.36 display notice"))
			add("LC-KA-OSH-02", draftWhy("Karnataka: draft KA OSH Rules 2026 r.34 Form XI"))
			add("LC-KA-OSH-03", draftWhy("Karnataka: draft KA OSH Rules 2026 r.30(1) weekly day of rest"))
		}
		res.Gaps = append(res.Gaps, "Karnataka: Kannada text of Form P, and the r.24(5) extracts of the Act, were not in the English rules text read; English Form P is printed. Final OSH rules are not in the pack.")
	case st == "Tamil Nadu":
		add("ST-TN-SE-01", "Tamil Nadu: TN S&E Rules 1948 r.16(4)(a)")
		if drafts {
			add("LC-TN-OSH-01", draftWhy("Tamil Nadu: draft TN OSH Rules 2022 r.34 display notice"))
			add("LC-TN-OSH-02", draftWhy("Tamil Nadu: draft TN OSH Rules 2022 r.28(1) weekly day of rest"))
		}
	case st == "Andhra Pradesh" && !central:
		add("LC-AP-OSH-01", "Andhra Pradesh (state sphere): OSH (AP) Rules 2026 r.32(4) display notice")
		add("LC-AP-OSH-02", "Andhra Pradesh (state sphere): OSH (AP) Rules 2026 r.30(1) Form VII")
		add("LC-AP-OSH-03", "Andhra Pradesh (state sphere): OSH (AP) Rules 2026 r.25(1)(a) weekly holiday")
		if yes(e.get("women_employed")) {
			add("LC-AP-SS-01", "Andhra Pradesh (state sphere): SS (AP) Rules 2026 r.27(4) Form XII — women employed")
		}
	case st == "Rajasthan" && !central:
		add("LC-RJ-OSH-01", "Rajasthan (state sphere): OSH (Rajasthan) Rules 2026 r.50(1) Form 21")
		add("LC-RJ-OSH-02", "Rajasthan (state sphere): OSH (Rajasthan) Rules 2026 r.48 Form 15")
	case st == "Gujarat" && !central:
		add("LC-GJ-OSH-01", "Gujarat (state sphere): OSH (Gujarat) Rules 2025 r.28 Form 12")
		add("ST-GJ-SE-01", "Gujarat: Gujarat Shops and Establishments (Regulation of Employment and Conditions of Service) Rules, 2020 r.12 Form K")
		res.Gaps = append(res.Gaps, "Gujarat: Gujarati text of Form K was not in the English Gazette Part IV-B; English Form K is printed. Form L (shift list) is not built: the Gazette text layer does not fix its columns.")
	case st == "Telangana" && !central:
		add("ST-TS-SE-01", "Telangana: Telangana Shops and Establishments Rules, 1990 r.29(3) Form XXIV")
		res.Gaps = append(res.Gaps, "Telangana: Telugu text of Form XXIV is not in the English rules. Rule 29(4) requires only such abstracts as the Government may direct; no directed abstract was read.")
	case st == "Ladakh" && !central:
		add("LC-LA-OSH-01", "Ladakh (state sphere): OSH&WC (Ladakh) Rules 2026 r.38(1) Form 15")
	case st == "Mizoram" && !central:
		add("LC-MZ-OSH-01", "Mizoram (state sphere): Mizoram OSH&WC Rules 2026 r.31 Form XI")
	case st == "Uttar Pradesh" && !central:
		add("LC-UP-OSH-01", "Uttar Pradesh (state sphere): OSH (UP) Rules 2026 r.63(1) abstract (Hindi + English)")
		add("LC-UP-OSH-02", "Uttar Pradesh (state sphere): OSH (UP) Rules 2026 r.63(4) entrance sign board")
		res.Gaps = append(res.Gaps, "Uttar Pradesh: Form 13 notice of period of work (day-wise landscape layout) not yet in pack")
	}
	if !contains(stateSpecific, st) && !central {
		s := st
		if s == "" {
			s = "State not given"
		}
		res.Gaps = append(res.Gaps, s+": state-specific notices (S&E / state Labour Code rules) not yet in the pack — central / all-India notices only")
	}

	// languages wanted for Central / All-India items
	loc := localLanguage(st)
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
// wording such as "Unofficial translation – verify" stays.
func printedTextStatus(s string) string {
	var kept []string
	for _, part := range strings.Split(s, "; ") {
		if !textStatusOriginRe.MatchString(strings.TrimSpace(part)) {
			kept = append(kept, part)
		}
	}
	return strings.Join(kept, "; ")
}

var textStatusOriginRe = regexp.MustCompile(`(?i)^(text\s*:\s*)?karma format of prescribed particulars`)
