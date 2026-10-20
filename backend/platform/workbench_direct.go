// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

// Direct entry in the workbench: any return of the universe can be prepared
// as a form with exactly its fields, without calculation. Returns that have
// an owner template are filled into it; the others are generated as a
// two-column return sheet (field and value, then each table), text cells only.

import (
	"fmt"
	"strings"
)

// wbFormFor resolves a workbench form id: an owner template, or a universe
// return (tpl:, gen:, rm: ids) shown as a generated form.
func (s *Server) wbFormFor(id string) (wbForm, bool) {
	_, forms, _, e := s.wbEngine()
	if e == nil {
		if f, ok := forms[id]; ok {
			return f, true
		}
		if strings.HasPrefix(id, "tpl:") {
			f, ok := forms[strings.TrimPrefix(id, "tpl:")]
			return f, ok
		}
	}
	_, by := s.rdUniverse()
	r, ok := by[id]
	if !ok || r.Template != "" {
		return wbForm{}, false
	}
	return wbForm{ID: r.ID, Supported: true, Form: r.Form, Title: r.Name, Frequency: r.Frequency, FiledBy: r.FiledBy, Reference: r.Act,
		Due: r.Due, Mode: r.Mode, Fields: r.Fields, Tables: r.Tables}, true
}

// wbPathFor checks the requested path against the return's declared paths.
// Derived entry of a generated return file happens on its calendar item.
func (s *Server) wbPathFor(id, path string) (string, string) {
	_, by := s.rdUniverse()
	key := id
	if !strings.Contains(id, ":") {
		key = "tpl:" + id
	}
	r, ok := by[key]
	if path == "" {
		if ok && r.Template != "" && contains(r.Paths, "derived") {
			return "derived", ""
		}
		return "direct", ""
	}
	if path != "derived" && path != "direct" {
		return "", "Choose derived or direct."
	}
	if !ok || !contains(r.Paths, path) {
		return "", "This return does not support the " + path + " path."
	}
	if path == "derived" && r.Template == "" {
		return "", "Generate this return from its calendar item (derived from your data); the workbench offers direct entry."
	}
	return path, ""
}

// wbDraftPath is a draft's path; drafts made before paths existed are derived.
func wbDraftPath(d WorkbenchDraft) string {
	if d.Path == "" {
		return "derived"
	}
	return d.Path
}

// wbGenericXLSX writes a return without an owner template.
func wbGenericXLSX(f wbForm, data *wbData, period string, ver WorkbenchVersion) ([]byte, error) {
	rows := [][]string{{f.Title}, {f.Form + " · " + f.Reference}, {"Establishment: " + data.loc.Name + ", " + data.loc.State + " · period " + period}, {workbenchLabel}, {}, {"Field", "Value"}}
	for _, x := range f.Fields {
		rows = append(rows, []string{x.Label, ver.Values[x.ID]})
	}
	for _, t := range f.Tables {
		rows = append(rows, []string{}, []string{t.Title})
		head := []string{}
		for _, c := range t.Columns {
			head = append(head, c.Label)
		}
		rows = append(rows, head)
		for i, r := range ver.Tables[t.ID] {
			line := make([]string, len(t.Columns))
			for j := range t.Columns {
				if j < len(r) {
					line[j] = r[j]
				}
			}
			if t.Columns[0].Kind == "serial" && line[0] == "" {
				line[0] = fmt.Sprint(i + 1)
			}
			rows = append(rows, line)
		}
	}
	b, err := writeXLSX([]xlsxSheet{{Name: "Return", Rows: rows, Widths: []float64{48, 40}, Bold: 1}})
	if err != nil {
		return nil, fmt.Errorf("write generic return %s: %w", f.ID, err)
	}
	return b, nil
}
