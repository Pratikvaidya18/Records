package platform

// Undo of a mapping change (records-product-gaps).
//
// Every PATCH /mapping/uploads/{id} that changes the file's data type, site
// tags, ignore flag, template or draft mapping first keeps the state it
// replaces (MappingSession.History, at most mappingHistoryMax). POST
// /mapping/uploads/{id}/undo puts the newest kept state back. A converted
// file cannot be undone: its dataset version already exists; map the next
// upload instead.

import (
	"net/http"
	"reflect"
	"sort"
	"strings"
)

const mappingHistoryMax = 20

func mappingSnapshotOf(ms MappingSession) MappingSnapshot {
	snap := MappingSnapshot{DataType: ms.DataType, TemplateID: ms.TemplateID, Ignored: ms.Ignored,
		SiteTags: append([]string(nil), ms.SiteTags...)}
	if ms.Draft != nil {
		d := *ms.Draft
		d.Mappings = copyStrMap(d.Mappings)
		d.Defaults = copyStrMap(d.Defaults)
		if d.Transforms != nil {
			t := make(map[string]MapTransform, len(d.Transforms))
			for k, v := range d.Transforms {
				t[k] = v
			}
			d.Transforms = t
		}
		snap.Draft = &d
	}
	return snap
}

func copyStrMap(m map[string]string) map[string]string {
	if m == nil {
		return nil
	}
	out := make(map[string]string, len(m))
	for k, v := range m {
		out[k] = v
	}
	return out
}

// mappingChangeSummary says in words what changed from before to after.
func mappingChangeSummary(before, after MappingSnapshot) string {
	var parts []string
	if before.DataType != after.DataType {
		parts = append(parts, "data type "+nonEmpty(before.DataType, "detected")+" → "+nonEmpty(after.DataType, "detected"))
	}
	if !reflect.DeepEqual(before.SiteTags, after.SiteTags) && !(len(before.SiteTags) == 0 && len(after.SiteTags) == 0) {
		parts = append(parts, "site tags")
	}
	if before.Ignored != after.Ignored {
		if after.Ignored {
			parts = append(parts, "ignored")
		} else {
			parts = append(parts, "no longer ignored")
		}
	}
	if before.TemplateID != after.TemplateID {
		parts = append(parts, "template")
	}
	var bm, am map[string]string
	if before.Draft != nil {
		bm = before.Draft.Mappings
	}
	if after.Draft != nil {
		am = after.Draft.Mappings
	}
	var cols []string
	for k, v := range am {
		if bm[k] != v {
			cols = append(cols, k)
		}
	}
	for k := range bm {
		if _, ok := am[k]; !ok {
			cols = append(cols, k)
		}
	}
	sort.Strings(cols)
	if len(cols) > 0 {
		show := cols
		if len(show) > 4 {
			show = show[:4]
		}
		txt := "mapping of " + strings.Join(show, ", ")
		if len(cols) > 4 {
			txt += " and " + itoa(len(cols)-4) + " more"
		}
		parts = append(parts, txt)
	} else if before.Draft != nil && after.Draft != nil && (!reflect.DeepEqual(before.Draft.Defaults, after.Draft.Defaults) ||
		!reflect.DeepEqual(before.Draft.Transforms, after.Draft.Transforms)) {
		parts = append(parts, "defaults or transforms")
	}
	return strings.Join(parts, "; ")
}

// pushMappingHistory keeps before when the session changed.
func (s *Server) pushMappingHistory(ms *MappingSession, before MappingSnapshot, by string) {
	sum := mappingChangeSummary(before, mappingSnapshotOf(*ms))
	if sum == "" {
		return
	}
	before.ChangedBy, before.ChangedAt, before.Summary = by, s.now(), sum
	ms.History = append(ms.History, before)
	if len(ms.History) > mappingHistoryMax {
		ms.History = ms.History[len(ms.History)-mappingHistoryMax:]
	}
}

func (s *Server) mappingHistoryView(ms MappingSession, names map[string]string) []map[string]any {
	out := []map[string]any{}
	for i := len(ms.History) - 1; i >= 0; i-- {
		h := ms.History[i]
		out = append(out, map[string]any{"step": i + 1, "summary": h.Summary, "changed_by_name": names[h.ChangedBy], "changed_at": h.ChangedAt})
	}
	return out
}

func (s *Server) handleMappingHistory(w http.ResponseWriter, r *http.Request, p params, a *authCtx) *apiError {
	ms, e := s.mappingSessionFor(a, p["id"])
	if e != nil {
		return e
	}
	writeJSON(w, http.StatusOK, map[string]any{"id": ms.ID, "changes": s.mappingHistoryView(ms, s.memberNames(a.Org.ID)),
		"can_undo": len(ms.History) > 0 && ms.DatasetID == ""})
	return nil
}

func (s *Server) handleMappingUndo(w http.ResponseWriter, r *http.Request, p params, a *authCtx) *apiError {
	ms, e := s.mappingSessionFor(a, p["id"])
	if e != nil {
		return e
	}
	if ms.DatasetID != "" {
		return errf(http.StatusConflict, "already_converted", "this file is already a dataset version; map the next upload instead")
	}
	if len(ms.History) == 0 {
		return errf(http.StatusConflict, "nothing_to_undo", "no saved change to undo on this file")
	}
	last := ms.History[len(ms.History)-1]
	ms.History = ms.History[:len(ms.History)-1]
	ms.DataType, ms.TemplateID, ms.Ignored, ms.SiteTags, ms.Draft = last.DataType, last.TemplateID, last.Ignored, last.SiteTags, last.Draft
	if err := s.repo.PutMappingSession(ms); err != nil {
		return repoErr(err)
	}
	row := s.intakeRow(a, ms)
	row["undone"] = last.Summary
	row["changes"] = s.mappingHistoryView(ms, s.memberNames(a.Org.ID))
	writeJSON(w, http.StatusOK, row)
	return nil
}

// nonEmpty returns v, or d when v is blank.
func nonEmpty(v, d string) string {
	if strings.TrimSpace(v) == "" {
		return d
	}
	return v
}
