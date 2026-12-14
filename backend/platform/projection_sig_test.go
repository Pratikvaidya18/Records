// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"strconv"
	"testing"
	"time"

	"interim-registers/workforce"
)

func sigTestState() (*fileState, string) {
	sum := sha256.Sum256([]byte("issued-file"))
	sha := hex.EncodeToString(sum[:])
	st := &fileState{
		Orgs:          map[string]workforce.Org{},
		Locations:     map[string]workforce.Location{},
		Datasets:      map[string]workforce.Dataset{},
		Bundles:       map[string]Bundle{},
		Sessions:      map[string]Session{},
		Users:         map[string]User{},
		Subscriptions: map[string]Subscription{},
	}
	for _, org := range []string{"a", "b"} {
		st.Orgs[org] = workforce.Org{ID: org, Name: "Org " + org, Kind: "company"}
		st.Locations[org+"/l"] = workforce.Location{ID: "l", OrgID: org, Name: "Site", State: "Goa", City: "Panaji"}
		st.Datasets[org+"/d"] = workforce.Dataset{ID: "d", OrgID: org, Origin: "upload"}
		st.Users["u-"+org] = User{ID: "u-" + org, OrgID: org, Email: org + "@example.com", PasswordHash: "h"}
		b := Bundle{ID: "bdl-" + org, OrgID: org, Request: workforce.BundleRequest{DatasetID: "d"}}
		for i := 0; i < 3; i++ {
			b.Items = append(b.Items, BundleItem{FormatID: fmt.Sprintf("form-%d", i), LocationID: "l", Period: "2026-09", PDFSHA256: sha})
		}
		st.Bundles[org] = b
	}
	return st, sha
}

// A sign-in changes one tenant's sessions and users. Only that tenant's core
// section changes; no register output of any tenant does.
func TestTenantSigsSectionsMoveIndependently(t *testing.T) {
	st, _ := sigTestState()
	before := tenantSigs(st, projectState(st))
	if before["a"].Core == "" || before["a"].Outs == "" || before["a"].Core == before["b"].Core {
		t.Fatalf("sigs %+v", before)
	}
	if again := tenantSigs(st, projectState(st)); again["a"] != before["a"] || again["b"] != before["b"] {
		t.Fatal("not stable")
	}
	now := time.Date(2026, 12, 14, 9, 0, 0, 0, time.UTC)
	st.Sessions["h1"] = Session{Hash: "h1", UserID: "u-a", OrgID: "a", ExpiresAt: now}
	u := st.Users["u-a"]
	u.LastLoginAt = &now
	st.Users["u-a"] = u
	after := tenantSigs(st, projectState(st))
	if after["a"].Core == before["a"].Core {
		t.Fatal("sign-in not seen in a's core")
	}
	if after["a"].Outs != before["a"].Outs || after["a"].Rows != before["a"].Rows {
		t.Fatal("sign-in moved a's outputs or employee rows")
	}
	if after["b"] != before["b"] {
		t.Fatal("sign-in moved tenant b")
	}
	rows, skip := skipFor(before, after)
	if !skip.Outs["a"] || !skip.Outs["b"] || skip.Core["a"] || !skip.Core["b"] || !rows["a"] || !rows["b"] {
		t.Fatalf("skip %v %v %v", rows, skip.Core, skip.Outs)
	}
	// A new bundle moves the outputs of its tenant only.
	b := st.Bundles["b"]
	b.Items = append(b.Items, BundleItem{FormatID: "form-9", LocationID: "l", Period: "2026-09", PDFSHA256: b.Items[0].PDFSHA256})
	st.Bundles["b"] = b
	third := tenantSigs(st, projectState(st))
	if third["b"].Outs == after["b"].Outs || third["a"].Outs != after["a"].Outs {
		t.Fatal("bundle change not seen for b only")
	}
	if _, skip := skipFor(nil, third); len(skip.Core) != 0 || len(skip.Outs) != 0 {
		t.Fatal("first save must write everything")
	}
}

func TestSkipForNeverSkipsAnEmptyFingerprint(t *testing.T) {
	prev := map[string]tenantSig{"a": {}}
	_, skip := skipFor(prev, map[string]tenantSig{"a": {}})
	if skip.Core["a"] || skip.Outs["a"] {
		t.Fatal("an empty fingerprint must always be written")
	}
}

func outputCount(t *testing.T, fs *FileStore, org string) int {
	t.Helper()
	ctx := context.Background()
	tx, err := fs.postgres().pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	if err := setTenant(ctx, tx, org); err != nil {
		t.Fatal(err)
	}
	var n int
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM records.register_output WHERE tenant_id = $1`, org).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func dropOutputs(t *testing.T, fs *FileStore, org string) {
	t.Helper()
	ctx := context.Background()
	tx, err := fs.postgres().pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	if err := setTenant(ctx, tx, org); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, `DELETE FROM records.register_output WHERE tenant_id = $1`, org); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
}

func tenantName(t *testing.T, fs *FileStore, org string) string {
	t.Helper()
	ctx := context.Background()
	tx, err := fs.postgres().pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	if err := setTenant(ctx, tx, org); err != nil {
		t.Fatal(err)
	}
	var name string
	if err := tx.QueryRow(ctx, `SELECT name FROM records.tenant WHERE id = $1`, org).Scan(&name); err != nil {
		t.Fatal(err)
	}
	return name
}

// Against Postgres: a save writes only the sections that changed since the
// last committed save, outputs are written in bulk with the same columns as
// before, a changed tenant is rewritten, and a revision conflict forgets what
// was written so the next save writes everything again.
func TestSaveStateWritesOnlyChangedSectionsPG(t *testing.T) {
	dsn := os.Getenv("RECORDS_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("RECORDS_TEST_DATABASE_URL is not set")
	}
	n := strconv.FormatInt(time.Now().UnixNano(), 10)
	when := time.Date(2026, 12, 14, 9, 0, 0, 0, time.UTC)
	fs, err := OpenFileStoreDSN(t.TempDir(), func() time.Time { return when }, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer fs.postgres().Close()
	a, b := "org-sig-a-"+n, "org-sig-b-"+n
	for _, org := range []string{a, b} {
		if err := fs.CreateAccount(
			User{ID: "usr-" + org, OrgID: org, Name: "Admin", Email: org + "@example.com", PasswordHash: "hash", Role: "company_admin", CreatedAt: when},
			workforce.Org{ID: org, Name: "Co " + org, Kind: "company", CreatedAt: when},
			Subscription{OrgID: org, Status: "trial", TrialTier: "basic", BundleLimit: 3, CreatedAt: when},
		); err != nil {
			t.Fatal(err)
		}
	}
	sum := sha256.Sum256([]byte("issued-file-" + n))
	sha := hex.EncodeToString(sum[:])
	issue := func(org string, items int) {
		fs.mu.Lock()
		defer fs.mu.Unlock()
		fs.st.Locations[org+"/l"] = workforce.Location{ID: "l-" + org, OrgID: org, Name: "Site " + org, State: "Goa", City: "Panaji"}
		fs.st.Datasets[org+"/d"] = workforce.Dataset{ID: "d-" + org, OrgID: org, Origin: "upload"}
		bd := Bundle{ID: "bdl-" + org, OrgID: org, Request: workforce.BundleRequest{DatasetID: "d-" + org}}
		for i := 0; i < items; i++ {
			bd.Items = append(bd.Items, BundleItem{FormatID: fmt.Sprintf("form-%s-%d", n, i), LocationID: "l-" + org, Period: "2026-09", PDFSHA256: sha})
		}
		fs.st.Bundles[org] = bd
		if err := fs.persist(); err != nil {
			t.Fatal(err)
		}
	}
	issue(a, 3)
	issue(b, 3)
	if got := outputCount(t, fs, a) + outputCount(t, fs, b); got != 6 {
		t.Fatalf("outputs after issue: %d, want 6", got)
	}

	// Stored columns are those the per-output statements wrote.
	ctx := context.Background()
	tx, _ := fs.postgres().pool.Begin(ctx)
	_ = setTenant(ctx, tx, a)
	var status, key, ds, fsha, runFrom string
	var fv int
	if err := tx.QueryRow(ctx, `SELECT o.status, o.object_key, o.dataset_id, o.file_sha256, o.format_version, r.period_from
		FROM records.register_output o JOIN records.register_run r ON r.tenant_id = o.tenant_id AND r.id = o.run_id WHERE o.tenant_id = $1 LIMIT 1`, a).Scan(&status, &key, &ds, &fsha, &fv, &runFrom); err != nil {
		t.Fatal(err)
	}
	_ = tx.Rollback(ctx)
	if status != "issued" || fsha != sha || fv != 1 || ds != "d-"+a || runFrom != "2026-09" || len(key) < len("issued/out_") || key[:11] != "issued/out_" {
		t.Fatalf("row %s %s %s %s %d %s", status, key, ds, fsha, fv, runFrom)
	}

	// Remove both tenants' outputs behind the process's back. A save of an
	// unchanged document leaves them alone: nothing is rewritten.
	dropOutputs(t, fs, a)
	dropOutputs(t, fs, b)
	fs.mu.Lock()
	err = fs.persist()
	fs.mu.Unlock()
	if err != nil {
		t.Fatal(err)
	}
	if got := outputCount(t, fs, a) + outputCount(t, fs, b); got != 0 {
		t.Fatalf("an unchanged save rewrote %d outputs", got)
	}

	// A sign-in (user and session of tenant a) rewrites a's core rows but no output.
	fs.mu.Lock()
	fs.st.Orgs[a] = workforce.Org{ID: a, Name: "Renamed " + a, Kind: "company", CreatedAt: when}
	err = fs.persist()
	fs.mu.Unlock()
	if err != nil {
		t.Fatal(err)
	}
	if name := tenantName(t, fs, a); name != "Renamed "+a {
		t.Fatalf("changed tenant not rewritten: %q", name)
	}
	if got := outputCount(t, fs, a) + outputCount(t, fs, b); got != 0 {
		t.Fatalf("a core change rewrote %d outputs", got)
	}

	// A new register for b writes all of b's outputs and none of a's.
	issue(b, 4)
	if ca, cb := outputCount(t, fs, a), outputCount(t, fs, b); ca != 0 || cb != 4 {
		t.Fatalf("after b's new register a has %d (want 0), b has %d (want 4)", ca, cb)
	}

	// A save lost to another writer forgets the fingerprints: after reloading,
	// the next save writes every section again.
	if _, err := fs.postgres().pool.Exec(ctx, `UPDATE records.platform_document SET revision = revision + 1 WHERE id = 'state'`); err != nil {
		t.Fatal(err)
	}
	fs.mu.Lock()
	err = fs.persist()
	fs.mu.Unlock()
	if !errors.Is(err, ErrConflict) {
		t.Fatalf("stale revision: %v, want ErrConflict", err)
	}
	fs.mu.Lock()
	if err := fs.syncFromDocs(); err != nil {
		fs.mu.Unlock()
		t.Fatal(err)
	}
	err = fs.persist()
	fs.mu.Unlock()
	if err != nil {
		t.Fatal(err)
	}
	if ca, cb := outputCount(t, fs, a), outputCount(t, fs, b); ca != 3 || cb != 4 {
		t.Fatalf("after a conflict and reload a has %d (want 3), b has %d (want 4)", ca, cb)
	}
}
