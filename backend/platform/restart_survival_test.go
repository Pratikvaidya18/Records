// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"interim-registers/wagebridge"
)

// restart stops the server and opens a new one on the same DATA_DIR (and,
// on PostgreSQL, the same namespace), as a process restart would.
func (e *testEnv) restart() {
	e.t.Helper()
	old := e.srv
	e.http.Close()
	old.Close()
	srv, err := NewServer(old.cfg, old.lib, old.rend, old.comp)
	if err != nil {
		e.t.Fatalf("restart: %v", err)
	}
	srv.retgen = old.retgen
	mux := http.NewServeMux()
	mux.Handle("/api/v2/", srv.Handler())
	hs := httptest.NewServer(mux)
	e.t.Cleanup(func() { hs.Close(); srv.Close() })
	e.srv, e.http = srv, hs
}

func TestStateSurvivesRestart(t *testing.T) {
	e := returnsEnv(t)
	admin := e.login(bulkCompanyAdmin, DemoPassword)
	locs := admin.do("GET", "/locations", nil).json(t)
	e.restart()
	again := e.login(bulkCompanyAdmin, DemoPassword)
	if got := again.do("GET", "/locations", nil).json(t); len(got["locations"].([]any)) != len(locs["locations"].([]any)) || len(got["locations"].([]any)) == 0 {
		t.Fatalf("locations after restart: %d, before %d", len(got["locations"].([]any)), len(locs["locations"].([]any)))
	}
}

// A validated bulk preview (formerly held only in memory) is still listed
// after a restart and can be committed.
func TestBulkPreviewSurvivesRestart(t *testing.T) {
	e := returnsEnv(t)
	admin := e.login(bulkCompanyAdmin, DemoPassword)
	k, _ := bulkKindByID("members")
	head := bulkTemplate(t, admin, "members")
	file := bulkBook(t, k.Sheet, head, []map[string]string{
		{"Email": "restart.member@records.example", "Name": "Restart Member (synthetic)", "Role": "company_user", "Initial Password": "synthetic-pass-2026"}})
	job := admin.bulkRun("members", file)
	if job["status"] != "ready" {
		t.Fatalf("preview: %v", job)
	}
	id := job["id"].(string)
	e.restart()
	admin = e.login(bulkCompanyAdmin, DemoPassword)
	got := admin.do("GET", "/bulk/members/imports/"+id, nil).json(t)
	if got["status"] != "ready" || bulkCount(got, "add") != 1 {
		t.Fatalf("after restart: %v", got)
	}
	if r := admin.do("GET", "/bulk/members/imports/"+id+"/results.csv", nil); r.Status != 200 {
		t.Fatalf("results after restart: %d", r.Status)
	}
	done := admin.bulkCommit("members", id)
	if done["status"] != "done" {
		t.Fatalf("commit after restart: %v", done)
	}
	if _, err := e.srv.repo.UserByEmail("restart.member@records.example"); err != nil {
		t.Fatalf("member not saved: %v", err)
	}
}

// A job interrupted by the restart is reported as failed, not left running.
func TestBulkInterruptedJobFailsAfterRestart(t *testing.T) {
	e := returnsEnv(t)
	admin := e.login(bulkCompanyAdmin, DemoPassword)
	rec := &bulkJobRec{BulkJob: BulkJob{ID: newID("blk_"), OrgID: admin.org, Kind: "members", Status: "validating", Filename: "x.xlsx",
		Counts: map[string]int{}, FileErrors: []string{}, CreatedAt: e.clock.Now()}, data: []byte("PK")}
	e.srv.bulk().put(rec, e.clock.Now())
	e.restart()
	admin = e.login(bulkCompanyAdmin, DemoPassword)
	got := admin.do("GET", "/bulk/members/imports/"+rec.ID, nil).json(t)
	if got["status"] != "failed" {
		t.Fatalf("interrupted job after restart: %v", got)
	}
}

// A wage-restructuring proposal (bridge state formerly held only in memory)
// can be reviewed and applied after a restart.
func TestWagesProposalSurvivesRestart(t *testing.T) {
	e, admin := connTestEnv(t)
	dsList := admin.do("GET", "/datasets", nil).json(t)["datasets"].([]any)
	ds := dsList[0].(map[string]any)
	body := map[string]any{"dataset_id": ds["id"], "period": ds["periods"].([]any)[0].(string)}
	subscribe(t, e, admin.org, wagesModuleID)
	now := e.clock.Now()
	fake := &wagesFake{cap: wagebridge.Capability{Contract: wagebridge.ContractVersion, Provider: "synthetic-only", EngineVersion: "fx-1", RuleVersion: "fx-r1",
		Jurisdiction: "fx", Category: "fx", AsOf: now.Add(-time.Hour), ValidUntil: now.Add(time.Hour), Fields: []string{"basic_pay", "gross_pay"}, Currency: "INR", MoneyScale: 2, Check: true, Restructure: true}}
	wagesProviderOverride = fake
	t.Cleanup(func() { wagesProviderOverride = nil })
	r := admin.do("POST", "/modules/wages_restructuring/proposals", body)
	if r.Status != http.StatusCreated {
		t.Fatalf("propose: %d %s", r.Status, r.Body)
	}
	prop := r.json(t)["proposal"].(map[string]any)
	id, step := prop["id"].(string), map[string]any{"proposal_hash": prop["proposal_hash"]}
	e.restart()
	e.srv.conns.allowLAN = true
	rev := e.login(personaEmail("reviewer"), DemoPassword)
	if r := rev.do("POST", "/modules/wages_restructuring/proposals/"+id+"/review", step); r.Status != http.StatusOK {
		t.Fatalf("review after restart: %d %s", r.Status, r.Body)
	}
	e.restart()
	e.srv.conns.allowLAN = true
	rev = e.login(personaEmail("reviewer"), DemoPassword)
	if r := rev.do("POST", "/modules/wages_restructuring/proposals/"+id+"/apply", step); r.Status != http.StatusOK {
		t.Fatalf("apply after restart: %d %s", r.Status, r.Body)
	}
}
