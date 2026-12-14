package platform

import (
	"context"
	"encoding/json"
	"fmt"
	"sync"
	"testing"
	"time"
)

// Alerts per tenant: concurrent writes from two replicas all land, each
// replica reads the other's writes, and one tenant never sees another's.
func TestAlertsStoreSharedAcrossReplicas(t *testing.T) {
	dsn := pgFreshDB(t)
	clock := &testClock{t: time.Now().UTC()}
	a := pgEnv(t, dsn, clock, 0)
	b := pgEnv(t, dsn, clock, 0)
	org, other := newID("org_"), newID("org_")
	sa, err := a.srv.alertsStore(org)
	if err != nil {
		t.Fatal(err)
	}
	sb, _ := b.srv.alertsStore(org)
	if _, ok := sa.(*alertsTenant); !ok {
		t.Fatalf("alerts store %T, want the per-tenant Postgres store", sa)
	}
	so, _ := b.srv.alertsStore(other)
	var wg sync.WaitGroup
	for i := 0; i < 20; i++ {
		st := []alertsRepo{sa, sb}[i%2]
		wg.Add(1)
		go func(i int, st alertsRepo) {
			defer wg.Done()
			id := fmt.Sprintf("obx_%d", i)
			if err := st.mutate(func(x *alertsState) error {
				x.Outbox[id] = OutboxMessage{ID: id, OrgID: org}
				return nil
			}); err != nil {
				t.Errorf("mutate %d: %v", i, err)
			}
		}(i, st)
	}
	wg.Wait()
	if err := so.mutate(func(x *alertsState) error {
		x.Outbox["obx_other"] = OutboxMessage{ID: "obx_other", OrgID: other}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	for name, st := range map[string]alertsRepo{"a": sa, "b": sb} {
		n, leak := 0, 0
		st.read(func(x *alertsState) {
			for _, m := range x.Outbox {
				if m.OrgID == org {
					n++
				} else {
					leak++
				}
			}
		})
		if n != 20 || leak != 0 {
			t.Fatalf("%s reads %d of 20 outbox messages and %d of another tenant", name, n, leak)
		}
	}
	// a second read on an unchanged row is served from the cache and is equal
	n := 0
	sa.read(func(x *alertsState) { n = len(x.Outbox) })
	if n != 20 {
		t.Fatalf("cached read sees %d", n)
	}
}

// An ICS token created on one replica is resolved on the other before any
// tenant is known; revoking it removes it from the index.
func TestAlertsTokenLookupAcrossReplicas(t *testing.T) {
	dsn := pgFreshDB(t)
	clock := &testClock{t: time.Now().UTC()}
	a := pgEnv(t, dsn, clock, 0)
	b := pgEnv(t, dsn, clock, 0)
	org := newID("org_")
	sa, _ := a.srv.alertsStore(org)
	h := sha256Hex([]byte("tok-" + org))
	if err := sa.mutate(func(x *alertsState) error {
		x.Tokens[h] = ICSToken{Hash: h, OrgID: org, UserID: "usr_x"}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if got := b.srv.alertsTokenOrg(h); got != org {
		t.Fatalf("replica b resolves the token to %q, want %q", got, org)
	}
	if got := b.srv.alertsTokenOrg(sha256Hex([]byte("nope"))); got != "" {
		t.Fatalf("unknown token resolves to %q", got)
	}
	if err := sa.mutate(func(x *alertsState) error { delete(x.Tokens, h); return nil }); err != nil {
		t.Fatal(err)
	}
	if got := b.srv.alertsTokenOrg(h); got != "" {
		t.Fatalf("revoked token still resolves to %q", got)
	}
}

// The earlier global row (records.global_doc kind 'alerts') is imported per
// tenant, keeping only that tenant's entries, once.
func TestAlertsImportFromGlobalRow(t *testing.T) {
	dsn := pgFreshDB(t)
	clock := &testClock{t: time.Now().UTC()}
	a := pgEnv(t, dsn, clock, 0)
	o1, o2 := newID("org_"), newID("org_")
	h1 := sha256Hex([]byte("t1" + o1))
	all := newAlertsState()
	all.Settings[o1] = ReminderSettings{OrgID: o1, Version: 3}
	all.Settings[o2] = ReminderSettings{OrgID: o2, Version: 5}
	all.Prefs[o1+"|u1"] = ReminderPrefs{OrgID: o1, UserID: "u1", Email: true}
	all.Outbox["m1"] = OutboxMessage{ID: "m1", OrgID: o1}
	all.Outbox["m2"] = OutboxMessage{ID: "m2", OrgID: o2}
	all.Sent["s1"] = SentReminder{Key: "s1", OrgID: o1}
	all.Tokens[h1] = ICSToken{Hash: h1, OrgID: o1}
	all.Runs = []ReminderRun{{ID: "r1", OrgID: o1}, {ID: "r2", OrgID: o2}}
	all.Templates[o1+"|welcome"] = storedLetter{Subject: "Hi"}
	body, _ := json.Marshal(&all)
	pool := a.srv.repo.(*FileStore).postgres().Pool()
	if _, err := pool.Exec(context.Background(), "INSERT INTO records.global_doc (kind, body) VALUES ('alerts', $1::jsonb) ON CONFLICT (kind) DO UPDATE SET body = EXCLUDED.body", body); err != nil {
		t.Fatal(err)
	}
	if got := a.srv.alertsTokenOrg(h1); got != "" {
		t.Fatalf("token resolves before its tenant was imported: %q", got)
	}
	s1, _ := a.srv.alertsStore(o1)
	var got alertsState
	s1.read(func(x *alertsState) { got = *x })
	if got.Settings[o1].Version != 3 || len(got.Settings) != 1 || len(got.Prefs) != 1 || len(got.Outbox) != 1 ||
		len(got.Sent) != 1 || len(got.Tokens) != 1 || len(got.Runs) != 1 || len(got.Templates) != 1 {
		t.Fatalf("tenant 1 import: %+v", got)
	}
	if a.srv.alertsTokenOrg(h1) != o1 {
		t.Fatal("imported token is not indexed")
	}
	// a change after the import is not undone by a second import attempt
	if err := s1.mutate(func(x *alertsState) error { delete(x.Outbox, "m1"); return nil }); err != nil {
		t.Fatal(err)
	}
	b := pgEnv(t, dsn, clock, 0)
	s1b, _ := b.srv.alertsStore(o1)
	n := -1
	s1b.read(func(x *alertsState) { n = len(x.Outbox) })
	if n != 0 {
		t.Fatalf("re-import restored a deleted message (outbox %d)", n)
	}
	s2, _ := b.srv.alertsStore(o2)
	s2.read(func(x *alertsState) { got = *x })
	if got.Settings[o2].Version != 5 || len(got.Outbox) != 1 || len(got.Tokens) != 0 || len(got.Runs) != 1 || len(got.Templates) != 0 {
		t.Fatalf("tenant 2 import: %+v", got)
	}
}

func TestAlertsTablesTenantIsolation(t *testing.T) {
	dsn := pgFreshDB(t)
	clock := &testClock{t: time.Now().UTC()}
	a := pgEnv(t, dsn, clock, 0)
	o1, o2 := newID("org_"), newID("org_")
	for _, o := range []string{o1, o2} {
		st, _ := a.srv.alertsStore(o)
		h := sha256Hex([]byte(o))
		if err := st.mutate(func(x *alertsState) error { x.Tokens[h] = ICSToken{Hash: h, OrgID: o}; return nil }); err != nil {
			t.Fatal(err)
		}
	}
	pool := a.srv.repo.(*FileStore).postgres().Pool()
	ctx := context.Background()
	for _, q := range []string{
		"DO $$ BEGIN IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'records_rls_probe') THEN CREATE ROLE records_rls_probe NOLOGIN NOBYPASSRLS; END IF; END $$",
		"GRANT USAGE ON SCHEMA records TO records_rls_probe",
		"GRANT SELECT, INSERT ON records.alert_token, records.tenant_doc TO records_rls_probe",
	} {
		if _, err := pool.Exec(ctx, q); err != nil {
			t.Fatal(err)
		}
	}
	for _, c := range []struct{ count, ins string }{
		{"SELECT count(*) FILTER (WHERE tenant_id = $1)::int, count(*) FILTER (WHERE tenant_id <> $1)::int FROM records.alert_token",
			"INSERT INTO records.alert_token (hash, tenant_id) VALUES ('x', '" + o2 + "')"},
		{"SELECT count(*) FILTER (WHERE tenant_id = $1)::int, count(*) FILTER (WHERE tenant_id <> $1)::int FROM records.tenant_doc WHERE kind = 'alerts'",
			"INSERT INTO records.tenant_doc (tenant_id, kind, key, body) VALUES ('" + o2 + "', 'alerts', 'x', '{}')"},
	} {
		tx, err := pool.Begin(ctx)
		if err != nil {
			t.Fatal(err)
		}
		_, _ = tx.Exec(ctx, "SET LOCAL ROLE records_rls_probe")
		_, _ = tx.Exec(ctx, "SELECT set_config('records.tenant', $1, true)", o1)
		var mine, theirs int
		if err := tx.QueryRow(ctx, c.count, o1).Scan(&mine, &theirs); err != nil {
			t.Fatal(err)
		}
		if mine != 1 || theirs != 0 {
			t.Errorf("%s: tenant 1 sees %d own and %d other rows", c.count, mine, theirs)
		}
		if _, err := tx.Exec(ctx, c.ins); err == nil {
			t.Errorf("wrote a row for another tenant: %s", c.ins)
		}
		_ = tx.Rollback(ctx)
	}
}
