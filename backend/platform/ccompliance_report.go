// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

// Contractor compliance report (workstream Y): the dashboard for one month
// as a PDF on the advisory print path (pinned fonts, Karma K, A4 pages,
// pinned Chromium) and as an XLSX with formula-neutralised cells.
//
//	GET /api/v2/cc/report.pdf?period=   cc.read
//	GET /api/v2/cc/report.xlsx?period=  cc.read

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

const ccReportTitle = "Contractor compliance report"

func ccRAGWord(r string) string {
	switch r {
	case "red":
		return "Red"
	case "amber":
		return "Amber"
	case "green":
		return "Green"
	}
	return "—"
}

func ccPill(r string) string {
	w := ccRAGWord(r)
	return "\x00" + fmt.Sprintf(`<span class="pill" style="color:%s;border-color:%s">%s</span>`, advRAGColour[w], advRAGColour[w], advEsc(w))
}

// ccReportLayout plans the body pages.
func ccReportLayout(db *ccDashboard) *advLayout {
	l := &advLayout{}
	l.section("1", "Summary")
	l.para(fmt.Sprintf("%s, wage month %s: %d contract(s) checked — %d red, %d amber, %d green. %s",
		db.OrgName, db.Period, len(db.Contracts), db.Counts["red"], db.Counts["amber"], db.Counts["green"], db.Note), "")
	rows := [][]string{}
	for _, s := range db.Sites {
		tr := make([]string, len(s.Trend))
		for i, t := range s.Trend {
			tr[i] = ccRAGWord(t)
		}
		rows = append(rows, []string{s.LocationName, "", fmt.Sprint(s.Contracts), fmt.Sprint(s.Missing), fmt.Sprint(s.Issues), strings.Join(tr, " · ")})
		rows[len(rows)-1][1] = ccPill(s.RAG)
	}
	l.heading(2, "1.1", "Sites", 40)
	l.table([]advCol{{"Site", 120}, {"Status", 50}, {"Contracts", 45}, {"Missing items", 50}, {"Issues", 40}, {"Trend " + db.Periods[0] + " to " + db.Period, 194}}, rows, "t")
	if len(db.Expiring) > 0 {
		l.heading(2, "1.2", "Licences expired or expiring", 40)
		rows = [][]string{}
		for _, x := range db.Expiring {
			rows = append(rows, []string{x["location_name"], x["work_order"], x["valid_to"], x["message"]})
		}
		l.table([]advCol{{"Site", 110}, {"Work order", 80}, {"Valid to", 60}, {"Note", 249}}, rows, "t")
	}
	l.section("2", "Contracts")
	for i, c := range db.Contracts {
		rec := db.Recommend[c.ContractID]
		l.heading(2, fmt.Sprintf("2.%d", i+1), c.LocationName+" · "+c.WorkOrder, 90)
		l.add(fmt.Sprintf(`<p class="sm">%s · status <b style="color:%s">%s</b> · licence %s valid to %s · deployed %d of %d · advisory recommendation: <b>%s</b></p>`,
			advEsc(c.PrincipalName), advRAGColour[ccRAGWord(c.RAG)], ccRAGWord(c.RAG), advEsc(ccOr(c.LicenceNo, "none")), advEsc(ccOr(c.LicenceValidTo, "not recorded")),
			c.Deployed, c.HeadcountCap, advEsc(rec.Label)), 30)
		items := [][]string{}
		for _, it := range c.Items {
			if it.Status == "off" || it.Status == "not_applicable" {
				continue
			}
			items = append(items, []string{it.Label, strings.ReplaceAll(it.Status, "_", " "), it.Due, ccOr(it.Detail, it.FileName)})
		}
		l.table([]advCol{{"Item", 170}, {"State", 60}, {"Due", 55}, {"Detail", 214}}, items, "t")
		if len(c.Issues) > 0 {
			iss := [][]string{}
			for _, x := range c.Issues {
				iss = append(iss, []string{x.Severity, x.Message})
			}
			l.table([]advCol{{"Severity", 60}, {"Reason", 439}}, iss, "t")
		}
	}
	l.section("3", "Method and limits")
	l.bullets([]string{
		"Checks follow the checklist, due days, challan tolerance and RAG thresholds in the organisation's settings (settings registry, area " + ccSettingsArea + ").",
		"PF and ESI challans are compared with the contributions in the wage records kept in Records; minimum wages are checked by the Records validation engine.",
		ccAdvisory,
		"Reference only: this report is not a legal opinion; verify with your adviser.",
	}, "")
	return l
}

func ccReportHTML(db *ccDashboard, generated time.Time) ([]byte, int, []string, error) {
	assets, err := advisoryLoadAssets()
	if err != nil {
		return nil, 0, nil, err
	}
	lay := ccReportLayout(db)
	total := len(lay.pages) + 1
	var b bytes.Buffer
	b.WriteString(`<!DOCTYPE html><html lang="en"><head><meta charset="utf-8"><meta http-equiv="Content-Security-Policy" content="` + render.PrintCSP + `"><title>` + ccReportTitle + `</title><style>`)
	b.WriteString(assets.css)
	b.WriteString(advisoryCSS)
	b.WriteString(`</style></head><body>`)
	foot := func(page int) {
		fmt.Fprintf(&b, `<div class="ft"><span>%s</span><span>%s</span><span>Page %d of %d</span></div></div>`, advEsc(advisoryFooter), advEsc(generated.UTC().Format("2006-01-02 15:04 UTC")), page, total)
	}
	fmt.Fprintf(&b, `<div class="pg cover"><img class="wm" src="%s" alt=""><div class="band">%s<div><div class="brand">%s</div><div class="brand-s">Contractor compliance</div></div></div>`,
		assets.watermark, advKMark(42, "#fff", advNavy), advEsc(advisoryBrand))
	fmt.Fprintf(&b, `<div class="cv"><p class="lbl">Advisory</p><h1 class="ct-title">%s</h1><p class="ct-sub">Wage month %s</p><table class="kv">`, ccReportTitle, advEsc(db.Period))
	for _, r := range [][2]string{{"Organisation", db.OrgName}, {"Contracts", fmt.Sprint(len(db.Contracts))}, {"Red / amber / green", fmt.Sprintf("%d / %d / %d", db.Counts["red"], db.Counts["amber"], db.Counts["green"])},
		{"Generated", generated.UTC().Format("2 January 2006, 15:04 UTC")}} {
		fmt.Fprintf(&b, `<tr><th>%s</th><td>%s</td></tr>`, advEsc(r[0]), advEsc(r[1]))
	}
	fmt.Fprintf(&b, `</table><div class="disc">%s</div></div>`, advEsc(ccAdvisory))
	foot(1)
	for i, p := range lay.pages {
		fmt.Fprintf(&b, `<div class="pg"><img class="wm" src="%s" alt=""><div class="rh">%s<span class="rh-b">%s</span><span class="rh-t">%s</span><span class="rh-r">%s · %s</span></div>`,
			assets.watermark, advKMark(14, advNavy, "#fff"), advEsc(advisoryBrand), ccReportTitle, advEsc(db.OrgName), advEsc(db.Period))
		b.WriteString(`<div class="body">` + p.body.String() + `</div>`)
		foot(i + 2)
	}
	b.WriteString(`</body></html>`)
	return b.Bytes(), total, assets.pdfFonts, nil
}

func ccReportSheets(db *ccDashboard) []xlsxSheet {
	about := [][]string{{"Field", "Value"}, {"Brand", advisoryBrand}, {"Report", ccReportTitle}, {"Organisation", db.OrgName}, {"Wage month", db.Period}, {"Note", ccAdvisory}}
	sites := [][]string{append([]string{"Site", "Status", "Contracts", "Missing items", "Issues"}, db.Periods...)}
	for _, s := range db.Sites {
		row := []string{s.LocationName, s.RAG, fmt.Sprint(s.Contracts), fmt.Sprint(s.Missing), fmt.Sprint(s.Issues)}
		sites = append(sites, append(row, s.Trend...))
	}
	contracts := [][]string{{"Site", "Work order", "Principal employer", "Status", "Recommendation", "Licence", "Licence valid to", "Licence limit", "Deployed", "Workers with wages", "Paid late", "Minimum-wage findings", "PF expected", "ESI expected", "Missing items"}}
	items := [][]string{{"Site", "Work order", "Item", "State", "Due", "File", "Review", "Detail"}}
	issues := [][]string{{"Site", "Work order", "Check", "Severity", "Reason"}}
	for _, c := range db.Contracts {
		contracts = append(contracts, []string{c.LocationName, c.WorkOrder, c.PrincipalName, c.RAG, db.Recommend[c.ContractID].Label, c.LicenceNo, c.LicenceValidTo, fmt.Sprint(c.HeadcountCap),
			fmt.Sprint(c.Deployed), fmt.Sprint(c.WorkersWithWage), fmt.Sprint(c.PaidLate), fmt.Sprint(c.MWFindings), c.PFExpected, c.ESIExpected, fmt.Sprint(c.Missing)})
		for _, it := range c.Items {
			items = append(items, []string{c.LocationName, c.WorkOrder, it.Label, it.Status, it.Due, it.FileName, it.Review, it.Detail})
		}
		for _, x := range c.Issues {
			issues = append(issues, []string{c.LocationName, c.WorkOrder, x.Check, x.Severity, x.Message})
		}
	}
	return []xlsxSheet{{Name: "Report", Rows: about}, {Name: "Sites", Rows: sites}, {Name: "Contracts", Rows: contracts}, {Name: "Checklist", Rows: items}, {Name: "Reasons", Rows: issues}}
}

func (s *Server) ccReportData(r *http.Request, a *authCtx) (*ccDashboard, *apiError) {
	if e := s.requireContractor(a); e != nil {
		return nil, e
	}
	period, e := s.ccPeriod(r)
	if e != nil {
		return nil, e
	}
	return s.ccBuildDashboard(a, period)
}

func (s *Server) handleCCReportXLSX(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	db, e := s.ccReportData(r, a)
	if e != nil {
		return e
	}
	data, err := writeXLSX(ccReportSheets(db))
	if err != nil {
		return errf(http.StatusInternalServerError, "export_failed", "the workbook could not be written")
	}
	w.Header().Set("Content-Type", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="contractor-compliance-%s.xlsx"`, db.Period))
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(data)
	return nil
}

func (s *Server) handleCCReportPDF(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	db, e := s.ccReportData(r, a)
	if e != nil {
		return e
	}
	doc, n, fonts, err := ccReportHTML(db, s.now())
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
			return errf(http.StatusServiceUnavailable, "pdf_engine_unavailable", "PDF printing is not configured on this server; use the XLSX or the screen")
		}
		return errf(http.StatusInternalServerError, "print_failed", "the report could not be printed: %s", truncate(err.Error(), 200))
	}
	w.Header().Set("Content-Type", "application/pdf")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="contractor-compliance-%s.pdf"`, db.Period))
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(pdf)
	return nil
}
