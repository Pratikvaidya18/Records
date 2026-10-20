// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func (c *client) uploadField(path, filename string, data []byte, fields map[string]string) resp {
	c.e.t.Helper()
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	for k, v := range fields {
		_ = mw.WriteField(k, v)
	}
	fw, _ := mw.CreateFormFile("file", filename)
	fw.Write(data)
	mw.Close()
	return c.raw("POST", path, &buf, mw.FormDataContentType(), map[string]string{"X-CSRF-Token": c.csrf})
}

func intakeTestZip(t *testing.T, files map[string]string, encrypt bool) []byte {
	t.Helper()
	b := hZipBytes(t, files)
	if encrypt { // set the "encrypted" flag on every entry, as a password-protected ZIP has
		for _, sig := range [][]byte{[]byte("PK\x03\x04"), []byte("PK\x01\x02")} {
			off := 6
			if sig[2] == 1 {
				off = 8
			}
			for i := 0; ; {
				j := bytes.Index(b[i:], sig)
				if j < 0 {
					break
				}
				b[i+j+off] |= 1
				i += j + 4
			}
		}
	}
	return b
}

func intakeCode(t *testing.T, r resp) string {
	t.Helper()
	var m map[string]any
	_ = json.Unmarshal(r.Body, &m)
	s, _ := m["code"].(string)
	return s
}

func TestIntakePasswordProtectedFilesAreNamed(t *testing.T) {
	e := returnsEnv(t)
	admin := e.login(bulkCompanyAdmin, DemoPassword)
	cfb := append(append([]byte{}, intakeCFBMagic...), make([]byte, 504)...)
	cfb = append(cfb, utf16le("EncryptedPackage")...)
	cases := map[string][]byte{
		"payroll.xlsx": cfb,
		"zipped.xlsx":  intakeTestZip(t, map[string]string{"xl/workbook.xml": "<workbook/>"}, true),
		"report.pdf":   []byte("%PDF-1.4\n1 0 obj << /Filter /Standard >> endobj trailer << /Encrypt 1 0 R >>\n%%EOF"),
	}
	for name, data := range cases {
		for _, path := range []string{"/datasets/upload", "/mapping/uploads", "/bulk/synonyms/imports", "/onboarding/imports"} {
			r := admin.uploadField(path, name, data, nil)
			if r.Status != http.StatusUnprocessableEntity || intakeCode(t, r) != "password_protected" || !strings.Contains(string(r.Body), "never asks for file passwords") {
				t.Fatalf("%s to %s: %d %s", name, path, r.Status, r.Body)
			}
		}
	}
}

func TestIntakeDOCXAndHTMLTablesFlowIntoTheUpload(t *testing.T) {
	e := returnsEnv(t)
	admin := e.login(bulkCompanyAdmin, DemoPassword)
	cell := func(v string) string { return `<w:tc><w:p><w:r><w:t>` + v + `</w:t></w:r></w:p></w:tc>` }
	doc := `<?xml version="1.0"?><w:document xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main"><w:body>` +
		`<w:p><w:r><w:t>Synthetic synonym list</w:t></w:r></w:p><w:tbl>` +
		`<w:tr>` + cell("Header Label") + cell("Field") + `</w:tr><w:tr>` + cell("Desig Title") + cell("designation") + `</w:tr>` +
		`<w:tr>` + cell("Emp Dept Name") + cell("department") + `</w:tr></w:tbl></w:body></w:document>`
	docx := intakeTestZip(t, map[string]string{"[Content_Types].xml": hDocxCT, "word/document.xml": doc}, false)
	r := admin.uploadField("/bulk/synonyms/imports", "synonyms.docx", docx, map[string]string{"expected_rows": "2"})
	if r.Status != http.StatusAccepted {
		t.Fatalf("docx: %d %s", r.Status, r.Body)
	}
	m := r.json(t)
	in := m["intake"].(map[string]any)
	if in["converted_from"] != "docx" || in["control_totals"].(map[string]any)["status"] != "matched" {
		t.Fatalf("intake %v", in)
	}
	if h := r.Header.Get("X-Records-Intake"); !strings.Contains(h, `"converted_from":"docx"`) {
		t.Fatalf("header %q", h)
	}
	job := admin.bulkWait("synonyms", m["id"].(string), "queued", "validating")
	if job["status"] != "ready" || bulkCount(job, "add") != 2 {
		t.Fatalf("docx job %v", job)
	}
	html := `<!doctype html><html><head><script>document.write("<table><tr><td>Evil</td><td>x</td></tr></table>")</script><style>td{}</style></head><body>
<p>Synthetic</p><table><tr><th>Header Label</th><th>Field</th></tr><tr><td>Desig&nbsp;Title</td><td>designation</td></tr></table></body></html>`
	r = admin.uploadField("/bulk/synonyms/imports", "synonyms.html", []byte(html), nil)
	if r.Status != http.StatusAccepted {
		t.Fatalf("html: %d %s", r.Status, r.Body)
	}
	job = admin.bulkWait("synonyms", r.json(t)["id"].(string), "queued", "validating")
	if job["status"] != "ready" || bulkCount(job, "add") != 1 || strings.Contains(fmt.Sprint(job["results"]), "Evil") {
		t.Fatalf("html job %v", job)
	}
	// the mapping flow receives the converted workbook too
	r = admin.uploadField("/mapping/uploads", "client.docx", docx, nil)
	if r.Status >= 300 || r.json(t)["intake"].(map[string]any)["converted_from"] != "docx" {
		t.Fatalf("mapping docx: %d %s", r.Status, r.Body)
	}
}

// intakeTextPDF writes a one-page PDF whose text lines are set in Courier.
func intakeTextPDF(lines []string) []byte {
	var content bytes.Buffer
	content.WriteString("BT /F1 10 Tf 12 TL 40 780 Td\n")
	for _, l := range lines {
		l = strings.NewReplacer(`\`, `\\`, "(", `\(`, ")", `\)`).Replace(l)
		content.WriteString("(" + l + ") Tj T*\n")
	}
	content.WriteString("ET\n")
	objs := []string{
		"<< /Type /Catalog /Pages 2 0 R >>",
		"<< /Type /Pages /Kids [3 0 R] /Count 1 >>",
		"<< /Type /Page /Parent 2 0 R /MediaBox [0 0 612 842] /Resources << /Font << /F1 4 0 R >> >> /Contents 5 0 R >>",
		"<< /Type /Font /Subtype /Type1 /BaseFont /Courier >>",
		fmt.Sprintf("<< /Length %d >>\nstream\n%sendstream", content.Len(), content.String()),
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

func TestIntakeTextPDFTableAndScans(t *testing.T) {
	if _, err := exec.LookPath("pdftotext"); err != nil {
		t.Skip("pdftotext not installed")
	}
	e := returnsEnv(t)
	admin := e.login(bulkCompanyAdmin, DemoPassword)
	pdf := intakeTextPDF([]string{"Synthetic synonyms (page 1)", "", "Header Label        Field", "Desig Title         designation", "Emp Dept Name       department", "", "", "End of list"})
	r := admin.uploadField("/bulk/synonyms/imports", "synonyms.pdf", pdf, nil)
	if r.Status != http.StatusAccepted {
		t.Fatalf("pdf: %d %s", r.Status, r.Body)
	}
	m := r.json(t)
	if in := m["intake"].(map[string]any); in["converted_from"] != "pdf" || in["source_pages"] == nil {
		t.Fatalf("pdf intake %v", in)
	}
	job := admin.bulkWait("synonyms", m["id"].(string), "queued", "validating")
	if job["status"] != "ready" || bulkCount(job, "add") != 2 {
		t.Fatalf("pdf job %v", job)
	}
	// a PDF without a text layer and an image need OCR
	blank := intakeTextPDF(nil)
	for name, data := range map[string][]byte{"scan.pdf": blank, "photo.png": append([]byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n'}, make([]byte, 64)...)} {
		r := admin.uploadField("/datasets/upload", name, data, nil)
		if r.Status != http.StatusUnprocessableEntity || intakeCode(t, r) != "ocr_unavailable" {
			t.Fatalf("%s: %d %s", name, r.Status, r.Body)
		}
	}
}

func TestIntakeLegacyWorkbooksNeedThePinnedConverter(t *testing.T) {
	e := returnsEnv(t)
	admin := e.login(bulkCompanyAdmin, DemoPassword)
	t.Setenv("RECORDS_SOFFICE_PATH", "")
	t.Setenv("RECORDS_SOFFICE_SHA256", "")
	xlsb := intakeTestZip(t, map[string]string{"[Content_Types].xml": "<Types/>", "xl/workbook.bin": "binary"}, false)
	xls := append(append([]byte{}, intakeCFBMagic...), make([]byte, 504)...)
	xls = append(xls, utf16le("Workbook")...)
	for name, data := range map[string][]byte{"old.xls": xls, "binary.xlsb": xlsb} {
		r := admin.uploadField("/bulk/synonyms/imports", name, data, nil)
		if r.Status != http.StatusUnprocessableEntity || intakeCode(t, r) != "conversion_unavailable" || !strings.Contains(string(r.Body), "save the file as .xlsx") {
			t.Fatalf("%s: %d %s", name, r.Status, r.Body)
		}
	}
}

func TestIntakeLegacyXLSConvertedByLibreOffice(t *testing.T) {
	bin, err := exec.LookPath("soffice")
	if err != nil || testing.Short() {
		t.Skip("LibreOffice not installed (or -short)")
	}
	resolved, _ := filepath.EvalSymlinks(bin)
	f, err := os.Open(resolved)
	if err != nil {
		t.Skip(err)
	}
	h := sha256.New()
	io.Copy(h, f)
	f.Close()
	t.Setenv("RECORDS_SOFFICE_PATH", bin)
	t.Setenv("RECORDS_SOFFICE_SHA256", hex.EncodeToString(h.Sum(nil)))
	// make a synthetic .xls from an .xlsx with the same LibreOffice
	dir := t.TempDir()
	src, _ := writeXLSX([]xlsxSheet{{Name: "Synonyms", Rows: [][]string{{"Header Label", "Field"}, {"Desig Title", "designation"}}}})
	os.WriteFile(filepath.Join(dir, "in.xlsx"), src, 0o600)
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	for i := 0; i < 2; i++ {
		intakeRun(ctx, dir, []string{"PATH=/usr/bin:/bin", "HOME=" + dir}, resolved, "--headless", "--norestore",
			"-env:UserInstallation=file://"+filepath.Join(dir, "p"), "--convert-to", "xls", "--outdir", dir, filepath.Join(dir, "in.xlsx"))
		if _, err := os.Stat(filepath.Join(dir, "in.xls")); err == nil {
			break
		}
	}
	xls, err := os.ReadFile(filepath.Join(dir, "in.xls"))
	if err != nil {
		t.Skip("LibreOffice could not write .xls here")
	}
	if intakeSniff("in.xls", xls) != "xls" {
		t.Fatalf("sniff %q", intakeSniff("in.xls", xls))
	}
	e := returnsEnv(t)
	admin := e.login(bulkCompanyAdmin, DemoPassword)
	r := admin.uploadField("/bulk/synonyms/imports", "legacy.xls", xls, nil)
	if r.Status != http.StatusAccepted || r.json(t)["intake"].(map[string]any)["converted_from"] != "xls" {
		t.Fatalf("xls: %d %s", r.Status, r.Body)
	}
	job := admin.bulkWait("synonyms", r.json(t)["id"].(string), "queued", "validating")
	if job["status"] != "ready" || bulkCount(job, "add") != 1 {
		t.Fatalf("xls job %v", job)
	}
}

func TestIntakeControlTotalsOnEveryUpload(t *testing.T) {
	e := returnsEnv(t)
	admin := e.login(bulkCompanyAdmin, DemoPassword)
	wb := importWorkbook(t, nil, [][]string{locRowOf("CT01", "Synthetic control site", "", "560038", "", "shop", "")}, nil, nil)
	r := admin.uploadField("/onboarding/imports", "onboarding.xlsx", wb, map[string]string{"expected_rows": "Locations=2"})
	if r.Status != http.StatusUnprocessableEntity || intakeCode(t, r) != "control_totals_mismatch" || !strings.Contains(string(r.Body), "expected 2 rows, read 1") {
		t.Fatalf("mismatch: %d %s", r.Status, r.Body)
	}
	if list := admin.do("GET", "/onboarding/imports", nil).json(t)["items"].([]any); len(list) != 0 {
		t.Fatalf("a refused upload started an import: %v", list)
	}
	r = admin.uploadField("/onboarding/imports", "onboarding.xlsx", wb, map[string]string{"expected_rows": "Locations=1"})
	if r.Status != http.StatusAccepted || !strings.Contains(r.Header.Get("X-Records-Intake"), `"status":"matched"`) {
		t.Fatalf("match: %d %s %q", r.Status, r.Body, r.Header.Get("X-Records-Intake"))
	}
	if r := admin.uploadField("/onboarding/imports", "onboarding.xlsx", wb, map[string]string{"expected_rows": "lots"}); r.Status != 400 {
		t.Fatalf("bad expected_rows: %d", r.Status)
	}
	// money totals per sheet: amounts in money columns are summed exactly
	pay, _ := writeXLSX([]xlsxSheet{{Name: "Monthly", Rows: [][]string{{"Employee Code", "Gross Wages", "Net Pay", "Days Worked", "Pay Date"},
		{"S1", "15000.25", "14000", "26", "2026-09-30"}, {"S2", "1,000.25", "900", "25", "2026-09-30"}}}, {Name: "README", Rows: [][]string{{"x"}}}})
	ct := intakeControlTotals("pay.xlsx", pay)
	if ct.Rows != 2 || len(ct.Sheets) != 1 || ct.Sheets[0].Money["Gross Wages"] != "16000.50" || ct.Sheets[0].Money["Net Pay"] != "14900.00" {
		t.Fatalf("totals %+v", ct)
	}
	if _, ok := ct.Sheets[0].Money["Days Worked"]; ok {
		t.Fatal("days counted as money")
	}
	if _, ok := ct.Sheets[0].Money["Pay Date"]; ok {
		t.Fatal("a date column counted as money")
	}
	if st, _ := intakeCompare(ct, "2", "Gross Wages=16000.50; Monthly.Net Pay=14900"); st != "matched" {
		t.Fatalf("compare %s", st)
	}
	if st, d := intakeCompare(ct, "", "Gross Wages=16000.49"); st != "mismatch" || !strings.Contains(d[0], "read 16000.50") {
		t.Fatalf("compare mismatch %s %v", st, d)
	}
	// a CSV upload to the dataset path carries its totals too
	r = admin.uploadField("/datasets/upload", "monthly.csv", []byte("employee_code,gross\nS1,100\n"), map[string]string{"expected_rows": "5"})
	if r.Status != http.StatusUnprocessableEntity || intakeCode(t, r) != "control_totals_mismatch" {
		t.Fatalf("csv totals: %d %s", r.Status, r.Body)
	}
}

func TestIntakeSniffAndLayoutTables(t *testing.T) {
	cases := map[string]string{"a.xlsx": "xlsx", "a.csv": "csv", "a.html": "html"}
	x, _ := writeXLSX([]xlsxSheet{{Name: "S", Rows: [][]string{{"a"}}}})
	if got := intakeSniff("a.xlsx", x); got != cases["a.xlsx"] {
		t.Fatalf("xlsx sniffed as %s", got)
	}
	if got := intakeSniff("a.csv", []byte("a,b\n1,2\n")); got != "csv" {
		t.Fatalf("csv sniffed as %s", got)
	}
	if got := intakeSniff("page.txt", []byte("<html><table></table></html>")); got != "html" {
		t.Fatalf("html sniffed as %s", got)
	}
	tables, pages := intakeLayoutTables("Title line\n\nCode    Name          Gross\nS1      Asha Rao      100.00\nS2                    200.00\f" +
		"Code    Name          Gross\nS3      Ravi K        300.00\n")
	if len(tables) != 1 || len(tables[0]) != 4 || tables[0][2][1] != "" || tables[0][2][2] != "200.00" || tables[0][3][0] != "S3" {
		t.Fatalf("tables %v", tables)
	}
	if fmt.Sprint(pages[0]) != "[1 1 2]" {
		t.Fatalf("pages %v", pages)
	}
	var zipped bytes.Buffer
	zw := zip.NewWriter(&zipped)
	w, _ := zw.Create("word/document.xml")
	w.Write([]byte("<x/>"))
	zw.Close()
	if intakeSniff("d.docx", zipped.Bytes()) != "docx" {
		t.Fatal("docx not sniffed")
	}
}
