package compliance

import "interim-registers/workforce"

// CheckInfo describes one check for the catalogue (README, /plans tiers).
type CheckInfo struct {
	Code   string               `json:"code"`
	Tier   string               `json:"tier"`
	Title  string               `json:"title"`
	Inputs string               `json:"inputs"`
	Remedy string               `json:"remedy"`
	Rule   workforce.Provenance `json:"rule"`
}

func eng(src, note string) workforce.Provenance {
	return workforce.Provenance{Source: src, Status: "engineering_default", Note: note}
}

func sec(src, note string) workforce.Provenance {
	return workforce.Provenance{Source: src, Status: "corroborated_secondary", Note: note}
}

const (
	srcPoW   = "Payment of Wages Act 1936 s.5/s.7 and register rules; Code on Wages 2019 ss.17–18 (from 2025-11-21)"
	srcData  = "Records data-integrity rule (arithmetic and identity consistency of the supplied register data)"
	srcEPF   = "EPF & MP Act 1952 s.6 / EPF Scheme 1952 paras 26, 29; Code on Social Security 2020 s.16 (from 2025-11-21); ceiling S.O. 5109(E) 17 Sep 2026"
	srcESI   = "ESI Act 1948 s.2(9), s.39–40; ESI (Central) Rules r.50–51; Code on Social Security 2020 Ch. IV (from 2025-11-21)"
	srcCoW2y = "Code on Wages 2019 s.2(y) first proviso (50% rule); Code on Social Security 2020 s.2(88)"
)

// Catalogue lists every check in tier order.
var Catalogue = []CheckInfo{
	{"FREE_PERIOD_REGIME", workforce.TierFree, "Wage period regime (pre-code / Labour Code / transition month)", "period", "Split the 2025-11 wage period at 21 Nov 2025 or document which regime each part follows.", sec("S.O. 5319–5322(E), 21 Nov 2025", "")},
	{"FREE_IDENTITY", workforce.TierFree, "Employee code and name present; employee exists in the dataset; period well-formed", "month.employee_code, emp.code, emp.name, month.period", "Add the employee to the Employees sheet or correct the code.", eng(srcData, "")},
	{"FREE_DUPLICATE", workforce.TierFree, "Same employee/location/period appears once", "employee_code, location_id, period", "Remove or merge the duplicate month row.", eng(srcData, "")},
	{"FREE_MISSING", workforce.TierFree, "Gross, total deductions and net paid supplied (blank is not zero)", "gross, total_deductions, net_paid", "Supply the value; enter 0 only when it really is zero.", eng(srcData, "Blank = not supplied, never zero.")},
	{"FREE_NUMBER_FORMAT", workforce.TierFree, "Numeric fields are plain decimals", "all amounts, days, hours", "Correct the cell to a plain number such as 15000.00.", eng(srcData, "")},
	{"FREE_GROSS_SUM", workforce.TierFree, "Gross = Σ supplied earnings (exact to the paisa)", "earnings.*, gross", "Correct the gross or the earning components.", eng(srcPoW, "Arithmetic consistency; exact equality.")},
	{"FREE_DEDUCT_SUM", workforce.TierFree, "Total deductions = Σ supplied deductions", "deductions.*, total_deductions", "Correct the total or the deduction components.", eng(srcPoW, "")},
	{"FREE_NET", workforce.TierFree, "Net paid = gross − total deductions", "gross, total_deductions, net_paid", "Correct the net paid.", eng(srcPoW, "")},
	{"FREE_DAYS_RANGE", workforce.TierFree, "Day counts within the calendar month (leap years honoured); attendance array not longer than the month", "days_payable, days_worked, weekly_offs, holidays, leave_days, attendance", "Correct the day counts.", eng("Gregorian calendar", "")},
	{"FREE_ATTENDANCE_COUNT", workforce.TierFree, "Days worked = count(P) + 0.5 × count(HD) when daily attendance is given", "attendance, days_worked", "Reconcile the muster roll with days worked.", eng(srcData, "P=1, HD=0.5; WO/H/L/A not counted.")},
	{"FREE_DATES", workforce.TierFree, "Joining after period end, or leaving before period start but paid", "emp.doj, emp.dol, gross, days_worked", "Correct DOJ/DOL or remove the month row.", eng(srcData, "")},
	{"FREE_NEGATIVE", workforce.TierFree, "No negative amounts, days or hours", "all numeric fields", "Record recoveries as deductions, not negative earnings.", eng(srcData, "")},

	{"BASIC_PF_BASE", workforce.TierBasic, "PF base = min(basic + DA, wage ceiling in force for the wage month); straddle of 17 Sep 2026 flagged", "earnings.basic, earnings.da, period", "For a month straddling a ceiling change, split the period or document the policy agreed with EPFO.", sec(srcEPF, "")},
	{"BASIC_PF_AMOUNT", workforce.TierBasic, "Employee PF = 12% of PF base, rounded to nearest rupee (50 paise up)", "deductions.pf, PF base", "Recompute the PF deduction.", sec(srcEPF, "Uncapped (voluntary higher) contributions are reported as info.")},
	{"BASIC_ESI_ELIGIBILITY", workforce.TierBasic, "ESI applies when ESI wages ≤ ₹21,000 (eligibility excludes OT, bonus, arrears, leave encashment)", "gross, earnings.*, deductions.esi", "Deduct ESI for eligible employees, or record why coverage does not apply.", sec(srcESI, "Coverage continues to the end of a contribution period; such cases are reported as info.")},
	{"BASIC_ESI_AMOUNT", workforce.TierBasic, "Employee ESI = 0.75% of gross, rounded up to the next rupee", "gross, deductions.esi", "Recompute the ESI deduction.", sec(srcESI, "±Re 1 reported as rounding warning (sources conflict on rounding).")},
	{"BASIC_STATUTORY_IDS", workforce.TierBasic, "UAN present (12 digits) when PF deducted; ESI number present when ESI deducted", "emp.uan, emp.esi_no, deductions.pf, deductions.esi", "Record the UAN / ESI IP number.", sec(srcEPF+"; "+srcESI, "")},
	{"BASIC_REGISTER_FIELDS", workforce.TierBasic, "Employee register facts present: father/spouse, gender, DOJ, designation", "emp.father_or_spouse, emp.gender, emp.doj, emp.designation", "Complete the Employees sheet.", sec("Columns common to wage/employee registers (e.g. CLRA Form XIII, MW Form X, Code on Wages central rules register)", "Uses dataset facts only; per-format completeness is reported by the renderer.")},

	{"PREM_MIN_WAGE", workforce.TierPremium, "Rate and earned basic+DA vs state/category minimum (pro-rata by days payable ÷ days in month)", "loc.state, emp.skill_category, rate_of_wages, rate_basis, earnings.basic, earnings.da, days_payable", "Raise wages to the notified minimum and pay arrears.", eng("Minimum Wages Act 1948 s.12; Code on Wages 2019 s.6", "Only a SAMPLE table is loaded – replace with notified rates. Findings are screening warnings.")},
	{"PREM_OT", workforce.TierPremium, "OT wages ≥ OT hours × hourly rate × 2; hourly = (basic + DA) ÷ days payable ÷ 8", "ot_hours, earnings.ot_wages, earnings.basic, earnings.da, days_payable", "Pay OT at twice the ordinary rate.", sec("Factories Act 1948 s.59; Code on Wages 2019 s.27", "Hourly-rate basis is an engineering default.")},
	{"PREM_EQUAL_PAY", workforce.TierPremium, "Same location + designation + period + rate basis, different gender: average rate gap > 10% flagged", "emp.gender, emp.designation, rate_of_wages, rate_basis", "Document the objective reason for the difference or correct it.", eng("Equal Remuneration Act 1976 s.4; Code on Wages 2019 s.3", "10% is a screening threshold, not a legal one.")},
	{"PREM_PT", workforce.TierPremium, "Professional tax deduction vs sourced state slab (Karnataka, Maharashtra)", "loc.state, gross, emp.gender, deductions.pt", "Deduct PT per the state slab.", sec("State PT Acts (see params.v1.json)", "Other states reported unchecked.")},
	{"PREM_LWF", workforce.TierPremium, "Labour welfare fund contribution vs state rate", "loc.state, deductions.lwf", "—", eng("State LWF Acts", "No sourced rates loaded: always unchecked.")},
	{"PREM_LEAVE", workforce.TierPremium, "Attendance L codes = Σ leave days", "attendance, leave_days", "Reconcile leave register with the muster roll.", eng(srcData, "")},

	{"PLAT_WAGE_DEFINITION", workforce.TierPlatinum, "Code on Wages s.2(y): excluded components above 50% of total remuneration added back to wages", "earnings.*", "Restructure pay or compute PF/ESI/gratuity on the deemed wages (proposal only).", sec(srcCoW2y, "Applies to wage months from 2025-11-21.")},
}

var catalogueByCode = func() map[string]CheckInfo {
	m := map[string]CheckInfo{}
	for _, c := range Catalogue {
		m[c.Code] = c
	}
	return m
}()

// ChecksForTier lists the check codes of one tier (for /plans).
func ChecksForTier(tier string) []string {
	var out []string
	for _, c := range Catalogue {
		if c.Tier == tier {
			out = append(out, c.Code)
		}
	}
	return out
}
