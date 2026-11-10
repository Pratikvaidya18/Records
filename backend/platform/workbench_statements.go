// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

// Statements in the return workbench (records-product-gaps, 10 Nov 2026).
//
// The workbench's form picker lists the owner-template returns (field by
// field). The professional tax statement is not a template: it is computed
// from the wage rows by a return generator (pt_karnataka, pt_maharashtra or
// pt_state for any other state) and lives on a returns-calendar item. So the
// picker also lists "PT statement"; choosing it with a location and a wage
// month resolves the PT calendar item of that location and month
// (POST /workbench/statements) and the screen opens that item, where
// "Generate file" prepares the statement from the dataset.

import (
	"net/http"
	"sort"
	"strings"
	"time"

	"interim-registers/workforce"
)

const ptStatementFormID = "pt_statement"

// workbenchStatementForms are the generator-backed entries of the picker.
func workbenchStatementForms() []map[string]any {
	return []map[string]any{{
		"id": ptStatementFormID, "kind": "statement", "form": "PT statement",
		"title":     "Professional tax deduction statement (state PT return) prepared from the wage rows",
		"frequency": "monthly", "filed_by": "Employer", "reference": "State professional tax Act",
		"due": "as the state PT calendar sets", "mode": "statement", "status": "generated", "supported": true,
		"fields": 0, "required": 0, "tables": 0, "calendar_year": false,
		"note": "Computed from the dataset's PT deductions for the location and wage month: Karnataka and Maharashtra use their own formats, other states the PT deduction statement. Choose the wage month, not the due month.",
	}}
}

// ptItemFor finds the PT calendar item with a generator for one location and
// wage month. A due-month item that covers the wage month also matches.
func (s *Server) ptItemFor(a *authCtx, locationID, period string) (*workforce.ReturnDue, *apiError) {
	t, err := time.Parse("2006-01", period)
	if err != nil {
		return nil, &apiError{Status: http.StatusBadRequest, Code: "invalid_request", Msg: "period must be YYYY-MM",
			Extra: map[string]any{"fields": map[string]string{"period": "Choose the wage month (YYYY-MM)."}}}
	}
	items, _, e := s.calendar(a.Org.ID, t.AddDate(0, -1, 0).Format("2006-01"), t.AddDate(0, 6, 0).Format("2006-01"))
	if e != nil {
		return nil, e
	}
	var exact, covers []workforce.ReturnDue
	for _, it := range items {
		if it.LocationID != locationID || !strings.EqualFold(it.ActCode, "pt") {
			continue
		}
		k, ok := s.retgen.RuleKey(it)
		if !ok || !s.retgen.Supports(k) || !strings.HasPrefix(k, "pt_") {
			continue
		}
		it.Generator = k
		wm := s.wageMonths(it)
		switch {
		case len(wm) == 1 && wm[0] == period:
			exact = append(exact, it)
		case contains(wm, period):
			covers = append(covers, it)
		}
	}
	pick := exact
	if len(pick) == 0 {
		pick = covers
	}
	if len(pick) == 0 {
		return nil, nil
	}
	// Prefer the state's own format, then the earliest due date.
	sort.SliceStable(pick, func(i, j int) bool {
		si, sj := pick[i].Generator != "pt_state", pick[j].Generator != "pt_state"
		if si != sj {
			return si
		}
		return pick[i].DueDate < pick[j].DueDate
	})
	return &pick[0], nil
}

// POST /workbench/statements {form_id, location_id, period}
func (s *Server) handleWBOpenStatement(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	if s.retgen == nil {
		return errf(http.StatusNotImplemented, "returns_generation_unavailable", "return file generation is not available in this build")
	}
	var in struct {
		FormID     string `json:"form_id"`
		LocationID string `json:"location_id"`
		Period     string `json:"period"`
	}
	if e := decodeJSON(r, &in); e != nil {
		return e
	}
	fields := map[string]string{}
	if in.FormID != ptStatementFormID {
		fields["form_id"] = "Choose the PT statement."
	}
	if in.LocationID == "" {
		fields["location_id"] = "Choose a location."
	}
	if !validPeriod(in.Period) {
		fields["period"] = "Choose the wage month (YYYY-MM)."
	}
	if len(fields) > 0 {
		return &apiError{Status: http.StatusBadRequest, Code: "invalid_request", Msg: "form, location and wage month are required", Extra: map[string]any{"fields": fields}}
	}
	if !a.inScope(in.LocationID) {
		return errNotFoundAPI
	}
	loc, err := s.repo.Location(a.Org.ID, in.LocationID)
	if err != nil {
		return repoErr(err)
	}
	it, e := s.ptItemFor(a, in.LocationID, in.Period)
	if e != nil {
		return e
	}
	if it == nil {
		return &apiError{Status: http.StatusUnprocessableEntity, Code: "no_pt_item",
			Msg: "no professional tax item for " + loc.Name + " (" + nonEmpty(loc.State, "no state") + ") and " + in.Period +
				" in the returns calendar. Check the location's state and that PT applies there, or prepare it from Returns overview.",
			Extra: map[string]any{"fields": map[string]string{"location_id": "No PT statement for this location and month."}}}
	}
	writeJSON(w, http.StatusOK, map[string]any{"return_id": it.ID, "generator": it.Generator, "location_id": it.LocationID,
		"location_name": it.LocationName, "state": it.State, "period": it.Period, "wage_months": s.wageMonths(*it),
		"due_date": it.DueDate, "obligation": it.Obligation,
		"next": "Open the return item and choose Generate file. The statement is computed from the dataset's wage rows; check it before you file."})
	return nil
}
