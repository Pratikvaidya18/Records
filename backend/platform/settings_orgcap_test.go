// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

import (
	"bytes"
	"mime/multipart"
	"strings"
	"testing"
)

func orgCapUpload(c *client, size int) resp {
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	fw, _ := mw.CreateFormFile("file", "big.csv")
	fw.Write([]byte("employee_code,name\n"))
	fw.Write(bytes.Repeat([]byte("E,x\n"), size/4))
	mw.Close()
	return c.raw("POST", "/datasets/upload", &buf, mw.FormDataContentType(), map[string]string{"X-CSRF-Token": c.csrf})
}

// D-028: Karma raises the upload size for one organisation (sensitive: a
// second person approves); it applies to that organisation only, and a
// tenant administrator can see but not change or request it through settings.
func TestUploadCapPerOrganisation(t *testing.T) {
	e := newGovEnv(t)
	adm := e.persona(adminEmail("platform_admin"))
	checker := e.persona("checker.demo@records.example")
	a := e.client().mustRegister("cap-a@example.com")
	b := e.client().mustRegister("cap-b@example.com")
	aOrg := a.do("GET", "/me", nil).json(t)["org"].(map[string]any)["id"].(string)
	// the picker lists tenant organisations to the platform team only
	if r := adm.do("GET", "/settings/orgs?q=cap-a", nil); r.Status != 200 || !strings.Contains(string(r.Body), aOrg) || strings.Contains(string(r.Body), "cap-b") {
		t.Fatalf("org picker: %d %s", r.Status, r.Body)
	}
	if r := a.do("GET", "/settings/orgs", nil); r.Status != 403 {
		t.Fatalf("tenant used the org picker: %d", r.Status)
	}
	// a lower platform value so the test files stay small: 2 MB everywhere, 4 MB for A
	r := settingsPut(adm, "uploads.max_bytes", map[string]any{"scope": "platform", "value": 2 << 20, "reason": "test"})
	checker.do("POST", "/settings/changes/"+r.json(t)["id"].(string)+"/decision", map[string]any{"decision": "approve"})
	r = settingsPut(adm, "uploads.max_bytes", map[string]any{"scope": "org", "scope_id": aOrg, "value": 4 << 20, "reason": "large monthly payroll workbook"})
	if r.Status != 202 {
		t.Fatalf("org override applied without a second person: %d %s", r.Status, r.Body)
	}
	if e.srv.kUploadMax(aOrg) != 2<<20 {
		t.Fatal("pending override in force")
	}
	if d := adm.do("POST", "/settings/changes/"+r.json(t)["id"].(string)+"/decision", map[string]any{"decision": "approve"}); d.Status != 403 {
		t.Fatalf("maker approved: %d", d.Status)
	}
	if d := checker.do("POST", "/settings/changes/"+r.json(t)["id"].(string)+"/decision", map[string]any{"decision": "approve"}); d.Status != 200 {
		t.Fatalf("approve: %d %s", d.Status, d.Body)
	}
	bOrg := b.do("GET", "/me", nil).json(t)["org"].(map[string]any)["id"].(string)
	if e.srv.kUploadMax(aOrg) != 4<<20 || e.srv.kUploadMax(bOrg) != 2<<20 {
		t.Fatalf("caps: A %d B %d", e.srv.kUploadMax(aOrg), e.srv.kUploadMax(bOrg))
	}
	// a 3 MB file: refused for B, read for A
	if r := orgCapUpload(b, 3<<20); r.Status != 413 {
		t.Fatalf("B: %d %.200s", r.Status, r.Body)
	}
	if r := orgCapUpload(a, 3<<20); r.Status == 413 {
		t.Fatalf("A refused under its own cap: %.200s", r.Body)
	}
	// tenants see the value and its source; they cannot change it
	it := settingsItem(t, a, "uploads.max_bytes", "")
	eff := it["effective"].(map[string]any)
	if eff["source"] != "org" || eff["value"].(float64) != 4<<20 || it["can_edit"].(map[string]any)["org"] == true {
		t.Fatalf("tenant view: %v", it)
	}
	if r := settingsPut(a, "uploads.max_bytes", map[string]any{"scope": "org", "value": 100 << 20, "reason": "we want more"}); r.Status != 403 {
		t.Fatalf("tenant raised its own cap: %d", r.Status)
	}
	if v, src := settingsEffective(t, b, "uploads.max_bytes", ""); src != "platform" || v.(float64) != 2<<20 {
		t.Fatalf("B sees %v %s", v, src)
	}
	// the frontend pre-check reads the organisation's value
	if pub := a.do("GET", "/settings/environment", nil).json(t)["public"].(map[string]any); pub["uploads.max_bytes"].(float64) != 4<<20 {
		t.Fatalf("public value for A: %v", pub["uploads.max_bytes"])
	}
	if pub := b.do("GET", "/settings/environment", nil).json(t)["public"].(map[string]any); pub["uploads.max_bytes"].(float64) != 2<<20 {
		t.Fatalf("public value for B: %v", pub["uploads.max_bytes"])
	}
}
