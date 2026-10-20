// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

import (
	"sort"
	"strings"
	"testing"
)

// R07.14: a transfer between sites is a dated assignment; each site's
// registers for a period follow it, and a wage row under a site the
// employee was not assigned to that month is refused.
func TestEmployeeTransfersAreDatedAndRegistersFollowThem(t *testing.T) {
	e := newEnv(t)
	a := e.client().mustRegister("transfers@example.com")
	m := a.startImport(importWorkbook(t, nil, [][]string{
		locRowOf("TA01", "Synthetic site A", "", "641604", "", "contractor_site", ""),
		locRowOf("TB01", "Synthetic site B", "", "641604", "", "contractor_site", ""),
	}, [][]string{{"TA01", "Synthetic Contractor A", "", "", "", "", ""}, {"TB01", "Synthetic Contractor B", "", "", "", "", ""}}, nil))
	orgMustStatus(t, a.do("POST", "/onboarding/imports/"+m["id"].(string)+"/commit", nil), 200, "sites")

	emps := [][]string{{"employee_code", "name", "location_name", "doj", "engaged_via", "nature"},
		{"W1", "Synthetic mover", "TA01", "2026-01-01", "contractor", "contract"},
		{"W3", "Synthetic late mover", "TA01", "2026-01-01", "contractor", "contract"}}
	transfers := [][]string{{"employee_code", "location_name", "effective_date", "reason"},
		{"W1", "TB01", "2026-08-15", "Transfer"}, {"W3", "TB01", "2026-09-10", "Transfer"}}
	month := func(code, loc, p string) []string {
		return []string{code, loc, p, "26", "20000.00", "0.00", "20000.00"}
	}
	hdr := []string{"employee_code", "location_name", "period", "days_worked", "gross", "total_deductions", "net_paid"}
	upload := func(months ...[]string) resp {
		wb, err := writeXLSX([]xlsxSheet{{Name: "Employees", Rows: emps}, {Name: "Monthly", Rows: append([][]string{hdr}, months...)}, {Name: "Transfers", Rows: transfers}})
		if err != nil {
			t.Fatal(err)
		}
		return a.upload("payroll.xlsx", wb)
	}
	// wages under site B in July, before the transfer: refused
	if r := upload(month("W1", "TB01", "2026-07"), month("W3", "TA01", "2026-07")); r.Status != 422 || !strings.Contains(string(r.Body), "not assigned to this site in 2026-07") {
		t.Fatalf("wrong-site wages %d %.300s", r.Status, r.Body)
	}
	up := upload(month("W1", "TA01", "2026-07"), month("W1", "TA01", "2026-08"), month("W1", "TB01", "2026-08"), month("W1", "TB01", "2026-09"),
		month("W3", "TA01", "2026-07"), month("W3", "TA01", "2026-08"), month("W3", "TA01", "2026-09"))
	if up.Status != 201 {
		t.Fatalf("upload %d %.300s", up.Status, up.Body)
	}
	ds := up.json(t)["id"].(string)
	stored, err := e.srv.repo.Dataset(a.org, ds)
	if err != nil {
		t.Fatal(err)
	}
	var w1 = stored.Employees[0]
	if len(w1.Assignments) != 2 || w1.Assignments[0].To != "2026-08-14" || w1.Assignments[1].From != "2026-08-15" || w1.Assignments[1].To != "" {
		t.Fatalf("assignments %+v", w1.Assignments)
	}
	r := a.do("POST", "/bundles", map[string]any{"dataset_id": ds, "period_from": "2026-07", "period_to": "2026-09", "act_codes": []string{"clra"}})
	if r.Status != 202 {
		t.Fatalf("bundle %d %.300s", r.Status, r.Body)
	}
	a.waitBundle(r.json(t)["id"].(string))
	got := map[string]string{}
	for _, req := range e.rend.requests() {
		var codes []string
		for _, em := range req.Employees {
			if em.LocationID != req.Location.ID {
				t.Fatalf("%s %s lists %s at another site", req.Location.Name, req.Period, em.Code)
			}
			codes = append(codes, em.Code)
		}
		sort.Strings(codes)
		got[req.Location.Name+" "+req.Period] = strings.Join(codes, ",")
	}
	want := map[string]string{
		"Synthetic site A 2026-07": "W1,W3", "Synthetic site A 2026-08": "W1,W3", "Synthetic site A 2026-09": "W3",
		"Synthetic site B 2026-08": "W1", "Synthetic site B 2026-09": "W1,W3", // W3 joined B on 10 Sep; paid by A
	}
	for k, v := range want {
		if got[k] != v {
			t.Fatalf("%s: got %q want %q (all %v)", k, got[k], v, got)
		}
	}
}
