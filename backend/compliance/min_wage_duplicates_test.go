package compliance

import (
	"encoding/json"
	"sort"
	"strings"
	"testing"
)

func mwGroupKey(e *RuleMWEntry) string {
	return strings.Join([]string{e.State, e.Zone, e.ScheduledEmployment, e.Category, e.SkillCategory, e.EffectiveFrom, e.EffectiveTo}, "|")
}

// Pratik, 11 Dec 2026: no duplicate rate is allowed. A state, zone, schedule,
// category, skill and effective period has exactly one minimum-wage rate. The
// last 30 groups no single source settled were auto-resolved on his decision
// (item 5: latest official notification) by
// tools/owner_data/resolve_mw_duplicates.py, so no group is tolerated any more.
func TestMinimumWageNoDuplicateRates(t *testing.T) {
	groups := map[string][]string{}
	for _, es := range ruleMWByST {
		for _, e := range es {
			k := mwGroupKey(e)
			groups[k] = append(groups[k], e.ID)
		}
	}
	for k, ids := range groups {
		if len(ids) > 1 {
			sort.Strings(ids)
			t.Errorf("more than one minimum-wage rate for %s: %v (run tools/owner_data/resolve_mw_duplicates.py)", k, ids)
		}
	}
	for _, e := range ruleMW.Entries {
		if e.Conflict != "" {
			t.Errorf("%s still carries open conflict %s", e.ID, e.Conflict)
		}
	}
}

type mwResolvedDoc struct {
	ConflictIDs int `json:"conflict_ids"`
	Resolved    struct {
		Count  int `json:"count"`
		Groups []struct {
			Group   string   `json:"group"`
			Kept    string   `json:"kept"`
			Removed []string `json:"removed"`
			Rule    []string `json:"rule"`
		} `json:"groups"`
	} `json:"conflicts_resolved_latest_notification_20261211"`
	Entries []struct {
		ID           string            `json:"id"`
		Resolved     string            `json:"conflict_resolved"`
		Resolution   string            `json:"resolution"`
		Alternatives []json.RawMessage `json:"resolved_alternatives"`
	} `json:"entries"`
}

// Decision 5 (11 Dec 2026): each of the 30 groups keeps the row of the latest
// official notification (then the complete rate, then the higher rate inside
// one notification) and keeps the removed rows as provenance on the kept row.
func TestMinimumWageDuplicatesResolvedLatestNotification(t *testing.T) {
	var d mwResolvedDoc
	if err := json.Unmarshal(ruleMWJSON, &d); err != nil {
		t.Fatal(err)
	}
	if d.ConflictIDs != 0 || d.Resolved.Count != 30 || len(d.Resolved.Groups) != 30 {
		t.Fatalf("conflict_ids=%d resolved count=%d groups=%d", d.ConflictIDs, d.Resolved.Count, len(d.Resolved.Groups))
	}
	byID := map[string]int{}
	for i, e := range d.Entries {
		byID[e.ID] = i
	}
	for _, g := range d.Resolved.Groups {
		i, ok := byID[g.Kept]
		if !ok {
			t.Errorf("%s: kept row %s missing", g.Group, g.Kept)
			continue
		}
		e := d.Entries[i]
		if e.Resolved == "" || !strings.Contains(e.Resolution, "latest official notification") || len(e.Alternatives) != len(g.Removed) || len(g.Rule) == 0 {
			t.Errorf("%s: kept row %s lacks provenance: %+v", g.Group, g.Kept, e)
		}
		for _, r := range g.Removed {
			if _, still := byID[r]; still {
				t.Errorf("%s: removed row %s still loaded", g.Group, r)
			}
		}
	}
	// Spot checks, one per kind of resolution.
	want := map[string]string{
		// complete total over the basic-only handlooms row (50 was printed as a monthly floor)
		"Maharashtra|Zone - I|Handlooms Industry|Minimum Wages in Maharashtra | Handlooms Industry / Unskilled|unskilled|2026-07-01|2026-12-31": "MW-07453",
		// one notification, two rates: the higher one
		"Andhra Pradesh|Zone I||Assistant Security Inspector - Employment In Security Services||2026-04-01|2026-09-30":   "MW-05528",
		"Dadra and Nagar Haveli and Daman and Diu|||Un-Skilled|unskilled|2025-04-01|2025-09-30":                          "MW-02899",
		"Maharashtra|Zone - I|Schedule of Employment|Schedule of Employment / Unskilled|unskilled|2026-07-01|2026-12-31": "MW-08106",
	}
	for _, g := range d.Resolved.Groups {
		if w, ok := want[g.Group]; ok {
			if g.Kept != w {
				t.Errorf("%s kept %s, want %s", g.Group, g.Kept, w)
			}
			delete(want, g.Group)
		}
	}
	if len(want) != 0 {
		t.Errorf("groups not resolved: %v", want)
	}
}

// The handlooms floor is the notified monthly wage, not the 50 basic-only row.
func TestMaharashtraHandloomsZoneIUnskilledFloor(t *testing.T) {
	fl, ok := ruleMWLookup("Maharashtra", "Zone I", "unskilled", "", "Handlooms Industry", "2026-12-10")
	if !ok || len(fl.entries) != 1 || fl.entries[0] != "MW-07453" || fl.monthly == nil || fl.monthly.FloatString(2) != "11497.00" {
		t.Fatalf("lookup ok=%v n=%d monthly=%v entries=%v", ok, fl.n, fl.monthly, fl.entries)
	}
}

// E2E e683c0d item 10: Maharashtra Zone I unskilled on 10 Dec 2026 for shops
// settles to the one Jul-Dec 2026 notification rate (basic 10,021 + special
// allowance 4,134 = 14,155), so the notice rate table is not blank.
func TestMaharashtraZoneIShopsUnskilledSingleRate(t *testing.T) {
	fl, ok := ruleMWLookup("Maharashtra", "Zone I", "unskilled", "", ruleSchedShops, "2026-12-10")
	if !ok || !fl.exact || fl.n != 1 {
		t.Fatalf("lookup ok=%v exact=%v n=%d entries=%v", ok, fl.exact, fl.n, fl.entries)
	}
	rows, _, reason := NoticeWageRates("Maharashtra", "Zone I", true, "2026-12-10")
	if len(rows) == 0 {
		t.Fatalf("notice rate table blank: %s", reason)
	}
	if rows[0]["category"] == "" || rows[0]["total_month"] != "14155.00" || rows[0]["vda"] != "4134.00" {
		t.Fatalf("unskilled row %v", rows[0])
	}
}
