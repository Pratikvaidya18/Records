// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

// Phase 2, workstream A: organisation and portfolios. Legal entities inside
// a tenant (companies and group, consultant clients, the contractor
// employer), their append-only change history, consultant engagements and
// handoffs, contractor contracts and worker assignments, and each user's
// persisted work context. All of it lives in fileState.Org2 (one field) so
// the shared store file stays untouched apart from that line and initMaps.

import (
	"context"
	"errors"
	"sort"
	"strings"
	"time"

	"interim-registers/workforce"
)

// ErrVersionConflict: an update named a version that is no longer current.
var ErrVersionConflict = errors.New("platform: version conflict")

// ErrDuplicateCode: another entity (or location) of the org has this code.
var ErrDuplicateCode = errors.New("platform: duplicate code")

// Entity is one legal entity inside a tenant org.
type Entity struct {
	ID             string            `json:"id"`
	OrgID          string            `json:"org_id"`
	Kind           string            `json:"kind"`                   // company | client | employer
	Name           string            `json:"name"`                   // legal name
	Code           string            `json:"code,omitempty"`         // company code, unique in the tenant (CL-COMP-02)
	CountryCode    string            `json:"country_code,omitempty"` // IN only for now
	CommonName     string            `json:"common_name,omitempty"`  // short / common name
	GSTIN          string            `json:"gstin,omitempty"`
	SignatoryName  string            `json:"signatory_name,omitempty"`
	SignatoryDesig string            `json:"signatory_designation,omitempty"`
	LegalForm      string            `json:"legal_form,omitempty"`
	PANMasked      string            `json:"pan_masked,omitempty"`
	CIN            string            `json:"cin,omitempty"`
	GroupName      string            `json:"group_name,omitempty"`
	ParentEntityID string            `json:"parent_entity_id,omitempty"`
	Registrations  map[string]string `json:"registrations"`
	Address        string            `json:"address,omitempty"`
	State          string            `json:"state,omitempty"`
	Industry       string            `json:"industry,omitempty"`
	Status         string            `json:"status"` // active | inactive
	IsDefault      bool              `json:"is_default"`
	Version        int               `json:"version"`
	CreatedAt      time.Time         `json:"created_at"`
	UpdatedAt      time.Time         `json:"updated_at"`
}

// FieldChange is one changed field in an EntityChange.
type FieldChange struct {
	Field string `json:"field"`
	From  string `json:"from"`
	To    string `json:"to"`
}

// EntityChange is an append-only history entry. Entries are never edited
// or removed (deleting an entity keeps its history).
type EntityChange struct {
	ID            string        `json:"id"`
	OrgID         string        `json:"org_id"`
	EntityID      string        `json:"entity_id"`
	Version       int           `json:"version"`
	Action        string        `json:"action"` // created | updated | migrated | engagement_updated | deleted | location_assigned
	Changes       []FieldChange `json:"changes"`
	EffectiveFrom string        `json:"effective_from,omitempty"`
	Note          string        `json:"note,omitempty"`
	ActorID       string        `json:"actor_id,omitempty"`
	ActorName     string        `json:"actor_name,omitempty"`
	At            time.Time     `json:"at"`
}

// ClientContact is a person at the client (no email is ever sent to them).
type ClientContact struct {
	Name  string `json:"name"`
	Role  string `json:"role,omitempty"`
	Email string `json:"email,omitempty"`
	Phone string `json:"phone,omitempty"`
}

// Engagement is a consultant's engagement with one client entity.
type Engagement struct {
	OrgID    string `json:"org_id"`
	EntityID string `json:"entity_id"`
	Scope    string `json:"scope"`
	// Scope file is the agreement section that states the work, uploaded
	// by the user after the fee pages have been masked. It is not parsed.
	ScopeFileName string          `json:"scope_file_name,omitempty"`
	ScopeFileType string          `json:"scope_file_type,omitempty"`
	ScopeFileSize int             `json:"scope_file_size,omitempty"`
	Services      []string        `json:"services"`
	StartDate     string          `json:"start_date"`
	EndDate       string          `json:"end_date,omitempty"`
	Contacts      []ClientContact `json:"client_contacts"`
	PreparerID    string          `json:"preparer_id,omitempty"`
	ReviewerID    string          `json:"reviewer_id,omitempty"`
	Version       int             `json:"version"`
	CreatedAt     time.Time       `json:"created_at"`
	UpdatedAt     time.Time       `json:"updated_at"`
	UpdatedBy     string          `json:"updated_by,omitempty"`
}

// Handoff records who handed which piece of client work to whom.
type Handoff struct {
	ID             string     `json:"id"`
	OrgID          string     `json:"org_id"`
	EntityID       string     `json:"entity_id"`
	FromUserID     string     `json:"from_user_id"`
	FromName       string     `json:"from_name"`
	ToUserID       string     `json:"to_user_id"`
	ToName         string     `json:"to_name"`
	Subject        string     `json:"subject"`
	Subjects       []string   `json:"subjects,omitempty"`
	Note           string     `json:"note,omitempty"`
	AssignAs       string     `json:"assign_as,omitempty"` // "" | preparer | reviewer
	Status         string     `json:"status"`              // open | acknowledged
	CreatedAt      time.Time  `json:"created_at"`
	AcknowledgedAt *time.Time `json:"acknowledged_at,omitempty"`
}

// Contract is a contractor's contract at a principal employer's site.
type Contract struct {
	ID                       string            `json:"id"`
	OrgID                    string            `json:"org_id"`
	EmployerEntityID         string            `json:"employer_entity_id"`
	PrincipalEmployerName    string            `json:"principal_employer_name"`
	PrincipalEmployerAddress string            `json:"principal_employer_address"`
	LocationID               string            `json:"location_id"`
	WorkOrder                string            `json:"work_order"`
	NatureOfWork             string            `json:"nature_of_work,omitempty"`
	StartDate                string            `json:"start_date"`
	EndDate                  string            `json:"end_date"`
	Licences                 map[string]string `json:"licences"`
	LicenceExpiry            string            `json:"licence_expiry,omitempty"` // expiry (YYYY-MM-DD) of the CLRA licence in Licences["clra_licence"]
	HeadcountCap             int               `json:"headcount_cap"`
	Version                  int               `json:"version"`
	CreatedAt                time.Time         `json:"created_at"`
	UpdatedAt                time.Time         `json:"updated_at"`
}

// Assignment places one worker on one contract for a run of months.
type Assignment struct {
	ID           string    `json:"id"`
	OrgID        string    `json:"org_id"`
	ContractID   string    `json:"contract_id"`
	LocationID   string    `json:"location_id"`
	EmployeeCode string    `json:"employee_code"`
	EmployeeName string    `json:"employee_name"`
	PeriodFrom   string    `json:"period_from"`
	PeriodTo     string    `json:"period_to"`
	CreatedBy    string    `json:"created_by"`
	CreatedAt    time.Time `json:"created_at"`
}

// WorkContext is a persisted header context. Session is the sha256 of the
// session id it belongs to: each sign-in keeps its own active client so two
// sessions of one user never move each other. An empty Session is the user's
// last choice, copied into a new session when it starts.
type WorkContext struct {
	OrgID       string    `json:"org_id"`
	UserID      string    `json:"user_id"`
	Session     string    `json:"session,omitempty"`
	EntityID    string    `json:"entity_id"`
	LocationIDs []string  `json:"location_ids"`
	Period      string    `json:"period"`
	UpdatedAt   time.Time `json:"updated_at"`
}

// workContextKey is the Contexts map key: user id|org id, plus |session hash
// for a session's own context.
func workContextKey(userID, orgID, session string) string {
	if session == "" {
		return userID + "|" + orgID
	}
	return userID + "|" + orgID + "|" + session
}

// sessionContextMaxAge bounds how long a session's own context is kept. A
// session lasts sessionTTL; anything older belongs to a session that ended.
const sessionContextMaxAge = 2 * sessionTTL

// orgRepository is the workstream-A part of Repository.
type orgRepository interface {
	ListEntities(orgID string) ([]Entity, error)
	Entity(orgID, id string) (Entity, error)
	// PutEntity stores e and appends ch atomically. expectVersion > 0 must
	// match the stored version (ErrVersionConflict); a duplicate name in the
	// org is ErrConflict.
	PutEntity(e Entity, ch EntityChange, expectVersion int) error
	// DeleteEntity removes an entity without locations, children, contracts
	// or engagement (ErrConflict otherwise) and appends ch.
	DeleteEntity(orgID, id string, ch EntityChange) error
	EntityHistory(orgID, entityID string) ([]EntityChange, error)
	// EnsureDefaultEntity creates the org's default entity when missing and
	// assigns every location without an entity to it (migration).
	EnsureDefaultEntity(o workforce.Org, now time.Time) (Entity, error)

	// ListOrgs lists every tenant org (start-up migration only).
	ListOrgs() ([]workforce.Org, error)
	Engagement(orgID, entityID string) (Engagement, error)
	ListEngagements(orgID string) ([]Engagement, error)
	PutEngagement(e Engagement, ch EntityChange, expectVersion int) error
	ListHandoffs(orgID string) ([]Handoff, error)
	PutHandoff(h Handoff) error

	ListContracts(orgID string) ([]Contract, error)
	Contract(orgID, id string) (Contract, error)
	// PutContract stores c and, when loc is non-nil, the site location
	// (principal-employer details) in the same write.
	PutContract(c Contract, loc *workforce.Location, expectVersion int) error
	DeleteContract(orgID, id string) error
	ListAssignments(orgID string) ([]Assignment, error)
	// AddAssignments runs check on the org's current assignments and stores
	// add only when it returns nil, all under one lock.
	AddAssignments(orgID string, add []Assignment, check func(existing []Assignment) error) error
	DeleteAssignment(orgID, contractID, id string) error

	// WorkContext is the user's last choice (the default for a new session).
	WorkContext(orgID, userID string) (WorkContext, error)
	// SessionWorkContext is the context of one session; ok is false when
	// that session has not stored one (a session started before contexts
	// were kept per session).
	SessionWorkContext(orgID, userID, session string) (c WorkContext, ok bool, err error)
	// PutWorkContext stores c under c.Session (empty: the user's last choice).
	PutWorkContext(c WorkContext) error

	onboardingRepository
}

type orgState struct {
	Entities    map[string]Entity         `json:"entities"`
	History     map[string][]EntityChange `json:"entity_history"` // key entity id
	Engagements map[string]Engagement     `json:"engagements"`    // key entity id
	Handoffs    map[string]Handoff        `json:"handoffs"`
	Contracts   map[string]Contract       `json:"contracts"`
	Assignments map[string]Assignment     `json:"assignments"`
	Contexts    map[string]WorkContext    `json:"contexts"` // key user id|org id
	// onboarding (owner sitemap CL-COMP-03, CL-PROF, CL-POL, CL-LOC, CL-TEN)
	Docs        map[string]EntityDoc       `json:"entity_docs"`       // key entity id|kind
	LocProfiles map[string]LocationProfile `json:"location_profiles"` // key location id
	Aliases     map[string]LocationAlias   `json:"location_aliases"`
	Unresolved  map[string]UnresolvedCode  `json:"unresolved_codes"` // key org id|normalised code
	Memberships map[string]Membership      `json:"memberships"`
	Tenants     map[string]TenantSettings  `json:"tenant_settings"` // key org id
	// Establishments group an entity's locations (store_onboarding.go).
	Establishments map[string]Establishment `json:"establishments"`
	// Imports are onboarding workbook import jobs (status and counts); the
	// validated plan and error report are kept beside the state file.
	Imports map[string]OnboardingImportJob `json:"onboarding_imports"`
}

func (o *orgState) init() {
	if o.Entities == nil {
		o.Entities = map[string]Entity{}
	}
	if o.History == nil {
		o.History = map[string][]EntityChange{}
	}
	if o.Engagements == nil {
		o.Engagements = map[string]Engagement{}
	}
	if o.Handoffs == nil {
		o.Handoffs = map[string]Handoff{}
	}
	if o.Contracts == nil {
		o.Contracts = map[string]Contract{}
	}
	if o.Assignments == nil {
		o.Assignments = map[string]Assignment{}
	}
	if o.Contexts == nil {
		o.Contexts = map[string]WorkContext{}
	}
	if o.Docs == nil {
		o.Docs = map[string]EntityDoc{}
	}
	if o.LocProfiles == nil {
		o.LocProfiles = map[string]LocationProfile{}
	}
	if o.Aliases == nil {
		o.Aliases = map[string]LocationAlias{}
	}
	if o.Unresolved == nil {
		o.Unresolved = map[string]UnresolvedCode{}
	}
	if o.Memberships == nil {
		o.Memberships = map[string]Membership{}
	}
	if o.Tenants == nil {
		o.Tenants = map[string]TenantSettings{}
	}
	if o.Establishments == nil {
		o.Establishments = map[string]Establishment{}
	}
	if o.Imports == nil {
		o.Imports = map[string]OnboardingImportJob{}
	}
}

func entityClone(e Entity) Entity {
	r := map[string]string{}
	for k, v := range e.Registrations {
		r[k] = v
	}
	e.Registrations = r
	return e
}

func (f *FileStore) ListEntities(orgID string) ([]Entity, error) {
	f.mu.RLock()
	defer f.mu.RUnlock()
	out := []Entity{}
	for _, e := range f.st.Org2.Entities {
		if e.OrgID == orgID {
			out = append(out, entityClone(e))
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].IsDefault != out[j].IsDefault {
			return out[i].IsDefault
		}
		if !strings.EqualFold(out[i].Name, out[j].Name) {
			return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name)
		}
		return out[i].ID < out[j].ID
	})
	return out, nil
}

func (f *FileStore) Entity(orgID, id string) (Entity, error) {
	f.mu.RLock()
	defer f.mu.RUnlock()
	if e, ok := f.st.Org2.Entities[id]; ok && e.OrgID == orgID {
		return entityClone(e), nil
	}
	return Entity{}, ErrNotFound
}

func entityAppendHistory(st *fileState, ch EntityChange) func() {
	key := ch.EntityID
	old, had := st.Org2.History[key]
	n := len(old)
	st.Org2.History[key] = append(old, ch)
	return func() {
		if had {
			st.Org2.History[key] = st.Org2.History[key][:n]
		} else {
			delete(st.Org2.History, key)
		}
	}
}

func (f *FileStore) PutEntity(e Entity, ch EntityChange, expectVersion int) error {
	return f.mutate(func(st *fileState) (func(), error) {
		o := &st.Org2
		if old, ok := o.Entities[e.ID]; ok {
			if old.OrgID != e.OrgID {
				return nil, ErrNotFound
			}
			if expectVersion > 0 && old.Version != expectVersion {
				return nil, ErrVersionConflict
			}
		} else if expectVersion > 0 {
			return nil, ErrNotFound
		}
		for _, x := range o.Entities {
			if x.OrgID == e.OrgID && x.ID != e.ID && strings.EqualFold(x.Name, e.Name) {
				return nil, ErrConflict
			}
			if x.OrgID == e.OrgID && x.ID != e.ID && e.Code != "" && strings.EqualFold(x.Code, e.Code) {
				return nil, ErrDuplicateCode
			}
		}
		u1 := restoreKey(o.Entities, e.ID)
		o.Entities[e.ID] = entityClone(e)
		u2 := entityAppendHistory(st, ch)
		return func() { u2(); u1() }, nil
	})
}

func (f *FileStore) DeleteEntity(orgID, id string, ch EntityChange) error {
	return f.mutate(func(st *fileState) (func(), error) {
		o := &st.Org2
		e, ok := o.Entities[id]
		if !ok || e.OrgID != orgID {
			return nil, ErrNotFound
		}
		if e.IsDefault {
			return nil, ErrConflict
		}
		for _, x := range o.Entities {
			if x.ParentEntityID == id {
				return nil, ErrConflict
			}
		}
		for _, l := range st.Locations {
			if l.OrgID == orgID && l.EntityID == id {
				return nil, ErrConflict
			}
		}
		for _, c := range o.Contracts {
			if c.OrgID == orgID && c.EmployerEntityID == id {
				return nil, ErrConflict
			}
		}
		u1 := restoreKey(o.Entities, id)
		u2 := restoreKey(o.Engagements, id)
		delete(o.Entities, id)
		delete(o.Engagements, id)
		u3 := entityAppendHistory(st, ch)
		return func() { u3(); u2(); u1() }, nil
	})
}

func (f *FileStore) EntityHistory(orgID, entityID string) ([]EntityChange, error) {
	f.mu.RLock()
	defer f.mu.RUnlock()
	out := []EntityChange{}
	for _, c := range f.st.Org2.History[entityID] {
		if c.OrgID == orgID {
			out = append(out, c)
		}
	}
	return out, nil
}

// defaultEntityKind is the kind of an org's own (default) entity.
func defaultEntityKind(orgKind string) string {
	if orgKind == "contractor" {
		return "employer"
	}
	return "company"
}

func (f *FileStore) EnsureDefaultEntity(org workforce.Org, now time.Time) (Entity, error) {
	var out Entity
	err := f.mutate(func(st *fileState) (func(), error) {
		o := &st.Org2
		var def *Entity
		for id, e := range o.Entities {
			if e.OrgID == org.ID && e.IsDefault {
				x := o.Entities[id]
				def = &x
				break
			}
		}
		var undo []func()
		if def == nil {
			name := org.Name
			for _, x := range o.Entities { // keep names unique
				if x.OrgID == org.ID && strings.EqualFold(x.Name, name) {
					name += " (organisation)"
				}
			}
			e := Entity{ID: newID("ent_"), OrgID: org.ID, Kind: defaultEntityKind(org.Kind), Name: name,
				Registrations: map[string]string{}, Status: "active", IsDefault: true, Version: 1, CreatedAt: now, UpdatedAt: now}
			if org.PAN != "" {
				e.PANMasked = entityMaskPAN(org.PAN)
			}
			undo = append(undo, restoreKey(o.Entities, e.ID))
			o.Entities[e.ID] = e
			undo = append(undo, entityAppendHistory(st, EntityChange{ID: newID("ech_"), OrgID: org.ID, EntityID: e.ID, Version: 1, Action: "migrated",
				Changes: []FieldChange{{Field: "name", To: e.Name}}, Note: "Default entity created for the organisation; existing locations assigned to it.", At: now}))
			def = &e
		}
		for id, l := range st.Locations {
			if l.OrgID == org.ID && l.EntityID == "" {
				undo = append(undo, restoreKey(st.Locations, id))
				l.EntityID = def.ID
				st.Locations[id] = l
			}
		}
		out = *def
		if len(undo) == 0 {
			return nil, errNoChange
		}
		return func() {
			for i := len(undo) - 1; i >= 0; i-- {
				undo[i]()
			}
		}, nil
	})
	if errors.Is(err, errNoChange) {
		err = nil
	}
	return entityClone(out), err
}

func (f *FileStore) Engagement(orgID, entityID string) (Engagement, error) {
	f.mu.RLock()
	defer f.mu.RUnlock()
	if e, ok := f.st.Org2.Engagements[entityID]; ok && e.OrgID == orgID {
		e.Services = append([]string{}, e.Services...)
		e.Contacts = append([]ClientContact{}, e.Contacts...)
		return e, nil
	}
	return Engagement{}, ErrNotFound
}

// FileStore.ListOrgs is implemented once, in store_admin.go (the administration port declares it too).

func (f *FileStore) ListEngagements(orgID string) ([]Engagement, error) {
	f.mu.RLock()
	defer f.mu.RUnlock()
	out := []Engagement{}
	for _, e := range f.st.Org2.Engagements {
		if e.OrgID == orgID {
			out = append(out, e)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].EntityID < out[j].EntityID })
	return out, nil
}

func (f *FileStore) PutEngagement(e Engagement, ch EntityChange, expectVersion int) error {
	return f.mutate(func(st *fileState) (func(), error) {
		o := &st.Org2
		ent, ok := o.Entities[e.EntityID]
		if !ok || ent.OrgID != e.OrgID {
			return nil, ErrNotFound
		}
		if old, ok := o.Engagements[e.EntityID]; ok && expectVersion > 0 && old.Version != expectVersion {
			return nil, ErrVersionConflict
		}
		u1 := restoreKey(o.Engagements, e.EntityID)
		o.Engagements[e.EntityID] = e
		u2 := entityAppendHistory(st, ch)
		return func() { u2(); u1() }, nil
	})
}

func (f *FileStore) ListHandoffs(orgID string) ([]Handoff, error) {
	f.mu.RLock()
	defer f.mu.RUnlock()
	out := []Handoff{}
	for _, h := range f.st.Org2.Handoffs {
		if h.OrgID == orgID {
			out = append(out, h)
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

func (f *FileStore) PutHandoff(h Handoff) error {
	return f.mutate(func(st *fileState) (func(), error) {
		o := &st.Org2
		if old, ok := o.Handoffs[h.ID]; ok && old.OrgID != h.OrgID {
			return nil, ErrNotFound
		}
		u := restoreKey(o.Handoffs, h.ID)
		o.Handoffs[h.ID] = h
		return u, nil
	})
}

func contractClone(c Contract) Contract {
	m := map[string]string{}
	for k, v := range c.Licences {
		m[k] = v
	}
	c.Licences = m
	return c
}

func (f *FileStore) ListContracts(orgID string) ([]Contract, error) {
	f.mu.RLock()
	defer f.mu.RUnlock()
	out := []Contract{}
	for _, c := range f.st.Org2.Contracts {
		if c.OrgID == orgID {
			out = append(out, contractClone(c))
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].PrincipalEmployerName != out[j].PrincipalEmployerName {
			return out[i].PrincipalEmployerName < out[j].PrincipalEmployerName
		}
		return out[i].ID < out[j].ID
	})
	return out, nil
}

func (f *FileStore) Contract(orgID, id string) (Contract, error) {
	f.mu.RLock()
	defer f.mu.RUnlock()
	if c, ok := f.st.Org2.Contracts[id]; ok && c.OrgID == orgID {
		return contractClone(c), nil
	}
	return Contract{}, ErrNotFound
}

func (f *FileStore) PutContract(c Contract, loc *workforce.Location, expectVersion int) error {
	return f.mutate(func(st *fileState) (func(), error) {
		o := &st.Org2
		if old, ok := o.Contracts[c.ID]; ok {
			if old.OrgID != c.OrgID {
				return nil, ErrNotFound
			}
			if expectVersion > 0 && old.Version != expectVersion {
				return nil, ErrVersionConflict
			}
		}
		var undo []func()
		if loc != nil {
			if l, ok := st.Locations[loc.ID]; !ok || l.OrgID != c.OrgID {
				return nil, ErrNotFound
			}
			undo = append(undo, restoreKey(st.Locations, loc.ID))
			st.Locations[loc.ID] = *loc
		}
		undo = append(undo, restoreKey(o.Contracts, c.ID))
		o.Contracts[c.ID] = contractClone(c)
		return func() {
			for i := len(undo) - 1; i >= 0; i-- {
				undo[i]()
			}
		}, nil
	})
}

func (f *FileStore) DeleteContract(orgID, id string) error {
	return f.mutate(func(st *fileState) (func(), error) {
		o := &st.Org2
		c, ok := o.Contracts[id]
		if !ok || c.OrgID != orgID {
			return nil, ErrNotFound
		}
		for _, a := range o.Assignments {
			if a.ContractID == id {
				return nil, ErrConflict
			}
		}
		u := restoreKey(o.Contracts, id)
		delete(o.Contracts, id)
		return u, nil
	})
}

func (f *FileStore) ListAssignments(orgID string) ([]Assignment, error) {
	f.mu.RLock()
	defer f.mu.RUnlock()
	return f.assignmentsLocked(orgID), nil
}

func (f *FileStore) assignmentsLocked(orgID string) []Assignment {
	out := []Assignment{}
	for _, a := range f.st.Org2.Assignments {
		if a.OrgID == orgID {
			out = append(out, a)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].EmployeeName != out[j].EmployeeName {
			return out[i].EmployeeName < out[j].EmployeeName
		}
		if out[i].PeriodFrom != out[j].PeriodFrom {
			return out[i].PeriodFrom < out[j].PeriodFrom
		}
		return out[i].ID < out[j].ID
	})
	return out
}

func (f *FileStore) AddAssignments(orgID string, add []Assignment, check func(existing []Assignment) error) error {
	return f.mutate(func(st *fileState) (func(), error) {
		if err := check(f.assignmentsLocked(orgID)); err != nil {
			return nil, err
		}
		o := &st.Org2
		var undo []func()
		for _, a := range add {
			undo = append(undo, restoreKey(o.Assignments, a.ID))
			o.Assignments[a.ID] = a
		}
		return func() {
			for i := len(undo) - 1; i >= 0; i-- {
				undo[i]()
			}
		}, nil
	})
}

func (f *FileStore) DeleteAssignment(orgID, contractID, id string) error {
	return f.mutate(func(st *fileState) (func(), error) {
		o := &st.Org2
		a, ok := o.Assignments[id]
		if !ok || a.OrgID != orgID || a.ContractID != contractID {
			return nil, ErrNotFound
		}
		u := restoreKey(o.Assignments, id)
		delete(o.Assignments, id)
		return u, nil
	})
}

func (f *FileStore) WorkContext(orgID, userID string) (WorkContext, error) {
	if pg := f.postgres(); pg != nil { // (e)1: records.work_context
		c, ok, err := pg.workContext(context.Background(), orgID, workContextKey(userID, orgID, ""))
		if err != nil {
			return WorkContext{}, err
		}
		if ok && c.OrgID == orgID {
			c.LocationIDs = append([]string{}, c.LocationIDs...)
			return c, nil
		}
		return WorkContext{OrgID: orgID, UserID: userID, LocationIDs: []string{}}, nil
	}
	f.mu.RLock()
	defer f.mu.RUnlock()
	if c, ok := f.st.Org2.Contexts[workContextKey(userID, orgID, "")]; ok && c.OrgID == orgID {
		c.LocationIDs = append([]string{}, c.LocationIDs...)
		return c, nil
	}
	return WorkContext{OrgID: orgID, UserID: userID, LocationIDs: []string{}}, nil
}

func (f *FileStore) SessionWorkContext(orgID, userID, session string) (WorkContext, bool, error) {
	if session == "" {
		return WorkContext{}, false, nil
	}
	if pg := f.postgres(); pg != nil { // (e)1
		c, ok, err := pg.workContext(context.Background(), orgID, workContextKey(userID, orgID, session))
		if err != nil || !ok || c.OrgID != orgID || c.UserID != userID {
			return WorkContext{}, false, err
		}
		c.LocationIDs = append([]string{}, c.LocationIDs...)
		return c, true, nil
	}
	f.mu.RLock()
	defer f.mu.RUnlock()
	if c, ok := f.st.Org2.Contexts[workContextKey(userID, orgID, session)]; ok && c.OrgID == orgID && c.UserID == userID {
		c.LocationIDs = append([]string{}, c.LocationIDs...)
		return c, true, nil
	}
	return WorkContext{}, false, nil
}

func (f *FileStore) PutWorkContext(c WorkContext) error {
	if pg := f.postgres(); pg != nil { // (e)1: no document write
		f.mu.RLock()
		_, inDoc := f.st.Users[c.UserID]
		f.mu.RUnlock()
		if !inDoc {
			if _, err := pg.userByID(context.Background(), c.UserID); err != nil {
				return ErrNotFound
			}
		}
		return pg.putWorkContext(context.Background(), c)
	}
	return f.mutate(func(st *fileState) (func(), error) {
		if _, ok := st.Users[c.UserID]; !ok {
			if f.postgres() == nil {
				return nil, ErrNotFound
			}
			if _, err := f.postgres().userByID(context.Background(), c.UserID); err != nil {
				return nil, ErrNotFound
			}
		}
		key := workContextKey(c.UserID, c.OrgID, c.Session)
		undos := []func(){restoreKey(st.Org2.Contexts, key)}
		if c.Session != "" { // drop the contexts of sessions that have ended
			for k, x := range st.Org2.Contexts {
				if x.Session != "" && k != key && c.UpdatedAt.Sub(x.UpdatedAt) > sessionContextMaxAge {
					undos = append(undos, restoreKey(st.Org2.Contexts, k))
					delete(st.Org2.Contexts, k)
				}
			}
		}
		st.Org2.Contexts[key] = c
		return func() {
			for _, u := range undos {
				u()
			}
		}, nil
	})
}
