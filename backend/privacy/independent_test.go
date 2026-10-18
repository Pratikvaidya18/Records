package privacy

import (
	"testing"
	"time"
)

type independentResolver struct{ policy Policy }

func (r independentResolver) Resolve(string, string, string, time.Time) (Policy, error) {
	return r.policy, nil
}

func independentEvaluator(p Policy) (*Evaluator, Actor, Resource) {
	binding := Binding{Tenant: "T", Organization: "O"}
	r := Resource{ID: "source", Binding: binding, Privacy: Context{Purpose: "records_preparation", Controller: "TEST-employer", Processor: "TEST-records", DecisionRef: "TEST-policy@1", Classification: "ordinary", Compartments: []string{}}, Inventory: Inventory{Categories: []string{"ordinary"}, Fields: []string{"label"}, AgeClass: "adult", FlowIDs: []string{"local"}}}
	e := &Evaluator{Registry: independentResolver{p}, Clock: registryNow, Classify: func(r Resource) (Inventory, error) { return r.Inventory, nil }, Authorize: func(Actor, string, Resource, Policy, time.Time) bool { return true }, Evidence: func(string, string, time.Time) bool { return true }}
	return e, Actor{Subject: "reviewer", Binding: binding}, r
}

func TestIndependentResolverPolicyBoundary(t *testing.T) {
	for _, kind := range []string{"baseline", "tenant", "organization", "identity", "version", "floating_version", "future", "expired", "review_due", "malformed"} {
		t.Run(kind, func(t *testing.T) {
			p := registryFixture(t)
			switch kind {
			case "tenant":
				p["tenant"] = "elsewhere"
			case "organization":
				p["organization"] = "elsewhere"
			case "identity":
				p["id"] = "other-policy"
			case "version":
				p["version"] = 2
			case "floating_version":
				p["version"] = 1.0
			case "future":
				p["valid_from"] = "2026-11-01T00:00:00Z"
			case "expired":
				p["valid_until"] = "2026-10-01T00:00:00Z"
				p["review_due"] = "2026-10-01T00:00:00Z"
			case "review_due":
				p["review_due"] = "2026-10-01T00:00:00Z"
			case "malformed":
				delete(p, "notice_ref")
			}
			e, a, r := independentEvaluator(p)
			err := e.Check(a, "read", []Resource{r}, r.Privacy)
			if (err == nil) != (kind == "baseline") {
				t.Fatalf("allowed=%t, expected baseline only: %v", err == nil, err)
			}
		})
	}
}

func TestIndependentTypedPhasesCannotSkipEvidence(t *testing.T) {
	p := registryFixture(t)
	phases := p["phases"].([]any)
	p["phases"] = []map[string]any{phases[0].(map[string]any), phases[1].(map[string]any)}
	if err := ValidatePolicy(p); err != nil {
		t.Fatal(err)
	}
	e, a, r := independentEvaluator(p)
	visited := false
	e.Evidence = func(ref, digest string, now time.Time) bool {
		if ref == "TEST-readiness" {
			visited = true
			return false
		}
		return true
	}
	if err := e.Check(a, "read", []Resource{r}, r.Privacy); err == nil {
		t.Fatal("unverified phase accepted")
	}
	if !visited {
		t.Fatal("typed phase evidence was skipped")
	}
}

func TestIndependentRuntimeTimestampForms(t *testing.T) {
	for _, end := range []string{"2027-01-01 00:00:00+00:00", "2027-01-01T00:00:00+0000", "2027-01-01T00:00:00+00", "2027-01-01T00:00+00:00"} {
		t.Run(end, func(t *testing.T) {
			p := registryFixture(t)
			p["valid_until"] = end
			p["review_due"] = end
			ret := p["retention"].(map[string]any)["ordinary"].(map[string]any)
			ret["end"] = end
			ret["review_due"] = end
			p["flows"].(map[string]any)["local"].(map[string]any)["valid_until"] = end
			if err := ValidatePolicy(p); err != nil {
				t.Fatalf("fixture validation: %v", err)
			}
			e, a, r := independentEvaluator(p)
			if err := e.Check(a, "read", []Resource{r}, r.Privacy); err != nil {
				t.Fatalf("valid Python timestamp form denied: %v", err)
			}
		})
	}
}
