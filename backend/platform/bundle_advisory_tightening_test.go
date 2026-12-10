// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

import (
	"encoding/json"
	"regexp"
	"strings"
	"testing"
	"time"

	"interim-registers/render"
	"interim-registers/workforce"
)

// Free-tier criticals (ATTE-048) are register-blocking in the catalogue but
// never withhold a register: the advisory must not say they do.
func TestBundleAdvisoryWithholdingMatchesTheRegisterDecision(t *testing.T) {
	d, err := bundleAdvisoryFromSummary(loadAdvisoryFixture(t))
	if err != nil {
		t.Fatal(err)
	}
	if d.Withholding != 0 || len(d.Withheld) != 0 {
		t.Fatalf("free-tier findings reported as withholding: %d %+v", d.Withholding, d.Withheld)
	}
	for _, f := range d.Findings {
		if f.Withholds {
			t.Fatalf("finding %s marked as withholding", f.Check)
		}
	}
	if !strings.Contains(d.Marks, "No finding in this summary withholds a register") {
		t.Fatalf("marks %q", d.Marks)
	}
	doc, _, err := bundleAdvisoryHTML(d, bundleAdvisoryMeta{})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(doc), "withholds the register") {
		t.Fatal("the advisory says a free-tier finding withholds the register")
	}
}

// Findings are grouped by severity, in severity order, with counts that
// reconcile with the score block.
func TestBundleAdvisoryGroupsBySeverity(t *testing.T) {
	d, err := bundleAdvisoryFromSummary(loadAdvisoryFixture(t))
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	total := 0
	for _, g := range d.Groups {
		got = append(got, g.Severity)
		total += len(g.Findings)
		for _, f := range g.Findings {
			if f.Severity != g.Severity {
				t.Fatalf("%s finding in the %s group", f.Severity, g.Severity)
			}
		}
	}
	if strings.Join(got, ",") != "critical,error,warning" || total != len(d.Findings) {
		t.Fatalf("groups %v total %d", got, total)
	}
	if len(d.Groups[0].Findings) != d.Score.Critical || len(d.Groups[1].Findings) != d.Score.Error || len(d.Groups[2].Findings) != d.Score.Warning {
		t.Fatal("group counts do not reconcile with the score")
	}
	doc, _, err := bundleAdvisoryHTML(d, bundleAdvisoryMeta{})
	if err != nil {
		t.Fatal(err)
	}
	h := string(doc)
	for _, want := range []string{"Findings by severity: Critical 8; Error 42; Warning 3.", "Critical: 8 findings", "Error: 42 findings", "Warning: 3 findings"} {
		if !strings.Contains(h, want) {
			t.Errorf("html missing %q", want)
		}
	}
	if strings.Index(h, "Critical: 8 findings") > strings.Index(h, "Error: 42 findings") || strings.Index(h, "Error: 42 findings") > strings.Index(h, "Warning: 3 findings") {
		t.Fatal("severity groups out of order")
	}
}

func statutorySummary(t *testing.T) []byte {
	t.Helper()
	rep := workforce.ValidationReport{
		Tier: "free", Regime: "labour_code", ChecksRun: 10, ChecksPassed: 7,
		Findings: []workforce.Finding{
			{ID: "F1", Check: "REGI-098", Severity: "error", Message: "Net pay blank.", LegalRef: "Wage register formats", Employee: "E1", Period: "2026-09"},
			{ID: "F2", Check: "CHILD-001", Severity: "critical", Blocking: true, Message: "Age below 14 at joining.", LegalRef: "Child and Adolescent Labour Act 1986 s.3", Employee: "E2"},
			{ID: "F3", Check: "DQ-016", Severity: "warning", Message: "Upload note.", LegalRef: ""},
		},
		LockedByTier: map[string]int{"basic": 1, "premium": 0, "platinum": 0},
		Unchecked:    []string{},
		RegisterBlocks: []workforce.RuleBlock{
			// a basic-tier block from a locked finding: no employee, no finding id
			{RuleID: "PF-054", Message: "PF wages without basic", FixHint: "Map basic and DA.", Statutory: true, Tier: "basic", Registers: []string{"PF Register"}, LocationID: "L1", Period: "2026-09", Withholds: true},
			// a free-tier register-blocking rule: not withheld
			{RuleID: "REGI-098", Message: "Net pay blank", Tier: "free", Registers: []string{"ALL Wage Registers"}, FindingID: "F1"},
		},
	}
	b, err := json.Marshal(map[string]any{"tier": "free", "note": "Mandatory (free) checks.", "report": rep})
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// A statutory block from a locked tier is still explained, and the
// print-anyway wording follows the bundle setting.
func TestBundleAdvisoryListsWithheldRegisters(t *testing.T) {
	d, err := bundleAdvisoryFromSummary(statutorySummary(t))
	if err != nil {
		t.Fatal(err)
	}
	if len(d.Withheld) != 1 || d.Withheld[0].Title != "PF wages without basic" {
		t.Fatalf("withheld %+v", d.Withheld)
	}
	for _, f := range d.Findings {
		if f.Withholds {
			t.Fatalf("%s should not withhold (CHILD-001 stays advisory; REGI-098 is free)", f.Check)
		}
	}
	for _, pa := range []bool{false, true} {
		doc, pages, err := bundleAdvisoryHTML(d, bundleAdvisoryMeta{Period: "2026-09", PrintAnyway: pa, Prepared: time.Date(2026, 12, 9, 0, 0, 0, 0, time.UTC)})
		if err != nil {
			t.Fatal(err)
		}
		if err := render.CheckPrintableHTML(doc); err != nil {
			t.Fatal(err)
		}
		h := string(doc)
		if !strings.Contains(h, "Registers withheld") || !strings.Contains(h, "Registers: PF Register") || !strings.Contains(h, "Remediation: Map basic and DA.") || strings.Contains(h, "DA..") {
			t.Fatal("withheld register section missing")
		}
		if pa != strings.Contains(h, "produced with print anyway set") {
			t.Fatalf("print anyway %v wording wrong", pa)
		}
		if !strings.Contains(h, citationMissingNote) || !strings.Contains(h, "s.3") {
			t.Fatal("citations missing")
		}
		checkFormalFooters(t, h, pages)
	}
}

// A summary whose checks did not complete still renders an advisory that
// says so, with formal footers.
func TestBundleAdvisoryRendersWhenChecksDidNotComplete(t *testing.T) {
	raw, _ := json.Marshal(map[string]any{"tier": "free", "incomplete": true, "note": "The checks did not complete.",
		"report": workforce.ValidationReport{Tier: "free", Findings: []workforce.Finding{}, Unchecked: []string{"The mandatory checks stopped on an internal error and did not complete for this bundle scope."}}})
	d, err := bundleAdvisoryFromSummary(raw)
	if err != nil {
		t.Fatal(err)
	}
	if !d.Incomplete {
		t.Fatal("incomplete flag lost")
	}
	doc, pages, err := bundleAdvisoryHTML(d, bundleAdvisoryMeta{})
	if err != nil {
		t.Fatal(err)
	}
	h := string(doc)
	if pages < 1 || !strings.Contains(h, "Checks not completed.") || !strings.Contains(h, "Not checked") || !strings.Contains(h, "No findings were recorded") {
		t.Fatal("incomplete advisory is missing its statement")
	}
	checkFormalFooters(t, h, pages)

	// A rule that stopped is reported through ValidationReport.Incomplete.
	raw2, _ := json.Marshal(map[string]any{"tier": "free", "report": workforce.ValidationReport{Tier: "free", Incomplete: []string{"PF-054"}}})
	if d2, err := bundleAdvisoryFromSummary(raw2); err != nil || !d2.Incomplete {
		t.Fatalf("report.incomplete not honoured: %v", err)
	}
}

func checkFormalFooters(t *testing.T, h string, pages int) {
	t.Helper()
	found := regexp.MustCompile(`<div class="ft">([^<]*)</div>`).FindAllStringSubmatch(h, -1)
	if len(found) != pages {
		t.Fatalf("footers %d for %d pages", len(found), pages)
	}
	code := regexp.MustCompile(`[A-Z]{2,5}-\d{3}|FREE_|BASIC_|PREM_|bdl_`)
	for _, m := range found {
		if !regexp.MustCompile(`^Section page \d+ of \d+$`).MatchString(m[1]) || code.MatchString(m[1]) {
			t.Fatalf("footer %q", m[1])
		}
	}
}

// Register footer when the checks did not complete: formal, no codes.
func TestIncompleteRegisterFooter(t *testing.T) {
	if withIncompleteFooter("x", false) != "x" {
		t.Fatal("complete run changed the footer")
	}
	got := withIncompleteFooter(advisoryFooterLine(2, false), true)
	if got != "Prepared from data with 2 open validation observations. Refer to the Advisory Report. The validation checks for this data did not complete." {
		t.Fatal(got)
	}
	if withIncompleteFooter("", true) != advisoryIncompleteLine || regexp.MustCompile(`[A-Z]{2,5}-\d{3}`).MatchString(advisoryIncompleteLine) {
		t.Fatal("incomplete footer")
	}
}
