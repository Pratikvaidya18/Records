// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.
package platform

// RUN10 Optional advisory. A readable report built from the Premium and
// Platinum findings of the engine and, on Platinum, the Code on Wages
// restructuring analysis, for one dataset and wage period in the caller's
// scope. It is clearly labelled advisory, not legal advice, and it never
// changes or hides a mandatory finding: the mandatory blockers are counted
// with a link back to Mandatory checks. The same report prints to PDF
// through the pinned Chromium print path (render.PrintHTML, exact CSP).
// "Request a Karma advisor" is workstream C's POST /service/requests
// {type: "advisory"}; the screen calls it directly.

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"html"
	"net/http"
	"sort"
	"strings"
	"time"

	"interim-registers/compliance"
	"interim-registers/render"
	"interim-registers/workforce"
)

const advisoryLabel = "Advisory, not legal advice"
const advisoryDisclaimer = "This report is advisory and is not legal advice. It is prepared by software from the data supplied and the rules in force in this build; no expert has reviewed it unless an expert review is shown as completed. Confirm any change to pay structure or practice with your counsel. It does not change any mandatory check, and resolving the mandatory findings remains required."

func (s *Server) registerAdvisoryRoutes() {
	rt := s.router
	rt.addCap("GET", "/advisory", "advisory.read", s.handleAdvisory)
	rt.addCap("GET", "/advisory/report.pdf", "advisory.read", s.handleAdvisoryPDF)
}

type advisoryTheme struct {
	Code      string               `json:"code"`
	Tier      string               `json:"tier"`
	Title     string               `json:"title"`
	Severity  string               `json:"severity"`
	Count     int                  `json:"count"`
	Employees []string             `json:"employees"`
	Examples  []string             `json:"examples"`
	Remedy    string               `json:"remedy"`
	Rule      workforce.Provenance `json:"rule"`
}

type advisoryReport struct {
	Label       string                       `json:"label"`
	Disclaimer  string                       `json:"disclaimer"`
	Tier        string                       `json:"tier"`
	Dataset     map[string]any               `json:"dataset"`
	Period      string                       `json:"period"`
	Regime      string                       `json:"regime"`
	Locations   []string                     `json:"locations"`
	GeneratedAt time.Time                    `json:"generated_at"`
	Summary     map[string]int               `json:"summary"`
	Themes      []advisoryTheme              `json:"themes"`
	Mandatory   map[string]any               `json:"mandatory"`
	Restructure *workforce.RestructureReport `json:"restructure,omitempty"`
	Decisions   []map[string]string          `json:"classification_decisions"`
	Unchecked   []string                     `json:"unchecked"`
	Parameters  []workforce.ParamUse         `json:"parameters"`
	Assumptions []string                     `json:"assumptions"`
	ExpertState string                       `json:"expert_review"`
}

func severityRank(s string) int {
	return map[string]int{"critical": 0, "error": 1, "warning": 2, "info": 3}[s]
}

func (s *Server) buildAdvisory(a *authCtx, r *http.Request) (*advisoryReport, *apiError) {
	q := r.URL.Query()
	period := q.Get("period")
	if !validPeriod(period) {
		return nil, errf(http.StatusBadRequest, "invalid_period", "period must be YYYY-MM")
	}
	ds, locs, e := s.scopeFor(a, q.Get("dataset_id"), nil, nil)
	if e != nil {
		return nil, e
	}
	if e := s.requireTier(a.Org.ID, workforce.TierPremium); e != nil {
		return nil, e
	}
	tier, _, err := s.effectiveTier(a.Org.ID)
	if err != nil {
		return nil, repoErr(err)
	}
	if tierRank[tier] < tierRank[workforce.TierPremium] {
		tier = workforce.TierPremium
	}
	sub := filterDataset(ds, locs, []string{period})
	if len(sub.Months) == 0 {
		return nil, errf(http.StatusUnprocessableEntity, "no_records", "the dataset has no wage records for %s in your scope", period)
	}
	comp := s.compFor(a.Org.ID)
	rep, err := safeCall(func() workforce.ValidationReport { return comp.Validate(sub, locs, []string{period}, tier) })
	if err != nil {
		return nil, errf(http.StatusInternalServerError, "compliance_failed", "the checks could not be completed")
	}
	info := map[string]compliance.CheckInfo{}
	for _, c := range compliance.Catalogue {
		info[c.Code] = c
	}
	themes := map[string]*advisoryTheme{}
	mandatory := map[string]int{}
	blocking := 0
	for _, f := range rep.Findings {
		// Identity, UAN, name and bank-account checks are anomalies. They are
		// listed here and do not stop the register. Other Basic checks stay
		// mandatory and can still refuse the register they apply to.
		if f.Tier == workforce.TierBasic && !isDataAnomaly(f.Check) {
			mandatory[f.Severity]++
			if f.Blocking {
				blocking++
			}
			continue
		}
		t := themes[f.Check]
		if t == nil {
			ci := info[f.Check]
			t = &advisoryTheme{Code: f.Check, Tier: f.Tier, Title: ci.Title, Severity: f.Severity, Remedy: ci.Remedy, Rule: ci.Rule, Employees: []string{}, Examples: []string{}}
			if t.Title == "" {
				t.Title = f.Check
			}
			if t.Remedy == "" {
				t.Remedy = f.Remedy
			}
			themes[f.Check] = t
		}
		t.Count++
		if severityRank(f.Severity) < severityRank(t.Severity) {
			t.Severity = f.Severity
		}
		if f.Employee != "" && !contains(t.Employees, f.Employee) {
			t.Employees = append(t.Employees, f.Employee)
		}
		if len(t.Examples) < 4 {
			t.Examples = append(t.Examples, f.Message)
		}
	}
	out := &advisoryReport{Label: advisoryLabel, Disclaimer: advisoryDisclaimer, Tier: tier, Period: period, Regime: s.comp.Regime(period),
		Dataset:     map[string]any{"id": ds.ID, "name": ds.Name, "origin": ds.Origin, "source_hash": ds.SourceHash},
		GeneratedAt: s.now(), Summary: map[string]int{}, Themes: []advisoryTheme{}, Unchecked: rep.Unchecked, Parameters: rep.Parameters,
		Decisions:   []map[string]string{},
		ExpertState: "Not reviewed by an expert. Use “Request a Karma advisor” to ask for a review; a request is not a review."}
	for _, l := range locs {
		out.Locations = append(out.Locations, l.Name)
	}
	for _, t := range themes {
		sort.Strings(t.Employees)
		out.Themes = append(out.Themes, *t)
		out.Summary[t.Tier]++
		out.Summary["findings"] += t.Count
	}
	sort.SliceStable(out.Themes, func(i, j int) bool {
		a, b := out.Themes[i], out.Themes[j]
		if severityRank(a.Severity) != severityRank(b.Severity) {
			return severityRank(a.Severity) < severityRank(b.Severity)
		}
		if a.Count != b.Count {
			return a.Count > b.Count
		}
		return a.Code < b.Code
	})
	out.Mandatory = map[string]any{"by_severity": mandatory, "blocking": blocking,
		"note": "Employee code, name, UAN and bank-account anomalies are listed with the findings. Correct them in the file for a more accurate register. They do not stop the register. Another statutory check can still refuse its register unless you tick print anyway."}
	if tier == workforce.TierPlatinum {
		rs, err := safeCall(func() workforce.RestructureReport { return comp.Restructure(sub, period) })
		if err == nil {
			out.Restructure = &rs
		}
	}
	if list, err := s.repo.ListComponentClasses(a.Org.ID); err == nil {
		for _, c := range list {
			out.Decisions = append(out.Decisions, map[string]string{"key": c.Key, "class": c.Class, "clause": c.Clause, "note": c.Note})
		}
	}
	out.Assumptions = []string{
		"Scope: the dataset, wage period and locations shown; nothing outside them was examined.",
		"Facts are used exactly as supplied; blanks are not supplied (never zero) and checks that need them are listed as not checked.",
		"Earning components without an organisation classification use the engine's documented default treatment under s.2(y) (see Facts and classification).",
		"Statutory parameters are those in force for the period, with the sources listed below.",
	}
	return out, nil
}

func (s *Server) handleAdvisory(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	rep, e := s.buildAdvisory(a, r)
	if e != nil {
		return e
	}
	writeJSON(w, http.StatusOK, rep)
	return nil
}

// ---------- PDF ----------

// advisoryPages lays the report out on A4 portrait pages of fixed height
// with a conservative line budget, so the page count is known before
// printing (render.PrintHTML verifies it).
func advisoryPages(rep *advisoryReport, org string) []string {
	const budget = 46 // lines of ~95 characters per page body
	esc := html.EscapeString
	lines := func(s string, per int) int { return 1 + len([]rune(s))/per }
	var pages []string
	var cur strings.Builder
	used := 0
	add := func(block string, n int) {
		if used+n > budget && used > 0 {
			pages = append(pages, cur.String())
			cur.Reset()
			used = 0
		}
		cur.WriteString(block)
		used += n
	}
	add(fmt.Sprintf(`<h1>Advisory report</h1><p class="lbl">%s</p><p class="meta">%s · dataset %s · wage period %s (%s) · tier %s · prepared %s</p>`,
		esc(rep.Label), esc(org), esc(fmt.Sprint(rep.Dataset["name"])), esc(rep.Period), esc(rep.Regime), esc(rep.Tier), esc(rep.GeneratedAt.Format("2 Jan 2006 15:04 MST"))), 6)
	add(`<p class="disc">`+esc(rep.Disclaimer)+`</p>`, lines(rep.Disclaimer, 80)+1)
	add(fmt.Sprintf(`<p><b>Locations:</b> %s</p>`, esc(strings.Join(rep.Locations, ", "))), lines(strings.Join(rep.Locations, ", "), 80)+1)
	add(fmt.Sprintf(`<p><b>Statutory checks (Basic):</b> %v finding(s) that can refuse the register they apply to. Starter anomalies are listed below and do not stop the register.</p><p><b>Expert review:</b> %s</p>`,
		rep.Mandatory["blocking"], esc(rep.ExpertState)), 4)
	add(`<h2>Findings</h2>`, 2)
	if len(rep.Themes) == 0 {
		add(`<p>No Premium or Platinum findings for this scope.</p>`, 1)
	}
	for _, t := range rep.Themes {
		var b strings.Builder
		n := 3
		fmt.Fprintf(&b, `<div class="th"><h3>%s <span class="sev">%s · %s · %d</span></h3>`, esc(t.Title), esc(t.Severity), esc(t.Tier), t.Count)
		if len(t.Employees) > 0 {
			emp := strings.Join(bFirstN(t.Employees, 12), ", ")
			fmt.Fprintf(&b, `<p class="sm">Employees: %s</p>`, esc(emp))
			n += lines(emp, 95)
		}
		for _, ex := range t.Examples {
			fmt.Fprintf(&b, `<p class="sm">• %s</p>`, esc(ex))
			n += lines(ex, 90)
		}
		fmt.Fprintf(&b, `<p class="sm"><b>Suggested remediation:</b> %s</p><p class="src">Source: %s (%s)</p></div>`, esc(t.Remedy), esc(t.Rule.Source), esc(t.Rule.Status))
		n += lines(t.Remedy, 90) + lines(t.Rule.Source, 95)
		add(b.String(), n)
	}
	if rs := rep.Restructure; rs != nil {
		add(`<h2>Code on Wages restructuring (Platinum)</h2>`, 2)
		add(fmt.Sprintf(`<p class="sm">%s of %s employee(s) have excluded components above the cap; total excess %s; employer PF impact %s per month.</p>`,
			esc(rs.Summary["employees_with_excess"]), esc(rs.Summary["employees"]), esc(rs.Summary["total_excess_over_50pct"]), esc(rs.Summary["total_employer_pf_delta_per_month"])), 3)
		rows := 0
		var tb strings.Builder
		tb.WriteString(`<table><tr><th>Employee</th><th>Total</th><th>Exclusions</th><th>Excess</th><th>Wages per Code</th><th>PF delta</th></tr>`)
		for _, l := range rs.Employees {
			if l.ExcessOver50 == "0.00" {
				continue
			}
			if rows == 20 {
				break
			}
			fmt.Fprintf(&tb, `<tr><td>%s</td><td>%s</td><td>%s</td><td>%s</td><td>%s</td><td>%s</td></tr>`, esc(l.Employee), esc(l.TotalRemuneration), esc(l.Exclusions), esc(l.ExcessOver50), esc(l.WagesPerCode), esc(l.EmployerPFDelta))
			rows++
		}
		tb.WriteString(`</table>`)
		if rows > 0 {
			add(tb.String(), rows+2)
		}
		for _, c := range bFirstN(rs.Caveats, 4) {
			add(`<p class="sm">• `+esc(c)+`</p>`, lines(c, 90))
		}
	}
	if len(rep.Decisions) > 0 {
		add(`<h2>Component classification decisions used</h2>`, 2)
		for _, d := range rep.Decisions {
			t := d["key"] + ": " + strings.ReplaceAll(d["class"], "_", " ")
			if d["clause"] != "" {
				t += " (s.2(y)(" + d["clause"] + "))"
			}
			add(`<p class="sm">`+esc(t)+` — `+esc(d["note"])+`</p>`, lines(t+d["note"], 90))
		}
	}
	add(`<h2>Scope and assumptions</h2>`, 2)
	for _, x := range rep.Assumptions {
		add(`<p class="sm">• `+esc(x)+`</p>`, lines(x, 90))
	}
	if len(rep.Unchecked) > 0 {
		add(`<h2>Not checked</h2>`, 2)
		for _, x := range bFirstN(rep.Unchecked, 12) {
			add(`<p class="sm">• `+esc(x)+`</p>`, lines(x, 90))
		}
	}
	pages = append(pages, cur.String())
	return pages
}

func advisoryHTML(rep *advisoryReport, org string) ([]byte, int, error) {
	raw, _, err := render.PinnedFontFiles()
	if err != nil {
		return nil, 0, err
	}
	pages := advisoryPages(rep, org)
	var b bytes.Buffer
	b.WriteString(`<!DOCTYPE html><html lang="en"><head><meta charset="utf-8"><meta http-equiv="Content-Security-Policy" content="` + render.PrintCSP + `"><title>Advisory report</title><style>`)
	fmt.Fprintf(&b, `@font-face{font-family:"L";src:url(data:font/ttf;base64,%s)}`, base64.StdEncoding.EncodeToString(raw["LiberationSans-Regular.ttf"]))
	if bold, ok := raw["LiberationSans-Bold.ttf"]; ok {
		fmt.Fprintf(&b, `@font-face{font-family:"L";font-weight:700;src:url(data:font/ttf;base64,%s)}`, base64.StdEncoding.EncodeToString(bold))
	}
	b.WriteString(`@page p{size:595.28pt 841.89pt;margin:0}body{margin:0;font-family:"L";color:#1d2733;font-kerning:none;font-variant-ligatures:none}
.pg{page:p;width:595.28pt;height:841.89pt;overflow:hidden;break-after:page;box-sizing:border-box;padding:40pt 44pt 52pt;position:relative}
.pg:last-child{break-after:auto}
h1{font-size:18pt;margin:0 0 4pt}h2{font-size:12.5pt;margin:12pt 0 4pt;border-bottom:0.6pt solid #c9d1da;padding-bottom:2pt}h3{font-size:10.5pt;margin:8pt 0 2pt}
p{font-size:9.5pt;line-height:1.35;margin:0 0 4pt}.sm{font-size:9pt}.src{font-size:8pt;color:#5a6676}.meta{color:#5a6676;font-size:9pt}
.lbl{display:inline-block;font-weight:700;font-size:10pt;color:#8a3b12;border:1pt solid #e9a08c;padding:2pt 6pt;margin:2pt 0 6pt}
.disc{background:#fff4ee;border-left:3pt solid #e6671a;padding:5pt 7pt}.sev{font-weight:400;font-size:8.5pt;color:#5a6676}
table{border-collapse:collapse;width:100%;font-size:8.5pt}td,th{border:0.5pt solid #c9d1da;padding:2pt 4pt;text-align:left}
.ft{position:absolute;left:44pt;right:44pt;bottom:22pt;font-size:8pt;color:#5a6676;border-top:0.5pt solid #c9d1da;padding-top:4pt}
</style></head><body>`)
	for i, p := range pages {
		fmt.Fprintf(&b, `<div class="pg">%s<div class="ft">%s · Records · page %d of %d</div></div>`, p, html.EscapeString(advisoryLabel), i+1, len(pages))
	}
	b.WriteString(`</body></html>`)
	return b.Bytes(), len(pages), nil
}

func (s *Server) handleAdvisoryPDF(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	rep, e := s.buildAdvisory(a, r)
	if e != nil {
		return e
	}
	doc, n, err := advisoryHTML(rep, a.Org.Name)
	if err != nil {
		return errf(http.StatusInternalServerError, "render_failed", "the report could not be laid out")
	}
	select {
	case s.previewSem <- struct{}{}:
		defer func() { <-s.previewSem }()
	default:
		w.Header().Set("Retry-After", "5")
		return errf(http.StatusTooManyRequests, "renderer_busy", "the PDF printer is busy; try again in a few seconds")
	}
	plan := render.PrintPlan{AllowedFonts: []string{"LiberationSans"}}
	for i := 0; i < n; i++ {
		plan.Pages = append(plan.Pages, render.A4Portrait)
	}
	ctx, cancel := context.WithTimeout(r.Context(), 90*time.Second)
	defer cancel()
	pdf, _, err := render.PrintHTML(ctx, doc, plan)
	if err != nil {
		var be *render.BlockedError
		if errors.As(err, &be) {
			return errf(http.StatusServiceUnavailable, "pdf_engine_unavailable", "PDF printing is not configured on this server; read the report on screen")
		}
		return errf(http.StatusInternalServerError, "print_failed", "the report could not be printed: %s", truncate(err.Error(), 200))
	}
	s.journalAdvisoryPDF(r.Context(), a, rep, pdf)
	w.Header().Set("Content-Type", "application/pdf")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="advisory-%s-%s.pdf"`, rep.Period, a.Org.ID))
	w.Header().Set("X-Records-Note", advisoryLabel)
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(pdf)
	return nil
}
