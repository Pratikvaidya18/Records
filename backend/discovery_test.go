package main

import (
	"archive/zip"
	"bytes"
	"fmt"
	"strings"
	"testing"
)

func discoverCSV(t *testing.T, s string) *SourceDiscovery {
	t.Helper()
	d, e := discoverSource("own.csv", []byte(s), map[string][]string{"employee id": {"emp_code"}, "name": {"emp_name"}})
	if e != nil {
		t.Fatal(e)
	}
	return d
}
func TestDiscoveryHeaderFiveAndFooter(t *testing.T) {
	d := discoverCSV(t, "Payroll title\nClient ABC\nSeptember\n\nEmployee ID,Name,Pay\n001,Alice,100\n001,Alice,100\nTotal,,200\n")
	found := false
	for _, c := range d.Sheets[0].Candidates {
		found = found || c.HeaderRow == 5
	}
	if !found {
		t.Fatal("row 5 missing")
	}
	req := SelectionRequest{FileHash: d.FileHash, GridHash: d.GridHash, SheetHashes: sheetBindings(d), Confirmed: true, Tables: []HeaderSelection{{SheetID: "sheet-1", HeaderRow: 5, FirstDataRow: 6, LastDataRow: 8, FirstColumn: 1, LastColumn: 3}}, ExcludedRows: []ExcludedSourceRow{{"sheet-1", 1, "title"}, {"sheet-1", 2, "metadata"}, {"sheet-1", 3, "period"}}}
	if _, e := confirmSource(d, req); e == nil || !strings.Contains(e.Error(), "total/footer") {
		t.Fatal("footer accepted", e)
	}
	req.ExcludedRows = append(req.ExcludedRows, ExcludedSourceRow{"sheet-1", 8, "reviewed total"})
	out, e := confirmSource(d, req)
	if e != nil {
		t.Fatal(e)
	}
	if len(out[0].Table.Rows) != 2 || out[0].Table.Rows[0].RowNumber != 6 || out[0].Table.Rows[1].Values["column_1"] != "001" {
		t.Fatal("lineage, duplicate row or leading zero lost")
	}
	if out[0].Table.Approved || len(out[0].Table.Mappings) != 0 || out[0].Table.Grain != "" {
		t.Fatal("unapproved mapping/grain activated")
	}
}
func TestDiscoveryDuplicateHeadersAndTwoTables(t *testing.T) {
	d := discoverCSV(t, "ID,Amount,Amount\n001,10,20\n\nID,Amount,Amount\n002,30,40")
	if len(d.Sheets[0].Candidates) != 2 {
		t.Fatal(d.Sheets[0].Candidates)
	}
	req := SelectionRequest{FileHash: d.FileHash, GridHash: d.GridHash, SheetHashes: sheetBindings(d), Confirmed: true, Tables: []HeaderSelection{{SheetID: "sheet-1", HeaderRow: 1, FirstDataRow: 2, LastDataRow: 2, FirstColumn: 1, LastColumn: 3}}}
	if _, e := confirmSource(d, req); e == nil {
		t.Fatal("second table silently lost")
	}
	req.Tables = append(req.Tables, HeaderSelection{SheetID: "sheet-1", HeaderRow: 4, FirstDataRow: 5, LastDataRow: 5, FirstColumn: 1, LastColumn: 3})
	out, e := confirmSource(d, req)
	if e != nil {
		t.Fatal(e)
	}
	if out[0].Table.Rows[0].Values["column_2"] != "10" || out[0].Table.Rows[0].Values["column_3"] != "20" {
		t.Fatal("duplicate labels collapsed")
	}
	req.Tables = append(req.Tables, req.Tables[0])
	if _, e = confirmSource(d, req); e == nil {
		t.Fatal("overlap accepted")
	}
}
func syntheticBook(t *testing.T, formula bool) []byte {
	t.Helper()
	var b bytes.Buffer
	z := zip.NewWriter(&b)
	parts := map[string]string{
		"xl/workbook.xml":            `<workbook xmlns:r="urn:r"><sheets><sheet name="Field Help" r:id="second"/><sheet name="Payroll" r:id="first"/></sheets></workbook>`,
		"xl/_rels/workbook.xml.rels": `<Relationships><Relationship Id="first" Target="worksheets/sheet1.xml"/><Relationship Id="second" Target="worksheets/sheet2.xml"/></Relationships>`,
	}
	cell := ""
	if formula {
		cell = "<f>SUM(A1)</f>"
	}
	for i := 1; i <= 2; i++ {
		parts[fmt.Sprintf("xl/worksheets/sheet%d.xml", i)] = `<worksheet><sheetData><row r="1"><c r="A1" t="inlineStr"><is><t>Merged title</t></is></c></row><row r="5"><c r="A5" t="inlineStr"><is><t>Employee ID</t></is></c><c r="B5" t="inlineStr"><is><t>Name</t></is></c></row><row r="6"><c r="A6" t="inlineStr"><is><t>001</t></is>` + cell + `</c><c r="B6" t="inlineStr"><is><t>Alice</t></is></c></row></sheetData><mergeCells><mergeCell ref="A1:B1"/></mergeCells></worksheet>`
	}
	for name, s := range parts {
		w, e := z.Create(name)
		if e != nil {
			t.Fatal(e)
		}
		if _, e = w.Write([]byte(s)); e != nil {
			t.Fatal(e)
		}
	}
	if e := z.Close(); e != nil {
		t.Fatal(e)
	}
	return b.Bytes()
}
func TestDiscoveryXLSXMergedTitlesOrderAndSafety(t *testing.T) {
	d, e := discoverSource("client.xlsx", syntheticBook(t, false), nil)
	if e != nil {
		t.Fatal(e)
	}
	if len(d.Sheets) != 2 || d.Sheets[0].Name != "Field Help" || d.Sheets[1].Rows[4][0] != "Employee ID" {
		t.Fatal("sheet omitted or wrong relationship resolution")
	}
	if _, e = discoverSource("client.xlsx", syntheticBook(t, true), nil); e == nil {
		t.Fatal("formula accepted")
	}
}
func TestDiscoveryUnsupportedAndConfirmation(t *testing.T) {
	for _, x := range []struct {
		name string
		raw  []byte
	}{{"bad.bin", []byte{0, 1}}, {"bad.csv", []byte{0, 1}}, {"bad.xlsx", []byte("not zip")}, {"bad.xlsm", []byte("macros")}} {
		if _, e := discoverSource(x.name, x.raw, nil); e == nil {
			t.Fatal("accepted", x.name)
		}
	}
	d := discoverCSV(t, "ID,Name\n1,A")
	if _, e := confirmSource(d, SelectionRequest{}); e == nil {
		t.Fatal("unconfirmed accepted")
	}
}

func TestDiscoveryGapsMultilineAndUnaccountedColumns(t *testing.T) {
	d := discoverCSV(t, "ID,Name\n001,\"Alice\nExample\"\n\n002,Bob,extra\n")
	if len(d.Sheets[0].Rows) != 5 || d.Sheets[0].Rows[1][1] != "Alice\nExample" {
		t.Fatal("physical CSV lineage lost")
	}
	req := SelectionRequest{FileHash: d.FileHash, GridHash: d.GridHash, SheetHashes: sheetBindings(d), Confirmed: true, Tables: []HeaderSelection{{SheetID: "sheet-1", HeaderRow: 1, FirstDataRow: 2, LastDataRow: 5, FirstColumn: 1, LastColumn: 2}}}
	if _, e := confirmSource(d, req); e == nil {
		t.Fatal("extra column dropped")
	}
	req.Tables[0].LastColumn = 3
	out, e := confirmSource(d, req)
	if e != nil {
		t.Fatal(e)
	}
	if len(out[0].Table.Rows) != 2 || out[0].Table.Rows[1].RowNumber != 5 || out[0].Columns[2].Label != "" {
		t.Fatal("blank header or row gap lost")
	}
	req.FileHash = "different"
	if _, e = confirmSource(d, req); e == nil {
		t.Fatal("stale source accepted")
	}
}
func TestDiscoveryRepeatedHeaderNotData(t *testing.T) {
	d := discoverCSV(t, "ID,Name\n1,A\nID,Name\n2,B")
	req := SelectionRequest{FileHash: d.FileHash, GridHash: d.GridHash, SheetHashes: sheetBindings(d), Confirmed: true, Tables: []HeaderSelection{{SheetID: "sheet-1", HeaderRow: 1, FirstDataRow: 2, LastDataRow: 4, FirstColumn: 1, LastColumn: 2}}}
	if _, e := confirmSource(d, req); e == nil || !strings.Contains(e.Error(), "repeated header") {
		t.Fatal("repeated header accepted", e)
	}
}

func sheetBindings(d *SourceDiscovery) map[string]string {
	m := map[string]string{}
	for _, s := range d.Sheets {
		m[s.ID] = s.GridHash
	}
	return m
}

func TestDiscoveryBindingsReviewAndFingerprint(t *testing.T) {
	d := discoverCSV(t, "ID,Name\nTotal,Alice\n001,Total")
	req := SelectionRequest{FileHash: d.FileHash, GridHash: d.GridHash, SheetHashes: sheetBindings(d), Confirmed: true, Tables: []HeaderSelection{{SheetID: "sheet-1", HeaderRow: 1, FirstDataRow: 2, LastDataRow: 3, FirstColumn: 1, LastColumn: 2}}, ReviewedDataRows: []ExcludedSourceRow{{"sheet-1", 2, "Verified employee ID Total"}, {"sheet-1", 3, "Verified employee name Total"}}}
	out, e := confirmSource(d, req)
	if e != nil {
		t.Fatal(e)
	}
	if len(out[0].Table.Rows) != 2 || out[0].Table.Fingerprint == "" {
		t.Fatal("reviewed identities missing or fingerprint blank")
	}
	req.GridHash = ""
	if _, e = confirmSource(d, req); e == nil {
		t.Fatal("missing grid binding accepted")
	}
	req.GridHash = d.GridHash
	d.Sheets[0].Rows[1][0] = "Changed"
	if _, e = confirmSource(d, req); e == nil {
		t.Fatal("changed grid accepted")
	}
}
func TestDiscoveryGroupedMissingRows(t *testing.T) {
	d := discoverCSV(t, "Title\nID,Name\n1,A\nFooter\nNote")
	req := SelectionRequest{FileHash: d.FileHash, GridHash: d.GridHash, SheetHashes: sheetBindings(d), Confirmed: true, Tables: []HeaderSelection{{SheetID: "sheet-1", HeaderRow: 2, FirstDataRow: 3, LastDataRow: 3, FirstColumn: 1, LastColumn: 2}}}
	_, e := confirmSource(d, req)
	missing, ok := e.(*UnaccountedSourceError)
	if !ok || len(missing.Rows) != 3 {
		t.Fatalf("missing batch diagnostics: %v", e)
	}
}

func TestStrictCellCoordinateBounds(t *testing.T) {
	for _, ref := range []string{"GKGWBYLWRXTLPQ1", "A01", "A+1", "a1", "XFE1", "A1048577", "AAAA1", "A99999999999999999999999"} {
		if _, _, e := parseCellCoordinate(ref); e == nil {
			t.Fatal("invalid coordinate accepted", ref)
		}
	}
	c, r, e := parseCellCoordinate("XFD1048576")
	if e != nil || c != 16384 || r != 1048576 {
		t.Fatal("valid OOXML maximum rejected", c, r, e)
	}
	// The valid OOXML domain does not widen our intake resource limits.
	if c <= 100 || r <= 20001 {
		t.Fatal("expected maximum beyond intake caps")
	}
}

func TestXLSXMaximumCoordinatesFailResourceCaps(t *testing.T) {
	for _, row := range []string{`<row r="1"><c r="XFD1"><v>1</v></c></row>`, `<row r="1048576"><c r="XFD1048576"><v>1</v></c></row>`} {
		var b bytes.Buffer
		z := zip.NewWriter(&b)
		for name, body := range map[string]string{"xl/workbook.xml": `<workbook xmlns:r="urn:r"><sheets><sheet name="Data" r:id="r1"/></sheets></workbook>`, "xl/_rels/workbook.xml.rels": `<Relationships><Relationship Id="r1" Target="worksheets/sheet1.xml"/></Relationships>`, "xl/worksheets/sheet1.xml": `<worksheet><sheetData>` + row + `</sheetData></worksheet>`} {
			w, e := z.Create(name)
			if e != nil {
				t.Fatal(e)
			}
			if _, e = w.Write([]byte(body)); e != nil {
				t.Fatal(e)
			}
		}
		if e := z.Close(); e != nil {
			t.Fatal(e)
		}
		if _, e := discoverSource("cap.xlsx", b.Bytes(), nil); e == nil {
			t.Fatal("OOXML maximum escaped smaller intake cap")
		}
	}
}
