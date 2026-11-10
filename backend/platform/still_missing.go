package platform

// Still missing and chases (records-product-gaps).
//
// After the checks and the advisory, a bundle can still lack facts the
// client has to send: fields per employee (emp./month./earn./deduct.),
// input-template sheets (attendance, leave, events, accidents, maternity,
// bonus), whole months with no payroll rows, and statutory checks that stop
// a register. GET /bundles/{id}/still-missing lists them with an owner, a
// due date and a status that is worked out again on every read against the
// newest version of the data. An item turns "received" when the value
// arrives, by an accepted in-app request (a dataset version whose parent is
// the bundle's) or by a new upload that covers the bundle's sites.
//
// POST /bundles/{id}/chases records a follow-up with a timestamp and adds a
// "chased" event to any open request it covers. It returns a ready-to-send
// message the user copies or downloads. Nothing is emailed by Records.

import (
	"fmt"
	"net/http"
	"os"
	"sort"
	"strings"
	"time"

	"interim-registers/workforce"
)

// Chase is one recorded follow-up of missing items with the client.
type Chase struct {
	ID          string    `json:"id"`
	OrgID       string    `json:"org_id"`
	BundleID    string    `json:"bundle_id"`
	EntityID    string    `json:"entity_id,omitempty"`
	LocationIDs []string  `json:"location_ids"`
	Periods     []string  `json:"periods"`
	ItemKeys    []string  `json:"item_keys"`
	RequestIDs  []string  `json:"request_ids,omitempty"`
	ToName      string    `json:"to_name"`
	ToEmail     string    `json:"to_email,omitempty"`
	DueDate     string    `json:"due_date,omitempty"`
	Note        string    `json:"note,omitempty"`
	Subject     string    `json:"subject"`
	Body        string    `json:"body"`
	Outstanding int       `json:"outstanding"` // values still outstanding when chased
	CreatedBy   string    `json:"created_by"`
	CreatedAt   time.Time `json:"created_at"`
	// Delivery (chase_delivery.go): queued_in_outbox | sent | failed | copy_only.
	Delivery      string `json:"delivery,omitempty"`
	DeliveryLabel string `json:"delivery_label,omitempty"`
	OutboxID      string `json:"outbox_id,omitempty"`
	DeliveryError string `json:"delivery_error,omitempty"`
	// Repeat chasers: a chase with RepeatEveryDays > 0 is the root of a
	// series; the job adds automatic chases with ParentID set to it.
	RepeatEveryDays int        `json:"repeat_every_days,omitempty"`
	RepeatStopped   bool       `json:"repeat_stopped,omitempty"`
	StopReason      string     `json:"stop_reason,omitempty"`
	StoppedAt       *time.Time `json:"stopped_at,omitempty"`
	ParentID        string     `json:"parent_id,omitempty"`
	Auto            bool       `json:"auto,omitempty"`
	Stage           string     `json:"stage,omitempty"` // first | repeat | escalated
	Sequence        int        `json:"sequence,omitempty"`
	LinkID          string     `json:"link_id,omitempty"` // a client request link included in the message
}

// missingItem is one row of the still-missing panel.
type missingItem struct {
	Key           string     `json:"key"`
	Kind          string     `json:"kind"` // field | sheet | month | check
	Label         string     `json:"label"`
	Detail        string     `json:"detail,omitempty"`
	FixHint       string     `json:"fix_hint,omitempty"`
	Field         string     `json:"field,omitempty"`
	Outstanding   int        `json:"outstanding"`
	Received      int        `json:"received"`
	Employees     []string   `json:"employees"` // outstanding employee codes (first 20)
	LocationIDs   []string   `json:"location_ids"`
	Periods       []string   `json:"periods"`
	Status        string     `json:"status"` // missing | requested | chased | answered | received
	OwnerID       string     `json:"owner_id,omitempty"`
	OwnerName     string     `json:"owner_name,omitempty"`
	OwnerKind     string     `json:"owner_kind,omitempty"` // member | client_contact
	DueDate       string     `json:"due_date,omitempty"`
	Overdue       bool       `json:"overdue"`
	RequestID     string     `json:"request_id,omitempty"`
	RequestStatus string     `json:"request_status,omitempty"`
	LastChasedAt  *time.Time `json:"last_chased_at,omitempty"`
	ChaseCount    int        `json:"chase_count"`
	Requestable   bool       `json:"requestable"`
	// NoUpload marks a month item: nothing at all was uploaded for those
	// site-months (Periods lists the months still without rows).
	NoUpload bool `json:"no_upload"`
}

type stillMissingReport struct {
	BundleID         string          `json:"bundle_id"`
	DatasetID        string          `json:"dataset_id"`
	CurrentDatasetID string          `json:"current_dataset_id"`
	DataNewer        bool            `json:"data_newer"`
	Periods          []string        `json:"periods"`
	LocationIDs      []string        `json:"location_ids"`
	EntityID         string          `json:"entity_id,omitempty"`
	ClientName       string          `json:"client_name,omitempty"`
	Contacts         []ClientContact `json:"client_contacts"`
	Items            []missingItem   `json:"items"`
	Counts           map[string]int  `json:"counts"`
	LastChasedAt     *time.Time      `json:"last_chased_at,omitempty"`
	NextDue          string          `json:"next_due,omitempty"`
	NextStep         string          `json:"next_step"`
	Note             string          `json:"note"`
	locNames         map[string]string
	chases           []Chase
}

const chaseNothingSent = "Nothing was emailed. Copy or download the message and send it yourself."

func (s *Server) registerStillMissingRoutes() {
	rt := s.router
	// Still missing and chasing are free on every plan: role/capability and
	// tenant scope only, never the advisory's premium entitlement.
	rt.addCap("GET", "/bundles/{id}/still-missing", "collection.read", s.handleStillMissing)
	rt.addCap("GET", "/still-missing/preview", "collection.read", s.handleStillMissingPreview)
	rt.addCap("GET", "/bundles/{id}/chases", "collection.read", s.handleListChases)
	rt.addCap("POST", "/bundles/{id}/chases", "collection.write", s.handleCreateChase)
	rt.addCap("GET", "/bundles/{id}/chases/{chaseId}/message.txt", "collection.read", s.handleChaseMessage)
	rt.addCap("POST", "/bundles/{id}/chases/{chaseId}/stop", "collection.write", s.handleStopChase)
	rt.addCap("POST", "/chases/run", "collection.write", s.handleRunRepeatChases)
	rt.addCap("GET", "/chases/scheduler", "collection.read", s.handleChaseScheduler)
	s.startChaseScheduler()
}

func (s *Server) scopedBundle(a *authCtx, id string) (Bundle, *apiError) {
	b, err := s.repo.Bundle(a.Org.ID, id)
	if err != nil {
		return Bundle{}, repoErr(err)
	}
	if !bundleInScope(a, b) {
		return Bundle{}, errNotFoundAPI
	}
	return b, nil
}

// bundleScopeSets returns the bundle's locations and periods.
func bundleScopeSets(b Bundle) ([]string, []string) {
	locs := append([]string(nil), b.Request.LocationIDs...)
	for _, it := range b.Items {
		if it.LocationID != "" && !contains(locs, it.LocationID) {
			locs = append(locs, it.LocationID)
		}
	}
	sort.Strings(locs)
	periods := periodsBetween(b.Request.PeriodFrom, b.Request.PeriodTo)
	if len(periods) == 0 {
		for _, it := range b.Items {
			if it.Period != "" && !contains(periods, it.Period) {
				periods = append(periods, it.Period)
			}
		}
		sort.Strings(periods)
	}
	return locs, periods
}

// currentDataset is the newest dataset that replaces the bundle's: a version
// derived from it (an accepted request, a correction) or a later upload that
// has rows for every one of the bundle's sites. Otherwise the bundle's own.
func (s *Server) currentDataset(orgID string, b Bundle, locIDs []string, all []workforce.Dataset) (workforce.Dataset, workforce.Dataset, error) {
	orig, err := s.repo.Dataset(orgID, b.Request.DatasetID)
	if err != nil {
		return workforce.Dataset{}, workforce.Dataset{}, err
	}
	byID := map[string]workforce.Dataset{}
	for _, d := range all {
		byID[d.ID] = d
	}
	// depth is how many versions d is below the bundle's dataset (0: not derived).
	depth := func(d workforce.Dataset) int {
		for n := 1; n < 50 && d.ParentID != ""; n++ {
			if d.ParentID == orig.ID {
				return n
			}
			p, ok := byID[d.ParentID]
			if !ok {
				return 0
			}
			d = p
		}
		return 0
	}
	covers := func(d workforce.Dataset) bool {
		if !d.CreatedAt.After(b.CreatedAt) || len(locIDs) == 0 {
			return false
		}
		have := map[string]bool{}
		for _, m := range d.Months {
			have[m.LocationID] = true
		}
		for _, l := range locIDs {
			if !have[l] {
				return false
			}
		}
		return true
	}
	// A later upload that covers the sites wins over versions; among
	// versions the deepest (the most recent correction) wins.
	cur, best, upload := orig, 0, false
	for _, d := range all { // oldest first
		if d.ID == orig.ID {
			continue
		}
		if covers(d) {
			cur, upload = d, true
			continue
		}
		if n := depth(d); !upload && n > 0 && n >= best {
			cur, best = d, n
		}
	}
	if cur.ID != orig.ID {
		full, err := s.repo.Dataset(orgID, cur.ID)
		if err == nil {
			cur = full
		}
	}
	return orig, cur, nil
}

// datasetBlocks runs the checks on the bundle's sites and months of one
// dataset and returns the blocks that stop or hold a register.
func (s *Server) datasetBlocks(b Bundle, dsID string, periods []string) []workforce.RuleBlock {
	ds, locs, e := s.scope(b.OrgID, dsID, b.Request.LocationIDs, b.Request.Zones)
	if e != nil {
		return nil
	}
	var ps []string
	for _, p := range periods {
		if contains(ds.Periods, p) {
			ps = append(ps, p)
		}
	}
	if len(ps) == 0 {
		return nil
	}
	sub := filterDataset(ds, locs, ps)
	rep, err := safeCall(func() workforce.ValidationReport {
		return s.compFor(b.OrgID).Validate(sub, locs, ps, workforce.TierFree)
	})
	if err != nil {
		return nil
	}
	return append(append([]workforce.RuleBlock{}, rep.StopRunBy...), rep.RegisterBlocks...)
}

// checkItems turns the blocks on the bundle's data (before) and on the
// newest data (now) into one item per rule. A rule that no longer fires is
// received.
func checkItems(before, now []workforce.RuleBlock) []missingItem {
	type agg struct {
		it        missingItem
		was, left map[string]bool
		emps      map[string]bool
	}
	by := map[string]*agg{}
	add := func(bl workforce.RuleBlock, isNow bool) {
		if bl.RuleID == "" {
			return
		}
		g := by[bl.RuleID]
		if g == nil {
			g = &agg{it: missingItem{Key: "check:" + bl.RuleID, Kind: "check", Label: truncate(bl.Message, 160), FixHint: bl.FixHint,
				Detail: "A check that stops or holds a register until the client sends the fact or confirms it."},
				was: map[string]bool{}, left: map[string]bool{}, emps: map[string]bool{}}
			by[bl.RuleID] = g
		}
		id := bl.LocationID + "|" + bl.Period + "|" + bl.Employee
		if isNow {
			g.left[id] = true
			if bl.Employee != "" {
				g.emps[bl.Employee] = true
			}
			g.it.Label, g.it.FixHint = truncate(bl.Message, 160), bl.FixHint
		} else {
			g.was[id] = true
		}
		if bl.LocationID != "" && !contains(g.it.LocationIDs, bl.LocationID) {
			g.it.LocationIDs = append(g.it.LocationIDs, bl.LocationID)
		}
		if bl.Period != "" && !contains(g.it.Periods, bl.Period) {
			g.it.Periods = append(g.it.Periods, bl.Period)
		}
	}
	for _, bl := range before {
		add(bl, false)
	}
	for _, bl := range now {
		add(bl, true)
	}
	var out []missingItem
	for _, k := range sortedKeys(by) {
		g := by[k]
		g.it.Outstanding = len(g.left)
		for id := range g.was {
			if !g.left[id] {
				g.it.Received++
			}
		}
		g.it.Employees = firstN(sortedKeys(g.emps), 20)
		sort.Strings(g.it.LocationIDs)
		sort.Strings(g.it.Periods)
		out = append(out, g.it)
	}
	return out
}

func firstN(xs []string, n int) []string {
	if xs == nil {
		return []string{}
	}
	if len(xs) > n {
		return xs[:n]
	}
	return xs
}

var sheetNames = map[string]string{"att": "Attendance", "leave": "Leave", "event": "Events", "acc": "Accidents", "mat": "Maternity", "bonus": "Bonus"}

// clientFor finds the client entity whose sites cover the bundle's.
func (s *Server) clientFor(orgID string, locIDs []string) (Entity, []ClientContact, map[string]string) {
	names := map[string]string{}
	all, locs, err := s.orgEntities(orgID)
	if err != nil {
		return Entity{}, nil, names
	}
	for _, l := range locs {
		names[l.ID] = l.Name
	}
	for _, e := range all {
		if e.Kind != "client" {
			continue
		}
		in := map[string]bool{}
		for _, l := range entityLocations(e, all, locs) {
			in[l.ID] = true
		}
		ok := len(locIDs) > 0
		for _, id := range locIDs {
			if !in[id] {
				ok = false
			}
		}
		if ok {
			var contacts []ClientContact
			if eng, err := s.repo.Engagement(orgID, e.ID); err == nil {
				contacts = eng.Contacts
			}
			return e, contacts, names
		}
	}
	return Entity{}, nil, names
}

// stillMissing builds the report for one bundle.
func (s *Server) stillMissing(a *authCtx, b Bundle) (stillMissingReport, *apiError) {
	locIDs, periods := bundleScopeSets(b)
	all, _ := s.repo.ListDatasets(a.Org.ID)
	orig, cur, err := s.currentDataset(a.Org.ID, b, locIDs, all)
	if err != nil {
		return stillMissingReport{}, errf(http.StatusConflict, "dataset_missing", "the bundle's dataset no longer exists")
	}
	ent, contacts, locNames := s.clientFor(a.Org.ID, locIDs)
	rep := stillMissingReport{BundleID: b.ID, DatasetID: orig.ID, CurrentDatasetID: cur.ID, DataNewer: cur.ID != orig.ID,
		Periods: periods, LocationIDs: locIDs, EntityID: ent.ID, ClientName: ent.Name, Contacts: contacts, locNames: locNames}
	if rep.Contacts == nil {
		rep.Contacts = []ClientContact{}
	}
	if rep.Periods == nil {
		rep.Periods = []string{}
	}
	var items []missingItem

	// Fields per employee: the bundle's blanks, looked up again in the newest data.
	groups, other, e := s.candidates(a, b)
	if e != nil {
		return stillMissingReport{}, e
	}
	emps := map[string]*workforce.Employee{}
	for i := range cur.Employees {
		emps[cur.Employees[i].Code] = &cur.Employees[i]
	}
	months := map[string]*workforce.MonthRecord{}
	for i := range cur.Months {
		m := &cur.Months[i]
		months[m.EmployeeCode+"|"+m.LocationID+"|"+m.Period] = m
	}
	for _, g := range groups {
		f, _ := requestable(g.Field)
		it := missingItem{Key: "field:" + g.Field, Kind: "field", Field: g.Field, Label: g.Label, Detail: g.Help, Requestable: true}
		empSet := map[string]bool{}
		for _, ci := range g.Items {
			var m *workforce.MonthRecord
			if f.Month {
				m = months[ci.EmployeeCode+"|"+ci.LocationID+"|"+ci.Period]
			} else {
				for _, p := range periods {
					if mm := months[ci.EmployeeCode+"|"+ci.LocationID+"|"+p]; mm != nil {
						m = mm
						break
					}
				}
			}
			if currentValue(f, emps[ci.EmployeeCode], m) != "" {
				it.Received++
				continue
			}
			it.Outstanding++
			empSet[ci.EmployeeCode] = true
			if !contains(it.LocationIDs, ci.LocationID) {
				it.LocationIDs = append(it.LocationIDs, ci.LocationID)
			}
			if ci.Period != "" && !contains(it.Periods, ci.Period) {
				it.Periods = append(it.Periods, ci.Period)
			}
		}
		it.Employees = firstN(sortedKeys(empSet), 20)
		items = append(items, it)
	}

	// Input-template sheets: received when a later finished bundle over the
	// newest data no longer reports the binding.
	var newer *Bundle
	if rep.DataNewer {
		bs, _ := s.repo.ListBundles(a.Org.ID)
		for i := range bs {
			nb := bs[i]
			if nb.ID == b.ID || nb.Request.DatasetID != cur.ID || !nb.CreatedAt.After(b.CreatedAt) || (nb.Status != "done" && nb.Status != "partial") {
				continue
			}
			if newer == nil || nb.CreatedAt.After(newer.CreatedAt) {
				newer = &bs[i]
			}
		}
	}
	newerAgg := map[string]int{}
	if newer != nil {
		for _, it := range newer.Items {
			for k, n := range it.MissingByBinding {
				newerAgg[k] += n
			}
		}
	}
	for _, o := range other {
		binding, _ := o["binding"].(string)
		n, _ := o["missing_in_registers"].(int)
		pre, name, _ := strings.Cut(binding, ".")
		sheet, ok := sheetNames[pre]
		if !ok {
			continue // computed or unbound: not something the client sends
		}
		it := missingItem{Key: "sheet:" + binding, Kind: "sheet", Field: binding, Label: sheet + " sheet: " + strings.ReplaceAll(name, "_", " "),
			Detail:      "Send the " + strings.ToLower(sheet) + " sheet of the input template with this column filled.",
			LocationIDs: append([]string(nil), locIDs...), Periods: append([]string(nil), periods...), Employees: []string{}}
		it.Outstanding = n
		if newer != nil {
			it.Outstanding = newerAgg[binding]
			if it.Outstanding < n {
				it.Received = n - it.Outstanding
			}
		}
		items = append(items, it)
	}

	// Months with no payroll rows for a site.
	rowsIn := func(d workforce.Dataset) map[string]bool {
		out := map[string]bool{}
		for _, m := range d.Months {
			out[m.LocationID+"|"+m.Period] = true
		}
		return out
	}
	had, has := rowsIn(orig), rowsIn(cur)
	for _, l := range locIDs {
		if !a.inScope(l) {
			continue
		}
		it := missingItem{Key: "month:" + l, Kind: "month", LocationIDs: []string{l}, Employees: []string{}}
		for _, p := range periods {
			if had[l+"|"+p] {
				continue
			}
			if has[l+"|"+p] {
				it.Received++
			} else {
				it.Outstanding++
				it.Periods = append(it.Periods, p)
			}
		}
		if it.Outstanding+it.Received == 0 {
			continue
		}
		name := locNames[l]
		if name == "" {
			name = l
		}
		it.Label = "Payroll and attendance rows for " + name
		it.Detail = "No rows were uploaded for these months, so their registers are empty."
		it.NoUpload = it.Outstanding > 0
		items = append(items, it)
	}

	// Checks that stop or hold a register.
	before := s.datasetBlocks(b, orig.ID, periods)
	now := before
	if rep.DataNewer {
		now = s.datasetBlocks(b, cur.ID, periods)
	}
	items = append(items, checkItems(before, now)...)

	// Owner, due date and status from requests and chases.
	reqs, _ := s.repo.ListInfoRequests(a.Org.ID)
	chases, _ := s.repo.ListChases(a.Org.ID)
	names := s.memberNames(a.Org.ID)
	today := s.now().Format("2006-01-02")
	var mine []Chase
	for _, c := range chases {
		if c.BundleID == b.ID {
			mine = append(mine, c)
		}
	}
	rep.chases = mine
	for i := range items {
		it := &items[i]
		if it.LocationIDs == nil {
			it.LocationIDs = []string{}
		}
		if it.Periods == nil {
			it.Periods = []string{}
		}
		if it.Employees == nil {
			it.Employees = []string{}
		}
		var active *InfoRequest
		for j := range reqs { // newest first
			rq := &reqs[j]
			if rq.BundleID != b.ID || it.Field == "" || !contains(rq.Fields, it.Field) {
				continue
			}
			if rq.Status == "open" || rq.Status == "answered" {
				active = rq
				break
			}
			if it.RequestID == "" {
				it.RequestID, it.RequestStatus = rq.ID, rq.Status
			}
		}
		chased := false
		if active != nil {
			it.RequestID, it.RequestStatus = active.ID, active.Status
			it.OwnerID, it.OwnerName, it.OwnerKind, it.DueDate = active.AssigneeID, names[active.AssigneeID], "member", active.DueDate
			for _, h := range active.History {
				if h.Action == "chased" {
					chased = true
				}
			}
		}
		for _, c := range mine { // newest first
			if !contains(c.ItemKeys, it.Key) {
				continue
			}
			it.ChaseCount++
			if it.LastChasedAt == nil {
				at := c.CreatedAt
				it.LastChasedAt = &at
				if it.OwnerName == "" {
					it.OwnerName, it.OwnerKind = c.ToName, "client_contact"
				}
				if it.DueDate == "" {
					it.DueDate = c.DueDate
				}
			}
			chased = true
		}
		if it.OwnerName == "" && len(contacts) > 0 {
			it.OwnerName, it.OwnerKind = contacts[0].Name, "client_contact"
		}
		switch {
		case it.Outstanding == 0:
			it.Status = "received"
		case active != nil && active.Status == "answered":
			it.Status = "answered"
		case chased:
			it.Status = "chased"
		case active != nil:
			it.Status = "requested"
		default:
			it.Status = "missing"
		}
		it.Overdue = it.Outstanding > 0 && it.DueDate != "" && it.DueDate < today
	}
	sort.SliceStable(items, func(i, j int) bool {
		ri, rj := items[i].Outstanding == 0, items[j].Outstanding == 0
		if ri != rj {
			return !ri
		}
		return false
	})
	if items == nil {
		items = []missingItem{}
	}
	rep.Items = items
	rep.Counts = map[string]int{"total": len(items)}
	for _, it := range items {
		rep.Counts[it.Status]++
		if it.Outstanding > 0 {
			rep.Counts["open"]++
			if it.DueDate != "" && (rep.NextDue == "" || it.DueDate < rep.NextDue) {
				rep.NextDue = it.DueDate
			}
		}
		if it.Overdue {
			rep.Counts["overdue"]++
		}
		if it.NoUpload {
			rep.Counts["no_upload_months"] += it.Outstanding
		}
	}
	if len(mine) > 0 {
		at := mine[0].CreatedAt
		rep.LastChasedAt = &at
	}
	switch {
	case len(items) == 0:
		rep.NextStep = "Nothing is missing for this run. Check the preview and send the registers."
	case rep.Counts["open"] == 0:
		rep.NextStep = "Everything asked for has arrived. Generate the registers again from the newest data so the blanks are filled."
	case rep.Counts["overdue"] > 0:
		rep.NextStep = fmt.Sprintf("%d item(s) are past their due date. Chase the client again or agree a new date.", rep.Counts["overdue"])
	default:
		rep.NextStep = fmt.Sprintf("%d item(s) are still open. Chase the client, or send an in-app request for the employee fields.", rep.Counts["open"])
	}
	rep.Note = "Status is worked out again against the newest data each time. " + chaseNothingSent
	return rep, nil
}

func (s *Server) handleStillMissing(w http.ResponseWriter, r *http.Request, p params, a *authCtx) *apiError {
	b, e := s.scopedBundle(a, p["id"])
	if e != nil {
		return e
	}
	rep, e := s.stillMissing(a, b)
	if e != nil {
		return e
	}
	writeJSON(w, http.StatusOK, rep)
	return nil
}

func (s *Server) chaseView(c Chase, names map[string]string) map[string]any {
	return map[string]any{"id": c.ID, "bundle_id": c.BundleID, "entity_id": c.EntityID, "item_keys": c.ItemKeys, "request_ids": c.RequestIDs,
		"to_name": c.ToName, "to_email": c.ToEmail, "due_date": c.DueDate, "note": c.Note, "subject": c.Subject, "body": c.Body,
		"outstanding": c.Outstanding, "created_by": c.CreatedBy, "created_by_name": chaseByName(c, names), "created_at": c.CreatedAt,
		"sent": c.Delivery == chaseSent, "delivery": nonEmpty(c.Delivery, chaseCopy), "delivery_label": nonEmpty(c.DeliveryLabel, chaseCopyLabel),
		"delivery_note": chaseDeliveryNote(c), "outbox_id": c.OutboxID, "delivery_error": c.DeliveryError,
		"repeat_every_days": c.RepeatEveryDays, "repeating": c.RepeatEveryDays > 0 && !c.RepeatStopped, "stop_reason": c.StopReason,
		"parent_id": c.ParentID, "auto": c.Auto, "stage": nonEmpty(c.Stage, "first"), "sequence": c.Sequence, "link_id": c.LinkID,
		"download": "/bundles/" + c.BundleID + "/chases/" + c.ID + "/message.txt"}
}

func chaseByName(c Chase, names map[string]string) string {
	if c.CreatedBy == "system" {
		return "Records (automatic reminder)"
	}
	return names[c.CreatedBy]
}

func (s *Server) handleListChases(w http.ResponseWriter, r *http.Request, p params, a *authCtx) *apiError {
	b, e := s.scopedBundle(a, p["id"])
	if e != nil {
		return e
	}
	all, _ := s.repo.ListChases(a.Org.ID)
	names := s.memberNames(a.Org.ID)
	out := []map[string]any{}
	for _, c := range all {
		if c.BundleID == b.ID {
			out = append(out, s.chaseView(c, names))
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"chases": out, "note": chaseNothingSent, "email": s.emailMode(),
		"scheduler": chaseSchedulerView(chaseConfigFromEnv(os.Getenv))})
	return nil
}

func periodSpan(ps []string) string {
	switch len(ps) {
	case 0:
		return ""
	case 1:
		return ps[0]
	}
	return ps[0] + " to " + ps[len(ps)-1]
}

// chaseMessage writes the subject and body of a chase.
func chaseMessage(rep stillMissingReport, picked []missingItem, toName, due, note, from, org string) (string, string) {
	who := rep.ClientName
	if who == "" {
		who = org
	}
	span := periodSpan(rep.Periods)
	subject := fmt.Sprintf("Still needed for the %s statutory registers (%s)", who, span)
	var sb strings.Builder
	name := toName
	if name == "" {
		name = "team"
	}
	fmt.Fprintf(&sb, "Dear %s,\n\n", name)
	fmt.Fprintf(&sb, "To finish the statutory registers for %s for %s we still need the following:\n\n", who, span)
	locName := func(ids []string) string {
		var ns []string
		for _, id := range ids {
			if n := rep.locNames[id]; n != "" {
				ns = append(ns, n)
			} else {
				ns = append(ns, id)
			}
		}
		return strings.Join(ns, ", ")
	}
	for i, it := range picked {
		fmt.Fprintf(&sb, "%d. %s", i+1, it.Label)
		switch it.Kind {
		case "field":
			fmt.Fprintf(&sb, " — %d value(s) blank", it.Outstanding)
		case "sheet":
			fmt.Fprintf(&sb, " — %d register entr(ies) blank", it.Outstanding)
		case "month":
			fmt.Fprintf(&sb, " — months: %s", strings.Join(it.Periods, ", "))
		case "check":
			fmt.Fprintf(&sb, " — %d case(s)", it.Outstanding)
		}
		sb.WriteString("\n")
		if len(it.Employees) > 0 {
			more := ""
			if it.Kind == "field" && it.Outstanding > len(it.Employees) {
				more = " and others"
			}
			fmt.Fprintf(&sb, "   Employees: %s%s\n", strings.Join(it.Employees, ", "), more)
		}
		if it.Kind != "month" && len(it.LocationIDs) > 0 {
			fmt.Fprintf(&sb, "   Site: %s\n", locName(it.LocationIDs))
		}
		if it.FixHint != "" {
			fmt.Fprintf(&sb, "   What to send: %s\n", it.FixHint)
		} else if it.Detail != "" && it.Kind != "check" {
			fmt.Fprintf(&sb, "   %s\n", it.Detail)
		}
	}
	sb.WriteString("\n")
	if due != "" {
		fmt.Fprintf(&sb, "Please send these by %s. ", due)
	}
	sb.WriteString("You can fill them in the input template we shared and send it back.\n")
	if note != "" {
		fmt.Fprintf(&sb, "\n%s\n", note)
	}
	fmt.Fprintf(&sb, "\nThank you,\n%s\n", from)
	return subject, sb.String()
}

func (s *Server) handleCreateChase(w http.ResponseWriter, r *http.Request, p params, a *authCtx) *apiError {
	b, e := s.scopedBundle(a, p["id"])
	if e != nil {
		return e
	}
	var body struct {
		ItemKeys []string `json:"item_keys"`
		ToName   string   `json:"to_name"`
		ToEmail  string   `json:"to_email"`
		DueDate  string   `json:"due_date"`
		Note     string   `json:"note"`
		// RepeatEveryDays (1-30) repeats the chase until the items arrive.
		RepeatEveryDays int `json:"repeat_every_days"`
		// Deliver false keeps it copy-only even with an address.
		Deliver *bool `json:"deliver"`
		// WithLink adds a client request link to the message (portal_links.go).
		WithLink bool `json:"with_link"`
		LinkDays int  `json:"link_days"`
	}
	if e := decodeJSON(r, &body); e != nil {
		return e
	}
	toName, ok := cleanText(body.ToName, 120)
	if !ok {
		return errf(http.StatusBadRequest, "invalid_request", "to_name is too long or has control characters")
	}
	toEmail := strings.TrimSpace(body.ToEmail)
	if toEmail != "" && (len(toEmail) > 200 || !strings.Contains(toEmail, "@") || strings.ContainsAny(toEmail, " \r\n<>,;")) {
		return errf(http.StatusBadRequest, "invalid_request", "to_email is not an email address")
	}
	if body.DueDate != "" && !validDate(body.DueDate) {
		return errf(http.StatusBadRequest, "invalid_request", "due_date must be YYYY-MM-DD")
	}
	note, ok := cleanNote(body.Note, 1000)
	if !ok {
		return errf(http.StatusBadRequest, "invalid_request", "note is too long")
	}
	if body.RepeatEveryDays < 0 || body.RepeatEveryDays > 30 {
		return errf(http.StatusBadRequest, "invalid_request", "repeat_every_days must be between 1 and 30, or 0 for no repeat")
	}
	rep, e := s.stillMissing(a, b)
	if e != nil {
		return e
	}
	byKey := map[string]missingItem{}
	for _, it := range rep.Items {
		byKey[it.Key] = it
	}
	var picked []missingItem
	if len(body.ItemKeys) == 0 {
		for _, it := range rep.Items {
			if it.Outstanding > 0 {
				picked = append(picked, it)
			}
		}
	} else {
		seen := map[string]bool{}
		for _, k := range body.ItemKeys {
			it, ok := byKey[k]
			if !ok {
				return errf(http.StatusBadRequest, "unknown_item", "%s is not on this run's still-missing list", truncate(k, 80))
			}
			if it.Outstanding > 0 && !seen[k] {
				seen[k] = true
				picked = append(picked, it)
			}
		}
	}
	if len(picked) == 0 {
		return errf(http.StatusConflict, "nothing_outstanding", "nothing selected is still missing; it has all arrived")
	}
	if toName == "" && len(rep.Contacts) > 0 {
		toName = rep.Contacts[0].Name
		if toEmail == "" {
			toEmail = rep.Contacts[0].Email
		}
	}
	from := a.User.Name
	c := Chase{ID: newID("chs_"), OrgID: a.Org.ID, BundleID: b.ID, EntityID: rep.EntityID, LocationIDs: rep.LocationIDs, Periods: rep.Periods,
		ToName: toName, ToEmail: toEmail, DueDate: body.DueDate, Note: note, CreatedBy: a.User.ID, CreatedAt: s.now(),
		RepeatEveryDays: body.RepeatEveryDays, Stage: "first"}
	for _, it := range picked {
		c.ItemKeys = append(c.ItemKeys, it.Key)
		c.Outstanding += it.Outstanding
		if it.RequestID != "" && (it.RequestStatus == "open" || it.RequestStatus == "answered") && !contains(c.RequestIDs, it.RequestID) {
			c.RequestIDs = append(c.RequestIDs, it.RequestID)
		}
	}
	msgNote := note
	var linkURL, linkToken string
	if body.WithLink {
		if len(c.RequestIDs) == 0 {
			return errf(http.StatusConflict, "no_open_request", "a client link needs an open request among the chased items; create a request first")
		}
		l, tok, e := s.createRequestLink(a, b, c.RequestIDs, c.ItemKeys, toName, toEmail, body.LinkDays)
		if e != nil {
			return e
		}
		c.LinkID, linkToken = l.ID, tok
		linkURL = alertsBaseURL() + "/records/r/" + tok
		msgNote = strings.TrimSpace("You can answer and upload here, without an account (the link works until " +
			l.ExpiresAt.Format("2 January 2006") + "):\n" + linkURL + "\n\n" + note)
	}
	c.Subject, c.Body = chaseMessage(rep, picked, toName, body.DueDate, msgNote, from, a.Org.Name)
	subject, text := c.Subject, c.Body
	if body.Deliver == nil || *body.Deliver {
		s.deliverChase(&c)
	} else {
		c.Delivery, c.DeliveryLabel = chaseCopy, "Not queued: copy or download the message"
	}
	if err := s.repo.PutChase(c); err != nil {
		return errf(http.StatusInternalServerError, "storage", "storage error")
	}
	for _, id := range c.RequestIDs {
		_, _ = s.repo.UpdateInfoRequest(a.Org.ID, id, func(rq *InfoRequest) error {
			who := toName
			if who == "" {
				who = "the client"
			}
			rq.History = append(rq.History, ApprovalEvent{At: c.CreatedAt, By: a.User.ID, Action: "chased",
				Note: truncate("Chased "+who+" ("+c.ID+"). "+c.DeliveryLabel+".", 300)})
			return nil
		})
	}
	out := map[string]any{"chase": s.chaseView(c, s.memberNames(a.Org.ID)),
		"message": map[string]any{"to_name": toName, "to_email": toEmail, "subject": subject, "body": text,
			"filename": "chase-" + c.ID + ".txt"}, "sent": c.Delivery == chaseSent, "delivery": c.Delivery,
		"delivery_label": c.DeliveryLabel, "note": chaseDeliveryNote(c)}
	if linkToken != "" {
		out["link"] = map[string]any{"id": c.LinkID, "url": linkURL, "token": linkToken, "note": "Shown once. Revoke it from the panel at any time."}
	}
	writeJSON(w, http.StatusCreated, out)
	return nil
}

func (s *Server) handleChaseMessage(w http.ResponseWriter, r *http.Request, p params, a *authCtx) *apiError {
	b, e := s.scopedBundle(a, p["id"])
	if e != nil {
		return e
	}
	c, err := s.repo.Chase(a.Org.ID, p["chaseId"])
	if err != nil || c.BundleID != b.ID {
		return errNotFoundAPI
	}
	var sb strings.Builder
	if c.ToEmail != "" {
		fmt.Fprintf(&sb, "To: %s <%s>\n", c.ToName, c.ToEmail)
	} else if c.ToName != "" {
		fmt.Fprintf(&sb, "To: %s\n", c.ToName)
	}
	fmt.Fprintf(&sb, "Subject: %s\n\n%s", c.Subject, c.Body)
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="chase-%s.txt"`, sanitizeName(c.ID)))
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte(sb.String()))
	return nil
}
