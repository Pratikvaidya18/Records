// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

// Compliance calendar (phase 2 workstream N). One list of dated items per
// org, location and entity, built from what already exists: the returns
// calendar (returns.go, with the filing workbench state), bundles and pack
// locks for register cycles, notices packs for notice reviews, location
// registrations with validity dates for licence renewals, datasets for
// payroll uploads, workstream B's missing-information requests and
// workstream H's tasks. Nothing is stored: the calendar is recomputed.
//
// Register, payroll-upload and notice-review dates are Records practice
// defaults (configurable per org), not statutory due dates; each such item
// says so in its note.

import (
	"fmt"
	"net/http"
	"sort"
	"strings"
	"time"

	"interim-registers/workforce"
)

// CalendarItem is one dated obligation or action.
type CalendarItem struct {
	ID            string         `json:"id"`
	Kind          string         `json:"kind"` // return | register | register_lock | register_annual | notice | licence | payroll_upload | missing_data | task
	Title         string         `json:"title"`
	LocationID    string         `json:"location_id,omitempty"`
	LocationName  string         `json:"location_name,omitempty"`
	EntityID      string         `json:"entity_id,omitempty"`
	Period        string         `json:"period,omitempty"`
	DueDate       string         `json:"due_date"`
	Status        string         `json:"status"` // upcoming | due_today | overdue | done
	DaysUntil     int            `json:"days_until"`
	Done          bool           `json:"done"`
	State         string         `json:"state,omitempty"` // kind-specific detail (e.g. generated_not_locked)
	Act           string         `json:"act,omitempty"`
	Recurrence    string         `json:"recurrence"` // monthly | annual | half_yearly | once
	PenaltyFamily string         `json:"penalty_family,omitempty"`
	Exposure      string         `json:"exposure,omitempty"` // "Possible exposure: …" on overdue items only
	Priority      *PriorityScore `json:"priority,omitempty"` // returns: shared score (alerts_priority.go)
	Online        bool           `json:"online,omitempty"`   // returns: filed on a portal
	BlocksRef     string         `json:"blocks,omitempty"`   // data gaps: the item the gap blocks
	Link          string         `json:"link"`
	Source        string         `json:"source"`
	Note          string         `json:"note,omitempty"`
	Assignees     []string       `json:"-"` // user ids addressed directly (requests, tasks)
	LocationIDs   []string       `json:"-"` // org-wide items that touch several locations
}

// alertsKindLabels name the calendar kinds.
var alertsKindLabels = map[string]string{
	"return": "Return or remittance", "register": "Monthly registers", "register_lock": "Lock registers",
	"register_annual": "Annual registers", "notice": "Notice display review", "licence": "Licence or registration renewal",
	"payroll_upload": "Payroll data upload", "missing_data": "Missing information", "task": "Task", "data_gap": "Data gap",
	"mw_revision": "Minimum wage revision", "freshness_review": "Quarterly freshness review",
}

// alertsRegistrationLabels name the location registration keys.
var alertsRegistrationLabels = map[string]string{
	"se": "Shops and establishments registration", "factory_licence": "Factory licence", "clra_rc": "CLRA registration certificate",
	"clra_licence": "CLRA contractor licence", "bocw_registration": "BOCW registration", "ismw_licence": "Inter-state migrant workmen licence",
	"pf_code": "PF establishment code", "esi_code": "ESI employer code", "pt_registration": "Professional tax registration", "lwf_registration": "LWF registration",
}

const alertsPracticeNote = "Records practice default (set in Reminder settings), not a statutory due date."

// alertsLoc is the subset of a location the calendar needs.
type alertsLoc struct {
	ID, Name, EntityID string
}

// alertsCalendarInput carries everything one build needs.
type alertsCalendarInput struct {
	OrgID    string
	From, To string // YYYY-MM inclusive
	Today    string // YYYY-MM-DD in the org's time zone
	Settings ReminderSettings
}

func alertsMonthAdd(p string, n int) string {
	t, err := time.Parse("2006-01", p)
	if err != nil {
		return p
	}
	return t.AddDate(0, n, 0).Format("2006-01")
}

func alertsDayIn(p string, day int) string {
	t, _ := time.Parse("2006-01", p)
	last := t.AddDate(0, 1, -1).Day()
	if day > last {
		day = last
	}
	if day < 1 {
		day = 1
	}
	return fmt.Sprintf("%s-%02d", p, day)
}

func alertsDaysBetween(from, to string) int {
	a, err1 := time.Parse("2006-01-02", from)
	b, err2 := time.Parse("2006-01-02", to)
	if err1 != nil || err2 != nil {
		return 0
	}
	return int(b.Sub(a).Hours() / 24)
}

// alertsFinish sets status, days and exposure from the dates.
func alertsFinish(it *CalendarItem, today string) {
	it.DaysUntil = alertsDaysBetween(today, it.DueDate)
	switch {
	case it.Done:
		it.Status = "done"
	case it.DueDate < today:
		it.Status = "overdue"
	case it.DueDate == today:
		it.Status = "due_today"
	default:
		it.Status = "upcoming"
	}
	if it.Status == "overdue" && it.PenaltyFamily != "" {
		it.Exposure = penaltyExposure(it.PenaltyFamily)
	}
}

// buildCalendar computes the org's calendar items whose due date falls in
// [From, To] (licences already expired and overdue requests and tasks are
// kept even when older) and notes about sources that could not be read.
func (s *Server) buildCalendar(in alertsCalendarInput) ([]CalendarItem, []string) {
	var out []CalendarItem
	var notes []string
	locs, err := s.repo.ListLocations(in.OrgID)
	if err != nil {
		return nil, []string{"locations could not be read"}
	}
	byID := map[string]alertsLoc{}
	for _, l := range locs {
		byID[l.ID] = alertsLoc{ID: l.ID, Name: l.Name, EntityID: l.EntityID}
	}
	start, end := in.From+"-01", alertsDayIn(in.To, 31)
	inWindow := func(d string) bool { return d >= start && d <= end }

	ret, n := s.alertsReturns(in, byID)
	out = append(out, ret...)
	notes = append(notes, n...)
	out = append(out, s.alertsRegisters(in, locs, inWindow)...)
	out = append(out, s.alertsPayroll(in, locs, inWindow)...)
	out = append(out, s.alertsNotices(in, locs, inWindow)...)
	out = append(out, s.noticeProofCalendar(in, locs, inWindow)...) // phase 2 O2: display-notice proof (notice_proof.go)
	out = append(out, s.alertsLicences(in, byID, end)...)
	out = append(out, s.alertsRequests(in, byID, inWindow)...)
	out = append(out, s.alertsTasks(in, byID, inWindow)...)
	out = append(out, s.alertsLedgerItems(in, inWindow)...)
	out = append(out, s.ccCalendarItems(in)...) // workstream Y: contractor documents (ccompliance_alerts.go)
	for i := range out {
		if l, ok := byID[out[i].LocationID]; ok {
			out[i].LocationName, out[i].EntityID = l.Name, l.EntityID
		}
		alertsFinish(&out[i], in.Today)
	}
	alertsApplyPriority(out, in.Settings.Priority)
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].DueDate != out[j].DueDate {
			return out[i].DueDate < out[j].DueDate
		}
		return out[i].ID < out[j].ID
	})
	return out, notes
}

func (s *Server) alertsReturns(in alertsCalendarInput, byID map[string]alertsLoc) ([]CalendarItem, []string) {
	items, _, e := s.calendar(in.OrgID, in.From, in.To)
	if e != nil {
		return nil, []string{"returns calendar not available: " + e.Msg}
	}
	var out []CalendarItem
	for _, it := range items {
		f, has := s.rwFiling(in.OrgID, it.ID)
		done := it.Status == "filed" || it.Status == "acknowledged" || (has && (f.State == "filed" || f.State == "verified"))
		state := it.Status
		if has {
			state = f.State
		}
		out = append(out, CalendarItem{ID: "ret:" + it.ID, Kind: "return", Title: it.Obligation, LocationID: it.LocationID, Period: it.Period,
			DueDate: it.DueDate, Done: done, State: state, Act: it.ActCode, Recurrence: "monthly", Online: it.PortalOnly, PenaltyFamily: penaltyFamilyForAct(it.ActCode),
			Link: "/records/workspace/returns/" + it.ID, Source: "Returns calendar (" + alertsOr(it.Provenance.Source, it.Origin) + ")"})
	}
	return out, nil
}

func alertsOr(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

// alertsBundleCover reports, per period and location, a generated bundle
// and whether its pack is locked.
type alertsCover struct {
	generated, locked bool
}

func (s *Server) alertsBundleCoverage(orgID string, locs []workforce.Location) map[string]alertsCover {
	cov := map[string]alertsCover{}
	bs, err := s.repo.ListBundles(orgID)
	if err != nil {
		return cov
	}
	locked := map[string]bool{}
	if ls, err := s.repo.ListFinalPackLocks(orgID); err == nil {
		for _, l := range ls {
			locked[l.BundleID] = true
		}
	}
	for _, b := range bs {
		if b.Status != "done" && b.Status != "partial" {
			continue
		}
		for _, p := range periodsBetween(b.Request.PeriodFrom, b.Request.PeriodTo) {
			for _, l := range locs {
				if len(b.Request.LocationIDs) > 0 && !contains(b.Request.LocationIDs, l.ID) {
					continue
				}
				k := p + "|" + l.ID
				c := cov[k]
				c.generated = true
				c.locked = c.locked || locked[b.ID]
				cov[k] = c
			}
		}
	}
	return cov
}

func (s *Server) alertsRegisters(in alertsCalendarInput, locs []workforce.Location, inWindow func(string) bool) []CalendarItem {
	cov := s.alertsBundleCoverage(in.OrgID, locs)
	var out []CalendarItem
	for p := alertsMonthAdd(in.From, -1); p <= in.To; p = alertsMonthAdd(p, 1) {
		next := alertsMonthAdd(p, 1)
		due := alertsDayIn(next, in.Settings.RegisterDueDay)
		lockDue := alertsDayIn(next, in.Settings.RegisterDueDay+5)
		for _, l := range locs {
			c := cov[p+"|"+l.ID]
			if inWindow(due) {
				state := "not_generated"
				if c.generated {
					state = "generated"
				}
				out = append(out, CalendarItem{ID: "reg:" + p + ":" + l.ID, Kind: "register", Title: "Wage and attendance registers for " + p, LocationID: l.ID,
					Period: p, DueDate: due, Done: c.generated, State: state, Recurrence: "monthly", PenaltyFamily: "register_not_maintained",
					Link: "/records/workspace/runs/new/context", Source: "Bundles", Note: "After the wage period closes. " + alertsPracticeNote})
			}
			if c.generated && inWindow(lockDue) {
				out = append(out, CalendarItem{ID: "lock:" + p + ":" + l.ID, Kind: "register_lock", Title: "Lock the final register pack for " + p, LocationID: l.ID,
					Period: p, DueDate: lockDue, Done: c.locked, State: map[bool]string{true: "locked", false: "generated_not_locked"}[c.locked], Recurrence: "monthly",
					PenaltyFamily: "register_not_maintained", Link: "/records/workspace/register-viewer", Source: "Pack locks", Note: alertsPracticeNote})
			}
		}
		if strings.HasSuffix(p, "-12") {
			due := alertsDayIn(alertsMonthAdd(p, 1), 31)
			if inWindow(due) {
				for _, l := range locs {
					c := cov[p+"|"+l.ID]
					out = append(out, CalendarItem{ID: "areg:" + p[:4] + ":" + l.ID, Kind: "register_annual", Title: "Annual registers for " + p[:4] + " (leave, bonus and annual summaries)",
						LocationID: l.ID, Period: p, DueDate: due, Done: c.generated, Recurrence: "annual", PenaltyFamily: "register_not_maintained",
						Link: "/records/workspace/runs/new/context", Source: "Bundles", Note: "Year-end review of annual registers. " + alertsPracticeNote})
				}
			}
		}
	}
	return out
}

func (s *Server) alertsPayroll(in alertsCalendarInput, locs []workforce.Location, inWindow func(string) bool) []CalendarItem {
	have := map[string]bool{}
	if ds, err := s.repo.ListDatasets(in.OrgID); err == nil {
		for _, d := range ds {
			for _, m := range d.Months {
				have[m.Period+"|"+m.LocationID] = true
			}
			for _, p := range d.Periods {
				have[p+"|*"] = true
			}
		}
	}
	var out []CalendarItem
	for p := alertsMonthAdd(in.From, -1); p <= in.To; p = alertsMonthAdd(p, 1) {
		due := alertsDayIn(alertsMonthAdd(p, 1), in.Settings.PayrollUploadDay)
		if !inWindow(due) {
			continue
		}
		for _, l := range locs {
			ok := have[p+"|"+l.ID]
			out = append(out, CalendarItem{ID: "pay:" + p + ":" + l.ID, Kind: "payroll_upload", Title: "Upload payroll and attendance for " + p, LocationID: l.ID,
				Period: p, DueDate: due, Done: ok, Recurrence: "monthly", Link: "/records/workspace/data", Source: "Datasets",
				Note: "Data needed before the registers can be prepared. " + alertsPracticeNote})
		}
	}
	return out
}

// alertsNotices: review the displayed minimum-wage notice after each
// half-yearly revision (1 April, 1 October: most states revise the variable
// dearness allowance on these dates) and display the holiday list for each
// calendar year. Done when a notices pack covering the location was
// generated on or after the effective date.
func (s *Server) alertsNotices(in alertsCalendarInput, locs []workforce.Location, inWindow func(string) bool) []CalendarItem {
	packs := map[string][]time.Time{}
	if st, e := s.noticeStore(); e == nil {
		for _, p := range st.packs(in.OrgID) {
			if p.Status != "done" && p.Status != "partial" {
				continue
			}
			for _, l := range p.Locations {
				if l.Status == "done" {
					packs[l.LocationID] = append(packs[l.LocationID], p.CreatedAt)
				}
			}
		}
	}
	since := func(loc, date string) bool {
		d, _ := time.Parse("2006-01-02", date)
		for _, t := range packs[loc] {
			if !t.Before(d) {
				return true
			}
		}
		return false
	}
	var out []CalendarItem
	for p := in.From; p <= in.To; p = alertsMonthAdd(p, 1) {
		var title, eff, due, rec string
		switch p[5:] {
		case "04", "10":
			eff, due, rec = p+"-01", p+"-10", "half_yearly"
			title = "Review the displayed minimum wages notice after the revision effective " + eff
		case "01":
			eff, due, rec = p+"-01", p+"-15", "annual"
			title = "Display the national and festival holidays list for " + p[:4]
		default:
			continue
		}
		if !inWindow(due) {
			continue
		}
		for _, l := range locs {
			out = append(out, CalendarItem{ID: "ntc:" + p + ":" + l.ID, Kind: "notice", Title: title, LocationID: l.ID, Period: p, DueDate: due,
				Done: since(l.ID, eff), Recurrence: rec, PenaltyFamily: "notice_not_displayed", Link: "/records/workspace/locations/" + l.ID + "/notice-data",
				Source: "Notices packs", Note: "State notifications set the actual revision and display dates. " + alertsPracticeNote})
		}
	}
	return out
}

func (s *Server) alertsLicences(in alertsCalendarInput, byID map[string]alertsLoc, end string) []CalendarItem {
	profs, err := s.repo.LocationProfiles(in.OrgID)
	if err != nil {
		return nil
	}
	var out []CalendarItem
	add := func(locID, key, label, validTo string) {
		if !validDate(validTo) || validTo > end {
			return
		}
		if _, ok := byID[locID]; !ok {
			return
		}
		out = append(out, CalendarItem{ID: "lic:" + locID + ":" + key + ":" + validTo, Kind: "licence", Title: label + " expires " + validTo, LocationID: locID,
			DueDate: validTo, Recurrence: "once", PenaltyFamily: "licence_lapsed", Link: "/records/workspace/organizations/" + in.OrgID + "/locations/" + locID, Source: "Location registrations",
			Note: "Apply for renewal before the expiry date; renewal periods are set by the rules that apply to the location."})
	}
	for locID, p := range profs {
		for k, v := range p.RegValidTo {
			label := alertsRegistrationLabels[k]
			if label == "" {
				label = "Registration " + k
			}
			add(locID, k, label, v)
		}
		for i, c := range p.Contractors {
			if c.LicenceValidTo != "" {
				add(locID, fmt.Sprintf("clra_licence_%d", i), "CLRA licence of "+truncate(c.Name, 60), c.LicenceValidTo)
			}
		}
		if p.BOCW != nil && p.BOCW.EndDate != "" {
			add(locID, "bocw_project_end", "BOCW project end (close the registration)", p.BOCW.EndDate)
		}
	}
	return out
}

func (s *Server) alertsRequests(in alertsCalendarInput, byID map[string]alertsLoc, inWindow func(string) bool) []CalendarItem {
	rs, err := s.repo.ListInfoRequests(in.OrgID)
	if err != nil {
		return nil
	}
	var out []CalendarItem
	for _, r := range rs {
		if r.Status != "open" && r.Status != "answered" {
			continue
		}
		due := r.DueDate
		if !validDate(due) {
			due = r.CreatedAt.AddDate(0, 0, 7).Format("2006-01-02")
		}
		if !inWindow(due) && due >= in.Today {
			continue
		}
		who, title := r.AssigneeID, "Missing information requested: "+truncate(r.Title, 120)
		if r.Status == "answered" {
			who, title = r.CreatedBy, "Review the answers to: "+truncate(r.Title, 120)
		}
		it := CalendarItem{ID: "req:" + r.ID, Kind: "missing_data", Title: title, DueDate: due, State: r.Status, Recurrence: "once",
			Link: "/records/workspace/runs/" + r.BundleID + "/requests?request=" + r.ID, Source: "Missing-information requests",
			Assignees: []string{who}, LocationIDs: r.LocationIDs}
		if r.BundleID == "" { // workstream T: a request from the readiness ledger belongs to a dataset, not a bundle
			it.Link = "/records/workspace/data?dataset=" + r.DatasetID
		}
		if len(r.LocationIDs) == 1 {
			it.LocationID = r.LocationIDs[0]
		}
		out = append(out, it)
	}
	return out
}

func (s *Server) alertsTasks(in alertsCalendarInput, byID map[string]alertsLoc, inWindow func(string) bool) []CalendarItem {
	ts, err := s.repo.ListWorkTasks(in.OrgID)
	if err != nil {
		return nil
	}
	var out []CalendarItem
	for _, t := range ts {
		if t.Status == "done" || !validDate(t.DueDate) || (!inWindow(t.DueDate) && t.DueDate >= in.Today) {
			continue
		}
		out = append(out, CalendarItem{ID: "task:" + t.ID, Kind: "task", Title: truncate(t.Title, 140), LocationID: t.LocationID, Period: t.Period,
			DueDate: t.DueDate, State: t.Status, Recurrence: "once", Link: "/records/workspace/tasks/" + t.ID, Source: "Tasks (SLA and in-app chasers by Tasks)",
			Assignees: []string{t.OwnerID}})
	}
	return out
}

// alertsVisible applies the caller's location scope and the entity,
// location and kind filters.
func alertsVisible(a *authCtx, it CalendarItem, entity, loc, kind string) bool {
	if kind != "" && it.Kind != kind {
		return false
	}
	if loc != "" && it.LocationID != loc && !contains(it.LocationIDs, loc) {
		return false
	}
	if entity != "" && it.EntityID != entity {
		return false
	}
	if a == nil || !a.scoped() {
		return true
	}
	if it.LocationID != "" {
		return a.inScope(it.LocationID)
	}
	for _, l := range it.LocationIDs {
		if a.inScope(l) {
			return true
		}
	}
	return contains(it.Assignees, a.User.ID)
}

// alertsToday is today's date in the org's reminder time zone.
func alertsToday(now time.Time, set ReminderSettings) (time.Time, string) {
	loc, err := time.LoadLocation(set.Timezone)
	if err != nil {
		loc = alertsIST
	}
	l := now.In(loc)
	return l, l.Format("2006-01-02")
}

// alertsIST is used when the tz database is unavailable.
var alertsIST = time.FixedZone("IST", 5*3600+1800)

// GET /alerts/calendar?from=YYYY-MM&to=YYYY-MM&location_id=&entity_id=&kind=&view=month|year
func (s *Server) handleAlertsCalendar(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	set, e := s.alertsSettingsFor(a.Org.ID)
	if e != nil {
		return e
	}
	local, today := alertsToday(s.now(), set)
	q := r.URL.Query()
	from, to := q.Get("from"), q.Get("to")
	if from == "" {
		from = local.Format("2006-01")
	}
	if to == "" {
		to = from
		if q.Get("view") == "year" {
			to = alertsMonthAdd(from, 11)
		}
	}
	if !periodParam.MatchString(from) || !periodParam.MatchString(to) || to < from || monthsBetween(from, to) > 12 {
		return errf(http.StatusBadRequest, "bad_range", "from and to must be YYYY-MM, from ≤ to, at most 13 months")
	}
	kind := q.Get("kind")
	if kind != "" && alertsKindLabels[kind] == "" {
		return errf(http.StatusBadRequest, "invalid_kind", "unknown calendar kind")
	}
	items, notes := s.buildCalendar(alertsCalendarInput{OrgID: a.Org.ID, From: from, To: to, Today: today, Settings: set})
	vis := []CalendarItem{}
	counts := map[string]int{}
	for _, it := range items {
		if !alertsVisible(a, it, q.Get("entity_id"), q.Get("location_id"), kind) {
			continue
		}
		vis = append(vis, it)
		counts[it.Status]++
	}
	writeJSON(w, http.StatusOK, map[string]any{"from": from, "to": to, "today": today, "items": vis, "counts": counts, "notes": notes,
		"kinds": alertsKindLabels, "timezone": set.Timezone,
		"disclaimer": "Due dates of returns come from the sourced returns calendar. Register, payroll-upload and notice-review dates are practice defaults you can change. Possible exposure lines are reference material — verify with your adviser."})
	return nil
}
