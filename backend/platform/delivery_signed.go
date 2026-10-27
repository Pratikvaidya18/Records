// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

// Signed delivery pack (D-025). The signed registers are the registers of
// record, so a bundle delivered after signing carries the signed copies, not
// the unsigned render: each register as its latest signed copy (the PAdES
// signed PDF, or the uploaded scan of the pages signed by hand), the bundle's
// other files unchanged, and SIGNATURES-MANIFEST.json naming, per register,
// its signature status and the hash of the file in the pack and of the
// register as approved.
//
// Signing happens after approval and does not change the approved version:
// the approval stays bound to the bundle's version hash. The pack is built
// once when a delivery link is created, kept beside the signed versions by
// its own hash, and linked to the approval (Approval.SignedCopies) and the
// link (DeliveryLink.ArtefactSHA256); the link then serves exactly that file.

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

const signedManifestName = "SIGNATURES-MANIFEST.json"

// SignedManifestRegister is one register in a signed delivery pack.
type SignedManifestRegister struct {
	N              int        `json:"n"`
	FormCode       string     `json:"form_code"`
	Title          string     `json:"title"`
	Location       string     `json:"location"`
	Contractor     string     `json:"contractor,omitempty"`
	Period         string     `json:"period"`
	Path           string     `json:"path"`      // the file in this pack
	Signature      string     `json:"signature"` // digital | hand | unsigned
	Format         string     `json:"format"`    // PAdES (ETSI.CAdES.detached) | scan (PDF|PNG|JPEG) | unsigned PDF
	SHA256         string     `json:"sha256"`    // of the file in this pack
	ApprovedSHA256 string     `json:"approved_sha256"`
	Signatory      string     `json:"signatory,omitempty"`
	Capacity       string     `json:"capacity,omitempty"`
	SignedAt       *time.Time `json:"signed_at,omitempty"`
	SignedVersion  int        `json:"signed_version,omitempty"`
	Provider       string     `json:"provider,omitempty"`
	TestOnly       bool       `json:"test_certificate,omitempty"`
}

// SignedManifest is SIGNATURES-MANIFEST.json.
type SignedManifest struct {
	Bundle   string `json:"bundle_id"`
	Approved struct {
		ApprovalID  string `json:"approval_id"`
		VersionHash string `json:"version_hash"`
		ZipSHA256   string `json:"zip_sha256"`
	} `json:"approved"`
	BuiltAt   time.Time                `json:"built_at"`
	Digital   int                      `json:"digital"`
	Hand      int                      `json:"hand"`
	Unsigned  int                      `json:"unsigned"`
	Registers []SignedManifestRegister `json:"registers"`
	Note      string                   `json:"note"`
}

const signedPackNote = "The signed copies are the employer's registers of record (D-025). Each register is signed after the bundle was approved; approved_sha256 is the register as approved, sha256 the file in this pack."

// signedVersionFiles reads one signed version's ZIP and checks its hash.
func (s *Server) signedVersionFiles(orgID, bundleID string, v SignedBundleVersion) (map[string][]byte, error) {
	dir, err := s.signedDir(orgID, bundleID)
	if err != nil {
		return nil, err
	}
	data, err := os.ReadFile(filepath.Join(dir, fmt.Sprintf("v%d.zip", v.N))) // #nosec G304 -- validated ids
	if err != nil {
		return nil, err
	}
	if sha256Hex(data) != v.ZipSHA256 {
		return nil, fmt.Errorf("signed version %d failed its integrity check", v.N)
	}
	return zipFiles(data)
}

// buildSignedDeliveryPack assembles the signed pack for an approved bundle
// version. ok is false when no register is signed (the approved ZIP is then
// delivered as it is).
func (s *Server) buildSignedDeliveryPack(b Bundle, approvalID, versionHash string, at time.Time) (data []byte, man SignedManifest, ok bool, err error) {
	vers, err := s.signedVersions(b.OrgID, b.ID)
	if err != nil {
		return nil, man, false, err
	}
	hand, err := s.handSignedLoad(b.OrgID, b.ID)
	if err != nil {
		return nil, man, false, err
	}
	if len(hand) == 0 {
		signedAny := false
		for _, v := range vers {
			signedAny = signedAny || v.Signed > 0
		}
		if !signedAny {
			return nil, man, false, nil
		}
	}
	orig, err := s.arts.Get("bundles/" + b.ID + ".zip")
	if err != nil {
		return nil, man, false, err
	}
	if sha256Hex(orig) != b.ZipSHA256 {
		return nil, man, false, fmt.Errorf("stored bundle failed its integrity check")
	}
	files, err := zipFiles(orig)
	if err != nil {
		return nil, man, false, err
	}
	dir, _ := s.signedDir(b.OrgID, b.ID)
	verFiles := map[int]map[string][]byte{}
	lib := s.libFor(b.OrgID)
	man.Bundle, man.BuiltAt, man.Note = b.ID, at, signedPackNote
	man.Approved.ApprovalID, man.Approved.VersionHash, man.Approved.ZipSHA256 = approvalID, versionHash, b.ZipSHA256
	man.Registers = []SignedManifestRegister{}
	for _, it := range b.Items {
		if it.Status != "done" || it.PDFSHA256 == "" {
			continue
		}
		e, _ := lib.Get(it.FormatID)
		m := SignedManifestRegister{N: it.N, FormCode: it.FormCode, Title: it.Title, Location: it.LocationName, Contractor: it.Contractor, Period: it.Period,
			Path: it.PDFPath, ApprovedSHA256: it.PDFSHA256, Capacity: signatoryFor(e).Capacity}
		// the latest signed copy wins, as for the registers of record
		var dv *SignedBundleVersion
		var dr SignedRegister
		for i := range vers {
			for _, r := range vers[i].Registers {
				if r.N == it.N && r.Signed && r.Result != nil && (dv == nil || vers[i].CreatedAt.After(dv.CreatedAt)) {
					dv, dr = &vers[i], r
				}
			}
		}
		h, isHand := hand[it.N]
		isHand = isHand && h.SHA256 != "" && (dv == nil || h.At.After(dv.CreatedAt))
		switch {
		case isHand:
			scan, err := os.ReadFile(filepath.Join(dir, h.File)) // #nosec G304 -- name built from validated ids
			if err != nil || sha256Hex(scan) != h.SHA256 {
				return nil, man, false, fmt.Errorf("the scan of register %d failed its integrity check", it.N)
			}
			delete(files, it.PDFPath)
			m.Path = strings.TrimSuffix(it.PDFPath, ".pdf") + ".signed-scan" + filepath.Ext(h.File)
			files[m.Path] = scan
			when := h.At
			m.Signature, m.Format, m.SHA256, m.Signatory, m.SignedAt = "hand", "scan ("+strings.ToUpper(strings.TrimPrefix(filepath.Ext(h.File), "."))+")", h.SHA256, h.Signatory, &when
			if h.Capacity != "" {
				m.Capacity = h.Capacity
			}
			man.Hand++
		case dv != nil:
			vf, ok := verFiles[dv.N]
			if !ok {
				if vf, err = s.signedVersionFiles(b.OrgID, b.ID, *dv); err != nil {
					return nil, man, false, err
				}
				verFiles[dv.N] = vf
			}
			pdf := vf[dr.Path]
			if pdf == nil || sha256Hex(pdf) != dr.SignedSHA256 {
				return nil, man, false, fmt.Errorf("the signed copy of register %d failed its integrity check", it.N)
			}
			if dr.DocumentSHA256 != it.PDFSHA256 {
				return nil, man, false, fmt.Errorf("the signed copy of register %d was not made from the approved register", it.N)
			}
			files[it.PDFPath] = pdf
			when := dv.CreatedAt
			m.Signature, m.Format, m.SHA256, m.Signatory, m.SignedAt = "digital", "PAdES (ETSI.CAdES.detached)", dr.SignedSHA256, dv.Name, &when
			m.SignedVersion, m.Provider, m.TestOnly, m.Capacity = dv.N, dv.Provider, dv.TestOnly, dr.Signatory.Capacity
			man.Digital++
		default:
			m.Signature, m.Format, m.SHA256 = "unsigned", "unsigned PDF", it.PDFSHA256
			man.Unsigned++
		}
		man.Registers = append(man.Registers, m)
	}
	mb, _ := json.MarshalIndent(man, "", "  ")
	files[signedManifestName] = mb
	data, err = signedZip(files, at)
	return data, man, err == nil, err
}

var deliveryPackNameRe = regexp.MustCompile(`^[0-9a-f]{64}$`)

func (s *Server) deliveryPackPath(orgID, bundleID, sha string) (string, error) {
	dir, err := s.signedDir(orgID, bundleID)
	if err != nil || !deliveryPackNameRe.MatchString(sha) {
		return "", ErrNotFound
	}
	return filepath.Join(dir, "delivery", sha+".zip"), nil
}

// storeSignedDeliveryPack builds, keeps and returns the signed pack's hash
// ("" when nothing is signed).
func (s *Server) storeSignedDeliveryPack(b Bundle, ap Approval, at time.Time) (string, SignedManifest, error) {
	bundleSignMu.Lock()
	defer bundleSignMu.Unlock()
	data, man, ok, err := s.buildSignedDeliveryPack(b, ap.ID, ap.VersionHash, at)
	if err != nil || !ok {
		return "", man, err
	}
	sha := sha256Hex(data)
	p, err := s.deliveryPackPath(b.OrgID, b.ID, sha)
	if err != nil {
		return "", man, err
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
		return "", man, err
	}
	if err := os.WriteFile(p, data, 0o600); err != nil {
		return "", man, err
	}
	return sha, man, nil
}

func (s *Server) loadSignedDeliveryPack(l DeliveryLink) ([]byte, *apiError) {
	return s.loadDeliveryPack(l.OrgID, l.SubjectID, l.ArtefactSHA256)
}

func (s *Server) loadDeliveryPack(orgID, bundleID, sha string) ([]byte, *apiError) {
	p, err := s.deliveryPackPath(orgID, bundleID, sha)
	if err != nil {
		return nil, errNotFoundAPI
	}
	data, err := os.ReadFile(p) // #nosec G304 -- validated ids and hash
	if err != nil || sha256Hex(data) != sha {
		return nil, errf(http.StatusInternalServerError, "integrity", "the stored signed pack failed its integrity check")
	}
	return data, nil
}

// bundleSignatures reports whether any register of the bundle is signed
// (digitally or by hand) and when the latest signature was made.
func (s *Server) bundleSignatures(b Bundle) (bool, time.Time) {
	var latest time.Time
	signed := false
	vers, _ := s.signedVersions(b.OrgID, b.ID)
	for _, v := range vers {
		if v.Signed > 0 {
			signed = true
			if v.CreatedAt.After(latest) {
				latest = v.CreatedAt
			}
		}
	}
	hand, _ := s.handSignedLoad(b.OrgID, b.ID)
	for _, h := range hand {
		if h.SHA256 != "" {
			signed = true
			if h.At.After(latest) {
				latest = h.At
			}
		}
	}
	return signed, latest
}

// servePackLinkSigned serves the e-mailed pack link (bundle_packs.go) as a
// delivery when any register is signed: the same safeguards as a delivery
// link (an approved version, every register signed under enforcement, the
// pack built from the approved registers and checked on reading), the
// signed pack recorded against the approval, charged like a download and
// recorded as a receipt. The pack's time is the latest signature, so the
// same signatures give the same file and hash on every download.
func (s *Server) servePackLinkSigned(w http.ResponseWriter, r *http.Request, a *authCtx, b Bundle, at time.Time) *apiError {
	sub, e := s.bundleSubject(a, b.ID)
	if e != nil {
		return e
	}
	ap, ok := s.approvedApproval(a.Org.ID, sub)
	if !ok {
		return errf(http.StatusConflict, "approval_required", "the registers are signed; the signed pack is delivered once this version is approved in Review and approval")
	}
	if e := s.requireSignedRegisters(b); e != nil {
		return e
	}
	sha, man, err := s.storeSignedDeliveryPack(b, ap, at)
	if err != nil || sha == "" {
		return errf(http.StatusInternalServerError, "signed_pack", "the signed pack could not be built")
	}
	if e := s.chargeDownload(a, b.ID); e != nil {
		return e
	}
	data, e := s.loadDeliveryPack(b.OrgID, b.ID, sha)
	if e != nil {
		return e
	}
	recorded := false
	for _, c := range ap.SignedCopies {
		recorded = recorded || (c.SHA256 == sha && c.Channel == "pack_link")
	}
	if !recorded {
		if err := s.linkSignedCopy(a.Org.ID, ap.ID, ApprovalSignedCopy{SHA256: sha, Channel: "pack_link", At: s.now(), By: a.User.ID,
			Digital: man.Digital, Hand: man.Hand, Unsigned: man.Unsigned}); err != nil {
			return repoErr(err)
		}
		s.auditSystem(a.Org.ID, "delivery.signed_pack", b.ID, fmt.Sprintf("signed pack %s (%d digital, %d by hand, %d unsigned) for approved version %s, approval %s, e-mailed pack link",
			sha[:16], man.Digital, man.Hand, man.Unsigned, ap.VersionHash[:16], ap.ID))
	}
	if err := s.repo.AddReceipt(DeliveryReceipt{ID: newID("rcp_"), OrgID: a.Org.ID, SubjectType: "bundle", SubjectID: b.ID, ArtefactSHA256: sha,
		Who: a.User.ID, WhoLabel: a.User.Name + " (e-mailed pack link)", Channel: "pack_link", IPHash: ipHash(a.Org.ID, clientIP(r)), At: s.now(), Approved: true}); err != nil {
		return repoErr(err) // no receipt, no download
	}
	w.Header().Set("Content-Type", "application/zip")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="records-bundle-%s-signed.zip"`, b.ID))
	w.Header().Set("X-Content-SHA256", sha)
	w.Header().Set("X-Approved-SHA256", b.ZipSHA256)
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(data)
	return nil
}

// linkSignedCopy records the signed pack against the approval it was built from.
func (s *Server) linkSignedCopy(orgID, approvalID string, c ApprovalSignedCopy) error {
	_, err := s.repo.UpdateApproval(orgID, approvalID, func(x *Approval) error {
		x.SignedCopies = append(x.SignedCopies, c)
		return nil
	})
	return err
}
