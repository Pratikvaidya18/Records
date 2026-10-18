package newrulesandbox

import (
	"errors"
	"strings"
	"testing"
	"time"
)

var money = Type{"decimal", "INR"}
var scalar = Type{"decimal", "scalar"}

func val(s string) Value { return Value{Type: money, State: Known, Decimal: s} }
func base() Program {
	return Program{Root: "total", Fields: map[string]Type{"wage": money}, Nodes: map[string]Node{"wage": {Op: "field", Field: "wage", Type: money}, "rate": {Op: "literal", Literal: "2", Type: scalar}, "total": {Op: "mul", Type: money, Args: []string{"wage", "rate"}}}}
}
func TestExactEvaluation(t *testing.T) {
	p := base()
	v, e := p.Evaluate(Input{Values: map[string]Value{"wage": val("12.34")}})
	if e != nil || v.Decimal != "24.680000" {
		t.Fatalf("%+v %v", v, e)
	}
	v, e = p.Evaluate(Input{})
	if e != nil || v.State != Missing {
		t.Fatal(v, e)
	}
	v, e = p.Evaluate(Input{Values: map[string]Value{"wage": {Type: money, State: Unknown}}})
	if e != nil || v.State != Unknown {
		t.Fatal(v, e)
	}
}
func TestBoundedArithmetic(t *testing.T) {
	for _, tc := range []struct{ op, a, b, err string }{{"div", "1", "0", "division by zero"}, {"div", "1", "3", "rounding"}, {"sub", "1", "2", "negative"}, {"mul", "999999999999.999999", "2", "overflow"}} {
		t.Run(tc.op+tc.b, func(t *testing.T) {
			p := Program{Root: "r", Nodes: map[string]Node{"a": {Op: "literal", Type: scalar, Literal: tc.a}, "b": {Op: "literal", Type: scalar, Literal: tc.b}, "r": {Op: tc.op, Type: scalar, Args: []string{"a", "b"}}}}
			_, e := p.Evaluate(Input{})
			if e == nil || !strings.Contains(e.Error(), tc.err) {
				t.Fatal(e)
			}
		})
	}
}
func TestASTRejections(t *testing.T) {
	for _, kind := range []string{"cycle", "unknown", "unit", "depth", "rows", "undeclared", "payload"} {
		t.Run(kind, func(t *testing.T) {
			p := base()
			in := Input{}
			switch kind {
			case "cycle":
				p.Nodes["rate"] = Node{Op: "mul", Type: scalar, Args: []string{"rate", "rate"}}
			case "unknown":
				n := p.Nodes["total"]
				n.Op = "eval"
				p.Nodes["total"] = n
			case "unit":
				n := p.Nodes["rate"]
				n.Type = Type{"decimal", "USD"}
				p.Nodes["rate"] = n
			case "depth":
				for i := 0; i < MaxNodes+1; i++ {
					p.Nodes[strings.Repeat("x", i+1)] = Node{Op: "literal", Type: scalar, Literal: "1"}
				}
			case "rows":
				in.Rows = make([]map[string]Value, MaxRows+1)
			case "undeclared":
				in.Values = map[string]Value{"secret": val("1")}
			case "payload":
				in.Values = map[string]Value{"wage": {Type: money, State: Unknown, Decimal: "1"}}
			}
			if _, e := p.Evaluate(in); e == nil {
				t.Fatal("accepted")
			}
		})
	}
}
func TestAggregationAndComparison(t *testing.T) {
	p := Program{Root: "sum", Fields: map[string]Type{"wage": money}, Nodes: map[string]Node{"sum": {Op: "sum", Type: money, Field: "wage"}}}
	in := Input{Rows: []map[string]Value{{"wage": val("1.11")}, {"wage": val("2.22")}}}
	v, e := p.Evaluate(in)
	if e != nil || v.Decimal != "3.330000" {
		t.Fatal(v, e)
	}
	in.Rows = append(in.Rows, map[string]Value{})
	v, e = p.Evaluate(in)
	if e != nil || v.State != Missing {
		t.Fatal(v, e)
	}
	p.Nodes["limit"] = Node{Op: "literal", Type: money, Literal: "4"}
	p.Nodes["ok"] = Node{Op: "lt", Type: Type{"bool", ""}, Args: []string{"sum", "limit"}}
	p.Root = "ok"
	v, e = p.Evaluate(Input{Rows: in.Rows[:2]})
	if e != nil || !v.Bool {
		t.Fatal(v, e)
	}
}

type testGate struct {
	denied        bool
	sourceDenied  bool
	catalogDenied bool
}

func (g *testGate) Authorize(actor, action string, s Scope) error {
	if g.denied {
		return errors.New("revoked")
	}
	return nil
}
func (g *testGate) QualifiedSources(c Candidate, at time.Time) error {
	if g.sourceDenied {
		return errors.New("source unqualified")
	}
	return nil
}
func (g *testGate) CatalogAdmissible(c Candidate, at time.Time) error {
	if g.catalogDenied {
		return errors.New("catalog conflict")
	}
	return nil
}
func candidate() Candidate {
	return Candidate{ID: "synthetic-example", Version: "1", Author: "author", Reason: "test only", Scope: Scope{Catalog: "CLIENT", Client: "c1"}, EffectiveFrom: "2020-01-01", EffectiveThrough: "2020-12-31", DateBasis: "work", Dependencies: []Dependency{{ID: "synthetic-source", Version: "1", Hash: strings.Repeat("a", 64)}}, Program: base()}
}
func fixtures() []Fixture {
	out := []Fixture{}
	for i, cat := range []string{"positive", "negative", "boundary-date", "missing-data", "conflict", "security", "regression"} {
		f := Fixture{ID: cat, Category: cat, Synthetic: true, PeriodFrom: "2020-01-01", PeriodThrough: "2020-12-31", BasisDate: "2020-06-01", Input: Input{Values: map[string]Value{"wage": val("1")}}, Expected: val("2.000000")}
		switch i {
		case 0:
			f.Boundary = "start"
			f.BasisDate = "2020-01-01"
		case 1:
			f.Boundary = "before"
			f.BasisDate = "2019-12-31"
			f.ExpectedError = "outside effective interval"
		case 2:
			f.Boundary = "end"
			f.BasisDate = "2020-12-31"
		case 3:
			f.Input = Input{}
			f.Expected = Value{Type: money, State: Missing}
		case 4:
			f.Boundary = "after"
			f.BasisDate = "2021-01-01"
			f.ExpectedError = "outside effective interval"
		case 5:
			f.Input.Values["undeclared"] = val("1")
			f.ExpectedError = "undeclared field undeclared"
		}
		out = append(out, f)
	}
	return out
}
func TestWorkflowAndHistoricalIntegrity(t *testing.T) {
	g := &testGate{}
	s := New(g)
	c := candidate()
	h, e := s.Create(c)
	if e != nil {
		t.Fatal(e)
	}
	c.Program.Nodes["rate"] = Node{Op: "literal", Type: scalar, Literal: "3"}
	if _, e = s.Create(c); e == nil {
		t.Fatal("version overwritten")
	}
	r, e := s.Test(h, fixtures())
	if e != nil || !r.Passed {
		t.Fatal(r, e)
	}
	if e = s.Approve(h, r.ManifestDigest, "author"); e == nil {
		t.Fatal("self review")
	}
	if e = s.Approve(h, r.ManifestDigest, "reviewer"); e != nil {
		t.Fatal(e)
	}
	g.sourceDenied = true
	if _, e = s.Publish(h, r.ManifestDigest, "publisher", time.Now()); e == nil {
		t.Fatal("unqualified source")
	}
	g.sourceDenied = false
	g.catalogDenied = true
	if _, e = s.Publish(h, r.ManifestDigest, "publisher", time.Now()); e == nil {
		t.Fatal("catalog conflict")
	}
	g.catalogDenied = false
	g.denied = true
	if _, e = s.Publish(h, r.ManifestDigest, "publisher", time.Now()); e == nil {
		t.Fatal("revoked authority")
	}
	g.denied = false
	release, e := s.Publish(h, r.ManifestDigest, "publisher", time.Now())
	if e != nil || !release.SyntheticOnly {
		t.Fatal(release, e)
	}
	f := fixtures()
	f[0].Expected = val("999")
	r, e = s.Test(h, f)
	if e != nil || r.Passed {
		t.Fatal(r, e)
	}
	if _, e = s.Publish(h, r.ManifestDigest, "publisher", time.Now()); e == nil {
		t.Fatal("stale approval")
	}
	historic, ok := s.HistoricalRelease(h)
	if !ok || historic != release {
		t.Fatal("history changed")
	}
}
func TestMissingGatesAndTemporal(t *testing.T) {
	if _, e := New(nil).Create(candidate()); e == nil {
		t.Fatal("nil gate")
	}
	g := &testGate{}
	s := New(g)
	h, _ := s.Create(candidate())
	f := fixtures()
	f[0].Synthetic = false
	if _, e := s.Test(h, f); e == nil {
		t.Fatal("real data admitted")
	}
	f = fixtures()
	f[0].BasisDate = "2020-02-01"
	if _, e := s.Test(h, f); e == nil {
		t.Fatal("false boundary")
	}
	f = fixtures()
	f[6].PeriodFrom = "2019-12-01"
	f[6].ExpectedError = "period requires qualified transition"
	r, e := s.Test(h, f)
	if e != nil || !r.Passed {
		t.Fatal(r, e)
	}
	f = fixtures()[:6]
	if _, e := s.Test(h, f); e == nil {
		t.Fatal("missing regression")
	}
}

func TestScopeDependencyAndRetestInvalidation(t *testing.T) {
	g := &testGate{}
	s := New(g)
	c := candidate()
	c.Scope = Scope{Catalog: "SHARED", Client: "private"}
	if _, e := s.Create(c); e == nil {
		t.Fatal("shared client leakage")
	}
	c.Scope = Scope{Catalog: "SHARED"}
	h, e := s.Create(c)
	if e != nil {
		t.Fatal(e)
	}
	r, e := s.Test(h, fixtures())
	if e != nil || !r.Passed {
		t.Fatal(r, e)
	}
	if e = s.Approve(h, r.ManifestDigest, "reviewer"); e != nil {
		t.Fatal(e)
	}
	if _, e = s.Publish(h, r.ManifestDigest, "publisher", time.Date(2001, 1, 1, 0, 0, 0, 0, time.UTC)); e == nil {
		t.Fatal("backdated qualification")
	}
	f := fixtures()
	f[0].Synthetic = false
	if _, e = s.Test(h, f); e == nil {
		t.Fatal("real fixture accepted")
	}
	if _, e = s.Publish(h, r.ManifestDigest, "publisher", time.Now()); e == nil {
		t.Fatal("malformed retest preserved approval")
	}
	c.Version = "2"
	c.Dependencies[0].Hash = strings.Repeat("b", 64)
	h2, e := s.Create(c)
	if e != nil || h2 == h {
		t.Fatal(h2, e)
	}
	if e = s.Approve(h2, r.ManifestDigest, "reviewer"); e == nil {
		t.Fatal("dependency reused approval")
	}
}
