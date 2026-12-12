// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package statutory

import (
	"math/big"
	"strconv"
	"strings"

	"interim-registers/library"
	"interim-registers/workforce"
)

// Safe calculations (library/ops.go grammar): op.sum, op.diff, op.product
// over numeric bindings and op.count over attendance codes. Operands are
// resolved with the same resolver as any other cell; a blank operand makes
// the result blank (a missing fact), never zero. Arithmetic is exact
// decimal: nothing is rounded and nothing is evaluated as an expression.

func knownOp(b string) bool {
	_, _, ok := library.ParseOp(b)
	return ok
}

func (r *resolver) op(b string, rc rowCtx) (string, int) {
	op, args, ok := library.ParseOp(b)
	if !ok {
		return "", resUnknown
	}
	if op == "count" {
		code := strings.TrimPrefix(args[0], "att=")
		if rc.month == nil || len(rc.month.Attendance) == 0 {
			return "", resOK
		}
		n := 0
		for d := 1; d <= r.days && d <= len(rc.month.Attendance); d++ {
			if workforce.AttendanceMatches(rc.month.Attendance[d-1], code) {
				n++
			}
		}
		return strconv.Itoa(n), resOK
	}
	vals := make([]string, 0, len(args))
	for _, a := range args {
		v, st := r.cellRaw(a, rc) // numbers only: no date printing
		if st != resOK || v == "" || !isNumeric(v) {
			return "", resOK
		}
		vals = append(vals, v)
	}
	switch op {
	case "sum":
		v, ok := sumDecimals(vals)
		if !ok {
			return "", resOK
		}
		return v, resOK
	case "diff":
		v, ok := sumDecimals([]string{vals[0], negDecimal(vals[1])})
		if !ok {
			return "", resOK
		}
		return v, resOK
	case "product":
		v, ok := mulDecimals(vals[0], vals[1])
		if !ok {
			return "", resOK
		}
		return v, resOK
	}
	return "", resUnknown
}

func negDecimal(s string) string {
	if strings.HasPrefix(s, "-") {
		return s[1:]
	}
	return "-" + s
}

// mulDecimals multiplies two exact decimals; the scale of the result is the
// sum of the operands' scales (no rounding).
func mulDecimals(a, b string) (string, bool) {
	if !isNumeric(a) || !isNumeric(b) {
		return "", false
	}
	split := func(s string) (string, int, bool) {
		neg := strings.HasPrefix(s, "-")
		s = strings.TrimPrefix(s, "-")
		ip, fp, _ := strings.Cut(s, ".")
		return ip + fp, len(fp), neg
	}
	da, sa, na := split(a)
	db, sb, nb := split(b)
	x, ok1 := new(bigInt).SetString(da, 10)
	y, ok2 := new(bigInt).SetString(db, 10)
	if !ok1 || !ok2 {
		return "", false
	}
	p := new(bigInt).Mul(x, y)
	s := p.String()
	scale := sa + sb
	if scale > 0 {
		for len(s) <= scale {
			s = "0" + s
		}
		s = s[:len(s)-scale] + "." + s[len(s)-scale:]
	}
	if na != nb && strings.Trim(s, "0.") != "" {
		s = "-" + s
	}
	return s, true
}

type bigInt = big.Int
