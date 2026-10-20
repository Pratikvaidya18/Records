// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

// Fixed-page layout of the advisory print. Chromium prints exactly the pages
// planned here (render.PrintHTML checks the count), so every block carries a
// conservative height estimate in points; a block that does not fit starts a
// new page. Footnotes are kept on the page of the paragraph that cites them,
// and headings are recorded with their page for the table of contents.

import (
	"fmt"
	"html"
	"math"
	"strings"
)

const (
	advPageH      = 841.89
	advBodyBudget = 668.0 // page height less header, footer and margins
	advNoteLineH  = 10.5
	advBodyLineH  = 14.2 // 9.6pt serif at 1.45
	advBodyCPL    = 104  // characters per body line (about 120 fit), conservative
)

type advPage struct {
	body  strings.Builder
	used  float64
	notes []advisoryFootnote
	plain bool // cover: no running header
}

type advTOC struct {
	Level int
	No    string
	Title string
	Page  int
}

type advLayout struct {
	pages []*advPage
	toc   []advTOC
}

func advEsc(s string) string { return html.EscapeString(s) }

// advLines estimates how many lines text takes at cpl characters per line.
func advLines(text string, cpl int) int {
	n := 0
	for _, para := range strings.Split(text, "\n") {
		n += int(math.Ceil(float64(len([]rune(para))+1) / float64(cpl)))
	}
	if n < 1 {
		n = 1
	}
	return n
}

func advTextH(text string, cpl int) float64 { return float64(advLines(text, cpl)) * advBodyLineH }

func (l *advLayout) cur() *advPage {
	if len(l.pages) == 0 {
		l.newPage()
	}
	return l.pages[len(l.pages)-1]
}

func (l *advLayout) newPage() { l.pages = append(l.pages, &advPage{}) }

func advNotesH(notes []advisoryFootnote) float64 {
	if len(notes) == 0 {
		return 0
	}
	h := 10.0
	for _, n := range notes {
		h += float64(advLines(fmt.Sprintf("%d %s %s", n.N, n.Text, n.Link), 128)) * advNoteLineH
	}
	return h
}

// add places a block of height h; notes are the footnotes it cites.
func (l *advLayout) add(block string, h float64, notes ...advisoryFootnote) {
	p := l.cur()
	if p.used > 0 && p.used+h+advNotesH(append(append([]advisoryFootnote{}, p.notes...), notes...)) > advBodyBudget {
		l.newPage()
		p = l.cur()
	}
	p.body.WriteString(block)
	p.used += h
	p.notes = append(p.notes, notes...)
}

// room reports whether h more points fit on the current page.
func (l *advLayout) room(h float64) bool {
	p := l.cur()
	return p.used == 0 || p.used+h+advNotesH(p.notes) <= advBodyBudget
}

// heading adds a numbered heading, kept with at least keep points of what
// follows, and records it for the table of contents.
func (l *advLayout) heading(level int, no, title string, keep float64) {
	size := map[int]float64{1: 34, 2: 26, 3: 22}[level]
	if !l.room(size + keep) {
		l.newPage()
	}
	tag := map[int]string{1: "h1", 2: "h2", 3: "h3"}[level]
	l.add(fmt.Sprintf(`<%s><span class="no">%s</span>%s</%s>`, tag, advEsc(no), advEsc(title), tag), size)
	l.toc = append(l.toc, advTOC{Level: level, No: no, Title: title, Page: len(l.pages)})
}

// section starts a top-level section on a new page.
func (l *advLayout) section(no, title string) {
	if l.cur().used > 0 {
		l.newPage()
	}
	l.heading(1, no, title, 0)
}

func (l *advLayout) para(text string, class string) {
	l.add(`<p class="`+class+`">`+advEsc(text)+`</p>`, advTextH(text, advBodyCPL)+4)
}

func (l *advLayout) bullets(items []string, class string) {
	for _, it := range items {
		l.add(`<p class="li `+class+`">`+advEsc(it)+`</p>`, advTextH(it, advBodyCPL-4)+2)
	}
}

// advCol is one table column: header text and width in points.
type advCol struct {
	Head string
	W    float64
}

// table lays rows out, splitting across pages and repeating the header.
// Cells are escaped here; a cell starting with "\x00" is trusted markup.
func (l *advLayout) table(cols []advCol, rows [][]string, class string) {
	head := advTableHead(cols)
	headH := advRowH(cols, advHeads(cols)) + 2
	var chunk strings.Builder
	chunkH := 0.0
	flush := func() {
		if chunkH > 0 {
			l.add(`<table class="`+class+`">`+head+chunk.String()+`</table>`, headH+chunkH+6)
		}
		chunk.Reset()
		chunkH = 0
	}
	for _, r := range rows {
		h := advRowH(cols, r)
		if !l.room(headH + chunkH + h + 6) {
			flush()
			if !l.room(headH + h + 6) {
				l.newPage()
			}
		}
		chunk.WriteString("<tr>")
		for i, c := range r {
			chunk.WriteString(`<td style="width:` + fmt.Sprintf("%.0f", cols[i].W) + `pt">` + advCell(c) + `</td>`)
		}
		chunk.WriteString("</tr>")
		chunkH += h
	}
	flush()
}

func advCell(c string) string {
	if strings.HasPrefix(c, "\x00") {
		return c[1:]
	}
	return advEsc(c)
}

func advHeads(cols []advCol) []string {
	out := make([]string, len(cols))
	for i, c := range cols {
		out[i] = c.Head
	}
	return out
}

func advTableHead(cols []advCol) string {
	var b strings.Builder
	b.WriteString("<tr>")
	for _, c := range cols {
		fmt.Fprintf(&b, `<th style="width:%.0fpt">%s</th>`, c.W, advEsc(c.Head))
	}
	b.WriteString("</tr>")
	return b.String()
}

// advRowH estimates a table row: 8pt sans, about 4.4pt per character.
func advRowH(cols []advCol, row []string) float64 {
	lines := 1
	for i, c := range row {
		if strings.HasPrefix(c, "\x00") {
			c = advStripTags(c[1:])
		}
		cpl := int((cols[i].W - 8) / 4.6)
		if cpl < 4 {
			cpl = 4
		}
		if n := advLines(c, cpl); n > lines {
			lines = n
		}
	}
	return float64(lines)*10.6 + 5
}

func advStripTags(s string) string {
	var b strings.Builder
	in := false
	for _, r := range s {
		switch {
		case r == '<':
			in = true
		case r == '>':
			in = false
		case !in:
			b.WriteRune(r)
		}
	}
	return html.UnescapeString(b.String())
}
