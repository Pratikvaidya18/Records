package platform

import (
	"context"
	"errors"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	"interim-registers/workforce"
)

// Location names are unique per client (entity) within the org: two clients
// may each have a "Head Office"; a second "head office" in the same client
// is a conflict.
func TestLocationNameUniquePerClientInStore(t *testing.T) {
	fs, err := OpenFileStore(t.TempDir(), time.Now)
	if err != nil {
		t.Fatal(err)
	}
	put := func(id, ent, name string) error {
		return fs.PutLocation(workforce.Location{ID: id, OrgID: "org-1", EntityID: ent, Name: name, State: "Maharashtra", City: "Mumbai"})
	}
	if err := put("loc-1", "ent-a", "Head Office"); err != nil {
		t.Fatalf("client A Head Office: %v", err)
	}
	if err := put("loc-2", "ent-b", "Head Office"); err != nil {
		t.Fatalf("client B Head Office: %v", err)
	}
	if err := put("loc-3", "ent-a", "head office"); !errors.Is(err, ErrConflict) {
		t.Fatalf("second head office in client A: %v, want ErrConflict", err)
	}
	if err := put("loc-2", "ent-b", "HEAD OFFICE"); err != nil { // renaming itself
		t.Fatalf("rename own location: %v", err)
	}
	if err := put("loc-1", "ent-b", "Head Office"); !errors.Is(err, ErrConflict) { // moving A's into B
		t.Fatalf("move into client B: %v, want ErrConflict", err)
	}
	if err := fs.PutLocation(workforce.Location{ID: "loc-4", OrgID: "org-2", EntityID: "ent-a", Name: "Head Office", State: "Goa", City: "Panaji"}); err != nil {
		t.Fatalf("another org: %v", err)
	}
	locs, _ := fs.ListLocations("org-1")
	if len(locs) != 2 {
		t.Fatalf("locations %+v", locs)
	}
}

// Through the API: each client creates "Head Office" (201); a duplicate
// in the same client answers 409 duplicate_location.
func TestTwoClientsCreateHeadOfficeThroughAPI(t *testing.T) {
	e := newEnv(t)
	a := e.client().mustRegister("head-office@example.com")
	def := orgTestItems(t, a.do("GET", "/entities", nil))[0]["id"].(string)
	two := orgMustStatus(t, a.do("POST", "/entities", map[string]any{"name": "Client Two Pvt Ltd", "code": "CL2"}), 201, "create client")["id"].(string)
	body := func(name, ent string) map[string]any {
		m := map[string]any{"name": name, "state": "Maharashtra", "city": "Mumbai", "establishment_types": []string{"shop"}}
		if ent != "" {
			m["entity_id"] = ent
		}
		return m
	}
	one := orgMustStatus(t, a.do("POST", "/locations", body("Head Office", "")), 201, "client one Head Office")
	second := orgMustStatus(t, a.do("POST", "/locations", body("Head Office", two)), 201, "client two Head Office")
	if one["entity_id"] != def || second["entity_id"] != two {
		t.Fatalf("entities %v / %v", one["entity_id"], second["entity_id"])
	}
	for _, c := range []struct{ name, ent string }{{"head office", two}, {"HEAD OFFICE", ""}, {"Head Office", def}} {
		r := a.do("POST", "/locations", body(c.name, c.ent))
		if r.Status != 409 || !strings.Contains(string(r.Body), "duplicate_location") {
			t.Fatalf("duplicate %q in %q: %d %s", c.name, c.ent, r.Status, r.Body)
		}
	}
	// renaming client two's place to a name client one uses is allowed
	upd := map[string]any{"name": "Works", "state": "Maharashtra", "city": "Mumbai", "establishment_types": []string{"shop"}}
	orgMustStatus(t, a.do("POST", "/locations", upd), 201, "client one Works")
	orgMustStatus(t, a.do("PUT", "/locations/"+second["id"].(string), upd), 200, "client two renamed Works")
	n := 0
	for _, l := range a.do("GET", "/locations", nil).json(t)["locations"].([]any) {
		if l.(map[string]any)["name"] == "Works" {
			n++
		}
	}
	if n != 2 {
		t.Fatalf("want two Works, got %d", n)
	}
}

// Two clients' "Head Office" in one org: a wage row stored under the name
// does not say which, so neither register takes it; rows stored under the
// location id go to their own place only.
func TestSharedPlaceNameNeverResolvesAcrossClients(t *testing.T) {
	a := workforce.Location{ID: "loc-a", Name: "Head Office", EntityID: "ent-a"}
	b := workforce.Location{ID: "loc-b", Name: "Head Office", EntityID: "ent-b"}
	all := []workforce.Location{a, b}
	ds := workforce.Dataset{
		Employees: []workforce.Employee{
			{Code: "001", Name: "Asha", LocationID: "loc-a"},
			{Code: "001", Name: "Bilal", LocationID: "loc-b"},
			{Code: "009", Name: "By Name", LocationID: "Head Office"},
		},
		Months: []workforce.MonthRecord{
			{EmployeeCode: "001", LocationID: "loc-a", Period: "2026-09"},
			{EmployeeCode: "001", LocationID: "loc-b", Period: "2026-09"},
			{EmployeeCode: "009", LocationID: "Head Office", Period: "2026-09"},
		},
	}
	othersOf := func(loc workforce.Location) map[string]bool {
		o := map[string]bool{}
		for _, l := range all {
			if l.ID != loc.ID {
				o[l.ID], o[strings.ToLower(l.Name)] = true, true
			}
		}
		return o
	}
	for _, c := range []struct {
		loc  workforce.Location
		want string
	}{{a, "Asha"}, {b, "Bilal"}} {
		for _, chosen := range []bool{true, false} {
			r := pickPlaceRows(ds, c.loc, "2026-09", nil, nil, othersOf(c.loc), chosen)
			if len(r.months) != 1 || r.months[0].EmployeeCode != "001" {
				t.Fatalf("%s (chosen %v): months %+v", c.loc.ID, chosen, r.months)
			}
			if strings.Join(r.elsewhere, ",") != "Head Office,"+map[string]string{"loc-a": "loc-b", "loc-b": "loc-a"}[c.loc.ID] {
				t.Errorf("%s: elsewhere %v", c.loc.ID, r.elsewhere)
			}
			emps := registerEmployees(ds, all, c.loc, r.months, nil)
			if len(emps) != 1 || emps[0].Name != c.want {
				t.Errorf("%s: employees %+v, want %s", c.loc.ID, emps, c.want)
			}
		}
		// no pay rows: people on the place, by id only
		emps := registerEmployees(ds, all, c.loc, nil, nil)
		if len(emps) != 1 || emps[0].Name != c.want {
			t.Errorf("%s without pay rows: employees %+v", c.loc.ID, emps)
		}
	}
	// With one Head Office in the org, a row stored under its name is still its own.
	solo := pickPlaceRows(ds, a, "2026-09", nil, nil, map[string]bool{}, true)
	if len(solo.months) != 2 {
		t.Fatalf("one Head Office: months %+v", solo.months)
	}
}

// An upload naming "Head Office" means the upload's client's place; with
// no such place in that client the name is refused as ambiguous.
func TestUploadSharedPlaceNameUsesUploadClient(t *testing.T) {
	existing := []workforce.Location{
		{ID: "loc-a", Name: "Head Office", EntityID: "ent-a"},
		{ID: "loc-b", Name: "Head Office", EntityID: "ent-b"},
	}
	raw := map[string]rawSheet{
		"Employees": rawOf("Employees", []string{"employee_code", "name", "location_name"}, []string{"001", "Bilal Shaikh", "Head Office"}),
		"Monthly": rawOf("Monthly", []string{"employee_code", "location_name", "period", "gross", "total_deductions", "net_paid"},
			[]string{"001", "Head Office", "2026-09", "900.00", "0.00", "900.00"}),
	}
	pu, errs := parseUploadFor(raw, existing, "ent-b", "test", false)
	if len(errs) != 0 || len(pu.months) != 1 || pu.months[0].LocationID != "loc-b" || pu.employees[0].LocationID != "loc-b" {
		t.Fatalf("client B upload: %v %+v", errs, pu)
	}
	if _, errs := parseUploadFor(raw, existing, "ent-c", "test", false); len(errs) == 0 || !strings.Contains(errs[0].Message, "more than one client") {
		t.Fatalf("client C upload: %v", errs)
	}
}

// Postgres: the projection keeps both clients' "Head Office"; the old
// UNIQUE (tenant_id, name) is dropped on open and the per-client index
// refuses a second "head office" in one client.
func TestPostgresHeadOfficePerClient(t *testing.T) {
	dsn := os.Getenv("RECORDS_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("RECORDS_TEST_DATABASE_URL is not set")
	}
	ctx := context.Background()
	n := strconv.FormatInt(time.Now().UnixNano(), 10)
	org := "org-ho-" + n
	when := time.Date(2026, 10, 28, 9, 0, 0, 0, time.UTC)
	fs, err := OpenFileStoreDSN(t.TempDir(), func() time.Time { return when }, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer fs.postgres().Close()
	pool := fs.postgres().pool
	var old, idx int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM pg_constraint WHERE conname = 'location_tenant_id_name_key'`).Scan(&old); err != nil || old != 0 {
		t.Fatalf("location_tenant_id_name_key still present: %d %v", old, err)
	}
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM pg_indexes WHERE schemaname = 'records' AND indexname = 'location_tenant_entity_name_key'`).Scan(&idx); err != nil || idx != 1 {
		t.Fatalf("location_tenant_entity_name_key: %d %v", idx, err)
	}
	if err := fs.CreateAccount(
		User{ID: "usr-ho-" + n, OrgID: org, Name: "Ada", Email: "ho-" + n + "@example.com", PasswordHash: "h", Role: "company_admin", CreatedAt: when},
		workforce.Org{ID: org, Name: "Consultant Co", Kind: "company", CreatedAt: when},
		Subscription{OrgID: org, Status: "trial", TrialTier: "basic", BundleLimit: 3, CreatedAt: when},
	); err != nil {
		t.Fatal(err)
	}
	locA, locB := "loc-ho-a-"+n, "loc-ho-b-"+n
	for _, l := range []workforce.Location{
		{ID: locA, OrgID: org, EntityID: "ent-a", Name: "Head Office", State: "Maharashtra", City: "Mumbai"},
		{ID: locB, OrgID: org, EntityID: "ent-b", Name: "Head Office", State: "Karnataka", City: "Bengaluru"},
	} {
		if err := fs.PutLocation(l); err != nil {
			t.Fatalf("put %s: %v", l.ID, err)
		}
	}
	if err := fs.PutLocation(workforce.Location{ID: "loc-ho-c-" + n, OrgID: org, EntityID: "ent-a", Name: "head office", State: "Goa", City: "Panaji"}); !errors.Is(err, ErrConflict) {
		t.Fatalf("second head office in client A: %v", err)
	}
	rows, err := pool.Query(ctx, `SELECT id, entity_key FROM records.location WHERE tenant_id = $1 AND lower(name) = 'head office' ORDER BY id`, org)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for rows.Next() {
		var id, ek string
		if err := rows.Scan(&id, &ek); err != nil {
			t.Fatal(err)
		}
		got = append(got, id+"="+ek)
	}
	rows.Close()
	if strings.Join(got, ",") != locA+"=ent-a,"+locB+"=ent-b" {
		t.Fatalf("records.location rows %v", got)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO records.location (tenant_id, id, name, state, city, entity_key) VALUES ($1, $2, 'HEAD OFFICE', 'Goa', 'Panaji', 'ent-a')`, org, "loc-ho-sql-"+n); err == nil || !strings.Contains(err.Error(), "location_tenant_entity_name_key") {
		t.Fatalf("direct duplicate in client A: %v", err)
	}
	fs.mu.Lock()
	fs.st.Locations = map[string]workforce.Location{}
	fs.mu.Unlock()
	back, err := fs.ListLocations(org)
	if err != nil || len(back) != 2 || back[0].Name != "Head Office" || back[1].Name != "Head Office" || back[0].EntityID == back[1].EntityID {
		t.Fatalf("read back %+v %v", back, err)
	}
}
