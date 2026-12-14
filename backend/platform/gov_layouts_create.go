// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"interim-registers/library"
	"interim-registers/workforce"
)

// ---------- create / import ----------

type govCreateLayoutReq struct {
	Start       string `json:"start"` // blank | copy
	FormatID    string `json:"format_id"`
	Title       string `json:"title"`
	Kind        string `json:"kind"` // register | return | notice | abstract | statement
	Scope       string `json:"scope"`
	TargetOrgID string `json:"target_org_id"`
	// Replace publishes the copy under the source format's own id (to fix
	// a catalogue format, e.g. one without data bindings).
	Replace bool `json:"replace"`
	// 1-C: copy from any scope. One of SourcePublicationID (a published
	// version, global or client), SourceLayoutID (an editor layout, any
	// scope) or SourceOrgID + FormatID (a format in that client's library).
	SourcePublicationID string `json:"source_publication_id"`
	SourceLayoutID      string `json:"source_layout_id"`
	SourceOrgID         string `json:"source_org_id"`
	Mode                string `json:"mode"` // fork | overlay ("" = overlay for a global parent copied to a client, else fork; D2)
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

func govLayoutKind(k string) string {
	switch k {
	case "return", "notice", "abstract", "statement", "card", "slip":
		return k // 1-B: an abstract is its own kind (stored layouts already marked notice stay notice)
	default:
		return "register"
	}
}

func (s *Server) handleGovCreateLayout(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	if e := govGuard(a); e != nil {
		return e
	}
	var req govCreateLayoutReq
	if e := decodeJSON(r, &req); e != nil {
		return e
	}
	// An empty kind keeps its default (register for a blank layout, the
	// source's kind for a copy); a kind that is not one of govKinds is
	// refused instead of silently becoming "register".
	req.Kind = strings.ToLower(strings.TrimSpace(req.Kind))
	if req.Kind != "" && !contains(govKinds, req.Kind) {
		return errf(http.StatusUnprocessableEntity, "invalid_kind", "kind %q must be one of %s", req.Kind, strings.Join(govKinds, ", "))
	}
	var entry workforce.FormatEntry
	var base *workforce.FormatEntry
	origin := GovLayoutOrigin{Kind: req.Start}
	switch req.Start {
	case "blank", "":
		origin.Kind = "blank"
		kind := govLayoutKind(req.Kind)
		entry = workforce.FormatEntry{Title: strings.TrimSpace(req.Title), Regime: "pre_code", Kind: kind, Frequency: "monthly", Language: "en",
			Orientation: "landscape", EstTypes: []string{}, Columns: []workforce.Column{}, HeaderFields: []workforce.HeaderField{}, TitleLines: []string{}, FooterLines: []string{}}
		if entry.Title == "" {
			entry.Title = "Untitled " + kind
		}
	case "copy":
		src, lin, ae := s.govCopySource(req)
		if ae != nil {
			return ae
		}
		origin.ParentLayoutID, origin.ParentPublicationID, origin.ParentFormatID = lin.ParentLayoutID, lin.ParentPublicationID, lin.ParentFormatID
		origin.ParentScope, origin.ParentOrgID, origin.ParentVersion = lin.ParentScope, lin.ParentOrgID, lin.ParentVersion
		entry = govCloneEntry(src)
		if k := govLayoutKind(req.Kind); req.Kind != "" {
			entry.Kind = k
		}
		b := govCloneEntry(src)
		base = &b
		origin.FormatID = src.ID
		if t := strings.TrimSpace(req.Title); t != "" {
			entry.Title = t
		}
	default:
		return errf(http.StatusBadRequest, "invalid_start", "start must be blank or copy (use /gov/layouts/import for a workbook)")
	}
	if req.Replace && base == nil {
		return errf(http.StatusBadRequest, "invalid_start", "only a copied format can replace its original")
	}
	if e := govLockGate(a, entry); e != nil { // D4: a copy of a locked format (editor_access.go)
		return e
	}
	if base != nil {
		mode, ae := govInheritMode(req.Mode, origin.ParentScope, req.Scope, req.Replace)
		if ae != nil {
			return ae
		}
		origin.InheritMode = mode
	} else if req.Mode != "" {
		return errf(http.StatusBadRequest, "invalid_mode", "fork or overlay applies only to a copy")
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
		src := govFindRevision(&l, pub.Revision)
		if src == nil {
			ae = errf(http.StatusConflict, "history_pruned", "the draft of version %d is no longer in the history; edit the current draft instead", pub.Version)
			return ErrConflict
		}
		if e := govLockGate(a, l.Draft.Entry, src.Draft.Entry); e != nil { // D4
			ae = e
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
	e.Canvas = e.Canvas.Clone()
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
	{regexp.MustCompile(`date of (leaving|cessation|separation|retirement|resignation|termination|discharge|dismissal)|leaving date|\bd\.?o\.?l\.?\b`), "emp.dol"},
	{regexp.MustCompile(`date of birth`), "emp.dob"},
	{regexp.MustCompile(`^age\b`), "calc.age"},
	{regexp.MustCompile(`\bsex\b|gender`), "emp.gender"},
	{regexp.MustCompile(`\buan\b`), "emp.uan"},
	{regexp.MustCompile(`esi.*(no|number)|insurance no`), "emp.esi_no"},
	// Basic + DA is one printed amount: it is the computed basic-plus-DA field,
	// not the basic wage alone (EDG-03). "Basic, DA, HRA" stays unmatched here.
	{regexp.MustCompile(`\bbasic\b[\s\w.]{0,14}?(\+|&|/|\band\b|\bplus\b)\s*(\bd\.?\s?a\b\.?|dearness)`), "calc.basic_da"},
	{regexp.MustCompile(`\bbasic\b`), "earn.basic"},
	{regexp.MustCompile(`dearness|\bd\.?a\.?$`), "earn.da"},
	{regexp.MustCompile(`house rent|\bh\.?r\.?a\b`), "earn.hra"},
	{regexp.MustCompile(`over ?time.*(wage|amount|earning)`), "earn.ot_wages"},
	{regexp.MustCompile(`gratuity.*(paid|amount|payable|due|\brs\b)|(amount|sum) of gratuity|^gratuity$`), "earn.gratuity"},
	{regexp.MustCompile(`gross|total (earnings|wages)`), "calc.total_earnings"},
	{regexp.MustCompile(`provident|\bp\.?f\.?\b`), "deduct.pf"},
	{regexp.MustCompile(`\be\.?s\.?i\.?\b`), "deduct.esi"},
	{regexp.MustCompile(`professional tax|\bp\.?t\.?\b`), "deduct.pt"},
	{regexp.MustCompile(`total deduction`), "calc.total_deductions"},
	{regexp.MustCompile(`net (amount|wages|pay)`), "month.net_paid"},
	{regexp.MustCompile(`date of payment`), "month.payment_date"},
	{regexp.MustCompile(`days? worked|no\.? of days`), "month.days_worked"},
	{regexp.MustCompile(`nominee`), "emp.nominee"},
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
		return errf(http.StatusRequestEntityTooLarge, "too_large", "file exceeds %d bytes", govMaxImportBytes)
	}
	kind, err := govImportFileType(fh.Filename, data)
	if err != nil {
		return errf(http.StatusUnprocessableEntity, "invalid_file", "%v", err)
	}
	form := map[string]string{}
	for _, k := range []string{"sheet", "heading_row", "group_row", "title", "scope", "target_org_id"} {
		form[k] = r.FormValue(k)
	}
	if kind == "xlsx" {
		return s.govImportXLSX(w, a, data, fh.Filename, form)
	}
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	book, err := govReadImportBook(ctx, kind, data)
	if err != nil {
		return errf(http.StatusUnprocessableEntity, "invalid_file", "%v", err)
	}
	// One table in a Word or HTML file needs no choice: the draft is made
	// straight away. A PDF always shows its rows so the heading row is confirmed.
	if form["sheet"] == "" && len(book.Order) == 1 && kind != "pdf" {
		form["sheet"] = book.Order[0]
	}
	return s.govImportBook(w, a, book, kind, data, fh.Filename, form)
}

// govImportXLSX lists a workbook's sheets (form["sheet"] empty) or creates a
// layout draft from one sheet's headings. Shared by the upload import and
// the template asset library (mapping studio).
func (s *Server) govImportXLSX(w http.ResponseWriter, a *authCtx, data []byte, fileName string, form map[string]string) *apiError {
	book, err := readXLSX(data)
	if err != nil {
		return errf(http.StatusUnprocessableEntity, "invalid_file", "%v", err)
	}
	return s.govImportBook(w, a, book, "xlsx", data, fileName, form)
}

// govImportBook lists the sheets (tables) of an imported file or creates a
// layout draft from one of them. kind is xlsx | docx | html | pdf.
func (s *Server) govImportBook(w http.ResponseWriter, a *authCtx, book *xlsxBook, kind string, data []byte, fileName string, form map[string]string) *apiError {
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
		out := map[string]any{"file_name": fileName, "sha256": sha256Hex(data), "sheets": sheets}
		if kind != "xlsx" {
			out["file_type"] = kind
		}
		writeJSON(w, http.StatusOK, out)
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
	origin := GovLayoutOrigin{Kind: "import", FileName: truncate(fileName, 120), FileSHA256: sha256Hex(data), Sheet: sheet}
	if kind != "xlsx" {
		origin.FileType = kind
		if entry.Title == "Imported register: "+sheet {
			entry.Title = "Imported register: " + strings.TrimSuffix(truncate(fileName, 80), filepath.Ext(fileName))
		}
	}
	l, e := s.govNewLayout(a, entry, origin, nil,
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
