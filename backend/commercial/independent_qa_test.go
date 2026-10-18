package commercial

import (
	"fmt"
	"math"
	"sync"
	"testing"
	"testing/quick"
	"time"
)

func TestIndependentQAConcurrentIdempotency(t *testing.T) {
	s, scope, original := setup(t)
	var wg sync.WaitGroup
	for i := 0; i < 64; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			o, e := s.CreateOrder(principal(), original.QuoteID, original.RateID, "key", scope, now)
			if e != nil || o.ID != original.ID {
				t.Errorf("order divergence: %v", e)
			}
			_, e = apply(s, event(original, "same-payment", "paid", 1))
			if e != nil {
				t.Error(e)
			}
			_, e = s.Read(principal(), original.ID)
			if e != nil {
				t.Error(e)
			}
		}()
	}
	wg.Wait()
	if len(s.orders) != 1 || len(s.events) != 1 {
		t.Fatal("duplicate order/payment")
	}
}
func TestIndependentQARefundOrdering(t *testing.T) {
	for _, reverse := range []bool{false, true} {
		s, scope, o := setup(t)
		paid, refund := event(o, "p", "paid", 1), event(o, "r", "refunded", 2)
		if reverse {
			apply(s, refund)
			apply(s, paid)
		} else {
			apply(s, paid)
			s.RecordGeneration(principal(), o.ID, o.ScopeHash, "artifact", true, true)
			apply(s, refund)
		}
		got, _ := s.Read(principal(), o.ID)
		if got.State != "refunded" {
			t.Fatal(got)
		}
		if _, e := s.Download(principal(), o.ID, scope); e == nil {
			t.Fatal("refund downloads")
		}
		if _, e := s.RecordGeneration(principal(), o.ID, o.ScopeHash, "artifact", true, true); e == nil {
			t.Fatal("refund generates")
		}
		if e := s.MarkDelivered(principal(), o.ID, "artifact"); e == nil {
			t.Fatal("refund delivered")
		}
	}
}
func TestIndependentQAScopeAndCopyBoundaries(t *testing.T) {
	s, scope, o := setup(t)
	for _, p := range []Principal{{"tenant", "other"}, {"other", "org"}, {"", "org"}} {
		if _, e := s.Read(p, o.ID); e == nil {
			t.Fatal("cross-scope read")
		}
		if _, e := s.CreateOrder(p, o.QuoteID, o.RateID, "x", scope, now); e == nil {
			t.Fatal("cross-scope order")
		}
	}
	o.Scope.LocationIDs[0] = "mutated"
	copy, _ := s.Read(principal(), o.ID)
	if copy.Scope.LocationIDs[0] == "mutated" {
		t.Fatal("order slice alias")
	}
	apply(s, event(copy, "p", "paid", 1))
	s.RecordGeneration(principal(), o.ID, o.ScopeHash, "a", true, true)
	corrected, e := s.CorrectArtifact(principal(), o.ID, o.ScopeHash, "a", "b", true)
	if e != nil {
		t.Fatal(e)
	}
	corrected.ArtifactLineage[0] = "changed"
	copy, _ = s.Read(principal(), o.ID)
	if copy.ArtifactLineage[0] != "a" {
		t.Fatal("lineage alias")
	}
	mutations := []func(*Scope){func(x *Scope) { x.Forms = []string{"other"} }, func(x *Scope) { x.Returns = []string{"other"} }, func(x *Scope) { x.TermsVersion = "other" }, func(x *Scope) { x.CoverageVersion = "other" }, func(x *Scope) { x.Advisory = true }, func(x *Scope) { x.UniqueEmploymentIDs = []string{"other"} }, func(x *Scope) { x.ReportPeriod = "2026-11" }}
	for _, f := range mutations {
		x := clone(scope)
		f(&x)
		if _, e := s.Download(principal(), o.ID, x); e == nil {
			t.Fatal("scope expansion")
		}
	}
}
func TestIndependentQAMoneyProperties(t *testing.T) {
	f := func(base, location, employee uint32) bool {
		scope, c := fixture()
		c.Rates = []Rate{{Routes: "B", ID: "h", Model: "hybrid", BaseMinor: int64(base), PerLocationMinor: int64(location), PerEmployeeMinor: int64(employee)}}
		q, e := BuildQuote(scope, c, now, time.Minute)
		return e == nil && q.Options[0].TotalMinor == int64(base)+2*int64(location)+2*int64(employee)
	}
	if e := quick.Check(f, &quick.Config{MaxCount: 5000}); e != nil {
		t.Fatal(e)
	}
	for i, r := range []Rate{{Routes: "B", ID: "x", Model: "hybrid", BaseMinor: math.MaxInt64, PerLocationMinor: 1}, {Routes: "B", ID: "x", Model: "per_employee", PerEmployeeMinor: math.MaxInt64}, {Routes: "B", ID: "x", Model: "package", BaseMinor: -1}} {
		t.Run(fmt.Sprint(i), func(t *testing.T) {
			scope, c := fixture()
			c.Rates = []Rate{r}
			if _, e := BuildQuote(scope, c, now, time.Minute); e == nil {
				t.Fatal("overflow/negative accepted")
			}
		})
	}
}
func TestIndependentQACatalogApprovalTermsAndExpiry(t *testing.T) {
	for _, f := range []func(*Catalog){func(c *Catalog) { c.TermsVersion = "wrong" }, func(c *Catalog) { c.OwnerApproved = false }, func(c *Catalog) { c.ValidFrom = now.Add(time.Second) }, func(c *Catalog) { c.ValidUntil = now }, func(c *Catalog) { c.Currency = "USD" }} {
		scope, c := fixture()
		f(&c)
		if _, e := BuildQuote(scope, c, now, time.Hour); e == nil {
			t.Fatal("unapproved/invalid catalog")
		}
	}
	scope, c := fixture()
	c.ValidUntil = now.Add(time.Second)
	q, e := BuildQuote(scope, c, now, time.Hour)
	if e != nil || !q.ExpiresAt.Equal(c.ValidUntil) {
		t.Fatal("catalog expiry unclamped")
	}
}

func TestIndependentQAContradictoryTerminalRevokesReadyArtifact(t *testing.T) {
	for _, kind := range []string{"refunded", "cancelled"} {
		s, scope, o := setup(t)
		if _, e := apply(s, event(o, "later-paid", "paid", 2)); e != nil {
			t.Fatal(e)
		}
		if _, e := s.RecordGeneration(principal(), o.ID, o.ScopeHash, "artifact", true, true); e != nil {
			t.Fatal(e)
		}
		terminal, e := apply(s, event(o, "older-terminal", kind, 1))
		if e != nil || !terminal.ReconciliationRequired {
			t.Fatal(terminal, e)
		}
		if _, e := s.Download(principal(), o.ID, scope); e == nil {
			t.Fatal("older terminal did not revoke artifact")
		}
		if _, e := apply(s, event(o, "newer-paid", "paid", 3)); e == nil {
			t.Fatal("terminal reactivation")
		}
		if e := s.MarkDelivered(principal(), o.ID, "artifact"); e == nil {
			t.Fatal("terminal delivery")
		}
	}
}
