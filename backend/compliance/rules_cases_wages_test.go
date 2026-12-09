// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package compliance

import (
	"fmt"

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

// rcBonusJoiner: E1 joins on 1 Oct 2024; months Oct 2024 - Mar 2025 at
// salary 17000 (capped at 7000); the bonus case sits on March 2025.
// 8.33% × 6 × 7000 = 3498.60.
func rcBonusJoiner(amount string) func(*rfx) {
	return func(f *rfx) {
		f.e(0).DOJ = "2024-10-01"
		f.l().State, f.l().MWZone = "Lakshadweep", ""
		for _, per := range []string{"2024-10", "2024-11", "2024-12", "2025-01", "2025-02", "2025-03"} {
			m := f.addMonth("E1", per)
			m.Rates = map[string]string{"basic": "15000.00", "da": "2000.00"}
			m.Earnings = map[string]string{"basic": "15000.00", "da": "2000.00", "hra": "8000.00"}
			m.RateOfWages = "17000.00"
			rcRFix(m)
			if per == "2025-03" {
				b := rcBonusOK
				b.Amount, b.NetPayable = amount, amount
				m.Bonus = &b
			}
		}
	}
}

func rcState(st string) func(*rfx) {
	return rcSetL(func(l *workforce.Location) { l.State, l.MWZone = st, "" })
}

var rcBonusNotEligible = rcBoth(rcLowSalary(0), rcBonus(0, workforce.BonusCase{AccountingYear: "2024-25", Eligible: "N"}))

var rcRcasesWages = []rcase{
	// MW-004: latest revision on file within the six-month VDA cycle
	{"MW-004", "Karnataka Aug 2026: revision 22 May 2026 on file", rcNoop, "pass"},
	{"MW-004", "Karnataka Nov 2026: 22 May 2026 is within six months", rcSetM(0, func(m *workforce.MonthRecord) { *m = rcRMonth("E1", "2026-11") }), "pass"},
	{"MW-004", "Karnataka Dec 2026: 22 May 2026 is older than six months", rcSetM(0, func(m *workforce.MonthRecord) { *m = rcRMonth("E1", "2026-12") }), "fail"},
	{"MW-004", "Telangana Dec 2026: G.O.Ms.No.6 effective 1 Jun 2026 is within six months (no false warning)", rcBoth(rcState("Telangana"), rcSetM(0, func(m *workforce.MonthRecord) { *m = rcRMonth("E1", "2026-12") })), "pass"},
	{"MW-004", "Telangana Jan 2027: 1 Jun 2026 is older than six months, no 1 Oct 2026 VDA on file", rcBoth(rcState("Telangana"), rcSetM(0, func(m *workforce.MonthRecord) { *m = rcRMonth("E1", "2027-01") })), "fail"},
	{"MW-004", "Gujarat Dec 2026: allowance revision 1 Oct 2026 on file", rcBoth(rcState("Gujarat"), rcSetM(0, func(m *workforce.MonthRecord) { *m = rcRMonth("E1", "2026-12") })), "pass"},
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

	// NFH-001: a national holiday inside the period is a paid holiday
	{"NFH-001", "15 Aug 2026 marked H", rcNoop, "pass"},
	{"NFH-001", "15 Aug 2026 marked absent", rcAtt(0, 15, "A"), "fail"},
	{"NFH-001", "joined 20 Aug 2026: 15 Aug absent is before service", rcBoth(rcAtt(0, 15, "A"), rcSetE(0, func(e *workforce.Employee) { e.DOJ = "2026-08-20" }), rcSetM(1, func(m *workforce.MonthRecord) { m.Attendance[14] = "A" }),
		rcSetE(1, func(e *workforce.Employee) { e.DOJ = "2026-08-20" })), "na"},

	// BONU-089 / folded BON-002: the 30-working-day condition
	{"BONU-089", "within the salary limit, 12 × 22 days worked, marked not eligible", rcBoth(rcBonusNotEligible, rcBonusYear("22")), "fail"},
	{"BONU-089", "within the salary limit, 12 × 2 = 24 days worked, not eligible", rcBoth(rcBonusNotEligible, rcBonusYear("2")), "pass"},
	{"BONU-089", "exactly 30 days (12 × 2.5), marked not eligible", rcBoth(rcBonusNotEligible, rcBonusYear("2.5")), "fail"},
	// ---------- PAY-007 rest day / holiday worked (2x floor) ----------
	// Normal daily rate 32000 ÷ 26 = 1230.769…; 2x one day = 2461.54.
	{"PAY-007", "no work on WO or H", rcNoop, "na"},
	{"PAY-007", "worked Sun 2 Aug (WO), no rest_day_wages column", rcIo(0, 2, "10:00-18:00"), "unchecked"},
	{"PAY-007", "worked Sun 2 Aug, paid 2461.54 (2x)", rcBoth(rcIo(0, 2, "10:00-18:00"), rcEarn(0, "rest_day_wages", "2461.54")), "pass"},
	{"PAY-007", "worked Sun 2 Aug, paid 1230.77 (1x)", rcBoth(rcIo(0, 2, "10:00-18:00"), rcEarn(0, "rest_day_wages", "1230.77")), "fail"},
	{"PAY-007", "worked 15 Aug (H), paid 1230.77 (1x)", rcBoth(rcIo(0, 15, "10:00-18:00"), rcEarn(0, "holiday_wages", "1230.77")), "fail"},
	{"PAY-007", "worked 15 Aug (H), paid 2461.54 (2x)", rcBoth(rcIo(0, 15, "10:00-18:00"), rcEarn(0, "holiday_wages", "2461.54")), "pass"},
	{"PAY-007", "company policy 2.5x, paid 2x", rcBoth(rcIo(0, 2, "10:00-18:00"), rcEarn(0, "rest_day_wages", "2461.54"),
		func(f *rfx) { f.masters.CompanyPolicy[0].RestDayPayMultiplier = "2.5" }), "fail"},
	{"PAY-007", "company policy 1.5x ignored, paid 2x", rcBoth(rcIo(0, 2, "10:00-18:00"), rcEarn(0, "rest_day_wages", "2461.54"),
		func(f *rfx) { f.masters.CompanyPolicy[0].RestDayPayMultiplier = "1.5" }), "pass"},
	{"PAY-007", "company policy 1.5x ignored, paid 1.5x", rcBoth(rcIo(0, 2, "10:00-18:00"), rcEarn(0, "rest_day_wages", "1846.16"),
		func(f *rfx) { f.masters.CompanyPolicy[0].RestDayPayMultiplier = "1.5" }), "fail"},
	{"PAY-007", "daily rate 1000, two Sundays worked, paid 4000", rcBoth(rcIo(0, 2, "10:00-18:00"), rcIo(0, 9, "10:00-18:00"), rcEarn(0, "rest_day_wages", "4000"),
		rcSetM(0, func(m *workforce.MonthRecord) { m.RateBasis, m.RateOfWages = "daily", "1000" })), "pass"},
	{"PAY-007", "piece-rated", rcBoth(rcIo(0, 2, "10:00-18:00"), rcEarn(0, "rest_day_wages", "100"),
		rcSetM(0, func(m *workforce.MonthRecord) { m.RateBasis = "piece" })), "unchecked"},
	// ---------- bonus joiner pro-rating (wages earned in the months employed) ----------
	{"BON-005", "joiner Oct 2024: 6 months, 3498.60", rcBonusJoiner("3498.60"), "pass"},
	{"BON-005", "joiner Oct 2024: paid as if 12 months, 6997.20", rcBonusJoiner("6997.20"), "fail"},
	{"BON-007", "joiner Oct 2024: 3498.60 within 8.33% × 6 × 7000", rcBonusJoiner("3498.60"), "pass"},
	{"BON-007", "joiner Oct 2024: 6997.20 above 8.33% × 6 × 7000", rcBonusJoiner("6997.20"), "fail"},
}
