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
	xxxA, ir2, x18e, x18f := xxxAID, ir2ID, x18eID, x18fID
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
			} else {
				if !strings.Contains(plainText(text), "Register for entries made by hand") {
					t.Error("hand-entry note missing")
				}
				checkHandEntryRows(t, text, handEntryWantRows[id])
			}
		})
	}
	// a flagged format that does read worker data stays a worker register
	if EstablishmentRegister(workforce.FormatEntry{Kind: "register", HandEntry: true, Columns: []workforce.Column{{Binding: "emp.name"}}, HeaderFields: []workforce.HeaderField{{Binding: "loc.establishment"}}}) {
		t.Error("hand_entry overrides a worker binding")
	}
}

// handEntryWantRows is the exact number of empty ruled rows to write in by
// hand on each hand-entry reference copy (RB-61: Form II 25, XVIII-E 13,
// XVIII-F 13).
var handEntryWantRows = map[string]int{ir2ID: 25, x18eID: 13, x18fID: 13}

const (
	xxxAID = "karma-lc-karnataka-code-oshwc-xxx-a-register-of-work-permitted-to-be-carried"
	ir2ID  = "karma-lc-tamil-nadu-code-ir-ii-register-of-membership-and-subscription"
	x18eID = "karma-lc-tamil-nadu-code-oshwc-xviii-e-home-worker-s-employment-register"
	x18fID = "karma-lc-tamil-nadu-code-oshwc-xviii-f-register-of-overtime-work"
)

// checkHandEntryRows asserts that a hand-entry copy rules exactly want empty
// rows under its column headings (to write in by hand), on one page, with the
// hand-entry note after the last ruled row.
func checkHandEntryRows(t *testing.T, page string, want int) {
	t.Helper()
	rowRe := regexp.MustCompile(`<tr style="height:([0-9.]+)pt" data-row="([0-9]+)">`)
	rows := rowRe.FindAllStringIndex(page, -1)
	if len(rows) != want {
		t.Errorf("ruled empty rows = %d, want exactly %d", len(rows), want)
	}
	if pages := strings.Count(page, `class="pg"`); pages != 1 {
		t.Errorf("pages = %d, want the ruled rows on one page", pages)
	}
	for _, tr := range regexp.MustCompile(`(?s)<tr style="height:[0-9.]+pt" data-row="[0-9]+">(.*?)</tr>`).FindAllStringSubmatch(page, -1) {
		if !strings.Contains(tr[1], "<td") {
			t.Error("ruled row has no cells")
		}
		if strings.TrimSpace(regexp.MustCompile("<[^>]*>").ReplaceAllString(tr[1], "")) != "" {
			t.Errorf("ruled row is not empty: %q", tr[1])
		}
	}
	if len(rows) > 0 {
		note := strings.Index(page, `class="note"`)
		if note < 0 || note < rows[len(rows)-1][1] {
			t.Error("hand-entry note is not printed under the ruled rows")
		}
	}
	t.Logf("ruled rows: %d", len(rows))
}

// plainText drops the tags of a printed page and joins its lines.
func plainText(page string) string {
	return strings.Join(strings.Fields(regexp.MustCompile("<[^>]*>").ReplaceAllString(page, " ")), " ")
}
