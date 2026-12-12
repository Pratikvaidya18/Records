// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

// Owner sitemap CL-RUN-08..11 (middle layer viewers: employee, earnings,
// attendance/leave, accident) and CL-RUN-12 (derive state/location), part
// of RUN07 Facts. Each view lists the canonical values exactly as stored,
// with its required columns (Records-required or owner-mandatory in
// INPUT_SCHEMA, owner_supplied_unverified), summary tiles, a "missing
// required only" filter, lineage (row source and dataset provenance) and a
// standardised Excel export.

import (
	"fmt"
	"net/http"
	"sort"
	"strconv"
	"strings"

	"interim-registers/workforce"
)

func (s *Server) registerFactViewRoutes() {
	rt := s.router
	rt.addCap("GET", "/facts/views/{view}", "fact.read", s.handleFactView)
	rt.addCap("GET", "/facts/views/{view}/export.xlsx", "fact.read", s.handleFactViewExport)
	rt.addCap("GET", "/facts/locations", "fact.read", s.handleDeriveLocations)
}

var factViews = map[string]string{"employee": "employee", "earnings": "earnings", "attleave": "attleave", "accident": "accident"}

type factViewCol struct {
	ID       string   `json:"id"`
	Label    string   `json:"label"`
	Required bool     `json:"required"`
	Owner    []string `json:"owner_fields,omitempty"`
}

// viewColumns are the key columns plus every target of the data type.
func viewColumns(view string) []factViewCol {
	var out []factViewCol
	keys := []string{"employee_code", "location_name", "period"}
	if view == "employee" {
		keys = []string{"employee_code", "location_name"}
	}
	for _, k := range keys {
		t := targetIndex[k]
		out = append(out, factViewCol{ID: k, Label: t.Label, Required: true, Owner: t.OwnerFields})
	}
	for _, t := range mappingTargets() {
		if t.DataType != view {
			continue
		}
		out = append(out, factViewCol{ID: t.ID, Label: t.Label, Required: t.Required || t.OwnerMandatory, Owner: t.OwnerFields})
	}
	return out
}

// factMonthCol reads an input template Monthly/Attendance column of a record.
func factMonthCol(m workforce.MonthRecord, mv map[string]string, col string) string {
	switch {
	case strings.HasPrefix(col, "earn_"):
		return m.Earnings[strings.TrimPrefix(col, "earn_")]
	case strings.HasPrefix(col, "deduct_"):
		return m.Deductions[strings.TrimPrefix(col, "deduct_")]
	case strings.HasPrefix(col, "rate_") && col != "rate_of_wages" && col != "rate_basis":
		return m.Rates[strings.TrimPrefix(col, "rate_")]
	case len(col) >= 2 && col[0] == 'd' && col[1] >= '0' && col[1] <= '9':
		n, err := strconv.Atoi(col[1:])
		if err == nil && n >= 1 && n <= len(m.Attendance) {
			return m.Attendance[n-1]
		}
		return ""
	}
	for _, l := range leaveColumns {
		if l.col == col {
			return m.LeaveDays[l.key]
		}
	}
	for _, l := range leaveAccountColumns {
		if l.col == col {
			switch l.field {
			case "opening":
				return m.LeaveOpeningBy[l.typ]
			case "earned":
				return m.LeaveEarnedBy[l.typ]
			}
			return m.LeaveClosingBy[l.typ]
		}
	}
	return monthFieldValue(m, mv, col)
}

type factViewRow struct {
	Values  map[string]string `json:"values"`
	Missing []string          `json:"missing_required"`
	Source  string            `json:"lineage"`
}

func (s *Server) factViewRows(a *authCtx, r *http.Request, view string) (workforce.Dataset, []factViewCol, []factViewRow, *apiError) {
	q := r.URL.Query()
	period := q.Get("period")
	if period != "" && !validPeriod(period) {
		return workforce.Dataset{}, nil, nil, errf(http.StatusBadRequest, "invalid_period", "period must be YYYY-MM")
	}
	ds, locs, e := s.scopeFor(a, q.Get("dataset_id"), nil, nil)
	if e != nil {
		return ds, nil, nil, e
	}
	var periods []string
	if period != "" {
		periods = []string{period}
	}
	sub := filterDataset(ds, locs, periods)
	locName := map[string]string{}
	for _, l := range locs {
		locName[l.ID] = l.Name
	}
	cols := viewColumns(view)
	var rows []factViewRow
	finish := func(vals map[string]string, src string) {
		var miss []string
		for _, c := range cols {
			if c.Required && strings.TrimSpace(vals[c.ID]) == "" {
				miss = append(miss, c.ID)
			}
		}
		rows = append(rows, factViewRow{Values: vals, Missing: miss, Source: src})
	}
	prov := ds.Provenance
	if prov == "" {
		prov = ds.Origin + " " + ds.SourceHash
	}
	switch view {
	case "employee":
		inPeriod := map[string]bool{}
		for _, m := range sub.Months {
			inPeriod[m.EmployeeCode] = true
		}
		for _, e := range sub.Employees {
			if period != "" && !inPeriod[e.Code] {
				continue
			}
			ev := structValues(e)
			vals := map[string]string{"employee_code": e.Code, "location_name": locName[e.LocationID]}
			for _, c := range cols[2:] {
				vals[c.ID] = ev[c.ID]
			}
			finish(vals, "dataset "+ds.Name+" · "+prov)
		}
	default:
		for _, m := range sub.Months {
			base := map[string]string{"employee_code": m.EmployeeCode, "location_name": locName[m.LocationID], "period": m.Period}
			src := m.Source
			if src == "" {
				src = "dataset " + ds.Name + " · " + prov
			}
			if view == "accident" {
				for _, ac := range m.Accidents {
					av := structValues(ac)
					vals := map[string]string{}
					for k, v := range base {
						vals[k] = v
					}
					for _, c := range cols[3:] {
						vals[c.ID] = av[strings.TrimPrefix(c.ID, "acc_")]
					}
					finish(vals, src)
				}
				continue
			}
			mv := structValues(m)
			for _, c := range cols[3:] {
				base[c.ID] = factMonthCol(m, mv, c.ID)
			}
			finish(base, src)
		}
	}
	sort.SliceStable(rows, func(i, j int) bool {
		a, b := rows[i].Values, rows[j].Values
		if a["period"] != b["period"] {
			return a["period"] < b["period"]
		}
		return a["employee_code"] < b["employee_code"]
	})
	return ds, cols, rows, nil
}

func (s *Server) handleFactView(w http.ResponseWriter, r *http.Request, p params, a *authCtx) *apiError {
	view, ok := factViews[p["view"]]
	if !ok {
		return errNotFoundAPI
	}
	ds, cols, rows, e := s.factViewRows(a, r, view)
	if e != nil {
		return e
	}
	emps := map[string]bool{}
	missingRows, missingCells := 0, 0
	byCol := map[string]int{}
	for _, x := range rows {
		emps[x.Values["employee_code"]] = true
		if len(x.Missing) > 0 {
			missingRows++
			missingCells += len(x.Missing)
			for _, c := range x.Missing {
				byCol[c]++
			}
		}
	}
	total := len(rows)
	if r.URL.Query().Get("missing_required") == "1" {
		kept := rows[:0]
		for _, x := range rows {
			if len(x.Missing) > 0 {
				kept = append(kept, x)
			}
		}
		rows = kept
	}
	truncated := false
	if len(rows) > maxFactRows {
		rows, truncated = rows[:maxFactRows], true
	}
	if rows == nil {
		rows = []factViewRow{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"view": view, "dataset": map[string]any{"id": ds.ID, "name": ds.Name, "provenance": ds.Provenance, "source_hash": ds.SourceHash},
		"columns": cols, "rows": rows, "truncated": truncated,
		"tiles": map[string]any{"rows": total, "employees": len(emps), "rows_missing_required": missingRows, "missing_required_cells": missingCells,
			"required_columns": countRequired(cols)},
		"missing_by_column": byCol,
		"note":              "Values exactly as stored; blank is not supplied (never zero). Required = Records-required or mandatory in the owner's INPUT_SCHEMA (owner supplied, unverified)."})
	return nil
}

func countRequired(cols []factViewCol) int {
	n := 0
	for _, c := range cols {
		if c.Required {
			n++
		}
	}
	return n
}

func (s *Server) handleFactViewExport(w http.ResponseWriter, r *http.Request, p params, a *authCtx) *apiError {
	view, ok := factViews[p["view"]]
	if !ok {
		return errNotFoundAPI
	}
	ds, cols, rows, e := s.factViewRows(a, r, view)
	if e != nil {
		return e
	}
	hdr := []string{}
	req := []string{}
	for _, c := range cols {
		hdr = append(hdr, c.ID)
		req = append(req, map[bool]string{true: "required", false: "optional"}[c.Required])
	}
	hdr = append(hdr, "lineage")
	req = append(req, "")
	data := [][]string{hdr}
	for _, x := range rows {
		line := make([]string, 0, len(hdr))
		for _, c := range cols {
			line = append(line, csvSafe(x.Values[c.ID]))
		}
		data = append(data, append(line, csvSafe(x.Source)))
	}
	readme := [][]string{{"Records standardised export"}, {"View", view}, {"Dataset", ds.Name}, {"Dataset id", ds.ID}, {"Provenance", ds.Provenance},
		{"Source hash", ds.SourceHash}, {"Note", "Blank = not supplied (never zero). Column requirement: " + strings.Join(req[:len(req)-1], ",")}}
	b, err := writeXLSX([]xlsxSheet{{Name: strings.ToUpper(view[:1]) + view[1:], Rows: data}, {Name: "README", Rows: readme}})
	if err != nil {
		return errf(http.StatusInternalServerError, "export_failed", "the export could not be built")
	}
	w.Header().Set("Content-Type", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="records-%s-%s.xlsx"`, view, ds.ID))
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(b)
	return nil
}

// handleDeriveLocations (CL-RUN-12) shows the state, city and zone each
// location of a dataset derives from, and blocks the run when a location
// has no catalogue state (state formats cannot be chosen without it).
func (s *Server) handleDeriveLocations(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	ds, locs, e := s.scopeFor(a, r.URL.Query().Get("dataset_id"), nil, nil)
	if e != nil {
		return e
	}
	used := map[string]int{}
	for _, m := range ds.Months {
		used[m.LocationID]++
	}
	for _, x := range ds.Employees {
		if _, ok := used[x.LocationID]; !ok && x.LocationID != "" {
			used[x.LocationID] = 0
		}
	}
	rows := []map[string]any{}
	blocked := 0
	for _, l := range locs {
		n, ok := used[l.ID]
		if !ok {
			continue
		}
		status, remark := "ok", "State and city from the location record; state formats are chosen from the state."
		if l.State == "" || !contains(indianStates, l.State) {
			status, remark = "blocked", "No catalogue state: registers that need state formats cannot be prepared until the location's state is set in Locations."
			blocked++
		}
		code := l.EntityID
		if code == "" {
			code = a.Org.Name
		}
		source := "manual"
		if ds.Origin == "sample" {
			source = "onboarding"
		} else if strings.Contains(ds.Provenance, "mapped") || ds.Origin == "upload" {
			source = "upload"
		}
		rows = append(rows, map[string]any{"company_code": code, "loc_code": l.ID, "location_name": l.Name, "state": l.State, "city": l.City,
			"zone": l.Zone, "source": source, "remarks": remark, "status": status, "month_records": n})
	}
	writeJSON(w, http.StatusOK, map[string]any{"dataset_id": ds.ID, "locations": rows, "blocked": blocked, "run_blocked": blocked > 0,
		"hard_rule":   "If a required register needs state templates and the state is missing, the run is blocked until it is resolved.",
		"source_note": "source is how the dataset reached Records (onboarding demo, upload or manual entry); the state itself always comes from the location record."})
	return nil
}
