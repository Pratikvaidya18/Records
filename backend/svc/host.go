// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package svc

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Headers of the service API.
const (
	HeaderTenant      = "X-Tenant-ID"
	HeaderEntitlement = "X-Entitlement"
	HeaderIdempotency = "Idempotency-Key"
	HeaderRequestID   = "X-Request-ID"
	HeaderSignature   = "X-Svc-Signature" // job callbacks: "t=<unix>,v1=<hex hmac>"
)

// Op is one operation of a service: POST /svc/<service>/v1/<Name> runs it
// synchronously; when Async is set, POST /svc/<service>/v1/jobs with
// {"operation": Name, "input": …} runs it in the background.
type Op struct {
	Name  string
	Async bool
	// MaxBody bounds the request (0: 8 MB).
	MaxBody int64
	Handle  func(ctx context.Context, c *Call) (any, *Error)
}

// Service is a named, versioned group of operations with its OpenAPI spec.
type Service struct {
	Name    string
	Version string // "v1"
	Spec    []byte // OpenAPI 3 JSON, served at /svc/<name>/<version>/openapi.json
	Ops     []Op
}

// Call is one authenticated, tenant-bound invocation.
type Call struct {
	Account     Account
	Tenant      string
	Entitlement *Entitlement // verified; nil when none was presented
	Input       json.RawMessage
	RequestID   string
}

// Tier is the verified plan tier, "free" without an entitlement.
func (c *Call) Tier() string {
	if c.Entitlement == nil {
		return "free"
	}
	return c.Entitlement.Tier
}

// Decode reads the input strictly (unknown fields are rejected).
func (c *Call) Decode(v any) *Error {
	dec := json.NewDecoder(bytes.NewReader(c.Input))
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		return Errorf(http.StatusBadRequest, "invalid_input", "invalid input: %v", err)
	}
	if dec.More() {
		return Errorf(http.StatusBadRequest, "invalid_input", "trailing data after the input")
	}
	return nil
}

// Error is an API error: {"error": {"code", "message"}}.
type Error struct {
	Status  int    `json:"-"`
	Code    string `json:"code"`
	Message string `json:"message"`
}

func (e *Error) Error() string { return e.Code + ": " + e.Message }

// Errorf builds an Error.
func Errorf(status int, code, format string, a ...any) *Error {
	return &Error{Status: status, Code: code, Message: fmt.Sprintf(format, a...)}
}

// HostConfig configures a Host.
type HostConfig struct {
	Accounts       *Accounts
	EntitlementKey []byte // verifies X-Entitlement; nil: entitlements refused
	Audit          Auditor
	Now            func() time.Time
	// AllowInsecureCallbacks permits http:// and private-address callback
	// URLs (tests and in-cluster development only).
	AllowInsecureCallbacks bool
	JobWorkers             int
	CallbackClient         *http.Client
}

// Host serves services under /svc/.
type Host struct {
	cfg      HostConfig
	services map[string]*Service
	limiter  *rateLimiter
	idem     *idemStore
	jobs     *jobStore
	work     chan *job
	quit     chan struct{}
	wg       sync.WaitGroup
	stopOnce sync.Once
}

// NewHost creates a host and starts its job workers.
func NewHost(cfg HostConfig, services ...*Service) (*Host, error) {
	if cfg.Accounts == nil {
		return nil, errors.New("svc: accounts are required")
	}
	if cfg.Now == nil {
		cfg.Now = time.Now
	}
	if cfg.Audit == nil {
		cfg.Audit = LogAuditor{}
	}
	if cfg.JobWorkers <= 0 {
		cfg.JobWorkers = 2
	}
	if cfg.CallbackClient == nil {
		cfg.CallbackClient = &http.Client{Timeout: 15 * time.Second}
	}
	h := &Host{cfg: cfg, services: map[string]*Service{}, limiter: newRateLimiter(cfg.Now), idem: newIdemStore(cfg.Now),
		jobs: newJobStore(cfg.Now), work: make(chan *job, 256), quit: make(chan struct{})}
	for _, s := range services {
		if s.Name == "" || s.Version == "" || len(s.Spec) == 0 {
			return nil, fmt.Errorf("svc: service %q needs a name, version and spec", s.Name)
		}
		if _, dup := h.services[s.Name]; dup {
			return nil, fmt.Errorf("svc: duplicate service %s", s.Name)
		}
		h.services[s.Name] = s
	}
	for i := 0; i < cfg.JobWorkers; i++ {
		h.wg.Add(1)
		go h.worker()
	}
	return h, nil
}

// Close stops the job workers (running jobs finish first).
func (h *Host) Close() {
	h.stopOnce.Do(func() { close(h.quit); h.wg.Wait() })
}

// Services lists the hosted services.
func (h *Host) Services() []*Service {
	out := make([]*Service, 0, len(h.services))
	for _, s := range h.services {
		out = append(out, s)
	}
	return out
}

var pathRe = regexp.MustCompile(`^/svc/([a-z][a-z0-9-]{0,40})/(v[0-9]+)/(.+)$`)

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, e *Error) {
	writeJSON(w, e.Status, map[string]any{"error": e})
}

// ServeHTTP routes /svc/<service>/<version>/<rest>.
func (h *Host) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	m := pathRe.FindStringSubmatch(r.URL.Path)
	if m == nil {
		writeErr(w, Errorf(http.StatusNotFound, "not_found", "no such service"))
		return
	}
	s, ok := h.services[m[1]]
	if !ok || s.Version != m[2] {
		writeErr(w, Errorf(http.StatusNotFound, "not_found", "no such service or version"))
		return
	}
	rest := m[3]
	if rest == "openapi.json" && r.Method == http.MethodGet {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(s.Spec)
		return
	}
	start := h.cfg.Now()
	rec := AuditRecord{Time: start.UTC(), Service: s.Name, Method: r.Method, Path: r.URL.Path, RequestID: requestID(r)}
	status, e := h.serve(w, r, s, rest, &rec)
	if e != nil {
		status = e.Status
		writeErr(w, e)
		rec.Error = e.Code
	}
	rec.Status, rec.DurationMS = status, h.cfg.Now().Sub(start).Milliseconds()
	h.cfg.Audit.Record(rec)
}

func requestID(r *http.Request) string {
	if v := r.Header.Get(HeaderRequestID); v != "" && len(v) <= 64 {
		return v
	}
	return newID("req_")
}

func newID(prefix string) string {
	b := make([]byte, 12)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	return prefix + hex.EncodeToString(b)
}

func (h *Host) serve(w http.ResponseWriter, r *http.Request, s *Service, rest string, rec *AuditRecord) (int, *Error) {
	acc, ok := h.cfg.Accounts.authenticate(r.Header.Get("Authorization"))
	if !ok {
		return 0, Errorf(http.StatusUnauthorized, "unauthenticated", "a valid service account key is required")
	}
	rec.Account, rec.Module = acc.ID, acc.Module
	tenant := r.Header.Get(HeaderTenant)
	rec.Tenant = tenant
	if tenant == "" || len(tenant) > 64 {
		return 0, Errorf(http.StatusBadRequest, "tenant_required", "the %s header is required", HeaderTenant)
	}
	if !acc.allowsTenant(tenant) {
		return 0, Errorf(http.StatusForbidden, "tenant_forbidden", "this account may not act for tenant %s", tenant)
	}
	if !h.limiter.allow(acc) {
		return 0, Errorf(http.StatusTooManyRequests, "rate_limited", "rate limit exceeded; retry later")
	}
	call := &Call{Account: acc, Tenant: tenant, RequestID: rec.RequestID}
	if tok := r.Header.Get(HeaderEntitlement); tok != "" {
		if h.cfg.EntitlementKey == nil {
			return 0, Errorf(http.StatusForbidden, "entitlement_invalid", "this host verifies no entitlements")
		}
		e, err := VerifyEntitlement(h.cfg.EntitlementKey, tok, tenant, h.cfg.Now())
		if err != nil {
			return 0, Errorf(http.StatusForbidden, "entitlement_invalid", "%v", err)
		}
		call.Entitlement = &e
		rec.Tier = e.Tier
	}
	// jobs
	if rest == "jobs" || strings.HasPrefix(rest, "jobs/") {
		return h.serveJobs(w, r, s, rest, call, rec)
	}
	var op *Op
	for i := range s.Ops {
		if s.Ops[i].Name == rest {
			op = &s.Ops[i]
		}
	}
	if op == nil {
		return 0, Errorf(http.StatusNotFound, "not_found", "no operation %s", rest)
	}
	rec.Operation = op.Name
	if r.Method != http.MethodPost {
		return 0, Errorf(http.StatusMethodNotAllowed, "method_not_allowed", "use POST")
	}
	if !acc.hasScope(s.Name, op.Name) {
		return 0, Errorf(http.StatusForbidden, "scope_missing", "the account lacks scope %s:%s", s.Name, op.Name)
	}
	body, e := readBody(w, r, op.MaxBody)
	if e != nil {
		return 0, e
	}
	call.Input = body
	key := r.Header.Get(HeaderIdempotency)
	rec.IdempotencyKey = key
	if key != "" {
		if st, b, hit, e := h.idem.lookup(acc.ID, tenant, s.Name+"/"+op.Name, key, body); e != nil {
			return 0, e
		} else if hit {
			w.Header().Set("Idempotent-Replay", "true")
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(st)
			_, _ = w.Write(b)
			return st, nil
		}
	}
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Minute)
	defer cancel()
	out, ae := op.Handle(ctx, call)
	if ae != nil {
		return 0, ae
	}
	b, err := json.Marshal(out)
	if err != nil {
		return 0, Errorf(http.StatusInternalServerError, "encode_failed", "the result could not be encoded")
	}
	if key != "" {
		h.idem.store(acc.ID, tenant, s.Name+"/"+op.Name, key, body, http.StatusOK, b)
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(append(b, '\n'))
	return http.StatusOK, nil
}

func readBody(w http.ResponseWriter, r *http.Request, max int64) ([]byte, *Error) {
	if max <= 0 {
		max = 8 << 20
	}
	if ct := r.Header.Get("Content-Type"); !strings.HasPrefix(ct, "application/json") {
		return nil, Errorf(http.StatusUnsupportedMediaType, "unsupported_media_type", "Content-Type must be application/json")
	}
	b, err := io.ReadAll(http.MaxBytesReader(w, r.Body, max))
	if err != nil {
		return nil, Errorf(http.StatusRequestEntityTooLarge, "too_large", "the request exceeds %d bytes", max)
	}
	return b, nil
}

// ---------- async jobs ----------

// JobStatus is the job resource.
type JobStatus struct {
	ID          string          `json:"id"`
	Service     string          `json:"service"`
	Operation   string          `json:"operation"`
	Status      string          `json:"status"` // queued | running | succeeded | failed
	CreatedAt   time.Time       `json:"created_at"`
	FinishedAt  *time.Time      `json:"finished_at,omitempty"`
	Result      json.RawMessage `json:"result,omitempty"`
	Error       *Error          `json:"error,omitempty"`
	CallbackURL string          `json:"callback_url,omitempty"`
	Callback    string          `json:"callback_status,omitempty"` // delivered | failed | none
}

type job struct {
	JobStatus
	account Account
	tenant  string
	call    *Call
	op      *Op
}

type jobSubmit struct {
	Operation   string          `json:"operation"`
	Input       json.RawMessage `json:"input"`
	CallbackURL string          `json:"callback_url,omitempty"`
}

func (h *Host) serveJobs(w http.ResponseWriter, r *http.Request, s *Service, rest string, call *Call, rec *AuditRecord) (int, *Error) {
	if rest == "jobs" {
		if r.Method != http.MethodPost {
			return 0, Errorf(http.StatusMethodNotAllowed, "method_not_allowed", "use POST")
		}
		body, e := readBody(w, r, 32<<20)
		if e != nil {
			return 0, e
		}
		var sub jobSubmit
		dec := json.NewDecoder(bytes.NewReader(body))
		dec.DisallowUnknownFields()
		if err := dec.Decode(&sub); err != nil || len(sub.Input) == 0 {
			return 0, Errorf(http.StatusBadRequest, "invalid_input", "expected {operation, input, callback_url?}")
		}
		var op *Op
		for i := range s.Ops {
			if s.Ops[i].Name == sub.Operation && s.Ops[i].Async {
				op = &s.Ops[i]
			}
		}
		rec.Operation = "jobs:" + sub.Operation
		if op == nil {
			return 0, Errorf(http.StatusNotFound, "not_found", "no asynchronous operation %q", sub.Operation)
		}
		if !call.Account.hasScope(s.Name, op.Name) {
			return 0, Errorf(http.StatusForbidden, "scope_missing", "the account lacks scope %s:%s", s.Name, op.Name)
		}
		if sub.CallbackURL != "" {
			if err := h.checkCallback(sub.CallbackURL); err != nil {
				return 0, Errorf(http.StatusBadRequest, "callback_rejected", "%v", err)
			}
			if call.Account.WebhookSecret == "" {
				return 0, Errorf(http.StatusBadRequest, "callback_rejected", "the account has no webhook secret to sign callbacks with")
			}
		}
		key := r.Header.Get(HeaderIdempotency)
		rec.IdempotencyKey = key
		if key != "" {
			if st, b, hit, e := h.idem.lookup(call.Account.ID, call.Tenant, s.Name+"/jobs", key, body); e != nil {
				return 0, e
			} else if hit {
				w.Header().Set("Idempotent-Replay", "true")
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(st)
				_, _ = w.Write(b)
				return st, nil
			}
		}
		call.Input = sub.Input
		j := &job{JobStatus: JobStatus{ID: newID("job_"), Service: s.Name, Operation: op.Name, Status: "queued", CreatedAt: h.cfg.Now().UTC(),
			CallbackURL: sub.CallbackURL, Callback: "none"}, account: call.Account, tenant: call.Tenant, call: call, op: op}
		h.jobs.put(j)
		rec.JobID = j.ID
		view := h.jobs.view(j.ID) // as accepted, before a worker can pick it up
		select {
		case h.work <- j:
		default:
			h.jobs.update(j.ID, func(x *job) {
				x.Status, x.Error = "failed", Errorf(http.StatusServiceUnavailable, "busy", "the job queue is full")
			})
			view = h.jobs.view(j.ID)
		}
		b, _ := json.Marshal(view)
		if key != "" {
			h.idem.store(call.Account.ID, call.Tenant, s.Name+"/jobs", key, body, http.StatusAccepted, b)
		}
		w.Header().Set("Location", "/svc/"+s.Name+"/"+s.Version+"/jobs/"+j.ID)
		writeJSON(w, http.StatusAccepted, view)
		return http.StatusAccepted, nil
	}
	id := strings.TrimPrefix(rest, "jobs/")
	if r.Method != http.MethodGet {
		return 0, Errorf(http.StatusMethodNotAllowed, "method_not_allowed", "use GET")
	}
	rec.Operation, rec.JobID = "jobs:get", id
	j, ok := h.jobs.get(id)
	// a job is visible only to the account and tenant that submitted it
	if !ok || j.Service != s.Name || j.account.ID != call.Account.ID || j.tenant != call.Tenant {
		return 0, Errorf(http.StatusNotFound, "not_found", "no such job")
	}
	writeJSON(w, http.StatusOK, h.jobs.view(id))
	return http.StatusOK, nil
}

func (h *Host) worker() {
	defer h.wg.Done()
	for {
		select {
		case <-h.quit:
			return
		case j := <-h.work:
			h.run(j)
		}
	}
}

func (h *Host) run(j *job) {
	h.jobs.update(j.ID, func(x *job) { x.Status = "running" })
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Minute)
	out, ae := j.op.Handle(ctx, j.call)
	cancel()
	now := h.cfg.Now().UTC()
	var res json.RawMessage
	if ae == nil {
		b, err := json.Marshal(out)
		if err != nil {
			ae = Errorf(http.StatusInternalServerError, "encode_failed", "the result could not be encoded")
		} else {
			res = b
		}
	}
	h.jobs.update(j.ID, func(x *job) {
		x.FinishedAt = &now
		if ae != nil {
			x.Status, x.Error = "failed", ae
		} else {
			x.Status, x.Result = "succeeded", res
		}
	})
	h.cfg.Audit.Record(AuditRecord{Time: now, Account: j.account.ID, Module: j.account.Module, Tenant: j.tenant, Service: j.Service,
		Operation: "job:" + j.Operation, JobID: j.ID, Status: map[bool]int{true: 200, false: 500}[ae == nil], RequestID: j.call.RequestID})
	if j.CallbackURL != "" {
		st := "delivered"
		if err := h.deliver(j); err != nil {
			log.Printf("svc: job %s callback: %v", j.ID, err)
			st = "failed"
		}
		h.jobs.update(j.ID, func(x *job) { x.Callback = st })
	}
}

// deliver POSTs the finished job to its callback URL, signed with the
// account's webhook secret, retrying three times.
func (h *Host) deliver(j *job) error {
	body, _ := json.Marshal(h.jobs.view(j.ID))
	secret, _ := base64.StdEncoding.DecodeString(j.account.WebhookSecret)
	var last error
	for attempt := 0; attempt < 3; attempt++ {
		if attempt > 0 {
			time.Sleep(time.Duration(attempt) * 500 * time.Millisecond)
		}
		ts := strconv.FormatInt(h.cfg.Now().Unix(), 10)
		req, err := http.NewRequest(http.MethodPost, j.CallbackURL, bytes.NewReader(body))
		if err != nil {
			return err
		}
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set(HeaderSignature, "t="+ts+",v1="+SignWebhook(secret, ts, body))
		req.Header.Set(HeaderTenant, j.tenant)
		resp, err := h.cfg.CallbackClient.Do(req)
		if err != nil {
			last = err
			continue
		}
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 1<<16))
		resp.Body.Close()
		if resp.StatusCode/100 == 2 {
			return nil
		}
		last = fmt.Errorf("callback answered %d", resp.StatusCode)
	}
	return last
}

// SignWebhook is the hex HMAC-SHA256 of "<t>.<body>".
func SignWebhook(secret []byte, ts string, body []byte) string {
	m := hmac.New(sha256.New, secret)
	m.Write([]byte(ts + "."))
	m.Write(body)
	return hex.EncodeToString(m.Sum(nil))
}

// VerifyWebhook checks a callback's X-Svc-Signature header (maxAge bounds replay).
func VerifyWebhook(secret []byte, header string, body []byte, now time.Time, maxAge time.Duration) error {
	var ts, sig string
	for _, part := range strings.Split(header, ",") {
		k, v, _ := strings.Cut(strings.TrimSpace(part), "=")
		switch k {
		case "t":
			ts = v
		case "v1":
			sig = v
		}
	}
	n, err := strconv.ParseInt(ts, 10, 64)
	if err != nil || sig == "" {
		return errors.New("malformed signature header")
	}
	if d := now.Sub(time.Unix(n, 0)); d > maxAge || d < -maxAge {
		return errors.New("signature timestamp outside the allowed window")
	}
	want := SignWebhook(secret, ts, body)
	if !hmac.Equal([]byte(want), []byte(sig)) {
		return errors.New("signature does not verify")
	}
	return nil
}

func (h *Host) checkCallback(raw string) error {
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" {
		return errors.New("callback_url must be an absolute URL")
	}
	if h.cfg.AllowInsecureCallbacks {
		if u.Scheme != "https" && u.Scheme != "http" {
			return errors.New("callback_url must be http(s)")
		}
		return nil
	}
	if u.Scheme != "https" {
		return errors.New("callback_url must be https")
	}
	host := u.Hostname()
	if ip := net.ParseIP(host); ip != nil && (ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() || ip.IsUnspecified()) {
		return errors.New("callback_url must not point to a private address")
	}
	if strings.EqualFold(host, "localhost") {
		return errors.New("callback_url must not point to localhost")
	}
	return nil
}
