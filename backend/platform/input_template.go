package platform

import (
	"fmt"
	"strconv"
	"strings"

	"interim-registers/workforce"
)

func buildInputSheets() []sheetSpec {
	key := []colSpec{
		{Name: "employee_code", Req: "required", Kind: kText, Help: "Employee code as used in payroll; must exist in Employees.", Example: "EXAMPLE001"},
		{Name: "location_name", Req: "required", Kind: kText, Help: "Location name exactly as in Locations (or an existing location in Records).", Example: "Example office"},
		{Name: "period", Req: "required", Kind: kPeriod, Units: "YYYY-MM", Help: "Wage month.", Example: "2026-08"},
	}
	locs := sheetSpec{Name: "Locations", Help: "One row per establishment/site. Existing locations with the same name are reused, not changed.", Cols: []colSpec{
		{Name: "location_name", Req: "required", Kind: kText, Help: "Unique name of the location (no / or \\).", Example: "Example office"},
		{Name: "state", Req: "required", Kind: kEnum, Enum: indianStates, Help: "Full state or UT name.", Example: "Karnataka"},
		{Name: "city", Req: "required", Kind: kText, Example: "Bengaluru"},
		{Name: "address", Req: "optional", Kind: kText, Example: "Synthetic address, 1 Example Road"},
		{Name: "zone", Req: "optional", Kind: kText, Help: "Your own grouping, e.g. South.", Example: "South"},
		{Name: "pin", Req: "optional", Kind: kText, Units: "6 digits", Example: "560001"},
		{Name: "establishment_types", Req: "required", Kind: kList, Enum: establishmentTypes, Help: "One or more, separated by ; (e.g. shop;commercial). " + establishmentHint, Example: "shop;commercial"},
		{Name: "principal_employer", Req: "conditional", Kind: kText, Help: "Required when establishment_types includes contractor_site."},
		{Name: "contractor", Req: "conditional", Kind: kText, Help: "Required when establishment_types includes contractor_site."},
		{Name: "nature_of_work", Req: "optional", Kind: kText},
		{Name: "headcount", Req: "optional", Kind: kInt, Units: "persons", Example: "1"},
		{Name: "manager_name", Req: "optional", Kind: kText},
		{Name: "reg_se", Req: "optional", Kind: kText, Help: "Shops & Establishments registration number."},
		{Name: "reg_factory_licence", Req: "optional", Kind: kText},
		{Name: "reg_clra_licence", Req: "optional", Kind: kText},
		{Name: "reg_pf_code", Req: "optional", Kind: kText},
		{Name: "reg_esi_code", Req: "optional", Kind: kText},
		{Name: "reg_pe_site_code", Req: "optional", Kind: kText, Help: "Principal employer's site code at a contractor_site (rule CONT-096)."},
		{Name: "reg_lin", Req: "optional", Kind: kText, Help: "Labour Identification Number (LIN, Shram Suvidha). Printed as the registration number on the Labour Code registers that ask for the LIN."},
		{Name: "mw_zone", Req: "optional", Kind: kText, Example: "Zone I", Help: "Minimum-wage zone as the state notification names it (e.g. Zone I, Zone A). Without it the zone-wise minimum-wage checks cannot run for this place."},
		{Name: "weekly_off", Req: "optional", Kind: kText, Example: "6-day", Help: "5-day (Saturday and Sunday), 6-day (Sunday), or staggered. Needed when the client sends a leave register and no day-by-day attendance."},
		{Name: "weekly_off_day", Req: "optional", Kind: kText, Example: "Wednesday", Help: "For a staggered week, the day that is usually off."},
	}}
	emps := sheetSpec{Name: "Employees", Help: "One row per employee.", Cols: []colSpec{
		{Name: "employee_code", Req: "required", Kind: kText, Help: "Unique employee code.", Example: "EXAMPLE001"},
		{Name: "name", Req: "required", Kind: kText, Example: "Example Employee"},
		{Name: "location_name", Req: "required", Kind: kText, Help: "Home location (from Locations).", Example: "Example office"},
		{Name: "weekly_off_day", Req: "optional", Kind: kText, Example: "Wednesday", Help: "Only for a staggered week, when this person's off day is not the location's usual day."},
		{Name: "father_or_spouse", Req: "optional", Kind: kText, Help: "Needed by several registers.", Example: "Example Parent"},
		{Name: "gender", Req: "optional", Kind: kEnum, Enum: genders, Example: "F"},
		{Name: "dob", Req: "optional", Kind: kDate, Units: "YYYY-MM-DD", Example: "1995-01-31"},
		{Name: "doj", Req: "conditional", Kind: kDate, Units: "YYYY-MM-DD", Help: "Date of joining; needed for registers of employment.", Example: "2024-04-01"},
		{Name: "dol", Req: "optional", Kind: kDate, Units: "YYYY-MM-DD", Help: "Date of leaving, if any."},
		{Name: "designation", Req: "optional", Kind: kText, Example: "Executive"},
		{Name: "department", Req: "optional", Kind: kText, Example: "Administration"},
		{Name: "skill_category", Req: "conditional", Kind: kEnum, Enum: skills, Help: "Needed for minimum-wage checks.", Example: "skilled"},
		{Name: "nature", Req: "optional", Kind: kEnum, Enum: natures, Example: "permanent"},
		{Name: "engaged_via", Req: "optional", Kind: kEnum, Enum: engagedVia, Example: "direct"},
		{Name: "contractor", Req: "optional", Kind: kText, Help: "Contract workers: the contractor that engages them (as named on the location). CLRA registers are prepared per contractor."},
		{Name: "uan", Req: "conditional", Kind: kText, Units: "12 digits", Help: "Required when PF is deducted."},
		{Name: "pf_no", Req: "optional", Kind: kText},
		{Name: "esi_no", Req: "conditional", Kind: kText, Units: "10 digits", Help: "Required when ESI is deducted."},
		{Name: "address", Req: "optional", Kind: kText, Help: "Present (local) address."},
		{Name: "permanent_address", Req: "optional", Kind: kText, Help: "Permanent home address (village, taluk, district)."},
		{Name: "nature_of_work", Req: "optional", Kind: kText, Help: "Brief description of the work done (Equal Remuneration Form D)."},
		{Name: "identification_marks", Req: "optional", Kind: kText, Help: "Printed on employment cards and service certificates."},
		{Name: "blood_group", Req: "optional", Kind: kText, Example: "B+", Help: "Whatever the client wrote, including a non-standard mark such as z+ or I+. It is printed as written. It is not checked against a list."},
		{Name: "aadhaar_masked", Req: "optional", Kind: kMasked, Help: "Aadhaar number MASKED, e.g. XXXX XXXX 1234. Unmasked numbers are rejected.", Example: "XXXX XXXX 1234"},
		{Name: "bank_account_masked", Req: "optional", Kind: kMasked, Help: "Bank account number MASKED, e.g. XXXXXX1234. Unmasked numbers are rejected."},
		{Name: "bank_name", Req: "optional", Kind: kText},
		{Name: "bank_ifsc", Req: "optional", Kind: kText, Units: "11 characters"},
		{Name: "termination_reason", Req: "optional", Kind: kText, Help: "Reason for termination/exit, when dol is set."},
		{Name: "fnf_status", Req: "optional", Kind: kText, Help: "Full-and-final settlement status as your records show it (for example settled, pending), for employees who left. When this column is in the file, rule SEPA-093 checks that every leaver has a status; without it the rule is reported not checked."},
		{Name: "gratuity_forms_filed", Req: "optional", Kind: kEnum, Enum: yesNo, Help: "Y or N: whether the gratuity forms were filed for an employee who left with a qualifying length of service. When this column or gratuity_forms_filed_date is in the file, rule RETN-149 checks it; without them the rule is reported not checked."},
		{Name: "gratuity_forms_filed_date", Req: "optional", Kind: kDate, Units: "YYYY-MM-DD", Help: "Date the gratuity forms were filed. A date counts as filed when gratuity_forms_filed is blank."},
		// Labour Code employee-register particulars (all optional)
		{Name: "surname", Req: "optional", Kind: kText},
		{Name: "place_of_birth", Req: "optional", Kind: kText},
		{Name: "nationality", Req: "optional", Kind: kText, Example: "Indian"},
		{Name: "education_level", Req: "optional", Kind: kText},
		{Name: "mobile", Req: "optional", Kind: kText},
		{Name: "pan", Req: "optional", Kind: kText, Help: "Permanent Account Number, as recorded in the employee register."},
		{Name: "nominee", Req: "optional", Kind: kText, Help: "Nominee(s) recorded in the employee register."},
		{Name: "family_details", Req: "optional", Kind: kText},
		{Name: "pension_scheme", Req: "optional", Kind: kText, Help: "EPS/NPS column of the employee register (e.g. EPS, NPS, none)."},
		{Name: "service_book_no", Req: "optional", Kind: kText},
		{Name: "posting_details", Req: "optional", Kind: kText},
		{Name: "pay_scale", Req: "optional", Kind: kText, Help: "Pay / scale of pay as recorded in the employee register."},
		{Name: "promotion_details", Req: "optional", Kind: kText, Help: "Promotions with dates, as recorded."},
		// Inter-State migrant workman particulars (all optional)
		{Name: "home_state", Req: "optional", Kind: kText, Help: "Inter-State migrant workman: home state."},
		{Name: "home_district", Req: "optional", Kind: kText},
		{Name: "recruitment_date", Req: "optional", Kind: kDate, Units: "YYYY-MM-DD", Help: "Date of recruitment (migrant workman)."},
		{Name: "displacement_date", Req: "optional", Kind: kDate, Units: "YYYY-MM-DD"},
		{Name: "displacement_allowance", Req: "optional", Kind: kMoney, Units: "INR", Help: "Displacement allowance paid."},
		{Name: "displacement_paid_date", Req: "optional", Kind: kDate, Units: "YYYY-MM-DD"},
		{Name: "journey_from", Req: "optional", Kind: kText},
		{Name: "journey_to", Req: "optional", Kind: kText},
		{Name: "journey_mode", Req: "optional", Kind: kText, Help: "Mode of travel."},
		{Name: "journey_outward_fare", Req: "optional", Kind: kMoney, Units: "INR"},
		{Name: "journey_return_fare", Req: "optional", Kind: kMoney, Units: "INR"},
		{Name: "journey_allowance", Req: "optional", Kind: kMoney, Units: "INR", Help: "Total journey allowance paid."},
		{Name: "journey_paid_date", Req: "optional", Kind: kDate, Units: "YYYY-MM-DD"},
	}}
	mcols := append([]colSpec{}, key...)
	mcols = append(mcols,
		colSpec{Name: "rate_of_wages", Req: "optional", Kind: kMoney, Units: "INR", Help: "Rate per rate_basis (e.g. monthly basic + DA).", Example: "20000.00"},
		colSpec{Name: "rate_basis", Req: "optional", Kind: kEnum, Enum: rateBases, Example: "monthly"},
		colSpec{Name: "daily_wages", Req: "optional", Kind: kText, Help: "Amounts paid on each day, separated by semicolons, when the client does not send one monthly wage."},
		colSpec{Name: "days_payable", Req: "optional", Kind: kQty, Units: "days", Example: "31"},
		colSpec{Name: "days_worked", Req: "optional", Kind: kQty, Units: "days", Example: "26"},
		colSpec{Name: "weekly_offs", Req: "optional", Kind: kQty, Units: "days", Example: "5"},
		colSpec{Name: "holidays", Req: "optional", Kind: kQty, Units: "days", Example: "0"},
		colSpec{Name: "ot_hours", Req: "optional", Kind: kQty, Units: "hours", Example: "0"},
		colSpec{Name: "ot_rate", Req: "optional", Kind: kMoney, Units: "INR per hour", Help: "Overtime rate of wages."},
		colSpec{Name: "ot_dates", Req: "optional", Kind: kText, Help: "Dates on which overtime was worked, e.g. 05, 12, 19."},
		colSpec{Name: "ot_extent", Req: "optional", Kind: kText, Help: "Extent of overtime on each occasion, e.g. 2, 2, 2 h."},
		colSpec{Name: "ot_payment_date", Req: "optional", Kind: kDate, Units: "YYYY-MM-DD", Help: "Date on which overtime wages were paid."},
		colSpec{Name: "normal_hours", Req: "optional", Kind: kQty, Units: "hours per day"},
		colSpec{Name: "units_worked", Req: "optional", Kind: kQty, Units: "units", Help: "Units of work done (piece-rated workers)."},
		colSpec{Name: "leave_opening", Req: "optional", Kind: kQty, Units: "days", Help: "Earned-leave balance at the start of the month."},
		colSpec{Name: "leave_earned", Req: "optional", Kind: kQty, Units: "days", Help: "Earned leave accrued in the month."},
		colSpec{Name: "leave_closing", Req: "optional", Kind: kQty, Units: "days", Help: "Earned-leave balance at the end of the month."},
		colSpec{Name: "leave_encashment_days", Req: "optional", Kind: kQty, Units: "days", Help: "Earned-leave days encashed in the month (the amount goes in earn_leave_encashment). When this column is in the file, rule LEAV-087 checks the days against leave_opening + leave_earned; without it the rule is reported not checked."},
	)
	for _, l := range leaveAccountColumns {
		mcols = append(mcols, colSpec{Name: l.col, Req: "optional", Kind: kQty, Units: "days", Help: l.typ + " leave account: " + l.field + " (days)."})
	}
	mcols = append(mcols,
		colSpec{Name: "wage_period_kind", Req: "optional", Kind: kEnum, Enum: wageKinds, Help: "Duration of payment of wages."},
		colSpec{Name: "payment_ref", Req: "optional", Kind: kText, Help: "Bank transaction ID (or receipt reference) of the wage payment."},
		colSpec{Name: "shift", Req: "optional", Kind: kText},
		colSpec{Name: "tour_details", Req: "optional", Kind: kText, Help: "Brief details of tour or assignment outside the work place."},
	)
	for _, rc := range rateColumns {
		mcols = append(mcols, colSpec{Name: rc.col, Req: "optional", Kind: kMoney, Units: "INR per wage period", Help: "Rate of wages: " + rc.key + "."})
	}
	for _, l := range leaveColumns {
		mcols = append(mcols, colSpec{Name: l.col, Req: "optional", Kind: kQty, Units: "days", Help: "Leave days of type " + l.key + "; blank = not supplied."})
	}
	examples := map[string]string{"basic": "15000.00", "da": "5000.00", "hra": "6000.00", "conveyance": "1600.00", "special": "2400.00", "ot_wages": "0.00",
		"pf": "1800.00", "esi": "0.00", "pt": "200.00", "lwf": "0.00"}
	for _, k := range workforce.EarningKeys {
		mcols = append(mcols, colSpec{Name: "earn_" + k, Req: "optional", Kind: kMoney, Units: "INR", Help: "Earning: " + k + ". Blank = not supplied (not zero).", Example: examples[k]})
	}
	for _, k := range workforce.DeductionKeys {
		mcols = append(mcols, colSpec{Name: "deduct_" + k, Req: "optional", Kind: kMoney, Units: "INR", Help: "Deduction: " + k + ". Blank = not supplied (not zero).", Example: examples[k]})
	}
	mcols = append(mcols,
		colSpec{Name: "gross", Req: "required", Kind: kMoney, Units: "INR", Help: "Gross earnings as paid.", Example: "30000.00"},
		colSpec{Name: "total_deductions", Req: "required", Kind: kMoney, Units: "INR", Example: "2000.00"},
		colSpec{Name: "net_paid", Req: "required", Kind: kMoney, Units: "INR", Example: "28000.00"},
		colSpec{Name: "payment_date", Req: "optional", Kind: kDate, Units: "YYYY-MM-DD", Example: "2026-09-07"},
		colSpec{Name: "payment_mode", Req: "optional", Kind: kEnum, Enum: payModes, Example: "bank_transfer"},
		colSpec{Name: "remarks", Req: "optional", Kind: kText},
	)
	monthly := sheetSpec{Name: "Monthly", Help: "One row per employee, location and wage month.", Cols: mcols}
	acols := append([]colSpec{}, key...)
	for d := 1; d <= 31; d++ {
		ex := "P"
		if d == 2 || d == 9 || d == 16 || d == 23 || d == 30 {
			ex = "WO"
		}
		acols = append(acols, colSpec{Name: fmt.Sprintf("d%d", d), Req: "optional", Kind: kAtt, Enum: attCodes,
			Help: "Day " + strconv.Itoa(d) + ": P present, A absent, WO weekly off, H holiday, HD half day, or the client's leave abbreviation (CL, SL, EL, PL). Blank = not employed or not supplied.", Example: ex})
	}
	for d := 1; d <= 31; d++ {
		acols = append(acols, colSpec{Name: fmt.Sprintf("t%d", d), Req: "optional", Kind: kTimeRange, Units: "HH:MM-HH:MM",
			Help: "Day " + strconv.Itoa(d) + ": time in and time out, e.g. 09:00-18:00; blank = not supplied."})
	}
	att := sheetSpec{Name: "Attendance", Help: "Daily attendance codes (and optional in-out times); one row per employee, location and month. Days beyond the month must be blank.", Cols: acols}
	ecols := append([]colSpec{}, key...)
	ecols = append(ecols,
		colSpec{Name: "type", Req: "required", Kind: kEnum, Enum: eventTypes, Help: "fine | damage | advance", Example: "advance"},
		colSpec{Name: "date", Req: "required", Kind: kDate, Units: "YYYY-MM-DD", Example: "2026-08-05"},
		colSpec{Name: "amount", Req: "required", Kind: kMoney, Units: "INR", Example: "1000.00"},
		colSpec{Name: "particulars", Req: "optional", Kind: kText, Example: "Salary advance"},
		colSpec{Name: "installment", Req: "optional", Kind: kText, Help: "Instalment details for advances/damages.", Example: "500.00 × 2"},
		colSpec{Name: "showed_cause", Req: "optional", Kind: kText, Help: "Fines/damages: whether the worker showed cause, and the date (e.g. Yes, 2026-08-06)."},
		colSpec{Name: "heard_by", Req: "optional", Kind: kText, Help: "Fines/damages: person in whose presence the explanation was heard."},
		colSpec{Name: "first_recovery", Req: "optional", Kind: kDate, Units: "YYYY-MM-DD", Help: "Date the first instalment was recovered."},
		colSpec{Name: "last_recovery", Req: "optional", Kind: kDate, Units: "YYYY-MM-DD", Help: "Date the last instalment was recovered."},
		colSpec{Name: "repaid", Req: "optional", Kind: kText, Help: "Advances: instalments repaid with dates / postponements granted."},
		colSpec{Name: "realised_on", Req: "optional", Kind: kDate, Units: "YYYY-MM-DD", Help: "Date on which the whole amount was realised."},
	)
	events := sheetSpec{Name: "Events", Help: "Fines, damages/losses and advances. The matching Monthly row must exist.", Cols: ecols}
	accCols := append([]colSpec{}, key...)
	accCols = append(accCols,
		colSpec{Name: "date", Req: "conditional", Kind: kDate, Units: "YYYY-MM-DD", Help: "Date of the injury. Needed only for a row that records an accident; a row with only N/A or blanks is not an accident and is skipped. A recorded accident without a date is kept and flagged in the checks (REG-009).", Example: "2026-08-12"},
		colSpec{Name: "time", Req: "optional", Kind: kTime, Units: "HH:MM", Example: "10:45"},
		colSpec{Name: "place", Req: "optional", Kind: kText, Example: "Assembly line 2"},
		colSpec{Name: "cause", Req: "optional", Kind: kText, Help: "Cause of injury.", Example: "Hand caught between trolley and rack"},
		colSpec{Name: "nature", Req: "optional", Kind: kText, Help: "Nature of injury.", Example: "Bruise, left hand"},
		colSpec{Name: "activity", Req: "optional", Kind: kText, Help: "What exactly the injured person was doing."},
		colSpec{Name: "shift", Req: "optional", Kind: kText},
		colSpec{Name: "notice_date", Req: "optional", Kind: kDate, Units: "YYYY-MM-DD", Help: "Date notice of the injury was given."},
		colSpec{Name: "notice_time", Req: "optional", Kind: kTime, Units: "HH:MM"},
		colSpec{Name: "notice_by", Req: "optional", Kind: kText, Help: "Name, occupation and address of the person giving notice."},
		colSpec{Name: "witnesses", Req: "optional", Kind: kText, Help: "Names, addresses and occupations of two witnesses."},
		colSpec{Name: "report_date", Req: "optional", Kind: kDate, Units: "YYYY-MM-DD", Help: "Date of report to the Inspector / ESIC."},
		colSpec{Name: "return_date", Req: "optional", Kind: kDate, Units: "YYYY-MM-DD", Help: "Date the injured person returned to work."},
		colSpec{Name: "days_absent", Req: "optional", Kind: kQty, Units: "days"},
	)
	accidents := sheetSpec{Name: "Accidents", Help: "Optional. Accident book entries (ESI Form 11, Factories register of accidents); one row per accident, only for employees who had one. N/A, NA, nil, none, - and blank mean no value. The matching Monthly row must exist.", Cols: accCols}
	matCols := append([]colSpec{}, key...)
	matCols = append(matCols,
		colSpec{Name: "laid_off", Req: "optional", Kind: kText, Help: "Dates (with month and year) on which she was employed, laid off and not employed."},
		colSpec{Name: "days_employed", Req: "optional", Kind: kQty, Units: "days", Help: "Days actually employed in the 12 months before the expected delivery."},
		colSpec{Name: "notice_date", Req: "optional", Kind: kDate, Units: "YYYY-MM-DD", Help: "Notice under section 6.", Example: "2026-08-10"},
		colSpec{Name: "discharge_date", Req: "optional", Kind: kDate, Units: "YYYY-MM-DD", Help: "Date of discharge/dismissal, if any."},
		colSpec{Name: "proof_pregnancy_date", Req: "optional", Kind: kDate, Units: "YYYY-MM-DD"},
		colSpec{Name: "child_birth_date", Req: "optional", Kind: kDate, Units: "YYYY-MM-DD"},
		colSpec{Name: "proof_delivery_date", Req: "optional", Kind: kDate, Units: "YYYY-MM-DD", Help: "Proof of delivery/miscarriage/death."},
		colSpec{Name: "proof_illness_date", Req: "optional", Kind: kDate, Units: "YYYY-MM-DD", Help: "Proof of illness under section 10."},
		colSpec{Name: "advance_date", Req: "optional", Kind: kDate, Units: "YYYY-MM-DD", Help: "Maternity benefit paid in advance of expected delivery."},
		colSpec{Name: "advance_amount", Req: "optional", Kind: kMoney, Units: "INR"},
		colSpec{Name: "subsequent_date", Req: "optional", Kind: kDate, Units: "YYYY-MM-DD", Help: "Subsequent payment of maternity benefit."},
		colSpec{Name: "subsequent_amount", Req: "optional", Kind: kMoney, Units: "INR"},
		colSpec{Name: "bonus_date", Req: "optional", Kind: kDate, Units: "YYYY-MM-DD", Help: "Medical bonus under section 8."},
		colSpec{Name: "bonus_amount", Req: "optional", Kind: kMoney, Units: "INR"},
		colSpec{Name: "leave_s9_date", Req: "optional", Kind: kDate, Units: "YYYY-MM-DD", Help: "Wages for leave for miscarriage / MTP / tubectomy (MB Act ss.9, 9A; SS Code s.65(1),(3))."},
		colSpec{Name: "leave_s9_amount", Req: "optional", Kind: kMoney, Units: "INR"},
		colSpec{Name: "leave_s10_date", Req: "optional", Kind: kDate, Units: "YYYY-MM-DD", Help: "Wages for leave for illness arising out of pregnancy etc. (MB Act s.10; SS Code s.65(2))."},
		colSpec{Name: "leave_s10_amount", Req: "optional", Kind: kMoney, Units: "INR"},
		colSpec{Name: "leave_s10_period", Req: "optional", Kind: kText, Help: "Period of leave granted under section 10."},
		colSpec{Name: "nominee", Req: "optional", Kind: kText, Help: "Person nominated by the woman under section 6."},
		colSpec{Name: "death_details", Req: "optional", Kind: kText, Help: "If the woman dies: date of death, payee, amount and date of payment."},
		colSpec{Name: "child_survives_details", Req: "optional", Kind: kText, Help: "If the woman dies and the child survives: payee and period."},
	)
	maternity := sheetSpec{Name: "Maternity", Help: "Optional. Maternity Benefit register facts; at most one row per employee, location and month (the month the entries were made). The matching Monthly row must exist.", Cols: matCols}
	bonCols := append([]colSpec{}, key...)
	bonCols = append(bonCols,
		colSpec{Name: "accounting_year", Req: "optional", Kind: kText, Units: "YYYY-YY", Help: "Accounting year the bonus is for, e.g. 2024-25 (read as 1 April to 31 March).", Example: "2024-25"},
		colSpec{Name: "eligible", Req: "optional", Kind: kEnum, Enum: []string{"Y", "N"}},
		colSpec{Name: "percentage", Req: "optional", Kind: kQty, Units: "%", Example: "8.33"},
		colSpec{Name: "amount", Req: "optional", Kind: kMoney, Units: "INR", Help: "Amount of bonus payable."},
		colSpec{Name: "puja_interim_paid", Req: "optional", Kind: kMoney, Units: "INR", Help: "Puja / customary or interim bonus already paid."},
		colSpec{Name: "net_payable", Req: "optional", Kind: kMoney, Units: "INR", Help: "Balance / net amount payable."},
		colSpec{Name: "payment_date", Req: "optional", Kind: kDate, Units: "YYYY-MM-DD"},
		colSpec{Name: "remarks", Req: "optional", Kind: kText},
	)
	bonus := sheetSpec{Name: "Bonus", Help: "Optional. Payment of Bonus register facts; at most one row per employee, location and month (the month the bonus was paid). The matching Monthly row must exist.", Cols: bonCols}
	leave := sheetSpec{Name: "Leave", Help: "Optional. Use this when the client has a leave register and no day-by-day attendance. One row is one spell: who, from which date, to which date, and their abbreviation (CL, SL, or their own). Those dates are marked on the attendance register. Every other day stays blank. A blank is not present.", Cols: []colSpec{
		{Name: "employee_code", Req: "required", Kind: kText, Example: "EXAMPLE001"},
		{Name: "location_name", Req: "required", Kind: kText, Example: "Example office"},
		{Name: "from_date", Req: "required", Kind: kDate, HalfDay: true, Units: "YYYY-MM-DD", Example: "2026-08-03", Help: "First day of the leave spell. Add \"Half Day\" (or HD, Half, 1/2) after the date when that day is a half day, e.g. 2026-08-03 Half Day."},
		{Name: "to_date", Req: "required", Kind: kDate, HalfDay: true, Units: "YYYY-MM-DD", Example: "2026-08-04", Help: "Last day of the leave spell, inclusive. Add \"Half Day\" after the date when that day is a half day."},
		{Name: "abbreviation", Req: "required", Kind: kText, Example: "CL", Help: "The client's leave mark. It is printed on those days of the attendance register. \"CL Half Day\" (or CL HD) makes every day of the spell a half day; a half day is marked HD on the attendance register, as on the Attendance sheet."},
		{Name: "days", Req: "optional", Kind: kQty, Units: "days", Help: "The number of days on the client's leave register (half days count 0.5). If you fill it, it must equal the dates from start to end."},
	}}
	return []sheetSpec{locs, emps, monthly, att, events, accidents, maternity, bonus, leave}
}

func sheetByName(name string) (sheetSpec, bool) {
	for _, s := range inputSheets {
		if strings.EqualFold(s.Name, name) {
			return s, true
		}
	}
	return sheetSpec{}, false
}

func kindLabel(c colSpec) string {
	switch c.Kind {
	case kMoney:
		return "money (exact decimal, max 2 places)"
	case kQty:
		return "number (max 2 decimal places)"
	case kInt:
		return "whole number"
	case kDate:
		return "date YYYY-MM-DD"
	case kPeriod:
		return "month YYYY-MM"
	case kEnum, kAtt:
		return "one of the accepted values"
	case kList:
		return "list separated by ;"
	case kTime:
		return "time HH:MM (24 h)"
	case kMasked:
		return "masked text (at most 4 digits visible)"
	case kTimeRange:
		return "time in-out HH:MM-HH:MM (24 h)"
	}
	return "text"
}

// inputTemplateXLSX returns the template workbook: header + one example row
// per sheet, plus a README sheet describing every column.
func inputTemplateXLSX() ([]byte, error) {
	var sheets []xlsxSheet
	var bonusSheet *xlsxSheet
	readme := [][]string{
		{"Records input template (v2)"},
		{"Fill one sheet per topic. Row 1 holds the column names (do not rename them). Row 2 is an EXAMPLE row: overwrite or delete it."},
		{"Enter values only: formulas, macros and merged headers are rejected. Money is in INR as exact decimals (e.g. 15000.00). A blank cell means 'not supplied' and is never treated as zero."},
		{"Use only synthetic or properly authorised data."},
		{},
		{"sheet", "column", "requirement", "type / units", "accepted values / notes"},
	}
	for _, sh := range inputSheets {
		var hdr, ex []string
		var widths []float64
		for _, c := range sh.Cols {
			hdr = append(hdr, c.Name)
			ex = append(ex, c.Example)
			w := float64(len(c.Name)) + 4
			if w < 10 {
				w = 10
			}
			widths = append(widths, w)
			units := kindLabel(c)
			if c.Units != "" {
				units += "; " + c.Units
			}
			notes := c.Help
			if len(c.Enum) > 0 && c.Kind != kAtt {
				vals := strings.Join(c.Enum, " | ")
				if c.Name == "state" {
					vals = "28 states, 8 union territories or New Delhi (e.g. Karnataka, Tamil Nadu, Delhi)"
				}
				notes = strings.TrimSpace(notes + " Accepted: " + vals)
			}
			readme = append(readme, []string{sh.Name, c.Name, c.Req, units, notes})
		}
		// Example rows only make sense once per entity; the Events example
		// references the Monthly example row.
		sheet := xlsxSheet{Name: sh.Name, Rows: [][]string{hdr, ex}, Widths: widths, Bold: 1}
		if sh.Name == "Bonus" {
			// added after the Notices sheet set: earlier sheets keep their positions
			bonusSheet = &sheet
			continue
		}
		sheets = append(sheets, sheet)
	}
	readme = append(readme, []string{}, []string{"Sheet notes"})
	for _, sh := range inputSheets {
		readme = append(readme, []string{sh.Name, sh.Help})
	}
	// team gaps items 7 and 10 (9 Dec 2026)
	readme = append(readme, []string{"Dates", dateFormatHint}, []string{"Locations", mwZoneReadme})
	// optional Notices sheet set (notices_upload.go)
	nsheets, nreadme := noticeTemplateSheets()
	sheets = append(sheets, nsheets...)
	if bonusSheet != nil {
		sheets = append(sheets, *bonusSheet)
	}
	readme = append(readme, nreadme...)
	sheets = append(sheets, xlsxSheet{Name: "README", Rows: readme, Widths: []float64{14, 22, 13, 34, 90}, Bold: 0})
	return writeXLSX(sheets)
}

// datasetToSheets exports a dataset in the input-template layout.
func datasetToSheets(ds workforce.Dataset, locs []workforce.Location) []xlsxSheet {
	locName := map[string]string{}
	for _, l := range locs {
		locName[l.ID] = l.Name
	}
	row := func(sh sheetSpec, vals map[string]string, extra ...map[string]string) []string {
		out := make([]string, len(sh.Cols))
		for i, c := range sh.Cols {
			out[i] = vals[c.Name]
			for _, x := range extra {
				if out[i] == "" {
					out[i] = x[c.Name]
				}
			}
		}
		return out
	}
	hdr := func(sh sheetSpec) []string {
		var h []string
		for _, c := range sh.Cols {
			h = append(h, c.Name)
		}
		return h
	}
	used := map[string]bool{}
	for _, e := range ds.Employees {
		used[e.LocationID] = true
	}
	for _, m := range ds.Months {
		used[m.LocationID] = true
	}
	var out []xlsxSheet
	ls, _ := sheetByName("Locations")
	lrows := [][]string{hdr(ls)}
	for _, l := range locs {
		if !used[l.ID] {
			continue
		}
		v := map[string]string{"location_name": l.Name, "state": l.State, "city": l.City, "address": l.Address, "zone": l.Zone, "pin": l.PIN,
			"establishment_types": strings.Join(l.EstablishmentTypes, ";"), "principal_employer": l.PrincipalEmployer, "contractor": l.Contractor,
			"nature_of_work": l.NatureOfWork, "manager_name": l.ManagerName, "mw_zone": l.MWZone}
		if l.Headcount > 0 {
			v["headcount"] = strconv.Itoa(l.Headcount)
		}
		for _, rc := range locRegCols {
			v[rc.col] = l.Registrations[rc.key]
		}
		lrows = append(lrows, row(ls, v))
	}
	out = append(out, xlsxSheet{Name: ls.Name, Rows: lrows, Bold: 1})
	es, _ := sheetByName("Employees")
	erows := [][]string{hdr(es)}
	for _, e := range ds.Employees {
		erows = append(erows, row(es, map[string]string{"employee_code": e.Code, "name": e.Name, "location_name": locName[e.LocationID],
			"father_or_spouse": e.FatherOrSpouse, "gender": e.Gender, "dob": e.DOB, "doj": e.DOJ, "dol": e.DOL, "designation": e.Designation,
			"department": e.Department, "skill_category": e.SkillCategory, "nature": e.Nature, "engaged_via": e.EngagedVia,
			"uan": e.UAN, "pf_no": e.PFNo, "esi_no": e.ESINo, "address": e.Address,
			"permanent_address": e.PermanentAddress, "nature_of_work": e.NatureOfWork, "identification_marks": e.IdentificationMarks,
			"blood_group": e.BloodGroup, "aadhaar_masked": e.AadhaarMasked, "bank_account_masked": e.BankAccountMasked,
			"bank_name": e.BankName, "bank_ifsc": e.BankIFSC, "termination_reason": e.TerminationReason}, structValues(e)))
	}
	out = append(out, xlsxSheet{Name: es.Name, Rows: erows, Bold: 1})
	ms, _ := sheetByName("Monthly")
	as, _ := sheetByName("Attendance")
	evs, _ := sheetByName("Events")
	acs, _ := sheetByName("Accidents")
	mts, _ := sheetByName("Maternity")
	bns, _ := sheetByName("Bonus")
	mrows, arows, evrows := [][]string{hdr(ms)}, [][]string{hdr(as)}, [][]string{hdr(evs)}
	acrows, mtrows, bnrows := [][]string{hdr(acs)}, [][]string{hdr(mts)}, [][]string{hdr(bns)}
	for _, m := range ds.Months {
		k := map[string]string{"employee_code": m.EmployeeCode, "location_name": locName[m.LocationID], "period": m.Period}
		v := map[string]string{"rate_of_wages": m.RateOfWages, "rate_basis": m.RateBasis, "days_payable": m.DaysPayable, "days_worked": m.DaysWorked,
			"weekly_offs": m.WeeklyOffs, "holidays": m.Holidays, "ot_hours": m.OTHours, "gross": m.Gross, "total_deductions": m.TotalDeduct,
			"net_paid": m.NetPaid, "payment_date": m.PaymentDate, "payment_mode": m.PaymentMode, "remarks": m.Remarks,
			"ot_rate": m.OTRate, "ot_dates": m.OTDates, "ot_extent": m.OTExtent, "ot_payment_date": m.OTPaymentDate, "normal_hours": m.NormalHours,
			"units_worked": m.UnitsWorked, "leave_opening": m.LeaveOpening, "leave_earned": m.LeaveEarned, "leave_closing": m.LeaveClosing,
			"leave_encashment_days": m.LeaveEncashmentDays}
		for kk, vv := range k {
			v[kk] = vv
		}
		for _, l := range leaveColumns {
			v[l.col] = m.LeaveDays[l.key]
		}
		for _, l := range leaveAccountColumns {
			v[l.col] = map[string]map[string]string{"opening": m.LeaveOpeningBy, "earned": m.LeaveEarnedBy, "closing": m.LeaveClosingBy}[l.field][l.typ]
		}
		v["wage_period_kind"], v["payment_ref"], v["shift"], v["tour_details"] = m.WagePeriodKind, m.PaymentRef, m.Shift, m.TourDetails
		for _, rc := range rateColumns {
			v[rc.col] = m.Rates[rc.key]
		}
		for kk, vv := range m.Earnings {
			v["earn_"+kk] = vv
		}
		for kk, vv := range m.Deductions {
			v["deduct_"+kk] = vv
		}
		mrows = append(mrows, row(ms, v))
		if len(m.Attendance) > 0 || len(m.InOut) > 0 {
			a := map[string]string{}
			for kk, vv := range k {
				a[kk] = vv
			}
			for i, c := range m.Attendance {
				a[fmt.Sprintf("d%d", i+1)] = c
			}
			for i, t := range m.InOut {
				a[fmt.Sprintf("t%d", i+1)] = t
			}
			arows = append(arows, row(as, a))
		}
		for _, grp := range []struct {
			t  string
			ev []workforce.Event
		}{{"fine", m.Fines}, {"damage", m.Damages}, {"advance", m.Advances}} {
			for _, e := range grp.ev {
				v := map[string]string{"type": grp.t, "date": e.Date, "amount": e.Amount, "particulars": e.Particulars, "installment": e.Installment,
					"showed_cause": e.ShowedCause, "heard_by": e.HeardBy, "first_recovery": e.FirstRecovery, "last_recovery": e.LastRecovery,
					"repaid": e.Repaid, "realised_on": e.RealisedOn}
				for kk, vv := range k {
					v[kk] = vv
				}
				evrows = append(evrows, row(evs, v))
			}
		}
		for _, a := range m.Accidents {
			v := structValues(a)
			for kk, vv := range k {
				v[kk] = vv
			}
			acrows = append(acrows, row(acs, v))
		}
		if m.Maternity != nil {
			v := structValues(*m.Maternity)
			for kk, vv := range k {
				v[kk] = vv
			}
			mtrows = append(mtrows, row(mts, v))
		}
		if m.Bonus != nil {
			v := structValues(*m.Bonus)
			for kk, vv := range k {
				v[kk] = vv
			}
			bnrows = append(bnrows, row(bns, v))
		}
	}
	out = append(out, xlsxSheet{Name: ms.Name, Rows: mrows, Bold: 1}, xlsxSheet{Name: as.Name, Rows: arows, Bold: 1}, xlsxSheet{Name: evs.Name, Rows: evrows, Bold: 1})
	if len(acrows) > 1 {
		out = append(out, xlsxSheet{Name: acs.Name, Rows: acrows, Bold: 1})
	}
	if len(mtrows) > 1 {
		out = append(out, xlsxSheet{Name: mts.Name, Rows: mtrows, Bold: 1})
	}
	if len(bnrows) > 1 {
		out = append(out, xlsxSheet{Name: bns.Name, Rows: bnrows, Bold: 1})
	}
	return out
}
