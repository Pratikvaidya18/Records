// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

import (
	"errors"
	"net/http"
	"regexp"
	"sort"
	"strings"

	"interim-registers/workforce"
)

// ---------- location resolver (CL-LOC-05) ----------

type locationAliasSuggestion struct {
	LocationID string `json:"location_id"`
	Name       string `json:"name"`
	Code       string `json:"code"`
	Score      int    `json:"score"`
	Why        string `json:"why"`
}

func locationSuggest(raw string, locs []workforce.Location, profs map[string]LocationProfile) []locationAliasSuggestion {
	n := locationNormCode(raw)
	var out []locationAliasSuggestion
	for _, l := range locs {
		code := profs[l.ID].Code
		nc, nn := locationNormCode(code), locationNormCode(l.Name)
		sc, why := 0, ""
		switch {
		case n == "":
		case nc != "" && n == nc:
			sc, why = 95, "matches the location code"
		case n == nn:
			sc, why = 90, "matches the location name"
		case nc != "" && (strings.Contains(n, nc) || strings.Contains(nc, n)):
			sc, why = 70, "contains the location code"
		case strings.Contains(nn, n) || strings.Contains(n, nn):
			sc, why = 60, "part of the location name"
		case locationNormCode(l.City) != "" && strings.Contains(n, locationNormCode(l.City)):
			sc, why = 40, "mentions the city "+l.City
		}
		if sc > 0 {
			out = append(out, locationAliasSuggestion{LocationID: l.ID, Name: l.Name, Code: code, Score: sc, Why: why})
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Score > out[j].Score })
	if len(out) > 3 {
		out = out[:3]
	}
	if out == nil {
		out = []locationAliasSuggestion{}
	}
	return out
}

func (s *Server) handleResolver(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	all, err := s.repo.ListLocations(a.Org.ID)
	if err != nil {
		return repoErr(err)
	}
	var locs []workforce.Location
	for _, l := range all {
		if a.inScope(l.ID) {
			locs = append(locs, l)
		}
	}
	profs, _ := s.repo.LocationProfiles(a.Org.ID)
	aliases, err := s.repo.ListAliases(a.Org.ID)
	if err != nil {
		return repoErr(err)
	}
	mapped := map[string]bool{}
	for _, x := range aliases {
		mapped[x.Norm] = true
	}
	for _, l := range locs {
		mapped[locationNormCode(l.Name)] = true
		if c := profs[l.ID].Code; c != "" {
			mapped[locationNormCode(c)] = true
		}
	}
	un, err := s.repo.ListUnresolved(a.Org.ID)
	if err != nil {
		return repoErr(err)
	}
	type pending struct {
		UnresolvedCode
		Suggestions []locationAliasSuggestion `json:"suggestions"`
	}
	open := []pending{}
	for _, u := range un {
		if !mapped[u.Norm] {
			open = append(open, pending{UnresolvedCode: u, Suggestions: locationSuggest(u.RawCode, locs, profs)})
		}
	}
	// ?test=a,b,c checks raw values without an upload
	tested := []map[string]any{}
	if t := r.URL.Query().Get("test"); t != "" {
		for i, raw := range strings.Split(t, ",") {
			if i >= 50 {
				break
			}
			raw = strings.TrimSpace(raw)
			if raw == "" {
				continue
			}
			tested = append(tested, map[string]any{"raw_code": raw, "resolved": mapped[locationNormCode(raw)], "suggestions": locationSuggest(raw, locs, profs)})
		}
	}
	vis := []LocationAlias{}
	for _, x := range aliases {
		if a.inScope(x.LocationID) {
			vis = append(vis, x)
		}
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
	open, _ = entityPage(open, r, func(x pending) string { return x.Norm }, 200, 1000)
	writeJSON(w, http.StatusOK, map[string]any{"unresolved": open, "aliases": vis, "locations": lr, "tested": tested,
		"note": "Uploads resolve a location by its name, its code or a saved alias. Values an upload could not match are listed here."})
	return nil
}

func (s *Server) handleAddAlias(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	var in struct {
		RawCode    string `json:"raw_code"`
		LocationID string `json:"location_id"`
	}
	if e := decodeJSON(r, &in); e != nil {
		return e
	}
	raw, ok := cleanText(in.RawCode, 120)
	if !ok || locationNormCode(raw) == "" {
		return validationErr([]string{"raw_code is required (plain text, max 120 characters)"})
	}
	if l, err := s.repo.Location(a.Org.ID, in.LocationID); err != nil || !a.inScope(l.ID) {
		return validationErr([]string{"location_id must be one of your locations"})
	}
	al := LocationAlias{ID: newID("lal_"), OrgID: a.Org.ID, RawCode: raw, Norm: locationNormCode(raw), LocationID: in.LocationID, CreatedBy: a.User.Name, CreatedAt: s.now()}
	if err := s.repo.PutAlias(al); err != nil {
		if errors.Is(err, ErrConflict) {
			return errf(http.StatusConflict, "alias_exists", "%q is already mapped; remove that mapping first", raw)
		}
		return repoErr(err)
	}
	writeJSON(w, http.StatusCreated, al)
	return nil
}

func (s *Server) handleDeleteAlias(w http.ResponseWriter, r *http.Request, p params, a *authCtx) *apiError {
	if err := s.repo.DeleteAlias(a.Org.ID, p["id"]); err != nil {
		return repoErr(err)
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

// withLocationAliases adds location codes and saved aliases as extra names
// for upload matching (called before parseUpload). Each extra entry carries
// the real location id, so rows resolve to the known location.
func (s *Server) withLocationAliases(orgID string, existing []workforce.Location) []workforce.Location {
	profs, _ := s.repo.LocationProfiles(orgID)
	aliases, _ := s.repo.ListAliases(orgID)
	byID := map[string]workforce.Location{}
	names := map[string]bool{}
	for _, l := range existing {
		byID[l.ID] = l
		names[strings.ToLower(l.Name)] = true
	}
	out := append([]workforce.Location{}, existing...)
	add := func(id, name string) {
		if l, ok := byID[id]; ok && name != "" && !names[strings.ToLower(name)] {
			l.Name = name
			out = append(out, l)
			names[strings.ToLower(name)] = true
		}
	}
	for id, p := range profs {
		add(id, p.Code)
	}
	for _, al := range aliases {
		add(al.LocationID, al.RawCode)
	}
	return out
}

var onboardingUnknownLocRe = regexp.MustCompile(`unknown location "([^"]{1,120})"`)

// noteUnresolvedLocations records location values an upload could not match
// (from its errors) for the resolver.
func (s *Server) noteUnresolvedLocations(orgID string, errs []uploadError) {
	seen := map[string]bool{}
	var raw []string
	for _, e := range errs {
		if m := onboardingUnknownLocRe.FindStringSubmatch(e.Message); m != nil && !seen[m[1]] {
			seen[m[1]] = true
			raw = append(raw, m[1])
		}
	}
	_ = s.repo.NoteUnresolved(orgID, raw, "upload", s.now())
}
