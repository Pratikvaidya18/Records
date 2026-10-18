package main

// This service is an in-process proof, not an HTTP provider or durable adapter.
import (
	"context"
	"encoding/json"
	"errors"
	"interim-registers/access"
	"interim-registers/integration"
)

var errSourceStaging = errors.New("source staging unavailable or binding invalid")

// SourceBinding is resolved by a trusted registry under a current authorization
// fence. A request's client IDs, crosswalk or classification cannot supply it.
type SourceBinding struct {
	BatchID string
	Caller  integration.CallerScope
	Kind    string // actual_source only; a Wages scenario cannot enter this seam.
}
type SourceReceipt struct {
	PayloadHash string                   `json:"payload_hash"`
	Original    []byte                   `json:"original"`
	Provenance  []integration.Provenance `json:"provenance"`
}
type SourceStage struct {
	Binding  SourceBinding     `json:"binding"`
	State    integration.State `json:"state"`
	Batch    Batch             `json:"batch"`
	Receipts []SourceReceipt   `json:"receipts"`
	History  []Batch           `json:"history"`
	Blockers []string          `json:"blockers"`
}

// SourceStageTransaction must resolve job from the authenticated principal, hold
// current authorization and source identity fences, and commit the ENTIRE document
// atomically with a revision CAS. It must never call fn on an arbitrary client ID.
// Only a locked memory test adapter currently implements this contract. The normal
// Store and Application Repository are deliberately NOT adapters for it.
type SourceStageTransaction interface {
	Update(context.Context, access.Principal, string, func(SourceBinding, SourceStage) (SourceStage, error)) error
}
type SourceStagingService struct{ transactions SourceStageTransaction }

func NewSourceStagingService(tx SourceStageTransaction) (*SourceStagingService, error) {
	if tx == nil {
		return nil, errSourceStaging
	}
	return &SourceStagingService{tx}, nil
}
func (s *SourceStagingService) Stage(ctx context.Context, p access.Principal, job string, raw []byte) error {
	if s == nil || s.transactions == nil || job == "" || p.Subject() == "" {
		return errSourceStaging
	}
	raw = append([]byte(nil), raw...)
	envelope, err := integration.Decode(raw)
	if err != nil {
		return err
	}
	return s.transactions.Update(ctx, p, job, func(binding SourceBinding, prior SourceStage) (SourceStage, error) {
		return stageSource(binding, prior, envelope, raw)
	})
}
func stageSource(binding SourceBinding, prior SourceStage, envelope integration.Envelope, raw []byte) (SourceStage, error) {
	if binding.BatchID == "" || binding.Kind != "actual_source" {
		return SourceStage{}, errSourceStaging
	}
	if prior.Batch.ID != "" {
		if binding.Kind != prior.Binding.Kind || binding.Caller.Scope != prior.Binding.Caller.Scope || binding.Caller.ConnectorID != prior.Binding.Caller.ConnectorID || binding.Caller.Establishment != prior.Binding.Caller.Establishment || prior.Batch.ID != binding.BatchID || prior.Batch.ClientID != binding.Caller.Scope.ClientID || prior.Batch.Period != binding.Caller.Scope.Period {
			return SourceStage{}, errSourceStaging
		}
	}
	result, err := integration.Apply(prior.State, envelope, binding.Caller)
	if err != nil {
		return SourceStage{}, err
	}
	// Detach all returned state, including unchanged duplicate receipts.
	encoded, err := json.Marshal(prior)
	if err != nil {
		return SourceStage{}, err
	}
	var next SourceStage
	if err = json.Unmarshal(encoded, &next); err != nil {
		return SourceStage{}, err
	}
	if result.Duplicate {
		return next, nil
	}
	if prior.Batch.ID != "" {
		next.History = append(next.History, next.Batch)
	}
	next.Binding = binding
	next.State = result.State
	next.Blockers = append([]string(nil), result.Blockers...)
	// A corrected source creates a fresh candidate; old mappings, previews, warning
	// acknowledgements and output eligibility are never inherited. History retains
	// the old candidate and receipts retain original API bytes and row lineage.
	next.Batch = Batch{ID: binding.BatchID, ClientID: binding.Caller.Scope.ClientID, Period: binding.Caller.Scope.Period, Status: "mapping_review_required", Revision: prior.Batch.Revision + 1, Limitations: append([]string(nil), limitations...)}
	for _, input := range result.Tables {
		b, err := json.Marshal(input)
		if err != nil {
			return SourceStage{}, err
		}
		var table Table
		if err = json.Unmarshal(b, &table); err != nil {
			return SourceStage{}, err
		}
		table.Approved = false
		table.ProfileReused = false
		next.Batch.Tables = append(next.Batch.Tables, table)
	}
	if len(next.Blockers) > 0 {
		next.Batch.Status = "source_review_required"
	}
	next.Receipts = append(next.Receipts, SourceReceipt{result.PayloadHash, append([]byte(nil), raw...), result.Provenance})
	// Validate uses the real shared mapping gate. Staging is never actual-source
	// acceptance, canonical approval, legal qualification or permission to render.
	validate(&next.Batch)
	if len(next.Blockers) > 0 {
		next.Batch.Status = "source_review_required"
	}
	detached, _ := json.Marshal(next)
	var isolated SourceStage
	json.Unmarshal(detached, &isolated)
	return isolated, nil
}
