// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

import (
	"archive/zip"
	"bytes"
	"context"
	"fmt"
	"mime/multipart"
	"os/exec"
	"strings"
	"testing"
)

func govImportUpload(c *client, filename string, data []byte, fields map[string]string) resp {
	c.e.t.Helper()
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	for k, v := range fields {
		_ = mw.WriteField(k, v)
	}
	fw, _ := mw.CreateFormFile("file", filename)
	fw.Write(data)
	mw.Close()
	return c.raw("POST", "/gov/layouts/import", &buf, mw.FormDataContentType(), map[string]string{"X-CSRF-Token": c.csrf})
}

func docxCell(s string, span int) string {
	pr := ""
	if span > 1 {
		pr = fmt.Sprintf(`<w:tcPr><w:gridSpan w:val="%d"/></w:tcPr>`, span)
	}
	return `<w:tc>` + pr + `<w:p><w:r><w:t>` + xmlEscape(s) + `</w:t></w:r></w:p></w:tc>`
}

func docxTable(rows [][]string) string {
	var b strings.Builder
	b.WriteString("<w:tbl>")
	for _, r := range rows {
		b.WriteString("<w:tr>")
		for _, c := range r {
			b.WriteString(docxCell(c, 1))
		}
		b.WriteString("</w:tr>")
	}
	b.WriteString("</w:tbl>")
	return b.String()
}

func docxPara(s string) string { return `<w:p><w:r><w:t>` + xmlEscape(s) + `</w:t></w:r></w:p>` }

func buildDOCX(t *testing.T, body string) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	add := func(name, s string) {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		w.Write([]byte(s))
	}
	add("[Content_Types].xml", `<?xml version="1.0" encoding="UTF-8"?><Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types"><Default Extension="xml" ContentType="application/xml"/><Override PartName="/word/document.xml" ContentType="application/vnd.openxmlformats-officedocument.wordprocessingml.document.main+xml"/></Types>`)
	add("word/document.xml", `<?xml version="1.0" encoding="UTF-8"?><w:document xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main"><w:body>`+body+`</w:body></w:document>`)
	zw.Close()
	return buf.Bytes()
}

// buildPDF writes a small valid PDF with one page of Helvetica text lines
// placed at the given x positions (pt) on each line.
func buildPDF(lines [][]struct {
	X    float64
	Text string
}) []byte {
	var cs strings.Builder
	y := 800.0
	for _, l := range lines {
		for _, r := range l {
			fmt.Fprintf(&cs, "BT /F1 9 Tf 1 0 0 1 %.1f %.1f Tm (%s) Tj ET\n", r.X, y, strings.NewReplacer("(", "\\(", ")", "\\)").Replace(r.Text))
		}
		y -= 14
	}
	content := cs.String()
	objs := []string{
		"<< /Type /Catalog /Pages 2 0 R >>",
		"<< /Type /Pages /Kids [3 0 R] /Count 1 >>",
		"<< /Type /Page /Parent 2 0 R /MediaBox [0 0 842 842] /Contents 4 0 R /Resources << /Font << /F1 5 0 R >> >> >>",
		fmt.Sprintf("<< /Length %d >>\nstream\n%sendstream", len(content), content),
		"<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica >>",
	}
	var b bytes.Buffer
	b.WriteString("%PDF-1.4\n")
	offs := []int{}
	for i, o := range objs {
		offs = append(offs, b.Len())
		fmt.Fprintf(&b, "%d 0 obj\n%s\nendobj\n", i+1, o)
	}
	x := b.Len()
	fmt.Fprintf(&b, "xref\n0 %d\n0000000000 65535 f \n", len(objs)+1)
	for _, o := range offs {
		fmt.Fprintf(&b, "%010d 00000 n \n", o)
	}
	fmt.Fprintf(&b, "trailer\n<< /Size %d /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n", len(objs)+1, x)
	return b.Bytes()
}

type pdfRun = struct {
	X    float64
	Text string
}

func samplePDF() []byte {
	return buildPDF([][]pdfRun{
		{{200, "FORM XIII REGISTER OF WAGES"}},
		{{200, "Rule 78 (1)"}},
		{{40, "Sl. No."}, {140, "Name of employee"}, {320, "Basic"}, {420, "Gross wages"}, {540, "Net wages paid"}},
		{{40, "1"}, {140, "Asha Rao"}, {320, "12000"}, {420, "15000"}, {540, "14000"}},
	})
}

func TestGovImportFileTypeRejectsWrongAndOldFormats(t *testing.T) {
	for _, c := range []struct {
		name string
		data []byte
		ok   string
	}{
		{"a.xlsx", []byte("PK\x03\x04x"), "xlsx"},
		{"a.docx", []byte("PK\x03\x04x"), "docx"},
		{"a.HTML", []byte("<table></table>"), "html"},
		{"a.htm", []byte("<table></table>"), "html"},
		{"a.pdf", []byte("%PDF-1.7\n"), "pdf"},
		{"a.docx", []byte("not a zip"), ""},
		{"a.pdf", []byte("PK\x03\x04"), ""},
		{"a.html", []byte("PK\x03\x04"), ""},
		{"a.html", []byte("<p>\x00\x01binary"), ""},
		{"a.doc", []byte("\xd0\xcf\x11\xe0"), ""},
		{"a.xlsm", []byte("PK\x03\x04"), ""},
		{"a.exe", []byte("MZ"), ""},
	} {
		got, err := govImportFileType(c.name, c.data)
		if c.ok == "" && err == nil {
			t.Errorf("%s accepted as %s", c.name, got)
		}
		if c.ok != "" && got != c.ok {
			t.Errorf("%s: got %q, %v", c.name, got, err)
		}
	}
}

func TestReadDOCXTablesHeadingsTitleAndSpans(t *testing.T) {
	body := docxPara("FORM XIII") + docxPara("Register of wages") +
		`<w:tbl><w:tr>` + docxCell("Sl. No.", 1) + docxCell("Wages earned", 2) + docxCell("Signature", 1) + `</w:tr>` +
		`<w:tr>` + docxCell("", 1) + docxCell("Basic", 1) + docxCell("Dearness allowance", 1) + docxCell("", 1) + `</w:tr></w:tbl>` +
		docxPara("Second table") + docxTable([][]string{{"Name of employee", "UAN", "ESI insurance number"}, {"A", "1", "2"}}) +
		docxTable([][]string{{"only one cell"}})
	book, err := readDOCXTables(buildDOCX(t, body))
	if err != nil {
		t.Fatal(err)
	}
	if len(book.Order) != 2 {
		t.Fatalf("tables: %v", book.Order)
	}
	rows := book.Sheets["Table 1"]
	if rows[0][0].V != "FORM XIII" || rows[1][0].V != "Register of wages" {
		t.Fatalf("title rows: %+v", rows[:2])
	}
	if hr := govGuessHeadingRow(rows); hr < 3 {
		t.Fatalf("heading row %d", hr)
	}
	g := rows[2]
	if len(g) != 4 || g[1].V != "Wages earned" || g[2].V != "" || g[3].V != "Signature" {
		t.Fatalf("gridSpan not kept: %+v", g)
	}
	t2 := book.Sheets["Table 2"]
	if t2[0][0].V != "Second table" || t2[1][1].V != "UAN" {
		t.Fatalf("table 2: %+v", t2)
	}
	if _, err := readDOCXTables([]byte("PK\x03\x04garbage")); err == nil {
		t.Fatal("corrupt docx accepted")
	}
	if _, err := readDOCXTables(buildDOCX(t, docxPara("no tables here"))); err == nil {
		t.Fatal("docx without tables accepted")
	}
}

func TestReadHTMLTablesStripsScriptsAndUnsafeContent(t *testing.T) {
	src := `<!doctype html><html><head><title>Register of wages</title><script>alert('head')</script></head><body>
<h1>FORM XIII <img src=x onerror=alert(1)></h1>
<script>document.write("<table><tr><th>Injected</th><th>Evil</th></tr></table>")</script>
<style>th{color:red}</style><!-- <table><tr><th>Commented</th><th>out</th></tr></table> -->
<table><caption>Wages for the month</caption>
<thead><tr><th>Sl. No.</th><th colspan="2">Wages earned</th><th onclick="steal()">Net wages paid</th></tr>
<tr><th></th><th>Basic</th><th>D.A.</th><th></th></tr></thead>
<tbody><tr><td>1</td><td>100</td><td>20</td><td><a href="javascript:alert(1)">=HYPERLINK("x")</a></td></tr></tbody></table>
<table><tr><td>layout only</td></tr></table>
<table><tr><th>&lt;script&gt;alert(2)&lt;/script&gt;Name</th><th>Father&#39;s name</th></tr></table>
<iframe src="https://evil.example"></iframe><script>unterminated`
	book, err := readHTMLTables([]byte(src))
	if err != nil {
		t.Fatal(err)
	}
	if len(book.Order) != 2 {
		t.Fatalf("tables: %v", book.Order)
	}
	all := ""
	for _, n := range book.Order {
		for _, r := range book.Sheets[n] {
			for _, c := range r {
				all += c.V + "|"
			}
		}
	}
	for _, bad := range []string{"alert", "Injected", "Commented", "<", ">", "onerror", "steal", "color:red", "=HYPERLINK", "javascript"} {
		if strings.Contains(all, bad) {
			t.Fatalf("unsafe content %q kept: %s", bad, all)
		}
	}
	rows := book.Sheets["Table 1"]
	if rows[0][0].V != "Register of wages" || rows[1][0].V != "FORM XIII" || rows[2][0].V != "Wages for the month" {
		t.Fatalf("titles: %+v", rows[:3])
	}
	h := rows[3]
	if len(h) != 4 || h[1].V != "Wages earned" || h[3].V != "Net wages paid" {
		t.Fatalf("headings: %+v", h)
	}
	if v := book.Sheets["Table 2"][len(book.Sheets["Table 2"])-1][1].V; v != "Father's name" {
		t.Fatalf("entity decode: %q", v)
	}
	if _, err := readHTMLTables([]byte("<p>no table</p>")); err == nil {
		t.Fatal("html without a table accepted")
	}
}

func TestReadPDFTableWithPdftotextAndFallback(t *testing.T) {
	check := func(name string) {
		book, err := readPDFTable(context.Background(), samplePDF())
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		rows := book.Sheets["Table 1"]
		hr := govGuessHeadingRow(rows)
		if hr < 1 {
			t.Fatalf("%s: no heading row: %+v", name, rows)
		}
		var labels []string
		for _, c := range rows[hr-1] {
			labels = append(labels, c.V)
		}
		want := []string{"Sl. No.", "Name of employee", "Basic", "Gross wages", "Net wages paid"}
		if strings.Join(labels, "|") != strings.Join(want, "|") {
			t.Fatalf("%s: headings %q", name, labels)
		}
		if !strings.Contains(rows[0][0].V, "FORM XIII") {
			t.Fatalf("%s: title %+v", name, rows[0])
		}
	}
	if _, err := exec.LookPath("pdftotext"); err == nil {
		check("pdftotext")
	} else {
		t.Log("pdftotext not installed; only the pure-Go fallback is tested")
	}
	orig := govPDFText
	govPDFText = func(_ context.Context, data []byte) (string, error) { return govPDFTextFallback(data) }
	defer func() { govPDFText = orig }()
	check("fallback")
	if _, err := readPDFTable(context.Background(), []byte("%PDF-1.4\n%%EOF")); err == nil {
		t.Fatal("empty PDF accepted")
	}
	if _, err := govPDFTextFallback([]byte("%PDF-1.4 /Encrypt 5 0 R")); err == nil {
		t.Fatal("encrypted PDF accepted")
	}
}

func TestGovImportEndpointAllFormats(t *testing.T) {
	e := newGovEnv(t)
	author := e.persona("author.demo@records.example")

	// .xlsx: unchanged two-step flow (list sheets, then create)
	book, err := writeXLSX([]xlsxSheet{{Name: "Wages", Rows: [][]string{{"FORM XIII"}, {"Sl. No.", "Name of employee", "Basic", "Net wages paid"}, {"1", "A", "10", "9"}}}})
	if err != nil {
		t.Fatal(err)
	}
	r := govImportUpload(author, "owner.xlsx", book, nil)
	if r.Status != 200 || !strings.Contains(string(r.Body), `"sheets"`) || strings.Contains(string(r.Body), "file_type") {
		t.Fatalf("xlsx list: %d %s", r.Status, r.Body)
	}
	r = govImportUpload(author, "owner.xlsx", book, map[string]string{"sheet": "Wages", "heading_row": "2"})
	var l layoutResp
	decodeInto(t, r, &l)
	if r.Status != 201 || len(l.Draft.Entry.Columns) != 4 || l.Draft.Entry.Columns[1].Binding != "emp.name" || l.Draft.Entry.Columns[0].Cell != "A2" {
		t.Fatalf("xlsx create: %d %s", r.Status, r.Body)
	}

	// .docx with one table: created straight away, bindings suggested
	docx := buildDOCX(t, docxPara("Register of wages")+docxTable([][]string{{"Sl. No.", "Name of employee", "Father's / husband's name", "Net wages paid"}, {"1", "A", "B", "9"}}))
	r = govImportUpload(author, "owner.docx", docx, nil)
	decodeInto(t, r, &l)
	if r.Status != 201 || len(l.Draft.Entry.Columns) != 4 || l.Draft.Entry.Title != "Register of wages" || l.Draft.Entry.Columns[2].Binding != "emp.father_or_spouse" {
		t.Fatalf("docx create: %d %s", r.Status, r.Body)
	}
	if !strings.Contains(string(r.Body), `"file_type":"docx"`) {
		t.Fatalf("docx origin: %s", r.Body)
	}

	// .docx with two tables: the tables are listed for a choice
	docx2 := buildDOCX(t, docxTable([][]string{{"Sl. No.", "Name of employee"}})+docxTable([][]string{{"UAN", "Basic"}}))
	r = govImportUpload(author, "two.docx", docx2, nil)
	if r.Status != 200 || !strings.Contains(string(r.Body), "Table 2") || !strings.Contains(string(r.Body), `"file_type":"docx"`) {
		t.Fatalf("docx list: %d %s", r.Status, r.Body)
	}
	r = govImportUpload(author, "two.docx", docx2, map[string]string{"sheet": "Table 2"})
	decodeInto(t, r, &l)
	if r.Status != 201 || l.Draft.Entry.Columns[0].Binding != "emp.uan" {
		t.Fatalf("docx table 2: %d %s", r.Status, r.Body)
	}

	// .html: scripts stripped, one table created directly
	html := `<html><head><title>Wages</title></head><body><script>alert(1)</script><table><tr><th>Sl. No.</th><th>Name of employee<script>x()</script></th><th>Gross wages</th></tr></table></body></html>`
	r = govImportUpload(author, "owner.html", []byte(html), nil)
	decodeInto(t, r, &l)
	if r.Status != 201 || len(l.Draft.Entry.Columns) != 3 || strings.Contains(string(r.Body), "alert") || l.Draft.Entry.Columns[2].Binding != "calc.total_earnings" {
		t.Fatalf("html create: %d %s", r.Status, r.Body)
	}

	// .pdf: always listed first so the heading row is confirmed
	r = govImportUpload(author, "owner.pdf", samplePDF(), nil)
	if r.Status != 200 || !strings.Contains(string(r.Body), `"file_type":"pdf"`) {
		t.Fatalf("pdf list: %d %s", r.Status, r.Body)
	}
	r = govImportUpload(author, "owner.pdf", samplePDF(), map[string]string{"sheet": "Table 1"})
	decodeInto(t, r, &l)
	if r.Status != 201 || len(l.Draft.Entry.Columns) != 5 || l.Draft.Entry.Columns[4].Binding != "month.net_paid" {
		t.Fatalf("pdf create: %d %s", r.Status, r.Body)
	}

	// rejections: corrupt, wrong type, old .doc, oversized
	for _, c := range []struct {
		name string
		data []byte
		code int
	}{
		{"bad.docx", []byte("PK\x03\x04broken"), 422},
		{"bad.pdf", []byte("hello"), 422},
		{"bad.doc", []byte("\xd0\xcf\x11\xe0"), 422},
		{"bad.html", []byte("<p>no table</p>"), 422},
		{"bad.txt", []byte("x"), 422},
		{"big.pdf", append([]byte("%PDF-1.4\n"), bytes.Repeat([]byte("x"), govMaxImportBytes+10)...), 0},
	} {
		r := govImportUpload(author, c.name, c.data, nil)
		if c.code == 0 {
			if r.Status != 413 && r.Status != 400 {
				t.Fatalf("%s: %d %s", c.name, r.Status, r.Body)
			}
			continue
		}
		if r.Status != c.code {
			t.Fatalf("%s: %d %s", c.name, r.Status, r.Body)
		}
	}
}
