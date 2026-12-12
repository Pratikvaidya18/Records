// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.
package platform

import "testing"

func TestHeaderAliasesDistinctPhrases(t *testing.T) {
	want := map[string]string{
		"b_wages":        "earn_basic",
		"B-Wages":        "earn_basic",
		"basic salary":   "earn_basic",
		"basic wages":    "earn_basic",
		"bas sal":        "earn_basic",
		"base pay":       "earn_basic",
		"emp code":       "employee_code",
		"uan number":     "uan",
		"esic ip number": "esi_no",
	}
	for header, target := range want {
		if got := curatedAliases[mapLabel(header)]; got != target {
			t.Fatalf("%q normalised to %q mapped to %q, want %q", header, mapLabel(header), got, target)
		}
	}
	for _, header := range []string{"salary", "wages", "basic + da", "basic da", "paid days"} {
		if got := curatedAliases[mapLabel(header)]; got != "" {
			t.Fatalf("%q must stay unmapped so a person chooses, got %q", header, got)
		}
	}
	if _, cands := ambiguousHeader(mapLabel("salary")); len(cands) < 2 {
		t.Fatal("salary must offer more than one field")
	}
}
