package privacy

import (
	"encoding/json"
	"math"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

const registryPolicyJSON = `{"id": "TEST-policy", "version": 1, "tenant": "T", "organization": "O", "purpose": "records_preparation", "controller": "TEST-employer", "processor": "TEST-records", "role": "processor", "role_assessment_ref": "TEST-role", "instructions_ref": "TEST-instructions", "facts": {"establishment": "TEST-assessed-fact", "targeting": "TEST-assessed-fact", "monitoring": "TEST-assessed-fact", "processing_locations": "TEST-assessed-fact", "person_locations": "TEST-assessed-fact", "jurisdictions": "TEST-assessed-fact", "source_collection": "TEST-assessed-fact"}, "categories": ["ordinary"], "fields": ["label", "valid", "evidenceRefs", "sourceURI", "contentSHA256", "sourceRevision", "capturedOn"], "compartments": [], "allowed_actions": ["read", "write"], "basis_assessments": {"ordinary": {"basis_ref": "TEST-basis", "special_category": false, "special_condition_ref": null, "consent_based": false, "consent_validity_ref": null}}, "notice_ref": "TEST-notice", "age_assessments": {"adult": "TEST-age"}, "retention": {"ordinary": {"authority_ref": "TEST-retention", "trigger_ref": "TEST-event", "start": "2026-01-01T00:00:00Z", "end": "2027-01-01T00:00:00Z", "review_due": "2027-01-01T00:00:00Z", "hold_refs": []}}, "flows": {"local": {"vendor_ref": "TEST-vendor", "contract_ref": "TEST-contract", "locations": ["TEST-location"], "transfer_assessment_ref": "TEST-transfer", "localisation_assessment_ref": "TEST-localisation", "valid_until": "2027-01-01T00:00:00Z"}}, "phases": [{"regime": "TEST-current", "source_ref": "TEST-source", "commencement_formula": "TEST-formula", "planning_effective_at": "2026-01-01T00:00:00Z", "calendar_confirmed": true, "assessment_ref": "TEST-current-assessment"}, {"regime": "TEST-future", "source_ref": "TEST-final-source", "commencement_formula": "TEST-relative-formula", "planning_effective_at": "2027-01-01T00:00:00Z", "calendar_confirmed": false, "assessment_ref": "TEST-readiness"}], "screening_ref": "TEST-screening", "conflict_status": "none", "conflict_resolution_ref": null, "approval_ref": "TEST-approval", "valid_from": "2026-01-01T00:00:00Z", "valid_until": "2027-01-01T00:00:00Z", "review_due": "2027-01-01T00:00:00Z"}`

func registryFixture(t *testing.T) Policy {
	t.Helper()
	d := json.NewDecoder(strings.NewReader(registryPolicyJSON))
	d.UseNumber()
	var p Policy
	if e := d.Decode(&p); e != nil {
		t.Fatal(e)
	}
	return p
}
func registryNow() time.Time { return time.Date(2026, 10, 17, 14, 0, 0, 0, time.UTC) }
func TestRegistryRejectsMissingVerifier(t *testing.T) {
	if _, e := NewRegistry(nil); e == nil {
		t.Fatal("nil verifier accepted")
	}
	var r *Registry
	if _, e := r.Resolve("T", "O", "TEST-policy@1", registryNow()); e == nil {
		t.Fatal("nil registry accepted")
	}
}
func TestRegistryConcurrentAdoptionAndCopies(t *testing.T) {
	r, _ := NewRegistry(func(string, string, time.Time) bool { return true })
	p := registryFixture(t)
	var successes atomic.Int64
	var wg sync.WaitGroup
	for i := 0; i < 32; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, e := r.Adopt(p, registryNow()); e == nil {
				successes.Add(1)
			}
		}()
	}
	wg.Wait()
	if successes.Load() != 1 {
		t.Fatalf("concurrent successes %d", successes.Load())
	}
	p["purpose"] = "changed"
	p["facts"].(map[string]any)["establishment"] = "changed"
	got, e := r.Resolve("T", "O", "TEST-policy@1", registryNow())
	if e != nil {
		t.Fatal(e)
	}
	if got["purpose"] == "changed" || got["facts"].(map[string]any)["establishment"] == "changed" {
		t.Fatal("adopted policy aliased")
	}
	got["purpose"] = "changed"
	again, e := r.Resolve("T", "O", "TEST-policy@1", registryNow())
	if e != nil || again["purpose"] == "changed" {
		t.Fatal("resolved policy aliased", e)
	}
}
func TestRegistryRechecksRevocationDuringVerifier(t *testing.T) {
	var r *Registry
	revoke := false
	r, _ = NewRegistry(func(string, string, time.Time) bool {
		if revoke {
			r.Revoke("T", "O", "TEST-policy@1")
		}
		return true
	})
	if _, e := r.Adopt(registryFixture(t), registryNow()); e != nil {
		t.Fatal(e)
	}
	revoke = true
	if _, e := r.Resolve("T", "O", "TEST-policy@1", registryNow()); e == nil {
		t.Fatal("revocation during verify allowed")
	}
}
func TestRegistryVerifierPanicDenies(t *testing.T) {
	r, _ := NewRegistry(func(string, string, time.Time) bool { panic("unavailable") })
	if _, e := r.Adopt(registryFixture(t), registryNow()); e == nil {
		t.Fatal("panic did not deny")
	}
}
func TestPolicyMalformedValuesFailClosed(t *testing.T) {
	for _, v := range []any{true, 1.0, json.Number("1.0"), json.Number("1e0"), json.Number("1 2"), nil, 0, -1} {
		p := registryFixture(t)
		p["version"] = v
		if e := ValidatePolicy(p); e == nil {
			t.Errorf("version %#v accepted", v)
		}
	}
	for _, v := range []any{nil, true, "oops", []any{}, map[string]any{"bad": true}} {
		for _, k := range []string{"facts", "retention", "basis_assessments", "phases", "flows", "age_assessments"} {
			p := registryFixture(t)
			p[k] = v
			if e := ValidatePolicy(p); e == nil {
				t.Errorf("%s malformed value accepted", k)
			}
		}
	}
	for _, v := range []any{math.NaN(), math.Inf(1), func() {}, make(chan int), "\xff", json.RawMessage(`{"x":1}`)} {
		p := registryFixture(t)
		p["conflict_resolution_ref"] = v
		if _, e := Fingerprint(p); e == nil { // RawMessage is intentionally a byte slice JSON array, not raw code.
			if _, ok := v.(json.RawMessage); !ok {
				t.Errorf("malformed value %#v fingerprinted", v)
			}
		}
	}
	p := registryFixture(t)
	p["conflict_resolution_ref"] = p
	if _, e := Fingerprint(p); e == nil {
		t.Fatal("cyclic JSON accepted")
	}
}
func TestFingerprintPythonUnicodeAndNumbers(t *testing.T) {
	p := Policy{"é": "😀\u007f<>&\n", "numbers": []any{1, 1.0, 1e-5, 1e-4, 1e16, math.Copysign(0, -1)}}
	b, e := policyCanonical(p)
	if e != nil {
		t.Fatal(e)
	}
	want := `{"numbers":[1,1.0,1e-05,0.0001,1e+16,-0.0],"\u00e9":"\ud83d\ude00\u007f<>&\n"}`
	if string(b) != want {
		t.Fatalf("canonical mismatch\ngot %s\nwant %s", b, want)
	}
}
