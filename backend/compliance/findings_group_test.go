// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package compliance

import (
	"fmt"
	"strings"
	"testing"

	"interim-registers/workforce"
)

// rcSalaryOnly is a synthetic salary-only upload: n employees at one
// location with basic and gross (gross includes an allowance column that was
// not brought in), no joining date, attendance, payment date or skill.
func rcSalaryOnly(n int) (workforce.Dataset, []workforce.Location) {
	f := rcRBase()
	base := f.emps[0]
	var emps []workforce.Employee
	var months []workforce.MonthRecord
	for i := 0; i < n; i++ {
		e := base
		e.Code = fmt.Sprintf("S%03d", i+1)
		e.DOJ, e.SkillCategory = "", ""
		emps = append(emps, e)
		m := rcRMonth(e.Code, "2026-08")
		m.Earnings = map[string]string{"basic": "30000.00"}
		m.Gross = "40000.00"
		m.Attendance, m.InOut, m.PaymentDate = nil, nil, ""
		months = append(months, m)
	}
	return ds(emps, months...), f.locs
}

func rcGroupOf(rep workforce.ValidationReport, ruleID string) []workforce.Finding {
	var out []workforce.Finding
	for _, f := range rep.Findings {
		if f.RuleID == ruleID {
			out = append(out, f)
		}
	}
	return out
}

func TestGroupFindingsSalaryOnly(t *testing.T) {
	d, locs := rcSalaryOnly(30)
	raw := eng_(t).Validate(d, locs, nil, workforce.TierPlatinum)
	rep := GroupFindings(raw, d, FindingGroupMin)
	if rep.FindingsBeforeGrouping != len(raw.Findings) || len(rep.Findings) >= len(raw.Findings) {
		t.Fatalf("findings %d → %d", len(raw.Findings), len(rep.Findings))
	}
	for _, id := range []string{"INTE-005", "ATTE-048", "PAYM-043", "MINI-077", "ARITH-001"} {
		before, after := rcGroupOf(raw, id), rcGroupOf(rep, id)
		if len(before) != 30 || len(after) != 1 {
			t.Errorf("%s: %d findings → %d (want 30 → 1)", id, len(before), len(after))
			continue
		}
		g := after[0]
		if g.Count != 30 || len(g.Employees) != 30 || len(g.Members) != 30 || g.Employee != "" || g.Employees[0] != "S001" {
			t.Errorf("%s: count %d employees %d members %d", id, g.Count, len(g.Employees), len(g.Members))
		}
		if g.Severity != before[0].Severity || g.Tier != before[0].Tier || g.Blocking != before[0].Blocking || g.Check != before[0].Check {
			t.Errorf("%s: severity/tier/blocking/check changed: %+v vs %+v", id, g, before[0])
		}
		if g.Cause != CauseColumnEmpty || !strings.HasPrefix(g.Message, "Column not mapped or empty:") || !strings.Contains(g.Message, "S001, S002, S003, S004, S005 and 25 more (full list in the export)") {
			t.Errorf("%s: cause %q message %q", id, g.Cause, g.Message)
		}
	}
	if g := rcGroupOf(rep, "ARITH-001"); len(g) == 1 && !strings.Contains(g[0].Message, "the earning components") {
		t.Errorf("gross group message %q", g[0].Message)
	}
	// rule outcomes still count the individual evaluations
	if a, b := rcRuleOutcome(raw, "INTE-005"), rcRuleOutcome(rep, "INTE-005"); a.Findings != b.Findings || a.Findings != 30 {
		t.Errorf("INTE-005 outcome findings %d vs %d", a.Findings, b.Findings)
	}
}

func TestGroupFindingsCauses(t *testing.T) {
	d, locs := rcSalaryOnly(12)
	raw := eng_(t).Validate(d, locs, nil, workforce.TierPlatinum)

	// the upload says the joining-date column was not mapped
	mapped := d
	mapped.MappedFields = []string{"emp.code", "emp.name", "earn.basic", "month.gross"}
	if g := rcGroupOf(GroupFindings(raw, mapped, FindingGroupMin), "INTE-005"); len(g) != 1 || g[0].Cause != CauseColumnNotMapped || !strings.HasPrefix(g[0].Message, "Column not mapped: doj is not mapped") {
		t.Errorf("not mapped: %+v", g)
	}

	// the column is there but blank for most employees: the data, not the mapping
	withDOJ := d
	withDOJ.Employees = append([]workforce.Employee(nil), d.Employees...)
	withDOJ.Employees[0].DOJ = "2020-01-01"
	raw2 := eng_(t).Validate(withDOJ, locs, nil, workforce.TierPlatinum)
	if g := rcGroupOf(GroupFindings(raw2, withDOJ, FindingGroupMin), "INTE-005"); len(g) != 1 || g[0].Cause != CauseData || g[0].Count != 11 || strings.Contains(g[0].Message, "Column not mapped") {
		t.Errorf("data cause: %+v", g)
	}

	// below the threshold nothing is grouped
	small, slocs := rcSalaryOnly(FindingGroupMin - 1)
	sraw := eng_(t).Validate(small, slocs, nil, workforce.TierPlatinum)
	if g := GroupFindings(sraw, small, FindingGroupMin); len(g.Findings) != len(sraw.Findings) || len(rcGroupOf(g, "INTE-005")) != FindingGroupMin-1 {
		t.Errorf("below threshold: %d → %d", len(sraw.Findings), len(g.Findings))
	}
}
