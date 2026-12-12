package privacy

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"testing"
	"time"
)

type parityResource struct {
	ID        string     `json:"id"`
	Binding   Binding    `json:"binding"`
	Context   Context    `json:"context"`
	Inventory *Inventory `json:"inventory"`
}
type parityVector struct {
	Name           string           `json:"name"`
	Policy         Policy           `json:"policy"`
	Context        Context          `json:"context"`
	Inventory      *Inventory       `json:"inventory"`
	Action         string           `json:"action"`
	ActorBinding   Binding          `json:"actor_binding"`
	Resources      []parityResource `json:"resources"`
	Clock          string           `json:"clock"`
	Approved       bool             `json:"approved"`
	EvidenceOK     bool             `json:"evidence_ok"`
	Grant          bool             `json:"grant"`
	Revoked        bool             `json:"revoked"`
	Superseded     bool             `json:"superseded"`
	EvidenceDenied []string         `json:"evidence_denied"`
	Expected       struct {
		Allowed       bool     `json:"allowed"`
		PolicyDigest  string   `json:"policy_digest"`
		PhaseStatuses []string `json:"phase_statuses"`
		Reason        string   `json:"reason"`
	} `json:"expected"`
}

func readParityVectors(t *testing.T) []parityVector {
	t.Helper()
	data, err := os.ReadFile("testdata/python_vectors.json")
	if err != nil {
		t.Fatal(err)
	}
	var vectors []parityVector
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.UseNumber()
	if err := decoder.Decode(&vectors); err != nil {
		t.Fatal(err)
	}
	if len(vectors) < 100 {
		t.Fatalf("unexpectedly incomplete parity fixture: %d cases", len(vectors))
	}
	return vectors
}

func cloneParityPolicy(t *testing.T, p Policy) Policy {
	t.Helper()
	data, err := json.Marshal(p)
	if err != nil {
		t.Fatal(err)
	}
	var result Policy
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.UseNumber()
	if err := decoder.Decode(&result); err != nil {
		t.Fatal(err)
	}
	return result
}

func TestOriginalPythonParity(t *testing.T) {
	for _, vector := range readParityVectors(t) {
		t.Run(vector.Name, func(t *testing.T) {
			now, err := time.Parse(time.RFC3339Nano, vector.Clock)
			if err != nil {
				t.Fatal(err)
			}
			digest, err := Fingerprint(vector.Policy)
			if err != nil {
				t.Fatalf("fingerprint: %v", err)
			}
			if digest != vector.Expected.PolicyDigest {
				t.Errorf("canonical digest = %s, Python = %s", digest, vector.Expected.PolicyDigest)
			}
			phases, _ := vector.Policy["phases"].([]any)
			for i, raw := range phases {
				phase, ok := raw.(map[string]any)
				if !ok {
					continue
				}
				// Python's standalone phase_status is truthy on invalid values;
				// compare metadata only on typed phases validated by the contract.
				if _, ok := phase["calendar_confirmed"].(bool); !ok {
					continue
				}
				if i >= len(vector.Expected.PhaseStatuses) {
					continue
				}
				status, err := PhaseStatus(phase, now)
				if err != nil || status != vector.Expected.PhaseStatuses[i] {
					t.Errorf("phase %d: status %q error %v, Python = %q", i, status, err, vector.Expected.PhaseStatuses[i])
				}
			}
			approved := true
			registry, err := NewRegistry(func(ref, dg string, at time.Time) bool { return approved })
			if err != nil {
				t.Fatal(err)
			}
			ref, decisionErr := registry.Adopt(vector.Policy, now)
			if decisionErr == nil {
				if vector.Superseded {
					successor := cloneParityPolicy(t, vector.Policy)
					n, err := strconv.Atoi(string(successor["version"].(json.Number)))
					if err != nil {
						t.Fatal(err)
					}
					successor["version"] = json.Number(strconv.Itoa(n + 1))
					if _, err := registry.Adopt(successor, now); err != nil {
						t.Fatalf("superseding fixture: %v", err)
					}
				}
				if vector.Revoked {
					registry.Revoke(str(vector.Policy["tenant"]), str(vector.Policy["organization"]), ref)
				}
				approved = vector.Approved
				resources := make([]Resource, 0, len(vector.Resources))
				inventories := map[string]*Inventory{}
				for _, raw := range vector.Resources {
					r := Resource{ID: raw.ID, Binding: raw.Binding, Privacy: raw.Context}
					if raw.Inventory != nil {
						r.Inventory = *raw.Inventory
					}
					resources = append(resources, r)
					inventories[raw.ID] = raw.Inventory
				}
				evaluator := &Evaluator{
					Registry: registry,
					Clock:    func() time.Time { return now },
					Classify: func(r Resource) (Inventory, error) {
						inventory := inventories[r.ID]
						if inventory == nil {
							return Inventory{}, errors.New("fixture inventory unavailable")
						}
						return *inventory, nil
					},
					Authorize: func(Actor, string, Resource, Policy, time.Time) bool { return vector.Grant },
					Evidence: func(ref, dg string, at time.Time) bool {
						if !vector.EvidenceOK || dg != vector.Expected.PolicyDigest || !at.Equal(now) {
							return false
						}
						for _, denied := range vector.EvidenceDenied {
							if denied == ref {
								return false
							}
						}
						return true
					},
				}
				decisionErr = evaluator.Check(Actor{Subject: "TEST-maker", Binding: vector.ActorBinding}, vector.Action, resources, vector.Context)
			}
			if allowed := decisionErr == nil; allowed != vector.Expected.Allowed {
				t.Errorf("Go allowed=%t (%v), Python allowed=%t (%s)", allowed, decisionErr, vector.Expected.Allowed, vector.Expected.Reason)
			}
		})
	}
}

func TestPythonFixtureReproducible(t *testing.T) {
	python, err := exec.LookPath("python3")
	if err != nil {
		t.Skip("python3 is not installed; frozen parity vectors still tested")
	}
	script := filepath.Join("..", "..", "..", "privacy-next", "export_go_vectors.py")
	if _, err := os.Stat(script); os.IsNotExist(err) {
		t.Skip("original Python source not included in this package checkout")
	}
	cmd := exec.Command(python, script, "--check")
	cmd.Env = append(os.Environ(), "PYTHONHASHSEED=47")
	if output, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("Python golden regeneration: %v\n%s", err, output)
	}
}
