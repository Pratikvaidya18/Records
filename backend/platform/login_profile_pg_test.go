package platform

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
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
	// RECORDS_LOGIN_PROFILE_BUNDLES="bundles,items" adds issued bundles like
	// staging has (264 bundles of about 40 items: the document's largest part
	// and about 10,000 register_output rows in the projection).
	if v := os.Getenv("RECORDS_LOGIN_PROFILE_BUNDLES"); v != "" {
		nb, ni := 0, 0
		parts := strings.Split(v, ",")
		if len(parts) == 2 {
			nb, _ = strconv.Atoi(strings.TrimSpace(parts[0]))
			ni, _ = strconv.Atoi(strings.TrimSpace(parts[1]))
		}
		if err := fs.mutate(func(st *fileState) (func(), error) {
			for b := 0; b < nb; b++ {
				oid := fmt.Sprintf("org-prof-%s-%d", n, b%size[0])
				bid := fmt.Sprintf("bdl_prof_%s_%d", n, b)
				bun := Bundle{ID: bid, OrgID: oid, Status: "done", Done: ni, Total: ni, Tier: "paid", CreatedAt: clock.Now(),
					Request: workforce.BundleRequest{DatasetID: fmt.Sprintf("ds-%s-0", oid), PeriodFrom: "2026-01", PeriodTo: "2026-03"}}
				for j := 0; j < ni; j++ {
					sum := sha256.Sum256([]byte(fmt.Sprintf("%s|%d", bid, j)))
					bun.Items = append(bun.Items, BundleItem{N: j + 1, FormatID: fmt.Sprintf("karma-format-%d", j), LocationID: "loc-" + oid, Period: fmt.Sprintf("2026-%02d", b%3+1),
						Status: "done", Pages: 2, ActCode: "clra", FormCode: fmt.Sprintf("Form %d", j), Title: "Register of wages, deductions and overtime under the applicable Act", Regime: "labour_code",
						LocationName: "Site " + oid, PDFPath: "bundles/" + bid + fmt.Sprintf("/%02d.pdf", j), XLSXPath: "bundles/" + bid + fmt.Sprintf("/%02d.xlsx", j),
						PDFSHA256: hex.EncodeToString(sum[:]), XLSXSHA256: hex.EncodeToString(sum[:]), MissingByBinding: map[string]int{"emp.uan": 1, "emp.esi": 2, "emp.pf": 1},
						BundleItemMeta: BundleItemMeta{InputHash: hex.EncodeToString(sum[:]), RenderMS: 120}})
				}
				st.Bundles[bid] = bun
			}
			return nil, nil
		}); err != nil {
			t.Fatal(err)
		}
		t.Logf("seeded %d bundles x %d items", nb, ni)
	}

	email := "prof-" + n + "@example.com"
	e.client().mustRegister(email)
	u, err := fs.UserByEmail(email)
	if err != nil {
		t.Fatal(err)
	}

	// One document save, split in its parts (what each save costs).
	{
		pg := fs.postgres()
		fs.mu.Lock()
		t0 := time.Now()
		raw, _ := json.Marshal(&fs.st)
		tMarshal := time.Since(t0)
		t0 = time.Now()
		_, err := pg.Save(context.Background(), "profile-doc-"+n, raw, 0)
		tDoc := time.Since(t0)
		t0 = time.Now()
		tx, _ := pg.pool.Begin(context.Background())
		if err == nil {
			err = writeProjection(context.Background(), tx, &fs.st, projectState(&fs.st))
		}
		tProj := time.Since(t0)
		_ = tx.Rollback(context.Background())
		outs := len(projectState(&fs.st).Outputs)
		fs.mu.Unlock()
		if err != nil {
			t.Fatalf("breakdown: %v", err)
		}
		t.Logf("one save: document %.1f MB; json.Marshal %.0f ms; UPDATE/INSERT document %.0f ms; writeProjection (all tenants, %d outputs) %.0f ms",
			float64(len(raw))/1e6, float64(tMarshal.Microseconds())/1000, float64(tDoc.Microseconds())/1000, outs, float64(tProj.Microseconds())/1000)
	}

	// The parts of a save that remain once unchanged rows are skipped.
	{
		fs.mu.Lock()
		t0 := time.Now()
		proj := projectState(&fs.st)
		tProj := time.Since(t0)
		t0 = time.Now()
		_ = tenantSigs(&fs.st, proj)
		tSig := time.Since(t0)
		raw, _ := json.Marshal(&fs.st)
		t0 = time.Now()
		_ = writeFileAtomic(filepath.Join(t.TempDir(), "platform.json"), raw)
		tFile := time.Since(t0)
		t0 = time.Now()
		perr := fs.persist() // a save of an unchanged document
		tPersist := time.Since(t0)
		t0 = time.Now()
		perr2 := fs.persist()
		tPersist2 := time.Since(t0)
		fs.mu.Unlock()
		if perr != nil || perr2 != nil {
			t.Fatalf("persist: %v %v", perr, perr2)
		}
		ms := func(d time.Duration) float64 { return float64(d.Microseconds()) / 1000 }
		t.Logf("save parts: projectState %.0f ms; tenantSigs %.0f ms; writeFileAtomic %.0f ms; whole persist() of an unchanged document %.0f ms then %.0f ms",
			ms(tProj), ms(tSig), ms(tFile), ms(tPersist), ms(tPersist2))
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
	// RECORDS_LOGIN_PROFILE_MAX_MS turns the profile into a guard: the median
	// sign-in on this document must stay under it.
	if v := os.Getenv("RECORDS_LOGIN_PROFILE_MAX_MS"); v != "" {
		limit, _ := strconv.Atoi(v)
		if lat[2] > time.Duration(limit)*time.Millisecond {
			t.Fatalf("median sign-in %v is over %d ms", lat[2], limit)
		}
	}
}
