package platform

import (
	"encoding/json"
	"strings"
	"testing"

	"interim-registers/workforce"
)

// legacyBook is a workbook laid out like the first input template: five
// sheets and none of the columns added for binding coverage.
func legacyBook(extraEmp map[string]string, extraSheets ...xlsxSheet) []xlsxSheet {
	empH := []string{"employee_code", "name", "location_name", "gender", "doj"}
	empV := []string{"L001", "Legacy Synthetic", "Legacy office", "F", "2024-04-01"}
	for k, v := range extraEmp {
		empH, empV = append(empH, k), append(empV, v)
	}
	sheets := []xlsxSheet{
		{Name: "Locations", Rows: [][]string{{"location_name", "state", "city", "establishment_types"}, {"Legacy office", "Karnataka", "Bengaluru", "shop"}}},
		{Name: "Employees", Rows: [][]string{empH, empV}},
		{Name: "Monthly", Rows: [][]string{{"employee_code", "location_name", "period", "gross", "total_deductions", "net_paid", "earn_basic"},
			{"L001", "Legacy office", "2026-08", "20000.00", "0.00", "20000.00", "20000.00"}}},
		{Name: "Attendance", Rows: [][]string{{"employee_code", "location_name", "period", "d1"}, {"L001", "Legacy office", "2026-08", "P"}}},
		{Name: "Events", Rows: [][]string{{"employee_code", "location_name", "period", "type", "date", "amount"}, {"L001", "Legacy office", "2026-08", "fine", "2026-08-05", "50.00"}}},
	}
	return append(sheets, extraSheets...)
}

func TestLegacyTemplateStillUploads(t *testing.T) {
	e := newEnv(t)
	c := e.client().mustRegister("legacy@example.com")
	wb, err := writeXLSX(legacyBook(nil))
	if err != nil {
		t.Fatal(err)
	}
	up := c.upload("legacy.xlsx", wb)
	if up.Status != 201 {
		t.Fatalf("legacy upload %d %s", up.Status, up.Body)
	}
	var ds workforce.Dataset
	json.Unmarshal(c.do("GET", "/datasets/"+up.json(t)["id"].(string), nil).Body, &ds)
	m := ds.Months[0]
	if len(ds.Employees) != 1 || ds.Employees[0].NatureOfWork != "" || m.OTRate != "" || m.Maternity != nil || len(m.Accidents) != 0 || len(m.Fines) != 1 || m.Fines[0].HeardBy != "" {
		t.Fatalf("legacy facts %+v %+v", ds.Employees, m)
	}
}

func TestNewCanonicalColumnsAndSheetsUpload(t *testing.T) {
	e := newEnv(t)
	c := e.client().mustRegister("canon@example.com")
	acc := xlsxSheet{Name: "Accidents", Rows: [][]string{
		{"employee_code", "location_name", "period", "date", "time", "cause", "witnesses"},
		{"L001", "Legacy office", "2026-08", "2026-08-12", "10:45", "Slip (synthetic)", ""}}}
	mat := xlsxSheet{Name: "Maternity", Rows: [][]string{
		{"employee_code", "location_name", "period", "notice_date", "advance_date", "advance_amount", "nominee"},
		{"L001", "Legacy office", "2026-08", "2026-08-10", "2026-08-31", "38080.1", "Synthetic Nominee"}}}
	book := legacyBook(map[string]string{"nature_of_work": "Files records", "aadhaar_masked": "XXXX XXXX 1234", "termination_reason": ""}, acc, mat)
	book[2].Rows[0] = append(book[2].Rows[0], "ot_rate", "leave_closing", "earn_washing_allowance")
	book[2].Rows[1] = append(book[2].Rows[1], "144.23", "6.50", "")
	book[4].Rows[0] = append(book[4].Rows[0], "heard_by", "realised_on")
	book[4].Rows[1] = append(book[4].Rows[1], "Synthetic Manager", "2026-09-07")
	wb, err := writeXLSX(book)
	if err != nil {
		t.Fatal(err)
	}
	up := c.upload("canon.xlsx", wb)
	if up.Status != 201 {
		t.Fatalf("upload %d %s", up.Status, up.Body)
	}
	var ds workforce.Dataset
	json.Unmarshal(c.do("GET", "/datasets/"+up.json(t)["id"].(string), nil).Body, &ds)
	emp, m := ds.Employees[0], ds.Months[0]
	if emp.NatureOfWork != "Files records" || emp.AadhaarMasked != "XXXX XXXX 1234" || emp.TerminationReason != "" {
		t.Fatalf("employee %+v", emp)
	}
	if m.OTRate != "144.23" || m.LeaveClosing != "6.5" || m.Earnings["washing_allowance"] != "" {
		t.Fatalf("month %+v", m)
	}
	if _, ok := m.Earnings["washing_allowance"]; ok {
		t.Fatal("blank earning became a value")
	}
	if m.Fines[0].HeardBy != "Synthetic Manager" || m.Fines[0].RealisedOn != "2026-09-07" {
		t.Fatalf("fine %+v", m.Fines[0])
	}
	if len(m.Accidents) != 1 || m.Accidents[0].Time != "10:45" || m.Accidents[0].Cause != "Slip (synthetic)" || m.Accidents[0].Witnesses != "" {
		t.Fatalf("accidents %+v", m.Accidents)
	}
	if m.Maternity == nil || m.Maternity.AdvanceAmount != "38080.10" || m.Maternity.Nominee != "Synthetic Nominee" || m.Maternity.ChildBirthDate != "" {
		t.Fatalf("maternity %+v", m.Maternity)
	}
}

func TestUnmaskedIdentifiersRejected(t *testing.T) {
	e := newEnv(t)
	c := e.client().mustRegister("mask@example.com")
	for col, v := range map[string]string{"aadhaar_masked": "1234 5678 9012", "bank_account_masked": "001234567890"} {
		wb, err := writeXLSX(legacyBook(map[string]string{col: v}))
		if err != nil {
			t.Fatal(err)
		}
		r := c.upload("unmasked.xlsx", wb)
		if r.Status != 422 || !strings.Contains(string(r.Body), `"column":"`+col+`"`) || !strings.Contains(string(r.Body), "masked") {
			t.Fatalf("%s unmasked: %d %s", col, r.Status, r.Body)
		}
	}
	// a duplicate maternity row is rejected; a bad accident time is an
	// intake note (the time is not structural) and does not reject the file
	acc := xlsxSheet{Name: "Accidents", Rows: [][]string{{"employee_code", "location_name", "period", "date", "time"}, {"L001", "Legacy office", "2026-08", "2026-08-12", "25:00"}}}
	mat := xlsxSheet{Name: "Maternity", Rows: [][]string{{"employee_code", "location_name", "period", "nominee"},
		{"L001", "Legacy office", "2026-08", "A"}, {"L001", "Legacy office", "2026-08", "B"}}}
	wb, _ := writeXLSX(legacyBook(nil, acc, mat))
	r := c.upload("bad.xlsx", wb)
	body := string(r.Body)
	if r.Status != 422 || strings.Contains(body, "HH:MM") || !strings.Contains(body, "duplicate maternity row") {
		t.Fatalf("bad accident/maternity %d %s", r.Status, body)
	}
	wb, _ = writeXLSX(legacyBook(nil, acc))
	r = c.upload("badtime.xlsx", wb)
	if body := string(r.Body); r.Status != 201 || !strings.Contains(body, "HH:MM") || !strings.Contains(body, "intake_notes") {
		t.Fatalf("bad accident time %d %s", r.Status, body)
	}
}
