// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

// Register Editor visual canvas: safety limits, validation (bounds, sizes,
// overlaps, references) and the column order the canvas implies.

import (
	"fmt"
	"math"
	"sort"
	"strings"

	"interim-registers/workforce"
)

const (
	govMaxCanvasBlocks = 200
	govMaxCanvasMM     = 2000.0
)

// govCanvasSafety rejects what can never be saved: too many blocks or
// non-finite / absurd coordinates.
func govCanvasSafety(c *workforce.Canvas) []govIssue {
	if c == nil {
		return nil
	}
	var out []govIssue
	if len(c.Blocks) > govMaxCanvasBlocks {
		out = append(out, govNewIssue("error", "too_large", "entry.canvas", fmt.Sprintf("A canvas may have at most %d blocks.", govMaxCanvasBlocks)))
	}
	for i, b := range c.Blocks {
		for _, v := range []float64{b.X, b.Y, b.W, b.H} {
			if math.IsNaN(v) || math.IsInf(v, 0) || math.Abs(v) > govMaxCanvasMM {
				out = append(out, govNewIssue("error", "canvas_invalid_number", fmt.Sprintf("entry.canvas.blocks[%d]", i), "Canvas positions must be numbers of millimetres on the sheet."))
				break
			}
		}
		if len(b.ID) > 64 || len(b.Ref) > 200 || len(b.Label) > govMaxLayoutLabelLen {
			out = append(out, govNewIssue("error", "too_large", fmt.Sprintf("entry.canvas.blocks[%d]", i), "A canvas block id, reference or label is too long."))
		}
	}
	for _, v := range []float64{c.MarginMM, c.GridMM} {
		if math.IsNaN(v) || math.IsInf(v, 0) || v < 0 || v > 100 {
			out = append(out, govNewIssue("error", "canvas_invalid_number", "entry.canvas", "Canvas margin and grid must be between 0 and 100 mm."))
			break
		}
	}
	return out
}

func govRectsOverlap(a, b workforce.CanvasBlock) bool {
	const eps = 0.01
	return a.X < b.X+b.W-eps && b.X < a.X+a.W-eps && a.Y < b.Y+b.H-eps && b.Y < a.Y+a.H-eps
}

// govCanvasIssues validates an enabled canvas: every block has a positive
// size, sits on the sheet (errors) and inside the margins (warnings);
// references point at real columns and header fields; header blocks and
// column blocks do not overlap (warnings).
func govCanvasIssues(e workforce.FormatEntry) []govIssue {
	c := e.Canvas
	if c == nil || !c.Enabled {
		return nil
	}
	var out []govIssue
	switch c.Paper {
	case "", "A4", "A3", "Letter":
	default:
		out = append(out, govNewIssue("error", "canvas_paper", "entry.canvas.paper", "Choose A4, A3 or Letter for the canvas sheet."))
	}
	switch c.Orientation {
	case "", "landscape", "portrait":
	default:
		out = append(out, govNewIssue("error", "canvas_orientation", "entry.canvas.orientation", "Choose portrait or landscape for the canvas sheet."))
	}
	if c.Paper == "Letter" {
		out = append(out, govNewIssue("info", "canvas_paper_scaled", "entry.canvas.paper", "Registers print on A4 or A3; positions drawn on Letter are scaled to the printed page."))
	}
	pw, ph := c.PaperMM()
	mg := c.Margin()
	cols := map[string]bool{}
	for _, col := range e.Columns {
		cols[col.Key] = true
	}
	hdr := map[string]bool{}
	for _, h := range e.HeaderFields {
		hdr[h.Binding] = true
		hdr[h.Label] = true
	}
	seen := map[string]bool{}
	placedCols := map[string]bool{}
	var header, columns []workforce.CanvasBlock
	for i, b := range c.Blocks {
		f := fmt.Sprintf("entry.canvas.blocks[%d]", i)
		name := b.Label
		if name == "" {
			name = strings.ReplaceAll(b.Kind, "_", " ")
		}
		if !contains(workforce.CanvasBlockKinds, b.Kind) {
			out = append(out, govNewIssue("error", "canvas_kind", f, fmt.Sprintf("Canvas block %q has an unknown kind %q.", name, b.Kind)))
			continue
		}
		if why := govUnsafeText(b.Label); why != "" {
			out = append(out, govNewIssue("error", "unsafe_text", f, "Canvas block label "+why+"."))
		}
		if b.W <= 0 || b.H <= 0 {
			out = append(out, govNewIssue("error", "canvas_size", f, fmt.Sprintf("Canvas block %q must have a width and height above zero.", name)))
		} else if b.W < 3 || b.H < 3 {
			out = append(out, govNewIssue("warning", "canvas_tiny", f, fmt.Sprintf("Canvas block %q is smaller than 3 mm; its text will grow the block when printed.", name)))
		}
		if b.X < 0 || b.Y < 0 {
			out = append(out, govNewIssue("error", "canvas_bounds", f, fmt.Sprintf("Canvas block %q starts off the sheet (negative position).", name)))
		} else if b.X+b.W > pw+0.01 || b.Y+b.H > ph+0.01 {
			out = append(out, govNewIssue("error", "canvas_bounds", f, fmt.Sprintf("Canvas block %q runs off the %.0f × %.0f mm sheet.", name, pw, ph)))
		} else if b.X < mg-0.01 || b.Y < mg-0.01 || b.X+b.W > pw-mg+0.01 || b.Y+b.H > ph-mg+0.01 {
			out = append(out, govNewIssue("warning", "canvas_margin", f, fmt.Sprintf("Canvas block %q crosses the %.0f mm margin; it is kept inside the printable area when printed.", name, mg)))
		}
		key := b.Kind + "|" + b.Ref
		if seen[key] {
			out = append(out, govNewIssue("error", "canvas_duplicate", f, fmt.Sprintf("Canvas block %q is placed twice.", name)))
		}
		seen[key] = true
		switch b.Kind {
		case "column":
			if !cols[b.Ref] {
				out = append(out, govNewIssue("error", "canvas_unknown_column", f, fmt.Sprintf("Canvas block %q points at column %q, which is not in the layout.", name, b.Ref)))
			} else {
				placedCols[b.Ref] = true
			}
			columns = append(columns, b)
		case "header_field":
			if b.Ref == "" || !hdr[b.Ref] {
				out = append(out, govNewIssue("error", "canvas_unknown_header", f, fmt.Sprintf("Canvas block %q points at header field %q, which is not in the header block.", name, b.Ref)))
			}
			header = append(header, b)
		default:
			header = append(header, b)
		}
	}
	for i := 0; i < len(header); i++ {
		for j := i + 1; j < len(header); j++ {
			if govRectsOverlap(header[i], header[j]) {
				out = append(out, govNewIssue("warning", "canvas_overlap", "entry.canvas", fmt.Sprintf("Canvas blocks %q and %q overlap; printed text may sit on top of each other.", govBlockName(header[i]), govBlockName(header[j]))))
			}
		}
	}
	sort.SliceStable(columns, func(i, j int) bool { return columns[i].X < columns[j].X })
	for i := 0; i+1 < len(columns); i++ {
		if columns[i].X+columns[i].W > columns[i+1].X+0.01 {
			out = append(out, govNewIssue("warning", "canvas_overlap", "entry.canvas", fmt.Sprintf("Column blocks %q and %q overlap; columns print side by side in their left-to-right order.", govBlockName(columns[i]), govBlockName(columns[i+1]))))
		}
	}
	if missing := len(cols) - len(placedCols); missing > 0 && len(placedCols) > 0 {
		out = append(out, govNewIssue("info", "canvas_columns_auto", "entry.canvas", fmt.Sprintf("%d column(s) are not on the canvas; column widths use the automatic layout until every column is placed.", missing)))
	}
	minY, maxY := math.Inf(1), 0.0
	for _, b := range header {
		if b.Kind == "signature" {
			continue
		}
		minY, maxY = math.Min(minY, b.Y), math.Max(maxY, b.Y+b.H)
	}
	if maxY-minY > ph*0.45 {
		out = append(out, govNewIssue("warning", "canvas_band_tall", "entry.canvas", "The header blocks spread over more than 45% of the sheet; they are drawn closer together so the table has room."))
	}
	return out
}

func govBlockName(b workforce.CanvasBlock) string {
	if b.Label != "" {
		return b.Label
	}
	if b.Ref != "" {
		return b.Ref
	}
	return strings.ReplaceAll(b.Kind, "_", " ")
}

// govApplyCanvasOrder orders the columns left to right as they sit on an
// active canvas when every column is placed (the structured order otherwise).
func govApplyCanvasOrder(e *workforce.FormatEntry) {
	c := e.Canvas
	if !c.Active() || len(e.Columns) == 0 {
		return
	}
	x := map[string]float64{}
	for _, b := range c.Blocks {
		if b.Kind == "column" {
			x[b.Ref] = b.X
		}
	}
	for _, col := range e.Columns {
		if _, ok := x[col.Key]; !ok {
			return
		}
	}
	sort.SliceStable(e.Columns, func(i, j int) bool { return x[e.Columns[i].Key] < x[e.Columns[j].Key] })
}
