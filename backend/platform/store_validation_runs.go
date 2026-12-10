// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

import (
	"sort"
	"time"
)

// ValidationRun is the summary of one POST /validations: which client,
// dataset, months and locations were checked, how many findings block the
// registers, and whether someone marked those failures reviewed. The
// findings themselves are not kept; the portfolio only needs to tell
// "Checks not run" from "Validation issues" for a month (staging
// spot-check t39, item 2).
type ValidationRun struct {
	ID          string     `json:"id"`
	OrgID       string     `json:"org_id"`
	EntityID    string     `json:"entity_id,omitempty"`
	DatasetID   string     `json:"dataset_id"`
	Periods     []string   `json:"periods"`
	LocationIDs []string   `json:"location_ids"`
	Tier        string     `json:"tier"`
	Findings    int        `json:"findings"`
	Blocking    int        `json:"blocking"`
	RanBy       string     `json:"ran_by"`
	RanAt       time.Time  `json:"ran_at"`
	Reviewed    bool       `json:"reviewed"`
	ReviewedBy  string     `json:"reviewed_by,omitempty"`
	ReviewedAt  *time.Time `json:"reviewed_at,omitempty"`
}

type validationRunRepository interface {
	PutValidationRun(v ValidationRun) error
	ListValidationRuns(orgID string) ([]ValidationRun, error) // newest first
	UpdateValidationRun(orgID, id string, fn func(*ValidationRun) error) (ValidationRun, error)
}

// validationRunsKept is how many summaries an org keeps; older ones are
// dropped when a new run is stored.
const validationRunsKept = 200

var (
	mValRuns = func(r *reviewState) map[string]ValidationRun { return r.ValidationRuns }
	oValRun  = func(v ValidationRun) string { return v.OrgID }
)

func (f *FileStore) PutValidationRun(v ValidationRun) error {
	return f.mutate(func(st *fileState) (func(), error) {
		mm := mValRuns(&st.Review)
		if mm == nil {
			st.Review.ValidationRuns = map[string]ValidationRun{}
			mm = st.Review.ValidationRuns
		}
		if old, ok := mm[v.ID]; ok && old.OrgID != v.OrgID {
			return nil, ErrNotFound
		}
		var mine []ValidationRun
		for _, x := range mm {
			if x.OrgID == v.OrgID && x.ID != v.ID {
				mine = append(mine, x)
			}
		}
		saved := map[string]ValidationRun{}
		if len(mine) >= validationRunsKept {
			sort.Slice(mine, func(i, j int) bool { return mine[i].RanAt.After(mine[j].RanAt) })
			for _, x := range mine[validationRunsKept-1:] {
				saved[x.ID] = x
				delete(mm, x.ID)
			}
		}
		u := restoreKey(mm, v.ID)
		mm[v.ID] = v
		return func() {
			u()
			for id, x := range saved {
				mm[id] = x
			}
		}, nil
	})
}

func (f *FileStore) ListValidationRuns(orgID string) ([]ValidationRun, error) {
	return rvList(f, mValRuns, oValRun, orgID, func(a, b ValidationRun) bool { return a.RanAt.After(b.RanAt) }), nil
}

func (f *FileStore) UpdateValidationRun(orgID, id string, fn func(*ValidationRun) error) (ValidationRun, error) {
	return rvUpdate(f, mValRuns, oValRun, orgID, id, fn)
}
