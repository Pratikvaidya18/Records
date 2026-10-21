// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"os"
	"testing"
	"time"
)

// pgTestStore returns a PostgreSQL configuration for tests that need a real
// database whatever store the suite runs on (RECORDS_TEST_PG_DSN_FILE, else
// RECORDS_PG_DSN_FILE); the test is skipped, saying so, when none is set.
func pgTestStore(t *testing.T, namespace string) StoreConfig {
	t.Helper()
	f := os.Getenv("RECORDS_TEST_PG_DSN_FILE")
	if f == "" {
		f = os.Getenv("RECORDS_PG_DSN_FILE")
	}
	if f == "" {
		t.Skip("PostgreSQL not available: set RECORDS_TEST_PG_DSN_FILE to run this test")
	}
	sc, err := StoreConfigFromEnv(func(k string) string {
		switch k {
		case "RECORDS_STORE":
			return "postgres"
		case "RECORDS_PG_DSN_FILE":
			return f
		case "RECORDS_PG_NAMESPACE":
			return namespace
		}
		return ""
	})
	if err != nil {
		t.Fatal(err)
	}
	sc.LeaseWait = 5 * time.Second
	return sc
}

func pgRandomNamespace() string {
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	return "m" + hex.EncodeToString(b)
}

// Two servers cannot own one namespace at once.
func TestPGNamespaceSingleWriter(t *testing.T) {
	sc := pgTestStore(t, pgRandomNamespace())
	sc.LeaseWait = time.Second
	ctx := context.Background()
	a, err := openPGDocs(ctx, sc, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer a.close()
	if _, err := openPGDocs(ctx, sc, t.TempDir()); err == nil {
		t.Fatal("second owner of the namespace accepted")
	}
}

// Row-level security: a connection that does not name a tenant sees nothing.
func TestPGRowLevelSecurity(t *testing.T) {
	sc := pgTestStore(t, pgRandomNamespace())
	ctx := context.Background()
	d, err := openPGDocs(ctx, sc, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer d.close()
	if err := d.WriteDoc("readiness/org_aaaa1111.json", []byte(`{}`)); err != nil {
		t.Fatal(err)
	}
	conn, err := d.pool.Acquire(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Release()
	tx, err := conn.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	count := func(org string) int {
		if _, err := tx.Exec(ctx, "SELECT set_config('records.org_id', $1, true)", org); err != nil {
			t.Fatal(err)
		}
		var n int
		if err := tx.QueryRow(ctx, "SELECT count(*) FROM records_platform.documents WHERE ns = $1", d.ns).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	if n := count(""); n != 0 {
		t.Errorf("no tenant set: %d rows visible", n)
	}
	if n := count("org_other999"); n != 0 {
		t.Errorf("other tenant: %d rows visible", n)
	}
	if n := count("org_aaaa1111"); n != 1 {
		t.Errorf("own tenant: %d rows visible", n)
	}
	if _, err := tx.Exec(ctx, "INSERT INTO records_platform.documents (ns, name, org_id, body, sha256) VALUES ($1, 'x.json', 'org_aaaa1111', '\\x7b7d', repeat('0', 64))", d.ns); err == nil {
		t.Error("a tenant-scoped connection could write")
	}
}

// Forward-only: the applied migration set is recorded with each file's hash.
func TestPGMigrationsRecorded(t *testing.T) {
	sc := pgTestStore(t, pgRandomNamespace())
	ctx := context.Background()
	d, err := openPGDocs(ctx, sc, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer d.close()
	files, err := pgMigrationFiles()
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range files {
		var sha string
		if err := d.pool.QueryRow(ctx, "SELECT sha256 FROM records_platform.schema_migrations WHERE version = $1", m.version).Scan(&sha); err != nil || sha != m.sha {
			t.Errorf("migration %s: recorded %q, file %s (%v)", m.name, sha, m.sha, err)
		}
	}
}

// tamperDoc replaces a stored document or line log behind the server's back
// (tamper-detection tests). On PostgreSQL the append-only trigger must be
// disabled by the table owner to do so, which the test also exercises.
func tamperDoc(t *testing.T, path string, content []byte) {
	t.Helper()
	d, name := docFor(path)
	pg, ok := d.(*pgDocs)
	if !ok {
		if err := os.WriteFile(path, content, 0o600); err != nil {
			t.Fatal(err)
		}
		return
	}
	ctx := context.Background()
	tx, err := pg.pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, "DELETE FROM records_platform.document_lines WHERE ns = $1 AND name = $2", pg.ns, name); err == nil {
		t.Fatal("audit lines could be deleted with the append-only trigger enabled")
	}
	_ = tx.Rollback(ctx)
	tx, err = pg.pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	stmts := []string{"ALTER TABLE records_platform.document_lines DISABLE TRIGGER document_lines_append_only",
		"DELETE FROM records_platform.document_lines WHERE ns = $1 AND name = $2"}
	if _, err := tx.Exec(ctx, stmts[0]); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, stmts[1], pg.ns, name); err != nil {
		t.Fatal(err)
	}
	for i, l := range docLines(content) {
		if _, err := tx.Exec(ctx, "INSERT INTO records_platform.document_lines (ns, name, seq, org_id, body) VALUES ($1, $2, $3, $4, $5)", pg.ns, name, i+1, docOrg(name), l); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := tx.Exec(ctx, "ALTER TABLE records_platform.document_lines ENABLE TRIGGER document_lines_append_only"); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
}
