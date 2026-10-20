package platform

// Synthetic demonstration dataset ("demo"). Everything here is invented and
// labelled synthetic. The construction is fully deterministic: attendance
// variation comes from an FNV hash of (employee code, period), not from a
// random source.
//
// Calculation rules used to build the clean rows (documented so tests and
// reviewers can recompute them independently):
//
//   - Monthly-rated components are pro-rated by days payable / calendar days,
//     rounded half-up to the paisa. Days payable = P + L + WO + H.
//   - OT wages = 2 × (basic + DA full monthly rate) × OT hours / 208
//     (26 days × 8 hours), rounded half-up to the paisa.
//   - Gross = Σ earnings; total deductions = Σ deductions; net = gross − total.
//   - PF (employee) = 12% × min(earned basic + DA, ceiling), rounded half-up
//     to the rupee. Ceiling ₹15,000 for wage periods ending before
//     17 Sep 2026 and ₹25,000 for wage periods ending on/after it (the demo
//     applies the ceiling in force on the last day of the wage period; the
//     2026-09 period straddles the change and is noted in Remarks).
//   - ESI (employee) = 0.75% × gross, rounded up to the next rupee, when the
//     month's gross ≤ ₹21,000; otherwise 0.
//   - PT/LWF use illustrative sample slabs (see demoPT/demoLWF); they are not
//     sourced statutory tables.

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"hash/fnv"
	"sort"
	"strconv"
	"strings"
	"time"

	"interim-registers/workforce"
)

const demoName = "Karma Demo Manufacturing Pvt Ltd — synthetic demonstration data"

var demoPeriods = []string{"2025-10", "2025-12", "2026-08", "2026-09"}

// demoLocations: names are the stable keys; IDs are assigned per org.
var demoLocations = []workforce.Location{
	{Name: "Bengaluru HQ office", Address: "Synthetic address: 12 Demo Road, Indiranagar", State: "Karnataka", City: "Bengaluru",
		Zone: "South", PIN: "560038", EstablishmentTypes: []string{"shop", "commercial"}, MWZone: "Zone I",
		Registrations: map[string]string{"se": "SYN-KA-SE-0001", "pf_code": "SYN-KA-PF-0001", "esi_code": "SYN-KA-ESI-0001"},
		Headcount:     8, ManagerName: "Demo Manager (synthetic)"},
	{Name: "Pune plant", Address: "Synthetic address: Plot 7, Demo Industrial Area, Chakan", State: "Maharashtra", City: "Pune",
		Zone: "West", PIN: "410501", EstablishmentTypes: []string{"factory"}, NatureOfWork: "Light engineering assembly", MWZone: "Zone I",
		Registrations: map[string]string{"factory_licence": "SYN-MH-FAC-0002", "pf_code": "SYN-MH-PF-0002", "esi_code": "SYN-MH-ESI-0002"},
		Headcount:     9, ManagerName: "Demo Plant Manager (synthetic)"},
	{Name: "Chennai contractor site", Address: "Synthetic address: 3 Demo Logistics Park, Guindy", State: "Tamil Nadu", City: "Chennai",
		Zone: "South", PIN: "600032", EstablishmentTypes: []string{"contractor_site"}, MWZone: "Zone A",
		PrincipalEmployer: "Karma Demo Manufacturing Pvt Ltd (synthetic)", Contractor: "Demo Facility Services LLP (synthetic)",
		NatureOfWork:  "Housekeeping and material handling",
		Registrations: map[string]string{"clra_licence": "SYN-TN-CLRA-0003", "pf_code": "SYN-TN-PF-0003", "esi_code": "SYN-TN-ESI-0003", "pe_site_code": "SYN-TN-PE-0003"},
		Headcount:     7, ManagerName: "Demo Site Supervisor (synthetic)"},
	{Name: "Gurugram sales office", Address: "Synthetic address: 21 Demo Tower, Sector 44", State: "Haryana", City: "Gurugram",
		Zone: "North", PIN: "122002", EstablishmentTypes: []string{"shop", "commercial"},
		Registrations: map[string]string{"se": "SYN-HR-SE-0004", "pf_code": "SYN-HR-PF-0004"},
		Headcount:     4, ManagerName: "Demo Sales Head (synthetic)"},
}

type demoEmp struct {
	code, name, fs, gender, dob, doj, dol, desig, dept, skill, nature, via string
	loc                                                                    int
	basic, da, hra, conv, special                                          int64 // full monthly rupees
	noUAN                                                                  bool
}

var demoEmps = []demoEmp{
	// Bengaluru HQ office (8)
	{"KD001", "ರವಿ ಕುಮಾರ್", "ಕೃಷ್ಣ ಕುಮಾರ್", "M", "1988-04-12", "2019-06-03", "", "Accounts Manager", "Finance", "highly_skilled", "permanent", "direct", 0, 18000, 4000, 8800, 1600, 3600, false},
	{"KD002", "Ananya Rao", "Mohan Rao", "F", "1990-09-21", "2020-01-15", "", "HR Manager", "Human Resources", "highly_skilled", "permanent", "direct", 0, 26000, 0, 10400, 1600, 6000, false},
	{"KD003", "Suresh Gowda", "Nanje Gowda", "M", "1992-02-08", "2021-03-01", "", "Accounts Executive", "Finance", "skilled", "permanent", "direct", 0, 14000, 3000, 6800, 1600, 2600, false},
	{"KD004", "Meera Shetty", "Prakash Shetty", "F", "1995-11-30", "2022-07-11", "", "Office Executive", "Administration", "skilled", "permanent", "direct", 0, 12500, 2500, 6000, 1600, 1400, false},
	{"KD005", "Arjun Nair", "Gopal Nair", "M", "1993-05-17", "2023-02-06", "", "Sales Executive", "Sales", "skilled", "permanent", "direct", 0, 13500, 0, 14000, 3000, 1000, false},
	{"KD006", "Kavya Hegde", "Ramesh Hegde", "F", "1997-08-02", "2023-09-18", "", "Receptionist", "Administration", "semi_skilled", "permanent", "direct", 0, 11000, 2000, 5200, 1600, 1200, false},
	{"KD007", "Rahul Menon", "Vijay Menon", "M", "1985-12-25", "2018-04-02", "", "General Manager", "Management", "highly_skilled", "permanent", "direct", 0, 30000, 0, 12000, 1600, 8400, false},
	{"KD008", "Divya Prakash", "Om Prakash", "F", "2011-01-10", "2024-05-20", "", "Office Assistant", "Administration", "unskilled", "permanent", "direct", 0, 9500, 2500, 4800, 1600, 600, false},
	// Pune plant (9)
	{"KD009", "Sachin Patil", "Dattatray Patil", "M", "1984-07-09", "2015-08-10", "", "Shift Supervisor", "Production", "skilled", "permanent", "direct", 1, 16000, 3000, 7600, 1600, 1800, false},
	{"KD010", "Pooja Kulkarni", "Anil Kulkarni", "F", "1994-01-26", "2019-11-04", "", "Quality Inspector", "Quality", "skilled", "permanent", "direct", 1, 11700, 4200, 5600, 1600, 800, false},
	{"KD011", "Ganesh Jadhav", "Maruti Jadhav", "M", "1991-10-05", "2017-02-13", "", "Machine Operator", "Production", "semi_skilled", "permanent", "direct", 1, 10900, 4200, 5200, 1600, 700, false},
	{"KD012", "Sneha Deshmukh", "Vilas Deshmukh", "F", "1998-06-18", "2022-01-03", "", "Packer", "Dispatch", "unskilled", "permanent", "direct", 1, 10000, 4200, 4960, 1600, 540, false},
	{"KD013", "Vikas Shinde", "Bhimrao Shinde", "M", "1989-03-03", "2016-05-23", "", "Fitter", "Maintenance", "skilled", "permanent", "direct", 1, 11800, 4200, 5840, 1600, 960, false},
	{"KD014", "Amol Pawar", "Shankar Pawar", "M", "1996-09-12", "2021-08-16", "", "Helper", "Production", "unskilled", "permanent", "direct", 1, 10000, 4200, 4880, 1600, 320, false},
	{"KD015", "Rupali More", "Sunil More", "F", "1993-12-01", "2020-10-12", "", "Assembler", "Production", "semi_skilled", "permanent", "direct", 1, 10900, 4200, 5040, 1600, 760, false},
	{"KD016", "Nitin Gaikwad", "Prakash Gaikwad", "M", "1997-04-22", "2025-11-10", "", "Electrician", "Maintenance", "skilled", "permanent", "direct", 1, 11600, 4200, 5400, 1600, 500, false},
	{"KD017", "Swati Bhosale", "Rajendra Bhosale", "F", "1987-02-14", "2014-06-30", "", "Production Planner", "Planning", "highly_skilled", "permanent", "direct", 1, 13500, 4200, 6600, 1600, 1300, false},
	// Chennai contractor site (7) — engaged through the contractor
	{"KD018", "Arun Prakash", "Selvam Prakash", "M", "1990-08-08", "2022-04-01", "", "Store Keeper", "Logistics", "skilled", "contract", "contractor", 2, 12000, 2000, 5600, 1600, 800, false},
	{"KD019", "Lakshmi Narayanan", "Narayanan K", "F", "1994-05-05", "2023-01-09", "", "Housekeeping Lead", "Housekeeping", "semi_skilled", "contract", "contractor", 2, 11000, 2000, 5200, 1600, 700, false},
	{"KD020", "Karthik Raja", "Raja M", "M", "2000-01-19", "2024-03-04", "", "Loader", "Logistics", "unskilled", "contract", "contractor", 2, 8000, 2000, 3000, 1000, 0, false},
	{"KD021", "Priya Sundaram", "Sundaram R", "F", "1999-07-27", "2023-06-12", "", "Housekeeper", "Housekeeping", "unskilled", "contract", "contractor", 2, 10500, 2000, 5000, 1600, 400, false},
	{"KD022", "Senthil Murugan", "Murugan P", "M", "1986-11-11", "2021-09-20", "", "Forklift Operator", "Logistics", "skilled", "contract", "contractor", 2, 11500, 2000, 5400, 1600, 500, false},
	{"KD023", "Deepa Krishnan", "Krishnan S", "F", "1995-02-02", "2022-12-05", "", "Housekeeper", "Housekeeping", "unskilled", "contract", "contractor", 2, 10800, 2000, 5120, 1600, 480, false},
	{"KD024", "Vijay Anand", "Anand T", "M", "1992-10-30", "2024-08-26", "", "Material Handler", "Logistics", "semi_skilled", "contract", "contractor", 2, 11200, 2000, 5280, 1600, 920, true},
	// Gurugram sales office (4)
	{"KD025", "Rohit Malik", "Satish Malik", "M", "1986-06-06", "2018-10-01", "", "Regional Sales Manager", "Sales", "highly_skilled", "permanent", "direct", 3, 24000, 0, 9600, 1600, 4800, false},
	{"KD026", "Neha Yadav", "Ramesh Yadav", "F", "1996-03-23", "2022-02-14", "", "Sales Coordinator", "Sales", "skilled", "permanent", "direct", 3, 17000, 1600, 5800, 1600, 1100, false},
	{"KD027", "Amit Chauhan", "Mahesh Chauhan", "M", "1998-12-12", "2023-07-03", "2026-09-15", "Office Assistant", "Administration", "semi_skilled", "permanent", "direct", 3, 15500, 1400, 5000, 1600, 900, false},
	{"KD028", "Simran Kaur", "Harjeet Singh", "F", "1991-09-09", "2019-12-02", "", "Key Account Manager", "Sales", "highly_skilled", "permanent", "direct", 3, 20000, 0, 8000, 1600, 2400, false},
}

// demoMaster holds the optional employee-master facts the demo supplies.
// They are deliberately incomplete (e.g. Bengaluru and Gurugram staff have no
// nature-of-work text, few employees have a permanent address), so registers
// that print them still show missing facts.
var demoMaster = map[string]workforce.Employee{
	"KD001": {BloodGroup: "B+", AadhaarMasked: "XXXX XXXX 0001"},
	"KD002": {BloodGroup: "A+"},
	"KD009": {NatureOfWork: "Supervises the assembly shift", PermanentAddress: "Synthetic village Khed, Taluk Khed, District Pune", BloodGroup: "O+", AadhaarMasked: "XXXX XXXX 4109"},
	"KD010": {NatureOfWork: "Inspects assembled parts against drawings", BloodGroup: "B+"},
	"KD011": {NatureOfWork: "Operates press and drilling machines", PermanentAddress: "Synthetic village Shirur, Taluk Shirur, District Pune"},
	"KD012": {NatureOfWork: "Packs finished goods for dispatch"},
	"KD013": {NatureOfWork: "Fits and maintains machine parts"},
	"KD014": {NatureOfWork: "Moves material between assembly stations", BloodGroup: "A+"},
	"KD015": {NatureOfWork: "Assembles light engineering components"},
	"KD016": {NatureOfWork: "Maintains plant electrical systems"},
	"KD017": {NatureOfWork: "Plans the production schedule", BankName: "Synthetic Co-operative Bank", BankAccountMasked: "XXXXXXXX1717", BankIFSC: "SYNB0000017"},
	"KD018": {NatureOfWork: "Keeps stores and issues material", PermanentAddress: "Synthetic village Melur, Taluk Melur, District Madurai", IdentificationMarks: "Mole on left cheek (synthetic)"},
	"KD019": {NatureOfWork: "Leads the housekeeping crew", PermanentAddress: "Synthetic village Vadipatti, District Madurai", IdentificationMarks: "Scar on right forearm (synthetic)"},
	"KD020": {NatureOfWork: "Loads and unloads trucks", PermanentAddress: "Synthetic village Arani, District Tiruvannamalai", IdentificationMarks: "Mole on chin (synthetic)", BloodGroup: "O-"},
	"KD021": {NatureOfWork: "Cleans offices and shop floor", IdentificationMarks: "Scar on left knee (synthetic)"},
	"KD022": {NatureOfWork: "Operates forklift in the warehouse", PermanentAddress: "Synthetic village Polur, District Tiruvannamalai"},
	"KD023": {NatureOfWork: "Cleans offices and shop floor"},
	"KD024": {NatureOfWork: "Handles material in the warehouse"},
	"KD027": {TerminationReason: "Resigned (synthetic)"},
}

// demoMigrants: synthetic Inter-State migrant workmen at the Chennai
// contractor site. KD024's displacement-allowance payment date and return
// fare are left blank on purpose (missing facts the registers show).
var demoMigrants = map[string]workforce.Employee{
	"KD021": {HomeState: "Odisha", HomeDistrict: "Ganjam", RecruitmentDate: "2023-06-01", DisplacementDate: "2023-06-10",
		DisplacementAllowance: "5250.00", DisplacementPaidDate: "2023-06-12",
		JourneyFrom: "Berhampur, Odisha (synthetic)", JourneyTo: "Chennai contractor site (synthetic)", JourneyMode: "Train, sleeper class",
		JourneyOutwardFare: "650.00", JourneyReturnFare: "650.00", JourneyAllowance: "1300.00", JourneyPaidDate: "2023-06-12",
		PermanentAddress: "Synthetic village Digapahandi, District Ganjam, Odisha"},
	"KD024": {HomeState: "Bihar", HomeDistrict: "Gaya", RecruitmentDate: "2024-08-20", DisplacementDate: "2024-08-26",
		DisplacementAllowance: "6600.00",
		JourneyFrom:           "Gaya, Bihar (synthetic)", JourneyTo: "Chennai contractor site (synthetic)", JourneyMode: "Train, sleeper class",
		JourneyOutwardFare: "900.00", PermanentAddress: "Synthetic village Belaganj, District Gaya, Bihar"},
}

// demoEducation is the synthetic education level printed by the Labour Code
// employee registers, by skill category.
var demoEducation = map[string]string{"highly_skilled": "Graduate", "skilled": "Diploma / ITI", "semi_skilled": "Class XII", "unskilled": "Class X"}

// demoRegisterParticulars fills the Labour Code employee-register
// particulars (synthetic). Pay scale, family details and promotions are
// left blank except where stated, so the registers still show missing facts.
func demoRegisterParticulars(emp *workforce.Employee, e demoEmp, i int) {
	fields := strings.Fields(e.name)
	emp.Surname = fields[len(fields)-1]
	emp.Nationality = "Indian"
	emp.EducationLevel = demoEducation[e.skill]
	emp.PlaceOfBirth = demoLocations[e.loc].City + " (synthetic)"
	emp.Mobile = fmt.Sprintf("+91 00000 %05d (synthetic)", i+1)
	emp.PAN = fmt.Sprintf("SYNPA%04dZ", i+1)
	emp.Nominee = e.fs + " (synthetic)"
	emp.ServiceBookNo = "SB/" + e.code
	emp.PostingDetails = fmt.Sprintf("%s, %s, from %s (synthetic)", demoLocations[e.loc].Name, e.dept, e.doj)
	if !e.noUAN {
		emp.PensionScheme = "EPS"
	}
	switch e.code {
	case "KD009":
		emp.PromotionDetails = "Promoted Fitter to Shift Supervisor on 2021-04-01 (synthetic)"
		emp.FamilyDetails = "Spouse and two children (synthetic)"
	case "KD017":
		emp.FamilyDetails = "Spouse (synthetic)"
	}
	if m, ok := demoMigrants[e.code]; ok {
		emp.HomeState, emp.HomeDistrict, emp.RecruitmentDate = m.HomeState, m.HomeDistrict, m.RecruitmentDate
		emp.DisplacementDate, emp.DisplacementAllowance, emp.DisplacementPaidDate = m.DisplacementDate, m.DisplacementAllowance, m.DisplacementPaidDate
		emp.JourneyFrom, emp.JourneyTo, emp.JourneyMode = m.JourneyFrom, m.JourneyTo, m.JourneyMode
		emp.JourneyOutwardFare, emp.JourneyReturnFare, emp.JourneyAllowance, emp.JourneyPaidDate = m.JourneyOutwardFare, m.JourneyReturnFare, m.JourneyAllowance, m.JourneyPaidDate
		if emp.PermanentAddress == "" {
			emp.PermanentAddress = m.PermanentAddress
		}
	}
}

// demoShiftTimes is the synthetic general-shift time in-out per location.
var demoShiftTimes = []string{"09:30-18:30", "08:00-16:30", "07:00-15:30", "09:30-18:30"}

// demoBonusPeriod is the month in which the synthetic statutory bonus for
// accounting year 2024-25 is paid (Bengaluru HQ office only). The demo has no
// 2024-25 wage months, so the accounting-year totals of the bonus registers
// stay blank (reported missing), as they must.
const demoBonusPeriod = "2025-10"

// demoBonus returns the synthetic bonus entry: eligible when basic + DA is
// within ₹21,000; 8.33% of the ₹7,000 calculation ceiling for 12 months.
func demoBonus(e demoEmp, period string) *workforce.BonusCase {
	if period != demoBonusPeriod || e.loc != 0 {
		return nil
	}
	if e.basic+e.da > 21000 {
		return &workforce.BonusCase{AccountingYear: "2024-25", Eligible: "N", Amount: "0.00", NetPayable: "0.00",
			Remarks: "Not eligible: salary above Rs 21,000 a month (synthetic)"}
	}
	return &workforce.BonusCase{AccountingYear: "2024-25", Eligible: "Y", Percentage: "8.33", Amount: "6997.20",
		PujaInterimPaid: "0.00", NetPayable: "6997.20", PaymentDate: "2025-10-15"}
}

// demoAccidents are synthetic accident-book entries (ESI-covered workers).
// Some optional particulars are left blank on purpose.
var demoAccidents = map[string]map[string][]workforce.Accident{
	"KD014": {"2026-08": {{NoticeDate: "2026-08-12", NoticeTime: "11:20", Date: "2026-08-12", Time: "10:45", Place: "Assembly line 2, Pune plant (synthetic)",
		Cause: "Hand caught between trolley and rack (synthetic)", Nature: "Bruise and laceration, left hand (synthetic)",
		Activity: "Pushing a material trolley to the line", Shift: "General shift",
		NoticeBy: "Sachin Patil, Shift Supervisor, Pune plant (synthetic)", Witnesses: "Ganesh Jadhav, Machine Operator; Rupali More, Assembler (synthetic)",
		ReportDate: "2026-08-13", ReturnDate: "2026-08-17", DaysAbsent: "4"}}},
	"KD020": {"2026-09": {{NoticeDate: "2026-09-21", Date: "2026-09-21", Time: "22:10", Place: "Loading bay, Chennai site (synthetic)",
		Cause: "Slipped on wet ramp (synthetic)", Nature: "Sprained right ankle (synthetic)", Activity: "Unloading cartons from a truck",
		Shift: "Night shift", NoticeBy: "Demo Site Supervisor, Chennai site (synthetic)"}}},
}

// demoMaternity: one synthetic maternity case, reported in the month the
// entries were made (notice and proof of pregnancy; delivery is expected
// after the demo periods, so later dates are blank).
var demoMaternity = map[string]map[string]workforce.MaternityCase{
	"KD017": {"2026-08": {DaysEmployed: "248", NoticeDate: "2026-08-10", ProofPregnancyDate: "2026-08-10", Nominee: "Rajendra Bhosale (synthetic)"}},
}

// demoLeaveEarnedPerMonth is the earned leave (days) accrued each month on
// the synthetic Pune plant leave account, which the Maharashtra muster roll
// prints. Other locations do not supply a leave account.
const demoLeaveEarnedPerMonth = "1.5"

// demoHolidays are national holidays observed at all demo locations.
var demoHolidays = map[string]bool{"2025-10-02": true, "2025-10-20": true, "2025-12-25": true, "2026-08-15": true}

// demoOT: OT hours for factory workers.
var demoOT = map[string]map[string]int64{
	"KD011": {"2025-10": 80, "2025-12": 8, "2026-08": 10, "2026-09": 6}, // 2025-10 planted: 88 h in Q4 2025 (> 75)
	"KD014": {"2026-08": 4},
	"KD015": {"2025-12": 6},
}

// MinimumWageEntry is one row of the demo minimum-wage table: monthly
// basic + DA (paise) by skill category for a state, effective-dated, with
// provenance. Karnataka and Tamil Nadu rows are SAMPLE values (unverified,
// illustrative only); Haryana and Maharashtra rows come from
// docs/research/parameters.json. The table exists to plant and document the
// below-minimum-wage case; the compliance engine holds its own tables.
type MinimumWageEntry struct {
	State         string               `json:"state"`
	Scope         string               `json:"scope"`
	EffectiveFrom string               `json:"effective_from,omitempty"`
	EffectiveTo   string               `json:"effective_to,omitempty"`
	Rates         map[string]int64     `json:"rates_paise"`
	Provenance    workforce.Provenance `json:"provenance"`
}

var DemoMinimumWage = []MinimumWageEntry{
	{State: "Karnataka", Scope: "all employments (SAMPLE)", Rates: map[string]int64{"unskilled": 1200000, "semi_skilled": 1260000, "skilled": 1330000, "highly_skilled": 1400000},
		Provenance: workforce.Provenance{Source: "SAMPLE table for demonstration", Status: "engineering_default", Note: "sample/unverified — not a sourced statutory rate (research: Karnataka 2026 notification unresolved)"}},
	{State: "Tamil Nadu", Scope: "all employments (SAMPLE)", Rates: map[string]int64{"unskilled": 1250000, "semi_skilled": 1300000, "skilled": 1350000, "highly_skilled": 1400000},
		Provenance: workforce.Provenance{Source: "SAMPLE table for demonstration", Status: "engineering_default", Note: "sample/unverified — not a sourced statutory rate (research: TN basic by category not obtained)"}},
	{State: "Haryana", Scope: "all employments", EffectiveFrom: "2026-04-01",
		Rates:      map[string]int64{"unskilled": 1522071, "semi_skilled": 1678074, "skilled": 1850081, "highly_skilled": 1942585},
		Provenance: workforce.Provenance{Source: "docs/research/parameters.json mw.haryana.all_employments (hono.ai; sgcms; greytHR community; outlookmoney)", Status: "corroborated_secondary", Note: "monthly basic; gazette not read"}},
	{State: "Maharashtra", Scope: "shops_commercial zone I", EffectiveFrom: "2026-07-01", EffectiveTo: "2026-12-31",
		Rates:      map[string]int64{"unskilled": 1415500, "semi_skilled": 1499000, "skilled": 1576600},
		Provenance: workforce.Provenance{Source: "docs/research/parameters.json mw.maharashtra.shops_commercial.zone1 (AscentHR 050826; DCPSOL; TeamLease RegTech)", Status: "corroborated_secondary", Note: "basic + VDA 4134; highly skilled not obtained; demo applies it conservatively to the Pune plant as well"}},
}

// demoMinimumWage returns the applicable demo rate (paise) for a state,
// skill and wage period, or ok=false when no row applies.
func demoMinimumWage(state, skill, period string) (int64, MinimumWageEntry, bool) {
	start, end := period+"-01", periodStart(period).AddDate(0, 1, -1).Format("2006-01-02")
	for _, e := range DemoMinimumWage {
		if e.State != state || (e.EffectiveFrom != "" && e.EffectiveFrom > end) || (e.EffectiveTo != "" && e.EffectiveTo < start) {
			continue
		}
		if r, ok := e.Rates[skill]; ok {
			return r, e, true
		}
	}
	return 0, MinimumWageEntry{}, false
}

const sampleMWNote = "SAMPLE minimum-wage table (unverified, illustrative only; not a sourced statutory rate)"

// planted issues (documented in dataset notes and Remarks)
const (
	plantGrossCode   = "KD013"
	plantGrossPeriod = "2026-08"
	plantGrossExcess = 50000 // paise added to the stated gross (₹500.00)
	plantNoUANCode   = "KD024"
	plantBelowMWCode = "KD020"
	plantAllowCode   = "KD005"
	// validation-rules walkthrough plants (workstream F)
	plantLateCode   = "KD012" // 2026-08 wages paid 12 Sep 2026 (due by 7 Sep)
	plantFineCode   = "KD019" // 2026-08 fine ₹900 (above 3% of wages)
	plantOTCode     = "KD011" // 2025-10 80 OT hours: 88 h in Oct–Dec 2025 quarter
	plantChildCode  = "KD008" // date of birth gives age 13 at joining
	plantDupUANCode = "KD023" // same UAN as KD022
	plantLeaveCode  = "KD015" // 2026-09 earned-leave closing 2 days too high
)

func demoPFCeiling(period string) int64 {
	end := periodStart(period).AddDate(0, 1, -1)
	if end.Before(time.Date(2026, 9, 17, 0, 0, 0, 0, time.UTC)) {
		return 15000
	}
	return 25000
}

// demoPT is an illustrative PT slab (rupees) — NOT a sourced table.
func demoPT(state, gender string, grossPaise int64) int64 {
	switch state {
	case "Karnataka":
		if grossPaise >= 2500000 {
			return 200
		}
	case "Maharashtra":
		if gender == "F" {
			if grossPaise > 2500000 {
				return 200
			}
		} else if grossPaise > 1000000 {
			return 200
		}
	}
	return 0 // Tamil Nadu (half-yearly, not in demo months), Haryana (no PT)
}

// demoLWF is an illustrative employee LWF contribution (rupees).
func demoLWF(state, period string, grossPaise int64) int64 {
	switch state {
	case "Maharashtra":
		if strings.HasSuffix(period, "-12") || strings.HasSuffix(period, "-06") {
			return 25
		}
	case "Haryana":
		v := roundDiv(grossPaise*2, 100000) // 0.2% of gross, in rupees
		if v > 34 {
			v = 34
		}
		return v
	}
	return 0
}

func demoRand(code, period string) uint32 {
	h := fnv.New32a()
	h.Write([]byte("records-demo-v1|" + code + "|" + period))
	return h.Sum32()
}

// demoAttendance returns daily codes (index 0 = day 1). "" = not employed.
func demoAttendance(e demoEmp, period string) []string {
	n := daysInPeriod(period)
	start := periodStart(period)
	att := make([]string, n)
	var working []int
	for d := 0; d < n; d++ {
		day := start.AddDate(0, 0, d)
		ds := day.Format("2006-01-02")
		switch {
		case (e.doj != "" && ds < e.doj) || (e.dol != "" && ds > e.dol):
			att[d] = ""
		case day.Weekday() == time.Sunday:
			att[d] = "WO"
		case demoHolidays[ds]:
			att[d] = "H"
		default:
			att[d] = "P"
			working = append(working, d)
		}
	}
	r := demoRand(e.code, period)
	leaves := int(r % 3)            // 0..2 leave days
	absent := int((r >> 4) % 5 / 4) // 1 in 5 has one absent day
	pick := func(k uint32) int {
		if len(working) == 0 {
			return -1
		}
		i := int(k) % len(working)
		d := working[i]
		working = append(working[:i], working[i+1:]...)
		return d
	}
	for i := 0; i < leaves; i++ {
		if d := pick(r >> (8 + 3*i)); d >= 0 {
			att[d] = "L"
		}
	}
	for i := 0; i < absent; i++ {
		if d := pick(r >> 20); d >= 0 {
			att[d] = "A"
		}
	}
	return att
}

func countCodes(att []string) map[string]int {
	c := map[string]int{}
	for _, a := range att {
		c[a]++
	}
	return c
}

type demoBuild struct {
	ds    workforce.Dataset
	notes []string
}

// buildDemoDataset builds the dataset with the given location-name → id map.
func buildDemoDataset(locIDs map[string]string) demoBuild {
	locID := func(i int) string { return locIDs[demoLocations[i].Name] }
	var emps []workforce.Employee
	// ESI numbers are assigned to everyone who has ESI deducted in any month.
	esiDeducted := map[string]bool{}
	var months []workforce.MonthRecord
	for _, p := range demoPeriods {
		for _, e := range demoEmps {
			if e.doj > p+"-31" || (e.dol != "" && e.dol < p+"-01") {
				continue
			}
			m := demoMonth(e, p, locID(e.loc))
			if v, _ := parseMoney(m.Deductions["esi"]); v > 0 {
				esiDeducted[e.code] = true
			}
			months = append(months, m)
		}
	}
	for i := range months {
		months[i].Source = fmt.Sprintf("synthetic:demo/Monthly/%d", i+2)
	}
	for i, e := range demoEmps {
		emp := workforce.Employee{
			Code: e.code, Name: e.name, FatherOrSpouse: e.fs, Gender: e.gender, DOB: e.dob, DOJ: e.doj, DOL: e.dol,
			Designation: e.desig, Department: e.dept, SkillCategory: e.skill, Nature: e.nature, EngagedVia: e.via,
			Address:    fmt.Sprintf("Synthetic address %d, %s", i+1, demoLocations[e.loc].City),
			LocationID: locID(e.loc),
		}
		if x, ok := demoMaster[e.code]; ok {
			emp.NatureOfWork, emp.PermanentAddress, emp.IdentificationMarks, emp.BloodGroup = x.NatureOfWork, x.PermanentAddress, x.IdentificationMarks, x.BloodGroup
			emp.AadhaarMasked, emp.BankAccountMasked, emp.BankName, emp.BankIFSC, emp.TerminationReason = x.AadhaarMasked, x.BankAccountMasked, x.BankName, x.BankIFSC, x.TerminationReason
		}
		demoRegisterParticulars(&emp, e, i)
		if emp.BankAccountMasked == "" {
			emp.BankName, emp.BankAccountMasked, emp.BankIFSC = "Synthetic Bank", fmt.Sprintf("XXXXXXXX%04d", i+1), fmt.Sprintf("SYNB0%06d", i+1)
		}
		if !e.noUAN {
			emp.UAN = fmt.Sprintf("1009%08d", 4100+i+1)
			if e.code == plantDupUANCode {
				emp.UAN = fmt.Sprintf("1009%08d", 4100+i) // planted: the previous employee's UAN
			}
			emp.PFNo = fmt.Sprintf("SYN/%s/%05d", strings.ToUpper(demoLocations[e.loc].State[:2]), i+1)
		}
		if esiDeducted[e.code] {
			emp.ESINo = fmt.Sprintf("99%08d", 5200+i+1)
		}
		emps = append(emps, emp)
	}
	ds := workforce.Dataset{
		Name: demoName, Origin: "sample", Periods: append([]string(nil), demoPeriods...),
		Employees: emps, Months: months,
	}
	ds.SourceHash = demoContentHash(ds, locIDs)
	notes := []string{
		"All names, numbers and identifiers are invented (synthetic demonstration data).",
		fmt.Sprintf("Planted: gross does not reconcile for %s in %s (stated gross exceeds Σ earnings by ₹%s).", plantGrossCode, plantGrossPeriod, fmtMoney(plantGrossExcess)),
		fmt.Sprintf("Planted: %s has no UAN/PF number but PF is deducted.", plantNoUANCode),
		fmt.Sprintf("Planted: %s is paid ₹10000.00 basic+DA, below the %s (Tamil Nadu, unskilled ₹12500.00/month basic+DA).", plantBelowMWCode, sampleMWNote),
		"Minimum-wage rows for Haryana (from 2026-04-01) and Maharashtra shops zone I (2026-07 to 2026-12) are taken from docs/research/parameters.json (corroborated_secondary); demo wages clear them.",
		fmt.Sprintf("Planted: %s has excluded allowances (HRA + conveyance) above 50%% of total remuneration.", plantAllowCode),
		"PF ceiling: ₹15,000 for wage periods ending before 17 Sep 2026, ₹25,000 for 2026-09 (demo applies the ceiling in force on the last day of the wage period). Research notes September 2026 may be split (₹15,000 for 1–16 Sep, ₹25,000 from 17 Sep; single_secondary): the period is a deliberate straddle to be flagged.",
		"PT and LWF amounts use illustrative sample slabs, not sourced tables.",
		fmt.Sprintf("Planted (validation rules): %s 2026-08 wages paid on 12 Sep 2026, after the 7th-day limit.", plantLateCode),
		fmt.Sprintf("Planted (validation rules): %s 2026-08 fine of ₹900, above 3%% of the month's wages.", plantFineCode),
		fmt.Sprintf("Planted (validation rules): %s worked 80 OT hours in 2025-10 (88 h in the Oct–Dec 2025 quarter, above the 75-hour limit).", plantOTCode),
		fmt.Sprintf("Planted (validation rules): %s's date of birth gives age 13 at joining (child labour check).", plantChildCode),
		fmt.Sprintf("Planted (validation rules): %s carries the same UAN as KD022.", plantDupUANCode),
		fmt.Sprintf("Planted (validation rules): %s's 2026-09 earned-leave closing balance is 2 days more than opening + earned − availed.", plantLeaveCode),
	}
	return demoBuild{ds: ds, notes: notes}
}

func demoMonth(e demoEmp, period, locationID string) workforce.MonthRecord {
	loc := demoLocations[e.loc]
	att := demoAttendance(e, period)
	c := countCodes(att)
	dim := int64(len(att))
	payable := int64(c["P"] + c["L"] + c["WO"] + c["H"])
	pr := func(rupees int64) int64 { return roundDiv(rupees*100*payable, dim) }
	basic, da, hra, conv, special := pr(e.basic), pr(e.da), pr(e.hra), pr(e.conv), pr(e.special)
	otHours := demoOT[e.code][period]
	ot := roundDiv(2*(e.basic+e.da)*100*otHours, 208)
	gross := basic + da + hra + conv + special + ot

	// EPF wages are whole rupees (compliance.EPFWages); ESI coverage is
	// tested on gross less overtime (compliance.ESIExcludedEarnings).
	base := roundDiv(basic+da, 100) * 100
	if ceil := demoPFCeiling(period) * 100; base > ceil {
		base = ceil
	}
	pf := roundDiv(base*12, 10000) * 100
	var esi int64
	if gross-ot <= 2100000 {
		esi = (gross*75 + 999999) / 1000000 * 100
	}
	pt := demoPT(loc.State, e.gender, gross) * 100
	lwf := demoLWF(loc.State, period, gross) * 100
	var advance, fines, damage int64
	var adv, fin, dam []workforce.Event
	var remarks []string
	if e.code == "KD026" {
		advance = 150000
		if period == "2025-10" {
			adv = []workforce.Event{{Date: "2025-10-03", Amount: "6000.00", Particulars: "Salary advance (synthetic)", Installment: "1500.00 × 4"}}
		}
	}
	if e.code == "KD011" && period == "2025-12" {
		fines = 10000
		fin = []workforce.Event{{Date: "2025-12-09", Amount: "100.00", Particulars: "Late reporting; fine imposed after show-cause (synthetic)"}}
	}
	if e.code == plantFineCode && period == "2026-08" {
		fines = 90000
		fin = []workforce.Event{{Date: "2026-08-11", Amount: "900.00", Particulars: "Absent from post without permission; fine after show-cause (synthetic). SYNTHETIC PLANTED ISSUE: above 3% of wages"}}
	}
	if e.code == "KD022" && period == "2026-08" {
		damage = 25000
		dam = []workforce.Event{{Date: "2026-08-18", Amount: "250.00", Particulars: "Damage to safety helmet (synthetic)", Installment: "1"}}
	}
	ded := map[string]string{
		"pf": fmtMoney(pf), "esi": fmtMoney(esi), "pt": fmtMoney(pt), "lwf": fmtMoney(lwf),
		"advance": fmtMoney(advance), "fines": fmtMoney(fines),
	}
	if damage > 0 {
		ded["damage"] = fmtMoney(damage)
	}
	total := pf + esi + pt + lwf + advance + fines + damage
	statedGross := gross
	if e.code == plantGrossCode && period == plantGrossPeriod {
		statedGross += plantGrossExcess
		remarks = append(remarks, "SYNTHETIC PLANTED ISSUE: stated gross does not reconcile with earnings")
	}
	if e.noUAN {
		remarks = append(remarks, "SYNTHETIC PLANTED ISSUE: UAN missing while PF is deducted")
	}
	if e.code == plantBelowMWCode {
		remarks = append(remarks, "SYNTHETIC PLANTED ISSUE: basic+DA below the "+sampleMWNote)
	}
	if e.code == plantAllowCode {
		remarks = append(remarks, "SYNTHETIC PLANTED ISSUE: excluded allowances exceed 50% of remuneration")
	}
	if period == "2026-09" {
		remarks = append(remarks, "Wage period straddles the 17 Sep 2026 EPF ceiling change; demo applies ₹25,000")
	}
	leave := map[string]string{}
	if c["L"] > 0 {
		leave["CL"] = strconv.Itoa(min(c["L"], 1))
		if c["L"] > 1 {
			leave["EL"] = strconv.Itoa(c["L"] - 1)
		}
	}
	if len(leave) == 0 {
		leave = nil
	}
	next := periodStart(period).AddDate(0, 1, 6).Format("2006-01-02")
	// Event particulars (show cause, hearing, recovery) for the planted events.
	for i := range fin {
		fin[i].ShowedCause, fin[i].HeardBy, fin[i].RealisedOn = "Yes, 2025-12-10", "Demo Plant Manager (synthetic)", next
		if e.code == plantFineCode {
			fin[i].ShowedCause, fin[i].HeardBy = "Yes, 2026-08-10", "Demo Site Supervisor (synthetic)"
		}
	}
	for i := range dam {
		// heard_by left blank on purpose: a missing fact the register shows
		dam[i].ShowedCause, dam[i].FirstRecovery, dam[i].LastRecovery, dam[i].RealisedOn = "Yes, 2026-08-19", next, next, next
	}
	for i := range adv {
		adv[i].Repaid = "1500.00 recovered with each month's wages from 2025-11-07; no postponement (synthetic)"
		adv[i].FirstRecovery = next
	}
	var otRate, otDates, otExtent, otPaid, normalHours string
	if loc.State == "Maharashtra" {
		normalHours = "8"
	}
	if otHours > 0 {
		otRate = fmtMoney(roundDiv(2*(e.basic+e.da)*100, 208))
		var days []string
		for d := 0; d < len(att) && int64(len(days))*2 < otHours; d++ {
			if att[d] == "P" && d%3 == 1 {
				days = append(days, fmt.Sprintf("%02d", d+1))
			}
		}
		otDates = strings.Join(days, ", ")
		otExtent = "2 h on each date"
		if otHours != int64(len(days))*2 {
			otExtent = fmt.Sprintf("2 h on each date (%d h in all)", otHours)
		}
		otPaid = next
	}
	var lvOpen, lvEarned, lvClose string
	if loc.State == "Maharashtra" && (period == "2026-08" || period == "2026-09") {
		// Earned-leave account (days) for the two consecutive demo months:
		// closing = opening + earned − EL availed; September opens with
		// August's closing balance.
		open := int64(400 + demoRand(e.code, "leave")%9*100) // 4..12 days, in hundredths
		if period == "2026-09" {
			open += 150 - demoELAvailed(e, "2026-08")*100
		}
		lvOpen, lvEarned = demoQty(open), demoLeaveEarnedPerMonth
		lvClose = demoQty(open + 150 - demoELAvailed(e, period)*100)
		if e.code == plantLeaveCode && period == "2026-09" {
			lvClose = demoQty(open + 150 - demoELAvailed(e, period)*100 + 200) // planted: 2 days too high
			remarks = append(remarks, "SYNTHETIC PLANTED ISSUE: earned-leave closing balance does not reconcile")
		}
	}
	var mat *workforce.MaternityCase
	if mc, ok := demoMaternity[e.code][period]; ok {
		mat = &mc
	}
	var accs []workforce.Accident
	if a, ok := demoAccidents[e.code][period]; ok {
		accs = append(accs, a...)
	}
	// time in-out on the days at work (synthetic general shift; half days end at 13:30)
	inOut := make([]string, len(att))
	for d, a := range att {
		switch a {
		case "P":
			inOut[d] = demoShiftTimes[e.loc]
		case "HD":
			inOut[d] = demoShiftTimes[e.loc][:6] + "13:30"
		}
	}
	var tour string
	if e.code == "KD005" && period == "2026-09" {
		tour = "Client visits, Mysuru, 14-16 Sep 2026 (synthetic)"
	}
	payDate := next
	if e.code == plantLateCode && period == "2026-08" {
		payDate = "2026-09-12"
		remarks = append(remarks, "SYNTHETIC PLANTED ISSUE: wages paid after the 7th-day limit")
	}
	if e.code == plantFineCode && period == "2026-08" {
		remarks = append(remarks, "SYNTHETIC PLANTED ISSUE: fine above 3% of wages")
	}
	if e.code == plantOTCode && period == "2025-10" {
		remarks = append(remarks, "SYNTHETIC PLANTED ISSUE: quarterly overtime above the limit")
	}
	return workforce.MonthRecord{
		EmployeeCode: e.code, LocationID: locationID, Period: period,
		RateOfWages: fmtMoney((e.basic + e.da) * 100), RateBasis: "monthly",
		DaysPayable: strconv.FormatInt(payable, 10), DaysWorked: strconv.Itoa(c["P"]),
		LeaveDays: leave, WeeklyOffs: strconv.Itoa(c["WO"]), Holidays: strconv.Itoa(c["H"]),
		OTHours: strconv.FormatInt(otHours, 10), Attendance: att,
		Earnings: map[string]string{
			"basic": fmtMoney(basic), "da": fmtMoney(da), "hra": fmtMoney(hra), "conveyance": fmtMoney(conv),
			"special": fmtMoney(special), "ot_wages": fmtMoney(ot),
		},
		Deductions:  ded,
		Gross:       fmtMoney(statedGross),
		TotalDeduct: fmtMoney(total),
		NetPaid:     fmtMoney(statedGross - total),
		PaymentDate: payDate, PaymentMode: "bank_transfer",
		Remarks: strings.Join(remarks, "; "),
		OTRate:  otRate, OTDates: otDates, OTExtent: otExtent, OTPaymentDate: otPaid, NormalHours: normalHours,
		LeaveOpening: lvOpen, LeaveEarned: lvEarned, LeaveClosing: lvClose,
		Fines: fin, Damages: dam, Advances: adv, Accidents: accs, Maternity: mat,
		WagePeriodKind: "monthly", PaymentRef: fmt.Sprintf("SYN-UTR-%s-%s", strings.ReplaceAll(period, "-", ""), e.code),
		Rates: map[string]string{"basic": fmtMoney(e.basic * 100), "da": fmtMoney(e.da * 100), "allowances": fmtMoney((e.hra + e.conv + e.special) * 100)},
		Shift: "General shift", TourDetails: tour, InOut: inOut, Bonus: demoBonus(e, period),
	}
}

// demoELAvailed is the earned leave (EL days) the demo books in a period:
// every leave day after the first casual-leave day (see demoMonth).
func demoELAvailed(e demoEmp, period string) int64 {
	if l := countCodes(demoAttendance(e, period))["L"]; l > 1 {
		return int64(l - 1)
	}
	return 0
}

// demoQty formats hundredths as a quantity the way the upload parser
// normalises it ("6.5", "7").
func demoQty(hundredths int64) string {
	return strings.TrimSuffix(strings.TrimRight(fmtMoney(hundredths), "0"), ".")
}

// demoContentHash hashes the dataset content with location ids replaced by
// location names, so it is identical across orgs and runs.
func demoContentHash(ds workforce.Dataset, locIDs map[string]string) string {
	names := map[string]string{}
	for n, id := range locIDs {
		names[id] = n
	}
	c := struct {
		E []workforce.Employee
		M []workforce.MonthRecord
	}{}
	for _, e := range ds.Employees {
		e.LocationID = names[e.LocationID]
		c.E = append(c.E, e)
	}
	for _, m := range ds.Months {
		m.LocationID = names[m.LocationID]
		c.M = append(c.M, m)
	}
	b, _ := json.Marshal(c)
	h := sha256.Sum256(b)
	return "synthetic:demo:v1:" + hex.EncodeToString(h[:])
}

func sortedPeriods(ms []workforce.MonthRecord) []string {
	seen := map[string]bool{}
	var out []string
	for _, m := range ms {
		if !seen[m.Period] {
			seen[m.Period] = true
			out = append(out, m.Period)
		}
	}
	sort.Strings(out)
	return out
}
