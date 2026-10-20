// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

// Managed-service cases (phase 2, workstream C; KAR01/KAR02) and return
// workbench drafts (RET02). Both live in platform.json under "service"
// (one field of fileState). A case belongs to two orgs: the client org that
// asked and the Karma org that works it; every read names one of them and an
// id of the other side is reported as ErrNotFound.

import (
	"encoding/json"
	"sort"
	"time"
)

// CaseSubject is what a request is about (all optional).
type CaseSubject struct {
	EntityID     string `json:"entity_id,omitempty"`
	LocationID   string `json:"location_id,omitempty"`
	LocationName string `json:"location_name,omitempty"`
	Period       string `json:"period,omitempty"`
	BundleID     string `json:"bundle_id,omitempty"`
}

// CaseEvent is one entry of a case timeline. Internal entries are Karma-only.
type CaseEvent struct {
	ID        string    `json:"id"`
	At        time.Time `json:"at"`
	Kind      string    `json:"kind"` // created | note | status | assigned | escalated | escalation_resolved | info_requested | client_reply | attached | handoff | priority | due
	Side      string    `json:"side"` // client | karma
	ActorID   string    `json:"actor_id"`
	ActorName string    `json:"actor_name"`
	Text      string    `json:"text"`
	Internal  bool      `json:"internal"`
	From      string    `json:"from,omitempty"`
	To        string    `json:"to,omitempty"`
}

// CaseHandoff records a change of the person working the case.
type CaseHandoff struct {
	At       time.Time `json:"at"`
	FromID   string    `json:"from_id,omitempty"`
	FromName string    `json:"from_name,omitempty"`
	ToID     string    `json:"to_id"`
	ToName   string    `json:"to_name"`
	ByID     string    `json:"by_id"`
	ByName   string    `json:"by_name"`
	Note     string    `json:"note,omitempty"`
}

// CaseEscalation is the open (or last) escalation of a case.
type CaseEscalation struct {
	Level        string     `json:"level"` // manager | policy_legal | client
	Reason       string     `json:"reason"`
	RaisedByID   string     `json:"raised_by_id"`
	RaisedByName string     `json:"raised_by_name"`
	RaisedAt     time.Time  `json:"raised_at"`
	ResolvedAt   *time.Time `json:"resolved_at,omitempty"`
	ResolvedBy   string     `json:"resolved_by,omitempty"`
	Resolution   string     `json:"resolution,omitempty"`
}

// CaseAttachment is an output of the client org delivered with the case.
type CaseAttachment struct {
	ID      string    `json:"id"`
	Kind    string    `json:"kind"` // bundle | return_generation | notice_pack | workbench
	RefID   string    `json:"ref_id"`
	Label   string    `json:"label"`
	SHA256  string    `json:"sha256,omitempty"`
	AddedBy string    `json:"added_by"`
	AddedAt time.Time `json:"added_at"`
}

// ServiceCase is one client service request and the Karma case working it.
type ServiceCase struct {
	ID            string           `json:"id"`
	Number        int              `json:"number"`
	ClientOrgID   string           `json:"client_org_id"`
	ClientOrgName string           `json:"client_org_name"`
	KarmaOrgID    string           `json:"karma_org_id"`
	Type          string           `json:"type"`
	Title         string           `json:"title"`
	Notes         string           `json:"notes"`
	Subject       CaseSubject      `json:"subject"`
	Status        string           `json:"status"`
	Priority      string           `json:"priority"`
	AssigneeID    string           `json:"assignee_id,omitempty"`
	AssigneeName  string           `json:"assignee_name,omitempty"`
	DueAt         time.Time        `json:"due_at"`
	Escalation    *CaseEscalation  `json:"escalation,omitempty"`
	Timeline      []CaseEvent      `json:"timeline"`
	Handoffs      []CaseHandoff    `json:"handoffs"`
	Attachments   []CaseAttachment `json:"attachments"`
	CreatedByID   string           `json:"created_by_id"`
	CreatedByName string           `json:"created_by_name"`
	CreatedAt     time.Time        `json:"created_at"`
	UpdatedAt     time.Time        `json:"updated_at"`
	ClosedAt      *time.Time       `json:"closed_at,omitempty"`
}

// WorkbenchVersion is one saved version of a draft's values.
type WorkbenchVersion struct {
	N         int                   `json:"n"`
	SavedAt   time.Time             `json:"saved_at"`
	SavedBy   string                `json:"saved_by"`
	SavedName string                `json:"saved_name"`
	Note      string                `json:"note,omitempty"`
	Values    map[string]string     `json:"values"`
	Tables    map[string][][]string `json:"tables"`
	Edited    []string              `json:"edited"` // field ids the user changed from the prefill
	Hash      string                `json:"hash"`
}

// WorkbenchGeneration is the latest generated file of a draft.
type WorkbenchGeneration struct {
	ID        string    `json:"id"`
	Version   int       `json:"version"`
	Name      string    `json:"name"`
	SHA256    string    `json:"sha256"`
	Size      int       `json:"size"`
	CreatedAt time.Time `json:"created_at"`
	CreatedBy string    `json:"created_by"`
	Template  string    `json:"template_sha256"`
}

// WorkbenchDraft is one return being prepared in the workbench for a form,
// location and period. Versions are kept newest last.
type WorkbenchDraft struct {
	ID          string                `json:"id"`
	OrgID       string                `json:"org_id"`
	FormID      string                `json:"form_id"`
	LocationID  string                `json:"location_id"`
	Period      string                `json:"period"` // last month of the return period, YYYY-MM
	ReturnID    string                `json:"return_id,omitempty"`
	Path        string                `json:"path,omitempty"` // derived (prefilled from data) | direct (entry only)
	Prefill     map[string]string     `json:"prefill"`
	PrefillFrom string                `json:"prefill_from,omitempty"` // dataset id
	PrefillAt   time.Time             `json:"prefill_at"`
	Versions    []WorkbenchVersion    `json:"versions"`
	Generations []WorkbenchGeneration `json:"generations"`
	CreatedBy   string                `json:"created_by"`
	CreatedAt   time.Time             `json:"created_at"`
	UpdatedAt   time.Time             `json:"updated_at"`
}

type serviceState struct {
	Cases   map[string]ServiceCase    `json:"cases"`
	CaseSeq int                       `json:"case_seq"`
	Drafts  map[string]WorkbenchDraft `json:"drafts"`
	// CL-RET-02/03: filing details and evidence per return item (key org|return id).
	Filings map[string]ReturnFiling `json:"filings"`
	// Returns form editor: one edit record per org and universe return (key org|return id).
	FormEdits map[string]ReturnFormEdit `json:"form_edits,omitempty"`
	// OPS queues: per-item owner, tags and notes (key karma org|queue|client org|item key),
	// client notes (key karma org|client org) and QA reruns.
	OpsItems map[string]OpsItemState `json:"ops_items"`
	OpsNotes map[string][]OpsNote    `json:"ops_notes"`
	QARuns   []QARun                 `json:"qa_runs"`
}

func (s *serviceState) init() {
	if s.Filings == nil {
		s.Filings = map[string]ReturnFiling{}
	}
	if s.FormEdits == nil {
		s.FormEdits = map[string]ReturnFormEdit{}
	}
	if s.OpsItems == nil {
		s.OpsItems = map[string]OpsItemState{}
	}
	if s.OpsNotes == nil {
		s.OpsNotes = map[string][]OpsNote{}
	}
	if s.Cases == nil {
		s.Cases = map[string]ServiceCase{}
	}
	if s.Drafts == nil {
		s.Drafts = map[string]WorkbenchDraft{}
	}
}

// serviceRepository is the managed-service and workbench part of Repository.
type serviceRepository interface {
	// CreateCase stores a new case and assigns its number.
	CreateCase(c ServiceCase) (ServiceCase, error)
	// Case reads a case by id (no org check; callers check both sides).
	Case(id string) (ServiceCase, error)
	ListCases(match func(ServiceCase) bool) ([]ServiceCase, error)
	// UpdateCase is an atomic read-modify-write of one case.
	UpdateCase(id string, fn func(*ServiceCase) error) (ServiceCase, error)

	ListDrafts(orgID string) ([]WorkbenchDraft, error)
	Draft(orgID, id string) (WorkbenchDraft, error)
	// PutDraft creates a draft unless one exists for its org, form, location
	// and period, in which case that one is returned with ErrConflict.
	PutDraft(d WorkbenchDraft) (WorkbenchDraft, error)
	UpdateDraft(orgID, id string, fn func(*WorkbenchDraft) error) (WorkbenchDraft, error)

	// ServiceRead runs fn on a deep copy of the filings and ops state;
	// ServiceMutate applies fn atomically (nothing changes when fn or the
	// write fails).
	ServiceRead(fn func(st *serviceState))
	ServiceMutate(fn func(st *serviceState) error) error
}

// cloneCase deep-copies through JSON so callers never share slices with the store.
func svcCloneCase(c ServiceCase) ServiceCase {
	var out ServiceCase
	b, _ := json.Marshal(c)
	_ = json.Unmarshal(b, &out)
	return out
}

func wbCloneDraft(d WorkbenchDraft) WorkbenchDraft {
	var out WorkbenchDraft
	b, _ := json.Marshal(d)
	_ = json.Unmarshal(b, &out)
	return out
}

func (f *FileStore) CreateCase(c ServiceCase) (ServiceCase, error) {
	err := f.mutate(func(st *fileState) (func(), error) {
		old := st.Service.CaseSeq
		st.Service.CaseSeq++
		c.Number = st.Service.CaseSeq
		u := restoreKey(st.Service.Cases, c.ID)
		st.Service.Cases[c.ID] = svcCloneCase(c)
		return func() { u(); st.Service.CaseSeq = old }, nil
	})
	return c, err
}

func (f *FileStore) Case(id string) (ServiceCase, error) {
	f.mu.RLock()
	defer f.mu.RUnlock()
	if c, ok := f.st.Service.Cases[id]; ok {
		return svcCloneCase(c), nil
	}
	return ServiceCase{}, ErrNotFound
}

func (f *FileStore) ListCases(match func(ServiceCase) bool) ([]ServiceCase, error) {
	f.mu.RLock()
	defer f.mu.RUnlock()
	out := []ServiceCase{}
	for _, c := range f.st.Service.Cases {
		if match == nil || match(c) {
			out = append(out, svcCloneCase(c))
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Number > out[j].Number })
	return out, nil
}

func (f *FileStore) UpdateCase(id string, fn func(*ServiceCase) error) (ServiceCase, error) {
	var out ServiceCase
	err := f.mutate(func(st *fileState) (func(), error) {
		c, ok := st.Service.Cases[id]
		if !ok {
			return nil, ErrNotFound
		}
		c = svcCloneCase(c)
		if err := fn(&c); err != nil {
			return nil, err
		}
		u := restoreKey(st.Service.Cases, id)
		st.Service.Cases[id] = c
		out = svcCloneCase(c)
		return u, nil
	})
	return out, err
}

func (f *FileStore) ListDrafts(orgID string) ([]WorkbenchDraft, error) {
	f.mu.RLock()
	defer f.mu.RUnlock()
	out := []WorkbenchDraft{}
	for _, d := range f.st.Service.Drafts {
		if d.OrgID == orgID {
			out = append(out, wbCloneDraft(d))
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].UpdatedAt.After(out[j].UpdatedAt) })
	return out, nil
}

func (f *FileStore) Draft(orgID, id string) (WorkbenchDraft, error) {
	f.mu.RLock()
	defer f.mu.RUnlock()
	if d, ok := f.st.Service.Drafts[id]; ok && d.OrgID == orgID {
		return wbCloneDraft(d), nil
	}
	return WorkbenchDraft{}, ErrNotFound
}

func (f *FileStore) PutDraft(d WorkbenchDraft) (WorkbenchDraft, error) {
	var out WorkbenchDraft
	err := f.mutate(func(st *fileState) (func(), error) {
		for _, x := range st.Service.Drafts {
			if x.OrgID == d.OrgID && x.FormID == d.FormID && x.LocationID == d.LocationID && x.Period == d.Period && x.Path == d.Path {
				out = wbCloneDraft(x)
				return nil, ErrConflict
			}
		}
		u := restoreKey(st.Service.Drafts, d.ID)
		st.Service.Drafts[d.ID] = wbCloneDraft(d)
		out = d
		return u, nil
	})
	return out, err
}

func (f *FileStore) UpdateDraft(orgID, id string, fn func(*WorkbenchDraft) error) (WorkbenchDraft, error) {
	var out WorkbenchDraft
	err := f.mutate(func(st *fileState) (func(), error) {
		d, ok := st.Service.Drafts[id]
		if !ok || d.OrgID != orgID {
			return nil, ErrNotFound
		}
		d = wbCloneDraft(d)
		if err := fn(&d); err != nil {
			return nil, err
		}
		u := restoreKey(st.Service.Drafts, id)
		st.Service.Drafts[id] = d
		out = wbCloneDraft(d)
		return u, nil
	})
	return out, err
}

func cloneServiceAux(st *serviceState) serviceState {
	aux := serviceState{Filings: st.Filings, OpsItems: st.OpsItems, OpsNotes: st.OpsNotes, QARuns: st.QARuns, FormEdits: st.FormEdits}
	var out serviceState
	b, _ := json.Marshal(aux)
	_ = json.Unmarshal(b, &out)
	out.init()
	return out
}

func (f *FileStore) ServiceRead(fn func(st *serviceState)) {
	f.mu.RLock()
	c := cloneServiceAux(&f.st.Service)
	f.mu.RUnlock()
	fn(&c)
}

func (f *FileStore) ServiceMutate(fn func(st *serviceState) error) error {
	return f.mutate(func(st *fileState) (func(), error) {
		work := cloneServiceAux(&st.Service)
		if err := fn(&work); err != nil {
			return nil, err
		}
		old := cloneServiceAux(&st.Service)
		st.Service.Filings, st.Service.OpsItems, st.Service.OpsNotes, st.Service.QARuns = work.Filings, work.OpsItems, work.OpsNotes, work.QARuns
		st.Service.FormEdits = work.FormEdits
		return func() {
			st.Service.Filings, st.Service.OpsItems, st.Service.OpsNotes, st.Service.QARuns = old.Filings, old.OpsItems, old.OpsNotes, old.QARuns
			st.Service.FormEdits = old.FormEdits
		}, nil
	})
}
