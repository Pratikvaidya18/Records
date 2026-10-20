// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

// Calculation traces in the advisory workbook (BRD R09.08): the
// "Calculation traces" sheet of GET /advisory/report.xlsx (detailed
// versions) lists, for each computed value, its operands (record source,
// field, value state), parameters (rule id, effective dates, provenance),
// intermediate values, rounding and the result.

import (
	"fmt"
	"strings"

	"interim-registers/workforce"
)

var advisoryTraceHeader = []string{"finding", "check", "rule_id", "employee", "period", "formula", "item", "name", "field", "value", "value_state", "source",
	"effective_from", "effective_to", "provenance_status", "item_rule_id"}

// advisoryTraceRows is the sheet: one block of rows per traced finding.
func advisoryTraceRows(findings []workforce.Finding) [][]string {
	rows := [][]string{advisoryTraceHeader}
	n := 0
	for _, f := range findings {
		if f.Trace == nil {
			continue
		}
		n++
		rows = append(rows, traceRows(fmt.Sprintf("T%04d", n), f)...)
	}
	return rows
}

// traceRows flattens one finding's trace into rows.
func traceRows(id string, f workforce.Finding) [][]string {
	t := f.Trace
	head := []string{id, f.Check, f.RuleID, f.Employee, f.Period, t.Formula}
	row := func(item, name, field, value, state, source, from, to, status, rule string) []string {
		return append(append([]string(nil), head...), item, name, field, value, state, source, from, to, status, rule)
	}
	var out [][]string
	for _, o := range t.Operands {
		out = append(out, row("operand", o.Name, o.Field, o.Value, o.State, o.Source, "", "", "", ""))
	}
	for _, p := range t.Params {
		out = append(out, row("parameter", p.Key, "", strings.TrimSpace(p.Value+" "+p.Unit), "", p.Source, p.EffectiveFrom, p.EffectiveTo, p.Status, p.RuleID))
	}
	for _, st := range t.Steps {
		out = append(out, row("step", st.Label, "", st.Value, "", st.Expr, "", "", "", ""))
	}
	if r := t.Rounding; r != nil {
		out = append(out, row("rounding", r.Mode, "", fmt.Sprintf("%d decimal places", r.Precision), "", r.Stage, "", "", "", ""))
	}
	return append(out, row("result", "expected value", f.Field, t.Result, "", "", "", "", "", ""))
}
