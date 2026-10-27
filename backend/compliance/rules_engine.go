// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package compliance

import (
	"fmt"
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
	if c.e.roff[r.ID] {
		return // switched off by a rule override (settings: validation.rule_overrides)
	}
	r = c.ov(r)
	c.applyOv(r, fs)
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
		c.keepHidden(fs)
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
	c.emit(fs)
}

// unchk records why rule r could not be evaluated on some records.
func (c *vctx) unchk(r *Rule, reason string) {
	if c.e.roff[r.ID] {
		return
	}
	r = c.ov(r)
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
	f.RuleID, f.Family, f.Category, f.LegalRef = r.ID, r.Family, r.Category, r.LegalRef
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
	k := r.EffectiveFrom + "|" + r.EffectiveTo
	if v, ok := c.recsForMemo[k]; ok {
		return v // per run and effective interval; callers only read it
	}
	if c.recsForMemo == nil {
		c.recsForMemo = map[string][]*prepared{}
	}
	c.recsForMemo[k] = c.recsForSlow(r)
	return c.recsForMemo[k]
}

func (c *vctx) recsForSlow(r *Rule) []*prepared {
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
		r := c.ov(&ruleCat.Rules[i])
		if r.ImplementationStatus != "implemented" || !r.Flags.Active || !strings.HasPrefix(r.Impl, "rule") {
			continue
		}
		f := ruleImpls[r.Impl]
		if f == nil {
			c.unchk(r, "implementation "+r.Impl+" is missing from this build")
			continue
		}
		c.cur = r.Tier
		f(c, r)
	}
	c.cur = ""
}

// finishRules computes the per-rule outcomes, family and bucket summaries,
// and the owner run flags (stop-run and register blocks).
func (c *vctx) finishRules(rep *workforce.ValidationReport) {
	fams := map[string]*workforce.RuleFamilySummary{}
	cats := map[string]*workforce.RuleFamilySummary{}
	buckets := map[string]*workforce.ExceptionBucketSummary{}
	total := &workforce.RuleFamilySummary{Family: "all", Label: "All rules"}
	findingsBy := c.ruleFindings
	for i := range ruleCat.Rules {
		r := c.ov(&ruleCat.Rules[i])
		rr := c.rs[r.ID]
		o := workforce.RuleOutcome{ID: r.ID, Origin: r.Origin, Bucket: r.ExceptionBucket, Family: r.Family, Category: r.Category, Title: r.Title, Tier: r.Tier,
			LegacyCode: r.LegacyCode, LegalRef: r.LegalRef, Provenance: r.Provenance, EffectiveFrom: r.EffectiveFrom, EffectiveTo: r.EffectiveTo}
		switch {
		case r.ImplementationStatus == "payroll_engine":
			o.Status, o.Reason = workforce.RuleNotApplicable, r.StatusReason
		case c.e.roff[r.ID]:
			o.Status, o.Reason = workforce.RuleInactive, "switched off by a platform setting (validation.rule_overrides): listed, not run"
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
			case rr.evals > 0 && len(rr.skips) == 0 && len(c.unverifiedFor(r)) > 0:
				// R07.09: a pass on values not yet verified is only a partial check.
				o.Status, o.Unchecked = workforce.RulePartial, []string{"values not yet verified: " + strings.Join(c.unverifiedFor(r), "; ")}
			case rr.evals > 0 && len(rr.skips) == 0:
				o.Status = workforce.RulePassed
			case rr.evals > 0:
				o.Status = workforce.RulePartial
			case len(rr.skips) > 0:
				o.Status = workforce.RuleNotChecked
			default:
				o.Status, o.Reason = workforce.RuleNotApplicable, r.NotApplicableReason
			}
			// R07: inputs withheld or unavailable at the source are not checked,
			// never passed and never "not applicable".
			if gone := c.statedFor(r, workforce.ValueWithheld, workforce.ValueUnavailable); len(gone) > 0 {
				reason := "inputs withheld or unavailable at the source: " + strings.Join(gone, "; ")
				switch o.Status {
				case workforce.RulePassed:
					o.Status = workforce.RulePartial
				case workforce.RuleNotApplicable:
					o.Status, o.Reason = workforce.RuleNotChecked, ""
				}
				o.Unchecked = append(o.Unchecked, reason)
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
		cs := cats[r.Category]
		if cs == nil {
			cs = &workforce.RuleFamilySummary{Family: r.Category, Label: ruleCategoryLabel(r.Category)}
			cats[r.Category] = cs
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
		for _, s := range []*workforce.RuleFamilySummary{fs, cs, total} {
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
	for _, cl := range RuleCategoryLabels {
		if s := cats[cl.ID]; s != nil {
			rep.Categories = append(rep.Categories, *s)
		}
	}
	rep.RuleTotals = total
	rep.NotOnPlan, rep.PlanStatement = c.planGaps()
	for _, b := range buckets {
		rep.Buckets = append(rep.Buckets, *b)
	}
	sort.Slice(rep.Buckets, func(a, b int) bool { return rep.Buckets[a].Bucket < rep.Buckets[b].Bucket })
	rep.CatalogueVersion = ruleCat.Version

	// owner run flags: from visible and locked findings alike (a safeguard is never premium-only)
	seen := map[string]bool{}
	add := func(f workforce.Finding, visible bool) {
		r := c.ov(ruleByID[f.RuleID])
		if r == nil || f.Severity == "info" || !(r.Flags.StopRun || r.Flags.RegisterBlocking) {
			return
		}
		b := workforce.RuleBlock{RuleID: r.ID, Message: r.Title, FixHint: r.FixHint, StopRun: r.Flags.StopRun, Registers: r.Flags.RegistersBlocked,
			LocationID: f.LocationID, Period: f.Period}
		if visible {
			b.Employee, b.FindingID = f.Employee, f.ID
		}
		k := strings.Join([]string{b.RuleID, b.LocationID, b.Period, b.Employee}, "|")
		if seen[k] {
			return
		}
		seen[k] = true
		if r.Flags.StopRun {
			rep.RunBlocked = true
			rep.StopRunBy = append(rep.StopRunBy, b)
		}
		if r.Flags.RegisterBlocking {
			rep.RegisterBlocks = append(rep.RegisterBlocks, b)
		}
	}
	if c.grp == nil {
		for _, f := range c.findings {
			add(f, true)
		}
	} else {
		// grouped mode: the flagged findings were kept at emission; same order
		sort.SliceStable(c.cands, func(a, b int) bool {
			fa := workforce.Finding{Tier: c.cands[a].Tier, Period: c.cands[a].Period, LocationID: c.cands[a].LocationID, Employee: c.cands[a].Employee, Check: c.cands[a].Check}
			fb := workforce.Finding{Tier: c.cands[b].Tier, Period: c.cands[b].Period, LocationID: c.cands[b].LocationID, Employee: c.cands[b].Employee, Check: c.cands[b].Check}
			if findingLess(&fa, &fb) {
				return true
			}
			if findingLess(&fb, &fa) {
				return false
			}
			return c.cands[a].seq < c.cands[b].seq
		})
		for _, b := range c.cands {
			add(workforce.Finding{RuleID: b.RuleID, Severity: b.Severity, LocationID: b.LocationID, Period: b.Period, Employee: b.Employee, ID: b.ID}, true)
		}
	}
	for _, f := range c.hidden {
		add(f, false)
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

func ruleErr(format string, a ...any) string { return fmt.Sprintf(format, a...) }

// planGaps lists the families with rules above the report's plan, so a Free,
// Basic or Premium result states plainly what it does not cover.
func (c *vctx) planGaps() ([]workforce.PlanGap, string) {
	byFam := map[string]*workforce.PlanGap{}
	tiers := map[string]map[string]bool{}
	n := 0
	for i := range ruleCat.Rules {
		r := &ruleCat.Rules[i]
		if c.visible(r.Tier) || !r.Flags.Active || r.ImplementationStatus == "payroll_engine" {
			continue
		}
		g := byFam[r.Family]
		if g == nil {
			g = &workforce.PlanGap{Family: r.Family, Label: ruleFamilyLabel(r.Family)}
			byFam[r.Family], tiers[r.Family] = g, map[string]bool{}
		}
		g.Rules++
		tiers[r.Family][r.Tier] = true
		n++
	}
	if n == 0 {
		return nil, ""
	}
	var out []workforce.PlanGap
	var parts []string
	for _, fl := range RuleFamilyLabels {
		g := byFam[fl.ID]
		if g == nil {
			continue
		}
		for _, t := range tierOrder {
			if tiers[fl.ID][t] {
				g.Tiers = append(g.Tiers, t)
			}
		}
		out = append(out, *g)
		parts = append(parts, fmt.Sprintf("%s (%d rule%s)", g.Label, g.Rules, map[bool]string{true: "", false: "s"}[g.Rules == 1]))
	}
	plan := "this"
	for _, t := range tierOrder {
		if tierRank[t] == c.tierMax {
			plan = "the " + strings.ToUpper(t[:1]) + t[1:]
		}
	}
	return out, fmt.Sprintf("Not included on %s plan, so no result is given for them: %s — %d of %d rules. This is not a full check.", plan, strings.Join(parts, ", "), n, len(ruleCat.Rules))
}

// statedFor lists the records whose inputs to rule r carry one of the value
// states, as "field (employee period)".
func (c *vctx) statedFor(r *Rule, states ...string) []string {
	if c.unverified == nil {
		c.unverified = map[string][]string{}
		for _, p := range c.recs {
			for f, st := range p.r.ValueStates {
				c.unverified[st+"|"+f] = append(c.unverified[st+"|"+f], p.r.EmployeeCode+" "+p.r.Period)
			}
		}
	}
	if len(c.unverified) == 0 {
		return nil
	}
	var out []string
	for _, in := range r.Inputs {
		f := strings.TrimPrefix(in, "month.")
		for _, st := range states {
			for _, who := range c.unverified[st+"|"+f] {
				out = append(out, f+" ("+who+")")
			}
		}
	}
	return out
}

func (c *vctx) unverifiedFor(r *Rule) []string { return c.statedFor(r, workforce.ValueUnverified) }

// keepHidden keeps of a locked tier's findings only what the owner run
// flags read (finishRules): rule, severity, location and period, once per
// rule, location and period. The employee of a locked finding is never
// shown, so the rest is not held (a 100,000-employee month produced over a
// million locked findings).
func (c *vctx) keepHidden(fs []workforce.Finding) {
	for _, f := range fs {
		if f.RuleID == "" || f.Severity == "info" {
			continue
		}
		k := f.RuleID + "|" + f.LocationID + "|" + f.Period
		if c.hiddenSeen[k] {
			continue
		}
		if c.hiddenSeen == nil {
			c.hiddenSeen = map[string]bool{}
		}
		c.hiddenSeen[k] = true
		c.hidden = append(c.hidden, workforce.Finding{RuleID: f.RuleID, Severity: f.Severity, LocationID: f.LocationID, Period: f.Period})
	}
}

// blockCand is a flagged visible finding kept for the owner run flags when
// findings are grouped as they are emitted.
type blockCand struct {
	RuleID, Severity, LocationID, Period, Employee, ID, Tier, Check string
	seq                                                             int
}
