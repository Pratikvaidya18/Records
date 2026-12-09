package platform

import (
	"strings"
	"testing"
)

// a1470fc: generating a return with a dataset that holds no data for the
// location echoed that dataset's name, which may be another client's. The
// refusal now names no dataset.
func TestReturnDatasetMismatchDoesNotEchoName(t *testing.T) {
	e := returnsEnv(t)
	admin := e.login(personaEmail("company_admin"), DemoPassword)
	wb, err := writeXLSX([]xlsxSheet{
		{Name: "Locations", Rows: [][]string{{"location_name", "state", "city", "establishment_types"}, {"Synthetic other site", "Karnataka", "Bengaluru", "shop"}}},
		{Name: "Employees", Rows: [][]string{{"employee_code", "name", "location_name"}, {"OC1", "Synthetic Other", "Synthetic other site"}}},
		{Name: "Monthly", Rows: [][]string{{"employee_code", "location_name", "period", "gross", "total_deductions", "net_paid"},
			{"OC1", "Synthetic other site", "2026-08", "20000.00", "0.00", "20000.00"}}},
	})
	if err != nil {
		t.Fatal(err)
	}
	up := admin.upload("Zeta Client Confidential Payroll.xlsx", wb)
	if up.Status != 201 {
		t.Fatalf("upload %d %.300s", up.Status, up.Body)
	}
	dsID := up.json(t)["id"].(string)
	pune := returnItem(t, admin, "2026-08", "2026-09", "Pune plant", "EPF", "2026-08")
	r := admin.do("POST", "/returns/"+pune+"/generate", map[string]any{"dataset_id": dsID})
	if r.Status != 422 || r.json(t)["code"] != "dataset_location_mismatch" {
		t.Fatalf("mismatch: %d %s", r.Status, r.Body)
	}
	if strings.Contains(string(r.Body), "Zeta") || strings.Contains(string(r.Body), "Confidential") {
		t.Fatalf("refusal echoes the dataset name: %s", r.Body)
	}
}
