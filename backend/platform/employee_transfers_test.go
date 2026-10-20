// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

import (
	"sort"
	"strings"
	"testing"

	"interim-registers/workforce"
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
	got, dates := map[string]string{}, map[string]string{}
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
		for _, em := range req.Employees { // registers of employment print the dates of this site
			dates[req.Location.Name+" "+req.Period+" "+em.Code] = em.DOJ + "/" + em.DOL
		}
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
	for k, v := range map[string]string{
		"Synthetic site A 2026-07 W1": "2026-01-01/2026-08-14", "Synthetic site A 2026-08 W1": "2026-01-01/2026-08-14",
		"Synthetic site B 2026-08 W1": "2026-08-15/", "Synthetic site B 2026-09 W3": "2026-09-10/", "Synthetic site A 2026-09 W3": "2026-01-01/2026-09-09",
	} {
		if dates[k] != v {
			t.Fatalf("%s: register dates %q want %q", k, dates[k], v)
		}
	}

	// the transfer history screen: assignments, registers per site and month
	h := orgMustStatus(t, a.do("GET", "/datasets/"+ds+"/employees/W1/transfers", nil), 200, "history")
	if len(h["assignments"].([]any)) != 2 {
		t.Fatalf("history assignments %v", h["assignments"])
	}
	var aug []any
	for _, p := range h["periods"].([]any) {
		if pm := p.(map[string]any); pm["period"] == "2026-08" {
			aug = pm["sites"].([]any)
		}
	}
	if len(aug) != 2 || aug[1].(map[string]any)["register_doj"] != "2026-08-15" || aug[0].(map[string]any)["register_dol"] != "2026-08-14" {
		t.Fatalf("August sites %v", aug)
	}
	if l := orgTestItems(t, a.do("GET", "/datasets/"+ds+"/transfers", nil)); len(l) != 2 {
		t.Fatalf("transferred employees %v", l)
	}

	// a dated correction creates a new dataset version; the upload is unchanged
	sites := map[string]string{}
	for _, x := range h["assignments"].([]any) {
		xm := x.(map[string]any)
		sites[xm["location_name"].(string)] = xm["location_id"].(string)
	}
	bad := []map[string]string{{"location_id": sites["Synthetic site A"], "from": "2026-01-01", "to": "2026-09-30"}, {"location_id": sites["Synthetic site B"], "from": "2026-10-01"}}
	if r := a.do("POST", "/datasets/"+ds+"/employees/W1/transfers", map[string]any{"assignments": bad, "reason": "Late move"}); r.Status != 422 || !strings.Contains(string(r.Body), "wages for 2026-08") {
		t.Fatalf("correction contradicting wages %d %.300s", r.Status, r.Body)
	}
	good := []map[string]string{{"location_id": sites["Synthetic site A"], "from": "2026-01-01", "to": "2026-08-19"}, {"location_id": sites["Synthetic site B"], "from": "2026-08-20", "reason": "Transfer"}}
	if r := a.do("POST", "/datasets/"+ds+"/employees/W1/transfers", map[string]any{"assignments": good}); r.Status != 422 {
		t.Fatalf("correction without a reason %d", r.Status)
	}
	c := orgMustStatus(t, a.do("POST", "/datasets/"+ds+"/employees/W1/transfers", map[string]any{"assignments": good, "reason": "Transfer order dated 20 Aug"}), 201, "correction")
	nd := c["dataset"].(map[string]any)
	if nd["id"] == ds || nd["parent_id"] != ds || !strings.Contains(nd["provenance"].(string), "Transfer order dated 20 Aug") {
		t.Fatalf("new version %v", nd)
	}
	if orig, _ := e.srv.repo.Dataset(a.org, ds); orig.Employees[0].Assignments[1].From != "2026-08-15" {
		t.Fatalf("the uploaded dataset changed: %+v", orig.Employees[0].Assignments)
	}
	if fixed, _ := e.srv.repo.Dataset(a.org, nd["id"].(string)); fixed.Employees[0].Assignments[1].From != "2026-08-20" {
		t.Fatalf("correction not in the new version: %+v", fixed.Employees[0].Assignments)
	}
}

// The joining_dates layout property: site-based Acts default to the dates of
// deployment at the site, every other register to the dates of joining and
// leaving the employer; a layout may set either explicitly.
func TestTransferJoiningDatesFollowTheFormatSetting(t *testing.T) {
	w := workforce.Employee{Code: "W1", DOJ: "2026-01-01", LocationID: "loc-a", Assignments: []workforce.EmployeeAssignment{
		{LocationID: "loc-a", From: "2026-01-01", To: "2026-08-14"}, {LocationID: "loc-b", From: "2026-08-15"}}}
	cols := []workforce.Column{{Key: "c1", Binding: "emp.doj"}, {Key: "c2", Binding: "emp.dol"}}
	for _, c := range []struct {
		act, setting, want string
	}{
		{"clra", "", "2026-08-15/"}, {"bocw", "", "2026-08-15/"}, {"ismw", "", "2026-08-15/"},
		{"se", "", "2026-01-01/"}, {"factories", "", "2026-01-01/"}, {"mb", "", "2026-01-01/"},
		{"se", "site", "2026-08-15/"}, {"clra", "establishment", "2026-01-01/"},
	} {
		entry := workforce.FormatEntry{ActCode: c.act, JoiningDates: c.setting, Columns: cols}
		got := transferRenderEmployees(entry, []workforce.Employee{w}, nil, "loc-b", "2026-09")
		if len(got) != 1 || got[0].DOJ+"/"+got[0].DOL != c.want || got[0].LocationID != "loc-b" {
			t.Fatalf("%s %q: %+v, want %s", c.act, c.setting, got, c.want)
		}
	}
}
