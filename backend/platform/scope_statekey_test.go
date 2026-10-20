// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

import (
	"testing"

	"interim-registers/workforce"
)

// Every catalogue state must find its own rows in the owner's obligation
// library. The workbook spells "Jammu & Kashmir", "Andaman & Nicobar",
// "Dadra Nagar Haveli & Daman Diu" and "New Delhi", so a raw string compare
// left those locations with only the Central and Common rows.
func TestScopeOwnerRowsMatchEveryCatalogueState(t *testing.T) {
	lib := hObligationLibrary()
	for _, st := range indianStates {
		n := 0
		for _, r := range lib.Registers {
			if workforce.SameState(r.StateScope, st) {
				n++
			}
		}
		if n == 0 {
			t.Errorf("%s: no state-specific owner register rows", st)
		}
	}
}
