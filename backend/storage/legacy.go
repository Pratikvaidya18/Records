package storage

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"sort"
)

// LegacyPlan is a read-only inventory, not authorization to import synthetic data
// into production. No fixture is rewritten and legacy revisions stay in snapshot.
type LegacyPlan struct {
	SHA256        string
	Batches       []LegacyBatch
	ProfileCount  int
	ArtifactCount int
	Warnings      []string
}
type LegacyBatch struct {
	ID, Client     string
	LegacyRevision int
	Snapshot       json.RawMessage
}

// PlanLegacy reads the existing development JSON format without opening a DB or
// object store. Caller explicitly assigns authenticated tenant membership later.
func PlanLegacy(r io.Reader) (LegacyPlan, error) {
	var p LegacyPlan
	b, e := io.ReadAll(io.LimitReader(r, 64*1024*1024+1))
	if e != nil {
		return p, e
	}
	if len(b) > 64*1024*1024 {
		return p, errors.New("legacy fixture exceeds 64 MiB review limit")
	}
	h := sha256.Sum256(b)
	p.SHA256 = hex.EncodeToString(h[:])
	var s struct {
		Batches   map[string]json.RawMessage `json:"batches"`
		Profiles  map[string]json.RawMessage `json:"profiles"`
		Artifacts map[string]json.RawMessage `json:"artifacts"`
	}
	if e = json.Unmarshal(b, &s); e != nil {
		return p, e
	}
	if s.Batches == nil {
		return p, errors.New("missing legacy batches")
	}
	for key, raw := range s.Batches {
		var b struct {
			ID       string `json:"id"`
			Client   string `json:"client_id"`
			Revision int    `json:"revision"`
		}
		if e = json.Unmarshal(raw, &b); e != nil {
			return p, e
		}
		if b.ID == "" || b.ID != key || b.Client == "" {
			return p, fmt.Errorf("invalid legacy batch %q", key)
		}
		p.Batches = append(p.Batches, LegacyBatch{b.ID, b.Client, b.Revision, append(json.RawMessage(nil), raw...)})
	}
	sort.Slice(p.Batches, func(i, j int) bool { return p.Batches[i].ID < p.Batches[j].ID })
	p.ProfileCount = len(s.Profiles)
	p.ArtifactCount = len(s.Artifacts)
	p.Warnings = []string{"Synthetic development data only; no automatic production import.", "Assign and verify authenticated tenant/client membership explicitly.", "Upload immutable artifact bytes privately and verify hashes before committing metadata.", "Preserve the original JSON and SHA256; legacy revisions remain in the imported snapshot, with a new storage revision sequence."}
	return p, nil
}
