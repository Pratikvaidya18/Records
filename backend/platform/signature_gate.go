// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

// Signature enforcement and registers of record (owner ruling, D-025). A
// bundle cannot be locked as final or delivered until every register in it
// is signed, digitally (a signed version, bundle_sign.go) or by hand (a scan
// of the signed pages uploaded here). The organisation setting
// signing.enforcement may relax this to "warn" only through a second approver
// (a sensitive key). The latest signed copy of each register is the employer's
// register of record, kept for the organisation's retention period and listed
// with the inspection pack.

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
)

// signingEnforcementDefault is the built-in value of signing.enforcement.
// The package's tests of other flows run with "warn" (signature_gate_test.go);
// the gate's own tests set "enforce".
var signingEnforcementDefault = "enforce"

const handSignedMaxBytes = 20 << 20

// HandSigned is a register signed on paper, with the scan of its signed pages.
type HandSigned struct {
	N           int       `json:"n"`
	File        string    `json:"file"`
	ContentType string    `json:"content_type"`
	SHA256      string    `json:"sha256"`
	By          string    `json:"by"`
	At          time.Time `json:"at"`
	Signatory   string    `json:"signatory"`
	Capacity    string    `json:"capacity"`
}

func (s *Server) handSignedLoad(orgID, bundleID string) (map[int]HandSigned, error) {
	dir, err := s.signedDir(orgID, bundleID)
	if err != nil {
		return nil, err
	}
	b, err := os.ReadFile(filepath.Join(dir, "hand.json")) // #nosec G304 -- validated ids
	out := map[int]HandSigned{}
	if errors.Is(err, os.ErrNotExist) {
		return out, nil
	}
	if err != nil {
		return nil, err
	}
	return out, json.Unmarshal(b, &out)
}

// registerSignState is one register's signing state in a bundle.
type registerSignState struct {
	N        int    `json:"n"`
	FormCode string `json:"form_code"`
	Title    string `json:"title"`
	Location string `json:"location"`
	Period   string `json:"period"`
	Capacity string `json:"capacity"`
	Signed   string `json:"signed"` // digital | hand | ""
	Version  int    `json:"version,omitempty"`
}

func (s *Server) bundleSignStates(b Bundle) ([]registerSignState, error) {
	vers, err := s.signedVersions(b.OrgID, b.ID)
	if err != nil {
		return nil, err
	}
	hand, err := s.handSignedLoad(b.OrgID, b.ID)
	if err != nil {
		return nil, err
	}
	digital := map[int]int{}
	for _, v := range vers {
		for _, r := range v.Registers {
			if r.Signed {
				digital[r.N] = v.N
			}
		}
	}
	lib := s.libFor(b.OrgID)
	out := []registerSignState{}
	for _, it := range b.Items {
		if it.Status != "done" {
			continue
		}
		e, _ := lib.Get(it.FormatID)
		st := registerSignState{N: it.N, FormCode: it.FormCode, Title: it.Title, Location: it.LocationName, Period: it.Period, Capacity: signatoryFor(e).Capacity}
		switch {
		case digital[it.N] > 0:
			st.Signed, st.Version = "digital", digital[it.N]
		case hand[it.N].SHA256 != "":
			st.Signed = "hand"
		}
		out = append(out, st)
	}
	return out, nil
}

// requireSignedRegisters is the gate on lock, delivery and sharing.
func (s *Server) requireSignedRegisters(b Bundle) *apiError {
	var mode string
	s.settingDecode(b.OrgID, "signing.enforcement", &mode)
	if mode == "warn" {
		return nil
	}
	states, err := s.bundleSignStates(b)
	if err != nil {
		return repoErr(err)
	}
	var unsigned []registerSignState
	for _, st := range states {
		if st.Signed == "" {
			unsigned = append(unsigned, st)
		}
	}
	if len(unsigned) == 0 {
		return nil
	}
	return &apiError{Status: http.StatusConflict, Code: "unsigned_registers",
		Msg:   fmt.Sprintf("%d register(s) are not signed. Sign them digitally or upload the scan of the pages signed by hand before locking, delivering or sharing.", len(unsigned)),
		Extra: map[string]any{"unsigned": unsigned}}
}

func (s *Server) scopedBundle(a *authCtx, id string) (Bundle, *apiError) {
	b, err := s.repo.Bundle(a.Org.ID, id)
	if err != nil {
		return b, repoErr(err)
	}
	for _, it := range b.Items {
		if !a.inScope(it.LocationID) {
			return b, errNotFoundAPI
		}
	}
	return b, nil
}

// GET /bundles/{id}/signatures: each register's signing state and the gate.
func (s *Server) handleBundleSignatures(w http.ResponseWriter, _ *http.Request, p params, a *authCtx) *apiError {
	b, e := s.scopedBundle(a, p["id"])
	if e != nil {
		return e
	}
	states, err := s.bundleSignStates(b)
	if err != nil {
		return repoErr(err)
	}
	var mode string
	s.settingDecode(b.OrgID, "signing.enforcement", &mode)
	unsigned := 0
	for _, st := range states {
		if st.Signed == "" {
			unsigned++
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"registers": states, "unsigned": unsigned, "enforcement": mode, "blocked": unsigned > 0 && mode != "warn"})
	return nil
}

// POST /bundles/{id}/items/{n}/hand-signed: multipart "file" (PDF, PNG or JPEG
// scan of the signed pages) and "signatory" (name of the person who signed).
func (s *Server) handleHandSigned(w http.ResponseWriter, r *http.Request, p params, a *authCtx) *apiError {
	b, e := s.scopedBundle(a, p["id"])
	if e != nil {
		return e
	}
	n, err := strconv.Atoi(p["n"])
	if err != nil || n < 1 || n > len(b.Items) || b.Items[n-1].Status != "done" {
		return errNotFoundAPI
	}
	r.Body = http.MaxBytesReader(w, r.Body, handSignedMaxBytes+64<<10)
	if err := r.ParseMultipartForm(1 << 20); err != nil {
		return errf(http.StatusBadRequest, "invalid_upload", "send the scan as multipart/form-data (at most %d MB)", handSignedMaxBytes>>20)
	}
	defer r.MultipartForm.RemoveAll()
	f, _, err := r.FormFile("file")
	if err != nil {
		return errf(http.StatusBadRequest, "file_required", "upload the scan of the signed pages")
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, handSignedMaxBytes+1))
	if err != nil || len(data) == 0 || len(data) > handSignedMaxBytes {
		return errf(http.StatusRequestEntityTooLarge, "too_large", "the scan must be 1 byte to %d MB", handSignedMaxBytes>>20)
	}
	ctype, ext := "", ""
	switch {
	case bytes.HasPrefix(data, []byte("%PDF-")):
		ctype, ext = "application/pdf", "pdf"
	case bytes.HasPrefix(data, []byte("\x89PNG\r\n\x1a\n")):
		ctype, ext = "image/png", "png"
	case bytes.HasPrefix(data, []byte("\xff\xd8\xff")):
		ctype, ext = "image/jpeg", "jpg"
	default:
		return errf(http.StatusUnprocessableEntity, "rejected_file", "the scan must be a PDF, PNG or JPEG file")
	}
	signatory := strings.TrimSpace(r.FormValue("signatory"))
	if signatory == "" || len(signatory) > 120 || strings.ContainsAny(signatory, "<>") {
		return errf(http.StatusBadRequest, "signatory_required", "name the person who signed (at most 120 characters)")
	}
	it := b.Items[n-1]
	e2, _ := s.libFor(b.OrgID).Get(it.FormatID)
	bundleSignMu.Lock()
	defer bundleSignMu.Unlock()
	hand, err := s.handSignedLoad(b.OrgID, b.ID)
	if err != nil {
		return repoErr(err)
	}
	dir, _ := s.signedDir(b.OrgID, b.ID)
	if err := os.MkdirAll(filepath.Join(dir, "hand"), 0o700); err != nil {
		return repoErr(err)
	}
	name := fmt.Sprintf("hand/%d.%s", n, ext)
	if err := os.WriteFile(filepath.Join(dir, name), data, 0o600); err != nil {
		return repoErr(err)
	}
	h := HandSigned{N: n, File: name, ContentType: ctype, SHA256: sha256Hex(data), By: strings.TrimSpace(a.User.Name + " <" + a.User.Email + ">"), At: s.now(),
		Signatory: signatory, Capacity: signatoryFor(e2).Capacity}
	hand[n] = h
	hb, _ := json.MarshalIndent(hand, "", " ")
	if err := os.WriteFile(filepath.Join(dir, "hand.json"), hb, 0o600); err != nil {
		return repoErr(err)
	}
	s.auditSystem(b.OrgID, "register.hand_signed", b.ID, fmt.Sprintf("register %d signed by hand by %s as %s; scan %s", n, signatory, h.Capacity, h.SHA256[:16]))
	writeJSON(w, http.StatusCreated, h)
	return nil
}

// RegisterOfRecord is the employer's kept copy of a signed register.
type RegisterOfRecord struct {
	BundleID   string    `json:"bundle_id"`
	N          int       `json:"n"`
	FormatID   string    `json:"format_id"`
	FormCode   string    `json:"form_code"`
	Title      string    `json:"title"`
	LocationID string    `json:"location_id"`
	Location   string    `json:"location"`
	Contractor string    `json:"contractor,omitempty"`
	Period     string    `json:"period"`
	Signed     string    `json:"signed"` // digital | hand
	Signatory  string    `json:"signatory"`
	Capacity   string    `json:"capacity"`
	SignedAt   time.Time `json:"signed_at"`
	SHA256     string    `json:"sha256"`
	KeepUntil  string    `json:"keep_until"` // YYYY-MM-DD, "legal hold", or no end date
	Download   string    `json:"download"`
}

// registersOfRecord lists, per register, location, contractor and period, the
// latest signed copy across the organisation's bundles.
func (s *Server) registersOfRecord(a *authCtx) ([]RegisterOfRecord, error) {
	root := filepath.Join(s.cfg.DataDir, "signed_bundles", a.Org.ID)
	ents, err := os.ReadDir(root)
	if errors.Is(err, os.ErrNotExist) {
		return []RegisterOfRecord{}, nil
	}
	if err != nil {
		return nil, err
	}
	ret := s.retentionFor(a.Org.ID)
	keep := func(t time.Time) string {
		if ret.LegalHold {
			return "legal hold"
		}
		if ret.BundlesMonths <= 0 {
			return "no end date (no retention period set)" // the retention sweep removes nothing then either
		}
		return t.AddDate(0, ret.BundlesMonths, 0).Format("2006-01-02")
	}
	latest := map[string]RegisterOfRecord{}
	put := func(r RegisterOfRecord) {
		k := strings.Join([]string{r.FormatID, r.LocationID, strings.ToLower(r.Contractor), r.Period}, "|")
		if cur, ok := latest[k]; !ok || r.SignedAt.After(cur.SignedAt) {
			latest[k] = r
		}
	}
	for _, e := range ents {
		bid := e.Name()
		b, err := s.repo.Bundle(a.Org.ID, bid)
		if err != nil {
			continue // the bundle was removed; its signed copies stay until retention ends
		}
		items := map[int]BundleItem{}
		for _, it := range b.Items {
			items[it.N] = it
		}
		vers, _ := s.signedVersions(a.Org.ID, bid)
		for _, v := range vers {
			for _, r := range v.Registers {
				if !r.Signed || !a.inScope(r.LocationID) {
					continue
				}
				put(RegisterOfRecord{BundleID: bid, N: r.N, FormatID: r.FormatID, FormCode: r.FormCode, Title: r.Title, LocationID: r.LocationID, Location: r.Location,
					Contractor: r.Contractor, Period: r.Period, Signed: "digital", Signatory: v.Name, Capacity: r.Signatory.Capacity, SignedAt: v.CreatedAt,
					SHA256: r.SignedSHA256, KeepUntil: keep(v.CreatedAt), Download: fmt.Sprintf("/api/v2/registers-of-record/%s/%d/file?version=%d", bid, r.N, v.N)})
			}
		}
		hand, _ := s.handSignedLoad(a.Org.ID, bid)
		for n, h := range hand {
			it, ok := items[n]
			if !ok || !a.inScope(it.LocationID) {
				continue
			}
			put(RegisterOfRecord{BundleID: bid, N: n, FormatID: it.FormatID, FormCode: it.FormCode, Title: it.Title, LocationID: it.LocationID, Location: it.LocationName,
				Contractor: it.Contractor, Period: it.Period, Signed: "hand", Signatory: h.Signatory, Capacity: h.Capacity, SignedAt: h.At, SHA256: h.SHA256,
				KeepUntil: keep(h.At), Download: fmt.Sprintf("/api/v2/registers-of-record/%s/%d/file?hand=1", bid, n)})
		}
	}
	out := make([]RegisterOfRecord, 0, len(latest))
	for _, r := range latest {
		out = append(out, r)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Period != out[j].Period {
			return out[i].Period > out[j].Period
		}
		return out[i].Location+out[i].FormCode < out[j].Location+out[j].FormCode
	})
	return out, nil
}

// GET /registers-of-record?location_id=&period=
func (s *Server) handleRegistersOfRecord(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	recs, err := s.registersOfRecord(a)
	if err != nil {
		return repoErr(err)
	}
	q := r.URL.Query()
	out := []RegisterOfRecord{}
	for _, x := range recs {
		if (q.Get("location_id") == "" || x.LocationID == q.Get("location_id")) && (q.Get("period") == "" || x.Period == q.Get("period")) {
			out = append(out, x)
		}
	}
	ret := s.retentionFor(a.Org.ID)
	writeJSON(w, http.StatusOK, map[string]any{"registers": out, "retention_months": ret.BundlesMonths, "legal_hold": ret.LegalHold,
		"note": "The signed copy is the employer's register of record, kept for the retention period set under Privacy and retention."})
	return nil
}

// GET /registers-of-record/{bundle}/{n}/file?version=|hand=1
func (s *Server) handleRegisterOfRecordFile(w http.ResponseWriter, r *http.Request, p params, a *authCtx) *apiError {
	b, e := s.scopedBundle(a, p["bundle"])
	if e != nil {
		return e
	}
	n, err := strconv.Atoi(p["n"])
	if err != nil || n < 1 || n > len(b.Items) {
		return errNotFoundAPI
	}
	if r.URL.Query().Get("hand") == "1" {
		hand, err := s.handSignedLoad(b.OrgID, b.ID)
		h, ok := hand[n]
		if err != nil || !ok {
			return errNotFoundAPI
		}
		dir, _ := s.signedDir(b.OrgID, b.ID)
		data, err := os.ReadFile(filepath.Join(dir, h.File)) // #nosec G304 -- name built from validated ids
		if err != nil || sha256Hex(data) != h.SHA256 {
			return errf(http.StatusInternalServerError, "integrity", "the stored scan failed its integrity check")
		}
		w.Header().Set("Content-Type", h.ContentType)
		w.Header().Set("Content-Disposition", contentDisposition("inline", filepath.Base(h.File)))
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(data)
		return nil
	}
	_, v, data, e := s.signedVersionFor(a, b.ID, r.URL.Query().Get("version"))
	if e != nil {
		return e
	}
	files, err := zipFiles(data)
	if err != nil {
		return errf(http.StatusInternalServerError, "integrity", "stored signed pack cannot be read")
	}
	for _, reg := range v.Registers {
		if reg.N == n && reg.Signed {
			w.Header().Set("Content-Type", "application/pdf")
			w.Header().Set("Content-Disposition", contentDisposition("inline", filepath.Base(reg.Path)))
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write(files[reg.Path])
			return nil
		}
	}
	return errNotFoundAPI
}

func (s *Server) registerSignatureGateRoutes(rt *router) {
	rt.addCap("GET", "/bundles/{id}/signatures", "output.read", s.handleBundleSignatures)
	rt.addCap("POST", "/bundles/{id}/items/{n}/hand-signed", "output.sign", s.handleHandSigned)
	rt.addCap("GET", "/registers-of-record", "output.read", s.handleRegistersOfRecord)
	rt.addCap("GET", "/registers-of-record/{bundle}/{n}/file", "output.read", s.handleRegisterOfRecordFile)
}

func init() {
	settingDefs = append(settingDefs, settingDef{Key: "signing.enforcement", Area: "Printing and signing", Label: "Signature before lock, delivery and sharing",
		Description: "enforce (default): a bundle cannot be locked as final, delivered or shared until every register is signed, digitally or by hand with the scan uploaded. warn: unsigned registers are shown but do not block. Changing it needs a second approver.",
		Kind:        settingKindEditable, Class: "org_preference", Type: "text", MaxLen: 7, Default: func() any { return signingEnforcementDefault },
		Cap: settingsEditCap, OrgCap: "organization.manage", Scopes: settingsAllScopes, Sensitive: true, Decision: "D-025",
		ReadBy: "platform/signature_gate.go requireSignedRegisters (evidence.go lock, delivery.go)"})
	settingByKey["signing.enforcement"] = &settingDefs[len(settingDefs)-1]
	settingDecisions["D-025"] = "Signature enforced on every register; signed copy kept with the employer"
}
