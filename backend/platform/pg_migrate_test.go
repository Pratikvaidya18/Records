// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

// TestMigrateDataDirRoundTrip fills a file DATA_DIR through the API (demo
// seed, members, an audit trail, a bulk preview), migrates it into an empty
// namespace, checks the report, and serves the same data from PostgreSQL.
func TestMigrateDataDirRoundTrip(t *testing.T) {
	sc := pgTestStore(t, pgRandomNamespace())
	t.Setenv("RECORDS_STORE", "file")
	e := returnsEnv(t)
	admin := e.login(bulkCompanyAdmin, DemoPassword)
	k, _ := bulkKindByID("members")
	file := bulkBook(t, k.Sheet, bulkTemplate(t, admin, "members"), []map[string]string{
		{"Email": "migrated.member@records.example", "Name": "Migrated Member (synthetic)", "Role": "company_user", "Initial Password": "synthetic-pass-2026"}})
	job := admin.bulkCommit("members", admin.bulkRun("members", file)["id"].(string))
	if job["status"] != "done" {
		t.Fatalf("bulk: %v", job)
	}
	wantLocs := len(admin.do("GET", "/locations", nil).json(t)["locations"].([]any))
	wantAudit := len(admin.do("GET", "/audit?limit=500", nil).json(t)["items"].([]any))
	dir := e.srv.cfg.DataDir
	e.http.Close()
	e.srv.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	rep, err := MigrateDataDir(ctx, dir, sc)
	if err != nil {
		t.Fatal(err)
	}
	if !rep.OK || rep.StateHash != rep.StateHashAfter || len(rep.Sections) == 0 || len(rep.Documents) == 0 {
		t.Fatalf("report: ok=%v problems=%v sections=%d documents=%d", rep.OK, rep.Problems, len(rep.Sections), len(rep.Documents))
	}
	// a second run into the same namespace is refused
	if _, err := MigrateDataDir(ctx, dir, sc); err == nil {
		t.Fatal("migration into a non-empty namespace accepted")
	}

	cfg := e.srv.cfg
	cfg.Store = sc
	srv, err := NewServer(cfg, e.srv.lib, e.srv.rend, e.srv.comp)
	if err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	mux.Handle("/api/v2/", srv.Handler())
	hs := httptest.NewServer(mux)
	t.Cleanup(func() { hs.Close(); srv.Close() })
	e.srv, e.http = srv, hs
	admin = e.login(bulkCompanyAdmin, DemoPassword)
	if got := len(admin.do("GET", "/locations", nil).json(t)["locations"].([]any)); got != wantLocs {
		t.Fatalf("locations from postgres %d, files %d", got, wantLocs)
	}
	if _, err := srv.repo.UserByEmail("migrated.member@records.example"); err != nil {
		t.Fatalf("member: %v", err)
	}
	if got := len(admin.do("GET", "/audit?limit=500", nil).json(t)["items"].([]any)); got < wantAudit {
		t.Fatalf("audit entries from postgres %d, files %d", got, wantAudit)
	}
	if v := admin.do("GET", "/audit/verify", nil); v.Status != 200 {
		t.Fatalf("audit verify after migration: %d %s", v.Status, v.Body)
	}
}
