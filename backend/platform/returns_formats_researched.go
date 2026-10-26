// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

// Prescribed return formats transcribed from the notified rules
// (compliance.ReturnFormats, workstream R) are laid over the universe returns
// that only have a generic form. They stay researched_unverified: the
// returns form editor's verification (maker and checker) is still needed
// before a return counts as verified.

import (
	"encoding/json"
	"strings"

	"interim-registers/compliance"
)

// rdFormStatus classifies the form a return is prepared with.
func rdFormStatus(r RDReturn) string {
	switch {
	case r.Verified:
		return "verified"
	case r.FormStatus != "":
		return r.FormStatus
	case r.Generator != "":
		return "generator"
	case r.Template != "":
		return "owner_template"
	case r.GenericForm:
		return "generic"
	}
	return "owner_fields"
}

// rdResearchedFor finds the researched format for a return, if any.
func rdResearchedFor(r RDReturn, formats []compliance.ResearchedReturnFormat) (compliance.ResearchedReturnFormat, bool) {
	core := rdFormCore(r.Form)
	if r.Form == "-" {
		core = ""
	}
	for _, f := range formats {
		if f.ActCode != r.ActCode || f.State != r.State {
			continue
		}
		for _, x := range f.Forms {
			if rdNorm(x) == core {
				return f, true
			}
		}
	}
	return compliance.ResearchedReturnFormat{}, false
}

// rdApplyResearched gives the returns without their own form (no generator,
// no owner template) the researched prescribed format.
func rdApplyResearched(list []RDReturn) []RDReturn {
	formats, sources, _, _ := compliance.ReturnFormats()
	for i, r := range list {
		if r.Generator != "" || r.Template != "" || r.Verified {
			continue
		}
		f, ok := rdResearchedFor(r, formats)
		if !ok {
			continue
		}
		var sp RFSpec
		if json.Unmarshal(f.Spec, &sp) != nil {
			continue
		}
		e := rfErrs{}
		rfValidateFields(e, sp)
		if len(e) > 0 {
			continue // a definition the editor would refuse is not applied
		}
		x := rfApply(r, sp, 0)
		// The return keeps its name and form number (its identity on the desk
		// and in deduplication); the prescribed form is named in the layout
		// title and the provenance.
		x.Name, x.Form = r.Name, r.Form
		src := sources[f.Source]
		x.Verified, x.GenericForm, x.FormStatus = false, false, "researched_unverified"
		x.Provenance = "prescribed format " + sp.Form + " transcribed from " + f.Rule + " (" + src.Title + "; " + src.URL + ", retrieved " + src.Retrieved +
			", sha256 " + src.SHA256 + "); researched, unverified until checked in the returns form editor"
		if f.Note != "" {
			x.Provenance += ". " + strings.TrimSuffix(f.Note, ".") + "."
		}
		x.Sources = append(x.Sources, RDPortal{Name: src.Title, URL: src.URL})
		list[i] = x
	}
	return list
}
