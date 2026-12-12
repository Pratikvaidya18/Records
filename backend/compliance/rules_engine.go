// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package compliance

import (
	"sort"
	"strings"

	"interim-registers/workforce"
)

// ruleRun is the bookkeeping of one rule in one validation run.
type ruleRun struct {
	evals, passes, findings int
	failed                  bool
	skips                   []string
	seen                    map[string]bool
}

type ruleFunc func(c *vctx, r *Rule)

// ruleImpls maps catalogue impl names to their functions (rules_impl_*.go
// register themselves in init). A test checks that every catalogue rule
// with implementation_status "implemented" and a rule* impl is present.
var ruleImpls = map[string]ruleFunc{}

func ruleRegister(name string, f ruleFunc) {
	if _, dup := ruleImpls[name]; dup {
		panic("compliance: duplicate rule impl " + name)
	}
	ruleImpls[name] = f
}

func (c *vctx) run(r *Rule) *ruleRun {
	rr := c.rs[r.ID]
	if rr == nil {
		rr = &ruleRun{seen: map[string]bool{}}
		c.rs[r.ID] = rr
	}
	return rr
}

// eval records one evaluation of rule r (one record, employee or group).
// It passes when it produced no finding above "info". Findings of locked
// tiers are only counted.
func (c *vctx) eval(r *Rule, fs []workforce.Finding) {
	if c.ruleOverlay != nil {
		if o, ok := c.ruleOverlay[r.ID]; ok {
			eff := applyRuleOverlay(*r, o)
			if !eff.Flags.Active {
				// Published as inactive: legacy-coded checks call eval
				// directly, so the overlay is honoured here too. Nothing is
				// counted and the outcome is "inactive".
				return
			}
			if o.Severity != "" && validRuleSeverity(o.Severity) {
				resolveOverlaySeverity(fs, eff.Severity)
			}
			r = &eff
		}
	}
	rr := c.run(r)
	if !c.visible(r.Tier) {
		n := 0
		for _, f := range fs {
			if f.Severity != "info" {
				n++
			}
		}
		if n > 0 {
			rr.failed = true
		}
		rr.evals++
		rr.findings += len(fs)
		c.locked[r.Tier] += len(fs)
		c.hidden = append(c.hidden, fs...)
		return
	}
	c.runs++
	rr.evals++
	pass := true
	for i := range fs {
		ruleStamp(&fs[i], r)
		if fs[i].Severity != "info" {
			pass = false
		}
	}
	if pass {
		c.passes++
		rr.passes++
	} else {
		rr.failed = true
	}
	rr.findings += len(fs)
	c.findings = append(c.findings, fs...)
}

// resolveOverlaySeverity applies a published severity to every finding of a
// rule above info. Implementations grade some findings (an error for one
// case, a warning for a milder one); a published severity is the
// governance decision for the rule and replaces that grading. Info findings
// are review notes and stay info. Blocking follows severity as in nf.
func resolveOverlaySeverity(fs []workforce.Finding, sev string) {
	for i := range fs {
		if fs[i].Severity == "info" {
			continue
		}
		fs[i].Severity = sev
		fs[i].Blocking = sev == "critical"
	}
}

// errorReason is the not-checked reason for a check that stopped on an
// internal error. The rest of the run continues and the report is produced.
const errorReason = "this check stopped on an internal error and was not completed for this data; the other checks ran"

// guardRule runs fn for rule r and turns a panic into a not-checked reason,
// so one faulty rule cannot stop the report (or the advisory) being produced.
func (c *vctx) guardRule(r *Rule, fn func()) {
	defer func() {
		if v := recover(); v != nil {
			c.incomplete = append(c.incomplete, r.ID)
			c.unchk(r, errorReason)
		}
	}()
	fn()
}

// guardTier runs a block of legacy-coded checks the same way. A panic
// leaves the checks of that block that had not yet run unrecorded, and
// says so in the report.
func (c *vctx) guardTier(tier string, fn func()) {
	defer func() {
		if v := recover(); v != nil {
			c.incomplete = append(c.incomplete, tier)
			c.skip("some " + tier + " checks stopped on an internal error and were not completed for this data; the other checks ran")
		}
	}()
	fn()
}

// unchk records why rule r could not be evaluated on some records.
func (c *vctx) unchk(r *Rule, reason string) {
	rr := c.run(r)
	if rr.seen[reason] {
		return
	}
	rr.seen[reason] = true
	rr.skips = append(rr.skips, reason)
	if !c.visible(r.Tier) {
		return
	}
	msg := r.ID + ": " + reason
	if r.LegacyCode != "" {
		msg = reason // legacy wording kept (tests and captions quote it)
	}
	if !c.seenUnchk[msg] {
		c.seenUnchk[msg] = true
		c.unchecked = append(c.unchecked, msg)
	}
}

// useP records a parameter used by a visible rule.
func (c *vctx) useP(r *Rule, p Param) {
	if c.visible(r.Tier) {
		u := p.Use()
		k := u.Key + "@" + u.EffectiveFrom
		if !c.seenParams[k] {
			c.seenParams[k] = true
			c.params = append(c.params, u)
		}
	}
}

func ruleStamp(f *workforce.Finding, r *Rule) {
	f.RuleID, f.Family, f.LegalRef = r.ID, r.Family, r.LegalRef
	f.EffectiveFrom, f.EffectiveTo = r.EffectiveFrom, r.EffectiveTo
	if f.Rule.Source == "" {
		f.Rule = r.Provenance
	}
	if f.Remedy == "" {
		f.Remedy = r.FixHint
	}
	if f.Tier == "" {
		f.Tier = r.Tier
	}
	if f.Check == "" {
		f.Check = r.Code()
	}
}

// nf builds a finding of rule r for record p (p may be nil). sev "" uses
// the rule's severity.
func (c *vctx) nf(r *Rule, p *prepared, sev, field, observed, expected, msg string) workforce.Finding {
	if sev == "" {
		sev = r.Severity
	}
	f := workforce.Finding{Tier: r.Tier, Check: r.Code(), Severity: sev, Blocking: sev == "critical", Field: field,
		Observed: observed, Expected: expected, Message: msg, Remedy: r.FixHint, Rule: r.Provenance}
	if p != nil {
		f.Employee, f.LocationID, f.Period, f.Source = p.r.EmployeeCode, p.r.LocationID, p.r.Period, p.r.Source
	}
	ruleStamp(&f, r)
	return f
}

// nfEmp builds an employee-level finding (no period).
func (c *vctx) nfEmp(r *Rule, e *workforce.Employee, sev, field, observed, expected, msg string) workforce.Finding {
	f := c.nf(r, nil, sev, field, observed, expected, msg)
	if e != nil {
		f.Employee, f.LocationID = e.Code, e.LocationID
	}
	return f
}

// recsFor returns the records whose wage period overlaps rule r's effective interval.
func (c *vctx) recsFor(r *Rule) []*prepared {
	var out []*prepared
	for _, p := range c.recs {
		if !p.okPer {
			continue
		}
		if r.EffectiveFrom != "" && p.last < r.EffectiveFrom {
			continue
		}
		if r.EffectiveTo != "" && p.first > r.EffectiveTo {
			continue
		}
		out = append(out, p)
	}
	return out
}

// runCatalogueRules runs every implemented catalogue rule that is not part
// of the legacy tier functions.
func (c *vctx) runCatalogueRules() {
	for i := range ruleCat.Rules {
		over := c.catalogueRule(ruleCat.Rules[i])
		r := &over
		if r.ImplementationStatus != "implemented" || !r.Flags.Active || !strings.HasPrefix(r.Impl, "rule") {
			continue
		}
		f := ruleImpls[r.Impl]
		if f == nil {
			c.unchk(r, "implementation "+r.Impl+" is missing from this build")
			continue
		}
		c.cur = r.Tier
		c.guardRule(r, func() { f(c, r) })
	}
	c.cur = ""
}

// finishRules computes the per-rule outcomes, family and bucket summaries,
// and the owner run flags (stop-run and register blocks).
func (c *vctx) finishRules(rep *workforce.ValidationReport) {
	fams := map[string]*workforce.RuleFamilySummary{}
	buckets := map[string]*workforce.ExceptionBucketSummary{}
	total := &workforce.RuleFamilySummary{Family: "all", Label: "All rules"}
	findingsBy := map[string]int{}
	for _, f := range c.findings {
		findingsBy[f.RuleID]++
	}
	for i := range ruleCat.Rules {
		over := c.catalogueRule(ruleCat.Rules[i])
		r := &over
		rr := c.rs[r.ID]
		o := workforce.RuleOutcome{ID: r.ID, Origin: r.Origin, Bucket: r.ExceptionBucket, Family: r.Family, Title: r.Title, Tier: r.Tier,
			LegacyCode: r.LegacyCode, LegalRef: r.LegalRef, Provenance: r.Provenance, EffectiveFrom: r.EffectiveFrom, EffectiveTo: r.EffectiveTo,
			Severity: r.Severity, RegisterBlocking: r.Flags.RegisterBlocking, WithholdsRegister: ruleWithholds(r)}
		if _, ok := c.ruleOverlay[r.ID]; ok {
			o.Overlaid = true
		}
		switch {
		case r.ImplementationStatus == "payroll_engine":
			o.Status, o.Reason = workforce.RuleNotApplicable, r.StatusReason
		case !r.Flags.Active:
			o.Status, o.Reason = workforce.RuleInactive, "owner active_flag = N: listed, not run"
		case !c.visible(r.Tier):
			o.Status, o.Reason = workforce.RuleLocked, "part of the "+r.Tier+" tier: it ran on this data; only counts are shown on your plan"
		case r.ImplementationStatus == "not_checkable":
			o.Status, o.Unchecked = workforce.RuleNotChecked, []string{r.StatusReason}
		case r.ImplementationStatus == "not_applicable":
			o.Status, o.Reason = workforce.RuleNotApplicable, r.StatusReason
		case rr == nil:
			o.Status, o.Reason = workforce.RuleNotApplicable, r.NotApplicableReason
		default:
			o.Evaluations, o.Passed, o.Findings, o.Unchecked = rr.evals, rr.passes, findingsBy[r.ID], rr.skips
			switch {
			case rr.failed:
				o.Status = workforce.RuleFailed
			case rr.evals > 0 && len(rr.skips) == 0:
				o.Status = workforce.RulePassed
			case rr.evals > 0:
				o.Status = workforce.RulePartial
			case len(rr.skips) > 0:
				o.Status = workforce.RuleNotChecked
			default:
				o.Status, o.Reason = workforce.RuleNotApplicable, r.NotApplicableReason
			}
		}
		if o.Status == workforce.RuleNotChecked && r.ImplementationStatus == "not_checkable" {
			msg := r.ID + ": " + r.StatusReason
			if c.visible(r.Tier) && !c.seenUnchk[msg] {
				c.seenUnchk[msg] = true
				c.unchecked = append(c.unchecked, msg)
			}
		}
		rep.Rules = append(rep.Rules, o)
		fs := fams[r.Family]
		if fs == nil {
			fs = &workforce.RuleFamilySummary{Family: r.Family, Label: ruleFamilyLabel(r.Family)}
			fams[r.Family] = fs
		}
		b := buckets[r.ExceptionBucket]
		if b == nil {
			b = &workforce.ExceptionBucketSummary{Bucket: r.ExceptionBucket}
			buckets[r.ExceptionBucket] = b
		}
		b.Rules++
		b.Findings += o.Findings
		if o.Status == workforce.RuleFailed {
			b.Failed++
		}
		for _, s := range []*workforce.RuleFamilySummary{fs, total} {
			s.Rules++
			s.Findings += o.Findings
			switch o.Status {
			case workforce.RulePassed:
				s.Passed++
				s.Run++
			case workforce.RuleFailed:
				s.Failed++
				s.Run++
			case workforce.RulePartial:
				s.Partial++
				s.Run++
			case workforce.RuleNotChecked:
				s.NotChecked++
			case workforce.RuleNotApplicable:
				s.NotApplicable++
			case workforce.RuleLocked:
				s.Locked++
			case workforce.RuleInactive:
				s.Inactive++
			}
		}
	}
	for _, fl := range RuleFamilyLabels {
		if s := fams[fl.ID]; s != nil {
			rep.Families = append(rep.Families, *s)
		}
	}
	rep.RuleTotals = total
	for _, b := range buckets {
		rep.Buckets = append(rep.Buckets, *b)
	}
	sort.Slice(rep.Buckets, func(a, b int) bool { return rep.Buckets[a].Bucket < rep.Buckets[b].Bucket })
	rep.CatalogueVersion = ruleCat.Version

	// owner run flags: from visible and locked findings alike (a safeguard is never premium-only)
	seen := map[string]bool{}
	// add returns true when the finding withholds a register (it is listed
	// in register_blocks).
	add := func(f workforce.Finding, visible bool) bool {
		base := ruleByID[f.RuleID]
		if base == nil || f.Severity == "info" {
			return false
		}
		over := c.catalogueRule(*base)
		r := &over
		if !r.Flags.Active || !(r.Flags.StopRun || r.Flags.RegisterBlocking) {
			return false
		}
		b := workforce.RuleBlock{RuleID: r.ID, Message: r.Title, FixHint: r.FixHint, StopRun: r.Flags.StopRun, Statutory: statutoryTier(r.Tier), Tier: r.Tier, Registers: r.Flags.RegistersBlocked,
			LocationID: f.LocationID, Period: f.Period, Withholds: ruleWithholds(r), AdvisoryOnly: r.Flags.AdvisoryOnly}
		if visible {
			b.Employee, b.FindingID = f.Employee, f.ID
		}
		k := strings.Join([]string{b.RuleID, b.LocationID, b.Period, b.Employee}, "|")
		if seen[k] {
			return ruleWithholds(r)
		}
		seen[k] = true
		if r.Flags.StopRun {
			rep.RunBlocked = true
			rep.StopRunBy = append(rep.StopRunBy, b)
		}
		// register_blocks lists what is actually withheld: the owner's sheet
		// flags many rules register-blocking, but only withholds_register ones
		// stop a register (the rest are advisory), so listing the others made
		// the validation say "MW Registers, MW Return" blocked while all printed.
		if ruleWithholds(r) {
			rep.RegisterBlocks = append(rep.RegisterBlocks, b)
			return true
		}
		return false
	}
	// E2E e683c0d item 8: "blocking" is the review gate (a critical finding
	// must be fixed or marked reviewed before producing). Whether the
	// finding actually withholds a register is withholds_register, so a
	// critical advisory-only check (CHILD-001) is blocking=true and
	// withholds_register=false.
	for i := range c.findings {
		c.findings[i].WithholdsRegister = add(c.findings[i], true)
	}
	if len(rep.Findings) == len(c.findings) {
		copy(rep.Findings, c.findings)
	}
	for _, f := range c.hidden {
		add(f, false)
	}
}

// statutoryTier is true for a check above the starter pack. Starter
// (free) failures are anomalies: the register still prints.
func statutoryTier(tier string) bool {
	switch tier {
	case "", workforce.TierFree, "starter":
		return false
	default:
		return true
	}
}

// RegisterBlockedBy reports the register blocks that apply to a format
// entry at a location and period (bundle generation refuses those items).
func RegisterBlockedBy(blocks []workforce.RuleBlock, entry workforce.FormatEntry, locationID, period string) []workforce.RuleBlock {
	var out []workforce.RuleBlock
	for _, b := range blocks {
		if (b.LocationID != "" && b.LocationID != locationID) || (b.Period != "" && b.Period != period) {
			continue
		}
		if b.StopRun {
			out = append(out, b)
			continue
		}
		for _, label := range b.Registers {
			if registerLabelMatches(label, entry) {
				out = append(out, b)
				break
			}
		}
	}
	return out
}

// registerLabelKinds are the registers_blocked label forms that
// registerLabelMatches understands. A published overlay may only name these.
var registerLabelKinds = []string{"all", "state-specific", "state specific", "clra", "register of contractors", "contractor", "pf", "esi", "mw", "muster", "attendance", "wage slip", "wage", "leave", "advance", "overtime", "employment"}

// RegisterLabelKnown reports whether label is a registers_blocked label the
// engine can match to a register (an unknown label would block nothing).
func RegisterLabelKnown(label string) bool {
	l := strings.ToLower(strings.TrimSpace(label))
	if l == "" {
		return false
	}
	for _, k := range registerLabelKinds {
		if l == k || (k != "all" && strings.Contains(l, k)) {
			return true
		}
	}
	return false
}

// registerLabelMatches maps the owner's registers_blocked labels (e.g. "ALL",
// "PF Register", "ALL Wage Registers", "Muster Roll", "MW Registers",
// "ALL CLRA Registers") to a format entry by Act and title.
func registerLabelMatches(label string, e workforce.FormatEntry) bool {
	l := strings.ToLower(strings.TrimSpace(label))
	t := strings.ToLower(e.Title + " " + e.FormCode)
	has := func(ws ...string) bool {
		for _, w := range ws {
			if strings.Contains(t, w) {
				return true
			}
		}
		return false
	}
	switch {
	case l == "all":
		return e.Kind == "register" || e.Kind == ""
	case strings.Contains(l, "state-specific") || strings.Contains(l, "state specific"):
		return e.State != "Central"
	case strings.Contains(l, "clra"):
		return e.ActCode == "clra" || (e.ActCode == "code_oshwc" && has("contract"))
	case strings.Contains(l, "register of contractors"):
		// The principal employer's register listing its contractors (CLRA
		// Form XII and its Code equivalents), not a contractor's own
		// "Register of Workmen employed by Contractor".
		return has("register of contractors", "register of contractor ")
	case strings.Contains(l, "contractor"):
		return has("contractor")
	case strings.Contains(l, "pf"):
		return e.ActCode == "pf" || has("provident")
	case strings.Contains(l, "esi"):
		return e.ActCode == "esi" || has("esi", "accident")
	case strings.Contains(l, "mw"):
		return e.ActCode == "mw" || has("minimum wage")
	case strings.Contains(l, "muster") || strings.Contains(l, "attendance"):
		return has("muster", "attendance")
	case strings.Contains(l, "wage slip"):
		return has("wage slip", "pay slip", "wage-slip")
	case strings.Contains(l, "wage"):
		return has("wage") && !has("minimum wage")
	case strings.Contains(l, "leave"):
		return has("leave")
	case strings.Contains(l, "advance"):
		return has("advance")
	case strings.Contains(l, "overtime"):
		return has("overtime")
	case strings.Contains(l, "employment"):
		return has("employ", "workmen", "worker")
	}
	return false
}
