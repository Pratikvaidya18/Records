package compliance

import (
	"strings"
	"testing"

	"interim-registers/workforce"
)

// TestID008NamesEveryCode: a same-name pair is one finding that names both
// codes, and a full match (name, DOB, father) is not reported twice.
func TestID008NamesEveryCode(t *testing.T) {
	cases := []struct {
		name  string
		mut   func(e *workforce.Employee)
		field string
	}{
		{"same name only", func(e *workforce.Employee) { e.Name, e.DOB, e.FatherOrSpouse = "Ravi Kumar", "1995-03-03", "Someone Else" }, "emp.name"},
		{"same name, DOB and father", func(e *workforce.Employee) { e.Name, e.FatherOrSpouse = "Ravi Kumar", "Parent of Ravi Kumar" }, "emp.code"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			f := rcRBase()
			rcSetE(1, c.mut)(f)
			rep := f.run(t)
			var got []workforce.Finding
			for _, x := range rep.Findings {
				if x.RuleID == "ID-008" {
					got = append(got, x)
				}
			}
			if len(got) != 1 {
				t.Fatalf("want one ID-008 finding, got %d: %+v", len(got), got)
			}
			x := got[0]
			if x.Field != c.field || x.Observed != "E1, E2" || !strings.Contains(x.Message, "E1, E2") {
				t.Fatalf("finding does not name both codes: field %q observed %q message %q", x.Field, x.Observed, x.Message)
			}
		})
	}
}
