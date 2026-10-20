// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package statutory

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"testing"

	"interim-registers/render"
)

func profileRender(t *testing.T, id string, cfg Config) ([]byte, render.PrintPlan, map[string]any, []byte) {
	t.Helper()
	p, ok := PrintProfileByID(id)
	if !ok {
		t.Fatalf("no profile %s", id)
	}
	p.OpenedBy = "Asha Rao, HR Manager (SYNTHETIC)"
	var html []byte
	var plan render.PrintPlan
	if cfg.Print == nil {
		cfg.Print = func(_ context.Context, h []byte, pp render.PrintPlan) ([]byte, render.PrintInfo, error) {
			html, plan = h, pp
			return []byte("%PDF-1.7 fake"), render.PrintInfo{Planned: len(pp.Pages)}, nil
		}
	}
	cfg.SkipXLSX = true
	req := syntheticRequest(finesEntry(""))
	res, err := New(cfg).Render(WithPrintProfile(context.Background(), p), req)
	if err != nil {
		t.Fatal(err)
	}
	return html, plan, res.Manifest, res.PDF
}

func TestBoundRegisterProfileSerialsCertificateAndBlankPages(t *testing.T) {
	html, plan, man, _ := profileRender(t, "bound_register_fixed", Config{})
	if len(plan.Pages) != 24 {
		t.Fatalf("planned %d pages, want the fixed book of 24", len(plan.Pages))
	}
	pp := man["print_profile"].(map[string]any)
	front, blank := pp["opening_certificate_pages"].(int), pp["blank_ruled_pages"].(int)
	if front != 1 || blank < 1 || man["pages"] != 24 {
		t.Fatalf("profile manifest %v pages %v", pp, man["pages"])
	}
	s := string(html)
	for _, want := range []string{
		"Certificate of opening",
		"This register contains 24 pages, serially numbered 1 to 24",
		"Opened on 18 Oct 2026 by Asha Rao, HR Manager (SYNTHETIC).",
		"Page 1 of register Form XXI, 2026, Sheet No. XXI/2026/0001 · continued on page 2",
		"Page 2 of register Form XXI, 2026, Sheet No. XXI/2026/0002",
		"Page 24 of register Form XXI, 2026, Sheet No. XXI/2026/0024<",
		"Page 24 of 24",
	} {
		if !strings.Contains(s, want) {
			t.Errorf("HTML lacks %q", want)
		}
	}
	if n := strings.Count(s, `data-kind="blank-ruled"`); n != blank {
		t.Errorf("%d blank ruled pages written, manifest says %d", n, blank)
	}
	if strings.Count(s, `class="pg"`) != 24 {
		t.Errorf("page divs %d", strings.Count(s, `class="pg"`))
	}
	// 18 mm binding margin on the inner (left) side: 28 pt + 51.02 pt.
	if !strings.Contains(s, ".ct{position:absolute;z-index:1;left:79.02pt") {
		t.Error("binding margin not applied")
	}
}

func TestPrintProfileSizesAndStandard(t *testing.T) {
	_, plan, _, _ := profileRender(t, "bound_register_legal", Config{})
	for _, p := range plan.Pages {
		if p.Name != render.LegalPortrait.Name && p.Name != render.LegalLandscape.Name {
			t.Fatalf("legal profile printed on %s", p.Name)
		}
	}
	_, plan, _, _ = profileRender(t, "bound_register_a3", Config{})
	if plan.Pages[0].Name != render.A3Landscape.Name {
		t.Fatalf("A3 profile printed on %s", plan.Pages[0].Name)
	}
	html, plan, man, _ := profileRender(t, "standard", Config{})
	if strings.Contains(string(html), "Certificate of opening") || strings.Contains(string(html), "Sheet No.") || man["print_profile"].(map[string]any)["blank_ruled_pages"] != 0 {
		t.Error("standard profile added pages or serials")
	}
	if len(plan.Pages) != man["pages"] {
		t.Errorf("pages %d vs manifest %v", len(plan.Pages), man["pages"])
	}
}

// TestBoundRegisterChromium prints the fixed book with the pinned engine.
func TestBoundRegisterChromium(t *testing.T) {
	if os.Getenv("RECORDS_PDF_ENGINE") != "chromium" {
		t.Skip("RECORDS_PDF_ENGINE=chromium not set")
	}
	if _, err := exec.LookPath("pdftotext"); err != nil {
		t.Skip("pdftotext unavailable")
	}
	_, _, _, pdf := profileRender(t, "bound_register_fixed", Config{Print: render.PrintHTML})
	if out := os.Getenv("RECORDS_PROFILE_OUT"); out != "" {
		_ = os.WriteFile(out, pdf, 0o600)
	}
	cmd := exec.Command("pdftotext", "-f", "1", "-l", "3", "-", "-")
	cmd.Stdin = bytes.NewReader(pdf)
	txt, err := cmd.Output()
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"This register contains 24 pages", "Page 2 of register Form XXI, 2026", "Sheet No. XXI/2026/0003"} {
		if !strings.Contains(strings.Join(strings.Fields(string(txt)), " "), want) {
			t.Errorf("PDF text lacks %q", want)
		}
	}
}

func TestVolumeNumberingRunsOnAcrossMonths(t *testing.T) {
	p, _ := PrintProfileByID("bound_register_volume")
	render1 := func(start int) (string, render.PrintPlan, map[string]any) {
		q := p
		q.Volume, q.StartPage, q.OpenedBy = 1, start, "Asha Rao, HR Manager (SYNTHETIC)"
		var html []byte
		var plan render.PrintPlan
		cfg := Config{SkipXLSX: true, Print: func(_ context.Context, h []byte, pp render.PrintPlan) ([]byte, render.PrintInfo, error) {
			html, plan = h, pp
			return []byte("%PDF-1.7 fake"), render.PrintInfo{}, nil
		}}
		res, err := New(cfg).Render(WithPrintProfile(context.Background(), q), syntheticRequest(finesEntry("")))
		if err != nil {
			t.Fatal(err)
		}
		return string(html), plan, res.Manifest["print_profile"].(map[string]any)
	}
	// First month opens the volume with the certificate on page 1.
	h1, plan1, m1 := render1(1)
	if !strings.Contains(h1, "Certificate of opening") || !strings.Contains(h1, "This is volume 1 of this register for 2026. It contains 200 pages") {
		t.Fatal("first month does not open the volume")
	}
	if m1["first_page"] != 1 || m1["last_page"] != len(plan1.Pages) || m1["volume"] != 1 || m1["numbering"] != "volume" {
		t.Fatalf("manifest %v", m1)
	}
	if !strings.Contains(h1, "Page 2 of register Form XXI, 2026, volume 1, Sheet No. XXI/2026/V1/0002") || !strings.Contains(h1, "of 200") {
		t.Error("serial header or volume footer missing")
	}
	// The next month continues where the first ended, without a certificate.
	next := len(plan1.Pages) + 1
	h2, plan2, m2 := render1(next)
	if strings.Contains(h2, "Certificate of opening") {
		t.Error("a continuing month repeats the opening certificate")
	}
	want := fmt.Sprintf("Page %d of register Form XXI, 2026, volume 1, Sheet No. XXI/2026/V1/%04d", next, next)
	if !strings.Contains(h2, want) || m2["first_page"] != next || m2["last_page"] != next-1+len(plan2.Pages) {
		t.Errorf("continuation: want %q, manifest %v", want, m2)
	}
	if strings.Contains(h2, `data-kind="blank-ruled"`) {
		t.Error("volume numbering must not pad with blank pages")
	}
}
