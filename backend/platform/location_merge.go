package platform

import (
	"net/http"
	"strings"

	"interim-registers/workforce"
)

// A client site or a remote group is not its own Shops & Establishments
// establishment. The user merges it, by hand, into the establishment whose
// registers should carry those people. The place stays on the list so it
// can be separated again. Nothing is merged on its own.

func (s *Server) handleMergeLocations(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	var in struct {
		Into        string   `json:"into"`
		LocationIDs []string `json:"location_ids"`
	}
	if e := decodeJSON(r, &in); e != nil {
		return e
	}
	intoID := strings.TrimSpace(in.Into)
	if intoID == "" || len(in.LocationIDs) == 0 {
		return errf(http.StatusUnprocessableEntity, "merge_incomplete", "choose the establishment and at least one place to merge into it")
	}
	all, err := s.repo.ListLocations(a.Org.ID)
	if err != nil {
		return repoErr(err)
	}
	byID := map[string]workforce.Location{}
	for _, l := range all {
		byID[l.ID] = l
	}
	target, ok := byID[intoID]
	if !ok || !a.inScope(target.ID) {
		return errNotFoundAPI
	}
	if target.MergedInto != "" {
		return errf(http.StatusUnprocessableEntity, "target_is_merged", "%s is itself merged into another establishment. Choose the establishment that keeps the registers.", target.Name)
	}
	var sources []workforce.Location
	seen := map[string]bool{}
	for _, id := range in.LocationIDs {
		id = strings.TrimSpace(id)
		if id == "" || seen[id] {
			continue
		}
		seen[id] = true
		if id == intoID {
			return errf(http.StatusUnprocessableEntity, "merge_self", "a place cannot be merged into itself")
		}
		src, ok := byID[id]
		if !ok || !a.inScope(src.ID) {
			return errNotFoundAPI
		}
		for _, other := range all {
			if other.MergedInto == src.ID {
				return errf(http.StatusUnprocessableEntity, "merge_has_children", "%s already has other places merged into it. Separate those first.", src.Name)
			}
		}
		sources = append(sources, src)
	}
	if len(sources) == 0 {
		return errf(http.StatusUnprocessableEntity, "merge_incomplete", "choose at least one place to merge")
	}
	for _, src := range sources {
		src.MergedInto = target.ID
		if err := s.repo.PutLocation(src); err != nil {
			return repoErr(err)
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"into": target.ID, "into_name": target.Name, "merged": len(sources),
		"note": "These places are not separate establishments. Their people are printed on the registers of " + target.Name + ".",
	})
	return nil
}

func (s *Server) handleUnmergeLocations(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	var in struct {
		LocationIDs []string `json:"location_ids"`
	}
	if e := decodeJSON(r, &in); e != nil {
		return e
	}
	all, err := s.repo.ListLocations(a.Org.ID)
	if err != nil {
		return repoErr(err)
	}
	byID := map[string]workforce.Location{}
	for _, l := range all {
		byID[l.ID] = l
	}
	n := 0
	for _, id := range in.LocationIDs {
		src, ok := byID[strings.TrimSpace(id)]
		if !ok || !a.inScope(src.ID) {
			return errNotFoundAPI
		}
		if src.MergedInto == "" {
			continue
		}
		src.MergedInto = ""
		if err := s.repo.PutLocation(src); err != nil {
			return repoErr(err)
		}
		n++
	}
	writeJSON(w, http.StatusOK, map[string]any{"separated": n})
	return nil
}

// mergedPlaceIDs are the places whose people print on this establishment.
func mergedPlaceIDs(all []workforce.Location, targetID string) (ids, names []string) {
	for _, l := range all {
		if l.MergedInto == targetID {
			ids = append(ids, l.ID)
			if strings.TrimSpace(l.Name) != "" {
				names = append(names, l.Name)
			}
		}
	}
	return ids, names
}

func mergedTarget(locs []workforce.Location, id string) string {
	for _, l := range locs {
		if l.ID == id {
			return l.MergedInto
		}
	}
	return ""
}
