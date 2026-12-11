// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

// Register Editor slice 4-B (decision D6, Pratik, 10 Dec 2026): a template
// may carry its title, title lines, header labels, column headings and footer
// lines in Marathi, Hindi, Gujarati and Kannada. English stays the default and
// the fallback for any piece left blank. The editor only stores what the Karma
// team enters from the official translated form; it never translates.

import (
	"fmt"
	"sort"
	"strings"
	"unicode"

	"interim-registers/workforce"
)

// govPrintLanguages are the D6 print languages, with the Unicode block whose
// pinned Noto face (statutory/fonts.go) prints them.
var govPrintLanguages = map[string]string{"mr": "Marathi", "hi": "Hindi", "gu": "Gujarati", "kn": "Kannada"}

var govPrintScript = map[string]struct {
	name   string
	lo, hi rune
}{
	"mr": {"Devanagari", 0x0900, 0x097F},
	"hi": {"Devanagari", 0x0900, 0x097F},
	"gu": {"Gujarati", 0x0A80, 0x0AFF},
	"kn": {"Kannada", 0x0C80, 0x0CFF},
}

// govHeaderKey identifies a header field for translation: its binding, or its
// label when it is unbound.
func govHeaderKey(h workforce.HeaderField) string {
	if k := strings.TrimSpace(h.Binding); k != "" {
		return k
	}
	return strings.TrimSpace(h.Label)
}

// govApplyTranslation rewrites e's printed texts in d.PrintLanguage. Every
// blank or missing translation keeps the English text. It reports whether a
// print language is in force.
func govApplyTranslation(e *workforce.FormatEntry, d GovLayoutDraft) bool {
	if _, ok := govPrintLanguages[d.PrintLanguage]; !ok {
		return false
	}
	t := d.Translations[d.PrintLanguage]
	pick := func(tr, en string) string {
		if v := strings.TrimSpace(tr); v != "" {
			return v
		}
		return en
	}
	e.Title = pick(t.Title, e.Title)
	lines := func(en, tr []string) []string {
		out := append([]string(nil), en...)
		for i := range out {
			if i < len(tr) {
				out[i] = pick(tr[i], out[i])
			}
		}
		return out
	}
	e.TitleLines = lines(e.TitleLines, t.TitleLines)
	e.FooterLines = lines(e.FooterLines, t.FooterLines)
	if len(e.HeaderFields) > 0 {
		hf := append([]workforce.HeaderField(nil), e.HeaderFields...)
		for i := range hf {
			hf[i].Label = pick(t.HeaderLabels[govHeaderKey(hf[i])], hf[i].Label)
		}
		e.HeaderFields = hf
	}
	for i := range e.Columns {
		e.Columns[i].Label = pick(t.Columns[e.Columns[i].Key], e.Columns[i].Label)
	}
	return true
}

// govScriptProblem names the first letter in v that the language's pinned
// font cannot print (a letter outside Latin and the language's own script), so
// a wrong-script entry is caught before it prints as tofu boxes.
func govScriptProblem(lang, v string) string {
	sc, ok := govPrintScript[lang]
	if !ok {
		return ""
	}
	for _, r := range v {
		if r < 0x80 || r == '₹' || r == 0x0964 || r == 0x0965 || r == 0x200C || r == 0x200D {
			continue
		}
		if r >= sc.lo && r <= sc.hi {
			continue
		}
		if unicode.IsLetter(r) || unicode.Is(unicode.Mn, r) || unicode.Is(unicode.Mc, r) {
			return fmt.Sprintf("has %q, which is not %s script", string(r), sc.name)
		}
	}
	return ""
}

// govTranslationIssues validates the print language and every translated
// text (safe text, length, script/font coverage, orphaned keys).
func govTranslationIssues(d GovLayoutDraft, text func(v, field, label string)) []govIssue {
	var out []govIssue
	if d.PrintLanguage != "" {
		if _, ok := govPrintLanguages[d.PrintLanguage]; !ok {
			out = append(out, govNewIssue("error", "unsupported_language", "print_language", "Choose English, Marathi, Hindi, Gujarati or Kannada as the print language."))
		}
	}
	e := d.Entry
	cols := map[string]string{}
	for _, c := range e.Columns {
		cols[c.Key] = c.Label
	}
	heads := map[string]bool{}
	for _, h := range e.HeaderFields {
		heads[govHeaderKey(h)] = true
	}
	langs := make([]string, 0, len(d.Translations))
	for k := range d.Translations {
		langs = append(langs, k)
	}
	sort.Strings(langs)
	for _, lang := range langs {
		t := d.Translations[lang]
		name, ok := govPrintLanguages[lang]
		if !ok {
			out = append(out, govNewIssue("error", "unsupported_language", "translations."+lang, fmt.Sprintf("Translations are kept for Marathi, Hindi, Gujarati and Kannada only, not %q.", lang)))
			continue
		}
		f := "translations." + lang
		check := func(v, field, label string) {
			if strings.TrimSpace(v) == "" {
				return
			}
			text(v, field, label)
			if why := govScriptProblem(lang, v); why != "" {
				out = append(out, govNewIssue("error", "script_mismatch", field, fmt.Sprintf("%s %s; the %s font cannot print it.", label, why, name)))
			}
		}
		check(t.Title, f+".title", name+" title")
		for i, v := range t.TitleLines {
			check(v, fmt.Sprintf("entry.title_lines.%s.%d", lang, i), fmt.Sprintf("%s title line %d", name, i+1))
		}
		if len(t.TitleLines) > len(e.TitleLines) {
			out = append(out, govNewIssue("warning", "orphan_label", f+".title_lines", name+" has more title lines than the English form; the extra lines are ignored."))
		}
		for i, v := range t.FooterLines {
			check(v, fmt.Sprintf("entry.footer_lines.%s.%d", lang, i), fmt.Sprintf("%s footer line %d", name, i+1))
		}
		if len(t.FooterLines) > len(e.FooterLines) {
			out = append(out, govNewIssue("warning", "orphan_label", f+".footer_lines", name+" has more footer lines than the English form; the extra lines are ignored."))
		}
		for _, k := range sortedKeys(t.HeaderLabels) {
			check(t.HeaderLabels[k], f+".header_labels."+k, name+" header label")
			if !heads[k] {
				out = append(out, govNewIssue("warning", "orphan_label", f+".header_labels", name+" has a header label for a field that no longer exists; it is ignored."))
			}
		}
		for _, k := range sortedKeys(t.Columns) {
			label, exists := cols[k]
			check(t.Columns[k], f+".columns."+k, fmt.Sprintf("The %s heading of %q", name, label))
			if !exists {
				out = append(out, govNewIssue("warning", "orphan_label", f+".columns", name+" has a heading for a column that no longer exists; it is ignored."))
			}
		}
	}
	return out
}

// govTranslationsDigest is a stable one-line summary for the draft diff.
func govTranslationsDigest(m map[string]GovLayoutTranslation) string {
	langs := make([]string, 0, len(m))
	for k := range m {
		langs = append(langs, k)
	}
	sort.Strings(langs)
	var parts []string
	for _, k := range langs {
		t := m[k]
		parts = append(parts, fmt.Sprintf("%s: %s | %s | %s | %v | %v", k, t.Title, strings.Join(t.TitleLines, " / "), strings.Join(t.FooterLines, " / "), t.HeaderLabels, t.Columns))
	}
	return strings.Join(parts, "; ")
}
