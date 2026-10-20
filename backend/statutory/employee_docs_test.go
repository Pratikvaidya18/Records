// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package statutory

import (
	"archive/zip"
	"bytes"
	"context"
	"os"
	"os/exec"
	"strings"
	"testing"

	"interim-registers/library"
	"interim-registers/render"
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
		"otpl-goa-clra-form-xix-wage-slip":          DocWageSlip,
		"otpl-goa-mw-form-xi-wage-slips":            DocWageSlip,
		"karma-lc-central-code-wages-v-wage-slip":   DocWageSlip,
		"otpl-goa-clra-form-xiv-employment-card":    DocEmploymentCard,
		"otpl-goa-clra-form-xv-service-certificate": "",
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
	return []byte("%PDF-1.7 fake " + render.Hash(html)), render.PrintInfo{Engine: "fake", Planned: len(p.Pages)}, nil
}

func TestEmployeeDocsBulkWageSlipsAndCards(t *testing.T) {
	for _, id := range []string{"otpl-goa-clra-form-xix-wage-slip", "otpl-goa-mw-form-xi-wage-slips", "karma-lc-central-code-wages-v-wage-slip", "otpl-goa-clra-form-xiv-employment-card"} {
		t.Run(id, func(t *testing.T) {
			req := syntheticRequest(empDocCatalogueEntry(t, id))
			req.Employees[0].AadhaarMasked = "123412341234"
			fp := &empDocFakePrinter{}
			res, err := New(Config{Print: fp.print}).RenderEmployeeDocs(context.Background(), req)
			if err != nil {
				t.Fatal(err)
			}
			n := len(req.Employees)
			if len(res.Docs) != n || fp.calls != n+1 || fp.pages[n] != n || fp.pages[0] != 1 {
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
	if _, _, err := PlanEmployeeDocs(syntheticRequest(empDocCatalogueEntry(t, "otpl-goa-clra-form-xv-service-certificate"))); err == nil {
		t.Error("service certificate accepted by the slip/card generator")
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
}
