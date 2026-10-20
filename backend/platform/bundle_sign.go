// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

// Register bundle signing (workstream O1). Each register in a finished bundle
// is signed in the capacity its form prescribes: the signature line printed
// on the form ("Signature of Employer", "Signature of Manager", "Signature of
// the Principal Employer", "Signature of Contractor") decides who signs. A
// form the signing organisation cannot sign in that capacity (a contractor's
// form signed by the principal employer, or the reverse) is left unsigned
// with the reason. Signed copies are stored as a numbered version beside the
// bundle; the bundle's own files are never changed.

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"interim-registers/signing"
	"interim-registers/statutory"
	"interim-registers/workforce"
)

// registerSignatory is the capacity a register is signed in: set in the
// register builder, else the form's own signature line, else the employer
// (statutory.SignatoryOf, D-025).
type registerSignatory = statutory.Signatory

func signatoryFor(e workforce.FormatEntry) registerSignatory { return statutory.SignatoryOf(e) }

// signableBy reports whether an organisation of this kind may sign in the
// prescribed capacity.
func signableBy(r registerSignatory, orgKind string) (bool, string) {
	switch {
	case r.Party == "contractor" && orgKind != "contractor":
		return false, "The form prescribes the contractor's signature; the contractor signs it in its own workspace."
	case r.Party == "principal_employer" && orgKind == "contractor":
		return false, "The form prescribes the principal employer's signature; the principal employer signs it."
	}
	return true, ""
}

// SignedRegister is one register in a signed version.
type SignedRegister struct {
	N          int               `json:"n"`
	Path       string            `json:"path"`
	FormatID   string            `json:"format_id"`
	LocationID string            `json:"location_id"`
	Contractor string            `json:"contractor,omitempty"`
	FormCode   string            `json:"form_code"`
	Title      string            `json:"title"`
	Location   string            `json:"location"`
	Period     string            `json:"period"`
	Signatory  registerSignatory `json:"signatory"`
	Signed     bool              `json:"signed"`
	Reason     string            `json:"reason,omitempty"`
	*signing.Result
}

// SignedBundleVersion is one signing of a bundle.
type SignedBundleVersion struct {
	N         int              `json:"n"`
	CreatedAt time.Time        `json:"created_at"`
	By        string           `json:"by"`
	Name      string           `json:"name"`
	Title     string           `json:"designation"`
	Provider  string           `json:"provider"`
	TestOnly  bool             `json:"test_only"`
	ZipSHA256 string           `json:"zip_sha256"`
	Signed    int              `json:"signed"`
	Unsigned  int              `json:"unsigned"`
	Registers []SignedRegister `json:"registers"`
}

var bundleSignMu sync.Mutex

func (s *Server) signedDir(orgID, bundleID string) (string, error) {
	if orgID == "" || bundleID == "" || strings.ContainsAny(orgID+bundleID, `/\.`) {
		return "", ErrNotFound
	}
	return filepath.Join(s.cfg.DataDir, "signed_bundles", orgID, bundleID), nil
}

func (s *Server) signedVersions(orgID, bundleID string) ([]SignedBundleVersion, error) {
	dir, err := s.signedDir(orgID, bundleID)
	if err != nil {
		return nil, err
	}
	b, err := os.ReadFile(filepath.Join(dir, "versions.json")) // #nosec G304 -- validated ids
	if errors.Is(err, os.ErrNotExist) {
		return []SignedBundleVersion{}, nil
	}
	if err != nil {
		return nil, err
	}
	var out []SignedBundleVersion
	return out, json.Unmarshal(b, &out)
}

// POST /bundles/{id}/sign
func (s *Server) handleBundleSign(w http.ResponseWriter, r *http.Request, p params, a *authCtx) *apiError {
	b, err := s.repo.Bundle(a.Org.ID, p["id"])
	if err != nil {
		return repoErr(err)
	}
	for _, it := range b.Items {
		if !a.inScope(it.LocationID) {
			return errNotFoundAPI
		}
	}
	if b.Status != "done" && b.Status != "partial" {
		return errf(http.StatusConflict, "bundle_not_ready", "bundle is %s; registers are signed when it is done", b.Status)
	}
	signer := empDocSignerFor(s) // workstream K: signing provider settings
	st := signer.Status()
	if !st.Available {
		return &apiError{Status: http.StatusConflict, Code: "signer_unavailable", Msg: st.Reason, Extra: map[string]any{"provider": st.Provider}}
	}
	org, err := s.repo.Org(b.OrgID)
	if err != nil {
		return repoErr(err)
	}
	view := s.empDocSigningStatus(b.OrgID)
	name := strings.TrimSpace(view.Name)
	if name == "" {
		name = a.User.Name
	}
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Minute)
	defer cancel()
	now := s.now()
	ver := SignedBundleVersion{CreatedAt: now, By: strings.TrimSpace(a.User.Name + " <" + a.User.Email + ">"), Name: name, Title: view.Designation, Provider: st.Provider, TestOnly: st.TestOnly, Registers: []SignedRegister{}}
	files := map[string][]byte{}
	lib := s.libFor(b.OrgID)
	for _, it := range b.Items {
		if it.Status != "done" || it.PDFSHA256 == "" {
			continue
		}
		entry, _ := lib.Get(it.FormatID)
		reg := SignedRegister{N: it.N, Path: it.PDFPath, FormatID: it.FormatID, LocationID: it.LocationID, Contractor: it.Contractor, FormCode: it.FormCode, Title: it.Title, Location: it.LocationName, Period: it.Period, Signatory: signatoryFor(entry)}
		if ok, why := signableBy(reg.Signatory, org.Kind); !ok {
			reg.Reason = why
			ver.Registers = append(ver.Registers, reg)
			ver.Unsigned++
			continue
		}
		data, err := s.arts.Get(itemArtifact(b.ID, it.N, "pdf"))
		if err != nil || sha256Hex(data) != it.PDFSHA256 {
			return errf(http.StatusInternalServerError, "integrity", "register %d failed its integrity check", it.N)
		}
		des := reg.Signatory.Capacity
		if d := strings.TrimSpace(view.Designation); d != "" {
			des = d + ", signing as " + strings.ToLower(reg.Signatory.Capacity[:1]) + reg.Signatory.Capacity[1:]
		}
		out, res, err := signing.SignPDF(ctx, data, signer, signing.Appearance{Name: name, Designation: des, Location: it.LocationName, Time: now})
		if err != nil {
			return errf(http.StatusBadGateway, "signing_failed", "register %d: %s", it.N, err.Error())
		}
		files[it.PDFPath] = out
		reg.Signed, reg.Result = true, res
		ver.Registers = append(ver.Registers, reg)
		ver.Signed++
	}
	if ver.Signed == 0 {
		return &apiError{Status: http.StatusUnprocessableEntity, Code: "nothing_to_sign", Msg: "no register in this bundle can be signed by this organisation", Extra: map[string]any{"registers": ver.Registers}}
	}
	sb, _ := json.MarshalIndent(ver.Registers, "", "  ")
	files["SIGNATURES.json"] = sb
	bundleSignMu.Lock()
	defer bundleSignMu.Unlock()
	vers, err := s.signedVersions(b.OrgID, b.ID)
	if err != nil {
		return repoErr(err)
	}
	ver.N = len(vers) + 1
	zipBytes, err := signedZip(files, now)
	if err != nil {
		return repoErr(err)
	}
	ver.ZipSHA256 = sha256Hex(zipBytes)
	dir, _ := s.signedDir(b.OrgID, b.ID)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return repoErr(err)
	}
	if err := os.WriteFile(filepath.Join(dir, fmt.Sprintf("v%d.zip", ver.N)), zipBytes, 0o600); err != nil {
		return repoErr(err)
	}
	vb, _ := json.MarshalIndent(append(vers, ver), "", " ")
	if err := os.WriteFile(filepath.Join(dir, "versions.json"), vb, 0o600); err != nil {
		return repoErr(err)
	}
	s.auditSystem(b.OrgID, "bundle.signed", b.ID, fmt.Sprintf("version %d, %d signed, %d left for another signatory, provider %s", ver.N, ver.Signed, ver.Unsigned, st.Provider))
	writeJSON(w, http.StatusOK, ver)
	return nil
}

func signedZip(files map[string][]byte, at time.Time) ([]byte, error) {
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	names := make([]string, 0, len(files))
	for n := range files {
		names = append(names, n)
	}
	sort.Strings(names)
	for _, n := range names {
		w, err := zw.CreateHeader(&zip.FileHeader{Name: n, Method: zip.Deflate, Modified: at})
		if err != nil {
			return nil, err
		}
		if _, err := w.Write(files[n]); err != nil {
			return nil, err
		}
	}
	if err := zw.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func (s *Server) signedVersionFor(a *authCtx, bundleID, n string) (Bundle, SignedBundleVersion, []byte, *apiError) {
	b, err := s.repo.Bundle(a.Org.ID, bundleID)
	if err != nil {
		return b, SignedBundleVersion{}, nil, repoErr(err)
	}
	for _, it := range b.Items {
		if !a.inScope(it.LocationID) {
			return b, SignedBundleVersion{}, nil, errNotFoundAPI
		}
	}
	vers, err := s.signedVersions(b.OrgID, b.ID)
	if err != nil {
		return b, SignedBundleVersion{}, nil, repoErr(err)
	}
	k, err := strconv.Atoi(n)
	if err != nil || k < 1 || k > len(vers) {
		return b, SignedBundleVersion{}, nil, errNotFoundAPI
	}
	v := vers[k-1]
	dir, _ := s.signedDir(b.OrgID, b.ID)
	data, err := os.ReadFile(filepath.Join(dir, fmt.Sprintf("v%d.zip", k))) // #nosec G304 -- validated ids
	if err != nil || sha256Hex(data) != v.ZipSHA256 {
		return b, v, nil, errf(http.StatusInternalServerError, "integrity", "stored signed pack failed its integrity check")
	}
	return b, v, data, nil
}

// GET /bundles/{id}/signed
func (s *Server) handleBundleSigned(w http.ResponseWriter, _ *http.Request, p params, a *authCtx) *apiError {
	b, err := s.repo.Bundle(a.Org.ID, p["id"])
	if err != nil {
		return repoErr(err)
	}
	for _, it := range b.Items {
		if !a.inScope(it.LocationID) {
			return errNotFoundAPI
		}
	}
	vers, err := s.signedVersions(b.OrgID, b.ID)
	if err != nil {
		return repoErr(err)
	}
	// What signing would do, before anything is signed.
	org, _ := s.repo.Org(b.OrgID)
	lib := s.libFor(b.OrgID)
	plan := []map[string]any{}
	for _, it := range b.Items {
		if it.Status != "done" {
			continue
		}
		entry, _ := lib.Get(it.FormatID)
		sg := signatoryFor(entry)
		ok, why := signableBy(sg, org.Kind)
		plan = append(plan, map[string]any{"n": it.N, "form_code": it.FormCode, "title": it.Title, "location": it.LocationName, "period": it.Period, "signatory": sg, "signable": ok, "reason": why})
	}
	writeJSON(w, http.StatusOK, map[string]any{"versions": vers, "plan": plan, "signing": s.empDocSigningStatus(b.OrgID)})
	return nil
}

// GET /bundles/{id}/signed/{n}/download.zip
func (s *Server) handleBundleSignedZip(w http.ResponseWriter, _ *http.Request, p params, a *authCtx) *apiError {
	b, v, data, e := s.signedVersionFor(a, p["id"], p["n"])
	if e != nil {
		return e
	}
	w.Header().Set("Content-Type", "application/zip")
	w.Header().Set("Content-Disposition", contentDisposition("attachment", sanitizeName(fmt.Sprintf("Signed registers - %s - v%d", b.ID, v.N))+".zip"))
	w.Header().Set("X-Content-SHA256", v.ZipSHA256)
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(data)
	return nil
}

// GET /bundles/{id}/signed/{n}/verify
func (s *Server) handleBundleSignedVerify(w http.ResponseWriter, _ *http.Request, p params, a *authCtx) *apiError {
	_, v, data, e := s.signedVersionFor(a, p["id"], p["n"])
	if e != nil {
		return e
	}
	files, err := zipFiles(data)
	if err != nil {
		return errf(http.StatusInternalServerError, "integrity", "stored signed pack cannot be read")
	}
	type row struct {
		Path string `json:"path"`
		signing.Report
	}
	out := []row{}
	valid := 0
	for _, r := range v.Registers {
		if !r.Signed {
			continue
		}
		rep := signing.VerifyPDF(files[r.Path])
		if rep.AllValid {
			valid++
		}
		out = append(out, row{r.Path, rep})
	}
	writeJSON(w, http.StatusOK, map[string]any{"version": v.N, "signed": v.Signed, "valid": valid, "results": out})
	return nil
}

func (s *Server) registerBundleSignRoutes(rt *router) {
	rt.addCap("POST", "/bundles/{id}/sign", "output.sign", s.handleBundleSign)
	rt.addCap("GET", "/bundles/{id}/signed", "output.read", s.handleBundleSigned)
	rt.addCap("GET", "/bundles/{id}/signed/{n}/download.zip", "output.read", s.handleBundleSignedZip)
	rt.addCap("GET", "/bundles/{id}/signed/{n}/verify", "output.read", s.handleBundleSignedVerify)
}
