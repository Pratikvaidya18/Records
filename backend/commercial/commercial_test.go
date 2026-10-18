package commercial

import (
	"encoding/json"
	"errors"
	"math"
	"reflect"
	"testing"
	"testing/quick"
	"time"
)

var now = time.Date(2026, 10, 17, 0, 0, 0, 0, time.UTC)

func fixture() (Scope, Catalog) {
	return Scope{Routes: "B", Resources: []ResourceSpec{{ID: "register-set", Route: "B"}}, TenantID: "tenant", OrganizationID: "org", BatchManifestHash: "manifest-v1", ReportPeriod: "2026-10", Jurisdiction: "fixture-jurisdiction", Currency: "INR", LocationIDs: []string{"loc-b", "loc-a"}, UniqueEmploymentIDs: []string{"person-b", "person-a"}, Forms: []string{"fixture-form"}, IdentityCountConfirmed: true, CoverageVersion: "coverage-1", TermsVersion: "terms-1"}, Catalog{Version: "FIXTURE-ONLY-v1", Currency: "INR", Jurisdiction: "fixture-jurisdiction", TermsVersion: "terms-1", Enabled: true, OwnerApproved: true, AmountPolicy: "all_in_minor_units", ValidFrom: now.Add(-time.Hour), ValidUntil: now.Add(time.Hour), Forms: []string{"fixture-form"}, Rates: []Rate{{Routes: "B", ID: "pack", Model: "package", BaseMinor: 1000}, {Routes: "B", ID: "loc", Model: "per_location", PerLocationMinor: 300}, {Routes: "B", ID: "person", Model: "per_employee", PerEmployeeMinor: 200}, {Routes: "B", ID: "hybrid", Model: "hybrid", BaseMinor: 100, PerLocationMinor: 100, PerEmployeeMinor: 100}}, AdvisoryAvailable: true, AdvisoryMinor: 250, FixtureOnly: true}
}
func principal() Principal { return Principal{"tenant", "org"} }

// Test-only verifier. Never ship this as a production adapter.
type fixtureVerifier struct{}

func (fixtureVerifier) Verify(b []byte) (PaymentEvent, error) {
	var e PaymentEvent
	err := json.Unmarshal(b, &e)
	return e, err
}
func apply(s *Store, e PaymentEvent) (Order, error) {
	b, _ := json.Marshal(e)
	return s.Apply(b, fixtureVerifier{})
}
func setup(t *testing.T) (*Store, Scope, Order) {
	t.Helper()
	scope, c := fixture()
	s := NewSandboxStore()
	q, e := s.Issue(principal(), scope, c, now, time.Minute)
	if e != nil {
		t.Fatal(e)
	}
	o, e := s.CreateOrder(principal(), q.ID, q.Options[0].RateID, "key", scope, now)
	if e != nil {
		t.Fatal(e)
	}
	return s, scope, o
}
func event(o Order, id, kind string, seq uint64) PaymentEvent {
	return PaymentEvent{EventID: id, OrderID: o.ID, TenantID: o.Scope.TenantID, OrganizationID: o.Scope.OrganizationID, Currency: o.Currency, Kind: kind, AmountMinor: o.AmountMinor, Sequence: seq}
}
func TestQuoteComparisonAndFreeValidation(t *testing.T) {
	s, c := fixture()
	s.Advisory = true
	s.Routes = "AB"
	s.Resources = append(s.Resources, ResourceSpec{ID: "assessment", Route: "A"})
	q, e := BuildQuote(s, c, now, time.Minute)
	if e != nil {
		t.Fatal(e)
	}
	if q.Options[0].RateID != "person" || q.Options[0].TotalMinor != 650 || q.BasicValidationMinor != 0 {
		t.Fatal(q)
	}
	for _, o := range q.Options {
		sum := int64(0)
		for _, l := range o.Lines {
			sum += l.TotalMinor
		}
		if sum != o.TotalMinor {
			t.Fatal(o)
		}
	}
}
func TestBlockedCatalogsAndScopes(t *testing.T) {
	for _, change := range []func(*Scope, *Catalog){func(s *Scope, c *Catalog) { s.Jurisdiction = "unknown" }, func(s *Scope, c *Catalog) { c.Enabled = false }, func(s *Scope, c *Catalog) { c.OwnerApproved = false }, func(s *Scope, c *Catalog) { c.Rates = nil }, func(s *Scope, c *Catalog) { s.IdentityCountConfirmed = false }, func(s *Scope, c *Catalog) { s.ReportPeriod = "2026" }, func(s *Scope, c *Catalog) { s.UniqueEmploymentIDs = []string{"a", "a"} }, func(s *Scope, c *Catalog) { c.AmountPolicy = "tax_unknown" }, func(s *Scope, c *Catalog) { c.Rates[0].BaseMinor = -1 }, func(s *Scope, c *Catalog) { c.Rates[1].PerLocationMinor = math.MaxInt64 }} {
		s, c := fixture()
		change(&s, &c)
		if _, e := BuildQuote(s, c, now, time.Minute); e == nil {
			t.Fatal("expected fail closed")
		}
	}
}
func TestQuoteImmutableExpiryAndScope(t *testing.T) {
	scope, c := fixture()
	s := NewSandboxStore()
	q, e := s.Issue(principal(), scope, c, now, time.Minute)
	if e != nil {
		t.Fatal(e)
	}
	q.Options[0].TotalMinor = 1
	q.Scope.LocationIDs[0] = "tampered"
	o, e := s.CreateOrder(principal(), q.ID, "person", "key", scope, now)
	if e != nil || o.AmountMinor != 400 {
		t.Fatal(o, e)
	}
	scope.BatchManifestHash = "correction"
	if _, e = s.CreateOrder(principal(), q.ID, "person", "other", scope, now); !errors.Is(e, ErrRequote) {
		t.Fatal(e)
	}
	scope, _ = fixture()
	if _, e = s.CreateOrder(principal(), q.ID, "person", "expired", scope, now.Add(time.Minute)); !errors.Is(e, ErrRequote) {
		t.Fatal(e)
	}
}
func TestPaymentTamperingWrongClientReplayOrdering(t *testing.T) {
	s, scope, o := setup(t)
	for _, change := range []func(*PaymentEvent){func(e *PaymentEvent) { e.AmountMinor++ }, func(e *PaymentEvent) { e.Currency = "USD" }, func(e *PaymentEvent) { e.TenantID = "other" }, func(e *PaymentEvent) { e.OrganizationID = "other" }} {
		ev := event(o, "bad", "paid", 1)
		change(&ev)
		if _, e := apply(s, ev); e == nil {
			t.Fatal("tamper accepted")
		}
	}
	ev := event(o, "paid", "paid", 2)
	paid, e := apply(s, ev)
	if e != nil || paid.State != "paid" || paid.Delivered {
		t.Fatal(paid, e)
	}
	if _, e = apply(s, ev); e != nil {
		t.Fatal(e)
	}
	ev.Kind = "refunded"
	if _, e = apply(s, ev); e == nil {
		t.Fatal("event ID reuse accepted")
	}
	if _, e = apply(s, event(o, "stale", "failed", 1)); e == nil {
		t.Fatal("stale accepted")
	}
	if _, e = s.Read(Principal{"wrong", "org"}, o.ID); e == nil {
		t.Fatal("wrong client")
	}
	if _, e = s.Download(principal(), o.ID, scope); e == nil {
		t.Fatal("ungenerated download")
	}
}
func TestRefundBeforeAndAfterPaid(t *testing.T) {
	for _, before := range []bool{true, false} {
		s, scope, o := setup(t)
		if !before {
			if _, e := apply(s, event(o, "paid", "paid", 1)); e != nil {
				t.Fatal(e)
			}
			if _, e := s.RecordGeneration(principal(), o.ID, o.ScopeHash, "artifact", true, true); e != nil {
				t.Fatal(e)
			}
		}
		if _, e := apply(s, event(o, "refund", "refunded", 3)); e != nil {
			t.Fatal(e)
		}
		if _, e := apply(s, event(o, "late-paid", "paid", 4)); e == nil {
			t.Fatal("refund resurrected")
		}
		if _, e := s.Download(principal(), o.ID, scope); e == nil {
			t.Fatal("refunded entitlement")
		}
	}
}
func TestGenerationFailureRetryAndRedownload(t *testing.T) {
	s, scope, o := setup(t)
	apply(s, event(o, "paid", "paid", 1))
	o, e := s.RecordGeneration(principal(), o.ID, o.ScopeHash, "", false, false)
	if e != nil || o.Generation != "failed" || o.Delivered || o.State != "paid" {
		t.Fatal(o, e)
	}
	if _, e = s.RecordGeneration(principal(), o.ID, o.ScopeHash, "a", true, false); e == nil {
		t.Fatal("unqualified artifact")
	}
	if _, e = s.RecordGeneration(principal(), o.ID, o.ScopeHash, "a", true, true); e != nil {
		t.Fatal(e)
	}
	for i := 0; i < 2; i++ {
		if a, e := s.Download(principal(), o.ID, scope); e != nil || a != "a" {
			t.Fatal(a, e)
		}
	}
	if e = s.MarkDelivered(principal(), o.ID, "a"); e != nil {
		t.Fatal(e)
	}
	scope.BatchManifestHash = "changed"
	if _, e = s.Download(principal(), o.ID, scope); e == nil {
		t.Fatal("changed scope allowed")
	}
}
func TestIdempotencyAndFixtureBoundary(t *testing.T) {
	s, scope, o := setup(t)
	again, e := s.CreateOrder(principal(), o.QuoteID, o.RateID, "key", scope, now.Add(time.Hour))
	if e != nil || !reflect.DeepEqual(o, again) {
		t.Fatal(again, e)
	}
	if _, e = s.CreateOrder(principal(), o.QuoteID, "pack", "key", scope, now); e == nil {
		t.Fatal("reused key")
	}
	_, c := fixture()
	prod := NewStore()
	q, _ := prod.Issue(principal(), scope, c, now, time.Minute)
	if _, e = prod.CreateOrder(principal(), q.ID, "person", "key", scope, now); e == nil {
		t.Fatal("fixture production order")
	}
}
func TestCancelAndFailure(t *testing.T) {
	s, scope, o := setup(t)
	if _, e := apply(s, event(o, "failed", "failed", 1)); e != nil {
		t.Fatal(e)
	}
	if _, e := s.Download(principal(), o.ID, scope); e == nil {
		t.Fatal("failed allowed")
	}
	if _, e := apply(s, event(o, "cancel", "cancelled", 2)); e != nil {
		t.Fatal(e)
	}
	if _, e := apply(s, event(o, "paid", "paid", 3)); e == nil {
		t.Fatal("cancel resurrected")
	}
}
func TestPropertyCheapestAndOrderIndependent(t *testing.T) {
	f := func(a, b uint16) bool {
		s, c := fixture()
		c.Rates[0].BaseMinor = int64(a)
		c.Rates[1].PerLocationMinor = int64(b)
		q, e := BuildQuote(s, c, now, time.Minute)
		if e != nil {
			return false
		}
		for _, o := range q.Options {
			if o.TotalMinor < q.Options[0].TotalMinor {
				return false
			}
		}
		s.LocationIDs[0], s.LocationIDs[1] = s.LocationIDs[1], s.LocationIDs[0]
		r, e := BuildQuote(s, c, now, time.Minute)
		return e == nil && q.ID == r.ID
	}
	if e := quick.Check(f, &quick.Config{MaxCount: 1000}); e != nil {
		t.Fatal(e)
	}
}

func TestIncludedSameScopeArtifactCorrection(t *testing.T) {
	s, scope, o := setup(t)
	apply(s, event(o, "paid", "paid", 1))
	s.RecordGeneration(principal(), o.ID, o.ScopeHash, "a", true, true)
	s.MarkDelivered(principal(), o.ID, "a")
	corrected, e := s.CorrectArtifact(principal(), o.ID, o.ScopeHash, "a", "b", true)
	if e != nil || corrected.Delivered || len(corrected.ArtifactLineage) != 1 || corrected.AmountMinor != o.AmountMinor {
		t.Fatal(corrected, e)
	}
	if hash, e := s.Download(principal(), o.ID, scope); e != nil || hash != "b" {
		t.Fatal(hash, e)
	}
	if _, e := s.CorrectArtifact(principal(), o.ID, "changed-scope", "b", "c", true); e == nil {
		t.Fatal("changed correction scope")
	}
	if _, e := s.CorrectArtifact(principal(), o.ID, o.ScopeHash, "a", "c", true); e == nil {
		t.Fatal("stale correction")
	}
}

// Even contradictory normalized revisions must never leave known-revoked access live.
func TestTerminalEvidenceRevokesRegardlessOfArrivalOrRevision(t *testing.T) {
	for _, kind := range []string{"refunded", "cancelled"} {
		for _, terminalFirst := range []bool{false, true} {
			s, scope, o := setup(t)
			terminal := event(o, "terminal", kind, 1)
			paid := event(o, "paid", "paid", 2)
			if terminalFirst {
				if _, e := apply(s, terminal); e != nil {
					t.Fatal(e)
				}
				if _, e := apply(s, paid); e == nil {
					t.Fatal("terminal revived")
				}
			} else {
				if _, e := apply(s, paid); e != nil {
					t.Fatal(e)
				}
				s.RecordGeneration(principal(), o.ID, o.ScopeHash, "artifact", true, true)
				revoked, e := apply(s, terminal)
				if e != nil || !revoked.ReconciliationRequired {
					t.Fatal(revoked, e)
				}
			}
			got, e := s.Read(principal(), o.ID)
			if e != nil || got.State != kind {
				t.Fatal(got, e)
			}
			if _, e := s.Download(principal(), o.ID, scope); e == nil {
				t.Fatal("revoked entitlement allowed")
			}
			if _, e := apply(s, event(o, "later-paid", "paid", 3)); e == nil {
				t.Fatal("later paid revived")
			}
			if _, e := apply(s, terminal); e != nil {
				t.Fatal("terminal replay failed", e)
			}
		}
	}
}
