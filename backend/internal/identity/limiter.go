// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package identity

import (
	"context"
	"log"
	"sync"
	"time"
)

// LimitState is the shared state of one limiter key: the attempts of a
// sliding window (Hits), a fixed-window counter (WinStart, N) and a
// consecutive-failure lockout (Fails, Until). Last is the last update.
type LimitState struct {
	Hits     []time.Time
	WinStart time.Time
	N        int
	Fails    int
	Until    time.Time
	Last     time.Time
}

// LimiterStore holds limiter state keyed by (kind, key) so that every
// replica of the backend counts against one budget. Update runs fn on the
// current state (zero when absent) atomically with respect to other
// callers of the same (kind, key), across processes for a shared store;
// fn returns false to delete the key. Get reads without changing.
type LimiterStore interface {
	Update(ctx context.Context, kind, key string, fn func(st *LimitState) (keep bool)) error
	Get(ctx context.Context, kind, key string) (LimitState, bool, error)
}

// Limiter kinds. They partition the key space of one store.
const (
	KindLoginWindow = "login_window" // sign-in sliding window per client IP
	KindLockout     = "lockout"      // consecutive-failure lockout
	KindShared      = "shared_link"  // public shared-link fixed window
)

// MemoryLimiterStore is the in-process LimiterStore for the file store and
// development: state is lost on restart and not shared between processes.
type MemoryLimiterStore struct {
	mu sync.Mutex
	m  map[string]*LimitState
}

// NewMemoryLimiterStore returns an empty in-process store.
func NewMemoryLimiterStore() *MemoryLimiterStore {
	return &MemoryLimiterStore{m: map[string]*LimitState{}}
}

func (s *MemoryLimiterStore) Update(_ context.Context, kind, key string, fn func(st *LimitState) bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	k := kind + "\x00" + key
	cur := LimitState{}
	if p, ok := s.m[k]; ok {
		cur = *p
	}
	if fn(&cur) {
		s.m[k] = &cur
	} else {
		delete(s.m, k)
	}
	if len(s.m) > memorySweepAt && !cur.Last.IsZero() {
		// bound memory: forget keys idle for two hours and not locked
		cut := cur.Last.Add(-2 * time.Hour)
		for k2, st := range s.m {
			if st.Last.Before(cut) && !st.Until.After(cur.Last) {
				delete(s.m, k2)
			}
		}
	}
	return nil
}

// memorySweepAt is the key count above which the in-process store forgets
// idle keys (the old per-limiter maps swept at 10,000 keys as well).
const memorySweepAt = 10000

func (s *MemoryLimiterStore) Get(_ context.Context, kind, key string) (LimitState, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if p, ok := s.m[kind+"\x00"+key]; ok {
		return *p, true, nil
	}
	return LimitState{}, false, nil
}

// Sweep drops keys idle since before cut (memory hygiene).
func (s *MemoryLimiterStore) Sweep(cut time.Time) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for k, st := range s.m {
		if st.Last.Before(cut) && !st.Until.After(cut) {
			delete(s.m, k)
		}
	}
}

// Len is the number of keys held.
func (s *MemoryLimiterStore) Len() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.m)
}

func storeErr(op string, err error) {
	if err != nil {
		// A store failure lets the request through: with the database down
		// sign-in cannot verify a password anyway, and refusing everyone
		// would turn an outage into a lockout of every user.
		log.Printf("identity: limiter %s: %v", op, err)
	}
}

// SlidingAllow records an attempt for key in a sliding window of win
// allowing max attempts; a refused attempt is not counted. retry is how long
// until the oldest attempt leaves the window (at least one second).
func SlidingAllow(ctx context.Context, s LimiterStore, kind, key string, max int, win time.Duration, now time.Time) (ok bool, retry time.Duration) {
	if s == nil || max <= 0 || win <= 0 {
		return true, 0
	}
	ok = true
	cut := now.Add(-win)
	err := s.Update(ctx, kind, key, func(st *LimitState) bool {
		i := 0
		for i < len(st.Hits) && !st.Hits[i].After(cut) {
			i++
		}
		st.Hits = append([]time.Time(nil), st.Hits[i:]...)
		st.Last = now
		if len(st.Hits) >= max {
			ok = false
			retry = st.Hits[0].Add(win).Sub(now)
			if retry < time.Second {
				retry = time.Second
			}
			return true
		}
		st.Hits = append(st.Hits, now)
		return true
	})
	storeErr("window", err)
	if err != nil {
		return true, 0
	}
	return ok, retry
}

// FixedAllow counts one hit for key in a fixed window of win and reports
// whether the count is within max (the window restarts once win has passed).
func FixedAllow(ctx context.Context, s LimiterStore, kind, key string, max int, win time.Duration, now time.Time) bool {
	if s == nil {
		return true
	}
	ok := true
	err := s.Update(ctx, kind, key, func(st *LimitState) bool {
		if st.WinStart.IsZero() || now.Sub(st.WinStart) > win {
			st.WinStart, st.N = now, 0
		}
		st.N++
		st.Last = now
		ok = st.N <= max
		return true
	})
	storeErr("fixed", err)
	return ok || err != nil
}

// Lockout is the consecutive-failure lockout: from the threshold-th failure
// a key is locked for base, doubling per further failure up to max; success
// clears the key. Stale unlocked keys are forgotten after forget.
type Lockout struct {
	Store  LimiterStore
	Kind   string
	Base   time.Duration
	Max    time.Duration
	Forget time.Duration
}

// BlockedFor returns how long the longest-locked of keys is still locked.
func (l Lockout) BlockedFor(ctx context.Context, now time.Time, keys ...string) time.Duration {
	var d time.Duration
	for _, k := range keys {
		st, ok, err := l.Store.Get(ctx, l.Kind, k)
		storeErr("lockout read", err)
		if ok && st.Until.After(now) {
			if r := st.Until.Sub(now); r > d {
				d = r
			}
		}
	}
	return d
}

// Fail counts a failure for key.
func (l Lockout) Fail(ctx context.Context, now time.Time, key string, threshold int) {
	err := l.Store.Update(ctx, l.Kind, key, func(st *LimitState) bool {
		if !st.Last.IsZero() && now.Sub(st.Last) > l.Forget && !st.Until.After(now) {
			*st = LimitState{} // stale: start again
		}
		st.Fails++
		st.Last = now
		if st.Fails >= threshold {
			shift := st.Fails - threshold
			if shift > 5 {
				shift = 5
			}
			d := l.Base << shift
			if d > l.Max {
				d = l.Max
			}
			st.Until = now.Add(d)
		}
		return true
	})
	storeErr("lockout fail", err)
}

// Success clears key.
func (l Lockout) Success(ctx context.Context, key string) {
	storeErr("lockout success", l.Store.Update(ctx, l.Kind, key, func(*LimitState) bool { return false }))
}
