package platform

import (
	"testing"

	"interim-registers/workforce"
)

// Team finding (a1470fc): LIN was blank on Forms I, XIII and XV because a
// reg_lin on the Locations sheet was ignored when the location already
// existed. The upload must now update its registrations and MW zone.
func TestUploadUpdatesExistingLocationRegistrations(t *testing.T) {
	e := newEnv(t)
	a := e.client().mustRegister("existing-lin@example.com")
	r := a.do("POST", "/locations", map[string]any{"name": "Synthetic Works", "state": "Maharashtra", "city": "Pune",
		"establishment_types": []string{"factory"}, "registrations": map[string]string{"pf_code": "MH/PUN/0000001"}})
	if r.Status != 201 {
		t.Fatalf("POST /locations: %d %s", r.Status, r.Body)
	}
	id := r.json(t)["id"].(string)
	orgID := r.json(t)["org_id"].(string)
	existing, err := e.srv.repo.ListLocations(orgID)
	if err != nil {
		t.Fatal(err)
	}
	raw := map[string]rawSheet{
		"Locations": rawOf("Locations", []string{"location_name", "state", "city", "establishment_types", "reg_lin", "reg_pf_code", "mw_zone"},
			[]string{"Synthetic Works", "Maharashtra", "Pune", "factory", "LIN-SYN-0042", "MH/PUN/0000001", "Zone I"}),
		"Employees": rawOf("Employees", []string{"employee_code", "name", "location_name"}, []string{"E1", "Synthetic One", "Synthetic Works"}),
		"Monthly": rawOf("Monthly", []string{"employee_code", "location_name", "period", "gross", "total_deductions", "net_paid"},
			[]string{"E1", "Synthetic Works", "2026-09", "1000.00", "0.00", "1000.00"}),
	}
	pu, errs := parseUpload(raw, existing, "test", false)
	if len(errs) > 0 {
		t.Fatalf("upload errors %+v", errs)
	}
	if len(pu.newLocs) != 0 {
		t.Fatalf("existing location re-created: %+v", pu.newLocs)
	}
	up, ok := pu.locUpdates[id]
	if !ok || up.Registrations["lin"] != "LIN-SYN-0042" || up.MWZone != "Zone I" {
		t.Fatalf("update not collected: %+v", pu.locUpdates)
	}
	if _, same := up.Registrations["pf_code"]; same {
		t.Fatalf("unchanged pf_code listed as an update: %+v", up)
	}
	ac := &authCtx{Org: workforce.Org{ID: orgID}}
	if e := e.srv.applyLocationUpdates(ac, pu); e != nil {
		t.Fatalf("apply: %+v", e)
	}
	l, err := e.srv.repo.Location(orgID, id)
	if err != nil {
		t.Fatal(err)
	}
	if l.Registrations["lin"] != "LIN-SYN-0042" || l.Registrations["pf_code"] != "MH/PUN/0000001" || l.MWZone != "Zone I" {
		t.Fatalf("location after upload: regs %v zone %q", l.Registrations, l.MWZone)
	}
	// a location-scoped user outside the location may not change it
	if e := e.srv.applyLocationUpdates(&authCtx{Org: workforce.Org{ID: orgID}, LocationIDs: []string{"loc_other"}}, pu); e == nil {
		t.Fatal("out-of-scope update accepted")
	}
}
