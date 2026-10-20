// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

// Package signing produces and verifies PAdES (PDF) digital signatures for
// Records outputs. A Signer turns the SHA-256 of a PDF's signed byte ranges
// into a detached CMS signature; the PDF side (incremental update, visible
// signature block, byte ranges) is in pades.go and is the same for every
// provider. Providers come only from the environment: a local PKCS#12 or PEM
// key for UAT and testing, or a remote signing service that holds a Class 3
// DSC or fronts an Aadhaar eSign ASP. Without configuration signing is
// unavailable and says why. No account or credential is created here.
package signing

import (
	"bytes"
	"context"
	"crypto"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	"golang.org/x/crypto/pkcs12"
)

// Status says whether signing can be used and, when not, why.
type Status struct {
	Provider  string    `json:"provider"` // pkcs12 | pem | service | esign_asp | none
	Available bool      `json:"available"`
	Reason    string    `json:"reason,omitempty"`
	Subject   string    `json:"subject,omitempty"`
	Issuer    string    `json:"issuer,omitempty"`
	NotAfter  time.Time `json:"not_after,omitempty"`
	TestOnly  bool      `json:"test_only"` // a local key is for UAT and testing, not a recognised DSC
}

// Signer produces a detached CMS signature over a document digest.
type Signer interface {
	Status() Status
	// Certificate is the signer's certificate (for the visible block).
	Certificate() *x509.Certificate
	// SignDigest returns a DER CMS ContentInfo over the SHA-256 digest.
	SignDigest(ctx context.Context, digest []byte) ([]byte, error)
}

// ErrUnavailable is returned when no provider is configured.
var ErrUnavailable = errors.New("signing unavailable")

// LocalSigner signs with a key held by this process.
type LocalSigner struct {
	Key      crypto.Signer
	Cert     *x509.Certificate
	Chain    []*x509.Certificate
	Provider string
}

// Status of a local key.
func (l *LocalSigner) Status() Status {
	return Status{Provider: l.Provider, Available: true, Subject: l.Cert.Subject.String(), Issuer: l.Cert.Issuer.String(), NotAfter: l.Cert.NotAfter, TestOnly: true,
		Reason: "Local certificate: for UAT and testing. A recognised signature needs a Class 3 DSC or Aadhaar eSign through a signing service."}
}

// Certificate of a local key.
func (l *LocalSigner) Certificate() *x509.Certificate { return l.Cert }

// SignDigest builds the CMS locally.
func (l *LocalSigner) SignDigest(_ context.Context, digest []byte) ([]byte, error) {
	if time.Now().After(l.Cert.NotAfter) {
		return nil, fmt.Errorf("signing: certificate expired on %s", l.Cert.NotAfter.Format("2006-01-02"))
	}
	return BuildCMS(digest, l.Key, l.Cert, l.Chain)
}

// LoadPKCS12 reads a PKCS#12 file with one key and certificate. The Go
// decoder supports the PBE-SHA1-3DES / RC2 encodings (export with
// `openssl pkcs12 -export -certpbe PBE-SHA1-3DES -keypbe PBE-SHA1-3DES -macalg sha1`);
// for newer encodings use the PEM pair instead.
func LoadPKCS12(data []byte, password string) (*LocalSigner, error) {
	key, cert, err := pkcs12.Decode(data, password)
	if err != nil {
		return nil, fmt.Errorf("signing: PKCS#12: %w (export with PBE-SHA1-3DES or use a PEM certificate and key)", err)
	}
	ks, ok := key.(crypto.Signer)
	if !ok {
		return nil, fmt.Errorf("signing: PKCS#12 key cannot sign")
	}
	return &LocalSigner{Key: ks, Cert: cert, Chain: []*x509.Certificate{cert}, Provider: "pkcs12"}, nil
}

// LoadPEM reads a certificate chain (signer first) and a PKCS#8, PKCS#1 or EC key.
func LoadPEM(certPEM, keyPEM []byte) (*LocalSigner, error) {
	var chain []*x509.Certificate
	for rest := certPEM; ; {
		var b *pem.Block
		b, rest = pem.Decode(rest)
		if b == nil {
			break
		}
		if b.Type == "CERTIFICATE" {
			c, err := x509.ParseCertificate(b.Bytes)
			if err != nil {
				return nil, fmt.Errorf("signing: certificate: %w", err)
			}
			chain = append(chain, c)
		}
	}
	if len(chain) == 0 {
		return nil, fmt.Errorf("signing: no certificate in the PEM file")
	}
	kb, _ := pem.Decode(keyPEM)
	if kb == nil {
		return nil, fmt.Errorf("signing: no key in the PEM file")
	}
	var key any
	var err error
	switch kb.Type {
	case "PRIVATE KEY":
		key, err = x509.ParsePKCS8PrivateKey(kb.Bytes)
	case "RSA PRIVATE KEY":
		key, err = x509.ParsePKCS1PrivateKey(kb.Bytes)
	case "EC PRIVATE KEY":
		key, err = x509.ParseECPrivateKey(kb.Bytes)
	default:
		err = fmt.Errorf("unsupported key block %q", kb.Type)
	}
	if err != nil {
		return nil, fmt.Errorf("signing: key: %w", err)
	}
	ks, ok := key.(crypto.Signer)
	if !ok {
		return nil, fmt.Errorf("signing: key cannot sign")
	}
	return &LocalSigner{Key: ks, Cert: chain[0], Chain: chain, Provider: "pem"}, nil
}

// ServiceSigner calls a remote signing service: a Class 3 DSC held in an HSM
// or token by a signing provider, or an Aadhaar eSign ASP. The contract is
// deliberately small and provider-neutral: POST JSON
// {"digest_sha256": hex, "reason": text, "signer_reference": text} with a
// bearer token; the reply is {"cms": base64 DER ContentInfo}. A provider's
// own API is adapted to this behind its gateway.
type ServiceSigner struct {
	URL       string
	Token     string
	Reference string
	Cert      *x509.Certificate
	Client    *http.Client
}

// Status of the service.
func (s *ServiceSigner) Status() Status {
	st := Status{Provider: "service", Available: true}
	if s.Cert != nil {
		st.Subject, st.Issuer, st.NotAfter = s.Cert.Subject.String(), s.Cert.Issuer.String(), s.Cert.NotAfter
	}
	return st
}

// Certificate named for the service (may be nil until the first signature).
func (s *ServiceSigner) Certificate() *x509.Certificate { return s.Cert }

// SignDigest asks the service for a CMS signature.
func (s *ServiceSigner) SignDigest(ctx context.Context, digest []byte) ([]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel()
	body, _ := json.Marshal(map[string]string{"digest_sha256": hex.EncodeToString(digest), "reason": "Authorised signatory", "signer_reference": s.Reference})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, s.URL, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+s.Token)
	client := s.Client
	if client == nil {
		client = &http.Client{Timeout: 60 * time.Second}
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("signing service: %w", err)
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return nil, fmt.Errorf("signing service: %w", err)
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("signing service answered %d", resp.StatusCode)
	}
	var out struct {
		CMS string `json:"cms"`
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, fmt.Errorf("signing service reply: %w", err)
	}
	cms, err := base64.StdEncoding.DecodeString(out.CMS)
	if err != nil || len(cms) == 0 {
		return nil, fmt.Errorf("signing service reply has no CMS")
	}
	p, err := parseCMS(cms)
	if err != nil {
		return nil, fmt.Errorf("signing service CMS: %w", err)
	}
	if !bytes.Equal(p.MessageDigst, digest) {
		return nil, fmt.Errorf("signing service signed a different digest")
	}
	if s.Cert == nil {
		s.Cert = p.Signer
	}
	return cms, nil
}

// unavailable is the Signer used when nothing is configured.
type unavailable struct{ st Status }

func (u unavailable) Status() Status                 { return u.st }
func (u unavailable) Certificate() *x509.Certificate { return nil }
func (u unavailable) SignDigest(context.Context, []byte) ([]byte, error) {
	return nil, fmt.Errorf("%w: %s", ErrUnavailable, u.st.Reason)
}

// Unavailable returns a Signer that refuses with reason.
func Unavailable(provider, reason string) Signer {
	return unavailable{Status{Provider: provider, Reason: reason}}
}

// FromEnv builds the configured provider. Variables:
//
//	RECORDS_SIGN_PROVIDER = pkcs12 | pem | service | esign_asp (unset: signing off)
//	pkcs12:  RECORDS_SIGN_P12_FILE, RECORDS_SIGN_P12_PASSWORD_FILE
//	pem:     RECORDS_SIGN_CERT_FILE, RECORDS_SIGN_KEY_FILE
//	service: RECORDS_SIGN_SERVICE_URL (https), RECORDS_SIGN_SERVICE_TOKEN_FILE,
//	         RECORDS_SIGN_SERVICE_REFERENCE, optional RECORDS_SIGN_SERVICE_CERT_FILE
//
// Secrets are read from files so they never appear in the process list.
func FromEnv() Signer { return FromLookup(os.Getenv) }

// FromLookup is FromEnv reading the same names through getenv (the
// platform's provider settings supply it, with the environment as fallback).
func FromLookup(getenv func(string) string) Signer {
	p := strings.TrimSpace(getenv("RECORDS_SIGN_PROVIDER"))
	read := func(name string) ([]byte, string) {
		path := strings.TrimSpace(getenv(name))
		if path == "" {
			return nil, name + " is not set"
		}
		b, err := os.ReadFile(path) // #nosec G304 -- operator-configured path
		if err != nil {
			return nil, name + " cannot be read"
		}
		return b, ""
	}
	switch p {
	case "":
		return Unavailable("none", "No signing provider is configured. An administrator sets RECORDS_SIGN_PROVIDER with a certificate (UAT) or a DSC / eSign signing service.")
	case "pkcs12":
		data, why := read("RECORDS_SIGN_P12_FILE")
		if why != "" {
			return Unavailable(p, why)
		}
		pw, why := read("RECORDS_SIGN_P12_PASSWORD_FILE")
		if why != "" {
			return Unavailable(p, why)
		}
		s, err := LoadPKCS12(data, strings.TrimRight(string(pw), "\r\n"))
		if err != nil {
			return Unavailable(p, err.Error())
		}
		return s
	case "pem":
		c, why := read("RECORDS_SIGN_CERT_FILE")
		if why != "" {
			return Unavailable(p, why)
		}
		k, why := read("RECORDS_SIGN_KEY_FILE")
		if why != "" {
			return Unavailable(p, why)
		}
		s, err := LoadPEM(c, k)
		if err != nil {
			return Unavailable(p, err.Error())
		}
		return s
	case "service":
		u, err := url.Parse(strings.TrimSpace(getenv("RECORDS_SIGN_SERVICE_URL")))
		if err != nil || u.Scheme != "https" || u.Host == "" {
			return Unavailable(p, "RECORDS_SIGN_SERVICE_URL must be an https address")
		}
		tok, why := read("RECORDS_SIGN_SERVICE_TOKEN_FILE")
		if why != "" {
			return Unavailable(p, why)
		}
		s := &ServiceSigner{URL: u.String(), Token: strings.TrimSpace(string(tok)), Reference: getenv("RECORDS_SIGN_SERVICE_REFERENCE")}
		if c, _ := read("RECORDS_SIGN_SERVICE_CERT_FILE"); c != nil {
			if b, _ := pem.Decode(c); b != nil {
				s.Cert, _ = x509.ParseCertificate(b.Bytes)
			}
		}
		return s
	case "esign_asp":
		return Unavailable(p, "Aadhaar eSign needs an agreement with a licensed eSign Service Provider and the signer's OTP for each signature. Configure it as a signing service (RECORDS_SIGN_PROVIDER=service) once the agreement is in place.")
	}
	return Unavailable(p, fmt.Sprintf("Unknown signing provider %q", p))
}

// DigestHex is the hex SHA-256 of b.
func DigestHex(b []byte) string { s := sha256.Sum256(b); return hex.EncodeToString(s[:]) }
