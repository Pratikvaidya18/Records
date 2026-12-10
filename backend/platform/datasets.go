package platform

import (
	"bytes"
	"errors"
	"io"
	"net/http"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"interim-registers/workforce"
)

const maxUploadBytes = 10 << 20

type datasetSummary struct {
	ID            string    `json:"id"`
	Name          string    `json:"name"`
	Origin        string    `json:"origin"`
	Periods       []string  `json:"periods"`
	EmployeeCount int       `json:"employee_count"`
	MonthCount    int       `json:"month_record_count"`
	LocationIDs   []string  `json:"location_ids"`
	SourceHash    string    `json:"source_hash,omitempty"`
	CreatedAt     time.Time `json:"created_at"`
	Synthetic     bool      `json:"synthetic"`
	Notes         []string  `json:"notes,omitempty"`
	ParentID      string    `json:"parent_id,omitempty"`  // phase 2 B: dataset versions
	Provenance    string    `json:"provenance,omitempty"` // phase 2 B: dataset versions

	// Warnings are advisory lines on an accepted upload (conditional
	// columns left blank, upload_conditional.go); never a refusal.
	Warnings []uploadWarning `json:"warnings,omitempty"`
}

func summarise(ds workforce.Dataset) datasetSummary {
	seen := map[string]bool{}
	var locs []string
	for _, e := range ds.Employees {
		if e.LocationID != "" && !seen[e.LocationID] {
			seen[e.LocationID] = true
			locs = append(locs, e.LocationID)
		}
	}
	for _, m := range ds.Months {
		if !seen[m.LocationID] {
			seen[m.LocationID] = true
			locs = append(locs, m.LocationID)
		}
	}
	sum := datasetSummary{ID: ds.ID, Name: ds.Name, Origin: ds.Origin, Periods: ds.Periods, EmployeeCount: len(ds.Employees),
		MonthCount: len(ds.Months), LocationIDs: locs, SourceHash: ds.SourceHash, CreatedAt: ds.CreatedAt, Synthetic: ds.Origin == "sample",
		ParentID: ds.ParentID, Provenance: ds.Provenance}
	if x, ok := uploadExtras.Load(ds.ID); ok && ds.ID != "" {
		ex := x.(datasetSummary)
		sum.Notes, sum.Warnings = append(sum.Notes, ex.Notes...), ex.Warnings
	}
	return sum
}

// uploadExtras holds, while an upload request answers, the notes and
// warnings of that upload keyed by the new dataset id.
var uploadExtras sync.Map

func (s *Server) handleListDatasets(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	// Team gaps item 6: like GET /locations, an unassigned client is refused
	// with the rule, and a client id that does not exist is not found,
	// instead of 200 with an empty list.
	if a.notAssigned != "" {
		return errNotAssigned(a.notAssigned)
	}
	if a.unknownClient {
		return errNotFoundAPI
	}
	list, err := s.repo.ListDatasets(a.Org.ID)
	if err != nil {
		return repoErr(err)
	}
	out := []datasetSummary{}
	for _, d := range list {
		if a.scoped() {
			if d = s.scopedDataset(a, d); len(d.Months) == 0 && len(d.Employees) == 0 {
				continue
			}
		}
		out = append(out, summarise(d))
	}
	writeJSON(w, http.StatusOK, map[string]any{"datasets": out})
	return nil
}

func (s *Server) handleGetDataset(w http.ResponseWriter, r *http.Request, p params, a *authCtx) *apiError {
	d, err := s.repo.Dataset(a.Org.ID, p["id"])
	if err != nil {
		return repoErr(err)
	}
	if a.scoped() {
		if d = s.scopedDataset(a, d); len(d.Months) == 0 && len(d.Employees) == 0 {
			return errNotFoundAPI
		}
	}
	writeJSON(w, http.StatusOK, d)
	return nil
}

func (s *Server) handleSampleDataset(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	var req struct {
		Template string `json:"template"`
	}
	if r.ContentLength != 0 {
		if e := decodeJSON(r, &req); e != nil {
			return e
		}
	}
	if req.Template == "" {
		req.Template = "demo"
	}
	if req.Template != "demo" {
		return errf(http.StatusUnprocessableEntity, "unknown_template", "unknown sample template %q (available: demo)", req.Template)
	}
	if a.roleScopedOnly() {
		return errOutOfScope // the demo company spans every demo location
	}
	locIDs, err := s.ensureLocations(a.Org.ID, s.inContextEntity(a, demoLocations)) // phase 2 A: in the active entity
	if err != nil {
		if errors.Is(err, ErrConflict) {
			return errf(http.StatusConflict, "location_in_other_entity", "the demo locations already belong to another company or client in this organisation")
		}
		return repoErr(err)
	}
	// synthetic notice data for the demo locations (notices_demo.go)
	if err := s.seedDemoNotices(a.Org.ID, locIDs); err != nil {
		return repoErr(err)
	}
	if err := s.seedDemoMasters(a.Org.ID); err != nil { // synthetic validation masters (rules_catalogue.go)
		return repoErr(err)
	}
	b := buildDemoDataset(locIDs)
	ds := b.ds
	ds.ID, ds.OrgID, ds.CreatedAt = newID("ds_"), a.Org.ID, s.now()
	if err := s.repo.PutDataset(ds); err != nil {
		return repoErr(err)
	}
	sum := summarise(ds)
	sum.Notes = b.notes
	writeJSON(w, http.StatusCreated, map[string]any{
		"id": sum.ID, "name": sum.Name, "origin": sum.Origin, "periods": sum.Periods, "employee_count": sum.EmployeeCount,
		"month_record_count": sum.MonthCount, "location_ids": sum.LocationIDs, "source_hash": sum.SourceHash, "created_at": sum.CreatedAt,
		"synthetic": true, "notes": sum.Notes, "minimum_wage_table": DemoMinimumWage,
	})
	return nil
}

func (s *Server) handleInputTemplate(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	if handled, e := s.tplTailoredFromQuery(w, r, a); handled { // workstream T: ?scope=… returns the tailored template
		return e
	}
	b, err := inputTemplateXLSX()
	if err != nil {
		return errf(http.StatusInternalServerError, "internal", "could not build template").withCause(err)
	}
	w.Header().Set("Content-Type", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet")
	w.Header().Set("Content-Disposition", `attachment; filename="records-input-template.xlsx"`)
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(b)
	return nil
}

func (s *Server) handleUploadDataset(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	r.Body = http.MaxBytesReader(w, r.Body, maxUploadBytes+64<<10)
	if err := r.ParseMultipartForm(maxUploadBytes); err != nil {
		var tooBig *http.MaxBytesError
		if errors.As(err, &tooBig) {
			return errf(http.StatusRequestEntityTooLarge, "too_large", "file exceeds %d bytes (10 MB)", maxUploadBytes)
		}
		return errf(http.StatusBadRequest, "invalid_upload", "expected multipart/form-data with a 'file' field of at most %d bytes", maxUploadBytes)
	}
	if r.MultipartForm != nil {
		defer r.MultipartForm.RemoveAll()
	}
	// The uploader confirms the privacy notice for the employee data in the
	// file (privacy_notice.go); nothing is read before that.
	version := r.FormValue("notice_version")
	if e := requirePrivacyConsent(r.FormValue("consent") == "true", version); e != nil {
		return e
	}
	if err := s.recordConsent(a.User.ID, consentPurposeUpload, version); err != nil {
		return repoErr(err)
	}
	f, fh, err := r.FormFile("file")
	if err != nil {
		return errf(http.StatusBadRequest, "invalid_upload", "missing 'file' field")
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, maxUploadBytes+1))
	if err != nil || len(data) > maxUploadBytes {
		return errf(http.StatusRequestEntityTooLarge, "too_large", "file exceeds %d bytes", maxUploadBytes)
	}
	if len(data) == 0 {
		return errf(http.StatusBadRequest, "invalid_upload", "file is empty")
	}
	sha := sha256Hex(data)
	ext := strings.ToLower(filepath.Ext(fh.Filename))
	raw := map[string]rawSheet{}
	csvMonthly := false
	switch {
	case bytes.HasPrefix(data, []byte("PK\x03\x04")):
		if ext == ".xlsm" || ext == ".xltm" {
			return uploadFail([]uploadError{{Sheet: "", Message: errMacro.Error()}})
		}
		// Only the input sheets are parsed; others are listed so parseUpload
		// can report them, but their contents are never expanded.
		book, err := readXLSXSheets(data, func(n string) bool { _, ok := sheetByName(n); return ok || isNoticeSheet(n) })
		if err != nil {
			return uploadFail([]uploadError{{Message: err.Error()}})
		}
		for _, n := range book.Order {
			raw[n] = rawSheet{name: n, rows: book.Sheets[n]}
		}
	case ext == ".csv" || ext == ".txt":
		rs, err := csvToRaw(data)
		if err != nil {
			return uploadFail([]uploadError{{Sheet: "Monthly", Message: err.Error()}})
		}
		raw["Monthly"] = rs
		csvMonthly = true
	default:
		return errf(http.StatusUnsupportedMediaType, "unsupported_file", "upload the Records input template (.xlsx) or a Monthly-only .csv")
	}
	existing, err := s.repo.ListLocations(a.Org.ID)
	if err != nil {
		return repoErr(err)
	}
	noticeRaw := takeNoticeSheets(raw) // optional Notices sheet set (notices_upload.go)
	inScope, outside := splitByScope(a, existing)
	pu, errs := parseUploadScoped(raw, s.withLocationAliases(a.Org.ID, inScope), outside, s.contextEntityID(a), "upload:sha256="+sha, csvMonthly) // phase 2 A: codes and aliases (onboarding.go)
	if len(errs) > 0 {
		s.noteUnresolvedLocations(a.Org.ID, errs) // phase 2 A: for the location resolver
		return uploadFail(errs)
	}
	var nu *noticeUpload
	if len(noticeRaw) > 0 {
		if !a.can("location.manage") {
			return errForbidden("location.manage")
		}
		newNames := map[string]bool{}
		for _, l := range pu.newLocs {
			newNames[strings.ToLower(l.Name)] = true
		}
		var nerrs []uploadError
		nu, nerrs = parseNoticeSheets(noticeRaw, func(lower string) bool { _, ok := pu.locByName[lower]; return ok || newNames[lower] })
		if len(nerrs) > 0 {
			return uploadFail(nerrs)
		}
	}
	if a.scoped() {
		// A location user can neither create locations nor load records
		// for locations outside its access.
		if len(pu.newLocs) > 0 && a.roleScopedOnly() {
			return errOutOfScope
		}
		for _, e := range pu.employees {
			if e.LocationID != "" && !strings.HasPrefix(e.LocationID, "new:") && !a.inScope(e.LocationID) {
				return errOutOfScope
			}
		}
		for _, m := range pu.months {
			if !strings.HasPrefix(m.LocationID, "new:") && !a.inScope(m.LocationID) {
				return errOutOfScope
			}
		}
	}
	if e := s.applyLocationUpdates(a, pu); e != nil {
		return e
	}
	// create new locations, then resolve placeholder ids
	ids := map[string]string{}
	for i, l := range pu.newLocs {
		l.ID, l.OrgID = newID("loc_"), a.Org.ID
		l.EntityID = s.contextEntityID(a) // phase 2 A
		if err := s.repo.PutLocation(l); err != nil {
			return repoErr(err)
		}
		ids["new:"+itoa(i)] = l.ID
	}
	if len(pu.newLocs) > 0 {
		created := make([]string, 0, len(ids))
		for _, id := range ids {
			created = append(created, id)
		}
		s.keepNewLocationsInScope(a, s.contextEntityID(a), created)
	}
	fix := func(id string) string {
		if v, ok := ids[id]; ok {
			return v
		}
		return id
	}
	for i := range pu.employees {
		pu.employees[i].LocationID = fix(pu.employees[i].LocationID)
	}
	for i := range pu.months {
		pu.months[i].LocationID = fix(pu.months[i].LocationID)
	}
	s.rollClientWages(a, pu.months)
	name, _ := cleanText(r.FormValue("name"), 160)
	if name == "" {
		name, _ = cleanText(strings.TrimSuffix(filepath.Base(fh.Filename), filepath.Ext(fh.Filename)), 160)
	}
	if name == "" {
		name = "Uploaded dataset"
	}
	ds := workforce.Dataset{ID: newID("ds_"), OrgID: a.Org.ID, Name: name, Origin: "upload", Periods: sortedPeriods(pu.months),
		Employees: pu.employees, Months: pu.months, SourceHash: "sha256:" + sha, CreatedAt: s.now(), IntakeNotes: intakeNotes(pu.notes), SuppliedColumns: pu.supplied}
	if err := s.repo.PutDataset(ds); err != nil {
		return repoErr(err)
	}
	// Team gaps items 7 and 9: the upload response carries the LIN note and
	// the conditional-column advisories (summarise reads them once).
	uploadExtras.Store(ds.ID, uploadSummary(workforce.Dataset{}, pu))
	defer uploadExtras.Delete(ds.ID)
	if nu != nil {
		byName := map[string]string{}
		for i, l := range pu.newLocs {
			byName[strings.ToLower(l.Name)] = ids["new:"+itoa(i)]
		}
		n, err := s.applyNoticeUpload(a.Org.ID, a.User.ID, nu, func(lower string) string {
			if id, ok := byName[lower]; ok {
				return id
			}
			return fix(pu.locByName[lower])
		})
		if err != nil {
			return repoErr(err)
		}
		writeJSON(w, http.StatusCreated, withIntakeNotes(withNoticeCount(summarise(ds), n), ds.IntakeNotes))
		return nil
	}
	writeJSON(w, http.StatusCreated, withIntakeNotes(summarise(ds), ds.IntakeNotes))
	return nil
}

// uploadSummary is summarise plus the upload's own notes and advisory
// warnings (team gaps items 7 and 9).
func uploadSummary(ds workforce.Dataset, pu *parsedUpload) datasetSummary {
	sum := summarise(ds)
	lin := 0
	for _, up := range pu.locUpdates {
		if up.Registrations["lin"] != "" {
			lin++
		}
	}
	if lin > 0 {
		sum.Notes = append(sum.Notes, "LIN updated on "+itoa(lin)+" existing location(s)")
	}
	sum.Warnings = conditionalWarnings(pu)
	return sum
}

// PurgeSampleDatasets removes every dataset whose origin is the built-in
// synthetic demo. Uploaded and mapped datasets are left as they are.
func (s *Server) PurgeSampleDatasets() error {
	orgs, err := s.repo.ListOrgs()
	if err != nil {
		return err
	}
	for _, o := range orgs {
		list, err := s.repo.ListDatasets(o.ID)
		if err != nil {
			return err
		}
		for _, d := range list {
			if d.Origin != "sample" {
				continue
			}
			if err := s.repo.DeleteDataset(o.ID, d.ID); err != nil && !errors.Is(err, ErrNotFound) {
				return err
			}
		}
	}
	return nil
}

func uploadFail(errs []uploadError) *apiError {
	return &apiError{Status: http.StatusUnprocessableEntity, Code: "invalid_upload",
		Msg: "the upload has " + itoa(len(errs)) + " problem(s); nothing was saved", Extra: map[string]any{"errors": errs}}
}

func itoa(i int) string { return strconv.Itoa(i) }

// scopedDataset cuts a dataset down to the caller's locations.
func (s *Server) scopedDataset(a *authCtx, d workforce.Dataset) workforce.Dataset {
	var locs []workforce.Location
	for _, id := range a.LocationIDs {
		locs = append(locs, workforce.Location{ID: id})
	}
	return filterDataset(d, locs, nil)
}
