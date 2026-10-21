// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

// Real payroll registers (live regression PG-L01, PG-L03, PG-L04):
//
//   - the header is often below one or more title or period rows, so the
//     header row is the row with the most text cells among the first rows,
//     the user can pick another one on the upload or mapping step, and a
//     mapping template remembers it;
//   - sheet names may carry leading or trailing spaces;
//   - several allowance or deduction columns can add into one component
//     (a sum, named column by column in the trace).

import (
	"fmt"
	"net/http"
	"sort"
	"strconv"
	"strings"
)

const (
	mapHeaderScan       = 20 // rows searched for the header
	mapHeaderCandidates = 12 // rows offered on the screen
)

// summableTargets are the component targets several columns may add into.
var summableTargets = func() map[string]bool {
	out := map[string]bool{}
	for _, t := range mappingTargets() {
		if t.Summable {
			out[t.ID] = true
		}
	}
	return out
}()

// mapCellIsText: a non-empty cell that is not a number (titles and headers
// are text; data rows are mostly numbers and codes).
func mapCellIsText(c mapCell) bool {
	v := strings.TrimSpace(c.V)
	if v == "" || c.N {
		return false
	}
	_, err := strconv.ParseFloat(strings.ReplaceAll(v, ",", ""), 64)
	return err != nil
}

// mapHeaderScore counts a row's non-empty and text cells.
func mapHeaderScore(row []mapCell) (filled, text int) {
	for _, c := range row {
		if strings.TrimSpace(c.V) != "" {
			filled++
			if mapCellIsText(c) {
				text++
			}
		}
	}
	return filled, text
}

// mapDetectHeader picks the header among the first rows: the first row
// that is at least half as full as the fullest row and has two or more
// text cells. Title and period rows above a header fill only a cell or
// two and are skipped; data rows come after it. -1 = none.
func mapDetectHeader(rows [][]mapCell) int {
	maxFilled := 0
	for i := 0; i < len(rows) && i < mapHeaderScan; i++ {
		if f, _ := mapHeaderScore(rows[i]); f > maxFilled {
			maxFilled = f
		}
	}
	for i := 0; i < len(rows) && i < mapHeaderScan; i++ {
		filled, text := mapHeaderScore(rows[i])
		if filled >= 2 && text >= 2 && filled*2 >= maxFilled {
			return i
		}
	}
	return -1
}

// mapHeaderChoices are the first rows for the header picker.
func mapHeaderChoices(rows [][]mapCell, current int) []map[string]any {
	out := []map[string]any{}
	for i := 0; i < len(rows) && i < mapHeaderCandidates; i++ {
		filled, text := mapHeaderScore(rows[i])
		var preview []string
		for _, c := range rows[i] {
			if v := strings.TrimSpace(c.V); v != "" && len(preview) < 6 {
				preview = append(preview, truncate(v, 40))
			}
		}
		out = append(out, map[string]any{"row": i + 1, "filled": filled, "text_cells": text, "preview": preview, "current": i+1 == current})
	}
	return out
}

// mapStageRows turns the rows below header row hdr (0-based) into headers
// and non-empty data rows.
func mapStageRows(rows [][]mapCell, hdr int, sheet string, maxRows ...int) ([]string, [][]mapCell, *apiError) {
	limit := xlsxLimits().Rows
	if len(maxRows) > 0 {
		limit = maxRows[0] // the organisation's uploads.max_rows (workstream U, D-028)
	}
	if hdr < 0 || hdr >= len(rows) {
		return nil, nil, errf(http.StatusUnprocessableEntity, "no_header", "no header row was found in the first %d rows of sheet %q; choose the header row", mapHeaderScan, sheet)
	}
	var headers []string
	for _, c := range rows[hdr] {
		headers = append(headers, strings.TrimSpace(c.V))
	}
	for len(headers) > 0 && headers[len(headers)-1] == "" {
		headers = headers[:len(headers)-1]
	}
	if len(headers) < 2 {
		return nil, nil, errf(http.StatusUnprocessableEntity, "no_header", "row %d of sheet %q has fewer than two column names", hdr+1, sheet)
	}
	seen := map[string]int{}
	for i, h := range headers {
		if h == "" {
			headers[i] = "Column " + colName(i)
		}
		k := strings.ToLower(headers[i])
		seen[k]++
		if seen[k] > 1 {
			headers[i] = headers[i] + " (" + strconv.Itoa(seen[k]) + ")"
		}
	}
	var data [][]mapCell
	for _, row := range rows[hdr+1:] {
		empty := true
		var out []mapCell
		if len(row) >= len(headers) {
			out = row[:len(headers):len(headers)] // shares the raw row: no second copy of a large sheet (workstream U)
		} else {
			out = make([]mapCell, len(headers))
			copy(out, row)
		}
		for i := range out {
			if strings.TrimSpace(out[i].V) != "" {
				empty = false
				break
			}
		}
		if empty {
			continue
		}
		if len(data) >= limit { // workstream U: the uploads.max_rows setting (was a fixed 5,000)
			return nil, nil, errf(http.StatusUnprocessableEntity, "too_many_rows", "the sheet has more than %d data rows; split the file", limit)
		}
		data = append(data, out)
	}
	if len(data) == 0 {
		return nil, nil, errf(http.StatusUnprocessableEntity, "no_rows", "sheet %q has a header but no data rows", sheet)
	}
	return headers, data, nil
}

// mapFindSheet matches a sheet name ignoring case and surrounding spaces.
func mapFindSheet(order []string, want string) string {
	want = strings.TrimSpace(want)
	for _, n := range order {
		if strings.EqualFold(strings.TrimSpace(n), want) {
			return n
		}
	}
	return ""
}

// mapSumCells adds the money values of several columns. Blank cells are
// skipped; all blank is blank (never zero); a value that is not money is
// an error naming its column.
func mapSumCells(row []mapCell, cols []int) (xcell, string) {
	var total int64
	any := false
	for _, i := range cols {
		if i >= len(row) {
			continue
		}
		c := row[i]
		if c.F || c.E {
			return xcell{V: c.V, Formula: c.F, Error: c.E}, ""
		}
		v := strings.TrimSpace(c.V)
		if v == "" {
			continue
		}
		if c.N {
			d, ok := numericToDecimal(v)
			if !ok {
				return xcell{}, fmt.Sprintf("column %d is not a number", i+1)
			}
			v = d
		}
		p, err := parseMoney(v)
		if err != nil {
			return xcell{}, fmt.Sprintf("%q cannot be added: money must be an exact decimal", v)
		}
		total += p
		any = true
	}
	if !any {
		return xcell{}, ""
	}
	return xcell{V: fmtMoney(total)}, ""
}

// POST /mapping/uploads/{id}/header {header_row} restages a file with
// another header row (1-based). The saved draft is cleared: its columns
// were the old header's.
func (s *Server) handleMappingHeaderRow(w http.ResponseWriter, r *http.Request, p params, a *authCtx) *apiError {
	var req struct {
		HeaderRow int `json:"header_row"`
	}
	if e := decodeJSON(r, &req); e != nil {
		return e
	}
	ms, e := s.mappingSessionFor(a, p["id"])
	if e != nil {
		return e
	}
	if ms.DatasetID != "" || len(ms.Raw) == 0 {
		return errf(http.StatusConflict, "already_converted", "this file was converted; upload it again to choose another header row")
	}
	if req.HeaderRow < 1 || req.HeaderRow > mapHeaderScan || req.HeaderRow > len(ms.Raw) {
		return errf(http.StatusBadRequest, "invalid_header_row", "header_row must be between 1 and %d", min(mapHeaderScan, len(ms.Raw)))
	}
	headers, data, e := mapStageRows(ms.Raw, req.HeaderRow-1, ms.Sheet, s.uploadLimits(a.Org.ID).Rows)
	if e != nil {
		return e
	}
	ms.Headers, ms.Cells, ms.HeaderRow, ms.HeaderChosen, ms.Draft = headers, data, req.HeaderRow, true, nil
	if err := s.repo.PutMappingSession(ms); err != nil {
		return repoErr(err)
	}
	v, e := s.mappingView(a, ms, ms.TemplateID)
	if e != nil {
		return e
	}
	writeJSON(w, http.StatusOK, v)
	return nil
}

// mapHeaderFor is the header row (0-based) of an upload: the one asked for,
// else the one the chosen mapping template remembers, else detected. It
// reports whether the row was chosen rather than detected.
func (s *Server) mapHeaderFor(a *authCtx, asked, templateID string, rows [][]mapCell) (int, bool, *apiError) {
	if asked = strings.TrimSpace(asked); asked != "" {
		n, err := strconv.Atoi(asked)
		if err != nil || n < 1 || n > mapHeaderScan {
			return 0, false, errf(http.StatusBadRequest, "invalid_header_row", "header_row must be a row number between 1 and %d", mapHeaderScan)
		}
		return n - 1, true, nil
	}
	if templateID != "" {
		if t, err := s.scopedTemplate(a, templateID); err == nil && len(t.Versions) > 0 {
			v := t.Versions[len(t.Versions)-1]
			if h := mapTemplateHeader(rows, v.HeaderRow, v.Mappings); h >= 0 {
				return h, true, nil
			}
		}
	}
	return mapDetectHeader(rows), false, nil
}

// mapTemplateHeader is the header row (0-based) a template gives a file: the
// row it remembers when that row still carries the template's columns, else
// the row among the first ones that carries most of them (a month whose title
// block grew or shrank by a row), else -1 (detect). Live regression: a
// template saved on a month with the header in row 1 was applied to a month
// with two title rows, and no column matched.
func mapTemplateHeader(rows [][]mapCell, remembered int, mappings map[string]string) int {
	hits := func(i int) int {
		n := 0
		for _, c := range rows[i] {
			if _, ok := mappings[mapLabel(c.V)]; ok && strings.TrimSpace(c.V) != "" {
				n++
			}
		}
		return n
	}
	best, bestHits := -1, 0
	for i := 0; i < len(rows) && i < mapHeaderScan; i++ {
		if h := hits(i); h > bestHits {
			best, bestHits = i, h
		}
	}
	if remembered > 0 && remembered <= len(rows) {
		if h := hits(remembered - 1); h > 0 && h*2 >= bestHits {
			return remembered - 1
		}
	}
	if bestHits >= 2 {
		return best
	}
	if remembered > 0 && remembered <= len(rows) && len(mappings) == 0 {
		return remembered - 1
	}
	return -1
}

// mapSumTrace lists each field added from several columns, per file.
func mapSumTrace(files []mapFile) []map[string]any {
	out := []map[string]any{}
	for _, f := range files {
		for _, t := range sortedKeys(f.sumOf) {
			if len(f.sumOf[t]) == 0 || contains(f.derived, t) {
				continue
			}
			idx := append([]int{f.colOf[t]}, f.sumOf[t]...)
			sort.Ints(idx) // in the sheet's column order
			cols := make([]string, 0, len(idx))
			for _, i := range idx {
				cols = append(cols, f.ms.Headers[i])
			}
			out = append(out, map[string]any{"file": f.ms.Filename, "sheet": f.ms.Sheet, "field": t, "columns": cols, "trace": t + " = " + strings.Join(cols, " + ")})
		}
	}
	return out
}

// mapSumNote is the provenance suffix naming each sum.
func mapSumNote(sums []map[string]any) string {
	var parts []string
	for _, x := range sums {
		parts = append(parts, x["trace"].(string))
	}
	if len(parts) == 0 {
		return ""
	}
	return "; sums: " + strings.Join(parts, "; ")
}

// mappedFieldKey is the canonical field a mapping target binds, in the form
// workstream F's grouped findings read (Dataset.MappedFields): emp.<field>,
// month.<field>, earn.<key>, deduct.<key> or attendance; "" for none.
func mappedFieldKey(target string) string {
	t, ok := targetIndex[target]
	if !ok {
		return ""
	}
	col := t.sheetCol()
	switch t.Sheet {
	case "Employees":
		return "emp." + col
	case "Attendance":
		return "attendance"
	case "Monthly":
		if k, ok := strings.CutPrefix(col, "earn_"); ok {
			return "earn." + k
		}
		if k, ok := strings.CutPrefix(col, "deduct_"); ok {
			return "deduct." + k
		}
		return "month." + col
	}
	return ""
}

// mappedFields turns bound targets into Dataset.MappedFields; "earnings"
// is set when any earning component is bound.
func mappedFields(targets []string) []string {
	seen := map[string]bool{}
	for _, t := range targets {
		k := mappedFieldKey(t)
		if k == "" {
			continue
		}
		seen[k] = true
		if strings.HasPrefix(k, "earn.") {
			seen["earnings"] = true
		}
		if keyTargets[t] { // keys are on both sheets
			seen["emp."+t], seen["month."+t] = true, true
		}
	}
	return sortedKeys(seen)
}

// filesMappedFields are the fields bound by columns or defaults of files.
func filesMappedFields(files []mapFile) []string {
	var ts []string
	for _, f := range files {
		for t := range f.colOf {
			ts = append(ts, t)
		}
		for t := range f.defaults {
			ts = append(ts, t)
		}
	}
	return mappedFields(ts)
}

// templateMappedFields: an upload in the Records input template binds every
// template column.
var templateMappedFields = func() []string {
	var ts []string
	for _, t := range mappingTargets() {
		ts = append(ts, t.ID)
	}
	return mappedFields(ts)
}()
