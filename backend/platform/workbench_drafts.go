// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

import (
	"encoding/json"
	"errors"
	"net/http"
	"sort"
	"strconv"
	"strings"
)

// current is the draft's latest values: the last saved version, else the prefill.
func (d WorkbenchDraft) wbCurrent() (map[string]string, map[string][][]string, int) {
	if n := len(d.Versions); n > 0 {
		v := d.Versions[n-1]
		return v.Values, v.Tables, v.N
	}
	vals := map[string]string{}
	for k, v := range d.Prefill {
		if !strings.HasPrefix(k, "table:") {
			vals[k] = v
		}
	}
	tables := map[string][][]string{}
	for k, v := range d.Prefill {
		if strings.HasPrefix(k, "table:") {
			var row []string
			_ = json.Unmarshal([]byte(v), &row)
			tables[strings.TrimPrefix(k, "table:")] = [][]string{row}
		}
	}
	return vals, tables, 0
}

func (s *Server) wbDraftView(a *authCtx, f wbForm, d WorkbenchDraft) (map[string]any, error) {
	data, err := s.wbLoadData(d.OrgID, f, d.LocationID, d.Period)
	if err != nil {
		return nil, err
	}
	pre, why, _ := wbComputePrefill(f, data)
	values, tables, n := d.wbCurrent()
	if values == nil {
		values = map[string]string{}
	}
	if tables == nil {
		tables = map[string][][]string{}
	}
	val := wbValidate(f, values, tables, why)
	prefillView := map[string]any{}
	for id, p := range pre {
		prefillView[id] = p
	}
	edited := []string{}
	for id, v := range values {
		if p, ok := d.Prefill[id]; ok && p != v {
			edited = append(edited, id)
		} else if !ok && v != "" {
			edited = append(edited, id)
		}
	}
	sort.Strings(edited)
	// Stale: the data the prefill came from changed (another dataset now
	// holds the period, or a value it gave differs).
	stale := []string{}
	for id, p := range pre {
		if old, ok := d.Prefill[id]; ok && old != p.Value {
			stale = append(stale, id)
		}
	}
	sort.Strings(stale)
	dsID := ""
	if data.ds != nil {
		dsID = data.ds.ID
	}
	versions := []map[string]any{}
	for i := len(d.Versions) - 1; i >= 0; i-- {
		x := d.Versions[i]
		versions = append(versions, map[string]any{"n": x.N, "saved_at": x.SavedAt, "saved_by": x.SavedName, "note": x.Note, "hash": x.Hash, "edited": len(x.Edited)})
	}
	gens := []map[string]any{}
	for i := len(d.Generations) - 1; i >= 0; i-- {
		g := d.Generations[i]
		gens = append(gens, map[string]any{"id": g.ID, "version": g.Version, "name": g.Name, "sha256": g.SHA256, "size": g.Size, "created_at": g.CreatedAt,
			"template_sha256": g.Template, "download_url": apiPrefix + "/workbench/drafts/" + d.ID + "/files/" + g.ID})
	}
	why2 := map[string]string{}
	for k, v := range why {
		why2[k] = v
	}
	// Fields Records has no data for at all: entered by hand, and marked so.
	hand := []string{}
	for _, fl := range f.Fields {
		if _, ok := pre[fl.ID]; !ok && why[fl.ID] == "" {
			hand = append(hand, fl.ID)
		}
	}
	return map[string]any{
		"id": d.ID, "form_id": f.ID, "form": wbFormSummary(f), "fields": f.Fields, "tables": f.Tables, "checks": f.Checks, "notes": f.Notes,
		"location_id": d.LocationID, "location_name": data.loc.Name, "state": data.loc.State, "period": d.Period, "period_label": wbPeriodLabel(f, d.Period),
		"months": data.months, "return_id": d.ReturnID,
		"values": values, "table_rows": tables, "version": n, "prefill": prefillView, "not_prefilled": why2, "hand_entered": hand, "edited": edited,
		"dataset": map[string]any{"id": dsID, "name": data.dsName(), "records": len(data.records)},
		"stale":   len(stale) > 0 || (d.PrefillFrom != "" && d.PrefillFrom != dsID), "stale_fields": stale,
		"validation": val, "versions": versions, "generations": gens,
		"can":   map[string]bool{"write": a.can("return.write"), "generate": a.can("output.create")},
		"label": workbenchLabel, "created_at": d.CreatedAt, "updated_at": d.UpdatedAt, "reference": s.wbReferenceFor(f.ID),
	}, nil
}

func wbFormSummary(f wbForm) map[string]any {
	req := 0
	for _, x := range f.Fields {
		if x.Required {
			req++
		}
	}
	return map[string]any{"id": f.ID, "form": f.Form, "title": f.Title, "frequency": f.Frequency, "filed_by": f.FiledBy, "pack_row": f.PackRow,
		"reference": f.Reference, "applicable": f.Applicable, "due": f.Due, "mode": f.Mode, "status": f.Status, "supported": f.Supported,
		"unsupported_reason": f.UnsupportedReason, "fields": len(f.Fields), "required": req, "tables": len(f.Tables),
		"calendar_year": wbCalendarYearForm(f)}
}

// ---------- handlers ----------

func (s *Server) handleWBWorkbenchForms(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	_, forms, order, e := s.wbEngine()
	if e != nil {
		return e
	}
	items := []map[string]any{}
	for _, id := range order {
		items = append(items, wbFormSummary(forms[id]))
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items, "label": workbenchLabel,
		"note": "Field labels are copied from the owner's templates (Karma Returns Pack). Generated files are prepared from your data for you to check, sign and file; Records does not file returns."})
	return nil
}

func (s *Server) handleWBListDrafts(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	_, forms, _, e := s.wbEngine()
	if e != nil {
		return e
	}
	list, err := s.repo.ListDrafts(a.Org.ID)
	if err != nil {
		return repoErr(err)
	}
	q := r.URL.Query()
	names := map[string]string{}
	if locs, err := s.repo.ListLocations(a.Org.ID); err == nil {
		for _, l := range locs {
			names[l.ID] = l.Name
		}
	}
	items := []map[string]any{}
	for _, d := range list {
		if !a.inScope(d.LocationID) {
			continue
		}
		if (q.Get("form") != "" && d.FormID != q.Get("form")) || (q.Get("location_id") != "" && d.LocationID != q.Get("location_id")) || (q.Get("period") != "" && d.Period != q.Get("period")) {
			continue
		}
		f := forms[d.FormID]
		_, _, n := d.wbCurrent()
		items = append(items, map[string]any{"id": d.ID, "form_id": d.FormID, "form": f.Form, "title": f.Title, "location_id": d.LocationID,
			"location_name": names[d.LocationID], "period": d.Period, "period_label": wbPeriodLabel(f, d.Period), "version": n,
			"generated": len(d.Generations) > 0, "updated_at": d.UpdatedAt})
	}
	from, to, next, pe := svcPage(r, len(items))
	if pe != nil {
		return pe
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items[from:to], "next_cursor": next, "total": len(items)})
	return nil
}

// POST /workbench/drafts {form_id, location_id, period, return_id}: opens the
// draft for that return, creating it (prefilled) when there is none.
func (s *Server) handleWBOpenDraft(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	_, forms, _, e := s.wbEngine()
	if e != nil {
		return e
	}
	var in struct {
		FormID     string `json:"form_id"`
		LocationID string `json:"location_id"`
		Period     string `json:"period"`
		ReturnID   string `json:"return_id"`
	}
	if e := decodeJSON(r, &in); e != nil {
		return e
	}
	f, ok := forms[in.FormID]
	fields := map[string]string{}
	if !ok {
		fields["form_id"] = "Choose a return form."
	} else if !f.Supported {
		return &apiError{Status: http.StatusUnprocessableEntity, Code: "format_not_supported", Msg: f.UnsupportedReason}
	}
	if ok {
		if msg := checkWBPeriod(f, in.Period); msg != "" {
			fields["period"] = msg
		}
	}
	if _, err := s.repo.Location(a.Org.ID, in.LocationID); err != nil || !a.inScope(in.LocationID) {
		fields["location_id"] = "Choose one of your locations."
	}
	if in.ReturnID != "" && (!strings.HasPrefix(in.ReturnID, "ret_") || len(in.ReturnID) != 24 || !isLowerHex(in.ReturnID[4:])) {
		fields["return_id"] = "Unknown return."
	}
	if len(fields) > 0 {
		return &apiError{Status: http.StatusUnprocessableEntity, Code: "validation_failed", Msg: "check the highlighted fields", Extra: map[string]any{"fields": fields}}
	}
	data, err := s.wbLoadData(a.Org.ID, f, in.LocationID, in.Period)
	if err != nil {
		return repoErr(err)
	}
	pre, _, rows := wbComputePrefill(f, data)
	now := s.now()
	d := WorkbenchDraft{ID: newID("wbd_"), OrgID: a.Org.ID, FormID: f.ID, LocationID: in.LocationID, Period: in.Period, ReturnID: in.ReturnID,
		Prefill: map[string]string{}, PrefillAt: now, CreatedBy: a.User.ID, CreatedAt: now, UpdatedAt: now, Versions: []WorkbenchVersion{}, Generations: []WorkbenchGeneration{}}
	for id, p := range pre {
		d.Prefill[id] = p.Value
	}
	for tid, row := range rows {
		b, _ := json.Marshal(row)
		d.Prefill["table:"+tid] = string(b)
	}
	if data.ds != nil {
		d.PrefillFrom = data.ds.ID
	}
	status := http.StatusCreated
	got, err := s.repo.PutDraft(d)
	if errors.Is(err, ErrConflict) {
		status = http.StatusOK
	} else if err != nil {
		return repoErr(err)
	}
	v, err := s.wbDraftView(a, f, got)
	if err != nil {
		return repoErr(err)
	}
	writeJSON(w, status, v)
	return nil
}

func (s *Server) wbScopedDraft(a *authCtx, id string) (WorkbenchDraft, wbForm, workbenchEngine, *apiError) {
	eng, forms, _, e := s.wbEngine()
	if e != nil {
		return WorkbenchDraft{}, wbForm{}, nil, e
	}
	d, err := s.repo.Draft(a.Org.ID, id)
	if err != nil || !a.inScope(d.LocationID) {
		return WorkbenchDraft{}, wbForm{}, nil, errNotFoundAPI
	}
	f, ok := forms[d.FormID]
	if !ok {
		return WorkbenchDraft{}, wbForm{}, nil, errf(http.StatusGone, "form_retired", "this return form is no longer in the workbench")
	}
	return d, f, eng, nil
}

func (s *Server) handleWBGetDraft(w http.ResponseWriter, r *http.Request, p params, a *authCtx) *apiError {
	d, f, _, e := s.wbScopedDraft(a, p["id"])
	if e != nil {
		return e
	}
	v, err := s.wbDraftView(a, f, d)
	if err != nil {
		return repoErr(err)
	}
	writeJSON(w, http.StatusOK, v)
	return nil
}

func (s *Server) handleWBDraftVersion(w http.ResponseWriter, r *http.Request, p params, a *authCtx) *apiError {
	d, _, _, e := s.wbScopedDraft(a, p["id"])
	if e != nil {
		return e
	}
	n, err := strconv.Atoi(p["n"])
	if err != nil || n < 1 || n > len(d.Versions) {
		return errNotFoundAPI
	}
	v := d.Versions[n-1]
	writeJSON(w, http.StatusOK, map[string]any{"n": v.N, "saved_at": v.SavedAt, "saved_by": v.SavedName, "note": v.Note, "values": v.Values, "table_rows": v.Tables, "hash": v.Hash, "edited": v.Edited})
	return nil
}

const maxDraftVersions = 100
