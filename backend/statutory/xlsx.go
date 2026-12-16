package statutory

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"interim-registers/workforce"
)

// XLSX strategy: an embedded Python helper (xlsx_fill.py, openpyxl only; no
// PyMuPDF) run with `python3 -I` from a private temp dir, under the same
// process-group/timeout pattern as backend/render. In template mode it fills a
// copy of the owner's original workbook so geometry, merges and styles are
// preserved; otherwise it generates a clean Karma-style workbook.

type xlsxColumn struct {
	Col     int  `json:"col"`
	Numeric bool `json:"numeric"`
}

type xlsxTitle struct {
	Text string `json:"text"`
	Bold bool   `json:"bold"`
}

type xlsxGenerated struct {
	Sheet       string      `json:"sheet"`
	TitleLines  []xlsxTitle `json:"title_lines"`
	Groups      []string    `json:"groups"`
	Labels      []string    `json:"labels"`
	Numbers     []string    `json:"numbers"`
	FooterLines []string    `json:"footer_lines"`
	Widths      []float64   `json:"widths"`
	Note        string      `json:"note,omitempty"`
	Orientation string      `json:"orientation"`
	Paper       string      `json:"paper"`
}

type xlsxHeader struct {
	Label string `json:"label"`
	Value string `json:"value"`
	Cell  string `json:"cell,omitempty"`
}

type xlsxRequest struct {
	Mode         string         `json:"mode"` // template | generated
	Template     string         `json:"template,omitempty"`
	Sheet        string         `json:"sheet,omitempty"`
	DataStartRow int            `json:"data_start_row,omitempty"`
	Header       []xlsxHeader   `json:"header"`
	Columns      []xlsxColumn   `json:"columns"`
	Rows         [][]string     `json:"rows"`
	Totals       []string       `json:"totals,omitempty"`
	Generated    *xlsxGenerated `json:"generated,omitempty"`
	Cards        [][]xlsxHeader `json:"cards,omitempty"`      // form mode: one sheet per card
	CardNames    []string       `json:"card_names,omitempty"` // sheet titles
	// KarmaPack: the template is a Karma Registers Pack workbook. Only the
	// filled sheet is kept, header values go in the value area beside each
	// label, and the sheet's K-watermark header picture is restored.
	KarmaPack bool `json:"karma_pack,omitempty"`
	// NoWatermark: the organisation has the K watermark turned off, so the
	// Karma Pack header picture is not restored.
	NoWatermark bool   `json:"no_watermark,omitempty"`
	FooterNote  bool   `json:"footer_note,omitempty"` // print "Prepared with Records by Karma" (FooterNote)
	PreparedAt  string `json:"prepared_at"`
}

type xlsxOutcome struct {
	Bytes  []byte
	Mode   string
	Reason string
	Notes  []string
}

// newXLSXGenerated builds the generated-workbook request: title lines, column
// groups, labels, numbers and widths. Every list is non-nil so none is sent to
// the helper as JSON null.
//
// The title lines come from the planned print title. With the Register Editor
// canvas on and a title block placed, the plan prints the title inside the
// canvas band and leaves lp.Title empty (EDG-01), so the workbook takes the
// entry's own title lines instead (the form code and title are bold), then the
// form code and title, and ends up with an empty list only when the entry has
// no title at all. A placed act/rule block adds its text as a sub-title.
func newXLSXGenerated(e workforce.FormatEntry, m *docModel, lp *layoutPlan) *xlsxGenerated {
	g := &xlsxGenerated{Sheet: strings.TrimSpace(e.FormCode), FooterLines: e.FooterLines, Orientation: "landscape", Paper: "a4",
		TitleLines: []xlsxTitle{}, Groups: []string{}, Labels: []string{}, Numbers: []string{}, Widths: []float64{}}
	if m != nil {
		g.Note = m.EmptyNote
	}
	if g.Sheet == "" {
		g.Sheet = "Register"
	}
	if g.FooterLines == nil {
		g.FooterLines = []string{}
	}
	if lp == nil {
		return g
	}
	for _, t := range lp.Title {
		g.TitleLines = append(g.TitleLines, xlsxTitle{Text: strings.Join(t.Lines, " "), Bold: t.Bold})
	}
	if len(g.TitleLines) == 0 {
		for _, s := range e.TitleLines {
			if s = strings.TrimSpace(strings.ReplaceAll(s, "\u00a0", " ")); s != "" {
				g.TitleLines = append(g.TitleLines, xlsxTitle{Text: s, Bold: isFormTitleLine(e, s)})
			}
		}
	}
	if len(g.TitleLines) == 0 {
		for _, s := range []string{e.FormCode, e.Title} {
			if s = strings.TrimSpace(s); s != "" {
				g.TitleLines = append(g.TitleLines, xlsxTitle{Text: s, Bold: true})
			}
		}
	}
	if lp.Canvas != nil {
		for _, b := range lp.Canvas.Boxes {
			if b.Kind != "act_rule" || len(b.Lines) == 0 {
				continue
			}
			txt := strings.Join(b.Lines, " ")
			dup := false
			for _, t := range g.TitleLines {
				dup = dup || strings.EqualFold(t.Text, txt)
			}
			if !dup {
				g.TitleLines = append(g.TitleLines, xlsxTitle{Text: txt})
			}
		}
	}
	for j, c := range e.Columns {
		g.Groups = append(g.Groups, strings.TrimSpace(c.Group))
		g.Labels = append(g.Labels, strings.TrimSpace(c.Label))
		g.Numbers = append(g.Numbers, strings.TrimSpace(c.Number))
		w := 0.0
		if j < len(lp.ColW) {
			w = lp.ColW[j]
		}
		g.Widths = append(g.Widths, math.Round(w/5.6*100)/100)
	}
	return g
}

// sourcePath resolves entry.Source.Path inside FormatsDir without escaping it.
func sourcePath(formatsDir, rel string) (string, error) {
	if formatsDir == "" || !filepath.IsAbs(formatsDir) {
		return "", fmt.Errorf("Config.FormatsDir must be an absolute path to formats/source")
	}
	clean := filepath.Clean("/" + rel)
	bases := []string{formatsDir, filepath.Join(formatsDir, "source")}
	if filepath.Base(formatsDir) == "source" {
		// Karma pack paths (karma_registers_v1/...) are relative to formats/.
		bases = append(bases, filepath.Dir(formatsDir))
	}
	for _, base := range bases {
		p := filepath.Join(base, clean)
		if !strings.HasPrefix(p, filepath.Clean(base)+string(os.PathSeparator)) {
			continue
		}
		if fi, err := os.Stat(p); err == nil && fi.Mode().IsRegular() {
			return p, nil
		}
	}
	return "", os.ErrNotExist
}

func (r *Renderer) buildXLSX(ctx context.Context, m *docModel, lp *layoutPlan, req workforce.RenderRequest) (*xlsxOutcome, error) {
	e := m.Entry
	xr := xlsxRequest{PreparedAt: preparedAt(req).UTC().Format("2006-01-02T15:04:05Z"), Rows: m.Rows, Totals: m.Totals, FooterNote: FooterNote}
	if xr.Rows == nil || m.Mode == modeBlank {
		xr.Rows = [][]string{}
	}
	if m.Mode == modeBlank {
		xr.Totals = nil
	}
	for _, h := range m.Header {
		xr.Header = append(xr.Header, xlsxHeader{Label: h.Label, Value: h.Value, Cell: h.Cell})
	}
	numericCol := func(j int) bool {
		if m.Money[j] {
			return true
		}
		for _, row := range m.Rows {
			if row[j] != "" && !isNumeric(row[j]) {
				return false
			}
		}
		return !strings.HasPrefix(e.Columns[j].Binding, "emp.")
	}
	out := &xlsxOutcome{Mode: "template"}
	var tmpl []byte
	switch {
	case gazetteRebuilt(e):
		out.Mode, out.Reason = "generated", "sheet rebuilt from the state Gazette form; the pack workbook carries other columns and titles"
	case boundEquivalentCopy(e):
		out.Mode, out.Reason = "generated", "columns taken from the bound equivalent form; the pack workbook carries other column headings"
	case !strings.EqualFold(e.Source.Type, "xlsx"):
		out.Mode, out.Reason = "generated", "source type "+e.Source.Type+" is not an xlsx workbook"
	case e.DataStartRow <= 0 && m.Mode != modeForm:
		out.Mode, out.Reason = "generated", "entry has no data_start_row"
	default:
		missingCol := false
		for _, c := range e.Columns {
			if c.Col <= 0 {
				missingCol = true
			}
		}
		if missingCol {
			out.Mode, out.Reason = "generated", "one or more columns have no source column index"
			break
		}
		p, err := sourcePath(r.cfg.FormatsDir, e.Source.Path)
		if err != nil {
			out.Mode, out.Reason = "generated", "source workbook not found under FormatsDir"
			break
		}
		if tmpl, err = os.ReadFile(p); err != nil {
			return nil, err
		}
		if e.Source.SHA256 != "" && sha(tmpl) != strings.ToLower(e.Source.SHA256) {
			return nil, &blockErr{code: "SOURCE_TEMPLATE_HASH_MISMATCH", field: e.Source.Path, msg: "The owner template on disk does not match the catalogue SHA-256; refusing to fill it."}
		}
	}
	for j, c := range e.Columns {
		col := xlsxColumn{Col: c.Col, Numeric: numericCol(j)}
		if out.Mode == "generated" {
			col.Col = j + 1
		}
		xr.Columns = append(xr.Columns, col)
	}
	if out.Mode == "template" {
		xr.Mode, xr.Template, xr.Sheet, xr.DataStartRow = "template", "template.xlsx", e.Source.Sheet, e.DataStartRow
		xr.KarmaPack = e.Source.Origin == "karma_pack_v1"
		xr.NoWatermark = !req.Watermark
	} else {
		g := newXLSXGenerated(e, m, lp)
		switch lp.PC.Size.Name {
		case "a4_portrait":
			g.Orientation = "portrait"
		case "a3_landscape":
			g.Paper = "a3"
		}
		xr.Mode, xr.Generated = "generated", g
	}
	if xr.Header == nil {
		xr.Header = []xlsxHeader{}
	}
	if m.Mode == modeForm {
		used := map[string]bool{}
		for i, card := range m.Cards {
			var hs []xlsxHeader
			for _, h := range card {
				hs = append(hs, xlsxHeader{Label: h.Label, Value: h.Value, Cell: h.Cell})
			}
			if hs == nil {
				hs = []xlsxHeader{}
			}
			xr.Cards = append(xr.Cards, hs)
			xr.CardNames = append(xr.CardNames, sheetName(m.CardRef[i], i, used))
		}
		xr.Rows, xr.Totals = [][]string{}, nil
	}

	if tmpl != nil {
		tmpl = templateWithRunWagePeriod(tmpl, req.Period) // sample_period.go
	}
	b, notes, err := r.runXLSXHelper(ctx, xr, tmpl)
	if err != nil {
		return nil, err
	}
	out.Notes = notes
	if out.Bytes, err = normalizeZip(b, preparedAt(req)); err != nil {
		return nil, err
	}
	return out, nil
}

// runXLSXHelper writes the request (and the owner template, if any) to a
// private temp dir and runs xlsx_fill.py there. It returns the workbook bytes
// and the helper's notes.
func (r *Renderer) runXLSXHelper(ctx context.Context, xr xlsxRequest, tmpl []byte) ([]byte, []string, error) {
	dir, err := os.MkdirTemp("", "records-statutory-xlsx-")
	if err != nil {
		return nil, nil, err
	}
	defer os.RemoveAll(dir)
	helper, err := assets.ReadFile("xlsx_fill.py")
	if err != nil {
		return nil, nil, err
	}
	if err := os.WriteFile(filepath.Join(dir, "xlsx_fill.py"), helper, 0600); err != nil {
		return nil, nil, err
	}
	if tmpl != nil {
		if err := os.WriteFile(filepath.Join(dir, "template.xlsx"), tmpl, 0600); err != nil {
			return nil, nil, err
		}
		xr.Template = filepath.Join(dir, "template.xlsx")
	}
	in, err := json.Marshal(xr)
	if err != nil {
		return nil, nil, err
	}
	if err := os.WriteFile(filepath.Join(dir, "request.json"), in, 0600); err != nil {
		return nil, nil, err
	}
	python := r.cfg.Python
	if python == "" {
		python = "python3"
	}
	ctx, cancel := context.WithTimeout(ctx, r.cfg.timeout())
	defer cancel()
	cmd := exec.CommandContext(ctx, python, "-I", filepath.Join(dir, "xlsx_fill.py"), dir)
	cmd.Dir = dir
	cmd.Env = []string{"HOME=" + dir, "XDG_CACHE_HOME=" + filepath.Join(dir, "cache"), "TMPDIR=" + dir, "PATH=/usr/local/bin:/usr/bin:/bin", "LANG=C.UTF-8", "PYTHONDONTWRITEBYTECODE=1"}
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error {
		if cmd.Process == nil {
			return nil
		}
		return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
	}
	cmd.WaitDelay = 2 * time.Second
	o, err := cmd.CombinedOutput()
	if cmd.Process != nil {
		_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
	}
	if err != nil {
		if strings.Contains(string(o), "No module named 'openpyxl'") || errorsIsNotFound(err) {
			return nil, nil, &blockErr{code: "XLSX_ENGINE_UNAVAILABLE", field: "python3", msg: "python3 with openpyxl is required to write the register workbook."}
		}
		return nil, nil, fmt.Errorf("XLSX_HELPER_FAILED: %w: %.1000s", err, o)
	}
	b, err := os.ReadFile(filepath.Join(dir, "out.xlsx"))
	if err != nil {
		return nil, nil, fmt.Errorf("XLSX_HELPER_FAILED: no workbook produced: %w", err)
	}
	var res struct {
		Notes []string `json:"notes"`
	}
	if rb, err := os.ReadFile(filepath.Join(dir, "result.json")); err == nil {
		_ = json.Unmarshal(rb, &res)
	}
	return b, res.Notes, nil
}

// sheetName returns a unique Excel-safe sheet title (max 31 characters).
func sheetName(ref string, i int, used map[string]bool) string {
	clean := strings.Map(func(r rune) rune {
		if strings.ContainsRune(`[]:*?/\'`, r) || r < 0x20 {
			return '-'
		}
		return r
	}, strings.TrimSpace(ref))
	if clean == "" {
		clean = "Form"
	}
	if r := []rune(clean); len(r) > 26 {
		clean = string(r[:26])
	}
	name := clean
	for n := 2; used[strings.ToLower(name)]; n++ {
		name = fmt.Sprintf("%s (%d)", clean, n)
	}
	used[strings.ToLower(name)] = true
	_ = i
	return name
}

func errorsIsNotFound(err error) bool {
	var ee *exec.Error
	if e, ok := err.(*exec.Error); ok {
		ee = e
	}
	return ee != nil
}

// normalizeZip rewrites the archive with fixed entry timestamps so the same
// request yields the same XLSX bytes.
func normalizeZip(b []byte, t time.Time) ([]byte, error) {
	zr, err := zip.NewReader(bytes.NewReader(b), int64(len(b)))
	if err != nil {
		return nil, fmt.Errorf("XLSX_INVALID: %w", err)
	}
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for _, f := range zr.File {
		rc, err := f.Open()
		if err != nil {
			return nil, err
		}
		data, err := io.ReadAll(io.LimitReader(rc, 256<<20))
		rc.Close()
		if err != nil {
			return nil, err
		}
		w, err := zw.CreateHeader(&zip.FileHeader{Name: f.Name, Method: zip.Deflate, Modified: t.UTC().Truncate(2 * time.Second)})
		if err != nil {
			return nil, err
		}
		if _, err := w.Write(data); err != nil {
			return nil, err
		}
	}
	if err := zw.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// gazetteNote opens the first note of a Karma pack entry rebuilt from the
// state's Gazette text (tools/catalogue/state_final_forms.py,
// state_wage_sets.py). Its columns, numbering and titles no longer match the
// pack workbook sheet it names, so it is never filled as a template.
const gazetteNote = "State final rules, verified against the Gazette text: "

// boundEquivalentCopy reports a register whose columns were taken from the
// bound equivalent form (tools/catalogue/allindia_bindings.py, finding
// AI-R-01): the pack sheet's headings do not match them, so it is generated.
func boundEquivalentCopy(e workforce.FormatEntry) bool {
	for _, n := range e.Notes {
		if strings.HasPrefix(n, "AI-R-01 (sweep 2bcae11): columns taken from the bound equivalent ") {
			return true
		}
	}
	return false
}

func gazetteRebuilt(e workforce.FormatEntry) bool {
	return len(e.Notes) > 0 && strings.HasPrefix(e.Notes[0], gazetteNote)
}
