// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

// Parameter review workflow (workstream V), platform org only.
//
//	GET  /admin/freshness/reviews        minimum-wage revision calendar with status per state/UT and
//	                                     Central (upcoming | due | overdue | current), this quarter's
//	                                     review items for every other family, close-outs, settings
//	POST /admin/freshness/reviews/close  close an item (JSON, or multipart with a "file"):
//	                                     {item_id, outcome, source_url, release_id?, note?}
//	                                     minimum wages: outcome "published" needs a published rule
//	                                     release (GOV04, maker ≠ checker ≠ publisher) carrying
//	                                     min_wage.monthly rows for the state; "no_revision" records
//	                                     that nothing was notified this cycle. Quarterly items:
//	                                     "updated" (optionally with the release) or "confirmed_unchanged".
//	POST /admin/freshness/quarterly/run  create this quarter's items (idempotent)
//	GET|PUT /admin/freshness/settings    N (upcoming days), M (overdue days), quarter start months,
//	                                     per-state cycle overrides
//
// State lives in DATA_DIR/freshness_reviews.json (and attached files under
// DATA_DIR/freshness_files/, named by sha256) behind a small store so the
// phase 3 PostgreSQL store and workstream K's settings registry can replace it.

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"interim-registers/compliance"
)

type freshnessQuarterlyRec struct {
	Item      compliance.QuarterlyItem `json:"item"`
	CreatedAt time.Time                `json:"created_at"`
	Status    string                   `json:"status"` // open | closed
}

type freshnessReviewState struct {
	Settings        compliance.ReviewSettings        `json:"settings"`
	SettingsVersion int                              `json:"settings_version"`
	SettingsBy      string                           `json:"settings_by,omitempty"`
	Closures        []compliance.ReviewClosure       `json:"closures"`
	Quarterly       map[string]freshnessQuarterlyRec `json:"quarterly"`
}

type freshnessReviewStore struct {
	mu   sync.Mutex
	path string
	st   freshnessReviewState
}

var freshnessStores sync.Map // data dir → *freshnessReviewStore

func (s *Server) freshnessReviews() (*freshnessReviewStore, error) {
	dir := s.cfg.DataDir
	if v, ok := freshnessStores.Load(dir); ok {
		return v.(*freshnessReviewStore), nil
	}
	fs := &freshnessReviewStore{path: filepath.Join(dir, "freshness_reviews.json"),
		st: freshnessReviewState{Settings: compliance.DefaultReviewSettings(), Quarterly: map[string]freshnessQuarterlyRec{}}}
	b, err := os.ReadFile(fs.path)
	switch {
	case err == nil:
		if err := json.Unmarshal(b, &fs.st); err != nil {
			return nil, fmt.Errorf("read %s: %w", fs.path, err)
		}
		if fs.st.Quarterly == nil {
			fs.st.Quarterly = map[string]freshnessQuarterlyRec{}
		}
	case !errors.Is(err, os.ErrNotExist):
		return nil, fmt.Errorf("read %s: %w", fs.path, err)
	}
	v, _ := freshnessStores.LoadOrStore(dir, fs)
	return v.(*freshnessReviewStore), nil
}

// mutate applies fn and writes the file atomically; on failure memory is restored.
func (f *freshnessReviewStore) mutate(fn func(st *freshnessReviewState) error) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	b0, _ := json.Marshal(f.st)
	if err := fn(&f.st); err != nil {
		_ = json.Unmarshal(b0, &f.st)
		return err
	}
	b, err := json.MarshalIndent(f.st, "", " ")
	if err == nil {
		tmp := f.path + ".tmp"
		if err = os.WriteFile(tmp, b, 0o600); err == nil {
			err = os.Rename(tmp, f.path)
		}
	}
	if err != nil {
		var old freshnessReviewState
		_ = json.Unmarshal(b0, &old)
		f.st = old
		return fmt.Errorf("write %s: %w", f.path, err)
	}
	return nil
}

func (f *freshnessReviewStore) read(fn func(st freshnessReviewState)) {
	f.mu.Lock()
	defer f.mu.Unlock()
	fn(f.st)
}

func (s *Server) registerFreshnessReviewRoutes(rt *router) {
	rt.addCap("GET", "/admin/freshness/reviews", "freshness.read", s.handleFreshnessReviews)
	rt.addCap("POST", "/admin/freshness/reviews/close", "freshness.review", s.handleFreshnessClose)
	rt.addCap("POST", "/admin/freshness/quarterly/run", "freshness.review", s.handleFreshnessQuarterlyRun)
	rt.addCap("GET", "/admin/freshness/settings", "freshness.read", s.handleFreshnessSettings)
	rt.addCap("PUT", "/admin/freshness/settings", "freshness.review", s.handlePutFreshnessSettings)
}

// FreshnessQuarterlyEnsure creates this quarter's review items once (from
// its first working day) and notifies the platform org; it returns how many
// items it created. Safe to call repeatedly (workstream N's scheduler may).
func (s *Server) FreshnessQuarterlyEnsure() (int, error) {
	fs, err := s.freshnessReviews()
	if err != nil {
		return 0, err
	}
	var set compliance.ReviewSettings
	fs.read(func(st freshnessReviewState) { set = st.Settings })
	items := compliance.QuarterlyReviewItems(s.now(), set)
	created := 0
	err = fs.mutate(func(st *freshnessReviewState) error {
		for _, it := range items {
			if _, ok := st.Quarterly[it.ID]; ok {
				continue
			}
			st.Quarterly[it.ID] = freshnessQuarterlyRec{Item: it, CreatedAt: s.now(), Status: "open"}
			created++
		}
		return nil
	})
	if err == nil && created > 0 {
		s.notify(PlatformOrgID, "reminder", fmt.Sprintf("Quarterly parameter review opened: %d items (quarter from %s)", created, items[0].Quarter),
			"PT, LWF, EPF/ESI, bonus, gratuity, NFH and holidays, leave, Labour Code rules, return due dates and penalties: confirm unchanged or update, with a source.",
			"/records/workspace/admin/freshness?tab=quarterly")
	}
	return created, err
}

func (s *Server) freshnessReviewView(fs *freshnessReviewStore) map[string]any {
	var st freshnessReviewState
	fs.read(func(x freshnessReviewState) {
		b, _ := json.Marshal(x)
		_ = json.Unmarshal(b, &st)
	})
	mw := compliance.MWCycleStates(s.now(), st.Settings, st.Closures)
	counts := map[string]int{"upcoming": 0, "due": 0, "overdue": 0, "current": 0}
	for _, m := range mw {
		counts[m.Status]++
	}
	q := make([]freshnessQuarterlyRec, 0, len(st.Quarterly))
	for _, r := range st.Quarterly {
		q = append(q, r)
	}
	sort.Slice(q, func(i, j int) bool {
		if q[i].Item.Quarter != q[j].Item.Quarter {
			return q[i].Item.Quarter > q[j].Item.Quarter
		}
		return q[i].Item.ID < q[j].Item.ID
	})
	open := 0
	for _, r := range q {
		if r.Status == "open" {
			open++
		}
	}
	if st.Closures == nil {
		st.Closures = []compliance.ReviewClosure{}
	}
	return map[string]any{"as_of_day": s.now().Format("2006-01-02"), "settings": st.Settings.Normalize(), "settings_version": st.SettingsVersion,
		"min_wage": mw, "min_wage_counts": counts, "quarterly": q, "quarterly_open": open, "closures": st.Closures,
		"settings_note": "N, M, quarter start months and cycles are platform settings (default 30, 45, Jan/Apr/Jul/Oct); the settings registry will hold them."}
}

// GET /admin/freshness/reviews
func (s *Server) handleFreshnessReviews(w http.ResponseWriter, _ *http.Request, _ params, a *authCtx) *apiError {
	if e := freshnessPlatformOnly(a); e != nil {
		return e
	}
	if _, err := s.FreshnessQuarterlyEnsure(); err != nil {
		return errf(http.StatusInternalServerError, "store_error", "review store: %v", err)
	}
	fs, err := s.freshnessReviews()
	if err != nil {
		return errf(http.StatusInternalServerError, "store_error", "review store: %v", err)
	}
	writeJSON(w, http.StatusOK, s.freshnessReviewView(fs))
	return nil
}

// POST /admin/freshness/quarterly/run
func (s *Server) handleFreshnessQuarterlyRun(w http.ResponseWriter, _ *http.Request, _ params, a *authCtx) *apiError {
	if e := freshnessPlatformOnly(a); e != nil {
		return e
	}
	n, err := s.FreshnessQuarterlyEnsure()
	if err != nil {
		return errf(http.StatusInternalServerError, "store_error", "review store: %v", err)
	}
	writeJSON(w, http.StatusOK, map[string]any{"created": n})
	return nil
}

func (s *Server) handleFreshnessSettings(w http.ResponseWriter, _ *http.Request, _ params, a *authCtx) *apiError {
	if e := freshnessPlatformOnly(a); e != nil {
		return e
	}
	fs, err := s.freshnessReviews()
	if err != nil {
		return errf(http.StatusInternalServerError, "store_error", "review store: %v", err)
	}
	var out map[string]any
	fs.read(func(st freshnessReviewState) {
		out = map[string]any{"settings": st.Settings.Normalize(), "version": st.SettingsVersion, "defaults": compliance.DefaultReviewSettings()}
	})
	writeJSON(w, http.StatusOK, out)
	return nil
}

var freshnessCycles = map[string]bool{"apr_oct": true, "jan_jul": true, "annual_apr": true, "irregular_6m": true, "irregular_12m": true, "sector_wise": true}

// PUT /admin/freshness/settings
func (s *Server) handlePutFreshnessSettings(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	if e := freshnessPlatformOnly(a); e != nil {
		return e
	}
	var req compliance.ReviewSettings
	if e := decodeJSON(r, &req); e != nil {
		return e
	}
	if req.UpcomingDays < 1 || req.UpcomingDays > 180 || req.OverdueDays < 1 || req.OverdueDays > 365 {
		return errf(http.StatusBadRequest, "invalid_settings", "upcoming_days must be 1-180 and overdue_days 1-365")
	}
	seen := map[int]bool{}
	for _, m := range req.QuarterStartMonths {
		if m < 1 || m > 12 || seen[m] {
			return errf(http.StatusBadRequest, "invalid_settings", "quarter_start_months must be distinct months 1-12")
		}
		seen[m] = true
	}
	for j, c := range req.Cycles {
		if !freshnessCycles[c] {
			return errf(http.StatusBadRequest, "invalid_settings", "cycle %q for %s is not one of apr_oct, jan_jul, annual_apr, irregular_6m, irregular_12m, sector_wise", c, j)
		}
	}
	fs, err := s.freshnessReviews()
	if err != nil {
		return errf(http.StatusInternalServerError, "store_error", "review store: %v", err)
	}
	var ver int
	err = fs.mutate(func(st *freshnessReviewState) error {
		st.Settings, st.SettingsBy = req, a.User.Email
		st.SettingsVersion++
		ver = st.SettingsVersion
		return nil
	})
	if err != nil {
		return errf(http.StatusInternalServerError, "store_error", "review store: %v", err)
	}
	writeJSON(w, http.StatusOK, map[string]any{"settings": req.Normalize(), "version": ver})
	return nil
}

type freshnessCloseReq struct {
	ItemID    string `json:"item_id"`
	Outcome   string `json:"outcome"`
	SourceURL string `json:"source_url"`
	ReleaseID string `json:"release_id"`
	Note      string `json:"note"`
}

const freshnessFileMax = 10 << 20

var freshnessFileExt = map[string]bool{".pdf": true, ".png": true, ".jpg": true, ".jpeg": true, ".xlsx": true, ".xls": true, ".csv": true, ".html": true, ".htm": true}

// freshnessReadClose reads the close-out from JSON or multipart (with "file").
func (s *Server) freshnessReadClose(w http.ResponseWriter, r *http.Request) (freshnessCloseReq, string, string, *apiError) {
	var req freshnessCloseReq
	mt, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if mt != "multipart/form-data" {
		return req, "", "", decodeJSON(r, &req)
	}
	r.Body = http.MaxBytesReader(w, r.Body, freshnessFileMax+64<<10)
	if err := r.ParseMultipartForm(1 << 20); err != nil {
		return req, "", "", errf(http.StatusRequestEntityTooLarge, "too_large", "upload exceeds %d bytes or is malformed", freshnessFileMax)
	}
	req = freshnessCloseReq{ItemID: r.FormValue("item_id"), Outcome: r.FormValue("outcome"), SourceURL: r.FormValue("source_url"),
		ReleaseID: r.FormValue("release_id"), Note: r.FormValue("note")}
	f, hdr, err := r.FormFile("file")
	if err != nil {
		return req, "", "", nil // file is optional
	}
	defer f.Close()
	name := filepath.Base(hdr.Filename)
	ext := strings.ToLower(filepath.Ext(name))
	if !freshnessFileExt[ext] {
		return req, "", "", errf(http.StatusBadRequest, "file_type", "attach a PDF, image, spreadsheet, CSV or saved web page")
	}
	b, err := io.ReadAll(io.LimitReader(f, freshnessFileMax+1))
	if err != nil || len(b) > freshnessFileMax {
		return req, "", "", errf(http.StatusRequestEntityTooLarge, "too_large", "file exceeds %d bytes", freshnessFileMax)
	}
	sum := sha256.Sum256(b)
	sha := hex.EncodeToString(sum[:])
	dir := filepath.Join(s.cfg.DataDir, "freshness_files")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return req, "", "", errf(http.StatusInternalServerError, "store_error", "file store: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, sha+ext), b, 0o600); err != nil {
		return req, "", "", errf(http.StatusInternalServerError, "store_error", "file store: %v", err)
	}
	return req, name, sha, nil
}

// freshnessReleaseAsOf checks that releaseID is a published rule release
// carrying minimum-wage rows for state and returns their latest effective date.
func (s *Server) freshnessReleaseAsOf(releaseID, state string) (string, *apiError) {
	var rel GovRelease
	var ok bool
	s.repo.GovRead(func(g *govState) { rel, ok = g.Releases[releaseID] })
	if !ok {
		return "", errf(http.StatusNotFound, "release_not_found", "rule release %s not found", releaseID)
	}
	if rel.Status != "published" {
		return "", errf(http.StatusConflict, "release_not_published", "rule release %s is %s; publish it through the release review first", releaseID, rel.Status)
	}
	asOf := ""
	for _, it := range rel.Items {
		if it.Kind != "rule" || it.Rule == nil {
			continue
		}
		p := it.Rule.Param
		if strings.HasPrefix(p.Key, "min_wage.") && strings.EqualFold(strings.ReplaceAll(p.Jurisdiction, "&", "and"), strings.ReplaceAll(state, "&", "and")) && p.EffectiveFrom > asOf {
			asOf = p.EffectiveFrom
		}
	}
	if asOf == "" {
		return "", errf(http.StatusConflict, "release_without_rates", "rule release %s carries no minimum-wage rows for %s", releaseID, state)
	}
	return asOf, nil
}

// POST /admin/freshness/reviews/close
func (s *Server) handleFreshnessClose(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	if e := freshnessPlatformOnly(a); e != nil {
		return e
	}
	req, fileName, fileSHA, e := s.freshnessReadClose(w, r)
	if e != nil {
		return e
	}
	if !strings.HasPrefix(req.SourceURL, "https://") || len(req.SourceURL) > 1000 {
		return errf(http.StatusBadRequest, "source_required", "a source link (https) is required to close a review item")
	}
	fs, err := s.freshnessReviews()
	if err != nil {
		return errf(http.StatusInternalServerError, "store_error", "review store: %v", err)
	}
	c := compliance.ReviewClosure{ItemID: req.ItemID, Outcome: req.Outcome, SourceURL: req.SourceURL, FileName: fileName, FileSHA256: fileSHA,
		ReleaseID: req.ReleaseID, Note: truncate(req.Note, 1000), ClosedBy: a.User.Email, ClosedAt: s.now()}
	switch {
	case strings.HasPrefix(req.ItemID, "mw:"):
		var st freshnessReviewState
		fs.read(func(x freshnessReviewState) { st = x })
		var cur *compliance.MWCycleState
		for _, m := range compliance.MWCycleStates(s.now(), st.Settings, st.Closures) {
			if m.ItemID == req.ItemID {
				m := m
				cur = &m
			}
		}
		if cur == nil {
			return errf(http.StatusConflict, "stale_item", "%s is not the open minimum-wage cycle (reload the calendar)", req.ItemID)
		}
		c.Kind, c.Family, c.Jurisdiction, c.Cycle = "mw_cycle", "min_wage", cur.Jurisdiction, cur.Expected
		switch req.Outcome {
		case "published":
			if req.ReleaseID == "" {
				return errf(http.StatusBadRequest, "release_required", "enter or import the revised rates as rules and publish them through a rule release; give its id")
			}
			asOf, e := s.freshnessReleaseAsOf(req.ReleaseID, cur.Jurisdiction)
			if e != nil {
				return e
			}
			if asOf <= cur.EffectiveAsOf {
				return errf(http.StatusConflict, "release_not_newer", "the release's rates are effective %s, not after the rates held (%s)", asOf, cur.EffectiveAsOf)
			}
			c.NewAsOf = asOf
		case "no_revision":
		default:
			return errf(http.StatusBadRequest, "invalid_outcome", "minimum-wage items close as published or no_revision")
		}
	case strings.HasPrefix(req.ItemID, "q:"):
		var rec freshnessQuarterlyRec
		var ok bool
		fs.read(func(x freshnessReviewState) { rec, ok = x.Quarterly[req.ItemID] })
		if !ok {
			return errf(http.StatusNotFound, "not_found", "review item %s not found", req.ItemID)
		}
		if rec.Status == "closed" {
			return errf(http.StatusConflict, "already_closed", "review item %s is already closed", req.ItemID)
		}
		if req.Outcome != "updated" && req.Outcome != "confirmed_unchanged" {
			return errf(http.StatusBadRequest, "invalid_outcome", "quarterly items close as updated or confirmed_unchanged")
		}
		c.Kind, c.Family, c.Jurisdiction, c.Cycle = "quarterly", rec.Item.Family, rec.Item.Jurisdiction, rec.Item.Quarter
	default:
		return errf(http.StatusBadRequest, "invalid_item", "item_id must be a minimum-wage cycle (mw:…) or a quarterly item (q:…)")
	}
	err = fs.mutate(func(st *freshnessReviewState) error {
		st.Closures = append(st.Closures, c)
		if c.Kind == "quarterly" {
			rec := st.Quarterly[c.ItemID]
			rec.Status = "closed"
			st.Quarterly[c.ItemID] = rec
		}
		return nil
	})
	if err != nil {
		return errf(http.StatusInternalServerError, "store_error", "review store: %v", err)
	}
	s.auditSystem(PlatformOrgID, "freshness.review.close", c.ItemID, c.Outcome+" "+c.SourceURL)
	writeJSON(w, http.StatusOK, map[string]any{"closure": c, "view": s.freshnessReviewView(fs)})
	return nil
}

// FreshnessMWExpectation is one state's open minimum-wage revision for
// workstream N's revision watch (alertsMWRevisionSource). A state whose
// cycle was closed here (published release or "no revision notified")
// moves on to its next expected date; N treats a watched date that is no
// longer listed as closed.
type FreshnessMWExpectation struct {
	State        string `json:"state"`
	Label        string `json:"label"`
	ExpectedDate string `json:"expected_date"`
	Source       string `json:"source"`
	Status       string `json:"status"` // upcoming | due | overdue | current
	ItemID       string `json:"item_id"`
}

// FreshnessMWExpectations lists every state's next expected revision with
// its status today (settings and close-outs applied).
func (s *Server) FreshnessMWExpectations() []FreshnessMWExpectation {
	fs, err := s.freshnessReviews()
	if err != nil {
		return nil
	}
	var st freshnessReviewState
	fs.read(func(x freshnessReviewState) { st = x })
	var out []FreshnessMWExpectation
	for _, m := range compliance.MWCycleStates(s.now(), st.Settings, st.Closures) {
		if m.Expected == "" || m.Jurisdiction == "Central" {
			continue
		}
		out = append(out, FreshnessMWExpectation{State: m.Jurisdiction, Label: "MW/VDA revision (" + m.CycleLabel + ")", ExpectedDate: m.Expected,
			Source: "Records freshness calendar (mw_calendar.v1.json): " + m.CycleBasis, Status: m.Status, ItemID: m.ItemID})
	}
	return out
}

// FreshnessReviewFamilies lists the (state, family label) pairs of the
// quarterly review for workstream N's checklist (alertsFreshnessSource).
func FreshnessReviewFamilies() [][2]string {
	var out [][2]string
	for _, e := range compliance.FreshnessEntries() {
		if e.Family != "min_wage" {
			out = append(out, [2]string{e.Jurisdiction, e.FamilyLabel})
		}
	}
	return out
}
