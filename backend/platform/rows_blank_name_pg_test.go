package platform

import (
	"os"
	"strconv"
	"testing"
	"time"

	"interim-registers/workforce"
)

// A worker saved without a name reads back with a blank name (flagged by
// INTE-002), not with the employee code that fills the non-null column.
func TestDatasetBlankNameIsNotTheCode(t *testing.T) {
	dsn := os.Getenv("RECORDS_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("RECORDS_TEST_DATABASE_URL is not set")
	}
	n := strconv.FormatInt(time.Now().UnixNano(), 10)
	org := "org-noname-" + n
	when := time.Date(2026, 12, 9, 9, 0, 0, 0, time.UTC)
	fs, err := OpenFileStoreDSN(t.TempDir(), func() time.Time { return when }, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer fs.postgres().Close()
	if err := fs.CreateAccount(
		User{ID: "usr-" + n, OrgID: org, Name: "Ada", Email: "noname-" + n + "@example.com", PasswordHash: "hash", Role: "company_admin", CreatedAt: when},
		workforce.Org{ID: org, Name: "No Name Co", Kind: "company", CreatedAt: when},
		Subscription{OrgID: org, Status: "trial", TrialTier: "basic", BundleLimit: 3, CreatedAt: when},
	); err != nil {
		t.Fatal(err)
	}
	if err := fs.PutLocation(workforce.Location{ID: "loc-nn", OrgID: org, Name: "Vatva", State: "Gujarat", City: "Ahmedabad", EstablishmentTypes: []string{"factory"}}); err != nil {
		t.Fatal(err)
	}
	if err := fs.PutDataset(workforce.Dataset{
		ID: "ds-nn", OrgID: org, Name: "November", Origin: "upload", Periods: []string{"2026-11"}, CreatedAt: when,
		Employees: []workforce.Employee{{Code: "FFG001", LocationID: "loc-nn"}, {Code: "FFG002", Name: "Govind Patel", LocationID: "loc-nn"}},
		Months:    []workforce.MonthRecord{{EmployeeCode: "FFG001", LocationID: "loc-nn", Period: "2026-11", DaysWorked: "26"}},
	}); err != nil {
		t.Fatal(err)
	}
	fs.mu.Lock()
	fs.st.Datasets = map[string]workforce.Dataset{}
	fs.mu.Unlock()
	ds, err := fs.Dataset(org, "ds-nn")
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]string{}
	for _, e := range ds.Employees {
		got[e.Code] = e.Name
	}
	if got["FFG001"] != "" || got["FFG002"] != "Govind Patel" {
		t.Fatalf("names read back %v (a missing name must stay blank, not become the code)", got)
	}
}
