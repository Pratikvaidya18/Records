// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package library

import "testing"

func TestSafeOperationsGrammar(t *testing.T) {
	for _, ok := range []string{"op.sum:earn.basic,earn.da", "op.diff:calc.total_earnings,calc.total_deductions", "op.product:month.rate_of_wages,month.days_worked", "op.count:att=P", "op.sum:earn.basic,earn.da,earn.hra,earn.special,earn.conveyance,earn.ot_wages"} {
		if !ValidBinding(ok) {
			t.Fatalf("rejected %s", ok)
		}
	}
	for _, bad := range []string{"op.sum:earn.basic", "op.sum:earn.basic+earn.da", "op.sum:emp.name,earn.da", "op.eval:1", "op.count:att=Z", "op.count:earn.basic", "op.sum:op.sum:earn.basic,earn.da,earn.hra",
		"op.sum:earn.basic,earn.da,earn.hra,earn.special,earn.conveyance,earn.ot_wages,earn.bonus", "op.diff:earn.basic,earn.da,earn.hra", "op.", "op.sum:", "op.sum:earn.basic,,earn.da"} {
		if ValidBinding(bad) {
			t.Fatalf("accepted %s", bad)
		}
	}
	if !MoneyOp("op.sum:earn.basic,earn.da") || MoneyOp("op.product:month.rate_of_wages,month.days_worked") || MoneyOp("op.count:att=P") {
		t.Fatal("money classification")
	}
}

func TestFieldsCoverGrammarAndCloneIsIndependent(t *testing.T) {
	fs := Fields()
	if len(fs) < 200 {
		t.Fatalf("only %d fields", len(fs))
	}
	c, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	n := c.Len()
	cl := c.Clone()
	e := c.All()[0]
	e.ID = "rb-test-entry"
	if err := cl.Merge(append(cl.All()[:0:0], e)); err != nil {
		t.Fatal(err)
	}
	if c.Len() != n || cl.Len() != n+1 {
		t.Fatalf("clone not independent: %d %d", c.Len(), cl.Len())
	}
	if _, ok := c.Get("rb-test-entry"); ok {
		t.Fatal("original mutated")
	}
}

func TestOverrideReplacesOnAClone(t *testing.T) {
	c, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	orig := c.All()[0]
	cl := c.Clone()
	e := orig
	e.Title = "Replaced title"
	if err := cl.Override(append(cl.All()[:0:0], e)); err != nil {
		t.Fatal(err)
	}
	if got, _ := cl.Get(orig.ID); got.Title != "Replaced title" || cl.Len() != c.Len() {
		t.Fatalf("override: %q %d", got.Title, cl.Len())
	}
	if got, _ := c.Get(orig.ID); got.Title != orig.Title {
		t.Fatal("original catalogue changed")
	}
}
