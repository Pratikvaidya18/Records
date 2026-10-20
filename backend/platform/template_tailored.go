// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

// Tailored input template (workstream T). The complete input template carries
// every column any register might print; most clients need a small part of
// it. For a scope (entity, locations, period range, optional Acts, inspection
// type or preset, plan tier) the requirement engine resolves the registers
// and returns that apply (the same Resolve the bundle uses, with scope
// overrides applied), maps every column binding of those formats to the input
// column that supplies it, adds the columns the validation rules of the tier
// read, and classifies each column:
//
//   required     some applicable output cannot be produced without it
//   conditional  needed only for some employees or events (leavers, PF
//                members, overtime, fines, accidents, maternity, bonus …)
//   optional     read only by a validation check at the chosen tier
//
// Header names stay the canonical input names, so a tailored workbook uploads
// through the unchanged parser (parseUpload).

import (
	"encoding/json"
	"fmt"
	"net/http"
	"sort"
	"strconv"
	"strings"

	"interim-registers/compliance"
	"interim-registers/library"
	"interim-registers/workforce"
)

// tplScopeIn is the scope a tailored template is built for.
type tplScopeIn struct {
	EntityID    string   `json:"entity_id,omitempty"`
	LocationIDs []string `json:"location_ids,omitempty"`
	Period      string   `json:"period,omitempty"` // shorthand for period_from = period_to
	PeriodFrom  string   `json:"period_from,omitempty"`
	PeriodTo    string   `json:"period_to,omitempty"`
	ActCodes    []string `json:"act_codes,omitempty"`
	Inspection  string   `json:"inspection,omitempty"`
	Preset      string   `json:"preset,omitempty"`
	FormatIDs   []string `json:"format_ids,omitempty"`
	Tier        string   `json:"tier,omitempty"`
	DatasetID   string   `json:"dataset_id,omitempty"` // upload check only
}

// tplPresets are the quick-bundle presets a template can be built for.
var tplPresets = map[string]struct {
	Label      string
	Inspection string
	Acts       []string
}{
	"labour":  {"Labour inspection (registers under the labour laws)", "labour", nil},
	"factory": {"Factory inspection", "factory", nil},
	"clra":    {"Contract labour (CLRA) registers", "", []string{"clra"}},
	"pf":      {"PF inspection", "pf", nil},
	"esi":     {"ESI inspection", "esi", nil},
	"pt_lwf":  {"Professional tax and labour welfare fund", "", []string{"pt", "lwf"}},
	"bocw":    {"Building and construction (BOCW) inspection", "bocw", nil},
}

var tplActShort = map[string]string{"se": "S&E", "factories": "Factories", "clra": "CLRA", "mw": "Minimum Wages", "pow": "Payment of Wages",
	"er": "Equal Remuneration", "mb": "Maternity Benefit", "bonus": "Bonus", "pf": "EPF", "esi": "ESI", "pt": "PT", "lwf": "LWF", "bocw": "BOCW",
	"ismw": "Inter-State Migrant Workmen", "code_wages": "Code on Wages", "code_ss": "SS Code", "code_oshwc": "OSH Code", "code_ir": "IR Code",
	"gratuity": "Gratuity", "pg": "Gratuity"}

// tplEventSheets are filled only when the event happened.
var tplEventSheets = map[string]string{
	"Events":    "Fill only if a fine, a deduction for damage or loss, or an advance happened in the month.",
	"Accidents": "Fill only if an accident happened.",
	"Maternity": "Fill only for a woman employee claiming maternity benefit.",
	"Bonus":     "Fill only in the month the annual bonus is paid.",
}

// tplConditional are columns needed only for some employees or months, with
// the plain-words condition shown in the README.
var tplConditional = func() map[string]string {
	m := map[string]string{
		"Employees.dol": "only for employees who left", "Employees.termination_reason": "only for employees who left",
		"Employees.uan": "only for PF members", "Employees.pf_no": "only for PF members", "Employees.pension_scheme": "only for PF members",
		"Employees.esi_no": "only for ESI-covered employees", "Employees.contractor": "only for contract workers",
		"Monthly.ot_hours": "only when overtime was worked", "Monthly.ot_rate": "only when overtime was worked",
		"Monthly.ot_dates": "only when overtime was worked", "Monthly.ot_extent": "only when overtime was worked",
		"Monthly.ot_payment_date": "only when overtime was worked", "Monthly.earn_ot_wages": "only when overtime was worked",
		"Monthly.units_worked": "only for piece-rated workers", "Monthly.tour_details": "only for employees on tour",
		"Monthly.deduct_advance": "only when an advance is recovered", "Monthly.deduct_fines": "only when a fine is recovered",
		"Monthly.deduct_damage": "only when a damage or loss is recovered", "Monthly.leave_ml": "only for women on maternity leave",
		"Monthly.earn_maternity_benefit": "only for women on maternity benefit",
		"Locations.principal_employer":   "only for contractor sites", "Locations.contractor": "only for contractor sites",
		"Monthly.remarks": "only when there is a remark to record",
	}
	for _, f := range []string{"home_state", "home_district", "recruitment_date", "displacement_date", "displacement_allowance", "displacement_paid_date",
		"journey_from", "journey_to", "journey_mode", "journey_outward_fare", "journey_return_fare", "journey_allowance", "journey_paid_date"} {
		m["Employees."+f] = "only for inter-State migrant workers"
	}
	for _, k := range workforce.EarningKeys {
		if _, set := m["Monthly.earn_"+k]; !set && k != "basic" {
			m["Monthly.earn_"+k] = "only if this component is paid"
		}
	}
	for _, k := range workforce.DeductionKeys {
		if _, set := m["Monthly.deduct_"+k]; !set {
			m["Monthly.deduct_"+k] = "only if this deduction is made"
		}
	}
	return m
}()

// tplMigrantCols are read by checks only when inter-State migrant workmen
// outputs apply.
var tplMigrantCols = map[string]bool{"home_state": true, "home_district": true, "recruitment_date": true, "displacement_date": true,
	"displacement_allowance": true, "displacement_paid_date": true, "journey_from": true, "journey_to": true, "journey_mode": true,
	"journey_outward_fare": true, "journey_return_fare": true, "journey_allowance": true, "journey_paid_date": true}

// tplRuleActs gates rule families on the Acts whose outputs apply: a PF check
// does not ask for PF columns when no PF output is in scope.
var tplRuleActs = map[string][]string{
	"contract_labour": {"clra"}, "migrant": {"ismw"}, "maternity": {"mb", "code_ss"}, "bonus": {"bonus", "code_wages"},
	"pf_epf": {"pf", "code_ss"}, "esi": {"esi", "code_ss"}, "professional_tax": {"pt"}, "lwf": {"lwf"}, "gratuity": {"gratuity", "pg", "code_ss"},
}

type tplColRef struct{ Sheet, Col string }

func (r tplColRef) key() string { return r.Sheet + "." + r.Col }

// tplField is one input column of a tailored template.
type tplField struct {
	Sheet     string   `json:"sheet"`
	Column    string   `json:"column"`
	Label     string   `json:"label"`
	Help      string   `json:"help"`
	Class     string   `json:"class"` // required | conditional | optional
	Condition string   `json:"condition,omitempty"`
	Key       bool     `json:"key,omitempty"` // identifies the row for the upload
	NeededBy  []string `json:"needed_by"`     // output labels
	CheckedBy []string `json:"checked_by,omitempty"`
	Bindings  []string `json:"bindings,omitempty"`
	order     int
}

type tplForm struct {
	FormatID  string   `json:"format_id"`
	Label     string   `json:"label"`
	Title     string   `json:"title"`
	Act       string   `json:"act"`
	ActCode   string   `json:"act_code"`
	State     string   `json:"state"`
	Kind      string   `json:"kind"`
	Locations []string `json:"location_ids"`
	Columns   []string `json:"columns"` // sheet.column keys this output reads
}

type tplSkipped struct {
	FormatID   string `json:"format_id"`
	Label      string `json:"label"`
	LocationID string `json:"location_id"`
	State      string `json:"state"`
	Reason     string `json:"reason"`
}

type tplSheet struct {
	Name      string     `json:"name"`
	Event     bool       `json:"event"`
	Condition string     `json:"condition,omitempty"`
	Columns   []tplField `json:"columns"`
}

type tplLocField struct {
	Column    string   `json:"column"`
	Label     string   `json:"label"`
	NeededBy  []string `json:"needed_by"`
	MissingAt []string `json:"missing_at"` // location names without the value on their Records record
}

type tplRequirements struct {
	Scope          tplScopeIn           `json:"scope"`
	Tier           string               `json:"tier"`
	Locations      []map[string]string  `json:"locations"`
	Forms          []tplForm            `json:"forms"`
	Skipped        []tplSkipped         `json:"skipped_by_override"`
	Unbound        []tplSkipped         `json:"unbound_layouts"`
	Sheets         []tplSheet           `json:"sheets"`
	LocationFields []tplLocField        `json:"location_fields"`
	Counts         map[string]int       `json:"counts"`
	Presets        []map[string]string  `json:"presets"`
	byKey          map[string]*tplField `json:"-"`
	locs           []workforce.Location `json:"-"`
	formByID       map[string]*tplForm  `json:"-"`
}

// tplBindingCols maps a canonical binding to the input columns that supply
// it. Computed bindings (calc.*, op.*) map to their operands; signatures,
// hand-filled columns and the organisation name need no input column.
func tplBindingCols(b string) []tplColRef {
	emp := func(cs ...string) []tplColRef {
		var out []tplColRef
		for _, c := range cs {
			out = append(out, tplColRef{"Employees", c})
		}
		return out
	}
	mon := func(cs ...string) []tplColRef {
		var out []tplColRef
		for _, c := range cs {
			out = append(out, tplColRef{"Monthly", c})
		}
		return out
	}
	switch {
	case b == "" || b == library.BlankByDesign || strings.HasPrefix(b, "sign.") || b == "org.name":
		return nil
	case strings.HasPrefix(b, "att.day:"):
		return []tplColRef{{"Attendance", "d" + strings.TrimPrefix(b, "att.day:")}}
	case strings.HasPrefix(b, "att.in:"), strings.HasPrefix(b, "att.out:"):
		_, n, _ := strings.Cut(b, ":")
		return []tplColRef{{"Attendance", "t" + n}}
	case strings.HasPrefix(b, "op."):
		op, args, ok := library.ParseOp(b)
		if !ok {
			return nil
		}
		if op == "count" {
			return []tplColRef{{"Attendance", "d1"}}
		}
		var out []tplColRef
		for _, a := range args {
			out = append(out, tplBindingCols(a)...)
		}
		return out
	}
	group, rest, _ := strings.Cut(b, ".")
	switch group {
	case "emp":
		if rest == "code" {
			return emp("employee_code")
		}
		return emp(rest)
	case "month":
		return mon(rest)
	case "earn":
		return mon("earn_" + rest)
	case "deduct":
		return mon("deduct_" + rest)
	case "rate":
		return mon("rate_" + rest)
	case "leave":
		typ, acct, two := strings.Cut(rest, ".")
		if !two {
			return mon("leave_" + strings.ToLower(typ))
		}
		if typ == "EL" {
			return mon("leave_" + acct)
		}
		return mon("leave_" + strings.ToLower(typ) + "_" + acct)
	case "loc":
		if r, ok := strings.CutPrefix(rest, "registrations."); ok {
			return []tplColRef{{"Locations", "reg_" + r}}
		}
		if rest == "name" {
			return []tplColRef{{"Locations", "location_name"}}
		}
		return []tplColRef{{"Locations", rest}}
	case "event":
		parts := strings.Split(rest, ".")
		if len(parts) != 2 {
			return nil
		}
		ev := func(cs ...string) []tplColRef {
			out := []tplColRef{{"Events", "type"}}
			for _, c := range cs {
				out = append(out, tplColRef{"Events", c})
			}
			return out
		}
		switch parts[1] {
		case "type":
			return ev()
		case "date_amount":
			return ev("date", "amount")
		case "particulars_date":
			return ev("particulars", "date")
		}
		return ev(parts[1])
	case "acc":
		if rest == "shift_dept_occupation" {
			return append(emp("department", "designation"), tplColRef{"Accidents", "shift"})
		}
		return []tplColRef{{"Accidents", rest}}
	case "mat":
		comp := map[string][]string{"advance": {"advance_date", "advance_amount"}, "subsequent": {"subsequent_date", "subsequent_amount"},
			"bonus": {"bonus_date", "bonus_amount"}, "leave_s9": {"leave_s9_date", "leave_s9_amount"},
			"leave_s10": {"leave_s10_date", "leave_s10_amount", "leave_s10_period"}}
		var out []tplColRef
		for _, c := range append([]string{}, comp[rest]...) {
			out = append(out, tplColRef{"Maternity", c})
		}
		if len(out) == 0 {
			out = []tplColRef{{"Maternity", rest}}
		}
		return out
	case "bonus":
		return []tplColRef{{"Bonus", rest}}
	case "calc":
		switch rest {
		case "age":
			return emp("dob")
		case "age_sex":
			return emp("dob", "gender")
		case "name_address":
			return emp("name", "address")
		case "count_men", "count_women":
			return emp("gender")
		case "home_state_district":
			return emp("home_state", "home_district")
		case "displacement_paid":
			return emp("displacement_allowance", "displacement_paid_date")
		case "journey_paid":
			return emp("journey_allowance", "journey_paid_date")
		case "total_earnings", "basic_da":
			return mon("earn_basic", "earn_da")
		case "total_deductions":
			return mon("deduct_pf", "deduct_esi", "deduct_pt")
		case "allowances":
			return mon("earn_hra", "earn_conveyance", "earn_special", "earn_other_allowance")
		case "period_wages", "year_salary_wage":
			return mon("gross")
		case "ot_hours_wages":
			return mon("ot_hours", "earn_ot_wages")
		case "year_days_worked", "cal_year_days_worked":
			return mon("days_worked")
		}
	}
	return nil
}

// tplFieldLabels are the builder's plain-language binding labels.
var tplFieldLabels = func() map[string]string {
	m := map[string]string{}
	for _, f := range library.Fields() {
		m[f.Binding] = f.Label
	}
	return m
}()

var tplKeyLabels = map[string]string{"employee_code": "Employee code", "location_name": "Location name", "period": "Wage month (YYYY-MM)",
	"name": "Name of employee", "state": "State", "city": "City", "establishment_types": "Establishment types", "gross": "Gross wages",
	"total_deductions": "Total deductions", "net_paid": "Net wages paid", "type": "Event type", "date": "Date", "amount": "Amount"}

func tplLabel(ref tplColRef, spec colSpec, bindings []string) string {
	for _, b := range bindings {
		if l := tplFieldLabels[b]; l != "" && !strings.HasPrefix(b, "calc.") && !strings.HasPrefix(b, "op.") {
			return l
		}
	}
	if l := tplKeyLabels[ref.Col]; l != "" {
		return l
	}
	s := strings.ReplaceAll(spec.Name, "_", " ")
	return strings.ToUpper(s[:1]) + s[1:]
}

func tplFormLabel(e workforce.FormatEntry) string {
	act := tplActShort[e.ActCode]
	if act == "" {
		act = strings.ToUpper(e.ActCode)
	}
	name := strings.TrimSpace(e.FormCode)
	if name == "" {
		name = tplShortTitle(e.Title)
	}
	return fmt.Sprintf("%s (%s, %s)", name, act, e.State)
}

func tplShortTitle(t string) string {
	t = strings.Join(strings.Fields(t), " ")
	if r := []rune(t); len(r) > 48 {
		return strings.TrimSpace(string(r[:47])) + "…"
	}
	return t
}

// tplUniqueLabels adds the title to labels that two outputs share (Form T
// part I and part II, for example).
func tplUniqueLabels(forms []tplForm) {
	n := map[string]int{}
	for _, f := range forms {
		n[f.Label]++
	}
	for i, f := range forms {
		if n[f.Label] > 1 {
			code, rest, _ := strings.Cut(f.Label, " (")
			forms[i].Label = code + " " + tplShortTitle(f.Title) + " (" + rest
		}
	}
}

func tplAppend(list []string, v string) []string {
	if v == "" || contains(list, v) {
		return list
	}
	return append(list, v)
}

// tplNormalise fills defaults and validates a scope.
func (s *Server) tplNormalise(a *authCtx, in *tplScopeIn) *apiError {
	if in.Period != "" {
		if in.PeriodFrom == "" {
			in.PeriodFrom = in.Period
		}
		if in.PeriodTo == "" {
			in.PeriodTo = in.Period
		}
	}
	if in.PeriodFrom == "" {
		in.PeriodFrom = s.now().Format("2006-01")
	}
	if in.PeriodTo == "" {
		in.PeriodTo = in.PeriodFrom
	}
	if !validPeriod(in.PeriodFrom) || !validPeriod(in.PeriodTo) || in.PeriodFrom > in.PeriodTo {
		return errf(http.StatusBadRequest, "invalid_period", "period_from and period_to must be YYYY-MM, from not after to")
	}
	if len(periodsBetween(in.PeriodFrom, in.PeriodTo)) > 36 {
		return errf(http.StatusBadRequest, "invalid_period", "at most 36 months per template")
	}
	if in.Preset != "" {
		p, ok := tplPresets[in.Preset]
		if !ok {
			return errf(http.StatusBadRequest, "invalid_preset", "unknown preset %q", in.Preset)
		}
		if in.Inspection == "" {
			in.Inspection = p.Inspection
		}
		if len(in.ActCodes) == 0 {
			in.ActCodes = append([]string{}, p.Acts...)
		}
	}
	if !contains(inspections, in.Inspection) {
		return errf(http.StatusBadRequest, "invalid_inspection", "inspection must be one of labour, pf, esi, pt, lwf, factory, bocw or empty")
	}
	for i, c := range in.ActCodes {
		in.ActCodes[i] = strings.ToLower(strings.TrimSpace(c))
	}
	if in.Tier == "" {
		t, _, err := s.effectiveTier(a.Org.ID)
		if err != nil {
			return repoErr(err)
		}
		in.Tier = t
	}
	if !validTier(in.Tier) {
		return errf(http.StatusBadRequest, "invalid_tier", "tier must be free, basic, premium or platinum")
	}
	if len(in.LocationIDs) > 500 || len(in.ActCodes) > 40 || len(in.FormatIDs) > 500 {
		return errf(http.StatusBadRequest, "too_many", "scope lists are limited to 500 locations, 40 Acts and 500 formats")
	}
	return nil
}

// tplScopeLocations returns the scope's locations (entity, explicit list and
// the caller's location scope).
func (s *Server) tplScopeLocations(a *authCtx, in tplScopeIn) ([]workforce.Location, *apiError) {
	locs, e := s.hScopeLocations(a, in.EntityID)
	if e != nil {
		return nil, e
	}
	if len(in.LocationIDs) > 0 {
		byID := map[string]workforce.Location{}
		for _, l := range locs {
			byID[l.ID] = l
		}
		var out []workforce.Location
		for _, id := range in.LocationIDs {
			l, ok := byID[id]
			if !ok {
				return nil, errOutOfScope
			}
			out = append(out, l)
		}
		locs = out
	}
	if len(locs) == 0 {
		return nil, errf(http.StatusUnprocessableEntity, "no_locations", "no locations in this scope: add a location first")
	}
	return locs, nil
}

// tplRequirementsFor computes the requirement set of a scope.
func (s *Server) tplRequirementsFor(a *authCtx, in tplScopeIn) (*tplRequirements, *apiError) {
	if e := s.tplNormalise(a, &in); e != nil {
		return nil, e
	}
	locs, e := s.tplScopeLocations(a, in)
	if e != nil {
		return nil, e
	}
	lib := s.libFor(a.Org.ID)
	for _, id := range in.FormatIDs {
		if _, ok := lib.Get(id); !ok {
			return nil, errf(http.StatusUnprocessableEntity, "unknown_format", "unknown format_id %q", id)
		}
	}
	apps, e := s.resolve(locs, workforce.BundleRequest{PeriodFrom: in.PeriodFrom, PeriodTo: in.PeriodTo, ActCodes: in.ActCodes,
		Inspection: in.Inspection, FormatIDs: in.FormatIDs})
	if e != nil {
		return nil, e
	}
	apps = s.scopeApplyOverrides(a.Org.ID, apps)
	req := &tplRequirements{Scope: in, Tier: in.Tier, Forms: []tplForm{}, Skipped: []tplSkipped{}, Unbound: []tplSkipped{}, LocationFields: []tplLocField{},
		byKey: map[string]*tplField{}, locs: locs, formByID: map[string]*tplForm{}}
	for _, l := range locs {
		req.Locations = append(req.Locations, map[string]string{"id": l.ID, "name": l.Name, "state": l.State, "types": strings.Join(l.EstablishmentTypes, ";")})
	}
	for k, p := range tplPresets {
		req.Presets = append(req.Presets, map[string]string{"id": k, "label": p.Label})
	}
	sort.Slice(req.Presets, func(i, j int) bool { return req.Presets[i]["label"] < req.Presets[j]["label"] })
	skipSeen := map[string]bool{}
	formIdx := map[string]int{}
	for _, ap := range apps {
		ent, ok := lib.Get(ap.FormatID)
		if !ok {
			continue
		}
		if strings.HasSuffix(ap.State, "_by_scope_override") {
			if k := ap.FormatID + "|" + ap.LocationID; !skipSeen[k] {
				skipSeen[k] = true
				req.Skipped = append(req.Skipped, tplSkipped{FormatID: ap.FormatID, Label: tplFormLabel(ent), LocationID: ap.LocationID, State: ap.State, Reason: ap.Reason})
			}
			continue
		}
		if ap.State != "applicable" {
			continue
		}
		if govNoDataBindings(ent) { // gaps PG-17: nothing in the upload can fill it
			if k := ap.FormatID + "|" + ap.LocationID; !skipSeen[k] {
				skipSeen[k] = true
				code, rest, _ := strings.Cut(tplFormLabel(ent), " (")
				req.Unbound = append(req.Unbound, tplSkipped{FormatID: ap.FormatID, Label: code + " " + tplShortTitle(ent.Title) + " (" + rest, LocationID: ap.LocationID, State: "no_data_bindings",
					Reason: "The layout has no data bindings yet; it needs binding in the register builder before it can be produced."})
			}
			continue
		}
		i, seen := formIdx[ent.ID]
		if !seen {
			i = len(req.Forms)
			formIdx[ent.ID] = i
			req.Forms = append(req.Forms, tplForm{FormatID: ent.ID, Label: tplFormLabel(ent), Title: ent.Title, Act: ent.Act, ActCode: ent.ActCode,
				State: ent.State, Kind: ent.Kind, Locations: []string{}, Columns: []string{}})
		}
		f := &req.Forms[i]
		f.Locations = tplAppend(f.Locations, ap.LocationID)
	}
	tplUniqueLabels(req.Forms)
	sort.SliceStable(req.Forms, func(i, j int) bool { return req.Forms[i].Label < req.Forms[j].Label })
	for i := range req.Forms {
		req.formByID[req.Forms[i].FormatID] = &req.Forms[i]
	}
	s.tplCollectFields(req, lib)
	s.tplCollectRuleFields(req)
	s.tplAddKeys(req)
	req.tplBuildSheets()
	return req, nil
}

func (req *tplRequirements) addRef(ref tplColRef, binding, neededBy string) *tplField {
	sh, ok := sheetByName(ref.Sheet)
	if !ok {
		return nil
	}
	idx := sh.col(ref.Col)
	if idx < 0 {
		return nil
	}
	f := req.byKey[ref.key()]
	if f == nil {
		f = &tplField{Sheet: ref.Sheet, Column: ref.Col, Help: sh.Cols[idx].Help, NeededBy: []string{}, order: idx}
		req.byKey[ref.key()] = f
	}
	f.Bindings = tplAppend(f.Bindings, binding)
	f.NeededBy = tplAppend(f.NeededBy, neededBy)
	return f
}

func (s *Server) tplCollectFields(req *tplRequirements, lib workforce.Library) {
	for i := range req.Forms {
		form := &req.Forms[i]
		ent, _ := lib.Get(form.FormatID)
		var bindings []string
		for _, c := range ent.Columns {
			bindings = append(bindings, c.Binding)
		}
		for _, h := range ent.HeaderFields {
			bindings = append(bindings, h.Binding)
		}
		for _, b := range bindings {
			refs := tplBindingCols(b)
			// a daily attendance column needs the whole month's day columns
			if len(refs) == 1 && refs[0].Sheet == "Attendance" {
				prefix := refs[0].Col[:1]
				refs = nil
				for d := 1; d <= 31; d++ {
					refs = append(refs, tplColRef{"Attendance", fmt.Sprintf("%s%d", prefix, d)})
				}
			}
			for _, ref := range refs {
				if f := req.addRef(ref, b, form.Label); f != nil {
					form.Columns = tplAppend(form.Columns, ref.key())
				}
			}
		}
	}
}

// tplRuleApplies reports whether a validation rule runs for the scope.
func tplRuleApplies(r compliance.Rule, tier string, locs []workforce.Location, acts map[string]bool) bool {
	if !r.Flags.Active || r.ImplementationStatus != "implemented" || tierRank[r.Tier] > tierRank[tier] {
		return false
	}
	if need, ok := tplRuleActs[r.Family]; ok {
		hit := false
		for _, a := range need {
			hit = hit || acts[a]
		}
		if !hit {
			return false
		}
	}
	types := map[string]bool{}
	states := map[string]bool{}
	for _, l := range locs {
		for _, t := range l.EstablishmentTypes {
			types[t] = true
		}
		states[strings.ToLower(l.State)] = true
	}
	if et, ok := r.AppliesWhen["establishment_types"].([]any); ok && len(et) > 0 {
		hit := false
		for _, t := range et {
			hit = hit || types[fmt.Sprint(t)]
		}
		if !hit {
			return false
		}
	}
	if st, ok := r.AppliesWhen["state_scope"].(string); ok && st != "" && !strings.EqualFold(st, "ALL") && !states[strings.ToLower(st)] {
		return false
	}
	if act, ok := r.AppliesWhen["act_scope"].(string); ok && strings.Contains(strings.ToLower(act), "factor") && !types["factory"] {
		return false
	}
	return true
}

// tplCollectRuleFields adds the columns the tier's validation checks read.
// Event sheets are never added for a check alone: a check of accident data
// only runs when accident data exists.
func (s *Server) tplCollectRuleFields(req *tplRequirements) {
	acts := map[string]bool{}
	for _, f := range req.Forms {
		acts[f.ActCode] = true
	}
	if len(req.Forms) == 0 {
		return
	}
	sheetUsed := map[string]bool{"Employees": true, "Monthly": true}
	for _, f := range req.byKey {
		sheetUsed[f.Sheet] = true
	}
	for _, r := range compliance.Rules().Rules {
		if !tplRuleApplies(r, req.Tier, req.locs, acts) {
			continue
		}
		for _, in := range r.Inputs {
			if strings.ContainsAny(in, "*<> ") || strings.HasPrefix(in, "loc.") || strings.HasPrefix(in, "att.") {
				continue
			}
			for _, ref := range tplBindingCols(in) {
				if !sheetUsed[ref.Sheet] || tplEventSheets[ref.Sheet] != "" && req.byKey[ref.key()] == nil {
					continue
				}
				if ref.Sheet == "Employees" && tplMigrantCols[ref.Col] && !acts["ismw"] && req.byKey[ref.key()] == nil {
					continue
				}
				f := req.byKey[ref.key()]
				if f == nil {
					f = req.addRef(ref, in, "")
					if f == nil {
						continue
					}
					f.NeededBy = []string{}
				}
				f.CheckedBy = tplAppend(f.CheckedBy, r.ID)
			}
		}
	}
}

// tplAddKeys adds the columns the upload parser needs to identify a row.
func (s *Server) tplAddKeys(req *tplRequirements) {
	used := map[string]bool{"Locations": true, "Employees": true}
	for _, f := range req.byKey {
		used[f.Sheet] = true
	}
	hasContractorSite := false
	for _, l := range req.locs {
		hasContractorSite = hasContractorSite || contains(l.EstablishmentTypes, "contractor_site")
	}
	for _, sh := range inputSheets {
		if !used[sh.Name] {
			continue
		}
		for i, c := range sh.Cols {
			key := c.Req == "required" || (sh.Name == "Locations" && hasContractorSite && (c.Name == "principal_employer" || c.Name == "contractor"))
			if !key {
				continue
			}
			f := req.byKey[sh.Name+"."+c.Name]
			if f == nil {
				f = &tplField{Sheet: sh.Name, Column: c.Name, Help: c.Help, NeededBy: []string{}, order: i}
				req.byKey[sh.Name+"."+c.Name] = f
			}
			f.Key = true
		}
	}
}

func tplClassRank(f tplField) int {
	switch {
	case f.Key:
		return 0
	case f.Class == "required":
		return 1
	case f.Class == "conditional":
		return 2
	}
	return 3
}

func (req *tplRequirements) tplBuildSheets() {
	bySheet := map[string][]tplField{}
	for _, f := range req.byKey {
		sh, _ := sheetByName(f.Sheet)
		spec := sh.Cols[sh.col(f.Column)]
		f.Label = tplLabel(tplColRef{f.Sheet, f.Column}, spec, f.Bindings)
		switch {
		case tplEventSheets[f.Sheet] != "":
			f.Class, f.Condition = "conditional", "fill only if this happened"
		case len(f.NeededBy) == 0 && !f.Key:
			f.Class = "optional"
		case tplConditional[f.Sheet+"."+f.Column] != "" && !f.Key:
			f.Class, f.Condition = "conditional", tplConditional[f.Sheet+"."+f.Column]
		default:
			f.Class = "required"
		}
		if f.Key && len(f.NeededBy) == 0 {
			f.NeededBy = []string{"Records upload (identifies the row)"}
		}
		bySheet[f.Sheet] = append(bySheet[f.Sheet], *f)
	}
	req.Sheets = []tplSheet{}
	counts := map[string]int{"columns": 0, "required": 0, "conditional": 0, "optional": 0, "key": 0, "forms": len(req.Forms),
		"complete_columns": tplCompleteColumns(), "sheets": 0, "locations": len(req.locs)}
	for _, sh := range inputSheets {
		cols := bySheet[sh.Name]
		if len(cols) == 0 {
			continue
		}
		sort.SliceStable(cols, func(i, j int) bool {
			ri, rj := tplClassRank(cols[i]), tplClassRank(cols[j])
			if ri != rj {
				return ri < rj
			}
			return cols[i].order < cols[j].order
		})
		ts := tplSheet{Name: sh.Name, Columns: cols}
		if c := tplEventSheets[sh.Name]; c != "" {
			ts.Event, ts.Condition = true, c
		}
		req.Sheets = append(req.Sheets, ts)
		counts["sheets"]++
		for _, c := range cols {
			counts["columns"]++
			if c.Key && c.Class == "required" {
				counts["key"]++ // row keys are counted apart from the required facts
				continue
			}
			counts[c.Class]++
		}
	}
	req.Counts = counts
	// location record fields: kept on the Records location, listed with the
	// locations that lack them
	for _, ts := range req.Sheets {
		if ts.Name != "Locations" {
			continue
		}
		for _, c := range ts.Columns {
			if len(c.Bindings) == 0 {
				continue
			}
			lf := tplLocField{Column: c.Column, Label: c.Label, NeededBy: c.NeededBy, MissingAt: []string{}}
			for _, l := range req.locs {
				if tplLocValue(l, c.Column) == "" && (c.Class == "required" || tplLocTypeNeeds(l, c.Column)) {
					lf.MissingAt = append(lf.MissingAt, l.Name)
				}
			}
			req.LocationFields = append(req.LocationFields, lf)
		}
	}
}

func tplLocTypeNeeds(l workforce.Location, col string) bool {
	return (col == "principal_employer" || col == "contractor") && contains(l.EstablishmentTypes, "contractor_site")
}

func tplLocValue(l workforce.Location, col string) string {
	switch col {
	case "location_name":
		return l.Name
	case "state":
		return l.State
	case "city":
		return l.City
	case "address":
		return l.Address
	case "zone":
		return l.Zone
	case "pin":
		return l.PIN
	case "establishment_types":
		return strings.Join(l.EstablishmentTypes, ";")
	case "principal_employer":
		return l.PrincipalEmployer
	case "contractor":
		return l.Contractor
	case "nature_of_work":
		return l.NatureOfWork
	case "manager_name":
		return l.ManagerName
	case "headcount":
		if l.Headcount > 0 {
			return fmt.Sprint(l.Headcount)
		}
		return ""
	}
	if r, ok := strings.CutPrefix(col, "reg_"); ok {
		return l.Registrations[r]
	}
	return ""
}

// tplCompleteColumns counts the columns of the complete template's data
// sheets (notices sheets excluded).
func tplCompleteColumns() int {
	n := 0
	for _, sh := range inputSheets {
		n += len(sh.Cols)
	}
	return n
}

// tplWorkbook writes the tailored workbook: the needed sheets and columns,
// required first, Locations pre-filled with the scope's locations, one example
// row per data sheet, and a README that says what each column is needed for.
func tplWorkbook(req *tplRequirements) ([]byte, error) {
	firstLoc, period := "", req.Scope.PeriodFrom
	if len(req.locs) > 0 {
		firstLoc = req.locs[0].Name
	}
	readme := [][]string{
		{"Records input template, tailored to your scope"},
		{fmt.Sprintf("Scope: %d location(s), %s to %s, %s checks. You need to fill %d columns for %d registers and returns; %d more only when they apply; %d optional (checks only).",
			len(req.locs), req.Scope.PeriodFrom, req.Scope.PeriodTo, req.Tier, req.Counts["key"]+req.Counts["required"], len(req.Forms),
			req.Counts["conditional"], req.Counts["optional"])},
		{"Row 1 holds the column names: do not rename them. Row 2 of each data sheet is an EXAMPLE row: overwrite or delete it. Locations is pre-filled with your locations."},
		{"Columns are ordered: row keys first, then required, then conditional (fill only when it applies), then optional (used only by checks)."},
		{"Sheets marked 'fill only if this happened' can be left empty or deleted when nothing happened in the period."},
		{"Enter values only: formulas and macros are rejected. Money in INR as exact decimals. A blank cell means 'not supplied', never zero. Use only synthetic or properly authorised data."},
		{"The complete template with every column stays available (Download complete template)."},
		{},
		{"sheet", "column", "what to enter", "requirement", "needed for", "type / units", "notes"},
	}
	var sheets []xlsxSheet
	for _, ts := range req.Sheets {
		sh, _ := sheetByName(ts.Name)
		var hdr, ex []string
		var widths []float64
		for _, c := range ts.Columns {
			spec := sh.Cols[sh.col(c.Column)]
			hdr = append(hdr, c.Column)
			v := spec.Example
			switch c.Column {
			case "location_name":
				if firstLoc != "" {
					v = firstLoc
				}
			case "period":
				v = period
			}
			ex = append(ex, v)
			w := float64(len(c.Column)) + 4
			if w < 12 {
				w = 12
			}
			widths = append(widths, w)
			req := c.Class
			if c.Key {
				req = "required (row key)"
			} else if c.Condition != "" {
				req += ": " + c.Condition
			}
			needed := strings.Join(c.NeededBy, ", ")
			if len(c.CheckedBy) > 0 {
				chk := "checks " + strings.Join(c.CheckedBy, ", ")
				if needed == "" {
					needed = chk
				} else {
					needed += "; " + chk
				}
			}
			units := kindLabel(spec)
			if spec.Units != "" {
				units += "; " + spec.Units
			}
			notes := spec.Help
			if len(spec.Enum) > 0 && spec.Kind != kAtt && spec.Name != "state" {
				notes = strings.TrimSpace(notes + " Accepted: " + strings.Join(spec.Enum, " | "))
			}
			readme = append(readme, []string{ts.Name, c.Column, c.Label, req, needed, units, notes})
		}
		rows := [][]string{hdr}
		if ts.Name == "Locations" {
			for _, l := range req.locs {
				var r []string
				for _, c := range ts.Columns {
					r = append(r, tplLocValue(l, c.Column))
				}
				rows = append(rows, r)
			}
		} else if !ts.Event {
			rows = append(rows, ex)
		}
		sheets = append(sheets, xlsxSheet{Name: ts.Name, Rows: rows, Widths: widths, Bold: 1})
	}
	readme = append(readme, []string{}, []string{"Sheet notes"})
	for _, ts := range req.Sheets {
		sh, _ := sheetByName(ts.Name)
		note := sh.Help
		if ts.Event {
			note = "FILL ONLY IF THIS HAPPENED. " + ts.Condition + " " + note
		}
		readme = append(readme, []string{ts.Name, note})
	}
	readme = append(readme, []string{}, []string{"Registers and returns this template is for"})
	for _, f := range req.Forms {
		readme = append(readme, []string{f.Label, f.Title})
	}
	if len(req.Skipped) > 0 {
		readme = append(readme, []string{}, []string{"Not included (held or excluded by a scope override)"})
		for _, k := range req.Skipped {
			readme = append(readme, []string{k.Label, k.Reason})
		}
	}
	sheets = append(sheets, xlsxSheet{Name: "README", Rows: readme, Widths: []float64{14, 22, 30, 34, 60, 30, 70}, Bold: 0})
	return writeXLSX(sheets)
}

// ---------- upload check ----------

type tplGap struct {
	FormatID string `json:"format_id"`
	Form     string `json:"form"`
	Sheet    string `json:"sheet"`
	Column   string `json:"column"`
	Label    string `json:"label"`
	Blank    int    `json:"blank"`
	Of       int    `json:"of"`
	Unit     string `json:"unit"` // employees | month rows | locations
	Message  string `json:"message"`
}

type tplCheckResult struct {
	DatasetID string         `json:"dataset_id"`
	Forms     []tplForm      `json:"forms"`
	Ready     []string       `json:"ready"`
	NotReady  []string       `json:"not_ready"`
	Gaps      []tplGap       `json:"gaps"`
	Counts    map[string]int `json:"counts"`
}

// tplCheck reports, per applicable output, the required columns that are
// blank in the dataset. Conditional and optional columns are never demanded.
func (s *Server) tplCheck(req *tplRequirements, ds workforce.Dataset) tplCheckResult {
	sheets := datasetToSheets(ds, req.locs)
	type row map[string]string
	rows := map[string][]row{}
	for _, sh := range sheets {
		if len(sh.Rows) == 0 {
			continue
		}
		for _, r := range sh.Rows[1:] {
			m := row{}
			for i, h := range sh.Rows[0] {
				if i < len(r) {
					m[h] = r[i]
				}
			}
			rows[sh.Name] = append(rows[sh.Name], m)
		}
	}
	periods := map[string]bool{}
	for _, p := range periodsBetween(req.Scope.PeriodFrom, req.Scope.PeriodTo) {
		periods[p] = true
	}
	locName := map[string]string{}
	for _, l := range req.locs {
		locName[l.ID] = l.Name
	}
	res := tplCheckResult{DatasetID: ds.ID, Forms: req.Forms, Ready: []string{}, NotReady: []string{}, Gaps: []tplGap{}}
	for _, f := range req.Forms {
		at := map[string]bool{}
		for _, id := range f.Locations {
			at[locName[id]] = true
		}
		monthRows := []row{}
		active := map[string]bool{}
		for _, m := range rows["Monthly"] {
			if at[m["location_name"]] && periods[m["period"]] {
				monthRows = append(monthRows, m)
				active[m["employee_code"]] = true
			}
		}
		attRows := []row{}
		for _, m := range rows["Attendance"] {
			if at[m["location_name"]] && periods[m["period"]] {
				attRows = append(attRows, m)
			}
		}
		emps := []row{}
		for _, e := range rows["Employees"] {
			if active[e["employee_code"]] {
				emps = append(emps, e)
			}
		}
		ready := true
		for _, key := range f.Columns {
			fl := req.byKey[key]
			if fl == nil || fl.Class != "required" || fl.Key {
				continue
			}
			var pool []row
			unit := "employees"
			switch fl.Sheet {
			case "Employees":
				pool = emps
			case "Monthly":
				pool, unit = monthRows, "month rows"
			case "Attendance":
				pool, unit = attRows, "attendance rows"
				day, _ := strconv.Atoi(strings.TrimLeft(fl.Column, "dt"))
				var inMonth []row
				for _, r := range attRows {
					if day <= daysInPeriod(r["period"]) {
						inMonth = append(inMonth, r)
					}
				}
				pool = inMonth // days beyond a short month are blank by design
			case "Locations":
				n := 0
				for _, l := range req.locs {
					if at[l.Name] && tplLocValue(l, fl.Column) == "" {
						n++
					}
				}
				if n > 0 {
					ready = false
					res.Gaps = append(res.Gaps, tplGap{FormatID: f.FormatID, Form: f.Label, Sheet: fl.Sheet, Column: fl.Column, Label: fl.Label, Blank: n,
						Of: len(f.Locations), Unit: "locations", Message: fmt.Sprintf("%s cannot be produced: '%s' is not recorded for %d location(s)", f.Label, fl.Column, n)})
				}
				continue
			default:
				continue
			}
			blank := 0
			for _, r := range pool {
				if strings.TrimSpace(r[fl.Column]) == "" {
					blank++
				}
			}
			if blank > 0 {
				ready = false
				res.Gaps = append(res.Gaps, tplGap{FormatID: f.FormatID, Form: f.Label, Sheet: fl.Sheet, Column: fl.Column, Label: fl.Label, Blank: blank,
					Of: len(pool), Unit: unit, Message: fmt.Sprintf("%s cannot be produced: '%s' blank for %d %s", f.Label, fl.Column, blank, unit)})
			}
		}
		if ready {
			res.Ready = append(res.Ready, f.Label)
		} else {
			res.NotReady = append(res.NotReady, f.Label)
		}
	}
	res.Counts = map[string]int{"forms": len(req.Forms), "ready": len(res.Ready), "not_ready": len(res.NotReady), "gaps": len(res.Gaps)}
	return res
}

// ---------- HTTP ----------

func (s *Server) registerTemplateRoutes() {
	rt := s.router
	rt.addCap("GET", "/templates/requirements", "source.read", s.tplHandleRequirements)
	rt.addCap("POST", "/templates/requirements", "source.read", s.tplHandleRequirements)
	rt.addCap("POST", "/templates/input.xlsx", "source.read", s.tplHandleTailoredPost)
	rt.addCap("POST", "/templates/check", "source.read", s.tplHandleCheck)
}

// tplScopeFromQuery reads a scope from the query string: either scope=<JSON>
// or the individual parameters. ok is false when no scope was given.
func tplScopeFromQuery(r *http.Request) (tplScopeIn, bool, *apiError) {
	q := r.URL.Query()
	var in tplScopeIn
	if raw := q.Get("scope"); raw != "" {
		if len(raw) > 32<<10 {
			return in, true, errf(http.StatusBadRequest, "invalid_scope", "scope is too long")
		}
		dec := json.NewDecoder(strings.NewReader(raw))
		dec.DisallowUnknownFields()
		if err := dec.Decode(&in); err != nil {
			return in, true, errf(http.StatusBadRequest, "invalid_scope", "scope must be a JSON object")
		}
		return in, true, nil
	}
	list := func(k string) []string {
		var out []string
		for _, v := range strings.Split(q.Get(k), ",") {
			if v = strings.TrimSpace(v); v != "" {
				out = append(out, v)
			}
		}
		return out
	}
	in = tplScopeIn{EntityID: q.Get("entity_id"), LocationIDs: list("location_ids"), Period: q.Get("period"), PeriodFrom: q.Get("period_from"),
		PeriodTo: q.Get("period_to"), ActCodes: list("act_codes"), Inspection: q.Get("inspection"), Preset: q.Get("preset"),
		FormatIDs: list("format_ids"), Tier: q.Get("tier")}
	given := in.EntityID != "" || len(in.LocationIDs) > 0 || in.Period != "" || in.PeriodFrom != "" || in.PeriodTo != "" || len(in.ActCodes) > 0 ||
		in.Inspection != "" || in.Preset != "" || len(in.FormatIDs) > 0 || in.Tier != "" || q.Get("tailored") == "1"
	return in, given, nil
}

func (s *Server) tplReadScope(r *http.Request) (tplScopeIn, *apiError) {
	if r.Method == http.MethodPost {
		var in tplScopeIn
		if e := decodeJSON(r, &in); e != nil {
			return in, e
		}
		return in, nil
	}
	in, _, e := tplScopeFromQuery(r)
	return in, e
}

func (s *Server) tplHandleRequirements(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	in, e := s.tplReadScope(r)
	if e != nil {
		return e
	}
	req, e := s.tplRequirementsFor(a, in)
	if e != nil {
		return e
	}
	writeJSON(w, http.StatusOK, req)
	return nil
}

func (s *Server) tplWriteWorkbook(w http.ResponseWriter, a *authCtx, in tplScopeIn) *apiError {
	req, e := s.tplRequirementsFor(a, in)
	if e != nil {
		return e
	}
	b, err := tplWorkbook(req)
	if err != nil {
		return errf(http.StatusInternalServerError, "internal", "could not build template")
	}
	name := "records-input-template-tailored-" + req.Scope.PeriodFrom
	if req.Scope.PeriodTo != req.Scope.PeriodFrom {
		name += "-to-" + req.Scope.PeriodTo
	}
	w.Header().Set("Content-Type", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet")
	w.Header().Set("Content-Disposition", `attachment; filename="`+sanitizeName(name)+`.xlsx"`)
	w.Header().Set("X-Records-Template-Columns", fmt.Sprint(req.Counts["columns"]))
	w.Header().Set("X-Records-Template-Forms", fmt.Sprint(req.Counts["forms"]))
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(b)
	return nil
}

// tplTailoredFromQuery serves GET /templates/input.xlsx when the query names a
// scope; handled is false for the plain (complete) template request.
func (s *Server) tplTailoredFromQuery(w http.ResponseWriter, r *http.Request, a *authCtx) (bool, *apiError) {
	if r.URL.Query().Get("complete") == "1" {
		return false, nil
	}
	in, ok, e := tplScopeFromQuery(r)
	if !ok {
		return false, nil
	}
	if e != nil {
		return true, e
	}
	return true, s.tplWriteWorkbook(w, a, in)
}

func (s *Server) tplHandleTailoredPost(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	in, e := s.tplReadScope(r)
	if e != nil {
		return e
	}
	return s.tplWriteWorkbook(w, a, in)
}

func (s *Server) tplHandleCheck(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	in, e := s.tplReadScope(r)
	if e != nil {
		return e
	}
	if in.DatasetID == "" {
		return errf(http.StatusBadRequest, "invalid_request", "dataset_id is required")
	}
	ds, err := s.repo.Dataset(a.Org.ID, in.DatasetID)
	if err != nil {
		return repoErr(err)
	}
	if in.Period == "" && in.PeriodFrom == "" && len(ds.Periods) > 0 {
		in.PeriodFrom, in.PeriodTo = ds.Periods[0], ds.Periods[len(ds.Periods)-1]
	}
	req, e := s.tplRequirementsFor(a, in)
	if e != nil {
		return e
	}
	writeJSON(w, http.StatusOK, s.tplCheck(req, ds))
	return nil
}
