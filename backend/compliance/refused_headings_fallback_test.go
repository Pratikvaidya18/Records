// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package compliance

import (
	"strings"
	"testing"

	"interim-registers/library"
	"interim-registers/workforce"
)

// Retest df68447 follow-up: a state's final-rules sheet that is refused for
// unverified column headings (FormatEntry.HeadingsUnverified) must not take its
// register away from the site. The sheet answers not_applicable with the
// reason, and the Central Code form of the same register is used in its place,
// with the Central fallback reason (standing rule).
func TestRefusedStateSheetFallsBackToCentral(t *testing.T) {
	lib, err := library.Load()
	if err != nil {
		t.Fatal(err)
	}
	eng, err := New()
	if err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		state, refused, kind string
	}{
		{"Andhra Pradesh", "karma-lc-andhra-pradesh-code-oshwc-x-register-of-accidents-and-dangerous-occu", "accident"},
		{"Andhra Pradesh", "karma-lc-andhra-pradesh-code-oshwc-xi-register-for-leave-with-wages", "leave"},
	}
	// Bihar and Ladakh Wages Form I duplicate the state's own Form IV register
	// of wages (verified headings): the register stays served by that sheet.
	dup := []struct{ state, refused string }{
		{"Bihar", "karma-lc-bihar-code-wages-i-register-of-wages-overtime-fine-deductio"},
		{"Ladakh", "karma-lc-ladakh-code-wages-i-register-of-wages-overtie-fine-deduction"},
	}
	for _, c := range dup {
		loc := workforce.Location{ID: "L1", Name: "Site", State: c.state, EstablishmentTypes: []string{"shop", "commercial", "factory"}}
		served := false
		for _, a := range eng.Resolve(lib, []workforce.Location{loc}, workforce.BundleRequest{PeriodFrom: "2026-09", PeriodTo: "2026-09"}) {
			g, ok := lib.Get(a.FormatID)
			if ok && a.State == "applicable" && g.HeadingsUnverified == "" && g.ActCode == "code_wages" && strings.Contains(strings.ToLower(g.Title), "register of wages") {
				served = true
			}
		}
		if !served {
			t.Errorf("%s: no register of wages is served now that %s is refused", c.state, c.refused)
		}
	}
	for _, c := range cases {
		f, ok := lib.Get(c.refused)
		if !ok || f.HeadingsUnverified == "" {
			t.Fatalf("%s is not a refused format", c.refused)
		}
		loc := workforce.Location{ID: "L1", Name: "Site", State: c.state, EstablishmentTypes: []string{"shop", "commercial", "factory"}}
		rows := eng.Resolve(lib, []workforce.Location{loc}, workforce.BundleRequest{PeriodFrom: "2026-09", PeriodTo: "2026-09"})
		fallback := false
		for _, a := range rows {
			if a.FormatID == c.refused {
				if a.State != "not_applicable" || !strings.HasPrefix(a.Reason, "Column headings not yet verified from the Gazette") {
					t.Errorf("%s %s: refused sheet row is %s %q", c.state, c.refused, a.State, a.Reason)
				}
				continue
			}
			g, ok := lib.Get(a.FormatID)
			if !ok || a.State != "applicable" || g.State != "Central" || g.Regime != RegimeLabourCode {
				continue
			}
			if strings.Contains(strings.ToLower(g.Title), c.kind) && strings.Contains(a.Reason, FallbackReason) && strings.Contains(a.Reason, "is refused until its column headings are verified") {
				fallback = true
			}
		}
		if !fallback {
			t.Errorf("%s: no Central %s register took the place of the refused %s", c.state, c.kind, c.refused)
		}
	}
}

// Uttarakhand Form G keeps printing: its only damaged heading was "Serial No."
// read back to front, which is restored (retest_followup.py).
func TestUttarakhandFormGHeadingRestored(t *testing.T) {
	lib, err := library.Load()
	if err != nil {
		t.Fatal(err)
	}
	f, ok := lib.Get("karma-lc-uttarakhand-code-ir-g-register-of-cerified-standing-orders")
	if !ok {
		t.Fatal("Uttarakhand Form G missing")
	}
	if f.HeadingsUnverified != "" || len(library.SuspectHeadings(f)) != 0 || f.Columns[0].Label != "Serial No." {
		t.Fatalf("Form G: refused %q, suspect %v, first heading %q", f.HeadingsUnverified, library.SuspectHeadings(f), f.Columns[0].Label)
	}
}
