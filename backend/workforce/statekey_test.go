// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package workforce

import "testing"

func TestStateKeyFoldsOwnerSpellings(t *testing.T) {
	for _, c := range [][2]string{
		{"New Delhi", "Delhi"},
		{"NCT of Delhi", "Delhi"},
		{"Jammu & Kashmir", "Jammu and Kashmir"},
		{"Andaman & Nicobar", "Andaman and Nicobar Islands"},
		{"Andaman & Nicobar Islands", "Andaman and Nicobar Islands"},
		{"Dadra Nagar Haveli & Daman Diu", "Dadra and Nagar Haveli and Daman and Diu"},
		{"Dadra and Nagar Haveli & Daman and Diu", "Dadra and Nagar Haveli and Daman and Diu"},
		{"Pondicherry", "Puducherry"},
		{"tamil_nadu", "Tamil Nadu"},
		{"  West   Bengal ", "West Bengal"},
	} {
		if !SameState(c[0], c[1]) {
			t.Errorf("SameState(%q, %q) = false (%q vs %q)", c[0], c[1], StateKey(c[0]), StateKey(c[1]))
		}
	}
	if SameState("Daman and Diu", "Dadra and Nagar Haveli and Daman and Diu") {
		t.Error("the pre-2020 UT must not fold into the merged UT")
	}
}
