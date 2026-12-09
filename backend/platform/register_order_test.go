package platform

import (
	"testing"

	"interim-registers/workforce"
)

// Team finding: KA ID cards printed out of employee-code order. Registers,
// cards and slips list people by employee code, naturally ordered.
func TestRegisterEmployeesInCodeOrder(t *testing.T) {
	loc := workforce.Location{ID: "L1", Name: "Site"}
	var emps []workforce.Employee
	for _, c := range []string{"KD-10", "KD-2", "KD-001", "AB-7", "KD-3"} {
		emps = append(emps, workforce.Employee{Code: c, Name: "N " + c, LocationID: "L1"})
	}
	ds := workforce.Dataset{Employees: emps}
	got := registerEmployees(ds, []workforce.Location{loc}, loc, nil, nil)
	want := []string{"AB-7", "KD-001", "KD-2", "KD-3", "KD-10"}
	if len(got) != len(want) {
		t.Fatalf("got %d employees", len(got))
	}
	for i, e := range got {
		if e.Code != want[i] {
			t.Fatalf("order %v, want %v", codes(got), want)
		}
	}
}

func codes(es []workforce.Employee) []string {
	var out []string
	for _, e := range es {
		out = append(out, e.Code)
	}
	return out
}
