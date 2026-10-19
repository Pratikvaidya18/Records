// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package compliance

import "interim-registers/workforce"

// Cases: dates, child labour, attendance and data quality.

func rcAtt(i, day int, code string) func(*rfx) {
	return rcSetM(i, func(m *workforce.MonthRecord) { m.Attendance[day-1] = code })
}
func rcIo(i, day int, v string) func(*rfx) {
	return rcSetM(i, func(m *workforce.MonthRecord) { m.InOut[day-1] = v })
}

var rcRcases2 = []rcase{
	// ---------- logical dates ----------
	{"DATE-001", "2026-08 Labour Code month", rcNoop, "pass"},
	{"DATE-001", "2025-11 transition month", rcSetM(0, func(m *workforce.MonthRecord) { *m = rcRMonth("E1", "2025-11") }), "fail"},
	{"XDOM-134", "joined before the period", rcNoop, "pass"},
	{"XDOM-134", "joined after the period end", rcSetE(0, func(e *workforce.Employee) { e.DOJ = "2026-09-01" }), "fail"},
	{"INTE-019", "DOL after DOJ", rcSetE(0, func(e *workforce.Employee) { e.DOL = "2026-08-31" }), "pass"},
	{"INTE-019", "DOL before DOJ", rcSetE(0, func(e *workforce.Employee) { e.DOL = "2019-12-31" }), "fail"},
	{"SEPA-092", "left 31 Aug, worked to 31 Aug", rcSetE(0, func(e *workforce.Employee) { e.DOL = "2026-08-31" }), "pass"},
	{"SEPA-092", "left 20 Aug, present after", rcSetE(0, func(e *workforce.Employee) { e.DOL = "2026-08-20" }), "fail"},
	{"SEPA-094", "no notice-pay recovery: n/a", rcNoop, "na"},
	{"SEPA-094", "notice-pay recovery", rcDed(0, "notice_pay", "5000.00"), "fail"},
	{"DATE-004", "joined 3 Aug, blank before", rcBoth(rcSetE(0, func(e *workforce.Employee) { e.DOJ = "2026-08-03" }), rcAtt(0, 1, ""), rcIo(0, 1, "")), "pass"},
	{"DATE-004", "joined 10 Aug, present on 3 Aug", rcSetE(0, func(e *workforce.Employee) { e.DOJ = "2026-08-10" }), "fail"},
	{"DATE-006", "DOB before DOJ", rcNoop, "pass"},
	{"DATE-006", "DOB after DOJ", rcSetE(0, func(e *workforce.Employee) { e.DOB = "2021-01-01" }), "fail"},
	{"DATE-007", "age 36", rcNoop, "pass"},
	{"DATE-007", "age exactly 80 at period end", rcSetE(0, func(e *workforce.Employee) { e.DOB = "1946-08-31" }), "pass"},
	{"DATE-007", "age 81", rcSetE(0, func(e *workforce.Employee) { e.DOB = "1945-08-01" }), "fail"},
	{"DATE-008", "paid 5 Sep", rcNoop, "pass"},
	{"DATE-008", "paid 31 Jul (before the period)", rcSetM(0, func(m *workforce.MonthRecord) { m.PaymentDate = "2026-07-31" }), "fail"},
	{"DATE-008", "paid 20 Aug without exit", rcSetM(0, func(m *workforce.MonthRecord) { m.PaymentDate = "2026-08-20" }), "fail"},
	{"DATE-009", "joined 11 Aug, payable 21", rcBoth(rcSetE(0, func(e *workforce.Employee) { e.DOJ = "2026-08-11" }), rcSetM(0, func(m *workforce.MonthRecord) { m.DaysPayable = "21" })), "pass"},
	{"DATE-009", "joined 11 Aug, payable 31", rcSetE(0, func(e *workforce.Employee) { e.DOJ = "2026-08-11" }), "fail"},
	{"DATE-010", "fine dated 10 Aug", rcSetM(0, func(m *workforce.MonthRecord) { m.Fines = []workforce.Event{{Date: "2026-08-10", Amount: "100.00"}} }), "pass"},
	{"DATE-010", "fine dated 5 Sep in the August record", rcSetM(0, func(m *workforce.MonthRecord) { m.Fines = []workforce.Event{{Date: "2026-09-05", Amount: "100.00"}} }), "fail"},
	{"DATE-011", "accident and notice same day", rcSetM(0, func(m *workforce.MonthRecord) {
		m.Accidents = []workforce.Accident{{Date: "2026-08-12", NoticeDate: "2026-08-12"}}
	}), "pass"},
	{"DATE-011", "notice before the accident", rcSetM(0, func(m *workforce.MonthRecord) {
		m.Accidents = []workforce.Accident{{Date: "2026-08-12", NoticeDate: "2026-08-10"}}
	}), "fail"},
	{"DATE-012", "proof of pregnancy before birth", rcSetM(1, func(m *workforce.MonthRecord) {
		m.Maternity = &workforce.MaternityCase{ProofPregnancyDate: "2026-05-01", ChildBirthDate: "2026-08-20"}
	}), "pass"},
	{"DATE-012", "proof of pregnancy after birth", rcSetM(1, func(m *workforce.MonthRecord) {
		m.Maternity = &workforce.MaternityCase{ProofPregnancyDate: "2026-08-25", ChildBirthDate: "2026-08-20"}
	}), "fail"},
	{"DATE-013", "leaver in month, paid", rcSetE(0, func(e *workforce.Employee) { e.DOL = "2026-08-15" }), "pass"},
	{"DATE-013", "unpaid record after leaving", rcBoth(rcSetE(0, func(e *workforce.Employee) { e.DOL = "2026-07-15" }), rcSetM(0, func(m *workforce.MonthRecord) {
		m.Earnings = map[string]string{"basic": "0"}
		m.Deductions = map[string]string{}
		m.DaysWorked = "0"
		rcRFix(m)
	})), "fail"},
	{"DATE-014", "AY 2025-26 bonus paid Aug 2026", rcSetM(0, func(m *workforce.MonthRecord) {
		m.Bonus = &workforce.BonusCase{AccountingYear: "2025-26", PaymentDate: "2026-08-20"}
	}), "pass"},
	{"DATE-014", "AY 2026-27 bonus paid Aug 2025", rcSetM(0, func(m *workforce.MonthRecord) {
		m.Bonus = &workforce.BonusCase{AccountingYear: "2026-27", PaymentDate: "2025-08-20"}
	}), "fail"},
	{"DATE-015", "recruited before displacement and joining", rcSetE(0, func(e *workforce.Employee) { e.RecruitmentDate, e.DisplacementDate = "2019-12-01", "2019-12-10" }), "pass"},
	{"DATE-015", "displaced before recruitment", rcSetE(0, func(e *workforce.Employee) { e.RecruitmentDate, e.DisplacementDate = "2019-12-10", "2019-12-01" }), "fail"},

	// ---------- child and adolescent ----------
	{"INTE-020", "age 30 at joining", rcNoop, "pass"},
	{"INTE-020", "age exactly 15 at joining", rcSetE(0, func(e *workforce.Employee) { e.DOB = "2005-01-01" }), "pass"},
	{"INTE-020", "age 14 at joining", rcSetE(0, func(e *workforce.Employee) { e.DOB = "2005-01-02" }), "fail"},
	{"CHILD-001", "age exactly 14 at joining", rcSetE(0, func(e *workforce.Employee) { e.DOB = "2006-01-01" }), "pass"},
	{"CHILD-001", "age 13 at joining", rcSetE(0, func(e *workforce.Employee) { e.DOB = "2006-01-02" }), "fail"},
	{"CHILD-002", "adult: n/a", rcNoop, "na"},
	{"CHILD-002", "age 17 in Aug 2026", rcSetE(0, func(e *workforce.Employee) { e.DOB = "2009-01-01"; e.DOJ = "2025-01-01" }), "fail"},
	{"CHILD-002", "turned exactly 18 on 1 Aug: adult", rcSetE(0, func(e *workforce.Employee) { e.DOB = "2008-08-01"; e.DOJ = "2025-01-01" }), "na"},
	{"CHILD-003", "adolescent, no OT", rcSetE(0, func(e *workforce.Employee) { e.DOB = "2009-01-01"; e.DOJ = "2025-01-01" }), "pass"},
	{"CHILD-003", "adolescent with OT", rcBoth(rcSetE(0, func(e *workforce.Employee) { e.DOB = "2009-01-01"; e.DOJ = "2025-01-01" }), rcSetM(0, func(m *workforce.MonthRecord) { m.OTHours = "2" })), "fail"},
	{"CHILD-004", "adolescent 09:30-14:30", rcBoth(rcSetE(0, func(e *workforce.Employee) { e.DOB = "2009-01-01"; e.DOJ = "2025-01-01" }), rcSetM(0, func(m *workforce.MonthRecord) {
		for d := range m.InOut {
			if m.InOut[d] != "" {
				m.InOut[d] = "09:30-14:30"
			}
		}
	})), "pass"},
	{"CHILD-004", "adolescent until 20:00", rcBoth(rcSetE(0, func(e *workforce.Employee) { e.DOB = "2009-01-01"; e.DOJ = "2025-01-01" }), rcIo(0, 3, "14:00-20:00")), "fail"},
	{"CHILD-005", "adolescent 6 h exactly", rcBoth(rcSetE(0, func(e *workforce.Employee) { e.DOB = "2009-01-01"; e.DOJ = "2025-01-01" }), rcSetM(0, func(m *workforce.MonthRecord) {
		for d := range m.InOut {
			if m.InOut[d] != "" {
				m.InOut[d] = "09:00-15:00"
			}
		}
	})), "pass"},
	{"CHILD-005", "adolescent 9 h", rcSetE(0, func(e *workforce.Employee) { e.DOB = "2009-01-01"; e.DOJ = "2025-01-01" }), "fail"},

	// ---------- attendance and time ----------
	{"PAYR-029", "31 days in August", rcNoop, "pass"},
	{"PAYR-029", "32 days payable", rcSetM(0, func(m *workforce.MonthRecord) { m.DaysPayable = "32" }), "fail"},
	{"ATT-002", "25 P = 25 worked", rcNoop, "pass"},
	{"ATT-002", "26 worked vs 25 P", rcSetM(0, func(m *workforce.MonthRecord) { m.DaysWorked = "26" }), "fail"},
	{"PAYR-030", "LOP 2", rcSetM(0, func(m *workforce.MonthRecord) { m.LeaveDays = map[string]string{"LOP": "2"}; m.DaysPayable = "29" }), "pass"},
	{"PAYR-030", "LOP 32", rcSetM(0, func(m *workforce.MonthRecord) { m.LeaveDays = map[string]string{"LOP": "32"} }), "fail"},
	{"PAYR-031", "29 payable + 2 LOP = 31", rcSetM(0, func(m *workforce.MonthRecord) { m.LeaveDays = map[string]string{"LOP": "2"}; m.DaysPayable = "29" }), "pass"},
	{"PAYR-031", "31 payable + 2 LOP", rcSetM(0, func(m *workforce.MonthRecord) { m.LeaveDays = map[string]string{"LOP": "2"} }), "fail"},
	{"ATTE-048", "attendance supplied", rcNoop, "pass"},
	{"ATTE-048", "attendance blank", rcSetM(0, func(m *workforce.MonthRecord) { m.Attendance = nil }), "fail"},
	{"ATTE-049", "25 + 5 + 1 = 31", rcNoop, "pass"},
	{"ATTE-049", "off by exactly 1 is tolerated", rcSetM(0, func(m *workforce.MonthRecord) { m.DaysPayable = "30" }), "pass"},
	{"ATTE-049", "off by 2", rcSetM(0, func(m *workforce.MonthRecord) { m.DaysPayable = "29" }), "fail"},
	{"ATTE-050", "5 weekly offs", rcNoop, "pass"},
	{"ATTE-050", "no weekly off, 30 worked", rcSetM(0, func(m *workforce.MonthRecord) { m.WeeklyOffs, m.DaysWorked = "0", "30" }), "fail"},
	{"ATTE-051", "15 Aug recorded as H", rcNoop, "pass"},
	{"ATTE-051", "no holiday in August", rcBoth(rcAtt(0, 15, "P"), rcSetM(0, func(m *workforce.MonthRecord) { m.Holidays = "0"; m.DaysWorked = "26" })), "fail"},
	{"ATTE-052", "OT 10 h over 25 days", rcSetM(0, func(m *workforce.MonthRecord) { m.OTHours = "10" }), "pass"},
	{"ATTE-052", "OT 101 h over 25 days (> 4 h/day)", rcSetM(0, func(m *workforce.MonthRecord) { m.OTHours = "101" }), "fail"},
	{"ATTE-053", "allowance with shift", rcEarn(0, "night_shift_allowance", "500.00"), "pass"},
	{"ATTE-053", "allowance without shift", rcBoth(rcEarn(0, "night_shift_allowance", "500.00"), rcSetM(0, func(m *workforce.MonthRecord) { m.Shift = "" })), "fail"},
	{"STAT-108", "shop 9 h span", rcNoop, "pass"},
	{"STAT-108", "shop exactly 10.5 h", rcIo(0, 3, "08:00-18:30"), "pass"},
	{"STAT-108", "shop 11 h span", rcIo(0, 3, "08:00-19:00"), "fail"},
	{"STAT-108", "factory 9.5 h span", rcBoth(rcToFactory, rcIo(0, 3, "08:00-17:30")), "fail"},
	{"ATT-003", "WO 5", rcNoop, "pass"},
	{"ATT-003", "WO 4", rcSetM(0, func(m *workforce.MonthRecord) { m.WeeklyOffs = "4" }), "fail"},
	{"ATT-004", "H 1", rcNoop, "pass"},
	{"ATT-004", "H 2", rcSetM(0, func(m *workforce.MonthRecord) { m.Holidays = "2" }), "fail"},
	{"ATT-005", "no absences", rcNoop, "pass"},
	{"ATT-005", "2 A but 31 payable", rcBoth(rcAtt(0, 3, "A"), rcAtt(0, 4, "A"), rcIo(0, 3, ""), rcIo(0, 4, ""), rcSetM(0, func(m *workforce.MonthRecord) { m.DaysWorked = "23" })), "fail"},
	{"ATT-006", "times only on P days", rcNoop, "pass"},
	{"ATT-006", "time on an absent day", rcAtt(0, 3, "A"), "fail"},
	{"ATT-007", "09:30-18:30", rcNoop, "pass"},
	{"ATT-007", "overnight 22:00-06:00", rcIo(0, 3, "22:00-06:00"), "pass"},
	{"ATT-007", "25:00-26:00", rcIo(0, 3, "25:00-26:00"), "fail"},
	{"ATT-008", "Sundays off", rcNoop, "pass"},
	{"ATT-008", "worked Sunday 9 Aug: 13 days in a row", rcBoth(rcAtt(0, 9, "P"), rcSetM(0, func(m *workforce.MonthRecord) { m.WeeklyOffs, m.DaysWorked = "4", "26"; m.InOut[8] = "09:30-18:30" })), "fail"},
	{"ATT-010", "factory normal 8 h (OSH Code)", rcBoth(rcToFactory, rcSetM(0, func(m *workforce.MonthRecord) { m.NormalHours = "8" })), "pass"},
	{"ATT-010", "factory normal 9 h in Aug 2026 (OSH 8 h)", rcBoth(rcToFactory, rcSetM(0, func(m *workforce.MonthRecord) { m.NormalHours = "9" })), "fail"},
	{"ATT-010", "factory normal 9 h in Oct 2025 (Factories Act 9 h)", rcBoth(rcToFactory, rcSetM(0, func(m *workforce.MonthRecord) { *m = rcRMonth("E1", "2025-10"); m.NormalHours = "9" })), "pass"},
	{"ATT-011", "8 h × 6 days = 48", rcBoth(rcToFactory, rcSetM(0, func(m *workforce.MonthRecord) { m.NormalHours = "8" })), "pass"},
	{"ATT-011", "8 h × 7 days = 56", rcBoth(rcToFactory, rcSetM(0, func(m *workforce.MonthRecord) { m.NormalHours = "8"; m.Attendance[8] = "P" })), "fail"},
	{"ATT-012", "split 08:00-12:30;13:00-17:00 (Oct 2025)", rcBoth(rcToFactory, rcSetM(0, func(m *workforce.MonthRecord) {
		*m = rcRMonth("E1", "2025-10")
		for d := range m.InOut {
			if m.InOut[d] != "" {
				m.InOut[d] = "08:00-12:30;13:00-17:00"
			}
		}
	})), "pass"},
	{"ATT-012", "5.5 h without a rest (Oct 2025)", rcBoth(rcToFactory, rcSetM(0, func(m *workforce.MonthRecord) {
		*m = rcRMonth("E1", "2025-10")
		for d := range m.InOut {
			if m.InOut[d] != "" {
				m.InOut[d] = "08:00-13:30;13:45-17:00"
			}
		}
	})), "fail"},
	{"ATT-013", "no time on WO", rcNoop, "pass"},
	{"ATT-013", "time on Sunday 2 Aug (WO)", rcIo(0, 2, "10:00-14:00"), "fail"},
	{"ATT-014", "15 Aug off", rcNoop, "pass"},
	{"ATT-014", "worked 15 Aug", rcBoth(rcAtt(0, 15, "P"), rcSetM(0, func(m *workforce.MonthRecord) { m.Holidays, m.DaysWorked = "0", "26" })), "fail"},
	{"ATT-015", "HD 09:30-13:30", rcBoth(rcAtt(0, 3, "HD"), rcIo(0, 3, "09:30-13:30"), rcSetM(0, func(m *workforce.MonthRecord) { m.DaysWorked = "24.5" })), "pass"},
	{"ATT-015", "HD with 9 h", rcBoth(rcAtt(0, 3, "HD"), rcSetM(0, func(m *workforce.MonthRecord) { m.DaysWorked = "24.5" })), "fail"},

	// ---------- data quality ----------
	{"DQ-001", "plain decimals", rcNoop, "pass"},
	{"DQ-001", "1,000 in basic", rcSetM(0, func(m *workforce.MonthRecord) { m.Earnings["basic"] = "30,000" }), "fail"},
	{"DQ-002", "one row each", rcNoop, "pass"},
	{"DQ-002", "duplicate row", func(f *rfx) { f.months = append(f.months, f.months[0]) }, "fail"},
	{"REGI-098", "all supplied", rcNoop, "pass"},
	{"REGI-098", "net blank", rcSetM(0, func(m *workforce.MonthRecord) { m.NetPaid = "" }), "fail"},
	{"DQ-004", "no negatives", rcNoop, "pass"},
	{"DQ-004", "negative HRA", rcEarn(0, "hra", "-1.00"), "fail"},
	{"DQ-005", "2 decimals", rcNoop, "pass"},
	{"DQ-005", "3 decimals", rcSetM(0, func(m *workforce.MonthRecord) { m.Earnings["hra"] = "8000.005"; rcRFix(m) }), "fail"},
	{"DQ-006", "whole days", rcNoop, "pass"},
	{"DQ-006", "days worked 24.3", rcSetM(0, func(m *workforce.MonthRecord) { m.DaysWorked = "24.3" }), "fail"},
	{"DQ-007", "known keys", rcNoop, "pass"},
	{"DQ-007", "unknown earning key", rcEarn(0, "mystery", "10.00"), "fail"},
	{"DQ-008", "known codes", rcNoop, "pass"},
	{"DQ-008", "code X", rcAtt(0, 3, "X"), "fail"},
	{"DQ-009", "valid enums", rcNoop, "pass"},
	{"DQ-009", "rate basis hourly", rcSetM(0, func(m *workforce.MonthRecord) { m.RateBasis = "hourly" }), "fail"},
	{"DQ-010", "valid dates", rcNoop, "pass"},
	{"DQ-010", "payment date 2026-09-31", rcSetM(0, func(m *workforce.MonthRecord) { m.PaymentDate = "2026-09-31" }), "fail"},
	{"DQ-011", "valid IP and IFSC", rcNoop, "pass"},
	{"DQ-011", "IFSC wrong", rcSetE(0, func(e *workforce.Employee) { e.BankIFSC = "SYN000001" }), "fail"},
	{"DQ-012", "masked Aadhaar", rcNoop, "pass"},
	{"DQ-012", "full Aadhaar stored", rcSetE(0, func(e *workforce.Employee) { e.AadhaarMasked = "1234 5678 9012" }), "fail"},
	{"DQ-013", "period declared", func(f *rfx) { f.periods = []string{"2026-08"} }, "pass"},
	{"DQ-013", "period not declared", func(f *rfx) { f.periods, f.scope = []string{"2026-07"}, []string{"2026-08"} }, "fail"},
	{"DQ-014", "OT rate plain", rcSetM(0, func(m *workforce.MonthRecord) { m.OTRate = "250.00" }), "pass"},
	{"DQ-014", "OT rate with Rs", rcSetM(0, func(m *workforce.MonthRecord) { m.OTRate = "Rs 250" }), "fail"},
	{"MAPP-021", "template upload", rcNoop, "pass"},
	{"MAPP-021", "unknown origin", func(f *rfx) { f.origin = "scan" }, "fail"},
	{"MAPP-023", "records loaded", rcNoop, "pass"},
	{"MAPP-023", "no records", func(f *rfx) { f.months = nil }, "fail"},
}
