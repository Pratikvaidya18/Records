package platform

// Synthetic workforce data for the mass print harness (massprint_test.go).
// Every value is invented. One establishment per state carries all five
// establishment types; each has eight people chosen so that every kind of
// register has someone to print: men and women, a contract worker and an
// inter-State migrant engaged through the contractor, an apprentice, a
// leaver, an adolescent and a daily-rated worker.

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"
)

// mpPeriods are the months in the uploaded file. 2025-10 is the last month
// before the Labour Codes (pre_code formats), 2026-09 a Code month; the
// others feed half-yearly and annual returns.
var mpPeriods = []string{"2024-12", "2025-06", "2025-10", "2026-03", "2026-09"}

// mpFeatured are the months that also carry maternity and bonus rows: the
// months registers are printed for.
var mpFeatured = map[string]bool{"2025-10": true, "2026-09": true}

// mpCodeEra switches the harness to a single current Labour Code month
// (RECORDS_MASS_PRINT_PERIOD, e.g. 2026-10): registers are resolved for that
// month only, so an old-Act format the engine still offers shows up, and
// returns use the current return periods.
var mpCodeEra string

func mpSetPeriod(per string) {
	if per == "" {
		return
	}
	mpCodeEra = per
	// current return periods: Dec 2025 (LWF), Q4 FY 2025-26, H1 2026, the
	// last full month and the register month
	mpPeriods = []string{"2025-12", "2026-03", "2026-06", "2026-09", per}
	mpFeatured = map[string]bool{per: true, "2026-09": true}
}

type mpPlace struct {
	Name, State, City, PIN, Gov string
	Code                        string // two letters used in employee codes
	ID                          string
}

type mpPerson struct {
	Code, Name, First, Father, Gender, DOB, DOJ, DOL, Designation, Dept, Skill, Nature, Via string
	Basic                                                                                   float64
	Daily                                                                                   bool
	Migrant                                                                                 bool
}

// mpPeople is the same eight-person roster at every establishment; names
// are prefixed by first names distinctive enough to find in pdftotext.
func mpPeople(p mpPlace) []mpPerson {
	c := func(n int) string { return fmt.Sprintf("%s%04d", p.Code, n) }
	// Imran (6) carries the accident and damage events and is the leaver; in
	// code-era mode he leaves late in the register month so both still print.
	imranDOL := "2026-09-15"
	if mpCodeEra != "" {
		imranDOL = mpCodeEra + "-25"
	}
	return []mpPerson{
		{c(1), "Ramesh Kulkarni", "Ramesh", "Shankar Kulkarni", "M", "1985-04-12", "2019-06-01", "", "Supervisor", "Production", "highly_skilled", "permanent", "direct", 26000, false, false},
		{c(2), "Sunita Deshpande", "Sunita", "Mahesh Deshpande", "F", "1990-09-03", "2021-01-15", "", "Accounts Assistant", "Accounts", "skilled", "permanent", "direct", 21000, false, false},
		{c(3), "Lakshmi Naidu", "Lakshmi", "Venkat Naidu", "F", "1994-02-20", "2023-03-10", "", "Helper", "Housekeeping", "unskilled", "contract", "contractor", 12500, false, false},
		{c(4), "Bholaram Yadav", "Bholaram", "Ramdin Yadav", "M", "1992-11-11", "2024-02-01", "", "Mason", "Civil", "semi_skilled", "contract", "contractor", 15000, false, true},
		{c(5), "Arjun Trainee Menon", "Arjun", "Gopal Menon", "M", "2004-07-07", "2025-04-01", "", "Apprentice Fitter", "Maintenance", "semi_skilled", "apprentice", "direct", 9000, false, false},
		{c(6), "Imran Shaikh", "Imran", "Salim Shaikh", "M", "1988-01-25", "2018-08-20", imranDOL, "Machine Operator", "Production", "skilled", "permanent", "direct", 18500, false, false},
		{c(7), "Pooja Kumari", "Pooja", "Rajesh Kumar", "F", "2008-05-05", "2025-01-06", "", "Packer (adolescent)", "Packing", "unskilled", "temporary", "direct", 11000, false, false},
		{c(8), "Gurpreet Singh", "Gurpreet", "Harjeet Singh", "M", "1979-12-30", "2016-11-01", "", "Loader", "Stores", "unskilled", "temporary", "direct", 520, true, false},
	}
}

func mpContractor(p mpPlace) string { return "Sahyog Manpower Services (" + p.Name + ")" }

func mpLocationRow(p mpPlace) map[string]string {
	return map[string]string{"location_name": p.Name, "state": p.State, "city": p.City, "address": "Plot 12, Synthetic Industrial Area, " + p.City,
		"pin": p.PIN, "establishment_types": "shop;commercial;factory;contractor_site;bocw_site", "principal_employer": "Synthetic Principal Industries Ltd",
		"contractor": mpContractor(p), "nature_of_work": "Manufacture and assembly of electrical panels", "headcount": "8", "manager_name": "Kavita Rao",
		"reg_se": "SE/" + p.Code + "/2019/0042", "reg_factory_licence": "FL/" + p.Code + "/1123", "reg_clra_licence": "CLRA/" + p.Code + "/77",
		"reg_pf_code": p.Code + "BNG0012345000", "reg_esi_code": "53000123450001099", "reg_pe_site_code": "PE/" + p.Code + "/SITE-01", "weekly_off": "6-day"}
}

func mpEmployeeRow(p mpPlace, e mpPerson, i int) map[string]string {
	v := map[string]string{"employee_code": e.Code, "name": e.Name, "location_name": p.Name, "father_or_spouse": e.Father, "gender": e.Gender,
		"dob": e.DOB, "doj": e.DOJ, "dol": e.DOL, "designation": e.Designation, "department": e.Dept, "skill_category": e.Skill, "nature": e.Nature,
		"engaged_via": e.Via, "uan": fmt.Sprintf("1012%02d%06d", i, 345600+i), "pf_no": p.Code + "/BNG/12345/" + strconv.Itoa(100+i),
		"esi_no": fmt.Sprintf("31%08d", 12345670+i), "address": strconv.Itoa(10+i) + " Workers Colony, " + p.City,
		"permanent_address": "Village Rampur, Taluk Sadar, District Gaya", "nature_of_work": e.Designation + " work", "identification_marks": "Mole on left cheek",
		"blood_group": "B+", "aadhaar_masked": fmt.Sprintf("XXXX XXXX %04d", 1200+i), "bank_account_masked": fmt.Sprintf("XXXXXX%04d", 3400+i),
		"bank_name": "State Bank of India", "bank_ifsc": "SBIN0001234", "surname": strings.Fields(e.Name)[len(strings.Fields(e.Name))-1],
		"place_of_birth": "Gaya", "nationality": "Indian", "education_level": "SSLC", "mobile": fmt.Sprintf("98450%05d", 10000+i),
		"pan": fmt.Sprintf("ABCPK%04dQ", 1000+i), "nominee": "Spouse (" + e.Father + ")", "family_details": "Spouse and two children",
		"pension_scheme": "EPS", "service_book_no": "SB-" + e.Code, "posting_details": "Shop floor", "pay_scale": "As per wage settlement 2024",
		"promotion_details": "None"}
	if e.Via == "contractor" {
		v["contractor"] = mpContractor(p)
	}
	if e.DOL != "" {
		v["termination_reason"] = "Resigned"
	}
	if e.Migrant {
		for k, x := range map[string]string{"home_state": "Bihar", "home_district": "Gaya", "recruitment_date": "2024-01-20", "displacement_date": "2024-01-28",
			"displacement_allowance": "7500.00", "displacement_paid_date": "2024-02-05", "journey_from": "Gaya", "journey_to": p.City, "journey_mode": "Train",
			"journey_outward_fare": "1450.00", "journey_return_fare": "1450.00", "journey_allowance": "2900.00", "journey_paid_date": "2024-02-05"} {
			v[k] = x
		}
	}
	return v
}

func mpDays(period string) (time.Time, int) {
	t, _ := time.Parse("2006-01", period)
	return t, t.AddDate(0, 1, -1).Day()
}

func money(f float64) string { return strconv.FormatFloat(math.Round(f*100)/100, 'f', 2, 64) }

// mpMonth builds the attendance, Monthly row and events of one person in one
// month. The attendance codes, days worked and the money agree.
func mpMonth(p mpPlace, e mpPerson, i int, period string) (att map[string]string, mon map[string]string) {
	first, dim := mpDays(period)
	att = map[string]string{"employee_code": e.Code, "location_name": p.Name, "period": period}
	worked, wo, hol, absent, leave := 0.0, 0, 0, 0, 0
	lastDay := dim
	if e.DOL != "" && strings.HasPrefix(e.DOL, period) {
		lastDay, _ = strconv.Atoi(e.DOL[8:])
	}
	for d := 1; d <= dim; d++ {
		day := first.AddDate(0, 0, d-1)
		code, tm := "P", "09:30-18:30"
		switch {
		case d > lastDay:
			code, tm = "", ""
		case day.Weekday() == time.Sunday:
			code, tm = "WO", ""
			wo++
		case period[5:] == "10" && d == 2: // Gandhi Jayanti
			code, tm = "H", ""
			hol++
		case i == 8 && d == 3:
			code, tm = "A", ""
			absent++
		case i == 2 && d == 10:
			code, tm = "CL", ""
			leave++
		case i == 1 && d == 12:
			code, tm = "HD", "09:30-13:30"
			worked += 0.5
		default:
			worked++
		}
		att["d"+strconv.Itoa(d)] = code
		att["t"+strconv.Itoa(d)] = tm
	}
	payable := float64(lastDay - absent)
	earn := map[string]float64{}
	if e.Daily {
		earn["basic"] = e.Basic * (worked + float64(hol))
	} else {
		earn["basic"] = e.Basic * 0.6 * payable / float64(dim)
		earn["da"] = e.Basic * 0.2 * payable / float64(dim)
		earn["hra"] = e.Basic * 0.1 * payable / float64(dim)
		earn["conveyance"] = 800
		earn["special"] = e.Basic*0.1*payable/float64(dim) - 800
		if earn["special"] < 0 {
			earn["special"] = 0
		}
	}
	otHours := 0.0
	if i == 1 || i == 6 {
		otHours = 6
	}
	otRate := e.Basic * 0.8 / float64(dim) / 8 * 2
	if e.Daily {
		otRate = e.Basic / 8 * 2
	}
	earn["ot_wages"] = otHours * otRate
	if i == 7 && period[5:] == "10" {
		earn["bonus"] = 0 // bonus is paid through the Bonus sheet
	}
	gross := 0.0
	for _, v := range earn {
		gross += math.Round(v*100) / 100
	}
	ded := map[string]float64{}
	pfBase := earn["basic"] + earn["da"]
	if e.Nature != "apprentice" {
		ded["pf"] = math.Min(pfBase, 15000) * 0.12
	}
	if gross <= 21000 && e.Nature != "apprentice" {
		ded["esi"] = math.Ceil(gross * 0.0075)
	}
	if gross >= 15000 {
		ded["pt"] = 200
	}
	if i == 4 {
		ded["advance"] = 1000
	}
	if i == 8 {
		ded["fines"] = 100
	}
	if i == 6 {
		ded["damage"] = 250
	}
	tot := 0.0
	for _, v := range ded {
		tot += math.Round(v*100) / 100
	}
	basis := "monthly"
	rate := e.Basic * 0.8
	if e.Daily {
		basis, rate = "daily", e.Basic
	}
	mon = map[string]string{"employee_code": e.Code, "location_name": p.Name, "period": period, "rate_of_wages": money(rate), "rate_basis": basis,
		"days_payable": money(payable), "days_worked": strconv.FormatFloat(worked, 'f', -1, 64), "weekly_offs": strconv.Itoa(wo), "holidays": strconv.Itoa(hol),
		"ot_hours": strconv.FormatFloat(otHours, 'f', -1, 64), "normal_hours": "8", "leave_opening": "12", "leave_earned": "1.5",
		"leave_closing": "13.5", "leave_cl_opening": "7", "leave_cl_earned": "0", "leave_cl_closing": strconv.Itoa(7 - leave),
		"leave_sl_opening": "7", "leave_sl_earned": "0", "leave_sl_closing": "7", "leave_el": "0", "leave_cl": strconv.Itoa(leave), "leave_sl": "0",
		"wage_period_kind": "monthly", "payment_ref": "UTR" + strings.ReplaceAll(period, "-", "") + e.Code, "shift": "General (09:30-18:30)",
		"rate_basic": money(e.Basic * 0.6), "rate_da": money(e.Basic * 0.2), "rate_allowances": money(e.Basic * 0.2),
		"gross": money(gross), "total_deductions": money(tot), "net_paid": money(gross - tot), "payment_date": first.AddDate(0, 1, 6).Format("2006-01-02"),
		"payment_mode": "bank_transfer", "remarks": "Synthetic"}
	if e.Daily {
		mon["wage_period_kind"], mon["rate_basic"], mon["rate_da"], mon["rate_allowances"] = "daily", money(e.Basic), "0.00", "0.00"
	}
	if otHours > 0 {
		mon["ot_rate"], mon["ot_dates"], mon["ot_extent"] = money(otRate), "05, 19", "3, 3"
		mon["ot_payment_date"] = mon["payment_date"]
	}
	if i == 7 {
		mon["tour_details"] = "None"
	}
	for _, k := range []string{"basic", "da", "hra", "conveyance", "special", "other_allowance", "ot_wages", "bonus", "arrears", "incentive",
		"leave_encashment", "washing_allowance", "medical_allowance", "maternity_benefit", "subsistence_allowance", "service_weightage",
		"concessional_supply", "leave_wages"} {
		mon["earn_"+k] = money(earn[k])
	}
	for _, k := range []string{"pf", "esi", "pt", "lwf", "tds", "advance", "fines", "damage", "canteen", "other", "society", "insurance"} {
		mon["deduct_"+k] = money(ded[k])
	}
	return att, mon
}

// mpWorkbook is the filled Records input template (all nine sheets).
func mpWorkbook(places []mpPlace) ([]byte, error) {
	rows := map[string][]map[string]string{}
	for _, p := range places {
		rows["Locations"] = append(rows["Locations"], mpLocationRow(p))
		people := mpPeople(p)
		for i, e := range people {
			n := i + 1
			rows["Employees"] = append(rows["Employees"], mpEmployeeRow(p, e, n))
			for _, per := range mpPeriods {
				if e.DOL != "" && per > e.DOL[:7] {
					continue
				}
				if per < e.DOJ[:7] {
					continue
				}
				att, mon := mpMonth(p, e, n, per)
				rows["Attendance"] = append(rows["Attendance"], att)
				rows["Monthly"] = append(rows["Monthly"], mon)
				first, _ := mpDays(per)
				d := func(day int) string { return first.AddDate(0, 0, day-1).Format("2006-01-02") }
				key := map[string]string{"employee_code": e.Code, "location_name": p.Name, "period": per}
				with := func(m map[string]string) map[string]string {
					for k, v := range key {
						m[k] = v
					}
					return m
				}
				switch n {
				case 4:
					rows["Events"] = append(rows["Events"], with(map[string]string{"type": "advance", "date": d(4), "amount": "5000.00", "particulars": "Festival advance",
						"installment": "1000.00 x 5", "first_recovery": first.AddDate(0, 1, 6).Format("2006-01-02"), "repaid": "1 of 5 instalments"}))
				case 8:
					rows["Events"] = append(rows["Events"], with(map[string]string{"type": "fine", "date": d(8), "amount": "100.00", "particulars": "Late reporting (repeated)",
						"showed_cause": "Yes, " + d(9), "heard_by": "Kavita Rao (Manager)", "realised_on": first.AddDate(0, 1, 6).Format("2006-01-02")}))
				case 6:
					rows["Events"] = append(rows["Events"], with(map[string]string{"type": "damage", "date": d(11), "amount": "250.00", "particulars": "Broken gauge",
						"installment": "250.00 x 1", "showed_cause": "Yes, " + d(12), "heard_by": "Kavita Rao (Manager)", "first_recovery": first.AddDate(0, 1, 6).Format("2006-01-02"),
						"last_recovery": first.AddDate(0, 1, 6).Format("2006-01-02")}))
					rows["Accidents"] = append(rows["Accidents"], with(map[string]string{"date": d(14), "time": "11:20", "place": "Press shop bay 2",
						"cause": "Hand caught in press guard", "nature": "Laceration, right index finger", "activity": "Loading sheet metal", "shift": "General",
						"notice_date": d(14), "notice_time": "12:00", "notice_by": "Ramesh Kulkarni, Supervisor", "witnesses": "Bholaram Yadav; Gurpreet Singh",
						"report_date": d(15), "return_date": d(20), "days_absent": "0"}))
				case 2:
					if mpFeatured[per] {
						rows["Maternity"] = append(rows["Maternity"], with(map[string]string{"laid_off": "Nil", "days_employed": "240", "notice_date": d(3),
							"proof_pregnancy_date": d(3), "child_birth_date": d(25), "proof_delivery_date": d(27), "advance_date": d(5), "advance_amount": "21000.00",
							"subsequent_date": d(28), "subsequent_amount": "42000.00", "bonus_date": d(28), "bonus_amount": "3500.00", "nominee": "Mahesh Deshpande"}))
					}
				}
				if mpFeatured[per] {
					rows["Bonus"] = append(rows["Bonus"], with(map[string]string{"accounting_year": "2024-25", "eligible": "Y", "percentage": "8.33",
						"amount": money(e.Basic * 0.6 * 12 * 0.0833), "puja_interim_paid": "0.00", "net_payable": money(e.Basic * 0.6 * 12 * 0.0833),
						"payment_date": d(15), "remarks": "Synthetic"}))
				}
			}
		}
	}
	var sheets []xlsxSheet
	for _, sh := range inputSheets {
		if sh.Name == "Leave" {
			continue // day-by-day attendance is supplied; a leave register would conflict
		}
		var hdr []string
		for _, c := range sh.Cols {
			hdr = append(hdr, c.Name)
		}
		out := [][]string{hdr}
		for _, r := range rows[sh.Name] {
			line := make([]string, len(hdr))
			for j, h := range hdr {
				line[j] = r[h]
			}
			out = append(out, line)
		}
		sheets = append(sheets, xlsxSheet{Name: sh.Name, Rows: out, Bold: 1})
	}
	return writeXLSX(sheets)
}

// mpClientCSV is a client payroll export with the client's own headings
// for one establishment and month, sent through the mapping workflow.
func mpClientCSV(p mpPlace, period string) []byte {
	var b strings.Builder
	b.WriteString("Emp No,Employee Name,Father's Name,Branch,Salary Month,Basic Pay,HRA,Gross Salary,Total Deductions,Net Pay\n")
	for i, e := range mpPeople(p) {
		_, m := mpMonth(p, e, i+1, period)
		fmt.Fprintf(&b, "%s,%s,%s,%s,%s,%s,%s,%s,%s,%s\n", e.Code, e.Name, e.Father, p.Name, period, m["earn_basic"], m["earn_hra"], m["gross"], m["total_deductions"], m["net_paid"])
	}
	return []byte(b.String())
}
