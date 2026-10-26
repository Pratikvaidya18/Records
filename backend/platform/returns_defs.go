// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

// Prescribed return form definitions (returnforms/*.json, format in
// returnforms/_format.v1.json). Each definition gives a universe return its
// own form in the returns-form-editor structure (fields, tables, bindings,
// calculations, printed layout, filing guide), its portal upload file and
// its standing: prescribed (checked against the notified form, with the
// source) or researched and not yet verified. A definition that does not
// validate is not used and is reported, never patched up.

import (
	"embed"
	"encoding/json"
	"fmt"
	"io/fs"
	"sort"
	"strings"
	"sync"
)

//go:embed all:returnforms
var rdDefsFS embed.FS

type RFSource struct {
	Citation  string `json:"citation"`
	URL       string `json:"url,omitempty"`
	CheckedOn string `json:"checked_on,omitempty"`
}

type RFMissing struct {
	Field string `json:"field"`
	Fact  string `json:"fact"`
	Why   string `json:"why"`
}

type RFMatch struct {
	State     string `json:"state"`
	ActCode   string `json:"act_code"`
	Form      string `json:"form"`
	Frequency string `json:"frequency"`
}

// ReturnFormDef is one return's prescribed form definition.
type ReturnFormDef struct {
	ReturnID string      `json:"return_id,omitempty"`
	Match    *RFMatch    `json:"match,omitempty"`
	Status   string      `json:"status"` // prescribed | researched_unverified
	Source   RFSource    `json:"source"`
	Spec     RFSpec      `json:"spec"`
	Upload   *RFUpload   `json:"upload,omitempty"`
	Missing  []RFMissing `json:"missing_fields,omitempty"`
	File     string      `json:"-"`
}

// Form statuses shown on the returns desk.
const (
	rfStatusPrescribed = "prescribed"
	rfStatusResearched = "researched_unverified"
	rfStatusGeneric    = "generic"
)

var rdDefsCache struct {
	once   sync.Once
	defs   []ReturnFormDef
	errors []string
}

// rdLoadDefs reads the definitions in fsys (the embedded directory, or a
// test directory).
func rdLoadDefs(fsys fs.FS, dir string) ([]ReturnFormDef, []string) {
	var defs []ReturnFormDef
	var errs []string
	entries, err := fs.ReadDir(fsys, dir)
	if err != nil {
		return nil, []string{fmt.Sprintf("read %s: %v", dir, err)}
	}
	for _, e := range entries {
		if e.IsDir() || strings.HasPrefix(e.Name(), "_") || !strings.HasSuffix(e.Name(), ".json") {
			continue
		}
		b, err := fs.ReadFile(fsys, dir+"/"+e.Name())
		if err != nil {
			errs = append(errs, fmt.Sprintf("%s: %v", e.Name(), err))
			continue
		}
		var f struct {
			Definitions []ReturnFormDef `json:"definitions"`
		}
		dec := json.NewDecoder(strings.NewReader(string(b)))
		dec.DisallowUnknownFields()
		if err := dec.Decode(&f); err != nil {
			errs = append(errs, fmt.Sprintf("%s: %v", e.Name(), err))
			continue
		}
		for i := range f.Definitions {
			f.Definitions[i].File = e.Name()
			defs = append(defs, f.Definitions[i])
		}
	}
	return defs, errs
}

func (s *Server) rdDefs() ([]ReturnFormDef, []string) {
	rdDefsCache.once.Do(func() { rdDefsCache.defs, rdDefsCache.errors = rdLoadDefs(rdDefsFS, "returnforms") })
	return rdDefsCache.defs, rdDefsCache.errors
}

// rdDefTarget finds the universe return a definition is for.
func rdDefTarget(d ReturnFormDef, list []RDReturn, idx map[string]int) (int, bool) {
	if d.ReturnID != "" {
		i, ok := idx[d.ReturnID]
		return i, ok
	}
	if d.Match == nil {
		return 0, false
	}
	want := rdDedupKeys(d.Match.State, d.Match.ActCode, d.Match.Form, "", d.Match.Frequency)
	for i, r := range list {
		for _, k := range rdDedupKeys(r.State, r.ActCode, r.Form, "", r.Frequency) {
			if len(want) > 0 && k == want[0] {
				return i, true
			}
		}
	}
	return 0, false
}

// rdValidateDef checks a definition against its return.
func rdValidateDef(d ReturnFormDef, base RDReturn) []string {
	var errs []string
	if d.Status != rfStatusPrescribed && d.Status != rfStatusResearched {
		errs = append(errs, "status must be prescribed or researched_unverified")
	}
	if d.Status == rfStatusPrescribed && (len(strings.TrimSpace(d.Source.Citation)) < 5 || !validDate(d.Source.CheckedOn)) {
		errs = append(errs, "a prescribed form needs the source citation and the date it was checked")
	}
	sp := d.Spec
	rfNormalise(&sp)
	for k, v := range rfValidate(sp, base) {
		errs = append(errs, k+": "+v)
	}
	if d.Upload != nil {
		errs = append(errs, rfValidateUpload(*d.Upload, sp)...)
	}
	sort.Strings(errs)
	return errs
}

// rdApplyDefs lays the valid definitions over the universe and returns the
// problems of the others.
func (s *Server) rdApplyDefs(list []RDReturn, defs []ReturnFormDef) ([]RDReturn, []string) {
	idx := map[string]int{}
	for i, r := range list {
		idx[r.ID] = i
	}
	var problems []string
	for _, d := range defs {
		i, ok := rdDefTarget(d, list, idx)
		if !ok {
			problems = append(problems, fmt.Sprintf("%s: no universe return for %s%v", d.File, d.ReturnID, d.Match))
			continue
		}
		if errs := rdValidateDef(d, list[i]); len(errs) > 0 {
			problems = append(problems, fmt.Sprintf("%s: %s: %s", d.File, list[i].ID, strings.Join(errs, "; ")))
			continue
		}
		sp := d.Spec
		rfNormalise(&sp)
		r := rfApply(list[i], sp, 0)
		r.FormStatus, r.FormSource, r.Upload, r.MissingFacts = d.Status, d.Source, d.Upload, d.Missing
		if d.Status == rfStatusPrescribed {
			r.GenericForm = false
		}
		list[i] = r
	}
	return list, problems
}

// rdFormStatus is the desk's status of a return's format.
func rdFormStatus(r RDReturn) string {
	switch {
	case r.FormStatus != "":
		return r.FormStatus
	case r.Verified:
		return rfStatusPrescribed
	case r.GenericForm:
		return rfStatusGeneric
	}
	return rfStatusResearched
}
