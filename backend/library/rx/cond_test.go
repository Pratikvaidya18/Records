// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package rx

import (
	"errors"
	"testing"
)

func TestConditions(t *testing.T) {
	refs := map[string]Type{"net": TNumber}
	vals := map[string]Value{"net": mustNum("9000")}
	cases := []struct {
		c     Condition
		want  bool
		blank bool
	}{
		{Condition{Kind: ShowIf, Expr: `loc.state = "Karnataka"`}, true, false},
		{Condition{Kind: ShowIf, Expr: `loc.state in ["Maharashtra", "Gujarat"]`}, false, false},
		{Condition{Kind: AppliesIf, Expr: `loc.headcount >= 10`}, true, false},
		{Condition{Kind: AppliesIf, Expr: `loc.city = "Pune"`}, true, true}, // loc.city missing → printed
		{Condition{Kind: IncludeIf, Expr: `earn.basic > 0 and =net < 10000`}, true, false},
		{Condition{Kind: IncludeIf, Expr: `earn.hra > 0`}, true, true}, // blank → included
		{Condition{Kind: FormatIf, Style: "warn", Expr: `=net < 10000`}, true, false},
		{Condition{Kind: FormatIf, Style: "bold", Expr: `earn.hra > 0`}, false, true}, // blank → no format
		{Condition{Kind: FormatIf, Style: "shade", Expr: `count_att("A") > 1`}, true, false},
	}
	for _, c := range cases {
		k, err := CompileCondition(c.c, Target{}, refs)
		if err != nil {
			t.Fatalf("%v: %v", c.c, err)
		}
		got, fs := k.Decide(env, vals)
		blank := len(fs) > 0 && fs[len(fs)-1].Code == FindCondBlank
		if got != c.want || blank != c.blank {
			t.Errorf("%v: got %v blank=%v (%v)", c.c, got, blank, fs)
		}
	}
	bad := []struct {
		c    Condition
		t    Target
		code string
		pos  Pos
	}{
		{Condition{Kind: ShowIf, Expr: `loc.state = "Karnataka"`}, Target{Prescribed: true}, ErrPrescribed, 1},
		{Condition{Kind: ShowIf, Expr: `earn.basic > 0`}, Target{}, ErrContext, 1},
		{Condition{Kind: AppliesIf, Expr: `=net > 0`}, Target{}, ErrContext, 1},
		{Condition{Kind: ShowIf, Expr: `count_att("P") > 0`}, Target{}, ErrContext, 1},
		{Condition{Kind: IncludeIf, Expr: `earn.basic + 1`}, Target{}, ErrType, 12},
		{Condition{Kind: FormatIf, Expr: `true`}, Target{}, ErrCondKind, 1},
		{Condition{Kind: FormatIf, Style: "blink", Expr: `true`}, Target{}, ErrCondKind, 1},
		{Condition{Kind: IncludeIf, Style: "bold", Expr: `true`}, Target{}, ErrCondKind, 1},
		{Condition{Kind: "hide_if", Expr: `true`}, Target{}, ErrCondKind, 1},
		{Condition{Kind: IncludeIf, Expr: `=nope`}, Target{}, ErrRef, 1},
		{Condition{Kind: IncludeIf, Expr: `(`}, Target{}, ErrSyntax, 2},
	}
	for _, b := range bad {
		_, err := CompileCondition(b.c, b.t, refs)
		var e *Error
		if !errors.As(err, &e) || e.Code != b.code || e.Pos != b.pos {
			t.Errorf("%v: want %s at %d, got %v", b.c, b.code, b.pos, err)
		}
	}
}
