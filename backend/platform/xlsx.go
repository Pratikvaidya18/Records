package platform

// Minimal XLSX writer and reader (archive/zip + encoding/xml), no external
// dependencies. The writer emits inline strings only. The reader understands
// shared strings, inline strings, numbers and booleans; it rejects
// macro-enabled packages and reports every formula or error cell so the
// caller can refuse it. All sizes are bounded.

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"math"
	"path"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

// ---------- writer ----------

type xlsxSheet struct {
	Name   string
	Rows   [][]string
	Widths []float64 // optional column widths
	Bold   int       // number of leading rows written in bold
}

func colName(i int) string { // 0-based
	s := ""
	for i++; i > 0; i = (i - 1) / 26 {
		s = string(rune('A'+(i-1)%26)) + s
	}
	return s
}

func xmlEscape(s string) string {
	var b strings.Builder
	for _, r := range s {
		// drop characters that are invalid in XML 1.0
		if r == 0x9 || r == 0xA || r == 0xD || (r >= 0x20 && r <= 0xD7FF) || (r >= 0xE000 && r <= 0xFFFD) || (r >= 0x10000 && r <= 0x10FFFF) {
			b.WriteRune(r)
		}
	}
	var out bytes.Buffer
	_ = xml.EscapeText(&out, []byte(b.String()))
	return out.String()
}

func writeXLSX(sheets []xlsxSheet) ([]byte, error) {
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	fixed := time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC) // deterministic output
	add := func(name, body string) error {
		w, err := zw.CreateHeader(&zip.FileHeader{Name: name, Method: zip.Deflate, Modified: fixed})
		if err != nil {
			return err
		}
		_, err = io.WriteString(w, body)
		return err
	}
	const hdr = `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>` + "\n"
	var ct, wbSheets, wbRels strings.Builder
	ct.WriteString(hdr + `<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types">` +
		`<Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/>` +
		`<Default Extension="xml" ContentType="application/xml"/>` +
		`<Override PartName="/xl/workbook.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.sheet.main+xml"/>` +
		`<Override PartName="/xl/styles.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.styles+xml"/>`)
	for i, sh := range sheets {
		fmt.Fprintf(&ct, `<Override PartName="/xl/worksheets/sheet%d.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.worksheet+xml"/>`, i+1)
		fmt.Fprintf(&wbSheets, `<sheet name="%s" sheetId="%d" r:id="rId%d"/>`, xmlEscape(sh.Name), i+1, i+1)
		fmt.Fprintf(&wbRels, `<Relationship Id="rId%d" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/worksheet" Target="worksheets/sheet%d.xml"/>`, i+1, i+1)
	}
	ct.WriteString(`</Types>`)
	fmt.Fprintf(&wbRels, `<Relationship Id="rId%d" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/styles" Target="styles.xml"/>`, len(sheets)+1)
	files := []struct{ n, b string }{
		{"[Content_Types].xml", ct.String()},
		{"_rels/.rels", hdr + `<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships"><Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/officeDocument" Target="xl/workbook.xml"/></Relationships>`},
		{"xl/workbook.xml", hdr + `<workbook xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships"><sheets>` + wbSheets.String() + `</sheets></workbook>`},
		{"xl/_rels/workbook.xml.rels", hdr + `<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">` + wbRels.String() + `</Relationships>`},
		{"xl/styles.xml", hdr + `<styleSheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main">` +
			`<fonts count="2"><font><sz val="11"/><name val="Calibri"/></font><font><b/><sz val="11"/><name val="Calibri"/></font></fonts>` +
			`<fills count="3"><fill><patternFill patternType="none"/></fill><fill><patternFill patternType="gray125"/></fill><fill><patternFill patternType="solid"><fgColor rgb="FFFBEDE3"/><bgColor indexed="64"/></patternFill></fill></fills>` +
			`<borders count="1"><border><left/><right/><top/><bottom/><diagonal/></border></borders>` +
			`<cellStyleXfs count="1"><xf numFmtId="0" fontId="0" fillId="0" borderId="0"/></cellStyleXfs>` +
			`<cellXfs count="3"><xf numFmtId="0" fontId="0" fillId="0" borderId="0" xfId="0"/><xf numFmtId="0" fontId="1" fillId="2" borderId="0" xfId="0" applyFont="1" applyFill="1"/>` +
			`<xf numFmtId="49" fontId="0" fillId="0" borderId="0" xfId="0" applyNumberFormat="1"/></cellXfs>` +
			`</styleSheet>`},
	}
	for _, f := range files {
		if err := add(f.n, f.b); err != nil {
			return nil, err
		}
	}
	for i, sh := range sheets {
		var b strings.Builder
		b.WriteString(hdr + `<worksheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main">`)
		if sh.Bold > 0 {
			fmt.Fprintf(&b, `<sheetViews><sheetView workbookViewId="0"><pane ySplit="%d" topLeftCell="A%d" activePane="bottomLeft" state="frozen"/></sheetView></sheetViews>`, sh.Bold, sh.Bold+1)
		}
		if len(sh.Widths) > 0 {
			b.WriteString(`<cols>`)
			for j, wdt := range sh.Widths {
				fmt.Fprintf(&b, `<col min="%d" max="%d" width="%.1f" customWidth="1"/>`, j+1, j+1, wdt)
			}
			b.WriteString(`</cols>`)
		}
		b.WriteString(`<sheetData>`)
		for r, row := range sh.Rows {
			fmt.Fprintf(&b, `<row r="%d">`, r+1)
			for c, v := range row {
				if v == "" {
					continue
				}
				style := 2 // text format so Excel keeps codes like 0012 as text
				if r < sh.Bold {
					style = 1
				}
				fmt.Fprintf(&b, `<c r="%s%d" t="inlineStr" s="%d"><is><t xml:space="preserve">%s</t></is></c>`, colName(c), r+1, style, xmlEscape(v))
			}
			b.WriteString(`</row>`)
		}
		b.WriteString(`</sheetData></worksheet>`)
		if err := add(fmt.Sprintf("xl/worksheets/sheet%d.xml", i+1), b.String()); err != nil {
			return nil, err
		}
	}
	if err := zw.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// ---------- reader ----------

const (
	xlsxMaxEntries   = 512
	xlsxMaxPart      = 32 << 20 // per decompressed part
	xlsxMaxTotal     = 96 << 20 // all decompressed parts read
	xlsxMaxRows      = 50000
	xlsxMaxCols      = 128
	xlsxMaxCellBytes = 32 << 10
	// xlsxMaxCells bounds the cells materialised across the whole workbook,
	// counting the empty padding before a cell's column. Byte caps alone are
	// not enough: one tiny far-right cell expands into a full-width row.
	xlsxMaxCells = 2_000_000
)

type xcell struct {
	V       string
	Numeric bool
	Formula bool
	Error   bool
}

type xlsxBook struct {
	Order  []string
	Sheets map[string][][]xcell // row index 0 = spreadsheet row 1
}

var errMacro = errors.New("macro-enabled workbooks are not accepted")

// stripMacros drops vbaProject and ActiveX parts so a filled template is
// accepted. The data sheets are kept; the macros are not.
func stripMacros(data []byte) ([]byte, error) {
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return data, nil
	}
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	kept := false
	for _, f := range zr.File {
		lower := strings.ToLower(f.Name)
		if strings.Contains(lower, "vbaproject") || strings.Contains(lower, "activex") {
			continue
		}
		rc, err := f.Open()
		if err != nil {
			continue
		}
		b, err := io.ReadAll(rc)
		rc.Close()
		if err != nil {
			continue
		}
		// drop the macro content type from [Content_Types].xml
		if f.Name == "[Content_Types].xml" {
			b = bytes.ReplaceAll(b, []byte("macroEnabled"), []byte("spreadsheetml"))
			b = bytes.ReplaceAll(bytes.ToLower(b), []byte("vbaproject"), []byte(""))
		}
		w, err := zw.Create(f.Name)
		if err != nil {
			continue
		}
		w.Write(b)
		kept = true
	}
	zw.Close()
	if !kept {
		return data, nil
	}
	return buf.Bytes(), nil
}

// readXLSX parses every sheet. readXLSXSheets parses only the sheets for which
// want returns true; the others are listed in Order with no rows.
func readXLSX(data []byte) (*xlsxBook, error) { return readXLSXSheets(data, nil) }

func readXLSXSheets(data []byte, want func(name string) bool) (*xlsxBook, error) {
	if stripped, err := stripMacros(data); err == nil {
		data = stripped
	}
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return nil, fmt.Errorf("not a valid .xlsx (zip) file")
	}
	if len(zr.File) > xlsxMaxEntries {
		return nil, fmt.Errorf("workbook has too many parts")
	}
	files := map[string]*zip.File{}
	for _, f := range zr.File {
		lower := strings.ToLower(f.Name)
		// Only reject real macros. Excel adds printerSettings.bin and other
		// .bin parts to ordinary .xlsx files; those are not macros.
		if strings.Contains(lower, "vbaproject") || strings.Contains(lower, "activex") {
			return nil, errMacro
		}
		files[f.Name] = f
	}
	var total int64
	read := func(name string) ([]byte, error) {
		f, ok := files[name]
		if !ok {
			return nil, fmt.Errorf("workbook part %s missing", name)
		}
		rc, err := f.Open()
		if err != nil {
			return nil, fmt.Errorf("cannot open %s", name)
		}
		defer rc.Close()
		b, err := io.ReadAll(io.LimitReader(rc, xlsxMaxPart+1))
		if err != nil {
			return nil, fmt.Errorf("cannot read %s", name)
		}
		if len(b) > xlsxMaxPart {
			return nil, fmt.Errorf("workbook part %s is too large", name)
		}
		total += int64(len(b))
		if total > xlsxMaxTotal {
			return nil, fmt.Errorf("workbook is too large when decompressed")
		}
		return b, nil
	}
	ct, err := read("[Content_Types].xml")
	if err != nil {
		return nil, err
	}
	if bytes.Contains(bytes.ToLower(ct), []byte("macroenabled")) || bytes.Contains(bytes.ToLower(ct), []byte("vbaproject")) {
		return nil, errMacro
	}
	wbXML, err := read("xl/workbook.xml")
	if err != nil {
		return nil, err
	}
	var wb struct {
		Sheets []struct {
			Name string `xml:"name,attr"`
			RID  string `xml:"http://schemas.openxmlformats.org/officeDocument/2006/relationships id,attr"`
		} `xml:"sheets>sheet"`
	}
	if err := xml.Unmarshal(wbXML, &wb); err != nil {
		return nil, fmt.Errorf("invalid workbook.xml")
	}
	relsXML, err := read("xl/_rels/workbook.xml.rels")
	if err != nil {
		return nil, err
	}
	var rels struct {
		Rel []struct {
			ID     string `xml:"Id,attr"`
			Target string `xml:"Target,attr"`
		} `xml:"Relationship"`
	}
	if err := xml.Unmarshal(relsXML, &rels); err != nil {
		return nil, fmt.Errorf("invalid workbook relationships")
	}
	targets := map[string]string{}
	for _, r := range rels.Rel {
		t := r.Target
		if strings.HasPrefix(t, "/") {
			t = strings.TrimPrefix(t, "/")
		} else {
			t = path.Clean("xl/" + t)
		}
		targets[r.ID] = t
	}
	var shared []string
	if _, ok := files["xl/sharedStrings.xml"]; ok {
		b, err := read("xl/sharedStrings.xml")
		if err != nil {
			return nil, err
		}
		var sst struct {
			SI []struct {
				T string `xml:"t"`
				R []struct {
					T string `xml:"t"`
				} `xml:"r"`
			} `xml:"si"`
		}
		if err := xml.Unmarshal(b, &sst); err != nil {
			return nil, fmt.Errorf("invalid sharedStrings.xml")
		}
		for _, si := range sst.SI {
			s := si.T
			for _, r := range si.R {
				s += r.T
			}
			shared = append(shared, s)
		}
	}
	book := &xlsxBook{Sheets: map[string][][]xcell{}}
	// Every sheet name and part must be distinct; checked before any sheet is
	// parsed so one part cannot be expanded once per listing.
	seenName, seenTarget := map[string]bool{}, map[string]bool{}
	for _, sh := range wb.Sheets {
		target, ok := targets[sh.RID]
		if !ok {
			continue
		}
		if seenName[strings.ToLower(sh.Name)] {
			return nil, fmt.Errorf("workbook lists sheet %q more than once", sh.Name)
		}
		if seenTarget[target] {
			return nil, fmt.Errorf("workbook lists the same sheet part more than once")
		}
		seenName[strings.ToLower(sh.Name)], seenTarget[target] = true, true
	}
	cells := 0
	for _, sh := range wb.Sheets {
		target, ok := targets[sh.RID]
		if !ok {
			continue
		}
		if want != nil && !want(sh.Name) {
			book.Order = append(book.Order, sh.Name)
			book.Sheets[sh.Name] = nil
			continue
		}
		b, err := read(target)
		if err != nil {
			return nil, err
		}
		rows, err := parseSheetXML(b, shared, &cells)
		if err != nil {
			return nil, fmt.Errorf("sheet %s: %v", sh.Name, err)
		}
		book.Order = append(book.Order, sh.Name)
		book.Sheets[sh.Name] = rows
	}
	return book, nil
}

type xmlCell struct {
	R  string  `xml:"r,attr"`
	T  string  `xml:"t,attr"`
	F  *string `xml:"f"`
	V  string  `xml:"v"`
	IS *struct {
		T string `xml:"t"`
		R []struct {
			T string `xml:"t"`
		} `xml:"r"`
	} `xml:"is"`
}

func parseCellRef(ref string) (col, row int, ok bool) {
	i := 0
	for i < len(ref) && ref[i] >= 'A' && ref[i] <= 'Z' {
		col = col*26 + int(ref[i]-'A'+1)
		i++
	}
	if i == 0 || i == len(ref) || col > 16384 {
		return 0, 0, false
	}
	r, err := strconv.Atoi(ref[i:])
	if err != nil || r < 1 {
		return 0, 0, false
	}
	return col - 1, r - 1, true
}

// parseSheetXML streams <row> elements so very large sheets fail fast.
// cells is the workbook-wide count of materialised cells (see xlsxMaxCells).
func parseSheetXML(b []byte, shared []string, cells *int) ([][]xcell, error) {
	dec := xml.NewDecoder(bytes.NewReader(b))
	var rows [][]xcell
	rowIdx := -1
	for {
		tok, err := dec.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("invalid sheet XML")
		}
		se, ok := tok.(xml.StartElement)
		if !ok {
			continue
		}
		switch se.Name.Local {
		case "row":
			rowIdx++
			for _, a := range se.Attr {
				if a.Name.Local == "r" {
					if n, err := strconv.Atoi(a.Value); err == nil && n >= 1 {
						rowIdx = n - 1
					}
				}
			}
			if rowIdx >= xlsxMaxRows {
				return nil, fmt.Errorf("more than %d rows", xlsxMaxRows)
			}
			for len(rows) <= rowIdx {
				rows = append(rows, nil)
			}
		case "c":
			if rowIdx < 0 {
				return nil, fmt.Errorf("cell outside a row")
			}
			var c xmlCell
			if err := dec.DecodeElement(&c, &se); err != nil {
				return nil, fmt.Errorf("invalid cell")
			}
			col := len(rows[rowIdx])
			if c.R != "" {
				cc, rr, ok := parseCellRef(c.R)
				if !ok || rr != rowIdx {
					return nil, fmt.Errorf("invalid cell reference %q", c.R)
				}
				col = cc
			}
			if col >= xlsxMaxCols {
				return nil, fmt.Errorf("more than %d columns", xlsxMaxCols)
			}
			var x xcell
			switch c.T {
			case "s":
				i, err := strconv.Atoi(strings.TrimSpace(c.V))
				if err != nil || i < 0 || i >= len(shared) {
					return nil, fmt.Errorf("cell %s: bad shared string index", c.R)
				}
				x.V = shared[i]
			case "inlineStr":
				if c.IS != nil {
					x.V = c.IS.T
					for _, r := range c.IS.R {
						x.V += r.T
					}
				}
			case "b":
				if c.V == "1" {
					x.V = "TRUE"
				} else {
					x.V = "FALSE"
				}
			case "e":
				x.Error, x.V = true, c.V
			case "str":
				x.V = c.V
			default: // "n" or absent
				x.V, x.Numeric = strings.TrimSpace(c.V), c.V != ""
			}
			if c.F != nil {
				x.Formula = true
			}
			if len(x.V) > xlsxMaxCellBytes || !utf8.ValidString(x.V) {
				return nil, fmt.Errorf("cell %s: oversized or invalid text", c.R)
			}
			if grow := col + 1 - len(rows[rowIdx]); grow > 0 {
				if *cells += grow; *cells > xlsxMaxCells {
					return nil, fmt.Errorf("workbook has more than %d cells", xlsxMaxCells)
				}
				rows[rowIdx] = append(rows[rowIdx], make([]xcell, grow)...)
			}
			rows[rowIdx][col] = x
		}
	}
	return rows, nil
}

// excelSerialDate converts an Excel 1900-system serial to YYYY-MM-DD.
func excelSerialDate(v string) (string, bool) {
	f, err := strconv.ParseFloat(v, 64)
	if err != nil || f < 1 || f > 2958465 || f != math.Trunc(f) {
		return "", false
	}
	return time.Date(1899, 12, 30, 0, 0, 0, 0, time.UTC).AddDate(0, 0, int(f)).Format("2006-01-02"), true
}

// numericToDecimal turns a numeric cell value (shortest float repr written by
// spreadsheet software) into a plain decimal string without exponent.
func numericToDecimal(v string) (string, bool) {
	if !strings.ContainsAny(v, "eE") {
		return v, true
	}
	f, err := strconv.ParseFloat(v, 64)
	if err != nil || math.IsInf(f, 0) || math.IsNaN(f) {
		return "", false
	}
	return strconv.FormatFloat(f, 'f', -1, 64), true
}
