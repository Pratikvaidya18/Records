// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

import (
	"encoding/json"
	"testing"
)

// The entity decomposition of the platform state rebuilds exactly the state
// it was taken from (no database needed).
func TestStateRowsRoundTrip(t *testing.T) {
	t.Setenv("RECORDS_STORE", "file")
	e := returnsEnv(t)
	admin := e.login(bulkCompanyAdmin, DemoPassword)
	admin.do("GET", "/locations", nil)
	fs := e.srv.repo.(*FileStore)
	fs.mu.RLock()
	want, err := json.Marshal(&fs.st)
	rows, rerr := stateRows(&fs.st)
	fs.mu.RUnlock()
	if err != nil || rerr != nil {
		t.Fatal(err, rerr)
	}
	list := make([]pgRow, 0, len(rows))
	sections := map[string]bool{}
	for _, r := range rows {
		list = append(list, r)
		sections[r.section] = true
	}
	var back fileState
	if err := stateFromRows(list, &back); err != nil {
		t.Fatal(err)
	}
	got, _ := json.Marshal(&back)
	if string(got) != string(want) {
		t.Fatalf("state differs after decomposition (%d rows, %d sections)", len(rows), len(sections))
	}
	for _, s := range []string{"users", "orgs", "locations", "datasets", "service.cases", "gov.layouts"} {
		if !sections[s] {
			t.Errorf("section %s missing from the decomposition", s)
		}
	}
	// every entity with an org carries it for row-level security
	for _, r := range rows {
		if r.section == "locations" && r.key != "" && r.org == "" {
			t.Fatalf("location %s has no org_id column value", r.key)
		}
	}
}
