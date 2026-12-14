// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

// Notice-pack state across replicas (docs/architecture/phase2-next.md (d)).
//
// Without Postgres the notices state stays in DataDir/notices.json, as before.
// With Postgres it lives in records.notice_state (storage/notices.sql), one
// row holding the state document and a version:
//   - mutate locks the row (SELECT .. FOR UPDATE), applies the change to the
//     freshly read document and writes it back with version+1 in the same
//     transaction, so two replicas changing notices at once serialise on the
//     row lock and neither loses the other's change;
//   - reads compare the cached version with the row's and reload the
//     document when another replica has changed it;
//   - notices.json is still written after each commit as a cache and the
//     rollback copy; on first start the row is seeded from it.
// A table rather than an object with If-Match: Postgres is already shared by
// every replica, gives a real transaction and row lock, and does not depend
// on an object store's conditional-write support.

import (
	"context"
	"encoding/json"
	"log"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// noticesSQL mirrors storage/notices.sql (notices_pg_test.go checks it).
const noticesSQL = `CREATE TABLE IF NOT EXISTS records.notice_state (
 id smallint PRIMARY KEY CHECK (id = 1),
 version bigint NOT NULL,
 doc jsonb NOT NULL,
 updated_at timestamptz NOT NULL DEFAULT now()
)`

const noticePGTimeout = 30 * time.Second

// attachNoticePG switches n to the shared table: it creates the table if it
// can, seeds the row from the loaded notices.json when the row is missing,
// and loads the row. False (logged) keeps the file store.
func (n *noticeStore) attachNoticePG(pool *pgxpool.Pool) bool {
	ctx, cancel := context.WithTimeout(context.Background(), noticePGTimeout)
	defer cancel()
	if _, err := pool.Exec(ctx, noticesSQL); err != nil {
		log.Printf("platform: records.notice_state could not be created (load storage/notices.sql as an administrator); notices state stays per replica: %v", err)
		return false
	}
	seed, err := json.Marshal(&n.st)
	if err != nil {
		return false
	}
	if _, err := pool.Exec(ctx, `INSERT INTO records.notice_state (id, version, doc) VALUES (1, 1, $1) ON CONFLICT (id) DO NOTHING`, seed); err != nil {
		log.Printf("platform: records.notice_state seed failed; notices state stays per replica: %v", err)
		return false
	}
	n.pg = pool
	n.ver = 0
	if err := n.refreshLocked(); err != nil {
		log.Printf("platform: records.notice_state load failed; notices state stays per replica: %v", err)
		n.pg = nil
		return false
	}
	return true
}

func decodeNoticeState(b []byte) (noticeState, error) {
	var st noticeState
	if err := json.Unmarshal(b, &st); err != nil {
		return st, err
	}
	if st.Data == nil {
		st.Data = map[string]NoticeDataRecord{}
	}
	if st.Packs == nil {
		st.Packs = map[string]NoticePack{}
	}
	return st, nil
}

// refreshLocked reloads the state when the shared row has a newer version.
// The caller holds n.mu for writing. No-op without Postgres.
func (n *noticeStore) refreshLocked() error {
	if n.pg == nil {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), noticePGTimeout)
	defer cancel()
	var v int64
	if err := n.pg.QueryRow(ctx, `SELECT version FROM records.notice_state WHERE id = 1`).Scan(&v); err != nil {
		return err
	}
	if v == n.ver {
		return nil
	}
	var doc []byte
	if err := n.pg.QueryRow(ctx, `SELECT version, doc FROM records.notice_state WHERE id = 1`).Scan(&v, &doc); err != nil {
		return err
	}
	st, err := decodeNoticeState(doc)
	if err != nil {
		return err
	}
	n.st, n.ver = st, v
	return nil
}

// mutatePG is mutate on the shared row. The caller holds n.mu.
func (n *noticeStore) mutatePG(fn func(st *noticeState) error) error {
	ctx, cancel := context.WithTimeout(context.Background(), noticePGTimeout)
	defer cancel()
	tx, err := n.pg.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	var v int64
	var doc []byte
	if err := tx.QueryRow(ctx, `SELECT version, doc FROM records.notice_state WHERE id = 1 FOR UPDATE`).Scan(&v, &doc); err != nil {
		return err
	}
	st, err := decodeNoticeState(doc)
	if err != nil {
		return err
	}
	if err := fn(&st); err != nil {
		return err
	}
	b, err := json.Marshal(&st)
	if err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `UPDATE records.notice_state SET doc = $1, version = $2, updated_at = now() WHERE id = 1`, b, v+1); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return err
	}
	n.st, n.ver = st, v+1
	if err := writeFileAtomic(n.path, b); err != nil { // cache and rollback copy only
		log.Printf("platform: notices.json cache not written: %v", err)
	}
	return nil
}

// noticePool is the shared database pool, when the repository has one.
func noticePool(repo Repository) *pgxpool.Pool {
	if f, ok := repo.(*FileStore); ok {
		if pool, ok := f.journalPool(); ok {
			return pool
		}
	}
	return nil
}

// noticesStatement normalises SQL text for the mirror check.
func noticesStatement(s string) string {
	var lines []string
	for _, l := range strings.Split(s, "\n") {
		l = strings.TrimSpace(l)
		if l == "" || strings.HasPrefix(l, "--") {
			continue
		}
		lines = append(lines, l)
	}
	return strings.TrimSuffix(strings.Join(lines, " "), ";")
}
