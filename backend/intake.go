package main

// Development-only client namespaces, not authentication or authorization.
// Discovery persists immutable source evidence but never creates/imports a batch.
import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

type IntakeSource struct {
	ID        string           `json:"id"`
	FileName  string           `json:"file_name"`
	Raw       []byte           `json:"raw,omitempty"`
	Discovery *SourceDiscovery `json:"discovery"`
}
type Intake struct {
	ID                      string              `json:"id"`
	ClientID                string              `json:"client_id"`
	Period                  string              `json:"period"`
	Version                 int                 `json:"version"`
	ExpiresAt               string              `json:"expires_at"`
	Sources                 []IntakeSource      `json:"sources"`
	ConfirmationFingerprint string              `json:"confirmation_fingerprint,omitempty"`
	ConfirmedRequest        *IntakeConfirmation `json:"confirmed_request,omitempty"`
	BatchID                 string              `json:"batch_id,omitempty"`
}
type IntakeSourceConfirmation struct {
	SourceID  string           `json:"source_id"`
	Selection SelectionRequest `json:"selection"`
}
type IntakeConfirmation struct {
	Version   int                        `json:"version"`
	Confirmed bool                       `json:"confirmed"`
	Sources   []IntakeSourceConfirmation `json:"sources"`
}

func intakeExpired(i *Intake) bool {
	t, e := time.Parse(time.RFC3339, i.ExpiresAt)
	return e != nil || !time.Now().Before(t)
}
func intakeView(i *Intake) any {
	sources := []any{}
	for _, s := range i.Sources {
		sheets := []any{}
		for _, sh := range s.Discovery.Sheets {
			sheets = append(sheets, map[string]any{"id": sh.ID, "name": sh.Name, "grid_hash": sh.GridHash, "row_count": len(sh.Rows), "column_count": sheetColumnCount(sh), "source_kind": sh.SourceKind, "raw_cells": previewRawCells(sh, 0, 100), "offset": 0, "rows": sh.Rows[:min(100, len(sh.Rows))], "candidates": sh.Candidates})
		}
		sources = append(sources, map[string]any{"id": s.ID, "file_name": s.FileName, "discovery": map[string]any{"version": s.Discovery.Version, "file_hash": s.Discovery.FileHash, "grid_hash": s.Discovery.GridHash, "requires_confirmation": true, "sheets": sheets}})
	}
	return map[string]any{"id": i.ID, "client_id": i.ClientID, "period": i.Period, "version": i.Version, "expires_at": i.ExpiresAt, "batch_id": i.BatchID, "sources": sources, "mode": "synthetic-development", "limits": intakeLimits}
}
func intakeRoute(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path == "/api/intakes/discover" && r.Method == "POST" {
		discoverIntake(w, r)
		return
	}
	p := strings.Split(strings.Trim(r.URL.Path, "/"), "/")
	client := r.URL.Query().Get("client_id")
	if !scopeRE.MatchString(client) {
		fail(w, 400, "Explicit development client_id required")
		return
	}
	if len(p) < 3 || p[0] != "api" || p[1] != "intakes" {
		fail(w, 404, "Intake not found")
		return
	}
	i := store.Intakes[p[2]]
	if i == nil || i.ClientID != client {
		fail(w, 404, "Intake not found for this client")
		return
	}
	if intakeExpired(i) && i.BatchID == "" {
		fail(w, 410, "Intake expired; discover the source again")
		return
	}
	if len(p) == 3 && r.Method == "GET" {
		reply(w, 200, intakeView(i))
		return
	}
	if len(p) == 4 && p[3] == "confirm" && r.Method == "POST" {
		confirmIntake(w, r, i)
		return
	}
	if len(p) == 7 && p[3] == "sources" && p[5] == "sheets" && r.Method == "GET" {
		offset, limit := 0, 100
		var e error
		if v := r.URL.Query().Get("offset"); v != "" {
			offset, e = strconv.Atoi(v)
			if e != nil {
				fail(w, 400, "Invalid offset")
				return
			}
		}
		if v := r.URL.Query().Get("limit"); v != "" {
			limit, e = strconv.Atoi(v)
			if e != nil {
				fail(w, 400, "Invalid limit")
				return
			}
		}
		if offset < 0 || limit < 1 || limit > 500 {
			fail(w, 400, "offset must be nonnegative and limit 1–500")
			return
		}
		for _, s := range i.Sources {
			if s.ID == p[4] {
				for _, sh := range s.Discovery.Sheets {
					if sh.ID == p[6] {
						if offset > len(sh.Rows) {
							fail(w, 400, "Offset beyond source")
							return
						}
						reply(w, 200, map[string]any{"rows": sh.Rows[offset:min(offset+limit, len(sh.Rows))], "offset": offset, "row_count": len(sh.Rows), "sheet_id": sh.ID, "grid_hash": sh.GridHash, "raw_cells": previewRawCells(sh, offset, limit), "column_count": sheetColumnCount(sh), "source_kind": sh.SourceKind})
						return
					}
				}
			}
		}
	}
	fail(w, 404, "Intake route not found")
}
func discoverIntake(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 20<<20)
	if e := r.ParseMultipartForm(20 << 20); e != nil {
		fail(w, 400, "Upload exceeds 20 MiB or is malformed")
		return
	}
	if r.MultipartForm != nil {
		defer r.MultipartForm.RemoveAll()
	}
	client, period := r.FormValue("client_id"), r.FormValue("period")
	if !scopeRE.MatchString(client) || !validPeriod(period) {
		fail(w, 400, "client_id and explicit reporting period YYYY-MM required")
		return
	}
	files := append(r.MultipartForm.File["files[]"], r.MultipartForm.File["files"]...)
	if len(files) == 0 || len(files) > 12 {
		fail(w, 400, "Upload 1–12 CSV/XLSX files")
		return
	}
	active, clientActive, storedBytes, storedGridCells := 0, 0, 0, 0
	for _, v := range store.Intakes {
		if v.BatchID != "" || !intakeExpired(v) {
			active++
			if v.ClientID == client {
				clientActive++
			}
			for _, s := range v.Sources {
				storedBytes += len(s.Raw)
				if s.Discovery != nil {
					for _, sh := range s.Discovery.Sheets {
						for _, row := range sh.Rows {
							storedGridCells += len(row)
						}
					}
				}
			}
		}
	}
	if active >= 100 || clientActive >= 20 {
		fail(w, 429, "Development intake capacity reached")
		return
	}
	in := &Intake{ID: id(), ClientID: client, Period: period, Version: 1, ExpiresAt: time.Now().UTC().Add(24 * time.Hour).Format(time.RFC3339), Sources: []IntakeSource{}}
	cells, totalRows, totalRaw := 0, 0, 0
	// Only reviewed application aliases suggest header candidates. No dictionary crosswalk is activated.
	synonyms := map[string][]string{}
	for _, f := range fields {
		synonyms[strings.ReplaceAll(f, "_", " ")] = []string{f}
		synonyms[f] = []string{f}
	}
	for _, f := range files {
		rd, e := f.Open()
		if e != nil {
			fail(w, 400, e.Error())
			return
		}
		raw, e := io.ReadAll(io.LimitReader(rd, (8<<20)+1))
		rd.Close()
		if e != nil || len(raw) > 8<<20 {
			fail(w, 400, "Each file must be at most 8 MiB")
			return
		}
		totalRaw += len(raw)
		if totalRaw > 20<<20 || storedBytes+totalRaw > 64<<20 {
			fail(w, 413, "Development source storage limit exceeded")
			return
		}
		name := filepath.Base(f.Filename)
		d, e := discoverSource(name, raw, synonyms)
		if e != nil {
			fail(w, 400, name+": "+e.Error())
			return
		}
		for _, s := range d.Sheets {
			totalRows += len(s.Rows)
			for _, row := range s.Rows {
				cells += len(row)
			}
		}
		if storedGridCells+cells > 1000000 {
			fail(w, 413, "Development source storage exceeds 1,000,000 grid cells")
			return
		}
		if cells > maxSourceGridCells || totalRows > 50000 {
			fail(w, 413, "Intake preview exceeds 250,000 cells or 50,000 source rows")
			return
		}
		in.Sources = append(in.Sources, IntakeSource{ID: id(), FileName: name, Raw: raw, Discovery: d})
	}
	if store.Intakes == nil {
		store.Intakes = map[string]*Intake{}
	}
	for key, v := range store.Intakes {
		if v.BatchID == "" && intakeExpired(v) {
			delete(store.Intakes, key)
		}
	}
	store.Intakes[in.ID] = in
	if e := save(); e != nil {
		fail(w, 500, "Cannot persist development intake: "+e.Error())
		return
	}
	reply(w, 201, intakeView(in))
}
func confirmIntake(w http.ResponseWriter, r *http.Request, in *Intake) {
	r.Body = http.MaxBytesReader(w, r.Body, 4<<20)
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	var req IntakeConfirmation
	if e := dec.Decode(&req); e != nil {
		fail(w, 400, "Invalid confirmation JSON: "+e.Error())
		return
	}
	var extra any
	if dec.Decode(&extra) != io.EOF {
		fail(w, 400, "Expected one confirmation object")
		return
	}
	if req.Version != in.Version {
		fail(w, 409, "Stale intake version; reload discovery")
		return
	}
	if !req.Confirmed || len(req.Sources) != len(in.Sources) {
		fail(w, 400, "Explicit confirmation of every source required")
		return
	}
	fingerprint := digest(req)
	if in.BatchID != "" {
		if fingerprint != in.ConfirmationFingerprint {
			fail(w, 409, "Intake already confirmed with different selections; discover again")
			return
		}
		b := store.Batches[in.BatchID]
		if b == nil || b.ClientID != in.ClientID {
			fail(w, 500, "Confirmed batch unavailable")
			return
		}
		reply(w, 200, b)
		return
	}
	seen := map[string]bool{}
	tables := []Table{}
	selectedCells := int64(0)
	for _, choice := range req.Sources {
		var source *IntakeSource
		for j := range in.Sources {
			if in.Sources[j].ID == choice.SourceID {
				source = &in.Sources[j]
			}
		}
		if source == nil || seen[choice.SourceID] {
			fail(w, 400, "Unknown or duplicate source_id")
			return
		}
		seen[choice.SourceID] = true
		d, s := source.Discovery, choice.Selection
		if len(s.Tables) > 100 || len(s.ExcludedRows) > 50000 || len(s.ReviewedDataRows) > 50000 {
			fail(w, 413, "Selection exceeds development resource limits")
			return
		}
		for _, table := range s.Tables {
			_, start, err := selectionStructure(table, 20001)
			if err != nil {
				fail(w, 422, err.Error())
				return
			}
			selectedCells += int64(table.LastDataRow-start+1) * int64(table.LastColumn-table.FirstColumn+1)
		}
		if selectedCells > maxSelectedCells {
			fail(w, 413, "Selected ranges exceed 1,000,000 cells")
			return
		}
		if hash(source.Raw) != d.FileHash || s.FileHash != d.FileHash || s.GridHash != d.GridHash || d.GridHash != discoveryHash(d) || len(s.SheetHashes) != len(d.Sheets) {
			fail(w, 409, "Stale source fingerprint; reload discovery")
			return
		}
		for _, sh := range d.Sheets {
			if s.SheetHashes[sh.ID] != sh.GridHash || sh.GridHash != sheetHash(sh) {
				fail(w, 409, "Stale sheet fingerprint; reload discovery")
				return
			}
		}
		selected, e := confirmSource(d, s)
		if e != nil {
			if missing, ok := e.(*UnaccountedSourceError); ok {
				reply(w, 422, map[string]any{"error": e.Error(), "source_id": source.ID, "unaccounted_rows": missing.Rows})
				return
			}
			fail(w, 422, fmt.Sprintf("%s: %v", source.FileName, e))
			return
		}
		for _, v := range selected {
			t := v.Table
			t.ID = id()
			t.FileName = source.FileName
			t.SourceColumns = v.Columns
			selection := v.Selection
			t.SourceSelection = &selection
			t.SourceID = source.ID
			t.SourceGridHash = d.GridHash
			t.SourceSheetHash = s.SheetHashes[v.Selection.SheetID]
			t.IntakeID = in.ID
			suggestSavedProfiles(in.ClientID, &t)
			suggestMappingProposals(in.ClientID, &t)
			tables = append(tables, t)
		}
	}
	if len(tables) == 0 || len(tables) > 100 {
		fail(w, 422, "Select 1–100 data tables or explicitly reviewed templates across the intake")
		return
	}
	b := &Batch{ID: id(), ClientID: in.ClientID, Period: in.Period, CreatedAt: now(), Status: "mapping_required", Tables: tables, Findings: []Finding{}, Canonical: []Fact{}, Limitations: limitations, Revision: 1, History: []Preview{}, Reports: [][]Finding{}}
	allTemplates := true
	for _, t := range tables {
		allTemplates = allTemplates && t.TemplateOnly
	}
	if allTemplates {
		b.Status = "template_review_required"
	}
	if store.Batches == nil {
		store.Batches = map[string]*Batch{}
	}
	store.Batches[b.ID] = b
	in.BatchID = b.ID
	in.ConfirmationFingerprint = fingerprint
	in.ConfirmedRequest = &req
	if e := save(); e != nil {
		fail(w, 500, "Cannot persist confirmed intake: "+e.Error())
		return
	}
	reply(w, 201, b)
}

func previewRawCells(s SourceSheet, offset, limit int) map[string]SourceCell {
	out := map[string]SourceCell{}
	for key, cell := range s.RawCells {
		var r, c int
		if _, err := fmt.Sscanf(key, "%d:%d", &r, &c); err == nil && r > offset && r <= offset+limit {
			out[key] = cell
		}
	}
	return out
}
