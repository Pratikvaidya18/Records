// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

// Layered applicability (workstream P): company applicability defaults,
// location overrides with contractor engagements, the per-Act appropriate
// government table and the grouped register view (company / location /
// contractor). The model is compliance.ResolveLayered; this file stores the
// defaults and overrides as one versioned entity document
// ("applicability_layers") and gathers the other company records it reads:
// the compliance profile (industry tags, appropriate-government default,
// headcounts), the company settings' per-Act overrides, each location's
// record and profile (types, appropriate government, headcount band,
// industry tags, contractors) and the latest dataset's employees.

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"sort"
	"strings"

	"interim-registers/compliance"
	"interim-registers/rrlib"
	"interim-registers/workforce"
)

const layersDocKind = "applicability_layers"

// layersLocation is one location's overrides in the document.
type layersLocation struct {
	compliance.LocationOverrides
	MWScheduledEmployment string                            `json:"mw_scheduled_employment"`
	Engagements           []compliance.ContractorEngagement `json:"engagements"`
}

type layersDoc struct {
	Defaults  compliance.CompanyDefaults `json:"defaults"`
	Locations map[string]layersLocation  `json:"locations"`
}

var layersAGChoices = []string{"", "derived", "state", "central"}

func (s *Server) registerLayersRoutes() {
	rt := s.router
	rt.addCap("GET", "/applicability/sphere", "organization.read", s.handleLayersSphere)
	rt.addCap("GET", "/entities/{id}/applicability-defaults", "organization.read", s.handleGetLayersDefaults)
	rt.addCap("PUT", "/entities/{id}/applicability-defaults", "organization.manage", s.handlePutLayersDefaults)
	rt.addCap("GET", "/locations/{id}/applicability-settings", "location.read", s.handleGetLayersLocation)
	rt.addCap("PUT", "/locations/{id}/applicability-settings", "location.manage", s.handlePutLayersLocation)
	rt.addCap("GET", "/entities/{id}/applicability-layers", "organization.read", s.handleLayers)
}

func (s *Server) handleLayersSphere(w http.ResponseWriter, r *http.Request, p params, a *authCtx) *apiError {
	t, err := compliance.Sphere()
	if err != nil {
		return errf(http.StatusInternalServerError, "sphere", "sphere table unavailable")
	}
	writeJSON(w, http.StatusOK, t)
	return nil
}

func (s *Server) layersLoad(orgID, entityID string) (layersDoc, int, error) {
	d := layersDoc{Locations: map[string]layersLocation{}}
	doc, err := s.repo.EntityDoc(orgID, entityID, layersDocKind)
	if errors.Is(err, ErrNotFound) {
		return d, 0, nil
	}
	if err != nil {
		return d, 0, err
	}
	if err := json.Unmarshal(doc.Data, &d); err != nil {
		return d, 0, fmt.Errorf("decode applicability layers: %w", err)
	}
	if d.Locations == nil {
		d.Locations = map[string]layersLocation{}
	}
	return d, doc.Version, nil
}

func (s *Server) layersSave(a *authCtx, entityID string, d layersDoc, version int, action, note string) (int, *apiError) {
	old, _ := s.repo.EntityDoc(a.Org.ID, entityID, layersDocKind)
	data, _ := json.Marshal(d)
	now := s.now()
	nd := EntityDoc{OrgID: a.Org.ID, EntityID: entityID, Kind: layersDocKind, Data: data, Version: old.Version + 1, UpdatedAt: now, UpdatedBy: a.User.Name}
	ch := EntityChange{ID: newID("ech_"), OrgID: a.Org.ID, EntityID: entityID, Version: old.Version + 1, Action: action,
		Changes: onboardingDiffDocs(layersDocKind, old.Data, data), Note: note, ActorID: a.User.ID, ActorName: a.User.Name, At: now}
	if err := s.repo.PutEntityDoc(nd, ch, version); err != nil {
		if errors.Is(err, ErrVersionConflict) {
			return 0, &apiError{Status: http.StatusConflict, Code: "version_conflict", Msg: "someone else saved this meanwhile; reload and apply your change again",
				Extra: map[string]any{"current_version": old.Version}}
		}
		return 0, repoErr(err)
	}
	return nd.Version, nil
}

// ---------- validation ----------

func layersCheckTypes(errs *[]string, ts []string, what string) []string {
	out := []string{}
	for _, t := range ts {
		t = strings.TrimSpace(t)
		if t == "" {
			continue
		}
		if !contains(establishmentTypes, t) {
			*errs = append(*errs, fmt.Sprintf("%s: unknown establishment type %q", what, t))
		} else if !contains(out, t) {
			out = append(out, t)
		}
	}
	return out
}

func layersCheckHeadcount(errs *[]string, h *compliance.Headcount, what string) {
	for _, x := range []struct {
		v *string
		n string
	}{{&h.Direct, "direct"}, {&h.Contract, "contract"}, {&h.Migrant, "migrant"}, {&h.Women, "women"}} {
		*x.v = strings.TrimSpace(*x.v)
		if *x.v == "" {
			continue
		}
		if _, _, ok := compliance.ParseHeadcount(*x.v); !ok {
			*errs = append(*errs, fmt.Sprintf("%s %s headcount must be a number or a band such as 20-49 or 1000+", what, x.n))
		}
	}
}

func layersCheckCommon(errs *[]string, industry, ag *string, basis *string, what string) {
	t, _ := compliance.Sphere()
	*industry = strings.TrimSpace(*industry)
	if *industry != "" {
		if _, ok := t.Industry(*industry); !ok {
			*errs = append(*errs, fmt.Sprintf("%s: industry %q is not in the list", what, *industry))
		}
	}
	*ag = strings.ToLower(strings.TrimSpace(*ag))
	if !contains(layersAGChoices, *ag) {
		*errs = append(*errs, what+": appropriate government must be derived, state or central")
	}
	if b, ok := cleanText(*basis, 300); ok {
		*basis = b
	} else {
		*errs = append(*errs, what+": central-sphere basis must be plain text (max 300 characters)")
	}
}

func layersCheckDefaults(d *compliance.CompanyDefaults) []string {
	var errs []string
	d.EstablishmentTypes = layersCheckTypes(&errs, d.EstablishmentTypes, "company")
	layersCheckCommon(&errs, &d.Industry, &d.AppropriateGovernment, &d.CentralSphereBasis, "company")
	if d.CentralSphere && d.CentralSphereBasis == "" {
		errs = append(errs, "company: give the basis for the central-sphere flag (e.g. central public sector undertaking, 51% central shareholding)")
	}
	layersCheckHeadcount(&errs, &d.Headcount, "company")
	return errs
}

func layersCheckLocation(o *layersLocation) []string {
	var errs []string
	o.EstablishmentTypes = layersCheckTypes(&errs, o.EstablishmentTypes, "location")
	layersCheckCommon(&errs, &o.Industry, &o.AppropriateGovernment, &o.CentralSphereBasis, "location")
	if o.CentralSphere != nil && *o.CentralSphere && o.CentralSphereBasis == "" {
		errs = append(errs, "location: give the basis for the central-sphere flag")
	}
	layersCheckHeadcount(&errs, &o.Headcount, "location")
	if v, ok := cleanText(o.MWScheduledEmployment, 160); ok {
		o.MWScheduledEmployment = v
	} else {
		errs = append(errs, "scheduled employment must be plain text (max 160 characters)")
	}
	if len(o.Engagements) > locationMaxContractors {
		errs = append(errs, fmt.Sprintf("at most %d contractor engagements", locationMaxContractors))
	}
	for i := range o.Engagements {
		e := &o.Engagements[i]
		what := fmt.Sprintf("engagement %d", i+1)
		var ok1, ok2, ok3 bool
		e.Name, ok1 = cleanText(e.Name, 160)
		e.PrincipalEmployer, ok2 = cleanText(e.PrincipalEmployer, 160)
		e.Basis, ok3 = cleanText(e.Basis, 300)
		if !ok1 || !ok2 || !ok3 {
			errs = append(errs, what+": names and basis must be plain text")
		}
		if e.Name == "" && !e.SelfAsContractor {
			errs = append(errs, what+": name the contractor (or mark this company as the contractor)")
		}
		e.AppropriateGovernment = strings.ToLower(strings.TrimSpace(e.AppropriateGovernment))
		if e.AppropriateGovernment != "" && e.AppropriateGovernment != "central" && e.AppropriateGovernment != "state" {
			errs = append(errs, what+": appropriate government must be central or state (or empty for the location's)")
		}
		h := compliance.Headcount{Contract: e.Contract, Migrant: e.Migrant}
		layersCheckHeadcount(&errs, &h, what)
		e.Contract, e.Migrant = h.Contract, h.Migrant
	}
	if o.Engagements == nil {
		o.Engagements = []compliance.ContractorEngagement{}
	}
	return errs
}

func layersLists() map[string]any {
	t, _ := compliance.Sphere()
	return map[string]any{"industries": t.Industries, "establishment_types": establishmentTypes, "ag_choices": []string{"derived", "state", "central"},
		"headcount_bands": onboardingHeadcountBands}
}

// ---------- handlers ----------

func (s *Server) handleGetLayersDefaults(w http.ResponseWriter, r *http.Request, p params, a *authCtx) *apiError {
	e, f, ae := s.entityFromPathLite(a, p["id"])
	if ae != nil {
		return ae
	}
	d, version, err := s.layersLoad(a.Org.ID, e.ID)
	if err != nil {
		return repoErr(err)
	}
	in, err := s.layersInput(a, e, f, "", false)
	if err != nil {
		return repoErr(err)
	}
	writeJSON(w, http.StatusOK, map[string]any{"entity": e, "data": d.Defaults, "version": version, "effective": compliance.CompanyEffective(in.Company, in.Locations),
		"fallback": in.Company.Fallback, "lists": layersLists()})
	return nil
}

func (s *Server) handlePutLayersDefaults(w http.ResponseWriter, r *http.Request, p params, a *authCtx) *apiError {
	e, _, ae := s.entityFromPathLite(a, p["id"])
	if ae != nil {
		return ae
	}
	var in struct {
		Data    compliance.CompanyDefaults `json:"data"`
		Version int                        `json:"version"`
		Note    string                     `json:"note"`
	}
	if e := decodeJSON(r, &in); e != nil {
		return e
	}
	if errs := layersCheckDefaults(&in.Data); len(errs) > 0 {
		return validationErr(errs)
	}
	d, _, err := s.layersLoad(a.Org.ID, e.ID)
	if err != nil {
		return repoErr(err)
	}
	d.Defaults = in.Data
	note, _ := cleanText(in.Note, 300)
	v, ae := s.layersSave(a, e.ID, d, in.Version, "applicability_defaults_updated", note)
	if ae != nil {
		return ae
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": d.Defaults, "version": v})
	return nil
}

// layersLocationEntity resolves the entity a location belongs to.
func (s *Server) layersLocationEntity(a *authCtx, l workforce.Location) (Entity, entityOrgFacts, *apiError) {
	all, _, err := s.orgEntities(a.Org.ID)
	if err != nil {
		return Entity{}, entityOrgFacts{}, repoErr(err)
	}
	id := l.EntityID
	if id == "" {
		for _, e := range all {
			if e.IsDefault {
				id = e.ID
			}
		}
	}
	return s.entityFromPathLite(a, id)
}

func (s *Server) handleGetLayersLocation(w http.ResponseWriter, r *http.Request, p params, a *authCtx) *apiError {
	l, _, ae := s.locationFromPath(a, p["id"])
	if ae != nil {
		return ae
	}
	e, f, ae := s.layersLocationEntity(a, l)
	if ae != nil {
		return ae
	}
	d, version, err := s.layersLoad(a.Org.ID, e.ID)
	if err != nil {
		return repoErr(err)
	}
	in, err := s.layersInput(a, e, f, "", false)
	if err != nil {
		return repoErr(err)
	}
	company := compliance.CompanyEffective(in.Company, in.Locations)
	var view any
	for _, ll := range in.Locations {
		if ll.Location.ID == l.ID {
			eff := compliance.LocationEffective(company, ll)
			t, _ := compliance.Sphere()
			govs := t.Decide(compliance.SphereContext{LocationID: l.ID, Industry: eff.Industry.Value, Mode: eff.AppropriateGovernment.Value, CentralSphere: eff.CentralSphere.Value,
				CentralSphereBasis: eff.CentralSphereBasis, MultiStateBranches: eff.MultiStateBranches.Value, EstablishmentTypes: eff.EstablishmentTypes.Value}, in.Company.AGOverrides)
			view = map[string]any{"effective": eff, "governments": govs, "mw_default": compliance.MWDefaultFor(ll, eff, govs, s.now().Format("2006-01-02")),
				"engagements": ll.Engagements, "contractors": ll.Contractors}
		}
	}
	ov, ok := d.Locations[l.ID]
	if !ok {
		ov = layersLocation{Engagements: []compliance.ContractorEngagement{}}
	}
	writeJSON(w, http.StatusOK, map[string]any{"location": l, "entity": e, "data": ov, "version": version, "company_defaults": d.Defaults,
		"company_effective": company, "view": view, "lists": layersLists()})
	return nil
}

func (s *Server) handlePutLayersLocation(w http.ResponseWriter, r *http.Request, p params, a *authCtx) *apiError {
	l, _, ae := s.locationFromPath(a, p["id"])
	if ae != nil {
		return ae
	}
	e, _, ae := s.layersLocationEntity(a, l)
	if ae != nil {
		return ae
	}
	var in struct {
		Data    layersLocation `json:"data"`
		Version int            `json:"version"`
		Note    string         `json:"note"`
	}
	if e := decodeJSON(r, &in); e != nil {
		return e
	}
	if errs := layersCheckLocation(&in.Data); len(errs) > 0 {
		return validationErr(errs)
	}
	d, _, err := s.layersLoad(a.Org.ID, e.ID)
	if err != nil {
		return repoErr(err)
	}
	d.Locations[l.ID] = in.Data
	note, _ := cleanText(in.Note, 300)
	v, ae := s.layersSave(a, e.ID, d, in.Version, "applicability_location_updated", note)
	if ae != nil {
		return ae
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": in.Data, "version": v})
	return nil
}

func (s *Server) handleLayers(w http.ResponseWriter, r *http.Request, p params, a *authCtx) *apiError {
	e, f, ae := s.entityFromPathLite(a, p["id"])
	if ae != nil {
		return ae
	}
	period := r.URL.Query().Get("period")
	if period == "" {
		period = s.now().Format("2006-01")
	}
	if !periodRe.MatchString(period) {
		return validationErr([]string{"period must be YYYY-MM"})
	}
	in, err := s.layersInput(a, e, f, period, true)
	if err != nil {
		return repoErr(err)
	}
	obl, err := rrlib.Load()
	if err != nil {
		return errf(http.StatusInternalServerError, "library", "obligation library unavailable")
	}
	res, err := compliance.ResolveLayered(s.comp, s.libFor(a.Org.ID), obl, in)
	if err != nil {
		return validationErr([]string{err.Error()})
	}
	writeJSON(w, http.StatusOK, res)
	return nil
}

// layersInput gathers the company and its visible locations.
func (s *Server) layersInput(a *authCtx, e Entity, f entityOrgFacts, period string, employees bool) (compliance.LayeredInput, error) {
	in := compliance.LayeredInput{Period: period, Company: compliance.LayeredCompany{EntityID: e.ID, Name: e.Name}}
	d, _, err := s.layersLoad(a.Org.ID, e.ID)
	if err != nil {
		return in, err
	}
	in.Company.Defaults = d.Defaults
	t, _ := compliance.Sphere()
	inList := func(tags []string) string {
		for _, x := range tags {
			if _, ok := t.Industry(x); ok {
				return x
			}
		}
		return ""
	}
	if doc, err := s.repo.EntityDoc(a.Org.ID, e.ID, "profile"); err == nil {
		var cp complianceProfile
		if json.Unmarshal(doc.Data, &cp) == nil {
			fb := &in.Company.Fallback
			fb.Industry = inList(cp.IndustryTags)
			if cp.AGDefault == "state" || cp.AGDefault == "central" {
				fb.AppropriateGovernment = cp.AGDefault
			}
			for _, x := range []struct {
				v *int
				p *string
			}{{cp.HeadcountCurrent, &fb.Headcount.Direct}, {cp.ContractLabourCount, &fb.Headcount.Contract}, {cp.MigrantWorkersCount, &fb.Headcount.Migrant}, {cp.WomenCount, &fb.Headcount.Women}} {
				if x.v != nil {
					*x.p = itoa(*x.v)
				}
			}
		}
	}
	if doc, err := s.repo.EntityDoc(a.Org.ID, e.ID, "settings"); err == nil {
		var cs companySettings
		if json.Unmarshal(doc.Data, &cs) == nil && cs.AGOverridePolicy != "not_allowed" {
			for _, o := range cs.AGOverrides {
				in.Company.AGOverrides = append(in.Company.AGOverrides, compliance.AGOverride{ActCode: o.ActCode, LocationID: o.LocationID, Government: o.Government, Reason: o.Reason})
			}
		}
	}
	locs, profs, err := s.entityLocs(a, e, f)
	if err != nil {
		return in, err
	}
	ids := map[string]bool{}
	for _, l := range locs {
		ids[l.ID] = true
		pr := profs[l.ID]
		ll := compliance.LayeredLocation{Location: l, Industry: inList(pr.IndustryTags)}
		if l.Headcount > 0 {
			ll.Record.Direct = itoa(l.Headcount)
		} else if pr.HeadcountBand != "" {
			ll.Record.Direct = pr.HeadcountBand
		}
		for _, c := range pr.Contractors {
			ll.Contractors = append(ll.Contractors, c.Name)
		}
		if c := strings.TrimSpace(l.Contractor); c != "" && !contains(ll.Contractors, c) {
			ll.Contractors = append(ll.Contractors, c)
		}
		if ov, ok := d.Locations[l.ID]; ok {
			ll.Overrides, ll.Engagements, ll.MWScheduledEmployment = ov.LocationOverrides, ov.Engagements, ov.MWScheduledEmployment
		}
		in.Locations = append(in.Locations, ll)
	}
	if employees {
		ds, err := s.repo.ListDatasets(a.Org.ID)
		if err != nil {
			return in, err
		}
		sort.SliceStable(ds, func(i, j int) bool { return ds[i].CreatedAt.After(ds[j].CreatedAt) })
		for _, x := range ds {
			var emps []workforce.Employee
			for _, em := range x.Employees {
				if ids[em.LocationID] {
					emps = append(emps, em)
				}
			}
			if len(emps) > 0 {
				in.Employees = emps
				break
			}
		}
	}
	return in, nil
}
