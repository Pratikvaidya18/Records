// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package compliance

import (
	"fmt"
	"testing"
	"time"

	"interim-registers/workforce"
)

// rulesBenchDataset builds a synthetic 1,000-employee, one-month dataset
// across four locations, the size the latency budget is set for.
func rulesBenchDataset() (workforce.Dataset, []workforce.Location) {
	f := rcRBase()
	base := f.emps[0]
	var locs []workforce.Location
	for i := 0; i < 4; i++ {
		l := f.locs[0]
		l.ID = fmt.Sprintf("L%d", i+1)
		l.Registrations = map[string]string{"se": "SYN", "pf_code": "SYN", "esi_code": "SYN", "pt": "SYN"}
		locs = append(locs, l)
	}
	var emps []workforce.Employee
	var months []workforce.MonthRecord
	for i := 0; i < 1000; i++ {
		e := base
		e.Code = fmt.Sprintf("B%04d", i)
		e.UAN, e.PAN, e.ESINo = fmt.Sprintf("2%011d", i), fmt.Sprintf("ABCDE%04dF", i), fmt.Sprintf("3%09d", i)
		e.BankAccountMasked, e.AadhaarMasked = fmt.Sprintf("XXXXXX%04d", i), fmt.Sprintf("XXXX XXXX %04d", i)
		e.LocationID = locs[i%4].ID
		if i%2 == 1 {
			e.Gender = "F"
		}
		emps = append(emps, e)
		m := rcRMonth(e.Code, "2026-08")
		m.LocationID = e.LocationID
		months = append(months, m)
	}
	return ds(emps, months...), locs
}

// BenchmarkValidate1000 measures full validation (all tiers) of 1,000
// employees for one month; the budget is ≤ 3 s p95.
func BenchmarkValidate1000(b *testing.B) {
	d, locs := rulesBenchDataset()
	e := MustNew()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = e.Validate(d, locs, nil, workforce.TierPlatinum)
	}
}

// TestValidateLatencyBudget fails when a full validation of 1,000
// employees takes more than the 3 s budget. The whole repository's packages
// run in parallel under `go test ./...`, so one wall-clock sample mostly
// measures CPU contention; the fastest of three sequential runs is the
// engine's own cost, and the benchmark above gives the distribution.
func TestValidateLatencyBudget(t *testing.T) {
	if testing.Short() {
		t.Skip("latency budget skipped in -short")
	}
	if raceEnabled {
		t.Skip("latency budget is not measured under the race detector")
	}
	d, locs := rulesBenchDataset()
	e := MustNew()
	best := time.Duration(0)
	var rep workforce.ValidationReport
	for i := 0; i < 3; i++ {
		start := time.Now()
		rep = e.Validate(d, locs, nil, workforce.TierPlatinum)
		if el := time.Since(start); i == 0 || el < best {
			best = el
		}
	}
	if best > 3*time.Second {
		t.Errorf("full validation of 1,000 employees took %v (budget 3 s)", best)
	}
	if rep.RuleTotals == nil || rep.RuleTotals.Run == 0 {
		t.Error("no rules ran")
	}
}
