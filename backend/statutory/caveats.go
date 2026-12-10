// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package statutory

import (
	"regexp"
	"strings"
)

// Registers print only the statutory form and the establishment's data. The
// format library's source-verification labels ("Official source verified",
// "Karma format - not yet verified vs official", "DRAFT rules (3rd-party
// gazette copy) - not in force", "Status: <one of these>" and the like) are internal
// provenance, kept in the catalogue and the manifest but not printed on the
// register. The applicability text ("Draft rules - not in force", "Code from
// 21-11-2025; state rules: draft") is legal status and stays printed.
// The library's own origin labels ("Source: Karma format library", "Ref: Karma
// Labour Code format (...)", "Ref: Karma format (template_library_v3)") are
// tool labels of the same kind and are not printed either; an official "Ref:"
// to a rule or Gazette stays. xlsx_fill.py applies the same list to Karma Pack workbooks (PROVENANCE).
var provenanceSegment = regexp.MustCompile(`(?i)^(official source verified|official source \(ocr text\) - verify|official gazette \(.+\)|gazette copy \(.+\)|draft rules \(.+\) - not in force|karma format - not yet verified( vs official| against official source)?|source: *karma format library|ref: *karma (labour code )?format( \(.+\))?|status: *(karma format|official|draft rules|gazette).*)$`)

// originLabelText matches the library's origin label on its own, wherever it
// is printed: the subtitle "Karma Labour Code format (Code on ...)" under a
// register title and the notice footer "Text: Karma format of prescribed
// particulars ..." (with or without the "Ref:" prefix). An official "Ref:" to a
// rule or Gazette, and a notice body's Source line, do not match.
var originLabelText = regexp.MustCompile(`(?i)((ref|text|source|status)\s*:\s*)?karma (labour code )?format (\([^)]*\)|of prescribed particulars.*)`)

func isOriginLabel(s string) bool {
	t := strings.TrimSpace(s)
	return t != "" && originLabelText.MatchString(t) && originLabelText.FindString(t) == t
}

// printedTitleLines drops origin-label lines from the title block (subtitles),
// keeping the form code, title and statutory "Under:" line.
func printedTitleLines(lines []string) []string {
	if lines == nil {
		return nil
	}
	out := make([]string, 0, len(lines))
	for _, l := range lines {
		if !isOriginLabel(l) {
			out = append(out, l)
		}
	}
	return out
}

var pipeSep = regexp.MustCompile(`\s+\|\s+`)

// printedFooterLine removes provenance segments from one footer line:
// " · "-separated parts and " | "-separated fields. A line that is only
// provenance becomes "".
func printedFooterLine(s string) string {
	var keep []string
	for _, part := range strings.Split(s, " · ") {
		var fields []string
		for _, f := range pipeSep.Split(part, -1) {
			if !provenanceSegment.MatchString(strings.TrimSpace(f)) {
				fields = append(fields, f)
			}
		}
		if p := strings.Join(fields, " | "); strings.TrimSpace(p) != "" {
			if len(fields) == len(pipeSep.Split(part, -1)) {
				p = part // unchanged: keep the original spacing
			}
			keep = append(keep, p)
		}
	}
	return strings.Join(keep, " · ")
}

// printedFooterLines is printedFooterLine for every line, dropping lines that
// become empty. It returns a new slice (the catalogue entry is shared).
func printedFooterLines(lines []string) []string {
	if lines == nil {
		return nil
	}
	out := make([]string, 0, len(lines))
	for _, l := range lines {
		if p := printedFooterLine(l); strings.TrimSpace(p) != "" {
			out = append(out, p)
		}
	}
	return out
}
