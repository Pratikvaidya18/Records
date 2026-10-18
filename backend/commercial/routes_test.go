package commercial

import (
	"strings"
	"testing"
	"time"
)

func routeFixture(route string) (Scope, Catalog) {
	s, c := fixture()
	s.Routes = route
	s.Advisory = strings.Contains(route, "A")
	s.Resources = nil
	s.Forms = nil
	s.Returns = nil
	s.LocationIDs = nil
	s.UniqueEmploymentIDs = nil
	s.IdentityCountConfirmed = false
	for _, r := range route {
		s.Resources = append(s.Resources, ResourceSpec{ID: "final-" + string(r), Route: string(r)})
	}
	if strings.Contains(route, "B") {
		s.Forms = []string{"fixture-form"}
		s.LocationIDs = []string{"loc"}
		s.IdentityCountConfirmed = true
	}
	if strings.Contains(route, "C") {
		s.Returns = []string{"return-family:registration:2026-10:nil"}
		c.Returns = append([]string(nil), s.Returns...)
	}
	c.Rates = []Rate{{ID: "route-package", Routes: strings.ReplaceAll(route, "A", ""), Model: "package", BaseMinor: 700}}
	if route == "A" {
		c.Rates = nil
	}
	return s, c
}
func TestAllIndependentRoutes(t *testing.T) {
	for _, route := range []string{"A", "B", "C", "AB", "AC", "BC", "ABC"} {
		t.Run(route, func(t *testing.T) {
			scope, c := routeFixture(route)
			s := NewSandboxStore()
			q, e := s.Issue(principal(), scope, c, now, time.Minute)
			if e != nil {
				t.Fatal(e)
			}
			expected := int64(700)
			if route == "A" {
				expected = 0
			}
			if scope.Advisory {
				expected += 250
			}
			if q.Options[0].TotalMinor != expected {
				t.Fatal(q.Options)
			}
			o, e := s.CreateOrder(principal(), q.ID, q.Options[0].RateID, "route-key", scope, now)
			if e != nil {
				t.Fatal(e)
			}
			if len(o.Resources) != len(route) || o.CatalogVersion != c.Version {
				t.Fatal(o)
			}
			for _, r := range o.Resources {
				if r.UnitsConsumed != 0 || r.State != "reserved" {
					t.Fatal(r)
				}
			}
			apply(s, event(o, "payment", "paid", 1))
			for i, r := range o.Resources {
				got, e := s.FinalizeResource(principal(), o.ID, o.ScopeHash, r.ID, "artifact-"+r.ID, "receipt-"+r.ID, "completion-"+r.ID, true)
				if e != nil {
					t.Fatal(e)
				}
				if got.Resources[i].UnitsConsumed != 1 {
					t.Fatal(got)
				}
				if _, e = s.ResourceDownload(principal(), o.ID, scope, r.ID); e != nil {
					t.Fatal(e)
				}
				if i < len(o.Resources)-1 && got.Generation == "ready" {
					t.Fatal("siblings completed implicitly")
				}
				if _, e = s.FinalizeResource(principal(), o.ID, o.ScopeHash, r.ID, "artifact-"+r.ID, "receipt-"+r.ID, "completion-"+r.ID, true); e != nil {
					t.Fatal(e)
				}
			}
			got, _ := s.Read(principal(), o.ID)
			if got.Generation != "ready" || got.Delivered {
				t.Fatal(got)
			}
		})
	}
}
func TestRouteScopeRejectsUnselectedWork(t *testing.T) {
	for _, change := range []func(*Scope){func(s *Scope) { s.Forms = []string{"fake"} }, func(s *Scope) { s.Resources = append(s.Resources, ResourceSpec{"fake", "B"}) }, func(s *Scope) { s.Resources = nil }, func(s *Scope) { s.Advisory = false }} {
		scope, c := routeFixture("A")
		change(&scope)
		if _, e := BuildQuote(scope, c, now, time.Minute); e == nil {
			t.Fatal("invalid route accepted")
		}
	}
}
func TestPartialRouteFailureReleasesAndRecoversWithoutConsumption(t *testing.T) {
	scope, c := routeFixture("AB")
	s := NewSandboxStore()
	q, _ := s.Issue(principal(), scope, c, now, time.Minute)
	o, _ := s.CreateOrder(principal(), q.ID, q.Options[0].RateID, "k", scope, now)
	apply(s, event(o, "paid", "paid", 1))
	if _, e := s.FinalizeResource(principal(), o.ID, o.ScopeHash, "final-B", "b", "b-receipt", "b-key", true); e != nil {
		t.Fatal(e)
	}
	failed, e := s.ReleaseResource(principal(), o.ID, o.ScopeHash, "final-A")
	if e != nil || failed.Resources[0].UnitsConsumed != 0 || failed.Resources[0].State != "released" || failed.Resources[1].UnitsConsumed != 1 {
		t.Fatal(failed, e)
	}
	if _, e = s.ResourceDownload(principal(), o.ID, scope, "final-A"); e == nil {
		t.Fatal("failed A exposed")
	}
	if _, e = s.ResourceDownload(principal(), o.ID, scope, "final-B"); e != nil {
		t.Fatal(e)
	}
	if _, e = s.FinalizeResource(principal(), o.ID, o.ScopeHash, "final-A", "a", "receipt", "key", true); e == nil {
		t.Fatal("released reservation consumed")
	}
	s.ReserveResource(principal(), o.ID, o.ScopeHash, "final-A")
	got, e := s.FinalizeResource(principal(), o.ID, o.ScopeHash, "final-A", "a", "receipt", "key", true)
	if e != nil || got.Generation != "ready" || got.AmountMinor != o.AmountMinor {
		t.Fatal(got, e)
	}
	before := got.Resources[0]
	if _, e = s.FinalizeResource(principal(), o.ID, o.ScopeHash, "final-A", "a-xlsx", "receipt", "second-format", true); e == nil {
		t.Fatal("format rebilled")
	}
	got, _ = s.Read(principal(), o.ID)
	if got.Resources[0] != before {
		t.Fatal("failed mutation changed ledger")
	}
}
func TestNilReturnSkipsHeadcountRates(t *testing.T) {
	scope, c := routeFixture("C")
	c.Rates = append(c.Rates, Rate{ID: "employee", Routes: "C", Model: "per_employee", PerEmployeeMinor: 1})
	q, e := BuildQuote(scope, c, now, time.Minute)
	if e != nil || len(q.Options) != 1 || q.Options[0].RateID != "route-package" {
		t.Fatal(q, e)
	}
}
func TestCurrencyCatalogAndManifestVersionBinding(t *testing.T) {
	scope, c := routeFixture("A")
	s := NewSandboxStore()
	q, _ := s.Issue(principal(), scope, c, now, time.Minute)
	changed := scope
	changed.Currency = "USD"
	if _, e := s.CreateOrder(principal(), q.ID, "assessment", "k", changed, now); e != ErrRequote {
		t.Fatal(e)
	}
	changed = scope
	changed.Resources = []ResourceSpec{{"different", "A"}}
	if _, e := s.CreateOrder(principal(), q.ID, "assessment", "k", changed, now); e != ErrRequote {
		t.Fatal(e)
	}
	c.Version = "new-approved-version"
	newQ, e := s.Issue(principal(), scope, c, now, time.Minute)
	if e != nil || newQ.ID == q.ID {
		t.Fatal(newQ, e)
	}
	o, e := s.CreateOrder(principal(), newQ.ID, "assessment", "k", scope, now)
	if e != nil || o.CatalogVersion != c.Version || o.Currency != scope.Currency {
		t.Fatal(o, e)
	}
}

func TestNoDoubleCheckoutOrOverlappingResourceCharge(t *testing.T) {
	s, scope, o := setup(t)
	again, e := s.CreateOrder(principal(), o.QuoteID, o.RateID, "new-click-key", scope, now)
	if e != nil || again.ID != o.ID || len(s.orders) != 1 {
		t.Fatal(again, e)
	}
	_, c := fixture()
	scope.Routes = "AB"
	scope.Advisory = true
	scope.Resources = append(scope.Resources, ResourceSpec{ID: "assessment", Route: "A"})
	q, e := s.Issue(principal(), scope, c, now, time.Minute)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = s.CreateOrder(principal(), q.ID, q.Options[0].RateID, "upgrade-key", scope, now); e == nil {
		t.Fatal("overlapping purchased resource charged twice")
	}
}
