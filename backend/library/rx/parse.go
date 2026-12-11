// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package rx

import (
	"fmt"
	"strings"
	"unicode/utf8"

	"interim-registers/library"
)

// Limits bound what a template author can make the engine do (design §3.3).
const (
	MaxSourceLen = 512 // characters of expression source
	MaxDepth     = 16  // AST nesting depth
	MaxNodes     = 64  // AST nodes per expression
	MaxFields    = 50  // computed fields/columns per template (Graph)
	maxNumLen    = 30  // digits in one number literal
	maxPlaces    = 6   // decimal places round/floor/ceil may keep
)

// Error codes. Errors carry the 1-based column of the offending token so the
// editor can point at it.
const (
	ErrSyntax     = "RX_SYNTAX"
	ErrLimit      = "RX_LIMIT"
	ErrBinding    = "RX_UNKNOWN_BINDING"
	ErrFunc       = "RX_UNKNOWN_FUNCTION"
	ErrArity      = "RX_ARITY"
	ErrType       = "RX_TYPE"
	ErrRef        = "RX_UNKNOWN_REF"
	ErrCycle      = "RX_CYCLE"
	ErrName       = "RX_BAD_NAME"
	ErrDuplicate  = "RX_DUPLICATE_NAME"
	FindDivZero   = "RX_DIV_ZERO"   // evaluation finding: division by zero, result blank
	FindBadValue  = "RX_BAD_VALUE"  // evaluation finding: fact not in the expected form, result blank
	FindOverRange = "RX_OVER_RANGE" // evaluation finding: number too large, result blank
)

// Error is a compile-time (save-blocking) error.
type Error struct {
	Pos   Pos    `json:"pos"`
	Code  string `json:"code"`
	Msg   string `json:"message"`
	Field string `json:"field,omitempty"` // set by Graph
}

func (e *Error) Error() string {
	if e.Field != "" {
		return fmt.Sprintf("%s: column %d: %s", e.Field, e.Pos, e.Msg)
	}
	return fmt.Sprintf("column %d: %s", e.Pos, e.Msg)
}

func errf(p Pos, code, f string, a ...any) *Error {
	return &Error{Pos: p, Code: code, Msg: fmt.Sprintf(f, a...)}
}

type tokKind int

const (
	tEOF tokKind = iota
	tNum
	tStr
	tIdent
	tOp // punctuation and operators
)

type token struct {
	kind tokKind
	text string
	pos  Pos
}

func isLetter(r rune) bool { return r == '_' || (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') }
func isDigit(r rune) bool  { return r >= '0' && r <= '9' }

func lex(src string) ([]token, *Error) {
	if !utf8.ValidString(src) {
		return nil, errf(1, ErrSyntax, "expression is not valid text")
	}
	if n := utf8.RuneCountInString(src); n > MaxSourceLen {
		return nil, errf(MaxSourceLen+1, ErrLimit, "expression is %d characters; the limit is %d", n, MaxSourceLen)
	}
	rs := []rune(src)
	var out []token
	for i := 0; i < len(rs); {
		r, p := rs[i], Pos(i+1)
		switch {
		case r == ' ' || r == '\t' || r == '\n' || r == '\r':
			i++
		case isDigit(r):
			j := i
			for j < len(rs) && isDigit(rs[j]) {
				j++
			}
			if j < len(rs) && rs[j] == '.' {
				j++
				if j >= len(rs) || !isDigit(rs[j]) {
					return nil, errf(Pos(j+1), ErrSyntax, "a decimal point must be followed by digits")
				}
				for j < len(rs) && isDigit(rs[j]) {
					j++
				}
			}
			if j < len(rs) && (isLetter(rs[j]) || rs[j] == '.') {
				return nil, errf(Pos(j+1), ErrSyntax, "unexpected %q after a number", rs[j])
			}
			if j-i > maxNumLen {
				return nil, errf(p, ErrLimit, "number is longer than %d characters", maxNumLen)
			}
			out = append(out, token{tNum, string(rs[i:j]), p})
			i = j
		case r == '"':
			var b strings.Builder
			j := i + 1
			closed := false
			for j < len(rs) {
				c := rs[j]
				if c == '\\' {
					if j+1 >= len(rs) || (rs[j+1] != '"' && rs[j+1] != '\\') {
						return nil, errf(Pos(j+1), ErrSyntax, `only \" and \\ escapes are allowed`)
					}
					b.WriteRune(rs[j+1])
					j += 2
					continue
				}
				if c == '"' {
					closed = true
					j++
					break
				}
				if c == '\n' || c == '\r' {
					break
				}
				if c < 0x20 || c == 0x7f {
					return nil, errf(Pos(j+1), ErrSyntax, "text may not contain control characters")
				}
				b.WriteRune(c)
				j++
			}
			if !closed {
				return nil, errf(p, ErrSyntax, "text is missing its closing quote")
			}
			out = append(out, token{tStr, b.String(), p})
			i = j
		case isLetter(r):
			j := i
			for j < len(rs) && (isLetter(rs[j]) || isDigit(rs[j]) || rs[j] == '.') {
				j++
			}
			if j < len(rs) && rs[j] == ':' { // att.day:5
				k := j + 1
				for k < len(rs) && isDigit(rs[k]) {
					k++
				}
				if k == j+1 {
					return nil, errf(Pos(j+1), ErrSyntax, "':' must be followed by a day number")
				}
				j = k
			}
			out = append(out, token{tIdent, string(rs[i:j]), p})
			i = j
		default:
			two := ""
			if i+1 < len(rs) {
				two = string(rs[i : i+2])
			}
			switch two {
			case "!=", "<=", ">=":
				out = append(out, token{tOp, two, p})
				i += 2
				continue
			}
			if strings.ContainsRune("+-*/()[],=<>", r) {
				out = append(out, token{tOp, string(r), p})
				i++
				continue
			}
			return nil, errf(p, ErrSyntax, "unexpected character %q", r)
		}
	}
	out = append(out, token{tEOF, "", Pos(len(rs) + 1)})
	return out, nil
}

// Expr is a parsed RX expression.
type Expr struct {
	Src  string
	Root Node
	// Nodes and Depth are the measured size (within MaxNodes/MaxDepth).
	Nodes, Depth int
}

// Refs lists the =name references in the expression, in source order, unique.
func (e *Expr) Refs() []string {
	var out []string
	seen := map[string]bool{}
	walk(e.Root, func(n Node) {
		if r, ok := n.(*Ref); ok && !seen[r.Name] {
			seen[r.Name] = true
			out = append(out, r.Name)
		}
	})
	return out
}

// Bindings lists the fact bindings the expression reads, unique.
func (e *Expr) Bindings() []string {
	var out []string
	seen := map[string]bool{}
	walk(e.Root, func(n Node) {
		if b, ok := n.(*Binding); ok && !seen[b.Key] {
			seen[b.Key] = true
			out = append(out, b.Key)
		}
	})
	return out
}

func walk(n Node, f func(Node)) {
	f(n)
	switch n := n.(type) {
	case *Unary:
		walk(n.X, f)
	case *BinaryExpr:
		walk(n.X, f)
		walk(n.Y, f)
	case *Call:
		for _, a := range n.Args {
			walk(a, f)
		}
	case *List:
		for _, a := range n.Items {
			walk(a, f)
		}
	}
}

type parser struct {
	toks  []token
	i     int
	nodes int
	depth int
}

// Parse parses src into an AST without type checking. Use Compile for the
// full check.
func Parse(src string) (*Expr, error) {
	toks, lerr := lex(src)
	if lerr != nil {
		return nil, lerr
	}
	p := &parser{toks: toks}
	if p.peek().kind == tEOF {
		return nil, errf(1, ErrSyntax, "the formula is empty")
	}
	root, err := p.expr()
	if err != nil {
		return nil, err
	}
	if t := p.peek(); t.kind != tEOF {
		return nil, errf(t.pos, ErrSyntax, "unexpected %q", t.text)
	}
	d := depthOf(root)
	if d > MaxDepth {
		return nil, errf(1, ErrLimit, "formula nests %d levels deep; the limit is %d", d, MaxDepth)
	}
	return &Expr{Src: src, Root: root, Nodes: p.nodes, Depth: d}, nil
}

func depthOf(n Node) int {
	m := 0
	switch n := n.(type) {
	case *Unary:
		m = depthOf(n.X)
	case *BinaryExpr:
		m = max(depthOf(n.X), depthOf(n.Y))
	case *Call:
		for _, a := range n.Args {
			m = max(m, depthOf(a))
		}
	case *List:
		for _, a := range n.Items {
			m = max(m, depthOf(a))
		}
	}
	return m + 1
}

func (p *parser) peek() token { return p.toks[p.i] }
func (p *parser) next() token { t := p.toks[p.i]; p.i++; return t }
func (p *parser) isOp(s string) bool {
	t := p.peek()
	return t.kind == tOp && t.text == s
}
func (p *parser) isKw(s string) bool {
	t := p.peek()
	return t.kind == tIdent && strings.EqualFold(t.text, s)
}

func (p *parser) add(n Node) (Node, error) {
	p.nodes++
	if p.nodes > MaxNodes {
		return nil, errf(n.Pos(), ErrLimit, "formula has more than %d parts; split it into named fields", MaxNodes)
	}
	return n, nil
}

// enter guards recursion so hostile input like "((((((" fails fast with a
// limit error instead of growing the Go stack.
func (p *parser) enter() error {
	p.depth++
	if p.depth > MaxDepth*3 {
		return errf(p.peek().pos, ErrLimit, "formula nests more than %d levels deep", MaxDepth)
	}
	return nil
}
func (p *parser) leave() { p.depth-- }

func (p *parser) expr() (Node, error) {
	if err := p.enter(); err != nil {
		return nil, err
	}
	defer p.leave()
	return p.binaryLevel(0)
}

var levels = [][]string{{"or"}, {"and"}}

func (p *parser) binaryLevel(lv int) (Node, error) {
	if lv == len(levels) {
		return p.not()
	}
	x, err := p.binaryLevel(lv + 1)
	if err != nil {
		return nil, err
	}
	for p.isKw(levels[lv][0]) {
		t := p.next()
		y, err := p.binaryLevel(lv + 1)
		if err != nil {
			return nil, err
		}
		if x, err = p.add(&BinaryExpr{At: t.pos, Op: levels[lv][0], X: x, Y: y}); err != nil {
			return nil, err
		}
	}
	return x, nil
}

func (p *parser) not() (Node, error) {
	if p.isKw("not") {
		if err := p.enter(); err != nil {
			return nil, err
		}
		defer p.leave()
		t := p.next()
		x, err := p.not()
		if err != nil {
			return nil, err
		}
		return p.add(&Unary{At: t.pos, Op: "not", X: x})
	}
	return p.cmp()
}

var cmpOps = map[string]bool{"=": true, "!=": true, "<": true, "<=": true, ">": true, ">=": true}

func (p *parser) cmp() (Node, error) {
	x, err := p.sum()
	if err != nil {
		return nil, err
	}
	t := p.peek()
	op := ""
	if t.kind == tOp && cmpOps[t.text] {
		op = t.text
	} else if p.isKw("in") {
		op = "in"
	}
	if op == "" {
		return x, nil
	}
	p.next()
	var y Node
	if op == "in" {
		if !p.isOp("[") {
			return nil, errf(p.peek().pos, ErrSyntax, "'in' must be followed by a list such as [\"Karnataka\", \"Maharashtra\"]")
		}
		y, err = p.atom()
	} else {
		y, err = p.sum()
	}
	if err != nil {
		return nil, err
	}
	if t2 := p.peek(); (t2.kind == tOp && cmpOps[t2.text]) || p.isKw("in") {
		return nil, errf(t2.pos, ErrSyntax, "comparisons cannot be chained; use 'and'")
	}
	return p.add(&BinaryExpr{At: t.pos, Op: op, X: x, Y: y})
}

func (p *parser) sum() (Node, error) {
	x, err := p.product()
	if err != nil {
		return nil, err
	}
	for p.isOp("+") || p.isOp("-") {
		t := p.next()
		y, err := p.product()
		if err != nil {
			return nil, err
		}
		if x, err = p.add(&BinaryExpr{At: t.pos, Op: t.text, X: x, Y: y}); err != nil {
			return nil, err
		}
	}
	return x, nil
}

func (p *parser) product() (Node, error) {
	x, err := p.unary()
	if err != nil {
		return nil, err
	}
	for p.isOp("*") || p.isOp("/") {
		t := p.next()
		y, err := p.unary()
		if err != nil {
			return nil, err
		}
		if x, err = p.add(&BinaryExpr{At: t.pos, Op: t.text, X: x, Y: y}); err != nil {
			return nil, err
		}
	}
	return x, nil
}

func (p *parser) unary() (Node, error) {
	if p.isOp("-") {
		if err := p.enter(); err != nil {
			return nil, err
		}
		defer p.leave()
		t := p.next()
		x, err := p.unary()
		if err != nil {
			return nil, err
		}
		return p.add(&Unary{At: t.pos, Op: "-", X: x})
	}
	return p.atom()
}

func (p *parser) list(open token, closer string) ([]Node, error) {
	var items []Node
	if p.isOp(closer) {
		p.next()
		return items, nil
	}
	for {
		x, err := p.expr()
		if err != nil {
			return nil, err
		}
		items = append(items, x)
		if p.isOp(",") {
			p.next()
			continue
		}
		if p.isOp(closer) {
			p.next()
			return items, nil
		}
		t := p.peek()
		if t.kind == tEOF {
			return nil, errf(open.pos, ErrSyntax, "%q is never closed", open.text)
		}
		return nil, errf(t.pos, ErrSyntax, "expected ',' or %q, found %q", closer, t.text)
	}
}

func (p *parser) atom() (Node, error) {
	if err := p.enter(); err != nil {
		return nil, err
	}
	defer p.leave()
	t := p.next()
	switch t.kind {
	case tEOF:
		return nil, errf(t.pos, ErrSyntax, "the formula ends too early")
	case tNum:
		return p.add(&NumberLit{At: t.pos, Raw: t.text})
	case tStr:
		return p.add(&StringLit{At: t.pos, Val: t.text})
	case tIdent:
		low := strings.ToLower(t.text)
		if p.isOp("(") {
			open := p.next()
			if _, ok := funcs[low]; !ok {
				return nil, errf(t.pos, ErrFunc, "%q is not an RX function", t.text)
			}
			args, err := p.list(open, ")")
			if err != nil {
				return nil, err
			}
			return p.add(&Call{At: t.pos, Fn: low, Args: args})
		}
		switch low {
		case "true", "false":
			return p.add(&BoolLit{At: t.pos, Val: low == "true"})
		case "and", "or", "not", "in":
			return nil, errf(t.pos, ErrSyntax, "unexpected %q", t.text)
		}
		if _, ok := funcs[low]; ok && !strings.Contains(t.text, ".") {
			return nil, errf(t.pos, ErrSyntax, "%s must be called with brackets, e.g. %s(...)", t.text, low)
		}
		if !BindingAllowed(t.text) {
			return nil, errf(t.pos, ErrBinding, "%q is not a known field", t.text)
		}
		return p.add(&Binding{At: t.pos, Key: t.text})
	case tOp:
		switch t.text {
		case "(":
			x, err := p.expr()
			if err != nil {
				return nil, err
			}
			if !p.isOp(")") {
				return nil, errf(t.pos, ErrSyntax, "'(' is never closed")
			}
			p.next()
			return x, nil
		case "[":
			items, err := p.list(t, "]")
			if err != nil {
				return nil, err
			}
			return p.add(&List{At: t.pos, Items: items})
		case "=":
			n := p.peek()
			if n.kind != tIdent || !ValidName(n.text) {
				return nil, errf(t.pos, ErrSyntax, "'=' must be followed by a field or column name, e.g. =gross")
			}
			p.next()
			return p.add(&Ref{At: t.pos, Name: n.text})
		}
	}
	return nil, errf(t.pos, ErrSyntax, "unexpected %q", t.text)
}

// BindingAllowed reports whether key may be read by an RX expression: any
// valid library binding except op.* (which compile to RX, see FromOp) and the
// blank-by-design marker.
func BindingAllowed(key string) bool {
	if key == "" || key == library.BlankByDesign || strings.HasPrefix(key, "op.") {
		return false
	}
	return library.ValidBinding(key)
}

// ValidName reports whether s can name a computed field or column: lower-case
// letters, digits and '_', starting with a letter, at most 40 characters, and
// not a keyword or function name.
func ValidName(s string) bool {
	if s == "" || len(s) > 40 || !(s[0] >= 'a' && s[0] <= 'z') {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		if !(c == '_' || (c >= 'a' && c <= 'z') || (c >= '0' && c <= '9')) {
			return false
		}
	}
	switch s {
	case "and", "or", "not", "in", "true", "false":
		return false
	}
	_, isFn := funcs[s]
	return !isFn
}
