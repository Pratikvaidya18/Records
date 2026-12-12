package platform

import (
	"strings"
	"testing"

	"interim-registers/compliance"
)

// a1470fc: the employee-name check (b821d94, INTE-002 treats a blank name
// or a name equal to the code as missing) must hold whichever way the data
// arrives. Every upload path (dataset upload, bulk workbook, Karma
// workbook, mapping convert) goes through parseUploadScoped and the stored
// dataset is checked at register time, so a worker whose "name" is the code
// never prints as a name.
func TestNameCheckOnUploadPaths(t *testing.T) {
	// parser: standard and Karma workbooks keep the name as supplied (never
	// filled from the code), and a blank name is refused at the cell
	for _, base := range []func() map[string]rawSheet{karmaUploadBase, func() map[string]rawSheet {
		b := karmaUploadBase()
		b["Employees"] = rawOf("Employees", []string{"employee_code", "name", "location_name"}, []string{"S1", "Synthetic One", "Synthetic site"})
		b["Monthly"] = rawOf("Monthly", []string{"employee_code", "location_name", "period", "gross", "total_deductions", "net_paid"},
			[]string{"S1", "Synthetic site", "2026-09", "20000.00", "0.00", "20000.00"})
		return b
	}} {
		raw := base()
		raw["Employees"].rows[1][1] = xcell{V: "S1"}
		pu, errs := parseUpload(raw, nil, "test", false)
		if len(errs) > 0 {
			t.Fatalf("name = code: %+v", errs)
		}
		if pu.employees[0].Name != "S1" {
			t.Fatalf("name rewritten: %q", pu.employees[0].Name)
		}
		raw = base()
		raw["Employees"].rows[1][1] = xcell{V: ""}
		pu, errs = parseUpload(raw, nil, "test", false)
		if len(errs) == 0 && pu.employees[0].Name != "" {
			t.Fatalf("blank name filled with %q", pu.employees[0].Name)
		}
	}

	// end to end through /datasets/upload: the register is withheld
	e := newEnv(t)
	eng, err := compliance.New()
	if err != nil {
		t.Fatal(err)
	}
	e.srv.comp = eng // the real rules, not the fake
	a := e.client().mustRegister("namecheck@example.com")
	var wb []byte
	wb, err = writeXLSX([]xlsxSheet{
		{Name: "Locations", Rows: [][]string{{"location_name", "state", "city", "establishment_types"}, {"Synthetic site", "Karnataka", "Bengaluru", "shop;commercial"}}},
		{Name: "Employees", Rows: [][]string{{"employee_code", "name", "location_name"}, {"FFG001", "FFG001", "Synthetic site"}}},
		{Name: "Monthly", Rows: [][]string{{"employee_code", "location_name", "period", "days_worked", "gross", "total_deductions", "net_paid"},
			{"FFG001", "Synthetic site", "2026-09", "26", "20000.00", "0.00", "20000.00"}}},
	})
	if err != nil {
		t.Fatal(err)
	}
	up := a.upload("names.xlsx", wb)
	if up.Status != 201 {
		t.Fatalf("upload %d %.300s", up.Status, up.Body)
	}
	r := a.do("POST", "/bundles", map[string]any{"dataset_id": up.json(t)["id"].(string), "period_from": "2026-09", "period_to": "2026-09"})
	if r.Status != 202 {
		t.Fatalf("bundle %d %.300s", r.Status, r.Body)
	}
	b := a.waitBundle(r.json(t)["id"].(string))
	items, _ := b["items"].([]any)
	if len(items) == 0 {
		t.Fatalf("no items: %v", b)
	}
	for _, x := range items {
		it := x.(map[string]any)
		if it["status"] == "done" {
			t.Fatalf("register printed with the code as the name: %v", it)
		}
		if msg, _ := it["error"].(string); !strings.Contains(msg, "INTE-002") {
			t.Fatalf("item not withheld by INTE-002: %v", it)
		}
	}
	// E2E e683c0d item 6: the withheld bundle still has an advisory that
	// explains the withhold (printed now; 503 only when no PDF engine is
	// configured on the test machine), never 409 bundle_not_ready.
	adv := a.do("GET", "/bundles/"+b["id"].(string)+"/advisory.pdf", nil)
	if adv.Status == 409 || (adv.Status != 200 && adv.Status != 503) {
		t.Fatalf("advisory of a withheld bundle: %d %.300s", adv.Status, adv.Body)
	}
	if adv.Status == 200 && !strings.HasPrefix(string(adv.Body), "%PDF") {
		t.Fatalf("advisory is not a PDF: %.40q", adv.Body)
	}
	if adv.Status == 503 && !strings.Contains(string(adv.Body), "pdf_engine_unavailable") {
		t.Fatalf("advisory 503 for another reason: %.300s", adv.Body)
	}
}
