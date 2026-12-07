// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.
package platform

import (
	"strings"
	"testing"

	"interim-registers/workforce"
)

func TestObservationCountAndFooterLine(t *testing.T) {
	findings := []workforce.Finding{
		{Check: "INTE-010", Severity: "error", LocationID: "L1", Period: "2026-09", Message: "PAN missing"},
		{Check: "ATTE-048", Severity: "critical", LocationID: "L1", Period: "2026-09"},
		{Check: "DATA-121", Severity: "warning", LocationID: "L1"},
		{Check: "INTE-011", Severity: "error", LocationID: "L2", Period: "2026-09"},
		{Check: "DATA-123", Severity: "error"},
	}
	if n := observationCount(findings, "L1", "2026-09"); n != 4 {
		t.Fatalf("L1 September = %d, want 4 (two dated, one undated at L1, one unscoped)", n)
	}
	if n := observationCount(findings, "L2", "2026-09"); n != 2 {
		t.Fatalf("L2 September = %d, want 2 (L2's dated finding and the unscoped finding)", n)
	}
	// DATA-121 has no period, so it counts for L1 in August as well. L2's September finding does not.
	if n := observationCount(findings, "L1", "2026-08"); n != 2 {
		t.Fatalf("L1 August = %d, want 2", n)
	}
	if n := observationCount(findings, "L9", "2026-09"); n != 1 {
		t.Fatalf("other establishment = %d, want the unscoped finding only", n)
	}
	if observationCount(nil, "L1", "2026-09") != 0 || advisoryFooterLine(0) != "" {
		t.Fatal("no open observations should produce no advisory line")
	}
	one := advisoryFooterLine(1)
	many := advisoryFooterLine(53)
	if one != "Prepared from data with 1 open validation observation. Refer to the Advisory Report." {
		t.Fatalf("singular %q", one)
	}
	if many != "Prepared from data with 53 open validation observations. Refer to the Advisory Report." {
		t.Fatalf("plural %q", many)
	}
	for _, line := range []string{one, many} {
		for _, code := range []string{"INTE-", "DATA-", "ATTE-", "PF-"} {
			if strings.Contains(line, code) {
				t.Fatalf("footer carries %s: %s", code, line)
			}
		}
	}
	// The same count is used for every template. The form title is not an input.
	warn := withAdvisoryFooter("Pay rows for employee code E1 are not in the employee list; printed without their employee details.", findings, "L1", "2026-09")
	if !strings.HasPrefix(warn, "Prepared from data with 4 open validation observations.") {
		t.Fatalf("prefix %q", warn)
	}
	if !strings.Contains(warn, "employee code E1") {
		t.Fatal("data warning was dropped")
	}
	if withAdvisoryFooter("", nil, "L1", "2026-09") != "" {
		t.Fatal("empty findings must not invent a line")
	}
}

func TestAdvisoryFixtureCountIsTheBundleTotalForThatLocation(t *testing.T) {
	env, err := parseBundleSummary(loadAdvisoryFixture(t))
	if err != nil {
		t.Fatal(err)
	}
	const loc = "loc_17099f9ed4d22938c92f5356"
	n := observationCount(env.Report.Findings, loc, "2026-09")
	if n != len(env.Report.Findings) || n != 53 {
		t.Fatalf("location count %d, findings %d", n, len(env.Report.Findings))
	}
	if advisoryFooterLine(n) != "Prepared from data with 53 open validation observations. Refer to the Advisory Report." {
		t.Fatal(advisoryFooterLine(n))
	}
	other := observationCount(env.Report.Findings, "loc_other", "2026-09")
	if other <= 0 || other >= n {
		t.Fatalf("another establishment should see only unscoped findings, got %d of %d", other, n)
	}
}
