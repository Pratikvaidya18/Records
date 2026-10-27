// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

import (
	"context"
	"fmt"
	"net/http"
	"runtime"
	"sort"
	"strings"
	"time"

	"interim-registers/workforce"
)

// ---------- library ----------

type formatSummary struct {
	workforce.FormatEntry
	Columns     []workforce.Column `json:"columns,omitempty"` // shadows the embedded field; always nil here
	ColumnCount int                `json:"column_count"`
}

func sameState(a, b string) bool {
	norm := func(s string) string {
		s = strings.ToLower(strings.TrimSpace(s))
		if s == "new delhi" {
			return "delhi"
		}
		return s
	}
	return norm(a) == norm(b)
}

func (s *Server) handleLibrary(w http.ResponseWriter, r *http.Request, _ params, _ *authCtx) *apiError {
	q := r.URL.Query()
	act, state, regime := strings.ToLower(q.Get("act_code")), q.Get("state"), q.Get("regime")
	text := strings.ToLower(strings.TrimSpace(q.Get("q")))
	if len(text) > 200 {
		return errf(http.StatusBadRequest, "bad_query", "q too long")
	}
	all := s.libFor(s.optionalOrgID(r)).All() // phase 2 D: + builder publications for this org
	out := []formatSummary{}
	byAct, byState := map[string]int{}, map[string]int{}
	for _, e := range all {
		if act != "" && strings.ToLower(e.ActCode) != act {
			continue
		}
		if state != "" && !sameState(e.State, state) {
			continue
		}
		if regime != "" && e.Regime != regime {
			continue
		}
		if text != "" {
			hay := strings.ToLower(strings.Join([]string{e.ID, e.Act, e.ActCode, e.State, e.FormCode, e.Title, e.RuleRef}, " "))
			if !strings.Contains(hay, text) {
				continue
			}
		}
		fs := formatSummary{FormatEntry: e, ColumnCount: len(e.Columns)}
		fs.FormatEntry.Columns = nil
		out = append(out, fs)
		byAct[e.ActCode]++
		byState[e.State]++
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	writeJSON(w, http.StatusOK, map[string]any{"formats": out, "counts": map[string]any{"by_act": byAct, "by_state": byState, "total": len(out), "catalogue_total": len(all)}})
	return nil
}

func (s *Server) handleLibraryEntry(w http.ResponseWriter, r *http.Request, p params, _ *authCtx) *apiError {
	e, ok := s.libFor(s.optionalOrgID(r)).Get(p["id"]) // phase 2 D
	if !ok {
		return errNotFoundAPI
	}
	writeJSON(w, http.StatusOK, e)
	return nil
}

func (s *Server) handleLibraryPreview(w http.ResponseWriter, r *http.Request, p params, a *authCtx) *apiError {
	period := r.URL.Query().Get("period")
	if period != "" && !validPeriod(period) {
		return errf(http.StatusBadRequest, "invalid_period", "period must be YYYY-MM")
	}
	e, page, ok := s.govEntryFor(a.Org.ID, p["id"], period) // phase 2 D: the version effective for the period
	if !ok {
		return errNotFoundAPI
	}
	// Previews render synchronously; a small semaphore stops them from
	// starving the bundle workers of Chromium processes.
	select {
	case s.previewSem <- struct{}{}:
		defer func() { <-s.previewSem }()
	default:
		w.Header().Set("Retry-After", "5")
		return errf(http.StatusTooManyRequests, "preview_busy", "previews are busy; try again in a few seconds")
	}
	ctx, cancel := context.WithTimeout(r.Context(), 60*time.Second)
	defer cancel()
	res, err := safeRender(govRenderPage(ctx, page), s.rend, workforce.RenderRequest{
		Entry: e, Org: a.Org, Location: workforce.Location{State: e.State}, Period: period,
		Watermark: true, Status: "Blank format preview", PreparedAt: s.now(),
	})
	if err != nil {
		return errf(http.StatusBadGateway, "render_failed", "preview could not be rendered: %v", err)
	}
	if len(res.PDF) == 0 {
		return errf(http.StatusBadGateway, "render_failed", "renderer returned no PDF")
	}
	w.Header().Set("Content-Type", "application/pdf")
	w.Header().Set("Content-Disposition", `inline; filename="`+sanitizeName(e.ID)+`-preview.pdf"`)
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(res.PDF)
	return nil
}

// safeRender converts renderer panics into errors.
func safeRender(ctx context.Context, r workforce.Renderer, req workforce.RenderRequest) (res *workforce.RenderResult, err error) {
	defer func() {
		if rec := recover(); rec != nil {
			res, err = nil, fmt.Errorf("renderer panic: %v", rec)
		}
	}()
	res, err = r.Render(ctx, req)
	if err == nil && res == nil {
		err = fmt.Errorf("renderer returned no result")
	}
	return res, err
}

// ---------- compliance ----------

// ParamLister is an optional extension of workforce.Compliance. When the
// injected engine implements it, GET /parameters delegates to it; otherwise
// the parameters reported by a validation run for the date's wage period are
// returned.
type ParamLister interface {
	Parameters(date string) []workforce.ParamUse
}

var labourCodeCommencement = map[string]any{
	"date": "2025-11-21",
	"provenance": workforce.Provenance{Source: "S.O. 5319(E)–5322(E), 21 Nov 2025 (four Labour Codes brought into force)", Status: "corroborated_secondary",
		Note: "Substantive regime by wage period. Format regime is per state: pre-code state forms continue until the state notifies final Labour Code rules (Ministry FAQ); central rules G.S.R. 342–345(E), 8 May 2026."},
}

func (s *Server) handleRegime(w http.ResponseWriter, r *http.Request, _ params, _ *authCtx) *apiError {
	p := r.URL.Query().Get("period")
	if !validPeriod(p) {
		return errf(http.StatusBadRequest, "invalid_period", "period must be YYYY-MM")
	}
	writeJSON(w, http.StatusOK, map[string]any{"period": p, "regime": s.comp.Regime(p), "commencement": labourCodeCommencement})
	return nil
}

func (s *Server) handleParameters(w http.ResponseWriter, r *http.Request, _ params, _ *authCtx) *apiError {
	d := r.URL.Query().Get("date")
	if d == "" {
		d = s.now().Format("2006-01-02")
	}
	if !validDate(d) {
		return errf(http.StatusBadRequest, "invalid_date", "date must be YYYY-MM-DD")
	}
	if pl, ok := s.comp.(ParamLister); ok {
		ps := pl.Parameters(d)
		if ps == nil {
			ps = []workforce.ParamUse{}
		}
		writeJSON(w, http.StatusOK, map[string]any{"date": d, "regime": s.comp.Regime(d[:7]), "parameters": ps, "resolution": "date"})
		return nil
	}
	period := d[:7]
	rep := s.comp.Validate(workforce.Dataset{Periods: []string{period}}, nil, []string{period}, workforce.TierPlatinum)
	ps := rep.Parameters
	if ps == nil {
		ps = []workforce.ParamUse{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"date": d, "period": period, "regime": s.comp.Regime(period), "parameters": ps,
		"resolution": "wage_period", "note": "Parameters as reported by the compliance engine for the wage period containing this date."})
	return nil
}

// scopeFor is scope for a caller: a location-scoped caller may only name
// its own locations, an empty selection means its own locations, and the
// dataset is cut down to them.
func (s *Server) scopeFor(a *authCtx, datasetID string, locationIDs, zones []string) (workforce.Dataset, []workforce.Location, *apiError) {
	if !a.scoped() {
		return s.scope(a.Org.ID, datasetID, locationIDs, zones)
	}
	for _, id := range locationIDs {
		if !a.inScope(id) {
			return workforce.Dataset{}, nil, errOutOfScope
		}
	}
	if len(locationIDs) == 0 {
		locationIDs = a.LocationIDs
	}
	ds, locs, e := s.scope(a.Org.ID, datasetID, locationIDs, zones)
	if e != nil {
		if e == errNotFoundAPI && datasetID != "" {
			if _, err := s.repo.Dataset(a.Org.ID, datasetID); err == nil {
				return ds, nil, errOutOfScope // own location ids no longer exist
			}
		}
		return ds, nil, e
	}
	return filterDataset(ds, locs, nil), locs, nil
}

// scope resolves a dataset and the org's locations, optionally filtered.
func (s *Server) scope(orgID, datasetID string, locationIDs, zones []string) (workforce.Dataset, []workforce.Location, *apiError) {
	if datasetID == "" {
		return workforce.Dataset{}, nil, errf(http.StatusBadRequest, "invalid_request", "dataset_id is required")
	}
	ds, err := s.repo.Dataset(orgID, datasetID)
	if err != nil {
		return ds, nil, repoErr(err)
	}
	all, err := s.repo.ListLocations(orgID)
	if err != nil {
		return ds, nil, repoErr(err)
	}
	byID := map[string]workforce.Location{}
	for _, l := range all {
		byID[l.ID] = l
	}
	var locs []workforce.Location
	if len(locationIDs) > 0 {
		for _, id := range locationIDs {
			l, ok := byID[id]
			if !ok {
				return ds, nil, errNotFoundAPI // another org's (or unknown) location
			}
			locs = append(locs, l)
		}
	} else {
		locs = all
	}
	if len(zones) > 0 {
		var z []workforce.Location
		for _, l := range locs {
			for _, zz := range zones {
				if strings.EqualFold(l.Zone, zz) {
					z = append(z, l)
					break
				}
			}
		}
		locs = z
	}
	return ds, locs, nil
}

// filterDataset keeps employees and month records for the given locations
// and periods (nil = all). It never mutates the input.
func filterDataset(ds workforce.Dataset, locs []workforce.Location, periods []string) workforce.Dataset {
	in := map[string]bool{}
	for _, l := range locs {
		in[l.ID] = true
	}
	out := ds
	codes := map[string]bool{}
	keepMonth := func(m workforce.MonthRecord) bool {
		return in[m.LocationID] && (periods == nil || contains(periods, m.Period))
	}
	keepEmp := func(e workforce.Employee) bool {
		return codes[e.Code] || (in[e.LocationID] && periods == nil)
	}
	nm := 0
	for _, m := range ds.Months {
		if keepMonth(m) {
			codes[m.EmployeeCode] = true
			nm++
		}
	}
	// Share the slices when nothing is filtered out: copying 100,000 employees
	// and their months doubles the dataset in memory during validation.
	if nm != len(ds.Months) {
		out.Months = nil
		for _, m := range ds.Months {
			if keepMonth(m) {
				out.Months = append(out.Months, m)
			}
		}
	}
	ne := 0
	for _, e := range ds.Employees {
		if keepEmp(e) {
			ne++
		}
	}
	if ne != len(ds.Employees) {
		out.Employees = nil
		for _, e := range ds.Employees {
			if keepEmp(e) {
				out.Employees = append(out.Employees, e)
			}
		}
	}
	if periods != nil {
		out.Periods = nil
		for _, p := range ds.Periods {
			if contains(periods, p) {
				out.Periods = append(out.Periods, p)
			}
		}
	}
	return out
}

func safeCall[T any](fn func() T) (v T, err error) {
	defer func() {
		if rec := recover(); rec != nil {
			err = fmt.Errorf("compliance engine panic: %v", rec)
		}
	}()
	return fn(), nil
}

func (s *Server) handleValidations(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	var req struct {
		DatasetID   string   `json:"dataset_id"`
		Periods     []string `json:"periods"`
		LocationIDs []string `json:"location_ids"`
		Tier        string   `json:"tier"`
		// Group per-employee findings of one rule, location and period
		// (PG-L08); false returns every finding individually.
		Group *bool `json:"group"`
	}
	if e := decodeJSON(r, &req); e != nil {
		return e
	}
	if req.Tier == "" {
		req.Tier = workforce.TierFree
	}
	if !validTier(req.Tier) {
		return errf(http.StatusBadRequest, "invalid_tier", "tier must be free, basic, premium or platinum")
	}
	for _, p := range req.Periods {
		if !validPeriod(p) {
			return errf(http.StatusBadRequest, "invalid_period", "periods must be YYYY-MM")
		}
	}
	ds, locs, e := s.scopeFor(a, req.DatasetID, req.LocationIDs, nil)
	if e != nil {
		return e
	}
	if e := s.requireTier(a.Org.ID, req.Tier); e != nil {
		return e
	}
	periods := req.Periods
	if len(periods) == 0 {
		periods = ds.Periods
	}
	sub := filterDataset(ds, locs, periods)
	var rep workforce.ValidationReport
	var err error
	if req.Group == nil || *req.Group {
		// grouped while emitted, members to a spill file (validation_exports.go)
		rep, err = s.validateGrouped(a.Org.ID, s.compForCtx(a), sub, locs, periods, req.Tier)
	} else {
		rep, err = safeCall(func() workforce.ValidationReport { return s.compForCtx(a).Validate(sub, locs, periods, req.Tier) })
	}
	if err != nil {
		return errf(http.StatusInternalServerError, "compliance_failed", "validation could not be completed")
	}
	platformReleaseValidationHeap(len(sub.Months))
	writeJSON(w, http.StatusOK, rep)
	return nil
}

// platformLargeValidationMonths is the record count from which a validation's
// working set is collected before its report is encoded.
const platformLargeValidationMonths = 20_000

// platformReleaseValidationHeap collects once after a large validation. The
// collector's heap goal is set from the live set marked mid-run (dataset plus
// prepared records, about 0.7 GB at 100,000 employees), so without this the
// report encoding (about 60 MB of register blocks) grows the heap towards
// twice that before the engine's garbage is reclaimed.
func platformReleaseValidationHeap(months int) {
	if months >= platformLargeValidationMonths {
		runtime.GC()
	}
}

func (s *Server) handleRestructure(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	var req struct {
		DatasetID string `json:"dataset_id"`
		Period    string `json:"period"`
	}
	if e := decodeJSON(r, &req); e != nil {
		return e
	}
	if !validPeriod(req.Period) {
		return errf(http.StatusBadRequest, "invalid_period", "period must be YYYY-MM")
	}
	ds, _, e := s.scopeFor(a, req.DatasetID, nil, nil)
	if e != nil {
		return e
	}
	if e := s.requireTier(a.Org.ID, workforce.TierPlatinum); e != nil {
		return e
	}
	rep, err := safeCall(func() workforce.RestructureReport { return s.compForCtx(a).Restructure(ds, req.Period) })
	if err != nil {
		return errf(http.StatusInternalServerError, "compliance_failed", "restructure analysis could not be completed")
	}
	writeJSON(w, http.StatusOK, rep)
	return nil
}

var inspections = []string{"", "labour", "pf", "esi", "pt", "lwf", "factory", "bocw"}

func (s *Server) checkBundleRequest(a *authCtx, req *workforce.BundleRequest) (workforce.Dataset, []workforce.Location, *apiError) {
	if !validPeriod(req.PeriodFrom) || !validPeriod(req.PeriodTo) {
		return workforce.Dataset{}, nil, errf(http.StatusBadRequest, "invalid_period", "period_from and period_to must be YYYY-MM")
	}
	if req.PeriodFrom > req.PeriodTo {
		return workforce.Dataset{}, nil, errf(http.StatusBadRequest, "invalid_period", "period_from must not be after period_to")
	}
	if len(periodsBetween(req.PeriodFrom, req.PeriodTo)) > 36 {
		return workforce.Dataset{}, nil, errf(http.StatusBadRequest, "invalid_period", "at most 36 months per request")
	}
	if !contains(inspections, req.Inspection) {
		return workforce.Dataset{}, nil, errf(http.StatusBadRequest, "invalid_inspection", "inspection must be one of labour, pf, esi, pt, lwf, factory, bocw or empty")
	}
	for i, c := range req.ActCodes {
		req.ActCodes[i] = strings.ToLower(strings.TrimSpace(c))
	}
	for _, id := range req.FormatIDs {
		if _, ok := s.libFor(a.Org.ID).Get(id); !ok { // phase 2 D
			return workforce.Dataset{}, nil, errf(http.StatusUnprocessableEntity, "unknown_format", "unknown format_id %q", id)
		}
	}
	if a.scoped() && len(req.LocationIDs) == 0 {
		// Stored with the bundle, so the worker renders the same scope.
		req.LocationIDs = append([]string{}, a.LocationIDs...)
	}
	return s.scopeFor(a, req.DatasetID, req.LocationIDs, req.Zones)
}

func (s *Server) resolve(locs []workforce.Location, req workforce.BundleRequest) ([]workforce.Applicability, *apiError) {
	lib := s.lib
	if len(locs) > 0 {
		lib = s.libFor(locs[0].OrgID) // phase 2 D: + builder publications for this org
	}
	items, err := safeCall(func() []workforce.Applicability { return s.comp.Resolve(lib, locs, req) })
	if err != nil {
		return nil, errf(http.StatusInternalServerError, "compliance_failed", "applicability could not be resolved")
	}
	// Defence in depth: never return items for locations outside the scope.
	in := map[string]bool{}
	for _, l := range locs {
		in[l.ID] = true
	}
	out := []workforce.Applicability{}
	for _, it := range items {
		if in[it.LocationID] {
			out = append(out, it)
		}
	}
	return out, nil
}

func (s *Server) handleApplicability(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	var req workforce.BundleRequest
	if e := decodeJSON(r, &req); e != nil {
		return e
	}
	_, locs, e := s.checkBundleRequest(a, &req)
	if e != nil {
		return e
	}
	items, e := s.resolve(locs, req)
	if e != nil {
		return e
	}
	items = s.applicabilityPerContractor(a.Org.ID, items) // one CLRA row per contractor (location_profile.go)
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
	return nil
}

const maxConcurrentPreviews = 2
