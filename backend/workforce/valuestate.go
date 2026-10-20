// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package workforce

import "strings"

// Value states (BRD R07.05–R07.09). A canonical value is more than its
// text: it can be supplied, left blank, an explicit zero, not applicable,
// withheld by the source, unavailable, or supplied but not yet verified.
// Validation treats each differently: blank is missing (never zero),
// not applicable is not missing, withheld and unavailable are not checked
// (with the reason), and a rule that passes on unverified values is only
// partly checked.
const (
	ValueSupplied      = "supplied"
	ValueBlank         = "blank"
	ValueZero          = "zero"
	ValueNotApplicable = "not_applicable"
	ValueWithheld      = "withheld"
	ValueUnavailable   = "unavailable"
	ValueUnverified    = "unverified"
)

// ValueStates lists the states in display order.
var ValueStates = []string{ValueSupplied, ValueBlank, ValueZero, ValueNotApplicable, ValueWithheld, ValueUnavailable, ValueUnverified}

// ParseValueState reads a cell as uploaded and returns the value to store
// and its state. Markers (case-insensitive): "NA", "N/A", "not applicable"
// → not applicable; "withheld" → withheld; "unavailable", "not available",
// "NAV" → unavailable; a trailing "(unverified)" or a leading "?" marks a
// supplied value as not yet verified. The upload path (workstream B) calls
// this and records the state in MonthRecord.ValueStates.
func ParseValueState(raw string) (value, state string) {
	s := strings.TrimSpace(raw)
	low := strings.ToLower(s)
	switch low {
	case "":
		return "", ValueBlank
	case "na", "n/a", "not applicable":
		return "", ValueNotApplicable
	case "withheld":
		return "", ValueWithheld
	case "unavailable", "not available", "nav":
		return "", ValueUnavailable
	}
	if strings.HasPrefix(s, "?") {
		return strings.TrimSpace(s[1:]), ValueUnverified
	}
	if strings.HasSuffix(low, "(unverified)") {
		return strings.TrimSpace(s[:len(s)-len("(unverified)")]), ValueUnverified
	}
	if isZeroText(s) {
		return s, ValueZero
	}
	return s, ValueSupplied
}

func isZeroText(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range strings.TrimPrefix(s, "-") {
		if r != '0' && r != '.' {
			return false
		}
	}
	return strings.ContainsRune(s, '0')
}

// StateOf returns the state of one canonical field of a month record: the
// recorded state when the upload set one, else derived from the text.
func (m *MonthRecord) StateOf(field, text string) string {
	if st, ok := m.ValueStates[field]; ok && st != "" {
		return st
	}
	_, st := ParseValueState(text)
	return st
}
