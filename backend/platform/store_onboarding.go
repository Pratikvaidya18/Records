// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

// Phase 2 workstream A, owner sitemap onboarding: per-entity documents
// (company settings, compliance profile and thresholds, policies, wage
// structure notes), location profiles (code, activity, scenario tags,
// jurisdiction), raw location-code aliases for messy files, unresolved codes
// seen in uploads, and tenant (group) memberships with billing mode.

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"interim-registers/workforce"
)

// EntityDoc is one versioned JSON document attached to an entity. Kind is
// settings | profile | policies | wage_structure.
type EntityDoc struct {
	OrgID     string          `json:"org_id"`
	EntityID  string          `json:"entity_id"`
	Kind      string          `json:"kind"`
	Data      json.RawMessage `json:"data"`
	Version   int             `json:"version"`
	UpdatedAt time.Time       `json:"updated_at"`
	UpdatedBy string          `json:"updated_by"`
}

// Jurisdiction is the labour office / circle decision for a location.
type Jurisdiction struct {
	Status          string     `json:"status"` // unmapped | accepted | overridden | deferred
	SuggestedOffice string     `json:"suggested_office,omitempty"`
	SuggestedCircle string     `json:"suggested_circle,omitempty"`
	Confidence      int        `json:"confidence"` // 0-100, of the suggestion
	Basis           string     `json:"basis,omitempty"`
	State           string     `json:"state,omitempty"`
	District        string     `json:"district,omitempty"`
	Office          string     `json:"office,omitempty"`
	Circle          string     `json:"circle,omitempty"`
	Reason          string     `json:"reason,omitempty"`
	DecidedBy       string     `json:"decided_by,omitempty"`
	DecidedAt       *time.Time `json:"decided_at,omitempty"`
}

// LocationProfile holds the onboarding attributes of a location (CL-LOC).
// The establishment types, appropriate government, state and city live on
// workforce.Location because applicability and the registers read them.
type LocationProfile struct {
	OrgID           string               `json:"org_id"`
	LocationID      string               `json:"location_id"`
	Code            string               `json:"code"`
	CountryCode     string               `json:"country_code"` // IN only for now
	EstablishmentID string               `json:"establishment_id,omitempty"`
	District        string               `json:"district,omitempty"`
	MWZone          string               `json:"mw_zone,omitempty"`        // minimum-wage zone as the state notifies it
	ActivityType    string               `json:"activity_type,omitempty"`  // office | factory | warehouse | store | project
	Establishment   string               `json:"establishment,omitempty"`  // legacy single category (se | factory | construction | other)
	ScenarioTags    []string             `json:"scenario_tags"`            // pe | contractor | bocw
	IndustryTags    []string             `json:"industry_tags"`            // as for the entity, per location
	HeadcountBand   string               `json:"headcount_band,omitempty"` // e.g. 1-9, 10-19, 20-49 ...
	StartDate       string               `json:"start_date,omitempty"`
	Notes           string               `json:"notes,omitempty"`
	Contractors     []LocationContractor `json:"contractors"`           // contractor_site: each contractor at the site
	BOCW            *BOCWProject         `json:"bocw,omitempty"`        // bocw_site
	ISMW            *ISMWDetails         `json:"ismw,omitempty"`        // ismw
	RegValidTo      map[string]string    `json:"registration_valid_to"` // registration key -> YYYY-MM-DD
	Jurisdiction    Jurisdiction         `json:"jurisdiction"`
	UpdatedAt       time.Time            `json:"updated_at"`
}

// LocationContractor is one contractor working at a contractor_site.
type LocationContractor struct {
	Name           string `json:"name"`
	Address        string `json:"address,omitempty"`
	LicenceNo      string `json:"licence_no,omitempty"`
	LicenceValidTo string `json:"licence_valid_to,omitempty"`
	NatureOfWork   string `json:"nature_of_work,omitempty"`
	MaxWorkers     int    `json:"max_workers,omitempty"`
}

// BOCWProject describes the building or construction work at a bocw_site.
type BOCWProject struct {
	Name             string `json:"project_name"`
	EstimatedCost    string `json:"estimated_cost"` // rupees, decimal string
	StartDate        string `json:"start_date"`
	EndDate          string `json:"end_date,omitempty"`
	CessRegistration string `json:"cess_registration,omitempty"`
}

// ISMWDetails: inter-state migrant workmen employed at the location.
type ISMWDetails struct {
	LicenceNo  string   `json:"licence_no,omitempty"`
	HomeStates []string `json:"home_states"`
}

// Establishment groups locations of one legal entity under one registration
// unit (country → group → entity → establishment → location).
type Establishment struct {
	ID        string    `json:"id"`
	OrgID     string    `json:"org_id"`
	EntityID  string    `json:"entity_id"`
	Code      string    `json:"code"`
	Name      string    `json:"name"`
	CreatedAt time.Time `json:"created_at"`
}

// OnboardingPlan is one validated workbook import, applied in one write.
type OnboardingPlan struct {
	OrgID          string
	Entities       []Entity
	EntityChanges  []EntityChange
	Establishments []Establishment
	Locations      []workforce.Location
	Profiles       []LocationProfile // same order as Locations
	// LocationChanges are appended to the locations' histories in the same
	// write (R03.06: a changed address is kept as dated history).
	LocationChanges []LocationChange
}

// LocationChange is one append-only entry of a location's history: the
// fields that changed, from and to, and the date the change took effect.
// Entries are never edited; the previous value is always recoverable.
type LocationChange struct {
	ID            string        `json:"id"`
	OrgID         string        `json:"org_id"`
	LocationID    string        `json:"location_id"`
	Version       int           `json:"version"`        // 1 = created
	Action        string        `json:"action"`         // created | updated | deleted
	EffectiveFrom string        `json:"effective_from"` // YYYY-MM-DD
	Changes       []FieldChange `json:"changes"`
	Source        string        `json:"source"` // form | profile | upload | import | contract
	ActorID       string        `json:"actor_id,omitempty"`
	ActorName     string        `json:"actor_name,omitempty"`
	At            time.Time     `json:"at"`
}

// LocationAlias maps a raw location code from a client file to a location.
type LocationAlias struct {
	ID         string    `json:"id"`
	OrgID      string    `json:"org_id"`
	RawCode    string    `json:"raw_code"`
	Norm       string    `json:"norm"`
	LocationID string    `json:"location_id"`
	CreatedBy  string    `json:"created_by"`
	CreatedAt  time.Time `json:"created_at"`
}

// UnresolvedCode is a location value an upload could not match.
type UnresolvedCode struct {
	OrgID    string    `json:"org_id"`
	RawCode  string    `json:"raw_code"`
	Norm     string    `json:"norm"`
	Count    int       `json:"count"`
	Source   string    `json:"source"`
	LastSeen time.Time `json:"last_seen"`
}

// Membership gives a user a role in another tenant (group) than their home org.
type Membership struct {
	ID          string     `json:"id"`
	UserID      string     `json:"user_id"`
	OrgID       string     `json:"org_id"`
	Role        string     `json:"role"`
	LocationIDs []string   `json:"location_ids,omitempty"`
	CreatedAt   time.Time  `json:"created_at"`
	LastUsedAt  *time.Time `json:"last_used_at,omitempty"`
}

// TenantSettings: group-level settings chosen at creation (CL-TEN-02).
type TenantSettings struct {
	OrgID       string    `json:"org_id"`
	BillingMode string    `json:"billing_mode"` // tenant | company
	Timezone    string    `json:"timezone"`
	Currency    string    `json:"currency"`
	CreatedBy   string    `json:"created_by,omitempty"`
	CreatedAt   time.Time `json:"created_at"`
}

type onboardingRepository interface {
	EntityDoc(orgID, entityID, kind string) (EntityDoc, error)
	ListEntityDocs(orgID, kind string) ([]EntityDoc, error)
	// PutEntityDoc stores d (expectVersion must match unless 0 for a new
	// doc) and appends ch to the entity's history in one write.
	PutEntityDoc(d EntityDoc, ch EntityChange, expectVersion int) error

	LocationProfiles(orgID string) (map[string]LocationProfile, error)
	// PutLocationProfile stores p; a code already used by another location
	// of the org is ErrDuplicateCode.
	PutLocationProfile(p LocationProfile) error
	// PutLocationsWithProfiles creates locations and their profiles in one
	// write (bulk upload); any duplicate name or code fails all.
	PutLocationsWithProfiles(locs []workforce.Location, ps []LocationProfile) error
	ListEstablishments(orgID string) ([]Establishment, error)
	PutEstablishment(e Establishment) error
	// ApplyOnboardingPlan upserts entities, establishments, locations and
	// profiles of one import in a single write; a name or code taken by
	// another record since the plan was made fails the whole plan.
	ApplyOnboardingPlan(p OnboardingPlan) error

	// Onboarding import jobs survive a restart: the job (status, counts,
	// first errors) and, separately, its validated plan and error report.
	PutOnboardingImport(j OnboardingImportJob) error
	ListOnboardingImports(orgID string) ([]OnboardingImportJob, error)
	DeleteOnboardingImport(orgID, id string) error
	PutOnboardingImportPayload(orgID, id string, p OnboardingImportPayload) error
	OnboardingImportPayload(orgID, id string) (OnboardingImportPayload, error)

	// Location history (R03.06): append-only, oldest first.
	AppendLocationChanges(chs []LocationChange) error
	LocationHistory(orgID, locationID string) ([]LocationChange, error)
	ListLocationHistory(orgID string) (map[string][]LocationChange, error)

	ListAliases(orgID string) ([]LocationAlias, error)
	PutAlias(a LocationAlias) error // ErrConflict when the code maps elsewhere
	DeleteAlias(orgID, id string) error
	NoteUnresolved(orgID string, raw []string, source string, now time.Time) error
	ListUnresolved(orgID string) ([]UnresolvedCode, error)

	ListMemberships(userID string) ([]Membership, error)
	Membership(userID, orgID string) (Membership, error)
	TouchMembership(userID, orgID string, now time.Time) error
	// CreateTenant stores a new org with its subscription, settings, default
	// entity and the creator's membership in one write.
	CreateTenant(o workforce.Org, sub Subscription, ts TenantSettings, def Entity, m Membership) error
	TenantSettings(orgID string) (TenantSettings, error)
	PutTenantSettings(ts TenantSettings) error
	// SetSessionOrg switches a session to another tenant.
	SetSessionOrg(hash, orgID string) error
}

func locationNormCode(s string) string {
	return strings.ToLower(strings.Join(strings.Fields(strings.NewReplacer("-", " ", "_", " ", ".", " ", "/", " ").Replace(s)), ""))
}

func entityDocKey(entityID, kind string) string { return entityID + "|" + kind }

func (f *FileStore) EntityDoc(orgID, entityID, kind string) (EntityDoc, error) {
	f.mu.RLock()
	defer f.mu.RUnlock()
	if d, ok := f.st.Org2.Docs[entityDocKey(entityID, kind)]; ok && d.OrgID == orgID {
		return d, nil
	}
	return EntityDoc{}, ErrNotFound
}

func (f *FileStore) ListEntityDocs(orgID, kind string) ([]EntityDoc, error) {
	f.mu.RLock()
	defer f.mu.RUnlock()
	out := []EntityDoc{}
	for _, d := range f.st.Org2.Docs {
		if d.OrgID == orgID && d.Kind == kind {
			out = append(out, d)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].EntityID < out[j].EntityID })
	return out, nil
}

func (f *FileStore) PutEntityDoc(d EntityDoc, ch EntityChange, expectVersion int) error {
	return f.mutate(func(st *fileState) (func(), error) {
		o := &st.Org2
		if e, ok := o.Entities[d.EntityID]; !ok || e.OrgID != d.OrgID {
			return nil, ErrNotFound
		}
		k := entityDocKey(d.EntityID, d.Kind)
		if old, ok := o.Docs[k]; ok {
			if expectVersion != old.Version {
				return nil, ErrVersionConflict
			}
		} else if expectVersion != 0 {
			return nil, ErrVersionConflict
		}
		u1 := restoreKey(o.Docs, k)
		o.Docs[k] = d
		u2 := entityAppendHistory(st, ch)
		return func() { u2(); u1() }, nil
	})
}

func (f *FileStore) LocationProfiles(orgID string) (map[string]LocationProfile, error) {
	f.mu.RLock()
	defer f.mu.RUnlock()
	out := map[string]LocationProfile{}
	for id, p := range f.st.Org2.LocProfiles {
		if p.OrgID == orgID {
			p.ScenarioTags = append([]string{}, p.ScenarioTags...)
			out[id] = p
		}
	}
	return out, nil
}

func locationCodeTaken(st *fileState, orgID, locID, code string) bool {
	if code == "" {
		return false
	}
	for id, p := range st.Org2.LocProfiles {
		if p.OrgID == orgID && id != locID && strings.EqualFold(p.Code, code) {
			if _, live := st.Locations[id]; live {
				return true
			}
		}
	}
	return false
}

func (f *FileStore) PutLocationProfile(p LocationProfile) error {
	return f.mutate(func(st *fileState) (func(), error) {
		if l, ok := st.Locations[p.LocationID]; !ok || l.OrgID != p.OrgID {
			return nil, ErrNotFound
		}
		if locationCodeTaken(st, p.OrgID, p.LocationID, p.Code) {
			return nil, ErrDuplicateCode
		}
		u := restoreKey(st.Org2.LocProfiles, p.LocationID)
		st.Org2.LocProfiles[p.LocationID] = p
		return u, nil
	})
}

func (f *FileStore) PutLocationsWithProfiles(locs []workforce.Location, ps []LocationProfile) error {
	return f.mutate(func(st *fileState) (func(), error) {
		var undo []func()
		rollback := func() {
			for i := len(undo) - 1; i >= 0; i-- {
				undo[i]()
			}
		}
		// One name/code index per org, built once: scanning the whole store
		// for every row made bulk writes quadratic on a crowded store (PG-21).
		idx := map[string]onboardingIndex{}
		for i, l := range locs {
			ix, ok := idx[l.OrgID]
			if !ok {
				ix = newOnboardingIndex(st, l.OrgID)
				idx[l.OrgID] = ix
			}
			if !onboardingClaim(ix.locByName, strings.ToLower(l.Name), l.ID) {
				rollback()
				return nil, ErrConflict
			}
			if !onboardingClaim(ix.locByCode, strings.ToUpper(ps[i].Code), l.ID) {
				rollback()
				return nil, ErrDuplicateCode
			}
			undo = append(undo, restoreKey(st.Locations, l.ID), restoreKey(st.Org2.LocProfiles, l.ID))
			st.Locations[l.ID] = l
			st.Org2.LocProfiles[l.ID] = ps[i]
		}
		return rollback, nil
	})
}

func (f *FileStore) ListAliases(orgID string) ([]LocationAlias, error) {
	f.mu.RLock()
	defer f.mu.RUnlock()
	out := []LocationAlias{}
	for _, a := range f.st.Org2.Aliases {
		if a.OrgID == orgID {
			out = append(out, a)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Norm < out[j].Norm })
	return out, nil
}

func (f *FileStore) PutAlias(a LocationAlias) error {
	return f.mutate(func(st *fileState) (func(), error) {
		if l, ok := st.Locations[a.LocationID]; !ok || l.OrgID != a.OrgID {
			return nil, ErrNotFound
		}
		for _, x := range st.Org2.Aliases {
			if x.OrgID == a.OrgID && x.Norm == a.Norm && x.ID != a.ID {
				return nil, ErrConflict
			}
		}
		u := restoreKey(st.Org2.Aliases, a.ID)
		st.Org2.Aliases[a.ID] = a
		return u, nil
	})
}

func (f *FileStore) DeleteAlias(orgID, id string) error {
	return f.mutate(func(st *fileState) (func(), error) {
		a, ok := st.Org2.Aliases[id]
		if !ok || a.OrgID != orgID {
			return nil, ErrNotFound
		}
		u := restoreKey(st.Org2.Aliases, id)
		delete(st.Org2.Aliases, id)
		return u, nil
	})
}

func (f *FileStore) NoteUnresolved(orgID string, raw []string, source string, now time.Time) error {
	if len(raw) == 0 {
		return nil
	}
	return f.mutate(func(st *fileState) (func(), error) {
		var undo []func()
		for _, r := range raw {
			n := locationNormCode(r)
			if n == "" {
				continue
			}
			k := orgID + "|" + n
			undo = append(undo, restoreKey(st.Org2.Unresolved, k))
			u := st.Org2.Unresolved[k]
			u.OrgID, u.RawCode, u.Norm, u.Source, u.LastSeen = orgID, r, n, source, now
			u.Count++
			st.Org2.Unresolved[k] = u
		}
		return func() {
			for i := len(undo) - 1; i >= 0; i-- {
				undo[i]()
			}
		}, nil
	})
}

func (f *FileStore) ListUnresolved(orgID string) ([]UnresolvedCode, error) {
	f.mu.RLock()
	defer f.mu.RUnlock()
	out := []UnresolvedCode{}
	for _, u := range f.st.Org2.Unresolved {
		if u.OrgID == orgID {
			out = append(out, u)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if !out[i].LastSeen.Equal(out[j].LastSeen) {
			return out[i].LastSeen.After(out[j].LastSeen)
		}
		return out[i].Norm < out[j].Norm
	})
	return out, nil
}

func (f *FileStore) ListMemberships(userID string) ([]Membership, error) {
	f.mu.RLock()
	defer f.mu.RUnlock()
	out := []Membership{}
	for _, m := range f.st.Org2.Memberships {
		if m.UserID == userID {
			out = append(out, m)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].CreatedAt.Before(out[j].CreatedAt) })
	return out, nil
}

func (f *FileStore) Membership(userID, orgID string) (Membership, error) {
	f.mu.RLock()
	defer f.mu.RUnlock()
	for _, m := range f.st.Org2.Memberships {
		if m.UserID == userID && m.OrgID == orgID {
			return m, nil
		}
	}
	return Membership{}, ErrNotFound
}

func (f *FileStore) TouchMembership(userID, orgID string, now time.Time) error {
	return f.mutate(func(st *fileState) (func(), error) {
		for id, m := range st.Org2.Memberships {
			if m.UserID == userID && m.OrgID == orgID {
				u := restoreKey(st.Org2.Memberships, id)
				m.LastUsedAt = &now
				st.Org2.Memberships[id] = m
				return u, nil
			}
		}
		return nil, errNoChange
	})
}

func (f *FileStore) CreateTenant(o workforce.Org, sub Subscription, ts TenantSettings, def Entity, m Membership) error {
	return f.mutate(func(st *fileState) (func(), error) {
		if _, ok := st.Users[m.UserID]; !ok {
			return nil, ErrNotFound
		}
		undo := []func(){restoreKey(st.Orgs, o.ID), restoreKey(st.Subscriptions, o.ID), restoreKey(st.Org2.Tenants, o.ID),
			restoreKey(st.Org2.Entities, def.ID), restoreKey(st.Org2.Memberships, m.ID)}
		st.Orgs[o.ID] = o
		st.Subscriptions[o.ID] = sub
		st.Org2.Tenants[o.ID] = ts
		st.Org2.Entities[def.ID] = def
		st.Org2.Memberships[m.ID] = m
		return func() {
			for i := len(undo) - 1; i >= 0; i-- {
				undo[i]()
			}
		}, nil
	})
}

func (f *FileStore) TenantSettings(orgID string) (TenantSettings, error) {
	f.mu.RLock()
	defer f.mu.RUnlock()
	if t, ok := f.st.Org2.Tenants[orgID]; ok {
		return t, nil
	}
	return TenantSettings{}, ErrNotFound
}

func (f *FileStore) PutTenantSettings(ts TenantSettings) error {
	return f.mutate(func(st *fileState) (func(), error) {
		if _, ok := st.Orgs[ts.OrgID]; !ok {
			return nil, ErrNotFound
		}
		u := restoreKey(st.Org2.Tenants, ts.OrgID)
		st.Org2.Tenants[ts.OrgID] = ts
		return u, nil
	})
}

func (f *FileStore) SetSessionOrg(hash, orgID string) error {
	return f.mutate(func(st *fileState) (func(), error) {
		s, ok := st.Sessions[hash]
		if !ok {
			return nil, ErrNotFound
		}
		u := restoreKey(st.Sessions, hash)
		s.OrgID = orgID
		st.Sessions[hash] = s
		return u, nil
	})
}

func (f *FileStore) ListEstablishments(orgID string) ([]Establishment, error) {
	f.mu.RLock()
	defer f.mu.RUnlock()
	out := []Establishment{}
	for _, e := range f.st.Org2.Establishments {
		if e.OrgID == orgID {
			out = append(out, e)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Code < out[j].Code })
	return out, nil
}

func (f *FileStore) PutEstablishment(e Establishment) error {
	return f.mutate(func(st *fileState) (func(), error) {
		if ent, ok := st.Org2.Entities[e.EntityID]; !ok || ent.OrgID != e.OrgID {
			return nil, ErrNotFound
		}
		for id, x := range st.Org2.Establishments {
			if id != e.ID && x.OrgID == e.OrgID && x.EntityID == e.EntityID && strings.EqualFold(x.Code, e.Code) {
				return nil, ErrDuplicateCode
			}
		}
		u := restoreKey(st.Org2.Establishments, e.ID)
		st.Org2.Establishments[e.ID] = e
		return u, nil
	})
}

// onboardingIndex holds the org's names and codes for conflict checks in
// one pass instead of a scan per row.
type onboardingIndex struct {
	locByName, locByCode, entByCode, entByName map[string]string
}

func newOnboardingIndex(st *fileState, orgID string) onboardingIndex {
	ix := onboardingIndex{map[string]string{}, map[string]string{}, map[string]string{}, map[string]string{}}
	for id, l := range st.Locations {
		if l.OrgID == orgID {
			ix.locByName[strings.ToLower(l.Name)] = id
		}
	}
	for id, p := range st.Org2.LocProfiles {
		if _, live := st.Locations[id]; live && p.OrgID == orgID && p.Code != "" {
			ix.locByCode[strings.ToUpper(p.Code)] = id
		}
	}
	for id, e := range st.Org2.Entities {
		if e.OrgID == orgID {
			ix.entByName[strings.ToLower(e.Name)] = id
			if e.Code != "" {
				ix.entByCode[strings.ToUpper(e.Code)] = id
			}
		}
	}
	return ix
}

// claim records key -> id, failing when another id holds it.
func onboardingClaim(m map[string]string, key, id string) bool {
	if key == "" {
		return true
	}
	if cur, ok := m[key]; ok && cur != id {
		return false
	}
	m[key] = id
	return true
}

func (f *FileStore) ApplyOnboardingPlan(p OnboardingPlan) error {
	return f.mutate(func(st *fileState) (func(), error) {
		ix := newOnboardingIndex(st, p.OrgID)
		var undo []func()
		rollback := func() {
			for i := len(undo) - 1; i >= 0; i-- {
				undo[i]()
			}
		}
		o := &st.Org2
		for _, e := range p.Entities {
			if e.OrgID != p.OrgID || !onboardingClaim(ix.entByName, strings.ToLower(e.Name), e.ID) {
				rollback()
				return nil, ErrConflict
			}
			if !onboardingClaim(ix.entByCode, strings.ToUpper(e.Code), e.ID) {
				rollback()
				return nil, ErrDuplicateCode
			}
			undo = append(undo, restoreKey(o.Entities, e.ID))
			o.Entities[e.ID] = entityClone(e)
		}
		for _, ch := range p.EntityChanges {
			undo = append(undo, entityAppendHistory(st, ch))
		}
		for _, e := range p.Establishments {
			undo = append(undo, restoreKey(o.Establishments, e.ID))
			o.Establishments[e.ID] = e
		}
		for i, l := range p.Locations {
			if l.OrgID != p.OrgID || !onboardingClaim(ix.locByName, strings.ToLower(l.Name), l.ID) {
				rollback()
				return nil, ErrConflict
			}
			if !onboardingClaim(ix.locByCode, strings.ToUpper(p.Profiles[i].Code), l.ID) {
				rollback()
				return nil, ErrDuplicateCode
			}
			undo = append(undo, restoreKey(st.Locations, l.ID), restoreKey(o.LocProfiles, l.ID))
			st.Locations[l.ID] = l
			o.LocProfiles[l.ID] = p.Profiles[i]
		}
		for _, ch := range p.LocationChanges {
			if ch.OrgID != p.OrgID {
				rollback()
				return nil, ErrNotFound
			}
			undo = append(undo, locationAppendHistory(st, ch))
		}
		return rollback, nil
	})
}

// ---------- onboarding import jobs ----------

// OnboardingImportJob is the stored part of one onboarding workbook import.
type OnboardingImportJob struct {
	ID         string         `json:"id"`
	OrgID      string         `json:"org_id"`
	Status     string         `json:"status"` // queued | validating | ready | invalid | committing | done | failed | expired
	Filename   string         `json:"filename"`
	Rows       int            `json:"rows"`      // location rows found
	Processed  int            `json:"processed"` // rows validated so far
	Counts     map[string]int `json:"counts"`
	ErrorCount int            `json:"error_count"`
	Errors     []string       `json:"errors"` // the first few; the CSV report has all
	Message    string         `json:"message,omitempty"`
	CreatedBy  string         `json:"created_by"`
	CreatedAt  time.Time      `json:"created_at"`
	FinishedAt *time.Time     `json:"finished_at,omitempty"`
	Committed  *time.Time     `json:"committed_at,omitempty"`
}

// OnboardingImportPayload is a job's validated plan (nil when invalid) and
// its CSV error report.
type OnboardingImportPayload struct {
	Plan   *OnboardingPlan `json:"plan,omitempty"`
	Report []byte          `json:"report,omitempty"`
}

var importIDRe = regexp.MustCompile(`^imp_[0-9a-f]{24}$`)

func (f *FileStore) importPayloadPath(id string) (string, error) {
	if !importIDRe.MatchString(id) {
		return "", ErrNotFound
	}
	return filepath.Join(filepath.Dir(f.path), "imports", id+".json"), nil
}

func (f *FileStore) PutOnboardingImport(j OnboardingImportJob) error {
	return f.mutate(func(st *fileState) (func(), error) {
		if cur, ok := st.Org2.Imports[j.ID]; ok && cur.OrgID != j.OrgID {
			return nil, ErrNotFound
		}
		u := restoreKey(st.Org2.Imports, j.ID)
		j.Counts = cloneCounts(j.Counts)
		j.Errors = append([]string{}, j.Errors...)
		st.Org2.Imports[j.ID] = j
		return u, nil
	})
}

func cloneCounts(m map[string]int) map[string]int {
	out := make(map[string]int, len(m))
	for k, v := range m {
		out[k] = v
	}
	return out
}

func (f *FileStore) ListOnboardingImports(orgID string) ([]OnboardingImportJob, error) {
	f.mu.RLock()
	defer f.mu.RUnlock()
	out := []OnboardingImportJob{}
	for _, j := range f.st.Org2.Imports {
		if j.OrgID == orgID {
			j.Counts = cloneCounts(j.Counts)
			j.Errors = append([]string{}, j.Errors...)
			out = append(out, j)
		}
	}
	sort.Slice(out, func(i, k int) bool { return out[i].CreatedAt.After(out[k].CreatedAt) })
	return out, nil
}

func (f *FileStore) DeleteOnboardingImport(orgID, id string) error {
	err := f.mutate(func(st *fileState) (func(), error) {
		j, ok := st.Org2.Imports[id]
		if !ok || j.OrgID != orgID {
			return nil, ErrNotFound
		}
		u := restoreKey(st.Org2.Imports, id)
		delete(st.Org2.Imports, id)
		return u, nil
	})
	if err != nil {
		return err
	}
	if p, perr := f.importPayloadPath(id); perr == nil {
		_ = os.Remove(p)
	}
	return nil
}

// PutOnboardingImportPayload writes the plan beside the state file: a
// 10,000-location plan is several megabytes and must not be rewritten with
// every other change to the state.
func (f *FileStore) PutOnboardingImportPayload(orgID, id string, p OnboardingImportPayload) error {
	path, err := f.importPayloadPath(id)
	if err != nil {
		return err
	}
	f.mu.RLock()
	j, ok := f.st.Org2.Imports[id]
	f.mu.RUnlock()
	if !ok || j.OrgID != orgID || (p.Plan != nil && p.Plan.OrgID != orgID) {
		return ErrNotFound
	}
	b, err := json.Marshal(p)
	if err != nil {
		return fmt.Errorf("encode import payload: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return fmt.Errorf("import payload directory: %w", err)
	}
	return writeFileAtomic(path, b)
}

func (f *FileStore) OnboardingImportPayload(orgID, id string) (OnboardingImportPayload, error) {
	var p OnboardingImportPayload
	path, err := f.importPayloadPath(id)
	if err != nil {
		return p, err
	}
	f.mu.RLock()
	j, ok := f.st.Org2.Imports[id]
	f.mu.RUnlock()
	if !ok || j.OrgID != orgID {
		return p, ErrNotFound
	}
	b, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return p, ErrNotFound
	}
	if err != nil {
		return p, fmt.Errorf("read import payload: %w", err)
	}
	if err := json.Unmarshal(b, &p); err != nil {
		return p, fmt.Errorf("decode import payload: %w", err)
	}
	if p.Plan != nil && p.Plan.OrgID != orgID {
		return OnboardingImportPayload{}, ErrNotFound
	}
	return p, nil
}

// ---------- location history ----------

func locationAppendHistory(st *fileState, ch LocationChange) func() {
	key := ch.LocationID
	old, had := st.Org2.LocHistory[key]
	n := len(old)
	ch.Version = n + 1
	ch.Changes = append([]FieldChange{}, ch.Changes...)
	st.Org2.LocHistory[key] = append(old, ch)
	return func() {
		if had {
			st.Org2.LocHistory[key] = st.Org2.LocHistory[key][:n]
		} else {
			delete(st.Org2.LocHistory, key)
		}
	}
}

func (f *FileStore) AppendLocationChanges(chs []LocationChange) error {
	return f.mutate(func(st *fileState) (func(), error) {
		var undo []func()
		rollback := func() {
			for i := len(undo) - 1; i >= 0; i-- {
				undo[i]()
			}
		}
		for _, ch := range chs {
			l, ok := st.Locations[ch.LocationID]
			if (!ok || l.OrgID != ch.OrgID) && ch.Action != "deleted" {
				rollback()
				return nil, ErrNotFound
			}
			undo = append(undo, locationAppendHistory(st, ch))
		}
		return rollback, nil
	})
}

func (f *FileStore) LocationHistory(orgID, locationID string) ([]LocationChange, error) {
	f.mu.RLock()
	defer f.mu.RUnlock()
	out := []LocationChange{}
	for _, ch := range f.st.Org2.LocHistory[locationID] {
		if ch.OrgID == orgID {
			ch.Changes = append([]FieldChange{}, ch.Changes...)
			out = append(out, ch)
		}
	}
	return out, nil
}

// ListLocationHistory returns every location's history of an org (for
// rendering past periods with the address then in force).
func (f *FileStore) ListLocationHistory(orgID string) (map[string][]LocationChange, error) {
	f.mu.RLock()
	defer f.mu.RUnlock()
	out := map[string][]LocationChange{}
	for id, chs := range f.st.Org2.LocHistory {
		for _, ch := range chs {
			if ch.OrgID == orgID {
				out[id] = append(out[id], ch)
			}
		}
	}
	return out, nil
}
