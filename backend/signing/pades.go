// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package signing

// PAdES signing by incremental update (ISO 32000-1 12.8, ETSI EN 319 142-1):
// the original bytes are kept unchanged and a signature dictionary, a visible
// widget on the last page, an updated catalogue (AcroForm) and page (Annots)
// are appended. /ByteRange covers the whole file except the /Contents hex
// placeholder, which receives the CMS signature.

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"

	"interim-registers/pdfdoc"
)

// contentsHexLen is the reserved size of /Contents (hex digits): 16 KiB of
// CMS, enough for a certificate chain from a signing service.
const contentsHexLen = 32768

// byteRangeWidth is the reserved width of the /ByteRange array text.
const byteRangeWidth = 60

// Appearance is the visible signature block.
type Appearance struct {
	Name        string
	Designation string
	Reason      string // default "Authorised signatory"
	Location    string
	Time        time.Time
}

// Result describes a signature that was applied.
type Result struct {
	DocumentSHA256 string    `json:"document_sha256"` // the unsigned PDF
	SignedSHA256   string    `json:"signed_sha256"`
	Signer         string    `json:"signer"`
	Provider       string    `json:"provider"`
	SignedAt       time.Time `json:"signed_at"`
	Reason         string    `json:"reason"`
	Field          string    `json:"field"`
}

// SignPDF signs pdf with s and returns the signed file.
func SignPDF(ctx context.Context, pdf []byte, s Signer, ap Appearance) ([]byte, *Result, error) {
	if st := s.Status(); !st.Available {
		return nil, nil, fmt.Errorf("%w: %s", ErrUnavailable, st.Reason)
	}
	d, err := pdfdoc.Parse(pdf)
	if err != nil {
		return nil, nil, err
	}
	if ap.Reason == "" {
		ap.Reason = "Authorised signatory"
	}
	if ap.Time.IsZero() {
		ap.Time = time.Now()
	}
	ap.Time = ap.Time.UTC().Truncate(time.Second)
	if ap.Name == "" && s.Certificate() != nil {
		ap.Name = s.Certificate().Subject.CommonName
	}
	docHash := DigestHex(pdf)
	pages, err := d.PageRefs()
	if err != nil || len(pages) == 0 {
		return nil, nil, fmt.Errorf("signing: page tree: %v", err)
	}
	pageRef := pages[len(pages)-1]
	pw, _, err := d.MediaBox(pageRef)
	if err != nil {
		return nil, nil, err
	}
	rootRef, err := d.RootRef()
	if err != nil {
		return nil, nil, err
	}
	cat, err := d.DictOf(rootRef)
	if err != nil {
		return nil, nil, err
	}
	n := d.Size
	sigRef, widgetRef, apRef, fontRef, boldRef := pdfdoc.Ref{Num: n}, pdfdoc.Ref{Num: n + 1}, pdfdoc.Ref{Num: n + 2}, pdfdoc.Ref{Num: n + 3}, pdfdoc.Ref{Num: n + 4}
	bodies := map[int][]byte{}

	// Catalogue: AcroForm with the new field; existing fields are kept.
	newCat := copyDict(cat)
	acro := pdfdoc.Dict{}
	acroRef, acroIsRef := cat["AcroForm"].(pdfdoc.Ref)
	if v, ok := cat["AcroForm"]; ok {
		if ad, err := d.DictOf(v); err == nil {
			acro = copyDict(ad)
		}
	}
	fields := pdfdoc.Array{}
	if fv, err := d.Resolve(acro["Fields"]); err == nil {
		if arr, ok := fv.(pdfdoc.Array); ok {
			fields = append(fields, arr...)
		}
	}
	field := fmt.Sprintf("Signature%d", len(fields)+1)
	acro["Fields"] = append(fields, widgetRef)
	acro["SigFlags"] = pdfdoc.Int(3)
	if acroIsRef {
		bodies[acroRef.Num] = pdfdoc.Bytes(acro)
	} else {
		newCat["AcroForm"] = acro
	}
	bodies[rootRef.Num] = pdfdoc.Bytes(newCat)

	// Page: the widget joins its annotations.
	pd, err := d.DictOf(pageRef)
	if err != nil {
		return nil, nil, err
	}
	newPage := copyDict(pd)
	annots := pdfdoc.Array{}
	if av, err := d.Resolve(pd["Annots"]); err == nil {
		if arr, ok := av.(pdfdoc.Array); ok {
			annots = append(annots, arr...)
		}
	}
	newPage["Annots"] = append(annots, widgetRef)
	bodies[pageRef.Num] = pdfdoc.Bytes(newPage)

	// Visible block, bottom right, clear of Records' page footer (bottom 50 pt).
	const bw, bh = 250.0, 74.0
	x0, y0 := pw-36-bw, 54.0
	lines := []string{
		"Digitally signed by " + ap.Name,
		ap.Designation,
		"Reason: " + ap.Reason,
		"Date: " + ap.Time.Format("02 Jan 2006 15:04:05 UTC"),
		"Document SHA-256: " + docHash[:32],
		docHash[32:],
	}
	bodies[apRef.Num] = pdfdoc.Bytes(&pdfdoc.Stream{Dict: pdfdoc.Dict{
		"Type": pdfdoc.Name("XObject"), "Subtype": pdfdoc.Name("Form"), "BBox": pdfdoc.Array{pdfdoc.Int(0), pdfdoc.Int(0), pdfdoc.Real(bw), pdfdoc.Real(bh)},
		"Resources": pdfdoc.Dict{"Font": pdfdoc.Dict{"F1": fontRef, "F2": boldRef}},
	}, Data: appearanceStream(lines, bw, bh)})
	font := func(base string) []byte {
		return pdfdoc.Bytes(pdfdoc.Dict{"Type": pdfdoc.Name("Font"), "Subtype": pdfdoc.Name("Type1"), "BaseFont": pdfdoc.Name(base), "Encoding": pdfdoc.Name("WinAnsiEncoding")})
	}
	bodies[fontRef.Num], bodies[boldRef.Num] = font("Helvetica"), font("Helvetica-Bold")
	bodies[widgetRef.Num] = pdfdoc.Bytes(pdfdoc.Dict{
		"Type": pdfdoc.Name("Annot"), "Subtype": pdfdoc.Name("Widget"), "FT": pdfdoc.Name("Sig"), "T": pdfdoc.String(field),
		"Rect": pdfdoc.Array{pdfdoc.Real(x0), pdfdoc.Real(y0), pdfdoc.Real(x0 + bw), pdfdoc.Real(y0 + bh)},
		"V":    sigRef, "P": pageRef, "F": pdfdoc.Int(132), "AP": pdfdoc.Dict{"N": apRef},
	})

	// Signature dictionary with fixed-size placeholders.
	var sd bytes.Buffer
	sd.WriteString("<</Type /Sig /Filter /Adobe.PPKLite /SubFilter /ETSI.CAdES.detached /ByteRange ")
	sd.WriteString("[" + strings.Repeat(" ", byteRangeWidth) + "]")
	sd.WriteString(" /Contents <" + strings.Repeat("0", contentsHexLen) + ">")
	sd.WriteString(" /M ")
	pdfdoc.Serialize(&sd, pdfdoc.String("D:"+ap.Time.Format("20060102150405")+"Z"))
	for k, v := range map[string]string{"Name": ap.Name, "Reason": ap.Reason, "Location": ap.Location} {
		if v != "" {
			sd.WriteString(" /" + k + " ")
			pdfdoc.Serialize(&sd, pdfdoc.String(winAnsi(v)))
		}
	}
	sd.WriteString(">>")
	bodies[sigRef.Num] = sd.Bytes()

	out := d.AppendIncremental(bodies)
	sigOff := bytes.LastIndex(out, []byte(fmt.Sprintf("\n%d 0 obj\n<</Type /Sig", sigRef.Num)))
	if sigOff < 0 {
		return nil, nil, fmt.Errorf("signing: signature object not written")
	}
	cStart := sigOff + bytes.Index(out[sigOff:], []byte("/Contents <")) + len("/Contents ")
	cEnd := cStart + contentsHexLen + 2
	br := fmt.Sprintf("0 %d %d %d", cStart, cEnd, len(out)-cEnd)
	if len(br) > byteRangeWidth {
		return nil, nil, fmt.Errorf("signing: file too large for the byte range")
	}
	brStart := sigOff + bytes.Index(out[sigOff:], []byte("/ByteRange [")) + len("/ByteRange [")
	copy(out[brStart:], br+strings.Repeat(" ", byteRangeWidth-len(br)))
	h := sha256.New()
	h.Write(out[:cStart])
	h.Write(out[cEnd:])
	cms, err := s.SignDigest(ctx, h.Sum(nil))
	if err != nil {
		return nil, nil, err
	}
	hx := hex.EncodeToString(cms)
	if len(hx) > contentsHexLen {
		return nil, nil, fmt.Errorf("signing: signature (%d bytes) exceeds the reserved space", len(cms))
	}
	copy(out[cStart+1:], hx)
	signer := ap.Name
	if c := s.Certificate(); c != nil {
		signer = c.Subject.String()
	}
	return out, &Result{DocumentSHA256: docHash, SignedSHA256: DigestHex(out), Signer: signer, Provider: s.Status().Provider,
		SignedAt: ap.Time, Reason: ap.Reason, Field: field}, nil
}

func copyDict(d pdfdoc.Dict) pdfdoc.Dict {
	out := pdfdoc.Dict{}
	for k, v := range d {
		out[k] = v
	}
	return out
}

// winAnsi keeps printable ASCII and replaces anything else, because the
// block uses the standard Helvetica font without embedding.
func winAnsi(s string) string {
	return strings.Map(func(r rune) rune {
		if r >= 0x20 && r < 0x7f {
			return r
		}
		return '?'
	}, s)
}

func appearanceStream(lines []string, w, h float64) []byte {
	var b bytes.Buffer
	fmt.Fprintf(&b, "q 1 1 1 rg 0 0 %.2f %.2f re f 0.85 0.4 0.1 RG 0.8 w 0.4 0.4 %.2f %.2f re S Q\n", w, h, w-0.8, h-0.8)
	b.WriteString("BT 0 0 0 rg\n")
	y := h - 13
	for i, l := range lines {
		if l == "" {
			continue
		}
		font, size := "/F1", 7.0
		if i == 0 {
			font, size = "/F2", 8.0
		}
		fmt.Fprintf(&b, "%s %.1f Tf 1 0 0 1 6 %.2f Tm ", font, size, y)
		pdfdoc.Serialize(&b, pdfdoc.String(winAnsi(l)))
		b.WriteString(" Tj\n")
		y -= 10.5
	}
	b.WriteString("ET")
	return b.Bytes()
}

// ---------- verification ----------

// SignatureReport is the verification of one signature in a file.
type SignatureReport struct {
	Field               string    `json:"field,omitempty"`
	Valid               bool      `json:"valid"` // integrity and signature both check out
	IntegrityOK         bool      `json:"integrity_ok"`
	SignatureOK         bool      `json:"signature_ok"`
	CoversWholeDocument bool      `json:"covers_whole_document"`
	ModifiedAfter       bool      `json:"modified_after_signing"`
	Signer              string    `json:"signer,omitempty"`
	Issuer              string    `json:"issuer,omitempty"`
	SelfSigned          bool      `json:"self_signed"`
	CertValidAtSigning  bool      `json:"certificate_valid_at_signing"`
	SigningTime         time.Time `json:"signing_time,omitempty"`
	Reason              string    `json:"reason,omitempty"`
	SubFilter           string    `json:"sub_filter,omitempty"`
	Problem             string    `json:"problem,omitempty"`
}

// Report is the verification of a file.
type Report struct {
	SHA256     string            `json:"sha256"`
	Signatures []SignatureReport `json:"signatures"`
	Signed     bool              `json:"signed"`
	AllValid   bool              `json:"all_valid"`
	Summary    string            `json:"summary"`
	TrustNote  string            `json:"trust_note"`
}

var (
	verByteRangeRe = regexp.MustCompile(`/ByteRange\s*\[\s*(\d+)\s+(\d+)\s+(\d+)\s+(\d+)\s*\]`)
	verMRe         = regexp.MustCompile(`/M\s*\(D:(\d{14})`)
	verReasonRe    = regexp.MustCompile(`/Reason\s*\(([^)]*)\)`)
	verSubFilterRe = regexp.MustCompile(`/SubFilter\s*/([A-Za-z0-9.]+)`)
)

// VerifyPDF checks every signature in pdf: the byte ranges, the message
// digest, the CMS signature and whether bytes were added after signing.
// Trust in the certificate chain (CCA India root for a DSC) is reported, not
// decided: a self-signed UAT certificate is valid but not trusted.
func VerifyPDF(pdf []byte) Report {
	rep := Report{SHA256: DigestHex(pdf), Signatures: []SignatureReport{},
		TrustNote: "Integrity and signature are checked here. Whether the certificate chains to the Controller of Certifying Authorities (India) root is shown by a PDF reader with that root installed."}
	for _, m := range verByteRangeRe.FindAllSubmatchIndex(pdf, -1) {
		var r [4]int
		for i := range r {
			r[i], _ = strconv.Atoi(string(pdf[m[2+2*i]:m[3+2*i]]))
		}
		sr := SignatureReport{}
		objStart := bytes.LastIndex(pdf[:m[0]], []byte(" obj"))
		objEnd := m[1] + bytes.Index(pdf[m[1]:], []byte("endobj"))
		if objStart < 0 || objEnd < m[1] {
			continue
		}
		dict := pdf[objStart:objEnd]
		if t := verMRe.FindSubmatch(dict); t != nil {
			sr.SigningTime, _ = time.Parse("20060102150405", string(t[1]))
		}
		if t := verReasonRe.FindSubmatch(dict); t != nil {
			sr.Reason = string(t[1])
		}
		if t := verSubFilterRe.FindSubmatch(dict); t != nil {
			sr.SubFilter = string(t[1])
		}
		check := func() string {
			if r[0] != 0 || r[1] <= 0 || r[2] <= r[1] || r[3] < 0 || r[2]+r[3] > len(pdf) {
				return "byte range is malformed"
			}
			if pdf[r[1]] != '<' || pdf[r[2]-1] != '>' {
				return "byte range does not exclude exactly the signature value"
			}
			sr.CoversWholeDocument = r[2]+r[3] == len(pdf)
			sr.ModifiedAfter = !sr.CoversWholeDocument
			// The whole placeholder is decoded; DER parsing ignores the zero padding.
			hx := pdf[r[1]+1 : r[2]-1]
			cms := make([]byte, hex.DecodedLen(len(hx)))
			if _, err := hex.Decode(cms, hx); err != nil {
				return "signature value is not hexadecimal"
			}
			p, err := parseCMS(cms)
			if err != nil {
				return "signature cannot be read: " + err.Error()
			}
			sr.Signer, sr.Issuer = p.Signer.Subject.String(), p.Signer.Issuer.String()
			sr.SelfSigned = bytes.Equal(p.Signer.RawIssuer, p.Signer.RawSubject)
			if !sr.SigningTime.IsZero() {
				sr.CertValidAtSigning = !sr.SigningTime.Before(p.Signer.NotBefore) && !sr.SigningTime.After(p.Signer.NotAfter)
			}
			h := sha256.New()
			h.Write(pdf[r[0]:r[1]])
			h.Write(pdf[r[2] : r[2]+r[3]])
			sr.IntegrityOK = bytes.Equal(h.Sum(nil), p.MessageDigst)
			sr.SignatureOK = p.checkSignature() == nil
			switch {
			case !sr.IntegrityOK:
				return "the document was changed after it was signed (digest mismatch)"
			case !sr.SignatureOK:
				return "the signature does not match the signer's certificate"
			}
			return ""
		}
		sr.Problem = check()
		sr.Valid = sr.Problem == "" && sr.IntegrityOK && sr.SignatureOK
		if sr.Valid && sr.ModifiedAfter {
			sr.Problem = "valid for the signed revision; content was added after signing"
		}
		rep.Signatures = append(rep.Signatures, sr)
	}
	rep.Signed = len(rep.Signatures) > 0
	// Earlier signatures of a multiply signed file cover only their own
	// revision; the last one must cover the whole file.
	rep.AllValid = rep.Signed && rep.Signatures[len(rep.Signatures)-1].CoversWholeDocument
	for _, s := range rep.Signatures {
		rep.AllValid = rep.AllValid && s.Valid
	}
	switch {
	case !rep.Signed:
		rep.Summary = "Not signed."
	case rep.AllValid:
		rep.Summary = fmt.Sprintf("%d signature(s) valid; the document is unchanged since the last signature.", len(rep.Signatures))
	default:
		rep.Summary = "At least one signature is invalid or the document changed after signing."
	}
	return rep
}
