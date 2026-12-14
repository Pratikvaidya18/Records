package platform

import (
	"context"
	"net/http"
	"strconv"
	"testing"
	"time"
)

func docSection(t *testing.T, e *testEnv, path ...string) string {
	t.Helper()
	pool := e.srv.repo.(*FileStore).postgres().Pool()
	var v string
	if err := pool.QueryRow(context.Background(), "SELECT COALESCE(body #> $1::text[], 'null'::jsonb)::text FROM records.platform_document WHERE id = 'state'", path).Scan(&v); err != nil {
		t.Fatal(err)
	}
	return v
}

func countRows(t *testing.T, e *testEnv, q string, args ...any) int {
	t.Helper()
	var n int
	if err := e.srv.repo.(*FileStore).postgres().Pool().QueryRow(context.Background(), q, args...).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

// (e)1: sign-in writes records.user_session and records.work_context, not the
// document; another replica lists and revokes them.
func TestSessionsAndContextsLiveInTables(t *testing.T) {
	dsn := pgFreshDB(t)
	clock := &testClock{t: time.Now().UTC()}
	a := pgEnv(t, dsn, clock, 0)
	b := pgEnv(t, dsn, clock, 0)
	email := "sess-" + strconv.FormatInt(time.Now().UnixNano(), 36) + "@example.com"
	c := a.client().mustRegister(email)
	revBefore := countRows(t, a, "SELECT revision::int FROM records.platform_document WHERE id = 'state'")
	second := b.client()
	if r := second.do("POST", "/auth/login", map[string]any{"email": email, "password": "correct horse battery"}); r.Status != http.StatusOK {
		t.Fatalf("login on b: %d %s", r.Status, r.Body)
	}
	// Before the split a sign-in saved the document 3 times (last-login
	// timestamp, session, work context). Now it saves it not at all.
	if got := countRows(t, a, "SELECT revision::int FROM records.platform_document WHERE id = 'state'"); got != revBefore {
		t.Errorf("sign-in document saves: revision %d -> %d, want none", revBefore, got)
	}
	if s := docSection(t, a, "sessions"); s != "{}" && s != "null" {
		t.Errorf("document still carries sessions: %.200s", s)
	}
	if s := docSection(t, a, "org2", "contexts"); s != "{}" && s != "null" {
		t.Errorf("document still carries work contexts: %.200s", s)
	}
	u, err := a.srv.repo.UserByEmail(email)
	if err != nil {
		t.Fatal(err)
	}
	if n := countRows(t, a, "SELECT count(*)::int FROM records.user_session WHERE user_id = $1", u.ID); n != 2 {
		t.Fatalf("user_session rows %d, want 2", n)
	}
	if n := countRows(t, a, "SELECT count(*)::int FROM records.work_context WHERE user_id = $1 AND session_id <> ''", u.ID); n < 1 {
		t.Fatalf("work_context rows %d", n)
	}
	// a lists both sessions; revoke-all from b keeps only b's own
	if list, err := a.srv.repo.ListUserSessions(u.ID); err != nil || len(list) != 2 {
		t.Fatalf("list on a: %v %d", err, len(list))
	}
	if r := second.do("GET", "/me", nil); r.Status != http.StatusOK {
		t.Fatalf("me on b: %d", r.Status)
	}
	second.csrf = second.do("GET", "/me", nil).json(t)["csrf"].(string)
	if r := second.do("POST", "/auth/sessions/revoke-all", nil); r.Status != http.StatusOK {
		t.Fatalf("revoke-all on b: %d %s", r.Status, r.Body)
	}
	if r := c.do("GET", "/me", nil); r.Status != http.StatusUnauthorized {
		t.Fatalf("revoked session on a still works: %d", r.Status)
	}
	if n := countRows(t, a, "SELECT count(*)::int FROM records.user_session WHERE user_id = $1", u.ID); n != 1 {
		t.Fatalf("after revoke-all: %d rows", n)
	}
	if n := countRows(t, a, "SELECT count(*)::int FROM records.work_context WHERE user_id = $1 AND session_id <> '' AND session_id NOT IN (SELECT id FROM records.user_session)", u.ID); n != 0 {
		t.Fatalf("contexts of revoked sessions left: %d", n)
	}
}

// An older document that still has sessions and contexts is copied into the
// tables once (keyed by id, idempotent) and the sections leave the document.
func TestSessionSectionsBackfillFromOldDocument(t *testing.T) {
	dsn := pgFreshDB(t)
	clock := &testClock{t: time.Now().UTC()}
	a := pgEnv(t, dsn, clock, 0)
	email := "old-" + strconv.FormatInt(time.Now().UnixNano(), 36) + "@example.com"
	a.client().mustRegister(email)
	u, err := a.srv.repo.UserByEmail(email)
	if err != nil {
		t.Fatal(err)
	}
	pool := a.srv.repo.(*FileStore).postgres().Pool()
	ctx := context.Background()
	exp := clock.Now().Add(time.Hour).UTC().Format(time.RFC3339Nano)
	old := clock.Now().Add(-time.Hour).UTC().Format(time.RFC3339Nano)
	// as a pre-split release wrote it: one live and one expired session, one context
	if _, err := pool.Exec(ctx, `UPDATE records.platform_document SET revision = revision + 1, body = jsonb_set(jsonb_set(body, '{sessions}', jsonb_build_object(
		'oldlive', jsonb_build_object('hash','oldlive','user_id',$1::text,'org_id',$2::text,'csrf','c','created_at',$4::text,'expires_at',$3::text),
		'olddead', jsonb_build_object('hash','olddead','user_id',$1::text,'org_id',$2::text,'csrf','c','created_at',$4::text,'expires_at',$4::text))),
		'{org2,contexts}', jsonb_build_object($1::text || '|' || $2::text || '|oldlive', jsonb_build_object('org_id',$2::text,'user_id',$1::text,'session','oldlive','entity_id','','location_ids','[]'::jsonb,'period','2026-08','updated_at',$4::text)))
		WHERE id = 'state'`, u.ID, u.OrgID, exp, old); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2; i++ { // twice: idempotent
		b := pgEnv(t, dsn, clock, 0)
		if n := countRows(t, b, "SELECT count(*)::int FROM records.user_session WHERE id = 'oldlive'"); n != 1 {
			t.Fatalf("open %d: live session copied %d times", i, n)
		}
		if n := countRows(t, b, "SELECT count(*)::int FROM records.user_session WHERE id = 'olddead'"); n != 0 {
			t.Fatalf("expired session copied")
		}
		if n := countRows(t, b, "SELECT count(*)::int FROM records.work_context WHERE session_id = 'oldlive'"); n != 1 {
			t.Fatalf("open %d: context rows %d", i, n)
		}
		if s := docSection(t, b, "sessions"); s != "{}" {
			t.Fatalf("sessions left in the document: %s", s)
		}
		c, ok, err := b.srv.repo.SessionWorkContext(u.OrgID, u.ID, "oldlive")
		if err != nil || !ok || c.Period != "2026-08" {
			t.Fatalf("copied context: %+v %v %v", c, ok, err)
		}
	}
}

// Row security on the moved tables: a role without BYPASSRLS sees and writes
// only the tenant set in records.tenant.
func TestDocsplitTablesTenantIsolation(t *testing.T) {
	dsn := pgFreshDB(t)
	clock := &testClock{t: time.Now().UTC()}
	a := pgEnv(t, dsn, clock, 0)
	tag := strconv.FormatInt(time.Now().UnixNano(), 36)
	a.client().mustRegister("iso1-" + tag + "@example.com")
	a.client().mustRegister("iso2-" + tag + "@example.com")
	u1, _ := a.srv.repo.UserByEmail("iso1-" + tag + "@example.com")
	u2, _ := a.srv.repo.UserByEmail("iso2-" + tag + "@example.com")
	pool := a.srv.repo.(*FileStore).postgres().Pool()
	ctx := context.Background()
	for _, q := range []string{
		"DO $$ BEGIN IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'records_rls_probe') THEN CREATE ROLE records_rls_probe NOLOGIN NOBYPASSRLS; END IF; END $$",
		"GRANT USAGE ON SCHEMA records TO records_rls_probe",
		"GRANT SELECT, INSERT, UPDATE, DELETE ON records.user_session, records.work_context TO records_rls_probe",
	} {
		if _, err := pool.Exec(ctx, q); err != nil {
			t.Fatal(err)
		}
	}
	for _, table := range []string{"user_session", "work_context"} {
		tx, err := pool.Begin(ctx)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := tx.Exec(ctx, "SET LOCAL ROLE records_rls_probe"); err != nil {
			t.Fatal(err)
		}
		if _, err := tx.Exec(ctx, "SELECT set_config('records.tenant', $1, true)", u1.OrgID); err != nil {
			t.Fatal(err)
		}
		var mine, theirs int
		_ = tx.QueryRow(ctx, "SELECT count(*) FILTER (WHERE tenant_id = $1)::int, count(*) FILTER (WHERE tenant_id <> $1)::int FROM records."+table, u1.OrgID).Scan(&mine, &theirs)
		if mine == 0 || theirs != 0 {
			t.Errorf("%s: tenant 1 sees %d own and %d other rows", table, mine, theirs)
		}
		var ins string
		if table == "user_session" {
			ins = "INSERT INTO records.user_session (id, user_id, tenant_id, expires_at) VALUES ('probe-" + tag + "', '" + u2.ID + "', '" + u2.OrgID + "', now() + interval '1 hour')"
		} else {
			ins = "INSERT INTO records.work_context (tenant_id, key, user_id, detail, updated_at) VALUES ('" + u2.OrgID + "', 'probe', '" + u2.ID + "', '{}', now())"
		}
		if _, err := tx.Exec(ctx, ins); err == nil {
			t.Errorf("%s: wrote a row for another tenant", table)
		}
		_ = tx.Rollback(ctx)
	}
}

// Removing an org from the document removes its work_context rows (the
// Karma desk clean-up drops invented companies this way).
func TestOrgRemovalDropsWorkContexts(t *testing.T) {
	dsn := pgFreshDB(t)
	clock := &testClock{t: time.Now().UTC()}
	a := pgEnv(t, dsn, clock, 0)
	tag := strconv.FormatInt(time.Now().UnixNano(), 36)
	a.client().mustRegister("drop-" + tag + "@example.com")
	keep := a.client().mustRegister("keep-" + tag + "@example.com")
	u, _ := a.srv.repo.UserByEmail("drop-" + tag + "@example.com")
	if n := countRows(t, a, "SELECT count(*)::int FROM records.work_context WHERE tenant_id = $1", u.OrgID); n == 0 {
		t.Fatal("no work context to drop")
	}
	f := a.srv.repo.(*FileStore)
	if err := f.mutate(func(st *fileState) (func(), error) { dropOrg(st, u.OrgID); return nil, nil }); err != nil {
		t.Fatal(err)
	}
	if n := countRows(t, a, "SELECT count(*)::int FROM records.work_context WHERE tenant_id = $1", u.OrgID); n != 0 {
		t.Fatalf("work_context rows left for the removed org: %d", n)
	}
	if n := countRows(t, a, "SELECT count(*)::int FROM records.work_context WHERE tenant_id = $1", keep.org); n == 0 {
		t.Fatal("another org's work context was dropped")
	}
}

// (e)2: the last sign-in is stored on the user row, read by the other
// replica, and a later document save does not put an older value back.
func TestLastLoginStoredOnUserRow(t *testing.T) {
	dsn := pgFreshDB(t)
	clock := &testClock{t: time.Now().UTC().Truncate(time.Second)}
	a := pgEnv(t, dsn, clock, 0)
	b := pgEnv(t, dsn, clock, 0)
	email := "last-" + strconv.FormatInt(time.Now().UnixNano(), 36) + "@example.com"
	admin := a.client().mustRegister(email)
	clock.Advance(time.Hour)
	at := clock.Now().UTC()
	if r := b.client().do("POST", "/auth/login", map[string]any{"email": email, "password": "correct horse battery"}); r.Status != http.StatusOK {
		t.Fatalf("login: %d %s", r.Status, r.Body)
	}
	check := func(when string) {
		t.Helper()
		u, err := a.srv.repo.UserByEmail(email)
		if err != nil {
			t.Fatal(err)
		}
		if u.LastLoginAt == nil || !u.LastLoginAt.Equal(at) {
			t.Fatalf("%s: last login %v, want %v", when, u.LastLoginAt, at)
		}
	}
	check("after sign-in on b")
	// an unrelated document save on a (a new member) re-projects every user
	if r := admin.do("POST", "/members", map[string]any{"email": "x" + email, "name": "X", "role": "preparer", "initial_password": "initial password 1"}); r.Status != http.StatusCreated {
		t.Fatalf("member: %d %s", r.Status, r.Body)
	}
	check("after a document save")
}
