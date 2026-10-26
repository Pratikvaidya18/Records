// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package render

import (
	"archive/zip"
	"bytes"
	"errors"
	"strings"
)

// FirstSheetRows reads the cell text of a workbook's first sheet, row by
// row (the reconciliation service reads the ESIC upload with it). Workbooks
// with macros are refused; the reader's size and row bounds apply.
func FirstSheetRows(b []byte) ([][]string, error) {
	zr, err := zip.NewReader(bytes.NewReader(b), int64(len(b)))
	if err != nil {
		return nil, errors.New("not an XLSX workbook")
	}
	for _, f := range zr.File {
		if strings.Contains(strings.ToLower(f.Name), "vbaproject") {
			return nil, errors.New("workbooks with macros are not accepted")
		}
	}
	wb, err := parseWorkbook(b)
	if err != nil {
		return nil, err
	}
	if len(wb.Sheets) == 0 {
		return nil, errors.New("the workbook has no sheet")
	}
	sh := wb.Sheets[0]
	maxCol := 0
	for k := range sh.Cells {
		if k[1] > maxCol {
			maxCol = k[1]
		}
	}
	rows := make([][]string, 0, sh.MaxRow)
	for r := 1; r <= sh.MaxRow; r++ {
		row := make([]string, maxCol)
		for c := 1; c <= maxCol; c++ {
			if x, ok := sh.Cells[[2]int{r, c}]; ok && x.Value != nil {
				row[c-1] = *x.Value
			}
		}
		rows = append(rows, row)
	}
	return rows, nil
}
