// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

import (
	"strings"
	"testing"
)

// R03.06: an address change is kept as dated history; the old value is never
// lost, and registers for a period before the change carry the old address.
func TestLocationAddressHistoryIsDatedAndRegistersFollowIt(t *testing.T) {
	e := newEnv(t)
	a := e.client().mustRegister("loc-history@example.com")
	m := a.startImport(importWorkbook(t, nil, [][]string{locRowOf("HS01", "Synthetic history site", "", "641604", "", "contractor_site", "")},
		[][]string{{"HS01", "Synthetic Contractor Co", "", "SYN-CLRA-9", "", "Housekeeping", "10"}}, nil))
	orgMustStatus(t, a.do("POST", "/onboarding/imports/"+m["id"].(string)+"/commit", nil), 200, "commit")
	loc := a.do("GET", "/locations", nil).json(t)["locations"].([]any)[0].(map[string]any)
	id := loc["id"].(string)
	oldAddress := loc["address"].(string)

	prof := a.do("GET", "/locations/"+id+"/profile", nil).json(t)["location"].(map[string]any)
	body := map[string]any{"name": prof["name"], "address": "2 New Synthetic Road", "pin": prof["pin"], "state": prof["state"], "city": prof["city"],
		"establishment_types": prof["establishment_types"], "effective_from": "2026-08-01"}
	if r := a.do("PUT", "/locations/"+id+"/profile", map[string]any{"address": "x", "effective_from": "2026-02-30"}); r.Status != 422 {
		t.Fatalf("impossible effective date %d", r.Status)
	}
	orgMustStatus(t, a.do("PUT", "/locations/"+id+"/profile", body), 200, "move")

	h := orgMustStatus(t, a.do("GET", "/locations/"+id+"/history?as_of=2026-07-15", nil), 200, "history")
	items := h["items"].([]any)
	if len(items) != 2 {
		t.Fatalf("history entries %d: %v", len(items), items)
	}
	latest, first := items[0].(map[string]any), items[1].(map[string]any)
	if first["action"] != "created" || first["source"] != "import" || latest["action"] != "updated" || latest["effective_from"] != "2026-08-01" || latest["version"].(float64) != 2 {
		t.Fatalf("history order or fields %v / %v", latest, first)
	}
	var moved bool
	for _, c := range latest["changes"].([]any) {
		fc := c.(map[string]any)
		if fc["field"] == "address" && fc["from"] == oldAddress && fc["to"] == "2 New Synthetic Road" {
			moved = true
		}
	}
	if !moved || latest["actor_name"] == "" {
		t.Fatalf("address change not recorded %v", latest)
	}
	if h["as_of"].(map[string]any)["address"] != oldAddress {
		t.Fatalf("as of July %v", h["as_of"])
	}
	if cur := a.do("GET", "/locations/"+id, nil).json(t); cur["address"] != "2 New Synthetic Road" {
		t.Fatalf("current address %v", cur["address"])
	}

	// registers for July keep the old address, September the new one
	emps := [][]string{{"employee_code", "name", "location_name", "engaged_via", "nature"}, {"W1", "Synthetic worker", "HS01", "contractor", "contract"}}
	months := [][]string{{"employee_code", "location_name", "period", "days_worked", "gross", "total_deductions", "net_paid"},
		{"W1", "HS01", "2026-07", "26", "20000.00", "0.00", "20000.00"}, {"W1", "HS01", "2026-09", "26", "20000.00", "0.00", "20000.00"}}
	wb, err := writeXLSX([]xlsxSheet{{Name: "Employees", Rows: emps}, {Name: "Monthly", Rows: months}})
	if err != nil {
		t.Fatal(err)
	}
	ds := orgMustStatus(t, a.upload("payroll.xlsx", wb), 201, "payroll")["id"].(string)
	r := a.do("POST", "/bundles", map[string]any{"dataset_id": ds, "period_from": "2026-07", "period_to": "2026-09", "act_codes": []string{"clra"}})
	if r.Status != 202 {
		t.Fatalf("bundle %d %.300s", r.Status, r.Body)
	}
	a.waitBundle(r.json(t)["id"].(string))
	byPeriod := map[string]string{}
	for _, req := range e.rend.requests() {
		byPeriod[req.Period] = req.Location.Address
	}
	if byPeriod["2026-07"] != oldAddress || !strings.HasPrefix(byPeriod["2026-09"], "2 New Synthetic Road") {
		t.Fatalf("addresses per period %v", byPeriod)
	}
}
