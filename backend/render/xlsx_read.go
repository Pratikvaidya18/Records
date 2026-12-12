package render

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"fmt"
	"io"
	"path"
	"regexp"
	"strconv"
	"strings"
)

// Minimal, bounded reader for the openpyxl-written draft.xlsx. It reproduces the
// openpyxl semantics that direct_pdf.py relies on (cell values as str(),
// column_dimensions keyed by <col min>, row heights, merged ranges, font/fill/
// border/alignment by style index, oddFooter right section). Anything outside
// that subset fails closed rather than being guessed.

const (
	xlsxMaxEntries    = 64
	xlsxMaxEntryBytes = 32 << 20
	xlsxMaxTotalBytes = 96 << 20
	xlsxMaxSheets     = 80
)

type xColor struct {
	RGB string // last six hex digits when openpyxl would report type=='rgb'; "" otherwise
	Set bool   // element present
}

type xFont struct {
	Bold  bool
	Size  float64 // 0 when absent (openpyxl sz None)
	Color xColor
}
type xSide struct {
	Style string
	Color xColor
}
type xBorder struct{ Left, Right, Top, Bottom xSide }
type xFill struct {
	Solid bool
	FG    xColor
}
type xXf struct {
	Font, Fill, Border, NumFmt int
	Horizontal                 string
}
type xCell struct {
	Value   *string
	Formula bool
	Style   int // index into cellXfs; -1 for a cell openpyxl would create on access
	Kind    string
}

// Bounds for the helper-generated workbook (Form XVII: 1000 rows -> 63 sheets
// of 32 rows; summary: 101 rows; 25 columns).
const (
	maxSheetRows  = 2000
	maxSheetCols  = 64
	maxMergeCells = 4000
)

type xMerge struct{ MinRow, MinCol, MaxRow, MaxCol int }
type xSheet struct {
	Name           string
	Cells          map[[2]int]*xCell
	ColWidths      map[int]float64 // keyed by <col min>, as openpyxl's column_dimensions
	RowHeights     map[int]float64
	Merges         []xMerge
	MaxRow         int
	OddFooterRight string
}
type xWorkbook struct {
	Sheets  []*xSheet
	Fonts   []xFont
	Fills   []xFill
	Borders []xBorder
	Xfs     []xXf
	NumFmts map[int]string
}

type xmlAttrColor struct {
	RGB     *string `xml:"rgb,attr"`
	Theme   *string `xml:"theme,attr"`
	Indexed *string `xml:"indexed,attr"`
	Auto    *string `xml:"auto,attr"`
}
type xmlVal struct {
	Val *string `xml:"val,attr"`
}
type xmlSide struct {
	Style string        `xml:"style,attr"`
	Color *xmlAttrColor `xml:"color"`
}
type xmlStyles struct {
	NumFmts []struct {
		ID   int    `xml:"numFmtId,attr"`
		Code string `xml:"formatCode,attr"`
	} `xml:"numFmts>numFmt"`
	Fonts []struct {
		B     *xmlVal       `xml:"b"`
		Sz    *xmlVal       `xml:"sz"`
		Color *xmlAttrColor `xml:"color"`
	} `xml:"fonts>font"`
	Fills []struct {
		Pattern *struct {
			Type string        `xml:"patternType,attr"`
			FG   *xmlAttrColor `xml:"fgColor"`
		} `xml:"patternFill"`
	} `xml:"fills>fill"`
	Borders []struct {
		Left   *xmlSide `xml:"left"`
		Right  *xmlSide `xml:"right"`
		Top    *xmlSide `xml:"top"`
		Bottom *xmlSide `xml:"bottom"`
	} `xml:"borders>border"`
	Xfs []struct {
		NumFmt int `xml:"numFmtId,attr"`
		Font   int `xml:"fontId,attr"`
		Fill   int `xml:"fillId,attr"`
		Border int `xml:"borderId,attr"`
		Align  *struct {
			Horizontal string `xml:"horizontal,attr"`
		} `xml:"alignment"`
	} `xml:"cellXfs>xf"`
}

var hex6 = regexp.MustCompile(`^(?:[0-9A-Fa-f]{2})?[0-9A-Fa-f]{6}$`)

func convColor(c *xmlAttrColor, defaultRGB string) (xColor, error) {
	if c == nil {
		return xColor{RGB: defaultRGB}, nil
	}
	if c.RGB != nil {
		if !hex6.MatchString(*c.RGB) {
			return xColor{}, fmt.Errorf("XLSX_INVALID_COLOR %q", *c.RGB)
		}
		v := *c.RGB
		return xColor{RGB: strings.ToUpper(v[len(v)-6:]), Set: true}, nil
	}
	// theme / indexed / auto colours: openpyxl type != 'rgb' -> direct_pdf default.
	return xColor{Set: true}, nil
}

func boolVal(v *xmlVal) bool {
	if v == nil {
		return false
	}
	if v.Val == nil {
		return true
	}
	s := strings.ToLower(*v.Val)
	return s == "1" || s == "true"
}

func readZipEntries(b []byte) (map[string][]byte, error) {
	z, err := zip.NewReader(bytes.NewReader(b), int64(len(b)))
	if err != nil {
		return nil, fmt.Errorf("XLSX_INVALID_ZIP: %w", err)
	}
	if len(z.File) > xlsxMaxEntries {
		return nil, fmt.Errorf("XLSX_TOO_MANY_ENTRIES")
	}
	out := map[string][]byte{}
	total := 0
	for _, f := range z.File {
		if f.UncompressedSize64 > xlsxMaxEntryBytes {
			return nil, fmt.Errorf("XLSX_ENTRY_TOO_LARGE %s", f.Name)
		}
		rc, err := f.Open()
		if err != nil {
			return nil, err
		}
		data, err := io.ReadAll(io.LimitReader(rc, xlsxMaxEntryBytes+1))
		rc.Close()
		if err != nil {
			return nil, err
		}
		if len(data) > xlsxMaxEntryBytes {
			return nil, fmt.Errorf("XLSX_ENTRY_TOO_LARGE %s", f.Name)
		}
		total += len(data)
		if total > xlsxMaxTotalBytes {
			return nil, fmt.Errorf("XLSX_TOO_LARGE")
		}
		out[strings.TrimPrefix(f.Name, "/")] = data
	}
	return out, nil
}

func parseWorkbook(b []byte) (*xWorkbook, error) {
	files, err := readZipEntries(b)
	if err != nil {
		return nil, err
	}
	wbXML, ok := files["xl/workbook.xml"]
	if !ok {
		return nil, fmt.Errorf("XLSX_MISSING_WORKBOOK")
	}
	var wb struct {
		Sheets []struct {
			Name string `xml:"name,attr"`
			RID  string `xml:"http://schemas.openxmlformats.org/officeDocument/2006/relationships id,attr"`
		} `xml:"sheets>sheet"`
	}
	if err := xml.Unmarshal(wbXML, &wb); err != nil {
		return nil, fmt.Errorf("XLSX_WORKBOOK: %w", err)
	}
	if len(wb.Sheets) == 0 || len(wb.Sheets) > xlsxMaxSheets {
		return nil, fmt.Errorf("XLSX_SHEET_COUNT")
	}
	var rels struct {
		Rel []struct {
			ID     string `xml:"Id,attr"`
			Target string `xml:"Target,attr"`
			Type   string `xml:"Type,attr"`
		} `xml:"Relationship"`
	}
	if err := xml.Unmarshal(files["xl/_rels/workbook.xml.rels"], &rels); err != nil {
		return nil, fmt.Errorf("XLSX_RELS: %w", err)
	}
	target := map[string]string{}
	stylesPath, sharedPath := "", ""
	for _, r := range rels.Rel {
		p := r.Target
		if strings.HasPrefix(p, "/") {
			p = strings.TrimPrefix(p, "/")
		} else {
			p = path.Join("xl", p)
		}
		p = path.Clean(p)
		target[r.ID] = p
		switch {
		case strings.HasSuffix(r.Type, "/styles"):
			stylesPath = p
		case strings.HasSuffix(r.Type, "/sharedStrings"):
			sharedPath = p
		}
	}
	out := &xWorkbook{NumFmts: map[int]string{}}
	if err := out.readStyles(files[stylesPath]); err != nil {
		return nil, err
	}
	var shared []string
	if sharedPath != "" {
		var sst struct {
			SI []richText `xml:"si"`
		}
		if err := xml.Unmarshal(files[sharedPath], &sst); err != nil {
			return nil, fmt.Errorf("XLSX_SHARED_STRINGS: %w", err)
		}
		for _, si := range sst.SI {
			shared = append(shared, si.text())
		}
	}
	for _, s := range wb.Sheets {
		p, ok := target[s.RID]
		data, ok2 := files[p]
		if !ok || !ok2 {
			return nil, fmt.Errorf("XLSX_MISSING_SHEET %s", s.Name)
		}
		sh, err := parseSheet(s.Name, data, shared)
		if err != nil {
			return nil, err
		}
		out.Sheets = append(out.Sheets, sh)
	}
	return out, nil
}

func (w *xWorkbook) readStyles(data []byte) error {
	if data == nil {
		return fmt.Errorf("XLSX_MISSING_STYLES")
	}
	var st xmlStyles
	if err := xml.Unmarshal(data, &st); err != nil {
		return fmt.Errorf("XLSX_STYLES: %w", err)
	}
	for _, n := range st.NumFmts {
		w.NumFmts[n.ID] = n.Code
	}
	for _, f := range st.Fonts {
		x := xFont{Bold: boolVal(f.B)}
		if f.Sz != nil && f.Sz.Val != nil {
			v, err := strconv.ParseFloat(*f.Sz.Val, 64)
			if err != nil || v <= 0 || v > 409 {
				return fmt.Errorf("XLSX_FONT_SIZE")
			}
			x.Size = v
		}
		c, err := convColor(f.Color, "")
		if err != nil {
			return err
		}
		x.Color = c
		w.Fonts = append(w.Fonts, x)
	}
	for _, f := range st.Fills {
		x := xFill{}
		if f.Pattern != nil && f.Pattern.Type == "solid" {
			x.Solid = true
			// openpyxl PatternFill.fgColor defaults to Color() == rgb 00000000.
			c, err := convColor(f.Pattern.FG, "000000")
			if err != nil {
				return err
			}
			x.FG = c
		}
		w.Fills = append(w.Fills, x)
	}
	side := func(s *xmlSide) (xSide, error) {
		if s == nil || s.Style == "" {
			return xSide{}, nil
		}
		c, err := convColor(s.Color, "")
		return xSide{Style: s.Style, Color: c}, err
	}
	for _, b := range st.Borders {
		var x xBorder
		var err error
		for _, p := range []struct {
			dst *xSide
			src *xmlSide
		}{{&x.Left, b.Left}, {&x.Right, b.Right}, {&x.Top, b.Top}, {&x.Bottom, b.Bottom}} {
			if *p.dst, err = side(p.src); err != nil {
				return err
			}
		}
		w.Borders = append(w.Borders, x)
	}
	for _, x := range st.Xfs {
		v := xXf{Font: x.Font, Fill: x.Fill, Border: x.Border, NumFmt: x.NumFmt}
		if x.Align != nil {
			v.Horizontal = x.Align.Horizontal
		}
		if v.Font < 0 || v.Font >= len(w.Fonts) || v.Fill < 0 || v.Fill >= len(w.Fills) || v.Border < 0 || v.Border >= len(w.Borders) {
			return fmt.Errorf("XLSX_STYLE_INDEX")
		}
		w.Xfs = append(w.Xfs, v)
	}
	if len(w.Fonts) == 0 || len(w.Fills) == 0 || len(w.Borders) == 0 {
		return fmt.Errorf("XLSX_STYLES_EMPTY")
	}
	return nil
}

type richText struct {
	T *string `xml:"t"`
	R []struct {
		T string `xml:"t"`
	} `xml:"r"`
}

func (r richText) text() string {
	s := ""
	if r.T != nil {
		s = *r.T
	}
	for _, x := range r.R {
		s += x.T
	}
	return s
}

var cellRef = regexp.MustCompile(`^([A-Z]{1,3})([1-9][0-9]{0,6})$`)

func colIndex(letters string) int {
	n := 0
	for _, c := range letters {
		n = n*26 + int(c-'A'+1)
	}
	return n
}

func colLetter(n int) string {
	s := ""
	for n > 0 {
		n--
		s = string(rune('A'+n%26)) + s
		n /= 26
	}
	return s
}

func parseRef(ref string) (row, col int, err error) {
	m := cellRef.FindStringSubmatch(ref)
	if m == nil {
		return 0, 0, fmt.Errorf("XLSX_CELL_REF %q", ref)
	}
	row, _ = strconv.Atoi(m[2])
	return row, colIndex(m[1]), nil
}

func parseSheet(name string, data []byte, shared []string) (*xSheet, error) {
	var ws struct {
		Cols []struct {
			Min   int      `xml:"min,attr"`
			Max   int      `xml:"max,attr"`
			Width *float64 `xml:"width,attr"`
		} `xml:"cols>col"`
		Rows []struct {
			R  int      `xml:"r,attr"`
			Ht *float64 `xml:"ht,attr"`
			C  []struct {
				R  string    `xml:"r,attr"`
				S  *int      `xml:"s,attr"`
				T  string    `xml:"t,attr"`
				F  *struct{} `xml:"f"`
				V  *string   `xml:"v"`
				Is *richText `xml:"is"`
			} `xml:"c"`
		} `xml:"sheetData>row"`
		Merges []struct {
			Ref string `xml:"ref,attr"`
		} `xml:"mergeCells>mergeCell"`
		OddFooter string `xml:"headerFooter>oddFooter"`
	}
	if err := xml.Unmarshal(data, &ws); err != nil {
		return nil, fmt.Errorf("XLSX_SHEET %s: %w", name, err)
	}
	s := &xSheet{Name: name, Cells: map[[2]int]*xCell{}, ColWidths: map[int]float64{}, RowHeights: map[int]float64{}}
	for _, c := range ws.Cols {
		w := 13.0 // openpyxl DEFAULT_COLUMN_WIDTH when the attribute is absent
		if c.Width != nil {
			w = *c.Width
		}
		if c.Min < 1 || w < 0 || w > 255 {
			return nil, fmt.Errorf("XLSX_COLUMN %s", name)
		}
		s.ColWidths[c.Min] = w
	}
	for _, r := range ws.Rows {
		if r.Ht != nil {
			if *r.Ht < 0 || *r.Ht > 409 {
				return nil, fmt.Errorf("XLSX_ROW_HEIGHT %s", name)
			}
			s.RowHeights[r.R] = *r.Ht
		}
		for _, c := range r.C {
			row, col, err := parseRef(c.R)
			if err != nil {
				return nil, err
			}
			cell := &xCell{Style: 0, Kind: c.T, Formula: c.F != nil}
			if c.S != nil {
				cell.Style = *c.S
			}
			switch c.T {
			case "inlineStr":
				if c.Is != nil {
					v := c.Is.text()
					cell.Value = &v
				}
			case "s":
				if c.V != nil {
					i, err := strconv.Atoi(strings.TrimSpace(*c.V))
					if err != nil || i < 0 || i >= len(shared) {
						return nil, fmt.Errorf("XLSX_SHARED_INDEX %s!%s", name, c.R)
					}
					v := shared[i]
					cell.Value = &v
				}
			case "", "n":
				if c.V != nil && *c.V != "" {
					v, err := pythonNumberStr(*c.V)
					if err != nil {
						return nil, fmt.Errorf("XLSX_NUMBER %s!%s", name, c.R)
					}
					cell.Value = &v
				}
			case "str", "e":
				if c.V != nil {
					v := *c.V
					cell.Value = &v
				}
			case "b":
				if c.V != nil {
					v := "False"
					if strings.TrimSpace(*c.V) == "1" {
						v = "True"
					}
					cell.Value = &v
				}
			default:
				return nil, fmt.Errorf("XLSX_CELL_TYPE %s!%s %q", name, c.R, c.T)
			}
			s.Cells[[2]int{row, col}] = cell
			if row > s.MaxRow {
				s.MaxRow = row
			}
		}
	}
	for _, m := range ws.Merges {
		parts := strings.Split(m.Ref, ":")
		if len(parts) != 2 {
			return nil, fmt.Errorf("XLSX_MERGE %s %q", name, m.Ref)
		}
		r1, c1, e1 := parseRef(parts[0])
		r2, c2, e2 := parseRef(parts[1])
		if e1 != nil || e2 != nil || r2 < r1 || c2 < c1 {
			return nil, fmt.Errorf("XLSX_MERGE %s %q", name, m.Ref)
		}
		s.Merges = append(s.Merges, xMerge{r1, c1, r2, c2})
		// openpyxl materialises MergedCell objects for the whole range.
		if r2 > s.MaxRow {
			s.MaxRow = r2
		}
	}
	// The helper's own sheets are small; anything larger is refused before any
	// page planning or merge expansion can do unbounded work.
	if s.MaxRow > maxSheetRows {
		return nil, fmt.Errorf("XLSX_BOUNDS %s: %d rows exceeds %d", name, s.MaxRow, maxSheetRows)
	}
	for k := range s.Cells {
		if k[1] > maxSheetCols {
			return nil, fmt.Errorf("XLSX_BOUNDS %s: column %d exceeds %d", name, k[1], maxSheetCols)
		}
	}
	for _, m := range s.Merges {
		if m.MaxCol > maxSheetCols || (m.MaxRow-m.MinRow+1)*(m.MaxCol-m.MinCol+1) > maxMergeCells {
			return nil, fmt.Errorf("XLSX_BOUNDS %s: merge exceeds bounds", name)
		}
	}
	s.OddFooterRight = footerRight(ws.OddFooter)
	return s, nil
}

// footerRight mirrors openpyxl's header/footer split and format stripping.
var footerItems = regexp.MustCompile(`^(?s)(&L(.+?))?(&C(.+?))?(&R(.+?))?$`)
var footerFormat = regexp.MustCompile(`&"(.+)"|&K[A-F0-9]{6}|&\d+\s?`)

func footerRight(s string) string {
	m := footerItems.FindStringSubmatch(s)
	if m == nil {
		return ""
	}
	return footerFormat.ReplaceAllString(m[6], "")
}

// pythonNumberStr mirrors str() of the int/float openpyxl's reader produces.
func pythonNumberStr(v string) (string, error) {
	v = strings.TrimSpace(v)
	if !strings.ContainsAny(v, ".eE") {
		if _, err := strconv.ParseInt(v, 10, 64); err != nil {
			return "", err
		}
		return strings.TrimPrefix(v, "+"), nil
	}
	f, err := strconv.ParseFloat(v, 64)
	if err != nil {
		return "", err
	}
	e := strconv.FormatFloat(f, 'e', -1, 64)
	exp, _ := strconv.Atoi(e[strings.IndexByte(e, 'e')+1:])
	if f != 0 && (exp < -4 || exp >= 16) {
		return e, nil
	}
	s := strconv.FormatFloat(f, 'f', -1, 64)
	if !strings.Contains(s, ".") {
		s += ".0"
	}
	return s, nil
}

func (w *xWorkbook) isDateFormat(id int) bool {
	if (id >= 14 && id <= 22) || (id >= 45 && id <= 47) {
		return true
	}
	code := strings.ToLower(w.NumFmts[id])
	code = regexp.MustCompile(`"[^"]*"|\[[^\]]*\]`).ReplaceAllString(code, "")
	return strings.ContainsAny(code, "dmyhs")
}
