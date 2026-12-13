package platform

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"interim-registers/internal/identity"
	"interim-registers/workforce"
)

func pgTestDSN(t *testing.T) string {
	t.Helper()
	dsn := os.Getenv("RECORDS_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("RECORDS_TEST_DATABASE_URL is not set")
	}
	return dsn
}

// pgEnv is a server on the shared test database with its own data dir.
func pgEnv(t *testing.T, dsn string, clock *testClock, rateMax int) *testEnv {
	t.Helper()
	dir := t.TempDir()
	srv, err := NewServer(Config{DataDir: dir, Clock: clock.Now, TestModePayments: true, DatabaseURL: dsn, LoginRateMax: rateMax, LoginRateWindow: time.Minute}, newFakeLib(), &fakeRenderer{}, fakeCompliance{})
	if err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	mux.Handle("/api/v2/", srv.Handler())
	hs := httptest.NewServer(mux)
	e := &testEnv{t: t, srv: srv, http: hs, clock: clock, dir: dir}
	t.Cleanup(func() { hs.Close(); srv.Close(); srv.repo.(*FileStore).postgres().Close() })
	return e
}

func TestScaleSchemaApplied(t *testing.T) {
	dsn := pgTestDSN(t)
	clock := &testClock{t: time.Now().UTC()}
	e := pgEnv(t, dsn, clock, 0)
	if _, ok := e.srv.limits.(*pgLimiterStore); !ok {
		t.Fatalf("limiter store %T, want the Postgres store", e.srv.limits)
	}
	pool := e.srv.repo.(*FileStore).postgres().Pool()
	for _, ix := range []string{"rate_limit_last_at_idx", "user_session_tenant_user_live_idx", "user_session_expires_at_idx", "group_link_tenant_group_idx",
		"month_fact_tenant_dataset_idx", "month_fact_tenant_period_idx", "employee_tenant_code_idx"} {
		var ok bool
		if err := pool.QueryRow(context.Background(), `SELECT to_regclass('records.' || $1) IS NOT NULL`, ix).Scan(&ok); err != nil || !ok {
			t.Errorf("index %s missing (%v)", ix, err)
		}
	}
	var persistence string
	if err := pool.QueryRow(context.Background(), `SELECT relpersistence::text FROM pg_class WHERE oid = 'records.rate_limit'::regclass`).Scan(&persistence); err != nil || persistence != "u" {
		t.Fatalf("rate_limit persistence %q (%v), want unlogged", persistence, err)
	}
	applyScaleDDL(context.Background(), pool) // idempotent
}

// Two Server instances sharing one Postgres enforce one combined sign-in
// window and one combined lockout.
func TestTwoInstancesShareSignInLimits(t *testing.T) {
	dsn := pgTestDSN(t)
	clock := &testClock{t: time.Now().UTC()}
	a := pgEnv(t, dsn, clock, 4)
	b := pgEnv(t, dsn, clock, 4)
	email := "two-" + strconv.FormatInt(time.Now().UnixNano(), 36) + "@example.com"
	a.client().mustRegister(email)
	ip := "198.51.100." + strconv.Itoa(int(time.Now().UnixNano()%200)+1)
	try := func(e *testEnv, pw string) resp {
		return e.client().raw("POST", "/auth/login", strings.NewReader(`{"email":"`+email+`","password":"`+pw+`"}`), "application/json", map[string]string{"X-Forwarded-For": ip})
	}
	_ = ip // loopback is the client IP unless a proxy is trusted; both servers see 127.0.0.1
	codes := []int{}
	for i, e := range []*testEnv{a, b, a, b} {
		r := try(e, "wrong password!")
		codes = append(codes, r.Status)
		if r.Status != http.StatusUnauthorized {
			t.Fatalf("attempt %d: %d %s", i+1, r.Status, r.Body)
		}
	}
	// the window (4 per minute per IP) is full across both instances
	if r := try(b, "correct horse battery"); r.Status != http.StatusTooManyRequests {
		t.Fatalf("5th attempt on the other instance: %d %s (earlier %v)", r.Status, r.Body, codes)
	}
	if r := try(a, "correct horse battery"); r.Status != http.StatusTooManyRequests {
		t.Fatalf("5th attempt on the first instance: %d", r.Status)
	}
	// lockout: 4 failures so far for email+IP; one more (window passed) locks it on both
	clock.Advance(61 * time.Second)
	if r := try(b, "wrong password!"); r.Status != http.StatusUnauthorized {
		t.Fatalf("5th failure: %d %s", r.Status, r.Body)
	}
	for _, e := range []*testEnv{a, b} {
		r := try(e, "correct horse battery")
		if r.Status != http.StatusTooManyRequests || !strings.Contains(string(r.Body), "failed sign-in") {
			t.Fatalf("locked account signs in: %d %s", r.Status, r.Body)
		}
	}
	clock.Advance(31 * time.Second)
	if r := try(a, "correct horse battery"); r.Status != http.StatusOK {
		t.Fatalf("after the lock: %d %s", r.Status, r.Body)
	}
}

// Concurrent attempts through two separate pools (as two replicas) get one
// combined budget: exactly max are allowed.
func TestPgLimiterStoreConcurrentReplicas(t *testing.T) {
	dsn := pgTestDSN(t)
	ctx := context.Background()
	open := func() *pgLimiterStore {
		pool, err := pgxpool.New(ctx, dsn)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(pool.Close)
		applyScaleDDL(ctx, pool)
		st, ok := newPgLimiterStore(ctx, pool)
		if !ok {
			t.Fatal("records.rate_limit missing")
		}
		return st
	}
	stores := []identity.LimiterStore{open(), open()}
	now := time.Now().UTC()
	key := "ip:conc-" + strconv.FormatInt(now.UnixNano(), 36)
	var mu sync.Mutex
	win, fixed := 0, 0
	var wg sync.WaitGroup
	for i := 0; i < 40; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			st := stores[i%2]
			ok, _ := identity.SlidingAllow(ctx, st, identity.KindLoginWindow, key, 10, time.Minute, now)
			f := identity.FixedAllow(ctx, st, identity.KindShared, key, sharedPerTokenPerMinute, time.Minute, now)
			mu.Lock()
			if ok {
				win++
			}
			if f {
				fixed++
			}
			mu.Unlock()
		}(i)
	}
	wg.Wait()
	if win != 10 || fixed != sharedPerTokenPerMinute {
		t.Fatalf("allowed window=%d fixed=%d, want 10 and %d", win, fixed, sharedPerTokenPerMinute)
	}
	// keys are stored hashed, never raw
	var raw int
	if err := stores[0].(*pgLimiterStore).pool.QueryRow(ctx, `SELECT count(*) FROM records.rate_limit WHERE key LIKE '%conc-%'`).Scan(&raw); err != nil || raw != 0 {
		t.Fatalf("raw keys stored: %d %v", raw, err)
	}
}

// last_seen_at is written to user_session and read back by another instance.
func TestSessionLastSeenDurable(t *testing.T) {
	dsn := pgTestDSN(t)
	clock := &testClock{t: time.Now().UTC().Truncate(time.Second)}
	a := pgEnv(t, dsn, clock, 0)
	email := "seen-" + strconv.FormatInt(time.Now().UnixNano(), 36) + "@example.com"
	c := a.client().mustRegister(email)
	clock.Advance(5 * time.Minute)
	if r := c.do("GET", "/auth/sessions", nil); r.Status != 200 {
		t.Fatalf("sessions %d %s", r.Status, r.Body)
	}
	seenAt := clock.Now().UTC()
	b := pgEnv(t, dsn, clock, 0)
	u, err := b.srv.repo.UserByEmail(email)
	if err != nil {
		t.Fatal(err)
	}
	list, err := b.srv.repo.ListUserSessions(u.ID)
	if err != nil || len(list) == 0 {
		t.Fatalf("sessions on b: %v %d", err, len(list))
	}
	views := b.srv.viewSessions(list, "")
	if !views[0].LastSeen.Equal(seenAt) {
		t.Fatalf("last seen on the other instance %v, want %v", views[0].LastSeen, seenAt)
	}
	// a second touch within sessionSeenEvery does not move it
	f := a.srv.repo.(*FileStore)
	f.touchSessionSeen(list[0], seenAt.Add(30*time.Second))
	if got := f.sessionsSeen(list)[list[0].Hash]; !got.Equal(seenAt) {
		t.Fatalf("touched within a minute: %v", got)
	}
	f.touchSessionSeen(list[0], seenAt.Add(2*time.Minute))
	if got := f.sessionsSeen(list)[list[0].Hash]; !got.Equal(seenAt.Add(2 * time.Minute)) {
		t.Fatalf("touch after a minute: %v", got)
	}
}

// A save that does not touch a tenant's datasets leaves its rows alone; a
// change to one tenant rewrites that tenant only, and the rows stay right.
func TestSaveRewritesOnlyChangedTenantRows(t *testing.T) {
	dsn := pgTestDSN(t)
	when := time.Now().UTC()
	fs, err := OpenFileStoreDSN(t.TempDir(), func() time.Time { return when }, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer fs.postgres().Close()
	n := strconv.FormatInt(time.Now().UnixNano(), 36)
	orgs := []string{"org-sig-a-" + n, "org-sig-b-" + n}
	if err := fs.mutate(func(st *fileState) (func(), error) {
		for _, o := range orgs {
			st.Orgs[o] = workforce.Org{ID: o, Name: o, Kind: "company", CreatedAt: when}
			st.Locations["loc-"+o] = workforce.Location{ID: "loc-" + o, OrgID: o, Name: "S", State: "Maharashtra", City: "Pune", EstablishmentTypes: []string{"shop"}}
			ds := workforce.Dataset{ID: "ds-" + o, OrgID: o, Name: "w", Origin: "upload", Periods: []string{"2026-09"}, CreatedAt: when}
			for _, code := range []string{"E1", "E2"} {
				ds.Employees = append(ds.Employees, workforce.Employee{Code: code, Name: code, LocationID: "loc-" + o})
				ds.Months = append(ds.Months, workforce.MonthRecord{EmployeeCode: code, LocationID: "loc-" + o, Period: "2026-09"})
			}
			st.Datasets[ds.ID] = ds
		}
		return nil, nil
	}); err != nil {
		t.Fatal(err)
	}
	pool := fs.postgres().Pool()
	count := func(org string) (emp, months int) {
		ctx := context.Background()
		tx, err := pool.Begin(ctx)
		if err != nil {
			t.Fatal(err)
		}
		defer tx.Rollback(ctx)
		_ = setTenant(ctx, tx, org)
		_ = tx.QueryRow(ctx, `SELECT count(*) FROM records.employee WHERE tenant_id = $1`, org).Scan(&emp)
		_ = tx.QueryRow(ctx, `SELECT count(*) FROM records.month_fact WHERE tenant_id = $1`, org).Scan(&months)
		return
	}
	for _, o := range orgs {
		if e, m := count(o); e != 2 || m != 2 {
			t.Fatalf("%s rows %d/%d", o, e, m)
		}
	}
	// mark tenant A's rows; an unrelated save must keep the mark (not rewritten)
	ctx := context.Background()
	tx, _ := pool.Begin(ctx)
	_ = setTenant(ctx, tx, orgs[0])
	if _, err := tx.Exec(ctx, `UPDATE records.employee SET name = 'marked' WHERE tenant_id = $1`, orgs[0]); err != nil {
		t.Fatal(err)
	}
	_ = tx.Commit(ctx)
	if err := fs.mutate(func(st *fileState) (func(), error) { st.InvoiceSeq++; return nil, nil }); err != nil { // unrelated save
		t.Fatal(err)
	}
	marked := func() int {
		tx, _ := pool.Begin(ctx)
		defer tx.Rollback(ctx)
		_ = setTenant(ctx, tx, orgs[0])
		var k int
		_ = tx.QueryRow(ctx, `SELECT count(*) FROM records.employee WHERE tenant_id = $1 AND name = 'marked'`, orgs[0]).Scan(&k)
		return k
	}
	if k := marked(); k != 2 {
		t.Fatalf("unchanged tenant rewritten: %d marked rows left", k)
	}
	// change tenant B: B rewritten (3 employees), A still untouched
	if err := fs.mutate(func(st *fileState) (func(), error) {
		ds := st.Datasets["ds-"+orgs[1]]
		ds.Employees = append(append([]workforce.Employee{}, ds.Employees...), workforce.Employee{Code: "E3", Name: "E3", LocationID: "loc-" + orgs[1]})
		st.Datasets[ds.ID] = ds
		return nil, nil
	}); err != nil {
		t.Fatal(err)
	}
	if e, m := count(orgs[1]); e != 3 || m != 2 {
		t.Fatalf("changed tenant rows %d/%d", e, m)
	}
	if k := marked(); k != 2 {
		t.Fatalf("other tenant rewritten: %d", k)
	}
	// change tenant A's location: A rewritten, mark gone
	if err := fs.mutate(func(st *fileState) (func(), error) {
		l := st.Locations["loc-"+orgs[0]]
		l.City = "Mumbai"
		st.Locations[l.ID] = l
		return nil, nil
	}); err != nil {
		t.Fatal(err)
	}
	if k := marked(); k != 0 {
		t.Fatalf("location change did not rewrite: %d marked", k)
	}
}
