// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package rx

import "strings"

// Conditionals (design §3.4, slice 2-D, expression part). A condition is an
// RX expression of type yes/no attached to a template part:
//
//	show_if    on a column: false removes the column for that render
//	           context. Only free/overlay columns may carry it; prescribed
//	           (statutory) columns are never hidden — they print blank with a
//	           reason instead (enforced by CompileCondition).
//	include_if on rows: false leaves the row out.
//	format_if  on rows/cells: true applies a style (bold, shade, warn) in
//	           PDF and XLSX.
//	applies_if on header fields and footer lines: false omits the line.
//
// show_if and applies_if are decided once per render context, so they may
// read only context facts (loc.*, org.*, calc.period*), not per-employee
// facts or computed fields. include_if and format_if are decided per row and
// may read any fact and =field.
//
// A blank condition (a missing fact) never silently drops anything: the
// part is shown/included/applied and not formatted, with a finding
// RX_COND_BLANK so the gap is visible. Whole-template applicability stays on
// FormatEntry.State/EstTypes/Regime and is not an RX concern.

// Condition kinds.
const (
	ShowIf    = "show_if"
	IncludeIf = "include_if"
	FormatIf  = "format_if"
	AppliesIf = "applies_if"
)

// Format styles for format_if.
var Styles = []string{"bold", "shade", "warn"}

// Condition error and finding codes.
const (
	ErrPrescribed = "RX_PRESCRIBED_COLUMN" // show_if on a prescribed column
	ErrCondKind   = "RX_CONDITION_KIND"
	ErrContext    = "RX_CONTEXT_ONLY" // show_if/applies_if reading row facts
	FindCondBlank = "RX_COND_BLANK"
)

// Condition is the stored form of one condition.
type Condition struct {
	Kind  string `json:"kind"`
	Expr  string `json:"expr"`
	Style string `json:"style,omitempty"` // format_if only
}

// Target describes what a condition is attached to.
type Target struct {
	Prescribed bool // a statutory (prescribed) column; show_if forbidden
}

// Cond is a compiled condition.
type Cond struct {
	Condition
	expr *Expr
}

// ContextBinding reports whether a fact is fixed for a whole render context
// (establishment/location, organisation, period) rather than per row.
func ContextBinding(key string) bool {
	return strings.HasPrefix(key, "loc.") || strings.HasPrefix(key, "org.") ||
		key == "calc.period" || strings.HasPrefix(key, "calc.period_")
}

// CompileCondition checks a condition: its kind, style, target, that it is
// yes/no, and (for context-level kinds) that it reads only context facts.
// refs are the template's computed fields, usable by row-level kinds.
func CompileCondition(c Condition, t Target, refs map[string]Type) (*Cond, error) {
	switch c.Kind {
	case ShowIf, IncludeIf, FormatIf, AppliesIf:
	default:
		return nil, &Error{Pos: 1, Code: ErrCondKind, Msg: "condition kind must be show_if, include_if, format_if or applies_if"}
	}
	if c.Kind == ShowIf && t.Prescribed {
		return nil, &Error{Pos: 1, Code: ErrPrescribed, Msg: "prescribed columns cannot be hidden; they print blank with a reason"}
	}
	if c.Kind == FormatIf {
		ok := false
		for _, s := range Styles {
			ok = ok || s == c.Style
		}
		if !ok {
			return nil, &Error{Pos: 1, Code: ErrCondKind, Msg: "format_if style must be bold, shade or warn"}
		}
	} else if c.Style != "" {
		return nil, &Error{Pos: 1, Code: ErrCondKind, Msg: "only format_if takes a style"}
	}
	e, err := Parse(c.Expr)
	if err != nil {
		return nil, err
	}
	contextOnly := c.Kind == ShowIf || c.Kind == AppliesIf
	if contextOnly {
		var bad *Error
		walk(e.Root, func(n Node) {
			if bad != nil {
				return
			}
			switch n := n.(type) {
			case *Binding:
				if !ContextBinding(n.Key) {
					bad = errf(n.At, ErrContext, "%s is decided once per register, so it can read only location, organisation and period facts, not %s", c.Kind, n.Key)
				}
			case *Ref:
				bad = errf(n.At, ErrContext, "%s cannot use computed fields (=%s); they change per row", c.Kind, n.Name)
			case *Call:
				if n.Fn == "count_att" {
					bad = errf(n.At, ErrContext, "%s cannot count attendance; it changes per row", c.Kind)
				}
			}
		})
		if bad != nil {
			return nil, bad
		}
		refs = nil
	}
	typ, err := Check(e, refs)
	if err != nil {
		return nil, err
	}
	if typ != TBool {
		return nil, errf(e.Root.Pos(), ErrType, "a condition must be yes/no (for example loc.state = \"Karnataka\"), not a %s", typ)
	}
	return &Cond{Condition: c, expr: e}, nil
}

// Decide evaluates the condition. For show_if, include_if and applies_if the
// result is whether the part is kept; for format_if, whether the style
// applies. Blank keeps the part (and does not format), with a finding.
func (c *Cond) Decide(env Env, refs map[string]Value) (bool, []Finding) {
	v, fs := Eval(c.expr, env, refs)
	if v.Blank {
		fs = append(fs, Finding{Pos: 1, Code: FindCondBlank, Msg: c.Kind + " could not be decided because a fact is missing; " + blankOutcome(c.Kind)})
		return c.Kind != FormatIf, fs
	}
	return v.b, fs
}

func blankOutcome(kind string) string {
	switch kind {
	case ShowIf:
		return "the column is shown"
	case IncludeIf:
		return "the row is included"
	case AppliesIf:
		return "the line is printed"
	}
	return "no format is applied"
}

// Expr returns the compiled expression.
func (c *Cond) Expression() *Expr { return c.expr }
