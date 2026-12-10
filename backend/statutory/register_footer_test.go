// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.
package statutory

import (
	"strings"
	"testing"

	"interim-registers/library"
	"interim-registers/workforce"
)

// TestAdvisoryFooterOnEachLayoutFamily prints the observation line on every
// layout family (grid register, card, slip) and on forms that previously
// received only the Karma page line. An empty status prints no advisory line.
func TestAdvisoryFooterOnEachLayoutFamily(t *testing.T) {
	FooterNote = true // opt-in (RECORDS_REGISTER_FOOTER_NOTE=on)
	defer func() { FooterNote = false }()
	lib, err := library.Load()
	if err != nil {
		t.Fatal(err)
	}
	const line = "Prepared from data with 53 open validation observations. Refer to the Advisory Report."
	picked := map[string]workforce.FormatEntry{}
	seenKind := map[string]bool{}
	for _, e := range lib.All() {
		kind := e.Kind
		if kind == "" {
			kind = "register"
		}
		if seenKind[kind] {
			continue
		}
		req := syntheticRequest(e)
		req.Watermark = false
		req.Status = line
		if _, err := prepare(req); err != nil {
			continue
		}
		picked[kind] = e
		seenKind[kind] = true
	}
	for _, kind := range []string{"register", "card", "slip"} {
		if _, ok := picked[kind]; !ok {
			t.Fatalf("no %s template prepared", kind)
		}
	}
	for _, id := range []string{
		"karma-lc-central-code-wages-iv-register-of-wages-overtime-advances-fine",
		"karma-lc-telangana-code-wages-i-register-of-wages-overtime-fine-deductio",
		"karma-lc-central-code-oshwc-xiii-employee-register",
		"karma-lc-central-code-ss-xxii-register-of-women-employees",
	} {
		e, ok := lib.Get(id)
		if !ok {
			t.Fatalf("catalogue missing %s", id)
		}
		picked[e.FormCode+" "+e.ID] = e
	}
	if len(picked) < 3 {
		t.Fatalf("families %d", len(picked))
	}
	for name, e := range picked {
		req := syntheticRequest(e)
		req.Watermark = false
		req.Status = line
		doc, err := prepare(req)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		html := string(doc.HTML)
		if !strings.Contains(html, `<div class="pf">`) || !strings.Contains(html, line) {
			t.Fatalf("%s: advisory line missing from the page footer", name)
		}
		if !strings.Contains(html, "Prepared with Records by Karma · "+line) {
			t.Fatalf("%s: line is not in the formal footer", name)
		}
		for _, code := range []string{"INTE-", "DATA-", "ATTE-", "PF-"} {
			if strings.Contains(line, code) {
				t.Fatalf("sample line has %s", code)
			}
		}
		req.Status = ""
		quiet, err := prepare(req)
		if err != nil {
			t.Fatalf("%s quiet: %v", name, err)
		}
		q := string(quiet.HTML)
		if strings.Contains(q, "Advisory Report") || strings.Contains(q, "open validation") {
			t.Fatalf("%s: advisory line printed with no observations", name)
		}
		if !strings.Contains(q, "Prepared with Records by Karma · Page ") {
			t.Fatalf("%s: page footer missing", name)
		}
	}
}

// By default a register's page footer carries the page number only: no
// "Prepared with Records by Karma" and no open-observations line, whatever
// the status (staging df35729 printed it on 53 of 53 PDFs).
func TestRegisterFooterNoteOffByDefault(t *testing.T) {
	if FooterNote {
		t.Skip("RECORDS_REGISTER_FOOTER_NOTE=on in this environment")
	}
	lib, err := library.Load()
	if err != nil {
		t.Fatal(err)
	}
	e, ok := lib.Get("karma-lc-central-code-oshwc-xiii-employee-register")
	if !ok {
		t.Fatal("catalogue missing Form XIII")
	}
	req := syntheticRequest(e)
	req.Status = "Prepared from data with 53 open validation observations. Refer to the Advisory Report."
	doc, err := prepare(req)
	if err != nil {
		t.Fatal(err)
	}
	h := string(doc.HTML)
	if strings.Contains(h, "Prepared with Records by Karma") || strings.Contains(h, "open validation") {
		t.Fatal("footer note printed by default")
	}
	if !strings.Contains(h, `<div class="pf"><b></b>Page 1 of `) {
		t.Fatal("page number missing from the footer")
	}
}
