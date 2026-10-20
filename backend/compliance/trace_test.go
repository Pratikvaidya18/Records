// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package compliance

import (
	"strings"
	"testing"

	"interim-registers/workforce"
)

func rcFindingOf(rep workforce.ValidationReport, check string) *workforce.Finding {
	for i := range rep.Findings {
		if rep.Findings[i].Check == check {
			return &rep.Findings[i]
		}
	}
	return nil
}

func rcRun(t *testing.T, mut func(*rfx)) workforce.ValidationReport {
	t.Helper()
	f := rcRBase()
	mut(f)
	return eng_(t).Validate(ds(f.emps, f.months...), f.locs, nil, workforce.TierPlatinum)
}

func TestParseValueState(t *testing.T) {
	for in, want := range map[string][2]string{
		"": {"", "blank"}, "  ": {"", "blank"}, "0": {"0", "zero"}, "0.00": {"0.00", "zero"}, "1200.50": {"1200.50", "supplied"},
		"NA": {"", "not_applicable"}, "n/a": {"", "not_applicable"}, "Withheld": {"", "withheld"}, "not available": {"", "unavailable"},
		"?1500": {"1500", "unverified"}, "1500 (unverified)": {"1500", "unverified"}, "10": {"10", "supplied"},
	} {
		v, st := workforce.ParseValueState(in)
		if v != want[0] || st != want[1] {
			t.Errorf("%q: (%q, %q), want %v", in, v, st, want)
		}
	}
}

// R07: each value state is treated as itself, never as a pass.
func TestValueStatesInRules(t *testing.T) {
	setGross := func(state string) func(*rfx) {
		return rcSetM(0, func(m *workforce.MonthRecord) {
			m.Gross = ""
			if state != "" {
				m.ValueStates = map[string]string{"gross": state}
			}
		})
	}
	missing := func(rep workforce.ValidationReport) bool {
		for _, f := range rep.Findings {
			if f.Check == "FREE_MISSING" && f.Field == "gross" {
				return true
			}
		}
		return false
	}
	if rep := rcRun(t, setGross("")); !missing(rep) {
		t.Error("blank gross is missing")
	}
	if rep := rcRun(t, setGross(workforce.ValueNotApplicable)); missing(rep) {
		t.Error("not applicable gross reported as missing")
	}
	rep := rcRun(t, setGross(workforce.ValueWithheld))
	if missing(rep) || !hasUnchecked(rep, "gross withheld by the source") {
		t.Errorf("withheld gross: missing=%v unchecked=%v", missing(rep), rep.Unchecked)
	}
	if o := rcRuleOutcome(rep, "PAYR-027"); o.Status != workforce.RuleNotChecked && o.Status != workforce.RulePartial {
		t.Errorf("net check with withheld gross: %s", o.Status)
	}
	// unverified: the value is used, but a pass is only partial
	rep = rcRun(t, rcSetM(0, func(m *workforce.MonthRecord) { m.ValueStates = map[string]string{"gross": workforce.ValueUnverified} }))
	o := rcRuleOutcome(rep, "PAYR-027")
	if o.Status != workforce.RulePartial || len(o.Unchecked) == 0 || !strings.Contains(o.Unchecked[0], "values not yet verified: gross (E1 2026-08)") {
		t.Errorf("unverified gross: %s %v", o.Status, o.Unchecked)
	}
	// an explicit zero is a value, not missing
	rep = rcRun(t, rcSetM(0, func(m *workforce.MonthRecord) {
		m.Deductions = map[string]string{}
		m.TotalDeduct = "0"
		m.NetPaid = m.Gross
	}))
	for _, f := range rep.Findings {
		if f.Check == "FREE_MISSING" && f.Field == "total_deductions" {
			t.Error("explicit zero total deductions reported as missing")
		}
	}
}

// R09.08: computed checks carry their calculation.
func TestCalculationTraces(t *testing.T) {
	rep := rcRun(t, rcSetM(0, func(m *workforce.MonthRecord) {
		m.Gross = "40100.00"
		m.Source = "upload:sha256=abc sheet Monthly row 2"
	}))
	f := rcFindingOf(rep, "FREE_GROSS_SUM")
	if f == nil || f.Trace == nil {
		t.Fatal("gross finding without trace")
	}
	tr := f.Trace
	if tr.Formula != "gross = Σ earnings" || tr.Result != "40000.00" || len(tr.Operands) != 4 || tr.Rounding == nil {
		t.Fatalf("gross trace %+v", tr)
	}
	if op := tr.Operands[1]; op.Field != "earn.basic" || op.Value != "30000.00" || op.State != "supplied" || !strings.Contains(op.Source, "sheet Monthly row 2 · earn.basic") {
		t.Errorf("operand %+v", op)
	}

	rep = rcRun(t, rcDed(0, "pf", "1700.00"))
	f = rcFindingOf(rep, "BASIC_PF_AMOUNT")
	if f == nil || f.Trace == nil || f.Trace.Result != "1800.00" || f.Trace.Rounding.Precision != 0 {
		t.Fatalf("PF trace %+v", f)
	}
	keys := map[string]workforce.TraceParam{}
	for _, p := range f.Trace.Params {
		keys[p.Key] = p
	}
	if keys["epf.employee_rate"].Value != "12" || keys["epf.wage_ceiling"].Value == "" || keys["epf.wage_ceiling"].RuleID != "PF-001" || keys["epf.employee_rate"].Status == "" {
		t.Errorf("PF params %+v", f.Trace.Params)
	}

	rep = rcRun(t, rcCentral("Construction", "", "26000.00", ""))
	f = nil
	for i := range rep.Findings {
		if rep.Findings[i].Check == "PREM_MIN_WAGE" && rep.Findings[i].Field == "rate_of_wages" {
			f = &rep.Findings[i]
		}
	}
	if f == nil || f.Trace == nil || f.Trace.Result != "26208.00" || f.Trace.Params[0].RuleID != "MINI-079" || !strings.Contains(f.Trace.Params[0].Source, "central sphere") {
		t.Fatalf("MW trace %+v", f)
	}

	rep = rcRun(t, rcSetM(0, func(m *workforce.MonthRecord) { m.OTHours = "4"; m.Earnings["ot_wages"] = "516.13"; rcRFix(m) }))
	f = rcFindingOf(rep, "PREM_OT")
	if f == nil || f.Trace == nil || f.Trace.Result != "1032.26" || len(f.Trace.Steps) != 3 || !strings.Contains(f.Trace.Rounding.Stage, "hourly rate is not rounded") {
		t.Fatalf("OT trace %+v", f)
	}
}
