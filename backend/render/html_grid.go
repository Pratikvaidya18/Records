package render

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"html"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// HTMLGridVersion identifies the Go page planner/HTML writer that mirrors
// direct_pdf.py for the Chromium engine.
const HTMLGridVersion = "html-grid-1.0-mirrors-direct_pdf-3.2"

// fontNames and pinnedFontSHA256 mirror direct_pdf.py FONT_NAMES / PINNED.
// TestPinnedFontHashesMatchDirectPDF keeps the two in lock-step.
var fontNames = []string{"LiberationSans-Regular.ttf", "LiberationSans-Bold.ttf", "NotoSansKannada-Regular.ttf", "NotoSansKannada-Bold.ttf"}
var pinnedFontSHA256 = map[string]string{
	"NotoSansKannada-Regular.ttf": "892b841b0b87ca3c2702bdc78d3031c8220f53e8f5f496ec5e37ccf0ca03ddf7",
	"LiberationSans-Bold.ttf":     "1b5f2da6f4cadce4c05b9ecebe3a6fcd374eb95ae443605e799f4c3287978939",
	"LiberationSans-Regular.ttf":  "bade59d822652f76e6941aa87b40a87c13d1cc70db98ededb5011127efafd1d3",
	"NotoSansKannada-Bold.ttf":    "fcb9918669a24e33b1464b33eeac24e9a0f54a50393dfdaeb1e596cfcf2dac47",
}

type pinnedFonts struct {
	raw                                    map[string][]byte
	hashes                                 map[string]string
	regular, bold, kannadaReg, kannadaBold *ttfFont
}

// loadPinnedFonts reads the copies in <dir>/fonts and verifies them against
// the pinned hashes before any use. The verified bytes themselves are embedded
// into the HTML, so Chromium never re-reads a file after verification.
func loadPinnedFonts(dir string) (*pinnedFonts, error) {
	raw := map[string][]byte{}
	for _, n := range fontNames {
		b, err := os.ReadFile(filepath.Join(dir, "fonts", n))
		if err != nil {
			return nil, err
		}
		raw[n] = b
	}
	return pinnedFontsFromBytes(raw)
}

func pinnedFontsFromBytes(raw map[string][]byte) (*pinnedFonts, error) {
	p := &pinnedFonts{raw: raw, hashes: map[string]string{}}
	for _, n := range fontNames {
		sum := sha256.Sum256(raw[n])
		p.hashes[n] = hex.EncodeToString(sum[:])
		if p.hashes[n] != pinnedFontSHA256[n] {
			return nil, &layoutError{Code: "PINNED_FONT_MISMATCH", Coord: n}
		}
	}
	var err error
	for _, x := range []struct {
		dst **ttfFont
		n   string
	}{{&p.regular, fontNames[0]}, {&p.bold, fontNames[1]}, {&p.kannadaReg, fontNames[2]}, {&p.kannadaBold, fontNames[3]}} {
		if *x.dst, err = parseTTF(raw[x.n]); err != nil {
			return nil, err
		}
	}
	return p, nil
}

// layoutError carries the same codes direct_pdf.py raises; render.go maps the
// layout subset to BlockedError exactly as layoutFailure does for Python.
type layoutError struct {
	Code, Coord, Detail string
}

func (e *layoutError) Error() string {
	s := e.Code
	if e.Coord != "" {
		s += " " + e.Coord
	}
	if e.Detail != "" {
		s += " " + e.Detail
	}
	return s
}

type pageMapEntry struct {
	Sheet      string `json:"sheet"`
	SourceRows []int  `json:"source_rows"`
	PDFPage    int    `json:"pdf_page"`
}

type pagePlan struct {
	Sheet  *xSheet
	Rows   []int
	Cols   int
	W, H   float64
	Footer string
}

const pageMargin = 22.0

// planPages reproduces direct_pdf.py's sheet recognition and row chunking.
func planPages(w *xWorkbook) ([]pagePlan, error) {
	var out []pagePlan
	for _, s := range w.Sheets {
		var chunks [][]int
		var cols int
		var W, H float64
		switch {
		case s.Name == "DRAFT_STATUS":
			chunks, cols, W, H = [][]int{seq(1, 11)}, 1, 841.89, 595.28
		case strings.HasPrefix(s.Name, "FORM_XVII_"):
			chunks, cols, W, H = [][]int{seq(1, 33)}, 25, 1190.55, 841.89
		case s.Name == "DATA_QUALITY_SUMMARY":
			for i := 2; i <= s.MaxRow; i += 16 {
				chunks = append(chunks, append([]int{1}, seq(i, min(i+16, s.MaxRow+1))...))
			}
			cols, W, H = 7, 1190.55, 841.89
		default:
			return nil, &layoutError{Code: "UNEXPECTED_SHEET", Coord: s.Name}
		}
		footer := "DATA-QUALITY SUMMARY - NOT A STATUTORY REGISTER"
		if strings.HasPrefix(s.Name, "FORM_XVII_") {
			footer = "DRAFT SPECIMEN - NOT STATUTORILY QUALIFIED"
		}
		if s.Name == "DRAFT_STATUS" {
			footer = "DRAFT ONLY - NOT SIGNED, FILED OR APPROVED"
		}
		for _, rows := range chunks {
			out = append(out, pagePlan{Sheet: s, Rows: rows, Cols: cols, W: W, H: H, Footer: footer})
		}
	}
	return out, nil
}

func seq(a, b int) []int {
	var s []int
	for i := a; i < b; i++ {
		s = append(s, i)
	}
	return s
}

// htmlGridVersion identifies the HTML page-plan implementation in manifests.
const htmlGridVersion = "html-grid-v1"

type gridStats struct {
	Pages  []pageMapEntry
	Cells  int
	Shaped int
}

func isKannada(r rune) bool { return r >= 0x0c80 && r <= 0x0cff }
func hasKannada(s string) bool {
	for _, r := range s {
		if isKannada(r) {
			return true
		}
	}
	return false
}

func f2(v float64) string {
	s := strconv.FormatFloat(v, 'f', 3, 64)
	s = strings.TrimRight(strings.TrimRight(s, "0"), ".")
	if s == "-0" {
		s = "0"
	}
	return s
}

func cssColor(c xColor, def string) string {
	if c.RGB == "" {
		return "#" + def
	}
	return "#" + strings.ToLower(c.RGB)
}

// pythonSplitlines mirrors str.splitlines() for the characters that can reach it.
func pythonSplitlines(s string) []string {
	var out []string
	cur := []rune{}
	rs := []rune(s)
	for i := 0; i < len(rs); i++ {
		r := rs[i]
		switch r {
		case '\r':
			if i+1 < len(rs) && rs[i+1] == '\n' {
				i++
			}
			fallthrough
		case '\n', '\v', '\f', 0x1c, 0x1d, 0x1e, 0x85, 0x2028, 0x2029:
			out = append(out, string(cur))
			cur = []rune{}
		default:
			cur = append(cur, r)
		}
	}
	if len(cur) > 0 {
		out = append(out, string(cur))
	}
	return out
}

func expandTabs(s string) string {
	if !strings.Contains(s, "\t") {
		return s
	}
	var b strings.Builder
	col := 0
	for _, r := range s {
		if r == '\t' {
			n := 8 - col%8
			b.WriteString(strings.Repeat(" ", n))
			col += n
			continue
		}
		b.WriteRune(r)
		col++
	}
	return b.String()
}

// wrapLines mirrors PyMuPDF Shape.insert_textbox's greedy space/character
// line breaking (pixlen = unkerned advance widths of the pinned font).
func wrapLines(text string, maxw float64, pixlen func(string) float64) []string {
	var lines []string
	blen := pixlen(" ")
	for _, line := range pythonSplitlines(text) {
		lbuff := ""
		rest := maxw
		for _, word := range strings.Split(expandTabs(line), " ") {
			pl := pixlen(word)
			if rest >= pl {
				lbuff += word + " "
				rest -= pl + blen
				continue
			}
			if len(lbuff) > 0 {
				lines = append(lines, strings.TrimRight(lbuff, " \t\v\f"))
			}
			lbuff = ""
			rest = maxw
			if pl <= maxw {
				lbuff = word + " "
				rest = maxw - pl - blen
				continue
			}
			for _, c := range word {
				if pixlen(lbuff) <= maxw-pixlen(string(c)) {
					lbuff += string(c)
				} else {
					lines = append(lines, lbuff)
					lbuff = string(c)
				}
			}
			lbuff += " "
			rest = maxw - pixlen(lbuff)
		}
		if lbuff != "" {
			lines = append(lines, strings.TrimRight(lbuff, " \t\v\f"))
		}
	}
	return lines
}

const textOverflowEpsilon = 1e-3

// buildHTML lays out every planned page with direct_pdf.py's geometry and
// returns a self-contained HTML document (fonts embedded from verified bytes).
func buildHTML(w *xWorkbook, fonts *pinnedFonts) ([]byte, *gridStats, error) {
	plans, err := planPages(w)
	if err != nil {
		return nil, nil, err
	}
	st := &gridStats{}
	var body bytes.Buffer
	for pi, p := range plans {
		if err := renderPage(&body, w, fonts, p, pi+1, st); err != nil {
			return nil, nil, err
		}
		st.Pages = append(st.Pages, pageMapEntry{Sheet: p.Sheet.Name, SourceRows: p.Rows, PDFPage: pi + 1})
	}
	var doc bytes.Buffer
	doc.WriteString("<!DOCTYPE html>\n<html lang=\"en\"><head><meta charset=\"utf-8\">\n")
	doc.WriteString(`<meta http-equiv="Content-Security-Policy" content="default-src 'none'; style-src 'unsafe-inline'; font-src data:">` + "\n")
	doc.WriteString("<title>Unqualified draft register export</title>\n")
	doc.WriteString(`<meta name="author" content="Interim Registers direct renderer (Chromium engine)">` + "\n")
	doc.WriteString(`<meta name="description" content="DRAFT ONLY; not statutory qualification, filing, signature, approval or acceptance.">` + "\n<style>\n")
	for _, f := range []struct{ family, weight, name string }{{"RecLatin", "400", fontNames[0]}, {"RecLatin", "700", fontNames[1]}, {"RecKannada", "400", fontNames[2]}, {"RecKannada", "700", fontNames[3]}} {
		fmt.Fprintf(&doc, "@font-face{font-family:\"%s\";font-weight:%s;font-style:normal;font-display:block;src:url(data:font/ttf;base64,%s) format(\"truetype\")}\n", f.family, f.weight, base64.StdEncoding.EncodeToString(fonts.raw[f.name]))
	}
	doc.WriteString(`@page a4l{size:841.89pt 595.28pt;margin:0}
@page a3l{size:1190.55pt 841.89pt;margin:0}
html,body{margin:0;padding:0;background:#ffffff}
*{box-sizing:border-box}
body{font-family:"RecLatin","RecKannada";font-synthesis:none;color:#000000;-webkit-print-color-adjust:exact;print-color-adjust:exact}
.pg{position:relative;overflow:hidden;break-after:page;page-break-after:always}
.pg:last-child{break-after:auto;page-break-after:auto}
.a4l{page:a4l;width:841.89pt;height:595.28pt}
.a3l{page:a3l;width:1190.55pt;height:841.89pt}
.g{position:absolute;left:0;top:0}
.g text{font-family:"RecLatin";font-kerning:none;font-variant-ligatures:none}
.t{position:absolute;margin:0;padding:0;overflow:visible}
.l{white-space:pre;font-kerning:none;font-variant-ligatures:none}
.k{white-space:pre-wrap;overflow-wrap:anywhere;line-height:1.15}
</style></head><body>
`)
	doc.Write(body.Bytes())
	doc.WriteString("</body></html>\n")
	return doc.Bytes(), st, nil
}

func renderPage(out *bytes.Buffer, w *xWorkbook, fonts *pinnedFonts, p pagePlan, pdfPage int, st *gridStats) error {
	s := p.Sheet
	W, H := p.W, p.H
	widths := make([]float64, p.Cols)
	sumW := 0.0
	for c := 1; c <= p.Cols; c++ {
		v, ok := s.ColWidths[c]
		if !ok {
			v = 13
		}
		widths[c-1] = v * 5.25
		sumW += widths[c-1]
	}
	heights := make([]float64, len(p.Rows))
	sumH := 0.0
	for i, r := range p.Rows {
		h := s.RowHeights[r]
		if h == 0 {
			h = 15
		}
		heights[i] = h
		sumH += h
	}
	if sumW <= 0 || sumH <= 0 {
		return &layoutError{Code: "INVALID_GEOMETRY", Coord: s.Name}
	}
	scale := math.Min((W-2*pageMargin)/sumW, (H-2*pageMargin-24)/sumH)
	scale = math.Min(scale, 1.5)
	xx := []float64{pageMargin}
	yy := []float64{pageMargin}
	for _, v := range widths {
		xx = append(xx, xx[len(xx)-1]+v*(W-2*pageMargin)/sumW)
	}
	for _, v := range heights {
		yy = append(yy, yy[len(yy)-1]+v*scale)
	}
	yindex := map[int]int{}
	for i, r := range p.Rows {
		yindex[r] = i
	}
	merges := map[[2]int][2]int{}
	skip := map[[2]int]bool{}
	for _, m := range s.Merges {
		if _, ok := yindex[m.MinRow]; !ok {
			continue
		}
		merges[[2]int{m.MinRow, m.MinCol}] = [2]int{m.MaxRow, m.MaxCol}
		for r := m.MinRow; r <= m.MaxRow; r++ {
			for c := m.MinCol; c <= m.MaxCol; c++ {
				if r != m.MinRow || c != m.MinCol {
					skip[[2]int{r, c}] = true
				}
			}
		}
	}
	cls := "a3l"
	if W < 1000 {
		cls = "a4l"
	}
	var shapes, texts bytes.Buffer
	for _, r := range p.Rows {
		for col := 1; col <= p.Cols; col++ {
			if skip[[2]int{r, col}] {
				continue
			}
			coord := s.Name + "!" + colLetter(col) + strconv.Itoa(r)
			cell := s.Cells[[2]int{r, col}]
			font, fill, border, horiz := w.Fonts[0], w.Fills[0], w.Borders[0], ""
			numFmt := 0
			if cell != nil {
				if cell.Style < 0 || cell.Style >= len(w.Xfs) {
					return &layoutError{Code: "XLSX_STYLE_INDEX", Coord: coord}
				}
				xf := w.Xfs[cell.Style]
				font, fill, border, horiz, numFmt = w.Fonts[xf.Font], w.Fills[xf.Fill], w.Borders[xf.Border], xf.Horizontal, xf.NumFmt
			}
			end, ok := merges[[2]int{r, col}]
			if !ok {
				end = [2]int{r, col}
			}
			ei, ok := yindex[end[0]]
			if !ok || end[1] > p.Cols {
				return &layoutError{Code: "MERGE_OUTSIDE_PAGE", Coord: coord}
			}
			i := yindex[r]
			x0, y0, x1, y1 := xx[col-1], yy[i], xx[end[1]], yy[ei+1]
			if fill.Solid {
				fmt.Fprintf(&shapes, `<rect x="%s" y="%s" width="%s" height="%s" fill="%s"/>`, f2(x0), f2(y0), f2(x1-x0), f2(y1-y0), cssColor(fill.FG, "ffffff"))
			}
			for _, e := range []struct {
				side           xSide
				ax, ay, bx, by float64
			}{{border.Top, x0, y0, x1, y0}, {border.Bottom, x0, y1, x1, y1}, {border.Left, x0, y0, x0, y1}, {border.Right, x1, y0, x1, y1}} {
				if e.side.Style != "" {
					fmt.Fprintf(&shapes, `<line x1="%s" y1="%s" x2="%s" y2="%s" stroke="%s" stroke-width="%s"/>`, f2(e.ax), f2(e.ay), f2(e.bx), f2(e.by), cssColor(e.side.Color, "000000"), f2(.35*scale))
				}
			}
			if cell == nil || (cell.Value == nil && !cell.Formula) {
				continue
			}
			if cell.Formula {
				return &layoutError{Code: "FORMULA_NOT_ALLOWED", Coord: coord}
			}
			if (cell.Kind == "" || cell.Kind == "n") && w.isDateFormat(numFmt) {
				return &layoutError{Code: "XLSX_DATE_CELL_UNSUPPORTED", Coord: coord}
			}
			text := *cell.Value
			st.Cells++
			for _, ch := range text {
				if ch < 32 && ch != '\n' && ch != '\r' && ch != '\t' {
					return &layoutError{Code: "INVALID_TEXT", Coord: coord}
				}
			}
			kannada := hasKannada(text)
			bold := font.Bold
			latin := fonts.regular
			if bold {
				latin = fonts.bold
			}
			glyphFont := latin
			if kannada {
				glyphFont = fonts.kannadaReg
			}
			for _, ch := range text {
				if ch == '\n' || ch == '\r' || ch == '\t' || ch == 0x200c || ch == 0x200d {
					continue
				}
				if !(glyphFont.hasGlyph(ch) || (ch < 128 && fonts.regular.hasGlyph(ch))) {
					return &layoutError{Code: "UNSUPPORTED_GLYPH", Coord: coord}
				}
			}
			size := font.Size
			if size == 0 {
				size = 11
			}
			fs := size * scale
			align := "left"
			switch horiz {
			case "center":
				align = "center"
			case "right":
				align = "right"
			}
			pad := 1.5 * scale
			bx0, by0, bw, bh := x0+pad, y0+pad, (x1-x0)-2*pad, (y1-y0)-2*pad
			numericCell := (strings.HasPrefix(s.Name, "FORM_XVII_") && r >= 14 && r <= 29 && col >= 5 && col <= 20) || (s.Name == "DATA_QUALITY_SUMMARY" && r >= 2 && col >= 5 && col <= 7)
			if numericCell && (strings.ContainsAny(text, "\n\r\t") || latin.textLength(text, fs) > bw-0.25) {
				return &layoutError{Code: "LAYOUT_AMOUNT_WIDTH", Coord: coord}
			}
			color := cssColor(font.Color, "000000")
			weight := "400"
			if bold {
				weight = "700"
			}
			box := fmt.Sprintf(`left:%spt;top:%spt;width:%spt;height:%spt;font-size:%spt;text-align:%s;color:%s;font-weight:%s`, f2(bx0), f2(by0), f2(bw), f2(bh), f2(fs), align, color, weight)
			if kannada {
				st.Shaped++
				kf := fonts.kannadaReg
				if bold {
					kf = fonts.kannadaBold
				}
				// Estimate only: unshaped advances; HarfBuzz shaping happens in Chromium.
				pix := func(t string) float64 {
					v := 0.0
					for _, ch := range t {
						if isKannada(ch) || ch == 0x200c || ch == 0x200d {
							v += kf.advance(ch)
						} else {
							v += latin.advance(ch)
						}
					}
					return v * fs
				}
				lines := wrapLines(text, bw, pix)
				if float64(len(lines))*fs*1.15-bh > textOverflowEpsilon {
					return &layoutError{Code: "CELL_TEXT_OVERFLOW", Coord: coord, Detail: f2(bh - float64(len(lines))*fs*1.15)}
				}
				fmt.Fprintf(&texts, `<div class="t k" data-cell="%s" style="%s">%s</div>`+"\n", html.EscapeString(coord), box, html.EscapeString(strings.ReplaceAll(strings.ReplaceAll(text, "\r\n", "\n"), "\r", "\n")))
				continue
			}
			lines := wrapLines(text, bw, func(t string) float64 { return latin.textLength(t, fs) })
			// A cell that is a little too narrow for its text shrinks the font
			// one step instead of blocking the whole register. The text still
			// prints; it is not cut.
			if float64(len(lines))*fs*1.1-bh > textOverflowEpsilon && fs > 7 {
				fs = fs * 0.85
				lines = wrapLines(text, bw, func(t string) float64 { return latin.textLength(t, fs) })
			}
			if float64(len(lines))*fs*1.1-bh > textOverflowEpsilon {
				return &layoutError{Code: "CELL_TEXT_OVERFLOW", Coord: coord, Detail: f2(bh - float64(len(lines))*fs*1.1)}
			}
			fmt.Fprintf(&texts, `<div class="t" data-cell="%s" style="%s;line-height:%spt">`, html.EscapeString(coord), box, f2(fs*1.1))
			for _, l := range lines {
				if l == "" {
					texts.WriteString(`<div class="l"><br></div>`)
				} else {
					fmt.Fprintf(&texts, `<div class="l">%s</div>`, html.EscapeString(l))
				}
			}
			texts.WriteString("</div>\n")
		}
	}
	fmt.Fprintf(&shapes, `<text x="%s" y="%s" font-size="8">%s</text>`, f2(pageMargin), f2(H-15), html.EscapeString(p.Footer))
	fmt.Fprintf(&shapes, `<text x="%s" y="%s" font-size="8">PDF page %d</text>`, f2(W-145), f2(H-15), pdfPage)
	if strings.HasPrefix(s.Name, "FORM_XVII_") {
		fmt.Fprintf(&shapes, `<text x="%s" y="%s" font-size="8">%s</text>`, f2(W-145), f2(H-27), html.EscapeString(s.OddFooterRight))
	}
	fmt.Fprintf(out, "<div class=\"pg %s\" data-sheet=\"%s\" data-pdf-page=\"%d\">\n", cls, html.EscapeString(s.Name), pdfPage)
	fmt.Fprintf(out, "<svg class=\"g\" width=\"%spt\" height=\"%spt\" viewBox=\"0 0 %s %s\">%s</svg>\n", f2(W), f2(H), f2(W), f2(H), shapes.String())
	out.Write(texts.Bytes())
	out.WriteString("</div>\n")
	return nil
}
