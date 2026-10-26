// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package svc

import (
	"crypto/sha256"
	"encoding/json"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// ---------- rate limit ----------

// rateLimiter is a token bucket per account (RatePerMinute, burst of the
// same size).
type rateLimiter struct {
	mu  sync.Mutex
	now func() time.Time
	b   map[string]*bucket
}

type bucket struct {
	tokens float64
	last   time.Time
}

func newRateLimiter(now func() time.Time) *rateLimiter {
	return &rateLimiter{now: now, b: map[string]*bucket{}}
}

func (l *rateLimiter) allow(a Account) bool {
	rate := a.RatePerMinute
	if rate <= 0 {
		rate = 120
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now()
	b := l.b[a.ID]
	if b == nil {
		b = &bucket{tokens: float64(rate), last: now}
		l.b[a.ID] = b
	}
	b.tokens += now.Sub(b.last).Minutes() * float64(rate)
	if b.tokens > float64(rate) {
		b.tokens = float64(rate)
	}
	b.last = now
	if b.tokens < 1 {
		return false
	}
	b.tokens--
	return true
}

// ---------- idempotency ----------

const (
	idemTTL = 24 * time.Hour
	idemMax = 20000
)

type idemEntry struct {
	reqHash [32]byte
	status  int
	body    []byte
	at      time.Time
}

// idemStore replays the stored response of a repeated Idempotency-Key, per
// account, tenant and operation; the same key with a different request is
// refused.
type idemStore struct {
	mu  sync.Mutex
	now func() time.Time
	m   map[string]idemEntry
}

func newIdemStore(now func() time.Time) *idemStore {
	return &idemStore{now: now, m: map[string]idemEntry{}}
}

func idemKey(acc, tenant, op, key string) string {
	return acc + "\x00" + tenant + "\x00" + op + "\x00" + key
}

func (s *idemStore) lookup(acc, tenant, op, key string, body []byte) (int, []byte, bool, *Error) {
	if len(key) > 128 {
		return 0, nil, false, Errorf(http.StatusBadRequest, "invalid_idempotency_key", "%s is at most 128 characters", HeaderIdempotency)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	e, ok := s.m[idemKey(acc, tenant, op, key)]
	if !ok || s.now().Sub(e.at) > idemTTL {
		return 0, nil, false, nil
	}
	if e.reqHash != sha256.Sum256(body) {
		return 0, nil, false, Errorf(http.StatusUnprocessableEntity, "idempotency_key_reused", "this %s was used with a different request", HeaderIdempotency)
	}
	return e.status, e.body, true, nil
}

func (s *idemStore) store(acc, tenant, op, key string, body []byte, status int, resp []byte) {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.now()
	if len(s.m) >= idemMax {
		for k, e := range s.m {
			if now.Sub(e.at) > idemTTL {
				delete(s.m, k)
			}
		}
		for k := range s.m { // still full: drop arbitrary entries
			if len(s.m) < idemMax {
				break
			}
			delete(s.m, k)
		}
	}
	s.m[idemKey(acc, tenant, op, key)] = idemEntry{reqHash: sha256.Sum256(body), status: status, body: resp, at: now}
}

// ---------- jobs ----------

const (
	jobKeep = 24 * time.Hour
	jobMax  = 5000
)

type jobStore struct {
	mu  sync.Mutex
	now func() time.Time
	m   map[string]*job
}

func newJobStore(now func() time.Time) *jobStore { return &jobStore{now: now, m: map[string]*job{}} }

func (s *jobStore) put(j *job) {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.now()
	for id, x := range s.m {
		if x.FinishedAt != nil && now.Sub(*x.FinishedAt) > jobKeep {
			delete(s.m, id)
		}
	}
	if len(s.m) >= jobMax {
		var oldest *job
		for _, x := range s.m {
			if x.FinishedAt != nil && (oldest == nil || x.CreatedAt.Before(oldest.CreatedAt)) {
				oldest = x
			}
		}
		if oldest != nil {
			delete(s.m, oldest.ID)
		}
	}
	s.m[j.ID] = j
}

func (s *jobStore) get(id string) (*job, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	j, ok := s.m[id]
	return j, ok
}

func (s *jobStore) update(id string, fn func(*job)) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if j, ok := s.m[id]; ok {
		fn(j)
	}
}

func (s *jobStore) view(id string) JobStatus {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.m[id].JobStatus
}

// ---------- audit ----------

// AuditRecord is one service call. No request or response bodies are kept.
type AuditRecord struct {
	Time           time.Time `json:"time"`
	RequestID      string    `json:"request_id"`
	Account        string    `json:"account,omitempty"`
	Module         string    `json:"module,omitempty"`
	Tenant         string    `json:"tenant,omitempty"`
	Tier           string    `json:"tier,omitempty"`
	Service        string    `json:"service"`
	Operation      string    `json:"operation,omitempty"`
	Method         string    `json:"method,omitempty"`
	Path           string    `json:"path,omitempty"`
	JobID          string    `json:"job_id,omitempty"`
	IdempotencyKey string    `json:"idempotency_key,omitempty"`
	Status         int       `json:"status"`
	Error          string    `json:"error,omitempty"`
	DurationMS     int64     `json:"duration_ms"`
}

// Auditor receives every call.
type Auditor interface{ Record(AuditRecord) }

// LogAuditor writes records to the process log.
type LogAuditor struct{}

func (LogAuditor) Record(r AuditRecord) {
	b, _ := json.Marshal(r)
	log.Printf("svc audit %s", b)
}

// FileAuditor appends JSON lines to <dir>/svc-audit-<YYYY-MM>.jsonl.
type FileAuditor struct {
	Dir string
	mu  sync.Mutex
}

func (a *FileAuditor) Record(r AuditRecord) {
	b, err := json.Marshal(r)
	if err != nil {
		return
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if err := os.MkdirAll(a.Dir, 0o700); err != nil {
		log.Printf("svc audit: %v", err)
		return
	}
	p := filepath.Join(a.Dir, "svc-audit-"+r.Time.Format("2006-01")+".jsonl")
	f, err := os.OpenFile(p, os.O_WRONLY|os.O_CREATE|os.O_APPEND, 0o600) // #nosec G304 -- operator-configured directory
	if err != nil {
		log.Printf("svc audit: %v", err)
		return
	}
	defer f.Close()
	if _, err := f.Write(append(b, '\n')); err != nil {
		log.Printf("svc audit: %v", err)
	}
}

// MemoryAuditor keeps records in memory (tests).
type MemoryAuditor struct {
	mu   sync.Mutex
	recs []AuditRecord
}

func (a *MemoryAuditor) Record(r AuditRecord) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.recs = append(a.recs, r)
}

// Records returns a copy of the records.
func (a *MemoryAuditor) Records() []AuditRecord {
	a.mu.Lock()
	defer a.mu.Unlock()
	return append([]AuditRecord(nil), a.recs...)
}
