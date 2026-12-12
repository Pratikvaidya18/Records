// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

import (
	"testing"

	"interim-registers/workforce"
)

// O-1 (Marvel/DC run on d5b734e, 12 Dec 2026): a consultant preparer who is
// not named on a client sent POST /validations with that client's dataset id
// and got 200: the run silently used their own client and answered "no data
// loaded". A dataset that has records but none at the caller's locations is
// another client's, and is refused as not found. The caller's own dataset and
// an administrator's run on any client's dataset still work.
func TestValidationsRefuseForeignClientDataset(t *testing.T) {
	e, textiles, retail := consultantClients(t)
	adm := e.login(ConsultantDemoPersonas[0].Email, DemoPassword)
	prep := e.login(ConsultantDemoPersonas[1].Email, DemoPassword)
	dsOf := func(c *client, tab string) string {
		t.Helper()
		ds := c.doTab(tab, "GET", "/datasets", nil).json(t)["datasets"].([]any)
		if len(ds) == 0 {
			t.Fatalf("no dataset in %s", tab)
		}
		return ds[0].(map[string]any)["id"].(string)
	}
	own, foreign := dsOf(prep, textiles), dsOf(adm, retail)
	if own == foreign {
		t.Fatal("the two clients must have different datasets")
	}
	for _, path := range []string{"/validations", "/restructure"} {
		body := map[string]any{"dataset_id": foreign, "periods": []string{"2026-09"}, "tier": "free", "period": "2026-09"}
		r := prep.doTab(textiles, "POST", path, body)
		if r.Status != 404 && r.Status != 403 {
			t.Errorf("%s with another client's dataset: %d %s", path, r.Status, r.Body)
		}
		if r.Status == 200 {
			t.Errorf("%s ran on another client's dataset", path)
		}
	}
	r := prep.doTab(textiles, "POST", "/validations", map[string]any{"dataset_id": foreign, "periods": []string{"2026-09"}, "tier": "free"})
	if r.Status != 404 || r.json(t)["code"] != "not_found" {
		t.Errorf("foreign dataset: want 404 not_found, got %d %s", r.Status, r.Body)
	}
	if r := prep.doTab(textiles, "POST", "/validations", map[string]any{"dataset_id": own}); r.Status != 200 {
		t.Errorf("own dataset: %d %s", r.Status, r.Body)
	}
	if r := adm.doTab(retail, "POST", "/validations", map[string]any{"dataset_id": foreign}); r.Status != 200 {
		t.Errorf("administrator on a client's dataset: %d %s", r.Status, r.Body)
	}
	if r := adm.doTab(retail, "POST", "/validations", map[string]any{"dataset_id": own}); r.Status != 200 && r.Status != 404 {
		t.Errorf("administrator, other client's dataset in this client's tab: %d %s", r.Status, r.Body)
	}
}

func TestDatasetTouchesScope(t *testing.T) {
	ds := workforce.Dataset{Employees: []workforce.Employee{{LocationID: "loc_a"}}, Months: []workforce.MonthRecord{{LocationID: "loc_b"}}}
	cases := []struct {
		name string
		ds   workforce.Dataset
		locs []string
		want bool
	}{
		{"a record at an own location", ds, []string{"loc_b", "loc_z"}, true},
		{"records elsewhere only", ds, []string{"loc_z"}, false},
		{"empty dataset", workforce.Dataset{}, []string{"loc_z"}, true},
	}
	for _, c := range cases {
		if got := datasetTouchesScope(c.ds, c.locs); got != c.want {
			t.Errorf("%s: got %v want %v", c.name, got, c.want)
		}
	}
}
