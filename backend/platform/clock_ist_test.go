// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

import (
	"testing"
	"time"
)

// At 00:30 IST on 16 October (19:00 UTC on the 15th) the EPF return for
// September, due on 15 October, is overdue in India.
func TestReturnsOverdueByIndianDate(t *testing.T) {
	e := newGovEnv(t)
	tenant := e.client().mustRegister("ist-tenant@example.com")
	tenant.sample()
	e.clock.mu.Lock()
	e.clock.t = time.Date(2026, 10, 15, 19, 0, 0, 0, time.UTC)
	e.clock.mu.Unlock()
	var out struct {
		Items []struct {
			Obligation string `json:"obligation"`
			DueDate    string `json:"due_date"`
			Status     string `json:"computed_status"`
		} `json:"items"`
	}
	decodeInto(t, tenant.do("GET", "/returns?from=2026-09&to=2026-09", nil), &out)
	found := false
	for _, it := range out.Items {
		if it.DueDate == "2026-10-15" {
			found = true
			if it.Status != "overdue" {
				t.Errorf("%s due %s is %s at 00:30 IST on 16 Oct", it.Obligation, it.DueDate, it.Status)
			}
		}
	}
	if !found {
		t.Fatal("no item due on 2026-10-15")
	}
}
