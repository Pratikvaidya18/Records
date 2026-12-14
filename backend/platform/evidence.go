// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

// Evidence and records (workstream H): CL-EVD-01 evidence vault with
// lineage (upload → dataset → bundle → items, with the stored hashes),
// CL-REC-01 records workspace (maintain-only obligations), CL-REC-02
// versioned evidence upload with an allowlist and active-content scan,
// CL-REC-03 records binder ZIP, CL-REP-02 register viewer binder tree,
// CL-REP-01 lock pack as final (immutable; a regenerated pack is a new
// version) and CL-REP-04 binder export centre.

import (
	"archive/zip"
	"bytes"
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"net/http"
	"path"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"interim-registers/workforce"
)

const (
	hEvidenceMaxBytes = 10 << 20  // per file
	hZipMaxEntries    = 2000      // OOXML parts
	hZipMaxTotal      = 100 << 20 // decompressed OOXML
	hExportMaxBytes   = 300 << 20 // binder export
)

var hEvidenceKinds = map[string]string{"pdf": "application/pdf", "png": "image/png", "jpg": "image/jpeg",
	"xlsx": "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet", "docx": "application/vnd.openxmlformats-officedocument.wordprocessingml.document"}

var hEvidenceTypes = map[string]string{"photograph": "Photograph", "scan_copy": "Scan copy", "signed_policy": "Signed policy", "display_proof": "Display proof",
	"licence": "Licence or registration", "acknowledgement": "Filing acknowledgement", "other": "Other"}

var (
	// same approach as the notices template inspection (notices/catalog.go)
	hForbiddenPart = regexp.MustCompile(`(?i)(vbaProject|\.bin$|activeX|embeddings/|oleObject|externalLinks/|vbaData)`)
	hForbiddenXML  = regexp.MustCompile(`(?i)<w:altChunk|<w:attachedTemplate|<w:subDoc|<w:object\b|<o:OLEObject|<w:control\b|<w:fldSimple[^>]*w:instr="\s*(INCLUDETEXT|INCLUDEPICTURE|DDE|DDEAUTO|LINK|IMPORT)\b`)
	hFieldInstr    = regexp.MustCompile(`(?i)<w:instrText[^>]*>\s*(INCLUDETEXT|INCLUDEPICTURE|DDE|DDEAUTO|LINK|IMPORT)\b`)
	hPDFActive     = regexp.MustCompile(`/(JavaScript|JS|Launch|EmbeddedFile|EmbeddedFiles|RichMedia|XFA|SubmitForm|ImportData|GoToR|GoToE)\b`)
	hPDFName       = regexp.MustCompile(`#([0-9A-Fa-f]{2})`)
)

// hDetectKind checks the extension against the content and scans for active
// content. It returns the kind or a user-facing reason.
func hDetectKind(name string, b []byte) (string, error) {
	ext := strings.ToLower(strings.TrimPrefix(path.Ext(name), "."))
	if ext == "jpeg" {
		ext = "jpg"
	}
	if _, ok := hEvidenceKinds[ext]; !ok {
		return "", fmt.Errorf("file type .%s is not accepted: upload PDF, PNG, JPG, XLSX or DOCX", ext)
	}
	switch ext {
	case "pdf":
		if !bytes.HasPrefix(b, []byte("%PDF-")) {
			return "", errors.New("the file is not a PDF")
		}
		norm := hPDFName.ReplaceAllFunc(b, func(m []byte) []byte {
			v, _ := strconv.ParseUint(string(m[1:]), 16, 8)
			return []byte{byte(v)}
		})
		if m := hPDFActive.Find(norm); m != nil {
			return "", fmt.Errorf("the PDF contains active content (%s); print it to a plain PDF and upload again", m)
		}
		if bytes.Contains(norm, []byte("/Encrypt")) {
			return "", errors.New("encrypted PDFs cannot be scanned; upload an unencrypted copy")
		}
	case "png":
		if !bytes.HasPrefix(b, []byte("\x89PNG\r\n\x1a\n")) {
			return "", errors.New("the file is not a PNG image")
		}
	case "jpg":
		if !bytes.HasPrefix(b, []byte{0xFF, 0xD8, 0xFF}) {
			return "", errors.New("the file is not a JPEG image")
		}
	case "xlsx", "docx":
		if err := hScanOOXML(ext, b); err != nil {
			return "", err
		}
	}
	return ext, nil
}

func hScanOOXML(kind string, b []byte) error {
	zr, err := zip.NewReader(bytes.NewReader(b), int64(len(b)))
	if err != nil {
		return fmt.Errorf("the file is not a valid .%s (zip) document", kind)
	}
	if len(zr.File) > hZipMaxEntries {
		return errors.New("the document has too many parts")
	}
	main := map[string]string{"xlsx": "xl/workbook.xml", "docx": "word/document.xml"}[kind]
	var total int64
	found := false
	for _, f := range zr.File {
		if hForbiddenPart.MatchString(f.Name) {
			return fmt.Errorf("macros, embedded objects or external links are not accepted (%s)", f.Name)
		}
		if f.Name == main {
			found = true
		}
		if !(strings.HasSuffix(f.Name, ".xml") || strings.HasSuffix(f.Name, ".rels")) {
			continue
		}
		rc, err := f.Open()
		if err != nil {
			return errors.New("the document could not be read")
		}
		data, err := io.ReadAll(io.LimitReader(rc, hZipMaxTotal-total+1))
		rc.Close()
		if err != nil {
			return errors.New("the document could not be read")
		}
		total += int64(len(data))
		if total > hZipMaxTotal {
			return errors.New("the document is too large when decompressed")
		}
		low := bytes.ToLower(data)
		if f.Name == "[Content_Types].xml" && (bytes.Contains(low, []byte("macroenabled")) || bytes.Contains(low, []byte("vbaproject"))) {
			return errors.New("macro-enabled documents are not accepted")
		}
		if strings.HasSuffix(f.Name, ".rels") && bytes.Contains(data, []byte(`TargetMode="External"`)) {
			return fmt.Errorf("external links are not accepted (%s)", f.Name)
		}
		if hForbiddenXML.Match(data) || hFieldInstr.Match(data) {
			return fmt.Errorf("embedded objects or external content are not accepted (%s)", f.Name)
		}
	}
	if !found {
		return fmt.Errorf("the file is not a %s document", strings.ToUpper(kind))
	}
	return nil
}

// ---------- routes ----------

func (s *Server) registerEvidenceRoutes() {
	rt := s.router
	rt.addCap("POST", "/evidence", "evidence.write", s.hHandleUploadEvidence)
	rt.addCap("GET", "/evidence", "repository.read", s.hHandleListEvidence)
	rt.addCap("GET", "/evidence/vault", "repository.read", s.hHandleVault)
	rt.addCap("GET", "/evidence/{id}/download", "repository.read", s.hHandleDownloadEvidence)
	rt.addCap("GET", "/records", "repository.read", s.hHandleRecords)
	rt.addCap("GET", "/records/binder.zip", "repository.read", s.hHandleRecordsBinder)
	rt.addCap("GET", "/binder/tree", "repository.read", s.hHandleBinderTree)
	rt.addCap("GET", "/packs", "repository.read", s.hHandlePacks)
	rt.addCap("GET", "/bundles/{id}/lock", "repository.read", s.hHandleGetLock)
	rt.addCap("POST", "/bundles/{id}/lock", "pack.lock", s.hHandleLockPack)
	rt.addCap("GET", "/binder/export.zip", "repository.read", s.hHandleBinderExport)
}

// hEvidenceSubject resolves what an upload is attached to.
func (s *Server) hEvidenceSubject(a *authCtx, typ, id string) (key, locID, label string, e *apiError) {
	switch typ {
	case "record", "override", "scope_request":
		it, _, e := s.hFindScopeItem(a, id)
		if e != nil {
			return "", "", "", e
		}
		return it.Key, it.LocationID, it.Name + " — " + it.LocationName, nil
	case "task":
		t, err := s.repo.WorkTask(a.Org.ID, id)
		if err != nil || (t.LocationID != "" && !a.inScope(t.LocationID)) {
			return "", "", "", errNotFoundAPI
		}
		return "task|" + t.ID, t.LocationID, t.Title, nil
	}
	return "", "", "", errf(http.StatusBadRequest, "invalid_subject", "subject_type must be record, override, scope_request or task")
}

func (s *Server) hHandleUploadEvidence(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	r.Body = http.MaxBytesReader(w, r.Body, hEvidenceMaxBytes+64<<10)
	if err := r.ParseMultipartForm(1 << 20); err != nil {
		var mbe *http.MaxBytesError
		if errors.As(err, &mbe) {
			return errf(http.StatusRequestEntityTooLarge, "too_large", "the file is larger than %d MB", hEvidenceMaxBytes>>20)
		}
		return errf(http.StatusBadRequest, "invalid_upload", "send the file as multipart/form-data")
	}
	defer r.MultipartForm.RemoveAll()
	f, hdr, err := r.FormFile("file")
	if err != nil {
		return errf(http.StatusBadRequest, "file_required", "Evidence file required.")
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, hEvidenceMaxBytes+1))
	if err != nil {
		return errf(http.StatusBadRequest, "invalid_upload", "the file could not be read")
	}
	if len(data) > hEvidenceMaxBytes {
		return errf(http.StatusRequestEntityTooLarge, "too_large", "the file is larger than %d MB", hEvidenceMaxBytes>>20)
	}
	if len(data) == 0 {
		return errf(http.StatusBadRequest, "file_required", "the file is empty")
	}
	kind, kerr := hDetectKind(hdr.Filename, data)
	if kerr != nil {
		return errf(http.StatusUnprocessableEntity, "rejected_file", "%s", kerr.Error())
	}
	typ, subj := r.FormValue("subject_type"), r.FormValue("subject_id")
	etype := r.FormValue("evidence_type")
	if etype == "" {
		etype = "other"
	}
	if _, ok := hEvidenceTypes[etype]; !ok {
		return errf(http.StatusBadRequest, "invalid_evidence_type", "unknown evidence_type")
	}
	notes, until := strings.TrimSpace(r.FormValue("notes")), r.FormValue("valid_until")
	if len(notes) > 1000 {
		return errf(http.StatusBadRequest, "too_long", "notes ≤ 1000 characters")
	}
	if until != "" && !validDate(until) {
		return errf(http.StatusBadRequest, "invalid_date", "valid_until must be YYYY-MM-DD")
	}
	key, loc, _, e := s.hEvidenceSubject(a, typ, subj)
	if e != nil {
		return e
	}
	if loc != "" && !a.inScope(loc) {
		return errOutOfScope
	}
	list, err := s.repo.ListRecordEvidence(a.Org.ID)
	if err != nil {
		return repoErr(err)
	}
	ver := 1
	var prev []RecordEvidence
	for _, x := range list {
		if x.SubjectType == typ && x.SubjectKey == key {
			if x.Version >= ver {
				ver = x.Version + 1
			}
			if !x.Superseded {
				prev = append(prev, x)
			}
		}
	}
	ev := RecordEvidence{ID: newID("evd_"), OrgID: a.Org.ID, SubjectType: typ, SubjectKey: key, LocationID: loc, Version: ver,
		FileName: sanitizeName(hdr.Filename), ContentType: hEvidenceKinds[kind], Kind: kind, Size: int64(len(data)), SHA256: sha256Hex(data),
		EvidenceType: etype, Notes: notes, ValidUntil: until, ScanResult: "clean: type " + kind + " verified, no active content", UploadedBy: a.User.Name, UploadedAt: s.now()}
	if err := s.hPutEvidenceBytes(a.Org.ID, ev.ID, data); err != nil {
		return errf(http.StatusInternalServerError, "storage", "the file could not be stored").withCause(err)
	}
	if err := s.repo.PutRecordEvidence(ev); err != nil {
		return repoErr(err)
	}
	for _, p := range prev { // a replacement keeps the older versions, marked superseded
		p.Superseded = true
		_ = s.repo.PutRecordEvidence(p)
	}
	writeJSON(w, http.StatusCreated, ev)
	return nil
}

func (s *Server) hScopedEvidence(a *authCtx) ([]RecordEvidence, *apiError) {
	list, err := s.repo.ListRecordEvidence(a.Org.ID)
	if err != nil {
		return nil, repoErr(err)
	}
	out := []RecordEvidence{}
	for _, x := range list {
		if x.LocationID == "" || a.inScope(x.LocationID) {
			out = append(out, x)
		}
	}
	return out, nil
}

func (s *Server) hHandleListEvidence(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	limit, offset, e := hPageParams(r)
	if e != nil {
		return e
	}
	list, e := s.hScopedEvidence(a)
	if e != nil {
		return e
	}
	page, next := hPage(list, limit, offset)
	writeJSON(w, http.StatusOK, map[string]any{"items": page, "next_offset": next, "total": len(list), "types": hEvidenceTypes, "allowed": []string{"pdf", "png", "jpg", "xlsx", "docx"}, "max_bytes": hEvidenceMaxBytes})
	return nil
}

func (s *Server) hHandleDownloadEvidence(w http.ResponseWriter, r *http.Request, p params, a *authCtx) *apiError {
	ev, err := s.repo.RecordEvidence(a.Org.ID, p["id"])
	if err != nil || (ev.LocationID != "" && !a.inScope(ev.LocationID)) {
		return errNotFoundAPI
	}
	data, err := s.hEvidenceBytes(ev)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			return errNotFoundAPI
		}
		return errf(http.StatusInternalServerError, "integrity", "the stored file failed its integrity check")
	}
	w.Header().Set("Content-Type", ev.ContentType)
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, strings.ReplaceAll(ev.FileName, `"`, "")))
	w.Header().Set("X-Content-SHA256", ev.SHA256)
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(data)
	return nil
}

// ---------- vault ----------

func (s *Server) hHandleVault(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	dss, err := s.repo.ListDatasets(a.Org.ID)
	if err != nil {
		return repoErr(err)
	}
	bundles, err := s.repo.ListBundles(a.Org.ID)
	if err != nil {
		return repoErr(err)
	}
	locks := map[string]FinalPackLock{}
	if ls, err := s.repo.ListFinalPackLocks(a.Org.ID); err == nil {
		for _, l := range ls {
			locks[l.BundleID] = l
		}
	}
	uploads := []map[string]any{}
	for i := len(dss) - 1; i >= 0; i-- {
		d := dss[i]
		if a.scoped() { // the list carries the employees, so no per-dataset load
			in := false
			for _, e := range d.Employees {
				if a.inScope(e.LocationID) {
					in = true
				}
			}
			if !in {
				continue
			}
		}
		mapping := d.Provenance
		if mapping == "" {
			mapping = map[string]string{"sample": "Synthetic demo dataset (no mapping)", "upload": "Records input template (fixed columns, no mapping)"}[d.Origin]
		}
		lineage := []map[string]any{}
		for _, b := range bundles {
			if b.Request.DatasetID != d.ID || !bundleInScope(a, b) {
				continue
			}
			items := []map[string]any{}
			for _, it := range b.Items {
				items = append(items, map[string]any{"n": it.N, "form_code": it.FormCode, "title": it.Title, "location_name": it.LocationName, "period": it.Period,
					"status": it.Status, "pdf_sha256": it.PDFSHA256, "missing_count": it.MissingCount})
			}
			bl := map[string]any{"bundle_id": b.ID, "status": b.Status, "created_at": b.CreatedAt, "zip_sha256": b.ZipSHA256, "items": items,
				"period_from": b.Request.PeriodFrom, "period_to": b.Request.PeriodTo, "not_rendered": len(b.Skipped)}
			if l, ok := locks[b.ID]; ok {
				bl["locked"] = l
			}
			lineage = append(lineage, bl)
		}
		uploads = append(uploads, map[string]any{"dataset_id": d.ID, "name": d.Name, "origin": d.Origin, "source_hash": d.SourceHash,
			"parse_status": "parsed", "periods": d.Periods, "employee_count": len(d.Employees), "created_at": d.CreatedAt, "parent_id": d.ParentID,
			"mapping_version": mapping, "bundles": lineage})
	}
	evs, e := s.hScopedEvidence(a)
	if e != nil {
		return e
	}
	writeJSON(w, http.StatusOK, map[string]any{"uploads": uploads, "evidence": evs,
		"note": "Raw uploads are parsed into datasets when accepted; rejected uploads are not stored. Hashes are SHA-256 of the stored bytes."})
	return nil
}

// ---------- records workspace ----------

type hRecordRow struct {
	Item       ScopeItem       `json:"item"`
	Status     string          `json:"evidence_status"` // missing | uploaded | expiring | expired
	Latest     *RecordEvidence `json:"latest,omitempty"`
	Versions   int             `json:"versions"`
	Effective  string          `json:"effective_status"`
	NextReview string          `json:"next_review,omitempty"`
}

func (s *Server) hRecordRows(a *authCtx) ([]hRecordRow, ScopeVersion, bool, *apiError) {
	v, ok, e := s.hLatestScope(a)
	if e != nil || !ok {
		return nil, v, ok, e
	}
	evs, e := s.hScopedEvidence(a)
	if e != nil {
		return nil, v, ok, e
	}
	ovr := s.hActiveOverrides(a.Org.ID)
	today := s.now().Format("2006-01-02")
	soon := s.now().AddDate(0, 0, 30).Format("2006-01-02")
	rows := []hRecordRow{}
	for _, it := range v.Items {
		if it.ItemType != "record" || !a.inScope(it.LocationID) || (it.Status != "applicable" && it.Status != "insufficient_evidence") {
			continue
		}
		row := hRecordRow{Item: it, Status: "missing", Effective: it.Status}
		if o, ok := ovr[it.Key]; ok {
			row.Effective = map[string]string{"hold": "held", "exclude": "excluded"}[o.Action]
		}
		for i := range evs {
			x := evs[i]
			if x.SubjectType != "record" || x.SubjectKey != it.Key {
				continue
			}
			row.Versions++
			if !x.Superseded && (row.Latest == nil || x.Version > row.Latest.Version) {
				row.Latest = &x
			}
		}
		if row.Latest != nil {
			row.Status = "uploaded"
			if u := row.Latest.ValidUntil; u != "" {
				row.NextReview = u
				switch {
				case u < today:
					row.Status = "expired"
				case u <= soon:
					row.Status = "expiring"
				}
			}
		}
		rows = append(rows, row)
	}
	return rows, v, true, nil
}

func (s *Server) hHandleRecords(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	rows, v, ok, e := s.hRecordRows(a)
	if e != nil {
		return e
	}
	if !ok {
		writeJSON(w, http.StatusOK, map[string]any{"version": nil, "items": []any{}, "counts": map[string]int{}})
		return nil
	}
	counts := map[string]int{}
	for _, x := range rows {
		counts[x.Status]++
	}
	writeJSON(w, http.StatusOK, map[string]any{"version": hVersionMeta(v), "items": rows, "counts": counts, "types": hEvidenceTypes})
	return nil
}

type hZip struct {
	zw   *zip.Writer
	mod  time.Time
	size int64
	used map[string]bool
}

func (z *hZip) add(name string, data []byte) error {
	base := name
	for i := 2; z.used[strings.ToLower(name)]; i++ {
		ext := path.Ext(base)
		name = strings.TrimSuffix(base, ext) + fmt.Sprintf(" (%d)", i) + ext
	}
	z.used[strings.ToLower(name)] = true
	z.size += int64(len(data))
	if z.size > hExportMaxBytes {
		return errors.New("the binder is larger than the export limit; narrow the scope")
	}
	w, err := z.zw.CreateHeader(&zip.FileHeader{Name: name, Method: zip.Deflate, Modified: z.mod})
	if err != nil {
		return err
	}
	_, err = w.Write(data)
	return err
}

func (s *Server) hRecordsIntoZip(a *authCtx, z *hZip, prefix string, locs map[string]bool) ([][]string, error) {
	rows, _, ok, e := s.hRecordRows(a)
	if e != nil {
		return nil, errors.New(e.Msg)
	}
	index := [][]string{{"location", "act", "record", "evidence_status", "version", "file", "sha256", "uploaded_at", "valid_until"}}
	if !ok {
		return index, nil
	}
	for _, row := range rows {
		if len(locs) > 0 && !locs[row.Item.LocationID] {
			continue
		}
		act := row.Item.Act
		if act == "" {
			act = strings.ToUpper(row.Item.ActCode)
		}
		dir := prefix + sanitizeName(row.Item.LocationName) + "/" + sanitizeName(act) + "/" + sanitizeName(row.Item.Name)
		if row.Latest == nil {
			index = append(index, []string{row.Item.LocationName, act, row.Item.Name, "missing", "", "", "", "", ""})
			continue
		}
		data, err := s.hEvidenceBytes(*row.Latest)
		if err != nil {
			return nil, err
		}
		file := dir + "/v" + itoaH(row.Latest.Version) + " " + row.Latest.FileName
		if err := z.add(file, data); err != nil {
			return nil, err
		}
		index = append(index, []string{row.Item.LocationName, act, row.Item.Name, row.Status, itoaH(row.Latest.Version), file, row.Latest.SHA256,
			row.Latest.UploadedAt.Format(time.RFC3339), row.Latest.ValidUntil})
	}
	return index, nil
}

func itoaH(n int) string { return strconv.Itoa(n) }

func hCSV(rows [][]string) []byte {
	var b bytes.Buffer
	cw := csv.NewWriter(&b)
	for _, r := range rows {
		x := make([]string, len(r))
		for i := range r {
			x[i] = csvSafe(r[i])
		}
		_ = cw.Write(x)
	}
	cw.Flush()
	return b.Bytes()
}

func (s *Server) hLocFilter(a *authCtx, ids []string) (map[string]bool, *apiError) {
	out := map[string]bool{}
	for _, id := range ids {
		if id == "" {
			continue
		}
		if !a.inScope(id) {
			return nil, errOutOfScope
		}
		out[id] = true
	}
	return out, nil
}

func (s *Server) hHandleRecordsBinder(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	locs, e := s.hLocFilter(a, strings.Split(r.URL.Query().Get("location_ids"), ","))
	if e != nil {
		return e
	}
	var buf bytes.Buffer
	z := &hZip{zw: zip.NewWriter(&buf), mod: s.now(), used: map[string]bool{}}
	index, err := s.hRecordsIntoZip(a, z, "", locs)
	if err != nil {
		return errf(http.StatusUnprocessableEntity, "binder_failed", "%s", err.Error())
	}
	if err := z.add("index.csv", hCSV(index)); err != nil {
		return errf(http.StatusInternalServerError, "binder_failed", "the binder could not be assembled")
	}
	_ = z.add("README.txt", []byte("Records binder — maintain-only records and their latest evidence, by Location/Act/Record.\nindex.csv lists every record, including those with no evidence yet (status missing), with SHA-256 of each file.\nPrepared from client uploads; not legally certified.\n"))
	if err := z.zw.Close(); err != nil {
		return errf(http.StatusInternalServerError, "binder_failed", "the binder could not be assembled")
	}
	w.Header().Set("Content-Type", "application/zip")
	w.Header().Set("Content-Disposition", `attachment; filename="records-binder.zip"`)
	w.Header().Set("X-Content-SHA256", sha256Hex(buf.Bytes()))
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(buf.Bytes())
	return nil
}

// ---------- packs, versions and locks ----------

// hPackKey groups bundles that are the same pack (same request scope), so a
// regenerated pack becomes the next version of it.
func hPackKey(b Bundle) string {
	rq := b.Request
	l := append([]string(nil), rq.LocationIDs...)
	ac := append([]string(nil), rq.ActCodes...)
	fm := append([]string(nil), rq.FormatIDs...)
	z := append([]string(nil), rq.Zones...)
	sort.Strings(l)
	sort.Strings(ac)
	sort.Strings(fm)
	sort.Strings(z)
	k := strings.Join([]string{rq.PeriodFrom, rq.PeriodTo, rq.Inspection, strings.Join(l, ","), strings.Join(ac, ","), strings.Join(fm, ","), strings.Join(z, ",")}, "|")
	return sha256Hex([]byte(k))[:16]
}

type hPack struct {
	Bundle    Bundle
	Key       string
	Version   int
	Versions  int
	Lock      *FinalPackLock
	Name      string
	Locations int
	Acts      int
	Skipped   int
	Excepts   int
}

func (s *Server) hPacks(a *authCtx) ([]hPack, *apiError) {
	bs, err := s.repo.ListBundles(a.Org.ID)
	if err != nil {
		return nil, repoErr(err)
	}
	locks := map[string]FinalPackLock{}
	if ls, err := s.repo.ListFinalPackLocks(a.Org.ID); err == nil {
		for _, l := range ls {
			locks[l.BundleID] = l
		}
	}
	sort.SliceStable(bs, func(i, j int) bool {
		if !bs[i].CreatedAt.Equal(bs[j].CreatedAt) {
			return bs[i].CreatedAt.Before(bs[j].CreatedAt)
		}
		return bs[i].ID < bs[j].ID
	})
	seq, total := map[string]int{}, map[string]int{}
	for _, b := range bs {
		total[hPackKey(b)]++
	}
	org, _ := s.repo.Org(a.Org.ID)
	common := strings.ReplaceAll(sanitizeName(org.Name), " ", "")
	if len(common) > 24 {
		common = common[:24]
	}
	out := []hPack{}
	for _, b := range bs {
		k := hPackKey(b)
		seq[k]++
		if !bundleInScope(a, b) {
			continue
		}
		p := hPack{Bundle: b, Key: k, Version: seq[k], Versions: total[k], Skipped: len(b.Skipped)}
		if l, ok := locks[b.ID]; ok {
			p.Lock = &l
			p.Version = l.Version // bound at lock time
		}
		loc, act := map[string]bool{}, map[string]bool{}
		for _, it := range b.Items {
			loc[it.LocationID], act[it.ActCode] = true, true
			if it.Status == "failed" || it.MissingCount > 0 {
				p.Excepts++
			}
		}
		p.Locations, p.Acts = len(loc), len(act)
		kind := "Registers"
		if b.Request.Inspection != "" {
			kind = strings.ToUpper(b.Request.Inspection) + "-Registers"
		}
		p.Name = fmt.Sprintf("%s_%s_%s", common, b.Request.PeriodFrom, kind)
		if b.Request.PeriodTo != b.Request.PeriodFrom {
			p.Name = fmt.Sprintf("%s_%s_to_%s_%s", common, b.Request.PeriodFrom, b.Request.PeriodTo, kind)
		}
		out = append(out, p)
	}
	return out, nil
}

func hPackView(p hPack) map[string]any {
	status := "draft"
	switch {
	case p.Lock != nil:
		status = "locked"
	case p.Bundle.Status == "done" || p.Bundle.Status == "partial":
		status = "generated"
	case p.Bundle.Status == "failed":
		status = "failed"
	}
	return map[string]any{"bundle_id": p.Bundle.ID, "pack_name": p.Name, "pack_key": p.Key, "version": p.Version, "versions": p.Versions,
		"status": status, "bundle_status": p.Bundle.Status, "period_from": p.Bundle.Request.PeriodFrom, "period_to": p.Bundle.Request.PeriodTo,
		"locations": p.Locations, "acts": p.Acts, "generated": p.Bundle.Done, "skipped": p.Skipped, "exceptions": p.Excepts,
		"created_at": p.Bundle.CreatedAt, "finished_at": p.Bundle.FinishedAt, "zip_sha256": p.Bundle.ZipSHA256, "lock": p.Lock}
}

func (s *Server) hHandlePacks(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	ps, e := s.hPacks(a)
	if e != nil {
		return e
	}
	out := []map[string]any{}
	for i := len(ps) - 1; i >= 0; i-- {
		out = append(out, hPackView(ps[i]))
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": out, "can_lock": a.can("pack.lock")})
	return nil
}

// hLockIntact re-reads the stored ZIP and compares it with the hash bound at
// lock time.
func (s *Server) hLockIntact(l FinalPackLock) bool {
	data, err := s.arts.Get(l.OrgID, "bundles/"+l.BundleID+".zip")
	return err == nil && sha256Hex(data) == l.ZipSHA256
}

func (s *Server) hHandleGetLock(w http.ResponseWriter, r *http.Request, p params, a *authCtx) *apiError {
	b, err := s.repo.Bundle(a.Org.ID, p["id"])
	if err != nil || !bundleInScope(a, b) {
		return errNotFoundAPI
	}
	l, err := s.repo.FinalPackLock(a.Org.ID, b.ID)
	if err != nil {
		writeJSON(w, http.StatusOK, map[string]any{"locked": false})
		return nil
	}
	writeJSON(w, http.StatusOK, map[string]any{"locked": true, "lock": l, "intact": s.hLockIntact(l) && b.ZipSHA256 == l.ZipSHA256})
	return nil
}

func (s *Server) hHandleLockPack(w http.ResponseWriter, r *http.Request, p params, a *authCtx) *apiError {
	var in struct {
		Confirm bool   `json:"confirm"`
		Comment string `json:"comment"`
	}
	if e := decodeJSON(r, &in); e != nil {
		return e
	}
	in.Comment = strings.TrimSpace(in.Comment)
	if !in.Confirm {
		return errf(http.StatusBadRequest, "confirm_required", "Confirmation checkbox required.")
	}
	if in.Comment == "" || len(in.Comment) > 1000 {
		return errf(http.StatusBadRequest, "comment_required", "a comment is required (at most 1000 characters)")
	}
	ps, e := s.hPacks(a)
	if e != nil {
		return e
	}
	var pk *hPack
	for i := range ps {
		if ps[i].Bundle.ID == p["id"] {
			pk = &ps[i]
		}
	}
	if pk == nil {
		return errNotFoundAPI
	}
	b := pk.Bundle
	if pk.Lock != nil {
		return errf(http.StatusConflict, "already_locked", "this pack version is locked and immutable; regenerate to create a new version")
	}
	if (b.Status != "done" && b.Status != "partial") || b.ZipSHA256 == "" {
		return errf(http.StatusConflict, "not_generated", "only a generated pack can be locked (status %s)", b.Status)
	}
	data, err := s.arts.Get(b.OrgID, "bundles/"+b.ID+".zip")
	if err != nil || sha256Hex(data) != b.ZipSHA256 {
		return errf(http.StatusInternalServerError, "integrity", "the stored pack failed its integrity check; it cannot be locked")
	}
	l := FinalPackLock{BundleID: b.ID, OrgID: a.Org.ID, ZipSHA256: b.ZipSHA256, ManifestSHA: bundleManifestHash(b), PackKey: pk.Key, Version: pk.Version,
		LockedBy: a.User.ID, LockedName: a.User.Name, LockedAt: s.now(), Comment: in.Comment}
	if err := s.repo.LockFinalPack(l); err != nil {
		if errors.Is(err, ErrConflict) {
			return errf(http.StatusConflict, "already_locked", "this pack version is already locked")
		}
		return repoErr(err)
	}
	s.auditSystem(a.Org.ID, "pack.lock", b.ID, fmt.Sprintf("version %d, zip %s, by %s: %s", pk.Version, b.ZipSHA256[:16], a.User.ID, in.Comment))
	writeJSON(w, http.StatusCreated, l)
	return nil
}

// ---------- register viewer binder tree ----------

func (s *Server) hHandleBinderTree(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	q := r.URL.Query()
	period, locF := q.Get("period"), q.Get("location_id")
	if period != "" && !validPeriod(period) {
		return errf(http.StatusBadRequest, "invalid_period", "period must be YYYY-MM")
	}
	ps, e := s.hPacks(a)
	if e != nil {
		return e
	}
	// scope metadata per format id
	meta := map[string]ScopeItem{}
	if v, ok, _ := s.hLatestScope(a); ok {
		for _, it := range v.Items {
			if it.FormatID != "" {
				meta[it.LocationID+"|"+it.FormatID] = it
			}
		}
	}
	type reg struct {
		BundleID   string         `json:"bundle_id"`
		N          int            `json:"n"`
		FormatID   string         `json:"format_id"`
		FormCode   string         `json:"form_code"`
		Title      string         `json:"title"`
		Status     string         `json:"status"` // generated | blocked | skipped
		Pages      int            `json:"pages"`
		Missing    map[string]int `json:"missing_by_binding,omitempty"`
		MissingN   int            `json:"missing_count"`
		PDFSHA     string         `json:"pdf_sha256,omitempty"`
		Reason     string         `json:"reason,omitempty"`
		Regime     string         `json:"regime,omitempty"`
		PackVer    int            `json:"pack_version"`
		Locked     bool           `json:"locked"`
		Frequency  string         `json:"frequency,omitempty"`
		Retention  string         `json:"retention,omitempty"`
		Maintained string         `json:"maintained_by,omitempty"`
		Domains    []string       `json:"data_domains,omitempty"`
		StateScope string         `json:"state_scope,omitempty"`
	}
	locNames := map[string]string{}
	if ls, err := s.repo.ListLocations(a.Org.ID); err == nil {
		for _, l := range ls {
			locNames[l.ID] = l.Name
		}
	}
	tree := map[string]map[string]map[string][]reg{} // period → location → act
	locName := map[string]string{}
	seen := map[string]bool{} // newest version wins per period/location/format
	for i := len(ps) - 1; i >= 0; i-- {
		pk := ps[i]
		b := pk.Bundle
		add := func(per, loc, lname, act string, rg reg) {
			if (period != "" && per != period) || (locF != "" && loc != locF) || !a.inScope(loc) {
				return
			}
			k := per + "|" + loc + "|" + rg.FormatID
			if seen[k] {
				return
			}
			seen[k] = true
			if m, ok := meta[loc+"|"+rg.FormatID]; ok {
				rg.Frequency, rg.Retention, rg.Maintained, rg.Domains, rg.StateScope = m.Frequency, m.Retention, m.MaintainedBy, m.Domains, m.StateScope
			}
			locName[loc] = lname
			if tree[per] == nil {
				tree[per] = map[string]map[string][]reg{}
			}
			if tree[per][loc] == nil {
				tree[per][loc] = map[string][]reg{}
			}
			tree[per][loc][act] = append(tree[per][loc][act], rg)
		}
		for _, it := range b.Items {
			st := "generated"
			if it.Status == "failed" {
				st = "blocked"
			} else if it.Status != "done" {
				continue
			}
			add(it.Period, it.LocationID, it.LocationName, it.ActCode, reg{BundleID: b.ID, N: it.N, FormatID: it.FormatID, FormCode: it.FormCode, Title: it.Title,
				Status: st, Pages: it.Pages, Missing: it.MissingByBinding, MissingN: it.MissingCount, PDFSHA: it.PDFSHA256, Reason: it.Error, Regime: it.Regime,
				PackVer: pk.Version, Locked: pk.Lock != nil})
		}
		for _, sk := range b.Skipped {
			fm, _ := s.lib.Get(sk.FormatID)
			act := fm.ActCode
			if act == "" {
				act = "other"
			}
			add(sk.Period, sk.LocationID, locNames[sk.LocationID], act, reg{BundleID: b.ID, FormatID: sk.FormatID, FormCode: fm.FormCode,
				Title: fm.Title, Status: "skipped", Reason: sk.State + ": " + sk.Reason, PackVer: pk.Version, Locked: pk.Lock != nil})
		}
	}
	periods := sortedKeys(tree)
	sort.Sort(sort.Reverse(sort.StringSlice(periods)))
	out := []map[string]any{}
	for _, per := range periods {
		locs := []map[string]any{}
		for _, loc := range sortedKeys(tree[per]) {
			acts := []map[string]any{}
			gen, blk := 0, 0
			for _, act := range sortedKeys(tree[per][loc]) {
				regs := tree[per][loc][act]
				sort.Slice(regs, func(i, j int) bool { return regs[i].FormCode < regs[j].FormCode })
				for _, x := range regs {
					switch x.Status {
					case "generated":
						gen++
					default:
						blk++
					}
				}
				acts = append(acts, map[string]any{"act_code": act, "registers": regs})
			}
			locs = append(locs, map[string]any{"location_id": loc, "location_name": locName[loc], "generated": gen, "blocked": blk, "acts": acts})
		}
		out = append(out, map[string]any{"period": per, "locations": locs})
	}
	writeJSON(w, http.StatusOK, map[string]any{"periods": out})
	return nil
}

// ---------- binder export centre ----------

func (s *Server) hCharged(orgID, id string) bool {
	if _, ents, err := s.effectiveTier(orgID); err == nil && len(ents) > 0 {
		return true
	}
	sub, err := s.repo.Subscription(orgID)
	return err == nil && contains(sub.ChargedBundles, id)
}

func (s *Server) hHandleBinderExport(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	q := r.URL.Query()
	var in struct {
		PeriodFrom, PeriodTo string
		LocationIDs, Include []string // include: registers | returns | records
	}
	in.PeriodFrom, in.PeriodTo = q.Get("period_from"), q.Get("period_to")
	actCode := strings.TrimSpace(q.Get("act_code"))
	stateName := strings.TrimSpace(q.Get("state"))
	if stateName != "" {
		st, ok := canonicalState(stateName)
		if !ok {
			return errf(http.StatusBadRequest, "invalid_state", "state must be a state or union territory")
		}
		stateName = st
	}
	for _, x := range strings.Split(q.Get("location_ids"), ",") {
		if x != "" {
			in.LocationIDs = append(in.LocationIDs, x)
		}
	}
	for _, x := range strings.Split(q.Get("include"), ",") {
		if x != "" {
			in.Include = append(in.Include, x)
		}
	}
	if !validPeriod(in.PeriodFrom) || !validPeriod(in.PeriodTo) || in.PeriodTo < in.PeriodFrom || monthsBetween(in.PeriodFrom, in.PeriodTo) > 36 {
		return errf(http.StatusBadRequest, "invalid_period", "period_from ≤ period_to, YYYY-MM, at most 36 months")
	}
	if len(in.Include) == 0 {
		return errf(http.StatusBadRequest, "include_required", "choose registers, returns and/or records")
	}
	for _, x := range in.Include {
		if x != "registers" && x != "returns" && x != "records" {
			return errf(http.StatusBadRequest, "invalid_include", "include must be registers, returns or records")
		}
	}
	locs, e := s.hLocFilter(a, in.LocationIDs)
	if e != nil {
		return e
	}
	var stateIDs map[string]bool
	if stateName != "" {
		all, err := s.repo.ListLocations(a.Org.ID)
		if err != nil {
			return repoErr(err)
		}
		stateIDs = map[string]bool{}
		for _, l := range all {
			if l.State == stateName && a.inScope(l.ID) {
				stateIDs[l.ID] = true
			}
		}
	}
	inLoc := func(id string) bool {
		if !a.inScope(id) || (len(locs) > 0 && !locs[id]) {
			return false
		}
		return stateIDs == nil || stateIDs[id]
	}
	inPer := func(p string) bool { return p >= in.PeriodFrom && p <= in.PeriodTo }
	var buf bytes.Buffer
	z := &hZip{zw: zip.NewWriter(&buf), mod: s.now(), used: map[string]bool{}}
	manifest := [][]string{{"section", "location", "act", "period", "item", "file", "sha256", "note"}}
	var notes []string
	if contains(in.Include, "registers") {
		ps, e := s.hPacks(a)
		if e != nil {
			return e
		}
		taken := map[string]bool{}
		// locked versions first, then the newest
		sort.SliceStable(ps, func(i, j int) bool {
			if (ps[i].Lock != nil) != (ps[j].Lock != nil) {
				return ps[i].Lock != nil
			}
			return ps[i].Bundle.CreatedAt.After(ps[j].Bundle.CreatedAt)
		})
		for _, pk := range ps {
			b := pk.Bundle
			if b.Status != "done" && b.Status != "partial" {
				continue
			}
			relevant := false
			for _, it := range b.Items {
				if it.Status == "done" && inLoc(it.LocationID) && inPer(it.Period) {
					relevant = true
				}
			}
			if !relevant {
				continue
			}
			if !s.hCharged(a.Org.ID, b.ID) {
				notes = append(notes, fmt.Sprintf("Bundle %s not included: download it once from the repository first (trial allowance)", b.ID))
				continue
			}
			if _, ae := s.requireApprovedDownload(a, b); ae != nil {
				notes = append(notes, fmt.Sprintf("Bundle %s not included: %s", b.ID, ae.Msg))
				continue
			}
			for _, it := range b.Items {
				k := it.Period + "|" + it.LocationID + "|" + it.FormatID
				if it.Status != "done" || !inLoc(it.LocationID) || !inPer(it.Period) || taken[k] {
					continue
				}
				if actCode != "" && !strings.EqualFold(it.ActCode, actCode) {
					continue
				}
				pdf, err := s.arts.Get(b.OrgID, itemArtifact(b.ID, it.N, "pdf"))
				if err != nil || sha256Hex(pdf) != it.PDFSHA256 {
					notes = append(notes, fmt.Sprintf("Bundle %s item %d failed its integrity check and was left out", b.ID, it.N))
					continue
				}
				taken[k] = true
				file := "Registers/" + it.PDFPath
				if err := z.add(file, pdf); err != nil {
					return errf(http.StatusUnprocessableEntity, "too_large", "%s", err.Error())
				}
				note := fmt.Sprintf("pack v%d", pk.Version)
				if pk.Lock != nil {
					note += " locked " + pk.Lock.LockedAt.Format("2006-01-02")
				}
				manifest = append(manifest, []string{"register", it.LocationName, it.ActCode, it.Period, it.FormCode + " " + it.Title, file, it.PDFSHA256, note})
			}
		}
	}
	if contains(in.Include, "returns") {
		items, _, e := s.calendar(a.Org.ID, in.PeriodFrom, in.PeriodTo)
		if e != nil {
			return e
		}
		rows := [][]string{{"location", "obligation", "period", "due_date", "status", "reference", "note", "generated_file", "sha256"}}
		for _, it := range items {
			if !inLoc(it.LocationID) {
				continue
			}
			if actCode != "" && !strings.EqualFold(it.ActCode, actCode) {
				continue
			}
			row := []string{it.LocationName, it.Obligation, it.Period, it.DueDate, it.Status, it.Reference, it.Note, "", ""}
			if g, err := s.loadGeneration(a.Org.ID, it.ID); err == nil && s.hCharged(a.Org.ID, g.GenerationID) {
				for _, f := range g.Result.Files {
					data, err := s.arts.Get(a.Org.ID, returnArtifact(a.Org.ID, g.ReturnID, g.GenerationID, f.Name))
					if err != nil || sha256Hex(data) != f.SHA256 {
						continue
					}
					file := "Returns/" + sanitizeName(it.LocationName) + "/" + it.Period + "/" + sanitizeName(f.Name)
					if err := z.add(file, data); err != nil {
						return errf(http.StatusUnprocessableEntity, "too_large", "%s", err.Error())
					}
					row[7], row[8] = file, f.SHA256
					manifest = append(manifest, []string{"return", it.LocationName, it.ActCode, it.Period, it.Obligation, file, f.SHA256, it.Status})
				}
			}
			// filing evidence uploaded against the return as a task attachment is in Records
			rows = append(rows, row)
		}
		if err := z.add("Returns/returns-status.csv", hCSV(rows)); err != nil {
			return errf(http.StatusUnprocessableEntity, "too_large", "%s", err.Error())
		}
	}
	if contains(in.Include, "records") {
		index, err := s.hRecordsIntoZip(a, z, "Records/", locs)
		if err != nil {
			return errf(http.StatusUnprocessableEntity, "binder_failed", "%s", err.Error())
		}
		if err := z.add("Records/index.csv", hCSV(index)); err != nil {
			return errf(http.StatusUnprocessableEntity, "too_large", "%s", err.Error())
		}
	}
	readme := fmt.Sprintf("Binder export %s to %s — sections: %s\nmanifest.csv lists every file with its SHA-256. Locked pack versions are preferred over newer drafts.\nPrepared from client data; not legally certified; Records does not file returns.\n",
		in.PeriodFrom, in.PeriodTo, strings.Join(in.Include, ", "))
	if actCode != "" {
		readme += "Act filter: " + actCode + ". Records evidence is not split by Act.\n"
	}
	if stateName != "" {
		readme += "State filter: " + stateName + ".\n"
	}
	for _, n := range notes {
		readme += "NOTE: " + n + "\n"
	}
	_ = z.add("manifest.csv", hCSV(manifest))
	_ = z.add("README.txt", []byte(readme))
	if err := z.zw.Close(); err != nil {
		return errf(http.StatusInternalServerError, "binder_failed", "the binder could not be assembled")
	}
	w.Header().Set("Content-Type", "application/zip")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="binder-%s-%s.zip"`, in.PeriodFrom, in.PeriodTo))
	w.Header().Set("X-Content-SHA256", sha256Hex(buf.Bytes()))
	w.Header().Set("X-Records-Files", strconv.Itoa(len(manifest)-1))
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(buf.Bytes())
	return nil
}

var _ workforce.Applicability
