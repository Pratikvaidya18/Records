// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package compliance

import (
	"testing"

	"interim-registers/workforce"
)

// Period-valid rate lookups (H7, hard-coding audit 2026-12-10).
//
// Statutory rates, ceilings, divisors and thresholds are read as in force on
// the LAST DAY of the wage period (rateDate; owner decision on PR #26,
// 2026-12-11). A version that takes effect mid-month (the EPF wage ceiling
// 15000 -> 25000 on 2026-09-17 in params.v1.json) therefore applies to that
// whole wage month: Aug 2026 = 15000, Sep 2026 = 25000, Oct 2026 = 25000.
// BASIC_PF_* (TestPFCeilingByDate), the rule pack (RECON-005 below) and the
// restructure report all read the ceiling on the last day.
//
// The tests layer a LATER version of each key on the embedded registry,
// effective 2026-09-17 like the real EPF ceiling change. Those values are
// SYNTHETIC TEST FIXTURES, not statutory rates; they only make the "latest
// version" observably different from the version in force for August 2026.
// Before the fix every check below read the latest version and these tests
// fail.

const periodFixFrom = "2026-09-17"

func periodFixEngine(t *testing.T, kv ...string) *Engine {
	t.Helper()
	src := workforce.Provenance{Source: "SYNTHETIC TEST FIXTURE (period-lookup test), not a statutory value", Status: "corroborated_secondary"}
	base := eng_(t)
	var ov []Param
	for i := 0; i+1 < len(kv); i += 2 {
		cur, ok := base.Registry().Lookup(kv[i], "Central", "", "2026-08-01")
		if !ok {
			t.Fatalf("%s not in registry", kv[i])
		}
		ov = append(ov, Param{Key: kv[i], Jurisdiction: "Central", Value: kv[i+1], Unit: cur.Unit, Rounding: cur.Rounding, EffectiveFrom: periodFixFrom, Provenance: src})
	}
	e, err := base.WithOverlay(ov)
	if err != nil {
		t.Fatal(err)
	}
	return e
}

// runOn is rfx.run on a caller-supplied engine.
func (f *rfx) runOn(e *Engine) workforce.ValidationReport {
	var c workforce.Compliance = e
	if f.masters != nil {
		c = e.WithMasters(*f.masters)
	}
	d := ds(f.emps, f.months...)
	d.Origin = "upload"
	d.Periods = f.periods
	return c.Validate(d, f.locs, f.scope, workforce.TierPlatinum)
}

func rcSetPeriod(period string) func(*rfx) {
	return func(f *rfx) {
		for i := range f.months {
			m := rcRMonth(f.months[i].EmployeeCode, period)
			f.months[i] = m
		}
	}
}

func wantRule(t *testing.T, rep workforce.ValidationReport, id, want, label string) {
	t.Helper()
	o := rcRuleOutcome(rep, id)
	ok := false
	switch want {
	case "pass":
		ok = o.Status == workforce.RulePassed || o.Status == workforce.RulePartial
	case "fail":
		ok = o.Status == workforce.RuleFailed
	case "na":
		ok = o.Status == workforce.RuleNotApplicable
	}
	if !ok {
		t.Errorf("%s %s: want %s, got %s (reason %q) findings %v", id, label, want, o.Status, o.Reason, rcFindings(rep, id))
	}
}

// EPF wage ceiling from the real data: 15000 before 2026-09-17, 25000 after.
// RECON-005 (Σ PF = Σ 12% × capped base) reads it at the period's last day,
// so the month containing the change, 2026-09, uses 25000.
func TestPeriodEPFCeilingRecon(t *testing.T) {
	e := eng_(t)
	if p, _ := e.Registry().Lookup("epf.wage_ceiling", "Central", "", "2026-09-16"); p.Value != "15000.00" {
		t.Fatalf("data: ceiling before change %q", p.Value)
	}
	if p, _ := e.Registry().Lookup("epf.wage_ceiling", "Central", "", periodFixFrom); p.Value != "25000.00" {
		t.Fatalf("data: ceiling from change %q", p.Value)
	}
	for _, c := range []struct {
		period, pf, want string
	}{
		{"2026-08", "1800.00", "pass"}, // 12% × min(32000, 15000)
		{"2026-08", "3000.00", "fail"},
		{"2026-10", "3000.00", "pass"}, // 12% × min(32000, 25000)
		{"2026-10", "1800.00", "fail"},
		{"2026-09", "3000.00", "pass"}, // straddle: last day of period → 25000
		{"2026-09", "1800.00", "fail"},
	} {
		f := rcRBase()
		rcSetPeriod(c.period)(f)
		for i := range f.months {
			rcDed(i, "pf", c.pf)(f)
		}
		wantRule(t, f.runOn(e), "RECON-005", c.want, c.period+" pf "+c.pf)
	}
}

// PF family: employee rate (BASIC_PF_AMOUNT, RECON-005) and employer rate
// (PF-058) must come from the wage period, not the latest version.
func TestPeriodEPFRates(t *testing.T) {
	e := periodFixEngine(t, "epf.employee_rate", "10", "epf.employer_rate", "10")
	// August 2026: 12% × 15000 = 1800 is correct; the synthetic later 10%
	// (1500) must not be applied.
	f := rcRBase()
	rep := f.runOn(e)
	if fs := findings(rep, "BASIC_PF_AMOUNT"); len(fs) != 0 {
		t.Errorf("Aug 2026 BASIC_PF_AMOUNT used a later employee rate: %+v", fs)
	}
	wantRule(t, rep, "RECON-005", "pass", "Aug 2026 employee rate")
	// October 2026: the later version is in force: 10% × min(32000, 25000) = 2500.
	f = rcRBase()
	rcSetPeriod("2026-10")(f)
	for i := range f.months {
		rcDed(i, "pf", "2500.00")(f)
	}
	rep = f.runOn(e)
	wantRule(t, rep, "RECON-005", "pass", "Oct 2026 at later rate")
	for _, fd := range findings(rep, "BASIC_PF_AMOUNT") {
		if fd.Severity == "error" {
			t.Errorf("Oct 2026 BASIC_PF_AMOUNT at later rate: %+v", fd)
		}
	}

	// Month containing the change, 2026-09 (the later rate starts 17 Sep):
	// rates are read on the last day of the wage period, so the whole month
	// uses the later 10% and the 25000 ceiling: 10% × 25000 = 2500. The old
	// 12% (3000) is a mismatch.
	f = rcRBase()
	rcSetPeriod("2026-09")(f)
	for i := range f.months {
		rcDed(i, "pf", "2500.00")(f)
	}
	wantRule(t, f.runOn(e), "RECON-005", "pass", "Sep 2026 uses the rate in force on 30 Sep")
	f = rcRBase()
	rcSetPeriod("2026-09")(f)
	for i := range f.months {
		rcDed(i, "pf", "3000.00")(f)
	}
	wantRule(t, f.runOn(e), "RECON-005", "fail", "Sep 2026 at the earlier rate")

	// PF-058: employer 1800 (12% × 15000) for August.
	f = rcRBase()
	rcSetM(0, func(m *workforce.MonthRecord) { m.Employer = map[string]string{"pf": "1800.00"} })(f)
	rep = f.runOn(e)
	for _, fd := range rcFindings(rep, "PF-058") {
		if fd.Employee == "E1" {
			t.Errorf("Aug 2026 PF-058 used a later employer rate: %+v", fd)
		}
	}
}

// ESI family: INTE-012 decides ESI coverage with the ESI wage ceiling in
// force for the period. Gross 40000 is above the real 21000 ceiling, so with
// no ESI deducted the rule is not applicable in August 2026, even though a
// synthetic later ceiling of 50000 would make it applicable.
func TestPeriodESICeiling(t *testing.T) {
	e := periodFixEngine(t, "esi.wage_ceiling", "50000.00")
	f := rcRBase()
	rcSetE(0, func(x *workforce.Employee) { x.ESINo = "" })(f)
	rcSetE(1, func(x *workforce.Employee) { x.ESINo = "" })(f)
	wantRule(t, f.runOn(e), "INTE-012", "na", "Aug 2026, gross above period ceiling")
	f = rcRBase()
	rcSetPeriod("2026-10")(f)
	rcSetE(0, func(x *workforce.Employee) { x.ESINo = "" })(f)
	wantRule(t, f.runOn(e), "INTE-012", "fail", "Oct 2026, later ceiling in force")
}

// Overtime family: PREM_OT uses ot.multiplier and ot.hours_per_day in force
// for the period.
func TestPeriodOTMultiplier(t *testing.T) {
	e := periodFixEngine(t, "ot.multiplier", "3")
	E := []workforce.Employee{emp("E1")}
	run := func(period, ot string) []workforce.Finding {
		m := month("E1", "L-MH", period, map[string]string{"basic": "26000", "ot_wages": ot}, nil)
		m.DaysPayable, m.OTHours = "26", "4"
		return findings(e.Validate(ds(E, m), []workforce.Location{locMH}, nil, workforce.TierPremium), "PREM_OT")
	}
	// Aug 2026: 4 h × 26000/26/8 × 2 = 1000.00 is the period minimum.
	for _, fd := range run("2026-08", "1000.00") {
		if fd.Severity == "error" {
			t.Errorf("Aug 2026 PREM_OT used a later multiplier: %+v", fd)
		}
	}
	// Oct 2026: the later multiplier (3) is in force, so 1000 is short.
	bad := false
	for _, fd := range run("2026-10", "1000.00") {
		if fd.Severity == "error" {
			bad = true
		}
	}
	if !bad {
		t.Error("Oct 2026 PREM_OT should apply the later multiplier")
	}
}

// Minimum-wage family: MW-002 (piece-rated daily floor) divides the monthly
// floor by min_wage.daily_divisor in force for the period.
func TestPeriodMWDivisor(t *testing.T) {
	e := periodFixEngine(t, "min_wage.daily_divisor", "1")
	mk := func(period string) *rfx {
		f := rcRBase()
		rcSetPeriod(period)(f)
		for i := range f.months {
			f.months[i].RateBasis = "piece"
		}
		return f
	}
	wantRule(t, mk("2026-08").runOn(e), "MW-002", "pass", "Aug 2026 with period divisor")
	wantRule(t, mk("2026-10").runOn(e), "MW-002", "fail", "Oct 2026 with later divisor")
}

// Equal-pay family: PREM_EQUAL_PAY and EQ-002 use equal_pay.gap_threshold in
// force for the period. A 12.5% gap is above the real 10% threshold.
func TestPeriodEqualPayThreshold(t *testing.T) {
	e := periodFixEngine(t, "equal_pay.gap_threshold", "20")
	mk := func(period string) *rfx {
		f := rcRBase()
		rcSetPeriod(period)(f)
		f.months[1].RateOfWages = "28000.00"
		return f
	}
	rep := mk("2026-08").runOn(e)
	wantRule(t, rep, "EQ-002", "fail", "Aug 2026 12.5% gap at period threshold")
	if len(findings(rep, "PREM_EQUAL_PAY")) == 0 {
		t.Error("Aug 2026 PREM_EQUAL_PAY: 12.5% gap should be flagged at the period threshold")
	}
	rep = mk("2026-10").runOn(e)
	wantRule(t, rep, "EQ-002", "pass", "Oct 2026 at later threshold")
	if fs := findings(rep, "PREM_EQUAL_PAY"); len(fs) != 0 {
		t.Errorf("Oct 2026 PREM_EQUAL_PAY at later threshold: %+v", fs)
	}
}

// PF family, EPS share (PF-009): epf.eps_rate in force for the period.
// August 2026: 8.33% × 15000 = 1249.50, rounded to 1250.
func TestPeriodEPSRate(t *testing.T) {
	e := periodFixEngine(t, "epf.eps_rate", "5")
	f := rcRBase()
	rcSetM(0, func(m *workforce.MonthRecord) { m.Employer = map[string]string{"pf_epf": "550.00", "eps": "1250.00"} })(f)
	rep := f.runOn(e)
	for _, fd := range rcFindings(rep, "PF-009") {
		if fd.Employee == "E1" {
			t.Errorf("Aug 2026 PF-009 used a later EPS rate: %+v", fd)
		}
	}
}

// Owner decision (PR #26): statutory limits and internal thresholds keep the
// latest value, but they are configuration, not code. Their defaults live in
// rules/params.rules.v1.json; a published Governance version (layered on the
// engine registry) is what the check reads. The values below are SYNTHETIC
// TEST FIXTURES, not statutory values.
func TestRuleLimitsReadFromConfig(t *testing.T) {
	// Defaults come from the rule parameter file, unchanged.
	for k, want := range map[string]string{"hours.weekly_max": "48", "dob.max_plausible_age": "80"} {
		if p, ok := RuleParams().Lookup(k, "Central", "", latestParam); !ok || p.Value != want {
			t.Fatalf("default %s = %q, want %s", k, p.Value, want)
		}
	}
	src := workforce.Provenance{Source: "SYNTHETIC TEST FIXTURE (config test), not a statutory value", Status: "corroborated_secondary"}
	layer := func(key, val string) *Engine {
		e, err := eng_(t).WithOverlay([]Param{{Key: key, Jurisdiction: "Central", Value: val, EffectiveFrom: "2026-01-01", Provenance: src}})
		if err != nil {
			t.Fatal(err)
		}
		return e
	}
	// Statutory limit: ATT-011 weekly hours. 8 h × 6 days = 48 passes at the
	// default 48 and fails when the configured limit is 40.
	factory := func() *rfx {
		f := rcRBase()
		rcBoth(rcToFactory, rcSetM(0, func(m *workforce.MonthRecord) { m.NormalHours = "8" }))(f)
		return f
	}
	wantRule(t, factory().runOn(eng_(t)), "ATT-011", "pass", "default weekly max")
	wantRule(t, factory().runOn(layer("hours.weekly_max", "40")), "ATT-011", "fail", "configured weekly max 40")
	// Internal threshold: DATE-007 plausible age. DOB 1990 (age 36) passes at
	// the default 80 and fails when the configured maximum is 30.
	wantRule(t, rcRBase().runOn(eng_(t)), "DATE-007", "pass", "default plausible age")
	wantRule(t, rcRBase().runOn(layer("dob.max_plausible_age", "30")), "DATE-007", "fail", "configured plausible age 30")
}
