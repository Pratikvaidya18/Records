package main

import (
	"archive/zip"
	"bytes"
	"fmt"
	"io"
	"path"
	"regexp"
	"strconv"
	"strings"
)

func parseFile(name string, raw []byte) ([]Table, error) {
	kind, err := sourceKind(name, raw)
	if err != nil {
		return nil, err
	}
	switch kind {
	case "csv":
		records, cells, parseErr := parseCSVGrid(raw)
		if parseErr != nil {
			return nil, parseErr
		}
		t, e := makeTable(records, "CSV")
		if e != nil {
			return nil, e
		}
		if t == nil {
			return []Table{}, nil
		}
		t.SourceKind = "csv"
		t.RawCells = cells
		return []Table{*t}, nil
	case "xlsx":
		return parseXLSX(raw)
	default:
		return nil, fmt.Errorf("unsupported format; use .csv or .xlsx (no macros)")
	}
}
func makeTable(records [][]string, sheet string) (*Table, error) {
	if len(records) > maxSourceRows {
		return nil, fmt.Errorf("at most 20,000 rows per table")
	}
	start := -1
	for i, row := range records {
		for _, v := range row {
			if strings.TrimSpace(v) != "" {
				start = i
				break
			}
		}
		if start >= 0 {
			break
		}
	}
	if start < 0 {
		return nil, nil
	}
	headers := append([]string{}, records[start]...)
	for len(headers) > 0 && strings.TrimSpace(headers[len(headers)-1]) == "" {
		headers = headers[:len(headers)-1]
	}
	if len(headers) > intakeLimits.MaxColumns {
		return nil, fmt.Errorf("at most %d columns", intakeLimits.MaxColumns)
	}
	seen := map[string]bool{}
	for i, h := range headers {
		h = strings.TrimSpace(h)
		if h == "" || seen[h] {
			return nil, fmt.Errorf("header row %d has blank/duplicate columns; provide a single unique header row", start+1)
		}
		seen[h] = true
		headers[i] = h
	}
	t := &Table{SheetName: sheet, TableName: "Table 1", Headers: headers, Rows: []Row{}, Grain: "", Mappings: map[string]string{}}
	for i := start + 1; i < len(records); i++ {
		row := records[i]
		nonempty := false
		for _, v := range row {
			nonempty = nonempty || strings.TrimSpace(v) != ""
		}
		if !nonempty {
			continue
		}
		if len(row) > len(headers) {
			for _, v := range row[len(headers):] {
				if v != "" {
					return nil, fmt.Errorf("row %d extends beyond table headers", i+1)
				}
			}
		}
		values := map[string]string{}
		for j, h := range headers {
			if j < len(row) {
				values[h] = row[j]
			} else {
				values[h] = ""
			}
		}
		t.Rows = append(t.Rows, Row{i + 1, values})
	}
	if len(t.Rows) == 0 {
		return nil, nil
	}
	return t, nil
}

type textRun struct {
	Text string `xml:"t"`
	Runs []struct {
		Text string `xml:"t"`
	} `xml:"r"`
}

func (t textRun) value() string {
	v := t.Text
	for _, r := range t.Runs {
		v += r.Text
	}
	return v
}
func parseXLSX(raw []byte) ([]Table, error) {
	return parseXLSXWith(raw, makeTable, false)
}

var canonicalCellRef = regexp.MustCompile(`^[A-Z]+[1-9][0-9]*$`)

func parseXLSXWith(raw []byte, consume func([][]string, string) (*Table, error), includeHelp bool) ([]Table, error) {
	return parseXLSXEvidenceWith(raw, func(rows [][]string, sheet string, evidence SheetFormats) (*Table, error) {
		t, err := consume(rows, sheet)
		if t != nil {
			t.RawCells = evidence.RawCells
			evidence.RawCells = nil
			t.Formats = &evidence
			t.SourceKind = "xlsx"
			// Numeric OOXML source values retain their exact lexical representation.
			for i := range t.Rows {
				for ci, h := range t.Headers {
					ev, ok := evidence.Cells[fmt.Sprintf("%d:%d", t.Rows[i].RowNumber, ci+1)]
					if ok && (ev.CellType == "" || ev.CellType == "n") {
						t.Rows[i].Values[h] = ev.RawValue
					}
				}
			}
		}
		return t, err
	}, includeHelp)
}
func parseXLSXEvidenceWith(raw []byte, consume func([][]string, string, SheetFormats) (*Table, error), includeHelp bool) ([]Table, error) {
	if len(raw) > 16<<20 {
		return nil, fmt.Errorf("source exceeds 16 MiB limit")
	}
	z, e := zip.NewReader(bytes.NewReader(raw), int64(len(raw)))
	if e != nil {
		return nil, fmt.Errorf("unreadable/encrypted XLSX")
	}
	if len(z.File) > 1024 {
		return nil, fmt.Errorf("workbook ZIP entry limit exceeded")
	}
	files := map[string]*zip.File{}
	var total uint64
	for _, f := range z.File {
		if _, exists := files[f.Name]; exists {
			return nil, fmt.Errorf("duplicate ZIP part %s", f.Name)
		}
		if f.UncompressedSize64 > 16<<20 {
			return nil, fmt.Errorf("workbook part exceeds safety limit")
		}
		total += f.UncompressedSize64
		if total > 64<<20 || f.UncompressedSize64 > 16<<20 {
			return nil, fmt.Errorf("workbook expanded size exceeds safety limit")
		}
		low := strings.ToLower(f.Name)
		if strings.Contains(low, "vbaproject") || strings.Contains(low, "externallinks/") || strings.Contains(low, "embeddings/") {
			return nil, fmt.Errorf("macros, external links and embedded objects are unsupported")
		}
		files[f.Name] = f
	}
	read := func(name string, v any) error {
		f := files[name]
		if f == nil {
			return fmt.Errorf("missing workbook part %s", name)
		}
		r, e := f.Open()
		if e != nil {
			return e
		}
		defer r.Close()
		return decodeBoundedXML(io.LimitReader(r, (16<<20)+1), v)
	}

	for name := range files {
		if strings.HasSuffix(strings.ToLower(name), ".rels") {
			var links struct {
				Items []struct {
					Mode string `xml:"TargetMode,attr"`
				} `xml:"Relationship"`
			}
			if err := read(name, &links); err != nil {
				return nil, err
			}
			for _, link := range links.Items {
				if strings.EqualFold(link.Mode, "External") {
					return nil, fmt.Errorf("external relationships are unsupported; remove external links")
				}
			}
		}
	}
	var shared struct {
		Items []textRun `xml:"si"`
	}
	if files["xl/sharedStrings.xml"] != nil {
		if e = read("xl/sharedStrings.xml", &shared); e != nil {
			return nil, e
		}
	}
	var wb struct {
		Properties []struct {
			Date1904 string `xml:"date1904,attr"`
		} `xml:"workbookPr"`
		Sheets []struct {
			Name string `xml:"name,attr"`
			ID   string `xml:"id,attr"`
		} `xml:"sheets>sheet"`
	}
	if e = read("xl/workbook.xml", &wb); e != nil {
		return nil, e
	}
	date1904 := false
	if len(wb.Properties) > 1 {
		return nil, fmt.Errorf("duplicate workbook properties")
	}
	if len(wb.Properties) == 1 {
		switch wb.Properties[0].Date1904 {
		case "", "0", "false":
		case "1", "true":
			date1904 = true
		default:
			return nil, fmt.Errorf("invalid date1904 flag")
		}
	}
	if len(wb.Sheets) > 24 {
		return nil, fmt.Errorf("at most 24 sheets")
	}
	var rel struct {
		Items []struct {
			ID     string `xml:"Id,attr"`
			Target string `xml:"Target,attr"`
			Mode   string `xml:"TargetMode,attr"`
			Type   string `xml:"Type,attr"`
		} `xml:"Relationship"`
	}
	if e = read("xl/_rels/workbook.xml.rels", &rel); e != nil {
		return nil, e
	}
	targets := map[string]string{}
	stylePart := ""
	for _, r := range rel.Items {
		if r.ID == "" {
			return nil, fmt.Errorf("empty workbook relationship ID")
		}
		if _, exists := targets[r.ID]; exists {
			return nil, fmt.Errorf("duplicate workbook relationship ID %s", r.ID)
		}
		if r.Mode == "External" {
			return nil, fmt.Errorf("external workbook relationships unsupported")
		}
		target := path.Clean(path.Join("xl", r.Target))
		if strings.HasPrefix(r.Target, "/") {
			target = strings.TrimPrefix(r.Target, "/")
		}
		targets[r.ID] = target
		if r.Type == "http://schemas.openxmlformats.org/officeDocument/2006/relationships/styles" || r.Type == "http://purl.oclc.org/ooxml/officeDocument/relationships/styles" {
			if stylePart != "" {
				return nil, fmt.Errorf("duplicate workbook styles relationships")
			}
			if !strings.HasPrefix(target, "xl/") || strings.Contains(r.Target, "\\") {
				return nil, fmt.Errorf("invalid styles relationship target")
			}
			stylePart = target
		}
	}
	styles := defaultStyles()
	// Legacy fixture workbooks omit relationship types; canonical fallback is
	// permitted only when no explicit styles relationship exists.
	if stylePart == "" && files["xl/styles.xml"] != nil {
		stylePart = "xl/styles.xml"
	}
	if stylePart != "" {
		var doc styleDocument
		if e = read(stylePart, &doc); e != nil {
			return nil, e
		}
		styles, e = compileStyles(doc)
		if e != nil {
			return nil, e
		}
	}
	out := []Table{}
	evidenceCells, evidenceBytes, gridCells, textBytes := 0, 0, 0, 0
	seenSheetIDs, seenSheetTargets, seenSheetNames := map[string]bool{}, map[string]bool{}, map[string]bool{}
	for _, s := range wb.Sheets {
		target, ok := targets[s.ID]
		if !ok || s.ID == "" || seenSheetIDs[s.ID] || seenSheetTargets[target] || seenSheetNames[strings.ToLower(s.Name)] {
			return nil, fmt.Errorf("duplicate or missing worksheet identity/target %s", s.Name)
		}
		seenSheetIDs[s.ID] = true
		seenSheetTargets[target] = true
		seenSheetNames[strings.ToLower(s.Name)] = true
		var ws struct {
			Columns []struct {
				Style string `xml:"style,attr"`
			} `xml:"cols>col"`
			Rows []struct {
				Index int    `xml:"r,attr"`
				Style string `xml:"s,attr"`
				Cells []struct {
					Ref     string   `xml:"r,attr"`
					Style   string   `xml:"s,attr"`
					Type    string   `xml:"t,attr"`
					Value   *string  `xml:"v"`
					Inline  *textRun `xml:"is"`
					Formula *string  `xml:"f"`
				} `xml:"c"`
			} `xml:"sheetData>row"`
		}
		if e = read(targets[s.ID], &ws); e != nil {
			return nil, e
		}
		evidence := SheetFormats{Version: "xlsx-format-evidence-v1", Date1904: date1904, Cells: map[string]CellFormat{}, RawCells: map[string]SourceCell{}}
		for _, c := range ws.Columns {
			if c.Style != "" {
				return nil, fmt.Errorf("column-level styles require normalized explicit cell styles")
			}
		}
		records := [][]string{}
		seenRows := map[int]bool{}
		seenCells := map[string]bool{}
		for _, r := range ws.Rows {
			if r.Style != "" {
				return nil, fmt.Errorf("row-level styles require normalized explicit cell styles")
			}
			idx := r.Index
			if idx == 0 {
				idx = len(records) + 1
			}
			if seenRows[idx] {
				return nil, fmt.Errorf("duplicate worksheet row %d", idx)
			}
			seenRows[idx] = true
			if idx < 1 || idx > maxSourceRows {
				return nil, fmt.Errorf("sheet row index exceeds limit")
			}
			for len(records) < idx {
				records = append(records, []string{})
			}
			for _, c := range r.Cells {
				switch c.Type {
				case "", "n", "s", "inlineStr", "str", "b", "d", "e":
				default:
					return nil, fmt.Errorf("unsupported spreadsheet cell type %q at %s", c.Type, c.Ref)
				}
				col, coordinateRow, coordinateErr := parseCellCoordinate(c.Ref)
				if coordinateErr != nil {
					return nil, coordinateErr
				}
				if seenCells[c.Ref] {
					return nil, fmt.Errorf("duplicate cell coordinate %s", c.Ref)
				}
				seenCells[c.Ref] = true
				if c.Formula != nil {
					return nil, fmt.Errorf("formula cell %s!%s rejected; supply a values-only workbook", s.Name, c.Ref)
				}
				if coordinateRow != idx {
					return nil, fmt.Errorf("cell coordinate %s does not match worksheet row %d", c.Ref, idx)
				}
				if col < 1 || col > intakeLimits.MaxColumns {
					return nil, fmt.Errorf("unsupported cell coordinate %s", c.Ref)
				}
				if col > len(records[idx-1]) {
					gridCells += col - len(records[idx-1])
					if gridCells > maxSourceGridCells {
						return nil, fmt.Errorf("workbook grid exceeds 250,000 cells")
					}
				}
				for len(records[idx-1]) < col {
					records[idx-1] = append(records[idx-1], "")
				}
				styleIndex := 0
				if c.Style != "" {
					styleIndex, e = parseStyleIndex(c.Style, len(styles))
					if e != nil {
						return nil, fmt.Errorf("cell %s: %w", c.Ref, e)
					}
				}
				rawValue := ""
				if c.Value != nil {
					rawValue = *c.Value
				}
				ev := styles[styleIndex]
				ev.StyleIndex = styleIndex
				ev.CellType = c.Type
				ev.HasValue = c.Value != nil || c.Inline != nil
				ev.RawValue = rawValue
				if c.Type == "d" {
					ev.Class = "date"
				}
				ev.GhostDate1900 = !date1904 && ev.Class == "date" && (c.Type == "" || c.Type == "n") && ghost1900.MatchString(rawValue)
				evidenceCells++
				evidenceBytes += len(ev.FormatCode) + len(ev.RawValue)
				if evidenceCells > maxWorkbookEvidenceCells || evidenceBytes > 16<<20 {
					return nil, fmt.Errorf("workbook format evidence limit exceeded")
				}
				evidence.Cells[fmt.Sprintf("%d:%d", idx, col)] = ev
				v := rawValue
				switch c.Type {
				case "s":
					n, err := strconv.Atoi(v)
					if err != nil || n < 0 || n >= len(shared.Items) {
						return nil, fmt.Errorf("invalid shared string")
					}
					v = shared.Items[n].value()
				case "inlineStr":
					if c.Inline != nil {
						v = c.Inline.value()
					} else {
						v = ""
					}
				case "e":
					return nil, fmt.Errorf("spreadsheet error cell %s!%s", s.Name, c.Ref)
				}
				textBytes += len(v)
				if textBytes > maxSourceTextBytes {
					return nil, fmt.Errorf("expanded source text exceeds 16 MiB")
				}
				presence := "value"
				if v == "" {
					presence = "blank"
					if c.Type == "inlineStr" && c.Inline != nil || c.Type == "s" || c.Type == "str" && c.Value != nil {
						presence = "empty_string"
					}
				}
				evidence.RawCells[fmt.Sprintf("%d:%d", idx, col)] = SourceCell{CellType: c.Type, RawValue: rawValue, LexicalValue: v, Presence: presence, HasValue: ev.HasValue}
				records[idx-1][col-1] = v
			}
		}
		if !includeHelp && strings.EqualFold(s.Name, "Field Help") {
			continue
		}
		t, e := consume(records, s.Name, evidence)
		if e != nil {
			return nil, fmt.Errorf("sheet %s: %w", s.Name, e)
		}
		if t != nil {
			out = append(out, *t)
		}
	}
	return out, nil
}

// Parse the strict OOXML A1 coordinate domain before applying smaller intake limits.
// Length checks and pre-arithmetic bounds prevent integer-wrap coordinate aliases.
func parseCellCoordinate(ref string) (int, int, error) {
	invalid := func() (int, int, error) {
		return 0, 0, fmt.Errorf("noncanonical or out-of-bounds cell coordinate %s", ref)
	}
	if len(ref) < 2 || len(ref) > 10 || !canonicalCellRef.MatchString(ref) {
		return invalid()
	}
	split := 0
	for split < len(ref) && ref[split] >= 'A' && ref[split] <= 'Z' {
		split++
	}
	if split < 1 || split > 3 || len(ref)-split > 7 {
		return invalid()
	}
	col := 0
	for i := 0; i < split; i++ {
		digit := int(ref[i] - 'A' + 1)
		if col > (16384-digit)/26 {
			return invalid()
		}
		col = col*26 + digit
	}
	row := 0
	for i := split; i < len(ref); i++ {
		digit := int(ref[i] - '0')
		if row > (1048576-digit)/10 {
			return invalid()
		}
		row = row*10 + digit
	}
	if col < 1 || col > 16384 || row < 1 || row > 1048576 {
		return invalid()
	}
	return col, row, nil
}
