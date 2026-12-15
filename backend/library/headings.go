// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package library

import (
	"regexp"
	"strings"

	"interim-registers/workforce"
)

// Column headings that are not the form's own words.
//
// Several Karma pack sheets lost their column table to OCR or to a spreadsheet
// export: the headings read "Column1", "Column2" ..., or are garbled text
// (".oN .lS", "krameR", "Name of employes... Ee RT"). A register printed with
// such headings is not the official form. SuspectHeading finds them; the
// catalogue either carries the real headings from the Gazette (tools/catalogue/
// retest_headings.py) or marks the format HeadingsUnverified so it is refused
// instead of printed (statutory.buildModel, platform.renderItem).

var (
	placeholderHeadingRe = regexp.MustCompile("(?i)^column\\s*[0-9]+$")
	reversedLeadRe       = regexp.MustCompile("^\\.[A-Za-z]")
	reversedCaseRe       = regexp.MustCompile("\\b[a-z]{3,}[A-Z]\\b")
	ellipsisTailRe       = regexp.MustCompile("\\.{3,}\\s*(\\S.*)$")
	tailTokenRe          = regexp.MustCompile("[A-Za-z0-9]+")
	headingTokenRe       = regexp.MustCompile("[A-Za-z]+(?:['\u2019][A-Za-z]+)?")
	parenRe              = regexp.MustCompile("\\([^)]*\\)?")
)

// shortWords are the one- and two-letter words and abbreviations that occur in
// genuine statutory headings.
var shortWords = map[string]bool{
	"a": true, "i": true, "of": true, "to": true, "no": true, "in": true, "on": true, "by": true, "or": true, "if": true, "is": true,
	"at": true, "as": true, "be": true, "an": true, "sl": true, "dt": true, "do": true, "it": true, "we": true, "he": true, "id": true,
	"ot": true, "pf": true, "da": true, "hq": true, "us": true, "up": true, "mr": true, "ms": true, "es": true, "sr": true, "pt": true,
	"hr": true, "tn": true, "ph": true, "rs": true, "kg": true, "am": true, "pm": true, "sc": true, "st": true, "mw": true, "my": true,
	"so": true, "ii": true, "iv": true, "vi": true, "ix": true, "xi": true, "xv": true, "xx": true, "mm": true, "ip": true, "uk": true,
	"ex": true, "re": true, "vs": true, "ie": true, "eg": true, "pp": true, "nd": true, "rd": true, "th": true,
}

// SuspectHeading returns why a column heading is a placeholder or OCR garbage,
// or "" when it reads as the form's own words.
func SuspectHeading(label string) string {
	s := strings.TrimSpace(strings.Join(strings.Fields(strings.ReplaceAll(label, "\u00a0", " ")), " "))
	if s == "" {
		return "" // an unprinted heading is blank, not a placeholder; the numbered grid still prints
	}
	if placeholderHeadingRe.MatchString(s) {
		return "placeholder heading"
	}
	if reversedLeadRe.MatchString(s) || reversedCaseRe.MatchString(s) {
		return "reversed or garbled OCR text"
	}
	if m := ellipsisTailRe.FindStringSubmatch(s); m != nil {
		// Text that trails an ellipsis and is only odd fragments ("Ee RT",
		// "08 i"), not words.
		long, odd := false, false
		for _, t := range tailTokenRe.FindAllString(m[1], -1) {
			if len([]rune(t)) >= 4 {
				long = true
			}
			if !shortWords[t] {
				odd = true
			}
		}
		if !long && odd {
			return "OCR fragments after an ellipsis"
		}
	}
	if strings.Count(s, "=")+strings.Count(s, "|")+strings.Count(s, ">")+strings.Count(s, "~") >= 2 {
		return "symbol noise"
	}
	words := headingTokenRe.FindAllString(parenRe.ReplaceAllString(s, " "), -1)
	short := 0
	for _, w := range words {
		if len([]rune(w)) <= 2 && !shortWords[strings.ToLower(w)] {
			short++
		}
	}
	if short >= 3 {
		return "OCR fragments"
	}
	return ""
}

// SuspectHeadings lists the columns of e whose heading is a placeholder or
// OCR garbage, as "label (why)".
func SuspectHeadings(e workforce.FormatEntry) []string {
	var out []string
	for _, c := range e.Columns {
		if why := SuspectHeading(c.Label); why != "" {
			out = append(out, strings.TrimSpace(c.Label)+" ("+why+")")
		}
	}
	return out
}
