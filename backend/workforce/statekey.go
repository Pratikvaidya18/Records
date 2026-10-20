// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package workforce

import "strings"

// StateKey returns the comparison key of an Indian state or union territory
// name. Locations store the catalogue spelling ("Delhi", "Jammu and Kashmir",
// "Andaman and Nicobar Islands") while the owner's tables use "New Delhi",
// "Jammu & Kashmir", "Andaman & Nicobar" or older names, so every lookup of a
// state-keyed table compares StateKey values, never raw strings.
func StateKey(s string) string {
	s = strings.ToLower(strings.TrimSpace(strings.ReplaceAll(s, "_", " ")))
	s = strings.ReplaceAll(s, "&", " and ")
	s = strings.Join(strings.Fields(s), " ")
	if k, ok := stateKeyAliases[s]; ok {
		return k
	}
	return s
}

// SameState reports whether two state names name the same state.
func SameState(a, b string) bool { return StateKey(a) == StateKey(b) }

var stateKeyAliases = map[string]string{
	"new delhi":                            "delhi",
	"nct of delhi":                         "delhi",
	"nct delhi":                            "delhi",
	"andaman and nicobar":                  "andaman and nicobar islands",
	"dadra nagar haveli and daman diu":     "dadra and nagar haveli and daman and diu",
	"dadra and nagar haveli and daman diu": "dadra and nagar haveli and daman and diu",
	"dadra nagar haveli and daman and diu": "dadra and nagar haveli and daman and diu",
	"jammu kashmir":                        "jammu and kashmir",
	"pondicherry":                          "puducherry",
	"orissa":                               "odisha",
	"uttaranchal":                          "uttarakhand",
}
