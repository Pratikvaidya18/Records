package compliance

import (
	"fmt"
	"sort"
	"strings"
	"testing"

	"interim-registers/workforce"
)

func packLocs() []workforce.Location {
	return []workforce.Location{
		{ID: "L-KA", Name: "Bengaluru", State: "Karnataka", EstablishmentTypes: []string{"shop"}},
		{ID: "L-MH", Name: "Pune", State: "Maharashtra", EstablishmentTypes: []string{"factory"}},
		{ID: "L-TN", Name: "Chennai", State: "Tamil Nadu", EstablishmentTypes: []string{"contractor_site"}},
		{ID: "L-HR", Name: "Gurugram", State: "Haryana", EstablishmentTypes: []string{"shop"}},
	}
}

// TestOwnerPackConflicts documents every disagreement between the researched
// rules and the owner's pack for the four demo states (2025-10 to 2026-12).
// Both items are kept and each names the conflict; nothing is chosen.
//
// Maharashtra PT, wage months 2025-12 and 2026-01: the researched rule says
// the last day of the following month before the March 2026 change (single
// secondary source); the owner's 2026 calendar has the 15th already in
// January and February 2026.
func TestOwnerPackConflicts(t *testing.T) {
	items, unsupported := eng_(t).ReturnsCalendar(packLocs(), "2025-10", "2026-12", "2026-10-19")
	var got []string
	for _, it := range items {
		if it.Conflict != "" {
			got = append(got, fmt.Sprintf("%s|%s|%s|%s", it.LocationID, it.Origin, it.Period, it.DueDate))
		}
		if it.Provenance.Source == "" || it.Provenance.Status == "" {
			t.Errorf("%s %s has no provenance", it.ID, it.Obligation)
		}
		if it.Origin == "researched_rule" && it.Provenance.Status != "official_verified" {
			t.Errorf("researched item %s must be official_verified (only verified rows are scheduled)", it.Obligation)
		}
		if it.Origin != "sourced_rule" && it.Origin != "researched_rule" && it.Provenance.Status != "owner_supplied_unverified" {
			t.Errorf("pack item %s must be owner_supplied_unverified", it.Obligation)
		}
	}
	sort.Strings(got)
	// ER-I for the October-December 2025 quarter: the EE(CNV) Rules 1960 r.6
	// (labour.gov.in) give "within 30 days" of 31 December, i.e. 30 January;
	// the sourced rule er1 (secondary sources) gives the last day of January.
	want := []string{
		"L-HR|researched_rule|2025-12|2026-01-30",
		"L-HR|sourced_rule|2025-12|2026-01-31",
		"L-KA|researched_rule|2025-12|2026-01-30",
		"L-KA|sourced_rule|2025-12|2026-01-31",
		"L-MH|owner_calendar|2026-01|2026-01-15",
		"L-MH|owner_calendar|2026-02|2026-02-15",
		"L-MH|researched_rule|2025-12|2026-01-30",
		"L-MH|sourced_rule|2025-12|2026-01-31",
		"L-MH|sourced_rule|2025-12|2026-01-31",
		"L-MH|sourced_rule|2026-01|2026-02-28",
		"L-TN|researched_rule|2025-12|2026-01-30",
		"L-TN|sourced_rule|2025-12|2026-01-31",
	}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("conflicts changed:\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}

	find := func(loc, origin, obligationPrefix, period string) *workforce.ReturnDue {
		for i := range items {
			it := &items[i]
			if it.LocationID == loc && it.Origin == origin && strings.HasPrefix(it.Obligation, obligationPrefix) && it.Period == period {
				return it
			}
		}
		return nil
	}
	// Agreement is recorded as corroboration, not as a second item.
	if it := find("L-KA", "sourced_rule", "Professional tax", "2026-03"); it == nil || len(it.Corroborations) < 2 {
		t.Errorf("Karnataka PT 2026-03 should be corroborated by the pack rule and calendar: %+v", it)
	}
	if it := find("L-KA", "sourced_rule", "EPF", "2026-08"); it == nil || len(it.Corroborations) == 0 {
		t.Errorf("EPF 2026-08 should be corroborated by C-EPF-ECR: %+v", it)
	}
	if it := find("L-MH", "sourced_rule", "Professional tax", "2026-02"); it == nil || it.Conflict != "" || len(it.Corroborations) == 0 {
		t.Errorf("Maharashtra PT 2026-02 agrees with the pack: %+v", it)
	}
	// Owner-only rules appear with their pack row.
	if it := find("L-TN", "owner_pack_rule", "Half-yearly PT return", "2026-09"); it == nil || it.DueDate != "2026-09-30" || !strings.Contains(it.Provenance.Source, "TN-PT-RET-GCC") {
		t.Errorf("Tamil Nadu GCC PT: %+v", it)
	}
	if it := find("L-TN", "owner_pack_rule", "Half-yearly return of contractor", "2025-12"); it == nil || it.DueDate != "2026-01-30" {
		t.Errorf("CLRA half-yearly return for the contractor site: %+v", it)
	}
	if it := find("L-KA", "owner_pack_rule", "Half-yearly return of contractor", "2025-12"); it != nil {
		t.Error("CLRA returns must not be listed for a shop without contract labour")
	}
	if it := find("L-HR", "owner_pack_rule", "IC annual report", "2025-12"); it == nil || !it.PortalOnly || it.FormatNote != "portal only, no printable format" || it.DueDate != "2026-02-28" {
		t.Errorf("portal-only return: %+v", it)
	}
	if it := find("L-HR", "owner_pack_rule", "LWF contribution", "2026-04"); it == nil || it.DueDate != "2026-05-15" {
		t.Errorf("Haryana LWF monthly lead: %+v", it)
	}
	cal := 0
	for _, it := range items {
		if it.Origin == "owner_calendar" {
			cal++
			if it.PeriodBasis != "due_month" || it.Period != it.DueDate[:7] {
				t.Errorf("calendar item period basis: %+v", it)
			}
		}
	}
	if cal == 0 {
		t.Error("owner calendar entries missing")
	}
	reasons := map[string]bool{}
	for _, u := range unsupported {
		reasons[u.LocationID+"|"+u.Obligation] = true
		if strings.Contains(u.Obligation, "Unified consolidated annual return") && !strings.Contains(u.Reason, "draft rules - not in force") {
			t.Errorf("Karnataka SS draft: %s", u.Reason)
		}
	}
	if !reasons["L-KA|Unified consolidated annual return (draft) (Form XXVII)"] {
		t.Error("draft returns must be listed as not computed")
	}
	if v, wb, sha, s, c, cv := PackInfo(); v != "returns_pack.v1" || wb == "" || len(sha) != 64 || s != 79 || c != 650 || cv != 238 {
		t.Errorf("pack info %s %s %s %d %d %d", v, wb, sha, s, c, cv)
	}
}
