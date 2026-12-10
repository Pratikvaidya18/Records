// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package compliance

import "interim-registers/workforce"

// Cases: bonus, gratuity, maternity, overtime, women's night work, Code on
// Wages, contract labour, migrants, registers, reconciliation, anomalies and
// equal remuneration.

func rcBonus(i int, b workforce.BonusCase) func(*rfx) {
	return rcSetM(i, func(m *workforce.MonthRecord) { bb := b; m.Bonus = &bb })
}

// lowSalary: basic 15000 + DA 2000 = salary 17000 (≤ 21000 bonus limit).
func rcLowSalary(i int) func(*rfx) {
	return rcSetM(i, func(m *workforce.MonthRecord) {
		m.Rates = map[string]string{"basic": "15000.00", "da": "2000.00"}
		m.Earnings = map[string]string{"basic": "15000.00", "da": "2000.00", "hra": "8000.00"}
		m.RateOfWages = "17000.00"
		rcRFix(m)
	})
}

func rcLeaver(i int, doj, dol string) func(*rfx) {
	return rcSetE(i, func(e *workforce.Employee) { e.DOJ, e.DOL, e.TerminationReason = doj, dol, "Resigned" })
}

func rcMaternity(mc workforce.MaternityCase) func(*rfx) {
	return rcSetM(1, func(m *workforce.MonthRecord) { x := mc; m.Maternity = &x })
}

var rcBonusOK = workforce.BonusCase{AccountingYear: "2024-25", Eligible: "Y", Percentage: "8.33", Amount: "6997.20", PujaInterimPaid: "0", NetPayable: "6997.20", PaymentDate: "2025-10-15"}

var rcRcases4 = []rcase{
	// ---------- bonus (AY 2024-25: Payment of Bonus Act) ----------
	{"BON-001", "eligible at salary 17000", rcBoth(rcLowSalary(0), rcBonus(0, rcBonusOK)), "pass"},
	{"BON-001", "eligible at salary 32000", rcBonus(0, rcBonusOK), "fail"},
	{"BONU-089", "eligible and paid", rcBoth(rcLowSalary(0), rcBonus(0, rcBonusOK)), "pass"},
	{"BONU-089", "salary exactly 21000 marked not eligible, days worked not supplied", rcBoth(rcSetM(0, func(m *workforce.MonthRecord) { m.Rates = map[string]string{"basic": "21000.00"} }), rcBonus(0, workforce.BonusCase{AccountingYear: "2024-25", Eligible: "N"})), "unchecked"},
	{"BONU-089", "salary 21000.01 not eligible", rcBoth(rcSetM(0, func(m *workforce.MonthRecord) { m.Rates = map[string]string{"basic": "21000.01"} }), rcBonus(0, workforce.BonusCase{AccountingYear: "2024-25", Eligible: "N"})), "pass"},
	{"BON-003", "8.33%", rcBoth(rcLowSalary(0), rcBonus(0, rcBonusOK)), "pass"},
	{"BON-003", "8%", rcBoth(rcLowSalary(0), rcBonus(0, workforce.BonusCase{AccountingYear: "2024-25", Eligible: "Y", Percentage: "8", Amount: "6720", PaymentDate: "2025-10-15"})), "fail"},
	{"BON-004", "20%", rcBoth(rcLowSalary(0), rcBonus(0, workforce.BonusCase{AccountingYear: "2024-25", Eligible: "Y", Percentage: "20", Amount: "16800", PaymentDate: "2025-10-15"})), "pass"},
	{"BON-004", "21%", rcBoth(rcLowSalary(0), rcBonus(0, workforce.BonusCase{AccountingYear: "2024-25", Eligible: "Y", Percentage: "21", Amount: "17640", PaymentDate: "2025-10-15"})), "fail"},
	{"BON-005", "12 months: 8.33% × 12 × 7000 = 6997.20", func(f *rfx) {
		f.months = nil
		for _, p := range []string{"2024-04", "2024-05", "2024-06", "2024-07", "2024-08", "2024-09", "2024-10", "2024-11", "2024-12", "2025-01", "2025-02", "2025-03"} {
			f.addMonth("E1", p)
		}
		m := f.addMonth("E1", "2025-10")
		b := rcBonusOK
		m.Bonus = &b
	}, "pass"},
	{"BON-005", "12 months, bonus 6000", func(f *rfx) {
		f.months = nil
		for _, p := range []string{"2024-04", "2024-05", "2024-06", "2024-07", "2024-08", "2024-09", "2024-10", "2024-11", "2024-12", "2025-01", "2025-02", "2025-03"} {
			f.addMonth("E1", p)
		}
		m := f.addMonth("E1", "2025-10")
		b := rcBonusOK
		b.Amount = "6000.00"
		m.Bonus = &b
	}, "fail"},
	{"BON-006", "AY 2024-25 paid 30 Nov 2025", rcBoth(rcLowSalary(0), rcBonus(0, func() workforce.BonusCase { b := rcBonusOK; b.PaymentDate = "2025-11-30"; return b }())), "pass"},
	{"BON-006", "AY 2024-25 paid 1 Dec 2025", rcBoth(rcLowSalary(0), rcBonus(0, func() workforce.BonusCase { b := rcBonusOK; b.PaymentDate = "2025-12-01"; return b }())), "fail"},
	{"BON-007", "6997.20 within 8.33% × 12 × ceiling", rcBoth(rcLowSalary(0), rcBonus(0, rcBonusOK)), "pass"},
	// Lakshadweep has no minimum-wage table, so the calculation ceiling is ₹7,000:
	// 8.33% × 12 × 7000 = 6997.20; 16993.20 is 8.33% of the uncapped 17000.
	{"BON-007", "8.33% on uncapped 17000: 16993.20", rcBoth(rcSetL(func(l *workforce.Location) { l.State, l.MWZone = "Lakshadweep", "" }), rcLowSalary(0), rcBonus(0, func() workforce.BonusCase { b := rcBonusOK; b.Amount, b.NetPayable = "16993.20", "16993.20"; return b }())), "fail"},
	{"BON-008", "bonus 6997.20", rcBoth(rcLowSalary(0), rcBonus(0, rcBonusOK)), "pass"},
	{"BON-008", "bonus 99", rcBoth(rcLowSalary(0), rcBonus(0, func() workforce.BonusCase { b := rcBonusOK; b.Amount, b.NetPayable = "99.00", "99.00"; return b }())), "fail"},
	{"BONU-088", "no monthly bonus", rcNoop, "pass"},
	{"BONU-088", "both employees get a monthly bonus", rcBoth(rcEarn(0, "bonus", "1000.00"), rcEarn(1, "bonus", "1000.00")), "fail"},
	{"RETN-144", "eligible with payment date", rcBoth(rcLowSalary(0), rcBonus(0, rcBonusOK)), "pass"},
	{"RETN-144", "eligible without payment date", rcBoth(rcLowSalary(0), rcBonus(0, func() workforce.BonusCase { b := rcBonusOK; b.PaymentDate = ""; return b }())), "fail"},

	// ---------- gratuity ----------
	{"GRAT-001", "3 years: not due", rcLeaver(0, "2023-08-01", "2026-08-15"), "pass"},
	{"GRAT-001", "exactly 5 years, paid", rcBoth(rcLeaver(0, "2021-08-15", "2026-08-15"), rcEarn(0, "gratuity", "92308.00")), "pass"},
	{"GRAT-001", "exactly 5 years, not paid", rcLeaver(0, "2021-08-15", "2026-08-15"), "fail"},
	{"GRAT-002", "4 years 100 days: no flag", rcLeaver(0, "2022-05-07", "2026-08-15"), "pass"},
	{"GRAT-003", "fixed term 1 year, paid", rcBoth(rcLeaver(0, "2025-08-01", "2026-08-15"), rcSetE(0, func(e *workforce.Employee) { e.Nature = "fixed_term" }), rcEarn(0, "gratuity", "18462.00")), "pass"},
	{"GRAT-003", "fixed term 1 year, unpaid", rcBoth(rcLeaver(0, "2025-08-01", "2026-08-15"), rcSetE(0, func(e *workforce.Employee) { e.Nature = "fixed_term" })), "fail"},
	{"GRAT-004", "15/26 × 32000 × 5 = 92307.69", rcBoth(rcLeaver(0, "2021-08-15", "2026-08-15"), rcEarn(0, "gratuity", "92307.69")), "pass"},
	{"GRAT-004", "90000 < 92307.69", rcBoth(rcLeaver(0, "2021-08-15", "2026-08-15"), rcEarn(0, "gratuity", "90000.00")), "fail"},
	{"GRAT-005", "Oct 2025: 2000000 exactly", rcBoth(rcSetM(0, func(m *workforce.MonthRecord) { *m = rcRMonth("E1", "2025-10") }), rcEarn(0, "gratuity", "2000000.00")), "pass"},
	{"GRAT-005", "Oct 2025: 2000000.01", rcBoth(rcSetM(0, func(m *workforce.MonthRecord) { *m = rcRMonth("E1", "2025-10") }), rcEarn(0, "gratuity", "2000000.01")), "fail"},
	{"GRAT-006", "left 15 Aug, paid 5 Sep", rcBoth(rcLeaver(0, "2021-08-15", "2026-08-15"), rcEarn(0, "gratuity", "92308.00")), "pass"},
	{"GRAT-006", "left 1 Aug, paid 5 Sep (35 days)", rcBoth(rcLeaver(0, "2021-08-01", "2026-08-01"), rcEarn(0, "gratuity", "92308.00")), "fail"},
	{"RETN-149", "leaver under 5 years: no qualifying event", rcLeaver(0, "2023-08-01", "2026-08-15"), "pass"},
	{"RETN-149", "qualifying leaver: forms not captured", rcLeaver(0, "2021-08-15", "2026-08-15"), "unchecked"},

	// ---------- maternity (E2 is the woman employee) ----------
	{"MAT-001", "woman", rcMaternity(workforce.MaternityCase{NoticeDate: "2026-08-01", Nominee: "N", DaysEmployed: "200"}), "pass"},
	{"MAT-001", "maternity entry for a man", rcSetM(0, func(m *workforce.MonthRecord) { m.Maternity = &workforce.MaternityCase{DaysEmployed: "200"} }), "fail"},
	{"MAT-002", "exactly 80 days", rcMaternity(workforce.MaternityCase{DaysEmployed: "80"}), "pass"},
	{"MAT-002", "79 days", rcMaternity(workforce.MaternityCase{DaysEmployed: "79"}), "fail"},
	{"MAT-003", "medical bonus 3500", rcMaternity(workforce.MaternityCase{BonusAmount: "3500.00", BonusDate: "2026-08-10"}), "pass"},
	{"MAT-003", "medical bonus 1000", rcMaternity(workforce.MaternityCase{BonusAmount: "1000.00", BonusDate: "2026-08-10"}), "fail"},
	{"MAT-004", "no discharge", rcMaternity(workforce.MaternityCase{ChildBirthDate: "2026-08-20"}), "pass"},
	{"MAT-004", "discharged a week after the birth", rcMaternity(workforce.MaternityCase{ChildBirthDate: "2026-08-20", DischargeDate: "2026-08-27"}), "fail"},
	{"MAT-005", "paid 2 days after proof", rcMaternity(workforce.MaternityCase{ChildBirthDate: "2026-08-20", ProofDeliveryDate: "2026-08-21", SubsequentDate: "2026-08-23"}), "pass"},
	{"MAT-005", "paid 3 days after proof", rcMaternity(workforce.MaternityCase{ChildBirthDate: "2026-08-20", ProofDeliveryDate: "2026-08-21", SubsequentDate: "2026-08-24"}), "fail"},
	{"MAT-006", "advance before birth", rcMaternity(workforce.MaternityCase{ChildBirthDate: "2026-08-20", AdvanceDate: "2026-07-01"}), "pass"},
	{"MAT-006", "advance after birth", rcMaternity(workforce.MaternityCase{ChildBirthDate: "2026-08-20", AdvanceDate: "2026-08-25"}), "fail"},
	{"MAT-007", "ML in August, birth 20 Aug", rcBoth(rcMaternity(workforce.MaternityCase{ChildBirthDate: "2026-08-20"}), rcSetM(1, func(m *workforce.MonthRecord) { m.LeaveDays = map[string]string{"ML": "12"} })), "pass"},
	{"MAT-007", "ML in August, birth 30 Nov", rcBoth(rcMaternity(workforce.MaternityCase{ChildBirthDate: "2026-11-30"}), rcSetM(1, func(m *workforce.MonthRecord) { m.LeaveDays = map[string]string{"ML": "12"} })), "fail"},
	{"MAT-008", "ML 31 days", rcSetM(1, func(m *workforce.MonthRecord) { m.LeaveDays = map[string]string{"ML": "31"} }), "pass"},
	{"MAT-008", "ML 183 days in scope", func(f *rfx) {
		for _, p := range []string{"2026-02", "2026-03", "2026-04", "2026-05", "2026-06", "2026-07"} {
			f.addMonth("E2", p).LeaveDays = map[string]string{"ML": "26"}
		}
		f.m(1).LeaveDays = map[string]string{"ML": "27"}
	}, "fail"},
	{"MAT-009", "small establishment: n/a", rcNoop, "na"},
	{"MAT-010", "benefit with ML", rcBoth(rcEarn(1, "maternity_benefit", "20000.00"), rcSetM(1, func(m *workforce.MonthRecord) { m.LeaveDays = map[string]string{"ML": "15"} })), "pass"},
	{"MAT-010", "benefit without any maternity record", rcEarn(1, "maternity_benefit", "20000.00"), "fail"},
	{"REG-010", "maternity particulars complete", rcMaternity(workforce.MaternityCase{NoticeDate: "2026-08-01", Nominee: "N", DaysEmployed: "200"}), "pass"},
	{"REG-010", "nominee missing", rcMaternity(workforce.MaternityCase{NoticeDate: "2026-08-01", DaysEmployed: "200"}), "fail"},

	// ---------- overtime ----------
	{"OVER-091", "Oct 2025 (pre-Code) 4 h: hourly 32000/31/8 = 129.03; × 2 × 4 = 1032.26", rcSetM(0, func(m *workforce.MonthRecord) {
		*m = rcRMonth("E1", "2025-10")
		m.OTHours = "4"
		m.Earnings["ot_wages"] = "1032.26"
		rcRFix(m)
	}), "pass"},
	// Aug 2026: OSH&WC (Central) Rules 2026 r.69(3), daily = 32000/26 = 1230.77; hourly 153.85; × 2 × 4 = 1230.77.
	{"OVER-091", "Aug 2026 4 h on the 1/26 basis = 1230.77", rcSetM(0, func(m *workforce.MonthRecord) { m.OTHours = "4"; m.Earnings["ot_wages"] = "1230.77"; rcRFix(m) }), "pass"},
	{"OVER-091", "Aug 2026 4 h paid 1032.26 (days-payable basis, below 1/26 basis)", rcSetM(0, func(m *workforce.MonthRecord) { m.OTHours = "4"; m.Earnings["ot_wages"] = "1032.26"; rcRFix(m) }), "fail"},
	{"OVER-091", "OT paid at single rate 516.13", rcSetM(0, func(m *workforce.MonthRecord) { m.OTHours = "4"; m.Earnings["ot_wages"] = "516.13"; rcRFix(m) }), "fail"},
	{"OVER-090", "hours and amount", rcSetM(0, func(m *workforce.MonthRecord) { m.OTHours = "4"; m.Earnings["ot_wages"] = "1032.26"; rcRFix(m) }), "pass"},
	{"OVER-090", "hours without amount", rcSetM(0, func(m *workforce.MonthRecord) { m.OTHours = "4" }), "fail"},
	{"STAT-109", "factory exactly 75 h in Q3 2026 (owner limit)", rcBoth(rcToFactory, rcTwoMonths, rcSetM(0, func(m *workforce.MonthRecord) { m.OTHours = "40" }), rcSetM(2, func(m *workforce.MonthRecord) { m.OTHours = "35" })), "pass"},
	{"STAT-109", "factory 60 h in Oct 2025: above s.64 50 h, within owner 75 h", rcBoth(rcToFactory, rcSetM(0, func(m *workforce.MonthRecord) { *m = rcRMonth("E1", "2025-10"); m.OTHours = "60" })), "fail"},
	{"STAT-109", "factory 50 h in Q3", rcBoth(rcToFactory, rcTwoMonths, rcSetM(0, func(m *workforce.MonthRecord) { m.OTHours = "25" }), rcSetM(2, func(m *workforce.MonthRecord) { m.OTHours = "25" })), "pass"},
	{"STAT-109", "factory 144 h in Q3 2026: within Central 144 h, above owner 75 h (warning)", rcBoth(rcToFactory, rcTwoMonths, rcSetM(0, func(m *workforce.MonthRecord) { m.OTHours = "72" }), rcSetM(2, func(m *workforce.MonthRecord) { m.OTHours = "72" })), "fail"},
	{"STAT-109", "factory 145 h in Q3 2026", rcBoth(rcToFactory, rcTwoMonths, rcSetM(0, func(m *workforce.MonthRecord) { m.OTHours = "72" }), rcSetM(2, func(m *workforce.MonthRecord) { m.OTHours = "73" })), "fail"},
	{"OT-007", "per-day 2, 1.5 and 0.1 h", rcSetM(0, func(m *workforce.MonthRecord) { m.OTHours, m.OTDates, m.OTExtent = "3.6", "03, 04, 05", "2, 1.5, 0.1" }), "pass"},
	{"OT-007", "per-day 0.25 h (15 min counts as 0.5)", rcSetM(0, func(m *workforce.MonthRecord) { m.OTHours, m.OTDates, m.OTExtent = "2.25", "03, 04", "2, 0.25" }), "fail"},
	{"OT-007", "1.75 h on each date (45 min counts as 1 h)", rcSetM(0, func(m *workforce.MonthRecord) {
		m.OTHours, m.OTDates, m.OTExtent = "3.5", "03, 04", "1.75 h on each date"
	}), "fail"},
	{"OT-007", "Oct 2025 (pre-Code) 0.25 h", rcSetM(0, func(m *workforce.MonthRecord) {
		*m = rcRMonth("E1", "2025-10")
		m.OTHours, m.OTDates, m.OTExtent = "0.25", "03", "0.25"
	}), "na"},
	{"STAT-109", "factory 76 h in Q3", rcBoth(rcToFactory, rcTwoMonths, rcSetM(0, func(m *workforce.MonthRecord) { m.OTHours = "40" }), rcSetM(2, func(m *workforce.MonthRecord) { m.OTHours = "36" })), "fail"},
	{"OT-004", "no OT: n/a", rcNoop, "na"},
	{"OT-005", "OT on present days", rcSetM(0, func(m *workforce.MonthRecord) { m.OTDates = "03, 04" }), "pass"},
	{"OT-005", "OT on Sunday 2 Aug (WO)", rcSetM(0, func(m *workforce.MonthRecord) { m.OTDates = "02" }), "fail"},
	{"OT-006", "2 h on each of 2 dates = 4", rcSetM(0, func(m *workforce.MonthRecord) { m.OTHours, m.OTDates, m.OTExtent = "4", "03, 04", "2 h on each date" }), "pass"},
	{"OT-006", "2, 2 = 4 but 6 recorded", rcSetM(0, func(m *workforce.MonthRecord) { m.OTHours, m.OTDates, m.OTExtent = "6", "03, 04", "2, 2" }), "fail"},
	{"REG-005", "OT particulars complete", rcSetM(0, func(m *workforce.MonthRecord) {
		m.OTHours, m.OTDates, m.OTExtent, m.OTRate, m.OTPaymentDate = "4", "03, 04", "2, 2", "258.07", "2026-09-05"
		m.Earnings["ot_wages"] = "1032.26"
		rcRFix(m)
	}), "pass"},
	{"REG-005", "OT without dates", rcSetM(0, func(m *workforce.MonthRecord) { m.OTHours = "4"; m.Earnings["ot_wages"] = "1032.26"; rcRFix(m) }), "fail"},

	// ---------- women and night work ----------
	{"STAT-110", "woman 09:30-18:30", rcNoop, "pass"},
	{"STAT-110", "woman until 21:00 (OSH Code: consent)", rcIo(1, 3, "13:00-21:00"), "fail"},
	{"STAT-110", "woman on night shift in an Oct 2025 factory", rcBoth(rcToFactory, rcSetM(1, func(m *workforce.MonthRecord) { *m = rcRMonth("E2", "2025-10"); m.Shift = "Night" })), "fail"},

	// ---------- Code on Wages ----------
	{"PLAT_WAGE_DEFINITION", "", rcNoop, ""}, // placeholder removed below
	{"COW-001", "HRA 8000 of 40000: within 50%", rcNoop, "pass"},
	{"COW-001", "HRA 30000 of 40000", rcSetM(0, func(m *workforce.MonthRecord) {
		m.Earnings = map[string]string{"basic": "10000.00", "hra": "30000.00"}
		m.Deductions["pf"] = "1200.00"
		rcRFix(m)
	}), "fail"},
	{"COW-002", "PF on deemed wages (min(20000, 15000) × 12% = 1800)", rcSetM(0, func(m *workforce.MonthRecord) {
		m.Earnings = map[string]string{"basic": "10000.00", "da": "0.00", "hra": "30000.00"}
		m.Deductions["pf"] = "1800.00"
		rcRFix(m)
	}), "pass"},
	{"COW-002", "PF on basic only 1200", rcSetM(0, func(m *workforce.MonthRecord) {
		m.Earnings = map[string]string{"basic": "10000.00", "da": "0.00", "hra": "30000.00"}
		m.Deductions["pf"] = "1200.00"
		rcRFix(m)
	}), "fail"},
	{"COW-003", "only standard components", rcNoop, "na"},
	{"COMP-036", "basic in the master", rcNoop, "pass"},
	{"COMP-036", "no master", func(f *rfx) { f.masters.ComponentMapping = nil }, "fail"},
	{"COMP-037", "da in the master", rcNoop, "pass"},
	{"COMP-037", "da missing from the master", func(f *rfx) { f.masters.ComponentMapping = f.masters.ComponentMapping[:1] }, "fail"},
	{"COMP-038", "hra in the master", rcNoop, "pass"},
	{"COMP-038", "hra missing", func(f *rfx) { f.masters.ComponentMapping = f.masters.ComponentMapping[:2] }, "fail"},
	{"COMP-039", "special in the master", rcBoth(rcEarn(0, "special", "100.00"), func(f *rfx) {
		f.masters.ComponentMapping = append(f.masters.ComponentMapping, workforce.ComponentMapping{SalaryHead: "special"})
	}), "pass"},
	{"COMP-039", "special unmapped", rcEarn(0, "special", "100.00"), "fail"},
	{"COMP-040", "conveyance classified by RUN07 decision", rcBoth(rcEarn(0, "conveyance", "100.00"), func(f *rfx) {
		f.masters.ComponentMapping = append(f.masters.ComponentMapping, workforce.ComponentMapping{SalaryHead: "conveyance"})
	}), "pass"},
	{"COMP-040", "conveyance unmapped", rcEarn(0, "conveyance", "100.00"), "fail"},
	{"COMP-041", "medical in the master", rcBoth(rcEarn(0, "medical_allowance", "100.00"), func(f *rfx) {
		f.masters.ComponentMapping = append(f.masters.ComponentMapping, workforce.ComponentMapping{SalaryHead: "medical_allowance"})
	}), "pass"},
	{"COMP-041", "medical unmapped", rcEarn(0, "medical_allowance", "100.00"), "fail"},
	{"COMP-042", "other allowance in the master", rcBoth(rcEarn(0, "other_allowance", "100.00"), func(f *rfx) {
		f.masters.ComponentMapping = append(f.masters.ComponentMapping, workforce.ComponentMapping{SalaryHead: "other_allowance"})
	}), "pass"},
	{"COMP-042", "other allowance unmapped", rcEarn(0, "other_allowance", "100.00"), "fail"},

	// ---------- contract labour ----------
	{"CONT-095", "contractor named", rcToContractor, "pass"},
	{"CONT-095", "contractor blank", rcBoth(rcToContractor, rcSetL(func(l *workforce.Location) { l.Contractor = "" })), "fail"},
	{"CONT-096", "PE site code", rcToContractor, "pass"},
	{"CONT-096", "PE site code blank", rcBoth(rcToContractor, rcSetL(func(l *workforce.Location) { delete(l.Registrations, "pe_site_code") })), "fail"},
	{"CLRA-001", "2 contract workers, licence recorded", rcToContractor, "pass"},
	{"CLRA-001", "Oct 2025: 20 contract workers, no licence", rcBoth(rcToContractor, rcSetL(func(l *workforce.Location) { delete(l.Registrations, "clra_licence") }), func(f *rfx) {
		f.months = nil
		for i := 1; i <= 20; i++ {
			code := "C" + rcItoa(i)
			e := f.emps[0]
			e.Code, e.UAN, e.PAN, e.ESINo, e.BankAccountMasked, e.AadhaarMasked = code, "", "", "", "", ""
			f.emps = append(f.emps, e)
			f.months = append(f.months, rcRMonth(code, "2025-10"))
		}
	}), "fail"},
	{"CLRA-001", "Aug 2026: 20 contract workers below the OSH threshold of 50", rcBoth(rcToContractor, rcSetL(func(l *workforce.Location) { delete(l.Registrations, "clra_licence") }), func(f *rfx) {
		f.months = nil
		for i := 1; i <= 20; i++ {
			code := "C" + rcItoa(i)
			e := f.emps[0]
			e.Code, e.UAN, e.PAN, e.ESINo, e.BankAccountMasked, e.AadhaarMasked = code, "", "", "", "", ""
			f.emps = append(f.emps, e)
			f.months = append(f.months, rcRMonth(code, "2026-08"))
		}
	}), "pass"},
	{"CLRA-004", "contract and direct same rate", rcBoth(rcSetE(1, func(e *workforce.Employee) { e.EngagedVia = "contractor" })), "pass"},
	{"CLRA-004", "contract worker paid less", rcBoth(rcSetE(1, func(e *workforce.Employee) { e.EngagedVia = "contractor" }), rcSetM(1, func(m *workforce.MonthRecord) { m.RateOfWages = "30000.00" })), "fail"},
	{"CLRA-005", "contract workers flagged (info)", rcToContractor, "pass"},
	{"XDOM-135", "contract workers at a contractor site", rcToContractor, "pass"},
	{"XDOM-135", "contract worker at a shop", rcSetE(0, func(e *workforce.Employee) { e.EngagedVia, e.Nature = "contractor", "contract" }), "fail"},
	{"RETN-145", "CLRA particulars complete", rcToContractor, "pass"},
	{"RETN-145", "nature of work missing", rcBoth(rcToContractor, rcSetL(func(l *workforce.Location) { l.NatureOfWork = "" })), "fail"},

	// ---------- migrant ----------
	{"MIG-001", "home Odisha, work Karnataka", rcSetE(0, func(e *workforce.Employee) {
		e.HomeState, e.HomeDistrict, e.RecruitmentDate = "Odisha", "Ganjam", "2019-12-01"
	}), "pass"},
	{"MIG-001", "home Karnataka", rcSetE(0, func(e *workforce.Employee) {
		e.HomeState, e.HomeDistrict, e.RecruitmentDate = "Karnataka", "Mysuru", "2019-12-01"
	}), "fail"},
	{"MIG-002", "displacement 16000 = 50% of 32000", rcSetE(0, func(e *workforce.Employee) {
		e.HomeState, e.RecruitmentDate, e.DisplacementAllowance = "Odisha", "2019-12-01", "16000.00"
	}), "pass"},
	{"MIG-002", "displacement 15999.99", rcSetE(0, func(e *workforce.Employee) {
		e.HomeState, e.RecruitmentDate, e.DisplacementAllowance = "Odisha", "2019-12-01", "15999.99"
	}), "fail"},
	{"MIG-003", "paid at displacement", rcSetE(0, func(e *workforce.Employee) {
		e.HomeState, e.RecruitmentDate, e.DisplacementDate, e.DisplacementPaidDate = "Odisha", "2019-12-01", "2019-12-10", "2019-12-10"
	}), "pass"},
	{"MIG-003", "paid after displacement", rcSetE(0, func(e *workforce.Employee) {
		e.HomeState, e.RecruitmentDate, e.DisplacementDate, e.DisplacementPaidDate = "Odisha", "2019-12-01", "2019-12-10", "2019-12-20"
	}), "fail"},
	{"MIG-004", "allowance ≥ fare", rcSetE(0, func(e *workforce.Employee) {
		e.HomeState, e.RecruitmentDate, e.JourneyOutwardFare, e.JourneyAllowance = "Odisha", "2019-12-01", "650", "650"
	}), "pass"},
	{"MIG-004", "allowance below fare", rcSetE(0, func(e *workforce.Employee) {
		e.HomeState, e.RecruitmentDate, e.JourneyOutwardFare, e.JourneyAllowance = "Odisha", "2019-12-01", "650", "600"
	}), "fail"},
	{"MIG-005", "particulars present", rcSetE(0, func(e *workforce.Employee) {
		e.HomeState, e.HomeDistrict, e.RecruitmentDate = "Odisha", "Ganjam", "2019-12-01"
	}), "pass"},
	{"MIG-005", "district missing", rcSetE(0, func(e *workforce.Employee) { e.HomeState, e.RecruitmentDate = "Odisha", "2019-12-01" }), "fail"},

	// ---------- register completeness ----------
	{"REG-002", "wage facts present", rcNoop, "pass"},
	{"REG-002", "rate basis blank", rcSetM(0, func(m *workforce.MonthRecord) { m.RateBasis = "" }), "fail"},
	{"REG-004", "times on all P days", rcNoop, "pass"},
	{"REG-004", "P day without time", rcIo(0, 3, ""), "fail"},
	{"REG-006", "fine particulars complete", rcFine(0, "2026-08-10", "100.00", "Yes, 2026-08-08"), "pass"},
	{"REG-006", "fine without heard-by", rcSetM(0, func(m *workforce.MonthRecord) {
		m.Fines = []workforce.Event{{Date: "2026-08-10", Amount: "100", Particulars: "x", ShowedCause: "Yes", RealisedOn: "2026-09-05"}}
	}), "fail"},
	{"REG-007", "damage particulars complete", rcSetM(0, func(m *workforce.MonthRecord) {
		m.Damages = []workforce.Event{{Date: "2026-08-10", Amount: "250", Particulars: "x", ShowedCause: "Yes", HeardBy: "M", Installment: "1"}}
	}), "pass"},
	{"REG-007", "damage without instalments", rcSetM(0, func(m *workforce.MonthRecord) {
		m.Damages = []workforce.Event{{Date: "2026-08-10", Amount: "250", Particulars: "x", ShowedCause: "Yes", HeardBy: "M"}}
	}), "fail"},
	{"REG-008", "advance particulars complete", rcSetM(0, func(m *workforce.MonthRecord) {
		m.Advances = []workforce.Event{{Date: "2026-08-03", Amount: "3000", Particulars: "x", Installment: "1000 × 3", FirstRecovery: "2026-09-05"}}
	}), "pass"},
	{"REG-008", "advance without purpose", rcSetM(0, func(m *workforce.MonthRecord) {
		m.Advances = []workforce.Event{{Date: "2026-08-03", Amount: "3000", Installment: "1000 × 3", FirstRecovery: "2026-09-05"}}
	}), "fail"},
	{"REG-009", "accident particulars complete", rcSetM(0, func(m *workforce.MonthRecord) {
		m.Accidents = []workforce.Accident{{Date: "2026-08-12", Time: "10:00", Place: "x", Cause: "x", Nature: "x", NoticeDate: "2026-08-12", ReportDate: "2026-08-12"}}
	}), "pass"},
	{"REG-009", "accident without cause", rcSetM(0, func(m *workforce.MonthRecord) {
		m.Accidents = []workforce.Accident{{Date: "2026-08-12", Time: "10:00", Place: "x", Nature: "x", NoticeDate: "2026-08-12", ReportDate: "2026-08-12"}}
	}), "fail"},
	{"REG-011", "bonus register complete", rcBoth(rcLowSalary(0), rcBonus(0, rcBonusOK)), "pass"},
	{"REG-011", "eligible bonus without percentage", rcBoth(rcLowSalary(0), rcBonus(0, func() workforce.BonusCase { b := rcBonusOK; b.Percentage = ""; return b }())), "fail"},
	{"REG-012", "leaver with reason", rcLeaver(0, "2023-08-01", "2026-08-15"), "pass"},
	{"REG-012", "leaver without reason", rcSetE(0, func(e *workforce.Employee) { e.DOL = "2026-08-15" }), "fail"},
	{"REG-013", "S&E registration", rcNoop, "pass"},
	{"REG-013", "shop without S&E registration", rcSetL(func(l *workforce.Location) { delete(l.Registrations, "se") }), "fail"},
	{"STAT-105", "MH shop with S&E registration", rcSetL(func(l *workforce.Location) { l.State = "Maharashtra" }), "pass"},
	{"STAT-105", "MH shop without", rcSetL(func(l *workforce.Location) { l.State = "Maharashtra"; delete(l.Registrations, "se") }), "fail"},
	{"REG-014", "DOB recorded", rcNoop, "pass"},
	{"REG-014", "DOB blank", rcSetE(0, func(e *workforce.Employee) { e.DOB = "" }), "fail"},
	{"REGI-097", "critical fields present", rcNoop, "pass"},
	{"REGI-097", "employee name blank", rcSetE(0, func(e *workforce.Employee) { e.Name = "" }), "fail"},
	{"DATA-121", "addresses present", rcNoop, "pass"},
	{"DATA-121", "1 of 2 missing (50% > 20%)", rcSetE(0, func(e *workforce.Employee) { e.Address = "" }), "fail"},
	{"DATA-122", "nominees present", rcNoop, "pass"},
	{"DATA-122", "1 of 2 missing (50% > 30%)", rcSetE(0, func(e *workforce.Employee) { e.Nominee = "" }), "fail"},
	{"DATA-123", "attendance complete", rcNoop, "pass"},
	{"DATA-123", "1 of 2 without attendance", rcSetM(0, func(m *workforce.MonthRecord) { m.Attendance = nil }), "fail"},
	{"DATA-124", "both active employees have records", rcNoop, "pass"},
	{"DATA-124", "active employee without a record", func(f *rfx) { f.months = f.months[:1] }, "fail"},
	{"DATA-125", "hours recorded", rcNoop, "pass"},
	{"DATA-125", "hours blank for both", rcBoth(rcSetM(0, func(m *workforce.MonthRecord) { m.InOut = nil }), rcSetM(1, func(m *workforce.MonthRecord) { m.InOut = nil })), "fail"},

	// ---------- reconciliation and returns ----------
	{"XDOM-131", "2 active, 2 in payroll", rcNoop, "pass"},
	{"XDOM-131", "2 active, 1 in payroll", func(f *rfx) { f.months = f.months[:1] }, "fail"},
	{"XDOM-132", "attendance for both", rcNoop, "pass"},
	{"XDOM-132", "attendance for one", rcSetM(1, func(m *workforce.MonthRecord) { m.Attendance = nil }), "fail"},
	{"XDOM-133", "payable 31 = 25 P + 5 WO + 1 H", rcNoop, "pass"},
	{"XDOM-133", "payable 30", rcSetM(0, func(m *workforce.MonthRecord) { m.DaysPayable = "30" }), "fail"},
	{"RETN-146", "factory particulars complete", rcToFactory, "pass"},
	{"RETN-146", "factory without licence", rcBoth(rcToFactory, rcSetL(func(l *workforce.Location) { delete(l.Registrations, "factory_licence") })), "fail"},
	{"RETN-148", "reported the same day", rcSetM(0, func(m *workforce.MonthRecord) {
		m.Accidents = []workforce.Accident{{Date: "2026-08-12", ReportDate: "2026-08-13"}}
	}), "pass"},
	{"RETN-148", "reported after 2 days", rcSetM(0, func(m *workforce.MonthRecord) {
		m.Accidents = []workforce.Accident{{Date: "2026-08-12", ReportDate: "2026-08-14"}}
	}), "fail"},
	{"RETN-150", "gender-wise data complete", rcNoop, "pass"},
	{"RETN-150", "gender blank", rcSetE(0, func(e *workforce.Employee) { e.Gender = "" }), "fail"},
	{"RECON-001", "NCP 0", rcNoop, "pass"},
	{"RECON-001", "days payable blank", rcSetM(0, func(m *workforce.MonthRecord) { m.DaysPayable = "" }), "fail"},
	{"RECON-002", "ESI member with days", rcNoop, "pass"},
	{"RECON-002", "zero days without reason", rcSetM(0, func(m *workforce.MonthRecord) { m.DaysPayable = "0" }), "fail"},
	{"RECON-003", "headcount 2 = 2", rcNoop, "pass"},
	{"RECON-003", "headcount 5 vs 2", rcSetL(func(l *workforce.Location) { l.Headcount = 5 }), "fail"},
	{"RECON-005", "Σ PF 3600 = Σ 12% × 15000 × 2", rcNoop, "pass"},
	{"RECON-005", "Σ PF 3500", rcDed(0, "pf", "1700.00"), "fail"},
	{"RECON-006", "PT registration present", rcNoop, "pass"},
	{"RECON-006", "no PT registration", rcSetL(func(l *workforce.Location) { delete(l.Registrations, "pt") }), "fail"},

	// ---------- anomalies and risk ----------
	{"ANOM-001", "same gross", rcTwoMonths, "pass"},
	{"ANOM-001", "gross +30% with the same rate", rcBoth(rcTwoMonths, rcEarn(0, "hra", "20000.00")), "fail"},
	{"ANOM-002", "2 → 2", rcTwoMonths, "pass"},
	{"ANOM-002", "2 → 1 (50% drop)", rcBoth(rcTwoMonths, func(f *rfx) { f.months = append(f.months[:1], f.months[2:]...) }), "fail"},
	{"ANOM-003", "present in all three", func(f *rfx) {
		f.addMonth("E1", "2026-07")
		f.addMonth("E1", "2026-09")
		f.addMonth("E2", "2026-07")
		f.addMonth("E2", "2026-09")
	}, "pass"},
	{"ANOM-003", "E2 missing in August", func(f *rfx) {
		f.addMonth("E1", "2026-07")
		f.addMonth("E1", "2026-09")
		f.addMonth("E2", "2026-07")
		f.addMonth("E2", "2026-09")
		f.months = append(f.months[:1], f.months[2:]...)
	}, "fail"},
	{"ANOM-004", "rate unchanged", rcTwoMonths, "pass"},
	{"ANOM-004", "rate cut", rcBoth(rcTwoMonths, rcSetM(0, func(m *workforce.MonthRecord) { m.RateOfWages = "30000.00" })), "fail"},
	{"ANOM-005", "PF both months", rcTwoMonths, "pass"},
	{"ANOM-005", "PF stopped", rcBoth(rcTwoMonths, rcDed(0, "pf", "")), "fail"},
	{"ANOM-006", "net positive", rcNoop, "pass"},
	{"ANOM-006", "net 0 while working", rcSetM(0, func(m *workforce.MonthRecord) { m.Deductions["other"] = "38000.00"; rcRFix(m) }), "fail"},
	{"RISK-100", "normal structure", rcNoop, "pass"},
	{"RISK-100", "both at basic 9000 of 40000", rcBoth(rcSetM(0, func(m *workforce.MonthRecord) {
		m.Earnings = map[string]string{"basic": "9000.00", "hra": "31000.00"}
		rcRFix(m)
	}), rcSetM(1, func(m *workforce.MonthRecord) {
		m.Earnings = map[string]string{"basic": "9000.00", "hra": "31000.00"}
		rcRFix(m)
	})), "fail"},
	{"RISK-101", "no clustering", rcNoop, "pass"},
	{"RISK-101", "both at 20500 (within 5% of 21000)", rcBoth(rcSetM(0, func(m *workforce.MonthRecord) { m.Earnings = map[string]string{"basic": "20500.00"}; rcRFix(m) }), rcSetM(1, func(m *workforce.MonthRecord) { m.Earnings = map[string]string{"basic": "20500.00"}; rcRFix(m) })), "fail"},
	{"RISK-102", "net follows paid days", rcBoth(rcTwoMonths, rcSetM(2, func(m *workforce.MonthRecord) { m.DaysPayable = "26"; m.Earnings["basic"] = "25000.00"; rcRFix(m) })), "pass"},
	{"RISK-102", "net static with fewer paid days", rcBoth(rcTwoMonths, rcSetM(2, func(m *workforce.MonthRecord) { m.DaysPayable = "26" })), "fail"},

	// ---------- equal remuneration ----------
	{"EQ-001", "same rate", rcNoop, "pass"},
	{"EQ-001", "woman 28000 vs man 32000 (12.5%)", rcSetM(1, func(m *workforce.MonthRecord) { m.RateOfWages = "28000.00" }), "fail"},
	{"EQ-002", "same skill, same rate", rcNoop, "pass"},
	{"EQ-002", "same skill, 12.5% gap", rcSetM(1, func(m *workforce.MonthRecord) { m.RateOfWages = "28000.00" }), "fail"},
	{"EQ-003", "same designation in the state, same rate", rcNoop, "pass"},
	{"EQ-003", "12.5% gap", rcSetM(1, func(m *workforce.MonthRecord) { m.RateOfWages = "28000.00" }), "fail"},
	{"LEAVE-001", "no leave: n/a", rcNoop, "na"},
	{"PF-007", "foreign national flagged (info)", rcSetE(0, func(e *workforce.Employee) { e.Nationality = "Nepali" }), "pass"},
	{"GRAT-002", "4 years 250 days flagged (info)", rcLeaver(0, "2021-12-08", "2026-08-15"), "pass"},
	{"OT-004", "OT in Aug 2026 flagged (info)", rcSetM(0, func(m *workforce.MonthRecord) { m.OTHours = "4"; m.Earnings["ot_wages"] = "1032.26"; rcRFix(m) }), "pass"},
	{"MAT-009", "50 employees flagged (info)", rcSetL(func(l *workforce.Location) { l.Headcount = 50 }), "pass"},
	{"COW-003", "custom component flagged (info)", rcEarn(0, "mystery", "10.00"), "pass"},
	{"MW-003", "KA revision 22 May 2026 inside May", rcSetM(0, func(m *workforce.MonthRecord) { *m = rcRMonth("E1", "2026-05") }), "fail"},
}

func init() {
	// drop the placeholder row
	out := rcRcases4[:0]
	for _, c := range rcRcases4 {
		if c.want != "" {
			out = append(out, c)
		}
	}
	rcRcases4 = out
}
