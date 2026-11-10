// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

// Still missing before the registers are generated (records-product-gaps,
// 10 Nov 2026). GET /still-missing/preview?dataset_id=&period_from=&
// period_to=&location_ids=a,b works out from the run's dataset, months and
// sites what can be known without a bundle: months with no payroll rows and
// the checks that stop or hold a register (with their fix). Blank register
// fields and template sheets are only known once the registers are
// generated, and a chase belongs to a generated bundle, so the preview says
// so and points to Documents. It is free on every plan, like the panel.

import (
	"net/http"
	"sort"
	"strings"

	"interim-registers/workforce"
)

func (s *Server) handleStillMissingPreview(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	q := r.URL.Query()
	from, to := q.Get("period_from"), q.Get("period_to")
	if to == "" {
		to = from
	}
	if from == "" {
		from = to
	}
	if !validPeriod(from) || !validPeriod(to) || to < from || monthsBetween(from, to) > 24 {
		return errf(http.StatusBadRequest, "invalid_period", "period_from and period_to must be YYYY-MM, from ≤ to, at most 24 months")
	}
	var locIDs []string
	for _, id := range strings.Split(q.Get("location_ids"), ",") {
		if id = strings.TrimSpace(id); id != "" && !contains(locIDs, id) {
			locIDs = append(locIDs, id)
		}
	}
	ds, _, e := s.scopeFor(a, q.Get("dataset_id"), locIDs, nil)
	if e != nil {
		return e
	}
	if len(locIDs) == 0 { // the dataset's sites in the caller's scope
		for _, m := range ds.Months {
			if a.inScope(m.LocationID) && !contains(locIDs, m.LocationID) {
				locIDs = append(locIDs, m.LocationID)
			}
		}
	}
	sort.Strings(locIDs)
	periods := periodsBetween(from, to)
	b := Bundle{OrgID: a.Org.ID, Request: workforce.BundleRequest{DatasetID: ds.ID, PeriodFrom: from, PeriodTo: to, LocationIDs: locIDs}}
	ent, contacts, locNames := s.clientFor(a.Org.ID, locIDs)
	if contacts == nil {
		contacts = []ClientContact{}
	}
	var items []missingItem
	has := map[string]bool{}
	for _, m := range ds.Months {
		has[m.LocationID+"|"+m.Period] = true
	}
	for _, l := range locIDs {
		it := missingItem{Key: "month:" + l, Kind: "month", LocationIDs: []string{l}, Employees: []string{}, Status: "missing"}
		for _, p := range periods {
			if !has[l+"|"+p] {
				it.Outstanding++
				it.Periods = append(it.Periods, p)
			}
		}
		if it.Outstanding == 0 {
			continue
		}
		it.Label = "Payroll and attendance rows for " + nonEmpty(locNames[l], l)
		it.Detail = "No rows were uploaded for these months, so their registers would be empty."
		it.NoUpload = true
		items = append(items, it)
	}
	blocks := s.datasetBlocks(b, ds.ID, periods)
	for _, it := range checkItems(blocks, blocks) {
		it.Status = "missing"
		items = append(items, it)
	}
	if items == nil {
		items = []missingItem{}
	}
	counts := map[string]int{"total": len(items), "open": len(items), "missing": len(items)}
	for _, it := range items {
		if it.NoUpload {
			counts["no_upload_months"] += it.Outstanding
		}
	}
	next := "Nothing is known to be missing yet. Generate the registers in Documents to see blank register fields and to chase the client."
	if len(items) > 0 {
		next = "Generate the registers in Documents to track and chase these items, and to see blank register fields. Until then, send this list to the client with the file."
	}
	writeJSON(w, http.StatusOK, map[string]any{"preview": true, "bundle_id": "", "dataset_id": ds.ID, "periods": periods, "location_ids": locIDs,
		"entity_id": ent.ID, "client_name": ent.Name, "client_contacts": contacts, "items": items, "counts": counts, "next_step": next,
		"needs_bundle_for": []string{"blank register fields", "input-template sheets", "chases", "client request links"},
		"note":             "Worked out from the run's dataset before generation. Chasing starts from a generated bundle. Free on every plan."})
	return nil
}
