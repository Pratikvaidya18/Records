// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

// Workstream U: one bulk-import framework for every screen that edits many
// rows of the same kind (docs/project/BULK_UPLOADS.md).
//
// The pattern is the onboarding workbook import's (onboarding_import.go):
//
//	GET  /bulk/{kind}/template.xlsx          data sheet with an example row, README sheet
//	POST /bulk/{kind}/imports                multipart 'file'; validation runs as a job (202)
//	GET  /bulk/{kind}/imports                this organisation's jobs of that kind
//	GET  /bulk/{kind}/imports/{id}           status, progress, counts, per-row results
//	GET  /bulk/{kind}/imports/{id}/errors.csv    rows that need correcting
//	GET  /bulk/{kind}/imports/{id}/results.csv   every row: add | update | unchanged | error
//	POST /bulk/{kind}/imports/{id}/commit    saves every change at once (202, then done)
//
// Each route carries the same capability as the single-item action it
// repeats, and each row is checked by the owning workstream's own validation
// and saved through its own repository method; the framework adds no rule of
// its own. A row is keyed by a natural key (a code, an email, a label), so a
// file uploaded again reports its rows as unchanged and saves nothing new.
// The commit plans the file again against the current data; if the result
// differs from the preview the user saw, the job returns to "ready" with the
// new preview instead of saving. A file with any error row saves nothing.
//
// Jobs live in memory for 30 minutes (the file bytes are dropped once the
// job is committed or expires); a restart loses an uncommitted preview, and
// the file is then uploaded again. Every commit is in the audit log twice:
// the commit request itself (E's middleware) and an entry naming the kind
// and the counts saved.

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/csv"
	"encoding/hex"
	"fmt"
	"io"
	"log"
	"net/http"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	bulkDefaultMaxRows = 10000
	bulkKeep           = 30 * time.Minute
	bulkMaxHeld        = 60
	bulkWorkers        = 2
	bulkTimeout        = 10 * time.Minute
	bulkInlineResults  = 500
)

// bulkCol is one template column.
type bulkCol struct {
	Name    string
	Req     bool
	Help    string
	Example string
}

// bulkKind describes one import type. Plan validates every row with the
// owning workstream's functions and records, for each changed row, a
// closure that saves it through the repository it is given.
type bulkKind struct {
	ID       string
	Title    string
	Screen   string // where the upload card is placed
	Cap      string // capability of the single-item create/update action
	ReadCap  string // template, job status and reports
	Sheet    string
	Cols     []bulkCol
	Notes    []string
	MaxRows  int
	OrgKinds []string                                        // empty: every kind of organisation
	Prefill  func(s *Server, a *authCtx) ([][]string, error) // optional: the caller's current rows instead of the example
	Plan     func(c *bulkCtx) error
}

var (
	bulkKindsMu sync.Mutex
	bulkKindMap = map[string]*bulkKind{}
	bulkOrder   []string
)

func registerBulkKind(k *bulkKind) {
	bulkKindsMu.Lock()
	defer bulkKindsMu.Unlock()
	if _, dup := bulkKindMap[k.ID]; dup {
		panic("platform: bulk kind registered twice: " + k.ID)
	}
	if k.MaxRows == 0 {
		k.MaxRows = bulkDefaultMaxRows
	}
	bulkKindMap[k.ID] = k
	bulkOrder = append(bulkOrder, k.ID)
}

// maxRows is the kind's own row cap or the uploads.max_rows setting,
// whichever is lower.
func (k *bulkKind) maxRows(lim xlsxLimitSet) int { return min(k.MaxRows, lim.Rows) }

func bulkKindByID(id string) (*bulkKind, bool) {
	bulkKindsMu.Lock()
	defer bulkKindsMu.Unlock()
	k, ok := bulkKindMap[id]
	return k, ok
}

func (k *bulkKind) allowedFor(a *authCtx) bool {
	if a == nil {
		return false
	}
	return len(k.OrgKinds) == 0 || contains(k.OrgKinds, a.Org.Kind)
}

// ---------- results ----------

// BulkRowResult is the outcome of one data row.
type BulkRowResult struct {
	Row      int      `json:"row"`
	Key      string   `json:"key"`
	Action   string   `json:"action"` // add | update | unchanged | error
	Changes  []string `json:"changes,omitempty"`
	Messages []string `json:"messages,omitempty"`
}

// BulkJob is one import: validation, preview and commit.
type BulkJob struct {
	ID          string          `json:"id"`
	OrgID       string          `json:"org_id"`
	Kind        string          `json:"kind"`
	Status      string          `json:"status"` // queued | validating | ready | invalid | committing | done | failed | expired
	Message     string          `json:"message,omitempty"`
	Filename    string          `json:"filename"`
	Rows        int             `json:"rows"`
	Processed   int             `json:"processed"`
	Counts      map[string]int  `json:"counts"`
	ErrorCount  int             `json:"error_count"`
	FileErrors  []string        `json:"file_errors"`
	Results     []BulkRowResult `json:"results"`
	ResultsMore bool            `json:"results_truncated,omitempty"`
	CreatedBy   string          `json:"created_by"`
	CreatedAt   time.Time       `json:"created_at"`
	FinishedAt  *time.Time      `json:"finished_at,omitempty"`
	CommittedAt *time.Time      `json:"committed_at,omitempty"`
	DurationMS  int64           `json:"validation_ms,omitempty"`
}

type bulkJobRec struct {
	BulkJob
	data    []byte
	a       *authCtx
	results []BulkRowResult
	digest  string
}

type bulkHolder struct {
	once sync.Once
	mu   sync.Mutex
	recs map[string]*bulkJobRec
	sem  chan struct{}
	wg   sync.WaitGroup
	quit chan struct{}
	// dir, when set, persists every job (bulk_persist.go) so previews and
	// results survive a restart.
	dir string
}

func (h *bulkHolder) init() {
	h.once.Do(func() {
		h.recs = map[string]*bulkJobRec{}
		h.sem = make(chan struct{}, bulkWorkers)
		h.quit = make(chan struct{})
	})
}

var bulkJobs bulkHolders

// bulkHolders keeps one holder per server, so test servers do not share jobs.
type bulkHolders struct {
	mu sync.Mutex
	m  map[*Server]*bulkHolder
}

func (s *Server) bulk() *bulkHolder {
	bulkJobs.mu.Lock()
	defer bulkJobs.mu.Unlock()
	if bulkJobs.m == nil {
		bulkJobs.m = map[*Server]*bulkHolder{}
	}
	h, ok := bulkJobs.m[s]
	if !ok {
		h = &bulkHolder{dir: filepath.Join(s.cfg.DataDir, "bulk")}
		h.init()
		h.restore(s.now())
		bulkJobs.m[s] = h
	}
	return h
}

// stopBulk waits for running jobs; called from Close.
func (s *Server) stopBulk() {
	h := s.bulk()
	select {
	case <-h.quit:
	default:
		close(h.quit)
	}
	h.wg.Wait()
	bulkJobs.mu.Lock()
	delete(bulkJobs.m, s)
	bulkJobs.mu.Unlock()
}

func (h *bulkHolder) put(r *bulkJobRec, now time.Time) {
	h.mu.Lock()
	defer h.mu.Unlock()
	busy := func(x *bulkJobRec) bool {
		return x.Status == "validating" || x.Status == "committing" || x.Status == "queued"
	}
	for id, x := range h.recs {
		if now.Sub(x.CreatedAt) > bulkKeep && !busy(x) {
			delete(h.recs, id)
			h.forget(x)
		}
	}
	for len(h.recs) >= bulkMaxHeld {
		var oldest *bulkJobRec
		for _, x := range h.recs {
			if !busy(x) && (oldest == nil || x.CreatedAt.Before(oldest.CreatedAt)) {
				oldest = x
			}
		}
		if oldest == nil {
			break
		}
		delete(h.recs, oldest.ID)
		h.forget(oldest)
	}
	h.recs[r.ID] = r
	h.persistLocked(r, true)
}

func (h *bulkHolder) get(orgID, kind, id string) (*bulkJobRec, bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	r, ok := h.recs[id]
	if !ok || r.OrgID != orgID || r.Kind != kind {
		return nil, false
	}
	return r, true
}

func (h *bulkHolder) update(r *bulkJobRec, fn func(*bulkJobRec)) {
	h.mu.Lock()
	defer h.mu.Unlock()
	before := r.Status
	fn(r)
	if r.Status != before {
		h.persistLocked(r, false)
	}
}

func (h *bulkHolder) view(r *bulkJobRec) BulkJob {
	h.mu.Lock()
	defer h.mu.Unlock()
	j := r.BulkJob
	j.Counts = cloneCounts(r.Counts)
	j.FileErrors = append([]string{}, r.FileErrors...)
	j.Results = []BulkRowResult{}
	// errors first, so the inline list shows what needs correcting
	for _, x := range r.results {
		if x.Action == "error" && len(j.Results) < bulkInlineResults {
			j.Results = append(j.Results, x)
		}
	}
	for _, x := range r.results {
		if x.Action != "error" && len(j.Results) < bulkInlineResults {
			j.Results = append(j.Results, x)
		}
	}
	j.ResultsMore = len(r.results) > len(j.Results)
	return j
}

// ---------- routes ----------

func (s *Server) registerBulkRoutes() {
	rt := s.router
	rt.addCap("GET", "/bulk/kinds", "workspace.read", s.handleBulkKinds)
	rt.add("GET", "/intake/formats", false, s.handleIntakeFormats) // product information, like /plans
	s.registerOCRRoutes()                                          // OCR confirmations (ocr.go)
	bulkKindsMu.Lock()
	ids := append([]string{}, bulkOrder...)
	bulkKindsMu.Unlock()
	for _, id := range ids {
		k := bulkKindMap[id]
		base := "/bulk/" + k.ID
		rt.addCap("GET", base+"/template.xlsx", k.ReadCap, s.bulkHandler(k, s.handleBulkTemplate))
		rt.addCap("POST", base+"/imports", k.Cap, s.bulkHandler(k, s.handleBulkCreate))
		rt.addCap("GET", base+"/imports", k.ReadCap, s.bulkHandler(k, s.handleBulkList))
		rt.addCap("GET", base+"/imports/{id}", k.ReadCap, s.bulkHandler(k, s.handleBulkGet))
		rt.addCap("GET", base+"/imports/{id}/errors.csv", k.ReadCap, s.bulkHandler(k, s.handleBulkErrors))
		rt.addCap("GET", base+"/imports/{id}/results.csv", k.ReadCap, s.bulkHandler(k, s.handleBulkResults))
		rt.addCap("POST", base+"/imports/{id}/commit", k.Cap, s.bulkHandler(k, s.handleBulkCommit))
	}
}

type bulkHandlerFunc func(k *bulkKind, w http.ResponseWriter, r *http.Request, p params, a *authCtx) *apiError

func (s *Server) bulkHandler(k *bulkKind, h bulkHandlerFunc) handlerFunc {
	return func(w http.ResponseWriter, r *http.Request, p params, a *authCtx) *apiError {
		if !k.allowedFor(a) {
			return errf(http.StatusNotFound, "not_available", "%s are not kept in this kind of organisation", strings.ToLower(k.Title))
		}
		return h(k, w, r, p, a)
	}
}

func (s *Server) handleBulkKinds(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	lim := s.uploadLimits(a.Org.ID) // workstream U: the organisation's caps (D-028)
	bulkKindsMu.Lock()
	ids := append([]string{}, bulkOrder...)
	bulkKindsMu.Unlock()
	out := []map[string]any{}
	for _, id := range ids {
		k := bulkKindMap[id]
		if !k.allowedFor(a) || !a.can(k.ReadCap) {
			continue
		}
		cols := []map[string]any{}
		for _, c := range k.Cols {
			cols = append(cols, map[string]any{"name": c.Name, "required": c.Req, "help": c.Help})
		}
		out = append(out, map[string]any{"id": k.ID, "title": k.Title, "screen": k.Screen, "capability": k.Cap, "can_commit": a.can(k.Cap),
			"max_rows": k.maxRows(lim), "columns": cols, "notes": k.Notes, "template": "/bulk/" + k.ID + "/template.xlsx", "prefill": k.Prefill != nil})
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": out, "limits": map[string]any{"max_bytes": s.kUploadMax(a.Org.ID)}})
	return nil
}

func (s *Server) handleBulkTemplate(k *bulkKind, w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	lim := s.uploadLimits(a.Org.ID)
	header := make([]string, len(k.Cols))
	example := make([]string, len(k.Cols))
	for i, c := range k.Cols {
		header[i] = c.Name
		if c.Req {
			header[i] += "*"
		}
		example[i] = c.Example
	}
	rows := [][]string{header}
	prefilled := false
	if k.Prefill != nil && r.URL.Query().Get("prefill") == "1" {
		pre, err := k.Prefill(s, a)
		if err != nil {
			return repoErr(err)
		}
		rows = append(rows, pre...)
		prefilled = true
	}
	if !prefilled {
		rows = append(rows, example)
	}
	readme := [][]string{{k.Title + " — bulk upload template (ComplyMgmt.ai Records)"},
		{"Fill the " + k.Sheet + " sheet, one row per item. Columns marked * are required. Values only: formulas, macros and error cells are refused."},
		{"The example row uses synthetic values; replace or delete it before uploading."},
		{"Upload the file on the " + k.Screen + " screen. Records first shows a preview (add, update, unchanged or error for every row); nothing is saved until you commit, and a file with any error saves nothing."},
		{"Uploading the same file again changes nothing: rows are matched by their key and reported as unchanged."},
		{fmt.Sprintf("Limits: %d MB per file, %d data rows.", s.kUploadMax(a.Org.ID)>>20, k.maxRows(lim))},
		{"Control totals (optional): enter the number of data rows you expect in 'Expected rows' at upload; Records compares it with the rows it read."},
		{""}, {"Column", "Required", "Meaning"}}
	for _, c := range k.Cols {
		req := "optional"
		if c.Req {
			req = "required"
		}
		readme = append(readme, []string{c.Name, req, c.Help})
	}
	if len(k.Notes) > 0 {
		readme = append(readme, []string{""})
		for _, n := range k.Notes {
			readme = append(readme, []string{n})
		}
	}
	b, err := writeXLSX([]xlsxSheet{{Name: k.Sheet, Bold: 1, Rows: rows}, {Name: "README", Bold: 1, Rows: readme, Widths: []float64{28, 12, 90}}})
	if err != nil {
		return errf(http.StatusInternalServerError, "internal", "could not build template")
	}
	w.Header().Set("Content-Type", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="records-%s-template.xlsx"`, strings.ReplaceAll(k.ID, "_", "-")))
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(b)
	return nil
}

func (s *Server) handleBulkCreate(k *bulkKind, w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	maxBytes := s.kUploadMax(a.Org.ID) // workstream K setting uploads.max_bytes
	r.Body = http.MaxBytesReader(w, r.Body, maxBytes+64<<10)
	if err := r.ParseMultipartForm(1 << 20); err != nil {
		return errf(http.StatusBadRequest, "invalid_upload", "expected multipart/form-data with a 'file' field of at most %d MB", maxBytes>>20)
	}
	defer r.MultipartForm.RemoveAll()
	fh, hdr, err := r.FormFile("file")
	if err != nil {
		return errf(http.StatusBadRequest, "invalid_upload", "missing 'file' field")
	}
	defer fh.Close()
	data, err := io.ReadAll(io.LimitReader(fh, maxBytes+1))
	if err != nil || int64(len(data)) > maxBytes {
		return errf(http.StatusRequestEntityTooLarge, "too_large", "file too large (max %d MB)", maxBytes>>20)
	}
	name, _ := cleanText(hdr.Filename, 120)
	if name == "" {
		name = k.ID + ".xlsx"
	}
	now := s.now()
	rec := &bulkJobRec{BulkJob: BulkJob{ID: newID("blk_"), OrgID: a.Org.ID, Kind: k.ID, Status: "queued", Filename: name, Counts: map[string]int{},
		FileErrors: []string{}, CreatedBy: a.User.Name, CreatedAt: now}, data: data, a: a}
	h := s.bulk()
	h.put(rec, now)
	h.wg.Add(1)
	go s.runBulkValidation(k, rec)
	writeJSON(w, http.StatusAccepted, h.view(rec))
	return nil
}

func (s *Server) handleBulkList(k *bulkKind, w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	h := s.bulk()
	h.mu.Lock()
	var recs []*bulkJobRec
	for _, x := range h.recs {
		if x.OrgID == a.Org.ID && x.Kind == k.ID {
			recs = append(recs, x)
		}
	}
	h.mu.Unlock()
	out := []BulkJob{}
	for _, x := range recs {
		j := h.view(x)
		j.Results = nil
		out = append(out, j)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].CreatedAt.After(out[j].CreatedAt) })
	writeJSON(w, http.StatusOK, map[string]any{"items": out})
	return nil
}

func (s *Server) bulkJobFor(k *bulkKind, a *authCtx, id string) (*bulkJobRec, *apiError) {
	rec, ok := s.bulk().get(a.Org.ID, k.ID, id)
	if !ok {
		return nil, errNotFoundAPI
	}
	return rec, nil
}

func (s *Server) handleBulkGet(k *bulkKind, w http.ResponseWriter, r *http.Request, p params, a *authCtx) *apiError {
	rec, e := s.bulkJobFor(k, a, p["id"])
	if e != nil {
		return e
	}
	writeJSON(w, http.StatusOK, s.bulk().view(rec))
	return nil
}

func (s *Server) handleBulkErrors(k *bulkKind, w http.ResponseWriter, r *http.Request, p params, a *authCtx) *apiError {
	return s.bulkCSV(k, w, p, a, true)
}

func (s *Server) handleBulkResults(k *bulkKind, w http.ResponseWriter, r *http.Request, p params, a *authCtx) *apiError {
	return s.bulkCSV(k, w, p, a, false)
}

func (s *Server) bulkCSV(k *bulkKind, w http.ResponseWriter, p params, a *authCtx, errorsOnly bool) *apiError {
	rec, e := s.bulkJobFor(k, a, p["id"])
	if e != nil {
		return e
	}
	h := s.bulk()
	h.mu.Lock()
	status, fileErrs, results := rec.Status, append([]string{}, rec.FileErrors...), append([]BulkRowResult{}, rec.results...)
	h.mu.Unlock()
	if status == "queued" || status == "validating" {
		return errf(http.StatusConflict, "not_validated", "the file is still being checked")
	}
	var b bytes.Buffer
	cw := csv.NewWriter(&b)
	_ = cw.Write([]string{"row", "key", "result", "changes", "messages"})
	for _, m := range fileErrs {
		_ = cw.Write([]string{"", "", "error", "", csvNeutralise(m)})
	}
	for _, x := range results {
		if errorsOnly && x.Action != "error" {
			continue
		}
		_ = cw.Write([]string{strconv.Itoa(x.Row), csvNeutralise(x.Key), x.Action, csvNeutralise(strings.Join(x.Changes, "; ")), csvNeutralise(strings.Join(x.Messages, "; "))})
	}
	cw.Flush()
	name := "results"
	if errorsOnly {
		name = "errors"
	}
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="bulk-%s-%s-%s.csv"`, strings.ReplaceAll(k.ID, "_", "-"), rec.ID, name))
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(b.Bytes())
	return nil
}

func (s *Server) handleBulkCommit(k *bulkKind, w http.ResponseWriter, r *http.Request, p params, a *authCtx) *apiError {
	rec, e := s.bulkJobFor(k, a, p["id"])
	if e != nil {
		return e
	}
	h := s.bulk()
	var bad *apiError
	h.update(rec, func(x *bulkJobRec) {
		switch x.Status {
		case "ready":
			if s.now().Sub(x.CreatedAt) > bulkKeep {
				x.Status, x.Message, x.data = "expired", "the preview has expired; upload the file again", nil
				bad = errf(http.StatusConflict, "expired", "the preview has expired; upload the file again")
				return
			}
			x.Status, x.Message, x.a = "committing", "Saving", a
		case "done":
			bad = errf(http.StatusConflict, "already_committed", "this import was already committed")
		case "invalid":
			bad = errf(http.StatusConflict, "import_invalid", "the file has %d row(s) to correct; nothing can be saved until they are fixed", x.ErrorCount)
		default:
			bad = errf(http.StatusConflict, "not_ready", "the import is %s", x.Status)
		}
	})
	if bad != nil {
		return bad
	}
	h.wg.Add(1)
	go s.runBulkCommit(k, rec)
	writeJSON(w, http.StatusAccepted, h.view(rec))
	return nil
}

// ---------- jobs ----------

func (s *Server) bulkAcquire(h *bulkHolder) bool {
	select {
	case h.sem <- struct{}{}:
		return true
	case <-h.quit:
		return false
	}
}

func (s *Server) runBulkValidation(k *bulkKind, rec *bulkJobRec) {
	h := s.bulk()
	defer h.wg.Done()
	if !s.bulkAcquire(h) {
		h.update(rec, func(x *bulkJobRec) {
			x.Status, x.Message, x.data = "failed", "the server stopped before checking the file", nil
		})
		return
	}
	defer func() { <-h.sem }()
	start := time.Now()
	h.update(rec, func(x *bulkJobRec) { x.Status = "validating" })
	ctx, cancel := context.WithTimeout(context.Background(), bulkTimeout)
	defer cancel()
	plan, fileErrs, err := s.bulkPlan(ctx, k, rec, false)
	now := s.now()
	h.update(rec, func(x *bulkJobRec) {
		x.FinishedAt = &now
		x.DurationMS = time.Since(start).Milliseconds()
		if err != nil {
			x.Status, x.Message, x.data = "failed", "the file could not be checked; nothing was saved", nil
			log.Printf("platform: bulk %s validation %s: %v", k.ID, x.ID, err)
			return
		}
		x.FileErrors = fileErrs
		x.applyPlan(plan)
		if x.ErrorCount > 0 || len(fileErrs) > 0 {
			x.Status, x.data = "invalid", nil
			x.Message = fmt.Sprintf("%d row(s) and %d file problem(s) to correct; nothing was saved", x.ErrorCount, len(fileErrs))
			return
		}
		x.Status = "ready"
		x.Message = bulkSummary(x.Counts) + " Commit to save."
	})
}

func (x *bulkJobRec) applyPlan(p *bulkCtx) {
	x.results = p.res
	x.digest = p.digest()
	x.Counts = map[string]int{"add": 0, "update": 0, "unchanged": 0, "error": 0}
	for _, r := range p.res {
		x.Counts[r.Action]++
	}
	x.Rows, x.Processed, x.ErrorCount = len(p.res), len(p.res), x.Counts["error"]
}

func bulkSummary(c map[string]int) string {
	return fmt.Sprintf("Checked: %d to add, %d to update, %d unchanged.", c["add"], c["update"], c["unchanged"])
}

func (s *Server) runBulkCommit(k *bulkKind, rec *bulkJobRec) {
	h := s.bulk()
	defer h.wg.Done()
	if !s.bulkAcquire(h) {
		h.update(rec, func(x *bulkJobRec) { x.Status, x.Message = "ready", "the server is stopping; commit again later" })
		return
	}
	defer func() { <-h.sem }()
	ctx, cancel := context.WithTimeout(context.Background(), bulkTimeout)
	defer cancel()
	plan, fileErrs, err := s.bulkPlan(ctx, k, rec, true)
	if err == nil && len(fileErrs) == 0 && plan.digest() != rec.digest {
		// the data changed since the preview: show the new preview, save nothing
		h.update(rec, func(x *bulkJobRec) {
			x.applyPlan(plan)
			x.Status = "ready"
			if x.ErrorCount > 0 {
				x.Status, x.data = "invalid", nil
			}
			x.Message = "The data changed since the preview, so nothing was saved. Review the updated preview. " + bulkSummary(x.Counts)
		})
		return
	}
	if err == nil && len(fileErrs) > 0 {
		err = fmt.Errorf("file problems at commit: %s", strings.Join(fileErrs, "; "))
	}
	if err == nil {
		err = s.bulkApply(plan)
	}
	now := s.now()
	h.update(rec, func(x *bulkJobRec) {
		if err != nil {
			x.Status, x.Message = "failed", "nothing was saved: "+bulkCommitReason(err)
			log.Printf("platform: bulk %s commit %s: %v", k.ID, x.ID, err)
			return
		}
		x.Status, x.CommittedAt, x.data = "done", &now, nil
		x.Message = fmt.Sprintf("Saved: %d added, %d updated, %d unchanged.", x.Counts["add"], x.Counts["update"], x.Counts["unchanged"])
	})
	if err == nil {
		for _, f := range plan.after {
			f()
		}
		a := rec.a
		e := AuditEntry{Time: now, RequestID: newID("req_"), OrgID: a.Org.ID, ActorID: a.User.ID, ActorEmail: a.User.Email, ActorRole: a.Role.ID, ActorOrgID: a.User.OrgID,
			Method: "POST", Route: "/bulk/" + k.ID + "/imports/{id}/commit", SubjectID: rec.ID, Status: http.StatusOK, Action: "bulk." + k.ID + ".commit",
			Detail: fmt.Sprintf("%d added, %d updated, %d unchanged", rec.Counts["add"], rec.Counts["update"], rec.Counts["unchanged"])}
		if a.Grant != nil {
			e.GrantID, e.OnBehalfOf = a.Grant.ID, a.Org.ID
		}
		s.writeAudit(e)
	}
}

func bulkCommitReason(err error) string {
	if ae, ok := err.(*apiError); ok {
		return ae.Msg
	}
	return "a row could not be saved; upload the file again"
}

// bulkApply saves every change in one atomic batch.
func (s *Server) bulkApply(p *bulkCtx) error {
	if len(p.apply) == 0 {
		return nil
	}
	run := func(tx Repository) error {
		for _, f := range p.apply {
			if err := f(tx); err != nil {
				return err
			}
		}
		return nil
	}
	if b, ok := s.repo.(bulkBatcher); ok {
		return b.Batch(run)
	}
	return run(s.repo)
}

// ---------- parsing and planning ----------

// bulkRow is one data row of the uploaded sheet.
type bulkRow struct {
	N     int
	cells map[string]xcell // lower-case column name -> cell
}

func (r bulkRow) get(col string) string {
	x, ok := r.cells[strings.ToLower(col)]
	if !ok {
		return ""
	}
	v := strings.TrimSpace(x.V)
	if x.Numeric && bulkDateCol(col) {
		if d, ok := excelSerialDate(v); ok {
			return d
		}
	}
	return v
}

func (r bulkRow) cell(col string) xcell { return r.cells[strings.ToLower(col)] }

func bulkDateCol(col string) bool {
	l := strings.ToLower(col)
	return strings.Contains(l, "date") || strings.Contains(l, "valid") || strings.HasSuffix(l, "from") || strings.HasSuffix(l, " to")
}

// bulkCtx is what a kind's Plan works with.
type bulkCtx struct {
	s      *Server
	a      *authCtx
	ctx    context.Context
	k      *bulkKind
	commit bool // planning for the commit (expensive work such as hashing happens only then)
	rows   []bulkRow
	res    []BulkRowResult
	apply  []func(tx Repository) error
	keys   map[string]int
	onRow  func(n int)
	jobID  string
	after  []func() // run once the batch is saved (explicit audit entries)
}

func (c *bulkCtx) each(fn func(r bulkRow)) error {
	for i, r := range c.rows {
		if i%500 == 0 {
			if err := c.ctx.Err(); err != nil {
				return fmt.Errorf("bulk %s: %w", c.k.ID, err)
			}
			if c.onRow != nil {
				c.onRow(i)
			}
		}
		if msg := bulkCellProblem(r); msg != "" {
			c.fail(r, "", msg)
			continue
		}
		fn(r)
	}
	return nil
}

// bulkCellProblem refuses formula and error cells anywhere in the row.
func bulkCellProblem(r bulkRow) string {
	for name, x := range r.cells {
		if x.Formula {
			return "column " + quote(name) + ": formulas are not accepted; paste values only"
		}
		if x.Error {
			return "column " + quote(name) + ": the cell holds a spreadsheet error value"
		}
	}
	return ""
}

// claim records a row's natural key; a key already used by another row of
// the file is an error on the later row.
func (c *bulkCtx) claim(r bulkRow, key string) bool {
	k := strings.ToUpper(key)
	if prev, dup := c.keys[k]; dup {
		c.fail(r, key, fmt.Sprintf("the same item is also on row %d", prev))
		return false
	}
	c.keys[k] = r.N
	return true
}

func (c *bulkCtx) fail(r bulkRow, key string, msgs ...string) {
	c.res = append(c.res, BulkRowResult{Row: r.N, Key: key, Action: "error", Messages: msgs})
}

func (c *bulkCtx) unchanged(r bulkRow, key string) {
	c.res = append(c.res, BulkRowResult{Row: r.N, Key: key, Action: "unchanged"})
}

// change records an add or update and the closure that saves it.
func (c *bulkCtx) change(r bulkRow, key string, isNew bool, changes []string, apply func(tx Repository) error) {
	act := "update"
	if isNew {
		act = "add"
	}
	c.res = append(c.res, BulkRowResult{Row: r.N, Key: key, Action: act, Changes: changes})
	c.apply = append(c.apply, apply)
}

// digest identifies the planned changes, so a commit can tell whether the
// data moved since the preview.
func (c *bulkCtx) digest() string {
	h := sha256.New()
	for _, r := range c.res {
		fmt.Fprintf(h, "%d\x00%s\x00%s\x00%s\x00%s\n", r.Row, r.Key, r.Action, strings.Join(r.Changes, "\x01"), strings.Join(r.Messages, "\x01"))
	}
	return hex.EncodeToString(h.Sum(nil))
}

// bulkPlan reads the file and runs the kind's Plan. File-level problems
// (unreadable file, missing columns, too many rows) are returned separately.
func (s *Server) bulkPlan(ctx context.Context, k *bulkKind, rec *bulkJobRec, commit bool) (*bulkCtx, []string, error) {
	h := s.bulk()
	h.mu.Lock()
	if rec.data == nil && rec.Status == "committing" {
		rec.data = h.loadUpload(rec) // a preview restored after a restart
	}
	data, a := rec.data, rec.a
	h.mu.Unlock()
	c := &bulkCtx{s: s, a: a, ctx: ctx, k: k, commit: commit, keys: map[string]int{}, jobID: rec.ID, res: []BulkRowResult{}}
	if data == nil {
		return c, []string{"the uploaded file is no longer held; upload it again"}, nil
	}
	rows, fileErrs := bulkReadRows(k, rec.Filename, data, s.uploadLimits(rec.OrgID))
	if len(fileErrs) > 0 {
		return c, fileErrs, nil
	}
	c.rows = rows
	h.update(rec, func(x *bulkJobRec) { x.Rows = len(rows) })
	c.onRow = func(n int) { h.update(rec, func(x *bulkJobRec) { x.Processed = n }) }
	if err := k.Plan(c); err != nil {
		return nil, nil, err
	}
	sort.SliceStable(c.res, func(i, j int) bool { return c.res[i].Row < c.res[j].Row })
	return c, nil, nil
}

// bulkReadRows reads the kind's sheet (or the first sheet that is not a
// README) of an XLSX file, or a CSV file, into rows keyed by column name.
func bulkReadRows(k *bulkKind, filename string, data []byte, lim xlsxLimitSet) ([]bulkRow, []string) {
	var grid [][]xcell
	sheetName := k.Sheet
	if strings.HasSuffix(strings.ToLower(filename), ".csv") {
		raw, err := csvToRaw(data, lim)
		if err != nil {
			return nil, []string{"the CSV file could not be read: " + err.Error()}
		}
		grid = raw.rows
	} else {
		book, err := readXLSX(data, lim)
		if err != nil {
			if err == errMacro {
				return nil, []string{"macro-enabled workbooks are not accepted; save the file as .xlsx without macros"}
			}
			return nil, []string{"the file is not a readable .xlsx workbook: " + err.Error()}
		}
		name := ""
		for _, n := range book.Order {
			if strings.EqualFold(n, k.Sheet) {
				name = n
			}
		}
		if name == "" {
			for _, n := range book.Order {
				if !bulkInfoSheet(n) {
					name = n
					break
				}
			}
		}
		if name == "" {
			return nil, []string{"the workbook has no " + k.Sheet + " sheet"}
		}
		sheetName, grid = name, book.Sheets[name]
	}
	if len(grid) == 0 {
		return nil, []string{"the " + sheetName + " sheet is empty"}
	}
	col := map[int]string{}
	seen := map[string]bool{}
	for i, x := range grid[0] {
		n := strings.ToLower(strings.TrimSuffix(strings.TrimSpace(x.V), "*"))
		if n != "" {
			col[i], seen[n] = n, true
		}
	}
	var errs []string
	for _, c := range k.Cols {
		if c.Req && !seen[strings.ToLower(c.Name)] {
			errs = append(errs, "missing required column: "+c.Name)
		}
	}
	if len(errs) > 0 {
		return nil, errs
	}
	var rows []bulkRow
	for i, raw := range grid[1:] {
		cells := map[string]xcell{}
		blank := true
		for j, x := range raw {
			n, ok := col[j]
			if !ok {
				continue
			}
			cells[n] = x
			if strings.TrimSpace(x.V) != "" {
				blank = false
			}
		}
		if blank {
			continue
		}
		if max := k.maxRows(lim); len(rows) >= max {
			return nil, []string{fmt.Sprintf("more than %d data rows; split the file", max)}
		}
		rows = append(rows, bulkRow{N: i + 2, cells: cells})
	}
	if len(rows) == 0 {
		return nil, []string{"the " + sheetName + " sheet has no data rows"}
	}
	return rows, nil
}

func bulkInfoSheet(name string) bool {
	switch strings.ToLower(strings.TrimSpace(name)) {
	case "readme", "read me", "instructions", "help", "guide", "lists", "control", "notes":
		return true
	}
	return false
}

// bulkDiff lists the fields that differ, as "field: old → new".
func bulkDiff(pairs ...string) []string {
	var out []string
	for i := 0; i+2 < len(pairs); i += 3 {
		if pairs[i+1] != pairs[i+2] {
			from := pairs[i+1]
			if from == "" {
				from = "(blank)"
			}
			to := pairs[i+2]
			if to == "" {
				to = "(blank)"
			}
			out = append(out, pairs[i]+": "+from+" → "+to)
		}
	}
	return out
}

// bulkYes reads a Y/N column.
func bulkYes(v string) (bool, bool) {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "", "n", "no", "false", "0":
		return false, true
	case "y", "yes", "true", "1":
		return true, true
	}
	return false, false
}

func bulkSplit(v string) []string {
	var out []string
	for _, x := range strings.FieldsFunc(v, func(r rune) bool { return r == ';' || r == ',' || r == '|' }) {
		if x = strings.TrimSpace(x); x != "" {
			out = append(out, x)
		}
	}
	return out
}

// bulkMsg turns an API error from a single-item validator into a row message.
func bulkMsg(e *apiError) string {
	if e == nil {
		return ""
	}
	if f, ok := e.Extra["fields"].(map[string]string); ok && len(f) > 0 {
		var parts []string
		for _, k := range sortedKeys(f) {
			parts = append(parts, k+": "+f[k])
		}
		return strings.Join(parts, "; ")
	}
	return e.Msg
}

// bulkLocations maps location codes and names (upper case) to locations the
// caller may act on.
func (s *Server) bulkLocations(a *authCtx) (map[string]string, map[string]string, error) {
	locs, err := s.repo.ListLocations(a.Org.ID)
	if err != nil {
		return nil, nil, fmt.Errorf("list locations: %w", err)
	}
	profs, err := s.repo.LocationProfiles(a.Org.ID)
	if err != nil {
		return nil, nil, fmt.Errorf("location profiles: %w", err)
	}
	byKey, names := map[string]string{}, map[string]string{}
	for _, l := range locs {
		names[l.ID] = l.Name
		byKey[strings.ToUpper(l.Name)] = l.ID
		if c := profs[l.ID].Code; c != "" {
			byKey[strings.ToUpper(c)] = l.ID
		}
	}
	return byKey, names, nil
}

// bulkLocation resolves a Location Code (or name) column for a row.
func (c *bulkCtx) location(byKey map[string]string, v string) (string, string) {
	if v == "" {
		return "", "location code is required"
	}
	id, ok := byKey[strings.ToUpper(strings.TrimSpace(v))]
	if !ok {
		return "", "unknown location " + quote(v)
	}
	if !c.a.inScope(id) {
		return "", "location " + quote(v) + " is outside your access"
	}
	return id, ""
}
