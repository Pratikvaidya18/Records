// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package signing

// Detached CMS SignedData for PAdES baseline (ETSI EN 319 142-1, SubFilter
// ETSI.CAdES.detached): signed attributes content-type, message-digest and
// ESS signing-certificate-v2; no signing-time attribute (PAdES puts the time
// in the signature dictionary's /M). Built with encoding/asn1 only (D-023).

import (
	"bytes"
	"crypto"
	"crypto/ecdsa"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/asn1"
	"fmt"
	"math/big"
	"sort"
)

var (
	oidData                 = asn1.ObjectIdentifier{1, 2, 840, 113549, 1, 7, 1}
	oidSignedData           = asn1.ObjectIdentifier{1, 2, 840, 113549, 1, 7, 2}
	oidContentType          = asn1.ObjectIdentifier{1, 2, 840, 113549, 1, 9, 3}
	oidMessageDigest        = asn1.ObjectIdentifier{1, 2, 840, 113549, 1, 9, 4}
	oidSigningCertificateV2 = asn1.ObjectIdentifier{1, 2, 840, 113549, 1, 9, 16, 2, 47}
	oidSHA256               = asn1.ObjectIdentifier{2, 16, 840, 1, 101, 3, 4, 2, 1}
	oidRSAEncryption        = asn1.ObjectIdentifier{1, 2, 840, 113549, 1, 1, 1}
	oidECDSAWithSHA256      = asn1.ObjectIdentifier{1, 2, 840, 10045, 4, 3, 2}
)

type algorithmIdentifier struct {
	Algorithm  asn1.ObjectIdentifier
	Parameters asn1.RawValue `asn1:"optional"`
}

type issuerAndSerial struct {
	Issuer asn1.RawValue
	Serial *big.Int
}

func mustMarshal(v any) []byte {
	b, err := asn1.Marshal(v)
	if err != nil {
		panic(fmt.Sprintf("signing: asn1: %v", err))
	}
	return b
}

func tlv(class, tag int, compound bool, content ...[]byte) []byte {
	return mustMarshal(asn1.RawValue{Class: class, Tag: tag, IsCompound: compound, Bytes: bytes.Join(content, nil)})
}

func seq(content ...[]byte) []byte {
	return tlv(asn1.ClassUniversal, asn1.TagSequence, true, content...)
}

// set encodes a DER SET OF: elements sorted by their encoding (X.690 11.6).
func set(elems ...[]byte) []byte {
	s := append([][]byte(nil), elems...)
	sort.Slice(s, func(i, j int) bool { return bytes.Compare(s[i], s[j]) < 0 })
	return tlv(asn1.ClassUniversal, asn1.TagSet, true, s...)
}

func attribute(oid asn1.ObjectIdentifier, value []byte) []byte {
	return seq(mustMarshal(oid), set(value))
}

// signedAttributes returns the DER SET of the signed attributes (what is
// signed); the SignerInfo carries the same bytes under [0] IMPLICIT.
func signedAttributes(digest []byte, cert *x509.Certificate) []byte {
	certHash := sha256.Sum256(cert.Raw)
	// ESSCertIDv2 with the default hash algorithm (SHA-256) omitted, and
	// IssuerSerial naming the signer's certificate.
	issuerSerial := seq(seq(tlv(asn1.ClassContextSpecific, 4, true, cert.RawIssuer)), mustMarshal(cert.SerialNumber))
	essCertID := seq(mustMarshal(certHash[:]), issuerSerial)
	return set(
		attribute(oidContentType, mustMarshal(oidData)),
		attribute(oidMessageDigest, mustMarshal(digest)),
		attribute(oidSigningCertificateV2, seq(seq(essCertID))),
	)
}

// BuildCMS signs digest (SHA-256 of the PDF byte ranges) with key and returns
// a DER ContentInfo holding a detached SignedData.
func BuildCMS(digest []byte, key crypto.Signer, cert *x509.Certificate, chain []*x509.Certificate) ([]byte, error) {
	if len(digest) != sha256.Size {
		return nil, fmt.Errorf("signing: digest must be SHA-256")
	}
	var sigAlg []byte
	switch key.Public().(type) {
	case *rsa.PublicKey:
		sigAlg = seq(mustMarshal(oidRSAEncryption), mustMarshal(asn1.NullRawValue))
	case *ecdsa.PublicKey:
		sigAlg = seq(mustMarshal(oidECDSAWithSHA256))
	default:
		return nil, fmt.Errorf("signing: unsupported key type %T", key.Public())
	}
	attrs := signedAttributes(digest, cert)
	h := sha256.Sum256(attrs)
	sig, err := key.Sign(rand.Reader, h[:], crypto.SHA256)
	if err != nil {
		return nil, fmt.Errorf("signing: sign attributes: %w", err)
	}
	implicitAttrs := append([]byte{0xA0}, attrs[1:]...) // SET → [0] IMPLICIT
	sha := seq(mustMarshal(oidSHA256))
	sid := mustMarshal(issuerAndSerial{Issuer: asn1.RawValue{FullBytes: cert.RawIssuer}, Serial: cert.SerialNumber})
	signerInfo := seq(mustMarshal(1), sid, sha, implicitAttrs, sigAlg, mustMarshal(sig))
	certs := [][]byte{cert.Raw}
	for _, c := range chain {
		if !c.Equal(cert) {
			certs = append(certs, c.Raw)
		}
	}
	signedData := seq(
		mustMarshal(1),
		set(sha),
		seq(mustMarshal(oidData)),
		tlv(asn1.ClassContextSpecific, 0, true, certs...),
		set(signerInfo),
	)
	return seq(mustMarshal(oidSignedData), tlv(asn1.ClassContextSpecific, 0, true, signedData)), nil
}

// ---------- parsing (verification) ----------

type contentInfo struct {
	ContentType asn1.ObjectIdentifier
	Content     asn1.RawValue `asn1:"explicit,tag:0"`
}

type signedDataASN struct {
	Version      int
	DigestAlgs   asn1.RawValue
	EncapContent asn1.RawValue
	Certs        asn1.RawValue `asn1:"optional,tag:0"`
	CRLs         asn1.RawValue `asn1:"optional,tag:1"`
	SignerInfos  asn1.RawValue
}

type signerInfoASN struct {
	Version     int
	SID         asn1.RawValue
	DigestAlg   algorithmIdentifier
	SignedAttrs asn1.RawValue `asn1:"optional,tag:0"`
	SigAlg      algorithmIdentifier
	Signature   []byte
	Unsigned    asn1.RawValue `asn1:"optional,tag:1"`
}

type attributeASN struct {
	Type   asn1.ObjectIdentifier
	Values asn1.RawValue
}

// parsedCMS is what verification needs from a CMS signature.
type parsedCMS struct {
	Signer       *x509.Certificate
	Certs        []*x509.Certificate
	MessageDigst []byte
	SignedAttrs  []byte // DER SET as signed
	Signature    []byte
	SigAlg       asn1.ObjectIdentifier
	DigestAlg    asn1.ObjectIdentifier
}

func parseCMS(der []byte) (*parsedCMS, error) {
	var ci contentInfo
	if _, err := asn1.Unmarshal(der, &ci); err != nil {
		return nil, fmt.Errorf("not a CMS ContentInfo: %w", err)
	}
	if !ci.ContentType.Equal(oidSignedData) {
		return nil, fmt.Errorf("CMS content is not SignedData")
	}
	var sd signedDataASN
	if _, err := asn1.Unmarshal(ci.Content.Bytes, &sd); err != nil {
		return nil, fmt.Errorf("SignedData: %w", err)
	}
	out := &parsedCMS{}
	if len(sd.Certs.Bytes) > 0 {
		cs, err := x509.ParseCertificates(sd.Certs.Bytes)
		if err != nil {
			return nil, fmt.Errorf("certificates: %w", err)
		}
		out.Certs = cs
	}
	var si signerInfoASN
	rest, err := asn1.Unmarshal(sd.SignerInfos.Bytes, &si)
	if err != nil {
		return nil, fmt.Errorf("SignerInfo: %w", err)
	}
	if len(rest) > 0 {
		return nil, fmt.Errorf("more than one SignerInfo")
	}
	if len(si.SignedAttrs.FullBytes) == 0 {
		return nil, fmt.Errorf("no signed attributes")
	}
	out.SignedAttrs = append([]byte{0x31}, si.SignedAttrs.FullBytes[1:]...)
	out.Signature, out.SigAlg, out.DigestAlg = si.Signature, si.SigAlg.Algorithm, si.DigestAlg.Algorithm
	for rest := si.SignedAttrs.Bytes; len(rest) > 0; {
		var a attributeASN
		if rest, err = asn1.Unmarshal(rest, &a); err != nil {
			return nil, fmt.Errorf("signed attribute: %w", err)
		}
		if a.Type.Equal(oidMessageDigest) {
			if _, err := asn1.Unmarshal(a.Values.Bytes, &out.MessageDigst); err != nil {
				return nil, fmt.Errorf("message digest: %w", err)
			}
		}
	}
	var ias issuerAndSerial
	if _, err := asn1.Unmarshal(si.SID.FullBytes, &ias); err != nil {
		return nil, fmt.Errorf("signer identifier: %w", err)
	}
	for _, c := range out.Certs {
		if bytes.Equal(c.RawIssuer, ias.Issuer.FullBytes) && c.SerialNumber.Cmp(ias.Serial) == 0 {
			out.Signer = c
		}
	}
	if out.Signer == nil {
		return nil, fmt.Errorf("signer certificate not included")
	}
	return out, nil
}

// checkSignature verifies the signature over the signed attributes.
func (p *parsedCMS) checkSignature() error {
	if !p.DigestAlg.Equal(oidSHA256) {
		return fmt.Errorf("digest algorithm %v is not SHA-256", p.DigestAlg)
	}
	var alg x509.SignatureAlgorithm
	switch p.Signer.PublicKey.(type) {
	case *rsa.PublicKey:
		alg = x509.SHA256WithRSA
	case *ecdsa.PublicKey:
		alg = x509.ECDSAWithSHA256
	default:
		return fmt.Errorf("unsupported public key")
	}
	return p.Signer.CheckSignature(alg, p.SignedAttrs, p.Signature)
}
