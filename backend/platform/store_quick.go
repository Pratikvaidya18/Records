// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

// Persistence for saved bundle presets (phase 2 Q). They live in
// fileState.Quick (platform.json, key "quick"). Every read is org-scoped and
// an id from another org is ErrNotFound.

import (
	"fmt"
	"sort"
	"time"
)

// PresetSchedule generates a saved preset once per wage period, after the
// period has closed, on or after Day of the following month.
type PresetSchedule struct {
	Monthly bool `json:"monthly"`
	Day     int  `json:"day"` // 1..28
}

// PresetRun records one scheduled generation of a saved preset. State is
// started (a bundle was created) or waiting (nothing could be created yet:
// Reason says why; the scheduler tries again on its next pass).
type PresetRun struct {
	Period   string    `json:"period"`
	State    string    `json:"state"` // started | waiting
	BundleID string    `json:"bundle_id,omitempty"`
	Reason   string    `json:"reason,omitempty"`
	At       time.Time `json:"at"`
	Notified bool      `json:"notified,omitempty"`
}

// BundlePreset is a saved bundle definition: what to generate (a quick
// preset's selection or the builder's Acts and inspection), where (locations
// or zones, empty = every location in the owner's scope) and for which
// period (a rule evaluated at run time, or a fixed range).
type BundlePreset struct {
	ID          string          `json:"id"`
	OrgID       string          `json:"org_id"`
	OwnerID     string          `json:"owner_id"`
	OwnerName   string          `json:"owner_name,omitempty"`
	Name        string          `json:"name"`
	Visibility  string          `json:"visibility"` // org | private
	Base        string          `json:"base"`       // quick preset id, or "custom"
	Inspection  string          `json:"inspection,omitempty"`
	ActCodes    []string        `json:"act_codes,omitempty"`
	LocationIDs []string        `json:"location_ids,omitempty"`
	Zones       []string        `json:"zones,omitempty"`
	Contractor  string          `json:"contractor,omitempty"`
	DatasetID   string          `json:"dataset_id,omitempty"` // "" = the newest dataset holding the period
	PeriodRule  string          `json:"period_rule"`          // see quickPeriodRules
	PeriodFrom  string          `json:"period_from,omitempty"`
	PeriodTo    string          `json:"period_to,omitempty"`
	Schedule    *PresetSchedule `json:"schedule,omitempty"`
	Runs        []PresetRun     `json:"runs,omitempty"` // scheduled runs, newest last (bounded)
	LastBundle  string          `json:"last_bundle_id,omitempty"`
	CreatedAt   time.Time       `json:"created_at"`
	UpdatedAt   time.Time       `json:"updated_at"`
}

const quickMaxRuns = 24

type quickState struct {
	Presets map[string]BundlePreset `json:"presets"`
	Links   map[string]PackLink     `json:"links"` // by token hash (bundle_packs.go)
}

func (q *quickState) init() {
	if q.Presets == nil {
		q.Presets = map[string]BundlePreset{}
	}
	if q.Links == nil {
		q.Links = map[string]PackLink{}
	}
}

const quickMaxLinks = 5000

type quickRepository interface {
	PutBundlePreset(p BundlePreset) error
	BundlePreset(orgID, id string) (BundlePreset, error)
	// ListBundlePresets lists one org's presets, or every org's for "*"
	// (the scheduler), newest first.
	ListBundlePresets(orgID string) ([]BundlePreset, error)
	DeleteBundlePreset(orgID, id string) error
	// UpdateBundlePreset applies fn under the store lock; an error from fn
	// leaves the preset unchanged and is returned.
	UpdateBundlePreset(orgID, id string, fn func(*BundlePreset) error) (BundlePreset, error)
	// PutPackLink stores an expiring pack link (expired links are pruned).
	PutPackLink(l PackLink) error
	PackLink(hash string) (PackLink, error)
}

func (f *FileStore) PutPackLink(l PackLink) error {
	return f.mutate(func(st *fileState) (func(), error) {
		before := make(map[string]PackLink, len(st.Quick.Links))
		for k, v := range st.Quick.Links {
			before[k] = v
		}
		now := f.clock()
		for k, v := range st.Quick.Links {
			if !now.Before(v.ExpiresAt) {
				delete(st.Quick.Links, k)
			}
		}
		if len(st.Quick.Links) >= quickMaxLinks {
			return nil, fmt.Errorf("too many open download links")
		}
		st.Quick.Links[l.Hash] = l
		return func() { st.Quick.Links = before }, nil
	})
}

func (f *FileStore) PackLink(hash string) (PackLink, error) {
	f.mu.RLock()
	defer f.mu.RUnlock()
	l, ok := f.st.Quick.Links[hash]
	if !ok {
		return PackLink{}, ErrNotFound
	}
	return l, nil
}

func (f *FileStore) PutBundlePreset(p BundlePreset) error {
	return f.mutate(func(st *fileState) (func(), error) {
		if old, ok := st.Quick.Presets[p.ID]; ok && old.OrgID != p.OrgID {
			return nil, ErrNotFound
		}
		u := restoreKey(st.Quick.Presets, p.ID)
		st.Quick.Presets[p.ID] = p
		return u, nil
	})
}

func (f *FileStore) BundlePreset(orgID, id string) (BundlePreset, error) {
	f.mu.RLock()
	defer f.mu.RUnlock()
	p, ok := f.st.Quick.Presets[id]
	if !ok || p.OrgID != orgID {
		return BundlePreset{}, ErrNotFound
	}
	return p, nil
}

func (f *FileStore) ListBundlePresets(orgID string) ([]BundlePreset, error) {
	f.mu.RLock()
	defer f.mu.RUnlock()
	out := []BundlePreset{}
	for _, p := range f.st.Quick.Presets {
		if orgID == "*" || p.OrgID == orgID {
			out = append(out, p)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if !out[i].CreatedAt.Equal(out[j].CreatedAt) {
			return out[i].CreatedAt.After(out[j].CreatedAt)
		}
		return out[i].ID < out[j].ID
	})
	return out, nil
}

func (f *FileStore) DeleteBundlePreset(orgID, id string) error {
	return f.mutate(func(st *fileState) (func(), error) {
		p, ok := st.Quick.Presets[id]
		if !ok || p.OrgID != orgID {
			return nil, ErrNotFound
		}
		u := restoreKey(st.Quick.Presets, id)
		delete(st.Quick.Presets, id)
		return u, nil
	})
}

func (f *FileStore) UpdateBundlePreset(orgID, id string, fn func(*BundlePreset) error) (BundlePreset, error) {
	var out BundlePreset
	err := f.mutate(func(st *fileState) (func(), error) {
		p, ok := st.Quick.Presets[id]
		if !ok || p.OrgID != orgID {
			return nil, ErrNotFound
		}
		p.ActCodes = append([]string(nil), p.ActCodes...)
		p.LocationIDs = append([]string(nil), p.LocationIDs...)
		p.Zones = append([]string(nil), p.Zones...)
		p.Runs = append([]PresetRun(nil), p.Runs...)
		if err := fn(&p); err != nil {
			return nil, err
		}
		if len(p.Runs) > quickMaxRuns {
			p.Runs = p.Runs[len(p.Runs)-quickMaxRuns:]
		}
		u := restoreKey(st.Quick.Presets, id)
		st.Quick.Presets[id] = p
		out = p
		return u, nil
	})
	return out, err
}
