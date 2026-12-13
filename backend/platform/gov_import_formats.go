// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

// Register Editor import formats beyond Excel: Word (.docx), HTML (.html /
// .htm) and PDF. Every format is turned into the same shape the workbook
// import uses (an xlsxBook: one "sheet" per table, title text as the leading
// rows), so table selection, heading-row detection and field suggestions
// behave exactly as they do for .xlsx.

import (
	"archive/zip"
	"bytes"
	"compress/zlib"
	"context"
	"encoding/xml"
	"errors"
	"html"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

const (
	govImportMaxTables   = 40
	govImportMaxRows     = 2000
	govImportMaxCols     = 128
	govImportMaxPartSize = 24 << 20 // decompressed word/document.xml cap (zip bomb guard)
	govImportMaxCellLen  = 2000
	govImportPDFPages    = 5
	govImportPDFTimeout  = 20 * time.Second
)

// govImportFileType returns xlsx | docx | html | pdf for an accepted upload,
// checking the extension and the file's own signature.
func govImportFileType(name string, data []byte) (string, error) {
	ext := strings.ToLower(filepath.Ext(name))
	isZip := bytes.HasPrefix(data, []byte("PK\x03\x04"))
	switch ext {
	case ".xlsx":
		return "xlsx", nil // readXLSX reports a damaged workbook as before
	case ".docx":
		if !isZip {
			return "", errors.New("this is not a Word .docx document (the file is damaged or has the wrong extension)")
		}
		return "docx", nil
	case ".html", ".htm":
		if isZip || bytes.HasPrefix(data, []byte("%PDF")) || !govLooksLikeText(data) {
			return "", errors.New("this is not an HTML page (the file is binary or has the wrong extension)")
		}
		return "html", nil
	case ".pdf":
		if !bytes.HasPrefix(bytes.TrimLeft(data[:min(len(data), 1024)], "\r\n\t \x00"), []byte("%PDF-")) {
			return "", errors.New("this is not a PDF (the file has no PDF header)")
		}
		return "pdf", nil
	case ".doc":
		return "", errors.New("old Word .doc files are not read; save the document as .docx (Word 2007 or later) and upload it again")
	case ".xls", ".xlsm", ".docm":
		return "", errors.New("upload the register as .xlsx, .docx, .html or .pdf (macro-enabled and old binary files are not accepted)")
	}
	return "", errors.New("upload the owner's register as an .xlsx workbook, a .docx Word document, an .html page or a .pdf")
}

func govLooksLikeText(b []byte) bool {
	n := min(len(b), 4096)
	for _, c := range b[:n] {
		if c == 0 {
			return false
		}
	}
	return true
}

// govCleanImportText makes imported text safe to print: control characters
// dropped, whitespace collapsed, a leading spreadsheet formula character
// removed and the length capped.
func govCleanImportText(s string) string {
	s = strings.Map(func(r rune) rune {
		if r == '\u00a0' || r == '\t' || r == '\n' || r == '\r' {
			return ' '
		}
		if unicode.IsControl(r) || r == utf8.RuneError || (r >= 0x200B && r <= 0x200F) || r == 0xFEFF {
			return -1
		}
		return r
	}, s)
	s = strings.Join(strings.Fields(s), " ")
	s = strings.TrimLeft(s, "=+@")
	s = strings.TrimSpace(s)
	if len(s) > govImportMaxCellLen {
		s = truncate(s, govImportMaxCellLen)
	}
	return s
}

// govTablesToBook builds the importable book: each table becomes a sheet
// named "Table N" whose first rows are the title lines that precede it.
func govTablesToBook(titles [][]string, tables [][][]string) *xlsxBook {
	book := &xlsxBook{Sheets: map[string][][]xcell{}}
	for i, t := range tables {
		if len(book.Order) >= govImportMaxTables {
			break
		}
		var rows [][]xcell
		if i < len(titles) {
			for _, line := range titles[i] {
				if l := govCleanImportText(line); l != "" && len(rows) < 8 {
					rows = append(rows, []xcell{{V: l}})
				}
			}
		}
		for _, r := range t {
			if len(rows) >= govImportMaxRows {
				break
			}
			var row []xcell
			for j, c := range r {
				if j >= govImportMaxCols {
					break
				}
				v := govCleanImportText(c)
				row = append(row, xcell{V: v, Numeric: govNumericText(v)})
			}
			rows = append(rows, row)
		}
		name := "Table " + strconv.Itoa(len(book.Order)+1)
		book.Order = append(book.Order, name)
		book.Sheets[name] = rows
	}
	return book
}

var govNumRe = regexp.MustCompile(`^[\-+]?[0-9][0-9,]*(\.[0-9]+)?$`)

func govNumericText(s string) bool { return s != "" && govNumRe.MatchString(s) }

// govTableHasText reports whether a table has a row with two or more text
// cells (a heading row); one-cell layout tables are skipped.
func govTableHasText(t [][]string) bool {
	for _, r := range t {
		n := 0
		for _, c := range r {
			if strings.TrimSpace(c) != "" {
				n++
			}
		}
		if n >= 2 {
			return true
		}
	}
	return false
}

// ---------- Word (.docx) ----------

func readDOCXTables(data []byte) (*xlsxBook, error) {
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return nil, errors.New("this Word document cannot be opened (it is damaged or not a .docx)")
	}
	var doc *zip.File
	for _, f := range zr.File {
		if strings.Contains(strings.ToLower(f.Name), "vbaproject") {
			return nil, errors.New("macro-enabled Word documents are not accepted")
		}
		if f.Name == "word/document.xml" {
			doc = f
		}
	}
	if doc == nil {
		return nil, errors.New("this is not a Word document: word/document.xml is missing")
	}
	if doc.UncompressedSize64 > govImportMaxPartSize {
		return nil, errors.New("the Word document's text is too large to read")
	}
	rc, err := doc.Open()
	if err != nil {
		return nil, errors.New("this Word document cannot be opened (it is damaged)")
	}
	defer rc.Close()
	dec := xml.NewDecoder(io.LimitReader(rc, govImportMaxPartSize))
	dec.Strict = false
	var (
		titles     [][]string
		tables     [][][]string
		paras      []string
		depth      int
		cur        [][]string
		row        []string
		cell       strings.Builder
		para       strings.Builder
		inT        bool
		span       int
		vContinue  bool
		docTitle   []string
		seenTables int
	)
	flushPara := func() {
		t := strings.TrimSpace(para.String())
		para.Reset()
		if t == "" {
			return
		}
		if depth > 0 {
			if cell.Len() > 0 {
				cell.WriteString(" ")
			}
			cell.WriteString(t)
			return
		}
		paras = append(paras, t)
		if seenTables == 0 && len(docTitle) < 4 {
			docTitle = append(docTitle, t)
		}
	}
	for {
		tok, err := dec.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, errors.New("this Word document cannot be read (its XML is damaged)")
		}
		switch t := tok.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case "tbl":
				flushPara()
				depth++
				if depth == 1 {
					cur = nil
				}
			case "tr":
				if depth == 1 {
					row = nil
				}
			case "tc":
				if depth == 1 {
					cell.Reset()
					span, vContinue = 1, false
				}
			case "gridSpan":
				if depth == 1 {
					for _, a := range t.Attr {
						if a.Name.Local == "val" {
							if n, err := strconv.Atoi(a.Value); err == nil && n > 1 && n < govImportMaxCols {
								span = n
							}
						}
					}
				}
			case "vMerge":
				if depth == 1 {
					restart := false
					for _, a := range t.Attr {
						if a.Name.Local == "val" && a.Value == "restart" {
							restart = true
						}
					}
					vContinue = !restart
				}
			case "t":
				inT = true
			case "tab", "br", "cr":
				para.WriteString(" ")
			}
		case xml.EndElement:
			switch t.Name.Local {
			case "t":
				inT = false
			case "p":
				flushPara()
			case "tc":
				if depth == 1 {
					flushPara()
					v := cell.String()
					if vContinue {
						v = ""
					}
					row = append(row, v)
					for k := 1; k < span; k++ {
						row = append(row, "")
					}
				}
			case "tr":
				if depth == 1 && len(cur) < govImportMaxRows {
					cur = append(cur, row)
				}
			case "tbl":
				depth--
				if depth == 0 {
					seenTables++
					if govTableHasText(cur) && len(tables) < govImportMaxTables {
						pre := []string{}
						if len(tables) == 0 {
							pre = append(pre, docTitle...)
						}
						start := max(0, len(paras)-3) // the paragraphs just above the table (its caption)
						for _, p := range paras[start:] {
							if !contains(pre, p) {
								pre = append(pre, p)
							}
						}
						titles = append(titles, pre)
						tables = append(tables, cur)
					}
					paras = nil
				}
			}
		case xml.CharData:
			if inT {
				para.Write(t)
			}
		}
	}
	if len(tables) == 0 {
		return nil, errors.New("no table with column headings was found in this Word document")
	}
	return govTablesToBook(titles, tables), nil
}

// ---------- HTML (.html / .htm) ----------

var (
	govHTMLDropRe  = regexp.MustCompile(`(?is)<!--.*?-->|<(script|style|noscript|iframe|object|embed|template|svg|math|textarea|select|head)\b[^>]*>.*?</(script|style|noscript|iframe|object|embed|template|svg|math|textarea|select|head)\s*>`)
	govHTMLOpenRe  = regexp.MustCompile(`(?i)<(script|style|iframe|object|embed|template)\b`)
	govHTMLTagRe   = regexp.MustCompile(`(?s)<(/?)([a-zA-Z][a-zA-Z0-9]*)([^>]*)>`)
	govHTMLSpanRe  = regexp.MustCompile(`(?i)\bcolspan\s*=\s*["']?\s*([0-9]+)`)
	govHTMLTitleRe = regexp.MustCompile(`(?is)<title\b[^>]*>(.*?)</title\s*>`)
)

// govHTMLText turns an HTML fragment into plain text: tags removed, entities
// decoded, whitespace collapsed. Script and style content never reaches it.
func govHTMLText(s string) string {
	s = govHTMLTagRe.ReplaceAllString(s, " ")
	s = strings.ReplaceAll(s, "<", " ")
	s = html.UnescapeString(s)
	// entity-encoded markup is dropped too: it never becomes markup or text
	s = govHTMLDropRe.ReplaceAllString(s, " ")
	if i := govHTMLOpenRe.FindStringIndex(s); i != nil {
		s = s[:i[0]]
	}
	s = govHTMLTagRe.ReplaceAllString(s, " ")
	return govCleanImportText(strings.NewReplacer("<", "", ">", "").Replace(s))
}

func readHTMLTables(data []byte) (*xlsxBook, error) {
	src := strings.ToValidUTF8(string(data), "")
	var docTitle []string
	if m := govHTMLTitleRe.FindStringSubmatch(src); m != nil {
		if t := govHTMLText(m[1]); t != "" {
			docTitle = append(docTitle, t)
		}
	}
	src = govHTMLDropRe.ReplaceAllString(src, " ")
	if i := govHTMLOpenRe.FindStringIndex(src); i != nil { // an unterminated script or style: drop the rest
		src = src[:i[0]]
	}
	var (
		titles  [][]string
		tables  [][][]string
		heads   []string
		depth   int
		cur     [][]string
		row     []string
		inRow   bool
		cellBuf strings.Builder
		inCell  bool
		span    int
		headBuf strings.Builder
		inHead  string
	)
	endCell := func() {
		if !inCell {
			return
		}
		row = append(row, govHTMLText(cellBuf.String()))
		for k := 1; k < span; k++ {
			row = append(row, "")
		}
		cellBuf.Reset()
		inCell = false
	}
	endRow := func() {
		endCell()
		if inRow && len(row) > 0 && len(cur) < govImportMaxRows {
			cur = append(cur, row)
		}
		row, inRow = nil, false
	}
	pos := 0
	for _, m := range govHTMLTagRe.FindAllStringSubmatchIndex(src, -1) {
		text := src[pos:m[0]]
		pos = m[1]
		if inCell {
			cellBuf.WriteString(text)
		} else if inHead != "" {
			headBuf.WriteString(text)
		}
		closing := src[m[2]:m[3]] == "/"
		tag := strings.ToLower(src[m[4]:m[5]])
		attrs := src[m[6]:m[7]]
		switch tag {
		case "table":
			if closing {
				if depth == 1 {
					endRow()
					if govTableHasText(cur) && len(tables) < govImportMaxTables {
						pre := []string{}
						if len(tables) == 0 {
							pre = append(pre, docTitle...)
						}
						for _, h := range heads {
							if !contains(pre, h) {
								pre = append(pre, h)
							}
						}
						titles = append(titles, pre)
						tables = append(tables, cur)
					}
					heads = nil
				}
				if depth > 0 {
					depth--
				}
			} else {
				depth++
				if depth == 1 {
					cur = nil
				}
			}
		case "tr":
			if depth == 1 {
				endRow()
				if !closing {
					inRow = true
				}
			}
		case "td", "th":
			if depth == 1 {
				endCell()
				if !closing {
					inRow = true
					inCell, span = true, 1
					if sm := govHTMLSpanRe.FindStringSubmatch(attrs); sm != nil {
						if n, err := strconv.Atoi(sm[1]); err == nil && n > 1 && n < govImportMaxCols {
							span = n
						}
					}
				}
			} else if inCell {
				cellBuf.WriteString(" ")
			}
		case "h1", "h2", "h3", "caption":
			if depth > 1 || (depth == 1 && tag != "caption") {
				if inCell {
					cellBuf.WriteString(" ")
				}
				break
			}
			if closing {
				if inHead == tag {
					if t := govHTMLText(headBuf.String()); t != "" && len(heads) < 6 {
						heads = append(heads, t)
					}
					headBuf.Reset()
					inHead = ""
				}
			} else {
				inHead = tag
				headBuf.Reset()
			}
		case "br", "p", "div", "li":
			if inCell {
				cellBuf.WriteString(" ")
			}
		}
	}
	if len(tables) == 0 {
		return nil, errors.New("no table with column headings (<table> with <th> or <td> cells) was found in this HTML page")
	}
	return govTablesToBook(titles, tables), nil
}

// ---------- PDF ----------

// govPDFText extracts layout text; replaceable in tests.
var govPDFText = func(ctx context.Context, data []byte) (string, error) {
	bin, err := exec.LookPath("pdftotext")
	if err != nil {
		return govPDFTextFallback(data)
	}
	dir, err := os.MkdirTemp("", "gov-pdf-import-")
	if err != nil {
		return govPDFTextFallback(data)
	}
	defer os.RemoveAll(dir)
	in := filepath.Join(dir, "in.pdf")
	if err := os.WriteFile(in, data, 0o600); err != nil {
		return govPDFTextFallback(data)
	}
	ctx, cancel := context.WithTimeout(ctx, govImportPDFTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, bin, "-layout", "-enc", "UTF-8", "-f", "1", "-l", strconv.Itoa(govImportPDFPages), "-q", in, "-")
	var out bytes.Buffer
	cmd.Stdout = &govLimitedBuffer{b: &out, n: 4 << 20}
	if err := cmd.Run(); err != nil {
		if ctx.Err() != nil {
			return "", errors.New("reading the PDF took too long")
		}
		return govPDFTextFallback(data)
	}
	if strings.TrimSpace(out.String()) == "" {
		if t, err := govPDFTextFallback(data); err == nil && strings.TrimSpace(t) != "" {
			return t, nil
		}
	}
	return out.String(), nil
}

type govLimitedBuffer struct {
	b *bytes.Buffer
	n int
}

func (l *govLimitedBuffer) Write(p []byte) (int, error) {
	if room := l.n - l.b.Len(); room > 0 {
		l.b.Write(p[:min(len(p), room)])
	}
	return len(p), nil
}

var govPDFSegRe = regexp.MustCompile(`\S+(?: \S+)*`)

type govPDFSeg struct {
	start int
	text  string
}

func govPDFSegments(line string) []govPDFSeg {
	var out []govPDFSeg
	for _, m := range govPDFSegRe.FindAllStringIndex(line, -1) {
		out = append(out, govPDFSeg{start: utf8.RuneCountInString(line[:m[0]]), text: line[m[0]:m[1]]})
	}
	return out
}

// readPDFTable reads the PDF's text in layout mode and turns its lines into
// rows: columns are text runs separated by two or more spaces, aligned on the
// line with the most text runs (the column headings). Lines above the
// headings become the title rows. Compact tables, whose cells are one space
// apart in layout mode, are read from the word positions instead
// (gov_import_pdf_position.go).
func readPDFTable(ctx context.Context, data []byte) (*xlsxBook, error) {
	text, err := govPDFText(ctx, data)
	if err != nil {
		return nil, err
	}
	var lines []string
	for _, l := range strings.Split(strings.ReplaceAll(text, "\f", "\n"), "\n") {
		l = strings.TrimRight(strings.ToValidUTF8(l, ""), " \r\t")
		if strings.TrimSpace(l) != "" {
			lines = append(lines, l)
		}
		if len(lines) >= govImportMaxRows {
			break
		}
	}
	if len(lines) == 0 {
		return nil, errors.New("no text was found in this PDF (it may be a scanned image); upload the register as .xlsx, .docx or .html, or paste the headings")
	}
	head, best := -1, 1
	for i := 0; i < len(lines) && i < 80; i++ {
		n := 0
		for _, sg := range govPDFSegments(lines[i]) {
			if !govNumericText(sg.text) {
				n++
			}
		}
		if n > best {
			head, best = i, n
		}
	}
	if head < 0 {
		// Every cell may be one space apart in the layout text (E-01).
		if words, _ := govPDFWordBoxes(ctx, data); len(words) > 0 {
			if n, pt, ptable := readPDFTableByPosition(words); n > 0 {
				return govTablesToBook([][]string{pt}, [][][]string{ptable}), nil
			}
		}
		return nil, errors.New("no row of column headings was found in this PDF; upload the register as .xlsx, .docx or .html, or paste the headings")
	}
	segs := govPDFSegments(lines[head])
	starts := make([]int, len(segs))
	for i, sg := range segs {
		starts[i] = sg.start
	}
	colOf := func(pos int) int {
		k := 0
		for i, s := range starts {
			if pos+2 >= s {
				k = i
			}
		}
		return k
	}
	var titles []string
	var table [][]string
	for i, l := range lines {
		if i < head {
			titles = append(titles, strings.Join(strings.Fields(l), " "))
			continue
		}
		row := make([]string, len(starts))
		for _, sg := range govPDFSegments(l) {
			k := colOf(sg.start)
			if row[k] != "" {
				row[k] += " "
			}
			row[k] += sg.text
		}
		table = append(table, row)
	}
	if len(titles) > 6 {
		titles = titles[len(titles)-6:]
	}
	// A compact table whose cells are one space apart in the layout text
	// (E-01): read the word positions instead, when they give more headings.
	if words, _ := govPDFWordBoxes(ctx, data); len(words) > 0 {
		if n, pt, ptable := readPDFTableByPosition(words); n > len(starts) {
			titles, table = pt, ptable
		}
	}
	return govTablesToBook([][]string{titles}, [][][]string{table}), nil
}

// govPDFTextFallback is a small pure-Go text extractor used when pdftotext
// is not installed: it inflates content streams and places Tj/TJ strings by
// their text position, producing layout-like lines. Simple unencrypted PDFs.
func govPDFTextFallback(data []byte) (string, error) {
	if bytes.Contains(data, []byte("/Encrypt")) {
		return "", errors.New("this PDF is encrypted and cannot be read; upload an unprotected copy")
	}
	type run struct {
		x, y, size float64
		text       string
	}
	var runs []run
	streamRe := regexp.MustCompile(`(?s)<<((?:[^>]|>[^>])*?)>>\s*stream\r?\n`)
	for _, m := range streamRe.FindAllSubmatchIndex(data, 2000) {
		dict := data[m[2]:m[3]]
		body := data[m[1]:]
		end := bytes.Index(body, []byte("endstream"))
		if end < 0 {
			continue
		}
		body = bytes.TrimRight(body[:end], "\r\n")
		if bytes.Contains(dict, []byte("/Image")) {
			continue
		}
		if bytes.Contains(dict, []byte("/FlateDecode")) {
			zr, err := zlib.NewReader(bytes.NewReader(body))
			if err != nil {
				continue
			}
			b, _ := io.ReadAll(io.LimitReader(zr, 8<<20))
			zr.Close()
			if len(b) == 0 {
				continue
			}
			body = b
		} else if bytes.Contains(dict, []byte("/Filter")) {
			continue
		}
		if !bytes.Contains(body, []byte("BT")) {
			continue
		}
		var x, y, lx, ly, size, lead float64 = 0, 0, 0, 0, 10, 12
		var stack []string
		for _, tk := range govPDFTokens(body) {
			switch tk {
			case "BT":
				x, y, lx, ly = 0, 0, 0, 0
				stack = stack[:0]
			case "Tf":
				if len(stack) >= 1 {
					if v, err := strconv.ParseFloat(stack[len(stack)-1], 64); err == nil && v > 0 {
						size = v
					}
				}
				stack = stack[:0]
			case "TL":
				if len(stack) >= 1 {
					lead, _ = strconv.ParseFloat(stack[len(stack)-1], 64)
				}
				stack = stack[:0]
			case "Td", "TD":
				if len(stack) >= 2 {
					dx, _ := strconv.ParseFloat(stack[len(stack)-2], 64)
					dy, _ := strconv.ParseFloat(stack[len(stack)-1], 64)
					lx, ly = lx+dx, ly+dy
					x, y = lx, ly
					if tk == "TD" {
						lead = -dy
					}
				}
				stack = stack[:0]
			case "Tm":
				if len(stack) >= 6 {
					lx, _ = strconv.ParseFloat(stack[len(stack)-2], 64)
					ly, _ = strconv.ParseFloat(stack[len(stack)-1], 64)
					x, y = lx, ly
				}
				stack = stack[:0]
			case "T*":
				ly -= lead
				x, y = lx, ly
				stack = stack[:0]
			case "Tj", "'", "\"", "TJ":
				if tk == "'" || tk == "\"" {
					ly -= lead
					x, y = lx, ly
				}
				var sb strings.Builder
				for _, s := range stack {
					if strings.HasPrefix(s, "(") || strings.HasPrefix(s, "<") {
						sb.WriteString(govPDFString(s))
					}
				}
				if t := sb.String(); strings.TrimSpace(t) != "" {
					runs = append(runs, run{x: x, y: y, size: size, text: t})
					x += float64(utf8.RuneCountInString(t)) * size * 0.5
				}
				stack = stack[:0]
			case "ET":
				stack = stack[:0]
			default:
				stack = append(stack, tk)
				if len(stack) > 64 {
					stack = stack[len(stack)-64:]
				}
			}
		}
	}
	if len(runs) == 0 {
		return "", nil
	}
	sort.SliceStable(runs, func(i, j int) bool {
		if d := runs[i].y - runs[j].y; d > 2 || d < -2 {
			return runs[i].y > runs[j].y
		}
		return runs[i].x < runs[j].x
	})
	var out strings.Builder
	var line []rune
	lastY := runs[0].y
	flush := func() {
		out.WriteString(strings.TrimRight(string(line), " "))
		out.WriteString("\n")
		line = line[:0]
	}
	for _, r := range runs {
		if d := r.y - lastY; d > 2 || d < -2 {
			flush()
			lastY = r.y
		}
		col := int(r.x / 4.5) // about one character per 4.5pt
		if len(line) > 0 && col < len(line)+2 {
			col = len(line) + 2
		}
		for len(line) < col {
			line = append(line, ' ')
		}
		line = append(line, []rune(r.text)...)
	}
	flush()
	return out.String(), nil
}

// govPDFTokens splits a content stream into operands and operators; strings
// are kept whole (TJ array brackets are dropped).
func govPDFTokens(b []byte) []string {
	const delim = " \n\r\t\f()<>[]{}/%"
	var out []string
	i := 0
	for i < len(b) && len(out) < 400000 {
		c := b[i]
		switch {
		case c == ' ' || c == '\n' || c == '\r' || c == '\t' || c == '\f' || c == 0:
			i++
		case c == '%':
			for i < len(b) && b[i] != '\n' && b[i] != '\r' {
				i++
			}
		case c == '(':
			depth, j := 0, i
			for j < len(b) {
				if b[j] == '\\' {
					j += 2
					continue
				}
				if b[j] == '(' {
					depth++
				} else if b[j] == ')' {
					depth--
					if depth == 0 {
						break
					}
				}
				j++
			}
			j = min(j, len(b)-1)
			out = append(out, string(b[i:j+1]))
			i = j + 1
		case c == '<' && i+1 < len(b) && b[i+1] != '<':
			j := bytes.IndexByte(b[i:], '>')
			if j < 0 {
				return out
			}
			out = append(out, string(b[i:i+j+1]))
			i += j + 1
		case c == '[' || c == ']' || c == '<' || c == '>' || c == '{' || c == '}':
			i++
		default:
			j := i + 1
			for j < len(b) && !strings.ContainsRune(delim, rune(b[j])) {
				j++
			}
			out = append(out, string(b[i:j]))
			i = j
		}
	}
	return out
}

func govPDFString(s string) string {
	if strings.HasPrefix(s, "<") {
		h := strings.Map(func(r rune) rune {
			if strings.ContainsRune("0123456789abcdefABCDEF", r) {
				return r
			}
			return -1
		}, s)
		if len(h)%2 == 1 {
			h += "0"
		}
		var b []byte
		for i := 0; i+1 < len(h); i += 2 {
			v, _ := strconv.ParseUint(h[i:i+2], 16, 8)
			b = append(b, byte(v))
		}
		return govLatin1(b)
	}
	s = strings.TrimSuffix(strings.TrimPrefix(s, "("), ")")
	var b []byte
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c != '\\' || i+1 >= len(s) {
			b = append(b, c)
			continue
		}
		i++
		switch s[i] {
		case 'n':
			b = append(b, '\n')
		case 'r':
			b = append(b, '\r')
		case 't':
			b = append(b, '\t')
		case 'b', 'f':
		case '(', ')', '\\':
			b = append(b, s[i])
		default:
			if s[i] >= '0' && s[i] <= '7' {
				j := i
				for j < len(s) && j < i+3 && s[j] >= '0' && s[j] <= '7' {
					j++
				}
				v, _ := strconv.ParseUint(s[i:j], 8, 8)
				b = append(b, byte(v))
				i = j - 1
			}
		}
	}
	return govLatin1(b)
}

func govLatin1(b []byte) string {
	if utf8.Valid(b) {
		return string(b)
	}
	rs := make([]rune, len(b))
	for i, c := range b {
		rs[i] = rune(c)
	}
	return string(rs)
}

// govReadImportBook reads any accepted upload into the importable shape.
func govReadImportBook(ctx context.Context, kind string, data []byte) (*xlsxBook, error) {
	switch kind {
	case "docx":
		return readDOCXTables(data)
	case "html":
		return readHTMLTables(data)
	case "pdf":
		return readPDFTable(ctx, data)
	}
	return readXLSX(data)
}
