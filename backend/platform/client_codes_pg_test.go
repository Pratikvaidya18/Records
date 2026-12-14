package platform

import (
	"context"
	"sort"
	"strconv"
	"testing"
	"time"

	"interim-registers/workforce"
)

// In Postgres an employee row was keyed by code per tenant, so client two's
// "001" overwrote client one's and a dataset read back lost a person. Rows
// are now keyed by dataset, client and code. A database that still has
// UNIQUE (tenant_id, code) and rows written with id = code keeps reading
// them, and the constraint is dropped on open. Run it on a fresh database:
// it re-creates the old tenant-wide constraint, which fails once any tenant
// legitimately holds one code twice.
func TestPostgresKeepsEmployee001OfEachClient(t *testing.T) {
	// A database of its own: the test drops and re-adds a constraint on
	// records.employee, which fails on a reused database holding other
	// tests' duplicate codes.
	dsn := pgFreshDB(t)
	ctx := context.Background()
	n := strconv.FormatInt(time.Now().UnixNano(), 10)
	org := "org-codes-" + n
	when := time.Date(2026, 10, 28, 9, 0, 0, 0, time.UTC)
	open := func() *FileStore {
		fs, err := OpenFileStoreDSN(t.TempDir(), func() time.Time { return when }, dsn)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { fs.postgres().Close() })
		return fs
	}
	fs := open()
	if err := fs.CreateAccount(
		User{ID: "usr-codes-" + n, OrgID: org, Name: "Ada", Email: "codes-" + n + "@example.com", PasswordHash: "h", Role: "company_admin", CreatedAt: when},
		workforce.Org{ID: org, Name: "Consultant Co", Kind: "company", CreatedAt: when},
		Subscription{OrgID: org, Status: "trial", TrialTier: "basic", BundleLimit: 3, CreatedAt: when},
	); err != nil {
		t.Fatal(err)
	}
	locA, locB := "loc-a-"+n, "loc-b-"+n
	for _, l := range []workforce.Location{
		{ID: locA, OrgID: org, EntityID: "ent-one", Name: "Client One Works", State: "Karnataka", City: "Bengaluru", EstablishmentTypes: []string{"factory"}},
		{ID: locB, OrgID: org, EntityID: "ent-two", Name: "Client Two Works", State: "Karnataka", City: "Mysuru", EstablishmentTypes: []string{"factory"}},
	} {
		if err := fs.PutLocation(l); err != nil {
			t.Fatal(err)
		}
	}
	pool := fs.postgres().pool
	// An older database: the tenant-wide unique code, and a dataset whose
	// rows were written with id = code.
	if err := fs.PutDataset(workforce.Dataset{ID: "ds-old-" + n, OrgID: org, Name: "August", Origin: "upload", Periods: []string{"2026-08"}, CreatedAt: when,
		Employees: []workforce.Employee{{Code: "007", Name: "Old Row", LocationID: locA}},
		Months:    []workforce.MonthRecord{{EmployeeCode: "007", LocationID: locA, Period: "2026-08", DaysWorked: "20"}},
	}); err != nil {
		t.Fatal(err)
	}
	conn, err := pool.Acquire(ctx) // one session: the temp table lives in it
	if err != nil {
		t.Fatal(err)
	}
	released := false
	defer func() {
		if !released {
			conn.Release()
		}
	}()
	for _, q := range []string{
		`CREATE TEMP TABLE mf_old AS SELECT * FROM records.month_fact WHERE tenant_id = '` + org + `'`,
		`DELETE FROM records.month_fact WHERE tenant_id = '` + org + `'`,
		`UPDATE records.employee SET id = code WHERE tenant_id = '` + org + `'`,
		`INSERT INTO records.month_fact (tenant_id, location_id, employee_id, period, facts, dataset_id)
		 SELECT tenant_id, location_id, regexp_replace(employee_id, '^.*/', ''), period, facts, dataset_id FROM mf_old`,
		`ALTER TABLE records.employee ADD CONSTRAINT employee_tenant_id_code_key UNIQUE (tenant_id, code)`,
	} {
		if _, err := conn.Exec(ctx, q); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	conn.Release()
	released = true
	fs = open() // open applies the migration
	var still int
	if err := fs.postgres().pool.QueryRow(ctx, `SELECT count(*) FROM pg_constraint WHERE conname = 'employee_tenant_id_code_key'`).Scan(&still); err != nil || still != 0 {
		t.Fatalf("employee_tenant_id_code_key still present: %d %v", still, err)
	}
	fs.mu.Lock()
	fs.st.Datasets = map[string]workforce.Dataset{}
	fs.mu.Unlock()
	old, err := fs.Dataset(org, "ds-old-"+n)
	if err != nil || len(old.Employees) != 1 || old.Employees[0].Name != "Old Row" || len(old.Months) != 1 || old.Months[0].EmployeeCode != "007" {
		t.Fatalf("legacy dataset %+v %v", old, err)
	}
	// Both clients' "001" in one dataset, and client one's "001" again in a
	// second dataset.
	month := func(loc, period string) workforce.MonthRecord {
		return workforce.MonthRecord{EmployeeCode: "001", LocationID: loc, Period: period, DaysWorked: "26"}
	}
	if err := fs.PutDataset(workforce.Dataset{ID: "ds-sep-" + n, OrgID: org, Name: "September", Origin: "upload", Periods: []string{"2026-09"}, CreatedAt: when,
		Employees: []workforce.Employee{{Code: "001", Name: "Asha Kulkarni", LocationID: locA}, {Code: "001", Name: "Bilal Shaikh", LocationID: locB}},
		Months:    []workforce.MonthRecord{month(locA, "2026-09"), month(locB, "2026-09")},
	}); err != nil {
		t.Fatal(err)
	}
	if err := fs.PutDataset(workforce.Dataset{ID: "ds-oct-" + n, OrgID: org, Name: "October", Origin: "upload", Periods: []string{"2026-10"}, CreatedAt: when,
		Employees: []workforce.Employee{{Code: "001", Name: "Asha K. (October)", LocationID: locA}},
		Months:    []workforce.MonthRecord{month(locA, "2026-10")},
	}); err != nil {
		t.Fatal(err)
	}
	fs.mu.Lock()
	fs.st.Datasets = map[string]workforce.Dataset{}
	fs.mu.Unlock()
	sep, err := fs.Dataset(org, "ds-sep-"+n)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, e := range sep.Employees {
		names = append(names, e.Code+" "+e.Name+" @"+e.LocationID)
	}
	sort.Strings(names)
	if len(names) != 2 || names[0] != "001 Asha Kulkarni @"+locA || names[1] != "001 Bilal Shaikh @"+locB {
		t.Fatalf("September employees read back: %v", names)
	}
	if len(sep.Months) != 2 || sep.Months[0].EmployeeCode != "001" || sep.Months[1].EmployeeCode != "001" {
		t.Fatalf("September months read back: %+v", sep.Months)
	}
	locs, err := fs.ListLocations(org)
	if err != nil {
		t.Fatal(err)
	}
	for _, l := range locs {
		var at []workforce.MonthRecord
		for _, m := range sep.Months {
			if m.LocationID == l.ID {
				at = append(at, m)
			}
		}
		got := registerEmployees(sep, locs, l, at, nil)
		want := map[string]string{locA: "Asha Kulkarni", locB: "Bilal Shaikh"}[l.ID]
		if len(got) != 1 || got[0].Name != want {
			t.Errorf("%s register employees %+v, want %s", l.Name, got, want)
		}
	}
	oct, err := fs.Dataset(org, "ds-oct-"+n)
	if err != nil || len(oct.Employees) != 1 || oct.Employees[0].Name != "Asha K. (October)" || len(oct.Months) != 1 {
		t.Fatalf("October dataset %+v %v", oct, err)
	}
}
