package platform

import (
	"testing"

	"interim-registers/workforce"
)

func TestOmitTraineesFromEmploymentRegister(t *testing.T) {
	entry := workforce.FormatEntry{Kind: "register", Title: "Register of employees", FormCode: "Form A"}
	emps := []workforce.Employee{
		{Code: "E1", Name: "Asha", Designation: "Fitter"},
		{Code: "E2", Name: "Beena", Designation: "NAPS apprentice"},
		{Code: "E3", Name: "Chitra", Department: "Intern"},
	}
	months := []workforce.MonthRecord{{EmployeeCode: "E1"}, {EmployeeCode: "E2"}, {EmployeeCode: "E3"}}
	gotE, gotM, _, n := omitTrainees(entry, emps, months, nil)
	if n != 2 || len(gotE) != 1 || gotE[0].Code != "E1" || len(gotM) != 1 {
		t.Fatalf("n=%d emps=%d months=%d", n, len(gotE), len(gotM))
	}
	apprenticeForm := workforce.FormatEntry{Kind: "register", Title: "Register of apprentices", Act: "Apprentices Act, 1961"}
	_, _, _, n = omitTrainees(apprenticeForm, emps, months, nil)
	if n != 0 {
		t.Fatalf("apprentice register should keep everyone, omitted %d", n)
	}
}
