// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"
	"unicode/utf8"
)

// PUT /workbench/drafts/{id} {values, table_rows, base_version, note}
func (s *Server) handleWBSaveDraft(w http.ResponseWriter, r *http.Request, p params, a *authCtx) *apiError {
	d, f, _, e := s.wbScopedDraft(a, p["id"])
	if e != nil {
		return e
	}
	var in struct {
		Values      map[string]string     `json:"values"`
		TableRows   map[string][][]string `json:"table_rows"`
		BaseVersion int                   `json:"base_version"`
		Note        string                `json:"note"`
	}
	if e := decodeJSON(r, &in); e != nil {
		return e
	}
	note, ok := cleanText(in.Note, 200)
	if !ok {
		return errf(http.StatusUnprocessableEntity, "validation_failed", "a version note is at most 200 characters on one line")
	}
	known := map[string]bool{}
	for _, fl := range f.Fields {
		known[fl.ID] = true
	}
	values := map[string]string{}
	for k, v := range in.Values {
		if !known[k] {
			for _, t := range f.Tables {
				if t.ID == k { // a table's rows go in table_rows, not values
					return errf(http.StatusUnprocessableEntity, "unknown_field", "%q is a table of %s, not a field: send its rows in table_rows", k, f.ID)
				}
			}
			return errf(http.StatusUnprocessableEntity, "unknown_field", "%q is not a field of %s", k, f.ID)
		}
		v = strings.TrimSpace(v)
		if utf8.RuneCountInString(v) > 500 {
			return errf(http.StatusUnprocessableEntity, "too_long", "%s: at most 500 characters", k)
		}
		if v != "" {
			values[k] = v
		}
	}
	tables := map[string][][]string{}
	for _, t := range f.Tables {
		rows := wbNonBlankRows(in.TableRows[t.ID])
		if len(rows) > 200 {
			return errf(http.StatusUnprocessableEntity, "too_many_rows", "%s: at most 200 rows", t.ID)
		}
		for i := range rows {
			if len(rows[i]) > len(t.Columns) {
				rows[i] = rows[i][:len(t.Columns)]
			}
			for j := range rows[i] {
				rows[i][j] = strings.TrimSpace(rows[i][j])
				if utf8.RuneCountInString(rows[i][j]) > 500 {
					return errf(http.StatusUnprocessableEntity, "too_long", "%s row %d: at most 500 characters per cell", t.ID, i+1)
				}
			}
		}
		if len(rows) > 0 {
			tables[t.ID] = rows
		}
	}
	for k := range in.TableRows {
		found := false
		for _, t := range f.Tables {
			found = found || t.ID == k
		}
		if !found {
			return errf(http.StatusUnprocessableEntity, "unknown_table", "%q is not a table of %s", k, f.ID)
		}
	}
	hash := wbValuesHash(values, tables)
	var edited []string
	for k, v := range values {
		if d.Prefill[k] != v {
			edited = append(edited, k)
		}
	}
	sort.Strings(edited)
	unchanged := false
	out, err := s.repo.UpdateDraft(a.Org.ID, d.ID, func(x *WorkbenchDraft) error {
		if len(x.Versions) != in.BaseVersion {
			return &apiError{Status: http.StatusConflict, Code: "version_conflict", Msg: fmt.Sprintf("version %d was saved meanwhile; reload to see it before saving", len(x.Versions)),
				Extra: map[string]any{"latest_version": len(x.Versions)}}
		}
		if n := len(x.Versions); n > 0 && x.Versions[n-1].Hash == hash {
			unchanged = true
			return nil
		}
		if len(x.Versions) >= maxDraftVersions {
			return errf(http.StatusConflict, "too_many_versions", "this draft has %d versions; start a new draft for the next period", maxDraftVersions)
		}
		x.Versions = append(x.Versions, WorkbenchVersion{N: len(x.Versions) + 1, SavedAt: s.now(), SavedBy: a.User.ID, SavedName: svcDisplayName(a.User),
			Note: note, Values: values, Tables: tables, Edited: edited, Hash: hash})
		x.UpdatedAt = s.now()
		return nil
	})
	if err != nil {
		return svcAPIErr(err)
	}
	v, err := s.wbDraftView(a, f, out)
	if err != nil {
		return repoErr(err)
	}
	v["unchanged"] = unchanged
	writeJSON(w, http.StatusOK, v)
	return nil
}

// POST /workbench/drafts/{id}/prefill: takes the current workspace data as
// the new prefill. Fields the user changed keep the user's value; the others
// take the new data, saved as a new version.
func (s *Server) handleWBRefreshPrefill(w http.ResponseWriter, r *http.Request, p params, a *authCtx) *apiError {
	d, f, _, e := s.wbScopedDraft(a, p["id"])
	if e != nil {
		return e
	}
	data, err := s.wbLoadData(a.Org.ID, f, d.LocationID, d.Period)
	if err != nil {
		return repoErr(err)
	}
	pre, _, rows := wbComputePrefill(f, data)
	out, err := s.repo.UpdateDraft(a.Org.ID, d.ID, func(x *WorkbenchDraft) error {
		values, tables, _ := x.wbCurrent()
		nv := map[string]string{}
		for k, v := range values {
			nv[k] = v
		}
		changed := 0
		for id, pv := range pre {
			old, had := x.Prefill[id]
			userEdited := had && values[id] != old || !had && values[id] != ""
			if !userEdited && values[id] != pv.Value {
				nv[id] = pv.Value
				changed++
			}
		}
		for id, old := range x.Prefill {
			if strings.HasPrefix(id, "table:") {
				continue
			}
			if _, still := pre[id]; !still && values[id] == old {
				delete(nv, id)
				changed++
			}
		}
		x.Prefill = map[string]string{}
		for id, pv := range pre {
			x.Prefill[id] = pv.Value
		}
		for tid, row := range rows {
			b, _ := json.Marshal(row)
			x.Prefill["table:"+tid] = string(b)
		}
		x.PrefillAt = s.now()
		x.PrefillFrom = ""
		if data.ds != nil {
			x.PrefillFrom = data.ds.ID
		}
		if len(x.Versions) > 0 && changed > 0 {
			if len(x.Versions) >= maxDraftVersions {
				return errf(http.StatusConflict, "too_many_versions", "this draft has %d versions", maxDraftVersions)
			}
			x.Versions = append(x.Versions, WorkbenchVersion{N: len(x.Versions) + 1, SavedAt: s.now(), SavedBy: a.User.ID, SavedName: svcDisplayName(a.User),
				Note: fmt.Sprintf("Refreshed %d prefilled fields from the data", changed), Values: nv, Tables: tables, Hash: wbValuesHash(nv, tables)})
		}
		x.UpdatedAt = s.now()
		return nil
	})
	if err != nil {
		return svcAPIErr(err)
	}
	v, err := s.wbDraftView(a, f, out)
	if err != nil {
		return repoErr(err)
	}
	writeJSON(w, http.StatusOK, v)
	return nil
}

var wbFileNameRe = regexp.MustCompile(`[^A-Za-z0-9._-]+`)

func (s *Server) wbFilePath(orgID, draftID, genID string) (string, error) {
	// The Karma desk org has a fixed id (validOrgID); draft and file ids are generated.
	if !validOrgID(orgID) {
		return "", fmt.Errorf("platform: invalid workbench artefact id %q", orgID)
	}
	for _, id := range []string{draftID, genID} {
		if !validID(id) {
			return "", fmt.Errorf("platform: invalid workbench artefact id %q", id)
		}
	}
	return filepath.Join(filepath.Clean(s.cfg.DataDir), "workbench", orgID, draftID, genID+".xlsx"), nil
}

// POST /workbench/drafts/{id}/generate {version}: fills the owner's template
// with a saved version. Blocked while a required field is missing or invalid.
func (s *Server) handleWBGenerateDraft(w http.ResponseWriter, r *http.Request, p params, a *authCtx) *apiError {
	d, f, eng, e := s.wbScopedDraft(a, p["id"])
	if e != nil {
		return e
	}
	if len(d.Versions) == 0 {
		return errf(http.StatusConflict, "not_saved", "save the return first: a file is generated from a saved version")
	}
	ver := d.Versions[len(d.Versions)-1]
	data, err := s.wbLoadData(a.Org.ID, f, d.LocationID, d.Period)
	if err != nil {
		return repoErr(err)
	}
	_, why, _ := wbComputePrefill(f, data)
	val := wbValidate(f, ver.Values, ver.Tables, why)
	if !val.Complete {
		return &apiError{Status: http.StatusUnprocessableEntity, Code: "incomplete", Msg: fmt.Sprintf("%d required fields are missing and %d values need correcting", len(val.Missing), len(val.Errors)),
			Extra: map[string]any{"validation": val}}
	}
	ctx, cancel := context.WithTimeout(r.Context(), 90*time.Second)
	defer cancel()
	out, tsha, err := eng.FillWorkbench(ctx, f.ID, ver.Values, ver.Tables, s.now())
	if err != nil {
		return errf(http.StatusInternalServerError, "generation_failed", "the return could not be generated: %s", truncate(err.Error(), 300))
	}
	gen := WorkbenchGeneration{ID: newID("wbg_"), Version: ver.N, SHA256: sha256Hex(out), Size: len(out), CreatedAt: s.now(), CreatedBy: a.User.ID, Template: tsha}
	gen.Name = wbFileNameRe.ReplaceAllString(fmt.Sprintf("%s_%s_%s_v%d.xlsx", f.ID, strings.ReplaceAll(data.loc.Name, " ", "-"), d.Period, ver.N), "")
	path, err := s.wbFilePath(a.Org.ID, d.ID, gen.ID)
	if err != nil {
		return storageErr(err)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return storageErr(err)
	}
	if err := writeFileAtomic(path, out); err != nil {
		return storageErr(err)
	}
	got, err := s.repo.UpdateDraft(a.Org.ID, d.ID, func(x *WorkbenchDraft) error {
		if len(x.Generations) >= 50 {
			x.Generations = x.Generations[1:]
		}
		x.Generations = append(x.Generations, gen)
		x.UpdatedAt = s.now()
		return nil
	})
	if err != nil {
		return svcAPIErr(err)
	}
	v, err := s.wbDraftView(a, f, got)
	if err != nil {
		return repoErr(err)
	}
	v["generated"] = map[string]any{"id": gen.ID, "name": gen.Name, "sha256": gen.SHA256, "version": gen.Version,
		"download_url": apiPrefix + "/workbench/drafts/" + d.ID + "/files/" + gen.ID}
	writeJSON(w, http.StatusOK, v)
	return nil
}

// GET /workbench/drafts/{id}/files/{gen}: charged like a return file, once per generation.
func (s *Server) handleWBDraftFile(w http.ResponseWriter, r *http.Request, p params, a *authCtx) *apiError {
	d, _, _, e := s.wbScopedDraft(a, p["id"])
	if e != nil {
		return e
	}
	var gen *WorkbenchGeneration
	for i := range d.Generations {
		if d.Generations[i].ID == p["gen"] {
			gen = &d.Generations[i]
		}
	}
	if gen == nil {
		return errNotFoundAPI
	}
	path, err := s.wbFilePath(a.Org.ID, d.ID, gen.ID)
	if err != nil {
		return errNotFoundAPI
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return errNotFoundAPI
	}
	if sha256Hex(data) != gen.SHA256 {
		return errf(http.StatusInternalServerError, "integrity", "stored return file failed its integrity check")
	}
	if e := s.requireApprovedWorkbenchDownload(a, d); e != nil { // item 3: downloads gated on approval
		return e
	}
	if e := s.chargeDownload(a, gen.ID); e != nil {
		return e
	}
	w.Header().Set("Content-Type", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, gen.Name))
	w.Header().Set("X-Content-SHA256", gen.SHA256)
	w.Header().Set("X-Records-Note", workbenchLabel)
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(data)
	return nil
}
