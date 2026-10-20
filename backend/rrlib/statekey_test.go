// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package rrlib

import "testing"

// The owner workbook spells four UTs differently from the location catalogue;
// the template matcher must still treat them as the same state.
func TestNormStateMatchesCatalogueSpelling(t *testing.T) {
	for owner, cat := range map[string]string{
		"Jammu & Kashmir":                "Jammu and Kashmir",
		"Andaman & Nicobar":              "Andaman and Nicobar Islands",
		"Dadra Nagar Haveli & Daman Diu": "Dadra and Nagar Haveli and Daman and Diu",
		"New Delhi":                      "Delhi",
	} {
		if normState(owner) != normState(cat) {
			t.Errorf("normState(%q)=%q, normState(%q)=%q", owner, normState(owner), cat, normState(cat))
		}
	}
}
