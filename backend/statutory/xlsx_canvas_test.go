// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package statutory

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"io"
	"strings"
	"testing"

	"interim-registers/render"
	"interim-registers/workforce"
)

// EDG-01: a Register Editor layout with the visual canvas on printed a PDF
// but the workbook helper failed with title_lines = null, so every preview,
// sandbox run and release returned 502.

func canvasDraftEntry() workforce.FormatEntry {
	e := overtimeEntry("")
	e.Source = workforce.FormatSource{Type: "builder_draft", Origin: "builder_draft"}
	e.DataStartRow = 0
	e.TitleLines = []string{"Form XIII", "Notice for payment of gratuity", "Rule 73(2)"}
	e.FormCode, e.Title, e.RuleRef = "Form XIII", "Notice for payment of gratuity", "Rule 73(2)"
	for i := range e.Columns {
		e.Columns[i].Col = 0
	}
	c := &workforce.Canvas{Enabled: true, Paper: "A4", Orientation: "landscape", MarginMM: 10, GridMM: 5, Snap: true}
	c.Blocks = append(c.Blocks,
		workforce.CanvasBlock{ID: "title", Kind: "title", X: 65, Y: 20, W: 160, H: 14},
		workforce.CanvasBlock{ID: "sig", Kind: "signature", X: 190, Y: 180, W: 90, H: 15},
	)
	x := 12.0
	unit := 270.0 / float64(len(e.Columns))
	for _, col := range e.Columns {
		c.Blocks = append(c.Blocks, workforce.CanvasBlock{ID: "col-" + col.Key, Kind: "column", Ref: col.Key, X: x, Y: 60, W: unit, H: 12})
		x += unit
	}
	e.Canvas = c
	return e
}

func xlsxRenderer() *Renderer {
	return New(Config{Print: func(ctx context.Context, h []byte, p render.PrintPlan) ([]byte, render.PrintInfo, error) {
		return h, render.PrintInfo{Engine: "html"}, nil
	}})
}

func sheetXML(t *testing.T, xlsx []byte) string {
	t.Helper()
	zr, err := zip.NewReader(bytes.NewReader(xlsx), int64(len(xlsx)))
	if err != nil {
		t.Fatal(err)
	}
	var sb strings.Builder
	for _, f := range zr.File {
		if f.Name == "xl/sharedStrings.xml" || strings.HasPrefix(f.Name, "xl/worksheets/sheet") {
			rc, _ := f.Open()
			b, _ := io.ReadAll(rc)
			rc.Close()
			sb.Write(b)
		}
	}
	return sb.String()
}

func TestEDG01CanvasTitleBlockStillBuildsWorkbook(t *testing.T) {
	req := syntheticRequest(canvasDraftEntry())
	res, err := xlsxRenderer().Render(context.Background(), req)
	if err != nil {
		t.Fatalf("render with the canvas title block on: %v", err)
	}
	if len(res.XLSX) == 0 || len(res.PDF) == 0 {
		t.Fatalf("empty output: pdf %d xlsx %d", len(res.PDF), len(res.XLSX))
	}
	x := sheetXML(t, res.XLSX)
	for _, want := range []string{"Form XIII", "Notice for payment of gratuity"} {
		if !strings.Contains(x, want) {
			t.Errorf("workbook title lacks %q", want)
		}
	}
}

func TestEDG01CanvasWithoutTitleBlockOrEmptyTitles(t *testing.T) {
	e := canvasDraftEntry()
	e.Canvas.Blocks = e.Canvas.Blocks[1:] // no title block: the printed title stays
	if _, err := xlsxRenderer().Render(context.Background(), syntheticRequest(e)); err != nil {
		t.Fatalf("canvas without a title block: %v", err)
	}
	e = canvasDraftEntry()
	e.TitleLines, e.FormCode, e.Title, e.RuleRef = nil, "", "", ""
	if _, err := xlsxRenderer().Render(context.Background(), syntheticRequest(e)); err != nil {
		t.Fatalf("canvas title block with no title text at all: %v", err)
	}
}

func TestEDG01XLSXGeneratedTitleLinesNeverNil(t *testing.T) {
	g := newXLSXGenerated(workforce.FormatEntry{}, &docModel{}, &layoutPlan{})
	if g.TitleLines == nil || g.Groups == nil || g.Labels == nil || g.Numbers == nil || g.Widths == nil || g.FooterLines == nil {
		t.Fatalf("a nil list would marshal as JSON null: %+v", g)
	}
	b, _ := json.Marshal(g)
	if strings.Contains(string(b), "null") {
		t.Fatalf("null in the helper request: %s", b)
	}
}

func TestEDG01XLSXTitleFallbackAndRuleBlock(t *testing.T) {
	e := canvasDraftEntry()
	e.Canvas.Blocks = append(e.Canvas.Blocks, workforce.CanvasBlock{ID: "act", Kind: "act_rule", X: 65, Y: 40, W: 160, H: 8})
	e.Act = "Code on Social Security, 2020"
	doc, err := prepareWith(syntheticRequest(e), PageSetup{})
	if err != nil {
		t.Fatal(err)
	}
	if len(doc.Plan.Title) != 0 {
		t.Fatalf("test needs the canvas title block to empty the printed title, got %d lines", len(doc.Plan.Title))
	}
	g := newXLSXGenerated(doc.Model.Entry, doc.Model, doc.Plan)
	var got []string
	for _, l := range g.TitleLines {
		got = append(got, l.Text)
	}
	joined := strings.Join(got, " | ")
	for _, want := range []string{"Form XIII", "Notice for payment of gratuity", "Code on Social Security, 2020"} {
		if !strings.Contains(joined, want) {
			t.Errorf("title lines %q lack %q", joined, want)
		}
	}
	if !g.TitleLines[0].Bold {
		t.Errorf("the form code line is bold: %+v", g.TitleLines[0])
	}
}

func TestEDG01XLSXHelperToleratesNullLists(t *testing.T) {
	// the Python side must not crash on null lists either (defence in depth)
	req := xlsxRequest{Mode: "generated", PreparedAt: "2026-09-30T00:00:00Z", Rows: [][]string{{"a"}}, Columns: []xlsxColumn{{Col: 1}},
		Generated: &xlsxGenerated{Sheet: "X", Labels: []string{"A"}, Orientation: "landscape", Paper: "a4"}} // title_lines, groups, numbers, widths, footer_lines, header, totals: null
	b, _ := json.Marshal(req)
	if !strings.Contains(string(b), "null") {
		t.Fatalf("test request has no null list: %s", b)
	}
	out, _, err := New(Config{}).runXLSXHelper(context.Background(), req, nil)
	if err != nil || len(out) == 0 {
		t.Fatalf("helper failed on null lists: %v", err)
	}
}

func TestEDG01InspectReportsWorkbookFailure(t *testing.T) {
	// a layout the workbook step cannot build must not pass validation as Ready
	r := New(Config{Python: "/nonexistent/python3"})
	in, err := r.Inspect(context.Background(), syntheticRequest(canvasDraftEntry()))
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, b := range in.Blockers {
		if strings.HasPrefix(b.Code, "XLSX_") {
			found = true
		}
	}
	if !found {
		t.Fatalf("Inspect did not report the workbook failure: %+v", in.Blockers)
	}
	// a healthy renderer reports none, with the canvas on
	in, err = xlsxRenderer().Inspect(context.Background(), syntheticRequest(canvasDraftEntry()))
	if err != nil || len(in.Blockers) != 0 {
		t.Fatalf("healthy canvas layout blocked: %v %+v", err, in.Blockers)
	}
}
