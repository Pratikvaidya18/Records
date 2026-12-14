// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.
package platform

// Bundle advisory.
//
// GET /advisory/report.pdf stays the separate, premium-gated report. This
// file is the mandatory (free) summary already written into the bundle as
// validation-summary.json, set out in the same letterhead and printed with
// render.PrintHTML (pinned headless Chromium). LibreOffice is not used:
// RECORDS_SOFFICE_PATH is the notices path, and register PDFs use PyMuPDF
// unless RECORDS_PDF_ENGINE=chromium. This advisory always needs Chromium
// (RECORDS_PDF_ENGINE=chromium, RECORDS_CHROMIUM_PATH, RECORDS_CHROMIUM_SHA256).
// When that printer is not configured, the ZIP still contains
// validation-summary.json and omits advisory.pdf, and
// GET /bundles/{id}/advisory.pdf answers 503.

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"io"
	"net/http"
	"regexp"
	"sort"
	"strings"
	"time"

	"interim-registers/compliance"
	"interim-registers/render"
	"interim-registers/workforce"
)

const bundleAdvisoryZipName = "advisory.pdf"

const bundleAdvisoryFormula = "Score = 100 when N = 0. Otherwise score = max(0, 100 - (W x 100) / (4 x N)), using integer division. N is the number of findings whose severity is critical, error or warning. W = 4 x critical + 2 x error + 1 x warning. The divisor 4 x N is the weight if every counted finding were critical. An info finding weighs nothing and is left out of N. The score is a reading of these findings. It is not a compliance percentage and it is not a legal conclusion."

const bundleAdvisoryDisclaimer = "This report is advisory and is not legal advice. It is prepared by software from the mandatory checks for this bundle. No expert has reviewed it. It does not replace the registers, and it omits findings that are locked to a higher tier. Confirm any change to practice with counsel."

const (
	citationRegisterNote  = "This names a register or a form. It is not a statute section."
	citationEnactmentNote = "This names an enactment but not a section or paragraph."
	citationLabelNote     = "This is a descriptive label. It is not a statute section."
	citationMissingNote   = "No citation was recorded for this finding. No statute section is cited."
)

// bundleAdvisoryPageBudget is body lines per A4 page, under the letterhead
// and above the page-number footer. It is kept short so a finding is not
// clipped by the fixed page box (overflow is hidden).
const bundleAdvisoryPageBudget = 44

type citationClass string

const (
	citationStatute   citationClass = "statute"
	citationRegister  citationClass = "register"
	citationEnactment citationClass = "enactment"
	citationLabel     citationClass = "label"
	citationMissing   citationClass = "missing"
)

var (
	statuteRefRe   = regexp.MustCompile(`(?i)(?:\bs\.\s*\d|\bsection\s+\d|\bsec\.\s*\d|\bpara(?:graph)?\s+\d|\brule\s+\d|\barticle\s+\d|\bclause\s+\d)`)
	registerRefRe  = regexp.MustCompile(`(?i)\b(registers?|musters?|rolls?|forms?|formats?)\b`)
	enactmentRefRe = regexp.MustCompile(`(?i)\b(acts?|codes?|schemes?|rules|ordinances?)\b`)
)

// bundleAdvisoryScore is a reading of finding severities. See
// bundleAdvisoryFormula. It is not a compliance percentage.
type bundleAdvisoryScore struct {
	Overall  int `json:"overall"`
	Critical int `json:"critical"`
	Error    int `json:"error"`
	Warning  int `json:"warning"`
	Info     int `json:"info"`
	Other    int `json:"other"`
	Counted  int `json:"n"`        // N
	Weighted int `json:"weighted"` // W
	Max      int `json:"max"`      // 4 x N
}

type bundleAdvisoryFinding struct {
	Check    string
	Severity string
	Blocking bool
	Employee string
	// LocationID is the location the finding is about (FLX-02); named on
	// the finding once the bundle's locations are known.
	LocationID string
	Location   string
	Period     string
	Field      string
	Observed   string
	Expected   string
	Message    string
	Remedy     string
	LegalRef   string
	Citation   citationClass
	// Withholds is true when this finding's register block withholds the
	// register (the same decision registerBlockDecision makes), not merely
	// because the severity is critical.
	Withholds bool
}

// bundleAdvisoryWithheld is one register block that withholds registers,
// including blocks from findings held at a higher tier (a statutory
// safeguard is never premium-only, so the advisory must explain it).
type bundleAdvisoryWithheld struct {
	Title     string
	FixHint   string
	Registers []string
	Location  string
	Period    string
	Employee  string
}

// bundleAdvisorySeverityGroup is the findings of one severity, in order.
type bundleAdvisorySeverityGroup struct {
	Severity string
	Label    string
	Findings []bundleAdvisoryFinding
}

type tierCount struct {
	Tier  string
	Count int
}

type bundleAdvisory struct {
	Note         string
	Tier         string
	Regime       string
	ChecksRun    int
	ChecksPassed int
	Score        bundleAdvisoryScore
	Locked       []tierCount
	Amber        int
	Red          int
	Blocking     int
	Findings     []bundleAdvisoryFinding
	Groups       []bundleAdvisorySeverityGroup
	Withheld     []bundleAdvisoryWithheld
	Withholding  int // findings shown here whose block withholds a register
	Incomplete   bool
	Unchecked    []string
	Coverage     string
	Marks        string
}

type bundleAdvisoryMeta struct {
	Org string
	// FLX-02: the client / establishment(s) the bundle covers and the
	// locations covered. Org is the consultant organisation (prepared by).
	Establishments []string
	Locations      []bundleAdvisoryLocation
	BundleID       string
	Period         string
	Prepared       time.Time
	// PrintAnyway is the produce step's print_anyway setting.
	PrintAnyway bool
}

// bundleAdvisoryLocation is one location covered by the bundle.
type bundleAdvisoryLocation struct {
	ID, Name, State, Establishment string
}

type summaryEnvelope struct {
	Note       string
	Tier       string
	Incomplete bool
	Report     workforce.ValidationReport
}

var errAdvisoryPrinterBusy = errors.New("advisory printer busy")

func classifyLegalRef(ref string) citationClass {
	ref = strings.TrimSpace(ref)
	if ref == "" {
		return citationMissing
	}
	if statuteRefRe.MatchString(ref) {
		return citationStatute
	}
	if registerRefRe.MatchString(ref) {
		return citationRegister
	}
	if enactmentRefRe.MatchString(ref) {
		return citationEnactment
	}
	return citationLabel
}

func scoreFindings(fs []workforce.Finding) bundleAdvisoryScore {
	var s bundleAdvisoryScore
	for _, f := range fs {
		switch f.Severity {
		case "critical":
			s.Critical++
		case "error":
			s.Error++
		case "warning":
			s.Warning++
		case "info":
			s.Info++
		default:
			s.Other++
		}
	}
	s.Counted = s.Critical + s.Error + s.Warning
	s.Weighted = 4*s.Critical + 2*s.Error + s.Warning
	s.Overall, s.Max = applyAdvisoryScore(s.Weighted, s.Counted)
	return s
}

// applyAdvisoryScore returns the overall score and the divisor 4*N.
// A non-positive divisor (no counted findings) scores 100. The result is
// never below 0.
func applyAdvisoryScore(weighted, counted int) (overall, max int) {
	if counted <= 0 {
		return 100, 0
	}
	max = 4 * counted
	raw := 100 - weighted*100/max
	if raw < 0 {
		return 0, max
	}
	return raw, max
}

func (s bundleAdvisoryScore) arithmetic() string {
	if s.Counted == 0 || s.Max == 0 {
		return "N = 0, so the score is 100."
	}
	quot := s.Weighted * 100 / s.Max
	raw := 100 - quot
	tail := fmt.Sprintf("Score = 100 - %d = %d.", quot, raw)
	if raw < 0 {
		tail = fmt.Sprintf("100 - %d = %d, which is below 0, so the score is 0.", quot, raw)
	}
	return fmt.Sprintf("N = %d. W = 4 x %d + 2 x %d + 1 x %d = %d. 4 x N = %d. %d x 100 / %d = %d. %s",
		s.Counted, s.Critical, s.Error, s.Warning, s.Weighted, s.Max, s.Weighted, s.Max, quot, tail)
}

func parseBundleSummary(raw []byte) (summaryEnvelope, error) {
	var probe struct {
		Note       string          `json:"note"`
		Tier       string          `json:"tier"`
		Incomplete bool            `json:"incomplete"`
		Report     json.RawMessage `json:"report"`
	}
	if err := json.Unmarshal(raw, &probe); err != nil {
		return summaryEnvelope{}, err
	}
	env := summaryEnvelope{Note: probe.Note, Tier: probe.Tier, Incomplete: probe.Incomplete}
	body := bytes.TrimSpace(probe.Report)
	if len(body) > 0 && string(body) != "null" {
		if err := json.Unmarshal(body, &env.Report); err != nil {
			return summaryEnvelope{}, err
		}
		return env, nil
	}
	if err := json.Unmarshal(raw, &env.Report); err != nil {
		return summaryEnvelope{}, err
	}
	return env, nil
}

func bundleAdvisoryFromSummary(raw []byte) (bundleAdvisory, error) {
	env, err := parseBundleSummary(raw)
	if err != nil {
		return bundleAdvisory{}, err
	}
	rep := env.Report
	d := bundleAdvisory{
		Note: env.Note, Tier: rep.Tier, Regime: rep.Regime,
		ChecksRun: rep.ChecksRun, ChecksPassed: rep.ChecksPassed,
		Locked: orderedLocked(rep.LockedByTier), Score: scoreFindings(rep.Findings),
		Unchecked:  append([]string(nil), rep.Unchecked...),
		Incomplete: env.Incomplete || len(rep.Incomplete) > 0,
	}
	withheldIDs := map[string]bool{}
	seenWithheld := map[string]bool{}
	for _, blk := range append(append([]workforce.RuleBlock(nil), rep.StopRunBy...), rep.RegisterBlocks...) {
		if !blockWithholds(blk) {
			continue
		}
		if blk.FindingID != "" {
			withheldIDs[blk.FindingID] = true
		}
		k := strings.Join([]string{blk.RuleID, blk.LocationID, blk.Period, blk.Employee}, "|")
		if seenWithheld[k] {
			continue
		}
		seenWithheld[k] = true
		d.Withheld = append(d.Withheld, bundleAdvisoryWithheld{Title: blk.Message, FixHint: blk.FixHint, Registers: blk.Registers,
			Location: blk.LocationID, Period: blk.Period, Employee: blk.Employee})
	}
	if d.Tier == "" {
		d.Tier = env.Tier
	}
	if d.Tier == "" {
		d.Tier = workforce.TierFree
	}
	for _, f := range rep.Findings {
		d.Findings = append(d.Findings, bundleAdvisoryFinding{
			Check: f.Check, Severity: f.Severity, Blocking: f.Blocking, Employee: f.Employee, LocationID: f.LocationID,
			Period: f.Period, Field: f.Field, Observed: f.Observed, Expected: f.Expected,
			Message: f.Message, Remedy: f.Remedy, LegalRef: f.LegalRef, Citation: classifyLegalRef(f.LegalRef),
			Withholds: f.ID != "" && withheldIDs[f.ID],
		})
	}
	sort.SliceStable(d.Findings, func(i, j int) bool {
		a, b := d.Findings[i], d.Findings[j]
		if advisorySeverityRank(a.Severity) != advisorySeverityRank(b.Severity) {
			return advisorySeverityRank(a.Severity) < advisorySeverityRank(b.Severity)
		}
		if a.Check != b.Check {
			return a.Check < b.Check
		}
		if a.Employee != b.Employee {
			return a.Employee < b.Employee
		}
		if a.Field != b.Field {
			return a.Field < b.Field
		}
		return a.Period < b.Period
	})
	for _, f := range d.Findings {
		switch f.Severity {
		case "warning":
			d.Amber++
		case "critical", "error":
			d.Red++
		}
		if f.Blocking {
			d.Blocking++
		}
		if f.Withholds {
			d.Withholding++
		}
	}
	d.Groups = severityGroups(d.Findings)
	d.Coverage = coverageText(d)
	d.Marks = marksText(d)
	return d, nil
}

// severityGroups splits sorted findings into severity groups in the order
// critical, error, warning, info, then any other severity.
func severityGroups(fs []bundleAdvisoryFinding) []bundleAdvisorySeverityGroup {
	labels := map[string]string{"critical": "Critical", "error": "Error", "warning": "Warning", "info": "Information"}
	var out []bundleAdvisorySeverityGroup
	for _, f := range fs {
		sev := f.Severity
		label, ok := labels[sev]
		if !ok {
			sev, label = "other", "Other severity"
		}
		if n := len(out); n == 0 || out[n-1].Severity != sev {
			out = append(out, bundleAdvisorySeverityGroup{Severity: sev, Label: label})
		}
		out[len(out)-1].Findings = append(out[len(out)-1].Findings, f)
	}
	return out
}

func orderedLocked(m map[string]int) []tierCount {
	if len(m) == 0 {
		return nil
	}
	order := []string{workforce.TierFree, workforce.TierBasic, workforce.TierPremium, workforce.TierPlatinum}
	seen := map[string]bool{}
	var out []tierCount
	for _, t := range order {
		if n, ok := m[t]; ok {
			out = append(out, tierCount{Tier: t, Count: n})
			seen[t] = true
		}
	}
	var rest []string
	for t := range m {
		if !seen[t] {
			rest = append(rest, t)
		}
	}
	sort.Strings(rest)
	for _, t := range rest {
		out = append(out, tierCount{Tier: t, Count: m[t]})
	}
	return out
}

func coverageText(d bundleAdvisory) string {
	var b strings.Builder
	fmt.Fprintf(&b, "This report covers the mandatory checks, which are the %s tier, for the bundle scope at the time it was prepared. ", d.Tier)
	if note := strings.TrimSpace(d.Note); note != "" {
		if !strings.HasSuffix(note, ".") {
			note += "."
		}
		b.WriteString(note)
		b.WriteString(" ")
	}
	fmt.Fprintf(&b, "%d checks were run and %d passed. %d findings are set out below. ", d.ChecksRun, d.ChecksPassed, len(d.Findings))
	b.WriteString("Findings held at a higher tier are omitted from this report. ")
	if len(d.Locked) == 0 {
		b.WriteString("No locked-by-tier counts were recorded. ")
	} else {
		b.WriteString("Locked by tier: ")
		for i, t := range d.Locked {
			if i > 0 {
				b.WriteString("; ")
			}
			fmt.Fprintf(&b, "%s %d", t.Tier, t.Count)
		}
		b.WriteString(". A basic entitlement is required before the basic findings are shown, and a premium entitlement before the premium findings are shown. ")
	}
	if n := len(d.Unchecked); n > 0 {
		fmt.Fprintf(&b, "%d checks could not be run; they are listed under Not checked. ", n)
	}
	b.WriteString("This report is not the premium advisory and it is not a full wage review.")
	return b.String()
}

func marksText(d bundleAdvisory) string {
	withhold := "No finding in this summary withholds a register. Every register is produced with these findings recorded."
	switch n := len(d.Withheld); {
	case n == 1:
		withhold = "1 statutory check withholds the register it applies to unless the produce step was set to print the register anyway. It is listed under Registers withheld."
	case n > 1:
		withhold = fmt.Sprintf("%d statutory checks withhold the register they apply to unless the produce step was set to print the register anyway. They are listed under Registers withheld.", n)
	}
	return fmt.Sprintf("Amber: %d %s. A warning is recorded with the register, and the register is still produced. Correct the source file where a more accurate register is required. Red: %d %s, of which %d are critical and %d are errors. %s",
		d.Amber, pluralWord(d.Amber, "warning", "warnings"),
		d.Red, pluralWord(d.Red, "finding", "findings"),
		d.Score.Critical, d.Score.Error, withhold)
}

func advisorySeverityRank(s string) int {
	if r, ok := map[string]int{"critical": 0, "error": 1, "warning": 2, "info": 3}[s]; ok {
		return r
	}
	return 9
}

func pluralWord(n int, one, many string) string {
	if n == 1 {
		return one
	}
	return many
}

func advisorySteps() []string {
	return []string{
		"Confirm that the organisation, the bundle and the wage period match the file that was uploaded.",
		"Read the severity score and the counts of critical, error and warning findings. The score is a reading of those findings.",
		"Correct the named rows in the source file and run the checks again where a more accurate register is required. A blank was not supplied. It is not treated as zero.",
		"Amber findings are warnings. They are recorded with the register, and the register is still produced. Red findings are critical or error. A finding that withholds a register does so unless the produce step was set to print the register anyway.",
		"Read the coverage note. This report is the mandatory (free) tier only. Counts locked at basic or premium are omitted.",
		"Keep this report with the registers. It is not a government filing and it is not legal advice.",
	}
}

// advisoryPrintText maps punctuation that the pinned Liberation Sans face
// does not carry onto ASCII, so Chromium does not embed a fallback font.
func advisoryPrintText(s string) string {
	return strings.NewReplacer(
		"\u2013", "-",
		"\u2014", "-",
		"\u2212", "-",
		"\u2264", "<=",
		"\u2265", ">=",
		"\u00d7", "x",
		"\u00f7", "/",
		"\u00a0", " ",
		"\u2018", "'",
		"\u2019", "'",
		"\u201c", `"`,
		"\u201d", `"`,
	).Replace(s)
}

func textLines(s string, per int) int {
	s = strings.TrimSpace(s)
	if s == "" || per < 1 {
		return 0
	}
	return 1 + len([]rune(s))/per
}

func advisoryMetaLine(meta bundleAdvisoryMeta, regime string) string {
	var parts []string
	// FLX-02: the client / establishment is named, not the consultant org.
	if len(meta.Establishments) > 0 {
		parts = append(parts, strings.Join(meta.Establishments, "; "))
	} else if meta.Org != "" {
		parts = append(parts, meta.Org)
	}
	// E2E e683c0d item 7: the internal bundle id is not printed; the report
	// travels inside the bundle it describes.
	if meta.Period != "" {
		parts = append(parts, "wage period "+meta.Period)
	}
	if label := regimeLabel(regime); label != "" {
		parts = append(parts, label)
	}
	if !meta.Prepared.IsZero() {
		parts = append(parts, "prepared "+meta.Prepared.UTC().Format("2 January 2006"))
	}
	return strings.Join(parts, " · ")
}

func regimeLabel(s string) string {
	switch strings.TrimSpace(s) {
	case "":
		return ""
	case "labour_code":
		return "labour code"
	default:
		return strings.ReplaceAll(s, "_", " ")
	}
}

func bundlePeriodText(from, to string) string {
	from, to = strings.TrimSpace(from), strings.TrimSpace(to)
	switch {
	case from == "" && to == "":
		return ""
	case to == "" || from == to:
		if from == "" {
			return to
		}
		return from
	case from == "":
		return to
	default:
		return from + " to " + to
	}
}

func findingHead(f bundleAdvisoryFinding) string {
	sev := f.Severity
	if sev == "" {
		sev = "unspecified"
	}
	// E2E e683c0d item 7: the heading is the check's plain title. The
	// internal rule code (COMP-036, INTE-002 ...) is not printed.
	head := advisoryCheckTitle(f.Check)
	head += " · " + sev
	if f.Withholds {
		head += " · withholds the register"
	}
	if f.Location != "" {
		head += " · location " + f.Location
	}
	if f.Employee != "" {
		head += " · employee " + f.Employee
	}
	return head
}

// establishmentLine names the client / establishment(s) on the cover.
func establishmentLine(meta bundleAdvisoryMeta) string {
	if len(meta.Establishments) == 0 {
		return ""
	}
	label := "Establishment: "
	if len(meta.Establishments) > 1 {
		label = "Establishments: "
	}
	return label + strings.Join(meta.Establishments, "; ")
}

// locationsCoveredLines lists the locations covered, one line each.
func locationsCoveredLines(meta bundleAdvisoryMeta) []string {
	multi := len(meta.Establishments) > 1
	out := make([]string, 0, len(meta.Locations))
	for i, l := range meta.Locations {
		line := fmt.Sprintf("%d. %s", i+1, l.Name)
		if l.State != "" {
			line += " (" + l.State + ")"
		}
		if multi && l.Establishment != "" {
			line += " — " + l.Establishment
		}
		out = append(out, line)
	}
	return out
}

// nameAdvisoryLocations fills each finding's and withheld block's location
// name from the bundle's locations, and names locations that carry findings
// but were not otherwise listed as covered.
func nameAdvisoryLocations(d *bundleAdvisory, meta *bundleAdvisoryMeta) {
	names := map[string]string{}
	for _, l := range meta.Locations {
		names[l.ID] = l.Name
	}
	for i := range d.Findings {
		f := &d.Findings[i]
		if n, ok := names[f.LocationID]; ok {
			f.Location = n
		}
	}
	for gi := range d.Groups {
		for i := range d.Groups[gi].Findings {
			f := &d.Groups[gi].Findings[i]
			if n, ok := names[f.LocationID]; ok {
				f.Location = n
			}
		}
	}
	for i := range d.Withheld {
		if n, ok := names[d.Withheld[i].Location]; ok {
			d.Withheld[i].Location = n
		}
	}
}

// bundleAdvisoryCover fills the establishment and location names of a
// bundle advisory (FLX-02). The bundle's locations are those of its items
// and of the formats it did not render; a bundle with neither (for example
// one whose registers were all withheld) uses its request scope.
func (s *Server) bundleAdvisoryCover(b Bundle, d *bundleAdvisory, meta *bundleAdvisoryMeta) {
	ids := []string{}
	seen := map[string]bool{}
	addID := func(id string) {
		if id != "" && !seen[id] {
			seen[id] = true
			ids = append(ids, id)
		}
	}
	for _, it := range b.Items {
		addID(it.LocationID)
	}
	for _, sk := range b.Skipped {
		addID(sk.LocationID)
	}
	if len(ids) == 0 {
		if _, locs, e := s.scope(b.OrgID, b.Request.DatasetID, b.Request.LocationIDs, b.Request.Zones); e == nil {
			for _, l := range locs {
				addID(l.ID)
			}
		}
	}
	estSeen := map[string]bool{}
	for _, id := range ids {
		l, err := s.repo.Location(b.OrgID, id)
		if err != nil {
			continue
		}
		bl := bundleAdvisoryLocation{ID: l.ID, Name: l.Name, State: l.State}
		if e, ok := s.locationEntity(b.OrgID, l); ok && e.Name != "" {
			bl.Establishment = e.Name
			if !estSeen[e.Name] {
				estSeen[e.Name] = true
				meta.Establishments = append(meta.Establishments, e.Name)
			}
		}
		meta.Locations = append(meta.Locations, bl)
	}
	sort.SliceStable(meta.Locations, func(i, j int) bool {
		return strings.ToLower(meta.Locations[i].Name) < strings.ToLower(meta.Locations[j].Name)
	})
	sort.Strings(meta.Establishments)
	nameAdvisoryLocations(d, meta)
}

// advisoryCheckTitle is the catalogue title of a check, without its code.
// An unknown check prints as "Finding", never as its code.
func advisoryCheckTitle(code string) string {
	code = strings.TrimSpace(code)
	if code != "" {
		for _, r := range compliance.Rules().Rules {
			if r.ID != code && r.Code() != code && r.LegacyCode != code {
				continue
			}
			if t := strings.TrimSpace(r.Title); t != "" {
				return t
			}
		}
	}
	return "Finding"
}

var (
	advisoryLeadingCode = regexp.MustCompile(`^\s*([A-Z]{3,6}-\d{3})\s*:\s*`)
	advisoryInlineCode  = regexp.MustCompile(`\b[A-Z]{3,6}-\d{3}\b`)
)

// advisoryUncheckedText is a "Not checked" line in plain English. The engine
// records not-checked reasons as "PAYR-034: advance recoveries ..."; the PDF
// prints the check's catalogue title instead of its internal rule code
// (O-07b), e.g. "Advance recovery without reference - advance recoveries ...".
// A code with no catalogue title is dropped rather than printed.
func advisoryUncheckedText(u string) string {
	u = strings.TrimSpace(u)
	if m := advisoryLeadingCode.FindStringSubmatch(u); m != nil {
		reason := strings.TrimSpace(u[len(m[0]):])
		if t := advisoryCheckTitle(m[1]); t != "Finding" {
			t = strings.TrimRight(t, ". ")
			if reason == "" {
				u = t
			} else {
				u = t + " - " + reason
			}
		} else {
			u = reason
		}
	}
	u = advisoryInlineCode.ReplaceAllStringFunc(u, func(code string) string {
		if t := advisoryCheckTitle(code); t != "Finding" {
			return `"` + strings.TrimRight(t, ". ") + `"`
		}
		return "another check"
	})
	if u != "" {
		r := []rune(u)
		u = strings.ToUpper(string(r[0])) + string(r[1:])
	}
	return u
}

func findingDetail(f bundleAdvisoryFinding) string {
	var parts []string
	if f.Field != "" {
		parts = append(parts, "Field "+advisoryPrintText(f.Field))
	}
	if f.Observed != "" {
		parts = append(parts, "Observed "+advisoryPrintText(f.Observed))
	}
	if f.Expected != "" {
		parts = append(parts, "Expected "+advisoryPrintText(f.Expected))
	}
	if f.Period != "" {
		parts = append(parts, "Wage period "+advisoryPrintText(f.Period))
	}
	if len(parts) == 0 {
		return ""
	}
	return strings.Join(parts, ". ") + "."
}

func citationPlain(f bundleAdvisoryFinding) string {
	ref := strings.TrimSpace(advisoryPrintText(f.LegalRef))
	switch f.Citation {
	case citationStatute:
		return "Citation. " + ref
	case citationRegister:
		return "Citation. " + ref + ". " + citationRegisterNote
	case citationEnactment:
		return "Citation. " + ref + ". " + citationEnactmentNote
	case citationLabel:
		if ref == "" {
			return citationLabelNote
		}
		return "Citation. " + ref + ". " + citationLabelNote
	default:
		return citationMissingNote
	}
}

func citationHTML(f bundleAdvisoryFinding) string {
	ref := html.EscapeString(strings.TrimSpace(advisoryPrintText(f.LegalRef)))
	note := func(classNote string) string {
		return `<p class="cite"><b>Citation.</b> ` + ref + `. <span class="notstatute">` + classNote + `</span></p>`
	}
	switch f.Citation {
	case citationStatute:
		return `<p class="cite"><b>Citation.</b> ` + ref + `</p>`
	case citationRegister:
		return note(citationRegisterNote)
	case citationEnactment:
		return note(citationEnactmentNote)
	case citationLabel:
		if ref == "" {
			return `<p class="cite"><span class="notstatute">` + citationLabelNote + `</span></p>`
		}
		return note(citationLabelNote)
	default:
		return `<p class="cite"><span class="notstatute">` + citationMissingNote + `</span></p>`
	}
}

func bundleAdvisoryPages(d bundleAdvisory, meta bundleAdvisoryMeta) []string {
	var pages []string
	var cur strings.Builder
	used := 0
	add := func(block string, n int) {
		if n < 1 {
			n = 1
		}
		if used+n > bundleAdvisoryPageBudget && used > 0 {
			pages = append(pages, cur.String())
			cur.Reset()
			used = 0
		}
		cur.WriteString(block)
		used += n
	}
	metaLine := advisoryMetaLine(meta, d.Regime)
	if est := establishmentLine(meta); est != "" {
		add(`<p class="est"><b>`+html.EscapeString(advisoryPrintText(est))+`</b></p>`, textLines(est, 70)+1)
	}
	add(`<p class="kicker">MANDATORY CHECKS</p><h1>Register advisory</h1><p class="lead">Read this with the registers. It sets out the mandatory checks for this bundle.</p><p class="meta">`+html.EscapeString(advisoryPrintText(metaLine))+`</p>`, 6+textLines(metaLine, 78))
	if d.Incomplete {
		const inc = "The checks did not complete for this data. The findings below are those recorded before the checks stopped, and the checks that could not be completed are listed under Not checked. The registers were produced with the findings that were recorded. Run the checks again before relying on this report."
		add(`<div class="disc"><b>Checks not completed.</b> `+inc+`</div>`, textLines(inc, 78)+2)
	}
	add(scoreBlock(d))
	add(`<p class="sm"><b>How to read the marks.</b> `+html.EscapeString(d.Marks)+`</p>`, textLines(d.Marks, 80)+2)
	if lines := locationsCoveredLines(meta); len(lines) > 0 {
		var lb strings.Builder
		fmt.Fprintf(&lb, `<h2>Locations covered (%d)</h2>`, len(lines))
		n := 3
		for _, l := range lines {
			lb.WriteString(`<p class="sm loc">` + html.EscapeString(advisoryPrintText(l)) + `</p>`)
			n += textLines(l, 90)
		}
		add(lb.String(), n)
	}
	add(`<h2>Coverage</h2><p class="sm">`+html.EscapeString(d.Coverage)+`</p>`, textLines(d.Coverage, 80)+3)
	add(`<p class="disc">`+html.EscapeString(bundleAdvisoryDisclaimer)+`</p>`, textLines(bundleAdvisoryDisclaimer, 78)+2)
	steps := advisorySteps()
	add(`<h2>What to do next</h2>`+stepsHTML(steps), 3+len(steps)*2)
	if len(d.Withheld) > 0 {
		lead := "A failure of these statutory checks withholds the registers named. The register is produced only when the produce step was set to print the register anyway; it then carries these findings."
		if meta.PrintAnyway {
			lead = "A failure of these statutory checks withholds the registers named. This bundle was produced with print anyway set, so those registers were printed and carry these findings."
		}
		add(`<h2>Registers withheld</h2><p class="sm">`+html.EscapeString(lead)+`</p>`, 3+textLines(lead, 80))
		for _, w := range d.Withheld {
			txt := withheldText(w)
			add(`<p class="sm">`+html.EscapeString(advisoryPrintText(txt))+`</p>`, textLines(txt, 80)+1)
		}
	}
	add(`<h2>Findings</h2>`+severitySummaryHTML(d.Groups), 3)
	if len(d.Findings) == 0 {
		add(`<p>No findings were recorded for this scope.</p>`, 1)
	}
	for _, g := range d.Groups {
		add(fmt.Sprintf(`<h3 class="sevh">%s: %d %s</h3>`, g.Label, len(g.Findings), pluralWord(len(g.Findings), "finding", "findings")), 2)
		for _, f := range g.Findings {
			add(findingBlock(f))
		}
	}
	if len(d.Unchecked) > 0 {
		add(`<h2>Not checked</h2><p class="sm">These checks could not be run on the data supplied. They are omitted from the findings above.</p>`, 3)
		for _, u := range d.Unchecked {
			u = advisoryPrintText(advisoryUncheckedText(u))
			add(`<p class="sm">`+html.EscapeString(u)+`</p>`, textLines(u, 80)+1)
		}
	}
	const close = "End of the mandatory-check advisory. The registers in this bundle are separate documents. This report does not certify them."
	add(`<p class="sm">`+close+`</p>`, textLines(close, 80)+1)
	if cur.Len() > 0 {
		pages = append(pages, cur.String())
	}
	if len(pages) == 0 {
		pages = []string{`<p>No findings were recorded for this scope.</p>`}
	}
	return pages
}

func withheldText(w bundleAdvisoryWithheld) string {
	var parts []string
	title := strings.TrimSpace(w.Title)
	if title == "" {
		title = "Statutory check"
	}
	parts = append(parts, title)
	if len(w.Registers) > 0 {
		parts = append(parts, "Registers: "+strings.Join(w.Registers, ", "))
	}
	if w.Location != "" && !strings.HasPrefix(w.Location, "loc_") {
		parts = append(parts, "Location "+w.Location)
	}
	if w.Period != "" {
		parts = append(parts, "Wage period "+w.Period)
	}
	if w.Employee != "" {
		parts = append(parts, "Employee "+w.Employee)
	}
	if h := strings.TrimRight(strings.TrimSpace(w.FixHint), "."); h != "" {
		parts = append(parts, "Remediation: "+h)
	}
	return strings.Join(parts, ". ") + "."
}

// severitySummaryHTML is the one-line count of findings per severity group.
func severitySummaryHTML(gs []bundleAdvisorySeverityGroup) string {
	if len(gs) == 0 {
		return ""
	}
	var parts []string
	for _, g := range gs {
		parts = append(parts, fmt.Sprintf("%s %d", g.Label, len(g.Findings)))
	}
	return `<p class="sm">Findings by severity: ` + html.EscapeString(strings.Join(parts, "; ")) + `.</p>`
}

func scoreBlock(d bundleAdvisory) (string, int) {
	s := d.Score
	var b strings.Builder
	b.WriteString(`<div class="score"><p class="kicker">SEVERITY SCORE</p>`)
	fmt.Fprintf(&b, `<p class="score-num">%d</p>`, s.Overall)
	fmt.Fprintf(&b, `<table class="counts"><tr><th>Critical</th><td>%d</td><th>Error</th><td>%d</td><th>Warning</th><td>%d</td></tr>`, s.Critical, s.Error, s.Warning)
	fmt.Fprintf(&b, `<tr><th>Amber</th><td>%d</td><th>Red</th><td>%d</td><th>Withholding a register</th><td>%d</td></tr></table>`, d.Amber, d.Red, len(d.Withheld))
	if s.Info > 0 || s.Other > 0 {
		fmt.Fprintf(&b, `<p class="sm">Info %d. Other severities %d. Neither enters N.</p>`, s.Info, s.Other)
	}
	fmt.Fprintf(&b, `<p class="sm">%s</p><p class="sm">%s</p></div>`, html.EscapeString(bundleAdvisoryFormula), html.EscapeString(s.arithmetic()))
	n := 8 + textLines(bundleAdvisoryFormula, 82) + textLines(s.arithmetic(), 82)
	if s.Info > 0 || s.Other > 0 {
		n += 2
	}
	return b.String(), n
}

func stepsHTML(steps []string) string {
	var b strings.Builder
	b.WriteString(`<div class="steps">`)
	for i, step := range steps {
		fmt.Fprintf(&b, `<div class="step"><span class="num">%d</span><p>%s</p></div>`, i+1, html.EscapeString(step))
	}
	b.WriteString(`</div>`)
	return b.String()
}

func findingBlock(f bundleAdvisoryFinding) (string, int) {
	var b strings.Builder
	head := advisoryPrintText(findingHead(f))
	fmt.Fprintf(&b, `<div class="th"><h3>%s</h3>`, html.EscapeString(head))
	n := 3
	if f.Message != "" {
		msg := advisoryPrintText(f.Message)
		fmt.Fprintf(&b, `<p class="sm">%s</p>`, html.EscapeString(msg))
		n += textLines(msg, 78)
	}
	if detail := findingDetail(f); detail != "" {
		fmt.Fprintf(&b, `<p class="sm">%s</p>`, html.EscapeString(detail))
		n += textLines(detail, 78)
	}
	if f.Withholds {
		const block = "This finding withholds the register it applies to unless the produce step was set to print the register anyway."
		fmt.Fprintf(&b, `<p class="sm">%s</p>`, block)
		n += textLines(block, 78)
	}
	if strings.TrimSpace(f.Remedy) != "" {
		rem := advisoryPrintText(f.Remedy)
		fmt.Fprintf(&b, `<p class="sm"><b>Remediation.</b> %s</p>`, html.EscapeString(rem))
		n += textLines(rem, 78)
	}
	b.WriteString(citationHTML(f))
	b.WriteString(`</div>`)
	n += textLines(citationPlain(f), 72) + 1
	return b.String(), n
}

func bundleAdvisoryHTML(d bundleAdvisory, meta bundleAdvisoryMeta) ([]byte, int, error) {
	raw, _, err := render.PinnedFontFiles()
	if err != nil {
		return nil, 0, err
	}
	pages := bundleAdvisoryPages(d, meta)
	var b bytes.Buffer
	b.WriteString(`<!DOCTYPE html><html lang="en"><head><meta charset="utf-8"><meta http-equiv="Content-Security-Policy" content="` + render.PrintCSP + `"><title>Register advisory</title><style>`)
	fmt.Fprintf(&b, `@font-face{font-family:"L";src:url(data:font/ttf;base64,%s)}`, base64.StdEncoding.EncodeToString(raw["LiberationSans-Regular.ttf"]))
	if bold, ok := raw["LiberationSans-Bold.ttf"]; ok {
		fmt.Fprintf(&b, `@font-face{font-family:"L";font-weight:700;src:url(data:font/ttf;base64,%s)}`, base64.StdEncoding.EncodeToString(bold))
	}
	logo := base64.StdEncoding.EncodeToString(mailLogoPNG)
	b.WriteString(`@page p{size:595.28pt 841.89pt;margin:0}body{margin:0;font-family:"L";color:#1d2733;font-kerning:none;font-variant-ligatures:none}
.pg{page:p;width:595.28pt;height:841.89pt;overflow:hidden;break-after:page;box-sizing:border-box;padding:28pt 40pt 48pt;position:relative}
.pg:last-child{break-after:auto}
.lh{display:flex;justify-content:space-between;align-items:flex-start;gap:16pt}
.lh img{height:28pt;width:auto}
.word{font-size:8pt;letter-spacing:1.4pt;color:#34337F;font-weight:700;margin:2pt 0 0}
.rh{text-align:right;font-size:8pt;letter-spacing:.6pt;color:#1d2733;font-weight:700}
.est-h{font-size:8.5pt;font-weight:700;color:#34337F;text-align:right;margin:2pt 0 0;max-width:330pt}
.prep{font-size:8pt;color:#5a6676;text-align:right;margin:2pt 0 0;font-weight:400}
.rule{border:0;border-top:1.2pt solid #1d2733;margin:8pt 0 12pt}
.kicker{letter-spacing:1.2pt;font-size:8pt;font-weight:700;color:#34337F;margin:0}
h1{font-size:20pt;margin:2pt 0 4pt;color:#1d2733}h2{font-size:12pt;margin:12pt 0 4pt;border-bottom:0.6pt solid #c9d1da;padding-bottom:2pt}h3{font-size:10.5pt;margin:8pt 0 2pt}
p{font-size:9.5pt;line-height:1.35;margin:0 0 4pt}.lead{color:#3d4a5c}.sm{font-size:9pt}.cite{font-size:9pt;margin:2pt 0 6pt}.meta{color:#3d4a5c;font-size:9pt;margin:0 0 8pt}
.est{font-size:12pt;margin:0 0 6pt;color:#1d2733}.loc{margin:0 0 1pt}
.steps{display:flex;flex-wrap:wrap;gap:8pt 14pt;margin:4pt 0 8pt}
.step{width:46%;display:flex;gap:6pt;align-items:flex-start}
.num{font-size:14pt;font-weight:700;color:#34337F;line-height:1}
.step p{margin:0;font-size:8.5pt}
.disc{background:#f4f6f8;border-left:3pt solid #34337F;padding:5pt 7pt;font-size:8pt;color:#3d4a5c}
.score{border-left:3pt solid #34337F;background:#f4f6f8;padding:6pt 8pt;margin:4pt 0 8pt}
.score-num{font-size:26pt;font-weight:700;margin:0 0 2pt;line-height:1;color:#1d2733}
.sevh{font-size:11pt;margin:10pt 0 2pt;color:#34337F}
.notstatute{font-weight:700;color:#8C4A12}
table{border-collapse:collapse;width:100%;font-size:8.5pt}td,th{border:0.5pt solid #c9d1da;padding:2pt 4pt;text-align:left}th{background:#f7f6f4;font-weight:700}
.counts td{font-weight:700;text-align:right;width:12%}
.ft{position:absolute;left:40pt;right:40pt;bottom:18pt;font-size:8pt;color:#5a6676;border-top:0.5pt solid #c9d1da;padding-top:4pt;text-align:right}
</style></head><body>`)
	estHead := ""
	if len(meta.Establishments) > 0 {
		estHead = `<div class="est-h">` + html.EscapeString(advisoryPrintText(strings.Join(meta.Establishments, "; "))) + `</div>`
	}
	for i, p := range pages {
		head := `<div class="lh"><div>`
		if logo != "" {
			head += `<img src="data:image/png;base64,` + logo + `" alt="ComplyMgmt.ai"/>`
		} else {
			head += `<strong>complymgmt.ai</strong>`
		}
		head += `<div class="word">COMPLY RECORDS</div></div><div><div class="rh">REGISTER ADVISORY<br>READ THIS FIRST</div>` + estHead + `<div class="prep">Prepared by Karma Management Global Consulting Solutions</div></div></div><hr class="rule"/>`
		// The footer is the page number only. Finding codes stay in the body.
		fmt.Fprintf(&b, `<div class="pg">%s%s<div class="ft">Section page %d of %d</div></div>`, head, p, i+1, len(pages))
	}
	b.WriteString(`</body></html>`)
	return b.Bytes(), len(pages), nil
}

func advisoryPrintPlan(pages int) render.PrintPlan {
	plan := render.PrintPlan{AllowedFonts: []string{"LiberationSans", "NotoSansKannada"}}
	for i := 0; i < pages; i++ {
		plan.Pages = append(plan.Pages, render.A4Portrait)
	}
	return plan
}

func advisoryPrintSkipped(err error) bool {
	if err == nil || errors.Is(err, errAdvisoryPrinterBusy) {
		return err != nil
	}
	var be *render.BlockedError
	return errors.As(err, &be)
}

func (s *Server) bundleAdvisoryPDF(ctx context.Context, b Bundle, summary []byte) ([]byte, error) {
	doc, err := bundleAdvisoryFromSummary(summary)
	if err != nil {
		return nil, err
	}
	orgName := ""
	if org, err := s.repo.Org(b.OrgID); err == nil {
		orgName = org.Name
	}
	meta := bundleAdvisoryMeta{
		Org: orgName, BundleID: b.ID, Period: bundlePeriodText(b.Request.PeriodFrom, b.Request.PeriodTo), Prepared: s.now(),
		PrintAnyway: b.Request.PrintAnyway,
	}
	s.bundleAdvisoryCover(b, &doc, &meta)
	htmlDoc, pages, err := bundleAdvisoryHTML(doc, meta)
	if err != nil {
		return nil, err
	}
	select {
	case s.previewSem <- struct{}{}:
		defer func() { <-s.previewSem }()
	default:
		return nil, errAdvisoryPrinterBusy
	}
	if ctx == nil {
		ctx = context.Background()
	}
	ctx, cancel := context.WithTimeout(ctx, 90*time.Second)
	defer cancel()
	pdf, _, err := render.PrintHTML(ctx, htmlDoc, advisoryPrintPlan(pages))
	return pdf, err
}

func zipNamed(data []byte, name string) ([]byte, bool, error) {
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return nil, false, err
	}
	for _, f := range zr.File {
		if f.Name != name {
			continue
		}
		rc, err := f.Open()
		if err != nil {
			return nil, false, err
		}
		b, err := io.ReadAll(io.LimitReader(rc, 32<<20))
		rc.Close()
		if err != nil {
			return nil, false, err
		}
		return b, true, nil
	}
	return nil, false, nil
}

// GET /bundles/{id}/advisory.pdf. Same capability, scope, approval and trial
// charge as the bundle ZIP. The file is advisory.pdf inside that ZIP when
// Chromium was configured at assembly; otherwise it is printed now.
func (s *Server) handleBundleAdvisoryPDF(w http.ResponseWriter, r *http.Request, p params, a *authCtx) *apiError {
	b, err := s.repo.Bundle(a.Org.ID, p["id"])
	if err != nil {
		return repoErr(err)
	}
	if !bundleInScope(a, b) {
		return errNotFoundAPI
	}
	if b.Status == "failed" && s.bundleWithheld(b) {
		// E2E e683c0d item 6: every register was withheld by a statutory
		// check (INTE-002). No register was delivered, so there is no ZIP,
		// approval or download charge; the advisory that explains the
		// withhold is printed now from the same checks.
		return s.writeAdvisoryPDFNow(w, r, b)
	}
	if b.ZipSHA256 == "" || (b.Status != "done" && b.Status != "partial") {
		return errf(http.StatusConflict, "bundle_not_ready", "bundle is %s; the advisory is available when the bundle is done or partial, or when the registers were withheld by a statutory check", b.Status)
	}
	if _, e := s.requireApprovedDownload(a, b); e != nil {
		return e
	}
	zipBytes, err := s.arts.Get(b.OrgID, "bundles/"+b.ID+".zip")
	if err != nil {
		return repoErr(err)
	}
	if sha256Hex(zipBytes) != b.ZipSHA256 {
		return errf(http.StatusInternalServerError, "integrity", "stored bundle failed its integrity check")
	}
	pdf, ok, err := zipNamed(zipBytes, bundleAdvisoryZipName)
	if err != nil {
		return errf(http.StatusInternalServerError, "integrity", "the bundle archive could not be read")
	}
	if !ok {
		var ae *apiError
		if pdf, ae = s.printAdvisoryNow(r, w, b); ae != nil {
			return ae
		}
	}
	if e := s.chargeDownload(a, b.ID); e != nil {
		return e
	}
	writeAdvisoryPDF(w, pdf)
	return nil
}

// bundleWithheld: the bundle failed because a statutory check withholds
// its registers (the decision registerBlockDecision makes).
func (s *Server) bundleWithheld(b Bundle) bool {
	if b.Request.PrintAnyway {
		return false
	}
	for _, blk := range s.bundleChecks(b).blocks {
		if blockWithholds(blk) {
			return true
		}
	}
	return false
}

// printAdvisoryNow prints the advisory from the bundle scope's checks.
func (s *Server) printAdvisoryNow(r *http.Request, w http.ResponseWriter, b Bundle) ([]byte, *apiError) {
	vs, ready := s.validationSummary(b)
	if !ready {
		return nil, errf(http.StatusUnprocessableEntity, "no_summary", "the mandatory summary for this bundle could not be prepared")
	}
	pdf, err := s.bundleAdvisoryPDF(r.Context(), b, vs)
	if err != nil {
		if errors.Is(err, errAdvisoryPrinterBusy) {
			w.Header().Set("Retry-After", "5")
			return nil, errf(http.StatusTooManyRequests, "renderer_busy", "the PDF printer is busy; try again in a few seconds")
		}
		var be *render.BlockedError
		if errors.As(err, &be) {
			return nil, errf(http.StatusServiceUnavailable, "pdf_engine_unavailable", "PDF printing is not configured on this server; the mandatory summary is in validation-summary.json inside the bundle")
		}
		return nil, errf(http.StatusInternalServerError, "print_failed", "the advisory could not be printed: %s", truncate(err.Error(), 200))
	}
	return pdf, nil
}

func (s *Server) writeAdvisoryPDFNow(w http.ResponseWriter, r *http.Request, b Bundle) *apiError {
	pdf, ae := s.printAdvisoryNow(r, w, b)
	if ae != nil {
		return ae
	}
	writeAdvisoryPDF(w, pdf)
	return nil
}

func writeAdvisoryPDF(w http.ResponseWriter, pdf []byte) {
	w.Header().Set("Content-Type", "application/pdf")
	w.Header().Set("Content-Disposition", `attachment; filename="advisory.pdf"`)
	w.Header().Set("X-Records-Note", "Advisory, not legal advice. Mandatory checks only.")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(pdf)
}
