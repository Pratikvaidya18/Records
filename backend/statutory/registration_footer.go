package statutory

import (
	"strings"

	"interim-registers/workforce"
)

// Pratik, 10 Dec 2026: on the forms whose official format has no LIN (or
// S&E registration) slot, the LIN and, where the location has one, the S&E
// registration number are printed in the employer signatory footer. Only
// these forms are changed, and only these lines are added: a value that is
// not recorded prints nothing (no blank label).
var registrationFooterForms = map[string]bool{
	// Central Labour Code forms
	"karma-lc-central-code-ir-iii-register-for-certifide-standing-orders": true, // Form III, Certified Standing Orders
	"karma-lc-central-code-oshwc-xx-register-for-leave-with-wages":        true, // Form XX, Leave with Wages
	"karma-lc-central-code-wages-v-wage-slip":                             true, // Form V, Wage Slip
	// Karnataka Shops & Establishments
	"se-karnataka-employee-id-card-format":             true,
	"se-karnataka-form-f-register-of-leave-with-wages": true,
	"se-karnataka-form-h-leave-with-wages-book":        true,
	"se-karnataka-form-t-part-i-muster-roll":           true,
	"se-karnataka-form-t-part-ii-register-of-wages":    true,
	// Maharashtra Shops & Establishments
	"se-maharashtra-muster-roll-cum-wage-part-i":            true, // Form II
	"se-maharashtra-muster-roll-cum-wages-register-part-ii": true, // Form II
	"se-maharashtra-form-o-format-2023":                     true, // Form O, Leave Book
	"se-maharashtra-attendances-cum-wage-slip":              true,
	"se-maharashtra-employee-id-format-1":                   true,
}

const (
	linFooterLabel = "LIN: "
	seFooterLabel  = "S&E Reg. No.: "
)

// registrationLines returns the "LIN: ..." and "S&E Reg. No.: ..." lines to
// add for e, each only when the location holds the value and the form's own
// header or footer does not already show it. The S&E number is added on the
// Maharashtra forms of the list and on the Central forms when the location
// is in Maharashtra (and holds the number).
func registrationLines(e workforce.FormatEntry, loc workforce.Location) []string {
	if !registrationFooterForms[e.ID] {
		return nil
	}
	var out []string
	if lin := strings.TrimSpace(loc.Registrations["lin"]); lin != "" &&
		!headerBinds(e, "loc.registrations.lin") && !footerShows(e.FooterLines, linFooterLabel) {
		out = append(out, linFooterLabel+lin)
	}
	mh := strings.HasPrefix(e.ID, "se-maharashtra-") ||
		(e.State == "Central" && strings.EqualFold(strings.TrimSpace(loc.State), "Maharashtra"))
	if se := strings.TrimSpace(loc.Registrations["se"]); se != "" && mh &&
		!headerBinds(e, "loc.registrations.se") && !footerShows(e.FooterLines, seFooterLabel) {
		out = append(out, seFooterLabel+se)
	}
	return out
}

func footerShows(lines []string, label string) bool {
	for _, l := range lines {
		for _, part := range strings.Split(l, "\n") {
			if strings.HasPrefix(strings.TrimSpace(part), strings.TrimSpace(label)) {
				return true
			}
		}
	}
	return false
}

// signatureFooterIndex finds the footer line that is the employer's
// signature area: an employer signature line, or (Form XX) a note that
// carries the employer's signature ("Note: ... Signature of
// Employer/Register Keeper/Representative."). -1 when there is none.
func signatureFooterIndex(lines []string) int {
	for i, l := range lines {
		if employerSignatureLine(printedFooterLine(l)) {
			return i
		}
	}
	for i, l := range lines {
		t := strings.ToLower(l)
		if strings.Contains(t, "signature of employer") || strings.Contains(t, "signature of the employer") {
			return i
		}
	}
	return -1
}

// withRegistrationFooter appends the registration lines to the signatory
// footer. When the footer has a signature area the lines go under it (one
// "\n" per printed line, as the signatory block does); otherwise they form
// a footer of their own after the table. The official text is not altered.
func withRegistrationFooter(e workforce.FormatEntry, loc workforce.Location) []string {
	add := registrationLines(e, loc)
	if len(add) == 0 {
		return e.FooterLines
	}
	out := append([]string(nil), e.FooterLines...)
	if at := signatureFooterIndex(out); at >= 0 {
		out[at] = strings.TrimRight(out[at], " \n") + "\n" + strings.Join(add, "\n")
		return out
	}
	return append(out, strings.Join(add, "\n"))
}
