package platform

// Phase 2 step 2 (docs/architecture/phase2-next.md (e), side stores): small
// per-tenant JSON records that were files under DataDir live in
// records.tenant_doc when the server has Postgres, so every replica reads
// and writes the same copy. Without Postgres the files are used as before.
// A record missing from the table is imported once from its legacy file
// (INSERT .. ON CONFLICT DO NOTHING, keyed by tenant, kind and key); the
// file is left in place for one release.

import (
	"context"
	"encoding/json"
	"errors"
	"os"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	docFeedback  = "feedback"
	docWeeklyOff = "weekly_off"
	docGrant     = "uam_grant"
	docRole      = "uam_role"
)

func (s *Server) tenantDocPool() *pgxpool.Pool {
	if fs, ok := s.repo.(*FileStore); ok {
		if pg := fs.postgres(); pg != nil {
			return pg.pool
		}
	}
	return nil
}

func tenantDocTx(ctx context.Context, pool *pgxpool.Pool, orgID string, fn func(pgx.Tx) error) error {
	tx, err := pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if err := setTenant(ctx, tx, orgID); err != nil {
		return err
	}
	if err := fn(tx); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// importLegacy inserts the legacy file's body when the row is missing.
func importLegacy(ctx context.Context, tx pgx.Tx, orgID, kind, key, legacyPath string) error {
	if legacyPath == "" {
		return nil
	}
	b, err := os.ReadFile(legacyPath)
	if err != nil || !json.Valid(b) {
		return nil
	}
	_, err = tx.Exec(ctx, `INSERT INTO records.tenant_doc (tenant_id, kind, key, body) VALUES ($1, $2, $3, $4::jsonb) ON CONFLICT DO NOTHING`, orgID, kind, key, b)
	return err
}

// tenantDocGet reads the record (importing the legacy file once). ok is
// false when neither exists.
func tenantDocGet(ctx context.Context, pool *pgxpool.Pool, orgID, kind, key, legacyPath string) (body []byte, ok bool, err error) {
	err = tenantDocTx(ctx, pool, orgID, func(tx pgx.Tx) error {
		q := `SELECT body FROM records.tenant_doc WHERE tenant_id = $1 AND kind = $2 AND key = $3 AND body <> 'null'::jsonb`
		e := tx.QueryRow(ctx, q, orgID, kind, key).Scan(&body)
		if errors.Is(e, pgx.ErrNoRows) {
			if e := importLegacy(ctx, tx, orgID, kind, key, legacyPath); e != nil {
				return e
			}
			e = tx.QueryRow(ctx, q, orgID, kind, key).Scan(&body)
		}
		if errors.Is(e, pgx.ErrNoRows) {
			return nil
		}
		if e != nil {
			return e
		}
		ok = true
		return nil
	})
	return body, ok, err
}

func tenantDocPut(ctx context.Context, pool *pgxpool.Pool, orgID, kind, key string, v any) error {
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	return tenantDocTx(ctx, pool, orgID, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `INSERT INTO records.tenant_doc (tenant_id, kind, key, body, updated_at) VALUES ($1, $2, $3, $4::jsonb, now())
			ON CONFLICT (tenant_id, kind, key) DO UPDATE SET body = EXCLUDED.body, updated_at = now()`, orgID, kind, key, b)
		return err
	})
}

// tenantDocUpdate is a read-modify-write under the row lock, so two
// replicas appending to one record never lose an entry. fn gets the current
// body (nil when there is none) and returns the new one.
func tenantDocUpdate(ctx context.Context, pool *pgxpool.Pool, orgID, kind, key, legacyPath string, fn func([]byte) ([]byte, error)) error {
	return tenantDocTx(ctx, pool, orgID, func(tx pgx.Tx) error {
		if err := importLegacy(ctx, tx, orgID, kind, key, legacyPath); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO records.tenant_doc (tenant_id, kind, key, body) VALUES ($1, $2, $3, 'null'::jsonb) ON CONFLICT DO NOTHING`, orgID, kind, key); err != nil {
			return err
		}
		var cur []byte
		if err := tx.QueryRow(ctx, `SELECT body FROM records.tenant_doc WHERE tenant_id = $1 AND kind = $2 AND key = $3 FOR UPDATE`, orgID, kind, key).Scan(&cur); err != nil {
			return err
		}
		if string(cur) == "null" {
			cur = nil
		}
		next, err := fn(cur)
		if err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `UPDATE records.tenant_doc SET body = $4::jsonb, updated_at = now() WHERE tenant_id = $1 AND kind = $2 AND key = $3`, orgID, kind, key, next)
		return err
	})
}

// tenantDocList returns every record of the kind for the tenant.
func tenantDocList(ctx context.Context, pool *pgxpool.Pool, orgID, kind string) (map[string][]byte, error) {
	out := map[string][]byte{}
	err := tenantDocTx(ctx, pool, orgID, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT key, body FROM records.tenant_doc WHERE tenant_id = $1 AND kind = $2 AND body <> 'null'::jsonb ORDER BY key`, orgID, kind)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var k string
			var b []byte
			if err := rows.Scan(&k, &b); err != nil {
				return err
			}
			out[k] = b
		}
		return rows.Err()
	})
	return out, err
}
