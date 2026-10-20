// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.
package platform

// Records header dictionary (workstream S): column-header labels used by
// Indian payrolls, HRMS exports, muster rolls and statutory registers, with
// the Records field each one proposes. It is researched from public
// knowledge (statutory form wording, government allowance names, common
// column styles) and is unverified; tools/header_dictionary/build.py builds
// ownerref/records_header_dictionary.v1.json from readable source tables.
//
// In the mapping proposals it is a distinct source after the owner's
// synonym dictionary and before the curated aliases:
//
//	template > org synonym > canonical > owner dictionary > records dictionary > curated > none
//
// An ambiguous entry ("Special", "Kharchi", "W/O") yields an ambiguous
// proposal with candidates, never a pick. A header that misses exactly is
// retried once on a deterministic key (abbreviations of "allowance",
// "deduction", "employee" and the like expanded, amount words dropped,
// plurals folded, word order ignored); a key whose entries disagree is
// ambiguous. No statistics, no external calls.

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"net/http"
	"sort"
	"strconv"
	"strings"
)

//go:embed ownerref/records_header_dictionary.v1.json
var recordsDictJSON []byte

type recordsDictConcept struct {
	ID         string   `json:"id"`
	Target     string   `json:"target"`
	Kind       string   `json:"kind"`
	Ambiguous  bool     `json:"ambiguous"`
	Candidates []string `json:"candidates"`
	Hint       string   `json:"hint"`
	Basis      string   `json:"basis"`
	Note       string   `json:"note"`
}

// recordsDictEntry is one normalised label with its concept's hint, basis
// and note denormalised for display.
type recordsDictEntry struct {
	Label      string   `json:"label"`
	Display    string   `json:"display"`
	Target     string   `json:"target"`
	Concept    string   `json:"concept"`
	Kind       string   `json:"kind"`
	Lang       string   `json:"lang"`
	Script     string   `json:"script"`
	Confidence string   `json:"confidence"`
	Ambiguous  bool     `json:"ambiguous"`
	Candidates []string `json:"candidates,omitempty"`
	Hint       string   `json:"hint,omitempty"`
	Basis      string   `json:"basis"`
	Note       string   `json:"note,omitempty"`
}

type recordsDictDoc struct {
	Version      string               `json:"version"`
	Provenance   string               `json:"provenance"`
	Generator    string               `json:"generator"`
	SourceSHA256 string               `json:"source_sha256"`
	Note         string               `json:"note"`
	Languages    map[string]string    `json:"languages"`
	Counts       json.RawMessage      `json:"counts"`
	Concepts     []recordsDictConcept `json:"concepts"`
	Columns      []string             `json:"entry_columns"`
	Rows         [][]any              `json:"entries"`
}

type recordsDictionary struct {
	doc      recordsDictDoc
	entries  []recordsDictEntry
	byLabel  map[string]int
	byFuzzy  map[string][]int
	concepts map[string]recordsDictConcept
}

var recordsDict = func() *recordsDictionary {
	d, err := loadRecordsDict(recordsDictJSON)
	if err != nil {
		panic("platform: ownerref/records_header_dictionary.v1.json: " + err.Error())
	}
	return d
}()

func loadRecordsDict(raw []byte) (*recordsDictionary, error) {
	d := &recordsDictionary{byLabel: map[string]int{}, byFuzzy: map[string][]int{}, concepts: map[string]recordsDictConcept{}}
	if err := json.Unmarshal(raw, &d.doc); err != nil {
		return nil, fmt.Errorf("decode: %w", err)
	}
	for _, c := range d.doc.Concepts {
		d.concepts[c.ID] = c
	}
	col := map[string]int{}
	for i, c := range d.doc.Columns {
		col[c] = i
	}
	for _, need := range []string{"label", "display", "target", "concept", "kind", "lang", "script", "confidence", "ambiguous"} {
		if _, ok := col[need]; !ok {
			return nil, fmt.Errorf("entry column %q missing", need)
		}
	}
	str := func(row []any, name string) string { s, _ := row[col[name]].(string); return s }
	for n, row := range d.doc.Rows {
		if len(row) != len(d.doc.Columns) {
			return nil, fmt.Errorf("entry %d has %d values, want %d", n, len(row), len(d.doc.Columns))
		}
		amb, _ := row[col["ambiguous"]].(bool)
		e := recordsDictEntry{Label: str(row, "label"), Display: str(row, "display"), Target: str(row, "target"),
			Concept: str(row, "concept"), Kind: str(row, "kind"), Lang: str(row, "lang"), Script: str(row, "script"),
			Confidence: str(row, "confidence"), Ambiguous: amb}
		c, ok := d.concepts[e.Concept]
		if !ok {
			return nil, fmt.Errorf("entry %q names unknown concept %q", e.Label, e.Concept)
		}
		e.Hint, e.Basis, e.Note = c.Hint, c.Basis, c.Note
		if e.Ambiguous {
			e.Candidates = c.Candidates
		}
		if _, dup := d.byLabel[e.Label]; dup {
			return nil, fmt.Errorf("label %q listed twice", e.Label)
		}
		d.byLabel[e.Label] = len(d.entries)
		d.entries = append(d.entries, e)
	}
	for i, e := range d.entries {
		if k := recordsFuzzyKey(e.Label); k != "" {
			d.byFuzzy[k] = append(d.byFuzzy[k], i)
		}
	}
	return d, nil
}

// recordsFuzzyWord folds spellings and abbreviations that payroll exports use
// interchangeably; "" drops the word (amount and currency words, fillers).
var recordsFuzzyWord = map[string]string{
	"allowance": "allowance", "allowances": "allowance", "allow": "allowance", "alw": "allowance", "allw": "allowance",
	"allce": "allowance", "alwnc": "allowance", "allowence": "allowance", "allownce": "allowance", "alowance": "allowance", "allwnc": "allowance",
	"amt": "", "amount": "", "amounts": "", "rs": "", "inr": "", "₹": "", "rupees": "", "rupee": "",
	"of": "", "the": "", "and": "", "for": "", "in": "", "a": "",
	"deduction": "deduction", "deductions": "deduction", "ded": "deduction", "dedn": "deduction", "deductn": "deduction", "deducted": "deduction",
	"recovery": "recovery", "recoveries": "recovery", "recov": "recovery", "recovered": "recovery",
	"employee": "employee", "employees": "employee", "emp": "employee", "empl": "employee",
	"employer": "employer", "employers": "employer",
	"no": "no", "number": "no", "num": "no", "nbr": "no", "nos": "no",
	"contribution": "contribution", "contri": "contribution", "contrib": "contribution", "contbn": "contribution",
	"hours": "hour", "hour": "hour", "hrs": "hour", "hr": "hour",
	"days": "day", "day": "day",
	"dept": "department", "deptt": "department", "department": "department",
	"desig": "designation", "desg": "designation", "designation": "designation",
	"salary": "salary", "sal": "salary", "salery": "salary", "sallary": "salary", "salry": "salary",
	"spl": "special", "spcl": "special", "special": "special",
	"conv": "conveyance", "conveyance": "conveyance", "conveyence": "conveyance", "convey": "conveyance",
	"med": "medical", "medical": "medical",
	"edu": "education", "educ": "education", "education": "education", "educational": "education",
	"reimb": "reimbursement", "reimbursement": "reimbursement", "reimbursment": "reimbursement",
	"leaves": "leave", "leave": "leave", "lv": "leave",
}

// recordsFuzzyKey is the order-insensitive key of a normalised label.
func recordsFuzzyKey(label string) string {
	label = strings.ReplaceAll(" "+label+" ", " over time ", " overtime ")
	seen := map[string]bool{}
	var toks []string
	for _, w := range strings.Fields(label) {
		if v, ok := recordsFuzzyWord[w]; ok {
			w = v
		} else if len(w) > 3 && strings.HasSuffix(w, "s") && !strings.HasSuffix(w, "ss") {
			w = strings.TrimSuffix(w, "s")
		}
		if w == "" || seen[w] {
			continue
		}
		seen[w] = true
		toks = append(toks, w)
	}
	sort.Strings(toks)
	return strings.Join(toks, " ")
}

// recordsDictMatch is the outcome of a dictionary lookup.
type recordsDictMatch struct {
	Entry      recordsDictEntry
	Fuzzy      bool
	Ambiguous  bool
	Candidates []string
}

var recordsConfRank = map[string]int{"HIGH": 0, "MEDIUM": 1, "LOW": 2}

// lookup finds a normalised header: exact label first, then the fuzzy key.
func (d *recordsDictionary) lookup(key string) (recordsDictMatch, bool) {
	if i, ok := d.byLabel[key]; ok {
		e := d.entries[i]
		return recordsDictMatch{Entry: e, Ambiguous: e.Ambiguous, Candidates: e.Candidates}, true
	}
	fk := recordsFuzzyKey(key)
	idx := d.byFuzzy[fk]
	if fk == "" || len(idx) == 0 {
		return recordsDictMatch{}, false
	}
	best := d.entries[idx[0]]
	var cands []string
	amb := false
	for _, i := range idx {
		e := d.entries[i]
		amb = amb || e.Ambiguous
		for _, t := range append([]string{e.Target}, e.Candidates...) {
			if !contains(cands, t) {
				cands = append(cands, t)
			}
		}
		if recordsConfRank[e.Confidence] < recordsConfRank[best.Confidence] {
			best = e
		}
	}
	if amb || len(cands) > 1 {
		return recordsDictMatch{Entry: best, Fuzzy: true, Ambiguous: true, Candidates: cands}, true
	}
	return recordsDictMatch{Entry: best, Fuzzy: true}, true
}

// confidence maps the entry's research confidence to a proposal score that
// stays below the owner dictionary's (0.85 for HIGH).
func (m recordsDictMatch) confidence() float64 {
	c := map[string]float64{"HIGH": 0.8, "MEDIUM": 0.65, "LOW": 0.45}[m.Entry.Confidence]
	if m.Fuzzy {
		c -= 0.1
	}
	return c
}

// propose fills a mapping proposal from a match.
func (m recordsDictMatch) propose(p *mapProposal) {
	e := m.Entry
	p.Source = "records_dictionary"
	how := ""
	if m.Fuzzy {
		how = " (matched “" + e.Display + "” after normalising abbreviations, amount words and word order)"
	}
	if m.Ambiguous {
		p.Status, p.Confidence, p.Target = "ambiguous", 0, ""
		p.Candidates = append([]string{}, m.Candidates...)
		p.Rationale = "Records header dictionary: “" + p.Header + "” is ambiguous — choose" + how + "."
		if e.Note != "" {
			p.Rationale += " " + e.Note
		}
		return
	}
	p.Target, p.Status, p.Confidence = e.Target, "proposed", m.confidence()
	p.Rationale = "Records header dictionary: “" + e.Display + "” → " + e.Target + " (" + e.Concept + ", " + e.Confidence +
		" confidence, research, unverified)" + how + "."
	if e.Note != "" {
		p.Rationale += " " + e.Note
	}
}

// ---------- read-only view ----------

const (
	recordsDictDefaultLimit = 100
	recordsDictMaxLimit     = 500
)

// handleRecordsDictionary lists the dictionary with filters (q, kind, lang,
// script, confidence, target, ambiguous) and offset/limit paging.
func (s *Server) handleRecordsDictionary(w http.ResponseWriter, r *http.Request, _ params, _ *authCtx) *apiError {
	q := r.URL.Query()
	text := strings.TrimSpace(q.Get("q"))
	if len(text) > 120 {
		return errf(http.StatusBadRequest, "invalid_query", "q is limited to 120 characters")
	}
	limit, offset := recordsDictDefaultLimit, 0
	if v := q.Get("limit"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 || n > recordsDictMaxLimit {
			return errf(http.StatusBadRequest, "invalid_limit", "limit must be 1 to %d", recordsDictMaxLimit)
		}
		limit = n
	}
	if v := q.Get("offset"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 0 {
			return errf(http.StatusBadRequest, "invalid_offset", "offset must be a non-negative integer")
		}
		offset = n
	}
	norm, low := mapLabel(text), strings.ToLower(text)
	ambF := q.Get("ambiguous")
	match := func(e recordsDictEntry) bool {
		for _, f := range [][2]string{{"kind", e.Kind}, {"lang", e.Lang}, {"script", e.Script}, {"confidence", e.Confidence}, {"target", e.Target}} {
			if v := q.Get(f[0]); v != "" && v != f[1] {
				return false
			}
		}
		if (ambF == "1" && !e.Ambiguous) || (ambF == "0" && e.Ambiguous) {
			return false
		}
		return text == "" || strings.Contains(e.Label, norm) || strings.Contains(e.Target, low) || strings.Contains(e.Concept, low)
	}
	page := []recordsDictEntry{}
	matched := 0
	for _, e := range recordsDict.entries {
		if !match(e) {
			continue
		}
		if matched >= offset && len(page) < limit {
			page = append(page, e)
		}
		matched++
	}
	d := recordsDict.doc
	writeJSON(w, http.StatusOK, map[string]any{"version": d.Version, "provenance": d.Provenance, "note": d.Note,
		"source_sha256": d.SourceSHA256, "languages": d.Languages, "counts": d.Counts, "total": len(recordsDict.entries),
		"matched": matched, "offset": offset, "limit": limit, "entries": page,
		"precedence": []string{"template", "synonym", "canonical", "dictionary", "records_dictionary", "suggestion"}})
	return nil
}
