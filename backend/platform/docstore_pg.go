// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

// PostgreSQL store for the platform state and metadata documents.
//
// Selection: RECORDS_STORE=postgres|file (default file). The DSN is never in
// configuration: RECORDS_PG_DSN_FILE names a secret file (a mounted secret)
// holding it. RECORDS_PG_NAMESPACE separates installations sharing a
// database (default "records").
//
// Start-up runs the embedded forward-only migrations (pgmigrations/*.sql)
// under a PostgreSQL advisory lock, so concurrent starts apply each version
// once. The state is cached in memory by FileStore exactly as with files;
// every mutation writes only the changed entities in one transaction. One
// process owns a namespace at a time (a session advisory lock held for the
// server's life): a second instance on the same namespace fails to start
// instead of overwriting the first one's writes.

import (
	"context"
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"hash/fnv"
	"io/fs"
	"os"
	"path"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

//go:embed pgmigrations/*.sql
var pgMigrationFS embed.FS

// StoreConfig selects the persistence backend.
type StoreConfig struct {
	Kind      string // "file" (default) or "postgres"
	DSN       string // resolved from DSNFile; never logged
	DSNFile   string
	Namespace string
	// NamespaceFromDataDir derives the namespace from DATA_DIR (test suite:
	// one namespace per test server).
	NamespaceFromDataDir bool
	// LeaseWait bounds the wait for the namespace's single-writer lock.
	LeaseWait time.Duration
}

// StoreConfigFromEnv reads RECORDS_STORE, RECORDS_PG_DSN_FILE and
// RECORDS_PG_NAMESPACE. The DSN file is read here; its content is never
// echoed in errors.
func StoreConfigFromEnv(getenv func(string) string) (StoreConfig, error) {
	c := StoreConfig{Kind: strings.TrimSpace(getenv("RECORDS_STORE")), DSNFile: strings.TrimSpace(getenv("RECORDS_PG_DSN_FILE")),
		Namespace: strings.TrimSpace(getenv("RECORDS_PG_NAMESPACE")), NamespaceFromDataDir: getenv("RECORDS_PG_NAMESPACE_FROM_DATA_DIR") == "1"}
	if c.Kind == "" {
		c.Kind = "file"
	}
	switch c.Kind {
	case "file":
		return c, nil
	case "postgres":
	default:
		return c, fmt.Errorf("RECORDS_STORE must be file or postgres, not %q", c.Kind)
	}
	if c.DSNFile == "" {
		return c, errors.New("RECORDS_STORE=postgres needs RECORDS_PG_DSN_FILE (a secret file holding the DSN)")
	}
	b, err := os.ReadFile(c.DSNFile) // #nosec G304 -- operator-configured secret path
	if err != nil {
		return c, fmt.Errorf("read RECORDS_PG_DSN_FILE: %w", err)
	}
	c.DSN = strings.TrimSpace(string(b))
	if c.DSN == "" {
		return c, errors.New("RECORDS_PG_DSN_FILE is empty")
	}
	if c.Namespace == "" {
		c.Namespace = "records"
	}
	return c, nil
}

var pgNamespaceRe = regexp.MustCompile(`^[a-z0-9_-]{1,64}$`)

// pgDocs is the PostgreSQL docStore of one namespace, with the entity table
// API used by FileStore.
type pgDocs struct {
	pool  *pgxpool.Pool
	ns    string
	lease *pgx.Conn
	mu    sync.Mutex // serialises line appends (sequence numbers)
}

// pgPools shares one pool per DSN across servers of the process.
var pgPools sync.Map // dsn → *pgxpool.Pool
var pgPoolMu sync.Mutex
var pgMigrated sync.Map // dsn → bool

func pgPool(ctx context.Context, dsn string) (*pgxpool.Pool, error) {
	pgPoolMu.Lock()
	defer pgPoolMu.Unlock()
	if p, ok := pgPools.Load(dsn); ok {
		return p.(*pgxpool.Pool), nil
	}
	cfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		return nil, errors.New("postgres: invalid DSN") // the DSN may hold a password: never echo it
	}
	if cfg.MaxConns < 8 {
		cfg.MaxConns = 8
	}
	cfg.ConnConfig.RuntimeParams["application_name"] = "records-platform"
	// The service serves every tenant; row-level security requires it to say so.
	cfg.ConnConfig.RuntimeParams["records.org_id"] = "*"
	p, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, fmt.Errorf("postgres: connect: %w", pgRedact(err, dsn))
	}
	if err := p.Ping(ctx); err != nil {
		p.Close()
		return nil, fmt.Errorf("postgres: connect: %w", pgRedact(err, dsn))
	}
	pgPools.Store(dsn, p)
	return p, nil
}

func pgRedact(err error, dsn string) error {
	if err == nil {
		return nil
	}
	msg := err.Error()
	if dsn != "" {
		msg = strings.ReplaceAll(msg, dsn, "<dsn>")
	}
	return errors.New(msg)
}

// openPGDocs connects, migrates and takes the namespace lease.
func openPGDocs(ctx context.Context, c StoreConfig, dataDir string) (*pgDocs, error) {
	ns := c.Namespace
	if c.NamespaceFromDataDir {
		sum := sha256.Sum256([]byte(dataDir))
		ns = "t" + hex.EncodeToString(sum[:12])
	}
	if !pgNamespaceRe.MatchString(ns) {
		return nil, fmt.Errorf("postgres: namespace %q must match %s", ns, pgNamespaceRe)
	}
	pool, err := pgPool(ctx, c.DSN)
	if err != nil {
		return nil, err
	}
	if _, done := pgMigrated.Load(c.DSN); !done {
		if err := pgMigrate(ctx, pool); err != nil {
			return nil, err
		}
		pgMigrated.Store(c.DSN, true)
	}
	d := &pgDocs{pool: pool, ns: ns}
	if err := d.takeLease(ctx, c); err != nil {
		return nil, err
	}
	return d, nil
}

func (d *pgDocs) takeLease(ctx context.Context, c StoreConfig) error {
	cfg, err := pgx.ParseConfig(c.DSN)
	if err != nil {
		return errors.New("postgres: invalid DSN")
	}
	conn, err := pgx.ConnectConfig(ctx, cfg)
	if err != nil {
		return fmt.Errorf("postgres: lease connection: %w", pgRedact(err, c.DSN))
	}
	key := pgLockKey("records.lease." + d.ns)
	wait := c.LeaseWait
	if wait == 0 {
		wait = 30 * time.Second
	}
	deadline := time.Now().Add(wait)
	for {
		var ok bool
		if err := conn.QueryRow(ctx, "SELECT pg_try_advisory_lock($1)", key).Scan(&ok); err != nil {
			conn.Close(ctx)
			return fmt.Errorf("postgres: lease: %w", err)
		}
		if ok {
			d.lease = conn
			return nil
		}
		if time.Now().After(deadline) {
			conn.Close(ctx)
			return fmt.Errorf("postgres: namespace %q is in use by another Records instance", d.ns)
		}
		time.Sleep(200 * time.Millisecond)
	}
}

// close releases the namespace lease (the shared pool stays open).
func (d *pgDocs) close() {
	if d.lease != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = d.lease.Close(ctx) // ending the session releases the advisory lock
		d.lease = nil
	}
}

func pgLockKey(s string) int64 {
	h := fnv.New64a()
	_, _ = h.Write([]byte(s))
	return int64(h.Sum64() & 0x7fffffffffffffff) // #nosec G115 -- masked to 63 bits
}

// pgMigrate applies the embedded migrations in order, each once, under an
// advisory lock. Applied files are recorded with their sha256; a changed
// applied file stops start-up (migrations are forward-only).
func pgMigrate(ctx context.Context, pool *pgxpool.Pool) error {
	conn, err := pool.Acquire(ctx)
	if err != nil {
		return fmt.Errorf("postgres: migrate: %w", err)
	}
	defer conn.Release()
	lock := pgLockKey("records.migrate")
	if _, err := conn.Exec(ctx, "SELECT pg_advisory_lock($1)", lock); err != nil {
		return fmt.Errorf("postgres: migrate lock: %w", err)
	}
	defer func() { _, _ = conn.Exec(context.Background(), "SELECT pg_advisory_unlock($1)", lock) }()
	if _, err := conn.Exec(ctx, `CREATE SCHEMA IF NOT EXISTS records_platform;
CREATE TABLE IF NOT EXISTS records_platform.schema_migrations (version int PRIMARY KEY, name text NOT NULL, sha256 text NOT NULL, applied_at timestamptz NOT NULL DEFAULT now())`); err != nil {
		return fmt.Errorf("postgres: migrate bootstrap: %w", err)
	}
	applied := map[int]string{}
	rows, err := conn.Query(ctx, "SELECT version, sha256 FROM records_platform.schema_migrations")
	if err != nil {
		return fmt.Errorf("postgres: migrate: %w", err)
	}
	for rows.Next() {
		var v int
		var h string
		if err := rows.Scan(&v, &h); err != nil {
			rows.Close()
			return err
		}
		applied[v] = h
	}
	rows.Close()
	files, err := pgMigrationFiles()
	if err != nil {
		return err
	}
	for _, m := range files {
		if h, ok := applied[m.version]; ok {
			if h != m.sha {
				return fmt.Errorf("postgres: applied migration %s was changed (forward-only: add a new file)", m.name)
			}
			continue
		}
		tx, err := conn.Begin(ctx)
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, m.sql); err != nil {
			_ = tx.Rollback(ctx)
			return fmt.Errorf("postgres: migration %s: %w", m.name, err)
		}
		if _, err := tx.Exec(ctx, "INSERT INTO records_platform.schema_migrations (version, name, sha256) VALUES ($1, $2, $3)", m.version, m.name, m.sha); err != nil {
			_ = tx.Rollback(ctx)
			return err
		}
		if err := tx.Commit(ctx); err != nil {
			return fmt.Errorf("postgres: migration %s: %w", m.name, err)
		}
	}
	return nil
}

type pgMigration struct {
	version   int
	name, sql string
	sha       string
}

func pgMigrationFiles() ([]pgMigration, error) {
	ents, err := fs.ReadDir(pgMigrationFS, "pgmigrations")
	if err != nil {
		return nil, err
	}
	var out []pgMigration
	for _, e := range ents {
		n := e.Name()
		v, err := strconv.Atoi(strings.SplitN(n, "_", 2)[0])
		if err != nil || !strings.HasSuffix(n, ".sql") {
			return nil, fmt.Errorf("postgres: migration file %q must be NNNN_name.sql", n)
		}
		b, err := pgMigrationFS.ReadFile(path.Join("pgmigrations", n))
		if err != nil {
			return nil, err
		}
		out = append(out, pgMigration{version: v, name: n, sql: string(b), sha: sha256Hex(b)})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].version < out[j].version })
	for i := 1; i < len(out); i++ {
		if out[i].version == out[i-1].version {
			return nil, fmt.Errorf("postgres: duplicate migration version %d", out[i].version)
		}
	}
	return out, nil
}

func pgCtx() (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.Background(), 30*time.Second)
}

var pgOrgSegRe = regexp.MustCompile(`(^|/)(org_[A-Za-z0-9]+)(/|\.|$)`)

// docOrg is the tenant of a document: an org id segment of its name.
func docOrg(name string) string {
	if m := pgOrgSegRe.FindStringSubmatch(name); m != nil {
		return m[2]
	}
	return ""
}

func (d *pgDocs) Kind() string { return "postgres" }

func (d *pgDocs) ReadDoc(name string) ([]byte, error) {
	ctx, cancel := pgCtx()
	defer cancel()
	var b []byte
	err := d.pool.QueryRow(ctx, "SELECT body FROM records_platform.documents WHERE ns = $1 AND name = $2", d.ns, name).Scan(&b)
	if err == nil {
		return b, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return nil, err
	}
	rows, err := d.pool.Query(ctx, "SELECT body FROM records_platform.document_lines WHERE ns = $1 AND name = $2 ORDER BY seq", d.ns, name)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []byte
	n := 0
	for rows.Next() {
		var l []byte
		if err := rows.Scan(&l); err != nil {
			return nil, err
		}
		out = append(append(out, l...), '\n')
		n++
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if n == 0 {
		return nil, fs.ErrNotExist
	}
	return out, nil
}

func (d *pgDocs) WriteDoc(name string, data []byte) error {
	ctx, cancel := pgCtx()
	defer cancel()
	_, err := d.pool.Exec(ctx, `INSERT INTO records_platform.documents (ns, name, org_id, body, sha256, updated_at) VALUES ($1, $2, $3, $4, $5, now())
ON CONFLICT (ns, name) DO UPDATE SET org_id = EXCLUDED.org_id, body = EXCLUDED.body, sha256 = EXCLUDED.sha256, updated_at = now()`,
		d.ns, name, docOrg(name), data, sha256Hex(data))
	return err
}

func (d *pgDocs) DeleteDoc(name string) error {
	ctx, cancel := pgCtx()
	defer cancel()
	_, err := d.pool.Exec(ctx, "DELETE FROM records_platform.documents WHERE ns = $1 AND name = $2", d.ns, name)
	return err
}

func (d *pgDocs) ListDocs(prefix string) ([]string, error) {
	ctx, cancel := pgCtx()
	defer cancel()
	like := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(prefix) + "%"
	rows, err := d.pool.Query(ctx, `SELECT name FROM records_platform.documents WHERE ns = $1 AND name LIKE $2
UNION SELECT DISTINCT name FROM records_platform.document_lines WHERE ns = $1 AND name LIKE $2 ORDER BY 1`, d.ns, like)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var n string
		if err := rows.Scan(&n); err != nil {
			return nil, err
		}
		out = append(out, n)
	}
	return out, rows.Err()
}

func (d *pgDocs) AppendLine(name string, line []byte) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	ctx, cancel := pgCtx()
	defer cancel()
	_, err := d.pool.Exec(ctx, `INSERT INTO records_platform.document_lines (ns, name, seq, org_id, body)
SELECT $1, $2, COALESCE(MAX(seq), 0) + 1, $3, $4 FROM records_platform.document_lines WHERE ns = $1 AND name = $2`,
		d.ns, name, docOrg(name), line)
	return err
}

// ---------- entity rows of the platform state ----------

type pgRow struct {
	section, key, org string
	body              []byte
	sha               string
}

// loadEntities returns every entity row of the namespace.
func (d *pgDocs) loadEntities() ([]pgRow, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	rows, err := d.pool.Query(ctx, "SELECT section, key, org_id, body::text, sha256 FROM records_platform.entities WHERE ns = $1", d.ns)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []pgRow
	for rows.Next() {
		var r pgRow
		var body string
		if err := rows.Scan(&r.section, &r.key, &r.org, &body, &r.sha); err != nil {
			return nil, err
		}
		r.body = []byte(body)
		out = append(out, r)
	}
	return out, rows.Err()
}

// saveEntities writes changed rows and deletes removed ones in one transaction.
func (d *pgDocs) saveEntities(upserts []pgRow, deletes [][2]string) error {
	if len(upserts) == 0 && len(deletes) == 0 {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	tx, err := d.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(context.Background()) }()
	b := &pgx.Batch{}
	for _, r := range upserts {
		b.Queue(`INSERT INTO records_platform.entities (ns, section, key, org_id, body, sha256, updated_at) VALUES ($1, $2, $3, $4, $5::json, $6, now())
ON CONFLICT (ns, section, key) DO UPDATE SET org_id = EXCLUDED.org_id, body = EXCLUDED.body, sha256 = EXCLUDED.sha256, updated_at = now()`,
			d.ns, r.section, r.key, r.org, string(r.body), r.sha)
	}
	for _, k := range deletes {
		b.Queue("DELETE FROM records_platform.entities WHERE ns = $1 AND section = $2 AND key = $3", d.ns, k[0], k[1])
	}
	if err := tx.SendBatch(ctx, b).Close(); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// jsonOrg reads a top-level "org_id" of an entity body.
func jsonOrg(body []byte) string {
	if len(body) == 0 || body[0] != '{' {
		return ""
	}
	var x struct {
		OrgID string `json:"org_id"`
	}
	if json.Unmarshal(body, &x) == nil {
		return x.OrgID
	}
	return ""
}
