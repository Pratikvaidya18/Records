package compliance

import (
	"testing"

	"interim-registers/workforce"
)

func TestSameNameDifferentCodesIsAnAnomaly(t *testing.T) {
	ds := workforce.Dataset{
		Employees: []workforce.Employee{
			{Code: "E1", Name: "Priya Sharma"},
			{Code: "E2", Name: "priya  sharma"},
			{Code: "E3", Name: "Rohan Deshmukh"},
		},
	}
	rep := MustNew().Validate(ds, nil, nil, workforce.TierBasic)
	var n int
	for _, f := range rep.Findings {
		if f.Check == "ID-NAME" {
			n++
		}
	}
	if n != 2 {
		t.Fatalf("same name should flag both codes, got %d findings", n)
	}
}
