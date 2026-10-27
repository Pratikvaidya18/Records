// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"math/big"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func providerPut(t *testing.T, maker, checker *client, id string, value map[string]any) {
	t.Helper()
	r := settingsPut(maker, "providers."+id, map[string]any{"scope": "platform", "value": value, "reason": "provider go-live test"})
	if r.Status != 202 {
		t.Fatalf("%s: %d %s", id, r.Status, r.Body)
	}
	if d := checker.do("POST", "/settings/changes/"+r.json(t)["id"].(string)+"/decision", map[string]any{"decision": "approve"}); d.Status != 200 {
		t.Fatalf("approve %s: %d %s", id, d.Status, d.Body)
	}
}

// Secrets are references only; DLT fields are checked; a provider that is
// on needs its required fields.
func TestProvidersValidation(t *testing.T) {
	e := platformEnv(t)
	adm := e.persona(adminEmail("platform_admin"))
	bad := []map[string]any{
		{"enabled": true, "mode": "smtp", "fields": map[string]string{"host": "smtp.example.com", "port": "587", "username": "u", "password": "hunter2-plain", "from": "r@example.com"}},
		{"enabled": true, "mode": "smtp", "fields": map[string]string{"host": "smtp.example.com", "port": "587", "username": "u", "password": "file:/etc/../shadow", "from": "r@example.com"}},
		{"enabled": true, "mode": "smtp", "fields": map[string]string{"host": "smtp.example.com"}},
		{"enabled": false, "mode": "pigeon", "fields": map[string]string{}},
		{"enabled": false, "mode": "smtp", "fields": map[string]string{"api_key": "env:X_KEY"}},
	}
	for _, v := range bad {
		if r := settingsPut(adm, "providers.email", map[string]any{"scope": "platform", "value": v, "reason": "x y z"}); r.Status != 422 {
			t.Errorf("accepted %v: %d %s", v, r.Status, r.Body)
		}
	}
	sms := map[string]any{"enabled": true, "mode": "http_api", "fields": map[string]string{"gateway": "msg91", "api_url": "https://sms.example.com/send", "api_key": "env:RECORDS_SMS_KEY",
		"sender_id": "cmplmg", "principal_entity_id": "1101234567890123456", "template_ids": "reminder_due=1107160000000000001"}}
	if r := settingsPut(adm, "providers.sms", map[string]any{"scope": "platform", "value": sms, "reason": "x y z"}); r.Status != 422 || !strings.Contains(string(r.Body), "six capital letters") {
		t.Fatalf("lower-case sender id: %d %s", r.Status, r.Body)
	}
	sms["fields"].(map[string]string)["sender_id"] = "CMPLMG"
	sms["fields"].(map[string]string)["template_ids"] = "reminder_due=12345"
	if r := settingsPut(adm, "providers.sms", map[string]any{"scope": "platform", "value": sms, "reason": "x y z"}); r.Status != 422 {
		t.Fatalf("short template id: %d", r.Status)
	}
	sms["fields"].(map[string]string)["template_ids"] = "reminder_due=1107160000000000001\notp=1107160000000000002"
	if r := settingsPut(adm, "providers.sms", map[string]any{"scope": "platform", "value": sms, "reason": "x y z"}); r.Status != 202 {
		t.Fatalf("valid SMS settings: %d %s", r.Status, r.Body)
	}
	// a stored value never echoes a secret: only the reference is kept
	if b := adm.do("GET", "/settings", nil).Body; strings.Contains(string(b), "hunter2") {
		t.Fatalf("secret stored")
	}
}

// The registry is the source once a provider is stored (after approval);
// until then, and for switches outside the provider, the environment is.
// Switching a provider off in one environment makes it "not configured" there.
func TestProvidersRegistryOverEnvironment(t *testing.T) {
	t.Setenv("RECORDS_ENV", "uat")
	t.Setenv("RECORDS_SMTP_HOST", "env-smtp.example.com")
	t.Setenv("RECORDS_SMTP_PORT", "25")
	t.Setenv("RECORDS_SMTP_USERNAME", "env-user")
	t.Setenv("RECORDS_SMTP_PASSWORD", "env-pass")
	t.Setenv("RECORDS_SMTP_FROM", "env@example.com")
	t.Setenv("RECORDS_NOTIFY_LIVE", "1")
	t.Setenv("RECORDS_TEST_SMTP_SECRET", "from-reference")
	e := newGovEnv(t)
	adm := e.persona(adminEmail("platform_admin"))
	checker := e.persona("checker.demo@records.example")
	if g := e.srv.providerGetenv("email"); g("RECORDS_SMTP_HOST") != "env-smtp.example.com" {
		t.Fatalf("environment fallback lost")
	}
	if !e.srv.alertsNotifiers()["email"].Configured() {
		t.Fatalf("environment email not configured")
	}
	providerPut(t, adm, checker, "email", map[string]any{"enabled": true, "mode": "smtp", "fields": map[string]string{"host": "smtp.records.example", "port": "587",
		"username": "records", "password": "env:RECORDS_TEST_SMTP_SECRET", "from": "records@records.example"}})
	g := e.srv.providerGetenv("email")
	if g("RECORDS_SMTP_HOST") != "smtp.records.example" || g("RECORDS_SMTP_PASSWORD") != "from-reference" || g("RECORDS_NOTIFY_LIVE") != "1" {
		t.Fatalf("registry not the source: %q %q", g("RECORDS_SMTP_HOST"), g("RECORDS_SMTP_PASSWORD"))
	}
	if cfg := smtpConfigFromEnv(g); cfg.Username != "records" {
		t.Fatalf("adapter config: %+v", cfg)
	}
	// off in UAT: the adapter is rebuilt and reads "not configured"
	r := settingsPut(adm, "providers.email", map[string]any{"scope": "environment", "scope_id": "uat", "value": map[string]any{"enabled": false, "mode": "smtp", "fields": map[string]string{}}, "reason": "no email in UAT"})
	checker.do("POST", "/settings/changes/"+r.json(t)["id"].(string)+"/decision", map[string]any{"decision": "approve"})
	if e.srv.alertsNotifiers()["email"].Configured() {
		t.Fatalf("provider switched off in UAT still sends")
	}
	if e.srv.providerGetenv("email")("RECORDS_SMTP_HOST") != "" {
		t.Fatalf("switched-off provider fell back to the environment")
	}
}

// Test connection: SMTP reachability without sending (live not approved);
// signing loads the certificate and signs a test digest; a tenant cannot.
func TestProvidersTestConnection(t *testing.T) {
	e := newGovEnv(t)
	adm := e.persona(adminEmail("platform_admin"))
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			c.Close()
		}
	}()
	_, port, _ := net.SplitHostPort(ln.Addr().String())
	t.Setenv("RECORDS_TEST_SMTP_SECRET", "x")
	email := map[string]any{"enabled": true, "mode": "smtp", "fields": map[string]string{"host": "127.0.0.1", "port": port, "username": "u", "password": "env:RECORDS_TEST_SMTP_SECRET", "from": "r@records.example"}}
	r := adm.do("POST", "/settings/providers/email/test", map[string]any{"value": email})
	if r.Status != 200 {
		t.Fatalf("test: %d %s", r.Status, r.Body)
	}
	body := string(r.Body)
	if strings.Contains(body, `"sent":true`) || !strings.Contains(body, "not sent: live sending is not approved") {
		t.Fatalf("email test: %s", body)
	}
	// signing with a PEM certificate written to files
	dir := t.TempDir()
	key, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	tpl := &x509.Certificate{SerialNumber: big.NewInt(7), Subject: pkix.Name{CommonName: "Records UAT signer (synthetic)"}, NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(time.Hour * 24),
		KeyUsage: x509.KeyUsageDigitalSignature}
	der, _ := x509.CreateCertificate(rand.Reader, tpl, tpl, &key.PublicKey, key)
	kb, _ := x509.MarshalPKCS8PrivateKey(key)
	cert, priv := filepath.Join(dir, "c.pem"), filepath.Join(dir, "k.pem")
	_ = os.WriteFile(cert, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}), 0o600)
	_ = os.WriteFile(priv, pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: kb}), 0o600)
	sign := map[string]any{"enabled": true, "mode": "pem", "fields": map[string]string{"cert_file": "file:" + cert, "key_file": "file:" + priv}}
	r = adm.do("POST", "/settings/providers/signing/test", map[string]any{"value": sign})
	if !strings.Contains(string(r.Body), "a test digest was signed") {
		t.Fatalf("signing test: %s", r.Body)
	}
	missing := map[string]any{"enabled": true, "mode": "pem", "fields": map[string]string{"cert_file": "file:/nonexistent/c.pem", "key_file": "file:/nonexistent/k.pem"}}
	if r := adm.do("POST", "/settings/providers/signing/test", map[string]any{"value": missing}); !strings.Contains(string(r.Body), `"ok":false`) {
		t.Fatalf("missing files passed: %s", r.Body)
	}
	tenant := e.client().mustRegister("providers-tenant@example.com")
	if r := tenant.do("GET", "/settings/providers", nil); r.Status != 403 {
		t.Fatalf("tenant listed providers: %d", r.Status)
	}
	if r := e.persona("checker.demo@records.example").do("POST", "/settings/providers/email/test", map[string]any{}); r.Status != 403 {
		t.Fatalf("checker without settings.write tested a provider: %d", r.Status)
	}
	if l := adm.do("GET", "/settings/providers", nil); l.Status != 200 || strings.Count(string(l.Body), `"adapter"`) != 8 {
		t.Fatalf("providers list: %d %s", l.Status, l.Body)
	}
}
