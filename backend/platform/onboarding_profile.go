// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

import (
	"encoding/json"
	"errors"
	"net/http"
	"sort"
	"strings"

	"interim-registers/workforce"
)

// entityLocs: the entity's locations the caller may see, with profiles.
func (s *Server) entityLocs(a *authCtx, e Entity, f entityOrgFacts) ([]workforce.Location, map[string]LocationProfile, error) {
	profs, err := s.repo.LocationProfiles(a.Org.ID)
	if err != nil {
		return nil, nil, err
	}
	in := a.visibleLocs(entityLocations(e, f.all, f.locs))
	var out []workforce.Location
	for _, l := range f.locs {
		if in[l.ID] {
			out = append(out, l)
		}
	}
	return out, profs, nil
}

// derivedProfile: what the latest data says about the entity (CL-PROF-02).
func (s *Server) derivedProfile(a *authCtx, e Entity, f entityOrgFacts) map[string]any {
	in := a.visibleLocs(entityLocations(e, f.all, f.locs))
	states := map[string]bool{}
	for _, l := range f.locs {
		if in[l.ID] {
			states[l.State] = true
		}
	}
	out := map[string]any{"locations": len(in), "states": sortedKeys(states), "multi_state": len(states) > 1}
	for _, d := range f.datasets {
		var emps []workforce.Employee
		for _, x := range d.Employees {
			if in[x.LocationID] {
				emps = append(emps, x)
			}
		}
		if len(emps) == 0 {
			continue
		}
		women, contract, apprentices := 0, 0, 0
		for _, x := range emps {
			if x.Gender == "F" {
				women++
			}
			if x.EngagedVia == "contractor" || x.Nature == "contract" {
				contract++
			}
			if x.Nature == "apprentice" {
				apprentices++
			}
		}
		latest := ""
		for _, p := range d.Periods {
			if p > latest {
				latest = p
			}
		}
		bands := []int{0, 0, 0}
		for _, m := range d.Months {
			if m.Period != latest || !in[m.LocationID] {
				continue
			}
			g, err := parseMoney(m.Gross)
			if err != nil {
				continue
			}
			switch r := g / 100; {
			case r <= 15000:
				bands[0]++
			case r <= 21000:
				bands[1]++
			default:
				bands[2]++
			}
		}
		out["dataset_id"], out["dataset_name"], out["period"] = d.ID, d.Name, latest
		out["headcount"], out["women_count"], out["contract_labour_count"], out["apprentices_count"] = len(emps), women, contract, apprentices
		out["wage_bands"] = []map[string]any{
			{"label": "Up to ₹15,000 gross", "min": 0, "max": 15000, "count": bands[0]},
			{"label": "₹15,001 to ₹21,000 gross", "min": 15001, "max": 21000, "count": bands[1]},
			{"label": "Above ₹21,000 gross", "min": 21001, "max": nil, "count": bands[2]},
		}
		break
	}
	return out
}

// onboardingProfileGaps lists what an incomplete profile is missing ("Incomplete
// profile" warnings for scope generation).
func onboardingProfileGaps(d *complianceProfile) []string {
	if d == nil {
		return []string{"Compliance profile not saved"}
	}
	g := []string{}
	if len(d.IndustryTags) == 0 {
		g = append(g, "Industry tags")
	}
	if d.AGDefault == "" {
		g = append(g, "Appropriate government default")
	}
	if d.HeadcountCurrent == nil {
		g = append(g, "Current headcount")
	}
	if d.WomenPresent == "" {
		g = append(g, "Women employees present")
	}
	return g
}

func (s *Server) docGet(kind string) handlerFunc {
	return func(w http.ResponseWriter, r *http.Request, p params, a *authCtx) *apiError {
		e, f, ae := s.entityFromPathLite(a, p["id"])
		if ae != nil {
			return ae
		}
		if kind == "profile" {
			ds, err := s.repo.ListDatasets(a.Org.ID)
			if err != nil {
				return repoErr(err)
			}
			sort.SliceStable(ds, func(i, j int) bool { return ds[i].CreatedAt.After(ds[j].CreatedAt) })
			f.datasets = ds
		}
		d, err := s.repo.EntityDoc(a.Org.ID, e.ID, kind)
		var data any
		version := 0
		if err == nil {
			data, version = d.Data, d.Version
		} else if !errors.Is(err, ErrNotFound) {
			return repoErr(err)
		}
		locs, profs, err := s.entityLocs(a, e, f)
		if err != nil {
			return repoErr(err)
		}
		type locRef struct {
			ID   string `json:"id"`
			Name string `json:"name"`
			Code string `json:"code"`
		}
		lr := []locRef{}
		for _, l := range locs {
			lr = append(lr, locRef{ID: l.ID, Name: l.Name, Code: profs[l.ID].Code})
		}
		out := map[string]any{"entity": e, "kind": kind, "data": data, "version": version, "locations": lr,
			"updated_at": d.UpdatedAt, "updated_by": d.UpdatedBy}
		switch kind {
		case "settings":
			_, list, _ := s.memberRefs(a.Org.ID, a.Org.Kind)
			out["members"], out["ag_override_policies"], out["evidence_items"] = list, onboardingAGOverridePolicy, onboardingEvidenceItems
		case "profile":
			var cp *complianceProfile
			if data != nil {
				var x complianceProfile
				if json.Unmarshal(d.Data, &x) == nil {
					cp = &x
				}
			}
			out["industry_tags"], out["scenario_flags"], out["ag_choices"] = onboardingIndustryTags, onboardingScenarioFlags, onboardingAGChoices
			out["derived"], out["gaps"] = s.derivedProfile(a, e, f), onboardingProfileGaps(cp)
		case "policies":
			out["weekly_off_patterns"], out["encashment_modes"] = onboardingWeeklyOffs, onboardingEncashModes
			out["columns"] = []string{"company_code", "establishment_code", "wage_payment_due_day", "weekly_off_pattern", "holiday_calendar_id", "ot_rate_multiplier",
				"leave_encashment_mode", "annual_encashment_month", "rounding_policy", "notes", "leave_cl_days", "leave_sl_days", "leave_el_days"}
		case "wage_structure":
			out["includibility"] = onboardingIncludibility
		}
		writeJSON(w, http.StatusOK, out)
		return nil
	}
}

func (s *Server) docPut(kind string) handlerFunc {
	return func(w http.ResponseWriter, r *http.Request, p params, a *authCtx) *apiError {
		e, f, ae := s.entityFromPathLite(a, p["id"])
		if ae != nil {
			return ae
		}
		var in struct {
			Data    json.RawMessage `json:"data"`
			Version int             `json:"version"`
			Note    string          `json:"note"`
		}
		if e := decodeJSON(r, &in); e != nil {
			return e
		}
		if len(in.Data) == 0 || string(in.Data) == "null" {
			return validationErr([]string{"data is required"})
		}
		locs, profs, err := s.entityLocs(a, e, f)
		if err != nil {
			return repoErr(err)
		}
		ids, codes := map[string]bool{}, map[string]bool{}
		for _, l := range locs {
			ids[l.ID] = true
			if c := profs[l.ID].Code; c != "" {
				codes[strings.ToUpper(c)] = true
			}
		}
		members, _, err := s.memberRefs(a.Org.ID, a.Org.Kind)
		if err != nil {
			return repoErr(err)
		}
		if kind == "policies" && e.Code == "" {
			return validationErr([]string{"give the company a code first (Company code is the policy master key)"})
		}
		doc, errs := s.normaliseDoc(kind, in.Data, e, ids, codes, members)
		if len(errs) > 0 {
			return validationErr(errs)
		}
		note, _ := cleanText(in.Note, 300)
		data, _ := json.Marshal(doc)
		old, _ := s.repo.EntityDoc(a.Org.ID, e.ID, kind)
		now := s.now()
		d := EntityDoc{OrgID: a.Org.ID, EntityID: e.ID, Kind: kind, Data: data, Version: old.Version + 1, UpdatedAt: now, UpdatedBy: a.User.Name}
		ch := EntityChange{ID: newID("ech_"), OrgID: a.Org.ID, EntityID: e.ID, Version: e.Version, Action: kind + "_updated",
			Changes: onboardingDiffDocs(kind, old.Data, data), Note: note, ActorID: a.User.ID, ActorName: a.User.Name, At: now}
		if err := s.repo.PutEntityDoc(d, ch, in.Version); err != nil {
			if errors.Is(err, ErrVersionConflict) {
				return &apiError{Status: http.StatusConflict, Code: "version_conflict", Msg: "someone else saved this meanwhile; reload and apply your change again",
					Extra: map[string]any{"current_version": old.Version}}
			}
			return repoErr(err)
		}
		writeJSON(w, http.StatusOK, map[string]any{"kind": kind, "data": doc, "version": d.Version, "updated_at": now})
		return nil
	}
}

// CompanyPolicyMaster returns the org's policies as Company_Policy_Master
// rows (company default first, then location overrides), for validation
// rules that read wage_payment_due_day, weekly_off_pattern,
// ot_rate_multiplier, leave_encashment_mode and the leave defaults.
func (s *Server) CompanyPolicyMaster(orgID string) ([]policyRow, error) {
	docs, err := s.repo.ListEntityDocs(orgID, "policies")
	if err != nil {
		return nil, err
	}
	var out []policyRow
	for _, d := range docs {
		var p companyPolicies
		if json.Unmarshal(d.Data, &p) != nil {
			continue
		}
		out = append(out, p.Default)
		out = append(out, p.Overrides...)
	}
	return out, nil
}

func (s *Server) handlePolicyMaster(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	rows, err := s.CompanyPolicyMaster(a.Org.ID)
	if err != nil {
		return repoErr(err)
	}
	all, locs, _ := s.orgEntities(a.Org.ID)
	visible := map[string]bool{}
	for _, e := range all {
		if s.entityAllowed(a, e, all, locs) {
			visible[e.Code] = true
		}
	}
	out := []policyRow{}
	for _, p := range rows {
		if visible[p.CompanyCode] {
			out = append(out, p)
		}
	}
	if out == nil {
		out = []policyRow{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"sheet": "Company_Policy_Master", "items": out})
	return nil
}
