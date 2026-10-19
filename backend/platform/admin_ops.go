// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

// Processing operations (phase 2, workstream E; ADM05).
//
// One view over the job queues of every worker: bundles (2 render workers),
// notices packs (1 worker) and return file generations (synchronous; their
// outcomes come from the audit log). Counts by state, active jobs per org,
// failures with their error codes and the renderer's blocker details, and
// durations. Actions, each permission-checked (operations.manage, platform
// org only) and audited: retry failed or cancelled bundle items, cancel a
// queued job, pause or resume intake of new jobs. Job metadata only: no
// payroll or identity data is shown.

import (
	"errors"
	"fmt"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"

	"interim-registers/render"
)

// opsItemBlockers copies the renderer's named blockers out of err.
func opsItemBlockers(err error) []ItemBlocker {
	var be *render.BlockedError
	if !errors.As(err, &be) || be == nil {
		return nil
	}
	out := make([]ItemBlocker, 0, len(be.Blockers))
	for i, b := range be.Blockers {
		if i == 20 {
			break
		}
		out = append(out, ItemBlocker{Code: truncate(b.Code, 80), Field: truncate(b.Field, 120), Message: truncate(b.Message, 300), Row: b.Row})
	}
	return out
}

// opsAllCancelled reports whether every item that is not done was cancelled
// (used by finishBundle: such a bundle is "cancelled", not "failed").
func opsAllCancelled(b *Bundle) bool {
	n := 0
	for _, it := range b.Items {
		switch it.Status {
		case "done":
		case "cancelled":
			n++
		default:
			return false
		}
	}
	return n > 0
}

func (s *Server) opsState() OpsState {
	var o OpsState
	_ = s.repo.AdminRead(func(st *adminState) { o = st.Ops })
	return o
}

// intakeOpen refuses new jobs while operations has paused intake.
func (s *Server) intakeOpen(w http.ResponseWriter) *apiError {
	o := s.opsState()
	if !o.IntakePaused {
		return nil
	}
	w.Header().Set("Retry-After", "300")
	msg := "new processing jobs are paused by operations; try again later"
	if o.Reason != "" {
		msg += " (" + o.Reason + ")"
	}
	return errf(http.StatusServiceUnavailable, "intake_paused", "%s", msg)
}

// enqueueItems queues the given items of b for the workers.
func (j *jobRunner) enqueueItems(b Bundle, ns []int) {
	j.wg.Add(1)
	go func() {
		defer j.wg.Done()
		for _, n := range ns {
			select {
			case j.tasks <- itemTask{bundleID: b.ID, orgID: b.OrgID, n: n}:
			case <-j.quit:
				return
			}
		}
	}()
}

// ---------- overview ----------

type opsDurationStats struct {
	Count int   `json:"count"`
	P50MS int64 `json:"p50_ms"`
	P95MS int64 `json:"p95_ms"`
	MaxMS int64 `json:"max_ms"`
}

func opsDurStats(ms []int64) opsDurationStats {
	if len(ms) == 0 {
		return opsDurationStats{}
	}
	sort.Slice(ms, func(i, j int) bool { return ms[i] < ms[j] })
	at := func(q float64) int64 { return ms[int(q*float64(len(ms)-1)+0.5)] }
	return opsDurationStats{Count: len(ms), P50MS: at(.5), P95MS: at(.95), MaxMS: ms[len(ms)-1]}
}

type opsFailure struct {
	Queue     string        `json:"queue"`
	JobID     string        `json:"job_id"`
	OrgID     string        `json:"org_id"`
	OrgName   string        `json:"org_name"`
	Item      int           `json:"item,omitempty"`
	Subject   string        `json:"subject"` // format, location name or route (no payroll data)
	Status    string        `json:"status"`
	ErrorCode string        `json:"error_code"`
	Error     string        `json:"error"`
	Blockers  []ItemBlocker `json:"blockers,omitempty"`
	At        time.Time     `json:"at"`
	Retryable bool          `json:"retryable"`
}

type opsJob struct {
	Queue     string     `json:"queue"`
	ID        string     `json:"id"`
	OrgID     string     `json:"org_id"`
	OrgName   string     `json:"org_name"`
	Status    string     `json:"status"`
	Done      int        `json:"done"`
	Failed    int        `json:"failed"`
	Total     int        `json:"total"`
	CreatedAt time.Time  `json:"created_at"`
	Finished  *time.Time `json:"finished_at,omitempty"`
	AgeMS     int64      `json:"age_ms"`
	Cancel    bool       `json:"cancellable"`
	Retry     int        `json:"retryable_items"`
}

// opsErrorCode derives a stable code from a stored item error.
func opsErrorCode(it BundleItem) string {
	switch {
	case len(it.Blockers) > 0:
		return it.Blockers[0].Code
	case it.Status == "cancelled":
		return "CANCELLED"
	case it.Error == "interrupted":
		return "INTERRUPTED"
	case strings.Contains(it.Error, "no longer exists"):
		return "SOURCE_MISSING"
	case strings.Contains(it.Error, "no longer in the library"):
		return "FORMAT_MISSING"
	case strings.Contains(it.Error, "storing"):
		return "STORAGE"
	case strings.Contains(it.Error, "panic"), strings.Contains(it.Error, "internal"):
		return "RENDERER_PANIC"
	case strings.Contains(it.Error, "deadline"), strings.Contains(it.Error, "timeout"):
		return "TIMEOUT"
	}
	return "RENDER_FAILED"
}

func opsRetryableItems(b Bundle) []int {
	var ns []int
	if !contains(opsTerminalBundle, b.Status) {
		return nil
	}
	for _, it := range b.Items {
		if it.Status == "failed" || it.Status == "cancelled" {
			ns = append(ns, it.N)
		}
	}
	return ns
}

// GET /admin/operations
func (s *Server) handleOperations(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	if e := adminPlatformOnly(a); e != nil {
		return e
	}
	now := s.now()
	names := s.orgNames()
	all, err := s.repo.ListBundlesByStatus("queued", "running", "done", "partial", "failed", "cancelled")
	if err != nil {
		return repoErr(err)
	}
	type queue struct {
		Name      string           `json:"name"`
		Label     string           `json:"label"`
		Workers   int              `json:"workers"`
		Counts    map[string]int   `json:"counts"`
		Items     map[string]int   `json:"item_counts,omitempty"`
		Durations opsDurationStats `json:"durations"`
		OldestMS  int64            `json:"oldest_queued_ms"`
		Note      string           `json:"note,omitempty"`
	}
	bq := queue{Name: "bundles", Label: "Register bundles", Workers: 2, Counts: map[string]int{}, Items: map[string]int{}}
	var jobs []opsJob
	var fails []opsFailure
	var bdur []int64
	perOrg := map[string]int{}
	for _, b := range all {
		bq.Counts[b.Status]++
		for _, it := range b.Items {
			bq.Items[it.Status]++
		}
		active := b.Status == "queued" || b.Status == "running"
		if active {
			perOrg[b.OrgID]++
			if age := now.Sub(b.CreatedAt).Milliseconds(); b.Status == "queued" && age > bq.OldestMS {
				bq.OldestMS = age
			}
		}
		if b.FinishedAt != nil {
			bdur = append(bdur, b.FinishedAt.Sub(b.CreatedAt).Milliseconds())
		}
		retry := opsRetryableItems(b)
		if active || len(retry) > 0 || now.Sub(b.CreatedAt) < 24*time.Hour {
			end := now
			if b.FinishedAt != nil {
				end = *b.FinishedAt
			}
			jobs = append(jobs, opsJob{Queue: "bundles", ID: b.ID, OrgID: b.OrgID, OrgName: names[b.OrgID], Status: b.Status, Done: b.Done, Failed: b.Failed,
				Total: b.Total, CreatedAt: b.CreatedAt, Finished: b.FinishedAt, AgeMS: end.Sub(b.CreatedAt).Milliseconds(), Cancel: active, Retry: len(retry)})
		}
		for _, it := range b.Items {
			if it.Status != "failed" && it.Status != "cancelled" {
				continue
			}
			at := b.CreatedAt
			if b.FinishedAt != nil {
				at = *b.FinishedAt
			}
			fails = append(fails, opsFailure{Queue: "bundles", JobID: b.ID, OrgID: b.OrgID, OrgName: names[b.OrgID], Item: it.N,
				Subject: strings.TrimSpace(it.FormCode + " · " + it.FormatID + " · " + it.LocationName + " · " + it.Period), Status: it.Status,
				ErrorCode: opsErrorCode(it), Error: it.Error, Blockers: it.Blockers, At: at, Retryable: contains(opsTerminalBundle, b.Status)})
		}
	}
	bq.Durations = opsDurStats(bdur)

	nq := queue{Name: "notice_packs", Label: "Notices packs", Workers: 1, Counts: map[string]int{}}
	if st, e := s.noticeStore(); e == nil {
		var ndur []int64
		for _, p := range st.packs("") {
			nq.Counts[p.Status]++
			active := p.Status == "queued" || p.Status == "running"
			if active {
				perOrg[p.OrgID]++
				if age := now.Sub(p.CreatedAt).Milliseconds(); p.Status == "queued" && age > nq.OldestMS {
					nq.OldestMS = age
				}
			}
			if p.FinishedAt != nil {
				ndur = append(ndur, p.FinishedAt.Sub(p.CreatedAt).Milliseconds())
			}
			if active || now.Sub(p.CreatedAt) < 24*time.Hour {
				end := now
				if p.FinishedAt != nil {
					end = *p.FinishedAt
				}
				jobs = append(jobs, opsJob{Queue: "notice_packs", ID: p.ID, OrgID: p.OrgID, OrgName: names[p.OrgID], Status: p.Status, Done: p.Done,
					Failed: p.Failed, Total: p.Total, CreatedAt: p.CreatedAt, Finished: p.FinishedAt, AgeMS: end.Sub(p.CreatedAt).Milliseconds(), Cancel: p.Status == "queued"})
			}
			for _, l := range p.Locations {
				if l.Status == "failed" {
					fails = append(fails, opsFailure{Queue: "notice_packs", JobID: p.ID, OrgID: p.OrgID, OrgName: names[p.OrgID], Subject: l.LocationName + " · " + l.State,
						Status: "failed", ErrorCode: "NOTICE_FAILED", Error: l.Error, At: p.CreatedAt})
				}
			}
			if p.Status == "failed" && p.Error != "" {
				fails = append(fails, opsFailure{Queue: "notice_packs", JobID: p.ID, OrgID: p.OrgID, OrgName: names[p.OrgID], Subject: "pack",
					Status: "failed", ErrorCode: map[bool]string{true: "INTERRUPTED", false: "PACK_FAILED"}[strings.Contains(p.Error, "restart")], Error: p.Error, At: p.CreatedAt})
			}
		}
		nq.Durations = opsDurStats(ndur)
	} else {
		nq.Note = "Notices store unavailable"
	}

	// Return file generations run synchronously in the request; the audit
	// log of the current month gives their outcomes and durations.
	rq := queue{Name: "return_generations", Label: "Return file generations", Workers: 0, Counts: map[string]int{},
		Note: "Generated in the request (no queue): outcomes and durations from this month's audit log. They cannot be retried or cancelled here; the user generates again."}
	var rdur []int64
	month := now.Format("2006-01")
	for _, org := range s.auditLog().orgs() {
		es, _ := s.auditLog().read(org, month)
		for _, e := range es {
			if e.Route != "/returns/{id}/generate" || e.GrantID != "" && e.OrgID != e.OnBehalfOf {
				continue
			}
			if e.Status < 300 {
				rq.Counts["done"]++
				rdur = append(rdur, e.DurationMS)
			} else {
				rq.Counts["failed"]++
				fails = append(fails, opsFailure{Queue: "return_generations", JobID: e.RequestID, OrgID: e.OrgID, OrgName: names[e.OrgID], Subject: e.SubjectID,
					Status: "failed", ErrorCode: strings.ToUpper(e.ErrorCode), Error: "HTTP " + strconv.Itoa(e.Status), At: e.Time})
			}
		}
	}
	rq.Durations = opsDurStats(rdur)

	sort.Slice(jobs, func(i, j int) bool { return jobs[i].CreatedAt.After(jobs[j].CreatedAt) })
	sort.Slice(fails, func(i, j int) bool { return fails[i].At.After(fails[j].At) })
	if len(fails) > 200 {
		fails = fails[:200]
	}
	if len(jobs) > 200 {
		jobs = jobs[:200]
	}
	orgs := []map[string]any{}
	for id, n := range perOrg {
		orgs = append(orgs, map[string]any{"org_id": id, "org_name": names[id], "active_jobs": n, "limit": maxActiveBundlesPerOrg})
	}
	sort.Slice(orgs, func(i, j int) bool { return orgs[i]["active_jobs"].(int) > orgs[j]["active_jobs"].(int) })
	if jobs == nil {
		jobs = []opsJob{}
	}
	if fails == nil {
		fails = []opsFailure{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"generated_at": now, "intake": s.opsState(), "queues": []queue{bq, nq, rq}, "per_org": orgs,
		"jobs": jobs, "failures": fails, "can_manage": a.can("operations.manage"),
		"objectives": map[string]any{"note": "Target 30,000–200,000 registers per month is a planning requirement, not achieved capacity.",
			"active_jobs_per_org_limit": maxActiveBundlesPerOrg}})
	return nil
}

// ---------- actions ----------

// POST /admin/operations/bundles/{id}/retry {items?: [n...]}
func (s *Server) handleOpsRetryBundle(w http.ResponseWriter, r *http.Request, p params, a *authCtx) *apiError {
	if e := adminPlatformOnly(a); e != nil {
		return e
	}
	var req struct {
		Items []int `json:"items"`
	}
	if r.ContentLength != 0 {
		if e := decodeJSON(r, &req); e != nil {
			return e
		}
	}
	if !validID(p["id"]) {
		return errNotFoundAPI
	}
	b0, err := s.repo.BundleByID(p["id"])
	if err != nil {
		return repoErr(err)
	}
	// credits orgs: the retried items are reserved again before they run
	pre := req.Items
	if len(pre) == 0 {
		pre = opsRetryableItems(b0)
	}
	if e := s.rereserve(b0, pre); e != nil {
		return e
	}
	var ns []int
	b, err := s.jobs.update(b0.OrgID, b0.ID, func(b *Bundle) {
		can := opsRetryableItems(*b)
		want := req.Items
		if len(want) == 0 {
			want = can
		}
		for _, n := range want {
			if !opsContainsInt(can, n) {
				ns = nil
				return
			}
		}
		for _, n := range want {
			x := &b.Items[n-1]
			x.Status, x.Error, x.Blockers, x.Pages, x.MissingCount, x.MissingByBinding = "queued", "", nil, 0, 0, nil
			b.Failed--
		}
		ns = want
		if len(ns) > 0 {
			b.Status, b.FinishedAt, b.Error, b.ZipSHA256, b.ZipSize = "running", nil, "", "", 0
		}
	})
	if err != nil {
		return repoErr(err)
	}
	if len(ns) == 0 {
		return errf(http.StatusConflict, "not_retryable", "only failed or cancelled items of a finished bundle can be retried")
	}
	s.jobs.enqueueItems(b, ns)
	s.notify(b.OrgID, "ops", fmt.Sprintf("Operations retried %d register(s) of a pack", len(ns)), "The same pack and file names are kept.", "/records/workspace/runs/"+b.ID+"/preview")
	writeJSON(w, http.StatusAccepted, map[string]any{"id": b.ID, "org_id": b.OrgID, "status": b.Status, "retried_items": ns})
	return nil
}

func opsContainsInt(xs []int, v int) bool {
	for _, x := range xs {
		if x == v {
			return true
		}
	}
	return false
}

// POST /admin/operations/bundles/{id}/cancel — cancels the queued items.
func (s *Server) handleOpsCancelBundle(w http.ResponseWriter, r *http.Request, p params, a *authCtx) *apiError {
	if e := adminPlatformOnly(a); e != nil {
		return e
	}
	if !validID(p["id"]) {
		return errNotFoundAPI
	}
	b0, err := s.repo.BundleByID(p["id"])
	if err != nil {
		return repoErr(err)
	}
	cancelled := 0
	b, err := s.jobs.update(b0.OrgID, b0.ID, func(b *Bundle) {
		if b.Status != "queued" && b.Status != "running" {
			return
		}
		for i := range b.Items {
			if b.Items[i].Status == "queued" {
				b.Items[i].Status, b.Items[i].Error = "cancelled", "cancelled by operations"
				b.Failed++
				cancelled++
			}
		}
	})
	if err != nil {
		return repoErr(err)
	}
	if cancelled == 0 {
		return errf(http.StatusConflict, "not_cancellable", "the bundle has no queued items (status %s)", b.Status)
	}
	s.notify(b.OrgID, "ops", fmt.Sprintf("Operations cancelled %d queued register(s) of a pack", cancelled), "Cancelled registers are not charged.", "/records/workspace/runs/"+b.ID+"/preview")
	if b.Done+b.Failed == b.Total {
		s.finishBundle(b)
		b, _ = s.repo.BundleByID(b.ID)
	}
	writeJSON(w, http.StatusOK, map[string]any{"id": b.ID, "org_id": b.OrgID, "status": b.Status, "cancelled_items": cancelled})
	return nil
}

// POST /admin/operations/notice-packs/{id}/cancel — a queued pack only.
func (s *Server) handleOpsCancelNoticePack(w http.ResponseWriter, r *http.Request, p params, a *authCtx) *apiError {
	if e := adminPlatformOnly(a); e != nil {
		return e
	}
	st, e := s.noticeStore()
	if e != nil {
		return e
	}
	var org string
	for _, x := range st.packs("") {
		if x.ID == p["id"] {
			org = x.OrgID
		}
	}
	if org == "" {
		return errNotFoundAPI
	}
	ok := false
	pk, err := st.updatePack(org, p["id"], func(x *NoticePack) {
		if x.Status == "queued" {
			now := s.now()
			x.Status, x.Error, x.FinishedAt, ok = "cancelled", "cancelled by operations", &now, true
		}
	})
	if err != nil {
		return repoErr(err)
	}
	if !ok {
		return errf(http.StatusConflict, "not_cancellable", "only a queued pack can be cancelled (status %s)", pk.Status)
	}
	writeJSON(w, http.StatusOK, map[string]any{"id": pk.ID, "org_id": pk.OrgID, "status": pk.Status})
	return nil
}

// POST /admin/operations/intake {paused, reason}
func (s *Server) handleOpsIntake(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	if e := adminPlatformOnly(a); e != nil {
		return e
	}
	var req struct {
		Paused bool   `json:"paused"`
		Reason string `json:"reason"`
	}
	if e := decodeJSON(r, &req); e != nil {
		return e
	}
	reason, ok := cleanText(req.Reason, 160)
	if !ok || (req.Paused && len(reason) < 3) {
		return &apiError{Status: http.StatusUnprocessableEntity, Code: "validation_failed", Msg: "pausing intake needs a reason",
			Extra: map[string]any{"fields": map[string]string{"reason": "Say why intake is paused (3 to 160 characters); users see it."}}}
	}
	var out OpsState
	err := s.repo.AdminMutate(func(st *adminState) error {
		now := s.now()
		st.Ops = OpsState{IntakePaused: req.Paused, ChangedBy: a.User.Email, ChangedAt: &now}
		if req.Paused {
			st.Ops.Reason = reason
		}
		out = st.Ops
		return nil
	})
	if err != nil {
		return repoErr(err)
	}
	if req.Paused {
		s.notifyAll("system", "New processing jobs are paused: "+reason, "Existing jobs continue. Try again later.")
	} else {
		s.notifyAll("system", "Processing has resumed", "New register packs and notices packs can be started again.")
	}
	writeJSON(w, http.StatusOK, out)
	return nil
}
