// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package statutory

import (
	"context"
	"html"
	"regexp"
	"strings"
	"testing"

	"interim-registers/library"
	"interim-registers/render"
	"interim-registers/workforce"
)

// P-01 (staging 886d337): the four rebuilt state sheets that have no column
// reading employee or wage data are establishment-level or hand-entry
// registers, not worker registers (the platform refused them as a layout
// without data bindings).
func TestHandEntryAndEstablishmentStateSheets(t *testing.T) {
	lib, err := library.Load()
	if err != nil {
		t.Fatal(err)
	}
	var page string
	fake := func(ctx context.Context, h []byte, p render.PrintPlan) ([]byte, render.PrintInfo, error) {
		page = string(h)
		return []byte("%PDF-1.4 fake"), render.PrintInfo{Engine: "fake", Planned: len(p.Pages)}, nil
	}
	r := New(Config{FormatsDir: formatsSourceDir(t), Print: fake})
	const (
		xxxA = "karma-lc-karnataka-code-oshwc-xxx-a-register-of-work-permitted-to-be-carried"
		ir2  = "karma-lc-tamil-nadu-code-ir-ii-register-of-membership-and-subscription"
		x18e = "karma-lc-tamil-nadu-code-oshwc-xviii-e-home-worker-s-employment-register"
		x18f = "karma-lc-tamil-nadu-code-oshwc-xviii-f-register-of-overtime-work"
	)
	for _, id := range []string{xxxA, ir2, x18e, x18f} {
		e, ok := lib.Get(id)
		if !ok {
			t.Fatalf("%s missing", id)
		}
		t.Run(id, func(t *testing.T) {
			if !EstablishmentRegister(e) {
				t.Fatal("not an establishment-level / hand-entry register")
			}
			if (id != xxxA) != e.HandEntry {
				t.Errorf("hand_entry = %v", e.HandEntry)
			}
			for _, c := range e.Columns {
				if WorkerDataBinding(c.Binding) {
					t.Errorf("column %s binds worker data %s: a guessed binding", c.Label, c.Binding)
				}
			}
			page = ""
			req := syntheticRequest(e)
			res, err := r.Render(context.Background(), req)
			if err != nil {
				t.Fatal(err)
			}
			if len(res.PDF) == 0 || page == "" {
				t.Fatal("no PDF")
			}
			text := html.UnescapeString(page)
			if !strings.Contains(text, req.Location.Name) && !strings.Contains(text, "Karma Demo Manufacturing") {
				t.Error("establishment not printed")
			}
			if id == xxxA {
				if !strings.Contains(text, "data-row=\"1\"") || strings.Contains(text, "data-row=\"2\"") {
					t.Error("want one establishment row (employer and premises)")
				}
			} else if !strings.Contains(plainText(text), "Register for entries made by hand") {
				t.Error("hand-entry note missing")
			}
		})
	}
	// a flagged format that does read worker data stays a worker register
	if EstablishmentRegister(workforce.FormatEntry{Kind: "register", HandEntry: true, Columns: []workforce.Column{{Binding: "emp.name"}}, HeaderFields: []workforce.HeaderField{{Binding: "loc.establishment"}}}) {
		t.Error("hand_entry overrides a worker binding")
	}
}

// plainText drops the tags of a printed page and joins its lines.
func plainText(page string) string {
	return strings.Join(strings.Fields(regexp.MustCompile("<[^>]*>").ReplaceAllString(page, " ")), " ")
}
