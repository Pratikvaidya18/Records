package compliance

import (
	"strings"
	"testing"

	"interim-registers/workforce"
)

// All data in these tests is synthetic. Expected values are worked by hand in
// the comments, independently of the implementation.

func eng_(t *testing.T) *Engine {
	t.Helper()
	e, err := New()
	if err != nil {
		t.Fatal(err)
	}
	return e
}

var (
	locKA = workforce.Location{ID: "L-KA", Name: "Bengaluru HQ (synthetic)", State: "Karnataka", Zone: "South", EstablishmentTypes: []string{"shop", "commercial"}, Registrations: map[string]string{"esi_code": "SYN-ESI"}}
	locMH = workforce.Location{ID: "L-MH", Name: "Pune plant (synthetic)", State: "Maharashtra", Zone: "West", EstablishmentTypes: []string{"factory"}}
	locTN = workforce.Location{ID: "L-TN", Name: "Chennai site (synthetic)", State: "Tamil Nadu", Zone: "South", EstablishmentTypes: []string{"contractor_site"}}
)

func emp(code string) workforce.Employee {
	return workforce.Employee{Code: code, Name: "Synthetic " + code, FatherOrSpouse: "Synthetic Parent", Gender: "M",
		DOJ: "2020-01-01", Designation: "Operator", SkillCategory: "skilled", UAN: "100000000001", ESINo: "1000000001", LocationID: "L-KA"}
}

// month builds a self-consistent record: gross = Σ earnings, total = Σ deductions, net = gross − total.
func month(code, loc, period string, earn, ded map[string]string) workforce.MonthRecord {
	g, d := zero(), zero()
	for _, v := range earn {
		g = add(g, mustDec(v))
	}
	for _, v := range ded {
		d = add(d, mustDec(v))
	}
	if ded == nil {
		ded = map[string]string{}
	}
	return workforce.MonthRecord{EmployeeCode: code, LocationID: loc, Period: period, Earnings: earn, Deductions: ded,
		Gross: money(g), TotalDeduct: money(d), NetPaid: money(sub(g, d)), Source: "synthetic.xlsx/Monthly/row"}
}

func ds(emps []workforce.Employee, months ...workforce.MonthRecord) workforce.Dataset {
	return workforce.Dataset{ID: "ds-syn", Name: "synthetic", Origin: "sample", Employees: emps, Months: months}
}

func findings(rep workforce.ValidationReport, check string) []workforce.Finding {
	var out []workforce.Finding
	for _, f := range rep.Findings {
		if f.Check == check {
			out = append(out, f)
		}
	}
	return out
}

func fieldFindings(rep workforce.ValidationReport, check, field string) []workforce.Finding {
	var out []workforce.Finding
	for _, f := range findings(rep, check) {
		if f.Field == field {
			out = append(out, f)
		}
	}
	return out
}

func hasUnchecked(rep workforce.ValidationReport, sub string) bool {
	for _, u := range rep.Unchecked {
		if strings.Contains(u, sub) {
			return true
		}
	}
	return false
}

func TestDecimalRounding(t *testing.T) {
	cases := []struct{ in, policy, want string }{
		{"1.005", "paise_half_up", "1.01"},
		{"1799.50", "nearest_rupee_half_up", "1800.00"},
		{"1799.49", "nearest_rupee_half_up", "1799.00"},
		{"-0.5", "nearest_rupee_half_up", "-1.00"},
		{"157.50", "ceil_rupee", "158.00"},
		{"157.01", "ceil_rupee", "158.00"},
		{"157", "ceil_rupee", "157.00"},
	}
	for _, c := range cases {
		if got := money(applyRounding(mustDec(c.in), c.policy)); got != c.want {
			t.Errorf("%s %s: got %s want %s", c.in, c.policy, got, c.want)
		}
	}
	if _, ok, err := parseDec("  "); ok || err != nil {
		t.Error("blank must be not-supplied, not zero and not an error")
	}
	for _, bad := range []string{"1,000", "1e3", "₹10", "1.", ".5", "NaN"} {
		if _, _, err := parseDec(bad); err == nil {
			t.Errorf("accepted %q", bad)
		}
	}
}

func TestRegistry(t *testing.T) {
	e := eng_(t)
	// Ceiling by date: 15000 through 16 Sep 2026, 25000 from 17 Sep 2026.
	for date, want := range map[string]string{"2026-08-31": "15000.00", "2026-09-16": "15000.00", "2026-09-17": "25000.00", "2026-10-01": "25000.00"} {
		p, ok := e.reg.Lookup("epf.wage_ceiling", "Central", "", date)
		if !ok || p.Value != want {
			t.Errorf("ceiling on %s = %v %q, want %s", date, ok, p.Value, want)
		}
	}
	for _, p := range e.reg.Params {
		// official_verified is only for a value read in the official Gazette
		// text, with the notification, a checksum of the copy read and the
		// status document that records it.
		if p.Provenance.Status == "official_verified" {
			if !strings.Contains(p.Provenance.Source, "Gazette") || !strings.Contains(p.Provenance.Source, "sha256") ||
				!strings.Contains(p.Provenance.Note, "STATE_RULES_STATUS.md") {
				t.Errorf("%s %s claims official_verified without a Gazette citation and checksum", p.Key, p.Jurisdiction)
			}
		}
		// Unsourced minimum-wage rows must say SAMPLE; sourced rows must cite.
		if p.Key == "min_wage.monthly" {
			switch p.Provenance.Status {
			case "engineering_default":
				if !strings.Contains(p.Provenance.Note, "SAMPLE") {
					t.Errorf("min wage %s/%s not labelled SAMPLE", p.Jurisdiction, p.Category)
				}
			case "corroborated_secondary":
				if !strings.Contains(p.Provenance.Source, "docs/research/parameters.json") {
					t.Errorf("min wage %s/%s lacks its research source", p.Jurisdiction, p.Category)
				}
			default:
				t.Errorf("min wage %s/%s has unexpected status %s", p.Jurisdiction, p.Category, p.Provenance.Status)
			}
		}
	}
	bad := `{"version":"x","note":"","parameters":[
	 {"key":"k","value":"1","effective_from":"2020-01-01","jurisdiction":"Central","provenance":{"source":"s","status":"engineering_default"}},
	 {"key":"k","value":"2","effective_from":"2020-06-01","jurisdiction":"Central","provenance":{"source":"s","status":"engineering_default"}}]}`
	if _, err := LoadRegistry([]byte(bad)); err == nil {
		t.Error("overlapping effective periods accepted")
	}
	bad2 := `{"version":"x","note":"","parameters":[{"key":"k","value":"1","effective_from":"","jurisdiction":"Central","provenance":{"source":"s","status":"verified"}}]}`
	if _, err := LoadRegistry([]byte(bad2)); err == nil {
		t.Error("invalid provenance status accepted")
	}
}

func TestRegime(t *testing.T) {
	e := eng_(t)
	for p, want := range map[string]string{"2025-10": RegimePreCode, "2025-11": RegimeTransition, "2025-12": RegimeLabourCode, "2026-09": RegimeLabourCode, "2025-13": RegimeUnknown, "25-01": RegimeUnknown} {
		if got := e.Regime(p); got != want {
			t.Errorf("Regime(%s)=%s want %s", p, got, want)
		}
	}
	// Transition month emits a free warning asking to split.
	rep := e.Validate(ds([]workforce.Employee{emp("E1")}, month("E1", "L-KA", "2025-11", map[string]string{"basic": "10000"}, nil)), []workforce.Location{locKA}, []string{"2025-11"}, workforce.TierFree)
	fs := findings(rep, "FREE_PERIOD_REGIME")
	if len(fs) != 1 || fs[0].Severity != "warning" || !strings.Contains(fs[0].Message, "Split") {
		t.Fatalf("transition finding: %+v", fs)
	}
	if rep.Regime != RegimeTransition {
		t.Errorf("report regime %s", rep.Regime)
	}
}

func TestPFCeilingByDate(t *testing.T) {
	e := eng_(t)
	E := []workforce.Employee{emp("E1")}
	run := func(period, pf string) workforce.ValidationReport {
		m := month("E1", "L-KA", period, map[string]string{"basic": "20000.00"}, map[string]string{"pf": pf})
		return e.Validate(ds(E, m), []workforce.Location{locKA}, []string{period}, workforce.TierBasic)
	}
	// 2026-08: base = min(20000, 15000) = 15000; 12% = 1800.
	if fs := findings(run("2026-08", "1800"), "BASIC_PF_AMOUNT"); len(fs) != 0 {
		t.Errorf("2026-08 1800 should pass: %+v", fs)
	}
	// 2026-08: 2400 = 12% of uncapped 20000 → info only.
	if fs := findings(run("2026-08", "2400"), "BASIC_PF_AMOUNT"); len(fs) != 1 || fs[0].Severity != "info" {
		t.Errorf("2026-08 uncapped should be info: %+v", fs)
	}
	// 2026-10: base = min(20000, 25000) = 20000; 12% = 2400.
	if fs := findings(run("2026-10", "2400"), "BASIC_PF_AMOUNT"); len(fs) != 0 {
		t.Errorf("2026-10 2400 should pass: %+v", fs)
	}
	// 2026-10 at the old cap 1800 < 2400 → error.
	if fs := findings(run("2026-10", "1800"), "BASIC_PF_AMOUNT"); len(fs) != 1 || fs[0].Severity != "error" || fs[0].Expected != "2400.00" {
		t.Errorf("2026-10 1800 should be error expecting 2400.00: %+v", fs)
	}
	// 2026-09 contains the 17 Sep change. Owner decision (PR #26): the
	// ceiling in force on the period's last day applies, so September 2026
	// uses 25000: base = min(20000, 25000) = 20000; 12% = 2400. No straddle
	// warning; 1800 (the old cap) is an error.
	r := run("2026-09", "1800")
	if fs := findings(r, "BASIC_PF_BASE"); len(fs) != 0 {
		t.Errorf("2026-09 no straddle warning expected: %+v", fs)
	}
	if fs := findings(r, "BASIC_PF_AMOUNT"); len(fs) != 1 || fs[0].Severity != "error" || fs[0].Expected != "2400.00" {
		t.Errorf("2026-09 1800 should be error expecting 2400.00: %+v", fs)
	}
	if fs := findings(run("2026-09", "2400"), "BASIC_PF_AMOUNT"); len(fs) != 0 {
		t.Errorf("2026-09 2400 should pass: %+v", fs)
	}
	// Rounding: basic 12345.67 → 12% = 1481.4804 → nearest rupee 1481.
	m := month("E1", "L-KA", "2026-08", map[string]string{"basic": "12345.67"}, map[string]string{"pf": "1481"})
	if fs := findings(e.Validate(ds(E, m), []workforce.Location{locKA}, nil, workforce.TierBasic), "BASIC_PF_AMOUNT"); len(fs) != 0 {
		t.Errorf("rounded PF 1481 should pass: %+v", fs)
	}
	// Wages below the ceiling in a straddle month: no ambiguity, no warning.
	m = month("E1", "L-KA", "2026-09", map[string]string{"basic": "14000"}, map[string]string{"pf": "1680"})
	if fs := findings(e.Validate(ds(E, m), []workforce.Location{locKA}, nil, workforce.TierBasic), "BASIC_PF_BASE"); len(fs) != 0 {
		t.Errorf("no straddle warning expected below old ceiling: %+v", fs)
	}
}

func TestESIBoundary(t *testing.T) {
	e := eng_(t)
	E := []workforce.Employee{emp("E1")}
	run := func(gross, esi string) workforce.ValidationReport {
		ded := map[string]string{}
		if esi != "" {
			ded["esi"] = esi
		}
		m := month("E1", "L-KA", "2025-12", map[string]string{"basic": gross}, ded)
		m.DaysPayable = "31"
		return e.Validate(ds(E, m), []workforce.Location{locKA}, nil, workforce.TierBasic)
	}
	// 21000.00 × 0.75% = 157.50 → next higher rupee 158.
	r := run("21000.00", "158")
	if n := len(findings(r, "BASIC_ESI_ELIGIBILITY")) + len(findings(r, "BASIC_ESI_AMOUNT")); n != 0 {
		t.Errorf("21000 with 158 should pass: %+v", r.Findings)
	}
	if fs := findings(run("21000.00", "157"), "BASIC_ESI_AMOUNT"); len(fs) != 1 || fs[0].Severity != "warning" || fs[0].Expected != "158.00" {
		t.Errorf("157 is a rounding warning: %+v", fs)
	}
	if fs := findings(run("21000.00", "150"), "BASIC_ESI_AMOUNT"); len(fs) != 1 || fs[0].Severity != "error" {
		t.Errorf("150 is an error: %+v", fs)
	}
	// Eligible but 0 deducted: avg daily 21000/31 = 677.42 > 176 → error (location has ESI code).
	if fs := findings(run("21000.00", "0"), "BASIC_ESI_ELIGIBILITY"); len(fs) != 1 || fs[0].Severity != "error" {
		t.Errorf("eligible with 0 ESI: %+v", fs)
	}
	// 21000.01 > ceiling → not eligible; no deduction is fine.
	r = run("21000.01", "")
	if n := len(findings(r, "BASIC_ESI_ELIGIBILITY")) + len(findings(r, "BASIC_ESI_AMOUNT")); n != 0 {
		t.Errorf("21000.01 without ESI should pass: %+v", r.Findings)
	}
	// 21000.01 with ESI → info (contribution-period continuation).
	if fs := findings(run("21000.01", "158"), "BASIC_ESI_ELIGIBILITY"); len(fs) != 1 || fs[0].Severity != "info" {
		t.Errorf("21000.01 with ESI is info: %+v", fs)
	}
	// Eligibility excludes OT: basic 20000 + OT 2000 = gross 22000; ESI wages 20000 ≤ 21000.
	// Contribution on gross 22000 × 0.75% = 165.00.
	m := month("E1", "L-KA", "2025-12", map[string]string{"basic": "20000", "ot_wages": "2000"}, map[string]string{"esi": "165"})
	r = e.Validate(ds(E, m), []workforce.Location{locKA}, nil, workforce.TierBasic)
	if n := len(findings(r, "BASIC_ESI_ELIGIBILITY")) + len(findings(r, "BASIC_ESI_AMOUNT")); n != 0 {
		t.Errorf("OT excluded from eligibility: %+v", r.Findings)
	}
}

func TestLeapYearDays(t *testing.T) {
	e := eng_(t)
	E := []workforce.Employee{emp("E1")}
	run := func(period, days string, att []string) []workforce.Finding {
		m := month("E1", "L-KA", period, map[string]string{"basic": "10000"}, nil)
		m.DaysPayable = days
		m.Attendance = att
		return findings(e.Validate(ds(E, m), []workforce.Location{locKA}, nil, workforce.TierFree), "FREE_DAYS_RANGE")
	}
	if fs := run("2028-02", "29", nil); len(fs) != 0 {
		t.Errorf("Feb 2028 has 29 days: %+v", fs)
	}
	if fs := run("2028-02", "30", nil); len(fs) != 1 {
		t.Errorf("30 days in Feb 2028: %+v", fs)
	}
	if fs := run("2027-02", "29", nil); len(fs) != 1 {
		t.Errorf("Feb 2027 has 28 days: %+v", fs)
	}
	att := make([]string, 31)
	att[29] = "P" // day 30
	if fs := run("2028-02", "", att); len(fs) != 1 || fs[0].Field != "att.day:30" {
		t.Errorf("attendance on 30 Feb: %+v", fs)
	}
}

func TestBlankVersusZero(t *testing.T) {
	e := eng_(t)
	E := []workforce.Employee{emp("E1")}
	m := month("E1", "L-KA", "2025-12", map[string]string{"basic": "10000"}, nil)
	m.Gross = ""
	r := e.Validate(ds(E, m), []workforce.Location{locKA}, nil, workforce.TierFree)
	// REGI-098 (owner) also reports blank paid days: this fixture leaves days_payable blank.
	if fs := fieldFindings(r, "FREE_MISSING", "gross"); len(fs) != 1 {
		t.Errorf("blank gross must be reported missing: %+v", fs)
	}
	if fs := findings(r, "FREE_NET"); len(fs) != 0 {
		t.Errorf("net cannot be checked with blank gross (blank is not 0): %+v", fs)
	}
	// Explicit zero gross with basic 10000 → sum mismatch.
	m.Gross = "0"
	m.NetPaid = "0.00"
	r = e.Validate(ds(E, m), []workforce.Location{locKA}, nil, workforce.TierFree)
	if len(fieldFindings(r, "FREE_MISSING", "gross")) != 0 || len(findings(r, "FREE_GROSS_SUM")) != 1 {
		t.Errorf("zero gross is a value: %+v", r.Findings)
	}
	// Blank PF deduction: not checked as zero (info only); "0" with wages ≤ ceiling is an error.
	m = month("E1", "L-KA", "2025-12", map[string]string{"basic": "10000"}, nil)
	r = e.Validate(ds(E, m), []workforce.Location{locKA}, nil, workforce.TierBasic)
	if len(findings(r, "BASIC_PF_AMOUNT")) != 0 {
		t.Error("blank PF must not be checked as zero")
	}
	m = month("E1", "L-KA", "2025-12", map[string]string{"basic": "10000"}, map[string]string{"pf": "0"})
	r = e.Validate(ds(E, m), []workforce.Location{locKA}, nil, workforce.TierBasic)
	if fs := findings(r, "BASIC_PF_AMOUNT"); len(fs) != 1 || fs[0].Severity != "error" || fs[0].Expected != "1200.00" {
		t.Errorf("PF 0 on 10000: %+v", fs)
	}
}

func TestFreeArithmeticAndIdentity(t *testing.T) {
	e := eng_(t)
	E := []workforce.Employee{emp("E1"), emp("E2")}
	bad := month("E1", "L-KA", "2025-12", map[string]string{"basic": "10000", "hra": "5000"}, map[string]string{"pf": "1200", "pt": "200"})
	bad.Gross = "15000.01"      // Σ = 15000.00
	bad.TotalDeduct = "1300.00" // Σ = 1400.00
	bad.NetPaid = "13700.00"    // 15000.01 − 1300.00 = 13700.01
	dup := month("E2", "L-KA", "2025-12", map[string]string{"basic": "9000"}, nil)
	ghost := month("E9", "L-KA", "2025-12", map[string]string{"basic": "9000"}, nil)
	neg := month("E2", "L-MH", "2025-12", map[string]string{"basic": "9000", "incentive": "-100"}, nil)
	r := e.Validate(ds(E, bad, dup, dup, ghost, neg), []workforce.Location{locKA, locMH}, nil, workforce.TierFree)
	if fs := findings(r, "FREE_GROSS_SUM"); len(fs) != 1 || fs[0].Expected != "15000.00" || fs[0].Source == "" {
		t.Errorf("gross sum: %+v", fs)
	}
	if fs := findings(r, "FREE_DEDUCT_SUM"); len(fs) != 1 || fs[0].Expected != "1400.00" {
		t.Errorf("deduct sum: %+v", fs)
	}
	if fs := findings(r, "FREE_NET"); len(fs) != 1 || fs[0].Expected != "13700.01" {
		t.Errorf("net: %+v", fs)
	}
	if fs := findings(r, "FREE_DUPLICATE"); len(fs) != 1 || !fs[0].Blocking {
		t.Errorf("duplicate: %+v", fs)
	}
	if fs := findings(r, "FREE_IDENTITY"); len(fs) != 1 || fs[0].Employee != "E9" {
		t.Errorf("identity: %+v", fs)
	}
	if fs := findings(r, "FREE_NEGATIVE"); len(fs) != 1 || fs[0].Field != "earn.incentive" {
		t.Errorf("negative: %+v", fs)
	}
	if r.ChecksRun == 0 || r.ChecksPassed >= r.ChecksRun {
		t.Errorf("counts run=%d passed=%d", r.ChecksRun, r.ChecksPassed)
	}
	ids := map[string]bool{}
	for _, f := range r.Findings {
		if ids[f.ID] {
			t.Errorf("duplicate finding id %s", f.ID)
		}
		ids[f.ID] = true
	}
}

func TestAttendanceDatesLeave(t *testing.T) {
	e := eng_(t)
	E := []workforce.Employee{emp("E1")}
	E[0].DOJ = "2026-01-05"
	m := month("E1", "L-KA", "2025-12", map[string]string{"basic": "10000"}, nil)
	// 2025-12: 20 P + 2 HD (=1) + 3 L + rest WO → worked 21, leave 3
	att := make([]string, 31)
	for i := range att {
		switch {
		case i < 20:
			att[i] = "P"
		case i < 22:
			att[i] = "HD"
		case i < 25:
			att[i] = "L"
		default:
			att[i] = "WO"
		}
	}
	m.Attendance = att
	m.DaysWorked = "21"
	m.LeaveDays = map[string]string{"CL": "2", "SL": "1"}
	r := e.Validate(ds(E, m), []workforce.Location{locKA}, nil, workforce.TierPremium)
	if fs := findings(r, "FREE_ATTENDANCE_COUNT"); len(fs) != 0 {
		t.Errorf("21 = 20 + 2×0.5: %+v", fs)
	}
	if fs := findings(r, "PREM_LEAVE"); len(fs) != 0 {
		t.Errorf("3 L = 2 CL + 1 SL: %+v", fs)
	}
	if fs := findings(r, "FREE_DATES"); len(fs) != 1 || fs[0].Field != "emp.doj" {
		t.Errorf("DOJ after period: %+v", fs)
	}
	m.DaysWorked = "22"
	m.LeaveDays = map[string]string{"CL": "1"}
	r = e.Validate(ds(E, m), []workforce.Location{locKA}, nil, workforce.TierPremium)
	if fs := findings(r, "FREE_ATTENDANCE_COUNT"); len(fs) != 1 || fs[0].Expected != "21" {
		t.Errorf("attendance mismatch: %+v", fs)
	}
	if fs := findings(r, "PREM_LEAVE"); len(fs) != 1 || fs[0].Expected != "3" {
		t.Errorf("leave mismatch: %+v", fs)
	}
	// DOL before period start but paid.
	E[0].DOJ, E[0].DOL = "2020-01-01", "2025-11-15"
	r = e.Validate(ds(E, m), []workforce.Location{locKA}, nil, workforce.TierFree)
	if fs := findings(r, "FREE_DATES"); len(fs) != 1 || fs[0].Field != "emp.dol" {
		t.Errorf("DOL before period: %+v", fs)
	}
}

func TestTierLockingAndIDs(t *testing.T) {
	e := eng_(t)
	E := []workforce.Employee{emp("E1")}
	E[0].UAN = ""
	m := month("E1", "L-KA", "2025-12", map[string]string{"basic": "10000"}, map[string]string{"pf": "1200"})
	r := e.Validate(ds(E, m), []workforce.Location{locKA}, nil, workforce.TierFree)
	if len(findings(r, "BASIC_STATUTORY_IDS")) != 0 {
		t.Error("basic finding leaked into free report")
	}
	if r.LockedByTier[workforce.TierBasic] < 1 {
		t.Errorf("locked basic count: %v", r.LockedByTier)
	}
	if hasUnchecked(r, "labour welfare fund") {
		t.Errorf("locked-tier unchecked reasons must not be shown: %v", r.Unchecked)
	}
	for _, p := range r.Parameters {
		if strings.HasPrefix(p.Key, "epf.") {
			t.Errorf("locked-tier parameter shown: %v", p.Key)
		}
	}
	r = e.Validate(ds(E, m), []workforce.Location{locKA}, nil, workforce.TierBasic)
	if fs := findings(r, "BASIC_STATUTORY_IDS"); len(fs) != 1 || fs[0].Field != "emp.uan" {
		t.Errorf("missing UAN: %+v", fs)
	}
	if _, ok := r.LockedByTier[workforce.TierBasic]; ok {
		t.Error("basic should not be locked at basic tier")
	}
}

func TestMinimumWageSample(t *testing.T) {
	e := eng_(t)
	E := []workforce.Employee{emp("E1"), emp("E2")}
	E[0].SkillCategory = "unskilled" // SAMPLE Karnataka unskilled = 12000.00
	// 2024-12: before the owner's minimum-wage tables (2025 onwards), so the
	// SAMPLE table in params.v1.json is the only source.
	m := month("E1", "L-KA", "2024-12", map[string]string{"basic": "11000"}, nil)
	m.RateOfWages, m.RateBasis, m.DaysPayable = "11000", "monthly", "31"
	// earned 11000 < 12000 × 31/31 = 12000 → two warnings (rate and earned)
	locLD := workforce.Location{ID: "L-LD", Name: "Kavaratti (synthetic)", State: "Lakshadweep", EstablishmentTypes: []string{"shop"}}
	m2 := month("E2", "L-LD", "2024-12", map[string]string{"basic": "5000"}, nil)
	r := e.Validate(ds(E, m, m2), []workforce.Location{locKA, locLD}, nil, workforce.TierPremium)
	fs := findings(r, "PREM_MIN_WAGE")
	if len(fs) != 2 {
		t.Fatalf("min wage findings: %+v", fs)
	}
	for _, f := range fs {
		if !strings.Contains(f.Message, "SAMPLE") || f.Rule.Status != "engineering_default" {
			t.Errorf("finding must show the table is a SAMPLE: %+v", f)
		}
	}
	// Lakshadweep: no owner table and no sourced table → not checked, never passed.
	if !hasUnchecked(r, "minimum wage: no rate on file for Lakshadweep") {
		t.Errorf("Lakshadweep should be unchecked: %v", r.Unchecked)
	}
	// Pro-rata: 15 of 31 days payable, earned 6800; 14000 × 15/31 = 6774.19 → pass.
	m.RateOfWages, m.DaysPayable = "14000", "15"
	m.Earnings = map[string]string{"basic": "6800"}
	m.Gross, m.NetPaid = "6800.00", "6800.00"
	r = e.Validate(ds(E, m), []workforce.Location{locKA}, nil, workforce.TierPremium)
	if fs := findings(r, "PREM_MIN_WAGE"); len(fs) != 0 {
		t.Errorf("pro-rata pass: %+v", fs)
	}
}

func TestOvertime(t *testing.T) {
	e := eng_(t)
	E := []workforce.Employee{emp("E1")}
	// hourly = 26000 / 26 days / 8 h = 125.00; 4 h × 125 × 2 = 1000.00
	run := func(ot string) []workforce.Finding {
		m := month("E1", "L-MH", "2025-12", map[string]string{"basic": "26000", "ot_wages": ot}, nil)
		m.DaysPayable, m.OTHours = "26", "4"
		return findings(e.Validate(ds(E, m), []workforce.Location{locMH}, nil, workforce.TierPremium), "PREM_OT")
	}
	if fs := run("1000.00"); len(fs) != 0 {
		t.Errorf("1000 OT should pass: %+v", fs)
	}
	if fs := run("900.00"); len(fs) != 1 || fs[0].Severity != "error" || fs[0].Expected != "1000.00" {
		t.Errorf("900 OT underpaid: %+v", fs)
	}
}

func TestEqualPay(t *testing.T) {
	e := eng_(t)
	run := func(fRate string) []workforce.Finding {
		a, b := emp("M1"), emp("F1")
		b.Gender = "F"
		ma := month("M1", "L-KA", "2025-12", map[string]string{"basic": "20000"}, nil)
		mb := month("F1", "L-KA", "2025-12", map[string]string{"basic": fRate}, nil)
		ma.RateOfWages, ma.RateBasis = "20000", "monthly"
		mb.RateOfWages, mb.RateBasis = fRate, "monthly"
		return findings(e.Validate(ds([]workforce.Employee{a, b}, ma, mb), []workforce.Location{locKA}, nil, workforce.TierPremium), "PREM_EQUAL_PAY")
	}
	// (20000 − 18000)/20000 = 10% exactly → not flagged (threshold is "> 10%").
	if fs := run("18000"); len(fs) != 0 {
		t.Errorf("10%% gap flagged: %+v", fs)
	}
	// (20000 − 17900)/20000 = 10.5% → flagged.
	if fs := run("17900"); len(fs) != 1 || !strings.Contains(fs[0].Observed, "10.5%") {
		t.Errorf("10.5%% gap: %+v", fs)
	}
}

func TestProfessionalTax(t *testing.T) {
	e := eng_(t)
	run := func(loc workforce.Location, gender, period, gross, pt string) workforce.ValidationReport {
		x := emp("E1")
		x.Gender = gender
		ded := map[string]string{}
		if pt != "" {
			ded["pt"] = pt
		}
		m := month("E1", loc.ID, period, map[string]string{"basic": gross}, ded)
		return e.Validate(ds([]workforce.Employee{x}, m), []workforce.Location{loc}, nil, workforce.TierPremium)
	}
	// Karnataka from 2025-04-01: ≥ 25000 → 200, February 300; below → 0.
	if fs := findings(run(locKA, "M", "2025-12", "25000", "200"), "PREM_PT"); len(fs) != 0 {
		t.Errorf("KA 200: %+v", fs)
	}
	if fs := findings(run(locKA, "M", "2026-02", "25000", "200"), "PREM_PT"); len(fs) != 1 || fs[0].Expected != "300.00" {
		t.Errorf("KA Feb 300: %+v", fs)
	}
	if fs := findings(run(locKA, "M", "2025-12", "24999.99", "0"), "PREM_PT"); len(fs) != 0 {
		t.Errorf("KA below threshold: %+v", fs)
	}
	// Maharashtra: woman at 25000 exempt; man at 9000 → 175.
	if fs := findings(run(locMH, "F", "2025-12", "25000", "0"), "PREM_PT"); len(fs) != 0 {
		t.Errorf("MH F 25000: %+v", fs)
	}
	if fs := findings(run(locMH, "M", "2025-12", "9000", "200"), "PREM_PT"); len(fs) != 1 || fs[0].Expected != "175.00" {
		t.Errorf("MH M 9000: %+v", fs)
	}
	r := run(locTN, "M", "2025-12", "30000", "")
	// LWF for Tamil Nadu is now checked against the owner's LWF master (December contribution).
	if !hasUnchecked(r, "professional tax: no sourced slab for state Tamil Nadu") || len(findings(r, "PREM_LWF")) != 1 {
		t.Errorf("TN unchecked: %v", r.Unchecked)
	}
	if r := run(locKA, "M", "2025-03", "30000", "200"); !hasUnchecked(r, "in force on 2025-03-01") {
		t.Errorf("KA before 2025-04-01 unchecked: %v", r.Unchecked)
	}
}

func TestFiftyPercentRule(t *testing.T) {
	e := eng_(t)
	E := []workforce.Employee{emp("E1")}
	line := func(period string, earn map[string]string) workforce.RestructureLine {
		rep := e.Restructure(ds(E, month("E1", "L-KA", period, earn, nil)), period)
		if len(rep.Employees) != 1 {
			t.Fatalf("lines: %+v", rep)
		}
		return rep.Employees[0]
	}
	// Exactly 50%: T = 20000, exclusions 10000 = cap → excess 0.
	if l := line("2025-12", map[string]string{"basic": "10000", "hra": "10000"}); l.ExcessOver50 != "0.00" || l.WagesPerCode != "10000.00" {
		t.Errorf("exactly 50%%: %+v", l)
	}
	// Just above: T = 20000.02, cap = 10000.01, exclusions 10000.02 → excess 0.01.
	if l := line("2025-12", map[string]string{"basic": "10000", "hra": "10000.02"}); l.ExcessOver50 != "0.01" || l.WagesPerCode != "10000.01" {
		t.Errorf("just above 50%%: %+v", l)
	}
	// basic 8000, HRA 10000, conveyance 2000: T 20000, excl 12000, cap 10000, excess 2000,
	// wages per code 10000; PF now 12%×8000 = 960, per code 12%×10000 = 1200; delta 240.
	l := line("2025-12", map[string]string{"basic": "8000", "hra": "10000", "conveyance": "2000"})
	want := workforce.RestructureLine{Employee: "E1", TotalRemuneration: "20000.00", WagesAsPaid: "8000.00", Exclusions: "12000.00", ExcessOver50: "2000.00", WagesPerCode: "10000.00", PFBaseNow: "8000.00", PFBasePerCode: "10000.00", EmployerPFDelta: "240.00"}
	l.Proposal = ""
	if l != want {
		t.Errorf("worked example:\n got %+v\nwant %+v", l, want)
	}
	// Special allowance is wages (not in the exclusion list): basic 10000, special 6000, HRA 4000.
	// T 20000, excl 4000 ≤ 10000 → excess 0; wages per code 16000; PF base per code min(16000,15000)=15000;
	// delta = 1800 − 1200 = 600.
	l = line("2025-12", map[string]string{"basic": "10000", "special": "6000", "hra": "4000"})
	if l.ExcessOver50 != "0.00" || l.WagesPerCode != "16000.00" || l.PFBasePerCode != "15000.00" || l.EmployerPFDelta != "600.00" {
		t.Errorf("special allowance: %+v", l)
	}
	// Same structure in 2026-10 (ceiling 25000): base per code 16000 → 1920 − 1200 = 720.
	if l = line("2026-10", map[string]string{"basic": "10000", "special": "6000", "hra": "4000"}); l.EmployerPFDelta != "720.00" {
		t.Errorf("2026-10 delta: %+v", l)
	}
	// Validate at platinum flags excess; pre-code period is unchecked.
	m := month("E1", "L-KA", "2025-12", map[string]string{"basic": "8000", "hra": "10000", "conveyance": "2000"}, nil)
	r := e.Validate(ds(E, m), []workforce.Location{locKA}, nil, workforce.TierPlatinum)
	if fs := findings(r, "PLAT_WAGE_DEFINITION"); len(fs) != 1 || !strings.Contains(fs[0].Message, "2000.00") {
		t.Errorf("platinum finding: %+v", fs)
	}
	m.Period = "2025-10"
	r = e.Validate(ds(E, m), []workforce.Location{locKA}, nil, workforce.TierPlatinum)
	if len(findings(r, "PLAT_WAGE_DEFINITION")) != 0 || !hasUnchecked(r, "pre-code wage periods 2025-10") {
		t.Errorf("pre-code: %+v %v", r.Findings, r.Unchecked)
	}
	rep := e.Restructure(ds(E, m), "2025-10")
	if !strings.Contains(rep.Caveats[0], "planning only") {
		t.Errorf("pre-code caveat: %v", rep.Caveats)
	}
}

// ---------- Resolve ----------

type fakeLib []workforce.FormatEntry

func (l fakeLib) All() []workforce.FormatEntry { return l }
func (l fakeLib) Get(id string) (workforce.FormatEntry, bool) {
	for _, f := range l {
		if f.ID == id {
			return f, true
		}
	}
	return workforce.FormatEntry{}, false
}

var lib = fakeLib{
	{ID: "clra-tn-xiii", ActCode: "clra", State: "Tamil Nadu", FormCode: "Form XIII", Title: "Register of workmen", Regime: "pre_code", Kind: "register", EstTypes: []string{"contractor_site"}, Inspections: []string{"labour"}},
	{ID: "pow-tn-wages", ActCode: "pow", State: "Tamil Nadu", FormCode: "Form IV", Title: "Register of wages", Regime: "pre_code", Kind: "register", EstTypes: []string{"contractor_site", "factory", "shop"}, Inspections: []string{"labour"}},
	{ID: "cow-central-wages", ActCode: "code_wages", State: "Central", FormCode: "Form A", Title: "Register of wages", Regime: "labour_code", Kind: "register", EstTypes: []string{"contractor_site", "factory", "shop", "commercial"}, Inspections: []string{"labour"}},
	{ID: "pf-central-ecr", ActCode: "pf", State: "Central", FormCode: "ECR", Title: "PF return", Regime: "any", Kind: "return", EstTypes: []string{"contractor_site", "factory", "shop", "commercial"}, Inspections: []string{"pf"}},
	{ID: "fac-ka-x", ActCode: "factories", State: "Karnataka", FormCode: "Form 10", Title: "OT register", Regime: "pre_code", Kind: "register", EstTypes: []string{"factory"}, Inspections: []string{"labour", "factory"}},
}

func stateOf(items []workforce.Applicability, formatID, period string) string {
	for _, a := range items {
		if a.FormatID == formatID && a.Period == period {
			return a.State
		}
	}
	return ""
}

func TestResolvePrePostCode(t *testing.T) {
	e := eng_(t)
	items := e.Resolve(lib, []workforce.Location{locTN, locKA}, workforce.BundleRequest{PeriodFrom: "2025-10", PeriodTo: "2025-12", LocationIDs: []string{"L-TN"}})
	// 2025-10 pre-code: TN CLRA + PoW applicable; Code on Wages form not.
	if stateOf(items, "clra-tn-xiii", "2025-10") != "applicable" || stateOf(items, "pow-tn-wages", "2025-10") != "applicable" || stateOf(items, "cow-central-wages", "2025-10") != "" {
		t.Errorf("2025-10: %+v", items)
	}
	// 2025-12 (D-015, owner guide): Tamil Nadu has no final Code rules, so the
	// Central Code format applies as interim practice and old-law formats do not.
	if stateOf(items, "clra-tn-xiii", "2025-12") != "" || stateOf(items, "pow-tn-wages", "2025-12") != "" || stateOf(items, "cow-central-wages", "2025-12") != "applicable" {
		t.Errorf("2025-12 central fallback: %+v", items)
	}
	for _, a := range items {
		if a.Period == "2025-12" && a.FormatID == "cow-central-wages" && !strings.HasPrefix(a.Reason, FallbackReason+": no final code_wages rules recorded for Tamil Nadu") {
			t.Errorf("reason must state the central fallback basis: %q", a.Reason)
		}
		if a.State == "format_not_supplied" && strings.Contains(a.FormatID, "code_wages") {
			t.Errorf("code_wages is served by the Central format: %+v", a)
		}
	}
	// CLRA was replaced by the OSH Code; no OSH format in this library → reported.
	if stateOf(items, "format_not_supplied:code_oshwc:Tamil Nadu", "2025-12") != "format_not_supplied" {
		t.Errorf("missing OSH Code format not reported: %+v", items)
	}
	// 2025-11 transition: both sets, flagged.
	for _, id := range []string{"clra-tn-xiii", "cow-central-wages"} {
		found := false
		for _, a := range items {
			if a.FormatID == id && a.Period == "2025-11" {
				found = a.State == "applicable" && strings.Contains(a.Reason, "transition")
			}
		}
		if !found {
			t.Errorf("transition %s: %+v", id, items)
		}
	}
	// "any"-regime entries apply in every period; Karnataka location was filtered out.
	for _, a := range items {
		if a.LocationID == "L-KA" {
			t.Errorf("location filter ignored: %+v", a)
		}
	}
	if stateOf(items, "pf-central-ecr", "2025-12") != "applicable" {
		t.Errorf("pf any regime: %+v", items)
	}
}

func TestResolveFilters(t *testing.T) {
	e := eng_(t)
	// Inspection pf → PF return + wage registers only.
	items := e.Resolve(lib, []workforce.Location{locTN}, workforce.BundleRequest{PeriodFrom: "2025-10", PeriodTo: "2025-10", Inspection: "pf"})
	got := map[string]bool{}
	for _, a := range items {
		got[a.FormatID] = true
	}
	// The employee register is included: PF inspections check coverage (UAN, joining).
	if !got["pf-central-ecr"] || !got["pow-tn-wages"] || !got["clra-tn-xiii"] {
		t.Errorf("pf preset: %+v", items)
	}
	// Other Payment of Wages registers and leave-with-wages registers are not PF registers.
	for _, f := range []workforce.FormatEntry{
		{Title: "Register of fines", FormCode: "Form I", ActCode: "pow", Kind: "register"},
		{Title: "Register of Leave with Wages", FormCode: "Form F", ActCode: "se", Kind: "register"},
		{Title: "Overtime Register", FormCode: "Form IV", ActCode: "mw", Kind: "register"},
		{Title: "Register of Advances", FormCode: "Form III", ActCode: "pow", Kind: "register"},
	} {
		if matchesInspection(f, "pf") || matchesInspection(f, "esi") {
			t.Errorf("%s must not be in the PF/ESI pack", f.Title)
		}
	}
	for _, f := range []workforce.FormatEntry{
		{Title: "Muster-roll cum register of wages", FormCode: "Form T", ActCode: "clra", Kind: "register"},
		{Title: "Register of Wages", FormCode: "Form X", ActCode: "mw", Kind: "register"},
	} {
		if !matchesInspection(f, "pf") || !matchesInspection(f, "esi") {
			t.Errorf("%s must be in the PF and ESI packs", f.Title)
		}
	}
	// Zone filter.
	if items := e.Resolve(lib, []workforce.Location{locTN, locMH}, workforce.BundleRequest{PeriodFrom: "2025-10", PeriodTo: "2025-10", Zones: []string{"West"}}); len(items) == 0 || items[0].LocationID != "L-MH" {
		t.Errorf("zone filter: %+v", items)
	}
	// Unknown establishment type → insufficient_evidence.
	odd := locTN
	odd.EstablishmentTypes = []string{"warehouse"}
	items = e.Resolve(lib, []workforce.Location{odd}, workforce.BundleRequest{PeriodFrom: "2025-10", PeriodTo: "2025-10", ActCodes: []string{"clra"}})
	if len(items) != 1 || items[0].State != "insufficient_evidence" {
		t.Errorf("unknown est type: %+v", items)
	}
	// Explicit format for the wrong establishment type → not_applicable.
	items = e.Resolve(lib, []workforce.Location{locKA}, workforce.BundleRequest{PeriodFrom: "2025-10", PeriodTo: "2025-10", FormatIDs: []string{"fac-ka-x"}})
	if len(items) != 1 || items[0].State != "not_applicable" {
		t.Errorf("not applicable: %+v", items)
	}
	// Bad range → empty, not panic.
	if items := e.Resolve(lib, []workforce.Location{locKA}, workforce.BundleRequest{PeriodFrom: "2025-12", PeriodTo: "2025-10"}); len(items) != 0 {
		t.Errorf("reversed range: %+v", items)
	}
}

// Once a state's final Code rules are in force, its periods need Labour Code
// formats; old-law formats stop and a Code with no format is reported.
func TestResolveAfterStateFinalRules(t *testing.T) {
	base := eng_(t).Registry()
	reg := *base
	reg.Params = append(append([]Param(nil), base.Params...), Param{Key: "code_rules.final", Value: "2025-12-01", EffectiveFrom: "2025-12-01", Jurisdiction: "Tamil Nadu", Provenance: workforce.Provenance{Source: "test fixture", Status: "engineering_default"}})
	e, err := NewWithRegistry(&reg)
	if err != nil {
		t.Fatal(err)
	}
	items := e.Resolve(lib, []workforce.Location{locTN}, workforce.BundleRequest{PeriodFrom: "2025-12", PeriodTo: "2025-12"})
	if stateOf(items, "format_not_supplied:code_oshwc:Tamil Nadu", "2025-12") != "format_not_supplied" || stateOf(items, "clra-tn-xiii", "2025-12") != "" {
		t.Errorf("clra after final rules: %+v", items)
	}
	// Final rules in force but no Tamil Nadu Code format in this library: the
	// Central format is offered and the reason says the state format is missing.
	if stateOf(items, "cow-central-wages", "2025-12") != "applicable" || stateOf(items, "pow-tn-wages", "2025-12") != "" {
		t.Errorf("wages after final rules: %+v", items)
	}
	for _, a := range items {
		if a.FormatID == "cow-central-wages" && !strings.Contains(a.Reason, "but no state format in the library") {
			t.Errorf("reason: %q", a.Reason)
		}
	}
}

func TestBlankDANotZero(t *testing.T) {
	e := eng_(t)
	E := []workforce.Employee{emp("E1"), emp("E2")}
	// E1 carries DA; E2's DA is blank. E2's PF of 12% of basic alone would
	// pass if blank DA were read as zero; it must be skipped instead.
	m1 := month("E1", "L-KA", "2026-08", map[string]string{"basic": "10000", "da": "2000"}, map[string]string{"pf": "1440"})
	m2 := month("E2", "L-KA", "2026-08", map[string]string{"basic": "10000"}, map[string]string{"pf": "1"})
	r := e.Validate(ds(E, m1, m2), []workforce.Location{locKA}, nil, workforce.TierBasic)
	for _, f := range findings(r, "BASIC_PF_AMOUNT") {
		if f.Employee == "E2" {
			t.Errorf("E2 checked against basic alone: %+v", f)
		}
	}
	if !hasUnchecked(r, "DA not supplied for some records") {
		t.Errorf("missing unchecked reason: %v", r.Unchecked)
	}
	// No record carries DA: checks run on basic and the assumption is stated.
	m2 = month("E2", "L-KA", "2026-08", map[string]string{"basic": "10000"}, map[string]string{"pf": "1200"})
	r = e.Validate(ds(E[1:], m2), []workforce.Location{locKA}, nil, workforce.TierBasic)
	if fs := findings(r, "BASIC_PF_AMOUNT"); len(fs) != 0 {
		t.Errorf("basic-only PF should pass: %+v", fs)
	}
	if !hasUnchecked(r, "assume there is no DA component") {
		t.Errorf("assumption not stated: %v", r.Unchecked)
	}
}

func TestMinWageEstablishmentScope(t *testing.T) {
	e := eng_(t)
	E := []workforce.Employee{emp("E1")}
	E[0].LocationID = "L-MH"
	E[0].SkillCategory = "unskilled"
	m := month("E1", "L-MH", "2026-08", map[string]string{"basic": "9000"}, nil)
	m.DaysPayable = "31"
	// Pune factory: no scheduled employment or zone is mapped, so the floor is
	// the lowest owner Maharashtra rate for the category (Jul–Dec 2026), which
	// some agricultural schedules set below ₹9,000: not flagged, and the
	// message would name the candidates (owner table, lowest of N).
	r := e.Validate(ds(E, m), []workforce.Location{locMH}, nil, workforce.TierPremium)
	if fs := findings(r, "PREM_MIN_WAGE"); len(fs) != 0 {
		t.Errorf("factory checked against a single schedule: %+v", fs)
	}
	// A shop uses the Shops & Commercial Establishments schedule: unskilled
	// Zone I ₹14,155 / Zone II lower; 9,000 is below every candidate.
	shop := locMH
	shop.EstablishmentTypes = []string{"shop"}
	shop.MWZone = "Zone I"
	r = e.Validate(ds(E, m), []workforce.Location{shop}, nil, workforce.TierPremium)
	fs := findings(r, "PREM_MIN_WAGE")
	if len(fs) == 0 || fs[0].Rule.Status != "owner_supplied_unverified" || !strings.Contains(fs[0].Expected, "14155.00") {
		t.Errorf("shop below the Zone I minimum: %+v", fs)
	}
}
