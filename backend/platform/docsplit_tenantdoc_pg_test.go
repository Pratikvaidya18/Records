package platform

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

// sameSession returns a client on e signed in with c's session cookie.
func sameSession(t *testing.T, c *client, e *testEnv) *client {
	t.Helper()
	o := e.client()
	o.csrf, o.org = c.csrf, c.org
	for _, ck := range c.c.Jar.Cookies(mustURL(c.e.http.URL)) {
		o.c.Jar.SetCookies(mustURL(e.http.URL), []*http.Cookie{ck})
	}
	return o
}

// Side stores in records.tenant_doc: two replicas append feedback at the
// same time and none is lost; a weekly-off policy saved on one replica is
// read on the other; a legacy JSON file is imported once.
func TestTenantDocSideStoresAcrossReplicas(t *testing.T) {
	dsn := pgFreshDB(t)
	clock := &testClock{t: time.Now().UTC()}
	a := pgEnv(t, dsn, clock, 0)
	b := pgEnv(t, dsn, clock, 0)
	tag := strconv.FormatInt(time.Now().UnixNano(), 36)
	ca := a.client().mustRegister("side-" + tag + "@example.com")
	cb := sameSession(t, ca, b)
	var wg sync.WaitGroup
	errs := make(chan string, 40)
	for i := 0; i < 10; i++ {
		for k, c := range []*client{ca, cb} {
			wg.Add(1)
			go func(i, k int, c *client) {
				defer wg.Done()
				note := fmt.Sprintf("note %d from replica %d, long enough", i, k)
				if r := c.do("POST", "/output-feedback", map[string]any{"moment": "produced", "useful": "change", "note": note}); r.Status != http.StatusCreated {
					errs <- fmt.Sprintf("feedback %d/%d: %d %s", k, i, r.Status, r.Body)
				}
			}(i, k, c)
		}
	}
	wg.Wait()
	close(errs)
	for e := range errs {
		t.Error(e)
	}
	for name, c := range map[string]*client{"a": ca, "b": cb} {
		got := c.do("GET", "/output-feedback", nil)
		if n := len(got.json(t)["items"].([]any)); n != 20 {
			t.Fatalf("%s lists %d feedback notes, want 20", name, n)
		}
	}
	if r := ca.do("PUT", "/weekly-off", map[string]any{"grain": "company", "pattern": "6-day", "day": "sunday"}); r.Status != http.StatusOK {
		t.Fatalf("weekly-off put: %d %s", r.Status, r.Body)
	}
	if r := cb.do("GET", "/weekly-off", nil); r.Status != http.StatusOK || r.json(t)["pattern"] != "6-day" {
		t.Fatalf("weekly-off on b: %d %s", r.Status, r.Body)
	}
	// nothing was written under DataDir
	if _, err := os.Stat(filepath.Join(a.dir, "weekly-off", ca.org+".json")); err == nil {
		t.Error("weekly-off file written although Postgres is configured")
	}
	// a legacy file (pre-split release) for another org is imported once
	other := b.client().mustRegister("legacy-" + tag + "@example.com")
	p := filepath.Join(b.dir, "feedback", other.org+".json")
	_ = os.MkdirAll(filepath.Dir(p), 0o750)
	if err := os.WriteFile(p, []byte(`[{"id":"old1","org_id":"`+other.org+`","moment":"produced","useful":"yes","by_name":"Old","at":"2026-12-01T10:00:00Z"}]`), 0o640); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2; i++ {
		got := other.do("GET", "/output-feedback", nil)
		items := got.json(t)["items"].([]any)
		if len(items) != 1 || !strings.Contains(string(got.Body), "old1") {
			t.Fatalf("legacy import pass %d: %s", i, got.Body)
		}
	}
	if r := other.do("POST", "/output-feedback", map[string]any{"moment": "produced", "useful": "yes"}); r.Status != http.StatusCreated {
		t.Fatalf("append after import: %d %s", r.Status, r.Body)
	}
	if n := len(sameSession(t, other, a).do("GET", "/output-feedback", nil).json(t)["items"].([]any)); n != 2 {
		t.Fatalf("after import and append, a lists %d, want 2", n)
	}
}

func TestTenantDocTenantIsolation(t *testing.T) {
	dsn := pgFreshDB(t)
	clock := &testClock{t: time.Now().UTC()}
	a := pgEnv(t, dsn, clock, 0)
	tag := strconv.FormatInt(time.Now().UnixNano(), 36)
	c1 := a.client().mustRegister("td1-" + tag + "@example.com")
	c2 := a.client().mustRegister("td2-" + tag + "@example.com")
	for _, c := range []*client{c1, c2} {
		if r := c.do("POST", "/output-feedback", map[string]any{"moment": "produced", "useful": "yes"}); r.Status != http.StatusCreated {
			t.Fatalf("feedback: %d", r.Status)
		}
	}
	pool := a.srv.repo.(*FileStore).postgres().Pool()
	ctx := context.Background()
	for _, q := range []string{
		"DO $$ BEGIN IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'records_rls_probe') THEN CREATE ROLE records_rls_probe NOLOGIN NOBYPASSRLS; END IF; END $$",
		"GRANT USAGE ON SCHEMA records TO records_rls_probe",
		"GRANT SELECT, INSERT, UPDATE, DELETE ON records.tenant_doc TO records_rls_probe",
	} {
		if _, err := pool.Exec(ctx, q); err != nil {
			t.Fatal(err)
		}
	}
	// tenant 1's rows as the owner sees them: its feedback and, since alerts
	// moved per tenant, its alerts row (the welcome letter's outbox entry).
	var want, feedback int
	if err := pool.QueryRow(ctx, "SELECT count(*)::int, count(*) FILTER (WHERE kind = 'feedback')::int FROM records.tenant_doc WHERE tenant_id = $1", c1.org).Scan(&want, &feedback); err != nil {
		t.Fatal(err)
	}
	if feedback != 1 {
		t.Fatalf("tenant 1 has %d feedback rows, want 1", feedback)
	}
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	if _, err := tx.Exec(ctx, "SET LOCAL ROLE records_rls_probe"); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, "SELECT set_config('records.tenant', $1, true)", c1.org); err != nil {
		t.Fatal(err)
	}
	var mine, theirs int
	if err := tx.QueryRow(ctx, "SELECT count(*) FILTER (WHERE tenant_id = $1)::int, count(*) FILTER (WHERE tenant_id <> $1)::int FROM records.tenant_doc", c1.org).Scan(&mine, &theirs); err != nil {
		t.Fatal(err)
	}
	if mine != want || theirs != 0 {
		t.Fatalf("tenant 1 sees %d own and %d other tenant_doc rows", mine, theirs)
	}
	if _, err := tx.Exec(ctx, "INSERT INTO records.tenant_doc (tenant_id, kind, key, body) VALUES ($1, 'feedback', 'x', '[]')", c2.org); err == nil {
		t.Fatal("wrote a tenant_doc row for another tenant")
	}
}
