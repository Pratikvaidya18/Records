package statutory

import (
	"archive/zip"
	"bytes"
	"context"
	"html"
	"io"
	"regexp"
	"strings"
	"testing"

	"interim-registers/library"
	"interim-registers/render"
	"interim-registers/workforce"
)

func TestSamplePeriodReplacement(t *testing.T) {
	const pt = "September 2026"
	cases := []struct {
		in, want string
		whole    bool
	}{
		{"For the Wage Period Ending June 2024", "For the Wage Period Ending September 2026", false},
		{"Name of the Establishment for the month of May,2025", "Name of the Establishment for the month of September 2026", false},
		{"Name of the Establishment for the month of May 2025", "Name of the Establishment for the month of September 2026", false},
		{"Month June Year 2025", "Month September Year 2026", true},
		{"Month : April , 2024", "Month : September 2026", false},
		{"Month\u00a0November, 2024", "Month\u00a0September 2026", false},
		{"\u00a0\u00a0 Period -November 2024", "\u00a0\u00a0 Period -September 2026", false},
		{"No Deduction done in  November- 2024", "No Deduction done in  September 2026", false},
		{"November 2024", "September 2026", true},
		// not wage-period headings: left alone
		{"November 2024", "November 2024", false},
		{"January-2023", "January-2023", true},
		{"Jan-2023", "Jan-2023", true},
		{"03-07-2023", "03-07-2023", true},
		{"Working April to Oct 23", "Working April to Oct 23", false},
		{"Notification No. COW-0126/C.R.09/Lab7 dated 5 Nov 2026", "Notification No. COW-0126/C.R.09/Lab7 dated 5 Nov 2026", false},
		{"DRAFT Industrial Relations (Punjab) Rules 2026 (December 2025)", "DRAFT Industrial Relations (Punjab) Rules 2026 (December 2025)", false},
		{"Month", "Month", false},
	}
	for _, c := range cases {
		if got := replaceSamplePeriod(c.in, pt, c.whole); got != c.want {
			t.Errorf("replaceSamplePeriod(%q, whole=%v) = %q, want %q", c.in, c.whole, got, c.want)
		}
	}
	if got := wagePeriodText("2025-02"); got != "February 2025" {
		t.Errorf("wagePeriodText = %q", got)
	}
}

var (
	spHTMLTagRe = regexp.MustCompile(`<[^>]+>`)
	styleRe     = regexp.MustCompile(`(?s)<style.*?</style>`)
	xmlTRe      = regexp.MustCompile(`(?s)<t(?:\s[^>]*)?>(.*?)</t>`)
)

func spPrintedText(b []byte) string {
	s := styleRe.ReplaceAllString(string(b), "")
	s = spHTMLTagRe.ReplaceAllString(s, " ")
	return strings.Join(strings.Fields(html.UnescapeString(s)), " ")
}

func workbookText(t *testing.T, b []byte) string {
	t.Helper()
	zr, err := zip.NewReader(bytes.NewReader(b), int64(len(b)))
	if err != nil {
		t.Fatal(err)
	}
	var sb strings.Builder
	for _, f := range zr.File {
		if f.Name == "xl/sharedStrings.xml" || strings.HasPrefix(f.Name, "xl/worksheets/sheet") {
			rc, _ := f.Open()
			data, _ := io.ReadAll(rc)
			rc.Close()
			for _, m := range xmlTRe.FindAllSubmatch(data, -1) {
				sb.WriteString(html.UnescapeString(string(m[1])))
				sb.WriteString(" | ")
			}
		}
	}
	return strings.Join(strings.Fields(sb.String()), " ")
}

// Formats whose owner source left a sample wage month in a printed heading,
// with the sample text as printed before the fix.
var samplePeriodFormats = map[string][]string{
	"se-new-delhi-form-form-h-register-of-employment-and-remuneration-of-employees-rule-14": {"June 2024", "May, 2025"},
	"bocw-maharashtra-form-xiv-register-of-fines":                                           {"May,2025"},
	"bocw-maharashtra-form-xv-register-of-advance":                                          {"May 2025"},
	"karma-ol-central-bocw-xiv-form-xiv-register-of-fines052025":                            {"May,2025"},
	"karma-ol-central-bocw-xv-form-xv-register-of-advance052025":                            {"May 2025"},
	"clra-maharashtra-form-xix-wage-slip":                                                   {"November 2024"},
	"clra-maharashtra-form-xx-register-of-deductions-mumbai":                                {"November- 2024", "November 2024"},
	"clra-maharashtra-form-xx-register-of-deductions-pune":                                  {"November- 2024", "November 2024"},
	"clra-maharashtra-form-xiii-register-of-workmen":                                        {"November, 2024"},
	"se-karnataka-form-iv-overtime-register":                                                {"Month June Year 2025"},
	"se-karnataka-form-t-part-ii-register-of-wages":                                         {"June, 2025"},
	"se-odisha-form-i-register-of-fines":                                                    {"April 2024"},
	"se-tamil-nadu-form-iv-overtime-register":                                               {"April , 2024"},
}

// Every such format prints the run's wage period (end month and year) in
// HTML and XLSX, for two different periods, and no longer the sample month.
func TestSampleWagePeriodPrintsRunPeriod(t *testing.T) {
	lib, err := library.Load()
	if err != nil {
		t.Fatal(err)
	}
	r := New(Config{FormatsDir: formatsSourceDir(t), Print: func(ctx context.Context, h []byte, p render.PrintPlan) ([]byte, render.PrintInfo, error) {
		return h, render.PrintInfo{Engine: "html"}, nil
	}})
	seen := map[string]bool{}
	for _, e := range lib.All() {
		samples, ok := samplePeriodFormats[e.ID]
		if !ok {
			continue
		}
		seen[e.ID] = true
		for _, period := range []string{"2025-02", "2026-11"} {
			req := syntheticRequest(e)
			req.Period = period
			ms := append([]workforce.MonthRecord(nil), req.Months...)
			for i := range ms {
				ms[i].Period = period
			}
			req.Months = ms
			want := wagePeriodText(period)
			doc, err := prepare(req)
			if err != nil {
				t.Errorf("%s %s: %v", e.ID, period, err)
				continue
			}
			res, err := r.Render(context.Background(), req)
			texts := map[string]string{"html": spPrintedText(doc.HTML)}
			if err != nil {
				t.Errorf("%s %s render: %v", e.ID, period, err)
			} else {
				texts["xlsx"] = workbookText(t, res.XLSX)
			}
			for kind, txt := range texts {
				for _, s := range samples {
					if strings.Contains(txt, s) {
						t.Errorf("%s %s %s: still prints sample period %q", e.ID, period, kind, s)
					}
				}
				shown := strings.Contains(txt, want)
				if e.ID == "se-karnataka-form-iv-overtime-register" {
					shown = strings.Contains(txt, "Month "+strings.Fields(want)[0]+" Year "+strings.Fields(want)[1])
				}
				if !shown {
					t.Errorf("%s %s %s: run period %q not printed", e.ID, period, kind, want)
				}
			}
			if e.ID == "se-new-delhi-form-form-h-register-of-employment-and-remuneration-of-employees-rule-14" {
				if !strings.Contains(texts["html"], "For the Wage Period Ending "+want) {
					t.Errorf("Delhi Form H %s: group heading wording not kept with the run period", period)
				}
			}
		}
	}
	for id := range samplePeriodFormats {
		if !seen[id] {
			t.Errorf("format %s not in the library", id)
		}
	}
}

// The catalogue entry itself is not mutated by a render.
func TestSampleWagePeriodDoesNotMutateCatalogue(t *testing.T) {
	lib, err := library.Load()
	if err != nil {
		t.Fatal(err)
	}
	e, ok := lib.Get("se-new-delhi-form-form-h-register-of-employment-and-remuneration-of-employees-rule-14")
	if !ok {
		t.Fatal("Delhi Form H missing")
	}
	req := syntheticRequest(e)
	req.Period = "2025-02"
	if _, err := prepare(req); err != nil {
		t.Fatal(err)
	}
	if e.Columns[4].Group != "For the Wage Period Ending June 2024" || req.Entry.Columns[4].Group != "For the Wage Period Ending June 2024" {
		t.Errorf("catalogue entry mutated: %q / %q", e.Columns[4].Group, req.Entry.Columns[4].Group)
	}
}
