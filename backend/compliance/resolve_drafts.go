package compliance

import (
	"fmt"
	"regexp"
	"strings"

	"interim-registers/statutory"
	"interim-registers/workforce"
)

// State Labour Code sheets used before the state's rules are in force (owner
// instruction, 14 Dec 2026: "registers must follow each state's Labour Code
// rules even where those rules are still only drafts"). The sheets, their
// draft notification and how each was checked are listed in
// library/state_drafts.v1.json and carried on FormatEntry.StateDraft.
//
// A draft sheet replaces the Central Code sheet of the same register (same
// Code and register type: employee register, attendance/muster roll, wages,
// wage slip, women employees, leave with wages, accidents, standing orders).
// A Central sheet with no state counterpart among the checked sheets stays
// in use as the Central fallback. Once code_rules.final is in force for the
// state and Code, the final-rules path (D-015) applies as before.

// StateDraftBasis opens the reason of a row printed from a state's draft rules.
const StateDraftBasis = "As per draft rules"

// StatePendingBasis opens the reason of a row printed from final state rules
// that are not in force for the wage period yet.
const StatePendingBasis = "As per state rules not yet in force"

const draftInstruction = "state form used in place of the Central fallback (owner instruction, 14 Dec 2026)"

// printableFromData reports whether a sheet can print from Records data: a
// column or header field reads employee or wage data, or it is an
// establishment-level or hand-entry register. A sheet that is neither would
// be refused with NO_DATA_BINDINGS, so it never replaces a Central sheet.
func printableFromData(f workforce.FormatEntry) bool {
	if f.HandEntry || statutory.EstablishmentRegister(f) {
		return true
	}
	for _, c := range f.Columns {
		if statutory.WorkerDataBinding(c.Binding) {
			return true
		}
	}
	for _, h := range f.HeaderFields {
		if statutory.WorkerDataBinding(h.Binding) {
			return true
		}
	}
	return false
}

// draftCandidate: a preferred state sheet listed for use, printable.
func draftCandidate(f workforce.FormatEntry) bool {
	return f.StateDraft != nil && f.State != "Central" && f.StateDraft.Published != "" && f.HeadingsUnverified == "" &&
		(f.Preferred == nil || *f.Preferred) && printableFromData(f)
}

// draftSheet: a candidate whose draft was published on or before ref (the
// first day of the wage period).
func draftSheet(f workforce.FormatEntry, ref string) bool {
	return draftCandidate(f) && f.StateDraft.Published <= ref
}

func draftNote(f workforce.FormatEntry) string {
	d := f.StateDraft
	date, gaz := "", ""
	if d.Date != "" {
		date = " dated " + d.Date
	}
	if d.Gazette != "" {
		gaz = " (" + d.Gazette + ")"
	}
	if d.Status == "final_pending" {
		return fmt.Sprintf("%s: %s — final rules %s; draft %s%s%s; %s", StatePendingBasis, d.Rules, d.Final, d.Notification, date, gaz, draftInstruction)
	}
	return fmt.Sprintf("%s: %s — draft notification %s%s%s, not yet in force; %s", StateDraftBasis, d.Rules, d.Notification, date, gaz, draftInstruction)
}

var (
	regWagesRe    = regexp.MustCompile(`register (of|for) wages|wages, overtime`)
	regEmployeeRe = regexp.MustCompile(`employee ?register|register of (employees|workers)`)
)

// codeRegisterType names the register a Labour Code sheet is, so a state
// draft sheet replaces only the Central sheet of the same register.
func codeRegisterType(f workforce.FormatEntry) string {
	t := strings.ToLower(f.Title)
	switch {
	case f.Kind == "slip" || strings.Contains(t, "wage slip"):
		return "wage slip"
	case strings.Contains(t, "women"):
		return "women employees"
	case strings.Contains(t, "leave"):
		return "leave with wages"
	case strings.Contains(t, "accident"):
		return "accidents"
	case strings.Contains(t, "standing order"):
		return "standing orders"
	case strings.Contains(t, "attendance") || strings.Contains(t, "muster"):
		return "attendance / muster roll"
	case regWagesRe.MatchString(t):
		return "wages"
	case regEmployeeRe.MatchString(t):
		return "employee register"
	}
	return ""
}

// draftPublished maps state/Code to the earliest publication date among its
// usable draft sheets.
func draftPublished(all []workforce.FormatEntry) map[[2]string]string {
	m := map[[2]string]string{}
	for _, f := range all {
		if f.Regime != RegimeLabourCode || !codeActs[f.ActCode] || !draftCandidate(f) {
			continue
		}
		k := [2]string{f.State, f.ActCode}
		if p, ok := m[k]; !ok || f.StateDraft.Published < p {
			m[k] = f.StateDraft.Published
		}
	}
	return m
}

// draftTypeMatch: the sheet fits a location of the known types (Code acts
// are shared: an empty list applies to every type).
func draftTypeMatch(f workforce.FormatEntry, known []string) bool {
	if len(f.EstTypes) == 0 {
		return true
	}
	for _, t := range known {
		if contains(f.EstTypes, t) {
			return true
		}
	}
	return false
}
