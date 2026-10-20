// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package compliance

import (
	"fmt"
	"os"
	"sort"
	"strings"
	"testing"
)

// The wage validation coverage document is generated from the catalogue,
// the rule cases and the owner tables so that it cannot drift from what the
// engine checks. RECORDS_UPDATE_DOCS=1 rewrites it.

const rcWageDocPath = "../../docs/research/WAGE_VALIDATION_COVERAGE.md"

// rcWageAsOf is the reference date for "VDA current"; rates in force are
// shown for the last two wage months before it.
const rcWageAsOf = "2026-10-01"

var rcWageInForce = []string{"2026-09-01", "2026-10-01"}

type rcWageArea struct {
	name   string
	rules  []string
	states string // "central" | "mw" | "vda" | "pt" | "lwf" | "nfh" | "leave"
	note   string
}

var rcWageAreas = []rcWageArea{
	{"Minimum-wage floor by state, zone, skill and schedule", []string{"MINI-079", "MINI-077", "MINI-078", "MINI-081", "STAT-103", "STAT-104", "MW-002"}, "mw",
		"Each employee's appropriate government comes from workstream P's resolver (employee mw_appropriate_government / mw_scheduled_employment, else the location's per-Act decision). Central-sphere employees are checked only against the Central Government rates (see Central sphere below). For the State: precedence: organisation MW_Rate_Master, then the owner's minimum-wage tables (zone, shops and commercial schedule, designation, skill; the lowest candidate after filtering), then the research table in params.v1.json. Both the rate of wages and the pro-rata earned basic + DA are compared. A state with no row in force is reported as \"no rate on file\" (not checked, never passed)."},
	{"VDA / minimum-wage revisions", []string{"MW-004", "MW-003"}, "vda",
		"MW-004 flags a location-period whose latest revision on file is older than the VDA cycle (6 months, engineering default); MW-003 flags a revision dated inside the wage month (pro-rate from the revision date)."},
	{"Overtime at twice the ordinary rate", []string{"OVER-091", "OVER-090", "PAY-006"}, "central",
		"Ordinary rate = (basic + DA) ÷ days in month ÷ 8 hours; OT wages ≥ 2 × rate × OT hours. Factories Act s.59, Code on Wages s.14; shops and establishments use the same multiplier unless the state Act differs."},
	{"Overtime and working-hours limits", []string{"STAT-109", "ATT-010", "ATT-011", "ATT-012", "STAT-108", "OT-004", "OT-005", "OT-006", "ATTE-052", "CHILD-003"}, "central",
		"Quarterly OT: owner limit 75 hours (Factories Act s.64 50 hours before 21 Nov 2025 shown as a warning); daily, weekly (48) and rest-interval limits from the time in/out."},
	{"Deduction limits: 50% general, 75% with co-operative society deductions", []string{"DED-001"}, "central",
		"Payment of Wages Act s.7(3); Code on Wages s.18(2). The 75% limit applies when a co-operative society deduction is present in the month."},
	{"Fines and damages", []string{"DED-002", "DED-003", "DED-004", "DED-005", "DED-006", "DED-007", "DED-008", "DED-009", "DED-010", "DED-012", "PAYR-034"}, "central",
		"Fines ≤ 3% of wages, show-cause, no fine under 15, recovery within 90 days and not by instalments; damages not above the loss recorded, backed by the registers."},
	{"Payment timing (7th / 10th day)", []string{"PAY-001", "PAYM-044", "PAYM-043", "PAY-002", "PAY-005", "DATE-008"}, "central",
		"Before 21 Nov 2025: by the 7th day (10th where 1,000 or more are employed); from the Code on Wages: by the 7th day; final wages within two working days of leaving."},
	{"Equal remuneration by gender", []string{"EQ-001", "EQ-002", "EQ-003"}, "central",
		"Same designation (location and state) and same skill category: a rate gap between genders is flagged for review (Equal Remuneration Act s.4; Code on Wages s.3)."},
	{"Bonus eligibility, minimum and maximum", []string{"BONU-089", "BON-001", "BON-003", "BON-004", "BON-005", "BON-006", "BON-007", "BON-008", "BONU-088"}, "central",
		"Eligibility: salary within ₹21,000 and at least 30 working days in the accounting year (folded BON-002; not checked unless all twelve months' days worked are supplied). 8.33%–20%, minimum ₹100, calculation ceiling (₹7,000 or the minimum wage), paid within eight months. Accounting years ending after 20 Nov 2025 are not checked: the Code on Wages thresholds are not notified in the loaded data."},
	{"PF wage base", []string{"PF-001", "PF-054", "PF-057", "PF-059", "PF-060", "PF-061", "PF-012", "COW-002"}, "central",
		"PF wages = basic + DA (capped at the ceiling in force); regular allowances left out of the base and fixed bases are flagged; COW-002 recomputes PF on the Code on Wages deemed wages."},
	{"PF ceiling straddle on 17 Sep 2026", []string{"PF-001", "PF-057"}, "central",
		"The EPF wage ceiling changes from ₹15,000 to ₹25,000 from 17 Sep 2026 (params.v1.json): a September 2026 record is flagged so the split is a deliberate decision; from October 2026 the new ceiling applies."},
	{"ESI wage base", []string{"ESI-064", "ESI-066", "ESI-068", "ESI-069", "ESI-070", "ESI-005", "ESI-006"}, "central",
		"0.75% of gross (rounded up) up to ₹21,000; continuation to the end of the contribution period; low-wage exemption; base consistent with the component master."},
	{"Leave by establishment type, per location", []string{"LEAV-082", "LEAVE-002", "LEAVE-003", "LEAV-084", "STAT-106", "STAT-107", "LEAVE-004", "LEAVE-005", "LEAV-083", "LEAVE-007"}, "leave",
		"The leave law is chosen for each location and wage period (rules_leave_regime.go): a factory follows the Factories Act 1948 ch. VIII s.79 and that state's Factories Rules (1 day of annual leave with wages per 20 days worked, 30 days carry-forward, leave due paid on leaving) and, from 21 Nov 2025, the OSH&WC Code 2020 s.32 with the same quantities; a shop or commercial establishment follows its state's Shops and Establishments Act from the owner's leave matrix (earned leave a year, carry-forward limit, encashment on leaving); a contractor site follows the type of the site and, recorded only as a contractor site, is reported as leave law not known. A company with factory and shop locations gets each location's own rule. State Factories Rules are not encoded separately: their annual-leave quantities follow s.79."},
	{"Leave encashment wages", []string{"LEAV-085", "LEAV-086", "LEAV-087", "LEAVE-007"}, "leave",
		"Encashment only on separation or the annual window, not monthly. LEAV-087 (days encashed within the balance) is not checkable: encashment days are not captured in the input template."},
	{"National and festival holiday wages", []string{"NFH-001", "ATT-014", "ATTE-051", "ATT-004"}, "nfh",
		"A notified holiday inside the period is paid (not marked absent); work on it needs double wages or a substitute holiday."},
	{"Professional tax slabs", []string{"PROF-072", "PROF-071", "PROF-073", "PT-002", "PT-003"}, "pt",
		"Slabs are sourced for Karnataka and Maharashtra only; other levying states are not checked (no slab table), states that do not levy PT are flagged when PT is deducted."},
	{"Labour welfare fund slabs", []string{"LABO-076", "LABO-074", "LABO-075", "LWF-003"}, "lwf",
		"Employee and employer contributions and the deduction months from the owner's LWF matrix (current matrix; differences with the earlier matrix are kept and flagged)."},
	{"Code on Wages s.2(y) 50% wage definition", []string{"COW-001", "COW-003", "COMP-036", "COMP-037", "COMP-038", "COMP-039", "COMP-040", "COMP-041", "COMP-042"}, "central",
		"Excluded components above 50% of total remuneration are added back to wages (Platinum); the finding links to restructuring on wages.complymgmt.ai."},
}

func rcWageCases() map[string][]rcase {
	all := append(append(append(append(append([]rcase{}, rcRcases...), rcRcases2...), rcRcases3...), rcRcases4...), rcRcasesWages...)
	m := map[string][]rcase{}
	for _, c := range all {
		m[c.rule] = append(m[c.rule], c)
	}
	return m
}

var rcCanonicalStates = []string{"Andhra Pradesh", "Arunachal Pradesh", "Assam", "Bihar", "Chhattisgarh", "Goa", "Gujarat", "Haryana", "Himachal Pradesh",
	"Jharkhand", "Karnataka", "Kerala", "Madhya Pradesh", "Maharashtra", "Manipur", "Meghalaya", "Mizoram", "Nagaland", "Odisha", "Punjab",
	"Rajasthan", "Sikkim", "Tamil Nadu", "Telangana", "Tripura", "Uttar Pradesh", "Uttarakhand", "West Bengal", "Andaman and Nicobar Islands",
	"Chandigarh", "Dadra and Nagar Haveli and Daman and Diu", "Delhi", "Jammu and Kashmir", "Ladakh", "Lakshadweep", "Puducherry"}

type rcStateCov struct {
	latest, vda, pt, lwf, nfh, leave string
	inForce                          []string
}

func rcStateCoverage(st string) rcStateCov {
	var c rcStateCov
	latest := ""
	for _, e := range ruleMWByST[ruleStateKey(st)] {
		if e.EffectiveFrom != "" && e.EffectiveFrom <= rcWageAsOf && e.EffectiveFrom > latest {
			latest = e.EffectiveFrom
		}
	}
	c.latest, c.vda = "—", "—"
	for _, d := range rcWageInForce {
		v := "no rate on file"
		if _, ok := ruleMWLookup(st, "", "", "", "", d); ok {
			v = "yes"
		}
		c.inForce = append(c.inForce, v)
	}
	if latest != "" {
		c.latest = latest
		c.vda = "current"
		if latest < ruleAddMonths(rcWageAsOf, -6) {
			c.vda = "stale (MW-004 flags)"
		}
	}
	if e, err := New(); err == nil && e.reg.HasKey("pt.slabs", st) {
		c.pt = "slabs"
	} else if ruleParamReg.HasKey("pt.levied", st) {
		c.pt = "levied, no slabs"
	} else {
		c.pt = "—"
	}
	c.lwf = "—"
	if cur, _ := ruleLWFFor(st); cur != nil {
		c.lwf = "not levied"
		if cur.Applicable {
			c.lwf = "levied (" + cur.Frequency + ")"
		}
	}
	c.nfh = "—"
	if n := ruleNFHFor(st); n != nil && len(n.FixedDates) > 0 {
		c.nfh = strings.Join(n.FixedDates, ", ")
	}
	c.leave = "—"
	if l := ruleLeaveFor(st); l != nil {
		c.leave = "yes"
	}
	return c
}

func rcStatesFor(kind string) string {
	var in []string
	for _, st := range rcCanonicalStates {
		c := rcStateCoverage(st)
		ok := false
		switch kind {
		case "central":
			return "All states and union territories (central law; thresholds in params.rules.v1.json)"
		case "mw":
			ok = c.inForce[0] == "yes" || c.inForce[1] == "yes"
		case "vda":
			ok = c.latest != "—"
		case "pt":
			ok = c.pt == "slabs"
		case "lwf":
			ok = c.lwf != "—"
		case "nfh":
			ok = c.nfh != "—"
		case "leave":
			ok = c.leave == "yes"
		}
		if ok {
			in = append(in, st)
		}
	}
	return fmt.Sprintf("%d of %d: %s (see the state table)", len(in), len(rcCanonicalStates), strings.Join(in, ", "))
}

func rcWageDoc() string {
	cases := rcWageCases()
	var b strings.Builder
	b.WriteString("# Wage validation coverage\n\n")
	b.WriteString("Generated by `TestWageCoverageDoc` (`backend/compliance/rules_wage_doc_test.go`) from the rule catalogue, the rule cases and the owner tables; do not edit by hand (`RECORDS_UPDATE_DOCS=1 go test ./compliance -run TestWageCoverageDoc`). Minimum-wage rates in force are shown for September and October 2026; \"VDA current\" is measured at " + rcWageAsOf + ".\n\n")
	b.WriteString("Every case runs in `TestRuleCases/<rule>/<case>`; `TestRuleCoverage` requires a passing and a failing case for every active, implemented rule. A rule whose inputs or tables are missing reports **not checked** with the reason; it is never counted as passed.\n\n")
	b.WriteString("## Checks\n\n")
	for _, a := range rcWageAreas {
		fmt.Fprintf(&b, "### %s\n\n%s\n\nStates covered: %s.\n\n", a.name, a.note, rcStatesFor(a.states))
		b.WriteString("| Rule | Title | Tier | Status | Test cases |\n|---|---|---|---|---|\n")
		for _, id := range a.rules {
			r, ok := ruleByID[id]
			if !ok {
				continue
			}
			var cs []string
			for _, c := range cases[id] {
				cs = append(cs, fmt.Sprintf("`%s/%s` (%s)", id, c.name, c.want))
			}
			if len(cs) == 0 {
				for _, f := range r.Folds {
					for _, c := range cases[f] {
						cs = append(cs, fmt.Sprintf("`%s/%s` (%s)", f, c.name, c.want))
					}
				}
			}
			tc := strings.Join(cs, "<br>")
			if tc == "" {
				tc = "TestRuleCatalogue (status)"
			}
			st := r.ImplementationStatus
			if r.StatusReason != "" {
				st += ": " + r.StatusReason
			}
			fmt.Fprintf(&b, "| %s | %s | %s | %s | %s |\n", id, strings.ReplaceAll(r.Title, "|", "/"), r.Tier, strings.ReplaceAll(st, "|", "/"), tc)
		}
		b.WriteString("\n")
	}
	b.WriteString("## States\n\n| State / UT | Latest MW revision on file | MW rate in force Sep 2026 | MW rate in force Oct 2026 | VDA | PT | LWF | NFH fixed dates | Leave policy |\n|---|---|---|---|---|---|---|---|---|\n")
	for _, st := range rcCanonicalStates {
		c := rcStateCoverage(st)
		fmt.Fprintf(&b, "| %s | %s | %s | %s | %s | %s | %s | %s | %s |\n", st, c.latest, c.inForce[0], c.inForce[1], c.vda, c.pt, c.lwf, c.nfh, c.leave)
	}
	b.WriteString("\n## Central sphere minimum wages\n\n" + ruleCentralMW.Note + " Tests: `MINI-079/central …` cases, `TestCentralMWAreasAndMessage`.\n\n| Scheduled employment | Periods on file (effective from) | Rows | Provenance |\n|---|---|---|---|\n")
	type cm struct {
		periods map[string]bool
		rows    int
		prov    map[string]bool
		label   string
	}
	byEmp := map[string]*cm{}
	var order []string
	for _, e := range ruleCentralMW.Entries {
		x := byEmp[e.ScheduledEmployment]
		if x == nil {
			x = &cm{periods: map[string]bool{}, prov: map[string]bool{}, label: e.EmploymentLabel}
			byEmp[e.ScheduledEmployment] = x
			order = append(order, e.ScheduledEmployment)
		}
		x.periods[e.EffectiveFrom] = true
		x.prov[e.Provenance.Status] = true
		x.rows++
	}
	for _, k := range order {
		x := byEmp[k]
		fmt.Fprintf(&b, "| %s (`%s`) | %s | %d | %s |\n", x.label, k, strings.Join(ruleSortedKeys(x.periods), ", "), x.rows, strings.Join(ruleSortedKeys(x.prov), ", "))
	}
	fmt.Fprintf(&b, "\nAreas: %s. Area A: %d cities, area B: %d cities, area C: %s. %s\n", ruleCentralMW.Areas.Source, len(ruleCentralMW.Areas.A), len(ruleCentralMW.Areas.B), ruleCentralMW.Areas.C, ruleCentralMW.Areas.Note)
	b.WriteString("\n## Leave law and holidays per state\n\nFactory locations in every state use the Factories Act s.79 (to 20 Nov 2025) and the OSH&WC Code s.32 (from 21 Nov 2025): 1 day per 20 days worked, 30 days carry-forward, leave due paid on leaving (`TestLeaveRegimeByLocation`, `LEAVE-002`, `LEAVE-003`, `LEAVE-007` cases). Shop and commercial locations use the state row below; national and festival holidays come from the owner's NFH matrix (`NFH-001`, `ATT-014`).\n\n| State / UT | S&E earned leave a year | S&E carry-forward limit | S&E encashment on leaving on file | NFH fixed dates |\n|---|---|---|---|---|\n")
	var noSE, noNFH []string
	for _, st := range rcCanonicalStates {
		l, n := ruleLeaveFor(st), ruleNFHFor(st)
		el, cf, enc, nfh := "no rule on file", "—", "—", "no list on file"
		if l != nil {
			el, cf, enc = "not stated", "not stated", "no"
			if l.EarnedLeave != nil {
				el = fmt.Sprintf("%g", *l.EarnedLeave)
				if !l.Annual {
					el += " (not an annual figure: " + strings.ReplaceAll(l.EarnedRemarks, "|", "/") + ")"
				}
			}
			if l.CarryForwardMax != nil {
				cf = fmt.Sprintf("%g days", *l.CarryForwardMax)
			}
			if strings.TrimSpace(l.Encashment) != "" {
				enc = "yes"
			}
		} else {
			noSE = append(noSE, st)
		}
		if n != nil && len(n.FixedDates) > 0 {
			nfh = strings.Join(n.FixedDates, ", ")
		} else {
			noNFH = append(noNFH, st)
		}
		fmt.Fprintf(&b, "| %s | %s | %s | %s | %s |\n", st, el, cf, enc, nfh)
	}
	fmt.Fprintf(&b, "\nShops and Establishments leave: **no rule on file** for %d states/UTs: %s. Their shop locations report LEAV-082 (leave policy unmapped) and leave rules are not checked there.\n\nNational and festival holidays: **no list on file** for %d states/UTs: %s. NFH-001 and ATT-014 report not checked there.\n", len(noSE), strings.Join(noSE, ", "), len(noNFH), strings.Join(noNFH, ", "))
	b.WriteString("\n## Gaps and not-checked conditions\n\n")
	for i, d := range rcWageInForce {
		var noRate []string
		for _, st := range rcCanonicalStates {
			if rcStateCoverage(st).inForce[i] != "yes" {
				noRate = append(noRate, st)
			}
		}
		sort.Strings(noRate)
		fmt.Fprintf(&b, "- **No minimum-wage rate in force for %s** (reported as \"no rate on file\": MINI-079 not checked, MINI-081 failed): %d states/UTs: %s.\n", d[:7], len(noRate), strings.Join(noRate, ", "))
	}
	b.WriteString("  Most rows in the owner's tables end on 30 September 2026 and the October 2026 VDA revisions are not in the owner data yet; several states' latest revision on file is 1 January 2025. Rows without a monthly rate (daily-only or partial extracts, e.g. Odisha's April 2026 rows, which carry only a daily figure of 10) are not used as a floor. Loading the current notifications into MW_Rate_Master (Masters → minimum-wage rates) makes these checkable.\n")
	b.WriteString("- **Central sphere**: no central rate on file from April 2025 to March 2026 (the October 2025 order in the owner's folder is a scanned image) and for scheduled employments other than those listed; the October 2026 VDA rests on one secondary table (basic rates and the CPI-IW move are corroborated).\n")
	b.WriteString("- **Professional tax slabs** are sourced for Karnataka and Maharashtra only; PROF-072 is not checked in other levying states.\n")
	b.WriteString("- **Bonus** for accounting years ending after 20 Nov 2025: the Code on Wages thresholds are not loaded, so bonus rules report not checked.\n")
	b.WriteString("- **Leave encashment days** (LEAV-087) are not captured by the input template.\n")
	b.WriteString("- **Overtime rate in shops and establishments** uses the central multiplier (2×); a state Act with a different rate is not modelled.\n")
	return b.String()
}

func TestWageCoverageDoc(t *testing.T) {
	doc := rcWageDoc()
	for _, a := range rcWageAreas {
		for _, id := range a.rules {
			if _, ok := ruleByID[id]; !ok {
				t.Errorf("%s: rule %s is not in the catalogue", a.name, id)
			}
		}
	}
	if os.Getenv("RECORDS_UPDATE_DOCS") == "1" {
		if err := os.WriteFile(rcWageDocPath, []byte(doc), 0o644); err != nil {
			t.Fatalf("write %s: %v", rcWageDocPath, err)
		}
		return
	}
	got, err := os.ReadFile(rcWageDocPath)
	if err != nil {
		t.Fatalf("read %s: %v (run with RECORDS_UPDATE_DOCS=1)", rcWageDocPath, err)
	}
	if string(got) != doc {
		t.Errorf("%s is out of date (run with RECORDS_UPDATE_DOCS=1)", rcWageDocPath)
	}
}
