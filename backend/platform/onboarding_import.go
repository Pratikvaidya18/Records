// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

// Onboarding workbook import at scale (CL-LOC-02 for 1 to 10,000+ locations).
//
// One workbook carries Entities, Locations, Contractors and Registrations
// sheets (template: GET /templates/onboarding.xlsx). An import is a job:
// POST /onboarding/imports validates the file in the background and reports
// progress; the result is a plan (counts, per-row errors as a CSV report).
// POST /onboarding/imports/{id}/commit applies a valid plan in one store
// write, so a file with any error saves nothing. Rows upsert by company code
// and location code, so uploading a corrected file again is idempotent:
// existing locations keep their id, jurisdiction decisions, aliases and
// assignments.
//
// Limits: 25 MB per file (the XLSX reader's zip-bomb, part and cell caps
// stay in force), 20,000 location rows, 200 contractors per location.

import (
	"bytes"
	"context"
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"interim-registers/workforce"
)

const (
	onboardingImportMaxBytes   = 25 << 20
	onboardingImportMaxRows    = 20000
	onboardingImportKeep       = 30 * time.Minute
	onboardingImportMaxHeld    = 50
	onboardingImportWorkers    = 2
	onboardingImportTimeout    = 10 * time.Minute
	onboardingImportErrorLines = 200 // inline; the CSV report has all of them
)

// onboardingImportRecord is one import job and, until committed or expired,
// its plan. The job and the plan are also stored (store_onboarding.go), so
// a restart neither loses a validated plan nor leaves a job "validating".
type onboardingImportRecord struct {
	OnboardingImportJob

	plan   *OnboardingPlan
	data   []byte
	report []byte // CSV: sheet,row,column,message
}

// onboardingImports holds the server's running import jobs; the repository
// holds every job's last stored state.
type onboardingImports struct {
	mu   sync.Mutex
	recs map[string]*onboardingImportRecord
	sem  chan struct{}
	wg   sync.WaitGroup
	quit chan struct{}
	once sync.Once
}

func (h *onboardingImports) init() {
	h.once.Do(func() {
		h.recs = map[string]*onboardingImportRecord{}
		h.sem = make(chan struct{}, onboardingImportWorkers)
		h.quit = make(chan struct{})
	})
}

func (h *onboardingImports) stop() {
	h.init()
	select {
	case <-h.quit:
	default:
		close(h.quit)
	}
	h.wg.Wait()
}

func (h *onboardingImports) get(orgID, id string) (*onboardingImportRecord, bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	r, ok := h.recs[id]
	if !ok || r.OrgID != orgID {
		return nil, false
	}
	return r, true
}

// put stores a new record, expiring old ones and bounding the held set.
func (h *onboardingImports) put(r *onboardingImportRecord, now time.Time) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for id, x := range h.recs {
		if now.Sub(x.CreatedAt) > onboardingImportKeep && x.Status != "validating" && x.Status != "committing" {
			delete(h.recs, id)
		}
	}
	if len(h.recs) >= onboardingImportMaxHeld {
		var oldest *onboardingImportRecord
		for _, x := range h.recs {
			if (oldest == nil || x.CreatedAt.Before(oldest.CreatedAt)) && x.Status != "validating" && x.Status != "committing" {
				oldest = x
			}
		}
		if oldest != nil {
			delete(h.recs, oldest.ID)
		}
	}
	h.recs[r.ID] = r
}

// snapshot copies the public fields under the lock.
func (h *onboardingImports) snapshot(r *onboardingImportRecord) onboardingImportRecord {
	h.mu.Lock()
	defer h.mu.Unlock()
	c := *r
	c.Errors = append([]string{}, r.Errors...)
	c.Counts = cloneCounts(r.Counts)
	c.plan, c.data, c.report = nil, nil, nil
	return c
}

func (h *onboardingImports) update(r *onboardingImportRecord, fn func(*onboardingImportRecord)) {
	h.mu.Lock()
	defer h.mu.Unlock()
	fn(r)
}

// ---------- routes ----------

func (s *Server) registerOnboardingImportRoutes() {
	rt := s.router
	rt.addCap("GET", "/templates/onboarding.xlsx", "location.read", s.handleOnboardingTemplate)
	rt.addCap("POST", "/onboarding/imports", "location.manage", s.handleOnboardingImportCreate)
	rt.addCap("GET", "/onboarding/imports", "location.read", s.handleOnboardingImportList)
	rt.addCap("GET", "/onboarding/imports/{id}", "location.read", s.handleOnboardingImportGet)
	rt.addCap("GET", "/onboarding/imports/{id}/errors.csv", "location.read", s.handleOnboardingImportErrors)
	rt.addCap("POST", "/onboarding/imports/{id}/commit", "location.manage", s.handleOnboardingImportCommit)
}

var (
	onboardingEntityCols   = []string{"Company Code*", "Legal Name*", "Common Name", "PAN", "GSTIN", "CIN", "Legal Form", "Registered Address", "State", "Parent Company Code", "Industry", "Country"}
	onboardingLocationCols = []string{"Location Code*", "Location Name*", "Company Code", "Establishment Code", "Address*", "Pincode*", "State", "City", "District", "MW Zone",
		"Establishment Types*", "Appropriate Government", "Activity Type", "Industry Tags", "Scenario tags", "Headcount band", "Start Date", "Principal Employer",
		"ISMW Licence", "ISMW Home States", "BOCW Project", "BOCW Estimated Cost", "BOCW Start", "BOCW End", "BOCW Cess Registration", "Country"}
	onboardingContractorCols   = []string{"Location Code*", "Contractor Name*", "Address", "Licence No", "Licence Valid To", "Nature of Work", "Max Workers"}
	onboardingRegistrationCols = []string{"Location Code*", "Registration Key*", "Number*", "Valid To"}
)

func (s *Server) handleOnboardingTemplate(w http.ResponseWriter, r *http.Request, _ params, _ *authCtx) *apiError {
	b, err := writeXLSX([]xlsxSheet{
		{Name: "Entities", Bold: 1, Rows: [][]string{onboardingEntityCols,
			{"SYN001", "Synthetic Industries Pvt Ltd", "Synthetic Industries", "", "", "", "private_limited", "Synthetic address: 1 Demo Road, Pune", "Maharashtra", "", "manufacturing", "IN"}}},
		{Name: "Locations", Bold: 1, Rows: [][]string{onboardingLocationCols,
			{"PNQ01", "Synthetic Pune plant", "SYN001", "", "Synthetic address: Plot 7, Demo MIDC", "410501", "Maharashtra", "Pune", "Pune", "Zone I", "factory;contractor_site", "state", "factory", "manufacturing", "pe", "100-299", "2026-04-01", "", "", "", "", "", "", "", "", "IN"},
			{"CHN02", "Synthetic Chennai project", "SYN001", "", "Synthetic address: 3 Demo Estate, Guindy", "600032", "Tamil Nadu", "Chennai", "Chennai", "", "bocw_site;ismw", "central", "project", "construction", "bocw", "50-99", "2026-06-01", "Synthetic Principal Employer Ltd", "SYN-ISMW-1", "Bihar;Odisha", "Demo warehouse build", "25000000", "2026-06-01", "2027-05-31", "SYN-CESS-1", "IN"}}},
		{Name: "Contractors", Bold: 1, Rows: [][]string{onboardingContractorCols,
			{"PNQ01", "Synthetic Facility Services", "Synthetic address: 15 Demo Service Road", "SYN-MH-CLRA-1101", "2027-03-31", "Housekeeping", "40"}}},
		{Name: "Registrations", Bold: 1, Rows: [][]string{onboardingRegistrationCols,
			{"PNQ01", "factory_licence", "SYN-MH-FAC-0002", "2027-12-31"}, {"PNQ01", "clra_rc", "SYN-MH-CLRA-RC-77", ""}, {"CHN02", "bocw_registration", "SYN-TN-BOCW-9", ""}}},
		{Name: "README", Rows: [][]string{
			{"Columns marked * are required. Rows upsert by Company Code and Location Code, so a corrected file can be uploaded again."},
			{"Location Code: " + locationCodeHint + ". It must be unique across the whole workspace, not only the client: a code already used by another client is refused."},
			{"Establishment Types (separate with ;): " + strings.Join(establishmentTypes, ", ") + ". " + establishmentHint},
			{"Scenario tags (separate with ;): " + strings.Join(onboardingLocScenarioTags, ", ") + " (pe = principal employer)."},
			{"Appropriate Government: state (default) or central. It decides whether the Central or the state CLRA, BOCW and ISMW rules apply."},
			{"Registration Key: " + strings.Join(registrationKeys, ", ")},
			{"Industry Tags (separate with ;): " + strings.Join(onboardingIndustryTags, ", ") + ". Activity Type: " + strings.Join(onboardingActivityTypes, ", ") + ". Headcount band: " + strings.Join(onboardingHeadcountBands, ", ")},
			{"State may be blank when the pincode identifies one state. Dates are YYYY-MM-DD. Country is IN."},
			{"This is the multi-company workbook: Entities, Locations, Contractors and Registrations for one or many companies in a single file (Onboarding > Bulk upload locations). To add locations for ONE company with weekly offs, use the separate 'Locations and weekly offs' template (Locations sheet + Weekly offs sheet) from that company's Locations page or the Onboarding page."},
			{"A workbook with no data rows on any sheet is refused. Fill at least one Entities or Locations row before uploading."},
			{"Limits: 25 MB, 20,000 location rows. Synthetic data only when trying Records."}}},
	})
	if err != nil {
		return errf(http.StatusInternalServerError, "internal", "could not build template").withCause(err)
	}
	w.Header().Set("Content-Type", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet")
	w.Header().Set("Content-Disposition", `attachment; filename="records-onboarding-template.xlsx"`)
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(b)
	return nil
}

func (s *Server) handleOnboardingImportCreate(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	if a.roleScopedOnly() {
		return errOutOfScope
	}
	r.Body = http.MaxBytesReader(w, r.Body, onboardingImportMaxBytes+64<<10)
	if err := r.ParseMultipartForm(1 << 20); err != nil {
		return errf(http.StatusBadRequest, "invalid_upload", "expected multipart/form-data with a 'file' field of at most 25 MB")
	}
	defer r.MultipartForm.RemoveAll()
	fh, hdr, err := r.FormFile("file")
	if err != nil {
		return errf(http.StatusBadRequest, "invalid_upload", "missing 'file' field")
	}
	defer fh.Close()
	data, err := io.ReadAll(io.LimitReader(fh, onboardingImportMaxBytes+1))
	if err != nil || len(data) > onboardingImportMaxBytes {
		return errf(http.StatusBadRequest, "invalid_upload", "file too large (max 25 MB)")
	}
	name, _ := cleanText(hdr.Filename, 120)
	if name == "" {
		name = "workbook.xlsx"
	}
	now := s.now()
	rec := &onboardingImportRecord{OnboardingImportJob: OnboardingImportJob{ID: newID("imp_"), OrgID: a.Org.ID, Status: "queued", Filename: name,
		Counts: map[string]int{}, Errors: []string{}, CreatedBy: a.User.Name, CreatedAt: now}, data: data}
	h := &s.imports
	h.init()
	if err := s.repo.PutOnboardingImport(rec.OnboardingImportJob); err != nil {
		return repoErr(err)
	}
	h.put(rec, now)
	s.importPrune(a.Org.ID)
	h.wg.Add(1)
	go s.runOnboardingValidation(rec, a)
	writeJSON(w, http.StatusAccepted, h.snapshot(rec))
	return nil
}

func (s *Server) handleOnboardingImportList(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	h := &s.imports
	h.init()
	h.mu.Lock()
	var recs []*onboardingImportRecord
	for _, x := range h.recs {
		if x.OrgID == a.Org.ID {
			recs = append(recs, x)
		}
	}
	h.mu.Unlock()
	out := []OnboardingImportJob{}
	held := map[string]bool{}
	for _, x := range recs {
		out = append(out, h.snapshot(x).OnboardingImportJob)
		held[x.ID] = true
	}
	stored, err := s.repo.ListOnboardingImports(a.Org.ID)
	if err != nil {
		return repoErr(err)
	}
	for _, j := range stored {
		if !held[j.ID] {
			out = append(out, s.importAfterRestart(j))
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].CreatedAt.After(out[j].CreatedAt) })
	writeJSON(w, http.StatusOK, map[string]any{"items": out, "limits": map[string]int{"max_bytes": onboardingImportMaxBytes, "max_rows": onboardingImportMaxRows}})
	return nil
}

func (s *Server) handleOnboardingImportGet(w http.ResponseWriter, r *http.Request, p params, a *authCtx) *apiError {
	rec, ok := s.importGet(a.Org.ID, p["id"])
	if !ok {
		return errNotFoundAPI
	}
	writeJSON(w, http.StatusOK, s.imports.snapshot(rec).OnboardingImportJob)
	return nil
}

func (s *Server) handleOnboardingImportErrors(w http.ResponseWriter, r *http.Request, p params, a *authCtx) *apiError {
	rec, ok := s.importGet(a.Org.ID, p["id"])
	if !ok {
		return errNotFoundAPI
	}
	s.imports.mu.Lock()
	report := rec.report
	s.imports.mu.Unlock()
	if report == nil && rec.FinishedAt != nil {
		if p, err := s.repo.OnboardingImportPayload(a.Org.ID, rec.ID); err == nil {
			report = p.Report
		}
	}
	if report == nil {
		return errf(http.StatusConflict, "not_validated", "the import has not finished validating")
	}
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="import-%s-errors.csv"`, rec.ID))
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(report)
	return nil
}

func (s *Server) handleOnboardingImportCommit(w http.ResponseWriter, r *http.Request, p params, a *authCtx) *apiError {
	if a.roleScopedOnly() {
		return errOutOfScope
	}
	rec, ok := s.importGet(a.Org.ID, p["id"])
	if !ok {
		return errNotFoundAPI
	}
	h := &s.imports
	var plan *OnboardingPlan
	var bad *apiError
	h.update(rec, func(x *onboardingImportRecord) {
		switch x.Status {
		case "ready":
			plan, x.plan, x.Status = x.plan, nil, "committing"
		case "done":
			bad = errf(http.StatusConflict, "already_committed", "this import was already committed")
		case "invalid":
			bad = errf(http.StatusConflict, "import_invalid", "the file has %d problem(s); correct it and upload it again", x.ErrorCount)
		default:
			bad = errf(http.StatusConflict, "not_ready", "the import is %s", x.Status)
		}
	})
	if bad != nil {
		return bad
	}
	if plan == nil && s.now().Sub(rec.CreatedAt) <= onboardingImportKeep {
		// held only in the repository after a restart
		if p, err := s.repo.OnboardingImportPayload(a.Org.ID, rec.ID); err == nil {
			plan = p.Plan
		}
	}
	if plan == nil {
		h.update(rec, func(x *onboardingImportRecord) {
			x.Status, x.Message = "expired", "the validated plan has expired; upload the file again"
		})
		s.importStore(rec, false)
		return errf(http.StatusConflict, "expired", "the validated plan has expired; upload the file again")
	}
	s.importStore(rec, false)
	now := s.now()
	if err := s.repo.ApplyOnboardingPlan(*plan); err != nil {
		h.update(rec, func(x *onboardingImportRecord) {
			x.Status, x.Message = "failed", "nothing was saved: "+onboardingCommitReason(err)
		})
		s.importStore(rec, false)
		if errors.Is(err, ErrConflict) || errors.Is(err, ErrDuplicateCode) {
			return errf(http.StatusConflict, "changed_meanwhile", "a name or code in the file was taken while the plan waited; nothing was saved, validate the file again")
		}
		return repoErr(err)
	}
	h.update(rec, func(x *onboardingImportRecord) { x.Status, x.Committed = "done", &now })
	s.importStore(rec, true) // the plan is spent: keep only the report
	writeJSON(w, http.StatusOK, h.snapshot(rec).OnboardingImportJob)
	return nil
}

func onboardingCommitReason(err error) string {
	switch {
	case errors.Is(err, ErrConflict):
		return "a location name was taken meanwhile"
	case errors.Is(err, ErrDuplicateCode):
		return "a code was taken meanwhile"
	}
	return "storage error"
}

// ---------- validation job ----------

func (s *Server) runOnboardingValidation(rec *onboardingImportRecord, a *authCtx) {
	h := &s.imports
	defer h.wg.Done()
	select {
	case h.sem <- struct{}{}:
		defer func() { <-h.sem }()
	case <-h.quit:
		h.update(rec, func(x *onboardingImportRecord) { x.Status, x.Message = "failed", "server stopped before validation" })
		s.importStore(rec, false)
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), onboardingImportTimeout)
	defer cancel()
	h.update(rec, func(x *onboardingImportRecord) { x.Status = "validating" })
	s.importStore(rec, false)
	plan, res, err := s.buildOnboardingPlan(ctx, a, rec)
	now := s.now()
	h.update(rec, func(x *onboardingImportRecord) {
		x.FinishedAt = &now
		x.data = nil
		if err != nil {
			x.Status, x.Message = "failed", err.Error()
			return
		}
		x.Rows, x.Processed, x.Counts = res.rows, res.rows, res.counts
		x.ErrorCount = len(res.errs)
		x.report = onboardingErrorCSV(res.errs)
		for i, e := range res.errs {
			if i >= onboardingImportErrorLines {
				break
			}
			x.Errors = append(x.Errors, e.String())
		}
		if len(res.errs) > 0 {
			x.Status, x.Message = "invalid", importErrorSummary(len(res.errs))
			return
		}
		x.plan, x.Status = plan, "ready"
		x.Message = fmt.Sprintf("Validated: %d location(s) (%d new, %d updated, %d unchanged), %d compan(y/ies) (%d new, %d updated). Commit to save.",
			res.counts["locations"], res.counts["locations_new"], res.counts["locations_updated"], res.counts["locations_unchanged"], res.counts["entities"], res.counts["entities_new"], res.counts["entities_updated"])
	})
	s.importStore(rec, err == nil)
}

// importStore saves the job (and, once validated, its plan and report).
// A storage failure is logged without the file's contents: the job still
// works from memory until the server restarts.
func (s *Server) importStore(rec *onboardingImportRecord, withPayload bool) {
	h := &s.imports
	h.mu.Lock()
	job := rec.OnboardingImportJob
	job.Counts, job.Errors = cloneCounts(rec.Counts), append([]string{}, rec.Errors...)
	payload := OnboardingImportPayload{Plan: rec.plan, Report: rec.report}
	h.mu.Unlock()
	if err := s.repo.PutOnboardingImport(job); err != nil {
		log.Printf("platform: store import job %s: %v", job.ID, err)
		return
	}
	if withPayload {
		if err := s.repo.PutOnboardingImportPayload(job.OrgID, job.ID, payload); err != nil {
			log.Printf("platform: store import plan %s: %v", job.ID, err)
		}
	}
}

// importGet finds a job in memory or, after a restart, in the repository.
func (s *Server) importGet(orgID, id string) (*onboardingImportRecord, bool) {
	h := &s.imports
	h.init()
	if rec, ok := h.get(orgID, id); ok {
		return rec, true
	}
	stored, err := s.repo.ListOnboardingImports(orgID)
	if err != nil {
		return nil, false
	}
	for _, j := range stored {
		if j.ID == id {
			rec := &onboardingImportRecord{OnboardingImportJob: s.importAfterRestart(j)}
			if rec.Status != j.Status {
				s.importStore(rec, false)
			}
			h.put(rec, s.now())
			return rec, true
		}
	}
	return nil, false
}

// importAfterRestart: a job found only in the repository was interrupted if
// it was still queued, validating or committing. A commit is one atomic
// write, so it either saved everything or nothing.
func (s *Server) importAfterRestart(j OnboardingImportJob) OnboardingImportJob {
	switch j.Status {
	case "queued", "validating":
		j.Status, j.Message = "failed", "the server restarted while checking this file; upload it again (nothing was saved)"
	case "committing":
		j.Status, j.Message = "failed", "the server restarted while saving; check the locations list, then upload the file again if needed (rows upsert by code)"
	case "ready":
		if s.now().Sub(j.CreatedAt) > onboardingImportKeep {
			j.Status, j.Message = "expired", "the validated plan has expired; upload the file again"
		}
	}
	return j
}

// onboardingRowError is one problem in the workbook.
type onboardingRowError struct {
	Sheet, Column, Message string
	Row                    int
	Code                   string // machine code; "" reads as invalid_value
}

// String is "{sheet} row {n}, {column}: {message}" (team gaps item 2).
func (e onboardingRowError) String() string {
	if e.Row > 0 && e.Column != "" {
		return fmt.Sprintf("%s row %d, %s: %s", e.Sheet, e.Row, e.Column, e.Message)
	}
	if e.Row > 0 {
		return fmt.Sprintf("%s row %d: %s", e.Sheet, e.Row, e.Message)
	}
	return e.Sheet + ": " + e.Message
}

type onboardingResult struct {
	rows   int
	counts map[string]int
	errs   []onboardingRowError
}

func onboardingErrorCSV(errs []onboardingRowError) []byte {
	var b bytes.Buffer
	cw := csv.NewWriter(&b)
	_ = cw.Write([]string{"sheet", "row", "column", "message", "code"})
	for _, e := range errs {
		row := ""
		if e.Row > 0 {
			row = strconv.Itoa(e.Row)
		}
		_ = cw.Write([]string{e.Sheet, row, e.Column, csvNeutralise(e.Message), e.fields()["code"].(string)})
	}
	cw.Flush()
	return b.Bytes()
}

// csvNeutralise stops a cell from being read as a formula by a spreadsheet.
func csvNeutralise(v string) string {
	if v != "" && strings.ContainsRune("=+-@\t\r", rune(v[0])) {
		return "'" + v
	}
	return v
}

// onboardingSheet is one parsed sheet with a header index.
type onboardingSheet struct {
	name string
	col  map[string]int
	rows [][]xcell
}

func onboardingSheetOf(book *xlsxBook, name string) (onboardingSheet, bool) {
	for _, n := range book.Order {
		if strings.EqualFold(n, name) {
			sh := onboardingSheet{name: n, col: map[string]int{}, rows: book.Sheets[n]}
			if len(sh.rows) > 0 {
				for i, c := range sh.rows[0] {
					sh.col[strings.ToLower(strings.TrimSuffix(strings.TrimSpace(c.V), "*"))] = i
				}
			}
			return sh, true
		}
	}
	return onboardingSheet{}, false
}

func (sh onboardingSheet) has(col string) bool { _, ok := sh.col[strings.ToLower(col)]; return ok }

// get reads a cell by column name; dates stored as serials become YYYY-MM-DD.
func (sh onboardingSheet) get(r []xcell, name string) string {
	i, ok := sh.col[strings.ToLower(name)]
	if !ok || i >= len(r) {
		return ""
	}
	v := strings.TrimSpace(r[i].V)
	if r[i].Numeric && (strings.Contains(strings.ToLower(name), "date") || strings.HasSuffix(name, "Start") || strings.HasSuffix(name, "End") || strings.HasSuffix(name, "Valid To")) {
		if d, ok := excelSerialDate(v); ok {
			return d
		}
	}
	return v
}

func (sh onboardingSheet) requireCols(cols []string, errs *[]onboardingRowError) {
	for _, c := range cols {
		c = strings.TrimSuffix(c, "*")
		if !sh.has(c) {
			*errs = append(*errs, onboardingRowError{Sheet: sh.name, Column: c, Message: "Missing required column: " + c + "."})
		}
	}
}

func onboardingSplit(v string) []string {
	return strings.FieldsFunc(v, func(r rune) bool { return r == ';' || r == ',' || r == '|' })
}

func (sh onboardingSheet) blank(r []xcell, cols ...string) bool {
	for _, c := range cols {
		if sh.get(r, c) != "" {
			return false
		}
	}
	return true
}

// onboardingBuilder accumulates the plan while validating sheet by sheet.
type onboardingBuilder struct {
	s         *Server
	a         *authCtx
	now       time.Time
	entities  []Entity           // existing, for lookups
	entByCode map[string]*Entity // upper code -> planned or existing entity (planned ones are copies in plan)
	defEntity Entity
	ests      map[string]Establishment // entity id|upper code
	locByCode map[string]workforce.Location
	uncoded   map[string]workforce.Location // entity + lower-case name: stored locations with no code
	profByID  map[string]LocationProfile
	locNames  map[string]string // entity id + NUL + lower name -> location id (names are unique per client)
	plan      OnboardingPlan
	rowOf     map[string]int // upper location code -> planned index
	rowNo     map[int]int    // planned index -> sheet row
	errs      []onboardingRowError
	counts    map[string]int
}

func (b *onboardingBuilder) fail(sheet string, row int, col, msg string) {
	b.errs = append(b.errs, onboardingRowError{Sheet: sheet, Row: row, Column: col, Message: msg})
}

func (b *onboardingBuilder) failCode(sheet string, row int, col, msg, code string) {
	b.errs = append(b.errs, onboardingRowError{Sheet: sheet, Row: row, Column: col, Message: msg, Code: code})
}

// buildOnboardingPlan validates the workbook and returns the plan.
func (s *Server) buildOnboardingPlan(ctx context.Context, a *authCtx, rec *onboardingImportRecord) (*OnboardingPlan, onboardingResult, error) {
	book, err := readXLSX(rec.data)
	if err != nil {
		return nil, onboardingResult{errs: []onboardingRowError{{Sheet: "workbook", Message: err.Error()}}, counts: map[string]int{}}, nil
	}
	b, err := s.newOnboardingBuilder(a)
	if err != nil {
		return nil, onboardingResult{}, fmt.Errorf("load organisation for import: %w", err)
	}
	if onboardingWorkbookBlank(book) {
		b.fail("workbook", 0, "", onboardingBlankWorkbookMsg)
		return nil, b.result(0), nil
	}
	locSheet, ok := onboardingSheetOf(book, "Locations")
	if !ok {
		b.fail("workbook", 0, "", "the workbook needs a Locations sheet")
		return nil, b.result(0), nil
	}
	if ent, ok := onboardingSheetOf(book, "Entities"); ok {
		b.importEntities(ent)
	}
	rows := b.importLocations(ctx, locSheet, rec)
	if c, ok := onboardingSheetOf(book, "Contractors"); ok {
		b.importContractors(c)
	}
	if r, ok := onboardingSheetOf(book, "Registrations"); ok {
		b.importRegistrations(r)
	}
	b.finishLocations()
	if len(b.errs) > 0 {
		return nil, b.result(rows), nil
	}
	b.plan.OrgID = a.Org.ID
	return &b.plan, b.result(rows), nil
}

// onboardingBlankWorkbookMsg is the validation error for a workbook whose
// sheets hold a header (or nothing) but no data row.
const onboardingBlankWorkbookMsg = "the workbook has no data rows: every sheet is empty or has only its header row. Fill in at least one row on the Entities or Locations sheet (see the README sheet), then upload again."

// onboardingWorkbookBlank reports whether no data row (a row after the
// header with at least one non-blank cell) exists on any of the import
// sheets. Such a file used to validate as "ready" and commit nothing.
func onboardingWorkbookBlank(book *xlsxBook) bool {
	for _, name := range []string{"Entities", "Locations", "Contractors", "Registrations"} {
		sh, ok := onboardingSheetOf(book, name)
		if !ok || len(sh.rows) < 2 {
			continue
		}
		for _, rw := range sh.rows[1:] {
			for _, c := range rw {
				if strings.TrimSpace(c.V) != "" {
					return false
				}
			}
		}
	}
	return true
}

func (b *onboardingBuilder) result(rows int) onboardingResult {
	sort.SliceStable(b.errs, func(i, j int) bool {
		if b.errs[i].Sheet != b.errs[j].Sheet {
			return b.errs[i].Sheet < b.errs[j].Sheet
		}
		return b.errs[i].Row < b.errs[j].Row
	})
	return onboardingResult{rows: rows, counts: b.counts, errs: b.errs}
}

func (s *Server) newOnboardingBuilder(a *authCtx) (*onboardingBuilder, error) {
	all, locs, err := s.orgEntities(a.Org.ID)
	if err != nil {
		return nil, err
	}
	profs, err := s.repo.LocationProfiles(a.Org.ID)
	if err != nil {
		return nil, err
	}
	ests, err := s.repo.ListEstablishments(a.Org.ID)
	if err != nil {
		return nil, err
	}
	b := &onboardingBuilder{s: s, a: a, now: s.now(), entities: all, entByCode: map[string]*Entity{}, ests: map[string]Establishment{},
		locByCode: map[string]workforce.Location{}, uncoded: map[string]workforce.Location{}, profByID: profs, locNames: map[string]string{}, rowOf: map[string]int{}, rowNo: map[int]int{}, counts: map[string]int{}}
	for i := range all {
		e := all[i]
		if e.IsDefault {
			b.defEntity = e
		}
		if e.Code != "" {
			b.entByCode[strings.ToUpper(e.Code)] = &all[i]
		}
	}
	for _, e := range ests {
		b.ests[e.EntityID+"|"+strings.ToUpper(e.Code)] = e
	}
	for _, l := range locs {
		b.locNames[l.EntityID+"\x00"+strings.ToLower(l.Name)] = l.ID
		if c := profs[l.ID].Code; c != "" {
			b.locByCode[strings.ToUpper(c)] = l
		} else {
			b.uncoded[l.EntityID+"\x00"+strings.ToLower(strings.Join(strings.Fields(l.Name), " "))] = l
		}
	}
	return b, nil
}

// ---------- Entities sheet ----------

func (b *onboardingBuilder) importEntities(sh onboardingSheet) {
	before := len(b.errs)
	sh.requireCols([]string{"Company Code", "Legal Name"}, &b.errs)
	if len(b.errs) > before {
		return
	}
	type pending struct {
		row    int
		parent string
	}
	parents := map[string]pending{}
	seen := map[string]int{}
	for i, rw := range sh.rows[1:] {
		n := i + 2
		if sh.blank(rw, "Company Code", "Legal Name") {
			continue
		}
		code := strings.ToUpper(sh.get(rw, "Company Code"))
		if prev, dup := seen[code]; dup {
			b.fail(sh.name, n, "Company Code", fmt.Sprintf("Company code %s is also on row %d.", code, prev))
			continue
		}
		seen[code] = n
		in := entityInput{Code: code, Name: sh.get(rw, "Legal Name"), CommonName: sh.get(rw, "Common Name"), PAN: sh.get(rw, "PAN"), GSTIN: sh.get(rw, "GSTIN"), CIN: sh.get(rw, "CIN"),
			LegalForm: strings.ToLower(sh.get(rw, "Legal Form")), Address: sh.get(rw, "Registered Address"), State: sh.get(rw, "State"), Industry: sh.get(rw, "Industry")}
		base := Entity{}
		if cur, ok := b.entByCode[code]; ok {
			base = *cur
			in.PANMasked = base.PANMasked // a blank PAN column keeps the stored PAN
		}
		e, errs := b.s.normaliseEntity(b.a, in, base)
		if c := strings.ToUpper(sh.get(rw, "Country")); c != "" && c != "IN" {
			errs = append(errs, "country must be IN")
		}
		e.CountryCode = "IN"
		for _, m := range errs {
			b.fail(sh.name, n, "", m)
		}
		if len(errs) > 0 {
			continue
		}
		if p := strings.ToUpper(sh.get(rw, "Parent Company Code")); p != "" {
			parents[code] = pending{n, p}
		}
		b.planEntity(e, base, n)
	}
	for code, p := range parents {
		parent, ok := b.entByCode[p.parent]
		if !ok || parent.ID == b.entByCode[code].ID {
			b.fail(sh.name, p.row, "Parent Company Code", "Parent company "+p.parent+" is not in the file or the organisation.")
			continue
		}
		b.entByCode[code].ParentEntityID = parent.ID
		b.syncPlannedEntity(code)
	}
}

// planEntity adds a new or updated entity to the plan with its history entry.
func (b *onboardingBuilder) planEntity(e, base Entity, row int) {
	changes := diffEntity(base, e)
	if base.ID != "" && len(changes) == 0 {
		b.counts["entities"]++
		return
	}
	if base.ID == "" {
		e.ID, e.OrgID, e.Version, e.CreatedAt = newID("ent_"), b.a.Org.ID, 1, b.now
		b.counts["entities_new"]++
	} else {
		e.Version = base.Version + 1
		b.counts["entities_updated"]++
	}
	b.counts["entities"]++
	e.UpdatedAt = b.now
	action := "updated"
	if base.ID == "" {
		action = "created"
	}
	b.plan.Entities = append(b.plan.Entities, e)
	b.plan.EntityChanges = append(b.plan.EntityChanges, EntityChange{ID: newID("ech_"), OrgID: b.a.Org.ID, EntityID: e.ID, Version: e.Version, Action: action,
		Changes: changes, Note: fmt.Sprintf("Workbook import, Entities row %d", row), ActorID: b.a.User.ID, ActorName: b.a.User.Name, At: b.now})
	b.entByCode[strings.ToUpper(e.Code)] = &b.plan.Entities[len(b.plan.Entities)-1]
}

func (b *onboardingBuilder) syncPlannedEntity(code string) {
	e := b.entByCode[code]
	for i := range b.plan.Entities {
		if b.plan.Entities[i].ID == e.ID {
			b.plan.Entities[i] = *e
			return
		}
	}
	// an existing entity changed only by the parent column
	cur := *e
	cur.Version++
	cur.UpdatedAt = b.now
	b.plan.Entities = append(b.plan.Entities, cur)
	b.plan.EntityChanges = append(b.plan.EntityChanges, EntityChange{ID: newID("ech_"), OrgID: b.a.Org.ID, EntityID: cur.ID, Version: cur.Version, Action: "updated",
		Changes: []FieldChange{{Field: "parent_entity_id", To: cur.ParentEntityID}}, Note: "Workbook import", ActorID: b.a.User.ID, ActorName: b.a.User.Name, At: b.now})
	b.counts["entities_updated"]++
}

// ---------- Locations sheet ----------

func (b *onboardingBuilder) importLocations(ctx context.Context, sh onboardingSheet, rec *onboardingImportRecord) int {
	sh.requireCols([]string{"Location Code", "Location Name", "Address", "Pincode"}, &b.errs)
	if !sh.has("Establishment Types") && !sh.has("Establishment Type") {
		b.fail(sh.name, 0, "Establishment Types", "Missing required column: Establishment Types.")
	}
	if len(b.errs) > 0 {
		return 0
	}
	rows := 0
	seen := map[string]int{}
	for i, rw := range sh.rows[1:] {
		n := i + 2
		if sh.blank(rw, "Location Code", "Location Name") {
			continue
		}
		rows++
		if rows > onboardingImportMaxRows {
			b.fail(sh.name, n, "", fmt.Sprintf("more than %d location rows; split the file", onboardingImportMaxRows))
			break
		}
		if rows%500 == 0 {
			if ctx.Err() != nil {
				b.fail(sh.name, n, "", "validation timed out")
				break
			}
			b.s.imports.update(rec, func(x *onboardingImportRecord) { x.Rows, x.Processed = rows, rows })
		}
		code := strings.ToUpper(sh.get(rw, "Location Code"))
		if prev, dup := seen[code]; dup {
			b.failCode(sh.name, n, "Location Code", duplicateLocationCodeMsg(code, prev), "duplicate_code")
			continue
		}
		seen[code] = n
		b.importLocationRow(sh, rw, n, code)
	}
	return rows
}

func (b *onboardingBuilder) locationInput(sh onboardingSheet, rw []xcell, code string) locationProfileInput {
	in := locationProfileInput{Code: code, Name: sh.get(rw, "Location Name"), Address: sh.get(rw, "Address"), PIN: sh.get(rw, "Pincode"), State: sh.get(rw, "State"),
		City: sh.get(rw, "City"), District: sh.get(rw, "District"), MWZone: sh.get(rw, "MW Zone"), CountryCode: sh.get(rw, "Country"),
		EstablishmentTypes: onboardingSplit(strings.ToLower(sh.get(rw, "Establishment Types"))), AppropriateGovernment: sh.get(rw, "Appropriate Government"),
		ActivityType: strings.ToLower(sh.get(rw, "Activity Type")), Establishment: strings.ToLower(sh.get(rw, "Establishment Type")),
		IndustryTags: onboardingSplit(strings.ToLower(sh.get(rw, "Industry Tags"))), ScenarioTags: onboardingSplit(sh.get(rw, "Scenario tags")),
		HeadcountBand: sh.get(rw, "Headcount band"), StartDate: sh.get(rw, "Start Date"), PrincipalEmployer: sh.get(rw, "Principal Employer")}
	if in.City == "" {
		in.City = in.District
	}
	if v := sh.get(rw, "ISMW Licence"); v != "" || sh.get(rw, "ISMW Home States") != "" {
		in.ISMW = &ISMWDetails{LicenceNo: v, HomeStates: onboardingSplit(sh.get(rw, "ISMW Home States"))}
	}
	if v := sh.get(rw, "BOCW Project"); v != "" || sh.get(rw, "BOCW Estimated Cost") != "" || sh.get(rw, "BOCW Cess Registration") != "" {
		in.BOCW = &BOCWProject{Name: v, EstimatedCost: sh.get(rw, "BOCW Estimated Cost"), StartDate: sh.get(rw, "BOCW Start"), EndDate: sh.get(rw, "BOCW End"), CessRegistration: sh.get(rw, "BOCW Cess Registration")}
	}
	return in
}

func (b *onboardingBuilder) importLocationRow(sh onboardingSheet, rw []xcell, n int, code string) {
	in := b.locationInput(sh, rw, code)
	if in.PIN == "" || !pinRe.MatchString(in.PIN) {
		b.failCode(sh.name, n, "Pincode", invalidPincodeMsg(in.PIN), "invalid_pincode")
		return
	}
	if in.State == "" && len(locationStatesForPIN(in.PIN)) != 1 {
		b.failCode(sh.name, n, "State", "state is needed: pincode "+in.PIN+" does not identify one state", "state_needed")
		return
	}
	ent, ok := b.entityForRow(sh, rw, n)
	if !ok {
		return
	}
	l, pr := b.existingLocation(code)
	if l.ID != "" && l.EntityID != "" && l.EntityID != ent.ID {
		b.failCode(sh.name, n, "Location Code", codeOfOtherClientMsg(code, b.entityName(l.EntityID)), "code_other_client")
		return
	}
	if l.ID == "" {
		// A location added on screen keeps no code when its profile was
		// refused (e.g. a bad code); a row with the same name in the same
		// company gives it this code instead of failing on the name.
		if u, ok := b.uncoded[ent.ID+"\x00"+strings.ToLower(strings.Join(strings.Fields(in.Name), " "))]; ok {
			l, pr = u, b.profByID[u.ID]
			pr.Code = code
		}
	}
	creating := l.ID == ""
	rowErrs := locationApplyProfile(&l, &pr, in, creating)
	nl, lerrs := normaliseLocation(l)
	rowErrs = append(rowErrs, lerrs...)
	if id, taken := b.locNames[ent.ID+"\x00"+strings.ToLower(nl.Name)]; taken && id != l.ID {
		rowErrs = append(rowErrs, "a location named "+quote(nl.Name)+" already exists with another code")
	}
	for _, m := range rowErrorsOnce(rowErrs) {
		b.fail(sh.name, n, locationErrColumn(m), m)
	}
	if len(rowErrs) > 0 {
		return
	}
	if creating {
		nl.ID, nl.OrgID = newID("loc_"), b.a.Org.ID
		pr.Jurisdiction = Jurisdiction{Status: "unmapped"}
		b.counts["locations_new"]++
	} else {
		nl.ID, nl.OrgID = l.ID, l.OrgID
		b.counts["locations_updated"]++
	}
	b.counts["locations"]++
	nl.EntityID = ent.ID
	pr.OrgID, pr.LocationID, pr.UpdatedAt = b.a.Org.ID, nl.ID, b.now
	if estCode := strings.ToUpper(sh.get(rw, "Establishment Code")); estCode != "" {
		pr.EstablishmentID = b.establishmentFor(ent, estCode)
	}
	b.locNames[nl.EntityID+"\x00"+strings.ToLower(nl.Name)] = nl.ID
	b.rowOf[code] = len(b.plan.Locations)
	b.rowNo[len(b.plan.Locations)] = n
	b.plan.Locations = append(b.plan.Locations, nl)
	b.plan.Profiles = append(b.plan.Profiles, pr)
}

// entityName is the display name of a stored or planned entity.
func (b *onboardingBuilder) entityName(id string) string {
	for _, e := range b.entities {
		if e.ID == id {
			return e.Name
		}
	}
	return "another client"
}

// existingLocation returns the stored location and profile for a code, or
// empty values for a new one.
func (b *onboardingBuilder) existingLocation(code string) (workforce.Location, LocationProfile) {
	l, ok := b.locByCode[code]
	if !ok {
		return workforce.Location{}, LocationProfile{}
	}
	pr := b.profByID[l.ID]
	pr.Code = code
	return l, pr
}

// entityForRow resolves the Company Code column (blank: the organisation's
// own entity) against the file and the organisation.
func (b *onboardingBuilder) entityForRow(sh onboardingSheet, rw []xcell, n int) (Entity, bool) {
	code := strings.ToUpper(sh.get(rw, "Company Code"))
	if code == "" {
		if b.a.activeEntity != nil {
			return *b.a.activeEntity, true
		}
		return b.defEntity, true
	}
	e, ok := b.entByCode[code]
	if !ok {
		b.fail(sh.name, n, "Company Code", "Company "+code+" is not in the Entities sheet or the organisation.")
		return Entity{}, false
	}
	return *e, true
}

// establishmentFor returns the establishment id for an entity and code,
// planning a new establishment when the code is unknown.
func (b *onboardingBuilder) establishmentFor(ent Entity, code string) string {
	key := ent.ID + "|" + code
	if e, ok := b.ests[key]; ok {
		return e.ID
	}
	e := Establishment{ID: newID("est_"), OrgID: b.a.Org.ID, EntityID: ent.ID, Code: code, Name: code, CreatedAt: b.now}
	b.ests[key] = e
	b.plan.Establishments = append(b.plan.Establishments, e)
	b.counts["establishments_new"]++
	return e.ID
}

// ---------- Contractors and Registrations sheets ----------

func (b *onboardingBuilder) plannedIndex(sh onboardingSheet, rw []xcell, n int) (int, bool) {
	code := strings.ToUpper(sh.get(rw, "Location Code"))
	i, ok := b.rowOf[code]
	if !ok {
		if _, exists := b.locByCode[code]; exists {
			b.fail(sh.name, n, "Location Code", "Location "+code+" must also be on the Locations sheet to change its details.")
		} else {
			b.fail(sh.name, n, "Location Code", "Unknown location code "+code+".")
		}
		return 0, false
	}
	return i, true
}

func (b *onboardingBuilder) importContractors(sh onboardingSheet) {
	before := len(b.errs)
	sh.requireCols([]string{"Location Code", "Contractor Name"}, &b.errs)
	if len(b.errs) > before {
		return
	}
	// contractors listed in the file replace the location's list
	reset := map[int]bool{}
	for i, rw := range sh.rows[1:] {
		n := i + 2
		if sh.blank(rw, "Location Code", "Contractor Name") {
			continue
		}
		idx, ok := b.plannedIndex(sh, rw, n)
		if !ok {
			continue
		}
		if !reset[idx] {
			b.plan.Profiles[idx].Contractors = nil
			reset[idx] = true
		}
		max := 0
		if v := sh.get(rw, "Max Workers"); v != "" {
			x, err := strconv.Atoi(v)
			if err != nil || x < 0 {
				b.fail(sh.name, n, "Max Workers", "Max Workers must be a whole number.")
				continue
			}
			max = x
		}
		c := LocationContractor{Name: sh.get(rw, "Contractor Name"), Address: sh.get(rw, "Address"), LicenceNo: sh.get(rw, "Licence No"),
			LicenceValidTo: sh.get(rw, "Licence Valid To"), NatureOfWork: sh.get(rw, "Nature of Work"), MaxWorkers: max}
		pr := &b.plan.Profiles[idx]
		l := &b.plan.Locations[idx]
		in := locationProfileInput{Contractors: append(pr.Contractors, c), PrincipalEmployer: l.PrincipalEmployer}
		if !contains(l.EstablishmentTypes, "contractor_site") {
			l.EstablishmentTypes = append(l.EstablishmentTypes, "contractor_site")
		}
		for _, m := range locationApplyContractors(l, pr, in) {
			b.fail(sh.name, n, "", m)
		}
		b.counts["contractors"]++
	}
}

func (b *onboardingBuilder) importRegistrations(sh onboardingSheet) {
	before := len(b.errs)
	sh.requireCols([]string{"Location Code", "Registration Key", "Number"}, &b.errs)
	if len(b.errs) > before {
		return
	}
	for i, rw := range sh.rows[1:] {
		n := i + 2
		if sh.blank(rw, "Location Code", "Registration Key", "Number") {
			continue
		}
		idx, ok := b.plannedIndex(sh, rw, n)
		if !ok {
			continue
		}
		key := strings.ToLower(sh.get(rw, "Registration Key"))
		if !contains(registrationKeys, key) {
			b.fail(sh.name, n, "Registration Key", "unknown registration key "+quote(key)+"; allowed: "+strings.Join(registrationKeys, ", "))
			continue
		}
		num, ok := cleanText(sh.get(rw, "Number"), 80)
		if !ok || num == "" {
			b.fail(sh.name, n, "Number", "registration number must be plain text (max 80 characters)")
			continue
		}
		l := &b.plan.Locations[idx]
		if l.Registrations == nil {
			l.Registrations = map[string]string{}
		}
		l.Registrations[key] = num
		pr := &b.plan.Profiles[idx]
		if v := sh.get(rw, "Valid To"); v != "" {
			if !validDate(v) {
				b.fail(sh.name, n, "Valid To", "Valid To must be a date YYYY-MM-DD")
				continue
			}
			if pr.RegValidTo == nil {
				pr.RegValidTo = map[string]string{}
			}
			pr.RegValidTo[key] = v
		}
		b.counts["registrations"]++
	}
}

// finishLocations applies the checks that need the whole file, then drops
// rows identical to the stored location, so re-uploading a file reports
// them as unchanged and writes nothing for them (PG-20).
func (b *onboardingBuilder) finishLocations() {
	for i := range b.plan.Locations {
		l := &b.plan.Locations[i]
		if contains(l.EstablishmentTypes, "contractor_site") && l.PrincipalEmployer == "" && len(b.plan.Profiles[i].Contractors) == 0 {
			// a contractor site without either party is a modelling gap, flagged on the row
			b.fail("Locations", b.rowNo[i], "Principal Employer", "a contractor_site needs the principal employer or at least one contractor (Contractors sheet)")
		}
	}
	b.counts["locations_unchanged"] = 0
	keepL, keepP := b.plan.Locations[:0], b.plan.Profiles[:0]
	for i, l := range b.plan.Locations {
		code := strings.ToUpper(b.plan.Profiles[i].Code)
		if cur, ok := b.locByCode[code]; ok && cur.ID == l.ID && locationUnchanged(cur, b.profByID[cur.ID], l, b.plan.Profiles[i]) {
			b.counts["locations_updated"]--
			b.counts["locations_unchanged"]++
			continue
		}
		keepL, keepP = append(keepL, l), append(keepP, b.plan.Profiles[i])
	}
	b.plan.Locations, b.plan.Profiles = keepL, keepP
}

// importPrune keeps the newest onboardingImportMaxHeld stored jobs of an org.
func (s *Server) importPrune(orgID string) {
	stored, err := s.repo.ListOnboardingImports(orgID) // newest first
	if err != nil || len(stored) <= onboardingImportMaxHeld {
		return
	}
	for _, j := range stored[onboardingImportMaxHeld:] {
		if j.Status != "validating" && j.Status != "committing" {
			_ = s.repo.DeleteOnboardingImport(orgID, j.ID)
		}
	}
}
