// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package compliance

import (
	"fmt"
	"sort"

	"interim-registers/workforce"
)

// RuleOverride changes how one catalogue rule is packaged: the plan tier it
// is shown on (decision D-020), the severity of its findings and whether it
// runs at all. It never changes what the rule checks or the legal data it
// reads; those live in the catalogue and the governed parameter registry.
// Empty fields keep the catalogue value.
type RuleOverride struct {
	Tier     string `json:"tier,omitempty"`
	Severity string `json:"severity,omitempty"`
	Active   *bool  `json:"active,omitempty"`
}

// RuleSeverities are the finding severities a rule may be given.
var RuleSeverities = []string{"critical", "error", "warning", "info"}

// Tiers lists the plan tiers in ascending order.
func Tiers() []string { return append([]string(nil), tierOrder...) }

// ValidateRuleOverrides reports, per rule id, why an override is refused.
func ValidateRuleOverrides(ov map[string]RuleOverride) map[string]string {
	errs := map[string]string{}
	for id, o := range ov {
		if _, ok := ruleByID[id]; !ok {
			errs[id] = "no rule with this id in the catalogue"
			continue
		}
		if o.Tier != "" {
			if _, ok := tierRank[o.Tier]; !ok {
				errs[id] = fmt.Sprintf("tier %q is not one of free, basic, premium, platinum", o.Tier)
				continue
			}
		}
		if o.Severity != "" && !contains(RuleSeverities, o.Severity) {
			errs[id] = fmt.Sprintf("severity %q is not one of critical, error, warning, info", o.Severity)
			continue
		}
		if o.Tier == "" && o.Severity == "" && o.Active == nil {
			errs[id] = "the override changes nothing"
		}
	}
	return errs
}

// WithRuleOverrides returns a copy of the engine that applies ov (rules
// that do not exist are ignored). The receiver is unchanged, and an empty
// map returns an engine identical to the receiver.
func (e *Engine) WithRuleOverrides(ov map[string]RuleOverride) workforce.Compliance {
	cp := *e
	cp.rov, cp.roff = nil, nil
	for id, o := range ov {
		base, ok := ruleByID[id]
		if !ok {
			continue
		}
		r := *base
		if o.Tier != "" {
			if _, ok := tierRank[o.Tier]; ok {
				r.Tier = o.Tier
			}
		}
		if o.Severity != "" && contains(RuleSeverities, o.Severity) {
			r.Severity = o.Severity
		}
		if o.Active != nil {
			r.Flags.Active = *o.Active
			if !*o.Active {
				if cp.roff == nil {
					cp.roff = map[string]bool{}
				}
				cp.roff[id] = true
			}
		}
		if cp.rov == nil {
			cp.rov = map[string]*Rule{}
		}
		cp.rov[id] = &r
	}
	return &cp
}

// ov returns the rule as this run sees it (with any override applied).
func (c *vctx) ov(r *Rule) *Rule {
	if r == nil || c.e.rov == nil {
		return r
	}
	if x := c.e.rov[r.ID]; x != nil {
		return x
	}
	return r
}

// applyOv stamps an overridden rule's tier and severity on its findings.
// Information findings stay information (they never fail a rule).
func (c *vctx) applyOv(r *Rule, fs []workforce.Finding) {
	if c.e.rov == nil || c.e.rov[r.ID] == nil {
		return
	}
	base := ruleByID[r.ID]
	for i := range fs {
		fs[i].Tier = r.Tier
		if base != nil && r.Severity != base.Severity && fs[i].Severity != "info" {
			fs[i].Severity = r.Severity
			fs[i].Blocking = r.Severity == "critical"
		}
	}
}

// RuleCountsByTierWith is RuleCountsByTier with overrides applied: rules a
// override deactivates are not counted.
func RuleCountsByTierWith(ov map[string]RuleOverride) (own map[string]int, cumulative map[string]int) {
	own, cumulative = map[string]int{}, map[string]int{}
	for _, r := range ruleCat.Rules {
		t := r.Tier
		if o, ok := ov[r.ID]; ok {
			if o.Active != nil && !*o.Active {
				continue
			}
			if _, valid := tierRank[o.Tier]; valid {
				t = o.Tier
			}
		}
		own[t]++
	}
	run := 0
	for _, t := range tierOrder {
		run += own[t]
		cumulative[t] = run
	}
	return own, cumulative
}

// RuleIDs lists every catalogue rule id in order.
func RuleIDs() []string {
	ids := ruleSortedIDs()
	sort.Strings(ids)
	return ids
}
