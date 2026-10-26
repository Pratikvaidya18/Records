// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package svc

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

var echoSpec = []byte(`{"openapi":"3.0.3","info":{"title":"echo","version":"1"},"paths":{}}`)

type echoIn struct {
	Text string `json:"text"`
}

func echoService(calls *int) *Service {
	return &Service{Name: "echo", Version: "v1", Spec: echoSpec, Ops: []Op{{Name: "echo", Async: true, MaxBody: 1024,
		Handle: func(_ context.Context, c *Call) (any, *Error) {
			var in echoIn
			if e := c.Decode(&in); e != nil {
				return nil, e
			}
			*calls++
			return map[string]any{"text": in.Text, "tenant": c.Tenant, "tier": c.Tier(), "account": c.Account.ID}, nil
		}}}}
}

type fixture struct {
	host     *Host
	audit    *MemoryAuditor
	entKey   []byte
	keyA     string // module A: tenant t1 and t2, scope echo:*
	keyB     string // module B: tenant t1 only, no scope
	webhook  []byte
	calls    *int
	clientA  *Client
	clientB  *Client
	httpHost *httptest.Server
}

func newFixture(t *testing.T, rate int) *fixture {
	t.Helper()
	keyA, hashA := NewKey("sa_module_a")
	keyB, hashB := NewKey("sa_module_b")
	secret := []byte(strings.Repeat("w", 32))
	acc, err := NewAccounts([]Account{
		{ID: "sa_module_a", Module: "audit-tool", Scopes: []string{"echo:*"}, Tenants: []string{"t1", "t2"}, KeyHash: hashA, RatePerMinute: rate,
			WebhookSecret: base64.StdEncoding.EncodeToString(secret)},
		{ID: "sa_module_b", Module: "other", Scopes: []string{"other:*"}, Tenants: []string{"t1"}, KeyHash: hashB},
	})
	if err != nil {
		t.Fatal(err)
	}
	calls := 0
	f := &fixture{audit: &MemoryAuditor{}, entKey: []byte(strings.Repeat("k", 32)), keyA: keyA, keyB: keyB, webhook: secret, calls: &calls}
	f.host, err = NewHost(HostConfig{Accounts: acc, EntitlementKey: f.entKey, Audit: f.audit, AllowInsecureCallbacks: true}, echoService(&calls))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(f.host.Close)
	f.httpHost = httptest.NewServer(f.host)
	t.Cleanup(f.httpHost.Close)
	f.clientA = &Client{BaseURL: f.httpHost.URL, Key: keyA}
	f.clientB = &Client{BaseURL: f.httpHost.URL, Key: keyB}
	return f
}

func apiStatus(err error) int {
	var e *APIError
	if errors.As(err, &e) {
		return e.Status
	}
	return 0
}

func TestHostAuthTenantScope(t *testing.T) {
	f := newFixture(t, 0)
	ctx := context.Background()
	var out map[string]any
	if err := f.clientA.Call(ctx, "echo", "echo", CallOptions{Tenant: "t1"}, echoIn{"hi"}, &out); err != nil || out["tenant"] != "t1" || out["tier"] != "free" {
		t.Fatalf("call: %v %v", err, out)
	}
	bad := &Client{BaseURL: f.httpHost.URL, Key: "sa_module_a.wrong"}
	for name, c := range map[string]struct {
		cl     *Client
		tenant string
		want   int
	}{
		"wrong key":        {bad, "t1", 401},
		"no key":           {&Client{BaseURL: f.httpHost.URL}, "t1", 401},
		"no tenant":        {f.clientA, "", 400},
		"foreign tenant":   {f.clientA, "t3", 403},
		"scope missing":    {f.clientB, "t1", 403},
		"b foreign tenant": {f.clientB, "t2", 403},
	} {
		if err := c.cl.Call(ctx, "echo", "echo", CallOptions{Tenant: c.tenant}, echoIn{"x"}, nil); apiStatus(err) != c.want {
			t.Errorf("%s: %v, want %d", name, err, c.want)
		}
	}
	// strict input
	if err := f.clientA.Call(ctx, "echo", "echo", CallOptions{Tenant: "t1"}, map[string]any{"text": "a", "extra": 1}, nil); apiStatus(err) != 400 {
		t.Errorf("unknown field: %v", err)
	}
	// body limit
	if err := f.clientA.Call(ctx, "echo", "echo", CallOptions{Tenant: "t1"}, echoIn{strings.Repeat("x", 2000)}, nil); apiStatus(err) != 413 {
		t.Errorf("too large: %v", err)
	}
	// audit: every call recorded, with account and tenant, never a body
	recs := f.audit.Records()
	if len(recs) < 8 {
		t.Fatalf("audit records %d", len(recs))
	}
	b, _ := json.Marshal(recs)
	if strings.Contains(string(b), "hi") && strings.Contains(string(b), `"text"`) {
		t.Error("audit holds request content")
	}
	if recs[0].Account != "sa_module_a" || recs[0].Tenant != "t1" || recs[0].Status != 200 || recs[0].Operation != "echo" {
		t.Errorf("audit record %+v", recs[0])
	}
}

func TestHostEntitlementVerified(t *testing.T) {
	f := newFixture(t, 0)
	ctx := context.Background()
	now := time.Now()
	good, _ := SignEntitlement(f.entKey, Entitlement{Tenant: "t1", Tier: "premium", Issuer: "billing", Expires: now.Add(time.Minute)})
	var out map[string]any
	if err := f.clientA.Call(ctx, "echo", "echo", CallOptions{Tenant: "t1", Entitlement: good}, echoIn{"x"}, &out); err != nil || out["tier"] != "premium" {
		t.Fatalf("verified tier: %v %v", err, out)
	}
	forged, _ := SignEntitlement([]byte(strings.Repeat("z", 32)), Entitlement{Tenant: "t1", Tier: "platinum", Issuer: "self", Expires: now.Add(time.Minute)})
	expired, _ := SignEntitlement(f.entKey, Entitlement{Tenant: "t1", Tier: "premium", Issuer: "billing", Expires: now.Add(-time.Minute)})
	for name, tok := range map[string]string{"forged": forged, "other tenant": good, "expired": expired, "garbage": "abc"} {
		tenant := "t1"
		if name == "other tenant" {
			tenant = "t2"
		}
		if err := f.clientA.Call(ctx, "echo", "echo", CallOptions{Tenant: tenant, Entitlement: tok}, echoIn{"x"}, nil); apiStatus(err) != 403 {
			t.Errorf("%s entitlement: %v", name, err)
		}
	}
}

func TestHostRateLimit(t *testing.T) {
	f := newFixture(t, 3)
	ctx := context.Background()
	var last error
	for i := 0; i < 4; i++ {
		last = f.clientA.Call(ctx, "echo", "echo", CallOptions{Tenant: "t1"}, echoIn{"x"}, nil)
	}
	if apiStatus(last) != 429 {
		t.Fatalf("fourth call within the minute: %v", last)
	}
}

func TestHostIdempotency(t *testing.T) {
	f := newFixture(t, 0)
	ctx := context.Background()
	o := CallOptions{Tenant: "t1", IdempotencyKey: "k-1"}
	var a, b map[string]any
	if err := f.clientA.Call(ctx, "echo", "echo", o, echoIn{"x"}, &a); err != nil {
		t.Fatal(err)
	}
	if err := f.clientA.Call(ctx, "echo", "echo", o, echoIn{"x"}, &b); err != nil {
		t.Fatal(err)
	}
	if *f.calls != 1 {
		t.Errorf("handler ran %d times for one idempotency key", *f.calls)
	}
	if err := f.clientA.Call(ctx, "echo", "echo", o, echoIn{"y"}, nil); apiStatus(err) != 422 {
		t.Errorf("same key, other request: %v", err)
	}
	// keys are per tenant
	if err := f.clientA.Call(ctx, "echo", "echo", CallOptions{Tenant: "t2", IdempotencyKey: "k-1"}, echoIn{"y"}, nil); err != nil {
		t.Errorf("same key, other tenant: %v", err)
	}
}

func TestHostJobsAndSignedCallback(t *testing.T) {
	f := newFixture(t, 0)
	ctx := context.Background()
	var mu sync.Mutex
	var got []byte
	var sigErr error
	done := make(chan struct{}, 1)
	hook := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		mu.Lock()
		got, sigErr = b, VerifyWebhook(f.webhook, r.Header.Get(HeaderSignature), b, time.Now(), 5*time.Minute)
		mu.Unlock()
		w.WriteHeader(204)
		done <- struct{}{}
	}))
	defer hook.Close()
	js, err := f.clientA.Submit(ctx, "echo", "echo", CallOptions{Tenant: "t1"}, echoIn{"async"}, hook.URL)
	if err != nil || js.Status != "queued" {
		t.Fatalf("submit: %v %+v", err, js)
	}
	wctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	fin, err := f.clientA.Wait(wctx, "echo", js.ID, CallOptions{Tenant: "t1"}, 20*time.Millisecond)
	if err != nil || fin.Status != "succeeded" || !strings.Contains(string(fin.Result), `"async"`) {
		t.Fatalf("job: %v %+v", err, fin)
	}
	select {
	case <-done:
	case <-time.After(10 * time.Second):
		t.Fatal("no callback")
	}
	mu.Lock()
	if sigErr != nil || !strings.Contains(string(got), js.ID) {
		t.Fatalf("callback: %v %s", sigErr, got)
	}
	if VerifyWebhook([]byte(strings.Repeat("x", 32)), "t=1,v1=00", got, time.Now(), time.Minute) == nil {
		t.Fatal("a wrong signature verified")
	}
	mu.Unlock()
	// a job is visible only to its account and tenant
	if _, err := f.clientA.Job(ctx, "echo", js.ID, CallOptions{Tenant: "t2"}); apiStatus(err) != 404 {
		t.Errorf("other tenant read the job: %v", err)
	}
	if _, err := f.clientB.Job(ctx, "echo", js.ID, CallOptions{Tenant: "t1"}); apiStatus(err) != 404 {
		t.Errorf("other account read the job: %v", err)
	}
}

func TestHostCallbackRules(t *testing.T) {
	f := newFixture(t, 0)
	f.host.cfg.AllowInsecureCallbacks = false
	for _, u := range []string{"http://example.com/h", "https://127.0.0.1/h", "https://10.0.0.5/h", "https://localhost/h", "ftp://x/y"} {
		if err := f.host.checkCallback(u); err == nil {
			t.Errorf("callback %s accepted", u)
		}
	}
	if err := f.host.checkCallback("https://audit.example.com/hooks/records"); err != nil {
		t.Errorf("public https callback refused: %v", err)
	}
}

func TestInProcessClientSameChecks(t *testing.T) {
	f := newFixture(t, 0)
	c := &Client{Key: f.keyA, HTTP: InProcess(f.host)}
	var out map[string]any
	if err := c.Call(context.Background(), "echo", "echo", CallOptions{Tenant: "t2"}, echoIn{"in"}, &out); err != nil || out["tenant"] != "t2" {
		t.Fatalf("in process: %v %v", err, out)
	}
	if err := c.Call(context.Background(), "echo", "echo", CallOptions{Tenant: "t9"}, echoIn{"in"}, nil); apiStatus(err) != 403 {
		t.Fatalf("in process tenant check: %v", err)
	}
}
