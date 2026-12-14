package platform

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"sync"
	"testing"
	"time"
)

// Two replicas append to one org's audit chain at the same time: one chain,
// seq 1..N, verifiable on both.
func TestAuditChainSharedAcrossReplicas(t *testing.T) {
	dsn := pgFreshDB(t)
	clock := &testClock{t: time.Now().UTC()}
	a := pgEnv(t, dsn, clock, 0)
	b := pgEnv(t, dsn, clock, 0)
	org := newID("org_")
	when := time.Date(2026, 12, 14, 8, 0, 0, 0, time.UTC)
	var wg sync.WaitGroup
	for i := 0; i < 30; i++ {
		l := []*auditLog{a.srv.auditLog(), b.srv.auditLog()}[i%2]
		wg.Add(1)
		go func(i int, l *auditLog) {
			defer wg.Done()
			if _, err := l.append(AuditEntry{Time: when, OrgID: org, Method: "POST", Route: fmt.Sprintf("/x/%d", i), Status: 200}); err != nil {
				t.Errorf("append %d: %v", i, err)
			}
		}(i, l)
	}
	wg.Wait()
	for name, l := range map[string]*auditLog{"a": a.srv.auditLog(), "b": b.srv.auditLog()} {
		v := l.verify(org, "2026-12")
		if !v.OK || v.Lines != 30 {
			t.Fatalf("%s verify: %+v", name, v)
		}
		if ms := l.months(org); len(ms) != 1 || ms[0] != "2026-12" {
			t.Fatalf("%s months %v", name, ms)
		}
		found := false
		for _, o := range l.orgs() {
			found = found || o == org
		}
		if !found {
			t.Fatalf("%s orgs misses %s", name, org)
		}
	}
	// the table is append-only
	pool := a.srv.repo.(*FileStore).postgres().Pool()
	if _, err := pool.Exec(context.Background(), "UPDATE records.admin_audit_event SET line = line WHERE tenant_id = $1", org); err == nil {
		t.Fatal("admin_audit_event accepted an UPDATE")
	}
}

// An existing chain file is imported byte for byte: it verifies, appends
// continue the same chain, and a file that was already tampered with still
// fails verification after the import.
func TestAuditChainLegacyImport(t *testing.T) {
	dsn := pgFreshDB(t)
	clock := &testClock{t: time.Now().UTC()}
	good, bad := newID("org_"), newID("org_")
	when := time.Date(2026, 11, 3, 8, 0, 0, 0, time.UTC)
	dir := t.TempDir()
	fl := newAuditLog(dir) // a pre-split release writing files
	for i := 0; i < 5; i++ {
		for _, org := range []string{good, bad} {
			if _, err := fl.append(AuditEntry{Time: when, OrgID: org, Method: "POST", Route: "/r", Status: 200, SubjectID: strconv.Itoa(i)}); err != nil {
				t.Fatal(err)
			}
		}
	}
	if !fl.verify(good, "2026-11").OK || !fl.verify(bad, "2026-11").OK {
		t.Fatal("file chains do not verify before the import")
	}
	// tamper with a line of the bad org's file (change subject 2 to 9)
	p := filepath.Join(dir, "audit", bad, "2026-11.jsonl")
	raw, _ := os.ReadFile(p)
	raw2 := bytes.Replace(raw, []byte(`"subject_id":"2"`), []byte(`"subject_id":"9"`), 1)
	if bytes.Equal(raw, raw2) {
		t.Fatal("tamper target not found")
	}
	if err := os.WriteFile(p, raw2, 0o600); err != nil {
		t.Fatal(err)
	}
	if fl.verify(bad, "2026-11").OK {
		t.Fatal("file verify misses the tampered line")
	}
	srv, err := NewServer(Config{DataDir: dir, Clock: clock.Now, TestModePayments: true, DatabaseURL: dsn}, newFakeLib(), &fakeRenderer{}, fakeCompliance{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { srv.Close(); srv.repo.(*FileStore).postgres().Close() })
	l := srv.auditLog()
	if v := l.verify(good, "2026-11"); !v.OK || v.Lines != 5 {
		t.Fatalf("imported good chain: %+v", v)
	}
	if _, err := l.append(AuditEntry{Time: when, OrgID: good, Method: "POST", Route: "/after", Status: 200}); err != nil {
		t.Fatal(err)
	}
	if v := l.verify(good, "2026-11"); !v.OK || v.Lines != 6 {
		t.Fatalf("after append: %+v", v)
	}
	if v := l.verify(bad, "2026-11"); v.OK {
		t.Fatalf("tampered file verifies after the import: %+v", v)
	}
	// raw export matches the original file bytes plus the new line
	orig, _ := os.ReadFile(filepath.Join(dir, "audit", good, "2026-11.jsonl"))
	got, err := l.rawFile(good, "2026-11")
	if err != nil || len(got) <= len(orig) || string(got[:len(orig)]) != string(orig) {
		t.Fatalf("raw export does not start with the original file bytes (%v)", err)
	}
}

func TestAuditTablesTenantIsolation(t *testing.T) {
	dsn := pgFreshDB(t)
	clock := &testClock{t: time.Now().UTC()}
	a := pgEnv(t, dsn, clock, 0)
	o1, o2 := newID("org_"), newID("org_")
	when := time.Date(2026, 12, 14, 8, 0, 0, 0, time.UTC)
	for _, o := range []string{o1, o2} {
		if _, err := a.srv.auditLog().append(AuditEntry{Time: when, OrgID: o, Method: "POST", Route: "/r", Status: 200}); err != nil {
			t.Fatal(err)
		}
	}
	pool := a.srv.repo.(*FileStore).postgres().Pool()
	ctx := context.Background()
	for _, q := range []string{
		"DO $$ BEGIN IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'records_rls_probe') THEN CREATE ROLE records_rls_probe NOLOGIN NOBYPASSRLS; END IF; END $$",
		"GRANT USAGE ON SCHEMA records TO records_rls_probe",
		"GRANT SELECT, INSERT ON records.admin_audit_event, records.admin_audit_head TO records_rls_probe",
	} {
		if _, err := pool.Exec(ctx, q); err != nil {
			t.Fatal(err)
		}
	}
	for _, table := range []string{"admin_audit_event", "admin_audit_head"} {
		tx, err := pool.Begin(ctx)
		if err != nil {
			t.Fatal(err)
		}
		_, _ = tx.Exec(ctx, "SET LOCAL ROLE records_rls_probe")
		_, _ = tx.Exec(ctx, "SELECT set_config('records.tenant', $1, true)", o1)
		var mine, theirs int
		if err := tx.QueryRow(ctx, "SELECT count(*) FILTER (WHERE tenant_id = $1)::int, count(*) FILTER (WHERE tenant_id <> $1)::int FROM records."+table, o1).Scan(&mine, &theirs); err != nil {
			t.Fatal(err)
		}
		if mine != 1 || theirs != 0 {
			t.Errorf("%s: tenant 1 sees %d own and %d other rows", table, mine, theirs)
		}
		ins := "INSERT INTO records.admin_audit_head (tenant_id, month, seq, last) VALUES ('" + o2 + "', '2026-01', 1, 'x')"
		if table == "admin_audit_event" {
			ins = "INSERT INTO records.admin_audit_event (tenant_id, month, seq, line) VALUES ('" + o2 + "', '2026-01', 1, '{}')"
		}
		if _, err := tx.Exec(ctx, ins); err == nil {
			t.Errorf("%s: wrote a row for another tenant", table)
		}
		_ = tx.Rollback(ctx)
	}
}
