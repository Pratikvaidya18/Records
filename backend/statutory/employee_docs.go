// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package statutory

// Employee documents: the per-employee forms the law requires the employer to
// issue or keep per worker (wage slips such as MW Form XI / CLRA Form XIX /
// Code on Wages Form V, the CLRA Form XIV employment card, the CLRA Form XV
// service certificate, and leave cards / leave books such as CLRA Form O and
// the S&E and Factories leave books). The catalogue entry supplies the
// format (title lines, field labels and bindings); values come from the same
// resolver the registers use, so a slip never disagrees with the wage register.
// Each employee gets one A4 page; the bulk output is one PDF per employee in a
// ZIP plus one combined PDF. The combined PDF is printed once and each
// employee's page is extracted from it (pdfdoc), so a run costs one print.

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
	"time"

	"interim-registers/pdfdoc"
	"interim-registers/render"
	"interim-registers/workforce"
)

// EmployeeDocVersion is recorded in employee-document manifests.
const EmployeeDocVersion = "employee-docs-1.0"

// Employee document kinds.
const (
	DocWageSlip           = "wage_slip"
	DocEmploymentCard     = "employment_card"
	DocServiceCertificate = "service_certificate"
	DocLeaveCard          = "leave_card"
	DocAppointmentLetter  = "appointment_letter"
)

// EmployeeDocKinds lists the kinds in display order with their names.
var EmployeeDocKinds = []struct{ ID, Label string }{
	{DocWageSlip, "Wage slips"}, {DocEmploymentCard, "Employment cards"},
	{DocServiceCertificate, "Service certificates"}, {DocLeaveCard, "Leave cards and leave books"},
	{DocAppointmentLetter, "Letters of appointment"},
}

var (
	empDocSlipRe  = regexp.MustCompile(`(?i)\bwage[\s-]*slips?\b|\bpay[\s-]*slips?\b`)
	empDocCardRe  = regexp.MustCompile(`(?i)\bemployment[\s-]*cards?\b`)
	empDocSvcRe   = regexp.MustCompile(`(?i)\bservice[\s-]*certificates?\b`)
	empDocLeaveRe = regexp.MustCompile(`(?i)\bleave[\s-]*(?:cards?|books?)\b`)
	empDocLWWRe   = regexp.MustCompile(`(?i)\bleave\s+with\s+wages\b`)
	empDocApptRe  = regexp.MustCompile(`(?i)\b(?:letter\s+of\s+appointment|appointment\s+(?:letter|order))\b`)
	// Identifiers that are masked to their last four characters (PII minimisation,
	// ENGINEERING_STANDARDS §3 Data).
	empDocMaskRe = regexp.MustCompile(`(?i)aadhaar|aadhar|bank_account|bank\.account|account_no|\bpan\b|\.pan$`)
)

// EmployeeDocKind classifies a catalogue entry as an employee document kind,
// or "" when it is not one this generator produces. Classification reads the
// catalogue's own kind, title and title lines, never the data.
func EmployeeDocKind(e workforce.FormatEntry) string {
	text := strings.Join(append([]string{e.Title, e.Kind}, e.TitleLines...), " ")
	switch {
	case empDocApptRe.MatchString(text):
		// Only formats a statute or rules prescribe are in the catalogue
		// (e.g. OSH (Central) Rules 2026, rule 6); none is invented.
		return DocAppointmentLetter
	case e.Kind == "slip" || empDocSlipRe.MatchString(text):
		return DocWageSlip
	case empDocCardRe.MatchString(text):
		return DocEmploymentCard
	case empDocSvcRe.MatchString(text):
		return DocServiceCertificate
	case empDocLeaveRe.MatchString(text):
		return DocLeaveCard
	case e.ActCode == "factories" && empDocLWWRe.MatchString(text):
		// The Factories Rules' register of leave with wages (Form 15 in the
		// model rules) is kept with a separate page for each worker, which is
		// the worker's leave card.
		return DocLeaveCard
	}
	return ""
}

// EmployeeField is one printed label/value pair.
type EmployeeField struct {
	Label   string `json:"label"`
	Value   string `json:"value"`
	Binding string `json:"binding,omitempty"`
	Masked  bool   `json:"masked,omitempty"`
}

// EmployeeDoc is one employee's document.
type EmployeeDoc struct {
	EmployeeCode string          `json:"employee_code"`
	FileName     string          `json:"file_name"`
	Fields       []EmployeeField `json:"fields"`
	// VerificationHash is the sha256 of the canonical JSON of format id,
	// period, employee code and printed fields; it is printed on the page so a
	// copy can be checked against the manifest.
	VerificationHash string `json:"verification_hash"`
	PDFSHA256        string `json:"pdf_sha256,omitempty"`
	PDF              []byte `json:"-"`
	Missing          int    `json:"missing_count"`
}

// EmployeeDocsResult is the bulk output for one format, location and period.
type EmployeeDocsResult struct {
	Kind     string
	FormatID string
	Docs     []EmployeeDoc
	Combined []byte
	ZIP      []byte
	Missing  []workforce.MissingFact
	Manifest map[string]any
}

// empDocPage is the planned content of one employee page.
type empDocPage struct {
	doc   EmployeeDoc
	title []string
	head  []EmployeeField
}

// PlanEmployeeDocs resolves one document per employee in req without printing.
func PlanEmployeeDocs(req workforce.RenderRequest) ([]EmployeeDoc, []workforce.MissingFact, error) {
	pages, missing, err := planEmployeePages(req)
	if err != nil {
		return nil, nil, err
	}
	docs := make([]EmployeeDoc, len(pages))
	for i, p := range pages {
		docs[i] = p.doc
	}
	return docs, missing, nil
}

func planEmployeePages(req workforce.RenderRequest) ([]empDocPage, []workforce.MissingFact, error) {
	kind := EmployeeDocKind(req.Entry)
	if kind == "" {
		return nil, nil, blocked("NOT_AN_EMPLOYEE_DOCUMENT", req.Entry.ID, "This format is not a wage slip, employment card, service certificate or leave card.")
	}
	if !periodRe.MatchString(req.Period) {
		return nil, nil, blocked("INVALID_PERIOD", "period", "Period must be YYYY-MM.")
	}
	req.Entry = completeDayColumns(req.Entry, req.Period)
	months := map[string]workforce.MonthRecord{}
	for _, m := range req.Months {
		months[m.EmployeeCode] = m
	}
	var pages []empDocPage
	var missing []workforce.MissingFact
	seen := map[string]bool{}
	for _, emp := range req.Employees {
		if seen[emp.Code] || emp.Code == "" {
			continue
		}
		if req.Location.ID != "" && emp.LocationID != "" && emp.LocationID != req.Location.ID {
			continue
		}
		mr, ok := months[emp.Code]
		// A wage slip is issued for a wage period actually paid; cards,
		// service certificates and leave cards cover every worker on the roll.
		if kind == DocWageSlip && !ok {
			continue
		}
		seen[emp.Code] = true
		one := req
		one.Employees = []workforce.Employee{emp}
		one.Months = nil
		if ok {
			one.Months = []workforce.MonthRecord{mr}
		}
		m, err := buildModel(one)
		if err != nil {
			return nil, nil, blocked("INVALID_PERIOD", "period", err.Error())
		}
		p := empDocPage{title: req.Entry.TitleLines}
		if len(p.title) == 0 {
			p.title = []string{joinNonEmpty(" ", req.Entry.FormCode, req.Entry.Title)}
		}
		for _, h := range m.Header {
			if isSignBinding(h.Binding) {
				continue
			}
			p.head = append(p.head, maskedField(cleanLabel(h.Label), h.Value, h.Binding))
		}
		var row []string
		for i, ref := range m.RowRef {
			if ref == emp.Code {
				row = m.Rows[i]
				break
			}
		}
		for j, c := range m.Columns {
			if isSignBinding(c.Binding) || c.Binding == "calc.serial" {
				continue
			}
			v := ""
			if row != nil {
				v = row[j]
			}
			p.doc.Fields = append(p.doc.Fields, maskedField(cleanLabel(colName(c)), v, c.Binding))
		}
		p.doc.EmployeeCode = emp.Code
		p.doc.FileName = sanitizeFileName(fmt.Sprintf("%s_%s_%s.pdf", req.Entry.ID, emp.Code, req.Period))
		for _, mf := range m.Missing {
			if mf.Employee == emp.Code {
				p.doc.Missing++
				missing = append(missing, mf)
			}
		}
		p.doc.VerificationHash = empDocHash(req.Entry.ID, req.Period, emp.Code, append(append([]EmployeeField{}, p.head...), p.doc.Fields...))
		pages = append(pages, p)
	}
	if len(pages) == 0 {
		return nil, nil, blocked("NO_EMPLOYEES", "employees", "No employee in this location and period needs this document.")
	}
	return pages, missing, nil
}

func maskedField(label, value, binding string) EmployeeField {
	f := EmployeeField{Label: label, Value: value, Binding: binding}
	if value != "" && empDocMaskRe.MatchString(binding+" "+strings.ToLower(label)) {
		f.Value, f.Masked = MaskID(value), true
	}
	return f
}

// MaskID keeps the last four characters of an identifier.
func MaskID(v string) string {
	r := []rune(strings.TrimSpace(v))
	if len(r) <= 4 {
		return strings.Repeat("X", len(r))
	}
	return strings.Repeat("X", len(r)-4) + string(r[len(r)-4:])
}

func empDocHash(formatID, period, code string, fields []EmployeeField) string {
	type kv struct{ L, V string }
	payload := struct {
		F, P, E string
		V       []kv
	}{formatID, period, code, nil}
	for _, f := range fields {
		payload.V = append(payload.V, kv{f.Label, f.Value})
	}
	b, _ := json.Marshal(payload)
	s := sha256.Sum256(b)
	return hex.EncodeToString(s[:])
}

var empDocFileRe = regexp.MustCompile(`[^A-Za-z0-9._-]+`)

func sanitizeFileName(s string) string { return empDocFileRe.ReplaceAllString(s, "-") }

// RenderEmployeeDocs prints one PDF per employee and a combined PDF, and packs
// them with a manifest into a ZIP.
func (r *Renderer) RenderEmployeeDocs(ctx context.Context, req workforce.RenderRequest) (*EmployeeDocsResult, error) {
	pages, missing, err := planEmployeePages(req)
	if err != nil {
		return nil, err
	}
	print := r.cfg.Print
	if print == nil {
		print = render.PrintHTML
	}
	metrics, err := render.PinnedMetrics()
	if err != nil {
		return nil, err
	}
	periodTxt := req.Period
	if t, err := time.Parse("2006-01", req.Period); err == nil {
		periodTxt = t.Format("January 2006")
	}
	res := &EmployeeDocsResult{Kind: EmployeeDocKind(req.Entry), FormatID: req.Entry.ID, Missing: missing}
	if res.Missing == nil {
		res.Missing = []workforce.MissingFact{}
	}
	html, plan, err := empDocHTML(metrics, req, periodTxt, pages)
	if err != nil {
		return nil, err
	}
	combined, info, err := print(ctx, html, plan)
	if err != nil {
		return nil, err
	}
	res.Combined = combined
	for i := range pages {
		one, err := pdfdoc.ExtractPages(combined, []int{i})
		if err != nil {
			return nil, fmt.Errorf("employee document %s: %w", pages[i].doc.EmployeeCode, err)
		}
		pages[i].doc.PDF, pages[i].doc.PDFSHA256 = one, sha(one)
		res.Docs = append(res.Docs, pages[i].doc)
	}
	res.Manifest = map[string]any{
		"generator_version": EmployeeDocVersion,
		"kind":              res.Kind,
		"format_id":         req.Entry.ID,
		"format_code":       req.Entry.FormCode,
		"format_title":      req.Entry.Title,
		"act_code":          req.Entry.ActCode,
		"state":             req.Entry.State,
		"rule_ref":          req.Entry.RuleRef,
		"period":            req.Period,
		"location_id":       req.Location.ID,
		"org_id":            req.Org.ID,
		"documents":         res.Docs,
		"document_count":    len(res.Docs),
		"combined_pdf":      "combined.pdf",
		"combined_sha256":   sha(res.Combined),
		"missing_count":     len(res.Missing),
		"pii_policy":        "Aadhaar, bank account and PAN are printed as the last four characters only.",
		"prepared_at":       preparedAt(req).UTC().Format(time.RFC3339),
	}
	res.Manifest["pdf_engine"] = info
	if res.ZIP, err = empDocZIP(res); err != nil {
		return nil, err
	}
	return res, nil
}

func empDocZIP(res *EmployeeDocsResult) ([]byte, error) {
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	add := func(name string, b []byte) error {
		w, err := zw.CreateHeader(&zip.FileHeader{Name: name, Method: zip.Deflate, Modified: time.Date(1980, 1, 1, 0, 0, 0, 0, time.UTC)})
		if err != nil {
			return err
		}
		_, err = w.Write(b)
		return err
	}
	for _, d := range res.Docs {
		if err := add("employees/"+d.FileName, d.PDF); err != nil {
			return nil, err
		}
	}
	if err := add("combined.pdf", res.Combined); err != nil {
		return nil, err
	}
	mb, err := json.MarshalIndent(res.Manifest, "", "  ")
	if err != nil {
		return nil, err
	}
	if err := add("manifest.json", mb); err != nil {
		return nil, err
	}
	if err := zw.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// empDocHTML writes one A4 portrait page per employee page.
func empDocHTML(metrics *render.FontMetrics, req workforce.RenderRequest, periodTxt string, pages []empDocPage) ([]byte, render.PrintPlan, error) {
	plan := render.PrintPlan{AllowedFonts: []string{"LiberationSans"}, RequiredFonts: []string{"LiberationSans"}}
	scripts := map[string]bool{}
	check := func(s string) error {
		for _, ch := range s {
			if ch == '\n' || ch == '\r' || ch == '\t' {
				continue
			}
			if ch < 0x20 || ch == 0x7f {
				return blocked("INVALID_TEXT", fmt.Sprintf("%.40q", s), "Control characters cannot be printed.")
			}
			c := classifyRune(metrics, ch)
			if c == "" {
				return blocked("script_font_unavailable", fmt.Sprintf("U+%04X in %.40q", ch, s), "No pinned font covers this character.")
			}
			if c != scriptLatin && c != "joiner" {
				scripts[c] = true
			}
		}
		return nil
	}
	for _, p := range pages {
		for _, t := range p.title {
			if err := check(t); err != nil {
				return nil, plan, err
			}
		}
		for _, f := range append(append([]EmployeeField{}, p.head...), p.doc.Fields...) {
			if err := check(f.Label); err != nil {
				return nil, plan, err
			}
			if err := check(f.Value); err != nil {
				return nil, plan, err
			}
		}
	}
	latin, _, err := render.PinnedFontFiles()
	if err != nil {
		return nil, plan, err
	}
	var d bytes.Buffer
	d.WriteString("<!DOCTYPE html>\n<html lang=\"en\"><head><meta charset=\"utf-8\">\n")
	d.WriteString(`<meta http-equiv="Content-Security-Policy" content="` + render.PrintCSP + `">` + "\n")
	fmt.Fprintf(&d, "<title>%s</title>\n<style>\n", esc(joinNonEmpty(" ", req.Entry.FormCode, req.Entry.Title)))
	face := func(family, weight, mime, format string, b []byte) {
		fmt.Fprintf(&d, "@font-face{font-family:\"%s\";font-weight:%s;font-style:normal;font-display:block;src:url(data:%s;base64,%s) format(\"%s\")}\n", family, weight, mime, base64.StdEncoding.EncodeToString(b), format)
	}
	face("RecLatin", "400", "font/ttf", "truetype", latin["LiberationSans-Regular.ttf"])
	face("RecLatin", "700", "font/ttf", "truetype", latin["LiberationSans-Bold.ttf"])
	families := []string{`"RecLatin"`}
	for _, f := range scriptFonts {
		if !scripts[f.Script] {
			continue
		}
		reg, err := readPinned("fonts/"+f.Regular, f.RegSHA)
		if err != nil {
			return nil, plan, err
		}
		bold, err := readPinned("fonts/"+f.Bold, f.BoldSHA)
		if err != nil {
			return nil, plan, err
		}
		face(f.CSSFamily, "400", "font/woff2", "woff2", reg)
		face(f.CSSFamily, "700", "font/woff2", "woff2", bold)
		families = append(families, `"`+f.CSSFamily+`"`)
		plan.AllowedFonts = append(plan.AllowedFonts, f.PDFFamily)
		plan.RequiredFonts = append(plan.RequiredFonts, f.PDFFamily)
	}
	if scripts[scriptKannada] {
		face("RecKannada", "400", "font/ttf", "truetype", latin["NotoSansKannada-Regular.ttf"])
		face("RecKannada", "700", "font/ttf", "truetype", latin["NotoSansKannada-Bold.ttf"])
		families = append(families, `"RecKannada"`)
		plan.AllowedFonts = append(plan.AllowedFonts, "NotoSansKannada")
		plan.RequiredFonts = append(plan.RequiredFonts, "NotoSansKannada")
	}
	sz := render.A4Portrait
	fmt.Fprintf(&d, `@page{size:%spt %spt;margin:0}
html,body{margin:0;padding:0;background:#ffffff}
*{box-sizing:border-box}
body{font-family:%s;font-synthesis:none;font-kerning:none;font-variant-ligatures:none;color:%s;-webkit-print-color-adjust:exact;print-color-adjust:exact}
.pg{position:relative;overflow:hidden;break-after:page;page-break-after:always;width:%spt;height:%spt}
.pg:last-child{break-after:auto;page-break-after:auto}
.ct{position:absolute;left:48pt;top:42pt;width:%spt}
.rule{height:10pt;border-top:0.75pt solid %s}
.tl{text-align:center;margin:0 0 3pt 0;font-size:9pt;line-height:12pt}
.tl.h{font-size:12.5pt;line-height:16pt;font-weight:700}
table{border-collapse:collapse;table-layout:fixed;width:100%%;margin-top:10pt}
td{border:0.5pt solid %s;padding:3pt 5pt;font-size:9pt;line-height:12pt;vertical-align:top;word-wrap:break-word}
td.l{font-weight:700;width:42%%;background:%s}
table.hd td{border:0;border-bottom:0.5pt solid %s}
.sig{margin-top:40pt;display:flex;justify-content:flex-end}
.sig div{border-top:0.5pt solid %s;padding-top:3pt;font-size:9pt;font-weight:700;width:200pt;text-align:center}
.pf{position:absolute;left:48pt;width:%spt;bottom:22pt;font-size:7pt;line-height:9.5pt;color:%s}
`, f2(sz.W), f2(sz.H), strings.Join(families, ","), colText, f2(sz.W), f2(sz.H), f2(sz.W-96), colRule, colBorder, colBand, colBorder, colText, f2(sz.W-96), colMuted)
	d.WriteString("</style></head><body>\n")
	sigLabel := "Signature of employer / contractor"
	for _, l := range req.Entry.FooterLines {
		if strings.TrimSpace(l) != "" {
			sigLabel = strings.TrimSpace(l)
			break
		}
	}
	for _, p := range pages {
		fmt.Fprintf(&d, "<div class=\"pg\" data-employee=\"%s\"><div class=\"ct\"><div class=\"rule\"></div>\n", esc(p.doc.EmployeeCode))
		for i, t := range p.title {
			cls := "tl"
			if i == 0 {
				cls = "tl h"
			}
			fmt.Fprintf(&d, "<p class=\"%s\">%s</p>\n", cls, esc(t))
		}
		if len(p.head) > 0 {
			d.WriteString("<table class=\"hd\">")
			for _, f := range p.head {
				fmt.Fprintf(&d, "<tr><td class=\"l\">%s</td><td>%s</td></tr>", esc(f.Label), esc(f.Value))
			}
			d.WriteString("</table>\n")
		}
		if len(p.doc.Fields) > 0 {
			d.WriteString("<table>")
			for _, f := range p.doc.Fields {
				fmt.Fprintf(&d, "<tr><td class=\"l\">%s</td><td>%s</td></tr>", esc(f.Label), esc(f.Value))
			}
			d.WriteString("</table>\n")
		}
		fmt.Fprintf(&d, "<div class=\"sig\"><div>%s</div></div>\n</div>\n", esc(sigLabel))
		// No "page n of N": each page is also issued on its own.
		fmt.Fprintf(&d, "<div class=\"pf\">Employee code %s · Period %s · Verification sha256 %s<br>Prepared with Records by Karma · %s</div>\n</div>\n",
			esc(p.doc.EmployeeCode), esc(periodTxt), esc(p.doc.VerificationHash), esc(nonEmpty(req.Status, "not legally certified")))
		plan.Pages = append(plan.Pages, sz)
	}
	d.WriteString("</body></html>\n")
	if err := render.CheckPrintableHTML(d.Bytes()); err != nil {
		return nil, plan, err
	}
	return d.Bytes(), plan, nil
}

func nonEmpty(s, def string) string {
	if strings.TrimSpace(s) == "" {
		return def
	}
	return s
}
