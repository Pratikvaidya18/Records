package main

import (
	"context"
	"encoding/json"
	"os"
	"strings"
	"testing"
	"time"

	"interim-registers/access"
	"interim-registers/privacy"
	"interim-registers/render"
)

// This authority is test-owned. Its lock is a one-process fixture boundary only.
type syntheticPrivacyLease struct {
	fixture  *appFixture
	snapshot PrivacySnapshot
	deny     bool
}

func (l *syntheticPrivacyLease) WithPrivacySnapshot(ctx context.Context, p access.Principal, a access.Action, b ScopeBinding, fn func(PrivacySnapshot) error) error {
	l.fixture.mu.Lock()
	defer l.fixture.mu.Unlock()
	if l.deny || l.fixture.revoked {
		return errApplication
	}
	return fn(l.snapshot)
}
func integratedPrivacyFixture(t *testing.T) (*appFixture, *syntheticPrivacyLease, *privacy.Registry, *bool, *bool) {
	t.Helper()
	f := newAppFixture(t)
	raw, e := os.ReadFile("privacy/testdata/python_vectors.json")
	if e != nil {
		t.Fatal(e)
	}
	var vectors []struct{ Policy privacy.Policy }
	d := json.NewDecoder(strings.NewReader(string(raw)))
	d.UseNumber()
	if e = d.Decode(&vectors); e != nil {
		t.Fatal(e)
	}
	p := vectors[0].Policy
	p["tenant"] = "tenant"
	p["organization"] = "org"
	approval, evidence := true, true
	reg, e := privacy.NewRegistry(func(string, string, time.Time) bool { return approval })
	if e != nil {
		t.Fatal(e)
	}
	if _, e = reg.Adopt(p, f.now); e != nil {
		t.Fatal(e)
	}
	c := privacy.Context{Purpose: "records_preparation", Controller: "TEST-employer", Processor: "TEST-records", DecisionRef: "TEST-policy@1", Classification: "ordinary", Compartments: []string{}}
	resource := privacy.Resource{ID: "source", Binding: privacy.Binding{Tenant: "tenant", Organization: "org"}, Privacy: c, Inventory: privacy.Inventory{Categories: []string{"ordinary"}, Fields: []string{"label"}, AgeClass: "adult", FlowIDs: []string{"local"}}}
	ref := PrivacyVersionRef{ID: "source", Revision: 1, Digest: f.binding.SourceDigest}
	l := &syntheticPrivacyLease{fixture: f, snapshot: PrivacySnapshot{Binding: f.binding, Source: ref, Roots: []PrivacyVersionRef{ref}, Versions: []PrivacyVersion{{Ref: ref, Resource: resource}}}}
	ev := &privacy.Evaluator{Registry: reg, Clock: func() time.Time { return f.now }, Classify: func(r privacy.Resource) (privacy.Inventory, error) { return r.Inventory, nil }, Authorize: func(privacy.Actor, string, privacy.Resource, privacy.Policy, time.Time) bool { return true }, Evidence: func(string, string, time.Time) bool { return evidence }}
	svc, e := access.New(access.Config{Issuer: "fixture", Audience: "fixture", Adapter: f, Directory: f, Assurance: access.StrictAssurance{MaxAge: time.Hour}})
	if e != nil {
		t.Fatal(e)
	}
	app := &Application{Access: svc, DatasetAuthority: f, Registry: f, Fence: &PolicyCurrentFence{Authority: l, Evaluator: ev}, Repository: f, Objects: f, Clock: func() time.Time { return f.now }, Render: func(ctx context.Context, r render.Request) (render.Result, error) {
		f.renderCalls++
		if f.renderHook != nil {
			f.renderHook()
		}
		out, err := render.Generate(ctx, r)
		if err != nil {
			return render.Result{}, err
		}
		return *out, nil
	}}
	f.handler, e = NewHandler(app)
	if e != nil {
		t.Fatal(e)
	}
	return f, l, reg, &approval, &evidence
}
func TestApplicationGoPrivacyPreparePreviewReview(t *testing.T) {
	requireDraftRenderer(t)
	f, _, _, _, _ := integratedPrivacyFixture(t)
	if w := f.request("POST", "/api/batches/synthetic-b/prepare", "maker", "", ""); w.Code != 201 {
		t.Fatalf("prepare: %d %s", w.Code, w.Body)
	}
	if w := f.request("GET", "/api/batches/synthetic-b/preview.pdf", "maker", "", ""); w.Code != 200 || !strings.HasPrefix(w.Body.String(), "%PDF") {
		t.Fatalf("preview: %d", w.Code)
	}
	var batch Batch
	if e := json.Unmarshal(f.versions[len(f.versions)-1].Snapshot, &batch); e != nil {
		t.Fatal(e)
	}
	match := "\"" + artifactSetDigest(batch.Outputs[0]) + "\""
	if w := f.request("POST", "/api/batches/synthetic-b/review", "reviewer", "", match); w.Code != 201 {
		t.Fatalf("review: %d %s", w.Code, w.Body)
	}
}
func TestApplicationGoPrivacyCurrentDenials(t *testing.T) {
	requireDraftRenderer(t)
	for _, kind := range []string{"approval", "evidence", "revocation", "expiry", "historical_restricted", "missing_history", "changed_pin", "unknown_flow", "minimization", "lease_denied"} {
		t.Run(kind, func(t *testing.T) {
			f, l, r, approval, evidence := integratedPrivacyFixture(t)
			if w := f.request("POST", "/api/batches/synthetic-b/prepare", "maker", "", ""); w.Code != 201 {
				t.Fatalf("prepare %d %s", w.Code, w.Body)
			}
			switch kind {
			case "approval":
				*approval = false
			case "evidence":
				*evidence = false
			case "revocation":
				r.Revoke("tenant", "org", "TEST-policy@1")
			case "expiry":
				f.now = time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC)
			case "changed_pin":
				l.snapshot.Binding.Pin = "changed"
			case "lease_denied":
				l.deny = true
			case "unknown_flow":
				l.snapshot.Versions[0].Resource.Inventory.FlowIDs = []string{"AI"}
			case "minimization":
				l.snapshot.Versions[0].Resource.Inventory.Fields = []string{"diagnosis"}
			case "historical_restricted", "missing_history":
				old := l.snapshot.Versions[0]
				old.Ref = PrivacyVersionRef{ID: "historical", Revision: 1, Digest: strings.Repeat("a", 64)}
				old.Resource.ID = "historical"
				old.Resource.Inventory.Compartments = []string{"clinical"}
				l.snapshot.Versions[0].Dependencies = []PrivacyVersionRef{old.Ref}
				if kind == "historical_restricted" {
					l.snapshot.Versions = append(l.snapshot.Versions, old)
				}
			}
			w := f.request("GET", "/api/batches/synthetic-b/preview.pdf", "maker", "", "")
			if w.Code != 403 || strings.HasPrefix(w.Body.String(), "%PDF") {
				t.Fatalf("disclosure permitted %d", w.Code)
			}
		})
	}
}
func TestApplicationGoPrivacyRevocationBeforeCommit(t *testing.T) {
	f, _, r, _, _ := integratedPrivacyFixture(t)
	f.renderHook = func() { r.Revoke("tenant", "org", "TEST-policy@1") }
	w := f.request("POST", "/api/batches/synthetic-b/prepare", "maker", "", "")
	if w.Code != 403 || len(f.versions) != 1 || len(f.objects) != 0 {
		t.Fatalf("mutation escaped denial: status=%d revisions=%d objects=%d", w.Code, len(f.versions), len(f.objects))
	}
}
func TestPrivacyFenceUnconfiguredDenied(t *testing.T) {
	if (&PolicyCurrentFence{}).WithCurrent(context.Background(), access.Principal{}, access.Read, ScopeBinding{}, func() error { t.Fatal("effect"); return nil }) == nil {
		t.Fatal("unconfigured allowed")
	}
}
