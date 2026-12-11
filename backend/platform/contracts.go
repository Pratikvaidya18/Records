// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

// Phase 2, workstream A: contractor employers and client sites (CTR01) and
// worker assignments and audience views (CTR02).
//
// A contractor tenant's own legal identity is its default entity (kind
// employer). Each Contract links that employer to a principal employer's
// site (a Location of the tenant) with the work order, interval, licences
// and a headcount cap. Saving a contract writes the principal employer's
// name and address, the contractor's name, the nature of work and the CLRA
// licence number onto the site location in the same store write, so the
// registers and applicability for that site print the contract's details
// in their header fields (loc.principal_employer, loc.contractor,
// loc.nature_of_work, loc.registrations.clra_licence). When two contracts
// share a site, the most recently saved one is printed and both are flagged
// as overlapping.
//
// Assignments place workers (employee codes of the latest dataset) on a
// contract for a run of months; one worker cannot be on two contracts in
// the same month. The principal-employer audience view lists only workers
// assigned to that principal employer's site, with identifiers masked and a
// label that it is a convenience preview, not the statutory register.

import (
	"errors"
	"net/http"
	"sort"
	"strings"

	"interim-registers/workforce"
)

func (s *Server) registerContractRoutes() {
	rt := s.router
	rt.addCap("GET", "/contracts", "contract.read", s.handleListContracts)
	rt.addCap("POST", "/contracts", "contract.write", s.handleCreateContract)
	rt.addCap("GET", "/contracts/{id}", "contract.read", s.handleGetContract)
	rt.addCap("PUT", "/contracts/{id}", "contract.write", s.handleUpdateContract)
	rt.addCap("DELETE", "/contracts/{id}", "contract.write", s.handleDeleteContract)
	rt.addCap("GET", "/contracts/{id}/assignments", "assignment.read", s.handleListAssignments)
	rt.addCap("POST", "/contracts/{id}/assignments", "assignment.write", s.handleAddAssignments)
	rt.addCap("DELETE", "/contracts/{id}/assignments/{aid}", "assignment.write", s.handleDeleteAssignment)
	rt.addCap("GET", "/contracts/{id}/audience", "assignment.read", s.handleAudience)
}

var contractLicenceKeys = []string{"clra_licence", "pe_registration", "bocw_registration", "ismw_licence"}

type contractInput struct {
	PrincipalEmployerName    string            `json:"principal_employer_name"`
	PrincipalEmployerAddress string            `json:"principal_employer_address"`
	LocationID               string            `json:"location_id"`
	WorkOrder                string            `json:"work_order"`
	NatureOfWork             string            `json:"nature_of_work"`
	StartDate                string            `json:"start_date"`
	EndDate                  string            `json:"end_date"`
	Licences                 map[string]string `json:"licences"`
	// LicenceExpiry is the CLRA licence expiry (YYYY-MM-DD). Absent keeps the
	// stored value (an older client that does not send it must not wipe it);
	// an empty string clears it.
	LicenceExpiry *string `json:"licence_expiry"`
	HeadcountCap  int     `json:"headcount_cap"`
	Version       int     `json:"version"`
}

func (s *Server) requireContractor(a *authCtx) *apiError {
	if a.Org.Kind != "contractor" {
		return errf(http.StatusNotFound, "not_a_contractor", "contracts exist only in contractor organisations")
	}
	return nil
}

func (s *Server) normaliseContract(a *authCtx, in contractInput, base Contract) (Contract, *workforce.Location, []string) {
	var errs []string
	c := base
	var ok bool
	if c.PrincipalEmployerName, ok = cleanText(in.PrincipalEmployerName, 160); !ok || c.PrincipalEmployerName == "" {
		errs = append(errs, "principal_employer_name is required (max 160 characters)")
	}
	if c.PrincipalEmployerAddress, ok = cleanText(in.PrincipalEmployerAddress, 300); !ok || c.PrincipalEmployerAddress == "" {
		errs = append(errs, "principal_employer_address is required (max 300 characters)")
	}
	if c.WorkOrder, ok = cleanText(in.WorkOrder, 80); !ok || c.WorkOrder == "" {
		errs = append(errs, "work_order is required (max 80 characters)")
	}
	if c.NatureOfWork, ok = cleanText(in.NatureOfWork, 200); !ok {
		errs = append(errs, "nature_of_work must be plain text (max 200 characters)")
	}
	if !validDate(in.StartDate) || !validDate(in.EndDate) {
		errs = append(errs, "start_date and end_date are required (YYYY-MM-DD)")
	} else if in.EndDate < in.StartDate {
		errs = append(errs, "end_date must not be before start_date")
	}
	c.StartDate, c.EndDate = in.StartDate, in.EndDate
	if in.HeadcountCap < 1 || in.HeadcountCap > 100000 {
		errs = append(errs, "headcount_cap must be between 1 and 100000")
	}
	c.HeadcountCap = in.HeadcountCap
	c.Licences = map[string]string{}
	for k, v := range in.Licences {
		if !contains(contractLicenceKeys, k) {
			errs = append(errs, "unknown licence key "+quote(k)+"; allowed: "+strings.Join(contractLicenceKeys, ", "))
			continue
		}
		v, ok := cleanText(v, 80)
		if !ok {
			errs = append(errs, "licence numbers must be plain text (max 80 characters)")
			continue
		}
		if v != "" {
			c.Licences[k] = v
		}
	}
	if in.LicenceExpiry != nil {
		exp := strings.TrimSpace(*in.LicenceExpiry)
		if exp != "" && !validDate(exp) {
			errs = append(errs, "licence_expiry must be YYYY-MM-DD")
		} else {
			c.LicenceExpiry = exp
		}
	}
	var loc *workforce.Location
	if l, err := s.repo.Location(a.Org.ID, in.LocationID); err != nil || !a.inScope(l.ID) {
		errs = append(errs, "location_id must be one of your sites")
	} else {
		loc = &l
		c.LocationID = l.ID
	}
	if base.ID != "" && base.LocationID != in.LocationID {
		if as, err := s.repo.ListAssignments(a.Org.ID); err == nil {
			for _, x := range as {
				if x.ContractID == base.ID {
					errs = append(errs, "the site cannot change while workers are assigned; remove the assignments first")
					break
				}
			}
		}
	}
	return c, loc, errs
}

// contractSyncSite writes the contract's principal employer details onto the site.
func contractSyncSite(l workforce.Location, c Contract, employer Entity) workforce.Location {
	l.PrincipalEmployer = c.PrincipalEmployerName + ", " + c.PrincipalEmployerAddress
	l.Contractor = employer.Name
	if employer.Address != "" {
		l.Contractor += ", " + employer.Address
	}
	if c.NatureOfWork != "" {
		l.NatureOfWork = c.NatureOfWork
	}
	if !contains(l.EstablishmentTypes, "contractor_site") {
		l.EstablishmentTypes = append(append([]string{}, l.EstablishmentTypes...), "contractor_site")
	}
	reg := map[string]string{}
	for k, v := range l.Registrations {
		reg[k] = v
	}
	if v := c.Licences["clra_licence"]; v != "" {
		reg["clra_licence"] = v
	}
	if len(reg) > 0 {
		l.Registrations = reg
	}
	if l.EntityID == "" {
		l.EntityID = employer.ID
	}
	return l
}

func contractStatus(c Contract, today string) string {
	switch {
	case c.StartDate > today:
		return "upcoming"
	case c.EndDate < today:
		return "expired"
	}
	return "active"
}

func contractMonthOf(date string) string {
	if len(date) >= 7 {
		return date[:7]
	}
	return date
}

func contractPeriodsOverlap(af, at, bf, bt string) bool { return af <= bt && bf <= at }

type contractListView struct {
	Contract
	Status       string   `json:"status"`
	LocationName string   `json:"location_name"`
	LocationCity string   `json:"location_city"`
	EmployerName string   `json:"employer_name"`
	Assigned     int      `json:"assigned"`        // distinct workers in Period
	Period       string   `json:"assigned_period"` // the month Assigned counts
	Overlaps     []string `json:"overlaps"`        // other contracts at the same site in an overlapping interval
	Issues       []string `json:"issues"`          // missing client-site facts
}

func (s *Server) contractViews(a *authCtx, cs []Contract, period string) ([]contractListView, error) {
	locs, err := s.repo.ListLocations(a.Org.ID)
	if err != nil {
		return nil, err
	}
	byLoc := map[string]workforce.Location{}
	for _, l := range locs {
		byLoc[l.ID] = l
	}
	all, err := s.repo.ListContracts(a.Org.ID)
	if err != nil {
		return nil, err
	}
	as, err := s.repo.ListAssignments(a.Org.ID)
	if err != nil {
		return nil, err
	}
	ents, _ := s.repo.ListEntities(a.Org.ID)
	entName := map[string]string{}
	for _, e := range ents {
		entName[e.ID] = e.Name
	}
	today := s.now().Format("2006-01-02")
	out := []contractListView{}
	for _, c := range cs {
		v := contractListView{Contract: c, Status: contractStatus(c, today), Overlaps: []string{}, Issues: []string{}, Period: period,
			EmployerName: entName[c.EmployerEntityID]}
		l := byLoc[c.LocationID]
		v.LocationName, v.LocationCity = l.Name, l.City
		for _, o := range all {
			if o.ID != c.ID && o.LocationID == c.LocationID && o.StartDate <= c.EndDate && c.StartDate <= o.EndDate {
				v.Overlaps = append(v.Overlaps, o.ID)
			}
		}
		if c.Licences["clra_licence"] == "" {
			v.Issues = append(v.Issues, "No CLRA licence number recorded")
		} else if c.LicenceExpiry != "" && c.LicenceExpiry < today {
			v.Issues = append(v.Issues, "The CLRA licence expired on "+c.LicenceExpiry)
		}
		if l.State == "" {
			v.Issues = append(v.Issues, "The site has no state")
		}
		seen := map[string]bool{}
		for _, x := range as {
			if x.ContractID == c.ID && contractPeriodsOverlap(x.PeriodFrom, x.PeriodTo, period, period) && !seen[x.EmployeeCode] {
				seen[x.EmployeeCode] = true
				v.Assigned++
			}
		}
		out = append(out, v)
	}
	return out, nil
}

// contextPeriod: the caller's context period, else the current month.
func (s *Server) contextPeriod(a *authCtx, q string) string {
	if validPeriod(q) {
		return q
	}
	if validPeriod(a.Ctx.Period) {
		return a.Ctx.Period
	}
	return s.now().Format("2006-01")
}

func (s *Server) handleListContracts(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	if e := s.requireContractor(a); e != nil {
		return e
	}
	cs, err := s.repo.ListContracts(a.Org.ID)
	if err != nil {
		return repoErr(err)
	}
	in := cs[:0:0]
	for _, c := range cs {
		if a.inScope(c.LocationID) {
			in = append(in, c)
		}
	}
	period := s.contextPeriod(a, r.URL.Query().Get("period"))
	views, err := s.contractViews(a, in, period)
	if err != nil {
		return repoErr(err)
	}
	emp, _ := s.defaultEntity(a.Org.ID)
	locs, _ := s.repo.ListLocations(a.Org.ID)
	type siteRef struct {
		ID                 string   `json:"id"`
		Name               string   `json:"name"`
		City               string   `json:"city"`
		State              string   `json:"state"`
		EstablishmentTypes []string `json:"establishment_types"`
	}
	sites := []siteRef{}
	for _, l := range locs {
		if a.inScope(l.ID) {
			sites = append(sites, siteRef{ID: l.ID, Name: l.Name, City: l.City, State: l.State, EstablishmentTypes: l.EstablishmentTypes})
		}
	}
	views, next := entityPage(views, r, func(v contractListView) string { return v.ID }, 200, 1000)
	writeJSON(w, http.StatusOK, map[string]any{"items": views, "next": next, "employer": emp, "sites": sites, "period": period,
		"licence_keys": contractLicenceKeys,
		"note":         "Saving a contract prints its principal employer, contractor and licence on the site's registers. Two contracts at one site are flagged: the site shows the most recently saved one."})
	return nil
}

func (s *Server) contractFromPath(a *authCtx, id string) (Contract, *apiError) {
	if e := s.requireContractor(a); e != nil {
		return Contract{}, e
	}
	c, err := s.repo.Contract(a.Org.ID, id)
	if err != nil {
		return c, repoErr(err)
	}
	if !a.inScope(c.LocationID) {
		return c, errNotFoundAPI
	}
	return c, nil
}

func (s *Server) handleGetContract(w http.ResponseWriter, r *http.Request, p params, a *authCtx) *apiError {
	c, ae := s.contractFromPath(a, p["id"])
	if ae != nil {
		return ae
	}
	views, err := s.contractViews(a, []Contract{c}, s.contextPeriod(a, r.URL.Query().Get("period")))
	if err != nil {
		return repoErr(err)
	}
	writeJSON(w, http.StatusOK, views[0])
	return nil
}

func (s *Server) saveContract(w http.ResponseWriter, a *authCtx, in contractInput, base Contract) *apiError {
	c, loc, errs := s.normaliseContract(a, in, base)
	if len(errs) > 0 {
		return validationErr(errs)
	}
	emp, err := s.defaultEntity(a.Org.ID)
	if err != nil {
		return repoErr(err)
	}
	now := s.now()
	status := http.StatusOK
	if base.ID == "" {
		c.ID, c.OrgID, c.Version, c.CreatedAt, c.EmployerEntityID = newID("ctr_"), a.Org.ID, 1, now, emp.ID
		status = http.StatusCreated
	} else {
		c.Version = base.Version + 1
	}
	c.UpdatedAt = now
	site := contractSyncSite(*loc, c, emp)
	if err := s.repo.PutContract(c, &site, in.Version); err != nil {
		if errors.Is(err, ErrVersionConflict) {
			return errf(http.StatusConflict, "version_conflict", "someone else changed this contract; reload and apply your change again")
		}
		return repoErr(err)
	}
	views, err := s.contractViews(a, []Contract{c}, s.contextPeriod(a, ""))
	if err != nil {
		return repoErr(err)
	}
	writeJSON(w, status, views[0])
	return nil
}

func (s *Server) handleCreateContract(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	if e := s.requireContractor(a); e != nil {
		return e
	}
	var in contractInput
	if e := decodeJSON(r, &in); e != nil {
		return e
	}
	in.Version = 0
	return s.saveContract(w, a, in, Contract{})
}

func (s *Server) handleUpdateContract(w http.ResponseWriter, r *http.Request, p params, a *authCtx) *apiError {
	c, ae := s.contractFromPath(a, p["id"])
	if ae != nil {
		return ae
	}
	var in contractInput
	if e := decodeJSON(r, &in); e != nil {
		return e
	}
	if in.Version <= 0 {
		return validationErr([]string{"version is required (the contract version you edited)"})
	}
	return s.saveContract(w, a, in, c)
}

func (s *Server) handleDeleteContract(w http.ResponseWriter, r *http.Request, p params, a *authCtx) *apiError {
	c, ae := s.contractFromPath(a, p["id"])
	if ae != nil {
		return ae
	}
	if err := s.repo.DeleteContract(a.Org.ID, c.ID); err != nil {
		if errors.Is(err, ErrConflict) {
			return errf(http.StatusConflict, "contract_has_assignments", "remove the worker assignments before deleting the contract")
		}
		return repoErr(err)
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

// latestWorkers: employees of the newest dataset that has any employee the
// caller may see, with that dataset's id.
func (s *Server) latestWorkers(a *authCtx) ([]workforce.Employee, workforce.Dataset, error) {
	ds, err := s.repo.ListDatasets(a.Org.ID)
	if err != nil {
		return nil, workforce.Dataset{}, err
	}
	sort.SliceStable(ds, func(i, j int) bool { return ds[i].CreatedAt.After(ds[j].CreatedAt) })
	for _, d := range ds {
		var out []workforce.Employee
		for _, e := range d.Employees {
			if a.inScope(e.LocationID) {
				out = append(out, e)
			}
		}
		if len(out) > 0 {
			return out, d, nil
		}
	}
	return nil, workforce.Dataset{}, nil
}

type contractAssignmentView struct {
	Assignment
	Concurrent bool `json:"concurrent"` // also on another contract in an overlapping period (should not happen)
}

func (s *Server) handleListAssignments(w http.ResponseWriter, r *http.Request, p params, a *authCtx) *apiError {
	c, ae := s.contractFromPath(a, p["id"])
	if ae != nil {
		return ae
	}
	period := r.URL.Query().Get("period")
	if period != "" && !validPeriod(period) {
		return errf(http.StatusBadRequest, "bad_period", "period must be YYYY-MM")
	}
	as, err := s.repo.ListAssignments(a.Org.ID)
	if err != nil {
		return repoErr(err)
	}
	orgTestItems := []contractAssignmentView{}
	for _, x := range as {
		if x.ContractID != c.ID || (period != "" && !contractPeriodsOverlap(x.PeriodFrom, x.PeriodTo, period, period)) {
			continue
		}
		v := contractAssignmentView{Assignment: x}
		for _, y := range as {
			if y.ID != x.ID && y.EmployeeCode == x.EmployeeCode && y.ContractID != x.ContractID && contractPeriodsOverlap(x.PeriodFrom, x.PeriodTo, y.PeriodFrom, y.PeriodTo) {
				v.Concurrent = true
			}
		}
		orgTestItems = append(orgTestItems, v)
	}
	emps, ds, err := s.latestWorkers(a)
	if err != nil {
		return repoErr(err)
	}
	type candidate struct {
		Code        string   `json:"code"`
		Name        string   `json:"name"`
		Designation string   `json:"designation,omitempty"`
		LocationID  string   `json:"location_id"`
		AtSite      bool     `json:"at_site"`
		Busy        []string `json:"assigned_periods"` // "<from>..<to> <contract work order>"
	}
	cs, _ := s.repo.ListContracts(a.Org.ID)
	wo := map[string]string{}
	for _, x := range cs {
		wo[x.ID] = x.WorkOrder
	}
	cands := []candidate{}
	for _, e := range emps {
		cd := candidate{Code: e.Code, Name: e.Name, Designation: e.Designation, LocationID: e.LocationID, AtSite: e.LocationID == c.LocationID, Busy: []string{}}
		for _, x := range as {
			if x.EmployeeCode == e.Code {
				cd.Busy = append(cd.Busy, x.PeriodFrom+".."+x.PeriodTo+" "+wo[x.ContractID])
			}
		}
		cands = append(cands, cd)
	}
	sort.SliceStable(cands, func(i, j int) bool { return cands[i].AtSite && !cands[j].AtSite })
	views, err := s.contractViews(a, []Contract{c}, s.contextPeriod(a, period))
	if err != nil {
		return repoErr(err)
	}
	writeJSON(w, http.StatusOK, map[string]any{"contract": views[0], "items": orgTestItems, "candidates": cands, "dataset_id": ds.ID, "dataset_name": ds.Name,
		"periods": ds.Periods, "contract_months": [2]string{contractMonthOf(c.StartDate), contractMonthOf(c.EndDate)}})
	return nil
}

func (s *Server) handleAddAssignments(w http.ResponseWriter, r *http.Request, p params, a *authCtx) *apiError {
	c, ae := s.contractFromPath(a, p["id"])
	if ae != nil {
		return ae
	}
	var in struct {
		EmployeeCodes []string `json:"employee_codes"`
		PeriodFrom    string   `json:"period_from"`
		PeriodTo      string   `json:"period_to"`
	}
	if e := decodeJSON(r, &in); e != nil {
		return e
	}
	var errs []string
	if !validPeriod(in.PeriodFrom) || !validPeriod(in.PeriodTo) || in.PeriodTo < in.PeriodFrom {
		errs = append(errs, "period_from and period_to are required (YYYY-MM, from ≤ to)")
	} else if in.PeriodFrom < contractMonthOf(c.StartDate) || in.PeriodTo > contractMonthOf(c.EndDate) {
		errs = append(errs, "the assignment must fall within the contract ("+contractMonthOf(c.StartDate)+" to "+contractMonthOf(c.EndDate)+")")
	}
	if len(in.EmployeeCodes) == 0 || len(in.EmployeeCodes) > 500 {
		errs = append(errs, "choose between 1 and 500 workers")
	}
	emps, _, err := s.latestWorkers(a)
	if err != nil {
		return repoErr(err)
	}
	byCode := map[string]workforce.Employee{}
	for _, e := range emps {
		byCode[e.Code] = e
	}
	seen := map[string]bool{}
	var add []Assignment
	now := s.now()
	for _, code := range in.EmployeeCodes {
		e, ok := byCode[code]
		if !ok {
			errs = append(errs, "unmatched worker "+quote(code)+": not in your latest dataset")
			continue
		}
		if seen[code] {
			continue
		}
		seen[code] = true
		add = append(add, Assignment{ID: newID("asg_"), OrgID: a.Org.ID, ContractID: c.ID, LocationID: c.LocationID, EmployeeCode: code,
			EmployeeName: e.Name, PeriodFrom: in.PeriodFrom, PeriodTo: in.PeriodTo, CreatedBy: a.User.ID, CreatedAt: now})
	}
	if len(errs) > 0 {
		return validationErr(errs)
	}
	var conflict *apiError
	err = s.repo.AddAssignments(a.Org.ID, add, func(existing []Assignment) error {
		var overlaps []string
		for _, n := range add {
			for _, x := range existing {
				if x.EmployeeCode == n.EmployeeCode && contractPeriodsOverlap(n.PeriodFrom, n.PeriodTo, x.PeriodFrom, x.PeriodTo) {
					where := "this contract"
					if x.ContractID != c.ID {
						where = "another contract"
					}
					overlaps = append(overlaps, n.EmployeeName+" ("+n.EmployeeCode+") is already assigned to "+where+" for "+x.PeriodFrom+" to "+x.PeriodTo)
				}
			}
		}
		if len(overlaps) > 0 {
			conflict = &apiError{Status: http.StatusConflict, Code: "overlapping_assignment", Msg: strings.Join(overlaps, "; "),
				Extra: map[string]any{"errors": overlaps}}
			return ErrConflict
		}
		for _, pd := range periodsBetween(in.PeriodFrom, in.PeriodTo) {
			n := map[string]bool{}
			for _, x := range existing {
				if x.ContractID == c.ID && contractPeriodsOverlap(x.PeriodFrom, x.PeriodTo, pd, pd) {
					n[x.EmployeeCode] = true
				}
			}
			for _, x := range add {
				n[x.EmployeeCode] = true
			}
			if len(n) > c.HeadcountCap {
				conflict = &apiError{Status: http.StatusUnprocessableEntity, Code: "headcount_cap_exceeded",
					Msg: "this would place " + itoa(len(n)) + " workers on the contract in " + pd + "; the headcount cap is " + itoa(c.HeadcountCap)}
				return ErrConflict
			}
		}
		return nil
	})
	if conflict != nil {
		return conflict
	}
	if err != nil {
		return repoErr(err)
	}
	writeJSON(w, http.StatusCreated, map[string]any{"items": add})
	return nil
}

func (s *Server) handleDeleteAssignment(w http.ResponseWriter, r *http.Request, p params, a *authCtx) *apiError {
	c, ae := s.contractFromPath(a, p["id"])
	if ae != nil {
		return ae
	}
	if err := s.repo.DeleteAssignment(a.Org.ID, c.ID, p["aid"]); err != nil {
		return repoErr(err)
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

func contractMaskTail(v string, keep int) string {
	if v == "" {
		return ""
	}
	if len(v) <= keep {
		return strings.Repeat("X", len(v))
	}
	return strings.Repeat("X", len(v)-keep) + v[len(v)-keep:]
}

// handleAudience: the worker list one audience may see for one month.
// principal_employer: only workers assigned to this principal employer's
// site under its contracts, identifiers masked. contractor: the
// contractor's own full view of this contract's workers.
func (s *Server) handleAudience(w http.ResponseWriter, r *http.Request, p params, a *authCtx) *apiError {
	c, ae := s.contractFromPath(a, p["id"])
	if ae != nil {
		return ae
	}
	q := r.URL.Query()
	view := q.Get("view")
	if view == "" {
		view = "principal_employer"
	}
	if view != "principal_employer" && view != "contractor" {
		return errf(http.StatusBadRequest, "forbidden_audience", "view must be principal_employer or contractor")
	}
	period := q.Get("period")
	if !validPeriod(period) {
		return errf(http.StatusBadRequest, "bad_period", "period is required (YYYY-MM)")
	}
	cs, err := s.repo.ListContracts(a.Org.ID)
	if err != nil {
		return repoErr(err)
	}
	include := map[string]bool{c.ID: true}
	if view == "principal_employer" {
		for _, x := range cs {
			if x.LocationID == c.LocationID && strings.EqualFold(x.PrincipalEmployerName, c.PrincipalEmployerName) {
				include[x.ID] = true
			}
		}
	}
	as, err := s.repo.ListAssignments(a.Org.ID)
	if err != nil {
		return repoErr(err)
	}
	emps, ds, err := s.latestWorkers(a)
	if err != nil {
		return repoErr(err)
	}
	byCode := map[string]workforce.Employee{}
	for _, e := range emps {
		byCode[e.Code] = e
	}
	month := map[string]workforce.MonthRecord{}
	for _, m := range ds.Months {
		if m.Period == period {
			month[m.EmployeeCode] = m
		}
	}
	type row struct {
		Code          string `json:"code"`
		Name          string `json:"name"`
		Designation   string `json:"designation,omitempty"`
		SkillCategory string `json:"skill_category,omitempty"`
		UAN           string `json:"uan,omitempty"`
		ESINo         string `json:"esi_no,omitempty"`
		DOB           string `json:"dob,omitempty"`
		FatherSpouse  string `json:"father_or_spouse,omitempty"`
		DaysWorked    string `json:"days_worked,omitempty"`
		Gross         string `json:"gross,omitempty"`
		NetPaid       string `json:"net_paid,omitempty"`
		PaymentDate   string `json:"payment_date,omitempty"`
		Assigned      string `json:"assigned"`
	}
	rows := []row{}
	seen := map[string]bool{}
	for _, x := range as {
		if !include[x.ContractID] || !contractPeriodsOverlap(x.PeriodFrom, x.PeriodTo, period, period) || seen[x.EmployeeCode] {
			continue
		}
		seen[x.EmployeeCode] = true
		e := byCode[x.EmployeeCode]
		m := month[x.EmployeeCode]
		rw := row{Code: x.EmployeeCode, Name: x.EmployeeName, Designation: e.Designation, SkillCategory: e.SkillCategory,
			DaysWorked: m.DaysWorked, NetPaid: m.NetPaid, PaymentDate: m.PaymentDate, Assigned: x.PeriodFrom + " to " + x.PeriodTo}
		if view == "contractor" {
			rw.UAN, rw.ESINo, rw.DOB, rw.FatherSpouse, rw.Gross = e.UAN, e.ESINo, e.DOB, e.FatherOrSpouse, m.Gross
		} else {
			rw.UAN, rw.ESINo = contractMaskTail(e.UAN, 4), contractMaskTail(e.ESINo, 4)
		}
		rows = append(rows, rw)
	}
	sort.Slice(rows, func(i, j int) bool { return rows[i].Name < rows[j].Name })
	out := map[string]any{"view": view, "period": period, "contract_id": c.ID, "principal_employer": c.PrincipalEmployerName,
		"site_location_id": c.LocationID, "items": rows, "dataset_id": ds.ID}
	if view == "principal_employer" {
		out["label"] = "Convenience preview for the principal employer — not the statutory register. Identifiers are masked; the statutory master is unchanged."
		out["redacted_fields"] = []string{"uan (last 4 shown)", "esi_no (last 4 shown)", "date of birth", "father or spouse name", "address", "bank details", "gross wages and deductions"}
		out["statutory"] = false
	} else {
		out["label"] = "Contractor's own view of this contract's workers. Contains personal identifiers: do not share outside the contractor."
		out["redacted_fields"] = []string{}
		out["statutory"] = false
	}
	writeJSON(w, http.StatusOK, out)
	return nil
}
