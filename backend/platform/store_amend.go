// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

// Persistence for amendments after lock (phase 2 O2). Records live in
// fileState.Amend (platform.json, key "amend"). Every read is org-scoped and
// an id from another org is ErrNotFound. An amendment never changes the
// original bundle or its lock; it only points at them.

import (
	"sort"
	"time"
)

// AmendChangeSummary counts what changed between the original pack's source
// data and the amended source data, within the original pack's locations
// and periods.
type AmendChangeSummary struct {
	RowsAdded   int            `json:"rows_added"`
	RowsRemoved int            `json:"rows_removed"`
	RowsChanged int            `json:"rows_changed"`
	Fields      map[string]int `json:"fields_changed"` // field name → rows in which it changed
	Employees   int            `json:"employees_changed"`
	Examples    []string       `json:"examples,omitempty"` // "EMP001 2025-10: gross, net_paid" (bounded)
}

// PackAmendment is one amended version of a locked pack.
type PackAmendment struct {
	ID                string             `json:"id"`
	OrgID             string             `json:"org_id"`
	OriginalBundleID  string             `json:"original_bundle_id"`
	AmendedBundleID   string             `json:"amended_bundle_id"`
	Number            int                `json:"number"` // 1 = first amended version of the original
	Reason            string             `json:"reason"`
	ReferenceKind     string             `json:"reference_kind"`
	Reference         string             `json:"reference"`
	DatasetID         string             `json:"dataset_id"`
	OriginalDatasetID string             `json:"original_dataset_id"`
	Changes           AmendChangeSummary `json:"changes"`
	LocationIDs       []string           `json:"location_ids"`
	PeriodFrom        string             `json:"period_from"`
	PeriodTo          string             `json:"period_to"`
	CreatedBy         string             `json:"created_by"`
	CreatedName       string             `json:"created_name,omitempty"`
	CreatedAt         time.Time          `json:"created_at"`
}

type amendState struct {
	Amendments map[string]PackAmendment `json:"amendments"`
}

func (s *amendState) init() {
	if s.Amendments == nil {
		s.Amendments = map[string]PackAmendment{}
	}
}

type amendRepository interface {
	PutPackAmendment(a PackAmendment) error
	PackAmendment(orgID, id string) (PackAmendment, error)
	// ListPackAmendments lists one org's amendments, oldest first.
	ListPackAmendments(orgID string) ([]PackAmendment, error)
}

func (f *FileStore) PutPackAmendment(a PackAmendment) error {
	return f.mutate(func(st *fileState) (func(), error) {
		st.Amend.init()
		if old, ok := st.Amend.Amendments[a.ID]; ok && old.OrgID != a.OrgID {
			return nil, ErrNotFound
		}
		u := restoreKey(st.Amend.Amendments, a.ID)
		st.Amend.Amendments[a.ID] = a
		return u, nil
	})
}

func (f *FileStore) PackAmendment(orgID, id string) (PackAmendment, error) {
	f.mu.RLock()
	defer f.mu.RUnlock()
	a, ok := f.st.Amend.Amendments[id]
	if !ok || a.OrgID != orgID {
		return PackAmendment{}, ErrNotFound
	}
	return a, nil
}

func (f *FileStore) ListPackAmendments(orgID string) ([]PackAmendment, error) {
	f.mu.RLock()
	defer f.mu.RUnlock()
	out := []PackAmendment{}
	for _, a := range f.st.Amend.Amendments {
		if a.OrgID == orgID {
			out = append(out, a)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if !out[i].CreatedAt.Equal(out[j].CreatedAt) {
			return out[i].CreatedAt.Before(out[j].CreatedAt)
		}
		return out[i].ID < out[j].ID
	})
	return out, nil
}
