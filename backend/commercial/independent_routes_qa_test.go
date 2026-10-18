package commercial

import (
	"fmt"
	"sync"
	"testing"
	"time"
)

func qaRouteOrder(t *testing.T, route string) (*Store, Scope, Order) {
	t.Helper()
	scope, c := routeFixture(route)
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
func TestIndependentQAStandaloneAndCombinationRoutes(t *testing.T) {
	for _, route := range []string{"A", "B", "C", "AB", "AC", "BC", "ABC"} {
		t.Run(route, func(t *testing.T) {
			s, scope, o := qaRouteOrder(t, route)
			if route == "A" && (len(scope.Forms) != 0 || len(scope.Returns) != 0 || len(scope.UniqueEmploymentIDs) != 0 || o.AmountMinor != 250) {
				t.Fatal("A depends on B/C")
			}
			if route == "C" && (len(scope.UniqueEmploymentIDs) != 0 || scope.IdentityCountConfirmed || o.AmountMinor != 700) {
				t.Fatal("nil C population dependency")
			}
			for _, r := range o.Resources {
				if r.UnitsConsumed != 0 {
					t.Fatal("reservation consumed")
				}
				if _, e := s.FinalizeResource(principal(), o.ID, o.ScopeHash, r.ID, "a", "receipt", "key", true); e == nil {
					t.Fatal("unpaid finalization")
				}
			}
			apply(s, event(o, "paid", "paid", 1))
			for _, r := range o.Resources {
				for _, args := range []struct {
					hash, receipt, key string
					qualified          bool
				}{{"a", "receipt", "key", false}, {"", "receipt", "key", true}, {"a", "", "key", true}, {"a", "receipt", "", true}} {
					if _, e := s.FinalizeResource(principal(), o.ID, o.ScopeHash, r.ID, args.hash, args.receipt, args.key, args.qualified); e == nil {
						t.Fatal("invalid acceptance")
					}
				}
				if _, e := s.FinalizeResource(Principal{"other", "org"}, o.ID, o.ScopeHash, r.ID, "a", "r", "k", true); e == nil {
					t.Fatal("cross tenant")
				}
				if _, e := s.ResourceDownload(principal(), o.ID, scope, r.ID); e == nil {
					t.Fatal("preview/unfulfilled resource exposed")
				}
				got, e := s.FinalizeResource(principal(), o.ID, o.ScopeHash, r.ID, "a-"+r.ID, "r-"+r.ID, "k-"+r.ID, true)
				if e != nil {
					t.Fatal(e)
				}
				got.Resources[0].UnitsConsumed = 999
				copy, _ := s.Read(principal(), o.ID)
				if copy.Resources[0].UnitsConsumed == 999 {
					t.Fatal("returned resource alias")
				}
			}
			done, _ := s.Read(principal(), o.ID)
			var units int64
			for _, r := range done.Resources {
				units += r.UnitsConsumed
			}
			if units != int64(len(route)) {
				t.Fatal("wrong final unit count")
			}
			apply(s, event(o, "refund", "refunded", 2))
			for _, r := range done.Resources {
				if _, e := s.ResourceDownload(principal(), o.ID, scope, r.ID); e == nil {
					t.Fatal("refunded resource exposed")
				}
			}
		})
	}
}
func TestIndependentQAConcurrentResourceFinalizationAndCheckout(t *testing.T) {
	s, scope, o := qaRouteOrder(t, "ABC")
	apply(s, event(o, "paid", "paid", 1))
	var wg sync.WaitGroup
	for n := 0; n < 40; n++ {
		wg.Add(1)
		go func(n int) {
			defer wg.Done()
			got, e := s.CreateOrder(principal(), o.QuoteID, o.RateID, fmt.Sprint("retry", n), scope, now)
			if e != nil || got.ID != o.ID {
				t.Errorf("duplicate checkout: %v", e)
			}
			for _, r := range o.Resources {
				if _, e := s.FinalizeResource(principal(), o.ID, o.ScopeHash, r.ID, "a-"+r.ID, "r-"+r.ID, "k-"+r.ID, true); e != nil {
					t.Error(e)
				}
			}
		}(n)
	}
	wg.Wait()
	got, _ := s.Read(principal(), o.ID)
	if len(s.orders) != 1 {
		t.Fatal("duplicate orders")
	}
	for _, r := range got.Resources {
		if r.UnitsConsumed != 1 {
			t.Fatal("duplicate use")
		}
	}
}
func TestIndependentQAPartialSettlementPreservesPaidAmountAndReleasesOnRefund(t *testing.T) {
	s, scope, o := qaRouteOrder(t, "ABC")
	apply(s, event(o, "paid", "paid", 1))
	s.FinalizeResource(principal(), o.ID, o.ScopeHash, "final-B", "b", "r", "k", true)
	s.ReleaseResource(principal(), o.ID, o.ScopeHash, "final-A")
	got, _ := s.Read(principal(), o.ID)
	if got.AmountMinor != o.AmountMinor || got.Resources[0].UnitsConsumed != 0 || got.Resources[1].UnitsConsumed != 1 || got.Resources[2].UnitsConsumed != 0 {
		t.Fatal("partial accounting")
	}
	if _, e := s.Download(principal(), o.ID, scope); e == nil {
		t.Fatal("aggregate partial download")
	}
	if _, e := s.ResourceDownload(principal(), o.ID, scope, "final-B"); e != nil {
		t.Fatal(e)
	}
	refunded, e := apply(s, event(o, "refund", "refunded", 2))
	if e != nil {
		t.Fatal(e)
	}
	for _, r := range refunded.Resources {
		if r.State == "reserved" {
			t.Fatal("refund retains reservation")
		}
	}
	if _, e := s.ReserveResource(principal(), o.ID, o.ScopeHash, "final-A"); e == nil {
		t.Fatal("refunded retry")
	}
}
