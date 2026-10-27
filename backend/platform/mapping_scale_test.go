// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

import (
	"archive/zip"
	"bytes"
	"fmt"
	"os"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// scaleRegister writes a 250-column salary register as payroll software
// exports it: identity columns, basic pay, 240 allowance heads, gross,
// deductions and net, with gross and net consistent.
func scaleRegister(t testing.TB, rows int) ([]byte, []string) {
	t.Helper()
	head := []string{"Emp No", "Employee Name", "Branch", "Salary Month", "Designation", "Days Worked", "Basic Pay"}
	for i := 1; i <= 240; i++ {
		head = append(head, fmt.Sprintf("Allowance %03d", i))
	}
	head = append(head, "Gross Salary", "Total Deductions", "Net Pay")
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	put := func(name, body string) {
		w, _ := zw.Create(name)
		w.Write([]byte(body))
	}
	put("[Content_Types].xml", `<?xml version="1.0"?><Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types"/>`)
	put("xl/workbook.xml", `<workbook xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships"><sheets><sheet name="Register" sheetId="1" r:id="rId1"/></sheets></workbook>`)
	put("xl/_rels/workbook.xml.rels", `<Relationships><Relationship Id="rId1" Target="worksheets/sheet1.xml"/></Relationships>`)
	w, _ := zw.Create("xl/worksheets/sheet1.xml")
	var b strings.Builder
	b.WriteString(`<worksheet><sheetData><row r="1">`)
	for c, h := range head {
		fmt.Fprintf(&b, `<c r="%s1" t="inlineStr"><is><t>%s</t></is></c>`, colName(c), h)
	}
	b.WriteString(`</row>`)
	w.Write([]byte(b.String()))
	for r := 2; r <= rows+1; r++ {
		b.Reset()
		basic := 15000 + r%5000
		fmt.Fprintf(&b, `<row r="%d"><c r="A%d" t="inlineStr"><is><t>SYN%06d</t></is></c><c r="B%d" t="inlineStr"><is><t>Synthetic Worker %d</t></is></c>`+
			`<c r="C%d" t="inlineStr"><is><t>Bengaluru HQ office</t></is></c><c r="D%d" t="inlineStr"><is><t>2026-09</t></is></c>`+
			`<c r="E%d" t="inlineStr"><is><t>Operator</t></is></c><c r="F%d"><v>26</v></c><c r="G%d"><v>%d</v></c>`, r, r, r, r, r, r, r, r, r, r, basic)
		gross := basic
		for c := 0; c < 240; c++ {
			v := (r + c) % 7
			gross += v
			fmt.Fprintf(&b, `<c r="%s%d"><v>%d</v></c>`, colName(7+c), r, v)
		}
		ded := basic * 12 / 100
		fmt.Fprintf(&b, `<c r="%s%d"><v>%d</v></c><c r="%s%d"><v>%d</v></c><c r="%s%d"><v>%d</v></c></row>`, colName(247), r, gross, colName(248), r, ded, colName(249), r, gross-ded)
		w.Write([]byte(b.String()))
	}
	w.Write([]byte(`</sheetData></worksheet>`))
	zw.Close()
	return buf.Bytes(), head
}

// heapPeak samples the heap in use until stop is called.
func heapPeak() (stop func() uint64) {
	var peak atomic.Uint64
	done := make(chan struct{})
	go func() {
		for {
			var m runtime.MemStats
			runtime.ReadMemStats(&m)
			if m.HeapInuse > peak.Load() {
				peak.Store(m.HeapInuse)
			}
			select {
			case <-done:
				return
			case <-time.After(25 * time.Millisecond):
			}
		}
	}()
	return func() uint64 { close(done); return peak.Load() }
}

// TestMappingScale250x100k takes a real-size register end to end: mapping
// upload, conversion, validation and a bundle preview, with time and peak
// heap per step (docs/project/BULK_UPLOADS.md §6).
func TestMappingScale250x100k(t *testing.T) {
	if testing.Short() || os.Getenv("RECORDS_SCALE_TESTS") != "1" {
		t.Skip("load test: set RECORDS_SCALE_TESTS=1 (about 5 minutes, 4 GB of memory, 300 MB of disk)")
	}
	rows := 100_000
	data, head := scaleRegister(t, rows)
	t.Logf("register: %d columns × %d rows, %.1f MB", len(head), rows, float64(len(data))/(1<<20))
	e := newGovEnv(t)
	ocrApprove(t, e, "uploads.max_bytes", 200<<20)
	c := e.client().mustRegister("scale@records.example")
	if r := c.do("POST", "/locations", map[string]any{"name": "Bengaluru HQ office", "state": "Karnataka", "city": "Bengaluru", "establishment_types": []string{"shop"}}); r.Status != 201 {
		t.Fatalf("location: %d %s", r.Status, r.Body)
	}
	step := func(name string, budget uint64, f func()) {
		runtime.GC()
		stop := heapPeak()
		start := time.Now()
		f()
		peak := stop()
		t.Logf("%-12s %8s  peak heap %5d MB", name, time.Since(start).Round(time.Millisecond), peak>>20)
		if peak > budget {
			t.Errorf("%s peak heap %d MB (budget %d MB)", name, peak>>20, budget>>20)
		}
	}
	var upID, dsID string
	step("upload", 5<<29, func() {
		r := c.uploadField("/mapping/uploads", "register.xlsx", data, nil)
		if r.Status != 201 {
			t.Fatalf("upload: %d %.400s", r.Status, r.Body)
		}
		upID = r.json(t)["id"].(string)
	})
	maps := map[string]string{"Emp No": "employee_code", "Employee Name": "name", "Branch": "location_name", "Salary Month": "period",
		"Designation": "designation", "Days Worked": "days_worked", "Basic Pay": "earn_basic", "Gross Salary": "gross", "Total Deductions": "total_deductions", "Net Pay": "net_paid"}
	for _, h := range head {
		if strings.HasPrefix(h, "Allowance ") {
			maps[h] = "earn_other_allowance"
		}
	}
	step("convert", 5<<29, func() {
		r := c.do("POST", "/mapping/uploads/"+upID+"/convert", map[string]any{"mappings": maps, "name": "Synthetic 250-column register"})
		if r.Status != 201 {
			t.Fatalf("convert: %d %.600s", r.Status, r.Body)
		}
		dsID = r.json(t)["dataset"].(map[string]any)["id"].(string)
	})
	if fi, err := os.Stat(e.srv.repo.(*FileStore).path); err == nil {
		t.Logf("platform.json after conversion: %d MB (staged cells are in a sidecar, removed on conversion)", fi.Size()>>20)
	}
	step("validation", 3<<29, func() { // 1.5 GB: grouped while emitted (compliance/findings_stream.go)
		r := c.do("POST", "/validations", map[string]any{"dataset_id": dsID, "periods": []string{"2026-09"}, "tier": "free"})
		if r.Status != 200 {
			t.Fatalf("validation: %d %.400s", r.Status, r.Body)
		}
	})
	step("bundle preview", 5<<29, func() {
		r := c.do("POST", "/quick-bundles/preview", map[string]any{"preset": "month_registers", "dataset_id": dsID, "period_from": "2026-09", "period_to": "2026-09"})
		if r.Status != 200 {
			t.Fatalf("preview: %d %.400s", r.Status, r.Body)
		}
	})
}

// Staged cells live in a sidecar file, not in platform.json; they come back
// with the session, and the file goes when the session is converted or
// expires.
func TestMappingCellsSidecar(t *testing.T) {
	e := newEnv(t)
	fs := e.srv.repo.(*FileStore)
	raw := [][]mapCell{{{V: "Emp No"}, {V: "Basic"}}, {{V: "S1"}, {V: "100", N: true}}, {{V: ""}, {V: ""}}, {{V: "S2"}, {V: "=1", F: true}}}
	_, cells, _ := mapStageRows(raw, 0, "Register")
	org := newID("org_")
	m := MappingSession{ID: newID("map_"), OrgID: org, Sheet: "Register", HeaderRow: 1, Raw: raw, Cells: cells, CreatedAt: e.srv.now(), ExpiresAt: e.srv.now().Add(time.Hour)}
	if err := fs.PutMappingSession(m); err != nil {
		t.Fatal(err)
	}
	state, _ := os.ReadFile(fs.path)
	if bytes.Contains(state, []byte(`"S1"`)) {
		t.Fatal("staged cells stored in platform.json")
	}
	got, err := fs.MappingSession(org, m.ID)
	if err != nil || len(got.Raw) != 4 || len(got.Cells) != 2 || got.Cells[1][1] != (mapCell{V: "=1", F: true}) || !got.Raw[1][1].N {
		t.Fatalf("round trip %v %+v", err, got)
	}
	// cells that are not the staged rows of raw are kept as they are
	m.Cells = [][]mapCell{{{V: "edited"}, {V: "1"}}}
	fs.PutMappingSession(m)
	if got, _ := fs.MappingSession(org, m.ID); got.Cells[0][0].V != "edited" {
		t.Fatalf("explicit cells lost: %+v", got.Cells)
	}
	if list, _ := fs.ListMappingSessions(org); len(list) != 1 || list[0].Raw != nil {
		t.Fatalf("list carries cells: %+v", list)
	}
	p, _ := fs.mapCellsPath(org, m.ID)
	m.Raw, m.Cells = nil, nil // converted
	fs.PutMappingSession(m)
	if _, err := os.Stat(p); !os.IsNotExist(err) {
		t.Fatal("sidecar kept after conversion")
	}
	// expired sessions are pruned with their sidecar
	old := MappingSession{ID: newID("map_"), OrgID: org, Sheet: "Register", HeaderRow: 1, Raw: raw, Cells: cells, CreatedAt: e.srv.now(), ExpiresAt: e.srv.now().Add(time.Minute)}
	fs.PutMappingSession(old)
	po, _ := fs.mapCellsPath(org, old.ID)
	e.clock.Advance(2 * time.Minute)
	fs.PutMappingSession(MappingSession{ID: newID("map_"), OrgID: org, ExpiresAt: e.srv.now().Add(time.Hour)})
	if _, err := os.Stat(po); !os.IsNotExist(err) {
		t.Fatal("expired sidecar kept")
	}
}
