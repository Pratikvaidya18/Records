// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

// RUN10 Optional advisory: one advisory report in three versions, built from
// the same validation run of one dataset, wage period and scope.
//
//	payroll     row-level corrections for the payroll file (employee code,
//	            component, what is wrong, the exact fix, rule and citation,
//	            the register or return it blocks)
//	compliance  by obligation: registers and returns at risk, overdue
//	            returns, possible exposure, evidence, owners and due dates
//	management  the same findings with no employee names or codes, plus
//	            locations and companies ranked, effort and cost, decisions
//	            and what the managed service can take on
//
// Every version has the same structure: cover, executive summary, scope and
// limitations, findings by statute as numbered paragraphs (observation,
// legal provision, risk, rating, recommendation, do's and don'ts, owner and
// date), penalty consequences, action plan and annexures. Exposure text comes
// from the penalty reference library and is never a computed liability.
// Advisory never changes or hides a mandatory finding.

import (
	"encoding/json"
	"fmt"
	"net/http"
	"regexp"
	"sort"
	"strings"
	"time"

	"interim-registers/compliance"
	"interim-registers/workforce"
)

const (
	advisoryLabel        = "Advisory, not legal advice"
	advisoryFooter       = "Advisory, not legal advice; verify with your adviser"
	advisoryVersion      = "advisory-report-v2"
	advisoryBrand        = "ComplyMgmt.ai Records"
	advisoryDisclaimer   = "This report is advisory and is not legal advice. It is prepared by software from the data supplied and the rules in force in this build; no expert has reviewed it unless an expert review is shown as completed. Penalty text is reference material from public sources, not a calculation of liability. Confirm any change to pay structure or practice with your adviser. It does not change any mandatory check, and resolving the mandatory findings remains required."
	advisoryConfidential = "Confidential. Prepared for the named organisation's internal use. Do not circulate outside the organisation without its consent."
	// advisoryWagesURL is the wage restructuring flow on wages.complymgmt.ai
	// (three steps: review the structure, model options, decide).
	advisoryWagesURL = "https://wages.complymgmt.ai"
)

// advisoryAudiences are the report versions in display order.
var advisoryAudiences = []struct {
	ID     string `json:"id"`
	Label  string `json:"label"`
	Reader string `json:"reader"`
}{
	{"payroll", "Payroll processor", "Row-level fixes for the payroll file"},
	{"compliance", "Compliance executive", "Obligations at risk, exposure, evidence and owners"},
	{"management", "Management", "Summary: score, risks, cost and decisions; no employee data"},
}

func (s *Server) registerAdvisoryRoutes() {
	rt := s.router
	rt.addCap("GET", "/advisory", "advisory.read", s.handleAdvisory)
	rt.addCap("GET", "/advisory/report.pdf", "advisory.read", s.handleAdvisoryPDF)
	rt.addCap("GET", "/advisory/report.xlsx", "advisory.read", s.handleAdvisoryXLSX)
}

// ---------- model ----------

type advisoryCitation struct {
	RuleID   string `json:"rule_id"`
	Title    string `json:"title"`
	LegalRef string `json:"legal_ref"`
	Source   string `json:"source"`
	Status   string `json:"status"`
	Link     string `json:"link"`
	LinkName string `json:"link_label"`
}

// advisoryFinding is one row-level exception.
type advisoryFinding struct {
	ID           string           `json:"id"`
	Para         string           `json:"para"`
	Check        string           `json:"check"`
	Tier         string           `json:"tier"`
	Category     string           `json:"category"`
	Statute      string           `json:"statute"`
	Severity     string           `json:"severity"`
	Blocking     bool             `json:"blocking"`
	EmployeeCode string           `json:"employee_code,omitempty"`
	LocationID   string           `json:"location_id,omitempty"`
	LocationName string           `json:"location_name,omitempty"`
	Period       string           `json:"period,omitempty"`
	Component    string           `json:"component,omitempty"`
	Observed     string           `json:"observed,omitempty"`
	Expected     string           `json:"expected,omitempty"`
	Problem      string           `json:"problem"`
	Fix          string           `json:"fix"`
	Blocks       []string         `json:"blocks"`
	Citation     advisoryCitation `json:"citation"`
}

type advisoryProvision struct {
	Act        string           `json:"act"`
	Section    string           `json:"section_rule"`
	Forms      []string         `json:"forms"`
	Paraphrase string           `json:"paraphrase"`
	Citation   advisoryCitation `json:"citation"`
	Footnote   int              `json:"footnote"`
}

type advisoryRisk struct {
	Exposure     string   `json:"possible_exposure"`
	PenaltyIDs   []string `json:"penalty_ids"`
	NoPenalty    bool     `json:"no_penalty_on_file"`
	Inspection   string   `json:"inspection"`
	Reputational string   `json:"reputational"`
}

// advisoryPara is one numbered finding paragraph (a check, aggregated).
type advisoryPara struct {
	No             string            `json:"no"`
	Check          string            `json:"check"`
	Title          string            `json:"title"`
	Statute        string            `json:"statute"`
	Tier           string            `json:"tier"`
	Category       string            `json:"category"`
	Severity       string            `json:"severity"`
	Likelihood     string            `json:"likelihood"`
	RAG            string            `json:"rag"`
	Blocking       int               `json:"blocking"`
	Count          int               `json:"count"`
	Employees      int               `json:"employees"`
	Locations      []string          `json:"locations"`
	Observation    string            `json:"observation"`
	Examples       []string          `json:"examples"`
	Provision      advisoryProvision `json:"provision"`
	Risk           advisoryRisk      `json:"risk"`
	Recommendation string            `json:"recommendation"`
	Dos            []string          `json:"dos"`
	Donts          []string          `json:"donts"`
	Owner          string            `json:"owner"`
	Due            string            `json:"due"`
	Evidence       []string          `json:"evidence"`
	Task           *advisoryTask     `json:"task,omitempty"`
	codes          []string
	sample         []workforce.Finding
}

type advisoryGroup struct {
	No     string         `json:"no"`
	Code   string         `json:"code"`
	Name   string         `json:"name"`
	Act    string         `json:"act"`
	Link   string         `json:"link"`
	RAG    string         `json:"rag"`
	Counts map[string]int `json:"counts"`
	Paras  []advisoryPara `json:"paras"`
}

type advisoryTask struct {
	Title    string       `json:"title"`
	Type     string       `json:"type"`
	Severity string       `json:"severity"`
	Location string       `json:"location_id,omitempty"`
	Period   string       `json:"period,omitempty"`
	Link     WorkTaskLink `json:"link"`
	DueDate  string       `json:"due_date"`
	Summary  string       `json:"summary"`
}

type advisoryReturn struct {
	ID         string        `json:"id"`
	Obligation string        `json:"obligation"`
	Location   string        `json:"location"`
	Period     string        `json:"period"`
	DueDate    string        `json:"due_date"`
	Status     string        `json:"status"`
	Exposure   string        `json:"possible_exposure"`
	Evidence   string        `json:"evidence_to_collect"`
	Owner      string        `json:"owner"`
	Task       *advisoryTask `json:"task,omitempty"`
}

type advisoryPenaltyRow struct {
	ID          string          `json:"id"`
	Statutes    []string        `json:"statutes"`
	Provision   string          `json:"provision"`
	Offence     string          `json:"offence"`
	Penalty     string          `json:"fine_imprisonment"`
	Compounding string          `json:"compounding"`
	Rectify     string          `json:"if_not_rectified"`
	Sources     []PenaltySource `json:"sources"`
	Paras       []string        `json:"paras"`
}

type advisoryAction struct {
	Horizon  string        `json:"horizon"` // immediate | 30 days | 90 days
	Action   string        `json:"action"`
	Owner    string        `json:"owner"`
	Due      string        `json:"due"`
	Evidence string        `json:"evidence"`
	Link     string        `json:"link,omitempty"`
	Para     string        `json:"para,omitempty"`
	Task     *advisoryTask `json:"task,omitempty"`
}

type advisoryRank struct {
	Name     string `json:"name"`
	Findings int    `json:"findings"`
	Blocking int    `json:"blocking"`
	Weight   int    `json:"risk_weight"`
	RAG      string `json:"rag"`
}

type advisoryDecision struct {
	Decision string `json:"decision"`
	Why      string `json:"why"`
	Link     string `json:"link,omitempty"`
}

type advisoryHeat struct {
	Statutes []string          `json:"statutes"`
	Rows     []advisoryHeatRow `json:"rows"`
}

type advisoryHeatRow struct {
	Location string             `json:"location"`
	Cells    []advisoryHeatCell `json:"cells"`
}

type advisoryHeatCell struct {
	Statute string `json:"statute"`
	RAG     string `json:"rag"` // R | A | G | "" (nothing found)
	Count   int    `json:"count"`
}

type advisorySummary struct {
	RAG         string              `json:"rag"`
	RAGCounts   map[string]int      `json:"rag_counts"`
	Counts      map[string]int      `json:"counts"`
	Score       *int                `json:"score"`
	ScoreNote   string              `json:"score_note"`
	Trend       []map[string]any    `json:"trend"`
	Heat        advisoryHeat        `json:"heat"`
	ByStatute   []map[string]any    `json:"by_statute"`
	TopRisks    []string            `json:"top_risks"`
	Decisions   []advisoryDecision  `json:"decisions"`
	Locations   []advisoryRank      `json:"locations_ranked,omitempty"`
	Companies   []advisoryRank      `json:"companies_ranked,omitempty"`
	EffortHours float64             `json:"effort_hours"`
	EffortBasis string              `json:"effort_basis"`
	Costs       []map[string]string `json:"costs,omitempty"`
	Managed     []string            `json:"managed_service,omitempty"`
}

type advisoryScope struct {
	DataUsed    []string            `json:"data_used"`
	TierNote    string              `json:"tier_note"`
	NotRun      []string            `json:"checks_not_run"`
	NotRunCount int                 `json:"checks_not_run_count"`
	Unchecked   []string            `json:"unchecked"`
	Sources     []map[string]string `json:"legal_sources"`
	Limitations []string            `json:"limitations"`
}

type advisoryTrace struct {
	Para       string `json:"para"`
	Employee   string `json:"employee"`
	Field      string `json:"field"`
	Observed   string `json:"observed"`
	Expected   string `json:"expected"`
	Rule       string `json:"rule"`
	Parameters string `json:"parameters"`
}

type advisoryAnnex struct {
	Exceptions      []advisoryFinding   `json:"exceptions"`
	ExceptionsTotal int                 `json:"exceptions_total"`
	ExceptionsByLoc []map[string]any    `json:"exceptions_by_location,omitempty"`
	Trace           []advisoryTrace     `json:"calculation_trace"`
	Registers       []string            `json:"registers_reviewed"`
	Returns         []advisoryReturn    `json:"returns_reviewed"`
	Glossary        []map[string]string `json:"glossary"`
}

type advisoryFootnote struct {
	N    int    `json:"n"`
	Text string `json:"text"`
	Link string `json:"link,omitempty"`
}

type advisoryReport struct {
	Label           string               `json:"label"`
	Footer          string               `json:"footer"`
	Brand           string               `json:"brand"`
	Disclaimer      string               `json:"disclaimer"`
	Confidentiality string               `json:"confidentiality"`
	Audience        string               `json:"audience"`
	AudienceName    string               `json:"audience_label"`
	Audiences       any                  `json:"audiences"`
	Version         string               `json:"report_version"`
	SnapshotHash    string               `json:"data_snapshot_hash"`
	GeneratedAt     time.Time            `json:"generated_at"`
	PreparedBy      string               `json:"prepared_by"`
	ReviewedBy      string               `json:"reviewed_by"`
	ExpertState     string               `json:"expert_review"`
	Tier            string               `json:"tier"`
	OrgName         string               `json:"org_name"`
	Entities        []string             `json:"entities"`
	Dataset         map[string]any       `json:"dataset"`
	Period          string               `json:"period"`
	Regime          string               `json:"regime"`
	Locations       []string             `json:"locations"`
	Summary         advisorySummary      `json:"summary"`
	Scope           advisoryScope        `json:"scope"`
	Groups          []advisoryGroup      `json:"groups"`
	Returns         []advisoryReturn     `json:"returns_at_risk"`
	Penalties       []advisoryPenaltyRow `json:"penalties"`
	Plan            []advisoryAction     `json:"action_plan"`
	NextSteps       []advisoryAction     `json:"next_steps"`
	Annex           advisoryAnnex        `json:"annexures"`
	Footnotes       []advisoryFootnote   `json:"footnotes"`
	Mandatory       map[string]any       `json:"mandatory"`
	Decisions       []map[string]string  `json:"classification_decisions"`
	Restructure     map[string]string    `json:"restructure,omitempty"`
	Parameters      []workforce.ParamUse `json:"parameters"`
	Assumptions     []string             `json:"assumptions"`
	AINarrative     map[string]any       `json:"ai_narrative,omitempty"` // accepted AI summary (ai_advisory.go)
	findings        []workforce.Finding  // calculation traces sheet (rules_trace_export.go)
}

// advisoryInput is everything one report is built from.
type advisoryInput struct {
	a        *authCtx
	ds       workforce.Dataset
	sub      workforce.Dataset
	locs     []workforce.Location
	period   string
	tier     string
	audience string
	report   workforce.ValidationReport
	restruct *workforce.RestructureReport
	now      time.Time
	owners   map[string]string
	locName  map[string]string
}

func severityRank(s string) int {
	return map[string]int{"critical": 0, "error": 1, "warning": 2, "info": 3}[s]
}

// ---------- input ----------

func advisoryValidAudience(id string) bool {
	for _, x := range advisoryAudiences {
		if x.ID == id {
			return true
		}
	}
	return false
}

func (s *Server) advisoryInputFor(a *authCtx, r *http.Request) (*advisoryInput, *apiError) {
	q := r.URL.Query()
	audience := q.Get("audience")
	if audience == "" {
		audience = "compliance"
	}
	if !advisoryValidAudience(audience) {
		return nil, errf(http.StatusBadRequest, "invalid_audience", "audience must be payroll, compliance or management")
	}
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
	in := &advisoryInput{a: a, ds: ds, sub: sub, locs: locs, period: period, tier: tier, audience: audience, now: s.now(),
		owners: s.advisoryOwners(a.Org.ID), locName: map[string]string{}}
	for _, l := range locs {
		in.locName[l.ID] = l.Name
	}
	comp := s.compForCtx(a)
	rep, err := safeCall(func() workforce.ValidationReport { return comp.Validate(sub, locs, []string{period}, tier) })
	if err != nil {
		return nil, errf(http.StatusInternalServerError, "compliance_failed", "the checks could not be completed")
	}
	in.report = rep
	if tier == workforce.TierPlatinum {
		if rs, err := safeCall(func() workforce.RestructureReport { return comp.Restructure(sub, period) }); err == nil {
			in.restruct = &rs
		}
	}
	return in, nil
}

// advisoryOwners names who acts on each kind of step: a member holding the
// role when one exists, otherwise the role itself.
func (s *Server) advisoryOwners(orgID string) map[string]string {
	out := map[string]string{"payroll": "Payroll processor", "compliance": "Compliance executive", "management": "Management", "reviewer": "Independent reviewer"}
	users, err := s.repo.ListUsers(orgID)
	if err != nil {
		return out
	}
	pick := map[string][]string{"payroll": {"preparer", "company_user", "consultant_preparer", "contractor_preparer"},
		"compliance": {"company_admin", "consultant_admin", "contractor_admin", "group_admin"}, "reviewer": {"reviewer", "client_approver"}}
	for key, roles := range pick {
		if name := advisoryFirstWithRole(users, roles); name != "" {
			out[key] = name + " (" + out[key] + ")"
		}
	}
	return out
}

func advisoryFirstWithRole(users []User, roles []string) string {
	for _, role := range roles {
		for _, u := range users {
			if u.Role == role {
				return u.Name
			}
		}
	}
	return ""
}

func advisoryDue(now time.Time, days int) string { return now.AddDate(0, 0, days).Format("2006-01-02") }

// ---------- assembly ----------

func (s *Server) buildAdvisory(a *authCtx, r *http.Request) (*advisoryReport, *apiError) {
	in, e := s.advisoryInputFor(a, r)
	if e != nil {
		return nil, e
	}
	return s.advisoryFrom(in), nil
}

// advisoryFrom assembles the report version for the input's audience.
func (s *Server) advisoryFrom(in *advisoryInput) *advisoryReport {
	rows := advisoryRows(in)
	rep := s.advisoryHead(in)
	rep.Groups = advisoryGroups(in, rows)
	rep.Footnotes = advisoryNumberFootnotes(rep.Groups)
	rep.Returns = s.advisoryReturns(in)
	rep.Penalties = advisoryPenaltyTable(in, rep.Groups)
	rep.Summary = s.advisorySummaryFor(in, rep, rows)
	rep.Scope = advisoryScopeFor(in, rep)
	rep.Plan = advisoryPlan(in, rep)
	rep.NextSteps = rep.Plan
	rep.Annex = s.advisoryAnnexFor(in, rep, rows)
	if in.audience == "management" {
		rep = advisoryMaskForManagement(rep, in.ds.Employees)
	}
	rep.AINarrative = s.aiAcceptedNarrative(in.a.Org.ID, rep.SnapshotHash, in.audience) // workstream AI: accepted summary only
	return rep
}

func (s *Server) advisoryHead(in *advisoryInput) *advisoryReport {
	label := ""
	for _, x := range advisoryAudiences {
		if x.ID == in.audience {
			label = x.Label
		}
	}
	rep := &advisoryReport{Label: advisoryLabel, Footer: advisoryFooter, Brand: advisoryBrand, Disclaimer: advisoryDisclaimer, Confidentiality: advisoryConfidential,
		Audience: in.audience, AudienceName: label, Audiences: advisoryAudiences, Version: advisoryVersion, SnapshotHash: s.advisorySnapshotHash(in),
		GeneratedAt: in.now, Tier: in.tier, Period: in.period, Regime: s.comp.Regime(in.period), OrgName: in.a.Org.Name,
		PreparedBy:  advisoryBrand + " (automated), generated by " + in.a.User.Name,
		ReviewedBy:  "Not reviewed. An expert review is recorded only after a Karma advisor completes it.",
		ExpertState: "Not reviewed by an expert. Use “Request a Karma advisor” to ask for a review; a request is not a review.",
		Dataset:     map[string]any{"id": in.ds.ID, "name": in.ds.Name, "origin": in.ds.Origin, "source_hash": in.ds.SourceHash},
		Parameters:  in.report.Parameters, Decisions: []map[string]string{}}
	rep.findings = in.report.Findings
	for _, l := range in.locs {
		rep.Locations = append(rep.Locations, l.Name)
	}
	rep.Entities = s.advisoryEntityNames(in)
	blocking, mandatory := 0, map[string]int{}
	for _, f := range in.report.Findings {
		if f.Blocking {
			blocking++
		}
		if f.Tier == workforce.TierFree || f.Tier == workforce.TierBasic {
			mandatory[f.Severity]++
		}
	}
	rep.Mandatory = map[string]any{"by_severity": mandatory, "blocking": blocking,
		"note": "Mandatory checks stay required whatever this report says: resolve them in Mandatory checks."}
	for _, c := range s.scopedClassList(in.a.Org.ID, s.clientScope(in.a)) {
		if c.Class != "" {
			rep.Decisions = append(rep.Decisions, map[string]string{"key": c.Key, "class": c.Class, "clause": c.Clause, "note": c.Note})
		}
	}
	if rs := in.restruct; rs != nil {
		rep.Restructure = map[string]string{"employees_with_excess": rs.Summary["employees_with_excess"], "employees": rs.Summary["employees"],
			"total_excess": rs.Summary["total_excess_over_50pct"], "employer_pf_delta_per_month": rs.Summary["total_employer_pf_delta_per_month"]}
	}
	rep.Assumptions = []string{
		"Scope: the dataset, wage period and locations shown; nothing outside them was examined.",
		"Facts are used exactly as supplied; blanks are not supplied (never zero) and checks that need them are listed as not checked.",
		"Earning components without an organisation classification use the engine's documented default treatment under s.2(y).",
		"Penalty and exposure text is reference material from public sources, not a calculation of liability; verify with your adviser.",
	}
	return rep
}

func (s *Server) advisoryEntityNames(in *advisoryInput) []string {
	ents, err := s.repo.ListEntities(in.a.Org.ID)
	if err != nil {
		return []string{}
	}
	used := map[string]bool{}
	for _, l := range in.locs {
		used[l.EntityID] = true
	}
	out := []string{}
	for _, e := range ents {
		if used[e.ID] {
			out = append(out, e.Name)
		}
	}
	return out
}

// advisorySnapshotHash identifies the exact data and settings a report was
// built from, so two prints can be compared.
func (s *Server) advisorySnapshotHash(in *advisoryInput) string {
	parts := []string{"advisory-snapshot-v1", advisoryVersion, in.ds.ID, in.ds.SourceHash, in.period, in.tier, in.report.CatalogueVersion}
	for _, l := range in.locs {
		parts = append(parts, l.ID)
	}
	for _, c := range s.scopedClassList(in.a.Org.ID, s.clientScope(in.a)) {
		parts = append(parts, c.Key+"="+c.Class+c.Clause)
	}
	parts = append(parts, fmt.Sprint(len(in.report.Findings)))
	return bHashParts(parts...)
}

// ---------- rows and citations ----------

// advisoryCite resolves the citation of a finding from the rule catalogue,
// falling back to the provenance the finding carries.
func advisoryCite(f workforce.Finding) (advisoryCitation, string, []string, string) {
	c := advisoryCitation{RuleID: f.RuleID, LegalRef: f.LegalRef, Source: f.Rule.Source, Status: f.Rule.Status}
	category, paraphrase := f.Family, ""
	var blocks []string
	if rule, ok := compliance.RuleByID(f.RuleID); ok && f.RuleID != "" {
		c.Title, paraphrase = rule.Title, rule.Description
		if c.LegalRef == "" {
			c.LegalRef = rule.LegalRef
		}
		if rule.Provenance.Source != "" {
			c.Source, c.Status = rule.Provenance.Source, rule.Provenance.Status
		}
		if category == "" {
			category = rule.Family
		}
		blocks = append(blocks, rule.Flags.RegistersBlocked...)
	}
	if c.Title == "" {
		for _, ci := range compliance.Catalogue {
			if ci.Code == f.Check {
				c.Title = ci.Title
				if c.Source == "" {
					c.Source, c.Status = ci.Rule.Source, ci.Rule.Status
				}
			}
		}
	}
	if c.LegalRef == "" {
		c.LegalRef = c.Source
	}
	if c.Title == "" {
		c.Title = f.Check
	}
	if category == "" {
		category = "data_quality"
	}
	return c, category, blocks, paraphrase
}

// advisoryFix states the exact change to the payroll file.
func advisoryFix(f workforce.Finding) string {
	fix := strings.TrimSpace(f.Remedy)
	if rule, ok := compliance.RuleByID(f.RuleID); ok && rule.FixHint != "" && fix == "" {
		fix = rule.FixHint
	}
	if f.Field != "" && f.Expected != "" {
		now := f.Observed
		if now == "" {
			now = "blank"
		}
		exact := fmt.Sprintf("Set %s to %s (the file shows %s).", f.Field, f.Expected, now)
		if fix == "" {
			return exact
		}
		return exact + " " + fix
	}
	if fix == "" {
		fix = "Correct the source record and upload the file again."
	}
	return fix
}

func advisoryRows(in *advisoryInput) []advisoryFinding {
	out := make([]advisoryFinding, 0, len(in.report.Findings))
	for _, f := range in.report.Findings {
		cite, category, blocks, _ := advisoryCite(f)
		st := advisoryStatuteFor(category, cite.LegalRef)
		cite.Link, cite.LinkName = advisoryCitationLink(cite.Source, st)
		if len(blocks) == 0 && f.Blocking {
			blocks = []string{"registers and returns of " + f.Period + " until fixed"}
		}
		if blocks == nil {
			blocks = []string{}
		}
		out = append(out, advisoryFinding{ID: f.ID, Check: f.Check, Tier: f.Tier, Category: category, Statute: st.Code, Severity: f.Severity,
			Blocking: f.Blocking, EmployeeCode: f.Employee, LocationID: f.LocationID, LocationName: in.locName[f.LocationID], Period: f.Period,
			Component: f.Field, Observed: f.Observed, Expected: f.Expected, Problem: f.Message, Fix: advisoryFix(f), Blocks: blocks, Citation: cite})
	}
	sort.SliceStable(out, func(i, j int) bool {
		a, b := out[i], out[j]
		if a.Blocking != b.Blocking {
			return a.Blocking
		}
		if severityRank(a.Severity) != severityRank(b.Severity) {
			return severityRank(a.Severity) < severityRank(b.Severity)
		}
		return a.EmployeeCode < b.EmployeeCode
	})
	return out
}

// advisoryMaskForManagement removes every employee identifier: the
// management version is shared beyond payroll. Examples and row-level
// exceptions are dropped, then any employee code or name left in free text
// (a rule's own message can quote one) is replaced as a whole word.
func advisoryMaskForManagement(rep *advisoryReport, emps []workforce.Employee) *advisoryReport {
	for gi := range rep.Groups {
		for pi := range rep.Groups[gi].Paras {
			rep.Groups[gi].Paras[pi].Examples = []string{}
		}
	}
	rep.Annex.Exceptions = []advisoryFinding{}
	for i := range rep.Annex.Trace {
		rep.Annex.Trace[i].Employee = "masked"
	}
	var words []string
	for _, e := range emps {
		for _, w := range []string{e.Code, e.Name} {
			if strings.TrimSpace(w) != "" {
				words = append(words, regexp.QuoteMeta(w))
			}
		}
	}
	if len(words) == 0 {
		return rep
	}
	sort.Slice(words, func(i, j int) bool { return len(words[i]) > len(words[j]) })
	re := regexp.MustCompile(`\b(?:` + strings.Join(words, "|") + `)\b`)
	js, err := json.Marshal(rep)
	if err != nil {
		return rep
	}
	var out advisoryReport
	if err := json.Unmarshal(re.ReplaceAll(js, []byte("[employee]")), &out); err != nil {
		return rep
	}
	out.Audiences = advisoryAudiences
	return &out
}

func (s *Server) handleAdvisory(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	rep, e := s.buildAdvisory(a, r)
	if e != nil {
		return e
	}
	writeJSON(w, http.StatusOK, rep)
	return nil
}
