package platform

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"sync"
	"testing"
	"time"
)

func userJSON(t *testing.T, u User) string {
	t.Helper()
	b, err := json.Marshal(u)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// memUser is the document's copy of a user (the in-memory state every
// FileStore write starts from).
func memUser(f *FileStore, id string) (User, error) {
	f.mu.RLock()
	defer f.mu.RUnlock()
	u, ok := f.st.Users[id]
	if !ok {
		return User{}, ErrNotFound
	}
	return u, nil
}

func bodyUserIDs(t *testing.T, e *testEnv) map[string]bool {
	t.Helper()
	var raw []byte
	if err := e.srv.repo.(*FileStore).postgres().Pool().QueryRow(context.Background(), "SELECT COALESCE(body->'users', '{}'::jsonb) FROM records.platform_document WHERE id = 'state'").Scan(&raw); err != nil {
		t.Fatal(err)
	}
	m := map[string]json.RawMessage{}
	if string(raw) != "null" {
		if err := json.Unmarshal(raw, &m); err != nil {
			t.Fatal(err)
		}
	}
	out := map[string]bool{}
	for k := range m {
		out[k] = true
	}
	return out
}

// Users live in app_user: the document body no longer carries them, every
// field survives, a fresh replica loads them and can sign them in, and a
// deletion on one replica reaches the other.
func TestUsersLiveInTables(t *testing.T) {
	dsn := pgFreshDB(t)
	clock := &testClock{t: time.Now().UTC()}
	a := pgEnv(t, dsn, clock, 0)
	tag := strconv.FormatInt(time.Now().UnixNano(), 36)
	email := "ut-" + tag + "@example.com"
	c := a.client().mustRegister(email)
	fa := a.srv.repo.(*FileStore)
	admin, err := fa.UserByEmail(email)
	if err != nil {
		t.Fatal(err)
	}
	when := clock.Now().Truncate(time.Second)
	full := User{ID: newID("usr_"), OrgID: c.org, Name: "", Email: "full-" + tag + "@example.com", PasswordHash: admin.PasswordHash, CreatedAt: when,
		Role: "location_user", LocationIDs: []string{"loc_not_in_org"}, LastLoginAt: &when, PasswordChangedAt: when, PwGen: 3,
		ResetHash: "abc", ResetExpires: when.Add(time.Hour), MFASecret: "SECRETXYZ", MFAPending: "PENDINGXYZ", MFAEnabled: true,
		Consents: []UserConsent{{ID: "c1", Purpose: "processing", Law: "dpdp", GrantedAt: when}}}
	if err := fa.PutUser(full); err != nil {
		t.Fatal(err)
	}
	in := bodyUserIDs(t, a)
	if in[admin.ID] || in[full.ID] {
		t.Fatalf("the document body still carries users: %v", in)
	}
	want, _ := memUser(fa, full.ID)
	if userJSON(t, want) != userJSON(t, full) {
		t.Fatalf("writer copy changed:\n got %s\nwant %s", userJSON(t, want), userJSON(t, full))
	}
	b := pgEnv(t, dsn, clock, 0) // a fresh replica
	fb := b.srv.repo.(*FileStore)
	got, err := memUser(fb, full.ID)
	if err != nil {
		t.Fatal(err)
	}
	if userJSON(t, got) != userJSON(t, full) {
		t.Fatalf("replica copy differs:\n got %s\nwant %s", userJSON(t, got), userJSON(t, full))
	}
	if pgu, err := fb.UserByID(full.ID); err != nil || !pgu.MFAEnabled || pgu.MFASecret != full.MFASecret || pgu.MFAPending != full.MFAPending {
		t.Fatalf("the table read of the user drops MFA state: %+v (%v)", pgu, err)
	}
	gotAdmin, _ := memUser(fb, admin.ID)
	adminNow, _ := memUser(fa, admin.ID)
	if gotAdmin.ID != admin.ID || gotAdmin.PasswordHash != admin.PasswordHash || gotAdmin.Role != adminNow.Role || gotAdmin.Email != admin.Email {
		t.Fatalf("admin on the replica: %+v", gotAdmin)
	}
	cb := b.client()
	if r := cb.do("POST", "/auth/login", map[string]any{"email": email, "password": "correct horse battery"}); r.Status != http.StatusOK {
		t.Fatalf("sign-in on the fresh replica: %d %s", r.Status, r.Body)
	}
	if err := fa.DeleteUser(c.org, full.ID); err != nil {
		t.Fatal(err)
	}
	if err := fb.Refresh(context.Background()); err != nil {
		t.Fatal(err)
	}
	if _, err := memUser(fb, full.ID); err == nil {
		t.Fatal("a deleted user is still loaded on the other replica")
	}
	c2 := pgEnv(t, dsn, clock, 0)
	if _, err := memUser(c2.srv.repo.(*FileStore), full.ID); err == nil {
		t.Fatal("a deleted user comes back on a fresh replica")
	}
}

// Two replicas add users to one org at the same time: all land and both see
// them all.
func TestUsersConcurrentAcrossReplicas(t *testing.T) {
	dsn := pgFreshDB(t)
	clock := &testClock{t: time.Now().UTC()}
	a := pgEnv(t, dsn, clock, 0)
	b := pgEnv(t, dsn, clock, 0)
	tag := strconv.FormatInt(time.Now().UnixNano(), 36)
	c := a.client().mustRegister("uc-" + tag + "@example.com")
	fa, fb := a.srv.repo.(*FileStore), b.srv.repo.(*FileStore)
	if err := fb.Refresh(context.Background()); err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	ids := make([]string, 16)
	for i := range ids {
		ids[i] = newID("usr_")
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			f := []*FileStore{fa, fb}[i%2]
			u := User{ID: ids[i], OrgID: c.org, Name: fmt.Sprintf("U%d", i), Email: fmt.Sprintf("uc%d-%s@example.com", i, tag), PasswordHash: "h", CreatedAt: clock.Now(), Role: "viewer"}
			if err := f.PutUser(u); err != nil {
				t.Errorf("put %d: %v", i, err)
			}
		}(i)
	}
	wg.Wait()
	for name, f := range map[string]*FileStore{"a": fa, "b": fb} {
		if err := f.Refresh(context.Background()); err != nil {
			t.Fatal(err)
		}
		for i, id := range ids {
			if _, err := f.UserByID(id); err != nil {
				t.Fatalf("%s misses user %d", name, i)
			}
		}
	}
	if in := bodyUserIDs(t, a); len(in) != 0 {
		t.Fatalf("body carries %d users", len(in))
	}
}

// A document from before the split (users in the body, rows without
// doc_rev) loads losslessly; the first write moves the users into the rows;
// the rollback script puts them back into the body.
func TestUsersBackfillFromOldDocument(t *testing.T) {
	dsn := pgFreshDB(t)
	clock := &testClock{t: time.Now().UTC()}
	a := pgEnv(t, dsn, clock, 0)
	tag := strconv.FormatInt(time.Now().UnixNano(), 36)
	c := a.client().mustRegister("ub-" + tag + "@example.com")
	fa := a.srv.repo.(*FileStore)
	when := clock.Now().Truncate(time.Second)
	m := User{ID: newID("usr_"), OrgID: c.org, Name: "Member", Email: "ubm-" + tag + "@example.com", PasswordHash: "h", CreatedAt: when, Role: "viewer", MFASecret: "S1", MFAEnabled: true}
	if err := fa.PutUser(m); err != nil {
		t.Fatal(err)
	}
	fa.mu.RLock()
	all := map[string]User{}
	for k, u := range fa.st.Users {
		all[k] = u
	}
	fa.mu.RUnlock()
	allJ, _ := json.Marshal(all)
	pool := fa.postgres().Pool()
	ctx := context.Background()
	// what an older release left behind
	if _, err := pool.Exec(ctx, "UPDATE records.platform_document SET body = jsonb_set(body, '{users}', $1::jsonb), revision = revision + 1 WHERE id = 'state'", allJ); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, "UPDATE records.app_user SET detail = detail - 'doc_rev' - 'doc_id' - 'mfa_secret' - 'mfa_enabled' - 'role' - 'name' - 'location_ids'"); err != nil {
		t.Fatal(err)
	}
	b := pgEnv(t, dsn, clock, 0)
	fb := b.srv.repo.(*FileStore)
	for id, u := range all {
		got, err := memUser(fb, id)
		if err != nil || userJSON(t, got) != userJSON(t, u) {
			t.Fatalf("old document user %s: %v\n got %s\nwant %s", id, err, userJSON(t, got), userJSON(t, u))
		}
	}
	// a replica that opens on the old document projects the users (rows get
	// doc_rev); the next write leaves them out of the body
	if err := fb.PutUser(User{ID: newID("usr_"), OrgID: c.org, Name: "Late", Email: "ubl-" + tag + "@example.com", PasswordHash: "h", CreatedAt: when}); err != nil {
		t.Fatal(err)
	}
	if in := bodyUserIDs(t, b); len(in) != 0 {
		t.Fatalf("body still carries %d users after a write", len(in))
	}
	c3 := pgEnv(t, dsn, clock, 0)
	f3 := c3.srv.repo.(*FileStore)
	for id, u := range all {
		got, err := memUser(f3, id)
		if err != nil || userJSON(t, got) != userJSON(t, u) {
			t.Fatalf("after the move, user %s: %v\n got %s\nwant %s", id, err, userJSON(t, got), userJSON(t, u))
		}
	}
	// rollback script: every user back in the body, as the older release reads it
	sqlb, err := os.ReadFile(filepath.Join("..", "storage", "docsplit_rollback_users.sql"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, string(sqlb)); err != nil {
		t.Fatal(err)
	}
	var raw []byte
	if err := pool.QueryRow(ctx, "SELECT body->'users' FROM records.platform_document WHERE id = 'state'").Scan(&raw); err != nil {
		t.Fatal(err)
	}
	back := map[string]User{}
	if err := json.Unmarshal(raw, &back); err != nil {
		t.Fatal(err)
	}
	for id, u := range all {
		if userJSON(t, back[id]) != userJSON(t, u) {
			t.Fatalf("rollback body user %s:\n got %s\nwant %s", id, userJSON(t, back[id]), userJSON(t, u))
		}
	}
	if len(back) != len(all)+1 {
		t.Fatalf("rollback body has %d users, want %d", len(back), len(all)+1)
	}
}

// Users the tables cannot hold stay in the body; a stale writer cannot
// overwrite a newer row.
func TestUsersKeptInBodyAndStaleRowGuard(t *testing.T) {
	dsn := pgFreshDB(t)
	clock := &testClock{t: time.Now().UTC()}
	a := pgEnv(t, dsn, clock, 0)
	tag := strconv.FormatInt(time.Now().UnixNano(), 36)
	c := a.client().mustRegister("uk-" + tag + "@example.com")
	fa := a.srv.repo.(*FileStore)
	up := User{ID: newID("usr_"), OrgID: c.org, Name: "Upper", Email: "UK2-" + tag + "@example.com", PasswordHash: "h", CreatedAt: clock.Now()}
	low := User{ID: newID("usr_"), OrgID: c.org, Name: "Lower", Email: "uk2-" + tag + "@example.com", PasswordHash: "h", CreatedAt: clock.Now()}
	nopw := User{ID: newID("usr_"), OrgID: c.org, Name: "No password", Email: "uk3-" + tag + "@example.com", CreatedAt: clock.Now()}
	for _, u := range []User{up, low, nopw} {
		if err := fa.PutUser(u); err != nil {
			t.Fatal(err)
		}
	}
	in := bodyUserIDs(t, a)
	if !in[up.ID] || !in[low.ID] || !in[nopw.ID] || len(in) != 3 {
		t.Fatalf("body users %v, want exactly the two case-colliding emails and the one without a password", in)
	}
	b := pgEnv(t, dsn, clock, 0)
	for _, u := range []User{up, low, nopw} {
		if got, err := memUser(b.srv.repo.(*FileStore), u.ID); err != nil || userJSON(t, got) != userJSON(t, u) {
			t.Fatalf("user %s on the replica: %v", u.Name, err)
		}
	}
	pool := fa.postgres().Pool()
	ctx := context.Background()
	admin, _ := fa.UserByEmail("uk-" + tag + "@example.com")
	var rev int64
	if err := pool.QueryRow(ctx, "SELECT (detail->>'doc_rev')::bigint FROM records.app_user WHERE id = $1", admin.ID).Scan(&rev); err != nil || rev == 0 {
		t.Fatalf("admin row doc_rev %d (%v)", rev, err)
	}
	stale := userDetailOf(admin)
	stale.DocRev = rev - 1
	stale.Name = "STALE"
	sb, _ := json.Marshal(stale)
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	if _, err := tx.Exec(ctx, "SELECT set_config('records.actor', $1, true)", admin.ID); err != nil {
		t.Fatal(err)
	}
	ct, err := tx.Exec(ctx, "INSERT INTO records.app_user (id, email, name, password_hash, home_tenant_id, detail) VALUES ($1, $2, 'STALE', $3, $4, $5::jsonb) ON CONFLICT (id) DO UPDATE SET name = EXCLUDED.name, detail = EXCLUDED.detail WHERE COALESCE((records.app_user.detail ->> 'doc_rev')::bigint, 0) <= COALESCE((EXCLUDED.detail ->> 'doc_rev')::bigint, 0)",
		admin.ID, admin.Email, admin.PasswordHash, c.org, sb)
	if err != nil {
		t.Fatal(err)
	}
	if ct.RowsAffected() != 0 {
		t.Fatal("the guarded upsert replaced a newer row with a stale one")
	}
}
