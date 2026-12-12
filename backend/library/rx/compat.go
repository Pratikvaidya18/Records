// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package rx

import (
	"strings"

	"interim-registers/library"
)

// FromOp translates a legacy safe-calculation binding (library/ops.go) into
// RX source with identical results (design §3.3 "Compatibility"):
//
//	op.sum:a,b,...  → sum(a, b, ...)
//	op.diff:a,b     → a - b
//	op.product:a,b  → a * b
//	op.count:att=P  → count_att("P")
//
// ok is false for anything outside the op.* grammar. Slice 2-B uses this to
// render op.* columns through RX.
func FromOp(b string) (string, bool) {
	op, args, ok := library.ParseOp(b)
	if !ok {
		return "", false
	}
	switch op {
	case "sum":
		return "sum(" + strings.Join(args, ", ") + ")", true
	case "diff":
		return args[0] + " - " + args[1], true
	case "product":
		return args[0] + " * " + args[1], true
	case "count":
		return `count_att("` + strings.TrimPrefix(args[0], "att=") + `")`, true
	}
	return "", false
}
