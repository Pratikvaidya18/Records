package statutory

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"html"
	"math"
	"os"
	"strconv"
	"strings"
	"unicode"

	"interim-registers/render"
	"interim-registers/workforce"
)

// LayoutVersion identifies the page planner and HTML writer in manifests.
const LayoutVersion = "statutory-layout-1.4"

// Palette (docs/project/CONTRACTS_V2.md "Visual style").
const (
	colBand   = "#FBEDE3" // warm peach header band
	colBorder = "#BFC3C9" // thin table borders
	colText   = "#000000"
	colMuted  = "#5A6270"
	// colLine is the single brand-blue rule at the top of every page and the
	// footer marker: Karma indigo, the app's accent colour (frontend/src/main.js).
	// It replaced a grey #9AA0A8 rule with a short orange #E6671A accent.
	colLine = "#34337F"
	// wmOpacity lightens the K watermark (its PNG alpha is 10/255, ~3.9%),
	// so the printed mark is about 2.9% (0.75 × 3.92%).
	wmOpacity  = "0.75"
	pad        = 2.5 // horizontal cell padding, pt
	vpad       = 2.0 // vertical cell padding, pt
	pageSlack  = 10.0
	rowSlack   = 0.6 // per table row allowance for collapsed borders
	sigBlockH  = 46.0
	footerSize = 6.5
	hfGap      = 18.0
)

// measurer measures and wraps text with the pinned fonts' unkerned advances.
// Runes without pinned metrics (vendored WOFF2 Indic scripts) are estimated
// conservatively so lines are broken early rather than overflowing.
type measurer struct{ m *render.FontMetrics }

func (ms measurer) width(s string, size float64, bold bool) float64 {
	w := 0.0
	for _, r := range s {
		if adv, ok := ms.m.RuneWidth(r, bold); ok {
			w += adv
			continue
		}
		switch {
		case unicode.Is(unicode.Mn, r) || unicode.Is(unicode.Me, r) || r == 0x200C || r == 0x200D:
		case unicode.Is(unicode.Mc, r):
			w += 0.35 * 1.1
		default:
			w += 0.8 * 1.1
		}
	}
	return w * size
}

var viramas = map[rune]bool{0x094D: true, 0x09CD: true, 0x0A4D: true, 0x0ACD: true, 0x0B4D: true, 0x0BCD: true, 0x0C4D: true, 0x0CCD: true, 0x0D4D: true}

// clusters splits s into units that must not be broken (base + marks,
// joiners and virama sequences).
func clusters(s string) []string {
	var out []string
	rs := []rune(s)
	start := 0
	for i := 1; i <= len(rs); i++ {
		if i < len(rs) {
			r, prev := rs[i], rs[i-1]
			if unicode.Is(unicode.Mn, r) || unicode.Is(unicode.Mc, r) || unicode.Is(unicode.Me, r) || r == 0x200C || r == 0x200D || prev == 0x200D || viramas[prev] {
				continue
			}
		}
		out = append(out, string(rs[start:i]))
		start = i
	}
	return out
}

// tokens splits a paragraph after spaces, '/' and '-' (the break character
// stays with the preceding token).
func tokens(p string) []string {
	var out []string
	cur := strings.Builder{}
	for _, r := range p {
		cur.WriteRune(r)
		if r == ' ' || r == '/' || r == '-' {
			out = append(out, cur.String())
			cur.Reset()
		}
	}
	if cur.Len() > 0 {
		out = append(out, cur.String())
	}
	return out
}

// wrap breaks text into lines no wider than maxw. Explicit newlines are kept.
func (ms measurer) wrap(text string, maxw, size float64, bold bool) []string {
	text = strings.ReplaceAll(strings.ReplaceAll(text, "\r\n", "\n"), "\r", "\n")
	text = strings.ReplaceAll(text, "\t", " ")
	var lines []string
	fits := func(s string) bool { return ms.width(strings.TrimRight(s, " "), size, bold) <= maxw+1e-6 }
	for _, para := range strings.Split(text, "\n") {
		para = strings.TrimSpace(para)
		cur := ""
		for _, tok := range tokens(para) {
			if fits(cur + tok) {
				cur += tok
				continue
			}
			if strings.TrimSpace(cur) != "" {
				lines = append(lines, strings.TrimRight(cur, " "))
			}
			cur = ""
			if fits(tok) {
				cur = tok
				continue
			}
			for _, cl := range clusters(tok) {
				if cur != "" && !fits(cur+cl) {
					lines = append(lines, strings.TrimRight(cur, " "))
					cur = ""
				}
				cur += cl
			}
		}
		lines = append(lines, strings.TrimRight(cur, " "))
	}
	return lines
}

// geometry for one page class.
type pageClass struct {
	Size        render.PageSize
	CSS         string
	Body, Head  float64
	Title, Sub  float64
	ML, MR      float64
	MT, MB      float64
	MinRowH     float64
	HeaderCols  int
	BodyLineFac float64
	Tight       bool
}

func pageClassFor(sz render.PageSize, ncols int) pageClass {
	pc := pageClass{Size: sz, ML: 28, MR: 28, MT: 24, MB: 30, Title: 11.5, Sub: 7.5, BodyLineFac: 1.22}
	switch sz.Name {
	case render.A4Portrait.Name:
		pc.CSS, pc.Body, pc.Head, pc.MinRowH, pc.HeaderCols = "a4p", 8.5, 7.5, 16, 1
	case render.A4Landscape.Name:
		pc.CSS, pc.Body, pc.Head, pc.MinRowH, pc.HeaderCols = "a4l", 8, 7, 15, 2
	case render.LegalPortrait.Name:
		pc.CSS, pc.Body, pc.Head, pc.MinRowH, pc.HeaderCols = "legp", 8.5, 7.5, 16, 1
	case render.FoolscapPortrait.Name:
		pc.CSS, pc.Body, pc.Head, pc.MinRowH, pc.HeaderCols = "foop", 8.5, 7.5, 16, 1
	case render.LegalLandscape.Name:
		pc.CSS, pc.Body, pc.Head, pc.MinRowH, pc.HeaderCols = "legl", 8, 7, 15, 2
	case render.FoolscapLandscape.Name:
		pc.CSS, pc.Body, pc.Head, pc.MinRowH, pc.HeaderCols = "fool", 8, 7, 15, 2
	default:
		pc.CSS, pc.Body, pc.Head, pc.MinRowH, pc.HeaderCols = "a3l", 7.5, 6.5, 15, 2
		if ncols > 36 {
			pc.Body, pc.Head = 7, 6.5
		}
	}
	return pc
}

type headCell struct {
	Text    string
	Lines   []string
	Col     int // first column
	Span    int // colspan
	RowSpan int
}

type tline struct {
	Lines []string
	Size  float64
	Bold  bool
	LH    float64
}

type hfCell struct {
	Label, Value []string
	LabelW       float64
}

type layoutPlan struct {
	PC        pageClass
	ContentW  float64
	ColW      []float64
	Title     []tline
	TitleH    float64
	HF        [][]hfCell // header block rows
	HFRowH    []float64
	HFH       float64
	ContLine  string
	ContH     float64
	GroupRow  []headCell
	LabelRow  []headCell
	NumRow    []headCell
	GroupH    float64
	LabelH    float64
	NumH      float64
	Cells     [][][]string // [row][col] wrapped lines
	RowH      []float64
	NoteLines []string
	handRows  bool // hand-entry copy: the body rows are empty ruled rows added by the layout
	NoteH     float64
	TotalLine [][]string
	TotalsH   float64
	Footer    []tline // signature blocks
	FooterH   float64
	Pages     [][2]int // row ranges (form mode: card index)
	Scripts   map[string]bool
	Form      bool
	CardHF    [][][]hfCell
	CardRowH  [][]float64
	CardH     []float64
	CardCols  int
	// Per-worker pages (docModel.Sections): each section's header block,
	// and for each page its section and whether it opens or closes it.
	SecHF     [][][]hfCell
	SecHFRowH [][]float64
	SecHFH    []float64
	PageSec   []int
	PageOpen  []bool
	PageClose []bool
	// Register Editor canvas (canvas.go): the positioned header band, the
	// header fields left for the regular block, the signature position.
	Canvas       *canvasPlan
	CanvasHeader []headerVal
	CanvasSig    *canvasSig
}

// opensBlock reports whether page pi prints the title and header block: the
// first page, or (per-worker pages) the first page of each worker.
func (lp *layoutPlan) opensBlock(pi int) bool {
	if lp.PageOpen != nil {
		return lp.PageOpen[pi]
	}
	return pi == 0
}

// closesBlock reports whether page pi prints the signature blocks.
func (lp *layoutPlan) closesBlock(pi int) bool {
	if lp.PageClose != nil {
		return lp.PageClose[pi]
	}
	return pi == len(lp.Pages)-1
}

func (lp *layoutPlan) theadH() float64 {
	return lp.GroupH + lp.LabelH + lp.NumH + 3*rowSlack
}

func lineH(size float64, indic bool) float64 {
	if indic {
		return math.Round(size*1.5*100) / 100
	}
	return math.Round(size*1.22*100) / 100
}

func hasIndic(s string) bool {
	for _, r := range s {
		if r >= 0x0900 && r <= 0x0DFF {
			return true
		}
	}
	return false
}

// autoPageOrder is the "Smallest that fits" order: A4 portrait, A4 landscape,
// then Foolscap landscape, Legal landscape and A3 landscape (Pratik, 16 Dec
// 2026: use Foolscap and Legal before A3).
var autoPageOrder = []render.PageSize{render.A4Portrait, render.A4Landscape, render.FoolscapLandscape, render.LegalLandscape, render.A3Landscape}

// pageSizeFor applies the column-count rule: A4 portrait up to 8 columns
// (unless the source format is landscape), A4 landscape up to 14, else the
// first larger landscape page (Foolscap). step escalates when the columns do
// not fit.
func pageSizeFor(ncols int, orientation string, step int) (render.PageSize, bool) {
	order := autoPageOrder
	i := 2
	switch {
	case ncols <= 8 && orientation != "landscape":
		i = 0
	case ncols <= 14:
		i = 1
	}
	i += step
	if i >= len(order) {
		return render.PageSize{}, false
	}
	return order[i], true
}

// autoFallbackPaper reports whether sz is one of the larger landscape pages
// "Smallest that fits" escalates to after A4 (Foolscap, Legal, A3). Like A3
// before, these may use smaller type, tighter widths and narrow side margins.
func autoFallbackPaper(sz render.PageSize) bool {
	switch sz.Name {
	case render.FoolscapLandscape.Name, render.LegalLandscape.Name, render.A3Landscape.Name:
		return true
	}
	return false
}

func isDayCol(c workforce.Column) bool {
	return c.Repeat == "days" || attDayRe.MatchString(c.Binding) || attTimeRe.MatchString(c.Binding)
}

// planLayout computes column widths, wrapped text, row heights and the
// explicit page breaks. It is deterministic for a given model.
func planLayout(m *docModel, ms measurer, status string) (*layoutPlan, error) {
	ncols := len(m.Columns)
	if m.Mode == modeForm {
		return planForm(m, ms, status)
	}
	if ncols == 0 {
		return nil, &blockErr{code: "FORMAT_HAS_NO_COLUMNS", field: m.Entry.ID, msg: "The format has neither columns nor header fields to print."}
	}
	var lastErr error
	if sz, fixed := m.Setup.FixedPaper(m.Entry.Orientation); fixed {
		return planFixedPaper(m, ms, sz, ncols, status)
	}
	for step := 0; ; step++ {
		sz, ok := pageSizeFor(ncols, m.Entry.Orientation, step)
		if !ok {
			return nil, lastErr
		}
		if !m.Setup.allows(sz) { // builder page setup (pagesetup.go)
			continue
		}
		pc := pageClassFor(sz, ncols)
		m.Setup.apply(&pc)
		// On the Foolscap, Legal and A3 landscape fallbacks: smaller type, then
		// tighter minimum widths (more wrapping
		// of headings and text; numbers are never wrapped or shrunk below 5.5pt).
		// Last resort on A3: side margins of narrowMargin instead of 28pt,
		// unless the builder page setup fixed them (AI-R-02: New Delhi
		// Form H needed 1136pt against 1135pt).
		for _, v := range []struct {
			shrink float64
			tight  bool
			narrow bool
		}{{0, false, false}, {0.5, false, false}, {1, false, false}, {1, true, false}, {1.5, true, false}, {1.5, true, true}} {
			if v.shrink > 0 && !autoFallbackPaper(sz) {
				break
			}
			pc2 := pc
			if v.narrow {
				if m.Setup.MarginLeft > 0 || m.Setup.MarginRight > 0 {
					continue
				}
				pc2.ML, pc2.MR = math.Min(pc2.ML, narrowMargin), math.Min(pc2.MR, narrowMargin)
			}
			pc2.Body -= v.shrink
			pc2.Head = math.Max(pc2.Head-v.shrink, 5)
			pc2.Tight = v.tight
			lp, err := planWith(m, ms, pc2, status)
			if err == nil {
				return lp, nil
			}
			lastErr = err
		}
	}
}

// planFixedPaper lays a register out on the Legal or Foolscap page chosen in
// the builder, in the chosen orientation. It uses the same fallbacks as A3
// (smaller type, tighter minimum widths, then narrow side margins unless the
// page setup fixed them). If the columns still do not fit, it reports that
// instead of moving to another paper.
func planFixedPaper(m *docModel, ms measurer, sz render.PageSize, ncols int, status string) (*layoutPlan, error) {
	pc := pageClassFor(sz, ncols)
	m.Setup.apply(&pc)
	var lastErr error
	for _, v := range []struct {
		shrink float64
		tight  bool
		narrow bool
	}{{0, false, false}, {0.5, false, false}, {1, false, false}, {1, true, false}, {1.5, true, false}, {1.5, true, true}} {
		pc2 := pc
		if v.narrow {
			if m.Setup.MarginLeft > 0 || m.Setup.MarginRight > 0 {
				continue
			}
			pc2.ML, pc2.MR = math.Min(pc2.ML, narrowMargin), math.Min(pc2.MR, narrowMargin)
		}
		pc2.Body -= v.shrink
		pc2.Head = math.Max(pc2.Head-v.shrink, 5)
		pc2.Tight = v.tight
		lp, err := planWith(m, ms, pc2, status)
		if err == nil {
			return lp, nil
		}
		lastErr = err
	}
	return nil, lastErr
}

// narrowMargin is the smallest side margin (pt, about 6.4 mm) the layout
// uses, and only when a register does not fit A3 landscape otherwise.
const narrowMargin = 18.0

func planWith(m *docModel, ms measurer, pc pageClass, status string) (*layoutPlan, error) {
	lp := &layoutPlan{PC: pc, Scripts: map[string]bool{}}
	W, H := pc.Size.W, pc.Size.H
	lp.ContentW = W - pc.ML - pc.MR
	cols := m.Columns
	n := len(cols)

	// ---- column widths: minimum from unbreakable content, rest by weight.
	minW := make([]float64, n)
	weight := make([]float64, n)
	for j, c := range cols {
		floor, headCap, textCap, wordCap := 24.0, 46.0, 70.0, 90.0
		if pc.Tight {
			floor, headCap, textCap, wordCap = 18, 30, 46, 56
		}
		if isDayCol(c) {
			floor = 12
		}
		mw := floor
		headWord := 0.0
		for _, t := range tokens(strings.ReplaceAll(c.Label, "\n", " ")) {
			headWord = math.Max(headWord, ms.width(strings.TrimRight(t, " "), pc.Head, true))
		}
		mw = math.Max(mw, math.Min(headWord, headCap)+2*pad)
		mw = math.Max(mw, ms.width(c.Number, pc.Head, true)+2*pad)
		total := 0.0
		cnt := 0
		for _, r := range m.Rows {
			v := r[j]
			if v == "" {
				continue
			}
			if h, mm, ok := strings.Cut(v, ":"); ok && attTimeRe.MatchString(c.Binding) {
				// a time of day in a per-day column may print as "08:" over "00"
				// (31 in/out pairs do not fit one line each on A3)
				mw = math.Max(mw, math.Max(ms.width(h+":", pc.Body, false), ms.width(mm, pc.Body, false))+2*pad)
			} else if isNumeric(v) || !strings.ContainsAny(v, " /-") {
				lim := 1e9
				if !isNumeric(v) {
					lim = wordCap // long unbreakable text may still break by character
				}
				mw = math.Max(mw, math.Min(ms.width(v, pc.Body, false), lim)+2*pad)
			} else {
				longest := 0.0
				for _, t := range tokens(v) {
					longest = math.Max(longest, ms.width(strings.TrimRight(t, " "), pc.Body, false))
				}
				mw = math.Max(mw, math.Min(longest, textCap)+2*pad)
			}
			total += ms.width(v, pc.Body, false)
			cnt++
		}
		if m.Totals != nil && m.Totals[j] != "" {
			mw = math.Max(mw, ms.width(m.Totals[j], pc.Body, true)+2*pad)
		}
		minW[j] = math.Ceil(mw*4) / 4
		switch {
		case isDayCol(c) || c.Binding == "calc.serial":
			weight[j] = 0
		case isNumeric(firstNonEmpty(m.Rows, j)) || m.Money[j]:
			weight[j] = 0.6
		default:
			avg := 0.0
			if cnt > 0 {
				avg = total / float64(cnt)
			}
			weight[j] = math.Min(math.Max(avg/40, 1), 4) + math.Min(ms.width(c.Label, pc.Head, true)/250, 1)
			if isSignBinding(c.Binding) {
				weight[j] = 1.2
			}
		}
	}
	applyCanvasWeights(m, minW, weight, lp.ContentW)
	sumMin, sumWt := 0.0, 0.0
	for j := range cols {
		sumMin += minW[j]
		sumWt += weight[j]
	}
	if sumMin > lp.ContentW {
		return nil, &blockErr{code: "LAYOUT_TOO_WIDE", field: m.Entry.ID, msg: fmt.Sprintf("Columns need %.0fpt but the widest page offers %.0fpt; no value was shrunk or truncated.", sumMin, lp.ContentW)}
	}
	extra := lp.ContentW - sumMin
	lp.ColW = make([]float64, n)
	acc := 0.0
	for j := range cols {
		add := 0.0
		if sumWt > 0 {
			add = extra * weight[j] / sumWt
		} else {
			add = extra / float64(n)
		}
		lp.ColW[j] = math.Floor((minW[j]+add)*100) / 100
		acc += lp.ColW[j]
	}
	lp.ColW[n-1] += math.Floor((lp.ContentW-acc)*100) / 100

	note := lp.note

	// ---- title block (page 1) and header block
	e := m.Entry
	lp.planTitle(m, ms)
	hcols := pc.HeaderCols
	if len(m.Header) < 2 {
		hcols = 1
	}
	lp.HF, lp.HFRowH, lp.HFH = lp.planHF(m.Header, hcols, pc.Body, 0, ms)
	for _, sec := range m.Sections {
		hf, rh, hh := lp.planHF(sec.Header, hcols, pc.Body, 0, ms)
		lp.SecHF, lp.SecHFRowH, lp.SecHFH = append(lp.SecHF, hf), append(lp.SecHFRowH, rh), append(lp.SecHFH, hh)
	}
	lp.planCanvas(m, ms)

	// ---- continuation line (pages 2..n)
	lp.ContLine = strings.TrimSpace(joinNonEmpty(" · ", e.FormCode, e.Title, m.PeriodTxt, m.Entry.State))
	note(lp.ContLine)
	lp.ContH = 10 + lineH(pc.Sub, hasIndic(lp.ContLine)) + 6

	// ---- headings
	hlhd := lineH(pc.Head, false)
	hasGroup := false
	for _, c := range cols {
		if strings.TrimSpace(c.Group) != "" {
			hasGroup = true
		}
	}
	spanW := func(a, k int) float64 {
		w := 0.0
		for j := a; j < a+k; j++ {
			w += lp.ColW[j]
		}
		return w
	}
	hlines := func(s string, w float64) []string {
		note(s)
		return ms.wrap(strings.TrimSpace(strings.ReplaceAll(s, " ", " ")), w-2*pad, pc.Head, true)
	}
	heightOf := func(lines []string, s string) float64 {
		return float64(len(lines))*lineH(pc.Head, hasIndic(s)) + 2*vpad
	}
	spanLabelH := 0.0
	for j := 0; j < n; {
		c := cols[j]
		if hasGroup && strings.TrimSpace(c.Group) != "" {
			k := 1
			for j+k < n && cols[j+k].Group == c.Group {
				k++
			}
			g := headCell{Text: c.Group, Col: j, Span: k, RowSpan: 1}
			g.Lines = hlines(c.Group, spanW(j, k))
			lp.GroupH = math.Max(lp.GroupH, heightOf(g.Lines, c.Group))
			lp.GroupRow = append(lp.GroupRow, g)
			for q := j; q < j+k; q++ {
				lc := headCell{Text: cols[q].Label, Col: q, Span: 1, RowSpan: 1}
				lc.Lines = hlines(cols[q].Label, lp.ColW[q])
				lp.LabelH = math.Max(lp.LabelH, heightOf(lc.Lines, cols[q].Label))
				lp.LabelRow = append(lp.LabelRow, lc)
			}
			j += k
			continue
		}
		rs := 1
		if hasGroup {
			rs = 2
		}
		lc := headCell{Text: c.Label, Col: j, Span: 1, RowSpan: rs}
		lc.Lines = hlines(c.Label, lp.ColW[j])
		if hasGroup {
			spanLabelH = math.Max(spanLabelH, heightOf(lc.Lines, c.Label))
			lp.GroupRow = append(lp.GroupRow, lc) // rowspan cell starts in the group row
		} else {
			lp.LabelH = math.Max(lp.LabelH, heightOf(lc.Lines, c.Label))
			lp.LabelRow = append(lp.LabelRow, lc)
		}
		j++
	}
	if hasGroup {
		lp.GroupH = math.Max(lp.GroupH, hlhd+2*vpad)
		lp.LabelH = math.Max(lp.LabelH, hlhd+2*vpad)
		if spanLabelH > lp.GroupH+lp.LabelH {
			lp.LabelH = spanLabelH - lp.GroupH
		}
		lp.GroupH = math.Ceil(lp.GroupH)
	}
	lp.LabelH = math.Ceil(math.Max(lp.LabelH, hlhd+2*vpad))
	// numbering row: day columns without a number join the preceding cell.
	anyNum := false
	for j := 0; j < n; {
		c := cols[j]
		k := 1
		for isDayCol(c) && j+k < n && isDayCol(cols[j+k]) && strings.TrimSpace(cols[j+k].Number) == "" {
			k++
		}
		num := strings.TrimSpace(c.Number)
		if num != "" {
			anyNum = true
		}
		lp.NumRow = append(lp.NumRow, headCell{Text: num, Lines: []string{num}, Col: j, Span: k, RowSpan: 1})
		j += k
	}
	if anyNum {
		lp.NumH = math.Ceil(hlhd + 2*vpad)
	} else {
		lp.NumRow = nil
	}

	// ---- body rows
	for _, r := range m.Rows {
		cells := make([][]string, n)
		h := pc.MinRowH
		for j, v := range r {
			note(v)
			if v == "" {
				continue
			}
			if isNumeric(v) {
				cells[j] = []string{v}
				if ms.width(v, pc.Body, false) > lp.ColW[j]-2*pad+1e-6 {
					return nil, &blockErr{code: "LAYOUT_AMOUNT_WIDTH", field: colName(cols[j]), msg: "This exact value cannot be printed on one line in its column; no value was truncated or rounded."}
				}
			} else {
				cells[j] = ms.wrap(v, lp.ColW[j]-2*pad, pc.Body, false)
			}
			h = math.Max(h, float64(len(cells[j]))*lineH(pc.Body, hasIndic(v))+2*vpad)
		}
		lp.Cells = append(lp.Cells, cells)
		lp.RowH = append(lp.RowH, math.Ceil(h))
	}
	if m.EmptyNote != "" {
		lp.NoteLines = ms.wrap(m.EmptyNote, lp.ContentW-2*pad, pc.Body, false)
		lp.NoteH = math.Ceil(float64(len(lp.NoteLines))*lineH(pc.Body, false) + 4*vpad + 6)
	}
	if m.Totals != nil {
		lp.TotalLine = make([][]string, n)
		for j, v := range m.Totals {
			if v != "" {
				lp.TotalLine[j] = []string{v}
			}
		}
		lp.TotalsH = pc.MinRowH
	}

	lp.planFooter(m, ms)
	lp.planCanvasFooter(m, ms)
	lp.planPageFooter(status, ms)
	pc = lp.PC

	// A hand-entry reference copy (a register kept by hand, e.g. TN IR Form
	// II and TN OSHWC Forms XVIII-E and XVIII-F) has no data rows: rule the
	// rest of the page with empty rows to write in by hand.
	if handEntryRuled(m) && len(lp.RowH) == 0 && len(m.Sections) == 0 {
		lp.handRows = true
	}

	// ---- explicit pagination
	avail := func(first bool) float64 {
		a := H - pc.MT - pc.MB - lp.theadH() - pageSlack
		if first {
			a -= lp.TitleH + lp.HFH
		} else {
			a -= lp.ContH
		}
		return a
	}
	tail := lp.TotalsH + lp.FooterH + lp.NoteH
	if lp.TotalsH > 0 {
		tail += rowSlack
	}
	if avail(false) < pc.MinRowH+tail || avail(true) < pc.MinRowH {
		return nil, &blockErr{code: "LAYOUT_TOO_TALL", field: m.Entry.ID, msg: "Title, header block and headings leave no room for rows on this page size."}
	}
	if lp.handRows {
		lp.ruleHandEntryRows(m, avail(true)-tail, pc.MinRowH)
	}
	if len(m.Sections) > 0 {
		if err := lp.paginateSections(m, avail, tail); err != nil {
			return nil, err
		}
		return lp, nil
	}
	i, first := 0, true
	nrows := len(lp.RowH)
	for {
		a := avail(first)
		start, used := i, 0.0
		for i < nrows && used+lp.RowH[i]+rowSlack <= a {
			used += lp.RowH[i] + rowSlack
			i++
		}
		if i == start && i < nrows {
			return nil, &blockErr{code: "CELL_TEXT_OVERFLOW", field: m.RowRef[i], msg: "One register row is taller than a page; no text was truncated."}
		}
		if i >= nrows {
			if used+tail <= a {
				lp.Pages = append(lp.Pages, [2]int{start, i})
				break
			}
			// Carry the last row over so the totals and signatures are not orphaned.
			if i-start > 1 {
				lp.Pages = append(lp.Pages, [2]int{start, i - 1})
				lp.Pages = append(lp.Pages, [2]int{i - 1, i})
			} else {
				lp.Pages = append(lp.Pages, [2]int{start, i})
				lp.Pages = append(lp.Pages, [2]int{i, i})
			}
			break
		}
		lp.Pages = append(lp.Pages, [2]int{start, i})
		first = false
	}
	return lp, nil
}

// paginateSections breaks a per-worker register: each worker starts a new
// page with the title and their own header block, and their last page ends
// with the signature blocks.
func (lp *layoutPlan) paginateSections(m *docModel, avail func(bool) float64, tail float64) error {
	pc := lp.PC
	nrows := len(lp.RowH)
	for si, sec := range m.Sections {
		end := nrows
		if si+1 < len(m.Sections) {
			end = m.Sections[si+1].Start
		}
		room := func(open bool) float64 {
			if open {
				return avail(true) + lp.HFH - lp.SecHFH[si]
			}
			return avail(false)
		}
		if room(true) < pc.MinRowH {
			return &blockErr{code: "LAYOUT_TOO_TALL", field: m.Entry.ID, msg: "Title, header block and headings leave no room for rows on this page size."}
		}
		add := func(pr [2]int, open, close bool) {
			lp.Pages = append(lp.Pages, pr)
			lp.PageSec = append(lp.PageSec, si)
			lp.PageOpen = append(lp.PageOpen, open)
			lp.PageClose = append(lp.PageClose, close)
		}
		i, open := sec.Start, true
		for {
			a := room(open)
			start, used := i, 0.0
			for i < end && used+lp.RowH[i]+rowSlack <= a {
				used += lp.RowH[i] + rowSlack
				i++
			}
			if i == start && i < end {
				return &blockErr{code: "CELL_TEXT_OVERFLOW", field: m.RowRef[i], msg: "One register row is taller than a page; no text was truncated."}
			}
			if i >= end {
				if used+tail <= a {
					add([2]int{start, i}, open, true)
				} else {
					add([2]int{start, i}, open, false)
					add([2]int{i, i}, false, true)
				}
				break
			}
			add([2]int{start, i}, open, false)
			open = false
		}
	}
	return nil
}

// planFooter wraps the signature blocks printed after the table.
func (lp *layoutPlan) planFooter(m *docModel, ms measurer) {
	pc := lp.PC
	if k := len(m.Entry.FooterLines); k > 0 {
		bw := math.Min(lp.ContentW/float64(k)-12, 220)
		maxl := 1
		for _, f := range m.Entry.FooterLines {
			lp.note(f)
			// A signatory block (signatory.go) is one footer line with a
			// "\n" per printed line; each part wraps on its own.
			var lines []string
			for _, part := range strings.Split(strings.TrimSpace(f), "\n") {
				lines = append(lines, ms.wrap(strings.TrimSpace(part), bw, pc.Body, true)...)
			}
			lp.Footer = append(lp.Footer, tline{Lines: lines, Size: pc.Body, Bold: true, LH: lineH(pc.Body, hasIndic(f))})
			maxl = max(maxl, len(lines))
		}
		lp.FooterH = sigBlockH + float64(maxl)*lineH(pc.Body, true)
	}
}

// planPageFooter grows the bottom margin when a long status text wraps.
func (lp *layoutPlan) planPageFooter(status string, ms measurer) {
	lp.note(status)
	lines := ms.wrap(pageFooterText(status, 99, 99), lp.ContentW-12, footerSize, false)
	if need := float64(len(lines))*lineH(footerSize, hasIndic(status)) + 18; need > lp.PC.MB {
		lp.PC.MB = math.Ceil(need)
	}
}

// planForm lays out a column-less format (employment card, wage slip, ID
// card): one card per employee, each with the title lines, the label/value
// fields on thin rules (Karma sample style) and the signature blocks. Each
// card is a document issued to one worker (CLRA Form XIV employment card,
// wage slip, ID card), so every card gets its own A4 portrait page: it can
// be printed, signed and handed over on its own, and no worker's card
// carries another worker's particulars.
const maxCardsPerPage = 1

func planForm(m *docModel, ms measurer, status string) (*layoutPlan, error) {
	sz := render.A4Portrait
	var lastErr error
	// The roomiest layout in which every card fits on its page.
	for _, cfg := range []struct {
		size   float64
		cols   int
		minRow float64
	}{{9, 1, 16}, {8.5, 1, 14}, {8.5, 2, 15}, {8, 2, 14}, {7.5, 2, 13}} {
		if cfg.cols > 1 && len(m.Header) < 6 {
			continue
		}
		pc := pageClassFor(sz, 0)
		pc.Body, pc.Title, pc.Sub = cfg.size, cfg.size+2.5, cfg.size-1.5
		lp := &layoutPlan{PC: pc, Scripts: map[string]bool{}, Form: true, CardCols: cfg.cols}
		lp.ContentW = sz.W - pc.ML - pc.MR
		lp.planTitle(m, ms)
		for _, card := range m.Cards {
			rows, rh, tot := lp.planHF(card, cfg.cols, pc.Body, cfg.minRow, ms)
			lp.CardHF = append(lp.CardHF, rows)
			lp.CardRowH = append(lp.CardRowH, rh)
			lp.CardH = append(lp.CardH, tot)
		}
		lp.HF, lp.HFRowH = lp.CardHF[0], lp.CardRowH[0]
		lp.planFooter(m, ms)
		if lp.FooterH > 0 {
			lp.FooterH -= sigBlockH - cardSigH
		}
		lp.planPageFooter(status, ms)
		avail := sz.H - lp.PC.MT - lp.PC.MB - pageSlack
		start, used := 0, 0.0
		ok := true
		for i, h := range lp.CardH {
			ch := lp.cardHeight(h)
			if ch > avail {
				ok = false
				lastErr = &blockErr{code: "LAYOUT_TOO_TALL", field: m.Entry.ID, msg: "One card does not fit on an A4 page; no text was truncated."}
				break
			}
			if i > start && (used+ch > avail || i-start >= maxCardsPerPage) {
				lp.Pages = append(lp.Pages, [2]int{start, i})
				start, used = i, 0
			}
			used += ch
		}
		if !ok {
			continue
		}
		lp.Pages = append(lp.Pages, [2]int{start, len(lp.CardH)})
		return lp, nil
	}
	return nil, lastErr
}

const (
	cardSigH   = 26.0 // signature space inside a card
	cardGap    = 16.0 // gap with a dashed cut line between cards
	cardBottom = 6.0
)

// cardHeight is the full printed height of one card including the cut gap.
func (lp *layoutPlan) cardHeight(fields float64) float64 {
	return 10 + lp.TitleH - 10 + fields + lp.FooterH + cardBottom + cardGap
}

func (lp *layoutPlan) note(s string) {
	for _, r := range s {
		if r == 0x20B9 {
			lp.Scripts["devanagari"] = true
		}
		if r >= 0x0C80 && r <= 0x0CFF {
			lp.Scripts[scriptKannada] = true
		}
		for _, f := range scriptFonts {
			if r >= f.Lo && r <= f.Hi {
				lp.Scripts[f.Script] = true
			}
		}
	}
}

// isFormTitleLine reports whether a title line is (or contains) the form code
// or form title, which print bold; other lines are sub-titles.
func isFormTitleLine(e workforce.FormatEntry, s string) bool {
	l := strings.ToLower(strings.TrimSpace(s))
	if l == "" {
		return false
	}
	for _, k := range []string{e.FormCode, e.Title} {
		k = strings.ToLower(strings.TrimSpace(k))
		if k != "" && (l == k || strings.Contains(l, k) || (len(l) > 5 && strings.Contains(k, l))) {
			return true
		}
	}
	return false
}

// planTitle wraps the printed title lines (centred; form code and title bold)
// and the rule reference when no title line already carries it.
func (lp *layoutPlan) planTitle(m *docModel, ms measurer) {
	e, pc := m.Entry, lp.PC
	isTitle := func(s string) bool { return isFormTitleLine(e, s) }
	addTitle := func(s string, size float64, bold bool) {
		lp.note(s)
		lh := lineH(size, hasIndic(s))
		lines := ms.wrap(s, lp.ContentW*0.92, size, bold)
		lp.Title = append(lp.Title, tline{Lines: lines, Size: size, Bold: bold, LH: lh})
		lp.TitleH += float64(len(lines)) * lh
	}
	titleLines := e.TitleLines
	if len(titleLines) == 0 {
		titleLines = []string{e.FormCode, e.Title}
	}
	ruleSeen := e.RuleRef == ""
	for _, t := range titleLines {
		t = strings.TrimSpace(strings.ReplaceAll(t, "\u00a0", " "))
		if t == "" {
			continue
		}
		if e.RuleRef != "" && strings.Contains(strings.ToLower(t), strings.ToLower(ruleRefCore(e.RuleRef))) {
			ruleSeen = true
		}
		if isTitle(t) {
			addTitle(t, pc.Title, true)
		} else {
			addTitle(t, pc.Sub, false)
		}
	}
	if !ruleSeen {
		// G-04, EDG-05: a rule reference that already carries its own brackets,
		// round or square, is not bracketed again.
		ref := printedRuleRef(e.RuleRef)
		addTitle(ref, pc.Sub, false)
	}
	lp.TitleH += 10 + 8 // top rule gap + gap below titles
}

// planHF lays out label/value fields in hcols columns. minRow adds air for
// stand-alone forms (cards, slips) in the style of the Karma sample.
func (lp *layoutPlan) planHF(header []headerVal, hcols int, hsize, minRow float64, ms measurer) ([][]hfCell, []float64, float64) {
	var rows [][]hfCell
	var rowH []float64
	total := 0.0
	fieldW := (lp.ContentW - hfGap*float64(hcols-1)) / float64(hcols)
	hlh := lineH(hsize, false)
	for i := 0; i < len(header); i += hcols {
		var row []hfCell
		rh := minRow
		for k := 0; k < hcols && i+k < len(header); k++ {
			h := header[i+k]
			lp.note(h.Label)
			lp.note(h.Value)
			lw := math.Ceil(math.Min(ms.width(strings.TrimSpace(h.Label), hsize, true)+6, fieldW*0.46))
			lab := ms.wrap(strings.TrimSpace(h.Label), lw-6, hsize, true)
			val := ms.wrap(h.Value, fieldW-lw-4, hsize, false)
			row = append(row, hfCell{Label: lab, Value: val, LabelW: lw})
			l := math.Max(float64(len(lab)), float64(len(val)))
			if hasIndic(h.Label + h.Value) {
				l *= lineH(hsize, true) / hlh
			}
			rh = math.Max(rh, l*hlh+5)
		}
		rows = append(rows, row)
		rowH = append(rowH, math.Ceil(rh))
		total += math.Ceil(rh)
	}
	if len(header) > 0 {
		total += 8
	}
	return rows, rowH, total
}

func firstNonEmpty(rows [][]string, j int) string {
	for _, r := range rows {
		if r[j] != "" {
			return r[j]
		}
	}
	return ""
}

// FooterNote prints "Prepared with Records by Karma" and the data-warning
// status (the open-observations line) in the page footer of statutory
// registers. Off by default: a register carries its page number only, and the
// observations are on the advisory. RECORDS_REGISTER_FOOTER_NOTE=on turns it on.
var FooterNote = os.Getenv("RECORDS_REGISTER_FOOTER_NOTE") == "on"

func pageFooterText(status string, x, y int) string {
	if !FooterNote {
		return fmt.Sprintf("Page %d of %d", x, y)
	}
	parts := []string{"Prepared with Records by Karma"}
	if s := strings.TrimSpace(status); s != "" {
		parts = append(parts, s)
	}
	parts = append(parts, fmt.Sprintf("Page %d of %d", x, y))
	return strings.Join(parts, " · ")
}

type blockErr struct{ code, field, msg string }

func (b *blockErr) Error() string { return b.code + " " + b.field + ": " + b.msg }

// ---------- HTML ----------

func f2(v float64) string {
	s := strconv.FormatFloat(v, 'f', 2, 64)
	s = strings.TrimRight(strings.TrimRight(s, "0"), ".")
	if s == "-0" {
		return "0"
	}
	return s
}

func esc(s string) string { return html.EscapeString(s) }

func escLines(lines []string) string {
	out := make([]string, len(lines))
	for i, l := range lines {
		out[i] = esc(l)
	}
	return strings.Join(out, "\n")
}

type htmlAssets struct {
	latin     map[string][]byte // render.PinnedFontFiles
	scripts   map[string][2][]byte
	watermark []byte
}

// buildHTML writes the explicit-page HTML document for the plan.
func buildHTML(m *docModel, lp *layoutPlan, as htmlAssets, req workforce.RenderRequest) []byte {
	pc := lp.PC
	var d bytes.Buffer
	d.WriteString("<!DOCTYPE html>\n<html lang=\"en\"><head><meta charset=\"utf-8\">\n")
	d.WriteString(`<meta http-equiv="Content-Security-Policy" content="` + render.PrintCSP + `">` + "\n")
	fmt.Fprintf(&d, "<title>%s</title>\n<style>\n", esc(joinNonEmpty(" ", m.Entry.FormCode, m.Entry.Title)))
	face := func(family, weight, mime, format string, b []byte) {
		fmt.Fprintf(&d, "@font-face{font-family:\"%s\";font-weight:%s;font-style:normal;font-display:block;src:url(data:%s;base64,%s) format(\"%s\")}\n", family, weight, mime, base64.StdEncoding.EncodeToString(b), format)
	}
	face("RecLatin", "400", "font/ttf", "truetype", as.latin["LiberationSans-Regular.ttf"])
	face("RecLatin", "700", "font/ttf", "truetype", as.latin["LiberationSans-Bold.ttf"])
	// Stack order matches classifyRune: Latin, then the vendored scripts in
	// scriptFonts order (Devanagari first, so danda and the rupee sign come
	// from it), then Kannada last.
	families := []string{`"RecLatin"`}
	for _, f := range scriptFonts {
		if lp.Scripts[f.Script] {
			b := as.scripts[f.Script]
			face(f.CSSFamily, "400", "font/woff2", "woff2", b[0])
			face(f.CSSFamily, "700", "font/woff2", "woff2", b[1])
			families = append(families, `"`+f.CSSFamily+`"`)
		}
	}
	if lp.Scripts[scriptKannada] {
		face("RecKannada", "400", "font/ttf", "truetype", as.latin["NotoSansKannada-Regular.ttf"])
		face("RecKannada", "700", "font/ttf", "truetype", as.latin["NotoSansKannada-Bold.ttf"])
		families = append(families, `"RecKannada"`)
	}
	W, H := pc.Size.W, pc.Size.H
	fmt.Fprintf(&d, "@page %s{size:%spt %spt;margin:0}\n", pc.CSS, f2(W), f2(H))
	fmt.Fprintf(&d, `html,body{margin:0;padding:0;background:#ffffff}
*{box-sizing:border-box}
body{font-family:%s;font-synthesis:none;font-kerning:none;font-variant-ligatures:none;color:%s;-webkit-print-color-adjust:exact;print-color-adjust:exact}
.pg{position:relative;overflow:hidden;break-after:page;page-break-after:always;background:#ffffff;page:%s;width:%spt;height:%spt}
.pg:last-child{break-after:auto;page-break-after:auto}
.ct{position:absolute;z-index:1;left:%spt;top:%spt;width:%spt}
.rule{position:relative;height:10pt;border-top:1pt solid %s}
.tl{text-align:center;white-space:pre;margin:0;overflow:visible}
.gap{height:8pt}
table{border-collapse:collapse;table-layout:fixed;border-spacing:0}
table.hb td{padding:0;vertical-align:bottom;white-space:pre;font-size:%spt;line-height:%spt}
table.hb td.hl{font-weight:700;padding-right:6pt}
table.hb td.hv{border-bottom:0.5pt solid %s;padding-left:2pt;padding-bottom:1pt}
table.g td,table.g th{border:0.5pt solid %s;padding:0 %spt;white-space:pre;overflow:visible;vertical-align:middle;font-weight:400;font-size:%spt;line-height:%spt}
table.g thead th{background:%s;font-weight:700;text-align:center;font-size:%spt;line-height:%spt}
table.g td.r{text-align:right} table.g td.c{text-align:center} table.g td.l{text-align:left}
table.g tr.tot td{font-weight:700}
table.g td.note{text-align:center;color:%s;font-style:normal}
.cont{white-space:pre;font-size:%spt;line-height:%spt;height:%spt;display:flex;justify-content:space-between}
.sig{display:flex;justify-content:space-between;align-items:flex-end;height:%spt}
.sig div{text-align:center;white-space:pre;font-weight:700;border-top:0.5pt solid %s;padding-top:3pt}
.sig.one{justify-content:flex-end}
.card{overflow:hidden}
.cut{height:%spt;border-top:0.5pt dashed %s;margin-top:%spt}
.pf{position:absolute;z-index:1;left:%spt;width:%spt;bottom:12pt;font-size:%spt;line-height:%spt;color:%s;white-space:pre-wrap}
.pf b{display:inline-block;width:4pt;height:4pt;background:%s;margin-right:4pt;vertical-align:middle}
`, strings.Join(families, ","), colText, pc.CSS, f2(W), f2(H), f2(pc.ML), f2(pc.MT), f2(lp.ContentW), colLine,
		f2(pc.Body), f2(lineH(pc.Body, false)), colBorder,
		colBorder, f2(pad), f2(pc.Body), f2(lineH(pc.Body, false)), colBand, f2(pc.Head), f2(lineH(pc.Head, false)),
		colMuted, f2(pc.Sub), f2(lineH(pc.Sub, true)), f2(lp.ContH-10), f2(lp.FooterH), colText,
		f2(cardGap/2), colBorder, f2(cardGap/2),
		f2(pc.ML), f2(lp.ContentW), f2(footerSize), f2(lineH(footerSize, false)), colMuted, colLine)
	if req.Watermark {
		wh := H * 0.52
		ww := wh * watermarkW / watermarkH
		left, top := (W-ww)/2, (H-wh)/2
		if m.Setup.WatermarkZone == "footer" { // small mark in the bottom-right margin (pagesetup.go)
			wh = math.Max(math.Min(pc.MB-6, 28), 10)
			ww = wh * watermarkW / watermarkH
			left, top = W-pc.MR-ww, H-wh-3
		}
		fmt.Fprintf(&d, ".wm{position:absolute;z-index:0;pointer-events:none;left:%spt;top:%spt;width:%spt;height:%spt;background:url(data:image/png;base64,%s) center/contain no-repeat;opacity:%s}\n", f2(left), f2(top), f2(ww), f2(wh), base64.StdEncoding.EncodeToString(as.watermark), wmOpacity)
	}
	d.WriteString("</style></head><body>\n")
	total := len(lp.Pages)
	for pi, pr := range lp.Pages {
		fmt.Fprintf(&d, "<div class=\"pg\" data-page=\"%d\">\n", pi+1)
		if req.Watermark {
			d.WriteString("<div class=\"wm\"></div>\n")
		}
		d.WriteString("<div class=\"ct\"><div class=\"rule\"></div>\n")
		if lp.Form {
			for ci := pr[0]; ci < pr[1]; ci++ {
				if ci > pr[0] {
					fmt.Fprintf(&d, "<div class=\"cut\"></div>\n")
				}
				fmt.Fprintf(&d, "<div class=\"card\" data-card=\"%d\" style=\"height:%spt\">\n", ci+1, f2(lp.cardHeight(lp.CardH[ci])-cardGap-10))
				writeTitle(&d, lp)
				writeHF(&d, lp.CardHF[ci], lp.CardRowH[ci], lp.CardCols, lp.ContentW)
				writeSig(&d, lp)
				d.WriteString("</div>\n")
			}
		} else if lp.opensBlock(pi) {
			for _, t := range lp.Title {
				w := "400"
				if t.Bold {
					w = "700"
				}
				fmt.Fprintf(&d, "<div class=\"tl\" style=\"font-size:%spt;line-height:%spt;height:%spt;font-weight:%s\">%s</div>\n", f2(t.Size), f2(t.LH), f2(float64(len(t.Lines))*t.LH), w, escLines(t.Lines))
			}
			d.WriteString("<div class=\"gap\"></div>\n")
			writeCanvasBand(&d, lp)
			ncell := pc.HeaderCols
			if len(m.Header) < 2 {
				ncell = 1
			}
			if lp.Canvas != nil && lp.CanvasHeader != nil {
				ncell = pc.HeaderCols
				if len(lp.CanvasHeader) < 2 {
					ncell = 1
				}
			}
			if lp.PageSec != nil {
				si := lp.PageSec[pi]
				writeHF(&d, lp.SecHF[si], lp.SecHFRowH[si], ncell, lp.ContentW)
			} else {
				writeHF(&d, lp.HF, lp.HFRowH, ncell, lp.ContentW)
			}
		} else {
			fmt.Fprintf(&d, "<div class=\"cont\"><span>%s</span><span>(continued)</span></div>\n", esc(lp.ContLine))
		}
		if !lp.Form {
			writeTable(&d, m, lp, pr, pi == total-1)
		}
		if lp.closesBlock(pi) && !lp.Form {
			if lp.CanvasSig != nil && len(lp.Footer) > 0 {
				writeCanvasSig(&d, lp)
			} else {
				writeSig(&d, lp)
			}
		}
		d.WriteString("</div>\n")
		fmt.Fprintf(&d, "<div class=\"pf\"><b></b>%s</div>\n", esc(pageFooterText(req.Status, pi+1, total)))
		d.WriteString("</div>\n")
	}
	d.WriteString("</body></html>\n")
	return d.Bytes()
}

func writeTitle(d *bytes.Buffer, lp *layoutPlan) {
	for _, t := range lp.Title {
		w := "400"
		if t.Bold {
			w = "700"
		}
		fmt.Fprintf(d, "<div class=\"tl\" style=\"font-size:%spt;line-height:%spt;height:%spt;font-weight:%s\">%s</div>\n", f2(t.Size), f2(t.LH), f2(float64(len(t.Lines))*t.LH), w, escLines(t.Lines))
	}
	d.WriteString("<div class=\"gap\"></div>\n")
}

// writeSig writes the signature blocks (a rule with the caption below).
func writeSig(d *bytes.Buffer, lp *layoutPlan) {
	if len(lp.Footer) == 0 {
		return
	}
	cls := "sig"
	if len(lp.Footer) == 1 {
		cls = "sig one"
	}
	bw := math.Min(lp.ContentW/float64(len(lp.Footer))-12, 220)
	fmt.Fprintf(d, "<div class=\"%s\" style=\"height:%spt\">", cls, f2(lp.FooterH))
	for _, f := range lp.Footer {
		fmt.Fprintf(d, "<div style=\"width:%spt;font-size:%spt;line-height:%spt\">%s</div>", f2(bw), f2(f.Size), f2(f.LH), escLines(f.Lines))
	}
	d.WriteString("</div>\n")
}

// writeHF writes the label/value header block (labels bold, values on a
// thin rule, blank rule when the value is not supplied).
func writeHF(d *bytes.Buffer, rows [][]hfCell, rowH []float64, ncell int, contentW float64) {
	if len(rows) == 0 {
		return
	}
	fieldW := (contentW - hfGap*float64(ncell-1)) / float64(ncell)
	fmt.Fprintf(d, "<table class=\"hb\" style=\"width:%spt\"><colgroup>", f2(contentW))
	for k := 0; k < ncell; k++ {
		if k > 0 {
			fmt.Fprintf(d, `<col style="width:%spt">`, f2(hfGap))
		}
		fmt.Fprintf(d, `<col style="width:%spt">`, f2(fieldW))
	}
	d.WriteString("</colgroup>")
	for ri, row := range rows {
		fmt.Fprintf(d, "<tr style=\"height:%spt\">", f2(rowH[ri]))
		for k := 0; k < ncell; k++ {
			if k > 0 {
				d.WriteString("<td></td>")
			}
			if k >= len(row) {
				d.WriteString("<td></td>")
				continue
			}
			c := row[k]
			fmt.Fprintf(d, "<td><table style=\"width:%spt\"><tr><td class=\"hl\" style=\"width:%spt\">%s</td><td class=\"hv\">%s</td></tr></table></td>", f2(fieldW), f2(c.LabelW), escLines(c.Label), escLines(c.Value))
		}
		d.WriteString("</tr>\n")
	}
	d.WriteString("</table>\n<div class=\"gap\"></div>\n")
}

func writeTable(d *bytes.Buffer, m *docModel, lp *layoutPlan, pr [2]int, last bool) {
	fmt.Fprintf(d, "<table class=\"g\" style=\"width:%spt\"><colgroup>", f2(lp.ContentW))
	for _, w := range lp.ColW {
		fmt.Fprintf(d, `<col style="width:%spt">`, f2(w))
	}
	d.WriteString("</colgroup><thead>\n")
	th := func(c headCell) {
		attrs := ""
		if c.Span > 1 {
			attrs += fmt.Sprintf(` colspan="%d"`, c.Span)
		}
		if c.RowSpan > 1 {
			attrs += fmt.Sprintf(` rowspan="%d"`, c.RowSpan)
		}
		fmt.Fprintf(d, "<th%s>%s</th>", attrs, escLines(c.Lines))
	}
	if len(lp.GroupRow) > 0 {
		fmt.Fprintf(d, "<tr style=\"height:%spt\">", f2(lp.GroupH))
		for _, c := range lp.GroupRow {
			th(c)
		}
		d.WriteString("</tr>\n")
	}
	fmt.Fprintf(d, "<tr style=\"height:%spt\">", f2(lp.LabelH))
	for _, c := range lp.LabelRow {
		th(c)
	}
	d.WriteString("</tr>\n")
	if len(lp.NumRow) > 0 {
		fmt.Fprintf(d, "<tr style=\"height:%spt\">", f2(lp.NumH))
		for _, c := range lp.NumRow {
			th(c)
		}
		d.WriteString("</tr>\n")
	}
	d.WriteString("</thead><tbody>\n")
	for i := pr[0]; i < pr[1]; i++ {
		fmt.Fprintf(d, "<tr style=\"height:%spt\" data-row=\"%d\">", f2(lp.RowH[i]), i+1)
		for j, lines := range lp.Cells[i] {
			v := ""
			if !lp.handRows {
				v = m.Rows[i][j]
			}
			cls := "l"
			switch {
			case m.Columns[j].Binding == "calc.serial" || isDayCol(m.Columns[j]):
				cls = "c"
			case isNumeric(v) && !strings.HasPrefix(m.Columns[j].Binding, "emp."):
				// amounts and quantities; identifiers such as UAN stay left-aligned
				cls = "r"
			}
			fmt.Fprintf(d, "<td class=\"%s\">%s</td>", cls, escLines(lines))
		}
		d.WriteString("</tr>\n")
	}
	if last && lp.NoteH > 0 {
		fmt.Fprintf(d, "<tr style=\"height:%spt\"><td class=\"note\" colspan=\"%d\">%s</td></tr>\n", f2(lp.NoteH), len(m.Columns), escLines(lp.NoteLines))
	}
	if last && m.Totals != nil {
		fmt.Fprintf(d, "<tr class=\"tot\" style=\"height:%spt\">", f2(lp.TotalsH))
		// "Total" spans the leading non-money columns.
		lead := 0
		for lead < len(m.Columns) && !m.Money[lead] {
			lead++
		}
		if lead > 0 {
			fmt.Fprintf(d, "<td class=\"l\" colspan=\"%d\">Total</td>", lead)
		}
		for j := lead; j < len(m.Columns); j++ {
			fmt.Fprintf(d, "<td class=\"r\">%s</td>", escLines(lp.TotalLine[j]))
		}
		d.WriteString("</tr>\n")
	}
	d.WriteString("</tbody></table>\n")
}

// ruleRefEnclosure returns the closing bracket that matches the opening one at
// the start of ref and whether it is the last character. ok is false when ref
// does not start with ( or [. When no matching closer exists, closeAt is -1.
func ruleRefEnclosure(ref string) (closer byte, closeAt int, ok bool) {
	if ref == "" || (ref[0] != '(' && ref[0] != '[') {
		return 0, 0, false
	}
	closer = ')'
	if ref[0] == '[' {
		closer = ']'
	}
	depth := 0
	for i := 0; i < len(ref); i++ {
		switch ref[i] {
		case ref[0]:
			depth++
		case closer:
			depth--
			if depth == 0 {
				return closer, i, true
			}
		}
	}
	return closer, -1, true
}

// printedRuleRef is the rule reference as printed under the title: a plain
// reference gets round brackets, one that already carries its own ( ) or [ ]
// is left as it is (EDG-05, and G-04 before it), and a library reference that
// lost its closing bracket gets it back. Applying it twice changes nothing.
func printedRuleRef(ref string) string {
	ref = strings.TrimSpace(ref)
	if ref == "" {
		return ""
	}
	closer, at, ok := ruleRefEnclosure(ref)
	switch {
	case ok && at >= 0:
		return ref // already carries its own brackets (two library entries have text after the closer; printed as entered)
	case ok:
		return ref + string(closer)
	}
	return "(" + ref + ")"
}

// ruleRefCore is the reference without its own enclosing brackets, for finding
// it inside a title line that prints it with more text around it.
func ruleRefCore(ref string) string {
	ref = strings.TrimSpace(ref)
	if _, at, ok := ruleRefEnclosure(ref); ok {
		if at == len(ref)-1 {
			return strings.TrimSpace(ref[1:at])
		}
		if at < 0 {
			return strings.TrimSpace(ref[1:])
		}
	}
	return ref
}
