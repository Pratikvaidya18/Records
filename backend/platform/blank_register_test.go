package platform

import (
	"testing"

	"interim-registers/workforce"
)

func TestSinglePlaceFilePrintsOnChosenEstablishment(t *testing.T) {
	ds := workforce.Dataset{
		Months: []workforce.MonthRecord{
			{EmployeeCode: "E1", LocationID: "Mumbai HO", Period: "2026-08", Gross: "20000"},
			{EmployeeCode: "E2", LocationID: "Mumbai HO", Period: "2026-08", Gross: "18000"},
		},
	}
	loc := workforce.Location{ID: "loc_1", Name: "Packfora Mumbai"}
	months, _ := monthsForRegister(ds, loc, "2026-08")
	if len(months) != 2 {
		t.Fatalf("blank register: got %d rows, want 2", len(months))
	}
	if months[0].LocationID != "loc_1" {
		t.Fatalf("rows not attached to the establishment: %s", months[0].LocationID)
	}
}
