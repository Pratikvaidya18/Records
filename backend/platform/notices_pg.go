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
	"os"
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
 updated_at timestamptz NOT NULL DEFAULT now(),
 imported boolean NOT NULL DEFAULT false
)`

const noticePGTimeout = 30 * time.Second

// attachNoticePG switches n to the shared table: it creates the table (and
// the imported column) if it can, then imports or loads the notices.json
// state, and loads the row. False (logged) keeps the file store.
//
// Import rules (a replica whose DataDir has no notices.json must never hide
// another replica's populated file):
//   - a replica whose local notices.json is missing or holds no data and no
//     packs creates the row with the empty state and imported = false;
//   - a replica whose local notices.json is populated creates the row with
//     that state and imported = true, or, if the row exists with
//     imported = false and still holds only the empty state, replaces it
//     with the file under a row lock (SELECT .. FOR UPDATE) and sets
//     imported = true;
//   - once imported = true nothing is imported again. If the row was
//     changed after an empty seed (imported = false but no longer empty),
//     the populated file is not imported over those changes; it stays on
//     disk untouched (see cacheNoticeFile).
func (n *noticeStore) attachNoticePG(pool *pgxpool.Pool) bool {
	ctx, cancel := context.WithTimeout(context.Background(), noticePGTimeout)
	defer cancel()
	for _, stmt := range []string{noticesSQL, noticesImportedSQL} {
		if _, err := pool.Exec(ctx, stmt); err != nil {
			log.Printf("platform: records.notice_state could not be created (load storage/notices.sql as an administrator); notices state stays per replica: %v", err)
			return false
		}
	}
	_, statErr := os.Stat(n.path)
	local := statErr == nil && !noticeStateEmpty(n.st)
	seed, err := json.Marshal(&n.st)
	if err != nil {
		return false
	}
	if !local {
		seed = []byte(`{"version":1,"data":{},"packs":{}}`)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO records.notice_state (id, version, doc, imported) VALUES (1, 1, $1, $2) ON CONFLICT (id) DO NOTHING`, seed, local); err != nil {
		log.Printf("platform: records.notice_state seed failed; notices state stays per replica: %v", err)
		return false
	}
	if local {
		if err := importNoticeFile(ctx, pool, seed); err != nil {
			log.Printf("platform: records.notice_state import failed; notices state stays per replica: %v", err)
			return false
		}
	}
	n.pg = pool
	n.ver = 0
	if err := n.refreshLocked(); err != nil {
		log.Printf("platform: records.notice_state load failed; notices state stays per replica: %v", err)
		n.pg = nil
		return false
	}
	if local && noticeStateEmpty(n.st) {
		log.Printf("platform: records.notice_state holds other state; this replica's populated notices.json was not imported and is left unchanged")
	}
	return true
}

const noticesImportedSQL = `ALTER TABLE records.notice_state ADD COLUMN IF NOT EXISTS imported boolean NOT NULL DEFAULT false`

func noticeStateEmpty(st noticeState) bool { return len(st.Data) == 0 && len(st.Packs) == 0 }

// importNoticeFile imports seed into a row that was only ever seeded empty.
func importNoticeFile(ctx context.Context, pool *pgxpool.Pool, seed []byte) error {
	tx, err := pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	var v int64
	var doc []byte
	var imported bool
	if err := tx.QueryRow(ctx, `SELECT version, doc, imported FROM records.notice_state WHERE id = 1 FOR UPDATE`).Scan(&v, &doc, &imported); err != nil {
		return err
	}
	if !imported {
		st, err := decodeNoticeState(doc)
		if err != nil {
			return err
		}
		if noticeStateEmpty(st) {
			_, err = tx.Exec(ctx, `UPDATE records.notice_state SET doc = $1, version = $2, imported = true, updated_at = now() WHERE id = 1`, seed, v+1)
		} else {
			// Changed since the empty seed: keep those changes, close the import.
			_, err = tx.Exec(ctx, `UPDATE records.notice_state SET imported = true WHERE id = 1`)
		}
		if err != nil {
			return err
		}
	}
	return tx.Commit(ctx)
}

// cacheNoticeFile writes the rollback copy notices.json, unless that would
// replace a populated file with an empty state (a replica that only ever saw
// the empty seed must not erase another replica's notices.json).
func cacheNoticeFile(path string, st noticeState, b []byte) error {
	if noticeStateEmpty(st) {
		if old, err := os.ReadFile(path); err == nil {
			if prev, err := decodeNoticeState(old); err == nil && !noticeStateEmpty(prev) {
				return nil
			}
		}
	}
	return writeFileAtomic(path, b)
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
	if err := cacheNoticeFile(n.path, st, b); err != nil { // cache and rollback copy only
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
