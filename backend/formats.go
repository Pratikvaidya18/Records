package main

// OOXML formatting is source evidence, never an instruction to convert a value.
import (
	"bytes"
	"encoding/xml"
	"fmt"
	"interim-registers/decimal"
	"io"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

type CellFormat struct {
	StyleIndex        int    `json:"style_index"`
	NumFmtID          int    `json:"num_fmt_id"`
	FormatCode        string `json:"format_code"`
	Class             string `json:"unit_class"`
	CellType          string `json:"cell_type,omitempty"`
	RawValue          string `json:"raw_value"`
	HasValue          bool   `json:"has_value"`
	GhostDate1900     bool   `json:"excel_1900_ghost_day,omitempty"`
	InheritanceReview bool   `json:"inheritance_review,omitempty"`
}
type SheetFormats struct {
	RawCells map[string]SourceCell `json:"-"` // transient transport; retained separately on SourceSheet/Table
	Version  string                `json:"version"`
	Date1904 bool                  `json:"date1904"`
	Cells    map[string]CellFormat `json:"cells"` // physical row:column coordinates
}
type styleXF struct {
	NumFmtID string `xml:"numFmtId,attr"`
	Base     string `xml:"xfId,attr"`
	Apply    string `xml:"applyNumberFormat,attr"`
}
type styleDocument struct {
	XMLName xml.Name `xml:"styleSheet"`
	Formats []struct {
		Items []struct {
			ID   string `xml:"numFmtId,attr"`
			Code string `xml:"formatCode,attr"`
		} `xml:"numFmt"`
	} `xml:"numFmts"`
	Cells []struct {
		Items []styleXF `xml:"xf"`
	} `xml:"cellXfs"`
	Bases []struct {
		Items []styleXF `xml:"xf"`
	} `xml:"cellStyleXfs"`
}

// Read once with bounded bytes, tokens, nesting, attribute count and duplicate
// attribute rejection. No DTD, custom entity, trailing root or processing directive.
func decodeBoundedXML(r io.Reader, v any) error {
	raw, err := io.ReadAll(io.LimitReader(r, (16<<20)+1))
	if err != nil {
		return err
	}
	if len(raw) > 16<<20 {
		return fmt.Errorf("XML size limit")
	}
	// XML permits a single leading UTF-8 byte-order mark. Do not trim any
	// other leading/trailing content or embedded/repeated BOMs.
	raw = bytes.TrimPrefix(raw, []byte{0xef, 0xbb, 0xbf})
	d := xml.NewDecoder(bytes.NewReader(raw))
	depth, roots, tokens := 0, 0, 0
	documentNamespace := ""
	parents := []xml.Name{}
	for {
		tok, e := d.Token()
		if e == io.EOF {
			break
		}
		if e != nil {
			return e
		}
		tokens++
		if tokens > 2000000 {
			return fmt.Errorf("XML token limit")
		}
		switch x := tok.(type) {
		case xml.StartElement:
			if roots == 0 {
				documentNamespace = x.Name.Space
				switch x.Name.Local {
				case "styleSheet", "workbook", "worksheet", "sst":
					if documentNamespace != "" && documentNamespace != "http://schemas.openxmlformats.org/spreadsheetml/2006/main" && documentNamespace != "http://purl.oclc.org/ooxml/spreadsheetml/main" {
						return fmt.Errorf("invalid spreadsheet root namespace")
					}
				case "Relationships":
					if documentNamespace != "" && documentNamespace != "http://schemas.openxmlformats.org/package/2006/relationships" && documentNamespace != "http://purl.oclc.org/ooxml/package/relationships" {
						return fmt.Errorf("invalid relationships root namespace")
					}
				default:
					return fmt.Errorf("unsupported workbook XML root")
				}
			}
			if x.Name.Space != documentNamespace && !permittedMetadataElement(parents, x) && !ignorableOfficeExtension(parents, x) {
				return fmt.Errorf("mixed XML element namespaces unsupported")
			}
			if len(parents) > 0 && parents[len(parents)-1].Space != documentNamespace && x.Name.Space == documentNamespace {
				return fmt.Errorf("semantic content in unsupported alternate metadata")
			}
			switch x.Name.Space {
			case "", "http://schemas.openxmlformats.org/spreadsheetml/2006/main", "http://purl.oclc.org/ooxml/spreadsheetml/main", "http://schemas.openxmlformats.org/package/2006/relationships", "http://purl.oclc.org/ooxml/package/relationships":
			default:
				if !permittedMetadataElement(parents, x) && !ignorableOfficeExtension(parents, x) {
					return fmt.Errorf("unsupported XML element namespace")
				}
			}
			if depth == 0 {
				roots++
			}
			depth++
			if depth > 64 || len(x.Attr) > 128 {
				return fmt.Errorf("XML structure limit")
			}
			seen := map[xml.Name]bool{}
			seenLocal := map[string]bool{}
			for _, a := range x.Attr {
				// encoding/xml otherwise matches struct attributes by local
				// name, allowing foreign attributes to overwrite OOXML data.
				switch a.Name.Space {
				case "", "xmlns":
				case "http://www.w3.org/XML/1998/namespace":
					if a.Name.Local != "space" && a.Name.Local != "lang" {
						return fmt.Errorf("unsupported XML reserved attribute")
					}
				case "urn:r", "http://schemas.openxmlformats.org/officeDocument/2006/relationships", "http://purl.oclc.org/ooxml/officeDocument/relationships":
					if a.Name.Local != "id" {
						return fmt.Errorf("unsupported relationship attribute")
					}
				default:
					if !permittedMetadataAttribute(x.Name, a, depth) {
						return fmt.Errorf("unsupported XML attribute namespace")
					}
				}
				if seenLocal[a.Name.Local] {
					return fmt.Errorf("shadowed XML attribute local name")
				}
				seenLocal[a.Name.Local] = true
				if seen[a.Name] {
					return fmt.Errorf("duplicate XML attribute")
				}
				seen[a.Name] = true
			}
			parents = append(parents, x.Name)
		case xml.EndElement:
			depth--
			parents = parents[:len(parents)-1]
		case xml.Directive:
			return fmt.Errorf("XML directives unsupported")
		case xml.ProcInst:
			if x.Target != "xml" || roots != 0 {
				return fmt.Errorf("XML processing instruction unsupported")
			}
		case xml.CharData:
			if depth == 0 && strings.TrimSpace(string(x)) != "" {
				return fmt.Errorf("XML trailing text")
			}
		}
	}
	if roots != 1 || depth != 0 {
		return fmt.Errorf("XML must contain one root")
	}
	return xml.Unmarshal(raw, v)
}
func parseStyleIndex(raw string, count int) (int, error) {
	if len(raw) == 0 || len(raw) > 10 {
		return 0, fmt.Errorf("invalid style index")
	}
	for _, r := range raw {
		if r < '0' || r > '9' {
			return 0, fmt.Errorf("invalid style index")
		}
	}
	n, e := strconv.ParseUint(raw, 10, 32)
	if e != nil || n >= uint64(count) {
		return 0, fmt.Errorf("style index out of bounds")
	}
	return int(n), nil
}
func formatID(raw string) (int, error) {
	if raw == "" {
		return 0, nil
	}
	return parseStyleIndex(raw, 65536)
}
func defaultStyles() []CellFormat {
	return []CellFormat{{NumFmtID: 0, FormatCode: "General", Class: "plain_numeric"}}
}

var ghost1900 = regexp.MustCompile(`^0*60(\.[0-9]+)?$`)

var plainDisplay = regexp.MustCompile(`^(0|#,##0|#,##,##0)(\.[0#]{1,16})?$`)

func classifyFormat(code string) string {
	if code == "General" || plainDisplay.MatchString(code) {
		return "plain_numeric"
	}
	lower := strings.ToLower(code)
	if strings.Contains(code, "%") {
		return "percent"
	}
	for _, s := range []string{"$", "€", "£", "¥", "₹", "usd", "inr", "eur", "gbp"} {
		if strings.Contains(lower, s) {
			return "currency"
		}
	}
	if strings.ContainsAny(lower, "ymdh s") && strings.ContainsAny(lower, "ymdh") {
		return "date"
	}
	return "ambiguous"
}
func builtinFormat(id int) (string, string) {
	switch id {
	case 0:
		return "General", "plain_numeric"
	case 1:
		return "0", "plain_numeric"
	case 2:
		return "0.00", "plain_numeric"
	case 3:
		return "#,##0", "plain_numeric"
	case 4:
		return "#,##0.00", "plain_numeric"
	case 9:
		return "0%", "percent"
	case 10:
		return "0.00%", "percent"
	}
	if id >= 5 && id <= 8 || id >= 41 && id <= 44 {
		return fmt.Sprintf("builtin:%d (locale-dependent)", id), "currency"
	}
	if id >= 14 && id <= 22 || id >= 27 && id <= 36 || id >= 45 && id <= 47 || id >= 50 && id <= 58 {
		return fmt.Sprintf("builtin:%d (locale-dependent)", id), "date"
	}
	return fmt.Sprintf("builtin:%d (unsupported)", id), "ambiguous"
}
func compileStyles(doc styleDocument) ([]CellFormat, error) {
	if len(doc.Formats) > 1 || len(doc.Cells) != 1 || len(doc.Bases) > 1 {
		return nil, fmt.Errorf("duplicate or missing style containers")
	}
	if len(doc.Cells[0].Items) == 0 || len(doc.Cells[0].Items) > 4096 {
		return nil, fmt.Errorf("cell style count limit")
	}
	custom := map[int]string{}
	if len(doc.Formats) == 1 {
		if len(doc.Formats[0].Items) > 4096 {
			return nil, fmt.Errorf("custom format count limit")
		}
		for _, f := range doc.Formats[0].Items {
			id, e := formatID(f.ID)
			if e != nil || id < 164 {
				return nil, fmt.Errorf("invalid custom format ID")
			}
			if _, ok := custom[id]; ok {
				return nil, fmt.Errorf("duplicate format ID")
			}
			if len(f.Code) == 0 || len(f.Code) > 1024 {
				return nil, fmt.Errorf("format code size limit")
			}
			custom[id] = f.Code
		}
	}
	if len(doc.Bases) == 1 && len(doc.Bases[0].Items) > 4096 {
		return nil, fmt.Errorf("base style count limit")
	}
	out := []CellFormat{}
	for _, xf := range doc.Cells[0].Items {
		id, e := formatID(xf.NumFmtID)
		if e != nil {
			return nil, e
		}
		code, class := builtinFormat(id)
		if id >= 164 {
			var ok bool
			code, ok = custom[id]
			if !ok {
				return nil, fmt.Errorf("undefined custom format ID")
			}
			class = classifyFormat(code)
		}
		review := false
		if xf.Apply != "" && xf.Apply != "1" && xf.Apply != "true" {
			if xf.Apply != "0" && xf.Apply != "false" {
				return nil, fmt.Errorf("invalid applyNumberFormat")
			}
			review = true
		}
		if xf.Base != "" {
			if len(doc.Bases) != 1 {
				return nil, fmt.Errorf("missing base styles")
			}
			base, e := parseStyleIndex(xf.Base, len(doc.Bases[0].Items))
			if e != nil {
				return nil, e
			}
			bid, e := formatID(doc.Bases[0].Items[base].NumFmtID)
			if e != nil {
				return nil, e
			}
			if bid != 0 {
				review = true
			} // No implicit inheritance interpretation.
		}
		if review {
			class = "ambiguous"
		}
		out = append(out, CellFormat{NumFmtID: id, FormatCode: code, Class: class, InheritanceReview: review})
	}
	return out, nil
}
func selectFormats(src *SheetFormats, sel HeaderSelection) *SheetFormats {
	if src == nil {
		return nil
	}
	out := &SheetFormats{Version: src.Version, Date1904: src.Date1904, Cells: map[string]CellFormat{}}
	for key, ev := range src.Cells {
		var r, c int
		fmt.Sscanf(key, "%d:%d", &r, &c)
		if r >= sel.FirstDataRow && r <= sel.LastDataRow && c >= sel.FirstColumn && c <= sel.LastColumn {
			out.Cells[key] = ev
		}
	}
	return out
}
func tableColumn(t Table, h string) int {
	for _, c := range t.SourceColumns {
		if c.Key == h {
			return c.Column
		}
	}
	for i, key := range t.Headers {
		if key == h {
			return i + 1
		}
	}
	return 0
}
func formatBindingBlock(t Table, row int, h, target string) string {
	if t.Formats == nil {
		return ""
	}
	ev, ok := t.Formats.Cells[fmt.Sprintf("%d:%d", row, tableColumn(t, h))]
	if !ok {
		return "Source cell format evidence is missing; re-import the workbook before binding."
	}
	numeric := target == "gross_wages" || target == "attendance_days" || target == "leave_days" || decimal.MoneyField(target) || decimal.QuantityField(target) || target == "money_scale"
	if numeric && (ev.Class != "plain_numeric" || ev.CellType == "b" || ev.CellType == "d") {
		return "Source spreadsheet format/type requires unit review (" + ev.Class + "); raw value has not been converted and currency has not been inferred."
	}
	if (target == "date" || target == "period") && ev.Class != "plain_numeric" && ev.CellType != "inlineStr" && ev.CellType != "s" && ev.CellType != "str" && ev.CellType != "d" {
		return "Excel date serial requires a reviewed date-system transform; no serial conversion is applied."
	}
	return ""
}

// Structural unit signature excludes values and row counts but includes every
// distinct format/type used by data cells in each source column, and date epoch.
func unitFingerprint(t Table) string {
	if t.Formats == nil {
		return ""
	}
	byColumn := map[string]map[string]bool{}
	labelCounts := map[string]int{}
	for _, c := range profileColumns(t) {
		labelCounts[labelKey(c.Label)]++
	}
	for _, row := range t.Rows {
		for _, h := range t.Headers {
			ev, ok := t.Formats.Cells[fmt.Sprintf("%d:%d", row.RowNumber, tableColumn(t, h))]
			if !ok {
				continue
			}
			ev.RawValue = ""
			ev.HasValue = false
			ev.GhostDate1900 = false
			label := h
			for _, c := range t.SourceColumns {
				if c.Key == h {
					label = c.Label
					break
				}
			}
			key := labelKey(label)
			if key == "" || labelCounts[key] > 1 {
				key = fmt.Sprintf("position:%d:%s", tableColumn(t, h), key)
			}
			if byColumn[key] == nil {
				byColumn[key] = map[string]bool{}
			}
			byColumn[key][digest(ev)] = true
		}
	}
	canonical := map[string][]string{}
	for k, set := range byColumn {
		for x := range set {
			canonical[k] = append(canonical[k], x)
		}
		sort.Strings(canonical[k])
	}
	return digest(struct {
		Version  string
		Date1904 bool
		Columns  map[string][]string
	}{t.Formats.Version, t.Formats.Date1904, canonical})
}

// Older published artifacts remain immutable; only deriving new previews needs
// source-unit evidence that cannot be reconstructed from a persisted plain table.
func requiresFormatReimport(b *Batch) bool {
	for _, t := range b.Tables {
		if (t.SourceKind == "xlsx" || strings.HasSuffix(strings.ToLower(t.FileName), ".xlsx")) && t.Formats == nil {
			return true
		}
	}
	return false
}
