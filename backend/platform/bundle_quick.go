// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

// Quick bundles (phase 2 Q): one-click presets for the outputs people ask
// for most (this month's registers, an inspection pack, a contractor's
// registers, notices for display, the month's return files). Each preset is
// resolved on the server into an ordinary bundle request, so applicability,
// scope overrides, location scoping and credits apply exactly as in the
// builder; the preview states what the bundle will contain and what it
// costs before anything is generated.

import (
	"fmt"
	"net/http"
	"sort"
	"strings"
	"time"

	"interim-registers/workforce"
)

// quickPreset is one entry of the quick-bundle catalogue.
type quickPreset struct {
	ID         string   `json:"id"`
	Title      string   `json:"title"`
	Blurb      string   `json:"blurb"`
	Kind       string   `json:"kind"` // registers | notices | returns
	Inspection string   `json:"inspection,omitempty"`
	Acts       []string `json:"acts,omitempty"`
	Pick       string   `json:"pick,omitempty"`   // "" | location | contractor
	Filter     string   `json:"filter,omitempty"` // "" | month (every register except annual ones) | annual
	Period     string   `json:"period_rule"`
	// LocTypes are the establishment types a picked location should have;
	// the default pick is the first location in scope that has one.
	LocTypes []string `json:"-"`
}

// quickPresets is the catalogue, in display order. PT and LWF are not here:
// see quickHidden.
var quickPresets = []quickPreset{
	{ID: "month_registers", Title: "This month's registers", Blurb: "Every register for the last closed month, for all locations in your scope.", Kind: "registers", Filter: "month", Period: "last_closed_month"},
	{ID: "labour", Title: "Labour inspection pack", Blurb: "The registers a labour inspector asks for at one location.", Kind: "registers", Inspection: "labour", Pick: "location", Period: "last_closed_month"},
	{ID: "pf", Title: "PF inspection pack", Blurb: "Wage, muster and employee registers and PF statements, all locations.", Kind: "registers", Inspection: "pf", Period: "last_closed_month"},
	{ID: "esi", Title: "ESI inspection pack", Blurb: "Wages, attendance, employee registers and the accident book, all locations.", Kind: "registers", Inspection: "esi", Period: "last_closed_month"},
	{ID: "factory", Title: "Factory inspection pack", Blurb: "Factories Act and OSH Code registers for one factory.", Kind: "registers", Inspection: "factory", Pick: "location", Period: "last_closed_month", LocTypes: []string{"factory"}},
	// From 21 Nov 2025 the OSH Code and the Code on Wages replace the CLRA
	// registers at a contractor's site (the engine's successor rule), so
	// the pack names all three; each period resolves to its own regime.
	{ID: "clra", Title: "Contractor (CLRA) pack", Blurb: "Contract labour registers for one contractor at its sites (CLRA forms before the Labour Codes, OSH Code and Code on Wages forms after).", Kind: "registers", Acts: []string{"clra", "code_oshwc", "code_wages"}, Pick: "contractor", Period: "last_closed_month"},
	{ID: "bocw", Title: "BOCW site pack", Blurb: "Building and construction workers registers for one site.", Kind: "registers", Inspection: "bocw", Pick: "location", Period: "last_closed_month", LocTypes: []string{"bocw_site", "construction"}},
	{ID: "se", Title: "Shops and establishments pack", Blurb: "Shops and Establishments Act registers, all locations.", Kind: "registers", Acts: []string{"se"}, Period: "last_closed_month"},
	{ID: "annual", Title: "Annual registers", Blurb: "Registers kept once a year (bonus, leave, annual summaries), all locations.", Kind: "registers", Filter: "annual", Period: "last_closed_month"},
	{ID: "audit", Title: "Audit pack", Blurb: "Every register for the financial year to date, all locations, for an internal or statutory audit.", Kind: "registers", Period: "financial_year_to_date"},
	// phase 2 O2: year-end consolidation (yearend.go): the last financial year built from its twelve monthly runs
	{ID: "yearend_registers", Title: "Annual registers (year-end)", Blurb: "Bonus, leave and other annual registers for the last financial year, built from its twelve monthly runs.", Kind: "yearend"},
	{ID: "yearend_returns", Title: "Year-end returns", Blurb: "Annual and half-yearly returns for the last financial year, in the period each form requires, prefilled from the twelve months.", Kind: "yearend"},
	{ID: "notices", Title: "Notices and abstracts for display", Blurb: "The statutory notices and abstracts each location must display.", Kind: "notices"},
	{ID: "returns", Title: "Returns files for the month", Blurb: "The return files due for the last closed month that Records can prepare.", Kind: "returns", Period: "last_closed_month"},
}

// quickHidden explains the presets that are deliberately not offered
// (gaps PG-18): the library has no PT or LWF register, so an inspection
// preset for them would resolve to nothing.
var quickHidden = []map[string]string{
	{"id": "pt", "title": "Professional Tax", "reason": "Professional Tax has no inspection registers in the format library: it is a return and a challan. Prepare it under Returns.", "link": "/records/workspace/returns/reminders"},
	{"id": "lwf", "title": "Labour Welfare Fund", "reason": "Labour Welfare Fund has no inspection registers in the format library: it is a contribution return. Prepare it under Returns.", "link": "/records/workspace/returns/reminders"},
}

func quickPresetByID(id string) (quickPreset, bool) {
	for _, p := range quickPresets {
		if p.ID == id {
			return p, true
		}
	}
	return quickPreset{}, false
}

// ---------- periods ----------

// quickPeriodRules are the period rules a preset may use.
var quickPeriodRules = []string{"last_closed_month", "last_3_closed_months", "financial_year_to_date", "last_financial_year", "fixed"}

// lastClosedMonth is the calendar month before now (YYYY-MM).
func lastClosedMonth(now time.Time) string {
	y, m, _ := now.Date()
	return time.Date(y, m, 1, 0, 0, 0, 0, time.UTC).AddDate(0, -1, 0).Format("2006-01")
}

// quickRulePeriods turns a period rule into a range ending in the month
// `end` (the last closed month, or the month the data runs to).
func quickRulePeriods(rule, end, fixedFrom, fixedTo string) (string, string, error) {
	t, err := time.Parse("2006-01", end)
	if err != nil {
		return "", "", fmt.Errorf("bad period %q", end)
	}
	fyStart := func(t time.Time) time.Time { // Indian financial year: April to March
		y := t.Year()
		if t.Month() < time.April {
			y--
		}
		return time.Date(y, time.April, 1, 0, 0, 0, 0, time.UTC)
	}
	switch rule {
	case "", "last_closed_month":
		return end, end, nil
	case "last_3_closed_months":
		return t.AddDate(0, -2, 0).Format("2006-01"), end, nil
	case "financial_year_to_date":
		return fyStart(t).Format("2006-01"), end, nil
	case "last_financial_year":
		s := fyStart(t).AddDate(-1, 0, 0)
		return s.Format("2006-01"), s.AddDate(0, 11, 0).Format("2006-01"), nil
	case "fixed":
		if !validPeriod(fixedFrom) || !validPeriod(fixedTo) || fixedFrom > fixedTo {
			return "", "", fmt.Errorf("a fixed period needs period_from ≤ period_to (YYYY-MM)")
		}
		return fixedFrom, fixedTo, nil
	}
	return "", "", fmt.Errorf("unknown period rule %q", rule)
}

// quickDataset picks the dataset a preset runs on: the one asked for, or
// the newest dataset holding the period (else the newest). It returns the
// period the range should end in: the last closed month when the dataset
// holds it; otherwise, unless strict, the latest month of data before it
// (with a note saying so).
func (s *Server) quickDataset(orgID, datasetID string, strict bool) (workforce.Dataset, string, string, *apiError) {
	want := lastClosedMonth(s.now())
	var ds workforce.Dataset
	if datasetID != "" {
		d, err := s.repo.Dataset(orgID, datasetID)
		if err != nil {
			return ds, "", "", repoErr(err)
		}
		ds = d
	} else {
		list, err := s.repo.ListDatasets(orgID)
		if err != nil {
			return ds, "", "", repoErr(err)
		}
		if len(list) == 0 {
			return ds, "", "", errf(http.StatusUnprocessableEntity, "no_dataset", "there is no data yet: upload payroll data or load the demo company first")
		}
		sort.SliceStable(list, func(i, j int) bool { return list[i].CreatedAt.After(list[j].CreatedAt) })
		ds = list[0]
		for _, d := range list {
			if contains(d.Periods, want) {
				ds = d
				break
			}
		}
	}
	if contains(ds.Periods, want) {
		return ds, want, "", nil
	}
	if strict {
		return ds, "", "", errf(http.StatusUnprocessableEntity, "no_data_for_period", "no data for %s yet: upload that month's payroll first", periodWords(want))
	}
	best := ""
	for _, p := range ds.Periods {
		if p <= want && p > best {
			best = p
		}
	}
	if best == "" {
		for _, p := range ds.Periods {
			if p > best {
				best = p
			}
		}
	}
	if best == "" {
		return ds, "", "", errf(http.StatusUnprocessableEntity, "no_data_for_period", "the dataset holds no wage period")
	}
	return ds, best, fmt.Sprintf("Your data does not include %s yet, so %s is used: the latest month of data.", periodWords(want), periodWords(best)), nil
}

// periodWords renders YYYY-MM as "Sep 2026".
func periodWords(p string) string {
	if t, err := time.Parse("2006-01", p); err == nil {
		return t.Format("Jan 2006")
	}
	return p
}

// clampToData narrows from..to to the months the dataset holds, so a
// preset never prepares registers for a month without data.
func clampToData(ds workforce.Dataset, from, to string) (string, string, bool) {
	lo, hi := "", ""
	for _, p := range ds.Periods {
		if p >= from && p <= to {
			if lo == "" || p < lo {
				lo = p
			}
			if p > hi {
				hi = p
			}
		}
	}
	return lo, hi, lo != ""
}

// ---------- selection ----------

// quickSelection is what a person chose for one preset run.
type quickSelection struct {
	Preset     string   `json:"preset"`
	DatasetID  string   `json:"dataset_id,omitempty"`
	LocationID string   `json:"location_id,omitempty"`
	Contractor string   `json:"contractor,omitempty"`
	PeriodRule string   `json:"period_rule,omitempty"`
	PeriodFrom string   `json:"period_from,omitempty"`
	PeriodTo   string   `json:"period_to,omitempty"`
	LocIDs     []string `json:"location_ids,omitempty"` // saved presets: explicit locations
	Zones      []string `json:"zones,omitempty"`
	Acts       []string `json:"act_codes,omitempty"`
	Inspection string   `json:"inspection,omitempty"`
	// Pack shapes (owner requirement): single (one register at one location
	// for one month), act (the chosen Acts across locations), location (one
	// location across Acts), purpose (a quick preset). "" = the preset.
	Shape    string      `json:"shape,omitempty"`
	FormatID string      `json:"format_id,omitempty"`
	Exclude  packExclude `json:"exclude,omitempty"`
}

// quickContractor is one contractor the org engages, with its sites.
type quickContractor struct {
	Name        string   `json:"name"`
	LocationIDs []string `json:"location_ids"`
}

// quickContractors lists contractors from the location profiles, the
// contractor named on a contractor site, and contract workers' records.
func (s *Server) quickContractors(a *authCtx, locs []workforce.Location) []quickContractor {
	by := map[string]*quickContractor{}
	add := func(name, locID string) {
		name = strings.TrimSpace(name)
		if name == "" || !a.inScope(locID) {
			return
		}
		k := strings.ToLower(name)
		c := by[k]
		if c == nil {
			c = &quickContractor{Name: name}
			by[k] = c
		}
		if !contains(c.LocationIDs, locID) {
			c.LocationIDs = append(c.LocationIDs, locID)
		}
	}
	profs, _ := s.repo.LocationProfiles(a.Org.ID)
	for _, l := range locs {
		for _, c := range profs[l.ID].Contractors {
			add(c.Name, l.ID)
		}
		if l.Contractor != "" {
			add(strings.TrimSpace(strings.Split(l.Contractor, ",")[0]), l.ID)
		}
	}
	out := make([]quickContractor, 0, len(by))
	for _, c := range by {
		sort.Strings(c.LocationIDs)
		out = append(out, *c)
	}
	sort.Slice(out, func(i, j int) bool { return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name) })
	return out
}

// quickRequest builds the bundle request and origin for a selection.
// strict is set for scheduled runs (the last closed month must be in the data).
func (s *Server) quickRequest(a *authCtx, sel quickSelection, strict bool) (workforce.BundleRequest, *BundleOrigin, string, *apiError) {
	var req workforce.BundleRequest
	shapeTitle, e := packShape(&sel)
	if e != nil {
		return req, nil, "", e
	}
	p, ok := quickPresetByID(sel.Preset)
	if sel.Preset == "custom" {
		p, ok = quickPreset{ID: "custom", Title: "Custom", Kind: "registers", Period: "last_closed_month"}, true
	}
	if !ok {
		return req, nil, "", errf(http.StatusBadRequest, "unknown_preset", "unknown preset %q", sel.Preset)
	}
	if p.Kind != "registers" {
		return req, nil, "", errf(http.StatusUnprocessableEntity, "not_a_register_preset", "%s is prepared by its own generator, not as a register bundle", p.Title)
	}
	ds, end, note, e := s.quickDataset(a.Org.ID, sel.DatasetID, strict)
	if e != nil {
		return req, nil, "", e
	}
	rule := sel.PeriodRule
	if rule == "" {
		rule = p.Period
	}
	from, to, err := quickRulePeriods(rule, end, sel.PeriodFrom, sel.PeriodTo)
	if err != nil {
		return req, nil, "", errf(http.StatusBadRequest, "invalid_period", "%s", err.Error())
	}
	cf, ct, ok := clampToData(ds, from, to)
	if !ok {
		return req, nil, "", errf(http.StatusUnprocessableEntity, "no_data_for_period", "the data holds no month between %s and %s", periodWords(from), periodWords(to))
	}
	if cf != from || ct != to {
		note = strings.TrimSpace(note + fmt.Sprintf(" The data covers %s to %s of the range asked for.", periodWords(cf), periodWords(ct)))
	}
	if sel.Shape == "single" { // one register for one month: the last month of the range
		cf = ct
	}
	req = workforce.BundleRequest{DatasetID: ds.ID, PeriodFrom: cf, PeriodTo: ct, Inspection: p.Inspection, ActCodes: append([]string(nil), p.Acts...)}
	if p.ID == "custom" {
		req.Inspection, req.ActCodes = sel.Inspection, append([]string(nil), sel.Acts...)
		if sel.FormatID != "" {
			req.FormatIDs = []string{sel.FormatID}
		}
	}
	req.LocationIDs, req.Zones = append([]string(nil), sel.LocIDs...), append([]string(nil), sel.Zones...)
	origin := &BundleOrigin{Preset: p.ID, PresetTitle: p.Title, Filter: p.Filter, PeriodRule: rule, Shape: sel.Shape}
	if shapeTitle != "" {
		origin.PresetTitle = shapeTitle
	}
	if !sel.Exclude.empty() {
		ex := sel.Exclude.normalised()
		origin.exclude, origin.ExcludeKey, origin.UntickedBy = &ex, ex.key(), strings.TrimSpace(a.User.Name+" <"+a.User.Email+">")
	}
	switch p.Pick {
	case "location":
		if sel.LocationID == "" && len(sel.LocIDs) == 0 {
			return req, nil, "", errf(http.StatusUnprocessableEntity, "location_required", "choose the location for the %s", strings.ToLower(p.Title))
		}
		if sel.LocationID != "" {
			req.LocationIDs, req.Zones = []string{sel.LocationID}, nil
		}
	case "contractor":
		if strings.TrimSpace(sel.Contractor) == "" {
			return req, nil, "", errf(http.StatusUnprocessableEntity, "contractor_required", "choose the contractor for the contractor pack")
		}
		locs, err := s.repo.ListLocations(a.Org.ID)
		if err != nil {
			return req, nil, "", repoErr(err)
		}
		var sites []string
		for _, c := range s.quickContractors(a, locs) {
			if strings.EqualFold(c.Name, strings.TrimSpace(sel.Contractor)) {
				origin.Contractor, sites = c.Name, c.LocationIDs
			}
		}
		if origin.Contractor == "" {
			return req, nil, "", errf(http.StatusUnprocessableEntity, "unknown_contractor", "no contractor named %q at a location in your scope", sel.Contractor)
		}
		req.LocationIDs, req.Zones = sites, nil
	}
	return req, origin, note, nil
}

// quickFilterApps narrows resolved items to a preset's selection. Items the
// preset did not ask for are dropped, not reported as "not rendered".
func (s *Server) quickFilterApps(orgID string, apps []workforce.Applicability, origin *BundleOrigin) []workforce.Applicability {
	if origin == nil || (origin.Filter == "" && origin.Contractor == "" && origin.exclude == nil) {
		return apps
	}
	origin.Unticked = nil
	lib := s.libFor(orgID)
	out := apps[:0:0]
	for _, ap := range apps {
		f, ok := lib.Get(ap.FormatID)
		if ok && !quickKindMatch(origin.Filter, f) {
			continue
		}
		if origin.Contractor != "" {
			// The principal employer's registers at the site (no contractor
			// set) stay; another contractor's registers do not.
			if ap.Contractor != "" && !strings.EqualFold(ap.Contractor, origin.Contractor) {
				continue
			}
		}
		// Unticked by the person before generating: recorded, not rendered.
		if why := origin.exclude.match(ap); why != "" && ap.State == "applicable" {
			origin.Unticked = append(origin.Unticked, PackUntick{FormatID: ap.FormatID, LocationID: ap.LocationID, Period: ap.Period, Contractor: ap.Contractor, What: why})
			continue
		}
		out = append(out, ap)
	}
	return out
}

func quickKindMatch(filter string, f workforce.FormatEntry) bool {
	switch filter {
	case "month":
		return f.Kind == "register" && f.Frequency != "annual"
	case "annual":
		return f.Frequency == "annual"
	}
	return true
}

// ---------- summary ----------

// quickSummary is what a preset will contain, before anything is generated.
type quickSummary struct {
	Request        workforce.BundleRequest `json:"request"`
	Registers      int                     `json:"registers"`
	Locations      int                     `json:"locations"`
	LocationNames  []string                `json:"location_names"`
	PeriodFrom     string                  `json:"period_from"`
	PeriodTo       string                  `json:"period_to"`
	Periods        int                     `json:"periods"`
	ByAct          map[string]int          `json:"by_act"`
	NotRendered    int                     `json:"not_rendered"`
	BlockedLayouts int                     `json:"blocked_layouts"`
	Credits        map[string]any          `json:"credits"`
	Previous       map[string]any          `json:"previous,omitempty"`
	Note           string                  `json:"note,omitempty"`
	Empty          string                  `json:"empty,omitempty"`
	// Items are the registers that will be generated, for ticking and
	// unticking before generation; Unticked counts those left out.
	Items      []quickSummaryItem `json:"items"`
	Unticked   int                `json:"unticked"`
	Background bool               `json:"background"`
	Delivery   string             `json:"delivery"`
}

type quickSummaryItem struct {
	FormatID     string `json:"format_id"`
	FormCode     string `json:"form_code"`
	Title        string `json:"title"`
	ActCode      string `json:"act_code"`
	LocationID   string `json:"location_id"`
	LocationName string `json:"location_name"`
	Period       string `json:"period"`
	Contractor   string `json:"contractor,omitempty"`
}

func (s *Server) quickSummarise(a *authCtx, req workforce.BundleRequest, origin *BundleOrigin, note string) (quickSummary, *apiError) {
	sum := quickSummary{ByAct: map[string]int{}, LocationNames: []string{}, Note: note, Items: []quickSummaryItem{}}
	_, locs, e := s.checkBundleRequest(a, &req)
	if e != nil {
		return sum, e
	}
	apps, e := s.resolve(locs, req)
	if e != nil {
		return sum, e
	}
	apps = s.scopeApplyOverrides(a.Org.ID, apps)
	apps = s.applicabilityPerContractor(a.Org.ID, apps)
	apps = s.quickFilterApps(a.Org.ID, apps, origin)
	sum.Request, sum.PeriodFrom, sum.PeriodTo = req, req.PeriodFrom, req.PeriodTo
	sum.Periods = len(periodsBetween(req.PeriodFrom, req.PeriodTo))
	lib := s.libFor(a.Org.ID)
	locName := map[string]string{}
	for _, l := range locs {
		locName[l.ID] = l.Name
	}
	seenLoc := map[string]bool{}
	b := Bundle{OrgID: a.Org.ID}
	for _, ap := range apps {
		if ap.State != "applicable" {
			sum.NotRendered++
			continue
		}
		f, ok := lib.Get(ap.FormatID)
		if !ok {
			sum.NotRendered++
			continue
		}
		if govNoDataBindings(f) {
			sum.BlockedLayouts++
		}
		sum.Registers++
		sum.ByAct[strings.ToUpper(f.ActCode)]++
		if !seenLoc[ap.LocationID] {
			seenLoc[ap.LocationID] = true
			sum.LocationNames = append(sum.LocationNames, locName[ap.LocationID])
		}
		b.Items = append(b.Items, BundleItem{N: len(b.Items) + 1, FormatID: ap.FormatID, ActCode: f.ActCode, Regime: s.comp.Regime(ap.Period)})
		if len(sum.Items) < maxBundleItems {
			sum.Items = append(sum.Items, quickSummaryItem{FormatID: f.ID, FormCode: f.FormCode, Title: f.Title, ActCode: f.ActCode, LocationID: ap.LocationID,
				LocationName: locName[ap.LocationID], Period: ap.Period, Contractor: ap.Contractor})
		}
	}
	if origin != nil {
		sum.Unticked = len(origin.Unticked)
	}
	set := s.packSettings()
	sum.Background = packBackground(set, req, sum.Registers)
	sum.Delivery = packDeliveryText(set, sum.Background)
	sort.Strings(sum.LocationNames)
	sum.Locations = len(seenLoc)
	sum.Credits = s.quickCredits(a.Org.ID, b)
	if sum.Registers == 0 {
		sum.Empty = "No register applies to this selection: none of the locations and months in scope needs one."
		if sum.NotRendered > 0 {
			sum.Empty = fmt.Sprintf("No register can be prepared: %d combination(s) are not applicable or have no format in the library. Open the builder to see each reason.", sum.NotRendered)
		}
	}
	tmp := Bundle{OrgID: a.Org.ID, Request: req, Origin: origin}
	if prev, ok := s.quickPrevious(tmp); ok {
		sum.Previous = map[string]any{"bundle_id": prev.ID, "created_at": prev.CreatedAt, "status": prev.Status}
	}
	return sum, nil
}

// quickCredits prices the items for an org on a credits plan (CL-RUN-18);
// other orgs are told their plan covers generation.
func (s *Server) quickCredits(orgID string, b Bundle) map[string]any {
	if !s.creditsMode(orgID) {
		return map[string]any{"credits_mode": false, "note": "Generation is covered by your plan; no credits are deducted per register."}
	}
	total, _ := s.estimateBundle(b)
	w, _ := s.wallet(orgID)
	sub, _ := s.creditSub(orgID)
	return map[string]any{"credits_mode": true, "required": total, "available": w.available(), "sufficient": w.available() >= total,
		"subscription_active": sub.active(s.now()), "note": "Credits are reserved when generation starts and deducted only for registers generated."}
}

// ---------- notices and returns presets ----------

func (s *Server) quickNoticesSummary(a *authCtx) map[string]any {
	locs, err := s.repo.ListLocations(a.Org.ID)
	if err != nil {
		return map[string]any{"available": false, "reason": "locations could not be read"}
	}
	ids, names := []string{}, []string{}
	for _, l := range locs {
		if a.inScope(l.ID) && len(ids) < maxNoticeLocations {
			ids, names = append(ids, l.ID), append(names, l.Name)
		}
	}
	out := map[string]any{"locations": len(ids), "location_ids": ids, "location_names": names, "available": s.noticeGen() != nil && len(ids) > 0}
	if s.noticeGen() == nil {
		out["reason"] = "The notices generator is not configured on this server."
	} else if len(ids) == 0 {
		out["reason"] = "No location is in your scope."
	}
	return out
}

func (s *Server) quickReturnsSummary(a *authCtx) map[string]any {
	month := lastClosedMonth(s.now())
	items, _, e := s.calendar(a.Org.ID, month, month)
	if e != nil {
		return map[string]any{"available": false, "period": month, "reason": "The returns calendar could not be read."}
	}
	type ret struct {
		ID         string `json:"id"`
		Obligation string `json:"obligation"`
		Location   string `json:"location_name"`
		Due        string `json:"due_date"`
		Supported  bool   `json:"generatable"`
	}
	var list []ret
	gen := 0
	for _, it := range items {
		if !a.inScope(it.LocationID) || it.Period != month {
			continue
		}
		ok := false
		if s.retgen != nil {
			if key, k := s.retgen.RuleKey(it); k && s.retgen.Supports(key) {
				ok = true
				gen++
			}
		}
		list = append(list, ret{ID: it.ID, Obligation: it.Obligation, Location: it.LocationName, Due: it.DueDate, Supported: ok})
	}
	out := map[string]any{"period": month, "returns": len(list), "generatable": gen, "items": list, "available": gen > 0}
	if gen == 0 {
		out["reason"] = fmt.Sprintf("None of the %d return(s) due for %s has a file Records can prepare yet; record filing under Returns.", len(list), periodWords(month))
	}
	return out
}

// ---------- handlers ----------

// GET /quick-bundles?dataset_id=&location_id.<preset>=&contractor=&period_rule=
// lists the catalogue with what each preset will contain. Location presets
// default to the first location in scope of a matching type.
func (s *Server) handleQuickBundles(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	q := r.URL.Query()
	locs, err := s.repo.ListLocations(a.Org.ID)
	if err != nil {
		return repoErr(err)
	}
	var mine []workforce.Location
	for _, l := range locs {
		if a.inScope(l.ID) {
			mine = append(mine, l)
		}
	}
	contractors := s.quickContractors(a, mine)
	locOpts := make([]map[string]any, 0, len(mine))
	for _, l := range mine {
		locOpts = append(locOpts, map[string]any{"id": l.ID, "name": l.Name, "state": l.State, "types": l.EstablishmentTypes})
	}
	ds, end, dsNote, dsErr := s.quickDataset(a.Org.ID, q.Get("dataset_id"), false)
	out := []map[string]any{}
	for _, p := range quickPresets {
		v := map[string]any{"id": p.ID, "title": p.Title, "blurb": p.Blurb, "kind": p.Kind, "pick": p.Pick, "period_rule": p.Period, "inspection": p.Inspection, "acts": p.Acts}
		switch p.Kind {
		case "notices":
			v["summary"] = s.quickNoticesSummary(a)
		case "returns":
			v["summary"] = s.quickReturnsSummary(a)
		case "yearend": // phase 2 O2 (yearend.go)
			v["summary"] = s.yearEndQuickSummary(a, p.ID)
		default:
			if dsErr != nil {
				v["unavailable"] = dsErr.Msg
				break
			}
			sel := quickSelection{Preset: p.ID, DatasetID: ds.ID, PeriodRule: q.Get("period_rule"), Contractor: q.Get("contractor")}
			if p.Pick == "location" {
				if len(p.LocTypes) > 0 && quickDefaultLocation(mine, p.LocTypes) == "" {
					v["unavailable"] = fmt.Sprintf("None of your locations is set up as a %s, so this pack has nothing to contain.", quickTypeWords(p.LocTypes))
					break
				}
				sel.LocationID = q.Get("location_id." + p.ID)
				if sel.LocationID == "" || !a.inScope(sel.LocationID) {
					sel.LocationID = quickDefaultLocation(mine, p.LocTypes)
				}
				v["location_id"] = sel.LocationID
				if sel.LocationID == "" {
					v["unavailable"] = "No location is in your scope."
					break
				}
			}
			if p.Pick == "contractor" {
				if sel.Contractor == "" && len(contractors) > 0 {
					sel.Contractor = contractors[0].Name
				}
				v["contractor"] = sel.Contractor
				if sel.Contractor == "" {
					v["unavailable"] = "No contractor is recorded at a location in your scope. Add contractors to the location's profile."
					break
				}
			}
			req, origin, note, e := s.quickRequest(a, sel, false)
			if e != nil {
				v["unavailable"] = e.Msg
				break
			}
			sum, e := s.quickSummarise(a, req, origin, note)
			if e != nil {
				v["unavailable"] = e.Msg
				break
			}
			v["summary"] = sum
		}
		out = append(out, v)
	}
	ctx := map[string]any{"last_closed_month": lastClosedMonth(s.now()), "period_rules": quickPeriodRules}
	if dsErr == nil {
		ctx["dataset_id"], ctx["dataset_name"], ctx["period_end"], ctx["note"] = ds.ID, ds.Name, end, dsNote
	}
	writeJSON(w, http.StatusOK, map[string]any{"presets": out, "hidden": quickHidden, "locations": locOpts, "contractors": contractors, "context": ctx})
	return nil
}

func quickDefaultLocation(locs []workforce.Location, types []string) string {
	for _, l := range locs {
		if len(types) == 0 {
			return l.ID
		}
		for _, t := range l.EstablishmentTypes {
			if contains(types, t) {
				return l.ID
			}
		}
	}
	return ""
}

func quickTypeWords(types []string) string {
	words := map[string]string{"factory": "factory", "bocw_site": "building or construction site", "construction": "building or construction site"}
	if w, ok := words[types[0]]; ok {
		return w
	}
	return strings.Join(types, " or ")
}

// POST /quick-bundles/preview {preset, dataset_id?, location_id?, contractor?, period_rule?, period_from?, period_to?}
func (s *Server) handleQuickPreview(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	var sel quickSelection
	if e := decodeJSON(r, &sel); e != nil {
		return e
	}
	req, origin, note, e := s.quickRequest(a, sel, false)
	if e != nil {
		return e
	}
	sum, e := s.quickSummarise(a, req, origin, note)
	if e != nil {
		return e
	}
	writeJSON(w, http.StatusOK, sum)
	return nil
}

// POST /quick-bundles/run: same body as preview; creates the bundle.
func (s *Server) handleQuickRun(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	if e := s.intakeOpen(w); e != nil {
		return e
	}
	var sel quickSelection
	if e := decodeJSON(r, &sel); e != nil {
		return e
	}
	req, origin, _, e := s.quickRequest(a, sel, false)
	if e != nil {
		return e
	}
	b, e := s.createBundle(w, a, req, origin)
	if e != nil {
		return e
	}
	writeJSON(w, http.StatusAccepted, map[string]any{"id": b.ID, "status": b.Status, "total": b.Total, "not_rendered": len(b.Skipped), "origin": b.Origin})
	return nil
}

func (s *Server) registerQuickRoutes(rt *router) {
	rt.addCap("GET", "/quick-bundles", "output.read", s.handleQuickBundles)
	rt.addCap("POST", "/quick-bundles/preview", "output.create", s.handleQuickPreview)
	rt.addCap("POST", "/quick-bundles/run", "output.create", s.handleQuickRun)
	rt.addCap("GET", "/bundle-presets", "output.read", s.handleListPresets)
	rt.addCap("POST", "/bundle-presets", "output.create", s.handleCreatePreset)
	rt.addCap("PUT", "/bundle-presets/{id}", "output.create", s.handleUpdatePreset)
	rt.addCap("DELETE", "/bundle-presets/{id}", "output.create", s.handleDeletePreset)
	rt.addCap("POST", "/bundle-presets/{id}/preview", "output.create", s.handlePresetPreview)
	rt.addCap("POST", "/bundle-presets/{id}/run", "output.create", s.handlePresetRun)
	rt.addCap("GET", "/bundles/{id}/progress", "output.read", s.handleBundleProgress)
	rt.addCap("GET", "/bundles/{id}/files/{n}", "output.read", s.handleBundleFile)
	rt.addCap("GET", "/bundles/{id}/locations/{locationId}/download.zip", "output.read", s.handleBundleLocationZip)
	rt.addCap("GET", "/packs/downloads", "output.read", s.handlePackDownloads)
	rt.addCap("GET", "/packs/settings", "output.read", s.handlePackSettings)
	rt.addCap("GET", "/pack-links/{token}/download.zip", "output.read", s.handlePackLink)
}
