package wagebridge

import (
	"context"
	"errors"
	"fmt"
	"interim-registers/access"
	"net/http"
	"sync"
	"testing"
	"time"
)

// Independently authored adversarial contract tests; all providers are local fixtures.
func TestIndependentQAExactDecimalBoundaries(t *testing.T) {
	for scale := 0; scale <= 6; scale++ {
		v := Value{Decimal: "999999999999999", Unit: "money", Currency: "INR", Scale: scale}
		if scale > 0 {
			v.Decimal += "."
			for i := 0; i < scale; i++ {
				v.Decimal += "9"
			}
		}
		if !validValue("basic_pay", v) {
			t.Fatalf("exact value rejected: %+v", v)
		}
		for _, bad := range []string{"NaN", "Inf", "1e2", "+1", " 1", "01", "-0", "0x10", "1000000000000000", v.Decimal + "0"} {
			w := v
			w.Decimal = bad
			if validValue("basic_pay", w) {
				t.Fatalf("accepted %q scale %d", bad, scale)
			}
		}
	}
}
func TestIndependentQAConcurrentApplyExactlyOnce(t *testing.T) {
	s, provider, pipe, m, r, snap := fixture(t)
	ctx := context.Background()
	p, e := s.Propose(ctx, m, snap.ID, "restructure", "race", now)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = s.Review(ctx, r, p.ID, p.Hash, now); e != nil {
		t.Fatal(e)
	}
	var wg sync.WaitGroup
	errs := make(chan error, 32)
	for i := 0; i < 32; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			out, e := s.Apply(ctx, r, p.ID, p.Hash, now)
			if e == nil && out.Snapshot.Revision != 2 {
				e = errors.New("wrong revision")
			}
			errs <- e
		}()
	}
	wg.Wait()
	close(errs)
	for e := range errs {
		if e != nil {
			t.Fatal(e)
		}
	}
	if pipe.rebuilds != 1 || provider.calls != 1 || len(s.snapshots) != 2 {
		t.Fatalf("duplicate effects: %d/%d/%d", pipe.rebuilds, provider.calls, len(s.snapshots))
	}
}

type qaDirectory struct{ revoked bool }

func (d *qaDirectory) SessionActive(context.Context, string, string) (bool, error) { return true, nil }
func (d *qaDirectory) Lookup(_ context.Context, subject string) ([]access.Grant, error) {
	role := access.Maker
	if subject == "reviewer" {
		role = access.Reviewer
	}
	return []access.Grant{{Scope: access.Scope{Tenant: "tenant", Organization: "org", Site: "site"}, Role: role, Revoked: d.revoked && subject == "reviewer", ExpiresAt: now.Add(time.Hour)}}, nil
}

type qaPipeline struct {
	validate func(Input)
	rebuild  func()
	fail     bool
}

func (p *qaPipeline) Validate(_ context.Context, in Input) error {
	if p.validate != nil {
		p.validate(in)
	}
	return nil
}
func (p *qaPipeline) Rebuild(context.Context, Snapshot) error {
	if p.rebuild != nil {
		p.rebuild()
	}
	if p.fail {
		return errors.New("rebuild failed")
	}
	return nil
}
func qaWithDirectory(t *testing.T) (*Service, *qaDirectory, *qaPipeline, access.Principal, access.Principal, Snapshot) {
	_, provider, _, _, _, snap := fixture(t)
	d := &qaDirectory{}
	pipe := &qaPipeline{}
	a, e := access.New(access.Config{Issuer: "fixture", Audience: "fixture", Adapter: authFixture{}, Directory: d, Assurance: access.StrictAssurance{MaxAge: time.Hour}})
	if e != nil {
		t.Fatal(e)
	}
	principal := func(subject string) access.Principal {
		r, _ := http.NewRequest("GET", "http://fixture", nil)
		r.Header.Set("fixture-user", subject)
		p, e := a.Authenticate(context.Background(), r, now)
		if e != nil {
			t.Fatal(e)
		}
		return p
	}
	s, e := New(a, provider, pipe, time.Second)
	if e != nil {
		t.Fatal(e)
	}
	m, r := principal("maker"), principal("reviewer")
	snap, e = s.Register(context.Background(), m, snap.Input, now)
	if e != nil {
		t.Fatal(e)
	}
	return s, d, pipe, m, r, snap
}
func TestIndependentQARevokedReviewerBlocked(t *testing.T) {
	s, d, _, m, r, snap := qaWithDirectory(t)
	ctx := context.Background()
	p, e := s.Propose(ctx, m, snap.ID, "restructure", "revoke", now)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = s.Review(ctx, r, p.ID, p.Hash, now); e != nil {
		t.Fatal(e)
	}
	d.revoked = true
	if _, e = s.Apply(ctx, r, p.ID, p.Hash, now); e == nil {
		t.Fatal("revoked reviewer applied")
	}
}
func TestIndependentQARebuildFailureAtomicity(t *testing.T) {
	s, _, pipe, m, r, snap := qaWithDirectory(t)
	ctx := context.Background()
	p, e := s.Propose(ctx, m, snap.ID, "restructure", "failure", now)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = s.Review(ctx, r, p.ID, p.Hash, now); e != nil {
		t.Fatal(e)
	}
	pipe.fail = true
	if _, e = s.Apply(ctx, r, p.ID, p.Hash, now); e == nil {
		t.Fatal("failed rebuild committed")
	}
	if len(s.results) != 0 || len(s.snapshots) != 1 || s.current[scopeKey(snap.Input.Scope)] != snap.ID {
		t.Fatal("non-atomic failure")
	}
	pipe.fail = false
	out, e := s.Apply(ctx, r, p.ID, p.Hash, now)
	if e != nil {
		t.Fatal(e)
	}
	for _, kind := range []string{"quote", "review", "preview", "output-eligibility"} {
		want := fmt.Sprintf("%s:%s", kind, snap.Hash)
		found := false
		for _, got := range out.InvalidatedBindings {
			if got == want {
				found = true
			}
		}
		if !found {
			t.Fatalf("missing %s", want)
		}
	}
}
func TestIndependentQARevocationDuringRebuild(t *testing.T) {
	s, d, pipe, m, r, snap := qaWithDirectory(t)
	ctx := context.Background()
	p, e := s.Propose(ctx, m, snap.ID, "restructure", "mid-flight", now)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = s.Review(ctx, r, p.ID, p.Hash, now); e != nil {
		t.Fatal(e)
	}
	pipe.rebuild = func() { d.revoked = true }
	if _, e = s.Apply(ctx, r, p.ID, p.Hash, now); e == nil {
		t.Fatal("reviewer revoked during rebuild yet new version committed")
	}
}

// The production adapter still needs an external transaction fence; these tests
// establish only the package's final local in-memory commit checks.
func TestIndependentQAPostCallbackFreshnessAndRetry(t *testing.T) {
	for _, stage := range []string{"validate", "rebuild"} {
		for _, kind := range []string{"revoked", "rules", "source", "expiry"} {
			t.Run(stage+"/"+kind, func(t *testing.T) {
				s, d, pipe, m, r, snap := qaWithDirectory(t)
				provider := s.provider.(*providerFixture)
				ctx := context.Background()
				if kind == "expiry" {
					provider.cap.ValidUntil = now.Add(30 * time.Millisecond)
				}
				originalCap := copyOf(provider.cap)
				p, e := s.Propose(ctx, m, snap.ID, "restructure", "final-fence", now)
				if e != nil {
					t.Fatal(e)
				}
				if _, e = s.Review(ctx, r, p.ID, p.Hash, now); e != nil {
					t.Fatal(e)
				}
				mutate := func() {
					switch kind {
					case "revoked":
						d.revoked = true
					case "rules":
						provider.cap.RuleVersion = "changed-during-preparation"
					case "source":
						s.current[scopeKey(snap.Input.Scope)] = "changed-during-preparation"
					case "expiry":
						time.Sleep(40 * time.Millisecond)
					}
				}
				if stage == "validate" {
					pipe.validate = func(Input) { mutate() }
				} else {
					pipe.rebuild = mutate
				}
				if _, e = s.Apply(ctx, r, p.ID, p.Hash, now); e == nil {
					t.Fatal("stale approval committed")
				}
				if len(s.results) != 0 || len(s.snapshots) != 1 || hash(s.snapshots[snap.ID]) != hash(snap) {
					t.Fatal("failed preparation changed immutable state")
				}
				// Restore the synthetic external state. Expiry is genuinely terminal and must
				// not be bypassed by rewinding time or editing the approved capability.
				if kind == "expiry" {
					return
				}
				d.revoked = false
				provider.cap = originalCap
				s.current[scopeKey(snap.Input.Scope)] = snap.ID
				pipe.validate = nil
				pipe.rebuild = nil
				out, e := s.Apply(ctx, r, p.ID, p.Hash, now)
				if e != nil || out.Snapshot.Revision != 2 {
					t.Fatal("restored authorized retry failed", e)
				}
				out.Snapshot.Input.Rows[0].Values["basic_pay"] = Value{}
				again, e := s.Apply(ctx, r, p.ID, p.Hash, now)
				if e != nil || again.Snapshot.Input.Rows[0].Values["basic_pay"].Decimal != "101.00" {
					t.Fatal("retry result alias", e)
				}
			})
		}
	}
}

func TestIndependentQAPreparationCannotMutateCandidateByAlias(t *testing.T) {
	s, _, pipe, m, r, snap := qaWithDirectory(t)
	ctx := context.Background()
	p, e := s.Propose(ctx, m, snap.ID, "restructure", "candidate-alias", now)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = s.Review(ctx, r, p.ID, p.Hash, now); e != nil {
		t.Fatal(e)
	}
	pipe.validate = func(in Input) { in.Rows[0].Values["basic_pay"] = Value{}; in.Scope.Sites[0] = "evil" }
	out, e := s.Apply(ctx, r, p.ID, p.Hash, now)
	if e != nil || out.Snapshot.Input.Rows[0].Values["basic_pay"].Decimal != "101.00" || out.Snapshot.Input.Scope.Sites[0] != "site" {
		t.Fatal("pipeline alias modified committed candidate", e)
	}
}
