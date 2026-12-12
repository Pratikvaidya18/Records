package main

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"os"
	"strings"
	"testing"
)

func qaBook(t *testing.T, row, rel string) []byte {
	var b bytes.Buffer
	z := zip.NewWriter(&b)
	if rel == "" {
		rel = `<Relationship Id="r1" Target="worksheets/sheet1.xml"/>`
	}
	for n, s := range map[string]string{"xl/workbook.xml": `<workbook xmlns:r="urn:r"><sheets><sheet name="Data" r:id="r1"/></sheets></workbook>`, "xl/_rels/workbook.xml.rels": `<Relationships>` + rel + `</Relationships>`, "xl/worksheets/sheet1.xml": `<worksheet><sheetData>` + row + `</sheetData></worksheet>`} {
		w, _ := z.Create(n)
		w.Write([]byte(s))
	}
	z.Close()
	return b.Bytes()
}
func TestQARejectCoordinateAliases(t *testing.T) {
	for _, alias := range []string{"A01", "A+1", "GKGWBYLWRXTLPQ1"} {
		t.Run(alias, func(t *testing.T) {
			raw := qaBook(t, `<row r="1"><c r="A1" t="inlineStr"><is><t>Original</t></is></c><c r="`+alias+`" t="inlineStr"><is><t>Overwrite</t></is></c></row>`, "")
			d, e := discoverSource("x.xlsx", raw, nil)
			if e == nil {
				t.Fatalf("coordinate alias silently overwrote source: %#v", d.Sheets[0].Rows)
			}
		})
	}
}
func TestQAFingerprint(t *testing.T) {
	d := discoverCSV(t, "ID,Name\n1,A")
	o, e := confirmSource(d, SelectionRequest{FileHash: d.FileHash, GridHash: d.GridHash, SheetHashes: sheetBindings(d), Confirmed: true, Tables: []HeaderSelection{{SheetID: "sheet-1", HeaderRow: 1, FirstDataRow: 2, LastDataRow: 2, FirstColumn: 1, LastColumn: 2}}})
	if e != nil {
		t.Fatal(e)
	}
	if o[0].Table.Fingerprint == "" {
		t.Fatal("no schema/selection fingerprint emitted")
	}
}
func TestQATotalIdentityNotSilentlyLost(t *testing.T) {
	for _, data := range []string{"ID,Name\nTotal,Alice", "ID,Name\n001,Total"} {
		d := discoverCSV(t, data)
		o, e := confirmSource(d, SelectionRequest{FileHash: d.FileHash, GridHash: d.GridHash, SheetHashes: sheetBindings(d), Confirmed: true, Tables: []HeaderSelection{{SheetID: "sheet-1", HeaderRow: 1, FirstDataRow: 2, LastDataRow: 2, FirstColumn: 1, LastColumn: 2}}})
		if e == nil && len(o[0].Table.Rows) != 1 {
			t.Fatal("identity silently lost")
		}
		t.Logf("legitimate Total outcome: %v", e)
	}
}
func TestQAUnknownCanonicalNeverMapped(t *testing.T) {
	d, e := discoverSource("x.csv", []byte("Foo,Bar\na,b"), map[string][]string{"foo": {"unknown_canonical"}, "bar": {"emp_code"}})
	if e != nil {
		t.Fatal(e)
	}
	o, e := confirmSource(d, SelectionRequest{FileHash: d.FileHash, GridHash: d.GridHash, SheetHashes: sheetBindings(d), Confirmed: true, Tables: []HeaderSelection{{SheetID: "sheet-1", HeaderRow: 1, FirstDataRow: 2, LastDataRow: 2, FirstColumn: 1, LastColumn: 2}}})
	if e != nil {
		t.Fatal(e)
	}
	if len(o[0].Table.Mappings) > 0 || o[0].Table.Approved || o[0].Table.Grain != "" {
		t.Fatal("suggestions activated")
	}
}
func TestQARepository150Candidates(t *testing.T) {
	raw, e := os.ReadFile("testdata/synonym-candidates.json")
	if e != nil {
		t.Fatal(e)
	}
	var j struct {
		Status string
		Rows   []map[string]interface{}
	}
	if e = json.Unmarshal(raw, &j); e != nil {
		t.Fatal(e)
	}
	if len(j.Rows) != 150 || !strings.Contains(j.Status, "candidates_only") {
		t.Fatalf("status %s rows %d", j.Status, len(j.Rows))
	}
}
func TestQAEscapedFormulaRejected(t *testing.T) {
	raw := qaBook(t, `<row r="1"><c r="A1"><f>&#83;UM(A2)</f><v>5</v></c></row>`, "")
	if _, e := discoverSource("x.xlsx", raw, nil); e == nil {
		t.Fatal("escaped formula accepted")
	}
}
func TestQADuplicateRelationshipRejected(t *testing.T) {
	raw := qaBook(t, `<row r="1"><c r="A1"><v>1</v></c></row>`, `<Relationship Id="r1" Target="missing.xml"/><Relationship Id="r1" Target="worksheets/sheet1.xml"/>`)
	if _, e := discoverSource("x.xlsx", raw, nil); e == nil {
		t.Fatal("duplicate relationship identity accepted with silent overwrite")
	}
}
func TestQAFieldHelpRequiresDisposition(t *testing.T) {
	d, e := discoverSource("x.xlsx", syntheticBook(t, false), nil)
	if e != nil {
		t.Fatal(e)
	}
	req := SelectionRequest{FileHash: d.FileHash, GridHash: d.GridHash, SheetHashes: sheetBindings(d), Confirmed: true, Tables: []HeaderSelection{{SheetID: "sheet-2", HeaderRow: 5, FirstDataRow: 6, LastDataRow: 6, FirstColumn: 1, LastColumn: 2}}, ExcludedRows: []ExcludedSourceRow{{"sheet-2", 1, "title"}}}
	if _, e = confirmSource(d, req); e == nil {
		t.Fatal("Field Help silently omitted")
	}
	req.ExcludedRows = append(req.ExcludedRows, ExcludedSourceRow{"sheet-1", 1, "help"}, ExcludedSourceRow{"sheet-1", 5, "help"}, ExcludedSourceRow{"sheet-1", 6, "help"})
	if _, e = confirmSource(d, req); e != nil {
		t.Fatal(e)
	}
}
func TestQAExactValuesAndConcurrentConfirm(t *testing.T) {
	d := discoverCSV(t, "ID,Name,Name\n001, Alice ,X\n\n001, Alice ,X\n002,Bob,Y")
	req := SelectionRequest{FileHash: d.FileHash, GridHash: d.GridHash, SheetHashes: sheetBindings(d), Confirmed: true, Tables: []HeaderSelection{{SheetID: "sheet-1", HeaderRow: 1, FirstDataRow: 2, LastDataRow: 5, FirstColumn: 1, LastColumn: 3}}}
	done := make(chan bool, 8)
	for n := 0; n < 8; n++ {
		go func() {
			defer func() { done <- true }()
			o, e := confirmSource(d, req)
			if e != nil {
				t.Error(e)
				return
			}
			r := o[0].Table.Rows
			if len(r) != 3 || r[0].RowNumber != 2 || r[1].RowNumber != 4 || r[2].RowNumber != 5 || r[0].Values["column_1"] != "001" || r[0].Values["column_2"] != " Alice " || r[0].Values["column_3"] != "X" {
				t.Error("values or lineage changed")
			}
		}()
	}
	for n := 0; n < 8; n++ {
		<-done
	}
}
func qaRewrite(t *testing.T, raw []byte, extraName, extraBody string) []byte {
	zr, _ := zip.NewReader(bytes.NewReader(raw), int64(len(raw)))
	var b bytes.Buffer
	zw := zip.NewWriter(&b)
	for _, f := range zr.File {
		r, _ := f.Open()
		var body bytes.Buffer
		body.ReadFrom(r)
		r.Close()
		w, _ := zw.Create(f.Name)
		w.Write(body.Bytes())
	}
	w, _ := zw.Create(extraName)
	w.Write([]byte(extraBody))
	zw.Close()
	return b.Bytes()
}
func TestQAZIPSafetyControls(t *testing.T) {
	raw := qaBook(t, `<row r="1"><c r="A1"><v>1</v></c></row>`, "")
	for _, tc := range []struct{ name, body string }{{"xl/workbook.xml", "<workbook/>"}, {"xl/vbaProject.bin", "x"}, {"xl/embeddings/object.bin", "x"}, {"xl/externalLinks/a.xml", "x"}, {"_rels/a.rels", `<Relationships><Relationship TargetMode="&#69;xternal"/></Relationships>`}, {"large.xml", strings.Repeat("x", (16<<20)+1)}} {
		t.Run(tc.name, func(t *testing.T) {
			if _, e := discoverSource("x.xlsx", qaRewrite(t, raw, tc.name, tc.body), nil); e == nil {
				t.Fatal("unsafe ZIP accepted")
			}
		})
	}
}
func qaRequest(d *SourceDiscovery) SelectionRequest {
	return SelectionRequest{FileHash: d.FileHash, GridHash: d.GridHash, SheetHashes: sheetBindings(d), Confirmed: true, Tables: []HeaderSelection{{SheetID: "sheet-1", HeaderRow: 1, FirstDataRow: 2, LastDataRow: len(d.Sheets[0].Rows), FirstColumn: 1, LastColumn: 2}}}
}
func TestQATotalExplicitKeep(t *testing.T) {
	for _, data := range []string{"ID,Name\nTotal,Alice", "ID,Name\n001,Total"} {
		d := discoverCSV(t, data)
		r := qaRequest(d)
		if _, e := confirmSource(d, r); e == nil {
			t.Fatal("unreviewed Total accepted")
		}
		r.ReviewedDataRows = []ExcludedSourceRow{{"sheet-1", 2, "Verified employee identity, retain data"}}
		o, e := confirmSource(d, r)
		if e != nil {
			t.Fatal(e)
		}
		if len(o[0].Table.Rows) != 1 || o[0].Table.Rows[0].Values["column_1"] != d.Sheets[0].Rows[1][0] || o[0].Table.Rows[0].Values["column_2"] != d.Sheets[0].Rows[1][1] {
			t.Fatal("Total identity not preserved")
		}
		r.ExcludedRows = r.ReviewedDataRows
		if _, e = confirmSource(d, r); e == nil {
			t.Fatal("conflicting retain/exclude accepted")
		}
	}
}
func TestQAAllMissingRowsBatched(t *testing.T) {
	s := "Title\nMetadata\n\nID,Name\n1,A\nExtra\nFooter"
	d := discoverCSV(t, s)
	r := qaRequest(d)
	r.Tables = []HeaderSelection{{SheetID: "sheet-1", HeaderRow: 4, FirstDataRow: 5, LastDataRow: 5, FirstColumn: 1, LastColumn: 2}}
	_, e := confirmSource(d, r)
	m, ok := e.(*UnaccountedSourceError)
	if !ok || len(m.Rows) != 4 {
		t.Fatalf("did not return complete batch: %#v", e)
	}
	for _, row := range m.Rows {
		r.ExcludedRows = append(r.ExcludedRows, ExcludedSourceRow{row.SheetID, row.Row, "Reviewed metadata/footer"})
	}
	if _, e = confirmSource(d, r); e != nil {
		t.Fatal(e)
	}
}
func TestQAStaleGridAndSheet(t *testing.T) {
	for _, kind := range []string{"missing_grid", "missing_sheet", "wrong_sheet", "mutated_cell", "mutated_label", "mutated_name", "mutated_order", "schema_version"} {
		t.Run(kind, func(t *testing.T) {
			d := discoverCSV(t, "ID,Name\n1,A\n2,B")
			r := qaRequest(d)
			switch kind {
			case "missing_grid":
				r.GridHash = ""
			case "missing_sheet":
				r.SheetHashes = nil
			case "wrong_sheet":
				r.SheetHashes["sheet-1"] = "other"
			case "mutated_cell":
				d.Sheets[0].Rows[1][0] = "2"
			case "mutated_label":
				d.Sheets[0].Rows[0][1] = "Other"
			case "mutated_name":
				d.Sheets[0].Name = "Changed"
			case "mutated_order":
				d.Sheets[0].Rows[1], d.Sheets[0].Rows[2] = d.Sheets[0].Rows[2], d.Sheets[0].Rows[1]
			case "schema_version":
				d.Version = "v2"
			}
			if _, e := confirmSource(d, r); e == nil {
				t.Fatal("stale selection accepted")
			}
		})
	}
}
func TestQAFingerprintRangeAndReviewBinding(t *testing.T) {
	d := discoverCSV(t, "ID,Name\n1,A\n2,B")
	r := qaRequest(d)
	a, e := confirmSource(d, r)
	if e != nil {
		t.Fatal(e)
	}
	r.Tables[0].LastDataRow = 2
	r.ExcludedRows = []ExcludedSourceRow{{"sheet-1", 3, "second batch"}}
	b, e := confirmSource(d, r)
	if e != nil {
		t.Fatal(e)
	}
	if a[0].Table.Fingerprint == b[0].Table.Fingerprint {
		t.Fatal("range/exclusion change reused fingerprint")
	}
	r.ExcludedRows[0].Reason = "different review reason"
	c, e := confirmSource(d, r)
	if e != nil {
		t.Fatal(e)
	}
	if b[0].Table.Fingerprint == c[0].Table.Fingerprint {
		t.Fatal("review decision not bound")
	}
}
func TestQADuplicateSheetIdentitiesRejected(t *testing.T) {
	for _, sheets := range []string{`<sheet name="One" r:id="r1"/><sheet name="Two" r:id="r1"/>`, `<sheet name="One" r:id="r1"/><sheet name="One" r:id="r2"/>`, `<sheet name="One" r:id="r1"/><sheet name="Two" r:id="r2"/>`} {
		var b bytes.Buffer
		z := zip.NewWriter(&b)
		parts := map[string]string{"xl/workbook.xml": `<workbook xmlns:r="urn:r"><sheets>` + sheets + `</sheets></workbook>`, "xl/_rels/workbook.xml.rels": `<Relationships><Relationship Id="r1" Target="worksheets/sheet1.xml"/><Relationship Id="r2" Target="worksheets/sheet1.xml"/></Relationships>`, "xl/worksheets/sheet1.xml": `<worksheet><sheetData><row r="1"><c r="A1"><v>1</v></c></row></sheetData></worksheet>`}
		for n, s := range parts {
			w, _ := z.Create(n)
			w.Write([]byte(s))
		}
		z.Close()
		if _, e := discoverSource("x.xlsx", b.Bytes(), nil); e == nil {
			t.Fatal("duplicate worksheet identity accepted")
		}
	}
}
