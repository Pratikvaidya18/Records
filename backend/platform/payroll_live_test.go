package platform

import (
	"strings"
	"testing"
)

func TestPayrollLinkStaysDraftAndRejectsASecret(t *testing.T) {
	e := newEnv(t)
	c := e.client().mustRegister("payroll-link@example.com")
	if r := c.do("POST", "/payroll/connections", map[string]any{"vendor": "keka", "status": "active", "secret_ref": "vault:keka"}); r.Status != 422 || !strings.Contains(string(r.Body), "not live") {
		t.Fatalf("active link accepted: %d %s", r.Status, r.Body)
	}
	if r := c.do("POST", "/payroll/connections", map[string]any{"vendor": "keka", "secret": "raw-password"}); r.Status != 422 {
		t.Fatalf("raw secret stored: %d %s", r.Status, r.Body)
	}
	if r := c.do("POST", "/payroll/connections", map[string]any{"vendor": "keka", "secret_ref": "vault:keka"}); r.Status != 201 || !strings.Contains(string(r.Body), `"live":false`) || !strings.Contains(string(r.Body), `"draft"`) {
		t.Fatalf("draft link: %d %s", r.Status, r.Body)
	}
	body := string(c.do("GET", "/payroll/sources", nil).Body)
	if !strings.Contains(body, `"not_connected"`) || !strings.Contains(body, "keka") || !strings.Contains(body, "vault:keka") {
		t.Fatalf("sources: %s", body)
	}
	if strings.Contains(body, "raw-password") {
		t.Fatal("password was returned")
	}
}

func TestExcelRequestNeedsARealBundle(t *testing.T) {
	e := newEnv(t)
	c := e.client().mustRegister("excel-link@example.com")
	r := c.do("POST", "/excel-requests", map[string]any{"bundle_id": "missing", "item": 1})
	if r.Status != 404 {
		t.Fatalf("missing bundle: %d %s", r.Status, r.Body)
	}
}
