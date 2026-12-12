// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package compliance

import (
	"fmt"
	"strings"
)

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
	// RegisterBlocking turns the owner register-blocking flag on or off for
	// this rule. Turning it off for a rule whose failure withholds a
	// register needs ConfirmStatutoryUnblock: without it the override is
	// dropped and the block stays.
	RegisterBlocking *bool `json:"register_blocking,omitempty"`
	// WithholdsRegister makes a failure of the rule withhold (true) or only
	// advise on (false) the registers in RegistersBlocked. Turning it on
	// needs register_blocking and a register list; turning it off for a rule
	// that withholds needs ConfirmStatutoryUnblock.
	WithholdsRegister *bool `json:"withholds_register,omitempty"`
	// RegistersBlocked replaces the registers the rule blocks. Every label
	// must be one the engine can match (RegisterLabelKnown); otherwise the
	// list is dropped.
	RegistersBlocked []string `json:"registers_blocked,omitempty"`
	// ConfirmStatutoryUnblock is the explicit flag that allows an overlay
	// to stop a register being withheld (register_blocking, withholds_register
	// or active set false on a rule that withholds).
	ConfirmStatutoryUnblock bool `json:"confirm_statutory_unblock,omitempty"`
}

// ValidateRuleOverlay checks the blocking fields of o against the embedded
// catalogue rule. The governance API refuses an overlay that fails it; the
// engine drops the offending fields (normalizeRuleOverlays).
func ValidateRuleOverlay(o RuleOverlay) error {
	r := ruleByID[strings.TrimSpace(o.ID)]
	if r == nil {
		return fmt.Errorf("unknown catalogue rule %s", o.ID)
	}
	if o.Severity != "" && !validRuleSeverity(strings.TrimSpace(o.Severity)) {
		return fmt.Errorf("severity must be info, warning, error or critical")
	}
	if o.RegistersBlocked != nil {
		if len(o.RegistersBlocked) == 0 {
			return fmt.Errorf("registers_blocked must name at least one register")
		}
		for _, l := range o.RegistersBlocked {
			if !RegisterLabelKnown(l) {
				return fmt.Errorf("registers_blocked: %q is not a register label the checks can match", l)
			}
		}
	}
	if !o.ConfirmStatutoryUnblock && ruleWithholds(r) {
		if o.RegisterBlocking != nil && !*o.RegisterBlocking {
			return fmt.Errorf("%s is a statutory register block; set confirm_statutory_unblock to turn register_blocking off", r.ID)
		}
		if o.Active != nil && !*o.Active {
			return fmt.Errorf("%s is a statutory register block; set confirm_statutory_unblock to make it inactive", r.ID)
		}
		if o.WithholdsRegister != nil && !*o.WithholdsRegister {
			return fmt.Errorf("%s withholds registers; set confirm_statutory_unblock to make it advisory", r.ID)
		}
	}
	eff := applyRuleOverlay(*r, o)
	if o.WithholdsRegister != nil && *o.WithholdsRegister {
		if eff.Flags.AdvisoryOnly {
			return fmt.Errorf("%s is an advisory-only data anomaly and cannot withhold a register", r.ID)
		}
		if !eff.Flags.RegisterBlocking {
			return fmt.Errorf("withholds_register needs register_blocking")
		}
	}
	if (o.RegisterBlocking != nil || o.RegistersBlocked != nil || o.WithholdsRegister != nil) && eff.Flags.RegisterBlocking && len(eff.Flags.RegistersBlocked) == 0 && !eff.Flags.StopRun {
		return fmt.Errorf("register_blocking needs registers_blocked: the rule names no register to block")
	}
	return nil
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
// A register_blocking=false override of a statutory block without
// confirm_statutory_unblock is dropped, and so is a registers_blocked list
// with a label the engine cannot match.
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
		if o.RegisterBlocking != nil {
			v := *o.RegisterBlocking
			o.RegisterBlocking = &v
			// A statutory block is not stopped silently: without the
			// explicit flag the override is dropped.
			if !v && !o.ConfirmStatutoryUnblock && ruleWithholds(ruleByID[id]) {
				o.RegisterBlocking = nil
			}
		}
		if o.WithholdsRegister != nil {
			v := *o.WithholdsRegister
			o.WithholdsRegister = &v
			if !v && !o.ConfirmStatutoryUnblock && ruleWithholds(ruleByID[id]) {
				o.WithholdsRegister = nil
			}
		}
		if o.RegistersBlocked != nil {
			labels := make([]string, 0, len(o.RegistersBlocked))
			ok := len(o.RegistersBlocked) > 0
			for _, l := range o.RegistersBlocked {
				l = strings.TrimSpace(l)
				if !RegisterLabelKnown(l) {
					ok = false
					break
				}
				labels = append(labels, l)
			}
			o.RegistersBlocked = nil
			if ok {
				o.RegistersBlocked = labels
			}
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
	if o.RegisterBlocking != nil {
		r.Flags.RegisterBlocking = *o.RegisterBlocking
	}
	if o.WithholdsRegister != nil {
		r.Flags.WithholdsRegister = *o.WithholdsRegister
	}
	if o.RegistersBlocked != nil {
		r.Flags.RegistersBlocked = append([]string(nil), o.RegistersBlocked...)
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
