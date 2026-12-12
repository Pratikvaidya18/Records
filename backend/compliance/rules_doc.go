// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package compliance

import (
	"fmt"
	"sort"
	"strings"
)

// RuleDocMarkdown renders docs/research/VALIDATION_RULES.md from the
// catalogue and the owner tables (TestRuleDocs with RECORDS_UPDATE_DOCS=1).
func RuleDocMarkdown() string {
	var b strings.Builder
	esc := func(s string) string { return strings.ReplaceAll(strings.ReplaceAll(s, "|", "/"), "\n", " ") }
	b.WriteString("# Validation rules\n\n")
	b.WriteString("Generated from `backend/compliance/rules/catalogue.v1.json` by `TestRuleDocs` (run `RECORDS_UPDATE_DOCS=1 go test ./compliance -run TestRuleDocs`). Do not edit by hand.\n\n")
	own, cum := RuleCountsByTier()
	byFam := map[string]int{}
	byOrigin := map[string]int{}
	byStatus := map[string]int{}
	byProv := map[string]int{}
	for _, r := range ruleCat.Rules {
		byFam[r.Family]++
		byOrigin[r.Origin]++
		byStatus[r.ImplementationStatus]++
		byProv[r.Provenance.Status]++
	}
	fmt.Fprintf(&b, "**%d rules**: %d owner rules (canonical ids from the owner's rule workbooks) and %d Records extensions (origin `records_extension`).\n\n", len(ruleCat.Rules), byOrigin["owner"], byOrigin["records_extension"])
	b.WriteString("| Tier | Rules in the tier | Rules a plan at this tier runs |\n|---|---|---|\n")
	for _, t := range tierOrder {
		fmt.Fprintf(&b, "| %s | %d | %d |\n", t, own[t], cum[t])
	}
	b.WriteString("\n| Family | Rules |\n|---|---|\n")
	for _, f := range RuleFamilyLabels {
		fmt.Fprintf(&b, "| %s (`%s`) | %d |\n", f.Label, f.ID, byFam[f.ID])
	}
	b.WriteString("\n| Implementation status | Rules |\n|---|---|\n")
	for _, k := range ruleSortedKeys(byStatus) {
		fmt.Fprintf(&b, "| %s | %d |\n", k, byStatus[k])
	}
	b.WriteString("\n| Rule provenance status | Rules |\n|---|---|\n")
	for _, k := range ruleSortedKeys(byProv) {
		fmt.Fprintf(&b, "| %s | %d |\n", k, byProv[k])
	}
	b.WriteString(`
## Result states

Each rule reports one outcome per run: **passed** (evaluated on every applicable record, no finding above info), **failed**, **partial** (passed where it could run; other records not checked, reasons listed — not a pass), **not checked** (inputs or parameters missing, with the reason), **not applicable** (nothing in scope it applies to, with the reason), **locked** (tier above the plan: it ran, only counts are shown) or **inactive** (owner active_flag = N). Unknown, not run and unsupported never count as passed. Family and overall counts reconcile: rules = passed + failed + partial + not checked + not applicable + locked + inactive.

## Owner flags

* **stop_run_flag = Y** (INTE-001, INTE-002, MAPP-021, MAPP-023, PAYR-026): a starter failure is an anomaly. The register still prints, with a warning, and the anomaly is in the advisory report. A statutory check (Basic tier or above) with this flag still refuses the register it applies to.
* **register_blocking_flag = Y**: a failure blocks the registers in ` + "`registers_blocked`" + ` (matched to formats by Act and title, e.g. "PF Register" → EPF formats) for the affected location and period; the register is withheld only when the rule also has **withholds_register** (today only INTE-002, a missing employee name). Those rules are marked "withholds registers" below; print_anyway still prints them, with the anomalies advisory. Every other register-blocking flag is advisory: the failure is listed on the advisory and the register prints.
* **advisory_only**: a data anomaly (identity, UAN, bank, intake note). It is listed on the advisory and never withholds a register, whatever its blocking flag says.
* **Published overlays** (governance, ` + "`PUT /gov/catalogue-overrides/{ruleID}`" + `) may change active, severity, effective dates, title, fix hint, ` + "`register_blocking`" + ` and ` + "`registers_blocked`" + ` (labels the engine can match only). ` + "`withholds_register`" + ` makes a rule withhold (it needs register_blocking and a register list) or only advise. Turning off a rule that withholds registers (register_blocking, withholds_register or active false) needs ` + "`confirm_statutory_unblock: true`" + `; without it the API refuses the overlay and the engine ignores an unconfirmed register_blocking false. A published severity replaces the implementation's grading for every finding of the rule above info, legacy-coded checks included.
* **active_flag = N**: listed, not run (no rule in the catalogue today).
* **Payroll engine scope**: the owner's RETN-141..143 (PF ECR filing date, ESI challan date, PT late payment) are marked "MOVED TO PAYROLL COMPLIANCE ENGINE" in the owner's workbook and are not in the Records catalogue (they stay in owner_rules.v1.json as the owner's source).
* **Optional input columns**: SEPA-093 (Employees.fnf_status), LEAV-087 (Monthly.leave_encashment_days) and RETN-149 (Employees.gratuity_forms_filed / gratuity_forms_filed_date) are checked only when the upload's header has the column; without it they are reported not checked, never passed.
* Rules from Rule_Library_V2 only (33) have no flag columns: they run with active Y, stop N, blocking N, and their exception bucket is derived from the rule group (marked ` + "`exception_bucket_derived`" + ` in owner_rules.v1.json).

## Tier mapping

Owner integrity, payroll arithmetic, mapping, completeness, consistency, readiness, attendance and component-mapping rules (INTE, PAYR, MAPP, DATA, XDOM, REGI, ATTE, COMP, SEPA) are **Free** — mandatory checks are never premium-only. Statutory PF, ESI, payment, contract-labour and returns-readiness rules (PF, ESI, PAYM, CONT, RETN) are **Basic**. Minimum wages, PT, LWF, leave, overtime, bonus, state-specific (STAT) and risk analytics (RISK) are **Premium**. Records' Code on Wages s.2(y) restructuring rules are **Platinum**.

## Severity mapping

Owner Critical → critical (blocking), High → error, Medium → warning, Low → warning (owner severity is kept on the rule).
`)
	b.WriteString("\n## Rules\n\n| ID | Origin | Family | Bucket | Title | Tier | Severity | Flags | Legal reference | Source | Provenance | Effective | Implementation | Tests | Status |\n|---|---|---|---|---|---|---|---|---|---|---|---|---|---|---|\n")
	rules := append([]Rule(nil), ruleCat.Rules...)
	sort.SliceStable(rules, func(a, b int) bool {
		if rules[a].Origin != rules[b].Origin {
			return rules[a].Origin == "owner"
		}
		return false
	})
	for _, r := range rules {
		var fl []string
		if r.Flags.StopRun {
			fl = append(fl, "stop-run")
		}
		if r.Flags.RegisterBlocking {
			fl = append(fl, "blocks: "+strings.Join(r.Flags.RegistersBlocked, ", "))
		}
		if ruleWithholds(&r) {
			fl = append(fl, "withholds registers")
		}
		if r.Flags.AdvisoryOnly {
			fl = append(fl, "advisory-only")
		}
		if !r.Flags.Active {
			fl = append(fl, "inactive")
		}
		eff := strings.Trim(r.EffectiveFrom+" – "+r.EffectiveTo, " –")
		st := r.ImplementationStatus
		if r.StatusReason != "" {
			st += ": " + r.StatusReason
		}
		code := r.Impl
		if r.LegacyCode != "" {
			code += " (check " + r.LegacyCode + ")"
		}
		fmt.Fprintf(&b, "| %s | %s | %s | %s | %s | %s | %s | %s | %s | %s | %s | %s | %s | %s | %s |\n", r.ID, r.Origin, r.Family, esc(r.ExceptionBucket), esc(r.Title), r.Tier, r.Severity,
			esc(strings.Join(fl, "; ")), esc(r.LegalRef), esc(ruleDocSource(&r)), r.Provenance.Status, eff, esc(code), ruleDocTests(&r), esc(st))
	}
	b.WriteString("\n## Cross-map: owner rules → implementation → tests\n\nEach owner rule id with the function that implements it, the Records rules folded into it, and its tests (`backend/compliance/rules_cases_*_test.go`, table-driven, run by `TestRuleCases`; `TestRuleCoverage` enforces a passing and a failing case for every runnable rule).\n\n| Owner rule | Group | Implementation | Folded Records rules | Tests | Status |\n|---|---|---|---|---|---|\n")
	for _, r := range ruleCat.Rules {
		if r.Origin != "owner" {
			continue
		}
		tests := ruleDocTests(&r)
		st := "implemented"
		if r.ImplementationStatus != "implemented" {
			st = r.ImplementationStatus + ": " + r.StatusReason
		} else if r.Interpretation != "" {
			st += " — " + r.Interpretation
		}
		fmt.Fprintf(&b, "| %s | %s | %s | %s | %s | %s |\n", r.ID, esc(r.RuleGroup), esc(r.Impl), strings.Join(r.Folds, ", "), tests, esc(st))
	}
	b.WriteString("\n### Differences between the owner's files\n\nWhere `Latest/validation_rules.xlsx` and the Implementation workbooks differ for the same id, the Latest file is used. Fields that differ:\n\n| Rule | Fields differing (Latest wins) |\n|---|---|\n")
	for _, r := range ruleCat.Rules {
		if len(r.OwnerDifferences) == 0 {
			continue
		}
		seen := map[string]bool{}
		var fs []string
		for _, d := range r.OwnerDifferences {
			if !seen[d["field"]] {
				seen[d["field"]] = true
				fs = append(fs, d["field"])
			}
		}
		fmt.Fprintf(&b, "| %s | %s |\n", r.ID, strings.Join(fs, ", "))
	}
	b.WriteString(ruleCoverageMarkdown())
	return b.String()
}

// ruleCoverageMarkdown reports per-state coverage of the owner tables.
func ruleCoverageMarkdown() string {
	var b strings.Builder
	b.WriteString("\n## Owner tables: per-state coverage\n\nEncoded by `tools/owner_data/extract_tables.py` from the owner's workbooks (status owner_supplied_unverified; sources and sha256 in `backend/compliance/rules/SOURCE_MANIFEST.json`). Conflicting sources are all kept with a conflict id; the engine applies the lowest candidate and says so, never picking one silently.\n\n")
	b.WriteString("| State | Minimum-wage rows (periods) | Conflicting MW rows | LWF | Leave policy (EL/CL/SL, carry-forward) | NFH (fixed dates + festival) |\n|---|---|---|---|---|---|\n")
	states := map[string]bool{}
	for st := range ruleMWByST {
		states[st] = true
	}
	for _, x := range ruleLWF.States {
		states[x.State] = true
	}
	for _, x := range ruleLeave.States {
		states[x.State] = true
	}
	for _, x := range ruleNFH.States {
		states[x.State] = true
	}
	for _, st := range ruleSortedKeys(states) {
		es := ruleMWByST[ruleStateKey(st)]
		per := map[string]bool{}
		conf := 0
		for _, e := range es {
			per[e.EffectiveFrom] = true
			if e.Conflict != "" {
				conf++
			}
		}
		mw := "—"
		if len(es) > 0 {
			mw = fmt.Sprintf("%d (%s)", len(es), strings.Join(ruleSortedKeys(per), ", "))
		}
		lwf := "—"
		if cur, _ := ruleLWFFor(st); cur != nil {
			if !cur.Applicable {
				lwf = "not applicable"
			} else if cur.Employee != nil && cur.Employer != nil {
				lwf = fmt.Sprintf("%v / %v, %s", *cur.Employee, *cur.Employer, cur.Frequency)
			} else {
				lwf = cur.Frequency
			}
		}
		lv := "—"
		if l := ruleLeaveFor(st); l != nil {
			f := func(p *float64) string {
				if p == nil {
					return "NA"
				}
				return fmt.Sprint(*p)
			}
			el := f(l.EarnedLeave)
			if l.Basis == "per_days_worked" {
				el = "1 per " + l.DaysPerLeaveDay + " days"
			}
			cl, sl := f(l.CasualLeave), f(l.SickLeave)
			if l.SickOrCasual != nil {
				cl, sl = fmt.Sprintf("%v (CL or SL)", *l.SickOrCasual), "—"
			}
			ver := "Act read"
			if !l.ActVerified {
				ver = "Act not verified"
			}
			lv = fmt.Sprintf("%s/%s/%s, CF %s (%s)", el, cl, sl, f(l.CarryForwardMax), ver)
		}
		nf := "—"
		if n := ruleNFHFor(st); n != nil {
			nf = fmt.Sprintf("%s + %d", strings.Join(n.FixedDates, ", "), n.Additional)
		}
		fmt.Fprintf(&b, "| %s | %s | %d | %s | %s | %s |\n", st, mw, conf, lwf, lv, nf)
	}
	return b.String()
}

// ruleDocSource names where a rule comes from: the owner's workbook row, or
// the citation behind a Records extension.
func ruleDocSource(r *Rule) string {
	if r.Origin == "owner" {
		if f, ok := r.OwnerSource["file"].(string); ok {
			return fmt.Sprintf("%s, %v row %v", f, r.OwnerSource["sheet"], r.OwnerSource["row"])
		}
		return strings.Join(r.OwnerFiles, "; ")
	}
	return r.Provenance.Source
}

// ruleDocTests names the tests that exercise a rule. TestRuleCoverage
// requires a passing and a failing TestRuleCases entry for every active,
// implemented rule; the rest are pinned by TestRuleCatalogue.
func ruleDocTests(r *Rule) string {
	if r.ImplementationStatus == "implemented" && r.Flags.Active {
		return "TestRuleCases/" + r.ID
	}
	return "TestRuleCatalogue (status)"
}
