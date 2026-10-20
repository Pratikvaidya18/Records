// Package statutory renders a filled statutory register (PDF + XLSX) from a
// catalogue FormatEntry and canonical workforce facts. The PDF is built as
// explicit-page HTML and printed by the pinned Chromium engine
// (render.PrintHTML); the XLSX fills a copy of the owner's original template.
// Missing facts are reported, never written as zero.
package statutory

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"interim-registers/render"
	"interim-registers/workforce"
)

// GeneratorVersion is recorded in every manifest.
const GeneratorVersion = "statutory-renderer-1.0"

// PrintFunc prints an HTML document to a verified PDF. render.PrintHTML is
// the default; tests inject fakes.
type PrintFunc func(ctx context.Context, html []byte, plan render.PrintPlan) ([]byte, render.PrintInfo, error)

// Config configures a Renderer.
type Config struct {
	// FormatsDir is the absolute path of formats/source (the directory that
	// FormatSource.Path is relative to). The parent "formats" directory is
	// also accepted; "<dir>/source/<path>" is then tried.
	FormatsDir string
	// Python is the interpreter for the openpyxl XLSX helper (default python3).
	Python string
	// Timeout bounds each helper process (default 90s).
	Timeout time.Duration
	// Print overrides the PDF printer (default render.PrintHTML).
	Print PrintFunc
	// SkipXLSX disables the workbook (PDF-only previews).
	SkipXLSX bool
}

func (c Config) timeout() time.Duration {
	if c.Timeout > 0 {
		return c.Timeout
	}
	return 90 * time.Second
}

// Renderer implements workforce.Renderer.
type Renderer struct{ cfg Config }

var _ workforce.Renderer = (*Renderer)(nil)

// New returns a Renderer.
func New(cfg Config) *Renderer { return &Renderer{cfg: cfg} }

func preparedAt(req workforce.RenderRequest) time.Time {
	if req.PreparedAt.IsZero() {
		return time.Date(1980, 1, 1, 0, 0, 0, 0, time.UTC)
	}
	return req.PreparedAt
}

// document is the planned PDF input (exposed to tests).
type document struct {
	Model *docModel
	Plan  *layoutPlan
	HTML  []byte
	Print render.PrintPlan
	Fonts map[string]string // file -> sha256 of fonts embedded in the HTML
	// DataPages counts the register pages over all parts; Parts is 1 unless a
	// wide register is printed in parts (panels.go).
	DataPages, Parts int
	Scripts          []string
}

func blocked(code, field, msg string) error {
	return &render.BlockedError{Blockers: []render.Blocker{{Code: code, Field: field, Message: msg}}}
}

// prepare builds the model, checks scripts, plans pages and writes the HTML.
func prepare(req workforce.RenderRequest) (*document, error) {
	return prepareWith(req, PageSetup{})
}

// prepareWith is prepare with a builder page setup (pagesetup.go).
func prepareWith(req workforce.RenderRequest, setup PageSetup, profile ...PrintProfile) (*document, error) {
	if strings.TrimSpace(req.Entry.ID) == "" {
		return nil, blocked("INVALID_FORMAT", "entry.id", "The format entry has no id.")
	}
	req.Entry = completeDayColumns(req.Entry, req.Period)
	req.Entry = WithSignatureBlock(req.Entry) // every register is signed (D-025, signature_block.go)
	m, err := buildModel(req)
	if err != nil {
		return nil, blocked("INVALID_PERIOD", "period", err.Error())
	}
	m.Setup = setup
	if len(profile) > 0 {
		m.Profile = profile[0]
	}
	metrics, err := render.PinnedMetrics()
	if err != nil {
		return nil, err
	}
	// Every printed character must be covered by a pinned font: otherwise
	// block instead of printing tofu boxes.
	texts := []string{req.Entry.FormCode, req.Entry.Title, req.Entry.RuleRef, req.Status, req.Entry.State}
	texts = append(texts, req.Entry.TitleLines...)
	texts = append(texts, req.Entry.FooterLines...)
	for _, c := range req.Entry.Columns {
		texts = append(texts, c.Label, c.Group, c.Number)
	}
	for _, h := range m.Header {
		texts = append(texts, h.Label, h.Value)
	}
	for _, c := range m.Cards {
		for _, h := range c {
			texts = append(texts, h.Value)
		}
	}
	for _, r := range m.Rows {
		texts = append(texts, r...)
	}
	texts = append(texts, m.Totals...)
	for _, t := range texts {
		for _, ch := range t {
			if ch == '\n' || ch == '\r' || ch == '\t' {
				continue
			}
			if ch < 0x20 || ch == 0x7f || ch == 0xfffe || ch == 0xffff {
				return nil, blocked("INVALID_TEXT", fmt.Sprintf("%.40q", t), "Control characters cannot be printed.")
			}
			if classifyRune(metrics, ch) == "" {
				return nil, blocked("script_font_unavailable", fmt.Sprintf("U+%04X in %.40q", ch, t), "No pinned font covers this character; the register was not produced rather than printing missing-glyph boxes.")
			}
		}
	}
	lp, err := planLayout(m, measurer{metrics}, req.Status)
	var panels []panel
	if be := (*blockErr)(nil); errors.As(err, &be) && be.code == "LAYOUT_TOO_WIDE" && m.Mode != modeForm && !setup.NoSplit {
		// too wide even for A3: print in parts that repeat the identifying columns (panels.go)
		if ps, perr := planPanels(m, measurer{metrics}, req.Status); perr == nil {
			panels, lp, err = ps, ps[0].lp, nil
			for _, p := range ps[1:] {
				for k, v := range p.lp.Scripts {
					lp.Scripts[k] = lp.Scripts[k] || v
				}
			}
		}
	}
	if err != nil {
		var be *blockErr
		if errors.As(err, &be) {
			return nil, blocked(be.code, be.field, be.msg)
		}
		return nil, err
	}
	latin, latinSHA, err := render.PinnedFontFiles()
	if err != nil {
		return nil, err
	}
	as := htmlAssets{latin: latin, scripts: map[string][2][]byte{}}
	doc := &document{Model: m, Plan: lp, Fonts: map[string]string{}}
	pp := render.PrintPlan{AllowedFonts: []string{"LiberationSans"}, RequiredFonts: []string{"LiberationSans"}}
	doc.Fonts["LiberationSans-Regular.ttf"] = latinSHA["LiberationSans-Regular.ttf"]
	doc.Fonts["LiberationSans-Bold.ttf"] = latinSHA["LiberationSans-Bold.ttf"]
	if lp.Scripts[scriptKannada] {
		pp.AllowedFonts = append(pp.AllowedFonts, "NotoSansKannada")
		pp.RequiredFonts = append(pp.RequiredFonts, "NotoSansKannada")
		doc.Fonts["NotoSansKannada-Regular.ttf"] = latinSHA["NotoSansKannada-Regular.ttf"]
		doc.Fonts["NotoSansKannada-Bold.ttf"] = latinSHA["NotoSansKannada-Bold.ttf"]
		doc.Scripts = append(doc.Scripts, scriptKannada)
	}
	for _, f := range scriptFonts {
		if !lp.Scripts[f.Script] {
			continue
		}
		reg, err := readPinned("fonts/"+f.Regular, f.RegSHA)
		if err != nil {
			return nil, err
		}
		bold, err := readPinned("fonts/"+f.Bold, f.BoldSHA)
		if err != nil {
			return nil, err
		}
		as.scripts[f.Script] = [2][]byte{reg, bold}
		pp.AllowedFonts = append(pp.AllowedFonts, f.PDFFamily)
		pp.RequiredFonts = append(pp.RequiredFonts, f.PDFFamily)
		doc.Fonts[f.Regular], doc.Fonts[f.Bold] = f.RegSHA, f.BoldSHA
		doc.Scripts = append(doc.Scripts, f.Script)
	}
	if req.Watermark {
		if as.watermark, err = readPinned(WatermarkFile, WatermarkSHA256); err != nil {
			return nil, err
		}
	}
	lp.Prof = planProfile(m, len(lp.Pages), req.Period) // print profile pages (printprofile.go)
	doc.DataPages, doc.Parts = len(lp.Pages), 1
	if len(panels) > 0 {
		doc.DataPages, doc.Parts = 0, len(panels)
		for _, p := range panels {
			doc.DataPages += len(p.lp.Pages)
		}
		prof := planProfile(m, doc.DataPages, req.Period)
		off := 0
		for i, p := range panels {
			p.lp.Prof = prof
			p.lp.Prof.Offset, p.lp.Prof.Cont = off, i > 0
			if i < len(panels)-1 {
				p.lp.Prof.Blank = 0
			}
			off += len(p.lp.Pages)
		}
	}
	lp.Facts = renderFacts{location: req.Location.Name, address: req.Location.Address, org: req.Org.Name, preparedOn: preparedAt(req).Format("02 Jan 2006")}
	for _, t := range append(lp.Prof.certificateLines(m, lp.Facts), m.Profile.OpenedBy) {
		for _, ch := range t {
			if ch >= 0x20 && classifyRune(metrics, ch) == "" {
				return nil, blocked("script_font_unavailable", fmt.Sprintf("U+%04X in %.40q", ch, t), "No pinned font covers this character in the register's opening certificate.")
			}
		}
	}
	for i := 0; i < lp.Prof.Total; i++ {
		pp.Pages = append(pp.Pages, lp.PC.Size)
	}
	doc.Print = pp
	if len(panels) == 0 {
		doc.HTML = buildHTML(m, lp, as, req)
	} else {
		docs := make([][]byte, len(panels))
		for i, p := range panels {
			p.lp.Facts = lp.Facts
			docs[i] = buildHTML(p.m, p.lp, as, req)
		}
		doc.HTML = joinPanelHTML(docs)
	}
	if err := render.CheckPrintableHTML(doc.HTML); err != nil {
		return nil, err
	}
	return doc, nil
}

// Render produces the filled register as PDF and XLSX.
func (r *Renderer) Render(ctx context.Context, req workforce.RenderRequest) (*workforce.RenderResult, error) {
	req.Entry = completeDayColumns(req.Entry, req.Period)
	doc, err := prepareWith(req, pageSetupFrom(ctx), printProfileFrom(ctx))
	if err != nil {
		return nil, err
	}
	print := r.cfg.Print
	if print == nil {
		print = render.PrintHTML
	}
	pdf, info, err := print(ctx, doc.HTML, doc.Print)
	if err != nil {
		return nil, err
	}
	res := &workforce.RenderResult{PDF: pdf, PDFSHA256: sha(pdf), Pages: len(doc.Print.Pages), Missing: doc.Model.Missing}
	if res.Missing == nil {
		res.Missing = []workforce.MissingFact{}
	}
	var xo *xlsxOutcome
	if !r.cfg.SkipXLSX {
		if xo, err = r.buildXLSX(ctx, doc.Model, doc.Plan, req); err != nil {
			var be *blockErr
			if errors.As(err, &be) {
				return nil, blocked(be.code, be.field, be.msg)
			}
			return nil, err
		}
		res.XLSX, res.XLSXSHA256 = xo.Bytes, sha(xo.Bytes)
	}
	res.Manifest = manifest(doc, info, xo, req, res)
	return res, nil
}

func manifest(doc *document, info render.PrintInfo, xo *xlsxOutcome, req workforce.RenderRequest, res *workforce.RenderResult) map[string]any {
	e := doc.Model.Entry
	sizes := []string{}
	for _, p := range doc.Print.Pages {
		sizes = append(sizes, p.Name)
	}
	rowsPerPage := []int{}
	for _, p := range doc.Plan.Pages {
		rowsPerPage = append(rowsPerPage, p[1]-p[0])
	}
	m := map[string]any{
		"generator_version": GeneratorVersion,
		"layout_version":    LayoutVersion,
		"format_id":         e.ID,
		"format_code":       e.FormCode,
		"format_title":      e.Title,
		"format_status":     e.Status,
		"source_path":       e.Source.Path,
		"source_sha256":     e.Source.SHA256,
		"source_type":       e.Source.Type,
		"period":            req.Period,
		"period_text":       doc.Model.PeriodTxt,
		"location_id":       req.Location.ID,
		"org_id":            req.Org.ID,
		"employee_count":    len(uniqueRefs(append(append([]string{}, doc.Model.RowRef...), doc.Model.CardRef...))),
		"row_count":         len(doc.Model.Rows),
		"row_mode":          doc.Model.Mode,
		"pages":             res.Pages,
		"page_size":         doc.Plan.PC.Size.Name,
		"page_sizes":        sizes,
		"rows_per_page":     rowsPerPage,
		"print_profile": map[string]any{"id": nonEmpty(doc.Model.Profile.ID, "standard"), "opening_certificate_pages": doc.Plan.Prof.Front, "blank_ruled_pages": doc.Plan.Prof.Blank, "binding_margin_mm": doc.Model.Profile.BindingMarginMM, "page_serials": doc.Model.Profile.PageSerials,
			"numbering": nonEmpty(doc.Model.Profile.Numbering, "document"), "volume": doc.Plan.Prof.Volume, "first_page": doc.Plan.Prof.page(1), "last_page": doc.Plan.Prof.page(len(doc.Print.Pages))},
		"font_sizes_pt":    map[string]float64{"body": doc.Plan.PC.Body, "heading": doc.Plan.PC.Head},
		"pdf_engine":       info,
		"pdf_sha256":       res.PDFSHA256,
		"html_sha256":      sha(doc.HTML),
		"watermark":        req.Watermark,
		"watermark_sha256": "",
		"watermark_source": WatermarkSource,
		"fonts":            doc.Fonts,
		"scripts":          doc.Scripts,
		"status_text":      req.Status,
		"missing_count":    len(doc.Model.Missing),
		"unknown_bindings": doc.Model.Unknown,
		"totals_withheld":  doc.Model.Withheld,
		"prepared_at":      preparedAt(req).UTC().Format(time.RFC3339),
		"numeric_policy":   "Values printed exactly as supplied (no rounding or reformatting); totals are exact decimal sums and are withheld when any value in the column is missing; blanks are never written as zero.",
	}
	if req.Watermark {
		m["watermark_sha256"] = WatermarkSHA256
	}
	if xo != nil {
		m["xlsx_sha256"] = res.XLSXSHA256
		m["xlsx_mode"] = xo.Mode
		if xo.Mode == "generated" {
			m["xlsx_mode"] = "generated_karma_style"
			m["xlsx_mode_reason"] = xo.Reason
		}
		m["xlsx_notes"] = xo.Notes
		m["xlsx_engine"] = "python3 -I + openpyxl (no PyMuPDF)"
	}
	return m
}

func uniqueRefs(refs []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, r := range refs {
		if r != "" && !seen[r] {
			seen[r] = true
			out = append(out, r)
		}
	}
	sort.Strings(out)
	return out
}
