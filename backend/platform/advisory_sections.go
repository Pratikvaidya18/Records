// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

// The sections of the advisory report: findings by statute, penalty
// consequences, summary, scope, action plan and annexures.

import (
	"fmt"
	"math/big"
	"regexp"
	"sort"
	"strings"

	"interim-registers/compliance"
	"interim-registers/workforce"
)

// ---------- section 3: findings by statute ----------

func advisoryEmployeeCount(in *advisoryInput) int {
	seen := map[string]bool{}
	for _, m := range in.sub.Months {
		seen[m.EmployeeCode] = true
	}
	return len(seen)
}

func advisoryLikelihood(affected, total, count int) string {
	if total == 0 {
		total = 1
	}
	if affected == 0 {
		affected = count
	}
	switch pct := affected * 100 / total; {
	case pct >= 20:
		return "high"
	case pct >= 5:
		return "medium"
	}
	return "low"
}

// advisoryRAG rates a paragraph from its severity, blocking and likelihood.
func advisoryRAG(severity string, blocking bool, likelihood string) string {
	switch {
	case blocking || severity == "critical" || (severity == "error" && likelihood == "high"):
		return "Red"
	case severity == "error" || (severity == "warning" && likelihood != "low"):
		return "Amber"
	}
	return "Green"
}

var advisoryRAGDays = map[string]int{"Red": 7, "Amber": 30, "Green": 90}

func advisoryGroups(in *advisoryInput, rows []advisoryFinding) []advisoryGroup {
	total := advisoryEmployeeCount(in)
	byCheck := map[string]*advisoryPara{}
	var order []string
	for i := range rows {
		f := &rows[i]
		p := byCheck[f.Check]
		if p == nil {
			p = advisoryNewPara(in, f)
			byCheck[f.Check] = p
			order = append(order, f.Check)
		}
		advisoryAddRow(p, f, in)
	}
	groups := []advisoryGroup{}
	for _, st := range advisoryStatutes {
		g := advisoryGroup{Code: st.Code, Name: st.Name, Act: st.Act, Link: st.Link, Counts: map[string]int{}, Paras: []advisoryPara{}}
		for _, code := range order {
			if p := byCheck[code]; p.Statute == st.Code {
				advisoryFinishPara(in, p, st, total)
				g.Paras = append(g.Paras, *p)
			}
		}
		if len(g.Paras) == 0 {
			continue
		}
		advisorySortParas(g.Paras)
		g.RAG = "Green"
		for _, p := range g.Paras {
			g.Counts[p.RAG]++
			g.Counts["findings"] += p.Count
			if advisoryRAGRank(p.RAG) < advisoryRAGRank(g.RAG) {
				g.RAG = p.RAG
			}
		}
		groups = append(groups, g)
	}
	for gi := range groups {
		groups[gi].No = fmt.Sprintf("3.%d", gi+1)
		for pi := range groups[gi].Paras {
			p := &groups[gi].Paras[pi]
			p.No = fmt.Sprintf("3.%d.%d", gi+1, pi+1)
			for i := range rows {
				if rows[i].Check == p.Check {
					rows[i].Para = p.No
				}
			}
		}
	}
	return groups
}

func advisoryRAGRank(r string) int { return map[string]int{"Red": 0, "Amber": 1, "Green": 2}[r] }

func advisorySortParas(ps []advisoryPara) {
	sort.SliceStable(ps, func(i, j int) bool {
		if advisoryRAGRank(ps[i].RAG) != advisoryRAGRank(ps[j].RAG) {
			return advisoryRAGRank(ps[i].RAG) < advisoryRAGRank(ps[j].RAG)
		}
		return ps[i].Count > ps[j].Count
	})
}

func advisoryNewPara(in *advisoryInput, f *advisoryFinding) *advisoryPara {
	rule, _ := compliance.RuleByID(f.Citation.RuleID)
	para := strings.TrimSpace(rule.Description)
	if para == "" {
		para = f.Citation.Title + "."
	}
	return &advisoryPara{Check: f.Check, Title: f.Citation.Title, Statute: f.Statute, Tier: f.Tier, Category: f.Category, Severity: f.Severity,
		Locations: []string{}, Examples: []string{},
		Provision: advisoryProvision{Section: advisorySectionOf(f.Citation.LegalRef), Forms: append([]string{}, f.Blocks...), Paraphrase: para, Citation: f.Citation}}
}

func advisoryAddRow(p *advisoryPara, f *advisoryFinding, in *advisoryInput) {
	p.Count++
	if f.Blocking {
		p.Blocking++
	}
	if severityRank(f.Severity) < severityRank(p.Severity) {
		p.Severity = f.Severity
	}
	if f.LocationName != "" && !contains(p.Locations, f.LocationName) {
		p.Locations = append(p.Locations, f.LocationName)
	}
	if f.EmployeeCode != "" && !contains(p.codes, f.EmployeeCode) {
		p.codes = append(p.codes, f.EmployeeCode)
	}
	if len(p.sample) < 2 && f.Expected != "" {
		for _, wf := range in.report.Findings {
			if wf.ID == f.ID {
				p.sample = append(p.sample, wf)
			}
		}
	}
	for _, b := range f.Blocks {
		if !contains(p.Provision.Forms, b) {
			p.Provision.Forms = append(p.Provision.Forms, b)
		}
	}
}

// advisoryFinishPara fills the derived parts of a paragraph.
func advisoryFinishPara(in *advisoryInput, p *advisoryPara, st advisoryStatute, total int) {
	sort.Strings(p.codes)
	sort.Strings(p.Locations)
	p.Employees = len(p.codes)
	p.Examples = bFirstN(p.codes, 6)
	p.Likelihood = advisoryLikelihood(p.Employees, total, p.Count)
	p.RAG = advisoryRAG(p.Severity, p.Blocking > 0, p.Likelihood)
	p.Observation = advisoryObservation(p, total)
	p.Provision.Act = st.Act
	if len(p.Provision.Forms) == 0 {
		p.Provision.Forms = []string{"No register or form is named on the rule."}
	}
	p.Risk = advisoryRiskFor(in, st)
	p.Recommendation = advisoryRecommendation(in, p)
	p.Dos = append([]string{advisoryShort(p.Recommendation)}, bFirstN(st.Dos, 2)...)
	p.Donts = bFirstN(st.Donts, 3)
	p.Owner = in.owners[st.Owner]
	p.Due = advisoryDue(in.now, advisoryRAGDays[p.RAG])
	p.Evidence = st.Evidence
	p.Task = &advisoryTask{Title: fmt.Sprintf("%s %s: %s", p.Statute, "finding", advisoryShort(p.Title)), Type: "audit_fix",
		Severity: map[string]string{"Red": "high", "Amber": "medium", "Green": "low"}[p.RAG], Period: in.period, Link: WorkTaskLink{Type: "none"},
		DueDate: p.Due, Summary: "Advisory report paragraph " + p.Check + ". " + p.Recommendation + " Citation: " + p.Provision.Citation.LegalRef}
}

func advisoryObservation(p *advisoryPara, total int) string {
	who := fmt.Sprintf("%d employee(s) of %d in scope", p.Employees, total)
	if p.Employees == 0 {
		who = fmt.Sprintf("%d record(s)", p.Count)
	}
	where := strings.Join(p.Locations, ", ")
	if len(p.Locations) > 4 {
		where = fmt.Sprintf("%d locations", len(p.Locations))
	}
	if where == "" {
		where = "the organisation"
	}
	obs := fmt.Sprintf("%s: %d finding(s) affecting %s at %s.", p.Title, p.Count, who, where)
	if p.Blocking > 0 {
		obs += fmt.Sprintf(" %d of them block the registers or returns of the period.", p.Blocking)
	}
	return obs
}

func advisoryShort(s string) string {
	s = strings.TrimSpace(s)
	if i := strings.Index(s, ". "); i > 0 && i < 160 {
		return s[:i+1]
	}
	return truncate(s, 160)
}

func advisoryRecommendation(in *advisoryInput, p *advisoryPara) string {
	if in.audience == "management" {
		return advisoryGenericFix(in, p)
	}
	fix := ""
	for _, f := range in.report.Findings {
		if f.Check == p.Check {
			fix = advisoryFix(f)
			break
		}
	}
	if rule, ok := compliance.RuleByID(p.Provision.Citation.RuleID); ok && rule.FixHint != "" && !strings.Contains(fix, rule.FixHint) {
		fix = strings.TrimSpace(rule.FixHint + " " + fix)
	}
	if p.Employees > 1 {
		fix = "For each affected employee: " + fix
	}
	return fix + " Then upload the corrected file and run Mandatory checks again."
}

func advisoryRiskFor(in *advisoryInput, st advisoryStatute) advisoryRisk {
	r := advisoryRisk{PenaltyIDs: []string{}, Inspection: advisoryInspection[map[bool]string{true: "payroll", false: "compliance"}[st.Owner == "payroll"]],
		Reputational: advisoryReputationFor(st.Code)}
	lib, err := penalties()
	var parts []string
	for _, id := range advisoryPenaltyIDs(in, st) {
		if err != nil {
			break
		}
		for _, e := range lib.Entries {
			if e.ID == id && !e.Unsourced && e.PenaltySummary != "" {
				r.PenaltyIDs = append(r.PenaltyIDs, id)
				parts = append(parts, e.PenaltySummary+" ("+advisoryProvisionText(e)+")")
			}
		}
	}
	if len(parts) == 0 {
		r.NoPenalty = true
		r.Exposure = "No penalty provision on file in the reference library for this statute; verify with your adviser."
		return r
	}
	r.Exposure = "Possible exposure: " + strings.Join(parts, "; ") + ". Reference only, not a calculation of liability; " + penaltyVerify + "."
	return r
}

// advisoryPenaltyIDs adds the Maharashtra professional tax entry only when
// a location in scope is in Maharashtra: it is a State law.
func advisoryPenaltyIDs(in *advisoryInput, st advisoryStatute) []string {
	if st.Code != "PT" {
		return st.Penalties
	}
	for _, l := range in.locs {
		if strings.EqualFold(l.State, "MH") || strings.EqualFold(l.State, "Maharashtra") {
			return []string{"pt-mh-s9"}
		}
	}
	return nil
}

func advisoryProvisionText(e PenaltyEntry) string {
	old := strings.TrimSpace(e.ProvisionOld + " " + advisoryActShort(e.ActOld))
	if e.ProvisionCode != "" && e.ActCode != "" {
		return old + "; " + e.ProvisionCode + " " + e.ActCode
	}
	return old
}

func advisoryActShort(act string) string {
	if i := strings.Index(act, ";"); i > 0 {
		return act[:i]
	}
	return act
}

// advisoryNumberFootnotes gives each paragraph's citation a footnote number.
func advisoryNumberFootnotes(groups []advisoryGroup) []advisoryFootnote {
	out := []advisoryFootnote{}
	for gi := range groups {
		for pi := range groups[gi].Paras {
			p := &groups[gi].Paras[pi]
			c := p.Provision.Citation
			text := c.LegalRef
			if c.Source != "" && c.Source != c.LegalRef {
				text += ". Source: " + c.Source
			}
			if c.Status != "" {
				text += " [" + strings.ReplaceAll(c.Status, "_", " ") + "]"
			}
			out = append(out, advisoryFootnote{N: len(out) + 1, Text: text, Link: c.Link})
			p.Provision.Footnote = len(out)
		}
	}
	return out
}

// ---------- returns at risk ----------

// advisoryReturns lists returns overdue or due within 30 days in scope.
func (s *Server) advisoryReturns(in *advisoryInput) []advisoryReturn {
	from := periodStart(in.period).AddDate(0, -2, 0).Format("2006-01")
	to := in.now.AddDate(0, 1, 0).Format("2006-01")
	items, _, e := s.calendar(in.a.Org.ID, from, to)
	out := []advisoryReturn{}
	if e != nil {
		return out
	}
	soon := in.now.AddDate(0, 0, 30).Format("2006-01-02")
	for _, it := range items {
		if !in.a.inScope(it.LocationID) || it.Status == "filed" || it.Status == "acknowledged" || it.DueDate > soon {
			continue
		}
		out = append(out, advisoryReturnRow(in, it))
		if len(out) == 40 {
			break
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Status != out[j].Status {
			return out[i].Status == "overdue"
		}
		return out[i].DueDate < out[j].DueDate
	})
	return out
}

func advisoryReturnRow(in *advisoryInput, it workforce.ReturnDue) advisoryReturn {
	overdue := it.ComputedStatus == "overdue" || it.Status == "overdue"
	due := it.DueDate
	if overdue {
		due = advisoryDue(in.now, 3)
	}
	exp := penaltyExposure(penaltyFamilyForAct(it.ActCode))
	if exp == "" {
		exp = "No penalty provision on file in the reference library; verify with your adviser."
	}
	r := advisoryReturn{ID: it.ID, Obligation: it.Obligation, Location: it.LocationName, Period: it.Period, DueDate: it.DueDate,
		Status: map[bool]string{true: "overdue", false: "due"}[overdue], Exposure: exp, Evidence: "Challan and acknowledgement with reference number",
		Owner: in.owners["compliance"]}
	r.Task = &advisoryTask{Title: "File " + it.Obligation + " for " + it.LocationName + " (" + it.Period + ")", Type: "return_evidence",
		Severity: map[bool]string{true: "high", false: "medium"}[overdue], Location: it.LocationID, Period: it.Period,
		Link: WorkTaskLink{Type: "return", ID: it.ID, Label: it.Obligation}, DueDate: due, Summary: "Due " + it.DueDate + ". " + exp}
	return r
}

// ---------- section 4: penalty consequences ----------

var advisoryCompoundRe = regexp.MustCompile(`(?i)compound[^.;]*`)

func advisoryPenaltyTable(in *advisoryInput, groups []advisoryGroup) []advisoryPenaltyRow {
	lib, err := penalties()
	if err != nil {
		return []advisoryPenaltyRow{}
	}
	rows := map[string]*advisoryPenaltyRow{}
	var order []string
	for _, g := range groups {
		for _, p := range g.Paras {
			for _, id := range p.Risk.PenaltyIDs {
				r := rows[id]
				if r == nil {
					r = advisoryPenaltyRowFor(lib, id)
					rows[id] = r
					order = append(order, id)
				}
				if !contains(r.Statutes, g.Code) {
					r.Statutes = append(r.Statutes, g.Code)
				}
				r.Paras = append(r.Paras, p.No)
				if r.Rectify == "" || p.Due < r.Rectify {
					r.Rectify = p.Due
				}
			}
		}
	}
	out := []advisoryPenaltyRow{}
	for _, id := range order {
		r := rows[id]
		r.Rectify = "If not rectified by " + r.Rectify + " (target date of paragraph " + r.Paras[0] + "), the exposure continues and may grow with time; " + penaltyVerify + "."
		out = append(out, *r)
	}
	return out
}

func advisoryPenaltyRowFor(lib penaltyLibrary, id string) *advisoryPenaltyRow {
	for _, e := range lib.Entries {
		if e.ID != id {
			continue
		}
		pen := e.PenaltySummary
		if e.PenaltyDetail != "" {
			pen += " " + e.PenaltyDetail
		}
		comp := "Not stated in the reference; verify with your adviser."
		if m := advisoryCompoundRe.FindString(e.PenaltyDetail + " " + e.PenaltySummary); m != "" {
			comp = m + "."
		}
		return &advisoryPenaltyRow{ID: e.ID, Statutes: []string{}, Provision: advisoryProvisionText(e), Offence: e.Obligation, Penalty: strings.TrimSpace(pen),
			Compounding: comp, Sources: e.Sources}
	}
	return &advisoryPenaltyRow{ID: id, Statutes: []string{}, Sources: []PenaltySource{}}
}

// ---------- section 1: executive summary ----------

func (s *Server) advisorySummaryFor(in *advisoryInput, rep *advisoryReport, rows []advisoryFinding) advisorySummary {
	sm := advisorySummary{RAGCounts: map[string]int{"Red": 0, "Amber": 0, "Green": 0}, Counts: map[string]int{}, Trend: []map[string]any{},
		ByStatute: []map[string]any{}, TopRisks: []string{}}
	var all []advisoryPara
	for _, g := range rep.Groups {
		sm.ByStatute = append(sm.ByStatute, map[string]any{"code": g.Code, "name": g.Name, "findings": g.Counts["findings"], "rag": g.RAG,
			"red": g.Counts["Red"], "amber": g.Counts["Amber"], "green": g.Counts["Green"]})
		for _, p := range g.Paras {
			sm.RAGCounts[p.RAG]++
			all = append(all, p)
		}
	}
	sm.RAG = "Green"
	if sm.RAGCounts["Red"] > 0 {
		sm.RAG = "Red"
	} else if sm.RAGCounts["Amber"] > 0 {
		sm.RAG = "Amber"
	}
	for _, f := range rows {
		sm.Counts["findings"]++
		sm.Counts[f.Tier]++
		if f.Blocking {
			sm.Counts["blocking"]++
		}
	}
	sm.Counts["paragraphs"] = len(all)
	sm.Counts["employees"] = advisoryEmployeeCount(in)
	s.advisoryScore(in, &sm)
	sm.Heat = advisoryHeatFor(in, rep.Groups, rows)
	advisorySortParas(all)
	for i, p := range all {
		if i == 5 {
			break
		}
		sm.TopRisks = append(sm.TopRisks, fmt.Sprintf("%s (%s, %s): %s", p.Title, p.Statute, strings.ToUpper(p.RAG), advisoryPlainRisk(p)))
	}
	sm.Decisions = s.advisoryDecisions(in, rep)
	sm.EffortHours, sm.EffortBasis = advisoryEffort(rows)
	if in.audience == "management" {
		sm.Locations, sm.Companies = s.advisoryRanks(in, rows)
		sm.Costs = advisoryCosts(in)
		sm.Managed = []string{
			"Monthly register preparation and review from your payroll file",
			"Return preparation and due-date tracking with filing evidence (you or Karma files; Records never files)",
			"Collection of missing employee and wage facts from sites",
			"Expert advisory review of these findings and of a wage restructuring",
		}
	}
	return sm
}

func advisoryPlainRisk(p advisoryPara) string {
	where := "across the organisation"
	if len(p.Locations) == 1 {
		where = "at " + p.Locations[0]
	} else if len(p.Locations) > 1 {
		where = fmt.Sprintf("at %d locations", len(p.Locations))
	}
	n := fmt.Sprintf("%d employee(s)", p.Employees)
	if p.Employees == 0 {
		n = fmt.Sprintf("%d record(s)", p.Count)
	}
	return fmt.Sprintf("%s affected %s; %s likelihood.", n, where, p.Likelihood)
}

func (s *Server) advisoryScore(in *advisoryInput, sm *advisorySummary) {
	snaps, err := s.hLatestSnapshots(in.a.Org.ID)
	if err != nil || len(snaps) == 0 {
		sm.ScoreNote = "No compliance score is computed yet. Compute it in Insights, Compliance score; it uses the same rules."
		return
	}
	pick := snaps[0]
	for _, x := range snaps {
		if x.Period == in.period {
			pick = x
		}
	}
	score := pick.Company.Score
	sm.Score = &score
	sm.ScoreNote = "Compliance score for " + pick.Period + " from Insights (computed on uploaded data only)."
	for i := len(snaps) - 1; i >= 0; i-- {
		sm.Trend = append(sm.Trend, map[string]any{"period": snaps[i].Period, "score": snaps[i].Company.Score})
	}
	if len(sm.Trend) > 6 {
		sm.Trend = sm.Trend[len(sm.Trend)-6:]
	}
}

// advisoryHeatFor rates each location against each statute that has a
// finding: the worst paragraph rating that has a row at that location.
func advisoryHeatFor(in *advisoryInput, groups []advisoryGroup, rows []advisoryFinding) advisoryHeat {
	h := advisoryHeat{Statutes: []string{}, Rows: []advisoryHeatRow{}}
	ragOf := map[string]string{}
	for _, g := range groups {
		h.Statutes = append(h.Statutes, g.Code)
		for _, p := range g.Paras {
			ragOf[p.Check] = p.RAG
		}
	}
	for _, l := range in.locs {
		row := advisoryHeatRow{Location: l.Name, Cells: []advisoryHeatCell{}}
		for _, code := range h.Statutes {
			cell := advisoryHeatCell{Statute: code}
			for _, f := range rows {
				if f.LocationID != l.ID || f.Statute != code {
					continue
				}
				cell.Count++
				r := ragOf[f.Check]
				if cell.RAG == "" || advisoryRAGRank(r) < advisoryRAGRank(map[string]string{"R": "Red", "A": "Amber", "G": "Green"}[cell.RAG]) {
					cell.RAG = r[:1]
				}
			}
			row.Cells = append(row.Cells, cell)
		}
		h.Rows = append(h.Rows, row)
	}
	return h
}

var advisorySevWeight = map[string]int{"critical": 8, "error": 4, "warning": 2, "info": 1}

func (s *Server) advisoryRanks(in *advisoryInput, rows []advisoryFinding) ([]advisoryRank, []advisoryRank) {
	byLoc, byEnt, locEnt := map[string]*advisoryRank{}, map[string]*advisoryRank{}, map[string]string{}
	entName := map[string]string{}
	if ents, err := s.repo.ListEntities(in.a.Org.ID); err == nil {
		for _, e := range ents {
			entName[e.ID] = e.Name
		}
	}
	for _, l := range in.locs {
		byLoc[l.ID] = &advisoryRank{Name: l.Name}
		ent := entName[l.EntityID]
		if ent == "" {
			ent = in.a.Org.Name
		}
		locEnt[l.ID] = ent
		if byEnt[ent] == nil {
			byEnt[ent] = &advisoryRank{Name: ent}
		}
	}
	for _, f := range rows {
		for _, r := range []*advisoryRank{byLoc[f.LocationID], byEnt[locEnt[f.LocationID]]} {
			if r == nil {
				continue
			}
			r.Findings++
			r.Weight += advisorySevWeight[f.Severity]
			if f.Blocking {
				r.Blocking++
			}
		}
	}
	return advisoryRankList(byLoc), advisoryRankList(byEnt)
}

func advisoryRankList(m map[string]*advisoryRank) []advisoryRank {
	out := make([]advisoryRank, 0, len(m))
	for _, r := range m {
		r.RAG = "Green"
		if r.Blocking > 0 || r.Weight >= 40 {
			r.RAG = "Red"
		} else if r.Weight >= 10 {
			r.RAG = "Amber"
		}
		out = append(out, *r)
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Weight != out[j].Weight {
			return out[i].Weight > out[j].Weight
		}
		return out[i].Name < out[j].Name
	})
	return out
}

// advisoryEffort is an indicative estimate: minutes per row by kind.
func advisoryEffort(rows []advisoryFinding) (float64, string) {
	mins := 0
	for _, f := range rows {
		switch {
		case f.Blocking:
			mins += 20
		case f.Severity == "error" || f.Severity == "critical":
			mins += 15
		default:
			mins += 5
		}
	}
	return float64(mins) / 60, "Indicative: 20 minutes per blocking row, 15 per error, 5 per warning or note, to correct and re-upload the payroll file."
}

// advisoryCosts adds up minimum-wage shortfalls stated as observed versus
// expected amounts, and the employer PF impact of the s.2(y) excess.
func advisoryCosts(in *advisoryInput) []map[string]string {
	short, n := new(big.Rat), 0
	for _, f := range in.report.Findings {
		obs, ok1 := new(big.Rat).SetString(f.Observed)
		exp, ok2 := new(big.Rat).SetString(f.Expected)
		if ok1 && ok2 && exp.Cmp(obs) > 0 && (f.Family == "wages_minimum" || strings.Contains(strings.ToLower(f.Check), "mw")) {
			short.Add(short, new(big.Rat).Sub(exp, obs))
			n++
		}
	}
	out := []map[string]string{}
	if n > 0 {
		out = append(out, map[string]string{"label": "Minimum-wage shortfall to pay", "amount": short.FloatString(2), "basis": fmt.Sprintf("Expected minus paid over %d record(s) in %s.", n, in.period)})
	}
	if in.restruct != nil && in.restruct.Summary["total_employer_pf_delta_per_month"] != "" {
		out = append(out, map[string]string{"label": "Employer PF impact of the 50% wage rule, per month", "amount": in.restruct.Summary["total_employer_pf_delta_per_month"], "basis": "Restructuring analysis (Platinum); changes if pay is restructured."})
	}
	if len(out) == 0 {
		out = append(out, map[string]string{"label": "Monetary shortfall", "amount": "0.00", "basis": "No finding states an underpayment amount for this scope."})
	}
	return out
}

// unclassifiedPaid lists earning components paid in scope without an
// organisation s.2(y) decision.
func (s *Server) unclassifiedPaid(in *advisoryInput) []string {
	decided := map[string]bool{}
	if list, err := s.repo.ListComponentClasses(in.a.Org.ID); err == nil {
		for _, c := range list {
			if c.Class != "" {
				decided[c.Key] = true
			}
		}
	}
	seen := map[string]bool{}
	for _, m := range in.sub.Months {
		for k, v := range m.Earnings {
			if v != "" && k != "basic" && k != "da" && !decided[k] {
				seen[k] = true
			}
		}
	}
	return sortedKeys(seen)
}

func (s *Server) advisoryDecisions(in *advisoryInput, rep *advisoryReport) []advisoryDecision {
	out := []advisoryDecision{}
	if rs := rep.Restructure; rs != nil && rs["employees_with_excess"] != "" && rs["employees_with_excess"] != "0" {
		out = append(out, advisoryDecision{Decision: "Decide on wage restructuring under the Code on Wages 50% rule",
			Why: rs["employees_with_excess"] + " employee(s) have excluded components above half of remuneration. Review, model and decide in three steps on wages.complymgmt.ai.", Link: advisoryWagesURL})
	}
	if un := s.unclassifiedPaid(in); len(un) > 0 {
		out = append(out, advisoryDecision{Decision: "Approve the s.2(y) treatment of paid allowances",
			Why: fmt.Sprintf("%d component(s) are paid without an organisation decision; the engine default applies until you decide.", len(un)), Link: "/records/workspace/runs/new/facts?tab=classification"})
	}
	if b, _ := rep.Mandatory["blocking"].(int); b > 0 {
		out = append(out, advisoryDecision{Decision: "Assign an owner and a date to clear the blocking findings", Why: fmt.Sprintf("%d finding(s) stop registers or returns for %s.", b, in.period)})
	}
	out = append(out, advisoryDecision{Decision: "Choose what to hand to the managed service", Why: "Karma can take on preparation, collection and expert review; you keep filing authority.", Link: "/records/workspace/service"})
	return out
}

// ---------- section 2: scope, sources and limitations ----------

func advisoryScopeFor(in *advisoryInput, rep *advisoryReport) advisoryScope {
	sc := advisoryScope{Unchecked: bFirstN(in.report.Unchecked, 15), Sources: []map[string]string{}, NotRun: []string{}}
	sc.DataUsed = []string{
		fmt.Sprintf("Dataset “%s” (%s), source fingerprint %s.", in.ds.Name, in.ds.Origin, advisoryShortHash(in.ds.SourceHash)),
		fmt.Sprintf("Wage period %s (%s regime): %d wage record(s) of %d employee(s).", in.period, rep.Regime, len(in.sub.Months), advisoryEmployeeCount(in)),
		"Locations: " + strings.Join(rep.Locations, ", ") + ".",
		fmt.Sprintf("Organisation classification decisions used: %d.", len(rep.Decisions)),
	}
	sc.TierNote = fmt.Sprintf("Plan tier %s. Checks are tiered (decision D-020): checks of a higher tier did not run and their findings are not in this report.", in.tier)
	for _, r := range compliance.Rules().Rules {
		if tierRank[r.Tier] > tierRank[in.tier] {
			sc.NotRunCount++
			if len(sc.NotRun) < 12 {
				sc.NotRun = append(sc.NotRun, r.Title+" ("+r.Tier+")")
			}
		}
	}
	if sc.NotRunCount == 0 {
		sc.NotRun = append(sc.NotRun, "None: every catalogue check runs at this tier.")
	}
	sc.Sources = append(sc.Sources, map[string]string{"name": "Validation rule catalogue", "version": in.report.CatalogueVersion, "status": "Each finding cites the source stored on its rule."})
	if lib, err := penalties(); err == nil {
		sc.Sources = append(sc.Sources, map[string]string{"name": "Penalty reference library", "version": fmt.Sprintf("v%d, researched %s", lib.Version, lib.ResearchedOn), "status": strings.ReplaceAll(penaltyProvenance, "_", " ")})
	}
	for _, p := range bFirstNParams(in.report.Parameters, 10) {
		sc.Sources = append(sc.Sources, map[string]string{"name": p.Key + " = " + p.Value, "version": "in force from " + p.EffectiveFrom, "status": p.Provenance.Source + " [" + strings.ReplaceAll(p.Provenance.Status, "_", " ") + "]"})
	}
	sc.Limitations = []string{
		"The report examines only the data supplied for the scope above; it does not inspect premises, documents or filings.",
		"A finding is a difference between the data and the rule; it is not a finding of an offence.",
		"Penalty text is reference material, not a calculation of liability; State amendments and the Labour Codes may differ.",
		advisoryDisclaimer,
	}
	return sc
}

func advisoryShortHash(h string) string {
	if len(h) > 16 {
		return h[:16] + "…"
	}
	if h == "" {
		return "not recorded"
	}
	return h
}

func bFirstNParams(ps []workforce.ParamUse, n int) []workforce.ParamUse {
	if len(ps) > n {
		return ps[:n]
	}
	return ps
}

// ---------- section 5: action plan ----------

func advisoryPlan(in *advisoryInput, rep *advisoryReport) []advisoryAction {
	horizon := map[string]string{"Red": "immediate", "Amber": "30 days", "Green": "90 days"}
	out := []advisoryAction{}
	for _, r := range rep.Returns {
		if r.Status == "overdue" {
			out = append(out, advisoryAction{Horizon: "immediate", Action: "File " + r.Obligation + " for " + r.Location + " (" + r.Period + ") and keep the acknowledgement",
				Owner: r.Owner, Due: r.Task.DueDate, Evidence: r.Evidence, Link: "/records/workspace/returns/reminders", Task: r.Task})
		}
	}
	for _, g := range rep.Groups {
		for _, p := range g.Paras {
			out = append(out, advisoryAction{Horizon: horizon[p.RAG], Action: p.No + " " + advisoryShort(p.Recommendation), Owner: p.Owner, Due: p.Due,
				Evidence: strings.Join(p.Evidence, "; "), Para: p.No, Task: p.Task, Link: "/records/workspace/tasks"})
		}
	}
	out = append(out, advisoryAction{Horizon: "30 days", Action: "Ask sites for missing employee and wage facts through missing-information requests", Owner: in.owners["compliance"],
		Due: advisoryDue(in.now, 30), Evidence: "Answered requests and the new dataset version", Link: "/records/workspace/runs/new/requests"})
	for _, d := range rep.Summary.Decisions {
		if d.Link == advisoryWagesURL {
			out = append(out, advisoryAction{Horizon: "90 days", Action: d.Decision + " (wages.complymgmt.ai, three steps)", Owner: in.owners["management"],
				Due: advisoryDue(in.now, 60), Evidence: "Board or management note recording the decision", Link: advisoryWagesURL})
		}
	}
	out = append(out, advisoryAction{Horizon: "90 days", Action: "Regenerate the affected registers and request independent review of the new version", Owner: in.owners["compliance"],
		Due: advisoryDue(in.now, 45), Evidence: "Approved register version with its hash", Link: "/records/workspace/runs/new/approval"})
	sort.SliceStable(out, func(i, j int) bool {
		hi, hj := advisoryHorizonRank(out[i].Horizon), advisoryHorizonRank(out[j].Horizon)
		if hi != hj {
			return hi < hj
		}
		return out[i].Due < out[j].Due
	})
	return out
}

func advisoryHorizonRank(h string) int {
	return map[string]int{"immediate": 0, "30 days": 1, "90 days": 2}[h]
}

// ---------- section 6: annexures ----------

func (s *Server) advisoryAnnexFor(in *advisoryInput, rep *advisoryReport, rows []advisoryFinding) advisoryAnnex {
	an := advisoryAnnex{ExceptionsTotal: len(rows), Glossary: advisoryGlossary, Returns: []advisoryReturn{}, Trace: []advisoryTrace{}}
	limit := map[string]int{"payroll": 5000, "compliance": 500, "management": 0}[in.audience]
	an.Exceptions = rows
	if len(rows) > limit {
		an.Exceptions = rows[:limit]
	}
	an.ExceptionsByLoc = advisoryExceptionsByLocation(in, rows)
	params := map[string]string{}
	for _, p := range in.report.Parameters {
		params[p.Key] = p.Value
	}
	for _, g := range rep.Groups {
		for _, p := range g.Paras {
			for _, f := range p.sample {
				an.Trace = append(an.Trace, advisoryTraceFor(p, f, params))
			}
		}
	}
	if len(an.Trace) > 8 {
		an.Trace = an.Trace[:8]
	}
	an.Registers = advisoryRegistersReviewed(in, rep)
	if items, _, e := s.calendar(in.a.Org.ID, in.period, in.period); e == nil {
		for _, it := range items {
			if in.a.inScope(it.LocationID) && len(an.Returns) < 30 {
				an.Returns = append(an.Returns, advisoryReturnRow(in, it))
			}
		}
	}
	return an
}

func advisoryExceptionsByLocation(in *advisoryInput, rows []advisoryFinding) []map[string]any {
	out := []map[string]any{}
	for _, l := range in.locs {
		by := map[string]int{}
		n := 0
		for _, f := range rows {
			if f.LocationID == l.ID {
				by[f.Statute]++
				n++
			}
		}
		out = append(out, map[string]any{"location": l.Name, "exceptions": n, "by_statute": by})
	}
	return out
}

func advisoryTraceFor(p advisoryPara, f workforce.Finding, params map[string]string) advisoryTrace {
	var used []string
	if rule, ok := compliance.RuleByID(f.RuleID); ok {
		for _, k := range rule.Params {
			if v, ok := params[k]; ok {
				used = append(used, k+" = "+v)
			}
		}
	}
	if len(used) == 0 {
		used = []string{"No statutory parameter; the rule compares the file's own values."}
	}
	return advisoryTrace{Para: p.No, Employee: f.Employee, Field: f.Field, Observed: f.Observed, Expected: f.Expected, Rule: f.RuleID + " " + p.Title, Parameters: strings.Join(used, "; ")}
}

// advisoryRegistersReviewed lists the registers the rules that ran feed.
func advisoryRegistersReviewed(in *advisoryInput, rep *advisoryReport) []string {
	seen := map[string]bool{}
	for _, r := range compliance.Rules().Rules {
		if tierRank[r.Tier] > tierRank[in.tier] {
			continue
		}
		for _, reg := range r.Flags.RegistersBlocked {
			seen[reg] = true
		}
	}
	out := sortedKeys(seen)
	if len(out) == 0 {
		out = []string{"No register is named on the rules that ran."}
	}
	return out
}

// advisoryGenericFix states the correction without any row's values: the
// management version names no employee.
func advisoryGenericFix(in *advisoryInput, p *advisoryPara) string {
	fix := ""
	if rule, ok := compliance.RuleByID(p.Provision.Citation.RuleID); ok {
		fix = rule.FixHint
	}
	if fix == "" {
		for _, f := range in.report.Findings {
			if f.Check == p.Check && f.Remedy != "" {
				fix = f.Remedy
				break
			}
		}
	}
	if fix == "" {
		fix = "Correct the affected records in the payroll file."
	}
	return fmt.Sprintf("Have payroll correct the %d affected record(s): %s Then re-run Mandatory checks.", p.Count, strings.TrimSpace(fix))
}
