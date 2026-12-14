package platform

// Statutory display notices and abstracts (the owner-supplied "Records —
// Abstracts & Notices pack v1.0", a free add-on with the subscription):
//
//   GET/PUT /locations/{id}/notice-data   per-location notice data
//   POST    /notices/packs                 generate a notices pack (job)
//   GET     /notices/packs[/{id}]          list / progress and results
//   GET     /notices/packs/{id}/download.zip, /files/{n}
//
// Notice data and pack jobs live in DataDir/notices.json; pack ZIPs in
// DataDir/notices/<id>.zip. Generation runs on a small worker pool in the
// style of the bundle workers, with the same per-org cap on active jobs.
// Downloads are never charged (the pack is included in the subscription);
// they require a signed-in member of the org with output.read.

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/jackc/pgx/v5/pgxpool"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"interim-registers/compliance"
	"interim-registers/notices"
	"interim-registers/workforce"
)

// ---------- store ----------

// NoticeDataRecord is the stored notice data of one location.
type NoticeDataRecord struct {
	OrgID      string       `json:"org_id"`
	LocationID string       `json:"location_id"`
	Data       notices.Data `json:"data"`
	Origin     string       `json:"origin"` // user | upload | demo_seed
	UpdatedAt  time.Time    `json:"updated_at"`
	UpdatedBy  string       `json:"updated_by,omitempty"`
}

// NoticePackFile is one file of a generated notices pack.
type NoticePackFile struct {
	N          int    `json:"n"` // 1-based index for /files/{n}
	Path       string `json:"path"`
	Kind       string `json:"kind"`
	ItemID     string `json:"item_id,omitempty"`
	Lang       string `json:"lang,omitempty"`
	Order      int    `json:"display_order,omitempty"`
	Pages      int    `json:"pages,omitempty"`
	SHA256     string `json:"sha256"`
	Size       int    `json:"size"`
	LocationID string `json:"location_id"`
}

// NoticePackLocation is the progress and result of one location.
type NoticePackLocation struct {
	LocationID   string              `json:"location_id"`
	LocationName string              `json:"location_name"`
	State        string              `json:"state"`
	Status       string              `json:"status"` // queued | running | done | failed
	Error        string              `json:"error,omitempty"`
	Folder       string              `json:"folder,omitempty"`
	PDF          bool                `json:"pdf"`
	PDFNote      string              `json:"pdf_note,omitempty"`
	Report       []notices.ReportRow `json:"report,omitempty"`
	Gaps         []string            `json:"gaps,omitempty"`
	Notices      int                 `json:"notices"`
}

// NoticePackRequest is the body of POST /notices/packs.
type NoticePackRequest struct {
	LocationIDs   []string `json:"location_ids"`
	IncludeOldLaw *bool    `json:"include_old_law,omitempty"`
	IncludeDraft  *bool    `json:"include_draft,omitempty"`
	Languages     []string `json:"languages,omitempty"`
}

// NoticePack is a notices-pack job.
type NoticePack struct {
	ID         string               `json:"id"`
	OrgID      string               `json:"org_id"`
	Status     string               `json:"status"` // queued | running | done | partial | failed
	Request    NoticePackRequest    `json:"request"`
	Locations  []NoticePackLocation `json:"locations"`
	Done       int                  `json:"done"`
	Failed     int                  `json:"failed"`
	Total      int                  `json:"total"`
	Files      []NoticePackFile     `json:"files"`
	Engine     map[string]any       `json:"engine"`
	CreatedBy  string               `json:"created_by"`
	CreatedAt  time.Time            `json:"created_at"`
	FinishedAt *time.Time           `json:"finished_at,omitempty"`
	ZipSHA256  string               `json:"zip_sha256,omitempty"`
	ZipSize    int64                `json:"zip_size,omitempty"`
	Error      string               `json:"error,omitempty"`
}

type noticeState struct {
	Version int                         `json:"version"`
	Data    map[string]NoticeDataRecord `json:"data"` // org_id|location_id
	Packs   map[string]NoticePack       `json:"packs"`
}

type noticeStore struct {
	mu   sync.RWMutex
	dir  string
	path string
	st   noticeState
	pg   *pgxpool.Pool // shared records.notice_state when set (notices_pg.go)
	ver  int64         // version of st in records.notice_state
}

func openNoticeStore(dir string, pool ...*pgxpool.Pool) (*noticeStore, error) {
	if err := os.MkdirAll(filepath.Join(dir, "notices"), 0o700); err != nil {
		return nil, err
	}
	ns := &noticeStore{dir: dir, path: filepath.Join(dir, "notices.json")}
	b, err := os.ReadFile(ns.path)
	switch {
	case err == nil:
		if err := json.Unmarshal(b, &ns.st); err != nil {
			return nil, fmt.Errorf("platform: corrupt %s: %w", ns.path, err)
		}
	case errors.Is(err, os.ErrNotExist):
		ns.st.Version = 1
	default:
		return nil, err
	}
	if ns.st.Data == nil {
		ns.st.Data = map[string]NoticeDataRecord{}
	}
	if ns.st.Packs == nil {
		ns.st.Packs = map[string]NoticePack{}
	}
	if len(pool) > 0 && pool[0] != nil {
		ns.attachNoticePG(pool[0])
	}
	return ns, nil
}

// mutate applies fn under the lock and persists; on a failed write the
// state is restored from the copy taken before fn.
func (n *noticeStore) mutate(fn func(st *noticeState) error) error {
	n.mu.Lock()
	defer n.mu.Unlock()
	if n.pg != nil {
		return n.mutatePG(fn)
	}
	before, err := json.Marshal(&n.st)
	if err != nil {
		return err
	}
	if err := fn(&n.st); err != nil {
		return err
	}
	b, err := json.Marshal(&n.st)
	if err == nil {
		err = writeFileAtomic(n.path, b)
	}
	if err != nil {
		var old noticeState
		if json.Unmarshal(before, &old) == nil {
			n.st = old
		}
		return err
	}
	return nil
}

// readLock takes the read lock; with the shared table it takes the write
// lock and reloads the state first, so reads see other replicas' changes.
func (n *noticeStore) readLock() {
	if n.pg == nil {
		n.mu.RLock()
		return
	}
	n.mu.Lock()
	if err := n.refreshLocked(); err != nil {
		log.Printf("platform: notices state reload failed, serving the cached copy: %v", err)
	}
}

func (n *noticeStore) readUnlock() {
	if n.pg == nil {
		n.mu.RUnlock()
		return
	}
	n.mu.Unlock()
}

func dataKey(orgID, locID string) string { return orgID + "|" + locID }

func (n *noticeStore) data(orgID, locID string) (NoticeDataRecord, bool) {
	n.readLock()
	defer n.readUnlock()
	r, ok := n.st.Data[dataKey(orgID, locID)]
	return r, ok
}

func (n *noticeStore) putData(r NoticeDataRecord) error {
	return n.mutate(func(st *noticeState) error {
		st.Data[dataKey(r.OrgID, r.LocationID)] = r
		return nil
	})
}

func (n *noticeStore) pack(orgID, id string) (NoticePack, error) {
	n.readLock()
	defer n.readUnlock()
	p, ok := n.st.Packs[id]
	if !ok || p.OrgID != orgID {
		return NoticePack{}, ErrNotFound
	}
	return p, nil
}

func (n *noticeStore) packs(orgID string) []NoticePack {
	n.readLock()
	defer n.readUnlock()
	var out []NoticePack
	for _, p := range n.st.Packs {
		if orgID == "" || p.OrgID == orgID {
			out = append(out, p)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if !out[i].CreatedAt.Equal(out[j].CreatedAt) {
			return out[i].CreatedAt.After(out[j].CreatedAt)
		}
		return out[i].ID < out[j].ID
	})
	return out
}

func (n *noticeStore) updatePack(orgID, id string, fn func(p *NoticePack)) (NoticePack, error) {
	var out NoticePack
	err := n.mutate(func(st *noticeState) error {
		p, ok := st.Packs[id]
		if !ok || p.OrgID != orgID {
			return ErrNotFound
		}
		p.Locations = append([]NoticePackLocation(nil), p.Locations...)
		fn(&p)
		st.Packs[id] = p
		out = p
		return nil
	})
	return out, err
}

func (n *noticeStore) zipPath(id string) (string, error) {
	if !validID(id) {
		return "", fmt.Errorf("platform: invalid notices pack id %q", id)
	}
	return filepath.Join(n.dir, "notices", id+".zip"), nil
}

// ---------- service ----------

// noticeHolder is the Server's notices state: the store opens lazily under
// DataDir; the generator is set by SetNoticeGenerator.
type noticeHolder struct {
	once  sync.Once
	store *noticeStore
	err   error

	mu    sync.RWMutex
	gen   *notices.Generator
	tasks chan noticeTask
	quit  chan struct{}
	wg    sync.WaitGroup
	stop  sync.Once
}

type noticeTask struct{ orgID, id string }

func (s *Server) noticeStore() (*noticeStore, *apiError) {
	h := &s.notices
	h.once.Do(func() { h.store, h.err = openNoticeStore(s.cfg.DataDir, noticePool(s.repo)) })
	if h.err != nil {
		log.Printf("platform: notices store: %v", h.err)
		return nil, storageErr(h.err)
	}
	return h.store, nil
}

func (s *Server) noticeGen() *notices.Generator {
	s.notices.mu.RLock()
	defer s.notices.mu.RUnlock()
	return s.notices.gen
}

// SetNoticeGenerator enables notices packs (loaded pack, PDF engine or the
// reason it is unavailable) and starts their worker.
func (s *Server) SetNoticeGenerator(g *notices.Generator) error {
	st, e := s.noticeStore()
	if e != nil {
		return e
	}
	h := &s.notices
	h.mu.Lock()
	h.gen = g
	start := h.tasks == nil
	if start {
		h.tasks = make(chan noticeTask, 64)
		h.quit = make(chan struct{})
	}
	h.mu.Unlock()
	if !start {
		return nil
	}
	// jobs left queued or running by a restart are marked failed
	for _, p := range st.packs("") {
		if p.Status == "queued" || p.Status == "running" {
			_, _ = st.updatePack(p.OrgID, p.ID, func(x *NoticePack) {
				now := s.now()
				x.Status, x.Error, x.FinishedAt = "failed", "interrupted by a server restart; generate the pack again", &now
			})
		}
	}
	h.wg.Add(1)
	go func() {
		defer h.wg.Done()
		for {
			select {
			case <-h.quit:
				return
			case t := <-h.tasks:
				s.runNoticePack(t)
			}
		}
	}()
	return nil
}

func (s *Server) stopNotices() {
	h := &s.notices
	h.mu.RLock()
	q := h.quit
	h.mu.RUnlock()
	if q == nil {
		return
	}
	h.stop.Do(func() { close(q) })
	h.wg.Wait()
}

func (s *Server) noticeRoutes() {
	rt := s.router
	rt.addCap("GET", "/locations/{id}/notice-data", "location.read", s.handleGetNoticeData)
	rt.addCap("PUT", "/locations/{id}/notice-data", "location.manage", s.handlePutNoticeData)
	rt.addCap("POST", "/locations/{id}/notice-data/clear", "location.manage", s.handleClearNoticeList)
	rt.addCap("POST", "/notices/packs", "output.create", s.handleCreateNoticePack)
	rt.addCap("GET", "/notices/packs", "output.read", s.handleListNoticePacks)
	rt.addCap("GET", "/notices/packs/{id}", "output.read", s.handleGetNoticePack)
	rt.addCap("GET", "/notices/packs/{id}/download.zip", "output.read", s.handleDownloadNoticePack)
	rt.addCap("GET", "/notices/packs/{id}/files/{n}", "output.read", s.handleNoticePackFile)
}

// ---------- sources ----------

func noticeLocation(l workforce.Location) notices.Location {
	return notices.Location{ID: l.ID, Name: l.Name, Address: l.Address, City: l.City, State: l.State, PIN: l.PIN, ManagerName: l.ManagerName,
		PrincipalEmployer: l.PrincipalEmployer, Contractor: l.Contractor, Headcount: l.Headcount, EstablishmentTypes: l.EstablishmentTypes,
		Registrations: l.Registrations}
}

// noticeSource gathers what one location's notices are generated from:
// the org, the location, its notice data and the latest dataset with
// employees at the location (active workers and whether women are employed).
func (s *Server) noticeSource(orgID string, loc workforce.Location) (notices.Source, error) {
	src := notices.Source{Location: noticeLocation(loc)}
	if org, err := s.repo.Org(orgID); err == nil {
		src.OrgName = s.employerOrg(org, loc).Name // phase 2 A: the location's legal employer
	}
	st, e := s.noticeStore()
	if e != nil {
		return src, e
	}
	if r, ok := st.data(orgID, loc.ID); ok {
		src.Data = r.Data
		if !r.UpdatedAt.IsZero() {
			src.WageRatesEnteredOn = r.UpdatedAt.Format("2006-01-02")
		}
	}
	// The holiday calendar of the year the notice data names (else this
	// year's), layered from the organisation's configured entries, else the
	// pack's file for that year, else none (the advisory gap).
	src.CalendarYear = s.noticeCalendarYear(src.Data.Fields)
	cal, _, err := s.holidayCalendarFor(context.Background(), orgID, loc, src.CalendarYear)
	if err != nil {
		return src, err
	}
	src.Calendar, src.CalendarResolved = cal, true
	today := s.now().Format("2006-01-02")
	if len(src.Data.Lists["wage_rates"]) == 0 {
		src.WageRates, src.WageRatesRef, src.WageRatesGap = s.noticeWageRates(orgID, loc, today)
	}
	dss, err := s.repo.ListDatasets(orgID)
	if err != nil {
		return src, err
	}
	for i := len(dss) - 1; i >= 0; i-- { // newest first
		ds := dss[i]
		var workers []map[string]string
		women := false
		for _, emp := range ds.Employees {
			if emp.LocationID != loc.ID || (emp.DOL != "" && emp.DOL < today) {
				continue
			}
			workers = append(workers, map[string]string{"name": emp.Name, "designation": emp.Designation})
			if emp.Gender == "F" {
				women = true
			}
		}
		if len(workers) == 0 {
			continue
		}
		src.DatasetRef = fmt.Sprintf("%q (%s)", ds.Name, ds.ID)
		src.DatasetWorkers = workers
		src.DatasetWomen = &women
		break
	}
	return src, nil
}

// ---------- notice data API ----------

func (s *Server) noticeDataView(a *authCtx, loc workforce.Location) (map[string]any, *apiError) {
	st, e := s.noticeStore()
	if e != nil {
		return nil, e
	}
	rec, ok := st.data(a.Org.ID, loc.ID)
	if !ok {
		rec = NoticeDataRecord{OrgID: a.Org.ID, LocationID: loc.ID, Data: notices.Data{Fields: map[string]string{}, Lists: map[string][]map[string]string{}}}
	}
	if rec.Data.Fields == nil {
		rec.Data.Fields = map[string]string{}
	}
	if rec.Data.Lists == nil {
		rec.Data.Lists = map[string][]map[string]string{}
	}
	langs := []map[string]string{}
	for _, c := range notices.LangCodes() {
		langs = append(langs, map[string]string{"code": c, "name": notices.LangName(c)})
	}
	v := map[string]any{
		"location_id": loc.ID, "location": loc, "data": rec.Data, "stored": ok, "origin": rec.Origin,
		"schema":    map[string]any{"groups": notices.FieldGroups, "fields": notices.Fields, "lists": notices.Lists},
		"languages": langs,
	}
	if ok {
		v["updated_at"], v["updated_by"] = rec.UpdatedAt, rec.UpdatedBy
	}
	g := s.noticeGen()
	if g == nil {
		v["generator"] = map[string]any{"available": false, "reason": "the notices pack is not configured on this server"}
		return v, nil
	}
	src, err := s.noticeSource(a.Org.ID, loc)
	if err != nil {
		return nil, repoErr(err)
	}
	eff := g.Pack.ResolveSource(src)
	v["effective"] = eff
	v["applicability"] = g.Pack.Decide(eff, notices.Options{})
	_, info, err := s.holidayCalendarFor(context.Background(), a.Org.ID, loc, src.CalendarYear)
	if err != nil {
		return nil, storageErr(err)
	}
	hc := map[string]any{"value": notices.HolidaySourceCalendar, "year": info.Year, "source": info.Source, "label": info.Label,
		"gap": info.Gap, "holidays_for_state": len(info.Holidays), "settings_path": "/records/workspace/holiday-calendar"}
	if info.Label == "" {
		hc["label"] = fmt.Sprintf("Holiday calendar %d — not configured", info.Year)
	}
	if src.Calendar != nil {
		hc["provenance_status"] = src.Calendar.ProvenanceStatus
	}
	v["holiday_calendar"] = hc
	v["generator"] = s.engineView(g)
	return v, nil
}

func (s *Server) engineView(g *notices.Generator) map[string]any {
	out := map[string]any{"available": true, "pack_version": notices.PackVersion}
	if g.Engine == nil {
		out["pdf"] = false
		if g.Why != nil {
			out["pdf_unavailable"] = g.Why
			out["pdf_note"] = g.Why.Error()
		}
		return out
	}
	out["pdf"] = true
	out["soffice_sha256"] = g.Engine.SHA256
	missing := map[string]string{}
	for _, c := range notices.LangCodes() {
		if f := g.Engine.FontMissing(c); f != "" {
			missing[c] = f
		}
	}
	out["fonts_missing"] = missing
	return out
}

func (s *Server) noticeLocationFor(a *authCtx, id string) (workforce.Location, *apiError) {
	loc, err := s.repo.Location(a.Org.ID, id)
	if err != nil {
		return loc, repoErr(err)
	}
	if !a.inScope(loc.ID) {
		return loc, errNotFoundAPI
	}
	return loc, nil
}

func (s *Server) handleGetNoticeData(w http.ResponseWriter, r *http.Request, p params, a *authCtx) *apiError {
	loc, e := s.noticeLocationFor(a, p["id"])
	if e != nil {
		return e
	}
	v, e := s.noticeDataView(a, loc)
	if e != nil {
		return e
	}
	writeJSON(w, http.StatusOK, v)
	return nil
}

func (s *Server) handlePutNoticeData(w http.ResponseWriter, r *http.Request, p params, a *authCtx) *apiError {
	loc, e := s.noticeLocationFor(a, p["id"])
	if e != nil {
		return e
	}
	var in notices.Data
	if e := decodeJSON(r, &in); e != nil {
		return e
	}
	clean, errs := notices.Normalise(in)
	if len(errs) > 0 {
		return validationErr(errs)
	}
	st, e := s.noticeStore()
	if e != nil {
		return e
	}
	if err := st.putData(NoticeDataRecord{OrgID: a.Org.ID, LocationID: loc.ID, Data: clean, Origin: "user", UpdatedAt: s.now(), UpdatedBy: a.User.ID}); err != nil {
		return repoErr(err)
	}
	v, e := s.noticeDataView(a, loc)
	if e != nil {
		return e
	}
	writeJSON(w, http.StatusOK, v)
	return nil
}

// ---------- packs ----------

const maxNoticeLocations = 20

func (s *Server) handleCreateNoticePack(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	if e := s.intakeOpen(w); e != nil { // phase 2: operations intake switch
		return e
	}
	var req NoticePackRequest
	if e := decodeJSON(r, &req); e != nil {
		return e
	}
	g := s.noticeGen()
	if g == nil {
		return errf(http.StatusServiceUnavailable, "notices_unavailable", "the notices pack is not configured on this server")
	}
	if len(req.LocationIDs) == 0 || len(req.LocationIDs) > maxNoticeLocations {
		return errf(http.StatusUnprocessableEntity, "validation_failed", "location_ids needs 1 to %d locations", maxNoticeLocations)
	}
	seen := map[string]bool{}
	var locs []workforce.Location
	for _, id := range req.LocationIDs {
		if seen[id] {
			continue
		}
		seen[id] = true
		if !validID(id) {
			return errf(http.StatusUnprocessableEntity, "validation_failed", "invalid location id %q", id)
		}
		if !a.inScope(id) {
			return errOutOfScope
		}
		l, err := s.repo.Location(a.Org.ID, id)
		if err != nil {
			if errors.Is(err, ErrNotFound) {
				return errf(http.StatusUnprocessableEntity, "unknown_location", "location %s does not exist", id)
			}
			return repoErr(err)
		}
		locs = append(locs, l)
	}
	var langs []string
	for _, l := range req.Languages {
		l = strings.ToLower(strings.TrimSpace(l))
		if notices.LangName(l) == "" {
			return errf(http.StatusUnprocessableEntity, "validation_failed", "unknown language %q (use %s)", l, strings.Join(notices.LangCodes(), ", "))
		}
		if !contains(langs, l) {
			langs = append(langs, l)
		}
	}
	req.Languages = langs
	req.LocationIDs = nil
	pk := NoticePack{ID: newID("ntp_"), OrgID: a.Org.ID, Status: "queued", Request: req, CreatedBy: a.User.ID, CreatedAt: s.now(),
		Engine: s.engineView(g), Files: []NoticePackFile{}}
	used := map[string]bool{}
	for _, l := range locs {
		pk.Request.LocationIDs = append(pk.Request.LocationIDs, l.ID)
		folder := sanitizeName(l.Name)
		base := folder
		for i := 2; used[strings.ToLower(folder)]; i++ {
			folder = fmt.Sprintf("%s (%d)", base, i)
		}
		used[strings.ToLower(folder)] = true
		pk.Locations = append(pk.Locations, NoticePackLocation{LocationID: l.ID, LocationName: l.Name, State: l.State, Status: "queued", Folder: folder})
	}
	pk.Total = len(pk.Locations)
	st, e := s.noticeStore()
	if e != nil {
		return e
	}
	// the same per-org cap as bundles: one org cannot queue unbounded work
	s.bundleMu.Lock()
	active := 0
	for _, x := range st.packs(a.Org.ID) {
		if x.Status == "queued" || x.Status == "running" {
			active++
		}
	}
	if active >= maxActiveBundlesPerOrg {
		s.bundleMu.Unlock()
		w.Header().Set("Retry-After", "30")
		return errf(http.StatusTooManyRequests, "too_many_active_packs", "%d notices packs are already being prepared; wait for one to finish", active)
	}
	err := st.mutate(func(x *noticeState) error { x.Packs[pk.ID] = pk; return nil })
	s.bundleMu.Unlock()
	if err != nil {
		return repoErr(err)
	}
	s.notices.mu.RLock()
	tasks := s.notices.tasks
	s.notices.mu.RUnlock()
	select {
	case tasks <- noticeTask{orgID: pk.OrgID, id: pk.ID}:
	default:
		_, _ = st.updatePack(pk.OrgID, pk.ID, func(x *NoticePack) {
			now := s.now()
			x.Status, x.Error, x.FinishedAt = "failed", "the server is busy; try again shortly", &now
		})
		w.Header().Set("Retry-After", "30")
		return errf(http.StatusServiceUnavailable, "busy", "the notices queue is full; try again shortly")
	}
	writeJSON(w, http.StatusAccepted, map[string]any{"id": pk.ID, "status": pk.Status, "total": pk.Total})
	return nil
}

func (s *Server) runNoticePack(t noticeTask) {
	st, e := s.noticeStore()
	g := s.noticeGen()
	if e != nil || g == nil {
		return
	}
	if cur, err := st.pack(t.orgID, t.id); err == nil && cur.Status != "queued" { // phase 2: cancelled by operations
		return
	}
	pk, err := st.updatePack(t.orgID, t.id, func(p *NoticePack) { p.Status = "running" })
	if err != nil {
		log.Printf("platform: notices pack %s: %v", t.id, err)
		return
	}
	var outs []*notices.LocationPack
	for i := range pk.Locations {
		_, _ = st.updatePack(t.orgID, t.id, func(p *NoticePack) { p.Locations[i].Status = "running" })
		lp, gerr := s.generateLocation(g, pk, pk.Locations[i])
		_, _ = st.updatePack(t.orgID, t.id, func(p *NoticePack) {
			x := &p.Locations[i]
			if gerr != nil {
				x.Status, x.Error = "failed", truncate(gerr.Error(), 500)
				p.Failed++
				return
			}
			x.Status, x.PDF, x.PDFNote, x.Report, x.Gaps = "done", lp.PDF, lp.PDFNote, lp.Report, lp.Applicable.Gaps
			for _, f := range lp.Files {
				if f.Kind == "docx" {
					x.Notices++
				}
			}
			p.Done++
		})
		if gerr == nil {
			outs = append(outs, lp)
		}
	}
	pk, _ = st.pack(t.orgID, t.id)
	var zipBytes []byte
	var man []notices.ManifestEntry
	var zerr error
	if len(outs) > 0 {
		zipBytes, man, zerr = notices.Zip(outs, s.noticeReadme(pk, outs), map[string]any{"pack_id": pk.ID, "generated_at": s.now().Format(time.RFC3339),
			"pack_version": notices.PackVersion, "engine": pk.Engine}, s.now())
		if zerr == nil {
			if _, zerr = st.zipPath(pk.ID); zerr == nil {
				_, zerr = s.arts.Put(pk.OrgID, "notices/"+pk.ID+".zip", zipBytes)
			}
		}
	}
	_, err = st.updatePack(t.orgID, t.id, func(p *NoticePack) {
		now := s.now()
		p.FinishedAt = &now
		switch {
		case zerr != nil:
			p.Status, p.Error = "failed", "the pack archive could not be assembled: "+truncate(zerr.Error(), 300)
		case p.Done == 0:
			p.Status = "failed"
		case p.Failed == 0:
			p.Status = "done"
		default:
			p.Status = "partial"
		}
		if zerr == nil && len(zipBytes) > 0 {
			p.ZipSHA256, p.ZipSize = sha256Hex(zipBytes), int64(len(zipBytes))
			p.Files = []NoticePackFile{}
			for i, m := range man {
				order := 0
				if n, err := strconv.Atoi(strings.SplitN(filepath.Base(m.Path), "_", 2)[0]); err == nil {
					order = n
				}
				p.Files = append(p.Files, NoticePackFile{N: i + 1, Path: m.Path, Kind: m.Kind, ItemID: m.ItemID, Lang: m.Lang, Order: order, Pages: m.Pages,
					SHA256: m.SHA256, Size: m.Size, LocationID: m.LocationID})
			}
		}
	})
	if err != nil {
		log.Printf("platform: notices pack %s: %v", t.id, err)
	}
}

func (s *Server) generateLocation(g *notices.Generator, pk NoticePack, pl NoticePackLocation) (lp *notices.LocationPack, err error) {
	defer func() {
		if rec := recover(); rec != nil {
			log.Printf("platform: notices pack %s: panic: %v", pk.ID, rec)
			lp, err = nil, errors.New("internal error while generating")
		}
	}()
	loc, err := s.repo.Location(pk.OrgID, pl.LocationID)
	if err != nil {
		return nil, errors.New("location no longer exists")
	}
	src, err := s.noticeSource(pk.OrgID, loc)
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()
	lp, err = g.Generate(ctx, src, notices.Options{IncludeOldLaw: pk.Request.IncludeOldLaw, IncludeDraft: pk.Request.IncludeDraft, Languages: pk.Request.Languages}, s.now())
	if err != nil {
		return nil, err
	}
	lp.Folder = pl.Folder
	return lp, nil
}

func (s *Server) noticeReadme(pk NoticePack, outs []*notices.LocationPack) string {
	var b strings.Builder
	p := func(f string, a ...any) { fmt.Fprintf(&b, f+"\n", a...) }
	org, _ := s.repo.Org(pk.OrgID)
	p("RECORDS — NOTICES PACK (statutory display notices and abstracts)")
	p("==================================================================")
	p("Organisation: %s", org.Name)
	p("Pack id:      %s", pk.ID)
	p("Prepared at:  %s", s.now().Format(time.RFC3339))
	p("Source:       Records — Abstracts & Notices pack %s (Karma Management Global Consulting Solutions Pvt Ltd), a free add-on with the Records subscription.", notices.PackVersion)
	p("")
	p("Each location folder holds its notices numbered in display order (DOCX, and PDF when the PDF engine is available;")
	p("A3 poster PDFs for wall abstracts) and GENERATION_REPORT.csv: why each notice applies, its text status, which")
	p("fields were left blank and the gaps. MANIFEST.json lists the SHA-256 of every file in this archive.")
	p("")
	for _, lp := range outs {
		n := 0
		for _, f := range lp.Files {
			if f.Kind == "docx" {
				n++
			}
		}
		p("  %s (%s): %d notice(s)", lp.LocationName, lp.State, n)
		if lp.PDFNote != "" {
			p("    PDF: %s", lp.PDFNote)
		}
		for _, g := range lp.Applicable.Gaps {
			if strings.HasPrefix(g, "Holiday list:") {
				p("    Advisory: %s", g)
			}
		}
	}
	p("")
	p("Before display:")
	p("  * The footer of every page states the source, applicable period, language and text status. \"Unofficial")
	p("    translation – verify\" texts must be verified before display; draft-rule notices are not in force.")
	p("  * Verify wage rates, holiday dates and authority details against the current notifications. A holiday list")
	p("    taken from the pack's packaged calendar for its year is owner_supplied_unverified; a year with no holiday")
	p("    calendar is listed above as \"holiday calendar for <year> not configured\" and its holiday table is blank.")
	p("  * Blank values print as blank lines to be filled by hand; nothing is assumed or defaulted.")
	p("  * Print A4 notices at 100 %%; display at a conspicuous place and replace them whenever a particular changes.")
	p("  * Not legal advice; no legal sign-off is claimed.")
	return b.String()
}

func noticePackInScope(a *authCtx, p NoticePack) bool {
	if !a.scoped() {
		return true
	}
	for _, id := range p.Request.LocationIDs {
		if !a.inScope(id) {
			return false
		}
	}
	return len(p.Request.LocationIDs) > 0
}

func noticePackView(p NoticePack) map[string]any {
	return map[string]any{"id": p.ID, "status": p.Status, "done": p.Done, "failed": p.Failed, "total": p.Total, "request": p.Request,
		"locations": p.Locations, "files": p.Files, "engine": p.Engine, "created_at": p.CreatedAt, "finished_at": p.FinishedAt,
		"zip_sha256": p.ZipSHA256, "zip_size": p.ZipSize, "error": p.Error, "charged": false,
		"billing_note": "Included with the Records subscription: notices packs are never charged."}
}

func (s *Server) handleListNoticePacks(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	st, e := s.noticeStore()
	if e != nil {
		return e
	}
	out := []map[string]any{}
	for _, p := range st.packs(a.Org.ID) {
		if !noticePackInScope(a, p) {
			continue
		}
		v := noticePackView(p)
		delete(v, "files")
		out = append(out, v)
	}
	writeJSON(w, http.StatusOK, map[string]any{"packs": out})
	return nil
}

func (s *Server) noticePackFor(a *authCtx, id string) (NoticePack, *noticeStore, *apiError) {
	st, e := s.noticeStore()
	if e != nil {
		return NoticePack{}, nil, e
	}
	p, err := st.pack(a.Org.ID, id)
	if err != nil {
		return p, st, repoErr(err)
	}
	if !noticePackInScope(a, p) {
		return p, st, errNotFoundAPI
	}
	return p, st, nil
}

func (s *Server) handleGetNoticePack(w http.ResponseWriter, r *http.Request, p params, a *authCtx) *apiError {
	pk, _, e := s.noticePackFor(a, p["id"])
	if e != nil {
		return e
	}
	writeJSON(w, http.StatusOK, noticePackView(pk))
	return nil
}

func (s *Server) noticeZip(pk NoticePack, st *noticeStore) ([]byte, *apiError) {
	if pk.ZipSHA256 == "" || (pk.Status != "done" && pk.Status != "partial") {
		return nil, errf(http.StatusConflict, "pack_not_ready", "the notices pack is %s; download is available when it is done or partial", pk.Status)
	}
	if _, err := st.zipPath(pk.ID); err != nil {
		return nil, errNotFoundAPI
	}
	data, err := s.arts.Get(pk.OrgID, "notices/"+pk.ID+".zip")
	if err != nil {
		return nil, repoErr(err)
	}
	if sha256Hex(data) != pk.ZipSHA256 {
		return nil, errf(http.StatusInternalServerError, "integrity", "the stored notices pack failed its integrity check")
	}
	return data, nil
}

func (s *Server) handleDownloadNoticePack(w http.ResponseWriter, r *http.Request, p params, a *authCtx) *apiError {
	pk, st, e := s.noticePackFor(a, p["id"])
	if e != nil {
		return e
	}
	if e := s.requireApprovedNoticePackDownload(a, pk.ID); e != nil { // item 3: downloads gated on approval
		return e
	}
	data, e := s.noticeZip(pk, st)
	if e != nil {
		return e
	}
	// Never charged: notices are included with the subscription.
	w.Header().Set("Content-Type", "application/zip")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="records-notices-%s.zip"`, pk.ID))
	w.Header().Set("X-Content-SHA256", pk.ZipSHA256)
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(data)
	return nil
}

func (s *Server) handleNoticePackFile(w http.ResponseWriter, r *http.Request, p params, a *authCtx) *apiError {
	pk, st, e := s.noticePackFor(a, p["id"])
	if e != nil {
		return e
	}
	if e := s.requireApprovedNoticePackDownload(a, pk.ID); e != nil { // item 3: downloads gated on approval
		return e
	}
	n, err := strconv.Atoi(p["n"])
	if err != nil || n < 1 || n > len(pk.Files) {
		return errNotFoundAPI
	}
	f := pk.Files[n-1]
	data, e := s.noticeZip(pk, st)
	if e != nil {
		return e
	}
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return errf(http.StatusInternalServerError, "integrity", "the stored notices pack is unreadable")
	}
	var body []byte
	for _, zf := range zr.File {
		if zf.Name != f.Path {
			continue
		}
		rc, err := zf.Open()
		if err != nil {
			return errf(http.StatusInternalServerError, "integrity", "the stored notices pack is unreadable")
		}
		body, err = io.ReadAll(io.LimitReader(rc, 64<<20))
		rc.Close()
		if err != nil {
			return errf(http.StatusInternalServerError, "integrity", "the stored notices pack is unreadable")
		}
	}
	if body == nil || sha256Hex(body) != f.SHA256 {
		return errf(http.StatusInternalServerError, "integrity", "file %d failed its integrity check", n)
	}
	ct, disp := "application/octet-stream", "attachment"
	switch strings.ToLower(filepath.Ext(f.Path)) {
	case ".pdf":
		ct, disp = "application/pdf", "inline"
	case ".docx":
		ct = "application/vnd.openxmlformats-officedocument.wordprocessingml.document"
	case ".csv":
		ct = "text/csv; charset=utf-8"
	case ".json":
		ct = "application/json"
	case ".txt":
		ct = "text/plain; charset=utf-8"
	}
	name := strings.Map(func(r rune) rune {
		if r < 0x20 || r > 0x7e || r == '"' || r == '\\' || r == '/' {
			return '_'
		}
		return r
	}, filepath.Base(f.Path))
	w.Header().Set("Content-Type", ct)
	w.Header().Set("Content-Disposition", fmt.Sprintf(`%s; filename="%s"`, disp, name))
	w.Header().Set("X-Content-SHA256", f.SHA256)
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(body)
	return nil
}

// noticeWageRates fills the notices' wage-rate tables when the location's
// notice data has none: the organisation's MW_Rate_Master rows for the
// location's state and minimum-wage zone in force today, else the owner
// minimum-wage table when it settles one rate per skill category
// (compliance.NoticeWageRates). Otherwise it returns why the table is blank.
func (s *Server) noticeWageRates(orgID string, loc workforce.Location, today string) ([]map[string]string, string, string) {
	m, _ := s.orgMasters(orgID)
	// Team gaps item 10: a location without a minimum-wage zone in a state
	// whose rates differ by zone gets a blank table and the reason.
	if strings.TrimSpace(loc.MWZone) == "" && len(compliance.MWZonesKnown(loc.State, m.MWRates)) > 1 {
		return nil, "", mwZoneMissingReason(loc)
	}
	{
		var rows []map[string]string
		for _, r := range m.MWRates {
			// the same row rule as the minimum-wage check (compliance.OrgMWRowApplies)
			if !compliance.OrgMWRowApplies(r, loc, today) {
				continue
			}
			daily, monthly, derived := compliance.OrgMWRates(r)
			if daily == "" && monthly == "" {
				continue
			}
			cat := r.SkillCategory
			if r.ScheduledEmployment != "" {
				cat = r.ScheduledEmployment + " — " + cat
			}
			switch derived {
			case "daily":
				daily += " (derived)"
			case "monthly":
				monthly += " (derived)"
			}
			rows = append(rows, map[string]string{"category": cat, "total_day": daily, "total_month": monthly})
		}
		if len(rows) > 0 {
			sort.SliceStable(rows, func(i, j int) bool { return rows[i]["category"] < rows[j]["category"] })
			return rows, fmt.Sprintf("the organisation's MW_Rate_Master (%s%s, in force on %s)", loc.State, zoneSuffix(loc.MWZone), today), ""
		}
	}
	shops := false
	for _, t := range loc.EstablishmentTypes {
		if t == "shop" || t == "commercial" {
			shops = true
		}
	}
	return compliance.NoticeWageRates(loc.State, loc.MWZone, shops, today)
}

// mwZoneMissingReason is the blank wage-rate table reason when the
// location has no minimum-wage zone and the state's rates differ by zone.
func mwZoneMissingReason(loc workforce.Location) string {
	name := strings.TrimSpace(loc.Name)
	if name == "" {
		name = "this location"
	}
	return fmt.Sprintf("Set the minimum-wage zone for %s: %s rates differ by zone.", name, strings.TrimSpace(loc.State))
}

func zoneSuffix(z string) string {
	if z = strings.TrimSpace(z); z != "" {
		return ", " + z
	}
	return ""
}
