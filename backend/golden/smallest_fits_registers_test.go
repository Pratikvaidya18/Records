package golden

import (
	"context"
	"os"
	"regexp"
	"strconv"
	"testing"

	"interim-registers/library"
	"interim-registers/render"
	"interim-registers/statutory"
)

var smallfitMediaBoxRe = regexp.MustCompile(`/MediaBox\s*\[\s*([-\d.]+)\s+([-\d.]+)\s+([-\d.]+)\s+([-\d.]+)\s*\]`)

// Registers that were A3 landscape under the old "Smallest that fits" now use
// Foolscap or Legal landscape when they fit, and stay on A3 otherwise. Every
// printed page must have the MediaBox of the chosen paper.
func TestSmallestFitsFoolscapLegalBeforeA3(t *testing.T) {
	chrome := os.Getenv("RECORDS_STATUTORY_TEST_CHROMIUM")
	if chrome == "" {
		chrome = os.Getenv("RECORDS_CHROMIUM_PATH")
	}
	if chrome == "" {
		t.Skip("set RECORDS_STATUTORY_TEST_CHROMIUM to the pinned Chromium executable")
	}
	raw, err := os.ReadFile(chrome)
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("RECORDS_PDF_ENGINE", "chromium")
	t.Setenv("RECORDS_CHROMIUM_PATH", chrome)
	t.Setenv("RECORDS_CHROMIUM_SHA256", render.Hash(raw))

	lib, err := library.Load()
	if err != nil {
		t.Fatal(err)
	}
	r := statutory.New(statutory.Config{FormatsDir: formatsDir(t), SkipXLSX: true})
	locs := fixtureLocations()
	ds := fixtureDataset(locs, 12)
	for _, tc := range []struct {
		id   string
		size string
		w, h float64
	}{
		{"clra-andhra-pradesh-form-xvi-muster-roll", "foolscap_landscape", 936, 612},
		{"clra-maharashtra-part-ii-muster-roll-cum-register-of-wages", "legal_landscape", 1008, 612},
		{"karma-lc-andhra-pradesh-code-oshwc-viii-attendance-register-cum-muster-roll", "a3_landscape", 1191, 842},
	} {
		e, ok := lib.Get(tc.id)
		if !ok {
			t.Errorf("%s missing from the catalogue", tc.id)
			continue
		}
		for _, loc := range locs {
			req := fixtureRequest(e, loc, ds)
			in, err := r.Inspect(context.Background(), req)
			if err != nil {
				t.Errorf("%s@%s inspect: %v", tc.id, loc.ID, err)
				continue
			}
			if in.PageSize != tc.size {
				t.Errorf("%s@%s planned %q, want %s", tc.id, loc.ID, in.PageSize, tc.size)
			}
			res, err := r.Render(context.Background(), req)
			if err != nil {
				t.Errorf("%s@%s render: %v", tc.id, loc.ID, err)
				continue
			}
			boxes := smallfitMediaBoxRe.FindAllSubmatch(res.PDF, -1)
			if len(boxes) == 0 {
				t.Errorf("%s@%s PDF has no MediaBox", tc.id, loc.ID)
			}
			for i, m := range boxes {
				f := func(b []byte) float64 { v, _ := strconv.ParseFloat(string(b), 64); return v }
				w, h := f(m[3])-f(m[1]), f(m[4])-f(m[2])
				if w < tc.w-2 || w > tc.w+2 || h < tc.h-2 || h > tc.h+2 {
					t.Errorf("%s@%s page %d MediaBox %.2f x %.2f, want %.0f x %.0f (%s)", tc.id, loc.ID, i+1, w, h, tc.w, tc.h, tc.size)
				}
			}
			t.Logf("%s@%s %s: %d pages checked", tc.id, loc.ID, tc.size, len(boxes))
		}
	}
}
