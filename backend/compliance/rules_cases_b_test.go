package compliance

import "interim-registers/workforce"

// Cases: payment of wages, deductions, PF, ESI, PT, LWF, minimum wages and leave.

// lowWage: basic 15000 + HRA 3000 = gross 18000 (≤ 21000 ESI ceiling);
// PF 12% × 15000 = 1800; ESI 0.75% × 18000 = 135.00; PT nil (KA < 25000).
func lowWage(i int) func(*rfx) {
	return setM(i, func(m *workforce.MonthRecord) {
		m.Earnings = map[string]string{"basic": "15000.00", "hra": "3000.00"}
		m.Deductions = map[string]string{"pf": "1800.00", "esi": "135.00", "pt": "0.00"}
		m.Rates = map[string]string{"basic": "15000.00", "allowances": "3000.00"}
		m.RateOfWages = "15000.00"
		rFix(m)
	})
}

func fine(i int, date, amt, cause string) func(*rfx) {
	return setM(i, func(m *workforce.MonthRecord) {
		m.Fines = []workforce.Event{{Date: date, Amount: amt, Particulars: "Late (synthetic)", ShowedCause: cause, HeardBy: "Manager", RealisedOn: "2026-09-05"}}
		m.Deductions["fines"] = amt
		rFix(m)
	})
}

var rcases3 = []rcase{
	// ---------- payment of wages ----------
	{"PAY-001", "Aug 2026 paid 7 Sep (day 7)", setM(0, func(m *workforce.MonthRecord) { m.PaymentDate = "2026-09-07" }), "pass"},
	{"PAY-001", "Aug 2026 paid 8 Sep (day 8)", setM(0, func(m *workforce.MonthRecord) { m.PaymentDate = "2026-09-08" }), "fail"},
	{"PAY-001", "Oct 2025, < 1000 employed, paid 7 Nov", setM(0, func(m *workforce.MonthRecord) { *m = rMonth("E1", "2025-10"); m.PaymentDate = "2025-11-07" }), "pass"},
	{"PAY-001", "Oct 2025, 1000 employed, paid 10 Nov", both(setL(func(l *workforce.Location) { l.Headcount = 1000 }), setM(0, func(m *workforce.MonthRecord) { *m = rMonth("E1", "2025-10"); m.PaymentDate = "2025-11-10" })), "pass"},
	{"PAY-001", "Oct 2025, 999 employed, paid 10 Nov", both(setL(func(l *workforce.Location) { l.Headcount = 999 }), setM(0, func(m *workforce.MonthRecord) { *m = rMonth("E1", "2025-10"); m.PaymentDate = "2025-11-10" })), "fail"},
	{"PAY-002", "left 20 Aug, paid 22 Aug", both(setE(0, func(e *workforce.Employee) { e.DOL = "2026-08-20" }), setM(0, func(m *workforce.MonthRecord) { m.PaymentDate = "2026-08-22" })), "pass"},
	{"PAY-002", "left 20 Aug, paid 23 Aug", both(setE(0, func(e *workforce.Employee) { e.DOL = "2026-08-20" }), setM(0, func(m *workforce.MonthRecord) { m.PaymentDate = "2026-08-23" })), "fail"},
	{"REGI-099", "payment date present", noop, "pass"},
	{"REGI-099", "payment date blank", setM(0, func(m *workforce.MonthRecord) { m.PaymentDate = "" }), "fail"},
	{"PAYM-043", "payment date present", noop, "pass"},
	{"PAYM-043", "payment date blank", setM(0, func(m *workforce.MonthRecord) { m.PaymentDate = "" }), "fail"},
	{"PAYM-044", "policy day 7, paid 5 Sep", noop, "pass"},
	{"PAYM-044", "policy day 3, paid 5 Sep", func(f *rfx) { f.masters.CompanyPolicy[0].WagePaymentDueDay = "3" }, "fail"},
	{"PAYM-044", "no policy recorded", func(f *rfx) { f.masters.CompanyPolicy = nil }, "unchecked"},
	{"PAYM-045", "mode present", noop, "pass"},
	{"PAYM-045", "mode blank", setM(0, func(m *workforce.MonthRecord) { m.PaymentMode = "" }), "fail"},
	{"PAYM-046", "bank with account", noop, "pass"},
	{"PAYM-046", "bank without account", setE(0, func(e *workforce.Employee) { e.BankAccountMasked = "" }), "fail"},
	{"PAYM-047", "bank payments", noop, "pass"},
	{"PAYM-047", "20 paid in cash", func(f *rfx) {
		for i := 3; i <= 22; i++ {
			e := f.emps[0]
			e.Code, e.UAN, e.PAN, e.ESINo, e.BankAccountMasked, e.AadhaarMasked = "C"+itoa(i), "", "", "", "", ""
			f.emps = append(f.emps, e)
			m := rMonth(e.Code, "2026-08")
			m.PaymentMode = "cash"
			f.months = append(f.months, m)
		}
	}, "fail"},
	{"PAY-004", "bank with reference", noop, "pass"},
	{"PAY-004", "bank without reference", setM(0, func(m *workforce.MonthRecord) { m.PaymentRef = "" }), "fail"},
	{"PAY-005", "monthly", noop, "pass"},
	{"PAY-005", "quarterly", setM(0, func(m *workforce.MonthRecord) { m.WagePeriodKind = "quarterly" }), "fail"},
	{"PAY-006", "OT paid 5 Sep", setM(0, func(m *workforce.MonthRecord) { m.OTPaymentDate = "2026-09-05" }), "pass"},
	{"PAY-006", "OT paid 20 Sep", setM(0, func(m *workforce.MonthRecord) { m.OTPaymentDate = "2026-09-20" }), "fail"},

	// ---------- deductions and fines ----------
	{"DED-001", "2000 of 40000", noop, "pass"},
	{"DED-001", "exactly 50%: 20000 of 40000", ded(0, "other", "18000.00"), "pass"},
	{"DED-001", "20000.01 of 40000", ded(0, "other", "18000.01"), "fail"},
	{"DED-001", "Oct 2025: 70% with society deductions (75% limit)", setM(0, func(m *workforce.MonthRecord) {
		*m = rMonth("E1", "2025-10")
		m.Deductions["society"] = "26000.00"
		rFix(m)
	}), "pass"},
	{"DED-002", "fine 1200 = 3% of 40000", fine(0, "2026-08-10", "1200.00", "Yes, 2026-08-08"), "pass"},
	{"DED-002", "fine 1200.01", fine(0, "2026-08-10", "1200.01", "Yes, 2026-08-08"), "fail"},
	{"DED-003", "show-cause before fine", fine(0, "2026-08-10", "100.00", "Yes, 2026-08-08"), "pass"},
	{"DED-003", "no show-cause", fine(0, "2026-08-10", "100.00", ""), "fail"},
	{"DED-003", "show-cause after fine", fine(0, "2026-08-10", "100.00", "Yes, 2026-08-12"), "fail"},
	{"DED-004", "adult fined", fine(0, "2026-08-10", "100.00", "Yes, 2026-08-08"), "pass"},
	{"DED-004", "fine on a 14-year-old", both(setE(0, func(e *workforce.Employee) { e.DOB = "2012-01-01"; e.DOJ = "2026-06-01" }), fine(0, "2026-08-10", "100.00", "Yes, 2026-08-08")), "fail"},
	{"DED-005", "Oct 2025 fine realised in 90 days", setM(0, func(m *workforce.MonthRecord) {
		*m = rMonth("E1", "2025-10")
		m.Fines = []workforce.Event{{Date: "2025-10-01", Amount: "100", RealisedOn: "2025-12-30", ShowedCause: "Yes"}}
	}), "pass"},
	{"DED-005", "Oct 2025 fine realised on day 91", setM(0, func(m *workforce.MonthRecord) {
		*m = rMonth("E1", "2025-10")
		m.Fines = []workforce.Event{{Date: "2025-10-01", Amount: "100", RealisedOn: "2025-12-31", ShowedCause: "Yes"}}
	}), "fail"},
	{"DED-006", "fine in one sum", fine(0, "2026-08-10", "100.00", "Yes"), "pass"},
	{"DED-006", "fine in 3 instalments", setM(0, func(m *workforce.MonthRecord) { m.Fines = []workforce.Event{{Date: "2026-08-10", Amount: "100", Installment: "3", ShowedCause: "Yes"}} }), "fail"},
	{"DED-007", "damage after show-cause", setM(0, func(m *workforce.MonthRecord) { m.Damages = []workforce.Event{{Date: "2026-08-10", Amount: "250", ShowedCause: "Yes, 2026-08-09"}} }), "pass"},
	{"DED-007", "damage without show-cause", setM(0, func(m *workforce.MonthRecord) { m.Damages = []workforce.Event{{Date: "2026-08-10", Amount: "250"}} }), "fail"},
	{"DED-008", "250 of 250", both(setM(0, func(m *workforce.MonthRecord) { m.Damages = []workforce.Event{{Date: "2026-08-10", Amount: "250", ShowedCause: "Yes"}} }), ded(0, "damage", "250.00")), "pass"},
	{"DED-008", "300 of 250", both(setM(0, func(m *workforce.MonthRecord) { m.Damages = []workforce.Event{{Date: "2026-08-10", Amount: "250", ShowedCause: "Yes"}} }), ded(0, "damage", "300.00")), "fail"},
	{"DED-009", "fine with register entry", fine(0, "2026-08-10", "100.00", "Yes"), "pass"},
	{"DED-009", "fine deduction without entry", ded(0, "fines", "100.00"), "fail"},
	{"DED-010", "damage with register entry", both(setM(0, func(m *workforce.MonthRecord) { m.Damages = []workforce.Event{{Date: "2026-08-10", Amount: "250", ShowedCause: "Yes"}} }), ded(0, "damage", "250.00")), "pass"},
	{"DED-010", "damage deduction without entry", ded(0, "damage", "250.00"), "fail"},
	{"PAYR-034", "advance with register entry", both(setM(0, func(m *workforce.MonthRecord) { m.Advances = []workforce.Event{{Date: "2026-08-03", Amount: "3000"}} }), ded(0, "advance", "1000.00")), "pass"},
	{"PAYR-034", "advance recovery without entry", ded(0, "advance", "1000.00"), "fail"},
	{"DED-012", "first recovery after the advance", setM(0, func(m *workforce.MonthRecord) { m.Advances = []workforce.Event{{Date: "2026-08-03", Amount: "3000", FirstRecovery: "2026-09-05"}} }), "pass"},
	{"DED-012", "first recovery before the advance", setM(0, func(m *workforce.MonthRecord) { m.Advances = []workforce.Event{{Date: "2026-08-03", Amount: "3000", FirstRecovery: "2026-07-05"}} }), "fail"},

	// ---------- PF ----------
	{"PF-001", "Aug 2026, base capped at 15000", noop, "pass"},
	{"PF-001", "Sep 2026 straddles 17 Sep", setM(0, func(m *workforce.MonthRecord) { *m = rMonth("E1", "2026-09") }), "fail"},
	{"PF-057", "12% × 15000 = 1800", noop, "pass"},
	{"PF-057", "1700 below 1800", ded(0, "pf", "1700.00"), "fail"},
	{"PF-057", "Oct 2026 (ceiling 25000): 12% × 25000 = 3000", setM(0, func(m *workforce.MonthRecord) { *m = rMonth("E1", "2026-10"); m.Deductions["pf"] = "3000.00"; rFix(m) }), "pass"},
	{"PF-055", "PF with UAN", noop, "pass"},
	{"PF-055", "PF without UAN", setE(0, func(e *workforce.Employee) { e.UAN = "" }), "fail"},
	{"PF-054", "PF with basic", noop, "pass"},
	{"PF-054", "PF without basic", setM(0, func(m *workforce.MonthRecord) { delete(m.Earnings, "basic"); delete(m.Earnings, "da"); m.Earnings["special"] = "32000.00"; rFix(m) }), "fail"},
	{"PF-056", "UAN 12 digits", noop, "pass"},
	{"PF-056", "UAN with a letter", setE(0, func(e *workforce.Employee) { e.UAN = "10000000000A" }), "fail"},
	{"PF-058", "employer 1800 = EPF 551 + EPS 1249", setM(0, func(m *workforce.MonthRecord) { m.Employer = map[string]string{"pf_epf": "551.00", "eps": "1249.00"} }), "pass"},
	{"PF-058", "employer 1500", setM(0, func(m *workforce.MonthRecord) { m.Employer = map[string]string{"pf": "1500.00"} }), "fail"},
	{"PF-009", "EPS 8.33% × 15000 = 1249.50 → 1250", setM(0, func(m *workforce.MonthRecord) { m.Employer = map[string]string{"eps": "1250.00"} }), "pass"},
	{"PF-009", "EPS 1300", setM(0, func(m *workforce.MonthRecord) { m.Employer = map[string]string{"eps": "1300.00"} }), "fail"},
	{"PF-009", "EPS 0 at age exactly 58", both(setE(0, func(e *workforce.Employee) { e.DOB = "1968-08-01" }), setM(0, func(m *workforce.MonthRecord) { m.Employer = map[string]string{"eps": "0.00"} })), "pass"},
	{"PF-011", "EDLI 0.5% × 15000 = 75", setM(0, func(m *workforce.MonthRecord) { m.Employer = map[string]string{"edli": "75.00"} }), "pass"},
	{"PF-011", "EDLI 150", setM(0, func(m *workforce.MonthRecord) { m.Employer = map[string]string{"edli": "150.00"} }), "fail"},
	{"PF-059", "basic 75% of gross", noop, "pass"},
	{"PF-059", "basic 30% of gross with regular HRA", setM(0, func(m *workforce.MonthRecord) { m.Earnings = map[string]string{"basic": "9000.00", "hra": "21000.00"}; m.Deductions["pf"] = "1080.00"; rFix(m) }), "fail"},
	{"PF-060", "PF on basic + DA only, HRA excluded", noop, "pass"},
	{"PF-060", "PF on basic only, regular special includible", both(func(f *rfx) {
		f.masters.ComponentMapping = append(f.masters.ComponentMapping, workforce.ComponentMapping{SalaryHead: "special", HeadType: "Earning", IsRegular: "Y", PFIncludible: "Include"})
	}, setM(0, func(m *workforce.MonthRecord) { m.Earnings = map[string]string{"basic": "10000.00", "special": "5000.00"}; m.Deductions["pf"] = "1200.00"; rFix(m) })), "fail"},
	{"PF-061", "PF follows paid days", both(twoMonths, setM(2, func(m *workforce.MonthRecord) {
		m.DaysPayable = "26"
		m.Earnings = map[string]string{"basic": "10000.00"}
		m.Deductions = map[string]string{"pf": "1200.00"}
		rFix(m)
	}), setM(0, func(m *workforce.MonthRecord) {
		m.Earnings = map[string]string{"basic": "12000.00"}
		m.Deductions = map[string]string{"pf": "1440.00"}
		rFix(m)
	})), "pass"},
	{"PF-061", "PF fixed while paid days change", both(twoMonths, setM(2, func(m *workforce.MonthRecord) {
		m.DaysPayable = "26"
		m.Earnings = map[string]string{"basic": "12000.00"}
		m.Deductions = map[string]string{"pf": "1440.00"}
		rFix(m)
	}), setM(0, func(m *workforce.MonthRecord) {
		m.Earnings = map[string]string{"basic": "12000.00"}
		m.Deductions = map[string]string{"pf": "1440.00"}
		rFix(m)
	})), "fail"},
	{"PF-062", "member with PF", noop, "pass"},
	{"PF-062", "member without PF", ded(0, "pf", "0.00"), "fail"},
	{"PF-063", "PF positive", noop, "pass"},
	{"PF-063", "PF negative", ded(0, "pf", "-1.00"), "fail"},
	{"PF-004", "PF code with 2 employees", noop, "pass"},
	{"PF-004", "headcount 20 without PF code", both(setL(func(l *workforce.Location) { l.Headcount = 20; delete(l.Registrations, "pf_code") })), "fail"},
	{"PF-005", "PF code present", noop, "pass"},
	{"PF-005", "PF deducted, no PF code", setL(func(l *workforce.Location) { delete(l.Registrations, "pf_code") }), "fail"},
	{"PF-007", "Indian nationals", noop, "pass"},
	{"PF-008", "age 36 EPS member", setE(0, func(e *workforce.Employee) { e.PensionScheme = "EPS" }), "pass"},
	{"PF-008", "age 58 EPS member", setE(0, func(e *workforce.Employee) { e.PensionScheme = "EPS"; e.DOB = "1968-08-01" }), "fail"},
	{"PF-012", "basic+DA ≤ gross", noop, "pass"},
	{"PF-012", "basic above gross", setM(0, func(m *workforce.MonthRecord) { m.Gross = "20000.00" }), "fail"},

	// ---------- ESI ----------
	{"ESI-068", "gross 40000: not eligible, no ESI", noop, "pass"},
	{"ESI-068", "gross 18000 with ESI 135", lowWage(0), "pass"},
	{"ESI-068", "gross 18000, ESI 0", both(lowWage(0), ded(0, "esi", "0.00")), "fail"},
	{"ESI-068", "exactly 21000 without ESI", setM(0, func(m *workforce.MonthRecord) {
		m.Earnings = map[string]string{"basic": "21000.00"}
		m.Deductions = map[string]string{"pf": "1800.00", "pt": "0.00"}
		rFix(m)
	}), "fail"},
	{"ESI-066", "0.75% × 18000 = 135", lowWage(0), "pass"},
	{"ESI-066", "ESI 120", both(lowWage(0), ded(0, "esi", "120.00")), "fail"},
	{"ESI-065", "ESI with IP number", lowWage(0), "pass"},
	{"ESI-065", "ESI without IP number", both(lowWage(0), setE(0, func(e *workforce.Employee) { e.ESINo = "" })), "fail"},
	{"ESI-064", "ESI with gross", lowWage(0), "pass"},
	{"ESI-064", "ESI without gross", both(lowWage(0), setM(0, func(m *workforce.MonthRecord) { m.Gross = "" })), "fail"},
	{"ESI-067", "employer 3.25% × 18000 = 585", both(lowWage(0), setM(0, func(m *workforce.MonthRecord) { m.Employer = map[string]string{"esi": "585.00"} })), "pass"},
	{"ESI-067", "employer 500", both(lowWage(0), setM(0, func(m *workforce.MonthRecord) { m.Employer = map[string]string{"esi": "500.00"} })), "fail"},
	{"ESI-069", "covered in Jul, above ceiling in Aug, still deducted", both(twoMonths, lowWage(2), ded(0, "esi", "300.00")), "pass"},
	{"ESI-069", "above ceiling and deducted, no earlier cover", ded(0, "esi", "300.00"), "fail"},
	{"ESI-070", "ESI on includible heads", lowWage(0), "pass"},
	{"ESI-070", "ESI excludes includible HRA", both(lowWage(0), ded(0, "esi", "113.00")), "fail"},
	{"ESI-003", "ESI code present", noop, "pass"},
	{"ESI-003", "10 employees without ESI code", setL(func(l *workforce.Location) { l.Headcount = 10; delete(l.Registrations, "esi_code") }), "fail"},
	{"ESI-004", "ESI code present", lowWage(0), "pass"},
	{"ESI-004", "ESI deducted, no ESI code", both(lowWage(0), setL(func(l *workforce.Location) { delete(l.Registrations, "esi_code") })), "fail"},
	{"ESI-005", "covered Jul, above ceiling Aug, deducted", both(twoMonths, lowWage(2), ded(0, "esi", "300.00")), "pass"},
	{"ESI-005", "covered Jul, above ceiling Aug, stopped", both(twoMonths, lowWage(2)), "fail"},
	{"ESI-006", "average daily 580: share payable", lowWage(0), "pass"},
	{"ESI-006", "average daily 176 exactly: no share", setM(0, func(m *workforce.MonthRecord) {
		m.DaysPayable = "25"
		m.Earnings = map[string]string{"basic": "4400.00"}
		m.Deductions = map[string]string{"esi": "33.00"}
		rFix(m)
	}), "fail"},

	// ---------- PT ----------
	{"PROF-072", "KA 200 at 40000", noop, "pass"},
	{"PROF-072", "KA 150 at 40000", ded(0, "pt", "150.00"), "fail"},
	{"PROF-071", "state present", noop, "pass"},
	{"PROF-071", "PT with no location state", setL(func(l *workforce.Location) { l.State = "" }), "fail"},
	{"PROF-073", "PT positive", noop, "pass"},
	{"PROF-073", "PT negative", ded(0, "pt", "-200.00"), "fail"},
	{"PT-002", "Karnataka levies PT", noop, "pass"},
	{"PT-002", "PT in Haryana", setL(func(l *workforce.Location) { l.State, l.MWZone = "Haryana", "" }), "fail"},
	{"PT-003", "12 × 200 = 2400 in a FY", func(f *rfx) {
		for _, p := range []string{"2026-04", "2026-05", "2026-06", "2026-07", "2026-09", "2026-10", "2026-11", "2026-12", "2027-01", "2027-03"} {
			f.addMonth("E1", p)
		}
		f.addMonth("E1", "2027-02").Deductions["pt"] = "200.00"
	}, "pass"},
	{"PT-003", "2600 in a FY", func(f *rfx) {
		for _, p := range []string{"2026-04", "2026-05", "2026-06", "2026-07", "2026-09", "2026-10", "2026-11", "2026-12", "2027-01", "2027-02", "2027-03"} {
			f.addMonth("E1", p)
		}
		f.m(0).Deductions["pt"] = "400.00"
	}, "fail"},

	// ---------- LWF ----------
	{"LABO-076", "MH June: 25 deducted", both(toFactory, setM(0, func(m *workforce.MonthRecord) { *m = rMonth("E1", "2026-06"); m.Deductions["lwf"] = "25.00"; rFix(m) })), "pass"},
	{"LABO-076", "MH June: 12 deducted", both(toFactory, setM(0, func(m *workforce.MonthRecord) { *m = rMonth("E1", "2026-06"); m.Deductions["lwf"] = "12.00"; rFix(m) })), "fail"},
	{"LABO-074", "LWF in a state with LWF", both(toFactory, setM(0, func(m *workforce.MonthRecord) { *m = rMonth("E1", "2026-06"); m.Deductions["lwf"] = "25.00"; rFix(m) })), "pass"},
	{"LABO-074", "LWF in Rajasthan (not applicable)", both(setL(func(l *workforce.Location) { l.State = "Rajasthan" }), ded(0, "lwf", "10.00")), "fail"},
	{"LABO-075", "MH LWF in June", both(toFactory, setM(0, func(m *workforce.MonthRecord) { *m = rMonth("E1", "2026-06"); m.Deductions["lwf"] = "25.00"; rFix(m) })), "pass"},
	{"LABO-075", "MH LWF in August", both(toFactory, ded(0, "lwf", "25.00")), "fail"},
	{"LWF-003", "MH employer 75", both(toFactory, setM(0, func(m *workforce.MonthRecord) { m.Employer = map[string]string{"lwf": "75.00"} })), "pass"},
	{"LWF-003", "MH employer 36", both(toFactory, setM(0, func(m *workforce.MonthRecord) { m.Employer = map[string]string{"lwf": "36.00"} })), "fail"},

	// ---------- minimum wages ----------
	{"MINI-079", "MH shop Zone I skilled at 32000", setL(func(l *workforce.Location) { l.State = "Maharashtra" }), "pass"},
	{"MINI-079", "MH shop Zone I skilled at 12000", both(setL(func(l *workforce.Location) { l.State = "Maharashtra" }), setM(0, func(m *workforce.MonthRecord) {
		m.RateOfWages = "12000.00"
		m.Earnings = map[string]string{"basic": "12000.00"}
		m.Deductions = map[string]string{"pf": "1440.00"}
		rFix(m)
	})), "fail"},
	{"MINI-077", "skill recorded", noop, "pass"},
	{"MINI-077", "skill blank, no map", setE(0, func(e *workforce.Employee) { e.SkillCategory = "" }), "fail"},
	{"MINI-077", "skill blank, Designation_to_MW_Map", both(setE(0, func(e *workforce.Employee) { e.SkillCategory = "" }), func(f *rfx) {
		f.masters.DesignationMW = []workforce.DesignationMW{{CompanyCode: "SYN", State: "Karnataka", CompanyDesignation: "Clerk", MWSkillCategory: "Skilled"}}
	}), "pass"},
	{"MINI-078", "zone recorded", noop, "pass"},
	{"MINI-078", "zone blank", setL(func(l *workforce.Location) { l.MWZone = "" }), "fail"},
	{"STAT-103", "MH zone recorded", setL(func(l *workforce.Location) { l.State = "Maharashtra" }), "pass"},
	{"STAT-103", "MH zone blank", setL(func(l *workforce.Location) { l.State, l.MWZone = "Maharashtra", "" }), "fail"},
	{"STAT-104", "KA zone recorded", noop, "pass"},
	{"STAT-104", "KA zone blank", setL(func(l *workforce.Location) { l.MWZone = "" }), "fail"},
	{"MINI-080", "all mapped", noop, "pass"},
	{"MINI-080", "both unmapped (100% > 25%)", both(setE(0, func(e *workforce.Employee) { e.SkillCategory = "" }), setE(1, func(e *workforce.Employee) { e.SkillCategory = "" })), "fail"},
	{"MINI-081", "Karnataka rate in force", noop, "pass"},
	{"MINI-081", "Lakshadweep: no rate", setL(func(l *workforce.Location) { l.State = "Lakshadweep" }), "fail"},
	{"MW-002", "piece-rated 40000 over 25 days", setM(0, func(m *workforce.MonthRecord) { m.RateBasis = "piece"; m.UnitsWorked = "100" }), "pass"},
	{"MW-002", "piece-rated 2000 over 25 days", setM(0, func(m *workforce.MonthRecord) {
		m.RateBasis, m.UnitsWorked = "piece", "10"
		m.Earnings = map[string]string{"basic": "2000.00"}
		m.Deductions = map[string]string{"pf": "240.00"}
		rFix(m)
	}), "fail"},
	{"MW-003", "no revision in Aug 2026 (KA)", noop, "pass"},

	// ---------- leave ----------
	{"LEAVE-001", "1 L = 1 CL", both(att(0, 3, "L"), io(0, 3, ""), setM(0, func(m *workforce.MonthRecord) { m.LeaveDays = map[string]string{"CL": "1"}; m.DaysWorked = "24" })), "pass"},
	{"LEAVE-001", "1 L, 2 CL", both(att(0, 3, "L"), io(0, 3, ""), setM(0, func(m *workforce.MonthRecord) { m.LeaveDays = map[string]string{"CL": "2"}; m.DaysWorked = "24" })), "fail"},
	{"LEAV-082", "KA has a leave policy", setM(0, func(m *workforce.MonthRecord) { m.LeaveOpening, m.LeaveEarned, m.LeaveClosing = "10", "1.5", "11.5" }), "pass"},
	{"LEAV-082", "Lakshadweep has none", both(setL(func(l *workforce.Location) { l.State = "Lakshadweep" }), setM(0, func(m *workforce.MonthRecord) { m.LeaveOpening, m.LeaveEarned, m.LeaveClosing = "10", "1.5", "11.5" })), "fail"},
	{"LEAV-083", "closing 11.5", setM(0, func(m *workforce.MonthRecord) { m.LeaveOpening, m.LeaveEarned, m.LeaveClosing = "10", "1.5", "11.5" }), "pass"},
	{"LEAV-083", "closing −1", setM(0, func(m *workforce.MonthRecord) { m.LeaveOpening, m.LeaveEarned, m.LeaveClosing = "0", "0", "-1" }), "fail"},
	{"LEAV-084", "KA 18 a year: 1.5 a month", setM(0, func(m *workforce.MonthRecord) { m.LeaveOpening, m.LeaveEarned, m.LeaveClosing = "10", "1.5", "11.5" }), "pass"},
	{"LEAV-084", "KA 1.0 a month", setM(0, func(m *workforce.MonthRecord) { m.LeaveOpening, m.LeaveEarned, m.LeaveClosing = "10", "1", "11" }), "fail"},
	{"LEAV-085", "encashment on exit", both(earn(0, "leave_encashment", "5000.00"), setE(0, func(e *workforce.Employee) { e.DOL = "2026-08-31" })), "pass"},
	{"LEAV-085", "encashment without exit or window", earn(0, "leave_encashment", "5000.00"), "fail"},
	{"LEAV-086", "encashment in July only", both(twoMonths, earn(2, "leave_encashment", "5000.00")), "pass"},
	{"LEAV-086", "encashment in July and August", both(twoMonths, earn(0, "leave_encashment", "5000.00"), earn(2, "leave_encashment", "5000.00")), "fail"},
	{"STAT-106", "KA 25 days worked → 1 day", setM(0, func(m *workforce.MonthRecord) { m.LeaveOpening, m.LeaveEarned, m.LeaveClosing = "10", "1.5", "11.5" }), "pass"},
	{"STAT-106", "KA 25 days worked, 0.5 credited", setM(0, func(m *workforce.MonthRecord) { m.LeaveOpening, m.LeaveEarned, m.LeaveClosing = "10", "0.5", "10.5" }), "fail"},
	{"STAT-107", "MH shop 1.75 a month", both(setL(func(l *workforce.Location) { l.State = "Maharashtra" }), setM(0, func(m *workforce.MonthRecord) { m.LeaveOpening, m.LeaveEarned, m.LeaveClosing = "10", "1.75", "11.75" })), "pass"},
	{"STAT-107", "MH shop 1.5 a month", both(setL(func(l *workforce.Location) { l.State = "Maharashtra" }), setM(0, func(m *workforce.MonthRecord) { m.LeaveOpening, m.LeaveEarned, m.LeaveClosing = "10", "1.5", "11.5" })), "fail"},
	{"LEAVE-002", "factory 25 days → 1.5 ≥ 1", both(toFactory, setM(0, func(m *workforce.MonthRecord) { m.LeaveOpening, m.LeaveEarned, m.LeaveClosing = "10", "1.5", "11.5" })), "pass"},
	{"LEAVE-002", "factory 25 days → 0", both(toFactory, setM(0, func(m *workforce.MonthRecord) { m.LeaveOpening, m.LeaveEarned, m.LeaveClosing = "10", "0", "10" })), "fail"},
	{"LEAVE-003", "factory balance 30", both(toFactory, setM(0, func(m *workforce.MonthRecord) { m.LeaveOpening, m.LeaveEarned, m.LeaveClosing = "28.5", "1.5", "30" })), "pass"},
	{"LEAVE-003", "factory balance 30.5", both(toFactory, setM(0, func(m *workforce.MonthRecord) { m.LeaveOpening, m.LeaveEarned, m.LeaveClosing = "29", "1.5", "30.5" })), "fail"},
	{"LEAVE-004", "EL 1 of 11.5", both(att(0, 3, "L"), io(0, 3, ""), setM(0, func(m *workforce.MonthRecord) {
		m.LeaveOpening, m.LeaveEarned, m.LeaveClosing, m.LeaveDays, m.DaysWorked = "10", "1.5", "10.5", map[string]string{"EL": "1"}, "24"
	})), "pass"},
	{"LEAVE-004", "EL 3 of 2", both(att(0, 3, "L"), att(0, 4, "L"), att(0, 5, "L"), io(0, 3, ""), io(0, 4, ""), io(0, 5, ""), setM(0, func(m *workforce.MonthRecord) {
		m.LeaveOpening, m.LeaveEarned, m.LeaveClosing, m.LeaveDays, m.DaysWorked = "1", "1", "-1", map[string]string{"EL": "3"}, "22"
	})), "fail"},
	{"LEAVE-005", "July closing 10 = Aug opening 10", both(twoMonths, setM(2, func(m *workforce.MonthRecord) { m.LeaveOpening, m.LeaveEarned, m.LeaveClosing = "8.5", "1.5", "10" }), setM(0, func(m *workforce.MonthRecord) { m.LeaveOpening, m.LeaveEarned, m.LeaveClosing = "10", "1.5", "11.5" })), "pass"},
	{"LEAVE-005", "July closing 10, Aug opening 12", both(twoMonths, setM(2, func(m *workforce.MonthRecord) { m.LeaveOpening, m.LeaveEarned, m.LeaveClosing = "8.5", "1.5", "10" }), setM(0, func(m *workforce.MonthRecord) { m.LeaveOpening, m.LeaveEarned, m.LeaveClosing = "12", "1.5", "13.5" })), "fail"},
}

func itoa(n int) string { return ruleItoa(n) }
