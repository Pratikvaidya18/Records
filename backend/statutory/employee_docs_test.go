// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package statutory

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"fmt"
	"math/big"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"

	"interim-registers/library"
	"interim-registers/pdfdoc"
	"interim-registers/render"
	"interim-registers/signing"
	"interim-registers/workforce"
)

func empDocCatalogueEntry(t *testing.T, id string) workforce.FormatEntry {
	t.Helper()
	cat, err := library.Load()
	if err != nil {
		t.Fatal(err)
	}
	e, ok := cat.Get(id)
	if !ok {
		t.Fatalf("catalogue has no %s", id)
	}
	return e
}

func TestEmployeeDocKindFromCatalogue(t *testing.T) {
	cases := map[string]string{
		"otpl-goa-clra-form-xix-wage-slip":                                   DocWageSlip,
		"otpl-goa-mw-form-xi-wage-slips":                                     DocWageSlip,
		"karma-lc-central-code-wages-v-wage-slip":                            DocWageSlip,
		"otpl-goa-clra-form-xiv-employment-card":                             DocEmploymentCard,
		"otpl-goa-clra-form-xv-service-certificate":                          DocServiceCertificate,
		"otpl-goa-clra-form-o-leave-book":                                    DocLeaveCard,
		"otpl-gujarat-se-form-n-leave-book-word-pdf":                         DocLeaveCard,
		"otpl-andhra-pradesh-factories-form-15-register-of-leave-with-wages": DocLeaveCard,
		"karma-lc-central-code-oshwc-xx-register-for-leave-with-wages":       "",
		"otpl-goa-clra-form-xii-register-of-contractors":                     "",
	}
	for id, want := range cases {
		if got := EmployeeDocKind(empDocCatalogueEntry(t, id)); got != want {
			t.Errorf("%s: kind %q, want %q", id, got, want)
		}
	}
	if EmployeeDocKind(cardEntry("")) != DocEmploymentCard {
		t.Error("Karnataka Form XIV fixture not an employment card")
	}
}

type empDocFakePrinter struct {
	calls int
	htmls [][]byte
	pages []int
}

func (f *empDocFakePrinter) print(_ context.Context, html []byte, p render.PrintPlan) ([]byte, render.PrintInfo, error) {
	f.calls++
	f.htmls = append(f.htmls, html)
	f.pages = append(f.pages, len(p.Pages))
	pages := make([][]string, len(p.Pages))
	for i := range pages {
		pages[i] = []string{fmt.Sprintf("fake page %d of %s", i+1, render.Hash(html)[:12])}
	}
	return pdfdoc.SimplePDF(pages), render.PrintInfo{Engine: "fake", Planned: len(p.Pages)}, nil
}

func TestEmployeeDocsBulkWageSlipsAndCards(t *testing.T) {
	for _, id := range []string{"otpl-goa-clra-form-xix-wage-slip", "otpl-goa-mw-form-xi-wage-slips", "karma-lc-central-code-wages-v-wage-slip", "otpl-goa-clra-form-xiv-employment-card",
		"otpl-goa-clra-form-xv-service-certificate", "otpl-goa-clra-form-o-leave-book", "otpl-andhra-pradesh-factories-form-15-register-of-leave-with-wages"} {
		t.Run(id, func(t *testing.T) {
			req := syntheticRequest(empDocCatalogueEntry(t, id))
			req.Employees[0].AadhaarMasked = "123412341234"
			fp := &empDocFakePrinter{}
			res, err := New(Config{Print: fp.print}).RenderEmployeeDocs(context.Background(), req)
			if err != nil {
				t.Fatal(err)
			}
			n := len(req.Employees)
			if len(res.Docs) != n || fp.calls != 1 || fp.pages[0] != n {
				t.Fatalf("docs %d, print calls %d, pages %v", len(res.Docs), fp.calls, fp.pages)
			}
			zr, err := zip.NewReader(bytes.NewReader(res.ZIP), int64(len(res.ZIP)))
			if err != nil {
				t.Fatal(err)
			}
			pdfs := 0
			for _, f := range zr.File {
				if strings.HasPrefix(f.Name, "employees/") && strings.HasSuffix(f.Name, ".pdf") {
					pdfs++
				}
			}
			if pdfs != n || len(zr.File) != n+2 {
				t.Errorf("zip: %d employee PDFs, %d entries", pdfs, len(zr.File))
			}
			d0 := res.Docs[0]
			if one, err := pdfdoc.Parse(d0.PDF); err != nil {
				t.Fatalf("per-employee PDF: %v", err)
			} else if refs, _ := one.PageRefs(); len(refs) != 1 || !bytes.Contains(d0.PDF, []byte("fake page 1 of")) || !bytes.Contains(res.Docs[2].PDF, []byte("fake page 3 of")) {
				t.Error("per-employee PDF is not that employee's page")
			}
			if len(d0.VerificationHash) != 64 || !bytes.Contains(fp.htmls[0], []byte(d0.VerificationHash)) || !bytes.Contains(fp.htmls[0], []byte("Employee code "+d0.EmployeeCode)) || !bytes.Contains(fp.htmls[0], []byte("September 2026")) {
				t.Error("page does not carry employee code, period and verification hash")
			}
			if !bytes.Contains(fp.htmls[0], []byte("Asha Synthetic")) || bytes.Contains(fp.htmls[0], []byte("123412341234")) {
				t.Error("employee name missing or unmasked identifier printed")
			}
			if res.Manifest["document_count"] != n || res.Manifest["kind"] != EmployeeDocKind(req.Entry) {
				t.Errorf("manifest %v", res.Manifest)
			}
		})
	}
}

func TestEmployeeDocsWageSlipValuesAndRules(t *testing.T) {
	req := syntheticRequest(empDocCatalogueEntry(t, "otpl-goa-clra-form-xix-wage-slip"))
	// An employee without a wage record for the period gets no slip.
	req.Months = req.Months[1:]
	docs, _, err := PlanEmployeeDocs(req)
	if err != nil {
		t.Fatal(err)
	}
	if len(docs) != len(req.Employees)-1 || docs[0].EmployeeCode != "KD-002" {
		t.Fatalf("got %d slips, first %s", len(docs), docs[0].EmployeeCode)
	}
	got := map[string]string{}
	for _, f := range docs[0].Fields {
		got[f.Label] = f.Value
	}
	if got["Net Wages"] != "13200.50" || got["Basic"] != "12000.00" || got["Worker Name"] != "Bharat Synthetic" || got["Date of Payment"] == "" {
		t.Errorf("slip values %v", got)
	}
	// The hash changes when a printed value changes.
	req.Months[0].NetPaid = "13200.51"
	docs2, _, _ := PlanEmployeeDocs(req)
	if docs2[0].VerificationHash == docs[0].VerificationHash {
		t.Error("verification hash did not change with the net wages")
	}
	// Employment cards are issued to every workman on the roll.
	creq := syntheticRequest(cardEntry(""))
	creq.Months = nil
	cards, _, err := PlanEmployeeDocs(creq)
	if err != nil || len(cards) != len(creq.Employees) {
		t.Fatalf("cards %d err %v", len(cards), err)
	}
	if _, _, err := PlanEmployeeDocs(syntheticRequest(empDocCatalogueEntry(t, "otpl-goa-clra-form-xii-register-of-contractors"))); err == nil {
		t.Error("a register accepted by the employee document generator")
	}
	if MaskID("123412345678") != "XXXXXXXX5678" || MaskID("12") != "XX" {
		t.Error("mask")
	}
}

// TestEmployeeDocsChromium prints real PDFs when the pinned engine is configured.
func TestEmployeeDocsChromium(t *testing.T) {
	if os.Getenv("RECORDS_PDF_ENGINE") != "chromium" {
		t.Skip("RECORDS_PDF_ENGINE=chromium not set")
	}
	if _, err := exec.LookPath("pdftotext"); err != nil {
		t.Skip("pdftotext unavailable")
	}
	req := syntheticRequest(empDocCatalogueEntry(t, "otpl-goa-clra-form-xix-wage-slip"))
	req.Employees, req.Months = req.Employees[:4], req.Months[:4] // includes the Kannada name
	res, err := New(Config{}).RenderEmployeeDocs(context.Background(), req)
	if err != nil {
		t.Fatal(err)
	}
	if out := os.Getenv("RECORDS_EMPDOC_OUT"); out != "" {
		_ = os.WriteFile(out, res.Combined, 0o600)
	}
	cmd := exec.Command("pdftotext", "-layout", "-", "-")
	cmd.Stdin = bytes.NewReader(res.Docs[3].PDF)
	txt, err := cmd.Output()
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"WAGE SLIP", "KD-004", res.Docs[3].VerificationHash, kannadaName, "13200.50"} {
		if !strings.Contains(string(txt), want) {
			t.Errorf("PDF text lacks %q", want)
		}
	}
	// The extracted Chromium page signs and verifies, also with poppler.
	key, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	tmpl := &x509.Certificate{SerialNumber: big.NewInt(7), Subject: pkix.Name{CommonName: "Test Signatory (SYNTHETIC)"}, NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(time.Hour)}
	der, _ := x509.CreateCertificate(rand.Reader, tmpl, tmpl, key.Public(), key)
	cert, _ := x509.ParseCertificate(der)
	signed, _, err := signing.SignPDF(context.Background(), res.Docs[3].PDF, &signing.LocalSigner{Key: key, Cert: cert, Provider: "pem"}, signing.Appearance{Name: "Asha Rao", Designation: "HR Manager"})
	if err != nil {
		t.Fatal(err)
	}
	if rep := signing.VerifyPDF(signed); !rep.AllValid {
		t.Fatalf("signed slip does not verify: %+v", rep)
	}
	if path, err := exec.LookPath("pdfsig"); err == nil {
		f := t.TempDir() + "/signed.pdf"
		_ = os.WriteFile(f, signed, 0o600)
		out, _ := exec.Command(path, f).CombinedOutput()
		if !strings.Contains(string(out), "Signature is Valid") {
			t.Errorf("pdfsig: %s", out)
		}
	}
	if out := os.Getenv("RECORDS_EMPDOC_SIGNED_OUT"); out != "" {
		_ = os.WriteFile(out, signed, 0o600)
	}
}

// The OSH (Central) Rules 2026 rule 6 letter of appointment prints the sixteen
// particulars of the format, in order, with the employee's values.
func TestAppointmentLetterRule6Format(t *testing.T) {
	e := empDocCatalogueEntry(t, "res-central-code-oshwc-rule-6-letter-of-appointment")
	if EmployeeDocKind(e) != DocAppointmentLetter || len(e.HeaderFields) != 16 || e.FooterLines[0] != "Signature / Digital Signature of Employer" {
		t.Fatalf("entry %+v", e)
	}
	req := syntheticRequest(e)
	req.Period = "2026-09"
	req.Location.Registrations = map[string]string{"lin": "1-2345-6789-0"}
	req.Employees[1].Nature, req.Employees[1].AadhaarMasked, req.Employees[1].DOB = "fixed_term", "123412341234", "1990-02-01"
	req.Employees[1].NatureOfWork = "Material handling at the Peenya plant"
	docs, _, err := PlanEmployeeDocs(req)
	if err != nil {
		t.Fatal(err)
	}
	if len(docs) != len(req.Employees) {
		t.Fatalf("%d letters for %d employees", len(docs), len(req.Employees))
	}
	fp := &empDocFakePrinter{}
	res, err := New(Config{Print: fp.print}).RenderEmployeeDocs(context.Background(), req)
	if err != nil {
		t.Fatal(err)
	}
	html := string(fp.htmls[0])
	page := html[strings.Index(html, `data-employee="KD-002"`):]
	page = page[:strings.Index(page, `data-employee="KD-003"`)]
	last := 0
	for _, h := range e.HeaderFields {
		i := strings.Index(page, htmlEsc(h.Label))
		if i < last {
			t.Fatalf("particular %q missing or out of order", h.Label)
		}
		last = i
	}
	for _, want := range []string{"Bharat Synthetic", "1990-02-01", "XXXXXXXX1234", "1-2345-6789-0", "UAN 100900010001; Insurance No. 5300004401",
		"Fixed-term employment", "Employees&#39; Provident Fund Organisation: applicable; Employees&#39; State Insurance Corporation: applicable",
		"Applicable as provided in Chapter VI (Maternity Benefit)", "Material handling at the Peenya plant", "Signature / Digital Signature of Employer", "6. Letter of appointment to employee"} {
		if !strings.Contains(page, want) {
			t.Errorf("letter lacks %q", want)
		}
	}
	if strings.Contains(page, "123412341234") || len(res.Docs) != len(req.Employees) {
		t.Error("unmasked Aadhaar or wrong document count")
	}
}

func htmlEsc(s string) string {
	return strings.NewReplacer("&", "&amp;", "'", "&#39;", "<", "&lt;", ">", "&gt;", `"`, "&#34;").Replace(s)
}
