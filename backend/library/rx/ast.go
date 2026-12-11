// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

// Package rx is the core of RX ("Records eXpressions"), the formula language
// of the Advanced Register Editor (design §3.3, slice 2-A).
//
// RX is pure, deterministic and total: no I/O, no loops, no user functions,
// no recursion, no reflection and nothing is ever evaluated as Go code.
// Expressions are parsed by a hand-written precedence parser into a small
// AST, typed statically (number, text, bool, date), and evaluated with exact
// decimal arithmetic (math/big rationals; never floats). A missing fact is
// blank and blank propagates through arithmetic, exactly like today's op.*
// safe calculations (statutory/ops.go): it is never coerced to zero.
//
// Hard limits (Limits) bound source length, AST depth and node count so an
// untrusted template cannot exhaust memory or CPU. This package is not wired
// into rendering yet (slice 2-B).
package rx

import (
	"strconv"
	"strings"
)

// Pos is a 1-based character column in the expression source.
type Pos int

// Node is one AST node. Every node knows its source position.
type Node interface {
	Pos() Pos
	node()
}

type (
	// NumberLit is an exact decimal literal such as 12 or 0.75.
	NumberLit struct {
		At  Pos
		Raw string
	}
	// StringLit is a quoted text literal.
	StringLit struct {
		At  Pos
		Val string
	}
	// BoolLit is true or false.
	BoolLit struct {
		At  Pos
		Val bool
	}
	// Binding reads one fact by its library binding key (library.ValidBinding).
	Binding struct {
		At  Pos
		Key string
	}
	// Ref reads another computed field or column of the same template: =name.
	Ref struct {
		At   Pos
		Name string
	}
	// Unary is "-x" or "not x".
	Unary struct {
		At Pos
		Op string
		X  Node
	}
	// BinaryExpr is x op y for arithmetic, comparison, in, and, or.
	BinaryExpr struct {
		At   Pos
		Op   string
		X, Y Node
	}
	// Call is a whitelisted function call; Fn is lower-case.
	Call struct {
		At   Pos
		Fn   string
		Args []Node
	}
	// List is [a, b, ...], only valid as the right operand of "in".
	List struct {
		At    Pos
		Items []Node
	}
)

func (n *NumberLit) Pos() Pos  { return n.At }
func (n *StringLit) Pos() Pos  { return n.At }
func (n *BoolLit) Pos() Pos    { return n.At }
func (n *Binding) Pos() Pos    { return n.At }
func (n *Ref) Pos() Pos        { return n.At }
func (n *Unary) Pos() Pos      { return n.At }
func (n *BinaryExpr) Pos() Pos { return n.At }
func (n *Call) Pos() Pos       { return n.At }
func (n *List) Pos() Pos       { return n.At }

func (*NumberLit) node()  {}
func (*StringLit) node()  {}
func (*BoolLit) node()    {}
func (*Binding) node()    {}
func (*Ref) node()        {}
func (*Unary) node()      {}
func (*BinaryExpr) node() {}
func (*Call) node()       {}
func (*List) node()       {}

// Format prints an AST back as canonical, fully parenthesised RX source.
// Parsing the output yields an equivalent AST (used by the fuzz test).
func Format(n Node) string {
	var b strings.Builder
	format(&b, n)
	return b.String()
}

func format(b *strings.Builder, n Node) {
	switch n := n.(type) {
	case *NumberLit:
		b.WriteString(n.Raw)
	case *StringLit:
		b.WriteString(`"` + strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(n.Val) + `"`)
	case *BoolLit:
		b.WriteString(strconv.FormatBool(n.Val))
	case *Binding:
		b.WriteString(n.Key)
	case *Ref:
		b.WriteString("=" + n.Name)
	case *Unary:
		b.WriteString("(")
		if n.Op == "not" {
			b.WriteString("not ")
		} else {
			b.WriteString(n.Op)
		}
		format(b, n.X)
		b.WriteString(")")
	case *BinaryExpr:
		b.WriteString("(")
		format(b, n.X)
		b.WriteString(" " + n.Op + " ")
		format(b, n.Y)
		b.WriteString(")")
	case *Call:
		b.WriteString(n.Fn + "(")
		for i, a := range n.Args {
			if i > 0 {
				b.WriteString(", ")
			}
			format(b, a)
		}
		b.WriteString(")")
	case *List:
		b.WriteString("[")
		for i, a := range n.Items {
			if i > 0 {
				b.WriteString(", ")
			}
			format(b, a)
		}
		b.WriteString("]")
	}
}
