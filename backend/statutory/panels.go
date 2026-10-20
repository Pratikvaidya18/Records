// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package statutory

// Wide registers (for example 60-column factory muster rolls with 31 day
// columns) can need more width than an A3 landscape page offers. Rather than
// shrinking or truncating values, the register is printed in parts: each part
// repeats the identifying columns (serial number, employee code and name) and
// carries the next run of columns, on A3 landscape, with a printed line saying
// which columns it holds. Rows and page breaks are the same in every part, so
// a row can be followed across parts by its serial number.

import (
	"bytes"
	"errors"
	"fmt"
	"strings"

	"interim-registers/workforce"
)

// maxPanels bounds the split; a register needing more parts is reported as
// too wide instead.
const maxPanels = 4

type panel struct {
	m    *docModel
	lp   *layoutPlan
	cols []int // column indexes of the full model
}

// identityColumns are the leading columns repeated in every part.
func identityColumns(m *docModel) []int {
	var out []int
	for j, c := range m.Columns {
		if isDayCol(c) || len(out) == 3 {
			break
		}
		if c.Binding == "calc.serial" || strings.HasPrefix(c.Binding, "emp.") {
			out = append(out, j)
		}
	}
	if len(out) == 0 {
		out = []int{0}
	}
	return out
}

// panelUnits groups the remaining columns: a run of day columns stays together
// when it can, every other column is its own unit.
func panelUnits(m *docModel, skip map[int]bool) [][]int {
	var units [][]int
	for j := 0; j < len(m.Columns); j++ {
		if skip[j] {
			continue
		}
		if isDayCol(m.Columns[j]) {
			run := []int{}
			for ; j < len(m.Columns) && isDayCol(m.Columns[j]); j++ {
				if !skip[j] {
					run = append(run, j)
				}
			}
			j--
			units = append(units, run)
			continue
		}
		units = append(units, []int{j})
	}
	return units
}

// subModel is m restricted to the columns idx, on A3 landscape.
func subModel(m *docModel, idx []int, titleLine string) *docModel {
	s := *m
	s.Columns = make([]workforce.Column, 0, len(idx))
	s.Money = make([]bool, 0, len(idx))
	for _, j := range idx {
		s.Columns = append(s.Columns, m.Columns[j])
		if j < len(m.Money) {
			s.Money = append(s.Money, m.Money[j])
		} else {
			s.Money = append(s.Money, false)
		}
	}
	s.Entry.Columns = s.Columns
	s.Rows = make([][]string, len(m.Rows))
	for i, r := range m.Rows {
		row := make([]string, len(idx))
		for k, j := range idx {
			if j < len(r) {
				row[k] = r[j]
			}
		}
		s.Rows[i] = row
	}
	if m.Totals != nil {
		s.Totals = make([]string, len(idx))
		for k, j := range idx {
			if j < len(m.Totals) {
				s.Totals[k] = m.Totals[j]
			}
		}
	}
	if titleLine != "" {
		s.Entry.TitleLines = append(append([]string(nil), m.Entry.TitleLines...), titleLine)
	}
	s.Setup.MinSize = "A3" // every part on the same (widest) page
	s.Profile.PageSize = ""
	return &s
}

func colRange(m *docModel, idx []int) string {
	num := func(j int) string {
		if n := strings.TrimSpace(m.Columns[j].Number); n != "" {
			return strings.Trim(n, "()")
		}
		return fmt.Sprint(j + 1)
	}
	return num(idx[0]) + " to " + num(idx[len(idx)-1])
}

// planPanels splits a too-wide register into parts that each fit A3 landscape.
func planPanels(m *docModel, ms measurer, status string) ([]panel, error) {
	ident := identityColumns(m)
	skip := map[int]bool{}
	for _, j := range ident {
		skip[j] = true
	}
	fits := func(idx []int) bool {
		_, err := planLayout(subModel(m, idx, "Part 9 of 9"), ms, status)
		return err == nil
	}
	var groups [][]int
	cur := append([]int(nil), ident...)
	units := panelUnits(m, skip)
	for len(units) > 0 {
		u := units[0]
		units = units[1:]
		if fits(append(append([]int(nil), cur...), u...)) {
			cur = append(cur, u...)
			continue
		}
		if len(u) > 1 && len(cur) == len(ident) {
			// a day run wider than a page on its own: split it column by column
			expanded := make([][]int, 0, len(u)+len(units))
			for _, j := range u {
				expanded = append(expanded, []int{j})
			}
			units = append(expanded, units...)
			continue
		}
		if len(cur) == len(ident) {
			return nil, errors.New("one column does not fit next to the identifying columns")
		}
		groups = append(groups, cur)
		cur = append(append([]int(nil), ident...), u...)
		if !fits(cur) && len(u) > 1 {
			cur = append([]int(nil), ident...)
			expanded := make([][]int, 0, len(u)+len(units))
			for _, j := range u {
				expanded = append(expanded, []int{j})
			}
			units = append(expanded, units...)
		}
	}
	if len(cur) > len(ident) {
		groups = append(groups, cur)
	}
	if len(groups) < 2 || len(groups) > maxPanels {
		return nil, fmt.Errorf("the register would need %d parts", len(groups))
	}
	out := make([]panel, 0, len(groups))
	for i, idx := range groups {
		line := fmt.Sprintf("Part %d of %d: columns %s (the register is too wide for one page; every part repeats the serial number and the employee)", i+1, len(groups), colRange(m, idx[len(ident):]))
		sm := subModel(m, idx, line)
		lp, err := planLayout(sm, ms, status)
		if err != nil {
			return nil, err
		}
		out = append(out, panel{m: sm, lp: lp, cols: idx})
	}
	return out, nil
}

// joinPanelHTML appends the pages of the later parts to the first document.
func joinPanelHTML(docs [][]byte) []byte {
	const open, end = "</style></head><body>\n", "</body></html>\n"
	first := docs[0]
	cut := bytes.LastIndex(first, []byte(end))
	var b bytes.Buffer
	b.Write(first[:cut])
	for _, d := range docs[1:] {
		s := bytes.Index(d, []byte(open))
		e := bytes.LastIndex(d, []byte(end))
		if s >= 0 && e > s {
			b.Write(d[s+len(open) : e])
		}
	}
	b.WriteString(end)
	return b.Bytes()
}
