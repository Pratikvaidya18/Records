// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package statutory

// Register Editor visual canvas (workforce.Canvas) in the printed register:
// positioned header blocks are drawn in a band above the table, column block
// widths steer the column widths, and the signature block sits where it was
// drawn. Nothing is ever shrunk or cut off: a block grows to fit its text,
// and columns keep their minimum widths.

import (
	"bytes"
	"fmt"
	"math"
	"strings"

	"interim-registers/workforce"
)

type canvasBox struct {
	X, Y, W, H float64 // pt, relative to the band's top-left (content origin)
	Kind       string
	Label      []string // bold lines
	Lines      []string
	Size       float64
	LH         float64
	Bold       bool
	Center     bool
}

type canvasPlan struct {
	Boxes []canvasBox
	BandH float64
}

type canvasSig struct {
	X, W float64
}

func canvasActive(m *docModel) bool {
	return m.Entry.Canvas.Active() && m.Mode != modeForm && len(m.Sections) == 0
}

// canvasScale maps canvas millimetres to points across the content width.
func canvasScale(c *workforce.Canvas, contentW float64) (float64, float64) {
	pw, _ := c.PaperMM()
	mg := c.Margin()
	avail := (pw - 2*mg) * ptPerMM
	if avail <= 0 {
		return 1, mg
	}
	return contentW / avail * ptPerMM, mg
}

// applyCanvasWeights makes extra width follow the drawn column widths when
// every column is on the canvas. Minimum widths are unchanged.
func applyCanvasWeights(m *docModel, minW, weight []float64, contentW float64) {
	if !canvasActive(m) {
		return
	}
	w := map[string]float64{}
	for _, b := range m.Entry.Canvas.Blocks {
		if b.Kind == "column" && b.W > 0 {
			w[b.Ref] = b.W
		}
	}
	sum := 0.0
	for _, c := range m.Columns {
		v, ok := w[c.Key]
		if !ok {
			return
		}
		sum += v
	}
	if sum <= 0 {
		return
	}
	for j, c := range m.Columns {
		target := contentW * w[c.Key] / sum
		weight[j] = math.Max(target-minW[j], 0) + 1e-6
	}
}

func headerMatch(h headerVal, kind, ref string) bool {
	b := strings.ToLower(h.Binding)
	l := strings.ToLower(h.Label)
	switch kind {
	case "establishment":
		return b == "loc.name" || (b == "" && strings.Contains(l, "establishment"))
	case "period":
		return strings.HasPrefix(b, "calc.period") || strings.Contains(b, "period") || (b == "" && strings.Contains(l, "period"))
	case "header_field":
		return ref != "" && (h.Binding == ref || (h.Binding == "" && h.Label == ref))
	}
	return false
}

// planCanvas builds the header band and filters placed header fields out of
// the regular header block. Call after planTitle and planHF.
func (lp *layoutPlan) planCanvas(m *docModel, ms measurer) {
	if !canvasActive(m) {
		return
	}
	c := m.Entry.Canvas
	e := m.Entry
	pc := lp.PC
	sc, mg := canvasScale(c, lp.ContentW)
	placed := map[int]bool{}
	cp := &canvasPlan{}
	titlePlaced, rulePlaced := false, false
	for _, b := range c.Blocks {
		switch b.Kind {
		case "title":
			titlePlaced = true
		case "act_rule":
			rulePlaced = true
		}
	}
	minY := math.Inf(1)
	for _, b := range c.Blocks {
		if b.Kind != "column" && b.Kind != "signature" {
			minY = math.Min(minY, b.Y)
		}
	}
	for _, b := range c.Blocks {
		if b.Kind == "column" || b.Kind == "signature" || b.W <= 0 || b.H <= 0 {
			continue
		}
		x := math.Max((b.X-mg)*sc, 0)
		w := math.Min(b.W*sc, lp.ContentW)
		if x+w > lp.ContentW {
			x = math.Max(lp.ContentW-w, 0)
		}
		box := canvasBox{X: x, Y: math.Max((b.Y-minY)*sc, 0), W: w, H: b.H * sc, Kind: b.Kind, Size: pc.Body}
		inner := math.Max(w-4, 12)
		switch b.Kind {
		case "title":
			box.Center, box.Bold, box.Size = true, true, pc.Title
			for _, t := range lp.Title {
				txt := strings.Join(t.Lines, " ")
				if rulePlaced && e.RuleRef != "" && strings.Contains(strings.ToLower(txt), strings.ToLower(strings.Trim(e.RuleRef, "()"))) {
					continue
				}
				box.Lines = append(box.Lines, ms.wrap(txt, inner, t.Size, t.Bold)...)
				box.Size = math.Min(box.Size, t.Size)
			}
			if len(box.Lines) == 0 {
				box.Lines = ms.wrap(joinNonEmpty(" ", e.FormCode, e.Title), inner, pc.Title, true)
			}
		case "act_rule":
			box.Center, box.Size = true, pc.Sub
			ref := strings.TrimSpace(e.RuleRef)
			if ref != "" && !(strings.HasPrefix(ref, "(") && strings.HasSuffix(ref, ")")) {
				ref = "(" + ref + ")"
			}
			txt := joinNonEmpty(" ", e.Act, ref)
			if txt == "" {
				txt = b.Label
			}
			lp.note(txt)
			box.Lines = ms.wrap(txt, inner, pc.Sub, false)
		default:
			label, value := b.Label, ""
			for i, h := range m.Header {
				if !placed[i] && headerMatch(h, b.Kind, b.Ref) {
					placed[i] = true
					label, value = h.Label, h.Value
					break
				}
			}
			if label == "" {
				label = strings.ReplaceAll(b.Kind, "_", " ")
			}
			lp.note(label)
			lp.note(value)
			box.Label = ms.wrap(strings.TrimSpace(label), inner, pc.Body, true)
			box.Lines = ms.wrap(value, inner, pc.Body, false)
		}
		indic := false
		for _, l := range append(append([]string{}, box.Label...), box.Lines...) {
			indic = indic || hasIndic(l)
		}
		box.LH = lineH(box.Size, indic)
		need := float64(len(box.Label)+len(box.Lines))*box.LH + 4
		box.H = math.Ceil(math.Max(box.H, need))
		cp.Boxes = append(cp.Boxes, box)
	}
	if len(cp.Boxes) == 0 {
		return
	}
	band := func() float64 {
		h := 0.0
		for _, bx := range cp.Boxes {
			h = math.Max(h, bx.Y+bx.H)
		}
		return math.Ceil(h)
	}
	cp.BandH = band()
	if limit := (pc.Size.H - pc.MT - pc.MB) * 0.45; cp.BandH > limit {
		f := limit / cp.BandH
		for i := range cp.Boxes {
			cp.Boxes[i].Y *= f
		}
		cp.BandH = band()
	}
	lp.Canvas = cp
	if titlePlaced {
		lp.Title = nil
		lp.TitleH = 18
	} else if rulePlaced && e.RuleRef != "" {
		var keep []tline
		h := 18.0
		for _, t := range lp.Title {
			if strings.Contains(strings.ToLower(strings.Join(t.Lines, " ")), strings.ToLower(strings.Trim(e.RuleRef, "()"))) {
				continue
			}
			keep = append(keep, t)
			h += float64(len(t.Lines)) * t.LH
		}
		lp.Title, lp.TitleH = keep, h
	}
	lp.TitleH += cp.BandH + 8
	if len(placed) > 0 {
		var rest []headerVal
		for i, h := range m.Header {
			if !placed[i] {
				rest = append(rest, h)
			}
		}
		hcols := pc.HeaderCols
		if len(rest) < 2 {
			hcols = 1
		}
		lp.CanvasHeader = rest
		lp.HF, lp.HFRowH, lp.HFH = lp.planHF(rest, hcols, pc.Body, 0, ms)
	}
}

// planCanvasFooter places the signature blocks where the canvas puts them.
func (lp *layoutPlan) planCanvasFooter(m *docModel, ms measurer) {
	if !canvasActive(m) || len(m.Entry.FooterLines) == 0 {
		return
	}
	var sig *workforce.CanvasBlock
	for i, b := range m.Entry.Canvas.Blocks {
		if b.Kind == "signature" && b.W > 0 {
			sig = &m.Entry.Canvas.Blocks[i]
		}
	}
	if sig == nil {
		return
	}
	sc, mg := canvasScale(m.Entry.Canvas, lp.ContentW)
	w := math.Min(math.Max(sig.W*sc, 60), lp.ContentW)
	x := math.Min(math.Max((sig.X-mg)*sc, 0), lp.ContentW-w)
	k := len(m.Entry.FooterLines)
	bw := math.Max(w/float64(k)-12, 30)
	lp.Footer = nil
	maxl := 1
	pc := lp.PC
	for _, f := range m.Entry.FooterLines {
		var lines []string
		for _, part := range strings.Split(strings.TrimSpace(f), "\n") {
			lines = append(lines, ms.wrap(strings.TrimSpace(part), bw, pc.Body, true)...)
		}
		lp.Footer = append(lp.Footer, tline{Lines: lines, Size: pc.Body, Bold: true, LH: lineH(pc.Body, hasIndic(f))})
		maxl = max(maxl, len(lines))
	}
	lp.FooterH = sigBlockH + float64(maxl)*lineH(pc.Body, true)
	lp.CanvasSig = &canvasSig{X: x, W: w}
}

func writeCanvasBand(d *bytes.Buffer, lp *layoutPlan) {
	cp := lp.Canvas
	if cp == nil {
		return
	}
	fmt.Fprintf(d, "<div class=\"cvb\" style=\"position:relative;height:%spt\">\n", f2(cp.BandH))
	for _, b := range cp.Boxes {
		align := "left"
		if b.Center {
			align = "center"
		}
		w := "400"
		if b.Bold {
			w = "700"
		}
		fmt.Fprintf(d, "<div class=\"cv cv-%s\" style=\"position:absolute;left:%spt;top:%spt;width:%spt;height:%spt;text-align:%s;font-size:%spt;line-height:%spt;font-weight:%s;white-space:pre;overflow:visible\">",
			esc(b.Kind), f2(b.X), f2(b.Y), f2(b.W), f2(b.H), align, f2(b.Size), f2(b.LH), w)
		if len(b.Label) > 0 {
			fmt.Fprintf(d, "<div style=\"font-weight:700\">%s</div>", escLines(b.Label))
		}
		if len(b.Lines) > 0 {
			style := ""
			if len(b.Label) > 0 {
				style = " style=\"border-bottom:0.5pt solid " + colBorder + "\""
			}
			fmt.Fprintf(d, "<div%s>%s</div>", style, escLines(b.Lines))
		} else if len(b.Label) > 0 {
			d.WriteString("<div style=\"border-bottom:0.5pt solid " + colBorder + ";height:1pt\"></div>")
		}
		d.WriteString("</div>\n")
	}
	d.WriteString("</div>\n<div class=\"gap\"></div>\n")
}

// writeCanvasSig writes the signature blocks at their canvas position.
func writeCanvasSig(d *bytes.Buffer, lp *layoutPlan) {
	s := lp.CanvasSig
	bw := math.Max(s.W/float64(len(lp.Footer))-12, 30)
	fmt.Fprintf(d, "<div class=\"sig cvs\" style=\"position:relative;height:%spt\"><span style=\"position:absolute;left:%spt;width:%spt;bottom:0;display:flex;justify-content:space-between;align-items:flex-end\">", f2(lp.FooterH), f2(s.X), f2(s.W))
	for _, f := range lp.Footer {
		fmt.Fprintf(d, "<div style=\"width:%spt;font-size:%spt;line-height:%spt\">%s</div>", f2(bw), f2(f.Size), f2(f.LH), escLines(f.Lines))
	}
	d.WriteString("</span></div>\n")
}
