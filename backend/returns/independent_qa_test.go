package returns

import (
	"math"
	"math/rand"
	"sync"
	"testing"
)

func TestIndependentQAExactMinorUnitsProperty(t *testing.T) {
	rng := rand.New(rand.NewSource(17))
	for n := 0; n < 100; n++ {
		r, _ := fixture()
		var sum int64
		for i := range r.Sources {
			v := rng.Int63n(1<<55) - (1 << 54)
			r.Sources[i].Facts[0].MinorUnits["paid_wages"] = num(v)
			sum += v
		}
		p, e := Assemble(r, seal(&r))
		if e != nil || p.Groups[0].Totals["paid_wages_minor"] != sum {
			t.Fatalf("exact signed sum %d: %v", n, e)
		}
	}
	for _, v := range []int64{math.MinInt64, math.MaxInt64} {
		r, _ := fixture()
		for i := range r.Sources {
			r.Sources[i].Facts[0].MinorUnits["paid_wages"] = num(0)
		}
		r.Sources[0].Facts[0].MinorUnits["paid_wages"] = num(v)
		p, e := Assemble(r, seal(&r))
		if e != nil || p.Groups[0].Totals["paid_wages_minor"] != v || *p.Request.Sources[0].Facts[0].MinorUnits["paid_wages"] != v {
			t.Fatal("int64 boundary lost", e)
		}
	}
}
func TestIndependentQAConcurrentVersionsAndAliasing(t *testing.T) {
	r, current := fixture()
	s := NewStore()
	var wg sync.WaitGroup
	ch := make(chan Package, 32)
	errch := make(chan error, 32)
	for i := 0; i < 32; i++ {
		wg.Add(1)
		go func() { defer wg.Done(); p, e := s.Prepare(r, current); ch <- p; errch <- e }()
	}
	wg.Wait()
	close(ch)
	close(errch)
	for e := range errch {
		if e != nil {
			t.Fatal(e)
		}
	}
	for p := range ch {
		if p.Version != 1 {
			t.Fatal("duplicate immutable version")
		}
	}
	p, e := s.Prepare(r, current)
	if e != nil {
		t.Fatal(e)
	}
	*r.Sources[0].Facts[0].MinorUnits["paid_wages"] = 999
	p.Groups[0].Totals["paid_wages_minor"] = 0
	p.Request.Definition.RequiredPeriods[0].Start = "tampered"
	p.Request.Extras["preparer_note"] = "tampered"
	saved, e := s.Get(p.Request.Scope, p.ID, 1)
	if e != nil || saved.Groups[0].Totals["paid_wages_minor"] != 1212 || *saved.Request.Sources[0].Facts[0].MinorUnits["paid_wages"] != 101 || saved.Request.Extras["preparer_note"] == "tampered" {
		t.Fatal("alias mutation", e)
	}
	if _, e = s.Prepare(r, current); e == nil {
		t.Fatal("tampered source admitted")
	}
	r.Sources[0].Revision = "2"
	p2, e := s.Prepare(r, seal(&r))
	if e != nil || p2.Version != 2 || p2.PreviousHash != saved.Hash {
		t.Fatal("failed preparation consumed version", e)
	}
}
func TestIndependentQAPublicationCannotBeClaimed(t *testing.T) {
	r, m := fixture()
	p, e := Assemble(r, m)
	if e != nil {
		t.Fatal(e)
	}
	p.StatutoryPublicationAllowed = true
	p.PreparationStatus = "qualified"
	p.Request.Definition.Qualification = "qualified"
	if PublishStatutory(p) == nil {
		t.Fatal("owner flag bypassed publication gate")
	}
}
func TestIndependentQANilCoverageCurrencyAndDuplicates(t *testing.T) {
	for _, kind := range []string{"currency", "missing-evidence", "duplicate-employee", "period-gap", "negative-overflow"} {
		t.Run(kind, func(t *testing.T) {
			r, _ := fixture()
			switch kind {
			case "currency":
				r.Sources[0].Currency = "USD"
			case "missing-evidence":
				r.Sources[0].Facts = nil
				r.Sources[0].NilDeclaration = "nil"
			case "duplicate-employee":
				f := r.Sources[0].Facts[0]
				f.Contractor = "other"
				r.Sources[0].Facts = append(r.Sources[0].Facts, f)
			case "period-gap":
				r.Definition.RequiredPeriods[1].Start = "2025-02-02"
			case "negative-overflow":
				r.Sources[0].Facts[0].MinorUnits["paid_wages"] = num(math.MinInt64)
				r.Sources[1].Facts[0].MinorUnits["paid_wages"] = num(-1)
			}
			if _, e := Assemble(r, seal(&r)); e == nil {
				t.Fatal("bad input admitted")
			}
		})
	}
}
func TestIndependentQANoImplicitHeadcountAggregate(t *testing.T) {
	r, _ := fixture()
	for i := range r.Sources {
		r.Sources[i].Facts[0].MinorUnits["monthly_headcount"] = num(100)
	}
	p, e := Assemble(r, seal(&r))
	if e != nil {
		t.Fatal(e)
	}
	if len(p.Groups[0].Totals) != 1 {
		t.Fatal("unrequested headcount aggregation")
	}
	r.Definition.Aggregates = append(r.Definition.Aggregates, Aggregate{"headcount", "sum", "monthly_headcount"})
	if _, e = Assemble(r, seal(&r)); e == nil {
		t.Fatal("unsupported headcount operation accepted")
	}
}
