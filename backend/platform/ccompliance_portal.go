// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

// Contractor portal (workstream Y): monthly documents per engagement.
//
//	GET  /api/v2/cc/portal/contracts?period=         cc.portal  the caller's engagements with each item's state
//	POST /api/v2/cc/contracts/{id}/documents         cc.portal  multipart: file, period, item_key and the item's fields
//	GET  /api/v2/cc/documents/{id}/download          cc.read
//	POST /api/v2/cc/documents/{id}/review            cc.review  principal employer: accept | reject with a note
//	POST /api/v2/cc/contracts/{id}/invite            cc.invite  create or extend an invited contractor_user
//
// Uploads go through workstream H's evidence rules (hDetectKind: allowlist,
// magic bytes, active content, macro and external-link rejection, size cap)
// and H's byte store with its sha256 integrity check. An invited
// contractor_user sees and uploads only for the contracts on its access
// list; every lookup is inside the caller's own tenant, so another tenant's
// contract or document is never found.

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"
)

const ccContractorUserRole = "contractor_user"

func (s *Server) registerCCPortalRoutes() {
	rt := s.router
	rt.addCap("GET", "/cc/portal/contracts", "cc.portal", s.handleCCPortalContracts)
	rt.addCap("POST", "/cc/contracts/{id}/documents", "cc.portal", s.handleCCUpload)
	rt.addCap("GET", "/cc/documents/{id}/download", "cc.read", s.handleCCDownload)
	rt.addCap("POST", "/cc/contracts/{id}/invite", "cc.invite", s.handleCCInvite)
}

func (s *Server) ccAccessFor(orgID, userID string) []string {
	st, err := s.ccStore()
	if err != nil {
		return nil
	}
	var out []string
	st.read(func(x *ccState) { out = append(out, x.Access[ccAccessKey(orgID, userID)].ContractIDs...) })
	return out
}

// ccContract finds a contract the caller may see, or 404.
func (s *Server) ccContract(a *authCtx, id string) (Contract, *apiError) {
	c, e := s.contractFromPath(a, id)
	if e != nil {
		return c, e
	}
	if len(s.ccVisible(a, []Contract{c})) == 0 {
		return c, errNotFoundAPI
	}
	return c, nil
}

func (s *Server) handleCCPortalContracts(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	if e := s.requireContractor(a); e != nil {
		return e
	}
	period, e := s.ccPeriod(r)
	if e != nil {
		return e
	}
	d, err := s.ccLoad(a.Org.ID)
	if err != nil {
		return repoErr(err)
	}
	out := []CCContractStatus{}
	for _, c := range s.ccVisible(a, d.contracts) {
		if ccActive(c, period) {
			out = append(out, s.ccStatus(a.Org.ID, d, c, period))
		}
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].LocationName+out[i].WorkOrder < out[j].LocationName+out[j].WorkOrder
	})
	writeJSON(w, http.StatusOK, map[string]any{"period": period, "items": out, "checklist": d.set.Checklist,
		"allowed": []string{"pdf", "png", "jpg", "xlsx", "docx"}, "max_bytes": hEvidenceMaxBytes})
	return nil
}

// ccReadUpload reads and scans the multipart file with H's evidence rules.
func ccReadUpload(w http.ResponseWriter, r *http.Request) (name string, data []byte, kind string, e *apiError) {
	r.Body = http.MaxBytesReader(w, r.Body, hEvidenceMaxBytes+64<<10)
	if err := r.ParseMultipartForm(1 << 20); err != nil {
		var mbe *http.MaxBytesError
		if errors.As(err, &mbe) {
			return "", nil, "", errf(http.StatusRequestEntityTooLarge, "too_large", "the file is larger than %d MB", hEvidenceMaxBytes>>20)
		}
		return "", nil, "", errf(http.StatusBadRequest, "invalid_upload", "send the file as multipart/form-data")
	}
	f, hdr, err := r.FormFile("file")
	if err != nil {
		return "", nil, "", errf(http.StatusBadRequest, "file_required", "a file is required")
	}
	defer f.Close()
	data, err = io.ReadAll(io.LimitReader(f, hEvidenceMaxBytes+1))
	switch {
	case err != nil:
		return "", nil, "", errf(http.StatusBadRequest, "invalid_upload", "the file could not be read")
	case len(data) > hEvidenceMaxBytes:
		return "", nil, "", errf(http.StatusRequestEntityTooLarge, "too_large", "the file is larger than %d MB", hEvidenceMaxBytes>>20)
	case len(data) == 0:
		return "", nil, "", errf(http.StatusBadRequest, "file_required", "the file is empty")
	}
	kind, kerr := hDetectKind(hdr.Filename, data)
	if kerr != nil {
		return "", nil, "", errf(http.StatusUnprocessableEntity, "rejected_file", "%s", kerr.Error())
	}
	return hdr.Filename, data, kind, nil
}

// ccUploadFields validates what the uploader states for an item.
func ccUploadFields(r *http.Request, it CCChecklistItem, doc *CCDocument) []string {
	var errs []string
	v := func(k string) string { return strings.TrimSpace(r.FormValue(k)) }
	doc.Reference, doc.Notes = v("reference"), v("notes")
	if utf8.RuneCountInString(doc.Reference) > 80 || utf8.RuneCountInString(doc.Notes) > 1000 {
		errs = append(errs, "reference ≤ 80 and notes ≤ 1000 characters")
	}
	if t, ok := cleanText(doc.Reference, 80); ok {
		doc.Reference = t
	} else {
		errs = append(errs, "reference must be plain text")
	}
	if t, ok := cleanText(doc.Notes, 1000); ok {
		doc.Notes = t
	} else {
		errs = append(errs, "notes must be plain text")
	}
	if hc := v("headcount"); hc != "" {
		n, err := strconv.Atoi(hc)
		if err != nil || n < 1 || n > 100000 {
			errs = append(errs, "headcount must be a whole number from 1 to 100000")
		}
		doc.Headcount = n
	}
	switch it.Fields {
	case "amount_paid":
		doc.Amount, doc.PaidOn = v("amount"), v("paid_on")
		if ccStatPart[it.Key] != "" {
			doc.Amount = "" // read from the statutory file, never typed
		} else if p, err := parseMoney(doc.Amount); err != nil || p <= 0 {
			errs = append(errs, "amount is required (rupees, up to 2 decimals)")
		}
		if !validDate(doc.PaidOn) {
			errs = append(errs, "paid_on is required (YYYY-MM-DD)")
		}
	case "validity":
		doc.ValidFrom, doc.ValidTo = v("valid_from"), v("valid_to")
		if !validDate(doc.ValidTo) || (doc.ValidFrom != "" && !validDate(doc.ValidFrom)) {
			errs = append(errs, "valid_to is required and valid_from optional (YYYY-MM-DD)")
		} else if doc.ValidFrom != "" && doc.ValidFrom > doc.ValidTo {
			errs = append(errs, "valid_from must not be after valid_to")
		}
	case "headcount":
		if doc.Headcount == 0 {
			errs = append(errs, "headcount is required")
		}
	}
	return errs
}

func (s *Server) handleCCUpload(w http.ResponseWriter, r *http.Request, p params, a *authCtx) *apiError {
	c, e := s.ccContract(a, p["id"])
	if e != nil {
		return e
	}
	name, data, kind, e := ccReadUpload(w, r)
	if e != nil {
		return e
	}
	defer r.MultipartForm.RemoveAll()
	period, key := r.FormValue("period"), r.FormValue("item_key")
	if !validPeriod(period) {
		return errf(http.StatusBadRequest, "invalid_period", "period must be YYYY-MM")
	}
	if !ccActive(c, period) {
		return errf(http.StatusUnprocessableEntity, "outside_contract", "the contract does not run in %s", period)
	}
	set := s.ccSettingsFor(a.Org.ID)
	var it *CCChecklistItem
	for i := range set.Checklist {
		if set.Checklist[i].Key == key {
			it = &set.Checklist[i]
		}
	}
	if it == nil || !it.Enabled || !ccApplies(*it, c) {
		return errf(http.StatusBadRequest, "invalid_item", "item_key is not on this contract's checklist")
	}
	doc := CCDocument{ID: newID("ccd_"), OrgID: a.Org.ID, ContractID: c.ID, Period: period, ItemKey: key, FileName: sanitizeName(name), Kind: kind,
		ContentType: hEvidenceKinds[kind], Size: int64(len(data)), SHA256: sha256Hex(data), ScanResult: "clean: type " + kind + " verified, no active content",
		UploadedBy: a.User.Name, UploadedAt: s.now(), Review: "pending"}
	if errs := ccUploadFields(r, *it, &doc); len(errs) > 0 {
		return &apiError{Status: http.StatusBadRequest, Code: "validation", Msg: strings.Join(errs, "; "), Extra: map[string]any{"errors": errs}}
	}
	if part := ccStatPart[key]; part != "" {
		sf, errs := s.ccReadStatPart(r, part, period, s.uploadLimits(a.Org.ID)) // workstream U: the organisation's caps (D-028)
		if len(errs) > 0 {
			return &apiError{Status: http.StatusUnprocessableEntity, Code: "invalid_statutory_file", Msg: strings.Join(ccFirst(errs, 5), "; "), Extra: map[string]any{"errors": errs}}
		}
		doc.Statutory = sf
		if sf.TotalEE+sf.TotalER > 0 {
			doc.Amount = fmtMoney(sf.TotalEE + sf.TotalER)
		}
		// keep the original file too, so a document review gets it without a second upload
		if raw := ccStatBytes(r, part); raw != nil && sha256Hex(raw) == sf.SHA256 {
			doc.StatutoryFileID = newID("ccs_")
			if err := s.hPutEvidenceBytes(a.Org.ID, doc.StatutoryFileID, raw); err != nil {
				return errf(http.StatusInternalServerError, "storage", "the statutory file could not be stored")
			}
		}
	}
	if err := s.hPutEvidenceBytes(a.Org.ID, doc.ID, data); err != nil {
		return errf(http.StatusInternalServerError, "storage", "the file could not be stored")
	}
	st, err := s.ccStore()
	if err != nil {
		return repoErr(err)
	}
	err = st.mutate(func(x *ccState) error {
		doc.Version = 1
		for id, o := range x.Documents {
			if o.OrgID == a.Org.ID && o.ContractID == c.ID && o.ItemKey == key && o.Period == period {
				if o.Version >= doc.Version {
					doc.Version = o.Version + 1
				}
				if !o.Superseded {
					o.Superseded = true // a replacement keeps the older version
					x.Documents[id] = o
				}
			}
		}
		x.Documents[doc.ID] = doc
		return nil
	})
	if err != nil {
		return repoErr(err)
	}
	s.auditSystem(a.Org.ID, "cc.document.upload", doc.ID, fmt.Sprintf("%s %s %s v%d", c.ID, period, key, doc.Version))
	writeJSON(w, http.StatusCreated, doc)
	return nil
}

// ccStatPart names the multipart field carrying the statutory file whose
// figures a challan's amount is read from.
var ccStatPart = map[string]string{"pf_challan": "ecr", "esi_challan": "esic_file"}

// ccStatBytes re-reads the statutory file part of an upload (nil if absent).
func ccStatBytes(r *http.Request, part string) []byte {
	f, _, err := r.FormFile(part)
	if err != nil {
		return nil
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, ccStatMaxBytes+1))
	if err != nil || len(b) > ccStatMaxBytes {
		return nil
	}
	return b
}

// ccStatFileBytes returns a document's original ECR or ESIC file.
func (s *Server) ccStatFileBytes(d CCDocument) ([]byte, bool) {
	if d.StatutoryFileID == "" || d.Statutory == nil {
		return nil, false
	}
	b, err := s.hEvidenceBytes(RecordEvidence{ID: d.StatutoryFileID, OrgID: d.OrgID, SHA256: d.Statutory.SHA256})
	return b, err == nil
}

// ccReadStatPart reads and parses the statutory file of a challan upload.
func (s *Server) ccReadStatPart(r *http.Request, part, period string, lim ...xlsxLimitSet) (*CCStatFile, []string) {
	f, hdr, err := r.FormFile(part)
	if err != nil {
		if part == "ecr" {
			return nil, []string{"attach the EPFO ECR 2.0 text file as 'ecr' (amounts are read from it)"}
		}
		return nil, []string{"attach the ESIC monthly contribution file as 'esic_file' (.xlsx or .csv)"}
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, ccStatMaxBytes+1))
	if err != nil {
		return nil, []string{"the statutory file could not be read"}
	}
	if part == "ecr" {
		return ccParseECR(hdr.Filename, b)
	}
	at := ccMonthEnd(period)
	ee, er, ok := s.ccESIRates(at)
	if !ok {
		at = ""
	}
	return ccParseESIC(hdr.Filename, b, ee, er, at, lim...)
}

func (s *Server) ccDocFor(a *authCtx, id string) (CCDocument, *apiError) {
	st, err := s.ccStore()
	if err != nil {
		return CCDocument{}, repoErr(err)
	}
	var d CCDocument
	var ok bool
	st.read(func(x *ccState) { d, ok = x.Documents[id] })
	if !ok || d.OrgID != a.Org.ID {
		return d, errNotFoundAPI
	}
	if _, e := s.ccContract(a, d.ContractID); e != nil {
		return d, errNotFoundAPI
	}
	return d, nil
}

func (s *Server) handleCCDownload(w http.ResponseWriter, _ *http.Request, p params, a *authCtx) *apiError {
	d, e := s.ccDocFor(a, p["id"])
	if e != nil {
		return e
	}
	return s.ccServeDoc(w, d)
}

// ccServeDoc sends a document's bytes after the integrity check.
func (s *Server) ccServeDoc(w http.ResponseWriter, d CCDocument) *apiError {
	if d.StatementOnly {
		return errf(http.StatusNotFound, "no_file", "only the details of this document were loaded; the file has not been uploaded")
	}
	data, err := s.hEvidenceBytes(ccDocBytesRef(d))
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			return errNotFoundAPI
		}
		return errf(http.StatusInternalServerError, "integrity", "the stored file failed its integrity check")
	}
	w.Header().Set("Content-Type", d.ContentType)
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, strings.ReplaceAll(d.FileName, `"`, "")))
	w.Header().Set("X-Content-SHA256", d.SHA256)
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(data)
	return nil
}

func (s *Server) handleCCReview(w http.ResponseWriter, r *http.Request, p params, a *authCtx) *apiError {
	return s.ccReviewDoc(w, r, a, func() (CCDocument, *apiError) { return s.ccDocFor(a, p["id"]) })
}

// ccReviewDoc records the principal employer's decision on a document.
func (s *Server) ccReviewDoc(w http.ResponseWriter, r *http.Request, a *authCtx, find func() (CCDocument, *apiError)) *apiError {
	var req struct {
		Decision string `json:"decision"`
		Note     string `json:"note"`
	}
	if e := decodeJSON(r, &req); e != nil {
		return e
	}
	if req.Decision != "accept" && req.Decision != "reject" {
		return errf(http.StatusBadRequest, "invalid_decision", "decision must be accept or reject")
	}
	note, ok := cleanText(req.Note, 500)
	if !ok || (req.Decision == "reject" && note == "") {
		return errf(http.StatusBadRequest, "note_required", "a plain-text note (max 500 characters) is required to reject")
	}
	d, e := find()
	if e != nil {
		return e
	}
	st, err := s.ccStore()
	if err != nil {
		return repoErr(err)
	}
	now := s.now()
	d.Review, d.ReviewNote, d.ReviewedBy, d.ReviewedAt = map[string]string{"accept": "accepted", "reject": "rejected"}[req.Decision], note, a.User.Name+" ("+a.Org.Name+")", &now
	if err := st.mutate(func(x *ccState) error { x.Documents[d.ID] = d; return nil }); err != nil {
		return repoErr(err)
	}
	if d.OrgID != a.Org.ID {
		s.auditSystem(d.OrgID, "cc.document.review", d.ID, d.Review+" by principal employer "+a.Org.Name)
	}
	writeJSON(w, http.StatusOK, d)
	return nil
}

// handleCCInvite creates an invited contractor_user limited to this
// contract, or adds the contract to an existing contractor_user's list.
func (s *Server) handleCCInvite(w http.ResponseWriter, r *http.Request, p params, a *authCtx) *apiError {
	c, e := s.ccContract(a, p["id"])
	if e != nil {
		return e
	}
	var req struct {
		Email           string `json:"email"`
		Name            string `json:"name"`
		InitialPassword string `json:"initial_password"`
	}
	if e := decodeJSON(r, &req); e != nil {
		return e
	}
	email, ok := normaliseEmail(req.Email)
	if !ok {
		return errf(http.StatusBadRequest, "invalid_email", "a valid email is required")
	}
	u, err := s.repo.UserByEmail(email)
	created := false
	switch {
	case err == nil && (u.OrgID != a.Org.ID || u.Role != ccContractorUserRole):
		return errf(http.StatusConflict, "email_taken", "this email belongs to another account; invite a different address")
	case errors.Is(err, ErrNotFound):
		name, ok := cleanText(req.Name, 120)
		if !ok || name == "" {
			return errf(http.StatusBadRequest, "invalid_name", "name is required (max 120 characters)")
		}
		if utf8.RuneCountInString(req.InitialPassword) < minPasswordLen || len(req.InitialPassword) > maxPasswordLen {
			return errf(http.StatusBadRequest, "weak_password", "initial_password must be %d to %d characters", minPasswordLen, maxPasswordLen)
		}
		ph, err := hashPassword(req.InitialPassword)
		if err != nil {
			return errf(http.StatusInternalServerError, "internal", "could not hash password")
		}
		u = User{ID: newID("usr_"), OrgID: a.Org.ID, Name: name, Email: email, PasswordHash: ph, CreatedAt: s.now(), Role: ccContractorUserRole}
		if err := s.repo.PutUser(u); err != nil {
			return repoErr(err)
		}
		created = true
	case err != nil:
		return repoErr(err)
	}
	st, err := s.ccStore()
	if err != nil {
		return repoErr(err)
	}
	var acc CCAccess
	err = st.mutate(func(x *ccState) error {
		k := ccAccessKey(a.Org.ID, u.ID)
		acc = x.Access[k]
		acc.OrgID, acc.UserID, acc.InvitedBy, acc.UpdatedAt = a.Org.ID, u.ID, a.User.ID, s.now()
		if !contains(acc.ContractIDs, c.ID) {
			acc.ContractIDs = append(acc.ContractIDs, c.ID)
		}
		x.Access[k] = acc
		return nil
	})
	if err != nil {
		return repoErr(err)
	}
	status := http.StatusOK
	if created {
		status = http.StatusCreated
	}
	writeJSON(w, status, map[string]any{"user_id": u.ID, "email": u.Email, "role": ccContractorUserRole, "contract_ids": acc.ContractIDs, "created": created})
	return nil
}
