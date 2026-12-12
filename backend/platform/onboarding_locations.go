// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

import (
	"errors"
	"net/http"
	"strings"

	"interim-registers/workforce"
)

// ---------- locations (CL-LOC) ----------

type locationProfileRow struct {
	workforce.Location
	Profile              LocationProfile `json:"profile"`
	PINStates            []string        `json:"pin_states"`
	Suggestion           Jurisdiction    `json:"jurisdiction_suggestion"`
	MissingRegistrations []string        `json:"missing_registrations"`
}

// locationSuggestJurisdiction: no labour-office directory is loaded, so the
// suggestion names the district's labour office generically and says so.
func locationSuggestJurisdiction(l workforce.Location, p LocationProfile) Jurisdiction {
	j := Jurisdiction{State: l.State, District: p.District}
	switch {
	case p.District != "" && l.State != "":
		j.SuggestedOffice = "Labour office for " + p.District + " district, " + l.State
		j.SuggestedCircle = p.District
		j.Confidence = 55
		j.Basis = "From the location's district and state. The labour-office directory is not loaded in this build; confirm the office named on your registration certificate."
	case l.State != "":
		j.SuggestedOffice = "State labour department, " + l.State
		j.Confidence = 25
		j.Basis = "Only the state is known. Add the district (or override with the office on your registration certificate)."
	default:
		j.Basis = "State and district are unknown."
	}
	return j
}

func (s *Server) locRow(l workforce.Location, p LocationProfile) locationProfileRow {
	if z := strings.TrimSpace(l.MWZone); z != "" { // the profile shows the zone the registers use
		p.MWZone = z
	}
	if p.ScenarioTags == nil {
		p.ScenarioTags = []string{}
	}
	if p.Jurisdiction.Status == "" {
		p.Jurisdiction.Status = "unmapped"
	}
	if p.IndustryTags == nil {
		p.IndustryTags = []string{}
	}
	if p.Contractors == nil {
		p.Contractors = []LocationContractor{}
	}
	if p.RegValidTo == nil {
		p.RegValidTo = map[string]string{}
	}
	if p.CountryCode == "" {
		p.CountryCode = "IN"
	}
	p.LocationID, p.OrgID = l.ID, l.OrgID
	ps := locationStatesForPIN(l.PIN)
	if ps == nil {
		ps = []string{}
	}
	miss := locationMissingRegistrations(l)
	if miss == nil {
		miss = []string{}
	}
	return locationProfileRow{Location: l, Profile: p, PINStates: ps, Suggestion: locationSuggestJurisdiction(l, p), MissingRegistrations: miss}
}

func (s *Server) handleEntityLocations(w http.ResponseWriter, r *http.Request, p params, a *authCtx) *apiError {
	e, f, ae := s.entityFromPathLite(a, p["id"])
	if ae != nil {
		return ae
	}
	locs, profs, err := s.entityLocs(a, e, f)
	if err != nil {
		return repoErr(err)
	}
	page, next := entityPage(locs, r, func(x workforce.Location) string { return x.ID }, 500, 2000)
	rows := make([]locationProfileRow, 0, len(page))
	for _, l := range page {
		rows = append(rows, s.locRow(l, profs[l.ID]))
	}
	writeJSON(w, http.StatusOK, map[string]any{"entity": e, "items": rows, "next": next, "total": len(locs), "activity_types": onboardingActivityTypes, "establishment_categories": onboardingEstCategories,
		"scenario_tags": onboardingLocScenarioTags, "headcount_bands": onboardingHeadcountBands,
		"industry_tags": onboardingIndustryTags, "establishment_types": establishmentTypes, "location_code_hint": locationCodeHint, "se_hint": establishmentHint})
	return nil
}

func (s *Server) locationFromPath(a *authCtx, id string) (workforce.Location, LocationProfile, *apiError) {
	l, err := s.repo.Location(a.Org.ID, id)
	if err != nil {
		return l, LocationProfile{}, errNotFoundAPI
	}
	// Company screens follow the company, not the header context: the
	// caller needs access to the location's entity (and, for a
	// location-scoped role, to the location itself).
	all, locs, err := s.orgEntities(a.Org.ID)
	if err != nil {
		return l, LocationProfile{}, repoErr(err)
	}
	allowed := false
	for _, e := range all {
		if (e.ID == l.EntityID || (l.EntityID == "" && e.IsDefault)) && s.entityAllowed(a, e, all, locs) {
			allowed = true
		}
	}
	if !allowed || (a.Role.Scoped && !contains(a.roleLocs, l.ID)) {
		return l, LocationProfile{}, errNotFoundAPI
	}
	profs, err := s.repo.LocationProfiles(a.Org.ID)
	if err != nil {
		return l, LocationProfile{}, repoErr(err)
	}
	return l, profs[l.ID], nil
}

func (s *Server) handleGetLocationProfile(w http.ResponseWriter, r *http.Request, p params, a *authCtx) *apiError {
	l, pr, ae := s.locationFromPath(a, p["id"])
	if ae != nil {
		return ae
	}
	ent := ""
	if e, err := s.repo.Entity(a.Org.ID, l.EntityID); err == nil {
		ent = e.Name
	}
	ests, _ := s.repo.ListEstablishments(a.Org.ID)
	mine := []Establishment{}
	for _, x := range ests {
		if x.EntityID == l.EntityID {
			mine = append(mine, x)
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"location": s.locRow(l, pr), "entity_name": ent, "activity_types": onboardingActivityTypes,
		"establishment_categories": onboardingEstCategories, "establishment_types": establishmentTypes, "registration_keys": registrationKeys,
		"type_registrations": locationTypeRegistrations, "industry_tags": onboardingIndustryTags, "establishments": mine,
		"scenario_tags": onboardingLocScenarioTags, "headcount_bands": onboardingHeadcountBands, "states": indianStates,
		"location_code_hint": locationCodeHint, "se_hint": establishmentHint})
	return nil
}

func (s *Server) handlePutLocationProfile(w http.ResponseWriter, r *http.Request, p params, a *authCtx) *apiError {
	l, pr, ae := s.locationFromPath(a, p["id"])
	if ae != nil {
		return ae
	}
	var in locationProfileInput
	if e := decodeJSON(r, &in); e != nil {
		return e
	}
	errs := locationApplyProfile(&l, &pr, in, false)
	nl, lerrs := normaliseLocation(l)
	errs = append(errs, lerrs...)
	if len(errs) > 0 {
		return validationErr(errs)
	}
	nl.ID, nl.OrgID, nl.EntityID = l.ID, l.OrgID, l.EntityID
	pr.OrgID, pr.LocationID, pr.UpdatedAt = a.Org.ID, l.ID, s.now()
	if pr.Jurisdiction.Status == "" {
		pr.Jurisdiction.Status = "unmapped"
	}
	if err := s.repo.PutLocationProfile(pr); err != nil {
		if errors.Is(err, ErrDuplicateCode) {
			return errf(http.StatusConflict, "duplicate_location_code", "Duplicate location code found: %s.", pr.Code)
		}
		return repoErr(err)
	}
	if err := s.repo.PutLocation(nl); err != nil {
		if errors.Is(err, ErrConflict) {
			return errf(http.StatusConflict, "duplicate_location", "a location named %q already exists", nl.Name)
		}
		return repoErr(err)
	}
	writeJSON(w, http.StatusOK, s.locRow(nl, pr))
	return nil
}

func (s *Server) handleJurisdictions(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	locs, err := s.repo.ListLocations(a.Org.ID)
	if err != nil {
		return repoErr(err)
	}
	profs, err := s.repo.LocationProfiles(a.Org.ID)
	if err != nil {
		return repoErr(err)
	}
	ents, _ := s.repo.ListEntities(a.Org.ID)
	en := map[string]string{}
	for _, e := range ents {
		en[e.ID] = e.Name
	}
	type row struct {
		locationProfileRow
		EntityName string `json:"entity_name"`
	}
	rows := []row{}
	counts := map[string]int{}
	for _, l := range locs {
		if !a.inScope(l.ID) {
			continue
		}
		lr := s.locRow(l, profs[l.ID])
		counts[lr.Profile.Jurisdiction.Status]++
		rows = append(rows, row{locationProfileRow: lr, EntityName: en[l.EntityID]})
	}
	rows, next := entityPage(rows, r, func(x row) string { return x.ID }, 500, 2000)
	writeJSON(w, http.StatusOK, map[string]any{"items": rows, "next": next, "counts": counts, "states": indianStates,
		"note": "The labour-office directory is not loaded in this build: suggestions come from the district and state you enter. Accept, override with the office on your registration certificate, or defer."})
	return nil
}

func (s *Server) handleJurisdictionDecision(w http.ResponseWriter, r *http.Request, p params, a *authCtx) *apiError {
	l, pr, ae := s.locationFromPath(a, p["id"])
	if ae != nil {
		return ae
	}
	var in struct {
		Action   string `json:"action"` // accept | override | defer | reset
		State    string `json:"state"`
		District string `json:"district"`
		Office   string `json:"office"`
		Circle   string `json:"circle"`
		Reason   string `json:"reason"`
	}
	if e := decodeJSON(r, &in); e != nil {
		return e
	}
	sug := locationSuggestJurisdiction(l, pr)
	now := s.now()
	j := sug
	j.DecidedBy, j.DecidedAt = a.User.Name, &now
	var errs []string
	switch in.Action {
	case "accept":
		if sug.SuggestedOffice == "" {
			return validationErr([]string{"there is no suggestion to accept: add the state and district, or override"})
		}
		j.Status, j.Office, j.Circle = "accepted", sug.SuggestedOffice, sug.SuggestedCircle
	case "override":
		st, ok := canonicalState(in.State)
		if !ok {
			errs = append(errs, "choose the state")
		}
		var ok1, ok2, ok3, ok4 bool
		j.District, ok1 = cleanText(in.District, 80)
		j.Office, ok2 = cleanText(in.Office, 160)
		j.Circle, ok3 = cleanText(in.Circle, 120)
		j.Reason, ok4 = cleanText(in.Reason, 300)
		if !ok1 || !ok2 || !ok3 || !ok4 || j.District == "" || j.Office == "" {
			errs = append(errs, "district and office are required (plain text)")
		}
		j.Status, j.State = "overridden", st
	case "defer":
		j.Status = "deferred"
		j.Reason, _ = cleanText(in.Reason, 300)
	case "reset":
		j = sug
		j.Status = "unmapped"
	default:
		errs = append(errs, "action must be accept, override, defer or reset")
	}
	if len(errs) > 0 {
		return validationErr(errs)
	}
	pr.OrgID, pr.LocationID, pr.Jurisdiction, pr.UpdatedAt = a.Org.ID, l.ID, j, now
	if pr.ScenarioTags == nil {
		pr.ScenarioTags = []string{}
	}
	if err := s.repo.PutLocationProfile(pr); err != nil {
		return repoErr(err)
	}
	writeJSON(w, http.StatusOK, s.locRow(l, pr))
	return nil
}

// ---------- bulk upload (CL-LOC-02) ----------

var locationTemplateCols = []string{"Location Code*", "Location Name*", "Address*", "Pincode*", "State", "City", "District", "Activity Type*", "Establishment Type*", "Start Date", "Scenario tags", "Headcount band", "Weekly Off", "Weekly Off Day"}

func (s *Server) handleLocationTemplate(w http.ResponseWriter, r *http.Request, _ params, _ *authCtx) *apiError {
	b, err := writeXLSX([]xlsxSheet{
		{Name: "Locations", Rows: [][]string{locationTemplateCols,
			{"SYN001", "Synthetic Pune office", "Synthetic address: 1 Demo Road", "411001", "Maharashtra", "Pune", "Pune", "office", "se", "2026-04-01", "", "10-19", "5-day", ""}},
			Bold: 1, Widths: []float64{14, 28, 34, 10, 16, 14, 14, 14, 18, 12, 18, 14, 16, 16}},
		{Name: "Weekly offs", Rows: [][]string{
			{"Applies to", "Location Code", "Department", "Employee Category", "Weekly Off", "Weekly Off Day"},
			{"company", "", "", "", "6-day", ""},
			{"location", "SYN001", "", "", "5-day", ""},
			{"department", "SYN001", "Finance", "", "2nd-4th-sat", ""},
			{"category", "SYN001", "", "Housekeeping", "6-day", ""},
		}},
		{Name: "README", Rows: [][]string{{"Columns marked * are required. State is optional when the pincode identifies it."},
			{"Location Code: " + locationCodeHint + ". Unique across the workspace, not only the client: a code already used by another client is refused."},
			{"Activity Type: " + strings.Join(onboardingActivityTypes, ", ")}, {"Establishment Type: one of " + strings.Join(onboardingEstCategories, ", ") + ". se = Shops & Establishments (shop and commercial); construction = BOCW site. " + establishmentHint + " " + seCategoryNote},
			{"Scenario tags: any of pe, contractor, bocw separated by ;"}, {"Headcount band: " + strings.Join(onboardingHeadcountBands, ", ")},
			{"Weekly Off (Locations sheet): only 5-day, 6-day or staggered are accepted here, one value per location. Weekly Off Day is needed only for staggered (for example Wednesday)."},
			{"Richer patterns (2nd-4th-sat, two-saturdays, half-saturday, alternate) and rules by department or employee category go on the Weekly offs sheet, not in the Weekly Off column of the Locations sheet (a row with such a pattern there is rejected)."},
			{"Weekly offs sheet columns: Applies to (company, location, department or category), Location Code, Department, Employee Category, Weekly Off, Weekly Off Day. Department and Employee Category exist only on that sheet; they are rejected if filled on the Locations sheet."},
			{"This is the single-company template (Locations + Weekly offs). To load several companies, contractors and registrations in one file, use the Onboarding workbook (Entities, Locations, Contractors, Registrations) instead."},
			{"Start Date: YYYY-MM-DD. Use synthetic or your own data only."}}},
	})
	if err != nil {
		return errf(http.StatusInternalServerError, "internal", "could not build template").withCause(err)
	}
	w.Header().Set("Content-Type", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet")
	w.Header().Set("Content-Disposition", `attachment; filename="records-locations-template.xlsx"`)
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(b)
	return nil
}
