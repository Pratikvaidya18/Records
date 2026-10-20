// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package statutory

// Print profiles for physical registers. Many inspectors expect a bound,
// page-numbered book: every page carries a serial number within the register,
// the first page certifies how many pages the book contains and who opened it,
// the inner margin leaves room for binding, and unused pages stay in the book
// as blank ruled pages so the certified page count still holds. A profile is
// chosen per organisation (settings key print.register_profile) and passed to
// Render with WithPrintProfile. The zero profile ("standard") changes nothing.

import (
	"context"
	"fmt"
	"math"
	"regexp"
	"strings"

	"interim-registers/render"
)

// PrintProfile describes how a register is laid out for printing.
type PrintProfile struct {
	ID    string `json:"id"`
	Label string `json:"label"`
	Blurb string `json:"blurb"`
	// BindingMarginMM is added to the left (inner) margin of every page.
	BindingMarginMM float64 `json:"binding_margin_mm"`
	// PageSize: "" (the renderer's choice), "A3" (A3 landscape) or "Legal"
	// (legal portrait when the columns fit, else legal landscape, else A3).
	PageSize string `json:"page_size"`
	// OpeningCertificate adds a first page certifying the page count.
	OpeningCertificate bool `json:"opening_certificate"`
	// PageSerials prints "Page n of register <form>, <year>, Sheet No. …" on every page.
	PageSerials bool `json:"page_serials"`
	// MinPages pads the register with blank ruled pages to this many pages
	// (including the certificate); 0 = no padding.
	MinPages int `json:"min_pages"`
	// Numbering: "" or "document" (pages 1..N in each printed register) or
	// "volume" (pages run on across the months of a year in one bound volume;
	// the caller passes the volume number and this register's first page).
	Numbering string `json:"numbering,omitempty"`
	// VolumePages is the certified size of one bound volume in volume numbering.
	VolumePages int `json:"volume_pages,omitempty"`
	// Filled by the caller for each register.
	OpenedBy  string `json:"-"`
	OpenedOn  string `json:"-"` // e.g. "20 Oct 2026"; default the preparation date
	Volume    int    `json:"-"` // volume numbering: volume number (1, 2, ...)
	StartPage int    `json:"-"` // volume numbering: register page number of this document's first page
}

// VolumeMode reports whether pages run on across the registers of a volume.
func (p PrintProfile) VolumeMode() bool { return p.Numbering == "volume" }

// PrintProfiles are the profiles an organisation may choose.
var PrintProfiles = []PrintProfile{
	{ID: "standard", Label: "Standard (loose sheets)", Blurb: "Page numbers per document, standard margins; nothing added."},
	{ID: "bound_register", Label: "Bound register", Blurb: "Opening certificate, page serials on every page, 18 mm binding margin.",
		BindingMarginMM: 18, OpeningCertificate: true, PageSerials: true},
	{ID: "bound_register_fixed", Label: "Bound register, fixed book of 24 pages", Blurb: "As bound register, padded with blank ruled pages to 24 pages so the certified page count holds.",
		BindingMarginMM: 18, OpeningCertificate: true, PageSerials: true, MinPages: 24},
	{ID: "bound_register_a3", Label: "Bound register on A3", Blurb: "Bound register printed on A3 landscape for wide formats (muster rolls, wage registers).",
		BindingMarginMM: 18, OpeningCertificate: true, PageSerials: true, PageSize: "A3"},
	{ID: "bound_register_legal", Label: "Bound register on legal size", Blurb: "Bound register printed on legal paper (8.5 x 14 in).",
		BindingMarginMM: 18, OpeningCertificate: true, PageSerials: true, PageSize: "Legal"},
	{ID: "bound_register_volume", Label: "Bound register, pages numbered through the year", Blurb: "One bound volume per register, location and year: pages run on from month to month, the opening certificate is the first page of each volume, and a volume closes at 200 pages.",
		BindingMarginMM: 18, OpeningCertificate: true, PageSerials: true, Numbering: "volume", VolumePages: 200},
}

// PrintProfileByID returns a profile; unknown ids give ok=false.
func PrintProfileByID(id string) (PrintProfile, bool) {
	for _, p := range PrintProfiles {
		if p.ID == id {
			return p, true
		}
	}
	return PrintProfile{}, false
}

func (p PrintProfile) active() bool {
	return p.BindingMarginMM > 0 || p.PageSize != "" || p.OpeningCertificate || p.PageSerials || p.MinPages > 0
}

type printProfileKey struct{}

// WithPrintProfile returns a context that makes Render use p.
func WithPrintProfile(ctx context.Context, p PrintProfile) context.Context {
	return context.WithValue(ctx, printProfileKey{}, p)
}

func printProfileFrom(ctx context.Context) PrintProfile {
	if ctx == nil {
		return PrintProfile{}
	}
	p, _ := ctx.Value(printProfileKey{}).(PrintProfile)
	return p
}

// sizes is the page-size escalation order under the profile, or nil to use
// the renderer's own rule.
func (p PrintProfile) sizes(ncols int, orientation string) []render.PageSize {
	switch p.PageSize {
	case "A3":
		return []render.PageSize{render.A3Landscape}
	case "Legal":
		if ncols <= 8 && orientation != "landscape" {
			return []render.PageSize{render.LegalPortrait, render.LegalLandscape, render.A3Landscape}
		}
		return []render.PageSize{render.LegalLandscape, render.A3Landscape}
	}
	return nil
}

// apply widens the inner margin for binding and leaves room for the serial line.
func (p PrintProfile) apply(pc *pageClass) {
	pc.ML += p.BindingMarginMM * ptPerMM
	if p.PageSerials {
		pc.MT = math.Max(pc.MT, 26)
	}
}

var profileFormNoRe = regexp.MustCompile(`(?i)^\s*form\s+`)

// profilePlan is the page plan the profile adds around the data pages.
type profilePlan struct {
	Front, Blank, Total int
	// Offset is the number of data pages printed before this part of a
	// register split across pages (panels.go); Cont marks a later part, which
	// has no opening certificate of its own.
	Offset int
	Cont   bool
	// Start is the register page number of the document's first page (1
	// unless a volume runs on); Volume and VolumeSize apply to volume numbering.
	Start, Volume, VolumeSize int
	Year                      string
	FormNo                    string
	Title                     string
}

func planProfile(m *docModel, dataPages int, period string) profilePlan {
	p := m.Profile
	pp := profilePlan{Total: dataPages, Start: 1, Year: strings.SplitN(period, "-", 2)[0]}
	if !p.active() {
		return pp
	}
	pp.FormNo = strings.TrimSpace(profileFormNoRe.ReplaceAllString(m.Entry.FormCode, ""))
	pp.Title = joinNonEmpty(" ", m.Entry.FormCode, m.Entry.Title)
	if p.VolumeMode() {
		// The certificate opens the volume only; no blank padding, since the
		// next month's register continues on the next page.
		pp.Start, pp.Volume = max(1, p.StartPage), max(1, p.Volume)
		if p.OpeningCertificate && pp.Start == 1 {
			pp.Front = 1
		}
		pp.Total = pp.Front + dataPages
		pp.VolumeSize = max(p.VolumePages, pp.Start-1+pp.Total)
		return pp
	}
	if p.OpeningCertificate {
		pp.Front = 1
	}
	if p.MinPages > 0 && !(m.Mode == modeForm) {
		pp.Blank = max(0, p.MinPages-pp.Front-dataPages)
	}
	pp.Total = pp.Front + dataPages + pp.Blank
	pp.FormNo = strings.TrimSpace(profileFormNoRe.ReplaceAllString(m.Entry.FormCode, ""))
	pp.Title = joinNonEmpty(" ", m.Entry.FormCode, m.Entry.Title)
	return pp
}

// page is the register page number of the document's n-th page.
func (pp profilePlan) page(n int) int { return max(pp.Start, 1) - 1 + n }

// footerTotal is the "of N" figure: the document's pages, or the volume's
// certified size in volume numbering.
func (pp profilePlan) footerTotal() int {
	if pp.Volume > 0 {
		return pp.VolumeSize
	}
	return pp.Total
}

// sheetNo is the printed sheet number of register page n, e.g.
// "XIII/2026/0012" (volume numbering: "XIII/2026/V1/0012").
func (pp profilePlan) sheetNo(n int) string {
	f := strings.Map(func(r rune) rune {
		if r == ' ' || r == '/' {
			return '-'
		}
		return r
	}, pp.FormNo)
	if f == "" {
		f = "REG"
	}
	if pp.Volume > 0 {
		return fmt.Sprintf("%s/%s/V%d/%04d", f, pp.Year, pp.Volume, n)
	}
	return fmt.Sprintf("%s/%s/%04d", f, pp.Year, n)
}

// serialLine is the running header of the document's n-th page.
func (pp profilePlan) serialLine(m *docModel, n int) string {
	p, vol := pp.page(n), ""
	if pp.Volume > 0 {
		vol = fmt.Sprintf(" volume %d,", pp.Volume)
	}
	s := fmt.Sprintf("Page %d of register %s, %s,%s Sheet No. %s", p, nonEmpty(m.Entry.FormCode, "register"), pp.Year, vol, pp.sheetNo(p))
	switch {
	case n < pp.Total:
		s += fmt.Sprintf(" · continued on page %d", p+1)
	case pp.Volume > 0:
		s += " · next month continues on page " + fmt.Sprint(p+1)
	}
	return s
}

// certificateLines is the opening certificate text.
func (pp profilePlan) certificateLines(m *docModel, req renderFacts) []string {
	by := strings.TrimSpace(m.Profile.OpenedBy)
	if by == "" {
		by = "the employer's authorised signatory"
	}
	on := nonEmpty(m.Profile.OpenedOn, req.preparedOn)
	lines := []string{
		"Register: " + pp.Title,
		"Establishment: " + joinNonEmpty(", ", req.location, req.address),
		"Employer: " + req.org,
		"Period: " + m.PeriodTxt,
		fmt.Sprintf("This register contains %d pages, serially numbered 1 to %d, Sheet Nos. %s to %s, including this certificate.", pp.Total, pp.Total, pp.sheetNo(1), pp.sheetNo(pp.Total)),
	}
	if pp.Volume > 0 {
		lines[3] = "Period: " + pp.Year + ", from " + m.PeriodTxt
		lines[4] = fmt.Sprintf("This is volume %d of this register for %s. It contains %d pages, serially numbered 1 to %d, Sheet Nos. %s to %s, including this certificate; each month's entries continue on the next page.",
			pp.Volume, pp.Year, pp.VolumeSize, pp.VolumeSize, pp.sheetNo(1), pp.sheetNo(pp.VolumeSize))
	}
	if pp.Blank > 0 {
		lines = append(lines, fmt.Sprintf("Pages %d to %d are blank ruled pages kept in the book for later entries.", pp.Total-pp.Blank+1, pp.Total))
	}
	lines = append(lines, fmt.Sprintf("Opened on %s by %s.", on, by))
	return lines
}

// renderFacts are the request values the certificate prints.
type renderFacts struct {
	location, address, org, preparedOn string
}
