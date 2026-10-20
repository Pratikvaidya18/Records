// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

import (
	"testing"

	"interim-registers/workforce"
)

// The minimum-wage zone given in the onboarding workbook or the location
// profile reaches the location record the checks read (golden journey
// GJ-04: "MH MW zone missing" was reported for a factory whose zone was
// supplied).
func TestQAMWZoneReachesLocation(t *testing.T) {
	var l workforce.Location
	var p LocationProfile
	in := locationProfileInput{Code: "PNQF", Name: "Pune factory", Address: "Synthetic address", PIN: "411001", State: "Maharashtra",
		City: "Pune", MWZone: "Zone I", EstablishmentTypes: []string{"factory"}}
	if errs := locationApplyProfile(&l, &p, in, true); len(errs) > 0 {
		t.Fatalf("errors: %v", errs)
	}
	if p.MWZone != "Zone I" || l.MWZone != "Zone I" {
		t.Fatalf("profile zone %q, location zone %q; want Zone I on both", p.MWZone, l.MWZone)
	}
	// a profile without a zone keeps a zone set on the location record
	in.MWZone = ""
	if errs := locationApplyProfile(&l, &p, in, false); len(errs) > 0 {
		t.Fatalf("errors: %v", errs)
	}
	if l.MWZone != "Zone I" {
		t.Fatalf("location zone %q after a profile edit without one", l.MWZone)
	}
}
