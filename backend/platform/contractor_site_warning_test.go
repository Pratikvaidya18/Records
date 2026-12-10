package platform

import (
	"testing"
)

// Team gaps item 7 (acceptance: "when the condition holds and the cell is
// blank the row gets a warning (never a block), e.g. contractor site without
// principal employer"). Before, the standard upload refused the whole file
// with "principal_employer and contractor are required for a contractor_site".
func TestStandardUploadContractorSiteWithoutPartiesWarns(t *testing.T) {
	e := newEnv(t)
	a := e.client().mustRegister("contractor-warn@example.com")
	b, err := writeXLSX([]xlsxSheet{
		{Name: "Locations", Rows: [][]string{
			{"location_name", "state", "city", "establishment_types", "principal_employer", "contractor"},
			{"Synthetic Contract Site", "Maharashtra", "Pune", "contractor_site", "", ""},
			{"Synthetic PE Site", "Maharashtra", "Pune", "contractor_site", "Synthetic Principal Employer", ""},
			{"Synthetic Contractor Site", "Maharashtra", "Pune", "factory;contractor_site", "", "Synthetic Contractor"},
		}},
		{Name: "Employees", Rows: [][]string{
			{"employee_code", "name", "location_name"},
			{"E1", "Synthetic One", "Synthetic Contract Site"},
		}},
		{Name: "Monthly", Rows: [][]string{
			{"employee_code", "location_name", "period", "gross", "total_deductions", "net_paid"},
			{"E1", "Synthetic Contract Site", "2026-09", "1000.00", "0.00", "1000.00"},
		}},
	})
	if err != nil {
		t.Fatal(err)
	}
	r := a.upload("contractor-site.xlsx", b)
	if r.Status != 201 {
		t.Fatalf("contractor site without parties must be accepted: %d %s", r.Status, r.Body)
	}
	warns, _ := r.json(t)["warnings"].([]any)
	var got []map[string]any
	for _, w := range warns {
		m := w.(map[string]any)
		if m["code"] == "COND-CLRA" {
			got = append(got, m)
		}
	}
	if len(got) != 1 {
		t.Fatalf("want one COND-CLRA warning (row 2 only), got %v in %s", got, r.Body)
	}
	w := got[0]
	if w["sheet"] != "Locations" || w["row"].(float64) != 2 || w["column"] != "principal_employer" ||
		w["message"] != "Principal employer or contractor is usually needed when the location is a contractor site. It was left blank; the register prints it blank." {
		t.Fatalf("warning %v", w)
	}
	// the location itself was created
	if _, ok := demoLocIDs(t, a)["Synthetic Contract Site"]; !ok {
		t.Fatal("location not created")
	}
}
