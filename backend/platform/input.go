package platform

// The Records input template: sheets Locations, Employees, Monthly,
// Attendance, Events, Accidents, Maternity, Bonus (+ README). Every column added
// after the first release is optional, and the Accidents, Maternity and Bonus sheets
// are optional, so workbooks made from older templates still upload. The same column specification drives the
// generated template, the README sheet, the upload parser and the dataset →
// workbook export used for round-trip tests.

import (
	"bytes"
	"encoding/csv"
	"fmt"
	"io"
	"reflect"
	"strconv"
	"strings"
	"time"

	"interim-registers/workforce"
	"math"
)

type colKind int

const (
	kText colKind = iota
	kMoney
	kQty
	kInt
	kDate
	kPeriod
	kEnum
	kAtt
	kList
	kTime      // HH:MM (24 h); an Excel time fraction is converted
	kMasked    // identifier stored masked: at most 4 digits may be visible
	kTimeRange // time in-out "HH:MM-HH:MM" (24 h)
)

type colSpec struct {
	Name    string
	Req     string // required | conditional | optional
	Kind    colKind
	Enum    []string
	Units   string
	Help    string
	Example string
	HalfDay bool // a date that may carry a half-day marker ("2026-09-03 Half Day"); input_dates.go
}

type sheetSpec struct {
	Name string
	Help string
	Cols []colSpec
}

func (s sheetSpec) col(name string) int {
	for i, c := range s.Cols {
		if c.Name == name {
			return i
		}
	}
	return -1
}

var (
	genders     = []string{"M", "F", "T"}
	yesNo       = []string{"Y", "N"}
	skills      = []string{"unskilled", "semi_skilled", "skilled", "highly_skilled"}
	natures     = []string{"permanent", "temporary", "contract", "apprentice"}
	engagedVia  = []string{"direct", "contractor"}
	rateBases   = []string{"monthly", "daily", "piece"}
	payModes    = []string{"bank_transfer", "cheque", "cash", "upi"}
	eventTypes  = []string{"fine", "damage", "advance"}
	attCodes    = []string{"P", "A", "L", "WO", "H", "HD"}
	wageKinds   = []string{"monthly", "fortnightly", "weekly", "daily", "piece_rated"}
	rateColumns = []struct{ col, key string }{{"rate_basic", "basic"}, {"rate_da", "da"}, {"rate_allowances", "allowances"}}
	// leaveAccountColumns: leave account by type (EL uses leave_opening / leave_earned / leave_closing).
	leaveAccountColumns = []struct{ col, typ, field string }{
		{"leave_cl_opening", "CL", "opening"}, {"leave_cl_earned", "CL", "earned"}, {"leave_cl_closing", "CL", "closing"},
		{"leave_sl_opening", "SL", "opening"}, {"leave_sl_earned", "SL", "earned"}, {"leave_sl_closing", "SL", "closing"},
		{"leave_other_opening", "other", "opening"}, {"leave_other_earned", "other", "earned"}, {"leave_other_closing", "other", "closing"}}
	leaveColumns = []struct{ col, key string }{{"leave_el", "EL"}, {"leave_cl", "CL"}, {"leave_sl", "SL"}, {"leave_ml", "ML"}, {"leave_other", "other"}}
	locRegCols   = []struct{ col, key string }{{"reg_se", "se"}, {"reg_factory_licence", "factory_licence"}, {"reg_clra_licence", "clra_licence"}, {"reg_pf_code", "pf_code"}, {"reg_esi_code", "esi_code"}, {"reg_pe_site_code", "pe_site_code"}, {"reg_lin", "lin"}}
)

var inputSheets = buildInputSheets()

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

// ---------- parsing ----------

type uploadError struct {
	Sheet   string `json:"sheet"`
	Row     int    `json:"row"`
	Column  string `json:"column"`
	Message string `json:"message"`
}

const maxUploadErrors = 200

type rawSheet struct {
	name string
	rows [][]xcell
}

type parsedUpload struct {
	// locUpdates: registration numbers (reg_lin, reg_pf_code, ...) and the
	// MW zone supplied on the Locations sheet for an existing location that
	// differ from its profile; applied with the upload (applyLocationUpdates).
	locUpdates map[string]locUpdate

	// condWarnings: advisory lines for conditional Locations columns that
	// were left blank (upload_conditional.go); never a refusal.
	condWarnings []uploadWarning

	newLocs   []workforce.Location // to create (no ID yet)
	locByName map[string]string    // lower(name) → existing id, or "new:<i>"
	employees []workforce.Employee // LocationID holds lower(location name) until resolved
	months    []workforce.MonthRecord
	empRows   []int
	monthRows []int
	// notes are intake notes: values adjusted or not read in advisory
	// columns. They are saved on the dataset and listed by rule DQ-016.
	notes []uploadError
	// supplied lists the optional columns that were in a header row
	// ("Sheet.column"); see workforce.Dataset.SuppliedColumns.
	supplied []string
}

// checkColumns are the optional input columns that make a validation rule
// checkable: SEPA-093 (FnF status), LEAV-087 (leave encashment days) and
// RETN-149 (gratuity forms filed). A rule is checked only when its column
// is in the upload's header, so a blank cell under a column the client did
// send is a gap, while a file without the column leaves the rule not checked.
var checkColumns = []string{"Employees.fnf_status", "Employees.gratuity_forms_filed", "Employees.gratuity_forms_filed_date", "Monthly.leave_encashment_days"}

// suppliedColumns returns the checkColumns present in the header row of raw.
func suppliedColumns(raw map[string]rawSheet) []string {
	var out []string
	for _, key := range checkColumns {
		sheet, col, _ := strings.Cut(key, ".")
		for name, rs := range raw {
			if !strings.EqualFold(name, sheet) || len(rs.rows) == 0 {
				continue
			}
			for _, h := range rs.rows[0] {
				if strings.ToLower(strings.TrimSpace(h.V)) == col {
					out = append(out, key)
					break
				}
			}
			break
		}
	}
	return out
}

func (p *parsedUpload) employeesRow(i int) int { return p.empRows[i] }

// errList holds the errors that reject an upload and the notes that do
// not. A note is a value that was adjusted or not read in a column that is
// not structural. The dataset is saved and the advisory lists the note.
type errList struct {
	list  []uploadError
	notes []uploadError
}

func (e *errList) add(sheet string, row int, col, format string, a ...any) {
	if len(e.list) < maxUploadErrors {
		e.list = append(e.list, uploadError{Sheet: sheet, Row: row, Column: col, Message: fmt.Sprintf(format, a...)})
	}
}

const maxIntakeNotes = 2000

func (e *errList) note(sheet string, row int, col, format string, a ...any) {
	if len(e.notes) < maxIntakeNotes {
		e.notes = append(e.notes, uploadError{Sheet: sheet, Row: row, Column: col, Message: fmt.Sprintf(format, a...)})
	}
}

// structuralColumn is a column without which a row cannot be placed or a
// wage register cannot be written: the employee code, the location, the
// wage month, and the gross, deductions and net pay of a wage row. The
// Locations sheet is the establishment master, so all of it is structural.
// Every other column is advisory: a missing or unreadable value is a note.
func structuralColumn(sheet, col string) bool {
	if strings.EqualFold(sheet, "Locations") {
		return true
	}
	switch col {
	case "employee_code", "location_name", "period":
		return true
	}
	if strings.EqualFold(sheet, "Monthly") {
		switch col {
		case "gross", "total_deductions", "net_paid":
			return true
		}
	}
	return false
}

// normCellNote is normCell (the template's exact reading) plus an intake note: the value was read, but
// something was set aside or adjusted (a half-day marker after a date,
// paise to three places). The note goes to the advisory; it is not an error.
func normCellNote(c colSpec, x xcell) (string, string, string) {
	v, msg := normCell(c, x)
	if msg == "" || x.Formula || x.Error {
		return v, msg, ""
	}
	raw := strings.TrimSpace(x.V)
	switch c.Kind {
	case kDate:
		if x.Numeric {
			// A date-time serial (46340.5): the day is the whole part.
			if f, err := strconv.ParseFloat(raw, 64); err == nil && f >= 1 && f < 2958466 && f != math.Trunc(f) {
				if d, ok := excelSerialDate(strconv.FormatFloat(math.Trunc(f), 'f', 0, 64)); ok {
					return d, "", "date-time " + raw + " read as " + d + ": the time of day was set aside"
				}
			}
			return v, msg, ""
		}
		if d, note, bad := lenientDate(raw); bad == "" {
			return d, "", note
		}
	case kMoney:
		if p, note, ok := lenientAmount(raw); ok {
			return fmtMoney(p), "", note
		}
	case kQty:
		if p, note, ok := lenientAmount(raw); ok && p >= 0 {
			s := fmtMoney(p)
			s = strings.TrimSuffix(strings.TrimRight(s, "0"), ".")
			return s, "", note
		}
	}
	return v, msg, ""
}

// normCell validates and normalises one cell according to its column spec,
// exactly. readSheet reads through normCellNote, which is lenient.
func normCell(c colSpec, x xcell) (string, string) {
	if x.Formula {
		return "", "formulas are not accepted; paste values only"
	}
	if x.Error {
		return "", "cell contains a spreadsheet error value"
	}
	v := strings.TrimSpace(x.V)
	if v == "" {
		return "", ""
	}
	switch c.Kind {
	case kText:
		max := 300
		switch c.Name {
		case "remarks", "address", "permanent_address", "notice_by", "witnesses", "death_details", "child_survives_details", "laid_off":
			max = 1000
		}
		t, ok := cleanText(v, max)
		if !ok {
			return "", fmt.Sprintf("text must be plain (no control characters) and at most %d characters", max)
		}
		return t, ""
	case kMoney:
		if x.Numeric {
			var ok bool
			if v, ok = numericToDecimal(v); !ok {
				return "", "not a number"
			}
			// Excel stores 15000.67 as a float. Round to 2 places so
			// 15000.6700000001 is accepted as 15000.67.
			if f, err := strconv.ParseFloat(v, 64); err == nil && !math.IsInf(f, 0) && !math.IsNaN(f) {
				v = strconv.FormatFloat(math.Round(f*100)/100, 'f', 2, 64)
			}
		}
		p, err := parseMoney(v)
		if err != nil {
			return "", "money must be an exact decimal with at most 2 decimal places (e.g. 15000.00)"
		}
		return fmtMoney(p), ""
	case kQty, kInt:
		if x.Numeric {
			var ok bool
			if v, ok = numericToDecimal(v); !ok {
				return "", "not a number"
			}
		}
		if c.Kind == kInt {
			if n, err := strconv.Atoi(v); err != nil || n < 0 {
				return "", "must be a non-negative whole number"
			}
			return v, ""
		}
		p, err := parseMoney(v)
		if err != nil || (p < 0 && !signedLeaveBalance(c.Name)) {
			return "", "must be a non-negative number with at most 2 decimal places"
		}
		s := fmtMoney(p)
		s = strings.TrimSuffix(strings.TrimRight(s, "0"), ".")
		return s, ""
	case kDate:
		return parseDateCell(xcell{V: v, Numeric: x.Numeric}) // input_dates.go
	case kPeriod:
		if x.Numeric {
			d, ok := excelSerialDate(v)
			if !ok {
				return "", "not a valid month"
			}
			return d[:7], ""
		}
		if !validPeriod(v) {
			return "", "period must be YYYY-MM"
		}
		return v, ""
	case kEnum:
		if c.Name == "gratuity_forms_filed" {
			switch strings.ToLower(v) {
			case "yes", "true":
				v = "Y"
			case "no", "false":
				v = "N"
			}
		}
		if c.Name == "state" {
			if st, ok := canonicalState(v); ok {
				return st, ""
			}
		}
		for _, e := range c.Enum {
			if strings.EqualFold(e, v) {
				return e, ""
			}
		}
		if c.Name == "state" {
			return "", "unknown state or union territory"
		}
		return "", "must be one of: " + strings.Join(c.Enum, ", ")
	case kTime:
		if x.Numeric {
			f, err := strconv.ParseFloat(v, 64)
			if err != nil || f < 0 || f >= 1 {
				return "", "time must be HH:MM"
			}
			m := int(f*24*60 + 0.5)
			return fmt.Sprintf("%02d:%02d", m/60, m%60), ""
		}
		if len(v) != 5 || v[2] != ':' {
			return "", "time must be HH:MM"
		}
		h, err1 := strconv.Atoi(v[:2])
		mi, err2 := strconv.Atoi(v[3:])
		if err1 != nil || err2 != nil || h > 23 || mi > 59 {
			return "", "time must be HH:MM"
		}
		return v, ""
	case kMasked:
		t, ok := cleanText(v, 40)
		if !ok {
			return "", "text must be plain and at most 40 characters"
		}
		digits := 0
		for _, r := range t {
			if r >= '0' && r <= '9' {
				digits++
			}
		}
		if digits > 4 {
			return "", "must be masked: at most the last 4 digits may be visible (e.g. XXXX XXXX 1234)"
		}
		return t, ""
	case kTimeRange:
		in, out, ok := strings.Cut(strings.ReplaceAll(v, " ", ""), "-")
		if !ok || !validHHMM(in) || !validHHMM(out) {
			return "", "time in-out must be HH:MM-HH:MM (e.g. 09:00-18:00)"
		}
		return in + "-" + out, ""
	case kAtt:
		return workforce.NormaliseAttendance(v)
	case kList:
		var out []string
		for _, p := range strings.FieldsFunc(v, func(r rune) bool { return r == ';' || r == ',' }) {
			p = strings.ToLower(strings.TrimSpace(p))
			if p == "" {
				continue
			}
			vals := []string{p}
			if !contains(c.Enum, p) {
				var alias []string
				if c.Name == "establishment_types" {
					alias = establishmentTypeAlias(p) // "S&E" → shop;commercial
				}
				if alias == nil {
					msg := "unknown value " + quote(p) + "; accepted: " + strings.Join(c.Enum, ", ")
					if c.Name == "establishment_types" {
						msg += ". " + establishmentHint
					}
					return "", msg
				}
				vals = alias
			}
			for _, p := range vals {
				if !contains(out, p) {
					out = append(out, p)
				}
			}
		}
		if len(out) == 0 {
			return "", "at least one value is required"
		}
		return strings.Join(out, ";"), ""
	}
	return v, ""
}

// sheetRecords maps header names to columns and yields normalised rows.
// rowNo is the 1-based spreadsheet row.
type sheetRow struct {
	rowNo int
	vals  map[string]string
}

func readSheet(sh sheetSpec, raw rawSheet, el *errList) []sheetRow {
	if len(raw.rows) == 0 {
		el.add(sh.Name, 1, "", "header row is missing")
		return nil
	}
	colIdx := map[string]int{}
	for i, h := range raw.rows[0] {
		if h.Formula {
			el.add(sh.Name, 1, colName(i), "formulas are not accepted in the header")
			continue
		}
		name := strings.ToLower(strings.TrimSpace(h.V))
		if name == "" {
			continue
		}
		if sh.col(name) < 0 {
			el.add(sh.Name, 1, name, "unknown column %q", h.V)
			continue
		}
		if _, dup := colIdx[name]; dup {
			el.add(sh.Name, 1, name, "duplicate column")
			continue
		}
		colIdx[name] = i
	}
	for _, c := range sh.Cols {
		if _, ok := colIdx[c.Name]; !ok && c.Req == "required" {
			if structuralColumn(sh.Name, c.Name) {
				el.add(sh.Name, 1, c.Name, "required column is missing")
			} else {
				el.note(sh.Name, 1, c.Name, "column %s is not in the file; treated as not supplied", c.Name)
			}
		}
	}
	var out []sheetRow
	for r := 1; r < len(raw.rows); r++ {
		row := raw.rows[r]
		empty := true
		for _, x := range row {
			if strings.TrimSpace(x.V) != "" || x.Formula {
				empty = false
				break
			}
		}
		if empty {
			continue
		}
		vals := map[string]string{}
		errored := map[string]bool{}
		for i, x := range row {
			if strings.TrimSpace(x.V) == "" && !x.Formula && !x.Error {
				continue
			}
			var spec colSpec
			name := ""
			for n, idx := range colIdx {
				if idx == i {
					name = n
				}
			}
			if name == "" {
				el.add(sh.Name, r+1, colName(i), "value in a column without a recognised header")
				continue
			}
			spec = sh.Cols[sh.col(name)]
			if optionalEventSheet[sh.Name] && !keyTargets[name] && !x.Formula && !x.Error && isNAValue(x.V) {
				continue // "N/A" on an accident row means no value
			}
			halfMarked := false
			if spec.HalfDay && !x.Numeric {
				if rest, half := splitHalfDay(x.V); half {
					x.V = rest
					vals[name+halfDaySuffix] = "1"
					halfMarked = true
				}
			}
			v, msg, note := normCellNote(spec, x)
			if msg != "" {
				errored[name] = true
				// A formula or error cell has no value to keep, and an unmasked
				// identifier must never be stored: those still reject the file.
				if structuralColumn(sh.Name, name) || x.Formula || x.Error || strings.HasSuffix(name, "_masked") {
					el.add(sh.Name, r+1, name, "%s", msg)
				} else {
					el.note(sh.Name, r+1, name, "value %s not read: %s; treated as not supplied", strconvQuote(strings.TrimSpace(x.V)), msg)
				}
				continue
			}
			if note != "" {
				el.note(sh.Name, r+1, name, "%s", note)
			}
			if halfMarked {
				el.note(sh.Name, r+1, name, "half-day marker recorded after the date (the day counts as half a day)")
			}
			vals[name] = v
		}
		for _, c := range sh.Cols {
			// one message per cell: a value that failed its format check
			// is not also reported as missing
			if c.Req == "required" && vals[c.Name] == "" && !errored[c.Name] {
				if _, present := colIdx[c.Name]; present {
					switch {
					case c.Name == "location_name":
						// placed by parseUploadFor: a remote person stays on the
						// establishment that keeps their records
					case structuralColumn(sh.Name, c.Name):
						el.add(sh.Name, r+1, c.Name, "required value is missing")
					default:
						el.note(sh.Name, r+1, c.Name, "value is missing; treated as not supplied")
					}
				}
			}
		}
		out = append(out, sheetRow{rowNo: r + 1, vals: vals})
	}
	return out
}

var uanRe = func(s string) bool {
	if len(s) != 12 {
		return false
	}
	for _, c := range s {
		if c < '0' || c > '9' {
			return false
		}
	}
	return true
}

func locationByID(pu *parsedUpload, existing []workforce.Location, id string) workforce.Location {
	if strings.HasPrefix(id, "new:") {
		n, _ := strconv.Atoi(strings.TrimPrefix(id, "new:"))
		if n >= 0 && n < len(pu.newLocs) {
			return pu.newLocs[n]
		}
	}
	for _, l := range existing {
		if l.ID == id {
			return l
		}
	}
	return workforce.Location{}
}

func employeeByCode(pu *parsedUpload, code string) workforce.Employee {
	for _, e := range pu.employees {
		if e.Code == code {
			return e
		}
	}
	return workforce.Employee{}
}

// leaveDates lists every calendar date from start to end, inclusive.
// A date that is not a real day is omitted by time.Parse failing.
func leaveDates(from, to string) []string {
	a, err1 := time.Parse("2006-01-02", from)
	b, err2 := time.Parse("2006-01-02", to)
	if err1 != nil || err2 != nil || b.Before(a) {
		return nil
	}
	var out []string
	for d := a; !d.After(b) && len(out) <= 366; d = d.AddDate(0, 0, 1) {
		out = append(out, d.Format("2006-01-02"))
	}
	return out
}

// parseUpload validates raw sheets and builds locations, employees and
// months. existing are the org's current locations. csvMonthly is true for
// a Monthly-only CSV upload.
func parseUpload(raw map[string]rawSheet, existing []workforce.Location, sourceTag string, csvMonthly bool) (*parsedUpload, []uploadError) {
	return parseUploadFor(raw, existing, "", sourceTag, csvMonthly)
}

// parseUploadFor parses an upload made in client (entity) ctxEntity: new
// locations of the file are created in it. Employee codes are unique per
// client: two clients may each have an employee "001", and a pay row finds
// its employee within the client of the row's location.
func parseUploadFor(raw map[string]rawSheet, existing []workforce.Location, ctxEntity, sourceTag string, csvMonthly bool) (*parsedUpload, []uploadError) {
	return parseUploadScoped(raw, existing, nil, ctxEntity, sourceTag, csvMonthly)
}

// splitByScope separates the org's locations the caller may load records
// for from those outside its access (another client while a client is
// active, or a location user's other places).
func splitByScope(a *authCtx, all []workforce.Location) (in, out []workforce.Location) {
	if !a.scoped() {
		return all, nil
	}
	for _, l := range all {
		if a.inScope(l.ID) {
			in = append(in, l)
		} else {
			out = append(out, l)
		}
	}
	return in, out
}

// parseUploadScoped is parseUploadFor where existing holds only the
// locations in the caller's scope and outside the others. A name that is
// only a place outside the scope does not resolve to it (that used to end
// in 403 out_of_scope for the whole upload): the Locations sheet creates the
// place in the upload's client, and a row naming it without that is refused
// with the reason.
func parseUploadScoped(raw map[string]rawSheet, existing, outside []workforce.Location, ctxEntity, sourceTag string, csvMonthly bool) (pu *parsedUpload, errs []uploadError) {
	pu, errs = parseUploadScopedRows(raw, existing, outside, ctxEntity, sourceTag, csvMonthly)
	// Team gaps item 7: a contractor site without its principal employer or
	// contractor is a warning on an accepted upload, never a refusal.
	errs = contractorSiteAdvisories(raw, pu, errs)
	return pu, errs
}

func parseUploadScopedRows(raw map[string]rawSheet, existing, outside []workforce.Location, ctxEntity, sourceTag string, csvMonthly bool) (*parsedUpload, []uploadError) {
	el := &errList{}
	for name := range raw {
		if _, ok := sheetByName(name); !ok && !strings.EqualFold(name, "README") {
			el.add(name, 0, "", "unknown sheet (expected Locations, Employees, Monthly, Attendance, Leave, Events, Accidents, Maternity, Bonus)")
		}
	}
	get := func(n string) (rawSheet, bool) {
		for k, v := range raw {
			if strings.EqualFold(k, n) {
				return v, true
			}
		}
		return rawSheet{}, false
	}
	pu := &parsedUpload{locByName: map[string]string{}, supplied: suppliedColumns(raw)}
	entityOf := map[string]string{}
	// Location names are unique per client, so a name may belong to places
	// of two clients: it then means the upload's client's place, and is
	// refused as ambiguous when that client has none (or the name is not
	// unique in it, through an alias).
	cands := map[string][]string{}
	existingByID := map[string]workforce.Location{}
	for _, l := range existing {
		existingByID[l.ID] = l
		key := strings.ToLower(l.Name)
		entityOf[l.ID] = l.EntityID
		if !contains(cands[key], l.ID) {
			cands[key] = append(cands[key], l.ID)
		}
	}
	ambiguous := map[string]bool{}
	otherClient := map[string]bool{} // the name is only a place outside the caller's scope
	for _, l := range outside {
		if _, mine := cands[strings.ToLower(l.Name)]; !mine {
			otherClient[strings.ToLower(l.Name)] = true
		}
	}
	for key, ids := range cands {
		if len(ids) == 1 {
			pu.locByName[key] = ids[0]
			continue
		}
		var mine []string
		for _, id := range ids {
			if entityOf[id] == ctxEntity && ctxEntity != "" {
				mine = append(mine, id)
			}
		}
		if len(mine) == 1 {
			pu.locByName[key] = mine[0]
		} else {
			ambiguous[key] = true
		}
	}
	// Locations
	if rs, ok := get("Locations"); ok {
		sh, _ := sheetByName("Locations")
		seen := map[string]int{}
		for _, r := range readSheet(sh, rs, el) {
			v := r.vals
			name := v["location_name"]
			if name == "" {
				continue
			}
			key := strings.ToLower(name)
			if prev, dup := seen[key]; dup {
				el.add(sh.Name, r.rowNo, "location_name", "duplicate location (also on row %d)", prev)
				continue
			}
			seen[key] = r.rowNo
			if ambiguous[key] {
				el.add(sh.Name, r.rowNo, "location_name", "location %q is the name of places of more than one client: upload in that client, or use the location code", name)
				continue
			}
			if id, exists := pu.locByName[key]; exists {
				// An existing location keeps its profile, except registration
				// numbers and the MW zone the sheet supplies (team finding:
				// reg_lin was ignored for an existing location).
				cur := existingByID[id]
				var up locUpdate
				for _, rc := range locRegCols {
					if nv := strings.TrimSpace(v[rc.col]); nv != "" && nv != cur.Registrations[rc.key] {
						if up.Registrations == nil {
							up.Registrations = map[string]string{}
						}
						up.Registrations[rc.key] = nv
					}
				}
				if z := strings.TrimSpace(v["mw_zone"]); z != "" && z != cur.MWZone {
					up.MWZone = z
				}
				if up.Registrations != nil || up.MWZone != "" {
					if pu.locUpdates == nil {
						pu.locUpdates = map[string]locUpdate{}
					}
					pu.locUpdates[id] = up
				}
				continue
			}
			l := workforce.Location{Name: name, State: v["state"], City: v["city"], Address: v["address"], Zone: v["zone"], PIN: v["pin"],
				PrincipalEmployer: v["principal_employer"], Contractor: v["contractor"], NatureOfWork: v["nature_of_work"], ManagerName: v["manager_name"],
				WeeklyOff: v["weekly_off"], WeeklyOffDay: v["weekly_off_day"], MWZone: v["mw_zone"]}
			if v["establishment_types"] != "" {
				l.EstablishmentTypes = strings.Split(v["establishment_types"], ";")
			}
			if v["headcount"] != "" {
				l.Headcount, _ = strconv.Atoi(v["headcount"])
			}
			for _, rc := range locRegCols {
				if v[rc.col] != "" {
					if l.Registrations == nil {
						l.Registrations = map[string]string{}
					}
					l.Registrations[rc.key] = v[rc.col]
				}
			}
			if contains(l.EstablishmentTypes, "contractor_site") && (l.PrincipalEmployer == "" || l.Contractor == "") {
				// Contractor particulars are listed on the advisory (CONT-095, CONT-096).
				el.note(sh.Name, r.rowNo, "principal_employer", "principal_employer and contractor are not both given for a contractor_site; the CLRA registers print without them")
			}
			nl, errs := normaliseLocation(l)
			for _, m := range errs {
				el.add(sh.Name, r.rowNo, "", "%s", m)
			}
			if len(errs) == 0 {
				pu.locByName[key] = fmt.Sprintf("new:%d", len(pu.newLocs))
				pu.newLocs = append(pu.newLocs, nl)
			}
		}
	}
	// soleLocation is the one establishment of this upload, when there is
	// exactly one (a new location of the file, or else the one existing).
	soleLocation := func() string {
		if len(pu.newLocs) == 1 {
			return pu.newLocs[0].Name
		}
		if len(pu.newLocs) == 0 {
			names := map[string]string{}
			for _, l := range existing {
				names[pu.locByName[strings.ToLower(l.Name)]] = l.Name
			}
			delete(names, "")
			if len(names) == 1 {
				for _, n := range names {
					return n
				}
			}
		}
		return ""
	}
	empLocName := map[string]string{} // employee code -> location name on the Employees sheet ("" when two)
	// placeRow fills a blank or remote (WFH) location: the person stays on
	// the registers of the establishment that keeps their records. It is a
	// note. A row that cannot be placed is an error: no register can hold it.
	placeRow := func(sheet string, r sheetRow) bool {
		v := r.vals
		cur := v["location_name"]
		if cur != "" && !remoteLocation(cur) {
			return true
		}
		if v["employee_code"] == "" {
			return false
		}
		name := ""
		how := ""
		if n, ok := empLocName[v["employee_code"]]; ok && n != "" && !strings.EqualFold(sheet, "Employees") {
			name, how = n, "the location on the Employees sheet"
		} else if n := soleLocation(); n != "" {
			name, how = n, "the only establishment in the upload"
		}
		if name == "" {
			if cur == "" {
				el.add(sheet, r.rowNo, "location_name", "required value is missing (a remote or work-from-home person is kept on the registers of the establishment that keeps their records: give that location)")
			} else {
				el.add(sheet, r.rowNo, "location_name", "location %q is not an establishment: give the location that keeps this person's records", cur)
			}
			return false
		}
		if cur == "" {
			el.note(sheet, r.rowNo, "location_name", "location is blank; placed on %s (%s)", name, how)
		} else {
			el.note(sheet, r.rowNo, "location_name", "location %q is remote or work from home; placed on %s (%s)", cur, name, how)
		}
		v["location_name"] = name
		v["location_name#placed"] = "1"
		return true
	}
	resolveLoc := func(sheet string, row int, name string) (string, bool) {
		id, ok := pu.locByName[strings.ToLower(name)]
		if !ok && ambiguous[strings.ToLower(name)] {
			el.add(sheet, row, "location_name", "location %q is the name of places of more than one client: upload in that client, or use the location code", name)
			return "", false
		}
		if !ok && otherClient[strings.ToLower(name)] {
			el.add(sheet, row, "location_name", "location %q is a place of another client (or outside your access): switch to that client to upload its records, or add the place to this file's Locations sheet to create it in the current client", name)
			return "", false
		}
		if !ok {
			el.add(sheet, row, "location_name", "unknown location %q (add it to Locations or create it in Records first)", name)
		}
		return id, ok
	}
	// Employees: one code per client (the client of the employee's location;
	// new locations of this file belong to ctxEntity).
	empIdx := map[string]int{}
	empKey := func(lid, code string) string {
		ent := entityOf[lid]
		if ent == "" { // a new location, or one not yet in a client
			ent = ctxEntity
		}
		return ent + "\x00" + code
	}
	if rs, ok := get("Employees"); ok {
		sh, _ := sheetByName("Employees")
		for _, r := range readSheet(sh, rs, el) {
			v := r.vals
			code := v["employee_code"]
			if code == "" {
				continue
			}
			if !placeRow(sh.Name, r) {
				continue
			}
			if prev, seen := empLocName[code]; !seen {
				empLocName[code] = v["location_name"]
			} else if !strings.EqualFold(prev, v["location_name"]) {
				empLocName[code] = ""
			}
			lid, _ := resolveLoc(sh.Name, r.rowNo, v["location_name"])
			if prev, dup := empIdx[empKey(lid, code)]; dup {
				el.add(sh.Name, r.rowNo, "employee_code", "duplicate employee code for this client (also on row %d)", pu.employeesRow(prev))
				continue
			}
			// A bad UAN is kept. The advisory reports it. It does not reject the file.
			e := workforce.Employee{Code: code, Name: v["name"], FatherOrSpouse: v["father_or_spouse"], Gender: v["gender"], DOB: v["dob"],
				DOJ: v["doj"], DOL: v["dol"], Designation: v["designation"], Department: v["department"], SkillCategory: v["skill_category"],
				Nature: v["nature"], EngagedVia: v["engaged_via"], UAN: v["uan"], PFNo: v["pf_no"], ESINo: v["esi_no"], Address: v["address"],
				LocationID: lid}
			setStructValues(&e, v)
			empIdx[empKey(lid, code)] = len(pu.employees)
			pu.employees = append(pu.employees, e)
			pu.empRows = append(pu.empRows, r.rowNo)
		}
	} else if !csvMonthly {
		el.add("Employees", 0, "", "sheet Employees is required")
	}
	// Monthly
	type mkey struct{ code, loc, period string }
	monthIdx := map[mkey]int{}
	if rs, ok := get("Monthly"); ok {
		sh, _ := sheetByName("Monthly")
		for _, r := range readSheet(sh, rs, el) {
			v := r.vals
			if v["employee_code"] != "" && v["period"] != "" && !placeRow(sh.Name, r) {
				continue
			}
			if v["employee_code"] == "" || v["period"] == "" || v["location_name"] == "" {
				continue
			}
			lid, ok := resolveLoc(sh.Name, r.rowNo, v["location_name"])
			if !ok {
				continue
			}
			if _, known := empIdx[empKey(lid, v["employee_code"])]; !known {
				if csvMonthly {
					empIdx[empKey(lid, v["employee_code"])] = len(pu.employees)
					pu.employees = append(pu.employees, workforce.Employee{Code: v["employee_code"], LocationID: lid})
					pu.empRows = append(pu.empRows, r.rowNo)
				} else {
					el.add(sh.Name, r.rowNo, "employee_code", "employee %q is not in the Employees sheet", v["employee_code"])
					continue
				}
			}
			k := mkey{v["employee_code"], lid, v["period"]}
			if prev, dup := monthIdx[k]; dup {
				el.add(sh.Name, r.rowNo, "employee_code", "duplicate row for this employee, location and period (also on row %d)", pu.monthRows[prev])
				continue
			}
			m := workforce.MonthRecord{EmployeeCode: v["employee_code"], LocationID: lid, Period: v["period"],
				RateOfWages: v["rate_of_wages"], RateBasis: v["rate_basis"], DaysPayable: v["days_payable"], DaysWorked: v["days_worked"],
				DailyPaid:  splitDailyWages(v["daily_wages"]),
				WeeklyOffs: v["weekly_offs"], Holidays: v["holidays"], OTHours: v["ot_hours"],
				Earnings: map[string]string{}, Deductions: map[string]string{},
				Gross: v["gross"], TotalDeduct: v["total_deductions"], NetPaid: v["net_paid"],
				PaymentDate: v["payment_date"], PaymentMode: v["payment_mode"], Remarks: v["remarks"],
				OTRate: v["ot_rate"], OTDates: v["ot_dates"], OTExtent: v["ot_extent"], OTPaymentDate: v["ot_payment_date"],
				NormalHours: v["normal_hours"], UnitsWorked: v["units_worked"],
				LeaveOpening: v["leave_opening"], LeaveEarned: v["leave_earned"], LeaveClosing: v["leave_closing"],
				LeaveEncashmentDays: v["leave_encashment_days"],
				Source:              fmt.Sprintf("%s/Monthly/%d", sourceTag, r.rowNo)}
			for _, l := range leaveColumns {
				if v[l.col] != "" {
					if m.LeaveDays == nil {
						m.LeaveDays = map[string]string{}
					}
					m.LeaveDays[l.key] = v[l.col]
				}
			}
			for _, l := range leaveAccountColumns {
				if x := v[l.col]; x != "" {
					mp := map[string]*map[string]string{"opening": &m.LeaveOpeningBy, "earned": &m.LeaveEarnedBy, "closing": &m.LeaveClosingBy}[l.field]
					if *mp == nil {
						*mp = map[string]string{}
					}
					(*mp)[l.typ] = x
				}
			}
			m.WagePeriodKind, m.PaymentRef, m.Shift, m.TourDetails = v["wage_period_kind"], v["payment_ref"], v["shift"], v["tour_details"]
			for _, rc := range rateColumns {
				if x := v[rc.col]; x != "" {
					if m.Rates == nil {
						m.Rates = map[string]string{}
					}
					m.Rates[rc.key] = x
				}
			}
			for _, kk := range workforce.EarningKeys {
				if x := v["earn_"+kk]; x != "" {
					m.Earnings[kk] = x
				}
			}
			for _, kk := range workforce.DeductionKeys {
				if x := v["deduct_"+kk]; x != "" {
					m.Deductions[kk] = x
				}
			}
			monthIdx[k] = len(pu.months)
			pu.months = append(pu.months, m)
			pu.monthRows = append(pu.monthRows, r.rowNo)
		}
	} else {
		el.add("Monthly", 0, "", "sheet Monthly is required")
	}
	findMonth := func(sheet string, r sheetRow) (int, bool) {
		lid, ok := resolveLoc(sheet, r.rowNo, r.vals["location_name"])
		if !ok {
			return 0, false
		}
		i, ok := monthIdx[mkey{r.vals["employee_code"], lid, r.vals["period"]}]
		if !ok {
			if r.vals["location_name#placed"] != "" {
				el.note(sheet, r.rowNo, "employee_code", "no Monthly row for this employee at %s for this period; the row was not used", r.vals["location_name"])
			} else {
				el.add(sheet, r.rowNo, "employee_code", "no Monthly row for this employee, location and period")
			}
		}
		return i, ok
	}
	// Attendance
	if rs, ok := get("Attendance"); ok {
		sh, _ := sheetByName("Attendance")
		seen := map[int]int{}
		for _, r := range readSheet(sh, rs, el) {
			if r.vals["employee_code"] != "" && !placeRow(sh.Name, r) {
				continue
			}
			if r.vals["employee_code"] == "" || r.vals["period"] == "" || r.vals["location_name"] == "" {
				continue
			}
			i, ok := findMonth(sh.Name, r)
			if !ok {
				continue
			}
			if prev, dup := seen[i]; dup {
				el.add(sh.Name, r.rowNo, "employee_code", "duplicate attendance row (also on row %d)", prev)
				continue
			}
			seen[i] = r.rowNo
			dim := daysInPeriod(r.vals["period"])
			att := make([]string, dim)
			any := false
			for d := 1; d <= 31; d++ {
				c := r.vals[fmt.Sprintf("d%d", d)]
				if c == "" {
					continue
				}
				if d > dim {
					el.add(sh.Name, r.rowNo, fmt.Sprintf("d%d", d), "day %d does not exist in %s", d, r.vals["period"])
					continue
				}
				att[d-1] = c
				any = true
			}
			if any {
				pu.months[i].Attendance = att
			}
			times := make([]string, dim)
			anyTime := false
			for d := 1; d <= 31; d++ {
				t := r.vals[fmt.Sprintf("t%d", d)]
				if t == "" {
					continue
				}
				if d > dim {
					el.add(sh.Name, r.rowNo, fmt.Sprintf("t%d", d), "day %d does not exist in %s", d, r.vals["period"])
					continue
				}
				times[d-1] = t
				anyTime = true
			}
			if anyTime {
				pu.months[i].InOut = times
			}
		}
	}
	// A leave register, when that is all the client keeps. Each spell marks
	// its dates. The weekly off comes from the location. Every other day
	// is present, then brought into line with the wage row's day count.
	if rs, ok := get("Leave"); ok {
		sh, _ := sheetByName("Leave")
		rs = resolveLeaveDates(sh, rs, pu.employeeMonths) // leave_dates.go: an ambiguous dd/mm date settled by the muster
		painted := map[mkey]map[string]int{}
		for _, r := range readSheet(sh, rs, el) {
			if r.vals["employee_code"] != "" && !placeRow(sh.Name, r) {
				continue
			}
			if r.vals["employee_code"] == "" || r.vals["location_name"] == "" || r.vals["from_date"] == "" || r.vals["to_date"] == "" {
				continue
			}
			// "CL Half Day" / "CL HD": every day of the spell is a half day.
			abbr, allHalf := splitHalfDay(r.vals["abbreviation"])
			mark, why := workforce.NormaliseAttendance(abbr)
			if allHalf && abbr == "" {
				mark, why = "HD", "" // the mark is only "Half Day"
			}
			if why != "" || mark == "" {
				el.note(sh.Name, r.rowNo, "abbreviation", "leave mark %s is not a short code such as CL or SL; this spell is not on the muster", strconvQuote(r.vals["abbreviation"]))
				continue
			}
			if mark == "HD" {
				allHalf = true
			}
			from, to := r.vals["from_date"], r.vals["to_date"]
			if to < from {
				el.note(sh.Name, r.rowNo, "to_date", "the end date is before the start date; this spell is not on the muster")
				continue
			}
			days := leaveDates(from, to)
			if len(days) == 0 || len(days) > 366 {
				el.note(sh.Name, r.rowNo, "from_date", "a leave spell must be between 1 and 366 days; this spell is not on the muster")
				continue
			}
			// Half days, as on the Attendance sheet: the day is marked HD
			// and counts 0.5 towards the leave type. A half-day marker on
			// from_date halves the first day, on to_date the last day.
			half := map[string]bool{}
			for i, day := range days {
				if allHalf || (i == 0 && r.vals["from_date"+halfDaySuffix] != "") || (i == len(days)-1 && r.vals["to_date"+halfDaySuffix] != "") {
					half[day] = true
				}
			}
			halves := 2*len(days) - len(half) // in half days
			if r.vals["days"] != "" {
				if got, ok := halfDays(r.vals["days"]); !ok || got != halves {
					el.note(sh.Name, r.rowNo, "days", "the leave register says %s days but the dates cover %s; the dates are used", r.vals["days"], fmtHalfDays(halves))
				}
			}
			for _, day := range days {
				dayMark := mark
				if half[day] {
					dayMark = "HD"
				}
				period := day[:7]
				i, ok := findMonth(sh.Name, sheetRow{rowNo: r.rowNo, vals: map[string]string{
					"employee_code": r.vals["employee_code"], "location_name": r.vals["location_name"], "period": period,
				}})
				if !ok {
					continue
				}
				m := &pu.months[i]
				dim := daysInPeriod(period)
				n, _ := strconv.Atoi(day[8:10])
				if n < 1 || n > dim {
					continue
				}
				if len(m.Attendance) < dim {
					att := make([]string, dim)
					copy(att, m.Attendance)
					m.Attendance = att
				}
				if cur := m.Attendance[n-1]; cur != "" && cur != dayMark {
					// An advisory, not a rejection: the muster mark stays and
					// this day of the spell is not counted; the month record says so.
					m.MusterNote = appendNote(m.MusterNote, "Leave row "+strconv.Itoa(r.rowNo)+": day "+day+" is already marked "+cur+", so "+dayMark+" was not written over it.")
					continue
				}
				m.Attendance[n-1] = dayMark
				if painted[mkey{m.EmployeeCode, m.LocationID, m.Period}] == nil {
					painted[mkey{m.EmployeeCode, m.LocationID, m.Period}] = map[string]int{}
				}
				if mark == "HD" { // a half day with no leave type: attendance only
					continue
				}
				if half[day] {
					painted[mkey{m.EmployeeCode, m.LocationID, m.Period}][mark]++
					if m.LeaveHalfDay == nil {
						m.LeaveHalfDay = map[string]string{}
					}
					m.LeaveHalfDay[strconv.Itoa(n)] = mark
				} else {
					painted[mkey{m.EmployeeCode, m.LocationID, m.Period}][mark] += 2
				}
			}
		}
		for k, counts := range painted {
			i, ok := monthIdx[k]
			if !ok {
				continue
			}
			m := &pu.months[i]
			if m.LeaveDays == nil {
				m.LeaveDays = map[string]string{}
			}
			for mark, n := range counts { // n in half days
				if m.LeaveDays[mark] == "" {
					m.LeaveDays[mark] = fmtHalfDays(n)
				}
			}
			loc := locationByID(pu, existing, m.LocationID)
			emp := employeeByCode(pu, m.EmployeeCode)
			note, why := workforce.CompleteFromLeave(m, loc.WeeklyOff, loc.WeeklyOffDay, emp.WeeklyOffDay, emp.DOJ, emp.DOL)
			if why != "" {
				el.add("Leave", 0, "weekly_off", "%s (%s, %s)", why, m.EmployeeCode, m.Period)
				continue
			}
			if note != "" {
				// How the muster was completed is a data note, not the
				// employer's remark: it is kept off the printed Remarks.
				if m.MusterNote != "" {
					m.MusterNote += " "
				}
				m.MusterNote += note
			}
		}
	}
	// Events
	if rs, ok := get("Events"); ok {
		sh, _ := sheetByName("Events")
		for _, r := range readSheet(sh, rs, el) {
			if r.vals["employee_code"] != "" && !placeRow(sh.Name, r) {
				continue
			}
			v := r.vals
			if v["employee_code"] == "" || v["period"] == "" || v["location_name"] == "" || v["type"] == "" {
				continue
			}
			i, ok := findMonth(sh.Name, r)
			if !ok {
				continue
			}
			ev := workforce.Event{Date: v["date"], Amount: v["amount"], Particulars: v["particulars"], Installment: v["installment"],
				ShowedCause: v["showed_cause"], HeardBy: v["heard_by"], FirstRecovery: v["first_recovery"], LastRecovery: v["last_recovery"],
				Repaid: v["repaid"], RealisedOn: v["realised_on"]}
			switch v["type"] {
			case "fine":
				pu.months[i].Fines = append(pu.months[i].Fines, ev)
			case "damage":
				pu.months[i].Damages = append(pu.months[i].Damages, ev)
			case "advance":
				pu.months[i].Advances = append(pu.months[i].Advances, ev)
			}
		}
	}
	// Accidents (optional sheet)
	if rs, ok := get("Accidents"); ok {
		sh, _ := sheetByName("Accidents")
		for _, r := range readSheet(sh, rs, el) {
			if r.vals["employee_code"] != "" && !placeRow(sh.Name, r) {
				continue
			}
			v := r.vals
			if v["employee_code"] == "" || v["period"] == "" || v["location_name"] == "" || !hasEventValue(v) {
				continue // no accident on this row
			}
			if v["date"] == "" {
				el.note(sh.Name, r.rowNo, "date", "an accident is reported without a valid date; it is on the accident register without one")
			}
			i, ok := findMonth(sh.Name, r)
			if !ok {
				continue
			}
			var a workforce.Accident
			setStructValues(&a, v)
			pu.months[i].Accidents = append(pu.months[i].Accidents, a)
		}
	}
	// Maternity (optional sheet)
	if rs, ok := get("Maternity"); ok {
		sh, _ := sheetByName("Maternity")
		seen := map[int]int{}
		for _, r := range readSheet(sh, rs, el) {
			if r.vals["employee_code"] != "" && !placeRow(sh.Name, r) {
				continue
			}
			v := r.vals
			if v["employee_code"] == "" || v["period"] == "" || v["location_name"] == "" {
				continue
			}
			i, ok := findMonth(sh.Name, r)
			if !ok {
				continue
			}
			if prev, dup := seen[i]; dup {
				el.add(sh.Name, r.rowNo, "employee_code", "duplicate maternity row for this employee, location and period (also on row %d)", prev)
				continue
			}
			seen[i] = r.rowNo
			var mc workforce.MaternityCase
			setStructValues(&mc, v)
			if mc != (workforce.MaternityCase{}) {
				pu.months[i].Maternity = &mc
			}
		}
	}
	// Bonus (optional sheet)
	if rs, ok := get("Bonus"); ok {
		sh, _ := sheetByName("Bonus")
		seen := map[int]int{}
		for _, r := range readSheet(sh, rs, el) {
			if r.vals["employee_code"] != "" && !placeRow(sh.Name, r) {
				continue
			}
			v := r.vals
			if v["employee_code"] == "" || v["period"] == "" || v["location_name"] == "" {
				continue
			}
			i, ok := findMonth(sh.Name, r)
			if !ok {
				continue
			}
			if prev, dup := seen[i]; dup {
				el.add(sh.Name, r.rowNo, "employee_code", "duplicate bonus row for this employee, location and period (also on row %d)", prev)
				continue
			}
			seen[i] = r.rowNo
			if ay := v["accounting_year"]; ay != "" && !validAccountingYear(ay) {
				el.note(sh.Name, r.rowNo, "accounting_year", "accounting year %s is not YYYY-YY (e.g. 2024-25); not read", strconvQuote(ay))
				delete(v, "accounting_year")
			}
			var bc workforce.BonusCase
			setStructValues(&bc, v)
			if bc != (workforce.BonusCase{}) {
				pu.months[i].Bonus = &bc
			}
		}
	}
	if len(el.list) == 0 && len(pu.months) == 0 {
		el.add("Monthly", 0, "", "no monthly rows found")
	}
	if len(el.list) > 0 {
		// The parsed rows are returned with the errors; callers use them only
		// when there are no errors (contractorSiteAdvisories may clear the
		// contractor-site refusal and then needs them).
		return pu, el.list
	}
	pu.notes = el.notes
	return pu, nil
}

// csvToRaw reads a Monthly-only CSV into a raw sheet. Cells that start with
// "=" are treated as formulas and rejected.
func csvToRaw(data []byte) (rawSheet, error) {
	data = bytes.TrimPrefix(data, []byte("\xef\xbb\xbf"))
	r := csv.NewReader(bytes.NewReader(data))
	r.FieldsPerRecord = -1
	r.LazyQuotes = false
	var rows [][]xcell
	for {
		rec, err := r.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			return rawSheet{}, fmt.Errorf("invalid CSV: %v", err)
		}
		if len(rows) >= xlsxMaxRows {
			return rawSheet{}, fmt.Errorf("more than %d rows", xlsxMaxRows)
		}
		if len(rec) > xlsxMaxCols {
			return rawSheet{}, fmt.Errorf("more than %d columns", xlsxMaxCols)
		}
		row := make([]xcell, len(rec))
		for i, v := range rec {
			row[i] = xcell{V: v, Formula: strings.HasPrefix(strings.TrimSpace(v), "=")}
		}
		rows = append(rows, row)
	}
	return rawSheet{name: "Monthly", rows: rows}, nil
}

// structValues returns the non-empty string fields of a flat struct keyed by
// json name (used for the Accidents and Maternity sheets, whose column names
// are the json names).
func structValues(v any) map[string]string {
	out := map[string]string{}
	rv := reflect.ValueOf(v)
	rt := rv.Type()
	for i := 0; i < rt.NumField(); i++ {
		name := strings.Split(rt.Field(i).Tag.Get("json"), ",")[0]
		if rt.Field(i).Type.Kind() == reflect.String && name != "" {
			if s := rv.Field(i).String(); s != "" {
				out[name] = s
			}
		}
	}
	return out
}

// setStructValues sets the string fields of *p whose json name is a key of
// vals and that are still empty.
func setStructValues(p any, vals map[string]string) {
	rv := reflect.ValueOf(p).Elem()
	rt := rv.Type()
	for i := 0; i < rt.NumField(); i++ {
		name := strings.Split(rt.Field(i).Tag.Get("json"), ",")[0]
		if rt.Field(i).Type.Kind() != reflect.String || name == "" || rv.Field(i).String() != "" {
			continue
		}
		if x, ok := vals[name]; ok {
			rv.Field(i).SetString(x)
		}
	}
}

// validHHMM reports whether s is a 24-hour time HH:MM.
func validHHMM(s string) bool {
	if len(s) != 5 || s[2] != ':' {
		return false
	}
	h, err1 := strconv.Atoi(s[:2])
	m, err2 := strconv.Atoi(s[3:])
	return err1 == nil && err2 == nil && h >= 0 && h <= 23 && m >= 0 && m <= 59
}

// validAccountingYear reports whether s is "YYYY-YY" with consecutive years.
func validAccountingYear(s string) bool {
	if len(s) != 7 || s[4] != '-' {
		return false
	}
	y, err1 := strconv.Atoi(s[:4])
	n, err2 := strconv.Atoi(s[5:])
	return err1 == nil && err2 == nil && n == (y+1)%100
}

type locUpdate struct {
	Registrations map[string]string
	MWZone        string
}

// applyLocationUpdates writes the registration numbers and MW zones an
// upload supplied for existing locations. A scoped user may update only
// locations in its scope.
func (s *Server) applyLocationUpdates(a *authCtx, pu *parsedUpload) *apiError {
	for _, id := range sortedKeys(pu.locUpdates) {
		if a.scoped() && !a.inScope(id) {
			return errOutOfScope
		}
	}
	for _, id := range sortedKeys(pu.locUpdates) {
		up := pu.locUpdates[id]
		l, err := s.repo.Location(a.Org.ID, id)
		if err != nil {
			return repoErr(err)
		}
		if len(up.Registrations) > 0 && l.Registrations == nil {
			l.Registrations = map[string]string{}
		}
		for k, v := range up.Registrations {
			l.Registrations[k] = v
		}
		if up.MWZone != "" {
			l.MWZone = up.MWZone
		}
		if err := s.repo.PutLocation(l); err != nil {
			return repoErr(err)
		}
		if err := s.syncProfileMWZone(a.Org.ID, l); err != nil { // profile and location keep one zone
			return repoErr(err)
		}
	}
	return nil
}
