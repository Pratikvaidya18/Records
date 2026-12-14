// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

// Privacy, retention and legal hold (phase 2, workstream E; ADM04).
//
//   - Org data export: a ZIP of the org's datasets, bundle metadata, members
//     (no password hashes), locations, retention settings, support grants and
//     its audit log files, with a manifest of sha256 hashes.
//   - Org data delete: requested with a confirmation phrase, executed by the
//     sweeper only after a 7-day hold, never while the org is on legal hold
//     or has jobs running. It deletes datasets, bundles and their files,
//     generated return files, notices data and packs, and chat transcripts.
//     The account, members, locations, orders and the audit log are kept.
//   - Retention: per org, keep bundles and datasets N months (0 = keep);
//     a daily sweeper deletes what is older, with a dry-run view first.
//     When the org has saved a DPDP policy (dpdp.go) with retention days
//     in the allowed range, the sweeper uses those exact day cutoffs
//     instead: payroll retention for datasets, register retention for
//     generated register packs (bundles). Without a saved policy the
//     month settings apply as before.
//   - Legal hold: set by a platform privacy administrator; held records are
//     shown as excluded and never deleted.
// Every action is in the audit log (mutating requests, plus system entries
// for what the sweeper deleted). Synthetic demo data only in this build.

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

const (
	privacyDeleteHold         = 7 * 24 * time.Hour
	privacyMaxRetentionMonths = 120
	privacySweepInterval      = 24 * time.Hour
)

func privacyDeletePhrase(orgName string) string { return "DELETE " + orgName }

func (s *Server) retentionFor(orgID string) RetentionSettings {
	r := RetentionSettings{OrgID: orgID}
	_ = s.repo.AdminRead(func(st *adminState) {
		if x, ok := st.Retention[orgID]; ok {
			r = x
		}
	})
	return r
}

// ---------- sweep planning ----------

type privacySweepItem struct {
	Kind      string    `json:"kind"` // bundle | dataset
	ID        string    `json:"id"`
	OrgID     string    `json:"org_id"`
	Label     string    `json:"label"`
	CreatedAt time.Time `json:"created_at"`
	Reason    string    `json:"reason"`
}

type privacySweepPlan struct {
	Delete   []privacySweepItem `json:"delete"`
	Held     []privacySweepItem `json:"held"`     // would be deleted, excluded by a legal hold
	Due      []DeleteRequest    `json:"due"`      // delete requests past their hold
	Blocked  []DeleteRequest    `json:"blocked"`  // due, but on legal hold
	Deferred []string           `json:"deferred"` // org ids with running jobs
}

var opsTerminalBundle = []string{"done", "partial", "failed", "cancelled"}

// planSweep works out what a sweep would delete now (orgID "" = every org).
func (s *Server) planSweep(orgID string) (privacySweepPlan, error) {
	p := privacySweepPlan{Delete: []privacySweepItem{}, Held: []privacySweepItem{}, Due: []DeleteRequest{}, Blocked: []DeleteRequest{}, Deferred: []string{}}
	now := s.now()
	var ret map[string]RetentionSettings
	dpdp := map[string]DPDPPolicy{}
	var reqs []DeleteRequest
	_ = s.repo.AdminRead(func(st *adminState) {
		ret = st.Retention
		for k, v := range st.DPDP {
			dpdp[k] = v
		}
		for _, r := range st.DeleteRequests {
			if r.Status == "pending" && (orgID == "" || r.OrgID == orgID) {
				reqs = append(reqs, r)
			}
		}
	})
	sort.Slice(reqs, func(i, j int) bool { return reqs[i].RequestedAt.Before(reqs[j].RequestedAt) })
	active, err := s.repo.ListBundlesByStatus("queued", "running")
	if err != nil {
		return p, err
	}
	busy := map[string]bool{}
	activeDS := map[string]bool{}
	for _, b := range active {
		busy[b.OrgID] = true
		activeDS[b.Request.DatasetID] = true
	}
	for _, r := range reqs {
		if r.ExecuteAfter.After(now) {
			continue
		}
		switch {
		case ret[r.OrgID].LegalHold:
			p.Blocked = append(p.Blocked, r)
		case busy[r.OrgID]:
			p.Deferred = append(p.Deferred, r.OrgID)
		default:
			p.Due = append(p.Due, r)
		}
	}
	orgs := map[string]bool{}
	for org := range ret {
		orgs[org] = true
	}
	for org := range dpdp {
		orgs[org] = true
	}
	for org := range orgs {
		if orgID != "" && org != orgID {
			continue
		}
		rs := ret[org]
		bundleCut, bundleWhy, bundleOn := retentionCutoff(now, dpdp[org].RegisterRetentionDays, rs.BundlesMonths)
		datasetCut, datasetWhy, datasetOn := retentionCutoff(now, dpdp[org].PayrollRetentionDays, rs.DatasetsMonths)
		if !bundleOn && !datasetOn {
			continue
		}
		add := func(it privacySweepItem) {
			if rs.LegalHold {
				it.Reason += " — excluded: legal hold"
				p.Held = append(p.Held, it)
			} else {
				p.Delete = append(p.Delete, it)
			}
		}
		if bundleOn {
			cut := bundleCut
			bs, err := s.repo.ListBundles(org)
			if err != nil {
				return p, err
			}
			for _, b := range bs {
				if b.CreatedAt.Before(cut) && contains(opsTerminalBundle, b.Status) {
					add(privacySweepItem{Kind: "bundle", ID: b.ID, OrgID: org, Label: fmt.Sprintf("%s to %s, %d item(s)", b.Request.PeriodFrom, b.Request.PeriodTo, b.Total),
						CreatedAt: b.CreatedAt, Reason: bundleWhy})
				}
			}
		}
		if datasetOn {
			cut := datasetCut
			ds, err := s.repo.ListDatasets(org)
			if err != nil {
				return p, err
			}
			for _, d := range ds {
				if d.CreatedAt.Before(cut) && !activeDS[d.ID] {
					add(privacySweepItem{Kind: "dataset", ID: d.ID, OrgID: org, Label: d.Name, CreatedAt: d.CreatedAt,
						Reason: datasetWhy})
				}
			}
		}
	}
	sort.SliceStable(p.Delete, func(i, j int) bool { return p.Delete[i].CreatedAt.Before(p.Delete[j].CreatedAt) })
	return p, nil
}

// validDPDPRetentionDays reports whether days is a usable DPDP retention
// period (the statutory floor up to the maximum the policy accepts).
func validDPDPRetentionDays(days int) bool {
	return days >= dpdpMinRetentionDays && days <= dpdpMaxRetentionDays
}

// retentionCutoff picks the cutoff for one record kind: the org's saved
// DPDP retention days when valid, otherwise its month setting (0 = keep).
// The bool is false when nothing of that kind is due for deletion.
func retentionCutoff(now time.Time, dpdpDays, months int) (time.Time, string, bool) {
	if validDPDPRetentionDays(dpdpDays) {
		return now.AddDate(0, 0, -dpdpDays), fmt.Sprintf("older than %d day(s) (DPDP policy)", dpdpDays), true
	}
	if months > 0 {
		return now.AddDate(0, -months, 0), fmt.Sprintf("older than %d month(s)", months), true
	}
	return time.Time{}, "", false
}

// removeBundleFiles deletes a bundle's rendered items and ZIP (disk and,
// when configured, the object store).
func (s *Server) removeBundleFiles(orgID, id string) {
	if !validID(id) {
		return
	}
	if err := s.arts.RemoveAll(orgID, "bundles/"+id+"/"); err != nil {
		log.Printf("bundle %s: removing item files: %v", id, err)
	}
	if err := s.arts.Remove(orgID, "bundles/"+id+".zip"); err != nil {
		log.Printf("bundle %s: removing zip: %v", id, err)
	}
}

func (s *Server) deleteBundle(orgID, id string) error {
	if err := s.repo.DeleteBundle(orgID, id); err != nil {
		return err
	}
	s.removeBundleFiles(orgID, id)
	return nil
}

// executeOrgDelete deletes the org's data (see the file comment).
func (s *Server) executeOrgDelete(orgID string) (map[string]int, error) {
	n := map[string]int{}
	ds, err := s.repo.ListDatasets(orgID)
	if err != nil {
		return n, err
	}
	for _, d := range ds {
		if err := s.repo.DeleteDataset(orgID, d.ID); err != nil {
			return n, err
		}
		n["datasets"]++
	}
	bs, err := s.repo.ListBundles(orgID)
	if err != nil {
		return n, err
	}
	for _, b := range bs {
		if err := s.deleteBundle(orgID, b.ID); err != nil {
			return n, err
		}
		n["bundles"]++
	}
	if validOrgID(orgID) {
		dir := filepath.Join(filepath.Clean(s.cfg.DataDir), "returns", orgID)
		_, statErr := os.Stat(dir)
		if err := s.arts.RemoveAll(orgID, "returns/"+orgID+"/"); err != nil {
			return n, err
		}
		if statErr == nil {
			n["return_generations"]++
		}
	}
	if st, e := s.noticeStore(); e == nil {
		var zips []string
		err := st.mutate(func(x *noticeState) error {
			for k, d := range x.Data {
				if d.OrgID == orgID {
					delete(x.Data, k)
					n["notice_data"]++
				}
			}
			for id, p := range x.Packs {
				if p.OrgID == orgID {
					delete(x.Packs, id)
					zips = append(zips, id)
					n["notice_packs"]++
				}
			}
			return nil
		})
		if err != nil {
			return n, err
		}
		for _, id := range zips {
			if validID(id) {
				_ = s.arts.Remove(orgID, "notices/"+id+".zip")
			}
		}
	}
	us, err := s.repo.ListUsers(orgID)
	if err != nil {
		return n, err
	}
	for _, u := range us {
		if err := s.repo.ClearChat(orgID, u.ID); err != nil {
			return n, err
		}
	}
	n["chat_transcripts"] = len(us)
	return n, nil
}

// runSweep executes due delete requests and retention deletions.
func (s *Server) runSweep(trigger, by, orgID string) (SweepRun, error) {
	s.admin.sweepMu.Lock()
	defer s.admin.sweepMu.Unlock()
	run := SweepRun{ID: newID("swp_"), At: s.now(), Trigger: trigger, By: by, Deleted: map[string]int{}, Held: []string{}, Completed: []string{}}
	p, err := s.planSweep(orgID)
	if err != nil {
		return run, err
	}
	heldOrgs := map[string]bool{}
	for _, h := range p.Held {
		heldOrgs[h.OrgID] = true
	}
	for _, r := range p.Blocked {
		heldOrgs[r.OrgID] = true
		s.auditSystem(r.OrgID, "privacy.delete_blocked", r.ID, "delete request past its hold is blocked by a legal hold; nothing deleted")
	}
	for o := range heldOrgs {
		run.Held = append(run.Held, o)
	}
	sort.Strings(run.Held)
	for _, r := range p.Due {
		counts, err := s.executeOrgDelete(r.OrgID)
		now := s.now()
		_ = s.repo.AdminMutate(func(st *adminState) error {
			x := st.DeleteRequests[r.ID]
			if err != nil {
				x.Note = "deletion failed and will be retried: " + truncate(err.Error(), 200)
			} else {
				x.Status, x.CompletedAt, x.Deleted = "completed", &now, counts
			}
			st.DeleteRequests[r.ID] = x
			return nil
		})
		if err != nil {
			log.Printf("platform: delete request %s: %v", r.ID, err)
			continue
		}
		for k, v := range counts {
			run.Deleted[k] += v
		}
		run.Completed = append(run.Completed, r.ID)
		s.notify(r.OrgID, "system", "Organisation data deleted after the 7-day hold", "", "/records/workspace/admin/security")
		s.auditSystem(r.OrgID, "privacy.delete_executed", r.ID, fmt.Sprintf("org data deleted after the 7-day hold: %v", counts))
	}
	for _, it := range p.Delete {
		var err error
		if it.Kind == "bundle" {
			err = s.deleteBundle(it.OrgID, it.ID)
		} else {
			err = s.repo.DeleteDataset(it.OrgID, it.ID)
		}
		if err != nil && err != ErrNotFound {
			log.Printf("platform: retention %s %s: %v", it.Kind, it.ID, err)
			continue
		}
		run.Deleted[it.Kind+"s"]++
		s.auditSystem(it.OrgID, "retention.deleted", it.ID, it.Kind+" "+it.Reason)
	}
	err = s.repo.AdminMutate(func(st *adminState) error {
		st.Sweeps = append(st.Sweeps, run)
		if len(st.Sweeps) > 30 {
			st.Sweeps = st.Sweeps[len(st.Sweeps)-30:]
		}
		return nil
	})
	return run, err
}

// startSweeper runs the retention sweep daily until Close.
func (s *Server) startSweeper() {
	s.admin.quit = make(chan struct{})
	s.admin.wg.Add(1)
	go func() {
		defer s.admin.wg.Done()
		t := time.NewTimer(time.Minute) // first run shortly after start
		defer t.Stop()
		for {
			select {
			case <-s.admin.quit:
				return
			case <-t.C:
				if _, err := s.runSweep("schedule", "system", ""); err != nil {
					log.Printf("platform: retention sweep: %v", err)
				}
				t.Reset(privacySweepInterval)
			}
		}
	}()
}

func (s *Server) stopAdmin() {
	if s.admin.quit != nil {
		s.admin.stopOnce.Do(func() { close(s.admin.quit) })
		s.admin.wg.Wait()
	}
}

// ---------- org handlers (privacy.manage, own org) ----------

func (s *Server) deleteRequests(orgID string) []DeleteRequest {
	out := []DeleteRequest{}
	_ = s.repo.AdminRead(func(st *adminState) {
		for _, r := range st.DeleteRequests {
			if orgID == "" || r.OrgID == orgID {
				out = append(out, r)
			}
		}
	})
	sort.Slice(out, func(i, j int) bool { return out[i].RequestedAt.After(out[j].RequestedAt) })
	return out
}

// GET /privacy
func (s *Server) handlePrivacy(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	p, err := s.planSweep(a.Org.ID)
	if err != nil {
		return repoErr(err)
	}
	var last *SweepRun
	_ = s.repo.AdminRead(func(st *adminState) {
		if n := len(st.Sweeps); n > 0 {
			x := st.Sweeps[n-1]
			last = &x
		}
	})
	writeJSON(w, http.StatusOK, map[string]any{"retention": s.retentionFor(a.Org.ID), "delete_requests": s.deleteRequests(a.Org.ID),
		"dry_run": p, "confirm_phrase": privacyDeletePhrase(a.Org.Name), "hold_days": int(privacyDeleteHold.Hours() / 24), "last_sweep": last,
		"synthetic_only": true,
		"delete_scope":   "Datasets, bundles and their files, generated return files, notices data and packs, and chat transcripts. The account, members, locations, orders and the audit log are kept."})
	return nil
}

// PUT /privacy/retention {bundles_months, datasets_months}
func (s *Server) handlePutRetention(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	var req struct {
		BundlesMonths  *int `json:"bundles_months"`
		DatasetsMonths *int `json:"datasets_months"`
	}
	if e := decodeJSON(r, &req); e != nil {
		return e
	}
	f := map[string]string{}
	if req.BundlesMonths == nil || *req.BundlesMonths < 0 || *req.BundlesMonths > privacyMaxRetentionMonths {
		f["bundles_months"] = "0 (keep) to 120 months."
	}
	if req.DatasetsMonths == nil || *req.DatasetsMonths < 0 || *req.DatasetsMonths > privacyMaxRetentionMonths {
		f["datasets_months"] = "0 (keep) to 120 months."
	}
	if len(f) > 0 {
		return &apiError{Status: http.StatusUnprocessableEntity, Code: "validation_failed", Msg: "check the highlighted fields", Extra: map[string]any{"fields": f}}
	}
	var out RetentionSettings
	err := s.repo.AdminMutate(func(st *adminState) error {
		x := st.Retention[a.Org.ID]
		x.OrgID, x.BundlesMonths, x.DatasetsMonths, x.UpdatedBy, x.UpdatedAt = a.Org.ID, *req.BundlesMonths, *req.DatasetsMonths, a.User.Email, s.now()
		st.Retention[a.Org.ID] = x
		out = x
		return nil
	})
	if err != nil {
		return repoErr(err)
	}
	p, _ := s.planSweep(a.Org.ID)
	writeJSON(w, http.StatusOK, map[string]any{"retention": out, "dry_run": p})
	return nil
}

// GET /privacy/retention/dry-run
func (s *Server) handleRetentionDryRun(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	p, err := s.planSweep(a.Org.ID)
	if err != nil {
		return repoErr(err)
	}
	writeJSON(w, http.StatusOK, p)
	return nil
}

// POST /privacy/delete-requests {confirm_phrase}
func (s *Server) handleCreateDeleteRequest(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	var req struct {
		ConfirmPhrase string `json:"confirm_phrase"`
	}
	if e := decodeJSON(r, &req); e != nil {
		return e
	}
	want := privacyDeletePhrase(a.Org.Name)
	if strings.TrimSpace(req.ConfirmPhrase) != want {
		return &apiError{Status: http.StatusUnprocessableEntity, Code: "confirmation_mismatch", Msg: "type the confirmation phrase exactly",
			Extra: map[string]any{"fields": map[string]string{"confirm_phrase": "Type exactly: " + want}}}
	}
	now := s.now()
	d := DeleteRequest{ID: newID("del_"), OrgID: a.Org.ID, Status: "pending", RequestedBy: a.User.ID, RequestedByEm: a.User.Email,
		RequestedAt: now, ExecuteAfter: now.Add(privacyDeleteHold)}
	err := s.repo.AdminMutate(func(st *adminState) error {
		for _, x := range st.DeleteRequests {
			if x.OrgID == a.Org.ID && x.Status == "pending" {
				d = x
				return ErrConflict
			}
		}
		st.DeleteRequests[d.ID] = d
		return nil
	})
	if err == ErrConflict {
		return &apiError{Status: http.StatusConflict, Code: "delete_pending", Msg: "a delete request is already pending for this organisation",
			Extra: map[string]any{"request": d}}
	}
	if err != nil {
		return repoErr(err)
	}
	s.notify(a.Org.ID, "system", "Data deletion requested", "It runs after the 7-day hold ("+d.ExecuteAfter.Format("02 Jan 2006")+") unless cancelled.", "/records/workspace/admin/security")
	writeJSON(w, http.StatusCreated, d)
	return nil
}

// POST /privacy/delete-requests/{id}/cancel
func (s *Server) handleCancelDeleteRequest(w http.ResponseWriter, r *http.Request, p params, a *authCtx) *apiError {
	var out DeleteRequest
	now := s.now()
	err := s.repo.AdminMutate(func(st *adminState) error {
		x, ok := st.DeleteRequests[p["id"]]
		if !ok || x.OrgID != a.Org.ID {
			return ErrNotFound
		}
		if x.Status != "pending" {
			return ErrConflict
		}
		x.Status, x.CancelledBy, x.CancelledAt = "cancelled", a.User.Email, &now
		st.DeleteRequests[x.ID] = x
		out = x
		return nil
	})
	if err == ErrConflict {
		return errf(http.StatusConflict, "not_pending", "only a pending request can be cancelled")
	}
	if err != nil {
		return repoErr(err)
	}
	writeJSON(w, http.StatusOK, out)
	return nil
}

// POST /privacy/export — the org's data as a ZIP (synthetic data only).
func (s *Server) handlePrivacyExport(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	data, err := s.orgExport(a)
	if err != nil {
		return repoErr(err)
	}
	w.Header().Set("Content-Type", "application/zip")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="records-org-export-%s.zip"`, s.now().Format("20060102")))
	w.Header().Set("X-Content-SHA256", sha256Hex(data))
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(data)
	return nil
}

func (s *Server) orgExport(a *authCtx) ([]byte, error) {
	org := a.Org.ID
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	mod := s.now()
	type mf struct {
		Path   string `json:"path"`
		SHA256 string `json:"sha256"`
		Size   int    `json:"size"`
	}
	var manifest []mf
	add := func(name string, b []byte) error {
		fw, err := zw.CreateHeader(&zip.FileHeader{Name: name, Method: zip.Deflate, Modified: mod})
		if err != nil {
			return err
		}
		if _, err := fw.Write(b); err != nil {
			return err
		}
		manifest = append(manifest, mf{name, sha256Hex(b), len(b)})
		return nil
	}
	js := func(name string, v any) error {
		b, err := json.MarshalIndent(v, "", "  ")
		if err != nil {
			return err
		}
		return add(name, b)
	}
	if err := js("organisation.json", a.Org); err != nil {
		return nil, err
	}
	us, err := s.repo.ListUsers(org)
	if err != nil {
		return nil, err
	}
	members := []memberView{}
	for _, u := range us {
		members = append(members, viewMember(u, a.Org.Kind))
	}
	if err := js("members.json", members); err != nil {
		return nil, err
	}
	locs, err := s.repo.ListLocations(org)
	if err != nil {
		return nil, err
	}
	if err := js("locations.json", locs); err != nil {
		return nil, err
	}
	ds, err := s.repo.ListDatasets(org)
	if err != nil {
		return nil, err
	}
	for _, d := range ds {
		if err := js("datasets/"+d.ID+".json", d); err != nil {
			return nil, err
		}
	}
	bs, err := s.repo.ListBundles(org)
	if err != nil {
		return nil, err
	}
	for _, b := range bs {
		if err := js("bundles/"+b.ID+".json", bundleView(b)); err != nil {
			return nil, err
		}
	}
	if err := js("retention.json", s.retentionFor(org)); err != nil {
		return nil, err
	}
	grants := s.listGrants(func(g SupportGrant) bool { return g.OrgID == org })
	if grants == nil {
		grants = []SupportGrant{}
	}
	if err := js("support-grants.json", grants); err != nil {
		return nil, err
	}
	l := s.auditLog()
	months := l.months(org)
	for _, m := range months {
		b, err := l.rawFile(org, m)
		if err != nil {
			return nil, err
		}
		if err := add("audit/"+m+".jsonl", b); err != nil {
			return nil, err
		}
	}
	readme := strings.Join([]string{
		"RECORDS ORGANISATION DATA EXPORT — SYNTHETIC DEMO DATA ONLY IN THIS BUILD",
		"",
		"Organisation: " + a.Org.Name + " (" + org + ")",
		"Exported at:  " + mod.Format(time.RFC3339) + " by " + a.User.Email,
		"",
		"organisation.json, members.json (no passwords), locations.json",
		"datasets/<id>.json        every dataset exactly as stored",
		"bundles/<id>.json         bundle metadata and items (the rendered PDFs stay in the bundle downloads)",
		"retention.json            retention settings and legal hold",
		"support-grants.json       support access grants given by this organisation",
		"audit/<YYYY-MM>.jsonl     the audit log; each line carries the sha256 of the previous line",
		"manifest.json             sha256 and size of every file above",
	}, "\n") + "\n"
	if err := add("README.txt", []byte(readme)); err != nil {
		return nil, err
	}
	mb, _ := json.MarshalIndent(map[string]any{"org_id": org, "exported_at": mod, "files": manifest}, "", "  ")
	fw, err := zw.CreateHeader(&zip.FileHeader{Name: "manifest.json", Method: zip.Deflate, Modified: mod})
	if err != nil {
		return nil, err
	}
	if _, err := fw.Write(mb); err != nil {
		return nil, err
	}
	if err := zw.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// ---------- platform handlers (privacy.manage in the platform org) ----------

var adminErrPlatformOnly = &apiError{Status: http.StatusForbidden, Code: "platform_org_only", Msg: "this view is for the platform organisation's administrators"}

func adminPlatformOnly(a *authCtx) *apiError {
	if a.Org.Kind != "platform" || a.Grant != nil {
		return adminErrPlatformOnly
	}
	return nil
}

// GET /admin/privacy — every org's retention, holds and delete requests.
func (s *Server) handleAdminPrivacy(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	if e := adminPlatformOnly(a); e != nil {
		return e
	}
	orgs, err := s.repo.ListOrgs()
	if err != nil {
		return repoErr(err)
	}
	p, err := s.planSweep("")
	if err != nil {
		return repoErr(err)
	}
	count := map[string]map[string]int{}
	for _, it := range append(append([]privacySweepItem{}, p.Delete...), p.Held...) {
		if count[it.OrgID] == nil {
			count[it.OrgID] = map[string]int{}
		}
		count[it.OrgID][it.Kind]++
	}
	rows := []map[string]any{}
	for _, o := range orgs {
		if o.Kind == "platform" {
			continue
		}
		rows = append(rows, map[string]any{"org_id": o.ID, "name": o.Name, "kind": o.Kind, "retention": s.retentionFor(o.ID),
			"would_delete": count[o.ID]})
	}
	var sweeps []SweepRun
	_ = s.repo.AdminRead(func(st *adminState) { sweeps = st.Sweeps })
	if sweeps == nil {
		sweeps = []SweepRun{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"orgs": rows, "delete_requests": s.deleteRequests(""), "dry_run": p, "sweeps": sweeps,
		"org_names": s.orgNames(), "note": "Platform privacy administration sees settings and counts, not payroll data."})
	return nil
}

// POST /admin/privacy/orgs/{id}/hold {hold, reason}
func (s *Server) handleAdminHold(w http.ResponseWriter, r *http.Request, p params, a *authCtx) *apiError {
	if e := adminPlatformOnly(a); e != nil {
		return e
	}
	var req struct {
		Hold   bool   `json:"hold"`
		Reason string `json:"reason"`
	}
	if e := decodeJSON(r, &req); e != nil {
		return e
	}
	o, err := s.repo.Org(p["id"])
	if err != nil {
		return repoErr(err)
	}
	reason, ok := cleanText(req.Reason, 200)
	if req.Hold && (!ok || len(reason) < 5) {
		return &apiError{Status: http.StatusUnprocessableEntity, Code: "validation_failed", Msg: "a legal hold needs a reason",
			Extra: map[string]any{"fields": map[string]string{"reason": "Say why the records are held (5 to 200 characters)."}}}
	}
	var out RetentionSettings
	now := s.now()
	err = s.repo.AdminMutate(func(st *adminState) error {
		x := st.Retention[o.ID]
		x.OrgID, x.LegalHold = o.ID, req.Hold
		if req.Hold {
			x.HoldReason, x.HoldBy, x.HoldAt = reason, a.User.Email, &now
		} else {
			x.HoldReason, x.HoldBy, x.HoldAt = "", "", nil
		}
		st.Retention[o.ID] = x
		out = x
		return nil
	})
	if err != nil {
		return repoErr(err)
	}
	s.auditSystem(o.ID, map[bool]string{true: "privacy.hold_placed", false: "privacy.hold_released"}[req.Hold], o.ID, "by "+a.User.Email)
	writeJSON(w, http.StatusOK, out)
	return nil
}

// POST /admin/privacy/sweep {dry_run}
func (s *Server) handleAdminSweep(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	if e := adminPlatformOnly(a); e != nil {
		return e
	}
	var req struct {
		DryRun bool `json:"dry_run"`
	}
	if r.ContentLength != 0 {
		if e := decodeJSON(r, &req); e != nil {
			return e
		}
	}
	if req.DryRun {
		p, err := s.planSweep("")
		if err != nil {
			return repoErr(err)
		}
		writeJSON(w, http.StatusOK, map[string]any{"dry_run": p})
		return nil
	}
	run, err := s.runSweep("manual", a.User.Email, "")
	if err != nil {
		return repoErr(err)
	}
	writeJSON(w, http.StatusOK, map[string]any{"run": run})
	return nil
}
