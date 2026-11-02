package platform

// Month checklist for an upload (records-product-gaps): which sites have
// payroll rows for which months, so a month with no upload is seen at
// upload time and not after the registers come out empty.
//
//   GET /datasets/{id}/coverage?from=YYYY-MM&to=YYYY-MM
//
// Without from/to the range is the dataset's own first to last month. Sites
// are the ones the dataset has rows for (and, for a site-scoped member,
// only their sites).

import (
	"net/http"
	"sort"
	"time"
)

const coverageMaxMonths = 36

func (s *Server) registerCoverageRoutes() {
	s.router.addCap("GET", "/datasets/{id}/coverage", "source.read", s.handleDatasetCoverage)
}

func (s *Server) handleDatasetCoverage(w http.ResponseWriter, r *http.Request, p params, a *authCtx) *apiError {
	d, err := s.repo.Dataset(a.Org.ID, p["id"])
	if err != nil {
		return repoErr(err)
	}
	if a.scoped() {
		if d = s.scopedDataset(a, d); len(d.Months) == 0 && len(d.Employees) == 0 {
			return errNotFoundAPI
		}
	}
	type cell struct{ rows, emps int }
	cells := map[string]*cell{}
	empSeen := map[string]bool{}
	var locs []string
	from, to := r.URL.Query().Get("from"), r.URL.Query().Get("to")
	minP, maxP := "", ""
	for _, m := range d.Months {
		k := m.LocationID + "|" + m.Period
		c := cells[k]
		if c == nil {
			c = &cell{}
			cells[k] = c
		}
		c.rows++
		if !empSeen[k+"|"+m.EmployeeCode] {
			empSeen[k+"|"+m.EmployeeCode] = true
			c.emps++
		}
		if !contains(locs, m.LocationID) {
			locs = append(locs, m.LocationID)
		}
		if minP == "" || m.Period < minP {
			minP = m.Period
		}
		if m.Period > maxP {
			maxP = m.Period
		}
	}
	for _, v := range []string{from, to} {
		if v != "" {
			if _, err := time.Parse("2006-01", v); err != nil {
				return errf(http.StatusBadRequest, "invalid_period", "from and to are months as YYYY-MM")
			}
		}
	}
	if from == "" {
		from = minP
	}
	if to == "" {
		to = maxP
	}
	periods := []string{}
	if from != "" && to != "" {
		if from > to {
			return errf(http.StatusBadRequest, "invalid_period", "from is after to")
		}
		for q := from; q <= to; q = alertsMonthAdd(q, 1) {
			periods = append(periods, q)
			if len(periods) > coverageMaxMonths {
				return errf(http.StatusBadRequest, "range_too_long", "at most %d months", coverageMaxMonths)
			}
		}
	}
	names := map[string]string{}
	if ls, err := s.repo.ListLocations(a.Org.ID); err == nil {
		for _, l := range ls {
			names[l.ID] = l.Name
		}
	}
	sort.Slice(locs, func(i, j int) bool { return nonEmpty(names[locs[i]], locs[i]) < nonEmpty(names[locs[j]], locs[j]) })
	sites := []map[string]any{}
	gaps := 0
	for _, l := range locs {
		months := []map[string]any{}
		var missing []string
		for _, q := range periods {
			c := cells[l+"|"+q]
			if c == nil {
				missing = append(missing, q)
				months = append(months, map[string]any{"period": q, "status": "no_upload", "rows": 0, "employees": 0})
				continue
			}
			months = append(months, map[string]any{"period": q, "status": "uploaded", "rows": c.rows, "employees": c.emps})
		}
		gaps += len(missing)
		if missing == nil {
			missing = []string{}
		}
		sites = append(sites, map[string]any{"location_id": l, "location_name": nonEmpty(names[l], l), "months": months, "no_upload": missing})
	}
	note := "Every site has rows for every month in the range."
	if gaps > 0 {
		note = itoa(gaps) + " site-month(s) have no rows. Their registers would come out empty; upload them or leave them out of the run."
	}
	writeJSON(w, http.StatusOK, map[string]any{"dataset_id": d.ID, "periods": periods, "sites": sites, "no_upload_count": gaps, "note": note})
	return nil
}
