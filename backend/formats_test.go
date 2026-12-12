package main

import (
	"archive/zip"
	"bytes"
	"fmt"
	"strings"
	"testing"
)

func formatBook(t *testing.T, styles, style, value, properties string) []byte {
	t.Helper()
	var b bytes.Buffer
	z := zip.NewWriter(&b)
	parts := map[string]string{
		"xl/workbook.xml":            `<workbook xmlns:r="urn:r">` + properties + `<sheets><sheet name="Pay" r:id="r1"/></sheets></workbook>`,
		"xl/_rels/workbook.xml.rels": `<Relationships><Relationship Id="r1" Target="worksheets/sheet1.xml"/></Relationships>`,
		"xl/worksheets/sheet1.xml":   `<worksheet><sheetData><row r="1"><c r="A1" t="inlineStr"><is><t>Employee</t></is></c><c r="B1" t="inlineStr"><is><t>Site</t></is></c><c r="C1" t="inlineStr"><is><t>Pay</t></is></c><c r="D1" t="inlineStr"><is><t>Currency</t></is></c></row><row r="2"><c r="A2" t="inlineStr"><is><t>E1</t></is></c><c r="B2" t="inlineStr"><is><t>S1</t></is></c><c r="C2" s="` + style + `">` + value + `</c><c r="D2" t="inlineStr"><is><t>INR</t></is></c></row></sheetData></worksheet>`,
	}
	if styles != "" {
		parts["xl/styles.xml"] = styles
	}
	for n, s := range parts {
		w, e := z.Create(n)
		if e != nil {
			t.Fatal(e)
		}
		w.Write([]byte(s))
	}
	if e := z.Close(); e != nil {
		t.Fatal(e)
	}
	return b.Bytes()
}
func formatStyles(id int, custom string) string {
	return `<styleSheet>` + custom + fmt.Sprintf(`<cellXfs><xf numFmtId="0"/><xf numFmtId="%d"/></cellXfs></styleSheet>`, id)
}
func formatTable(t *testing.T, raw []byte) Table {
	t.Helper()
	ts, e := parseXLSX(raw)
	if e != nil {
		t.Fatal(e)
	}
	v := ts[0]
	v.ID = "pay"
	v.Approved = true
	v.Grain = "monthly"
	v.Mappings = map[string]string{"Employee": "employee_id", "Site": "establishment", "Pay": "gross_wages", "Currency": "currency"}
	return v
}
func TestFormatsPercentPreservesRawAndBlocks(t *testing.T) {
	for _, v := range []string{"0.1", "10", "0"} {
		tb := formatTable(t, formatBook(t, formatStyles(9, ""), "1", "<v>"+v+"</v>", ""))
		if tb.Rows[0].Values["Pay"] != v || tb.Formats.Cells["2:3"].RawValue != v {
			t.Fatal("raw changed")
		}
		b := &Batch{Period: "2026-10", Tables: []Table{tb}}
		validate(b)
		found := false
		for _, f := range b.Findings {
			found = found || f.Code == "SOURCE_UNIT_REVIEW_REQUIRED"
		}
		if !found || len(b.Canonical) != 0 {
			t.Fatal("percent became money", b)
		}
	}
}
func TestFormatsCurrencyCannotBecomeDeclaration(t *testing.T) {
	custom := `<numFmts><numFmt numFmtId="164" formatCode="&quot;USD&quot; #,##0.00"/></numFmts>`
	tb := formatTable(t, formatBook(t, formatStyles(164, custom), "1", "<v>100</v>", ""))
	if tb.Formats.Cells["2:3"].Class != "currency" {
		t.Fatal(tb.Formats)
	}
	b := &Batch{Period: "2026-10", Tables: []Table{tb}}
	validate(b)
	for _, f := range b.Canonical {
		if f.Gross != nil {
			t.Fatal("USD format became INR", f)
		}
	}
	if formatBindingBlock(tb, 2, "Pay", "basic_wages") == "" {
		t.Fatal("other monetary binding bypass")
	}
}
func TestFormatsGroupingNoCoercionAndMissing(t *testing.T) {
	for _, v := range []string{"1234.50", "0", ""} {
		payload := ""
		if v != "" {
			payload = "<v>" + v + "</v>"
		}
		tb := formatTable(t, formatBook(t, formatStyles(4, ""), "1", payload, ""))
		ev := tb.Formats.Cells["2:3"]
		if tb.Rows[0].Values["Pay"] != v || ev.RawValue != v || ev.HasValue != (v != "") {
			t.Fatal("value/presence changed", ev)
		}
		if formatBindingBlock(tb, 2, "Pay", "gross_wages") != "" {
			t.Fatal("grouping blocked")
		}
		if v != "" {
			b := &Batch{Period: "2026-10", Tables: []Table{tb}}
			validate(b)
			if len(b.Canonical) != 1 || b.Canonical[0].ExactValues["gross_wages"] == "" {
				t.Fatal(b.Findings)
			}
		}
	}
}
func TestFormatsStyleIndexAndDuplicateGuards(t *testing.T) {
	for _, s := range []string{"-1", "2", "4294967296", "18446744073709551616", "1.0", "+1"} {
		if _, e := parseXLSX(formatBook(t, formatStyles(9, ""), s, "<v>100</v>", "")); e == nil {
			t.Fatal("accepted style", s)
		}
	}
	for _, styles := range []string{
		formatStyles(164, `<numFmts><numFmt numFmtId="164" formatCode="0"/><numFmt numFmtId="164" formatCode="0%"/></numFmts>`),
		formatStyles(9, `<numFmts><numFmt numFmtId="9" formatCode="0"/></numFmts>`),
		formatStyles(164, ""),
		`<styleSheet><cellXfs><xf/></cellXfs><cellXfs><xf/></cellXfs></styleSheet>`,
		`<styleSheet><cellXfs><xf numFmtId="0" numFmtId="9"/></cellXfs></styleSheet>`,
	} {
		if _, e := parseXLSX(formatBook(t, styles, "0", "<v>100</v>", "")); e == nil {
			t.Fatal("accepted invalid styles", styles)
		}
	}
}
func TestFormatsDateEpochAndGhostDayPreserved(t *testing.T) {
	for _, p := range []string{`<workbookPr date1904="1"/>`, `<workbookPr date1904="0"/>`} {
		tb := formatTable(t, formatBook(t, formatStyles(14, ""), "1", "<v>60</v>", p))
		if tb.Formats.Date1904 != strings.Contains(p, `"1"`) || tb.Formats.Cells["2:3"].RawValue != "60" {
			t.Fatal(tb.Formats)
		}
		if tb.Formats.Cells["2:3"].GhostDate1900 == tb.Formats.Date1904 {
			t.Fatal("ghost day evidence wrong")
		}
		if formatBindingBlock(tb, 2, "Pay", "date") == "" {
			t.Fatal("date converted")
		}
	}
}
func TestFormatsDiscoveryHashAndProfileInvalidation(t *testing.T) {
	raw := formatBook(t, formatStyles(4, ""), "1", "<v>100</v>", "")
	d, e := discoverSource("x.xlsx", raw, nil)
	if e != nil {
		t.Fatal(e)
	}
	req := SelectionRequest{FileHash: d.FileHash, GridHash: d.GridHash, SheetHashes: sheetBindings(d), Confirmed: true, Tables: []HeaderSelection{{SheetID: "sheet-1", HeaderRow: 1, FirstDataRow: 2, LastDataRow: 2, FirstColumn: 1, LastColumn: 4}}}
	selected, e := confirmSource(d, req)
	if e != nil {
		t.Fatal(e)
	}
	if selected[0].Table.Formats == nil {
		t.Fatal("selection dropped metadata")
	}
	old := d.Sheets[0].GridHash
	ev := d.Sheets[0].Formats.Cells["2:3"]
	ev.Class = "percent"
	d.Sheets[0].Formats.Cells["2:3"] = ev
	if old == sheetHash(d.Sheets[0]) {
		t.Fatal("hash ignores styles")
	}
	if _, e = confirmSource(d, req); e == nil {
		t.Fatal("mutated styles accepted")
	}
	prev := store
	t.Cleanup(func() { store = prev })
	store = Store{MappingProfiles: map[string][]MappingProfileVersion{}}
	first := formatTable(t, raw)
	b := &Batch{ID: "b", ClientID: "c"}
	saveMappingProfile(b, &first)
	next := formatTable(t, formatBook(t, formatStyles(9, ""), "1", "<v>100</v>", ""))
	suggestSavedProfiles("c", &next)
	if len(next.ProfileSuggestions) != 0 || structuralSchemaFingerprint(first) == structuralSchemaFingerprint(next) {
		t.Fatal("stale style reused")
	}
	if e := validateProfileReference("c", next, first.SavedProfile); e == nil {
		t.Fatal("stale style reference accepted")
	}
}
func TestFormatsUnsupportedScalingNeverPlain(t *testing.T) {
	for _, code := range []string{"0,", "0,,", "0.0E+00", "0.0%", "[Red]0", "[h]:mm", "0;0", "0 kg"} {
		if classifyFormat(code) == "plain_numeric" {
			t.Fatal(code)
		}
	}
}
func TestFormatsBoundedXML(t *testing.T) {
	for _, raw := range []string{`<!DOCTYPE x><styleSheet/>`, `<styleSheet/><styleSheet/>`, strings.Repeat("<a>", 65) + strings.Repeat("</a>", 65)} {
		var d styleDocument
		if e := decodeBoundedXML(strings.NewReader(raw), &d); e == nil {
			t.Fatal("accepted unsafe XML")
		}
	}
}

func TestFormatsOldPersistedXLSXRequiresReimport(t *testing.T) {
	tb := formatTable(t, formatBook(t, formatStyles(4, ""), "1", "<v>100</v>", ""))
	tb.FileName = "old.XLSX"
	tb.Formats = nil
	b := &Batch{Period: "2026-10", Tables: []Table{tb}}
	validate(b)
	if len(b.Findings) == 0 || b.Findings[0].Code != "SOURCE_FORMAT_METADATA_REQUIRED" || len(b.Canonical) != 0 {
		t.Fatal("old source bypassed style review", b)
	}
}
func TestFormatsAdditionalAmbiguityAndNoRounding(t *testing.T) {
	for _, code := range []string{"0,", "0 kg", "0;0"} {
		custom := `<numFmts><numFmt numFmtId="164" formatCode="` + code + `"/></numFmts>`
		tb := formatTable(t, formatBook(t, formatStyles(164, custom), "1", "<v>100</v>", ""))
		if formatBindingBlock(tb, 2, "Pay", "gross_wages") == "" {
			t.Fatal("ambiguous unit accepted", code)
		}
	}
	tb := formatTable(t, formatBook(t, formatStyles(4, ""), "1", "<v>100.001</v>", ""))
	b := &Batch{Period: "2026-10", Tables: []Table{tb}}
	validate(b)
	found := false
	for _, f := range b.Findings {
		found = found || f.Code == "INVALID_NUMBER"
	}
	if !found {
		t.Fatal("display format rounded money")
	}
}

func TestExcelExtensionMarkupOutsideTheGridIsIgnored(t *testing.T) {
	raw := `<worksheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main" xmlns:x14="http://schemas.microsoft.com/office/spreadsheetml/2009/9/main"><sheetData><row r="1"><c r="A1"><v>1</v></c></row></sheetData><extLst><ext uri="{x}"><x14:sparklineGroups></x14:sparklineGroups></ext></extLst></worksheet>`
	var v struct{}
	if err := decodeBoundedXML(strings.NewReader(raw), &v); err != nil {
		t.Fatal(err)
	}
}
