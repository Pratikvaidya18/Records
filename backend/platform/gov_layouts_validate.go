// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"sort"
	"strings"
	"time"
	"unicode"

	"interim-registers/render"
	"interim-registers/statutory"
	"interim-registers/workforce"
)

// ---------- validation ----------

type govIssue struct {
	Level   string `json:"level"` // error | warning | info
	Code    string `json:"code"`
	Field   string `json:"field,omitempty"`
	Message string `json:"message"`
}

func govNewIssue(level, code, field, msg string) govIssue {
	return govIssue{Level: level, Code: code, Field: field, Message: msg}
}

var govColKeyRe = regexp.MustCompile(`^[a-z0-9_]{1,16}$`)

// unsafeText rejects control characters and text a spreadsheet would treat
// as a formula (the builder's XLSX output must never carry one).
func govUnsafeText(s string) string {
	for _, r := range s {
		if unicode.IsControl(r) {
			return "contains a control character"
		}
	}
	if t := strings.TrimSpace(s); t != "" && strings.ContainsRune("=+@", rune(t[0])) {
		return "starts with " + string(t[0]) + " (a spreadsheet formula character)"
	}
	return ""
}

// structuralIssues checks the draft against the schema and the governance
// rules (no inspection, no rendering).
func (s *Server) govStructuralIssues(l GovLayout) []govIssue {
	d := l.Draft
	e := d.Entry
	out := govCheckDraftSafety(&d)
	acts, states := s.govScopeOptions()
	req := func(v, field, label string) {
		if strings.TrimSpace(v) == "" {
			out = append(out, govNewIssue("error", "required", field, label+" is required."))
		}
	}
	text := func(v, field, label string) {
		if why := govUnsafeText(v); why != "" {
			out = append(out, govNewIssue("error", "unsafe_text", field, label+" "+why+"."))
		}
		// Title and footer lines carry the prescribed notes verbatim, which
		// can be long; headings and labels stay short enough to print.
		limit := govMaxLayoutLabelLen
		if strings.HasPrefix(field, "entry.title_lines") || strings.HasPrefix(field, "entry.footer_lines") {
			limit = govMaxLayoutLineLen
		}
		if len(v) > limit {
			out = append(out, govNewIssue("error", "too_long", field, fmt.Sprintf("%s is longer than %d characters.", label, limit)))
		}
	}
	req(e.Title, "entry.title", "The register title")
	text(e.Title, "entry.title", "The register title")
	req(e.FormCode, "entry.form_code", "The form number (for example Form XIII)")
	text(e.FormCode, "entry.form_code", "The form number")
	req(e.ActCode, "entry.act_code", "The Act")
	if e.ActCode != "" && acts[e.ActCode] == "" {
		out = append(out, govNewIssue("error", "unknown_act", "entry.act_code", "Choose an Act from the list; "+e.ActCode+" is not one the engine applies."))
	}
	req(e.State, "entry.state", "The state (or Central)")
	if e.State != "" && !contains(states, e.State) {
		out = append(out, govNewIssue("error", "unknown_state", "entry.state", "Choose a state from the list; "+e.State+" is not one the engine applies."))
	}
	if !contains(govRegimes, e.Regime) {
		out = append(out, govNewIssue("error", "invalid_regime", "entry.regime", "Choose old law (pre-code), Labour Codes or either."))
	}
	if !contains(govKinds, e.Kind) {
		out = append(out, govNewIssue("error", "invalid_kind", "entry.kind", "Choose the document kind (register, return, notice…)."))
	}
	if !contains(govFrequencies, e.Frequency) {
		out = append(out, govNewIssue("error", "invalid_frequency", "entry.frequency", "Choose how often it is prepared."))
	}
	if !contains(govDocTypes, d.DocType) {
		out = append(out, govNewIssue("error", "invalid_doc_type", "doc_type", "Choose statutory, client or hybrid."))
	}
	if len(e.EstTypes) == 0 {
		out = append(out, govNewIssue("error", "required", "entry.establishment_types", "Choose at least one establishment type it applies to."))
	}
	for _, t := range e.EstTypes {
		if !contains(govEstTypes, t) {
			out = append(out, govNewIssue("error", "invalid_establishment_type", "entry.establishment_types", "Unknown establishment type "+t+"."))
		}
	}
	for _, v := range []struct{ d, f string }{{e.ValidFrom, "entry.valid_from"}, {e.ValidTo, "entry.valid_to"}} {
		if v.d != "" && !validDate(v.d) {
			out = append(out, govNewIssue("error", "invalid_date", v.f, "Dates must be real dates (YYYY-MM-DD)."))
		}
	}
	if e.ValidFrom != "" && e.ValidTo != "" && e.ValidTo < e.ValidFrom {
		out = append(out, govNewIssue("error", "date_order", "entry.valid_to", "Effective to is before effective from."))
	}
	for i, t := range e.TitleLines {
		text(t, fmt.Sprintf("entry.title_lines[%d]", i), "A title line")
	}
	for i, t := range e.FooterLines {
		text(t, fmt.Sprintf("entry.footer_lines[%d]", i), "A footer line")
	}
	for i, h := range e.HeaderFields {
		f := fmt.Sprintf("entry.header_fields[%d]", i)
		req(h.Label, f, "A header field label")
		text(h.Label, f, "A header field label")
		if h.Binding == "" {
			out = append(out, govNewIssue("error", "missing_binding", f, fmt.Sprintf("Header %q has no field. Choose one.", h.Label)))
		}
	}
	if len(e.Columns) == 0 {
		out = append(out, govNewIssue("error", "no_columns", "entry.columns", "Add at least one column (or a block of columns)."))
	}
	keys := map[string]bool{}
	numbers := map[string]bool{}
	for i, c := range e.Columns {
		f := fmt.Sprintf("entry.columns[%d]", i)
		name := c.Label
		if name == "" {
			name = fmt.Sprintf("column %d", i+1)
		}
		if !govColKeyRe.MatchString(c.Key) || keys[c.Key] {
			out = append(out, govNewIssue("error", "invalid_key", f, fmt.Sprintf("Column %q needs a unique key.", name)))
		}
		keys[c.Key] = true
		req(c.Label, f+".label", fmt.Sprintf("The heading of column %d", i+1))
		text(c.Label, f+".label", fmt.Sprintf("Heading %q", name))
		text(c.Group, f+".group", fmt.Sprintf("Group of %q", name))
		text(c.Number, f+".number", fmt.Sprintf("Number of %q", name))
		if c.Number != "" {
			if numbers[c.Number] {
				out = append(out, govNewIssue("warning", "duplicate_number", f+".number", fmt.Sprintf("Column number %s is used twice.", c.Number)))
			}
			numbers[c.Number] = true
		}
		switch {
		case c.Binding == "":
			out = append(out, govNewIssue("error", "missing_binding", f+".binding", fmt.Sprintf("Column %q has no field. Choose a field, a calculation or 'filled by hand'.", name)))
		case c.Confidence < 1:
			out = append(out, govNewIssue("error", "unconfirmed_binding", f+".binding", fmt.Sprintf("Column %q has a suggested field (%s). Confirm it or choose another.", name, c.Binding)))
		}
		if loc := d.LocalLabels[c.Key]; loc != "" {
			text(loc, f+".local_label", fmt.Sprintf("The local-language heading of %q", name))
		}
	}
	if len(d.LocalLabels) > 0 {
		if _, ok := govLanguages[d.LocalLanguage]; !ok {
			out = append(out, govNewIssue("error", "unsupported_language", "local_language", "Choose the second language of the bilingual headings."))
		}
		for k := range d.LocalLabels {
			if !keys[k] {
				out = append(out, govNewIssue("warning", "orphan_label", "local_labels", "A local-language heading belongs to a column that no longer exists; it is ignored."))
			}
		}
	}
	out = append(out, govTranslationIssues(d, text)...)
	if err := d.Page.Setup().Validate(); err != nil {
		out = append(out, govNewIssue("error", "invalid_page", "page", "Page setup: "+err.Error()+"."))
	}
	if d.Page.Orientation != "portrait" && d.Page.Orientation != "landscape" {
		out = append(out, govNewIssue("error", "invalid_page", "page.orientation", "Choose portrait or landscape."))
	}
	if !d.Page.RepeatHeaders && e.Kind == "register" {
		out = append(out, govNewIssue("error", "repeat_headers_required", "page.repeat_headers", "Registers repeat the column headings on every page; this cannot be switched off."))
	}
	// Legal headings: a copied statutory format's headings are its legal text.
	if l.Base != nil {
		base := map[string]workforce.Column{}
		for _, c := range l.Base.Columns {
			base[c.Key] = c
		}
		for _, c := range e.Columns {
			if b, ok := base[c.Key]; ok && strings.TrimSpace(b.Label) != c.Label && b.Label != "" {
				out = append(out, govNewIssue("warning", "legal_heading_changed", "entry.columns."+c.Key,
					fmt.Sprintf("The prescribed heading %q was changed to %q. This is a statutory modification: it stays a draft until the sandbox and an independent checker approve it.", truncate(b.Label, 60), truncate(c.Label, 60))))
			}
			delete(base, c.Key)
		}
		for _, b := range l.Base.Columns {
			if _, gone := base[b.Key]; gone {
				out = append(out, govNewIssue("warning", "legal_column_removed", "entry.columns",
					fmt.Sprintf("The prescribed column %q was removed from the original format.", truncate(b.Label, 60))))
			}
		}
	}
	if len(d.Tests) == 0 {
		out = append(out, govNewIssue("error", "no_tests", "tests", "Add at least one test case (a synthetic month with expected values)."))
	}
	ids := map[string]bool{}
	for i, t := range d.Tests {
		f := fmt.Sprintf("tests[%d]", i)
		if t.ID == "" || ids[t.ID] {
			out = append(out, govNewIssue("error", "invalid_test", f, "Each test case needs a unique id."))
		}
		ids[t.ID] = true
		if !govValidTestDataset(t.Dataset) {
			out = append(out, govNewIssue("error", "invalid_test", f, fmt.Sprintf("Test %q: choose a synthetic dataset.", t.Name)))
		}
		if _, ok := govDemoSet().location(t.Location); !ok {
			out = append(out, govNewIssue("error", "invalid_test", f, fmt.Sprintf("Test %q: choose a demo location.", t.Name)))
		}
		if !validPeriod(t.Period) {
			out = append(out, govNewIssue("error", "invalid_test", f, fmt.Sprintf("Test %q: the wage month must be YYYY-MM.", t.Name)))
		}
		for _, x := range t.Expect {
			if !keys[x.Column] || x.Row < 1 {
				out = append(out, govNewIssue("error", "invalid_test", f, fmt.Sprintf("Test %q: an expected value points at row %d of a column that does not exist.", t.Name, x.Row)))
			}
		}
	}
	out = append(out, govCanvasIssues(e)...)
	return out
}

// ---------- inspection and tests ----------

type govInspector interface {
	Inspect(ctx context.Context, req workforce.RenderRequest) (*statutory.Inspection, error)
}

type govTestResult struct {
	ID       string            `json:"id"`
	Name     string            `json:"name"`
	Kind     string            `json:"kind"`
	Passed   bool              `json:"passed"`
	Failures []string          `json:"failures"`
	Rows     int               `json:"rows"`
	Missing  int               `json:"missing"`
	Pages    int               `json:"pages"`
	PageSize string            `json:"page_size"`
	Blockers []render.Blocker  `json:"blockers"`
	Cells    [][]string        `json:"cells,omitempty"`
	Columns  []string          `json:"columns,omitempty"`
	Hash     string            `json:"output_hash"`
	Values   map[string]string `json:"-"`
}

func (s *Server) govRunTest(ctx context.Context, ins govInspector, entry workforce.FormatEntry, page GovLayoutPage, t GovLayoutTest) govTestResult {
	tr := govTestResult{ID: t.ID, Name: t.Name, Kind: t.Kind, Failures: []string{}, Blockers: []render.Blocker{}}
	req, err := govDemoSet().request(entry, t)
	if err != nil {
		tr.Failures = append(tr.Failures, err.Error())
		return tr
	}
	in, err := ins.Inspect(statutory.WithPageSetup(ctx, page.Setup()), req)
	if err != nil {
		var be *render.BlockedError
		if errors.As(err, &be) {
			tr.Blockers = be.Blockers
		}
		tr.Failures = append(tr.Failures, "The register could not be planned: "+err.Error())
		return tr
	}
	tr.Rows, tr.Missing, tr.Pages, tr.PageSize, tr.Blockers = len(in.Rows), len(in.Missing), in.Pages, in.PageSize, in.Blockers
	for _, c := range in.Columns {
		tr.Columns = append(tr.Columns, c.Key)
	}
	tr.Cells = in.Rows
	tr.Hash = govHashJSON(map[string]any{"columns": tr.Columns, "rows": in.Rows, "header": in.Header, "totals": in.Totals})
	for _, b := range in.Blockers {
		tr.Failures = append(tr.Failures, fmt.Sprintf("Cannot be printed: %s (%s)", b.Message, b.Code))
	}
	if t.ExpectRows != nil && *t.ExpectRows != len(in.Rows) {
		tr.Failures = append(tr.Failures, fmt.Sprintf("Expected %d rows, the register has %d.", *t.ExpectRows, len(in.Rows)))
	}
	colIdx := map[string]int{}
	for i, c := range in.Columns {
		colIdx[c.Key] = i
	}
	for _, x := range t.Expect {
		ci, ok := colIdx[x.Column]
		if !ok {
			tr.Failures = append(tr.Failures, fmt.Sprintf("Column %s is not on the register.", x.Column))
			continue
		}
		if x.Row < 1 || x.Row > len(in.Rows) {
			tr.Failures = append(tr.Failures, fmt.Sprintf("Row %d does not exist (the register has %d rows).", x.Row, len(in.Rows)))
			continue
		}
		got := ""
		if ci < len(in.Rows[x.Row-1]) {
			got = in.Rows[x.Row-1][ci]
		}
		if got != x.Value {
			want := x.Value
			if want == "" {
				want = "(blank)"
			}
			if got == "" {
				got = "(blank)"
			}
			tr.Failures = append(tr.Failures, fmt.Sprintf("Row %d, %s: expected %s, printed %s.", x.Row, in.Columns[ci].Label, want, got))
		}
	}
	tr.Passed = len(tr.Failures) == 0
	return tr
}

type govLayoutValidation struct {
	OK          bool                   `json:"ok"`
	Revision    int                    `json:"revision"`
	Hash        string                 `json:"hash"`
	Issues      []govIssue             `json:"issues"`
	Tests       []govTestResult        `json:"tests"`
	Missing     []govMissingByColumn   `json:"missing_bindings"`
	Overflow    []render.Blocker       `json:"overflow"`
	PageSize    string                 `json:"page_size"`
	Pages       int                    `json:"pages"`
	Counts      map[string]int         `json:"counts"`
	Inspectable bool                   `json:"inspectable"`
	CheckedAt   time.Time              `json:"checked_at"`
	Note        string                 `json:"note"`
	Entry       *workforce.FormatEntry `json:"-"`
}

type govMissingByColumn struct {
	Column  string `json:"column"`
	Binding string `json:"binding"`
	Reason  string `json:"reason"`
	Count   int    `json:"count"`
}

func (s *Server) govValidateLayout(ctx context.Context, l GovLayout) govLayoutValidation {
	v := govLayoutValidation{Revision: l.Revision, Hash: l.Hash, Issues: s.govStructuralIssues(l), Tests: []govTestResult{}, Missing: []govMissingByColumn{},
		Overflow: []render.Blocker{}, CheckedAt: s.now(),
		Note: "Passing these checks proves the layout prints and matches its test values on synthetic data. It does not prove legal correctness; an independent checker reviews that."}
	entry := govBuildEntry(l, "builder_draft")
	ins, ok := s.rend.(govInspector)
	v.Inspectable = ok
	if !ok {
		v.Issues = append(v.Issues, govNewIssue("error", "renderer_unavailable", "", "The statutory renderer's dry run is not available on this server, so tests could not run."))
	} else if len(l.Draft.Entry.Columns) > 0 {
		miss := map[string]*govMissingByColumn{}
		var order []string
		workbookSeen := map[string]bool{}
		var workbook []render.Blocker
		for _, t := range l.Draft.Tests {
			tr := s.govRunTest(ctx, ins, entry, l.Draft.Page, t)
			v.Tests = append(v.Tests, tr)
			if v.PageSize == "" && tr.PageSize != "" {
				v.PageSize, v.Pages = tr.PageSize, tr.Pages
			}
			for _, b := range tr.Blockers {
				if strings.HasPrefix(b.Code, "XLSX_") { // the Excel workbook cannot be built: not an overflow
					if !workbookSeen[b.Message] {
						workbookSeen[b.Message] = true
						workbook = append(workbook, b)
					}
					continue
				}
				v.Overflow = append(v.Overflow, b)
			}
			req, err := govDemoSet().request(entry, t)
			if err != nil {
				continue
			}
			in, err := ins.Inspect(statutory.WithPageSetup(ctx, l.Draft.Page.Setup()), req)
			if err != nil {
				continue
			}
			for _, m := range in.Missing {
				k := m.Column + "|" + m.Binding
				if miss[k] == nil {
					miss[k] = &govMissingByColumn{Column: m.Column, Binding: m.Binding, Reason: m.Reason}
					order = append(order, k)
				}
				miss[k].Count++
			}
		}
		for _, k := range order {
			v.Missing = append(v.Missing, *miss[k])
		}
		want := l.Draft.Page.Size
		if want == "A4" && strings.HasPrefix(strings.ToLower(v.PageSize), "a3") {
			v.Issues = append(v.Issues, govNewIssue("warning", "page_size_escalated", "page.size",
				fmt.Sprintf("The columns do not fit on A4, so the renderer used %s. Nothing is shrunk or cut off; remove or narrow columns to keep A4.", v.PageSize)))
		}
		for _, b := range workbook {
			v.Issues = append(v.Issues, govNewIssue("error", "workbook_failed", "entry", b.Message+" ("+b.Code+"). The register would fail to preview, run in the sandbox or release."))
		}
		if len(v.Overflow) > 0 {
			v.Issues = append(v.Issues, govNewIssue("error", "overflow", "entry.columns", "The register cannot be printed without cutting off text: "+v.Overflow[0].Message))
		}
		for _, tr := range v.Tests {
			if !tr.Passed {
				v.Issues = append(v.Issues, govNewIssue("error", "test_failed", "tests", fmt.Sprintf("Test %q failed: %s", tr.Name, strings.Join(tr.Failures, " "))))
			}
		}
	}
	v.Counts = map[string]int{}
	for _, i := range v.Issues {
		v.Counts[i.Level]++
	}
	v.OK = v.Counts["error"] == 0
	sort.SliceStable(v.Issues, func(i, j int) bool { return govLevelRank(v.Issues[i].Level) < govLevelRank(v.Issues[j].Level) })
	return v
}

func govLevelRank(l string) int {
	switch l {
	case "error":
		return 0
	case "warning":
		return 1
	}
	return 2
}

func (s *Server) handleGovValidateLayout(w http.ResponseWriter, r *http.Request, p params, a *authCtx) *apiError {
	if e := govGuard(a); e != nil {
		return e
	}
	l, e := s.govGetLayout(p["id"])
	if e != nil {
		return e
	}
	ctx, cancel := context.WithTimeout(r.Context(), 60*time.Second)
	defer cancel()
	v := s.govValidateLayout(ctx, l)
	for i := range v.Tests { // keep the response small: cells are for the sandbox
		if len(v.Tests[i].Cells) > 5 { // a sample for "expect this value"; the sandbox keeps the full output hash
			v.Tests[i].Cells = v.Tests[i].Cells[:5]
		}
	}
	writeJSON(w, http.StatusOK, v)
	return nil
}
