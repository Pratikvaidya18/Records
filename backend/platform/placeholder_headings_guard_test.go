// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

import (
	"fmt"
	"sort"
	"strings"
	"testing"

	"interim-registers/compliance"
	"interim-registers/library"
	"interim-registers/workforce"
)

// Retest df68447 guard: no format the engine can make applicable, for any
// state, month or establishment type, by default or because a bundle names
// it, may carry placeholder ("Column3") or OCR-garbled column headings. The
// six All-India sweep registers of that retest did (JH VIII, KL XXXIV,
// UK 11, CG 26, KL XXXVIII, A&N III). A format with such headings either
// has its headings restored from the Gazette or is refused
// (FormatEntry.HeadingsUnverified): the engine answers not_applicable with
// the reason and the renderer blocks it.
func TestNoApplicableFormatCarriesPlaceholderHeadings(t *testing.T) {
	e := newGovEnv(t)
	eng, err := compliance.New()
	if err != nil {
		t.Fatal(err)
	}
	states, types := map[string]bool{}, map[string]bool{}
	for _, f := range e.srv.lib.All() {
		states[f.State] = true
		for _, et := range f.EstTypes {
			types[et] = true
		}
	}
	for _, et := range []string{"ismw", "plantation", "mine", "motor_transport", "beedi_cigar", "other"} {
		types[et] = true
	}
	var ets, sts []string
	for k := range types {
		ets = append(ets, k)
	}
	for k := range states {
		sts = append(sts, k)
	}
	sort.Strings(ets)
	sort.Strings(sts)
	var periods []string
	for y := 2025; y <= 2027; y++ {
		for m := 1; m <= 12; m++ {
			if p := fmt.Sprintf("%04d-%02d", y, m); p >= "2025-04" && p <= "2027-06" {
				periods = append(periods, p)
			}
		}
	}
	// 1. by default: every state, month and establishment type (all, then each alone)
	typeSets := [][]string{ets}
	for _, et := range ets {
		typeSets = append(typeSets, []string{et})
	}
	checked, bad := 0, map[string]bool{}
	for _, st := range sts {
		for _, period := range periods {
			for _, ts := range typeSets {
				loc := workforce.Location{ID: "L1", Name: "Guard site", State: st, EstablishmentTypes: ts}
				for _, a := range eng.Resolve(e.srv.lib, []workforce.Location{loc}, workforce.BundleRequest{PeriodFrom: period, PeriodTo: period}) {
					if a.State != "applicable" {
						continue
					}
					f, ok := e.srv.lib.Get(a.FormatID)
					if !ok {
						continue
					}
					checked++
					if h := library.SuspectHeadings(f); len(h) > 0 && !bad[f.ID] {
						bad[f.ID] = true
						t.Errorf("%s (%s %s) is applicable by default in %s %s with headings %v", f.ID, f.State, f.FormCode, st, period, h[:1])
					}
				}
			}
		}
	}
	if checked < 1000 {
		t.Fatalf("only %d applicable rows checked", checked)
	}
	// 2. named: any library format a bundle names with the state drafts included
	named, refused := 0, 0
	for _, f := range e.srv.lib.All() {
		st := f.State
		if st == "Central" {
			st = "Maharashtra"
		}
		sus := library.SuspectHeadings(f)
		for _, period := range []string{"2025-10", "2026-02", "2026-06", "2026-09", "2026-10", "2027-06"} {
			for _, ts := range [][]string{f.EstTypes, {"shop", "commercial", "factory", "contractor_site", "bocw_site", "ismw"}} {
				loc := workforce.Location{ID: "L1", Name: "Guard site", State: st, EstablishmentTypes: ts}
				for _, a := range eng.Resolve(e.srv.lib, []workforce.Location{loc}, workforce.BundleRequest{PeriodFrom: period, PeriodTo: period, FormatIDs: []string{f.ID}, IncludeStateDrafts: true}) {
					if a.FormatID != f.ID {
						continue
					}
					if a.State == "applicable" {
						named++
						if len(sus) > 0 && !bad[f.ID] {
							bad[f.ID] = true
							t.Errorf("%s (%s %s) is applicable when named, with headings %v", f.ID, f.State, f.FormCode, sus[:1])
						}
					}
					if f.HeadingsUnverified != "" {
						if a.State == "applicable" {
							t.Errorf("%s is marked headings_unverified but still applicable", f.ID)
						} else if a.State == "not_applicable" && strings.HasPrefix(a.Reason, "Column headings not yet verified from the Gazette") {
							refused++
						}
					}
				}
			}
		}
	}
	if named < 1000 || refused == 0 {
		t.Fatalf("named rows %d, refused rows %d: the scan did not reach the formats", named, refused)
	}
}

// Every refused format has a heading problem on the pack sheet that the flag
// answers: a refusal that no longer applies (the headings were restored)
// must be dropped from the catalogue.
func TestHeadingsUnverifiedFormatsStillHaveSuspectHeadings(t *testing.T) {
	lib, err := library.Load()
	if err != nil {
		t.Fatal(err)
	}
	n := 0
	for _, f := range lib.All() {
		if f.HeadingsUnverified == "" {
			continue
		}
		n++
		if len(library.SuspectHeadings(f)) == 0 {
			t.Errorf("%s is marked headings_unverified but its headings read fine", f.ID)
		}
	}
	if n < 20 {
		t.Fatalf("only %d formats refused", n)
	}
}
