package statutory

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"interim-registers/workforce"
)

// formatsSourceDir returns the absolute repository formats/source directory.
func formatsSourceDir(t *testing.T) string {
	t.Helper()
	_, file, _, _ := runtime.Caller(0)
	d, err := filepath.Abs(filepath.Join(filepath.Dir(file), "..", "..", "formats", "source"))
	if err != nil {
		t.Fatal(err)
	}
	return d
}

func fileSHA(t *testing.T, p string) string {
	t.Helper()
	b, err := os.ReadFile(p)
	if err != nil {
		t.Skipf("source workbook unavailable: %v", err)
	}
	return sha(b)
}

const (
	musterPath   = "CLRA/Done Format/Karnataka/Form T_COMBINED MUSTER ROLL D n.xlsx"
	overtimePath = "CLRA/Done Format/Karnataka/Form XXIII Overtime Register.xlsx"
	finesPath    = "CLRA/Done Format/Karnataka/Form XXI Register of Fines.xlsx"
)

// musterEntry mirrors sheet "nov" of the owner's Form T combined muster roll:
// title lines A1:A8, header labels A10:A13, headings row 15, numbering row 16
// (L16:AO16 merged under the 30 day columns), data from row 17.
func musterEntry(sum string) workforce.FormatEntry {
	cols := []workforce.Column{
		{Key: "c01", Label: "Sl No", Number: "1", Binding: "calc.serial", Col: 1, Cell: "A15"},
		{Key: "c02", Label: "Emp Code", Number: "1A", Binding: "emp.code", Col: 2, Cell: "B15"},
		{Key: "c03", Label: "Name of employee", Number: "2", Binding: "emp.name", Col: 3, Cell: "C15"},
		{Key: "c04", Label: "Father/ Husband's name", Number: "3", Binding: "emp.father_or_spouse", Col: 4, Cell: "D15"},
		{Key: "c05", Label: "Male/Female", Number: "4", Binding: "emp.gender", Col: 5, Cell: "E15"},
		{Key: "c06", Label: "Designation/ Department", Number: "5", Binding: "emp.designation", Col: 6, Cell: "F15"},
		{Key: "c07", Label: "Date of\njoining", Number: "6", Binding: "emp.doj", Col: 7, Cell: "G15"},
		{Key: "c08", Label: "ESI No", Number: "7", Binding: "emp.esi_no", Col: 8, Cell: "H15"},
		{Key: "c09", Label: "PF No", Number: "8", Binding: "emp.pf_no", Col: 9, Cell: "I15"},
		{Key: "c10", Label: "UAN", Number: "9", Binding: "emp.uan", Col: 10, Cell: "J15"},
		{Key: "c11", Label: "Wages Fixed including VDA", Number: "10", Binding: "month.rate_of_wages", Col: 11, Cell: "K15"},
	}
	for d := 1; d <= 30; d++ {
		num := ""
		if d == 1 {
			num = "11"
		}
		col := 11 + d
		cols = append(cols, workforce.Column{Key: fmt.Sprintf("d%02d", d), Label: fmt.Sprint(d), Number: num, Binding: fmt.Sprintf("att.day:%d", d), Repeat: "days", Col: col})
	}
	cols = append(cols,
		workforce.Column{Key: "c12", Label: "Please mention the date of suspension of the employees if any", Number: "12", Binding: "", Col: 42, Cell: "AP15"},
		workforce.Column{Key: "c13", Label: "No of payable days", Number: "13", Binding: "month.days_payable", Col: 43, Cell: "AQ15"},
		workforce.Column{Key: "c14", Label: "Total OT\nHours Worked", Number: "14", Binding: "month.ot_hours", Col: 44, Cell: "AR15"},
		workforce.Column{Key: "c15", Label: "Remarks", Number: "15", Binding: "month.remarks", Col: 45, Cell: "AS15"},
	)
	return workforce.FormatEntry{
		ID: "clra-karnataka-form-t-combined-muster-roll", Act: "Karnataka Shops and Commercial Establishments Rules, 1963 (combined)", ActCode: "se", State: "Karnataka",
		FormCode: "Form T", Title: "Combined Muster Roll cum Register of Wages", RuleRef: "Rule 24(9-B)", Regime: "pre_code", Kind: "register", Frequency: "monthly", Language: "en",
		Source:  workforce.FormatSource{Path: musterPath, SHA256: sum, Type: "xlsx", Sheet: "nov", Origin: "owner_supplied"},
		Columns: cols,
		HeaderFields: []workforce.HeaderField{
			{Label: "Month", Binding: "calc.period", Cell: "A10"},
			{Label: "Name and address of Establishment: ", Binding: "loc.name_address", Cell: "A11"},
			{Label: "Name and address of Principal Employer:  ", Binding: "loc.principal_employer", Cell: "A12"},
			{Label: "Name and address of contractor: ", Binding: "loc.contractor", Cell: "A13"},
		},
		TitleLines: []string{
			"Muster-roll cum register of wages",
			"Form T",
			"COMBINED MUSTER ROLL CUM REGISTER OF WAGES",
			"See Rule 24(9-B) of the Karnataka Shops and Commercial Establishment Rules, 1963 In lieu of",
			"1. Forms I and II of Rule 22(4); Form IV of Rule 28(2) and Forms V and VII of Rule 29(1) and (5) of the Karnataka Minimum Wages rules 1958.",
			"2. Form I of Rule 3(1) of the Karnataka Payment Wages Rules,1963.",
			"3. Form XIII of Rule 75 and Forms XV, XVII,.XX, XXI, XXII and XXIII of Rule 78(1)(a)(i), (ii) and (iii) of Contract Labour (Regulation and Abolition) (Karnataka) Rules, 1974.",
			"4. Form XIII of Rule 43 and Forms XVII, XVIII, XIX, XX, XXI and XXII of Rule 46(2)(a), (c) and (d) of Inter-State Migrant Workmen (Regulation of Employment and Conditions of Service) (Karnataka) Rules, 1981.",
		},
		Orientation: "landscape", HeaderRows: []int{15, 16}, DataStartRow: 17, Status: "source_format",
	}
}

// overtimeEntry mirrors the owner's CLRA Karnataka Form XXIII (row 14
// headings, row 15 numbers, data from 16).
func overtimeEntry(sum string) workforce.FormatEntry {
	return workforce.FormatEntry{
		ID: "clra-karnataka-form-xxiii", Act: "Contract Labour (Regulation and Abolition) Act, 1970", ActCode: "clra", State: "Karnataka",
		FormCode: "Form XXIII", Title: "Register of Overtime", RuleRef: "Rule 78(1)(d)(iv)", Regime: "pre_code", Kind: "register", Frequency: "monthly", Language: "en",
		Source: workforce.FormatSource{Path: overtimePath, SHA256: sum, Type: "xlsx", Sheet: "Sheet1", Origin: "owner_supplied"},
		Columns: []workforce.Column{
			{Key: "c01", Label: "S.No", Number: "1", Binding: "calc.serial", Col: 1},
			{Key: "c02", Label: "Emp ID", Number: "1A", Binding: "emp.code", Col: 2},
			{Key: "c03", Label: "Name of employee", Number: "2", Binding: "emp.name", Col: 3},
			{Key: "c04", Label: "Father's/Husband's name", Number: "3", Binding: "emp.father_or_spouse", Col: 4},
			{Key: "c05", Label: "Sex", Number: "4", Binding: "emp.gender", Col: 5},
			{Key: "c06", Label: "Designation/Nature of employment", Number: "5", Binding: "emp.designation", Col: 6},
			{Key: "c07", Label: "Date on which overtime worked", Number: "6", Binding: "", Col: 7},
			{Key: "c08", Label: "Total overtime worked or production in case of piece-workers", Number: "7", Binding: "month.ot_hours", Col: 8},
			{Key: "c09", Label: "Normal Rate of wages", Number: "8", Binding: "month.rate_of_wages", Col: 9},
			{Key: "c10", Label: "Overtime Rate of wages", Number: "9", Binding: "", Col: 10},
			{Key: "c11", Label: "Overtime Earnings", Number: "10", Binding: "earn.ot_wages", Col: 11},
			{Key: "c12", Label: "Date on which Overtime Payment Made", Number: "11", Binding: "month.payment_date", Col: 12},
			{Key: "c13", Label: "Remarks", Number: "12", Binding: "month.remarks", Col: 13},
		},
		HeaderFields: []workforce.HeaderField{
			{Label: "Name and address of contractor: ", Binding: "loc.contractor", Cell: "A8"},
			{Label: "Nature and location of work: ", Binding: "loc.nature_of_work", Cell: "A9"},
			{Label: "Name and address of establishment in/under which contract is carried on: ", Binding: "loc.name_address", Cell: "A10"},
			{Label: "Name and address of principal employer:", Binding: "loc.principal_employer", Cell: "A11"},
			{Label: "Month Ending  ", Binding: "calc.period_to", Cell: "A13"},
		},
		TitleLines:  []string{"Contract Labour (Regulation And Abolition Karnataka ) Rules, 1974", "Form XXIII", "Rule 78(1)(d)(iv)", "Register of Overtime"},
		Orientation: "landscape", HeaderRows: []int{14, 15}, DataStartRow: 16, Status: "source_format",
	}
}

// finesEntry mirrors the owner's CLRA Karnataka Form XXI (event register).
func finesEntry(sum string) workforce.FormatEntry {
	return workforce.FormatEntry{
		ID: "clra-karnataka-form-xxi", Act: "Contract Labour (Regulation and Abolition) Act, 1970", ActCode: "clra", State: "Karnataka",
		FormCode: "Form XXI", Title: "Register of Fines", RuleRef: "78(1)(d)(v)", Regime: "pre_code", Kind: "register", Frequency: "event", Language: "en",
		Source: workforce.FormatSource{Path: finesPath, SHA256: sum, Type: "xlsx", Sheet: "Sheet1", Origin: "owner_supplied"},
		Columns: []workforce.Column{
			{Key: "c01", Label: "S.No", Number: "1", Binding: "calc.serial", Col: 1},
			{Key: "c02", Label: "Name of workman", Number: "2", Binding: "emp.name", Col: 2},
			{Key: "c03", Label: "Father's/Husbands Name name", Number: "3", Binding: "emp.father_or_spouse", Col: 3},
			{Key: "c04", Label: "Designation/Nature of Work", Number: "4", Binding: "emp.designation", Col: 4},
			{Key: "c05", Label: "Act or omission for which fine imposed", Number: "5", Binding: "event.fines.particulars", Col: 5},
			{Key: "c06", Label: "Date of Offence", Number: "6", Binding: "event.fines.date", Col: 6},
			{Key: "c07", Label: "Whether employee showed cause against fine", Number: "7", Binding: "", Col: 7},
			{Key: "c08", Label: "Name of person in whose presencce employees explanation was heard", Number: "8", Binding: "", Col: 8},
			{Key: "c09", Label: "Wage periods and wages payable", Number: "9", Binding: "calc.period", Col: 9},
			{Key: "c10", Label: "Amount of fine imposed", Number: "10", Binding: "event.fines.amount", Col: 10},
			{Key: "c11", Label: "Date on which fine realised", Number: "11", Binding: "", Col: 11},
			{Key: "c12", Label: "Remarks", Number: "12", Binding: "month.remarks", Col: 12},
		},
		HeaderFields: []workforce.HeaderField{
			{Label: "Name and address of contractor:", Binding: "loc.contractor", Cell: "A8"},
			{Label: "Nature and location of work: ", Binding: "loc.nature_of_work", Cell: "A9"},
			{Label: "Name and address of establishment in/under which contract is carried on: ", Binding: "loc.name_address", Cell: "A10"},
			{Label: "Name and address of principal employer: ", Binding: "loc.principal_employer", Cell: "A11"},
			{Label: "Period ", Binding: "calc.period", Cell: "A13"},
		},
		TitleLines:  []string{"Contract Labour (Register And Abolotion Karnataka) Rules,1974", "Form XXI", "78(1)(d)(v)", "Register of Fines"},
		FooterLines: []string{"Signature of Contractor", "Signature of Principal Employer"},
		Orientation: "landscape", HeaderRows: []int{15, 16}, DataStartRow: 17, Status: "source_format",
	}
}

const cardPath = "CLRA/Done Format/Karnataka/Form XIV Employment Card.xlsx"

// cardEntry mirrors the owner's CLRA Karnataka Form XIV employment card
// (no columns; labels in A8:A26 with values written after them).
func cardEntry(sum string) workforce.FormatEntry {
	return workforce.FormatEntry{
		ID: "clra-karnataka-form-xiv-employment-card", Act: "Contract Labour (Regulation and Abolition) Act, 1970", ActCode: "clra", State: "Karnataka",
		FormCode: "Form XIV", Title: "Employment Card", RuleRef: "Rule 76", Regime: "pre_code", Kind: "card", Frequency: "once", Language: "en",
		Source: workforce.FormatSource{Path: cardPath, SHA256: sum, Type: "xlsx", Sheet: "Sheet1", Origin: "owner_supplied"},
		HeaderFields: []workforce.HeaderField{
			{Label: "Name and address of contractor:", Binding: "loc.contractor", Cell: "A8"},
			{Label: "Nature and location of work:", Binding: "loc.nature_of_work", Cell: "A9"},
			{Label: "Name and address of establishment in/under which contract is carried on:", Binding: "loc.name", Cell: "A10"},
			{Label: "Name and address of principal employer:", Binding: "loc.principal_employer", Cell: "A11"},
			{Label: "1. Name of workman:", Binding: "emp.name", Cell: "A13"},
			{Label: "2. Serial Number in the Register of Workmen Employed:", Binding: "", Cell: "A14"},
			{Label: "3. Nature of employment/designation:", Binding: "emp.designation", Cell: "A15"},
			{Label: "4. Wage rate (with particulars of unit, in case of piece work)", Binding: "month.rate_of_wages", Cell: "A16"},
			{Label: "5. Wage Period", Binding: "calc.period", Cell: "A17"},
			{Label: "6. Tenure of Employment:", Binding: "", Cell: "A18"},
			{Label: "7. Date of Joining:", Binding: "emp.doj", Cell: "A19"},
			{Label: "8. Remarks:", Binding: "month.remarks", Cell: "A20"},
			{Label: "Signature of contractor", Binding: "sign.employer", Cell: "B22"},
		},
		TitleLines:  []string{"Contract Labour (Regulation And Abolition Karnataka) Rules, 1974", "Form XIV", "Rule 76", "Employment Card"},
		Orientation: "portrait", Status: "source_format",
	}
}

const kannadaName = "ಸುಮಿತ್ರಾ ಹೆಗಡೆ"
const trickyName = `Ravi "Ravi" D'Souza <&> Sons`

// syntheticRequest builds 25 synthetic employees (all invented) for period
// 2026-09 at a fictitious Bengaluru contractor site.
func syntheticRequest(entry workforce.FormatEntry) workforce.RenderRequest {
	loc := workforce.Location{ID: "loc-blr", OrgID: "org-demo", Name: "Karma Demo Manufacturing Pvt Ltd - Bengaluru Site (SYNTHETIC)", Address: "12 Example Road, Peenya, Bengaluru 560058", State: "Karnataka", City: "Bengaluru",
		PrincipalEmployer: "Karma Demo Manufacturing Pvt Ltd, 12 Example Road, Bengaluru", Contractor: "Sample Facility Services (SYNTHETIC), 4 Test Lane, Bengaluru", NatureOfWork: "Housekeeping and material handling, Peenya plant"}
	first := []string{"Asha", "Bharat", "Chitra", "Dinesh", "Esha", "Farhan", "Gita", "Harish", "Indu", "Jagadish", "Kavya", "Lokesh", "Meena", "Naveen", "Omkar", "Pooja", "Qadir", "Rekha", "Suresh", "Tara", "Umesh", "Vani", "Wasim", "Yamuna"}
	var emps []workforce.Employee
	var months []workforce.MonthRecord
	for i := 0; i < 25; i++ {
		code := fmt.Sprintf("KD-%03d", i+1)
		name := ""
		switch {
		case i == 3:
			name = kannadaName
		case i == 7:
			name = trickyName
		case i < len(first):
			name = first[i] + " Synthetic"
		default:
			name = "Zubin Synthetic"
		}
		g := "M"
		if i%2 == 1 {
			g = "F"
		}
		e := workforce.Employee{Code: code, Name: name, FatherOrSpouse: "Parent of " + code, Gender: g, DOJ: "2024-04-01", Designation: "Helper / Material handling", UAN: fmt.Sprintf("1009%08d", 10000+i), PFNo: fmt.Sprintf("KN/BNG/0012345/000/%04d", i+1), ESINo: fmt.Sprintf("53%08d", 4400+i), LocationID: loc.ID}
		if i == 5 {
			e.UAN = "" // planted: missing UAN
		}
		if i == 9 {
			e.DOJ = "2026-09-15" // joined mid-month: days 1-14 are blank, not missing
		}
		emps = append(emps, e)
		att := make([]string, 30)
		for d := 0; d < 30; d++ {
			switch {
			case (d+3)%7 == 0:
				att[d] = "WO"
			case d == 10 && i%5 == 0:
				att[d] = "L"
			default:
				att[d] = "P"
			}
		}
		if i == 9 {
			for d := 0; d < 14; d++ {
				att[d] = ""
			}
		}
		mr := workforce.MonthRecord{EmployeeCode: code, LocationID: loc.ID, Period: "2026-09", RateOfWages: fmt.Sprintf("%d.00", 18000+i*250), RateBasis: "monthly", DaysPayable: "26", DaysWorked: "25", Attendance: att,
			Earnings: map[string]string{"basic": "12000.00", "da": "3000.50"}, Deductions: map[string]string{"pf": "1800.00"}, Gross: "15000.50", TotalDeduct: "1800.00", NetPaid: "13200.50", PaymentDate: "2026-10-07", Remarks: ""}
		if i%4 == 0 {
			mr.OTHours = fmt.Sprintf("%d.5", 2+i%3)
			mr.Earnings["ot_wages"] = fmt.Sprintf("%d.75", 1200+i*10)
		} else if i%4 == 1 {
			mr.OTHours = "0"
		} // else OT hours not supplied
		if i == 2 || i == 11 || i == 20 {
			mr.Fines = []workforce.Event{{Date: "2026-09-12", Amount: "150.00", Particulars: "Late reporting after warning (synthetic)"}}
		}
		if i == 2 {
			mr.Fines = append(mr.Fines, workforce.Event{Date: "2026-09-21", Amount: "75.25", Particulars: "Damage to safety gloves (synthetic)"})
		}
		months = append(months, mr)
	}
	return workforce.RenderRequest{Entry: entry, Org: workforce.Org{ID: "org-demo", Name: "Karma Demo Manufacturing Pvt Ltd (SYNTHETIC)"}, Location: loc, Period: "2026-09", Employees: emps, Months: months,
		Watermark: true, Status: "Prepared from client data · not legally certified", PreparedAt: time.Date(2026, 10, 18, 9, 30, 0, 0, time.UTC)}
}
