// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.
package platform

// Reader defects found by the live-data regression (docs/project/LIVE_REGRESSION.md).
// Every workbook here is built from made-up values.

import (
	"archive/zip"
	"bytes"
	"testing"
)

func liveRegressionBook(t *testing.T, sheetXML, sharedXML string, extra map[string]string) []byte {
	t.Helper()
	parts := map[string]string{
		"[Content_Types].xml": `<?xml version="1.0" encoding="UTF-8"?><Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types">` +
			`<Default Extension="xml" ContentType="application/xml"/><Default Extension="bin" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.printerSettings"/>` +
			`<Override PartName="/xl/workbook.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.sheet.main+xml"/></Types>`,
		"xl/workbook.xml": `<?xml version="1.0" encoding="UTF-8"?><workbook xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main" ` +
			`xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships"><sheets><sheet name="Pay" sheetId="1" r:id="rId1"/></sheets></workbook>`,
		"xl/_rels/workbook.xml.rels": `<?xml version="1.0" encoding="UTF-8"?><Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">` +
			`<Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/worksheet" Target="worksheets/sheet1.xml"/></Relationships>`,
		"xl/worksheets/sheet1.xml": `<?xml version="1.0" encoding="UTF-8"?><worksheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main"><sheetData>` + sheetXML + `</sheetData></worksheet>`,
	}
	if sharedXML != "" {
		parts["xl/sharedStrings.xml"] = `<?xml version="1.0" encoding="UTF-8"?><sst xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main">` + sharedXML + `</sst>`
	}
	for k, v := range extra {
		parts[k] = v
	}
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for name, body := range parts {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write([]byte(body)); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

const liveRegressionSheet = `<row r="1"><c r="A1" t="s"><v>0</v></c><c r="B1" t="s"><v>1</v></c></row>` +
	`<row r="2"><c r="A2" t="s"><v>2</v></c><c r="B2"><v>1000</v></c></row>`

const liveRegressionShared = `<si><t>Emp Code</t></si><si><t>Basic</t></si><si><t>SYN001</t></si>`

// Excel writes xl/printerSettings/printerSettingsN.bin whenever a print setup
// is saved. Most real payroll workbooks carry one; it is not a macro.
func TestReadXLSXAcceptsPrinterSettingsPart(t *testing.T) {
	data := liveRegressionBook(t, liveRegressionSheet, liveRegressionShared,
		map[string]string{"xl/printerSettings/printerSettings1.bin": "\x00\x01synthetic-devmode"})
	book, err := readXLSX(data)
	if err != nil {
		t.Fatalf("workbook with printer settings rejected: %v", err)
	}
	if got := book.Sheets["Pay"][1][0].V; got != "SYN001" {
		t.Fatalf("A2 = %q", got)
	}
}

// Real macro, embedding and ActiveX parts are still refused, including a .bin
// placed under a printerSettings sub-folder or outside it.
func TestReadXLSXStillRefusesCodeAndEmbeddings(t *testing.T) {
	for _, part := range []string{"xl/vbaProject.bin", "xl/embeddings/oleObject1.bin", "xl/activeX/activeX1.xml",
		"xl/printerSettings/nested/x.bin", "xl/media/printerSettings1.bin", "customXml/printerSettings/printerSettings1.bin"} {
		data := liveRegressionBook(t, liveRegressionSheet, liveRegressionShared, map[string]string{part: "synthetic"})
		if _, err := readXLSX(data); err != errMacro {
			t.Errorf("%s: err = %v, want errMacro", part, err)
		}
	}
}

// <c t="s"></c> (a shared-string cell with no index) is an empty cell in
// Excel and LibreOffice; some HR report exports write it for blank cells.
func TestReadXLSXEmptySharedStringCellIsBlank(t *testing.T) {
	sheet := liveRegressionSheet + `<row r="3"><c r="A3" s="3" t="s"></c><c r="B3"><v>0</v></c></row>`
	book, err := readXLSX(liveRegressionBook(t, sheet, liveRegressionShared, nil))
	if err != nil {
		t.Fatalf("empty shared-string cell rejected: %v", err)
	}
	row := book.Sheets["Pay"][2]
	if row[0].V != "" || row[1].V != "0" || !row[1].Numeric {
		t.Fatalf("row 3 = %+v", row)
	}
	// An index outside the table is still an error.
	bad := liveRegressionSheet + `<row r="3"><c r="A3" t="s"><v>9</v></c></row>`
	if _, err := readXLSX(liveRegressionBook(t, bad, liveRegressionShared, nil)); err == nil {
		t.Fatal("out-of-range shared string index accepted")
	}
}
