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
	ID                 string            `json:"id"`
	OrgID              string            `json:"org_id"`
	Name               string            `json:"name"`
	Address            string            `json:"address"`
	State              string            `json:"state"`
	City               string            `json:"city"`
	Zone               string            `json:"zone,omitempty"` // client-defined grouping, e.g. "South"
	PIN                string            `json:"pin,omitempty"`
	EstablishmentTypes []string          `json:"establishment_types"` // shop | commercial | factory | contractor_site | bocw_site
	PrincipalEmployer  string            `json:"principal_employer,omitempty"`
	Contractor         string            `json:"contractor,omitempty"`
	NatureOfWork       string            `json:"nature_of_work,omitempty"`
	Registrations      map[string]string `json:"registrations,omitempty"` // e.g. "se": "...", "factory_licence": "...", "clra_licence": "...", "pf_code": "...", "esi_code": "..."
	Headcount          int               `json:"headcount,omitempty"`
	ManagerName        string            `json:"manager_name,omitempty"`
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
	Nature         string `json:"nature,omitempty"`         // permanent | temporary | contract | apprentice
	EngagedVia     string `json:"engaged_via,omitempty"`    // direct | contractor
	UAN            string `json:"uan,omitempty"`
	PFNo           string `json:"pf_no,omitempty"`
	ESINo          string `json:"esi_no,omitempty"`
	Address        string `json:"address,omitempty"`
	LocationID     string `json:"location_id"`
}

// MonthRecord is one employee at one location for one wage month.
// Earnings and Deductions use the keys listed in EarningKeys/DeductionKeys.
type MonthRecord struct {
	EmployeeCode string            `json:"employee_code"`
	LocationID   string            `json:"location_id"`
	Period       string            `json:"period"` // YYYY-MM
	RateOfWages  string            `json:"rate_of_wages,omitempty"`
	RateBasis    string            `json:"rate_basis,omitempty"` // monthly | daily | piece
	DaysPayable  string            `json:"days_payable,omitempty"`
	DaysWorked   string            `json:"days_worked,omitempty"`
	LeaveDays    map[string]string `json:"leave_days,omitempty"` // EL | CL | SL | ML | other
	WeeklyOffs   string            `json:"weekly_offs,omitempty"`
	Holidays     string            `json:"holidays,omitempty"`
	OTHours      string            `json:"ot_hours,omitempty"`
	Attendance   []string          `json:"attendance,omitempty"` // index 0 = day 1; P A L WO H HD or ""
	Earnings     map[string]string `json:"earnings"`
	Deductions   map[string]string `json:"deductions"`
	Gross        string            `json:"gross"`
	TotalDeduct  string            `json:"total_deductions"`
	NetPaid      string            `json:"net_paid"`
	PaymentDate  string            `json:"payment_date,omitempty"`
	PaymentMode  string            `json:"payment_mode,omitempty"`
	Remarks      string            `json:"remarks,omitempty"`
	// Event registers (may be empty)
	Fines    []Event `json:"fines,omitempty"`
	Damages  []Event `json:"damages,omitempty"`
	Advances []Event `json:"advances,omitempty"`
	Source   string  `json:"source,omitempty"` // provenance: file/sheet/row/hash
}

type Event struct {
	Date        string `json:"date"`
	Amount      string `json:"amount"`
	Particulars string `json:"particulars,omitempty"`
	Installment string `json:"installment,omitempty"`
}

var EarningKeys = []string{"basic", "da", "hra", "conveyance", "special", "other_allowance", "ot_wages", "bonus", "arrears", "incentive", "leave_encashment"}
var DeductionKeys = []string{"pf", "esi", "pt", "lwf", "tds", "advance", "fines", "damage", "canteen", "other"}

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
}

type FormatSource struct {
	Path   string `json:"path"` // relative to formats/source
	SHA256 string `json:"sha256"`
	Type   string `json:"type"` // xlsx | docx | xls | researched
	Sheet  string `json:"sheet,omitempty"`
	Origin string `json:"origin"`         // owner_supplied | researched_official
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
	// Watermark adds the Karma K mark. Status is printed in the page footer.
	Watermark  bool
	Status     string // e.g. "Prepared from client data · not legally certified"
	PreparedAt time.Time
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
	ID         string     `json:"id"`
	Tier       string     `json:"tier"`
	Check      string     `json:"check"`    // stable check code
	Severity   string     `json:"severity"` // critical | error | warning | info
	Blocking   bool       `json:"blocking"`
	Employee   string     `json:"employee,omitempty"`
	LocationID string     `json:"location_id,omitempty"`
	Period     string     `json:"period,omitempty"`
	Field      string     `json:"field,omitempty"`
	Observed   string     `json:"observed,omitempty"`
	Expected   string     `json:"expected,omitempty"`
	Message    string     `json:"message"`
	Remedy     string     `json:"remedy,omitempty"`
	Rule       Provenance `json:"rule"`
	Source     string     `json:"source,omitempty"`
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
}

type Compliance interface {
	Regime(period string) string
	Validate(ds Dataset, locs []Location, periods []string, tier string) ValidationReport
	Resolve(lib Library, locs []Location, req BundleRequest) []Applicability
	Restructure(ds Dataset, period string) RestructureReport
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
