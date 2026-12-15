package compliance

import (
	"fmt"
	"regexp"
	"sort"
	"strings"
	"time"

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
	codeActs = map[string]bool{"code_wages": true, "code_ss": true, "code_ir": true, "code_oshwc": true}
	// successorOf maps each repealed Act (or rule set) to the Code(s) whose
	// formats replace its registers. Repeal sections, checked 14 Dec 2026
	// (docs/project/DECISIONS.md D-029): Code on Wages s.69 (Payment of Wages,
	// Minimum Wages, Payment of Bonus, Equal Remuneration); Code on Social
	// Security s.164 (Employees' Compensation, ESI, EPF&MP, Employment
	// Exchanges (CNV), Maternity Benefit, Payment of Gratuity, ...); OSH Code
	// s.143 (Factories, Plantations, Mines, Working Journalists, Motor
	// Transport Workers, Beedi and Cigar, CLRA, Sales Promotion, ISMW, Cine
	// Workers, Dock Workers, BOCW); IR Code s.104 (Trade Unions, Standing
	// Orders, Industrial Disputes).
	// eoc (Ease of Compliance to Maintain Registers Rules 2017) and common
	// (the owner pack's shared Form X register of wages) are not Acts: their
	// registers (employee, wages, loans/recoveries, attendance, leave) served
	// Acts that these Codes repealed, so they map to the Code on Wages and the
	// OSH Code. They do not map to the Code on Social Security: the leave form
	// E names the Mines, Sales Promotion Employees and Working Journalists Acts
	// (all OSH), and nothing in the pack ties the EoC forms to Maternity
	// Benefit or the other Social Security Acts.
	successorOf = map[string][]string{
		"clra": {"code_oshwc"}, "factories": {"code_oshwc"}, "bocw": {"code_oshwc"}, "ismw": {"code_oshwc"},
		"mw": {"code_wages"}, "pow": {"code_wages"}, "er": {"code_wages"}, "bonus": {"code_wages"},
		"mb": {"code_ss"}, "esi": {"code_ss"}, "pf": {"code_ss"}, "pg": {"code_ss"}, "ec": {"code_ss"}, "eecnv": {"code_ss"},
		"iesoa": {"code_ir"},
		"eoc":   {"code_wages", "code_oshwc"}, "common": {"code_wages"},
	}
	// allStateActs: Central rules apply in every state (not only to central-sphere establishments).
	// allStateActs: Central rules apply in every state, not only to central-sphere
	// establishments. bonus: Payment of Bonus Rules 1975 (pack note). apprentices
	// and clpra: Central Acts (not repealed by the Labour Codes) with no state
	// formats in the library; without this their register never applied to any
	// state-sphere location. D-029: owner to confirm the state-sphere rules.
	allStateActs = map[string]bool{"bonus": true, "apprentices": true, "clpra": true}
	// continuingActs are Acts (state or Central) that the Labour Codes do not
	// repeal, so their formats stay in use after 21-11-2025: the state Acts
	// se, pt, lwf (the owner's Returns pack files them under "Continuing_Acts")
	// and the Central Apprentices Act 1961 and Child and Adolescent Labour
	// (Prohibition and Regulation) Act 1986, which appear in none of the repeal
	// sections (Wages s.69, SS s.164, OSH s.143, IR s.104).
	continuingActs = map[string]bool{"se": true, "pt": true, "lwf": true, "apprentices": true, "clpra": true}
)

// dayBefore returns the date before a YYYY-MM-DD date ("" when it does not parse).
func dayBefore(d string) string {
	t, err := time.Parse("2006-01-02", d)
	if err != nil {
		return ""
	}
	return t.AddDate(0, 0, -1).Format("2006-01-02")
}

// successorsOf lists the Codes that replaced act (nil when none).
func successorsOf(act string) []string { return successorOf[act] }

// stateFinalKinds lists, per state and Code act, the register kinds that the
// state's final-rules sheets cover.
//
// A sheet that is refused for want of verified column headings
// (FormatEntry.HeadingsUnverified) does not cover its register: refusedFinalKinds
// lists those, and the Central Code form of the same register is used in its
// place with the Central fallback reason (retest df68447 follow-up).
func stateFinalKinds(all []workforce.FormatEntry) map[[2]string]map[string]bool {
	return finalKinds(all, false)
}

// refusedFinalKinds lists the register kinds whose state final sheets are
// refused for unverified headings (see stateFinalKinds).
func refusedFinalKinds(all []workforce.FormatEntry) map[[2]string]map[string]bool {
	return finalKinds(all, true)
}

func finalKinds(all []workforce.FormatEntry, refused bool) map[[2]string]map[string]bool {
	m := map[[2]string]map[string]bool{}
	for _, f := range all {
		if f.Regime != RegimeLabourCode || f.State == "Central" || !codeActs[f.ActCode] || !strings.HasPrefix(f.RulesStatus, "final") {
			continue
		}
		if (f.HeadingsUnverified != "") != refused {
			continue
		}
		k := [2]string{f.State, f.ActCode}
		if m[k] == nil {
			m[k] = map[string]bool{}
		}
		m[k][registerKind(f)] = true
	}
	return m
}

// stateKindless: Central format f is of a classified register kind that none
// of the state's final sheets for the same Code covers.
func stateKindless(m map[[2]string]map[string]bool, state string, f workforce.FormatEntry) bool {
	k := registerKind(f)
	return k != "" && !m[[2]string{state, f.ActCode}][k]
}

// RegisterKind is registerKind for other packages (per-contractor splitting).
func RegisterKind(f workforce.FormatEntry) string { return registerKind(f) }

// registerKind classifies a Labour Code register by what it records, from its
// title only, so a state's final sheets can be matched to the Central form of
// the same register. "" means the title is not classified (such a form keeps
// the existing rule: replaced as a whole by the state's final set).
func registerKind(f workforce.FormatEntry) string {
	t := strings.ToLower(f.Title)
	switch {
	case strings.Contains(t, "accident") || strings.Contains(t, "dangerous occurrence"):
		return "accidents"
	case strings.Contains(t, "leave"):
		return "leave"
	case strings.Contains(t, "attendance") || strings.Contains(t, "muster"):
		return "attendance"
	case strings.Contains(t, "wage") || strings.Contains(t, "overtime"):
		return "wages"
	case strings.Contains(t, "using"): // e.g. "Register of employees using ...": not the employee register
		return ""
	case strings.Contains(t, "register of employee") || strings.Contains(t, "employee register") || strings.Contains(t, "register of workers") || strings.Contains(t, "register of workmen"):
		return "employees"
	}
	return ""
}

// codeActName names the Labour Codes in reasons.
var codeActName = map[string]string{"code_wages": "Code on Wages, 2019", "code_ss": "Code on Social Security, 2020", "code_oshwc": "OSH & Working Conditions Code, 2020", "code_ir": "Industrial Relations Code, 2020"}

// oldActName names the repealed Acts in reasons (anything else prints its code upper-cased).
var oldActName = map[string]string{
	"clra": "Contract Labour (R&A) Act", "factories": "Factories Act", "bocw": "Building & Other Construction Workers Act", "ismw": "Inter-State Migrant Workmen Act",
	"mw": "Minimum Wages Act", "pow": "Payment of Wages Act", "er": "Equal Remuneration Act", "bonus": "Payment of Bonus Act",
	"mb": "Maternity Benefit Act", "esi": "ESI Act", "pf": "EPF & MP Act", "pg": "Payment of Gratuity Act", "ec": "Employees' Compensation Act", "iesoa": "Industrial Employment (Standing Orders) Act",
	"eecnv": "Employment Exchanges (Compulsory Notification of Vacancies) Act", "eoc": "Ease of Compliance registers (EoC Rules 2017)", "common": "common wage register (old law)",
	"apprentices": "Apprentices Act", "clpra": "Child and Adolescent Labour (P&R) Act",
}

func actDisplay(a string) string {
	if n := oldActName[a]; n != "" {
		return n
	}
	return strings.ToUpper(a)
}

// successorSelection widens a request's Act filter for a Labour Code period:
// ticking a repealed Act (CLRA, ER, MB, Bonus, ...) also selects the Code
// that replaced it (successorOf), because from the Codes' commencement the
// registers of that Act are the Code's formats. It returns, per successor
// Code that the request did not name itself, the ticked Acts it stands in
// for. Old-law months are unaffected: regimeMatches keeps the Code formats
// out of them.
func successorSelection(acts []string) map[string][]string {
	via := map[string][]string{}
	for _, a := range acts {
		for _, c := range successorsOf(a) {
			if contains(acts, c) {
				continue
			}
			via[c] = append(via[c], a)
		}
	}
	for c := range via {
		sort.Strings(via[c])
	}
	return via
}

// successorNote is the reason prefix on a Code format served for a ticked repealed Act.
func successorNote(code string, acts []string, commencement string) string {
	names := make([]string, 0, len(acts))
	also := ""
	for _, a := range acts {
		names = append(names, actDisplay(a))
		if len(successorsOf(a)) > 1 {
			var cs []string
			for _, c := range successorsOf(a) {
				cs = append(cs, codeActName[c])
			}
			also += fmt.Sprintf(" (%s stands for registers of several repealed Acts: its replacement is %s together)", actDisplay(a), strings.Join(cs, " and the "))
		}
	}
	return fmt.Sprintf("Selected %s: repealed and replaced by the %s from %s, so the registers are the Code's formats; the whole %s set is included%s", strings.Join(names, ", "), codeActName[code], commencement, codeActName[code], also)
}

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

// lookupState is Registry.Lookup under every spelling of the state: the
// parameters record Delhi's final Code rules as "Delhi", locations are stored
// as "New Delhi" (AI-R-03).
func (e *Engine) lookupState(key, state, category, date string) (Param, bool) {
	if p, ok := e.reg.Lookup(key, state, category, date); ok {
		return p, true
	}
	for _, alt := range stateSpellings(state) {
		if p, ok := e.reg.Lookup(key, alt, category, date); ok {
			return p, true
		}
	}
	return Param{}, false
}

// stateSpellings lists the other names a state is recorded under.
func stateSpellings(state string) []string {
	if ruleStateKey(state) == "delhi" {
		out := []string{}
		for _, s := range []string{"Delhi", "New Delhi", "NCT of Delhi"} {
			if s != state {
				out = append(out, s)
			}
		}
		return out
	}
	return nil
}

// basisFor decides the Labour Code format basis for state/act on the wage
// period starting at first: the state's formats once its final Code rules are
// in force on or before the first day of the period (code_rules.final for the
// state, category = act, or category "" for all Codes), else the Central Code
// format as interim practice. Resolve then lets the state's draft sheets
// (resolve_drafts.go) replace the Central sheet of the same register.
func (e *Engine) basisFor(state, act, first string, rulesStatus map[[2]string]string) codeBasis {
	p, ok := e.lookupState("code_rules.final", state, act, "9999-12-31")
	if !ok {
		p, ok = e.lookupState("code_rules.final", state, "", "9999-12-31")
	}
	if ok && p.Value != "" && p.Value <= first {
		return codeBasis{stateFinal: true, detail: fmt.Sprintf("State final: %s %s final rules in force from %s (%s)", state, act, p.Value, p.Provenance.Status)}
	}
	var why string
	rs := rulesStatus[[2]string{ruleStateKey(state), act}]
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
			k := [2]string{ruleStateKey(f.State), f.ActCode} // one key per state whatever its spelling (AI-R-03)
			if strings.HasPrefix(f.RulesStatus, "final") {
				stateHas[k] = true
			}
			if f.RulesStatus != "" && (rulesStatus[k] == "" || strings.HasPrefix(f.RulesStatus, "final")) {
				rulesStatus[k] = f.RulesStatus
			}
		}
	}
	viaAct := successorSelection(req.ActCodes) // a ticked repealed Act also selects its successor Code
	// codeInLib: the library has a Labour Code format of this Code for the state or Central.
	codeInLib := map[[2]string]bool{}
	for _, f := range all {
		if f.Regime == RegimeLabourCode && codeActs[f.ActCode] {
			codeInLib[[2]string{f.State, f.ActCode}] = true
		}
	}
	stateKinds := stateFinalKinds(all)
	refusedKinds := refusedFinalKinds(all)
	published := draftPublished(all) // state draft sheets (resolve_drafts.go)
	for _, f := range all {
		if len(req.FormatIDs) > 0 && !contains(req.FormatIDs, f.ID) {
			continue
		}
		if len(req.ActCodes) > 0 && !contains(req.ActCodes, f.ActCode) && len(viaAct[f.ActCode]) == 0 {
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
					if b.stateFinal && !stateHas[[2]string{ruleStateKey(loc.State), act}] {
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
			kindGap := map[string]bool{}      // register kinds already reported as missing for this state
			typeMiss := map[string][]string{} // ticked Act -> establishment types its in-scope formats are tagged for, when none matches this location
			drop := map[string]int{}          // formats set aside without a row of their own, for the "nothing applies" reason
			var items []workforce.Applicability
			for _, f := range entries {
				if f.State != "Central" && !SameState(f.State, loc.State) {
					continue
				}
				if skip, why := scopeSphereSkip(loc, f); skip { // appropriate government (resolve_scope.go)
					if explicit {
						items = append(items, workforce.Applicability{FormatID: f.ID, LocationID: loc.ID, Period: per, State: "not_applicable", Reason: why})
					}
					drop["sphere"]++
					continue
				}
				// Column headings that are placeholders or OCR garbage and could not be
				// restored from the Gazette: the format is refused, with the reason
				// (retest df68447, workforce.FormatEntry.HeadingsUnverified).
				if why := f.HeadingsRefusal(); why != "" {
					items = append(items, workforce.Applicability{FormatID: f.ID, LocationID: loc.ID, Period: per, State: "not_applicable", Reason: why})
					continue
				}
				// A Central old-law format applies to central-sphere establishments
				// (not modelled), except Acts whose central rules apply in every state.
				if f.State == "Central" && f.Regime == RegimePreCode && !allStateActs[f.ActCode] && !scopeCentralSphere(loc, f.ActCode) {
					if explicit {
						items = append(items, workforce.Applicability{FormatID: f.ID, LocationID: loc.ID, Period: per, State: "not_applicable",
							Reason: "Central-sphere old-law format; " + loc.State + " establishments use the state rules"})
					}
					drop["central_old_law"]++
					continue
				}
				// The owner pack's "Old laws up to 20-11-2025" folder stamps valid_to
				// 2025-11-20 on every old-law sheet; for an Act the Codes do not repeal
				// that stamp is only the folder boundary, not an end of the form.
				packEnd := continuingActs[f.ActCode] && f.ValidTo != "" && f.ValidTo == dayBefore(e.commencement)
				if f.ValidTo != "" && f.ValidTo < first && !packEnd || f.ValidFrom != "" && f.ValidFrom > last {
					drop["validity"]++
					continue
				}
				a := workforce.Applicability{FormatID: f.ID, LocationID: loc.ID, Period: per}
				// Which Labour Code basis governs this entry, if any.
				var note string
				use := regimeMatches(f.Regime, regime)
				if !use && f.Regime == RegimePreCode && regime == RegimeLabourCode && continuingActs[f.ActCode] {
					use, note = true, "Continuing state Act: not repealed by the Labour Codes, format stays in use after 20-11-2025"
					if f.State == "Central" {
						note = "Continuing Central Act: not repealed by the Labour Codes (absent from Wages s.69, SS s.164, OSH s.143 and IR s.104), format stays in use after 20-11-2025"
					}
					if strings.Contains(formatText(f), "in lieu of") {
						note += " (combined register that also stood in for repealed central forms: confirm with your compliance reviewer)"
					}
				}
				if use && f.Regime == RegimeLabourCode && codeActs[f.ActCode] {
					b := basis(f.ActCode)
					switch {
					case f.State == "Central" && b.stateFinal && registerKind(f) != "" && refusedKinds[[2]string{loc.State, f.ActCode}][registerKind(f)] && !stateKinds[[2]string{loc.State, f.ActCode}][registerKind(f)]:
						// The state's final sheet of this register is refused: its column
						// headings are placeholders or OCR damage and have not been read
						// from the Gazette. The Central Code form is used instead, with
						// the fallback reason (standing rule: refused state format -> Central).
						note = fmt.Sprintf("%s: the %s %s %s sheet is refused until its column headings are verified from the Gazette, so the Central Code format is used for this register; %s", FallbackReason, loc.State, f.ActCode, registerKind(f), b.detail)
					case f.State == "Central" && b.stateFinal && stateKindless(stateKinds, loc.State, f):
						// The state's final sheets in the library do not include this register
						// (e.g. Uttar Pradesh holds only its Health Register). The Central form
						// stays out (D-015: final state rules replace the Central set) and the
						// gap is reported, so the state's form can be added; none is invented.
						use, note = false, fmt.Sprintf("Central form not used: %s", b.detail)
						if k := registerKind(f); !kindGap[k] {
							kindGap[k] = true
							items = append(items, workforce.Applicability{
								FormatID: "format_not_supplied:" + f.ActCode + ":" + loc.State + ":" + k, LocationID: loc.ID, Period: per, State: "format_not_supplied",
								Reason: fmt.Sprintf("%s final %s rules are in force (%s) but the library holds no %s register form for %s, and the Central %s form is not used in its place (D-015); the %s form must be added to the library", loc.State, f.ActCode, strings.TrimPrefix(b.detail, "State final: "), k, loc.State, k, loc.State),
							})
						}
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
						drop["code_basis"]++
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
						if f.ActCode == "ismw" {
							a.Reason = fmt.Sprintf("Inter-State Migrant Workmen formats need the establishment type ismw; location is %s. Add the ismw type to the location only if inter-State migrant workmen are engaged there", strings.Join(known, "/"))
						} else if len(f.EstTypes) == 0 {
							a.Reason = fmt.Sprintf("Format did not declare establishment types; %s was not applied because the Act does not match the location type (%s)", f.ActCode, strings.Join(known, "/"))
						} else {
							a.Reason = fmt.Sprintf("Format applies to %s; location is %s", strings.Join(f.EstTypes, "/"), strings.Join(known, "/"))
						}
						items = append(items, a)
					} else if contains(req.ActCodes, f.ActCode) {
						for _, et := range f.EstTypes {
							if !contains(typeMiss[f.ActCode], et) {
								typeMiss[f.ActCode] = append(typeMiss[f.ActCode], et)
							}
						}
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
					drop["regime"]++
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
				if via := viaAct[f.ActCode]; len(via) > 0 && f.Regime == RegimeLabourCode {
					a.Reason = successorNote(f.ActCode, via, e.commencement) + "; " + a.Reason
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
			items = append(items, typeMismatchRows(loc, per, known, typeMiss, items, actOf)...)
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
					for _, c := range successorsOf(g.act) {
						if codeServed[c] || missing[c] {
							continue
						}
						missing[c] = true
						reason := fmt.Sprintf("Labour Code format for %s/%s not in library (the Code replaced %s from %s); neither a state final nor a Central Code format applies", loc.State, c, g.act, e.commencement)
						if codeInLib[[2]string{"Central", c}] || codeInLib[[2]string{loc.State, c}] {
							// The library does have this Code's formats: this request's filters (inspection preset, format choice or location type) left them out.
							reason = fmt.Sprintf("%s formats for %s are in the library, but none applies to this request (the Code replaced %s from %s); widen the Acts, inspection or format selection", codeActName[c], loc.State, actDisplay(g.act), e.commencement)
						}
						items = append(items, workforce.Applicability{
							FormatID: "format_not_supplied:" + c + ":" + loc.State, LocationID: loc.ID, Period: per,
							State:  "format_not_supplied",
							Reason: reason,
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
			items = append(items, e.nothingApplies(loc, per, regime, known, items, drop, entries, explicit)...)
			out = append(out, items...)
		}
	}
	return out
}

// nothingApplies explains an empty result for one location and period. A
// request that silently loses every format (valid dates, appropriate
// government, regime) would otherwise end in "no format is applicable" with an
// empty list of reasons.
func (e *Engine) nothingApplies(loc workforce.Location, per, regime string, known []string, items []workforce.Applicability, drop map[string]int, entries []workforce.FormatEntry, explicit bool) []workforce.Applicability {
	if len(entries) == 0 || explicit {
		return nil
	}
	for _, a := range items {
		if a.State == "applicable" || a.State == "insufficient_evidence" || a.State == "format_not_supplied" || strings.HasPrefix(a.FormatID, "not_applicable_type:") {
			return nil
		}
	}
	var why []string
	if n := drop["sphere"]; n > 0 {
		why = append(why, fmt.Sprintf("%d state-rule format(s) set aside because the Central Government is the appropriate government for this location", n))
	}
	if n := drop["central_old_law"]; n > 0 {
		why = append(why, fmt.Sprintf("%d Central old-law format(s) apply only to central-sphere establishments", n))
	}
	if n := drop["validity"]; n > 0 {
		why = append(why, fmt.Sprintf("%d format(s) are outside their valid dates for %s", n, per))
	}
	if n := drop["regime"]; n > 0 {
		why = append(why, fmt.Sprintf("%d format(s) belong to the other side of the Labour Codes commencement (%s)", n, e.commencement))
	}
	if n := drop["code_basis"]; n > 0 {
		why = append(why, fmt.Sprintf("%d Labour Code format(s) not used for the state's rules status", n))
	}
	reason := fmt.Sprintf("No format of the requested Acts applies to %s (%s, %s, appropriate government %s) for %s", loc.Name, loc.State, strings.Join(known, "/"), map[bool]string{true: "central", false: "state"}[strings.EqualFold(loc.AppropriateGovernment, "central")], per)
	if len(why) > 0 {
		reason += ": " + strings.Join(why, "; ")
	}
	if regime == RegimeLabourCode {
		reason += ". For a month after the Labour Codes, tick the Code that replaced the Act or leave the Acts empty"
	}
	return []workforce.Applicability{{FormatID: "format_not_supplied:none:" + loc.State, LocationID: loc.ID, Period: per, State: "format_not_supplied", Reason: reason}}
}

// typeMismatchRows tells the user why a ticked Act produced nothing for a
// location whose establishment types match none of the Act's formats (for
// example Shops & Establishments formats are tagged shop/commercial, and a
// site typed only contractor_site never matches). Matching itself is not
// changed; the row only names the types the Act needs. One row per location,
// period and Act, and only when no format of that Act applies there.
func typeMismatchRows(loc workforce.Location, per string, known []string, miss map[string][]string, items []workforce.Applicability, actOf map[string]string) []workforce.Applicability {
	if len(miss) == 0 {
		return nil
	}
	served := map[string]bool{}
	for _, a := range items {
		if a.State == "applicable" {
			served[actOf[a.FormatID]] = true
		}
	}
	acts := make([]string, 0, len(miss))
	for act := range miss {
		if !served[act] {
			acts = append(acts, act)
		}
	}
	sort.Strings(acts)
	var out []workforce.Applicability
	for _, act := range acts {
		need := miss[act] // in the order the library tags them
		have := strings.Join(known, "/")
		var reason string
		if act == "se" {
			reason = fmt.Sprintf("Shops & Establishments formats apply to %s establishments; this location is typed %s; add 'commercial' to the location's establishment types if the site is an office or commercial premises", strings.Join(need, "/"), have)
		} else {
			reason = fmt.Sprintf("%s formats for %s apply to %s establishments; this location is typed %s; add the matching establishment type to the location only if it truly describes the site", actDisplay(act), loc.State, strings.Join(need, "/"), have)
		}
		out = append(out, workforce.Applicability{FormatID: "not_applicable_type:" + act + ":" + loc.State, LocationID: loc.ID, Period: per, State: "not_applicable", Reason: reason})
	}
	return out
}
