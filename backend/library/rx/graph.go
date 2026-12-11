// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package rx

import (
	"crypto/sha256"
	"encoding/hex"
	"sort"
	"strings"
)

// Field is one named computed field or column of a template. Expr is RX
// source; it may read facts and other fields (=name).
type Field struct {
	Name  string    `json:"name"`
	Expr  string    `json:"expr"`
	Round *Rounding `json:"round,omitempty"` // output rounding, applied once (e.g. RupeeRounding)
}

// Program is a checked set of fields in dependency order.
type Program struct {
	Order []string        // evaluation order (dependencies first)
	Types map[string]Type // static type of every field
	Hash  string          // content hash, for caching compiled versions
	exprs map[string]*Expr
	round map[string]*Rounding
}

// CompileFields checks a template's fields: names, limits, parse, unknown
// references, cycles (with the exact path) and types. Every error is
// save-blocking and names the field and column it is in.
func CompileFields(fields []Field) (*Program, error) {
	if len(fields) > MaxFields {
		return nil, &Error{Pos: 1, Code: ErrLimit, Msg: "a template may have at most " + itoa(MaxFields) + " computed fields"}
	}
	p := &Program{Types: map[string]Type{}, exprs: map[string]*Expr{}, round: map[string]*Rounding{}}
	byName := map[string]Field{}
	names := make([]string, 0, len(fields))
	h := sha256.New()
	for _, f := range fields {
		if !ValidName(f.Name) {
			return nil, &Error{Pos: 1, Code: ErrName, Field: f.Name, Msg: "names use lower-case letters, digits and _, start with a letter, and are not RX words"}
		}
		if _, dup := byName[f.Name]; dup {
			return nil, &Error{Pos: 1, Code: ErrDuplicate, Field: f.Name, Msg: "name is used twice"}
		}
		if f.Round != nil && !f.Round.Valid() {
			return nil, &Error{Pos: 1, Code: ErrType, Field: f.Name, Msg: "rounding must keep 0 to " + itoa(maxPlaces) + " places with mode half_up, half_even, up or down"}
		}
		e, err := Parse(f.Expr)
		if err != nil {
			err.(*Error).Field = f.Name
			return nil, err
		}
		byName[f.Name] = f
		names = append(names, f.Name)
		p.exprs[f.Name] = e
		p.round[f.Name] = f.Round
		h.Write([]byte(f.Name + "\x00" + f.Expr + "\x00"))
		if f.Round != nil {
			h.Write([]byte(itoa(f.Round.Places) + f.Round.Mode))
		}
		h.Write([]byte{1})
	}
	p.Hash = hex.EncodeToString(h.Sum(nil))
	sort.Strings(names) // deterministic order and error reporting
	for _, n := range names {
		for _, r := range p.exprs[n].Refs() {
			if _, ok := byName[r]; !ok {
				return nil, &Error{Pos: refPos(p.exprs[n], r), Code: ErrRef, Field: n, Msg: "=" + r + " is not a field or column of this template"}
			}
		}
	}
	// Depth-first topological sort with cycle path.
	const (
		white = iota
		grey
		black
	)
	color := map[string]int{}
	var stack []string
	var visit func(string) error
	visit = func(n string) error {
		color[n] = grey
		stack = append(stack, n)
		for _, r := range p.exprs[n].Refs() {
			switch color[r] {
			case grey:
				i := indexOf(stack, r)
				path := append(append([]string{}, stack[i:]...), r)
				return &Error{Pos: refPos(p.exprs[n], r), Code: ErrCycle, Field: n, Msg: "fields refer to each other in a loop: " + strings.Join(path, " → ")}
			case white:
				if err := visit(r); err != nil {
					return err
				}
			}
		}
		stack = stack[:len(stack)-1]
		color[n] = black
		p.Order = append(p.Order, n)
		return nil
	}
	for _, n := range names {
		if color[n] == white {
			if err := visit(n); err != nil {
				return nil, err
			}
		}
	}
	for _, n := range p.Order {
		t, err := Check(p.exprs[n], p.Types)
		if err != nil {
			err.(*Error).Field = n
			return nil, err
		}
		if p.round[n] != nil && t != TNumber {
			return nil, &Error{Pos: 1, Code: ErrType, Field: n, Msg: "rounding applies only to numbers, but this field is " + t.String()}
		}
		p.Types[n] = t
	}
	return p, nil
}

func indexOf(s []string, v string) int {
	for i := range s {
		if s[i] == v {
			return i
		}
	}
	return 0
}

func refPos(e *Expr, name string) Pos {
	var p Pos = 1
	found := false
	walk(e.Root, func(n Node) {
		if r, ok := n.(*Ref); ok && r.Name == name && !found {
			p, found = r.At, true
		}
	})
	return p
}

// Expr returns the compiled expression of a field.
func (p *Program) Expr(name string) *Expr { return p.exprs[name] }

// Eval evaluates every field for one row in dependency order. A field's
// declared rounding is applied once to its own output; fields that refer to
// it see the rounded value, so a total of printed amounts adds up.
func (p *Program) Eval(env Env) (map[string]Value, []Finding) {
	out := make(map[string]Value, len(p.Order))
	var all []Finding
	for _, n := range p.Order {
		v, fs := Eval(p.exprs[n], env, out)
		if v.Blank {
			v = Blank(p.Types[n])
		}
		if r := p.round[n]; r != nil {
			v = r.Apply(v)
		}
		out[n] = v
		for _, f := range fs {
			f.Field = n
			all = append(all, f)
		}
	}
	return out, all
}
