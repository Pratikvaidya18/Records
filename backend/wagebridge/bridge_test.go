package wagebridge

import (
	"context"
	"errors"
	"interim-registers/access"
	"net/http"
	"reflect"
	"strings"
	"testing"
	"time"
)

var now = time.Date(2026, 10, 1, 12, 0, 0, 0, time.UTC)

type authFixture struct{}

func (authFixture) ValidateConfiguration() error { return nil }
func (authFixture) Authenticate(_ context.Context, r *http.Request) (access.Identity, error) {
	return access.Identity{Subject: r.Header.Get("fixture-user"), Issuer: "fixture", Audience: "fixture", SessionID: "fixture", ExpiresAt: now.Add(24 * time.Hour), AuthenticatedAt: now, MFA: true}, nil
}

type directoryFixture struct{}

func (directoryFixture) SessionActive(context.Context, string, string) (bool, error) {
	return true, nil
}
func (directoryFixture) Lookup(_ context.Context, subject string) ([]access.Grant, error) {
	role := access.Maker
	if subject == "reviewer" {
		role = access.Reviewer
	}
	return []access.Grant{{Scope: access.Scope{Tenant: "tenant", Organization: "org", Site: "site"}, Role: role, ExpiresAt: now.Add(24 * time.Hour)}}, nil
}

type pipelineFixture struct {
	validations, rebuilds int
	fail                  bool
}

func (p *pipelineFixture) Validate(context.Context, Input) error {
	p.validations++
	if p.fail {
		return errors.New("mapping blocked")
	}
	return nil
}
func (p *pipelineFixture) Rebuild(context.Context, Snapshot) error { p.rebuilds++; return nil }

// This fixture is NOT a wages.complymgmt.ai engine or a statutory calculation.
// The 101.00 proposal is an arbitrary synthetic test value, not a wage rule.
type providerFixture struct {
	cap    Capability
	calls  int
	mutate func(*Response)
	fail   error
	cancel bool
}

func (p *providerFixture) Capabilities(context.Context) (Capability, error) {
	return copyOf(p.cap), nil
}
func (p *providerFixture) Propose(ctx context.Context, q Request) (Response, error) {
	p.calls++
	if p.fail != nil {
		return Response{}, p.fail
	}
	if p.cancel {
		<-ctx.Done()
		return Response{}, ctx.Err()
	}
	r := Response{RequestID: q.RequestID, SnapshotHash: q.SnapshotHash, Scope: q.Scope, Rules: q.Rules, Capability: q.Capability, Evidence: []string{"fixture://unqualified-example"}, Warnings: []string{"Synthetic engine; no legal qualification"}}
	if q.Mode == "restructure" {
		v := q.Rows[0].Values["basic_pay"]
		n := v
		n.Decimal = "101.00"
		r.Changes = []Change{{Token: q.Rows[0].Token, Field: "basic_pay", Old: v, New: n, Evidence: []string{"fixture://arbitrary-change"}}}
	}
	if p.mutate != nil {
		p.mutate(&r)
	}
	return r, nil
}
func fixture(t *testing.T) (*Service, *providerFixture, *pipelineFixture, access.Principal, access.Principal, Snapshot) {
	t.Helper()
	a, e := access.New(access.Config{Issuer: "fixture", Audience: "fixture", Adapter: authFixture{}, Directory: directoryFixture{}, Assurance: access.StrictAssurance{MaxAge: time.Hour}})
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
	p := &providerFixture{cap: Capability{Contract: ContractVersion, Provider: "synthetic-only", EngineVersion: "fixture-v1", RuleVersion: "fixture-r1", Jurisdiction: "fixture-jurisdiction", Category: "fixture-category", AsOf: now, ValidUntil: now.Add(time.Hour), Fields: []string{"basic_pay", "gross_pay"}, Currency: "INR", MoneyScale: 2, Check: true, Restructure: true}}
	pipe := &pipelineFixture{}
	s, e := New(a, p, pipe, 10*time.Millisecond)
	if e != nil {
		t.Fatal(e)
	}
	maker, reviewer := principal("maker"), principal("reviewer")
	in := Input{Scope: Scope{Tenant: "tenant", Organization: "org", Period: "2026-10", Sites: []string{"site"}}, Rules: RuleScope{Jurisdiction: p.cap.Jurisdiction, Category: p.cap.Category, Version: p.cap.RuleVersion, AsOf: now}, OriginalSourceHash: strings.Repeat("a", 64), MappingVersion: "mapping-v1", Rows: []Row{{Token: "row-1", Site: "site", Values: map[string]Value{"basic_pay": {Decimal: "100.00", Unit: "money", Currency: "INR", Scale: 2}, "gross_pay": {Decimal: "120.00", Unit: "money", Currency: "INR", Scale: 2}}}}}
	snap, e := s.Register(context.Background(), maker, in, now)
	if e != nil {
		t.Fatal(e)
	}
	return s, p, pipe, maker, reviewer, snap
}
func TestReviewApplyProvenanceAndRetry(t *testing.T) {
	s, p, pipe, m, r, snap := fixture(t)
	ctx := context.Background()
	proposal, e := s.Propose(ctx, m, snap.ID, "restructure", "key", now)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = s.Apply(ctx, r, proposal.ID, proposal.Hash, now); e == nil {
		t.Fatal("auto apply")
	}
	if _, e = s.Review(ctx, m, proposal.ID, proposal.Hash, now); e == nil {
		t.Fatal("maker approval")
	}
	if _, e = s.Review(ctx, r, proposal.ID, proposal.Hash, now); e != nil {
		t.Fatal(e)
	}
	out, e := s.Apply(ctx, r, proposal.ID, proposal.Hash, now)
	if e != nil {
		t.Fatal(e)
	}
	if !reflect.DeepEqual(s.snapshots[snap.ID], snap) {
		t.Fatal("original mutated")
	}
	if out.Snapshot.Input.OriginalSourceHash != snap.Input.OriginalSourceHash || out.Snapshot.Revision != 2 || out.Snapshot.Input.Rows[0].Values["gross_pay"] != snap.Input.Rows[0].Values["gross_pay"] || out.Snapshot.Input.Rows[0].Values["basic_pay"].Decimal != "101.00" || len(out.InvalidatedBindings) != 4 {
		t.Fatal("provenance/subset/bindings")
	}
	again, e := s.Apply(ctx, r, proposal.ID, proposal.Hash, now)
	if e != nil || again.Snapshot.ID != out.Snapshot.ID || pipe.rebuilds != 1 || p.calls != 1 {
		t.Fatal("retry side effects", e)
	}
}
func TestProposalIdempotencyAndAliasIsolation(t *testing.T) {
	s, p, _, m, r, snap := fixture(t)
	ctx := context.Background()
	snap.Input.Rows[0].Values["basic_pay"] = Value{}
	snap.Input.Scope.Sites[0] = "evil"
	proposal, e := s.Propose(ctx, m, snap.ID, "restructure", "key", now)
	if e != nil {
		t.Fatal(e)
	}
	id, digest := proposal.ID, proposal.Hash
	proposal.Changes[0].New.Decimal = "999.00"
	proposal.Scope.Sites[0] = "evil"
	proposal.Capability.Fields[0] = "bank_account"
	second, e := s.Propose(ctx, m, snap.ID, "restructure", "different-key", now)
	if e != nil || p.calls != 1 || second.Changes[0].New.Decimal != "101.00" {
		t.Fatal("alias/dedup", e)
	}
	if _, e = s.Propose(ctx, m, snap.ID, "check", "key", now); e == nil {
		t.Fatal("idempotency collision")
	}
	if _, e = s.Review(ctx, r, id, digest, now); e != nil {
		t.Fatal(e)
	}
	out, e := s.Apply(ctx, r, id, digest, now)
	if e != nil {
		t.Fatal(e)
	}
	out.Snapshot.Input.Rows[0].Values["basic_pay"] = Value{}
	again, e := s.Apply(ctx, r, id, digest, now)
	if e != nil || again.Snapshot.Input.Rows[0].Values["basic_pay"].Decimal != "101.00" {
		t.Fatal("result alias")
	}
}
func TestTamperedResponseBlocked(t *testing.T) {
	tests := map[string]func(*Response){
		"tenant": func(r *Response) { r.Scope.Tenant = "other" }, "period": func(r *Response) { r.Scope.Period = "2026-09" }, "hash": func(r *Response) { r.SnapshotHash = "bad" }, "request": func(r *Response) { r.RequestID = "bad" }, "engine": func(r *Response) { r.Capability.EngineVersion = "evil" }, "rules": func(r *Response) { r.Rules.Version = "evil" }, "unknown-row": func(r *Response) { r.Changes[0].Token = "row-999" }, "old-value": func(r *Response) { r.Changes[0].Old.Decimal = "1.00" }, "negative": func(r *Response) { r.Changes[0].New.Decimal = "-1.00" }, "rounding": func(r *Response) { r.Changes[0].New.Decimal = "101.001" }, "currency": func(r *Response) { r.Changes[0].New.Currency = "USD" }, "unit": func(r *Response) { r.Changes[0].New.Unit = "days" }, "scale": func(r *Response) { r.Changes[0].New.Scale = 3; r.Changes[0].New.Decimal = "101.000" }, "extra-field": func(r *Response) { r.Changes[0].Field = "bank_account" }, "duplicate": func(r *Response) { r.Changes = append(r.Changes, r.Changes[0]) }, "empty-evidence": func(r *Response) { r.Changes[0].Evidence = []string{" "} }, "missing-evidence": func(r *Response) { r.Evidence = nil },
	}
	for name, mutate := range tests {
		t.Run(name, func(t *testing.T) {
			s, p, _, m, _, snap := fixture(t)
			p.mutate = mutate
			if _, e := s.Propose(context.Background(), m, snap.ID, "restructure", "key", now); e == nil {
				t.Fatal("accepted tampering")
			}
			if len(s.proposals) != 0 {
				t.Fatal("stored failed proposal")
			}
		})
	}
}
func TestStaleExpiredUnsupportedBlocked(t *testing.T) {
	for _, kind := range []string{"source", "rule", "expiry", "jurisdiction", "engine"} {
		t.Run(kind, func(t *testing.T) {
			s, p, _, m, r, snap := fixture(t)
			ctx := context.Background()
			proposal, e := s.Propose(ctx, m, snap.ID, "restructure", "key", now)
			if e != nil {
				t.Fatal(e)
			}
			if _, e = s.Review(ctx, r, proposal.ID, proposal.Hash, now); e != nil {
				t.Fatal(e)
			}
			at := now
			switch kind {
			case "source":
				in := copyOf(snap.Input)
				in.MappingVersion = "mapping-v2"
				if _, e = s.Register(ctx, m, in, now); e != nil {
					t.Fatal(e)
				}
			case "rule":
				p.cap.RuleVersion = "new"
			case "expiry":
				at = now.Add(time.Hour)
			case "jurisdiction":
				p.cap.Jurisdiction = "unsupported"
			case "engine":
				p.cap.EngineVersion = "new"
			}
			if _, e = s.Apply(ctx, r, proposal.ID, proposal.Hash, at); e == nil {
				t.Fatal("applied stale")
			}
			if len(s.results) > 0 {
				t.Fatal("committed")
			}
		})
	}
}
func TestFailuresNeverCompliantOrBilled(t *testing.T) {
	s, p, pipe, m, r, snap := fixture(t)
	ctx := context.Background()
	p.fail = errors.New("transient")
	if _, e := s.Propose(ctx, m, snap.ID, "restructure", "key", now); e == nil {
		t.Fatal("failure")
	}
	p.fail = nil
	p.cancel = true
	if _, e := s.Propose(ctx, m, snap.ID, "restructure", "key", now); e == nil {
		t.Fatal("timeout")
	}
	p.cancel = false
	proposal, e := s.Propose(ctx, m, snap.ID, "restructure", "key", now)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = s.Review(ctx, r, proposal.ID, proposal.Hash, now); e != nil {
		t.Fatal(e)
	}
	pipe.fail = true
	if _, e = s.Apply(ctx, r, proposal.ID, proposal.Hash, now); e == nil {
		t.Fatal("validation")
	}
	if s.current[scopeKey(snap.Input.Scope)] != snap.ID || pipe.rebuilds != 0 {
		t.Fatal("failed pipeline committed")
	}
	pipe.fail = false
	if _, e = s.Apply(ctx, r, proposal.ID, proposal.Hash, now); e != nil {
		t.Fatal(e)
	}
}
func TestInputAndBoundary(t *testing.T) {
	s, _, _, m, _, snap := fixture(t)
	ctx := context.Background()
	for _, field := range []string{"pan", "bank_account", "name"} {
		in := copyOf(snap.Input)
		in.Rows[0].Values[field] = Value{Decimal: "1", Unit: "money", Currency: "INR"}
		if _, e := s.Register(ctx, m, in, now); e == nil {
			t.Fatal(field)
		}
	}
	in := copyOf(snap.Input)
	in.Scope.Tenant = "other"
	if _, e := s.Register(ctx, m, in, now); e == nil {
		t.Fatal("cross tenant")
	}
	if _, e := s.Propose(ctx, access.Principal{}, snap.ID, "check", "key", now); e == nil {
		t.Fatal("untrusted principal")
	}
	if _, e := DecodeResponse([]byte(`{"PAN":"secret"}`)); e == nil {
		t.Fatal("unknown JSON field")
	}
}
func TestCheckIsNotApply(t *testing.T) {
	s, _, _, m, r, snap := fixture(t)
	ctx := context.Background()
	p, e := s.Propose(ctx, m, snap.ID, "check", "key", now)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = s.Review(ctx, r, p.ID, p.Hash, now); e != nil {
		t.Fatal(e)
	}
	if _, e = s.Apply(ctx, r, p.ID, p.Hash, now); e == nil {
		t.Fatal("check generated source")
	}
}

func TestCapabilityAndSourceRejections(t *testing.T) {
	for _, kind := range []string{"contract", "currency", "scale", "field", "mode", "asof", "expiry", "jurisdiction"} {
		t.Run(kind, func(t *testing.T) {
			s, p, _, m, _, snap := fixture(t)
			switch kind {
			case "contract":
				p.cap.Contract = "v999"
			case "currency":
				p.cap.Currency = "USD"
			case "scale":
				p.cap.MoneyScale = 3
			case "field":
				p.cap.Fields = []string{"basic_pay"}
			case "mode":
				p.cap.Restructure = false
			case "asof":
				p.cap.AsOf = now.Add(-time.Hour)
			case "expiry":
				p.cap.ValidUntil = now
			case "jurisdiction":
				p.cap.Jurisdiction = "another"
			}
			if _, e := s.Propose(context.Background(), m, snap.ID, "restructure", "key", now); e == nil {
				t.Fatal("accepted unsupported capability")
			}
		})
	}
	for _, kind := range []string{"negative", "rounding", "currency", "unit", "duplicate-token", "unknown-site", "period", "hash"} {
		t.Run(kind, func(t *testing.T) {
			s, _, _, m, _, snap := fixture(t)
			in := copyOf(snap.Input)
			v := in.Rows[0].Values["basic_pay"]
			switch kind {
			case "negative":
				v.Decimal = "-100.00"
			case "rounding":
				v.Decimal = "100.001"
			case "currency":
				v.Currency = ""
			case "unit":
				v.Unit = "hours"
			case "duplicate-token":
				in.Rows = append(in.Rows, in.Rows[0])
			case "unknown-site":
				in.Rows[0].Site = "other"
			case "period":
				in.Scope.Period = "2026-13"
			case "hash":
				in.OriginalSourceHash = ""
			}
			in.Rows[0].Values["basic_pay"] = v
			if _, e := s.Register(context.Background(), m, in, now); e == nil {
				t.Fatal("accepted bad source")
			}
		})
	}
}
func TestExpiredProposalCannotReviewAndHashCannotChange(t *testing.T) {
	s, _, _, m, r, snap := fixture(t)
	ctx := context.Background()
	p, e := s.Propose(ctx, m, snap.ID, "restructure", "key", now)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = s.Review(ctx, r, p.ID, "tampered", now); e == nil {
		t.Fatal("hash")
	}
	if _, e = s.Review(ctx, r, p.ID, p.Hash, now.Add(time.Hour)); e == nil {
		t.Fatal("expired")
	}
	if _, e = s.Apply(ctx, access.Principal{}, p.ID, p.Hash, now); e == nil {
		t.Fatal("forged principal")
	}
}
