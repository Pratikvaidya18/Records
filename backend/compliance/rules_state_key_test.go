// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package compliance

import "testing"

// Location records use the catalogue spellings ("New Delhi", "Andaman and
// Nicobar Islands"); the owner's minimum-wage table uses "Delhi" and
// "Andaman & Nicobar Islands". Both must reach the same rows.
func TestRuleMWStateSpellings(t *testing.T) {
	for _, c := range [][2]string{
		{"New Delhi", "Delhi"},
		{"Andaman and Nicobar Islands", "Andaman & Nicobar Islands"},
		{"Dadra and Nagar Haveli and Daman and Diu", "Dadra and Nagar Haveli and Daman and Diu"},
		{"Jammu and Kashmir", "Jammu and Kashmir"},
	} {
		got, want := len(ruleMWByST[ruleStateKey(c[0])]), len(RuleMWEntries(c[1]))
		if got == 0 || got != want {
			t.Errorf("%s: %d rows, want %d (table spelling %q)", c[0], got, want, c[1])
		}
		if n := len(RuleMWEntries(c[0])); n != want {
			t.Errorf("RuleMWEntries(%q) = %d rows, want %d", c[0], n, want)
		}
	}
}
