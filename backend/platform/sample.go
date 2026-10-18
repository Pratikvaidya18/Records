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
		Zone: "South", PIN: "560038", EstablishmentTypes: []string{"shop", "commercial"},
		Registrations: map[string]string{"se": "SYN-KA-SE-0001", "pf_code": "SYN-KA-PF-0001", "esi_code": "SYN-KA-ESI-0001"},
		Headcount:     8, ManagerName: "Demo Manager (synthetic)"},
	{Name: "Pune plant", Address: "Synthetic address: Plot 7, Demo Industrial Area, Chakan", State: "Maharashtra", City: "Pune",
		Zone: "West", PIN: "410501", EstablishmentTypes: []string{"factory"}, NatureOfWork: "Light engineering assembly",
		Registrations: map[string]string{"factory_licence": "SYN-MH-FAC-0002", "pf_code": "SYN-MH-PF-0002", "esi_code": "SYN-MH-ESI-0002"},
		Headcount:     9, ManagerName: "Demo Plant Manager (synthetic)"},
	{Name: "Chennai contractor site", Address: "Synthetic address: 3 Demo Logistics Park, Guindy", State: "Tamil Nadu", City: "Chennai",
		Zone: "South", PIN: "600032", EstablishmentTypes: []string{"contractor_site"},
		PrincipalEmployer: "Karma Demo Manufacturing Pvt Ltd (synthetic)", Contractor: "Demo Facility Services LLP (synthetic)",
		NatureOfWork:  "Housekeeping and material handling",
		Registrations: map[string]string{"clra_licence": "SYN-TN-CLRA-0003", "pf_code": "SYN-TN-PF-0003", "esi_code": "SYN-TN-ESI-0003"},
		Headcount:     7, ManagerName: "Demo Site Supervisor (synthetic)"},
	{Name: "Gurugram sales office", Address: "Synthetic address: 21 Demo Tower, Sector 44", State: "Haryana", City: "Gurugram",
		Zone: "North", PIN: "122002", EstablishmentTypes: []string{"shop", "commercial"},
		Registrations: map[string]string{"se": "SYN-HR-SE-0004", "pf_code": "SYN-HR-PF-0004"},
		Headcount:     4, ManagerName: "Demo Sales Head (synthetic)"},
}

type demoEmp struct {
	code, name, fs, gender, dob, doj, dol, desig, dept, skill, nature, via string
	loc                                                                   int
	basic, da, hra, conv, special                                         int64 // full monthly rupees
	noUAN                                                                 bool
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
	{"KD008", "Divya Prakash", "Om Prakash", "F", "1999-03-14", "2024-05-20", "", "Office Assistant", "Administration", "unskilled", "permanent", "direct", 0, 9500, 2500, 4800, 1600, 600, false},
	// Pune plant (9)
	{"KD009", "Sachin Patil", "Dattatray Patil", "M", "1984-07-09", "2015-08-10", "", "Shift Supervisor", "Production", "skilled", "permanent", "direct", 1, 16000, 3000, 7600, 1600, 1800, false},
	{"KD010", "Pooja Kulkarni", "Anil Kulkarni", "F", "1994-01-26", "2019-11-04", "", "Quality Inspector", "Quality", "skilled", "permanent", "direct", 1, 11500, 2500, 5600, 1600, 800, false},
	{"KD011", "Ganesh Jadhav", "Maruti Jadhav", "M", "1991-10-05", "2017-02-13", "", "Machine Operator", "Production", "semi_skilled", "permanent", "direct", 1, 10500, 2500, 5200, 1600, 700, false},
	{"KD012", "Sneha Deshmukh", "Vilas Deshmukh", "F", "1998-06-18", "2022-01-03", "", "Packer", "Dispatch", "unskilled", "permanent", "direct", 1, 10000, 2400, 4960, 1600, 540, false},
	{"KD013", "Vikas Shinde", "Bhimrao Shinde", "M", "1989-03-03", "2016-05-23", "", "Fitter", "Maintenance", "skilled", "permanent", "direct", 1, 12000, 2600, 5840, 1600, 960, false},
	{"KD014", "Amol Pawar", "Shankar Pawar", "M", "1996-09-12", "2021-08-16", "", "Helper", "Production", "unskilled", "permanent", "direct", 1, 9800, 2400, 4880, 1600, 320, false},
	{"KD015", "Rupali More", "Sunil More", "F", "1993-12-01", "2020-10-12", "", "Assembler", "Production", "semi_skilled", "permanent", "direct", 1, 10200, 2400, 5040, 1600, 760, false},
	{"KD016", "Nitin Gaikwad", "Prakash Gaikwad", "M", "1997-04-22", "2025-11-10", "", "Electrician", "Maintenance", "skilled", "permanent", "direct", 1, 11000, 2500, 5400, 1600, 500, false},
	{"KD017", "Swati Bhosale", "Rajendra Bhosale", "F", "1987-02-14", "2014-06-30", "", "Production Planner", "Planning", "highly_skilled", "permanent", "direct", 1, 13500, 3000, 6600, 1600, 1300, false},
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
	{"KD026", "Neha Yadav", "Ramesh Yadav", "F", "1996-03-23", "2022-02-14", "", "Sales Coordinator", "Sales", "skilled", "permanent", "direct", 3, 13000, 1500, 5800, 1600, 1100, false},
	{"KD027", "Amit Chauhan", "Mahesh Chauhan", "M", "1998-12-12", "2023-07-03", "2026-09-15", "Office Assistant", "Administration", "semi_skilled", "permanent", "direct", 3, 11000, 1500, 5000, 1600, 900, false},
	{"KD028", "Simran Kaur", "Harjeet Singh", "F", "1991-09-09", "2019-12-02", "", "Key Account Manager", "Sales", "highly_skilled", "permanent", "direct", 3, 20000, 0, 8000, 1600, 2400, false},
}

// demoHolidays are national holidays observed at all demo locations.
var demoHolidays = map[string]bool{"2025-10-02": true, "2025-10-20": true, "2025-12-25": true, "2026-08-15": true}

// demoOT: OT hours for factory workers.
var demoOT = map[string]map[string]int64{
	"KD011": {"2025-10": 12, "2025-12": 8, "2026-08": 10, "2026-09": 6},
	"KD014": {"2026-08": 4},
	"KD015": {"2025-12": 6},
}

// SampleMinimumWage is the SAMPLE minimum-wage table used only to plant the
// below-minimum-wage case. It is NOT a sourced statutory table: monthly
// basic + DA in rupees by state and skill category, marked sample/unverified.
var SampleMinimumWage = map[string]map[string]int64{
	"Karnataka":   {"unskilled": 12000, "semi_skilled": 12600, "skilled": 13300, "highly_skilled": 14000},
	"Maharashtra": {"unskilled": 12000, "semi_skilled": 12500, "skilled": 13000, "highly_skilled": 13500},
	"Tamil Nadu":  {"unskilled": 12500, "semi_skilled": 13000, "skilled": 13500, "highly_skilled": 14000},
	"Haryana":     {"unskilled": 11000, "semi_skilled": 11500, "skilled": 12100, "highly_skilled": 12700},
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
		if !e.noUAN {
			emp.UAN = fmt.Sprintf("1009%08d", 4100+i+1)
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
		fmt.Sprintf("Planted: %s is paid below the %s (Tamil Nadu, unskilled ₹%d.00/month basic+DA).", plantBelowMWCode, sampleMWNote, SampleMinimumWage["Tamil Nadu"]["unskilled"]),
		fmt.Sprintf("Planted: %s has excluded allowances (HRA + conveyance) above 50%% of total remuneration.", plantAllowCode),
		"PF ceiling: ₹15,000 for wage periods ending before 17 Sep 2026, ₹25,000 for 2026-09 (ceiling in force on the last day of the wage period; the period straddles the change).",
		"PT and LWF amounts use illustrative sample slabs, not sourced tables.",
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

	base := basic + da
	if ceil := demoPFCeiling(period) * 100; base > ceil {
		base = ceil
	}
	pf := roundDiv(base*12, 10000) * 100
	var esi int64
	if gross <= 2100000 {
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
		PaymentDate: next, PaymentMode: "bank_transfer",
		Remarks: strings.Join(remarks, "; "),
		Fines:   fin, Damages: dam, Advances: adv,
	}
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
