// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

// Scope (workstream H): CL-SCOPE-01 scope builder, CL-SCOPE-02 matrix,
// CL-SCOPE-03 obligation detail, DRW-WHY-01 / DRW-REQ-01 drawers,
// CL-SCOPE-04 overrides (hold/exclude; they also take effect on bundle
// generation, see scopeApplyOverrides), CL-SCOPE-05 change requests (Karma
// decides them, OPS-SCOPE-01 is workstream C) and CL-RUN-03 applicability
// config for a run.
//
// A scope version is the obligation universe per location, built from:
//   - the owner's obligation library (REGISTER_MASTER; scope_library.go);
//   - the format library's applicability engine (compliance.Resolve, with
//     its regime and fallback reasons), matched to the owner rows by act,
//     state and form number;
//   - the returns calendar (returns.go);
//   - maintain-only records: owner rows without auto-generation, licences
//     and registrations from APPLICABILITY_MATRIX, and display proof for
//     each notice the notices engine applies.

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/http"
	"sort"
	"strings"

	"interim-registers/notices"
	"interim-registers/workforce"
)

// hRepealedBy: old-law acts replaced by a Labour Code from 21-11-2025
// (decision D-015); continuing acts (S&E, PT, LWF, POSH, child labour,
// apprentices) are not listed.
var hRepealedBy = map[string]string{"clra": "Code on Occupational Safety, Health and Working Conditions, 2020", "factories": "OSH Code 2020",
	"bocw": "OSH Code 2020", "ismw": "OSH Code 2020", "mw": "Code on Wages 2019", "pow": "Code on Wages 2019", "er": "Code on Wages 2019",
	"bonus": "Code on Wages 2019", "eoc": "Code on Wages 2019 / OSH Code 2020", "mb": "Code on Social Security 2020", "esi": "Code on Social Security 2020",
	"pf": "Code on Social Security 2020", "pg": "Code on Social Security 2020", "ec": "Code on Social Security 2020", "ee": "Code on Social Security 2020",
	"ieso": "Industrial Relations Code 2020"}

func hItemID(locationID, obligationKey string) string {
	h := sha256.Sum256([]byte(locationID + "|" + obligationKey))
	return "obl_" + hex.EncodeToString(h[:12])
}

// ---------- facts ----------

// hScopeFacts detects the applicability triggers of each location from the
// location record and the newest dataset.
func (s *Server) hScopeFacts(orgID string, locs []workforce.Location) (map[string]ScopeLocationFacts, string) {
	out := map[string]ScopeLocationFacts{}
	var ds *workforce.Dataset
	if list, err := s.repo.ListDatasets(orgID); err == nil && len(list) > 0 {
		d := list[len(list)-1]
		if full, err := s.repo.Dataset(orgID, d.ID); err == nil {
			ds = &full
		}
	}
	for _, l := range locs {
		f := ScopeLocationFacts{EstablishmentType: append([]string{}, l.EstablishmentTypes...), Scenarios: []string{}, Registrations: sortedKeys(l.Registrations)}
		if l.Headcount > 0 {
			f.Headcount, f.HeadcountSource = l.Headcount, "location record"
		}
		if ds != nil {
			emps, women := 0, 0
			sc := map[string]bool{}
			if contains(l.EstablishmentTypes, "contractor_site") {
				sc["contract_labour"] = true
			}
			for _, e := range ds.Employees {
				if e.LocationID != l.ID {
					continue
				}
				emps++
				if e.Gender == "F" {
					women++
				}
				if e.EngagedVia == "contractor" {
					sc["contract_labour"] = true
				}
				if e.Nature == "apprentice" {
					sc["apprentices"] = true
				}
				if e.HomeState != "" && !strings.EqualFold(e.HomeState, l.State) {
					sc["interstate_migrants"] = true
				}
			}
			for _, m := range ds.Months {
				if m.LocationID == l.ID && m.OTHours != "" && m.OTHours != "0" && m.OTHours != "0.00" {
					sc["overtime_worked"] = true
				}
			}
			if women > 0 {
				sc["women_employees"] = true
			}
			if women >= 10 {
				sc["women_10plus"] = true
			}
			if f.Headcount == 0 && emps > 0 {
				f.Headcount, f.HeadcountSource = emps, "employees in dataset "+ds.ID
			}
			f.Scenarios = sortedKeys(sc)
		}
		if f.HeadcountSource == "" {
			f.HeadcountSource = "not supplied"
		}
		out[l.ID] = f
	}
	if ds != nil {
		return out, ds.ID
	}
	return out, ""
}

// ---------- builder ----------

func (s *Server) hScopeLocations(a *authCtx, entityID string) ([]workforce.Location, *apiError) {
	all, err := s.repo.ListLocations(a.Org.ID)
	if err != nil {
		return nil, repoErr(err)
	}
	out := []workforce.Location{}
	for _, l := range all {
		if !a.inScope(l.ID) || (entityID != "" && l.EntityID != entityID) {
			continue
		}
		out = append(out, l)
	}
	return out, nil
}

// hBuildScope computes the items of a scope version for one period.
func (s *Server) hBuildScope(orgID string, locs []workforce.Location, period string, facts map[string]ScopeLocationFacts) []ScopeItem {
	lib := hObligationLibrary()
	regime := s.comp.Regime(period)
	items := []ScopeItem{}
	// library applicability (all formats, every location)
	apps, _ := safeCall(func() []workforce.Applicability {
		return s.comp.Resolve(s.lib, locs, workforce.BundleRequest{PeriodFrom: period, PeriodTo: period})
	})
	appsByLoc := map[string][]workforce.Applicability{}
	for _, ap := range apps {
		appsByLoc[ap.LocationID] = append(appsByLoc[ap.LocationID], ap)
	}
	returns, unsupported, _ := s.calendar(orgID, period, period)
	for _, loc := range locs {
		f := facts[loc.ID]
		used := map[string]bool{} // library format ids matched to an owner row
		var locItems []ScopeItem
		// 1. owner obligation library
		for i := range lib.Registers {
			r := &lib.Registers[i]
			if !workforce.SameState(r.StateScope, loc.State) && r.StateScope != "Common" && r.StateScope != "Central" {
				continue
			}
			it := s.hOwnerItem(loc, f, r, regime)
			// match a library format (same act, state or Central, form number)
			if fm, ap, ok := s.hMatchFormat(loc, r, appsByLoc[loc.ID]); ok {
				used[fm.ID] = true
				it.FormatID, it.TemplateStatus = fm.ID, "mapped"
				it.Why.Variant = fmt.Sprintf("%s %s (%s, %s format) — library format %s", fm.FormCode, fm.Title, fm.Regime, fm.State, fm.ID)
				if ap.Reason != "" {
					it.Why.RegimeBasis = ap.Reason
				}
				if fm.Source.Path != "" {
					it.Why.Sources = append(it.Why.Sources, "Format: "+fm.Source.Origin+" "+fm.Source.Path)
				}
				if it.Status == "applicable" && ap.State != "applicable" {
					it.Status = ap.State
					it.Why.Triggers = append(it.Why.Triggers, "format library: "+ap.State+" — "+ap.Reason)
				}
			}
			locItems = append(locItems, it)
		}
		// 2. library formats not matched to an owner row
		for _, ap := range appsByLoc[loc.ID] {
			if used[ap.FormatID] || ap.State == "not_applicable" {
				continue
			}
			locItems = append(locItems, s.hFormatItem(loc, f, ap, regime))
		}
		// 3. returns
		for _, rd := range returns {
			if rd.LocationID != loc.ID {
				continue
			}
			key := "return|" + rd.ActCode + "|" + rd.Obligation
			it := ScopeItem{ObligationKey: key, ItemType: "return", ActCode: rd.ActCode, Act: hActName(rd.ActCode), Name: rd.Obligation,
				StateScope: loc.State, Frequency: "Per due date", AppropriateGovernment: "As per Act", Authority: rd.Authority, AutoGeneration: "N",
				TemplateStatus: "not_found", Status: "applicable", Source: "returns_calendar", Domains: []string{"Earnings"},
				Remarks: "Due " + rd.DueDate + " (" + rd.Status + ")"}
			if rd.PortalOnly {
				it.Remarks += "; filed on the portal"
			}
			if rd.ActCode == "pf" || rd.ActCode == "esi" || rd.ActCode == "pt" || rd.ActCode == "lwf" {
				it.AutoGeneration, it.TemplateStatus = "Y", "mapped"
			}
			it.Why = ScopeWhy{ActRule: rd.Obligation + " — " + rd.Authority, Triggers: []string{"location " + loc.Name + " in " + loc.State, "returns calendar instance " + rd.ID},
				Variant: rd.Origin, RegimeBasis: "Due date rule: " + rd.Provenance.Source, Regime: regime, Sources: []string{rd.Provenance.Source + " (" + rd.Provenance.Status + ")"}}
			locItems = append(locItems, it)
		}
		for _, u := range unsupported {
			if u.LocationID != loc.ID {
				continue
			}
			locItems = append(locItems, ScopeItem{ObligationKey: "return|unsupported|" + u.Obligation, ItemType: "return", Name: u.Obligation, Act: u.Obligation,
				ActCode: "other", StateScope: loc.State, AutoGeneration: "N", TemplateStatus: "not_found", Status: "not_computed", Source: "returns_calendar",
				Why: ScopeWhy{ActRule: u.Obligation, Triggers: []string{"location in " + loc.State}, RegimeBasis: u.Reason, Regime: regime, Sources: []string{"returns calendar: not computed"}}})
		}
		// 4. licences and registrations (APPLICABILITY_MATRIX establishment rows)
		locItems = append(locItems, s.hLicenceItems(loc, f, regime)...)
		// 5. display proof for each applicable notice
		locItems = append(locItems, s.hDisplayItems(orgID, loc, regime)...)
		for i := range locItems {
			it := &locItems[i]
			it.LocationID, it.LocationName, it.State = loc.ID, loc.Name, loc.State
			it.Key = loc.ID + "|" + it.ObligationKey
			it.ID = hItemID(loc.ID, it.ObligationKey)
			if it.Why.Regime == "" {
				it.Why.Regime = regime
			}
			if it.Domains == nil {
				it.Domains = []string{}
			}
			if it.Why.Triggers == nil {
				it.Why.Triggers = []string{}
			}
			if it.Why.Sources == nil {
				it.Why.Sources = []string{}
			}
		}
		items = append(items, locItems...)
	}
	// stable order: location, act, type, name; de-duplicate ids
	sort.SliceStable(items, func(i, j int) bool {
		a, b := items[i], items[j]
		if a.LocationName != b.LocationName {
			return a.LocationName < b.LocationName
		}
		if a.ActCode != b.ActCode {
			return a.ActCode < b.ActCode
		}
		if a.ItemType != b.ItemType {
			return a.ItemType < b.ItemType
		}
		return a.Name < b.Name
	})
	seen := map[string]bool{}
	out := items[:0]
	for _, it := range items {
		if seen[it.ID] {
			continue
		}
		seen[it.ID] = true
		out = append(out, it)
	}
	return out
}

func hActName(code string) string {
	names := map[string]string{"pf": "EPF & MP Act, 1952 / Code on Social Security 2020", "esi": "ESI Act, 1948 / Code on Social Security 2020",
		"pt": "State Professional Tax Act", "lwf": "State Labour Welfare Fund Act", "clra": "Contract Labour (R&A) Act, 1970", "se": "State Shops & Establishments Act",
		"factories": "Factories Act, 1948", "bocw": "BOCW Act, 1996", "mw": "Minimum Wages Act, 1948", "pow": "Payment of Wages Act, 1936",
		"code_wages": "Code on Wages, 2019", "code_ss": "Code on Social Security, 2020", "code_oshwc": "OSH Code, 2020", "code_ir": "Industrial Relations Code, 2020"}
	if n, ok := names[code]; ok {
		return n
	}
	return strings.ToUpper(code)
}

func (s *Server) hOwnerItem(loc workforce.Location, f ScopeLocationFacts, r *hLibRegister, regime string) ScopeItem {
	lib := hObligationLibrary()
	code := hActCodeOf(r.Act)
	it := ScopeItem{ObligationKey: "owner|" + r.Key, ItemType: "register", Act: r.Act, ActCode: code, Name: r.Name, FormID: r.FormID,
		StateScope: r.StateScope, Frequency: r.Frequency, AppropriateGovernment: r.Gov, IndustryTags: r.Industry, FormatType: r.FormatType,
		MaintainedBy: r.MaintainedBy, SLADays: r.SLADays, Retention: r.Retention, LabourCodeReady: r.LCReady, LabourCodeMapping: r.LCMapping,
		AutoGeneration: r.AutoGen, TemplateStatus: "not_found", Domains: append([]string{}, r.Domains...), Remarks: r.Remarks, Priority: r.Priority,
		Penalty: r.Penalty, Source: "owner_library", SourceRow: r.Row, Status: "applicable"}
	if r.AutoGen == "N" {
		it.ItemType = "record"
	}
	rule := r.Act
	if r.StateRules != "" {
		rule += " — " + r.StateRules
	}
	if r.RuleRef != "" {
		rule += ", " + r.RuleRef
	}
	it.Why = ScopeWhy{ActRule: rule, Triggers: []string{}, Variant: r.StateScope + " row " + r.Key, Regime: regime,
		Sources: []string{lib.sourceCite("REGISTER_MASTER", r.Row)}}
	if col := hCoverageColumn[code]; col != "" {
		if cov, ok := lib.Coverage[loc.State]; ok {
			if cov[col] {
				it.Why.Sources = append(it.Why.Sources, "STATE_ACT_COVERAGE: "+col+" ✓ in "+loc.State)
			} else {
				it.Why.Sources = append(it.Why.Sources, "STATE_ACT_COVERAGE: "+col+" not marked for "+loc.State)
			}
		}
	}
	switch r.StateScope {
	case "Common":
		it.Why.Triggers = append(it.Why.Triggers, "Central Act: applies in every state")
	case "Central":
		it.Status = "not_applicable"
		it.Why.Triggers = append(it.Why.Triggers, "Central rules (Ease of Compliance) apply where the Central Government is the appropriate government; locations are State sphere in this build")
		it.Why.RegimeBasis = "Appropriate government: State (default; central-sphere establishments are not modelled)"
		return it
	default:
		it.Why.Triggers = append(it.Why.Triggers, "location state "+loc.State)
	}
	ok, unknown, trig := hEstMatch(r.Est, f)
	switch {
	case unknown:
		it.Status = "insufficient_evidence"
		it.Why.Triggers = append(it.Why.Triggers, trig)
	case !ok:
		it.Status = "not_applicable"
		it.Why.Triggers = append(it.Why.Triggers, fmt.Sprintf("applies to %s; location is %s", r.Est, strings.Join(f.EstablishmentType, "/")))
	default:
		it.Why.Triggers = append(it.Why.Triggers, trig)
	}
	if it.Status == "applicable" && r.Headcount > 0 {
		reg := hRegistrationFor[code]
		switch {
		case reg != "" && loc.Registrations[reg] != "":
			it.Why.Triggers = append(it.Why.Triggers, fmt.Sprintf("registration on file (%s %s): threshold %d treated as met", reg, loc.Registrations[reg], r.Headcount))
		case f.Headcount == 0:
			it.Status = "insufficient_evidence"
			it.Why.Triggers = append(it.Why.Triggers, fmt.Sprintf("headcount threshold %d: headcount not supplied", r.Headcount))
		case f.Headcount < r.Headcount:
			it.Status = "not_applicable"
			it.Why.Triggers = append(it.Why.Triggers, fmt.Sprintf("headcount %d (%s) below threshold %d", f.Headcount, f.HeadcountSource, r.Headcount))
		default:
			it.Why.Triggers = append(it.Why.Triggers, fmt.Sprintf("headcount %d (%s) ≥ threshold %d", f.Headcount, f.HeadcountSource, r.Headcount))
		}
	}
	if code2 := hRepealedBy[code]; code2 != "" && regime == "labour_code" {
		if it.Status == "applicable" {
			it.Status = "superseded"
		}
		it.Why.RegimeBasis = fmt.Sprintf("Wage period is under the Labour Codes (from 21-11-2025): %s replaced %s (decision D-015). The Labour Code format is listed separately when the library has one.", code2, r.Act)
	} else if it.Why.RegimeBasis == "" {
		switch {
		case regime == "labour_code":
			it.Why.RegimeBasis = "Continuing Act: not repealed by the Labour Codes"
		case regime == "transition":
			it.Why.RegimeBasis = "Transition month (contains 21-11-2025): old-law and Labour Code formats both offered"
		default:
			it.Why.RegimeBasis = "Old law: wage period ends on or before 20-11-2025"
		}
	}
	if r.LCMapping != "" {
		it.Why.Variant += "; labour code mapping: " + r.LCMapping
	}
	return it
}

func (s *Server) hMatchFormat(loc workforce.Location, r *hLibRegister, apps []workforce.Applicability) (workforce.FormatEntry, workforce.Applicability, bool) {
	code := hActCodeOf(r.Act)
	toks := hFormTokens(r.FormID)
	if len(toks) == 0 {
		return workforce.FormatEntry{}, workforce.Applicability{}, false
	}
	var best workforce.FormatEntry
	var bestAp workforce.Applicability
	found := false
	for _, ap := range apps {
		fm, ok := s.lib.Get(ap.FormatID)
		if !ok || fm.ActCode != code || (fm.State != loc.State && fm.State != "Central") {
			continue
		}
		if !contains(toks, strings.ToLower(strings.Join(strings.Fields(fm.FormCode), " "))) {
			continue
		}
		if !found || (ap.State == "applicable" && bestAp.State != "applicable") {
			best, bestAp, found = fm, ap, true
		}
	}
	return best, bestAp, found
}

func (s *Server) hFormatItem(loc workforce.Location, f ScopeLocationFacts, ap workforce.Applicability, regime string) ScopeItem {
	fm, ok := s.lib.Get(ap.FormatID)
	it := ScopeItem{ObligationKey: "format|" + ap.FormatID, ItemType: "register", Status: ap.State, Source: "format_library", Frequency: "", AutoGeneration: "Y",
		TemplateStatus: "mapped", Domains: []string{}}
	if !ok {
		it.Name, it.ActCode, it.TemplateStatus, it.AutoGeneration = ap.FormatID, "other", "not_found", "N"
		it.Why = ScopeWhy{ActRule: ap.FormatID, RegimeBasis: ap.Reason, Regime: regime, Triggers: []string{"format library: " + ap.State}}
		return it
	}
	it.FormatID, it.Name, it.FormID, it.Act, it.ActCode, it.StateScope = fm.ID, fm.Title, fm.FormCode, fm.Act, fm.ActCode, fm.State
	it.Frequency, it.FormatType = fm.Frequency, fm.Source.Type
	if fm.Kind == "return" {
		it.ItemType = "return"
	}
	it.AppropriateGovernment = "State"
	if fm.State == "Central" {
		it.AppropriateGovernment = "Central (interim fallback)"
	}
	it.Domains = hDomainsOf(fm)
	src := []string{"Format: " + fm.Source.Origin + " " + fm.Source.Path}
	if fm.Source.Cite != "" {
		src = append(src, fm.Source.Cite)
	}
	trig := []string{"establishment " + strings.Join(f.EstablishmentType, "/") + " matches " + strings.Join(fm.EstTypes, "/"), "state " + loc.State}
	it.Why = ScopeWhy{ActRule: strings.TrimSpace(fm.Act + " — " + fm.FormCode + " " + fm.RuleRef), Triggers: trig,
		Variant: fmt.Sprintf("%s (%s, %s format)", fm.ID, fm.Regime, fm.State), RegimeBasis: ap.Reason, Regime: regime, Sources: src}
	return it
}

// hDomainsOf derives the data domains a format needs from its column bindings.
func hDomainsOf(fm workforce.FormatEntry) []string {
	d := map[string]bool{}
	for _, c := range fm.Columns {
		b := c.Binding
		switch {
		case strings.HasPrefix(b, "emp."):
			d["Employee"] = true
		case strings.Contains(b, "attendance") || strings.Contains(b, "leave") || strings.Contains(b, "days_") || strings.Contains(b, "weekly_off"):
			d["AttLeave"] = true
		case strings.Contains(b, "accident"):
			d["Accident"] = true
		case strings.HasPrefix(b, "month."):
			d["Earnings"] = true
		}
	}
	return sortedKeys(d)
}

func (s *Server) hLicenceItems(loc workforce.Location, f ScopeLocationFacts, regime string) []ScopeItem {
	lib := hObligationLibrary()
	type lic struct{ est, key, name, reg string }
	defs := []lic{{"factory", "factory", "Factory licence (active)", "factory_licence"}, {"shop", "shop_commercial", "Shops & Establishments registration certificate", "se"},
		{"commercial", "shop_commercial", "Shops & Establishments registration certificate", "se"}, {"contractor_site", "contractor", "CLRA licence (contractor) / registration certificate (principal employer)", "clra_licence"},
		{"bocw_site", "construction", "BOCW registration certificate", "bocw_registration"}}
	var out []ScopeItem
	done := map[string]bool{}
	for _, d := range defs {
		if !contains(f.EstablishmentType, d.est) || done[d.key] {
			continue
		}
		done[d.key] = true
		var row *hLibMatrixRow
		for i := range lib.Matrix {
			if lib.Matrix[i].CriterionType == "establishment_type" && lib.Matrix[i].CriterionKey == d.key {
				row = &lib.Matrix[i]
			}
		}
		if row == nil {
			continue
		}
		code := hActCodeOf(row.Act)
		if strings.Contains(strings.ToLower(row.Act), "s&e") {
			code = "se"
		}
		it := ScopeItem{ObligationKey: "licence|" + d.key, ItemType: "record", Act: row.Act, ActCode: code, Name: d.name, StateScope: loc.State,
			Frequency: "Keep current; renew before expiry", AppropriateGovernment: "State", MaintainedBy: "Employer", AutoGeneration: "N", TemplateStatus: "not_found",
			Status: "applicable", Source: "applicability_matrix", SourceRow: row.Row, Remarks: row.Notes}
		trig := []string{"establishment type " + d.est, "condition: " + row.Conditions}
		if v := loc.Registrations[d.reg]; v != "" {
			trig = append(trig, "registration on file: "+d.reg+" "+v)
		}
		it.Why = ScopeWhy{ActRule: row.ItemType + " — " + row.Act, Triggers: trig, Variant: row.CriterionVal, RegimeBasis: "Licence and registration records are kept under both regimes",
			Regime: regime, Sources: []string{lib.sourceCite("APPLICABILITY_MATRIX", row.Row)}}
		out = append(out, it)
	}
	return out
}

func (s *Server) hDisplayItems(orgID string, loc workforce.Location, regime string) []ScopeItem {
	g := s.noticeGen()
	if g == nil {
		return nil
	}
	src, err := s.noticeSource(orgID, loc)
	if err != nil {
		return nil
	}
	app, err := safeCall(func() notices.Applicability {
		return g.Pack.Decide(notices.Resolve(src, g.Pack.Calendar), notices.Options{})
	})
	if err != nil {
		return nil
	}
	var out []ScopeItem
	for _, n := range app.Items {
		act := ""
		form := ""
		if it, ok := g.Pack.Items[n.ItemID]; ok {
			act, form = it.Act, it.FormNo
		}
		out = append(out, ScopeItem{ObligationKey: "display|" + n.ItemID, ItemType: "record", Act: act, ActCode: "notice", Name: "Display proof — " + n.Title, FormID: form,
			StateScope: n.Jurisdiction, Frequency: "Keep displayed; replace when the notice changes", AppropriateGovernment: app.Sphere, MaintainedBy: "Employer",
			AutoGeneration: "N", TemplateStatus: "mapped", Status: "applicable", Source: "notices_engine",
			Remarks: "The notice itself is generated under Notices and abstracts; keep a photograph of it on display here.",
			Why: ScopeWhy{ActRule: act + " — " + n.DisplayRule, Triggers: []string{n.Reason}, Variant: n.ItemID, Regime: regime,
				RegimeBasis: map[bool]string{true: "Old-law notice", false: "Current notice"}[n.OldLaw], Sources: []string{"Notices pack item " + n.ItemID}}})
	}
	return out
}

// ---------- effective status (overrides) ----------

func (s *Server) hActiveOverrides(orgID string) map[string]ScopeOverride {
	out := map[string]ScopeOverride{}
	list, _ := s.repo.ListScopeOverrides(orgID)
	for _, o := range list {
		if o.Status == "active" {
			out[o.ItemKey] = o
		}
	}
	return out
}

// scopeApplyOverrides turns applicable bundle items that a scope override
// holds or excludes into not-rendered items with the override's reason
// (called by hHandleCreateBundle).
func (s *Server) scopeApplyOverrides(orgID string, apps []workforce.Applicability) []workforce.Applicability {
	list, err := s.repo.ListScopeOverrides(orgID)
	if err != nil || len(list) == 0 {
		return apps
	}
	byFormat := map[string]ScopeOverride{}
	for _, o := range list {
		if o.Status == "active" && o.FormatID != "" {
			byFormat[o.LocationID+"|"+o.FormatID] = o
		}
	}
	out := make([]workforce.Applicability, len(apps))
	for i, ap := range apps {
		if o, ok := byFormat[ap.LocationID+"|"+ap.FormatID]; ok && ap.State == "applicable" {
			state := "excluded_by_scope_override"
			if o.Action == "hold" {
				state = "held_by_scope_override"
			}
			ap.State = state
			ap.Reason = fmt.Sprintf("Scope override %s (%s): %s — %s", o.ID, o.Action, o.Reason, o.Notes)
		}
		out[i] = ap
	}
	return out
}

// ---------- views ----------

func (s *Server) hLatestScope(a *authCtx) (ScopeVersion, bool, *apiError) {
	list, err := s.repo.ListScopeVersions(a.Org.ID)
	if err != nil {
		return ScopeVersion{}, false, repoErr(err)
	}
	entity := ""
	if a.activeEntity != nil {
		entity = a.activeEntity.ID
	}
	for _, v := range list {
		if entity == "" || v.EntityID == "" || v.EntityID == entity {
			return v, true, nil
		}
	}
	return ScopeVersion{}, false, nil
}

// hScopeView filters items to the caller's locations and adds the effective
// status from active overrides and open change requests.
func (s *Server) hScopeView(a *authCtx, v ScopeVersion) map[string]any {
	ovr := s.hActiveOverrides(a.Org.ID)
	reqs, _ := s.repo.ListScopeRequests(a.Org.ID)
	open := map[string]int{}
	for _, r := range reqs {
		if r.Status == "open" || r.Status == "under_review" {
			open[r.ItemKey]++
		}
	}
	items := []map[string]any{}
	counts := map[string]int{}
	for _, it := range v.Items {
		if !a.inScope(it.LocationID) {
			continue
		}
		eff := it.Status
		var o *ScopeOverride
		if x, ok := ovr[it.Key]; ok {
			o = &x
			eff = map[string]string{"hold": "held", "exclude": "excluded"}[x.Action]
		}
		counts[eff]++
		counts["type:"+it.ItemType]++
		items = append(items, map[string]any{"item": it, "effective_status": eff, "override": o, "open_requests": open[it.Key]})
	}
	return map[string]any{"version": hVersionMeta(v), "items": items, "counts": counts}
}

func hVersionMeta(v ScopeVersion) map[string]any {
	return map[string]any{"id": v.ID, "version": v.Version, "entity_id": v.EntityID, "library_release": v.LibraryRelease, "period": v.Period,
		"location_ids": v.LocationIDs, "inputs": v.Inputs, "generated_by": v.GeneratedBy, "generated_at": v.GeneratedAt, "note": v.Note, "item_count": len(v.Items)}
}

func (s *Server) hFindScopeItem(a *authCtx, id string) (ScopeItem, ScopeVersion, *apiError) {
	v, ok, e := s.hLatestScope(a)
	if e != nil {
		return ScopeItem{}, v, e
	}
	if !ok {
		return ScopeItem{}, v, errf(http.StatusConflict, "no_scope", "generate a scope first")
	}
	for _, it := range v.Items {
		if it.ID == id && a.inScope(it.LocationID) {
			return it, v, nil
		}
	}
	return ScopeItem{}, v, errNotFoundAPI
}

// hDataRequired is DRW-REQ-01: domains and fields an obligation needs.
func (s *Server) hDataRequired(it ScopeItem) map[string]any {
	lib := hObligationLibrary()
	fields := lib.schemaFor(it.Domains)
	bindings := []map[string]string{}
	if it.FormatID != "" {
		if fm, ok := s.lib.Get(it.FormatID); ok {
			for _, c := range fm.Columns {
				bindings = append(bindings, map[string]string{"column": c.Label, "number": c.Number, "binding": c.Binding})
			}
		}
	}
	mand := 0
	for _, f := range fields {
		if f.Mandatory {
			mand++
		}
	}
	return map[string]any{"item_id": it.ID, "name": it.Name, "domains": it.Domains, "fields": fields, "mandatory_count": mand,
		"register_bindings": bindings, "format_id": it.FormatID,
		"source": lib.Source.File + " · INPUT_SCHEMA (" + lib.Source.Status + "); register bindings from the format library"}
}

// ---------- handlers ----------

func (s *Server) registerScopeRoutes() {
	rt := s.router
	rt.addCap("GET", "/scope/inputs", "obligation.read", s.hHandleScopeInputs)
	rt.addCap("POST", "/scope/versions", "scope.manage", s.hHandleGenerateScope)
	rt.addCap("GET", "/scope/versions", "obligation.read", s.hHandleListScopeVersions)
	rt.addCap("GET", "/scope/versions/{id}", "obligation.read", s.hHandleGetScopeVersion)
	rt.addCap("GET", "/scope/matrix", "obligation.read", s.hHandleScopeMatrix)
	rt.addCap("GET", "/scope/items/{id}", "obligation.read", s.hHandleScopeItem)
	rt.addCap("GET", "/scope/items/{id}/why", "obligation.read", s.hHandleScopeWhy)
	rt.addCap("GET", "/scope/items/{id}/data-required", "obligation.read", s.hHandleScopeDataRequired)
	rt.addCap("GET", "/scope/overrides", "obligation.read", s.hHandleListOverrides)
	rt.addCap("POST", "/scope/overrides", "scope.manage", s.hHandleCreateOverride)
	rt.addCap("POST", "/scope/overrides/{id}/revoke", "scope.manage", s.hHandleRevokeOverride)
	rt.addCap("GET", "/scope/requests", "obligation.read", s.hHandleListScopeRequests)
	rt.addCap("POST", "/scope/requests", "scope.request", s.hHandleCreateScopeRequest)
	rt.addCap("POST", "/scope/requests/{id}/withdraw", "scope.request", s.hHandleWithdrawScopeRequest)
	rt.addCap("POST", "/scope/requests/{id}/decision", "scope.review", s.hHandleDecideScopeRequest)
	rt.addCap("GET", "/scope/applicability", "applicability.read", s.hHandleRunApplicability)
	rt.addCap("POST", "/scope/applicability", "scope.request", s.hHandleFinalizeApplicability)
	rt.addCap("GET", "/scope/applicability/runs", "applicability.read", s.hHandleListRunApplicability)
	s.registerEvidenceRoutes()
	s.registerInsightRoutes()
	s.registerTaskRoutes()
}

func (s *Server) hHandleScopeInputs(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	locs, e := s.hScopeLocations(a, r.URL.Query().Get("entity_id"))
	if e != nil {
		return e
	}
	facts, ds := s.hScopeFacts(a.Org.ID, locs)
	lib := hObligationLibrary()
	latest, ok, e := s.hLatestScope(a)
	if e != nil {
		return e
	}
	out := map[string]any{"locations": locs, "facts": facts, "dataset_id": ds, "default_period": s.now().Format("2006-01"),
		"library":    map[string]any{"release": lib.Release, "source": lib.Source, "registers": len(lib.Registers), "matrix_rows": len(lib.Matrix), "states": len(lib.Coverage)},
		"regime_now": s.comp.Regime(s.now().Format("2006-01"))}
	if ok {
		out["latest"] = hVersionMeta(latest)
	}
	writeJSON(w, http.StatusOK, out)
	return nil
}

func (s *Server) hHandleGenerateScope(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	var in struct {
		EntityID string `json:"entity_id"`
		Period   string `json:"period"`
		Note     string `json:"note"`
	}
	if e := decodeJSON(r, &in); e != nil {
		return e
	}
	if in.Period == "" {
		in.Period = s.now().Format("2006-01")
	}
	if !validPeriod(in.Period) {
		return errf(http.StatusBadRequest, "invalid_period", "period must be YYYY-MM")
	}
	if len(in.Note) > 500 {
		return errf(http.StatusBadRequest, "too_long", "note ≤ 500 characters")
	}
	locs, e := s.hScopeLocations(a, in.EntityID)
	if e != nil {
		return e
	}
	if len(locs) == 0 {
		return errf(http.StatusUnprocessableEntity, "no_locations", "add a location before generating a scope")
	}
	facts, ds := s.hScopeFacts(a.Org.ID, locs)
	items := s.hBuildScope(a.Org.ID, locs, in.Period, facts)
	prev, _ := s.repo.ListScopeVersions(a.Org.ID)
	ids := make([]string, len(locs))
	for i, l := range locs {
		ids[i] = l.ID
	}
	v := ScopeVersion{ID: newID("scv_"), OrgID: a.Org.ID, EntityID: in.EntityID, Version: len(prev) + 1, LibraryRelease: hObligationLibrary().Release,
		Period: in.Period, LocationIDs: ids, Inputs: ScopeInputs{LocationCount: len(locs), DatasetID: ds, PerLocation: facts}, Items: items,
		GeneratedBy: a.User.Name, GeneratedAt: s.now(), Note: strings.TrimSpace(in.Note)}
	if err := s.repo.PutScopeVersion(v); err != nil {
		return repoErr(err)
	}
	s.auditSystem(a.Org.ID, "scope.generate", v.ID, fmt.Sprintf("version %d, %d items, period %s, by %s", v.Version, len(items), v.Period, a.User.ID))
	writeJSON(w, http.StatusCreated, s.hScopeView(a, v))
	return nil
}

func (s *Server) hHandleListScopeVersions(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	list, err := s.repo.ListScopeVersions(a.Org.ID)
	if err != nil {
		return repoErr(err)
	}
	out := []map[string]any{}
	for _, v := range list {
		out = append(out, hVersionMeta(v))
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": out})
	return nil
}

func (s *Server) hHandleGetScopeVersion(w http.ResponseWriter, r *http.Request, p params, a *authCtx) *apiError {
	v, err := s.repo.ScopeVersion(a.Org.ID, p["id"])
	if err != nil {
		return repoErr(err)
	}
	writeJSON(w, http.StatusOK, s.hScopeView(a, v))
	return nil
}

func (s *Server) hHandleScopeMatrix(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	v, ok, e := s.hLatestScope(a)
	if e != nil {
		return e
	}
	if !ok {
		writeJSON(w, http.StatusOK, map[string]any{"version": nil, "items": []any{}, "counts": map[string]int{}})
		return nil
	}
	writeJSON(w, http.StatusOK, s.hScopeView(a, v))
	return nil
}

func (s *Server) hHandleScopeItem(w http.ResponseWriter, r *http.Request, p params, a *authCtx) *apiError {
	it, v, e := s.hFindScopeItem(a, p["id"])
	if e != nil {
		return e
	}
	ovrs, _ := s.repo.ListScopeOverrides(a.Org.ID)
	reqs, _ := s.repo.ListScopeRequests(a.Org.ID)
	evs, _ := s.repo.ListRecordEvidence(a.Org.ID)
	tasks, _ := s.repo.ListWorkTasks(a.Org.ID)
	o2, r2, e2, t2 := []ScopeOverride{}, []ScopeChangeRequest{}, []RecordEvidence{}, []WorkTask{}
	for _, o := range ovrs {
		if o.ItemKey == it.Key {
			o2 = append(o2, o)
		}
	}
	for _, x := range reqs {
		if x.ItemKey == it.Key {
			r2 = append(r2, x)
		}
	}
	for _, x := range evs {
		if x.SubjectType == "record" && x.SubjectKey == it.Key {
			e2 = append(e2, x)
		}
	}
	for _, t := range tasks {
		if t.Link.ID == it.ID {
			t2 = append(t2, t)
		}
	}
	// the same obligation at other locations
	others := []map[string]string{}
	for _, x := range v.Items {
		if x.ObligationKey == it.ObligationKey && x.ID != it.ID && a.inScope(x.LocationID) {
			others = append(others, map[string]string{"id": x.ID, "location_name": x.LocationName, "status": x.Status})
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"item": it, "version": hVersionMeta(v), "overrides": o2, "requests": r2, "evidence": e2, "tasks": t2,
		"other_locations": others, "data_required": s.hDataRequired(it)})
	return nil
}

func (s *Server) hHandleScopeWhy(w http.ResponseWriter, r *http.Request, p params, a *authCtx) *apiError {
	it, v, e := s.hFindScopeItem(a, p["id"])
	if e != nil {
		return e
	}
	writeJSON(w, http.StatusOK, map[string]any{"item_id": it.ID, "name": it.Name, "location_name": it.LocationName, "status": it.Status, "why": it.Why,
		"facts": v.Inputs.PerLocation[it.LocationID], "period": v.Period, "regime": it.Why.Regime})
	return nil
}

func (s *Server) hHandleScopeDataRequired(w http.ResponseWriter, r *http.Request, p params, a *authCtx) *apiError {
	it, _, e := s.hFindScopeItem(a, p["id"])
	if e != nil {
		return e
	}
	writeJSON(w, http.StatusOK, s.hDataRequired(it))
	return nil
}

// ---------- overrides ----------

var hOverrideReasons = map[string]string{"exempt": "Exempt (exemption order or notification)", "not_applicable_in_fact": "Not applicable in fact",
	"closed": "Establishment closed or not operating", "under_dispute": "Under dispute with the authority", "other": "Other"}

func (s *Server) hCheckEvidenceRef(a *authCtx, id string) *apiError {
	if id == "" {
		return nil
	}
	ev, err := s.repo.RecordEvidence(a.Org.ID, id)
	if err != nil {
		return errf(http.StatusUnprocessableEntity, "unknown_evidence", "evidence_id is not an uploaded file of this organisation")
	}
	if ev.LocationID != "" && !a.inScope(ev.LocationID) {
		return errOutOfScope
	}
	return nil
}

func (s *Server) hHandleListOverrides(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	limit, offset, e := hPageParams(r)
	if e != nil {
		return e
	}
	list, err := s.repo.ListScopeOverrides(a.Org.ID)
	if err != nil {
		return repoErr(err)
	}
	out := []ScopeOverride{}
	for _, o := range list {
		if a.inScope(o.LocationID) {
			out = append(out, o)
		}
	}
	page, next := hPage(out, limit, offset)
	writeJSON(w, http.StatusOK, map[string]any{"items": page, "next_offset": next, "total": len(out), "reasons": hOverrideReasons})
	return nil
}

func (s *Server) hHandleCreateOverride(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	var in struct {
		ItemID     string `json:"item_id"`
		Action     string `json:"action"`
		Reason     string `json:"reason"`
		Notes      string `json:"notes"`
		EvidenceID string `json:"evidence_id"`
	}
	if e := decodeJSON(r, &in); e != nil {
		return e
	}
	in.Notes = strings.TrimSpace(in.Notes)
	if in.Action != "hold" && in.Action != "exclude" {
		return errf(http.StatusBadRequest, "invalid_action", "action must be hold or exclude")
	}
	if _, ok := hOverrideReasons[in.Reason]; !ok {
		return errf(http.StatusBadRequest, "reason_required", "choose a reason")
	}
	if in.Notes == "" || len(in.Notes) > 2000 {
		return errf(http.StatusBadRequest, "notes_required", "notes are required (at most 2000 characters)")
	}
	// Evidence is mandatory for every exclusion and for a hold on an exemption.
	if in.EvidenceID == "" && (in.Action == "exclude" || in.Reason == "exempt") {
		return errf(http.StatusUnprocessableEntity, "evidence_required", "attach evidence (upload it first) to %s this obligation", in.Action)
	}
	if e := s.hCheckEvidenceRef(a, in.EvidenceID); e != nil {
		return e
	}
	it, _, e := s.hFindScopeItem(a, in.ItemID)
	if e != nil {
		return e
	}
	if _, ok := s.hActiveOverrides(a.Org.ID)[it.Key]; ok {
		return errf(http.StatusConflict, "already_overridden", "this obligation already has an active override; revoke it first")
	}
	now := s.now()
	o := ScopeOverride{ID: newID("sov_"), OrgID: a.Org.ID, ItemKey: it.Key, ObligationKey: it.ObligationKey, LocationID: it.LocationID, FormatID: it.FormatID,
		Name: it.Name + " — " + it.LocationName, Action: in.Action, Reason: in.Reason, Notes: in.Notes, EvidenceID: in.EvidenceID, Status: "active",
		CreatedBy: a.User.ID, CreatedAt: now, History: []ScopeHistoryEntry{{At: now, By: a.User.ID, ByName: a.User.Name, Action: in.Action, Note: in.Notes}}}
	if err := s.repo.PutScopeOverride(o); err != nil {
		return repoErr(err)
	}
	s.auditSystem(a.Org.ID, "scope.override."+in.Action, o.ID, it.Name+" @ "+it.LocationName+": "+in.Reason)
	writeJSON(w, http.StatusCreated, o)
	return nil
}

func (s *Server) hHandleRevokeOverride(w http.ResponseWriter, r *http.Request, p params, a *authCtx) *apiError {
	var in struct {
		Note string `json:"note"`
	}
	if e := decodeJSON(r, &in); e != nil {
		return e
	}
	in.Note = strings.TrimSpace(in.Note)
	if in.Note == "" || len(in.Note) > 1000 {
		return errf(http.StatusBadRequest, "note_required", "say why the override is revoked")
	}
	o, err := s.repo.ScopeOverride(a.Org.ID, p["id"])
	if err != nil {
		return repoErr(err)
	}
	if !a.inScope(o.LocationID) {
		return errNotFoundAPI
	}
	if o.Status != "active" {
		return errf(http.StatusConflict, "not_active", "the override is already revoked")
	}
	now := s.now()
	o.Status, o.RevokedBy, o.RevokedAt = "revoked", a.User.ID, &now
	o.History = append(o.History, ScopeHistoryEntry{At: now, By: a.User.ID, ByName: a.User.Name, Action: "revoked", Note: in.Note})
	if err := s.repo.PutScopeOverride(o); err != nil {
		return repoErr(err)
	}
	s.auditSystem(a.Org.ID, "scope.override.revoke", o.ID, in.Note)
	writeJSON(w, http.StatusOK, o)
	return nil
}

// ---------- change requests ----------

var hRequestKinds = map[string]string{"should_not_apply": "Should not apply to this location", "should_apply": "Should apply (currently excluded or not applicable)",
	"details_wrong": "Details are wrong (form, frequency, authority)"}

func (s *Server) hHandleListScopeRequests(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	limit, offset, e := hPageParams(r)
	if e != nil {
		return e
	}
	list, err := s.repo.ListScopeRequests(a.Org.ID)
	if err != nil {
		return repoErr(err)
	}
	out := []ScopeChangeRequest{}
	for _, x := range list {
		if a.inScope(x.LocationID) {
			out = append(out, x)
		}
	}
	page, next := hPage(out, limit, offset)
	writeJSON(w, http.StatusOK, map[string]any{"items": page, "next_offset": next, "total": len(out), "kinds": hRequestKinds, "can_review": a.can("scope.review")})
	return nil
}

func (s *Server) hHandleCreateScopeRequest(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	var in struct {
		ItemID     string `json:"item_id"`
		Kind       string `json:"kind"`
		Message    string `json:"message"`
		EvidenceID string `json:"evidence_id"`
	}
	if e := decodeJSON(r, &in); e != nil {
		return e
	}
	in.Message = strings.TrimSpace(in.Message)
	if _, ok := hRequestKinds[in.Kind]; !ok {
		return errf(http.StatusBadRequest, "invalid_kind", "kind must be should_not_apply, should_apply or details_wrong")
	}
	if in.Message == "" || len(in.Message) > 2000 {
		return errf(http.StatusBadRequest, "message_required", "describe the dispute (at most 2000 characters)")
	}
	if e := s.hCheckEvidenceRef(a, in.EvidenceID); e != nil {
		return e
	}
	it, _, e := s.hFindScopeItem(a, in.ItemID)
	if e != nil {
		return e
	}
	now := s.now()
	c := ScopeChangeRequest{ID: newID("scr_"), OrgID: a.Org.ID, ItemKey: it.Key, ObligationKey: it.ObligationKey, LocationID: it.LocationID,
		Name: it.Name + " — " + it.LocationName, Kind: in.Kind, Message: in.Message, EvidenceID: in.EvidenceID, Status: "open", CreatedBy: a.User.ID, CreatedAt: now,
		History: []ScopeHistoryEntry{{At: now, By: a.User.ID, ByName: a.User.Name, Action: "opened", Note: in.Message}}}
	if err := s.repo.PutScopeRequest(c); err != nil {
		return repoErr(err)
	}
	writeJSON(w, http.StatusCreated, c)
	return nil
}

func (s *Server) hHandleWithdrawScopeRequest(w http.ResponseWriter, r *http.Request, p params, a *authCtx) *apiError {
	c, err := s.repo.ScopeRequest(a.Org.ID, p["id"])
	if err != nil || !a.inScope(c.LocationID) {
		return errNotFoundAPI
	}
	if c.Status != "open" && c.Status != "under_review" {
		return errf(http.StatusConflict, "closed", "the request is already %s", c.Status)
	}
	if c.CreatedBy != a.User.ID && !a.Role.Admin {
		return errf(http.StatusForbidden, "not_owner", "only the person who raised it or an administrator can withdraw it")
	}
	c.Status = "withdrawn"
	c.History = append(c.History, ScopeHistoryEntry{At: s.now(), By: a.User.ID, ByName: a.User.Name, Action: "withdrawn"})
	if err := s.repo.PutScopeRequest(c); err != nil {
		return repoErr(err)
	}
	writeJSON(w, http.StatusOK, c)
	return nil
}

// hHandleDecideScopeRequest is the Karma review (OPS-SCOPE-01). Accepting a
// "should not apply" request creates an exclusion override bound to the
// request's evidence; accepting "should apply" revokes an active override.
func (s *Server) hHandleDecideScopeRequest(w http.ResponseWriter, r *http.Request, p params, a *authCtx) *apiError {
	var in struct {
		Status string `json:"status"`
		Note   string `json:"note"`
	}
	if e := decodeJSON(r, &in); e != nil {
		return e
	}
	in.Note = strings.TrimSpace(in.Note)
	if in.Status != "under_review" && in.Status != "accepted" && in.Status != "rejected" {
		return errf(http.StatusBadRequest, "invalid_status", "status must be under_review, accepted or rejected")
	}
	if in.Status != "under_review" && in.Note == "" {
		return errf(http.StatusBadRequest, "note_required", "a decision needs a note")
	}
	c, err := s.repo.ScopeRequest(a.Org.ID, p["id"])
	if err != nil || !a.inScope(c.LocationID) {
		return errNotFoundAPI
	}
	if c.Status != "open" && c.Status != "under_review" {
		return errf(http.StatusConflict, "closed", "the request is already %s", c.Status)
	}
	if c.CreatedBy == a.User.ID {
		return errf(http.StatusForbidden, "own_request", "a request cannot be decided by the person who raised it")
	}
	now := s.now()
	if in.Status == "accepted" {
		ovr := s.hActiveOverrides(a.Org.ID)
		switch c.Kind {
		case "should_not_apply":
			if _, ok := ovr[c.ItemKey]; !ok {
				fmtID := ""
				if v, ok, _ := s.hLatestScope(a); ok {
					for _, it := range v.Items {
						if it.Key == c.ItemKey {
							fmtID = it.FormatID
						}
					}
				}
				o := ScopeOverride{ID: newID("sov_"), OrgID: a.Org.ID, ItemKey: c.ItemKey, ObligationKey: c.ObligationKey, LocationID: c.LocationID, FormatID: fmtID,
					Name: c.Name, Action: "exclude", Reason: "not_applicable_in_fact", Notes: "Accepted scope change request " + c.ID + ": " + in.Note,
					EvidenceID: c.EvidenceID, Status: "active", CreatedBy: a.User.ID, CreatedAt: now,
					History: []ScopeHistoryEntry{{At: now, By: a.User.ID, ByName: a.User.Name, Action: "exclude", Note: "from request " + c.ID}}}
				if err := s.repo.PutScopeOverride(o); err != nil {
					return repoErr(err)
				}
				c.OverrideID = o.ID
			}
		case "should_apply":
			if o, ok := ovr[c.ItemKey]; ok {
				o.Status, o.RevokedBy, o.RevokedAt = "revoked", a.User.ID, &now
				o.History = append(o.History, ScopeHistoryEntry{At: now, By: a.User.ID, ByName: a.User.Name, Action: "revoked", Note: "accepted request " + c.ID})
				if err := s.repo.PutScopeOverride(o); err != nil {
					return repoErr(err)
				}
				c.OverrideID = o.ID
			}
		}
	}
	c.Status = in.Status
	if in.Status != "under_review" {
		c.DecidedBy, c.DecidedAt, c.Decision = a.User.ID, &now, in.Note
	}
	c.History = append(c.History, ScopeHistoryEntry{At: now, By: a.User.ID, ByName: a.User.Name, Action: in.Status, Note: in.Note})
	if err := s.repo.PutScopeRequest(c); err != nil {
		return repoErr(err)
	}
	s.auditSystem(a.Org.ID, "scope.request."+in.Status, c.ID, in.Note)
	writeJSON(w, http.StatusOK, c)
	return nil
}

// ---------- CL-RUN-03 applicability config ----------

// hRunRow reports whether a scope item is a row of the run applicability
// config: the Config_Applicability sheet is keyed by register, so returns and
// maintain-only records are decided in their own screens.
func hRunRow(a *authCtx, it ScopeItem, locs map[string]bool) bool {
	if it.ItemType != "register" || !a.inScope(it.LocationID) || (len(locs) > 0 && !locs[it.LocationID]) {
		return false
	}
	return it.Status != "not_applicable" && it.Status != "superseded"
}

func (s *Server) hHandleRunApplicability(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	v, ok, e := s.hLatestScope(a)
	if e != nil {
		return e
	}
	if !ok {
		writeJSON(w, http.StatusOK, map[string]any{"version": nil, "rows": []any{}})
		return nil
	}
	ovr := s.hActiveOverrides(a.Org.ID)
	want := map[string]bool{}
	for _, id := range strings.Split(r.URL.Query().Get("location_ids"), ",") {
		if id != "" {
			want[id] = true
		}
	}
	rows := []map[string]any{}
	for _, it := range v.Items {
		if !hRunRow(a, it, want) {
			continue
		}
		row := map[string]any{"item_id": it.ID, "location_id": it.LocationID, "location_name": it.LocationName, "register_key": it.ObligationKey,
			"state_scope": it.StateScope, "applicable_act": it.Act, "act_code": it.ActCode, "register_name": it.Name, "form_id": it.FormID,
			"appropriate_government": it.AppropriateGovernment, "establishment_type_inferred": strings.Join(v.Inputs.PerLocation[it.LocationID].EstablishmentType, "/"),
			"scenario_type_inferred": strings.Join(v.Inputs.PerLocation[it.LocationID].Scenarios, ", "), "frequency": it.Frequency, "format_type": it.FormatType,
			"maintained_by": it.MaintainedBy, "sla_days": it.SLADays, "retention_period": it.Retention, "labour_code_ready": it.LabourCodeReady,
			"auto_generation_pro": it.AutoGeneration, "template_status": map[string]string{"mapped": "HIGH", "not_found": "NOT_FOUND"}[it.TemplateStatus],
			"template_file": it.FormatID, "data_domains_required": it.Domains, "remarks": it.Remarks, "effective_from": v.Period, "effective_to": "",
			"item_type": it.ItemType, "status": it.Status, "format_id": it.FormatID}
		if o, ok := ovr[it.Key]; ok {
			row["override"] = o.Action
		}
		rows = append(rows, row)
	}
	writeJSON(w, http.StatusOK, map[string]any{"version": hVersionMeta(v), "rows": rows, "reasons": hOverrideReasons})
	return nil
}

func (s *Server) hHandleFinalizeApplicability(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	var in struct {
		ScopeVersionID string   `json:"scope_version_id"`
		LocationIDs    []string `json:"location_ids"`
		Include        []string `json:"include"`
		Exclude        []struct {
			ItemID     string `json:"item_id"`
			Reason     string `json:"reason"`
			Notes      string `json:"notes"`
			EvidenceID string `json:"evidence_id"`
		} `json:"exclude"`
	}
	if e := decodeJSON(r, &in); e != nil {
		return e
	}
	v, ok, e := s.hLatestScope(a)
	if e != nil {
		return e
	}
	if !ok || (in.ScopeVersionID != "" && in.ScopeVersionID != v.ID) {
		return errf(http.StatusConflict, "stale_scope", "the scope changed; reload the applicability config")
	}
	for _, id := range in.LocationIDs {
		if !a.inScope(id) {
			return errOutOfScope
		}
	}
	inc := map[string]bool{}
	for _, id := range in.Include {
		inc[id] = true
	}
	exc := map[string]ScopeRunExclusion{}
	for _, x := range in.Exclude {
		x.Notes = strings.TrimSpace(x.Notes)
		if _, ok := hOverrideReasons[x.Reason]; !ok || x.Notes == "" {
			return errf(http.StatusBadRequest, "reason_required", "each exclusion needs a reason and notes")
		}
		if x.Reason == "exempt" && x.EvidenceID == "" {
			return errf(http.StatusUnprocessableEntity, "evidence_required", "an exemption needs an evidence attachment")
		}
		if e := s.hCheckEvidenceRef(a, x.EvidenceID); e != nil {
			return e
		}
		exc[x.ItemID] = ScopeRunExclusion{Reason: x.Reason, Notes: x.Notes, EvidenceID: x.EvidenceID}
	}
	ovr := s.hActiveOverrides(a.Org.ID)
	locSet := map[string]bool{}
	for _, id := range in.LocationIDs {
		locSet[id] = true
	}
	ra := ScopeRunApplicability{ID: newID("rap_"), OrgID: a.Org.ID, ScopeVersionID: v.ID, Period: v.Period, LocationIDs: in.LocationIDs,
		Included: []string{}, Excluded: []ScopeRunExclusion{}, FormatIDs: []string{}, FinalizedBy: a.User.ID, FinalizedAt: s.now(), Counts: map[string]int{}}
	var unresolved []string
	fmts := map[string]bool{}
	for _, it := range v.Items {
		if !hRunRow(a, it, locSet) {
			continue
		}
		if _, held := ovr[it.Key]; held {
			ra.Counts["overridden"]++
			continue
		}
		if x, ok := exc[it.ID]; ok {
			x.ItemKey = it.Key
			ra.Excluded = append(ra.Excluded, x)
			continue
		}
		if it.Status == "applicable" || inc[it.ID] {
			ra.Included = append(ra.Included, it.Key)
			if it.FormatID != "" && it.ItemType == "register" && !fmts[it.FormatID] {
				fmts[it.FormatID] = true
				ra.FormatIDs = append(ra.FormatIDs, it.FormatID)
			}
			continue
		}
		unresolved = append(unresolved, it.ID)
	}
	if len(unresolved) > 0 {
		return &apiError{Status: http.StatusUnprocessableEntity, Code: "unresolved_rows", Msg: fmt.Sprintf("%d row(s) need a decision: include or exclude them", len(unresolved)),
			Extra: map[string]any{"item_ids": unresolved}}
	}
	sort.Strings(ra.FormatIDs)
	ra.Counts["included"], ra.Counts["excluded"], ra.Counts["formats"] = len(ra.Included), len(ra.Excluded), len(ra.FormatIDs)
	if err := s.repo.PutScopeRunApplicability(ra); err != nil {
		return repoErr(err)
	}
	writeJSON(w, http.StatusCreated, ra)
	return nil
}

func (s *Server) hHandleListRunApplicability(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	list, err := s.repo.ListScopeRunApplicability(a.Org.ID)
	if err != nil {
		return repoErr(err)
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": list})
	return nil
}
