// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

// Returns packs: one ZIP for a selection of returns. Online returns carry
// their generated upload files, the portal and a step-by-step guide; offline
// returns carry a printable return and a covering letter addressed to the
// authority for the location. Office details come from the location's
// jurisdiction mapping; anything not known is left as a marked blank to
// verify rather than guessed. Building a pack never files anything.

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/base64"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"interim-registers/render"
	"interim-registers/workforce"
)

const rdPackMax = 50

// rdLetter is the covering letter for one offline return. Fields that could
// not be resolved hold a "[VERIFY: …]" blank.
type rdLetter struct {
	Ref           string   `json:"ref"`
	Date          string   `json:"date"`
	FromOrg       string   `json:"from_org"`
	FromAddress   string   `json:"from_address"`
	Designation   string   `json:"designation"`
	Office        string   `json:"office"`
	Address       string   `json:"address"`
	District      string   `json:"district"`
	State         string   `json:"state"`
	Subject       string   `json:"subject"`
	Enclosures    []string `json:"enclosures"`
	Verify        []string `json:"verify"`
	Signatory     string   `json:"signatory"`
	OfficeSource  string   `json:"office_source"`
	DesignationOf string   `json:"designation_source"`
}

type rdPackEntry struct {
	ReturnID  string    `json:"return_id"`
	Folder    string    `json:"folder"`
	Name      string    `json:"name"`
	Location  string    `json:"location"`
	Period    string    `json:"period"`
	DueDate   string    `json:"due_date"`
	Status    string    `json:"status"`
	Mode      string    `json:"mode"`
	Portal    *RDPortal `json:"portal,omitempty"`
	Authority string    `json:"authority"`
	Files     []string  `json:"files"`
	Notes     []string  `json:"notes"`
	Letter    *rdLetter `json:"letter,omitempty"`
}

type rdPack struct {
	ID        string        `json:"id"`
	OrgID     string        `json:"org_id"`
	CreatedAt time.Time     `json:"created_at"`
	CreatedBy string        `json:"created_by"`
	Entries   []rdPackEntry `json:"entries"`
	Files     []string      `json:"files"`
	SHA256    string        `json:"sha256"`
	Size      int           `json:"size"`
	Printed   bool          `json:"printed_pdf"`
}

var (
	rdSlugRe   = regexp.MustCompile(`[^A-Za-z0-9]+`)
	rdVerifyRe = regexp.MustCompile(`\[VERIFY:[^\]]*\]`)
)

func rdSlug(s string, n int) string {
	s = strings.Trim(rdSlugRe.ReplaceAllString(s, "-"), "-")
	if len(s) > n {
		s = strings.Trim(s[:n], "-")
	}
	return s
}

func (s *Server) rdPackPath(orgID, id, ext string) (string, error) {
	if !validID(orgID) || !validID(id) {
		return "", fmt.Errorf("platform: invalid returns pack id %q", id)
	}
	return filepath.Join(filepath.Clean(s.cfg.DataDir), "returnpacks", orgID, id+ext), nil
}

// rdResolveLetter fills the covering letter from the location, its
// jurisdiction mapping and the return's filing authority.
func rdResolveLetter(org workforce.Org, loc workforce.Location, prof LocationProfile, hasProf bool, it workforce.ReturnDue, u RDReturn, today time.Time) rdLetter {
	l := rdLetter{Ref: "RET/" + rdSlug(loc.Name, 16) + "/" + it.Period, Date: today.Format("02 January 2006"), FromOrg: org.Name,
		FromAddress: strings.Join(rdNonEmpty(loc.Name, loc.Address, loc.City, loc.State, loc.PIN), ", "), State: loc.State,
		Signatory: "Authorised signatory (name and designation)"}
	l.Designation, l.DesignationOf = u.Authority, "returns reference (filing authority)"
	if l.Designation == "" {
		l.Designation, l.DesignationOf = it.Authority, "returns calendar"
	}
	if l.Designation == "" {
		l.Designation, l.DesignationOf = "[VERIFY: designation of the filing authority]", ""
		l.Verify = append(l.Verify, "Designation of the authority this return is filed with")
	}
	j := prof.Jurisdiction
	l.District = prof.District
	if l.District == "" {
		l.District = j.District
	}
	switch {
	case hasProf && (j.Status == "accepted" || j.Status == "overridden") && j.Office != "":
		l.Office, l.OfficeSource = strings.Join(rdNonEmpty(j.Office, j.Circle), ", "), "location jurisdiction ("+j.Status+")"
	case hasProf && j.SuggestedOffice != "":
		l.Office, l.OfficeSource = strings.Join(rdNonEmpty(j.SuggestedOffice, j.SuggestedCircle), ", ")+" [VERIFY: suggested office, not yet confirmed]", "location jurisdiction (suggestion)"
		l.Verify = append(l.Verify, "Office and circle (only a suggestion is on record for this location)")
	default:
		l.Office = "[VERIFY: office / circle having jurisdiction over " + svcOrDash(loc.City) + "]"
		l.Verify = append(l.Verify, "Office and circle — map the location's jurisdiction in Records")
	}
	l.Address = "[VERIFY: postal address of the office" + rdIn(l.District, loc.State) + "]"
	l.Verify = append(l.Verify, "Postal address of the office (Records holds no office address table yet)")
	if l.District == "" {
		l.District = "[VERIFY: district]"
		l.Verify = append(l.Verify, "District of the location")
	}
	l.Subject = "Submission of " + svcOrDash(u.Name) + rdParen(u.Form) + " for the period ending " + it.Period + " — " + loc.Name
	l.Enclosures = []string{"The return" + rdParen(u.Form) + " — " + svcOrDash(u.Copies)}
	for _, d := range u.Documents {
		if !strings.Contains(strings.ToLower(d), "covering letter") && !strings.Contains(strings.ToLower(d), "the return") {
			l.Enclosures = append(l.Enclosures, d)
		}
	}
	return l
}

func rdNonEmpty(v ...string) []string {
	var out []string
	for _, x := range v {
		if x = strings.TrimSpace(x); x != "" {
			out = append(out, x)
		}
	}
	return out
}

func rdIn(district, state string) string {
	if p := strings.Join(rdNonEmpty(district, state), ", "); p != "" {
		return ", " + p
	}
	return ""
}

func rdParen(s string) string {
	if s == "" {
		return ""
	}
	return " (" + s + ")"
}

// ---------- printable documents ----------

// rdPage is the page size and body font of a printed document; a return's
// reviewed layout may turn it to landscape and set the font size.
type rdPage struct {
	size   render.PageSize
	fontPt int
}

var rdA4 = rdPage{size: render.A4Portrait, fontPt: 10}

func rdPageOf(l *RFLayout) rdPage {
	p := rdA4
	if l == nil {
		return p
	}
	if l.Orientation == "landscape" {
		p.size = render.A4Landscape
	}
	if l.FontPt >= 7 && l.FontPt <= 14 {
		p.fontPt = l.FontPt
	}
	return p
}

// rdPrintDoc lays out pages in the house print style (A4, LiberationSans).
func rdPrintDoc(title string, pages []string, pg rdPage) ([]byte, error) {
	raw, _, err := render.PinnedFontFiles()
	if err != nil {
		return nil, fmt.Errorf("returns pack fonts: %w", err)
	}
	var b bytes.Buffer
	b.WriteString(`<!DOCTYPE html><html lang="en"><head><meta charset="utf-8"><meta http-equiv="Content-Security-Policy" content="` + render.PrintCSP + `"><title>` + html.EscapeString(title) + `</title><style>`)
	fmt.Fprintf(&b, `@font-face{font-family:"L";src:url(data:font/ttf;base64,%s)}`, base64.StdEncoding.EncodeToString(raw["LiberationSans-Regular.ttf"]))
	if bold, ok := raw["LiberationSans-Bold.ttf"]; ok {
		fmt.Fprintf(&b, `@font-face{font-family:"L";font-weight:700;src:url(data:font/ttf;base64,%s)}`, base64.StdEncoding.EncodeToString(bold))
	}
	fmt.Fprintf(&b, `@page p{size:%.2fpt %.2fpt;margin:0}.pg{page:p;width:%.2fpt;height:%.2fpt}p{font-size:%dpt}table{font-size:%.1fpt}`,
		pg.size.W, pg.size.H, pg.size.W, pg.size.H, pg.fontPt, float64(pg.fontPt)-1.5)
	b.WriteString(`body{margin:0;font-family:"L";color:#1d2733;font-kerning:none;font-variant-ligatures:none}
.pg{overflow:hidden;break-after:page;box-sizing:border-box;padding:44pt 52pt 56pt;position:relative}
.pg:last-child{break-after:auto}h1{font-size:15pt;margin:0 0 6pt}h2{font-size:11.5pt;margin:10pt 0 4pt}
p{line-height:1.4;margin:0 0 6pt}.sm{font-size:8.5pt;color:#5a6676}.v{background:#fff4c2;font-weight:700}
table{border-collapse:collapse;width:100%}td,th{border:0.5pt solid #9aa6b2;padding:3pt 4pt;text-align:left;vertical-align:top;height:12pt}
.ft{position:absolute;left:52pt;right:52pt;bottom:24pt;font-size:8pt;color:#5a6676;border-top:0.5pt solid #c9d1da;padding-top:4pt}
</style></head><body>`)
	for i, p := range pages {
		fmt.Fprintf(&b, `<div class="pg">%s<div class="ft">%s · page %d of %d</div></div>`, p, html.EscapeString(title), i+1, len(pages))
	}
	b.WriteString(`</body></html>`)
	return b.Bytes(), nil
}

// rdVerifyHTML highlights the "[VERIFY: …]" blanks in escaped text.
func rdVerifyHTML(s string) string {
	e := html.EscapeString(s)
	return rdVerifyRe.ReplaceAllStringFunc(e, func(m string) string { return `<span class="v">` + m + `</span>` })
}

func rdLetterPage(l rdLetter) string {
	var b strings.Builder
	fmt.Fprintf(&b, `<p><b>%s</b><br>%s</p>`, html.EscapeString(l.FromOrg), html.EscapeString(l.FromAddress))
	fmt.Fprintf(&b, `<p>Ref: %s<br>Date: %s</p>`, html.EscapeString(l.Ref), html.EscapeString(l.Date))
	fmt.Fprintf(&b, `<p>To,<br>The %s<br>%s<br>%s<br>District: %s, %s</p>`, rdVerifyHTML(l.Designation), rdVerifyHTML(l.Office), rdVerifyHTML(l.Address),
		rdVerifyHTML(l.District), html.EscapeString(svcOrDash(l.State)))
	fmt.Fprintf(&b, `<p><b>Sub: %s</b></p><p>Dear Sir/Madam,</p>`, html.EscapeString(l.Subject))
	b.WriteString(`<p>We submit herewith the above return for our establishment for the period stated, prepared from our records and signed by the authorised signatory. We request you to kindly take the same on record and acknowledge receipt on the duplicate copy / acknowledgement slip enclosed.</p>`)
	b.WriteString(`<p>Enclosures:</p><ol style="font-size:10pt;margin:0 0 8pt">`)
	for _, e := range l.Enclosures {
		fmt.Fprintf(&b, `<li>%s</li>`, html.EscapeString(e))
	}
	b.WriteString(`<li>Acknowledgement slip (for return)</li></ol>`)
	fmt.Fprintf(&b, `<p>Thanking you,<br>Yours faithfully,<br>For %s</p><p style="margin-top:36pt">%s<br>(Signature and seal)</p>`, html.EscapeString(l.FromOrg), html.EscapeString(l.Signatory))
	if len(l.Verify) > 0 {
		fmt.Fprintf(&b, `<p class="sm">Before sending, verify: %s.</p>`, html.EscapeString(strings.Join(l.Verify, "; ")))
	}
	return b.String()
}

// rdReturnPages prints the return's fields and tables with the values of the
// latest saved draft version, leaving blanks to complete by hand.
func rdReturnPages(u RDReturn, it workforce.ReturnDue, loc workforce.Location, ver *WorkbenchVersion) []string {
	title := u.Name
	if u.Layout != nil && u.Layout.Title != "" {
		title = u.Layout.Title
	}
	head := fmt.Sprintf(`<h1>%s</h1><p class="sm">%s · %s · period ending %s · due %s</p>`, html.EscapeString(svcOrDash(title)),
		html.EscapeString(rdParen(u.Form)), html.EscapeString(loc.Name), html.EscapeString(it.Period), html.EscapeString(it.DueDate))
	if u.Layout != nil {
		for _, h := range u.Layout.HeaderLines {
			head += `<p>` + html.EscapeString(h) + `</p>`
		}
	}
	if ver == nil {
		head += `<p class="sm">No saved draft: complete the blanks by hand, or fill the return in Records and rebuild the pack.</p>`
	} else {
		head += fmt.Sprintf(`<p class="sm">Values from draft version %d saved %s. Check every value before signing.</p>`, ver.N, ver.SavedAt.Format("02 Jan 2006"))
	}
	val := func(id string) string {
		if ver != nil {
			return ver.Values[id]
		}
		return ""
	}
	var pages []string
	const per = 26
	for i := 0; i < len(u.Fields) || i == 0; i += per {
		var b strings.Builder
		if i == 0 {
			b.WriteString(head)
		}
		b.WriteString(`<table><tr><th style="width:8%">Line</th><th style="width:52%">Particulars</th><th>Entry</th></tr>`)
		for _, f := range u.Fields[i:min(i+per, len(u.Fields))] {
			fmt.Fprintf(&b, `<tr><td>%s</td><td>%s</td><td>%s</td></tr>`, html.EscapeString(f.Line), html.EscapeString(f.Label), html.EscapeString(val(f.ID)))
		}
		b.WriteString(`</table>`)
		pages = append(pages, b.String())
	}
	for _, t := range u.Tables {
		pages = append(pages, rdTablePage(t, ver))
	}
	decl := `<h2>Declaration</h2><p>Certified that the particulars given above are true to the best of my knowledge and belief.</p><p style="margin-top:40pt">Place: ____________ &nbsp; Date: ____________</p><p style="margin-top:30pt">Signature of the employer / authorised signatory, with name, designation and seal</p>`
	if u.Layout != nil {
		for _, f := range u.Layout.FooterLines {
			decl += `<p class="sm">` + html.EscapeString(f) + `</p>`
		}
	}
	pages = append(pages, decl)
	return pages
}

func rdTablePage(t wbTable, ver *WorkbenchVersion) string {
	var b strings.Builder
	fmt.Fprintf(&b, `<h2>%s</h2><table><tr>`, html.EscapeString(svcOrDash(t.Title)))
	cols := t.Columns
	if len(cols) > 9 {
		cols = cols[:9]
	}
	for _, c := range cols {
		fmt.Fprintf(&b, `<th>%s</th>`, html.EscapeString(c.Label))
	}
	b.WriteString(`</tr>`)
	var rows [][]string
	if ver != nil {
		rows = ver.Tables[t.ID]
	}
	n := len(rows)
	if n < 10 {
		n = 10
	}
	if n > 28 {
		n = 28
	}
	for i := 0; i < n; i++ {
		b.WriteString(`<tr>`)
		for j := range cols {
			v := ""
			if i < len(rows) && j < len(rows[i]) {
				v = rows[i][j]
			}
			fmt.Fprintf(&b, `<td>%s</td>`, html.EscapeString(v))
		}
		b.WriteString(`</tr>`)
	}
	b.WriteString(`</table>`)
	if len(t.Columns) > len(cols) || len(rows) > n {
		b.WriteString(`<p class="sm">Shortened for print: the full table is in the generated return file.</p>`)
	}
	return b.String()
}

func rdSlipPage(org workforce.Org, loc workforce.Location, it workforce.ReturnDue, u RDReturn, l rdLetter) string {
	return fmt.Sprintf(`<h1>Acknowledgement slip</h1><p class="sm">To be stamped and signed by the receiving office and returned to the establishment.</p>
<table><tr><th style="width:40%%">Establishment</th><td>%s — %s</td></tr><tr><th>Return</th><td>%s%s</td></tr><tr><th>Period</th><td>%s</td></tr>
<tr><th>Submitted to</th><td>%s, %s</td></tr><tr><th>Letter reference</th><td>%s</td></tr><tr><th>Mode</th><td>In person / Registered post AD (strike out one)</td></tr>
<tr><th>Date received</th><td></td></tr><tr><th>Inward / diary number</th><td></td></tr><tr><th>Received by (name, designation)</th><td></td></tr><tr><th>Office stamp and signature</th><td style="height:70pt"></td></tr></table>`,
		html.EscapeString(org.Name), html.EscapeString(loc.Name), html.EscapeString(u.Name), html.EscapeString(rdParen(u.Form)), html.EscapeString(it.Period),
		rdVerifyHTML(l.Designation), rdVerifyHTML(l.Office), html.EscapeString(l.Ref))
}

// rdPrint prints pages to PDF; without a configured print engine it keeps
// the HTML so the pack still carries a printable document.
func rdPrint(ctx context.Context, title string, pages []string, pg rdPage) ([]byte, string, bool, error) {
	doc, err := rdPrintDoc(title, pages, pg)
	if err != nil {
		return nil, "", false, err
	}
	plan := render.PrintPlan{AllowedFonts: []string{"LiberationSans"}}
	for range pages {
		plan.Pages = append(plan.Pages, pg.size)
	}
	pdf, _, err := render.PrintHTML(ctx, doc, plan)
	if err == nil {
		return pdf, ".pdf", true, nil
	}
	var be *render.BlockedError
	if errors.As(err, &be) {
		return doc, ".html", false, nil
	}
	return nil, "", false, fmt.Errorf("print %s: %w", title, err)
}

// ---------- guides ----------

func rdOnlineGuide(it workforce.ReturnDue, u RDReturn, files []string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "FILING GUIDE — %s\nLocation: %s · period %s · due %s\n\n", u.Name, it.LocationName, it.Period, it.DueDate)
	if u.Portal != nil {
		fmt.Fprintf(&b, "Portal: %s\nURL: %s\n\n", u.Portal.Name, u.Portal.URL)
	} else {
		b.WriteString("Portal: [VERIFY: the filing portal for this return]\n\n")
	}
	b.WriteString("Steps (login, menu path, upload, validation, payment or challan, acknowledgement):\n")
	steps := u.Steps
	if len(steps) == 0 {
		steps = []string{"Log in to the portal with the establishment's credentials.", "Open the return or upload menu for this return and period.",
			"Upload the file(s) in this folder, or key in the values from the draft.", "Fix any validation errors the portal reports and upload again.",
			"Pay the dues or generate the challan where the return carries a payment.", "Submit, then download the acknowledgement or receipt."}
	}
	for i, s := range steps {
		fmt.Fprintf(&b, "%d. %s\n", i+1, s)
	}
	b.WriteString("\nFiles in this folder:\n")
	for _, f := range files {
		fmt.Fprintf(&b, "- %s\n", f)
	}
	if len(files) == 0 {
		b.WriteString("- none yet: generate the return in Records (Returns > workbench or Generate file) and rebuild the pack\n")
	}
	rdChecklist(&b, u)
	b.WriteString("\nPortal menus change: follow the portal's current screens where they differ. Records does not file returns.\n")
	return b.String()
}

func rdOfflineGuide(it workforce.ReturnDue, u RDReturn, l rdLetter) string {
	var b strings.Builder
	fmt.Fprintf(&b, "FILING GUIDE (offline) — %s\nLocation: %s · period %s · due %s\n\n", u.Name, it.LocationName, it.Period, it.DueDate)
	fmt.Fprintf(&b, "Place of filing: %s, %s, %s\n", l.Designation, l.Office, l.Address)
	b.WriteString("Mode: in person (get the acknowledgement slip stamped) or registered post with acknowledgement due\n")
	fmt.Fprintf(&b, "Copies: %s\nSignatures and seals: %s\n\nSteps:\n", svcOrDash(u.Copies), svcOrDash(u.Signatures))
	for i, s := range u.Steps {
		fmt.Fprintf(&b, "%d. %s\n", i+1, s)
	}
	rdChecklist(&b, u)
	if len(l.Verify) > 0 {
		b.WriteString("\nVERIFY before sending:\n")
		for _, v := range l.Verify {
			fmt.Fprintf(&b, "- %s\n", v)
		}
	}
	b.WriteString("\nRecords does not file returns.\n")
	return b.String()
}

func rdChecklist(b *strings.Builder, u RDReturn) {
	b.WriteString("\nDocuments needed:\n")
	for _, d := range u.Documents {
		fmt.Fprintf(b, "- %s\n", d)
	}
	b.WriteString("\nChecklist:\n[ ] values checked against the registers\n[ ] signed")
	if u.Mode != "online" {
		b.WriteString(" and sealed on every page")
	}
	b.WriteString("\n[ ] dues paid / challan generated where applicable\n[ ] acknowledgement kept\n[ ] acknowledgement recorded in Records\n")
}

func rdAckRecord(it workforce.ReturnDue) string {
	return fmt.Sprintf(`ACKNOWLEDGEMENT RECORD — %s, %s, period %s

Acknowledgement / reference number: ______________________
Date of filing: ____________   Filed by: ______________________
Amount paid and challan number (if any): ______________________

After filing, record the number and upload the receipt in Records:
Returns > %s > Filing details (or POST /api/v1/returns/%s/filing and /evidence).
`, it.Obligation, it.LocationName, it.Period, it.ID, it.ID)
}

// ---------- assembly ----------

type rdPackCtx struct {
	s       *Server
	a       *authCtx
	ctx     context.Context
	org     workforce.Org
	locs    map[string]workforce.Location
	profs   map[string]LocationProfile
	drafts  []WorkbenchDraft
	filings map[string]ReturnFiling
	today   time.Time
	zw      *zip.Writer
	files   []string
	printed bool
}

func (c *rdPackCtx) add(name string, data []byte) error {
	w, err := c.zw.Create(name)
	if err != nil {
		return fmt.Errorf("pack entry %s: %w", name, err)
	}
	if _, err := w.Write(data); err != nil {
		return fmt.Errorf("pack entry %s: %w", name, err)
	}
	c.files = append(c.files, name)
	return nil
}

// latestVersion picks the newest saved version of a draft for the item.
func (c *rdPackCtx) latestVersion(it workforce.ReturnDue, u RDReturn) (*WorkbenchDraft, *WorkbenchVersion) {
	var best *WorkbenchDraft
	for i := range c.drafts {
		d := &c.drafts[i]
		match := d.ReturnID == it.ID || (d.LocationID == it.LocationID && d.Period == it.Period && (u.Template == d.FormID || u.ID == d.FormID))
		if match && len(d.Versions) > 0 && (best == nil || d.UpdatedAt.After(best.UpdatedAt)) {
			best = d
		}
	}
	if best == nil {
		return nil, nil
	}
	return best, &best.Versions[len(best.Versions)-1]
}

func (c *rdPackCtx) addGenerated(dir string, it workforce.ReturnDue, u RDReturn, e *rdPackEntry) error {
	if g, err := c.s.loadGeneration(c.a.Org.ID, it.ID); err == nil {
		if ae := c.s.chargeDownload(c.a, g.GenerationID); ae != nil {
			e.Notes = append(e.Notes, "Generated file not included: "+ae.Msg)
		} else {
			for _, f := range g.Result.Files {
				data, err := c.s.arts.Get(returnArtifact(c.a.Org.ID, it.ID, g.GenerationID, f.Name))
				if err != nil || sha256Hex(data) != f.SHA256 {
					e.Notes = append(e.Notes, "Stored file "+f.Name+" failed its integrity check; regenerate it")
					continue
				}
				if err := c.add(dir+"upload/"+f.Name, data); err != nil {
					return err
				}
				e.Files = append(e.Files, dir+"upload/"+f.Name)
			}
		}
	}
	if d, _ := c.latestVersion(it, u); d != nil && len(d.Generations) > 0 {
		g := d.Generations[len(d.Generations)-1]
		path, err := c.s.wbFilePath(c.a.Org.ID, d.ID, g.ID)
		if err != nil {
			return nil
		}
		data, err := os.ReadFile(path)
		if err != nil || sha256Hex(data) != g.SHA256 {
			e.Notes = append(e.Notes, "Workbench file "+g.Name+" is missing or failed its integrity check; generate it again")
			return nil
		}
		if ae := c.s.chargeDownload(c.a, g.ID); ae != nil {
			e.Notes = append(e.Notes, "Workbench file not included: "+ae.Msg)
			return nil
		}
		if err := c.add(dir+"return/"+g.Name, data); err != nil {
			return err
		}
		e.Files = append(e.Files, dir+"return/"+g.Name)
	}
	return nil
}

func (c *rdPackCtx) addOnline(dir string, it workforce.ReturnDue, u RDReturn, e *rdPackEntry) error {
	if err := c.addGenerated(dir, it, u, e); err != nil {
		return err
	}
	if len(e.Files) == 0 {
		e.Notes = append(e.Notes, "No generated file yet: generate the return in Records, then rebuild the pack")
	}
	if err := c.add(dir+"FILING_GUIDE.txt", []byte(rdOnlineGuide(it, u, e.Files))); err != nil {
		return err
	}
	if err := c.add(dir+"ACKNOWLEDGEMENT_RECORD.txt", []byte(rdAckRecord(it))); err != nil {
		return err
	}
	e.Files = append(e.Files, dir+"FILING_GUIDE.txt", dir+"ACKNOWLEDGEMENT_RECORD.txt")
	return nil
}

func (c *rdPackCtx) addOffline(dir string, it workforce.ReturnDue, u RDReturn, e *rdPackEntry) error {
	loc := c.locs[it.LocationID]
	prof, has := c.profs[it.LocationID]
	l := rdResolveLetter(c.org, loc, prof, has, it, u, c.today)
	e.Letter = &l
	_, ver := c.latestVersion(it, u)
	docs := []struct {
		name  string
		pages []string
		page  rdPage
	}{
		{"RETURN", rdReturnPages(u, it, loc, ver), rdPageOf(u.Layout)},
		{"COVERING_LETTER", []string{rdLetterPage(l)}, rdA4},
		{"ACKNOWLEDGEMENT_SLIP", []string{rdSlipPage(c.org, loc, it, u, l)}, rdA4},
	}
	for _, d := range docs {
		data, ext, pdf, err := rdPrint(c.ctx, d.name+" "+it.Period, d.pages, d.page)
		if err != nil {
			return err
		}
		c.printed = c.printed || pdf
		if err := c.add(dir+d.name+ext, data); err != nil {
			return err
		}
		e.Files = append(e.Files, dir+d.name+ext)
	}
	if err := c.addGenerated(dir, it, u, e); err != nil {
		return err
	}
	if err := c.add(dir+"FILING_GUIDE.txt", []byte(rdOfflineGuide(it, u, l))); err != nil {
		return err
	}
	e.Files = append(e.Files, dir+"FILING_GUIDE.txt")
	return nil
}

func (c *rdPackCtx) entry(n int, it workforce.ReturnDue) (rdPackEntry, error) {
	u, ok := c.s.rdForItem(c.a.Org.ID, c.s.rdItemOf(it))
	if !ok {
		u = RDReturn{Name: it.Obligation, Act: it.ActCode, ActCode: it.ActCode, Authority: it.Authority, Mode: "offline"}
		if it.PortalOnly {
			u.Mode = "online"
		}
		rdFillOffline(&u, nil, "")
	}
	f, has := c.filings[it.ID]
	e := rdPackEntry{ReturnID: it.ID, Name: svcOrDash(u.Name), Location: it.LocationName, Period: it.Period, DueDate: it.DueDate,
		Status: rwStatus(it, f, has, c.today.Format("2006-01-02")), Mode: u.Mode, Portal: u.Portal, Authority: svcOrDash(u.Authority), Files: []string{}, Notes: []string{}}
	e.Folder = fmt.Sprintf("%02d-%s-%s/", n, rdSlug(u.Form+" "+it.LocationName, 40), it.Period)
	var err error
	if u.Mode == "online" {
		err = c.addOnline(e.Folder, it, u, &e)
	} else {
		if u.Mode == "hybrid" {
			e.Notes = append(e.Notes, "Hybrid: file on the portal where the state has enabled it; this folder also carries the offline set")
		}
		err = c.addOffline(e.Folder, it, u, &e)
	}
	return e, err
}

func rdIndexCSV(entries []rdPackEntry) ([]byte, error) {
	var b bytes.Buffer
	w := csv.NewWriter(&b)
	_ = w.Write([]string{"#", "Return", "Location", "Period", "Due date", "Status", "Mode", "Portal / authority", "Folder", "Notes"})
	for i, e := range entries {
		where := e.Authority
		if e.Portal != nil {
			where = e.Portal.Name + " " + e.Portal.URL
		}
		_ = w.Write([]string{fmt.Sprint(i + 1), e.Name, e.Location, e.Period, e.DueDate, e.Status, e.Mode, where, e.Folder, strings.Join(e.Notes, "; ")})
	}
	w.Flush()
	if err := w.Error(); err != nil {
		return nil, fmt.Errorf("pack index: %w", err)
	}
	return b.Bytes(), nil
}

func rdIndexHTML(org string, entries []rdPackEntry, at time.Time) []byte {
	var b strings.Builder
	fmt.Fprintf(&b, `<!DOCTYPE html><html lang="en"><head><meta charset="utf-8"><title>Returns pack</title><style>body{font-family:sans-serif;margin:24px;color:#1d2733}table{border-collapse:collapse}td,th{border:1px solid #c9d1da;padding:4px 8px;text-align:left;font-size:13px}</style></head><body><h1>Returns pack — %s</h1><p>Built %s. Records does not file returns: follow each folder's FILING_GUIDE.</p><table><tr><th>#</th><th>Return</th><th>Location</th><th>Period</th><th>Due date</th><th>Status</th><th>Mode</th><th>Folder</th></tr>`,
		html.EscapeString(org), at.Format("02 Jan 2006 15:04 MST"))
	for i, e := range entries {
		fmt.Fprintf(&b, `<tr><td>%d</td><td>%s</td><td>%s</td><td>%s</td><td>%s</td><td>%s</td><td>%s</td><td>%s</td></tr>`, i+1, html.EscapeString(e.Name), html.EscapeString(e.Location),
			html.EscapeString(e.Period), html.EscapeString(e.DueDate), html.EscapeString(e.Status), html.EscapeString(e.Mode), html.EscapeString(e.Folder))
	}
	b.WriteString(`</table></body></html>`)
	return []byte(b.String())
}

// rdItemsFor resolves the selected ids with one calendar read, falling back
// to the per-id lookup only for ids outside that range.
func (s *Server) rdItemsFor(a *authCtx, ids []string, from, to string) ([]workforce.ReturnDue, *apiError) {
	items, _, e := s.calendar(a.Org.ID, from, to)
	if e != nil {
		return nil, e
	}
	by := map[string]workforce.ReturnDue{}
	for _, it := range items {
		if a.inScope(it.LocationID) {
			by[it.ID] = it
		}
	}
	out := make([]workforce.ReturnDue, 0, len(ids))
	for _, id := range ids {
		it, ok := by[id]
		if !ok {
			p, e := s.findReturn(a, id)
			if e != nil {
				return nil, e
			}
			if p == nil {
				return nil, errf(http.StatusUnprocessableEntity, "validation_failed", "return %s is not in your calendar", id)
			}
			it = *p
		}
		out = append(out, it)
	}
	return out, nil
}

func rdPackInput(r *http.Request) ([]string, *apiError) {
	var in struct {
		ReturnIDs []string `json:"return_ids"`
	}
	if e := decodeJSON(r, &in); e != nil {
		return nil, e
	}
	if len(in.ReturnIDs) == 0 || len(in.ReturnIDs) > rdPackMax {
		return nil, errf(http.StatusUnprocessableEntity, "validation_failed", "choose 1 to %d returns", rdPackMax)
	}
	seen := map[string]bool{}
	var ids []string
	for _, id := range in.ReturnIDs {
		id = strings.TrimSpace(id)
		if id == "" || len(id) > 80 || !returnFileNameRe.MatchString(id) {
			return nil, errf(http.StatusUnprocessableEntity, "validation_failed", "invalid return id")
		}
		if !seen[id] {
			seen[id] = true
			ids = append(ids, id)
		}
	}
	return ids, nil
}

// buildPack writes the ZIP for the items and returns its manifest.
func (s *Server) rdBuildPack(ctx context.Context, a *authCtx, items []workforce.ReturnDue) (rdPack, []byte, error) {
	org, err := s.repo.Org(a.Org.ID)
	if err != nil {
		return rdPack{}, nil, fmt.Errorf("pack org: %w", err)
	}
	locs, err := s.repo.ListLocations(a.Org.ID)
	if err != nil {
		return rdPack{}, nil, fmt.Errorf("pack locations: %w", err)
	}
	profs, err := s.repo.LocationProfiles(a.Org.ID)
	if err != nil {
		return rdPack{}, nil, fmt.Errorf("pack location profiles: %w", err)
	}
	drafts, err := s.repo.ListDrafts(a.Org.ID)
	if err != nil {
		return rdPack{}, nil, fmt.Errorf("pack drafts: %w", err)
	}
	var buf bytes.Buffer
	c := &rdPackCtx{s: s, a: a, ctx: ctx, org: org, locs: map[string]workforce.Location{}, profs: profs, drafts: drafts,
		filings: map[string]ReturnFiling{}, today: s.now(), zw: zip.NewWriter(&buf)}
	for _, l := range locs {
		c.locs[l.ID] = l
	}
	s.repo.ServiceRead(func(st *serviceState) {
		for _, f := range st.Filings {
			if f.OrgID == a.Org.ID {
				c.filings[f.ReturnID] = f
			}
		}
	})
	p := rdPack{ID: newID("rpk_"), OrgID: a.Org.ID, CreatedAt: s.now(), CreatedBy: a.User.ID}
	for i, it := range items {
		e, err := c.entry(i+1, it)
		if err != nil {
			return rdPack{}, nil, err
		}
		p.Entries = append(p.Entries, e)
	}
	idx, err := rdIndexCSV(p.Entries)
	if err != nil {
		return rdPack{}, nil, err
	}
	if err := c.add("INDEX.csv", idx); err != nil {
		return rdPack{}, nil, err
	}
	if err := c.add("INDEX.html", rdIndexHTML(org.Name, p.Entries, s.now())); err != nil {
		return rdPack{}, nil, err
	}
	if err := c.zw.Close(); err != nil {
		return rdPack{}, nil, fmt.Errorf("pack close: %w", err)
	}
	p.Files, p.Printed, p.SHA256, p.Size = c.files, c.printed, sha256Hex(buf.Bytes()), buf.Len()
	return p, buf.Bytes(), nil
}

// POST /returns/packs {return_ids, from, to}
func (s *Server) handleRDPackCreate(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	ids, e := rdPackInput(r)
	if e != nil {
		return e
	}
	from, to, e := rdRange(r, s.now())
	if e != nil {
		return e
	}
	items, e := s.rdItemsFor(a, ids, from, to)
	if e != nil {
		return e
	}
	select {
	case s.previewSem <- struct{}{}:
		defer func() { <-s.previewSem }()
	default:
		w.Header().Set("Retry-After", "5")
		return errf(http.StatusTooManyRequests, "renderer_busy", "the printer is busy; try again in a few seconds")
	}
	ctx, cancel := context.WithTimeout(r.Context(), 120*time.Second)
	defer cancel()
	p, zipData, err := s.rdBuildPack(ctx, a, items)
	if err != nil {
		return errf(http.StatusInternalServerError, "pack_failed", "the returns pack could not be built: %s", truncate(err.Error(), 200))
	}
	if err := s.rdStorePack(p, zipData); err != nil {
		return errf(http.StatusInternalServerError, "storage", "storage error")
	}
	writeJSON(w, http.StatusCreated, map[string]any{"pack": p, "download_url": apiPrefix + "/returns/packs/" + p.ID + "/download.zip",
		"note": "Check each [VERIFY] blank before filing. Records does not file returns."})
	return nil
}

func (s *Server) rdStorePack(p rdPack, data []byte) error {
	zp, err := s.rdPackPath(p.OrgID, p.ID, ".zip")
	if err != nil {
		return err
	}
	meta, err := json.Marshal(p)
	if err != nil {
		return fmt.Errorf("pack manifest: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(zp), 0o700); err != nil {
		return fmt.Errorf("pack dir: %w", err)
	}
	if err := writeFileAtomic(zp, data); err != nil {
		return fmt.Errorf("pack zip: %w", err)
	}
	return writeFileAtomic(strings.TrimSuffix(zp, ".zip")+".json", meta)
}

// GET /returns/packs/{id}/download.zip
func (s *Server) handleRDPackDownload(w http.ResponseWriter, r *http.Request, p params, a *authCtx) *apiError {
	mp, err := s.rdPackPath(a.Org.ID, p["id"], ".json")
	if err != nil {
		return errNotFoundAPI
	}
	raw, err := os.ReadFile(mp)
	if err != nil {
		return errNotFoundAPI
	}
	var pk rdPack
	if json.Unmarshal(raw, &pk) != nil || pk.OrgID != a.Org.ID {
		return errNotFoundAPI
	}
	data, err := os.ReadFile(strings.TrimSuffix(mp, ".json") + ".zip")
	if err != nil || sha256Hex(data) != pk.SHA256 {
		return errf(http.StatusInternalServerError, "integrity", "stored returns pack failed its integrity check")
	}
	w.Header().Set("Content-Type", "application/zip")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="returns-pack-%s.zip"`, pk.CreatedAt.Format("2006-01-02")))
	w.Header().Set("X-Content-SHA256", pk.SHA256)
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(data)
	return nil
}
