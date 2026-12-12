// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

import (
	"testing"
	"time"
)

// A validated import survives a restart: the job is listed, its plan can
// still be committed, its error report downloaded; a job interrupted while
// checking is reported as failed rather than "validating" for ever.
func TestOnboardingImportJobsSurviveARestart(t *testing.T) {
	dir := t.TempDir()
	clock := &testClock{t: time.Date(2026, 10, 18, 9, 0, 0, 0, time.UTC)}
	e := newEnvAt(t, dir, clock)
	a := e.client().mustRegister("restart@example.com")
	good := a.startImport(importWorkbook(t, nil, [][]string{locRowOf("RS01", "Synthetic restart site", "", "641604", "", "factory", "")}, nil, nil))
	bad := a.startImport(importWorkbook(t, nil, [][]string{locRowOf("RS02", "Synthetic bad site", "", "12", "", "factory", "")}, nil, nil))
	if good["status"] != "ready" || bad["status"] != "invalid" {
		t.Fatalf("before restart %v / %v", good["status"], bad["status"])
	}
	// a job left mid-check by a crash
	stuck := OnboardingImportJob{ID: "imp_0123456789abcdef01234567", OrgID: a.org, Status: "validating", Filename: "stuck.xlsx", CreatedAt: clock.Now()}
	if err := e.srv.repo.PutOnboardingImport(stuck); err != nil {
		t.Fatal(err)
	}
	e.http.Close()
	e.srv.Close()

	e2 := newEnvAt(t, dir, clock)
	b := e2.client()
	login := b.do("POST", "/auth/login", map[string]any{"email": "restart@example.com", "password": "correct horse battery"})
	if login.Status != 200 {
		t.Fatalf("login %d %s", login.Status, login.Body)
	}
	b.csrf = login.json(t)["csrf"].(string)
	list := orgTestItems(t, b.do("GET", "/onboarding/imports", nil))
	byID := map[string]map[string]any{}
	for _, j := range list {
		byID[j["id"].(string)] = j
	}
	if len(list) != 3 || byID[good["id"].(string)]["status"] != "ready" || byID[stuck.ID]["status"] != "failed" {
		t.Fatalf("after restart %v", list)
	}
	if r := b.do("GET", "/onboarding/imports/"+bad["id"].(string)+"/errors.csv", nil); r.Status != 200 || len(r.Body) < 20 {
		t.Fatalf("error report after restart %d", r.Status)
	}
	done := orgMustStatus(t, b.do("POST", "/onboarding/imports/"+good["id"].(string)+"/commit", nil), 200, "commit after restart")
	if done["status"] != "done" {
		t.Fatalf("commit %v", done)
	}
	if n := len(b.do("GET", "/locations", nil).json(t)["locations"].([]any)); n != 1 {
		t.Fatalf("locations after commit %d", n)
	}
	if r := b.do("POST", "/onboarding/imports/"+stuck.ID+"/commit", nil); r.Status != 409 {
		t.Fatalf("interrupted job commit %d", r.Status)
	}
}
