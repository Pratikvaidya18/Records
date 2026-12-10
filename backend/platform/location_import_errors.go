package platform

import (
	"fmt"
	"strings"
)

// Team gaps item 2 (9 Dec 2026): both location importers (the onboarding
// workbook and the per-company Locations sheet) word a row problem the same
// way, "{sheet} row {n}, {column}: {message}", carry the same machine fields
// (sheet, row, column, message, code) and count real problems only.

// importErrorSummary is the one sentence for a refused file. Over the inline
// limit it says how many are shown; the CSV report has all of them.
func importErrorSummary(total int) string {
	m := fmt.Sprintf("the file has %d problem(s); nothing was saved", total)
	if total > onboardingImportErrorLines {
		m += fmt.Sprintf("; showing %d of %d", onboardingImportErrorLines, total)
	}
	return m
}

func duplicateLocationCodeMsg(code string, prev int) string {
	return fmt.Sprintf("duplicate location code %s (also on row %d)", quote(code), prev)
}

func duplicateLocationNameMsg(name string, prev int) string {
	return fmt.Sprintf("duplicate location %s (also on row %d)", quote(name), prev)
}

func invalidPincodeMsg(pin string) string {
	return fmt.Sprintf("pincode %s is not valid: write 6 digits, not starting with 0", quote(pin))
}

// codeOfOtherClientMsg is decision D2b: a location code is unique across the
// workspace, so a row under one client never updates or moves another
// client's location.
func codeOfOtherClientMsg(code, client string) string {
	return fmt.Sprintf("location code %s already belongs to %s; use a different code", quote(code), client)
}

// locationErrColumn names the column a profile row error is about, from the
// wording the location profile uses; "" when no single column applies.
func locationErrColumn(msg string) string {
	m := strings.ToLower(msg)
	for _, c := range []struct{ prefix, col string }{
		{"location code", "Location Code"}, {"a location named", "Location Name"}, {"duplicate location \"", "Location Name"}, {"name ", "Location Name"},
		{"address", "Address"}, {"pincode", "Pincode"}, {"invalid pincode", "Pincode"}, {"state ", "State"}, {"district", "District"},
		{"city", "City"}, {"minimum-wage zone", "MW Zone"}, {"unknown establishment type", "Establishment Type"},
		{"establishment type", "Establishment Type"}, {"at least one establishment type", "Establishment Type"},
		{"activity type", "Activity Type"}, {"appropriate government", "Appropriate Government"}, {"unknown scenario tag", "Scenario tags"},
		{"unknown industry tag", "Industry Tags"}, {"headcount band", "Headcount band"}, {"start date", "Start Date"},
		{"principal employer", "Principal Employer"}, {"bocw", "BOCW Project"}, {"ismw", "ISMW Licence"}, {"country", "Country"},
	} {
		if strings.HasPrefix(m, c.prefix) {
			return c.col
		}
	}
	return ""
}

// rowErrorJSON is the machine shape of one problem.
func (e onboardingRowError) fields() map[string]any {
	code := e.Code
	if code == "" {
		code = "invalid_value"
	}
	return map[string]any{"sheet": e.Sheet, "row": e.Row, "column": e.Column, "message": e.Message, "code": code}
}

// splitImportErrors returns the inline strings and machine rows (first
// onboardingImportErrorLines of each) for a refused file.
func splitImportErrors(errs []onboardingRowError) ([]string, []map[string]any) {
	var lines []string
	var rows []map[string]any
	for i, e := range errs {
		if i >= onboardingImportErrorLines {
			break
		}
		lines = append(lines, e.String())
		rows = append(rows, e.fields())
	}
	return lines, rows
}
