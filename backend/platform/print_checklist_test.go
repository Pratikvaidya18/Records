package platform

import (
	"strings"
	"testing"

	"interim-registers/workforce"
)

// Team gaps items 5, 8 and 9 (9 Dec 2026): the bundle's pre-print checklist
// says why a cell prints blank. Every line is advisory.
func TestBundleChecklistBlankColumnsLINAndSignatory(t *testing.T) {
	e := newEnv(t)
	a := e.client().mustRegister("checklist@example.com")
	org := a.org
	a.do("GET", "/entities", nil) // creates the default entity
	ents, err := e.srv.repo.ListEntities(org)
	if err != nil || len(ents) == 0 {
		t.Fatalf("entities %v %v", ents, err)
	}
	loc := workforce.Location{ID: "loc_chk", OrgID: org, Name: "Synthetic Checklist Site", State: "Karnataka", City: "Bengaluru", EntityID: ents[0].ID}
	if err := e.srv.repo.PutLocation(loc); err != nil {
		t.Fatal(err)
	}
	ds := workforce.Dataset{ID: "ds_chk", OrgID: org,
		Employees: []workforce.Employee{{Code: "E1", Name: "Asha Synthetic", LocationID: loc.ID}},
		Months:    []workforce.MonthRecord{{EmployeeCode: "E1", LocationID: loc.ID, Period: "2026-11"}}}
	if err := e.srv.repo.PutDataset(ds); err != nil {
		t.Fatal(err)
	}
	entry := workforce.FormatEntry{ID: "t-checklist", ActCode: "code_wages", State: "Karnataka", FormCode: "Form XIII", Title: "Register of workmen", Regime: "pre_code",
		Columns:      []workforce.Column{{Key: "c01", Label: "Name", Binding: "emp.name"}, {Key: "c02", Label: "Date of\nbirth", Binding: "emp.dob"}},
		HeaderFields: []workforce.HeaderField{{Label: "LIN", Binding: "loc.registrations.lin"}},
		FooterLines:  []string{"Signature of Employer"}}
	e.srv.lib = fakeLib{entries: append(newFakeLib().entries, entry)}
	e.srv.gov.ready = false // read the base library directly (no publications in this test)
	b := Bundle{ID: "bnd_chk", OrgID: org, Request: workforce.BundleRequest{DatasetID: ds.ID},
		Items: []BundleItem{{N: 1, FormatID: entry.ID, LocationID: loc.ID, Period: "2026-11", Status: "done", MissingByBinding: map[string]int{"emp.dob": 1}}}}
	got := e.srv.bundleChecklist(nil, b)
	msgs := map[string]string{}
	for _, c := range got {
		if c.Severity != "advisory" {
			t.Fatalf("non-advisory line %+v", c)
		}
		msgs[c.Code] = c.Message
	}
	if msgs["not_in_upload"] != `Date of birth: not in your upload. Add column "dob" on the Employees sheet to fill it.` {
		t.Fatalf("not-in-upload line %q (all %+v)", msgs["not_in_upload"], got)
	}
	if msgs["lin_blank"] != "LIN is blank for Synthetic Checklist Site. Registers that ask for it print the field empty." {
		t.Fatalf("LIN line %q", msgs["lin_blank"])
	}
	if msgs["signatory_blank"] != "Signatory name and designation are blank: the signature box prints empty." {
		t.Fatalf("signatory line %q", msgs["signatory_blank"])
	}
	// supplied facts clear the lines
	ds.Employees[0].DOB = "1994-09-18"
	_ = e.srv.repo.PutDataset(ds)
	loc.Registrations = map[string]string{"lin": "LIN-KA-0001"}
	_ = e.srv.repo.PutLocation(loc)
	ent := ents[0]
	ent.SignatoryName, ent.SignatoryDesig = "Asha Rao", "HR Manager"
	prev := ent.Version
	ent.Version++
	if err := e.srv.repo.PutEntity(ent, EntityChange{ID: newID("chg_"), OrgID: org, EntityID: ent.ID, Version: ent.Version, Action: "updated"}, prev); err != nil {
		t.Fatal(err)
	}
	for _, c := range e.srv.bundleChecklist(nil, b) {
		t.Errorf("line left after the facts were supplied: %+v", c)
	}
	if !strings.Contains(printBlankNote, "Nothing was assumed") {
		t.Fatal("print note")
	}
}
