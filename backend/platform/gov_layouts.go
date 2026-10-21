// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

// GOV01 register and layout builder: drafts with autosave history, column
// blocks, the canonical field picker, safe calculations, page setup,
// validation with stored test cases, and server-side preview through the
// real statutory renderer on synthetic data.

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode"

	"interim-registers/library"
	"interim-registers/render"
	"interim-registers/statutory"
	"interim-registers/workforce"
)

const (
	govMaxLayoutColumns  = 120
	govMaxLayoutHeader   = 40
	govMaxLayoutLines    = 12
	govMaxLayoutTests    = 20
	govMaxLayoutExpect   = 60
	govMaxLayoutHistory  = 60
	govMaxLayoutLabelLen = 200
	govMaxLayoutLineLen  = 1000
)

// ---------- picker: fields, operations, blocks ----------

type govColumnBlock struct {
	ID          string             `json:"id"`
	Label       string             `json:"label"`
	Description string             `json:"description"`
	Columns     []workforce.Column `json:"columns"`
}

func govCol(label, binding, group string) workforce.Column {
	return workforce.Column{Label: label, Binding: binding, Group: group, Confidence: 1}
}

var govBlocks = func() []govColumnBlock {
	att := []workforce.Column{}
	for n := 1; n <= 31; n++ {
		c := govCol(strconv.Itoa(n), fmt.Sprintf("att.day:%d", n), "Attendance on each day of the month")
		c.Repeat = "days"
		att = append(att, c)
	}
	att = append(att, govCol("Days present", "op.count:att=P", ""), govCol("Days worked", "month.days_worked", ""))
	return []govColumnBlock{
		{ID: "employee_identity", Label: "Employee identity", Description: "Serial number, code, name, father's or husband's name, sex, age, designation and date of joining.",
			Columns: []workforce.Column{govCol("Sl. No.", "calc.serial", ""), govCol("Employee code", "emp.code", ""), govCol("Name of employee", "emp.name", ""),
				govCol("Father's / husband's name", "emp.father_or_spouse", ""), govCol("Sex", "emp.gender", ""), govCol("Age", "calc.age", ""),
				govCol("Designation", "emp.designation", ""), govCol("Date of joining", "emp.doj", "")}},
		{ID: "attendance_days", Label: "Attendance days 1–31", Description: "One column per day of the month (days after the month's end print blank), then days present (counted) and days worked.",
			Columns: att},
		{ID: "wage_components", Label: "Wage components", Description: "Earnings (basic, DA, HRA, overtime, others), gross, deductions (PF, ESI, PT, advances), total deductions and net wages paid.",
			Columns: []workforce.Column{govCol("Basic", "earn.basic", "Wages earned"), govCol("Dearness allowance", "earn.da", "Wages earned"),
				govCol("Basic + DA", "op.sum:earn.basic,earn.da", "Wages earned"), govCol("HRA", "earn.hra", "Wages earned"),
				govCol("Overtime wages", "earn.ot_wages", "Wages earned"), govCol("Other allowances", "calc.allowances", "Wages earned"),
				govCol("Gross wages", "calc.total_earnings", "Wages earned"), govCol("Provident fund", "deduct.pf", "Deductions"),
				govCol("ESI", "deduct.esi", "Deductions"), govCol("Professional tax", "deduct.pt", "Deductions"), govCol("Advances", "deduct.advance", "Deductions"),
				govCol("Total deductions", "calc.total_deductions", "Deductions"), govCol("Net wages paid", "month.net_paid", "")}},
		{ID: "payment_signature", Label: "Payment and signature", Description: "Date and mode of payment and the employee's signature or thumb impression.",
			Columns: []workforce.Column{govCol("Date of payment", "month.payment_date", ""), govCol("Mode of payment", "month.payment_mode", ""),
				govCol("Signature or thumb impression of employee", "sign.employee", "")}},
		{ID: "social_security", Label: "PF and ESI numbers", Description: "UAN, PF account number and ESI insurance number.",
			Columns: []workforce.Column{govCol("UAN", "emp.uan", ""), govCol("PF account number", "emp.pf_no", ""), govCol("ESI insurance number", "emp.esi_no", "")}},
		{ID: "leave_account", Label: "Earned leave account", Description: "Earned leave opening balance, earned in the month, taken and closing balance.",
			Columns: []workforce.Column{govCol("Opening balance", "leave.EL.opening", "Earned leave"), govCol("Earned", "leave.EL.earned", "Earned leave"),
				govCol("Taken", "leave.EL", "Earned leave"), govCol("Closing balance", "leave.EL.closing", "Earned leave")}},
		{ID: "inspector_remarks", Label: "Inspector's remarks", Description: "A column left blank by design for the inspector to fill by hand.",
			Columns: []workforce.Column{govCol("Remarks of the Inspector", library.BlankByDesign, "")}},
	}
}()

var govHeaderPresets = []workforce.HeaderField{
	{Label: "Name of the establishment", Binding: "loc.name"}, {Label: "Address", Binding: "loc.address"},
	{Label: "Name of the employer", Binding: "org.name"}, {Label: "Wage period", Binding: "calc.period_from_to"},
	{Label: "Registration number", Binding: "loc.registrations.se"},
}

var (
	govKinds       = []string{"register", "return", "notice", "card", "slip", "statement"}
	govFrequencies = []string{"monthly", "event", "annual", "once"}
	govRegimes     = []string{"pre_code", "labour_code", "any"}
	govDocTypes    = []string{"statutory", "client", "hybrid"}
	govEstTypes    = []string{"shop", "commercial", "factory", "contractor_site", "bocw_site"}
	govLanguages   = map[string]string{"kn": "Kannada", "hi": "Hindi", "mr": "Marathi", "ta": "Tamil", "te": "Telugu", "gu": "Gujarati", "bn": "Bengali", "ml": "Malayalam", "pa": "Punjabi", "or": "Odia"}
)

func (s *Server) govScopeOptions() (acts map[string]string, states []string) {
	acts = map[string]string{}
	st := map[string]bool{}
	for _, e := range s.gov.baseLib.All() {
		if acts[e.ActCode] == "" || len(e.Act) < len(acts[e.ActCode]) {
			acts[e.ActCode] = e.Act
		}
		st[e.State] = true
	}
	for k := range st {
		states = append(states, k)
	}
	sort.Strings(states)
	return acts, states
}

func (s *Server) handleGovFields(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	if e := govGuard(a); e != nil {
		return e
	}
	acts, states := s.govScopeOptions()
	writeJSON(w, http.StatusOK, map[string]any{
		"fields": library.Fields(), "operations": library.Operations, "attendance_codes": library.AttendanceCodes,
		"blocks": govBlocks, "header_presets": govHeaderPresets,
		"scope": map[string]any{"acts": acts, "states": states, "kinds": govKinds, "frequencies": govFrequencies, "regimes": govRegimes,
			"doc_types": govDocTypes, "establishment_types": govEstTypes, "languages": govLanguages, "inspections": govInspections,
			"print_profiles": statutory.PrintProfiles},
		"standard_margins_mm": statutory.StandardMarginsMM,
		"note":                "Every field comes from the canonical binding grammar. Calculations are typed operations from a fixed list; nothing an author types is ever run as code.",
	})
	return nil
}

func (s *Server) handleGovTestDatasets(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	if e := govGuard(a); e != nil {
		return e
	}
	writeJSON(w, http.StatusOK, govDemoSet().view())
	return nil
}

func (s *Server) handleGovOrgs(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	if e := govGuard(a); e != nil {
		return e
	}
	orgs, err := s.repo.GovOrgs()
	if err != nil {
		return repoErr(err)
	}
	out := []map[string]string{}
	for _, o := range orgs {
		if o.Kind != "platform" {
			out = append(out, map[string]string{"id": o.ID, "name": o.Name, "kind": o.Kind})
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": out})
	return nil
}

// ---------- create / import ----------

type govCreateLayoutReq struct {
	Start       string `json:"start"` // blank | copy (a library format) | layout (a builder layout)
	FormatID    string `json:"format_id"`
	LayoutID    string `json:"layout_id"`
	Title       string `json:"title"`
	Scope       string `json:"scope"`
	TargetOrgID string `json:"target_org_id"`
	// Replace publishes the copy under the source format's own id (to fix
	// a catalogue format, e.g. one without data bindings). It is never the
	// default: ConfirmReplace must repeat the format id, and the result
	// still goes through review before it replaces anything.
	Replace        bool   `json:"replace"`
	ConfirmReplace string `json:"confirm_replace"`
}

func (s *Server) govNewLayout(a *authCtx, entry workforce.FormatEntry, origin GovLayoutOrigin, base *workforce.FormatEntry, scope, target string) (GovLayout, *apiError) {
	if scope == "" {
		scope = "global"
	}
	l := GovLayout{ID: newID("lay_"), FormatID: "rb-" + govRandomHex(5), Scope: scope, Origin: origin, Base: base, Status: "draft",
		CreatedBy: a.User.ID, CreatedName: govActorName(a), CreatedAt: s.now(), UpdatedAt: s.now()}
	if e := s.govApplyScope(&l, scope, target); e != nil {
		return l, e
	}
	entry.ID = l.FormatID
	if entry.Orientation == "" {
		entry.Orientation = "landscape"
	}
	for i := range entry.Columns {
		if entry.Columns[i].Key == "" {
			entry.Columns[i].Key = fmt.Sprintf("c%02d", i+1)
		}
	}
	l.Draft = GovLayoutDraft{DocType: "statutory", Entry: entry, Page: GovLayoutPage{Size: "auto", Orientation: entry.Orientation, RepeatHeaders: true, WatermarkZone: "centre"},
		Tests: []GovLayoutTest{{ID: "t1", Name: "Bengaluru demo month", Kind: "positive", Dataset: "demo", Location: "Bengaluru HQ office", Period: "2026-09", Expect: []GovLayoutTestValue{}}}}
	if base == nil {
		l.Draft.DocType = "client"
	}
	l.Revision = 1
	l.Hash = govHashJSON(l.Draft)
	l.History = []GovLayoutRevision{{Revision: 1, Hash: l.Hash, SavedAt: l.CreatedAt, SavedBy: a.User.ID, SavedName: govActorName(a), Note: "Created (" + origin.Kind + ")", Draft: l.Draft}}
	return l, nil
}

func govRandomHex(n int) string {
	t := randomToken(n * 2)
	var b strings.Builder
	for _, r := range strings.ToLower(t) {
		if (r >= '0' && r <= '9') || (r >= 'a' && r <= 'f') {
			b.WriteRune(r)
		}
	}
	h := sha256Hex([]byte(t + b.String()))
	return h[:n*2]
}

func (s *Server) govApplyScope(l *GovLayout, scope, target string) *apiError {
	switch scope {
	case "global":
		l.Scope, l.TargetOrgID, l.TargetOrgName = "global", "", ""
	case "org":
		o, err := s.repo.Org(target)
		if err != nil || o.Kind == "platform" {
			return errf(http.StatusUnprocessableEntity, "invalid_target_org", "choose the organisation this format is for")
		}
		l.Scope, l.TargetOrgID, l.TargetOrgName = "org", o.ID, o.Name
	default:
		return errf(http.StatusUnprocessableEntity, "invalid_scope", "scope must be global or org")
	}
	return nil
}

func (s *Server) handleGovCreateLayout(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	if e := govGuard(a); e != nil {
		return e
	}
	var req govCreateLayoutReq
	if e := decodeJSON(r, &req); e != nil {
		return e
	}
	var entry workforce.FormatEntry
	var base *workforce.FormatEntry
	origin := GovLayoutOrigin{Kind: req.Start}
	switch req.Start {
	case "blank", "":
		origin.Kind = "blank"
		entry = workforce.FormatEntry{Title: strings.TrimSpace(req.Title), Regime: "pre_code", Kind: "register", Frequency: "monthly", Language: "en",
			Orientation: "landscape", EstTypes: []string{}, Columns: []workforce.Column{}, HeaderFields: []workforce.HeaderField{}, TitleLines: []string{}, FooterLines: []string{}}
		if entry.Title == "" {
			entry.Title = "Untitled register"
		}
	case "copy":
		src, ok := s.gov.global.Get(req.FormatID)
		if !ok {
			return errf(http.StatusUnprocessableEntity, "unknown_format", "choose an existing format to start from")
		}
		entry = govCloneEntry(src)
		b := govCloneEntry(src)
		base = &b
		origin.FormatID = src.ID
		if t := strings.TrimSpace(req.Title); t != "" {
			entry.Title = t
		}
	case "layout":
		src, e := s.govGetLayout(req.LayoutID)
		if e != nil {
			return errf(http.StatusUnprocessableEntity, "unknown_layout", "choose an existing layout to start from")
		}
		entry = govCloneEntry(src.Draft.Entry)
		b := govCloneEntry(src.Draft.Entry)
		base = &b
		origin.LayoutID, origin.FormatID = src.ID, src.FormatID
		if t := strings.TrimSpace(req.Title); t != "" {
			entry.Title = t
		}
		if req.Replace {
			return errf(http.StatusBadRequest, "invalid_start", "a builder layout is changed by editing it, not by replacing it")
		}
		l, e := s.govNewLayout(a, entry, origin, base, req.Scope, req.TargetOrgID)
		if e != nil {
			return e
		}
		govCopyDraftSettings(&l, src)
		if err := s.repo.GovMutate(func(g *govState) error { g.Layouts[l.ID] = l; return nil }); err != nil {
			return repoErr(err)
		}
		writeJSON(w, http.StatusCreated, s.govLayoutView(l))
		return nil
	default:
		return errf(http.StatusBadRequest, "invalid_start", "start must be blank, copy or layout (use /gov/layouts/import for a workbook)")
	}
	if req.Replace && base == nil {
		return errf(http.StatusBadRequest, "invalid_start", "only a copied format can replace its original")
	}
	if req.Replace && req.ConfirmReplace != base.ID {
		return errf(http.StatusBadRequest, "confirm_replace", "replacing the original is a separate action: confirm it by repeating the format id %s", base.ID)
	}
	l, e := s.govNewLayout(a, entry, origin, base, req.Scope, req.TargetOrgID)
	if e != nil {
		return e
	}
	if req.Replace {
		l.FormatID, l.ReplacesBase, l.Draft.Entry.ID = base.ID, true, base.ID
		l.Draft.DocType = "statutory"
		l.Hash = govHashJSON(l.Draft)
		l.History[0].Hash, l.History[0].Draft, l.History[0].Note = l.Hash, l.Draft, "Started to fix catalogue format "+base.ID
	}
	var existing string
	err := s.repo.GovMutate(func(g *govState) error {
		if req.Replace {
			for _, x := range g.Layouts {
				if x.ReplacesBase && x.FormatID == l.FormatID && x.Status != "archived" {
					existing = x.ID
					return ErrConflict
				}
			}
		}
		g.Layouts[l.ID] = l
		return nil
	})
	if existing != "" {
		return &apiError{Status: http.StatusConflict, Code: "already_fixing", Msg: "a draft already fixes this format; open it instead", Extra: map[string]any{"layout_id": existing}}
	}
	if err != nil {
		return repoErr(err)
	}
	writeJSON(w, http.StatusCreated, s.govLayoutView(l))
	return nil
}

// handleGovEditPublished opens a new draft revision from a published
// version of this layout, so an edit starts from what is in force.
func (s *Server) handleGovEditPublished(w http.ResponseWriter, r *http.Request, p params, a *authCtx) *apiError {
	if e := govGuard(a); e != nil {
		return e
	}
	var req struct {
		PublicationID    string `json:"publication_id"`
		ExpectedRevision int    `json:"expected_revision"`
	}
	if e := decodeJSON(r, &req); e != nil {
		return e
	}
	var out GovLayout
	var ae *apiError
	err := s.repo.GovMutate(func(g *govState) error {
		l, ok := g.Layouts[p["id"]]
		if !ok {
			return ErrNotFound
		}
		if req.ExpectedRevision != l.Revision {
			ae = &apiError{Status: http.StatusConflict, Code: "stale_revision", Msg: "someone saved a newer revision; reload first", Extra: map[string]any{"current_revision": l.Revision}}
			return ErrConflict
		}
		var pub *GovLibraryPublication
		for i := range g.Publications {
			if g.Publications[i].ID == req.PublicationID && g.Publications[i].LayoutID == l.ID {
				pub = &g.Publications[i]
			}
		}
		if pub == nil {
			ae = errf(http.StatusUnprocessableEntity, "unknown_publication", "choose a published version of this layout")
			return ErrConflict
		}
		var src *GovLayoutRevision
		for i := range l.History {
			if l.History[i].Revision == pub.Revision {
				src = &l.History[i]
			}
		}
		if src == nil {
			ae = errf(http.StatusConflict, "history_pruned", "the draft of version %d is no longer in the history; edit the current draft instead", pub.Version)
			return ErrConflict
		}
		l.Draft, l.Hash, l.Revision, l.UpdatedAt = src.Draft, src.Hash, l.Revision+1, s.now()
		l.History = append(l.History, GovLayoutRevision{Revision: l.Revision, Hash: l.Hash, SavedAt: l.UpdatedAt, SavedBy: a.User.ID, SavedName: govActorName(a),
			Note: fmt.Sprintf("New draft from published version %d", pub.Version), Draft: l.Draft})
		g.Layouts[l.ID] = l
		out = l
		return nil
	})
	if ae != nil {
		return ae
	}
	if err != nil {
		return repoErr(err)
	}
	writeJSON(w, http.StatusOK, s.govLayoutView(out))
	return nil
}

func govCloneEntry(e workforce.FormatEntry) workforce.FormatEntry {
	e.Columns = append([]workforce.Column(nil), e.Columns...)
	e.HeaderFields = append([]workforce.HeaderField(nil), e.HeaderFields...)
	e.TitleLines = append([]string(nil), e.TitleLines...)
	e.FooterLines = append([]string(nil), e.FooterLines...)
	e.EstTypes = append([]string(nil), e.EstTypes...)
	e.Inspections = append([]string(nil), e.Inspections...)
	e.Notes = append([]string(nil), e.Notes...)
	e.HeaderRows = append([]int(nil), e.HeaderRows...)
	if e.Columns == nil {
		e.Columns = []workforce.Column{}
	}
	if e.EstTypes == nil {
		e.EstTypes = []string{}
	}
	return e
}

// importSuggestions maps common printed headings to canonical fields. A
// suggestion is only a starting point: it carries confidence below 1 and
// must be confirmed by the author before validation passes.
var govImportSuggestions = []struct {
	re      *regexp.Regexp
	binding string
}{
	{regexp.MustCompile(`\b(sl|s|sr)\.?\s*no\b|serial`), "calc.serial"},
	{regexp.MustCompile(`father|husband|spouse`), "emp.father_or_spouse"},
	{regexp.MustCompile(`name of (the )?(employee|worker|workman|person)|^name$|employee name`), "emp.name"},
	{regexp.MustCompile(`(employee|emp|token|ticket)\.? ?(code|no|id)`), "emp.code"},
	{regexp.MustCompile(`designation|category|occupation`), "emp.designation"},
	{regexp.MustCompile(`date of (entry|joining|appointment)`), "emp.doj"},
	{regexp.MustCompile(`date of birth`), "emp.dob"},
	{regexp.MustCompile(`^age\b`), "calc.age"},
	{regexp.MustCompile(`\bsex\b|gender`), "emp.gender"},
	{regexp.MustCompile(`\buan\b`), "emp.uan"},
	{regexp.MustCompile(`esi.*(no|number)|insurance no`), "emp.esi_no"},
	{regexp.MustCompile(`\bbasic\b`), "earn.basic"},
	{regexp.MustCompile(`dearness|\bd\.?a\.?$`), "earn.da"},
	{regexp.MustCompile(`house rent|\bh\.?r\.?a\b`), "earn.hra"},
	{regexp.MustCompile(`over ?time.*(wage|amount|earning)`), "earn.ot_wages"},
	{regexp.MustCompile(`gross|total (earnings|wages)`), "calc.total_earnings"},
	{regexp.MustCompile(`provident|\bp\.?f\.?\b`), "deduct.pf"},
	{regexp.MustCompile(`\be\.?s\.?i\.?\b`), "deduct.esi"},
	{regexp.MustCompile(`professional tax|\bp\.?t\.?\b`), "deduct.pt"},
	{regexp.MustCompile(`total deduction`), "calc.total_deductions"},
	{regexp.MustCompile(`net (amount|wages|pay)`), "month.net_paid"},
	{regexp.MustCompile(`date of payment`), "month.payment_date"},
	{regexp.MustCompile(`days? worked|no\.? of days`), "month.days_worked"},
	{regexp.MustCompile(`signature|thumb`), "sign.employee"},
	{regexp.MustCompile(`remarks?`), "month.remarks"},
}

func govSuggestBinding(label string) (string, float64) {
	l := strings.ToLower(strings.Join(strings.Fields(label), " "))
	for _, f := range library.Fields() {
		if strings.EqualFold(f.Label, l) {
			return f.Binding, 0.8
		}
	}
	for _, s := range govImportSuggestions {
		if s.re.MatchString(l) {
			return s.binding, 0.6
		}
	}
	return "", 0
}

const govMaxImportBytes = 5 << 20

func (s *Server) handleGovImportLayout(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	if e := govGuard(a); e != nil {
		return e
	}
	// The cap covers the whole request: ParseMultipartForm spools parts past
	// its memory limit to temporary files without any bound of its own.
	r.Body = http.MaxBytesReader(w, r.Body, govMaxImportBytes+64<<10)
	if err := r.ParseMultipartForm(govMaxImportBytes); err != nil {
		return errf(http.StatusBadRequest, "invalid_upload", "expected multipart/form-data with a 'file' field of at most %d bytes", govMaxImportBytes)
	}
	f, fh, err := r.FormFile("file")
	if err != nil {
		return errf(http.StatusBadRequest, "invalid_upload", "missing file")
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, govMaxImportBytes+1))
	if err != nil || len(data) > govMaxImportBytes {
		return errf(http.StatusRequestEntityTooLarge, "too_large", "workbook exceeds %d bytes", govMaxImportBytes)
	}
	if !strings.HasSuffix(strings.ToLower(fh.Filename), ".xlsx") {
		return errf(http.StatusUnprocessableEntity, "invalid_file", "upload the owner's register as an .xlsx workbook")
	}
	form := map[string]string{}
	for _, k := range []string{"sheet", "heading_row", "group_row", "title", "scope", "target_org_id"} {
		form[k] = r.FormValue(k)
	}
	return s.govImportXLSX(w, a, data, fh.Filename, form)
}

// govImportXLSX lists a workbook's sheets (form["sheet"] empty) or creates a
// layout draft from one sheet's headings. Shared by the upload import and
// the template asset library (mapping studio).
func (s *Server) govImportXLSX(w http.ResponseWriter, a *authCtx, data []byte, fileName string, form map[string]string) *apiError {
	book, err := readXLSX(data, s.uploadLimits(a.Org.ID)) // workstream U: the uploading organisation's caps (D-028)
	if err != nil {
		return errf(http.StatusUnprocessableEntity, "invalid_file", "%v", err)
	}
	sheet := form["sheet"]
	if sheet == "" {
		var sheets []map[string]any
		for _, name := range book.Order {
			rows := book.Sheets[name]
			hr := govGuessHeadingRow(rows)
			preview := [][]string{}
			for i := 0; i < len(rows) && i < 14; i++ {
				var line []string
				for j := 0; j < len(rows[i]) && j < 24; j++ {
					line = append(line, rows[i][j].V)
				}
				preview = append(preview, line)
			}
			sheets = append(sheets, map[string]any{"name": name, "rows": len(rows), "heading_row": hr, "preview": preview})
		}
		writeJSON(w, http.StatusOK, map[string]any{"file_name": fileName, "sha256": sha256Hex(data), "sheets": sheets})
		return nil
	}
	rows, ok := book.Sheets[sheet]
	if !ok {
		return errf(http.StatusUnprocessableEntity, "invalid_sheet", "sheet %q not found", sheet)
	}
	hr, _ := strconv.Atoi(form["heading_row"])
	if hr <= 0 {
		hr = govGuessHeadingRow(rows)
	}
	if hr <= 0 || hr > len(rows) {
		return errf(http.StatusUnprocessableEntity, "invalid_heading_row", "choose the row that holds the column headings")
	}
	gr, _ := strconv.Atoi(form["group_row"])
	entry := workforce.FormatEntry{Regime: "pre_code", Kind: "register", Frequency: "monthly", Language: "en", Orientation: "landscape",
		EstTypes: []string{}, HeaderFields: []workforce.HeaderField{}, FooterLines: []string{}, TitleLines: []string{}}
	top := hr - 1
	if gr > 0 && gr < hr {
		top = gr - 1
	}
	for i := 0; i < top; i++ {
		var parts []string
		for _, c := range rows[i] {
			if t := strings.TrimSpace(c.V); t != "" {
				parts = append(parts, t)
			}
		}
		if len(parts) > 0 && len(entry.TitleLines) < govMaxLayoutLines {
			entry.TitleLines = append(entry.TitleLines, truncate(strings.Join(parts, " "), govMaxLayoutLabelLen))
		}
	}
	if len(entry.TitleLines) > 0 {
		entry.Title = entry.TitleLines[0]
	}
	if t := strings.TrimSpace(form["title"]); t != "" {
		entry.Title = t
	}
	if entry.Title == "" {
		entry.Title = "Imported register: " + sheet
	}
	group := ""
	for j, c := range rows[hr-1] {
		label := strings.TrimSpace(c.V)
		if gr > 0 && gr < hr && j < len(rows[gr-1]) {
			if g := strings.TrimSpace(rows[gr-1][j].V); g != "" {
				group = g
			}
		}
		if label == "" {
			continue
		}
		if len(entry.Columns) >= govMaxLayoutColumns {
			break
		}
		b, conf := govSuggestBinding(label)
		entry.Columns = append(entry.Columns, workforce.Column{Key: fmt.Sprintf("c%02d", len(entry.Columns)+1), Label: truncate(label, govMaxLayoutLabelLen),
			Group: group, Number: strconv.Itoa(len(entry.Columns) + 1), Binding: b, Confidence: conf, Col: j + 1, Cell: colName(j) + strconv.Itoa(hr)})
	}
	if len(entry.Columns) == 0 {
		return errf(http.StatusUnprocessableEntity, "no_headings", "row %d of %s has no headings", hr, sheet)
	}
	l, e := s.govNewLayout(a, entry, GovLayoutOrigin{Kind: "import", FileName: truncate(fileName, 120), FileSHA256: sha256Hex(data), Sheet: sheet}, nil,
		form["scope"], form["target_org_id"])
	if e != nil {
		return e
	}
	if err := s.repo.GovMutate(func(g *govState) error { g.Layouts[l.ID] = l; return nil }); err != nil {
		return repoErr(err)
	}
	writeJSON(w, http.StatusCreated, s.govLayoutView(l))
	return nil
}

// guessHeadingRow picks the first row with the most text cells among the
// first 40 rows (1-based; 0 when the sheet is empty).
func govGuessHeadingRow(rows [][]xcell) int {
	best, bestN := 0, 1
	for i := 0; i < len(rows) && i < 40; i++ {
		n := 0
		for _, c := range rows[i] {
			if t := strings.TrimSpace(c.V); t != "" && !c.Numeric {
				n++
			}
		}
		if n > bestN {
			best, bestN = i+1, n
		}
	}
	return best
}

// ---------- read ----------

type govLayoutSummary struct {
	ID          string    `json:"id"`
	FormatID    string    `json:"format_id"`
	Title       string    `json:"title"`
	ActCode     string    `json:"act_code"`
	State       string    `json:"state"`
	FormCode    string    `json:"form_code"`
	DocType     string    `json:"doc_type"`
	Scope       string    `json:"scope"`
	TargetOrg   string    `json:"target_org_name,omitempty"`
	Columns     int       `json:"columns"`
	Revision    int       `json:"revision"`
	Status      string    `json:"status"`
	Published   int       `json:"published_version"`
	UpdatedAt   time.Time `json:"updated_at"`
	CreatedName string    `json:"created_by_name"`
	OriginKind  string    `json:"origin"`
}

func govPublishedVersion(g *govState, formatID string) (int, int) {
	active, latest := 0, 0
	for _, p := range g.Publications {
		if p.FormatID != formatID {
			continue
		}
		if p.Version > latest {
			latest = p.Version
		}
		if p.Status == "active" {
			active = p.Version
		}
	}
	return active, latest
}

func (s *Server) handleGovListLayouts(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	if e := govGuard(a); e != nil {
		return e
	}
	out := []govLayoutSummary{}
	s.repo.GovRead(func(g *govState) {
		for _, l := range g.Layouts {
			if l.Status == "archived" && r.URL.Query().Get("archived") != "1" {
				continue
			}
			active, _ := govPublishedVersion(g, l.FormatID)
			e := l.Draft.Entry
			out = append(out, govLayoutSummary{ID: l.ID, FormatID: l.FormatID, Title: e.Title, ActCode: e.ActCode, State: e.State, FormCode: e.FormCode,
				DocType: l.Draft.DocType, Scope: l.Scope, TargetOrg: l.TargetOrgName, Columns: len(e.Columns), Revision: l.Revision, Status: l.Status,
				Published: active, UpdatedAt: l.UpdatedAt, CreatedName: l.CreatedName, OriginKind: l.Origin.Kind})
		}
	})
	sort.Slice(out, func(i, j int) bool { return out[i].UpdatedAt.After(out[j].UpdatedAt) })
	writeJSON(w, http.StatusOK, map[string]any{"items": out})
	return nil
}

func (s *Server) govLayoutView(l GovLayout) map[string]any {
	hist := make([]map[string]any, 0, len(l.History))
	for i := len(l.History) - 1; i >= 0; i-- {
		h := l.History[i]
		hist = append(hist, map[string]any{"revision": h.Revision, "hash": h.Hash, "saved_at": h.SavedAt, "saved_by_name": h.SavedName, "note": h.Note,
			"columns": len(h.Draft.Entry.Columns)})
	}
	var pubs []GovLibraryPublication
	var releases []map[string]any
	s.repo.GovRead(func(g *govState) {
		for _, p := range g.Publications {
			if p.FormatID == l.FormatID {
				p.Entry = workforce.FormatEntry{}
				pubs = append(pubs, p)
			}
		}
		for _, rel := range g.Releases {
			for _, it := range rel.Items {
				if it.Kind == "layout" && it.ID == l.ID {
					releases = append(releases, map[string]any{"id": rel.ID, "title": rel.Title, "status": rel.Status, "revision": it.Revision,
						"current": it.Hash == l.Hash})
				}
			}
		}
	})
	if pubs == nil {
		pubs = []GovLibraryPublication{}
	}
	if releases == nil {
		releases = []map[string]any{}
	}
	return map[string]any{"id": l.ID, "format_id": l.FormatID, "scope": l.Scope, "target_org_id": l.TargetOrgID, "target_org_name": l.TargetOrgName,
		"origin": l.Origin, "base_format": l.Base != nil, "draft": l.Draft, "revision": l.Revision, "hash": l.Hash, "status": l.Status,
		"history": hist, "publications": pubs, "releases": releases, "created_by_name": l.CreatedName, "created_at": l.CreatedAt, "updated_at": l.UpdatedAt,
		"printed_entry": govBuildEntry(l, "builder_draft")}
}

func (s *Server) govGetLayout(id string) (GovLayout, *apiError) {
	var l GovLayout
	var ok bool
	s.repo.GovRead(func(g *govState) { l, ok = g.Layouts[id] })
	if !ok {
		return l, errNotFoundAPI
	}
	return l, nil
}

func (s *Server) handleGovGetLayout(w http.ResponseWriter, r *http.Request, p params, a *authCtx) *apiError {
	if e := govGuard(a); e != nil {
		return e
	}
	l, e := s.govGetLayout(p["id"])
	if e != nil {
		return e
	}
	writeJSON(w, http.StatusOK, s.govLayoutView(l))
	return nil
}

// ---------- save (autosave), restore, archive ----------

type govSaveLayoutReq struct {
	ExpectedRevision int             `json:"expected_revision"`
	Draft            *GovLayoutDraft `json:"draft"`
	Scope            string          `json:"scope"`
	TargetOrgID      string          `json:"target_org_id"`
	Note             string          `json:"note"`
}

// checkDraftSafety rejects what can never be saved: oversized drafts,
// bindings outside the grammar (including any attempt at an expression)
// and spreadsheet-formula text. Incomplete drafts are saved; validation
// reports what is missing.
func govCheckDraftSafety(d *GovLayoutDraft) []govIssue {
	var out []govIssue
	e := &d.Entry
	if len(e.Columns) > govMaxLayoutColumns || len(e.HeaderFields) > govMaxLayoutHeader || len(e.TitleLines) > govMaxLayoutLines ||
		len(e.FooterLines) > govMaxLayoutLines || len(d.Tests) > govMaxLayoutTests {
		out = append(out, govNewIssue("error", "too_large", "", fmt.Sprintf("A layout may have at most %d columns, %d header fields, %d title or footer lines and %d test cases.", govMaxLayoutColumns, govMaxLayoutHeader, govMaxLayoutLines, govMaxLayoutTests)))
	}
	for i, c := range e.Columns {
		if !library.ValidBinding(c.Binding) {
			out = append(out, govNewIssue("error", "invalid_binding", fmt.Sprintf("columns[%d]", i), fmt.Sprintf("Column %q: %q is not a field or an approved calculation. Choose a field from the list.", c.Label, truncate(c.Binding, 80))))
		}
	}
	for i, h := range e.HeaderFields {
		if !library.ValidBinding(h.Binding) {
			out = append(out, govNewIssue("error", "invalid_binding", fmt.Sprintf("header_fields[%d]", i), fmt.Sprintf("Header %q: %q is not a field. Choose one from the list.", h.Label, truncate(h.Binding, 80))))
		}
	}
	if a := d.Applies; a != nil {
		if len(a.LocationIDs) > 500 || len(a.Contractors) > 200 {
			out = append(out, govNewIssue("error", "too_large", "applies", "A layout may name at most 500 locations and 200 contractors."))
		}
		for _, id := range a.LocationIDs {
			if !govLocIDRe.MatchString(id) {
				out = append(out, govNewIssue("error", "invalid_location", "applies.location_ids", "A location id is not valid."))
				break
			}
		}
		for _, c := range a.Contractors {
			if strings.TrimSpace(c) == "" || len(c) > 200 || govUnsafeText(c) != "" {
				out = append(out, govNewIssue("error", "invalid_contractor", "applies.contractors", "A contractor name is empty, too long or not plain text."))
				break
			}
		}
	}
	for _, t := range d.Tests {
		if len(t.Expect) > govMaxLayoutExpect {
			out = append(out, govNewIssue("error", "too_large", "tests", fmt.Sprintf("A test case may check at most %d cells.", govMaxLayoutExpect)))
		}
	}
	return out
}

func (s *Server) handleGovSaveLayout(w http.ResponseWriter, r *http.Request, p params, a *authCtx) *apiError {
	if e := govGuard(a); e != nil {
		return e
	}
	var req govSaveLayoutReq
	if e := decodeJSON(r, &req); e != nil {
		return e
	}
	if req.Draft == nil {
		return errf(http.StatusBadRequest, "invalid_draft", "draft is required")
	}
	govNormaliseDraft(req.Draft)
	if bad := govCheckDraftSafety(req.Draft); len(bad) > 0 {
		return &apiError{Status: http.StatusUnprocessableEntity, Code: "unsafe_draft", Msg: bad[0].Message, Extra: map[string]any{"issues": bad}}
	}
	// Resolve the target org before taking the store lock (applyScope reads orgs).
	var scoped GovLayout
	if req.Scope != "" {
		if e := s.govApplyScope(&scoped, req.Scope, req.TargetOrgID); e != nil {
			return e
		}
	}
	var out GovLayout
	var conflict *apiError
	err := s.repo.GovMutate(func(g *govState) error {
		l, ok := g.Layouts[p["id"]]
		if !ok {
			return ErrNotFound
		}
		if l.Status == "archived" {
			conflict = errf(http.StatusConflict, "archived", "this layout is archived")
			return ErrConflict
		}
		if req.ExpectedRevision != l.Revision {
			conflict = &apiError{Status: http.StatusConflict, Code: "stale_revision", Msg: "someone saved a newer revision; reload and compare before saving again",
				Extra: map[string]any{"current_revision": l.Revision, "current_hash": l.Hash}}
			return ErrConflict
		}
		if req.Scope != "" && (req.Scope != l.Scope || req.TargetOrgID != l.TargetOrgID) {
			l.Scope, l.TargetOrgID, l.TargetOrgName = scoped.Scope, scoped.TargetOrgID, scoped.TargetOrgName
		}
		req.Draft.Entry.ID = l.FormatID
		h := govHashJSON(req.Draft)
		scopeChanged := g.Layouts[p["id"]].Scope != l.Scope || g.Layouts[p["id"]].TargetOrgID != l.TargetOrgID
		if h == l.Hash && !scopeChanged {
			out = l
			return nil
		}
		l.Draft, l.Hash, l.Revision, l.UpdatedAt = *req.Draft, h, l.Revision+1, s.now()
		l.History = append(l.History, GovLayoutRevision{Revision: l.Revision, Hash: h, SavedAt: l.UpdatedAt, SavedBy: a.User.ID, SavedName: govActorName(a),
			Note: truncate(strings.TrimSpace(req.Note), 200), Draft: l.Draft})
		if len(l.History) > govMaxLayoutHistory { // keep the first revision and the latest ones
			l.History = append(l.History[:1], l.History[len(l.History)-govMaxLayoutHistory+1:]...)
		}
		g.Layouts[l.ID] = l
		out = l
		return nil
	})
	if conflict != nil {
		return conflict
	}
	if err != nil {
		return repoErr(err)
	}
	writeJSON(w, http.StatusOK, s.govLayoutView(out))
	return nil
}

// normaliseDraft trims text and fills defaults; it never changes meaning.
func govNormaliseDraft(d *GovLayoutDraft) {
	e := &d.Entry
	e.Title = strings.TrimSpace(e.Title)
	e.FormCode = strings.TrimSpace(e.FormCode)
	e.ActCode = strings.ToLower(strings.TrimSpace(e.ActCode))
	e.State = strings.TrimSpace(e.State)
	if e.Columns == nil {
		e.Columns = []workforce.Column{}
	}
	if e.EstTypes == nil {
		e.EstTypes = []string{}
	}
	if e.HeaderFields == nil {
		e.HeaderFields = []workforce.HeaderField{}
	}
	for i := range e.Columns {
		c := &e.Columns[i]
		c.Label, c.Group, c.Number, c.Key = strings.TrimSpace(c.Label), strings.TrimSpace(c.Group), strings.TrimSpace(c.Number), strings.TrimSpace(c.Key)
		if strings.HasPrefix(c.Binding, "att.day:") {
			c.Repeat = "days"
		} else if c.Repeat == "days" {
			c.Repeat = ""
		}
	}
	if d.Tests == nil {
		d.Tests = []GovLayoutTest{}
	}
	for i := range d.Tests {
		if d.Tests[i].Expect == nil {
			d.Tests[i].Expect = []GovLayoutTestValue{}
		}
	}
	if d.Page.Size == "" {
		d.Page.Size = "auto"
	}
	if d.Page.WatermarkZone == "" {
		d.Page.WatermarkZone = "centre"
	}
	e.Orientation = d.Page.Orientation
}

func (s *Server) handleGovLayoutRevision(w http.ResponseWriter, r *http.Request, p params, a *authCtx) *apiError {
	if e := govGuard(a); e != nil {
		return e
	}
	l, e := s.govGetLayout(p["id"])
	if e != nil {
		return e
	}
	rev, _ := strconv.Atoi(p["rev"])
	for _, h := range l.History {
		if h.Revision == rev {
			writeJSON(w, http.StatusOK, h)
			return nil
		}
	}
	return errNotFoundAPI
}

func (s *Server) handleGovRestoreLayout(w http.ResponseWriter, r *http.Request, p params, a *authCtx) *apiError {
	if e := govGuard(a); e != nil {
		return e
	}
	var req struct {
		Revision         int `json:"revision"`
		ExpectedRevision int `json:"expected_revision"`
	}
	if e := decodeJSON(r, &req); e != nil {
		return e
	}
	var out GovLayout
	var conflict *apiError
	err := s.repo.GovMutate(func(g *govState) error {
		l, ok := g.Layouts[p["id"]]
		if !ok {
			return ErrNotFound
		}
		if req.ExpectedRevision != l.Revision {
			conflict = &apiError{Status: http.StatusConflict, Code: "stale_revision", Msg: "someone saved a newer revision; reload first",
				Extra: map[string]any{"current_revision": l.Revision}}
			return ErrConflict
		}
		var src *GovLayoutRevision
		for i := range l.History {
			if l.History[i].Revision == req.Revision {
				src = &l.History[i]
			}
		}
		if src == nil {
			return ErrNotFound
		}
		l.Draft, l.Hash, l.Revision, l.UpdatedAt = src.Draft, src.Hash, l.Revision+1, s.now()
		l.History = append(l.History, GovLayoutRevision{Revision: l.Revision, Hash: l.Hash, SavedAt: l.UpdatedAt, SavedBy: a.User.ID, SavedName: govActorName(a),
			Note: fmt.Sprintf("Restored revision %d", req.Revision), Draft: l.Draft})
		g.Layouts[l.ID] = l
		out = l
		return nil
	})
	if conflict != nil {
		return conflict
	}
	if err != nil {
		return repoErr(err)
	}
	writeJSON(w, http.StatusOK, s.govLayoutView(out))
	return nil
}

func (s *Server) handleGovArchiveLayout(w http.ResponseWriter, r *http.Request, p params, a *authCtx) *apiError {
	if e := govGuard(a); e != nil {
		return e
	}
	var conflict *apiError
	err := s.repo.GovMutate(func(g *govState) error {
		l, ok := g.Layouts[p["id"]]
		if !ok {
			return ErrNotFound
		}
		if active, _ := govPublishedVersion(g, l.FormatID); active > 0 {
			conflict = errf(http.StatusConflict, "published", "a published layout cannot be archived; roll its release back first")
			return ErrConflict
		}
		for _, rel := range g.Releases {
			if rel.Status == "in_review" || rel.Status == "approved" {
				for _, it := range rel.Items {
					if it.ID == l.ID {
						conflict = errf(http.StatusConflict, "in_release", "this layout is in release %s awaiting a decision", rel.Title)
						return ErrConflict
					}
				}
			}
		}
		l.Status, l.UpdatedAt = "archived", s.now()
		g.Layouts[l.ID] = l
		return nil
	})
	if conflict != nil {
		return conflict
	}
	if err != nil {
		return repoErr(err)
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

// ---------- printed entry ----------

// buildEntry is the catalogue entry a layout prints as: bilingual headings
// joined with " / ", builder provenance, the page orientation.
func govBuildEntry(l GovLayout, status string) workforce.FormatEntry {
	e := govCloneEntry(l.Draft.Entry)
	e.ID = l.FormatID
	if e.Kind == "" {
		e.Kind = "register"
	}
	if e.Frequency == "" {
		e.Frequency = "monthly"
	}
	lang := "en"
	for i := range e.Columns {
		c := &e.Columns[i]
		if loc := strings.TrimSpace(l.Draft.LocalLabels[c.Key]); loc != "" && l.Draft.LocalLanguage != "" {
			c.Label = c.Label + " / " + loc
			lang = "en+" + l.Draft.LocalLanguage
		}
		if c.Binding != "" {
			c.Confidence = 1
		}
	}
	e.Language = lang
	e.Orientation = l.Draft.Page.Orientation
	if e.Orientation == "" {
		e.Orientation = "landscape"
	}
	e.Source = workforce.FormatSource{Type: "builder", Origin: "records_builder", SHA256: l.Origin.FileSHA256, Sheet: l.Origin.Sheet,
		Cite: "Records register builder layout " + l.ID}
	if l.Origin.Kind == "copy" {
		e.Source.Cite += " (started from " + l.Origin.FormatID + ")"
	}
	e.Status = status
	e.Notes = append(e.Notes, "Document type: "+l.Draft.DocType+". Built with the Records register builder; maker-checker reviewed before publication.")
	e.DataStartRow, e.HeaderRows = 0, nil
	for i := range e.Columns {
		e.Columns[i].Col, e.Columns[i].Cell = 0, ""
	}
	return e
}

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
	for _, t := range e.Inspections {
		if !contains(govInspections, t) {
			out = append(out, govNewIssue("error", "invalid_inspection", "entry.inspections", "Unknown inspection "+truncate(t, 30)+"."))
		}
	}
	text(e.RuleRef, "entry.rule_ref", "The rule reference")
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
	if !statutory.ValidSignatoryCapacity(e.SignatoryCapacity) { // workstream O1 (D-025)
		out = append(out, govNewIssue("error", "invalid_signatory", "entry.signatory_capacity", "Choose employer, manager, occupier, contractor or principal employer's representative."))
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
		if c.WidthMM != 0 && (c.WidthMM < 5 || c.WidthMM > 150) {
			out = append(out, govNewIssue("error", "invalid_width", f+".width_mm", fmt.Sprintf("The width of %q must be between 5 and 150 mm (or empty).", name)))
		}
		if c.Total != "" && c.Total != "sum" && c.Total != "none" {
			out = append(out, govNewIssue("error", "invalid_total", f+".total", fmt.Sprintf("Choose automatic, sum or no total for %q.", name)))
		}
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
	if err := d.Page.setup().Validate(); err != nil {
		out = append(out, govNewIssue("error", "invalid_page", "page", "Page setup: "+err.Error()+"."))
	}
	if _, ok := statutory.PrintProfileByID(d.Page.PrintProfile); d.Page.PrintProfile != "" && !ok {
		out = append(out, govNewIssue("error", "invalid_page", "page.print_profile", "Choose one of the print profiles."))
	}
	if j := d.Entry.JoiningDates; j != "" && j != "site" && j != "establishment" { // phase 2 A (R07.14): employee_transfers.go
		out = append(out, govNewIssue("error", "invalid_page", "entry.joining_dates", "Choose which joining and leaving dates the register prints: of the establishment or of this site."))
	}
	if d.Page.SplitWide != "" && d.Page.SplitWide != "auto" && d.Page.SplitWide != "never" {
		out = append(out, govNewIssue("error", "invalid_page", "page.split_wide", "Choose whether a register too wide for A3 may print in parts."))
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
	Parts    int               `json:"parts,omitempty"` // >1: printed in parts across pages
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
	in, err := ins.Inspect(govRenderPage(ctx, &page), req)
	if err != nil {
		var be *render.BlockedError
		if errors.As(err, &be) {
			tr.Blockers = be.Blockers
		}
		tr.Failures = append(tr.Failures, "The register could not be planned: "+err.Error())
		return tr
	}
	tr.Rows, tr.Missing, tr.Pages, tr.PageSize, tr.Blockers, tr.Parts = len(in.Rows), len(in.Missing), in.Pages, in.PageSize, in.Blockers, in.Parts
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
	v := govLayoutValidation{Revision: l.Revision, Hash: l.Hash, Issues: append(s.govStructuralIssues(l), s.govAppliesIssues(l)...), Tests: []govTestResult{}, Missing: []govMissingByColumn{},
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
		for _, t := range l.Draft.Tests {
			tr := s.govRunTest(ctx, ins, entry, l.Draft.Page, t)
			v.Tests = append(v.Tests, tr)
			if v.PageSize == "" && tr.PageSize != "" {
				v.PageSize, v.Pages = tr.PageSize, tr.Pages
			}
			for _, b := range tr.Blockers {
				v.Overflow = append(v.Overflow, b)
			}
			req, err := govDemoSet().request(entry, t)
			if err != nil {
				continue
			}
			in, err := ins.Inspect(govRenderPage(ctx, &l.Draft.Page), req)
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
		for _, tr := range v.Tests {
			if tr.Parts > 1 {
				v.Issues = append(v.Issues, govNewIssue("warning", "printed_in_parts", "entry.columns",
					fmt.Sprintf("The columns are too wide for one A3 page, so the register prints in %d parts; each part repeats the serial number and the employee. Remove or narrow columns to print it in one part.", tr.Parts)))
				break
			}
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

// ---------- preview (real renderer, synthetic data) ----------

func (s *Server) handleGovPreviewLayout(w http.ResponseWriter, r *http.Request, p params, a *authCtx) *apiError {
	if e := govGuard(a); e != nil {
		return e
	}
	l, e := s.govGetLayout(p["id"])
	if e != nil {
		return e
	}
	var req struct {
		TestID   string `json:"test_id"`
		Dataset  string `json:"dataset"`
		Location string `json:"location"`
		Period   string `json:"period"`
		Format   string `json:"format"` // pdf (default) | png (first page image)
	}
	if e := decodeJSON(r, &req); e != nil {
		return e
	}
	t := GovLayoutTest{Dataset: req.Dataset, Location: req.Location, Period: req.Period}
	if req.TestID != "" {
		found := false
		for _, x := range l.Draft.Tests {
			if x.ID == req.TestID {
				t, found = x, true
			}
		}
		if !found {
			return errf(http.StatusUnprocessableEntity, "unknown_test", "test case not found")
		}
	}
	if t.Dataset == "" {
		t.Dataset = "demo"
	}
	if !govValidTestDataset(t.Dataset) {
		return errf(http.StatusUnprocessableEntity, "invalid_dataset", "choose a synthetic dataset")
	}
	if bad := govCheckDraftSafety(&l.Draft); len(bad) > 0 {
		return &apiError{Status: http.StatusUnprocessableEntity, Code: "unsafe_draft", Msg: bad[0].Message}
	}
	if len(l.Draft.Entry.Columns) == 0 && len(l.Draft.Entry.HeaderFields) == 0 {
		return errf(http.StatusUnprocessableEntity, "no_columns", "add columns before previewing")
	}
	rr, err := govDemoSet().request(govBuildEntry(l, "builder_draft"), t)
	if err != nil {
		return errf(http.StatusUnprocessableEntity, "invalid_test", "%v", err)
	}
	select {
	case s.previewSem <- struct{}{}:
		defer func() { <-s.previewSem }()
	default:
		w.Header().Set("Retry-After", "5")
		return errf(http.StatusTooManyRequests, "preview_busy", "previews are busy; try again in a few seconds")
	}
	ctx, cancel := context.WithTimeout(r.Context(), 90*time.Second)
	defer cancel()
	rr.PreparedAt = s.now()
	res, err := safeRender(govRenderPage(ctx, &l.Draft.Page), s.rend, rr)
	if err != nil {
		var be *render.BlockedError
		if errors.As(err, &be) {
			return &apiError{Status: http.StatusUnprocessableEntity, Code: "render_blocked", Msg: "The renderer refused this layout: " + be.Blockers[0].Message,
				Extra: map[string]any{"blockers": be.Blockers}}
		}
		return errf(http.StatusBadGateway, "render_failed", "preview could not be rendered: %v", err)
	}
	if len(res.PDF) == 0 {
		return errf(http.StatusBadGateway, "render_failed", "renderer returned no PDF")
	}
	if req.Format == "png" {
		png, err := govFirstPagePNG(ctx, res.PDF)
		if err != nil {
			return errf(http.StatusNotImplemented, "png_unavailable", "a page image could not be made on this server (%v); open the PDF instead", err)
		}
		w.Header().Set("Content-Type", "image/png")
		w.Header().Set("X-Preview-Pages", strconv.Itoa(res.Pages))
		w.Header().Set("X-Missing-Count", strconv.Itoa(len(res.Missing)))
		w.Header().Set("X-Content-SHA256", res.PDFSHA256)
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(png)
		return nil
	}
	w.Header().Set("Content-Type", "application/pdf")
	w.Header().Set("Content-Disposition", `inline; filename="`+sanitizeName(l.FormatID)+`-draft-preview.pdf"`)
	w.Header().Set("X-Preview-Pages", strconv.Itoa(res.Pages))
	w.Header().Set("X-Missing-Count", strconv.Itoa(len(res.Missing)))
	w.Header().Set("X-Content-SHA256", res.PDFSHA256)
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(res.PDF)
	return nil
}

// ---------- diff ----------

type govLayoutChange struct {
	Kind   string `json:"kind"`
	Key    string `json:"key,omitempty"`
	Label  string `json:"label"`
	Before string `json:"before,omitempty"`
	After  string `json:"after,omitempty"`
}

// diffDrafts lists what changed from a to b in plain language.
func govDiffDrafts(a, b GovLayoutDraft) []govLayoutChange {
	out := []govLayoutChange{}
	add := func(kind, key, label, before, after string) {
		out = append(out, govLayoutChange{Kind: kind, Key: key, Label: label, Before: before, After: after})
	}
	ea, eb := a.Entry, b.Entry
	for _, f := range []struct{ name, x, y string }{
		{"Title", ea.Title, eb.Title}, {"Form number", ea.FormCode, eb.FormCode}, {"Act", ea.ActCode, eb.ActCode}, {"State", ea.State, eb.State},
		{"Regime", ea.Regime, eb.Regime}, {"Kind", ea.Kind, eb.Kind}, {"Frequency", ea.Frequency, eb.Frequency},
		{"Effective from", ea.ValidFrom, eb.ValidFrom}, {"Effective to", ea.ValidTo, eb.ValidTo}, {"Document type", a.DocType, b.DocType},
		{"Establishment types", strings.Join(ea.EstTypes, ", "), strings.Join(eb.EstTypes, ", ")},
		{"Title lines", strings.Join(ea.TitleLines, " | "), strings.Join(eb.TitleLines, " | ")},
		{"Footer lines", strings.Join(ea.FooterLines, " | "), strings.Join(eb.FooterLines, " | ")},
		{"Signatory capacity", ea.SignatoryCapacity, eb.SignatoryCapacity}, // workstream O1 (D-025)
		{"Second language", a.LocalLanguage, b.LocalLanguage},
		{"Page", fmt.Sprintf("%s %s", a.Page.Size, a.Page.Orientation), fmt.Sprintf("%s %s", b.Page.Size, b.Page.Orientation)},
	} {
		if f.x != f.y {
			add("scope", "", f.name, f.x, f.y)
		}
	}
	ca := map[string]int{}
	for i, c := range ea.Columns {
		ca[c.Key] = i
	}
	cb := map[string]int{}
	for i, c := range eb.Columns {
		cb[c.Key] = i
	}
	for i, c := range eb.Columns {
		j, ok := ca[c.Key]
		if !ok {
			add("column_added", c.Key, c.Label, "", c.Binding)
			continue
		}
		o := ea.Columns[j]
		if o.Label != c.Label {
			add("label_changed", c.Key, c.Label, o.Label, c.Label)
		}
		if o.Binding != c.Binding {
			add("binding_changed", c.Key, c.Label, o.Binding, c.Binding)
		}
		if o.Group != c.Group {
			add("group_changed", c.Key, c.Label, o.Group, c.Group)
		}
		if o.Number != c.Number {
			add("number_changed", c.Key, c.Label, o.Number, c.Number)
		}
		if a.LocalLabels[c.Key] != b.LocalLabels[c.Key] {
			add("local_label_changed", c.Key, c.Label, a.LocalLabels[c.Key], b.LocalLabels[c.Key])
		}
		if j != i {
			add("moved", c.Key, c.Label, strconv.Itoa(j+1), strconv.Itoa(i+1))
		}
	}
	for _, c := range ea.Columns {
		if _, ok := cb[c.Key]; !ok {
			add("column_removed", c.Key, c.Label, c.Binding, "")
		}
	}
	if govHashJSON(ea.HeaderFields) != govHashJSON(eb.HeaderFields) {
		add("header_changed", "", "Header block", fmt.Sprintf("%d fields", len(ea.HeaderFields)), fmt.Sprintf("%d fields", len(eb.HeaderFields)))
	}
	if govHashJSON(a.Tests) != govHashJSON(b.Tests) {
		add("tests_changed", "", "Test cases", fmt.Sprintf("%d tests", len(a.Tests)), fmt.Sprintf("%d tests", len(b.Tests)))
	}
	return out
}

func (s *Server) handleGovLayoutDiff(w http.ResponseWriter, r *http.Request, p params, a *authCtx) *apiError {
	if e := govGuard(a); e != nil {
		return e
	}
	l, e := s.govGetLayout(p["id"])
	if e != nil {
		return e
	}
	pick := func(ref string) (GovLayoutDraft, string, bool) {
		switch ref {
		case "", "current":
			return l.Draft, fmt.Sprintf("revision %d (current)", l.Revision), true
		case "base":
			if l.Base == nil {
				return GovLayoutDraft{}, "", false
			}
			return GovLayoutDraft{DocType: l.Draft.DocType, Entry: *l.Base, Page: l.Draft.Page, Tests: l.Draft.Tests}, "original format " + l.Base.ID, true
		case "published":
			var pub *GovLibraryPublication
			s.repo.GovRead(func(g *govState) {
				for i := range g.Publications {
					if g.Publications[i].FormatID == l.FormatID && g.Publications[i].Status == "active" {
						x := g.Publications[i]
						pub = &x
					}
				}
			})
			if pub == nil {
				return GovLayoutDraft{}, "", false
			}
			for _, h := range l.History {
				if h.Revision == pub.Revision {
					return h.Draft, fmt.Sprintf("published version %d", pub.Version), true
				}
			}
			return GovLayoutDraft{}, "", false
		}
		n, err := strconv.Atoi(ref)
		if err != nil {
			return GovLayoutDraft{}, "", false
		}
		for _, h := range l.History {
			if h.Revision == n {
				return h.Draft, fmt.Sprintf("revision %d", n), true
			}
		}
		return GovLayoutDraft{}, "", false
	}
	q := r.URL.Query()
	from, fl, ok1 := pick(q.Get("from"))
	to, tl, ok2 := pick(q.Get("to"))
	if !ok1 || !ok2 {
		return errf(http.StatusNotFound, "not_found", "that version is not available")
	}
	writeJSON(w, http.StatusOK, map[string]any{"from": fl, "to": tl, "changes": govDiffDrafts(from, to)})
	return nil
}

// govFirstPagePNG rasterises page 1 of a preview PDF with poppler's
// pdftoppm (RECORDS_PDFTOPPM_PATH or PATH), for an inline page image that
// does not depend on the browser's PDF viewer.
func govFirstPagePNG(ctx context.Context, pdf []byte) ([]byte, error) {
	bin := os.Getenv("RECORDS_PDFTOPPM_PATH")
	if bin == "" {
		p, err := exec.LookPath("pdftoppm")
		if err != nil {
			return nil, errors.New("pdftoppm not installed")
		}
		bin = p
	}
	dir, err := os.MkdirTemp("", "gov-preview-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir)
	in := filepath.Join(dir, "in.pdf")
	if err := os.WriteFile(in, pdf, 0o600); err != nil {
		return nil, err
	}
	cctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	if out, err := exec.CommandContext(cctx, bin, "-png", "-r", "130", "-f", "1", "-l", "1", "-singlefile", in, filepath.Join(dir, "page")).CombinedOutput(); err != nil {
		return nil, fmt.Errorf("pdftoppm: %v %s", err, truncate(string(out), 200))
	}
	return os.ReadFile(filepath.Join(dir, "page.png"))
}

// govInspections are the inspections a register can be asked for in.
var govInspections = []string{"labour", "pf", "esi", "pt", "lwf", "factory", "bocw"}

var govLocIDRe = regexp.MustCompile(`^[A-Za-z0-9_-]{1,64}$`)

// govAppliesIssues checks a layout's location and contractor limits against
// its target organisation (read outside any store mutation).
func (s *Server) govAppliesIssues(l GovLayout) []govIssue {
	a := l.Draft.Applies
	if a == nil || (len(a.LocationIDs) == 0 && len(a.Contractors) == 0) {
		return nil
	}
	if l.Scope != "org" || l.TargetOrgID == "" {
		return []govIssue{govNewIssue("error", "applies_needs_org", "applies", "Limiting a layout to locations or contractors needs the layout to be for one organisation (scope).")}
	}
	locs, err := s.repo.ListLocations(l.TargetOrgID)
	if err != nil {
		return []govIssue{govNewIssue("error", "applies_unchecked", "applies", "The organisation's locations could not be read.")}
	}
	known, contractors := map[string]bool{}, map[string]bool{}
	for _, x := range locs {
		known[x.ID] = true
		if x.Contractor != "" {
			contractors[x.Contractor] = true
		}
	}
	var out []govIssue
	for _, id := range a.LocationIDs {
		if !known[id] {
			out = append(out, govNewIssue("error", "unknown_location", "applies.location_ids", "A chosen location is not one of "+l.TargetOrgName+"'s locations."))
			break
		}
	}
	for _, c := range a.Contractors {
		if !contractors[c] {
			out = append(out, govNewIssue("warning", "unknown_contractor", "applies.contractors", fmt.Sprintf("No location of %s names the contractor %q yet.", l.TargetOrgName, truncate(c, 60))))
		}
	}
	return out
}

// handleGovOrgLocations lists an organisation's locations and contractors
// for the builder's applicability step (GET /gov/orgs/{id}/locations).
func (s *Server) handleGovOrgLocations(w http.ResponseWriter, _ *http.Request, p params, a *authCtx) *apiError {
	if e := govGuard(a); e != nil {
		return e
	}
	locs, err := s.repo.ListLocations(p["id"])
	if err != nil {
		return repoErr(err)
	}
	out := make([]map[string]string, 0, len(locs))
	seen := map[string]bool{}
	var contractors []string
	for _, l := range locs {
		out = append(out, map[string]string{"id": l.ID, "name": l.Name, "state": l.State, "contractor": l.Contractor})
		if l.Contractor != "" && !seen[l.Contractor] {
			seen[l.Contractor] = true
			contractors = append(contractors, l.Contractor)
		}
	}
	sort.Strings(contractors)
	writeJSON(w, http.StatusOK, map[string]any{"items": out, "contractors": contractors})
	return nil
}

// govCopyDraftSettings copies everything but the entry from src's draft into
// a new layout (page, tests, second language, notes); the copy has its own
// id, format id and history, and src is not touched.
func govCopyDraftSettings(l *GovLayout, src GovLayout) {
	d := src.Draft
	l.Draft.DocType, l.Draft.Page, l.Draft.LocalLanguage, l.Draft.Notes = d.DocType, d.Page, d.LocalLanguage, d.Notes
	l.Draft.Tests = append([]GovLayoutTest(nil), d.Tests...)
	if len(l.Draft.Tests) == 0 {
		l.Draft.Tests = []GovLayoutTest{{ID: "t1", Name: "Demo month", Kind: "positive", Dataset: "demo", Location: "Bengaluru HQ office", Period: "2026-09", Expect: []GovLayoutTestValue{}}}
	}
	l.Draft.LocalLabels = map[string]string{}
	for k, v := range d.LocalLabels {
		l.Draft.LocalLabels[k] = v
	}
	l.Hash = govHashJSON(l.Draft)
	l.History[0].Hash, l.History[0].Draft = l.Hash, l.Draft
}

// handleGovCloneLayout copies a layout to other states (POST
// /gov/layouts/{id}/clone {states}): one new, independent draft per state,
// each with its own format id, history and review; the source is unchanged.
func (s *Server) handleGovCloneLayout(w http.ResponseWriter, r *http.Request, p params, a *authCtx) *apiError {
	if e := govGuard(a); e != nil {
		return e
	}
	var req struct {
		States []string `json:"states"`
	}
	if e := decodeJSON(r, &req); e != nil {
		return e
	}
	if len(req.States) == 0 || len(req.States) > 40 {
		return errf(http.StatusBadRequest, "invalid_states", "choose 1 to 40 states")
	}
	src, e := s.govGetLayout(p["id"])
	if e != nil {
		return e
	}
	_, known := s.govScopeOptions()
	var out []GovLayout
	seen := map[string]bool{}
	for _, st := range req.States {
		if !contains(known, st) || seen[st] || st == src.Draft.Entry.State {
			return errf(http.StatusUnprocessableEntity, "invalid_state", "%q is not a state to copy to (unknown, repeated or the layout's own)", truncate(st, 60))
		}
		seen[st] = true
		entry := govCloneEntry(src.Draft.Entry)
		entry.State = st
		base := govCloneEntry(src.Draft.Entry)
		l, e := s.govNewLayout(a, entry, GovLayoutOrigin{Kind: "clone", LayoutID: src.ID, FormatID: src.FormatID}, &base, src.Scope, src.TargetOrgID)
		if e != nil {
			return e
		}
		govCopyDraftSettings(&l, src)
		l.History[0].Note = fmt.Sprintf("Copied from %s for %s", src.FormatID, st)
		out = append(out, l)
	}
	if err := s.repo.GovMutate(func(g *govState) error {
		for _, l := range out {
			g.Layouts[l.ID] = l
		}
		return nil
	}); err != nil {
		return repoErr(err)
	}
	views := make([]map[string]any, 0, len(out))
	for _, l := range out {
		views = append(views, map[string]any{"id": l.ID, "format_id": l.FormatID, "state": l.Draft.Entry.State, "title": l.Draft.Entry.Title})
	}
	writeJSON(w, http.StatusCreated, map[string]any{"items": views,
		"note": "Each copy is a separate draft: edit it for the state, then send it for review. The original layout is unchanged."})
	return nil
}
