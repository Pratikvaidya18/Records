package platform

import (
	"net/http"
	"strings"

	"interim-registers/notices"
)

// Team gaps item 10 (78fe4b0 re-test): the rule for a location's stored
// notice lists (wage rates, fines, rest days ...), in one place.
//
//   - An upload that has no sheet for a list, or only the sheet's header, or
//     rows for other locations, leaves that location's stored list alone.
//   - An upload sheet that has a row naming the location with every other
//     cell blank clears that location's stored list (an empty row is the
//     explicit "no entries").
//   - A person with location.manage can clear a list on the location's Notice
//     data screen (POST /locations/{id}/notice-data/clear), and the
//     Minimum-wage rates screen lists the locations whose notices print
//     entered wage rows instead of the rates.
//
// While a location holds entered wage rows they win over the organisation's
// rates and the owner table, and every notice with a wage table says so in
// its footer.
const noticeListRule = "A re-upload without a sheet for a list keeps the rows already stored. To clear a location's rows, add one row with only its location_name to that sheet, or use Clear on the location's Notice data screen."

func (s *Server) handleClearNoticeList(w http.ResponseWriter, r *http.Request, p params, a *authCtx) *apiError {
	loc, e := s.noticeLocationFor(a, p["id"])
	if e != nil {
		return e
	}
	var in struct {
		List string `json:"list"`
	}
	if e := decodeJSON(r, &in); e != nil {
		return e
	}
	in.List = strings.TrimSpace(in.List)
	known := false
	for _, l := range notices.Lists {
		if l.Key == in.List {
			known = true
		}
	}
	if !known {
		return errf(http.StatusUnprocessableEntity, "validation_failed", "unknown list %q", in.List)
	}
	st, e := s.noticeStore()
	if e != nil {
		return e
	}
	rec, ok := st.data(a.Org.ID, loc.ID)
	if ok {
		if _, has := rec.Data.Lists[in.List]; has {
			lists := map[string][]map[string]string{}
			for k, v := range rec.Data.Lists {
				if k != in.List {
					lists[k] = v
				}
			}
			rec.Data.Lists = lists
			rec.Origin, rec.UpdatedAt, rec.UpdatedBy = "user", s.now(), a.User.ID
			if err := st.putData(rec); err != nil {
				return repoErr(err)
			}
		}
	}
	v, e := s.noticeDataView(a, loc)
	if e != nil {
		return e
	}
	writeJSON(w, http.StatusOK, v)
	return nil
}

// enteredWageRateLocations lists the locations in the caller's scope whose
// notices print entered wage rows instead of the minimum-wage rates.
func (s *Server) enteredWageRateLocations(a *authCtx) []map[string]any {
	out := []map[string]any{}
	st, e := s.noticeStore()
	if e != nil {
		return out
	}
	locs, err := s.repo.ListLocations(a.Org.ID)
	if err != nil {
		return out
	}
	for _, l := range locs {
		if !a.inScope(l.ID) {
			continue
		}
		rec, ok := st.data(a.Org.ID, l.ID)
		if !ok || len(rec.Data.Lists["wage_rates"]) == 0 {
			continue
		}
		out = append(out, map[string]any{"location_id": l.ID, "name": l.Name, "state": l.State, "rows": len(rec.Data.Lists["wage_rates"]),
			"origin": rec.Origin, "updated_at": rec.UpdatedAt})
	}
	return out
}
