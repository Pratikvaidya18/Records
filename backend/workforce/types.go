// Package workforce holds the shared contract types for the Records v2
// product: organisations and locations, canonical employee and month facts,
// the register/return format catalogue, rendering, compliance validation and
// bundle requests. It contains types and interfaces only, so that the
// library, statutory, compliance and platform packages can be built
// independently and wired together in package main.
//
// Money and quantities are exact decimal strings ("30000.00", "26", "1.5").
// An empty string means "not supplied"; it is never treated as zero.
package workforce

import (
	"context"
	"time"
)

// ---------- organisation ----------

type Org struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	Kind      string    `json:"kind"` // company | consultant | contractor | managed_service
	PAN       string    `json:"pan,omitempty"`
	CreatedAt time.Time `json:"created_at"`
}

// Location is one establishment/site. State is the full state or UT name as
// used in the catalogue (e.g. "Karnataka", "New Delhi").
type Location struct {
	ID      string `json:"id"`
	OrgID   string `json:"org_id"`
	Name    string `json:"name"`
	Address string `json:"address"`
	State   string `json:"state"`
	City    string `json:"city"`
	Zone    string `json:"zone,omitempty"` // client-defined grouping, e.g. "South"
	// MWZone is the minimum-wage zone of the state notification (e.g. "Zone I",
	// "Zone A"); blank = not supplied. Distinct from the client grouping Zone.
	MWZone             string            `json:"mw_zone,omitempty"`
	PIN                string            `json:"pin,omitempty"`
	EstablishmentTypes []string          `json:"establishment_types"` // shop | commercial | factory | contractor_site | bocw_site
	PrincipalEmployer  string            `json:"principal_employer,omitempty"`
	Contractor         string            `json:"contractor,omitempty"`
	NatureOfWork       string            `json:"nature_of_work,omitempty"`
	Registrations      map[string]string `json:"registrations,omitempty"` // e.g. "se": "...", "factory_licence": "...", "clra_licence": "...", "pf_code": "...", "esi_code": "..."
	Headcount          int               `json:"headcount,omitempty"`
	ManagerName        string            `json:"manager_name,omitempty"`
	// EntityID is the legal entity (company, consultant client or contractor
	// employer) the location belongs to; empty means the org's default entity.
	// MergedInto is the establishment whose registers carry this place's
	// people. Set when this place is a client site or a remote group and
	// has no Shops & Establishments establishment of its own. Empty means
	// this location is itself an establishment.
	MergedInto string `json:"merged_into,omitempty"`
	EntityID   string `json:"entity_id,omitempty"`
	// WeeklyOff is how this place rests: 5-day (Saturday and Sunday),
	// 6-day (Sunday) or staggered. WeeklyOffDay is the staggered off day.
	WeeklyOff    string `json:"weekly_off,omitempty"`
	WeeklyOffDay string `json:"weekly_off_day,omitempty"`
	// AppropriateGovernment is "central" or "state" (empty: state). It decides
	// whether the central or the state rules and formats of CLRA, BOCW and
	// ISMW apply to the location (compliance/resolve_scope.go).
	AppropriateGovernment string `json:"appropriate_government,omitempty"`
}

// ---------- canonical workforce facts ----------

type Employee struct {
	Code           string `json:"code"`
	Name           string `json:"name"`
	FatherOrSpouse string `json:"father_or_spouse,omitempty"`
	Gender         string `json:"gender,omitempty"` // M | F | T | "" (not supplied)
	DOB            string `json:"dob,omitempty"`    // YYYY-MM-DD
	DOJ            string `json:"doj,omitempty"`
	DOL            string `json:"dol,omitempty"`
	Designation    string `json:"designation,omitempty"`
	Department     string `json:"department,omitempty"`
	SkillCategory  string `json:"skill_category,omitempty"` // unskilled | semi_skilled | skilled | highly_skilled
	Nature         string `json:"nature,omitempty"`         // permanent | temporary | contract | apprentice | fixed_term
	EngagedVia     string `json:"engaged_via,omitempty"`    // direct | contractor
	// Contractor names the contractor that engages this worker at a contract
	// labour site (matches a contractor on the location's profile); CLRA
	// registers are kept per contractor, each listing its own workers.
	Contractor string `json:"contractor,omitempty"`
	UAN        string `json:"uan,omitempty"`
	PFNo       string `json:"pf_no,omitempty"`
	ESINo      string `json:"esi_no,omitempty"`
	Address    string `json:"address,omitempty"`
	LocationID string `json:"location_id"`
	// WeeklyOffDay overrides the location when the week is staggered.
	WeeklyOffDay string `json:"weekly_off_day,omitempty"`

	// Optional master facts printed by several registers. Masked values are
	// stored masked (e.g. "XXXX XXXX 1234"); the full number is never needed.
	NatureOfWork        string `json:"nature_of_work,omitempty"`    // brief description of the work done
	PermanentAddress    string `json:"permanent_address,omitempty"` // permanent home address (Address is the present address)
	IdentificationMarks string `json:"identification_marks,omitempty"`
	BloodGroup          string `json:"blood_group,omitempty"`
	AadhaarMasked       string `json:"aadhaar_masked,omitempty"`
	BankAccountMasked   string `json:"bank_account_masked,omitempty"`
	BankName            string `json:"bank_name,omitempty"`
	BankIFSC            string `json:"bank_ifsc,omitempty"`
	TerminationReason   string `json:"termination_reason,omitempty"` // reason for termination/exit, when DOL is set

	// Separation data (optional). Rules SEPA-093 and RETN-149 check them only
	// when the upload supplied the column (Dataset.SuppliedColumns).
	FnFStatus string `json:"fnf_status,omitempty"` // full-and-final settlement status as recorded (free text)
	// GratuityFormsFiled is "Y" or "N": whether the gratuity forms were filed
	// for a qualifying leaver; GratuityFormsFiledDate is the filing date.
	GratuityFormsFiled     string `json:"gratuity_forms_filed,omitempty"`
	GratuityFormsFiledDate string `json:"gratuity_forms_filed_date,omitempty"` // YYYY-MM-DD

	// Employee-register particulars of the Labour Code formats (Code on Wages
	// Form I, OSH Code employee register, EoC Form A). Free text as recorded.
	Surname          string `json:"surname,omitempty"`
	PlaceOfBirth     string `json:"place_of_birth,omitempty"`
	Nationality      string `json:"nationality,omitempty"`
	EducationLevel   string `json:"education_level,omitempty"`
	Mobile           string `json:"mobile,omitempty"`
	PAN              string `json:"pan,omitempty"`
	Nominee          string `json:"nominee,omitempty"`           // nominee(s) recorded in the employee register
	FamilyDetails    string `json:"family_details,omitempty"`    // details of family as recorded
	PensionScheme    string `json:"pension_scheme,omitempty"`    // "EPS/NPS" column: EPS | NPS | none, as recorded
	ServiceBookNo    string `json:"service_book_no,omitempty"`   // service book number
	PostingDetails   string `json:"posting_details,omitempty"`   // details of posting
	PayScale         string `json:"pay_scale,omitempty"`         // "Pay" / "Scale of pay" as recorded in the employee register
	PromotionDetails string `json:"promotion_details,omitempty"` // promotions with dates, as recorded

	// Inter-State migrant workman particulars (ISMW Act Form A / XI / XII,
	// OSH Code inter-state migrant worker registers). Dates are YYYY-MM-DD,
	// amounts exact decimal INR. Blank = not supplied.
	HomeState             string `json:"home_state,omitempty"`
	HomeDistrict          string `json:"home_district,omitempty"`
	RecruitmentDate       string `json:"recruitment_date,omitempty"`       // date of recruitment (by the contractor, in the home state)
	DisplacementDate      string `json:"displacement_date,omitempty"`      // date of displacement from the home state
	DisplacementAllowance string `json:"displacement_allowance,omitempty"` // displacement allowance paid (50% of monthly wages)
	DisplacementPaidDate  string `json:"displacement_paid_date,omitempty"` // date the displacement allowance was paid
	JourneyFrom           string `json:"journey_from,omitempty"`           // journey from (home)
	JourneyTo             string `json:"journey_to,omitempty"`             // journey to (work-site)
	JourneyMode           string `json:"journey_mode,omitempty"`           // mode of travel
	JourneyOutwardFare    string `json:"journey_outward_fare,omitempty"`   // outward journey fare
	JourneyReturnFare     string `json:"journey_return_fare,omitempty"`    // return journey fare
	JourneyAllowance      string `json:"journey_allowance,omitempty"`      // total journey allowance paid
	JourneyPaidDate       string `json:"journey_paid_date,omitempty"`      // date the journey allowance was paid
}

// MonthRecord is one employee at one location for one wage month.
// Earnings and Deductions use the keys listed in EarningKeys/DeductionKeys.
type MonthRecord struct {
	EmployeeCode string `json:"employee_code"`
	LocationID   string `json:"location_id"`
	Period       string `json:"period"` // YYYY-MM
	RateOfWages  string `json:"rate_of_wages,omitempty"`
	RateBasis    string `json:"rate_basis,omitempty"` // monthly | daily | piece
	// DailyPaid is the amount paid on each day, when the client sends a day
	// list rather than one daily rate. Blank entries are not days.
	DailyPaid   []string          `json:"daily_paid,omitempty"`
	DaysPayable string            `json:"days_payable,omitempty"`
	DaysWorked  string            `json:"days_worked,omitempty"`
	LeaveDays   map[string]string `json:"leave_days,omitempty"` // EL | CL | SL | ML | other
	WeeklyOffs  string            `json:"weekly_offs,omitempty"`
	Holidays    string            `json:"holidays,omitempty"`
	OTHours     string            `json:"ot_hours,omitempty"`
	Attendance  []string          `json:"attendance,omitempty"` // index 0 = day 1; P A L WO H HD or ""
	Earnings    map[string]string `json:"earnings"`
	Deductions  map[string]string `json:"deductions"`
	// Employer contributions for the month, when supplied (exact INR):
	// pf_epf (EPF account share), eps (pension), edli, esi, lwf. Blank = not supplied.
	Employer    map[string]string `json:"employer_contributions,omitempty"`
	Gross       string            `json:"gross"`
	TotalDeduct string            `json:"total_deductions"`
	NetPaid     string            `json:"net_paid"`
	PaymentDate string            `json:"payment_date,omitempty"`
	PaymentMode string            `json:"payment_mode,omitempty"`
	Remarks     string            `json:"remarks,omitempty"`
	// Piece work, overtime and leave-balance facts (optional; blank = not supplied).
	UnitsWorked   string `json:"units_worked,omitempty"`    // units of work done (piece-rated workers)
	NormalHours   string `json:"normal_hours,omitempty"`    // normal working hours per day
	OTRate        string `json:"ot_rate,omitempty"`         // overtime rate of wages (per hour)
	OTDates       string `json:"ot_dates,omitempty"`        // dates on which overtime was worked, e.g. "05, 12, 19"
	OTExtent      string `json:"ot_extent,omitempty"`       // extent of overtime on each occasion, e.g. "2, 2, 2 h"
	OTPaymentDate string `json:"ot_payment_date,omitempty"` // YYYY-MM-DD
	LeaveOpening  string `json:"leave_opening,omitempty"`   // earned-leave balance at the start of the month (days)
	LeaveEarned   string `json:"leave_earned,omitempty"`    // earned leave accrued in the month (days)
	LeaveClosing  string `json:"leave_closing,omitempty"`   // earned-leave balance at the end of the month (days)
	// LeaveEncashmentDays is the earned leave encashed in the month (days);
	// the amount is Earnings["leave_encashment"]. Optional (rule LEAV-087).
	LeaveEncashmentDays string `json:"leave_encashment_days,omitempty"`
	// Leave account by leave type (CL, SL, other; EL uses LeaveOpening /
	// LeaveEarned / LeaveClosing above). Keys are LeaveDays keys; days.
	LeaveOpeningBy map[string]string `json:"leave_opening_by,omitempty"`
	LeaveEarnedBy  map[string]string `json:"leave_earned_by,omitempty"`
	LeaveClosingBy map[string]string `json:"leave_closing_by,omitempty"`
	// LeaveHalfDay names the leave type of a half-day leave (the attendance
	// mark is HD): day of month ("12") → leave type ("CL").
	LeaveHalfDay map[string]string `json:"leave_half_day,omitempty"`
	// MusterNote says how the day marks were completed from a leave
	// register (weekly offs, present days, the difference with the wage
	// row). Not printed: Remarks is the employer's own column.
	MusterNote string `json:"muster_note,omitempty"`
	// Labour Code wage-register facts (optional; blank = not supplied).
	WagePeriodKind string            `json:"wage_period_kind,omitempty"` // duration of payment of wages: monthly | fortnightly | weekly | daily | piece_rated
	PaymentRef     string            `json:"payment_ref,omitempty"`      // receipt by employee / bank transaction ID
	Rates          map[string]string `json:"rates,omitempty"`            // rate of wages by component: basic | da | allowances (INR per wage period)
	Shift          string            `json:"shift,omitempty"`            // shift worked (attendance registers)
	TourDetails    string            `json:"tour_details,omitempty"`     // brief details of tour or assignment outside the work place
	// InOut holds the day's time of attendance, index 0 = day 1, as
	// "HH:MM-HH:MM" (in-out); "" = not supplied. Printed by the Labour Code
	// attendance registers (att.in:<n>, att.out:<n>).
	InOut []string `json:"in_out,omitempty"`
	// Bonus is the Payment of Bonus Act register entry for one accounting
	// year, reported on the month record of the period in which it was paid.
	Bonus *BonusCase `json:"bonus,omitempty"`
	// Event registers (may be empty)
	Fines     []Event        `json:"fines,omitempty"`
	Damages   []Event        `json:"damages,omitempty"`
	Advances  []Event        `json:"advances,omitempty"`
	Accidents []Accident     `json:"accidents,omitempty"`
	Maternity *MaternityCase `json:"maternity,omitempty"`
	Source    string         `json:"source,omitempty"` // provenance: file/sheet/row/hash
}

// Event is one fine, deduction for damage/loss, or advance. The optional
// fields carry the show-cause and recovery particulars that the Payment of
// Wages / CLRA / Minimum Wages registers print.
type Event struct {
	Date          string `json:"date"`
	Amount        string `json:"amount"`
	Particulars   string `json:"particulars,omitempty"`
	Installment   string `json:"installment,omitempty"`
	ShowedCause   string `json:"showed_cause,omitempty"`   // whether the worker showed cause (and the date), e.g. "Yes, 2026-08-06"
	HeardBy       string `json:"heard_by,omitempty"`       // person in whose presence the explanation was heard
	FirstRecovery string `json:"first_recovery,omitempty"` // YYYY-MM-DD of the first instalment recovered
	LastRecovery  string `json:"last_recovery,omitempty"`  // YYYY-MM-DD of the last instalment recovered
	Repaid        string `json:"repaid,omitempty"`         // instalments repaid with dates / postponements granted
	RealisedOn    string `json:"realised_on,omitempty"`    // YYYY-MM-DD on which the whole amount was realised
}

// Accident is one entry of the ESI accident book (Form 11 / Factories
// register of accidents). The injured employee is the month record's
// employee.
type Accident struct {
	NoticeDate string `json:"notice_date,omitempty"` // YYYY-MM-DD
	NoticeTime string `json:"notice_time,omitempty"` // HH:MM
	Date       string `json:"date"`                  // date of injury, YYYY-MM-DD
	Time       string `json:"time,omitempty"`
	Place      string `json:"place,omitempty"`
	Cause      string `json:"cause,omitempty"`
	Nature     string `json:"nature,omitempty"`   // nature of injury
	Activity   string `json:"activity,omitempty"` // what the injured person was doing
	Shift      string `json:"shift,omitempty"`
	NoticeBy   string `json:"notice_by,omitempty"` // name, occupation and address of the person giving notice
	Witnesses  string `json:"witnesses,omitempty"` // names, addresses and occupations of two witnesses
	ReportDate string `json:"report_date,omitempty"`
	ReturnDate string `json:"return_date,omitempty"` // date the injured person returned to work
	DaysAbsent string `json:"days_absent,omitempty"`
}

// MaternityCase holds the Maternity Benefit Act register facts (and the
// same facts of the Code on Social Security register of women employees,
// whose sections 62-65 re-enact sections 6-10 of the Act) for one woman
// employee, reported on the month record of the period in which the entries
// were made. Payment facts are a date and an exact amount; the register
// prints them together and stays blank when either is missing.
type MaternityCase struct {
	LaidOff              string `json:"laid_off,omitempty"` // dates (with month and year) on which she was employed, laid off and not employed, as recorded
	DaysEmployed         string `json:"days_employed,omitempty"`
	NoticeDate           string `json:"notice_date,omitempty"` // notice under section 6
	DischargeDate        string `json:"discharge_date,omitempty"`
	ProofPregnancyDate   string `json:"proof_pregnancy_date,omitempty"`
	ChildBirthDate       string `json:"child_birth_date,omitempty"`
	ProofDeliveryDate    string `json:"proof_delivery_date,omitempty"`
	ProofIllnessDate     string `json:"proof_illness_date,omitempty"`
	AdvanceDate          string `json:"advance_date,omitempty"`
	AdvanceAmount        string `json:"advance_amount,omitempty"`
	SubsequentDate       string `json:"subsequent_date,omitempty"`
	SubsequentAmount     string `json:"subsequent_amount,omitempty"`
	BonusDate            string `json:"bonus_date,omitempty"` // medical bonus under section 8
	BonusAmount          string `json:"bonus_amount,omitempty"`
	LeaveS9Date          string `json:"leave_s9_date,omitempty"` // leave for miscarriage / MTP / tubectomy: MB Act ss.9, 9A; SS Code s.65(1),(3)
	LeaveS9Amount        string `json:"leave_s9_amount,omitempty"`
	LeaveS10Date         string `json:"leave_s10_date,omitempty"` // leave for illness arising out of pregnancy etc.: MB Act s.10; SS Code s.65(2)
	LeaveS10Amount       string `json:"leave_s10_amount,omitempty"`
	LeaveS10Period       string `json:"leave_s10_period,omitempty"`
	Nominee              string `json:"nominee,omitempty"`
	DeathDetails         string `json:"death_details,omitempty"`          // if the woman dies: date, payee, amount, date of payment
	ChildSurvivesDetails string `json:"child_survives_details,omitempty"` // if the child survives: payee and period
}

// BonusCase holds the Payment of Bonus Act register facts (Form C) for one
// employee and accounting year. AccountingYear is "YYYY-YY" and is read as
// 1 April YYYY to 31 March of the next year; the accounting-year aggregates
// (calc.year_days_worked, calc.year_salary_wage) are computed over it.
type BonusCase struct {
	AccountingYear  string `json:"accounting_year,omitempty"`   // e.g. "2024-25"
	Eligible        string `json:"eligible,omitempty"`          // Y | N, as recorded
	Percentage      string `json:"percentage,omitempty"`        // bonus % declared, e.g. "8.33"
	Amount          string `json:"amount,omitempty"`            // amount of bonus payable
	PujaInterimPaid string `json:"puja_interim_paid,omitempty"` // puja / customary or interim bonus already paid
	NetPayable      string `json:"net_payable,omitempty"`       // balance / net amount payable
	PaymentDate     string `json:"payment_date,omitempty"`      // date the bonus was paid
	Remarks         string `json:"remarks,omitempty"`
}

var EarningKeys = []string{"basic", "da", "hra", "conveyance", "special", "other_allowance", "ot_wages", "bonus", "arrears", "incentive", "leave_encashment",
	"washing_allowance", "medical_allowance", "maternity_benefit", "subsistence_allowance", "service_weightage", "concessional_supply", "leave_wages",
	"gratuity", "night_shift_allowance", "rest_day_wages", "holiday_wages"}
var DeductionKeys = []string{"pf", "esi", "pt", "lwf", "tds", "advance", "fines", "damage", "canteen", "other", "society", "insurance"}

// Dataset is one uploaded or sample workforce dataset for an org.
type Dataset struct {
	ID         string        `json:"id"`
	OrgID      string        `json:"org_id"`
	Name       string        `json:"name"`
	Origin     string        `json:"origin"` // sample | upload | api
	Periods    []string      `json:"periods"`
	Employees  []Employee    `json:"employees"`
	Months     []MonthRecord `json:"months"`
	SourceHash string        `json:"source_hash,omitempty"`
	CreatedAt  time.Time     `json:"created_at"`
	// ParentID and Provenance are set on a new dataset version derived from
	// another (e.g. "supplied via request <id> by <user>"); the parent is
	// never changed.
	ParentID   string `json:"parent_id,omitempty"`
	Provenance string `json:"provenance,omitempty"`
	// IntakeNotes are values the upload adjusted or could not read in a
	// column that is not structural (a half-day marker after a date, paise
	// to three places, a remote location). The file was not rejected for
	// them; rule DQ-016 lists them on the advisory.
	IntakeNotes []IntakeNote `json:"intake_notes,omitempty"`
	// SuppliedColumns names the optional input columns that were in the
	// upload's header row, as "Sheet.column" (for example
	// "Employees.fnf_status"), even if some cells under them are blank. The
	// rules that depend on an optional column (SEPA-093, LEAV-087, RETN-149)
	// are checked only when it is listed, and are otherwise "not checked".
	SuppliedColumns []string `json:"supplied_columns,omitempty"`
}

// HasColumn reports whether the upload supplied the optional column
// "Sheet.column" (see SuppliedColumns).
func (d Dataset) HasColumn(name string) bool {
	for _, c := range d.SuppliedColumns {
		if c == name {
			return true
		}
	}
	return false
}

// IntakeNote is one advisory note from reading an upload.
type IntakeNote struct {
	Sheet   string `json:"sheet"`
	Row     int    `json:"row"`
	Column  string `json:"column"`
	Message string `json:"message"`
}

// ---------- format catalogue ----------

// Binding keys used in Column.Binding / HeaderField.Binding:
//
//	emp.<field>          Employee json field, e.g. emp.code, emp.name, emp.uan
//	month.<field>        MonthRecord scalar json field, e.g. month.days_worked
//	earn.<key>           Earnings key; deduct.<key> Deductions key
//	att.day:<n>          attendance code for day n (1..31)
//	leave.<type>         leave days of type EL/CL/SL/ML
//	loc.<field>          Location json field (header block)
//	org.name             organisation name
//	calc.serial          running serial number
//	calc.period          wage period text
//	calc.total_earnings  calc.total_deductions (computed)
//	event.fines.* event.damages.* event.advances.* (date, amount, particulars)
//	sign.employee, sign.employer   signature/thumb impression columns (left blank)
//	blank_by_design      a column filled by hand on the printed register (e.g.
//	                     "Remarks column for the use of the Inspector"); left
//	                     blank and NOT reported as a missing fact
//	calc.age             age in completed years on the last day of the period (from emp.dob)
//	calc.age_sex         "34 / M"; calc.name_address  name and present address
//	calc.period_from, calc.period_to   first/last day of the wage period
//	calc.period_wages    wage period and the wages (gross) payable for it
//	calc.ot_hours_wages  overtime hours and overtime wages
//	calc.count_men, calc.count_women   persons employed (category registers)
//	event.<kind>.date_amount, event.<kind>.particulars_date   "date / amount" composites
//	acc.<field>          Accident json field; acc.shift_dept_occupation composite
//	mat.<field>          MaternityCase json field; mat.advance, mat.subsequent,
//	                     mat.bonus, mat.leave_s9, mat.leave_s10 are "date / amount" composites
//	att.in:<n>, att.out:<n>  time in / time out on day n (from MonthRecord.InOut)
//	rate.<key>           rate of wages by component (basic, da, allowances)
//	leave.<type>.<opening|earned|closing>  leave account by type (EL from the
//	                     leave_opening/earned/closing fields)
//	calc.period_from_to  "01-09-2026 to 30-09-2026"
//	calc.allowances      sum of the allowance earnings supplied (hra, conveyance,
//	                     special, other_allowance, washing, medical); blank if none
//	calc.home_state_district  "State / District" (both required)
//	calc.displacement_paid, calc.journey_paid  "Y" when the payment date is
//	                     supplied; otherwise blank (never guessed "N")
//	calc.year_days_worked, calc.year_salary_wage  Bonus accounting-year totals:
//	                     days worked and basic + DA summed over every month of
//	                     the accounting year in employment; blank unless every
//	                     such month is supplied (RenderRequest.History)
//	calc.cal_year_days_worked  days worked summed over the calendar year (same rule)
//	calc.leave_wages_paid_in   payment date of a month paying earn.leave_wages
//	calc.leave_wages_paid      "date / amount" of those leave wages
//	calc.leave_in_lieu         "date / amount" of earn.leave_encashment for a
//	                     worker discharged in the period (else blank by design)
//	event.recoveries.*   fines, damages and advances together (combined
//	                     recovery registers); event.<kind>.type = fine | damage | advance
//	bonus.<field>        BonusCase json field
//	""                   unbound: rendered blank and reported as a missing fact
type Column struct {
	Key        string  `json:"key"`    // stable within the entry, e.g. "c05"
	Label      string  `json:"label"`  // exact printed heading text
	Group      string  `json:"group"`  // parent heading for multi-row headers, "" if none
	Number     string  `json:"number"` // printed column number, e.g. "(5)" or "5"
	Binding    string  `json:"binding"`
	Confidence float64 `json:"confidence"`       // 0..1 from the dictionary; 1 = reviewed
	Repeat     string  `json:"repeat,omitempty"` // "days" for 1..31 daily columns
	Cell       string  `json:"cell,omitempty"`   // heading cell in the source sheet, e.g. "F15"
	Col        int     `json:"col,omitempty"`    // 1-based source column index
}

type HeaderField struct {
	Label   string `json:"label"`
	Binding string `json:"binding"`
	Cell    string `json:"cell,omitempty"` // source cell holding the label (value is written after the label)
}

type FormatEntry struct {
	ID           string        `json:"id"`        // e.g. "clra-karnataka-form-xxiii"
	Act          string        `json:"act"`       // human name, e.g. "Contract Labour (Regulation and Abolition) Act, 1970"
	ActCode      string        `json:"act_code"`  // clra | se | factories | bocw | mw | pow | er | mb | pg | bonus | pf | esi | pt | lwf | code_wages | code_oshwc | code_ss | code_ir
	State        string        `json:"state"`     // "Central" for central forms
	FormCode     string        `json:"form_code"` // e.g. "Form XXIII"
	Title        string        `json:"title"`
	RuleRef      string        `json:"rule_ref,omitempty"`
	Regime       string        `json:"regime"`               // pre_code | labour_code
	ValidFrom    string        `json:"valid_from,omitempty"` // YYYY-MM-DD, "" = unknown
	ValidTo      string        `json:"valid_to,omitempty"`
	Kind         string        `json:"kind"`      // register | return | notice | card | slip | statement
	Frequency    string        `json:"frequency"` // monthly | event | annual | once
	Language     string        `json:"language"`  // en | en+kn | hi | ...
	EstTypes     []string      `json:"establishment_types"`
	Inspections  []string      `json:"inspections"` // labour | pf | esi | pt | lwf | factory | bocw
	Source       FormatSource  `json:"source"`
	Columns      []Column      `json:"columns"`
	HeaderFields []HeaderField `json:"header_fields"`
	TitleLines   []string      `json:"title_lines"`           // printed lines above the header block, in order
	FooterLines  []string      `json:"footer_lines"`          // e.g. "Signature of Employer"
	Orientation  string        `json:"orientation"`           // landscape | portrait
	HeaderRows   []int         `json:"header_rows,omitempty"` // source rows forming the column headings
	DataStartRow int           `json:"data_start_row,omitempty"`
	Status       string        `json:"status"` // source_format | binding_reviewed | qualified
	Notes        []string      `json:"notes,omitempty"`
	// Optional, set for formats from the Karma Registers Pack (origin karma_pack_v1):
	// SourceStatus is the pack's status label verbatim; RulesStatus the state rules
	// status from the pack file name (e.g. "final", "draft"); Preferred marks the
	// entry to use when the same form for the same jurisdiction exists in more than
	// one source (nil = no comparison made).
	SourceStatus string `json:"source_status,omitempty"`
	RulesStatus  string `json:"rules_status,omitempty"`
	Preferred    *bool  `json:"preferred,omitempty"`

	// Lock marks a portal-exact format whose structure must match an
	// external portal or prescribed file (Register Editor D4): "" (not
	// locked) or "statutory_locked". Only a System Administrator or Vertical
	// Head may change a locked format or its lock (platform/editor_access.go).
	Lock string `json:"lock,omitempty"`

	// HandEntry marks a register whose entries are made by hand and that
	// Records cannot fill from employee or wage data: a form kept by someone
	// else (a trade union's membership register) or whose official column
	// headings are not available (numbered Gazette copy of a draft state
	// form). It prints as a reference copy: the establishment particulars,
	// the form's own column grid and a note that the entries are made by
	// hand, instead of being refused as a layout without data bindings.
	HandEntry bool `json:"hand_entry,omitempty"`

	// HeadingsUnverified is set on a format whose column headings are
	// placeholders or OCR garbage on the pack sheet and could not be restored
	// from the official Gazette or rules text. Such a format is refused at
	// render with this reason; it never prints invented or garbled headings.
	HeadingsUnverified string `json:"headings_unverified,omitempty"`

	// StateDraft is set on a state Labour Code sheet that Records uses in
	// place of the Central fallback while the state's rules are a draft, or
	// are final but not yet in force (library/state_drafts.v1.json, owner
	// instruction of 14 Dec 2026). The resolver says "as per draft rules" on
	// the row. StateDraftSkip carries the reason a state sheet of such a
	// state and Code is not used (its form number or columns do not match
	// the draft).
	StateDraft     *StateDraftRef `json:"state_draft,omitempty"`
	StateDraftSkip string         `json:"state_draft_skip,omitempty"`

	// Canvas is the Register Editor's optional free-form positioning
	// (canvas.go); nil keeps the automatic layout.
	Canvas *Canvas `json:"canvas,omitempty"`
}

// StateDraftRef identifies the state rules a sheet follows before they are
// in force: the draft notification, where it was read, and how the sheet was
// checked against it.
type StateDraftRef struct {
	Status       string `json:"status"` // draft | final_pending (final rules published, in-force date not reached or not recorded)
	Rules        string `json:"rules"`
	Notification string `json:"notification"`      // draft notification number
	Date         string `json:"date,omitempty"`    // draft notification date, YYYY-MM-DD ("" when the copy shows none)
	Gazette      string `json:"gazette,omitempty"` // Gazette issue that published the draft
	Published    string `json:"published"`         // YYYY-MM-DD; used for wage periods that start on or after it
	SourceURL    string `json:"source_url"`        // where the draft (or the final Gazette form) was read
	SourceKind   string `json:"source_kind"`       // official | gazette_mirror | third_party_copy
	Final        string `json:"final,omitempty"`   // final notification, for final_pending
	Note         string `json:"note,omitempty"`
	Check        string `json:"check,omitempty"` // how this sheet was checked against the draft
}

type FormatSource struct {
	Path   string `json:"path"` // relative to formats/source (origin karma_pack_v1: relative to formats/)
	SHA256 string `json:"sha256"`
	Type   string `json:"type"` // xlsx | docx | xls | researched
	Sheet  string `json:"sheet,omitempty"`
	Origin string `json:"origin"`         // owner_supplied | researched_official | karma_pack_v1
	Cite   string `json:"cite,omitempty"` // official citation for researched formats
}

type Library interface {
	All() []FormatEntry
	Get(id string) (FormatEntry, bool)
}

// ---------- rendering ----------

type RenderRequest struct {
	Entry     FormatEntry
	Org       Org
	Location  Location
	Period    string // YYYY-MM
	Employees []Employee
	Months    []MonthRecord // already filtered to this location and period
	// History holds this location's month records for other periods (any
	// period may be present). It is read only for accounting-year and
	// calendar-year aggregates; nil means they stay blank.
	History []MonthRecord
	// Watermark adds the Karma K mark. Status is printed in the page footer.
	Watermark  bool
	Status     string // data warnings printed in the page footer (no disclaimer)
	PreparedAt time.Time
	// Signatory is the company's authorised signatory printed under the
	// employer's signature line (team gaps item 8, D7). nil prints the
	// catalogue footer lines alone; blank fields print blank, never guessed.
	Signatory *Signatory
}

// Signatory is the company's signatory_name and signatory_designation.
type Signatory struct {
	Name        string `json:"name"`
	Designation string `json:"designation"`
}

type MissingFact struct {
	FormatID string `json:"format_id"`
	Column   string `json:"column"`
	Binding  string `json:"binding"`
	Employee string `json:"employee,omitempty"`
	Reason   string `json:"reason"` // unbound_column | value_not_supplied
}

type RenderResult struct {
	PDF        []byte         `json:"-"`
	XLSX       []byte         `json:"-"`
	PDFSHA256  string         `json:"pdf_sha256"`
	XLSXSHA256 string         `json:"xlsx_sha256"`
	Pages      int            `json:"pages"`
	Missing    []MissingFact  `json:"missing"`
	Manifest   map[string]any `json:"manifest"`
}

type Renderer interface {
	Render(ctx context.Context, r RenderRequest) (*RenderResult, error)
}

// ---------- compliance ----------

// Tiers. Free checks are mandatory and are always run and shown.
const (
	TierFree     = "free"
	TierBasic    = "basic"
	TierPremium  = "premium"
	TierPlatinum = "platinum"
)

type Provenance struct {
	Source string `json:"source"` // citation text / URL
	Status string `json:"status"` // official_verified | corroborated_secondary | owner_supplied_unverified | engineering_default
	Note   string `json:"note,omitempty"`
}

type Finding struct {
	ID       string `json:"id"`
	Tier     string `json:"tier"`
	Check    string `json:"check"`    // stable check code
	Severity string `json:"severity"` // critical | error | warning | info
	// Blocking is the review gate: a critical finding must be fixed or
	// marked reviewed before the registers are produced. It does not mean a
	// register is withheld; see WithholdsRegister.
	Blocking bool `json:"blocking"`
	// WithholdsRegister is true only when this finding withholds the
	// register it applies to (listed in register_blocks; print_anyway still
	// prints). A critical advisory-only check is blocking and not withheld.
	WithholdsRegister bool       `json:"withholds_register"`
	Employee          string     `json:"employee,omitempty"`
	LocationID        string     `json:"location_id,omitempty"`
	Period            string     `json:"period,omitempty"`
	Field             string     `json:"field,omitempty"`
	Observed          string     `json:"observed,omitempty"`
	Expected          string     `json:"expected,omitempty"`
	Message           string     `json:"message"`
	Remedy            string     `json:"remedy,omitempty"`
	Rule              Provenance `json:"rule"`
	Source            string     `json:"source,omitempty"`
	// Catalogue rule that produced the finding (compliance/rules/catalogue.v1.json),
	// its family, legal reference and the rule's effective interval.
	RuleID        string `json:"rule_id,omitempty"`
	Family        string `json:"family,omitempty"`
	LegalRef      string `json:"legal_ref,omitempty"`
	EffectiveFrom string `json:"effective_from,omitempty"`
	EffectiveTo   string `json:"effective_to,omitempty"`
}

type ValidationReport struct {
	Tier         string         `json:"tier"`
	Regime       string         `json:"regime"`
	ChecksRun    int            `json:"checks_run"`
	ChecksPassed int            `json:"checks_passed"`
	Findings     []Finding      `json:"findings"`
	LockedByTier map[string]int `json:"locked_by_tier"` // count of findings in higher tiers not shown
	Unchecked    []string       `json:"unchecked"`      // checks that could not run and why
	Parameters   []ParamUse     `json:"parameters"`
	// Rule catalogue outcomes: one per catalogue rule, per-family counts
	// and the overall counts (they reconcile: see RuleFamilySummary).
	CatalogueVersion string              `json:"catalogue_version,omitempty"`
	Rules            []RuleOutcome       `json:"rules,omitempty"`
	Families         []RuleFamilySummary `json:"families,omitempty"`
	RuleTotals       *RuleFamilySummary  `json:"rule_totals,omitempty"`
	// Owner run flags: RunBlocked is set when a stop_run rule failed (no
	// registers or returns may be generated from this data); RegisterBlocks
	// lists failures of register-blocking rules. Buckets groups by the
	// owner's exception_bucket.
	RunBlocked     bool                     `json:"run_blocked,omitempty"`
	StopRunBy      []RuleBlock              `json:"stop_run_by,omitempty"`
	RegisterBlocks []RuleBlock              `json:"register_blocks,omitempty"`
	Buckets        []ExceptionBucketSummary `json:"buckets,omitempty"`
	// Incomplete names the rules (or legacy check blocks) that stopped on
	// an internal error. The rest of the report is complete; the reasons
	// are also in Unchecked.
	Incomplete []string `json:"incomplete,omitempty"`
}

type ParamUse struct {
	Key           string     `json:"key"`
	Value         string     `json:"value"`
	EffectiveFrom string     `json:"effective_from"`
	Provenance    Provenance `json:"provenance"`
}

// Applicability of one format to one location and period.
type Applicability struct {
	FormatID   string `json:"format_id"`
	LocationID string `json:"location_id"`
	Period     string `json:"period"`
	State      string `json:"state"` // applicable | not_applicable | insufficient_evidence | format_not_supplied
	Reason     string `json:"reason"`
	// Contractor names the contractor a CLRA row is kept for when a site
	// has several contractors (platform applicability preview).
	Contractor string `json:"contractor,omitempty"`
}

type BundleRequest struct {
	DatasetID   string   `json:"dataset_id"`
	PeriodFrom  string   `json:"period_from"` // YYYY-MM
	PeriodTo    string   `json:"period_to"`
	ActCodes    []string `json:"act_codes,omitempty"`
	LocationIDs []string `json:"location_ids,omitempty"`
	Zones       []string `json:"zones,omitempty"`
	Inspection  string   `json:"inspection,omitempty"` // labour | pf | esi | pt | lwf | factory | bocw | "" (all)
	FormatIDs   []string `json:"format_ids,omitempty"`
	// PrintAnyway prints the registers even when a statutory check failed.
	// The anomalies stay on the register and in the advisory.
	PrintAnyway bool `json:"print_anyway,omitempty"`
	// IncludeStateDrafts prints a state's DRAFT Labour Code sheets that are
	// named in FormatIDs as reference copies (marked "not in force"). The
	// Central Code format stays the register in use (decision D-015); without
	// this flag a state draft is never rendered.
	IncludeStateDrafts bool `json:"include_state_drafts,omitempty"`
	// CombinedLocationPDF adds Location/00_All registers.pdf to the zip: every
	// register PDF of that location and month in one file. Off by default.
	CombinedLocationPDF bool `json:"combined_location_pdf,omitempty"`
}

type Compliance interface {
	Regime(period string) string
	Validate(ds Dataset, locs []Location, periods []string, tier string) ValidationReport
	Resolve(lib Library, locs []Location, req BundleRequest) []Applicability
	Restructure(ds Dataset, period string) RestructureReport
}

// WageComponentClass is an organisation's recorded decision on how one
// earning component counts under the Code on Wages 2019 s.2(y): "wages",
// "excluded" (with the clause (a)–(k) that excludes it) or "not_wages"
// (not remuneration at all, e.g. a reimbursement). A label never decides it.
type WageComponentClass struct {
	Class  string `json:"class"`            // wages | excluded | not_wages
	Clause string `json:"clause,omitempty"` // a..k when Class is excluded
}

// WageClassifier is optionally implemented by a Compliance engine: it
// returns a copy that applies the organisation's component decisions (keyed
// by earning key) in the s.2(y) 50% rule. Keys without a decision keep the
// engine's documented default treatment.
type WageClassifier interface {
	WithWageClassification(map[string]WageComponentClass) Compliance
}

// RestructureReport is the Platinum Code-on-Wages analysis. Proposals only.
type RestructureReport struct {
	Period    string            `json:"period"`
	Rule      Provenance        `json:"rule"`
	Employees []RestructureLine `json:"employees"`
	Summary   map[string]string `json:"summary"`
	Caveats   []string          `json:"caveats"`
}

type RestructureLine struct {
	Employee          string `json:"employee"`
	TotalRemuneration string `json:"total_remuneration"`
	WagesAsPaid       string `json:"wages_as_paid"` // basic + DA (+ retaining allowance)
	Exclusions        string `json:"exclusions"`
	ExcessOver50      string `json:"excess_over_50pct"`
	WagesPerCode      string `json:"wages_per_code"`
	PFBaseNow         string `json:"pf_base_now"`
	PFBasePerCode     string `json:"pf_base_per_code"`
	EmployerPFDelta   string `json:"employer_pf_delta"`
	Proposal          string `json:"proposal"`
}

// ---------- returns and remittance calendar ----------

// ReturnDue is one statutory remittance/return instance for a location and
// wage period. Status is user-recorded filing progress; computed due/overdue
// is derived from DueDate. A generated or downloaded file is never "filed".
type ReturnDue struct {
	ID             string     `json:"id"`
	LocationID     string     `json:"location_id"`
	LocationName   string     `json:"location_name"`
	State          string     `json:"state"`
	Obligation     string     `json:"obligation"`
	Authority      string     `json:"authority"`
	ActCode        string     `json:"act_code"`
	Period         string     `json:"period"` // wage month or cycle end month, YYYY-MM
	DueDate        string     `json:"due_date"`
	Status         string     `json:"status"`          // due | overdue | prepared | filed | acknowledged
	ComputedStatus string     `json:"computed_status"` // due | overdue (from the date only)
	Reference      string     `json:"reference,omitempty"`
	Note           string     `json:"note,omitempty"`
	UpdatedAt      string     `json:"updated_at,omitempty"`
	Provenance     Provenance `json:"provenance"`
	// Origin: sourced_rule (researched due-date rule), owner_pack_rule (a
	// due-date rule from the owner's returns universe), owner_calendar (a
	// dated entry of the owner's 2026 calendar) or researched_rule (a row of
	// compliance/returns_researched.v1.csv, verified from an official source).
	Origin string `json:"origin,omitempty"`
	// PeriodBasis "due_month": Period is the month of the due date because
	// the source states no wage period (owner calendar entries).
	PeriodBasis string `json:"period_basis,omitempty"`
	// Corroborations are other sources giving the same due date.
	Corroborations []Provenance `json:"corroborations,omitempty"`
	// Conflict explains a disagreement between sources; both items are kept.
	Conflict string `json:"conflict,omitempty"`
	// PortalOnly: the return is filed online and has no printable format.
	PortalOnly bool   `json:"portal_only,omitempty"`
	FormatNote string `json:"format_note,omitempty"`
}

type ReturnUnsupported struct {
	LocationID   string `json:"location_id"`
	LocationName string `json:"location_name"`
	State        string `json:"state"`
	Obligation   string `json:"obligation"`
	Reason       string `json:"reason"`
}

// ReturnsCalendar is implemented by the compliance engine.
type ReturnsCalendar interface {
	ReturnsCalendar(locs []Location, from, to, today string) ([]ReturnDue, []ReturnUnsupported)
}

// ---------- generated return outputs ----------

// ReturnOutputNote is stated on every generated return output (API response,
// README and file headers where the format allows it).
const ReturnOutputNote = "Prepared from your data for upload; Records does not file returns. Verify on the portal before submission."

// ReturnOutputRequest asks for the upload/statement file of one return
// calendar instance (ReturnDue) computed from a workforce dataset.
type ReturnOutputRequest struct {
	Return   ReturnDue // the calendar item (its id, location and period)
	RuleKey  string    // calendar rule key, e.g. pf_ecr, esi, pt_karnataka
	Org      Org
	Location Location
	// Dataset holds the employees and month records of this location; months
	// other than Return.Period may be present (ESI contribution-period checks).
	Dataset Dataset
	// EPFCeiling selects one wage-ceiling basis ("15000.00" or "25000.00")
	// for a wage month that straddles a ceiling change. Empty: every basis
	// in force during the month is produced, each with a warning.
	EPFCeiling string
	// EPFWagesBasis selects the ECR EPF-wages base: "" or "basic_da" (basic +
	// DA, the current behaviour) or "code_2y" (basic + DA plus the Code on
	// Wages s.2(y) add-back of exclusions above 50% of remuneration, the base
	// the validator's COW-002 expects). EPFO has published no ECR rule for the
	// add-back, so the default stays basic + DA.
	EPFWagesBasis string
	PreparedAt    time.Time
	// Entry is a layout published from the editor for this return. When set,
	// the statement uses it instead of the generic columns.
	Entry *FormatEntry
}

// ReturnOutputFile is one generated file. Data is stored by the platform and
// served by name; it is never inlined in JSON.
type ReturnOutputFile struct {
	Name        string `json:"name"`
	ContentType string `json:"content_type"`
	Size        int    `json:"size"`
	SHA256      string `json:"sha256"`
	Kind        string `json:"kind"`              // upload | statement | statement_xlsx
	Variant     string `json:"variant,omitempty"` // e.g. "ceiling 15000.00"
	Lines       int    `json:"lines"`             // member lines written
	Description string `json:"description"`
	Data        []byte `json:"-"`
}

// ReturnFieldRule documents how one output field is computed and the
// source of that rule.
type ReturnFieldRule struct {
	Field      string     `json:"field"`
	Rule       string     `json:"rule"`
	Provenance Provenance `json:"provenance"`
}

// ReturnMemberLine is one employee's computed line (all values as written
// to the file, or blank with Blocked reasons when the line was withheld).
type ReturnMemberLine struct {
	Employee string            `json:"employee"`
	Name     string            `json:"name,omitempty"`
	Variant  string            `json:"variant,omitempty"`
	Included bool              `json:"included"`
	Values   map[string]string `json:"values"`
	Blocked  []string          `json:"blocked,omitempty"` // reasons the line was not written
	Notes    []string          `json:"notes,omitempty"`
}

// ReturnOutputResult is the outcome of one generation.
type ReturnOutputResult struct {
	Format        string             `json:"format"` // epf_ecr_2_0 | esic_mc_upload | pt_statement_karnataka | pt_statement_maharashtra
	FormatTitle   string             `json:"format_title"`
	FormatVersion string             `json:"format_version"`
	Status        string             `json:"status"` // ready | ready_with_warnings | blocked
	Files         []ReturnOutputFile `json:"files"`
	Lines         []ReturnMemberLine `json:"lines"`
	Findings      []Finding          `json:"findings"`
	FieldRules    []ReturnFieldRule  `json:"field_rules"`
	Parameters    []ParamUse         `json:"parameters"`
	Totals        map[string]string  `json:"totals"`
	Note          string             `json:"note"`
}

// ReturnGenerator produces return output files. RuleKey resolves a calendar
// item to the rule it was computed from (ok=false when the item is unknown);
// Supports reports whether that rule has a generated format.
type ReturnGenerator interface {
	RuleKey(item ReturnDue) (string, bool)
	Supports(ruleKey string) bool
	Generate(ctx context.Context, req ReturnOutputRequest) (*ReturnOutputResult, error)
}

// ReturnRequestError is a caller error in a ReturnOutputRequest (for
// example an EPF ceiling basis that is not in force for the month). The
// platform maps it to HTTP 400 with Code.
type ReturnRequestError struct{ Code, Msg string }

func (e *ReturnRequestError) Error() string { return e.Code + ": " + e.Msg }
