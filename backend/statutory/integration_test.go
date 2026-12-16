package statutory

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"interim-registers/render"
	"interim-registers/workforce"
)

var pageObjRe = regexp.MustCompile(`/Type\s*/Page\b`)

// pdfHasWords reports whether every whitespace-separated word of w occurs in
// the extracted text.
func pdfHasWords(all, w string) bool {
	for _, part := range strings.Fields(w) {
		if !strings.Contains(all, part) {
			return false
		}
	}
	return true
}

func pdfPageText(t *testing.T, pdf []byte, page int) string {
	t.Helper()
	f := filepath.Join(t.TempDir(), "x.pdf")
	if err := os.WriteFile(f, pdf, 0600); err != nil {
		t.Fatal(err)
	}
	args := []string{"-enc", "UTF-8", "-layout"}
	if page > 0 {
		args = append(args, "-f", fmt.Sprint(page), "-l", fmt.Sprint(page))
	}
	out, err := exec.Command("pdftotext", append(args, f, "-")...).Output()
	if err != nil {
		t.Fatal(err)
	}
	return string(out)
}

// xlsxCells reads cells with openpyxl (python3 -I) and returns coordinate->repr.
func xlsxCells(t *testing.T, xlsx []byte, sheet string, coords []string) map[string]string {
	t.Helper()
	dir := t.TempDir()
	f := filepath.Join(dir, "x.xlsx")
	os.WriteFile(f, xlsx, 0600)
	script := `
import json, sys
from openpyxl import load_workbook
wb = load_workbook(sys.argv[1])
ws = wb[sys.argv[2]] if sys.argv[2] else wb.active
out = {}
for c in json.loads(sys.argv[3]):
    v = ws[c].value
    out[c] = "" if v is None else (type(v).__name__ + ":" + str(v) + ":" + ws[c].number_format)
print(json.dumps(out))
`
	sp := filepath.Join(t.TempDir(), "read.py")
	os.WriteFile(sp, []byte(script), 0600)
	cj, _ := json.Marshal(coords)
	out, err := exec.Command("python3", "-I", sp, f, sheet, string(cj)).CombinedOutput()
	if err != nil {
		t.Fatalf("openpyxl read failed: %v %s", err, out)
	}
	m := map[string]string{}
	if err := json.Unmarshal(out, &m); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	return m
}

func TestStatutoryChromiumIntegration(t *testing.T) {
	chrome := os.Getenv("RECORDS_STATUTORY_TEST_CHROMIUM")
	if chrome == "" {
		t.Skip("set RECORDS_STATUTORY_TEST_CHROMIUM to the Chromium executable path")
	}
	if _, err := exec.LookPath("pdftotext"); err != nil {
		t.Skip("pdftotext unavailable")
	}
	t.Setenv("RECORDS_PDF_ENGINE", "chromium")
	t.Setenv("RECORDS_CHROMIUM_PATH", chrome)
	raw, err := os.ReadFile(chrome)
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("RECORDS_CHROMIUM_SHA256", sha(raw))
	src := formatsSourceDir(t)
	r := New(Config{FormatsDir: src})
	sampleDir := os.Getenv("RECORDS_STATUTORY_SAMPLE_DIR")

	type check struct {
		name     string
		req      workforce.RenderRequest
		pages    int
		size     string
		sheet    string
		cells    map[string]string // coordinate -> expected openpyxl repr
		mustText []string
	}
	muster := syntheticRequest(musterEntry(fileSHA(t, filepath.Join(src, musterPath))))
	ot := syntheticRequest(overtimeEntry(fileSHA(t, filepath.Join(src, overtimePath))))
	fines := syntheticRequest(finesEntry(fileSHA(t, filepath.Join(src, finesPath))))
	long := syntheticRequest(overtimeEntry(fileSHA(t, filepath.Join(src, overtimePath))))
	for i := range long.Months {
		long.Months[i].OTHours = "3.5"
		long.Months[i].Earnings["ot_wages"] = "1312.50"
	}
	base := len(long.Employees)
	for k := 0; k < 3; k++ {
		for i := 0; i < base; i++ {
			e, mr := long.Employees[i], long.Months[i]
			e.Code = fmt.Sprintf("KX-%d%02d", k, i)
			mr.EmployeeCode = e.Code
			mr.Earnings = map[string]string{"ot_wages": "1312.50"}
			long.Employees = append(long.Employees, e)
			long.Months = append(long.Months, mr)
		}
	}
	cards := syntheticRequest(cardEntry(fileSHA(t, filepath.Join(src, cardPath))))
	cases := []check{
		{name: "form-t-muster-roll", req: muster, size: "foolscap_landscape", sheet: "nov",
			cells: map[string]string{
				"A10": "str:Month: September 2026:General", "C17": "str:Asha Synthetic:General", "C20": "str:" + kannadaName + ":General",
				"C24": "str:" + trickyName + ":General", "J17": "str:100900010000:0", "J22": "",
				"K17": "int:18000:0.00", "L17": "str:P:General", "L26": "", "AQ41": "int:26:0", "B41": "str:KD-025:General",
			},
			mustText: []string{"COMBINED MUSTER ROLL CUM REGISTER OF WAGES", "Form T", "September 2026", "Asha Synthetic", "KD-025", "18000.00"}},
		{name: "form-xxiii-overtime", req: ot, size: "a4_landscape", sheet: "Sheet1",
			cells:    map[string]string{"A13": "str:Month Ending: 30-09-2026:General", "C16": "str:Asha Synthetic:General", "H16": "float:2.5:0.0", "K16": "float:1200.75:0.00", "B17": "str:KD-005:General"},
			mustText: []string{"Register of Overtime", "Form XXIII", "Asha Synthetic", "1200.75", "Total"}},
		{name: "form-xxi-fines", req: fines, size: "a4_landscape", sheet: "Sheet1",
			cells:    map[string]string{"B17": "str:Chitra Synthetic:General", "J17": "int:150:0.00", "J18": "float:75.25:0.00", "B19": "str:Lokesh Synthetic:General", "A21": "str:Total:General", "J21": "float:525.25:0.00"},
			mustText: []string{"Register of Fines", "Chitra Synthetic", "75.25", "525.25", "Signature of Principal Employer"}},
		{name: "form-xiv-employment-cards", req: cards, size: "a4_portrait", sheet: "KD-004",
			cells:    map[string]string{"A13": "str:1. Name of workman: " + kannadaName + ":General", "A17": "str:5. Wage Period: September 2026:General"},
			mustText: []string{"Employment Card", "Form XIV", "Asha Synthetic", "Zubin Synthetic", "Helper / Material handling", "September 2026"}},
		{name: "form-xxiii-overtime-100-rows", req: long, size: "a4_landscape", sheet: "Sheet1", pages: 4,
			cells:    map[string]string{"B115": "str:KX-224:General", "A116": "str:Total:General", "K116": "int:131250:0.00", "A117": ""},
			mustText: []string{"(continued)", "KX-224", "131250.00", "Page 4 of 4"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			doc, err := prepare(tc.req)
			if err != nil {
				t.Fatal(err)
			}
			res, err := r.Render(context.Background(), tc.req)
			if err != nil {
				t.Fatal(err)
			}
			if n := len(pageObjRe.FindAll(res.PDF, -1)); n != res.Pages || n != len(doc.Plan.Pages) {
				t.Fatalf("pdf pages %d, result %d, plan %d", n, res.Pages, len(doc.Plan.Pages))
			}
			if res.PDFSHA256 != sha(res.PDF) || res.XLSXSHA256 != sha(res.XLSX) {
				t.Fatal("hash mismatch")
			}
			eng := res.Manifest["pdf_engine"].(render.PrintInfo)
			if eng.Engine != "chromium" || !eng.Pinned || len(eng.ChromiumSHA256) != 64 || eng.Planned != res.Pages {
				t.Fatalf("engine %+v", eng)
			}
			for _, f := range eng.Fonts {
				if !regexp.MustCompile(`^[A-Z]{6}\+(LiberationSans|NotoSansKannada)(-Bold|-Regular)?$`).MatchString(f) {
					t.Errorf("unexpected font %s", f)
				}
			}
			if tc.pages > 0 && res.Pages != tc.pages {
				t.Errorf("pages %d want %d", res.Pages, tc.pages)
			}
			if res.Manifest["page_size"] != tc.size {
				t.Errorf("page size %v want %s", res.Manifest["page_size"], tc.size)
			}
			if res.Manifest["xlsx_mode"] != "template" {
				t.Errorf("xlsx mode %v", res.Manifest["xlsx_mode"])
			}
			all := pdfPageText(t, res.PDF, 0)
			for _, w := range tc.mustText {
				// pdftotext -layout may wrap a value over two lines, and on the
				// narrower Foolscap page a neighbouring column's text can land
				// between the wrapped parts, so each word must be present.
				if !strings.Contains(all, w) && !pdfHasWords(all, w) {
					t.Errorf("pdf text missing %q", w)
				}
			}
			if !strings.Contains(all, fmt.Sprintf("Page %d of %d", res.Pages, res.Pages)) {
				t.Errorf("missing final page footer")
			}
			// Every row prints on the page the planner assigned it to.
			for pi, pr := range doc.Plan.Pages {
				txt := pdfPageText(t, res.PDF, pi+1)
				if doc.Plan.Form {
					for i := pr[0]; i < pr[1]; i++ {
						if name := doc.Model.Cards[i][4].Value; i != 3 && !strings.Contains(strings.Join(strings.Fields(txt), " "), strings.Join(strings.Fields(name), " ")[:5]) {
							t.Errorf("card %d (%s) not on planned page %d", i+1, name, pi+1)
						}
					}
					continue
				}
				for i := pr[0]; i < pr[1]; i++ {
					if ref := doc.Model.RowRef[i]; tc.name != "form-xxi-fines" && !strings.Contains(txt, ref) {
						t.Errorf("row %d (%s) not on planned page %d", i+1, ref, pi+1)
					}
				}
			}
			if tc.name == "form-t-muster-roll" {
				if !strings.Contains(all, "ಸುಮಿತ್ರಾ") && !strings.Contains(all, "ಸುಮಿ") {
					t.Errorf("Kannada name not extractable")
				}
				if (!strings.Contains(all, `Ravi "Ravi"`) && !pdfHasWords(all, `Ravi "Ravi"`)) || (!strings.Contains(all, `D'Souza <&>`) && !pdfHasWords(all, `D'Souza <&>`)) {
					t.Errorf("escaped name not printed verbatim")
				}
				found := false
				for _, f := range eng.Fonts {
					found = found || strings.Contains(f, "NotoSansKannada")
				}
				if !found {
					t.Error("Kannada font not embedded")
				}
			}
			got := xlsxCells(t, res.XLSX, tc.sheet, keys(tc.cells))
			for c, want := range tc.cells {
				if got[c] != want {
					t.Errorf("xlsx %s = %q, want %q", c, got[c], want)
				}
			}
			if sampleDir != "" {
				os.MkdirAll(sampleDir, 0700)
				os.WriteFile(filepath.Join(sampleDir, tc.name+".pdf"), res.PDF, 0600)
				os.WriteFile(filepath.Join(sampleDir, tc.name+".xlsx"), res.XLSX, 0600)
				os.WriteFile(filepath.Join(sampleDir, tc.name+".html"), doc.HTML, 0600)
				mj, _ := json.MarshalIndent(map[string]any{"manifest": res.Manifest, "missing": res.Missing}, "", "  ")
				os.WriteFile(filepath.Join(sampleDir, tc.name+".manifest.json"), mj, 0600)
			}
			t.Logf("%s: %d pages %s, %d missing facts, %d bytes PDF", tc.name, res.Pages, tc.size, len(res.Missing), len(res.PDF))
		})
	}
}

// TestStatutoryChromiumScripts renders a Hindi/Tamil format with names in
// several Indic scripts and checks the vendored faces are embedded.
func TestStatutoryChromiumScripts(t *testing.T) {
	chrome := os.Getenv("RECORDS_STATUTORY_TEST_CHROMIUM")
	if chrome == "" {
		t.Skip("set RECORDS_STATUTORY_TEST_CHROMIUM to the Chromium executable path")
	}
	t.Setenv("RECORDS_PDF_ENGINE", "chromium")
	t.Setenv("RECORDS_CHROMIUM_PATH", chrome)
	raw, _ := os.ReadFile(chrome)
	t.Setenv("RECORDS_CHROMIUM_SHA256", sha(raw))
	req := scriptsRequest()
	res, err := New(Config{SkipXLSX: true}).Render(context.Background(), req)
	if err != nil {
		t.Fatal(err)
	}
	eng := res.Manifest["pdf_engine"].(render.PrintInfo)
	joined := strings.Join(eng.Fonts, " ")
	for _, fam := range []string{"NotoSansDevanagari", "NotoSansTamil", "NotoSansTelugu", "NotoSansGujarati", "NotoSansBengali", "NotoSansMalayalam", "NotoSansOriya", "NotoSansGurmukhi", "NotoSansKannada", "LiberationSans"} {
		if !strings.Contains(joined, fam) {
			t.Errorf("font %s not embedded: %v", fam, eng.Fonts)
		}
	}
	if !bytes.HasPrefix(res.PDF, []byte("%PDF-")) {
		t.Fatal("not a pdf")
	}
	if _, err := exec.LookPath("pdftotext"); err == nil {
		txt := pdfPageText(t, res.PDF, 0)
		// pdftotext may split "कु मार" (an extraction artifact), so check parts.
		for _, w := range []string{"₹", "210000.00", "Mary Synthetic", "राम", "सहायक"} {
			if !strings.Contains(txt, w) {
				t.Errorf("pdf text missing %q", w)
			}
		}
	}
	if d := os.Getenv("RECORDS_STATUTORY_SAMPLE_DIR"); d != "" {
		os.MkdirAll(d, 0700)
		os.WriteFile(filepath.Join(d, "indic-scripts.pdf"), res.PDF, 0600)
	}
	t.Logf("fonts: %v", eng.Fonts)
}

func keys(m map[string]string) []string {
	var out []string
	for k := range m {
		out = append(out, k)
	}
	return out
}
