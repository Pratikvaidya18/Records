// Package newrulesandbox is a bounded, synthetic-only configuration sandbox.
// It does not activate legal rules or alter payroll facts or historical artifacts.
package newrulesandbox

import (
	"fmt"
	"interim-registers/decimal"
	"math/big"
	"sort"
)

const EngineVersion = "synthetic-decimal-ast-v1"
const Scale = decimal.QuantityScale
const MaxNodes = 128
const MaxRows = 1000
const MaxDepth = 32
const factor int64 = 1000000

type State string

const (
	Known   State = "known"
	Missing State = "missing"
	Unknown State = "unknown"
)

type Type struct {
	Kind string
	Unit string
} // kind is decimal or bool; dimensionless unit is scalar.
type Value struct {
	Type    Type
	State   State
	Decimal string
	Bool    bool
}
type Node struct {
	Op      string
	Type    Type
	Args    []string
	Field   string
	Literal string
}
type Program struct {
	Nodes  map[string]Node
	Root   string
	Fields map[string]Type
}
type Input struct {
	Values map[string]Value
	Rows   []map[string]Value
}

func validType(t Type) bool {
	return (t.Kind == "decimal" && t.Unit != "" && len(t.Unit) <= 64) || (t.Kind == "bool" && t.Unit == "")
}
func numeric(v Value) (int64, error) {
	if v.Type.Kind != "decimal" {
		return 0, fmt.Errorf("decimal required")
	}
	return decimal.Parse(v.Decimal, Scale, decimal.MaxQuantity)
}
func validateValue(v Value, t Type) error {
	if v.Type != t || !validType(t) {
		return fmt.Errorf("type/unit mismatch")
	}
	switch v.State {
	case Missing, Unknown:
		if v.Decimal != "" || v.Bool {
			return fmt.Errorf("absent value contains payload")
		}
	case Known:
		if t.Kind == "decimal" {
			if v.Bool {
				return fmt.Errorf("numeric boolean payload")
			}
			_, e := numeric(v)
			return e
		}
		if v.Decimal != "" {
			return fmt.Errorf("boolean numeric payload")
		}
	default:
		return fmt.Errorf("invalid missingness state")
	}
	return nil
}
func (p Program) Validate() error {
	if len(p.Nodes) == 0 || len(p.Nodes) > MaxNodes || len(p.Fields) > MaxNodes {
		return fmt.Errorf("program limits")
	}
	if _, ok := p.Nodes[p.Root]; !ok {
		return fmt.Errorf("missing root")
	}
	for f, t := range p.Fields {
		if f == "" || len(f) > 256 || !validType(t) {
			return fmt.Errorf("invalid field")
		}
	}
	seen := map[string]int{}
	heights := map[string]int{}
	var visit func(string, int) error
	visit = func(id string, depth int) error {
		if depth > MaxDepth {
			return fmt.Errorf("depth limit")
		}
		if seen[id] == 1 {
			return fmt.Errorf("cycle")
		}
		if seen[id] == 2 {
			if depth+heights[id] > MaxDepth {
				return fmt.Errorf("depth limit")
			}
			return nil
		}
		n, ok := p.Nodes[id]
		if !ok || id == "" || len(id) > 256 || len(n.Args) > 2 || len(n.Field) > 256 || len(n.Literal) > 40 || !validType(n.Type) {
			return fmt.Errorf("invalid node %s", id)
		}
		seen[id] = 1
		for _, a := range n.Args {
			if e := visit(a, depth+1); e != nil {
				return e
			}
		}
		switch n.Op {
		case "literal":
			if len(n.Args) != 0 || n.Field != "" || n.Type.Kind != "decimal" {
				return fmt.Errorf("invalid literal")
			}
			if _, e := decimal.Parse(n.Literal, Scale, decimal.MaxQuantity); e != nil {
				return e
			}
		case "field", "sum":
			if len(n.Args) != 0 || n.Literal != "" || p.Fields[n.Field] != n.Type || (n.Op == "sum" && n.Type.Kind != "decimal") {
				return fmt.Errorf("invalid field/sum")
			}
		case "add", "sub", "mul", "div", "eq", "lt", "le":
			if len(n.Args) != 2 || n.Field != "" || n.Literal != "" {
				return fmt.Errorf("binary arity/payload")
			}
			a, b := p.Nodes[n.Args[0]].Type, p.Nodes[n.Args[1]].Type
			if a.Kind != "decimal" || b.Kind != "decimal" {
				return fmt.Errorf("numeric operands required")
			}
			switch n.Op {
			case "add", "sub":
				if a != b || n.Type != a {
					return fmt.Errorf("incompatible units")
				}
			case "mul":
				if !(b.Unit == "scalar" && n.Type == a || a.Unit == "scalar" && n.Type == b) {
					return fmt.Errorf("multiplication units")
				}
			case "div":
				if !(b.Unit == "scalar" && n.Type == a || a == b && n.Type == (Type{"decimal", "scalar"})) {
					return fmt.Errorf("division units")
				}
			default:
				if a != b || n.Type != (Type{"bool", ""}) {
					return fmt.Errorf("comparison units")
				}
			}
		default:
			return fmt.Errorf("unsupported operation %q", n.Op)
		}
		for _, a := range n.Args {
			if heights[a]+1 > heights[id] {
				heights[id] = heights[a] + 1
			}
		}
		if heights[id]+depth > MaxDepth {
			return fmt.Errorf("depth limit")
		}
		seen[id] = 2
		return nil
	}
	for _, id := range sortedKeys(p.Nodes) {
		if e := visit(id, 0); e != nil {
			return e
		}
	}
	return nil
}
func sortedKeys[V any](m map[string]V) []string {
	a := make([]string, 0, len(m))
	for k := range m {
		a = append(a, k)
	}
	sort.Strings(a)
	return a
}
func (p Program) Evaluate(in Input) (Value, error) {
	if e := p.Validate(); e != nil {
		return Value{}, e
	}
	if len(in.Rows) > MaxRows {
		return Value{}, fmt.Errorf("row limit")
	}
	check := func(row map[string]Value) error {
		if len(row) > MaxNodes {
			return fmt.Errorf("field limit")
		}
		for _, f := range sortedKeys(row) {
			t, ok := p.Fields[f]
			if !ok {
				return fmt.Errorf("undeclared field %s", f)
			}
			if e := validateValue(row[f], t); e != nil {
				return e
			}
		}
		return nil
	}
	if e := check(in.Values); e != nil {
		return Value{}, e
	}
	for _, r := range in.Rows {
		if e := check(r); e != nil {
			return Value{}, e
		}
	}
	cache := map[string]Value{}
	var eval func(string) (Value, error)
	eval = func(id string) (Value, error) {
		if v, ok := cache[id]; ok {
			return v, nil
		}
		n := p.Nodes[id]
		v := Value{Type: n.Type, State: Known}
		read := func(row map[string]Value) Value {
			if x, ok := row[n.Field]; ok {
				return x
			}
			return Value{Type: n.Type, State: Missing}
		}
		switch n.Op {
		case "literal":
			x, _ := decimal.Parse(n.Literal, Scale, decimal.MaxQuantity)
			v.Decimal = decimal.Format(x, Scale)
		case "field":
			v = read(in.Values)
			if v.State == Known && v.Type.Kind == "decimal" {
				x, _ := numeric(v)
				v.Decimal = decimal.Format(x, Scale)
			}
		case "sum":
			if len(in.Rows) == 0 {
				v.State = Missing
				break
			}
			total := int64(0)
			for _, r := range in.Rows {
				x := read(r)
				if x.State != Known {
					if v.State != Unknown {
						v.State = x.State
					}
					continue
				}
				i, _ := numeric(x)
				var e error
				total, e = decimal.Add(total, i)
				if e != nil || total > decimal.MaxQuantity {
					return Value{}, fmt.Errorf("aggregate overflow")
				}
			}
			if v.State == Known {
				v.Decimal = decimal.Format(total, Scale)
			}
		default:
			a, e := eval(n.Args[0])
			if e != nil {
				return Value{}, e
			}
			b, e := eval(n.Args[1])
			if e != nil {
				return Value{}, e
			}
			if a.State != Known || b.State != Known {
				v.State = Missing
				if a.State == Unknown || b.State == Unknown {
					v.State = Unknown
				}
				break
			}
			x, _ := numeric(a)
			y, _ := numeric(b)
			switch n.Op {
			case "eq":
				v.Bool = x == y
			case "lt":
				v.Bool = x < y
			case "le":
				v.Bool = x <= y
			default:
				z := new(big.Int)
				rem := new(big.Int)
				switch n.Op {
				case "add":
					z.Add(big.NewInt(x), big.NewInt(y))
				case "sub":
					z.Sub(big.NewInt(x), big.NewInt(y))
				case "mul":
					z.Mul(big.NewInt(x), big.NewInt(y))
					z.QuoRem(z, big.NewInt(factor), rem)
				case "div":
					if y == 0 {
						return Value{}, fmt.Errorf("division by zero")
					}
					z.Mul(big.NewInt(x), big.NewInt(factor))
					z.QuoRem(z, big.NewInt(y), rem)
				}
				if rem.Sign() != 0 {
					return Value{}, fmt.Errorf("unreviewed rounding required")
				}
				if z.Sign() < 0 || !z.IsInt64() || z.Int64() > decimal.MaxQuantity {
					return Value{}, fmt.Errorf("numeric overflow or negative result")
				}
				v.Decimal = decimal.Format(z.Int64(), Scale)
			}
		}
		cache[id] = v
		return v, nil
	}
	return eval(p.Root)
}
