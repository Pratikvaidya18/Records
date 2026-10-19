// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"interim-registers/compliance"
)

// Every item a returns list shows can be recorded as filed. An owner-calendar
// row stands alone in a list that starts at its due month but is folded into
// the researched item in a longer range, so it must still be found then
// (QA scenario SC-266, PG-22).
func TestStatusForAnItemOnlyListedInAShortWindow(t *testing.T) {
	clock := &testClock{t: time.Date(2026, 10, 19, 9, 0, 0, 0, time.UTC)}
	srv, err := NewServer(Config{DataDir: t.TempDir(), Clock: clock.Now, TestModePayments: true}, newFakeLib(), &fakeRenderer{}, compliance.MustNew())
	if err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	mux.Handle("/api/v2/", srv.Handler())
	hs := httptest.NewServer(mux)
	defer func() { hs.Close(); srv.Close() }()
	e := &testEnv{t: t, srv: srv, http: hs, clock: clock}
	a := e.client().mustRegister("window@example.com")
	if r := a.do("POST", "/locations", map[string]any{"name": "Bengaluru", "state": "Karnataka", "city": "Bengaluru", "establishment_types": []string{"shop"}}); r.Status != 201 {
		t.Fatalf("location: %d %s", r.Status, r.Body)
	}
	short := a.do("GET", "/returns?from=2026-09&to=2026-12", nil).json(t)["items"].([]any)
	long := map[string]bool{}
	for _, it := range a.do("GET", "/returns?from=2024-01&to=2026-12", nil).json(t)["items"].([]any) {
		long[it.(map[string]any)["id"].(string)] = true
	}
	tried := 0
	for _, it := range short {
		x := it.(map[string]any)
		if long[x["id"].(string)] {
			continue
		}
		tried++
		if r := a.do("POST", "/returns/"+x["id"].(string)+"/status", map[string]any{"status": "filed", "reference": "SYN-1"}); r.Status != 200 {
			t.Fatalf("%s (%s, due %s): %d %s", x["id"], x["origin"], x["due_date"], r.Status, r.Body)
		}
	}
	if tried == 0 {
		t.Skip("no item differs between the windows with this calendar")
	}
}
