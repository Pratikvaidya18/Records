package platform

import (
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

// Phase 2 step 2: two Server instances (two replicas) share one Postgres.
// Concurrent sign-ins, member changes and uploads on both instances all
// succeed, nothing written on one instance is lost, and each instance reads
// the other's writes on its next request.
func TestTwoInstancesConcurrentWritesNoLostUpdates(t *testing.T) {
	dsn := pgFreshDB(t)
	clock := &testClock{t: time.Now().UTC()}
	a := pgEnv(t, dsn, clock, 0)
	b := pgEnv(t, dsn, clock, 0)
	tag := strconv.FormatInt(time.Now().UnixNano(), 36)
	admin := a.client().mustRegister("rep-" + tag + "@example.com")
	admin.sample() // demo locations (Pune plant)
	// the same admin session works on the other instance (cookie copied)
	adminB := b.client()
	adminB.csrf, adminB.org = admin.csrf, admin.org
	u := a.http.URL
	for _, c := range admin.c.Jar.Cookies(mustURL(u)) {
		adminB.c.Jar.SetCookies(mustURL(b.http.URL), []*http.Cookie{c})
	}
	if r := adminB.do("GET", "/me", nil); r.Status != http.StatusOK {
		t.Fatalf("session from a on b: %d %s", r.Status, r.Body)
	}
	const n = 6
	var wg sync.WaitGroup
	errs := make(chan string, 4*n)
	csv := "employee_code,location_name,period,earn_basic,earn_da,deduct_pf,gross,total_deductions,net_paid\n" +
		"C001,Pune plant,2026-08,12000,3000,1800,15000,1800.00,13200.00\n"
	for i := 0; i < n; i++ {
		for k, e := range []*client{admin, adminB} {
			wg.Add(1)
			go func(i, k int, c *client) {
				defer wg.Done()
				email := fmt.Sprintf("m%d-%d-%s@example.com", k, i, tag)
				if r := c.do("POST", "/members", map[string]any{"email": email, "name": "Member", "role": "preparer", "initial_password": "initial password 1"}); r.Status != http.StatusCreated {
					errs <- fmt.Sprintf("member %s: %d %s", email, r.Status, r.Body)
					return
				}
				// sign in as the new member on the other instance
				other := []*testEnv{b, a}[k]
				m := other.client()
				if r := m.do("POST", "/auth/login", map[string]any{"email": email, "password": "initial password 1"}); r.Status != http.StatusOK {
					errs <- fmt.Sprintf("login %s: %d %s", email, r.Status, r.Body)
				}
				if r := c.upload(fmt.Sprintf("u%d-%d.csv", k, i), []byte(csv)); r.Status != http.StatusCreated {
					errs <- fmt.Sprintf("upload %d/%d: %d %s", k, i, r.Status, r.Body)
				}
			}(i, k, e)
		}
	}
	wg.Wait()
	close(errs)
	for e := range errs {
		t.Error(e)
	}
	if t.Failed() {
		return
	}
	// both instances see every member and every upload
	for name, c := range map[string]*client{"a": admin, "b": adminB} {
		r := c.do("GET", "/members", nil)
		if r.Status != http.StatusOK {
			t.Fatalf("%s members: %d", name, r.Status)
		}
		body := string(r.Body)
		for i := 0; i < n; i++ {
			for k := 0; k < 2; k++ {
				email := fmt.Sprintf("m%d-%d-%s@example.com", k, i, tag)
				if !strings.Contains(body, email) {
					t.Errorf("%s: member %s lost", name, email)
				}
			}
		}
		dr := c.do("GET", "/datasets", nil)
		for i := 0; i < n; i++ {
			for k := 0; k < 2; k++ {
				if !strings.Contains(string(dr.Body), fmt.Sprintf("u%d-%d", k, i)) {
					t.Errorf("%s: upload u%d-%d lost (%d)", name, k, i, dr.Status)
				}
			}
		}
	}
}

// A third replica commits as fast as it can while two others create members
// concurrently: with the document row lock (store.go mutateLocked) no write
// fails with a conflict however hot the document is. Before the lock the
// optimistic retry loop could run out under exactly this load (409 seen in
// the full suite on 14 Dec 2026).
func TestReplicaWritesUnderContentionNeverConflict(t *testing.T) {
	dsn := pgFreshDB(t)
	clock := &testClock{t: time.Now().UTC()}
	a := pgEnv(t, dsn, clock, 0)
	b := pgEnv(t, dsn, clock, 0)
	noise := pgEnv(t, dsn, clock, 0)
	tag := strconv.FormatInt(time.Now().UnixNano(), 36)
	admin := a.client().mustRegister("hot-" + tag + "@example.com")
	stop := make(chan struct{})
	var noiseN int
	var nwg sync.WaitGroup
	nwg.Add(1)
	go func() {
		defer nwg.Done()
		f := noise.srv.repo.(*FileStore)
		for {
			select {
			case <-stop:
				return
			default:
			}
			if err := f.mutate(func(st *fileState) (func(), error) { return nil, nil }); err != nil {
				t.Errorf("noise commit: %v", err)
				return
			}
			noiseN++
		}
	}()
	var wg sync.WaitGroup
	errs := make(chan string, 64)
	for i := 0; i < 12; i++ {
		e := []*testEnv{a, b}[i%2]
		wg.Add(1)
		go func(i int, e *testEnv) {
			defer wg.Done()
			u, err := e.srv.repo.UserByEmail("hot-" + tag + "@example.com")
			if err != nil {
				errs <- err.Error()
				return
			}
			nu := User{ID: newID("usr_"), OrgID: u.OrgID, Email: fmt.Sprintf("hot%d-%s@example.com", i, tag), Name: "Hot", Role: "preparer", PasswordHash: u.PasswordHash, CreatedAt: clock.Now()}
			if err := e.srv.repo.PutUser(nu); err != nil {
				errs <- fmt.Sprintf("put user %d: %v", i, err)
			}
		}(i, e)
	}
	wg.Wait()
	close(stop)
	nwg.Wait()
	close(errs)
	for e := range errs {
		t.Error(e)
	}
	list, err := b.srv.repo.ListUsers(admin.org)
	if err != nil {
		t.Fatal(err)
	}
	got := 0
	for _, u := range list {
		if strings.HasPrefix(u.Email, "hot") && strings.Contains(u.Email, tag) && u.Email != "hot-"+tag+"@example.com" {
			got++
		}
	}
	if got != 12 {
		t.Fatalf("users after contention: %d of 12 (noise commits %d)", got, noiseN)
	}
	t.Logf("noise commits during the run: %d", noiseN)
}
