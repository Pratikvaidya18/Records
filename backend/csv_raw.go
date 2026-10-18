package main

import (
	"bytes"
	"encoding/csv"
	"fmt"
	"io"
	"strings"
	"unicode/utf8"
)

// The standard CSV reader validates grammar and supplies physical coordinates.
// Original lexemes preserve quoted empty values and embedded CRLF, which the
// reader otherwise normalizes. Nothing is numerically or semantically coerced.
func parseCSVGrid(raw []byte) ([][]string, map[string]SourceCell, error) {
	if len(raw) > 16<<20 || !utf8.Valid(raw) || bytes.IndexByte(raw, 0) >= 0 {
		return nil, nil, fmt.Errorf("CSV must be UTF-8 without NUL and at most 16 MiB")
	}
	body := bytes.TrimPrefix(raw, []byte{239, 187, 191})
	starts := []int{0}
	for i, c := range body {
		if c == '\n' {
			if len(starts) > maxSourceRows {
				return nil, nil, fmt.Errorf("CSV physical row limit exceeded")
			}
			starts = append(starts, i+1)
		}
	}
	if len(starts) > maxSourceRows && starts[len(starts)-1] < len(body) {
		return nil, nil, fmt.Errorf("CSV physical row limit exceeded")
	}
	// Preflight separators before encoding/csv allocates a record-sized field
	// slice. Grammar still belongs to csv.Reader; malformed quote placement is
	// rejected there, and valid quoted commas never count as columns.
	quoted, columns := false, 1
	for i := 0; i < len(body); i++ {
		if body[i] == '"' {
			if quoted && i+1 < len(body) && body[i+1] == '"' {
				i++
				continue
			}
			quoted = !quoted
		}
		if !quoted && body[i] == ',' {
			columns++
			if columns > intakeLimits.MaxColumns {
				return nil, nil, fmt.Errorf("CSV column limit exceeded before allocation")
			}
		}
		if !quoted && body[i] == '\n' {
			columns = 1
		}
	}
	r := csv.NewReader(bytes.NewReader(body))
	r.FieldsPerRecord = -1
	rows := [][]string{}
	cells := map[string]SourceCell{}
	gridCells := 0
	for {
		rec, err := r.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, nil, err
		}
		line, _ := r.FieldPos(0)
		gridCells += len(rec)
		if line > maxSourceRows || len(rec) > intakeLimits.MaxColumns || gridCells > maxSourceGridCells {
			return nil, nil, fmt.Errorf("CSV row, column or cell limit exceeded")
		}
		for len(rows) < line {
			rows = append(rows, []string{})
		}
		for ci := range rec {
			fieldLine, fieldColumn := r.FieldPos(ci)
			start := starts[fieldLine-1] + fieldColumn - 1
			end := start
			quoted := start < len(body) && body[start] == '"'
			if quoted {
				end++
				for end < len(body) {
					if body[end] == '"' {
						if end+1 < len(body) && body[end+1] == '"' {
							end += 2
							continue
						}
						end++
						break
					}
					end++
				}
			} else {
				for end < len(body) && body[end] != ',' && body[end] != '\n' {
					end++
				}
			}
			if !quoted && end > start && body[end-1] == '\r' && (end == len(body) || body[end] == '\n') {
				end--
			}
			lexeme := string(body[start:end])
			value := lexeme
			if quoted {
				value = strings.ReplaceAll(lexeme[1:len(lexeme)-1], `""`, `"`)
			}
			presence := "value"
			if value == "" {
				presence = "blank"
				if quoted {
					presence = "empty_string"
				}
			}
			rec[ci] = value
			cells[fmt.Sprintf("%d:%d", line, ci+1)] = SourceCell{CellType: "csv_text", RawValue: value, LexicalValue: value, RawLexeme: lexeme, Presence: presence, HasValue: true}
		}
		rows[line-1] = rec
	}
	return rows, cells, nil
}
