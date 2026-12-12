package workforce

import "testing"

func TestTraineeKind(t *testing.T) {
	cases := []struct {
		e    Employee
		want string
	}{
		{Employee{Designation: "Fitter"}, ""},
		{Employee{Designation: "Graduate Apprentice"}, "Apprentice"},
		{Employee{Department: "Interns"}, "Intern"},
		{Employee{Department: "NAPS"}, "NAPS"},
		{Employee{Designation: "NATS trainee"}, "NATS"},
		{Employee{Nature: "apprentice"}, "Apprentice"},
		{Employee{Department: "International sales"}, ""},
		{Employee{Designation: "Internal auditor"}, ""},
	}
	for _, c := range cases {
		if got := TraineeKind(c.e); got != c.want {
			t.Errorf("%+v: got %q want %q", c.e, got, c.want)
		}
	}
}
