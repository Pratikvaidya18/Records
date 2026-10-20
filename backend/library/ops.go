// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package library

import (
	"strings"
	"unicode/utf8"
)

// Safe calculations (register builder, workstream D). A column may be bound
// to one typed operation over numeric bindings instead of a single fact:
//
//	op.sum:<b1>,<b2>[,...]   exact decimal sum of 2..6 numeric bindings
//	op.diff:<b1>,<b2>        b1 minus b2
//	op.product:<b1>,<b2>     b1 times b2 (exact; no rounding)
//	op.count:att=<CODE>      number of days of the month whose attendance code is CODE
//
// Operands are plain numeric bindings (NumericBinding); operations never
// nest. Nothing here is an expression language: the binding is parsed against
// this fixed grammar and anything else is rejected, so no text supplied by an
// author is ever evaluated as code. A blank operand makes the result blank
// (a missing fact), never zero.

// Operation describes one permitted safe calculation for the builder.
type Operation struct {
	ID          string `json:"id"`
	Label       string `json:"label"`
	Description string `json:"description"`
	MinArgs     int    `json:"min_operands"`
	MaxArgs     int    `json:"max_operands"`
}

// Operations is the whitelist, in display order.
var Operations = []Operation{
	{ID: "sum", Label: "Add numbers", Description: "Adds two to six numeric fields exactly (for example basic + DA). Blank if any of them is not supplied.", MinArgs: 2, MaxArgs: 6},
	{ID: "diff", Label: "Subtract", Description: "First field minus the second (for example gross minus deductions). Blank if either is not supplied.", MinArgs: 2, MaxArgs: 2},
	{ID: "product", Label: "Multiply", Description: "First field times the second (for example a daily rate times days worked). Exact, never rounded.", MinArgs: 2, MaxArgs: 2},
	{ID: "count", Label: "Count attendance days", Description: "Counts the days of the month with one attendance code (P present, A absent, L leave, WO weekly off, H holiday, HD half day).", MinArgs: 1, MaxArgs: 1},
}

// AttendanceCodes are the codes op.count may count.
var AttendanceCodes = []string{"P", "A", "L", "WO", "H", "HD"}

var numericMonth = set("rate_of_wages", "days_payable", "days_worked", "weekly_offs", "holidays", "ot_hours", "gross", "total_deductions", "net_paid",
	"units_worked", "normal_hours", "ot_rate", "leave_opening", "leave_earned", "leave_closing")
var numericCalc = set("total_earnings", "total_deductions", "basic_da", "allowances", "year_days_worked", "year_salary_wage", "cal_year_days_worked")
var numericBonus = set("percentage", "amount", "puja_interim_paid", "net_payable")

// NumericBinding reports whether b is a single fact that holds an exact
// decimal and may be an operand of a safe calculation.
func NumericBinding(b string) bool {
	parts := strings.Split(b, ".")
	switch parts[0] {
	case "earn":
		return len(parts) == 2 && earnKeys[parts[1]]
	case "deduct":
		return len(parts) == 2 && deductKeys[parts[1]]
	case "month":
		return len(parts) == 2 && numericMonth[parts[1]]
	case "leave":
		return ValidBinding(b) && len(parts) >= 2
	case "rate":
		return len(parts) == 2 && rateKeys[parts[1]]
	case "calc":
		return len(parts) == 2 && numericCalc[parts[1]]
	case "bonus":
		return len(parts) == 2 && numericBonus[parts[1]]
	}
	return false
}

// MoneyBinding reports whether a numeric binding is an amount in rupees.
func MoneyBinding(b string) bool {
	switch {
	case strings.HasPrefix(b, "earn."), strings.HasPrefix(b, "deduct."), strings.HasPrefix(b, "rate."):
		return true
	}
	switch b {
	case "month.gross", "month.total_deductions", "month.net_paid", "month.rate_of_wages", "month.ot_rate",
		"calc.total_earnings", "calc.total_deductions", "calc.basic_da", "calc.allowances", "calc.year_salary_wage",
		"bonus.amount", "bonus.puja_interim_paid", "bonus.net_payable":
		return true
	}
	return false
}

// ParseOp splits an op.* binding into its operation and operands. ok is
// false for anything outside the grammar.
func ParseOp(b string) (op string, args []string, ok bool) {
	rest, found := strings.CutPrefix(b, "op.")
	if !found {
		return "", nil, false
	}
	op, list, found := strings.Cut(rest, ":")
	if !found || list == "" {
		return "", nil, false
	}
	args = strings.Split(list, ",")
	var def *Operation
	for i := range Operations {
		if Operations[i].ID == op {
			def = &Operations[i]
		}
	}
	if def == nil || len(args) < def.MinArgs || len(args) > def.MaxArgs {
		return "", nil, false
	}
	if op == "count" {
		code, found := strings.CutPrefix(args[0], "att=")
		if !found {
			return "", nil, false
		}
		for _, c := range AttendanceCodes {
			if c == code {
				return op, args, true
			}
		}
		return "", nil, false
	}
	for _, a := range args {
		if !NumericBinding(a) {
			return "", nil, false
		}
	}
	return op, args, true
}

// MoneyOp reports whether an op.* binding yields an amount in rupees (a sum
// or difference of amounts), which registers total like other amounts.
func MoneyOp(b string) bool {
	op, args, ok := ParseOp(b)
	if !ok || (op != "sum" && op != "diff") {
		return false
	}
	for _, a := range args {
		if !MoneyBinding(a) {
			return false
		}
	}
	return true
}

func validOp(b string) bool {
	_, _, ok := ParseOp(b)
	return ok
}

// ConstPrefix starts a constant column binding: "const:<text>" prints the
// same text in every row (for example a fixed rate or "As per rules").
const ConstPrefix = "const:"

// ValidConstant accepts 1 to 80 printable characters, never a formula.
func ValidConstant(t string) bool {
	if t == "" || utf8.RuneCountInString(t) > 80 || strings.ContainsAny(t[:1], "=+-@") {
		return false
	}
	for _, r := range t {
		if r < 0x20 || r == 0x7f {
			return false
		}
	}
	return true
}
