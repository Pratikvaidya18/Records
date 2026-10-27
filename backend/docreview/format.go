// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package docreview

// Steps 2 and 3 for tabular documents: headings against the prescribed
// format, then the cells of the required columns.

import (
	"fmt"
	"strconv"
	"strings"
	"unicode"
)

// Norm normalises a heading for comparison: lower case, punctuation to
// spaces, single spaces, "no." and "number" folded.
func Norm(s string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(s) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(r)
		} else {
			b.WriteByte(' ')
		}
	}
	f := strings.Fields(b.String())
	for i, w := range f {
		switch w {
		case "number", "num", "nos":
			f[i] = "no"
		case "employees", "workers", "worker", "workmen", "workman", "employee":
			f[i] = "employee"
		}
	}
	return strings.Join(f, " ")
}

var stopWords = map[string]bool{"of": true, "the": true, "in": true, "for": true, "and": true, "a": true, "to": true, "if": true, "any": true, "by": true, "with": true, "on": true}

func tokens(s string) map[string]bool {
	out := map[string]bool{}
	for _, w := range strings.Fields(Norm(s)) {
		if !stopWords[w] {
			out[w] = true
		}
	}
	return out
}

// Similarity is the Jaccard similarity of the headings' significant words.
func Similarity(a, b string) float64 {
	ta, tb := tokens(a), tokens(b)
	if len(ta) == 0 || len(tb) == 0 {
		return 0
	}
	inter := 0
	for w := range ta {
		if tb[w] {
			inter++
		}
	}
	return float64(inter) / float64(len(ta)+len(tb)-inter)
}

// headingMatches says whether heading h satisfies column c.
func headingMatches(h string, c Column, resolve Resolver) (bool, string) {
	if Norm(h) == Norm(c.Label) && Norm(h) != "" {
		return true, "same heading"
	}
	if Similarity(h, c.Label) >= 0.75 {
		return true, "same words"
	}
	if c.Binding != "" && resolve != nil {
		if b := resolve(h); b != "" && b == c.Binding {
			return true, "same field (" + b + ")"
		}
	}
	return false, ""
}

// isDayHeading matches the daily columns of a muster roll: "1" to "31",
// optionally followed by In or Out ("1 In", "1 Out").
func isDayHeading(h string) bool {
	f := strings.Fields(Norm(h))
	if len(f) == 0 || len(f) > 2 || (len(f) == 2 && f[1] != "in" && f[1] != "out") {
		return false
	}
	n, err := strconv.Atoi(f[0])
	return err == nil && n >= 1 && n <= 31
}

// matchedTable is a conforming table with its columns bound.
type matchedTable struct {
	t       *Table
	col     map[int]Column // header index → format column
	binding map[int]string // header index → field binding (from the format or the resolver)
	days    []int          // header indexes of daily columns
}

// checkTableFormat is step 2 for one tabular document.
func checkTableFormat(it Item, d Document, resolve Resolver, dr *DocResult) *matchedTable {
	if d.Table == nil || len(d.Table.Headers) == 0 {
		why := d.ReadError
		if why == "" {
			why = "no table could be read from the " + strings.ToUpper(d.FileKind) + " file"
		}
		dr.FormatReasons = append(dr.FormatReasons, why+"; upload it as XLSX or CSV in the prescribed format")
		return nil
	}
	t := d.Table
	mt := &matchedTable{t: t, col: map[int]Column{}, binding: map[int]string{}}
	dr.Bindings = map[string]string{}
	for i, h := range t.Headers {
		if isDayHeading(h) {
			mt.days = append(mt.days, i)
			continue
		}
		if resolve != nil {
			if b := resolve(h); b != "" {
				mt.binding[i] = b
			}
		}
	}
	f := it.Format
	if f == nil {
		dr.FormatReasons = append(dr.FormatReasons, "no prescribed format is linked to this checklist item, so the format could not be checked; a reviewer must look at it")
		return nil
	}
	used := map[int]bool{}
	for _, c := range f.Columns {
		if c.Repeat == "days" {
			continue
		}
		found := -1
		for i, h := range t.Headers {
			if used[i] || isDayHeading(h) {
				continue
			}
			if ok, _ := headingMatches(h, c, resolve); ok {
				found = i
				break
			}
		}
		if found >= 0 {
			used[found] = true
			mt.col[found] = c
			if c.Binding != "" {
				mt.binding[found] = c.Binding
			}
			dr.Bindings[t.Headers[found]] = firstNonEmpty(c.Binding, c.Label)
			continue
		}
		if c.Required {
			dr.MissingColumns = append(dr.MissingColumns, c.Label)
		}
	}
	needDays := false
	for _, c := range f.Columns {
		if c.Repeat == "days" && c.Required {
			needDays = true
		}
	}
	if needDays && len(mt.days) < 28 {
		dr.MissingColumns = append(dr.MissingColumns, "Daily attendance columns 1 to 31")
	}
	if len(dr.MissingColumns) > 0 {
		dr.FormatReasons = append(dr.FormatReasons, fmt.Sprintf("%d required column(s) of %s not found: %s", len(dr.MissingColumns), formatName(f), strings.Join(first(dr.MissingColumns, 8), ", ")))
	}
	if it.RequireFormCode && f.FormCode != "" {
		ok := containsFormCode(append(append([]string{t.Sheet, d.FileName}, t.Title...), t.Headers...), f.FormCode)
		dr.FormCodeFound = &ok
		if !ok {
			dr.FormatReasons = append(dr.FormatReasons, "the form number “"+f.FormCode+"” is not printed in the document's heading")
		}
	}
	dr.FormatOK = len(dr.FormatReasons) == 0
	return mt
}

func formatName(f *Format) string {
	switch {
	case f.FormCode != "" && f.Title != "":
		return f.FormCode + " (" + f.Title + ")"
	case f.FormCode != "":
		return f.FormCode
	case f.Title != "":
		return f.Title
	}
	return "the prescribed format"
}

// FormatName is the display name of a prescribed format.
func FormatName(f *Format) string {
	if f == nil {
		return ""
	}
	return formatName(f)
}

// containsFormCode looks for the form number as whole words ("Form XVII"
// does not match "Form XVIII").
func containsFormCode(texts []string, code string) bool {
	want := " " + Norm(code) + " "
	if strings.TrimSpace(want) == "" {
		return true
	}
	for _, s := range texts {
		if strings.Contains(" "+Norm(s)+" ", want) {
			return true
		}
	}
	return false
}

func firstNonEmpty(xs ...string) string {
	for _, x := range xs {
		if x != "" {
			return x
		}
	}
	return ""
}

// employee identity fields, in order of preference
var idBindings = []string{"emp.code", "emp.uan", "emp.esi_no", "emp.name"}

func (mt *matchedTable) idOf(row []string) string {
	for _, b := range idBindings {
		for i, bb := range mt.binding {
			if bb == b && i < len(row) && strings.TrimSpace(row[i]) != "" {
				return strings.TrimSpace(row[i])
			}
		}
	}
	return ""
}

func cell(row []string, i int) string {
	if i < len(row) {
		return strings.TrimSpace(row[i])
	}
	return ""
}

// checkTableContent is step 3 for one conforming tabular document.
func checkTableContent(it Item, mt *matchedTable, roster []Employee, dr *DocResult) {
	dr.ContentChecked = true
	t := mt.t
	dr.Rows = len(t.Rows)
	if len(t.Rows) == 0 {
		dr.ContentGaps = append(dr.ContentGaps, ContentGap{Kind: "no_rows", Message: "the document has the prescribed headings but no data rows"})
		return
	}
	ids := map[string]bool{}
	for _, r := range t.Rows {
		if id := mt.idOf(r); id != "" {
			ids[strings.ToLower(id)] = true
		}
	}
	dr.Employees = len(ids)
	incomplete := map[int]bool{}
	for _, i := range sortedInts(mt.col) {
		c := mt.col[i]
		if !c.ValueRequired {
			continue
		}
		var rows []int
		var who []string
		for n, r := range t.Rows {
			if cell(r, i) == "" {
				rows = append(rows, n+1)
				incomplete[n] = true
				if id := mt.idOf(r); id != "" {
					who = append(who, id)
				}
			}
		}
		if len(rows) > 0 {
			dr.ContentGaps = append(dr.ContentGaps, ContentGap{Kind: "empty_column", Column: c.Label, Count: len(rows), Rows: firstInts(rows, 20), Employees: first(who, 20),
				Message: fmt.Sprintf("“%s” is blank in %d of %d row(s)", c.Label, len(rows), len(t.Rows))})
		}
	}
	if len(mt.days) > 0 {
		var rows []int
		for n, r := range t.Rows {
			blank := 0
			for _, i := range mt.days {
				if cell(r, i) == "" {
					blank++
				}
			}
			if blank == len(mt.days) {
				rows = append(rows, n+1)
				incomplete[n] = true
			}
		}
		if len(rows) > 0 {
			dr.ContentGaps = append(dr.ContentGaps, ContentGap{Kind: "empty_column", Column: "Daily attendance", Count: len(rows), Rows: firstInts(rows, 20),
				Message: fmt.Sprintf("no daily attendance is marked in %d row(s)", len(rows))})
		}
	}
	if n := len(incomplete); n > 0 {
		dr.ContentGaps = append(dr.ContentGaps, ContentGap{Kind: "incomplete_rows", Count: n, Message: fmt.Sprintf("%d of %d row(s) are incomplete", n, len(t.Rows))})
	}
	// employees of the reference roster missing from a per-employee document
	if len(roster) > 0 && (it.Role() == RoleWage || it.Role() == RoleAttendance || it.Role() == RoleMaster) {
		var miss []string
		for _, e := range roster {
			if !ids[strings.ToLower(e.Code)] && !(e.UAN != "" && ids[strings.ToLower(e.UAN)]) && !(e.Name != "" && ids[strings.ToLower(e.Name)]) {
				miss = append(miss, e.Code+" "+e.Name)
			}
		}
		if len(miss) > 0 {
			dr.ContentGaps = append(dr.ContentGaps, ContentGap{Kind: "missing_employees", Count: len(miss), Employees: first(miss, 20),
				Message: fmt.Sprintf("%d employee(s) of the roster are not in this document", len(miss))})
		}
	}
	if t.LowConfidence > 0 {
		dr.ContentGaps = append(dr.ContentGaps, ContentGap{Kind: "low_confidence", Count: t.LowConfidence,
			Message: fmt.Sprintf("%d value(s) were read from a scan with low confidence and must be confirmed", t.LowConfidence)})
	}
	dr.ContentComplete = len(dr.ContentGaps) == 0
}

func sortedInts[V any](m map[int]V) []int {
	out := make([]int, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	for i := 1; i < len(out); i++ {
		for j := i; j > 0 && out[j] < out[j-1]; j-- {
			out[j], out[j-1] = out[j-1], out[j]
		}
	}
	return out
}

func firstInts(xs []int, n int) []int {
	if len(xs) > n {
		return xs[:n]
	}
	return xs
}
