package platform

import (
	"strings"
	"testing"
	"time"

	"interim-registers/workforce"
)

// MW Form III and CLRA Form XXV (annual): fields derived from the dataset
// prefill with their source, the rest is marked for hand entry; and a
// location with no dataset is completed by direct entry and generated.
func TestWorkbenchMWIIIAndCLRAXXVBothPaths(t *testing.T) {
	e, admin, _, _ := wbSetup(t)
	admin.openDownloads() // item 3: this test is not about the approval gate (default on since 11 Dec 2026)
	site := svcStatus(t, admin.do("POST", "/locations", map[string]any{"name": "Pune works (synthetic)", "state": "Maharashtra", "city": "Pune", "pin": "411001",
		"address": "7 Test Lane", "establishment_types": []string{"contractor_site"}, "nature_of_work": "Packing and loading", "manager_name": "R. Test (synthetic)",
		"principal_employer": "Pune Principal Ltd (synthetic)"}), 201, "site")["id"].(string)
	bare := svcStatus(t, admin.do("POST", "/locations", map[string]any{"name": "Nashik depot (synthetic)", "state": "Maharashtra", "city": "Nashik", "pin": "422001",
		"address": "9 Test Road", "establishment_types": []string{"shop"}}), 201, "bare")["id"].(string)
	att := func(from, to int) []string { return wbtAttendance(31, wbtSpan(from, to, "P")) }
	rec := func(code string, a []string, worked, gross string) workforce.MonthRecord {
		return workforce.MonthRecord{EmployeeCode: code, LocationID: site, Period: "2026-03", Attendance: a, DaysWorked: worked, Gross: gross,
			Earnings: map[string]string{}, Deductions: map[string]string{}}
	}
	d1 := rec("D1", att(1, 20), "20", "20000.00")
	d1.Earnings["concessional_supply"] = "750.50"
	d1.Fines = []workforce.Event{{Date: "2026-03-10", Amount: "100.00"}}
	k1 := rec("K1", att(1, 10), "10", "9000.00")
	k2 := rec("K2", att(5, 12), "8", "7200.00")
	emp := func(code, g, via, contractor string) workforce.Employee {
		return workforce.Employee{Code: code, Name: "Test " + code, Gender: g, DOB: "1990-01-01", LocationID: site, EngagedVia: via, Contractor: contractor}
	}
	ds := workforce.Dataset{ID: newID("ds_"), OrgID: admin.org, Name: "MW and CLRA test data (synthetic)", Origin: "upload", Periods: []string{"2026-03"},
		CreatedAt: e.clock.Now().Add(2 * time.Hour),
		Employees: []workforce.Employee{emp("D1", "M", "direct", ""), emp("K1", "F", "contractor", "Alpha Services (synthetic)"), emp("K2", "M", "contractor", "Beta Labour (synthetic)")},
		Months:    []workforce.MonthRecord{d1, k1, k2}}
	if err := e.srv.repo.PutDataset(ds); err != nil {
		t.Fatal(err)
	}

	// From the dataset.
	d := svcStatus(t, admin.do("POST", "/workbench/drafts", map[string]any{"form_id": "C-L-MW-III", "location_id": site, "period": "2026-12"}), 201, "open MW-III")
	vals := d["values"].(map[string]any)
	for k, w := range map[string]string{
		"E10": "R. Test (synthetic)",
		"E12": "20", "E13": "38", // days with anyone present 1-20; 20+10+8 days worked
		"E17": "35449.50", "E18": "750.50", // gross 36200.00 less 750.50 in kind
		"D21": "1", "E21": "100",
	} {
		if vals[k] != w {
			t.Errorf("MW-III prefill %s = %v, want %s (%v)", k, vals[k], w, d["not_prefilled"].(map[string]any)[k])
		}
	}
	hand := strings.Join(toStrings(d["hand_entered"]), ",")
	for _, id := range []string{"D23", "E23", "C26", "E30"} {
		if !strings.Contains(","+hand+",", ","+id+",") {
			t.Errorf("MW-III %s not marked for hand entry: %s", id, hand)
		}
	}
	c := svcStatus(t, admin.do("POST", "/workbench/drafts", map[string]any{"form_id": "C-L-CLRA-XXV", "location_id": site, "period": "2026-12"}), 201, "open CLRA XXV")
	cv := c["values"].(map[string]any)
	for k, w := range map[string]string{"F12": "Packing and loading", "F13": "R. Test (synthetic)", "F14": "2", "F15": "Packing and loading",
		"F16": "12", "F17": "18", "F18": "1", "F19": "20", "F20": "20"} {
		if cv[k] != w {
			t.Errorf("CLRA XXV prefill %s = %v, want %s (%v)", k, cv[k], w, c["not_prefilled"].(map[string]any)[k])
		}
	}

	// Direct entry: no dataset for this location, every figure typed in.
	m := svcStatus(t, admin.do("POST", "/workbench/drafts", map[string]any{"form_id": "C-L-MW-III", "location_id": bare, "period": "2026-12"}), 201, "open bare MW-III")
	if np := m["not_prefilled"].(map[string]any); !strings.Contains(np["E17"].(string), "no dataset") {
		t.Errorf("bare E17 reason: %v", np["E17"])
	}
	v := map[string]string{}
	for k, x := range m["values"].(map[string]any) {
		v[k] = x.(string)
	}
	for k, x := range map[string]string{"E9": "Owner (synthetic), 1 Home Road, Nashik", "E10": "Manager (synthetic), 2 Home Road, Nashik",
		"E12": "300", "E13": "1500", "E14": "5", "E15": "5", "E16": "0", "E17": "450000.00", "E18": "0",
		"D21": "0", "E21": "0", "D22": "1", "E22": "250.00", "D23": "0", "E23": "0",
		"C26": "Nil", "E26": "0", "C27": "Nil", "E27": "0", "C28": "Nil", "E28": "0", "C29": "Nil", "E29": "0", "E30": "0", "C34": "15-01-2027"} {
		v[k] = x
	}
	m = svcStatus(t, admin.do("PUT", "/workbench/drafts/"+m["id"].(string), map[string]any{"values": v, "base_version": 0, "note": "typed in"}), 200, "save bare")
	if m["validation"].(map[string]any)["complete"] != true {
		t.Fatalf("direct entry incomplete: %v", m["validation"])
	}
	g := svcStatus(t, admin.do("POST", "/workbench/drafts/"+m["id"].(string)+"/generate", nil), 200, "generate bare")["generated"].(map[string]any)
	f := admin.do("GET", strings.TrimPrefix(g["download_url"].(string), "/api/v2"), nil)
	if f.Status != 200 {
		t.Fatalf("download %d", f.Status)
	}
	cells := wbtReadCells(t, f.Body, "E12", "E17", "E22", "D23", "E30")
	for k, w := range map[string]string{"E12": "300|s", "E17": "450000.00|s", "E22": "250.00|s", "D23": "0|s", "E30": "0|s", "__formulas": "0"} {
		if cells[k] != w {
			t.Errorf("bare cell %s = %q, want %q", k, cells[k], w)
		}
	}
}

func toStrings(x any) []string {
	var out []string
	if a, ok := x.([]any); ok {
		for _, v := range a {
			out = append(out, v.(string))
		}
	}
	return out
}
