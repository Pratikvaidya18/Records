package identity

import (
	"context"
	"sync"
	"testing"
	"time"
)

func TestSlidingAllowMatchesRateWindow(t *testing.T) {
	st := NewMemoryLimiterStore()
	now := time.Date(2026, 12, 14, 9, 0, 0, 0, time.UTC)
	ctx := context.Background()
	for i := 0; i < 3; i++ {
		if ok, _ := SlidingAllow(ctx, st, KindLoginWindow, "ip:1", 3, time.Minute, now.Add(time.Duration(i)*time.Second)); !ok {
			t.Fatalf("attempt %d refused", i+1)
		}
	}
	ok, retry := SlidingAllow(ctx, st, KindLoginWindow, "ip:1", 3, time.Minute, now.Add(10*time.Second))
	if ok || retry != 50*time.Second {
		t.Fatalf("4th: ok=%v retry=%v", ok, retry)
	}
	if ok, _ := SlidingAllow(ctx, st, KindLoginWindow, "ip:2", 3, time.Minute, now); !ok {
		t.Fatal("other key refused")
	}
	// the refused attempt was not counted: after the first leaves, one more fits
	if ok, _ := SlidingAllow(ctx, st, KindLoginWindow, "ip:1", 3, time.Minute, now.Add(61*time.Second)); !ok {
		t.Fatal("after window refused")
	}
	if ok, _ := SlidingAllow(ctx, st, KindLoginWindow, "ip:1", 0, time.Minute, now); !ok {
		t.Fatal("max 0 must disable")
	}
}

func TestFixedAllowWindow(t *testing.T) {
	st := NewMemoryLimiterStore()
	now := time.Date(2026, 12, 14, 9, 0, 0, 0, time.UTC)
	for i := 0; i < 10; i++ {
		if !FixedAllow(context.Background(), st, KindShared, "tok", 10, time.Minute, now) {
			t.Fatalf("hit %d refused", i+1)
		}
	}
	if FixedAllow(context.Background(), st, KindShared, "tok", 10, time.Minute, now.Add(30*time.Second)) {
		t.Fatal("11th allowed")
	}
	if !FixedAllow(context.Background(), st, KindShared, "tok", 10, time.Minute, now.Add(61*time.Second)) {
		t.Fatal("new window refused")
	}
}

func TestLockoutBackoff(t *testing.T) {
	l := Lockout{Store: NewMemoryLimiterStore(), Kind: KindLockout, Base: 30 * time.Second, Max: 15 * time.Minute, Forget: time.Hour}
	ctx := context.Background()
	now := time.Date(2026, 12, 14, 9, 0, 0, 0, time.UTC)
	for i := 0; i < 4; i++ {
		l.Fail(ctx, now, "k", 5)
	}
	if d := l.BlockedFor(ctx, now, "k"); d != 0 {
		t.Fatalf("locked before threshold: %v", d)
	}
	l.Fail(ctx, now, "k", 5)
	if d := l.BlockedFor(ctx, now, "other", "k"); d != 30*time.Second {
		t.Fatalf("first lock %v", d)
	}
	l.Fail(ctx, now, "k", 5)
	if d := l.BlockedFor(ctx, now, "k"); d != time.Minute {
		t.Fatalf("second lock %v", d)
	}
	for i := 0; i < 20; i++ {
		l.Fail(ctx, now, "k", 5)
	}
	if d := l.BlockedFor(ctx, now, "k"); d != 15*time.Minute {
		t.Fatalf("capped lock %v", d)
	}
	l.Success(ctx, "k")
	if d := l.BlockedFor(ctx, now, "k"); d != 0 {
		t.Fatalf("after success %v", d)
	}
	// a stale, unlocked key starts again
	for i := 0; i < 4; i++ {
		l.Fail(ctx, now, "s", 5)
	}
	l.Fail(ctx, now.Add(2*time.Hour), "s", 5)
	if d := l.BlockedFor(ctx, now.Add(2*time.Hour), "s"); d != 0 {
		t.Fatalf("stale key locked %v", d)
	}
}

func TestMemoryStoreConcurrentOneBudget(t *testing.T) {
	st := NewMemoryLimiterStore()
	now := time.Now()
	var mu sync.Mutex
	okN := 0
	var wg sync.WaitGroup
	for i := 0; i < 50; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if ok, _ := SlidingAllow(context.Background(), st, KindLoginWindow, "ip", 10, time.Minute, now); ok {
				mu.Lock()
				okN++
				mu.Unlock()
			}
		}()
	}
	wg.Wait()
	if okN != 10 {
		t.Fatalf("allowed %d, want 10", okN)
	}
}

func TestMemoryStoreSweepsIdleKeys(t *testing.T) {
	st := NewMemoryLimiterStore()
	old := time.Date(2026, 12, 14, 0, 0, 0, 0, time.UTC)
	for i := 0; i < memorySweepAt+5; i++ {
		FixedAllow(context.Background(), st, KindShared, "k"+time.Duration(i).String(), 1, time.Minute, old)
	}
	FixedAllow(context.Background(), st, KindShared, "fresh", 1, time.Minute, old.Add(3*time.Hour))
	if n := st.Len(); n > 10 {
		t.Fatalf("idle keys kept: %d", n)
	}
}
