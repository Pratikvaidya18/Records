// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

import (
	"net/http"
	"strings"
	"testing"
)

// G-01: POST /entities/{id}/locations/upload refuses (422 invalid_upload,
// nothing saved) a Weekly Off value it cannot read and any bad row on the
// Weekly offs sheet. A valid sheet still uploads.
func TestLocationsUploadValidatesWeeklyOffs(t *testing.T) {
	e := newEnv(t)
	a := e.client().mustRegister("loc-wo-valid@example.com")
	id := orgTestItems(t, a.do("GET", "/entities", nil))[0]["id"].(string)
	path := "/entities/" + id + "/locations/upload"
	locRow := func(wo string) []string {
		return []string{"GFIX-1", "Synthetic G-01 office", "Synthetic address: 1 Demo Road", "411001", "Maharashtra", "Pune", "Pune", "office", "se", "2026-04-01", "", "10-19", wo, ""}
	}
	book := func(wo string, weekly ...[]string) []byte {
		b, err := writeXLSX([]xlsxSheet{
			{Name: "Locations", Rows: [][]string{locationTemplateCols, locRow(wo)}},
			{Name: "Weekly offs", Rows: append([][]string{{"Applies to", "Location Code", "Department", "Employee Category", "Weekly Off", "Weekly Off Day"}}, weekly...)}})
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	cases := []struct {
		name, want string
		file       []byte
	}{
		{"bogus Weekly Off on the Locations sheet", "not a weekly-off pattern", book("bogus-pattern")},
		{"bad pattern on the Weekly offs sheet", "Weekly offs row 2, Weekly Off", book("5-day", []string{"department", "GFIX-1", "Finance", "", "not-a-pattern", ""})},
		{"unknown location on the Weekly offs sheet", "NOPE-999", book("5-day", []string{"location", "NOPE-999", "", "", "5-day", ""})},
		{"bad Applies to", "galaxy", book("5-day", []string{"galaxy", "GFIX-1", "Finance", "", "5-day", ""})},
		{"department rule without a Department", "Department is required", book("5-day", []string{"department", "GFIX-1", "", "", "5-day", ""})},
		{"category rule without an Employee Category", "Employee Category is required", book("5-day", []string{"category", "GFIX-1", "", "", "5-day", ""})},
	}
	for _, c := range cases {
		r := a.uploadTo(path, c.file)
		if r.Status != http.StatusUnprocessableEntity || !strings.Contains(string(r.Body), "invalid_upload") || !strings.Contains(string(r.Body), c.want) {
			t.Errorf("%s: %d %s", c.name, r.Status, r.Body)
		}
	}
	if n := len(a.do("GET", "/locations", nil).json(t)["locations"].([]any)); n != 0 {
		t.Fatalf("a refused file saved %d location(s)", n)
	}
	// a weekly-off row with no pattern, a non-weekday and a staggered row without a day are refused too
	for name, row := range map[string][]string{
		"no pattern":        {"location", "GFIX-1", "", "", "", ""},
		"bad weekday":       {"location", "GFIX-1", "", "", "staggered", "Funday"},
		"staggered, no day": {"location", "GFIX-1", "", "", "staggered", ""},
		"location, no code": {"location", "", "", "", "5-day", ""},
	} {
		if r := a.uploadTo(path, book("5-day", row)); r.Status != http.StatusUnprocessableEntity {
			t.Errorf("%s: %d %s", name, r.Status, r.Body)
		}
	}

	// valid: every rule type, a blank row, and the code named on the Weekly offs sheet in any case
	good := book("5-day",
		[]string{"company", "", "", "", "6-day", ""},
		[]string{"location", "gfix-1", "", "", "5-day", ""},
		[]string{"department", "GFIX-1", "Finance", "", "2nd-4th-sat", ""},
		[]string{"category", "GFIX-1", "", "Housekeeping", "6-day", ""},
		[]string{"location", "GFIX-1", "", "", "staggered", "Wednesday"},
		[]string{"", "", "", "", "", ""})
	if r := a.uploadTo(path, good); r.Status != http.StatusCreated {
		t.Fatalf("valid sheets %d %s", r.Status, r.Body)
	}
	// a blank Weekly Off on the Locations sheet and a header-only Weekly offs sheet are fine
	if r := a.uploadTo(path, book("")); r.Status != http.StatusOK && r.Status != http.StatusCreated {
		t.Fatalf("blank Weekly Off %d %s", r.Status, r.Body)
	}
	// a Weekly offs rule may name a location the client already has, even if it is not in this file
	other, _ := writeXLSX([]xlsxSheet{
		{Name: "Locations", Rows: [][]string{locationTemplateCols,
			{"GFIX-2", "Synthetic G-01 branch", "Synthetic address: 2 Demo Road", "411001", "Maharashtra", "Pune", "Pune", "office", "se", "2026-04-01", "", "10-19", "5-day", ""}}},
		{Name: "Weekly offs", Rows: [][]string{{"Applies to", "Location Code", "Department", "Employee Category", "Weekly Off", "Weekly Off Day"},
			{"location", "GFIX-1", "", "", "6-day", ""}}}})
	if r := a.uploadTo(path, other); r.Status != http.StatusCreated {
		t.Fatalf("rule for an existing location %d %s", r.Status, r.Body)
	}
}
