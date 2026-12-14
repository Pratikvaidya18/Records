// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

// Owner sitemap CL-RET-02..04 (phase 2, workstream C): the return workspace
// of one calendar item (filing details, evidence, mark filed, reopen,
// verify), the returns evidence vault (acknowledgements and challans,
// searchable) and the returns summary dashboard.
//
// Filing is recorded by the user; Records does not file returns. "Mark as
// filed" needs the filing date and an acknowledgement file (the evidence
// rule of every return in this build); a reviewer (approval.decide) marks
// the evidence verified, which records the item as acknowledged in the
// calendar. Evidence files are stored under DATA_DIR/return-evidence and are
// never charged.

import (
	"bytes"
	"fmt"
	"io"
	"net/http"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"interim-registers/workforce"
)

// ReturnEvidence is one uploaded proof of filing.
type ReturnEvidence struct {
	ID          string    `json:"id"`
	Kind        string    `json:"kind"` // acknowledgement | challan | email | prepared_return
	Name        string    `json:"name"`
	ContentType string    `json:"content_type"`
	Size        int       `json:"size"`
	SHA256      string    `json:"sha256"`
	UploadedBy  string    `json:"uploaded_by"`
	UploadedAt  time.Time `json:"uploaded_at"`
}

// ReturnFiling is the filing record of one return item.
type ReturnFiling struct {
	OrgID      string           `json:"org_id"`
	ReturnID   string           `json:"return_id"`
	LocationID string           `json:"location_id"`
	Period     string           `json:"period"`
	Obligation string           `json:"obligation"`
	DueDate    string           `json:"due_date"`
	ActCode    string           `json:"act_code"`
	State      string           `json:"state"` // draft | ready | filed | verified
	FilingDate string           `json:"filing_date,omitempty"`
	FiledByID  string           `json:"filed_by_id,omitempty"`
	FiledBy    string           `json:"filed_by,omitempty"`
	Reference  string           `json:"reference,omitempty"`
	Notes      string           `json:"notes,omitempty"`
	Evidence   []ReturnEvidence `json:"evidence"`
	History    []CaseEvent      `json:"history"`
	VerifiedBy string           `json:"verified_by,omitempty"`
	UpdatedAt  time.Time        `json:"updated_at"`
}

var (
	rwEvidenceKinds = map[string]string{"acknowledgement": "Acknowledgment PDF", "challan": "Challan / payment proof", "email": "Email confirmation", "prepared_return": "Prepared return file"}
	rwStateLabels   = map[string]string{"draft": "Draft", "ready": "Ready to file", "filed": "Filed", "verified": "Evidence verified"}
)

const rwMaxEvidence = 10 << 20

func rwKey(orgID, retID string) string { return orgID + "|" + retID }

func (s *Server) rwFiling(orgID, retID string) (ReturnFiling, bool) {
	var f ReturnFiling
	ok := false
	s.repo.ServiceRead(func(st *serviceState) { f, ok = st.Filings[rwKey(orgID, retID)] })
	return f, ok
}

// rwStatus is the owner's workflow status of an item.
func rwStatus(it workforce.ReturnDue, f ReturnFiling, has bool, today string) string {
	switch {
	case has && f.State == "verified":
		return "Evidence verified"
	case has && f.State == "filed" && !rwHasAck(f):
		return "Evidence pending"
	case has && f.State == "filed", it.Status == "filed" || it.Status == "acknowledged":
		return "Filed"
	case it.DueDate < today:
		return "Overdue"
	case has && f.State == "ready":
		return "Ready to file"
	case has:
		return "In progress"
	}
	return "Not started"
}

func rwHasAck(f ReturnFiling) bool {
	for _, e := range f.Evidence {
		if e.Kind == "acknowledgement" {
			return true
		}
	}
	return false
}

// rwEvidenceArtifact is the ArtifactStore name of an evidence upload: the
// same relative path as rwEvidencePath, so older disk copies stay readable.
func rwEvidenceArtifact(orgID, evID, ext string) (string, error) {
	if !validOrgID(orgID) || !validID(evID) {
		return "", fmt.Errorf("platform: invalid evidence id")
	}
	return "return-evidence/" + orgID + "/" + evID + ext, nil
}

func (s *Server) rwEvidencePath(orgID, evID, ext string) (string, error) {
	if !validOrgID(orgID) || !validID(evID) {
		return "", fmt.Errorf("platform: invalid evidence id")
	}
	return filepath.Join(filepath.Clean(s.cfg.DataDir), "return-evidence", orgID, evID+ext), nil
}

func rwSniff(b []byte) (string, string, bool) {
	switch {
	case bytes.HasPrefix(b, []byte("%PDF-")):
		return "application/pdf", ".pdf", true
	case bytes.HasPrefix(b, []byte("\x89PNG\r\n\x1a\n")):
		return "image/png", ".png", true
	case bytes.HasPrefix(b, []byte{0xFF, 0xD8, 0xFF}):
		return "image/jpeg", ".jpg", true
	case bytes.HasPrefix(b, []byte("PK\x03\x04")):
		return "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet", ".xlsx", true
	}
	return "", "", false
}

func (s *Server) rwView(a *authCtx, it workforce.ReturnDue) map[string]any {
	f, has := s.rwFiling(a.Org.ID, it.ID)
	today := s.now().Format("2006-01-02")
	view := map[string]any{"return": it, "status": rwStatus(it, f, has, today), "evidence_required": true,
		"note": "Generated or prepared files are drafts for filing on the portal. Records does not file returns; record the filing here with its acknowledgement."}
	if has {
		view["filing"] = f
		view["state_label"] = rwStateLabels[f.State]
	} else {
		view["filing"] = nil
		view["state_label"] = "Draft"
	}
	// inputs checklist: what the dataset holds for the item
	checks := []map[string]any{}
	list, err := s.repo.ListDatasets(a.Org.ID)
	ds, found := workforce.Dataset{}, false
	if err == nil {
		ds, found = defaultReturnDataset(list, it.LocationID, it.Period)
	}
	if found {
		emp, att, earn := 0, 0, 0
		for _, m := range ds.Months {
			if m.LocationID == it.LocationID && m.Period == it.Period {
				emp++
				if len(m.Attendance) > 0 || m.DaysWorked != "" {
					att++
				}
				if m.Gross != "" {
					earn++
				}
			}
		}
		checks = append(checks, map[string]any{"domain": "Employee", "ok": emp > 0, "detail": fmt.Sprintf("%d month records for %s at this location in “%s”", emp, it.Period, ds.Name)},
			map[string]any{"domain": "Earnings", "ok": earn > 0 && earn == emp, "detail": fmt.Sprintf("%d of %d records carry gross wages", earn, emp)},
			map[string]any{"domain": "Attendance", "ok": att > 0 && att == emp, "detail": fmt.Sprintf("%d of %d records carry attendance or days worked", att, emp)})
	} else {
		checks = append(checks, map[string]any{"domain": "Employee", "ok": false, "detail": "No dataset holds data for this location yet: upload its employees and wages. Another location's data is not used."})
	}
	view["inputs"] = checks
	// generation and workbench links
	if s.retgen != nil {
		if k, ok := s.retgen.RuleKey(it); ok && s.retgen.Supports(k) {
			view["generator"] = k
		} else {
			view["generator"] = "statement"
		}
	}
	forms := []string{}
	if strings.HasPrefix(it.FormatNote, "pack format(s): ") {
		if _, all, _, e := s.wbEngine(); e == nil {
			for _, id := range strings.Split(strings.TrimPrefix(it.FormatNote, "pack format(s): "), ",") {
				id = strings.TrimSpace(id)
				if f, ok := all[id]; ok && f.Supported {
					forms = append(forms, id)
				}
			}
		}
	}
	if it.Origin == "returns_master" {
		if _, all, _, e := s.wbEngine(); e == nil {
			supported := map[string]bool{}
			for id, f := range all {
				supported[id] = f.Supported
			}
			forms = s.rwMasterWorkbenchForms(it, supported)
		}
	}
	view["workbench_forms"] = forms
	view["reference"] = s.rwReferenceFor(it)
	return view
}

func (s *Server) handleRWGet(w http.ResponseWriter, r *http.Request, p params, a *authCtx) *apiError {
	it, e := s.findReturn(a, p["id"])
	if e != nil {
		return e
	}
	if it == nil {
		return errNotFoundAPI
	}
	writeJSON(w, http.StatusOK, s.rwView(a, *it))
	return nil
}

// PUT /returns/{id}/filing {action: save|ready|mark_filed|reopen|verify, filing_date, filed_by_id, reference, notes}
func (s *Server) handleRWFiling(w http.ResponseWriter, r *http.Request, p params, a *authCtx) *apiError {
	return s.rwApply(w, r, p, a, false)
}

// POST /returns/{id}/verify {notes}: a reviewer verifies the filing evidence.
func (s *Server) handleRWVerify(w http.ResponseWriter, r *http.Request, p params, a *authCtx) *apiError {
	return s.rwApply(w, r, p, a, true)
}

func (s *Server) rwApply(w http.ResponseWriter, r *http.Request, p params, a *authCtx, verify bool) *apiError {
	var in struct {
		Action     string `json:"action"`
		FilingDate string `json:"filing_date"`
		FiledByID  string `json:"filed_by_id"`
		Reference  string `json:"reference"`
		Notes      string `json:"notes"`
	}
	if e := decodeJSON(r, &in); e != nil {
		return e
	}
	if verify {
		in = struct {
			Action     string `json:"action"`
			FilingDate string `json:"filing_date"`
			FiledByID  string `json:"filed_by_id"`
			Reference  string `json:"reference"`
			Notes      string `json:"notes"`
		}{Action: "verify"}
	} else if in.Action == "verify" {
		return errf(http.StatusUnprocessableEntity, "validation_failed", "evidence is verified with POST /returns/{id}/verify")
	}
	it, e := s.findReturn(a, p["id"])
	if e != nil {
		return e
	}
	if it == nil {
		return errNotFoundAPI
	}
	ref, ok1 := cleanText(in.Reference, 120)
	notes, ok2 := cleanText(in.Notes, 1000)
	fields := map[string]string{}
	if !ok1 {
		fields["reference"] = "At most 120 characters on one line."
	}
	if !ok2 {
		fields["notes"] = "At most 1000 characters on one line."
	}
	if in.FilingDate != "" {
		fd, err := time.Parse("2006-01-02", in.FilingDate)
		if err != nil {
			fields["filing_date"] = "Use a real date."
		} else if fd.After(s.now()) {
			fields["filing_date"] = "The filing date cannot be in the future."
		}
	}
	filedBy := ""
	if in.FiledByID != "" {
		u, err := s.repo.UserByID(in.FiledByID)
		if err != nil || u.OrgID != a.Org.ID {
			fields["filed_by_id"] = "Choose a member of this organisation."
		} else {
			filedBy = svcDisplayName(u)
		}
	}
	if len(fields) > 0 {
		return &apiError{Status: http.StatusUnprocessableEntity, Code: "validation_failed", Msg: "check the highlighted fields", Extra: map[string]any{"fields": fields}}
	}
	var out ReturnFiling
	var apiErr *apiError
	err := s.repo.ServiceMutate(func(st *serviceState) error {
		k := rwKey(a.Org.ID, it.ID)
		f, ok := st.Filings[k]
		if !ok {
			f = ReturnFiling{OrgID: a.Org.ID, ReturnID: it.ID, State: "draft", Evidence: []ReturnEvidence{}, History: []CaseEvent{}}
		}
		f.LocationID, f.Period, f.Obligation, f.DueDate, f.ActCode = it.LocationID, it.Period, it.Obligation, it.DueDate, it.ActCode
		if f.State == "filed" || f.State == "verified" {
			if in.Action != "reopen" && in.Action != "verify" {
				apiErr = errf(http.StatusConflict, "already_filed", "the return is marked filed; reopen it to change the filing details")
				return apiErr
			}
		}
		if in.Action != "verify" && in.Action != "reopen" {
			f.FilingDate, f.Reference, f.Notes = in.FilingDate, ref, notes
			if in.FiledByID != "" {
				f.FiledByID, f.FiledBy = in.FiledByID, filedBy
			}
		}
		text := ""
		switch in.Action {
		case "save":
			text = "Saved the filing details"
		case "ready":
			f.State, text = "ready", "Marked ready to file"
		case "mark_filed":
			switch {
			case f.FilingDate == "":
				apiErr = &apiError{Status: http.StatusUnprocessableEntity, Code: "filing_date_required", Msg: "Filing date is required."}
			case !rwHasAck(f):
				apiErr = &apiError{Status: http.StatusUnprocessableEntity, Code: "acknowledgement_required", Msg: "Acknowledgment PDF is required before marking as filed."}
			}
			if apiErr != nil {
				return apiErr
			}
			if f.FiledBy == "" {
				f.FiledByID, f.FiledBy = a.User.ID, svcDisplayName(a.User)
			}
			f.State, text = "filed", "Marked as filed on "+f.FilingDate
		case "reopen":
			if f.State != "filed" && f.State != "verified" {
				apiErr = errf(http.StatusConflict, "not_filed", "only a filed return can be reopened")
				return apiErr
			}
			f.State, f.VerifiedBy, text = "draft", "", "Reopened"
		case "verify":
			if f.State != "filed" {
				apiErr = errf(http.StatusConflict, "not_filed", "mark the return filed before verifying its evidence")
				return apiErr
			}
			if f.FiledByID == a.User.ID {
				apiErr = errf(http.StatusConflict, "checker_required", "the evidence must be verified by someone other than the person who filed")
				return apiErr
			}
			f.State, f.VerifiedBy, text = "verified", svcDisplayName(a.User), "Evidence verified"
		default:
			apiErr = errf(http.StatusUnprocessableEntity, "validation_failed", "action must be save, ready, mark_filed, reopen or verify")
			return apiErr
		}
		f.History = append(f.History, CaseEvent{ID: newID("evt_"), At: s.now(), Kind: in.Action, Side: "client", ActorID: a.User.ID, ActorName: svcDisplayName(a.User), Text: text})
		f.UpdatedAt = s.now()
		st.Filings[k] = f
		out = f
		return nil
	})
	if apiErr != nil {
		return apiErr
	}
	if err != nil {
		return repoErr(err)
	}
	// The calendar status follows the filing record.
	status := map[string]string{"draft": "due", "ready": "prepared", "filed": "filed", "verified": "acknowledged"}[out.State]
	if status != "" {
		if err := s.repo.PutReturnStatus(ReturnStatus{ID: it.ID, OrgID: a.Org.ID, Status: status, Reference: out.Reference, Note: out.Notes, UpdatedBy: a.User.ID, UpdatedAt: s.now()}); err != nil {
			return repoErr(err)
		}
	}
	it2, _ := s.findReturn(a, it.ID)
	if it2 == nil {
		it2 = it
	}
	writeJSON(w, http.StatusOK, s.rwView(a, *it2))
	return nil
}

// POST /returns/{id}/evidence (multipart: kind, file)
func (s *Server) handleRWUpload(w http.ResponseWriter, r *http.Request, p params, a *authCtx) *apiError {
	it, e := s.findReturn(a, p["id"])
	if e != nil {
		return e
	}
	if it == nil {
		return errNotFoundAPI
	}
	r.Body = http.MaxBytesReader(w, r.Body, rwMaxEvidence+64<<10)
	if err := r.ParseMultipartForm(1 << 20); err != nil {
		return errf(http.StatusBadRequest, "bad_upload", "send multipart form data with kind and file (at most 10 MB)")
	}
	kind := r.FormValue("kind")
	if _, ok := rwEvidenceKinds[kind]; !ok {
		return errf(http.StatusUnprocessableEntity, "validation_failed", "kind must be acknowledgement, challan, email or prepared_return")
	}
	file, hdr, err := r.FormFile("file")
	if err != nil {
		return errf(http.StatusUnprocessableEntity, "file_required", "Evidence file required.")
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, rwMaxEvidence+1))
	if err != nil || len(data) == 0 || len(data) > rwMaxEvidence {
		return errf(http.StatusUnprocessableEntity, "bad_file", "the file must be 1 byte to 10 MB")
	}
	ct, ext, ok := rwSniff(data)
	if !ok {
		return errf(http.StatusUnsupportedMediaType, "unsupported_file", "upload a PDF, PNG, JPEG or XLSX file")
	}
	name := wbFileNameRe.ReplaceAllString(filepath.Base(hdr.Filename), "_")
	if name == "" || len(name) > 120 {
		name = kind + ext
	}
	ev := ReturnEvidence{ID: newID("evd_"), Kind: kind, Name: name, ContentType: ct, Size: len(data), SHA256: sha256Hex(data), UploadedBy: svcDisplayName(a.User), UploadedAt: s.now()}
	evName, err := rwEvidenceArtifact(a.Org.ID, ev.ID, ext)
	if err != nil {
		return storageErr(err)
	}
	if _, err := s.arts.Put(a.Org.ID, evName, data); err != nil {
		return storageErr(err)
	}
	var apiErr *apiError
	err = s.repo.ServiceMutate(func(st *serviceState) error {
		k := rwKey(a.Org.ID, it.ID)
		f, ok := st.Filings[k]
		if !ok {
			f = ReturnFiling{OrgID: a.Org.ID, ReturnID: it.ID, State: "draft", Evidence: []ReturnEvidence{}, History: []CaseEvent{}}
		}
		if len(f.Evidence) >= 30 {
			apiErr = errf(http.StatusConflict, "too_many_files", "at most 30 evidence files per return")
			return apiErr
		}
		f.LocationID, f.Period, f.Obligation, f.DueDate, f.ActCode = it.LocationID, it.Period, it.Obligation, it.DueDate, it.ActCode
		f.Evidence = append(f.Evidence, ev)
		f.History = append(f.History, CaseEvent{ID: newID("evt_"), At: s.now(), Kind: "evidence", Side: "client", ActorID: a.User.ID, ActorName: svcDisplayName(a.User), Text: "Uploaded " + rwEvidenceKinds[kind] + ": " + name})
		f.UpdatedAt = s.now()
		st.Filings[k] = f
		return nil
	})
	if apiErr != nil {
		_ = s.arts.Remove(a.Org.ID, evName)
		return apiErr
	}
	if err != nil {
		_ = s.arts.Remove(a.Org.ID, evName)
		return repoErr(err)
	}
	writeJSON(w, http.StatusCreated, s.rwView(a, *it))
	return nil
}

func (s *Server) handleRWEvidenceFile(w http.ResponseWriter, r *http.Request, p params, a *authCtx) *apiError {
	f, ok := s.rwFiling(a.Org.ID, p["id"])
	if !ok || !a.inScope(f.LocationID) {
		return errNotFoundAPI
	}
	for _, ev := range f.Evidence {
		if ev.ID != p["eid"] {
			continue
		}
		ext := map[string]string{"application/pdf": ".pdf", "image/png": ".png", "image/jpeg": ".jpg"}[ev.ContentType]
		if ext == "" {
			ext = ".xlsx"
		}
		evName, err := rwEvidenceArtifact(a.Org.ID, ev.ID, ext)
		if err != nil {
			return errNotFoundAPI
		}
		data, err := s.arts.Get(a.Org.ID, evName)
		if err != nil || sha256Hex(data) != ev.SHA256 {
			return errf(http.StatusInternalServerError, "integrity", "the stored evidence file failed its integrity check")
		}
		w.Header().Set("Content-Type", ev.ContentType)
		w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, ev.Name))
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(data)
		return nil
	}
	return errNotFoundAPI
}

// GET /returns/evidence?q=&kind=&location_id= — the evidence vault (CL-RET-03).
func (s *Server) handleRWVault(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	q := r.URL.Query()
	text := strings.ToLower(strings.TrimSpace(q.Get("q")))
	names := map[string]string{}
	if locs, err := s.repo.ListLocations(a.Org.ID); err == nil {
		for _, l := range locs {
			names[l.ID] = l.Name
		}
	}
	items := []map[string]any{}
	pending := 0
	s.repo.ServiceRead(func(st *serviceState) {
		for _, f := range st.Filings {
			if f.OrgID != a.Org.ID || !a.inScope(f.LocationID) {
				continue
			}
			if q.Get("location_id") != "" && f.LocationID != q.Get("location_id") {
				continue
			}
			if f.State == "filed" && !rwHasAck(f) {
				pending++
			}
			for _, ev := range f.Evidence {
				if q.Get("kind") != "" && ev.Kind != q.Get("kind") {
					continue
				}
				hay := strings.ToLower(strings.Join([]string{ev.Name, f.Obligation, f.Reference, names[f.LocationID], f.Period, rwEvidenceKinds[ev.Kind]}, " "))
				if text != "" && !strings.Contains(hay, text) {
					continue
				}
				items = append(items, map[string]any{"id": ev.ID, "return_id": f.ReturnID, "kind": ev.Kind, "kind_label": rwEvidenceKinds[ev.Kind], "name": ev.Name,
					"size": ev.Size, "sha256": ev.SHA256, "uploaded_by": ev.UploadedBy, "uploaded_at": ev.UploadedAt, "obligation": f.Obligation,
					"location_name": names[f.LocationID], "period": f.Period, "reference": f.Reference, "filing_date": f.FilingDate, "state": f.State,
					"download_url": apiPrefix + "/returns/" + f.ReturnID + "/evidence/" + ev.ID})
			}
		}
	})
	sort.Slice(items, func(i, j int) bool {
		return items[i]["uploaded_at"].(time.Time).After(items[j]["uploaded_at"].(time.Time))
	})
	from, to, next, pe := svcPage(r, len(items))
	if pe != nil {
		return pe
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items[from:to], "next_cursor": next, "total": len(items), "filed_without_acknowledgement": pending, "kinds": rwEvidenceKinds})
	return nil
}

// GET /returns/summary?from=&to= — the returns summary dashboard (CL-RET-04).
func (s *Server) handleRWSummary(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	q := r.URL.Query()
	now := s.now()
	from, to := q.Get("from"), q.Get("to")
	if from == "" {
		from = now.AddDate(0, -3, 0).Format("2006-01")
	}
	if to == "" {
		to = now.AddDate(0, 2, 0).Format("2006-01")
	}
	if !periodParam.MatchString(from) || !periodParam.MatchString(to) || to < from || monthsBetween(from, to) > 36 {
		return errf(http.StatusBadRequest, "bad_range", "from and to must be YYYY-MM, from ≤ to, at most 36 months")
	}
	items, _, e := s.calendar(a.Org.ID, from, to)
	if e != nil {
		return e
	}
	filings := map[string]ReturnFiling{}
	s.repo.ServiceRead(func(st *serviceState) {
		for _, f := range st.Filings {
			if f.OrgID == a.Org.ID {
				filings[f.ReturnID] = f
			}
		}
	})
	today := now.Format("2006-01-02")
	counts := map[string]int{"Not started": 0, "In progress": 0, "Ready to file": 0, "Filed": 0, "Evidence pending": 0, "Evidence verified": 0, "Overdue": 0}
	type agg struct{ total, overdue, filed, pending int }
	byLoc, byAct := map[string]*agg{}, map[string]*agg{}
	overdue := []map[string]any{}
	total := 0
	for _, it := range items {
		if !a.inScope(it.LocationID) || it.PortalOnly && false {
			continue
		}
		total++
		f, has := filings[it.ID]
		st := rwStatus(it, f, has, today)
		counts[st]++
		for _, m := range []struct {
			mp  map[string]*agg
			key string
		}{{byLoc, it.LocationName}, {byAct, it.ActCode}} {
			x := m.mp[m.key]
			if x == nil {
				x = &agg{}
				m.mp[m.key] = x
			}
			x.total++
			switch st {
			case "Overdue":
				x.overdue++
			case "Filed", "Evidence verified":
				x.filed++
			case "Evidence pending":
				x.pending++
			}
		}
		if st == "Overdue" && len(overdue) < 50 {
			overdue = append(overdue, map[string]any{"id": it.ID, "obligation": it.Obligation, "location_name": it.LocationName, "period": it.Period, "due_date": it.DueDate})
		}
	}
	rows := func(m map[string]*agg) []map[string]any {
		out := []map[string]any{}
		for k, v := range m {
			out = append(out, map[string]any{"key": k, "total": v.total, "overdue": v.overdue, "filed": v.filed, "evidence_pending": v.pending})
		}
		sort.Slice(out, func(i, j int) bool { return out[i]["key"].(string) < out[j]["key"].(string) })
		return out
	}
	writeJSON(w, http.StatusOK, map[string]any{"from": from, "to": to, "total": total, "counts": counts, "by_location": rows(byLoc), "by_act": rows(byAct),
		"overdue": overdue, "note": returnsNote})
	return nil
}

func (s *Server) registerReturnWorkspaceRoutes() {
	rt := s.router
	rt.addCap("GET", "/returns/evidence", "return.read", s.handleRWVault)
	rt.addCap("GET", "/returns/summary", "return.read", s.handleRWSummary)
	rt.addCap("GET", "/returns/{id}/workspace", "return.read", s.handleRWGet)
	rt.addCap("PUT", "/returns/{id}/filing", "return.write", s.handleRWFiling)
	rt.addCap("POST", "/returns/{id}/evidence", "return.write", s.handleRWUpload)
	rt.addCap("POST", "/returns/{id}/verify", "approval.decide", s.handleRWVerify)
	rt.addCap("GET", "/returns/{id}/evidence/{eid}", "return.read", s.handleRWEvidenceFile)
}
