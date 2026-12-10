package golden

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"testing"

	"interim-registers/compliance"
	"interim-registers/library"
	"interim-registers/render"
	"interim-registers/statutory"
	"interim-registers/workforce"
)

// Golden comparison (detangle plan D0).
//
//	go test ./golden                      compare with the committed baselines
//	GOLDEN_UPDATE=1 go test ./golden      rewrite the baselines (review the diff!)
//	GOLDEN_DUMP=/tmp/x go test ./golden   also write full artefacts (HTML text,
//	                                      XLSX cell dump, validation JSON) so two
//	                                      commits can be compared with diff -r
//	GOLDEN_PDF=1 go test ./golden         print through Chromium and digest the
//	                                      pdftotext output and page count too
//	GOLDEN_FORMATS=regexp                 only formats whose id matches
//
// A digest changes only when the printed text/cells or the findings change;
// timestamps inside the XLSX package are ignored.

const (
	renderBaseline     = "testdata/render_digests.json"
	validationBaseline = "testdata/validation_findings.json"
)

type renderDigest struct {
	Err     string `json:"err,omitempty"`
	HTML    string `json:"html_sha256,omitempty"`
	XLSX    string `json:"xlsx_sha256,omitempty"`
	Missing int    `json:"missing,omitempty"`
	PDFText string `json:"pdf_text_sha256,omitempty"`
	Pages   int    `json:"pdf_pages,omitempty"`
}

func sum(b []byte) string { h := sha256.Sum256(b); return hex.EncodeToString(h[:]) }

func squash(b []byte) []byte { return []byte(strings.Join(strings.Fields(string(b)), " ")) }

// xlsxDigest hashes every part of the workbook except docProps/core.xml
// (creation time) and returns a readable dump of the part names and sizes.
func xlsxDigest(b []byte) (string, string, error) {
	zr, err := zip.NewReader(bytes.NewReader(b), int64(len(b)))
	if err != nil {
		return "", "", err
	}
	files := append([]*zip.File(nil), zr.File...)
	sort.Slice(files, func(i, j int) bool { return files[i].Name < files[j].Name })
	var all, dump strings.Builder
	for _, f := range files {
		if f.Name == "docProps/core.xml" {
			continue
		}
		rc, err := f.Open()
		if err != nil {
			return "", "", err
		}
		body, err := io.ReadAll(rc)
		rc.Close()
		if err != nil {
			return "", "", err
		}
		fmt.Fprintf(&all, "%s %s\n", f.Name, sum(body))
		fmt.Fprintf(&dump, "== %s (%d bytes)\n", f.Name, len(body))
		if strings.HasPrefix(f.Name, "xl/worksheets/") || f.Name == "xl/sharedStrings.xml" {
			dump.Write(body)
			dump.WriteString("\n")
		}
	}
	return sum([]byte(all.String())), dump.String(), nil
}

func writeJSON(t *testing.T, path string, v any) {
	t.Helper()
	b, err := json.MarshalIndent(v, "", " ")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, append(b, '\n'), 0o644); err != nil {
		t.Fatal(err)
	}
}

func dumpDir(t *testing.T, sub string) string {
	d := os.Getenv("GOLDEN_DUMP")
	if d == "" {
		return ""
	}
	p := filepath.Join(d, sub)
	if err := os.MkdirAll(p, 0o755); err != nil {
		t.Fatal(err)
	}
	return p
}

func compare[T comparable](t *testing.T, name, path string, got map[string]T) {
	t.Helper()
	if os.Getenv("GOLDEN_UPDATE") != "" {
		if os.Getenv("GOLDEN_FORMATS") != "" {
			t.Fatal("GOLDEN_UPDATE with GOLDEN_FORMATS would write a partial baseline")
		}
		writeJSON(t, path, got)
		t.Logf("updated %s (%d entries)", path, len(got))
		return
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("%s: no baseline (%v); run with GOLDEN_UPDATE=1", name, err)
	}
	var want map[string]T
	if err := json.Unmarshal(raw, &want); err != nil {
		t.Fatalf("%s: %v", path, err)
	}
	only := os.Getenv("GOLDEN_FORMATS") != ""
	var bad []string
	for k, g := range got {
		w, ok := want[k]
		switch {
		case !ok:
			bad = append(bad, k+": not in baseline")
		case w != g:
			bad = append(bad, fmt.Sprintf("%s: changed\n    baseline %+v\n    now      %+v", k, w, g))
		}
	}
	if !only {
		for k := range want {
			if _, ok := got[k]; !ok {
				bad = append(bad, k+": in baseline but not produced")
			}
		}
	}
	sort.Strings(bad)
	t.Logf("%s: %d compared, %d differ", name, len(got), len(bad))
	if len(bad) > 0 {
		if len(bad) > 15 {
			bad = append(bad[:15], fmt.Sprintf("... and %d more", len(bad)-15))
		}
		t.Errorf("%s differs from %s:\n  %s", name, path, strings.Join(bad, "\n  "))
	}
}

func formatsDir(t *testing.T) string {
	d, err := filepath.Abs(filepath.Join("..", "..", "formats", "source"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(d); err != nil {
		t.Skipf("formats/source unavailable: %v", err)
	}
	return d
}

func pdfText(pdf []byte) (string, int, error) {
	f, err := os.CreateTemp("", "golden-*.pdf")
	if err != nil {
		return "", 0, err
	}
	defer os.Remove(f.Name())
	f.Write(pdf)
	f.Close()
	out, err := exec.Command("pdftotext", "-layout", f.Name(), "-").Output()
	if err != nil {
		return "", 0, err
	}
	pages := bytes.Count(out, []byte{'\f'})
	return string(out), pages, nil
}

// renderOne renders one register and returns its digest, the comparable text
// layer and the XLSX dump. A render error is part of the baseline (a blocked
// format stays blocked); only infrastructure errors are returned as err.
func renderOne(r *statutory.Renderer, e workforce.FormatEntry, loc workforce.Location, ds workforce.Dataset, realPDF bool) (renderDigest, []byte, string, error) {
	res, err := r.Render(context.Background(), fixtureRequest(e, loc, ds))
	if err != nil {
		return renderDigest{Err: err.Error()}, nil, "", nil
	}
	d := renderDigest{Missing: len(res.Missing)}
	text := squash(res.PDF)
	if realPDF {
		txt, pages, perr := pdfText(res.PDF)
		if perr != nil {
			return d, nil, "", fmt.Errorf("pdftotext: %w", perr)
		}
		text = squash([]byte(txt))
		d.PDFText, d.Pages = sum(text), pages
	} else {
		d.HTML = sum(text)
	}
	xdump := ""
	if len(res.XLSX) > 0 {
		d.XLSX, xdump, err = xlsxDigest(res.XLSX)
		if err != nil {
			return d, nil, "", fmt.Errorf("xlsx: %w", err)
		}
	}
	return d, text, xdump, nil
}

func TestGoldenRegisters(t *testing.T) {
	if testing.Short() {
		t.Skip("full catalogue")
	}
	lib, err := library.Load()
	if err != nil {
		t.Fatal(err)
	}
	cfg := statutory.Config{FormatsDir: formatsDir(t)}
	realPDF := os.Getenv("GOLDEN_PDF") != ""
	if !realPDF {
		// Deterministic layer: the planned HTML that would be printed.
		cfg.Print = func(ctx context.Context, h []byte, p render.PrintPlan) ([]byte, render.PrintInfo, error) {
			return h, render.PrintInfo{Engine: "html"}, nil
		}
	}
	r := statutory.New(cfg)
	var filter *regexp.Regexp
	if f := os.Getenv("GOLDEN_FORMATS"); f != "" {
		filter = regexp.MustCompile(f)
	}
	locs := fixtureLocations()
	ds := fixtureDataset(locs, 12)
	out := dumpDir(t, "registers")
	type job struct {
		key string
		e   workforce.FormatEntry
		loc workforce.Location
	}
	var jobs []job
	for _, e := range lib.All() {
		if filter != nil && !filter.MatchString(e.ID) {
			continue
		}
		for _, loc := range locs {
			jobs = append(jobs, job{e.ID + "@" + loc.ID, e, loc})
		}
	}
	workers := 6
	if realPDF {
		workers = 2 // Chromium
	}
	if n, err := strconv.Atoi(os.Getenv("GOLDEN_WORKERS")); err == nil && n > 0 {
		workers = n
	}
	got := map[string]renderDigest{}
	var mu sync.Mutex
	ch := make(chan job)
	var wg sync.WaitGroup
	for w := 0; w < workers; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := range ch {
				d, pdf, xdump, err := renderOne(r, j.e, j.loc, ds, realPDF)
				if err != nil {
					t.Errorf("%s: %v", j.key, err)
					continue
				}
				mu.Lock()
				got[j.key] = d
				mu.Unlock()
				if out != "" {
					os.WriteFile(filepath.Join(out, j.key+".txt"), pdf, 0o644)
					os.WriteFile(filepath.Join(out, j.key+".xlsx.txt"), []byte(xdump), 0o644)
				}
			}
		}()
	}
	for _, j := range jobs {
		ch <- j
	}
	close(ch)
	wg.Wait()
	if len(got) == 0 {
		t.Fatal("no formats rendered")
	}
	name := "registers"
	path := renderBaseline
	if realPDF {
		name, path = "registers (chromium pdf)", "testdata/render_digests_pdf.json"
	}
	compare(t, name, path, got)
}

type findingKey struct {
	Check, Severity, Employee, Location, Period, Field, Observed, Expected, Message string
	Blocking                                                                        bool
}

type validationOut struct {
	Regime       string       `json:"regime"`
	ChecksRun    int          `json:"checks_run"`
	ChecksPassed int          `json:"checks_passed"`
	Unchecked    []string     `json:"unchecked"`
	Findings     []findingKey `json:"findings"`
	RuleOutcomes int          `json:"rule_outcomes"`
}

func TestGoldenValidation(t *testing.T) {
	eng, err := compliance.New()
	if err != nil {
		t.Fatal(err)
	}
	locs := fixtureLocations()
	ds := fixtureDataset(locs, 12)
	rep := eng.Validate(ds, locs, ds.Periods, workforce.TierPlatinum)
	v := validationOut{Regime: rep.Regime, ChecksRun: rep.ChecksRun, ChecksPassed: rep.ChecksPassed, Unchecked: append([]string(nil), rep.Unchecked...), RuleOutcomes: len(rep.Rules)}
	sort.Strings(v.Unchecked)
	for _, f := range rep.Findings {
		v.Findings = append(v.Findings, findingKey{f.Check, f.Severity, f.Employee, f.LocationID, f.Period, f.Field, f.Observed, f.Expected, f.Message, f.Blocking})
	}
	sort.Slice(v.Findings, func(i, j int) bool {
		a, b := v.Findings[i], v.Findings[j]
		return fmt.Sprint(a) < fmt.Sprint(b)
	})
	if out := dumpDir(t, "validation"); out != "" {
		full, _ := json.MarshalIndent(rep, "", " ")
		os.WriteFile(filepath.Join(out, "report.json"), full, 0o644)
	}
	if v.ChecksRun == 0 || len(v.Findings) == 0 {
		t.Fatalf("fixture produced no validation activity: %+v", rep.ChecksRun)
	}
	t.Logf("validation: %d checks run, %d passed, %d findings, %d rule outcomes", v.ChecksRun, v.ChecksPassed, len(v.Findings), v.RuleOutcomes)
	// one baseline entry holding the whole report keeps compare() generic
	cur, _ := json.Marshal(v)
	compare(t, "validation", validationBaseline, map[string]string{"fixture": sum(cur), "summary": fmt.Sprintf("%d/%d/%d/%d", v.ChecksRun, v.ChecksPassed, len(v.Findings), v.RuleOutcomes)})
	if os.Getenv("GOLDEN_UPDATE") != "" {
		writeJSON(t, "testdata/validation_report.json", v)
	}
}
