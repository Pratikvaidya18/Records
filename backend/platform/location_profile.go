// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

// Location onboarding attributes (CL-LOC-03 and the workbook import):
// establishment types (several per location), appropriate government, the
// per-type details that applicability and the registers need (contractors
// at a contractor_site, the BOCW project, inter-state migrant workmen), tags
// and registrations with validity dates. One validator serves the editor and
// the bulk import so both accept exactly the same values.

import (
	"strings"

	"interim-registers/compliance"
	"interim-registers/workforce"
)

// locationProfileInput is the editor and import body for one location.
type locationProfileInput struct {
	Code                  string               `json:"code"` // read-only once set
	Name                  string               `json:"name"`
	Address               string               `json:"address"`
	PIN                   string               `json:"pin"`
	State                 string               `json:"state"`
	City                  string               `json:"city"`
	District              string               `json:"district"`
	MWZone                string               `json:"mw_zone"`
	CountryCode           string               `json:"country_code"`
	EstablishmentTypes    []string             `json:"establishment_types"`
	AppropriateGovernment string               `json:"appropriate_government"`
	ActivityType          string               `json:"activity_type"`
	Establishment         string               `json:"establishment"` // legacy single category; maps onto establishment_types
	ScenarioTags          []string             `json:"scenario_tags"`
	IndustryTags          []string             `json:"industry_tags"`
	HeadcountBand         string               `json:"headcount_band"`
	StartDate             string               `json:"start_date"`
	Notes                 string               `json:"notes"`
	Registrations         map[string]string    `json:"registrations"`
	RegValidTo            map[string]string    `json:"registration_valid_to"`
	Contractors           []LocationContractor `json:"contractors"`
	BOCW                  *BOCWProject         `json:"bocw"`
	ISMW                  *ISMWDetails         `json:"ismw"`
	PrincipalEmployer     string               `json:"principal_employer"`
	EstablishmentID       string               `json:"establishment_id"`

	// ClearMWZone is the explicit action that removes the minimum-wage
	// zone; a body that omits or blanks mw_zone keeps the recorded zone.
	ClearMWZone bool `json:"clear_mw_zone,omitempty"`
}

// locationCategoryTypes maps the legacy single category onto types.
var locationCategoryTypes = map[string][]string{"se": {"shop", "commercial"}, "factory": {"factory"}, "construction": {"bocw_site"}, "other": {"other"}}

// locationTypeRegistrations lists the registration keys each type expects.
var locationTypeRegistrations = map[string][]string{
	"factory": {"factory_licence"}, "contractor_site": {"clra_rc"}, "bocw_site": {"bocw_registration"},
	"ismw": {"ismw_licence"}, "shop": {"se"}, "commercial": {"se"},
}

const locationMaxContractors = 200

// locationApplyProfile validates in onto l and p. creating allows the code
// to be set; afterwards files and policies refer to it, so it is kept.
func locationApplyProfile(l *workforce.Location, p *LocationProfile, in locationProfileInput, creating bool) []string {
	var errs []string
	errs = append(errs, locationApplyAddress(l, p, in)...)
	errs = append(errs, locationApplyCode(p, in, creating)...)
	errs = append(errs, locationApplyTypes(l, p, in)...)
	errs = append(errs, locationApplyTags(p, in)...)
	errs = append(errs, locationApplyRegistrations(l, p, in)...)
	errs = append(errs, locationApplyContractors(l, p, in)...)
	errs = append(errs, locationApplyBOCW(p, in)...)
	errs = append(errs, locationApplyISMW(p, in)...)
	var ok bool
	if p.HeadcountBand = in.HeadcountBand; p.HeadcountBand != "" && !contains(onboardingHeadcountBands, p.HeadcountBand) {
		errs = append(errs, "headcount band must be one of "+strings.Join(onboardingHeadcountBands, ", "))
	}
	if p.StartDate = in.StartDate; p.StartDate != "" && !validDate(p.StartDate) {
		errs = append(errs, "start date must be YYYY-MM-DD")
	}
	if p.Notes, ok = cleanText(in.Notes, 600); !ok {
		errs = append(errs, "notes must be plain text (max 600 characters)")
	}
	p.EstablishmentID = strings.TrimSpace(in.EstablishmentID)
	return errs
}

func locationApplyAddress(l *workforce.Location, p *LocationProfile, in locationProfileInput) []string {
	var errs []string
	l.Name, l.Address, l.City, l.PIN = in.Name, in.Address, in.City, strings.TrimSpace(in.PIN)
	if in.State == "" && l.PIN != "" {
		if c := locationStatesForPIN(l.PIN); len(c) == 1 {
			in.State = c[0]
		}
	}
	l.State = in.State
	if l.PIN != "" && !pinRe.MatchString(l.PIN) {
		errs = append(errs, "Invalid pincode.")
	}
	var ok bool
	if p.District, ok = cleanText(in.District, 80); !ok {
		errs = append(errs, "district must be plain text")
	}
	if z, zok := cleanText(in.MWZone, 40); !zok {
		errs = append(errs, "minimum-wage zone must be plain text")
	} else {
		// A profile save without mw_zone wiped
		// the profile's zone while records.location kept it. The location's
		// zone is the one registers and checks read; the profile mirrors it.
		p.MWZone, l.MWZone = keptMWZone(p.MWZone, l.MWZone, z, in.ClearMWZone)
	}
	switch c := strings.ToUpper(strings.TrimSpace(in.CountryCode)); c {
	case "", "IN":
		p.CountryCode = "IN"
	default:
		errs = append(errs, "country_code must be IN (only India is supported)")
	}
	return errs
}

// keptMWZone decides the minimum-wage zone after an edit: a value sent
// sets it; clear removes it; omitted or blank keeps the zone already
// recorded (the location's, else the profile's). Profile and location
// always end with the same zone.
func keptMWZone(profile, location, sent string, clear bool) (string, string) {
	switch {
	case clear:
		return "", ""
	case sent != "":
		return sent, sent
	case strings.TrimSpace(location) != "":
		return location, location
	}
	return profile, profile
}

func locationApplyCode(p *LocationProfile, in locationProfileInput, creating bool) []string {
	c := strings.ToUpper(strings.TrimSpace(in.Code))
	if p.Code != "" && !creating {
		// The code is fixed once set, but a value sent with the edit is still
		// checked: an invalid or different code is an error, never a silent
		// keep of the old one. Blank means the caller did not send it.
		switch {
		case c == "" || c == p.Code:
			return nil
		case !entityCodeRe.MatchString(c):
			return []string{locationCodeMsg(c)}
		default:
			return []string{"location code is fixed once set (" + p.Code + "); " + c + " was not applied"}
		}
	}
	if !entityCodeRe.MatchString(c) {
		return []string{locationCodeMsg(c)}
	}
	p.Code = c
	return nil
}

func locationApplyTypes(l *workforce.Location, p *LocationProfile, in locationProfileInput) []string {
	var errs []string
	types := []string{}
	add := func(t string) {
		if t != "" && !contains(types, t) {
			types = append(types, t)
		}
	}
	for _, t := range in.EstablishmentTypes {
		t = strings.ToLower(strings.TrimSpace(t))
		if t == "" {
			continue
		}
		if !contains(establishmentTypes, t) {
			alias := establishmentTypeAlias(t) // "S&E" → shop, commercial (establishment_alias.go)
			if alias == nil {
				errs = append(errs, unknownEstablishmentTypeMsg(t))
				continue
			}
			for _, a := range alias {
				add(a)
			}
			continue
		}
		add(t)
	}
	if in.Establishment != "" {
		if c := establishmentCategoryAlias(in.Establishment); c != "" {
			in.Establishment = c
		}
		cat, ok := locationCategoryTypes[in.Establishment]
		if !ok {
			errs = append(errs, "establishment type must be one of "+strings.Join(onboardingEstCategories, ", ")+". "+establishmentHint)
		}
		for _, t := range cat {
			add(t)
		}
		p.Establishment = in.Establishment
	} else {
		p.Establishment = locationCategoryOf(types)
	}
	for _, t := range in.ScenarioTags {
		switch strings.ToLower(strings.TrimSpace(t)) {
		case "contractor", "pe":
			add("contractor_site")
		case "bocw":
			add("bocw_site")
		}
	}
	if len(types) == 0 {
		errs = append(errs, "at least one establishment type is required ("+strings.Join(establishmentTypes, ", ")+")")
	}
	l.EstablishmentTypes = types
	if in.ActivityType != "" && !contains(onboardingActivityTypes, in.ActivityType) {
		errs = append(errs, "activity type must be one of "+strings.Join(onboardingActivityTypes, ", "))
	}
	p.ActivityType = in.ActivityType
	switch g := strings.ToLower(strings.TrimSpace(in.AppropriateGovernment)); g {
	case "", "state":
		l.AppropriateGovernment = "state"
	case "central":
		l.AppropriateGovernment = "central"
	default:
		errs = append(errs, "appropriate government must be central or state")
	}
	return errs
}

// locationCategoryOf is the legacy category for a type list (the oldest
// screens and the sample workbook still read it).
func locationCategoryOf(types []string) string {
	switch {
	case contains(types, "factory"):
		return "factory"
	case contains(types, "bocw_site"):
		return "construction"
	case contains(types, "shop") || contains(types, "commercial"):
		return "se"
	case len(types) > 0:
		return "other"
	}
	return ""
}

func locationApplyTags(p *LocationProfile, in locationProfileInput) []string {
	var errs []string
	p.ScenarioTags = []string{}
	for _, t := range in.ScenarioTags {
		t = strings.ToLower(strings.TrimSpace(t))
		if t == "" {
			continue
		}
		if !contains(onboardingLocScenarioTags, t) {
			errs = append(errs, unknownScenarioTagMsg(t))
		} else if !contains(p.ScenarioTags, t) {
			p.ScenarioTags = append(p.ScenarioTags, t)
		}
	}
	p.IndustryTags = []string{}
	for _, raw := range in.IndustryTags {
		t := industryTagKey(raw)
		if t == "" {
			continue
		}
		if !contains(onboardingIndustryTags, t) {
			errs = append(errs, unknownIndustryTagMsg(raw))
		} else if !contains(p.IndustryTags, t) {
			p.IndustryTags = append(p.IndustryTags, t)
		}
	}
	return errs
}

func locationApplyRegistrations(l *workforce.Location, p *LocationProfile, in locationProfileInput) []string {
	var errs []string
	reg := map[string]string{}
	for k, v := range in.Registrations {
		if !contains(registrationKeys, k) {
			errs = append(errs, "unknown registration key "+quote(k)+"; allowed: "+strings.Join(registrationKeys, ", "))
			continue
		}
		v, ok := cleanText(v, 80)
		if !ok {
			errs = append(errs, "registration "+k+" must be plain text (max 80 characters)")
			continue
		}
		if v != "" {
			reg[k] = v
		}
	}
	if in.Registrations != nil || len(reg) > 0 {
		l.Registrations = reg
		if len(reg) == 0 {
			l.Registrations = nil
		}
	}
	p.RegValidTo = map[string]string{}
	for k, v := range in.RegValidTo {
		if v == "" {
			continue
		}
		if !contains(registrationKeys, k) || !validDate(v) {
			errs = append(errs, "registration validity for "+k+" must be a date YYYY-MM-DD on a known registration")
			continue
		}
		p.RegValidTo[k] = v
	}
	return errs
}

func locationApplyContractors(l *workforce.Location, p *LocationProfile, in locationProfileInput) []string {
	var errs []string
	if v, ok := cleanText(in.PrincipalEmployer, 300); ok {
		if v != "" || in.PrincipalEmployer != "" {
			l.PrincipalEmployer = v
		}
	} else {
		errs = append(errs, "principal employer must be plain text (max 300 characters)")
	}
	if len(in.Contractors) > locationMaxContractors {
		errs = append(errs, "at most 200 contractors per location")
	}
	p.Contractors = []LocationContractor{}
	for i, c := range in.Contractors {
		if i >= locationMaxContractors {
			break
		}
		var ok1, ok2, ok3, ok4 bool
		c.Name, ok1 = cleanText(c.Name, 160)
		c.Address, ok2 = cleanText(c.Address, 300)
		c.LicenceNo, ok3 = cleanText(c.LicenceNo, 80)
		c.NatureOfWork, ok4 = cleanText(c.NatureOfWork, 200)
		if !ok1 || !ok2 || !ok3 || !ok4 || c.Name == "" {
			errs = append(errs, "contractor "+itoa(i+1)+": a plain-text name is required")
			continue
		}
		if c.LicenceValidTo != "" && !validDate(c.LicenceValidTo) {
			errs = append(errs, "contractor "+itoa(i+1)+": licence validity must be YYYY-MM-DD")
		}
		if c.MaxWorkers < 0 || c.MaxWorkers > 100000 {
			errs = append(errs, "contractor "+itoa(i+1)+": max workers must be 0 to 100000")
		}
		p.Contractors = append(p.Contractors, c)
	}
	if contains(l.EstablishmentTypes, "contractor_site") && len(p.Contractors) > 0 && l.Contractor == "" {
		// the registers print the first contractor in the site header
		l.Contractor = p.Contractors[0].Name
		if p.Contractors[0].Address != "" {
			l.Contractor += ", " + p.Contractors[0].Address
		}
	}
	return errs
}

func locationApplyBOCW(p *LocationProfile, in locationProfileInput) []string {
	p.BOCW = nil
	if in.BOCW == nil {
		return nil
	}
	var errs []string
	b := *in.BOCW
	var ok1, ok2 bool
	b.Name, ok1 = cleanText(b.Name, 200)
	b.CessRegistration, ok2 = cleanText(b.CessRegistration, 80)
	if !ok1 || !ok2 {
		errs = append(errs, "BOCW project name and cess registration must be plain text")
	}
	if b.EstimatedCost != "" {
		if _, err := parseMoney(b.EstimatedCost); err != nil {
			errs = append(errs, "BOCW estimated cost must be a rupee amount")
		}
	}
	if b.StartDate != "" && !validDate(b.StartDate) || b.EndDate != "" && !validDate(b.EndDate) {
		errs = append(errs, "BOCW project dates must be YYYY-MM-DD")
	} else if b.StartDate != "" && b.EndDate != "" && b.EndDate < b.StartDate {
		errs = append(errs, "BOCW project end must not be before its start")
	}
	p.BOCW = &b
	return errs
}

func locationApplyISMW(p *LocationProfile, in locationProfileInput) []string {
	p.ISMW = nil
	if in.ISMW == nil {
		return nil
	}
	var errs []string
	d := ISMWDetails{HomeStates: []string{}}
	var ok bool
	if d.LicenceNo, ok = cleanText(in.ISMW.LicenceNo, 80); !ok {
		errs = append(errs, "ISMW licence must be plain text")
	}
	for _, st := range in.ISMW.HomeStates {
		c, ok := canonicalState(st)
		if !ok {
			errs = append(errs, "ISMW home state "+quote(st)+" is not an Indian state or union territory")
			continue
		}
		if !contains(d.HomeStates, c) {
			d.HomeStates = append(d.HomeStates, c)
		}
	}
	p.ISMW = &d
	return errs
}

// locationMissingRegistrations lists the registrations a location's types
// expect but it lacks (shown as warnings, never a save error).
func locationMissingRegistrations(l workforce.Location) []string {
	var out []string
	for _, t := range l.EstablishmentTypes {
		for _, k := range locationTypeRegistrations[t] {
			if l.Registrations[k] == "" && !contains(out, k) {
				out = append(out, k)
			}
		}
	}
	return out
}

// applicabilityPerContractor repeats each applicable CLRA row once per
// contractor at the site: under CLRA each contractor keeps its own registers
// (workmen employed, muster roll, wages, cards, slips, deductions, fines,
// advances, overtime) for the workers it engages there. The principal
// employer's register of contractors stays one per site and lists them all.
func (s *Server) applicabilityPerContractor(orgID string, items []workforce.Applicability) []workforce.Applicability {
	profs, err := s.repo.LocationProfiles(orgID)
	if err != nil {
		return items
	}
	lib := s.libFor(orgID)
	out := make([]workforce.Applicability, 0, len(items))
	for _, it := range items {
		cs := profs[it.LocationID].Contractors
		if it.State != "applicable" || len(cs) == 0 || it.Contractor != "" {
			out = append(out, it)
			continue
		}
		if f, ok := lib.Get(it.FormatID); !ok || !perContractor(f) {
			out = append(out, it)
			continue
		}
		for _, c := range cs {
			x := it
			x.Contractor = c.Name
			x.Reason += "; kept by contractor " + c.Name
			out = append(out, x)
		}
	}
	return out
}

// perContractor reports whether a format is kept by each contractor at a
// site: CLRA registers (clraPerContractor) and, for months under the Labour
// Codes, the worker registers of the OSH Code (oshPerContractor).
func perContractor(f workforce.FormatEntry) bool {
	switch f.ActCode {
	case "clra":
		return clraPerContractor(f)
	case "code_oshwc":
		return oshPerContractor(f)
	}
	return false
}

// oshPerContractor: the OSH Code replaced CLRA, and a contractor still keeps
// its own registers for the workers it engages. The registers that record
// workers (employees, attendance/muster, wages, leave) are therefore kept
// once per contractor; establishment-level registers (accidents, health,
// establishment) and the register of contractors stay one per site. D-029:
// the owner should confirm this split against the OSH Code rules.
func oshPerContractor(f workforce.FormatEntry) bool {
	if strings.Contains(strings.ToLower(f.Title), "register of contractors") {
		return false
	}
	switch compliance.RegisterKind(f) {
	case "employees", "attendance", "wages", "leave":
		return true
	}
	return false
}

// clraPerContractor reports whether a CLRA format is kept by each contractor.
// Form numbers differ between the central and state rules (Form XII is the
// register of contractors centrally and a muster roll in some states), so
// the title decides: only the principal employer's register of contractors
// is kept once per site.
func clraPerContractor(f workforce.FormatEntry) bool {
	return !strings.Contains(strings.ToLower(f.Title), "register of contractors")
}

// contractorRenderFacts narrows one site's render facts to one contractor:
// the header carries that contractor's name, address, licence and nature of
// work, and the rows are the workers it engages (employees whose contractor
// matches). When no worker at the site names a contractor and the site has
// a single contractor, its contract workers are taken to be that
// contractor's.
func (s *Server) contractorRenderFacts(orgID, name string, loc workforce.Location, emps []workforce.Employee, months, history []workforce.MonthRecord) (workforce.Location, []workforce.Employee, []workforce.MonthRecord, []workforce.MonthRecord) {
	profs, _ := s.repo.LocationProfiles(orgID)
	cs := profs[loc.ID].Contractors
	for _, c := range cs {
		if strings.EqualFold(c.Name, name) {
			loc.Contractor = strings.TrimSpace(strings.Join([]string{c.Name, c.Address}, ", "))
			loc.Contractor = strings.TrimSuffix(loc.Contractor, ",")
			if c.NatureOfWork != "" {
				loc.NatureOfWork = c.NatureOfWork
			}
			regs := make(map[string]string, len(loc.Registrations)+1)
			for k, v := range loc.Registrations {
				regs[k] = v
			}
			regs["clra_licence"] = c.LicenceNo
			loc.Registrations = regs
		}
	}
	named := false
	for _, e := range emps {
		if e.Contractor != "" {
			named = true
			break
		}
	}
	keep := map[string]bool{}
	var out []workforce.Employee
	for _, e := range emps {
		if strings.EqualFold(e.Contractor, name) || (!named && len(cs) == 1 && (e.EngagedVia == "contractor" || e.Nature == "contract")) {
			keep[e.Code] = true
			out = append(out, e)
		}
	}
	return loc, out, contractorMonths(months, keep), contractorMonths(history, keep)
}

func contractorMonths(ms []workforce.MonthRecord, keep map[string]bool) []workforce.MonthRecord {
	var out []workforce.MonthRecord
	for _, m := range ms {
		if keep[m.EmployeeCode] {
			out = append(out, m)
		}
	}
	return out
}
