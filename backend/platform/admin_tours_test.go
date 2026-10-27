// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

import (
	"strings"
	"testing"
)

func tourDoc(steps ...map[string]any) map[string]any {
	return map[string]any{"data": map[string]any{"tours": []any{map[string]any{"id": "end-to-end", "title": "From data to signed registers", "steps": steps}}}}
}

func TestToursValidationPublishAndRead(t *testing.T) {
	e := platformEnv(t)
	cms := e.login(adminEmail("cms_editor"), DemoPassword)
	good := map[string]any{"id": "welcome", "title": "Welcome", "text": "Line one.\nLine two.", "target": "tour-start", "route": "/myspace/records"}

	bad := map[string]map[string]any{
		"html text":         {"id": "a", "title": "T", "text": "<img src=x onerror=alert(1)>"},
		"css selector":      {"id": "a", "title": "T", "text": "x", "target": "div > .r-card"},
		"quote in target":   {"id": "a", "title": "T", "text": "x", "target": `x"]`},
		"external route":    {"id": "a", "title": "T", "text": "x", "route": "https://evil.example/records"},
		"protocol relative": {"id": "a", "title": "T", "text": "x", "route": "//evil.example"},
		"other app route":   {"id": "a", "title": "T", "text": "x", "route": "/admin"},
		"missing title":     {"id": "a", "title": " ", "text": "x"},
		"bad id":            {"id": "A B", "title": "T", "text": "x"},
		"control char":      {"id": "a", "title": "T\x07", "text": "x"},
		"too long":          {"id": "a", "title": "T", "text": strings.Repeat("x", 601)},
	}
	for name, step := range bad {
		if r := cms.do("PUT", "/admin/tours/draft", tourDoc(step)); r.Status != 422 {
			t.Errorf("%s accepted (%d)", name, r.Status)
		}
	}
	if r := cms.do("PUT", "/admin/tours/draft", tourDoc(good, good)); r.Status != 422 {
		t.Errorf("duplicate step ids accepted (%d)", r.Status)
	}
	if r := cms.do("PUT", "/admin/tours/draft", map[string]any{"data": map[string]any{"tours": []any{}, "extra": 1}}); r.Status != 422 {
		t.Errorf("unknown field accepted (%d)", r.Status)
	}

	// a signed-in tenant user reads the tours; nothing is published yet
	user := e.client()
	user.mustRegister("tour.reader@example.test")
	if m := user.do("GET", "/tours", nil).json(t); m["version"].(float64) != 0 || len(m["tours"].([]any)) != 0 {
		t.Fatalf("tours before publish: %v", m)
	}
	if r := e.client().do("GET", "/tours", nil); r.Status != 401 {
		t.Fatalf("anonymous /tours %d", r.Status)
	}
	// the tenant user cannot edit tours
	if r := user.do("PUT", "/admin/tours/draft", tourDoc(good)); r.Status != 403 {
		t.Fatalf("tenant draft %d", r.Status)
	}

	if r := cms.do("PUT", "/admin/tours/draft", tourDoc(good)); r.Status != 200 {
		t.Fatalf("draft %d %s", r.Status, r.Body)
	}
	if m := user.do("GET", "/tours", nil).json(t); len(m["tours"].([]any)) != 0 {
		t.Fatal("draft visible before publish")
	}
	if r := cms.do("POST", "/admin/tours/publish", nil); r.Status != 200 {
		t.Fatalf("publish %d %s", r.Status, r.Body)
	}
	m := user.do("GET", "/tours", nil).json(t)
	tours := m["tours"].([]any)
	if m["version"].(float64) != 1 || len(tours) != 1 || tours[0].(map[string]any)["steps"].([]any)[0].(map[string]any)["target"] != "tour-start" {
		t.Fatalf("published tours: %v", m)
	}

	// rollback to the built-in tours
	if r := cms.do("POST", "/admin/tours/versions/0/rollback", nil); r.Status != 201 {
		t.Fatalf("rollback %d %s", r.Status, r.Body)
	}
	if m := user.do("GET", "/tours", nil).json(t); len(m["tours"].([]any)) != 0 || m["version"].(float64) != 2 {
		t.Fatalf("after rollback: %v", m)
	}
	// the platform administrator may edit tours too; the pricing editor may not
	if r := e.login(adminEmail("pricing_editor"), DemoPassword).do("POST", "/admin/tours/publish", nil); r.Status != 403 {
		t.Fatalf("pricing editor publish %d", r.Status)
	}
}
