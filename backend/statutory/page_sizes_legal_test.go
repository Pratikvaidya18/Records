package statutory

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"testing"
)

// Legal and Foolscap page sizes in the builder page setup.
func TestPageSetupAcceptsLegalAndFoolscap(t *testing.T) {
	for _, size := range []string{"", "auto", "A4", "A3", "Legal", "Foolscap"} {
		for _, o := range []string{"", "portrait", "landscape"} {
			if err := (PageSetup{MinSize: size, Orientation: o}).Validate(); err != nil {
				t.Errorf("size %q orientation %q rejected: %v", size, o, err)
			}
		}
	}
	for _, size := range []string{"B5", "legal", "foolscap", "Letter", "Tabloid"} {
		if (PageSetup{MinSize: size}).Validate() == nil {
			t.Errorf("invalid size %q accepted", size)
		}
	}
	if (PageSetup{MinSize: "Legal", Orientation: "sideways"}).Validate() == nil {
		t.Error("invalid orientation accepted")
	}
	for _, size := range []string{"", "auto", "A4", "A3"} {
		if _, ok := (PageSetup{MinSize: size}).FixedPaper("landscape"); ok {
			t.Errorf("%q treated as a fixed paper", size)
		}
	}
}

func TestFixedPaperPlansLegalAndFoolscap(t *testing.T) {
	wide := syntheticRequest(musterEntry("x"))
	for _, tc := range []struct{ size, o, want string }{
		{"Legal", "landscape", "legal_landscape"},
		{"Foolscap", "landscape", "foolscap_landscape"},
	} {
		in, err := New(Config{}).Inspect(WithPageSetup(context.Background(), PageSetup{MinSize: tc.size, Orientation: tc.o}), wide)
		if err != nil || in.PageSize != tc.want {
			t.Errorf("%s %s: page %q err %v, want %s", tc.size, tc.o, in.PageSize, err, tc.want)
		}
	}
	narrow := syntheticRequest(finesEntry("x"))
	for _, tc := range []struct{ size, o, want string }{
		{"Legal", "portrait", "legal_portrait"},
		{"Foolscap", "portrait", "foolscap_portrait"},
	} {
		in, err := New(Config{}).Inspect(WithPageSetup(context.Background(), PageSetup{MinSize: tc.size, Orientation: tc.o}), narrow)
		if err != nil || in.PageSize != tc.want {
			t.Errorf("%s %s: page %q err %v, want %s", tc.size, tc.o, in.PageSize, err, tc.want)
		}
	}
	// A fixed paper is not moved to another paper: the 45-column muster roll in
	// portrait is reported, not printed on a wider page.
	in, err := New(Config{}).Inspect(WithPageSetup(context.Background(), PageSetup{MinSize: "Legal", Orientation: "portrait"}), wide)
	if err == nil && in.PageSize != "" {
		t.Errorf("wide register on Legal portrait planned as %s", in.PageSize)
	}
	in, err = New(Config{}).Inspect(context.Background(), wide)
	if err != nil || in.PageSize != "foolscap_landscape" {
		t.Errorf("auto page for muster: %v %v", in.PageSize, err)
	}
}

var mediaBoxRe = regexp.MustCompile(`/MediaBox\s*\[\s*([-\d.]+)\s+([-\d.]+)\s+([-\d.]+)\s+([-\d.]+)\s*\]`)

func mediaBoxes(pdf []byte) [][2]float64 {
	var out [][2]float64
	for _, m := range mediaBoxRe.FindAllSubmatch(pdf, -1) {
		f := func(b []byte) float64 { v, _ := strconv.ParseFloat(string(b), 64); return v }
		out = append(out, [2]float64{f(m[3]) - f(m[1]), f(m[4]) - f(m[2])})
	}
	return out
}

// supportedHeadlessShell finds the Playwright/puppeteer chrome-headless-shell
// (the supported test browser for statutory PDF printing).
func supportedHeadlessShell(t *testing.T) string {
	home, _ := os.UserHomeDir()
	for _, pat := range []string{
		filepath.Join(home, ".cache", "puppeteer", "chrome-headless-shell", "*", "chrome-headless-shell-*", "chrome-headless-shell"),
		filepath.Join(home, ".cache", "ms-playwright", "chromium_headless_shell-*", "chrome-*-headless-shell", "chrome-headless-shell"),
	} {
		m, _ := filepath.Glob(pat)
		sort.Strings(m)
		for i := len(m) - 1; i >= 0; i-- {
			if fi, err := os.Stat(m[i]); err == nil && fi.Mode().IsRegular() {
				return m[i]
			}
		}
	}
	t.Fatal("no Playwright/puppeteer chrome-headless-shell found; set RECORDS_STATUTORY_TEST_CHROMIUM to it")
	return ""
}

func TestLegalAndFoolscapLandscapePDF(t *testing.T) {
	// Statutory HTML printing needs the pinned Chromium engine; the default
	// engine (PyMuPDF) refuses it with PDF_ENGINE_UNAVAILABLE on
	// RECORDS_PDF_ENGINE. Use the browser named in
	// RECORDS_STATUTORY_TEST_CHROMIUM, else the Playwright/puppeteer
	// chrome-headless-shell, which is the supported test browser. The box's
	// google-chrome hangs on headless print-to-pdf under load, so it is not
	// used as a fallback.
	chrome := os.Getenv("RECORDS_STATUTORY_TEST_CHROMIUM")
	if chrome == "" {
		chrome = supportedHeadlessShell(t)
	}
	raw, err := os.ReadFile(chrome)
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(raw)
	t.Setenv("RECORDS_PDF_ENGINE", "chromium")
	t.Setenv("RECORDS_CHROMIUM_PATH", chrome)
	t.Setenv("RECORDS_CHROMIUM_SHA256", hex.EncodeToString(sum[:]))
	if _, err := exec.LookPath("pdftotext"); err != nil {
		t.Skip("pdftotext not installed")
	}
	req := syntheticRequest(musterEntry("x"))
	for i := 0; i < 3; i++ {
		more := syntheticRequest(musterEntry("x"))
		for j := range more.Employees {
			e := more.Employees[j]
			e.Code = fmt.Sprintf("%s-B%d", e.Code, i+2)
			more.Months[j].EmployeeCode = e.Code
			req.Employees = append(req.Employees, e)
			req.Months = append(req.Months, more.Months[j])
		}
	}
	for _, tc := range []struct {
		size string
		w, h float64
	}{{"Legal", 1008, 612}, {"Foolscap", 936, 612}} {
		res, err := New(Config{SkipXLSX: true}).Render(WithPageSetup(context.Background(), PageSetup{MinSize: tc.size, Orientation: "landscape"}), req)
		if err != nil {
			t.Fatalf("%s landscape render: %v", tc.size, err)
		}
		boxes := mediaBoxes(res.PDF)
		if len(boxes) < 2 {
			t.Fatalf("%s: %d page(s), want at least 2 to check the repeated header", tc.size, len(boxes))
		}
		for i, b := range boxes {
			if b[0] < tc.w-1 || b[0] > tc.w+1 || b[1] < tc.h-1 || b[1] > tc.h+1 {
				t.Errorf("%s page %d MediaBox %.2f x %.2f, want %.0f x %.0f", tc.size, i+1, b[0], b[1], tc.w, tc.h)
			}
		}
		p1 := pdfPageText(t, res.PDF, 1)
		p2 := pdfPageText(t, res.PDF, 2)
		if !hasHeading(p1) {
			t.Errorf("%s page 1 has no column heading (blank?):\n%s", tc.size, p1)
		}
		if !hasHeading(p2) {
			t.Errorf("%s page 2 does not repeat the column headings:\n%s", tc.size, p2)
		}
		if !strings.Contains(p2, "KD-") {
			t.Errorf("%s page 2 has no employee rows:\n%s", tc.size, p2)
		}
		t.Logf("%s landscape: %d pages, MediaBox page 1 %.2f x %.2f pt", tc.size, len(boxes), boxes[0][0], boxes[0][1])
		if d := os.Getenv("RECORDS_STATUTORY_SAMPLE_DIR"); d != "" {
			os.MkdirAll(d, 0700)
			os.WriteFile(filepath.Join(d, tc.size+"-landscape.pdf"), res.PDF, 0600)
		}
	}
}

// hasHeading reports whether a page prints the column headings. pdftotext
// -layout wraps "Name of employee" over two lines, so spaces are ignored.
func hasHeading(page string) bool {
	flat := strings.Join(strings.Fields(page), "")
	return strings.Contains(flat, "Nameof") && strings.Contains(flat, "Remark")
}
