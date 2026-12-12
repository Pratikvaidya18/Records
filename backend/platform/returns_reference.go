// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

// The owner's returns reference (RETURNS_MASTER 134 returns with due-date
// formula and penalty, RETURNS_LOGIC with required fields and calculation
// logic, PanIndia filing checklists), injected through the return generator
// (returnsout.ReturnsReference). Shown beside calendar items and in the
// workbench as owner_supplied_unverified reference: it never sets a due
// date or fills a field by itself.

import (
	"bytes"
	"encoding/json"
	"net/http"
	"sort"
	"strings"
	"sync"

	"interim-registers/workforce"
)

type rrDoc struct {
	Version     string              `json:"version"`
	Provenance  string              `json:"provenance"`
	Sources     []map[string]string `json:"sources"`
	Master      []map[string]any    `json:"returns_master"`
	Logic       []map[string]any    `json:"returns_logic"`
	Checklist   []map[string]any    `json:"filing_checklist"`
	CentralActs []map[string]any    `json:"central_act_returns"`
}

var rrCache struct {
	mu  sync.Mutex
	src []byte
	doc *rrDoc
}

func (s *Server) rrReference() *rrDoc {
	g, ok := s.retgen.(interface{ ReturnsReference() []byte })
	if !ok || g == nil {
		return nil
	}
	src := g.ReturnsReference()
	rrCache.mu.Lock()
	defer rrCache.mu.Unlock()
	if rrCache.doc == nil || !bytes.Equal(rrCache.src, src) {
		var d rrDoc
		if json.Unmarshal(src, &d) != nil {
			return nil
		}
		rrCache.src, rrCache.doc = src, &d
	}
	return rrCache.doc
}

func rrStr(m map[string]any, k string) string { v, _ := m[k].(string); return v }

func rrHasForm(m map[string]any, id string) bool {
	l, _ := m["workbench_forms"].([]any)
	for _, x := range l {
		if x == id {
			return true
		}
	}
	return false
}

// rwReferenceFor lists the owner's reference rows for a calendar item: same
// act, and the item's state or "Common".
func (s *Server) rwReferenceFor(it workforce.ReturnDue) map[string]any {
	d := s.rrReference()
	if d == nil {
		return nil
	}
	act := it.ActCode
	if act == "code_oshwc" || act == "multiple" {
		act = "code_ss"
	}
	var master, logic, checklist []map[string]any
	for _, m := range d.Master {
		sameAct := rrStr(m, "act_key") == act || strings.Contains(strings.ToLower(rrStr(m, "applicable_act")), strings.ToLower(it.ActCode))
		sameState := rrStr(m, "state_scope") == "Common" || rrStr(m, "state_scope") == "Central" || rrStr(m, "state_scope") == it.State
		if sameAct && sameState && len(master) < 4 {
			master = append(master, m)
		}
	}
	// Prefer the row for this state, so a Code form is not hidden behind a Common row.
	sort.SliceStable(master, func(i, j int) bool {
		return rrStr(master[i], "state_scope") == it.State && rrStr(master[j], "state_scope") != it.State
	})
	for _, m := range d.Logic {
		if rrStr(m, "act_key") == act && len(logic) < 2 {
			logic = append(logic, m)
		}
	}
	for _, m := range d.Checklist {
		if rrStr(m, "act_key") == act && len(checklist) < 2 {
			checklist = append(checklist, m)
		}
	}
	if len(master)+len(logic)+len(checklist) == 0 {
		return nil
	}
	return map[string]any{"provenance": d.Provenance, "sources": d.Sources, "master": master, "logic": logic, "checklist": checklist,
		"note": "The owner's returns research (Engine Repository and PanIndia Returns Universe), not verified against official text by Records. Due dates in the calendar come only from the sourced rules shown on the item."}
}

// rwMasterWorkbenchForms names the supported workbench forms the owner's
// reference gives for a calendar item that came from the returns master. The
// item's obligation is the row's return name plus its form id, and its act is
// the row's act, so the row is found by both. Nothing is inferred beyond the
// owner's own workbench_forms column.
func (s *Server) rwMasterWorkbenchForms(it workforce.ReturnDue, supported map[string]bool) []string {
	out := []string{}
	d := s.rrReference()
	if d == nil {
		return out
	}
	for _, m := range d.Master {
		name := rrStr(m, "return_name")
		if f := rrStr(m, "form_id"); f != "" && f != "-" {
			name += " (" + f + ")"
		}
		if name != it.Obligation || rrStr(m, "applicable_act") != it.ActCode {
			continue
		}
		if sc := rrStr(m, "state_scope"); sc != "Common" && sc != "Central" && sc != "(all states)" && !strings.EqualFold(sc, it.State) {
			continue
		}
		l, _ := m["workbench_forms"].([]any)
		for _, x := range l {
			if id, _ := x.(string); id != "" && supported[id] && !rrContains(out, id) {
				out = append(out, id)
			}
		}
	}
	return out
}

func rrContains(l []string, v string) bool {
	for _, x := range l {
		if x == v {
			return true
		}
	}
	return false
}

// wbReferenceFor lists the owner's reference rows that name a workbench form.
func (s *Server) wbReferenceFor(formID string) map[string]any {
	d := s.rrReference()
	if d == nil {
		return nil
	}
	var master, logic []map[string]any
	for _, m := range d.Master {
		if rrHasForm(m, formID) && len(master) < 6 {
			master = append(master, m)
		}
	}
	for _, m := range d.Logic {
		if rrHasForm(m, formID) {
			logic = append(logic, m)
		}
	}
	if len(master)+len(logic) == 0 {
		return nil
	}
	return map[string]any{"provenance": d.Provenance, "sources": d.Sources, "master": master, "logic": logic,
		"note": "Owner's reference for this return (due-date formula, penalty, data needed and calculation logic); owner_supplied_unverified. Where the owner's form number differs from the template's, the template's printed form is what is filled."}
}

// GET /workbench/reference?q=&state=&act= — the owner's returns universe.
func (s *Server) handleWBReference(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	d := s.rrReference()
	if d == nil {
		return errf(http.StatusNotImplemented, "reference_unavailable", "the owner's returns reference is not available in this build")
	}
	q := r.URL.Query()
	text := strings.ToLower(strings.TrimSpace(q.Get("q")))
	items := []map[string]any{}
	for _, m := range d.Master {
		if st := q.Get("state"); st != "" && rrStr(m, "state_scope") != st && rrStr(m, "state_scope") != "Common" {
			continue
		}
		if act := q.Get("act"); act != "" && rrStr(m, "act_key") != act {
			continue
		}
		if text != "" && !strings.Contains(strings.ToLower(rrStr(m, "return_name")+" "+rrStr(m, "applicable_act")+" "+rrStr(m, "form_id")+" "+rrStr(m, "act_key")), text) {
			continue
		}
		items = append(items, m)
	}
	from, to, next, pe := svcPage(r, len(items))
	if pe != nil {
		return pe
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items[from:to], "next_cursor": next, "matched": len(items), "total": len(d.Master), "provenance": d.Provenance, "sources": d.Sources})
	return nil
}
