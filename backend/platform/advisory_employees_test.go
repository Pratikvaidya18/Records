package platform

import (
	"reflect"
	"testing"

	"interim-registers/workforce"
)

// TestFindingEmployeesListsTheWholeDuplicateGroup: the advisory lists every
// code of an ID-008 group, not only the first.
func TestFindingEmployeesListsTheWholeDuplicateGroup(t *testing.T) {
	cases := []struct {
		f    workforce.Finding
		want []string
	}{
		{workforce.Finding{Check: "ID-008", Employee: "HW007", Observed: "HW007, HW008"}, []string{"HW007", "HW008"}},
		{workforce.Finding{Check: "ID-008", Employee: "HW004", Observed: "HW004, HW005, HW010"}, []string{"HW004", "HW005", "HW010"}},
		{workforce.Finding{Check: "DQ-015", Employee: "HW006", Observed: "z+"}, []string{"HW006"}},
		{workforce.Finding{Check: "INTE-011", Employee: "HW003", Observed: "10020030ABC"}, []string{"HW003"}},
		{workforce.Finding{Check: "COMP-036"}, nil},
	}
	for _, c := range cases {
		if got := findingEmployees(c.f); !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s %q: got %v want %v", c.f.Check, c.f.Observed, got, c.want)
		}
	}
}
