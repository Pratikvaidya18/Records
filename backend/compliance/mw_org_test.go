package compliance

import (
	"strings"
	"testing"

	"interim-registers/workforce"
)

// Team gaps item 10 (D9): only one rate entered, the other is worked out on
// 26 days and marked derived; nothing is invented when neither is entered.
func TestOrgMWRatesDerivation(t *testing.T) {
	for _, c := range []struct{ daily, monthly, wd, wm, derived string }{
		{"1000.00", "", "1000.00", "26000.00", "monthly"},
		{"", "26000", "1000.00", "26000", "daily"},
		{"", "16137.03", "620.66", "16137.03", "daily"},
		{"700", "18500", "700", "18500", ""},
		{"", "", "", "", ""},
	} {
		d, m, der := OrgMWRates(workforce.MWRate{MWRateDaily: c.daily, MWRateMonthly: c.monthly})
		if d != c.wd || m != c.wm || der != c.derived {
			t.Errorf("%q/%q: got %q %q %q", c.daily, c.monthly, d, m, der)
		}
	}
}

// The check uses a daily-only organisation row (monthly = daily × 26), tells
// shops from other scheduled employments, and needs the location's zone.
func TestMWCheckUsesDerivedMonthlyAndSchedule(t *testing.T) {
	row := func(sched, daily, monthly string) workforce.MWRate {
		return workforce.MWRate{State: "Karnataka", Zone: "Zone I", ScheduledEmployment: sched, SkillCategory: "skilled", EffectiveFrom: "2026-05-22",
			MWRateDaily: daily, MWRateMonthly: monthly, SourceRef: "synthetic notification"}
	}
	run := func(rows []workforce.MWRate, zone string) workforce.RuleOutcome {
		f := rcRBase()
		f.masters.MWRates = rows
		f.l().MWZone = zone
		return rcRuleOutcome(f.run(t), "MINI-079")
	}
	// wages 32000: daily 1000 → 26000 floor passes; daily 1300 → 33800 fails
	if o := run([]workforce.MWRate{row("Shops and Commercial Establishments", "1000.00", "")}, "Zone I"); o.Status != "passed" {
		t.Errorf("daily-only 1000: %+v", o)
	}
	o := run([]workforce.MWRate{row("Shops and Commercial Establishments", "1300.00", "")}, "Zone I")
	if o.Status != "failed" {
		t.Fatalf("daily-only 1300 (33800 a month): %+v", o)
	}
	// a factory row of the same zone and skill does not apply to a shop
	if o := run([]workforce.MWRate{row("Engineering industry", "", "90000.00"), row("Shops and Commercial Establishments", "1000.00", "")}, "Zone I"); o.Status != "passed" {
		t.Errorf("factory row applied to a shop: %+v", o)
	}
	if OrgMWRowApplies(row("", "1000", ""), workforce.Location{State: "Karnataka", EstablishmentTypes: []string{"shop"}}, "2026-08-01") {
		t.Error("a zoned row applied to a location without a zone")
	}
	if !OrgMWRowApplies(row("", "1000", ""), workforce.Location{State: "Karnataka", MWZone: "zone 1", EstablishmentTypes: []string{"factory"}}, "2026-08-01") {
		t.Error("an unscheduled row of the same zone must apply")
	}
	if zs := MWZonesKnown("Karnataka", nil); len(zs) < 2 {
		t.Errorf("Karnataka zones from the owner table: %v", zs)
	}
	if zs := MWZonesKnown("Synthetic State", []workforce.MWRate{{State: "Synthetic State", Zone: "Zone A"}, {State: "synthetic state", Zone: "zone a"}}); strings.Join(zs, ",") != "Zone A" {
		t.Errorf("org zones: %v", zs)
	}
}

// 78fe4b0 re-test: the notice data screen and the printed Gujarat notice
// showed different category labels for the same amounts, because equal
// monthly rates were ordered by map iteration. The labels are now the same on
// every call.
func TestNoticeWageRatesLabelsAreStable(t *testing.T) {
	first, ref1, why := NoticeWageRates("Gujarat", "Zone I", false, "2026-12-09")
	if why != "" || len(first) == 0 {
		t.Fatalf("Gujarat Zone I rows %v %q", first, why)
	}
	for i := 0; i < 60; i++ {
		rows, ref, _ := NoticeWageRates("Gujarat", "Zone I", false, "2026-12-09")
		if ref != ref1 || len(rows) != len(first) {
			t.Fatalf("call %d: source or row count changed: %q vs %q", i, ref, ref1)
		}
		for j := range rows {
			if rows[j]["category"] != first[j]["category"] || rows[j]["total_month"] != first[j]["total_month"] {
				t.Fatalf("call %d row %d: %v vs %v", i, j, rows[j], first[j])
			}
		}
	}
}
