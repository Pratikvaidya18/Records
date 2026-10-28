package platform

import (
	"os"
	"strconv"
	"testing"
	"time"

	"interim-registers/workforce"
)

func TestScreensReadCompaniesFromPostgres(t *testing.T) {
	dsn := os.Getenv("RECORDS_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("RECORDS_TEST_DATABASE_URL is not set")
	}
	n := strconv.FormatInt(time.Now().UnixNano(), 10)
	orgA := "org-a-" + n
	orgB := "org-b-" + n
	dir := t.TempDir()
	fs, err := OpenFileStoreDSN(dir, func() time.Time { return time.Date(2026, 10, 28, 9, 0, 0, 0, time.UTC) }, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer fs.postgres().Close()
	when := time.Date(2026, 10, 28, 9, 0, 0, 0, time.UTC)
	if err := fs.CreateAccount(
		User{ID: "usr-a-" + n, OrgID: orgA, Name: "Ada", Email: "ada-" + n + "@example.com", PasswordHash: "hash-a", Role: "company_admin", CreatedAt: when},
		workforce.Org{ID: orgA, Name: "North Plant Co", Kind: "company", PAN: "ABCDE1234F", CreatedAt: when},
		Subscription{OrgID: orgA, Status: "trial", TrialTier: "basic", BundleLimit: 3, BundlesUsed: 1, CreatedAt: when},
	); err != nil {
		t.Fatal(err)
	}
	if err := fs.PutLocation(workforce.Location{ID: "loc-a", OrgID: orgA, Name: "Chennai Works", State: "Tamil Nadu", City: "Chennai", PIN: "600001", EstablishmentTypes: []string{"factory"}, Address: "Site 1"}); err != nil {
		t.Fatal(err)
	}
	if err := fs.PutDataset(workforce.Dataset{
		ID: "ds-a", OrgID: orgA, Name: "September", Origin: "upload", Periods: []string{"2026-09"}, CreatedAt: when,
		Employees: []workforce.Employee{{Code: "E1", Name: "Meera", LocationID: "loc-a"}},
		Months:    []workforce.MonthRecord{{EmployeeCode: "E1", LocationID: "loc-a", Period: "2026-09", DaysWorked: "26"}},
	}); err != nil {
		t.Fatal(err)
	}
	exp := when.Add(8 * time.Hour)
	if err := fs.PutSession(Session{Hash: "sess-" + n, UserID: "usr-a-" + n, OrgID: orgA, CSRF: "csrf-a", CreatedAt: when, ExpiresAt: exp, PwGen: 2}); err != nil {
		t.Fatal(err)
	}
	if err := fs.CreateAccount(
		User{ID: "usr-b-" + n, OrgID: orgB, Name: "Bea", Email: "bea-" + n + "@example.com", PasswordHash: "hash-b", Role: "company_admin", CreatedAt: when},
		workforce.Org{ID: orgB, Name: "South Shop Co", Kind: "company", CreatedAt: when},
		Subscription{OrgID: orgB, Status: "trial", TrialTier: "basic", BundleLimit: 1, CreatedAt: when},
	); err != nil {
		t.Fatal(err)
	}
	if err := fs.PutLocation(workforce.Location{ID: "loc-b", OrgID: orgB, Name: "Kochi Shop", State: "Kerala", City: "Kochi", EstablishmentTypes: []string{"shop"}}); err != nil {
		t.Fatal(err)
	}

	fs.mu.Lock()
	fs.st.Orgs = map[string]workforce.Org{}
	fs.st.Users = map[string]User{}
	fs.st.Locations = map[string]workforce.Location{}
	fs.st.Datasets = map[string]workforce.Dataset{}
	fs.st.Sessions = map[string]Session{}
	fs.st.Subscriptions = map[string]Subscription{}
	fs.mu.Unlock()

	org, err := fs.Org(orgA)
	if err != nil || org.Name != "North Plant Co" || org.PAN != "ABCDE1234F" {
		t.Fatalf("org %+v %v", org, err)
	}
	locs, err := fs.ListLocations(orgA)
	if err != nil || len(locs) != 1 || locs[0].Name != "Chennai Works" || locs[0].PIN != "600001" || len(locs[0].EstablishmentTypes) != 1 || locs[0].EstablishmentTypes[0] != "factory" {
		t.Fatalf("locations %+v %v", locs, err)
	}
	other, err := fs.ListLocations(orgB)
	if err != nil || len(other) != 1 || other[0].Name != "Kochi Shop" {
		t.Fatalf("other tenant %+v %v", other, err)
	}
	ds, err := fs.Dataset(orgA, "ds-a")
	if err != nil || len(ds.Employees) != 1 || ds.Employees[0].Name != "Meera" || len(ds.Months) != 1 || ds.Months[0].DaysWorked != "26" {
		t.Fatalf("dataset %+v %v", ds, err)
	}
	u, err := fs.UserByEmail("ada-" + n + "@example.com")
	if err != nil || u.Name != "Ada" || u.PasswordHash != "hash-a" || u.OrgID != orgA {
		t.Fatalf("user %+v %v", u, err)
	}
	listed, err := fs.ListUsers(orgA)
	if err != nil || len(listed) != 1 || listed[0].ID != u.ID {
		t.Fatalf("users %+v %v", listed, err)
	}
	sess, err := fs.SessionByHash("sess-" + n)
	if err != nil || sess.CSRF != "csrf-a" || sess.OrgID != orgA || sess.PwGen != 2 {
		t.Fatalf("session %+v %v", sess, err)
	}
	sub, err := fs.Subscription(orgA)
	if err != nil || sub.BundleLimit != 3 || sub.BundlesUsed != 1 || sub.TrialTier != "basic" {
		t.Fatalf("subscription %+v %v", sub, err)
	}

	again, err := OpenFileStoreDSN(t.TempDir(), time.Now, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer again.postgres().Close()
	again.mu.Lock()
	again.st.Locations = map[string]workforce.Location{}
	again.mu.Unlock()
	got, err := again.Location(orgA, "loc-a")
	if err != nil || got.City != "Chennai" || got.State != "Tamil Nadu" {
		t.Fatalf("reopened %+v %v", got, err)
	}
}
