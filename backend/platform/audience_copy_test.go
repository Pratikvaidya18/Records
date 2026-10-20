// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

import (
	"archive/zip"
	"bytes"
	"io"
	"strings"
	"testing"
)

// R04.05: a principal-employer login sees only its own site, never the
// statutory registers or the data; its audience copies are rendered with
// personal data removed and say they are not the statutory register.
func TestPrincipalEmployerLoginGetsMaskedAudienceCopiesOnly(t *testing.T) {
	e := newEnv(t)
	ctr := e.client().registerKind("pe-contractor@example.com", "contractor")
	m := ctr.startImport(importWorkbook(t, nil, [][]string{
		locRowOf("PA01", "Synthetic client site A", "", "641604", "", "contractor_site", ""),
		locRowOf("PB01", "Synthetic client site B", "", "641604", "", "contractor_site", ""),
	}, [][]string{{"PA01", "Synthetic Facility Co", "", "SYN-L-A", "", "Housekeeping", "10"}, {"PB01", "Synthetic Facility Co", "", "SYN-L-B", "", "Security", "10"}}, nil))
	orgMustStatus(t, ctr.do("POST", "/onboarding/imports/"+m["id"].(string)+"/commit", nil), 200, "sites")
	ids := map[string]string{}
	for _, l := range ctr.do("GET", "/locations", nil).json(t)["locations"].([]any) {
		lm := l.(map[string]any)
		ids[lm["name"].(string)] = lm["id"].(string)
	}
	siteA := ids["Synthetic client site A"]
	contract := orgMustStatus(t, ctr.do("POST", "/contracts", map[string]any{"principal_employer_name": "Synthetic PE Ltd", "principal_employer_address": "Synthetic address 1",
		"location_id": siteA, "work_order": "WO-PE-1", "start_date": "2026-01-01", "end_date": "2026-12-31", "headcount_cap": 5}), 201, "contract")

	emps := [][]string{{"employee_code", "name", "location_name", "dob", "father_or_spouse", "uan", "address", "engaged_via", "nature"},
		{"A1", "Synthetic worker A", "PA01", "1990-01-31", "Synthetic Parent", "100000000001", "1 Synthetic Home Road", "contractor", "contract"},
		{"B1", "Synthetic worker B", "PB01", "1991-02-28", "Synthetic Parent B", "100000000002", "2 Synthetic Home Road", "contractor", "contract"}}
	months := [][]string{{"employee_code", "location_name", "period", "days_worked", "gross", "total_deductions", "net_paid"},
		{"A1", "PA01", "2026-09", "26", "20000.00", "0.00", "20000.00"}, {"B1", "PB01", "2026-09", "26", "20000.00", "0.00", "20000.00"}}
	wb, err := writeXLSX([]xlsxSheet{{Name: "Employees", Rows: emps}, {Name: "Monthly", Rows: months}})
	if err != nil {
		t.Fatal(err)
	}
	ds := orgMustStatus(t, ctr.upload("payroll.xlsx", wb), 201, "payroll")["id"].(string)
	r := ctr.do("POST", "/bundles", map[string]any{"dataset_id": ds, "period_from": "2026-09", "period_to": "2026-09", "act_codes": []string{"clra"}})
	if r.Status != 202 {
		t.Fatalf("bundle %d %.300s", r.Status, r.Body)
	}
	bid := r.json(t)["id"].(string)
	ctr.waitBundle(bid)

	// the contractor adds a principal-employer login for site A only
	if r := ctr.do("POST", "/members", map[string]any{"email": "pe.client@example.com", "name": "Synthetic PE", "role": "principal_employer",
		"initial_password": "correct horse battery"}); r.Status < 400 {
		t.Fatalf("principal employer without sites %d", r.Status)
	}
	orgMustStatus(t, ctr.do("POST", "/members", map[string]any{"email": "pe.client@example.com", "name": "Synthetic PE", "role": "principal_employer",
		"location_ids": []string{siteA}, "initial_password": "correct horse battery"}), 201, "member")
	pe := e.client()
	login := pe.do("POST", "/auth/login", map[string]any{"email": "pe.client@example.com", "password": "correct horse battery"})
	if login.Status != 200 {
		t.Fatalf("login %d", login.Status)
	}
	pe.csrf = login.json(t)["csrf"].(string)

	// no statutory registers, data or other sites
	for _, path := range []string{"/bundles", "/bundles/" + bid, "/bundles/" + bid + "/download", "/datasets", "/contracts/" + contract["id"].(string) + "/assignments"} {
		if r := pe.do("GET", path, nil); r.Status != 403 && r.Status != 404 {
			t.Fatalf("principal employer reached %s: %d", path, r.Status)
		}
	}
	if r := pe.do("GET", "/contracts/"+contract["id"].(string)+"/audience?period=2026-09&view=contractor", nil); r.Status != 403 {
		t.Fatalf("contractor view for the principal employer %d", r.Status)
	}
	if r := pe.do("GET", "/contracts/"+contract["id"].(string)+"/audience?period=2026-09", nil); r.Status != 200 {
		t.Fatalf("masked view %d", r.Status)
	}
	list := orgTestItems(t, pe.do("GET", "/audience/bundles", nil))
	if len(list) != 1 || list[0]["items"].(float64) != 1 || strings.Join(orgAnyStrings(list[0]["sites"]), ",") != "Synthetic client site A" {
		t.Fatalf("audience bundles %v", list)
	}

	before := len(e.rend.requests())
	zr := pe.do("GET", "/audience/bundles/"+bid+".zip", nil)
	if zr.Status != 200 {
		t.Fatalf("audience zip %d %.200s", zr.Status, zr.Body)
	}
	z, err := zip.NewReader(bytes.NewReader(zr.Body), int64(len(zr.Body)))
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	var readme string
	for _, f := range z.File {
		names = append(names, f.Name)
		if strings.HasPrefix(f.Name, "README") {
			rc, _ := f.Open()
			b, _ := io.ReadAll(rc)
			readme = string(b)
		}
		if strings.Contains(f.Name, "site B") {
			t.Fatalf("another site's register in the audience copy: %s", f.Name)
		}
	}
	if len(names) != 2 || !strings.Contains(names[0], "AUDIENCE COPY") || !strings.Contains(readme, "NOT the statutory registers") {
		t.Fatalf("zip entries %v readme %q", names, readme)
	}
	reqs := e.rend.requests()[before:]
	if len(reqs) != 1 {
		t.Fatalf("audience renders %d", len(reqs))
	}
	req := reqs[0]
	if !strings.Contains(req.Status, "not the statutory register") || len(req.Employees) != 1 {
		t.Fatalf("audience render %q %d", req.Status, len(req.Employees))
	}
	w := req.Employees[0]
	if w.Name != "Synthetic worker A" || w.DOB != "" || w.FatherOrSpouse != "" || w.UAN != "" || w.Address != "" {
		t.Fatalf("personal data reached the audience copy: %+v", w)
	}
	// the statutory register rendered earlier kept every fact
	for _, q := range e.rend.requests()[:before] {
		for _, em := range q.Employees {
			if em.Code == "A1" && (em.DOB == "" || em.UAN == "") {
				t.Fatalf("statutory register lost data: %+v", em)
			}
		}
	}
	if r := pe.do("GET", "/audience/bundles/"+bid+"/items/2.pdf", nil); r.Status != 404 { // item 2 is site B
		t.Fatalf("another site's item %d", r.Status)
	}
}
