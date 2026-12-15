package platform

// Bundle index and root files (Pratik, 15 Dec 2026, refined 13:48 IST). At the
// zip root, next to the month folders, the zip carries 00_Index.xlsx and 00_Index.pdf (one row per bundle item,
// including failed, blocked and not-applicable ones), 00_README.txt and, only
// when the bundle asks for it, a combined PDF per location and month.

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"

	"interim-registers/workforce"
)

// indexColumns are the columns of 00_Index.xlsx.
var indexColumns = []string{"Month", "State", "Location", "Act", "Contractor", "Form No", "Register name", "Path in zip", "Pages", "Status", "Reason"}

const combinedPDFName = "00_All registers.pdf"

type indexRow struct {
	Month, State, Location, Act, Contractor, FormNo, Register, Path, Status, Reason string
	Pages                                                                           int
	actCode                                                                         string
	key                                                                             formKey
}

// bundleClientName is the client's short display name for a location: the
// entity's common name, else its legal name without Pvt Ltd and the like, else
// the organisation's name. cache is keyed by entity id.
func (s *Server) bundleClientName(orgID string, loc workforce.Location, cache map[string]string) string {
	if n, ok := cache[loc.EntityID]; ok {
		return n
	}
	name := ""
	if loc.EntityID != "" {
		if e, err := s.repo.Entity(orgID, loc.EntityID); err == nil {
			name = clientShortName(e.CommonName, e.Name)
		}
	}
	if name == "" {
		if org, err := s.repo.Org(orgID); err == nil {
			name = clientShortName("", org.Name)
		}
	}
	if name == "" {
		name = "Client"
	}
	cache[loc.EntityID] = name
	return name
}

// bundleZipFileName names the download. The client is the one client of the
// bundle's items, else the organisation.
func (s *Server) bundleZipFileName(b Bundle) string {
	client := ""
	multi := false
	tokens := map[string]string{}
	for _, it := range b.Items {
		if client == "" {
			client = it.Client
		} else if it.Client != client {
			multi = true
		}
		tokens[it.ActCode] = actZipToken(it.ActCode, it.ActName)
	}
	if multi || client == "" {
		client = "Client"
		if org, err := s.repo.Org(b.OrgID); err == nil {
			client = clientShortName("", org.Name)
		}
	}
	return bundleZipName(client, tokens, b.Request.PeriodFrom, b.Request.PeriodTo, b.ID)
}

// bundleDownloadName is the zip's file name; a bundle prepared before the
// layout change keeps records-bundle-<id>.zip.
func bundleDownloadName(b Bundle) string {
	if b.ZipName != "" {
		return b.ZipName
	}
	return "records-bundle-" + b.ID + ".zip"
}

func actRankOf(code string) int {
	if r, ok := zipActRank[strings.ToLower(code)]; ok {
		return r
	}
	return 4
}

// bundleIndexRows lists every item of the bundle (done, failed, blocked,
// queued) and every combination that was not rendered, sorted by month, state,
// location, Act (Wages, SS, OSH, IR first), contractor and statutory order.
func (s *Server) bundleIndexRows(b Bundle) []indexRow {
	var rows []indexRow
	for _, it := range b.Items {
		r := indexRow{Month: monthFolder(it.Period), State: it.State, Location: it.LocationName, Act: valueOr(it.ActName, actFolderName(it.ActCode, "")),
			Contractor: it.Contractor, FormNo: it.FormCode, Register: it.Title, Status: quickIndexStatus(it), Reason: it.Blocked,
			actCode: it.ActCode, key: parseFormKey(it.FormCode, it.Title)}
		if r.Reason == "" {
			r.Reason = it.Error
		}
		if it.Status == "done" {
			r.Path, r.Pages = it.PDFPath, it.Pages
		}
		rows = append(rows, r)
	}
	for _, sk := range b.Skipped {
		r := indexRow{Month: monthFolder(sk.Period), Location: s.locationLabel(b.OrgID, sk.LocationID), Contractor: sk.Contractor, Status: sk.State, Reason: sk.Reason, Register: sk.FormatID, Act: "Other registers"}
		if loc, err := s.repo.Location(b.OrgID, sk.LocationID); err == nil {
			r.State = loc.State
		}
		if rv := s.govResolve(b.OrgID, sk.FormatID, sk.Period); rv.OK {
			r.Act, r.actCode = actFolderName(rv.Entry.ActCode, rv.Entry.Act), rv.Entry.ActCode
			r.FormNo, r.Register, r.key = rv.Entry.FormCode, rv.Entry.Title, parseFormKey(rv.Entry.FormCode, rv.Entry.Title)
		}
		rows = append(rows, r)
	}
	sort.SliceStable(rows, func(i, j int) bool {
		a, c := rows[i], rows[j]
		if a.Month != c.Month {
			return a.Month < c.Month
		}
		if a.State != c.State {
			return a.State < c.State
		}
		if a.Location != c.Location {
			return a.Location < c.Location
		}
		if ra, rc := actRankOf(a.actCode), actRankOf(c.actCode); ra != rc {
			return ra < rc
		}
		if a.Act != c.Act {
			return a.Act < c.Act
		}
		if a.Contractor != c.Contractor {
			return a.Contractor < c.Contractor
		}
		if formLess(a.key, c.key) || formLess(c.key, a.key) {
			return formLess(a.key, c.key)
		}
		return a.Status < c.Status
	})
	return rows
}

// ---------- 00_Index.xlsx ----------

func xmlText(s string) string {
	clean := strings.Map(func(r rune) rune {
		if r == 9 || r == 10 || r == 13 || (r >= 0x20 && r != 0xFFFE && r != 0xFFFF && !(r >= 0xD800 && r <= 0xDFFF)) {
			return r
		}
		return -1
	}, s)
	var b bytes.Buffer
	_ = xml.EscapeText(&b, []byte(clean))
	return b.String()
}

func xlsxCol(i int) string { return string(rune('A' + i)) }

// indexXLSX writes the index as a workbook: a frozen, bold header row and an
// autofilter over all columns. Cells are text (inline strings), never formulas.
func indexXLSX(rows []indexRow) ([]byte, error) {
	var sh strings.Builder
	sh.WriteString("<?xml version=\"1.0\" encoding=\"UTF-8\" standalone=\"yes\"?>")
	sh.WriteString("<worksheet xmlns=\"http://schemas.openxmlformats.org/spreadsheetml/2006/main\">")
	sh.WriteString("<sheetViews><sheetView workbookViewId=\"0\"><pane ySplit=\"1\" topLeftCell=\"A2\" activePane=\"bottomLeft\" state=\"frozen\"/><selection pane=\"bottomLeft\" activeCell=\"A2\" sqref=\"A2\"/></sheetView></sheetViews>")
	sh.WriteString("<cols>")
	widths := []int{10, 18, 28, 26, 24, 14, 50, 90, 8, 14, 60}
	for i, w := range widths {
		fmt.Fprintf(&sh, "<col min=\"%d\" max=\"%d\" width=\"%d\" customWidth=\"1\"/>", i+1, i+1, w)
	}
	sh.WriteString("</cols><sheetData>")
	str := func(col, row int, v string, style int) {
		fmt.Fprintf(&sh, "<c r=\"%s%d\" t=\"inlineStr\" s=\"%d\"><is><t xml:space=\"preserve\">%s</t></is></c>", xlsxCol(col), row, style, xmlText(v))
	}
	sh.WriteString("<row r=\"1\">")
	for i, h := range indexColumns {
		str(i, 1, h, 1)
	}
	sh.WriteString("</row>")
	for n, r := range rows {
		rn := n + 2
		fmt.Fprintf(&sh, "<row r=\"%d\">", rn)
		vals := []string{r.Month, r.State, r.Location, r.Act, r.Contractor, r.FormNo, r.Register, r.Path}
		for i, v := range vals {
			str(i, rn, v, 0)
		}
		if r.Path != "" {
			fmt.Fprintf(&sh, "<c r=\"I%d\" s=\"0\"><v>%d</v></c>", rn, r.Pages)
		}
		str(9, rn, r.Status, 0)
		str(10, rn, r.Reason, 0)
		sh.WriteString("</row>")
	}
	sh.WriteString("</sheetData>")
	fmt.Fprintf(&sh, "<autoFilter ref=\"A1:%s%d\"/>", xlsxCol(len(indexColumns)-1), len(rows)+1)
	sh.WriteString("</worksheet>")
	files := []struct{ name, data string }{
		{"[Content_Types].xml", "<?xml version=\"1.0\" encoding=\"UTF-8\" standalone=\"yes\"?><Types xmlns=\"http://schemas.openxmlformats.org/package/2006/content-types\"><Default Extension=\"rels\" ContentType=\"application/vnd.openxmlformats-package.relationships+xml\"/><Default Extension=\"xml\" ContentType=\"application/xml\"/><Override PartName=\"/xl/workbook.xml\" ContentType=\"application/vnd.openxmlformats-officedocument.spreadsheetml.sheet.main+xml\"/><Override PartName=\"/xl/worksheets/sheet1.xml\" ContentType=\"application/vnd.openxmlformats-officedocument.spreadsheetml.worksheet+xml\"/><Override PartName=\"/xl/styles.xml\" ContentType=\"application/vnd.openxmlformats-officedocument.spreadsheetml.styles+xml\"/></Types>"},
		{"_rels/.rels", "<?xml version=\"1.0\" encoding=\"UTF-8\" standalone=\"yes\"?><Relationships xmlns=\"http://schemas.openxmlformats.org/package/2006/relationships\"><Relationship Id=\"rId1\" Type=\"http://schemas.openxmlformats.org/officeDocument/2006/relationships/officeDocument\" Target=\"xl/workbook.xml\"/></Relationships>"},
		{"xl/workbook.xml", "<?xml version=\"1.0\" encoding=\"UTF-8\" standalone=\"yes\"?><workbook xmlns=\"http://schemas.openxmlformats.org/spreadsheetml/2006/main\" xmlns:r=\"http://schemas.openxmlformats.org/officeDocument/2006/relationships\"><sheets><sheet name=\"Index\" sheetId=\"1\" r:id=\"rId1\"/></sheets><definedNames><definedName name=\"_xlnm._FilterDatabase\" localSheetId=\"0\" hidden=\"1\">Index!$A$1:$" + xlsxCol(len(indexColumns)-1) + "$" + strconv.Itoa(len(rows)+1) + "</definedName></definedNames></workbook>"},
		{"xl/_rels/workbook.xml.rels", "<?xml version=\"1.0\" encoding=\"UTF-8\" standalone=\"yes\"?><Relationships xmlns=\"http://schemas.openxmlformats.org/package/2006/relationships\"><Relationship Id=\"rId1\" Type=\"http://schemas.openxmlformats.org/officeDocument/2006/relationships/worksheet\" Target=\"worksheets/sheet1.xml\"/><Relationship Id=\"rId2\" Type=\"http://schemas.openxmlformats.org/officeDocument/2006/relationships/styles\" Target=\"styles.xml\"/></Relationships>"},
		{"xl/styles.xml", "<?xml version=\"1.0\" encoding=\"UTF-8\" standalone=\"yes\"?><styleSheet xmlns=\"http://schemas.openxmlformats.org/spreadsheetml/2006/main\"><fonts count=\"2\"><font><sz val=\"11\"/><name val=\"Calibri\"/></font><font><b/><sz val=\"11\"/><name val=\"Calibri\"/></font></fonts><fills count=\"2\"><fill><patternFill patternType=\"none\"/></fill><fill><patternFill patternType=\"gray125\"/></fill></fills><borders count=\"1\"><border><left/><right/><top/><bottom/><diagonal/></border></borders><cellStyleXfs count=\"1\"><xf numFmtId=\"0\" fontId=\"0\" fillId=\"0\" borderId=\"0\"/></cellStyleXfs><cellXfs count=\"2\"><xf numFmtId=\"0\" fontId=\"0\" fillId=\"0\" borderId=\"0\" xfId=\"0\"/><xf numFmtId=\"0\" fontId=\"1\" fillId=\"0\" borderId=\"0\" xfId=\"0\" applyFont=\"1\"/></cellXfs><cellStyles count=\"1\"><cellStyle name=\"Normal\" xfId=\"0\" builtinId=\"0\"/></cellStyles></styleSheet>"},
		{"xl/worksheets/sheet1.xml", sh.String()},
	}
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for _, f := range files {
		w, err := zw.CreateHeader(&zip.FileHeader{Name: f.name, Method: zip.Deflate})
		if err != nil {
			return nil, err
		}
		if _, err := w.Write([]byte(f.data)); err != nil {
			return nil, err
		}
	}
	if err := zw.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// ---------- 00_Index.pdf ----------

type pdfLine struct {
	text   string
	size   float64
	bold   bool
	indent float64
}

// indexPDFLines is the index grouped by Month, then State, then Location.
func indexPDFLines(title string, rows []indexRow) []pdfLine {
	lines := []pdfLine{{title, 13, true, 0}, {fmt.Sprintf("%d item(s). Grouped by month, state and location.", len(rows)), 8, false, 0}, {"", 8, false, 0}}
	var month, state, loc string
	started := false
	for _, r := range rows {
		if !started || r.Month != month {
			lines = append(lines, pdfLine{"", 6, false, 0}, pdfLine{"Month " + r.Month, 11, true, 0})
			month, state, loc = r.Month, "", ""
			started = true
		}
		if r.State != state {
			lines = append(lines, pdfLine{valueOr(r.State, "No state"), 9.5, true, 10})
			state, loc = r.State, ""
		}
		if r.Location != loc {
			lines = append(lines, pdfLine{r.Location, 9, true, 20})
			loc = r.Location
		}
		head := r.Act
		if r.Contractor != "" {
			head += " / Contractor - " + r.Contractor
		}
		pages := ""
		if r.Path != "" {
			pages = fmt.Sprintf("%d page(s)", r.Pages)
		}
		line := head + " | " + strings.TrimSpace(r.FormNo+" "+r.Register) + " | " + r.Status
		if pages != "" {
			line += " | " + pages
		}
		lines = append(lines, pdfLine{line, 7.5, false, 30})
		if r.Path != "" {
			lines = append(lines, pdfLine{"Path: " + r.Path, 6.5, false, 38})
		}
		if r.Reason != "" {
			lines = append(lines, pdfLine{"Reason: " + r.Reason, 6.5, false, 38})
		}
	}
	return lines
}

// winAnsi maps a rune to its WinAnsi code, or '?' when the standard PDF
// fonts cannot show it.
func winAnsi(r rune) byte {
	switch r {
	case 0x2013:
		return 0x96
	case 0x2014:
		return 0x97
	case 0x2018:
		return 0x91
	case 0x2019:
		return 0x92
	case 0x201C:
		return 0x93
	case 0x201D:
		return 0x94
	case 0x2022:
		return 0x95
	case 0x20B9:
		return 'R'
	}
	if r == '\t' {
		return ' '
	}
	if r >= 0x20 && r < 0x7f || r >= 0xA0 && r <= 0xFF {
		return byte(r)
	}
	return '?'
}

func pdfString(s string) string {
	bs := string(rune(92))
	var b strings.Builder
	b.WriteByte('(')
	for _, r := range s {
		c := winAnsi(r)
		switch {
		case c == '(' || c == ')' || c == 92:
			b.WriteString(bs + string(rune(c)))
		case c < 0x20 || c > 0x7e:
			fmt.Fprintf(&b, "%s%03o", bs, c)
		default:
			b.WriteByte(c)
		}
	}
	b.WriteByte(')')
	return b.String()
}

func wrapText(s string, max int) []string {
	if utf8.RuneCountInString(s) <= max || max < 10 {
		return []string{s}
	}
	var out []string
	cur := ""
	for _, w := range strings.Fields(s) {
		for utf8.RuneCountInString(w) > max { // a long unbroken word (a path)
			if cur != "" {
				out = append(out, cur)
				cur = ""
			}
			rs := []rune(w)
			out = append(out, string(rs[:max]))
			w = string(rs[max:])
		}
		switch {
		case cur == "":
			cur = w
		case utf8.RuneCountInString(cur)+1+utf8.RuneCountInString(w) <= max:
			cur += " " + w
		default:
			out = append(out, cur)
			cur = w
		}
	}
	if cur != "" {
		out = append(out, cur)
	}
	return out
}

// indexPDF writes the index as a text PDF (A4 landscape, standard Helvetica,
// no compression) with no dependency on Chromium or a PDF library. Characters
// the standard fonts cannot show print as '?'; the workbook keeps the exact text.
func indexPDF(title string, rows []indexRow) []byte {
	const pw, ph, mx, my = 841.89, 595.28, 30.0, 34.0
	type placed struct {
		text   string
		size   float64
		bold   bool
		x, y   float64
		isGap  bool
		pageNo int
	}
	var pages [][]placed
	y := ph - my
	cur := []placed{}
	for _, ln := range indexPDFLines(title, rows) {
		step := ln.size * 1.3
		maxChars := int((pw - 2*mx - ln.indent) / (ln.size * 0.56))
		parts := wrapText(ln.text, maxChars)
		for pi, part := range parts {
			if y-step < my+10 {
				pages = append(pages, cur)
				cur, y = []placed{}, ph-my
			}
			y -= step
			x := mx + ln.indent
			if pi > 0 {
				x += 8
			}
			if part != "" {
				cur = append(cur, placed{text: part, size: ln.size, bold: ln.bold, x: x, y: y})
			}
		}
	}
	pages = append(pages, cur)
	var out bytes.Buffer
	offsets := []int{}
	obj := func(n int, body string) {
		for len(offsets) < n {
			offsets = append(offsets, 0)
		}
		offsets[n-1] = out.Len()
		fmt.Fprintf(&out, "%d 0 obj\n%s\nendobj\n", n, body)
	}
	out.WriteString("%PDF-1.4\n")
	nPages := len(pages)
	kids := make([]string, nPages)
	for i := range pages {
		kids[i] = fmt.Sprintf("%d 0 R", 5+2*i)
	}
	obj(1, "<< /Type /Catalog /Pages 2 0 R >>")
	obj(2, fmt.Sprintf("<< /Type /Pages /Kids [%s] /Count %d >>", strings.Join(kids, " "), nPages))
	obj(3, "<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica /Encoding /WinAnsiEncoding >>")
	obj(4, "<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica-Bold /Encoding /WinAnsiEncoding >>")
	for i, pg := range pages {
		var c strings.Builder
		for _, p := range pg {
			f := "F1"
			if p.bold {
				f = "F2"
			}
			fmt.Fprintf(&c, "BT /%s %.1f Tf %.2f %.2f Td %s Tj ET\n", f, p.size, p.x, p.y, pdfString(p.text))
		}
		fmt.Fprintf(&c, "BT /F1 7 Tf %.2f 18 Td %s Tj ET\n", mx, pdfString(fmt.Sprintf("Page %d of %d", i+1, nPages)))
		obj(5+2*i, fmt.Sprintf("<< /Type /Page /Parent 2 0 R /MediaBox [0 0 %.2f %.2f] /Resources << /Font << /F1 3 0 R /F2 4 0 R >> >> /Contents %d 0 R >>", pw, ph, 6+2*i))
		obj(6+2*i, fmt.Sprintf("<< /Length %d >>\nstream\n%sendstream", c.Len(), c.String()))
	}
	xref := out.Len()
	fmt.Fprintf(&out, "xref\n0 %d\n0000000000 65535 f \n", len(offsets)+1)
	for _, o := range offsets {
		fmt.Fprintf(&out, "%010d 00000 n \n", o)
	}
	fmt.Fprintf(&out, "trailer\n<< /Size %d /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n", len(offsets)+1, xref)
	return out.Bytes()
}

// ---------- combined location PDF (optional) ----------

// errNoPDFMerge is returned when no PDF merge tool is installed.
var errNoPDFMerge = fmt.Errorf("pdfunite is not installed")

// mergePDFs joins register PDFs with pdfunite (poppler). There is no PDF
// library in this build; when the tool is missing the caller says so.
func mergePDFs(parts [][]byte) ([]byte, error) {
	if len(parts) == 1 {
		return parts[0], nil
	}
	tool, err := exec.LookPath("pdfunite")
	if err != nil {
		return nil, errNoPDFMerge
	}
	dir, err := os.MkdirTemp("", "records-combine-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir)
	args := []string{}
	for i, p := range parts {
		f := filepath.Join(dir, fmt.Sprintf("p%05d.pdf", i))
		if err := os.WriteFile(f, p, 0o600); err != nil {
			return nil, err
		}
		args = append(args, f)
	}
	outFile := filepath.Join(dir, "all.pdf")
	args = append(args, outFile)
	if msg, err := exec.Command(tool, args...).CombinedOutput(); err != nil {
		return nil, fmt.Errorf("pdfunite: %v: %s", err, truncate(strings.Join(strings.Fields(string(msg)), " "), 120))
	}
	return os.ReadFile(outFile)
}

// locationDirOf is the Month/State/Location part of an item path.
func locationDirOf(p string) string {
	parts := strings.Split(p, "/")
	if len(parts) < 5 {
		return ""
	}
	return strings.Join(parts[:3], "/")
}

// addBundleRootFiles writes, at the zip root: 00_Index.xlsx, 00_Index.pdf and
// 00_README.txt, and (only when asked) a combined PDF per location and month.
func (s *Server) addBundleRootFiles(b Bundle, advisoryIncluded bool, pdfs map[int][]byte, add func(string, []byte) error) error {
	var notes []string
	if b.Request.CombinedLocationPDF {
		groups := map[string][]BundleItem{}
		var order []string
		for _, it := range b.Items {
			if it.Status != "done" {
				continue
			}
			d := locationDirOf(it.PDFPath)
			if d == "" {
				continue
			}
			if _, ok := groups[d]; !ok {
				order = append(order, d)
			}
			groups[d] = append(groups[d], it)
		}
		sort.Strings(order)
		built, failed := 0, 0
		var lastErr error
		for _, d := range order {
			items := groups[d]
			sort.SliceStable(items, func(i, j int) bool {
				if ri, rj := actRankOf(items[i].ActCode), actRankOf(items[j].ActCode); ri != rj {
					return ri < rj
				}
				return items[i].PDFPath < items[j].PDFPath
			})
			parts := make([][]byte, 0, len(items))
			for _, it := range items {
				parts = append(parts, pdfs[it.N])
			}
			data, err := mergePDFs(parts)
			if err != nil {
				failed++
				lastErr = err
				continue
			}
			if err := add(d+"/"+combinedPDFName, data); err != nil {
				return err
			}
			built++
		}
		switch {
		case failed > 0:
			notes = append(notes, fmt.Sprintf("Combined location PDF was requested but %d of %d could not be built (%v). The individual register PDFs are all in the archive.", failed, built+failed, lastErr))
		case built > 0:
			notes = append(notes, fmt.Sprintf("Combined location PDF: %d file(s) named %q, one per location and month, registers in the order Wages, Social Security, OSH, IR, then other Acts.", built, combinedPDFName))
		}
	}
	rows := s.bundleIndexRows(b)
	x, err := indexXLSX(rows)
	if err != nil {
		return err
	}
	if err := add("00_Index.xlsx", x); err != nil {
		return err
	}
	title := "Register index - " + bundlePeriodText(b.Request.PeriodFrom, b.Request.PeriodTo) + " - " + b.ID
	if err := add("00_Index.pdf", indexPDF(title, rows)); err != nil {
		return err
	}
	return add("00_README.txt", []byte(s.bundleReadme(b, advisoryIncluded, notes...)))
}
