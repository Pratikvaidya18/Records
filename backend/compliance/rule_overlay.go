// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package compliance

import "strings"

// RuleOverlay is published metadata for one existing catalogue rule.
// It cannot add a rule, an impl name, or a parameter key: those fields
// are not on this type. Empty strings leave the catalogue value unchanged.
// A nil Active leaves the catalogue active flag unchanged. Unknown rule
// ids are dropped by WithRuleOverlays. An empty Severity is unchanged;
// a Severity outside info|warning|error|critical is ignored at apply time.
type RuleOverlay struct {
	ID            string `json:"id"`
	Active        *bool  `json:"active,omitempty"`
	EffectiveFrom string `json:"effective_from,omitempty"`
	EffectiveTo   string `json:"effective_to,omitempty"`
	Title         string `json:"title,omitempty"`
	FixHint       string `json:"fix_hint,omitempty"`
	Severity      string `json:"severity,omitempty"`
}

// validRuleSeverity reports whether s is a catalogue severity.
func validRuleSeverity(s string) bool {
	switch s {
	case "info", "warning", "error", "critical":
		return true
	default:
		return false
	}
}

// normalizeRuleOverlays copies in, keeping only overlays whose id is an
// existing catalogue rule. The caller's map and bools are not aliased.
func normalizeRuleOverlays(in map[string]RuleOverlay) map[string]RuleOverlay {
	if len(in) == 0 {
		return nil
	}
	out := make(map[string]RuleOverlay, len(in))
	for id, o := range in {
		id = strings.TrimSpace(id)
		if id == "" {
			continue
		}
		if o.ID != "" && strings.TrimSpace(o.ID) != id {
			continue
		}
		if _, ok := ruleByID[id]; !ok {
			continue
		}
		o.ID = id
		o.EffectiveFrom = strings.TrimSpace(o.EffectiveFrom)
		o.EffectiveTo = strings.TrimSpace(o.EffectiveTo)
		o.Title = strings.TrimSpace(o.Title)
		o.FixHint = strings.TrimSpace(o.FixHint)
		o.Severity = strings.TrimSpace(o.Severity)
		if o.Active != nil {
			v := *o.Active
			o.Active = &v
		}
		out[id] = o
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

// applyRuleOverlay returns a copy of r with o's metadata applied.
// It does not touch impl, parameters, or the catalogue entry r was copied from.
func applyRuleOverlay(r Rule, o RuleOverlay) Rule {
	if o.Active != nil {
		r.Flags.Active = *o.Active
	}
	if o.EffectiveFrom != "" {
		r.EffectiveFrom = o.EffectiveFrom
	}
	if o.EffectiveTo != "" {
		r.EffectiveTo = o.EffectiveTo
	}
	if o.Title != "" {
		r.Title = o.Title
	}
	if o.FixHint != "" {
		r.FixHint = o.FixHint
	}
	if o.Severity != "" && validRuleSeverity(o.Severity) {
		r.Severity = o.Severity
	}
	return r
}

// catalogueRule returns r with this run's overlay applied, if any.
func (c *vctx) catalogueRule(r Rule) Rule {
	if c == nil || len(c.ruleOverlay) == 0 {
		return r
	}
	o, ok := c.ruleOverlay[r.ID]
	if !ok {
		return r
	}
	return applyRuleOverlay(r, o)
}
