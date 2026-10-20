// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

// Employee transfer history (BRD R07.14, screen EMP-TR-01): an employee's
// dated site assignments, which registers of each site and month include
// them, and a dated correction that creates a new dataset version (the
// uploaded dataset is never changed).
//
//	GET  /datasets/{id}/transfers                          source.read
//	GET  /datasets/{id}/employees/{code}/transfers         source.read
//	POST /datasets/{id}/employees/{code}/transfers         source.write

import (
	"fmt"
	"net/http"
	"strings"
	"time"

	"interim-registers/workforce"
)

const transferMaxAssignments = 50

func (s *Server) registerTransferRoutes() {
	rt := s.router
	rt.addCap("GET", "/datasets/{id}/transfers", "source.read", s.handleListTransfers)
	rt.addCap("GET", "/datasets/{id}/employees/{code}/transfers", "source.read", s.handleEmployeeTransfers)
	rt.addCap("POST", "/datasets/{id}/employees/{code}/transfers", "source.write", s.handleCorrectTransfers)
}

// transferDataset loads a dataset as the caller may see it.
func (s *Server) transferDataset(a *authCtx, id string) (workforce.Dataset, *apiError) {
	d, err := s.repo.Dataset(a.Org.ID, id)
	if err != nil {
		return d, repoErr(err)
	}
	if a.scoped() {
		if d = s.scopedDataset(a, d); len(d.Employees) == 0 {
			return d, errNotFoundAPI
		}
	}
	return d, nil
}

func transferEmployee(d workforce.Dataset, code string) (int, bool) {
	for i, e := range d.Employees {
		if e.Code == code {
			return i, true
		}
	}
	return -1, false
}

func (s *Server) transferLocationNames(orgID string) map[string]string {
	out := map[string]string{}
	if locs, err := s.repo.ListLocations(orgID); err == nil {
		for _, l := range locs {
			out[l.ID] = l.Name
		}
	}
	return out
}

func (s *Server) handleListTransfers(w http.ResponseWriter, r *http.Request, p params, a *authCtx) *apiError {
	d, ae := s.transferDataset(a, p["id"])
	if ae != nil {
		return ae
	}
	names := s.transferLocationNames(a.Org.ID)
	type row struct {
		Code      string `json:"code"`
		Name      string `json:"name"`
		Transfers int    `json:"transfers"`
		Current   string `json:"current_site"`
	}
	out := []row{}
	for _, e := range d.Employees {
		if len(e.Assignments) > 1 {
			out = append(out, row{e.Code, e.Name, len(e.Assignments) - 1, names[e.Assignments[len(e.Assignments)-1].LocationID]})
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": out, "dataset": map[string]any{"id": d.ID, "name": d.Name, "parent_id": d.ParentID, "provenance": d.Provenance}})
	return nil
}

type transferSiteMonth struct {
	LocationID   string `json:"location_id"`
	LocationName string `json:"location_name"`
	Wages        bool   `json:"wages"`                  // a Monthly row at this site: wage, attendance and event registers
	Employment   bool   `json:"employment_register"`    // registers of employment, cards
	DOJ          string `json:"register_doj,omitempty"` // printed by site-based registers (joining_dates = site)
	DOL          string `json:"register_dol,omitempty"`
	CompanyDOJ   string `json:"company_doj,omitempty"` // printed by establishment registers (joining_dates = establishment)
	CompanyDOL   string `json:"company_dol,omitempty"`
}

// transferView: assignments with names and, per dataset period, each site
// whose registers include the employee and the dates they print.
func transferView(d workforce.Dataset, e workforce.Employee, names map[string]string) map[string]any {
	type as struct {
		workforce.EmployeeAssignment
		LocationName string `json:"location_name"`
	}
	assigns := []as{}
	sites := []string{}
	seen := map[string]bool{}
	for _, x := range e.Assignments {
		assigns = append(assigns, as{x, names[x.LocationID]})
		if !seen[x.LocationID] {
			seen[x.LocationID], sites = true, append(sites, x.LocationID)
		}
	}
	if len(e.Assignments) == 0 {
		sites = []string{e.LocationID}
	}
	wages := map[string]bool{}
	for _, m := range d.Months {
		if m.EmployeeCode == e.Code {
			wages[m.LocationID+"|"+m.Period] = true
			if !seen[m.LocationID] && len(e.Assignments) > 0 {
				seen[m.LocationID], sites = true, append(sites, m.LocationID)
			}
		}
	}
	type month struct {
		Period string              `json:"period"`
		Sites  []transferSiteMonth `json:"sites"`
	}
	months := []month{}
	for _, p := range d.Periods {
		mo := month{Period: p, Sites: []transferSiteMonth{}}
		for _, loc := range sites {
			sm := transferSiteMonth{LocationID: loc, LocationName: names[loc], Wages: wages[loc+"|"+p], Employment: assignedDuring(e, loc, p)}
			if sm.Employment {
				sm.DOJ, sm.DOL = e.DOJ, e.DOL
				sm.CompanyDOJ, sm.CompanyDOL = e.DOJ, e.DOL
				if len(e.Assignments) > 0 {
					sm.DOJ, sm.DOL = transferSiteDates(e, loc, p)
				}
			}
			if sm.Wages || sm.Employment {
				mo.Sites = append(mo.Sites, sm)
			}
		}
		months = append(months, mo)
	}
	return map[string]any{"employee": map[string]any{"code": e.Code, "name": e.Name, "doj": e.DOJ, "dol": e.DOL, "location_id": e.LocationID,
		"location_name": names[e.LocationID]}, "assignments": assigns, "periods": months,
		"dataset": map[string]any{"id": d.ID, "name": d.Name, "parent_id": d.ParentID, "provenance": d.Provenance}}
}

func (s *Server) handleEmployeeTransfers(w http.ResponseWriter, r *http.Request, p params, a *authCtx) *apiError {
	d, ae := s.transferDataset(a, p["id"])
	if ae != nil {
		return ae
	}
	i, ok := transferEmployee(d, p["code"])
	if !ok {
		return errNotFoundAPI
	}
	writeJSON(w, http.StatusOK, transferView(d, d.Employees[i], s.transferLocationNames(a.Org.ID)))
	return nil
}

// transferValidate checks corrected assignments: real dates in order, no
// overlap, known in-scope sites, and every wage row of the employee at a
// site they were assigned to that month.
func (s *Server) transferValidate(a *authCtx, d workforce.Dataset, e workforce.Employee, in []workforce.EmployeeAssignment) ([]workforce.EmployeeAssignment, []string) {
	var errs []string
	if len(in) == 0 || len(in) > transferMaxAssignments {
		return nil, []string{fmt.Sprintf("give 1 to %d site assignments", transferMaxAssignments)}
	}
	names := s.transferLocationNames(a.Org.ID)
	out := make([]workforce.EmployeeAssignment, 0, len(in))
	for i, x := range in {
		x.LocationID, x.From, x.To = strings.TrimSpace(x.LocationID), strings.TrimSpace(x.From), strings.TrimSpace(x.To)
		x.Reason, _ = cleanText(x.Reason, 120)
		n := i + 1
		if _, ok := names[x.LocationID]; !ok || !a.inScope(x.LocationID) {
			errs = append(errs, fmt.Sprintf("assignment %d: unknown site", n))
		}
		for _, d := range []string{x.From, x.To} {
			if d != "" {
				if _, err := time.Parse("2006-01-02", d); err != nil {
					errs = append(errs, fmt.Sprintf("assignment %d: %q is not a real date (YYYY-MM-DD)", n, d))
				}
			}
		}
		if x.From == "" && i > 0 {
			errs = append(errs, fmt.Sprintf("assignment %d: the first day at the site is required", n))
		}
		if x.To != "" && x.From != "" && x.To < x.From {
			errs = append(errs, fmt.Sprintf("assignment %d: the last day is before the first", n))
		}
		if i > 0 {
			prev := out[i-1]
			if prev.To == "" || prev.To >= x.From {
				errs = append(errs, fmt.Sprintf("assignment %d: starts before assignment %d ends; give each stay its last day", n, i))
			}
			if prev.LocationID == x.LocationID {
				errs = append(errs, fmt.Sprintf("assignment %d: the employee is already at this site", n))
			}
		}
		out = append(out, x)
	}
	if len(errs) > 0 {
		return nil, errs
	}
	probe := e
	probe.Assignments = out
	for _, m := range d.Months {
		if m.EmployeeCode == e.Code && !assignedDuring(probe, m.LocationID, m.Period) {
			errs = append(errs, fmt.Sprintf("wages for %s are at %s, where the employee would not be assigned that month", m.Period, names[m.LocationID]))
		}
	}
	return out, errs
}

func (s *Server) handleCorrectTransfers(w http.ResponseWriter, r *http.Request, p params, a *authCtx) *apiError {
	var in struct {
		Assignments []workforce.EmployeeAssignment `json:"assignments"`
		Reason      string                         `json:"reason"`
	}
	if e := decodeJSON(r, &in); e != nil {
		return e
	}
	reason, _ := cleanText(in.Reason, 300)
	d, err := s.repo.Dataset(a.Org.ID, p["id"])
	if err != nil {
		return repoErr(err)
	}
	i, ok := transferEmployee(d, p["code"])
	if !ok || !a.inScope(d.Employees[i].LocationID) {
		return errNotFoundAPI
	}
	for _, x := range d.Employees[i].Assignments {
		if !a.inScope(x.LocationID) {
			return errNotFoundAPI // part of the history is another site's
		}
	}
	as, errs := s.transferValidate(a, d, d.Employees[i], in.Assignments)
	if reason == "" {
		errs = append(errs, "give the reason for the correction")
	}
	if len(errs) > 0 {
		return validationErr(errs)
	}
	// A new version: the uploaded dataset is never changed (provenance).
	nd := d
	nd.ID, nd.ParentID, nd.CreatedAt = newID("ds_"), d.ID, s.now()
	nd.Provenance = fmt.Sprintf("transfer correction for employee %s by %s: %s", d.Employees[i].Code, a.User.Name, reason)
	nd.Employees = append([]workforce.Employee{}, d.Employees...)
	e := nd.Employees[i]
	e.Assignments, e.LocationID = as, as[0].LocationID
	if len(as) == 1 && as[0].From == "" && as[0].To == "" {
		e.Assignments = nil // one site throughout
	}
	nd.Employees[i] = e
	if err := s.repo.PutDataset(nd); err != nil {
		return repoErr(err)
	}
	writeJSON(w, http.StatusCreated, transferView(nd, e, s.transferLocationNames(a.Org.ID)))
	return nil
}
