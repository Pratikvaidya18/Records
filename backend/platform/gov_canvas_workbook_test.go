// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

import (
	"strings"
	"testing"
)

func saveCanvasLayout(t *testing.T, author *client) layoutResp {
	t.Helper()
	l := buildDemoLayout(t, author)
	d := l.Draft
	if len(d.Entry.FooterLines) == 0 {
		d.Entry.FooterLines = []string{"Signature of the employer"}
	}
	d.Entry.Canvas = canvasFor(d.Entry)
	r := author.do("PUT", "/gov/layouts/"+l.ID, map[string]any{"expected_revision": l.Revision, "draft": d})
	if r.Status != 200 {
		t.Fatalf("save canvas: %d %s", r.Status, r.Body)
	}
	decodeInto(t, r, &l)
	return l
}

// EDG-01: with the visual canvas on, the title is drawn in the canvas band and
// the workbook step used to fail (title_lines null), so every preview, sandbox
// run and release returned 502 while validation said "Ready".
func TestEDG01CanvasLayoutPreviewValidateAndSandboxWithWorkbook(t *testing.T) {
	e := newGovEnvWorkbook(t, false, "") // real workbook step
	author := e.persona(PlatformPersonas[0].Email)
	l := saveCanvasLayout(t, author)
	if l.Draft.Entry.Canvas == nil || !l.Draft.Entry.Canvas.Enabled {
		t.Fatal("canvas is not on")
	}
	r := author.do("POST", "/gov/layouts/"+l.ID+"/preview", map[string]any{"test_id": "t1"})
	if r.Status != 200 {
		t.Fatalf("canvas preview: %d %s", r.Status, r.Body)
	}
	if !strings.Contains(string(r.Body), "class=\"cvb\"") {
		t.Fatal("canvas band not drawn")
	}
	var v govLayoutValidation
	decodeInto(t, author.do("POST", "/gov/layouts/"+l.ID+"/validate", map[string]any{}), &v)
	if !v.OK {
		t.Fatalf("canvas layout not valid: %+v", v.Issues)
	}
	// the sandbox run prints the page and builds the workbook for real
	r = author.do("POST", "/gov/sandbox/runs", map[string]any{"layout_ids": []string{l.ID}})
	if r.Status != 201 {
		t.Fatalf("sandbox run: %d %s", r.Status, r.Body)
	}
	if st := r.json(t)["status"]; st != "passed" {
		t.Fatalf("sandbox status %v: %s", st, r.Body)
	}
}

// Validation must not say "Ready" for a layout whose workbook cannot be built.
func TestEDG01ValidationFailsWhenWorkbookCannotBeBuilt(t *testing.T) {
	e := newGovEnvWorkbook(t, false, "/nonexistent/python3")
	author := e.persona(PlatformPersonas[0].Email)
	l := saveCanvasLayout(t, author)
	var v govLayoutValidation
	decodeInto(t, author.do("POST", "/gov/layouts/"+l.ID+"/validate", map[string]any{}), &v)
	if v.OK {
		t.Fatalf("a layout whose workbook cannot be built passed validation: %+v", v.Issues)
	}
	if !hasIssue(v.Issues, "workbook_failed") {
		t.Fatalf("no issue names the workbook failure: %+v", v.Issues)
	}
	if hasIssue(v.Issues, "overflow") {
		t.Fatalf("a workbook failure is not an overflow: %+v", v.Issues)
	}
}
