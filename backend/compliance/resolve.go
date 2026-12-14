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
	"er": true, "mb": true, "ismw": true, "bonus": true, "eoc": true, "code_wages": true, "code_oshwc": true, "code_ss": true, "code_ir": true,
}

// typeSpecificActs apply only when the location's type is the one the Act is
// defined for. An empty EstTypes list does not attach them to every location.
// Every other act (pf, esi, pt, lwf, bonus, mw, pow, pg, mb, er, the Codes,
// posh, and anything not listed here) is shared.
var typeSpecificActs = map[string]bool{
	"factories": true, "se": true, "clra": true, "bocw": true, "ismw": true,
	"plantation": true, "mines": true, "mtw": true, "bcw": true,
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

// Labour Code acts, and the Code that replaced each old-law act (used to
// report a missing Labour Code format for a location that had old-law
// registers).
var (
	codeActs     = map[string]bool{"code_wages": true, "code_ss": true, "code_ir": true, "code_oshwc": true}
	successorOf  = map[string]string{"clra": "code_oshwc", "factories": "code_oshwc", "bocw": "code_oshwc", "ismw": "code_oshwc", "mw": "code_wages", "pow": "code_wages", "er": "code_wages", "bonus": "code_wages", "mb": "code_ss", "esi": "code_ss", "pf": "code_ss", "pg": "code_ss", "ec": "code_ss", "iesoa": "code_ir"}
	allStateActs = map[string]bool{"bonus": true} // pre-code Central rules applied in every state (pack note: Payment of Bonus Rules 1975)
	// continuingActs are state Acts the Labour Codes do not repeal, so their
	// formats stay in use after 21-11-2025 (the owner's Returns pack files them
	// under "Continuing_Acts").
	continuingActs = map[string]bool{"se": true, "pt": true, "lwf": true}
)

// FallbackReason is stated on every applicability row that uses a Central
// Labour Code format for a state (decision D-015).
const FallbackReason = "Central fallback — interim practice per owner guide"

// StateDraftReference opens the reason of a state DRAFT sheet printed on
// request (BundleRequest.IncludeStateDrafts with the format named).
const StateDraftReference = "State DRAFT reference copy"

const ownerGuide = "owner guide (Karma Registers Pack v1.0 README §3): \"Where a state has not finalised its Code rules, use the Central Code format as interim practice\""

// codeBasis is how a Labour Code act is served for one state and wage period.
type codeBasis struct {
	stateFinal bool   // the state's own Code formats apply
	draft      bool   // the state's draft (or not-yet-in-force) sheets replace the Central sheet of the same register (resolve_drafts.go)
	detail     string // reason text
}

// basisFor decides the Labour Code format basis for state/act on the wage
// period starting at first: the state's formats once its final Code rules are
// in force on or before the first day of the period (code_rules.final for the
// state, category = act, or category "" for all Codes), else the Central Code
// format as interim practice. Resolve then lets the state's draft sheets
// (resolve_drafts.go) replace the Central sheet of the same register.
func (e *Engine) basisFor(state, act, first string, rulesStatus map[[2]string]string) codeBasis {
	p, ok := e.reg.Lookup("code_rules.final", state, act, "9999-12-31")
	if !ok {
		p, ok = e.reg.Lookup("code_rules.final", state, "", "9999-12-31")
	}
	if ok && p.Value != "" && p.Value <= first {
		return codeBasis{stateFinal: true, detail: fmt.Sprintf("State final: %s %s final rules in force from %s (%s)", state, act, p.Value, p.Provenance.Status)}
	}
	var why string
	rs := rulesStatus[[2]string{state, act}]
	switch {
	case ok && p.Value != "":
		why = fmt.Sprintf("%s %s final rules in force only from %s, after the start of this wage period", state, act, p.Value)
	case strings.HasPrefix(rs, "final") && strings.Contains(rs, "not-yet-in-force"):
		why = fmt.Sprintf("%s %s rules status %q: final rules not yet in force", state, act, rs)
	case strings.HasPrefix(rs, "final"):
		why = fmt.Sprintf("%s %s rules status %q but no in-force date recorded: not treated as in force", state, act, rs)
	case rs != "":
		why = fmt.Sprintf("%s %s rules status %q: state draft not used", state, act, rs)
	default:
		why = fmt.Sprintf("no final %s rules recorded for %s", act, state)
	}
	return codeBasis{detail: FallbackReason + ": " + why + "; Central Code format used per " + ownerGuide}
}

// Resolve lists the formats applicable to each selected location and wage
// period (decision D-015, owner instruction):
//
//   - months ending on/before the day before the Labour Codes commencement
//     (20-11-2025) use old-law (pre_code) formats;
//   - later months use Labour Code formats: a state's own Code formats once its
//     final Code rules are in force (code_rules.final), otherwise the Central
//     Code format as interim practice, with FallbackReason on the row. Before
//     that, a state sheet checked against the state's draft (or not yet in
//     force) rules (library/state_drafts.v1.json) replaces the Central sheet
//     of the same register, "as per draft rules" (resolve_drafts.go); other
//     state draft formats are listed as not_applicable;
//   - the transition month (2025-11) offers both sets, flagged, as before.
//
// When an old-law act has no Labour Code format for the location after the
// Codes it returns format_not_supplied for the Code that replaced it, never a
// silent old-law substitute.
func (e *Engine) Resolve(lib workforce.Library, locs []workforce.Location, req workforce.BundleRequest) []workforce.Applicability {
	out := []workforce.Applicability{}
	periods := periodsBetween(req.PeriodFrom, req.PeriodTo)
	if len(periods) == 0 || lib == nil {
		return out
	}
	var entries []workforce.FormatEntry
	all := lib.All()
	sort.SliceStable(all, func(a, b int) bool { return all[a].ID < all[b].ID })
	rulesStatus := map[[2]string]string{}
	// stateHas: the state/act has Labour Code formats taken from its final
	// rules. A sheet from draft or unconfirmed rules never replaces the
	// Central set, even once the state's final rules are in force.
	stateHas := map[[2]string]bool{}
	for _, f := range all {
		if f.Regime == RegimeLabourCode && f.State != "Central" {
			k := [2]string{f.State, f.ActCode}
			if strings.HasPrefix(f.RulesStatus, "final") {
				stateHas[k] = true
			}
			if f.RulesStatus != "" && (rulesStatus[k] == "" || strings.HasPrefix(f.RulesStatus, "final")) {
				rulesStatus[k] = f.RulesStatus
			}
		}
	}
	published := draftPublished(all) // state draft sheets (resolve_drafts.go)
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
		if f.Preferred != nil && !*f.Preferred && len(req.FormatIDs) == 0 {
			continue // same register is in the library from a preferred source
		}
		entries = append(entries, f)
	}
	explicit := len(req.FormatIDs) > 0
	actOf := scopeActIndex(entries) // for scopeGaps (resolve_scope.go)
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
			first, last, _, _ := periodBounds(per)
			ref := first
			if regime == RegimeTransition {
				ref = e.commencement
			}
			bases := map[string]codeBasis{}
			basis := func(act string) codeBasis {
				b, ok := bases[act]
				if !ok {
					b = e.basisFor(loc.State, act, ref, rulesStatus)
					if from, ok := published[[2]string{loc.State, act}]; ok && !b.stateFinal {
						if from <= ref {
							b = codeBasis{draft: true, detail: fmt.Sprintf("State draft: %s %s sheets checked against the state's rules (published %s) replace the Central sheet of the same register (%s)", loc.State, act, from, strings.TrimPrefix(b.detail, FallbackReason+": "))}
						} else {
							b.detail += fmt.Sprintf("; the %s %s draft rules were published only on %s, after the start of this wage period", loc.State, act, from)
						}
					}
					b = scopeCentralBasis(loc, act, b) // appropriate government (resolve_scope.go)
					if b.stateFinal && !stateHas[[2]string{loc.State, act}] {
						b = codeBasis{detail: FallbackReason + ": " + strings.TrimPrefix(b.detail, "State final: ") + " but no state format in the library; Central Code format used per " + ownerGuide}
					}
					bases[act] = b
				}
				return b
			}
			// served: Code → register type → state form code of the draft
			// sheets used here, so the Central sheet of that register steps aside.
			served := map[string]map[string]string{}
			for _, f := range entries {
				if f.State != loc.State || f.Regime != RegimeLabourCode || !codeActs[f.ActCode] || !draftSheet(f, ref) || !draftTypeMatch(f, known) || !regimeMatches(f.Regime, regime) {
					continue
				}
				if f.ValidTo != "" && f.ValidTo < first || f.ValidFrom != "" && f.ValidFrom > last {
					continue
				}
				if skip, _ := scopeSphereSkip(loc, f); skip || !basis(f.ActCode).draft {
					continue
				}
				if t := codeRegisterType(f); t != "" {
					if served[f.ActCode] == nil {
						served[f.ActCode] = map[string]string{}
					}
					served[f.ActCode][t] = f.FormCode
				}
			}
			type gk struct{ state, act string }
			has := map[gk]map[string]bool{} // group → regimes present among type-matching entries
			var order []gk
			codeServed := map[string]bool{}
			var items []workforce.Applicability
			for _, f := range entries {
				if f.State != loc.State && f.State != "Central" {
					continue
				}
				if skip, why := scopeSphereSkip(loc, f); skip { // appropriate government (resolve_scope.go)
					if explicit {
						items = append(items, workforce.Applicability{FormatID: f.ID, LocationID: loc.ID, Period: per, State: "not_applicable", Reason: why})
					}
					continue
				}
				// A Central old-law format applies to central-sphere establishments
				// (not modelled), except Acts whose central rules apply in every state.
				if f.State == "Central" && f.Regime == RegimePreCode && !allStateActs[f.ActCode] && !scopeCentralSphere(loc, f.ActCode) {
					if explicit {
						items = append(items, workforce.Applicability{FormatID: f.ID, LocationID: loc.ID, Period: per, State: "not_applicable",
							Reason: "Central-sphere old-law format; " + loc.State + " establishments use the state rules"})
					}
					continue
				}
				if f.ValidTo != "" && f.ValidTo < first || f.ValidFrom != "" && f.ValidFrom > last {
					continue
				}
				a := workforce.Applicability{FormatID: f.ID, LocationID: loc.ID, Period: per}
				// Which Labour Code basis governs this entry, if any.
				var note string
				use := regimeMatches(f.Regime, regime)
				if !use && f.Regime == RegimePreCode && regime == RegimeLabourCode && continuingActs[f.ActCode] {
					use, note = true, "Continuing state Act: not repealed by the Labour Codes, format stays in use after 20-11-2025"
					if strings.Contains(formatText(f), "in lieu of") {
						note += " (combined register that also stood in for repealed central forms: confirm with your compliance reviewer)"
					}
				}
				if use && f.Regime == RegimeLabourCode && codeActs[f.ActCode] {
					b := basis(f.ActCode)
					switch {
					case f.State == "Central" && b.stateFinal:
						use, note = false, fmt.Sprintf("Central format not used: %s", b.detail)
					case f.State == "Central" && b.draft:
						if t := codeRegisterType(f); t != "" && served[f.ActCode][t] != "" {
							use, note = false, fmt.Sprintf("Central format not used: %s %s %s (%s register) applies as per the state's rules not yet in force; %s", loc.State, f.ActCode, served[f.ActCode][t], t, b.detail)
						} else {
							what := "this register"
							if t != "" {
								what = "a " + t + " register"
							}
							note = fmt.Sprintf("%s: %s %s has no sheet for %s among those checked against the state's draft rules; Central Code format used per %s. %s", FallbackReason, loc.State, f.ActCode, what, ownerGuide, b.detail)
						}
					case f.State != "Central" && b.stateFinal && !strings.HasPrefix(f.RulesStatus, "final"):
						use, note = false, fmt.Sprintf("State sheet not used: %s %s final rules in force (%s) but this sheet's rules status is %q, not the final form", f.State, f.ActCode, strings.TrimPrefix(b.detail, "State final: "), f.RulesStatus)
					case f.State != "Central" && b.draft && draftSheet(f, ref):
						note = draftNote(f)
					case f.State != "Central" && b.draft && !(explicit && req.IncludeStateDrafts && !strings.HasPrefix(f.RulesStatus, "final")):
						use = false
						why := f.StateDraftSkip
						switch {
						case why != "":
						case f.StateDraft != nil && !printableFromData(f):
							why = "no column reads employee or wage data, so it cannot print from Records data yet"
						case f.Preferred != nil && !*f.Preferred:
							why = "not the preferred copy of this form in the library"
						case f.StateDraft != nil:
							why = "not preferred in the library"
						default:
							why = "not checked against the state's draft rules"
						}
						note = fmt.Sprintf("State sheet not used: %s %s %s — %s; %s", f.State, f.ActCode, f.FormCode, why, b.detail)
					case f.State != "Central" && !b.stateFinal && explicit && req.IncludeStateDrafts && !strings.HasPrefix(f.RulesStatus, "final"):
						note = fmt.Sprintf("%s: %s %s rules status %q — not in force; printed as a reference copy on request, the Central Code format remains the register in use (%s)", StateDraftReference, f.State, f.ActCode, f.RulesStatus, FallbackReason)
					case f.State != "Central" && !b.stateFinal:
						use = false
						note = fmt.Sprintf("State draft not used: %s %s rules status %q — %s (interim practice per owner guide)", f.State, f.ActCode, f.RulesStatus, FallbackReason)
						if strings.HasPrefix(f.RulesStatus, "final") {
							note = fmt.Sprintf("State format not used: %s", b.detail)
						} else if strings.HasPrefix(f.RulesStatus, "held-") {
							note = fmt.Sprintf("State sheet not used: %s %s rules status %q — %s", f.State, f.ActCode, f.RulesStatus, b.detail)
						}
					default:
						note = b.detail
					}
					if !use {
						if f.State != "Central" || explicit {
							items = append(items, workforce.Applicability{FormatID: f.ID, LocationID: loc.ID, Period: per, State: "not_applicable", Reason: note})
						}
						continue
					}
				} else if !use && explicit {
					reason := "Old-law format: wage period " + per + " is after 20-11-2025; owner guide keeps old-law registers for historical periods"
					if f.Regime == RegimeLabourCode {
						reason = "Labour Code format: wage period " + per + " ends before the Labour Codes commencement (" + e.commencement + ")"
					}
					items = append(items, workforce.Applicability{FormatID: f.ID, LocationID: loc.ID, Period: per, State: "not_applicable", Reason: reason})
					continue
				}
				if len(known) == 0 {
					a.State = "insufficient_evidence"
					if len(unknown) > 0 {
						a.Reason = "Location establishment type not recognised: " + strings.Join(unknown, ", ")
					} else {
						a.Reason = "Location establishment type not supplied"
					}
					if use {
						items = append(items, a)
					}
					continue
				}
				// Empty EstTypes. Type-specific acts are not applied to every
				// location: scopeTypeMatch (declared=false) keeps them only when
				// the Act matches the location type. Shared acts stay whenever
				// the regime says use, as applicable rather than insufficient_evidence.
				undeclaredShared := len(f.EstTypes) == 0 && !typeSpecificActs[f.ActCode]
				inter := undeclaredShared
				if !undeclaredShared {
					for _, t := range known {
						if contains(f.EstTypes, t) {
							inter = true
						}
					}
					// Non-empty lists pass the declared intersection through.
					// An empty type-specific list passes false, so only the Act
					// itself can match (resolve_scope.go).
					declared := inter && len(f.EstTypes) > 0
					inter = scopeTypeMatch(f, known, declared)
				}
				if !inter {
					if explicit {
						a.State = "not_applicable"
						if len(f.EstTypes) == 0 {
							a.Reason = fmt.Sprintf("Format did not declare establishment types; %s was not applied because the Act does not match the location type (%s)", f.ActCode, strings.Join(known, "/"))
						} else {
							a.Reason = fmt.Sprintf("Format applies to %s; location is %s", strings.Join(f.EstTypes, "/"), strings.Join(known, "/"))
						}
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
				if !use {
					continue
				}
				if codeActs[f.ActCode] {
					codeServed[f.ActCode] = true
				}
				a.State = "applicable"
				switch {
				case undeclaredShared:
					a.Reason = "Establishment types were not declared on the format, so it is treated as shared"
				case len(f.EstTypes) == 0:
					a.Reason = "Format did not declare establishment types and was applied because the Act matches the location type"
				default:
					a.Reason = fmt.Sprintf("%s/%s %s; establishment %s; regime %s", f.State, f.ActCode, f.FormCode, strings.Join(known, "/"), regime)
				}
				if note != "" {
					a.Reason = note + "; " + a.Reason
				} else if len(f.EstTypes) > 0 && f.Regime == RegimePreCode && regime != RegimeTransition {
					a.Reason += "; old law: wage period ends on/before 20-11-2025"
				}
				if regime == RegimeTransition {
					a.Reason += fmt.Sprintf(" — transition month: wage period contains %s; split the period (format regime %s)", e.commencement, f.Regime)
				}
				if len(unknown) > 0 {
					a.Reason += "; unrecognised establishment type(s) ignored: " + strings.Join(unknown, ", ")
				}
				items = append(items, a)
			}
			items = append(items, scopeGaps(loc, per, regime, known, items, actOf, req)...) // resolve_scope.go
			missing := map[string]bool{}
			for _, g := range order {
				rs := has[g]
				if rs[""] || rs["any"] {
					continue
				}
				switch {
				case regime == RegimeLabourCode && rs[RegimePreCode] && !rs[RegimeLabourCode] && !codeActs[g.act]:
					// The old-law act was replaced by a Code: report the Code only
					// when no format of it applies to this location.
					if c := successorOf[g.act]; c != "" && !codeServed[c] && !missing[c] {
						missing[c] = true
						items = append(items, workforce.Applicability{
							FormatID: "format_not_supplied:" + c + ":" + loc.State, LocationID: loc.ID, Period: per,
							State:  "format_not_supplied",
							Reason: fmt.Sprintf("Labour Code format for %s/%s not in library (the Code replaced %s from %s); neither a state final nor a Central Code format applies", loc.State, c, g.act, e.commencement),
						})
					}
				case regime == RegimePreCode && !rs[RegimePreCode] && rs[RegimeLabourCode] && !codeActs[g.act]:
					items = append(items, workforce.Applicability{
						FormatID: "format_not_supplied:" + g.act + ":" + g.state, LocationID: loc.ID, Period: per,
						State:  "format_not_supplied",
						Reason: fmt.Sprintf("Pre-code format for %s/%s not in library", g.state, g.act),
					})
				}
			}
			out = append(out, items...)
		}
	}
	return out
}
