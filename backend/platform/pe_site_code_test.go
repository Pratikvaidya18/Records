package platform

import "testing"

// Rule CONT-096 needs loc.registrations.pe_site_code at a contractor site,
// but neither the location API nor the input workbook accepted that key, so
// no client could ever clear it. Both paths must now carry it.
func TestPESiteCodeCanBeSupplied(t *testing.T) {
	e := newEnv(t)
	a := e.client().mustRegister("pesite@example.com")
	r := a.do("POST", "/locations", map[string]any{"name": "Contract yard", "state": "Karnataka", "city": "Bengaluru",
		"establishment_types": []string{"contractor_site"}, "principal_employer": "Synthetic PE Ltd", "contractor": "Synthetic Contractor",
		"registrations": map[string]string{"pe_site_code": "PE/KA/SITE-01"}})
	if r.Status != 201 {
		t.Fatalf("POST /locations with pe_site_code: %d %s", r.Status, r.Body)
	}
	if reg, _ := r.json(t)["registrations"].(map[string]any); reg["pe_site_code"] != "PE/KA/SITE-01" {
		t.Fatalf("pe_site_code not stored: %s", r.Body)
	}

	raw := map[string]rawSheet{
		"Locations": rawOf("Locations", []string{"location_name", "state", "city", "establishment_types", "principal_employer", "contractor", "reg_pe_site_code"},
			[]string{"Yard 2", "Karnataka", "Bengaluru", "contractor_site", "Synthetic PE Ltd", "Synthetic Contractor", "PE/KA/SITE-02"}),
		"Employees": rawOf("Employees", []string{"employee_code", "name", "location_name"}, []string{"C1", "Synthetic One", "Yard 2"}),
		"Monthly": rawOf("Monthly", []string{"employee_code", "location_name", "period", "gross", "total_deductions", "net_paid"},
			[]string{"C1", "Yard 2", "2026-09", "1000.00", "0.00", "1000.00"}),
	}
	pu, errs := parseUpload(raw, nil, "test", false)
	if len(errs) > 0 {
		t.Fatalf("upload errors %+v", errs)
	}
	if len(pu.newLocs) != 1 || pu.newLocs[0].Registrations["pe_site_code"] != "PE/KA/SITE-02" {
		t.Fatalf("uploaded pe_site_code %+v", pu.newLocs)
	}
}
