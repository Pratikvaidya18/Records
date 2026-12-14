package platform

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// pgDocs is the Postgres copy of the platform document. The file under
// DataDir remains a cache written after the database commit. Tests that do
// not set a DSN keep using the file alone.

const platformDocumentDDL = `
CREATE SCHEMA IF NOT EXISTS records;
CREATE TABLE IF NOT EXISTS records.platform_document (
 id text PRIMARY KEY,
 body jsonb NOT NULL CHECK (jsonb_typeof(body) = 'object'),
 revision bigint NOT NULL CHECK (revision > 0),
 updated_at timestamptz NOT NULL DEFAULT now()
);`

type docStore interface {
	Load(ctx context.Context, id string) (body []byte, revision int64, ok bool, err error)
	Save(ctx context.Context, id string, body []byte, revision int64) (int64, error)
}

type pgDocs struct {
	pool *pgxpool.Pool
	// sigs is each tenant's fingerprints (employee/month rows, core rows,
	// register outputs) as of the last committed save (rows_sig.go,
	// projection_sig.go). Guarded by the FileStore write lock.
	sigs map[string]tenantSig
	// done is closed by Close and stops the revision poller (store.go).
	done      chan struct{}
	closeOnce sync.Once
}

func openPgDocs(ctx context.Context, dsn string) (*pgDocs, error) {
	cfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		return nil, err
	}
	cfg.MaxConns = 4
	cfg.ConnConfig.ConnectTimeout = 5 * time.Second
	cfg.ConnConfig.RuntimeParams["search_path"] = "records"
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, err
	}
	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, err
	}
	if _, err := pool.Exec(ctx, platformDocumentDDL); err != nil {
		var present bool
		qerr := pool.QueryRow(ctx, `SELECT to_regclass('records.platform_document') IS NOT NULL`).Scan(&present)
		if qerr != nil || !present {
			pool.Close()
			return nil, err
		}
	}
	if err := applyStorageSchema(ctx, pool); err != nil {
		pool.Close()
		return nil, err
	}
	if _, err := pool.Exec(ctx, wireDDL); err != nil {
		var present bool
		qerr := pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM information_schema.columns WHERE table_schema = 'records' AND table_name = 'location' AND column_name = 'detail')`).Scan(&present)
		if qerr != nil || !present {
			pool.Close()
			return nil, err
		}
	}
	applyScaleDDL(ctx, pool)    // Phase 2 step 1 (limiter_store.go): tolerant, logs and continues
	applyDocsplitDDL(ctx, pool) // Phase 2 step 2 (docsplit_sessions.go): tolerant
	rememberJournalPool(pool)
	return &pgDocs{pool: pool, done: make(chan struct{})}, nil
}

func applyStorageSchema(ctx context.Context, pool *pgxpool.Pool) error {
	var super bool
	if err := pool.QueryRow(ctx, `SELECT rolsuper OR rolbypassrls FROM pg_roles WHERE rolname = current_user`).Scan(&super); err != nil {
		return err
	}
	// The schema turns on forced row security. Applying it again as the
	// application role fails, and must not. An administrator loads the files.
	// The process only adds columns it can add itself.
	if !super {
		return nil
	}
	var dir string
	for _, p := range []string{"storage/schema.sql", "backend/storage/schema.sql", "/app/storage/schema.sql", "../storage/schema.sql"} {
		if _, err := os.Stat(p); err == nil {
			dir = filepath.Dir(p)
			break
		}
	}
	if dir == "" {
		return nil
	}
	for _, name := range []string{"schema.sql", "tenant.sql", "product.sql", "commercial.sql", "gaps.sql", "holidays.sql", "scale.sql", "docsplit.sql"} {
		b, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			return err
		}
		if _, err := pool.Exec(ctx, string(b)); err != nil {
			return err
		}
	}
	b, err := os.ReadFile(filepath.Join(dir, "seed.sql"))
	if err != nil {
		return err
	}
	tx, err := pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if _, err := tx.Exec(ctx, "SELECT set_config('records.catalogue_write', 'true', true)"); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, string(b)); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (d *pgDocs) Close() {
	d.closeOnce.Do(func() {
		if d.done != nil {
			close(d.done)
		}
	})
	forgetJournalPool(d.pool)
	d.pool.Close()
}

// Pool is the configured Postgres pool. It is nil when the document store
// was not opened with a database.
func (d *pgDocs) Pool() *pgxpool.Pool {
	if d == nil {
		return nil
	}
	return d.pool
}

func (d *pgDocs) Load(ctx context.Context, id string) ([]byte, int64, bool, error) {
	var body []byte
	var rev int64
	err := d.pool.QueryRow(ctx, `SELECT body, revision FROM records.platform_document WHERE id = $1`, id).Scan(&body, &rev)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, 0, false, nil
	}
	if err != nil {
		return nil, 0, false, err
	}
	return body, rev, true, nil
}

func (d *pgDocs) Save(ctx context.Context, id string, body []byte, revision int64) (int64, error) {
	tx, err := d.pool.Begin(ctx)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback(ctx)
	var next int64
	if revision == 0 {
		err = tx.QueryRow(ctx, `INSERT INTO records.platform_document (id, body, revision) VALUES ($1, $2::jsonb, 1) ON CONFLICT (id) DO NOTHING RETURNING revision`, id, body).Scan(&next)
	} else {
		err = tx.QueryRow(ctx, `UPDATE records.platform_document SET body = $2::jsonb, revision = revision + 1, updated_at = now() WHERE id = $1 AND revision = $3 RETURNING revision`, id, body, revision).Scan(&next)
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, ErrConflict
	}
	if err != nil {
		return 0, err
	}
	if err := tx.Commit(ctx); err != nil {
		return 0, err
	}
	return next, nil
}

// SaveState commits the process document and the relational rows together.
// A failure leaves both unchanged.
func (d *pgDocs) SaveState(ctx context.Context, id string, body []byte, revision int64, st *fileState) (int64, error) {
	tx, err := d.pool.Begin(ctx)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback(ctx)
	next, sigs, err := d.saveStateTx(ctx, tx, id, body, revision, st)
	if err != nil {
		return 0, err
	}
	if err := tx.Commit(ctx); err != nil {
		return 0, err
	}
	d.sigs = sigs
	return next, nil
}

// saveStateTx writes the document (revision-checked) and the projection in
// the caller's transaction and returns the new revision and the row
// fingerprints to remember once the caller commits.
func (d *pgDocs) saveStateTx(ctx context.Context, tx pgx.Tx, id string, body []byte, revision int64, st *fileState) (int64, map[string]tenantSig, error) {
	var next int64
	var err error
	if id == "state" {
		body = docBody(body, st) // (e) users: the tables hold them (docsplit_users.go)
	}
	if revision == 0 {
		err = tx.QueryRow(ctx, `INSERT INTO records.platform_document (id, body, revision) VALUES ($1, $2::jsonb, 1) ON CONFLICT (id) DO NOTHING RETURNING revision`, id, body).Scan(&next)
	} else {
		err = tx.QueryRow(ctx, `UPDATE records.platform_document SET body = $2::jsonb, revision = revision + 1, updated_at = now() WHERE id = $1 AND revision = $3 RETURNING revision`, id, body, revision).Scan(&next)
	}
	if errors.Is(err, pgx.ErrNoRows) {
		d.sigs = nil // another process saved: its rows may differ from ours
		return 0, nil, ErrConflict
	}
	if err != nil {
		return 0, nil, err
	}
	proj := projectState(st)
	sigs := tenantSigs(st, proj)
	rowsSkipSet, skip := skipFor(d.sigs, sigs)
	// (e) users: rows written here carry doc_rev = next (docsplit_users.go)
	pctx := withDocRev(withProjSkip(withRowsSkip(ctx, rowsSkipSet), skip), next)
	if err := writeProjection(pctx, tx, st, proj); err != nil {
		return 0, nil, err
	}
	return next, sigs, nil
}

// wireDDL is applied on every open so a database created before these columns
// still accepts the rows the screens read back. The SQL files carry the same
// statements for a new database.
const wireDDL = `
ALTER TABLE records.tenant ADD COLUMN IF NOT EXISTS detail jsonb NOT NULL DEFAULT '{}'::jsonb;
ALTER TABLE records.location ADD COLUMN IF NOT EXISTS detail jsonb NOT NULL DEFAULT '{}'::jsonb;
ALTER TABLE records.location ADD COLUMN IF NOT EXISTS entity_key text NOT NULL DEFAULT '';
ALTER TABLE records.location DROP CONSTRAINT IF EXISTS location_tenant_id_name_key;
DO $$ BEGIN
 CREATE UNIQUE INDEX IF NOT EXISTS location_tenant_entity_name_key ON records.location (tenant_id, entity_key, lower(name));
EXCEPTION WHEN unique_violation THEN
 RAISE WARNING 'records.location: names repeat within a client; location_tenant_entity_name_key not created';
END $$;
ALTER TABLE records.app_user ADD COLUMN IF NOT EXISTS detail jsonb NOT NULL DEFAULT '{}'::jsonb;
ALTER TABLE records.dataset ADD COLUMN IF NOT EXISTS detail jsonb NOT NULL DEFAULT '{}'::jsonb;
ALTER TABLE records.employee ADD COLUMN IF NOT EXISTS detail jsonb NOT NULL DEFAULT '{}'::jsonb;
ALTER TABLE records.employee DROP CONSTRAINT IF EXISTS employee_tenant_id_code_key;
ALTER TABLE records.subscription ADD COLUMN IF NOT EXISTS detail jsonb NOT NULL DEFAULT '{}'::jsonb;
ALTER TABLE records.user_session ADD COLUMN IF NOT EXISTS detail jsonb NOT NULL DEFAULT '{}'::jsonb;
CREATE OR REPLACE FUNCTION records.lookup_user(em text)
RETURNS TABLE (
 id text, email text, name text, password_hash text, home_tenant_id text,
 detail jsonb, role text, location_ids text[]
) LANGUAGE sql STABLE SECURITY DEFINER SET search_path = records, pg_temp SET row_security = off AS $$
 SELECT u.id, u.email, u.name, u.password_hash, COALESCE(u.home_tenant_id, ''),
        COALESCE(u.detail, '{}'::jsonb), COALESCE(m.role, ''), COALESCE(m.location_ids, ARRAY[]::text[])
 FROM records.app_user u
 LEFT JOIN records.membership m ON m.user_id = u.id AND m.tenant_id = u.home_tenant_id
 WHERE lower(u.email) = lower(em)
 LIMIT 1;
$$;
CREATE OR REPLACE FUNCTION records.lookup_session(hid text)
RETURNS TABLE (
 id text, user_id text, tenant_id text, expires_at timestamptz, revoked_at timestamptz, detail jsonb
) LANGUAGE sql STABLE SECURITY DEFINER SET search_path = records, pg_temp SET row_security = off AS $$
 SELECT s.id, s.user_id, s.tenant_id, s.expires_at, s.revoked_at, COALESCE(s.detail, '{}'::jsonb)
 FROM records.user_session s WHERE s.id = hid LIMIT 1;
$$;
`
