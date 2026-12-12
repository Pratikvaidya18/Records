package platform

import (
	"fmt"
	"strings"
	"testing"

	"interim-registers/workforce"
)

// twoClientOrg registers a firm with two clients (entities), each with an
// establishment, and a dataset in which both clients have employee "001".
func twoClientOrg(t *testing.T, e *testEnv, email string) (c *client, org, locA, locB, ds string) {
	t.Helper()
	c = e.client().mustRegister(email)
	u, err := e.srv.repo.UserByEmail(email)
	if err != nil {
		t.Fatal(err)
	}
	org = u.OrgID
	def := orgTestItems(t, c.do("GET", "/entities", nil))[0]["id"].(string)
	two := orgMustStatus(t, c.do("POST", "/entities", map[string]any{"name": "Second Client Pvt Ltd", "code": "CL2"}), 201, "create client")["id"].(string)
	locA, locB, ds = "loc-cl1-"+org, "loc-cl2-"+org, "ds-two-clients-"+org
	for _, l := range []workforce.Location{
		{ID: locA, OrgID: org, EntityID: def, Name: "Client One Works", State: "Karnataka", City: "Bengaluru", PIN: "560001", EstablishmentTypes: []string{"factory"}, Address: "Site 1"},
		{ID: locB, OrgID: org, EntityID: two, Name: "Client Two Works", State: "Karnataka", City: "Mysuru", PIN: "570001", EstablishmentTypes: []string{"factory"}, Address: "Site 2"},
	} {
		if err := e.srv.repo.PutLocation(l); err != nil {
			t.Fatal(err)
		}
	}
	month := func(loc string) workforce.MonthRecord {
		return workforce.MonthRecord{EmployeeCode: "001", LocationID: loc, Period: "2026-09", DaysWorked: "26", DaysPayable: "30",
			RateOfWages: "600.00", Gross: "15600.00", TotalDeduct: "0.00", NetPaid: "15600.00"}
	}
	if err := e.srv.repo.PutDataset(workforce.Dataset{ID: ds, OrgID: org, Name: "September", Origin: "upload", Periods: []string{"2026-09"},
		Employees: []workforce.Employee{
			{Code: "001", Name: "Asha Kulkarni", LocationID: locA, DOJ: "2024-04-01", Gender: "F", Designation: "Fitter"},
			{Code: "001", Name: "Bilal Shaikh", LocationID: locB, DOJ: "2023-01-10", Gender: "M", Designation: "Welder"},
		},
		Months: []workforce.MonthRecord{month(locA), month(locB)},
	}); err != nil {
		t.Fatal(err)
	}
	return c, org, locA, locB, ds
}

// Employee code "001" belongs to a different person at each client: each
// client's register prints its own person and never the other client's.
func TestTwoClientsEmployee001PrintOwnPerson(t *testing.T) {
	e := newGovEnv(t)
	c, _, locA, locB, ds := twoClientOrg(t, e, "two-clients@example.com")
	c.openDownloads() // item 3: this test is not about the approval gate (default on since 11 Dec 2026)
	const format = "karma-lc-central-code-wages-i-employee-register"
	for _, tc := range []struct{ loc, want, not string }{{locA, "Asha Kulkarni", "Bilal Shaikh"}, {locB, "Bilal Shaikh", "Asha Kulkarni"}} {
		r := c.do("POST", "/bundles", map[string]any{"dataset_id": ds, "period_from": "2026-09", "period_to": "2026-09",
			"format_ids": []string{format}, "location_ids": []string{tc.loc}})
		if r.Status/100 != 2 {
			t.Fatalf("bundle %s: %d %s", tc.loc, r.Status, r.Body)
		}
		b := c.waitBundle(r.json(t)["id"].(string))
		items := b["items"].([]any)
		if b["failed"].(float64) != 0 || len(items) != 1 {
			t.Fatalf("bundle %s: %s", tc.loc, govJSON(b))
		}
		it := items[0].(map[string]any)
		pdf := c.do("GET", fmt.Sprintf("/bundles/%s/items/%d.pdf", b["id"], int(it["n"].(float64))), nil)
		if pdf.Status != 200 {
			t.Fatalf("pdf %s: %d", tc.loc, pdf.Status)
		}
		h := strings.Join(strings.Fields(string(pdf.Body)), " ")
		if !strings.Contains(h, tc.want) || strings.Contains(h, tc.not) {
			t.Errorf("register of %s: want %q only (has %q: %v, has %q: %v)", tc.loc, tc.want, tc.want, strings.Contains(h, tc.want), tc.not, strings.Contains(h, tc.not))
		}
	}
}

// The employee selection itself: a client's pay row "001" picks that
// client's employee, and filterDataset (validations, returns, facts) keeps
// each pay row with its own client's person.
func TestEmployeeSelectionStaysWithinClient(t *testing.T) {
	e := newGovEnv(t)
	_, org, locA, locB, dsID := twoClientOrg(t, e, "two-clients-sel@example.com")
	ds, err := e.srv.repo.Dataset(org, dsID)
	if err != nil {
		t.Fatal(err)
	}
	all, err := e.srv.repo.ListLocations(org)
	if err != nil {
		t.Fatal(err)
	}
	var la, lb workforce.Location
	for _, l := range all {
		switch l.ID {
		case locA:
			la = l
		case locB:
			lb = l
		}
	}
	monthsAt := func(loc string) (out []workforce.MonthRecord) {
		for _, m := range ds.Months {
			if m.LocationID == loc {
				out = append(out, m)
			}
		}
		return out
	}
	for _, tc := range []struct {
		loc  workforce.Location
		want string
	}{{la, "Asha Kulkarni"}, {lb, "Bilal Shaikh"}} {
		got := registerEmployees(ds, all, tc.loc, monthsAt(tc.loc.ID), nil)
		if len(got) != 1 || got[0].Name != tc.want {
			t.Errorf("%s: employees %+v, want only %s", tc.loc.Name, got, tc.want)
		}
		sub := filterDataset(ds, []workforce.Location{tc.loc}, nil)
		if len(sub.Employees) != 1 || sub.Employees[0].Name != tc.want {
			t.Errorf("%s: filterDataset employees %+v", tc.loc.Name, sub.Employees)
		}
		if codes := payCodesWithoutEmployee(monthsAt(tc.loc.ID), registerEmployees(ds, all, tc.loc, monthsAt(tc.loc.ID), nil)); len(codes) != 0 {
			t.Errorf("%s: pay rows without employee %v", tc.loc.Name, codes)
		}
	}
	// A pay row at client B whose code exists only at client A matches no one.
	only := ds
	only.Employees = []workforce.Employee{ds.Employees[0]} // Asha, client one
	if got := registerEmployees(only, all, lb, monthsAt(locB), nil); len(got) != 0 {
		t.Errorf("client two's 001 matched client one's employee: %+v", got)
	}
	if codes := payCodesWithoutEmployee(monthsAt(locB), registerEmployees(only, all, lb, monthsAt(locB), nil)); len(codes) != 1 {
		t.Errorf("client two's 001 should be reported as a pay row without an employee, got %v", codes)
	}
}

// One upload may carry two clients' employee "001"; a repeated code within
// one client is still refused.
func TestUploadAllowsSameCodeAtTwoClients(t *testing.T) {
	existing := []workforce.Location{
		{ID: "la", Name: "Client One Works", EntityID: "ent-1"},
		{ID: "lb", Name: "Client Two Works", EntityID: "ent-2"},
		{ID: "la2", Name: "Client One Depot", EntityID: "ent-1"},
	}
	monthly := func(rows ...[]string) rawSheet {
		return rawOf("Monthly", append([][]string{{"employee_code", "location_name", "period", "gross", "total_deductions", "net_paid"}}, rows...)...)
	}
	raw := map[string]rawSheet{
		"Employees": rawOf("Employees", []string{"employee_code", "name", "location_name"},
			[]string{"001", "Asha Kulkarni", "Client One Works"}, []string{"001", "Bilal Shaikh", "Client Two Works"}),
		"Monthly": monthly([]string{"001", "Client One Works", "2026-09", "1000.00", "0.00", "1000.00"},
			[]string{"001", "Client Two Works", "2026-09", "900.00", "0.00", "900.00"}),
	}
	pu, errs := parseUploadFor(raw, existing, "ent-1", "test", false)
	if len(errs) != 0 || len(pu.employees) != 2 || len(pu.months) != 2 {
		t.Fatalf("two clients' 001: errs %v employees %d months %d", errs, len(pu.employees), len(pu.months))
	}
	raw["Employees"] = rawOf("Employees", []string{"employee_code", "name", "location_name"},
		[]string{"001", "Asha Kulkarni", "Client One Works"}, []string{"001", "Someone Else", "Client One Depot"})
	raw["Monthly"] = monthly([]string{"001", "Client One Works", "2026-09", "1000.00", "0.00", "1000.00"})
	if _, errs := parseUploadFor(raw, existing, "ent-1", "test", false); len(errs) != 1 || !strings.Contains(errs[0].Message, "duplicate employee code for this client") {
		t.Fatalf("same client's repeated 001: %v", errs)
	}
	// A pay row at client two for a code only client one has is refused.
	raw["Employees"] = rawOf("Employees", []string{"employee_code", "name", "location_name"}, []string{"001", "Asha Kulkarni", "Client One Works"})
	raw["Monthly"] = monthly([]string{"001", "Client Two Works", "2026-09", "900.00", "0.00", "900.00"})
	if _, errs := parseUploadFor(raw, existing, "ent-1", "test", false); len(errs) != 1 || !strings.Contains(errs[0].Message, "not in the Employees sheet") {
		t.Fatalf("cross-client pay row: %v", errs)
	}
}
