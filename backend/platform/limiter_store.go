// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"log"
	"strings"
	"sync/atomic"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"interim-registers/internal/identity"
)

// Phase 2 step 1 (docs/architecture/layer2-modular-plan.md section 4.1):
// limiter state shared by every replica (identity.LimiterStore backed by
// records.rate_limit), durable session last-seen, and the idempotent DDL of
// storage/scale.sql.

// scaleSQL mirrors storage/scale.sql statement by statement (scale_schema_test.go).
const scaleSQL = `
CREATE UNLOGGED TABLE IF NOT EXISTS records.rate_limit (
 kind text NOT NULL,
 key text NOT NULL,
 hits timestamptz[] NOT NULL DEFAULT '{}',
 win_start timestamptz,
 n integer NOT NULL DEFAULT 0,
 fails integer NOT NULL DEFAULT 0,
 locked_until timestamptz,
 last_at timestamptz,
 PRIMARY KEY (kind, key)
);
CREATE INDEX IF NOT EXISTS rate_limit_last_at_idx ON records.rate_limit (last_at);
ALTER TABLE records.user_session ADD COLUMN IF NOT EXISTS last_seen_at timestamptz;
CREATE INDEX IF NOT EXISTS user_session_tenant_user_live_idx ON records.user_session (tenant_id, user_id) WHERE revoked_at IS NULL;
CREATE INDEX IF NOT EXISTS user_session_expires_at_idx ON records.user_session (expires_at);
CREATE INDEX IF NOT EXISTS group_link_tenant_group_idx ON records.group_link (tenant_id, group_id);
CREATE INDEX IF NOT EXISTS month_fact_tenant_dataset_idx ON records.month_fact (tenant_id, dataset_id);
CREATE INDEX IF NOT EXISTS month_fact_tenant_period_idx ON records.month_fact (tenant_id, period);
CREATE INDEX IF NOT EXISTS employee_tenant_code_idx ON records.employee (tenant_id, code);
`

// scaleStatements splits scaleSQL into single statements.
func scaleStatements() []string {
	var out []string
	for _, s := range strings.Split(scaleSQL, ";\n") {
		if s = strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(s), ";")); s != "" {
			out = append(out, s)
		}
	}
	return out
}

// applyScaleDDL runs each statement on its own. One the runtime role cannot
// run (not the owner, no CREATE on the schema, a table not loaded yet) is
// logged and skipped; an administrator then loads storage/scale.sql.
func applyScaleDDL(ctx context.Context, pool *pgxpool.Pool) {
	for _, stmt := range scaleStatements() {
		if _, err := pool.Exec(ctx, stmt); err != nil {
			first, _, _ := strings.Cut(stmt, "\n")
			log.Printf("platform: scale schema: %q skipped (load storage/scale.sql as an administrator): %v", first, err)
		}
	}
}

// pgLimiterStore keeps limiter state in records.rate_limit so every replica
// sharing the database counts against one budget. Update creates the row if
// needed and locks it (SELECT .. FOR UPDATE) for the read-modify-write, which
// is atomic across processes. Keys are stored as SHA-256 digests, never as
// raw IPs, emails or link tokens.
type pgLimiterStore struct {
	pool  *pgxpool.Pool
	calls atomic.Int64
}

func limiterKey(kind, key string) string {
	h := sha256.Sum256([]byte("records-limit-v1\x00" + kind + "\x00" + key))
	return hex.EncodeToString(h[:])
}

func newPgLimiterStore(ctx context.Context, pool *pgxpool.Pool) (*pgLimiterStore, bool) {
	var present bool
	if err := pool.QueryRow(ctx, `SELECT to_regclass('records.rate_limit') IS NOT NULL`).Scan(&present); err != nil || !present {
		return nil, false
	}
	return &pgLimiterStore{pool: pool}, true
}

func nullTime(t time.Time) any {
	if t.IsZero() {
		return nil
	}
	return t
}

const limiterCols = `hits, win_start, n, fails, locked_until, last_at`

func scanLimit(row pgx.Row) (identity.LimitState, error) {
	var st identity.LimitState
	var ws, until, last *time.Time
	if err := row.Scan(&st.Hits, &ws, &st.N, &st.Fails, &until, &last); err != nil {
		return st, err
	}
	if ws != nil {
		st.WinStart = ws.UTC()
	}
	if until != nil {
		st.Until = until.UTC()
	}
	if last != nil {
		st.Last = last.UTC()
	}
	for i := range st.Hits {
		st.Hits[i] = st.Hits[i].UTC()
	}
	return st, nil
}

func (s *pgLimiterStore) Update(ctx context.Context, kind, key string, fn func(st *identity.LimitState) bool) error {
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	k := limiterKey(kind, key)
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if _, err := tx.Exec(ctx, `INSERT INTO records.rate_limit (kind, key) VALUES ($1, $2) ON CONFLICT (kind, key) DO NOTHING`, kind, k); err != nil {
		return err
	}
	st, err := scanLimit(tx.QueryRow(ctx, `SELECT `+limiterCols+` FROM records.rate_limit WHERE kind = $1 AND key = $2 FOR UPDATE`, kind, k))
	if err != nil {
		return err
	}
	if fn(&st) {
		if st.Hits == nil {
			st.Hits = []time.Time{}
		}
		_, err = tx.Exec(ctx, `UPDATE records.rate_limit SET hits = $3, win_start = $4, n = $5, fails = $6, locked_until = $7, last_at = $8 WHERE kind = $1 AND key = $2`,
			kind, k, st.Hits, nullTime(st.WinStart), st.N, st.Fails, nullTime(st.Until), nullTime(st.Last))
	} else {
		_, err = tx.Exec(ctx, `DELETE FROM records.rate_limit WHERE kind = $1 AND key = $2`, kind, k)
	}
	if err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return err
	}
	if s.calls.Add(1)%500 == 0 && !st.Last.IsZero() { // now and then, forget idle keys
		cut := st.Last.Add(-24 * time.Hour)
		_, _ = s.pool.Exec(ctx, `DELETE FROM records.rate_limit WHERE last_at < $1 AND (locked_until IS NULL OR locked_until < $1)`, cut)
	}
	return nil
}

func (s *pgLimiterStore) Get(ctx context.Context, kind, key string) (identity.LimitState, bool, error) {
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	st, err := scanLimit(s.pool.QueryRow(ctx, `SELECT `+limiterCols+` FROM records.rate_limit WHERE kind = $1 AND key = $2`, kind, limiterKey(kind, key)))
	if errors.Is(err, pgx.ErrNoRows) {
		return identity.LimitState{}, false, nil
	}
	if err != nil {
		return identity.LimitState{}, false, err
	}
	return st, true, nil
}

// limiterStoreFor picks the shared Postgres store when the repository has a
// database with records.rate_limit, else the in-process store.
func limiterStoreFor(repo Repository) identity.LimiterStore {
	if f, ok := repo.(*FileStore); ok {
		if pool, ok := f.journalPool(); ok {
			if st, ok := newPgLimiterStore(context.Background(), pool); ok {
				return st
			}
			log.Printf("platform: records.rate_limit is missing (load storage/scale.sql): sign-in limits are per process")
		}
	}
	return identity.NewMemoryLimiterStore()
}

// ---------- durable session last seen ----------

// touchSessionSeen writes user_session.last_seen_at, at most once per
// sessionSeenEvery across every replica. No-op without Postgres.
func (f *FileStore) touchSessionSeen(sess Session, at time.Time) {
	pool, ok := f.journalPool()
	if !ok || sess.Hash == "" || sess.OrgID == "" {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	tx, err := pool.Begin(ctx)
	if err != nil {
		return
	}
	defer tx.Rollback(ctx)
	if err := setTenant(ctx, tx, sess.OrgID); err != nil {
		return
	}
	if _, err := tx.Exec(ctx, `UPDATE records.user_session SET last_seen_at = $2::timestamptz WHERE id = $1 AND (last_seen_at IS NULL OR last_seen_at <= $2::timestamptz - make_interval(secs => $3::double precision))`,
		sess.Hash, at, sessionSeenEvery.Seconds()); err != nil {
		journalLog("user_session last_seen_at", err)
		return
	}
	_ = tx.Commit(ctx)
}

// sessionsSeen reads last_seen_at of the listed sessions. Nil without Postgres.
func (f *FileStore) sessionsSeen(list []Session) map[string]time.Time {
	pool, ok := f.journalPool()
	if !ok || len(list) == 0 {
		return nil
	}
	byOrg := map[string][]string{}
	for _, s := range list {
		if s.OrgID != "" && s.Hash != "" {
			byOrg[s.OrgID] = append(byOrg[s.OrgID], s.Hash)
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	tx, err := pool.Begin(ctx)
	if err != nil {
		return nil
	}
	defer tx.Rollback(ctx)
	out := map[string]time.Time{}
	for org, ids := range byOrg {
		if err := setTenant(ctx, tx, org); err != nil {
			return out
		}
		rows, err := tx.Query(ctx, `SELECT id, last_seen_at FROM records.user_session WHERE tenant_id = $1 AND id = ANY($2::text[]) AND last_seen_at IS NOT NULL`, org, ids)
		if err != nil {
			return out
		}
		for rows.Next() {
			var id string
			var at time.Time
			if rows.Scan(&id, &at) == nil {
				out[id] = at.UTC()
			}
		}
		rows.Close()
	}
	return out
}
