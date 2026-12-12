package integration

import (
	"reflect"
	"testing"
	"testing/quick"
)

func TestIndependentQAHistoryIsolation(t *testing.T) {
	e, c := fixture()
	a, x := Apply(State{}, e, c)
	if x != nil {
		t.Fatal(x)
	}
	e.Pages[0].Records[0].Values["gross_wages"] = "input mutation"
	if a.State.History[0].Record.Values["gross_wages"] != "1000" {
		t.Fatal("input alias")
	}
	sr := a.State.Records["payroll\x00pay-1"]
	sr.Record.Values["gross_wages"] = "working record mutation"
	if a.State.History[0].Record.Values["gross_wages"] != "1000" {
		t.Fatal("current record mutation rewrites audit history")
	}
}
func TestIndependentQALateFailureAtomicity(t *testing.T) {
	e, c := fixture()
	a, _ := Apply(State{}, e, c)
	before := clone(a.State)
	e.SourceRevision = 2
	e.EventID = "e2"
	e.IdempotencyKey = "k2"
	e.Pages[0].Records[0].Revision = 2
	e.Pages[0].Records[0].Values["gross_wages"] = "2000"
	bad := e.Pages[0].Records[0]
	bad.ExternalID = "bad"
	bad.EmployeeExternalID = "unknown"
	e.Pages[0].Records = append(e.Pages[0].Records, bad)
	_, x := Apply(a.State, e, c)
	expectCode(t, x, "UNKNOWN_EMPLOYEE")
	if !reflect.DeepEqual(before, a.State) {
		t.Fatal("late failure partially committed")
	}
}
func TestIndependentQAPaginationAdversaries(t *testing.T) {
	cases := [][]Page{{{Cursor: "unexpected"}}, {{NextCursor: "x"}, {Cursor: "y"}}, {{NextCursor: "x"}, {Cursor: "x", NextCursor: "x"}, {Cursor: "x"}}, {{}, {Cursor: ""}}, {{NextCursor: "unfetched"}}}
	for _, pages := range cases {
		e, c := fixture()
		e.Pages = pages
		_, x := Apply(State{}, e, c)
		expectCode(t, x, "PARTIAL_SNAPSHOT")
	}
}
func TestIndependentQACrossStreamAndTombstoneGuard(t *testing.T) {
	e, c := fixture()
	a, _ := Apply(State{}, e, c)
	for _, change := range []func(*Envelope, *CallerScope){func(e *Envelope, c *CallerScope) { e.Scope.ClientID = "b"; c.Scope = e.Scope }, func(e *Envelope, c *CallerScope) { e.Scope.EntityID = "b"; c.Scope = e.Scope }, func(e *Envelope, c *CallerScope) { e.Scope.EstablishmentID = "b"; c.Scope = e.Scope }, func(e *Envelope, c *CallerScope) { e.ConnectorID = "b"; c.ConnectorID = "b" }} {
		e, c := fixture()
		change(&e, &c)
		_, x := Apply(a.State, e, c)
		expectCode(t, x, "SCOPE_MISMATCH")
	}
	e.SourceRevision = 2
	e.EventID = "e2"
	e.IdempotencyKey = "k2"
	e.Pages[0].Records[0].Revision = 2
	e.Pages[0].Records[0].Deleted = true
	_, x := Apply(a.State, e, c)
	expectCode(t, x, "INVALID_TOMBSTONE")
}
func TestIndependentQARepeatedEmptyDeltaProperty(t *testing.T) {
	f := func(n uint8) bool {
		e, c := fixture()
		a, x := Apply(State{}, e, c)
		if x != nil {
			return false
		}
		e.Mode = "delta"
		e.Pages = []Page{{}}
		e.SourceRevision = int64(n) + 2
		e.EventID = "e2"
		e.IdempotencyKey = "k2"
		b, x := Apply(a.State, e, c)
		if x != nil {
			return false
		}
		d, x := Apply(b.State, e, c)
		return x == nil && d.Duplicate && len(b.State.History) == 1 && len(b.Tables) == 1 && len(b.Tables[0].Rows) == 1 && reflect.DeepEqual(b.State, d.State)
	}
	if x := quick.Check(f, &quick.Config{MaxCount: 1000}); x != nil {
		t.Fatal(x)
	}
}

func TestIndependentQATableStateAndDuplicateIsolation(t *testing.T) {
	e, c := fixture()
	a, x := Apply(State{}, e, c)
	if x != nil {
		t.Fatal(x)
	}
	a.Tables[0].Rows[0].Values["gross_wages"] = "table mutation"
	if a.State.Records["payroll\x00pay-1"].Record.Values["gross_wages"] != "1000" {
		t.Fatal("table aliases state")
	}
	b, x := Apply(a.State, e, c)
	if x != nil || !b.Duplicate {
		t.Fatal(x)
	}
	b.State.Records["payroll\x00pay-1"].Record.Values["gross_wages"] = "duplicate mutation"
	if a.State.Records["payroll\x00pay-1"].Record.Values["gross_wages"] != "1000" {
		t.Fatal("duplicate result aliases prior")
	}
}
