// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

// The returns desk: a prioritised queue of the org's returns (due date,
// filing status, penalty exposure from the penalty reference, readiness of
// the data, online or offline) and chasers sent through the reminders module.
// Records does not file returns; the queue tracks what the user records.

import (
	"fmt"
	"net/http"
	"sort"
	"strings"
	"time"

	"interim-registers/workforce"
)

type rdItem struct {
	generator string
	forms     []string
}

func (s *Server) rdItemOf(it workforce.ReturnDue) rdItem {
	var x rdItem
	if s.retgen != nil {
		if k, ok := s.retgen.RuleKey(it); ok && s.retgen.Supports(k) {
			x.generator = k
		}
	}
	if strings.HasPrefix(it.FormatNote, "pack format(s): ") {
		for _, f := range strings.Split(strings.TrimPrefix(it.FormatNote, "pack format(s): "), ",") {
			x.forms = append(x.forms, strings.TrimSpace(f))
		}
	}
	return x
}

type rdQueueRow struct {
	ID           string     `json:"id"`
	Obligation   string     `json:"obligation"`
	LocationID   string     `json:"location_id"`
	LocationName string     `json:"location_name"`
	State        string     `json:"state"`
	ActCode      string     `json:"act_code"`
	Authority    string     `json:"authority"`
	Period       string     `json:"period"`
	DueDate      string     `json:"due_date"`
	DaysToDue    int        `json:"days_to_due"`
	Status       string     `json:"status"`
	Filed        bool       `json:"filed"`
	Penalty      string     `json:"penalty"`
	Readiness    string     `json:"readiness"` // ready | partial | no_data
	ReadyDetail  string     `json:"readiness_detail"`
	Mode         string     `json:"mode"`
	Portal       *RDPortal  `json:"portal,omitempty"`
	Universe     string     `json:"universe_id,omitempty"`
	Paths        []string   `json:"paths"`
	FormStatus   string     `json:"form_status"` // prescribed | researched_unverified | generic
	Urgency      int        `json:"urgency"`     // lower is more urgent
	LastChase    *time.Time `json:"last_chase,omitempty"`
}

// rdReadiness reports whether the data holds the item's location and period.
func rdReadiness(ds []workforce.Dataset, it workforce.ReturnDue, months int) (string, string) {
	if len(ds) == 0 {
		return "no_data", "No dataset yet: load or upload the data, or use direct entry."
	}
	t, err := time.Parse("2006-01", it.Period)
	if err != nil {
		return "no_data", "Unknown period."
	}
	want := map[string]bool{}
	for i := 0; i < months; i++ {
		want[t.AddDate(0, -i, 0).Format("2006-01")] = true
	}
	have := map[string]bool{}
	for _, d := range ds {
		for _, m := range d.Months {
			if m.LocationID == it.LocationID && want[m.Period] {
				have[m.Period] = true
			}
		}
	}
	switch {
	case len(have) == 0:
		return "no_data", "No wage records for this location in the return period: use direct entry or upload the data."
	case len(have) < len(want):
		return "partial", fmt.Sprintf("Wage records for %d of %d months of the return period.", len(have), len(want))
	}
	return "ready", "Wage records for the whole return period."
}

func rdMonthsOf(freq string) int {
	switch {
	case strings.Contains(freq, "half"):
		return 6
	case strings.Contains(freq, "annual"):
		return 12
	case strings.Contains(freq, "quarter"):
		return 3
	}
	return 1
}

// rdUrgency orders the queue: overdue first (most overdue first), then by
// due date; filed items last. Penalty exposure breaks ties.
func rdUrgency(r rdQueueRow) int {
	u := 100000 + r.DaysToDue*10
	if r.DaysToDue < 0 {
		u = 50000 + r.DaysToDue*10
	}
	if r.Filed {
		u += 1000000
	}
	if r.Penalty == "" {
		u++
	}
	return u
}

func (s *Server) rdQueue(a *authCtx, from, to string) ([]rdQueueRow, *apiError) {
	items, _, e := s.calendar(a.Org.ID, from, to)
	if e != nil {
		return nil, e
	}
	ds, err := s.repo.ListDatasets(a.Org.ID)
	if err != nil {
		return nil, repoErr(err)
	}
	filings := map[string]ReturnFiling{}
	s.repo.ServiceRead(func(st *serviceState) {
		for _, f := range st.Filings {
			if f.OrgID == a.Org.ID {
				filings[f.ReturnID] = f
			}
		}
	})
	today, _ := time.Parse("2006-01-02", s.now().Format("2006-01-02"))
	rows := make([]rdQueueRow, 0, len(items))
	for _, it := range items {
		if !a.inScope(it.LocationID) {
			continue
		}
		f, has := filings[it.ID]
		st := rwStatus(it, f, has, today.Format("2006-01-02"))
		due, _ := time.Parse("2006-01-02", it.DueDate)
		row := rdQueueRow{ID: it.ID, Obligation: it.Obligation, LocationID: it.LocationID, LocationName: it.LocationName, State: it.State, ActCode: it.ActCode,
			Authority: it.Authority, Period: it.Period, DueDate: it.DueDate, DaysToDue: int(due.Sub(today).Hours() / 24), Status: st,
			Filed: st == "Filed" || st == "Evidence verified" || st == "Evidence pending", Mode: "offline", Paths: []string{"direct"}, FormStatus: rfStatusGeneric}
		row.Penalty = penaltyExposure(penaltyFamilyForAct(it.ActCode))
		freq := ""
		if u, ok := s.rdForItem(a.Org.ID, s.rdItemOf(it)); ok {
			row.Universe, row.Mode, row.Portal, row.Paths, freq = u.ID, u.Mode, u.Portal, u.Paths, u.Frequency
			row.FormStatus = rdFormStatus(u)
			if row.Penalty == "" && u.Penalty != "" {
				row.Penalty = "Owner reference: " + u.Penalty + " (owner_supplied_unverified)"
			}
			if row.Authority == "" {
				row.Authority = u.Authority
			}
		} else if it.PortalOnly {
			row.Mode = "online"
		}
		row.Readiness, row.ReadyDetail = rdReadiness(ds, it, rdMonthsOf(freq))
		for _, h := range f.History {
			if h.Kind == "chase" {
				t := h.At
				row.LastChase = &t
			}
		}
		row.Urgency = rdUrgency(row)
		rows = append(rows, row)
	}
	sort.SliceStable(rows, func(i, j int) bool {
		if rows[i].Urgency != rows[j].Urgency {
			return rows[i].Urgency < rows[j].Urgency
		}
		return rows[i].Obligation < rows[j].Obligation
	})
	return rows, nil
}

func rdRange(r *http.Request, now time.Time) (string, string, *apiError) {
	q := r.URL.Query()
	from, to := q.Get("from"), q.Get("to")
	if from == "" {
		from = now.AddDate(0, -3, 0).Format("2006-01")
	}
	if to == "" {
		to = now.AddDate(0, 2, 0).Format("2006-01")
	}
	if !periodParam.MatchString(from) || !periodParam.MatchString(to) || to < from || monthsBetween(from, to) > 36 {
		return "", "", errf(http.StatusBadRequest, "bad_range", "from and to must be YYYY-MM, from ≤ to, at most 36 months")
	}
	return from, to, nil
}

// GET /returns/queue?from&to&location_id&act&authority&mode&status&readiness
func (s *Server) handleRDQueue(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	from, to, e := rdRange(r, s.now())
	if e != nil {
		return e
	}
	rows, e := s.rdQueue(a, from, to)
	if e != nil {
		return e
	}
	q := r.URL.Query()
	auth := strings.ToLower(q.Get("authority"))
	out := []rdQueueRow{}
	counts := map[string]int{"overdue": 0, "due_30": 0, "filed": 0, "online": 0, "offline": 0, "no_data": 0}
	acts, authorities := map[string]bool{}, map[string]bool{}
	for _, x := range rows {
		acts[x.ActCode] = true
		if x.Authority != "" {
			authorities[x.Authority] = true
		}
		switch {
		case x.Filed:
			counts["filed"]++
		case x.DaysToDue < 0:
			counts["overdue"]++
		case x.DaysToDue <= 30:
			counts["due_30"]++
		}
		counts[x.Mode]++
		if x.Readiness == "no_data" && !x.Filed {
			counts["no_data"]++
		}
		if (q.Get("location_id") != "" && x.LocationID != q.Get("location_id")) || (q.Get("act") != "" && x.ActCode != q.Get("act")) ||
			(auth != "" && !strings.Contains(strings.ToLower(x.Authority), auth)) || (q.Get("mode") != "" && x.Mode != q.Get("mode")) ||
			(q.Get("readiness") != "" && x.Readiness != q.Get("readiness")) {
			continue
		}
		switch q.Get("status") {
		case "open":
			if x.Filed {
				continue
			}
		case "overdue":
			if x.Filed || x.DaysToDue >= 0 {
				continue
			}
		case "filed":
			if !x.Filed {
				continue
			}
		}
		out = append(out, x)
	}
	from2, to2, next, pe := svcPage(r, len(out))
	if pe != nil {
		return pe
	}
	writeJSON(w, http.StatusOK, map[string]any{"from": from, "to": to, "items": out[from2:to2], "next_cursor": next, "matched": len(out), "counts": counts,
		"acts": rdKeys(acts), "authorities": rdKeys(authorities),
		"note": "Overdue first, then by due date; penalty exposure is reference only — verify with your adviser. Records does not file returns."})
	return nil
}

func rdKeys(m map[string]bool) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// POST /returns/queue/{id}/chase {user_id, note}: an in-app reminder through
// the reminders module to the member who has to act, recorded on the return.
func (s *Server) handleRDChase(w http.ResponseWriter, r *http.Request, p params, a *authCtx) *apiError {
	in, note, e := svcReadNote(r, 300, "note", false)
	if e != nil {
		return e
	}
	it, e := s.findReturn(a, p["id"])
	if e != nil {
		return e
	}
	if it == nil {
		return errNotFoundAPI
	}
	uid, _ := in["user_id"].(string)
	to := a.User
	if uid != "" {
		u, err := s.repo.UserByID(uid)
		if err != nil || u.OrgID != a.Org.ID {
			return errf(http.StatusUnprocessableEntity, "validation_failed", "choose a member of this organisation")
		}
		to = u
	}
	title := "Return due " + it.DueDate + ": " + it.Obligation
	body := it.LocationName + ", period " + it.Period + "."
	if note != "" {
		body += " " + note
	}
	s.alertsNotify(a.Org.ID, title, body, "/records/workspace/returns/"+it.ID, to.ID)
	err := s.repo.ServiceMutate(func(st *serviceState) error {
		k := rwKey(a.Org.ID, it.ID)
		f, ok := st.Filings[k]
		if !ok {
			f = ReturnFiling{OrgID: a.Org.ID, ReturnID: it.ID, State: "draft", Evidence: []ReturnEvidence{}, History: []CaseEvent{}}
		}
		f.LocationID, f.Period, f.Obligation, f.DueDate, f.ActCode = it.LocationID, it.Period, it.Obligation, it.DueDate, it.ActCode
		f.History = append(f.History, CaseEvent{ID: newID("evt_"), At: s.now(), Kind: "chase", Side: "client", ActorID: a.User.ID, ActorName: svcDisplayName(a.User),
			Text: "Reminder sent to " + svcDisplayName(to) + " in Records"})
		f.UpdatedAt = s.now()
		st.Filings[k] = f
		return nil
	})
	if err != nil {
		return repoErr(fmt.Errorf("record chase on %s: %w", it.ID, err))
	}
	writeJSON(w, http.StatusOK, map[string]any{"sent_to": svcDisplayName(to), "channel": "in-app (reminders)", "return_id": it.ID})
	return nil
}
