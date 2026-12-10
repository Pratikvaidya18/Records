// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package statutory

import (
	"regexp"
	"strings"
	"testing"

	"interim-registers/library"
)

// Staging re-test of 761f519 (item 8), leftovers after the footer fix: the
// subtitle "Karma Labour Code format (Code on Industrial Relations)" under the
// Form III title, and "Text: Karma format of prescribed particulars" in notice
// footers. Neither is printed; the form code, title and "Under:" line stay.
func TestNoLibraryOriginLabelInSubtitle(t *testing.T) {
	lib, err := library.Load()
	if err != nil {
		t.Fatal(err)
	}
	bad := regexp.MustCompile(`(?i)karma (labour code )?format`)
	n, labelled, formIII := 0, 0, 0
	for _, e := range lib.All() {
		for _, l := range e.TitleLines {
			if bad.MatchString(l) {
				labelled++
			}
		}
		doc, err := prepare(syntheticRequest(e))
		if err != nil {
			continue
		}
		n++
		if bad.MatchString(string(doc.HTML)) {
			t.Errorf("%s: library origin label printed", e.ID)
		}
		if e.State == "Central" && e.FormCode == "Form III" && e.ActCode == "code_ir" {
			formIII++
			if !strings.Contains(string(doc.HTML), "Register for Certified Standing Orders") {
				t.Errorf("%s: title missing", e.ID)
			}
		}
	}
	if n == 0 || labelled == 0 {
		t.Fatalf("checked %d formats, %d carried an origin-label subtitle in the catalogue", n, labelled)
	}
	t.Logf("checked %d formats (%d Form III code_ir), %d title lines carried an origin label in the catalogue", n, formIII, labelled)
}

func TestOriginLabelText(t *testing.T) {
	for in, want := range map[string]bool{
		"Karma Labour Code format (Code on Industrial Relations)":                                                       true,
		"Karma Labour Code format (Code on OSCHWC)":                                                                     true,
		"Karma Labour Code format (Code on Industrial Relation)":                                                        true,
		"Text: Karma format of prescribed particulars":                                                                  true,
		"Text: Karma format of prescribed particulars; summary prepared by Karma (not an official abstract)":            true,
		"Ref: Karma Labour Code format (Code on Wages)":                                                                 true,
		"Register for Certified Standing Orders":                                                                        false,
		"Under: Industrial Relations Code, 2020 | Central | Applicable: 21-11-2025 (Code); state rules status: unknown": false,
		"Ref: Code on Wages, 2019 s.50(2)":                                                                              false,
	} {
		if got := isOriginLabel(in); got != want {
			t.Errorf("%q: %v want %v", in, got, want)
		}
	}
}
