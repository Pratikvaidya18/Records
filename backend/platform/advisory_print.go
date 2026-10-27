// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

// The advisory print: cover, contents, six numbered sections and annexures
// on fixed A4 pages, printed by the pinned Chromium path; plus the XLSX of
// findings for the same version.

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"interim-registers/render"
)

// advisoryLaidOut is the planned document: body pages and contents.
type advisoryLaidOut struct {
	pages []*advPage
	toc   []advTOC
}

// advisoryLayoutReport plans every page. The cover is page 1 and the
// contents page 2, so body pages start at 3.
func advisoryLayoutReport(rep *advisoryReport) advisoryLaidOut {
	l := &advLayout{}
	advSecSummary(l, rep)
	advSecScope(l, rep)
	advSecFindings(l, rep)
	advSecPenalties(l, rep)
	advSecPlan(l, rep)
	advSecAnnex(l, rep)
	for i := range l.toc {
		l.toc[i].Page += 2
	}
	return advisoryLaidOut{pages: l.pages, toc: l.toc}
}

func advSecSummary(l *advLayout, rep *advisoryReport) {
	sm := rep.Summary
	l.section("1", "Executive summary")
	l.heading(2, "1.1", "Overall rating", 120)
	l.add(fmt.Sprintf(`<div class="rag-box" style="border-color:%s"><span class="rag-word" style="color:%s">%s</span><span class="sm"> overall rating for %s, %s version. %d finding(s) in %d paragraph(s); %d blocking; %d employee(s) in scope.</span></div><div class="row">%s%s</div>`,
		advRAGColour[sm.RAG], advRAGColour[sm.RAG], advEsc(strings.ToUpper(sm.RAG)), advEsc(rep.Period), advEsc(strings.ToLower(rep.AudienceName)),
		sm.Counts["findings"], sm.Counts["paragraphs"], sm.Counts["blocking"], sm.Counts["employees"], advDonut(sm.RAGCounts), advTrend(sm.Trend)), 150)
	advSecAINarrative(l, rep) // workstream AI: accepted plain-language summary (ai_advisory.go)
	score := "Not computed"
	if sm.Score != nil {
		score = fmt.Sprintf("%d / 100", *sm.Score)
	}
	l.heading(2, "1.2", "Compliance score and trend", 40)
	l.para("Compliance score: "+score+". "+sm.ScoreNote+" The trend chart above shows up to six periods.", "")
	hm, hh := advHeatTable(sm.Heat)
	l.heading(2, "1.3", "Heat map by location and statute", hh)
	l.add(hm, hh)
	l.heading(2, "1.4", "Top risks", 60)
	advNumbered(l, sm.TopRisks)
	if len(sm.TopRisks) == 0 {
		l.para("No risks were found for this scope.", "")
	}
	l.heading(2, "1.5", "Decisions required", 60)
	rows := [][]string{}
	for _, d := range sm.Decisions {
		rows = append(rows, []string{d.Decision, d.Why, d.Link})
	}
	l.table([]advCol{{"Decision", 150}, {"Why", 230}, {"Where", 119}}, rows, "t")
	switch rep.Audience {
	case "management":
		advSecManagement(l, rep)
	case "compliance":
		advSecReturns(l, rep, "1.6")
	}
}

func advNumbered(l *advLayout, items []string) {
	for i, it := range items {
		l.add(fmt.Sprintf(`<p class="li num"><b>%d.</b> %s</p>`, i+1, advEsc(it)), advTextH(it, advBodyCPL-6)+3)
	}
}

func advSecManagement(l *advLayout, rep *advisoryReport) {
	sm := rep.Summary
	l.heading(2, "1.6", "Locations and companies ranked", 60)
	rank := func(rs []advisoryRank) [][]string {
		out := [][]string{}
		for i, r := range rs {
			out = append(out, []string{fmt.Sprint(i + 1), r.Name, r.RAG, fmt.Sprint(r.Findings), fmt.Sprint(r.Blocking), fmt.Sprint(r.Weight)})
		}
		return out
	}
	cols := []advCol{{"#", 22}, {"Name", 200}, {"Rating", 60}, {"Findings", 70}, {"Blocking", 70}, {"Risk weight", 77}}
	l.table(cols, rank(sm.Locations), "t")
	l.table(cols, rank(sm.Companies), "t")
	l.heading(2, "1.7", "Cost and effort to fix", 50)
	rows := [][]string{}
	for _, c := range sm.Costs {
		rows = append(rows, []string{c["label"], "Rs " + c["amount"], c["basis"]})
	}
	rows = append(rows, []string{"Effort to correct the payroll file", fmt.Sprintf("%.1f hours", sm.EffortHours), sm.EffortBasis})
	l.table([]advCol{{"Item", 170}, {"Indicative amount", 90}, {"Basis", 239}}, rows, "t")
	l.heading(2, "1.8", "What Karma's managed service can take on", 40)
	l.bullets(sm.Managed, "")
}

func advSecReturns(l *advLayout, rep *advisoryReport, no string) {
	l.heading(2, no, "Returns overdue or due within 30 days", 50)
	if len(rep.Returns) == 0 {
		l.para("No return in scope is overdue or due within 30 days.", "")
		return
	}
	rows := [][]string{}
	for _, r := range rep.Returns {
		rows = append(rows, []string{r.Obligation, r.Location, r.Period, r.DueDate, strings.ToUpper(r.Status), r.Exposure, r.Owner})
	}
	l.table([]advCol{{"Return", 90}, {"Location", 60}, {"Period", 42}, {"Due", 52}, {"Status", 46}, {"Possible exposure", 140}, {"Owner", 69}}, rows, "t")
}

func advSecScope(l *advLayout, rep *advisoryReport) {
	sc := rep.Scope
	l.section("2", "Scope, sources and limitations")
	l.heading(2, "2.1", "Data used", 50)
	l.bullets(sc.DataUsed, "")
	l.heading(2, "2.2", "Plan tier and checks not run", 50)
	l.para(sc.TierNote+fmt.Sprintf(" %d check(s) did not run at this tier.", sc.NotRunCount), "")
	l.bullets(sc.NotRun, "sm")
	if len(sc.Unchecked) > 0 {
		l.para("Checks that could not run on this data:", "sm b")
		l.bullets(sc.Unchecked, "sm")
	}
	l.heading(2, "2.3", "Legal sources and freshness", 50)
	rows := [][]string{}
	for _, s := range sc.Sources {
		rows = append(rows, []string{s["name"], s["version"], s["status"]})
	}
	l.table([]advCol{{"Source", 170}, {"Version or date", 110}, {"Status and citation", 219}}, rows, "t")
	l.heading(2, "2.4", "Limitations", 50)
	l.bullets(sc.Limitations[:len(sc.Limitations)-1], "")
	l.add(`<div class="disc"><b>Not legal advice.</b> `+advEsc(rep.Disclaimer)+` Verify with your adviser.</div>`, advTextH(rep.Disclaimer, advBodyCPL-8)+22)
}

func advSecFindings(l *advLayout, rep *advisoryReport) {
	l.section("3", "Findings by statute")
	l.para("Each finding is a numbered paragraph: observation, legal provision with its citation, risk, rating, recommendation, do's and don'ts, and the owner and target date. Ratings are printed as words; the chart counts findings per statute with the statute's worst rating.", "sm")
	if len(rep.Summary.ByStatute) > 0 {
		l.add(advBars(rep.Summary.ByStatute), float64(20+18*len(rep.Summary.ByStatute)))
	}
	if len(rep.Groups) == 0 {
		l.para("No findings for this scope at this tier.", "")
	}
	for _, g := range rep.Groups {
		l.heading(2, g.No, g.Name+" ("+g.Code+")", 90)
		l.para(g.Act, "act")
		for _, p := range g.Paras {
			advParagraph(l, rep, p)
		}
	}
	if rep.Audience == "payroll" {
		advSecReturns(l, rep, fmt.Sprintf("3.%d", len(rep.Groups)+1))
	}
}

func advParagraph(l *advLayout, rep *advisoryReport, p advisoryPara) {
	const cpl = advBodyCPL - 8
	l.heading(3, p.No, p.Title, 80)
	l.add(fmt.Sprintf(`<p class="tags"><span class="pill" style="border-color:%s;color:%s">%s</span> Severity %s · Likelihood %s · Tier %s · Category %s</p>`,
		advRAGColour[p.RAG], advRAGColour[p.RAG], advEsc(strings.ToUpper(p.RAG)), advEsc(p.Severity), advEsc(p.Likelihood), advEsc(p.Tier), advEsc(strings.ReplaceAll(p.Category, "_", " "))), 18)
	obs := p.Observation
	if len(p.Examples) > 0 {
		obs += " Examples (employee code): " + strings.Join(p.Examples, ", ") + "."
	}
	advLabelled(l, "Observation", obs, cpl)
	pr := p.Provision
	prov := fmt.Sprintf("%s. Section or rule: %s. Register or form: %s. %s", pr.Citation.LegalRef, pr.Section, strings.Join(pr.Forms, ", "), pr.Paraphrase)
	note := rep.Footnotes[pr.Footnote-1]
	l.add(fmt.Sprintf(`<p class="lp"><b>Legal provision.</b> %s<sup>%d</sup></p>`, advEsc(prov), pr.Footnote), advTextH(prov, cpl)+4, note)
	risk := p.Risk.Exposure + " Inspection: " + p.Risk.Inspection + " Reputation: " + p.Risk.Reputational
	advLabelled(l, "Risk and implication", risk, cpl)
	advLabelled(l, "Recommendation", p.Recommendation, cpl)
	l.add(advDosDonts(p), advDosH(p))
	advLabelled(l, "Owner and target date", p.Owner+", by "+p.Due+". Evidence to retain: "+strings.Join(p.Evidence, "; ")+".", cpl)
}

func advLabelled(l *advLayout, label, text string, cpl int) {
	l.add(`<p class="lp"><b>`+advEsc(label)+`.</b> `+advEsc(text)+`</p>`, advTextH(label+text, cpl)+4)
}

func advDosDonts(p advisoryPara) string {
	var b strings.Builder
	b.WriteString(`<table class="dd"><tr><th style="width:245pt">Do</th><th style="width:245pt">Don't</th></tr><tr><td>`)
	for _, d := range p.Dos {
		b.WriteString(`<p class="dl"><span class="mk mk-ok"></span>` + advEsc(d) + `</p>`)
	}
	b.WriteString(`</td><td>`)
	for _, d := range p.Donts {
		b.WriteString(`<p class="dl"><span class="mk mk-x"></span>` + advEsc(d) + `</p>`)
	}
	b.WriteString(`</td></tr></table>`)
	return b.String()
}

func advDosH(p advisoryPara) float64 {
	h := func(xs []string) float64 {
		t := 0.0
		for _, x := range xs {
			t += float64(advLines(x, 50)) * 11
		}
		return t
	}
	a, d := h(p.Dos), h(p.Donts)
	if d > a {
		a = d
	}
	return a + 30
}

func advSecPenalties(l *advLayout, rep *advisoryReport) {
	l.section("4", "Penalty consequences")
	l.para("Reference only: the provisions the penalty library records for the statutes with findings, as stated in the sources. Records never calculates a liability; "+penaltyVerify+".", "sm")
	rows := [][]string{}
	for _, p := range rep.Penalties {
		src := []string{}
		for _, s := range p.Sources {
			src = append(src, s.Title+" "+s.URL)
		}
		rows = append(rows, []string{p.Provision + " (" + strings.Join(p.Statutes, ", ") + ")", p.Offence, p.Penalty, p.Compounding, p.Rectify + " Sources: " + strings.Join(src, "; ")})
	}
	if len(rows) > 0 {
		l.table([]advCol{{"Provision", 95}, {"Offence", 75}, {"Fine and imprisonment as stated", 130}, {"Compounding", 70}, {"If not rectified", 129}}, rows, "t")
	}
	var none []string
	for _, g := range rep.Groups {
		if len(g.Paras) > 0 && g.Paras[0].Risk.NoPenalty {
			none = append(none, g.Code)
		}
	}
	if len(none) > 0 {
		l.para("No penalty provision on file in the reference library for: "+strings.Join(none, ", ")+". Verify with your adviser.", "sm")
	}
}

func advSecPlan(l *advLayout, rep *advisoryReport) {
	l.section("5", "Action plan and next steps")
	l.para("A prioritised checklist. Tasks and missing-information requests can be raised from the advisory screen in Records; the links below name where.", "sm")
	for i, h := range []struct{ key, title string }{{"immediate", "Immediate (within 7 days)"}, {"30 days", "Within 30 days"}, {"90 days", "Within 90 days"}} {
		rows := [][]string{}
		for _, a := range rep.Plan {
			if a.Horizon == h.key {
				rows = append(rows, []string{"\x00<span class=\"box\"></span>", a.Action, a.Owner, a.Due, a.Evidence, advWhere(a.Link)})
			}
		}
		l.heading(2, fmt.Sprintf("5.%d", i+1), h.title, 50)
		if len(rows) == 0 {
			l.para("Nothing in this horizon.", "sm")
			continue
		}
		l.table([]advCol{{"", 14}, {"Action", 165}, {"Owner", 78}, {"Due", 50}, {"Evidence to retain", 127}, {"Where", 65}}, rows, "t")
	}
}

// advWhere names the Records screen or site a plan link opens.
func advWhere(link string) string {
	names := map[string]string{"/records/workspace/tasks": "Records: Tasks", "/records/workspace/returns/reminders": "Records: Returns",
		"/records/workspace/runs/new/requests": "Records: Requests", "/records/workspace/runs/new/approval": "Records: Approval",
		"/records/workspace/runs/new/facts?tab=classification": "Records: Facts", "/records/workspace/service": "Records: Managed service"}
	if n := names[link]; n != "" {
		return n
	}
	return link
}

func advSecAnnex(l *advLayout, rep *advisoryReport) {
	an := rep.Annex
	l.section("6", "Annexures")
	l.heading(2, "6.A", "Annexure A: Employee-level exceptions", 60)
	advAnnexExceptions(l, rep)
	l.heading(2, "6.B", "Annexure B: Calculation trace for sampled findings", 60)
	rows := [][]string{}
	for _, t := range an.Trace {
		rows = append(rows, []string{t.Para, t.Employee, t.Field, t.Observed, t.Expected, t.Rule, t.Parameters})
	}
	if len(rows) == 0 {
		l.para("No sampled finding states an observed and an expected value.", "sm")
	} else {
		l.table([]advCol{{"Para", 40}, {"Employee", 52}, {"Field", 60}, {"Observed", 55}, {"Expected", 55}, {"Rule", 110}, {"Parameters used", 127}}, rows, "t")
	}
	l.heading(2, "6.C", "Annexure C: Registers and returns reviewed", 50)
	l.para("Registers fed by the checks that ran: "+strings.Join(an.Registers, ", ")+".", "sm")
	rows = [][]string{}
	for _, r := range an.Returns {
		rows = append(rows, []string{r.Obligation, r.Location, r.Period, r.DueDate, r.Status})
	}
	if len(rows) > 0 {
		l.table([]advCol{{"Return", 170}, {"Location", 110}, {"Period", 60}, {"Due", 80}, {"Status", 79}}, rows, "t")
	}
	l.heading(2, "6.D", "Annexure D: Glossary", 50)
	rows = [][]string{}
	for _, g := range an.Glossary {
		rows = append(rows, []string{g["term"], g["meaning"]})
	}
	l.table([]advCol{{"Term", 110}, {"Meaning", 389}}, rows, "t")
}

const advisoryPrintRows = 600

// advCounts reads a statute count map before or after a JSON round trip.
func advCounts(v any) map[string]int {
	out := map[string]int{}
	switch m := v.(type) {
	case map[string]int:
		return m
	case map[string]any:
		for k, x := range m {
			out[k] = int(advNum(x))
		}
	}
	return out
}

func advAnnexExceptions(l *advLayout, rep *advisoryReport) {
	an := rep.Annex
	if rep.Audience == "management" {
		l.para("Employee details are masked in the management version: counts by location and statute only.", "sm")
		rows := [][]string{}
		for _, e := range an.ExceptionsByLoc {
			by := advCounts(e["by_statute"])
			parts := []string{}
			for _, k := range sortedKeys(by) {
				parts = append(parts, fmt.Sprintf("%s %d", k, by[k]))
			}
			rows = append(rows, []string{fmt.Sprint(e["location"]), fmt.Sprint(e["exceptions"]), strings.Join(parts, ", ")})
		}
		l.table([]advCol{{"Location", 150}, {"Exceptions", 70}, {"By statute", 279}}, rows, "t")
		return
	}
	rows := [][]string{}
	for i, f := range an.Exceptions {
		if i == advisoryPrintRows {
			break
		}
		if rep.Audience == "payroll" {
			rows = append(rows, []string{f.EmployeeCode, f.Para, f.Component, f.Problem, f.Fix, f.Citation.RuleID + " " + f.Citation.LegalRef, strings.Join(f.Blocks, ", ")})
		} else {
			rows = append(rows, []string{f.EmployeeCode, f.LocationName, f.Para, f.Problem, f.Citation.LegalRef})
		}
	}
	if an.ExceptionsTotal > len(rows) {
		l.para(fmt.Sprintf("%d of %d exceptions are printed; the XLSX of findings has every row.", len(rows), an.ExceptionsTotal), "sm")
	}
	if rep.Audience == "payroll" {
		l.table([]advCol{{"Employee", 46}, {"Para", 36}, {"Component", 52}, {"What is wrong", 105}, {"Exact fix", 110}, {"Rule and citation", 95}, {"Blocks", 55}}, rows, "t sm7")
		return
	}
	l.table([]advCol{{"Employee", 55}, {"Location", 70}, {"Para", 40}, {"What is wrong", 190}, {"Citation", 144}}, rows, "t")
}

// ---------- HTML ----------

func advisoryHTML(rep *advisoryReport) ([]byte, int, []string, error) {
	assets, err := advisoryLoadAssets()
	if err != nil {
		return nil, 0, nil, err
	}
	lay := advisoryLayoutReport(rep)
	total := len(lay.pages) + 2
	var b bytes.Buffer
	b.WriteString(`<!DOCTYPE html><html lang="en"><head><meta charset="utf-8"><meta http-equiv="Content-Security-Policy" content="` + render.PrintCSP + `"><title>Advisory report</title><style>`)
	b.WriteString(assets.css)
	b.WriteString(advisoryCSS)
	b.WriteString(`</style></head><body>`)
	advCover(&b, rep, assets.watermark, total)
	advContents(&b, rep, lay.toc, assets.watermark, total)
	for i, p := range lay.pages {
		advPageOpen(&b, rep, assets.watermark)
		b.WriteString(`<div class="body">` + p.body.String() + `</div>`)
		advPageClose(&b, rep, p.notes, i+3, total)
	}
	b.WriteString(`</body></html>`)
	return b.Bytes(), total, assets.pdfFonts, nil
}

func advPageOpen(b *bytes.Buffer, rep *advisoryReport, wm string) {
	fmt.Fprintf(b, `<div class="pg"><img class="wm" src="%s" alt=""><div class="rh">%s<span class="rh-b">%s</span><span class="rh-t">Advisory report · %s version</span><span class="rh-r">%s · %s</span></div>`,
		wm, advKMark(14, advNavy, "#fff"), advEsc(advisoryBrand), advEsc(rep.AudienceName), advEsc(rep.OrgName), advEsc(rep.Period))
}

func advPageClose(b *bytes.Buffer, rep *advisoryReport, notes []advisoryFootnote, page, total int) {
	if len(notes) > 0 {
		b.WriteString(`<div class="fn">`)
		for _, n := range notes {
			link := ""
			if n.Link != "" {
				link = " " + n.Link
			}
			fmt.Fprintf(b, `<p><sup>%d</sup> %s%s</p>`, n.N, advEsc(n.Text), advEsc(link))
		}
		b.WriteString(`</div>`)
	}
	fmt.Fprintf(b, `<div class="ft"><span>%s</span><span>%s · snapshot %s · %s</span><span>Page %d of %d</span></div></div>`,
		advEsc(advisoryFooter), advEsc(rep.Version), advEsc(advShortSnap(rep.SnapshotHash)), advEsc(rep.GeneratedAt.UTC().Format("2006-01-02 15:04 UTC")), page, total)
}

func advShortSnap(h string) string {
	if len(h) > 12 {
		return h[:12]
	}
	return h
}

func advCover(b *bytes.Buffer, rep *advisoryReport, wm string, total int) {
	ents := strings.Join(rep.Entities, ", ")
	if ents == "" {
		ents = rep.OrgName
	}
	fmt.Fprintf(b, `<div class="pg cover"><img class="wm" src="%s" alt=""><div class="band">%s<div><div class="brand">%s</div><div class="brand-s">Labour law compliance advisory</div></div></div>`,
		wm, advKMark(42, "#fff", advNavy), advEsc(advisoryBrand))
	fmt.Fprintf(b, `<div class="cv"><p class="lbl">%s</p><h1 class="ct-title">Compliance advisory report</h1><p class="ct-sub">%s version · %s</p>`,
		advEsc(rep.Label), advEsc(rep.AudienceName), advEsc(advAudienceReader(rep.Audience)))
	rows := [][2]string{{"Client", rep.OrgName}, {"Entities", ents}, {"Locations", strings.Join(rep.Locations, ", ")}, {"Wage period", rep.Period + " (" + rep.Regime + ")"},
		{"Report date", rep.GeneratedAt.UTC().Format("2 January 2006, 15:04 UTC")}, {"Report version", rep.Version}, {"Data snapshot hash", rep.SnapshotHash},
		{"Plan tier", rep.Tier}, {"Overall rating", strings.ToUpper(rep.Summary.RAG)}}
	b.WriteString(`<table class="kv">`)
	for _, r := range rows {
		fmt.Fprintf(b, `<tr><th>%s</th><td>%s</td></tr>`, advEsc(r[0]), advEsc(r[1]))
	}
	b.WriteString(`</table><div class="sign">`)
	fmt.Fprintf(b, `<div class="sb"><p class="sbh">Prepared by</p><p>%s</p><p class="line">Signature and date</p></div>`, advEsc(rep.PreparedBy))
	fmt.Fprintf(b, `<div class="sb"><p class="sbh">Reviewed by</p><p>%s</p><p class="line">Signature and date</p></div></div>`, advEsc(rep.ReviewedBy))
	fmt.Fprintf(b, `<div class="conf"><b>Confidentiality.</b> %s</div><div class="conf"><b>%s.</b> %s</div></div>`, advEsc(rep.Confidentiality), advEsc(advisoryLabel), advEsc(rep.Disclaimer))
	fmt.Fprintf(b, `<div class="ft"><span>%s</span><span>%s</span><span>Page 1 of %d</span></div></div>`, advEsc(advisoryFooter), advEsc(rep.Version), total)
}

func advAudienceReader(id string) string {
	for _, a := range advisoryAudiences {
		if a.ID == id {
			return a.Reader
		}
	}
	return ""
}

func advContents(b *bytes.Buffer, rep *advisoryReport, toc []advTOC, wm string, total int) {
	advPageOpen(b, rep, wm)
	b.WriteString(`<div class="body"><h1>Contents</h1><div class="toc">`)
	for _, t := range toc {
		if t.Level > 2 {
			continue
		}
		fmt.Fprintf(b, `<p class="toc%d"><span class="tn">%s</span><span class="tt">%s</span><span class="tp">%d</span></p>`, t.Level, advEsc(t.No), advEsc(t.Title), t.Page)
	}
	b.WriteString(`</div></div>`)
	advPageClose(b, rep, nil, 2, total)
}

const advisoryCSS = `@page p{size:595.28pt 841.89pt;margin:0}
body{margin:0;font-family:"AdvSerif","AdvFallback","AdvKnda";color:#1D2733;font-synthesis:none;font-kerning:none;font-variant-ligatures:none}
.pg{page:p;width:595.28pt;height:841.89pt;overflow:hidden;break-after:page;box-sizing:border-box;position:relative}
.pg:last-child{break-after:auto}
.wm{position:absolute;left:147pt;top:236pt;width:301pt;height:376pt;opacity:1}
.rh{position:absolute;left:48pt;right:48pt;top:22pt;height:18pt;display:flex;align-items:center;gap:6pt;font-family:"AdvSans","AdvFallback","AdvSerif","AdvKnda";font-size:7.5pt;color:#5A6676;border-bottom:0.6pt solid #15283F;padding-bottom:4pt}
.rh-b{font-family:"AdvHead","AdvSans","AdvFallback";font-weight:800;color:#15283F;font-size:8pt}.rh-t{flex:1}.rh-r{text-align:right}
.body{position:absolute;left:48pt;right:48pt;top:58pt}
.ft{position:absolute;left:48pt;right:48pt;bottom:20pt;display:flex;justify-content:space-between;gap:8pt;font-family:"AdvSans","AdvFallback","AdvSerif";font-size:7pt;color:#5A6676;border-top:0.5pt solid #C9D1DA;padding-top:4pt}
.fn{position:absolute;left:48pt;right:48pt;bottom:40pt;border-top:0.5pt solid #9AA6B2;padding-top:3pt;font-family:"AdvSans","AdvFallback","AdvSerif";font-size:6.8pt;color:#3D4A57}
.fn p{margin:0 0 1.5pt;line-height:1.3}
h1,h2,h3{font-family:"AdvHead","AdvSans","AdvFallback","AdvSerif","AdvKnda";color:#15283F;margin:0}
h1{font-size:17pt;font-weight:800;margin:0 0 10pt;padding-bottom:4pt;border-bottom:1.6pt solid #DF5739}
h2{font-size:12pt;font-weight:700;margin:8pt 0 5pt}h3{font-size:10pt;font-weight:700;margin:8pt 0 3pt}
.no{display:inline-block;min-width:30pt;color:#DF5739}
p{font-size:9.6pt;line-height:1.45;margin:0 0 4pt}
.sm,.note{font-size:8.6pt}.note{color:#5A6676;font-family:"AdvSans"}.b{font-weight:700}
.act{font-style:italic;color:#3D4A57;font-size:9pt}
.li{padding-left:12pt;text-indent:-9pt}.li:before{content:"• ";color:#DF5739}.li.num:before{content:""}
.lp{padding-left:30pt}
.tags{padding-left:30pt;font-family:"AdvSans","AdvFallback","AdvSerif";font-size:8pt;color:#3D4A57}
.pill{display:inline-block;border:1pt solid;border-radius:3pt;padding:0 4pt;font-weight:700;margin-right:4pt}
table{border-collapse:collapse;width:100%;margin:2pt 0 8pt;font-family:"AdvSans","AdvFallback","AdvSerif","AdvKnda"}
table.t td,table.t th,table.heat td,table.heat th{border:0.5pt solid #C9D1DA;padding:2pt 3pt;text-align:left;vertical-align:top;font-size:7.8pt;line-height:1.3}
table.t th,table.heat th,table.dd th{background:#15283F;color:#fff;font-weight:700}
table.sm7 td{font-size:7pt}
table.heat td.hc{text-align:center;font-weight:700}
table.dd{margin-left:30pt;width:calc(100% - 30pt)}table.dd td,table.dd th{border:0.5pt solid #C9D1DA;padding:2pt 4pt;vertical-align:top;font-size:7.8pt;text-align:left}
.mk{display:inline-block;width:5pt;height:5pt;border-radius:50%;margin-right:4pt;vertical-align:1pt}.mk.mk-ok{background:#067647}.mk.mk-x{background:#B42318;border-radius:0}
.box{display:inline-block;width:7pt;height:7pt;border:0.8pt solid #15283F}
.dl{font-family:"AdvSans","AdvFallback","AdvSerif";font-size:7.8pt;line-height:1.3;margin:0 0 2pt}
.rag-box{border:1.4pt solid;border-radius:4pt;padding:6pt 8pt;margin:0 0 6pt}.rag-word{font-family:"AdvHead","AdvSans","AdvFallback";font-weight:800;font-size:15pt}
.row{display:flex;gap:10pt}.chart{display:block}
.ct{font-family:"AdvSans","AdvFallback","AdvSerif";font-size:8px;fill:#1D2733}.ct-sm{font-family:"AdvSans","AdvFallback","AdvSerif";font-size:6.5px;fill:#5A6676}.ct-big{font-family:"AdvHead","AdvSans","AdvFallback";font-weight:800;font-size:18px;fill:#15283F}
.disc{background:#FFF4EE;border-left:3pt solid #DF5739;padding:6pt 8pt;font-size:8.8pt;line-height:1.4;margin-top:6pt}
.cover .band{position:absolute;left:0;right:0;top:0;height:150pt;background:#15283F;display:flex;align-items:center;gap:14pt;padding:0 48pt;box-sizing:border-box}
.brand{font-family:"AdvHead","AdvSans","AdvFallback";font-weight:800;font-size:22pt;color:#fff}.brand-s{font-family:"AdvSans","AdvFallback","AdvSerif";font-size:9pt;color:#C9D6E3;letter-spacing:1pt;text-transform:uppercase}
.cv{position:absolute;left:48pt;right:48pt;top:178pt}
.lbl{display:inline-block;font-family:"AdvSans","AdvFallback","AdvSerif";font-weight:700;font-size:8.5pt;color:#8A3B12;border:1pt solid #DF5739;padding:2pt 6pt}
.ct-title{font-size:26pt;border:0;margin:8pt 0 2pt;padding:0}.ct-sub{font-family:"AdvSans","AdvFallback","AdvSerif";font-size:11pt;color:#DF5739;margin-bottom:14pt}
table.kv th{width:120pt;text-align:left;font-size:8.5pt;color:#5A6676;padding:3pt 0;border-bottom:0.5pt solid #DDE3EA;font-weight:400}table.kv td{font-size:8.5pt;padding:3pt 0;border-bottom:0.5pt solid #DDE3EA;word-break:break-all}
.sign{display:flex;gap:14pt;margin:12pt 0}.sb{flex:1;border:0.8pt solid #C9D1DA;padding:6pt 8pt;font-family:"AdvSans"}.sb p{font-size:8pt;margin:0 0 3pt}.sbh{font-weight:700;color:#15283F}
.line{border-top:0.6pt solid #9AA6B2;margin-top:22pt !important;padding-top:2pt;color:#5A6676}
.conf{font-family:"AdvSans","AdvFallback","AdvSerif";font-size:7.8pt;line-height:1.35;color:#3D4A57;margin-top:6pt}
.toc p{display:flex;font-family:"AdvSans","AdvFallback","AdvSerif";margin:0;padding:3pt 0;border-bottom:0.4pt dotted #9AA6B2}
.toc1{font-weight:700;font-size:10pt;margin-top:6pt !important;color:#15283F}.toc2{font-size:9pt;padding-left:16pt !important}
.tn{min-width:34pt;color:#DF5739}.tt{flex:1}.tp{min-width:24pt;text-align:right}
`

// ---------- handlers ----------

func (s *Server) handleAdvisoryPDF(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	rep, e := s.buildAdvisory(a, r)
	if e != nil {
		return e
	}
	doc, n, fonts, err := advisoryHTML(rep)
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
	plan := render.PrintPlan{AllowedFonts: fonts}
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
	w.Header().Set("Content-Type", "application/pdf")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="advisory-%s-%s-%s.pdf"`, rep.Audience, rep.Period, a.Org.ID))
	w.Header().Set("X-Records-Note", advisoryLabel)
	w.Header().Set("X-Records-Snapshot", rep.SnapshotHash)
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(pdf)
	return nil
}

func (s *Server) handleAdvisoryXLSX(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	rep, e := s.buildAdvisory(a, r)
	if e != nil {
		return e
	}
	data, err := writeXLSX(advisorySheets(rep))
	if err != nil {
		return errf(http.StatusInternalServerError, "export_failed", "the workbook could not be written")
	}
	w.Header().Set("Content-Type", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="advisory-%s-%s-%s.xlsx"`, rep.Audience, rep.Period, a.Org.ID))
	w.Header().Set("X-Records-Note", advisoryLabel)
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(data)
	return nil
}

// advisorySheets is the workbook: report details, findings by paragraph,
// row-level exceptions (not in the management version), action plan and
// penalty reference. Every cell is formula-neutralised.
func advisorySheets(rep *advisoryReport) []xlsxSheet {
	about := [][]string{{"Field", "Value"}, {"Brand", advisoryBrand}, {"Report", "Compliance advisory report, " + rep.AudienceName + " version"},
		{"Client", rep.OrgName}, {"Wage period", rep.Period}, {"Report version", rep.Version}, {"Data snapshot hash", rep.SnapshotHash},
		{"Generated", rep.GeneratedAt.UTC().Format(time.RFC3339)}, {"Tier", rep.Tier}, {"Overall rating", rep.Summary.RAG}, {"Note", advisoryFooter}}
	paras := [][]string{{"Para", "Statute", "Title", "Rating", "Severity", "Likelihood", "Tier", "Category", "Findings", "Employees", "Observation", "Act", "Section or rule", "Legal reference", "Source", "Source status", "Link", "Possible exposure", "Recommendation", "Do", "Don't", "Owner", "Target date"}}
	for _, g := range rep.Groups {
		for _, p := range g.Paras {
			c := p.Provision.Citation
			paras = append(paras, []string{p.No, p.Statute, p.Title, p.RAG, p.Severity, p.Likelihood, p.Tier, p.Category, fmt.Sprint(p.Count), fmt.Sprint(p.Employees),
				p.Observation, p.Provision.Act, p.Provision.Section, c.LegalRef, c.Source, c.Status, c.Link, p.Risk.Exposure, p.Recommendation,
				strings.Join(p.Dos, " | "), strings.Join(p.Donts, " | "), p.Owner, p.Due})
		}
	}
	plan := [][]string{{"Horizon", "Action", "Owner", "Due", "Evidence to retain", "Where"}}
	for _, a := range rep.Plan {
		plan = append(plan, []string{a.Horizon, a.Action, a.Owner, a.Due, a.Evidence, a.Link})
	}
	pen := [][]string{{"Provision", "Statutes", "Offence", "Fine and imprisonment as stated", "Compounding", "If not rectified"}}
	for _, p := range rep.Penalties {
		pen = append(pen, []string{p.Provision, strings.Join(p.Statutes, ", "), p.Offence, p.Penalty, p.Compounding, p.Rectify})
	}
	sheets := []xlsxSheet{{Name: "Report", Rows: about}, {Name: "Findings", Rows: paras}}
	if rep.Audience != "management" {
		rows := [][]string{{"Employee code", "Para", "Location", "Period", "Component", "What is wrong", "Exact fix", "Rule", "Legal reference", "Source", "Tier", "Category", "Severity", "Blocking", "Blocks"}}
		for _, f := range rep.Annex.Exceptions {
			rows = append(rows, []string{f.EmployeeCode, f.Para, f.LocationName, f.Period, f.Component, f.Problem, f.Fix, f.Citation.RuleID, f.Citation.LegalRef, f.Citation.Source,
				f.Tier, f.Category, f.Severity, fmt.Sprint(f.Blocking), strings.Join(f.Blocks, ", ")})
		}
		sheets = append(sheets, xlsxSheet{Name: "Exceptions", Rows: rows})
	}
	sheets = append(sheets, xlsxSheet{Name: "Action plan", Rows: plan}, xlsxSheet{Name: "Penalties", Rows: pen})
	if rep.Audience != "management" {
		sheets = append(sheets, xlsxSheet{Name: "Calculation traces", Rows: advisoryTraceRows(rep.findings)}) // R09.08 (rules_trace_export.go)
	}
	for i := range sheets {
		for r := range sheets[i].Rows {
			for c := range sheets[i].Rows[r] {
				sheets[i].Rows[r][c] = csvSafe(sheets[i].Rows[r][c])
			}
		}
	}
	return sheets
}
