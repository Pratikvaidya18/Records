package wagebridge

import (
	"context"
	"testing"
	"time"
)

// Uses independent QA's mutable membership/pipeline fixtures to reproduce the
// reported post-callback race, then checks restoration and idempotent retry.
func TestCallbackRevocationRollbackAndRestoredRetry(t *testing.T) {
	s, d, pipe, m, r, snap := qaWithDirectory(t)
	ctx := context.Background()
	p, e := s.Propose(ctx, m, snap.ID, "restructure", "callback-retry", now)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = s.Review(ctx, r, p.ID, p.Hash, now); e != nil {
		t.Fatal(e)
	}
	calls := 0
	pipe.rebuild = func() { calls++; d.revoked = true }
	if _, e = s.Apply(ctx, r, p.ID, p.Hash, now); e == nil {
		t.Fatal("revocation committed")
	}
	if len(s.results) != 0 || len(s.snapshots) != 1 || s.current[scopeKey(snap.Input.Scope)] != snap.ID {
		t.Fatal("revoked callback changed local version")
	}
	d.revoked = false
	pipe.rebuild = func() { calls++ }
	out, e := s.Apply(ctx, r, p.ID, p.Hash, now)
	if e != nil {
		t.Fatal(e)
	}
	again, e := s.Apply(ctx, r, p.ID, p.Hash, now)
	if e != nil || again.Snapshot.ID != out.Snapshot.ID || calls != 2 || len(s.snapshots) != 2 {
		t.Fatalf("retry failed %v, calls %d", e, calls)
	}
}
func TestCallbackRuleChangeBlocksCommit(t *testing.T) {
	s, _, pipe, m, r, snap := qaWithDirectory(t)
	ctx := context.Background()
	p, e := s.Propose(ctx, m, snap.ID, "restructure", "callback-rule", now)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = s.Review(ctx, r, p.ID, p.Hash, now); e != nil {
		t.Fatal(e)
	}
	provider := s.provider.(*providerFixture)
	pipe.rebuild = func() { provider.cap.RuleVersion = "changed-after-rebuild" }
	if _, e = s.Apply(ctx, r, p.ID, p.Hash, now); e == nil {
		t.Fatal("stale rule committed")
	}
	if len(s.results) != 0 || len(s.snapshots) != 1 {
		t.Fatal("stale rule changed local version")
	}
}
func TestCallbackExpiryUsesElapsedTime(t *testing.T) {
	s, _, pipe, m, r, snap := qaWithDirectory(t)
	ctx := context.Background()
	provider := s.provider.(*providerFixture)
	provider.cap.ValidUntil = now.Add(10 * time.Millisecond)
	p, e := s.Propose(ctx, m, snap.ID, "restructure", "callback-expiry", now)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = s.Review(ctx, r, p.ID, p.Hash, now); e != nil {
		t.Fatal(e)
	}
	pipe.rebuild = func() { time.Sleep(20 * time.Millisecond) }
	if _, e = s.Apply(ctx, r, p.ID, p.Hash, now); e == nil {
		t.Fatal("expired proposal committed")
	}
	if len(s.results) != 0 || len(s.snapshots) != 1 {
		t.Fatal("expired changed local version")
	}
}

func TestCallbackSourceFenceBlocksCommit(t *testing.T) {
	s, _, pipe, m, r, snap := qaWithDirectory(t)
	ctx := context.Background()
	p, e := s.Propose(ctx, m, snap.ID, "restructure", "callback-source", now)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = s.Review(ctx, r, p.ID, p.Hash, now); e != nil {
		t.Fatal(e)
	}
	// Simulate a future adapter's authoritative revision changing while preparing.
	// Public local Register is serialized; a production adapter needs a DB CAS.
	pipe.rebuild = func() { s.current[scopeKey(snap.Input.Scope)] = "new-authoritative-version" }
	if _, e = s.Apply(ctx, r, p.ID, p.Hash, now); e == nil {
		t.Fatal("stale source committed")
	}
	if len(s.results) != 0 || len(s.snapshots) != 1 {
		t.Fatal("stale source created local candidate")
	}
}
