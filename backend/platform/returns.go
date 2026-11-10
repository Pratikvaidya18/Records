package platform

import (
	"net/http"
	"regexp"
	"strings"

	"interim-registers/workforce"
)

const returnsNote = "Due dates come from the sourced rules shown on each item. A generated or downloaded register is not a filed return: record filing yourself, with the acknowledgement reference."

var returnStatuses = map[string]bool{"prepared": true, "filed": true, "acknowledged": true, "due": true}
var periodParam = regexp.MustCompile(`^\d{4}-(0[1-9]|1[0-2])$`)

func (s *Server) returnsCalendar() (workforce.ReturnsCalendar, *apiError) {
	rc, ok := s.comp.(workforce.ReturnsCalendar)
	if !ok {
		return nil, errf(http.StatusNotImplemented, "returns_unavailable", "the returns calendar is not available in this build")
	}
	return rc, nil
}

// calendar computes the org's instances and overlays recorded filing status.
func (s *Server) calendar(orgID, from, to string) ([]workforce.ReturnDue, []workforce.ReturnUnsupported, *apiError) {
	rc, e := s.returnsCalendar()
	if e != nil {
		return nil, nil, e
	}
	locs, err := s.repo.ListLocations(orgID)
	if err != nil {
		return nil, nil, repoErr(err)
	}
	items, unsupported := rc.ReturnsCalendar(locs, from, to, s.now().Format("2006-01-02"))
	items, unsupported = addMasterReturns(items, unsupported, locs, from, to, s.now().Format("2006-01-02"))
	recorded, err := s.repo.ListReturnStatuses(orgID)
	if err != nil {
		return nil, nil, repoErr(err)
	}
	for i := range items {
		if r, ok := recorded[items[i].ID]; ok && r.Status != "due" {
			items[i].Status, items[i].Reference, items[i].Note = r.Status, r.Reference, r.Note
			items[i].UpdatedAt = r.UpdatedAt.Format("2006-01-02T15:04:05Z07:00")
		}
	}
	return items, unsupported, nil
}

func (s *Server) handleListReturns(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	q := r.URL.Query()
	now := s.now()
	from, to := q.Get("from"), q.Get("to")
	if from == "" {
		from = now.AddDate(0, -3, 0).Format("2006-01")
	}
	if to == "" {
		to = now.AddDate(0, 2, 0).Format("2006-01")
	}
	if !periodParam.MatchString(from) || !periodParam.MatchString(to) || to < from || monthsBetween(from, to) > 36 {
		return errf(http.StatusBadRequest, "bad_range", "from and to must be YYYY-MM, from ≤ to, at most 36 months")
	}
	items, unsupported, e := s.calendar(a.Org.ID, from, to)
	if e != nil {
		return e
	}
	if a.scoped() {
		in := items[:0:0]
		for _, it := range items {
			if a.inScope(it.LocationID) {
				in = append(in, it)
			}
		}
		un := unsupported[:0:0]
		for _, u := range unsupported {
			if a.inScope(u.LocationID) {
				un = append(un, u)
			}
		}
		items, unsupported = in, un
	}
	if s.retgen != nil {
		for i := range items {
			if k, ok := s.retgen.RuleKey(items[i]); ok && s.retgen.Supports(k) {
				items[i].Generator = k
			}
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"from": from, "to": to, "items": items, "unsupported": unsupported, "note": returnsNote})
	return nil
}

// wageMonths are the wage months a return item's generated file is computed
// from (the PT deduction statement of a due-month calendar item covers the
// month before); the item's period when the generator does not say.
func (s *Server) wageMonths(it workforce.ReturnDue) []string {
	if g, ok := s.retgen.(interface {
		WageMonths(workforce.ReturnDue) []string
	}); ok {
		if m := g.WageMonths(it); len(m) > 0 {
			return m
		}
	}
	return []string{it.Period}
}

func (s *Server) handleSetReturnStatus(w http.ResponseWriter, r *http.Request, p params, a *authCtx) *apiError {
	var in struct {
		Status    string `json:"status"`
		Reference string `json:"reference"`
		Note      string `json:"note"`
	}
	if e := decodeJSON(r, &in); e != nil {
		return e
	}
	in.Status, in.Reference, in.Note = strings.TrimSpace(in.Status), strings.TrimSpace(in.Reference), strings.TrimSpace(in.Note)
	if !returnStatuses[in.Status] {
		return errf(http.StatusBadRequest, "bad_status", "status must be prepared, filed, acknowledged or due")
	}
	if len(in.Reference) > 120 || len(in.Note) > 1000 {
		return errf(http.StatusBadRequest, "too_long", "reference ≤ 120 and note ≤ 1000 characters")
	}
	if in.Status == "acknowledged" && in.Reference == "" {
		return errf(http.StatusBadRequest, "reference_required", "an acknowledgement needs the authority's reference number")
	}
	// The id must belong to this org's own calendar (its locations), so ids
	// from another organisation are simply not found.
	item, e := s.findReturn(a, p["id"])
	if e != nil {
		return e
	}
	if item == nil {
		return errNotFoundAPI
	}
	rs := ReturnStatus{ID: item.ID, OrgID: a.Org.ID, Status: in.Status, Reference: in.Reference, Note: in.Note, UpdatedBy: a.User.ID, UpdatedAt: s.now()}
	if err := s.repo.PutReturnStatus(rs); err != nil {
		return repoErr(err)
	}
	if in.Status == "due" {
		item.Status, item.Reference, item.Note, item.UpdatedAt = item.ComputedStatus, "", "", ""
	} else {
		item.Status, item.Reference, item.Note = in.Status, in.Reference, in.Note
		item.UpdatedAt = rs.UpdatedAt.Format("2006-01-02T15:04:05Z07:00")
	}
	writeJSON(w, http.StatusOK, item)
	return nil
}

func monthsBetween(from, to string) int {
	fy, fm := atoi(from[:4]), atoi(from[5:])
	ty, tm := atoi(to[:4]), atoi(to[5:])
	return (ty-fy)*12 + tm - fm
}

func atoi(s string) int {
	n := 0
	for _, c := range s {
		n = n*10 + int(c-'0')
	}
	return n
}
