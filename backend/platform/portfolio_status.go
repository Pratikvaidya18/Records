package platform

// Portfolio status (records-product-gaps): one row per client, site and
// wage month across every client the caller may see, so a consultant can
// tell what is overdue or missing without opening each client.
//
// GET /portfolio/status reads the org's entities, datasets, bundles,
// requests, chases and the compliance calendar once and cuts them per row;
// it does not run checks or renderers. Rows follow the caller's role
// (entityAllowed, visibleLocs), as /clients does; the work context does not
// hide clients here.

import (
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"
)

type portfolioStatusRow struct {
	ClientID        string     `json:"client_id"`
	ClientName      string     `json:"client_name"`
	ClientCode      string     `json:"client_code,omitempty"`
	LocationID      string     `json:"location_id"`
	LocationName    string     `json:"location_name"`
	State           string     `json:"state,omitempty"`
	Period          string     `json:"period"`
	Stage           string     `json:"stage"` // awaiting_data | data_received | generating | missing_info | regenerate | complete
	StageLabel      string     `json:"stage_label"`
	Employees       int        `json:"employees"`
	DatasetID       string     `json:"dataset_id,omitempty"`
	BundleID        string     `json:"bundle_id,omitempty"`
	BundleStatus    string     `json:"bundle_status,omitempty"`
	MissingCount    int        `json:"missing_count"`
	OpenRequests    int        `json:"open_requests"`
	OverdueCount    int        `json:"overdue_count"`
	Overdue         []string   `json:"overdue"` // what is overdue, in words
	OpenReturns     int        `json:"open_returns"`
	LastChasedAt    *time.Time `json:"last_chased_at,omitempty"`
	ChaseCount      int        `json:"chase_count"`
	NextDue         string     `json:"next_due,omitempty"`
	NextDueWhat     string     `json:"next_due_what,omitempty"`
	DataNewer       bool       `json:"data_newer"`
	NextStep        string     `json:"next_step"`
	Link            string     `json:"link"`
	PreparerName    string     `json:"preparer_name,omitempty"`
	EngagementState string     `json:"engagement_status,omitempty"`
	// NoUpload: nothing was uploaded for this site and month. GapMonth: and
	// a later month of the site has data, so the gap is easy to miss.
	NoUpload bool `json:"no_upload"`
	GapMonth bool `json:"gap_month"`
}

var portfolioStageLabels = map[string]string{
	"awaiting_data": "Awaiting data",
	"data_received": "Data received",
	"generating":    "Generating",
	"missing_info":  "Missing information",
	"regenerate":    "Generate again",
	"complete":      "Registers ready",
}

func (s *Server) registerPortfolioStatusRoutes() {
	s.router.addCap("GET", "/portfolio/status", "client.read", s.handlePortfolioStatus)
}

// portfolioPeriods: ?period=YYYY-MM, or ?from&to (at most 12 months), or the
// last three closed wage months.
func (s *Server) portfolioPeriods(r *http.Request) ([]string, *apiError) {
	q := r.URL.Query()
	if p := q.Get("period"); p != "" {
		if _, err := time.Parse("2006-01", p); err != nil {
			return nil, errf(http.StatusBadRequest, "invalid_request", "period must be YYYY-MM")
		}
		return []string{p}, nil
	}
	now := s.now()
	from, to := now.AddDate(0, -3, 0).Format("2006-01"), now.AddDate(0, -1, 0).Format("2006-01")
	if v := q.Get("from"); v != "" {
		from = v
	}
	if v := q.Get("to"); v != "" {
		to = v
	}
	for _, v := range []string{from, to} {
		if _, err := time.Parse("2006-01", v); err != nil {
			return nil, errf(http.StatusBadRequest, "invalid_request", "from and to must be YYYY-MM")
		}
	}
	ps := periodsBetween(from, to)
	if len(ps) == 0 || len(ps) > 12 {
		return nil, errf(http.StatusBadRequest, "invalid_request", "choose between 1 and 12 months")
	}
	return ps, nil
}

func (s *Server) handlePortfolioStatus(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	if e := s.requireConsultant(a); e != nil {
		return e
	}
	periods, e := s.portfolioPeriods(r)
	if e != nil {
		return e
	}
	f, err := s.loadOrgFacts(a)
	if err != nil {
		return repoErr(err)
	}
	reqs, _ := s.repo.ListInfoRequests(a.Org.ID)
	chases, _ := s.repo.ListChases(a.Org.ID)
	set, _ := s.alertsSettingsFor(a.Org.ID)
	if set.PayrollUploadDay == 0 {
		set.PayrollUploadDay = 5
	}
	if set.RegisterDueDay == 0 {
		set.RegisterDueDay = 10
	}
	members, _, _ := s.memberRefs(a.Org.ID, a.Org.Kind)
	today := s.now().Format("2006-01-02")
	inPeriod := map[string]bool{}
	for _, p := range periods {
		inPeriod[p] = true
	}

	// One pass over each collection, keyed by site and month.
	type cellData struct {
		dsID      string
		dsAt      time.Time
		employees int
	}
	data := map[string]*cellData{}
	for _, d := range f.datasets { // newest first
		seen := map[string]map[string]bool{}
		for _, m := range d.Months {
			if !inPeriod[m.Period] {
				continue
			}
			k := m.LocationID + "|" + m.Period
			if c, ok := data[k]; ok && c.dsID != d.ID {
				continue
			}
			if data[k] == nil {
				data[k] = &cellData{dsID: d.ID, dsAt: d.CreatedAt}
				seen[k] = map[string]bool{}
			}
			if !seen[k][m.EmployeeCode] {
				seen[k][m.EmployeeCode] = true
				data[k].employees++
			}
		}
	}
	type cellBundle struct {
		b       *Bundle
		missing int
	}
	bundles := map[string]*cellBundle{}
	for i := range f.bundles { // newest first
		b := &f.bundles[i]
		if b.Status == "failed" {
			continue
		}
		for _, it := range b.Items {
			if !inPeriod[it.Period] {
				continue
			}
			k := it.LocationID + "|" + it.Period
			if c, ok := bundles[k]; ok && c.b.ID != b.ID {
				continue
			}
			if bundles[k] == nil {
				bundles[k] = &cellBundle{b: b}
			}
			bundles[k].missing += it.MissingCount
		}
	}
	type reqHit struct {
		open, overdue int
		due           string
	}
	reqByCell := map[string]*reqHit{}
	var lastReqChase = map[string]time.Time{}
	for _, rq := range reqs {
		if rq.Status != "open" && rq.Status != "answered" {
			continue
		}
		due := rq.DueDate
		if due == "" {
			due = rq.CreatedAt.AddDate(0, 0, 7).Format("2006-01-02")
		}
		cells := map[string]bool{}
		for _, it := range rq.Items {
			if it.Period != "" {
				cells[it.LocationID+"|"+it.Period] = true
				continue
			}
			for _, p := range periods {
				if c := bundles[it.LocationID+"|"+p]; c != nil && c.b.ID == rq.BundleID {
					cells[it.LocationID+"|"+p] = true
				}
			}
		}
		for k := range cells {
			h := reqByCell[k]
			if h == nil {
				h = &reqHit{}
				reqByCell[k] = h
			}
			h.open++
			if rq.Status == "open" && due < today {
				h.overdue++
			}
			if h.due == "" || due < h.due {
				h.due = due
			}
			for _, ev := range rq.History {
				if ev.Action == "chased" && ev.At.After(lastReqChase[k]) {
					lastReqChase[k] = ev.At
				}
			}
		}
	}
	type chaseHit struct {
		count int
		last  time.Time
		due   string // due date of the latest chase on the cell's current run
	}
	chaseByCell := map[string]*chaseHit{}
	for _, c := range chases { // newest first
		for _, l := range c.LocationIDs {
			for _, p := range c.Periods {
				k := l + "|" + p
				if !inPeriod[p] {
					continue
				}
				h := chaseByCell[k]
				if h == nil {
					h = &chaseHit{last: c.CreatedAt}
					if cb := bundles[k]; cb != nil && cb.b.ID == c.BundleID {
						h.due = c.DueDate
					}
					chaseByCell[k] = h
				}
				h.count++
			}
		}
	}

	q := r.URL.Query()
	fClient, fLoc, fStage := q.Get("client_id"), q.Get("location_id"), q.Get("stage")
	text := strings.ToLower(strings.TrimSpace(q.Get("q")))
	overdueOnly, missingOnly := q.Get("overdue_only") == "1" || q.Get("overdue_only") == "true", q.Get("missing_only") == "1" || q.Get("missing_only") == "true"
	noUploadOnly := q.Get("no_upload") == "1" || q.Get("no_upload") == "true"

	rows := []portfolioStatusRow{}
	clients := []map[string]any{}
	for _, ent := range f.all {
		if ent.Kind != "client" || !s.entityAllowed(a, ent, f.all, f.locs) {
			continue
		}
		clients = append(clients, map[string]any{"id": ent.ID, "name": ent.Name})
		if fClient != "" && ent.ID != fClient {
			continue
		}
		var prepName, engState string
		if eng, err := s.repo.Engagement(a.Org.ID, ent.ID); err == nil {
			if m, ok := members[eng.PreparerID]; ok {
				prepName = m.Name
			}
			engState = viewEngagement(&eng, members, today).Status
		}
		vis := a.visibleLocs(entityLocations(ent, f.all, f.locs))
		for _, l := range entityLocations(ent, f.all, f.locs) {
			if !vis[l.ID] || (fLoc != "" && l.ID != fLoc) {
				continue
			}
			for _, p := range periods {
				k := l.ID + "|" + p
				row := portfolioStatusRow{ClientID: ent.ID, ClientName: ent.Name, ClientCode: ent.Code, LocationID: l.ID, LocationName: l.Name, State: l.State,
					Period: p, Overdue: []string{}, PreparerName: prepName, EngagementState: engState}
				next := func(d, what string) {
					if d != "" && (row.NextDue == "" || d < row.NextDue) {
						row.NextDue, row.NextDueWhat = d, what
					}
				}
				nextMonth := alertsMonthAdd(p, 1)
				uploadDue := alertsDayIn(nextMonth, set.PayrollUploadDay)
				registerDue := alertsDayIn(nextMonth, set.RegisterDueDay)
				cd, cb := data[k], bundles[k]
				if cd != nil {
					row.Employees, row.DatasetID = cd.employees, cd.dsID
				}
				if cb != nil {
					row.BundleID, row.BundleStatus, row.MissingCount = cb.b.ID, cb.b.Status, cb.missing
					row.DataNewer = cd != nil && cd.dsID != cb.b.Request.DatasetID && cd.dsAt.After(cb.b.CreatedAt)
				}
				if h := reqByCell[k]; h != nil {
					row.OpenRequests = h.open
					if h.overdue > 0 {
						row.OverdueCount += h.overdue
						row.Overdue = append(row.Overdue, strconv.Itoa(h.overdue)+" request(s) past due")
					}
					next(h.due, "request due")
				}
				if h := chaseByCell[k]; h != nil {
					at := h.last
					row.LastChasedAt, row.ChaseCount = &at, h.count
				}
				if t, ok := lastReqChase[k]; ok && (row.LastChasedAt == nil || t.After(*row.LastChasedAt)) {
					at := t
					row.LastChasedAt = &at
				}
				if cd == nil {
					row.NoUpload = true
					for _, later := range periods {
						if later > p && data[l.ID+"|"+later] != nil {
							row.GapMonth = true
							break
						}
					}
				}
				switch {
				case cd == nil:
					row.Stage = "awaiting_data"
					next(uploadDue, "payroll and attendance file due")
					if uploadDue < today {
						row.OverdueCount++
						row.Overdue = append(row.Overdue, "payroll file was due "+uploadDue)
					}
				case cb == nil:
					row.Stage = "data_received"
				case cb.b.Status == "queued" || cb.b.Status == "running":
					row.Stage = "generating"
				case row.MissingCount > 0 || row.OpenRequests > 0:
					row.Stage = "missing_info"
					if row.DataNewer && row.OpenRequests == 0 {
						row.Stage = "regenerate"
					}
				case row.DataNewer:
					row.Stage = "regenerate"
				default:
					row.Stage = "complete"
				}
				if row.Stage == "missing_info" {
					if h := chaseByCell[k]; h != nil && h.due != "" {
						next(h.due, "chased items due")
						if h.due < today {
							row.OverdueCount++
							row.Overdue = append(row.Overdue, "chased items were due "+h.due)
						}
					}
				}
				if row.Stage != "complete" && row.Stage != "awaiting_data" {
					next(registerDue, "registers due")
					if registerDue < today {
						row.OverdueCount++
						row.Overdue = append(row.Overdue, "registers were due "+registerDue)
					}
				}
				if f.retOK {
					for _, ret := range f.returns {
						if ret.LocationID != l.ID || ret.Period != p || (ret.Status != "due" && ret.Status != "overdue") {
							continue
						}
						row.OpenReturns++
						next(ret.DueDate, ret.Obligation)
						if ret.Status == "overdue" {
							row.OverdueCount++
							row.Overdue = append(row.Overdue, ret.Obligation+" was due "+ret.DueDate)
						}
					}
				}
				row.StageLabel = portfolioStageLabels[row.Stage]
				row.NextStep, row.Link = portfolioNextStep(row)
				if fStage != "" && row.Stage != fStage {
					continue
				}
				if overdueOnly && row.OverdueCount == 0 {
					continue
				}
				if noUploadOnly && !row.NoUpload {
					continue
				}
				if missingOnly && row.MissingCount == 0 && row.OpenRequests == 0 && row.Stage != "awaiting_data" {
					continue
				}
				if text != "" && !strings.Contains(strings.ToLower(ent.Name+" "+ent.Code+" "+l.Name+" "+l.State), text) {
					continue
				}
				rows = append(rows, row)
			}
		}
	}

	sortPortfolioRows(rows, q.Get("sort"), q.Get("order"))
	tot := map[string]int{"rows": len(rows)}
	seenClient := map[string]bool{}
	for _, x := range rows {
		tot[x.Stage]++
		tot["missing"] += x.MissingCount
		tot["overdue"] += x.OverdueCount
		if x.OverdueCount > 0 {
			tot["rows_overdue"]++
		}
		if x.NoUpload {
			tot["no_upload"]++
		}
		if x.GapMonth {
			tot["gap_months"]++
		}
		if !seenClient[x.ClientID] {
			seenClient[x.ClientID] = true
			tot["clients"]++
		}
	}
	limit, offset := 200, 0
	if v, err := strconv.Atoi(q.Get("limit")); err == nil && v > 0 {
		limit = min(v, 1000)
	}
	if v, err := strconv.Atoi(q.Get("offset")); err == nil && v > 0 {
		offset = v
	}
	total := len(rows)
	if offset > total {
		offset = total
	}
	end := min(offset+limit, total)
	page := rows[offset:end]
	nextOffset := 0
	if end < total {
		nextOffset = end
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": page, "total": total, "offset": offset, "next_offset": nextOffset, "totals": tot,
		"periods": periods, "clients": clients, "stages": portfolioStageLabels, "today": today,
		"note": "Rows cover only the clients and sites your role can see. Expected dates use the reminder settings: payroll file by day " +
			strconv.Itoa(set.PayrollUploadDay) + " and registers by day " + strconv.Itoa(set.RegisterDueDay) + " of the next month."})
	return nil
}

func portfolioNextStep(r portfolioStatusRow) (string, string) {
	run := "/records/workspace/runs/" + r.BundleID
	switch r.Stage {
	case "awaiting_data":
		return "Ask the client for the payroll and attendance file", "/records/workspace/runs/new/sources"
	case "data_received":
		return "Generate the registers", "/records/workspace/runs/new/sources"
	case "generating":
		return "Wait for the run to finish", run + "/processing"
	case "missing_info":
		return "Chase the missing items (" + strconv.Itoa(r.MissingCount) + " blank)", run + "/requests"
	case "regenerate":
		return "Newer data arrived: generate the registers again", run + "/requests"
	}
	return "Check and send the registers", run + "/delivery"
}

func sortPortfolioRows(rows []portfolioStatusRow, by, order string) {
	desc := order == "desc"
	less := func(i, j int) (bool, bool) { // (less, decided)
		a, b := rows[i], rows[j]
		switch by {
		case "overdue":
			if a.OverdueCount != b.OverdueCount {
				return a.OverdueCount < b.OverdueCount, true
			}
		case "missing":
			if a.MissingCount != b.MissingCount {
				return a.MissingCount < b.MissingCount, true
			}
		case "client":
			if a.ClientName != b.ClientName {
				return a.ClientName < b.ClientName, true
			}
		case "period":
			if a.Period != b.Period {
				return a.Period < b.Period, true
			}
		case "stage":
			if a.Stage != b.Stage {
				return a.Stage < b.Stage, true
			}
		case "last_chased":
			at, bt := time.Time{}, time.Time{}
			if a.LastChasedAt != nil {
				at = *a.LastChasedAt
			}
			if b.LastChasedAt != nil {
				bt = *b.LastChasedAt
			}
			if !at.Equal(bt) {
				return at.Before(bt), true
			}
		default: // next_due: undated rows last
			if a.NextDue != b.NextDue {
				return a.NextDue < b.NextDue, true
			}
		}
		return false, false
	}
	sort.SliceStable(rows, func(i, j int) bool {
		if (by == "" || by == "next_due") && (rows[i].NextDue == "") != (rows[j].NextDue == "") {
			return rows[j].NextDue == "" // undated rows last, either order
		}
		if l, ok := less(i, j); ok {
			return l != desc
		}
		a, b := rows[i], rows[j]
		if a.ClientName != b.ClientName {
			return a.ClientName < b.ClientName
		}
		if a.LocationName != b.LocationName {
			return a.LocationName < b.LocationName
		}
		return a.Period > b.Period
	})
}
