// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package e2e

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"interim-registers/compliance"
	"interim-registers/svc"
	"interim-registers/svc/catalog"
	"interim-registers/svc/reconciliation"
	"interim-registers/svc/svctest"
	"interim-registers/svc/validation"
	"interim-registers/workforce"
)

// auditTool is a synthetic external ComplyMgmt module: it holds only its
// service key and a plan entitlement issued by the billing platform, calls
// the services over HTTP and writes the remarks into its own audit record.
type auditTool struct {
	client      *svc.Client
	tenant      string
	entitlement string
}

type auditRemark struct {
	Area    string
	Remarks string
}

func (a auditTool) review(ctx context.Context) ([]auditRemark, error) {
	o := svc.CallOptions{Tenant: a.tenant, Entitlement: a.entitlement, IdempotencyKey: "audit-2026-08-validate"}
	ds := svctest.Dataset()
	var v validation.Response
	if err := a.client.Call(ctx, validation.Name, "validate", o, validation.Request{Dataset: &ds, Locations: []workforce.Location{svctest.Location()}, Periods: []string{svctest.Period}}, &v); err != nil {
		return nil, fmt.Errorf("validate: %w", err)
	}
	o.IdempotencyKey = "audit-2026-08-reconcile"
	var r reconciliation.Response
	req := reconciliation.Request{Period: svctest.Period, WageRegister: ds, Locations: []workforce.Location{svctest.Location()},
		ECR: &reconciliation.File{FileName: "ecr.txt", ContentBase64: base64.StdEncoding.EncodeToString(svctest.ECR())}}
	if err := a.client.Call(ctx, reconciliation.Name, "reconcile", o, req, &r); err != nil {
		return nil, fmt.Errorf("reconcile: %w", err)
	}
	return []auditRemark{{"Wage register validation", v.Remarks}, {"Wage register ~ ECR", r.Remarks}}, nil
}

type env struct {
	baseURL  string
	auditKey string
	otherKey string
	entKey   []byte
}

func accounts(t *testing.T) (list []svc.Account, auditKey, otherKey string) {
	auditKey, ah := svc.NewKey("sa_audit_tool")
	otherKey, oh := svc.NewKey("sa_other_module")
	return []svc.Account{
		{ID: "sa_audit_tool", Module: "audit-tool", Scopes: []string{"validation:validate", "reconciliation:reconcile"}, Tenants: []string{"org_client_a"}, KeyHash: ah},
		{ID: "sa_other_module", Module: "other", Scopes: []string{"validation:validate"}, Tenants: []string{"org_client_b"}, KeyHash: oh},
	}, auditKey, otherKey
}

func exercise(t *testing.T, e env) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	ent, err := svc.SignEntitlement(e.entKey, svc.Entitlement{Tenant: "org_client_a", Tier: "premium", Issuer: "billing", Expires: time.Now().Add(time.Hour)})
	if err != nil {
		t.Fatal(err)
	}
	tool := auditTool{client: &svc.Client{BaseURL: e.baseURL, Key: e.auditKey}, tenant: "org_client_a", entitlement: ent}
	remarks, err := tool.review(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(remarks) != 2 || !strings.Contains(remarks[0].Remarks, "premium plan") || !strings.Contains(remarks[1].Remarks, "left out") {
		t.Fatalf("remarks: %+v", remarks)
	}
	// the same idempotency key replays the same answer
	again, err := tool.review(ctx)
	if err != nil || again[0].Remarks != remarks[0].Remarks {
		t.Fatalf("replay: %v %+v", err, again)
	}
	// tenant isolation: the audit tool cannot act for another client …
	other := auditTool{client: tool.client, tenant: "org_client_b", entitlement: ent}
	if _, err := other.review(ctx); !isStatus(err, 403) {
		t.Fatalf("other tenant: %v", err)
	}
	// … nor reuse that client's entitlement under its own tenant
	entB, _ := svc.SignEntitlement(e.entKey, svc.Entitlement{Tenant: "org_client_b", Tier: "platinum", Issuer: "billing", Expires: time.Now().Add(time.Hour)})
	if _, err := (auditTool{client: tool.client, tenant: "org_client_a", entitlement: entB}).review(ctx); !isStatus(err, 403) {
		t.Fatalf("borrowed entitlement: %v", err)
	}
	// a self-signed tier is refused
	self, _ := svc.SignEntitlement([]byte(strings.Repeat("s", 32)), svc.Entitlement{Tenant: "org_client_a", Tier: "platinum", Issuer: "audit-tool", Expires: time.Now().Add(time.Hour)})
	if _, err := (auditTool{client: tool.client, tenant: "org_client_a", entitlement: self}).review(ctx); !isStatus(err, 403) {
		t.Fatalf("self-signed entitlement: %v", err)
	}
	// another module without the reconciliation scope
	o := svc.CallOptions{Tenant: "org_client_b"}
	if err := (&svc.Client{BaseURL: e.baseURL, Key: e.otherKey}).Call(ctx, reconciliation.Name, "reconcile", o, reconciliation.Request{}, nil); !isStatus(err, 403) {
		t.Fatalf("missing scope: %v", err)
	}
	// async job with polling
	ds := svctest.Dataset()
	js, err := tool.client.Submit(ctx, validation.Name, "validate", svc.CallOptions{Tenant: "org_client_a", Entitlement: ent},
		validation.Request{Dataset: &ds, Locations: []workforce.Location{svctest.Location()}}, "")
	if err != nil {
		t.Fatal(err)
	}
	fin, err := tool.client.Wait(ctx, validation.Name, js.ID, svc.CallOptions{Tenant: "org_client_a"}, 50*time.Millisecond)
	if err != nil || fin.Status != "succeeded" {
		t.Fatalf("job: %v %+v", err, fin)
	}
	var v validation.Response
	if err := json.Unmarshal(fin.Result, &v); err != nil || v.Tier != "premium" {
		t.Fatalf("job result: %v %s", err, v.Tier)
	}
}

func isStatus(err error, st int) bool {
	var e *svc.APIError
	return errors.As(err, &e) && e.Status == st
}

// In process: the host as Records mounts it.
func TestAuditToolInProcess(t *testing.T) {
	list, ak, ok := accounts(t)
	acc, err := svc.NewAccounts(list)
	if err != nil {
		t.Fatal(err)
	}
	entKey := []byte(strings.Repeat("b", 32))
	services, _ := catalog.Services(compliance.MustNew(), "all")
	host, err := svc.NewHost(svc.HostConfig{Accounts: acc, EntitlementKey: entKey, Audit: &svc.MemoryAuditor{}}, services...)
	if err != nil {
		t.Fatal(err)
	}
	defer host.Close()
	hs := httptest.NewServer(host)
	defer hs.Close()
	exercise(t, env{baseURL: hs.URL, auditKey: ak, otherKey: ok, entKey: entKey})
}

// As a separate process: the records-svc binary built from the same code.
func TestAuditToolSeparateBinary(t *testing.T) {
	if testing.Short() {
		t.Skip("builds and starts records-svc")
	}
	gobin, err := exec.LookPath("go")
	if err != nil {
		t.Skip("go toolchain not on PATH: cannot build records-svc")
	}
	dir := t.TempDir()
	bin := filepath.Join(dir, "records-svc")
	build := exec.Command(gobin, "build", "-o", bin, "interim-registers/cmd/records-svc")
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build: %v\n%s", err, out)
	}
	list, ak, ok := accounts(t)
	ab, _ := json.Marshal(list)
	entKey := []byte(strings.Repeat("c", 32))
	write := func(name string, b []byte) string {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, b, 0o600); err != nil {
			t.Fatal(err)
		}
		return p
	}
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := l.Addr().String()
	l.Close()
	cmd := exec.Command(bin)
	cmd.Env = append(os.Environ(), "RECORDS_SVC_LISTEN="+addr,
		"RECORDS_SVC_ACCOUNTS_FILE="+write("accounts.json", ab),
		"RECORDS_SVC_ENTITLEMENT_KEY_FILE="+write("ent.key", []byte(base64.StdEncoding.EncodeToString(entKey))),
		"RECORDS_SVC_AUDIT_DIR="+filepath.Join(dir, "audit"))
	logf, _ := os.Create(filepath.Join(dir, "svc.log"))
	cmd.Stdout, cmd.Stderr = logf, logf
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = cmd.Process.Kill(); _ = cmd.Wait() }()
	deadline := time.Now().Add(30 * time.Second)
	for {
		resp, err := http.Get("http://" + addr + "/healthz")
		if err == nil {
			resp.Body.Close()
			break
		}
		if time.Now().After(deadline) {
			b, _ := os.ReadFile(filepath.Join(dir, "svc.log"))
			t.Fatalf("records-svc did not start: %v\n%s", err, b)
		}
		time.Sleep(100 * time.Millisecond)
	}
	exercise(t, env{baseURL: "http://" + addr, auditKey: ak, otherKey: ok, entKey: entKey})
	ents, _ := os.ReadDir(filepath.Join(dir, "audit"))
	if len(ents) == 0 {
		t.Fatal("the separate binary wrote no audit log")
	}
	b, _ := os.ReadFile(filepath.Join(dir, "audit", ents[0].Name()))
	if !strings.Contains(string(b), `"module":"audit-tool"`) || !strings.Contains(string(b), `"tenant":"org_client_a"`) {
		t.Fatalf("audit log: %s", b)
	}
}
