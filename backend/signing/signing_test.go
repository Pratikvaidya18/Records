// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package signing

import (
	"bytes"
	"context"
	"crypto"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"errors"
	"math/big"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"interim-registers/pdfdoc"
)

// testSigner makes a throwaway self-signed certificate (never a real DSC).
func testSigner(t *testing.T, key crypto.Signer) *LocalSigner {
	t.Helper()
	tmpl := &x509.Certificate{SerialNumber: big.NewInt(time.Now().UnixNano()), Subject: pkix.Name{CommonName: "Test Signatory (SYNTHETIC)", Organization: []string{"Records UAT"}},
		NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(24 * time.Hour), KeyUsage: x509.KeyUsageDigitalSignature | x509.KeyUsageContentCommitment}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, key.Public(), key)
	if err != nil {
		t.Fatal(err)
	}
	cert, _ := x509.ParseCertificate(der)
	return &LocalSigner{Key: key, Cert: cert, Chain: []*x509.Certificate{cert}, Provider: "pem"}
}

func rsaKey(t *testing.T) *rsa.PrivateKey {
	k, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	return k
}

func pdfsig(t *testing.T, pdf []byte) (string, bool) {
	t.Helper()
	path, err := exec.LookPath("pdfsig")
	if err != nil {
		return "", false
	}
	f := filepath.Join(t.TempDir(), "s.pdf")
	if err := os.WriteFile(f, pdf, 0o600); err != nil {
		t.Fatal(err)
	}
	out, _ := exec.Command(path, f).CombinedOutput()
	return string(out), true
}

func TestSignVerifyTamperRoundTrip(t *testing.T) {
	src := pdfdoc.SimplePDF([][]string{{"Wage slip KD-001 (SYNTHETIC)"}, {"Page 2"}})
	for name, key := range map[string]crypto.Signer{"rsa": rsaKey(t), "ecdsa": func() crypto.Signer { k, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader); return k }()} {
		t.Run(name, func(t *testing.T) {
			s := testSigner(t, key)
			signed, res, err := SignPDF(context.Background(), src, s, Appearance{Name: "Asha Rao", Designation: "HR Manager", Location: "Bengaluru"})
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.HasPrefix(signed, src) || res.DocumentSHA256 != DigestHex(src) || res.Field != "Signature1" {
				t.Fatalf("result %+v", res)
			}
			if !bytes.Contains(signed, []byte("(Digitally signed by Asha Rao)")) || !bytes.Contains(signed, []byte(res.DocumentSHA256[:32])) || !bytes.Contains(signed, []byte("(Reason: Authorised signatory)")) {
				t.Error("visible block lacks name, reason or document hash")
			}
			rep := VerifyPDF(signed)
			if !rep.AllValid || len(rep.Signatures) != 1 || !rep.Signatures[0].SelfSigned || rep.Signatures[0].SubFilter != "ETSI.CAdES.detached" || !rep.Signatures[0].CertValidAtSigning {
				t.Fatalf("verify %+v", rep)
			}
			out, ok := pdfsig(t, signed)
			t.Logf("pdfsig:\n%s", out)
			if ok && !strings.Contains(out, "Signature is Valid") {
				t.Errorf("pdfsig on signed file:\n%s", out)
			}
			// Tamper inside the signed range: the digest no longer matches.
			bad := append([]byte(nil), signed...)
			i := bytes.Index(bad, []byte("KD-001"))
			bad[i+3] = '9'
			rep = VerifyPDF(bad)
			if rep.AllValid || rep.Signatures[0].Valid || rep.Signatures[0].IntegrityOK {
				t.Fatalf("tampered file verified: %+v", rep)
			}
			out, ok = pdfsig(t, bad)
			t.Logf("pdfsig tampered:\n%s", out)
			if ok && strings.Contains(out, "Signature is Valid") {
				t.Errorf("pdfsig accepted the tampered file:\n%s", out)
			}
			// A second signature on the signed file (an incremental update) keeps both valid.
			twice, res2, err := SignPDF(context.Background(), signed, s, Appearance{Name: "Second Signatory", Designation: "Director"})
			if err != nil {
				t.Fatal(err)
			}
			rep = VerifyPDF(twice)
			if res2.Field != "Signature2" || len(rep.Signatures) != 2 || !rep.AllValid || !rep.Signatures[0].ModifiedAfter {
				t.Fatalf("second signature %+v", rep)
			}
			// Appending bytes after the last signature is reported.
			rep = VerifyPDF(append(append([]byte(nil), signed...), []byte("\n% appended\n")...))
			if rep.AllValid || !rep.Signatures[0].ModifiedAfter {
				t.Fatalf("appended bytes not reported: %+v", rep)
			}
		})
	}
	if rep := VerifyPDF(src); rep.Signed || rep.Summary != "Not signed." {
		t.Errorf("unsigned %+v", rep)
	}
}

func TestProvidersFromEnvAndFiles(t *testing.T) {
	t.Setenv("RECORDS_SIGN_PROVIDER", "")
	if st := FromEnv().Status(); st.Available || !strings.Contains(st.Reason, "No signing provider") {
		t.Errorf("unset: %+v", st)
	}
	_, _, err := SignPDF(context.Background(), pdfdoc.SimplePDF([][]string{{"x"}}), FromEnv(), Appearance{})
	if !errors.Is(err, ErrUnavailable) {
		t.Errorf("unavailable signer signed: %v", err)
	}
	t.Setenv("RECORDS_SIGN_PROVIDER", "esign_asp")
	if st := FromEnv().Status(); st.Available || !strings.Contains(st.Reason, "eSign Service Provider") {
		t.Errorf("esign: %+v", st)
	}
	// PEM pair.
	dir := t.TempDir()
	key := rsaKey(t)
	s := testSigner(t, key)
	kb, _ := x509.MarshalPKCS8PrivateKey(key)
	certFile, keyFile := filepath.Join(dir, "c.pem"), filepath.Join(dir, "k.pem")
	_ = os.WriteFile(certFile, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: s.Cert.Raw}), 0o600)
	_ = os.WriteFile(keyFile, pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: kb}), 0o600)
	t.Setenv("RECORDS_SIGN_PROVIDER", "pem")
	t.Setenv("RECORDS_SIGN_CERT_FILE", certFile)
	t.Setenv("RECORDS_SIGN_KEY_FILE", keyFile)
	if st := FromEnv().Status(); !st.Available || !st.TestOnly || !strings.Contains(st.Subject, "Test Signatory") {
		t.Errorf("pem: %+v", st)
	}
	// PKCS#12 exported by openssl with the encodings the Go decoder reads.
	if _, err := exec.LookPath("openssl"); err == nil {
		p12 := filepath.Join(dir, "t.p12")
		pw := filepath.Join(dir, "pw")
		_ = os.WriteFile(pw, []byte("test-only-password\n"), 0o600)
		out, err := exec.Command("openssl", "pkcs12", "-export", "-in", certFile, "-inkey", keyFile, "-out", p12, "-passout", "pass:test-only-password",
			"-certpbe", "PBE-SHA1-3DES", "-keypbe", "PBE-SHA1-3DES", "-macalg", "sha1").CombinedOutput()
		if err != nil {
			t.Logf("openssl could not export a PKCS#12 test file: %v %s", err, out)
		} else {
			t.Setenv("RECORDS_SIGN_PROVIDER", "pkcs12")
			t.Setenv("RECORDS_SIGN_P12_FILE", p12)
			t.Setenv("RECORDS_SIGN_P12_PASSWORD_FILE", pw)
			sg := FromEnv()
			if st := sg.Status(); !st.Available || st.Provider != "pkcs12" {
				t.Fatalf("pkcs12: %+v", st)
			}
			signed, _, err := SignPDF(context.Background(), pdfdoc.SimplePDF([][]string{{"p12"}}), sg, Appearance{Name: "P12 Test"})
			if err != nil || !VerifyPDF(signed).AllValid {
				t.Errorf("pkcs12 signature: %v", err)
			}
		}
	}
}

func TestServiceSignerContract(t *testing.T) {
	local := testSigner(t, rsaKey(t))
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer test-token" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		var in struct {
			Digest string `json:"digest_sha256"`
		}
		_ = json.NewDecoder(r.Body).Decode(&in)
		dg, _ := hex.DecodeString(in.Digest)
		cms, err := local.SignDigest(r.Context(), dg)
		if err != nil {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]string{"cms": base64.StdEncoding.EncodeToString(cms)})
	}))
	defer srv.Close()
	s := &ServiceSigner{URL: srv.URL, Token: "test-token", Client: srv.Client()}
	signed, res, err := SignPDF(context.Background(), pdfdoc.SimplePDF([][]string{{"service"}}), s, Appearance{Name: "Service Signatory"})
	if err != nil {
		t.Fatal(err)
	}
	if res.Provider != "service" || !VerifyPDF(signed).AllValid {
		t.Errorf("service signature %+v", res)
	}
	bad := &ServiceSigner{URL: srv.URL, Token: "wrong", Client: srv.Client()}
	if _, _, err := SignPDF(context.Background(), pdfdoc.SimplePDF([][]string{{"x"}}), bad, Appearance{}); err == nil {
		t.Error("rejected token accepted")
	}
}
