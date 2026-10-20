// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

// Employee documents (workstream O1): the per-employee documents the law
// requires (wage slips, employment cards, service certificates, leave cards),
// generated per location and wage period from the canonical dataset. Which
// formats apply comes from the applicability engine and the catalogue, exactly
// as for registers (scope overrides and per-contractor sets included); each
// format is printed once and split into one PDF per employee. A run is stored
// as numbered versions: version 1 is the generated pack, and every signing
// adds a new version holding the signed PDFs, so the unsigned pack is never
// overwritten. Signing uses the provider configured for the deployment
// (signing.FromEnv); without one, "Sign" is refused with the reason.

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"interim-registers/signing"
	"interim-registers/statutory"
	"interim-registers/workforce"
)

// empDocPrint overrides the PDF printer (tests); nil uses the pinned engine.
var empDocPrint statutory.PrintFunc

// empDocSigner returns the deployment's signer; tests replace it.
var empDocSigner = signing.FromEnv

// empDocMaxEmployees bounds one run so a single request cannot occupy the
// renderer for long; larger locations are generated per format.
const empDocMaxEmployees = 2000

var empDocIDRe = regexp.MustCompile(`^edr_[0-9a-f]{24}$`)

// EmpDocFile is one employee's PDF in a version.
type EmpDocFile struct {
	EmployeeCode     string `json:"employee_code"`
	Path             string `json:"path"`
	VerificationHash string `json:"verification_hash"`
	SHA256           string `json:"sha256"`
}

// EmpDocItem is one format of a run.
type EmpDocItem struct {
	FormatID   string       `json:"format_id"`
	Kind       string       `json:"kind"`
	FormCode   string       `json:"form_code"`
	Title      string       `json:"title"`
	ActCode    string       `json:"act_code"`
	State      string       `json:"state"`
	RuleRef    string       `json:"rule_ref,omitempty"`
	Reason     string       `json:"reason"`
	Contractor string       `json:"contractor,omitempty"`
	Status     string       `json:"status"` // queued | done | failed
	Error      string       `json:"error,omitempty"`
	Employees  int          `json:"employees"`
	Missing    int          `json:"missing_facts"`
	Combined   string       `json:"combined_path,omitempty"`
	Files      []EmpDocFile `json:"files"`
}

// EmpDocVersion is one stored version of a run's pack.
type EmpDocVersion struct {
	N         int               `json:"n"`
	Kind      string            `json:"kind"` // generated | signed
	CreatedAt time.Time         `json:"created_at"`
	By        string            `json:"by"`
	ZipSHA256 string            `json:"zip_sha256"`
	Files     map[string]string `json:"files"` // path → sha256
	Signature *empDocSignature  `json:"signature,omitempty"`
}

type empDocSignature struct {
	Signer      string    `json:"signer"`
	Name        string    `json:"name"`
	Designation string    `json:"designation"`
	Provider    string    `json:"provider"`
	TestOnly    bool      `json:"test_only"`
	SignedAt    time.Time `json:"signed_at"`
	Reason      string    `json:"reason"`
	Documents   int       `json:"documents"`
}

// EmpDocRun is one generation request.
type EmpDocRun struct {
	ID           string          `json:"id"`
	OrgID        string          `json:"org_id"`
	DatasetID    string          `json:"dataset_id"`
	LocationID   string          `json:"location_id"`
	LocationName string          `json:"location_name"`
	Period       string          `json:"period"`
	Status       string          `json:"status"` // running | done | partial | failed
	CreatedAt    time.Time       `json:"created_at"`
	FinishedAt   *time.Time      `json:"finished_at,omitempty"`
	CreatedBy    string          `json:"created_by"`
	Items        []EmpDocItem    `json:"items"`
	Versions     []EmpDocVersion `json:"versions"`
}

// ---------- storage ----------

var empDocMu sync.Mutex

func (s *Server) empDocDir(orgID, runID string) (string, error) {
	if !empDocIDRe.MatchString(runID) || strings.ContainsAny(orgID, `/\.`) || orgID == "" {
		return "", ErrNotFound
	}
	return filepath.Join(s.cfg.DataDir, "employee_docs", orgID, runID), nil
}

func (s *Server) empDocPut(r EmpDocRun) error {
	dir, err := s.empDocDir(r.OrgID, r.ID)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("employee documents dir: %w", err)
	}
	b, err := json.MarshalIndent(r, "", " ")
	if err != nil {
		return err
	}
	tmp := filepath.Join(dir, "run.json.tmp")
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, filepath.Join(dir, "run.json"))
}

func (s *Server) empDocGet(orgID, runID string) (EmpDocRun, error) {
	var r EmpDocRun
	dir, err := s.empDocDir(orgID, runID)
	if err != nil {
		return r, err
	}
	b, err := os.ReadFile(filepath.Join(dir, "run.json")) // #nosec G304 -- validated ids
	if errors.Is(err, os.ErrNotExist) {
		return r, ErrNotFound
	}
	if err != nil {
		return r, err
	}
	if err := json.Unmarshal(b, &r); err != nil || r.OrgID != orgID {
		return r, ErrNotFound
	}
	return r, nil
}

func (s *Server) empDocList(orgID string) ([]EmpDocRun, error) {
	ents, err := os.ReadDir(filepath.Join(s.cfg.DataDir, "employee_docs", orgID))
	if errors.Is(err, os.ErrNotExist) {
		return []EmpDocRun{}, nil
	}
	if err != nil {
		return nil, err
	}
	out := []EmpDocRun{}
	for _, e := range ents {
		if r, err := s.empDocGet(orgID, e.Name()); err == nil {
			out = append(out, r)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].CreatedAt.After(out[j].CreatedAt) })
	return out, nil
}

func (s *Server) empDocZip(r EmpDocRun, n int) ([]byte, EmpDocVersion, error) {
	for _, v := range r.Versions {
		if v.N != n {
			continue
		}
		dir, err := s.empDocDir(r.OrgID, r.ID)
		if err != nil {
			return nil, v, err
		}
		b, err := os.ReadFile(filepath.Join(dir, fmt.Sprintf("v%d.zip", n))) // #nosec G304 -- validated ids
		if err != nil {
			return nil, v, err
		}
		if sha256Hex(b) != v.ZipSHA256 {
			return nil, v, fmt.Errorf("stored pack failed its integrity check")
		}
		return b, v, nil
	}
	return nil, EmpDocVersion{}, ErrNotFound
}

func (s *Server) empDocAddVersion(r *EmpDocRun, kind, by string, files map[string][]byte, sig *empDocSignature) error {
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	names := make([]string, 0, len(files))
	for n := range files {
		names = append(names, n)
	}
	sort.Strings(names)
	v := EmpDocVersion{N: len(r.Versions) + 1, Kind: kind, CreatedAt: s.now(), By: by, Files: map[string]string{}, Signature: sig}
	for _, n := range names {
		w, err := zw.CreateHeader(&zip.FileHeader{Name: n, Method: zip.Deflate, Modified: v.CreatedAt})
		if err != nil {
			return err
		}
		if _, err := w.Write(files[n]); err != nil {
			return err
		}
		v.Files[n] = sha256Hex(files[n])
	}
	if err := zw.Close(); err != nil {
		return err
	}
	dir, err := s.empDocDir(r.OrgID, r.ID)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(dir, fmt.Sprintf("v%d.zip", v.N)), buf.Bytes(), 0o600); err != nil {
		return err
	}
	v.ZipSHA256 = sha256Hex(buf.Bytes())
	r.Versions = append(r.Versions, v)
	return nil
}

func zipFiles(b []byte) (map[string][]byte, error) {
	zr, err := zip.NewReader(bytes.NewReader(b), int64(len(b)))
	if err != nil {
		return nil, err
	}
	out := map[string][]byte{}
	for _, f := range zr.File {
		rc, err := f.Open()
		if err != nil {
			return nil, err
		}
		data, err := io.ReadAll(io.LimitReader(rc, 64<<20))
		rc.Close()
		if err != nil {
			return nil, err
		}
		out[f.Name] = data
	}
	return out, nil
}

// ---------- applicability ----------

type empDocOption struct {
	workforce.Applicability
	Kind      string `json:"kind"`
	KindLabel string `json:"kind_label"`
	FormCode  string `json:"form_code"`
	Title     string `json:"title"`
	ActCode   string `json:"act_code"`
	FormState string `json:"form_state"`
	RuleRef   string `json:"rule_ref,omitempty"`
	Language  string `json:"language"`
	Employees int    `json:"employees"`
}

func empDocKindLabel(k string) string {
	for _, x := range statutory.EmployeeDocKinds {
		if x.ID == k {
			return x.Label
		}
	}
	return k
}

// empDocOptions resolves which employee-document formats apply at a location
// for a wage period. Formats the engine resolves as not applicable are
// returned separately with the engine's reason.
func (s *Server) empDocOptions(a *authCtx, datasetID, locationID, period string) ([]empDocOption, []empDocOption, workforce.Dataset, workforce.Location, *apiError) {
	req := workforce.BundleRequest{DatasetID: datasetID, PeriodFrom: period, PeriodTo: period, LocationIDs: []string{locationID}}
	ds, locs, e := s.checkBundleRequest(a, &req)
	if e != nil {
		return nil, nil, ds, workforce.Location{}, e
	}
	if len(locs) != 1 {
		return nil, nil, ds, workforce.Location{}, errf(http.StatusUnprocessableEntity, "location_required", "choose one location")
	}
	apps, e := s.resolve(locs, req)
	if e != nil {
		return nil, nil, ds, locs[0], e
	}
	apps = s.scopeApplyOverrides(a.Org.ID, apps)
	apps = s.applicabilityPerContractor(a.Org.ID, apps)
	lib := s.libFor(a.Org.ID)
	var ok, not []empDocOption
	for _, ap := range apps {
		entry, found := lib.Get(ap.FormatID)
		kind := statutory.EmployeeDocKind(entry)
		if !found || kind == "" {
			continue
		}
		o := empDocOption{Applicability: ap, Kind: kind, KindLabel: empDocKindLabel(kind), FormCode: entry.FormCode, Title: entry.Title,
			ActCode: entry.ActCode, FormState: entry.State, RuleRef: entry.RuleRef, Language: entry.Language}
		if ap.State == "applicable" {
			_, emps, months := s.empDocFacts(a.Org.ID, ds, locs[0], period, ap.Contractor, entry)
			o.Employees = len(emps)
			if kind == statutory.DocWageSlip {
				o.Employees = len(months)
			}
			ok = append(ok, o)
		} else {
			not = append(not, o)
		}
	}
	ok, alt := empDocDedupe(lib, ok)
	not = append(alt, not...)
	sort.SliceStable(ok, func(i, j int) bool { return ok[i].Kind+ok[i].FormatID < ok[j].Kind+ok[j].FormatID })
	if len(not) > 50 {
		not = not[:50]
	}
	return ok, not, ds, locs[0], nil
}

// empDocDedupe keeps one format per kind, Act, form number and contractor:
// the catalogue holds some forms from more than one source (owner templates,
// the Karma pack, researched copies). The entry marked preferred wins, then
// the one with the most fields; the others are listed as alternatives.
func empDocDedupe(lib workforce.Library, opts []empDocOption) ([]empDocOption, []empDocOption) {
	score := func(o empDocOption) int {
		e, _ := lib.Get(o.FormatID)
		n := len(e.Columns) + len(e.HeaderFields)
		if e.Preferred != nil && *e.Preferred {
			n += 1000
		}
		return n
	}
	key := func(o empDocOption) string {
		return o.Kind + "|" + o.ActCode + "|" + strings.ToUpper(strings.Join(strings.Fields(o.FormCode), " ")) + "|" + o.Contractor
	}
	best := map[string]int{}
	for i, o := range opts {
		k := key(o)
		if j, seen := best[k]; !seen || score(o) > score(opts[j]) || (score(o) == score(opts[j]) && o.FormatID < opts[j].FormatID) {
			best[k] = i
		}
	}
	var keep, alt []empDocOption
	for i, o := range opts {
		if j := best[key(o)]; j == i {
			keep = append(keep, o)
		} else {
			o.State, o.Reason = "alternative", "Same form from another catalogue source; "+opts[j].FormatID+" is used."
			alt = append(alt, o)
		}
	}
	return keep, alt
}

// empDocFacts gathers the employees and wage records for one document set,
// as renderItem does for a register.
func (s *Server) empDocFacts(orgID string, ds workforce.Dataset, loc workforce.Location, period, contractor string, entry workforce.FormatEntry) (workforce.Location, []workforce.Employee, []workforce.MonthRecord) {
	loc = s.locationForPeriod(orgID, loc, period)
	var months, history []workforce.MonthRecord
	codes := map[string]bool{}
	for _, m := range ds.Months {
		if m.LocationID == loc.ID && m.Period == period {
			months = append(months, m)
			codes[m.EmployeeCode] = true
		}
	}
	var emps []workforce.Employee
	for _, e := range ds.Employees {
		// Cards, certificates and leave cards cover the roll at the location,
		// paid this period or not; wage slips only those paid.
		if codes[e.Code] || (e.LocationID == loc.ID && statutory.EmployeeDocKind(entry) != statutory.DocWageSlip) {
			emps = append(emps, e)
		}
	}
	emps = transferRenderEmployees(entry, ds.Employees, emps, loc.ID, period)
	if contractor != "" {
		loc, emps, months, _ = s.contractorRenderFacts(orgID, contractor, loc, emps, months, history)
	}
	return loc, emps, months
}

// ---------- handlers ----------

// GET /employee-docs/options?dataset_id&location_id&period
func (s *Server) handleEmpDocOptions(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	q := r.URL.Query()
	ok, not, ds, loc, e := s.empDocOptions(a, q.Get("dataset_id"), q.Get("location_id"), q.Get("period"))
	if e != nil {
		return e
	}
	if ok == nil {
		ok = []empDocOption{}
	}
	if not == nil {
		not = []empDocOption{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"dataset_id": ds.ID, "location": map[string]any{"id": loc.ID, "name": loc.Name, "state": loc.State},
		"period": q.Get("period"), "formats": ok, "not_applicable": not, "kinds": statutory.EmployeeDocKinds, "signing": s.empDocSigningStatus(a.Org.ID),
		"pii_note": "Aadhaar, bank account and PAN are printed as the last four characters only."})
	return nil
}

type empDocRunReq struct {
	DatasetID  string   `json:"dataset_id"`
	LocationID string   `json:"location_id"`
	Period     string   `json:"period"`
	FormatIDs  []string `json:"format_ids,omitempty"`
	Kinds      []string `json:"kinds,omitempty"`
}

// POST /employee-docs/runs
func (s *Server) handleEmpDocCreate(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	if e := s.intakeOpen(w); e != nil {
		return e
	}
	var in empDocRunReq
	if e := decodeJSON(r, &in); e != nil {
		return e
	}
	run, e := s.empDocStart(a, in)
	if e != nil {
		return e
	}
	writeJSON(w, http.StatusAccepted, run)
	return nil
}

// empDocStart validates a request, stores the run and starts generation.
func (s *Server) empDocStart(a *authCtx, in empDocRunReq) (EmpDocRun, *apiError) {
	opts, _, ds, loc, e := s.empDocOptions(a, in.DatasetID, in.LocationID, in.Period)
	if e != nil {
		return EmpDocRun{}, e
	}
	run := EmpDocRun{ID: newID("edr_"), OrgID: a.Org.ID, DatasetID: ds.ID, LocationID: loc.ID, LocationName: loc.Name, Period: in.Period,
		Status: "running", CreatedAt: s.now(), CreatedBy: strings.TrimSpace(a.User.Name + " <" + a.User.Email + ">"), Items: []EmpDocItem{}, Versions: []EmpDocVersion{}}
	total := 0
	for _, o := range opts {
		if len(in.FormatIDs) > 0 && !contains(in.FormatIDs, o.FormatID) {
			continue
		}
		if len(in.Kinds) > 0 && !contains(in.Kinds, o.Kind) {
			continue
		}
		total += o.Employees
		run.Items = append(run.Items, EmpDocItem{FormatID: o.FormatID, Kind: o.Kind, FormCode: o.FormCode, Title: o.Title, ActCode: o.ActCode, State: o.FormState,
			RuleRef: o.RuleRef, Reason: o.Reason, Contractor: o.Contractor, Status: "queued", Employees: o.Employees, Files: []EmpDocFile{}})
	}
	if len(run.Items) == 0 {
		return run, errf(http.StatusUnprocessableEntity, "no_employee_documents", "no employee document applies to this location and period (or none was chosen)")
	}
	if total > empDocMaxEmployees {
		return run, errf(http.StatusUnprocessableEntity, "too_many_documents", "%d documents requested; generate at most %d at a time (choose fewer formats)", total, empDocMaxEmployees)
	}
	empDocMu.Lock()
	err := s.empDocPut(run)
	empDocMu.Unlock()
	if err != nil {
		return run, repoErr(err)
	}
	go s.empDocGenerate(run, ds, loc)
	return run, nil
}

// empDocGenerate prints every item and stores version 1.
func (s *Server) empDocGenerate(run EmpDocRun, ds workforce.Dataset, loc workforce.Location) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()
	org, _ := s.repo.Org(run.OrgID)
	rend := statutory.New(statutory.Config{SkipXLSX: true, Print: empDocPrint})
	files := map[string][]byte{}
	var index strings.Builder
	index.WriteString("format_id,form,title,employee_code,file,verification_sha256\n")
	done := 0
	for i := range run.Items {
		it := &run.Items[i]
		entry, page, ok := s.govEntryFor(run.OrgID, it.FormatID, run.Period)
		if !ok {
			it.Status, it.Error = "failed", "format is no longer in the library"
			continue
		}
		l, emps, months := s.empDocFacts(run.OrgID, ds, loc, run.Period, it.Contractor, entry)
		req := workforce.RenderRequest{Entry: entry, Org: s.employerOrg(org, l), Location: l, Period: run.Period, Employees: emps, Months: months,
			Status: bundleStatusText, PreparedAt: s.now()}
		res, err := rend.RenderEmployeeDocs(govRenderPage(ctx, page), req)
		if err != nil {
			it.Status, it.Error = "failed", err.Error()
			continue
		}
		dir := sanitizeName(entry.FormCode + " - " + entry.Title)
		if it.Contractor != "" {
			dir = sanitizeName(entry.FormCode + " - " + entry.Title + " - " + it.Contractor)
		}
		it.Combined = dir + "/combined.pdf"
		files[it.Combined] = res.Combined
		mb, _ := json.MarshalIndent(res.Manifest, "", "  ")
		files[dir+"/manifest.json"] = mb
		for _, d := range res.Docs {
			p := dir + "/employees/" + d.FileName
			files[p] = d.PDF
			it.Files = append(it.Files, EmpDocFile{EmployeeCode: d.EmployeeCode, Path: p, VerificationHash: d.VerificationHash, SHA256: d.PDFSHA256})
			fmt.Fprintf(&index, "%s,%s,%s,%s,%s,%s\n", csvCell(entry.ID), csvCell(entry.FormCode), csvCell(entry.Title), csvCell(d.EmployeeCode), csvCell(p), d.VerificationHash)
		}
		it.Employees, it.Missing, it.Status = len(res.Docs), len(res.Missing), "done"
		done++
	}
	files["index.csv"] = []byte(index.String())
	files["README.txt"] = []byte(fmt.Sprintf("Employee documents for %s, %s.\nOne PDF per employee under each format's employees/ folder, and combined.pdf with every employee.\n"+
		"Each page carries the employee code, the period and a verification sha256 listed in index.csv.\nAadhaar, bank account and PAN are printed as the last four characters only.\nPrepared with Records by Karma; not legally certified.\n", run.LocationName, run.Period))
	now := s.now()
	run.FinishedAt = &now
	switch {
	case done == 0:
		run.Status = "failed"
	case done < len(run.Items):
		run.Status = "partial"
	default:
		run.Status = "done"
	}
	empDocMu.Lock()
	defer empDocMu.Unlock()
	if done > 0 {
		if err := s.empDocAddVersion(&run, "generated", run.CreatedBy, files, nil); err != nil {
			run.Status = "failed"
		}
	}
	_ = s.empDocPut(run)
}

// csvCell neutralises spreadsheet formulas and quotes the value.
func csvCell(s string) string {
	if s != "" && strings.ContainsRune("=+-@\t\r", rune(s[0])) {
		s = "'" + s
	}
	return `"` + strings.ReplaceAll(s, `"`, `""`) + `"`
}

func (s *Server) empDocForCaller(a *authCtx, id string) (EmpDocRun, *apiError) {
	r, err := s.empDocGet(a.Org.ID, id)
	if err != nil {
		return r, repoErr(err)
	}
	if !a.inScope(r.LocationID) {
		return r, errNotFoundAPI
	}
	return r, nil
}

// GET /employee-docs/runs
func (s *Server) handleEmpDocList(w http.ResponseWriter, _ *http.Request, _ params, a *authCtx) *apiError {
	runs, err := s.empDocList(a.Org.ID)
	if err != nil {
		return repoErr(err)
	}
	out := []EmpDocRun{}
	for _, r := range runs {
		if a.inScope(r.LocationID) {
			out = append(out, r)
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"runs": out})
	return nil
}

// GET /employee-docs/runs/{id}
func (s *Server) handleEmpDocGet(w http.ResponseWriter, _ *http.Request, p params, a *authCtx) *apiError {
	r, e := s.empDocForCaller(a, p["id"])
	if e != nil {
		return e
	}
	writeJSON(w, http.StatusOK, r)
	return nil
}

func empDocVersionParam(r *http.Request, run EmpDocRun) (int, *apiError) {
	if len(run.Versions) == 0 {
		return 0, errf(http.StatusConflict, "not_ready", "the documents are %s", run.Status)
	}
	v := r.URL.Query().Get("version")
	if v == "" {
		return run.Versions[len(run.Versions)-1].N, nil
	}
	n, err := strconv.Atoi(v)
	if err != nil || n < 1 || n > len(run.Versions) {
		return 0, errf(http.StatusBadRequest, "bad_version", "unknown version")
	}
	return n, nil
}

// GET /employee-docs/runs/{id}/download.zip?version=
func (s *Server) handleEmpDocZip(w http.ResponseWriter, r *http.Request, p params, a *authCtx) *apiError {
	run, e := s.empDocForCaller(a, p["id"])
	if e != nil {
		return e
	}
	n, e := empDocVersionParam(r, run)
	if e != nil {
		return e
	}
	b, v, err := s.empDocZip(run, n)
	if err != nil {
		return errf(http.StatusInternalServerError, "integrity", "%s", err.Error())
	}
	name := sanitizeName(fmt.Sprintf("Employee documents - %s - %s - v%d", run.LocationName, run.Period, n)) + ".zip"
	w.Header().Set("Content-Type", "application/zip")
	w.Header().Set("Content-Disposition", contentDisposition("attachment", name))
	w.Header().Set("X-Content-SHA256", v.ZipSHA256)
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(b)
	return nil
}

// GET /employee-docs/runs/{id}/file?path=&version=&disposition=
func (s *Server) handleEmpDocFile(w http.ResponseWriter, r *http.Request, p params, a *authCtx) *apiError {
	run, e := s.empDocForCaller(a, p["id"])
	if e != nil {
		return e
	}
	n, e := empDocVersionParam(r, run)
	if e != nil {
		return e
	}
	want := r.URL.Query().Get("path")
	disp := r.URL.Query().Get("disposition")
	if disp != "attachment" {
		disp = "inline"
	}
	b, v, err := s.empDocZip(run, n)
	if err != nil {
		return errf(http.StatusInternalServerError, "integrity", "%s", err.Error())
	}
	sha, ok := v.Files[want]
	if !ok || !strings.HasSuffix(want, ".pdf") {
		return errNotFoundAPI
	}
	files, err := zipFiles(b)
	if err != nil || sha256Hex(files[want]) != sha {
		return errf(http.StatusInternalServerError, "integrity", "stored file failed its integrity check")
	}
	w.Header().Set("Content-Type", "application/pdf")
	w.Header().Set("Content-Disposition", contentDisposition(disp, path.Base(want)))
	w.Header().Set("X-Content-SHA256", sha)
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(files[want])
	return nil
}

// ---------- signing ----------

type empDocSigningView struct {
	signing.Status
	Name        string `json:"signatory_name"`
	Designation string `json:"signatory_designation"`
}

func (s *Server) empDocSigningStatus(orgID string) empDocSigningView {
	v := empDocSigningView{Status: empDocSigner().Status()}
	s.settingDecode(orgID, "signing.signatory_name", &v.Name)
	s.settingDecode(orgID, "signing.signatory_designation", &v.Designation)
	return v
}

// GET /signing/status
func (s *Server) handleSigningStatus(w http.ResponseWriter, _ *http.Request, _ params, a *authCtx) *apiError {
	writeJSON(w, http.StatusOK, s.empDocSigningStatus(a.Org.ID))
	return nil
}

// POST /employee-docs/runs/{id}/sign: signs every PDF of the latest version
// and stores the result as a new version.
func (s *Server) handleEmpDocSign(w http.ResponseWriter, r *http.Request, p params, a *authCtx) *apiError {
	run, e := s.empDocForCaller(a, p["id"])
	if e != nil {
		return e
	}
	signer := empDocSigner()
	st := signer.Status()
	if !st.Available {
		return &apiError{Status: http.StatusConflict, Code: "signer_unavailable", Msg: st.Reason, Extra: map[string]any{"provider": st.Provider}}
	}
	if run.Status == "running" || len(run.Versions) == 0 {
		return errf(http.StatusConflict, "not_ready", "the documents are %s", run.Status)
	}
	empDocMu.Lock()
	defer empDocMu.Unlock()
	run, err := s.empDocGet(run.OrgID, run.ID) // reread under the lock
	if err != nil {
		return repoErr(err)
	}
	last := run.Versions[len(run.Versions)-1]
	b, _, err := s.empDocZip(run, last.N)
	if err != nil {
		return errf(http.StatusInternalServerError, "integrity", "%s", err.Error())
	}
	files, err := zipFiles(b)
	if err != nil {
		return errf(http.StatusInternalServerError, "integrity", "stored pack cannot be read")
	}
	view := s.empDocSigningStatus(a.Org.ID)
	name := strings.TrimSpace(view.Name)
	if name == "" {
		name = a.User.Name
	}
	ap := signing.Appearance{Name: name, Designation: view.Designation, Location: run.LocationName, Time: s.now()}
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Minute)
	defer cancel()
	type signedRow struct {
		Path string `json:"path"`
		*signing.Result
	}
	var rows []signedRow
	for path, data := range files {
		if !strings.HasSuffix(path, ".pdf") {
			continue
		}
		out, res, err := signing.SignPDF(ctx, data, signer, ap)
		if err != nil {
			return errf(http.StatusBadGateway, "signing_failed", "%s: %s", path, err.Error())
		}
		files[path] = out
		rows = append(rows, signedRow{path, res})
	}
	sort.Slice(rows, func(i, j int) bool { return rows[i].Path < rows[j].Path })
	sb, _ := json.MarshalIndent(rows, "", "  ")
	files["SIGNATURES.json"] = sb
	sig := &empDocSignature{Signer: st.Subject, Name: name, Designation: view.Designation, Provider: st.Provider, TestOnly: st.TestOnly, SignedAt: ap.Time.UTC().Truncate(time.Second), Reason: "Authorised signatory", Documents: len(rows)}
	if err := s.empDocAddVersion(&run, "signed", strings.TrimSpace(a.User.Name+" <"+a.User.Email+">"), files, sig); err != nil {
		return repoErr(err)
	}
	if err := s.empDocPut(run); err != nil {
		return repoErr(err)
	}
	s.auditSystem(run.OrgID, "employee_docs.signed", run.ID, fmt.Sprintf("version %d, %d documents, provider %s", len(run.Versions), len(rows), st.Provider))
	writeJSON(w, http.StatusOK, run)
	return nil
}

// GET /employee-docs/runs/{id}/verify?version=: verifies every PDF of a version.
func (s *Server) handleEmpDocVerify(w http.ResponseWriter, r *http.Request, p params, a *authCtx) *apiError {
	run, e := s.empDocForCaller(a, p["id"])
	if e != nil {
		return e
	}
	n, e := empDocVersionParam(r, run)
	if e != nil {
		return e
	}
	b, _, err := s.empDocZip(run, n)
	if err != nil {
		return errf(http.StatusInternalServerError, "integrity", "%s", err.Error())
	}
	files, err := zipFiles(b)
	if err != nil {
		return errf(http.StatusInternalServerError, "integrity", "stored pack cannot be read")
	}
	type row struct {
		Path string `json:"path"`
		signing.Report
	}
	out := []row{}
	valid, signed := 0, 0
	for path, data := range files {
		if !strings.HasSuffix(path, ".pdf") {
			continue
		}
		rep := signing.VerifyPDF(data)
		if rep.Signed {
			signed++
		}
		if rep.AllValid {
			valid++
		}
		out = append(out, row{path, rep})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Path < out[j].Path })
	writeJSON(w, http.StatusOK, map[string]any{"version": n, "documents": len(out), "signed": signed, "valid": valid, "results": out})
	return nil
}

// POST /signing/verify: verifies an uploaded PDF (application/pdf body).
func (s *Server) handleSigningVerify(w http.ResponseWriter, r *http.Request, _ params, _ *authCtx) *apiError {
	if ct := r.Header.Get("Content-Type"); !strings.HasPrefix(ct, "application/pdf") {
		return errf(http.StatusUnsupportedMediaType, "unsupported_media_type", "send the PDF as application/pdf")
	}
	b, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 25<<20))
	if err != nil {
		return errf(http.StatusRequestEntityTooLarge, "too_large", "the PDF must be at most 25 MB")
	}
	if !bytes.HasPrefix(b, []byte("%PDF-")) {
		return errf(http.StatusUnprocessableEntity, "not_a_pdf", "the file is not a PDF")
	}
	writeJSON(w, http.StatusOK, signing.VerifyPDF(b))
	return nil
}

// quickEmpDocsSummary is the quick-bundle card for employee documents: what
// applies at the chosen (or first) location for the latest month of data.
func (s *Server) quickEmpDocsSummary(a *authCtx, locs []workforce.Location, locationID string) (map[string]any, string) {
	if locationID == "" || !a.inScope(locationID) {
		locationID = quickDefaultLocation(locs, nil)
	}
	out := map[string]any{"available": false, "location_id": locationID}
	ds, end, note, e := s.quickDataset(a.Org.ID, "", false)
	if e != nil {
		out["reason"] = e.Msg
		return out, locationID
	}
	if locationID == "" {
		out["reason"] = "No location is in your scope."
		return out, locationID
	}
	opts, _, _, _, e := s.empDocOptions(a, ds.ID, locationID, end)
	if e != nil {
		out["reason"] = e.Msg
		return out, locationID
	}
	docs, byKind := 0, map[string]int{}
	for _, o := range opts {
		docs += o.Employees
		byKind[o.KindLabel] += o.Employees
	}
	out["dataset_id"], out["period"], out["note"], out["formats"], out["documents"], out["by_kind"] = ds.ID, end, note, len(opts), docs, byKind
	out["available"] = len(opts) > 0
	if len(opts) == 0 {
		out["reason"] = "No employee document applies at this location for " + periodWords(end) + "."
	}
	return out, locationID
}

// ---------- print profiles ----------

// printProfileFor is the organisation's chosen register print profile
// (settings key print.register_profile; unknown values fall back to standard).
func (s *Server) printProfileFor(orgID string) statutory.PrintProfile {
	var id string
	s.settingDecode(orgID, "print.register_profile", &id)
	p, ok := statutory.PrintProfileByID(id)
	if !ok {
		p, _ = statutory.PrintProfileByID("standard")
	}
	var by string
	s.settingDecode(orgID, "signing.signatory_name", &by)
	var des string
	s.settingDecode(orgID, "signing.signatory_designation", &des)
	if by = strings.TrimSpace(by); by != "" && strings.TrimSpace(des) != "" {
		by += ", " + strings.TrimSpace(des)
	}
	p.OpenedBy = by
	return p
}

// withPrintProfile puts the organisation's print profile on a render context
// and returns what the reuse hash must include (bundles.go renderItem).
func (s *Server) withPrintProfile(ctx context.Context, orgID string, page any) (context.Context, any) {
	p := s.printProfileFor(orgID)
	if p.ID == "standard" {
		return ctx, page
	}
	return statutory.WithPrintProfile(ctx, p), struct {
		Page    any
		Profile statutory.PrintProfile
		By      string
	}{page, p, p.OpenedBy}
}

// GET /print/profiles
func (s *Server) handlePrintProfiles(w http.ResponseWriter, _ *http.Request, _ params, a *authCtx) *apiError {
	writeJSON(w, http.StatusOK, map[string]any{"profiles": statutory.PrintProfiles, "selected": s.printProfileFor(a.Org.ID).ID, "setting": "print.register_profile"})
	return nil
}

func (s *Server) registerEmpDocRoutes(rt *router) {
	rt.addCap("GET", "/employee-docs/options", "output.read", s.handleEmpDocOptions)
	rt.addCap("GET", "/employee-docs/runs", "output.read", s.handleEmpDocList)
	rt.addCap("POST", "/employee-docs/runs", "output.create", s.handleEmpDocCreate)
	rt.addCap("GET", "/employee-docs/runs/{id}", "output.read", s.handleEmpDocGet)
	rt.addCap("GET", "/employee-docs/runs/{id}/download.zip", "output.read", s.handleEmpDocZip)
	rt.addCap("GET", "/employee-docs/runs/{id}/file", "output.read", s.handleEmpDocFile)
	rt.addCap("GET", "/employee-docs/runs/{id}/verify", "output.read", s.handleEmpDocVerify)
	rt.addCap("POST", "/employee-docs/runs/{id}/sign", "output.sign", s.handleEmpDocSign)
	rt.addCap("GET", "/signing/status", "output.read", s.handleSigningStatus)
	rt.addCap("POST", "/signing/verify", "output.read", s.handleSigningVerify)
	rt.addCap("GET", "/print/profiles", "output.read", s.handlePrintProfiles)
}

// phase 2: employee documents and signing (workstream O1) — tenant
// administrators sign outputs as the authorised signatory.
func init() {
	for id, d := range roleTable {
		if d.Admin && contains(d.Caps, "output.create") && !contains(d.OrgKinds, "platform") {
			d.Caps = caps(d.Caps, []string{"output.sign"})
			roleTable[id] = d
		}
	}
	settingDefs = append(settingDefs,
		settingDef{Key: "print.register_profile", Area: "Printing and signing", Label: "Register print profile",
			Description: "How registers are laid out for printing: standard, bound_register, bound_register_fixed (24-page book with blank ruled pages), bound_register_a3 or bound_register_legal. Bound profiles add an opening certificate, page serials on every page and an 18 mm binding margin.",
			Kind:        settingKindEditable, Class: "org_preference", Type: "text", MaxLen: 40, Default: func() any { return "standard" },
			Cap: settingsEditCap, OrgCap: "organization.manage", Scopes: settingsAllScopes, ReadBy: "platform/empdocs.go printProfileFor, bundles.go renderItem"},
		settingDef{Key: "signing.signatory_name", Area: "Printing and signing", Label: "Authorised signatory name",
			Description: "Printed in the visible signature block and the opening certificate of bound registers. Blank: the name of the person who signs.",
			Kind:        settingKindEditable, Class: "org_preference", Type: "text", MaxLen: 80, Default: func() any { return "" },
			Cap: settingsEditCap, OrgCap: "organization.manage", Scopes: settingsAllScopes, ReadBy: "platform/empdocs.go"},
		settingDef{Key: "signing.signatory_designation", Area: "Printing and signing", Label: "Authorised signatory designation",
			Description: "Printed under the signatory's name, e.g. HR Manager.",
			Kind:        settingKindEditable, Class: "org_preference", Type: "text", MaxLen: 80, Default: func() any { return "" },
			Cap: settingsEditCap, OrgCap: "organization.manage", Scopes: settingsAllScopes, ReadBy: "platform/empdocs.go"},
	)
	for i := range settingDefs {
		settingByKey[settingDefs[i].Key] = &settingDefs[i]
	}
}
