package platform

import "testing"

// A location entered as "Delhi" must be stored under the catalogue's name
// "New Delhi", through the API and through an upload; otherwise it matches no
// Delhi format (QA scenario SC-035, docs/project/GAPS_AND_BLOCKERS.md PG-14).
func TestDelhiStoredAsCatalogueState(t *testing.T) {
	for _, in := range []string{"Delhi", " delhi ", "NEW DELHI", "New Delhi"} {
		if got, ok := canonicalState(in); !ok || got != "New Delhi" {
			t.Fatalf("canonicalState(%q) = %q, %v", in, got, ok)
		}
	}
	if got, _ := canonicalState("karnataka"); got != "Karnataka" {
		t.Fatalf("canonicalState(karnataka) = %q", got)
	}

	e := newEnv(t)
	a := e.client().mustRegister("delhi@example.com")
	r := a.do("POST", "/locations", map[string]any{"name": "CP office", "state": "Delhi", "city": "New Delhi", "establishment_types": []string{"shop"}})
	if r.Status != 201 || r.json(t)["state"] != "New Delhi" {
		t.Fatalf("POST /locations Delhi: %d %s", r.Status, r.Body)
	}

	raw := map[string]rawSheet{
		"Locations": rawOf("Locations", []string{"location_name", "state", "city", "establishment_types"}, []string{"Delhi site", "Delhi", "Delhi", "shop"}),
		"Employees": rawOf("Employees", []string{"employee_code", "name", "location_name"}, []string{"D1", "Synthetic One", "Delhi site"}),
		"Monthly": rawOf("Monthly", []string{"employee_code", "location_name", "period", "gross", "total_deductions", "net_paid"},
			[]string{"D1", "Delhi site", "2026-09", "1000.00", "0.00", "1000.00"}),
	}
	pu, errs := parseUpload(raw, nil, "test", false)
	if len(errs) > 0 {
		t.Fatalf("upload errors %+v", errs)
	}
	if len(pu.newLocs) != 1 || pu.newLocs[0].State != "New Delhi" {
		t.Fatalf("uploaded location state %+v", pu.newLocs)
	}
}
