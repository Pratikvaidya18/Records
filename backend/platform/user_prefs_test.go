// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// prefsEnvAt starts a server on dir with the given store (zero: file).
func prefsEnvAt(t *testing.T, dir string, sc StoreConfig) *testEnv {
	t.Helper()
	clock := &testClock{t: time.Date(2026, 10, 18, 9, 0, 0, 0, time.UTC)}
	rend := &fakeRenderer{}
	srv, err := NewServer(Config{DataDir: dir, Clock: clock.Now, TestModePayments: true, Store: sc}, newFakeLib(), rend, fakeCompliance{})
	if err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	mux.Handle("/api/v2/", srv.Handler())
	hs := httptest.NewServer(mux)
	e := &testEnv{t: t, srv: srv, http: hs, rend: rend, clock: clock, dir: dir}
	t.Cleanup(func() { hs.Close(); srv.Close() })
	return e
}

func tourOf(t *testing.T, r resp) map[string]any {
	t.Helper()
	if r.Status != 200 {
		t.Fatalf("preferences %d %s", r.Status, r.Body)
	}
	return r.json(t)["tour"].(map[string]any)
}

// Tour progress is stored per user on both stores, survives a restart, is
// only ever the caller's own, and only grows.
func TestUserPreferencesBothStores(t *testing.T) {
	for _, store := range []string{"file", "postgres"} {
		t.Run(store, func(t *testing.T) {
			var sc StoreConfig
			if store == "postgres" {
				sc = pgTestStore(t, pgRandomNamespace())
			}
			dir := t.TempDir()
			e := prefsEnvAt(t, dir, sc)
			a := e.client().mustRegister("prefs.a@example.com")
			b := e.client().mustRegister("prefs.b@example.com")

			// defaults
			if tour := tourOf(t, a.do("GET", "/me/preferences", nil)); tour["offered"] != false || len(tour["tours"].(map[string]any)) != 0 {
				t.Fatalf("defaults: %v", tour)
			}
			// offered and skipped
			tour := tourOf(t, a.do("PUT", "/me/preferences", map[string]any{"tour": map[string]any{"offered": true, "tours": map[string]string{"end-to-end": "skipped"}}}))
			if tour["offered"] != true || tour["tours"].(map[string]any)["end-to-end"] != "skipped" {
				t.Fatalf("after put: %v", tour)
			}
			// done wins over skipped; a later skip does not undo it; offered never goes back
			tourOf(t, a.do("PUT", "/me/preferences", map[string]any{"tour": map[string]any{"tours": map[string]string{"end-to-end": "done", "returns-desk": "skipped"}}}))
			tour = tourOf(t, a.do("PUT", "/me/preferences", map[string]any{"tour": map[string]any{"offered": false, "tours": map[string]string{"end-to-end": "skipped"}}}))
			if tour["offered"] != true || tour["tours"].(map[string]any)["end-to-end"] != "done" || tour["tours"].(map[string]any)["returns-desk"] != "skipped" {
				t.Fatalf("grow-only: %v", tour)
			}
			// another user sees only their own record
			if tour := tourOf(t, b.do("GET", "/me/preferences", nil)); tour["offered"] != false {
				t.Fatalf("user B sees user A's preferences: %v", tour)
			}
			// bad input is refused and changes nothing
			for name, body := range map[string]any{
				"bad state":     map[string]any{"tour": map[string]any{"tours": map[string]string{"end-to-end": "maybe"}}},
				"bad tour id":   map[string]any{"tour": map[string]any{"tours": map[string]string{"../x": "done"}}},
				"unknown field": map[string]any{"tour": map[string]any{"offered": true}, "user_id": "someone-else"},
				"no section":    map[string]any{},
			} {
				if r := b.do("PUT", "/me/preferences", body); r.Status != 400 && r.Status != 422 {
					t.Errorf("%s accepted: %d %s", name, r.Status, r.Body)
				}
			}
			if tour := tourOf(t, b.do("GET", "/me/preferences", nil)); tour["offered"] != false {
				t.Fatalf("refused input changed B: %v", tour)
			}
			// anonymous callers have no preferences
			if r := e.client().do("GET", "/me/preferences", nil); r.Status != 401 {
				t.Fatalf("anonymous GET %d", r.Status)
			}
			if r := e.client().do("PUT", "/me/preferences", map[string]any{"tour": map[string]any{"offered": true}}); r.Status != 401 && r.Status != 403 {
				t.Fatalf("anonymous PUT %d", r.Status)
			}

			// where the record lives
			name := filepath.Join("preferences", a.org)
			if store == "file" {
				files, _ := os.ReadDir(filepath.Join(dir, name))
				if len(files) != 1 {
					t.Fatalf("file store: %d records under %s", len(files), name)
				}
			} else {
				pg := e.srv.pg
				ctx := context.Background()
				conn, err := pg.pool.Acquire(ctx)
				if err != nil {
					t.Fatal(err)
				}
				tx, err := conn.Begin(ctx)
				if err != nil {
					t.Fatal(err)
				}
				count := func(org string) int {
					if _, err := tx.Exec(ctx, "SELECT set_config('records.org_id', $1, true)", org); err != nil {
						t.Fatal(err)
					}
					var n int
					if err := tx.QueryRow(ctx, "SELECT count(*) FROM records_platform.documents WHERE ns = $1 AND name LIKE 'preferences/%'", pg.ns).Scan(&n); err != nil {
						t.Fatal(err)
					}
					return n
				}
				// A has one record; B has none (B never saved); each tenant sees only its own
				if n := count(a.org); n != 1 {
					t.Errorf("tenant A sees %d preference records", n)
				}
				if n := count(b.org); n != 0 {
					t.Errorf("tenant B sees %d preference records", n)
				}
				_ = tx.Rollback(ctx)
				conn.Release()
				if _, err := os.Stat(filepath.Join(dir, name)); err == nil {
					t.Error("postgres store also wrote a file")
				}
			}

			// restart: the progress is still there
			e.http.Close()
			e.srv.Close()
			e2 := prefsEnvAt(t, dir, sc)
			a2 := e2.client()
			if r := a2.do("POST", "/auth/login", map[string]any{"email": "prefs.a@example.com", "password": "correct horse battery"}); r.Status != 200 {
				t.Fatalf("login after restart %d %s", r.Status, r.Body)
			} else {
				a2.csrf = r.json(t)["csrf"].(string)
			}
			if tour := tourOf(t, a2.do("GET", "/me/preferences", nil)); tour["offered"] != true || tour["tours"].(map[string]any)["end-to-end"] != "done" {
				t.Fatalf("after restart: %v", tour)
			}
		})
	}
}
