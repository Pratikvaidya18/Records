package notices

import (
	"errors"
	"fmt"
	"math"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// Values are the merge values of one location: Fields holds printable
// scalar values by MERGEFIELD name; Lists the table rows by list key (the
// "est" list is the establishment itself, one row).
type Values struct {
	Fields map[string]string
	Lists  map[string][]map[string]string
}

// FillReport describes one merge.
type FillReport struct {
	Fields    []string       `json:"fields"`       // MERGEFIELD names in the template
	Blank     []string       `json:"blank_fields"` // fields printed blank (rows without data excluded)
	RowsAdded map[string]int `json:"rows_added,omitempty"`
}

// BlankLine is printed for a blank value inside running text (README: blank
// cells print as blank lines, never as placeholder text). A blank value that
// is the whole paragraph (a table cell) prints nothing.
const BlankLine = "____________________"

const maxRows = maxListRows

var listFieldRe = regexp.MustCompile(`^([a-z_]+?)_([0-9]+)_([a-z0-9_]+)$`)

// listField parses wage_rates_3_category → (wage_rates, 3, category).
func listField(name string) (src string, n int, col string, ok bool) {
	m := listFieldRe.FindStringSubmatch(name)
	if m == nil {
		return "", 0, "", false
	}
	if _, known := listSpec(m[1]); !known && m[1] != "est" {
		return "", 0, "", false
	}
	n, err := strconv.Atoi(m[2])
	if err != nil || n < 1 {
		return "", 0, "", false
	}
	return m[1], n, m[3], true
}

func (v Values) rows(src string) []map[string]string {
	if src == "est" {
		return []map[string]string{v.Fields}
	}
	return v.Lists[src]
}

func (v Values) lookup(name string) (string, bool) {
	if src, n, col, ok := listField(name); ok {
		rows := v.rows(src)
		if n > len(rows) {
			return "", true
		}
		val := rows[n-1][col]
		if src != "est" && isDateCol(src, col) {
			val = PrintDate(val)
		}
		return val, true
	}
	val, ok := v.Fields[name]
	return val, ok
}

func isDateCol(src, col string) bool {
	if l, ok := listSpec(src); ok {
		for _, c := range l.Columns {
			if c.Key == col {
				return c.Kind == "date"
			}
		}
	}
	return false
}

// rowIsData reports whether a list field addresses a row that has data.
func (v Values) rowIsData(name string) bool {
	if src, n, _, ok := listField(name); ok {
		return n <= len(v.rows(src))
	}
	return true
}

// Fill merges a mail-merge template: MERGEFIELD simple and complex fields in
// the document body, headers and footers are replaced by XML-escaped values;
// fixed table rows beyond the data become blank lines (their serial number is
// cleared) and rows are added when the data has more rows than the template.
// footerLine, when not empty, is added as the last footer paragraph.
func Fill(tpl []byte, vals Values, footerLine string) ([]byte, FillReport, error) {
	return fill(tpl, vals, footerLine, 0)
}

// posterMinRows is how many rows a list table keeps on an A3 poster when the
// data is shorter (the pack's own A3 posters print 4 fill-in rows).
const posterMinRows = 4

// FillPoster fills a template for the A3 wall poster: as Fill, but blank
// list rows beyond max(data rows, 4) are left out so the poster keeps the
// pack's one-page layout; then the page is turned into A3 (Poster).
func FillPoster(tpl []byte, vals Values, footerLine string) ([]byte, error) {
	return fillPosterAt(tpl, vals, footerLine, PosterTypeScale)
}

func fillPosterAt(tpl []byte, vals Values, footerLine string, typeScale float64) ([]byte, error) {
	out, _, err := fill(tpl, vals, footerLine, posterMinRows)
	if err != nil {
		return nil, err
	}
	return posterAt(out, typeScale)
}

// PosterTypeScale is the pack's A3 type scale (tools/render_prod.py); a
// poster whose filled text runs onto a second page is re-set at
// PosterFitScale so that it stays one page like the pack's blank posters.
const (
	PosterTypeScale = 1.38
	PosterFitScale  = 1.24
)

func fill(tpl []byte, vals Values, footerLine string, trimTo int) ([]byte, FillReport, error) {
	parts, order, err := readZip(tpl)
	if err != nil {
		return nil, FillReport{}, err
	}
	rep := FillReport{RowsAdded: map[string]int{}}
	used, blank := map[string]bool{}, map[string]bool{}
	var names []string
	for n := range parts {
		if n == "word/document.xml" || (strings.HasPrefix(n, "word/header") || strings.HasPrefix(n, "word/footer")) && strings.HasSuffix(n, ".xml") {
			names = append(names, n)
		}
	}
	sort.Strings(names)
	for _, n := range names {
		s := string(parts[n])
		s, added := expandTables(s, vals, trimTo)
		for k, c := range added {
			rep.RowsAdded[k] += c
		}
		s, err = replaceFields(s, vals, used, blank)
		if err != nil {
			return nil, rep, fmt.Errorf("%s: %w", n, err)
		}
		if strings.HasPrefix(n, "word/footer") {
			s = dropOriginLabelSegments(dropSourceParagraphs(s))
			s = footerCalendarYear(s, vals.Fields["calendar_year"])
		}
		if footerLine != "" && strings.HasPrefix(n, "word/footer") {
			s = addFooterLine(s, footerLine)
		}
		if err := checkResolved(s); err != nil {
			return nil, rep, fmt.Errorf("%s: %w", n, err)
		}
		parts[n] = []byte(s)
	}
	for k := range used {
		rep.Fields = append(rep.Fields, k)
	}
	for k := range blank {
		rep.Blank = append(rep.Blank, k)
	}
	sort.Strings(rep.Fields)
	sort.Strings(rep.Blank)
	if len(rep.RowsAdded) == 0 {
		rep.RowsAdded = nil
	}
	out, err := writeZip(parts, order)
	return out, rep, err
}

var leftoverMarker = regexp.MustCompile(`«[A-Za-z0-9_]+»`)

func checkResolved(s string) error {
	for _, m := range instrAttrRe.FindAllStringSubmatch(s, -1) {
		if _, ok := mergeFieldName(xmlUnescape(m[1])); ok {
			return errors.New("unresolved MERGEFIELD after merge")
		}
	}
	for _, m := range instrTextRe.FindAllStringSubmatch(s, -1) {
		if strings.Contains(strings.ToUpper(m[1]), "MERGEFIELD") {
			return errors.New("unresolved complex MERGEFIELD after merge")
		}
	}
	if m := leftoverMarker.FindString(s); m != "" {
		return fmt.Errorf("placeholder %s left after merge", m)
	}
	return nil
}

// ---------- element spans ----------

// spans returns the [start, end) offsets of the top-level elements named tag
// (e.g. "w:tr"), counting nested elements of the same name.
func spans(s, tag string) [][2]int {
	open, closeTag := "<"+tag, "</"+tag+">"
	var out [][2]int
	depth, start := 0, 0
	for i := 0; i < len(s); {
		j := strings.IndexByte(s[i:], '<')
		if j < 0 {
			break
		}
		i += j
		switch {
		case strings.HasPrefix(s[i:], closeTag):
			if depth > 0 {
				depth--
				if depth == 0 {
					out = append(out, [2]int{start, i + len(closeTag)})
				}
			}
			i += len(closeTag)
		case strings.HasPrefix(s[i:], open) && len(s) > i+len(open) && strings.IndexByte(" >/", s[i+len(open)]) >= 0:
			end := strings.IndexByte(s[i:], '>')
			if end < 0 {
				return out
			}
			selfClosing := s[i+end-1] == '/'
			if !selfClosing {
				if depth == 0 {
					start = i
				}
				depth++
			}
			i += end + 1
		default:
			i++
		}
	}
	return out
}

func fieldNamesIn(s string) []string {
	var out []string
	for _, m := range instrAttrRe.FindAllStringSubmatch(s, -1) {
		if n, ok := mergeFieldName(xmlUnescape(m[1])); ok {
			out = append(out, n)
		}
	}
	for _, m := range instrTextRe.FindAllStringSubmatch(s, -1) {
		if n, ok := mergeFieldName(xmlUnescape(m[1])); ok {
			out = append(out, n)
		}
	}
	return out
}

// rowList returns the list and row number a table row is bound to.
func rowList(row string) (string, int, bool) {
	src, n := "", 0
	for _, f := range fieldNamesIn(row) {
		s, k, _, ok := listField(f)
		if !ok {
			continue
		}
		if src != "" && (s != src || k != n) {
			return "", 0, false // mixed row: leave as is
		}
		src, n = s, k
	}
	return src, n, src != ""
}

var serialTextRe = regexp.MustCompile(`(<w:t(?:\s[^>]*)?>)\s*([0-9]+)\s*(</w:t>)`)

// setSerial replaces the row's static serial number (the first text equal to
// from) with to ("" clears it).
func setSerial(row string, from int, to string) string {
	done := false
	return serialTextRe.ReplaceAllStringFunc(row, func(m string) string {
		if done {
			return m
		}
		sm := serialTextRe.FindStringSubmatch(m)
		if sm[2] != strconv.Itoa(from) {
			return m
		}
		done = true
		return sm[1] + to + sm[3]
	})
}

// expandTables clears the serial number of rows beyond the data and clones
// the last row of a list when the data has more rows than the template.
func expandTables(s string, vals Values, trimTo int) (string, map[string]int) {
	added := map[string]int{}
	var b strings.Builder
	last := 0
	for _, tbl := range spans(s, "w:tbl") {
		t := s[tbl[0]:tbl[1]]
		rows := spans(t, "w:tr")
		maxRow := map[string]int{} // src → index of the row with the highest n
		maxN := map[string]int{}
		for i, r := range rows {
			if src, n, ok := rowList(t[r[0]:r[1]]); ok && n >= maxN[src] {
				maxN[src], maxRow[src] = n, i
			}
		}
		var tb strings.Builder
		prev := 0
		for i, r := range rows {
			row := t[r[0]:r[1]]
			tb.WriteString(t[prev:r[0]])
			prev = r[1]
			src, n, ok := rowList(row)
			if ok && n > len(vals.rows(src)) {
				if trimTo > 0 && n > trimTo {
					continue // poster: blank row beyond the minimum is left out
				}
				row = setSerial(row, n, "")
			}
			tb.WriteString(row)
			if ok && maxRow[src] == i && n == maxN[src] {
				have := len(vals.rows(src))
				if have > maxRows {
					have = maxRows
				}
				for k := n + 1; k <= have; k++ {
					clone := strings.ReplaceAll(row, src+"_"+strconv.Itoa(n)+"_", src+"_"+strconv.Itoa(k)+"_")
					clone = setSerial(clone, n, strconv.Itoa(k))
					tb.WriteString(clone)
					added[src]++
				}
			}
		}
		tb.WriteString(t[prev:])
		b.WriteString(s[last:tbl[0]])
		b.WriteString(tb.String())
		last = tbl[1]
	}
	b.WriteString(s[last:])
	return b.String(), added
}

// ---------- field replacement ----------

var (
	fldSimpleRe = regexp.MustCompile(`(?s)<w:fldSimple\b([^>]*?)(?:/>|>(.*?)</w:fldSimple>)`)
	runRe       = regexp.MustCompile(`(?s)<w:r(?:\s[^>]*)?>.*?</w:r>`)
	rPrRe       = regexp.MustCompile(`(?s)<w:rPr>.*?</w:rPr>`)
	textRe      = regexp.MustCompile(`(?s)<w:t(?:\s[^>]*)?>(.*?)</w:t>`)
	fldCharRe   = regexp.MustCompile(`w:fldCharType="(begin|separate|end)"`)
)

type pendingField struct {
	name, rPr string
}

const sentinel = "\x00F"

func replaceFields(s string, vals Values, used, blank map[string]bool) (string, error) {
	var b strings.Builder
	last := 0
	for _, sp := range spans(s, "w:p") {
		b.WriteString(s[last:sp[0]])
		p, err := mergeParagraph(s[sp[0]:sp[1]], vals, used, blank)
		if err != nil {
			return "", err
		}
		b.WriteString(p)
		last = sp[1]
	}
	b.WriteString(s[last:])
	return b.String(), nil
}

func mergeParagraph(p string, vals Values, used, blank map[string]bool) (string, error) {
	if !strings.Contains(p, "fldSimple") && !strings.Contains(p, "fldChar") {
		return p, nil
	}
	var fields []pendingField
	mark := func(f pendingField) string {
		fields = append(fields, f)
		return sentinel + strconv.Itoa(len(fields)-1) + "\x00"
	}
	// simple fields
	p = fldSimpleRe.ReplaceAllStringFunc(p, func(m string) string {
		sm := fldSimpleRe.FindStringSubmatch(m)
		ia := instrAttrRe.FindStringSubmatch(sm[1])
		if ia == nil {
			return m
		}
		name, ok := mergeFieldName(xmlUnescape(ia[1]))
		if !ok {
			return m // not a MERGEFIELD: left untouched
		}
		return mark(pendingField{name: name, rPr: rPrRe.FindString(sm[2])})
	})
	// complex fields: begin … instrText … separate … result … end
	if strings.Contains(p, "fldChar") {
		runs := runRe.FindAllStringIndex(p, -1)
		type span struct{ from, to int }
		var repl []struct {
			sp span
			f  pendingField
		}
		state, depth := 0, 0
		var cur span
		var instr strings.Builder
		var rPr string
		for _, r := range runs {
			run := p[r[0]:r[1]]
			fc := fldCharRe.FindStringSubmatch(run)
			switch {
			case fc != nil && fc[1] == "begin":
				if state != 0 {
					depth++
					if depth > 0 {
						return "", errors.New("nested fields are not supported")
					}
				}
				state, cur, rPr = 1, span{r[0], r[1]}, rPrRe.FindString(run)
				instr.Reset()
			case fc != nil && fc[1] == "separate" && state == 1:
				state = 2
			case fc != nil && fc[1] == "end" && state > 0:
				cur.to = r[1]
				name, ok := mergeFieldName(instr.String())
				if ok {
					repl = append(repl, struct {
						sp span
						f  pendingField
					}{cur, pendingField{name: name, rPr: rPr}})
				}
				state = 0
			case state == 1:
				for _, m := range instrTextRe.FindAllStringSubmatch(run, -1) {
					instr.WriteString(xmlUnescape(m[1]))
				}
			case state == 2:
				if r := rPrRe.FindString(run); r != "" && rPr == "" {
					rPr = r
				}
			}
		}
		if state != 0 {
			return "", errors.New("a field spans paragraphs; not supported")
		}
		for i := len(repl) - 1; i >= 0; i-- {
			x := repl[i]
			p = p[:x.sp.from] + mark(x.f) + p[x.sp.to:]
		}
	}
	if len(fields) == 0 {
		return p, nil
	}
	other := ""
	for _, m := range textRe.FindAllStringSubmatch(p, -1) {
		other += xmlUnescape(m[1])
	}
	alone := len(fields) == 1 && strings.TrimSpace(other) == ""
	for i, f := range fields {
		val, known := vals.lookup(f.name)
		used[f.name] = true
		if !known {
			return "", fmt.Errorf("MERGEFIELD %s has no source", f.name)
		}
		if strings.TrimSpace(val) == "" {
			if vals.rowIsData(f.name) {
				blank[f.name] = true
			}
			val = ""
			if !alone {
				val = BlankLine
			}
		}
		p = strings.Replace(p, sentinel+strconv.Itoa(i)+"\x00", valueRun(val, f.rPr), 1)
	}
	return p, nil
}

func valueRun(v, rPr string) string {
	var b strings.Builder
	b.WriteString("<w:r>")
	b.WriteString(rPr)
	for i, ln := range strings.Split(v, "\n") {
		if i > 0 {
			b.WriteString("<w:br/>")
		}
		b.WriteString(`<w:t xml:space="preserve">`)
		b.WriteString(xmlEscape(ln))
		b.WriteString("</w:t>")
	}
	b.WriteString("</w:r>")
	return b.String()
}

// addFooterLine appends a paragraph with the text in the style of the
// footer's last run.
func addFooterLine(s, text string) string {
	i := strings.LastIndex(s, "</w:ftr>")
	if i < 0 {
		return s
	}
	rPr := ""
	if all := rPrRe.FindAllString(s, -1); len(all) > 0 {
		rPr = all[len(all)-1]
	}
	p := `<w:p><w:pPr><w:spacing w:after="0"/></w:pPr>` + valueRun(text, rPr) + `</w:p>`
	return s[:i] + p + s[i:]
}

// ---------- A3 poster ----------

var (
	pgSzRe     = regexp.MustCompile(`<w:pgSz\b[^>]*/>`)
	pgMarRe    = regexp.MustCompile(`<w:pgMar\b[^>]*/>`)
	szRe       = regexp.MustCompile(`(<w:sz(?:Cs)?\s+w:val=")([0-9]+)(")`)
	widthRe    = regexp.MustCompile(`(<w:(?:gridCol|tcW|tblW)\b[^>]*?\bw:w=")([0-9]+)(")`)
	trHeightRe = regexp.MustCompile(`(<w:trHeight\b[^>]*?\bw:val=")([0-9]+)(")`)
	extentRe   = regexp.MustCompile(`(<(?:wp:extent|a:ext)\s+cx=")([0-9]+)("\s+cy=")([0-9]+)(")`)
)

// Poster turns a filled A4 notice into the A3 wall-poster layout of the pack
// (tools/render_prod.py: A3 page, 22 mm margins, type scaled by 1.38).
func Poster(docx []byte) ([]byte, error) { return posterAt(docx, PosterTypeScale) }

func posterAt(docx []byte, typeScale float64) ([]byte, error) {
	parts, order, err := readZip(docx)
	if err != nil {
		return nil, err
	}
	scale := func(re *regexp.Regexp, s string, f float64) string {
		return re.ReplaceAllStringFunc(s, func(m string) string {
			sm := re.FindStringSubmatch(m)
			n, _ := strconv.Atoi(sm[2])
			return sm[1] + strconv.Itoa(int(math.Round(float64(n)*f))) + sm[3]
		})
	}
	const widthScale, pageScale = 253.0 / 178.0, 420.0 / 297.0
	for name, data := range parts {
		if !strings.HasSuffix(name, ".xml") || !strings.HasPrefix(name, "word/") {
			continue
		}
		s := string(data)
		if name == "word/document.xml" {
			s = collapseLastEmptyParagraph(s)
			s = pgSzRe.ReplaceAllString(s, `<w:pgSz w:w="16838" w:h="23811"/>`)
			s = pgMarRe.ReplaceAllString(s, `<w:pgMar w:top="1247" w:right="1247" w:bottom="1701" w:left="1247" w:header="340" w:footer="397" w:gutter="0"/>`)
			s = scale(widthRe, s, widthScale)
			s = scale(trHeightRe, s, typeScale)
		}
		if name == "word/document.xml" || name == "word/styles.xml" || strings.HasPrefix(name, "word/footer") || strings.HasPrefix(name, "word/header") {
			s = scale(szRe, s, typeScale)
		}
		if strings.HasPrefix(name, "word/header") {
			s = extentRe.ReplaceAllStringFunc(s, func(m string) string {
				sm := extentRe.FindStringSubmatch(m)
				cx, _ := strconv.Atoi(sm[2])
				cy, _ := strconv.Atoi(sm[4])
				return sm[1] + strconv.Itoa(int(math.Round(float64(cx)*pageScale))) + sm[3] + strconv.Itoa(int(math.Round(float64(cy)*pageScale))) + sm[5]
			})
		}
		parts[name] = []byte(s)
	}
	return writeZip(parts, order)
}

// collapseLastEmptyParagraph makes the empty paragraph Word requires after a
// final table one point high, so it cannot push a one-page poster onto a
// second page.
func collapseLastEmptyParagraph(s string) string {
	i := strings.LastIndex(s, "<w:sectPr")
	if i < 0 {
		return s
	}
	j := strings.LastIndex(s[:i], "<w:p>")
	if j < 0 || strings.Contains(s[j:i], "<w:r>") || strings.Contains(s[j:i], "<w:r ") || !strings.HasSuffix(s[j:i], "</w:p>") {
		return s
	}
	return s[:j] + `<w:p><w:pPr><w:spacing w:before="0" w:after="0" w:line="20" w:lineRule="exact"/><w:rPr><w:sz w:val="2"/><w:szCs w:val="2"/></w:rPr></w:pPr></w:p>` + s[i:]
}

var wParaRe = regexp.MustCompile(`(?s)<w:p(?:\s[^>]*)?>.*?</w:p>`)

var (
	wTextRe = regexp.MustCompile(`(?s)(<w:t(?:\s[^>]*)?>)(.*?)(</w:t>)`)
	// originLabelRe: the library's origin label "Text: Karma format of
	// prescribed particulars ..." (with what follows it in the same " · " part).
	originLabelRe = regexp.MustCompile(`(?i)^text\s*:\s*karma format of prescribed particulars`)
)

// dropOriginLabelSegments removes the "Text: Karma format of prescribed
// particulars ..." part from a notice footer line ("Applicable: ... · Language:
// ... · Text: Karma format of prescribed particulars; ..."), keeping the
// applicability and language parts. The same kind of label is dropped from
// register subtitles by statutory/caveats.go.
func dropOriginLabelSegments(s string) string {
	c := ActiveLabelConfig()
	if c.FooterOriginLabelPrint {
		return c.replaceInText(s)
	}
	return c.replaceInText(wTextRe.ReplaceAllStringFunc(s, func(m string) string {
		g := wTextRe.FindStringSubmatch(m)
		text := g[2]
		if !strings.Contains(strings.ToLower(text), "prescribed particulars") {
			return m
		}
		var kept []string
		for _, part := range strings.Split(text, " · ") {
			if !originLabelRe.MatchString(strings.TrimSpace(part)) {
				kept = append(kept, part)
			}
		}
		if len(kept) == len(strings.Split(text, " · ")) {
			return m
		}
		return g[1] + strings.Join(kept, " · ") + g[3]
	}))
}

var (
	footerYearRe     = regexp.MustCompile(`^\d{4}$`)
	footerCalYearRe  = regexp.MustCompile(`(calendar year )\d{4}`)
	footerStateNotRe = regexp.MustCompile(`\(\d{4}( state notifications\))`)
)

// footerCalendarYear prints the holiday list's own year in a notice footer.
// The pack's templates carry the year they were drawn up for ("Applicable:
// calendar year 2026", "(2026 state notifications)"); a notice for another
// year printed "— 2027 —" over a 2026 footer (staging F-03, 11 Dec 2026).
// A blank or malformed year leaves the footer as the template has it.
func footerCalendarYear(s, year string) string {
	year = strings.TrimSpace(year)
	if !footerYearRe.MatchString(year) {
		return s
	}
	return wTextRe.ReplaceAllStringFunc(s, func(m string) string {
		g := wTextRe.FindStringSubmatch(m)
		t := footerCalYearRe.ReplaceAllString(g[2], "${1}"+year)
		t = footerStateNotRe.ReplaceAllString(t, "("+year+"${1}")
		return g[1] + t + g[3]
	})
}

// dropSourceParagraphs removes the template's "Source: ... Gazette ..."
// citation paragraph from a notice footer (Pratik, 12:28 IST: only that
// footer line goes; Source lines in the notice body stay).
func dropSourceParagraphs(s string) string {
	return wParaRe.ReplaceAllStringFunc(s, func(p string) string {
		var b strings.Builder
		for _, m := range textRe.FindAllStringSubmatch(p, -1) {
			b.WriteString(m[1])
		}
		if strings.HasPrefix(strings.TrimSpace(b.String()), "Source:") {
			return ""
		}
		return p
	})
}
