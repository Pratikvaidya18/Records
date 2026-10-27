// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

import (
	"strings"
	"testing"
)

// A printed return carries the names as recorded: a Kannada or Telugu name
// is printed in the pinned Noto face of its script (declared and allowed),
// never in a system fallback; a character no pinned face covers stops the
// print with a named reason.
func TestReturnPrintUsesPinnedScriptFonts(t *testing.T) {
	pages := []string{`<table><tr><td>ರವಿ ಕುಮಾರ</td><td>రవి కుమార్</td><td>Asha — ₹ 1,000</td></tr></table>`}
	doc, fonts, err := rdPrintDoc("Form-B Combined Return", pages, rdA4)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"LiberationSans", "NotoSansKannada", "NotoSansTelugu", "NotoSansDevanagari"} {
		found := false
		for _, f := range fonts.Required {
			found = found || f == want
		}
		if !found {
			t.Fatalf("%s not required: %v", want, fonts.Required)
		}
	}
	s := string(doc)
	for _, want := range []string{`font-family:"RecKannada"`, `font-family:"RecTelu"`, `"RecLatin","RecDeva","RecTelu","RecKannada"`} {
		if !strings.Contains(s, want) {
			t.Fatalf("printed document lacks %s", want)
		}
	}
	// a Latin-only document embeds Liberation Sans alone
	if _, f, err := rdPrintDoc("T", []string{"<p>Asha — Kumar</p>"}, rdA4); err != nil || len(f.Allowed) != 1 {
		t.Fatalf("latin-only fonts %v %v", f.Allowed, err)
	}
	if _, _, err := rdPrintDoc("T", []string{"<p>名前</p>"}, rdA4); err == nil || !strings.Contains(err.Error(), "script_font_unavailable") {
		t.Fatalf("uncovered script printed: %v", err)
	}
}

// The universe cache is shared by every server in the process. One built
// by a server without the workbench engine (no owner templates) must not be
// served to a server that has it: its template returns would lose the
// derived path and their drafts would open empty.
func TestReturnsUniverseCacheFollowsTheWorkbenchEngine(t *testing.T) {
	bare := newEnv(t)
	if _, by := bare.srv.rdUniverse(); by["tpl:C-L-CLRA-XXIV"].ID != "" {
		t.Fatal("a server without the workbench engine lists owner templates")
	}
	e := returnsEnv(t)
	_, by := e.srv.rdUniverse()
	if r := by["tpl:C-L-CLRA-XXIV"]; r.ID == "" || !contains(r.Paths, "derived") {
		t.Fatalf("owner template missing after a bare server built the cache: %+v", r.Paths)
	}
	admin := e.login(personaEmail("company_admin"), DemoPassword)
	if p, msg := e.srv.wbPathFor(admin.org, "C-L-CLRA-XXIV", ""); p != "derived" {
		t.Fatalf("default path %q %s", p, msg)
	}
}
