package platform

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"interim-registers/compliance"
)

func TestReturnsCalendarAndFilingStatus(t *testing.T) {
	clock := &testClock{t: time.Date(2026, 3, 16, 9, 0, 0, 0, time.UTC)}
	srv, err := NewServer(Config{DataDir: t.TempDir(), Clock: clock.Now, TestModePayments: true}, newFakeLib(), &fakeRenderer{}, compliance.MustNew())
	if err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	mux.Handle("/api/v2/", srv.Handler())
	hs := httptest.NewServer(mux)
	defer func() { hs.Close(); srv.Close() }()
	e := &testEnv{t: t, srv: srv, http: hs, clock: clock}
	a := e.client().mustRegister("returns-a@example.com")
	b := e.client().mustRegister("returns-b@example.com")
	if r := a.do("POST", "/locations", map[string]any{"name": "Bengaluru", "state": "Karnataka", "city": "Bengaluru", "establishment_types": []string{"shop"}}); r.Status != 201 {
		t.Fatalf("location: %d %s", r.Status, r.Body)
	}
	r := a.do("GET", "/returns?from=2026-02&to=2026-02", nil)
	if r.Status != 200 {
		t.Fatalf("list: %d %s", r.Status, r.Body)
	}
	m := r.json(t)
	if m["note"] == "" {
		t.Fatal("the not-filed note must be present")
	}
	var ecr map[string]any
	for _, it := range m["items"].([]any) {
		x := it.(map[string]any)
		if x["obligation"] == "EPF contribution and ECR (monthly)" {
			ecr = x
		}
	}
	// Feb 2026 ECR is due 15 Mar 2026; on 16 Mar it is overdue until recorded.
	if ecr == nil || ecr["due_date"] != "2026-03-15" || ecr["status"] != "overdue" {
		t.Fatalf("ECR item: %v", ecr)
	}
	id := ecr["id"].(string)
	if r := a.do("POST", "/returns/"+id+"/status", map[string]any{"status": "acknowledged"}); r.Status != 400 {
		t.Fatalf("acknowledged without a reference must be refused: %d", r.Status)
	}
	if r := a.do("POST", "/returns/"+id+"/status", map[string]any{"status": "submitted"}); r.Status != 400 {
		t.Fatalf("unknown status accepted: %d", r.Status)
	}
	if r := b.do("POST", "/returns/"+id+"/status", map[string]any{"status": "filed"}); r.Status != 404 {
		t.Fatalf("another organisation changed this return: %d", r.Status)
	}
	if r := a.do("POST", "/returns/"+id+"/status", map[string]any{"status": "filed", "reference": "TRRN-SYNTHETIC-1", "note": "paid via bank"}); r.Status != 200 || r.json(t)["status"] != "filed" {
		t.Fatalf("record filed: %d %s", r.Status, r.Body)
	}
	again := a.do("GET", "/returns?from=2026-02&to=2026-02", nil).json(t)
	for _, it := range again["items"].([]any) {
		x := it.(map[string]any)
		if x["id"] == id && (x["status"] != "filed" || x["reference"] != "TRRN-SYNTHETIC-1" || x["computed_status"] != "overdue") {
			t.Fatalf("recorded status not kept: %v", x)
		}
	}
	if r := a.do("GET", "/returns?from=2026-05&to=2026-01", nil); r.Status != 400 {
		t.Fatalf("bad range accepted: %d", r.Status)
	}
}
