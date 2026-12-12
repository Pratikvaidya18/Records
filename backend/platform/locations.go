package platform

import (
	"errors"
	"net/http"
	"regexp"
	"sort"
	"strings"

	"interim-registers/workforce"
)

// States: 28 states, 8 union territories, plus the "New Delhi" alias used by
// the catalogue for the NCT of Delhi.
var indianStates = []string{
	"Andhra Pradesh", "Arunachal Pradesh", "Assam", "Bihar", "Chhattisgarh", "Goa", "Gujarat", "Haryana",
	"Himachal Pradesh", "Jharkhand", "Karnataka", "Kerala", "Madhya Pradesh", "Maharashtra", "Manipur",
	"Meghalaya", "Mizoram", "Nagaland", "Odisha", "Punjab", "Rajasthan", "Sikkim", "Tamil Nadu", "Telangana",
	"Tripura", "Uttar Pradesh", "Uttarakhand", "West Bengal",
	// union territories
	"Andaman and Nicobar Islands", "Chandigarh", "Dadra and Nagar Haveli and Daman and Diu", "Delhi",
	"Jammu and Kashmir", "Ladakh", "Lakshadweep", "Puducherry",
	// alias
	"New Delhi",
}

var establishmentTypes = []string{"shop", "commercial", "factory", "contractor_site", "bocw_site", "ismw", "plantation", "mine", "motor_transport", "beedi_cigar", "other"}

var registrationKeys = []string{"se", "factory_licence", "clra_licence", "clra_rc", "bocw_registration", "bocw_cess", "ismw_licence", "pf_code", "pf_subcode", "esi_code", "esi_subcode", "pt_registration", "lwf_registration", "pe_site_code", "lin"}

var pinRe = regexp.MustCompile(`^[1-9][0-9]{5}$`)

// stateAliases maps an accepted spelling to the name the format catalogue
// uses. Delhi's formats are catalogued under "New Delhi" (formats/source), so
// a location entered as "Delhi" is stored as "New Delhi"; otherwise it would
// silently match no Delhi format (scenario SC-035, PG-15).
var stateAliases = map[string]string{"Delhi": "New Delhi"}

// canonicalState returns the canonical spelling of a state (case-insensitive).
func canonicalState(s string) (string, bool) {
	s = strings.TrimSpace(s)
	for _, x := range indianStates {
		if strings.EqualFold(x, s) {
			if a, ok := stateAliases[x]; ok {
				return a, true
			}
			return x, true
		}
	}
	return "", false
}

// normaliseLocation validates and cleans a client-supplied location. The
// caller sets ID and OrgID.
func normaliseLocation(l workforce.Location) (workforce.Location, []string) {
	var errs []string
	var ok bool
	if l.Name, ok = cleanText(l.Name, 120); !ok || l.Name == "" {
		errs = append(errs, "name is required (max 120 characters)")
	}
	if strings.ContainsAny(l.Name, "/\\") {
		errs = append(errs, "name must not contain / or \\")
	}
	st, ok := canonicalState(l.State)
	if !ok {
		errs = append(errs, "state must be one of the 28 states, 8 union territories or \"New Delhi\"")
	}
	l.State = st
	for _, f := range []*string{&l.Address, &l.City, &l.Zone, &l.PrincipalEmployer, &l.Contractor, &l.NatureOfWork, &l.ManagerName, &l.MWZone} {
		v, ok := cleanText(*f, 300)
		if !ok {
			errs = append(errs, "text fields must be plain text (max 300 characters)")
			break
		}
		*f = v
	}
	if l.City == "" {
		errs = append(errs, "city is required")
	}
	if l.PIN = strings.TrimSpace(l.PIN); l.PIN != "" && !pinRe.MatchString(l.PIN) {
		errs = append(errs, "pin must be a 6-digit PIN code")
	}
	if len(l.EstablishmentTypes) == 0 {
		errs = append(errs, "establishment_types requires at least one of "+strings.Join(establishmentTypes, ", "))
	}
	seen := map[string]bool{}
	var types []string
	for _, t := range l.EstablishmentTypes {
		t = strings.ToLower(strings.TrimSpace(t))
		vals := []string{t}
		if !contains(establishmentTypes, t) {
			if vals = establishmentTypeAlias(t); vals == nil { // "S&E" → shop, commercial (establishment_alias.go)
				errs = append(errs, unknownEstablishmentTypeMsg(t))
				continue
			}
		}
		for _, t := range vals {
			if !seen[t] {
				seen[t] = true
				types = append(types, t)
			}
		}
	}
	l.EstablishmentTypes = types
	if l.Headcount < 0 || l.Headcount > 1000000 {
		errs = append(errs, "headcount must be between 0 and 1000000")
	}
	switch strings.ToLower(strings.TrimSpace(l.WeeklyOff)) {
	case "", "5-day", "6-day", "staggered":
		l.WeeklyOff = strings.ToLower(strings.TrimSpace(l.WeeklyOff))
	default:
		errs = append(errs, "weekly off must be 5-day, 6-day or staggered")
	}
	if day := workforce.CanonicalWeekday(l.WeeklyOffDay); l.WeeklyOffDay != "" && day == "" {
		errs = append(errs, "weekly off day must be a weekday, such as Wednesday")
	} else {
		l.WeeklyOffDay = day
	}
	if l.WeeklyOff == "staggered" && l.WeeklyOffDay == "" {
		errs = append(errs, "a staggered week needs the day that is usually off")
	}
	if len(l.Registrations) > 0 {
		reg := map[string]string{}
		for k, v := range l.Registrations {
			if !contains(registrationKeys, k) {
				errs = append(errs, "unknown registration key "+quote(k)+"; allowed: "+strings.Join(registrationKeys, ", "))
				continue
			}
			v, ok := cleanText(v, 80)
			if !ok {
				errs = append(errs, "registration values must be plain text (max 80 characters)")
				continue
			}
			if v != "" {
				reg[k] = v
			}
		}
		l.Registrations = reg
		if len(reg) == 0 {
			l.Registrations = nil
		}
	}
	return l, errs
}

func quote(s string) string { return "\"" + s + "\"" }

func validationErr(errs []string) *apiError {
	return &apiError{Status: http.StatusUnprocessableEntity, Code: "validation_failed", Msg: strings.Join(errs, "; "),
		Extra: map[string]any{"errors": errs}}
}

func (s *Server) handleListLocations(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	// A consultant preparer who names a client they are not assigned to is
	// refused like every other client-scoped call, not shown an empty list.
	if a.notAssigned != "" {
		return errNotAssigned(a.notAssigned)
	}
	if locationListPaged(r) { // phase 2 A: paged and filtered (location_list.go)
		return s.handleLocationPage(w, r, a)
	}
	all, err := s.repo.ListLocations(a.Org.ID)
	if err != nil {
		return repoErr(err)
	}
	locs := []workforce.Location{}
	scope := locationScopeSet(a)
	for _, l := range all {
		if scope == nil || scope[l.ID] {
			locs = append(locs, l)
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"locations": locs, "total": len(locs), "states": indianStates, "establishment_types": establishmentTypes})
	return nil
}

func (s *Server) handleCreateLocation(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	var in workforce.Location
	if e := decodeJSON(r, &in); e != nil {
		return e
	}
	l, errs := normaliseLocation(in)
	if len(errs) > 0 {
		return validationErr(errs)
	}
	l.ID, l.OrgID = newID("loc_"), a.Org.ID
	if e := s.assignLocationEntity(a, &l, nil); e != nil { // phase 2 A
		return e
	}
	if err := s.repo.PutLocation(l); err != nil {
		if errors.Is(err, ErrConflict) {
			return errf(http.StatusConflict, "duplicate_location", "a location named %q already exists", l.Name)
		}
		return repoErr(err)
	}
	s.keepNewLocationsInScope(a, l.EntityID, []string{l.ID})
	writeJSON(w, http.StatusCreated, l)
	return nil
}

func (s *Server) handleGetLocation(w http.ResponseWriter, r *http.Request, p params, a *authCtx) *apiError {
	l, err := s.repo.Location(a.Org.ID, p["id"])
	if err != nil {
		return repoErr(err)
	}
	if !a.inScope(l.ID) {
		return errNotFoundAPI
	}
	writeJSON(w, http.StatusOK, l)
	return nil
}

func (s *Server) handleUpdateLocation(w http.ResponseWriter, r *http.Request, p params, a *authCtx) *apiError {
	old, err := s.repo.Location(a.Org.ID, p["id"])
	if err != nil {
		return repoErr(err)
	}
	if !a.inScope(old.ID) { // phase 2 A: another entity's location is out of the work context
		return errNotFoundAPI
	}
	var in workforce.Location
	if e := decodeJSON(r, &in); e != nil {
		return e
	}
	l, errs := normaliseLocation(in)
	if len(errs) > 0 {
		return validationErr(errs)
	}
	// An edit that omits or blanks mw_zone keeps the zone; ?clear_mw_zone=1 removes it.
	_, l.MWZone = keptMWZone("", old.MWZone, l.MWZone, r.URL.Query().Get("clear_mw_zone") == "1")
	l.ID, l.OrgID = p["id"], a.Org.ID
	l.MergedInto = old.MergedInto                           // only the merge action changes this
	if e := s.assignLocationEntity(a, &l, &old); e != nil { // phase 2 A
		return e
	}
	if err := s.repo.PutLocation(l); err != nil {
		if errors.Is(err, ErrConflict) {
			return errf(http.StatusConflict, "duplicate_location", "a location named %q already exists", l.Name)
		}
		return repoErr(err)
	}
	if err := s.syncProfileMWZone(a.Org.ID, l); err != nil {
		return repoErr(err)
	}
	writeJSON(w, http.StatusOK, l)
	return nil
}

// syncProfileMWZone keeps a location profile's zone equal to the
// location's after a change made outside the profile editor.
func (s *Server) syncProfileMWZone(orgID string, l workforce.Location) error {
	profs, err := s.repo.LocationProfiles(orgID)
	if err != nil {
		return err
	}
	pr, ok := profs[l.ID]
	if !ok || pr.MWZone == l.MWZone {
		return nil
	}
	pr.MWZone, pr.UpdatedAt = l.MWZone, s.now()
	return s.repo.PutLocationProfile(pr)
}

func (s *Server) handleDeleteLocation(w http.ResponseWriter, r *http.Request, p params, a *authCtx) *apiError {
	if !a.inScope(p["id"]) { // phase 2 A: only locations in the work context
		return errNotFoundAPI
	}
	if err := s.repo.DeleteLocation(a.Org.ID, p["id"]); err != nil {
		return repoErr(err)
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

// ensureLocations creates the given locations for the org unless one with the
// same name (case-insensitive) exists in the same client; it returns
// name → id for all of them.
func (s *Server) ensureLocations(orgID string, want []workforce.Location) (map[string]string, error) {
	existing, err := s.repo.ListLocations(orgID)
	if err != nil {
		return nil, err
	}
	// Names are unique per client: a wanted location reuses the place of
	// that name in its own client, never another client's.
	key := func(entity, name string) string { return entity + "\x00" + strings.ToLower(name) }
	byName := map[string]string{}
	anyEntity := map[string]string{}
	for _, l := range existing {
		byName[key(l.EntityID, l.Name)] = l.ID
		anyEntity[strings.ToLower(l.Name)] = l.ID
	}
	out := map[string]string{}
	for _, l := range want {
		id, ok := byName[key(l.EntityID, l.Name)]
		if !ok {
			id, ok = byName[key("", l.Name)] // a place not yet in any client
		}
		if !ok && l.EntityID == "" {
			id, ok = anyEntity[strings.ToLower(l.Name)] // no client given: the org's place of that name
		}
		if ok {
			out[l.Name] = id
			continue
		}
		l.ID, l.OrgID = newID("loc_"), orgID
		if err := s.repo.PutLocation(l); err != nil {
			return nil, err
		}
		byName[key(l.EntityID, l.Name)] = l.ID
		anyEntity[strings.ToLower(l.Name)] = l.ID
		out[l.Name] = l.ID
	}
	return out, nil
}

func sortedKeys[V any](m map[string]V) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}
