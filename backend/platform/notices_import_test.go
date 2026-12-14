// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

const noticeOrig = `{"version":1,"data":{"org_a|loc_1":{"org_id":"org_a","location_id":"loc_1","origin":"user"}},"packs":{"ntp_aaaaaaaaaaaaaaaaaaaaaaaa":{"id":"ntp_aaaaaaaaaaaaaaaaaaaaaaaa","org_id":"org_a","status":"done","zip_sha256":"abc"}}}`

const noticePackID = "ntp_aaaaaaaaaaaaaaaaaaaaaaaa"

// noticePG gives a pool on a database whose records schema exists and drops
// records.notice_state so each test starts before the first import.
func noticePG(t *testing.T) *pgxpool.Pool {
	t.Helper()
	dsn := pgTestDSN(t)
	boot := pgEnv(t, dsn, &testClock{t: time.Now().UTC()}, 0)
	pool, ok := boot.srv.repo.(*FileStore).journalPool()
	if !ok {
		t.Fatal("no pool")
	}
	if _, err := pool.Exec(context.Background(), "DROP TABLE IF EXISTS records.notice_state"); err != nil {
		t.Fatal(err)
	}
	return pool
}

func noticeRow(t *testing.T, pool *pgxpool.Pool) (int64, bool, bool) {
	t.Helper()
	var v int64
	var imported bool
	var doc []byte
	if err := pool.QueryRow(context.Background(), "SELECT version, imported, doc FROM records.notice_state WHERE id = 1").Scan(&v, &imported, &doc); err != nil {
		t.Fatal(err)
	}
	st, err := decodeNoticeState(doc)
	if err != nil {
		t.Fatal(err)
	}
	_, has := st.Packs[noticePackID]
	return v, imported, has
}

func populatedDir(t *testing.T) string {
	t.Helper()
	d := t.TempDir()
	if err := os.WriteFile(filepath.Join(d, "notices.json"), []byte(noticeOrig), 0o600); err != nil {
		t.Fatal(err)
	}
	return d
}

func fileHasPack(t *testing.T, dir string) bool {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(dir, "notices.json"))
	if err != nil {
		return false
	}
	st, err := decodeNoticeState(b)
	if err != nil {
		t.Fatal(err)
	}
	_, ok := st.Packs[noticePackID]
	return ok
}

func openNotices(t *testing.T, dir string, pool *pgxpool.Pool) *noticeStore {
	t.Helper()
	n, err := openNoticeStore(dir, pool)
	if err != nil {
		t.Fatal(err)
	}
	if n.pg == nil {
		t.Fatal("notices state not on records.notice_state")
	}
	return n
}

// An empty replica opening first seeds an empty, not-yet-imported row; the
// populated replica then imports its notices.json into it, once.
func TestNoticeImportEmptyReplicaFirst(t *testing.T) {
	pool := noticePG(t)
	empty := openNotices(t, t.TempDir(), pool)
	if v, imp, has := noticeRow(t, pool); imp || has {
		t.Fatalf("empty seed: version=%d imported=%v pack=%v", v, imp, has)
	}
	dir := populatedDir(t)
	pop := openNotices(t, dir, pool)
	v, imp, has := noticeRow(t, pool)
	if !imp || !has {
		t.Fatalf("populated replica did not import: version=%d imported=%v pack=%v", v, imp, has)
	}
	if _, err := pop.pack("org_a", noticePackID); err != nil {
		t.Fatal("populated replica does not see its pack")
	}
	if _, err := empty.pack("org_a", noticePackID); err != nil {
		t.Fatal("empty replica does not see the imported pack")
	}
	if _, ok := pop.data("org_a", "loc_1"); !ok {
		t.Fatal("data record lost")
	}
	// Restart of the populated replica: no second import.
	openNotices(t, dir, pool)
	if v2, imp2, has2 := noticeRow(t, pool); v2 != v || !imp2 || !has2 {
		t.Fatalf("restart changed the row: version %d -> %d imported=%v pack=%v", v, v2, imp2, has2)
	}
}

// Normal order: populated first, then empty replica and restarts never
// re-import or clobber, even when the populated replica's file is replaced
// by an older copy.
func TestNoticeImportPopulatedFirstAndRestart(t *testing.T) {
	pool := noticePG(t)
	dir := populatedDir(t)
	a := openNotices(t, dir, pool)
	v, imp, has := noticeRow(t, pool)
	if !imp || !has {
		t.Fatalf("first import: version=%d imported=%v pack=%v", v, imp, has)
	}
	openNotices(t, t.TempDir(), pool)
	if err := a.putData(NoticeDataRecord{OrgID: "org_a", LocationID: "loc_2", Origin: "user"}); err != nil {
		t.Fatal(err)
	}
	v2, _, _ := noticeRow(t, pool)
	if err := os.WriteFile(filepath.Join(dir, "notices.json"), []byte(noticeOrig), 0o600); err != nil {
		t.Fatal(err)
	}
	r := openNotices(t, dir, pool)
	v3, imp3, _ := noticeRow(t, pool)
	_, l2 := r.data("org_a", "loc_2")
	if v3 != v2 || !imp3 || !l2 {
		t.Fatalf("restart re-imported a stale file: version %d -> %d imported=%v loc_2=%v (first version %d)", v2, v3, imp3, l2, v)
	}
}

// A replica holding the empty state must not overwrite a populated
// notices.json on disk.
func TestNoticeEmptyStateKeepsPopulatedFile(t *testing.T) {
	dir := populatedDir(t)
	empty := noticeState{Version: 1, Data: map[string]NoticeDataRecord{}, Packs: map[string]NoticePack{}}
	if err := cacheNoticeFile(filepath.Join(dir, "notices.json"), empty, []byte(`{"version":1,"data":{},"packs":{}}`)); err != nil {
		t.Fatal(err)
	}
	if !fileHasPack(t, dir) {
		t.Fatal("empty state overwrote a populated notices.json")
	}
}

// Two replicas changing notices concurrently keep every change.
func TestNoticeConcurrentReplicas(t *testing.T) {
	pool := noticePG(t)
	a := openNotices(t, populatedDir(t), pool)
	b := openNotices(t, t.TempDir(), pool)
	org := fmt.Sprintf("org_%024x", time.Now().UnixNano())
	var wg sync.WaitGroup
	const per = 15
	for i := 0; i < per; i++ {
		for j, n := range []*noticeStore{a, b} {
			wg.Add(1)
			go func(i, j int, n *noticeStore) {
				defer wg.Done()
				if err := n.putData(NoticeDataRecord{OrgID: org, LocationID: fmt.Sprintf("loc_%d_%d", j, i), Origin: "user"}); err != nil {
					t.Error(err)
				}
			}(i, j, n)
		}
	}
	wg.Wait()
	for _, n := range []*noticeStore{a, b} {
		got := 0
		for j := 0; j < 2; j++ {
			for i := 0; i < per; i++ {
				if _, ok := n.data(org, fmt.Sprintf("loc_%d_%d", j, i)); ok {
					got++
				}
			}
		}
		if got != 2*per {
			t.Fatalf("replica sees %d of %d concurrent changes", got, 2*per)
		}
	}
}
