// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

// Consultant desk: the wage month that has data, what is overdue per client
// and location, and an outbox of chasers. Email and WhatsApp are not
// connected. A queued chaser is stored and shown as queued. It is never
// marked delivered.

import (
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"

	"interim-registers/workforce"
)

// deliveryQueued is the only delivery state a chaser can be in.
const deliveryQueued = "Queued (delivery provider not connected)"

// ConsultantChaser is one queued note or one snooze. Status is queued or
// snoozed. Delivery is set only for queued notes, and only to deliveryQueued.
type ConsultantChaser struct {
	ID            string    `json:"id"`
	OrgID         string    `json:"org_id"`
	EntityID      string    `json:"entity_id"`
	LocationID    string    `json:"location_id,omitempty"`
	Period        string    `json:"period"`
	Kind          string    `json:"kind"`
	Channel       string    `json:"channel,omitempty"`
	ToName        string    `json:"to_name,omitempty"`
	ToEmail       string    `json:"to_email,omitempty"`
	ToPhone       string    `json:"to_phone,omitempty"`
	Subject       string    `json:"subject,omitempty"`
	Body          string    `json:"body,omitempty"`
	Status        string    `json:"status"`
	Delivery      string    `json:"delivery,omitempty"`
	SnoozeUntil   string    `json:"snooze_until,omitempty"`
	CreatedAt     time.Time `json:"created_at"`
	CreatedBy     string    `json:"created_by,omitempty"`
	CreatedByName string    `json:"created_by_name,omitempty"`
}

func (s *Server) registerConsultantDeskRoutes() {
	rt := s.router
	rt.addCap("GET", "/clients/desk", "client.read", s.handleConsultantDesk)
	rt.addCap("GET", "/clients/chasers", "client.read", s.handleListChasers)
	rt.addCap("POST", "/clients/chasers", "client.handoff", s.handleQueueChaser)
	rt.addCap("POST", "/clients/chasers/snooze", "client.handoff", s.handleSnoozeChaser)
}

func (f *FileStore) ListConsultantChasers(orgID string) ([]ConsultantChaser, error) {
	f.mu.RLock()
	defer f.mu.RUnlock()
	out := []ConsultantChaser{}
	for _, c := range f.st.Org2.Chasers {
		if c.OrgID == orgID {
			out = append(out, c)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if !out[i].CreatedAt.Equal(out[j].CreatedAt) {
			return out[i].CreatedAt.After(out[j].CreatedAt)
		}
		return out[i].ID > out[j].ID
	})
	return out, nil
}

func (f *FileStore) PutConsultantChaser(c ConsultantChaser) error {
	return f.mutate(func(st *fileState) (func(), error) {
		o := &st.Org2
		if o.Chasers == nil {
			o.Chasers = map[string]ConsultantChaser{}
		}
		if old, ok := o.Chasers[c.ID]; ok && old.OrgID != c.OrgID {
			return nil, ErrNotFound
		}
		u := restoreKey(o.Chasers, c.ID)
		o.Chasers[c.ID] = c
		return u, nil
	})
}

var chaserKinds = []string{"missing_upload", "pending_approval", "unresolved_anomalies"}

func chaserKey(entity, loc, kind, period string) string {
	return entity + "|" + loc + "|" + kind + "|" + period
}

// overdueDays is the number of days after the wage month ended.
func overdueDays(period string, today time.Time) int {
	t, err := time.Parse("2006-01", period)
	if err != nil {
		return 0
	}
	end := t.AddDate(0, 1, -1)
	end = time.Date(end.Year(), end.Month(), end.Day(), 0, 0, 0, 0, time.UTC)
	now := time.Date(today.Year(), today.Month(), today.Day(), 0, 0, 0, 0, time.UTC)
	if !now.After(end) {
		return 0
	}
	return int(now.Sub(end).Hours() / 24)
}

func fullPeriod(period string) string {
	t, err := time.Parse("2006-01", period)
	if err != nil {
		return period
	}
	return t.Format("January 2006")
}

func digitsOnly(s string) string {
	var b strings.Builder
	for _, r := range s {
		if r >= '0' && r <= '9' {
			b.WriteRune(r)
		}
	}
	return b.String()
}

type deskOpenItem struct {
	ClientID     string `json:"client_id"`
	ClientName   string `json:"client_name"`
	LocationID   string `json:"location_id"`
	LocationName string `json:"location_name"`
	Period       string `json:"period"`
	Days         int    `json:"days"`
	Kind         string `json:"kind"`
	Summary      string `json:"summary"`
}

type deskClientView struct {
	ID           string `json:"id"`
	LatestPeriod string `json:"latest_period,omitempty"`
	ReviewState  string `json:"review_state,omitempty"`
	LastActivity string `json:"last_activity,omitempty"`
}

func payrollByLocation(datasets []workforce.Dataset) (has map[string]map[string]bool, latest map[string]string) {
	has = map[string]map[string]bool{}
	latest = map[string]string{}
	for _, d := range datasets {
		for _, m := range d.Months {
			if m.LocationID == "" || !validPeriod(m.Period) {
				continue
			}
			if has[m.LocationID] == nil {
				has[m.LocationID] = map[string]bool{}
			}
			has[m.LocationID][m.Period] = true
			if m.Period > latest[m.LocationID] {
				latest[m.LocationID] = m.Period
			}
		}
	}
	return has, latest
}

func bundleForPeriod(bundles []Bundle, in map[string]bool, period string) *Bundle {
	for i := range bundles {
		b := &bundles[i]
		if !entityBundleWithin(*b, in) || b.Request.PeriodFrom == "" || period < b.Request.PeriodFrom || period > b.Request.PeriodTo {
			continue
		}
		return b
	}
	return nil
}

func deskReviewState(list []Approval, b *Bundle) string {
	if b == nil || (b.Status != "done" && b.Status != "partial") {
		return ""
	}
	hash := bundleManifestHash(*b)
	var current *Approval
	for i := range list {
		ap := &list[i]
		if ap.SubjectType != "bundle" || ap.SubjectID != b.ID || ap.Status == "withdrawn" {
			continue
		}
		if hash != "" && ap.VersionHash != hash {
			continue
		}
		if current == nil || ap.RequestedAt.After(current.RequestedAt) {
			current = ap
		}
	}
	if current == nil {
		return "preview"
	}
	switch current.Status {
	case "pending":
		return "submitted"
	case "approved":
		return "approved"
	case "rejected", "changes_requested":
		return current.Status
	default:
		return "preview"
	}
}

func locsNamed(all []workforce.Location, ids []string) []workforce.Location {
	if len(ids) == 0 {
		return all
	}
	want := map[string]bool{}
	for _, id := range ids {
		want[id] = true
	}
	out := []workforce.Location{}
	for _, l := range all {
		if want[l.ID] {
			out = append(out, l)
		}
	}
	if len(out) == 0 {
		return all
	}
	return out
}

func (s *Server) handleConsultantDesk(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	if e := s.requireConsultant(a); e != nil {
		return e
	}
	period := strings.TrimSpace(r.URL.Query().Get("period"))
	if period != "" && !validPeriod(period) {
		return errf(http.StatusBadRequest, "invalid_period", "period must be YYYY-MM")
	}
	f, err := s.loadOrgFacts(a)
	if err != nil {
		return repoErr(err)
	}
	runs, _ := s.repo.ListValidationRuns(a.Org.ID)
	approvals, _ := s.repo.ListApprovals(a.Org.ID)
	stored, err := s.repo.ListConsultantChasers(a.Org.ID)
	if err != nil {
		return repoErr(err)
	}
	has, latestLoc := payrollByLocation(f.datasets)
	today := s.now()
	todayDate := today.Format("2006-01-02")
	snoozed := map[string]ConsultantChaser{}
	for _, c := range stored {
		if c.Status != "snoozed" || c.SnoozeUntil < todayDate {
			continue
		}
		k := chaserKey(c.EntityID, c.LocationID, c.Kind, c.Period)
		if old, ok := snoozed[k]; !ok || c.SnoozeUntil > old.SnoozeUntil {
			snoozed[k] = c
		}
	}
	clients := []deskClientView{}
	open := []deskOpenItem{}
	suggested := ""
	names := map[string]string{}
	for _, e := range f.all {
		if e.Kind != "client" || !s.entityAllowed(a, e, f.all, f.locs) {
			continue
		}
		names[e.ID] = e.Name
		inLocs := []workforce.Location{}
		in := map[string]bool{}
		for _, l := range entityLocations(e, f.all, f.locs) {
			if !a.Role.Scoped || contains(a.roleLocs, l.ID) {
				inLocs = append(inLocs, l)
				in[l.ID] = true
			}
		}
		latest := ""
		for _, l := range inLocs {
			if latestLoc[l.ID] > latest {
				latest = latestLoc[l.ID]
			}
		}
		if latest > suggested {
			suggested = latest
		}
		ps := periodStatusFor(e, in, f, period, runs, nil)
		b := bundleForPeriod(f.bundles, in, period)
		review := ""
		if period != "" {
			review = deskReviewState(approvals, b)
		}
		var last time.Time
		if eng, err := s.repo.Engagement(a.Org.ID, e.ID); err == nil && eng.UpdatedAt.After(last) {
			last = eng.UpdatedAt
		}
		if b != nil && b.CreatedAt.After(last) {
			last = b.CreatedAt
		}
		view := deskClientView{ID: e.ID, LatestPeriod: latest, ReviewState: review}
		if !last.IsZero() {
			view.LastActivity = last.UTC().Format(time.RFC3339)
		}
		clients = append(clients, view)
		if period == "" {
			continue
		}
		days := overdueDays(period, today)
		var run *ValidationRun
		if ps != nil && ps.Validation != nil && ps.Validation.Blocking > 0 && !ps.Validation.Reviewed {
			for i := range runs {
				v := &runs[i]
				if v.ID == ps.Validation.RunID {
					run = v
					break
				}
			}
		}
		for _, l := range inLocs {
			uploaded := has[l.ID][period]
			if !uploaded && days > 0 {
				open = append(open, deskOpenItem{ClientID: e.ID, ClientName: e.Name, LocationID: l.ID, LocationName: l.Name, Period: period, Days: days, Kind: "missing_upload",
					Summary: "Payroll for " + fullPeriod(period) + " has not been uploaded for " + l.Name + "."})
			}
			if run != nil && uploaded && (len(run.LocationIDs) == 0 || contains(run.LocationIDs, l.ID)) {
				n := 0
				if ps != nil && ps.Validation != nil {
					n = ps.Validation.Blocking
				}
				open = append(open, deskOpenItem{ClientID: e.ID, ClientName: e.Name, LocationID: l.ID, LocationName: l.Name, Period: period, Days: days, Kind: "unresolved_anomalies",
					Summary: blockingSummary(n, period, l.Name)})
			}
		}
		if review == "preview" || review == "submitted" || review == "changes_requested" || review == "rejected" {
			covered := locsNamed(inLocs, nil)
			if b != nil {
				ids := append([]string{}, b.Request.LocationIDs...)
				for _, it := range b.Items {
					if it.LocationID != "" {
						ids = append(ids, it.LocationID)
					}
				}
				covered = locsNamed(inLocs, ids)
			}
			word := "The registers for " + fullPeriod(period) + " are waiting for approval."
			if review == "submitted" {
				word = "The registers for " + fullPeriod(period) + " were sent for approval and the decision is still open."
			}
			for _, l := range covered {
				open = append(open, deskOpenItem{ClientID: e.ID, ClientName: e.Name, LocationID: l.ID, LocationName: l.Name, Period: period, Days: days, Kind: "pending_approval", Summary: word})
			}
		}
	}
	filtered := []deskOpenItem{}
	for _, it := range open {
		if _, hide := snoozed[chaserKey(it.ClientID, it.LocationID, it.Kind, it.Period)]; hide {
			continue
		}
		filtered = append(filtered, it)
	}
	sort.Slice(filtered, func(i, j int) bool {
		if filtered[i].Days != filtered[j].Days {
			return filtered[i].Days > filtered[j].Days
		}
		if filtered[i].ClientName != filtered[j].ClientName {
			return filtered[i].ClientName < filtered[j].ClientName
		}
		return filtered[i].LocationName < filtered[j].LocationName
	})
	sort.Slice(clients, func(i, j int) bool { return clients[i].ID < clients[j].ID })
	writeJSON(w, http.StatusOK, map[string]any{
		"period": period, "suggested_period": suggested, "clients": clients,
		"open": filtered, "history": chaserHistory(stored, names), "snoozed": chaserSnoozes(snoozed, names),
		"delivery_note": deliveryQueued,
		"note":          "Chasers are queued for a client contact. Email and WhatsApp are not connected, so nothing is delivered.",
	})
	return nil
}

func blockingSummary(n int, period, place string) string {
	month := fullPeriod(period)
	if n == 1 {
		return "1 check failed for " + month + " at " + place + " and has not been reviewed."
	}
	return strconv.Itoa(n) + " checks failed for " + month + " at " + place + " and have not been reviewed."
}

func chaserHistory(stored []ConsultantChaser, names map[string]string) []map[string]any {
	out := []map[string]any{}
	for _, c := range stored {
		if c.Status != "queued" {
			continue
		}
		if _, ok := names[c.EntityID]; !ok && len(names) > 0 {
			continue
		}
		out = append(out, map[string]any{
			"id": c.ID, "client_id": c.EntityID, "client_name": names[c.EntityID],
			"location_id": c.LocationID, "period": c.Period, "kind": c.Kind, "channel": c.Channel,
			"to_name": c.ToName, "to_email": c.ToEmail, "to_phone": c.ToPhone,
			"subject": c.Subject, "created_at": c.CreatedAt, "created_by_name": c.CreatedByName,
			"status": "queued", "delivery": deliveryQueued,
		})
		if len(out) >= 100 {
			break
		}
	}
	return out
}

func chaserSnoozes(snoozed map[string]ConsultantChaser, names map[string]string) []map[string]any {
	out := []map[string]any{}
	for _, c := range snoozed {
		out = append(out, map[string]any{
			"id": c.ID, "client_id": c.EntityID, "client_name": names[c.EntityID],
			"location_id": c.LocationID, "kind": c.Kind, "period": c.Period, "snooze_until": c.SnoozeUntil,
		})
	}
	sort.Slice(out, func(i, j int) bool { return out[i]["id"].(string) < out[j]["id"].(string) })
	return out
}

func (s *Server) handleListChasers(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	if e := s.requireConsultant(a); e != nil {
		return e
	}
	stored, err := s.repo.ListConsultantChasers(a.Org.ID)
	if err != nil {
		return repoErr(err)
	}
	f, err := s.loadOrgFacts(a)
	if err != nil {
		return repoErr(err)
	}
	names := map[string]string{}
	for _, e := range f.all {
		if e.Kind == "client" && s.entityAllowed(a, e, f.all, f.locs) {
			names[e.ID] = e.Name
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": chaserHistory(stored, names), "delivery_note": deliveryQueued})
	return nil
}

func (s *Server) visibleClient(a *authCtx, id string) (Entity, *Engagement, *apiError) {
	ent, _, ae := s.clientFromPath(a, id)
	if ae != nil {
		return Entity{}, nil, ae
	}
	var eng *Engagement
	if got, err := s.repo.Engagement(a.Org.ID, ent.ID); err == nil {
		eng = &got
	}
	return ent, eng, nil
}

func matchContact(eng *Engagement, channel, email, phone string) (ClientContact, bool) {
	if eng == nil {
		return ClientContact{}, false
	}
	for _, c := range eng.Contacts {
		if channel == "email" && email != "" && strings.EqualFold(c.Email, email) {
			return c, true
		}
		if channel == "whatsapp" {
			want, got := digitsOnly(phone), digitsOnly(c.Phone)
			if len(want) >= 8 && want == got {
				return c, true
			}
		}
	}
	return ClientContact{}, false
}

func (s *Server) handleQueueChaser(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	if e := s.requireConsultant(a); e != nil {
		return e
	}
	var in struct {
		ClientID   string `json:"client_id"`
		LocationID string `json:"location_id"`
		Kind       string `json:"kind"`
		Period     string `json:"period"`
		Channel    string `json:"channel"`
		ToEmail    string `json:"to_email"`
		ToPhone    string `json:"to_phone"`
		Subject    string `json:"subject"`
		Body       string `json:"body"`
	}
	if e := decodeJSON(r, &in); e != nil {
		return e
	}
	var errs []string
	if !contains(chaserKinds, in.Kind) {
		errs = append(errs, "kind must be missing_upload, pending_approval or unresolved_anomalies")
	}
	if !validPeriod(in.Period) {
		errs = append(errs, "period must be YYYY-MM")
	}
	if in.Channel != "email" && in.Channel != "whatsapp" {
		errs = append(errs, "channel must be email or whatsapp")
	}
	subject, okS := cleanText(in.Subject, 200)
	body, okB := cleanNote(in.Body, 2000)
	if !okS || subject == "" {
		errs = append(errs, "subject is required (max 200 characters)")
	}
	if !okB || strings.TrimSpace(body) == "" {
		errs = append(errs, "body is required (max 2000 characters)")
	}
	if in.LocationID != "" && !validID(in.LocationID) {
		errs = append(errs, "location_id is not a location id")
	}
	ent, eng, ae := s.visibleClient(a, in.ClientID)
	if ae != nil {
		return ae
	}
	email := ""
	if in.Channel == "email" {
		var ok bool
		email, ok = normaliseEmail(strings.TrimSpace(in.ToEmail))
		if !ok {
			errs = append(errs, "to_email is not a valid email")
		}
	}
	contact, matched := matchContact(eng, in.Channel, email, in.ToPhone)
	if !matched {
		errs = append(errs, "Chasers go to a client contact on this engagement, not to a staff login. Add the contact on the engagement first.")
	}
	if len(errs) > 0 {
		return validationErr(errs)
	}
	rec := ConsultantChaser{
		ID: newID("chs_"), OrgID: a.Org.ID, EntityID: ent.ID, LocationID: in.LocationID, Period: in.Period, Kind: in.Kind,
		Channel: in.Channel, ToName: contact.Name, ToEmail: contact.Email, ToPhone: contact.Phone,
		Subject: subject, Body: body, Status: "queued", Delivery: deliveryQueued,
		CreatedAt: s.now(), CreatedBy: a.User.ID, CreatedByName: a.User.Name,
	}
	if in.Channel == "email" {
		rec.ToPhone = ""
	} else {
		rec.ToEmail = ""
	}
	if err := s.repo.PutConsultantChaser(rec); err != nil {
		return repoErr(err)
	}
	writeJSON(w, http.StatusCreated, map[string]any{
		"id": rec.ID, "client_id": rec.EntityID, "client_name": ent.Name, "status": "queued", "delivery": deliveryQueued,
		"channel": rec.Channel, "to_name": rec.ToName, "to_email": rec.ToEmail, "to_phone": rec.ToPhone,
		"subject": rec.Subject, "created_at": rec.CreatedAt, "created_by_name": rec.CreatedByName,
	})
	return nil
}

func (s *Server) handleSnoozeChaser(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	if e := s.requireConsultant(a); e != nil {
		return e
	}
	var in struct {
		ClientID   string `json:"client_id"`
		LocationID string `json:"location_id"`
		Kind       string `json:"kind"`
		Period     string `json:"period"`
		Until      string `json:"until"`
	}
	if e := decodeJSON(r, &in); e != nil {
		return e
	}
	var errs []string
	if !contains(chaserKinds, in.Kind) {
		errs = append(errs, "kind must be missing_upload, pending_approval or unresolved_anomalies")
	}
	if !validPeriod(in.Period) {
		errs = append(errs, "period must be YYYY-MM")
	}
	if !validDate(in.Until) {
		errs = append(errs, "until must be YYYY-MM-DD")
	} else if in.Until < s.now().Format("2006-01-02") {
		errs = append(errs, "until must not be before today")
	}
	if in.LocationID != "" && !validID(in.LocationID) {
		errs = append(errs, "location_id is not a location id")
	}
	ent, _, ae := s.visibleClient(a, in.ClientID)
	if ae != nil {
		return ae
	}
	if len(errs) > 0 {
		return validationErr(errs)
	}
	rec := ConsultantChaser{
		ID: newID("chs_"), OrgID: a.Org.ID, EntityID: ent.ID, LocationID: in.LocationID, Period: in.Period, Kind: in.Kind,
		Status: "snoozed", SnoozeUntil: in.Until, CreatedAt: s.now(), CreatedBy: a.User.ID, CreatedByName: a.User.Name,
	}
	if err := s.repo.PutConsultantChaser(rec); err != nil {
		return repoErr(err)
	}
	writeJSON(w, http.StatusCreated, map[string]any{"id": rec.ID, "status": "snoozed", "snooze_until": rec.SnoozeUntil, "client_id": ent.ID})
	return nil
}
