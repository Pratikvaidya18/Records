package platform

import (
	"strings"
	"testing"
)

func scopeWorkbook(t *testing.T, withLocations bool) []byte {
	t.Helper()
	sheets := []xlsxSheet{
		{Name: "Employees", Rows: [][]string{{"employee_code", "name", "location_name"}, {"EX001", "Example Employee", "Example office"}}},
		{Name: "Monthly", Rows: [][]string{{"employee_code", "location_name", "period", "gross", "total_deductions", "net_paid"},
			{"EX001", "Example office", "2026-08", "30000.00", "2000.00", "28000.00"}}},
	}
	if withLocations {
		sheets = append([]xlsxSheet{{Name: "Locations", Rows: [][]string{{"location_name", "state", "city", "establishment_types"},
			{"Example office", "Karnataka", "Bengaluru", "shop;commercial"}}}}, sheets...)
	}
	b, err := writeXLSX(sheets)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// Diagnosis #7: the same workbook uploaded in a second client used to
// resolve "Example office" to the first client's place and fail the whole
// upload with 403 out_of_scope. It now creates the place in the active
// client; without a Locations row it says why instead of 403.
func TestUploadInSecondClientDoesNotHitOtherClientsLocation(t *testing.T) {
	e := newEnv(t)
	a := e.client().mustRegister("scope7@example.com")
	if r := a.upload("w.xlsx", scopeWorkbook(t, true)); r.Status != 201 {
		t.Fatalf("first client: %d %s", r.Status, r.Body)
	}
	two := orgMustStatus(t, a.do("POST", "/entities", map[string]any{"name": "Client Two Pvt Ltd", "code": "CL2"}), 201, "create client")["id"].(string)
	orgMustStatus(t, a.do("PUT", "/me/context", map[string]any{"entity_id": two}), 200, "choose client two")
	r := a.upload("w.xlsx", scopeWorkbook(t, true))
	if r.Status != 201 {
		t.Fatalf("second client, same workbook: %d %s", r.Status, r.Body)
	}
	locs, _ := e.srv.repo.ListLocations(a.org)
	n := 0
	for _, l := range locs {
		if l.Name == "Example office" {
			n++
		}
	}
	if n != 2 {
		t.Fatalf("want Example office in both clients, got %d", n)
	}
	// a third client, file without a Locations sheet: a clear 422, not 403
	three := orgMustStatus(t, a.do("POST", "/entities", map[string]any{"name": "Client Three Pvt Ltd", "code": "CL3"}), 201, "create client")["id"].(string)
	orgMustStatus(t, a.do("PUT", "/me/context", map[string]any{"entity_id": three}), 200, "choose client three")
	r = a.upload("w.xlsx", scopeWorkbook(t, false))
	if r.Status != 422 || !strings.Contains(string(r.Body), "place of another client") {
		t.Fatalf("third client without Locations: %d %s", r.Status, r.Body)
	}
}
