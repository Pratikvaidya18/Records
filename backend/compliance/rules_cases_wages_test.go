// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package compliance

import (
	"fmt"
	"strings"
	"testing"

	"interim-registers/workforce"
)

// Wage-coverage cases (docs/research/WAGE_VALIDATION_COVERAGE.md): VDA
// revision currency, paid national holidays, the bonus 30-day condition and
// "no rate on file" for a state without a minimum-wage table.

// rcBonusYear adds E1's twelve months of accounting year 2024-25 with the
// given days worked in each.
func rcBonusYear(daysEach string) func(*rfx) {
	return func(f *rfx) {
		for i := 0; i < 12; i++ {
			y, m := 2024, 4+i
			if m > 12 {
				y, m = 2025, m-12
			}
			f.addMonth("E1", fmt.Sprintf("%04d-%02d", y, m)).DaysWorked = daysEach
		}
	}
}

func rcState(st string) func(*rfx) {
	return rcSetL(func(l *workforce.Location) { l.State, l.MWZone = st, "" })
}

// rcCentral puts E1 (and E2) in the central sphere for minimum wages.
func rcCentral(sched, desig, rate, period string) func(*rfx) {
	return func(f *rfx) {
		for i := range f.emps {
			f.emps[i].MWAppropriateGovernment, f.emps[i].MWScheduledEmployment = "central", sched
			if desig != "" {
				f.emps[i].Designation = desig
			}
		}
		for i := range f.months {
			if period != "" {
				f.months[i] = rcRMonth(f.months[i].EmployeeCode, period)
			}
			f.months[i].RateOfWages = rate
		}
	}
}

func rcLeaveBal(open, earned, closing string) func(*rfx) {
	return rcSetM(0, func(m *workforce.MonthRecord) { m.LeaveOpening, m.LeaveEarned, m.LeaveClosing = open, earned, closing })
}

var rcBonusNotEligible = rcBoth(rcLowSalary(0), rcBonus(0, workforce.BonusCase{AccountingYear: "2024-25", Eligible: "N"}))

var rcRcasesWages = []rcase{
	// MW-004: latest revision on file within the six-month VDA cycle
	{"MW-004", "Karnataka Aug 2026: revision 22 May 2026 on file", rcNoop, "pass"},
	{"MW-004", "Karnataka Nov 2026: 22 May 2026 is within six months", rcSetM(0, func(m *workforce.MonthRecord) { *m = rcRMonth("E1", "2026-11") }), "pass"},
	{"MW-004", "Karnataka Dec 2026: 22 May 2026 is older than six months", rcSetM(0, func(m *workforce.MonthRecord) { *m = rcRMonth("E1", "2026-12") }), "fail"},
	{"MW-004", "Rajasthan Aug 2026: latest on file 1 Jan 2025", rcState("Rajasthan"), "fail"},
	{"MW-004", "Delhi Aug 2026: latest on file 1 Oct 2025", rcState("Delhi"), "fail"},
	{"MW-004", "Rajasthan with a current organisation MW_Rate_Master row", rcBoth(rcState("Rajasthan"), func(f *rfx) {
		f.masters = &workforce.OrgMasters{MWRates: []workforce.MWRate{{State: "Rajasthan", SkillCategory: "skilled", EffectiveFrom: "2026-04-01", MWRateMonthly: "9000.00", SourceRef: "synthetic notification"}}}
	}), "pass"},
	{"MW-004", "Lakshadweep: no rate on file", rcState("Lakshadweep"), "unchecked"},

	// MINI-079: a state with no table is never passed silently
	{"MINI-079", "Lakshadweep: no rate on file, not checked", rcState("Lakshadweep"), "unchecked"},
	{"MINI-079", "New Delhi, Aug 2026: owner Delhi rows end 31 Mar 2026, no rate on file", rcState("New Delhi"), "unchecked"},
	{"MINI-079", "New Delhi matches the owner's Delhi table (Jan 2026): 12000 below the floor", rcBoth(rcState("New Delhi"), rcSetM(0, func(m *workforce.MonthRecord) {
		*m = rcRMonth("E1", "2026-01")
		m.Rates = map[string]string{"basic": "10000.00", "da": "2000.00"}
		m.RateOfWages = "12000.00"
		m.Earnings = map[string]string{"basic": "10000.00", "da": "2000.00", "hra": "1000.00"}
		rcRFix(m)
	})), "fail"},

	// MINI-079, central sphere: Central Government rates (rules/central_mw.v1.json)
	{"MINI-079", "central construction, Bengaluru (A), skilled, Aug 2026: 32000 ≥ 1008 × 26", rcCentral("Construction", "", "32000.00", ""), "pass"},
	{"MINI-079", "central construction, Bengaluru (A), skilled, Aug 2026: 26000 < 26208", rcCentral("Construction", "", "26000.00", ""), "fail"},
	{"MINI-079", "central construction, Oct 2026 (VDA revised): 26500 < 1024 × 26 = 26624", rcCentral("Construction", "", "26500.00", "2026-10"), "fail"},
	{"MINI-079", "central construction, Mysuru (area B): 24000 ≥ 918 × 26 = 23868", rcBoth(rcCentral("Construction", "", "24000.00", ""), rcSetL(func(l *workforce.Location) { l.City = "Mysuru" })), "pass"},
	{"MINI-079", "central construction, Mysuru (area B): 23800 < 23868", rcBoth(rcCentral("Construction", "", "23800.00", ""), rcSetL(func(l *workforce.Location) { l.City = "Mysuru" })), "fail"},
	{"MINI-079", "central watch and ward with arms, area A: 28000 < 1094 × 26 = 28444", rcCentral("Watch and ward", "Armed guard", "28000.00", ""), "fail"},
	{"MINI-079", "central construction, Aug 2025: no central rate on file", rcCentral("Construction", "", "32000.00", "2025-08"), "unchecked"},
	{"MINI-079", "central sphere, employment without a central rate on file", rcCentral("Shop and establishment", "", "32000.00", ""), "unchecked"},

	// NFH-001: a national holiday inside the period is a paid holiday
	{"NFH-001", "15 Aug 2026 marked H", rcNoop, "pass"},
	{"NFH-001", "15 Aug 2026 marked absent", rcAtt(0, 15, "A"), "fail"},
	{"NFH-001", "joined 20 Aug 2026: 15 Aug absent is before service", rcBoth(rcAtt(0, 15, "A"), rcSetE(0, func(e *workforce.Employee) { e.DOJ = "2026-08-20" }), rcSetM(1, func(m *workforce.MonthRecord) { m.Attendance[14] = "A" }),
		rcSetE(1, func(e *workforce.Employee) { e.DOJ = "2026-08-20" })), "na"},

	// Leave law per location (rules_leave_regime.go)
	{"LEAV-082", "factory: Factories Act / OSH Code", rcBoth(rcToFactory, rcLeaveBal("10", "1.5", "11.5")), "pass"},
	{"LEAV-082", "Karnataka shop: S&E rule on file", rcLeaveBal("10", "1.5", "11.5"), "pass"},
	{"LEAV-082", "Mizoram shop: no S&E leave rule on file", rcBoth(rcState("Mizoram"), rcLeaveBal("10", "1.5", "11.5")), "fail"},
	{"LEAV-082", "contractor site without its type", rcBoth(rcToContractor, rcLeaveBal("10", "1.5", "11.5")), "fail"},
	{"LEAV-082", "contractor site that is a factory", rcBoth(rcToContractor, rcSetL(func(l *workforce.Location) { l.EstablishmentTypes = []string{"contractor_site", "factory"} }), rcLeaveBal("10", "1.5", "11.5")), "pass"},
	{"LEAVE-003", "Karnataka shop: 45 days (S&E limit)", rcLeaveBal("43.5", "1.5", "45"), "pass"},
	{"LEAVE-003", "Karnataka shop: 46 days above the S&E limit 45", rcLeaveBal("44.5", "1.5", "46"), "fail"},
	{"LEAVE-003", "factory: 31 days above 30", rcBoth(rcToFactory, rcLeaveBal("29.5", "1.5", "31")), "fail"},
	{"LEAVE-003", "Mizoram shop: no leave law on file", rcBoth(rcState("Mizoram"), rcLeaveBal("44.5", "1.5", "46")), "na"},
	{"LEAVE-007", "Karnataka shop leaver paid 5 days' encashment", rcBoth(rcLeaver(0, "2020-01-01", "2026-08-31"), rcLeaveBal("5", "0", "5"), rcEarn(0, "leave_encashment", "5161.29")), "pass"},
	{"LEAVE-007", "Karnataka shop leaver with 5 days due, nothing paid", rcBoth(rcLeaver(0, "2020-01-01", "2026-08-31"), rcLeaveBal("5", "0", "5")), "fail"},
	{"LEAVE-007", "factory leaver with 5 days due, nothing paid", rcBoth(rcToFactory, rcLeaver(0, "2020-01-01", "2026-08-31"), rcLeaveBal("5", "0", "5")), "fail"},
	{"LEAVE-007", "contractor site without its type: not checked", rcBoth(rcToContractor, rcLeaver(0, "2020-01-01", "2026-08-31"), rcLeaveBal("5", "0", "5")), "unchecked"},

	// BONU-089 / folded BON-002: the 30-working-day condition
	{"BONU-089", "within the salary limit, 12 × 22 days worked, marked not eligible", rcBoth(rcBonusNotEligible, rcBonusYear("22")), "fail"},
	{"BONU-089", "within the salary limit, 12 × 2 = 24 days worked, not eligible", rcBoth(rcBonusNotEligible, rcBonusYear("2")), "pass"},
	{"BONU-089", "exactly 30 days (12 × 2.5), marked not eligible", rcBoth(rcBonusNotEligible, rcBonusYear("2.5")), "fail"},
}

// D-020: a Free, Basic or Premium result states which families it does not
// include, with counts; Platinum includes everything.
func TestRulePlanStatement(t *testing.T) {
	f := rcRBase()
	d := ds(f.emps, f.months...)
	e := eng_(t)
	for _, c := range []struct {
		tier, plan string
		empty      bool
	}{{workforce.TierFree, "the Free plan", false}, {workforce.TierBasic, "the Basic plan", false}, {workforce.TierPremium, "the Premium plan", false}, {workforce.TierPlatinum, "", true}} {
		rep := e.Validate(d, f.locs, nil, c.tier)
		if c.empty {
			if rep.PlanStatement != "" || len(rep.NotOnPlan) != 0 {
				t.Errorf("%s: %q", c.tier, rep.PlanStatement)
			}
			continue
		}
		n := 0
		for _, g := range rep.NotOnPlan {
			n += g.Rules
			for _, tr := range g.Tiers {
				if tierRank[tr] <= tierRank[c.tier] {
					t.Errorf("%s: %s lists tier %s, which the plan includes", c.tier, g.Family, tr)
				}
			}
		}
		if n != rep.RuleTotals.Locked {
			t.Errorf("%s: %d rules not on the plan, %d locked outcomes", c.tier, n, rep.RuleTotals.Locked)
		}
		if !strings.Contains(rep.PlanStatement, "Not included on "+c.plan) || !strings.Contains(rep.PlanStatement, "This is not a full check.") {
			t.Errorf("%s: %q", c.tier, rep.PlanStatement)
		}
	}
	if rep := e.Validate(d, f.locs, nil, workforce.TierFree); !strings.Contains(rep.PlanStatement, "Provident fund (EPF) (") {
		t.Errorf("free plan statement does not name PF: %q", rep.PlanStatement)
	}
}

// Every rule has one of the owner-facing categories; a report's category
// summaries add up to its rule totals.
func TestRuleCategories(t *testing.T) {
	valid := map[string]bool{}
	for _, c := range RuleCategoryLabels {
		valid[c.ID] = true
	}
	for _, r := range ruleCat.Rules {
		if !valid[r.Category] {
			t.Errorf("%s: category %q", r.ID, r.Category)
		}
	}
	for id, want := range map[string]string{"PAYR-026": "arithmetic", "INTE-001": "data_quality", "RISK-100": "cross_domain", "INTE-019": "logical", "MINI-079": "statutory", "PF-001": "statutory"} {
		if r, ok := ruleByID[id]; ok && r.Category != want {
			t.Errorf("%s: category %s, want %s", id, r.Category, want)
		}
	}
	f := rcRBase()
	rep := eng_(t).Validate(ds(f.emps, f.months...), f.locs, nil, workforce.TierPlatinum)
	sum := 0
	for _, c := range rep.Categories {
		sum += c.Rules
	}
	if sum != rep.RuleTotals.Rules || len(rep.Categories) != len(RuleCategoryLabels) {
		t.Errorf("categories add to %d rules, totals %d (%d categories)", sum, rep.RuleTotals.Rules, len(rep.Categories))
	}
	for _, fd := range rep.Findings {
		if fd.RuleID != "" && fd.Category == "" {
			t.Errorf("finding %s/%s without category", fd.Check, fd.RuleID)
		}
	}
}

// The leave law is chosen per location and period from the establishment type.
func TestLeaveRegimeByLocation(t *testing.T) {
	e := eng_(t)
	c := &vctx{e: e}
	at := func(types []string, state, period string) ruleLeaveRegime {
		m := rcRMonth("E1", period)
		loc := workforce.Location{ID: "L1", Name: "Site", State: state, EstablishmentTypes: types}
		p := e.prepare(&m, &vctx{e: e, emps: map[string]*workforce.Employee{}, locs: map[string]*workforce.Location{"L1": &loc}})
		p.loc = &loc
		return c.leaveRegime(p)
	}
	for _, x := range []struct {
		types       []string
		state, per  string
		kind, inLaw string
	}{
		{[]string{"factory"}, "Maharashtra", "2025-10", leaveFactoriesAct, "Factories Act 1948 ch. VIII s.79 and the Maharashtra Factories Rules"},
		{[]string{"factory"}, "Maharashtra", "2025-11", leaveOSHCode, "Factories Act 1948 s.79 to 2025-11-20, OSH&WC Code 2020 s.32 from 2025-11-21"},
		{[]string{"factory"}, "Maharashtra", "2026-08", leaveOSHCode, "OSH&WC Code 2020 s.32"},
		{[]string{"shop"}, "Karnataka", "2026-08", leaveSEAct, "Karnataka Shops and Establishments Act"},
		{[]string{"shop", "factory"}, "Karnataka", "2025-10", leaveFactoriesAct, "Factories Act"},
		{[]string{"contractor_site", "commercial"}, "Tamil Nadu", "2026-08", leaveSEAct, "Tamil Nadu Shops"},
		{[]string{"shop"}, "Lakshadweep", "2026-08", leaveNone, ""},
		{[]string{"contractor_site"}, "Tamil Nadu", "2026-08", leaveNone, ""},
	} {
		g := at(x.types, x.state, x.per)
		if g.Kind != x.kind || !strings.Contains(g.Law, x.inLaw) || (g.Kind == leaveNone && g.Reason == "") {
			t.Errorf("%v %s %s: %+v", x.types, x.state, x.per, g)
		}
	}
}

// Central-sphere areas follow Annexure I of the CLC orders; the finding
// names the Central Government rate and its table row.
func TestCentralMWAreasAndMessage(t *testing.T) {
	for city, want := range map[string]string{"Bengaluru": "A", "Bangalore": "A", "New Delhi": "A", "Gurugram": "A", "Mysuru": "B", "Kochi": "B", "Port Blair": "B", "Hosur": "C"} {
		if got, _ := ruleCentralArea(&workforce.Location{Name: "x", City: city}); got != want {
			t.Errorf("%s: area %s, want %s", city, got, want)
		}
	}
	if got, how := ruleCentralArea(&workforce.Location{Name: "Site"}); got != "" || !strings.Contains(how, "city not recorded") {
		t.Errorf("no city: %q %q", got, how)
	}
	for _, e := range ruleCentralMW.Entries {
		if e.BasicDaily+e.VDADaily != e.TotalDaily || e.Provenance.Status == "" {
			t.Errorf("%s: %d + %d != %d or no provenance", e.ID, e.BasicDaily, e.VDADaily, e.TotalDaily)
		}
	}
	f := rcRBase()
	rcCentral("Construction", "", "26000.00", "")(f)
	rep := eng_(t).Validate(ds(f.emps, f.months...), f.locs, nil, workforce.TierPlatinum)
	found := false
	for _, fd := range rep.Findings {
		if fd.Check == "PREM_MIN_WAGE" && fd.Field == "rate_of_wages" {
			found = true
			if !strings.Contains(fd.Message, "below the Central Government minimum 26208.00") || !strings.Contains(fd.Message, "CMW-2026-04-construction-A-skilled") {
				t.Errorf("message %q", fd.Message)
			}
		}
	}
	if !found {
		t.Error("no central minimum-wage finding")
	}
}
