// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package rx

import (
	"testing"
	"unicode/utf8"
)

// FuzzParse: arbitrary input never panics, never exceeds the limits, and
// anything accepted round-trips through Format and evaluates without panic.
func FuzzParse(f *testing.F) {
	for _, s := range []string{
		"1 + 2", "earn.basic + earn.da", `if(loc.state in ["Karnataka"], round(=gross * 0.12), 0)`,
		"((((1))))", "-(-1)", "att.day:5", `concat("a\"b", 1)`, "not not true", "1 / 0", "=a", "[", "\"", "1.", "abs(abs(abs(1)))",
		"sum(1,2,3,4,5,6,7,8,9,10)", "round(1, 2, \"half_even\")", "earn.basic >= 10 and loc.headcount < 3 or false",
	} {
		f.Add(s)
	}
	refs := map[string]Type{"a": TNumber, "gross": TNumber}
	vals := map[string]Value{"a": numInt(1), "gross": mustNum("100.50")}
	f.Fuzz(func(t *testing.T, src string) {
		e, err := Parse(src)
		if err != nil {
			if _, ok := err.(*Error); !ok {
				t.Fatalf("non-RX error %T", err)
			}
			return
		}
		if utf8.RuneCountInString(src) > MaxSourceLen || e.Nodes > MaxNodes || e.Depth > MaxDepth {
			t.Fatalf("limits not enforced: %d nodes depth %d", e.Nodes, e.Depth)
		}
		f1 := Format(e.Root)
		e2, err := Parse(f1)
		if err != nil {
			// Canonical form adds parentheses/spaces and may exceed the
			// length limit; anything else is a bug.
			if err.(*Error).Code != ErrLimit {
				t.Fatalf("reparse %q → %q: %v", src, f1, err)
			}
			return
		}
		if f2 := Format(e2.Root); f2 != f1 {
			t.Fatalf("not stable: %q vs %q", f1, f2)
		}
		if _, err := Check(e, refs); err == nil {
			Eval(e, env, vals)
		}
	})
}
