// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

// Phase 2, workstream A: legal entities (ORG01 companies and group, ORG02
// company profile and history), the persisted header work context
// (GET/PUT /me/context) and the location scope it imposes on every list.
//
// Entities: every tenant org has one default entity (its own legal
// identity; created by migration for existing orgs, with all existing
// locations assigned to it). Company tenants add group companies; consultant
// tenants add one entity per client (kind client, CON01/CON02); contractor
// tenants keep their own employer entity and model principal employers as
// contracts (CTR01/CTR02). Each change appends an EntityChange: the history
// is append-only and an update never rewrites an earlier entry.
//
// Work context: the active entity, an optional narrower location scope and
// the processing period, stored per user. authenticate() narrows
// authCtx.LocationIDs to the active entity's locations, so every handler
// that already filters by a.inScope (locations, datasets, bundles, returns,
// notices, validation, applicability) shows only that entity's work. In a
// consultant org no client means no scoped data at all, and scoped work is
// refused with 409 client_required (contextGate, called by the router).

import (
	"errors"
	"fmt"
	"log"
	"net/http"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"interim-registers/workforce"
)

func (s *Server) registerOrgRoutes() {
	rt := s.router
	rt.addCap("GET", "/me/context", "workspace.read", s.handleGetContext)
	rt.addCap("PUT", "/me/context", "context.set", s.handlePutContext)
	rt.addCap("GET", "/entities", "organization.read", s.handleListEntities)
	rt.addCap("POST", "/entities", "organization.manage", s.handleCreateEntity)
	rt.addCap("GET", "/entities/{id}", "organization.read", s.handleGetEntity)
	rt.addCap("PUT", "/entities/{id}", "organization.manage", s.handleUpdateEntity)
	rt.addCap("DELETE", "/entities/{id}", "organization.manage", s.handleDeleteEntity)
	rt.addCap("GET", "/entities/{id}/history", "organization.read", s.handleEntityHistory)
	s.registerPortfolioRoutes()
	s.registerEngagementRoutes() // engagement_api.go
	s.registerContractRoutes()
	s.registerOnboardingRoutes()
	if err := s.migrateEntities(); err != nil {
		// Not fatal: entities are also ensured lazily per org.
		log.Printf("platform: entity migration: %v", err)
	}
}

// migrateEntities gives every org its default entity and assigns
// locations without one to it.
func (s *Server) migrateEntities() error {
	orgs, err := s.repo.ListOrgs()
	if err != nil {
		return fmt.Errorf("list orgs for entity migration: %w", err)
	}
	for _, o := range orgs {
		if _, err := s.repo.EnsureDefaultEntity(o, s.now()); err != nil {
			return fmt.Errorf("default entity for org %s: %w", o.ID, err)
		}
	}
	return nil
}

// ---------- validation ----------

var (
	entityLegalForms = []string{"private_limited", "public_limited", "llp", "partnership", "proprietorship", "trust", "society", "government", "other"}
	entityKindList   = []string{"company", "client", "employer"}
	entityPANRe      = regexp.MustCompile(`^[A-Z]{5}[0-9]{4}[A-Z]$`)
	entityCINRe      = regexp.MustCompile(`^[LU][0-9]{5}[A-Z]{2}[0-9]{4}[A-Z]{3}[0-9]{6}$`)
	entityCodeRe     = regexp.MustCompile(`^[A-Z0-9][A-Z0-9_-]{1,19}$`)
	entityGSTINRe    = regexp.MustCompile(`^[0-9]{2}[A-Z]{5}[0-9]{4}[A-Z][1-9A-Z]Z[0-9A-Z]$`)
	// entity registrations: the location keys plus the company-level ones
	// of CL-COMP-02 (CLRA principal-employer registration, BOCW cess).
	entityRegistrationKeys = append(append([]string{}, registrationKeys...), "clra_pe_registration", "bocw_cess")
	entityFields           = []string{"name", "code", "common_name", "gstin", "signatory_name", "signatory_designation", "kind", "legal_form", "pan_masked", "cin", "group_name", "parent_entity_id", "address", "state", "industry", "status"}
)

// entityMaskPAN keeps only the last four characters of a PAN.
func entityMaskPAN(p string) string {
	p = strings.ToUpper(strings.TrimSpace(p))
	if len(p) < 4 {
		return ""
	}
	return "XXXXXX" + p[len(p)-4:]
}

// entityInput is the create/update body. PAN is accepted in full and only
// ever stored masked.
type entityInput struct {
	Kind           string            `json:"kind"`
	Name           string            `json:"name"`
	Code           string            `json:"code"`
	CommonName     string            `json:"common_name"`
	GSTIN          string            `json:"gstin"`
	SignatoryName  string            `json:"signatory_name"`
	SignatoryDesig string            `json:"signatory_designation"`
	LegalForm      string            `json:"legal_form"`
	PAN            string            `json:"pan"`
	PANMasked      string            `json:"pan_masked"`
	CIN            string            `json:"cin"`
	GroupName      string            `json:"group_name"`
	ParentEntityID string            `json:"parent_entity_id"`
	Registrations  map[string]string `json:"registrations"`
	Address        string            `json:"address"`
	State          string            `json:"state"`
	Industry       string            `json:"industry"`
	Status         string            `json:"status"`
	Version        int               `json:"version"`
	EffectiveFrom  string            `json:"effective_from"`
	Note           string            `json:"note"`
}

// allowedEntityKind: which kinds an org of this kind may create.
func allowedEntityKind(orgKind string) string {
	switch orgKind {
	case "consultant":
		return "client"
	case "contractor":
		return "employer"
	}
	return "company"
}

// normaliseEntity validates in onto base (the stored entity for updates).
func (s *Server) normaliseEntity(a *authCtx, in entityInput, base Entity) (Entity, []string) {
	var errs []string
	e := base
	var ok bool
	if e.Name, ok = cleanText(in.Name, 160); !ok || e.Name == "" {
		errs = append(errs, "name is required (max 160 characters)")
	}
	switch code := strings.ToUpper(strings.TrimSpace(in.Code)); {
	case code == "" && !base.IsDefault:
		errs = append(errs, "company code is required (2 to 20 letters, digits, - or _)")
	case code != "" && !entityCodeRe.MatchString(code):
		errs = append(errs, "company code must be 2 to 20 letters, digits, - or _")
	default:
		e.Code = code
	}
	if g := strings.ToUpper(strings.TrimSpace(in.GSTIN)); g != "" && !entityGSTINRe.MatchString(g) {
		errs = append(errs, "GSTIN format invalid.")
	} else {
		e.GSTIN = g
	}
	if base.ID == "" {
		k := in.Kind
		if k == "" {
			k = allowedEntityKind(a.Org.Kind)
		}
		if !contains(entityKindList, k) || k != allowedEntityKind(a.Org.Kind) {
			errs = append(errs, "kind must be "+quote(allowedEntityKind(a.Org.Kind))+" in this organisation")
		}
		e.Kind = k
	}
	if in.LegalForm != "" && !contains(entityLegalForms, in.LegalForm) {
		errs = append(errs, "legal_form must be one of "+strings.Join(entityLegalForms, ", "))
	}
	e.LegalForm = in.LegalForm
	switch pan := strings.ToUpper(strings.TrimSpace(in.PAN)); {
	case pan != "" && !entityPANRe.MatchString(pan):
		errs = append(errs, "pan must be 10 characters: five letters, four digits, one letter (it is stored masked)")
	case pan != "":
		e.PANMasked = entityMaskPAN(pan)
	case in.PANMasked == "":
		e.PANMasked = ""
	case in.PANMasked != base.PANMasked:
		errs = append(errs, "pan_masked cannot be edited; send pan to replace it")
	}
	if c := strings.ToUpper(strings.TrimSpace(in.CIN)); c != "" && !entityCINRe.MatchString(c) {
		errs = append(errs, "cin must be the 21-character corporate identity number")
	} else {
		e.CIN = c
	}
	for _, f := range []struct {
		dst *string
		v   string
		max int
	}{{&e.GroupName, in.GroupName, 160}, {&e.Address, in.Address, 300}, {&e.Industry, in.Industry, 160},
		{&e.CommonName, in.CommonName, 80}, {&e.SignatoryName, in.SignatoryName, 120}, {&e.SignatoryDesig, in.SignatoryDesig, 120}} {
		v, ok := cleanText(f.v, f.max)
		if !ok {
			errs = append(errs, "text fields must be plain text")
			break
		}
		*f.dst = v
	}
	e.State = ""
	if strings.TrimSpace(in.State) != "" {
		if st, ok := canonicalState(in.State); ok {
			e.State = st
		} else {
			errs = append(errs, "state must be an Indian state or union territory")
		}
	}
	switch in.Status {
	case "":
		if e.Status == "" {
			e.Status = "active"
		}
	case "active", "inactive":
		e.Status = in.Status
		if base.IsDefault && in.Status == "inactive" {
			errs = append(errs, "the organisation's own entity cannot be made inactive")
		}
	default:
		errs = append(errs, "status must be active or inactive")
	}
	e.Registrations = map[string]string{}
	for k, v := range in.Registrations {
		if !contains(entityRegistrationKeys, k) {
			errs = append(errs, "unknown registration key "+quote(k)+"; allowed: "+strings.Join(entityRegistrationKeys, ", "))
			continue
		}
		v, ok := cleanText(v, 80)
		if !ok {
			errs = append(errs, "registration values must be plain text (max 80 characters)")
			continue
		}
		if v != "" {
			e.Registrations[k] = v
		}
	}
	e.ParentEntityID = ""
	if p := strings.TrimSpace(in.ParentEntityID); p != "" {
		if p == base.ID && base.ID != "" {
			errs = append(errs, "an entity cannot be its own parent")
		} else if all, err := s.repo.ListEntities(a.Org.ID); err == nil {
			byID := map[string]Entity{}
			for _, x := range all {
				byID[x.ID] = x
			}
			if _, ok := byID[p]; !ok {
				errs = append(errs, "parent_entity_id is not an entity of this organisation")
			} else {
				// no cycles: walking up from the parent must not reach e
				seen := map[string]bool{}
				for cur := p; cur != ""; cur = byID[cur].ParentEntityID {
					if cur == base.ID || seen[cur] {
						errs = append(errs, "that parent would create a cycle in the group structure")
						break
					}
					seen[cur] = true
				}
				e.ParentEntityID = p
			}
		}
	}
	if in.EffectiveFrom != "" && !validDate(in.EffectiveFrom) {
		errs = append(errs, "effective_from must be a date YYYY-MM-DD")
	}
	if _, ok := cleanText(in.Note, 300); !ok {
		errs = append(errs, "note must be plain text (max 300 characters)")
	}
	return e, errs
}

// diffEntity lists changed fields, registrations as registrations.<key>.
func diffEntity(a, b Entity) []FieldChange {
	val := func(e Entity, f string) string {
		switch f {
		case "name":
			return e.Name
		case "code":
			return e.Code
		case "common_name":
			return e.CommonName
		case "gstin":
			return e.GSTIN
		case "signatory_name":
			return e.SignatoryName
		case "signatory_designation":
			return e.SignatoryDesig
		case "kind":
			return e.Kind
		case "legal_form":
			return e.LegalForm
		case "pan_masked":
			return e.PANMasked
		case "cin":
			return e.CIN
		case "group_name":
			return e.GroupName
		case "parent_entity_id":
			return e.ParentEntityID
		case "address":
			return e.Address
		case "state":
			return e.State
		case "industry":
			return e.Industry
		case "status":
			return e.Status
		}
		return ""
	}
	var out []FieldChange
	for _, f := range entityFields {
		if x, y := val(a, f), val(b, f); x != y {
			out = append(out, FieldChange{Field: f, From: x, To: y})
		}
	}
	keys := map[string]bool{}
	for k := range a.Registrations {
		keys[k] = true
	}
	for k := range b.Registrations {
		keys[k] = true
	}
	for _, k := range sortedKeys(keys) {
		if a.Registrations[k] != b.Registrations[k] {
			out = append(out, FieldChange{Field: "registrations." + k, From: a.Registrations[k], To: b.Registrations[k]})
		}
	}
	return out
}

// ---------- access ----------

// entityLocations returns the locations of e and of its descendants. A
// location without an entity belongs to the default entity.
func entityLocations(e Entity, all []Entity, locs []workforce.Location) []workforce.Location {
	ids := map[string]bool{e.ID: true}
	for changed := true; changed; {
		changed = false
		for _, x := range all {
			if !ids[x.ID] && ids[x.ParentEntityID] {
				ids[x.ID], changed = true, true
			}
		}
	}
	out := []workforce.Location{}
	for _, l := range locs {
		if ids[l.EntityID] || (l.EntityID == "" && e.IsDefault) {
			out = append(out, l)
		}
	}
	return out
}

// namedPreparerRule is the visibility rule for a consultant preparer, shown
// to users in the not_assigned error and on the client screens: a consultant
// preparer sees and works only on the clients whose engagement names them as
// preparer or reviewer. An administrator assigns them with "Assign preparer"
// on the client (PUT /clients/{id}/preparer); one preparer may be named on
// any number of clients.
const namedPreparerRule = "A consultant preparer works only on clients whose engagement names them as preparer or reviewer. Ask an administrator to assign you to this client (Clients → Assign preparer)."

// errNotAssigned answers a consultant preparer who picked a client that
// does not name them, instead of a bare "choose a client" or "not found".
func errNotAssigned(clientID string) *apiError {
	return &apiError{Status: http.StatusForbidden, Code: "not_assigned", Msg: namedPreparerRule, Extra: map[string]any{"client_id": clientID}}
}

// entityAllowed: a consultant preparer sees only clients whose engagement
// names them (preparer or reviewer) — namedPreparerRule; a location-scoped
// role sees entities holding at least one of its locations. Everyone else
// sees every entity of their org.
func (s *Server) entityAllowed(a *authCtx, e Entity, all []Entity, locs []workforce.Location) bool {
	if e.OrgID != a.Org.ID {
		return false
	}
	if a.Role.ID == "consultant_preparer" && e.Kind == "client" && !s.preparerClients(a)[e.ID] {
		return false
	}
	if a.Role.Admin {
		return true
	}
	if a.Role.Scoped {
		for _, l := range entityLocations(e, all, locs) {
			if contains(a.roleLocs, l.ID) {
				return true
			}
		}
		return false
	}
	return true
}

// preparerClients is the set of clients whose engagement names the caller
// as preparer or reviewer, loaded once per request so list screens do not
// read one engagement per client.
func (s *Server) preparerClients(a *authCtx) map[string]bool {
	if a.clientAccess != nil {
		return a.clientAccess
	}
	a.clientAccess = map[string]bool{}
	engs, err := s.repo.ListEngagements(a.Org.ID)
	if err != nil {
		return a.clientAccess // fail closed: no client is visible
	}
	for _, e := range engs {
		if e.PreparerID == a.User.ID || e.ReviewerID == a.User.ID {
			a.clientAccess[e.EntityID] = true
		}
	}
	return a.clientAccess
}

// orgEntities ensures the default entity exists and returns every entity
// of the org with every location.
func (s *Server) orgEntities(orgID string) ([]Entity, []workforce.Location, error) {
	all, err := s.repo.ListEntities(orgID)
	if err != nil {
		return nil, nil, err
	}
	hasDefault := false
	for _, e := range all {
		hasDefault = hasDefault || e.IsDefault
	}
	if !hasDefault {
		o, err := s.repo.Org(orgID)
		if err != nil {
			return nil, nil, err
		}
		if _, err := s.repo.EnsureDefaultEntity(o, s.now()); err != nil {
			return nil, nil, err
		}
		if all, err = s.repo.ListEntities(orgID); err != nil {
			return nil, nil, err
		}
	}
	locs, err := s.repo.ListLocations(orgID)
	return all, locs, err
}

func (s *Server) defaultEntity(orgID string) (Entity, error) {
	all, _, err := s.orgEntities(orgID)
	if err != nil {
		return Entity{}, err
	}
	for _, e := range all {
		if e.IsDefault {
			return e, nil
		}
	}
	return Entity{}, ErrNotFound
}

// portfolioDesk is an organisation that keeps many clients and must pick one
// before a run. A consultant always does. A Karma org does only for a role
// that holds the client portfolio (the vertical head), so a service operator
// is not blocked.
func portfolioDesk(a *authCtx) bool {
	if a == nil {
		return false
	}
	if a.Org.Kind == "consultant" {
		return true
	}
	return a.Org.Kind == "karma" && a.can("client.read")
}

// clientHeader names the client (entity id) a browser tab works on.
const clientHeader = "X-Records-Client"

// applyWorkContext narrows the caller's location scope to the active
// entity (called by authenticate for every signed-in request).
//
// The context is per session, not per user: each sign-in keeps its own
// active client, and a tab that names a client in X-Records-Client works on
// that client whatever another tab chose. A session that has not stored a
// context of its own (one started before contexts were kept per session)
// reads the user's last choice.
func (s *Server) applyWorkContext(a *authCtx) {
	a.roleLocs = append([]string(nil), a.LocationIDs...)
	ctx, ok, _ := s.repo.SessionWorkContext(a.Org.ID, a.User.ID, a.Session.Hash)
	if !ok {
		ctx, _ = s.repo.WorkContext(a.Org.ID, a.User.ID)
	}
	if a.tabEntitySet && a.tabEntity != ctx.EntityID {
		// The tab's own client; the stored location narrowing belongs to
		// another client, so the whole client is in scope.
		ctx.EntityID, ctx.LocationIDs = a.tabEntity, nil
	}
	desk := portfolioDesk(a)
	var active *Entity
	var all []Entity
	var locs []workforce.Location
	if ctx.EntityID != "" {
		if e, err := s.repo.Entity(a.Org.ID, ctx.EntityID); err == nil {
			all, _ = s.repo.ListEntities(a.Org.ID)
			locs, _ = s.repo.ListLocations(a.Org.ID)
			if s.entityAllowed(a, e, all, locs) && !(desk && e.Kind != "client") && e.Status != "inactive" {
				active = &e
			} else if a.Role.ID == "consultant_preparer" && e.Kind == "client" && e.OrgID == a.Org.ID && !s.preparerClients(a)[e.ID] {
				a.notAssigned = e.ID
			}
		} else if a.tabEntitySet && a.tabEntity != "" && errors.Is(err, ErrNotFound) {
			a.unknownClient = true
		}
	}
	if active == nil {
		ctx.EntityID, ctx.LocationIDs = "", nil
		a.Ctx = ctx
		if desk {
			a.needsClient = true
			a.LocationIDs = []string{"(none)"}
		}
		return
	}
	a.Ctx, a.activeEntity = ctx, active
	var ids []string
	for _, l := range entityLocations(*active, all, locs) {
		if (len(ctx.LocationIDs) == 0 || contains(ctx.LocationIDs, l.ID)) && (!a.Role.Scoped || contains(a.roleLocs, l.ID)) {
			ids = append(ids, l.ID)
		}
	}
	if len(ids) == 0 {
		ids = []string{"(none)"}
	}
	a.LocationIDs = ids
}

// entityClientGatedCaps are the scoped-work capabilities a consultant may use
// only with a client chosen (MENU_CONFIG: "client mandatory before scoped
// source work").
var entityClientGatedCaps = map[string]bool{"source.write": true, "validation.run": true, "output.create": true, "return.write": true,
	"dataset.delete": true, "location.manage": true, "applicability.read": true}

// contextGate is called by the router after the capability check.
func (s *Server) contextGate(capability string, a *authCtx) *apiError {
	if e := s.tabClientGate(capability, a); e != nil { // tab_client.go
		return e
	}
	if a != nil && a.needsClient && a.notAssigned != "" && entityClientGatedCaps[capability] {
		return errNotAssigned(a.notAssigned)
	}
	if a != nil && a.needsClient && entityClientGatedCaps[capability] {
		return &apiError{Status: http.StatusConflict, Code: "client_required", Msg: "choose a client before working on client data"}
	}
	return nil
}

// roleScopedOnly reports whether the caller's own role is location-scoped
// (as opposed to a scope narrowed by the work context).
func (a *authCtx) roleScopedOnly() bool { return a != nil && a.Role.Scoped }

// contextEntityID is the entity new locations are created in: the active
// entity, or the default entity.
func (s *Server) contextEntityID(a *authCtx) string {
	if a.activeEntity != nil {
		return a.activeEntity.ID
	}
	if e, err := s.defaultEntity(a.Org.ID); err == nil {
		return e.ID
	}
	return ""
}

// inContextEntity copies locations into the caller's active (or default)
// entity, for code paths that create a fixed set (the demo company).
func (s *Server) inContextEntity(a *authCtx, want []workforce.Location) []workforce.Location {
	id := s.contextEntityID(a)
	out := make([]workforce.Location, len(want))
	for i, l := range want {
		l.EntityID = id
		out[i] = l
	}
	return out
}

// assignLocationEntity sets l.EntityID for a create (old nil) or an update:
// an explicit entity must be one of the org's entities the caller may see;
// otherwise an update keeps the stored entity and a create uses the active
// (or default) entity.
func (s *Server) assignLocationEntity(a *authCtx, l *workforce.Location, old *workforce.Location) *apiError {
	if l.EntityID != "" {
		e, err := s.repo.Entity(a.Org.ID, l.EntityID)
		if err != nil {
			return validationErr([]string{"entity_id is not an entity of this organisation"})
		}
		all, locs, _ := s.orgEntities(a.Org.ID)
		if !s.entityAllowed(a, e, all, locs) {
			return validationErr([]string{"entity_id is not an entity you can manage"})
		}
		return nil
	}
	if old != nil && old.EntityID != "" {
		l.EntityID = old.EntityID
		return nil
	}
	l.EntityID = s.contextEntityID(a)
	return nil
}

// employerOrg is the org identity printed on outputs for a location: the
// location's legal entity when it is not the tenant's own (a group company
// or a consultant's client), so each output keeps its employer identity.
func (s *Server) employerOrg(org workforce.Org, loc workforce.Location) workforce.Org {
	if loc.EntityID == "" {
		return org
	}
	e, err := s.repo.Entity(org.ID, loc.EntityID)
	if err != nil || e.IsDefault {
		return org
	}
	org.Name = e.Name
	org.PAN = ""
	return org
}

// locationEntity is the legal entity of a location: its own entity, else
// the organisation's default entity. ok is false when neither is stored.
func (s *Server) locationEntity(orgID string, loc workforce.Location) (Entity, bool) {
	if loc.EntityID != "" {
		if e, err := s.repo.Entity(orgID, loc.EntityID); err == nil {
			return e, true
		}
	}
	ents, err := s.repo.ListEntities(orgID)
	if err != nil {
		return Entity{}, false
	}
	for _, e := range ents {
		if e.IsDefault {
			return e, true
		}
	}
	return Entity{}, false
}

// signatoryFor is the company signatory printed under the employer's
// signature line (team gaps item 8, D7). Blank fields stay blank.
func (s *Server) signatoryFor(orgID string, loc workforce.Location) *workforce.Signatory {
	e, _ := s.locationEntity(orgID, loc)
	return &workforce.Signatory{Name: e.SignatoryName, Designation: e.SignatoryDesig}
}

// ---------- views ----------

type entityStatsView struct {
	Locations      int              `json:"locations"`
	Employees      int              `json:"employees"`
	EmployeesFrom  string           `json:"employees_dataset_id,omitempty"`
	OpenReturns    *int             `json:"open_returns"`
	OverdueReturns *int             `json:"overdue_returns"`
	NextDue        *entityNextDue   `json:"next_due"`
	Children       int              `json:"children"`
	LastBundle     *entityBundleRef `json:"last_bundle"`
	MissingFacts   *int             `json:"missing_facts"`
	// DatasetPeriods are the wage months on the dataset the employee count
	// came from. The portfolio uses them to say whether a month is uploaded.
	DatasetPeriods []string `json:"dataset_periods,omitempty"`
}

type entityNextDue struct {
	ID           string `json:"id"`
	Obligation   string `json:"obligation"`
	DueDate      string `json:"due_date"`
	Status       string `json:"status"`
	LocationName string `json:"location_name"`
	Period       string `json:"period"`
}

type entityBundleRef struct {
	ID         string    `json:"id"`
	Status     string    `json:"status"`
	Done       int       `json:"done"`
	Total      int       `json:"total"`
	CreatedAt  time.Time `json:"created_at"`
	PeriodFrom string    `json:"period_from,omitempty"`
	PeriodTo   string    `json:"period_to,omitempty"`
	// Downloaded is true once the ZIP for this pack has been fetched.
	// The portfolio uses it to tell "registers ready" from "done".
	Downloaded bool `json:"downloaded"`
}

// entityBundleRefFrom is the portfolio and company summary of one bundle.
// Period and the download flag travel with the summary so a client list can
// say what is still waiting without a second copy of that rule on the server.
func entityBundleRefFrom(b Bundle) *entityBundleRef {
	return &entityBundleRef{
		ID: b.ID, Status: b.Status, Done: b.Done, Total: b.Total, CreatedAt: b.CreatedAt,
		PeriodFrom: b.Request.PeriodFrom, PeriodTo: b.Request.PeriodTo, Downloaded: b.Downloaded,
	}
}

type entityView struct {
	Entity
	Stats entityStatsView `json:"stats"`
}

// entityOrgFacts are the org-wide inputs the per-entity statistics are cut from.
type entityOrgFacts struct {
	all      []Entity
	locs     []workforce.Location
	datasets []workforce.Dataset // newest first
	bundles  []Bundle            // newest first
	returns  []workforce.ReturnDue
	retOK    bool
}

func (s *Server) loadOrgFacts(a *authCtx) (entityOrgFacts, error) {
	var f entityOrgFacts
	var err error
	if f.all, f.locs, err = s.orgEntities(a.Org.ID); err != nil {
		return f, err
	}
	if f.datasets, err = s.repo.ListDatasets(a.Org.ID); err != nil {
		return f, err
	}
	sort.SliceStable(f.datasets, func(i, j int) bool { return f.datasets[i].CreatedAt.After(f.datasets[j].CreatedAt) })
	if f.bundles, err = s.repo.ListBundles(a.Org.ID); err != nil {
		return f, err
	}
	now := s.now()
	if orgTestItems, _, e := s.calendar(a.Org.ID, now.AddDate(0, -3, 0).Format("2006-01"), now.AddDate(0, 2, 0).Format("2006-01")); e == nil {
		f.returns, f.retOK = orgTestItems, true
	}
	return f, nil
}

// visibleLocs: the entity's locations the caller's role may see (the work
// context does not hide entities from ORG01; it only scopes work lists).
func (a *authCtx) visibleLocs(locs []workforce.Location) map[string]bool {
	in := map[string]bool{}
	for _, l := range locs {
		if !a.Role.Scoped || contains(a.roleLocs, l.ID) {
			in[l.ID] = true
		}
	}
	return in
}

func (s *Server) statsFor(a *authCtx, e Entity, f entityOrgFacts) entityStatsView {
	in := a.visibleLocs(entityLocations(e, f.all, f.locs))
	st := entityStatsView{Locations: len(in)}
	for _, x := range f.all {
		if x.ParentEntityID == e.ID {
			st.Children++
		}
	}
	for _, d := range f.datasets {
		n := 0
		for _, emp := range d.Employees {
			if in[emp.LocationID] {
				n++
			}
		}
		if n > 0 {
			st.Employees, st.EmployeesFrom = n, d.ID
			st.DatasetPeriods = append([]string(nil), d.Periods...)
			break
		}
	}
	if f.retOK {
		open, overdue := 0, 0
		var next *entityNextDue
		for _, r := range f.returns {
			if !in[r.LocationID] || (r.Status != "due" && r.Status != "overdue") {
				continue
			}
			open++
			if r.Status == "overdue" {
				overdue++
			}
			if next == nil || r.DueDate < next.DueDate {
				next = &entityNextDue{ID: r.ID, Obligation: r.Obligation, DueDate: r.DueDate, Status: r.Status, LocationName: r.LocationName, Period: r.Period}
			}
		}
		st.OpenReturns, st.OverdueReturns, st.NextDue = &open, &overdue, next
	}
	if len(in) > 0 {
		for _, b := range f.bundles {
			if entityBundleWithin(b, in) {
				st.LastBundle = entityBundleRefFrom(b)
				if b.Status == "done" || b.Status == "partial" {
					m := 0
					for _, it := range b.Items {
						m += it.MissingCount
					}
					st.MissingFacts = &m
				}
				break
			}
		}
	}
	return st
}

// entityBundleWithin: every location of the bundle is in the set.
func entityBundleWithin(b Bundle, in map[string]bool) bool {
	ids := b.Request.LocationIDs
	if len(ids) == 0 {
		for _, it := range b.Items {
			ids = append(ids, it.LocationID)
		}
	}
	if len(ids) == 0 {
		return false
	}
	for _, id := range ids {
		if !in[id] {
			return false
		}
	}
	return true
}

// entityFromPathLite resolves an entity the caller may see without the
// per-entity statistics (datasets, bundles, returns calendar): for
// handlers that only need the entity and its locations.
func (s *Server) entityFromPathLite(a *authCtx, id string) (Entity, entityOrgFacts, *apiError) {
	var f entityOrgFacts
	var err error
	if f.all, f.locs, err = s.orgEntities(a.Org.ID); err != nil {
		return Entity{}, f, repoErr(err)
	}
	for _, e := range f.all {
		if e.ID == id {
			if !s.entityAllowed(a, e, f.all, f.locs) {
				return Entity{}, f, errNotFoundAPI
			}
			return e, f, nil
		}
	}
	return Entity{}, f, errNotFoundAPI
}

func (s *Server) entityFromPath(a *authCtx, id string) (Entity, entityOrgFacts, *apiError) {
	f, err := s.loadOrgFacts(a)
	if err != nil {
		return Entity{}, f, repoErr(err)
	}
	for _, e := range f.all {
		if e.ID == id {
			if !s.entityAllowed(a, e, f.all, f.locs) {
				return Entity{}, f, errNotFoundAPI
			}
			return e, f, nil
		}
	}
	return Entity{}, f, errNotFoundAPI
}

// entityPage cuts an ordered list for keyset paging: the items after the
// one whose id is ?after=, at most ?limit= (default def, capped at max).
// next is the id to pass as after for the following page, or "".
func entityPage[T any](items []T, r *http.Request, id func(T) string, def, max int) ([]T, string) {
	limit := def
	if v, err := strconv.Atoi(r.URL.Query().Get("limit")); err == nil && v > 0 {
		limit = min(v, max)
	}
	if after := r.URL.Query().Get("after"); after != "" {
		for i, x := range items {
			if id(x) == after {
				items = items[i+1:]
				break
			}
		}
	}
	if len(items) > limit {
		return items[:limit], id(items[limit-1])
	}
	return items, ""
}

func entityChangeID(c EntityChange) string { return c.ID }

var entityErrDupCode = &apiError{Status: http.StatusConflict, Code: "duplicate_code", Msg: "Company code already exists."}

// ---------- handlers: entities ----------

func (s *Server) handleListEntities(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	f, err := s.loadOrgFacts(a)
	if err != nil {
		return repoErr(err)
	}
	out := []entityView{}
	defaultID := ""
	for _, e := range f.all {
		if e.IsDefault {
			defaultID = e.ID
		}
		if s.entityAllowed(a, e, f.all, f.locs) {
			out = append(out, entityView{Entity: e, Stats: s.statsFor(a, e, f)})
		}
	}
	out, next := entityPage(out, r, func(v entityView) string { return v.ID }, 200, 1000)
	writeJSON(w, http.StatusOK, map[string]any{"items": out, "next": next, "default_entity_id": defaultID, "active_entity_id": a.Ctx.EntityID,
		"entity_kind": allowedEntityKind(a.Org.Kind), "legal_forms": entityLegalForms, "registration_keys": entityRegistrationKeys,
		"returns_available": f.retOK, "note": "Each entity keeps its own legal identity. A group view lists companies side by side; it never merges their facts, approvals or outputs."})
	return nil
}

func (s *Server) handleCreateEntity(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	var in entityInput
	if e := decodeJSON(r, &in); e != nil {
		return e
	}
	if _, _, err := s.orgEntities(a.Org.ID); err != nil {
		return repoErr(err)
	}
	e, errs := s.normaliseEntity(a, in, Entity{})
	if len(errs) > 0 {
		return validationErr(errs)
	}
	now := s.now()
	e.ID, e.OrgID, e.Version, e.CreatedAt, e.UpdatedAt = newID("ent_"), a.Org.ID, 1, now, now
	note, _ := cleanText(in.Note, 300)
	ch := EntityChange{ID: newID("ech_"), OrgID: a.Org.ID, EntityID: e.ID, Version: 1, Action: "created", Changes: diffEntity(Entity{}, e),
		EffectiveFrom: in.EffectiveFrom, Note: note, ActorID: a.User.ID, ActorName: a.User.Name, At: now}
	if err := s.repo.PutEntity(e, ch, 0); err != nil {
		if errors.Is(err, ErrConflict) {
			return errf(http.StatusConflict, "duplicate_entity", "an entity named %q already exists in this organisation", e.Name)
		}
		if errors.Is(err, ErrDuplicateCode) {
			return entityErrDupCode
		}
		return repoErr(err)
	}
	writeJSON(w, http.StatusCreated, e)
	return nil
}

func (s *Server) handleGetEntity(w http.ResponseWriter, r *http.Request, p params, a *authCtx) *apiError {
	e, f, ae := s.entityFromPath(a, p["id"])
	if ae != nil {
		return ae
	}
	in := a.visibleLocs(entityLocations(e, f.all, f.locs))
	locs := []workforce.Location{}
	for _, l := range f.locs {
		if in[l.ID] {
			locs = append(locs, l)
		}
	}
	type dsRef struct {
		ID        string    `json:"id"`
		Name      string    `json:"name"`
		Origin    string    `json:"origin"`
		Periods   []string  `json:"periods"`
		Employees int       `json:"employees"`
		CreatedAt time.Time `json:"created_at"`
	}
	datasets := []dsRef{}
	for _, d := range f.datasets {
		n := 0
		for _, emp := range d.Employees {
			if in[emp.LocationID] {
				n++
			}
		}
		if n > 0 {
			datasets = append(datasets, dsRef{ID: d.ID, Name: d.Name, Origin: d.Origin, Periods: d.Periods, Employees: n, CreatedAt: d.CreatedAt})
		}
	}
	bundles := []entityBundleRef{}
	for _, b := range f.bundles {
		if len(in) > 0 && entityBundleWithin(b, in) {
			bundles = append(bundles, entityBundleRef{ID: b.ID, Status: b.Status, Done: b.Done, Total: b.Total, CreatedAt: b.CreatedAt, PeriodFrom: b.Request.PeriodFrom, PeriodTo: b.Request.PeriodTo})
		}
	}
	hist, err := s.repo.EntityHistory(a.Org.ID, e.ID)
	if err != nil {
		return repoErr(err)
	}
	orgReverse(hist)
	hist, histNext := entityPage(hist, r, entityChangeID, 50, 50)
	var parent *Entity
	children := []Entity{}
	for _, x := range f.all {
		if x.ID == e.ParentEntityID {
			px := x
			parent = &px
		}
		if x.ParentEntityID == e.ID && s.entityAllowed(a, x, f.all, f.locs) {
			children = append(children, x)
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"entity": e, "stats": s.statsFor(a, e, f), "locations": locs, "datasets": datasets,
		"bundles": bundles, "history": hist, "history_next": histNext, "parent": parent, "children": children, "legal_forms": entityLegalForms,
		"registration_keys": entityRegistrationKeys, "active": a.Ctx.EntityID == e.ID})
	return nil
}

func orgReverse[T any](x []T) {
	for i, j := 0, len(x)-1; i < j; i, j = i+1, j-1 {
		x[i], x[j] = x[j], x[i]
	}
}

func (s *Server) handleUpdateEntity(w http.ResponseWriter, r *http.Request, p params, a *authCtx) *apiError {
	old, _, ae := s.entityFromPathLite(a, p["id"])
	if ae != nil {
		return ae
	}
	var in entityInput
	if e := decodeJSON(r, &in); e != nil {
		return e
	}
	if in.Version <= 0 {
		return validationErr([]string{"version is required (the version you edited)"})
	}
	e, errs := s.normaliseEntity(a, in, old)
	if len(errs) > 0 {
		return validationErr(errs)
	}
	changes := diffEntity(old, e)
	if len(changes) == 0 {
		writeJSON(w, http.StatusOK, old)
		return nil
	}
	now := s.now()
	e.Version, e.UpdatedAt = old.Version+1, now
	note, _ := cleanText(in.Note, 300)
	ch := EntityChange{ID: newID("ech_"), OrgID: a.Org.ID, EntityID: e.ID, Version: e.Version, Action: "updated", Changes: changes,
		EffectiveFrom: in.EffectiveFrom, Note: note, ActorID: a.User.ID, ActorName: a.User.Name, At: now}
	if err := s.repo.PutEntity(e, ch, in.Version); err != nil {
		switch {
		case errors.Is(err, ErrVersionConflict):
			cur, _ := s.repo.Entity(a.Org.ID, e.ID)
			return &apiError{Status: http.StatusConflict, Code: "version_conflict", Msg: "someone else changed this entity; reload and apply your change again",
				Extra: map[string]any{"current_version": cur.Version}}
		case errors.Is(err, ErrConflict):
			return errf(http.StatusConflict, "duplicate_entity", "an entity named %q already exists in this organisation", e.Name)
		case errors.Is(err, ErrDuplicateCode):
			return entityErrDupCode
		}
		return repoErr(err)
	}
	writeJSON(w, http.StatusOK, e)
	return nil
}

func (s *Server) handleDeleteEntity(w http.ResponseWriter, r *http.Request, p params, a *authCtx) *apiError {
	e, _, ae := s.entityFromPathLite(a, p["id"])
	if ae != nil {
		return ae
	}
	ch := EntityChange{ID: newID("ech_"), OrgID: a.Org.ID, EntityID: e.ID, Version: e.Version + 1, Action: "deleted",
		Changes: []FieldChange{{Field: "name", From: e.Name}}, ActorID: a.User.ID, ActorName: a.User.Name, At: s.now()}
	if err := s.repo.DeleteEntity(a.Org.ID, e.ID, ch); err != nil {
		if errors.Is(err, ErrConflict) {
			return errf(http.StatusConflict, "entity_in_use", "this entity still has locations, group companies or contracts (or is the organisation's own entity); move or remove them first")
		}
		return repoErr(err)
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

func (s *Server) handleEntityHistory(w http.ResponseWriter, r *http.Request, p params, a *authCtx) *apiError {
	e, _, ae := s.entityFromPathLite(a, p["id"])
	if ae != nil {
		return ae
	}
	hist, err := s.repo.EntityHistory(a.Org.ID, e.ID)
	if err != nil {
		return repoErr(err)
	}
	orgReverse(hist)
	hist, next := entityPage(hist, r, entityChangeID, 100, 500)
	writeJSON(w, http.StatusOK, map[string]any{"items": hist, "next": next})
	return nil
}

// ---------- handlers: work context ----------

type workContextEntity struct {
	ID             string   `json:"id"`
	Name           string   `json:"name"`
	Kind           string   `json:"kind"`
	IsDefault      bool     `json:"is_default"`
	ParentEntityID string   `json:"parent_entity_id,omitempty"`
	Status         string   `json:"status"`
	LocationIDs    []string `json:"location_ids"`
	LocationCount  int      `json:"location_count"`
}

// contextLocationListMax: above this many visible locations the context
// answer carries counts only, and the switcher pages through
// GET /locations?entity_id= instead of receiving every location.
const contextLocationListMax = 500

func (s *Server) contextView(a *authCtx) (map[string]any, *apiError) {
	all, locs, err := s.orgEntities(a.Org.ID)
	if err != nil {
		return nil, repoErr(err)
	}
	desk := portfolioDesk(a)
	ents := []workContextEntity{}
	visible := map[string]bool{}
	for _, e := range all {
		if !s.entityAllowed(a, e, all, locs) || e.Status == "inactive" || (desk && e.Kind != "client") {
			continue
		}
		ce := workContextEntity{ID: e.ID, Name: e.Name, Kind: e.Kind, IsDefault: e.IsDefault, ParentEntityID: e.ParentEntityID, Status: e.Status, LocationIDs: []string{}}
		for _, l := range entityLocations(e, all, locs) {
			if !a.Role.Scoped || contains(a.roleLocs, l.ID) {
				ce.LocationIDs = append(ce.LocationIDs, l.ID)
				visible[l.ID] = true
			}
		}
		ents = append(ents, ce)
	}
	type locRef struct {
		ID       string `json:"id"`
		Name     string `json:"name"`
		EntityID string `json:"entity_id"`
		State    string `json:"state"`
	}
	lr := []locRef{}
	paged := len(visible) > contextLocationListMax
	for i := range ents {
		ents[i].LocationCount = len(ents[i].LocationIDs)
		if paged {
			ents[i].LocationIDs = []string{}
		}
	}
	for _, l := range locs {
		if visible[l.ID] && !paged {
			lr = append(lr, locRef{ID: l.ID, Name: l.Name, EntityID: l.EntityID, State: l.State})
		}
	}
	// Periods available under the current scope (from datasets).
	periods := map[string]bool{}
	scope := locationScopeSet(a)
	if ds, err := s.repo.ListDatasets(a.Org.ID); err == nil {
		for _, d := range ds {
			for _, m := range d.Months {
				if scope == nil || scope[m.LocationID] {
					periods[m.Period] = true
				}
			}
		}
	}
	c := a.Ctx
	if c.LocationIDs == nil {
		c.LocationIDs = []string{}
	}
	var active any
	if a.activeEntity != nil {
		active = a.activeEntity
	}
	return map[string]any{"context": map[string]any{"entity_id": c.EntityID, "location_ids": c.LocationIDs, "period": c.Period, "updated_at": c.UpdatedAt},
		"entity": active, "entities": ents, "locations": lr, "periods": sortedKeys(periods),
		"requires_client": desk, "client_required": a.needsClient, "not_assigned": a.notAssigned, "locations_paged": paged, "org_kind": orgKindOr(a.Org.Kind),
		// The org the context belongs to: under support access (phase 2 E) this
		// is the client org being acted in, not the operator's own org.
		"org_id": a.Org.ID, "org_name": a.Org.Name, "acting": a.Grant != nil}, nil
}

func (s *Server) handleGetContext(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	if e := s.tabClientRefusal(a); e != nil { // tab_client.go
		return e
	}
	v, e := s.contextView(a)
	if e != nil {
		return e
	}
	writeJSON(w, http.StatusOK, v)
	return nil
}

func (s *Server) handlePutContext(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	var in struct {
		EntityID    string   `json:"entity_id"`
		LocationIDs []string `json:"location_ids"`
		Period      string   `json:"period"`
	}
	if e := decodeJSON(r, &in); e != nil {
		return e
	}
	var errs []string
	if in.Period != "" && !validPeriod(in.Period) {
		errs = append(errs, "period must be YYYY-MM")
	}
	if len(in.LocationIDs) > 500 {
		errs = append(errs, "too many location_ids")
	}
	c := WorkContext{OrgID: a.Org.ID, UserID: a.User.ID, Period: in.Period, LocationIDs: []string{}, UpdatedAt: s.now()}
	if in.EntityID == "" && len(in.LocationIDs) > 0 {
		errs = append(errs, "choose an entity before narrowing the location scope")
	}
	if in.EntityID != "" {
		all, locs, err := s.orgEntities(a.Org.ID)
		if err != nil {
			return repoErr(err)
		}
		var ent *Entity
		for i := range all {
			if all[i].ID == in.EntityID {
				ent = &all[i]
			}
		}
		if ent == nil {
			if got, err := s.repo.Entity(a.Org.ID, in.EntityID); err == nil {
				ent = &got
			}
		}
		if ent != nil && a.Role.ID == "consultant_preparer" && ent.Kind == "client" && !s.entityAllowed(a, *ent, all, locs) {
			return errNotAssigned(ent.ID)
		}
		if ent == nil || !s.entityAllowed(a, *ent, all, locs) {
			return errNotFoundAPI
		}
		if portfolioDesk(a) && ent.Kind != "client" {
			errs = append(errs, "choose one of your clients")
		}
		if ent.Status == "inactive" {
			errs = append(errs, "this entity is inactive")
		}
		own := map[string]bool{}
		for _, l := range entityLocations(*ent, all, locs) {
			if !a.Role.Scoped || contains(a.roleLocs, l.ID) {
				own[l.ID] = true
			}
		}
		seen := map[string]bool{}
		for _, id := range in.LocationIDs {
			if !own[id] {
				errs = append(errs, "location "+quote(id)+" does not belong to the chosen entity")
				continue
			}
			if !seen[id] {
				seen[id] = true
				c.LocationIDs = append(c.LocationIDs, id)
			}
		}
		c.EntityID = ent.ID
	}
	if len(errs) > 0 {
		return validationErr(errs)
	}
	// Stored for this session only, and as the user's last choice for the
	// next sign-in. Other sessions keep the client they chose.
	c.Session = a.Session.Hash
	if err := s.repo.PutWorkContext(c); err != nil {
		return repoErr(err)
	}
	if c.Session != "" {
		last := c
		last.Session = ""
		_ = s.repo.PutWorkContext(last) // best effort: only the next sign-in's default
	}
	// Re-resolve the caller with the stored context and answer like GET.
	u, err := s.repo.UserByID(a.User.ID)
	if err != nil {
		return repoErr(err)
	}
	o, err := s.repo.Org(a.Org.ID)
	if err != nil {
		return repoErr(err)
	}
	na := newAuthCtx(u, o, a.Session)
	s.applyWorkContext(na)
	v, e := s.contextView(na)
	if e != nil {
		return e
	}
	writeJSON(w, http.StatusOK, v)
	return nil
}

// keepNewLocationsInScope adds locations just created under the active
// client to a session whose header context is narrowed to some of that
// client's locations, so a new site (often in a new state) is not "outside
// your access" for the rest of the run. Best effort: the location exists
// either way.
func (s *Server) keepNewLocationsInScope(a *authCtx, entityID string, ids []string) {
	if a == nil || len(ids) == 0 || a.Ctx.EntityID == "" || a.Ctx.EntityID != entityID || len(a.Ctx.LocationIDs) == 0 {
		return
	}
	c := a.Ctx
	c.OrgID, c.UserID, c.Session = a.Org.ID, a.User.ID, a.Session.Hash
	c.LocationIDs = append(append([]string(nil), c.LocationIDs...), ids...)
	c.UpdatedAt = s.now()
	if err := s.repo.PutWorkContext(c); err == nil {
		a.Ctx = c
		a.LocationIDs = append(a.LocationIDs, ids...)
	}
}
