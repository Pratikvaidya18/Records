// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

import (
	"strings"
	"testing"

	"interim-registers/workforce"
)

func canvasFor(e workforce.FormatEntry) *workforce.Canvas {
	c := &workforce.Canvas{Enabled: true, Paper: "A4", Orientation: "landscape", MarginMM: 10, GridMM: 5, Snap: true}
	c.Blocks = append(c.Blocks,
		workforce.CanvasBlock{ID: "title", Kind: "title", X: 60, Y: 12, W: 177, H: 14},
		workforce.CanvasBlock{ID: "act", Kind: "act_rule", X: 60, Y: 27, W: 177, H: 8},
		workforce.CanvasBlock{ID: "est", Kind: "establishment", Label: "Establishment", X: 12, Y: 40, W: 120, H: 10},
		workforce.CanvasBlock{ID: "per", Kind: "period", Label: "Period", X: 180, Y: 40, W: 100, H: 10},
		workforce.CanvasBlock{ID: "sig", Kind: "signature", X: 190, Y: 180, W: 90, H: 15},
	)
	x := 12.0
	n := float64(len(e.Columns))
	unit := 270.0 / (n + 0.6) // the second column is drawn 1.6 times as wide
	for i, col := range e.Columns {
		w := unit
		if i == 1 {
			w *= 1.6
		}
		c.Blocks = append(c.Blocks, workforce.CanvasBlock{ID: "col-" + col.Key, Kind: "column", Ref: col.Key, X: x, Y: 60, W: w, H: 12})
		x += w
	}
	return c
}

func TestGovCanvasValidationBoundsOverlapRefs(t *testing.T) {
	e := workforce.FormatEntry{Columns: []workforce.Column{{Key: "c01"}, {Key: "c02"}}, HeaderFields: []workforce.HeaderField{{Label: "Name", Binding: "loc.name"}}}
	if got := govCanvasIssues(e); len(got) != 0 {
		t.Fatalf("nil canvas: %v", got)
	}
	e.Canvas = &workforce.Canvas{Enabled: false, Blocks: []workforce.CanvasBlock{{Kind: "title", X: -5, W: -1}}}
	if got := govCanvasIssues(e); len(got) != 0 {
		t.Fatalf("disabled canvas validated: %v", got)
	}
	e.Canvas = &workforce.Canvas{Enabled: true, Blocks: []workforce.CanvasBlock{
		{ID: "a", Kind: "title", X: 20, Y: 20, W: 100, H: 10},
		{ID: "b", Kind: "act_rule", X: 50, Y: 25, W: 100, H: 10},          // overlaps title
		{ID: "c", Kind: "period", X: -1, Y: 20, W: 10, H: 10},             // negative
		{ID: "d", Kind: "establishment", X: 290, Y: 20, W: 20, H: 10},     // off the 297 mm sheet
		{ID: "e", Kind: "signature", X: 20, Y: 100, W: 0, H: 10},          // zero width
		{ID: "f", Kind: "column", Ref: "zz", X: 20, Y: 150, W: 20, H: 10}, // unknown column
		{ID: "g", Kind: "header_field", Ref: "emp.name", X: 20, Y: 170, W: 20, H: 10},
		{ID: "h", Kind: "column", Ref: "c01", X: 5, Y: 60, W: 20, H: 10},   // inside margin
		{ID: "i", Kind: "column", Ref: "c01", X: 100, Y: 60, W: 20, H: 10}, // duplicate
		{ID: "j", Kind: "bogus", X: 1, Y: 1, W: 1, H: 1},
	}}
	got := govCanvasIssues(e)
	want := map[string]string{"canvas_overlap": "warning", "canvas_bounds": "error", "canvas_size": "error", "canvas_unknown_column": "error",
		"canvas_unknown_header": "error", "canvas_margin": "warning", "canvas_duplicate": "error", "canvas_kind": "error", "canvas_columns_auto": "info"}
	for code, level := range want {
		found := false
		for _, i := range got {
			if i.Code == code && i.Level == level {
				found = true
			}
		}
		if !found {
			t.Errorf("missing %s %s in %v", level, code, got)
		}
	}
	if s := govCanvasSafety(&workforce.Canvas{Blocks: make([]workforce.CanvasBlock, govMaxCanvasBlocks+1)}); len(s) == 0 {
		t.Fatal("too many blocks accepted")
	}
	if s := govCanvasSafety(&workforce.Canvas{Blocks: []workforce.CanvasBlock{{X: 1e9}}}); len(s) == 0 {
		t.Fatal("absurd coordinate accepted")
	}
	// a clean canvas has no errors or warnings
	e.Canvas = canvasFor(e)
	for _, i := range govCanvasIssues(e) {
		if i.Level != "info" {
			t.Fatalf("clean canvas: %+v", i)
		}
	}
}

func TestGovCanvasOrderFollowsX(t *testing.T) {
	e := workforce.FormatEntry{Columns: []workforce.Column{{Key: "c01"}, {Key: "c02"}, {Key: "c03"}}}
	e.Canvas = &workforce.Canvas{Enabled: true, Blocks: []workforce.CanvasBlock{
		{Kind: "column", Ref: "c01", X: 100, W: 10, H: 5}, {Kind: "column", Ref: "c02", X: 20, W: 10, H: 5}, {Kind: "column", Ref: "c03", X: 60, W: 10, H: 5}}}
	govApplyCanvasOrder(&e)
	if e.Columns[0].Key != "c02" || e.Columns[1].Key != "c03" || e.Columns[2].Key != "c01" {
		t.Fatalf("order: %+v", e.Columns)
	}
	e.Canvas.Blocks = e.Canvas.Blocks[:2] // c03 not placed: order unchanged
	e.Columns = []workforce.Column{{Key: "c01"}, {Key: "c02"}, {Key: "c03"}}
	govApplyCanvasOrder(&e)
	if e.Columns[0].Key != "c01" {
		t.Fatalf("partial canvas reordered: %+v", e.Columns)
	}
}

// The canvas is saved, validated, and the preview (real statutory renderer,
// printing faked so the HTML is visible) draws the positioned header band,
// the moved signature block and the canvas column order and widths.
func TestGovCanvasSavedValidatedAndRenderedInPreview(t *testing.T) {
	e := newGovEnv(t)
	author := e.persona("author.demo@records.example")
	l := buildDemoLayout(t, author)
	before := author.do("POST", "/gov/layouts/"+l.ID+"/preview", map[string]any{"test_id": "t1"})
	if before.Status != 200 || strings.Contains(string(before.Body), "class=\"cvb\"") {
		t.Fatalf("auto layout preview: %d", before.Status)
	}
	d := l.Draft
	if len(d.Entry.FooterLines) == 0 {
		d.Entry.FooterLines = []string{"Signature of the employer"}
	}
	hasLoc := false
	for _, h := range d.Entry.HeaderFields {
		hasLoc = hasLoc || h.Binding == "loc.name"
	}
	if !hasLoc {
		d.Entry.HeaderFields = append(d.Entry.HeaderFields, workforce.HeaderField{Label: "Name of the establishment", Binding: "loc.name"})
	}
	d.Entry.Canvas = canvasFor(d.Entry)
	// drag the last column to the far left on the canvas
	last := d.Entry.Columns[len(d.Entry.Columns)-1].Key
	for i := range d.Entry.Canvas.Blocks {
		if d.Entry.Canvas.Blocks[i].Ref == last {
			d.Entry.Canvas.Blocks[i].X = 10.5
		}
	}
	r := author.do("PUT", "/gov/layouts/"+l.ID, map[string]any{"expected_revision": l.Revision, "draft": d})
	if r.Status != 200 {
		t.Fatalf("save canvas: %d %s", r.Status, r.Body)
	}
	decodeInto(t, r, &l)
	if l.Draft.Entry.Canvas == nil || !l.Draft.Entry.Canvas.Enabled || len(l.Draft.Entry.Canvas.Blocks) != len(d.Entry.Canvas.Blocks) {
		t.Fatalf("canvas not kept: %+v", l.Draft.Entry.Canvas)
	}
	var v govLayoutValidation
	decodeInto(t, author.do("POST", "/gov/layouts/"+l.ID+"/validate", map[string]any{}), &v)
	for _, i := range v.Issues {
		if strings.HasPrefix(i.Code, "canvas_") && i.Level == "error" {
			t.Fatalf("canvas error: %+v", i)
		}
	}
	if !v.OK {
		t.Fatalf("canvas layout not valid: %+v", v.Issues)
	}
	r = author.do("POST", "/gov/layouts/"+l.ID+"/preview", map[string]any{"test_id": "t1"})
	if r.Status != 200 {
		t.Fatalf("preview: %d %s", r.Status, r.Body)
	}
	html := string(r.Body)
	for _, want := range []string{"class=\"cvb\"", "cv cv-title", "cv cv-act_rule", "cv cv-establishment", "cv cv-period", "sig cvs"} {
		if !strings.Contains(html, want) {
			t.Fatalf("preview lacks %q", want)
		}
	}
	// the moved column now prints first
	lastLabel := ""
	for _, c := range d.Entry.Columns {
		if c.Key == last {
			lastLabel = c.Label
		}
	}
	// Headings may wrap over lines on a narrower page; compare on single spaces.
	thead := strings.Join(strings.Fields(html[strings.Index(html, "<thead>"):]), " ")
	firstLabel := d.Entry.Columns[0].Label
	if i, j := strings.Index(thead, lastLabel), strings.Index(thead, firstLabel); i < 0 || j < 0 || i > j {
		t.Fatalf("canvas column order not printed (%q at %d, %q at %d)", lastLabel, i, firstLabel, j)
	}
	if before.Header.Get("X-Content-SHA256") == r.Header.Get("X-Content-SHA256") {
		t.Fatal("canvas did not change the rendered output")
	}
	// disabling the canvas returns to the automatic layout
	d = l.Draft
	d.Entry.Canvas.Enabled = false
	r = author.do("PUT", "/gov/layouts/"+l.ID, map[string]any{"expected_revision": l.Revision, "draft": d})
	decodeInto(t, r, &l)
	r = author.do("POST", "/gov/layouts/"+l.ID+"/preview", map[string]any{"test_id": "t1"})
	if strings.Contains(string(r.Body), "class=\"cvb\"") {
		t.Fatal("disabled canvas still drawn")
	}
	// an off-sheet block fails validation
	d = l.Draft
	d.Entry.Canvas.Enabled = true
	d.Entry.Canvas.Blocks[0].X = 400
	r = author.do("PUT", "/gov/layouts/"+l.ID, map[string]any{"expected_revision": l.Revision, "draft": d})
	decodeInto(t, r, &l)
	decodeInto(t, author.do("POST", "/gov/layouts/"+l.ID+"/validate", map[string]any{}), &v)
	if v.OK || !hasIssue(v.Issues, "canvas_bounds") {
		t.Fatalf("off-sheet block passed: %+v", v.Issues)
	}
}
