// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

// Bulk import jobs survive a restart. Each job's record (status, counts,
// every row result and the preview digest) is a metadata document
// DATA_DIR/bulk/<org>/<id>.json (PostgreSQL when the server runs on it); the
// uploaded file is kept in the byte store beside it (<id>.upload) until the
// job is committed, rejected or expired, so a "ready" preview can still be
// committed after a restart. A job that was queued, validating or committing
// when the server stopped is reported as failed: nothing is half-saved,
// because a commit is one atomic batch.

import (
	"encoding/json"
	"errors"
	"log"
	"os"
	"path/filepath"
	"time"
)

type bulkStored struct {
	Job     BulkJob         `json:"job"`
	Results []BulkRowResult `json:"results"`
	Digest  string          `json:"digest"`
}

func (h *bulkHolder) docPath(r *bulkJobRec) (string, bool) {
	if h.dir == "" || !validID(r.OrgID) || !validID(r.ID) {
		return "", false
	}
	return filepath.Join(h.dir, r.OrgID, r.ID+".json"), true
}

func bulkTerminal(status string) bool {
	return status == "done" || status == "invalid" || status == "failed" || status == "expired"
}

// persistLocked saves r; withUpload also stores the uploaded bytes. Caller
// holds h.mu. A failed save is logged: the job still runs in memory.
func (h *bulkHolder) persistLocked(r *bulkJobRec, withUpload bool) {
	p, ok := h.docPath(r)
	if !ok {
		return
	}
	job := r.BulkJob
	job.Results = nil
	b, err := json.Marshal(bulkStored{Job: job, Results: r.results, Digest: r.digest})
	if err == nil {
		err = writeDoc(p, b)
	}
	up := p[:len(p)-len(".json")] + ".upload"
	switch {
	case err != nil:
	case withUpload && r.data != nil:
		if err = os.MkdirAll(filepath.Dir(up), 0o700); err == nil {
			err = writeFileAtomic(up, r.data)
		}
	case bulkTerminal(r.Status):
		if rerr := os.Remove(up); rerr != nil && !errors.Is(rerr, os.ErrNotExist) {
			err = rerr
		}
	}
	if err != nil {
		log.Printf("platform: bulk job %s: persist: %v", r.ID, err)
	}
}

// forget removes a pruned job's record and upload.
func (h *bulkHolder) forget(r *bulkJobRec) {
	if p, ok := h.docPath(r); ok {
		_ = removeDoc(p)
		_ = os.Remove(p[:len(p)-len(".json")] + ".upload")
	}
}

// loadUpload reads a restored job's uploaded bytes (nil when gone).
func (h *bulkHolder) loadUpload(r *bulkJobRec) []byte {
	p, ok := h.docPath(r)
	if !ok {
		return nil
	}
	b, err := os.ReadFile(p[:len(p)-len(".json")] + ".upload") // #nosec G304 -- validated ids under DATA_DIR
	if err != nil {
		return nil
	}
	return b
}

// restore loads the stored jobs of this DATA_DIR when the holder is created.
func (h *bulkHolder) restore(now time.Time) {
	if h.dir == "" {
		return
	}
	paths, err := listDocs(h.dir)
	if err != nil {
		log.Printf("platform: bulk jobs: list: %v", err)
		return
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	for _, p := range paths {
		if filepath.Ext(p) != ".json" {
			continue
		}
		b, err := readDoc(p)
		if err != nil {
			continue
		}
		var st bulkStored
		if json.Unmarshal(b, &st) != nil || !validID(st.Job.ID) {
			continue
		}
		r := &bulkJobRec{BulkJob: st.Job, results: st.Results, digest: st.Digest}
		if r.Counts == nil {
			r.Counts = map[string]int{}
		}
		if r.FileErrors == nil {
			r.FileErrors = []string{}
		}
		changed := true
		switch r.Status {
		case "queued", "validating":
			r.Status, r.Message = "failed", "the server restarted while checking this file; upload it again (nothing was saved)"
		case "committing":
			r.Status, r.Message = "failed", "the server restarted while saving; nothing was saved unless the list shows the rows (a commit is all or nothing): check, then upload again if needed"
		case "ready":
			if now.Sub(r.CreatedAt) > bulkKeep {
				r.Status, r.Message = "expired", "the preview has expired; upload the file again"
			} else {
				changed = false
			}
		default:
			changed = false
		}
		h.recs[r.ID] = r
		if changed {
			h.persistLocked(r, false)
		}
	}
}
