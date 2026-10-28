package platform

import "testing"

func TestOutputFeedback(t *testing.T) {
	e := newEnv(t)
	c := e.client().mustRegister("feedback@example.test")
	r := c.do("POST", "/output-feedback", map[string]any{"moment": "produced", "useful": "change", "note": "Day 3 should show CL, not a blank."})
	if r.Status != 201 {
		t.Fatalf("post %d %s", r.Status, r.Body)
	}
	got := c.do("GET", "/output-feedback", nil)
	if got.Status != 200 || len(got.json(t)["items"].([]any)) != 1 {
		t.Fatalf("list %d %s", got.Status, got.Body)
	}
	bad := c.do("POST", "/output-feedback", map[string]any{"moment": "produced", "useful": "change", "note": "short"})
	if bad.Status != 422 {
		t.Fatalf("short note %d", bad.Status)
	}
}
