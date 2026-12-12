package main

// Discovery is an opt-in, non-importing adapter. No candidate is an approval.
import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
)

type SourceSheet struct {
	SourceKind string                `json:"source_kind,omitempty"`
	RawCells   map[string]SourceCell `json:"raw_cells,omitempty"`
	Formats    *SheetFormats         `json:"source_formats,omitempty"`
	GridHash   string                `json:"grid_hash"`
	ID         string                `json:"id"`
	Name       string                `json:"name"`
	Rows       [][]string            `json:"rows"` // physical one-based row index = slice index + 1
	Candidates []HeaderCandidate     `json:"candidates"`
}
type HeaderCandidate struct {
	HeaderRow       int      `json:"header_row"`
	FirstDataRow    int      `json:"first_data_row"`
	LastPossibleRow int      `json:"last_possible_row"`
	Labels          []string `json:"labels"`
	Reasons         []string `json:"reasons"`
}
type SourceDiscovery struct {
	GridHash             string        `json:"grid_hash"`
	Version              string        `json:"version"`
	FileHash             string        `json:"file_hash"`
	Sheets               []SourceSheet `json:"sheets"`
	RequiresConfirmation bool          `json:"requires_confirmation"`
}

func nonempty(row []string) bool {
	for _, v := range row {
		if strings.TrimSpace(v) != "" {
			return true
		}
	}
	return false
}
func totalLike(row []string) bool {
	for _, v := range row {
		switch strings.ToLower(strings.TrimSpace(v)) {
		case "total", "totals", "grand total", "subtotal", "sub total", "net total":
			return true
		}
	}
	return false
}

// Synonyms are explicitly caller-supplied reviewed candidate labels, never rules or mappings.
func discoverSource(name string, raw []byte, synonyms map[string][]string) (*SourceDiscovery, error) {
	if len(raw) > 16<<20 {
		return nil, fmt.Errorf("source exceeds 16 MiB limit")
	}
	d := &SourceDiscovery{Version: "header-selection-v3-raw", FileHash: fmt.Sprintf("%x", sha256.Sum256(raw)), RequiresConfirmation: true, Sheets: []SourceSheet{}}
	gridTextBytes, gridCells := 0, 0
	add := func(rows [][]string, name string) (*Table, error) {
		// Bound expanded shared-string references before hashing or JSON encoding.
		// ZIP byte limits alone do not bound a repeated XLSX shared string's grid size.
		for _, row := range rows {
			gridCells += len(row)
			if gridCells > maxSourceGridCells {
				return nil, fmt.Errorf("source exceeds 250,000 grid cells")
			}
			for _, value := range row {
				if len(value) > (16<<20)-gridTextBytes {
					return nil, fmt.Errorf("expanded source text exceeds 16 MiB")
				}
				gridTextBytes += len(value)
			}
		}
		if len(rows) > maxSourceRows {
			return nil, fmt.Errorf("sheet row limit exceeded")
		}
		s := SourceSheet{ID: fmt.Sprintf("sheet-%d", len(d.Sheets)+1), Name: name, Rows: rows, Candidates: []HeaderCandidate{}}
		for i, row := range rows {
			if len(row) > intakeLimits.MaxColumns {
				return nil, fmt.Errorf("at most %d columns", intakeLimits.MaxColumns)
			}
			if !nonempty(row) {
				continue
			}
			count, hits := 0, 0
			seen := map[string]bool{}
			duplicate := false
			for _, v := range row {
				v = strings.TrimSpace(v)
				if v != "" {
					count++
					k := strings.ToLower(v)
					duplicate = duplicate || seen[k]
					seen[k] = true
					if _, ok := synonyms[k]; ok {
						hits++
					}
				}
			}
			// Candidate ranges are possibilities, never inferred table boundaries.
			if count >= 2 && (i == 0 || !nonempty(rows[i-1]) || hits >= 2) {
				why := []string{"confirm_header_and_end_row"}
				if duplicate {
					why = append(why, "duplicate_labels_use_column_positions")
				}
				if hits > 0 {
					why = append(why, "dictionary_candidates_only")
				}
				s.Candidates = append(s.Candidates, HeaderCandidate{i + 1, i + 2, len(rows), append([]string{}, row...), why})
			}
		}
		s.GridHash = sheetHash(s)
		d.Sheets = append(d.Sheets, s)
		return nil, nil
	}
	kind, kindErr := sourceKind(name, raw)
	if kindErr != nil {
		return nil, kindErr
	}
	switch kind {
	case "csv":
		rows, cells, parseErr := parseCSVGrid(raw)
		if parseErr != nil {
			return nil, parseErr
		}
		if _, e := add(rows, "CSV"); e != nil {
			return nil, e
		}
		d.Sheets[0].SourceKind = "csv"
		d.Sheets[0].RawCells = cells
		d.Sheets[0].GridHash = sheetHash(d.Sheets[0])
	case "xlsx":
		if _, e := parseXLSXEvidenceWith(raw, func(rows [][]string, name string, evidence SheetFormats) (*Table, error) {
			t, err := add(rows, name)
			if err == nil {
				i := len(d.Sheets) - 1
				d.Sheets[i].RawCells = evidence.RawCells
				evidence.RawCells = nil
				d.Sheets[i].Formats = &evidence
				d.Sheets[i].SourceKind = "xlsx"
				d.Sheets[i].GridHash = sheetHash(d.Sheets[i])
			}
			return t, err
		}, true); e != nil {
			return nil, e
		}
	default:
		return nil, fmt.Errorf("unsupported format; use UTF-8 .csv or values-only .xlsx (no macros)")
	}
	d.GridHash = discoveryHash(d)
	return d, nil
}

type HeaderSelection struct {
	TemplateOnly bool               `json:"template_only,omitempty"`
	HeaderMode   string             `json:"header_mode,omitempty"` // omitted = legacy single
	HeaderRows   []int              `json:"header_rows,omitempty"`
	Composition  *HeaderComposition `json:"composition,omitempty"`

	SheetID      string `json:"sheet_id"`
	HeaderRow    int    `json:"header_row"`
	FirstDataRow int    `json:"first_data_row"`
	LastDataRow  int    `json:"last_data_row"`
	FirstColumn  int    `json:"first_column"`
	LastColumn   int    `json:"last_column"`
}
type ExcludedSourceRow struct {
	SheetID string `json:"sheet_id"`
	Row     int    `json:"row"`
	Reason  string `json:"reason"`
}
type SelectionRequest struct {
	GridHash         string              `json:"grid_hash"`
	SheetHashes      map[string]string   `json:"sheet_hashes"`
	ReviewedDataRows []ExcludedSourceRow `json:"reviewed_data_rows"`
	FileHash         string              `json:"file_hash"`
	Confirmed        bool                `json:"confirmed"`
	Tables           []HeaderSelection   `json:"tables"`
	ExcludedRows     []ExcludedSourceRow `json:"excluded_rows"`
}
type HeaderComposition struct {
	Labels    map[string]string `json:"labels"` // exact positional keys, reviewed labels only
	Confirmed bool              `json:"confirmed"`
	Reason    string            `json:"reason"`
}
type RawHeaderCell struct {
	Row    int    `json:"row"`
	Column int    `json:"column"`
	Value  string `json:"value"`
}
type SourceColumn struct {
	RawHeaders []RawHeaderCell `json:"raw_headers,omitempty"`

	Key    string `json:"key"`
	Label  string `json:"label"`
	Column int    `json:"column"`
}
type SelectedSourceTable struct {
	Table     Table           `json:"table"`
	Selection HeaderSelection `json:"selection"`
	Columns   []SourceColumn  `json:"columns"`
}

// Every nonempty cell must be included or its entire row explicitly excluded.
// This is deliberately stricter than silently trimming title/footer/extra tables.
func confirmSource(d *SourceDiscovery, req SelectionRequest) ([]SelectedSourceTable, error) {
	if d == nil || !req.Confirmed || req.FileHash != d.FileHash || req.GridHash == "" || req.GridHash != d.GridHash || d.GridHash != discoveryHash(d) || len(req.SheetHashes) != len(d.Sheets) {
		return nil, fmt.Errorf("confirm source selection against the current file, sheet and grid hashes")
	}
	sheets := map[string]SourceSheet{}
	covered := map[string]map[string]bool{}
	excluded := map[string]map[int]bool{}
	for _, s := range d.Sheets {
		if req.SheetHashes[s.ID] != s.GridHash || s.GridHash != sheetHash(s) {
			return nil, fmt.Errorf("stale or missing sheet binding %s", s.ID)
		}
		if _, exists := sheets[s.ID]; exists {
			return nil, fmt.Errorf("duplicate sheet identity")
		}
		sheets[s.ID] = s
		covered[s.ID] = map[string]bool{}
		excluded[s.ID] = map[int]bool{}
	}
	for _, x := range req.ExcludedRows {
		s, ok := sheets[x.SheetID]
		if !ok || x.Row < 1 || x.Row > len(s.Rows) || strings.TrimSpace(x.Reason) == "" {
			return nil, fmt.Errorf("invalid exclusion: specify source row and reason")
		}
		if excluded[x.SheetID][x.Row] {
			return nil, fmt.Errorf("duplicate exclusion")
		}
		excluded[x.SheetID][x.Row] = true
	}
	reviewed := map[string]map[int]bool{}
	for _, s := range d.Sheets {
		reviewed[s.ID] = map[int]bool{}
	}
	for _, x := range req.ReviewedDataRows {
		s, ok := sheets[x.SheetID]
		if !ok || x.Row < 1 || x.Row > len(s.Rows) || strings.TrimSpace(x.Reason) == "" || excluded[x.SheetID][x.Row] || reviewed[x.SheetID][x.Row] {
			return nil, fmt.Errorf("invalid or conflicting reviewed data row")
		}
		reviewed[x.SheetID][x.Row] = true
	}
	usedReviews := map[string]bool{}
	out := []SelectedSourceTable{}
	for n, sel := range req.Tables {
		s, ok := sheets[sel.SheetID]
		headerRows, start, rangeErr := selectionStructure(sel, len(s.Rows))
		if !ok || rangeErr != nil {
			return nil, fmt.Errorf("invalid explicit table range")
		}
		if sel.TemplateOnly {
			for ri := sel.FirstDataRow; ri <= len(s.Rows); ri++ {
				for ci := sel.FirstColumn; ci <= sel.LastColumn && ci <= len(s.Rows[ri-1]); ci++ {
					if strings.TrimSpace(s.Rows[ri-1][ci-1]) != "" {
						return nil, fmt.Errorf("template-only selection contains source data below its header; select and review data rows")
					}
				}
			}
		}
		t := Table{ID: fmt.Sprintf("selected-%d", n+1), SheetName: s.Name, FileHash: d.FileHash, TableName: fmt.Sprintf("Table %d", n+1), Headers: []string{}, Rows: []Row{}, Mappings: map[string]string{}}
		t.Formats = selectFormats(s.Formats, sel)
		t.TemplateOnly = sel.TemplateOnly
		t.SourceKind = s.SourceKind
		t.RawCells = selectRawCells(s.RawCells, sel)
		t.SourceSelection = &sel
		headerSet := map[int]bool{}
		for _, r := range headerRows {
			headerSet[r] = true
		}
		cols := []SourceColumn{}
		for col := sel.FirstColumn; col <= sel.LastColumn; col++ {
			key := "column_" + strconv.Itoa(col)
			label := ""
			rawHeaders := []RawHeaderCell{}
			for _, hr := range headerRows {
				value := ""
				if col <= len(s.Rows[hr-1]) {
					value = s.Rows[hr-1][col-1]
				}
				rawHeaders = append(rawHeaders, RawHeaderCell{hr, col, value})
				label = value
			}
			if sel.HeaderMode == "multi" {
				label = sel.Composition.Labels[key]
			}
			cols = append(cols, SourceColumn{Key: key, Label: label, Column: col, RawHeaders: rawHeaders})
			t.Headers = append(t.Headers, key)
		}
		for ri := start; ri <= sel.LastDataRow; ri++ {
			if !headerSet[ri] && ri < sel.FirstDataRow {
				continue
			}
			if excluded[s.ID][ri] {
				if headerSet[ri] {
					return nil, fmt.Errorf("header cannot be excluded")
				}
				continue
			}
			row := s.Rows[ri-1]
			if !headerSet[ri] && len(headerRows) > 0 {
				repeated := true
				for _, c := range cols {
					v := ""
					if c.Column <= len(row) {
						v = row[c.Column-1]
					}
					if strings.TrimSpace(v) != strings.TrimSpace(c.Label) {
						repeated = false
					}
				}
				for _, hr := range headerRows {
					componentMatch := true
					for _, c := range cols {
						v, h := "", ""
						if c.Column <= len(row) {
							v = row[c.Column-1]
						}
						if c.Column <= len(s.Rows[hr-1]) {
							h = s.Rows[hr-1][c.Column-1]
						}
						if strings.TrimSpace(v) != strings.TrimSpace(h) {
							componentMatch = false
						}
					}
					repeated = repeated || componentMatch
				}
				if repeated && nonempty(row) && !reviewed[s.ID][ri] {
					return nil, fmt.Errorf("possible repeated header at %s row %d; choose a separate range or exclude explicitly", s.ID, ri)
				}
			}
			if !headerSet[ri] && totalLike(row) && !reviewed[s.ID][ri] {
				return nil, fmt.Errorf("possible total/footer at %s row %d requires explicit exclude or reviewed-data disposition with a reason", s.ID, ri)
			}
			values := map[string]string{}
			hasData := false
			for _, c := range cols {
				cell := fmt.Sprintf("%d:%d", ri, c.Column)
				if covered[s.ID][cell] {
					return nil, fmt.Errorf("overlapping selected ranges at %s %s", s.ID, cell)
				}
				covered[s.ID][cell] = true
				v := ""
				if c.Column <= len(row) {
					v = row[c.Column-1]
				}
				values[c.Key] = v
				hasData = hasData || strings.TrimSpace(v) != ""
			}
			if !headerSet[ri] && hasData {
				if reviewed[s.ID][ri] {
					usedReviews[fmt.Sprintf("%s:%d", s.ID, ri)] = true
				}
				t.Rows = append(t.Rows, Row{ri, values})
			}
		}
		if len(t.Rows) == 0 && !sel.TemplateOnly {
			return nil, fmt.Errorf("selected table has no data rows")
		}
		t.SourceColumns = cols
		t.Fingerprint = digest(struct {
			Version              string
			File, Grid, Sheet    string
			Selection            HeaderSelection
			Columns              []SourceColumn
			Exclusions, Reviewed []ExcludedSourceRow
		}{"header-selection-v2/mapping-schema-v1", d.FileHash, d.GridHash, s.GridHash, sel, cols, req.ExcludedRows, req.ReviewedDataRows})
		out = append(out, SelectedSourceTable{t, sel, cols})
	}
	for _, x := range req.ReviewedDataRows {
		if !usedReviews[fmt.Sprintf("%s:%d", x.SheetID, x.Row)] {
			return nil, fmt.Errorf("reviewed data row is not selected as data")
		}
	}
	missing := []UnaccountedRow{}
	for _, s := range d.Sheets {
		for ri, row := range s.Rows {
			cols := []int{}
			for ci, v := range row {
				if strings.TrimSpace(v) != "" && !covered[s.ID][fmt.Sprintf("%d:%d", ri+1, ci+1)] && !excluded[s.ID][ri+1] {
					cols = append(cols, ci+1)
				}
			}
			if len(cols) > 0 {
				missing = append(missing, UnaccountedRow{s.ID, ri + 1, cols})
			}
		}
	}
	if len(missing) > 0 {
		return nil, &UnaccountedSourceError{missing}
	}
	return out, nil
}

type UnaccountedRow struct {
	SheetID string `json:"sheet_id"`
	Row     int    `json:"row"`
	Columns []int  `json:"columns"`
}
type UnaccountedSourceError struct {
	Rows []UnaccountedRow `json:"unaccounted_rows"`
}

func (e *UnaccountedSourceError) Error() string {
	return fmt.Sprintf("%d unaccounted source rows; review all listed rows in one selection request", len(e.Rows))
}
func digest(v any) string { raw, _ := json.Marshal(v); return fmt.Sprintf("%x", sha256.Sum256(raw)) }
func sheetHash(s SourceSheet) string {
	return digest(struct {
		ID, Name   string
		Rows       [][]string
		Formats    *SheetFormats
		SourceKind string                `json:",omitempty"`
		RawCells   map[string]SourceCell `json:",omitempty"`
	}{s.ID, s.Name, s.Rows, s.Formats, s.SourceKind, s.RawCells})
}
func discoveryHash(d *SourceDiscovery) string {
	v := []string{d.Version, d.FileHash}
	for _, s := range d.Sheets {
		v = append(v, s.ID, s.Name, sheetHash(s))
	}
	return digest(v)
}

// Structure is an explicit reviewed choice. No heuristic may promote a data row
// to a header, synthesize a label, or fill merged/blank cells.
func selectionStructure(s HeaderSelection, maxRows int) ([]int, int, error) {
	bad := func() ([]int, int, error) {
		return nil, 0, fmt.Errorf("invalid explicit header mode, composition or table range")
	}
	if s.FirstDataRow < 1 || s.LastDataRow > maxRows || s.FirstColumn < 1 || s.LastColumn < s.FirstColumn || s.LastColumn > intakeLimits.MaxColumns {
		return bad()
	}
	if s.TemplateOnly {
		if s.HeaderMode == "none" || s.LastDataRow != s.FirstDataRow-1 {
			return bad()
		}
	} else if s.LastDataRow < s.FirstDataRow {
		return bad()
	}
	switch s.HeaderMode {
	case "none":
		if s.HeaderRow != 0 || len(s.HeaderRows) != 0 || s.Composition != nil {
			return bad()
		}
		return nil, s.FirstDataRow, nil
	case "", "single":
		if s.HeaderRow < 1 || s.HeaderRow >= s.FirstDataRow || len(s.HeaderRows) != 0 || s.Composition != nil {
			return bad()
		}
		return []int{s.HeaderRow}, s.HeaderRow, nil
	case "multi":
		if s.HeaderRow != 0 || len(s.HeaderRows) < 2 || len(s.HeaderRows) > 3 || s.Composition == nil || !s.Composition.Confirmed || strings.TrimSpace(s.Composition.Reason) == "" || len(s.Composition.Labels) != s.LastColumn-s.FirstColumn+1 {
			return bad()
		}
		prev := 0
		for _, r := range s.HeaderRows {
			if r <= prev || r >= s.FirstDataRow {
				return bad()
			}
			prev = r
		}
		for c := s.FirstColumn; c <= s.LastColumn; c++ {
			if _, ok := s.Composition.Labels["column_"+strconv.Itoa(c)]; !ok {
				return bad()
			}
		}
		return s.HeaderRows, s.HeaderRows[0], nil
	default:
		return bad()
	}
}
