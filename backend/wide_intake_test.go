package main

import (
	"bytes"
	"encoding/csv"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func wideCSV(t *testing.T, width int, data bool) []byte {
	t.Helper()
	var b bytes.Buffer
	w := csv.NewWriter(&b)
	headers := make([]string, width)
	row := make([]string, width)
	for i := range headers {
		headers[i] = fmt.Sprintf("Exact Header %d", i+1)
		row[i] = fmt.Sprintf("value-%d", i+1)
	}
	w.Write(headers)
	if data {
		w.Write(row)
	}
	w.Flush()
	return b.Bytes()
}
func TestWideIntakeOriginalBlankTemplates(t *testing.T) {
	if os.Getenv("RECORDS_ORIGINAL_TEMPLATE_TESTS") != "1" {
		t.Skip("local supplied blank fixture paths, opt in explicitly")
	}
	root := os.Getenv("RECORDS_ORIGINAL_TEMPLATE_DIR")
	if root == "" {
		t.Skip("set RECORDS_ORIGINAL_TEMPLATE_DIR for separately supplied blank templates")
	}
	for _, item := range []struct {
		path  string
		width int
	}{
		{"Accident Details blank.xlsx", 19},
		{"batch2/Employee Details blank.xlsx", 68},
		{"batch2/Earnings Details blank.xlsx", 118},
		{"batch2/Attendance & Leave Details blank.xlsx", 126},
	} {
		raw, err := os.ReadFile(filepath.Join(root, item.path))
		if err != nil {
			t.Fatal(err)
		}
		d, err := discoverSource(item.path, raw, nil)
		if err != nil {
			t.Fatalf("%s: %v", item.path, err)
		}
		if len(d.Sheets) != 1 || len(d.Sheets[0].Rows) != 1 || len(d.Sheets[0].Rows[0]) != item.width {
			t.Fatalf("source dimensions changed: %s", item.path)
		}
		sel := HeaderSelection{TemplateOnly: true, SheetID: "sheet-1", HeaderRow: 1, FirstDataRow: 2, LastDataRow: 1, FirstColumn: 1, LastColumn: item.width}
		out, err := confirmSource(d, modeRequest(d, sel))
		if err != nil {
			t.Fatal(err)
		}
		tb := out[0].Table
		if len(tb.SourceColumns) != item.width || len(tb.Rows) != 0 || !tb.TemplateOnly {
			t.Fatal("schema changed")
		}
		for i, c := range tb.SourceColumns {
			if c.Column != i+1 || c.Label != d.Sheets[0].Rows[0][i] || tb.RawCells[fmt.Sprintf("1:%d", i+1)].LexicalValue != c.Label {
				t.Fatal("lost exact source column")
			}
		}
		b := Batch{Period: "2026-09", Tables: []Table{tb}}
		validate(&b)
		found := false
		for _, f := range b.Findings {
			found = found || f.Code == "TEMPLATE_NO_DATA" && f.Blocking
		}
		if !found || len(b.Canonical) > 0 {
			t.Fatal("template promoted to data")
		}
	}
}
func TestWideIntakeBoundsAndCSVPositions(t *testing.T) {
	for _, width := range []int{118, 126, 512} {
		d, err := discoverSource("wide.csv", wideCSV(t, width, true), nil)
		if err != nil {
			t.Fatal(err)
		}
		sel := HeaderSelection{SheetID: "sheet-1", HeaderRow: 1, FirstDataRow: 2, LastDataRow: 2, FirstColumn: 1, LastColumn: width}
		out, err := confirmSource(d, modeRequest(d, sel))
		if err != nil {
			t.Fatal(err)
		}
		tb := out[0].Table
		if len(tb.Headers) != width || tb.Rows[0].Values[fmt.Sprintf("column_%d", width)] != fmt.Sprintf("value-%d", width) {
			t.Fatal("wide source truncated")
		}
		if tb.RawCells[fmt.Sprintf("2:%d", width)].CellType != "csv_text" {
			t.Fatal("CSV type evidence absent")
		}
	}
	if _, err := discoverSource("wide.csv", wideCSV(t, 513, true), nil); err == nil {
		t.Fatal("unbounded width")
	}
	old := intakeLimits
	t.Cleanup(func() { intakeLimits = old })
	intakeLimits = IntakeLimits{MaxColumns: 126}
	if _, err := discoverSource("wide.csv", wideCSV(t, 127, true), nil); err == nil {
		t.Fatal("operator bound ignored")
	}
	for _, raw := range []string{"0", "513", "unbounded", "-1"} {
		if _, err := configuredIntakeLimits(func(string) string { return raw }); err == nil {
			t.Fatal("invalid limit accepted")
		}
	}
}
func TestWideIntakeSparseCellBudget(t *testing.T) {
	raw := bytes.Repeat(wideCSV(t, 512, false), 490)
	if _, err := discoverSource("wide.csv", raw, nil); err == nil || !strings.Contains(err.Error(), "cell limit") {
		t.Fatal("cumulative cell budget ignored", err)
	}
}
func TestWideIntakeSignatures(t *testing.T) {
	raw := formatBook(t, "", "0", "<v>001.20</v>", "")
	d, err := discoverSource("mislabeled.csv", raw, nil)
	if err != nil || d.Sheets[0].SourceKind != "xlsx" {
		t.Fatal("OOXML not detected", err)
	}
	if _, err := discoverSource("legacy.xls", []byte{0xd0, 0xcf, 0x11, 0xe0, 0xa1, 0xb1, 0x1a, 0xe1}, nil); err == nil || !strings.Contains(err.Error(), "legacy binary XLS") {
		t.Fatal("BIFF accepted or unclear", err)
	}
}

func TestWideIntakeMetadataWhitelistNeverGrantsSemantics(t *testing.T) {
	for _, document := range []string{
		`<worksheet xmlns:mc="http://schemas.openxmlformats.org/markup-compatibility/2006" xmlns:e="urn:evil" mc:Ignorable="e"><sheetData><row r="1"><e:c r="A1"><e:v>1</e:v></e:c></row></sheetData></worksheet>`,
		`<workbook xmlns:mc="http://schemas.openxmlformats.org/markup-compatibility/2006"><mc:AlternateContent><mc:Choice Requires="x15"><sheets><sheet name="injected"/></sheets></mc:Choice></mc:AlternateContent></workbook>`,
		`<styleSheet xmlns:x14="http://schemas.microsoft.com/office/spreadsheetml/2009/9/main"><extLst><ext><x14:xf numFmtId="0"/></ext></extLst></styleSheet>`,
		`<styleSheet xmlns:x14="http://schemas.microsoft.com/office/spreadsheetml/2009/9/main"><extLst><ext><x14:slicerStyles numFmtId="0"/></ext></extLst></styleSheet>`,
		`<worksheet xmlns:x14ac="http://schemas.microsoft.com/office/spreadsheetml/2009/9/ac"><sheetData><row r="1"><c r="A1" x14ac:t="n"><v>1</v></c></row></sheetData></worksheet>`,
		`<!DOCTYPE worksheet [<!ENTITY e "injected">]><worksheet/>`,
	} {
		var x struct{}
		if err := decodeBoundedXML(strings.NewReader(document), &x); err == nil {
			t.Fatal("semantic or unknown metadata accepted")
		}
	}
}
func TestWideIntakeTemplateCannotHideData(t *testing.T) {
	d, err := discoverSource("wide.csv", wideCSV(t, 118, true), nil)
	if err != nil {
		t.Fatal(err)
	}
	sel := HeaderSelection{TemplateOnly: true, SheetID: "sheet-1", HeaderRow: 1, FirstDataRow: 2, LastDataRow: 1, FirstColumn: 1, LastColumn: 118}
	req := modeRequest(d, sel)
	req.ExcludedRows = []ExcludedSourceRow{{SheetID: "sheet-1", Row: 2, Reason: "cannot erase data into template"}}
	if _, err = confirmSource(d, req); err == nil {
		t.Fatal("populated source accepted as empty template")
	}
}

func TestWideIntakeCSVQuotesCRLFAndExplicitEmpty(t *testing.T) {
	raw := []byte("ID,Value,Blank,Empty,Last\r\n0001,\"first\r\nsecond \"\"quoted\"\"\",,\"\",\r\n")
	d, err := discoverSource("lexical.csv", raw, nil)
	if err != nil {
		t.Fatal(err)
	}
	sh := d.Sheets[0]
	if sh.Rows[1][1] != "first\r\nsecond \"quoted\"" || sh.RawCells["2:2"].RawLexeme != "\"first\r\nsecond \"\"quoted\"\"\"" {
		t.Fatal("CSV exact lexical newline/quotes changed")
	}
	if sh.RawCells["2:3"].Presence != "blank" || sh.RawCells["2:4"].Presence != "empty_string" || sh.RawCells["2:4"].RawLexeme != `""` {
		t.Fatal("quoted/unquoted empty collapsed")
	}
	if _, ok := sh.RawCells["3:1"]; ok {
		t.Fatal("multiline continuation fabricated as record")
	}
}

func TestWideIntakeCSVPreallocationBounds(t *testing.T) {
	if _, err := discoverSource("blank.csv", bytes.Repeat([]byte("\n"), maxSourceRows+1), nil); err == nil || !strings.Contains(err.Error(), "physical row limit") {
		t.Fatal("blank physical lines allocated without row bound", err)
	}
	if _, err := discoverSource("oversized.csv", bytes.Repeat([]byte(","), 100000), nil); err == nil || !strings.Contains(err.Error(), "before allocation") {
		t.Fatal("oversized CSV record reached field allocation", err)
	}
	raw := []byte("Header\n\"" + strings.Repeat(",", 1024) + "\"\n")
	if _, err := discoverSource("quoted.csv", raw, nil); err != nil {
		t.Fatal("quoted commas incorrectly count as columns", err)
	}
}
