package platform

import (
	"testing"

	"interim-registers/workforce"
)

func TestMonthsForRegisterUsesTheRowsForThatPlace(t *testing.T) {
	ds := workforce.Dataset{Months: []workforce.MonthRecord{
		{EmployeeCode: "E1", LocationID: "Mumbai HO", Period: "2026-09", Gross: "100.00"},
		{EmployeeCode: "E2", LocationID: "loc_delhi", Period: "2026-09", Gross: "50.00"},
	}}
	months, _ := monthsForRegister(ds, workforce.Location{ID: "loc_mum", Name: "Mumbai HO"}, "2026-09")
	if len(months) != 1 || months[0].EmployeeCode != "E1" || months[0].Gross != "100.00" {
		t.Fatalf("mumbai rows = %+v", months)
	}
	none, _ := monthsForRegister(ds, workforce.Location{ID: "loc_pune", Name: "Pune"}, "2026-09")
	if len(none) != 0 {
		t.Fatalf("pune should not receive another city's wages: %+v", none)
	}
}
