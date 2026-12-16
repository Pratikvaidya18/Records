package statutory

import (
	"context"
	"html"
	"regexp"
	"strings"
	"testing"

	"interim-registers/library"
	"interim-registers/render"
)

// TestStateKarmaSheetsRenderFilled renders every Karma pack sheet of
// Maharashtra (10), Karnataka (4) and Tamil Nadu (4) for the synthetic
// dataset: each produces a PDF whose page HTML carries the establishment, no
// placeholder ("Column7") headings, and - where the form records employees -
// the employees' names and codes.
func TestStateKarmaSheetsRenderFilled(t *testing.T) {
	lib, err := library.Load()
	if err != nil {
		t.Fatal(err)
	}
	var page string
	fake := func(ctx context.Context, h []byte, p render.PrintPlan) ([]byte, render.PrintInfo, error) {
		page = string(h)
		return []byte("%PDF-1.4 fake"), render.PrintInfo{Engine: "fake", Planned: len(p.Pages)}, nil
	}
	r := New(Config{FormatsDir: formatsSourceDir(t), Print: fake})
	placeholder := regexp.MustCompile(`>\s*Column\d+\s*<`)
	n := 0
	for _, e := range lib.All() {
		if e.State != "Maharashtra" && e.State != "Karnataka" && e.State != "Tamil Nadu" || !strings.HasPrefix(e.ID, "karma-lc-") {
			continue
		}
		n++
		t.Run(e.ID, func(t *testing.T) {
			for _, c := range e.Columns {
				if regexp.MustCompile(`^Column\d+$`).MatchString(strings.TrimSpace(c.Label)) {
					t.Errorf("placeholder heading %q (%s)", c.Label, c.Key)
				}
			}
			page = ""
			req := syntheticRequest(e)
			if isGratuityNotice(e) { // lists only leavers; the synthetic month has none
				withGratuityLeavers(&req)
			}
			res, err := r.Render(context.Background(), req)
			if err != nil {
				t.Fatal(err)
			}
			if len(res.PDF) == 0 || page == "" {
				t.Fatal("no PDF")
			}
			text := html.UnescapeString(page)
			if placeholder.MatchString(page) {
				t.Error("placeholder heading printed")
			}
			if !strings.Contains(text, req.Location.Name) && !strings.Contains(text, "Karma Demo Manufacturing") {
				t.Error("establishment not printed")
			}
			emp := false
			for _, c := range e.Columns {
				if c.Binding == "emp.name" || c.Binding == "emp.code" {
					emp = true
				}
			}
			for _, c := range e.Columns { // event registers (accidents, maternity) have rows only for events; the synthetic month has none
				if strings.HasPrefix(c.Binding, "acc.") || strings.HasPrefix(c.Binding, "mat.") {
					emp = false
				}
			}
			flatText := strings.Join(strings.Fields(text), "")
			if emp && !strings.Contains(text, "Asha Synthetic") && !strings.Contains(text, "KD-001") && !strings.Contains(flatText, "AshaSynthetic") {
				t.Error("employee rows not filled")
			}
		})
	}
	// 19 since the Social Security (Maharashtra) Rules, 2026 Form XIII
	// (notice for payment of gratuity, from 01-12-2026) joined the library.
	if n != 19 {
		t.Fatalf("%d state sheets, want 19", n)
	}
}
