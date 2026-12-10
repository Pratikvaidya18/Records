// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

// Staging spot-check t39 (items 1 and 2). The portfolio stage must follow
// the month the desk chose, and must mean what the journey screens mean:
//   - the dataset is the one holding that month for the client;
//   - the pack, its download and its missing facts are that month's pack;
//   - Mapping: a file uploaded for the client and not yet converted, while
//     the month has no data;
//   - Checks not run / Validation issues: the latest checks run on that
//     month for the client, their blocking failures and whether someone
//     marked them reviewed.
// GET /clients?period=YYYY-MM carries this per client as period_status, in
// the one list call (no call per client).

import (
	"net/http"
	"sort"
	"time"

	"interim-registers/workforce"
)

type portfolioPeriodDataset struct {
	ID      string   `json:"id"`
	Periods []string `json:"periods"`
}

type portfolioPeriodBundle struct {
	entityBundleRef
	MissingFacts *int `json:"missing_facts"`
}

type portfolioMappingStatus struct {
	// Status is none (nothing uploaded and no data for the month),
	// incomplete (a file is waiting to be mapped or converted) or complete
	// (the month's data is in).
	Status       string `json:"status"`
	PendingFiles int    `json:"pending_files"`
	Drafts       int    `json:"drafts"`
}

type portfolioValidationStatus struct {
	RunID    string    `json:"run_id"`
	Ran      bool      `json:"ran"`
	Findings int       `json:"findings"`
	Blocking int       `json:"blocking"`
	Reviewed bool      `json:"reviewed"`
	RanAt    time.Time `json:"ran_at"`
}

type portfolioPeriodStatus struct {
	Period     string                     `json:"period"`
	Dataset    *portfolioPeriodDataset    `json:"dataset"`
	Bundle     *portfolioPeriodBundle     `json:"bundle"`
	Mapping    portfolioMappingStatus     `json:"mapping"`
	Validation *portfolioValidationStatus `json:"validation"`
}

func (s *Server) registerPortfolioPeriodRoutes() {
	s.router.addCap("POST", "/validations/{id}/reviewed", "validation.run", s.handleValidationReviewed)
}

// validationAnswer is the POST /validations body: the report as before,
// plus the id of the stored summary (for "mark reviewed").
type validationAnswer struct {
	workforce.ValidationReport
	RunID string `json:"run_id,omitempty"`
}

// recordValidationRun keeps the summary of one check run. A failure to
// store it does not fail the checks; the run id is then empty.
func (s *Server) recordValidationRun(a *authCtx, ds workforce.Dataset, locs []workforce.Location, periods []string, tier string, rep workforce.ValidationReport) string {
	v := ValidationRun{ID: newID("vrun_"), OrgID: a.Org.ID, DatasetID: ds.ID, Periods: append([]string(nil), periods...),
		Tier: tier, Findings: len(rep.Findings), RanBy: a.User.ID, RanAt: s.now()}
	if a.activeEntity != nil {
		v.EntityID = a.activeEntity.ID
	}
	for _, l := range locs {
		v.LocationIDs = append(v.LocationIDs, l.ID)
	}
	for _, f := range rep.Findings {
		if f.Blocking {
			v.Blocking++
		}
	}
	// Nothing to review when nothing blocks (as ValidateRun.vue does).
	v.Reviewed = v.Blocking == 0
	if err := s.repo.PutValidationRun(v); err != nil {
		return ""
	}
	return v.ID
}

// handleValidationReviewed marks the blocking failures of one run reviewed,
// for the caller's active client and locations only.
func (s *Server) handleValidationReviewed(w http.ResponseWriter, r *http.Request, p params, a *authCtx) *apiError {
	id := p["id"]
	runs, err := s.repo.ListValidationRuns(a.Org.ID)
	if err != nil {
		return repoErr(err)
	}
	var run *ValidationRun
	for i := range runs {
		if runs[i].ID == id {
			run = &runs[i]
		}
	}
	if run == nil || !s.validationRunVisible(a, *run) {
		return errNotFoundAPI
	}
	now := s.now()
	v, err := s.repo.UpdateValidationRun(a.Org.ID, id, func(x *ValidationRun) error {
		x.Reviewed, x.ReviewedBy, x.ReviewedAt = true, a.User.ID, &now
		return nil
	})
	if err != nil {
		return repoErr(err)
	}
	writeJSON(w, http.StatusOK, v)
	return nil
}

func (s *Server) validationRunVisible(a *authCtx, v ValidationRun) bool {
	if v.EntityID != "" && a.activeEntity != nil && a.activeEntity.ID != v.EntityID {
		return false
	}
	if portfolioDesk(a) && v.EntityID != "" && a.activeEntity == nil {
		return false
	}
	for _, id := range v.LocationIDs {
		if !a.inScope(id) {
			return false
		}
	}
	return true
}

// fillPeriodStatus sets period_status on each listed row. Every input is
// read once for the whole list.
func (s *Server) fillPeriodStatus(a *authCtx, f entityOrgFacts, rows []portfolioClientRow, period string) {
	runs, _ := s.repo.ListValidationRuns(a.Org.ID) // newest first
	sessions, _ := s.repo.ListMappingSessions(a.Org.ID)
	now := s.now()
	pending := map[string][]MappingSession{}
	for _, ms := range sessions {
		if ms.EntityID == "" || ms.DatasetID != "" || ms.Ignored || !ms.ExpiresAt.After(now) {
			continue
		}
		pending[ms.EntityID] = append(pending[ms.EntityID], ms)
	}
	for i := range rows {
		e := rows[i].Entity
		in := a.visibleLocs(entityLocations(e, f.all, f.locs))
		rows[i].PeriodStatus = periodStatusFor(e, in, f, period, runs, pending[e.ID])
	}
}

// fillLatestPeriodStatus sets period_status for each row on the client's
// latest month: the newest month among its datasets and packs. A client with
// neither gets no period_status.
func (s *Server) fillLatestPeriodStatus(a *authCtx, f entityOrgFacts, rows []portfolioClientRow) {
	var runs []ValidationRun
	var pending map[string][]MappingSession
	loaded := false
	for i := range rows {
		e := rows[i].Entity
		in := a.visibleLocs(entityLocations(e, f.all, f.locs))
		period := latestClientPeriod(f, in)
		if period == "" {
			continue
		}
		if !loaded {
			runs, _ = s.repo.ListValidationRuns(a.Org.ID)
			sessions, _ := s.repo.ListMappingSessions(a.Org.ID)
			now := s.now()
			pending = map[string][]MappingSession{}
			for _, ms := range sessions {
				if ms.EntityID == "" || ms.DatasetID != "" || ms.Ignored || !ms.ExpiresAt.After(now) {
					continue
				}
				pending[ms.EntityID] = append(pending[ms.EntityID], ms)
			}
			loaded = true
		}
		rows[i].PeriodStatus = periodStatusFor(e, in, f, period, runs, pending[e.ID])
	}
}

// latestClientPeriod is the newest month in a dataset touching the client's
// locations, or the newest pack month of those locations.
func latestClientPeriod(f entityOrgFacts, in map[string]bool) string {
	if len(in) == 0 {
		return ""
	}
	latest := ""
	for _, d := range f.datasets {
		if !datasetTouches(d, in) {
			continue
		}
		for _, p := range d.Periods {
			if validPeriod(p) && p > latest {
				latest = p
			}
		}
	}
	for _, b := range f.bundles {
		if !entityBundleWithin(b, in) {
			continue
		}
		if p := b.Request.PeriodTo; validPeriod(p) && p > latest {
			latest = p
		}
	}
	return latest
}

func periodStatusFor(e Entity, in map[string]bool, f entityOrgFacts, period string, runs []ValidationRun, pending []MappingSession) *portfolioPeriodStatus {
	ps := &portfolioPeriodStatus{Period: period, Mapping: portfolioMappingStatus{Status: "none"}}
	if len(in) == 0 {
		return ps
	}
	// The newest dataset with this client's employees that holds the month.
	for _, d := range f.datasets {
		if !contains(d.Periods, period) || !datasetTouches(d, in) {
			continue
		}
		periods := append([]string(nil), d.Periods...)
		sort.Strings(periods)
		ps.Dataset = &portfolioPeriodDataset{ID: d.ID, Periods: periods}
		break
	}
	// The newest pack of the client's locations that covers the month.
	for _, b := range f.bundles {
		if !entityBundleWithin(b, in) || b.Request.PeriodFrom == "" || period < b.Request.PeriodFrom || period > b.Request.PeriodTo {
			continue
		}
		pb := &portfolioPeriodBundle{entityBundleRef: *entityBundleRefFrom(b)}
		if b.Status == "done" || b.Status == "partial" {
			m := 0
			for _, it := range b.Items {
				m += it.MissingCount
			}
			pb.MissingFacts = &m
		}
		ps.Bundle = pb
		break
	}
	switch {
	case ps.Dataset != nil:
		ps.Mapping.Status = "complete"
	case len(pending) > 0:
		ps.Mapping.Status = "incomplete"
		ps.Mapping.PendingFiles = len(pending)
		for _, ms := range pending {
			if ms.Draft != nil {
				ps.Mapping.Drafts++
			}
		}
	}
	// The latest checks on the month for this client (and its dataset, when
	// the month has one).
	for _, v := range runs {
		if !contains(v.Periods, period) || !validationRunFor(v, e, in) {
			continue
		}
		if ps.Dataset != nil && v.DatasetID != ps.Dataset.ID {
			continue
		}
		ps.Validation = &portfolioValidationStatus{RunID: v.ID, Ran: true, Findings: v.Findings, Blocking: v.Blocking,
			Reviewed: v.Reviewed || v.Blocking == 0, RanAt: v.RanAt}
		break
	}
	return ps
}

// datasetTouches: the dataset has an employee at one of the locations.
func datasetTouches(d workforce.Dataset, in map[string]bool) bool {
	for _, emp := range d.Employees {
		if in[emp.LocationID] {
			return true
		}
	}
	return false
}

// validationRunFor: the run was for this client, or (an older or
// non-desk run without a client) every location it checked is the
// client's.
func validationRunFor(v ValidationRun, e Entity, in map[string]bool) bool {
	if v.EntityID != "" {
		return v.EntityID == e.ID
	}
	if len(v.LocationIDs) == 0 {
		return false
	}
	for _, id := range v.LocationIDs {
		if !in[id] {
			return false
		}
	}
	return true
}
