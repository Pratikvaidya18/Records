package wagebridge

import (
	"context"
	"interim-registers/access"
	"time"
)

// Lifecycle is a read-only projection of the existing bridge, not another wage
// engine or a source-owner adoption ledger. Even Apply is preparation only.
type Lifecycle struct {
	Contract           string `json:"contract"`
	ProposalID         string `json:"proposal_id"`
	ProposalHash       string `json:"proposal_hash"`
	SnapshotID         string `json:"snapshot_id"`
	SnapshotHash       string `json:"snapshot_hash"`
	OriginalSourceHash string `json:"original_source_hash"`
	MappingVersion     string `json:"mapping_version"`
	RuleVersion        string `json:"rule_version"`
	ScenarioState      string `json:"scenario_state"`
	Current            bool   `json:"current"`
	AdoptionState      string `json:"adoption_state"`
	ActualPayroll      bool   `json:"actual_payroll"`
	StatutoryEligible  bool   `json:"statutory_eligible"`
}

// AdoptionReceiptContract describes the receiving owner's future evidence. It is
// not accepted by this service. Only an authoritative, currently authorized owner
// adapter may verify it against exact scope/population/source/rule versions, HR
// prerequisites and revalidation, inside the same durable acceptance transaction.
// Partial decisions must account for every offered line. External actual payroll
// unrelated to a Wages proposal requires no receipt or Wages entitlement.
type AdoptionReceiptContract struct {
	Owner, ReceiptID, ProposalID, ProposalHash                 string
	SourceSnapshotID, SourceSnapshotHash, ActualSourceRevision string
	MappingVersion, RuleVersion, ConfigurationVersion          string
	Scope                                                      Scope
	EffectiveAt                                                time.Time
	AcceptedLines, RejectedLines, ReviewNeededLines            []string
	PrerequisiteEvidence, RevalidationEvidence                 []string
}

func (s *Service) Status(ctx context.Context, actor access.Principal, id, digest string, now time.Time) (Lifecycle, error) {
	started := time.Now()
	s.mu.Lock()
	defer s.mu.Unlock()
	p, exists := s.proposals[id]
	if !exists || p.Hash != digest {
		return Lifecycle{}, ErrBlocked
	}
	if e := s.authorize(ctx, actor, access.Read, p.Scope, "", now); e != nil {
		return Lifecycle{}, e
	}
	snap := s.snapshots[p.SnapshotID]
	out := Lifecycle{Contract: "records.wages.lifecycle.v1", ProposalID: p.ID, ProposalHash: p.Hash, SnapshotID: p.SnapshotID, SnapshotHash: p.SnapshotHash, OriginalSourceHash: snap.Input.OriginalSourceHash, MappingVersion: snap.Input.MappingVersion, RuleVersion: p.Rules.Version, ScenarioState: "proposed", AdoptionState: "not_recorded"}
	if approval, ok := s.approvals[id]; ok && approval.ProposalHash == digest {
		out.ScenarioState = "scenario_approved"
	}
	if _, ok := s.results[id]; ok {
		out.ScenarioState = "candidate_prepared"
		out.AdoptionState = "awaiting_source_owner"
	}
	ctx, cancel := context.WithTimeout(ctx, s.timeout)
	defer cancel()
	// A prepared result is historical scenario evidence, not proof that its original
	// input is still current. Changed source/rules cannot imply fresh adoption.
	_, _, err := s.currentProposal(ctx, id, digest, now)
	if e := s.authorize(ctx, actor, access.Read, p.Scope, "", now.Add(time.Since(started))); e != nil {
		return Lifecycle{}, e
	}
	if ctx.Err() != nil {
		return Lifecycle{}, ctx.Err()
	}
	// No external callback follows this fence. A capability lookup or authorization
	// callback can cross expiry; request-start time cannot establish currentness.
	finalNow := now.Add(time.Since(started))
	stored, present := s.proposals[id]
	currentSource, sourcePresent := s.snapshots[p.SnapshotID]
	out.Current = err == nil && present && stored.Hash == digest &&
		stored.ExpiresAt.After(finalNow) && sourcePresent &&
		currentSource.Hash == p.SnapshotHash &&
		s.current[scopeKey(p.Scope)] == p.SnapshotID &&
		compatible(p.Capability, currentSource.Input, p.Mode, finalNow)
	return out, nil
}
