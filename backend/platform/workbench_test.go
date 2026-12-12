// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"interim-registers/workforce"
)

func wbtAttendance(days int, present map[int]string) []string {
	out := make([]string, days)
	for i := range out {
		out[i] = "A"
		if c, ok := present[i+1]; ok {
			out[i] = c
		}
	}
	return out
}

func wbtSpan(from, to int, code string) map[int]string {
	m := map[int]string{}
	for d := from; d <= to; d++ {
		m[d] = code
	}
	return m
}

func wbtMerge(ms ...map[int]string) map[int]string {
	out := map[int]string{}
	for _, m := range ms {
		for k, v := range m {
			out[k] = v
		}
	}
	return out
}

// wbSetup: a contractor site and a shop with hand-worked data.
func wbSetup(t *testing.T) (*testEnv, *client, string, string) {
	t.Helper()
	e := returnsEnv(t)
	admin := e.login(personaEmail("company_admin"), DemoPassword)
	site := svcStatus(t, admin.do("POST", "/locations", map[string]any{"name": "Hosur contractor site", "state": "Tamil Nadu", "city": "Hosur", "pin": "635109",
		"address": "1 Test Road", "establishment_types": []string{"contractor_site"}, "contractor": "Test Contractor LLP (synthetic)",
		"principal_employer": "Test Principal Ltd (synthetic)", "registrations": map[string]string{"clra_licence": "SYN-CLRA-9"}}), 201, "site")["id"].(string)
	shop := svcStatus(t, admin.do("POST", "/locations", map[string]any{"name": "Bengaluru test shop", "state": "Karnataka", "city": "Bengaluru", "pin": "560001",
		"address": "5 Test Street", "establishment_types": []string{"shop"}, "nature_of_work": "Retail of stationery"}), 201, "shop")["id"].(string)
	emp := func(code, g, dob, loc string) workforce.Employee {
		return workforce.Employee{Code: code, Name: "Test " + code, Gender: g, DOB: dob, LocationID: loc}
	}
	rec := func(code, loc, period string, att []string, worked, gross, ded, ot string) workforce.MonthRecord {
		return workforce.MonthRecord{EmployeeCode: code, LocationID: loc, Period: period, Attendance: att, DaysWorked: worked, Gross: gross, TotalDeduct: ded, OTHours: ot,
			Earnings: map[string]string{}, Deductions: map[string]string{}}
	}
	months := []workforce.MonthRecord{
		rec("C1", site, "2026-05", wbtAttendance(31, wbtSpan(1, 10, "P")), "10", "15000.00", "1800.00", "4"),
		rec("C2", site, "2026-05", wbtAttendance(31, wbtSpan(1, 5, "P")), "5", "7500.50", "900.06", "0"),
		rec("C3", site, "2026-05", wbtAttendance(31, wbtMerge(wbtSpan(6, 10, "P"), map[int]string{11: "HD"})), "5.5", "9000.25", "1080.03", "2"),
		rec("C1", site, "2026-06", wbtAttendance(30, wbtSpan(1, 3, "P")), "3", "4500.00", "540.00", "1"),
		rec("C3", site, "2026-06", wbtAttendance(30, wbtSpan(1, 3, "P")), "3", "4500.00", "540.00", "1"),
	}
	b1 := rec("B1", shop, "2025-10", nil, "26", "20000.00", "0", "0")
	b1.Bonus = &workforce.BonusCase{AccountingYear: "2024-25", Eligible: "Y", Percentage: "8.33", Amount: "6997.20", NetPayable: "6997.20", PaymentDate: "2025-10-15"}
	b2 := rec("B2", shop, "2025-10", nil, "26", "18000.00", "0", "0")
	b2.Bonus = &workforce.BonusCase{AccountingYear: "2024-25", Eligible: "Y", Percentage: "8.33", Amount: "5000.00", PujaInterimPaid: "1000.00", NetPayable: "3500.00", PaymentDate: "2025-10-15"}
	b3 := rec("B3", shop, "2025-10", nil, "26", "30000.00", "0", "0")
	b3.Bonus = &workforce.BonusCase{AccountingYear: "2024-25", Eligible: "N", Amount: "0.00"}
	months = append(months, b1, b2, b3)
	ds := workforce.Dataset{ID: newID("ds_"), OrgID: admin.org, Name: "Workbench test data (synthetic)", Origin: "upload",
		Periods: []string{"2025-10", "2026-05", "2026-06"}, CreatedAt: e.clock.Now().Add(time.Hour),
		Employees: []workforce.Employee{emp("C1", "M", "1990-01-01", site), emp("C2", "M", "1985-05-05", site), emp("C3", "F", "1995-02-02", site),
			emp("B1", "F", "1992-03-03", shop), emp("B2", "M", "1993-04-04", shop), emp("B3", "M", "1980-01-01", shop)},
		Months: months}
	if err := e.srv.repo.PutDataset(ds); err != nil {
		t.Fatal(err)
	}
	return e, admin, site, shop
}

func wbtReadCells(t *testing.T, xlsx []byte, cells ...string) map[string]string {
	t.Helper()
	dir := t.TempDir()
	p := filepath.Join(dir, "out.xlsx")
	if err := os.WriteFile(p, xlsx, 0o600); err != nil {
		t.Fatal(err)
	}
	script := `import sys,json
from openpyxl import load_workbook
ws=load_workbook(sys.argv[1]).active
out={}
for c in sys.argv[2:]:
    x=ws[c]
    out[c]=("" if x.value is None else str(x.value))+"|"+x.data_type
f=[c.coordinate for r in ws.iter_rows() for c in r if c.data_type=="f"]
out["__formulas"]=str(len(f))
print(json.dumps(out))`
	out, err := exec.Command("python3", append([]string{"-I", "-c", script, p}, cells...)...).CombinedOutput()
	if err != nil {
		t.Fatalf("openpyxl read: %v %s", err, out)
	}
	var m map[string]string
	if err := json.Unmarshal(out, &m); err != nil {
		t.Fatal(err)
	}
	return m
}

func TestWorkbenchCLRAXXIVPrefillVersionsGenerate(t *testing.T) {
	e, admin, site, _ := wbSetup(t)
	admin.openDownloads() // item 3: this test is not about the approval gate (default on since 11 Dec 2026)
	auditor := e.login(personaEmail("auditor"), DemoPassword)
	svcStatus(t, admin.do("POST", "/workbench/drafts", map[string]any{"form_id": "C-L-CLRA-XXIV", "location_id": site, "period": "2026-05"}), 422, "bad half-year")
	svcStatus(t, auditor.do("POST", "/workbench/drafts", map[string]any{"form_id": "C-L-CLRA-XXIV", "location_id": site, "period": "2026-06"}), 403, "auditor opens")
	d := svcStatus(t, admin.do("POST", "/workbench/drafts", map[string]any{"form_id": "C-L-CLRA-XXIV", "location_id": site, "period": "2026-06"}), 201, "open")
	id := d["id"].(string)
	// Hand-worked from the data above (Jan–Jun 2026; records in May and June):
	want := map[string]string{
		"A5": "30-06-2026", "E8": "Test Contractor LLP (synthetic)", "E9": "Hosur contractor site, 1 Test Road, Hosur, Tamil Nadu 635109",
		"E10": "Test Principal Ltd (synthetic)",
		"E14": "14",                                    // days with anyone present: 1–11 May, 1–3 June
		"A17": "2", "C17": "1", "D17": "0", "E17": "2", // max present on a day: 1–5 May C1+C2; C3 alone on 11 May
		"E21": "8",                                             // OT hours 4+0+2+1+1
		"A24": "18", "C24": "8.50", "D24": "0", "E24": "26.50", // days worked: men 10+5+3, women 5.5+3
		"A27": "27000.50", "C27": "13500.25", "E27": "40500.75",
		"A30": "3240.06", "C30": "1620.03", "E30": "4860.09",
		"C40": "Hosur",
	}
	vals := d["values"].(map[string]any)
	for k, v := range want {
		if vals[k] != v {
			t.Errorf("prefill %s = %v, want %s (source %v)", k, vals[k], v, d["prefill"].(map[string]any)[k])
		}
	}
	val := d["validation"].(map[string]any)
	if val["complete"] != false || !strings.Contains(string(svcJSON(val["missing"])), "Duration of contract") {
		t.Fatalf("validation %v", val)
	}
	// the auditor may read it
	svcStatus(t, auditor.do("GET", "/workbench/drafts/"+id, nil), 200, "auditor reads")
	// generating before a save is refused
	svcStatus(t, admin.do("POST", "/workbench/drafts/"+id+"/generate", nil), 409, "generate unsaved")

	// version 1 with a wrong total: saved, but generation blocked
	v := map[string]string{}
	for k, x := range vals {
		v[k] = x.(string)
	}
	v["E24"] = "27"
	d = svcStatus(t, admin.do("PUT", "/workbench/drafts/"+id, map[string]any{"values": v, "base_version": 0, "note": "first pass"}), 200, "save v1")
	if d["version"].(float64) != 1 || !strings.Contains(string(svcJSON(d["validation"])), "does not equal the sum") {
		t.Fatalf("v1 %v", d["validation"])
	}
	r := admin.do("POST", "/workbench/drafts/"+id+"/generate", nil)
	if r.Status != 422 || !strings.Contains(string(r.Body), "incomplete") {
		t.Fatalf("incomplete generate %d %s", r.Status, r.Body)
	}
	// a stale base version is a conflict; an unchanged save adds no version
	svcStatus(t, admin.do("PUT", "/workbench/drafts/"+id, map[string]any{"values": v, "base_version": 0}), 409, "stale save")
	if d = svcStatus(t, admin.do("PUT", "/workbench/drafts/"+id, map[string]any{"values": v, "base_version": 1}), 200, "same"); d["version"].(float64) != 1 || d["unchanged"] != true {
		t.Fatalf("unchanged save made a version")
	}
	svcStatus(t, admin.do("PUT", "/workbench/drafts/"+id, map[string]any{"values": map[string]string{"ZZ1": "x"}, "base_version": 1}), 422, "unknown field")

	// version 2 complete
	v["E24"] = "26.50"
	for k, x := range map[string]string{"E11": "01-01-2026 to 31-12-2026", "E12": "151", "E13": "151", "E18": "8 hours, spread over 9 hours",
		"E19": "Yes, Sunday", "E20": "Yes", "E32": "No", "E33": "Yes — rest room near the gate", "E34": "Yes", "E35": "N.A.", "E36": "Yes", "C41": "15-07-2026"} {
		v[k] = x
	}
	v["A5"] = "=30-06-2026" // a formula-looking value stays text
	d = svcStatus(t, admin.do("PUT", "/workbench/drafts/"+id, map[string]any{"values": v, "base_version": 1, "note": "complete"}), 200, "save v2")
	if d["validation"].(map[string]any)["errors"] == nil || len(d["validation"].(map[string]any)["errors"].([]any)) != 1 {
		t.Fatalf("A5 '=' should fail the date check: %v", d["validation"])
	}
	v["A5"] = "30-06-2026"
	d = svcStatus(t, admin.do("PUT", "/workbench/drafts/"+id, map[string]any{"values": v, "base_version": 2, "note": "complete"}), 200, "save v3")
	if d["validation"].(map[string]any)["complete"] != true {
		t.Fatalf("v3 not complete: %v", d["validation"])
	}
	if len(d["versions"].([]any)) != 3 {
		t.Fatalf("versions %v", d["versions"])
	}
	old := svcStatus(t, admin.do("GET", "/workbench/drafts/"+id+"/versions/1", nil), 200, "v1")
	if old["values"].(map[string]any)["E24"] != "27" {
		t.Fatalf("version 1 values %v", old["values"])
	}
	svcStatus(t, auditor.do("POST", "/workbench/drafts/"+id+"/generate", nil), 403, "auditor generates")
	g := svcStatus(t, admin.do("POST", "/workbench/drafts/"+id+"/generate", nil), 200, "generate")["generated"].(map[string]any)
	sub0, _ := e.srv.repo.Subscription(admin.org)
	f := admin.do("GET", strings.TrimPrefix(g["download_url"].(string), "/api/v2"), nil)
	if f.Status != 200 || f.Header.Get("X-Records-Note") != workbenchLabel {
		t.Fatalf("download %d %s", f.Status, f.Body)
	}
	sub1, _ := e.srv.repo.Subscription(admin.org)
	if sub1.BundlesUsed != sub0.BundlesUsed+1 {
		t.Fatalf("download not charged like a return file: %d → %d", sub0.BundlesUsed, sub1.BundlesUsed)
	}
	admin.do("GET", strings.TrimPrefix(g["download_url"].(string), "/api/v2"), nil)
	if sub2, _ := e.srv.repo.Subscription(admin.org); sub2.BundlesUsed != sub1.BundlesUsed {
		t.Fatal("second download charged again")
	}
	cells := wbtReadCells(t, f.Body, "A5", "E8", "E14", "A17", "E17", "A24", "C24", "E24", "C27", "E27", "E30", "E33", "C40", "C41")
	for k, w := range map[string]string{
		"A5": "Half year ending 30-06-2026|s", "E8": "Test Contractor LLP (synthetic)|s", "E14": "14|s", "A17": "2|s", "E17": "2|s",
		"A24": "18|s", "C24": "8.50|s", "E24": "26.50|s", "C27": "13500.25|s", "E27": "40500.75|s", "E30": "4860.09|s",
		"E33": "Yes — rest room near the gate|s", "C40": "Place: Hosur|s", "C41": "Date: 15-07-2026|s", "__formulas": "0",
	} {
		if cells[k] != w {
			t.Errorf("cell %s = %q, want %q", k, cells[k], w)
		}
	}
	// another org cannot open the draft
	other := e.client().mustRegister("wb.other@example.com")
	svcStatus(t, other.do("GET", "/workbench/drafts/"+id, nil), 404, "cross-org draft")
	svcStatus(t, other.do("GET", strings.TrimPrefix(g["download_url"].(string), "/api/v2"), nil), 404, "cross-org file")
	// reopening the same return gives the same draft
	if d := svcStatus(t, admin.do("POST", "/workbench/drafts", map[string]any{"form_id": "C-L-CLRA-XXIV", "location_id": site, "period": "2026-06"}), 200, "reopen"); d["id"] != id {
		t.Fatal("reopen created a second draft")
	}
}

func TestWorkbenchBonusFormD(t *testing.T) {
	e, admin, _, shop := wbSetup(t)
	admin.openDownloads() // item 3: this test is not about the approval gate (default on since 11 Dec 2026)
	_ = e
	d := svcStatus(t, admin.do("POST", "/workbench/drafts", map[string]any{"form_id": "C-L-BONUS-D", "location_id": shop, "period": "2025-03"}), 201, "open bonus")
	vals := d["values"].(map[string]any)
	// Register for accounting year 2024-25: B1 eligible, 6997.20 paid 15-10-2025;
	// B2 eligible, 5000.00 payable, 1000.00 interim + 3500.00 net paid 15-10-2025; B3 not eligible.
	for k, w := range map[string]string{"A4": "31-03-2025", "E7": "Bengaluru test shop, 5 Test Street, Bengaluru, Karnataka 560001",
		"E8": "Retail of stationery", "E9": "Karma Demo Manufacturing Pvt Ltd (SYNTHETIC)", "E10": "3", "E11": "2"} {
		if vals[k] != w {
			t.Errorf("bonus prefill %s = %v, want %s", k, vals[k], w)
		}
	}
	row := d["table_rows"].(map[string]any)["T14"].([]any)[0].([]any)
	wantRow := []string{"11997.20", "", "8.33", "11497.20", "15-10-2025", "Yes", ""}
	for i, w := range wantRow {
		if row[i] != w {
			t.Errorf("bonus row col %d = %v, want %s", i+1, row[i], w)
		}
	}
	v := map[string]string{}
	for k, x := range vals {
		v[k] = x.(string)
	}
	// three rows: more than the template's two styled rows
	rows := [][]string{{"11997.20", "", "8.33", "11497.20", "15-10-2025", "Yes", ""}, {"500.00", "Settlement 01-09-2025", "8.33", "500.00", "20-10-2025", "Yes", "arrears"}, {"0", "", "8.33", "0", "20-10-2025", "Yes", "nil"}}
	// a table's rows sent as a value get a 422 that says where they belong
	bad := map[string]string{"T14": "x"}
	if r := svcStatus(t, admin.do("PUT", "/workbench/drafts/"+d["id"].(string), map[string]any{"values": bad, "base_version": 0}), 422, "table as value"); !strings.Contains(fmt.Sprint(r["error"]), "table_rows") {
		t.Errorf("table-as-value error %v", r)
	}
	d = svcStatus(t, admin.do("PUT", "/workbench/drafts/"+d["id"].(string), map[string]any{"values": v, "table_rows": map[string]any{"T14": rows}, "base_version": 0}), 200, "save")
	if d["validation"].(map[string]any)["complete"] != true {
		t.Fatalf("bonus incomplete %v", d["validation"])
	}
	g := svcStatus(t, admin.do("POST", "/workbench/drafts/"+d["id"].(string)+"/generate", nil), 200, "generate")["generated"].(map[string]any)
	f := admin.do("GET", strings.TrimPrefix(g["download_url"].(string), "/api/v2"), nil)
	if f.Status != 200 {
		t.Fatalf("download %d", f.Status)
	}
	if xlsxPartsContain(t, f.Body, "Karma Returns Pack") {
		t.Error("the workbench workbook prints the owner pack label in its page footer")
	}
	cells := wbtReadCells(t, f.Body, "A4", "E10", "E11", "A14", "D14", "E14", "F14", "B15", "G16", "C17")
	for k, w := range map[string]string{"A4": "Annual Return – Bonus paid to employees for the accounting year ending on the 31-03-2025|s",
		"E10": "3|s", "E11": "2|s", "A14": "11997.20|s", "D14": "11497.20|s", "E14": "15-10-2025|s", "F14": "Yes|s",
		"B15": "Settlement 01-09-2025|s", "G16": "nil|s", "C17": "Signature of the employer of his agent|s", "__formulas": "0"} {
		if cells[k] != w {
			t.Errorf("bonus cell %s = %q, want %q", k, cells[k], w)
		}
	}
}

func TestWorkbenchUnsupportedForm(t *testing.T) {
	_, admin, _, shop := wbSetup(t)
	r := admin.do("POST", "/workbench/drafts", map[string]any{"form_id": "TN-FACT-22", "location_id": shop, "period": "2025-12"})
	if r.Status != 422 || !strings.Contains(string(r.Body), "format_not_supported") {
		t.Fatalf("TN-FACT-22: %d %s", r.Status, r.Body)
	}
	forms := svcStatus(t, admin.do("GET", "/workbench/forms", nil), 200, "forms")["items"].([]any)
	if len(forms) != 12 {
		t.Fatalf("forms %d", len(forms))
	}
}
