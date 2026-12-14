// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package statutory

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"interim-registers/library"
	"interim-registers/render"
)

// countRuledRowsPy counts the empty ruled rows of a hand-entry PDF the way
// the staging retest does (pdfplumber): the rows of the page's table minus
// the 2 heading rows (column headings and column numbers) and the closing
// note row.
const countRuledRowsPy = `
import sys, pdfplumber
pdf = pdfplumber.open(sys.argv[1])
t = pdf.pages[0].find_tables()[0]
ruled = t.rows[2:-1]
note = " ".join(w["text"] for w in pdf.pages[0].crop(t.rows[-1].bbox).extract_words())
hs = [r.bbox[3] - r.bbox[1] for r in ruled]
print(len(pdf.pages), len(t.rows), len(ruled), "note" if "Register for entries made by hand" in note else "nonote", "%.1f" % min(hs), "%.1f" % max(hs))
`

// TestHandEntryRuledRowsInPDF renders the three TN hand-entry copies to PDF
// and asserts the exact number of writable ruled rows: Form II 25, XVIII-E
// 13, XVIII-F 13, each on one page with the hand-entry note under the rows.
func TestHandEntryRuledRowsInPDF(t *testing.T) {
	if _, err := exec.LookPath("python3"); err != nil {
		t.Skip("python3 not installed")
	}
	if err := exec.Command("python3", "-c", "import pdfplumber").Run(); err != nil {
		t.Skip("python3 pdfplumber not installed")
	}
	lib, err := library.Load()
	if err != nil {
		t.Fatal(err)
	}
	r := New(Config{FormatsDir: formatsSourceDir(t), SkipXLSX: true})
	// HTML printing needs the pinned Chromium engine. Use the configured
	// Chromium, else the box's Chrome; skip when neither is available.
	if os.Getenv("RECORDS_PDF_ENGINE") != "chromium" {
		chrome := os.Getenv("RECORDS_CHROMIUM_PATH")
		if chrome == "" {
			for _, c := range []string{
				"/home/box/.cache/puppeteer/chrome-headless-shell/linux-158.0.8127.88/chrome-headless-shell-linux64/chrome-headless-shell",
				"/opt/google/chrome/chrome",
			} {
				if _, err := os.Stat(c); err == nil {
					chrome = c
					break
				}
			}
		}
		f, err := os.Open(chrome)
		if err != nil {
			t.Skip("no Chromium executable for PDF printing")
		}
		h := sha256.New()
		_, err = io.Copy(h, f)
		f.Close()
		if err != nil {
			t.Fatal(err)
		}
		t.Setenv("RECORDS_PDF_ENGINE", "chromium")
		t.Setenv("RECORDS_CHROMIUM_PATH", chrome)
		t.Setenv("RECORDS_CHROMIUM_SHA256", hex.EncodeToString(h.Sum(nil)))
	}
	dir := t.TempDir()
	for _, id := range []string{ir2ID, x18eID, x18fID} {
		e, ok := lib.Get(id)
		if !ok {
			t.Fatalf("%s missing", id)
		}
		t.Run(id, func(t *testing.T) {
			res, err := r.Render(context.Background(), syntheticRequest(e))
			if err != nil {
				var be *render.BlockedError
				if errors.As(err, &be) {
					t.Logf("blockers: %+v", be.Blockers)
				}
				t.Fatal(err)
			}
			if !bytes.HasPrefix(res.PDF, []byte("%PDF")) {
				t.Skip("no real PDF printer available")
			}
			if d := os.Getenv("TN_ROWS_PDF_DIR"); d != "" {
				dir = d
			}
			p := filepath.Join(dir, id+".pdf")
			if err := os.WriteFile(p, res.PDF, 0o644); err != nil {
				t.Fatal(err)
			}
			out, err := exec.Command("python3", "-c", countRuledRowsPy, p).CombinedOutput()
			if err != nil {
				t.Fatalf("pdfplumber: %v: %s", err, out)
			}
			f := strings.Fields(string(out))
			if len(f) != 6 {
				t.Fatalf("unexpected count output %q", out)
			}
			pages, _ := strconv.Atoi(f[0])
			ruled, _ := strconv.Atoi(f[2])
			want := handEntryWantRows[id]
			if ruled != want {
				t.Errorf("PDF ruled empty rows = %d, want exactly %d (table rows %s)", ruled, want, f[1])
			}
			if pages != 1 {
				t.Errorf("pages = %d, want 1", pages)
			}
			if f[3] != "note" {
				t.Error("hand-entry note is not the last table row")
			}
			t.Logf("pages %d, table rows %s, ruled rows %d (want %d), row heights %s-%s pt", pages, f[1], ruled, want, f[4], f[5])
		})
	}
}
