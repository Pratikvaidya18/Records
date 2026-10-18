package wagebridge

import (
	"context"
	"interim-registers/access"
	"testing"
	"time"
)

func TestLifecycleScenarioNeverActual(t *testing.T) {
	s, provider, _, maker, reviewer, snap := fixture(t)
	ctx := context.Background()
	proposal, e := s.Propose(ctx, maker, snap.ID, "restructure", "key", now)
	if e != nil {
		t.Fatal(e)
	}
	status, e := s.Status(ctx, maker, proposal.ID, proposal.Hash, now)
	if e != nil || status.ScenarioState != "proposed" || !status.Current {
		t.Fatal(status, e)
	}
	if _, e = s.Review(ctx, reviewer, proposal.ID, proposal.Hash, now); e != nil {
		t.Fatal(e)
	}
	status, e = s.Status(ctx, maker, proposal.ID, proposal.Hash, now)
	if e != nil || status.ScenarioState != "scenario_approved" || status.ActualPayroll || status.StatutoryEligible {
		t.Fatal(status, e)
	}
	if _, e = s.Apply(ctx, reviewer, proposal.ID, proposal.Hash, now); e != nil {
		t.Fatal(e)
	}
	status, e = s.Status(ctx, maker, proposal.ID, proposal.Hash, now)
	if e != nil || status.ScenarioState != "candidate_prepared" || status.AdoptionState != "awaiting_source_owner" || status.ActualPayroll || status.StatutoryEligible {
		t.Fatal(status, e)
	}
	if status.OriginalSourceHash != snap.Input.OriginalSourceHash || status.MappingVersion != snap.Input.MappingVersion {
		t.Fatal("lost provenance")
	}
	provider.cap.RuleVersion = "changed"
	status, e = s.Status(ctx, maker, proposal.ID, proposal.Hash, now)
	if e != nil || status.Current {
		t.Fatal("stale scenario marked current")
	}
	if _, e = s.Status(ctx, access.Principal{}, proposal.ID, proposal.Hash, now); e == nil {
		t.Fatal("untrusted read")
	}
}

type delayedLifecycleProvider struct{ *providerFixture }

func (p delayedLifecycleProvider) Capabilities(ctx context.Context) (Capability, error) {
	time.Sleep(20 * time.Millisecond)
	return p.providerFixture.Capabilities(ctx)
}
func TestLifecycleExpiryDuringProviderCallback(t *testing.T) {
	s, provider, _, maker, _, snap := fixture(t)
	s.timeout = time.Second
	provider.cap.ValidUntil = now.Add(10 * time.Millisecond)
	proposal, e := s.Propose(context.Background(), maker, snap.ID, "restructure", "expiry", now)
	if e != nil {
		t.Fatal(e)
	}
	s.provider = delayedLifecycleProvider{provider}
	status, e := s.Status(context.Background(), maker, proposal.ID, proposal.Hash, now)
	if e != nil {
		t.Fatal(e)
	}
	if status.Current {
		t.Fatal("request-start freshness survived provider delay")
	}
}
