// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package compliance

import (
	"math/big"
	"sort"
	"strings"

	"interim-registers/workforce"
)

// Calculation traces (BRD R09.08) for the computed checks: every expected
// value a finding shows can be followed back to its operands (with record
// source, field and value state), parameters (rule id, effective dates,
// provenance), intermediate values and rounding.

// traceText returns the raw text of a canonical field of a record.
func traceText(p *prepared, field string) string {
	r := p.r
	switch field {
	case "gross":
		return r.Gross
	case "total_deductions":
		return r.TotalDeduct
	case "net_paid":
		return r.NetPaid
	case "days_payable":
		return r.DaysPayable
	case "days_worked":
		return r.DaysWorked
	case "rate_of_wages":
		return r.RateOfWages
	case "ot_hours":
		return r.OTHours
	}
	if k, ok := strings.CutPrefix(field, "earn."); ok {
		return r.Earnings[k]
	}
	if k, ok := strings.CutPrefix(field, "deduct."); ok {
		return r.Deductions[k]
	}
	return ""
}

func traceOp(p *prepared, name, field string, v *big.Rat) workforce.TraceOperand {
	val := ""
	if v != nil {
		val = money(v)
	}
	src := field
	if p.r.Source != "" {
		src = p.r.Source + " · " + field
	}
	return workforce.TraceOperand{Name: name, Field: field, Value: val, State: p.r.StateOf(field, traceText(p, field)), Source: src}
}

// traceMapOps lists every component of an earnings or deductions map.
func traceMapOps(p *prepared, prefix string, m map[string]*big.Rat) []workforce.TraceOperand {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	out := make([]workforce.TraceOperand, 0, len(keys))
	for _, k := range keys {
		out = append(out, traceOp(p, k, prefix+k, m[k]))
	}
	return out
}

func traceParam(pm Param, ruleID string) workforce.TraceParam {
	return workforce.TraceParam{Key: pm.Key, Value: pm.Value, Unit: pm.Unit, EffectiveFrom: pm.EffectiveFrom, EffectiveTo: pm.EffectiveTo,
		Status: pm.Provenance.Status, Source: pm.Provenance.Source, RuleID: ruleID}
}

// traceRounding describes a rounding policy of the params files.
func traceRounding(stage, policy string) *workforce.TraceRounding {
	switch policy {
	case "nearest_rupee_half_up":
		return &workforce.TraceRounding{Stage: stage, Mode: "half up to the rupee", Precision: 0}
	case "ceil_rupee":
		return &workforce.TraceRounding{Stage: stage, Mode: "up to the next rupee", Precision: 0}
	}
	return &workforce.TraceRounding{Stage: stage, Mode: "half up to the paisa", Precision: 2}
}

func traceStep(label, expr string, v *big.Rat) workforce.TraceStep {
	return workforce.TraceStep{Label: label, Expr: expr, Value: money(v)}
}

// ruleIDFor is the catalogue rule id behind a legacy check code.
func ruleIDFor(code string) string {
	if r := ruleByCode[code]; r != nil {
		return r.ID
	}
	return code
}

// pfTrace is the trace of the employee PF amount for each ceiling in force.
func (c *vctx) pfTrace(p *prepared, wages, pf *big.Rat, rate Param, ceilings []Param, exps []*big.Rat) *workforce.CalcTrace {
	t := &workforce.CalcTrace{Formula: "employee PF = round(employee rate × min(PF wages, wage ceiling))",
		Operands: []workforce.TraceOperand{traceOp(p, "basic", "earn.basic", p.earn["basic"]), traceOp(p, "DA", "earn.da", p.earn["da"]), traceOp(p, "PF deducted", "deduct.pf", pf)},
		Params:   []workforce.TraceParam{traceParam(rate, ruleIDFor("BASIC_PF_AMOUNT"))},
		Steps:    []workforce.TraceStep{traceStep("PF wages", "basic + DA (with the organisation's component decisions)", wages)},
		Rounding: traceRounding("final amount", rate.Rounding)}
	for i, cp := range ceilings {
		t.Params = append(t.Params, traceParam(cp, ruleIDFor("BASIC_PF_BASE")))
		base := minRat(wages, mustDec(cp.Value))
		t.Steps = append(t.Steps, traceStep("PF base at ceiling "+cp.Value, "min(PF wages, "+cp.Value+")", base), traceStep("expected PF at ceiling "+cp.Value, rate.Value+"% × base, rounded", exps[i]))
	}
	t.Result = joinMoney(exps)
	return t
}

// mwTrace is the trace of a minimum-wage comparison.
func mwTrace(p *prepared, fl mwFloorResult, formula string, ops []workforce.TraceOperand, steps []workforce.TraceStep, result *big.Rat) *workforce.CalcTrace {
	t := &workforce.CalcTrace{Formula: formula, Operands: ops,
		Params:   []workforce.TraceParam{{Key: "min_wage.monthly (" + fl.source + ")", Value: money(fl.monthly), Status: fl.prov.Status, Source: fl.prov.Source + " — " + fl.note, RuleID: "MINI-079"}},
		Steps:    append([]workforce.TraceStep{traceStep("monthly minimum", "table in force on "+p.first, fl.monthly)}, steps...),
		Rounding: &workforce.TraceRounding{Stage: "comparison with the minimum rounded half up to the paisa", Mode: "half up to the paisa", Precision: 2}, Result: money(result)}
	if fl.param != nil {
		t.Params = append(t.Params, traceParam(*fl.param, "MINI-079"))
	}
	return t
}
