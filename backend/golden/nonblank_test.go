package golden

import (
	"context"
	"os"
	"os/exec"
	"strings"
	"testing"

	"interim-registers/library"
	"interim-registers/render"
	"interim-registers/statutory"
	"interim-registers/workforce"
)

// keyRegisters are the register formats the non-blank checks pin: the wage,
// muster and wage-slip registers most clients print (Karnataka, Maharashtra
// and the central Code on Wages formats). Each must render for the fixture
// without a blocking error and the printed output must carry every employee
// of the location plus the wage figures.
// Muster rolls (wages=false) must print the attendance marks instead.
var keyRegisters = []struct {
	id    string
	wages bool
}{
	{"clra-karnataka-form-t-combined-muster-roll", false},
	{"clra-karnataka-form-t-register-of-wages", true},
	{"se-karnataka-form-t-part-i-muster-roll", false},
	{"se-karnataka-form-t-part-ii-register-of-wages", true},
	{"se-karnataka-form-vi-wage-slip", true},
	{"clra-maharashtra-part-i-muster-roll-cum-register-of-wages", false},
	{"clra-maharashtra-form-xix-wage-slip", true},
	{"karma-lc-central-code-wages-iv-register-of-wages-overtime-advances-fine", true},
	{"karma-lc-central-code-wages-v-wage-slip", true},
}

func keyEntries(t *testing.T) []workforce.FormatEntry {
	t.Helper()
	lib, err := library.Load()
	if err != nil {
		t.Fatal(err)
	}
	byID := map[string]workforce.FormatEntry{}
	for _, e := range lib.All() {
		byID[e.ID] = e
	}
	var out []workforce.FormatEntry
	for _, k := range keyRegisters {
		e, ok := byID[k.id]
		if !ok {
			t.Fatalf("key register %s is no longer in the catalogue", k.id)
		}
		out = append(out, e)
	}
	return out
}

// checkNonBlank asserts the printed text of one register for one location is
// not blank: every employee name of the location and at least one wage figure
// of the fixture appear.
func checkNonBlank(t *testing.T, key, text string, wages bool, loc workforce.Location, ds workforce.Dataset) {
	t.Helper()
	text = strings.Join(strings.Fields(text), " ")
	if len(text) < 200 {
		t.Errorf("%s: printed text is only %d characters", key, len(text))
		return
	}
	for _, e := range ds.Employees {
		if e.LocationID == loc.ID && !strings.Contains(text, e.Name) {
			t.Errorf("%s: employee %q (%s) is not printed", key, e.Name, e.Code)
		}
	}
	if !wages {
		// attendance marks of the fixture: P (present) and WO (weekly off)
		if strings.Count(" "+text+" ", " P ") < 20 || !strings.Contains(text, "WO") {
			t.Errorf("%s: the attendance marks (P / WO) of the fixture are not printed", key)
		}
		return
	}
	found := false
	for _, w := range []string{"15000.50", "15,000.50", "13200.50", "13,200.50", "12000", "12,000"} {
		if strings.Contains(text, w) {
			found = true
			break
		}
	}
	if !found {
		t.Errorf("%s: no wage figure of the fixture (gross 15000.50 / net 13200.50 / basic 12000) is printed", key)
	}
}

// TestGoldenKeyRegistersNonBlank checks the planned print text (deterministic,
// no Chromium) of the key registers.
func TestGoldenKeyRegistersNonBlank(t *testing.T) {
	cfg := statutory.Config{FormatsDir: formatsDir(t), SkipXLSX: true,
		Print: func(ctx context.Context, h []byte, p render.PrintPlan) ([]byte, render.PrintInfo, error) {
			return h, render.PrintInfo{Engine: "html"}, nil
		}}
	r := statutory.New(cfg)
	locs := fixtureLocations()
	ds := fixtureDataset(locs, 12)
	for i, e := range keyEntries(t) {
		for _, loc := range locs {
			key := e.ID + "@" + loc.ID
			res, err := r.Render(context.Background(), fixtureRequest(e, loc, ds))
			if err != nil {
				t.Errorf("%s: blocked: %v", key, err)
				continue
			}
			checkNonBlank(t, key, htmlText(res.PDF), keyRegisters[i].wages, loc, ds)
		}
	}
}

// TestGoldenKeyRegistersRealPDF prints a few key registers through the real
// pinned Chromium engine (the production path) and checks the PDF text layer
// with pdftotext: a %PDF file, at least one page, every employee and the
// wage figures / attendance marks printed. Opt-in like the render package's
// Chromium integration test: set RECORDS_PDF_ENGINE_TEST_CHROMIUM to the
// Chromium executable (the binary is hashed and pinned for the run).
func TestGoldenKeyRegistersRealPDF(t *testing.T) {
	chrome := os.Getenv("RECORDS_PDF_ENGINE_TEST_CHROMIUM")
	if chrome == "" {
		t.Skip("set RECORDS_PDF_ENGINE_TEST_CHROMIUM to the Chromium executable path")
	}
	if _, err := exec.LookPath("pdftotext"); err != nil {
		t.Skip("pdftotext not installed")
	}
	raw, err := os.ReadFile(chrome)
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("RECORDS_PDF_ENGINE", "chromium")
	t.Setenv("RECORDS_CHROMIUM_PATH", chrome)
	t.Setenv("RECORDS_CHROMIUM_SHA256", render.Hash(raw))
	r := statutory.New(statutory.Config{FormatsDir: formatsDir(t), SkipXLSX: true})
	locs := fixtureLocations()
	ds := fixtureDataset(locs, 12)
	entries := keyEntries(t)
	for _, i := range []int{1, 5, 7} { // Karnataka wages, Maharashtra muster-cum-wages, central wages
		e := entries[i]
		loc := locs[0]
		if strings.Contains(e.ID, "maharashtra") {
			loc = locs[1]
		}
		key := e.ID + "@" + loc.ID
		res, err := r.Render(context.Background(), fixtureRequest(e, loc, ds))
		if err != nil {
			t.Errorf("%s: %v", key, err)
			continue
		}
		if !strings.HasPrefix(string(res.PDF), "%PDF-") {
			t.Errorf("%s: output is not a PDF (%d bytes)", key, len(res.PDF))
			continue
		}
		txt, pages, err := pdfText(res.PDF)
		if err != nil {
			t.Errorf("%s: %v", key, err)
			continue
		}
		if pages < 1 {
			t.Errorf("%s: PDF has no pages", key)
		}
		checkNonBlank(t, key, txt, keyRegisters[i].wages, loc, ds)
	}
}

var tagRe = strings.NewReplacer("&amp;", "&", "&nbsp;", " ", "&#39;", "'", "&quot;", "\"")

// htmlText strips tags from the planned HTML so the checks see printed text.
func htmlText(h []byte) string {
	var b strings.Builder
	in := false
	s := string(h)
	if i := strings.Index(s, "<body"); i >= 0 {
		s = s[i:]
	}
	for _, c := range s {
		switch {
		case c == '<':
			in = true
			b.WriteByte(' ')
		case c == '>':
			in = false
		case !in:
			b.WriteRune(c)
		}
	}
	return tagRe.Replace(b.String())
}
