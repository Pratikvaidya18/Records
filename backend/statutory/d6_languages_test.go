package statutory

import (
	"context"
	"os"
	"os/exec"
	"strings"
	"testing"

	"interim-registers/render"
	"interim-registers/workforce"
)

// d6Request is a register whose title, header labels, column headings and
// footer are in the D6 languages (Marathi, Hindi, Gujarati, Kannada). The
// strings are test fixtures, not translations of any statutory form.
func d6Request() workforce.RenderRequest {
	e := workforce.FormatEntry{ID: "test-d6-register", FormCode: "Form T", Title: "चाचणी नोंदवही", Language: "mr", Kind: "register",
		Columns: []workforce.Column{
			{Key: "c1", Label: "क्रमांक", Number: "1", Binding: "calc.serial"},
			{Key: "c2", Label: "નામ", Number: "2", Binding: "emp.name"},
			{Key: "c3", Label: "ಹುದ್ದೆ", Number: "3", Binding: "emp.designation"},
			{Key: "c4", Label: "वेतन (₹)", Number: "4", Binding: "month.gross"},
		},
		HeaderFields: []workforce.HeaderField{{Label: "आस्थापना", Binding: "loc.name"}, {Label: "ಅವಧಿ", Binding: "calc.period"}},
		TitleLines:   []string{"चाचणी नोंदवही", "પરીક્ષણ પત્રક"}, FooterLines: []string{"ಮಾಲೀಕರ ಸಹಿ", "मालिक हस्ताक्षर"}, Status: "source_format"}
	emps := []workforce.Employee{{Code: "S-1", Name: "Asha Synthetic", Designation: "Helper"}}
	months := []workforce.MonthRecord{{EmployeeCode: "S-1", Period: "2026-09", Gross: "21000.00", Earnings: map[string]string{}, Deductions: map[string]string{}}}
	return workforce.RenderRequest{Entry: e, Org: workforce.Org{Name: "Synthetic Org"}, Location: workforce.Location{ID: "l", Name: "Pune Plant (SYNTHETIC)"}, Period: "2026-09", Employees: emps, Months: months, Watermark: true, Status: "Synthetic sample"}
}

// TestD6LanguageFontsPlanned: every D6 script gets its pinned Noto face.
func TestD6LanguageFontsPlanned(t *testing.T) {
	doc, err := prepare(d6Request())
	if err != nil {
		t.Fatal(err)
	}
	joined := strings.Join(doc.Print.RequiredFonts, ",")
	for _, fam := range []string{"NotoSansDevanagari", "NotoSansGujarati", "NotoSansKannada", "LiberationSans"} {
		if !strings.Contains(joined, fam) {
			t.Errorf("required font %s missing: %s", fam, joined)
		}
	}
}

// TestD6LanguagesRenderAsRealText renders the D6 register through Chromium
// and reads it back with pdftotext: the non-Latin title, headings, header
// labels and footer must come out as real text (no tofu, no U+FFFD), and only
// embedded pinned faces may be used.
func TestD6LanguagesRenderAsRealText(t *testing.T) {
	chrome := os.Getenv("RECORDS_STATUTORY_TEST_CHROMIUM")
	if chrome == "" {
		t.Skip("set RECORDS_STATUTORY_TEST_CHROMIUM to the Chromium executable path")
	}
	if _, err := exec.LookPath("pdftotext"); err != nil {
		t.Skip("pdftotext not installed")
	}
	t.Setenv("RECORDS_PDF_ENGINE", "chromium")
	t.Setenv("RECORDS_CHROMIUM_PATH", chrome)
	raw, _ := os.ReadFile(chrome)
	t.Setenv("RECORDS_CHROMIUM_SHA256", sha(raw))
	res, err := New(Config{SkipXLSX: true}).Render(context.Background(), d6Request())
	if err != nil {
		t.Fatal(err)
	}
	eng := res.Manifest["pdf_engine"].(render.PrintInfo)
	fonts := strings.Join(eng.Fonts, " ")
	for _, fam := range []string{"NotoSansDevanagari", "NotoSansGujarati", "NotoSansKannada"} {
		if !strings.Contains(fonts, fam) {
			t.Errorf("font %s not embedded: %v", fam, eng.Fonts)
		}
	}
	txt := pdfPageText(t, res.PDF, 0)
	if strings.ContainsRune(txt, '\uFFFD') {
		t.Fatal("pdf text has U+FFFD replacement characters")
	}
	// pdftotext can insert spaces inside Indic clusters, so compare without spaces.
	flat := strings.Join(strings.Fields(txt), "")
	for _, w := range []string{"चाचणी", "नोंदवही", "પરીક્ષણ", "નામ", "ಹುದ್ದೆ", "ಮಾಲೀಕರ", "आस्थापना", "₹", "AshaSynthetic"} {
		if !strings.Contains(flat, strings.ReplaceAll(w, " ", "")) {
			t.Errorf("pdf text missing %q", w)
		}
	}
	if d := os.Getenv("RECORDS_STATUTORY_SAMPLE_DIR"); d != "" {
		os.MkdirAll(d, 0700)
		os.WriteFile(d+"/d6-languages.pdf", res.PDF, 0600)
	}
}
