// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package rx

import (
	"math/big"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// Type is the static type of an expression.
type Type uint8

const (
	TInvalid Type = iota
	TNumber
	TText
	TBool
	TDate
	tList // internal: right operand of "in"
)

func (t Type) String() string {
	switch t {
	case TNumber:
		return "number"
	case TText:
		return "text"
	case TBool:
		return "yes/no"
	case TDate:
		return "date"
	case tList:
		return "list"
	}
	return "invalid"
}

// Value is the result of evaluating an expression. A blank value (a missing
// fact) still carries its static type.
type Value struct {
	Type  Type
	Blank bool
	num   *big.Rat
	scale int // decimal places shown for a number
	str   string
	b     bool
	date  time.Time // UTC midnight
}

// divScale is the number of places shown for a quotient that does not end
// (e.g. 10/3). The value itself stays exact for later steps; authors wrap
// such quotients in round().
const divScale = 12

// maxBits bounds the size of any intermediate rational.
const maxBits = 1024

var decimalRe = regexp.MustCompile(`^-?\d+(\.\d+)?$`)

// Blank returns the blank value of type t.
func Blank(t Type) Value { return Value{Type: t, Blank: true} }

// Num parses an exact decimal ("-12.50"). ok is false for anything else.
func Num(s string) (Value, bool) {
	if !decimalRe.MatchString(s) || len(s) > 64 {
		return Value{}, false
	}
	r, ok := new(big.Rat).SetString(s)
	if !ok {
		return Value{}, false
	}
	sc := 0
	if i := strings.IndexByte(s, '.'); i >= 0 {
		sc = len(s) - i - 1
	}
	return Value{Type: TNumber, num: r, scale: sc}, true
}

func numInt(n int) Value { return Value{Type: TNumber, num: new(big.Rat).SetInt64(int64(n))} }

// Text returns a text value.
func Text(s string) Value { return Value{Type: TText, str: s} }

// Bool returns a yes/no value.
func Bool(b bool) Value { return Value{Type: TBool, b: b} }

// Date parses an ISO date (2006-01-02), the form the workforce model stores.
func Date(s string) (Value, bool) {
	t, err := time.Parse("2006-01-02", s)
	if err != nil {
		return Value{}, false
	}
	return Value{Type: TDate, date: t}, true
}

// Rat returns a copy of a number's exact value (nil for blank or non-number).
func (v Value) Rat() *big.Rat {
	if v.Type != TNumber || v.Blank || v.num == nil {
		return nil
	}
	return new(big.Rat).Set(v.num)
}

// Bool reports a yes/no value (false when blank).
func (v Value) Truth() bool { return v.Type == TBool && !v.Blank && v.b }

// String renders the value as a register cell: blank is "", numbers are
// plain decimals with their scale (no grouping), dates are ISO.
func (v Value) String() string {
	if v.Blank {
		return ""
	}
	switch v.Type {
	case TNumber:
		return formatRat(v.num, v.scale)
	case TText:
		return v.str
	case TBool:
		if v.b {
			return "true"
		}
		return "false"
	case TDate:
		return v.date.Format("2006-01-02")
	}
	return ""
}

var ten = big.NewInt(10)

func pow10(n int) *big.Int { return new(big.Int).Exp(ten, big.NewInt(int64(n)), nil) }

// formatRat prints r with exactly scale places. r is normally exact at that
// scale; a non-terminating quotient is rounded half up for display only.
func formatRat(r *big.Rat, scale int) string {
	n := roundRat(r, scale, "half_up")
	i := new(big.Int).Mul(n.Num(), pow10(scale))
	i.Quo(i, n.Denom())
	neg := i.Sign() < 0
	s := new(big.Int).Abs(i).String()
	if scale > 0 {
		for len(s) <= scale {
			s = "0" + s
		}
		s = s[:len(s)-scale] + "." + s[len(s)-scale:]
	}
	if neg {
		s = "-" + s
	}
	return s
}

// roundRat rounds r to places decimals. Modes: half_up (half away from
// zero: 2.5→3, -2.5→-3), half_even, up (away from zero), down (toward
// zero), floor (toward -∞), ceil (toward +∞).
func roundRat(r *big.Rat, places int, mode string) *big.Rat {
	p := pow10(places)
	scaled := new(big.Rat).Mul(r, new(big.Rat).SetInt(p))
	if scaled.IsInt() {
		return new(big.Rat).Set(r)
	}
	q, rem := new(big.Int).QuoRem(scaled.Num(), scaled.Denom(), new(big.Int))
	away := false
	twice := new(big.Int).Mul(new(big.Int).Abs(rem), big.NewInt(2))
	c := twice.Cmp(scaled.Denom())
	neg := scaled.Sign() < 0
	switch mode {
	case "half_up":
		away = c >= 0
	case "half_even":
		away = c > 0 || (c == 0 && q.Bit(0) == 1)
	case "up":
		away = true
	case "down":
		away = false
	case "floor":
		away = neg
	case "ceil":
		away = !neg
	}
	if away {
		if neg {
			q.Sub(q, big.NewInt(1))
		} else {
			q.Add(q, big.NewInt(1))
		}
	}
	return new(big.Rat).SetFrac(q, p)
}

// terminatingScale returns the places needed to print r exactly, or -1 if
// its decimal expansion does not end.
func terminatingScale(r *big.Rat) int {
	d := new(big.Int).Set(r.Denom())
	two, five := 0, 0
	m := new(big.Int)
	for {
		if q, rem := new(big.Int).QuoRem(d, big.NewInt(2), m); rem.Sign() == 0 {
			d = q
			two++
			continue
		}
		break
	}
	for {
		if q, rem := new(big.Int).QuoRem(d, big.NewInt(5), m); rem.Sign() == 0 {
			d = q
			five++
			continue
		}
		break
	}
	if d.Cmp(big.NewInt(1)) != 0 {
		return -1
	}
	return max(two, five)
}

func tooBig(r *big.Rat) bool { return r.Num().BitLen() > maxBits || r.Denom().BitLen() > maxBits }

// Rounding is a per-field output rounding (design §3.3, decision D5).
type Rounding struct {
	Places int    `json:"places"`
	Mode   string `json:"mode"` // half_up | half_even | up | down
}

// RupeeRounding is Pratik's decision D5: computed amounts round to the
// nearest rupee, half up. Slice 2-B applies it by default to money columns;
// in this package it applies only where a field declares it.
var RupeeRounding = Rounding{Places: 0, Mode: "half_up"}

var roundModes = map[string]bool{"half_up": true, "half_even": true, "up": true, "down": true}

// Valid reports whether the rounding is well formed.
func (r Rounding) Valid() bool { return r.Places >= 0 && r.Places <= maxPlaces && roundModes[r.Mode] }

// Apply rounds a number value; other values pass through unchanged.
func (r Rounding) Apply(v Value) Value {
	if v.Type != TNumber || v.Blank {
		return v
	}
	return Value{Type: TNumber, num: roundRat(v.num, r.Places, r.Mode), scale: r.Places}
}

func itoa(n int) string { return strconv.Itoa(n) }
