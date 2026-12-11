// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package notices

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func withLabels(t *testing.T, c LabelConfig) {
	t.Helper()
	old := ActiveLabelConfig()
	SetLabelConfig(c)
	t.Cleanup(func() { SetLabelConfig(old) })
}

const footerXML = `<w:p><w:r><w:t>Applicable: from 21-11-2025 · Language: English · Text: Karma format of prescribed particulars; summary prepared by Karma (not an official abstract)</w:t></w:r></w:p>`

// Decision 2 (O-04): the shipped defaults print exactly what printed before.
func TestLabelDefaultsAreAsPrinted(t *testing.T) {
	d := DefaultLabelConfig()
	if d.FooterOriginLabelPrint || d.TextStatusOriginLabelPrint || len(d.Replace) != 0 {
		t.Fatalf("defaults changed: %+v", d)
	}
	withLabels(t, d)
	got := dropOriginLabelSegments(footerXML)
	if strings.Contains(got, "Karma format") || strings.Contains(got, "official abstract") || !strings.Contains(got, "Applicable: from 21-11-2025 · Language: English") {
		t.Errorf("default footer: %s", got)
	}
	for in, want := range map[string]string{
		"Karma format of prescribed particulars; verify vs gazette": "verify vs gazette",
		"Text: Karma format of prescribed particulars":              "",
		"Unofficial translation – verify":                           "Unofficial translation – verify",
	} {
		if g := printedTextStatus(in); g != want {
			t.Errorf("%q → %q, want %q", in, g, want)
		}
	}
}

// Decision 2: an admin override changes the labels without a code change.
func TestLabelOverrides(t *testing.T) {
	c, err := ParseLabelConfig([]byte(`{"footer_origin_label_print": true, "text_status_origin_label_print": true,
		"replace": {"Unofficial translation – verify": "Translation for guidance only", "summary prepared by Karma (not an official abstract)": "summary prepared by Karma"}}`), DefaultLabelConfig())
	if err != nil {
		t.Fatal(err)
	}
	withLabels(t, c)
	got := dropOriginLabelSegments(footerXML)
	if !strings.Contains(got, "Text: Karma format of prescribed particulars; summary prepared by Karma</w:t>") || strings.Contains(got, "official abstract") {
		t.Errorf("override footer: %s", got)
	}
	if g := printedTextStatus("Karma format of prescribed particulars; Unofficial translation – verify"); g != "Karma format of prescribed particulars; Translation for guidance only" {
		t.Errorf("override text status: %q", g)
	}
	// only the footer origin label is switched off: text status keeps its own switch
	c2, _ := ParseLabelConfig([]byte(`{"replace": {"Unofficial translation – verify": ""}}`), DefaultLabelConfig())
	withLabels(t, c2)
	if g := printedTextStatus("Unofficial translation – verify"); g != "" {
		t.Errorf("removed wording still prints: %q", g)
	}
	if strings.Contains(dropOriginLabelSegments(footerXML), "Karma format") {
		t.Error("footer origin label printed with the default switch")
	}
}

func TestLabelConfigFileAndErrors(t *testing.T) {
	old := ActiveLabelConfig()
	t.Cleanup(func() { SetLabelConfig(old) })
	p := filepath.Join(t.TempDir(), "labels.json")
	if err := os.WriteFile(p, []byte(`{"text_status_origin_label_print": true}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := LoadLabelConfigFile(p); err != nil {
		t.Fatal(err)
	}
	if c := ActiveLabelConfig(); !c.TextStatusOriginLabelPrint || c.FooterOriginLabelPrint {
		t.Errorf("file override not merged over defaults: %+v", c)
	}
	if _, err := ParseLabelConfig([]byte(`{"replace": {"": "x"}}`), LabelConfig{}); err == nil {
		t.Error("empty wording accepted")
	}
	if _, err := ParseLabelConfig([]byte(`{`), LabelConfig{}); err == nil {
		t.Error("bad JSON accepted")
	}
}
