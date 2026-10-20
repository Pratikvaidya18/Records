// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

import (
	"bytes"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"interim-registers/compliance"
	"interim-registers/workforce"
)

// newRealEngineEnv runs the platform with the real compliance engine (behind
// the governance view, as in production).
func newRealEngineEnv(t *testing.T) *testEnv {
	t.Helper()
	clock := &testClock{t: time.Date(2026, 10, 20, 9, 0, 0, 0, time.UTC)}
	srv, err := NewServer(Config{DataDir: t.TempDir(), Clock: clock.Now, TestModePayments: true}, newFakeLib(), &fakeRenderer{}, compliance.MustNew())
	if err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	mux.Handle("/api/v2/", srv.Handler())
	hs := httptest.NewServer(mux)
	t.Cleanup(func() { hs.Close(); srv.Close() })
	return &testEnv{t: t, srv: srv, http: hs, clock: clock}
}

func (c *client) wagesImport(filename string, data []byte) resp {
	c.e.t.Helper()
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	fw, _ := mw.CreateFormFile("file", filename)
	fw.Write(data)
	mw.Close()
	return c.raw("POST", "/restructure/import", &buf, mw.FormDataContentType(), map[string]string{"X-CSRF-Token": c.csrf})
}

func wagesCells(t *testing.T, body []byte, sheet string) [][]string {
	t.Helper()
	book, err := readXLSX(body)
	if err != nil {
		t.Fatalf("workbook: %v", err)
	}
	rows, ok := book.Sheets[sheet]
	if !ok {
		t.Fatalf("no sheet %q in %v", sheet, book.Order)
	}
	var out [][]string
	for _, r := range rows {
		var line []string
		for _, c := range r {
			line = append(line, c.V)
		}
		out = append(out, line)
	}
	return out
}

func wagesFindingsFor(t *testing.T, c *client, ds, emp string) int {
	t.Helper()
	r := c.do("POST", "/validations", map[string]any{"dataset_id": ds, "periods": []string{"2026-08"}, "tier": "platinum"})
	if r.Status != 200 {
		t.Fatalf("validation %d %s", r.Status, r.Body)
	}
	n := 0
	for _, f := range r.json(t)["findings"].([]any) {
		m := f.(map[string]any)
		if m["check"] == "PLAT_WAGE_DEFINITION" && m["employee"] == emp {
			n++
		}
	}
	return n
}

func TestWagesHandoffPublicAndConfigured(t *testing.T) {
	e := newEnv(t)
	m := e.client().do("GET", "/restructure/handoff", nil).json(t)
	if m["url"] != wagesDefaultURL || m["tier_required"] != "platinum" || len(m["steps"].([]any)) != 3 {
		t.Fatalf("handoff %v", m)
	}
	t.Setenv("RECORDS_WAGES_URL", "https://wages.example.test/")
	if u := e.client().do("GET", "/restructure/handoff", nil).json(t)["url"]; u != "https://wages.example.test" {
		t.Fatalf("configured url %v", u)
	}
	t.Setenv("RECORDS_WAGES_URL", "javascript:alert(1)")
	if u := e.client().do("GET", "/restructure/handoff", nil).json(t)["url"]; u != wagesDefaultURL {
		t.Fatalf("unsafe url accepted: %v", u)
	}
}

func TestWagesWorkbookGateContentAndRoundTrip(t *testing.T) {
	e := newRealEngineEnv(t)
	c := e.client().mustRegister("wages@example.com")
	ds := c.sample()
	path := "/restructure/workbook.xlsx?dataset_id=" + ds + "&period=2026-08"
	if r := c.do("GET", path, nil); r.Status != http.StatusPaymentRequired {
		t.Fatalf("workbook without Platinum: %d", r.Status)
	}
	if r := c.do("POST", "/checkout", map[string]any{"plan_id": "platinum", "months": 1}); r.Status != 201 {
		t.Fatalf("checkout %d %s", r.Status, r.Body)
	}
	// R08.06: a component nobody classified is unknown and its records are
	// not computed, so the organisation decides special allowance first.
	if r := c.do("PUT", "/facts/classification/special", map[string]any{"class": "wages", "note": "Organisation policy"}); r.Status != 200 {
		t.Fatalf("classify special %d %s", r.Status, r.Body)
	}
	r := c.do("GET", path, nil)
	if r.Status != 200 || !bytes.HasPrefix(r.Body, []byte("PK")) {
		t.Fatalf("workbook %d", r.Status)
	}

	// No PII beyond the employee code: names, father's names, bank, PAN,
	// Aadhaar and UAN from the demo masters must not appear anywhere.
	var all strings.Builder
	for _, sh := range []string{"Read me", "Employees", "Components", wagesStructureSheet} {
		for _, row := range wagesCells(t, r.Body, sh) {
			all.WriteString(strings.Join(row, "|") + "\n")
		}
	}
	text := all.String()
	ids := demoIDs()
	b := buildDemoDataset(ids)
	for _, emp := range b.ds.Employees {
		for _, v := range []string{emp.Name, emp.FatherOrSpouse, emp.UAN, emp.PAN, emp.AadhaarMasked, emp.BankAccountMasked, emp.BankIFSC, emp.ESINo} {
			if strings.TrimSpace(v) != "" && strings.Contains(text, v) {
				t.Fatalf("workbook contains personal data of %s: %q", emp.Code, v)
			}
		}
	}

	// Figures equal the restructure analysis line by line.
	rs := c.do("POST", "/restructure", map[string]any{"dataset_id": ds, "period": "2026-08"}).json(t)
	lines := map[string]map[string]any{}
	for _, l := range rs["employees"].([]any) {
		m := l.(map[string]any)
		lines[m["employee"].(string)] = m
	}
	emps := wagesCells(t, r.Body, "Employees")
	if len(emps)-1 != len(lines) {
		t.Fatalf("employees sheet %d rows, analysis %d", len(emps)-1, len(lines))
	}
	col := map[string]int{}
	for i, h := range emps[0] {
		col[h] = i
	}
	for _, row := range emps[1:] {
		l := lines[row[0]]
		for sheetCol, key := range map[string]string{"total_remuneration": "total_remuneration", "wages_as_paid_basic_da": "wages_as_paid", "excluded_in_50pct_test": "exclusions",
			"shortfall_to_50pct_wages": "excess_over_50pct", "wages_per_code": "wages_per_code", "employer_pf_delta_per_month": "employer_pf_delta"} {
			if row[col[sheetCol]] != l[key] {
				t.Fatalf("%s %s: workbook %s, analysis %v", row[0], sheetCol, row[col[sheetCol]], l[key])
			}
		}
	}
	if lines["KD005"]["excess_over_50pct"] == "0.00" {
		t.Fatal("KD005 should exceed 50% in the demo data")
	}

	// Round trip: the structure comes back with HRA and conveyance treated
	// as wages; the 50% finding for KD005 disappears after re-validation.
	before := wagesFindingsFor(t, c, ds, "KD005")
	if before == 0 {
		t.Fatal("no s.2(y) finding for KD005 before the round trip")
	}
	structure := wagesCells(t, r.Body, wagesStructureSheet)
	hcol := map[string]int{}
	for i, h := range structure[0] {
		hcol[h] = i
	}
	for _, row := range structure[1:] {
		if row[0] == "hra" || row[0] == "conveyance" {
			for len(row) <= hcol["note"] {
				row = append(row, "")
			}
			row[hcol["new_s2y_class"]], row[hcol["note"]] = "wages", "merged into the restructured basic"
			for i := range structure {
				if structure[i][0] == row[0] {
					structure[i] = row
				}
			}
		}
	}
	back, err := writeXLSX([]xlsxSheet{{Name: wagesStructureSheet, Rows: structure, Bold: 1}})
	if err != nil {
		t.Fatal(err)
	}
	imp := c.wagesImport("returned.xlsx", back)
	if imp.Status != 200 || len(imp.json(t)["applied"].([]any)) != 2 {
		t.Fatalf("import %d %s", imp.Status, imp.Body)
	}
	if after := wagesFindingsFor(t, c, ds, "KD005"); after != 0 {
		t.Fatalf("KD005 still has %d s.2(y) findings after the structure came back", after)
	}
	cls := c.do("GET", "/facts/classification", nil)
	if !strings.Contains(string(cls.Body), "brought back from wages.complymgmt.ai") {
		t.Fatalf("classification does not record the hand-off: %s", cls.Body)
	}

	// Invalid rows are refused as a whole.
	bad := [][]string{{"component_key", "new_s2y_class", "new_clause"}, {"basic", "excluded", "f"}, {"nope", "wages", ""}}
	badX, _ := writeXLSX([]xlsxSheet{{Name: wagesStructureSheet, Rows: bad}})
	if r := c.wagesImport("bad.xlsx", badX); r.Status != 422 && r.Status != 400 {
		t.Fatalf("invalid structure accepted: %d %s", r.Status, r.Body)
	}
	if r := c.wagesImport("returned.csv", []byte("component_key,new_s2y_class,new_clause\nbonus,excluded,a\n")); r.Status != 200 {
		t.Fatalf("csv import %d %s", r.Status, r.Body)
	}
}

// The engine's s.2(y) finding surfaces as the excluded-pay anomaly, whose
// fix points to the restructuring hand-off; a configuration saved before
// the category existed still gets it.
func TestWagesExcludedPayAnomaly(t *testing.T) {
	cfg := hDefaultAnomalyConfig("org")
	ds := workforce.Dataset{Employees: []workforce.Employee{{Code: "E1", Name: "Synthetic One"}}}
	f := workforce.Finding{Check: "PLAT_WAGE_DEFINITION", Severity: "warning", Employee: "E1", LocationID: "L1", Period: "2026-08", Field: "earnings", Observed: "30000.00 excluded", Expected: "≤ 25000.00"}
	out, _ := hComputeAnomalies(cfg, ds, []workforce.Location{{ID: "L1", Name: "Site"}}, []workforce.Finding{f})
	var got *InsightAnomaly
	for i := range out {
		if out[i].Key == "excluded_pay" {
			got = &out[i]
		}
	}
	if got == nil || len(got.Rows) != 1 || !strings.Contains(got.Fix, "wages.complymgmt.ai") || strings.Contains(got.Finding, "%!") {
		t.Fatalf("excluded_pay anomaly %+v", got)
	}
	old := cfg
	old.Categories = old.Categories[:len(old.Categories)-1]
	merged := hWithNewCategories(old, cfg)
	if len(merged.Categories) != len(cfg.Categories) || merged.Categories[len(merged.Categories)-1].Key != "excluded_pay" {
		t.Fatalf("merged categories %v", merged.Categories)
	}
}

// R09.08: the advisory workbook carries the calculation behind each
// computed value (the demo's planted gross error for KD013).
func TestAdvisoryWorkbookTraces(t *testing.T) {
	e := newRealEngineEnv(t)
	c := e.client().mustRegister("trace@example.com")
	ds := c.sample()
	if r := c.do("GET", "/advisory/report.xlsx?dataset_id="+ds+"&period=2026-08", nil); r.Status != http.StatusPaymentRequired {
		t.Fatalf("advisory below Premium: %d", r.Status)
	}
	if r := c.do("POST", "/checkout", map[string]any{"plan_id": "premium", "months": 1}); r.Status != 201 {
		t.Fatalf("checkout %d %s", r.Status, r.Body)
	}
	r := c.do("GET", "/advisory/report.xlsx?dataset_id="+ds+"&period=2026-08", nil)
	if r.Status != 200 || !bytes.HasPrefix(r.Body, []byte("PK")) {
		t.Fatalf("advisory xlsx %d %s", r.Status, r.Body)
	}
	rows := wagesCells(t, r.Body, "Calculation traces")
	if len(rows) < 2 || strings.Join(rows[0], ",") != strings.Join(advisoryTraceHeader, ",") {
		t.Fatalf("header %v", rows[0])
	}
	var gross, operand, result bool
	for _, row := range rows[1:] {
		if row[1] == "FREE_GROSS_SUM" && row[3] == "KD013" {
			gross = true
			operand = operand || (row[6] == "operand" && row[8] == "earn.basic" && row[10] == "supplied" && strings.Contains(row[11], "earn.basic"))
			result = result || (row[6] == "result" && row[9] == "23612.90")
		}
	}
	if !gross || !operand || !result {
		t.Fatalf("KD013 gross trace: gross=%v operand=%v result=%v", gross, operand, result)
	}
}
