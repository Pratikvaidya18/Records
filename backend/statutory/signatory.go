package statutory

import (
	"strings"

	"interim-registers/workforce"
)

// Team gaps item 8 (9 Dec 2026, decision D7): under the employer's signature
// line the register prints the company signatory's name and designation, the
// place (the location's city) and a blank date to write by hand, plus the
// establishment and LIN when the form's header does not already show them.
// A blank signatory prints blank lines: no placeholder, no guessed name.

// signatureDateBlank is left for handwriting: a generation date could be
// read as a signing date.
const signatureDateBlank = "______________"

// maxSignatureFooterLines bounds the footers that get a signatory block.
const maxSignatureFooterLines = 8

// employerSignatureLine reports whether a footer line is the employer's (or
// its authorised representative's) signature box, not a contractor's,
// worker's or a note.
func employerSignatureLine(l string) bool {
	t := strings.ToLower(strings.TrimSpace(l))
	if t == "" || strings.HasPrefix(t, "note") {
		return false
	}
	if !strings.Contains(t, "signature") && !strings.Contains(t, "signatory") {
		return false
	}
	for _, not := range []string{"contractor", "employee", "worker", "thumb", "inspector"} {
		if strings.Contains(t, not) {
			return false
		}
	}
	if t == "signature" || t == "authorised signatory" {
		return true
	}
	for _, who := range []string{"employer", "authorised", "authorized", "authority", "occupier", "manager"} {
		if strings.Contains(t, who) {
			return true
		}
	}
	return false
}

func headerBinds(e workforce.FormatEntry, binding string) bool {
	for _, h := range e.HeaderFields {
		if h.Binding == binding {
			return true
		}
	}
	return false
}

func footerHas(lines []string, word string) bool {
	for _, l := range lines {
		if strings.HasPrefix(strings.ToLower(strings.TrimSpace(l)), word) {
			return true
		}
	}
	return false
}

// withSignatoryBlock returns the footer lines with the signatory block
// appended (one "\n" per printed line) to the first employer signature
// line. Without such a line, or without a signatory, the lines are returned
// unchanged.
func withSignatoryBlock(e workforce.FormatEntry, org workforce.Org, loc workforce.Location, sig *workforce.Signatory) []string {
	// A footer of many lines is a printed grid (column captions kept as
	// footer text in some leave formats), not a signature area.
	if sig == nil || len(e.FooterLines) > maxSignatureFooterLines {
		return e.FooterLines
	}
	at := -1
	for i, l := range e.FooterLines {
		if employerSignatureLine(l) {
			at = i
			break
		}
	}
	if at < 0 {
		return e.FooterLines
	}
	block := []string{strings.TrimSpace(e.FooterLines[at]),
		"Name: " + strings.TrimSpace(sig.Name),
		"Designation: " + strings.TrimSpace(sig.Designation)}
	if !footerHas(e.FooterLines, "place") {
		block = append(block, "Place: "+strings.TrimSpace(loc.City))
	}
	if !footerHas(e.FooterLines, "date") {
		block = append(block, "Date: "+signatureDateBlank)
	}
	if !headerBinds(e, "loc.establishment") && !headerBinds(e, "loc.establishment_address") && !headerBinds(e, "loc.name_address") {
		block = append(block, "Establishment: "+establishmentName(org.Name, loc.Name))
	}
	if !headerBinds(e, "loc.registrations.lin") {
		block = append(block, "LIN: "+strings.TrimSpace(loc.Registrations["lin"]))
	}
	for i := range block {
		block[i] = strings.TrimRight(block[i], " ")
	}
	out := append([]string(nil), e.FooterLines...)
	out[at] = strings.Join(block, "\n")
	return out
}

// HasEmployerSignatureLine reports whether a format's footer gets the
// signatory block (used by the pre-print checklist in platform).
func HasEmployerSignatureLine(lines []string) bool {
	if len(lines) > maxSignatureFooterLines {
		return false
	}
	for _, l := range lines {
		if employerSignatureLine(printedFooterLine(l)) {
			return true
		}
	}
	return false
}
