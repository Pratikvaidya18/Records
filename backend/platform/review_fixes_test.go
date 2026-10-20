package platform

import (
	"archive/zip"
	"bytes"
	"fmt"
	"net/http"
	"net/http/httptest"
	"runtime"
	"strings"
	"testing"
	"time"
)

// hostileXLSX builds a small workbook whose sheets all point at one part and
// whose rows each hold a single far-right cell (the review's DoS shape).
func hostileXLSX(t *testing.T, names []string, targets func(i int) string, rows int) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	add := func(name, body string) {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		w.Write([]byte(body))
	}
	add("[Content_Types].xml", `<?xml version="1.0"?><Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types"/>`)
	var sheets, rels strings.Builder
	parts := map[string]bool{}
	for i, n := range names {
		fmt.Fprintf(&sheets, `<sheet name="%s" sheetId="%d" r:id="rId%d"/>`, n, i+1, i+1)
		fmt.Fprintf(&rels, `<Relationship Id="rId%d" Target="%s"/>`, i+1, targets(i))
		parts["xl/"+targets(i)] = true
	}
	add("xl/workbook.xml", `<workbook xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships"><sheets>`+sheets.String()+`</sheets></workbook>`)
	add("xl/_rels/workbook.xml.rels", `<Relationships>`+rels.String()+`</Relationships>`)
	var sd strings.Builder
	sd.WriteString(`<worksheet><sheetData>`)
	for r := 1; r <= rows; r++ {
		fmt.Fprintf(&sd, `<row r="%d"><c r="DW%d"/></row>`, r, r)
	}
	sd.WriteString(`</sheetData></worksheet>`)
	for p := range parts {
		add(p, sd.String())
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func heapAfter(f func()) uint64 {
	runtime.GC()
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	f()
	runtime.ReadMemStats(&after)
	return after.TotalAlloc - before.TotalAlloc
}

func TestXLSXAmplificationBounded(t *testing.T) {
	// The caps are settings (xlsx_stream.go); this test checks the mechanism
	// at the former fixed values.
	prev := xlsxLimits()
	setXLSXLimits(xlsxLimitSet{Rows: 50000, Cols: 128, Cells: 2_000_000})
	t.Cleanup(func() { setXLSXLimits(prev) })
	// Many sheets sharing one part: rejected before any sheet is expanded.
	names := []string{}
	for i := 0; i < 20; i++ {
		names = append(names, fmt.Sprintf("Monthly%d", i))
	}
	names[0] = "Monthly"
	shared := hostileXLSX(t, names, func(int) string { return "worksheets/sheet1.xml" }, 50000)
	if len(shared) > 400<<10 {
		t.Fatalf("fixture unexpectedly large: %d", len(shared))
	}
	var err error
	alloc := heapAfter(func() { _, err = readXLSXSheets(shared, func(n string) bool { _, ok := sheetByName(n); return ok }) })
	if err == nil || !strings.Contains(err.Error(), "same sheet part") {
		t.Fatalf("shared sheet parts accepted: %v", err)
	}
	if alloc > 200<<20 {
		t.Fatalf("allocated %d MB before rejecting", alloc>>20)
	}
	// Distinct parts, one wanted sheet: the cell cap stops the expansion.
	one := hostileXLSX(t, []string{"Monthly"}, func(int) string { return "worksheets/sheet1.xml" }, 49999)
	alloc = heapAfter(func() { _, err = readXLSXSheets(one, nil) })
	if err == nil || !strings.Contains(err.Error(), "cells") {
		t.Fatalf("cell cap not applied: %v", err)
	}
	if alloc > 200<<20 {
		t.Fatalf("allocated %d MB before rejecting", alloc>>20)
	}
	// Unwanted sheets are listed but never parsed.
	other := hostileXLSX(t, []string{"Notes"}, func(int) string { return "worksheets/sheet9.xml" }, 49999)
	book, err := readXLSXSheets(other, func(n string) bool { _, ok := sheetByName(n); return ok })
	if err != nil || len(book.Order) != 1 || book.Sheets["Notes"] != nil {
		t.Fatalf("unwanted sheet parsed: %v %v", err, book)
	}
	// Through the API: a clean 4xx upload failure.
	e := newEnv(t)
	c := e.client().mustRegister("xlsx-dos@example.com")
	r := c.upload("hostile.xlsx", shared)
	if r.Status < 400 || r.Status >= 500 {
		t.Fatalf("upload %d %s", r.Status, r.Body)
	}
	r = c.upload("notes.xlsx", other)
	if r.Status < 400 || r.Status >= 500 || !strings.Contains(string(r.Body), "unknown sheet") {
		t.Fatalf("unknown sheet upload %d %s", r.Status, r.Body)
	}
}

func TestItemPDFChargedLikeZip(t *testing.T) {
	e := newEnv(t)
	c := e.client().mustRegister("items@example.com")
	ds := c.sample()
	var ids []string
	for i := 0; i < trialBundleCap+1; i++ {
		p := fmt.Sprintf("2026-0%d", i+1)
		r := c.do("POST", "/bundles", map[string]any{"dataset_id": ds, "period_from": p, "period_to": p})
		if r.Status != 202 {
			t.Fatalf("bundle %d %s", r.Status, r.Body)
		}
		id := r.json(t)["id"].(string)
		c.waitBundle(id)
		ids = append(ids, id)
	}
	// Use the trial: the first bundles are charged by an item view, then their
	// other items and ZIP stay free.
	for _, id := range ids[:trialBundleCap] {
		if r := c.do("GET", "/bundles/"+id+"/items/1.pdf", nil); r.Status != 200 {
			t.Fatalf("trial item %d %s", r.Status, r.Body)
		}
		if r := c.do("GET", "/bundles/"+id+"/download.zip", nil); r.Status != 200 {
			t.Fatalf("zip of charged bundle %d %s", r.Status, r.Body)
		}
	}
	last := ids[trialBundleCap]
	if r := c.do("GET", "/bundles/"+last+"/items/1.pdf", nil); r.Status != http.StatusPaymentRequired {
		t.Fatalf("unpaid item after trial: %d", r.Status)
	}
	n := 0
	for i, it := range c.waitBundle(ids[0])["items"].([]any) {
		if i > 0 && it.(map[string]any)["status"] == "done" {
			n = i + 1
			break
		}
	}
	if n == 0 {
		t.Fatal("fixture: no second done item")
	}
	if r := c.do("GET", fmt.Sprintf("/bundles/%s/items/%d.pdf", ids[0], n), nil); r.Status != 200 {
		t.Fatalf("other item of charged bundle %d", r.Status)
	}
	if r := c.do("POST", "/checkout", map[string]any{"plan_id": "basic", "months": 1}); r.Status != 201 {
		t.Fatalf("checkout %d %s", r.Status, r.Body)
	}
	if r := c.do("GET", "/bundles/"+last+"/items/1.pdf", nil); r.Status != 200 {
		t.Fatalf("item with entitlement %d", r.Status)
	}
}

func TestCheckoutHeadcountServerSide(t *testing.T) {
	e := newEnv(t)
	c := e.client().mustRegister("hc@example.com")
	c.sample() // locations 8+9+7+4 = 28
	r := c.do("POST", "/checkout", map[string]any{"plan_id": "platinum", "months": 36, "headcount": 1})
	o := r.json(t)["order"].(map[string]any)
	if r.Status != 201 || o["headcount"].(float64) != 28 {
		t.Fatalf("client lowered headcount: %d %v", r.Status, o["headcount"])
	}
	// 60.00 × 28 × 36 = 60480.00 + 18% GST 10886.40
	if o["amount"] != "71366.40" {
		t.Fatalf("amount %v", o["amount"])
	}
	r = c.do("POST", "/checkout", map[string]any{"plan_id": "basic", "months": 1, "headcount": 40})
	if r.Status != 201 || r.json(t)["order"].(map[string]any)["headcount"].(float64) != 40 {
		t.Fatalf("higher client headcount not honoured: %s", r.Body)
	}
}

func TestActiveBundleCapAndPreviewSemaphore(t *testing.T) {
	e := newEnv(t)
	c := e.client().mustRegister("cap@example.com")
	ds := c.sample()
	for i := 0; i < maxActiveBundlesPerOrg; i++ {
		if err := e.srv.repo.PutBundle(Bundle{ID: fmt.Sprintf("bdl_stuck%d", i), OrgID: c.org, Status: "running", CreatedAt: e.clock.Now()}); err != nil {
			t.Fatal(err)
		}
	}
	other := e.client().mustRegister("cap-other@example.com")
	ods := other.sample()
	r := c.do("POST", "/bundles", map[string]any{"dataset_id": ds, "period_from": "2026-08", "period_to": "2026-08"})
	if r.Status != http.StatusTooManyRequests || r.Header.Get("Retry-After") == "" {
		t.Fatalf("active cap: %d %s", r.Status, r.Body)
	}
	if r := other.do("POST", "/bundles", map[string]any{"dataset_id": ods, "period_from": "2026-08", "period_to": "2026-08"}); r.Status != 202 {
		t.Fatalf("other org blocked by this org's jobs: %d %s", r.Status, r.Body)
	}
	for i := 0; i < maxConcurrentPreviews; i++ {
		e.srv.previewSem <- struct{}{}
	}
	if r := c.do("GET", "/library/se-karnataka-form-t/preview.pdf", nil); r.Status != http.StatusTooManyRequests {
		t.Fatalf("saturated preview %d", r.Status)
	}
	for i := 0; i < maxConcurrentPreviews; i++ {
		<-e.srv.previewSem
	}
	if r := c.do("GET", "/library/se-karnataka-form-t/preview.pdf", nil); r.Status != 200 {
		t.Fatalf("preview %d %s", r.Status, r.Body)
	}
}

func TestLockoutKeyedByEmailAndIP(t *testing.T) {
	e := newEnv(t)
	e.client().mustRegister("victim@example.com")
	login := func(ip, pw string) int {
		req := httptest.NewRequest("POST", "/api/v2/auth/login", strings.NewReader(`{"email":"victim@example.com","password":"`+pw+`"}`))
		req.Header.Set("Content-Type", "application/json")
		req.RemoteAddr = ip + ":40000"
		w := httptest.NewRecorder()
		e.srv.Handler().ServeHTTP(w, req)
		return w.Code
	}
	for i := 0; i < emailFailLimit; i++ {
		if code := login("203.0.113.9", "wrong wrong wrong"); code != 401 {
			t.Fatalf("attempt %d: %d", i, code)
		}
	}
	if code := login("203.0.113.9", "correct horse battery"); code != http.StatusTooManyRequests {
		t.Fatalf("attacker IP not locked: %d", code)
	}
	if code := login("198.51.100.7", "correct horse battery"); code != 200 {
		t.Fatalf("victim locked out from their own IP: %d", code)
	}
	e.clock.Advance(lockBase + time.Second)
}
