package platform

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net/http"
	"strings"
	"time"
)

// A download is a draft. Signing is optional until the file is pushed for a
// client submission, an audit submission, or an inspection. The signature is
// an electronic confirmation bound to the SHA-256 of that exact file. It is
// not a digital signature certificate and not an Aadhaar eSign.

const (
	purposeCopy             = "copy"
	purposeClientSubmission = "client_submission"
	purposeAuditSubmission  = "audit_submission"
	purposeInspection       = "inspection"
	mandateNotCertificate   = "This is an electronic confirmation bound to this file. It is not a digital signature certificate and not an Aadhaar eSign."
	mandateCopyThrough      = "Copy the name, designation, reference, date and file reference onto the cover and onto every page that is sent."
)

type Signatory struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Designation string `json:"designation"`
	Email       string `json:"email,omitempty"`
}

type Signature struct {
	Reference    string `json:"reference"`
	FileSHA256   string `json:"file_sha256"`
	Name         string `json:"name"`
	Designation  string `json:"designation"`
	SignedAt     string `json:"signed_at"`
	Electronic   bool   `json:"electronic"`
	FileBound    bool   `json:"file_bound"`
	DSC          bool   `json:"dsc"`
	AadhaarESign bool   `json:"aadhaar_esign"`
	Statement    string `json:"statement"`
	CopyThrough  string `json:"copy_through"`
}

type signInput struct {
	FileSHA256  string
	Name        string
	Designation string
	Confirm     bool
	Assigned    *Signatory
	Now         time.Time
}

func normalSHA(s string) (string, error) {
	s = strings.ToLower(strings.TrimSpace(s))
	if len(s) != 64 {
		return "", errors.New("the file reference must be the SHA-256 of this exact file")
	}
	if _, err := hex.DecodeString(s); err != nil {
		return "", errors.New("the file reference must be the SHA-256 of this exact file")
	}
	return s, nil
}

func signFile(in signInput) (Signature, error) {
	sha, err := normalSHA(in.FileSHA256)
	if err != nil {
		return Signature{}, err
	}
	name := strings.Join(strings.Fields(in.Name), " ")
	designation := strings.Join(strings.Fields(in.Designation), " ")
	if name == "" || designation == "" {
		return Signature{}, errors.New("the signature needs a name and a designation")
	}
	if !in.Confirm {
		return Signature{}, errors.New("confirm that you are signing this exact file")
	}
	if in.Assigned != nil {
		if !strings.EqualFold(strings.TrimSpace(in.Assigned.Name), name) {
			return Signature{}, errors.New("only the authorised signatory can sign this file")
		}
	}
	if in.Now.IsZero() {
		in.Now = time.Now().UTC()
	}
	sum := sha256.Sum256([]byte(sha + "\n" + name + "\n" + designation + "\n" + in.Now.UTC().Format(time.RFC3339)))
	return Signature{
		Reference:    hex.EncodeToString(sum[:])[:12],
		FileSHA256:   sha,
		Name:         name,
		Designation:  designation,
		SignedAt:     in.Now.UTC().Format(time.RFC3339),
		Electronic:   true,
		FileBound:    true,
		DSC:          false,
		AadhaarESign: false,
		Statement:    mandateNotCertificate,
		CopyThrough:  mandateCopyThrough,
	}, nil
}

func submissionPurpose(purpose string) bool {
	switch purpose {
	case purposeClientSubmission, purposeAuditSubmission, purposeInspection:
		return true
	default:
		return false
	}
}

// mandateGate decides whether a file may be downloaded or sent.
// A copy is always allowed and stays a draft until this exact file is signed.
// A client submission, an audit submission, or an inspection needs a signature
// whose file reference matches.
func mandateGate(purpose, fileSHA string, sig *Signature) (status string, ok bool, reason string) {
	sha, err := normalSHA(fileSHA)
	if err != nil {
		return "", false, err.Error()
	}
	matched := sig != nil && sig.FileSHA256 == sha && sig.Electronic && sig.FileBound
	switch purpose {
	case "", purposeCopy, "draft":
		if matched {
			return "signed_draft", true, ""
		}
		return "draft", true, "A download without a signature is a draft."
	}
	if !submissionPurpose(purpose) {
		return "", false, "choose a copy, a client submission, an audit submission, or an inspection"
	}
	if !matched {
		return "draft", false, "Sign this exact file before a client submission, an audit submission, or an inspection. A signature on another file does not count."
	}
	return "ready_to_send", true, ""
}

// typeChange keeps an issued file when the establishment type changes and
// opens a new obligation. It does not rewrite the issued file.
func typeChange(issued bool, oldTypes, newTypes []string) (keepIssued, openNew bool) {
	if sameStrings(oldTypes, newTypes) {
		return false, false
	}
	if issued {
		return true, true
	}
	return false, true
}

// replacementCharge replaces a draft for the same month without a second
// charge. An issued file is kept. The new revision is charged only when it
// is issued, not when the corrected file is uploaded.
func replacementCharge(priorCharged, priorIssued bool) (replaceDraft, keepIssued, chargeNow bool) {
	if priorIssued {
		return false, true, false
	}
	if priorCharged {
		return true, false, false
	}
	return true, false, false
}

func sameStrings(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	seen := map[string]int{}
	for _, x := range a {
		seen[strings.ToLower(strings.TrimSpace(x))]++
	}
	for _, x := range b {
		k := strings.ToLower(strings.TrimSpace(x))
		seen[k]--
		if seen[k] < 0 {
			return false
		}
	}
	return true
}

type orgMandates struct {
	Signatories []Signatory `json:"signatories"`
	Signatures  []Signature `json:"signatures"`
}

func (f *FileStore) signatories(orgID string) []Signatory {
	f.mu.RLock()
	defer f.mu.RUnlock()
	o := f.st.Mandates[orgID]
	if o == nil {
		return nil
	}
	return append([]Signatory(nil), o.Signatories...)
}

func (f *FileStore) putSignatory(orgID string, in Signatory) (Signatory, bool, error) {
	var created bool
	err := f.mutate(func(st *fileState) (func(), error) {
		if st.Mandates == nil {
			st.Mandates = map[string]*orgMandates{}
		}
		prev := st.Mandates[orgID]
		var copyOrg orgMandates
		if prev != nil {
			copyOrg.Signatories = append([]Signatory(nil), prev.Signatories...)
			copyOrg.Signatures = append([]Signature(nil), prev.Signatures...)
		}
		undo := func() { st.Mandates[orgID] = prev }
		found := false
		for i := range copyOrg.Signatories {
			if strings.EqualFold(copyOrg.Signatories[i].Name, in.Name) {
				in.ID = copyOrg.Signatories[i].ID
				copyOrg.Signatories[i] = in
				found = true
				break
			}
		}
		if !found {
			sum := sha256.Sum256([]byte(orgID + "\n" + strings.ToLower(in.Name)))
			in.ID = hex.EncodeToString(sum[:])[:12]
			copyOrg.Signatories = append(copyOrg.Signatories, in)
			created = true
		}
		st.Mandates[orgID] = &copyOrg
		return undo, nil
	})
	return in, created, err
}

func (f *FileStore) putSignature(orgID string, sig Signature) error {
	return f.mutate(func(st *fileState) (func(), error) {
		if st.Mandates == nil {
			st.Mandates = map[string]*orgMandates{}
		}
		prev := st.Mandates[orgID]
		var copyOrg orgMandates
		if prev != nil {
			copyOrg.Signatories = append([]Signatory(nil), prev.Signatories...)
			copyOrg.Signatures = append([]Signature(nil), prev.Signatures...)
		}
		undo := func() { st.Mandates[orgID] = prev }
		replaced := false
		for i := range copyOrg.Signatures {
			if copyOrg.Signatures[i].FileSHA256 == sig.FileSHA256 {
				copyOrg.Signatures[i] = sig
				replaced = true
				break
			}
		}
		if !replaced {
			copyOrg.Signatures = append(copyOrg.Signatures, sig)
		}
		st.Mandates[orgID] = &copyOrg
		return undo, nil
	})
}

func (f *FileStore) signatureFor(orgID, fileSHA string) *Signature {
	f.mu.RLock()
	defer f.mu.RUnlock()
	o := f.st.Mandates[orgID]
	if o == nil {
		return nil
	}
	for i := range o.Signatures {
		if o.Signatures[i].FileSHA256 == fileSHA {
			sig := o.Signatures[i]
			return &sig
		}
	}
	return nil
}

func (s *Server) fileStore() (*FileStore, *apiError) {
	fs, ok := s.repo.(*FileStore)
	if !ok {
		return nil, errf(http.StatusInternalServerError, "storage", "the platform store is not available").withCause(errors.New("repo is not a FileStore"))
	}
	return fs, nil
}

func (s *Server) handleListSignatories(w http.ResponseWriter, _ *http.Request, _ params, a *authCtx) *apiError {
	fs, e := s.fileStore()
	if e != nil {
		return e
	}
	writeJSON(w, http.StatusOK, map[string]any{"signatories": fs.signatories(a.Org.ID), "store": fs.storeMode(), "note": "Signing is optional for a copy. It is required before a client submission, an audit submission, or an inspection."})
	return nil
}

func (s *Server) handleAssignSignatory(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	fs, e := s.fileStore()
	if e != nil {
		return e
	}
	var in Signatory
	if e := decodeJSON(r, &in); e != nil {
		return e
	}
	in.Name = strings.Join(strings.Fields(in.Name), " ")
	in.Designation = strings.Join(strings.Fields(in.Designation), " ")
	in.Email = strings.TrimSpace(in.Email)
	if in.Name == "" || in.Designation == "" {
		return errf(http.StatusUnprocessableEntity, "signatory_required", "an authorised signatory needs a name and a designation")
	}
	saved, created, err := fs.putSignatory(a.Org.ID, in)
	if err != nil {
		return errf(http.StatusInternalServerError, "storage", "the signatory could not be stored").withCause(err)
	}
	if created {
		writeJSON(w, http.StatusCreated, saved)
	} else {
		writeJSON(w, http.StatusOK, saved)
	}
	return nil
}

func (s *Server) handleSignMandate(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	fs, e := s.fileStore()
	if e != nil {
		return e
	}
	var in struct {
		FileSHA256  string `json:"file_sha256"`
		Name        string `json:"name"`
		Designation string `json:"designation"`
		Confirm     bool   `json:"confirm"`
	}
	if e := decodeJSON(r, &in); e != nil {
		return e
	}
	sigs := fs.signatories(a.Org.ID)
	var assigned *Signatory
	if len(sigs) > 0 {
		assigned = &sigs[len(sigs)-1]
	}
	sig, err := signFile(signInput{FileSHA256: in.FileSHA256, Name: in.Name, Designation: in.Designation, Confirm: in.Confirm, Assigned: assigned, Now: s.now()})
	if err != nil {
		return errf(http.StatusUnprocessableEntity, "signature_rejected", "%s", err.Error())
	}
	if err := fs.putSignature(a.Org.ID, sig); err != nil {
		return errf(http.StatusInternalServerError, "storage", "the signature could not be stored").withCause(err)
	}
	writeJSON(w, http.StatusCreated, sig)
	return nil
}

func (s *Server) handleCheckMandate(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	fs, e := s.fileStore()
	if e != nil {
		return e
	}
	q := r.URL.Query()
	sha, _ := normalSHA(q.Get("file_sha256"))
	sig := fs.signatureFor(a.Org.ID, sha)
	status, ok, reason := mandateGate(q.Get("purpose"), q.Get("file_sha256"), sig)
	writeJSON(w, http.StatusOK, map[string]any{"status": status, "allowed": ok, "reason": reason, "signature": sig, "store": fs.storeMode(), "dsc": false, "aadhaar_esign": false})
	return nil
}

func (f *FileStore) storeMode() string {
	if f.docs != nil {
		return "postgres"
	}
	return "file"
}
