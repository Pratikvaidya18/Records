// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package rx

import (
	"math/big"
	"strings"
)

// Env supplies facts for one row. Fact returns the raw stored value of a
// binding; "" or !ok is a missing fact (blank). Values are never coerced:
// a number fact that is not an exact decimal evaluates to blank.
type Env interface {
	Fact(key string) (string, bool)
}

// AttendanceEnv is implemented by environments that can count attendance
// codes for count_att (same semantics as op.count). Without it, count_att
// is blank.
type AttendanceEnv interface {
	CountAttendance(code string) (int, bool)
}

// PeriodEnv supplies days_in_month(). Without it the result is blank.
type PeriodEnv interface {
	DaysInMonth() (int, bool)
}

// ParamEnv supplies param(key): the dated parameter in force for the wage
// period, read by slice 2-B from compliance/params.v1.json. RX never holds
// a rate itself. Without it, param() is blank.
type ParamEnv interface {
	Param(key string) (string, bool)
}

// MapEnv is a simple Env over a map (tests, previews).
type MapEnv map[string]string

// Fact implements Env.
func (m MapEnv) Fact(k string) (string, bool) { v, ok := m[k]; return v, ok }

// Finding is a non-blocking note from evaluation (the result is blank).
type Finding struct {
	Field string `json:"field,omitempty"`
	Pos   Pos    `json:"pos"`
	Code  string `json:"code"`
	Msg   string `json:"message"`
}

type evaluator struct {
	env      Env
	refs     map[string]Value
	findings []Finding
}

// Eval evaluates a checked expression. refs holds the values of =name
// references (see Program for whole templates). Evaluation is O(nodes).
func Eval(e *Expr, env Env, refs map[string]Value) (Value, []Finding) {
	ev := &evaluator{env: env, refs: refs}
	v := ev.eval(e.Root)
	return v, ev.findings
}

func (ev *evaluator) note(n Node, code, msg string) {
	ev.findings = append(ev.findings, Finding{Pos: n.Pos(), Code: code, Msg: msg})
}

func (ev *evaluator) num(n Node, r *big.Rat, scale int) Value {
	if tooBig(r) {
		ev.note(n, FindOverRange, "number too large")
		return Blank(TNumber)
	}
	return Value{Type: TNumber, num: r, scale: scale}
}

func (ev *evaluator) eval(n Node) Value {
	switch n := n.(type) {
	case *NumberLit:
		v, _ := Num(n.Raw)
		return v
	case *StringLit:
		return Text(n.Val)
	case *BoolLit:
		return Bool(n.Val)
	case *Binding:
		return ev.fact(n)
	case *Ref:
		v, ok := ev.refs[n.Name]
		if !ok {
			return Blank(TInvalid)
		}
		return v
	case *Unary:
		x := ev.eval(n.X)
		if x.Blank {
			return x
		}
		if n.Op == "not" {
			return Bool(!x.b)
		}
		return Value{Type: TNumber, num: new(big.Rat).Neg(x.num), scale: x.scale}
	case *BinaryExpr:
		return ev.binary(n)
	case *Call:
		return ev.call(n)
	}
	return Blank(TInvalid)
}

func (ev *evaluator) fact(n *Binding) Value {
	t := BindingType(n.Key)
	raw, ok := ev.env.Fact(n.Key)
	raw = strings.TrimSpace(raw)
	if !ok || raw == "" {
		return Blank(t)
	}
	switch t {
	case TNumber:
		if v, ok := Num(raw); ok {
			return v
		}
		ev.note(n, FindBadValue, n.Key+" is not a number")
		return Blank(t)
	case TDate:
		if v, ok := Date(raw); ok {
			return v
		}
		ev.note(n, FindBadValue, n.Key+" is not a date (YYYY-MM-DD)")
		return Blank(t)
	}
	return Text(raw)
}

func (ev *evaluator) binary(n *BinaryExpr) Value {
	x := ev.eval(n.X)
	if n.Op == "in" {
		if x.Blank {
			return Blank(TBool)
		}
		for _, it := range n.Y.(*List).Items {
			y := ev.eval(it)
			if !y.Blank && equal(x, y) {
				return Bool(true)
			}
		}
		return Bool(false)
	}
	y := ev.eval(n.Y)
	switch n.Op {
	case "+", "-", "*", "/":
		if x.Blank || y.Blank {
			return Blank(TNumber)
		}
		r := new(big.Rat)
		switch n.Op {
		case "+":
			return ev.num(n, r.Add(x.num, y.num), max(x.scale, y.scale))
		case "-":
			return ev.num(n, r.Sub(x.num, y.num), max(x.scale, y.scale))
		case "*":
			return ev.num(n, r.Mul(x.num, y.num), x.scale+y.scale)
		case "/":
			if y.num.Sign() == 0 {
				ev.note(n, FindDivZero, "division by zero")
				return Blank(TNumber)
			}
			r.Quo(x.num, y.num)
			sc := terminatingScale(r)
			if sc < 0 || sc > divScale {
				sc = divScale
			}
			return ev.num(n, r, max(sc, x.scale, y.scale))
		}
	case "and", "or":
		// Blank propagates, like arithmetic; use coalesce/is_blank to decide.
		if x.Blank || y.Blank {
			return Blank(TBool)
		}
		if n.Op == "and" {
			return Bool(x.b && y.b)
		}
		return Bool(x.b || y.b)
	}
	if x.Blank || y.Blank {
		return Blank(TBool)
	}
	switch n.Op {
	case "=":
		return Bool(equal(x, y))
	case "!=":
		return Bool(!equal(x, y))
	}
	c := compare(x, y)
	switch n.Op {
	case "<":
		return Bool(c < 0)
	case "<=":
		return Bool(c <= 0)
	case ">":
		return Bool(c > 0)
	case ">=":
		return Bool(c >= 0)
	}
	return Blank(TInvalid)
}

func equal(x, y Value) bool {
	if x.Type != y.Type {
		return false
	}
	switch x.Type {
	case TNumber:
		return x.num.Cmp(y.num) == 0 // 2.50 = 2.5
	case TText:
		return x.str == y.str
	case TBool:
		return x.b == y.b
	case TDate:
		return x.date.Equal(y.date)
	}
	return false
}

func compare(x, y Value) int {
	if x.Type == TDate {
		return x.date.Compare(y.date)
	}
	return x.num.Cmp(y.num)
}

func (ev *evaluator) call(n *Call) Value {
	switch n.Fn {
	case "if":
		c := ev.eval(n.Args[0])
		if c.Blank {
			return Blank(TInvalid) // Program restores the checked type
		}
		if c.b {
			return ev.eval(n.Args[1])
		}
		return ev.eval(n.Args[2])
	case "coalesce":
		var last Value
		for _, a := range n.Args {
			last = ev.eval(a)
			if !last.Blank {
				return last
			}
		}
		return last
	case "is_blank":
		return Bool(ev.eval(n.Args[0]).Blank)
	}
	args := make([]Value, len(n.Args))
	for i, a := range n.Args {
		args[i] = ev.eval(a)
	}
	switch n.Fn {
	case "min", "max", "sum":
		sc := 0
		for _, a := range args {
			if a.Blank {
				return Blank(TNumber)
			}
			sc = max(sc, a.scale)
		}
		acc := new(big.Rat).Set(args[0].num)
		for _, a := range args[1:] {
			switch n.Fn {
			case "sum":
				acc.Add(acc, a.num)
			case "min":
				if a.num.Cmp(acc) < 0 {
					acc.Set(a.num)
				}
			case "max":
				if a.num.Cmp(acc) > 0 {
					acc.Set(a.num)
				}
			}
		}
		return ev.num(n, acc, sc)
	case "abs":
		if args[0].Blank {
			return args[0]
		}
		return Value{Type: TNumber, num: new(big.Rat).Abs(args[0].num), scale: args[0].scale}
	case "round", "floor", "ceil":
		if args[0].Blank {
			return Blank(TNumber)
		}
		places, mode := 0, "half_up" // D5: nearest rupee, half up
		if len(n.Args) >= 2 {
			places = atoi(n.Args[1].(*NumberLit).Raw)
		}
		switch {
		case n.Fn != "round":
			mode = n.Fn
		case len(n.Args) == 3:
			mode = n.Args[2].(*StringLit).Val
		}
		return Value{Type: TNumber, num: roundRat(args[0].num, places, mode), scale: places}
	case "count_att":
		a, ok := ev.env.(AttendanceEnv)
		if !ok {
			return Blank(TNumber)
		}
		c, ok := a.CountAttendance(n.Args[0].(*StringLit).Val)
		if !ok {
			return Blank(TNumber)
		}
		return numInt(c)
	case "days_in_month":
		p, ok := ev.env.(PeriodEnv)
		if !ok {
			return Blank(TNumber)
		}
		d, ok := p.DaysInMonth()
		if !ok {
			return Blank(TNumber)
		}
		return numInt(d)
	case "year", "month":
		if args[0].Blank {
			return Blank(TNumber)
		}
		if n.Fn == "year" {
			return numInt(args[0].date.Year())
		}
		return numInt(int(args[0].date.Month()))
	case "concat":
		var b strings.Builder
		for _, a := range args {
			if a.Blank {
				return Blank(TText)
			}
			b.WriteString(a.String())
		}
		return Text(b.String())
	case "upper":
		if args[0].Blank {
			return args[0]
		}
		return Text(strings.ToUpper(args[0].str))
	case "param":
		p, ok := ev.env.(ParamEnv)
		if !ok {
			return Blank(TNumber)
		}
		raw, ok := p.Param(n.Args[0].(*StringLit).Val)
		if !ok || raw == "" {
			return Blank(TNumber)
		}
		v, ok := Num(raw)
		if !ok {
			ev.note(n, FindBadValue, "parameter is not a number")
			return Blank(TNumber)
		}
		return v
	}
	return Blank(TInvalid)
}
