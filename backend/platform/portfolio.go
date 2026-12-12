// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

// Phase 2, workstream A: consultant client portfolio (CON01) and client
// engagement and handoffs (CON02). A consultant tenant's clients are
// entities of kind client; each may have one Engagement (scope, services,
// interval, client contacts, responsible preparer and reviewer) and a log of
// Handoffs between members. A consultant preparer sees only the clients
// whose engagement names them (entityAllowed). No email or SMS is sent to
// client contacts or members: handoffs are in-app only.

import (
	"errors"
	"net/http"
	"sort"
	"strings"
)

func (s *Server) registerPortfolioRoutes() {
	rt := s.router
	s.registerConsultantDeskRoutes() // before /clients/{id}; consultant_desk.go
	rt.addCap("GET", "/clients", "client.read", s.handleListClients)
	rt.addCap("POST", "/clients", "client.manage", s.handleCreateClient)
	rt.addCap("GET", "/clients/{id}", "client.read", s.handleGetClient)
	rt.addCap("PUT", "/clients/{id}/engagement", "client.manage", s.handlePutEngagement)
	rt.addCap("PUT", "/clients/{id}/preparer", "client.manage", s.handlePutClientPreparer)
	rt.addCap("POST", "/clients/{id}/scope-file", "client.manage", s.handleScopeFile)
	rt.addCap("GET", "/clients/{id}/scope-file", "client.read", s.handleScopeFileGet)
	rt.addCap("DELETE", "/clients/{id}/scope-file", "client.manage", s.handleScopeFileDelete)
	rt.addCap("POST", "/organization/scope-file", "organization.manage", s.handleOrgScopeFile)
	rt.addCap("GET", "/organization/scope-file", "workspace.read", s.handleOrgScopeFileGet)
	rt.addCap("POST", "/clients/{id}/handoffs", "client.handoff", s.handleCreateHandoff)
	rt.addCap("POST", "/clients/{id}/handoffs/{hid}/acknowledge", "client.handoff", s.handleAckHandoff)
	rt.addCap("GET", "/handoffs", "client.read", s.handleListHandoffs)
	s.registerPortfolioPeriodRoutes() // portfolio_period.go
}

var (
	engagementServices      = []string{"registers", "returns", "inspection_packs", "notices", "payroll_validation", "advisory"}
	handoffSubjects         = []string{"source_data", "mapping_review", "validation_findings", "register_bundle", "returns", "client_approval", "other"}
	engagementPreparerRoles = []string{"consultant_admin", "consultant_preparer"}
	engagementReviewerRoles = []string{"consultant_admin", "reviewer", "client_approver"}
)

// engagementStatus: no_engagement | upcoming | active | expired, plus
// whether a responsible person is unassigned.
func engagementStatus(e *Engagement, today string) string {
	switch {
	case e == nil:
		return "no_engagement"
	case e.StartDate != "" && e.StartDate > today:
		return "upcoming"
	case e.EndDate != "" && e.EndDate < today:
		return "expired"
	}
	return "active"
}

type portfolioMemberRef struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Email     string `json:"email"`
	Role      string `json:"role"`
	RoleLabel string `json:"role_label"`
}

func (s *Server) memberRefs(orgID, orgKind string) (map[string]portfolioMemberRef, []portfolioMemberRef, error) {
	us, err := s.repo.ListUsers(orgID)
	if err != nil {
		return nil, nil, err
	}
	by := map[string]portfolioMemberRef{}
	list := []portfolioMemberRef{}
	for _, u := range us {
		v := viewMember(u, orgKind)
		m := portfolioMemberRef{ID: u.ID, Name: u.Name, Email: u.Email, Role: v.Role, RoleLabel: v.RoleLabel}
		by[u.ID] = m
		list = append(list, m)
	}
	return by, list, nil
}

type portfolioEngagementView struct {
	Engagement
	Status       string              `json:"status"`
	Preparer     *portfolioMemberRef `json:"preparer"`
	Reviewer     *portfolioMemberRef `json:"reviewer"`
	Unassigned   []string            `json:"unassigned"`
	ScopeWarning string              `json:"scope_warning,omitempty"`
}

func viewEngagement(e *Engagement, members map[string]portfolioMemberRef, today string) *portfolioEngagementView {
	if e == nil {
		return nil
	}
	v := &portfolioEngagementView{Engagement: *e, Status: engagementStatus(e, today), Unassigned: []string{}}
	if m, ok := members[e.PreparerID]; ok {
		v.Preparer = &m
	} else {
		v.Unassigned = append(v.Unassigned, "preparer")
	}
	if m, ok := members[e.ReviewerID]; ok {
		v.Reviewer = &m
	} else {
		v.Unassigned = append(v.Unassigned, "reviewer")
	}
	if v.Services == nil {
		v.Services = []string{}
	}
	if v.Contacts == nil {
		v.Contacts = []ClientContact{}
	}
	return v
}

type portfolioClientRow struct {
	Entity       Entity                   `json:"client"`
	Stats        entityStatsView          `json:"stats"`
	Engagement   *portfolioEngagementView `json:"engagement"`
	Status       string                   `json:"status"`
	OpenHandoffs int                      `json:"open_handoffs"`
	Active       bool                     `json:"active"`
	// PeriodStatus is the chosen month's data, pack, mapping and checks
	// (GET /clients?period=YYYY-MM; portfolio_period.go).
	PeriodStatus *portfolioPeriodStatus `json:"period_status,omitempty"`
}

func (s *Server) requireConsultant(a *authCtx) *apiError {
	if a.Org.Kind != "consultant" && a.Org.Kind != "karma" {
		return errf(http.StatusNotFound, "not_a_consultant", "client portfolios exist only for a consultant or a Karma vertical desk")
	}
	return nil
}

func (s *Server) handleListClients(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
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
	members, _, err := s.memberRefs(a.Org.ID, a.Org.Kind)
	if err != nil {
		return repoErr(err)
	}
	hs, err := s.repo.ListHandoffs(a.Org.ID)
	if err != nil {
		return repoErr(err)
	}
	today := s.now().Format("2006-01-02")
	rows := []portfolioClientRow{}
	visible := map[string]bool{}
	for _, e := range f.all {
		if e.Kind != "client" || !s.entityAllowed(a, e, f.all, f.locs) {
			continue
		}
		visible[e.ID] = true
		row := portfolioClientRow{Entity: e, Stats: s.statsFor(a, e, f), Active: a.Ctx.EntityID == e.ID}
		if eng, err := s.repo.Engagement(a.Org.ID, e.ID); err == nil {
			row.Engagement = viewEngagement(&eng, members, today)
			row.Status = row.Engagement.Status
		} else {
			row.Status = "no_engagement"
		}
		for _, h := range hs {
			if h.EntityID == e.ID && h.Status == "open" {
				row.OpenHandoffs++
			}
		}
		rows = append(rows, row)
	}
	inbox := []Handoff{}
	for _, h := range hs {
		if h.ToUserID == a.User.ID && h.Status == "open" && visible[h.EntityID] {
			inbox = append(inbox, h)
		}
	}
	// Portfolio totals are aggregated only over the clients listed (authorised).
	tot := map[string]int{"clients": len(rows)}
	for _, r := range rows {
		if r.Stats.OpenReturns != nil {
			tot["open_returns"] += *r.Stats.OpenReturns
			tot["overdue_returns"] += *r.Stats.OverdueReturns
		}
		if r.Stats.MissingFacts != nil {
			tot["missing_facts"] += *r.Stats.MissingFacts
		}
		if r.Status == "active" {
			tot["active_engagements"]++
		}
	}
	rows, next := entityPage(rows, r, func(c portfolioClientRow) string { return c.Entity.ID }, 200, 1000)
	if period != "" {
		s.fillPeriodStatus(a, f, rows, period)
	} else {
		// E2E e683c0d item 5: with no month chosen each client is judged on
		// its own latest month, so the stage reads that month's checks and
		// pack and not the client-wide totals.
		s.fillLatestPeriodStatus(a, f, rows)
	}
	// who an administrator can assign in one step (PUT /clients/{id}/preparer)
	assignable := []portfolioMemberRef{}
	if a.can("client.manage") {
		if _, list, err := s.memberRefs(a.Org.ID, a.Org.Kind); err == nil {
			for _, m := range list {
				if contains(engagementPreparerRoles, m.Role) {
					assignable = append(assignable, m)
				}
			}
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": rows, "next": next, "inbox": inbox, "totals": tot, "active_client_id": a.Ctx.EntityID,
		"returns_available": f.retOK, "services": engagementServices, "assignable_preparers": assignable, "preparer_rule": namedPreparerRule,
		"note": "Totals cover only the clients listed here. A preparer sees the clients their engagement names."})
	return nil
}

type engagementInput struct {
	Scope      string          `json:"scope"`
	Services   []string        `json:"services"`
	StartDate  string          `json:"start_date"`
	EndDate    string          `json:"end_date"`
	Contacts   []ClientContact `json:"client_contacts"`
	PreparerID string          `json:"preparer_id"`
	ReviewerID string          `json:"reviewer_id"`
	Version    int             `json:"version"`
	Note       string          `json:"note"`
}

func (s *Server) normaliseEngagement(a *authCtx, in engagementInput, members map[string]portfolioMemberRef) (Engagement, []string) {
	var errs []string
	var e Engagement
	var ok bool
	if e.Scope, ok = scopeText(in.Scope, 1500); !ok {
		errs = append(errs, "scope must be text (max 1500 characters)")
	}
	seen := map[string]bool{}
	e.Services = []string{}
	for _, sv := range in.Services {
		if !contains(engagementServices, sv) {
			errs = append(errs, "unknown service "+quote(sv)+"; allowed: "+strings.Join(engagementServices, ", "))
			continue
		}
		if !seen[sv] {
			seen[sv] = true
			e.Services = append(e.Services, sv)
		}
	}
	if !validDate(in.StartDate) {
		errs = append(errs, "start_date is required (YYYY-MM-DD)")
	}
	if in.EndDate != "" && !validDate(in.EndDate) {
		errs = append(errs, "end_date must be YYYY-MM-DD")
	}
	if validDate(in.StartDate) && in.EndDate != "" && in.EndDate < in.StartDate {
		errs = append(errs, "end_date must not be before start_date")
	}
	e.StartDate, e.EndDate = in.StartDate, in.EndDate
	if len(in.Contacts) > 10 {
		errs = append(errs, "at most 10 client contacts")
	}
	e.Contacts = []ClientContact{}
	for i, c := range in.Contacts {
		if i >= 10 {
			break
		}
		var x ClientContact
		var ok1, ok2, ok3 bool
		x.Name, ok = cleanText(c.Name, 120)
		x.Role, ok1 = cleanText(c.Role, 120)
		x.Phone, ok2 = cleanText(c.Phone, 40)
		email := strings.TrimSpace(c.Email)
		ok3 = true
		if email != "" {
			email, ok3 = normaliseEmail(email)
		}
		x.Email = email
		if !ok || x.Name == "" {
			errs = append(errs, "each client contact needs a name (max 120 characters)")
			continue
		}
		if !ok1 || !ok2 {
			errs = append(errs, "client contact role and phone must be plain text")
		}
		if !ok3 {
			errs = append(errs, "client contact email "+quote(c.Email)+" is not valid")
		}
		e.Contacts = append(e.Contacts, x)
	}
	if in.PreparerID != "" {
		m, ok := members[in.PreparerID]
		if !ok || !contains(engagementPreparerRoles, m.Role) {
			errs = append(errs, "preparer must be a consultant administrator or consultant preparer of this organisation")
		}
	}
	if in.ReviewerID != "" {
		m, ok := members[in.ReviewerID]
		if !ok || !contains(engagementReviewerRoles, m.Role) {
			errs = append(errs, "reviewer must be a consultant administrator, independent reviewer or client approver of this organisation")
		}
	}
	if in.PreparerID != "" && in.PreparerID == in.ReviewerID {
		errs = append(errs, "the reviewer must be a different person from the preparer (maker-checker)")
	}
	e.PreparerID, e.ReviewerID = in.PreparerID, in.ReviewerID
	if _, ok := cleanText(in.Note, 300); !ok {
		errs = append(errs, "note must be plain text (max 300 characters)")
	}
	return e, errs
}

func diffEngagement(a, b Engagement, members map[string]portfolioMemberRef) []FieldChange {
	name := func(id string) string {
		if m, ok := members[id]; ok {
			return m.Name
		}
		return id
	}
	contacts := func(cs []ClientContact) string {
		var n []string
		for _, c := range cs {
			n = append(n, c.Name)
		}
		return strings.Join(n, ", ")
	}
	var out []FieldChange
	add := func(f, x, y string) {
		if x != y {
			out = append(out, FieldChange{Field: f, From: x, To: y})
		}
	}
	add("engagement.scope", a.Scope, b.Scope)
	add("engagement.services", strings.Join(a.Services, ", "), strings.Join(b.Services, ", "))
	add("engagement.start_date", a.StartDate, b.StartDate)
	add("engagement.end_date", a.EndDate, b.EndDate)
	add("engagement.client_contacts", contacts(a.Contacts), contacts(b.Contacts))
	add("engagement.preparer", name(a.PreparerID), name(b.PreparerID))
	add("engagement.reviewer", name(a.ReviewerID), name(b.ReviewerID))
	return out
}

func (s *Server) handleCreateClient(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	if e := s.requireConsultant(a); e != nil {
		return e
	}
	var in struct {
		entityInput
		Engagement *engagementInput `json:"engagement"`
	}
	if e := decodeJSON(r, &in); e != nil {
		return e
	}
	if _, _, err := s.orgEntities(a.Org.ID); err != nil {
		return repoErr(err)
	}
	in.Kind = "client"
	ent, errs := s.normaliseEntity(a, in.entityInput, Entity{})
	members, _, err := s.memberRefs(a.Org.ID, a.Org.Kind)
	if err != nil {
		return repoErr(err)
	}
	var eng Engagement
	if in.Engagement != nil {
		var e2 []string
		eng, e2 = s.normaliseEngagement(a, *in.Engagement, members)
		errs = append(errs, e2...)
	}
	if len(errs) > 0 {
		return validationErr(errs)
	}
	now := s.now()
	ent.ID, ent.OrgID, ent.Version, ent.CreatedAt, ent.UpdatedAt = newID("ent_"), a.Org.ID, 1, now, now
	ch := EntityChange{ID: newID("ech_"), OrgID: a.Org.ID, EntityID: ent.ID, Version: 1, Action: "created", Changes: diffEntity(Entity{}, ent),
		ActorID: a.User.ID, ActorName: a.User.Name, At: now}
	if err := s.repo.PutEntity(ent, ch, 0); err != nil {
		if errors.Is(err, ErrConflict) {
			return errf(http.StatusConflict, "duplicate_entity", "a client named %q already exists", ent.Name)
		}
		if errors.Is(err, ErrDuplicateCode) {
			return entityErrDupCode
		}
		return repoErr(err)
	}
	if in.Engagement != nil {
		eng.OrgID, eng.EntityID, eng.Version, eng.CreatedAt, eng.UpdatedAt, eng.UpdatedBy = a.Org.ID, ent.ID, 1, now, now, a.User.ID
		ech := EntityChange{ID: newID("ech_"), OrgID: a.Org.ID, EntityID: ent.ID, Version: 1, Action: "engagement_updated",
			Changes: diffEngagement(Engagement{}, eng, members), ActorID: a.User.ID, ActorName: a.User.Name, At: now}
		if err := s.repo.PutEngagement(eng, ech, 0); err != nil {
			return repoErr(err)
		}
	}
	writeJSON(w, http.StatusCreated, map[string]any{"client": ent, "engagement": viewEngagement(engagementPtr(in.Engagement != nil, eng), members, now.Format("2006-01-02"))})
	return nil
}

func engagementPtr(ok bool, e Engagement) *Engagement {
	if !ok {
		return nil
	}
	return &e
}

// clientFromPath resolves a client entity the caller may see (404 otherwise).
func (s *Server) clientFromPath(a *authCtx, id string) (Entity, entityOrgFacts, *apiError) {
	if e := s.requireConsultant(a); e != nil {
		return Entity{}, entityOrgFacts{}, e
	}
	e, f, ae := s.entityFromPath(a, id)
	if ae != nil {
		return e, f, ae
	}
	if e.Kind != "client" {
		return e, f, errNotFoundAPI
	}
	return e, f, nil
}

func (s *Server) handleGetClient(w http.ResponseWriter, r *http.Request, p params, a *authCtx) *apiError {
	ent, f, ae := s.clientFromPath(a, p["id"])
	if ae != nil {
		return ae
	}
	members, list, err := s.memberRefs(a.Org.ID, a.Org.Kind)
	if err != nil {
		return repoErr(err)
	}
	today := s.now().Format("2006-01-02")
	var eng *portfolioEngagementView
	if x, err := s.repo.Engagement(a.Org.ID, ent.ID); err == nil {
		eng = viewEngagement(&x, members, today)
	}
	hs, err := s.repo.ListHandoffs(a.Org.ID)
	if err != nil {
		return repoErr(err)
	}
	mine := []Handoff{}
	for _, h := range hs {
		if h.EntityID == ent.ID {
			mine = append(mine, h)
		}
	}
	in := a.visibleLocs(entityLocations(ent, f.all, f.locs))
	type locRef struct {
		ID    string `json:"id"`
		Name  string `json:"name"`
		State string `json:"state"`
		City  string `json:"city"`
	}
	locs := []locRef{}
	for _, l := range f.locs {
		if in[l.ID] {
			locs = append(locs, locRef{ID: l.ID, Name: l.Name, State: l.State, City: l.City})
		}
	}
	// Members a handoff can go to: anyone but the caller. Whether they can
	// already open this client is shown so the sender knows.
	type target struct {
		portfolioMemberRef
		HasAccess bool `json:"has_access"`
	}
	targets := []target{}
	for _, m := range list {
		if m.ID == a.User.ID {
			continue
		}
		targets = append(targets, target{portfolioMemberRef: m, HasAccess: s.memberCanSee(a, m, ent, eng)})
	}
	hist, _ := s.repo.EntityHistory(a.Org.ID, ent.ID)
	orgReverse(hist)
	hist, _ = entityPage(hist, r, entityChangeID, 50, 50)
	mine, handoffsNext := entityPage(mine, r, func(h Handoff) string { return h.ID }, 50, 50)
	writeJSON(w, http.StatusOK, map[string]any{"client": ent, "stats": s.statsFor(a, ent, f), "engagement": eng,
		"status": func() string {
			if eng == nil {
				return "no_engagement"
			}
			return eng.Status
		}(),
		"handoffs": mine, "handoffs_next": handoffsNext, "members": list, "handoff_targets": targets, "locations": locs, "history": hist,
		"services": engagementServices, "subjects": handoffSubjects, "active": a.Ctx.EntityID == ent.ID,
		"can_manage": a.can("client.manage"), "can_handoff": a.can("client.handoff")})
	return nil
}

// memberCanSee: whether member m can open client ent today (the same rule
// entityAllowed applies to a consultant preparer).
func (s *Server) memberCanSee(a *authCtx, m portfolioMemberRef, ent Entity, eng *portfolioEngagementView) bool {
	if m.Role != "consultant_preparer" {
		_, known := roleTable[m.Role]
		return known
	}
	return eng != nil && (eng.PreparerID == m.ID || eng.ReviewerID == m.ID)
}

func (s *Server) handlePutEngagement(w http.ResponseWriter, r *http.Request, p params, a *authCtx) *apiError {
	ent, _, ae := s.clientFromPath(a, p["id"])
	if ae != nil {
		return ae
	}
	var in engagementInput
	if e := decodeJSON(r, &in); e != nil {
		return e
	}
	members, _, err := s.memberRefs(a.Org.ID, a.Org.Kind)
	if err != nil {
		return repoErr(err)
	}
	eng, errs := s.normaliseEngagement(a, in, members)
	if len(errs) > 0 {
		return validationErr(errs)
	}
	old, err := s.repo.Engagement(a.Org.ID, ent.ID)
	exists := err == nil
	if exists && in.Version <= 0 {
		return validationErr([]string{"version is required (the engagement version you edited)"})
	}
	now := s.now()
	eng.OrgID, eng.EntityID, eng.UpdatedAt, eng.UpdatedBy = a.Org.ID, ent.ID, now, a.User.ID
	eng.Version, eng.CreatedAt = 1, now
	if exists {
		eng.Version, eng.CreatedAt = old.Version+1, old.CreatedAt
		eng.ScopeFileName, eng.ScopeFileType, eng.ScopeFileSize = old.ScopeFileName, old.ScopeFileType, old.ScopeFileSize
	}
	note, _ := cleanText(in.Note, 300)
	ch := EntityChange{ID: newID("ech_"), OrgID: a.Org.ID, EntityID: ent.ID, Version: eng.Version, Action: "engagement_updated",
		Changes: diffEngagement(old, eng, members), Note: note, ActorID: a.User.ID, ActorName: a.User.Name, At: now}
	if err := s.repo.PutEngagement(eng, ch, in.Version); err != nil {
		if errors.Is(err, ErrVersionConflict) {
			return &apiError{Status: http.StatusConflict, Code: "version_conflict", Msg: "someone else changed this engagement; reload and apply your change again",
				Extra: map[string]any{"current_version": old.Version}}
		}
		return repoErr(err)
	}
	writeJSON(w, http.StatusOK, viewEngagement(&eng, members, now.Format("2006-01-02")))
	return nil
}

func (s *Server) handleCreateHandoff(w http.ResponseWriter, r *http.Request, p params, a *authCtx) *apiError {
	ent, _, ae := s.clientFromPath(a, p["id"])
	if ae != nil {
		return ae
	}
	var in struct {
		ToUserID string   `json:"to_user_id"`
		Subject  string   `json:"subject"`
		Subjects []string `json:"subjects"`
		Note     string   `json:"note"`
		AssignAs string   `json:"assign_as"`
	}
	if e := decodeJSON(r, &in); e != nil {
		return e
	}
	members, _, err := s.memberRefs(a.Org.ID, a.Org.Kind)
	if err != nil {
		return repoErr(err)
	}
	var errs []string
	to, ok := members[in.ToUserID]
	if !ok {
		errs = append(errs, "to_user_id must be a member of this organisation")
	} else if to.ID == a.User.ID {
		errs = append(errs, "you cannot hand work off to yourself")
	}
	chosen := in.Subjects
	if len(chosen) == 0 && in.Subject != "" {
		chosen = []string{in.Subject}
	}
	var clean []string
	seen := map[string]bool{}
	for _, s := range chosen {
		if !contains(handoffSubjects, s) || seen[s] {
			continue
		}
		seen[s] = true
		clean = append(clean, s)
	}
	if len(clean) == 0 {
		errs = append(errs, "tick at least one thing to hand off")
	}
	in.Subjects = clean
	in.Subject = strings.Join(clean, ",")
	note, okN := cleanText(in.Note, 600)
	if !okN {
		errs = append(errs, "note must be plain text (max 600 characters)")
	}
	if in.AssignAs != "" && in.AssignAs != "preparer" && in.AssignAs != "reviewer" {
		errs = append(errs, "assign_as must be preparer, reviewer or empty")
	}
	if len(errs) > 0 {
		return validationErr(errs)
	}
	now := s.now()
	var engp *Engagement
	if x, err := s.repo.Engagement(a.Org.ID, ent.ID); err == nil {
		engp = &x
	}
	if in.AssignAs != "" {
		// Changing who is responsible is a delegated assignment: client.manage only.
		if !a.can("client.manage") {
			return errForbidden("client.manage")
		}
		if engp == nil {
			return errf(http.StatusConflict, "no_engagement", "record the engagement before assigning a preparer or reviewer")
		}
		next := *engp
		if in.AssignAs == "preparer" {
			if !contains(engagementPreparerRoles, to.Role) {
				return validationErr([]string{"a preparer must be a consultant administrator or consultant preparer"})
			}
			next.PreparerID = to.ID
		} else {
			if !contains(engagementReviewerRoles, to.Role) {
				return validationErr([]string{"a reviewer must be a consultant administrator, independent reviewer or client approver"})
			}
			next.ReviewerID = to.ID
		}
		if next.PreparerID != "" && next.PreparerID == next.ReviewerID {
			return validationErr([]string{"the reviewer must be a different person from the preparer (maker-checker)"})
		}
		next.Version, next.UpdatedAt, next.UpdatedBy = engp.Version+1, now, a.User.ID
		ch := EntityChange{ID: newID("ech_"), OrgID: a.Org.ID, EntityID: ent.ID, Version: next.Version, Action: "engagement_updated",
			Changes: diffEngagement(*engp, next, members), Note: "Handoff to " + to.Name, ActorID: a.User.ID, ActorName: a.User.Name, At: now}
		if err := s.repo.PutEngagement(next, ch, engp.Version); err != nil {
			if errors.Is(err, ErrVersionConflict) {
				return errf(http.StatusConflict, "version_conflict", "the engagement changed meanwhile; reload and try again")
			}
			return repoErr(err)
		}
		engp = &next
	} else {
		ev := viewEngagement(engp, members, now.Format("2006-01-02"))
		if !s.memberCanSee(a, to, ent, ev) {
			return &apiError{Status: http.StatusUnprocessableEntity, Code: "recipient_no_access",
				Msg: to.Name + " cannot open this client yet; an administrator can hand off with an assignment (preparer or reviewer)"}
		}
	}
	h := Handoff{ID: newID("hof_"), OrgID: a.Org.ID, EntityID: ent.ID, FromUserID: a.User.ID, FromName: a.User.Name,
		ToUserID: to.ID, ToName: to.Name, Subject: in.Subject, Subjects: in.Subjects, Note: note, AssignAs: in.AssignAs, Status: "open", CreatedAt: now}
	if err := s.repo.PutHandoff(h); err != nil {
		return repoErr(err)
	}
	writeJSON(w, http.StatusCreated, h)
	return nil
}

func (s *Server) handleAckHandoff(w http.ResponseWriter, r *http.Request, p params, a *authCtx) *apiError {
	ent, _, ae := s.clientFromPath(a, p["id"])
	if ae != nil {
		return ae
	}
	hs, err := s.repo.ListHandoffs(a.Org.ID)
	if err != nil {
		return repoErr(err)
	}
	for _, h := range hs {
		if h.ID != p["hid"] || h.EntityID != ent.ID {
			continue
		}
		if h.ToUserID != a.User.ID {
			return errf(http.StatusForbidden, "not_recipient", "only the person this handoff was sent to can acknowledge it")
		}
		if h.Status == "acknowledged" {
			writeJSON(w, http.StatusOK, h)
			return nil
		}
		now := s.now()
		h.Status, h.AcknowledgedAt = "acknowledged", &now
		if err := s.repo.PutHandoff(h); err != nil {
			return repoErr(err)
		}
		writeJSON(w, http.StatusOK, h)
		return nil
	}
	return errNotFoundAPI
}

func (s *Server) handleListHandoffs(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	if e := s.requireConsultant(a); e != nil {
		return e
	}
	all, locs, err := s.orgEntities(a.Org.ID)
	if err != nil {
		return repoErr(err)
	}
	names := map[string]string{}
	for _, e := range all {
		if e.Kind == "client" && s.entityAllowed(a, e, all, locs) {
			names[e.ID] = e.Name
		}
	}
	hs, err := s.repo.ListHandoffs(a.Org.ID)
	if err != nil {
		return repoErr(err)
	}
	type row struct {
		Handoff
		ClientName string `json:"client_name"`
	}
	out := []row{}
	for _, h := range hs {
		if n, ok := names[h.EntityID]; ok && (h.ToUserID == a.User.ID || h.FromUserID == a.User.ID) {
			out = append(out, row{Handoff: h, ClientName: n})
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].CreatedAt.After(out[j].CreatedAt) })
	out, next := entityPage(out, r, func(x row) string { return x.ID }, 100, 500)
	writeJSON(w, http.StatusOK, map[string]any{"items": out, "next": next})
	return nil
}

// handlePutClientPreparer is the one-step "Assign preparer" action: it names
// the responsible preparer on the client's engagement and changes nothing
// else. A client without an engagement gets one starting today. One preparer
// may be named on any number of clients (namedPreparerRule, entities.go).
func (s *Server) handlePutClientPreparer(w http.ResponseWriter, r *http.Request, p params, a *authCtx) *apiError {
	ent, _, ae := s.clientFromPath(a, p["id"])
	if ae != nil {
		return ae
	}
	var in struct {
		PreparerID string `json:"preparer_id"`
	}
	if e := decodeJSON(r, &in); e != nil {
		return e
	}
	members, _, err := s.memberRefs(a.Org.ID, a.Org.Kind)
	if err != nil {
		return repoErr(err)
	}
	if in.PreparerID != "" {
		if m, ok := members[in.PreparerID]; !ok || !contains(engagementPreparerRoles, m.Role) {
			return validationErr([]string{"preparer must be a consultant administrator or consultant preparer of this organisation"})
		}
	}
	now := s.now()
	old, err := s.repo.Engagement(a.Org.ID, ent.ID)
	exists := err == nil
	eng := Engagement{OrgID: a.Org.ID, EntityID: ent.ID, Services: []string{}, Contacts: []ClientContact{}, StartDate: now.Format("2006-01-02"), Version: 1, CreatedAt: now}
	expect := 0
	if exists {
		eng = old
		eng.Version, expect = old.Version+1, old.Version
	}
	if in.PreparerID != "" && in.PreparerID == eng.ReviewerID {
		return validationErr([]string{"the reviewer must be a different person from the preparer (maker-checker)"})
	}
	eng.PreparerID, eng.UpdatedAt, eng.UpdatedBy = in.PreparerID, now, a.User.ID
	ch := EntityChange{ID: newID("ech_"), OrgID: a.Org.ID, EntityID: ent.ID, Version: eng.Version, Action: "engagement_updated",
		Changes: diffEngagement(old, eng, members), Note: "preparer assigned", ActorID: a.User.ID, ActorName: a.User.Name, At: now}
	if err := s.repo.PutEngagement(eng, ch, expect); err != nil {
		if errors.Is(err, ErrVersionConflict) {
			return &apiError{Status: http.StatusConflict, Code: "version_conflict", Msg: "someone else changed this engagement; reload and try again"}
		}
		return repoErr(err)
	}
	writeJSON(w, http.StatusOK, viewEngagement(&eng, members, now.Format("2006-01-02")))
	return nil
}
