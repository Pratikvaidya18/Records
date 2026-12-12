// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

// Paged, filtered location list (phase 2 A, onboarding at scale). An
// organisation may hold 10,000 locations, so screens and pickers ask
// GET /locations for one page at a time:
//
//	limit      page size (default 100, at most 500)
//	after      cursor: the "next" value of the previous page
//	q          name, code, city, pincode or address contains (case-insensitive)
//	state      exact state
//	type       establishment type
//	entity_id  company / client / employer (includes its child entities)
//	zone       client grouping zone
//	ids        comma-separated ids (at most 500), e.g. to label a saved selection
//	fields=id  every matching id (no page), for "select all matching"
//
// Without any of these parameters the endpoint keeps its original shape (the
// whole in-scope list) for callers that predate paging.

import (
	"encoding/json"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"

	"interim-registers/workforce"
)

const (
	locationListDefaultLimit = 100
	locationListMaxLimit     = 500
)

// locationListParams are the query parameters that switch to paged mode.
var locationListParams = []string{"limit", "after", "q", "state", "type", "entity_id", "zone", "ids", "fields"}

// locationListItem is a location plus its onboarding code (when it has one).
type locationListItem struct {
	workforce.Location
	Code string `json:"code,omitempty"`
}

type locationListFilter struct {
	q, state, typ, zone string
	ids                 map[string]bool
	entities            map[string]bool // nil = any entity
	defaultInEntities   bool            // locations with no entity belong to the default entity
}

func locationListPaged(r *http.Request) bool {
	q := r.URL.Query()
	for _, k := range locationListParams {
		if q.Has(k) {
			return true
		}
	}
	return false
}

func (s *Server) handleLocationPage(w http.ResponseWriter, r *http.Request, a *authCtx) *apiError {
	q := r.URL.Query()
	f := locationListFilter{q: strings.ToLower(strings.TrimSpace(q.Get("q"))), state: strings.TrimSpace(q.Get("state")),
		typ: strings.TrimSpace(q.Get("type")), zone: strings.TrimSpace(q.Get("zone"))}
	var errs []string
	if len(f.q) > 100 {
		errs = append(errs, "q is limited to 100 characters")
	}
	if v := q.Get("limit"); v != "" {
		if n, err := strconv.Atoi(v); err != nil || n < 1 {
			errs = append(errs, "limit must be a positive number")
		}
	}
	if v := strings.TrimSpace(q.Get("ids")); v != "" {
		parts := strings.Split(v, ",")
		if len(parts) > locationListMaxLimit {
			errs = append(errs, "ids is limited to 500 values")
		}
		f.ids = map[string]bool{}
		for _, id := range parts {
			f.ids[strings.TrimSpace(id)] = true
		}
	}
	if len(errs) > 0 {
		return validationErr(errs)
	}
	all, err := s.repo.ListLocations(a.Org.ID)
	if err != nil {
		return repoErr(err)
	}
	if id := strings.TrimSpace(q.Get("entity_id")); id != "" {
		if e := s.locationEntityFilter(a, id, &f); e != nil {
			return e
		}
	}
	codes, err := s.repo.LocationProfiles(a.Org.ID)
	if err != nil {
		return repoErr(err)
	}
	inScope := locationScopeSet(a)
	scoped := make([]workforce.Location, 0, len(all))
	for _, l := range all {
		if inScope == nil || inScope[l.ID] {
			scoped = append(scoped, l)
		}
	}
	matched := make([]locationListItem, 0, len(scoped))
	for _, l := range scoped {
		it := locationListItem{Location: l, Code: codes[l.ID].Code}
		if f.match(it) {
			matched = append(matched, it)
		}
	}
	// Name order with the id as tie-break keeps the cursor stable.
	sort.Slice(matched, func(i, j int) bool {
		ni, nj := strings.ToLower(matched[i].Name), strings.ToLower(matched[j].Name)
		if ni != nj {
			return ni < nj
		}
		return matched[i].ID < matched[j].ID
	})
	out := map[string]any{"total": len(matched), "total_in_scope": len(scoped), "facets": locationFacets(scoped),
		"states": indianStates, "establishment_types": establishmentTypes}
	if q.Get("fields") == "id" {
		ids := make([]string, len(matched))
		for i, it := range matched {
			ids[i] = it.ID
		}
		out["ids"] = ids
		writeJSON(w, http.StatusOK, out)
		return nil
	}
	page, next := entityPage(matched, r, func(it locationListItem) string { return it.ID }, locationListDefaultLimit, locationListMaxLimit)
	out["locations"], out["next"] = page, next
	writeJSON(w, http.StatusOK, out)
	return nil
}

// locationEntityFilter resolves entity_id to the entity and its children.
func (s *Server) locationEntityFilter(a *authCtx, id string, f *locationListFilter) *apiError {
	ents, err := s.repo.ListEntities(a.Org.ID)
	if err != nil {
		return repoErr(err)
	}
	f.entities = map[string]bool{id: true}
	found := false
	for _, e := range ents {
		if e.ID == id {
			found, f.defaultInEntities = true, e.IsDefault
		}
	}
	if !found {
		return errNotFoundAPI
	}
	for changed := true; changed; {
		changed = false
		for _, e := range ents {
			if !f.entities[e.ID] && f.entities[e.ParentEntityID] {
				f.entities[e.ID], changed = true, true
			}
		}
	}
	return nil
}

// locationScopeSet turns the caller's location scope into a set (nil = all);
// a scope can hold thousands of ids, so a linear inScope per row is too slow.
func locationScopeSet(a *authCtx) map[string]bool {
	if !a.scoped() {
		return nil
	}
	set := make(map[string]bool, len(a.LocationIDs))
	for _, id := range a.LocationIDs {
		set[id] = true
	}
	return set
}

func (f locationListFilter) match(it locationListItem) bool {
	l := it.Location
	if f.ids != nil && !f.ids[l.ID] {
		return false
	}
	if f.state != "" && !strings.EqualFold(l.State, f.state) {
		return false
	}
	if f.zone != "" && !strings.EqualFold(l.Zone, f.zone) {
		return false
	}
	if f.typ != "" && !contains(l.EstablishmentTypes, f.typ) {
		return false
	}
	if f.entities != nil && !(f.entities[l.EntityID] || (l.EntityID == "" && f.defaultInEntities)) {
		return false
	}
	if f.q == "" {
		return true
	}
	for _, v := range []string{l.Name, it.Code, l.City, l.PIN, l.Address, l.State} {
		if v != "" && strings.Contains(strings.ToLower(v), f.q) {
			return true
		}
	}
	return false
}

// locationFacets lists the states, zones and establishment types in scope
// with their counts, so filter menus need no full list.
func locationFacets(locs []workforce.Location) map[string]any {
	states, zones, types := map[string]int{}, map[string]int{}, map[string]int{}
	for _, l := range locs {
		if l.State != "" {
			states[l.State]++
		}
		if l.Zone != "" {
			zones[l.Zone]++
		}
		for _, t := range l.EstablishmentTypes {
			types[t]++
		}
	}
	return map[string]any{"states": locationFacetList(states), "zones": locationFacetList(zones), "types": locationFacetList(types)}
}

type locationFacet struct {
	Value string `json:"value"`
	Count int    `json:"count"`
}

func locationFacetList(m map[string]int) []locationFacet {
	out := make([]locationFacet, 0, len(m))
	for k, n := range m {
		out = append(out, locationFacet{Value: k, Count: n})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Value < out[j].Value })
	return out
}

// locationUnchanged reports whether an upserted location and profile equal
// the stored ones, ignoring timestamps and the difference between an empty
// and an absent value.
func locationUnchanged(curL workforce.Location, curP LocationProfile, newL workforce.Location, newP LocationProfile) bool {
	curP.UpdatedAt, newP.UpdatedAt = time.Time{}, time.Time{}
	curP.Code, newP.Code = strings.ToUpper(curP.Code), strings.ToUpper(newP.Code)
	return locationCanonical(curL) == locationCanonical(newL) && locationCanonical(curP) == locationCanonical(newP)
}

// locationCanonical is v as JSON with empty values removed.
func locationCanonical(v any) string {
	raw, err := json.Marshal(v)
	if err != nil {
		return ""
	}
	var m any
	if json.Unmarshal(raw, &m) != nil {
		return ""
	}
	out, _ := json.Marshal(locationPrune(m))
	return string(out)
}

func locationPrune(v any) any {
	switch x := v.(type) {
	case map[string]any:
		for k, e := range x {
			if p := locationPrune(e); p == nil {
				delete(x, k)
			} else {
				x[k] = p
			}
		}
		if len(x) == 0 {
			return nil
		}
		return x
	case []any:
		if len(x) == 0 {
			return nil
		}
		for i := range x {
			x[i] = locationPrune(x[i])
		}
		return x
	case string:
		if x == "" {
			return nil
		}
	case bool:
		if !x {
			return nil
		}
	case float64:
		if x == 0 {
			return nil
		}
	}
	return v
}
