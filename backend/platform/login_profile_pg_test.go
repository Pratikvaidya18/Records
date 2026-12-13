package platform

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"sort"
	"strconv"
	"strings"
	"testing"
	"time"

	"interim-registers/workforce"
)

// TestLoginLatencyProfilePostgres times the sign-in path against Postgres
// with a staging-sized document. It runs only with RECORDS_TEST_DATABASE_URL
// and RECORDS_LOGIN_PROFILE=1 (a measurement, not a gate):
//
//	RECORDS_LOGIN_PROFILE=1 RECORDS_TEST_DATABASE_URL=... go test -run TestLoginLatencyProfilePostgres -v ./platform
//
// RECORDS_LOGIN_PROFILE_SIZE="tenants,datasets,employees,months" sets the size.
func TestLoginLatencyProfilePostgres(t *testing.T) {
	dsn := os.Getenv("RECORDS_TEST_DATABASE_URL")
	if dsn == "" || os.Getenv("RECORDS_LOGIN_PROFILE") != "1" {
		t.Skip("set RECORDS_TEST_DATABASE_URL and RECORDS_LOGIN_PROFILE=1")
	}
	size := []int{20, 3, 80, 3}
	if v := os.Getenv("RECORDS_LOGIN_PROFILE_SIZE"); v != "" {
		for i, p := range strings.Split(v, ",") {
			if n, err := strconv.Atoi(strings.TrimSpace(p)); err == nil && i < len(size) {
				size[i] = n
			}
		}
	}
	dir := t.TempDir()
	clock := &testClock{t: time.Now().UTC()}
	srv, err := NewServer(Config{DataDir: dir, Clock: clock.Now, DatabaseURL: dsn, LoginRateMax: -1}, newFakeLib(), &fakeRenderer{}, fakeCompliance{})
	if err != nil {
		t.Fatal(err)
	}
	defer srv.Close()
	mux := http.NewServeMux()
	mux.Handle("/api/v2/", srv.Handler())
	hs := httptest.NewServer(mux)
	defer hs.Close()
	e := &testEnv{t: t, srv: srv, http: hs, clock: clock, dir: dir}
	fs := srv.repo.(*FileStore)
	n := strconv.FormatInt(time.Now().UnixNano(), 36)
	seedStart := time.Now()
	rows := 0
	if err := fs.mutate(func(st *fileState) (func(), error) {
		for ti := 0; ti < size[0]; ti++ {
			oid := fmt.Sprintf("org-prof-%s-%d", n, ti)
			st.Orgs[oid] = workforce.Org{ID: oid, Name: "Profile " + oid, Kind: "company", CreatedAt: clock.Now()}
			lid := "loc-" + oid
			st.Locations[lid] = workforce.Location{ID: lid, OrgID: oid, Name: "Site " + oid, State: "Maharashtra", City: "Mumbai", EstablishmentTypes: []string{"shop"}}
			for di := 0; di < size[1]; di++ {
				ds := workforce.Dataset{ID: fmt.Sprintf("ds-%s-%d", oid, di), OrgID: oid, Name: "wages", Origin: "upload", CreatedAt: clock.Now()}
				for m := 0; m < size[3]; m++ {
					ds.Periods = append(ds.Periods, fmt.Sprintf("2026-%02d", m+1))
				}
				for ei := 0; ei < size[2]; ei++ {
					code := fmt.Sprintf("E%04d", ei)
					ds.Employees = append(ds.Employees, workforce.Employee{Code: code, Name: "Worker " + code, LocationID: lid, Gender: "M", DOJ: "2020-01-01", Designation: "Helper"})
					rows++
					for _, p := range ds.Periods {
						ds.Months = append(ds.Months, workforce.MonthRecord{EmployeeCode: code, LocationID: lid, Period: p, RateOfWages: "15000", RateBasis: "monthly", DaysPayable: "26", DaysWorked: "26"})
						rows++
					}
				}
				st.Datasets[ds.ID] = ds
			}
		}
		return nil, nil
	}); err != nil {
		t.Fatal(err)
	}
	t.Logf("seeded %d tenants, %d employee+month rows in %v", size[0], rows, time.Since(seedStart).Round(time.Millisecond))

	email := "prof-" + n + "@example.com"
	e.client().mustRegister(email)
	u, err := fs.UserByEmail(email)
	if err != nil {
		t.Fatal(err)
	}

	step := func(name string, fn func()) time.Duration {
		t0 := time.Now()
		fn()
		d := time.Since(t0)
		t.Logf("  %-28s %8.1f ms", name, float64(d.Microseconds())/1000)
		return d
	}
	t.Log("steps of one sign-in:")
	step("UserByEmail", func() { _, _ = fs.UserByEmail(email) })
	step("verifyPassword (argon2id)", func() { _ = verifyPassword(u.PasswordHash, "correct horse battery") })
	step("PutUser (last_login_at)", func() { now := clock.Now(); u.LastLoginAt = &now; _ = fs.PutUser(u) })
	step("Org", func() { _, _ = fs.Org(u.OrgID) })
	step("PutSession", func() {
		_ = fs.PutSession(Session{Hash: hashSessionID(randomToken(32)), UserID: u.ID, OrgID: u.OrgID, CSRF: "x", CreatedAt: clock.Now(), ExpiresAt: clock.Now().Add(time.Hour)})
	})
	step("WorkContext+PutWorkContext", func() {
		if last, err := fs.WorkContext(u.OrgID, u.ID); err == nil {
			_ = fs.PutWorkContext(last)
		}
	})

	var lat []time.Duration
	for i := 0; i < 5; i++ {
		c := e.client()
		t0 := time.Now()
		r := c.do("POST", "/auth/login", map[string]any{"email": email, "password": "correct horse battery"})
		lat = append(lat, time.Since(t0))
		if r.Status != 200 {
			t.Fatalf("login %d %s", r.Status, r.Body)
		}
	}
	sort.Slice(lat, func(i, j int) bool { return lat[i] < lat[j] })
	t.Logf("POST /auth/login x5: min %v median %v max %v", lat[0].Round(time.Millisecond), lat[2].Round(time.Millisecond), lat[4].Round(time.Millisecond))
}
