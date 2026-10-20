// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

// Advisory workbook with calculation traces (BRD R09.08): the advisory
// report's findings and, for each computed value, its operands (source,
// field, value state), parameters (rule id, effective dates, provenance),
// intermediate values and rounding.
//
//   GET /advisory/report.xlsx?dataset_id&period   (advisory.read)

import (
	"fmt"
	"net/http"
	"strings"

	"interim-registers/workforce"
)

func (s *Server) handleAdvisoryXLSX(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	rep, e := s.buildAdvisory(a, r)
	if e != nil {
		return e
	}
	b, err := writeXLSX(advisoryTraceSheets(rep))
	if err != nil {
		return errf(http.StatusInternalServerError, "export_failed", "the workbook could not be written")
	}
	w.Header().Set("Content-Type", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="advisory-%s.xlsx"`, rep.Period))
	_, _ = w.Write(b)
	return nil
}

var advisoryTraceHeader = []string{"finding", "check", "rule_id", "employee", "period", "formula", "item", "name", "field", "value", "value_state", "source",
	"effective_from", "effective_to", "provenance_status", "item_rule_id"}

func advisoryTraceSheets(rep *advisoryReport) []xlsxSheet {
	summary := [][]string{{rep.Label}, {rep.Disclaimer}, {"Period", rep.Period}, {"Plan tier", rep.Tier}, {"Regime", rep.Regime},
		{"Dataset", fmt.Sprint(rep.Dataset["name"])}, {"Generated", rep.GeneratedAt.Format("2006-01-02 15:04 MST")}, {"Expert review", rep.ExpertState}}
	findings := [][]string{{"finding", "check", "rule_id", "category", "severity", "employee", "location_id", "period", "field", "observed", "expected", "message", "has_trace"}}
	traces := [][]string{advisoryTraceHeader}
	for i, f := range rep.findings {
		id := fmt.Sprintf("F%04d", i+1)
		findings = append(findings, []string{id, f.Check, f.RuleID, f.Category, f.Severity, f.Employee, f.LocationID, f.Period, f.Field, f.Observed, f.Expected, f.Message,
			map[bool]string{true: "yes", false: ""}[f.Trace != nil]})
		traces = append(traces, traceRows(id, f)...)
	}
	for _, sh := range [][][]string{findings, traces} {
		for _, row := range sh[1:] {
			for i := range row {
				row[i] = csvSafe(row[i])
			}
		}
	}
	return []xlsxSheet{{Name: "Summary", Rows: summary, Bold: 1}, {Name: "Findings", Rows: findings, Bold: 1}, {Name: "Calculation traces", Rows: traces, Bold: 1}}
}

// traceRows flattens one finding's trace into rows.
func traceRows(id string, f workforce.Finding) [][]string {
	t := f.Trace
	if t == nil {
		return nil
	}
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
