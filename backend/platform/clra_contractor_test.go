// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

import (
	"strings"
	"testing"

	"interim-registers/workforce"
)

// Two contractors at one site: every per-contractor CLRA register is
// prepared once for each contractor, named after it, with its own header
// facts and only its own workers.
func TestCLRARegistersPerContractorAtOneSite(t *testing.T) {
	e := newEnv(t)
	a := e.client().mustRegister("clra-two@example.com")
	locs := [][]string{locRowOf("TN01", "Synthetic Coimbatore plant", "", "641604", "", "factory;contractor_site", "state")}
	cons := [][]string{
		{"TN01", "Synthetic Housekeeping Co", "Synthetic address 3", "SYN-CLRA-1", "2027-03-31", "Housekeeping", "40"},
		{"TN01", "Synthetic Security Co", "", "SYN-CLRA-2", "", "Security", "12"},
	}
	m := a.startImport(importWorkbook(t, nil, locs, cons, nil))
	if m["status"] != "ready" {
		t.Fatalf("import %v", m["errors"])
	}
	orgMustStatus(t, a.do("POST", "/onboarding/imports/"+m["id"].(string)+"/commit", nil), 200, "commit")

	emps := [][]string{{"employee_code", "name", "location_name", "engaged_via", "nature", "contractor"},
		{"H1", "Synthetic housekeeper one", "TN01", "contractor", "contract", "Synthetic Housekeeping Co"},
		{"H2", "Synthetic housekeeper two", "TN01", "contractor", "contract", "Synthetic Housekeeping Co"},
		{"S1", "Synthetic guard one", "TN01", "contractor", "contract", "Synthetic Security Co"},
		{"D1", "Synthetic direct worker", "TN01", "direct", "permanent", ""}}
	months := [][]string{{"employee_code", "location_name", "period", "days_worked", "gross", "total_deductions", "net_paid"}}
	for _, r := range emps[1:] {
		months = append(months, []string{r[0], "TN01", "2026-09", "26", "20000.00", "0.00", "20000.00"})
	}
	wb, err := writeXLSX([]xlsxSheet{{Name: "Employees", Rows: emps}, {Name: "Monthly", Rows: months}})
	if err != nil {
		t.Fatal(err)
	}
	up := a.upload("payroll.xlsx", wb)
	if up.Status != 201 {
		t.Fatalf("upload %d %.300s", up.Status, up.Body)
	}
	ds := up.json(t)["id"].(string)
	r := a.do("POST", "/bundles", map[string]any{"dataset_id": ds, "period_from": "2026-09", "period_to": "2026-09", "act_codes": []string{"clra"}})
	if r.Status != 202 {
		t.Fatalf("bundle %d %.300s", r.Status, r.Body)
	}
	b := a.waitBundle(r.json(t)["id"].(string))
	items := b["items"].([]any)
	if len(items) != 2 {
		t.Fatalf("want one register per contractor, got %d items", len(items))
	}
	got := map[string]string{}
	for _, x := range items {
		it := x.(map[string]any)
		c, _ := it["contractor"].(string)
		got[c] = it["pdf_path"].(string)
		if it["status"] != "done" || !strings.Contains(it["pdf_path"].(string), "/Contract Labour (R&A) Act 1970/") || !strings.HasSuffix(it["pdf_path"].(string), " (Contractor - "+c+").pdf") || strings.Contains(it["pdf_path"].(string), "/Contractor - ") {
			t.Fatalf("item %v", it)
		}
	}
	if got["Synthetic Housekeeping Co"] == "" || got["Synthetic Security Co"] == "" {
		t.Fatalf("contractors %v", got)
	}
	// each render carries its own contractor's facts and workers
	workers := map[string][]string{}
	for _, req := range e.rend.requests() {
		if req.Entry.ActCode != "clra" {
			continue
		}
		var codes []string
		for _, em := range req.Employees {
			codes = append(codes, em.Code)
		}
		workers[req.Location.Contractor+"|"+req.Location.Registrations["clra_licence"]+"|"+req.Location.NatureOfWork] = codes
	}
	if w := workers["Synthetic Housekeeping Co, Synthetic address 3|SYN-CLRA-1|Housekeeping"]; strings.Join(w, ",") != "H1,H2" {
		t.Fatalf("housekeeping render %v", workers)
	}
	if w := workers["Synthetic Security Co|SYN-CLRA-2|Security"]; strings.Join(w, ",") != "S1" {
		t.Fatalf("security render %v", workers)
	}
}

func TestCLRARegisterOfContractorsStaysPerSite(t *testing.T) {
	if clraPerContractor(workforce.FormatEntry{ActCode: "clra", FormCode: "Form XII", Title: "Register of Contractors"}) {
		t.Fatal("the principal employer's register of contractors is one per site")
	}
	for _, title := range []string{"Muster Roll", "Register of Workmen employed by Contractor", "Register of Wages", "Wage Slip", "Employment Card"} {
		if !clraPerContractor(workforce.FormatEntry{ActCode: "clra", FormCode: "Form XII", Title: title}) {
			t.Fatalf("%s is kept per contractor", title)
		}
	}
}
