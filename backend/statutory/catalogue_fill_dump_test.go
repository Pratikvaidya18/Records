package statutory

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"interim-registers/library"
	"interim-registers/render"
	"interim-registers/workforce"
)

// TestCatalogueFillDump writes one line per catalogue format with its fill
// result and a cause for every format that is not confirmed filled. It runs
// only with RECORDS_FILL_DUMP=<tsv path>. With RECORDS_FILL_PDF=<dir> the
// formats are printed by the configured PDF engine (RECORDS_PDF_ENGINE) and
// the worker's name is looked for in pdftotext output, not in the HTML.
func TestCatalogueFillDump(t *testing.T) {
	out := os.Getenv("RECORDS_FILL_DUMP")
	if out == "" {
		t.Skip("RECORDS_FILL_DUMP not set")
	}
	lib, err := library.Load()
	if err != nil {
		t.Fatal(err)
	}
	pdfDir := os.Getenv("RECORDS_FILL_PDF")
	only := map[string]bool{}
	for _, id := range strings.Fields(os.Getenv("RECORDS_FILL_IDS")) {
		only[id] = true
	}
	cfg := Config{FormatsDir: formatsSourceDir(t), SkipXLSX: true}
	if pdfDir == "" {
		cfg.Print = func(ctx context.Context, h []byte, p render.PrintPlan) ([]byte, render.PrintInfo, error) {
			return h, render.PrintInfo{Engine: "html"}, nil
		}
	}
	r := New(cfg)
	var b strings.Builder
	b.WriteString("id\tstate\tact\tkind\tregime\tresult\tcause\tnote\n")
	for _, e := range lib.All() {
		if len(only) > 0 && !only[e.ID] {
			continue
		}
		req := syntheticRequest(e)
		if needsEvents(e) {
			withEvents(&req)
		}
		if isGratuityNotice(e) {
			withGratuityLeavers(&req)
		}
		res, err := r.Render(context.Background(), req)
		result, cause, note := "", "", ""
		if err != nil {
			result, cause, note = "failed", "layout incomplete", "render error: "+oneLine(err.Error(), 160)
		} else {
			text := ""
			if pdfDir != "" {
				p := filepath.Join(pdfDir, e.ID+".pdf")
				_ = os.WriteFile(p, res.PDF, 0o644)
				o, perr := exec.Command("pdftotext", "-layout", p, "-").Output()
				if perr != nil {
					t.Fatalf("pdftotext %s: %v", e.ID, perr)
				}
				text = string(o)
			} else {
				text = string(res.PDF)
			}
			result, cause, note = fillClass(e, req, strings.Join(strings.Fields(text), " "))
		}
		fmt.Fprintf(&b, "%s\t%s\t%s\t%s\t%s\t%s\t%s\t%s\n", e.ID, e.State, e.ActCode, e.Kind, e.Regime, result, cause, note)
	}
	if err := os.WriteFile(out, []byte(b.String()), 0o644); err != nil {
		t.Fatal(err)
	}
}

func oneLine(s string, n int) string {
	s = strings.Join(strings.Fields(s), " ")
	if len(s) > n {
		s = s[:n]
	}
	return s
}

var nameLabelRe = regexp.MustCompile(`(?i)\bname\b.*\b(worker|employee|person|workman|workmen|labour|woman|women|apprentice|member|insured|contract labour|employed)|full name|^name$|^name of (the )?(worker|employee|person)`)

// fillClass: printed (the first worker's name is in the output), blank (a
// name binding that prints nothing), or other with the reason.
func fillClass(e workforce.FormatEntry, req workforce.RenderRequest, text string) (string, string, string) {
	var names []string
	for i, emp := range req.Employees {
		if i < 6 {
			names = append(names, emp.Name)
		}
	}
	colName, hdrName, event := false, false, false
	unbound, total := 0, len(e.Columns)
	var nameLabels []string
	for _, c := range e.Columns {
		if strings.HasPrefix(c.Binding, "event.") {
			event = true
		}
		if strings.HasPrefix(c.Binding, "emp.name") || strings.HasPrefix(c.Binding, "emp.code") {
			colName = true
		}
		if c.Binding == "" || c.Binding == "blank_by_design" {
			unbound++
			if nameLabelRe.MatchString(strings.TrimSpace(c.Label + " " + c.Group)) {
				nameLabels = append(nameLabels, c.Key)
			}
		}
	}
	for _, h := range e.HeaderFields {
		if strings.HasPrefix(h.Binding, "emp.name") || strings.HasPrefix(h.Binding, "emp.code") {
			hdrName = true
		}
	}
	has := false
	for _, n := range names {
		if strings.Contains(text, n) {
			has = true
		}
	}
	stats := fmt.Sprintf("%d/%d columns unbound", unbound, total)
	switch {
	case (colName || hdrName) && has && needsEvents(e):
		return "printed", "", "event register: printed with a synthetic fine/advance/damage/accident/maternity entry; " + stats
	case event:
		return "other", "source data insufficient", "event register (fines/advances/etc.) without a worker name binding; " + stats
	case colName && has:
		return "printed", "", stats
	case hdrName && has:
		return "printed", "name-in-header false negative", "worker name is a header field; " + stats
	case colName || hdrName:
		return "blank", "layout incomplete", "name is bound but did not print; " + stats
	case total == 0:
		return "other", "layout incomplete", "no columns parsed from the source"
	case len(nameLabels) > 0:
		return "other", "binding missing", "name-labelled column(s) unbound: " + strings.Join(nameLabels, ",") + "; " + stats
	case unbound == total:
		return "other", "binding missing", "no column bound; " + stats
	case colLabelsLost(e):
		return "other", "layout incomplete", "source headings lost (Column1..N or similar); " + stats
	default:
		return "other", "source data insufficient", "establishment-level or non-worker register (no worker name column); " + stats
	}
}

var lostLabelRe = regexp.MustCompile(`(?i)^column ?\d+$`)

func colLabelsLost(e workforce.FormatEntry) bool {
	n := 0
	for _, c := range e.Columns {
		if lostLabelRe.MatchString(strings.TrimSpace(c.Label)) {
			n++
		}
	}
	return n*3 >= len(e.Columns) && n > 0
}

// needsEvents: the format lists a worker only when an event, accident,
// maternity or bonus fact exists.
func needsEvents(e workforce.FormatEntry) bool {
	for _, c := range e.Columns {
		for _, p := range []string{"event.", "acc.", "mat.", "bonus."} {
			if strings.HasPrefix(c.Binding, p) {
				return true
			}
		}
	}
	return false
}

// withEvents gives the first workers one fine, damage, advance and
// accident, and the first woman a maternity case.
func withEvents(req *workforce.RenderRequest) {
	if len(req.Months) < 2 {
		return
	}
	m := &req.Months[0]
	ev := workforce.Event{Date: req.Period + "-12", Amount: "100.00", Particulars: "synthetic"}
	m.Fines, m.Damages, m.Advances = []workforce.Event{ev}, []workforce.Event{ev}, []workforce.Event{ev}
	m.Accidents = []workforce.Accident{{Date: req.Period + "-12", Nature: "synthetic cut", Place: "shop floor", DaysAbsent: "2"}}
	for i := range req.Months {
		for _, emp := range req.Employees {
			if emp.Code == req.Months[i].EmployeeCode && emp.Gender == "F" {
				req.Months[i].Maternity = &workforce.MaternityCase{NoticeDate: req.Period + "-05", ChildBirthDate: req.Period + "-20"}
				return
			}
		}
	}
}

// withGratuityLeavers gives the first six synthetic workers a date of leaving
// inside the wage period, so a notice for payment of gratuity (Social
// Security (Maharashtra) Rules, 2026, Form XIII), which lists only leavers and
// workers paid gratuity, has notices to print. The synthetic month has no
// leavers.
func withGratuityLeavers(req *workforce.RenderRequest) {
	for i := range req.Employees {
		if i < 6 && req.Period != "" {
			req.Employees[i].DOL = req.Period + "-20"
		}
	}
}
