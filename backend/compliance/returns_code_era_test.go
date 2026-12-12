package compliance

import (
	"strings"
	"testing"

	"interim-registers/workforce"
)

// TestReturnsCalendarDropsRepealedActsAfterCodes: the owner's 2026 calendar
// still lists returns under Acts the Labour Codes repealed from 21-11-2025.
// Entries covering a period that starts after commencement (Factories Act
// half-yearly due July 2026 for Jan–Jun 2026, ER-1 for 2026 quarters) are not
// scheduled and are reported as unsupported; entries for pre-Code periods
// (the 2025 annual return due January 2026; Uttar Pradesh has no January
// Jul–Dec half-yearly under its Factories Rules), ESI/EPF and state Acts
// (PT, LWF) are kept.
func TestReturnsCalendarDropsRepealedActsAfterCodes(t *testing.T) {
	locs := []workforce.Location{{ID: "L-UP", Name: "Noida", State: "Uttar Pradesh", EstablishmentTypes: []string{"factory"}}}
	items, unsupported := eng_(t).ReturnsCalendar(locs, "2025-12", "2026-10", "2026-11-02")
	has := func(prefix, due string) bool {
		for _, it := range items {
			if strings.HasPrefix(it.Obligation, prefix) && strings.HasPrefix(it.DueDate, due) {
				return true
			}
		}
		return false
	}
	for _, c := range []struct{ prefix, due string }{
		{"Half Yearly Return — Factories Act", "2026-07"},
		{"ER-1 Submission", "2026-04"},
		{"ER-1 Submission", "2026-07"},
		{"ER-1 Submission", "2026-10"},
	} {
		if has(c.prefix, c.due) {
			t.Errorf("%s due %s is a repealed-Act return for a Code-era period; it must not be scheduled", c.prefix, c.due)
		}
	}
	for _, c := range []struct{ prefix, due string }{
		{"Annual Return — Factories Act", "2026-01"},
		{"ER-1 Submission", "2026-01"},
		{"ESI contribution (monthly)", "2026-10"},
	} {
		if !has(c.prefix, c.due) {
			t.Errorf("%s due %s covers a pre-Code or continuing obligation; it must stay scheduled", c.prefix, c.due)
		}
	}
	// Uttar Pradesh Factories Rules r.120(ii) only have a January–June
	// half-yearly return (due 15 July). The owner's January (Jul–Dec)
	// half-yearly entry is removed; it must not be scheduled.
	if has("Half Yearly Return — Factories Act", "2026-01") {
		t.Error("UP Factories Rules have no January (Jul–Dec) half-yearly return; it must not be scheduled")
	}
	dropped := 0
	for _, u := range unsupported {
		if strings.Contains(u.Reason, "repealed by the Labour Codes") {
			dropped++
		}
	}
	if dropped == 0 {
		t.Error("dropped repealed-Act entries must be listed as unsupported with a reason")
	}
}
