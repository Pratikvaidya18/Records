package compliance

import (
	"fmt"
	"regexp"
	"sort"
	"strings"

	"interim-registers/workforce"
)

var knownEstTypes = map[string]bool{"shop": true, "commercial": true, "factory": true, "contractor_site": true, "bocw_site": true}

var labourInspectionActs = map[string]bool{
	"clra": true, "se": true, "factories": true, "bocw": true, "mw": true, "pow": true,
	"er": true, "mb": true, "code_wages": true, "code_oshwc": true,
}

func contains(xs []string, s string) bool {
	for _, x := range xs {
		if x == s {
			return true
		}
	}
	return false
}

var (
	wageRegisterRe     = regexp.MustCompile(`register of wages|wages? register|wage sheet|muster[- ]?roll[- ]?cum|wages? book|employment and remuneration|form t part ii`)
	notWageRegisterRe  = regexp.MustCompile(`leave|overtime|over time|fine|advance|deduction|damage|slip|card`)
	employeeRegisterRe = regexp.MustCompile(`register of (workmen|employees|employment|adult workers|building workers|contract labour)|list of employees|employee register`)
	musterRollRe       = regexp.MustCompile(`muster[- ]?roll|attendance`)
)

func formatText(f workforce.FormatEntry) string {
	return strings.ToLower(f.Title + " " + f.FormCode + " " + strings.Join(f.TitleLines, " "))
}

// isWageRegister matches registers of wages (including muster-roll-cum-wage
// registers), not the other Payment of Wages registers (fines, advances,
// deductions, overtime) or leave-with-wages registers.
func isWageRegister(f workforce.FormatEntry) bool {
	if f.Kind != "register" {
		return false
	}
	t := strings.ToLower(f.Title + " " + f.FormCode)
	return wageRegisterRe.MatchString(t) && !notWageRegisterRe.MatchString(t)
}

func isEmployeeRegister(f workforce.FormatEntry) bool {
	return f.Kind == "register" && employeeRegisterRe.MatchString(strings.ToLower(f.Title+" "+f.FormCode))
}

func isMusterRoll(f workforce.FormatEntry) bool {
	t := strings.ToLower(f.Title + " " + f.FormCode)
	return f.Kind == "register" && musterRollRe.MatchString(t) && !notWageRegisterRe.MatchString(t)
}

func isAccidentBook(f workforce.FormatEntry) bool {
	t := strings.ToLower(f.Title + " " + f.FormCode)
	return strings.Contains(t, "accident")
}

// matchesInspection applies the inspection presets.
func matchesInspection(f workforce.FormatEntry, insp string) bool {
	switch insp {
	case "":
		return true
	case "labour":
		return labourInspectionActs[f.ActCode]
	case "pf":
		// PF inspection: wage registers, employee registers and PF statements.
		return contains(f.Inspections, "pf") || f.ActCode == "pf" || isWageRegister(f) || isEmployeeRegister(f)
	case "esi":
		// ESI inspection: wages, attendance, employee registers, accident book.
		return contains(f.Inspections, "esi") || f.ActCode == "esi" || isWageRegister(f) || isMusterRoll(f) || isEmployeeRegister(f) || isAccidentBook(f)
	case "pt":
		return contains(f.Inspections, "pt") || f.ActCode == "pt"
	case "lwf":
		return contains(f.Inspections, "lwf") || f.ActCode == "lwf"
	case "factory":
		return contains(f.Inspections, "factory") || f.ActCode == "factories"
	case "bocw":
		return contains(f.Inspections, "bocw") || f.ActCode == "bocw"
	default:
		return contains(f.Inspections, insp)
	}
}

func regimeMatches(entryRegime, periodRegime string) bool {
	if entryRegime == "" || entryRegime == "any" || periodRegime == RegimeTransition {
		return true
	}
	return entryRegime == periodRegime
}

func periodsBetween(from, to string) []string {
	if !periodRe.MatchString(from) || !periodRe.MatchString(to) || to < from {
		return nil
	}
	var out []string
	for p := from; p <= to && len(out) < 600; p = nextPeriod(p) {
		out = append(out, p)
	}
	return out
}

// Resolve lists the formats applicable to each selected location and wage
// period. When a period is under the Labour Codes but the library has only
// pre-code formats for a state/act, it returns format_not_supplied rather
// than silently using the old format (and symmetrically for pre-code periods).
func (e *Engine) Resolve(lib workforce.Library, locs []workforce.Location, req workforce.BundleRequest) []workforce.Applicability {
	out := []workforce.Applicability{}
	periods := periodsBetween(req.PeriodFrom, req.PeriodTo)
	if len(periods) == 0 || lib == nil {
		return out
	}
	var entries []workforce.FormatEntry
	all := lib.All()
	sort.SliceStable(all, func(a, b int) bool { return all[a].ID < all[b].ID })
	for _, f := range all {
		if len(req.FormatIDs) > 0 && !contains(req.FormatIDs, f.ID) {
			continue
		}
		if len(req.ActCodes) > 0 && !contains(req.ActCodes, f.ActCode) {
			continue
		}
		if !matchesInspection(f, req.Inspection) {
			continue
		}
		entries = append(entries, f)
	}
	for _, loc := range locs {
		if len(req.LocationIDs) > 0 && !contains(req.LocationIDs, loc.ID) {
			continue
		}
		if len(req.Zones) > 0 && !contains(req.Zones, loc.Zone) {
			continue
		}
		var known, unknown []string
		for _, t := range loc.EstablishmentTypes {
			if knownEstTypes[t] {
				known = append(known, t)
			} else {
				unknown = append(unknown, t)
			}
		}
		for _, per := range periods {
			regime := e.Regime(per)
			fregime, fnote := e.formatRegime(loc.State, per, regime)
			first, last, _, _ := periodBounds(per)
			type gk struct{ state, act string }
			has := map[gk]map[string]bool{} // group → regimes present among type-matching entries
			var order []gk
			var items []workforce.Applicability
			for _, f := range entries {
				if f.State != loc.State && f.State != "Central" {
					continue
				}
				if f.ValidTo != "" && f.ValidTo < first || f.ValidFrom != "" && f.ValidFrom > last {
					continue
				}
				a := workforce.Applicability{FormatID: f.ID, LocationID: loc.ID, Period: per}
				switch {
				case len(known) == 0:
					a.State = "insufficient_evidence"
					if len(unknown) > 0 {
						a.Reason = "Location establishment type not recognised: " + strings.Join(unknown, ", ")
					} else {
						a.Reason = "Location establishment type not supplied"
					}
					if regimeMatches(f.Regime, fregime) {
						items = append(items, a)
					}
					continue
				case len(f.EstTypes) == 0:
					a.State = "insufficient_evidence"
					a.Reason = "Format does not declare establishment types"
					if regimeMatches(f.Regime, fregime) {
						items = append(items, a)
					}
					continue
				}
				inter := false
				for _, t := range known {
					if contains(f.EstTypes, t) {
						inter = true
					}
				}
				if !inter {
					if len(req.FormatIDs) > 0 {
						a.State = "not_applicable"
						a.Reason = fmt.Sprintf("Format applies to %s; location is %s", strings.Join(f.EstTypes, "/"), strings.Join(known, "/"))
						items = append(items, a)
					}
					continue
				}
				g := gk{f.State, f.ActCode}
				if has[g] == nil {
					has[g] = map[string]bool{}
					order = append(order, g)
				}
				has[g][f.Regime] = true
				if !regimeMatches(f.Regime, fregime) {
					continue
				}
				a.State = "applicable"
				a.Reason = fmt.Sprintf("%s/%s %s; establishment %s; regime %s", f.State, f.ActCode, f.FormCode, strings.Join(known, "/"), regime)
				if regime == RegimeTransition {
					a.Reason += fmt.Sprintf(" — transition month: wage period contains %s; split the period (format regime %s)", e.commencement, f.Regime)
				}
				if fnote != "" {
					a.Reason += "; " + fnote
				}
				if len(unknown) > 0 {
					a.Reason += "; unrecognised establishment type(s) ignored: " + strings.Join(unknown, ", ")
				}
				items = append(items, a)
			}
			for _, g := range order {
				rs := has[g]
				if rs[""] || rs["any"] {
					continue
				}
				want := ""
				switch {
				case fregime == RegimeLabourCode && !rs[RegimeLabourCode] && rs[RegimePreCode]:
					want = "Labour Code"
				case fregime == RegimePreCode && !rs[RegimePreCode] && rs[RegimeLabourCode] && !strings.HasPrefix(g.act, "code_"):
					// A Labour Code act has no pre-code edition, so nothing is missing.
					want = "Pre-code"
				}
				if want != "" {
					items = append(items, workforce.Applicability{
						FormatID: "format_not_supplied:" + g.act + ":" + g.state, LocationID: loc.ID, Period: per,
						State:  "format_not_supplied",
						Reason: fmt.Sprintf("%s format for %s/%s not in library", want, g.state, g.act),
					})
				}
			}
			out = append(out, items...)
		}
	}
	return out
}

// formatRegime decides which register formats apply. It is separate from the
// substantive regime: the Labour Codes govern calculations from commencement,
// but the Ministry of Labour FAQ (docs/research/LABOUR_CODES_STATUS.md §4–5)
// says existing rules and forms continue, to the extent consistent with the
// Codes, until the state notifies its final Code rules. So a state keeps its
// pre-code formats until a "code_rules.final" parameter for that state is in
// force. A transition month keeps both, as before.
func (e *Engine) formatRegime(state, period, regime string) (string, string) {
	if regime != RegimeLabourCode {
		return regime, ""
	}
	first, _, _, _ := periodBounds(period)
	if p, ok := e.reg.Lookup("code_rules.final", state, "", first); ok && p.Value != "" && p.Value <= first {
		return RegimeLabourCode, ""
	}
	return RegimePreCode, "Pre-code state format used: " + state + " final Labour Code rules not recorded as notified (existing rules continue to the extent consistent with the Codes); calculations follow the Labour Codes"
}
