// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package rrlib

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"sort"
	"strings"
	"sync"
	"testing"

	"interim-registers/library"
)

// go test ./rrlib -run TestCoverageFile -update rewrites coverage.v1.json and
// docs/research/COVERAGE_BY_STATE.md from the current library.
var covUpdate = flag.Bool("update", false, "rewrite coverage.v1.json and COVERAGE_BY_STATE.md")

const covMD = "../../docs/research/COVERAGE_BY_STATE.md"

var (
	covOnce   sync.Once
	covResult *Coverage
)

func covCompute(t *testing.T) *Coverage {
	t.Helper()
	covOnce.Do(func() { covResult = covComputeOnce(t) })
	if covResult == nil {
		t.Fatal("coverage not computed")
	}
	return covResult
}

func covComputeOnce(t *testing.T) *Coverage {
	t.Helper()
	l, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	cat, err := library.Load()
	if err != nil {
		t.Fatal(err)
	}
	j, err := LoadJurisdictions()
	if err != nil {
		t.Fatal(err)
	}
	return ResolveWith(l, cat.All(), j, covPrintCheck)
}

func TestCoverageFile(t *testing.T) {
	cov := covCompute(t)
	b, err := json.MarshalIndent(cov, "", " ")
	if err != nil {
		t.Fatal(err)
	}
	b = append(b, '\n')
	md := []byte(CoverageMarkdown(cov))
	if *covUpdate {
		if err := os.WriteFile("coverage.v1.json", b, 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(covMD, md, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	got, err := os.ReadFile("coverage.v1.json")
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, b) {
		t.Fatal("coverage.v1.json is stale: run go test ./rrlib -run TestCoverageFile -update")
	}
	if gotMD, err := os.ReadFile(covMD); err != nil || !bytes.Equal(gotMD, md) {
		t.Fatal("COVERAGE_BY_STATE.md is stale: run go test ./rrlib -run TestCoverageFile -update")
	}
}

// Every register obligation is accounted for exactly once, every link names
// a format of the obligation's Act, and the totals add up.
func TestCoverageIntegrity(t *testing.T) {
	cov := covCompute(t)
	l, _ := Load()
	cat, _ := library.Load()
	want := map[string]bool{}
	for _, o := range l.Obligations {
		if o.Kind == "register" {
			want[o.Key] = true
		}
	}
	seen := map[string]bool{}
	var sum CoverageTotals
	for _, it := range cov.Items {
		if !want[it.Key] || seen[it.Key] {
			t.Fatalf("item %q unknown or repeated", it.Key)
		}
		seen[it.Key] = true
		sum.add(it)
		if it.FormatID == "" {
			if it.Status != CovReview && it.Status != CovMissing {
				t.Errorf("%s: status %s without a format", it.Key, it.Status)
			}
			if it.Status == CovMissing && it.Note == "" {
				t.Errorf("%s: missing without a reason", it.Key)
			}
			continue
		}
		e, ok := cat.Get(it.FormatID)
		if !ok {
			t.Fatalf("%s: unknown format %s", it.Key, it.FormatID)
		}
		if e.ActCode != it.ActCode && e.ActCode != "eoc" {
			t.Errorf("%s (%s) linked to %s of Act %s", it.Key, it.ActCode, e.ID, e.ActCode)
		}
		if e.Regime == "labour_code" {
			t.Errorf("%s: old-law obligation linked to Labour Code format %s", it.Key, e.ID)
		}
		switch it.Status {
		case CovReady:
			if normState(e.State) != normState(it.State) || it.BoundColumns == 0 || e.Source.Origin == library.OwnerTemplateOrigin {
				t.Errorf("%s: printable_ready via %s (%s, %d bound)", it.Key, e.ID, e.State, it.BoundColumns)
			}
		case CovFallback:
			if it.RuleID == "" || normState(e.State) == normState(it.State) {
				t.Errorf("%s: fallback without rule or within jurisdiction", it.Key)
			}
		case CovOwnerTemplate:
			if e.Source.Origin != library.OwnerTemplateOrigin {
				t.Errorf("%s: owner template status on %s", it.Key, e.ID)
			}
		}
	}
	if len(seen) != len(want) || sum != cov.Totals || cov.Totals.Obligations != 1519 {
		t.Fatalf("accounted %d of %d; totals %+v vs %+v", len(seen), len(want), sum, cov.Totals)
	}
	var byState CoverageTotals
	for _, s := range cov.ByState {
		byState.Obligations += s.Obligations
		byState.Ready += s.Ready
	}
	if byState.Obligations != cov.Totals.Obligations || byState.Ready != cov.Totals.Ready {
		t.Fatalf("by-state totals %+v", byState)
	}
	// Every rule and blocked entry cites sources that carry a hash.
	for _, r := range cov.Rules {
		for _, s := range r.Sources {
			if len(cov.Citations[s].SHA256) != 64 || cov.Citations[s].URL == "" || cov.Citations[s].Retrieved == "" {
				t.Errorf("rule %s source %s incomplete", r.ID, s)
			}
		}
	}
}

func TestCoverageResolvesKnownCases(t *testing.T) {
	cov := covCompute(t)
	by := map[string]CoverageItem{}
	for _, it := range cov.Items {
		by[it.Key] = it
	}
	for key, want := range map[string]string{
		// The A&N spelling now matches the Karma pack's A&N BOCW layouts.
		"Andaman & Nicobar|BOCW|EoC Form A / Form VII|Register of Employment (BOCW)": CovReady,
		// Official Puducherry CLRA forms.
		"Puducherry|CLRA|EoC Form B / Form XVII|Wage Register (CLRA)": CovReady,
		// UT without own rules found: Central (EoC) forms, pending legal review.
		"Lakshadweep|CLRA|EoC Form B / Form XVII|Wage Register (CLRA)": CovFallback,
		// States: no Central fallback for state-sphere establishments.
		"Mizoram|CLRA|EoC Form B / Form XVII|Wage Register (CLRA)": CovOwnerTemplate,
	} {
		it, ok := by[key]
		if !ok || it.Status != want {
			t.Errorf("%s: %+v, want %s", key, it, want)
		}
	}
	if it := by["Puducherry|CLRA|EoC Form B / Form XVII|Wage Register (CLRA)"]; it.FormatID != "res-puducherry-clra-xvii-register-of-wages" {
		t.Errorf("Puducherry XVII linked to %s", it.FormatID)
	}
	if it := by["Lakshadweep|CLRA|EoC Form B / Form XVII|Wage Register (CLRA)"]; !strings.Contains(it.Method, "eoc") && !strings.HasPrefix(it.FormatID, "karma-ol-central-") {
		t.Errorf("Lakshadweep fallback %s via %s", it.FormatID, it.Method)
	}
	if it := by["Mizoram|CLRA|EoC Form B / Form XVII|Wage Register (CLRA)"]; it.CentralSphere == "" {
		t.Error("no Central form offered for central-sphere establishments")
	}
	if cov.Totals.MatcherWrong == 0 {
		t.Error("expected the matcher's act-mismatched HIGH links to be reported")
	}
}

// CoverageMarkdown renders the report (docs/research/COVERAGE_BY_STATE.md).
func CoverageMarkdown(cov *Coverage) string {
	var b strings.Builder
	w := func(f string, a ...any) { fmt.Fprintf(&b, f, a...) }
	w("# Register coverage by state and UT\n\n")
	w("Generated by `go test ./rrlib -run TestCoverageFile -update` from `backend/rrlib/coverage.v1.json`; do not edit by hand.\n")
	w("Source obligations: owner workbook *%s* (sha256 `%s`, %s), sheet REGISTER_MASTER. ", cov.Source.File, cov.Source.SHA256[:12], cov.Source.Status)
	w("Formats considered: %d (owner catalogue, Karma pack, official layouts transcribed in `catalogue.researched.v1.json`, the owner's generic v3 templates in `catalogue.ownertpl.v1.json`).\n\n", cov.Formats)
	w("Nothing here is legal verification. Old-law registers apply to wage months up to 20-11-2025 (D-015); Labour Code formats are a separate regime and are not counted.\n\n")
	w("## Statuses\n\n")
	w("| Status | Meaning |\n|---|---|\n")
	w("| printable_ready | The jurisdiction's own layout (official or owner-supplied) for the same Act and form number, with data bindings |\n")
	w("| central_form_fallback | Another jurisdiction's form under a recorded rule with cited sources (`jurisdictions.v1.json`); pending legal review |\n")
	w("| owner_generic_template | The owner's generic v3 layout for that jurisdiction; printable with bindings, but not the notified form |\n")
	w("| linked_not_printable | A layout is linked but none of its columns is bound to data (PG-17), or the renderer cannot plan it on a page (e.g. wider than A3 landscape) |\n")
	w("| review_needed | Candidates exist but none is unambiguous (or only other jurisdictions have the form) |\n")
	w("| missing | No layout; when the form text could not be obtained the reason and what was tried are given |\n\n")
	t := cov.Totals
	w("## Totals\n\n| | Before (matcher only) | After |\n|---|---:|---:|\n")
	w("| Obligations | %d | %d |\n", cov.Baseline.Obligations, t.Obligations)
	w("| printable_ready | %d (HIGH) | %d |\n", cov.Baseline.Ready, t.Ready)
	w("| central_form_fallback | 0 | %d |\n", t.Fallback)
	w("| owner_generic_template | 0 | %d |\n", t.OwnerTemplate)
	w("| linked_not_printable | — | %d |\n", t.Unbound)
	w("| review_needed | %d (REVIEW+LOW) | %d |\n", cov.Baseline.Review, t.Review)
	w("| missing | %d (NOT_FOUND) | %d |\n\n", cov.Baseline.Missing, t.Missing)
	w("Before: the resolver-queue matcher (`Index.Match`) over the owner and Karma catalogues; its HIGH status needs the form number and state to match, not the Act, and %d of its %d HIGH links point to a format of a different Act (for example a CLRA register matched to a Labour Code OSH form with the same number). Coverage requires the Act to match, so those count as review or are resolved afresh.\n\n", cov.Baseline.MatcherWrong, cov.Baseline.Ready)
	w("## By state / UT\n\n| State / UT | Obligations | Ready | Central fallback | Owner template | Not printable | Review | Missing |\n|---|---:|---:|---:|---:|---:|---:|---:|\n")
	var states []string
	for s := range cov.ByState {
		states = append(states, s)
	}
	sort.Strings(states)
	for _, s := range states {
		x := cov.ByState[s]
		w("| %s | %d | %d | %d | %d | %d | %d | %d |\n", s, x.Obligations, x.Ready, x.Fallback, x.OwnerTemplate, x.Unbound, x.Review, x.Missing)
	}
	w("\n## Jurisdiction rules\n\n")
	for _, r := range cov.Rules {
		w("- **%s** (%s → %s; Acts %s; %s): %s Sources: ", r.ID, strings.Join(r.Jurisdictions, ", "), r.UseState, strings.Join(r.Acts, ", "), r.Kind, r.Basis)
		var src []string
		for _, s := range r.Sources {
			c := cov.Citations[s]
			src = append(src, fmt.Sprintf("[%s](%s) (%s, retrieved %s, sha256 `%s`)", c.Title, c.URL, c.Publisher, c.Retrieved, c.SHA256[:12]))
		}
		w("%s.\n", strings.Join(src, "; "))
	}
	w("\n## Blocked — form text not obtainable\n\n")
	for _, x := range cov.Blocked {
		w("- %s — Acts %s: %s Tried: %s.\n", strings.Join(x.Jurisdictions, ", "), strings.Join(x.Acts, ", "), x.Reason, strings.Join(x.Tried, "; "))
	}
	w("\n## Per state × Act\n\nEach obligation with its status, method and linked format. Central-sphere: the Central form for establishments whose appropriate government is the Central Government.\n")
	byState := map[string][]CoverageItem{}
	for _, it := range cov.Items {
		byState[it.State] = append(byState[it.State], it)
	}
	for _, s := range states {
		w("\n### %s\n\n| Act | Form | Register | Status | Method | Format | Bound/cols | Central-sphere |\n|---|---|---|---|---|---|---|---|\n", s)
		for _, it := range byState[s] {
			f := it.FormatID
			if f == "" && len(it.Candidates) > 0 {
				f = "candidates: " + strings.Join(it.Candidates, ", ")
			}
			w("| %s | %s | %s | %s | %s | %s | %d/%d | %s |\n", it.ActCode, md(it.FormID), md(it.Name), it.Status, md(it.Method), md(f), it.BoundColumns, it.Columns, it.CentralSphere)
		}
	}
	return b.String()
}

func md(s string) string { return strings.ReplaceAll(s, "|", "/") }
