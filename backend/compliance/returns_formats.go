// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package compliance

import (
	_ "embed"
	"encoding/json"
	"fmt"
)

// Prescribed return formats transcribed from the notified rules
// (tools/returns_formats/build_formats.py) in the returns form editor's
// structure. Each stays researched_unverified until a person verifies it in
// the editor; the source of every definition is recorded with its hash.

//go:embed returns_formats.v1.json
var returnsFormatsJSON []byte

// FormatSource is a document a return format was transcribed from.
type FormatSource struct {
	Title     string `json:"title"`
	URL       string `json:"url"`
	Publisher string `json:"publisher"`
	Retrieved string `json:"retrieved"`
	SHA256    string `json:"sha256"`
}

// ResearchedReturnFormat is one prescribed format and the returns it serves:
// returns of ActCode in State ("" = central / all-India rows) whose form
// number (rdFormCore) is one of Forms ("" = a row without a form number).
type ResearchedReturnFormat struct {
	ID      string          `json:"id"`
	ActCode string          `json:"act_code"`
	State   string          `json:"state"`
	Forms   []string        `json:"forms"`
	Regime  string          `json:"regime"`
	Rule    string          `json:"rule"`
	Source  string          `json:"source"`
	Note    string          `json:"note"`
	Spec    json.RawMessage `json:"spec"`
}

// OnlineReturnFile describes the upload file a filing portal needs.
type OnlineReturnFile struct {
	Return  string `json:"return"`
	ActCode string `json:"act_code"`
	Portal  string `json:"portal"`
	File    string `json:"file"`
	Layout  string `json:"layout"`
	BuiltBy string `json:"built_by"`
}

// FormatNotObtained records returns whose prescribed format was not obtained.
type FormatNotObtained struct {
	Scope  string   `json:"scope"`
	Reason string   `json:"reason"`
	Tried  []string `json:"tried"`
}

type returnFormatsDoc struct {
	Schema      string                   `json:"schema"`
	Status      string                   `json:"status"`
	Sources     map[string]FormatSource  `json:"sources"`
	Formats     []ResearchedReturnFormat `json:"formats"`
	OnlineFiles []OnlineReturnFile       `json:"online_files"`
	NotObtained []FormatNotObtained      `json:"not_obtained"`
}

var returnFormats = func() *returnFormatsDoc {
	var d returnFormatsDoc
	if err := json.Unmarshal(returnsFormatsJSON, &d); err != nil {
		panic("compliance: returns_formats.v1.json: " + err.Error())
	}
	for _, f := range d.Formats {
		if _, ok := d.Sources[f.Source]; !ok {
			panic(fmt.Sprintf("compliance: return format %s cites unknown source %s", f.ID, f.Source))
		}
	}
	return &d
}()

// ReturnFormats returns the researched formats, their sources, the online
// upload files and the formats not obtained.
func ReturnFormats() ([]ResearchedReturnFormat, map[string]FormatSource, []OnlineReturnFile, []FormatNotObtained) {
	return returnFormats.Formats, returnFormats.Sources, returnFormats.OnlineFiles, returnFormats.NotObtained
}
