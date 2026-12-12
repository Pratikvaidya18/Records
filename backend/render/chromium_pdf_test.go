package render

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// ---------- synthetic workbook builder (no Python, no Chromium) ----------

type tCell struct {
	Ref, Text string
	Style     int
	Num       string
	Formula   bool
}
type tSheet struct {
	Name    string
	Cols    map[int]float64
	Heights map[int]float64
	Cells   []tCell
	Merges  []string
	Footer  string
}

// Styles: 0 default Calibri 11; 1 bold 9pt centred white-on-blue thin border;
// 2 regular 9pt right aligned thin border with red text.
const testStyles = `<styleSheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main"><fonts count="3"><font><name val="Calibri"/><color theme="1"/><sz val="11"/></font><font><b val="1"/><color rgb="00FFFFFF"/><sz val="9"/></font><font><color rgb="00C00000"/><sz val="9"/></font></fonts><fills count="3"><fill><patternFill/></fill><fill><patternFill patternType="gray125"/></fill><fill><patternFill patternType="solid"><fgColor rgb="0024486B"/></patternFill></fill></fills><borders count="2"><border><left/><right/><top/><bottom/></border><border><left style="thin"/><right style="thin"/><top style="thin"><color rgb="00DCE2EA"/></top><bottom style="thin"/></border></borders><cellXfs count="3"><xf numFmtId="0" fontId="0" fillId="0" borderId="0"/><xf numFmtId="0" fontId="1" fillId="2" borderId="1"><alignment horizontal="center" vertical="center" wrapText="1"/></xf><xf numFmtId="0" fontId="2" fillId="0" borderId="1"><alignment horizontal="right"/></xf></cellXfs></styleSheet>`

func buildXLSX(t *testing.T, sheets []tSheet) []byte {
	t.Helper()
	var buf bytes.Buffer
	z := zip.NewWriter(&buf)
	put := func(n, s string) {
		w, err := z.Create(n)
		if err != nil {
			t.Fatal(err)
		}
		w.Write([]byte(s))
	}
	var wbSheets, rels strings.Builder
	for i, s := range sheets {
		fmt.Fprintf(&wbSheets, `<sheet xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships" name="%s" sheetId="%d" r:id="rId%d"/>`, s.Name, i+1, i+1)
		fmt.Fprintf(&rels, `<Relationship Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/worksheet" Target="/xl/worksheets/sheet%d.xml" Id="rId%d"/>`, i+1, i+1)
		var x strings.Builder
		x.WriteString(`<worksheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main"><cols>`)
		for c, w := range s.Cols {
			fmt.Fprintf(&x, `<col min="%d" max="%d" width="%g" customWidth="1"/>`, c, c, w)
		}
		x.WriteString(`</cols><sheetData>`)
		rows := map[int][]tCell{}
		maxRow := 0
		for _, c := range s.Cells {
			r, _, err := parseRef(c.Ref)
			if err != nil {
				t.Fatal(err)
			}
			rows[r] = append(rows[r], c)
			maxRow = max(maxRow, r)
		}
		for r := range s.Heights {
			maxRow = max(maxRow, r)
		}
		for r := 1; r <= maxRow; r++ {
			ht := ""
			if h, ok := s.Heights[r]; ok {
				ht = fmt.Sprintf(` ht="%g" customHeight="1"`, h)
			}
			fmt.Fprintf(&x, `<row r="%d"%s>`, r, ht)
			for _, c := range rows[r] {
				switch {
				case c.Formula:
					fmt.Fprintf(&x, `<c r="%s" s="%d"><f>1+1</f><v>2</v></c>`, c.Ref, c.Style)
				case c.Num != "":
					fmt.Fprintf(&x, `<c r="%s" s="%d" t="n"><v>%s</v></c>`, c.Ref, c.Style, c.Num)
				default:
					var esc bytes.Buffer
					_ = xmlEscape(&esc, c.Text)
					fmt.Fprintf(&x, `<c r="%s" s="%d" t="inlineStr"><is><t xml:space="preserve">%s</t></is></c>`, c.Ref, c.Style, esc.String())
				}
			}
			x.WriteString(`</row>`)
		}
		x.WriteString(`</sheetData>`)
		if len(s.Merges) > 0 {
			x.WriteString(`<mergeCells>`)
			for _, m := range s.Merges {
				fmt.Fprintf(&x, `<mergeCell ref="%s"/>`, m)
			}
			x.WriteString(`</mergeCells>`)
		}
		if s.Footer != "" {
			fmt.Fprintf(&x, `<headerFooter><oddFooter>%s</oddFooter></headerFooter>`, strings.ReplaceAll(s.Footer, "&", "&amp;"))
		}
		x.WriteString(`</worksheet>`)
		put(fmt.Sprintf("xl/worksheets/sheet%d.xml", i+1), x.String())
	}
	fmt.Fprintf(&rels, `<Relationship Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/styles" Target="styles.xml" Id="rIdS"/>`)
	put("xl/workbook.xml", `<workbook xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main"><sheets>`+wbSheets.String()+`</sheets></workbook>`)
	put("xl/_rels/workbook.xml.rels", `<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">`+rels.String()+`</Relationships>`)
	put("xl/styles.xml", testStyles)
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func xmlEscape(b *bytes.Buffer, s string) error {
	r := strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", `"`, "&quot;")
	_, err := b.WriteString(r.Replace(s))
	return err
}

func embeddedFonts(t *testing.T) *pinnedFonts {
	t.Helper()
	raw := map[string][]byte{}
	for _, n := range fontNames {
		b, err := assets.ReadFile("fonts/" + n)
		if err != nil {
			t.Fatal(err)
		}
		raw[n] = b
	}
	f, err := pinnedFontsFromBytes(raw)
	if err != nil {
		t.Fatal(err)
	}
	return f
}

func statusSheet() tSheet {
	s := tSheet{Name: "DRAFT_STATUS", Cols: map[int]float64{1: 95}, Heights: map[int]float64{}}
	for i := 1; i <= 10; i++ {
		s.Heights[i] = 36
		s.Cells = append(s.Cells, tCell{Ref: fmt.Sprintf("A%d", i), Text: fmt.Sprintf("Status line %d", i)})
	}
	return s
}

func summarySheet(n int, name string) tSheet {
	s := tSheet{Name: "DATA_QUALITY_SUMMARY", Cols: map[int]float64{1: 16, 2: 26, 3: 26, 4: 14, 5: 18, 6: 18, 7: 16}, Heights: map[int]float64{}}
	for i, h := range []string{"Employee ID", "Employee name", "Establishment", "Period", "Gross wages", "Attendance days", "Leave days"} {
		s.Cells = append(s.Cells, tCell{Ref: colLetter(i+1) + "1", Text: h, Style: 1})
	}
	for r := 2; r <= n+1; r++ {
		s.Heights[r] = 36
		vals := []string{fmt.Sprintf("E-%03d", r-1), name, "Site", "2026-09", "30000.00", "26", "0"}
		for i, v := range vals {
			s.Cells = append(s.Cells, tCell{Ref: fmt.Sprintf("%s%d", colLetter(i+1), r), Text: v})
		}
	}
	return s
}

func build(t *testing.T, sheets ...tSheet) ([]byte, *gridStats, error) {
	t.Helper()
	wb, err := parseWorkbook(buildXLSX(t, sheets))
	if err != nil {
		t.Fatal(err)
	}
	return buildHTML(wb, embeddedFonts(t))
}

// ---------- unit tests ----------

func TestPinnedFontHashesMatchDirectPDF(t *testing.T) {
	src, err := assets.ReadFile("direct_pdf.py")
	if err != nil {
		t.Fatal(err)
	}
	m := regexp.MustCompile(`PINNED=(\{[^}]*\})`).FindSubmatch(src)
	if m == nil {
		t.Fatal("PINNED not found in direct_pdf.py")
	}
	var py map[string]string
	if err := json.Unmarshal(bytes.ReplaceAll(m[1], []byte("'"), []byte(`"`)), &py); err != nil {
		t.Fatal(err)
	}
	if fmt.Sprint(py) != fmt.Sprint(pinnedFontSHA256) {
		t.Fatalf("Go pins %v differ from direct_pdf.py %v", pinnedFontSHA256, py)
	}
	embeddedFonts(t) // embedded assets verify against the pins
	raw := map[string][]byte{}
	for _, n := range fontNames {
		raw[n], _ = assets.ReadFile("fonts/" + n)
	}
	raw[fontNames[2]] = append([]byte{}, raw[fontNames[0]]...)
	var le *layoutError
	if _, err := pinnedFontsFromBytes(raw); !errors.As(err, &le) || le.Code != "PINNED_FONT_MISMATCH" {
		t.Fatalf("substituted font accepted: %v", err)
	}
}

func TestTTFMetrics(t *testing.T) {
	f := embeddedFonts(t)
	if !f.regular.hasGlyph('A') || f.regular.hasGlyph('ಕ') || !f.kannadaReg.hasGlyph('ಕ') {
		t.Fatal("cmap lookup wrong")
	}
	// Liberation Sans is metric-compatible with Arial: digits are 0.556 em.
	if w := f.regular.textLength("0", 1000); w < 555 || w > 557 {
		t.Fatalf("digit advance %v", w)
	}
	if f.bold.textLength("Synthetic", 10) <= f.regular.textLength("Synthetic", 10) {
		t.Fatal("bold should be wider")
	}
}

func TestHTMLEscapingAndSafety(t *testing.T) {
	s := summarySheet(1, `<script>"x"&'q'`)
	doc, _, err := build(t, s)
	if err != nil {
		t.Fatal(err)
	}
	h := string(doc)
	if strings.Contains(h, "<script") || strings.Contains(h, `"x"&`) {
		t.Fatal("cell value not escaped")
	}
	if !strings.Contains(h, ">&lt;script&gt;&#34;x&#34;&amp;&#39;q&#39;</div>") {
		t.Fatal("escaped value missing")
	}
	if !strings.Contains(h, `<meta http-equiv="Content-Security-Policy" content="default-src 'none'; style-src 'unsafe-inline'; font-src data:">`) {
		t.Fatal("CSP missing")
	}
	for _, bad := range []string{"http://", "https://", "<link", "<img", "<iframe", "@import", "javascript:"} {
		if strings.Contains(h, bad) {
			t.Fatalf("unexpected %q in HTML", bad)
		}
	}
	if !strings.Contains(h, `font-family:"RecLatin","RecKannada"`) || strings.Count(h, "@font-face") != 4 {
		t.Fatal("pinned font stack missing")
	}
}

func TestMergedCellsGeometry(t *testing.T) {
	s := tSheet{Name: "FORM_XVII_001", Cols: map[int]float64{}, Heights: map[int]float64{}}
	for c := 1; c <= 25; c++ {
		s.Cols[c] = 8
	}
	for r := 1; r <= 32; r++ {
		s.Heights[r] = 24
	}
	s.Cells = []tCell{{Ref: "A1", Text: "FORM XVII", Style: 1}, {Ref: "B1", Text: "hidden-by-merge"}, {Ref: "A11", Text: "Sl", Style: 1}, {Ref: "A14", Num: "1"}, {Ref: "H14", Text: "26000.00", Style: 2}}
	s.Merges = []string{"A1:Y1", "A11:A12"}
	s.Footer = "&C&8 DRAFT SPECIMEN&RForm page 1 of 1"
	doc, st, err := build(t, s)
	if err != nil {
		t.Fatal(err)
	}
	h := string(doc)
	if strings.Contains(h, "hidden-by-merge") || strings.Contains(h, `data-cell="FORM_XVII_001!B1"`) {
		t.Fatal("merged-away cell rendered")
	}
	// A1:Y1 spans the full printable width: 1190.55 - 2*22 - 2*pad.
	scale := min((1190.55-44)/(25*8*5.25), (841.89-44-24)/(32*24.0), 1.5)
	wantW := f2((1190.55 - 44) - 3*scale)
	if !regexp.MustCompile(`data-cell="FORM_XVII_001!A1" style="left:[0-9.]+pt;top:[0-9.]+pt;width:` + regexp.QuoteMeta(wantW) + `pt;`).MatchString(h) {
		t.Fatalf("merged width %s not found", wantW)
	}
	wantH := f2(2*24*scale - 3*scale)
	if !regexp.MustCompile(`data-cell="FORM_XVII_001!A11" style="[^"]*height:` + regexp.QuoteMeta(wantH) + `pt;`).MatchString(h) {
		t.Fatalf("vertical merge height %s not found", wantH)
	}
	if !strings.Contains(h, ">Form page 1 of 1</text>") || !strings.Contains(h, ">1</div>") {
		t.Fatal("footer or numeric serial missing")
	}
	if st.Cells != 4 || len(st.Pages) != 1 {
		t.Fatalf("stats %+v", st)
	}
	s.Merges = []string{"A1:Z1"}
	if _, _, err := build(t, s); err == nil || !strings.Contains(err.Error(), "MERGE_OUTSIDE_PAGE") {
		t.Fatalf("merge beyond page accepted: %v", err)
	}
}

func TestPageChunkingCounts(t *testing.T) {
	for _, tc := range []struct{ rows, pages int }{{1, 1}, {16, 1}, {17, 2}, {33, 3}, {100, 7}} {
		_, st, err := build(t, statusSheet(), summarySheet(tc.rows, "Worker"))
		if err != nil {
			t.Fatal(err)
		}
		if len(st.Pages) != tc.pages+1 || st.Pages[0].Sheet != "DRAFT_STATUS" || len(st.Pages[0].SourceRows) != 10 {
			t.Fatalf("%d rows: %+v", tc.rows, st.Pages)
		}
		seen := 0
		for i, p := range st.Pages[1:] {
			if p.SourceRows[0] != 1 || len(p.SourceRows) > 17 || p.PDFPage != i+2 {
				t.Fatalf("header not repeated or chunk too large: %+v", p)
			}
			seen += len(p.SourceRows) - 1
		}
		if seen != tc.rows {
			t.Fatalf("rows lost: %d vs %d", seen, tc.rows)
		}
	}
	form := tSheet{Name: "FORM_XVII_001", Cols: map[int]float64{1: 5}, Heights: map[int]float64{}}
	form2 := form
	form2.Name = "FORM_XVII_002"
	_, st, err := build(t, statusSheet(), form, form2)
	if err != nil {
		t.Fatal(err)
	}
	if len(st.Pages) != 3 || len(st.Pages[1].SourceRows) != 32 || len(st.Pages[2].SourceRows) != 32 {
		t.Fatalf("form pages %+v", st.Pages)
	}
	if _, _, err := build(t, tSheet{Name: "Sheet1"}); err == nil || !strings.Contains(err.Error(), "UNEXPECTED_SHEET") {
		t.Fatal("unexpected sheet accepted")
	}
}

func TestKannadaPresentAsText(t *testing.T) {
	name := "ಕೃಷ್ಣ ಶ್ರೀನಿವಾಸ್"
	doc, st, err := build(t, summarySheet(2, name))
	if err != nil {
		t.Fatal(err)
	}
	if st.Shaped != 2 || strings.Count(string(doc), `<div class="t k"`) != 2 || !strings.Contains(string(doc), ">"+name+"</div>") {
		t.Fatalf("Kannada not emitted as text: shaped=%d", st.Shaped)
	}
	again, _, _ := build(t, summarySheet(2, name))
	if !bytes.Equal(doc, again) {
		t.Fatal("HTML generation is not deterministic")
	}
}

func TestLayoutChecksMirrorDirectPDF(t *testing.T) {
	s := summarySheet(1, "Worker")
	s.Cells[len(s.Cells)-3].Text = "123456789012345678901234567890.00" // E2 gross wages
	_, _, err := build(t, s)
	var b *BlockedError
	if !errors.As(mapLayout(err), &b) || b.Blockers[0].Code != "LAYOUT_AMOUNT_WIDTH" || b.Blockers[0].Field != "DATA_QUALITY_SUMMARY!E2" {
		t.Fatalf("numeric width not blocked: %v", err)
	}
	s = summarySheet(1, strings.Repeat("Overflowing name ", 12))
	_, _, err = build(t, s)
	if !errors.As(mapLayout(err), &b) || b.Blockers[0].Code != "CELL_TEXT_OVERFLOW" || b.Blockers[0].Field != "DATA_QUALITY_SUMMARY!B2" {
		t.Fatalf("overflow not blocked: %v", err)
	}
	s = summarySheet(1, "漢字")
	if _, _, err = build(t, s); err == nil || !strings.Contains(err.Error(), "UNSUPPORTED_GLYPH DATA_QUALITY_SUMMARY!B2") {
		t.Fatalf("unsupported glyph accepted: %v", err)
	}
	if errors.As(mapLayout(err), &b) {
		t.Fatal("UNSUPPORTED_GLYPH must not map to a layout blocker (as in render.go layoutFailure)")
	}
	s = summarySheet(1, "Worker")
	s.Cells = append(s.Cells, tCell{Ref: "A3", Formula: true})
	if _, _, err = build(t, s); err == nil || !strings.Contains(err.Error(), "FORMULA_NOT_ALLOWED") {
		t.Fatalf("formula accepted: %v", err)
	}
}

func TestWrapLinesMirrorsTextbox(t *testing.T) {
	px := func(s string) float64 { return float64(len([]rune(s))) }
	got := wrapLines("aa bb cc\n\nabcdefgh", 5, px)
	want := []string{"aa bb", "cc", "", "abcde", "fgh"}
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Fatalf("%q", got)
	}
}

func TestReaderHelpers(t *testing.T) {
	for in, want := range map[string]string{"1": "1", "26": "26", "1.5": "1.5", "2.0": "2.0", "1E16": "1e+16", "0.00001": "1e-05", "123.456": "123.456"} {
		if got, _ := pythonNumberStr(in); got != want {
			t.Fatalf("%s -> %s want %s", in, got, want)
		}
	}
	if got := footerRight("&C&8 DRAFT&RForm page 2 of 3"); got != "Form page 2 of 3" {
		t.Fatal(got)
	}
	if got := footerRight(`&L&"Arial,Bold"&12 Left`); got != "" {
		t.Fatal(got)
	}
}

func TestEngineSelection(t *testing.T) {
	code := func(err error) string {
		var b *BlockedError
		if errors.As(err, &b) {
			return b.Blockers[0].Code + ":" + b.Blockers[0].Field
		}
		return fmt.Sprint(err)
	}
	t.Setenv("RECORDS_PDF_ENGINE", "")
	if e, err := selectPDFEngine(); err != nil || e.Name != EnginePyMuPDF || e.SelectedBy != "default" {
		t.Fatal("default must stay pymupdf")
	}
	t.Setenv("RECORDS_PDF_ENGINE", "pymupdf")
	if e, err := selectPDFEngine(); err != nil || e.Name != EnginePyMuPDF {
		t.Fatal("explicit pymupdf")
	}
	t.Setenv("RECORDS_PDF_ENGINE", "libreoffice")
	if _, err := selectPDFEngine(); code(err) != "PDF_ENGINE_UNAVAILABLE:RECORDS_PDF_ENGINE" {
		t.Fatal(err)
	}
	t.Setenv("RECORDS_PDF_ENGINE", "chromium")
	dir := t.TempDir()
	exe := filepath.Join(dir, "fake-chrome")
	os.WriteFile(exe, []byte("#!/bin/sh\nexit 1\n"), 0700)
	plain := filepath.Join(dir, "plain")
	os.WriteFile(plain, []byte("x"), 0600)
	for _, p := range []string{"", "relative/chrome", filepath.Join(dir, "missing"), plain, dir} {
		t.Setenv("RECORDS_CHROMIUM_PATH", p)
		if _, err := selectPDFEngine(); code(err) != "PDF_ENGINE_UNAVAILABLE:RECORDS_CHROMIUM_PATH" {
			t.Fatalf("%q: %v", p, err)
		}
	}
	t.Setenv("RECORDS_CHROMIUM_PATH", exe)
	t.Setenv("RECORDS_CHROMIUM_SHA256", strings.Repeat("0", 64))
	if _, err := selectPDFEngine(); code(err) != "PDF_ENGINE_UNAVAILABLE:RECORDS_CHROMIUM_SHA256" {
		t.Fatal(err)
	}
	t.Setenv("RECORDS_CHROMIUM_SHA256", "NOT-HEX")
	if _, err := selectPDFEngine(); code(err) != "PDF_ENGINE_UNAVAILABLE:RECORDS_CHROMIUM_SHA256" {
		t.Fatal(err)
	}
	t.Setenv("RECORDS_CHROMIUM_SHA256", Hash([]byte("#!/bin/sh\nexit 1\n")))
	e, err := selectPDFEngine()
	if err != nil || !e.Pinned || e.Resolved != exe {
		t.Fatalf("pinned engine rejected: %v", err)
	}
	// Generate fails closed before any work when the engine is misconfigured.
	t.Setenv("RECORDS_CHROMIUM_PATH", "chrome")
	if _, err := Generate(context.Background(), summary()); code(err) != "PDF_ENGINE_UNAVAILABLE:RECORDS_CHROMIUM_PATH" {
		t.Fatal(err)
	}
}

func TestVerifyPDFPageCount(t *testing.T) {
	st := &gridStats{Pages: []pageMapEntry{{Sheet: "DRAFT_STATUS"}, {Sheet: "DATA_QUALITY_SUMMARY"}}}
	mk := func(pages ...string) []byte {
		s := "%PDF-1.4\n1 0 obj <</Type /Pages /Count " + fmt.Sprint(len(pages)) + " /Kids []>> endobj\n"
		for _, p := range pages {
			s += "<</Type /Page /MediaBox [0 0 " + p + "] /Resources <</Font <</F1 <</BaseFont /AAAAAA+LiberationSans>>>>>>>>\n"
		}
		return []byte(s + strings.Repeat(" ", 100) + "\n%%EOF\n")
	}
	if _, _, err := verifyPDF(mk("841.89 595.28", "1190.55 841.89"), st); err != nil {
		t.Fatal(err)
	}
	if _, _, err := verifyPDF(mk("841.89 595.28"), st); err == nil || !strings.Contains(err.Error(), "PDF_PAGE_COUNT_MISMATCH") {
		t.Fatal(err)
	}
	if _, _, err := verifyPDF(mk("841.89 595.28", "841.89 595.28"), st); err == nil || !strings.Contains(err.Error(), "PDF_PAGE_SIZE_MISMATCH") {
		t.Fatal(err)
	}
	if _, _, err := verifyPDF(bytes.ReplaceAll(mk("841.89 595.28", "1190.55 841.89"), []byte("LiberationSans"), []byte("DejaVuSans")), st); err == nil || !strings.Contains(err.Error(), "PDF_FONT_NOT_PINNED") {
		t.Fatal(err)
	}
	if _, _, err := verifyPDF([]byte("<html>"+strings.Repeat(" ", 200)), st); err == nil {
		t.Fatal("non-PDF accepted")
	}
	// Shaped Kannada must be set in the pinned Kannada font, not .notdef boxes.
	kst := &gridStats{Pages: st.Pages, Shaped: 1}
	if _, _, err := verifyPDF(mk("841.89 595.28", "1190.55 841.89"), kst); err == nil || !strings.Contains(err.Error(), "Kannada") {
		t.Fatalf("missing Kannada font accepted: %v", err)
	}
	withKannada := bytes.Replace(mk("841.89 595.28", "1190.55 841.89"), []byte("AAAAAA+LiberationSans>>"), []byte("AAAAAA+LiberationSans>> /F2 <</BaseFont /BBBBBB+NotoSansKannada>>"), 1)
	if _, _, err := verifyPDF(withKannada, kst); err != nil {
		t.Fatalf("pinned Kannada font rejected: %v", err)
	}
	if _, _, err := verifyPDF(bytes.Replace(mk("841.89 595.28", "1190.55 841.89"), []byte("/Resources"), []byte("/Subtype /Type3 /Resources"), 1), st); err == nil || !strings.Contains(err.Error(), "Type3") {
		t.Fatalf("Type3 font accepted: %v", err)
	}
}

func TestChromiumPinIsMandatory(t *testing.T) {
	dir := t.TempDir()
	exe := filepath.Join(dir, "fake-chrome")
	os.WriteFile(exe, []byte("#!/bin/sh\nexit 1\n"), 0700)
	t.Setenv("RECORDS_PDF_ENGINE", "chromium")
	t.Setenv("RECORDS_CHROMIUM_PATH", exe)
	t.Setenv("RECORDS_CHROMIUM_SHA256", "")
	var blocked *BlockedError
	if _, err := selectPDFEngine(); !errors.As(err, &blocked) || blocked.Blockers[0].Code != "PDF_ENGINE_UNAVAILABLE" || blocked.Blockers[0].Field != "RECORDS_CHROMIUM_SHA256" {
		t.Fatalf("unpinned chromium accepted: %v", err)
	}
	t.Setenv("RECORDS_CHROMIUM_SHA256", Hash([]byte("#!/bin/sh\nexit 1\n")))
	e, err := selectPDFEngine()
	if err != nil {
		t.Fatal(err)
	}
	if err := reverifyPinned(e); err != nil {
		t.Fatalf("unchanged executable failed re-verification: %v", err)
	}
	os.WriteFile(exe, []byte("#!/bin/sh\nexit 0\n"), 0700)
	if err := reverifyPinned(e); err == nil {
		t.Fatal("executable replaced after pin check was still run")
	}
}

func TestWorkbookBoundsRefused(t *testing.T) {
	sheet := func(extra string) []byte {
		return []byte(`<?xml version="1.0" encoding="UTF-8"?><worksheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main"><sheetData><row r="1"><c r="A1" t="inlineStr"><is><t>x</t></is></c></row></sheetData>` + extra + `</worksheet>`)
	}
	if _, err := parseSheet("ok", sheet(`<mergeCells count="1"><mergeCell ref="A1:B2"/></mergeCells>`), nil); err != nil {
		t.Fatalf("small merge rejected: %v", err)
	}
	for _, ref := range []string{"A1:ZZZ9999999", "A1:A5000", "A1:BZ1"} {
		if _, err := parseSheet("hostile", sheet(`<mergeCells count="1"><mergeCell ref="`+ref+`"/></mergeCells>`), nil); err == nil || !strings.Contains(err.Error(), "XLSX_BOUNDS") {
			t.Fatalf("merge %s not refused: %v", ref, err)
		}
	}
}

// ---------- reader fidelity against openpyxl (Python + openpyxl only; never fitz) ----------

const openpyxlDump = `
import json,sys,openpyxl
from openpyxl.utils import get_column_letter
w=openpyxl.load_workbook(sys.argv[1],data_only=False)
def rgb(c):
    return c.rgb[-6:].upper() if c is not None and c.type=='rgb' and isinstance(c.rgb,str) else ''
out=[]
for s in w:
    cols={'DRAFT_STATUS':1,'DATA_QUALITY_SUMMARY':7}.get(s.title,25)
    cells={}
    for r in range(1,s.max_row+1):
        for col in range(1,cols+1):
            c=s.cell(r,col)
            if type(c).__name__=='MergedCell':continue
            b=c.border
            cells[c.coordinate]={'v':None if c.value is None else str(c.value),'b':bool(c.font.b),'sz':float(c.font.sz or 11),'fc':rgb(c.font.color),
              'fill':(rgb(c.fill.fgColor) or 'nonrgb') if c.fill.patternType=='solid' else '','h':c.alignment.horizontal if c.alignment.horizontal in ('center','right') else '',
              'bd':[((e.style or '')+'/'+(rgb(e.color) if e.style else '')) if e else '/' for e in (b.top,b.bottom,b.left,b.right)]}
    out.append({'name':s.title,'max_row':s.max_row,'widths':[s.column_dimensions[get_column_letter(c)].width for c in range(1,cols+1)],
      'heights':{str(r):(s.row_dimensions[r].height or 15) for r in range(1,s.max_row+1)},'merges':sorted(str(m) for m in s.merged_cells.ranges),
      'footer':(s.oddFooter.right.text or ''),'cells':cells})
print(json.dumps(out))
`

func goDump(w *xWorkbook) []map[string]any {
	var out []map[string]any
	for _, s := range w.Sheets {
		cols := 25
		if s.Name == "DRAFT_STATUS" {
			cols = 1
		} else if s.Name == "DATA_QUALITY_SUMMARY" {
			cols = 7
		}
		skip := map[[2]int]bool{}
		merges := []string{}
		for _, m := range s.Merges {
			merges = append(merges, fmt.Sprintf("%s%d:%s%d", colLetter(m.MinCol), m.MinRow, colLetter(m.MaxCol), m.MaxRow))
			for r := m.MinRow; r <= m.MaxRow; r++ {
				for c := m.MinCol; c <= m.MaxCol; c++ {
					if r != m.MinRow || c != m.MinCol {
						skip[[2]int{r, c}] = true
					}
				}
			}
		}
		cells := map[string]any{}
		heights := map[string]any{}
		for r := 1; r <= s.MaxRow; r++ {
			h := s.RowHeights[r]
			if h == 0 {
				h = 15
			}
			heights[fmt.Sprint(r)] = h
			for c := 1; c <= cols; c++ {
				if skip[[2]int{r, c}] {
					continue
				}
				font, fill, border, horiz := w.Fonts[0], w.Fills[0], w.Borders[0], ""
				var v any
				if cell := s.Cells[[2]int{r, c}]; cell != nil {
					xf := w.Xfs[cell.Style]
					font, fill, border, horiz = w.Fonts[xf.Font], w.Fills[xf.Fill], w.Borders[xf.Border], xf.Horizontal
					if cell.Value != nil {
						v = *cell.Value
					}
				}
				if horiz != "center" && horiz != "right" {
					horiz = ""
				}
				sz := font.Size
				if sz == 0 {
					sz = 11
				}
				fl := ""
				if fill.Solid {
					fl = fill.FG.RGB
					if fl == "" {
						fl = "nonrgb"
					}
				}
				var bd []any
				for _, e := range []xSide{border.Top, border.Bottom, border.Left, border.Right} {
					col := ""
					if e.Style != "" {
						col = e.Color.RGB
					}
					bd = append(bd, e.Style+"/"+col)
				}
				cells[colLetter(c)+fmt.Sprint(r)] = map[string]any{"v": v, "b": font.Bold, "sz": sz, "fc": font.Color.RGB, "fill": fl, "h": horiz, "bd": bd}
			}
		}
		var widths []any
		for c := 1; c <= cols; c++ {
			wv, ok := s.ColWidths[c]
			if !ok {
				wv = 13
			}
			widths = append(widths, wv)
		}
		sortStrings(merges)
		out = append(out, map[string]any{"name": s.Name, "max_row": s.MaxRow, "widths": widths, "heights": heights, "merges": merges, "footer": s.OddFooterRight, "cells": cells})
	}
	return out
}

func sortStrings(s []string) {
	for i := range s {
		for j := i + 1; j < len(s); j++ {
			if s[j] < s[i] {
				s[i], s[j] = s[j], s[i]
			}
		}
	}
}

func normJSON(t *testing.T, v any) string {
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	var x any
	json.Unmarshal(b, &x)
	b, _ = json.Marshal(x)
	return string(b)
}

// runHelperXLSXOnly runs the real helper.py in --xlsx-only mode (openpyxl only).
func runHelperXLSXOnly(t *testing.T, r Request) (string, []byte) {
	t.Helper()
	dir := t.TempDir()
	for _, n := range []string{"helper.py", "template.xlsx"} {
		b, _ := assets.ReadFile(n)
		os.WriteFile(filepath.Join(dir, n), b, 0600)
	}
	in, _ := json.Marshal(r)
	os.WriteFile(filepath.Join(dir, "request.json"), in, 0600)
	out, err := exec.Command("python3", filepath.Join(dir, "helper.py"), dir, "--xlsx-only").CombinedOutput()
	if err != nil {
		t.Fatalf("helper: %v %s", err, out)
	}
	if _, err := os.Stat(filepath.Join(dir, "draft.pdf")); err == nil {
		t.Fatal("xlsx-only helper wrote a PDF")
	}
	x, err := os.ReadFile(filepath.Join(dir, "draft.xlsx"))
	if err != nil {
		t.Fatal(err)
	}
	return dir, x
}

func TestXLSXReaderMatchesOpenpyxlPython(t *testing.T) {
	if os.Getenv("RECORDS_RENDER_PYTHON") != "1" {
		t.Skip("set RECORDS_RENDER_PYTHON=1 (needs python3 + openpyxl; never imports fitz)")
	}
	big := form()
	for i := 2; i <= 17; i++ {
		row := map[string]string{}
		for k, v := range big.Rows[0] {
			row[k] = v
		}
		row["employee_register_reference"] = fmt.Sprintf("WR-%03d", i)
		row["employee_name"] = "ಕೃಷ್ಣ " + fmt.Sprint(i)
		big.Rows = append(big.Rows, row)
	}
	for _, r := range []Request{summary(), big} {
		dir, x := runHelperXLSXOnly(t, r)
		var stderr bytes.Buffer
		cmd := exec.Command("python3", "-I", "-c", openpyxlDump, filepath.Join(dir, "draft.xlsx"))
		cmd.Stderr = &stderr
		out, err := cmd.Output()
		if err != nil {
			t.Fatalf("%v: %s", err, stderr.String())
		}
		var py any
		json.Unmarshal(out, &py)
		wb, err := parseWorkbook(x)
		if err != nil {
			t.Fatal(err)
		}
		a, b := normJSON(t, py), normJSON(t, goDump(wb))
		if a != b {
			os.WriteFile(filepath.Join(os.TempDir(), "openpyxl-dump.json"), []byte(a), 0600)
			os.WriteFile(filepath.Join(os.TempDir(), "go-dump.json"), []byte(b), 0600)
			t.Fatalf("%s: Go reader differs from openpyxl (dumps in %s)", r.TemplateID, os.TempDir())
		}
		if _, _, err := buildHTML(wb, embeddedFonts(t)); err != nil {
			t.Fatal(err)
		}
	}
}

// ---------- Chromium integration (opt-in) ----------

func pdfText(t *testing.T, pdf []byte) (string, bool) {
	t.Helper()
	if _, err := exec.LookPath("pdftotext"); err != nil {
		return "", false
	}
	f := filepath.Join(t.TempDir(), "x.pdf")
	os.WriteFile(f, pdf, 0600)
	out, err := exec.Command("pdftotext", "-enc", "UTF-8", f, "-").Output()
	if err != nil {
		t.Fatal(err)
	}
	return string(out), true
}

func TestChromiumEngineIntegration(t *testing.T) {
	chrome := os.Getenv("RECORDS_PDF_ENGINE_TEST_CHROMIUM")
	if chrome == "" {
		t.Skip("set RECORDS_PDF_ENGINE_TEST_CHROMIUM to the Chromium executable path")
	}
	t.Setenv("RECORDS_PDF_ENGINE", "chromium")
	t.Setenv("RECORDS_CHROMIUM_PATH", chrome)
	raw, err := os.ReadFile(chrome)
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("RECORDS_CHROMIUM_SHA256", Hash(raw))
	sum := summary()
	sum.Rows[0]["employee_name"] = "ಕೃಷ್ಣ ಶ್ರೀನಿವಾಸ್"
	for i := 2; i <= 20; i++ {
		row := map[string]string{"employee_id": fmt.Sprintf("E-%03d", i), "employee_name": fmt.Sprintf("Synthetic Worker %02d <&>", i), "establishment": "Synthetic Site", "period": "2026-09", "gross_wages": "30000.00", "attendance_days": "26", "leave_days": "0"}
		sum.Rows = append(sum.Rows, row)
	}
	frm := form()
	frm.Rows[0]["designation"] = "ಕಾರ್ಮಿಕ"
	frm.Scope["establishment_name_address"] = "ಪರೀಕ್ಷಾ ಸಂಸ್ಥೆ, ಬೆಂಗಳೂರು"
	for i := 2; i <= 17; i++ {
		row := map[string]string{}
		for k, v := range frm.Rows[0] {
			row[k] = v
		}
		row["designation"] = "Clerk"
		row["employee_register_reference"] = fmt.Sprintf("WR-%03d", i)
		frm.Rows = append(frm.Rows, row)
	}
	cases := []struct {
		r     Request
		pages int
		want  []string
	}{
		{sum, 1 + 2, []string{"DATA-QUALITY SUMMARY - NOT A STATUTORY REGISTER", "E-001", "E-020", "Synthetic Worker 19 <&>", "30000.00", "ಕೃಷ್ಣ", "PDF page 3"}},
		{frm, 1 + 2, []string{"FORM XVII", "REGISTER OF WAGES", "DRAFT SPECIMEN", "WR-001", "WR-017", "30000.00", "27975.00", "ಕಾರ್ಮಿಕ", "ಬೆಂಗಳೂರು", "Form page 2 of 2"}},
	}
	for _, tc := range cases {
		out, err := Generate(context.Background(), tc.r)
		if err != nil {
			t.Fatalf("%s: %v", tc.r.TemplateID, err)
		}
		if !bytes.HasPrefix(out.PDF, []byte("%PDF-")) || out.PDFSHA256 != Hash(out.PDF) || out.XLSXSHA256 != Hash(out.XLSX) {
			t.Fatal("invalid PDF bytes or hashes")
		}
		if n := len(pageObjRe.FindAll(out.PDF, -1)); n != tc.pages {
			t.Fatalf("%s: %d pages, want %d", tc.r.TemplateID, n, tc.pages)
		}
		eng := out.Manifest["pdf_engine"].(map[string]any)
		if eng["name"] != "chromium" || !strings.HasPrefix(fmt.Sprint(eng["chromium_version"]), "Chromium ") || len(fmt.Sprint(eng["chromium_sha256"])) != 64 || len(fmt.Sprint(eng["html_sha256"])) != 64 || eng["planned_pages"] != tc.pages {
			t.Fatalf("engine manifest %+v", eng)
		}
		if out.Manifest["qualification"] != "UNQUALIFIED_DRAFT_ONLY" {
			t.Fatal("qualification lost")
		}
		rt := out.Manifest["runtime"].(map[string]any)
		if rt["pdf_sha256"] != out.PDFSHA256 || rt["xlsx_sha256"] != out.XLSXSHA256 || rt["pymupdf"] != nil {
			t.Fatalf("runtime %+v", rt)
		}
		if text, ok := pdfText(t, out.PDF); ok {
			for _, w := range tc.want {
				if !strings.Contains(text, w) {
					t.Errorf("%s: extracted text missing %q", tc.r.TemplateID, w)
				}
			}
		} else {
			t.Log("pdftotext unavailable; text assertions skipped")
		}
		if d := os.Getenv("RENDER_SAMPLE_DIR"); d != "" {
			os.MkdirAll(d, 0700)
			os.WriteFile(filepath.Join(d, tc.r.TemplateID+".chromium.pdf"), out.PDF, 0600)
			os.WriteFile(filepath.Join(d, tc.r.TemplateID+".xlsx"), out.XLSX, 0600)
			m, _ := json.MarshalIndent(out.Manifest, "", "  ")
			os.WriteFile(filepath.Join(d, tc.r.TemplateID+".manifest.json"), m, 0600)
		}
	}
}

func TestChromiumVersionLine(t *testing.T) {
	got, ok := chromiumVersionLine("[1207:WARNING] Read channel stable from CHROME_VERSION_EXTRA\nGoogle Chrome 157.0.8103.50 \n")
	if !ok || got != "Google Chrome 157.0.8103.50" {
		t.Fatalf("got %q ok %v", got, ok)
	}
	if _, ok := chromiumVersionLine("Chromium 120.0.1"); !ok {
		t.Fatal("plain version line")
	}
	if _, ok := chromiumVersionLine("not a browser\n"); ok {
		t.Fatal("accepted a non-browser")
	}
}

func TestNoSandboxNeedsExplicitAcknowledgement(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("uid 0 always runs without the sandbox")
	}
	t.Setenv("RECORDS_CHROMIUM_NO_SANDBOX", "")
	if noSandbox() {
		t.Fatal("sandbox disabled without acknowledgement")
	}
	t.Setenv("RECORDS_CHROMIUM_NO_SANDBOX", "yes")
	if noSandbox() {
		t.Fatal("any value must not disable the sandbox")
	}
	t.Setenv("RECORDS_CHROMIUM_NO_SANDBOX", "acknowledged-controlled-html")
	if !noSandbox() {
		t.Fatal("explicit acknowledgement not honoured")
	}
}
