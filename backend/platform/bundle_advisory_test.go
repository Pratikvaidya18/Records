// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.
package platform

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"interim-registers/library"
	"interim-registers/render"
	"interim-registers/statutory"
	"interim-registers/workforce"
)

func TestBundleAdvisoryScore(t *testing.T) {
	cases := []struct {
		name                    string
		critical, errN, warning int
		info                    int
		want                    int
	}{
		{name: "none", want: 100},
		{name: "info only", info: 4, want: 100},
		{name: "one warning", warning: 1, want: 75},
		{name: "one error", errN: 1, want: 50},
		{name: "one critical", critical: 1, want: 0},
		{name: "critical and warning", critical: 1, warning: 1, want: 38}, // N=2 W=5 Max=8; 500/8=62; 100-62=38
		{name: "one of each", critical: 1, errN: 1, warning: 1, want: 42}, // N=3 W=7 Max=12; 700/12=58; 100-58=42
		{name: "fixture mix", critical: 8, errN: 42, warning: 3, want: 44},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var fs []workforce.Finding
			add := func(n int, sev string) {
				for i := 0; i < n; i++ {
					fs = append(fs, workforce.Finding{Severity: sev})
				}
			}
			add(tc.critical, "critical")
			add(tc.errN, "error")
			add(tc.warning, "warning")
			add(tc.info, "info")
			got := scoreFindings(fs)
			if got.Overall != tc.want || got.Critical != tc.critical || got.Error != tc.errN || got.Warning != tc.warning || got.Info != tc.info {
				t.Fatalf("score %+v, want overall %d", got, tc.want)
			}
			if got.Counted != tc.critical+tc.errN+tc.warning {
				t.Fatalf("N %+v", got)
			}
			if got.Counted > 0 && got.Weighted > got.Max {
				t.Fatalf("weight above the all-critical divisor: %+v", got)
			}
		})
	}
	if overall, _ := applyAdvisoryScore(500, 4); overall != 0 {
		t.Fatalf("floor %d", overall)
	}
	if overall, max := applyAdvisoryScore(0, 0); overall != 100 || max != 0 {
		t.Fatalf("empty %d %d", overall, max)
	}
}

func TestClassifyLegalRef(t *testing.T) {
	cases := []struct {
		in   string
		want citationClass
	}{
		{"Income-tax Act 1961 s.139A (PAN format)", citationStatute},
		{"EPF Scheme 1952 para 36B (UAN)", citationStatute},
		{"Code on Wages 2019 s.15 (bank payment); wage register formats", citationStatute},
		{"Payment of Wages Act 1936 s.13A; Code on Wages 2019 s.50", citationStatute},
		{"Section 15 of the Code on Wages", citationStatute},
		{"Employee register formats (mobile)", citationRegister},
		{"Muster roll formats", citationRegister},
		{"Employee register (address column)", citationRegister},
		{"PF/gratuity nomination registers", citationRegister},
		{"Muster roll", citationRegister},
		{"Hours of work register", citationRegister},
		{"Minimum Wages Act 1948", citationEnactment},
		{"Records data integrity", citationLabel},
		{"", citationMissing},
		{"   ", citationMissing},
	}
	for _, tc := range cases {
		if got := classifyLegalRef(tc.in); got != tc.want {
			t.Errorf("%q: got %s, want %s", tc.in, got, tc.want)
		}
	}
}

func loadAdvisoryFixture(t *testing.T) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("testdata", "validation-summary-bdl_9946e581e3586402523fa0f4.json"))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestBundleAdvisoryFixtureMapping(t *testing.T) {
	d, err := bundleAdvisoryFromSummary(loadAdvisoryFixture(t))
	if err != nil {
		t.Fatal(err)
	}
	if d.Tier != "free" || d.Regime != "labour_code" || d.ChecksRun != 371 || d.ChecksPassed != 318 {
		t.Fatalf("scope %+v", d)
	}
	if d.Score.Overall != 44 || d.Score.Critical != 8 || d.Score.Error != 42 || d.Score.Warning != 3 || d.Score.Counted != 53 {
		t.Fatalf("score %+v", d.Score)
	}
	wantArith := "N = 53. W = 4 x 8 + 2 x 42 + 1 x 3 = 119. 4 x N = 212. 119 x 100 / 212 = 56. Score = 100 - 56 = 44."
	if d.Score.arithmetic() != wantArith {
		t.Fatalf("arithmetic %q", d.Score.arithmetic())
	}
	if len(d.Findings) != 53 {
		t.Fatalf("findings %d", len(d.Findings))
	}
	if d.Amber != 3 || d.Red != 50 || d.Blocking != 8 {
		t.Fatalf("marks counts amber %d red %d blocking %d", d.Amber, d.Red, d.Blocking)
	}
	locked := map[string]int{}
	for _, tC := range d.Locked {
		locked[tC.Tier] = tC.Count
	}
	if locked["basic"] != 26 || locked["premium"] != 6 || locked["platinum"] != 0 || len(d.Locked) != 3 {
		t.Fatalf("locked %+v", d.Locked)
	}
	if d.Locked[0].Tier != "basic" || d.Locked[1].Tier != "premium" || d.Locked[2].Tier != "platinum" {
		t.Fatalf("locked order %+v", d.Locked)
	}
	if !strings.Contains(d.Coverage, "free tier") || !strings.Contains(d.Coverage, "basic 26") || !strings.Contains(d.Coverage, "premium 6") || !strings.Contains(d.Coverage, "platinum 0") {
		t.Fatalf("coverage %s", d.Coverage)
	}
	if !strings.Contains(d.Coverage, "not the premium advisory") || !strings.Contains(d.Marks, "Amber: 3") || !strings.Contains(d.Marks, "Red: 50") {
		t.Fatalf("marks %s", d.Marks)
	}
	kinds := map[citationClass]int{}
	for _, f := range d.Findings {
		if strings.TrimSpace(f.LegalRef) == "" || f.Citation == citationMissing {
			t.Fatalf("finding without a citation: %+v", f)
		}
		kinds[f.Citation]++
	}
	if kinds[citationStatute] != 32 || kinds[citationRegister] != 20 || kinds[citationLabel] != 1 || kinds[citationEnactment] != 0 {
		t.Fatalf("citation kinds %v", kinds)
	}
	first, last := d.Findings[0], d.Findings[len(d.Findings)-1]
	if first.Check != "ATTE-048" || first.Severity != "critical" || first.Employee != "D001" || !first.Blocking {
		t.Fatalf("first finding %+v", first)
	}
	if last.Check != "DATA-125" || last.Severity != "warning" || last.LegalRef != "Hours of work register" || last.Citation != citationRegister {
		t.Fatalf("last finding %+v", last)
	}
	// A section citation that also names a register stays a statute citation.
	var bank bundleAdvisoryFinding
	for _, f := range d.Findings {
		if f.Check == "INTE-013" {
			bank = f
			break
		}
	}
	if bank.Citation != citationStatute || !strings.Contains(bank.LegalRef, "s.15") {
		t.Fatalf("bank citation %+v", bank)
	}
	var label bundleAdvisoryFinding
	for _, f := range d.Findings {
		if f.Check == "XDOM-132" {
			label = f
			break
		}
	}
	if label.Citation != citationLabel || label.LegalRef != "Records data integrity" {
		t.Fatalf("label citation %+v", label)
	}
	if len(d.Unchecked) != 3 {
		t.Fatalf("unchecked %d", len(d.Unchecked))
	}
}

func TestBundleAdvisoryHTML(t *testing.T) {
	d, err := bundleAdvisoryFromSummary(loadAdvisoryFixture(t))
	if err != nil {
		t.Fatal(err)
	}
	meta := bundleAdvisoryMeta{BundleID: "bdl_9946e581e3586402523fa0f4", Period: "2026-09", Prepared: time.Date(2026, 12, 7, 0, 0, 0, 0, time.UTC)}
	doc, pages, err := bundleAdvisoryHTML(d, meta)
	if err != nil {
		t.Fatal(err)
	}
	if pages < 2 {
		t.Fatalf("pages %d", pages)
	}
	if err := render.CheckPrintableHTML(doc); err != nil {
		t.Fatal(err)
	}
	htmlDoc := string(doc)
	parts := strings.Split(htmlDoc, `<div class="pg">`)
	if len(parts) != pages+1 {
		t.Fatalf("page divs %d for %d pages", len(parts)-1, pages)
	}
	if !strings.Contains(parts[1], "SEVERITY SCORE") || !strings.Contains(parts[1], ">44<") || !strings.Contains(parts[1], "Score = 100 - 56 = 44.") {
		t.Fatal("the score is not on the first page")
	}
	if !strings.Contains(parts[1], "Critical") || !strings.Contains(parts[1], "Amber") || !strings.Contains(parts[1], "basic 26") {
		t.Fatal("counts or coverage missing from the first page")
	}
	for _, want := range []string{
		"COMPLY RECORDS", "REGISTER ADVISORY", "READ THIS FIRST", "ComplyMgmt.ai",
		bundleAdvisoryFormula, "4 x N is the weight if every counted finding were critical",
		"Locked by tier:", "premium 6", "platinum 0", "371 checks were run and 318 passed",
		citationRegisterNote, citationLabelNote, "Records data integrity",
		"Muster roll formats. <span class=\"notstatute\">" + citationRegisterNote,
		"Income-tax Act 1961 s.139A (PAN format)", "What to do next", "Not checked",
		"&lt;=",
		// O-07b: "Not checked" prints the check's title, not its rule code.
		advisoryCheckTitle("MAPP-022") + " - not checkable in this build",
	} {
		if !strings.Contains(htmlDoc, want) {
			t.Errorf("html missing %q", want)
		}
	}
	if codes := advisoryInlineCode.FindAllString(htmlDoc, -1); len(codes) > 0 {
		t.Errorf("O-07b: raw internal rule codes printed in the advisory: %v", codes)
	}
	if strings.Contains(htmlDoc, "≤") || strings.Contains(htmlDoc, "\u2013") {
		t.Fatal("unprintable punctuation left in the HTML")
	}
	if strings.Count(htmlDoc, citationRegisterNote) != 20 || strings.Count(htmlDoc, citationLabelNote) != 1 {
		t.Fatalf("citation notes register %d label %d", strings.Count(htmlDoc, citationRegisterNote), strings.Count(htmlDoc, citationLabelNote))
	}
	if strings.Count(htmlDoc, "It is not a statute section.") != 21 {
		t.Fatalf("statute-section notes %d", strings.Count(htmlDoc, "It is not a statute section."))
	}
	// The bank-payment citation names a register and a section. It must stay unmarked.
	if strings.Contains(htmlDoc, "wage register formats") && strings.Count(htmlDoc, "s.15") != 8 {
		t.Fatalf("s.15 count %d", strings.Count(htmlDoc, "s.15"))
	}
	foot := regexp.MustCompile(`<div class="ft">([^<]*)</div>`)
	found := foot.FindAllStringSubmatch(htmlDoc, -1)
	if len(found) != pages {
		t.Fatalf("footers %d", len(found))
	}
	for _, m := range found {
		if !regexp.MustCompile(`^Section page \d+ of \d+$`).MatchString(m[1]) {
			t.Fatalf("footer %q", m[1])
		}
		for _, code := range []string{"DATA-", "INTE-", "ATTE-", "bdl_", "free", "Chromium"} {
			if strings.Contains(m[1], code) {
				t.Fatalf("footer carries %q: %q", code, m[1])
			}
		}
	}
	if strings.Contains(htmlDoc, "<script") || strings.Contains(htmlDoc, "javascript:") {
		t.Fatal("script in advisory html")
	}
}

func TestBundleAdvisoryEscapesFindingText(t *testing.T) {
	raw := []byte(`{"note":"Mandatory checks.","tier":"free","report":{"tier":"free","checks_run":1,"checks_passed":0,"findings":[{"check":"DATA-1","severity":"error","message":"<script>alert(1)</script>","legal_ref":"Muster roll","remedy":"Fix & resend"}],"locked_by_tier":{"basic":2}}}`)
	d, err := bundleAdvisoryFromSummary(raw)
	if err != nil {
		t.Fatal(err)
	}
	if d.Findings[0].Citation != citationRegister || d.Score.Overall != 50 || d.Locked[0].Count != 2 {
		t.Fatalf("%+v score %+v", d.Findings[0], d.Score)
	}
	doc, _, err := bundleAdvisoryHTML(d, bundleAdvisoryMeta{})
	if err != nil {
		t.Fatal(err)
	}
	if err := render.CheckPrintableHTML(doc); err != nil {
		t.Fatal(err)
	}
	htmlDoc := string(doc)
	if strings.Contains(htmlDoc, "<script>") || !strings.Contains(htmlDoc, "&lt;script&gt;") || !strings.Contains(htmlDoc, "Fix &amp; resend") {
		t.Fatal("finding text was not escaped")
	}
}

func pinSampleChromium(t *testing.T) {
	t.Helper()
	if os.Getenv("RECORDS_WRITE_ADVISORY_SAMPLE") != "1" {
		t.Skip("set RECORDS_WRITE_ADVISORY_SAMPLE=1 and RECORDS_CHROMIUM_PATH to write docs/samples")
	}
	chrome := os.Getenv("RECORDS_CHROMIUM_PATH")
	if chrome == "" {
		t.Fatal("RECORDS_CHROMIUM_PATH is required")
	}
	if os.Getenv("RECORDS_CHROMIUM_SHA256") == "" {
		f, err := os.Open(chrome)
		if err != nil {
			t.Fatal(err)
		}
		h := sha256.New()
		if _, err := io.Copy(h, f); err != nil {
			f.Close()
			t.Fatal(err)
		}
		f.Close()
		t.Setenv("RECORDS_CHROMIUM_SHA256", hex.EncodeToString(h.Sum(nil)))
	}
	t.Setenv("RECORDS_PDF_ENGINE", "chromium")
	t.Setenv("RECORDS_CHROMIUM_PATH", chrome)
}

func TestWriteBundleAdvisorySample(t *testing.T) {
	pinSampleChromium(t)
	d, err := bundleAdvisoryFromSummary(loadAdvisoryFixture(t))
	if err != nil {
		t.Fatal(err)
	}
	meta := bundleAdvisoryMeta{BundleID: "bdl_9946e581e3586402523fa0f4", Period: "2026-09", Prepared: time.Date(2026, 12, 7, 0, 0, 0, 0, time.UTC)}
	doc, pages, err := bundleAdvisoryHTML(d, meta)
	if err != nil {
		t.Fatal(err)
	}
	pdf, _, err := render.PrintHTML(context.Background(), doc, advisoryPrintPlan(pages))
	if err != nil {
		var be *render.BlockedError
		if errors.As(err, &be) {
			t.Fatalf("print blocked: %+v", be.Blockers)
		}
		t.Fatal(err)
	}
	if !strings.HasPrefix(string(pdf), "%PDF") {
		t.Fatal("not a pdf")
	}
	out := filepath.Join("..", "..", "docs", "samples", "bundle-advisory-bdl_9946e581e3586402523fa0f4.pdf")
	if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(out, pdf, 0o644); err != nil {
		t.Fatal(err)
	}
	t.Logf("wrote %s (%d bytes, %d pages)", out, len(pdf), pages)
}

// TestWriteRegisterFooterSample prints Form I, a wages register that previously
// carried only the Karma page line, with N taken from the same validation
// summary as the advisory sample.
func TestWriteRegisterFooterSample(t *testing.T) {
	pinSampleChromium(t)
	env, err := parseBundleSummary(loadAdvisoryFixture(t))
	if err != nil {
		t.Fatal(err)
	}
	const loc = "loc_17099f9ed4d22938c92f5356"
	n := observationCount(env.Report.Findings, loc, "2026-09")
	line := advisoryFooterLine(n, false)
	lib, err := library.Load()
	if err != nil {
		t.Fatal(err)
	}
	entry, ok := lib.Get("karma-lc-telangana-code-wages-i-register-of-wages-overtime-fine-deductio")
	if !ok {
		t.Fatal("Form I missing")
	}
	req := workforce.RenderRequest{
		Entry: entry, Org: workforce.Org{Name: "Sample establishment"},
		Location: workforce.Location{ID: loc, Name: "Sample site", State: "Telangana", City: "Hyderabad"},
		Period:   "2026-09", Status: line, PreparedAt: time.Date(2026, 12, 7, 0, 0, 0, 0, time.UTC),
		Employees: []workforce.Employee{{Code: "D001", Name: "Asha Synthetic", FatherOrSpouse: "Parent of D001", Gender: "F", DOJ: "2024-04-01", Designation: "Helper", LocationID: loc}},
		Months: []workforce.MonthRecord{{
			EmployeeCode: "D001", LocationID: loc, Period: "2026-09", RateOfWages: "18000.00", RateBasis: "monthly",
			DaysPayable: "26", DaysWorked: "25", Gross: "18000.00", TotalDeduct: "1800.00", NetPaid: "16200.00", PaymentDate: "2026-10-07",
			Earnings: map[string]string{"basic": "12000.00", "da": "3000.00"}, Deductions: map[string]string{"pf": "1800.00"},
		}},
	}
	formats, err := filepath.Abs(filepath.Join("..", "..", "formats", "source"))
	if err != nil {
		t.Fatal(err)
	}
	rend := statutory.New(statutory.Config{FormatsDir: formats, SkipXLSX: true})
	res, err := rend.Render(context.Background(), req)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(string(res.PDF), "%PDF") {
		t.Fatal("not a pdf")
	}
	out := filepath.Join("..", "..", "docs", "samples", "register-footer-form-i-observations-53.pdf")
	if n != 53 {
		out = filepath.Join("..", "..", "docs", "samples", "register-footer-form-i.pdf")
	}
	if err := os.WriteFile(out, res.PDF, 0o644); err != nil {
		t.Fatal(err)
	}
	t.Logf("wrote %s (%d bytes, %d pages) N=%d", out, len(res.PDF), res.Pages, n)
}
