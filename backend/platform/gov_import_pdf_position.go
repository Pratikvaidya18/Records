// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

import (
	"bytes"
	"context"
	"html"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// ---------- PDF tables with narrow column gaps (E-01) ----------

// A compact bordered table printed by a browser separates its cells by a
// padding of a few points, which "pdftotext -layout" renders as one space,
// the same as the space between two words of one heading. The word boxes
// ("pdftotext -bbox") keep the true positions, so cells are split where the
// gap between two words is wider than an ordinary word space.

// govPDFCellGap is the gap, as a share of the word box height, above which
// two neighbouring words belong to different cells. A word space measures
// 0.25 to 0.30 of the box height in the registers Records itself prints; the
// padding of a compact table cell 0.5 or more.
const govPDFCellGap = 0.4

type govPDFWord struct {
	x0, x1, y0, y1 float64
	text           string
}

var govPDFWordRe = regexp.MustCompile("<word xMin=\"([-0-9.]+)\" yMin=\"([-0-9.]+)\" xMax=\"([-0-9.]+)\" yMax=\"([-0-9.]+)\">([^<]*)</word>|<page ")

// govPDFWordBoxes returns the positioned words of the first pages; replaceable
// in tests. It reports no words (and no error) when pdftotext is not installed.
var govPDFWordBoxes = func(ctx context.Context, data []byte) ([]govPDFWord, error) {
	bin, err := exec.LookPath("pdftotext")
	if err != nil {
		return nil, nil
	}
	dir, err := os.MkdirTemp("", "gov-pdf-import-")
	if err != nil {
		return nil, nil
	}
	defer os.RemoveAll(dir)
	in := filepath.Join(dir, "in.pdf")
	if err := os.WriteFile(in, data, 0o600); err != nil {
		return nil, nil
	}
	ctx, cancel := context.WithTimeout(ctx, govImportPDFTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, bin, "-bbox", "-enc", "UTF-8", "-f", "1", "-l", strconv.Itoa(govImportPDFPages), "-q", in, "-")
	var out bytes.Buffer
	cmd.Stdout = &govLimitedBuffer{b: &out, n: 8 << 20}
	if err := cmd.Run(); err != nil {
		return nil, nil
	}
	var words []govPDFWord
	page := 0
	for _, m := range govPDFWordRe.FindAllStringSubmatch(strings.ToValidUTF8(out.String(), ""), -1) {
		if m[1] == "" {
			page++
			continue
		}
		var v [4]float64
		for i := range v {
			v[i], _ = strconv.ParseFloat(m[i+1], 64)
		}
		off := float64(page) * 100000 // pages never share a line
		t := strings.TrimSpace(html.UnescapeString(m[5]))
		if t != "" {
			words = append(words, govPDFWord{x0: v[0], x1: v[2], y0: v[1] + off, y1: v[3] + off, text: t})
		}
	}
	return words, nil
}

// govPDFCell is one cell of a line of positioned text.
type govPDFCell struct {
	x0, x1 float64
	text   string
}

// govPDFWordLines groups words into lines (top to bottom) and each line into
// cells: words closer than govPDFCellGap of their box height share a cell.
func govPDFWordLines(words []govPDFWord) [][]govPDFCell {
	ws := append([]govPDFWord(nil), words...)
	sort.SliceStable(ws, func(i, j int) bool { return (ws[i].y0+ws[i].y1)/2 < (ws[j].y0+ws[j].y1)/2 })
	var lines [][]govPDFWord
	for _, w := range ws {
		mid := (w.y0 + w.y1) / 2
		if n := len(lines); n > 0 {
			f := lines[n-1][0]
			if h := f.y1 - f.y0; mid-(f.y0+f.y1)/2 <= 0.5*h {
				lines[n-1] = append(lines[n-1], w)
				continue
			}
		}
		lines = append(lines, []govPDFWord{w})
	}
	var out [][]govPDFCell
	for _, l := range lines {
		sort.SliceStable(l, func(i, j int) bool { return l[i].x0 < l[j].x0 })
		var cells []govPDFCell
		for i, w := range l {
			if i > 0 {
				if h := w.y1 - w.y0; w.x0-l[i-1].x1 <= govPDFCellGap*h {
					c := &cells[len(cells)-1]
					c.text += " " + w.text
					c.x1 = max(c.x1, w.x1)
					continue
				}
			}
			cells = append(cells, govPDFCell{x0: w.x0, x1: w.x1, text: w.text})
		}
		out = append(out, cells)
	}
	return out
}

// govPDFOverlap is the horizontal overlap of [a0,a1] and [b0,b1].
func govPDFOverlap(a0, a1, b0, b1 float64) float64 { return max(0, min(a1, b1)-max(a0, b0)) }

// govPDFColumnOf returns the heading column a cell belongs to: the one it
// overlaps most, or the nearest one when it overlaps none.
func govPDFColumnOf(head []govPDFCell, c govPDFCell) int {
	best, bestOv, bestDist := 0, -1.0, 0.0
	for k, h := range head {
		ov := govPDFOverlap(h.x0, h.x1, c.x0, c.x1)
		d := max(h.x0-c.x1, c.x0-h.x1, 0)
		if ov > bestOv || (ov == bestOv && ov <= 0 && d < bestDist) {
			best, bestOv, bestDist = k, ov, d
		}
	}
	return best
}

// readPDFTableByPosition reads the table from the word boxes. It returns the
// number of heading cells (0 when the PDF has no table it can read this way)
// and the rows in the same shape readPDFTable builds.
func readPDFTableByPosition(words []govPDFWord) (heads int, titles []string, table [][]string) {
	lines := govPDFWordLines(words)
	if len(lines) > govImportMaxRows {
		lines = lines[:govImportMaxRows]
	}
	head, best := -1, 2
	for i := 0; i < len(lines) && i < 80; i++ {
		n := 0
		for _, c := range lines[i] {
			if !govNumericText(c.text) {
				n++
			}
		}
		if n <= best {
			continue
		}
		// A heading line is a table's: the lines under it put text under its
		// cells (a justified paragraph does not).
		aligned := 0
		for j := i + 1; j < len(lines) && j <= i+30; j++ {
			cols := map[int]bool{}
			for _, c := range lines[j] {
				if govPDFOverlap(lines[i][0].x0, lines[i][len(lines[i])-1].x1, c.x0, c.x1) > 0 {
					cols[govPDFColumnOf(lines[i], c)] = true
				}
			}
			if len(cols) >= max(2, len(lines[i])/3) {
				aligned++
			}
		}
		if aligned >= 1 {
			head, best = i, n
		}
	}
	if head < 0 {
		return 0, nil, nil
	}
	for i, l := range lines {
		if i < head {
			var parts []string
			for _, c := range l {
				parts = append(parts, c.text)
			}
			titles = append(titles, strings.Join(strings.Fields(strings.Join(parts, " ")), " "))
			continue
		}
		row := make([]string, len(lines[head]))
		for _, c := range l {
			k := govPDFColumnOf(lines[head], c)
			if row[k] != "" {
				row[k] += " "
			}
			row[k] += c.text
		}
		table = append(table, row)
	}
	if len(titles) > 6 {
		titles = titles[len(titles)-6:]
	}
	return len(lines[head]), titles, table
}
