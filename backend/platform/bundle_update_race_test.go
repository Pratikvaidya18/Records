// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

import "testing"

// The job runner's update must not write through the Origin pointer shared
// with bundles already read from the store; GET /bundles/{id} encodes those
// while workers finish items (a data race under go test -race).
func TestJobRunnerUpdateDoesNotMutateSharedOrigin(t *testing.T) {
	e := newEnv(t)
	b := Bundle{ID: "bnd_race_0001", OrgID: "org_race_0001", Status: "running", Items: []BundleItem{{N: 1, Status: "queued"}},
		Origin: &BundleOrigin{Preset: "custom", Key: "k"}}
	if err := e.srv.repo.PutBundle(b); err != nil {
		t.Fatal(err)
	}
	before, err := e.srv.repo.Bundle(b.OrgID, b.ID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.srv.jobs.update(b.OrgID, b.ID, func(x *Bundle) {
		x.Origin.Reused++
		x.Items[0].Status = "done"
	}); err != nil {
		t.Fatal(err)
	}
	if before.Origin.Reused != 0 || before.Items[0].Status != "queued" {
		t.Fatalf("update wrote through a shared value: origin %+v item %+v", *before.Origin, before.Items[0])
	}
	after, _ := e.srv.repo.Bundle(b.OrgID, b.ID)
	if after.Origin.Reused != 1 {
		t.Fatalf("update lost: %+v", *after.Origin)
	}
}
