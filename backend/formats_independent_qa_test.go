package main

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"strings"
	"testing"
)

func formatAuditRewrite(t *testing.T, b []byte, fn func(string, string) (string, string)) []byte {
	t.Helper()
	z, e := zip.NewReader(bytes.NewReader(b), int64(len(b)))
	if e != nil {
		t.Fatal(e)
	}
	var out bytes.Buffer
	w := zip.NewWriter(&out)
	for _, f := range z.File {
		r, _ := f.Open()
		v, _ := io.ReadAll(r)
		r.Close()
		n, s := fn(f.Name, string(v))
		p, _ := w.Create(n)
		p.Write([]byte(s))
	}
	w.Close()
	return out.Bytes()
}
func TestIndependentQAAlternateStylesPart(t *testing.T) {
	b := formatBook(t, `<styleSheet><cellXfs><xf numFmtId="9"/></cellXfs></styleSheet>`, "0", "<v>100</v>", "")
	b = formatAuditRewrite(t, b, func(n, s string) (string, string) {
		if n == "xl/styles.xml" {
			n = "xl/numberStyles.xml"
		}
		if n == "xl/_rels/workbook.xml.rels" {
			s = strings.Replace(s, "</Relationships>", `<Relationship Id="sty" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/styles" Target="numberStyles.xml"/></Relationships>`, 1)
		}
		return n, s
	})
	tb := formatTable(t, b)
	batch := &Batch{Period: "2026-10", Tables: []Table{tb}}
	validate(batch)
	if len(batch.Canonical) > 0 && batch.Canonical[0].Gross != nil {
		t.Errorf("percent-formatted source bound to monetary gross: evidence=%+v, gross=%v", tb.Formats.Cells["2:3"], batch.Canonical[0].Gross)
	}
}
func TestIndependentQANamespacedFormatAttr(t *testing.T) {
	b := formatBook(t, `<styleSheet xmlns:x="urn:extension"><cellXfs><xf numFmtId="0"/><xf numFmtId="9" x:numFmtId="0"/></cellXfs></styleSheet>`, "1", "<v>100</v>", "")
	if _, e := parseXLSX(b); e != nil {
		return
	}
	tb := formatTable(t, b)
	if formatBindingBlock(tb, 2, "Pay", "gross_wages") == "" {
		t.Errorf("namespaced foreign attribute shadows true percent format: %+v", tb.Formats.Cells["2:3"])
	}
}
func TestIndependentQARawWhitespace(t *testing.T) {
	tb := formatTable(t, formatBook(t, formatStyles(4, ""), "1", "<v> 00100.00 </v>", ""))
	if tb.Rows[0].Values["Pay"] != tb.Formats.Cells["2:3"].RawValue {
		t.Errorf("legacy source row raw modified: row=%q evidence=%q", tb.Rows[0].Values["Pay"], tb.Formats.Cells["2:3"].RawValue)
	}
}
func TestIndependentQAUnknownCellType(t *testing.T) {
	b := formatAuditRewrite(t, formatBook(t, formatStyles(0, ""), "1", "<v>100</v>", ""), func(n, s string) (string, string) {
		return n, strings.Replace(s, `r="C2" s="1"`, `r="C2" s="1" t="invalid"`, 1)
	})
	if _, e := parseXLSX(b); e != nil {
		return
	}
	tb := formatTable(t, b)
	if formatBindingBlock(tb, 2, "Pay", "gross_wages") == "" {
		t.Error("unknown cell type accepted as money")
	}
}
func TestIndependentQARoundTrip(t *testing.T) {
	tb := formatTable(t, formatBook(t, formatStyles(14, ""), "1", "<v>60.125</v>", ""))
	raw, e := json.Marshal(tb)
	if e != nil {
		t.Fatal(e)
	}
	var next Table
	if e = json.Unmarshal(raw, &next); e != nil {
		t.Fatal(e)
	}
	if digest(tb) != digest(next) {
		t.Fatal("JSON roundtrip changes evidence")
	}
	if !next.Formats.Cells["2:3"].GhostDate1900 {
		t.Fatal("fractional ghost not retained")
	}
}
func TestIndependentQAUnitFingerprintContract(t *testing.T) {
	base := formatTable(t, formatBook(t, formatStyles(4, ""), "1", "<v>100</v>", ""))
	other := formatTable(t, formatBook(t, formatStyles(4, ""), "1", "<v>0</v>", ""))
	if unitFingerprint(base) != unitFingerprint(other) {
		t.Fatal("raw values invalidate structural units")
	}
	other.Formats.Date1904 = true
	if unitFingerprint(base) == unitFingerprint(other) {
		t.Fatal("date epoch ignored")
	}
	other.Formats.Date1904 = false
	ev := other.Formats.Cells["2:3"]
	ev.CellType = "b"
	other.Formats.Cells["2:3"] = ev
	if unitFingerprint(base) == unitFingerprint(other) {
		t.Fatal("cell type ignored")
	}
	other = base
	other.Formats = nil
	if unitFingerprint(base) == unitFingerprint(other) {
		t.Fatal("legacy no-evidence profile matches")
	}
}
func TestIndependentQAXMLBounds(t *testing.T) {
	cases := map[string]string{"bytes": "<styleSheet>" + strings.Repeat(" ", 16<<20) + "</styleSheet>", "attrs": "<styleSheet " + func() string {
		var b strings.Builder
		for i := 0; i < 129; i++ {
			b.WriteString(fmt.Sprintf(`x%d="1" `, i))
		}
		return b.String()
	}() + "/>", "depth": strings.Repeat("<a>", 65) + strings.Repeat("</a>", 65), "directive": "<!DOCTYPE styleSheet><styleSheet/>", "trailing": "<styleSheet/>bad", "two_roots": "<styleSheet/><styleSheet/>", "tokens": "<styleSheet>" + strings.Repeat("<a/>", 1000000) + "</styleSheet>"}
	for name, raw := range cases {
		t.Run(name, func(t *testing.T) {
			var d styleDocument
			if decodeBoundedXML(strings.NewReader(raw), &d) == nil {
				t.Fatal("unsafe XML accepted")
			}
		})
	}
}
func TestIndependentQAFormatBounds(t *testing.T) {
	for _, s := range []string{`<styleSheet><cellXfs>` + strings.Repeat(`<xf numFmtId="0"/>`, 4097) + `</cellXfs></styleSheet>`, formatStyles(164, `<numFmts><numFmt numFmtId="164" formatCode="`+strings.Repeat("0", 1025)+`"/></numFmts>`), formatStyles(65536, "")} {
		if _, e := parseXLSX(formatBook(t, s, "0", "<v>100</v>", "")); e == nil {
			t.Fatal("oversized styles accepted")
		}
	}
	for _, p := range []string{`<workbookPr date1904="yes"/>`, `<workbookPr/><workbookPr/>`} {
		if _, e := parseXLSX(formatBook(t, formatStyles(0, ""), "0", "<v>100</v>", p)); e == nil {
			t.Fatal("invalid epoch accepted")
		}
	}
}
func TestIndependentQANamespacedFormatElement(t *testing.T) {
	b := formatBook(t, `<styleSheet xmlns:x="urn:extension"><cellXfs><xf numFmtId="0"/><x:xf numFmtId="0"/><xf numFmtId="9"/></cellXfs></styleSheet>`, "1", "<v>100</v>", "")
	if _, e := parseXLSX(b); e != nil {
		return
	}
	tb := formatTable(t, b)
	if formatBindingBlock(tb, 2, "Pay", "gross_wages") == "" {
		t.Error("foreign xf shifted style index so percent accepted as money")
	}
}
func TestIndependentQAReservedNamespaceShadows(t *testing.T) {
	for _, attr := range []string{`xml:numFmtId="0"`, `xmlns:numFmtId="0"`} {
		t.Run(attr, func(t *testing.T) {
			b := formatBook(t, `<styleSheet><cellXfs><xf numFmtId="0"/><xf numFmtId="9" `+attr+`/></cellXfs></styleSheet>`, "1", "<v>100</v>", "")
			if _, e := parseXLSX(b); e != nil {
				return
			}
			tb := formatTable(t, b)
			if formatBindingBlock(tb, 2, "Pay", "gross_wages") == "" {
				t.Error("reserved namespace attribute shadows percent format")
			}
		})
	}
}
func TestIndependentQACrossStandardNamespace(t *testing.T) {
	b := formatBook(t, `<styleSheet xmlns:p="http://schemas.openxmlformats.org/package/2006/relationships"><cellXfs><xf numFmtId="0"/><p:xf numFmtId="0"/><xf numFmtId="9"/></cellXfs></styleSheet>`, "1", "<v>100</v>", "")
	if _, e := parseXLSX(b); e != nil {
		return
	}
	tb := formatTable(t, b)
	if formatBindingBlock(tb, 2, "Pay", "gross_wages") == "" {
		t.Error("package namespace xf shifts stylesheet indexes")
	}
}
func TestIndependentQAEvidenceCaps(t *testing.T) {
	for _, tc := range []struct {
		name           string
		count, codeLen int
	}{{"cells", 100001, 1}, {"bytes", 17000, 1024}} {
		t.Run(tc.name, func(t *testing.T) {
			var s strings.Builder
			s.WriteString(`<worksheet><sheetData>`)
			for i := 0; i < tc.count; i++ {
				row, col := i/100+1, i%100+1
				if col == 1 {
					fmt.Fprintf(&s, `<row r="%d">`, row)
				}
				name := ""
				for n := col; n > 0; n = (n - 1) / 26 {
					name = string(rune('A'+(n-1)%26)) + name
				}
				fmt.Fprintf(&s, `<c r="%s%d" s="1"><v>1</v></c>`, name, row)
				if col == 100 || i == tc.count-1 {
					s.WriteString(`</row>`)
				}
			}
			s.WriteString(`</sheetData></worksheet>`)
			styles := formatStyles(164, `<numFmts><numFmt numFmtId="164" formatCode="`+strings.Repeat("0", tc.codeLen)+`"/></numFmts>`)
			b := formatAuditRewrite(t, formatBook(t, styles, "1", "<v>1</v>", ""), func(n, x string) (string, string) {
				if n == "xl/worksheets/sheet1.xml" {
					x = s.String()
				}
				return n, x
			})
			_, e := parseXLSXEvidenceWith(b, func(_ [][]string, _ string, _ SheetFormats) (*Table, error) { return nil, nil }, true)
			if e == nil || !strings.Contains(e.Error(), "format evidence limit") {
				t.Fatalf("expected evidence cap, got %v", e)
			}
		})
	}
}
