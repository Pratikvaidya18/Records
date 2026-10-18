package main

import (
	"bytes"
	"fmt"
	"path"
	"strconv"
	"strings"
)

// These are deliberate development bounds, not Excel's much larger worksheet
// capacity. Width may be lowered by the operator but never unbounded by a request.
const (
	hardMaxIntakeColumns     = 512
	maxSourceRows            = 20001
	maxSourceGridCells       = 250000
	maxSourceTextBytes       = 16 << 20
	maxWorkbookEvidenceCells = 100000
	maxSelectedCells         = 1000000
)

type IntakeLimits struct {
	MaxColumns int `json:"max_columns"`
}

var intakeLimits = IntakeLimits{MaxColumns: hardMaxIntakeColumns}

func configuredIntakeLimits(getenv func(string) string) (IntakeLimits, error) {
	limits := IntakeLimits{MaxColumns: hardMaxIntakeColumns}
	if raw := getenv("RECORDS_INTAKE_MAX_COLUMNS"); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n < 1 || n > hardMaxIntakeColumns {
			return limits, fmt.Errorf("RECORDS_INTAKE_MAX_COLUMNS must be an integer 1–%d", hardMaxIntakeColumns)
		}
		limits.MaxColumns = n
	}
	return limits, nil
}

// A missing map entry means an absent physical source cell. Present empty strings,
// blank styled XLSX cells, numeric zero and boolean false remain distinguishable.
// RawValue is the OOXML v text (or the CSV field text), not a formatted display.
// LexicalValue resolves shared/inline strings without numeric/date coercion.
// Original uploaded bytes retain CSV quoting, XML, rich text and ignored metadata.
type SourceCell struct {
	CellType     string `json:"cell_type"`
	RawValue     string `json:"raw_value"`
	LexicalValue string `json:"lexical_value"`
	RawLexeme    string `json:"raw_lexeme,omitempty"`
	Presence     string `json:"presence"`
	HasValue     bool   `json:"has_value"`
}

func selectRawCells(src map[string]SourceCell, sel HeaderSelection) map[string]SourceCell {
	if src == nil {
		return nil
	}
	out := map[string]SourceCell{}
	headerRows, _, _ := selectionStructure(sel, maxSourceRows)
	headers := map[int]bool{}
	for _, r := range headerRows {
		headers[r] = true
	}
	for key, cell := range src {
		var r, c int
		if _, err := fmt.Sscanf(key, "%d:%d", &r, &c); err != nil {
			continue
		}
		if (headers[r] || r >= sel.FirstDataRow && r <= sel.LastDataRow) && c >= sel.FirstColumn && c <= sel.LastColumn {
			out[key] = cell
		}
	}
	return out
}
func sheetColumnCount(s SourceSheet) int {
	width := 0
	for _, row := range s.Rows {
		if len(row) > width {
			width = len(row)
		}
	}
	return width
}

// Detect packaging before trusting an extension. A mislabeled OOXML zip is
// parsed under the same strict workbook guards; legacy OLE/BIFF is not converted.
func sourceKind(name string, raw []byte) (string, error) {
	ext := strings.ToLower(path.Ext(name))
	if ext != ".csv" && ext != ".xlsx" && ext != ".xls" {
		return "", fmt.Errorf("unsupported format; use UTF-8 .csv or values-only .xlsx (no macros)")
	}
	if bytes.HasPrefix(raw, []byte{0xd0, 0xcf, 0x11, 0xe0, 0xa1, 0xb1, 0x1a, 0xe1}) {
		return "", fmt.Errorf("legacy binary XLS/OLE is unsupported; provide a reviewed values-only XLSX or UTF-8 CSV source; no automatic conversion was performed")
	}
	if bytes.HasPrefix(raw, []byte("PK\x03\x04")) || bytes.HasPrefix(raw, []byte("PK\x05\x06")) || bytes.HasPrefix(raw, []byte("PK\x07\x08")) {
		return "xlsx", nil
	}
	if ext == ".csv" {
		return "csv", nil
	}
	if ext == ".xls" {
		return "", fmt.Errorf("legacy XLS or mislabeled content is unsupported; provide a reviewed values-only XLSX or UTF-8 CSV source")
	}
	return "", fmt.Errorf("XLSX extension does not match OOXML ZIP content")
}
