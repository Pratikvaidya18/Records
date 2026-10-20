// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

// Inline SVG charts of the advisory print. Every chart prints its values as
// words and numbers too, so nothing relies on colour alone.

import (
	"fmt"
	"math"
	"strings"
)

const (
	advNavy   = "#15283F"
	advAccent = "#DF5739"
)

var advRAGColour = map[string]string{"Red": "#B42318", "Amber": "#B54708", "Green": "#067647", "R": "#B42318", "A": "#B54708", "G": "#067647"}
var advRAGTint = map[string]string{"R": "#FDE4E1", "A": "#FDEBD3", "G": "#DDF3E6", "": "#F4F6F8"}

// advDonut draws the rating split as a ring with a legend in words.
func advDonut(counts map[string]int) string {
	total := counts["Red"] + counts["Amber"] + counts["Green"]
	var b strings.Builder
	b.WriteString(`<svg class="chart" width="250" height="110" viewBox="0 0 250 110" role="img" aria-label="Findings by rating">`)
	const r, cx, cy = 40.0, 55.0, 55.0
	circ := 2 * math.Pi * r
	off := 0.0
	if total == 0 {
		fmt.Fprintf(&b, `<circle cx="%g" cy="%g" r="%g" fill="none" stroke="#DDE3EA" stroke-width="16"/>`, cx, cy, r)
	}
	for _, k := range []string{"Red", "Amber", "Green"} {
		if counts[k] == 0 || total == 0 {
			continue
		}
		seg := circ * float64(counts[k]) / float64(total)
		fmt.Fprintf(&b, `<circle cx="%g" cy="%g" r="%g" fill="none" stroke="%s" stroke-width="16" stroke-dasharray="%.2f %.2f" stroke-dashoffset="%.2f" transform="rotate(-90 %g %g)"/>`,
			cx, cy, r, advRAGColour[k], seg, circ-seg, -off, cx, cy)
		off += seg
	}
	fmt.Fprintf(&b, `<text x="%g" y="%g" text-anchor="middle" class="ct-big">%d</text><text x="%g" y="%g" text-anchor="middle" class="ct-sm">paragraphs</text>`, cx, cy+4, total, cx, cy+16)
	for i, k := range []string{"Red", "Amber", "Green"} {
		y := 30 + i*24
		fmt.Fprintf(&b, `<rect x="120" y="%d" width="12" height="12" fill="%s"/><text x="140" y="%d" class="ct">%s: %d</text>`, y, advRAGColour[k], y+10, k, counts[k])
	}
	b.WriteString(`</svg>`)
	return b.String()
}

// advTrend draws the compliance score trend with each value labelled.
func advTrend(points []map[string]any) string {
	var b strings.Builder
	const w, h, left, top, plotW, plotH = 250.0, 110.0, 26.0, 10.0, 214.0, 72.0
	fmt.Fprintf(&b, `<svg class="chart" width="%g" height="%g" viewBox="0 0 %g %g" role="img" aria-label="Compliance score trend">`, w, h, w, h)
	for _, v := range []int{0, 50, 100} {
		y := top + plotH - plotH*float64(v)/100
		fmt.Fprintf(&b, `<line x1="%g" y1="%.1f" x2="%g" y2="%.1f" stroke="#DDE3EA" stroke-width="0.6"/><text x="%g" y="%.1f" text-anchor="end" class="ct-sm">%d</text>`, left, y, left+plotW, y, left-4, y+3, v)
	}
	if len(points) == 0 {
		fmt.Fprintf(&b, `<text x="%g" y="%g" text-anchor="middle" class="ct">Score not computed yet</text></svg>`, left+plotW/2, top+plotH/2)
		return b.String()
	}
	step := plotW
	if len(points) > 1 {
		step = plotW / float64(len(points)-1)
	}
	var pts []string
	for i, p := range points {
		x := left + step*float64(i)
		if len(points) == 1 {
			x = left + plotW/2
		}
		sc := advNum(p["score"])
		y := top + plotH - plotH*sc/100
		pts = append(pts, fmt.Sprintf("%.1f,%.1f", x, y))
		fmt.Fprintf(&b, `<circle cx="%.1f" cy="%.1f" r="3" fill="%s"/><text x="%.1f" y="%.1f" text-anchor="middle" class="ct-sm">%.0f</text>`, x, y, advNavy, x, y-6, sc)
		fmt.Fprintf(&b, `<text x="%.1f" y="%g" text-anchor="middle" class="ct-sm">%s</text>`, x, top+plotH+14, advEsc(fmt.Sprint(p["period"])))
	}
	fmt.Fprintf(&b, `<polyline points="%s" fill="none" stroke="%s" stroke-width="1.6"/></svg>`, strings.Join(pts, " "), advNavy)
	return b.String()
}

func advNum(v any) float64 {
	switch x := v.(type) {
	case int:
		return float64(x)
	case float64:
		return x
	}
	return 0
}

// advBars draws findings by statute as labelled horizontal bars.
func advBars(rows []map[string]any) string {
	maxV := 1
	for _, r := range rows {
		if n := int(advNum(r["findings"])); n > maxV {
			maxV = n
		}
	}
	h := 14 + 18*len(rows)
	var b strings.Builder
	fmt.Fprintf(&b, `<svg class="chart" width="490" height="%d" viewBox="0 0 490 %d" role="img" aria-label="Findings by statute">`, h, h)
	for i, r := range rows {
		n := int(advNum(r["findings"]))
		y := 6 + 18*i
		wBar := 300 * float64(n) / float64(maxV)
		rag := fmt.Sprint(r["rag"])
		fmt.Fprintf(&b, `<text x="70" y="%d" text-anchor="end" class="ct">%s</text><rect x="78" y="%d" width="%.1f" height="11" fill="%s"/><text x="%.1f" y="%d" class="ct">%d · %s</text>`,
			y+9, advEsc(fmt.Sprint(r["code"])), y, math.Max(wBar, 1), advNavy, 84+wBar, y+9, n, advEsc(rag))
	}
	b.WriteString(`</svg>`)
	return b.String()
}

// advHeatTable renders the location by statute heat map as a table whose
// cells carry the rating letter and the count.
func advHeatTable(h advisoryHeat) (string, float64) {
	if len(h.Statutes) == 0 || len(h.Rows) == 0 {
		return `<p class="sm">No findings, so there is no heat map.</p>`, 16
	}
	cellW := math.Min(42, 380/float64(len(h.Statutes)))
	var b strings.Builder
	b.WriteString(`<table class="heat"><tr><th style="width:110pt">Location</th>`)
	for _, s := range h.Statutes {
		fmt.Fprintf(&b, `<th style="width:%.0fpt">%s</th>`, cellW, advEsc(s))
	}
	b.WriteString(`</tr>`)
	for _, r := range h.Rows {
		fmt.Fprintf(&b, `<tr><td>%s</td>`, advEsc(r.Location))
		for _, c := range r.Cells {
			label := "–"
			if c.RAG != "" {
				label = fmt.Sprintf("%s %d", c.RAG, c.Count)
			}
			fmt.Fprintf(&b, `<td class="hc" style="background:%s;color:%s">%s</td>`, advRAGTint[c.RAG], advHeatInk(c.RAG), advEsc(label))
		}
		b.WriteString(`</tr>`)
	}
	b.WriteString(`</table><p class="note">R red, A amber, G green, followed by the number of findings; – nothing found.</p>`)
	return b.String(), float64(len(h.Rows)+1)*17 + 22
}

func advHeatInk(rag string) string {
	if c := advRAGColour[rag]; c != "" {
		return c
	}
	return "#5A6676"
}

// advKMark is the Karma K monogram used in the running header and cover.
func advKMark(size float64, bg, fg string) string {
	return fmt.Sprintf(`<svg width="%g" height="%g" viewBox="0 0 24 24" role="img" aria-label="Karma"><rect width="24" height="24" rx="5" fill="%s"/><path d="M7 5h3v6l5-6h3.6l-5.6 6.4L19 19h-3.7l-4.2-5.6L10 14.6V19H7z" fill="%s"/></svg>`, size, size, bg, fg)
}
