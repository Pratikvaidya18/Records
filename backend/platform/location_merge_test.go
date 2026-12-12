package platform

import (
	"testing"

	"interim-registers/workforce"
)

func TestMergedPlacesPrintOnTheEstablishment(t *testing.T) {
	ds := workforce.Dataset{Months: []workforce.MonthRecord{
		{EmployeeCode: "E1", LocationID: "loc_office", Period: "2026-09"},
		{EmployeeCode: "E2", LocationID: "loc_client", Period: "2026-09"},
		{EmployeeCode: "E3", LocationID: "Remote west", Period: "2026-09"},
		{EmployeeCode: "E4", LocationID: "loc_other", Period: "2026-09"},
	}}
	office := workforce.Location{ID: "loc_office", Name: "Bengaluru office"}
	months, _ := monthsForPlaces(ds, office, "2026-09", []string{"loc_client"}, []string{"Remote west"})
	got := map[string]bool{}
	for _, m := range months {
		got[m.EmployeeCode] = true
		if m.LocationID != "loc_office" {
			t.Fatalf("row kept a foreign location %s", m.LocationID)
		}
	}
	if !got["E1"] || !got["E2"] || !got["E3"] || got["E4"] {
		t.Fatalf("rows %v", got)
	}
}
