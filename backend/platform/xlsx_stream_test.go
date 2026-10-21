// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

import (
	"archive/zip"
	"bytes"
	"fmt"
	"net/http"
	"runtime"
	"strings"
	"testing"
	"time"
)

// uSynthRegister writes a synthetic salary register: code, name (shared
// strings), then numeric pay columns, as payroll software exports it.
func uSynthRegister(t testing.TB, cols, rows int) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	put := func(name, body string) {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		w.Write([]byte(body))
	}
	put("[Content_Types].xml", `<?xml version="1.0"?><Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types"/>`)
	put("xl/workbook.xml", `<workbook xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships"><sheets><sheet name="Register" sheetId="1" r:id="rId1"/></sheets></workbook>`)
	put("xl/_rels/workbook.xml.rels", `<Relationships><Relationship Id="rId1" Target="worksheets/sheet1.xml"/></Relationships>`)
	var sst strings.Builder
	sst.WriteString(`<sst count="1000" uniqueCount="1000">`)
	for i := 0; i < 1000; i++ {
		fmt.Fprintf(&sst, `<si><t>Synthetic Worker %03d &amp; Co</t></si>`, i)
	}
	sst.WriteString(`</sst>`)
	put("xl/sharedStrings.xml", sst.String())
	w, err := zw.Create("xl/worksheets/sheet1.xml")
	if err != nil {
		t.Fatal(err)
	}
	var row strings.Builder
	w.Write([]byte(`<?xml version="1.0" encoding="UTF-8"?><worksheet><sheetData><row r="1">`))
	for c := 0; c < cols; c++ {
		fmt.Fprintf(&row, `<c r="%s1" t="inlineStr"><is><t>Pay head %d</t></is></c>`, colName(c), c+1)
	}
	row.WriteString(`</row>`)
	w.Write([]byte(row.String()))
	for r := 2; r <= rows+1; r++ {
		row.Reset()
		fmt.Fprintf(&row, `<row r="%d"><c r="A%d" t="inlineStr"><is><t>SYN%06d</t></is></c><c r="B%d" t="s"><v>%d</v></c>`, r, r, r, r, r%1000)
		for c := 2; c < cols; c++ {
			fmt.Fprintf(&row, `<c r="%s%d"><v>%d.%02d</v></c>`, colName(c), r, (r*7+c*13)%90000, (r+c)%100)
		}
		row.WriteString(`</row>`)
		w.Write([]byte(row.String()))
	}
	w.Write([]byte(`</sheetData></worksheet>`))
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestStreamingReaderMatchesCellTypes(t *testing.T) {
	sheet := `<?xml version="1.0"?><worksheet xmlns:x="urn:x"><!-- a comment > with a bracket --><sheetData>` +
		`<row r="1"><c r="A1" t="s"><v>0</v></c><c r="C1" t="inlineStr"><is><r><t>Rich </t></r><r><rPr><b/></rPr><t xml:space="preserve">text &amp; more</t></r></is></c></row>` +
		`<row r="3"><c r="A3"><v>15000.5</v></c><c r="B3" t="b"><v>1</v></c><c r="C3" t="e"><v>#N/A</v></c><c r="D3" t="str"><f>A3&amp;"x"</f><v>15000.5x</v></c><c r="E3" s="2"/><c r="F3" t="s"></c></row>` +
		`<x:row r="4"><x:c r="B4"><x:v>&#8377;5</x:v></x:c></x:row>` +
		`</sheetData></worksheet>`
	cells := 0
	rows, err := parseSheetStream(strings.NewReader(sheet), []string{"Shared <one>"}, &cells, xlsxLimits())
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 4 || rows[0][0].V != "Shared <one>" || rows[0][2].V != "Rich text & more" || len(rows[1]) != 0 {
		t.Fatalf("rows %+v", rows)
	}
	r3 := rows[2]
	if !r3[0].Numeric || r3[0].V != "15000.5" || r3[1].V != "TRUE" || !r3[2].Error || !r3[3].Formula || r3[3].V != "15000.5x" || len(r3) != 6 || r3[4].V != "" || r3[5].V != "" {
		t.Fatalf("row 3 %+v", r3)
	}
	if rows[3][1].V != "₹5" {
		t.Fatalf("row 4 %+v", rows[3])
	}
	for _, bad := range []string{`<sheetData><c r="A1"><v>1</v></c></sheetData>`, `<sheetData><row r="1"><c r="A2"><v>1</v></c></row></sheetData>`,
		`<sheetData><row r="1"><c r="A1" t="s"><v>9</v></c></row></sheetData>`} {
		if _, err := parseSheetStream(strings.NewReader(bad), nil, new(int), xlsxLimits()); err == nil {
			t.Fatalf("accepted %s", bad)
		}
	}
}

func uWide(n int) []byte {
	row := make([]string, n)
	for i := range row {
		row[i] = fmt.Sprintf("H%d", i)
	}
	b, _ := writeXLSX([]xlsxSheet{{Name: "Register", Rows: [][]string{row, row}}})
	return b
}

// The column, row and cell caps are sensitive settings: a change waits for a
// second approver, then applies to the next upload.
func TestUploadLimitsAreSensitiveSettings(t *testing.T) {
	e := newGovEnv(t)
	author := e.persona("author.demo@records.example")
	checker := e.persona("checker.demo@records.example")
	if l := e.srv.uploadLimits(""); l.Cols != 512 || l.Rows != 100000 || l.Cells != 26_000_000 || e.srv.kUploadMax("") != 50<<20 {
		t.Fatalf("defaults %+v %d", l, e.srv.kUploadMax(""))
	}
	if _, err := readXLSX(uWide(250), e.srv.uploadLimits("")); err != nil {
		t.Fatalf("a 250-column register refused: %v", err)
	}
	r := settingsPut(author, "uploads.max_columns", map[string]any{"scope": "platform", "value": 200, "reason": "narrow the reader", "decision_note": "test"})
	if r.Status != 202 || r.json(t)["status"] != "pending" {
		t.Fatalf("sensitive change applied at once: %d %s", r.Status, r.Body)
	}
	if e.srv.uploadLimits("").Cols != 512 {
		t.Fatal("pending change in force")
	}
	if r := checker.do("POST", "/settings/changes/"+r.json(t)["id"].(string)+"/decision", map[string]any{"decision": "approve", "note": "checked"}); r.Status != 200 {
		t.Fatalf("approve: %d %s", r.Status, r.Body)
	}
	if _, err := readXLSX(uWide(250), e.srv.uploadLimits("")); err == nil || !strings.Contains(err.Error(), "more than 200 columns") {
		t.Fatalf("approved cap not applied: %v", err)
	}
	if _, err := readXLSX(uWide(250)); err != nil {
		t.Fatalf("the defaults changed for non-upload files: %v", err)
	}
	if r := settingsPut(author, "uploads.max_rows", map[string]any{"scope": "platform", "value": 10, "reason": "too small"}); r.Status != 422 {
		t.Fatalf("out-of-range rows accepted: %d", r.Status)
	}
	// the cap reaches the HTTP upload path through the intake step
	c := e.client().mustRegister("limits@records.example")
	if r := c.uploadField("/mapping/uploads", "wide.xlsx", uWide(250), nil); r.Status != http.StatusUnprocessableEntity || !strings.Contains(string(r.Body), "more than 200 columns") {
		t.Fatalf("upload: %d %s", r.Status, r.Body)
	}
}

// D-028: Karma's platform administrators may set an organisation's own column
// cap (second approver); it applies to that organisation's uploads only, and
// a tenant cannot set it.
func TestUploadColumnCapPerOrganisation(t *testing.T) {
	e := newGovEnv(t)
	author := e.persona("author.demo@records.example")
	checker := e.persona("checker.demo@records.example")
	narrow := e.client().mustRegister("narrow-org@records.example")
	other := e.client().mustRegister("other-org@records.example")
	if r := settingsPut(narrow, "uploads.max_columns", map[string]any{"scope": "org", "scope_id": narrow.org, "value": 64, "reason": "tenant tries"}); r.Status < 400 {
		t.Fatalf("a tenant set its own column cap: %d %s", r.Status, r.Body)
	}
	r := settingsPut(author, "uploads.max_columns", map[string]any{"scope": "org", "scope_id": narrow.org, "value": 200, "reason": "pilot client sends narrow sheets"})
	if r.Status != 202 {
		t.Fatalf("org override: %d %s", r.Status, r.Body)
	}
	if d := checker.do("POST", "/settings/changes/"+r.json(t)["id"].(string)+"/decision", map[string]any{"decision": "approve"}); d.Status != 200 {
		t.Fatalf("approve: %d %s", d.Status, d.Body)
	}
	if got := e.srv.uploadLimits(narrow.org).Cols; got != 200 {
		t.Fatalf("org cap %d", got)
	}
	if got := e.srv.uploadLimits(other.org).Cols; got != 512 {
		t.Fatalf("other org cap %d", got)
	}
	row := make([]string, 250)
	for i := range row {
		row[i] = fmt.Sprintf("H%d", i)
	}
	wide, _ := writeXLSX([]xlsxSheet{{Name: "Employees", Rows: [][]string{row, row}}}) // a sheet the data upload reads
	for _, path := range []string{"/mapping/uploads", "/datasets/upload"} {
		if r := narrow.uploadField(path, "wide.xlsx", wide, nil); r.Status < 400 || !strings.Contains(string(r.Body), "more than 200 columns") {
			t.Fatalf("%s for the narrowed org: %d %.300s", path, r.Status, r.Body)
		}
		if r := other.uploadField(path, "wide.xlsx", wide, nil); strings.Contains(string(r.Body), "more than 200 columns") {
			t.Fatalf("%s: the other org got the override: %d %.300s", path, r.Status, r.Body)
		}
	}
	// the bulk import and the supported-input list follow the same value
	if v := narrow.do("GET", "/intake/formats", nil).json(t)["max_columns"]; v != float64(200) {
		t.Fatalf("formats max_columns %v", v)
	}
	if v := other.do("GET", "/intake/formats", nil).json(t)["max_columns"]; v != float64(512) {
		t.Fatalf("other formats max_columns %v", v)
	}
}

// A real-size salary register (250 columns, 100,000 rows) is read within the
// time and memory budgets. As .xlsx it is larger than the 50 MB default
// size cap, so such a file needs uploads.max_bytes raised (up to 200 MB). Reported numbers: docs/project/BULK_UPLOADS.md.
func TestLargeRegister250x100k(t *testing.T) {
	if testing.Short() {
		t.Skip("load test")
	}
	data := uSynthRegister(t, 250, 100_000)
	t.Logf("file: %.1f MB (%d bytes)", float64(len(data))/(1<<20), len(data))
	if len(data) > 200<<20 {
		t.Fatalf("synthetic register is %d MB, over the 200 MB the setting allows", len(data)>>20)
	}
	runtime.GC()
	var before, peak runtime.MemStats
	runtime.ReadMemStats(&before)
	stop := make(chan struct{})
	maxHeap := uint64(0)
	go func() {
		for {
			select {
			case <-stop:
				return
			case <-time.After(20 * time.Millisecond):
				var m runtime.MemStats
				runtime.ReadMemStats(&m)
				if m.HeapInuse > maxHeap {
					maxHeap = m.HeapInuse
				}
			}
		}
	}()
	start := time.Now()
	book, err := readXLSX(data)
	read := time.Since(start)
	start = time.Now()
	ct := intakeControlTotals("register.xlsx", data)
	totals := time.Since(start)
	close(stop)
	runtime.ReadMemStats(&peak)
	if err != nil {
		t.Fatal(err)
	}
	rows := book.Sheets["Register"]
	if len(rows) != 100_001 || len(rows[1]) != 250 || rows[50][1].V != "Synthetic Worker 051 & Co" {
		t.Fatalf("read %d rows", len(rows))
	}
	if ct == nil || ct.Rows != 100_000 {
		t.Fatalf("control totals %+v", ct)
	}
	t.Logf("read: %s; control totals: %s; peak heap in use: %d MB (before %d MB)", read.Round(time.Millisecond), totals.Round(time.Millisecond), maxHeap>>20, before.HeapInuse>>20)
	if read > 60*time.Second || maxHeap > 3<<30 {
		t.Fatalf("over budget: %s, %d MB", read, maxHeap>>20)
	}
}
