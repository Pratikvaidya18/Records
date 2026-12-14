// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

import (
	"sort"
	"testing"

	"interim-registers/compliance"
	"interim-registers/workforce"
)

// FLX-01 guard: no format the engine can make applicable for any state, period
// or establishment type may be one the bundle refuses as NO_DATA_BINDINGS
// ("Draft rendering blocked: 1 named fields or constraints need repair").
// Bihar's Code on Wages Form IV was one on staging 2bcae11: its pack sheet had
// lost its columns, the engine listed it for every Bihar site from Jul 2026,
// and the item failed in the live Flexability bundle (Patna).
func TestNoApplicableFormatIsRefusedForWantOfDataBindings(t *testing.T) {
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
		types[et] = true // types the engine knows beyond those the formats list (compliance/resolve_scope.go)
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
	typeSets := [][]string{ets} // all types at once, then each type alone
	for _, et := range ets {
		typeSets = append(typeSets, []string{et})
	}
	checked := 0
	for _, st := range sts {
		for _, period := range []string{"2025-10", "2025-12", "2026-04", "2026-08", "2026-10", "2027-06"} {
			for _, ts := range typeSets {
				loc := workforce.Location{ID: "L1", Name: "Guard site", State: st, EstablishmentTypes: ts}
				for _, a := range eng.Resolve(e.srv.lib, []workforce.Location{loc}, workforce.BundleRequest{PeriodFrom: period, PeriodTo: period}) {
					if a.State != "applicable" {
						continue
					}
					f, ok := e.srv.lib.Get(a.FormatID)
					if !ok {
						continue // format_not_supplied rows
					}
					checked++
					if govNoDataBindings(f) {
						t.Errorf("%s (%s, %s): applicable but refused with NO_DATA_BINDINGS", f.ID, st, period)
					}
				}
			}
		}
	}
	if checked < 1000 {
		t.Fatalf("only %d applicable rows checked", checked)
	}
}
