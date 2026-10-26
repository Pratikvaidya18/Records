// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

// Year-end consolidation (phase 2 O2). Annual registers and annual returns
// are built from the twelve monthly runs of a financial year (April to
// March) or a calendar year, per location.
//
// For each location and month the source is, in order: the dataset of the
// newest pack locked as final that covers the month (or, when that pack has
// an approved amendment, the amendment's dataset), else the newest dataset
// holding rows for the month. The overview shows that choice and a
// completeness check: months without data, months not locked, months with
// amendments and monthly registers never generated in the year. It also
// compares the year with the one before: headcount, wages, overtime, leave
// and validation findings.
//
// A build stores a consolidated dataset version (the chosen rows of every
// month; provenance names each month's source) and generates the annual
// registers on it: Q's "annual" register filter, rendered for the last
// month of the year so the annual totals see all twelve months. Annual and
// half-yearly returns are prepared in C's return workbench; the year-end
// list names, per form, the period the form requires (a calendar-year form
// ends in December, other annual forms in March, half-yearly forms in June
// and December), and opening a draft there picks the consolidated dataset
// because it holds the most rows.
//
//   GET  /yearend/overview?basis=fy|cy&year=YYYY[&location_id=]
//   POST /yearend/builds {basis, year, location_ids?}
//   GET  /yearend/builds

import (
	"fmt"
	"math/big"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"

	"interim-registers/workforce"
)

// YearEndBuild is one consolidation run.
type YearEndBuild struct {
	ID          string            `json:"id"`
	OrgID       string            `json:"org_id"`
	Basis       string            `json:"basis"` // fy | cy
	Year        int               `json:"year"`
	Label       string            `json:"label"`
	Months      []string          `json:"months"`
	LocationIDs []string          `json:"location_ids"`
	DatasetID   string            `json:"dataset_id"`
	Sources     map[string]string `json:"sources"` // location|period → dataset id
	Missing     []string          `json:"missing"` // location|period without data
	BundleID    string            `json:"bundle_id,omitempty"`
	BundleError string            `json:"bundle_error,omitempty"`
	CreatedBy   string            `json:"created_by"`
	CreatedName string            `json:"created_name,omitempty"`
	CreatedAt   time.Time         `json:"created_at"`
}

type yearEndState struct {
	Builds map[string]YearEndBuild `json:"builds"`
}

func (s *yearEndState) init() {
	if s.Builds == nil {
		s.Builds = map[string]YearEndBuild{}
	}
}

type yearEndRepository interface {
	PutYearEndBuild(b YearEndBuild) error
	ListYearEndBuilds(orgID string) ([]YearEndBuild, error) // newest first
}

func (f *FileStore) PutYearEndBuild(b YearEndBuild) error {
	return f.mutate(func(st *fileState) (func(), error) {
		st.YearEnd.init()
		if old, ok := st.YearEnd.Builds[b.ID]; ok && old.OrgID != b.OrgID {
			return nil, ErrNotFound
		}
		u := restoreKey(st.YearEnd.Builds, b.ID)
		st.YearEnd.Builds[b.ID] = b
		return u, nil
	})
}

func (f *FileStore) ListYearEndBuilds(orgID string) ([]YearEndBuild, error) {
	f.mu.RLock()
	defer f.mu.RUnlock()
	out := []YearEndBuild{}
	for _, b := range f.st.YearEnd.Builds {
		if b.OrgID == orgID {
			out = append(out, b)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].CreatedAt.After(out[j].CreatedAt) })
	return out, nil
}

func (s *Server) registerYearEndRoutes() {
	rt := s.router
	rt.addCap("GET", "/yearend/overview", "repository.read", s.handleYearEndOverview)
	rt.addCap("GET", "/yearend/builds", "repository.read", s.handleListYearEndBuilds)
	rt.addCap("POST", "/yearend/builds", "output.create", s.handleCreateYearEndBuild)
}

// ---------- periods ----------

// yearEndMonths are the twelve months of a financial year starting in
// April of year (fy) or of the calendar year (cy).
func yearEndMonths(basis string, year int) []string {
	start := time.Date(year, time.January, 1, 0, 0, 0, 0, time.UTC)
	if basis == "fy" {
		start = time.Date(year, time.April, 1, 0, 0, 0, 0, time.UTC)
	}
	out := make([]string, 12)
	for i := range out {
		out[i] = start.AddDate(0, i, 0).Format("2006-01")
	}
	return out
}

func yearEndLabel(basis string, year int) string {
	if basis == "fy" {
		return fmt.Sprintf("FY %d-%02d", year, (year+1)%100)
	}
	return fmt.Sprintf("CY %d", year)
}

// yearEndDefault is the last completed year of the basis before now.
func yearEndDefault(basis string, now time.Time) int {
	if basis == "fy" {
		if now.Month() >= time.April {
			return now.Year() - 1
		}
		return now.Year() - 2
	}
	return now.Year() - 1
}

func (s *Server) yearEndParams(basis, year string) (string, int, *apiError) {
	if basis == "" {
		basis = "fy"
	}
	if basis != "fy" && basis != "cy" {
		return "", 0, errf(http.StatusBadRequest, "invalid_basis", "basis must be fy (April to March) or cy (January to December)")
	}
	if year == "" {
		return basis, yearEndDefault(basis, s.now()), nil
	}
	y, err := strconv.Atoi(year)
	if err != nil || y < 2000 || y > s.now().Year()+1 {
		return "", 0, errf(http.StatusBadRequest, "invalid_year", "year must be a four-digit year (the year the period starts in)")
	}
	return basis, y, nil
}

// ---------- monthly sources ----------

type yearEndMonth struct {
	Period      string `json:"period"`
	Rows        int    `json:"rows"`
	DatasetID   string `json:"dataset_id,omitempty"`
	DatasetName string `json:"dataset_name,omitempty"`
	Source      string `json:"source"` // locked_pack | approved_amendment | newest_dataset | none
	Pack        string `json:"pack"`   // locked | generated | none
	BundleID    string `json:"bundle_id,omitempty"`
	Amendments  int    `json:"amendments"`
}

type yearEndCtx struct {
	datasets map[string]workforce.Dataset
	ordered  []workforce.Dataset // newest first
	bundles  []Bundle            // newest first, done or partial
	locks    map[string]FinalPackLock
	amends   []PackAmendment
	approved map[string]bool // amendment id → current approved version
}

func (s *Server) yearEndLoad(a *authCtx) (*yearEndCtx, *apiError) {
	return s.yearEndLoadOrg(a.Org.ID)
}

// yearEndLoadOrg is yearEndLoad for an organisation (the returns workbench
// consolidates annual and half-yearly returns the same way).
func (s *Server) yearEndLoadOrg(orgID string) (*yearEndCtx, *apiError) {
	a := &authCtx{Org: orgView{ID: orgID}}
	c := &yearEndCtx{datasets: map[string]workforce.Dataset{}, locks: map[string]FinalPackLock{}, approved: map[string]bool{}}
	dss, err := s.repo.ListDatasets(a.Org.ID)
	if err != nil {
		return nil, repoErr(err)
	}
	for _, d := range dss {
		c.datasets[d.ID] = d
		c.ordered = append(c.ordered, d)
	}
	sort.SliceStable(c.ordered, func(i, j int) bool { return c.ordered[i].CreatedAt.After(c.ordered[j].CreatedAt) })
	bs, err := s.repo.ListBundles(a.Org.ID)
	if err != nil {
		return nil, repoErr(err)
	}
	for _, b := range bs {
		if b.Status == "done" || b.Status == "partial" {
			c.bundles = append(c.bundles, b)
		}
	}
	sort.SliceStable(c.bundles, func(i, j int) bool { return c.bundles[i].CreatedAt.After(c.bundles[j].CreatedAt) })
	if ls, err := s.repo.ListFinalPackLocks(a.Org.ID); err == nil {
		for _, l := range ls {
			c.locks[l.BundleID] = l
		}
	}
	c.amends, _ = s.repo.ListPackAmendments(a.Org.ID)
	apps, _ := s.repo.ListApprovals(a.Org.ID)
	for _, am := range c.amends {
		if b, err := s.repo.Bundle(a.Org.ID, am.AmendedBundleID); err == nil {
			if ap, cur := amendApproval(apps, am, amendVersionHash(am, b)); ap != nil && cur && ap.Status == "approved" {
				c.approved[am.ID] = true
			}
		}
	}
	return c, nil
}

func yearEndRows(ds workforce.Dataset, loc, period string) int {
	n := 0
	for _, m := range ds.Months {
		if m.LocationID == loc && m.Period == period {
			n++
		}
	}
	return n
}

func bundleCovers(b Bundle, loc, period string) bool {
	for _, it := range b.Items {
		if it.LocationID == loc && it.Period == period && it.Status == "done" {
			return true
		}
	}
	return false
}

// month decides the source of one location-month.
func (c *yearEndCtx) month(loc, period string) yearEndMonth {
	m := yearEndMonth{Period: period, Source: "none", Pack: "none"}
	for _, am := range c.amends {
		for _, b := range c.bundles {
			if b.ID == am.OriginalBundleID && bundleCovers(b, loc, period) {
				m.Amendments++
			}
		}
	}
	var lockedDS string
	for _, b := range c.bundles { // newest first
		if !bundleCovers(b, loc, period) || (b.Origin != nil && b.Origin.Amends != nil) {
			continue
		}
		if m.Pack == "none" {
			m.Pack, m.BundleID = "generated", b.ID
		}
		if _, ok := c.locks[b.ID]; ok {
			m.Pack, m.BundleID = "locked", b.ID
			lockedDS, m.Source = b.Request.DatasetID, "locked_pack"
			for i := len(c.amends) - 1; i >= 0; i-- { // newest approved amendment wins
				am := c.amends[i]
				if am.OriginalBundleID == b.ID && c.approved[am.ID] {
					lockedDS, m.Source = am.DatasetID, "approved_amendment"
					break
				}
			}
			break
		}
	}
	if ds, ok := c.datasets[lockedDS]; ok && yearEndRows(ds, loc, period) > 0 {
		m.DatasetID, m.DatasetName, m.Rows = ds.ID, ds.Name, yearEndRows(ds, loc, period)
		return m
	}
	for _, ds := range c.ordered {
		if ds.Origin == "consolidated" {
			continue // never consolidate a consolidation
		}
		if n := yearEndRows(ds, loc, period); n > 0 {
			m.DatasetID, m.DatasetName, m.Rows, m.Source = ds.ID, ds.Name, n, "newest_dataset"
			return m
		}
	}
	m.Source = "none"
	return m
}

// rowsFor returns the chosen month records of one location-month.
func (c *yearEndCtx) rowsFor(m yearEndMonth, loc string) []workforce.MonthRecord {
	var out []workforce.MonthRecord
	for _, r := range c.datasets[m.DatasetID].Months {
		if r.LocationID == loc && r.Period == m.Period {
			out = append(out, r)
		}
	}
	return out
}

// ---------- year-on-year figures ----------

// YearEndFigures are the totals of one year.
type YearEndFigures struct {
	Label           string `json:"label"`
	MonthsWithData  int    `json:"months_with_data"`
	Headcount       int    `json:"headcount"`         // distinct employees with a month record
	AverageMonthly  string `json:"average_headcount"` // mean of monthly distinct employees, months with data
	Wages           string `json:"wages"`             // Σ gross
	NetPaid         string `json:"net_paid"`          // Σ net paid
	OTHours         string `json:"ot_hours"`          // Σ overtime hours
	LeaveDays       string `json:"leave_days"`        // Σ leave days of every type
	Findings        int    `json:"findings"`          // validation findings (free tier) on the year's rows
	FindingsCounted bool   `json:"findings_counted"`
}

func yearEndSum(acc *big.Rat, v string) {
	if r, ok := wbParseRat(v); ok {
		acc.Add(acc, r)
	}
}

// yearEndFiguresOf totals records (already chosen per month).
func yearEndFiguresOf(label string, recs []workforce.MonthRecord) YearEndFigures {
	f := YearEndFigures{Label: label}
	wages, net, ot, leave := new(big.Rat), new(big.Rat), new(big.Rat), new(big.Rat)
	emps := map[string]bool{}
	perMonth := map[string]map[string]bool{}
	for _, m := range recs {
		emps[m.EmployeeCode] = true
		if perMonth[m.Period] == nil {
			perMonth[m.Period] = map[string]bool{}
		}
		perMonth[m.Period][m.EmployeeCode] = true
		yearEndSum(wages, m.Gross)
		yearEndSum(net, m.NetPaid)
		yearEndSum(ot, m.OTHours)
		for _, v := range m.LeaveDays {
			yearEndSum(leave, v)
		}
	}
	f.MonthsWithData, f.Headcount = len(perMonth), len(emps)
	avg := new(big.Rat)
	if len(perMonth) > 0 {
		tot := 0
		for _, e := range perMonth {
			tot += len(e)
		}
		avg.SetFrac64(int64(tot), int64(len(perMonth)))
	}
	f.AverageMonthly, f.Wages, f.NetPaid, f.OTHours, f.LeaveDays = avg.FloatString(1), wages.FloatString(2), net.FloatString(2), ot.FloatString(2), leave.FloatString(1)
	return f
}

// yearEndChange is the change from prev to cur, absolute and per cent.
func yearEndChange(prev, cur string) map[string]any {
	p, ok1 := wbParseRat(prev)
	c, ok2 := wbParseRat(cur)
	if !ok1 || !ok2 {
		return nil
	}
	d := new(big.Rat).Sub(c, p)
	out := map[string]any{"change": d.FloatString(2)}
	if p.Sign() != 0 {
		pct := new(big.Rat).Quo(d, p)
		pct.Mul(pct, big.NewRat(100, 1))
		out["percent"] = pct.FloatString(1)
	}
	return out
}

// ---------- overview ----------

type yearEndLoc struct {
	LocationID     string         `json:"location_id"`
	LocationName   string         `json:"location_name"`
	EntityID       string         `json:"entity_id,omitempty"`
	Months         []yearEndMonth `json:"months"`
	MissingMonths  []string       `json:"missing_months"`
	UnlockedMonths []string       `json:"unlocked_months"`
	AmendedMonths  []string       `json:"amended_months"`
	NeverGenerated []string       `json:"never_generated"` // monthly register titles never generated in the year
}

type yearEndView struct {
	Basis    string           `json:"basis"`
	Year     int              `json:"year"`
	Label    string           `json:"label"`
	Months   []string         `json:"months"`
	Locs     []yearEndLoc     `json:"locations"`
	Current  YearEndFigures   `json:"current"`
	Previous YearEndFigures   `json:"previous"`
	Changes  map[string]any   `json:"changes"`
	Annual   []map[string]any `json:"annual_registers"`
	Returns  []map[string]any `json:"year_end_returns"`
	Complete bool             `json:"complete"`
	Summary  map[string]int   `json:"summary"`
}

func (s *Server) yearEndCompute(a *authCtx, basis string, year int, locs []workforce.Location, detail bool) (yearEndView, *yearEndCtx, *apiError) {
	c, e := s.yearEndLoad(a)
	if e != nil {
		return yearEndView{}, nil, e
	}
	months := yearEndMonths(basis, year)
	v := yearEndView{Basis: basis, Year: year, Label: yearEndLabel(basis, year), Months: months, Locs: []yearEndLoc{}, Summary: map[string]int{}}
	var cur, prev []workforce.MonthRecord
	prevMonths := yearEndMonths(basis, year-1)
	for _, l := range locs {
		yl := yearEndLoc{LocationID: l.ID, LocationName: l.Name, EntityID: l.EntityID, MissingMonths: []string{}, UnlockedMonths: []string{}, AmendedMonths: []string{}, NeverGenerated: []string{}}
		for _, p := range months {
			m := c.month(l.ID, p)
			yl.Months = append(yl.Months, m)
			switch {
			case m.Rows == 0:
				yl.MissingMonths = append(yl.MissingMonths, p)
			case m.Pack != "locked":
				yl.UnlockedMonths = append(yl.UnlockedMonths, p)
			}
			if m.Amendments > 0 {
				yl.AmendedMonths = append(yl.AmendedMonths, p)
			}
			cur = append(cur, c.rowsFor(m, l.ID)...)
		}
		for _, p := range prevMonths {
			prev = append(prev, c.rowsFor(c.month(l.ID, p), l.ID)...)
		}
		if detail {
			yl.NeverGenerated = s.yearEndNeverGenerated(a, c, l, months)
		}
		v.Summary["missing_months"] += len(yl.MissingMonths)
		v.Summary["unlocked_months"] += len(yl.UnlockedMonths)
		v.Summary["amended_months"] += len(yl.AmendedMonths)
		v.Summary["never_generated"] += len(yl.NeverGenerated)
		v.Locs = append(v.Locs, yl)
	}
	v.Complete = v.Summary["missing_months"] == 0 && v.Summary["unlocked_months"] == 0
	v.Current, v.Previous = yearEndFiguresOf(v.Label, cur), yearEndFiguresOf(yearEndLabel(basis, year-1), prev)
	if detail {
		v.Current.Findings, v.Current.FindingsCounted = s.yearEndFindings(a.Org.ID, cur, locs, months)
		v.Previous.Findings, v.Previous.FindingsCounted = s.yearEndFindings(a.Org.ID, prev, locs, prevMonths)
	}
	v.Changes = map[string]any{
		"headcount": yearEndChange(itoa(v.Previous.Headcount), itoa(v.Current.Headcount)),
		"wages":     yearEndChange(v.Previous.Wages, v.Current.Wages), "ot_hours": yearEndChange(v.Previous.OTHours, v.Current.OTHours),
		"leave_days": yearEndChange(v.Previous.LeaveDays, v.Current.LeaveDays), "findings": yearEndChange(itoa(v.Previous.Findings), itoa(v.Current.Findings)),
	}
	if detail {
		v.Annual = s.yearEndAnnualRegisters(a, locs, months[len(months)-1])
		v.Returns = s.yearEndReturns(locs, basis, months)
	}
	return v, c, nil
}

func (s *Server) yearEndFindings(orgID string, recs []workforce.MonthRecord, locs []workforce.Location, months []string) (int, bool) {
	if len(recs) == 0 {
		return 0, true
	}
	ds := workforce.Dataset{ID: "yearend", OrgID: orgID, Months: recs, Periods: months}
	seen := map[string]bool{}
	for _, d := range s.yearEndEmployeeSources(orgID) {
		for _, e := range d.Employees {
			if !seen[e.Code] {
				seen[e.Code] = true
				ds.Employees = append(ds.Employees, e)
			}
		}
	}
	rep, err := safeCall(func() workforce.ValidationReport { return s.comp.Validate(ds, locs, months, workforce.TierFree) })
	if err != nil {
		return 0, false
	}
	return len(rep.Findings), true
}

// yearEndEmployeeSources are the org's datasets, newest first (employee
// master: the newest record of a code wins).
func (s *Server) yearEndEmployeeSources(orgID string) []workforce.Dataset {
	dss, _ := s.repo.ListDatasets(orgID)
	sort.SliceStable(dss, func(i, j int) bool { return dss[i].CreatedAt.After(dss[j].CreatedAt) })
	return dss
}

// yearEndNeverGenerated lists the monthly registers applicable to the
// location in the year that no finished pack of the year contains.
func (s *Server) yearEndNeverGenerated(a *authCtx, c *yearEndCtx, l workforce.Location, months []string) []string {
	apps, e := s.resolve([]workforce.Location{l}, workforce.BundleRequest{PeriodFrom: months[0], PeriodTo: months[len(months)-1], LocationIDs: []string{l.ID}})
	if e != nil {
		return []string{}
	}
	lib := s.libFor(a.Org.ID)
	done := map[string]bool{}
	for _, b := range c.bundles {
		for _, it := range b.Items {
			if it.LocationID == l.ID && it.Status == "done" && it.Period >= months[0] && it.Period <= months[len(months)-1] {
				done[it.FormatID] = true
			}
		}
	}
	titles := map[string]bool{}
	for _, ap := range apps {
		if ap.State != "applicable" || done[ap.FormatID] {
			continue
		}
		f, ok := lib.Get(ap.FormatID)
		if !ok || f.Kind != "register" || f.Frequency != "monthly" { // annual and event registers are not a monthly gap
			continue
		}
		titles[strings.TrimSpace(f.FormCode+" "+f.Title)] = true
	}
	return sortedKeys(titles)
}

// yearEndAnnualRegisters lists the annual registers (Q's "annual" filter)
// applicable to the locations for the year's last month.
func (s *Server) yearEndAnnualRegisters(a *authCtx, locs []workforce.Location, last string) []map[string]any {
	out := []map[string]any{}
	if len(locs) == 0 {
		return out
	}
	ids := make([]string, 0, len(locs))
	for _, l := range locs {
		ids = append(ids, l.ID)
	}
	apps, e := s.resolve(locs, workforce.BundleRequest{PeriodFrom: last, PeriodTo: last, LocationIDs: ids})
	if e != nil {
		return out
	}
	lib := s.libFor(a.Org.ID)
	names := map[string]string{}
	for _, l := range locs {
		names[l.ID] = l.Name
	}
	for _, ap := range apps {
		f, ok := lib.Get(ap.FormatID)
		if ap.State != "applicable" || !ok || !quickKindMatch("annual", f) {
			continue
		}
		out = append(out, map[string]any{"format_id": f.ID, "form_code": f.FormCode, "title": f.Title, "act_code": f.ActCode, "location_id": ap.LocationID, "location_name": names[ap.LocationID], "period": last})
	}
	return out
}

// yearEndReturns names, per supported annual or half-yearly workbench form,
// the return periods inside the year as the form requires.
func (s *Server) yearEndReturns(locs []workforce.Location, basis string, months []string) []map[string]any {
	out := []map[string]any{}
	_, forms, order, e := s.wbEngine()
	if e != nil {
		return out
	}
	for _, id := range order {
		f := forms[id]
		if !f.Supported || (f.Frequency != "annual" && f.Frequency != "half-yearly") {
			continue
		}
		var periods []string
		for _, p := range months {
			switch {
			case f.Frequency == "half-yearly" && (p[5:] == "06" || p[5:] == "12"):
				periods = append(periods, p)
			case f.Frequency == "annual" && wbCalendarYearForm(f) && p[5:] == "12":
				periods = append(periods, p)
			case f.Frequency == "annual" && !wbCalendarYearForm(f) && p[5:] == "03":
				periods = append(periods, p)
			}
		}
		for _, p := range periods {
			out = append(out, map[string]any{"form_id": f.ID, "form": f.Form, "title": f.Title, "frequency": f.Frequency, "period": p,
				"period_label": wbPeriodLabel(f, p), "year_basis": map[bool]string{true: "calendar year", false: "financial year"}[wbCalendarYearForm(f)],
				"applicable": f.Applicable})
		}
	}
	return out
}

func (s *Server) handleYearEndOverview(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	q := r.URL.Query()
	basis, year, e := s.yearEndParams(q.Get("basis"), q.Get("year"))
	if e != nil {
		return e
	}
	locs, e := s.scopedLocations(a, q.Get("location_id"))
	if e != nil {
		return e
	}
	v, _, e := s.yearEndCompute(a, basis, year, locs, true)
	if e != nil {
		return e
	}
	builds, _ := s.repo.ListYearEndBuilds(a.Org.ID)
	var mine []YearEndBuild
	for _, b := range builds {
		if b.Basis == basis && b.Year == year {
			mine = append(mine, b)
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"overview": v, "builds": mine, "can_build": a.can("output.create"),
		"note": "Annual registers are generated on a consolidated dataset of the twelve months; annual returns are prepared in the return workbench. Nothing is filed."})
	return nil
}

func (s *Server) handleListYearEndBuilds(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	list, err := s.repo.ListYearEndBuilds(a.Org.ID)
	if err != nil {
		return repoErr(err)
	}
	out := []YearEndBuild{}
	for _, b := range list {
		if scopeCovers(a, b.LocationIDs) {
			out = append(out, b)
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": out})
	return nil
}

func (s *Server) handleCreateYearEndBuild(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	var in struct {
		Basis       string   `json:"basis"`
		Year        int      `json:"year"`
		LocationIDs []string `json:"location_ids"`
	}
	if e := decodeJSON(r, &in); e != nil {
		return e
	}
	y := ""
	if in.Year != 0 {
		y = itoa(in.Year)
	}
	basis, year, e := s.yearEndParams(in.Basis, y)
	if e != nil {
		return e
	}
	all, e := s.scopedLocations(a, "")
	if e != nil {
		return e
	}
	locs := all
	if len(in.LocationIDs) > 0 {
		locs = nil
		for _, l := range all {
			if contains(in.LocationIDs, l.ID) {
				locs = append(locs, l)
			}
		}
		if len(locs) != len(in.LocationIDs) {
			return errf(http.StatusNotFound, "not_found", "a location is unknown or outside your scope")
		}
	}
	v, c, e := s.yearEndCompute(a, basis, year, locs, false)
	if e != nil {
		return e
	}
	now := s.now()
	bld := YearEndBuild{ID: newID("yeb_"), OrgID: a.Org.ID, Basis: basis, Year: year, Label: v.Label, Months: v.Months, Sources: map[string]string{},
		Missing: []string{}, CreatedBy: a.User.ID, CreatedName: a.User.Name, CreatedAt: now}
	cons := workforce.Dataset{ID: newID("ds_"), OrgID: a.Org.ID, Name: "Year-end " + v.Label + " (consolidated)", Origin: "consolidated", CreatedAt: now}
	var prov []string
	srcSeen := map[string]bool{}
	for _, yl := range v.Locs {
		bld.LocationIDs = append(bld.LocationIDs, yl.LocationID)
		for _, m := range yl.Months {
			key := yl.LocationID + "|" + m.Period
			if m.Rows == 0 {
				bld.Missing = append(bld.Missing, key)
				continue
			}
			bld.Sources[key] = m.DatasetID
			srcSeen[m.DatasetID] = true
			cons.Months = append(cons.Months, c.rowsFor(m, yl.LocationID)...)
			prov = append(prov, fmt.Sprintf("%s %s: %s (%s)", yl.LocationName, m.Period, m.DatasetID, m.Source))
		}
	}
	if len(cons.Months) == 0 {
		return errf(http.StatusUnprocessableEntity, "no_data", "no month of %s has data for the chosen locations", v.Label)
	}
	codes := map[string]bool{}
	for _, m := range cons.Months {
		codes[m.EmployeeCode] = true
	}
	have := map[string]bool{}
	for _, d := range c.ordered { // newest employee record wins
		if !srcSeen[d.ID] {
			continue
		}
		for _, emp := range d.Employees {
			if codes[emp.Code] && !have[emp.Code] {
				have[emp.Code] = true
				cons.Employees = append(cons.Employees, emp)
			}
		}
	}
	per := map[string]bool{}
	for _, m := range cons.Months {
		per[m.Period] = true
	}
	cons.Periods = sortedKeys(per)
	cons.Provenance = "Year-end consolidation " + v.Label + ": " + strings.Join(prov, "; ")
	if len(cons.Provenance) > 4000 {
		cons.Provenance = cons.Provenance[:4000] + "…"
	}
	if len(c.ordered) > 0 {
		cons.ParentID = c.ordered[0].ID
	}
	cons.SourceHash = bHashParts(append([]string{"yearend-v1", v.Label}, prov...)...)
	if err := s.repo.PutDataset(cons); err != nil {
		return repoErr(err)
	}
	bld.DatasetID = cons.ID
	last := v.Months[len(v.Months)-1]
	req := workforce.BundleRequest{DatasetID: cons.ID, PeriodFrom: last, PeriodTo: last, LocationIDs: bld.LocationIDs}
	origin := &BundleOrigin{Preset: "annual", PresetTitle: "Annual registers (" + v.Label + ")", Filter: "annual"}
	if b, be := s.createBundle(w, a, req, origin); be != nil {
		bld.BundleError = be.Msg
	} else {
		bld.BundleID = b.ID
	}
	if err := s.repo.PutYearEndBuild(bld); err != nil {
		return repoErr(err)
	}
	s.auditSystem(a.Org.ID, "yearend.build", bld.ID, fmt.Sprintf("%s: dataset %s, bundle %s, %d month(s) missing", v.Label, cons.ID, bld.BundleID, len(bld.Missing)))
	writeJSON(w, http.StatusCreated, map[string]any{"build": bld, "overview": v})
	return nil
}

// ---------- quick packs (workstream Q) ----------

// yearEndQuickSummary is the quick-pack card of the year-end presets: the
// last completed financial year and how complete it is.
func (s *Server) yearEndQuickSummary(a *authCtx, preset string) map[string]any {
	year := yearEndDefault("fy", s.now())
	out := map[string]any{"basis": "fy", "year": year, "label": yearEndLabel("fy", year), "available": true,
		"link": "/records/workspace/year-end?basis=fy&year=" + itoa(year) + "&preset=" + preset}
	locs, e := s.scopedLocations(a, "")
	if e != nil || len(locs) == 0 {
		out["available"], out["reason"] = false, "No location is in your scope."
		return out
	}
	v, _, e := s.yearEndCompute(a, "fy", year, locs, false)
	if e != nil {
		out["available"], out["reason"] = false, e.Msg
		return out
	}
	with := 0
	for _, l := range v.Locs {
		with += 12 - len(l.MissingMonths)
	}
	out["location_months"], out["with_data"], out["missing_months"], out["unlocked_months"] = 12*len(v.Locs), with, v.Summary["missing_months"], v.Summary["unlocked_months"]
	if with == 0 {
		out["available"], out["reason"] = false, "No month of "+v.Label+" has data yet."
	}
	return out
}
