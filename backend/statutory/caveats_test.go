// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package statutory

import (
	"archive/zip"
	"bytes"
	"context"
	"io"
	"os/exec"
	"strings"
	"testing"

	"interim-registers/library"
	"interim-registers/render"
)

func TestPrintedFooterLine(t *testing.T) {
	for in, want := range map[string]string{
		"Form IV | Central | From 08-05-2026 · Official source verified":                                                                      "Form IV | Central | From 08-05-2026",
		"Ref: Karma Labour Code format (Code for OSHWC) | Source: Karma format library | Status: Karma format - not yet verified vs official": "", // library origin labels are not printed
		"Ref: Karma format (template_library_v3) | Source: Karma format library | Ref: Code on Wages (Gujarat) Rules, 2021, Form IV":          "Ref: Code on Wages (Gujarat) Rules, 2021, Form IV",
		"Form III | Central | Old law - up to 20-11-2025 (see sheet note) · Ref: Karma Labour Code format (Code on Wages)":                    "Form III | Central | Old law - up to 20-11-2025 (see sheet note)",
		"Form VIII | Telangana | Code from 21-11-2025; state rules: unknown · Karma format - not yet verified vs official":                    "Form VIII | Telangana | Code from 21-11-2025; state rules: unknown",
		"Form VI | Assam | Draft rules - not in force · DRAFT rules (3rd-party copy, OCR) - not in force":                                     "Form VI | Assam | Draft rules - not in force",
		"Form II | Goa | Official source (OCR text) - verify":                                                                                 "Form II | Goa",
		"Note: wages are paid by the 7th · Marital status: as declared":                                                                       "Note: wages are paid by the 7th · Marital status: as declared",
		"Official source verified": "",
	} {
		if got := printedFooterLine(in); got != want {
			t.Errorf("%q -> %q, want %q", in, got, want)
		}
	}
	lines := []string{"Official source verified", "Form IV | Central"}
	if got := printedFooterLines(lines); len(got) != 1 || got[0] != "Form IV | Central" || lines[0] != "Official source verified" {
		t.Errorf("lines %q (input %q)", got, lines)
	}
}

// Registers (PDF and Karma Pack XLSX) print no disclaimer or source-verification label.
func TestRegisterPrintsNoDisclaimers(t *testing.T) {
	if exec.Command("python3", "-I", "-c", "import openpyxl").Run() != nil {
		t.Skip("python3 with openpyxl unavailable")
	}
	// The data-warning status prints only with the optional footer note
	// (layout.go FooterNote, off by default; TestRegisterFooterNoteOffByDefault).
	defer func(v bool) { FooterNote = v }(FooterNote)
	FooterNote = true
	lib, err := library.Load()
	if err != nil {
		t.Fatal(err)
	}
	banned := []string{"not legally certified", "Official source verified", "not yet verified", "Status: ", "3rd-party"}
	for id, keep := range map[string]string{
		"karma-lc-central-code-wages-iv-register-of-wages-overtime-advances-fine":  "Form IV | Central | From 08-05-2026",
		"karma-lc-telangana-code-wages-i-register-of-wages-overtime-fine-deductio": "Form I | Telangana | Code from 21-11-2025",
	} {
		var html []byte
		fake := func(ctx context.Context, h []byte, p render.PrintPlan) ([]byte, render.PrintInfo, error) {
			html = h
			return []byte("%PDF-1.4 fake"), render.PrintInfo{Engine: "fake", Planned: len(p.Pages)}, nil
		}
		r := New(Config{FormatsDir: formatsSourceDir(t), Print: fake})
		e, ok := lib.Get(id)
		if !ok {
			t.Fatalf("no entry %s", id)
		}
		req := syntheticRequest(e)
		req.Status = "Starter checks found anomalies in this data."
		res, err := r.Render(context.Background(), req)
		if err != nil {
			t.Fatal(err)
		}
		h := string(html)
		if !strings.Contains(h, keep) || !strings.Contains(h, "Starter checks found anomalies in this data.") {
			t.Errorf("%s: footer or data warning missing", id)
		}
		texts := map[string]string{"pdf html": h}
		zr, err := zip.NewReader(bytes.NewReader(res.XLSX), int64(len(res.XLSX)))
		if err != nil {
			t.Fatal(err)
		}
		for _, f := range zr.File {
			if strings.HasSuffix(f.Name, ".xml") {
				rc, _ := f.Open()
				b, _ := io.ReadAll(rc)
				rc.Close()
				texts[f.Name] = string(b)
			}
		}
		for where, s := range texts {
			for _, b := range banned {
				if strings.Contains(s, b) {
					t.Errorf("%s %s prints %q", id, where, b)
				}
			}
		}
	}
}
