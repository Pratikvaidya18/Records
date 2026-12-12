// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package rx

import (
	"regexp"
	"strings"

	"interim-registers/library"
)

type fnSpec struct {
	min, max int
	doc      string
}

// funcs is the whitelist of RX functions (design §3.3). Nothing else can be
// called. age_on is deferred to slice 2-B (it needs the row's employee).
var funcs = map[string]fnSpec{
	"if":            {3, 3, "if(condition, then, else)"},
	"coalesce":      {2, 6, "coalesce(a, b, ...): the first value that is not blank"},
	"is_blank":      {1, 1, "is_blank(x): yes if x is a missing fact"},
	"min":           {1, 10, "min(a, b, ...): the smallest number; blank if any is blank"},
	"max":           {1, 10, "max(a, b, ...): the largest number; blank if any is blank"},
	"sum":           {1, 10, "sum(a, b, ...): exact sum; blank if any is blank"},
	"abs":           {1, 1, "abs(x)"},
	"round":         {1, 3, `round(x[, places][, "half_up"|"half_even"|"up"|"down"]): default nearest rupee, half up`},
	"floor":         {1, 2, "floor(x[, places])"},
	"ceil":          {1, 2, "ceil(x[, places])"},
	"count_att":     {1, 1, `count_att("P"): days of the month with this attendance code`},
	"days_in_month": {0, 0, "days_in_month(): days in the wage period's month"},
	"year":          {1, 1, "year(date)"},
	"month":         {1, 1, "month(date)"},
	"concat":        {1, 10, "concat(a, b, ...): joins values as text"},
	"upper":         {1, 1, "upper(text)"},
	"param":         {1, 1, `param("key"): a dated statutory parameter in force for the period (never typed by authors)`},
}

// Functions lists the whitelist for editor hints: name → signature/help.
func Functions() map[string]string {
	out := make(map[string]string, len(funcs))
	for k, v := range funcs {
		out[k] = v.doc
	}
	return out
}

// numberFacts that are numeric although library.NumericBinding (operands of
// op.*) does not list them.
var numberFacts = map[string]bool{"loc.headcount": true}

// BindingType is the static type of a fact binding: numbers for the exact
// decimal facts (library.NumericBinding), dates for date facts, text
// otherwise (names, codes, attendance marks, states, zones).
func BindingType(key string) Type {
	if library.NumericBinding(key) || numberFacts[key] {
		return TNumber
	}
	if strings.HasPrefix(key, "att.") {
		return TText
	}
	last := key[strings.LastIndexByte(key, '.')+1:]
	switch {
	case last == "date", last == "dob", last == "doj", last == "dol", strings.HasSuffix(last, "_date"):
		return TDate
	}
	return TText
}

var paramKeyRe = regexp.MustCompile(`^[a-z][a-z0-9_.]{0,63}$`)

// Check types an expression. refs gives the types of the =name references
// it may use; an unknown reference is an error.
func Check(e *Expr, refs map[string]Type) (Type, error) {
	t, err := check(e.Root, refs)
	if err != nil {
		return TInvalid, err
	}
	if t == tList {
		return TInvalid, errf(e.Root.Pos(), ErrType, "a list can only follow 'in'")
	}
	return t, nil
}

// Compile parses and types src in one step.
func Compile(src string, refs map[string]Type) (*Expr, Type, error) {
	e, err := Parse(src)
	if err != nil {
		return nil, TInvalid, err
	}
	t, err := Check(e, refs)
	if err != nil {
		return nil, TInvalid, err
	}
	return e, t, nil
}

func want(n Node, got, w Type, what string) *Error {
	if got != w {
		return errf(n.Pos(), ErrType, "%s must be a %s, not a %s", what, w, got)
	}
	return nil
}

func check(n Node, refs map[string]Type) (Type, *Error) {
	switch n := n.(type) {
	case *NumberLit:
		return TNumber, nil
	case *StringLit:
		return TText, nil
	case *BoolLit:
		return TBool, nil
	case *Binding:
		return BindingType(n.Key), nil
	case *Ref:
		t, ok := refs[n.Name]
		if !ok {
			return TInvalid, errf(n.At, ErrRef, "=%s is not a field or column of this template", n.Name)
		}
		return t, nil
	case *List:
		return TInvalid, errf(n.At, ErrType, "a list can only follow 'in'")
	case *Unary:
		t, err := check(n.X, refs)
		if err != nil {
			return TInvalid, err
		}
		if n.Op == "not" {
			return TBool, want(n.X, t, TBool, "the value after 'not'")
		}
		return TNumber, want(n.X, t, TNumber, "the value after '-'")
	case *BinaryExpr:
		return checkBinary(n, refs)
	case *Call:
		return checkCall(n, refs)
	}
	return TInvalid, errf(n.Pos(), ErrSyntax, "unknown formula part")
}

func checkBinary(n *BinaryExpr, refs map[string]Type) (Type, *Error) {
	x, err := check(n.X, refs)
	if err != nil {
		return TInvalid, err
	}
	if n.Op == "in" {
		l := n.Y.(*List)
		if len(l.Items) == 0 {
			return TInvalid, errf(l.At, ErrType, "the list after 'in' is empty")
		}
		if x == TBool {
			return TInvalid, errf(n.X.Pos(), ErrType, "'in' compares numbers, text or dates")
		}
		for _, it := range l.Items {
			t, err := check(it, refs)
			if err != nil {
				return TInvalid, err
			}
			if t != x {
				return TInvalid, errf(it.Pos(), ErrType, "list item is a %s but the value tested is a %s", t, x)
			}
		}
		return TBool, nil
	}
	y, err := check(n.Y, refs)
	if err != nil {
		return TInvalid, err
	}
	switch n.Op {
	case "+", "-", "*", "/":
		if e := want(n.X, x, TNumber, "the left side of '"+n.Op+"'"); e != nil {
			return TInvalid, e
		}
		return TNumber, want(n.Y, y, TNumber, "the right side of '"+n.Op+"'")
	case "and", "or":
		if e := want(n.X, x, TBool, "the left side of '"+n.Op+"'"); e != nil {
			return TInvalid, e
		}
		return TBool, want(n.Y, y, TBool, "the right side of '"+n.Op+"'")
	case "=", "!=":
		if x != y {
			return TInvalid, errf(n.At, ErrType, "cannot compare a %s with a %s", x, y)
		}
		return TBool, nil
	case "<", "<=", ">", ">=":
		if x != y || (x != TNumber && x != TDate) {
			return TInvalid, errf(n.At, ErrType, "'%s' compares two numbers or two dates, not a %s and a %s", n.Op, x, y)
		}
		return TBool, nil
	}
	return TInvalid, errf(n.At, ErrSyntax, "unknown operator %q", n.Op)
}

func checkCall(n *Call, refs map[string]Type) (Type, *Error) {
	spec := funcs[n.Fn]
	if len(n.Args) < spec.min || len(n.Args) > spec.max {
		if spec.min == spec.max {
			return TInvalid, errf(n.At, ErrArity, "%s takes %d value(s), not %d", n.Fn, spec.min, len(n.Args))
		}
		return TInvalid, errf(n.At, ErrArity, "%s takes %d to %d values, not %d", n.Fn, spec.min, spec.max, len(n.Args))
	}
	ts := make([]Type, len(n.Args))
	for i, a := range n.Args {
		t, err := check(a, refs)
		if err != nil {
			return TInvalid, err
		}
		ts[i] = t
	}
	arg := func(i int) string { return n.Fn + " value " + itoa(i+1) }
	allNum := func(from int) *Error {
		for i := from; i < len(ts); i++ {
			if e := want(n.Args[i], ts[i], TNumber, arg(i)); e != nil {
				return e
			}
		}
		return nil
	}
	switch n.Fn {
	case "if":
		if e := want(n.Args[0], ts[0], TBool, "the condition of if"); e != nil {
			return TInvalid, e
		}
		if ts[1] != ts[2] {
			return TInvalid, errf(n.Args[2].Pos(), ErrType, "both results of if must be the same kind: %s and %s", ts[1], ts[2])
		}
		return ts[1], nil
	case "coalesce":
		for i := 1; i < len(ts); i++ {
			if ts[i] != ts[0] {
				return TInvalid, errf(n.Args[i].Pos(), ErrType, "coalesce values must be the same kind: %s and %s", ts[0], ts[i])
			}
		}
		return ts[0], nil
	case "is_blank":
		return TBool, nil
	case "min", "max", "sum", "abs":
		return TNumber, allNum(0)
	case "round", "floor", "ceil":
		if e := want(n.Args[0], ts[0], TNumber, arg(0)); e != nil {
			return TInvalid, e
		}
		if len(n.Args) >= 2 {
			lit, ok := n.Args[1].(*NumberLit)
			if !ok || strings.Contains(lit.Raw, ".") || len(lit.Raw) > 2 || atoi(lit.Raw) > maxPlaces {
				return TInvalid, errf(n.Args[1].Pos(), ErrType, "decimal places must be a whole number from 0 to %d written directly", maxPlaces)
			}
		}
		if len(n.Args) == 3 {
			lit, ok := n.Args[2].(*StringLit)
			if !ok || !roundModes[lit.Val] {
				return TInvalid, errf(n.Args[2].Pos(), ErrType, `rounding mode must be "half_up", "half_even", "up" or "down"`)
			}
		}
		return TNumber, nil
	case "count_att":
		lit, ok := n.Args[0].(*StringLit)
		valid := false
		if ok {
			for _, c := range library.AttendanceCodes {
				valid = valid || c == lit.Val
			}
		}
		if !valid {
			return TInvalid, errf(n.Args[0].Pos(), ErrType, "count_att needs one attendance code written directly: %s", strings.Join(library.AttendanceCodes, ", "))
		}
		return TNumber, nil
	case "days_in_month":
		return TNumber, nil
	case "year", "month":
		return TNumber, want(n.Args[0], ts[0], TDate, n.Fn+" value")
	case "concat":
		for i, t := range ts {
			if t == TBool {
				return TInvalid, errf(n.Args[i].Pos(), ErrType, "concat joins numbers, text and dates, not yes/no")
			}
		}
		return TText, nil
	case "upper":
		return TText, want(n.Args[0], ts[0], TText, "upper value")
	case "param":
		lit, ok := n.Args[0].(*StringLit)
		if !ok || !paramKeyRe.MatchString(lit.Val) {
			return TInvalid, errf(n.Args[0].Pos(), ErrType, `param needs a parameter key written directly, e.g. param("<key from the parameters file>")`)
		}
		return TNumber, nil
	}
	return TInvalid, errf(n.At, ErrFunc, "%q is not an RX function", n.Fn)
}

func atoi(s string) int {
	n := 0
	for _, c := range s {
		n = n*10 + int(c-'0')
	}
	return n
}
