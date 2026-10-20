// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"interim-registers/library"
	"interim-registers/render"
	"interim-registers/statutory"
	"interim-registers/workforce"
)

// govDryRun inspects entry with the demo data of a location in its state.
func govDryRun(t *testing.T, rend *statutory.Renderer, e workforce.FormatEntry) *statutory.Inspection {
	t.Helper()
	d := govDemoSet()
	loc := d.locs[0]
	for _, l := range d.locs {
		if l.State == e.State {
			loc = l
			break
		}
	}
	period := "2026-09"
	if e.ValidTo != "" && e.ValidTo < "2026-09-01" {
		period = "2025-10"
	}
	req, err := d.request(e, GovLayoutTest{Dataset: "demo", Location: loc.Name, Period: period})
	if err != nil {
		t.Fatal(err)
	}
	in, err := rend.Inspect(context.Background(), req)
	if err != nil {
		t.Fatalf("%s: %v", e.ID, err)
	}
	return in
}

// PG-27: layouts that never rendered now render, and 60-column factory muster
// rolls print in parts on A3 instead of being blocked as too wide.
func TestGovPG27LayoutsRender(t *testing.T) {
	lib, err := library.Load()
	if err != nil {
		t.Fatal(err)
	}
	formats, _ := filepath.Abs("../../formats/source")
	rend := statutory.New(statutory.Config{FormatsDir: formats, SkipXLSX: true})
	for _, id := range []string{
		"karma-lc-central-code-ir-iii-register-for-certifide-standing-orders",
		"karma-ol-central-clra-xii-register-of-contractors",
		"otpl-tamil-nadu-clra-form-xxvi-register-of-employment-excel-pdf",
		"otpl-tamil-nadu-clra-tamil-nadu-form-xxvi-register-of-employment",
		"otpl-tamil-nadu-clra-tamil-nadu-form-xxix-register-of-advances-deduction-for-damage-or-loss-and-fines",
		"otpl-karnataka-mw-form-t-muster-roll-part-i-excel-pdf",
		"otpl-karnataka-mw-form-t-register-of-wage-part-ii-excel-pdf",
		"otpl-karnataka-mw-karnataka-form-t-muster-roll-part-i",
		"otpl-karnataka-mw-karnataka-form-t-register-of-wage-part-ii",
	} {
		e, ok := lib.Get(id)
		if !ok {
			t.Fatalf("%s missing", id)
		}
		if govNoDataBindings(e) {
			t.Errorf("%s still has no data bindings", id)
		}
		in := govDryRun(t, rend, e)
		if len(in.Blockers) > 0 || in.Pages == 0 {
			t.Errorf("%s does not render: %+v", id, in.Blockers)
		}
		if !strings.Contains(strings.Join(e.Notes, " "), "Layout repair") {
			t.Errorf("%s: repair not recorded in notes", id)
		}
	}
	ir, _ := lib.Get("karma-lc-central-code-ir-iii-register-for-certifide-standing-orders")
	if ir.Title != "Register for Certified Standing Orders" {
		t.Errorf("IR Form III title: %q", ir.Title)
	}
	if in := govDryRun(t, rend, ir); in.Mode != "blank" || len(in.Rows) == 0 {
		t.Errorf("IR Form III is not a ruled hand-filled form: mode %s, %d rows", in.Mode, len(in.Rows))
	}
	p1, _ := lib.Get("otpl-karnataka-mw-form-t-muster-roll-part-i-excel-pdf")
	p2, _ := lib.Get("otpl-karnataka-mw-form-t-register-of-wage-part-ii-excel-pdf")
	if strings.Contains(strings.Join(p1.Notes, " "), "part-ii") || !strings.Contains(strings.Join(p2.Notes, " "), "part-ii") {
		t.Errorf("Form T parts took the wrong sibling: %v / %v", p1.Notes, p2.Notes)
	}
	wide := 0
	for _, e := range lib.All() {
		if !strings.HasPrefix(e.ID, "otpl-") || e.ActCode != "factories" || len(e.Columns) < 60 {
			continue
		}
		wide++
		in := govDryRun(t, rend, e)
		if len(in.Blockers) > 0 || in.Pages == 0 {
			t.Errorf("%s (%d columns) does not render: %+v", e.ID, len(e.Columns), in.Blockers)
			continue
		}
		if in.Parts < 2 || in.PageSize != "a3_landscape" {
			t.Errorf("%s: %d part(s) on %s", e.ID, in.Parts, in.PageSize)
		}
	}
	// the printed document holds every part's pages, numbered across parts
	mr, _ := lib.Get("otpl-karnataka-factories-form-22-muster-roll-cum-register-of-wages")
	var planned int
	var html []byte
	fake := func(_ context.Context, h []byte, p render.PrintPlan) ([]byte, render.PrintInfo, error) {
		planned, html = len(p.Pages), h
		return []byte("%PDF-1.4 fake"), render.PrintInfo{Engine: "fake", Planned: len(p.Pages)}, nil
	}
	pr := statutory.New(statutory.Config{FormatsDir: formats, Print: fake, SkipXLSX: true})
	d := govDemoSet()
	req, _ := d.request(mr, GovLayoutTest{Dataset: "demo", Location: "Bengaluru HQ office", Period: "2026-09"})
	if _, err := pr.Render(context.Background(), req); err != nil {
		t.Fatalf("render wide muster roll: %v", err)
	}
	if n := strings.Count(string(html), `<div class="pg"`); n != planned || n < 2 || !strings.Contains(string(html), "Part 2 of") ||
		!strings.Contains(string(html), "of "+fmt.Sprint(planned)) {
		t.Errorf("parts: %d page divs, %d planned", n, planned)
	}
	if wide < 31 {
		t.Errorf("only %d wide factory muster rolls checked", wide)
	}
}
