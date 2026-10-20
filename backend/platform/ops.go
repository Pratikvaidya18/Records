// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

// Karma ops control centre and queues (owner sitemap OPS-CC-01, OPS-ONB-01,
// OPS-SCOPE-01, OPS-MAP-01, OPS-DATA-01, OPS-VAL-01, OPS-RISK-01, OPS-RET-01,
// OPS-BILL-01, OPS-CLIENT-01, OPS-QA-01; phase 2 workstream C).
//
// Every queue is a filtered view over live data of the client orgs that
// have an active support access grant to the caller's Karma org (the
// engagement); a client without a grant is listed as "no access" and none
// of its data is read. Operators see only the clients of cases assigned to
// them; managers see every engaged client. Item actions (assign an owner,
// internal note, tag, chase the client, escalate) are stored here and the
// audit middleware records each call; a chase or escalation is a message on
// a managed-service case the client sees. Nothing is sent by email or SMS.

import (
	"fmt"
	"net/http"
	"sort"
	"strings"
	"sync"
	"time"

	"interim-registers/workforce"
)

// OpsItemState is Karma's working state of one queue item.
type OpsItemState struct {
	Queue      string    `json:"queue"`
	ClientOrg  string    `json:"client_org_id"`
	Key        string    `json:"key"`
	OwnerID    string    `json:"owner_id,omitempty"`
	OwnerName  string    `json:"owner_name,omitempty"`
	Tags       []string  `json:"tags,omitempty"`
	Notes      []OpsNote `json:"notes,omitempty"`
	CaseID     string    `json:"case_id,omitempty"`
	UpdatedAt  time.Time `json:"updated_at"`
	KarmaOrgID string    `json:"karma_org_id"`
}

// OpsNote is an internal Karma note (never shown to the client).
type OpsNote struct {
	At     time.Time `json:"at"`
	ByID   string    `json:"by_id"`
	ByName string    `json:"by_name"`
	Text   string    `json:"text"`
	Item   string    `json:"item,omitempty"`
}

// QARun is a re-run of the validations on a client's dataset (OPS-QA-01).
type QARun struct {
	ID           string    `json:"id"`
	KarmaOrgID   string    `json:"karma_org_id"`
	ClientOrgID  string    `json:"client_org_id"`
	DatasetID    string    `json:"dataset_id"`
	DatasetName  string    `json:"dataset_name"`
	Tier         string    `json:"tier"`
	ChecksRun    int       `json:"checks_run"`
	ChecksPassed int       `json:"checks_passed"`
	Findings     int       `json:"findings"`
	Blocking     int       `json:"blocking"`
	ByName       string    `json:"by_name"`
	At           time.Time `json:"at"`
}

type opsQueueDef struct {
	ID, Screen, Label, Source, Empty string
}

var opsQueues = []opsQueueDef{
	{"onboarding", "OPS-ONB-01", "Onboarding stuck", "client workspace: locations, data and bundles", "No engaged client is stuck in onboarding."},
	{"scope", "OPS-SCOPE-01", "Scope exceptions", "workstream H scope builder (overrides and change requests)", "No scope exception is recorded for an engaged client. Scope overrides and disputes appear here once the scope builder records them."},
	{"mapping", "OPS-MAP-01", "Mapping approvals", "workstream B upload intake and mapping manager", "No saved mapping is waiting for approval or conversion."},
	{"data_gaps", "OPS-DATA-01", "Data gap chaser", "workstream B missing-information requests and bundle missing facts", "No open missing-information request and no bundle with missing facts."},
	{"stop_run", "OPS-VAL-01", "Stop-run failures", "validation run on the client's latest dataset (blocking findings of the rule catalogue)", "No blocking validation failure on the latest dataset of an engaged client."},
	{"risk", "OPS-RISK-01", "High-risk findings", "validation findings: minimum wage, weekly off, overtime and wage-definition risks", "No high-risk finding in the checks the client's plan runs."},
	{"returns", "OPS-RET-01", "Returns overdue", "returns calendar and filing evidence", "No overdue return and no filed return waiting for its acknowledgement."},
	{"billing", "OPS-BILL-01", "Billing support", "client subscription and trial allowance", "No engaged client is out of its trial allowance."},
}

func opsQueue(id string) (opsQueueDef, bool) {
	for _, q := range opsQueues {
		if q.ID == id {
			return q, true
		}
	}
	return opsQueueDef{}, false
}

type opsClient struct {
	Org    workforce.Org
	Grant  *cGrant
	Access bool
}

// opsClients are the clients the caller may see in the queues.
func (s *Server) opsClients(a *authCtx) []opsClient {
	home := a.svcHomeOrg()
	grants := s.cGrantsTo(home)
	ids := map[string]bool{}
	cases, _ := s.repo.ListCases(func(c ServiceCase) bool { return c.KarmaOrgID == home })
	mine := map[string]bool{}
	for _, c := range cases {
		ids[c.ClientOrgID] = true
		if c.AssigneeID == a.User.ID && c.Status != "closed" {
			mine[c.ClientOrgID] = true
		}
	}
	for id := range grants {
		ids[id] = true
	}
	out := []opsClient{}
	for id := range ids {
		if !a.can("service.manage") && !mine[id] {
			continue
		}
		o, err := s.repo.Org(id)
		if err != nil {
			continue
		}
		c := opsClient{Org: o}
		if g, ok := grants[id]; ok {
			g := g
			c.Grant, c.Access = &g, true
		}
		out = append(out, c)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Org.Name < out[j].Org.Name })
	return out
}

type opsItem struct {
	Queue    string         `json:"queue"`
	Key      string         `json:"key"`
	ClientID string         `json:"client_org_id"`
	Client   string         `json:"client_org_name"`
	Title    string         `json:"title"`
	Detail   string         `json:"detail"`
	Severity string         `json:"severity"` // high | medium | low
	Since    *time.Time     `json:"since,omitempty"`
	Link     string         `json:"link,omitempty"`
	Extra    map[string]any `json:"extra,omitempty"`
	State    *OpsItemState  `json:"state,omitempty"`
}

var opsValCache struct {
	mu sync.Mutex
	m  map[string]workforce.ValidationReport // org|dataset|tier
}

func (s *Server) opsValidation(orgID string) (*workforce.Dataset, workforce.ValidationReport, string, bool) {
	list, err := s.repo.ListDatasets(orgID)
	if err != nil || len(list) == 0 {
		return nil, workforce.ValidationReport{}, "", false
	}
	ds := list[len(list)-1]
	tier, _, err := s.effectiveTier(orgID)
	if err != nil {
		return nil, workforce.ValidationReport{}, "", false
	}
	key := orgID + "|" + ds.ID + "|" + tier
	opsValCache.mu.Lock()
	if opsValCache.m == nil {
		opsValCache.m = map[string]workforce.ValidationReport{}
	}
	rep, ok := opsValCache.m[key]
	opsValCache.mu.Unlock()
	if !ok {
		locs, err := s.repo.ListLocations(orgID)
		if err != nil {
			return nil, workforce.ValidationReport{}, "", false
		}
		rep = s.comp.Validate(ds, locs, ds.Periods, tier)
		opsValCache.mu.Lock()
		if len(opsValCache.m) > 200 {
			opsValCache.m = map[string]workforce.ValidationReport{}
		}
		opsValCache.m[key] = rep
		opsValCache.mu.Unlock()
	}
	return &ds, rep, tier, true
}

var opsRiskWords = []string{"minimum", "weekly", "overtime", "ot_", "_ot", "rest day", "wage_definition", "code_on_wages", "spread"}

func opsRisky(f workforce.Finding) bool {
	if f.Severity != "critical" && f.Severity != "error" && f.Severity != "warning" {
		return false
	}
	h := strings.ToLower(f.Family + " " + f.Check + " " + f.RuleID + " " + f.Message)
	for _, w := range opsRiskWords {
		if strings.Contains(h, w) {
			return true
		}
	}
	return false
}

// opsItems computes one queue for one client with access.
func (s *Server) opsItems(queue string, c opsClient) []opsItem {
	org := c.Org
	mk := func(key, title, detail, sev string, since *time.Time, link string) opsItem {
		return opsItem{Queue: queue, Key: key, ClientID: org.ID, Client: org.Name, Title: title, Detail: detail, Severity: sev, Since: since, Link: link}
	}
	var out []opsItem
	switch queue {
	case "onboarding":
		locs, _ := s.repo.ListLocations(org.ID)
		ds, _ := s.repo.ListDatasets(org.ID)
		bs, _ := s.repo.ListBundles(org.ID)
		since := org.CreatedAt
		switch {
		case len(locs) == 0:
			out = append(out, mk("no_locations", "No location added", "The client has not added a location, so no Act or register can be decided.", "high", &since, "/records/workspace/locations"))
		case len(ds) == 0:
			out = append(out, mk("no_data", "No data loaded", fmt.Sprintf("%d locations, but no dataset yet.", len(locs)), "medium", &since, "/records/workspace/data"))
		case len(bs) == 0:
			out = append(out, mk("no_bundle", "No bundle generated yet", fmt.Sprintf("%d datasets loaded; no register bundle generated.", len(ds)), "low", &since, "/records/workspace/runs/new/context"))
		}
	case "scope":
		// Workstream H records scope overrides and change requests; until it
		// does, there is nothing to list (see opsQueues[].Empty).
	case "mapping":
		if ms, err := s.repo.ListMappingSessions(org.ID); err == nil {
			now := s.now()
			for _, m := range ms {
				if m.Draft == nil || m.DatasetID != "" || m.Ignored || m.ExpiresAt.Before(now) {
					continue
				}
				t := m.CreatedAt
				out = append(out, mk("map:"+m.ID, "Mapping saved, not approved: "+m.Filename, fmt.Sprintf("Sheet %q, %d columns; the client's mapping is saved but not yet approved and converted.", m.Sheet, len(m.Headers)), "medium", &t, "/records/workspace/runs/new/mapping"))
			}
		}
	case "data_gaps":
		if rs, err := s.repo.ListInfoRequests(org.ID); err == nil {
			for _, r := range rs {
				if r.Status != "open" && r.Status != "answered" {
					continue
				}
				t := r.CreatedAt
				out = append(out, mk("ir:"+r.ID, "Missing information: "+r.Title, fmt.Sprintf("%d values asked, status %s, due %s.", len(r.Items), r.Status, svcOrDash(r.DueDate)), "medium", &t, "/records/workspace/runs/"+r.BundleID+"/missing"))
			}
		}
		if bs, err := s.repo.ListBundles(org.ID); err == nil && len(bs) > 0 {
			b := bs[0] // newest
			miss := 0
			for _, it := range b.Items {
				miss += it.MissingCount
			}
			if miss > 0 {
				t := b.CreatedAt
				out = append(out, mk("bundle:"+b.ID, fmt.Sprintf("Latest bundle has %d missing facts", miss), fmt.Sprintf("Bundle %s (%d registers) printed blanks where facts are missing.", b.ID, b.Total), "low", &t, "/records/workspace/runs/"+b.ID+"/preview"))
			}
		}
	case "stop_run", "risk":
		ds, rep, tier, ok := s.opsValidation(org.ID)
		if !ok {
			break
		}
		groups := map[string]*opsItem{}
		var order []string
		for _, f := range rep.Findings {
			if queue == "stop_run" && !f.Blocking {
				continue
			}
			if queue == "risk" && (f.Blocking || !opsRisky(f)) {
				continue
			}
			k := f.RuleID
			if k == "" {
				k = f.Check
			}
			g := groups[k]
			if g == nil {
				sev := "medium"
				if f.Severity == "critical" || f.Blocking {
					sev = "high"
				}
				t := ds.CreatedAt
				it := mk(queue+":"+k, k+": "+f.Message, "", sev, &t, "/records/workspace/runs/new/validation")
				it.Extra = map[string]any{"rule_id": f.RuleID, "check": f.Check, "family": f.Family, "severity": f.Severity, "impacted": 0, "tier": tier, "dataset": ds.Name, "legal_ref": f.LegalRef}
				groups[k] = &it
				order = append(order, k)
				g = &it
			}
			g.Extra["impacted"] = g.Extra["impacted"].(int) + 1
		}
		for _, k := range order {
			g := groups[k]
			g.Detail = fmt.Sprintf("%d records affected in “%s” (%s checks).", g.Extra["impacted"], ds.Name, tier)
			out = append(out, *g)
		}
	case "returns":
		from := s.statutoryNow().AddDate(0, -6, 0).Format("2006-01")
		to := s.statutoryNow().Format("2006-01")
		items, _, e := s.calendar(org.ID, from, to)
		if e != nil {
			break
		}
		filings := map[string]ReturnFiling{}
		s.repo.ServiceRead(func(st *serviceState) {
			for _, f := range st.Filings {
				if f.OrgID == org.ID {
					filings[f.ReturnID] = f
				}
			}
		})
		today := s.statutoryNow().Format("2006-01-02")
		for _, it := range items {
			f, has := filings[it.ID]
			st := rwStatus(it, f, has, today)
			if st != "Overdue" && st != "Evidence pending" {
				continue
			}
			t, _ := time.Parse("2006-01-02", it.DueDate)
			sev := "medium"
			if st == "Overdue" {
				sev = "high"
			}
			out = append(out, mk("ret:"+it.ID, st+": "+it.Obligation, fmt.Sprintf("%s, period %s, due %s.", it.LocationName, it.Period, it.DueDate), sev, &t, "/records/workspace/returns/"+it.ID))
		}
	case "billing":
		if sub, err := s.repo.Subscription(org.ID); err == nil {
			_, ents, _ := s.effectiveTier(org.ID)
			if len(ents) == 0 && sub.BundlesUsed >= sub.BundleLimit {
				t := sub.CreatedAt
				out = append(out, mk("trial_used", "Trial allowance used up", fmt.Sprintf("%d of %d trial downloads used and no paid plan: downloads are refused (402).", sub.BundlesUsed, sub.BundleLimit), "medium", &t, "/records/workspace/billing"))
			}
		}
	}
	return out
}

func opsStateKey(karma, queue, client, key string) string {
	return karma + "|" + queue + "|" + client + "|" + key
}

// GET /ops/summary — the control centre (OPS-CC-01).
func (s *Server) handleOpsSummary(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	clients := s.opsClients(a)
	queues := []map[string]any{}
	access := 0
	for _, c := range clients {
		if c.Access {
			access++
		}
	}
	for _, q := range opsQueues {
		n, high := 0, 0
		for _, c := range clients {
			if !c.Access {
				continue
			}
			for _, it := range s.opsItems(q.ID, c) {
				n++
				if it.Severity == "high" {
					high++
				}
			}
		}
		queues = append(queues, map[string]any{"id": q.ID, "screen": q.Screen, "label": q.Label, "source": q.Source, "count": n, "high": high})
	}
	cl := []map[string]any{}
	for _, c := range clients {
		v := map[string]any{"id": c.Org.ID, "name": c.Org.Name, "access": c.Access}
		if c.Grant != nil {
			v["grant"] = map[string]any{"scope": c.Grant.Scope, "expires_at": c.Grant.ExpiresAt}
		}
		cl = append(cl, v)
	}
	writeJSON(w, http.StatusOK, map[string]any{"queues": queues, "clients": cl, "clients_with_access": access,
		"note": "Queues read only clients that have granted Karma support access; a client without an active grant is listed without data."})
	return nil
}

// GET /ops/queues/{queue}?client=&owner=
func (s *Server) handleOpsQueue(w http.ResponseWriter, r *http.Request, p params, a *authCtx) *apiError {
	q, ok := opsQueue(p["queue"])
	if !ok {
		return errNotFoundAPI
	}
	home := a.svcHomeOrg()
	states := map[string]OpsItemState{}
	s.repo.ServiceRead(func(st *serviceState) {
		for k, v := range st.OpsItems {
			if v.KarmaOrgID == home && v.Queue == q.ID {
				states[k] = v
			}
		}
	})
	items := []opsItem{}
	noAccess := []string{}
	for _, c := range s.opsClients(a) {
		if r.URL.Query().Get("client") != "" && c.Org.ID != r.URL.Query().Get("client") {
			continue
		}
		if !c.Access {
			noAccess = append(noAccess, c.Org.Name)
			continue
		}
		for _, it := range s.opsItems(q.ID, c) {
			if st, ok := states[opsStateKey(home, q.ID, it.ClientID, it.Key)]; ok {
				st := st
				it.State = &st
			}
			if owner := r.URL.Query().Get("owner"); owner == "me" && (it.State == nil || it.State.OwnerID != a.User.ID) {
				continue
			}
			items = append(items, it)
		}
	}
	sevRank := map[string]int{"high": 0, "medium": 1, "low": 2}
	sort.SliceStable(items, func(i, j int) bool { return sevRank[items[i].Severity] < sevRank[items[j].Severity] })
	staff, _ := s.svcKarmaStaff(home)
	from, to, next, pe := svcPage(r, len(items))
	if pe != nil {
		return pe
	}
	writeJSON(w, http.StatusOK, map[string]any{"queue": q, "items": items[from:to], "next_cursor": next, "total": len(items), "no_access": noAccess, "staff": staff, "empty": q.Empty,
		"can_act": a.can("service.manage") || a.can("service.work")})
	return nil
}

// POST /ops/items {queue, client_org_id, key, action: assign|note|tag|chase|escalate, assignee_id, text, tag}
func (s *Server) handleOpsAction(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	if !a.can("service.manage") && !a.can("service.work") {
		return errForbidden("service.work")
	}
	var in struct {
		Queue, ClientOrgID, Key, Action, AssigneeID, Text, Tag string
	}
	var raw map[string]string
	if e := decodeJSON(r, &raw); e != nil {
		return e
	}
	in.Queue, in.ClientOrgID, in.Key, in.Action, in.AssigneeID, in.Text, in.Tag = raw["queue"], raw["client_org_id"], raw["key"], raw["action"], raw["assignee_id"], raw["text"], raw["tag"]
	q, ok := opsQueue(in.Queue)
	if !ok {
		return errf(http.StatusUnprocessableEntity, "validation_failed", "unknown queue")
	}
	var client *opsClient
	for _, c := range s.opsClients(a) {
		if c.Org.ID == in.ClientOrgID {
			c := c
			client = &c
		}
	}
	if client == nil {
		return errNotFoundAPI
	}
	if !client.Access {
		return errf(http.StatusForbidden, "no_active_grant", "the client has not granted Karma support access")
	}
	var item *opsItem
	for _, it := range s.opsItems(q.ID, *client) {
		if it.Key == in.Key {
			it := it
			item = &it
		}
	}
	if item == nil {
		return errf(http.StatusConflict, "item_gone", "this item is no longer in the queue (the data changed); reload the queue")
	}
	text, okText := cleanText(in.Text, 1000)
	if !okText {
		return errf(http.StatusUnprocessableEntity, "validation_failed", "text: at most 1000 characters on one line")
	}
	home := a.svcHomeOrg()
	var caseID string
	switch in.Action {
	case "assign":
		if !a.can("service.manage") && in.AssigneeID != a.User.ID {
			return errForbidden("service.manage")
		}
		if _, ok := s.svcStaffUser(home, in.AssigneeID); !ok {
			return errf(http.StatusUnprocessableEntity, "validation_failed", "choose a member of your Karma team")
		}
	case "note":
		if len(text) < 2 {
			return errf(http.StatusUnprocessableEntity, "validation_failed", "write a note")
		}
	case "tag":
		if in.Tag != "client_confirmation_needed" && in.Tag != "advisory_needed" && in.Tag != "watch" {
			return errf(http.StatusUnprocessableEntity, "validation_failed", "tag must be client_confirmation_needed, advisory_needed or watch")
		}
	case "chase", "escalate":
		if len(text) < 2 {
			return errf(http.StatusUnprocessableEntity, "validation_failed", "write the message for the client")
		}
		id, e := s.opsChase(a, *client, *item, text, in.Action == "escalate")
		if e != nil {
			return e
		}
		caseID = id
	default:
		return errf(http.StatusUnprocessableEntity, "validation_failed", "action must be assign, note, tag, chase or escalate")
	}
	var out OpsItemState
	err := s.repo.ServiceMutate(func(st *serviceState) error {
		k := opsStateKey(home, q.ID, client.Org.ID, item.Key)
		x := st.OpsItems[k]
		x.Queue, x.ClientOrg, x.Key, x.KarmaOrgID = q.ID, client.Org.ID, item.Key, home
		switch in.Action {
		case "assign":
			u, _ := s.svcStaffUser(home, in.AssigneeID)
			x.OwnerID, x.OwnerName = u.ID, svcDisplayName(u)
		case "note":
			x.Notes = append(x.Notes, OpsNote{At: s.now(), ByID: a.User.ID, ByName: svcDisplayName(a.User), Text: text})
		case "tag":
			if !contains(x.Tags, in.Tag) {
				x.Tags = append(x.Tags, in.Tag)
			}
		case "chase", "escalate":
			x.CaseID = caseID
			x.Notes = append(x.Notes, OpsNote{At: s.now(), ByID: a.User.ID, ByName: svcDisplayName(a.User), Text: in.Action + " sent to the client: " + text})
		}
		if len(x.Notes) > 100 {
			x.Notes = x.Notes[len(x.Notes)-100:]
		}
		x.UpdatedAt = s.now()
		st.OpsItems[k] = x
		out = x
		return nil
	})
	if err != nil {
		return repoErr(err)
	}
	writeJSON(w, http.StatusOK, map[string]any{"state": out, "case_id": caseID})
	return nil
}

// opsChase puts the chase on the client's open Karma case for this queue
// item (creating one), waiting for the client. An escalation also raises the
// case's escalation to the Karma manager.
func (s *Server) opsChase(a *authCtx, c opsClient, it opsItem, text string, escalate bool) (string, *apiError) {
	home := a.svcHomeOrg()
	title := "Karma follow-up: " + it.Title
	if len([]rune(title)) > 140 {
		title = string([]rune(title)[:139]) + "…"
	}
	existing, _ := s.repo.ListCases(func(x ServiceCase) bool {
		return x.KarmaOrgID == home && x.ClientOrgID == c.Org.ID && x.Title == title && x.Status != "closed"
	})
	var id string
	if len(existing) > 0 {
		id = existing[0].ID
	} else {
		now := s.now()
		nc := ServiceCase{ID: newID("svc_"), ClientOrgID: c.Org.ID, ClientOrgName: c.Org.Name, KarmaOrgID: home, Type: "other", Title: title,
			Notes: it.Detail, Status: "triaged", Priority: "normal", DueAt: now.Add(casePriorities["normal"]), AssigneeID: a.User.ID, AssigneeName: svcDisplayName(a.User),
			CreatedByID: a.User.ID, CreatedByName: svcDisplayName(a.User) + " (Karma)", CreatedAt: now, UpdatedAt: now,
			Timeline: []CaseEvent{}, Handoffs: []CaseHandoff{}, Attachments: []CaseAttachment{}}
		_ = svcAppendEvent(&nc, s.svcEvent(a, "karma", "created", "Karma opened this follow-up from the "+opsQueueLabel(it.Queue)+" queue", false))
		created, err := s.repo.CreateCase(nc)
		if err != nil {
			return "", repoErr(err)
		}
		id = created.ID
	}
	_, err := s.repo.UpdateCase(id, func(x *ServiceCase) error {
		ev := s.svcEvent(a, "karma", "info_requested", text, false)
		ev.From, ev.To = x.Status, "waiting_client"
		x.Status = "waiting_client"
		if escalate && !svcEscalated(*x) {
			x.Escalation = &CaseEscalation{Level: "manager", Reason: text, RaisedByID: a.User.ID, RaisedByName: svcDisplayName(a.User), RaisedAt: s.now()}
			if err := svcAppendEvent(x, s.svcEvent(a, "karma", "escalated", "Escalated to the Karma service manager from the "+opsQueueLabel(it.Queue)+" queue", true)); err != nil {
				return err
			}
		}
		return svcAppendEvent(x, ev)
	})
	if err != nil {
		return "", svcAPIErr(err)
	}
	return id, nil
}

func opsQueueLabel(id string) string {
	if q, ok := opsQueue(id); ok {
		return q.Label
	}
	return id
}

// GET /ops/clients/{id} — client timeline and notes (OPS-CLIENT-01).
func (s *Server) handleOpsClient(w http.ResponseWriter, r *http.Request, p params, a *authCtx) *apiError {
	var client *opsClient
	for _, c := range s.opsClients(a) {
		if c.Org.ID == p["id"] {
			c := c
			client = &c
		}
	}
	if client == nil {
		return errNotFoundAPI
	}
	home := a.svcHomeOrg()
	cases, _ := s.repo.ListCases(func(x ServiceCase) bool { return x.KarmaOrgID == home && x.ClientOrgID == client.Org.ID })
	type tl struct {
		At   time.Time `json:"at"`
		Kind string    `json:"kind"`
		Text string    `json:"text"`
		Who  string    `json:"who"`
		Ref  string    `json:"ref,omitempty"`
	}
	var events []tl
	caseList := []map[string]any{}
	for _, c := range cases {
		caseList = append(caseList, s.svcCaseSummary(c))
		for _, e := range c.Timeline {
			events = append(events, tl{At: e.At, Kind: "case:" + e.Kind, Text: svcCaseRef(c) + " — " + e.Text, Who: e.ActorName, Ref: c.ID})
		}
	}
	var notes []OpsNote
	s.repo.ServiceRead(func(st *serviceState) {
		notes = append(notes, st.OpsNotes[home+"|"+client.Org.ID]...)
		for _, x := range st.OpsItems {
			if x.KarmaOrgID == home && x.ClientOrg == client.Org.ID {
				for _, n := range x.Notes {
					n.Item = opsQueueLabel(x.Queue) + ": " + x.Key
					notes = append(notes, n)
				}
			}
		}
	})
	for _, n := range notes {
		events = append(events, tl{At: n.At, Kind: "note", Text: n.Text, Who: n.ByName, Ref: n.Item})
	}
	activity := []map[string]any{}
	if len(cases) > 0 || client.Access {
		from := s.now().AddDate(0, -3, 0)
		activity = s.svcSupportActivity(client.Org.ID, home, client.Org.Name, from, 50)
		for _, x := range activity {
			events = append(events, tl{At: x["at"].(time.Time), Kind: "support", Text: x["summary"].(string), Who: x["actor_name"].(string)})
		}
	}
	sort.Slice(events, func(i, j int) bool { return events[i].At.After(events[j].At) })
	if len(events) > 200 {
		events = events[:200]
	}
	if events == nil {
		events = []tl{}
	}
	v := map[string]any{"client": map[string]any{"id": client.Org.ID, "name": client.Org.Name, "kind": client.Org.Kind, "access": client.Access},
		"cases": caseList, "timeline": events, "notes": notes}
	if client.Grant != nil {
		v["grant"] = client.Grant
	}
	writeJSON(w, http.StatusOK, v)
	return nil
}

// POST /ops/clients/{id}/notes {text}
func (s *Server) handleOpsClientNote(w http.ResponseWriter, r *http.Request, p params, a *authCtx) *apiError {
	if !a.can("service.manage") && !a.can("service.work") {
		return errForbidden("service.work")
	}
	_, text, e := svcReadNote(r, 1000, "text", true)
	if e != nil {
		return e
	}
	found := false
	for _, c := range s.opsClients(a) {
		found = found || c.Org.ID == p["id"]
	}
	if !found {
		return errNotFoundAPI
	}
	home := a.svcHomeOrg()
	err := s.repo.ServiceMutate(func(st *serviceState) error {
		k := home + "|" + p["id"]
		st.OpsNotes[k] = append(st.OpsNotes[k], OpsNote{At: s.now(), ByID: a.User.ID, ByName: svcDisplayName(a.User), Text: text})
		if len(st.OpsNotes[k]) > 500 {
			st.OpsNotes[k] = st.OpsNotes[k][1:]
		}
		return nil
	})
	if err != nil {
		return repoErr(err)
	}
	return s.handleOpsClient(w, r, p, a)
}

// GET /ops/qa — QA reruns of this Karma org (OPS-QA-01).
func (s *Server) handleOpsQAList(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	home := a.svcHomeOrg()
	allowed := map[string]bool{}
	for _, c := range s.opsClients(a) {
		allowed[c.Org.ID] = true
	}
	runs := []QARun{}
	s.repo.ServiceRead(func(st *serviceState) {
		for i := len(st.QARuns) - 1; i >= 0; i-- {
			if st.QARuns[i].KarmaOrgID == home && allowed[st.QARuns[i].ClientOrgID] {
				runs = append(runs, st.QARuns[i])
			}
		}
	})
	from, to, next, pe := svcPage(r, len(runs))
	if pe != nil {
		return pe
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": runs[from:to], "next_cursor": next})
	return nil
}

// POST /ops/qa {client_org_id}: re-runs the validations on the client's
// latest dataset at the client's plan tier. Needs a prepare grant.
func (s *Server) handleOpsQARun(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	if !a.can("service.manage") && !a.can("service.work") {
		return errForbidden("service.work")
	}
	var in map[string]string
	if e := decodeJSON(r, &in); e != nil {
		return e
	}
	var client *opsClient
	for _, c := range s.opsClients(a) {
		if c.Org.ID == in["client_org_id"] {
			c := c
			client = &c
		}
	}
	if client == nil {
		return errNotFoundAPI
	}
	if !client.Access || client.Grant.Scope != "prepare" {
		return errf(http.StatusForbidden, "prepare_grant_required", "re-running validations needs the client's prepare-scope support access grant")
	}
	opsValCache.mu.Lock()
	for k := range opsValCache.m {
		if strings.HasPrefix(k, client.Org.ID+"|") {
			delete(opsValCache.m, k)
		}
	}
	opsValCache.mu.Unlock()
	ds, rep, tier, ok := s.opsValidation(client.Org.ID)
	if !ok {
		return errf(http.StatusUnprocessableEntity, "no_dataset", "the client has no dataset to validate")
	}
	blocking := 0
	for _, f := range rep.Findings {
		if f.Blocking {
			blocking++
		}
	}
	run := QARun{ID: newID("qar_"), KarmaOrgID: a.svcHomeOrg(), ClientOrgID: client.Org.ID, DatasetID: ds.ID, DatasetName: ds.Name, Tier: tier,
		ChecksRun: rep.ChecksRun, ChecksPassed: rep.ChecksPassed, Findings: len(rep.Findings), Blocking: blocking, ByName: svcDisplayName(a.User), At: s.now()}
	if err := s.repo.ServiceMutate(func(st *serviceState) error {
		st.QARuns = append(st.QARuns, run)
		if len(st.QARuns) > 500 {
			st.QARuns = st.QARuns[len(st.QARuns)-500:]
		}
		return nil
	}); err != nil {
		return repoErr(err)
	}
	writeJSON(w, http.StatusOK, run)
	return nil
}

func (s *Server) registerOpsRoutes() {
	rt := s.router
	rt.addCap("GET", "/ops/summary", "service.read", s.handleOpsSummary)
	rt.addCap("GET", "/ops/queues/{queue}", "service.read", s.handleOpsQueue)
	rt.addCap("POST", "/ops/items", "service.read", s.handleOpsAction)
	rt.addCap("GET", "/ops/clients/{id}", "service.read", s.handleOpsClient)
	rt.addCap("POST", "/ops/clients/{id}/notes", "service.read", s.handleOpsClientNote)
	rt.addCap("GET", "/ops/qa", "service.read", s.handleOpsQAList)
	rt.addCap("POST", "/ops/qa", "service.read", s.handleOpsQARun)
}

func svcOrDash(s string) string {
	if s == "" {
		return "—"
	}
	return s
}
