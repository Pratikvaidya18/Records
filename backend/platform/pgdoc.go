package platform

import (
	"context"
	"errors"
	"os"
	"path/filepath"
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

type pgDocs struct{ pool *pgxpool.Pool }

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
		pool.Close()
		return nil, err
	}
	if err := applyStorageSchema(ctx, pool); err != nil {
		pool.Close()
		return nil, err
	}
	rememberJournalPool(pool)
	return &pgDocs{pool: pool}, nil
}

func applyStorageSchema(ctx context.Context, pool *pgxpool.Pool) error {
	var dir string
	for _, p := range []string{"storage/schema.sql", "backend/storage/schema.sql"} {
		if _, err := os.Stat(p); err == nil {
			dir = filepath.Dir(p)
			break
		}
	}
	if dir == "" {
		return nil
	}
	for _, name := range []string{"schema.sql", "tenant.sql", "product.sql", "commercial.sql", "gaps.sql"} {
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
