// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

// Workstream U: upload size limits as settings, and a streaming worksheet
// reader fast enough for real salary registers (181 to 247 columns, more than
// 5,000 rows; the limits allow 512 columns and 100,000 rows by default).
//
// The limits are settings in K's registry (uploads.max_columns,
// uploads.max_rows, uploads.max_cells, uploads.max_bytes; all sensitive, so a
// change waits for a second approver). The router refreshes them before every
// tabular upload (intakeServe); readXLSX and the CSV reader read the current
// values. The cell cap bounds memory: about 40 bytes per materialised cell.
//
// The worksheet part is decompressed as a stream and scanned byte by byte
// (no encoding/xml per cell), so it is never held in memory whole, and the
// decompressed bytes are bounded by xlsxSheetBytes(cells cap).

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
	"unicode/utf8"
)

const (
	xlsxDefaultRows  = 100_000
	xlsxDefaultCols  = 512
	xlsxDefaultCells = 26_000_000 // a 250-column, 100,000-row register with headroom
)

type xlsxLimitSet struct {
	Rows, Cols, Cells int
}

// xlsxLimits are the default caps: the reader's limits for files that are
// not an organisation's upload (catalogue, governance templates, tests).
func xlsxLimits() xlsxLimitSet {
	return xlsxLimitSet{Rows: xlsxDefaultRows, Cols: xlsxDefaultCols, Cells: xlsxDefaultCells}
}

// xlsxLimitOr returns the first limit set given, or the defaults; readers
// take it as an optional trailing argument.
func xlsxLimitOr(lim []xlsxLimitSet) xlsxLimitSet {
	if len(lim) > 0 && lim[0].Rows > 0 && lim[0].Cols > 0 && lim[0].Cells > 0 {
		return lim[0]
	}
	return xlsxLimits()
}

// xlsxSheetBytes bounds a worksheet's decompressed XML: generous per cell,
// so only padding, comments or a compression bomb reach it.
func xlsxSheetBytes(cells int) int64 { return int64(cells)*160 + 64<<20 }

// uploadLimits resolves an organisation's column, row and cell caps in the
// settings order (organisation, environment, platform, default; D-028: only
// the platform sets an organisation's value). Every reader of an
// organisation's upload is given this.
func (s *Server) uploadLimits(orgID string) xlsxLimitSet {
	return xlsxLimitSet{Rows: s.settingInt(orgID, "uploads.max_rows"), Cols: s.settingInt(orgID, "uploads.max_columns"), Cells: s.settingInt(orgID, "uploads.max_cells")}
}

func init() {
	n := len(settingDefs)
	settingDefs = append(settingDefs,
		settingDef{Key: "uploads.max_columns", Area: "Uploads", Label: "Columns per uploaded sheet",
			Description: "Widest sheet accepted by every upload (salary registers run to 250 columns). A wider sheet is refused before it is read.",
			Kind:        settingKindEditable, Class: "business", Type: "int", Unit: "columns", Min: 64, Max: 4096,
			Default: func() any { return xlsxDefaultCols }, Cap: settingsEditCap, Scopes: settingsAllScopes, Sensitive: true, Public: true, Decision: "D-028",
			ReadBy: "platform/xlsx_stream.go uploadLimits (every XLSX and CSV upload, per organisation)"},
		settingDef{Key: "uploads.max_rows", Area: "Uploads", Label: "Rows per uploaded sheet",
			Description: "Longest sheet accepted by every upload. Bulk imports keep their own lower row caps per kind.",
			Kind:        settingKindEditable, Class: "business", Type: "int", Unit: "rows", Min: 1000, Max: 1_000_000,
			Default: func() any { return xlsxDefaultRows }, Cap: settingsEditCap, Scopes: settingsAllScopes, Sensitive: true, Public: true, Decision: "D-028",
			ReadBy: "platform/xlsx_stream.go uploadLimits (every XLSX and CSV upload, per organisation)"},
		settingDef{Key: "uploads.max_cells", Area: "Uploads", Label: "Cells per uploaded workbook",
			Description: "Cells read across a whole workbook; bounds the memory one upload can use (about 40 bytes per cell).",
			Kind:        settingKindEditable, Class: "business", Type: "int", Unit: "cells", Min: 1_000_000, Max: 100_000_000,
			Default: func() any { return xlsxDefaultCells }, Cap: settingsEditCap, Scopes: settingsAllScopes, Sensitive: true, Public: true, Decision: "D-028",
			ReadBy: "platform/xlsx_stream.go uploadLimits (per organisation)"},
	)
	for i := n; i < len(settingDefs); i++ {
		settingByKey[settingDefs[i].Key] = &settingDefs[i]
	}
}

// uploadLimitImpact is the settings preview of an upload cap: the current and
// proposed value and what the proposed limits allow.
func (s *Server) uploadLimitImpact(d *settingDef, orgID string, val json.RawMessage) map[string]any {
	var n int64
	_ = json.Unmarshal(val, &n)
	var cur int64
	_ = json.Unmarshal(s.settingResolve(d, orgID).Value, &cur)
	lim := s.uploadLimits(orgID)
	bytes := s.kUploadMax(orgID)
	switch d.Key {
	case "uploads.max_rows":
		lim.Rows = int(n)
	case "uploads.max_columns":
		lim.Cols = int(n)
	case "uploads.max_cells":
		lim.Cells = int(n)
	case "uploads.max_bytes":
		bytes = n
	}
	fullRows := lim.Cells / max(lim.Cols, 1)
	reg250 := min(lim.Rows, lim.Cells/250)
	allows := []string{
		fmt.Sprintf("A sheet of up to %d columns and %d data rows; a file of up to %d MB.", lim.Cols, lim.Rows, bytes>>20),
		fmt.Sprintf("At full width (%d columns) the cell cap allows %d rows in the workbook.", lim.Cols, min(lim.Rows, fullRows)),
		fmt.Sprintf("A 250-column salary register: up to %d employees per month (as .xlsx about %d MB per 100,000 rows, so the file-size cap may bind first).", reg250, 130),
		fmt.Sprintf("Memory for one upload at the cell cap: about %d MB.", int64(lim.Cells)*40>>20),
	}
	if lim.Cols < 250 {
		allows = append(allows, "Warning: real salary registers have 181 to 247 columns; fewer than 250 columns will refuse some of them.")
	}
	return map[string]any{"current": settingFmt(*d, cur), "proposed": settingFmt(*d, n), "allows": allows,
		"note": "Applies to the next upload on every upload screen (data, mapping, onboarding, bulk imports). Uploads already saved are not affected."}
}

// ---------- streaming worksheet reader ----------

type xlsxScan struct {
	r     *bufio.Reader
	read  int64
	limit int64
	buf   []byte
}

var errXLSXTooBig = errors.New("worksheet is too large when decompressed")

func (p *xlsxScan) count(n int) error {
	p.read += int64(n)
	if p.read > p.limit {
		return errXLSXTooBig
	}
	return nil
}

// until reads up to and excluding delim, returning the bytes read (valid
// until the next call).
func (p *xlsxScan) until(delim byte) ([]byte, error) {
	p.buf = p.buf[:0]
	for {
		chunk, err := p.r.ReadSlice(delim)
		if cerr := p.count(len(chunk)); cerr != nil {
			return nil, cerr
		}
		p.buf = append(p.buf, chunk...)
		if err == nil {
			return p.buf[:len(p.buf)-1], nil
		}
		if err != bufio.ErrBufferFull {
			return p.buf, err
		}
	}
}

// next returns the text before the next tag and the tag's inside
// (`c r="A1" t="s"`, `/c`, `v`, `row r="1"/`).
func (p *xlsxScan) next(keep bool) (text, tag []byte, err error) {
	t, err := p.until('<')
	if err != nil {
		return nil, nil, err
	}
	if keep {
		text = append([]byte(nil), t...)
	}
	tg, err := p.until('>')
	if err != nil {
		return nil, nil, io.ErrUnexpectedEOF
	}
	if bytes.HasPrefix(tg, []byte("!--")) && !bytes.HasSuffix(tg, []byte("--")) {
		for { // a comment may contain '>'
			more, err := p.until('>')
			if err != nil {
				return nil, nil, io.ErrUnexpectedEOF
			}
			if bytes.HasSuffix(more, []byte("--")) {
				break
			}
		}
		return text, []byte("!--"), nil
	}
	return text, tg, nil
}

func xlsxTagName(tag []byte) string {
	end := len(tag)
	for i, b := range tag {
		if b == ' ' || b == '\t' || b == '\n' || b == '\r' || b == '/' && i > 0 {
			end = i
			break
		}
	}
	name := string(tag[:end])
	if i := strings.IndexByte(name, ':'); i >= 0 && !strings.HasPrefix(name, "/") {
		name = name[i+1:]
	} else if strings.HasPrefix(name, "/") {
		if i := strings.IndexByte(name, ':'); i >= 0 {
			name = "/" + name[i+1:]
		}
	}
	return name
}

func xlsxSelfClosing(tag []byte) bool { return len(tag) > 0 && tag[len(tag)-1] == '/' }

// xlsxAttr reads one attribute value (unescaped) from a tag.
func xlsxAttr(tag []byte, name string) string {
	s := string(tag)
	for i := 0; ; {
		j := strings.Index(s[i:], name+"=")
		if j < 0 {
			return ""
		}
		j += i
		if j > 0 && s[j-1] != ' ' && s[j-1] != '\t' && s[j-1] != '\n' && s[j-1] != '\r' {
			i = j + len(name)
			continue
		}
		k := j + len(name) + 1
		if k >= len(s) {
			return ""
		}
		q := s[k]
		if q != '"' && q != '\'' {
			return ""
		}
		end := strings.IndexByte(s[k+1:], q)
		if end < 0 {
			return ""
		}
		return xlsxUnescape(s[k+1 : k+1+end])
	}
}

var xlsxEntities = strings.NewReplacer("&lt;", "<", "&gt;", ">", "&quot;", `"`, "&apos;", "'", "&amp;", "&")

func xlsxUnescape(s string) string {
	if !strings.Contains(s, "&") {
		return s
	}
	if strings.Contains(s, "&#") {
		var b strings.Builder
		for i := 0; i < len(s); i++ {
			if s[i] == '&' && i+2 < len(s) && s[i+1] == '#' {
				if end := strings.IndexByte(s[i:], ';'); end > 0 {
					num := s[i+2 : i+end]
					base := 10
					if strings.HasPrefix(num, "x") || strings.HasPrefix(num, "X") {
						num, base = num[1:], 16
					}
					if n, err := strconv.ParseInt(num, base, 32); err == nil && n > 0 && n <= utf8.MaxRune {
						b.WriteRune(rune(n))
						i += end
						continue
					}
				}
			}
			b.WriteByte(s[i])
		}
		s = b.String()
	}
	return xlsxEntities.Replace(s)
}

// parseSheetStream reads one worksheet part into rows. cells is the
// workbook-wide count of materialised cells.
func parseSheetStream(rd io.Reader, shared []string, cells *int, lim xlsxLimitSet) ([][]xcell, error) {
	var rows [][]xcell
	err := scanSheet(rd, shared, cells, lim, false, func(idx int, row []xcell) error {
		for len(rows) < idx {
			rows = append(rows, nil)
		}
		rows = append(rows, row)
		return nil
	})
	return rows, err
}

// xlsxPending is a cell whose text sits in the row's byte arena until the
// row ends; one string per row then backs every value (one allocation per
// row instead of one per cell).
type xlsxPending struct{ col, start, end int }

// scanSheet streams a worksheet and calls emit once per row, in order, with
// the row index (0 = spreadsheet row 1). With reuse, the row slice is
// overwritten by the next row, so emit must not keep it.
func scanSheet(rd io.Reader, shared []string, cells *int, lim xlsxLimitSet, reuse bool, emit func(idx int, row []xcell) error) error {
	p := &xlsxScan{r: bufio.NewReaderSize(rd, 1<<20), limit: xlsxSheetBytes(lim.Cells)}
	rowIdx, width := -1, 0
	var (
		row                    []xcell
		arena                  []byte
		pend                   []xlsxPending
		open                   bool
		inCell, inV, inT, inIS bool
		ref, typ               string
		cellStart              int
		formula, hasV          bool
	)
	flush := func() error {
		if !open {
			return nil
		}
		open = false
		str := string(arena)
		for _, q := range pend {
			x := &row[q.col]
			v := str[q.start:q.end]
			if x.Numeric {
				v = strings.TrimSpace(v)
				x.Numeric = v != ""
			}
			if len(v) > xlsxMaxCellBytes || !utf8.ValidString(v) {
				return fmt.Errorf("cell %s%d: oversized or invalid text", colName(q.col), rowIdx+1)
			}
			x.V = v
		}
		width = max(width, len(row))
		err := emit(rowIdx, row)
		if reuse {
			row = row[:0]
		} else {
			row = make([]xcell, 0, width)
		}
		arena, pend = arena[:0], pend[:0]
		return err
	}
	finish := func() error {
		if rowIdx < 0 {
			return fmt.Errorf("cell outside a row")
		}
		col := len(row)
		if ref != "" {
			cc, rr, ok := parseCellRef(ref)
			if !ok || rr != rowIdx {
				return fmt.Errorf("invalid cell reference %q", ref)
			}
			col = cc
		}
		if col >= lim.Cols {
			return fmt.Errorf("more than %d columns", lim.Cols)
		}
		if grow := col + 1 - len(row); grow > 0 {
			if *cells += grow; *cells > lim.Cells {
				return fmt.Errorf("workbook has more than %d cells", lim.Cells)
			}
			for len(row) <= col {
				row = append(row, xcell{})
			}
		}
		var x xcell
		text := arena[cellStart:]
		inArena := false
		switch typ {
		case "s":
			if t := strings.TrimSpace(string(text)); t != "" {
				i, err := strconv.Atoi(t)
				if err != nil || i < 0 || i >= len(shared) {
					return fmt.Errorf("cell %s: bad shared string index", ref)
				}
				x.V = shared[i]
			}
		case "b":
			if string(text) == "1" {
				x.V = "TRUE"
			} else {
				x.V = "FALSE"
			}
		case "e":
			x.Error, inArena = true, true
		case "inlineStr", "str":
			inArena = true
		default:
			x.Numeric, inArena = hasV, true
		}
		x.Formula = formula
		if inArena {
			pend = append(pend, xlsxPending{col: col, start: cellStart, end: len(arena)})
		} else {
			arena = arena[:cellStart]
		}
		row[col] = x
		return nil
	}
	for {
		text, tag, err := p.next(inV || inT)
		if err == io.EOF {
			break
		}
		if err != nil {
			if errors.Is(err, errXLSXTooBig) {
				return err
			}
			return fmt.Errorf("invalid sheet XML")
		}
		if inV || inT {
			arena = append(arena, xlsxUnescape(string(text))...)
		}
		if len(tag) == 0 || tag[0] == '?' || tag[0] == '!' {
			continue
		}
		name := xlsxTagName(tag)
		self := xlsxSelfClosing(tag)
		switch name {
		case "row":
			if err := flush(); err != nil {
				return err
			}
			rowIdx++
			if r := xlsxAttr(tag, "r"); r != "" {
				if n, err := strconv.Atoi(r); err == nil && n >= 1 {
					rowIdx = n - 1
				}
			}
			if rowIdx > lim.Rows { // the cap counts data rows; the header row is extra
				return fmt.Errorf("more than %d rows", lim.Rows)
			}
			open = true
			if self {
				if err := flush(); err != nil {
					return err
				}
			}
		case "/row":
			if err := flush(); err != nil {
				return err
			}
		case "c":
			if !open {
				return fmt.Errorf("cell outside a row")
			}
			ref, typ = xlsxAttr(tag, "r"), xlsxAttr(tag, "t")
			cellStart = len(arena)
			formula, hasV, inCell = false, false, true
			if self {
				inCell = false
				if err := finish(); err != nil {
					return err
				}
			}
		case "/c":
			if inCell {
				inCell = false
				if err := finish(); err != nil {
					return err
				}
			}
		case "v":
			if inCell && !self {
				inV, hasV = true, true
			}
		case "/v":
			inV = false
		case "f":
			if inCell {
				formula = true
			}
		case "is":
			inIS = !self
		case "/is":
			inIS = false
		case "t":
			inT = inIS && !self
		case "/t":
			inT = false
		}
	}
	return flush()
}
