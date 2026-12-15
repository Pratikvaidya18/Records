// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"interim-registers/compliance"
	"interim-registers/library"
)

// newRealRulesEnv runs the server with the real catalogue and the real
// compliance engine (the production applicability path) and the fake renderer.
func newRealRulesEnv(t *testing.T) *testEnv {
	t.Helper()
	lib, err := library.Load()
	if err != nil {
		t.Fatal(err)
	}
	eng, err := compliance.New()
	if err != nil {
		t.Fatal(err)
	}
	rend := &fakeRenderer{}
	dir := t.TempDir()
	clock := &testClock{t: time.Date(2026, 12, 14, 12, 0, 0, 0, time.UTC)}
	srv, err := NewServer(Config{DataDir: dir, Clock: clock.Now, TestModePayments: true}, lib, rend, eng)
	if err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	mux.Handle("/api/v2/", srv.Handler())
	hs := httptest.NewServer(mux)
	e := &testEnv{t: t, srv: srv, http: hs, rend: rend, clock: clock, dir: dir}
	t.Cleanup(func() { hs.Close(); srv.Close() })
	return e
}

// RB-71 regression (Flexability, 14 Dec 2026): contractor_site locations in
// several states, Oct 2026, the repealed Acts CLRA, ER, MB and Bonus ticked.
// POST /bundles must accept the request (202) and queue the Labour Code
// formats that replaced those Acts, not answer 422 no_applicable_formats.
func TestBundleRepealedActsTickedOctober2026IsAccepted(t *testing.T) {
	e := newRealRulesEnv(t)
	a := e.client().mustRegister("flex-repealed@example.com")
	locs := [][]string{
		setCol(locRowOf("NL01", "Synthetic Kohima site", "", "797001", "Nagaland", "contractor_site", "state"), "Principal Employer", "BNP Paribas India Solutions Limited"),
		setCol(locRowOf("SK01", "Synthetic Gangtok site", "", "737101", "Sikkim", "contractor_site", "state"), "Principal Employer", "BNP Paribas India Solutions Limited"),
		setCol(locRowOf("UK01", "Synthetic Dehradun site", "", "248001", "Uttarakhand", "contractor_site", "state"), "Principal Employer", "BNP Paribas India Solutions Limited"),
		setCol(locRowOf("MH01", "Synthetic Mumbai site", "", "400063", "Maharashtra", "contractor_site", "state"), "Principal Employer", "BNP Paribas India Solutions Limited"),
	}
	m := a.startImport(importWorkbook(t, nil, locs, nil, nil))
	if m["status"] != "ready" {
		t.Fatalf("import %v", m["errors"])
	}
	orgMustStatus(t, a.do("POST", "/onboarding/imports/"+m["id"].(string)+"/commit", nil), 200, "commit")

	emps := [][]string{{"employee_code", "name", "location_name", "engaged_via", "nature", "contractor"}}
	months := [][]string{{"employee_code", "location_name", "period", "days_worked", "gross", "total_deductions", "net_paid"}}
	for _, c := range []string{"NL01", "SK01", "UK01", "MH01"} {
		code := "W-" + c
		emps = append(emps, []string{code, "Synthetic worker " + c, c, "contractor", "contract", "Synthetic Contractor Pvt Ltd"})
		months = append(months, []string{code, c, "2026-10", "26", "20000.00", "0.00", "20000.00"})
	}
	wb, err := writeXLSX([]xlsxSheet{{Name: "Employees", Rows: emps}, {Name: "Monthly", Rows: months}})
	if err != nil {
		t.Fatal(err)
	}
	up := a.upload("flexability.xlsx", wb)
	if up.Status != 201 {
		t.Fatalf("upload %d %.300s", up.Status, up.Body)
	}
	ds := up.json(t)["id"].(string)
	body := map[string]any{"dataset_id": ds, "period_from": "2026-10", "period_to": "2026-10", "act_codes": []string{"clra", "er", "mb", "bonus"}}

	ap := a.do("POST", "/applicability", body)
	if ap.Status != 200 {
		t.Fatalf("applicability %d %.300s", ap.Status, ap.Body)
	}
	perLoc := map[string]int{}
	for _, x := range ap.json(t)["items"].([]any) {
		it := x.(map[string]any)
		if it["state"] == "applicable" {
			perLoc[it["location_id"].(string)]++
		}
		if s, _ := it["format_id"].(string); strings.HasPrefix(s, "format_not_supplied:") {
			t.Errorf("Code reported missing although it is in the library: %v", it)
		}
	}
	if len(perLoc) != 4 {
		t.Fatalf("every location needs applicable formats, got %v", perLoc)
	}

	r := a.do("POST", "/bundles", body)
	if r.Status != 202 {
		t.Fatalf("POST /bundles %d %.400s (was 422 no_applicable_formats before RB-71)", r.Status, r.Body)
	}
	if n, _ := r.json(t)["total"].(float64); n < 4 {
		t.Fatalf("bundle total %v", r.json(t)["total"])
	}
	b := a.waitBundle(r.json(t)["id"].(string))
	acts := map[string]bool{}
	for _, x := range b["items"].([]any) {
		it := x.(map[string]any)
		acts[it["act_code"].(string)] = true
	}
	for _, c := range []string{"code_oshwc", "code_wages", "code_ss"} {
		if !acts[c] {
			t.Errorf("bundle has no %s register: %v", c, acts)
		}
	}
	if acts["clra"] || acts["er"] || acts["mb"] || acts["bonus"] {
		t.Errorf("repealed-Act formats were queued for Oct 2026: %v", acts)
	}
}

// CLRA-04 (RB-71): in a Labour Code month each contractor at a site keeps its own
// OSH worker registers (employees, attendance, wages, leave), named after it;
// the establishment registers (accidents) stay one per site.
func TestOshRegistersPerContractorAtOneSite(t *testing.T) {
	e := newRealRulesEnv(t)
	a := e.client().mustRegister("osh-two@example.com")
	locs := [][]string{setCol(locRowOf("MH01", "Synthetic Mumbai site", "", "400063", "Maharashtra", "contractor_site", "state"), "Principal Employer", "BNP Paribas India Solutions Limited")}
	cons := [][]string{
		{"MH01", "Synthetic Housekeeping Co", "Synthetic address 3", "SYN-CLRA-1", "2027-03-31", "Housekeeping", "40"},
		{"MH01", "Synthetic Security Co", "", "SYN-CLRA-2", "", "Security", "12"},
	}
	m := a.startImport(importWorkbook(t, nil, locs, cons, nil))
	if m["status"] != "ready" {
		t.Fatalf("import %v", m["errors"])
	}
	orgMustStatus(t, a.do("POST", "/onboarding/imports/"+m["id"].(string)+"/commit", nil), 200, "commit")
	emps := [][]string{{"employee_code", "name", "location_name", "engaged_via", "nature", "contractor"},
		{"H1", "Synthetic housekeeper one", "MH01", "contractor", "contract", "Synthetic Housekeeping Co"},
		{"S1", "Synthetic guard one", "MH01", "contractor", "contract", "Synthetic Security Co"}}
	months := [][]string{{"employee_code", "location_name", "period", "days_worked", "gross", "total_deductions", "net_paid"},
		{"H1", "MH01", "2026-10", "26", "20000.00", "0.00", "20000.00"}, {"S1", "MH01", "2026-10", "26", "20000.00", "0.00", "20000.00"}}
	wb, err := writeXLSX([]xlsxSheet{{Name: "Employees", Rows: emps}, {Name: "Monthly", Rows: months}})
	if err != nil {
		t.Fatal(err)
	}
	up := a.upload("payroll.xlsx", wb)
	if up.Status != 201 {
		t.Fatalf("upload %d %.300s", up.Status, up.Body)
	}
	ds := up.json(t)["id"].(string)
	body := map[string]any{"dataset_id": ds, "period_from": "2026-10", "period_to": "2026-10", "act_codes": []string{"clra"}}
	ap := a.do("POST", "/applicability", body)
	if ap.Status != 200 {
		t.Fatalf("applicability %d %.300s", ap.Status, ap.Body)
	}
	perFormat := map[string]map[string]bool{}
	for _, x := range ap.json(t)["items"].([]any) {
		it := x.(map[string]any)
		if it["state"] != "applicable" {
			continue
		}
		id := it["format_id"].(string)
		c, _ := it["contractor"].(string)
		if perFormat[id] == nil {
			perFormat[id] = map[string]bool{}
		}
		perFormat[id][c] = true
	}
	split, single := 0, 0
	for id, cs := range perFormat {
		switch {
		case cs["Synthetic Housekeeping Co"] && cs["Synthetic Security Co"] && len(cs) == 2:
			split++
		case len(cs) == 1 && cs[""]:
			single++
			if strings.Contains(id, "employee-register") || strings.Contains(id, "attendance-register") || strings.Contains(id, "register-for-wages") || strings.Contains(id, "register-for-leave") {
				t.Errorf("worker register %s is not split per contractor", id)
			}
		default:
			t.Errorf("format %s rows per contractor: %v", id, cs)
		}
	}
	if split < 4 {
		t.Errorf("want the employee, attendance, wages and leave registers per contractor, got %d split (%d single)", split, single)
	}
	if single == 0 {
		t.Errorf("the accident register must stay one per site")
	}
	r := a.do("POST", "/bundles", body)
	if r.Status != 202 {
		t.Fatalf("bundle %d %.300s", r.Status, r.Body)
	}
	b := a.waitBundle(r.json(t)["id"].(string))
	for _, x := range b["items"].([]any) {
		it := x.(map[string]any)
		if c, _ := it["contractor"].(string); c != "" && !strings.HasSuffix(it["pdf_path"].(string), " (Contractor - "+c+").pdf") || strings.Contains(it["pdf_path"].(string), "/Contractor - ") {
			t.Errorf("item path %v", it["pdf_path"])
		}
	}
}
