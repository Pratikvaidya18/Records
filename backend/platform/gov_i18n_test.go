// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

import (
	"strings"
	"testing"

	"interim-registers/workforce"
)

// Fixture texts are test strings only, not translations of any statutory form.
func i18nLayout() GovLayout {
	return GovLayout{ID: "lay-1", FormatID: "test-i18n", Draft: GovLayoutDraft{
		DocType: "client",
		Entry: workforce.FormatEntry{Title: "Wage register", Kind: "register",
			TitleLines:   []string{"Form X", "Wage register"},
			FooterLines:  []string{"Signature of employer", "Seal"},
			HeaderFields: []workforce.HeaderField{{Label: "Establishment", Binding: "loc.name"}, {Label: "Remarks"}},
			Columns:      []workforce.Column{{Key: "c1", Label: "Serial", Binding: "calc.serial"}, {Key: "c2", Label: "Name", Binding: "emp.name"}}},
		LocalLanguage: "mr", LocalLabels: map[string]string{"c1": "क्र"},
	}}
}

func TestGovBuildEntryPrintLanguageWithEnglishFallback(t *testing.T) {
	l := i18nLayout()
	// English default: bilingual heading join as before, no translation.
	e := govBuildEntry(l, "draft")
	if e.Language != "en+mr" || e.Columns[0].Label != "Serial / क्र" || e.Title != "Wage register" {
		t.Fatalf("english default: %q %q %q", e.Language, e.Columns[0].Label, e.Title)
	}
	l.Draft.PrintLanguage = "mr"
	l.Draft.Translations = map[string]GovLayoutTranslation{"mr": {
		Title: "चाचणी शीर्षक", TitleLines: []string{"", "चाचणी ओळ"}, FooterLines: []string{"चाचणी तळटीप"},
		HeaderLabels: map[string]string{"loc.name": "चाचणी आस्थापना"}, Columns: map[string]string{"c2": "चाचणी नाव"},
	}}
	e = govBuildEntry(l, "draft")
	want := map[string][2]string{
		"language":     {e.Language, "mr"},
		"title":        {e.Title, "चाचणी शीर्षक"},
		"title line 1": {e.TitleLines[0], "Form X"}, // blank → English
		"title line 2": {e.TitleLines[1], "चाचणी ओळ"},
		"footer 1":     {e.FooterLines[0], "चाचणी तळटीप"},
		"footer 2":     {e.FooterLines[1], "Seal"}, // missing → English
		"header bound": {e.HeaderFields[0].Label, "चाचणी आस्थापना"},
		"header plain": {e.HeaderFields[1].Label, "Remarks"},
		"column 1":     {e.Columns[0].Label, "Serial"}, // no bilingual join when a print language is set
		"column 2":     {e.Columns[1].Label, "चाचणी नाव"},
	}
	for k, v := range want {
		if v[0] != v[1] {
			t.Errorf("%s = %q, want %q", k, v[0], v[1])
		}
	}
	// the stored draft is not modified by building
	if l.Draft.Entry.Title != "Wage register" || l.Draft.Entry.HeaderFields[0].Label != "Establishment" || l.Draft.Entry.Columns[1].Label != "Name" {
		t.Fatal("govBuildEntry mutated the draft")
	}
	// a language with no translations prints English throughout
	l.Draft.PrintLanguage = "gu"
	e = govBuildEntry(l, "draft")
	if e.Title != "Wage register" || e.Columns[1].Label != "Name" || e.Language != "gu" {
		t.Fatalf("gu fallback: %q %q %q", e.Title, e.Columns[1].Label, e.Language)
	}
}

func TestGovTranslationIssues(t *testing.T) {
	d := i18nLayout().Draft
	noop := func(v, field, label string) {}
	codes := func(d GovLayoutDraft) string {
		var c []string
		for _, is := range govTranslationIssues(d, noop) {
			c = append(c, is.Level+":"+is.Code+"@"+is.Field)
		}
		return strings.Join(c, ",")
	}
	d.PrintLanguage = "kn"
	d.Translations = map[string]GovLayoutTranslation{
		"kn": {Title: "ಪರೀಕ್ಷೆ", Columns: map[string]string{"c1": "ಕ್ರಮ"}},
		"gu": {Title: "પરીક્ષણ (₹)"},
		"hi": {Title: "परीक्षण।"},
	}
	if got := codes(d); got != "" {
		t.Fatalf("clean translations flagged: %s", got)
	}
	d.PrintLanguage = "ta" // outside D6
	d.Translations["kn"] = GovLayoutTranslation{Title: "परीक्षण", Columns: map[string]string{"gone": "ಕ್ರಮ"}}
	d.Translations["ur"] = GovLayoutTranslation{Title: "x"}
	got := codes(d)
	for _, w := range []string{"error:unsupported_language@print_language", "error:script_mismatch@translations.kn.title", "warning:orphan_label@translations.kn.columns", "error:unsupported_language@translations.ur"} {
		if !strings.Contains(got, w) {
			t.Errorf("missing %s in %s", w, got)
		}
	}
	// unsafe/too-long checks reuse the editor's text rule
	var seen []string
	govTranslationIssues(GovLayoutDraft{Entry: d.Entry, Translations: map[string]GovLayoutTranslation{"mr": {FooterLines: []string{"=SUM(A1)"}}}},
		func(v, field, label string) { seen = append(seen, field) })
	if len(seen) != 1 || !strings.HasPrefix(seen[0], "entry.footer_lines.") {
		t.Fatalf("text rule not applied to translated lines: %v", seen)
	}
}
